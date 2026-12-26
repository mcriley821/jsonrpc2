package jsonrpc2_test

import (
	"context"
	"encoding/json"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mcriley821/jsonrpc2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type spyLogger struct {
	mu      sync.Mutex
	entries []string
}

func (s *spyLogger) DebugContext(_ context.Context, msg string, _ ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.entries = append(s.entries, msg)
}

func (s *spyLogger) messages() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]string, len(s.entries))
	copy(out, s.entries)

	return out
}

func getTestConnWithLogger(t *testing.T, handler jsonrpc2.Handler, logger jsonrpc2.Logger) (jsonrpc2.Conn, net.Conn) {
	t.Helper()

	s, p := newTestStream(t)
	stream := jsonrpc2.NewStream(s)
	require.NotNil(t, stream)
	t.Cleanup(func() { _ = stream.Close() })

	conn := jsonrpc2.NewConn(t.Context(), stream,
		jsonrpc2.WithHandler(handler),
		jsonrpc2.WithLogger(logger),
	)
	require.NotNil(t, conn)
	t.Cleanup(func() { _ = conn.Close(t.Context()) })

	return conn, p
}

func TestWithLogger_CallLogsRequestSentAndResponseReceived(t *testing.T) {
	t.Parallel()

	spy := &spyLogger{mu: sync.Mutex{}, entries: nil}
	conn, p := getTestConnWithLogger(t, assertNotCalledHandler(t), spy)

	idCh := make(chan any, 1)

	errCh := make(chan error, 1)
	go pipeRespond(t, p, idCh, errCh, nil)

	_, err := conn.Call(t.Context(), "ping", nil)
	require.NoError(t, err)

	select {
	case err := <-errCh:
		require.FailNow(t, err.Error())
	case <-idCh:
	}

	msgs := spy.messages()
	assert.Contains(t, msgs, "request sent")
	assert.Contains(t, msgs, "response received")
}

func TestWithLogger_NotifyLogsNotificationSent(t *testing.T) {
	t.Parallel()

	spy := &spyLogger{mu: sync.Mutex{}, entries: nil}
	conn, p := getTestConnWithLogger(t, assertNotCalledHandler(t), spy)

	notifCh := make(chan []byte, 1)

	errCh := make(chan error, 1)
	go pipeNotif(t, p, notifCh, errCh)

	err := conn.Notify(t.Context(), "event", nil)
	require.NoError(t, err)

	select {
	case err := <-errCh:
		require.FailNow(t, err.Error())
	case <-notifCh:
	}

	assert.Contains(t, spy.messages(), "notification sent")
}

func TestWithLogger_ServerSideLogsRequestReceivedAndResponseSent(t *testing.T) {
	t.Parallel()

	handlerDone := make(chan struct{})

	handler := jsonrpc2.HandlerFunc(
		func(ctx context.Context, _ jsonrpc2.Request, reply jsonrpc2.Replier, _ jsonrpc2.Conn) error {
			defer close(handlerDone)

			return reply(ctx, "ok")
		},
	)

	spy := &spyLogger{mu: sync.Mutex{}, entries: nil}

	_, p := getTestConnWithLogger(t, handler, spy)

	_, err := p.Write([]byte(`{"jsonrpc":"2.0","id":"1","method":"doSomething"}`))
	require.NoError(t, err)

	var raw json.RawMessage
	require.NoError(t, json.NewDecoder(p).Decode(&raw))

	select {
	case <-t.Context().Done():
		require.FailNow(t, "handler did not complete")
	case <-handlerDone:
	}

	msgs := spy.messages()
	assert.Contains(t, msgs, "request received")
	assert.Contains(t, msgs, "response sent")
}

func TestWithLogger_NilLogger_NoPanic(t *testing.T) {
	t.Parallel()

	conn, p := getTestConn(t, assertNotCalledHandler(t))

	idCh := make(chan any, 1)

	errCh := make(chan error, 1)
	go pipeRespond(t, p, idCh, errCh, nil)

	assert.NotPanics(t, func() {
		_, _ = conn.Call(t.Context(), "ping", nil)
	})
}

func TestWithLogger_LogsUncorrelatedErrorResponse(t *testing.T) {
	t.Parallel()

	spy := &spyLogger{mu: sync.Mutex{}, entries: nil}
	_, p := getTestConnWithLogger(t, assertNotCalledHandler(t), spy)

	_, err := p.Write([]byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"Parse error"}}`))
	require.NoError(t, err)

	assert.Eventually(t, func() bool {
		return slices.Contains(spy.messages(), "uncorrelated error response")
	}, time.Second, 10*time.Millisecond)
}

func getTestConnWithConcurrency(t *testing.T, n int, handler jsonrpc2.HandlerFunc) (jsonrpc2.Conn, net.Conn) {
	t.Helper()

	s, p := newTestStream(t)
	conn := jsonrpc2.NewConn(t.Context(), jsonrpc2.NewStream(s),
		jsonrpc2.WithHandler(handler),
		jsonrpc2.WithConcurrency(n),
	)

	t.Cleanup(func() { _ = conn.Close(t.Context()) })
	require.NoError(t, p.SetDeadline(time.Now().Add(5*time.Second)))

	return conn, p
}

func TestWithConcurrency_LimitsHandlers(t *testing.T) {
	t.Parallel()

	started := make(chan struct{}, 4)
	release := make(chan struct{})

	_, p := getTestConnWithConcurrency(t, 2,
		func(ctx context.Context, _ jsonrpc2.Request, reply jsonrpc2.Replier, _ jsonrpc2.Conn) error {
			started <- struct{}{}

			<-release

			return reply(ctx, "ok")
		})

	_, err := p.Write([]byte(`[{"jsonrpc":"2.0","id":"1","method":"a"},{"jsonrpc":"2.0","id":"2","method":"a"},` +
		`{"jsonrpc":"2.0","id":"3","method":"a"}]{"jsonrpc":"2.0","method":"a"}`))
	require.NoError(t, err)

	for range 2 {
		<-started
		<-started

		select {
		case <-started:
			require.FailNow(t, "limit exceeded")
		case <-time.After(20 * time.Millisecond):
		}

		release <- struct{}{}

		release <- struct{}{}
	}

	var resps []json.RawMessage
	require.NoError(t, json.NewDecoder(p).Decode(&resps))
	assert.Len(t, resps, 3)
}

func TestWithConcurrency_HandlerCanCallWhenFull(t *testing.T) {
	t.Parallel()

	_, p := getTestConnWithConcurrency(t, 1,
		func(ctx context.Context, req jsonrpc2.Request, reply jsonrpc2.Replier, conn jsonrpc2.Conn) error {
			if req.Method() == "call" {
				if _, err := conn.Call(ctx, "peer", nil); err != nil {
					return err //nolint:wrapcheck
				}
			}

			return reply(ctx, "ok")
		})

	dec := json.NewDecoder(p)

	var msg struct {
		ID string `json:"id"`
	}

	_, err := p.Write([]byte(`{"jsonrpc":"2.0","id":"1","method":"call"}`))
	require.NoError(t, err)
	require.NoError(t, dec.Decode(&msg))

	// The second request is queued ahead of the response the handler needs.
	_, err = p.Write([]byte(`{"jsonrpc":"2.0","id":"2","method":"queued"}` +
		`{"jsonrpc":"2.0","id":"` + msg.ID + `","result":"ok"}`))
	require.NoError(t, err)

	ids := make([]string, 0, 2)

	for range 2 {
		require.NoError(t, dec.Decode(&msg))
		ids = append(ids, msg.ID)
	}

	assert.ElementsMatch(t, []string{"1", "2"}, ids)
}

func TestWithConcurrency_CloseWhileQueued(t *testing.T) {
	t.Parallel()

	started := make(chan struct{}, 1)

	conn, p := getTestConnWithConcurrency(t, 1,
		func(ctx context.Context, _ jsonrpc2.Request, _ jsonrpc2.Replier, _ jsonrpc2.Conn) error {
			started <- struct{}{}

			<-ctx.Done()

			return nil
		})

	_, err := p.Write([]byte(`[{"jsonrpc":"2.0","method":"a"},{"jsonrpc":"2.0","method":"a"}]`))
	require.NoError(t, err)
	<-started

	require.NoError(t, conn.Close(t.Context()))

	select {
	case <-conn.Done():
	case <-time.After(5 * time.Second):
		require.FailNow(t, "connection did not shut down")
	}

	assert.Empty(t, started, "queued handler ran after close")
}

func TestWithConcurrency_ShutdownDrainsQueued(t *testing.T) {
	t.Parallel()

	started := make(chan struct{}, 2)
	release := make(chan struct{})

	conn, p := getTestConnWithConcurrency(t, 1,
		func(ctx context.Context, _ jsonrpc2.Request, reply jsonrpc2.Replier, _ jsonrpc2.Conn) error {
			started <- struct{}{}

			<-release

			return reply(ctx, "ok")
		})

	_, err := p.Write([]byte(`[{"jsonrpc":"2.0","id":"1","method":"a"},{"jsonrpc":"2.0","id":"2","method":"a"}]`))
	require.NoError(t, err)
	<-started

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, conn.Shutdown(canceled), context.Canceled)

	dec := json.NewDecoder(p)

	// Rejections don't wait for a slot.
	_, err = p.Write([]byte(`{"jsonrpc":"2.0","id":"3","method":"late"}`))
	require.NoError(t, err)

	var late struct {
		ID string `json:"id"`
	}

	require.NoError(t, dec.Decode(&late))
	assert.Equal(t, "3", late.ID)

	shutdownErr := make(chan error, 1)

	go func() { shutdownErr <- conn.Shutdown(t.Context()) }()

	close(release)

	var resps []json.RawMessage
	require.NoError(t, dec.Decode(&resps))
	assert.Len(t, resps, 2)
	require.NoError(t, <-shutdownErr)
}
