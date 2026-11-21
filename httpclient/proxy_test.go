package httpclient

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestManualProxyRoutesRequest(t *testing.T) {
	var hits int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		if !r.URL.IsAbs() || r.URL.Host != "example.invalid" {
			t.Errorf("proxy received %s", r.URL)
		}
		_, _ = io.WriteString(w, "via-proxy")
	}))
	defer proxy.Close()
	c := NewClient()
	if err := c.SetProxyConfig(ProxyConfig{Mode: ProxyModeManual, URL: proxy.URL}); err != nil {
		t.Fatal(err)
	}
	resp, err := c.hc.Get("http://example.invalid/x")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "via-proxy" || atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("body=%q hits=%d", body, hits)
	}
}

func TestProxyNoProxyBypass(t *testing.T) {
	var hits int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = io.WriteString(w, "proxy")
	}))
	defer proxy.Close()
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "direct")
	}))
	defer target.Close()
	c := NewClient()
	if err := c.SetProxyConfig(ProxyConfig{Mode: ProxyModeManual, URL: proxy.URL, NoProxy: "127.0.0.1"}); err != nil {
		t.Fatal(err)
	}
	resp, err := c.hc.Get(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "direct" || atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("body=%q proxy hits=%d", body, hits)
	}
}

func TestSetProxyConfigValidation(t *testing.T) {
	c := NewClient()
	if err := c.SetProxyConfig(ProxyConfig{Mode: ProxyModeManual}); err == nil {
		t.Fatal("empty manual proxy accepted")
	}
	if err := c.SetProxyConfig(ProxyConfig{Mode: ProxyModeManual, URL: "socks5://127.0.0.1:1080"}); err == nil {
		t.Fatal("socks proxy accepted")
	}
	if err := c.SetProxyConfig(ProxyConfig{Mode: ProxyModeManual, URL: "127.0.0.1:7890"}); err != nil {
		t.Fatal(err)
	}
}
