package httpclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func wsURL(serverURL string) string {
	return "ws" + strings.TrimPrefix(serverURL, "http")
}

func TestWebSocketEchoAndHeaders(t *testing.T) {
	seenAuth := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth <- r.Header.Get("Authorization")
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"chat"}})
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
	client := NewClient()
	conn, err := client.DialWS(context.Background(), WSDialOptions{
		URL:          wsURL(srv.URL),
		Headers:      []Header{{Name: "Authorization", Value: "Bearer test"}},
		Subprotocols: []string{"chat"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(1000, "")
	if got := <-seenAuth; got != "Bearer test" {
		t.Fatalf("auth = %q", got)
	}
	if conn.Handshake().Status != 101 {
		t.Fatalf("handshake = %#v", conn.Handshake())
	}
	if err := conn.Write(context.Background(), WSText, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	frame, err := conn.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if frame.Type != WSText || string(frame.Data) != "hello" {
		t.Fatalf("frame = %#v", frame)
	}
	if err := conn.Write(context.Background(), WSBinary, []byte{0, 1, 2}); err != nil {
		t.Fatal(err)
	}
	frame, err = conn.Read(context.Background())
	if err != nil || frame.Type != WSBinary || len(frame.Data) != 3 {
		t.Fatalf("binary = %#v, %v", frame, err)
	}
}

func TestWebSocketHandshakeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no upgrade", http.StatusForbidden)
	}))
	defer srv.Close()
	client := NewClient()
	_, err := client.DialWS(context.Background(), WSDialOptions{URL: wsURL(srv.URL)})
	if err == nil {
		t.Fatal("handshake unexpectedly succeeded")
	}
	de, ok := err.(*WSDialError)
	if !ok || de.Status != http.StatusForbidden || !strings.Contains(de.Body, "no upgrade") {
		t.Fatalf("err = %#v", err)
	}
}

func TestWebSocketPing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		_, _, _ = c.Read(r.Context())
	}))
	defer srv.Close()
	client := NewClient()
	conn, err := client.DialWS(context.Background(), WSDialOptions{URL: wsURL(srv.URL)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(1000, "")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go func() { _, _ = conn.Read(ctx) }()
	if err := conn.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	ping, pong, _ := conn.Stats()
	if ping != 1 || pong != 1 {
		t.Fatalf("stats = %d/%d", ping, pong)
	}
	select {
	case ev := <-conn.Controls():
		if ev.Type != "pong" {
			t.Fatalf("control = %#v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("pong control event not delivered")
	}
}
