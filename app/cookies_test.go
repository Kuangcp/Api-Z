package app

import (
	"testing"

	"api-z/httpclient"
)

func TestCookiesRoundTrip(t *testing.T) {
	path := CookiePath(t.TempDir())
	records := []httpclient.CookieRecord{{URL: "https://example.com/", Name: "sid", Value: "abc", Path: "/"}}
	if err := SaveCookies(path, records); err != nil {
		t.Fatal(err)
	}
	got := LoadCookies(path)
	if len(got) != 1 || got[0].Name != "sid" || got[0].Value != "abc" {
		t.Fatalf("cookies = %#v", got)
	}
	if err := SaveCookies(path, nil); err != nil {
		t.Fatal(err)
	}
	if got := LoadCookies(path); len(got) != 0 {
		t.Fatalf("cookies after clear = %#v", got)
	}
}
