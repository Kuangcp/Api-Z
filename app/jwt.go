package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// jwtHS256 builds a short-lived bearer token from the local secret. It is a
// convenience for development endpoints; it does not fetch OIDC metadata.
func jwtHS256(auth Auth, vars map[string]string) string {
	secret := ApplyVariables(auth.Property(auth.JWT, "secret"), vars)
	if secret == "" {
		return ""
	}
	now := time.Now().Unix()
	claims := map[string]any{"iat": now}
	if v := ApplyVariables(auth.Property(auth.JWT, "iss"), vars); v != "" {
		claims["iss"] = v
	}
	if v := ApplyVariables(auth.Property(auth.JWT, "sub"), vars); v != "" {
		claims["sub"] = v
	}
	if v := ApplyVariables(auth.Property(auth.JWT, "aud"), vars); v != "" {
		claims["aud"] = v
	}
	expires := int64(3600)
	if raw := strings.TrimSpace(ApplyVariables(auth.Property(auth.JWT, "expires"), vars)); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			expires = n
		}
	}
	claims["exp"] = now + expires
	if raw := strings.TrimSpace(ApplyVariables(auth.Property(auth.JWT, "claims"), vars)); raw != "" {
		var extra map[string]any
		if json.Unmarshal([]byte(raw), &extra) == nil {
			for k, v := range extra {
				if _, reserved := claims[k]; !reserved {
					claims[k] = v
				}
			}
		}
	}
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	payload, _ := json.Marshal(claims)
	enc := base64.RawURLEncoding
	signing := enc.EncodeToString(header) + "." + enc.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(signing))
	return signing + "." + enc.EncodeToString(mac.Sum(nil))
}
