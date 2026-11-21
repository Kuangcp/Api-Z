package app

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// ParseHARCollection converts a HAR 1.2 document into one collection. Browser
// HAR files do not carry a request name or local file paths, so names are
// derived from method + URL path and multipart file parts degrade to text.
func ParseHARCollection(data []byte, fallbackName string) (PortableCollection, error) {
	var doc harFile
	if err := json.Unmarshal(data, &doc); err != nil {
		return PortableCollection{}, fmt.Errorf("HAR JSON 解析失败: %w", err)
	}
	if doc.Log.Version == "" && len(doc.Log.Entries) == 0 {
		return PortableCollection{}, fmt.Errorf("不是有效的 HAR：缺少 log.entries")
	}
	name := harPageTitle(doc.Log.Pages)
	if name == "" {
		name = strings.TrimSpace(fallbackName)
	}
	if name == "" {
		name = "HAR Import"
	}
	collection := PortableCollection{Name: name, MetaJSON: "{}"}
	usedNames := map[string]int{}
	for _, entry := range doc.Log.Entries {
		rawURL := strings.TrimSpace(entry.Request.URL)
		if rawURL == "" {
			continue
		}
		if i := strings.IndexByte(rawURL, '#'); i >= 0 {
			rawURL = rawURL[:i]
		}
		method := strings.ToUpper(strings.TrimSpace(entry.Request.Method))
		if method == "" {
			method = "GET"
		}
		reqName := harRequestName(method, rawURL)
		usedNames[reqName]++
		if n := usedNames[reqName]; n > 1 {
			reqName = fmt.Sprintf("%s (%d)", reqName, n)
		}
		collection.Requests = append(collection.Requests, PortableRequest{
			Name:        reqName,
			Method:      method,
			URL:         rawURL,
			HeadersText: harRequestHeaders(entry.Request.Headers, entry.Request.PostData),
			BodyText:    harRequestBody(entry.Request.PostData),
			MetaJSON:    "{}",
			SortOrder:   len(collection.Requests),
		})
	}
	if len(collection.Requests) == 0 {
		return PortableCollection{}, fmt.Errorf("HAR 中没有可导入的请求")
	}
	return collection, nil
}

func harPageTitle(pages []any) string {
	for _, raw := range pages {
		page, _ := raw.(map[string]any)
		if page == nil {
			continue
		}
		if title := strings.TrimSpace(strAny(page["title"])); title != "" {
			return title
		}
	}
	return ""
}

func harRequestName(method, rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return method + " " + rawURL
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	p = strings.ReplaceAll(p, "%7B", "{")
	p = strings.ReplaceAll(p, "%7D", "}")
	p = strings.ReplaceAll(p, "%7b", "{")
	p = strings.ReplaceAll(p, "%7d", "}")
	name := method + " " + p
	if u.RawQuery != "" {
		name += "?" + u.RawQuery
	}
	if len(name) > 120 {
		name = name[:120] + "…"
	}
	return name
}

func harRequestHeaders(headers []harNameValue, post *harPostData) string {
	var lines []string
	hasContentType := false
	for _, h := range headers {
		name := strings.TrimSpace(h.Name)
		if name == "" || strings.HasPrefix(name, ":") {
			continue
		}
		switch strings.ToLower(name) {
		case "content-length", "transfer-encoding", "connection", "upgrade", "expect", "host":
			continue
		case "content-type":
			hasContentType = true
		}
		lines = append(lines, name+": "+h.Value)
	}
	if post != nil && !hasContentType && strings.TrimSpace(post.MimeType) != "" {
		lines = append(lines, "Content-Type: "+strings.TrimSpace(post.MimeType))
	}
	return strings.Join(lines, "\n")
}

func harRequestBody(post *harPostData) string {
	if post == nil {
		return ""
	}
	if strings.TrimSpace(post.Text) != "" {
		if strings.EqualFold(post.Encoding, "base64") {
			if decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(post.Text)); err == nil {
				return strings.ToValidUTF8(string(decoded), "\uFFFD")
			}
		}
		return post.Text
	}
	var lines []string
	for _, p := range post.Params {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		value := p.Value
		if p.FileName != "" {
			value = p.FileName
		}
		lines = append(lines, name+": "+value)
	}
	return strings.Join(lines, "\n")
}
