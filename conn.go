package jsonrpc2

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"runtime/debug"
	"sync"

	"github.com/google/uuid"
)

// Conn is a full-duplex connection over a [Stream].
// All methods are safe for concurrent use.
type Conn interface {
	// Call sends a request and waits for a response from the peer.
	// It blocks until the response arrives, ctx is cancelled, or the connection closes.
	// Returns an error if the connection is closed, ctx expires, or if marshaling the request fails.
	Call(ctx context.Context, method string, params any) (Response, error)

	// Notify sends a request without expecting a response.
	// Returns an error if the connection is closed, ctx expires, or if marshaling the request fails.
	Notify(ctx context.Context, method string, params any) error

	// Batch sends multiple request items as a single batch. It returns one Response
	// per non-notification item, in input order. Returns nil if every item is a
	// notification. Returns an error if the batch is empty, ctx expires, the
	// connection is closed, or any item fails to marshal.
	Batch(ctx context.Context, items ...BatchItem) ([]Response, error)

	// Shutdown gracefully closes the connection. It rejects new requests with
	// [ShuttingDown], waits for running handlers and pending outbound calls to
	// finish and for replies to be written, then closes the stream.
	// If ctx expires first, it returns ctx.Err() and leaves the connection open but
	// still rejecting requests; use [Conn.Close] to force it closed.
	// If the connection closes first, it returns the terminal error.
	// Calling it from a handler blocks until ctx expires, as it waits for that handler.
	Shutdown(ctx context.Context) error

	// Close shuts down the connection and returns the error from closing the stream.
	// It does not wait for handlers to return; use [Conn.Shutdown] or [Conn.Done] for that.
	// Safe to call multiple times, including from a handler. ctx is unused.
	Close(ctx context.Context) error

	// Done returns a channel that closes when the connection has fully shut down.
	// Use [Conn.Err] to retrieve the terminal error.
	Done() <-chan struct{}

	// Err returns the terminal error, or nil if the connection is still running.
	// Check [Conn.Done] first; Err is only valid after [Conn.Done] closes.
	Err() error
}

// BatchItem is a single entry in an outbound batch.
// Construct with [BatchCall] or [BatchNotification].
type BatchItem struct {
	method  string
	params  any
	isNotif bool
}

// BatchCall creates a batch item for a request that expects a response.
func BatchCall(method string, params any) BatchItem {
	return BatchItem{
		method:  method,
		params:  params,
		isNotif: false,
	}
}

// BatchNotification creates a batch item for a notification.
func BatchNotification(method string, params any) BatchItem {
	return BatchItem{
		method:  method,
		params:  params,
		isNotif: true,
	}
}

// conn is an implementation of [Conn].
type conn struct {
	cancel context.CancelFunc

	stream  Stream
	handler Handler
	logger  Logger
	slots   chan struct{} // nil if concurrency is unlimited

	outgoing chan any
	flush    chan struct{}
	drained  chan struct{}
	closing  chan struct{}
	done     chan struct{}

	shutdownOnce   sync.Once
	termErr        error
	streamCloseErr error

	wg sync.WaitGroup

	inflight map[string]chan *response

	closed bool

	// active counts running handlers and outbound calls.
	active      int
	draining    bool
	drainedOnce sync.Once

	// mu protects access to inflight, closed, active and draining.
	mu sync.Mutex
}

var _ Conn = (*conn)(nil)

// NewConn creates and starts a new [Conn] over stream. The connection runs until
// the peer closes, a handler returns a [*ShouldCloseError], or ctx is cancelled.
// Use [WithHandler] to dispatch incoming requests; without it, requests receive
// a [MethodNotFound] error response and notifications are silently ignored.
// Use [Conn.Done] to wait for shutdown.
//
// Each incoming message is handled in its own goroutine, so handlers run
// concurrently and may run out of order, including for notifications.
// Handlers that require ordering must synchronize themselves.
// Use [WithConcurrency] to limit how many run at once.
func NewConn(ctx context.Context, stream Stream, opts ...Option) Conn {
	//nolint:gosec,nolintlint // G118: cancel stored in conn struct, called during shutdown
	ctx, cancel := context.WithCancel(ctx)

	o := defaultConnOptions()
	for _, opt := range opts {
		opt(&o)
	}

	var slots chan struct{}
	if o.concurrency > 0 {
		slots = make(chan struct{}, o.concurrency)
	}

	c := &conn{
		cancel:         cancel,
		stream:         stream,
		handler:        o.handler,
		logger:         o.logger,
		slots:          slots,
		outgoing:       make(chan any),
		flush:          make(chan struct{}),
		drained:        make(chan struct{}),
		closing:        make(chan struct{}),
		done:           make(chan struct{}),
		shutdownOnce:   sync.Once{},
		termErr:        nil,
		streamCloseErr: nil,
		wg:             sync.WaitGroup{},
		inflight:       make(map[string]chan *response),
		closed:         false,
		active:         0,
		draining:       false,
		drainedOnce:    sync.Once{},
		mu:             sync.Mutex{},
	}

	go c.run(ctx)

	return c
}

// Call sends a request and waits for a response. Pass nil for params to omit the field.
func (c *conn) Call(ctx context.Context, method string, params any) (Response, error) {
	c.addActive(1)
	defer c.addActive(-1)

	id := uuid.NewString()

	req, err := newRequest(id, method, params)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	respMap := map[string]chan *response{id: make(chan *response, 1)}

	if err := c.registerRequests(respMap); err != nil {
		return nil, err
	}

	defer func() {
		c.mu.Lock()
		delete(c.inflight, id)
		c.mu.Unlock()
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck
	case <-c.closing:
		return nil, c.termErr
	case c.outgoing <- req:
		c.log(ctx, "request sent", "method", method, "id", id)
	}

	_, resp, err := c.receiveResponse(ctx, respMap)

	return resp, err
}

// Batch sends multiple request items as a single batch and waits for a response, if applicable.
func (c *conn) Batch(ctx context.Context, items ...BatchItem) ([]Response, error) {
	c.addActive(1)
	defer c.addActive(-1)

	if len(items) == 0 {
		return nil, errors.New("batch is empty")
	}

	reqs, respChans, idxMap, err := c.buildBatch(items)
	if err != nil {
		return nil, err
	}

	defer func() {
		c.mu.Lock()

		for id := range respChans {
			delete(c.inflight, id)
		}

		c.mu.Unlock()
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck
	case <-c.closing:
		return nil, c.termErr
	case c.outgoing <- reqs:
		c.log(ctx, "batch sent", "items", len(reqs))
	}

	if len(respChans) == 0 {
		return nil, nil
	}

	responses := make([]Response, len(items))

	return responses, c.collectBatchResponses(ctx, responses, idxMap, respChans)
}

// Notify sends a notification. Pass nil for params to omit the field.
func (c *conn) Notify(ctx context.Context, method string, params any) error {
	c.addActive(1)
	defer c.addActive(-1)

	select {
	case <-c.closing:
		return c.termErr
	default:
	}

	req, err := newRequest(nil, method, params)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}

	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck
	case <-c.closing:
		return c.termErr
	case c.outgoing <- req:
		c.log(ctx, "notification sent", "method", method)

		return nil
	}
}

// Shutdown closes the connection once handlers and outbound calls have finished.
func (c *conn) Shutdown(ctx context.Context) error {
	select {
	case <-c.closing:
		return c.termErr
	default:
	}

	c.mu.Lock()
	c.draining = true
	c.mu.Unlock()
	c.addActive(0)

	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck
	case <-c.closing:
		return c.termErr
	case <-c.drained:
	}

	// The writer only receives once earlier messages have been written.
	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck
	case <-c.closing:
		return c.termErr
	case c.flush <- struct{}{}:
	}

	return c.Close(ctx)
}

// Close shuts down the connection without waiting for handlers to return.
func (c *conn) Close(_ context.Context) error {
	c.shutdown(ErrClosed)

	return c.streamCloseErr
}

// Done returns a channel that closes when the connection has fully shut down.
// Use [Conn.Err] to retrieve the terminal error.
func (c *conn) Done() <-chan struct{} {
	return c.done
}

// Err returns the terminal error, or nil if the connection is still running.
// Check [Conn.Done] first; Err is only valid after [Conn.Done] closes.
func (c *conn) Err() error {
	select {
	case <-c.done:
		return c.termErr
	default:
		return nil
	}
}

// addActive adjusts the active count, signalling drained if it is zero while draining.
func (c *conn) addActive(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.active += n
	if c.draining && c.active == 0 {
		c.drainedOnce.Do(func() { close(c.drained) })
	}
}

// acquireHandler returns the handler for a message of n requests, its slots, and a
// release func to call n+1 times: once per handler, and once when the replies are sent.
func (c *conn) acquireHandler(n int) (Handler, chan struct{}, func()) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.draining {
		return HandlerFunc(rejectShuttingDown), nil, func() {}
	}

	c.active += n + 1

	return c.handler, c.slots, func() { c.addActive(-1) }
}

// acquireSlot waits for a free slot. It returns false if ctx is cancelled.
func acquireSlot(ctx context.Context, slots chan<- struct{}) bool {
	if slots == nil {
		return true
	}

	select {
	case <-ctx.Done():
		return false
	case slots <- struct{}{}:
		// Both cases may have been ready. The slot isn't needed once ctx is cancelled.
		return ctx.Err() == nil
	}
}

func releaseSlot(slots <-chan struct{}) {
	if slots != nil {
		<-slots
	}
}

func rejectShuttingDown(ctx context.Context, _ Request, reply Replier, _ Conn) error {
	return reply(ctx, NewError(ShuttingDown, "shutting down", nil))
}

// log emits a Debug log entry if a logger is configured.
func (c *conn) log(ctx context.Context, msg string, args ...any) {
	if c.logger != nil {
		c.logger.DebugContext(ctx, msg, args...)
	}
}

// buildBatch creates the requests, response channels, and index mappings required to properly route responses back to
// their corresponding requests in a Batch call.
func (c *conn) buildBatch(items []BatchItem) ([]*request, map[string]chan *response, map[string]int, error) {
	reqs := make([]*request, len(items))
	respChans := make(map[string]chan *response)
	idxMap := make(map[string]int)

	for i, item := range items {
		var id any

		if !item.isNotif {
			uid := uuid.NewString()
			id = uid
			respCh := make(chan *response, 1)
			respChans[uid] = respCh
			idxMap[uid] = i
		}

		req, err := newRequest(id, item.method, item.params)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("creating request: %w", err)
		}

		reqs[i] = req
	}

	return reqs, respChans, idxMap, c.registerRequests(respChans)
}

// collectBatchResponses fills in the responses array with the corresponding response by index.
func (c *conn) collectBatchResponses(
	ctx context.Context,
	responses []Response,
	idxMap map[string]int,
	respChans map[string]chan *response,
) error {
	for len(respChans) > 0 {
		id, resp, err := c.receiveResponse(ctx, respChans)
		if err != nil {
			return err
		}

		responses[idxMap[id]] = resp
	}

	return nil
}

// receiveResponse returns a single response and its corresponding request id from the given response channels.
// note: this function will remove the entry from the map on success.
func (c *conn) receiveResponse(ctx context.Context, respChans map[string]chan *response) (string, *response, error) {
	for id, ch := range respChans {
		select {
		case <-ctx.Done():
			return "", nil, ctx.Err() //nolint:wrapcheck
		case <-c.closing:
			return "", nil, c.termErr
		case resp := <-ch:
			c.log(ctx, "response received", "id", id)

			delete(respChans, id)

			return id, resp, nil
		}
	}

	return "", nil, errors.New("no response channels available")
}

// registerRequests registers requests in the inflight map. It holds mu for
// the duration so that the closed check and the map insertions are a single
// critical section, eliminating the TOCTOU window against shutdown.
func (c *conn) registerRequests(reqs map[string]chan *response) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return c.termErr
	}

	maps.Copy(c.inflight, reqs)

	return nil
}

// shutdown initiates connection shutdown. The first error recorded becomes
// the terminal error. It is safe to call concurrently.
func (c *conn) shutdown(err error) {
	c.shutdownOnce.Do(func() {
		c.mu.Lock()
		c.termErr = err
		c.closed = true
		clear(c.inflight)
		c.mu.Unlock()

		close(c.closing)
		c.cancel()
		c.streamCloseErr = c.stream.Close()
	})
}

// run manages the connection lifecycle. It exits when ctx is cancelled, a read error occurs,
// or a write error occurs, then waits for all handler goroutines to finish before closing done.
func (c *conn) run(ctx context.Context) {
	defer func() {
		c.wg.Wait()
		close(c.done)
	}()

	readDone := make(chan error, 1)
	writeDone := make(chan error, 1)

	//nolint:mnd // read and write goroutines
	c.wg.Add(2)

	go c.read(ctx, readDone)
	go c.write(ctx, writeDone)

	select {
	case <-ctx.Done():
		c.shutdown(ctx.Err())
	case err := <-readDone:
		c.shutdown(fmt.Errorf("read: %w", err))
	case err := <-writeDone:
		c.shutdown(fmt.Errorf("write: %w", err))
	}
}

// partialMessage classifies an incoming message without full deserialization.
type partialMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

func (m *partialMessage) isResponse() bool {
	return m.Method == "" && (m.ID != nil || m.Result != nil || m.Error != nil)
}

func (m *partialMessage) id() any {
	if m.ID == nil {
		return nil
	}

	return m.ID
}

// parseMessage parses a single message. It returns exactly one of a request,
// a response, or an InvalidRequest error response to send to the peer.
// Malformed responses yield all nil and are dropped.
func parseMessage(raw json.RawMessage) (*request, *response, *response) {
	var m partialMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, nil, newInvalidRequest(nil)
	}

	if m.isResponse() {
		resp := new(response)
		if m.JSONRPC != version || json.Unmarshal(raw, resp) != nil {
			return nil, nil, nil
		}

		return nil, resp, nil
	}

	req := new(request)
	if m.JSONRPC != version || m.Method == "" || json.Unmarshal(raw, req) != nil {
		return nil, nil, newInvalidRequest(m.id())
	}

	return req, nil, nil
}

func newInvalidRequest(id any) *response {
	// Cannot fail without error data.
	resp, _ := newErrorResponse(id, NewError(InvalidRequest, "Invalid Request", nil))

	return resp
}

// splitBatch returns the elements of raw if it is a batch, or raw itself otherwise.
func splitBatch(raw json.RawMessage) ([]json.RawMessage, bool) {
	trimmed := bytes.TrimLeft(raw, " \t\r\n")
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return []json.RawMessage{raw}, false
	}

	var elems []json.RawMessage

	_ = json.Unmarshal(raw, &elems) // raw is valid JSON, so an array always unmarshals

	return elems, true
}

// dispatchRaw parses raw, which may be a batch, and dispatches its requests
// and responses. Invalid requests are answered with InvalidRequest.
func (c *conn) dispatchRaw(ctx context.Context, raw json.RawMessage) {
	elems, isBatch := splitBatch(raw)

	var (
		requests  []*request
		responses []*response
		invalid   []any
	)

	for _, elem := range elems {
		req, resp, errResp := parseMessage(elem)

		switch {
		case req != nil:
			requests = append(requests, req)
		case resp != nil:
			responses = append(responses, resp)
		case errResp != nil:
			invalid = append(invalid, errResp)
		}
	}

	if len(elems) == 0 {
		invalid = append(invalid, newInvalidRequest(nil))
		isBatch = false
	}

	if len(responses) > 0 {
		c.wg.Add(1)

		go c.handleResponses(ctx, responses)
	}

	if len(requests) > 0 || len(invalid) > 0 {
		c.wg.Add(1)

		go c.handleRequests(ctx, requests, invalid, isBatch)
	}
}

// read dispatches incoming messages until ctx is cancelled or an error occurs.
func (c *conn) read(ctx context.Context, errChan chan<- error) {
	defer c.wg.Done()

	for {
		select {
		case <-ctx.Done():
			errChan <- ctx.Err()

			return

		default:
			var raw json.RawMessage
			if err := c.stream.Read(&raw); err != nil {
				errChan <- fmt.Errorf("stream read: %w", err)

				return
			}

			c.dispatchRaw(ctx, raw)
		}
	}
}

// write sends outgoing messages until ctx is cancelled or an error occurs.
func (c *conn) write(ctx context.Context, errChan chan<- error) {
	defer c.wg.Done()

	for {
		select {
		case <-ctx.Done():
			errChan <- ctx.Err()

			return
		case <-c.flush:
		case msg := <-c.outgoing:
			if err := c.stream.Write(msg); err != nil {
				errChan <- fmt.Errorf("stream write: %w", err)

				return
			}
		}
	}
}

// handleRequests invokes the handler for each incoming request. Each handler runs
// in its own goroutine tracked by c.wg so it may outlive handleRequests itself.
// Responses, plus any invalid-request errors, are collected and sent as soon as every
// handler has replied, without waiting for handlers to return. If a handler returns a
// [*ShouldCloseError], the connection is closed.
func (c *conn) handleRequests(ctx context.Context, requests []*request, invalid []any, isBatch bool) {
	defer c.wg.Done()

	handler, slots, release := c.acquireHandler(len(requests))
	defer release()

	// Count how many requests will produce a response (non-notifications have a non-nil id).
	expectedResponses := 0

	for _, req := range requests {
		if req.ID() != nil {
			expectedResponses++
		}
	}

	sink := make(chan any, expectedResponses)

	for _, req := range requests {
		if !acquireSlot(ctx, slots) {
			return
		}

		c.wg.Go(func() {
			defer release()
			defer releaseSlot(slots)

			c.serveRequest(ctx, handler, req, sink)
		})
	}

	out := c.collectReplies(ctx, expectedResponses, sink)
	if out == nil {
		return
	}

	out = append(out, invalid...)
	if len(out) == 0 {
		return
	}

	var msg any
	if isBatch {
		msg = out
	} else {
		msg = out[0]
	}

	select {
	case <-ctx.Done():
	case c.outgoing <- msg:
	}
}

// serveRequest invokes handler for req, ensuring that a reply is sent to sink.
func (c *conn) serveRequest(ctx context.Context, handler Handler, req *request, sink chan<- any) {
	c.log(ctx, "request received", "method", req.Method(), "id", req.ID())

	reply := c.replier(req.ID(), sink)

	defer func() {
		if r := recover(); r != nil {
			c.log(ctx, "handler panic", "method", req.Method(), "id", req.ID(),
				"panic", r, "stack", string(debug.Stack()))

			_ = reply(ctx, NewError(InternalError, "Internal error", nil))
		}
	}()

	err := handler.ServeRPC(ctx, req, reply, c)
	if closeErr := new(ShouldCloseError); errors.As(err, &closeErr) {
		c.shutdown(fmt.Errorf("handler error: %w", err))

		return
	}

	if err != nil {
		c.log(ctx, "handler error", "method", req.Method(), "id", req.ID(), "error", err)
	}

	// No-op if the handler already replied.
	_ = reply(ctx, NewError(InternalError, "Internal error", nil))
}

// collectReplies waits for count reply values to arrive on sink, returning them
// in arrival order. Returns nil immediately if ctx is cancelled. Selecting on
// ctx.Done() (not c.done) allows a handler that calls shutdown — which cancels
// ctx — to unblock this function before c.done is closed.
func (c *conn) collectReplies(ctx context.Context, count int, sink <-chan any) []any {
	out := make([]any, 0, count)

	for range count {
		select {
		case <-ctx.Done():
			return nil
		case resp := <-sink:
			out = append(out, resp)
		}
	}

	return out
}

// handleResponses routes an incoming responses to the waiting [Conn.Call]
// or [Conn.Batch] goroutine.
// Unknown IDs and non-string IDs are dropped; uncorrelated error responses are logged.
func (c *conn) handleResponses(ctx context.Context, responses []*response) {
	defer c.wg.Done()

	for _, resp := range responses {
		id, ok := resp.ID().(string)
		if !ok {
			if resp.Failed() {
				c.log(ctx, "uncorrelated error response", "id", resp.ID(),
					"code", resp.Error().Code(), "message", resp.Error().Message())
			}

			continue
		}

		// Delete under the write lock so only one goroutine can claim the channel.
		// A duplicate response arriving concurrently will find the entry already
		// gone and return without sending. Call's deferred delete becomes a no-op.
		c.mu.Lock()
		ch, ok := c.inflight[id]
		delete(c.inflight, id)
		c.mu.Unlock()

		if ok {
			select {
			case <-ctx.Done():
				return
			case ch <- resp:
			}
		}
	}
}

// replier returns a [Replier] bound to the request ID.
// Notifications (id == nil) return a no-op.
// The returned Replier returns [ErrReplied] once a result has been marshaled.
func (c *conn) replier(id any, sink chan<- any) Replier {
	if id == nil {
		return func(context.Context, any) error { return nil }
	}

	var (
		mu      sync.Mutex
		replied bool
	)

	return func(ctx context.Context, result any) error {
		mu.Lock()
		defer mu.Unlock()

		if replied {
			return ErrReplied
		}

		var (
			resp *response
			err  error
		)

		if jerr, ok := result.(Error); ok {
			resp, err = newErrorResponse(id, jerr)
		} else if data, mErr := json.Marshal(&result); mErr != nil {
			err = fmt.Errorf("marshalling result: %w", mErr)
		} else {
			resp = newResponse(id, data)
		}

		if err != nil {
			return err
		}

		replied = true

		c.log(ctx, "response sent", "id", id)

		// sink has capacity for every reply, so this never blocks.
		sink <- resp

		return nil
	}
}
