package mcp

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mark3labs/mcp-go/client/transport"
	mcpsdk "github.com/mark3labs/mcp-go/mcp"
)

type LogEntry struct {
	At         time.Time
	Direction  string // send / receive / error
	Method     string
	RequestID  string
	Payload    json.RawMessage
	Error      string
	DurationMS int64
}

type loggingTransport struct {
	inner transport.Interface
	onLog func(LogEntry)
}

func (t *loggingTransport) Start(ctx context.Context) error {
	return t.inner.Start(ctx)
}

func (t *loggingTransport) SendRequest(ctx context.Context, req transport.JSONRPCRequest) (*transport.JSONRPCResponse, error) {
	t.logRequest(req)
	start := time.Now()
	resp, err := t.inner.SendRequest(ctx, req)
	t.logResponse(req, resp, err, time.Since(start))
	return resp, err
}

func (t *loggingTransport) SendNotification(ctx context.Context, n mcpsdk.JSONRPCNotification) error {
	t.logNotification(n, "send")
	start := time.Now()
	err := t.inner.SendNotification(ctx, n)
	if err != nil {
		t.log(LogEntry{At: time.Now(), Direction: "error", Method: n.Method, Error: err.Error(), DurationMS: time.Since(start).Milliseconds()})
	}
	return err
}

func (t *loggingTransport) SetNotificationHandler(handler func(mcpsdk.JSONRPCNotification)) {
	t.inner.SetNotificationHandler(func(n mcpsdk.JSONRPCNotification) {
		t.logNotification(n, "receive")
		handler(n)
	})
}

func (t *loggingTransport) SetRequestHandler(handler transport.RequestHandler) {
	if b, ok := t.inner.(transport.BidirectionalInterface); ok {
		b.SetRequestHandler(func(ctx context.Context, req transport.JSONRPCRequest) (*transport.JSONRPCResponse, error) {
			t.logRequest(req)
			start := time.Now()
			resp, err := handler(ctx, req)
			t.logResponse(req, resp, err, time.Since(start))
			return resp, err
		})
	}
}

func (t *loggingTransport) SetProtocolVersion(version string) {
	if h, ok := t.inner.(transport.HTTPConnection); ok {
		h.SetProtocolVersion(version)
	}
}

func (t *loggingTransport) Close() error { return t.inner.Close() }
func (t *loggingTransport) GetSessionId() string {
	return t.inner.GetSessionId()
}

func (t *loggingTransport) logRequest(req transport.JSONRPCRequest) {
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": req.ID, "method": req.Method, "params": req.Params,
	})
	t.log(LogEntry{At: time.Now(), Direction: "send", Method: req.Method,
		RequestID: requestIDString(req.ID), Payload: payload})
}

func (t *loggingTransport) logResponse(req transport.JSONRPCRequest, resp *transport.JSONRPCResponse, err error, d time.Duration) {
	if err != nil {
		t.log(LogEntry{At: time.Now(), Direction: "error", Method: req.Method,
			RequestID: requestIDString(req.ID), Error: err.Error(), DurationMS: d.Milliseconds()})
		return
	}
	payload, _ := json.Marshal(resp)
	t.log(LogEntry{At: time.Now(), Direction: "receive", Method: req.Method,
		RequestID: requestIDString(req.ID), Payload: payload, DurationMS: d.Milliseconds()})
}

func (t *loggingTransport) logNotification(n mcpsdk.JSONRPCNotification, direction string) {
	payload, _ := json.Marshal(n)
	t.log(LogEntry{At: time.Now(), Direction: direction, Method: n.Method, Payload: payload})
}

func (t *loggingTransport) log(e LogEntry) {
	if t.onLog != nil {
		t.onLog(e)
	}
}

func requestIDString(id mcpsdk.RequestId) string {
	b, _ := json.Marshal(id)
	var s string
	if json.Unmarshal(b, &s) == nil {
		return s
	}
	return string(b)
}
