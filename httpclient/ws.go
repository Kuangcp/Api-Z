package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type WSFrameType int

const (
	WSText WSFrameType = iota + 1
	WSBinary
)

type WSFrame struct {
	Type WSFrameType
	Data []byte
	At   time.Time
}

// WSControl is a ping/pong control frame event. coder/websocket
// handles control frames internally, so they never surface via Read;
// the dial callbacks forward them here for the message log.
type WSControl struct {
	Type    string
	Payload []byte
	At      time.Time
}

type WSDialOptions struct {
	URL              string
	Headers          []Header
	Subprotocols     []string
	Origin           string
	Compression      bool
	HandshakeTimeout time.Duration
	ReadLimit        int64
	// UseCookies lets the client jar send saved cookies during the handshake.
	UseCookies bool
}

type WSHandshakeInfo struct {
	Status  int
	Headers []string
}

type WSConn struct {
	conn *websocket.Conn
	resp WSHandshakeInfo
	// controls carries inbound ping/pong events; buffered and lossy so
	// the library's synchronous read loop never blocks on the UI log.
	controls chan WSControl

	mu        sync.Mutex
	pingCount int
	pongCount int
	lastRTT   time.Duration
}

type WSDialError struct {
	Status int
	Body   string
	Err    error
}

func (e *WSDialError) Error() string {
	if e.Status > 0 {
		if e.Body = strings.TrimSpace(e.Body); e.Body != "" {
			return fmt.Sprintf("WebSocket 握手失败：HTTP %d：%s", e.Status, e.Body)
		}
		return fmt.Sprintf("WebSocket 握手失败：HTTP %d", e.Status)
	}
	return "WebSocket 握手失败：" + e.Err.Error()
}

func (e *WSDialError) Unwrap() error { return e.Err }

func (c *Client) DialWS(ctx context.Context, opts WSDialOptions) (*WSConn, error) {
	if c == nil || c.hc == nil {
		return nil, errors.New("http client 未初始化")
	}
	if strings.TrimSpace(opts.URL) == "" {
		return nil, errors.New("WebSocket URL 为空")
	}
	if opts.HandshakeTimeout <= 0 {
		opts.HandshakeTimeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, opts.HandshakeTimeout)
	defer cancel()
	headers := wsHeaders(opts.Headers)
	if opts.Origin != "" {
		headers.Set("Origin", opts.Origin)
	}
	mode := websocket.CompressionDisabled
	if opts.Compression {
		mode = websocket.CompressionContextTakeover
	}
	controls := make(chan WSControl, 64)
	pushControl := func(typ string, payload []byte) {
		select {
		case controls <- WSControl{Type: typ, Payload: payload, At: time.Now()}:
		default:
		}
	}
	httpClient := c.hc
	if !opts.UseCookies {
		httpClient = httpClientWithoutJar(httpClient)
	}
	conn, resp, err := websocket.Dial(ctx, opts.URL, &websocket.DialOptions{
		HTTPClient:      httpClient,
		HTTPHeader:      headers,
		Subprotocols:    opts.Subprotocols,
		CompressionMode: mode,
		OnPingReceived: func(ctx context.Context, payload []byte) bool {
			pushControl("ping", payload)
			return true
		},
		OnPongReceived: func(ctx context.Context, payload []byte) {
			pushControl("pong", payload)
		},
	})
	if err != nil {
		we := &WSDialError{Err: err}
		if resp != nil {
			we.Status = resp.StatusCode
			if resp.Body != nil {
				body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
				we.Body = string(body)
			}
		}
		return nil, we
	}
	if resp == nil {
		return nil, errors.New("WebSocket 握手未返回响应")
	}
	info := WSHandshakeInfo{Status: resp.StatusCode}
	for k, values := range resp.Header {
		for _, v := range values {
			info.Headers = append(info.Headers, k+": "+v)
		}
	}
	if opts.ReadLimit > 0 {
		conn.SetReadLimit(opts.ReadLimit)
	}
	wc := &WSConn{conn: conn, resp: info, controls: controls}
	return wc, nil
}

func wsHeaders(in []Header) http.Header {
	h := http.Header{}
	for _, item := range in {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		switch strings.ToLower(name) {
		case "host", "connection", "upgrade", "content-length", "transfer-encoding",
			"sec-websocket-key", "sec-websocket-version", "sec-websocket-extensions",
			"sec-websocket-protocol", "sec-websocket-accept":
			continue
		}
		h.Add(name, item.Value)
	}
	return h
}

// Controls returns inbound ping/pong events. It never blocks: the
// channel is buffered and drops events when the reader is behind.
func (c *WSConn) Controls() <-chan WSControl {
	if c == nil {
		return nil
	}
	return c.controls
}

func (c *WSConn) Read(ctx context.Context) (WSFrame, error) {
	if c == nil || c.conn == nil {
		return WSFrame{}, errors.New("WebSocket 未连接")
	}
	typ, data, err := c.conn.Read(ctx)
	if err != nil {
		return WSFrame{}, err
	}
	frameType := WSText
	if typ == websocket.MessageBinary {
		frameType = WSBinary
	}
	return WSFrame{Type: frameType, Data: data, At: time.Now()}, nil
}

func (c *WSConn) Write(ctx context.Context, typ WSFrameType, data []byte) error {
	if c == nil || c.conn == nil {
		return errors.New("WebSocket 未连接")
	}
	messageType := websocket.MessageText
	if typ == WSBinary {
		messageType = websocket.MessageBinary
	}
	return c.conn.Write(ctx, messageType, data)
}

func (c *WSConn) Ping(ctx context.Context) error {
	if c == nil || c.conn == nil {
		return errors.New("WebSocket 未连接")
	}
	start := time.Now()
	err := c.conn.Ping(ctx)
	c.mu.Lock()
	if err == nil {
		c.pingCount++
		c.pongCount++
		c.lastRTT = time.Since(start)
	}
	c.mu.Unlock()
	return err
}

func (c *WSConn) Stats() (ping, pong int, rtt time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pingCount, c.pongCount, c.lastRTT
}

func (c *WSConn) Handshake() WSHandshakeInfo {
	if c == nil {
		return WSHandshakeInfo{}
	}
	return c.resp
}

func (c *WSConn) Close(code int, reason string) error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close(websocket.StatusCode(code), reason)
}

func (c *WSConn) CloseStatus(err error) int {
	if err == nil {
		return 0
	}
	return int(websocket.CloseStatus(err))
}
