package app

import (
	"strings"
	"testing"
)

func TestParseHARCollection(t *testing.T) {
	data := []byte(`{
	  "log": {
	    "version": "1.2",
	    "pages": [{"title": "Browser Session"}],
	    "entries": [
	      {
	        "request": {
	          "method": "GET",
	          "url": "https://api.example.com/users?page=1#frag",
	          "headers": [
	            {"name": "Host", "value": "api.example.com"},
	            {"name": ":authority", "value": "api.example.com"},
	            {"name": "Accept", "value": "application/json"}
	          ]
	        }
	      },
	      {
	        "request": {
	          "method": "POST",
	          "url": "https://api.example.com/upload",
	          "headers": [{"name": "Content-Type", "value": "multipart/form-data"}],
	          "postData": {
	            "mimeType": "multipart/form-data",
	            "params": [
	              {"name": "name", "value": "demo"},
	              {"name": "file", "value": "", "fileName": "demo.txt"}
	            ]
	          }
	        }
	      },
	      {
	        "request": {
	          "method": "POST",
	          "url": "https://api.example.com/form",
	          "headers": [],
	          "postData": {
	            "mimeType": "application/x-www-form-urlencoded",
	            "params": [{"name": "a", "value": "1"}, {"name": "b", "value": "2"}]
	          }
	        }
	      }
	    ]
	  }
	}`)
	p, err := ParseHARCollection(data, "fallback")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Browser Session" || len(p.Requests) != 3 {
		t.Fatalf("collection = %#v", p)
	}
	first := p.Requests[0]
	if first.Name != "GET /users?page=1" || first.URL != "https://api.example.com/users?page=1" {
		t.Fatalf("first = %#v", first)
	}
	if strings.Contains(first.HeadersText, "Host:") || strings.Contains(first.HeadersText, ":authority") {
		t.Fatalf("transport headers leaked: %q", first.HeadersText)
	}
	if !strings.Contains(first.HeadersText, "Accept: application/json") {
		t.Fatalf("headers = %q", first.HeadersText)
	}
	second := p.Requests[1]
	if !strings.Contains(second.BodyText, "name: demo") || !strings.Contains(second.BodyText, "file: demo.txt") {
		t.Fatalf("multipart body = %q", second.BodyText)
	}
	third := p.Requests[2]
	if !strings.Contains(third.HeadersText, "Content-Type: application/x-www-form-urlencoded") {
		t.Fatalf("urlencoded content type = %q", third.HeadersText)
	}
	if third.BodyText != "a: 1\nb: 2" {
		t.Fatalf("urlencoded body = %q", third.BodyText)
	}
}

func TestParseHARCollectionEmpty(t *testing.T) {
	if _, err := ParseHARCollection([]byte(`{"log":{"version":"1.2","entries":[]}}`), "x"); err == nil {
		t.Fatal("empty HAR accepted")
	}
	if _, err := ParseHARCollection([]byte(`{}`), "x"); err == nil {
		t.Fatal("invalid HAR accepted")
	}
}
