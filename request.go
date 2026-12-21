package jsonrpc2

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// version is the JSON-RPC protocol version.
const version = "2.0"

type requestObj struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitzero"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitzero"`
}

// Request represents an incoming request or notification.
// Notifications have a nil ID.
type Request interface {
	// ID returns the request identifier, or nil for a notification.
	// An explicit null id is returned as json.RawMessage("null").
	// Numeric IDs are returned as [json.Number].
	ID() any

	// Method returns the method name.
	Method() string

	// Params returns the raw JSON params, or nil if absent.
	Params() json.RawMessage
}

type request struct {
	obj requestObj
}

var _ Request = (*request)(nil)

func (r *request) ID() any {
	return r.obj.ID
}

func (r *request) Method() string {
	return r.obj.Method
}

func (r *request) Params() json.RawMessage {
	return r.obj.Params
}

func (r *request) MarshalJSON() ([]byte, error) {
	data, err := json.Marshal(r.obj)
	if err != nil {
		return nil, fmt.Errorf("marshalling request: %w", err)
	}

	return data, nil
}

func (r *request) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	if err := dec.Decode(&r.obj); err != nil {
		return fmt.Errorf("unmarshalling request: %w", err)
	}

	if r.obj.ID == nil {
		var probe struct {
			ID json.RawMessage `json:"id"`
		}

		if json.Unmarshal(data, &probe) == nil && probe.ID != nil {
			r.obj.ID = probe.ID
		}
	}

	return nil
}

func newRequest(id any, method string, params any) (*request, error) {
	var rawParams json.RawMessage

	if params != nil {
		var err error

		rawParams, err = json.Marshal(&params)
		if err != nil {
			return nil, fmt.Errorf("marshalling params: %w", err)
		}
	}

	return &request{requestObj{
		JSONRPC: version,
		ID:      id,
		Method:  method,
		Params:  rawParams,
	}}, nil
}
