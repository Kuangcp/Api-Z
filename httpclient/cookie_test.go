package httpclient

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type cookieHandler struct {
	seenCookies []string
	done        chan struct{}
}

func (h *cookieHandler) OnHeaders(status int, header http.Header, contentType string, isSSE bool) {
	h.seenCookies = header.Values("Cookie")
}
func (h *cookieHandler) OnChunk(p []byte) {}
func (h *cookieHandler) OnDone(err error) { close(h.done) }

func TestClientCookiesRequireOptIn(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Cookie"))
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()

	client := NewClient()
	client.ReplaceCookies([]CookieRecord{{URL: srv.URL + "/", Name: "sid", Value: "abc", Path: "/"}})
	run := func(useCookies bool) {
		h := &cookieHandler{done: make(chan struct{})}
		client.Execute(context.Background(), Spec{Method: "GET", URL: srv.URL + "/", UseCookies: useCookies}, h)
		select {
		case <-h.done:
		case <-time.After(time.Second):
			t.Fatal("request timed out")
		}
	}
	run(false)
	run(true)
	if len(seen) != 2 || seen[0] != "" || !strings.Contains(seen[1], "sid=abc") {
		t.Fatalf("Cookie headers = %#v", seen)
	}
}

func TestClientCookieJar(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/set" {
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/"})
			fmt.Fprint(w, "set")
			return
		}
		if c, err := r.Cookie("sid"); err == nil {
			w.Header().Set("X-Cookie", c.Value)
		}
		fmt.Fprint(w, "get")
	}))
	defer srv.Close()

	client := NewClient()
	h1 := &cookieHandler{done: make(chan struct{})}
	client.Execute(context.Background(), Spec{Method: "GET", URL: srv.URL + "/set", UseCookies: true}, h1)
	select {
	case <-h1.done:
	case <-time.After(time.Second):
		t.Fatal("first request timed out")
	}
	h2 := &cookieHandler{done: make(chan struct{})}
	client.Execute(context.Background(), Spec{Method: "GET", URL: srv.URL + "/get", UseCookies: true}, h2)
	select {
	case <-h2.done:
	case <-time.After(time.Second):
		t.Fatal("second request timed out")
	}
	u, _ := url.Parse(srv.URL)
	cookies := client.hc.Jar.Cookies(u)
	if len(cookies) != 1 || cookies[0].Name != "sid" || cookies[0].Value != "abc" {
		t.Fatalf("cookie jar = %#v", cookies)
	}

	snap := client.SnapshotCookies()
	if len(snap) != 1 || snap[0].Name != "sid" || snap[0].Value != "abc" {
		t.Fatalf("snapshot = %#v", snap)
	}
	restored := NewClient()
	restored.RestoreCookies(snap)
	if got := restored.hc.Jar.Cookies(u); len(got) != 1 || got[0].Value != "abc" {
		t.Fatalf("restored cookies = %#v", got)
	}
	restored.ClearCookies()
	if got := restored.SnapshotCookies(); len(got) != 0 {
		t.Fatalf("clear left cookies = %#v", got)
	}
	restored.ReplaceCookies([]CookieRecord{{URL: "https://example.com/", Name: "sid", Value: "xyz", Path: "/"}})
	if got := restored.SnapshotCookies(); len(got) != 1 || got[0].Value != "xyz" {
		t.Fatalf("replace cookies = %#v", got)
	}
	restored.ReplaceCookies(nil)
	if got := restored.SnapshotCookies(); len(got) != 0 {
		t.Fatalf("replace clear left cookies = %#v", got)
	}
}
