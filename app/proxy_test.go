package app

import (
	"testing"

	"api-z/httpclient"
)

func TestProxyPrefsRoundTrip(t *testing.T) {
	path := ProxyPrefsPath(t.TempDir())
	if got := LoadProxyPrefs(path); got.Mode != httpclient.ProxyModeSystem {
		t.Fatalf("default = %#v", got)
	}
	cfg := httpclient.ProxyConfig{Mode: httpclient.ProxyModeManual, URL: "http://127.0.0.1:7890", NoProxy: "localhost,.internal"}
	if err := SaveProxyPrefs(path, cfg); err != nil {
		t.Fatal(err)
	}
	got := LoadProxyPrefs(path)
	if got.Mode != httpclient.ProxyModeManual || got.URL != cfg.URL || got.NoProxy != cfg.NoProxy {
		t.Fatalf("loaded = %#v", got)
	}
}
