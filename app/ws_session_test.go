package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"api-z/httpclient"
)

func TestWSSessionEchoAndHeartbeat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		for {
			typ, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			if err := c.Write(r.Context(), typ, data); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	paths := testPaths(t)
	sess := NewWSSession("r1", paths, httpclient.NewClient())
	ws := DefaultWSSettings()
	ws.PingIntervalMS = 0
	ws.Heartbeat = WSHeartbeat{Enabled: true, IntervalMS: 50, Payload: `{"hb":true}`}
	opts := httpclient.WSDialOptions{URL: "ws" + strings.TrimPrefix(srv.URL, "http")}
	if err := sess.Start(opts, ws); err != nil {
		t.Fatal(err)
	}
	waitWSState(t, sess, WSStateOpen)
	if err := sess.SendText("hello"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	var gotEcho, gotHeartbeat bool
	for time.Now().Before(deadline) && (!gotEcho || !gotHeartbeat) {
		for _, f := range sess.Frames() {
			if f.Dir == "in" && f.Type == "text" && f.Preview == "hello" {
				gotEcho = true
			}
			if f.Dir == "out" && f.Heartbeat {
				gotHeartbeat = true
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !gotEcho || !gotHeartbeat {
		t.Fatalf("echo=%v heartbeat=%v frames=%#v", gotEcho, gotHeartbeat, sess.Frames())
	}
	if payload, err := sess.FramePayload(0); err != nil || payload == "" {
		t.Fatalf("payload = %q, %v", payload, err)
	}
	sess.Close(1000, "bye")
	sess.Wait()
	snap := sess.Snapshot()
	if snap.State != WSStateClosed || snap.CloseCode != 1000 {
		t.Fatalf("snapshot = %#v", snap)
	}
	if snap.SentFrames == 0 || snap.RecvFrames == 0 || snap.LogPath == "" {
		t.Fatalf("stats = %#v", snap)
	}
}

func TestWSSessionAbnormalCloseCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		_ = c.CloseNow()
	}))
	defer srv.Close()
	paths := testPaths(t)
	sess := NewWSSession("r1", paths, httpclient.NewClient())
	ws := DefaultWSSettings()
	ws.PingIntervalMS = 0
	opts := httpclient.WSDialOptions{URL: "ws" + strings.TrimPrefix(srv.URL, "http")}
	if err := sess.Start(opts, ws); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if snap := sess.Snapshot(); snap.CloseCode == 1006 {
			if snap.Error == "" {
				t.Fatalf("abnormal close has no error: %#v", snap)
			}
			sess.Wait()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("snapshot = %#v", sess.Snapshot())
}

func TestWSSessionInboundPongTextIsHeartbeat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				return
			}
			if err := c.Write(r.Context(), websocket.MessageText, []byte(" PONG \n")); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	paths := testPaths(t)
	sess := NewWSSession("r1", paths, httpclient.NewClient())
	ws := DefaultWSSettings()
	ws.PingIntervalMS = 0
	ws.Heartbeat = WSHeartbeat{}
	opts := httpclient.WSDialOptions{URL: "ws" + strings.TrimPrefix(srv.URL, "http")}
	if err := sess.Start(opts, ws); err != nil {
		t.Fatal(err)
	}
	waitWSState(t, sess, WSStateOpen)
	if err := sess.SendText("ping"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, f := range sess.Frames() {
			if f.Dir == "in" && strings.Contains(f.Preview, "PONG") {
				if !f.Heartbeat {
					t.Fatalf("inbound pong text not marked as heartbeat: %#v", f)
				}
				sess.Close(1000, "bye")
				sess.Wait()
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("pong text not received: %#v", sess.Frames())
}

func TestWSSessionEmptyHeartbeatUsesPing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	paths := testPaths(t)
	sess := NewWSSession("r1", paths, httpclient.NewClient())
	ws := DefaultWSSettings()
	ws.PingIntervalMS = 0
	ws.Heartbeat = WSHeartbeat{Enabled: true, IntervalMS: 50}
	opts := httpclient.WSDialOptions{URL: "ws" + strings.TrimPrefix(srv.URL, "http")}
	if err := sess.Start(opts, ws); err != nil {
		t.Fatal(err)
	}
	waitWSState(t, sess, WSStateOpen)
	deadline := time.Now().Add(2 * time.Second)
	var gotPingOut, gotPongIn bool
	for time.Now().Before(deadline) && (!gotPingOut || !gotPongIn) {
		for _, f := range sess.Frames() {
			if f.Dir == "out" && f.Type == "ping" {
				gotPingOut = true
			}
			if f.Dir == "in" && f.Type == "pong" {
				gotPongIn = true
			}
			if f.Dir == "out" && f.Type == "text" {
				t.Fatalf("empty heartbeat sent text frame: %#v", f)
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !gotPingOut || !gotPongIn {
		t.Fatalf("ping=%v pong=%v frames=%#v", gotPingOut, gotPongIn, sess.Frames())
	}
	sess.Close(1000, "bye")
	sess.Wait()
}

func TestWSSessionHandshakeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()
	paths := testPaths(t)
	sess := NewWSSession("r2", paths, httpclient.NewClient())
	opts := httpclient.WSDialOptions{URL: "ws" + strings.TrimPrefix(srv.URL, "http")}
	if err := sess.Start(opts, DefaultWSSettings()); err != nil {
		t.Fatal(err)
	}
	sess.Wait()
	snap := sess.Snapshot()
	if snap.State != WSStateFailed || !strings.Contains(snap.Error, "401") {
		t.Fatalf("snapshot = %#v", snap)
	}
}

func waitWSState(t *testing.T, sess *WSSession, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if sess.Snapshot().State == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("state = %s, want %s", sess.Snapshot().State, want)
}

func TestBuildWSDialOptions(t *testing.T) {
	ws := DefaultWSSettings()
	ws.Subprotocols = "chat,json"
	opts, err := BuildWSDialOptions("ws://example.com/socket?x=1", "Authorization: Bearer {{token}}", "", Auth{Type: "noauth"}, map[string]string{"token": "t"}, ws)
	if err != nil {
		t.Fatal(err)
	}
	if opts.URL != "ws://example.com/socket?x=1" || len(opts.Subprotocols) != 2 {
		t.Fatalf("opts = %#v", opts)
	}
	if opts.UseCookies {
		t.Fatal("noauth WS dial opted into cookies")
	}
	opts, err = BuildWSDialOptions("ws://example.com/socket", "", "", Auth{Type: "cookie"}, nil, ws)
	if err != nil {
		t.Fatal(err)
	}
	if !opts.UseCookies {
		t.Fatal("cookie WS dial did not opt into cookies")
	}
	_ = context.Background()
}
