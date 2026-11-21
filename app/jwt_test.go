package app

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestJWTResolveAuth(t *testing.T) {
	auth := Auth{Type: "jwt", JWT: []AuthProperty{
		{Key: "secret", Value: "s3cret"},
		{Key: "iss", Value: "api-z"},
		{Key: "sub", Value: "{{user}}"},
		{Key: "aud", Value: "demo"},
		{Key: "expires", Value: "60"},
		{Key: "claims", Value: `{"role":"admin"}`},
	}}
	headers := ResolveAuth(auth, map[string]string{"user": "alice"})
	if len(headers) != 1 || !strings.HasPrefix(headers[0].Value, "Bearer ") {
		t.Fatalf("headers = %#v", headers)
	}
	parts := strings.Split(strings.TrimPrefix(headers[0].Value, "Bearer "), ".")
	if len(parts) != 3 {
		t.Fatalf("token = %q", headers[0].Value)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	if claims["iss"] != "api-z" || claims["sub"] != "alice" || claims["aud"] != "demo" || claims["role"] != "admin" {
		t.Fatalf("claims = %#v", claims)
	}
	exp := int64(claims["exp"].(float64))
	if exp < time.Now().Unix()+30 || exp > time.Now().Unix()+90 {
		t.Fatalf("exp = %d", exp)
	}
}

func TestJWTRequiresSecret(t *testing.T) {
	if got := ResolveAuth(Auth{Type: "jwt"}, nil); got != nil {
		t.Fatalf("headers = %#v", got)
	}
}
