package app

import (
	"strings"
	"testing"

	"api-z/httpclient"
)

func TestEnvEnsureTags(t *testing.T) {
	st := EnvState{Environments: []Environment{
		{ID: "1", Name: "HCCM - Test"},
		{ID: "2", Name: "工作流-Local"},
		{ID: "3", Name: "Prod"},
	}}
	got := st.EnsureTags()
	if got.Environments[0].Tag != "HCCM" || got.Environments[1].Tag != "工作流" || got.Environments[2].Tag != "" {
		t.Fatalf("tags = %#v", got.Environments)
	}
}

func TestEnvironmentColorHintAndClean(t *testing.T) {
	cases := []struct{ name, tag, want string }{
		{"工作流 - Production", "", "red"},
		{"HCCM - Test", "", "green"},
		{"文献 - Local", "", "blue"},
		{"本地开发", "", "blue"},
		{"Dev", "开发", "blue"},
		{"Staging", "", "green"},
		{"", "生产", "red"},
		{"Docs", "", ""},
	}
	for _, tc := range cases {
		if got := EnvironmentColorHint(tc.name, tc.tag); got != tc.want {
			t.Fatalf("hint(%q,%q) = %q, want %q", tc.name, tc.tag, got, tc.want)
		}
	}
	st := EnvState{Environments: []Environment{{ID: "e", Name: "Local", Color: "#22c55e"}, {ID: "x", Name: "Bad", Color: "red"}}}
	clean := st.Clean()
	if clean.Environments[0].Color != "#22c55e" || clean.Environments[1].Color != "" {
		t.Fatalf("clean colors = %#v", clean.Environments)
	}
}

func TestBuildSpecCookieAuth(t *testing.T) {
	cookie := BuildSpec("GET", "https://example.com/x", "", "", "", Auth{Type: "cookie"}, nil)
	if !cookie.UseCookies {
		t.Fatal("cookie auth did not opt into the cookie jar")
	}
	for _, typ := range []string{"noauth", "noAuth", "inherit", "bearer"} {
		spec := BuildSpec("GET", "https://example.com/x", "", "", "", Auth{Type: typ}, nil)
		if spec.UseCookies {
			t.Fatalf("%s unexpectedly opted into cookies", typ)
		}
	}
}

func TestBuildSpecAuthOverridesAuthorizationHeader(t *testing.T) {
	headers := "Authorization: Bearer typed\nX-Trace: 1"
	spec := BuildSpec("GET", "https://example.com/x", headers, "", "", Auth{Type: "bearer", Bearer: []AuthProperty{{Key: "token", Value: "tk"}}}, nil)
	if got := HeaderValue(headersToApp(spec.Headers), "Authorization"); got != "Bearer tk" {
		t.Fatalf("authorization = %q, want auth token", got)
	}
	count := 0
	for _, h := range spec.Headers {
		if strings.EqualFold(h.Name, "Authorization") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("Authorization headers = %d, want 1", count)
	}
	if got := HeaderValue(headersToApp(spec.Headers), "X-Trace"); got != "1" {
		t.Fatalf("X-Trace = %q", got)
	}

	apikey := Auth{Type: "apikey", APIKey: []AuthProperty{{Key: "key", Value: "authorization"}, {Key: "value", Value: "Api-Key abc"}}}
	spec = BuildSpec("GET", "https://example.com/x", headers, "", "", apikey, nil)
	if got := HeaderValue(headersToApp(spec.Headers), "Authorization"); got != "Api-Key abc" {
		t.Fatalf("apikey authorization = %q", got)
	}

	noauth := BuildSpec("GET", "https://example.com/x", headers, "", "", Auth{Type: "noauth"}, nil)
	if got := HeaderValue(headersToApp(noauth.Headers), "Authorization"); got != "Bearer typed" {
		t.Fatalf("noauth authorization = %q, want typed header kept", got)
	}

	other := Auth{Type: "apikey", APIKey: []AuthProperty{{Key: "key", Value: "X-API-Key"}, {Key: "value", Value: "abc"}}}
	spec = BuildSpec("GET", "https://example.com/x", headers, "", "", other, nil)
	if got := HeaderValue(headersToApp(spec.Headers), "Authorization"); got != "Bearer typed" {
		t.Fatalf("unrelated apikey dropped Authorization: %q", got)
	}
	if got := HeaderValue(headersToApp(spec.Headers), "X-API-Key"); got != "abc" {
		t.Fatalf("X-API-Key = %q", got)
	}
}

func headersToApp(hs []httpclient.Header) []Header {
	out := make([]Header, len(hs))
	for i, h := range hs {
		out[i] = Header{Name: h.Name, Value: h.Value}
	}
	return out
}

func TestIsSSEContentType(t *testing.T) {
	for _, ct := range []string{"text/event-stream", "text/event-stream; charset=utf-8", "TEXT/EVENT-STREAM"} {
		if !IsSSEContentType(ct) {
			t.Fatalf("%q not SSE", ct)
		}
	}
	for _, ct := range []string{"application/json", "text/plain", ""} {
		if IsSSEContentType(ct) {
			t.Fatalf("%q marked SSE", ct)
		}
	}
}
