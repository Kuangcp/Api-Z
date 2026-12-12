package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"api-z/httpclient"
)

const (
	WSStateIdle       = "idle"
	WSStateConnecting = "connecting"
	WSStateOpen       = "open"
	WSStateClosing    = "closing"
	WSStateClosed     = "closed"
	WSStateFailed     = "failed"
	wsMaxSummaries    = 20000
)

type WSSnapshot struct {
	ID          string
	State       string
	CloseCode   int
	CloseReason string
	Error       string
	Handshake   httpclient.WSHandshakeInfo
	StartedAt   time.Time
	SentFrames  int
	RecvFrames  int
	SentBytes   int64
	RecvBytes   int64
	PingCount   int
	PongCount   int
	LastRTTMS   int64
	FrameCount  int
	Truncated   bool
	LogPath     string
	Version     uint64
}

type WSFrameSummary struct {
	Index     int
	At        time.Time
	Dir       string
	Type      string
	Size      int
	Preview   string
	Heartbeat bool
	logLine   int
}

type wsSend struct {
	typ       httpclient.WSFrameType
	data      []byte
	heartbeat bool
}

type wsLogRecord struct {
	TS        int64  `json:"ts"`
	Dir       string `json:"dir"`
	Type      string `json:"type"`
	Size      int    `json:"size"`
	Text      string `json:"text,omitempty"`
	Base64    string `json:"base64,omitempty"`
	Heartbeat bool   `json:"heartbeat,omitempty"`
}

type WSSession struct {
	mu     sync.Mutex
	id     string
	paths  Paths
	client *httpclient.Client
	notify func()

	ctx    context.Context
	cancel context.CancelFunc
	conn   *httpclient.WSConn
	state  string
	err    string

	started     time.Time
	finished    time.Time
	closeCode   int
	closeReason string
	handshake   httpclient.WSHandshakeInfo
	sentFrames  int
	recvFrames  int
	sentBytes   int64
	recvBytes   int64
	frames      []WSFrameSummary
	frameCount  int
	truncated   bool
	version     uint64
	lastNotify  time.Time
	notifyEvery time.Duration

	sendCh  chan wsSend
	spool   *os.File
	spoolMu sync.Mutex
	logPath string

	doneCh   chan struct{}
	doneOnce sync.Once
}

func NewWSSession(id string, paths Paths, client *httpclient.Client) *WSSession {
	if client == nil {
		client = httpclient.NewClient()
	}
	return &WSSession{id: id, paths: paths, client: client, state: WSStateIdle, doneCh: make(chan struct{}), sendCh: make(chan wsSend, 64), notifyEvery: NotifyIntervalActive}
}

func (s *WSSession) SetNotify(fn func()) { s.mu.Lock(); s.notify = fn; s.mu.Unlock() }

// SetNotifyInterval changes how often received frames ask the window to
// rebuild, as Session.SetNotifyInterval does.
func (s *WSSession) SetNotifyInterval(d time.Duration) {
	if d <= 0 {
		d = NotifyIntervalActive
	}
	s.mu.Lock()
	s.notifyEvery = d
	s.mu.Unlock()
}

func (s *WSSession) NotifyInterval() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.notifyEvery <= 0 {
		return NotifyIntervalActive
	}
	return s.notifyEvery
}

func (s *WSSession) Snapshot() WSSnapshot {
	s.mu.Lock()
	conn := s.conn
	s.mu.Unlock()
	pingCount, pongCount, rtt := 0, 0, time.Duration(0)
	if conn != nil {
		pingCount, pongCount, rtt = conn.Stats()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return WSSnapshot{
		PingCount: pingCount, PongCount: pongCount, LastRTTMS: rtt.Milliseconds(),
		ID: s.id, State: s.state, CloseCode: s.closeCode, CloseReason: s.closeReason,
		Error: s.err, Handshake: s.handshake, StartedAt: s.started,
		SentFrames: s.sentFrames, RecvFrames: s.recvFrames, SentBytes: s.sentBytes, RecvBytes: s.recvBytes,
		FrameCount: s.frameCount, Truncated: s.truncated, LogPath: s.logPath, Version: s.version,
	}
}

func (s *WSSession) Start(opts httpclient.WSDialOptions, settings WSSettings) error {
	s.mu.Lock()
	if s.state == WSStateConnecting || s.state == WSStateOpen {
		s.mu.Unlock()
		return errors.New("WebSocket 已连接")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.ctx, s.cancel = ctx, cancel
	s.state = WSStateConnecting
	s.err = ""
	s.closeCode = 0
	s.closeReason = ""
	s.handshake = httpclient.WSHandshakeInfo{}
	s.started = time.Now()
	s.finished = time.Time{}
	s.sentFrames, s.recvFrames, s.sentBytes, s.recvBytes = 0, 0, 0, 0
	s.frames = nil
	s.frameCount = 0
	s.truncated = false
	s.logPath = ""
	s.doneCh = make(chan struct{})
	s.doneOnce = sync.Once{}
	s.sendCh = make(chan wsSend, 64)
	s.version++
	notify := s.notify
	s.mu.Unlock()
	if notify != nil {
		notify()
	}
	go s.run(opts, settings)
	return nil
}

func (s *WSSession) run(opts httpclient.WSDialOptions, settings WSSettings) {
	if err := s.openSpool(); err != nil {
		s.fail(err)
		return
	}
	conn, err := s.client.DialWS(s.ctx, opts)
	if err != nil {
		s.mu.Lock()
		closing := s.state == WSStateClosing
		code, reason := s.closeCode, s.closeReason
		s.mu.Unlock()
		if closing {
			s.finish(code, reason, nil)
		} else {
			s.fail(err)
		}
		return
	}
	s.mu.Lock()
	if s.ctx.Err() != nil {
		s.mu.Unlock()
		_ = conn.Close(int(1000), "cancelled")
		s.finish(1000, "cancelled", nil)
		return
	}
	s.conn = conn
	s.handshake = conn.Handshake()
	s.state = WSStateOpen
	s.version++
	notify := s.notify
	ctx := s.ctx
	s.mu.Unlock()
	if notify != nil {
		notify()
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		s.writeLoop(ctx, conn, settings)
	}()
	go func() {
		defer wg.Done()
		s.controlLoop(ctx, conn)
	}()
	s.readLoop(ctx, conn)
	if s.cancel != nil {
		s.cancel()
	}
	wg.Wait()
	code := 1000
	reason := ""
	s.mu.Lock()
	if s.closeCode != 0 {
		code = s.closeCode
	}
	if s.closeReason != "" {
		reason = s.closeReason
	}
	s.mu.Unlock()
	_ = conn.Close(code, reason)
	s.finish(code, reason, nil)
}

func (s *WSSession) readLoop(ctx context.Context, conn *httpclient.WSConn) {
	for {
		frame, err := conn.Read(ctx)
		if err != nil {
			s.mu.Lock()
			code := conn.CloseStatus(err)
			explicit := s.closeCode
			cancelled := ctx.Err() != nil
			s.mu.Unlock()
			if code < 0 {
				// coder/websocket returns -1 for non-close errors such as a
				// dropped TCP connection; RFC 6455 calls that abnormal (1006).
				code = 0
			}
			if explicit != 0 {
				code = explicit
			}
			if !cancelled && code == 0 {
				s.mu.Lock()
				s.err = err.Error()
				s.closeCode = 1006
				s.mu.Unlock()
				code = 1006
			}
			if code != 0 {
				s.mu.Lock()
				s.closeCode = code
				s.mu.Unlock()
			}
			return
		}
		s.recordFrame("in", frame.Type, frame.Data, false, frame.At)
	}
}

func (s *WSSession) controlLoop(ctx context.Context, conn *httpclient.WSConn) {
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-conn.Controls():
			s.recordControl("in", ev.Type)
		}
	}
}

func (s *WSSession) writeLoop(ctx context.Context, conn *httpclient.WSConn, settings WSSettings) {
	var ping <-chan time.Time
	if settings.PingIntervalMS > 0 {
		t := time.NewTicker(time.Duration(settings.PingIntervalMS) * time.Millisecond)
		defer t.Stop()
		ping = t.C
	}
	var heartbeat <-chan time.Time
	if settings.Heartbeat.Enabled && settings.Heartbeat.IntervalMS > 0 {
		t := time.NewTicker(time.Duration(settings.Heartbeat.IntervalMS) * time.Millisecond)
		defer t.Stop()
		heartbeat = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-s.sendCh:
			if err := conn.Write(ctx, msg.typ, msg.data); err != nil {
				s.fail(err)
				return
			}
			s.recordFrame("out", msg.typ, msg.data, msg.heartbeat, time.Now())
		case <-ping:
			pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			_ = conn.Ping(pingCtx)
			cancel()
			s.recordControl("out", "ping")
		case <-heartbeat:
			if len(settings.Heartbeat.Payload) == 0 {
				// 空 payload 的应用心跳没有可发送内容；退化为协议 Ping，
				// 避免向服务端发送空文本帧并收到无意义的回包。
				s.recordControl("out", "ping")
				pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				_ = conn.Ping(pingCtx)
				cancel()
				continue
			}
			s.enqueue(wsSend{typ: httpclient.WSText, data: []byte(settings.Heartbeat.Payload), heartbeat: true}, true)
		}
	}
}

func (s *WSSession) enqueue(msg wsSend, drop bool) error {
	select {
	case s.sendCh <- msg:
		return nil
	default:
		if drop {
			return nil
		}
		return errors.New("WebSocket 发送队列已满")
	}
}

func (s *WSSession) SendText(p string) error {
	s.mu.Lock()
	state := s.state
	s.mu.Unlock()
	if state != WSStateOpen {
		return errors.New("WebSocket 未连接")
	}
	return s.enqueue(wsSend{typ: httpclient.WSText, data: []byte(p)}, false)
}

func (s *WSSession) Close(code int, reason string) {
	s.mu.Lock()
	if s.state != WSStateOpen && s.state != WSStateConnecting {
		s.mu.Unlock()
		return
	}
	s.state = WSStateClosing
	s.closeCode = code
	s.closeReason = reason
	s.version++
	cancel := s.cancel
	notify := s.notify
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if notify != nil {
		notify()
	}
}

func (s *WSSession) Wait() {
	<-s.doneCh
}

func (s *WSSession) FrameLen() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.frames)
}

func (s *WSSession) FrameAt(index int) (WSFrameSummary, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if index < 0 || index >= len(s.frames) {
		return WSFrameSummary{}, false
	}
	return s.frames[index], true
}

func (s *WSSession) Frames() []WSFrameSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]WSFrameSummary, len(s.frames))
	copy(out, s.frames)
	return out
}

func (s *WSSession) FramePayload(index int) (string, error) {
	s.mu.Lock()
	if index < 0 || index >= len(s.frames) {
		s.mu.Unlock()
		return "", errors.New("消息不存在")
	}
	line := s.frames[index].logLine
	path := s.logPath
	s.mu.Unlock()
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	for i := 0; ; i++ {
		var rec wsLogRecord
		if err := dec.Decode(&rec); err != nil {
			return "", err
		}
		if i != line {
			continue
		}
		if rec.Base64 != "" {
			return rec.Base64, nil
		}
		return rec.Text, nil
	}
}

func (s *WSSession) openSpool() error {
	dir := filepath.Join(s.paths.RequestDir(s.id), "ws")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, fmt.Sprintf("%d.jsonl", time.Now().UnixMilli()))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.spool = f
	s.logPath = path
	s.mu.Unlock()
	return nil
}

func (s *WSSession) recordFrame(dir string, typ httpclient.WSFrameType, data []byte, heartbeat bool, at time.Time) {
	if dir == "in" && typ == httpclient.WSText && bytes.EqualFold(bytes.TrimSpace(data), []byte("pong")) {
		// 部分服务端用文本 "pong" 回应应用心跳；归为心跳响应，
		// 便于 UI 与协议 Pong 一起隐藏/展示。
		heartbeat = true
	}
	typeName := "text"
	if typ == httpclient.WSBinary {
		typeName = "binary"
	}
	s.appendRecord(dir, typeName, data, heartbeat, at)
}

func (s *WSSession) recordControl(dir, typ string) {
	s.appendRecord(dir, typ, nil, false, time.Now())
}

func (s *WSSession) appendRecord(dir, typ string, data []byte, heartbeat bool, at time.Time) {
	rec := wsLogRecord{TS: at.UnixMilli(), Dir: dir, Type: typ, Size: len(data), Heartbeat: heartbeat}
	preview := ""
	if typ == "text" || typ == "heartbeat" {
		rec.Text = string(data)
		preview = clipPreview(rec.Text, 4096)
	} else if typ == "binary" {
		rec.Base64 = base64.StdEncoding.EncodeToString(data)
		preview = fmt.Sprintf("<binary %d B>", len(data))
	}
	s.spoolMu.Lock()
	var logLine int
	s.mu.Lock()
	logLine = s.frameCount
	s.mu.Unlock()
	if s.spool != nil {
		if b, err := json.Marshal(rec); err == nil {
			_, _ = s.spool.Write(append(b, '\n'))
		}
	}
	s.spoolMu.Unlock()

	s.mu.Lock()
	s.frameCount++
	s.frames = append(s.frames, WSFrameSummary{
		Index: logLine, At: at, Dir: dir, Type: typ, Size: len(data), Preview: preview, Heartbeat: heartbeat, logLine: logLine,
	})
	if len(s.frames) > wsMaxSummaries {
		s.frames = s.frames[len(s.frames)-wsMaxSummaries:]
		s.truncated = true
	}
	if dir == "in" {
		s.recvFrames++
		s.recvBytes += int64(len(data))
	} else {
		s.sentFrames++
		s.sentBytes += int64(len(data))
	}
	s.version++
	notify := s.notify
	now := time.Now()
	every := s.notifyEvery
	if every <= 0 {
		every = NotifyIntervalActive
	}
	shouldNotify := now.Sub(s.lastNotify) >= every
	if shouldNotify {
		s.lastNotify = now
	}
	s.mu.Unlock()
	if shouldNotify && notify != nil {
		notify()
	}
}

func (s *WSSession) fail(err error) {
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Lock()
	if s.state == WSStateOpen && s.closeCode == 0 {
		// A write failure after the handshake is an abnormal closure.
		s.closeCode = 1006
	}
	if s.state != WSStateClosing {
		s.state = WSStateFailed
	}
	s.err = err.Error()
	s.version++
	notify := s.notify
	s.mu.Unlock()
	if notify != nil {
		notify()
	}
	s.finish(s.closeCode, s.closeReason, err)
}

func (s *WSSession) finish(code int, reason string, err error) {
	s.doneOnce.Do(func() {
		s.mu.Lock()
		if s.state != WSStateFailed {
			s.state = WSStateClosed
		}
		if code != 0 {
			s.closeCode = code
		}
		if reason != "" {
			s.closeReason = reason
		}
		if err != nil && s.err == "" {
			s.err = err.Error()
		}
		s.finished = time.Now()
		s.version++
		spool := s.spool
		s.spool = nil
		notify := s.notify
		s.mu.Unlock()
		if spool != nil {
			s.spoolMu.Lock()
			_ = spool.Close()
			s.spoolMu.Unlock()
		}
		close(s.doneCh)
		if notify != nil {
			notify()
		}
	})
}

func clipPreview(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 0 {
		return ""
	}
	for max > 0 && s[max]&0xc0 == 0x80 {
		max--
	}
	return s[:max] + "…"
}
