package jsonrpc2

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Stream encodes and decodes JSON messages.
// Each Read/Write call exchanges one complete JSON value.
// Errors are fatal and cause [Conn] to close.
type Stream interface {
	// Read decodes one JSON value into v.
	Read(v any) error

	// Write encodes and sends one JSON value.
	Write(obj any) error

	// Close closes the underlying transport. It must unblock any pending Read,
	// or [Conn] shutdown will not complete.
	Close() error
}

// ErrMessageTooLarge is returned by a [Stream] when an incoming message exceeds
// the size set with [WithMaxMessageSize].
var ErrMessageTooLarge = errors.New("message too large")

// StreamOption configures a [Stream] created by [NewStream].
type StreamOption func(*encoderStream)

// WithMaxMessageSize limits the size in bytes of each incoming message,
// including its trailing newline. Exceeding it closes the [Conn].
// A value <= 0 (the default) means unlimited.
func WithMaxMessageSize(n int64) StreamOption {
	return func(s *encoderStream) {
		s.maxSize = n
	}
}

type encoderStream struct {
	stream  io.ReadWriteCloser
	decoder *json.Decoder
	encoder *json.Encoder
	maxSize int64
	limit   *io.LimitedReader // nil if unlimited
}

var _ Stream = (*encoderStream)(nil)

// NewStream creates a [Stream] over stream for newline-delimited JSON.
// Closing stream must unblock a pending Read (not the case for e.g. [os.Stdin]),
// otherwise [Conn.Done] never closes.
func NewStream(stream io.ReadWriteCloser, opts ...StreamOption) Stream {
	s := &encoderStream{stream, nil, json.NewEncoder(stream), 0, nil}

	for _, opt := range opts {
		opt(s)
	}

	var reader io.Reader = stream
	if s.maxSize > 0 {
		s.limit = &io.LimitedReader{R: stream, N: s.maxSize}
		reader = s.limit
	}

	s.decoder = json.NewDecoder(reader)

	return s
}

func (s *encoderStream) Read(v any) error {
	if s.limit != nil {
		s.limit.N = s.maxSize
	}

	if err := s.decoder.Decode(v); err != nil {
		if s.limit != nil && s.limit.N == 0 {
			err = ErrMessageTooLarge
		}

		return fmt.Errorf("decoding object: %w", err)
	}

	return nil
}

func (s *encoderStream) Write(v any) error {
	if err := s.encoder.Encode(v); err != nil {
		return fmt.Errorf("encoding object: %w", err)
	}

	return nil
}

func (s *encoderStream) Close() error {
	if err := s.stream.Close(); err != nil {
		return fmt.Errorf("closing: %w", err)
	}

	return nil
}
