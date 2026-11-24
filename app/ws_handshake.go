package app

import (
	"strings"
	"time"

	"api-z/httpclient"
)

// BuildWSDialOptions reuses the HTTP request builder for variables, Params,
// Auth and Headers, then hands the wire URL/headers to the WebSocket dialer.
func BuildWSDialOptions(rawURL, headersText, paramsText string, auth Auth, vars map[string]string, ws WSSettings) (httpclient.WSDialOptions, error) {
	spec, err := BuildSpecE("GET", rawURL, headersText, paramsText, "", auth, vars)
	if err != nil {
		return httpclient.WSDialOptions{}, err
	}
	subprotocols := WSSubprotocols(ws.Subprotocols)
	if len(subprotocols) == 0 {
		for _, h := range spec.Headers {
			if strings.EqualFold(h.Name, "Sec-WebSocket-Protocol") {
				subprotocols = WSSubprotocols(h.Value)
				break
			}
		}
	}
	return httpclient.WSDialOptions{
		URL:              spec.URL,
		Headers:          spec.Headers,
		Subprotocols:     subprotocols,
		Origin:           strings.TrimSpace(ws.Origin),
		Compression:      ws.Compression,
		HandshakeTimeout: time.Duration(ws.HandshakeMS) * time.Millisecond,
		ReadLimit:        ws.ReadLimitBytes,
		UseCookies:       spec.UseCookies,
	}, nil
}
