package httpclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/andybalholm/brotli"
)

// Header is one request header. Disabled headers are dropped by the caller.
type Header struct {
	Name  string
	Value string
}

type Spec struct {
	Method  string
	URL     string
	Headers []Header
	Body    []byte
	// CurlBody is the list of -F arguments for a multipart request. It is
	// used by cURL export; Body remains the actual wire body.
	CurlBody          []string
	Multipart         []MultipartField
	MultipartBoundary string
	RequestTimeout    time.Duration
	// ReadTimeout bounds the wait for the response headers/first byte.
	ReadTimeout time.Duration
	// ModelPaths are JSONPath subsets used by the Model view to extract text
	// from each SSE data event, concatenated in order. Empty keeps the
	// provider heuristics.
	ModelPaths []string
	// UseCookies lets the client jar send saved cookies and store Set-Cookie
	// for this exchange. Requests with any other auth type stay cookie-free.
	UseCookies bool
}

// Handler receives a response as it arrives. Its methods are called from the
// request goroutine only, in order.
type Handler interface {
	OnHeaders(status int, header http.Header, contentType string, isSSE bool)
	OnChunk(p []byte)
	OnDone(err error)
}

// UploadProgressHandler is implemented by handlers that want multipart upload
// progress. The total is an estimate from part sizes, excluding boundaries.
type UploadProgressHandler interface {
	OnUploadProgress(written, total int64)
}

type MultipartField struct {
	Name        string
	Value       string
	FilePath    string
	FileName    string
	ContentType string
	Size        int64
}

type CookieRecord struct {
	URL      string `json:"url"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Path     string `json:"path,omitempty"`
	Domain   string `json:"domain,omitempty"`
	Expires  int64  `json:"expires,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	HTTPOnly bool   `json:"httpOnly,omitempty"`
	SameSite int    `json:"sameSite,omitempty"`
}

type persistentJar struct {
	mu   sync.Mutex
	jar  *cookiejar.Jar
	urls map[string]*url.URL
}

func newPersistentJar() *persistentJar {
	jar, _ := cookiejar.New(nil)
	return &persistentJar{jar: jar, urls: map[string]*url.URL{}}
}

func (j *persistentJar) remember(u *url.URL) {
	if u == nil {
		return
	}
	j.urls[u.Scheme+"://"+u.Host+u.Path] = u
}

func (j *persistentJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.remember(u)
	j.jar.SetCookies(u, cookies)
}

func (j *persistentJar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.remember(u)
	return j.jar.Cookies(u)
}

func (j *persistentJar) snapshot() []CookieRecord {
	j.mu.Lock()
	defer j.mu.Unlock()
	seen := map[string]bool{}
	var out []CookieRecord
	for _, u := range j.urls {
		for _, c := range j.jar.Cookies(u) {
			key := u.Host + "\x00" + c.Name + "\x00" + c.Path + "\x00" + c.Domain
			if seen[key] {
				continue
			}
			seen[key] = true
			expires := int64(0)
			if !c.Expires.IsZero() {
				expires = c.Expires.Unix()
			}
			out = append(out, CookieRecord{
				URL: u.String(), Name: c.Name, Value: c.Value, Path: c.Path, Domain: c.Domain,
				Expires: expires, Secure: c.Secure, HTTPOnly: c.HttpOnly, SameSite: int(c.SameSite),
			})
		}
	}
	return out
}

func (j *persistentJar) restore(records []CookieRecord) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, r := range records {
		u, err := url.Parse(r.URL)
		if err != nil || u.Host == "" {
			continue
		}
		c := &http.Cookie{
			Name: r.Name, Value: r.Value, Path: r.Path, Domain: r.Domain,
			Secure: r.Secure, HttpOnly: r.HTTPOnly, SameSite: http.SameSite(r.SameSite),
		}
		if r.Expires != 0 {
			c.Expires = time.Unix(r.Expires, 0)
		}
		j.remember(u)
		j.jar.SetCookies(u, []*http.Cookie{c})
	}
}

func (j *persistentJar) clear() {
	j.mu.Lock()
	defer j.mu.Unlock()
	jar, _ := cookiejar.New(nil)
	j.jar = jar
	j.urls = map[string]*url.URL{}
}

// ProxyConfig controls the transport proxy. Mode is system, off or manual.
type ProxyConfig struct {
	Mode    string `json:"mode"`
	URL     string `json:"url,omitempty"`
	NoProxy string `json:"noProxy,omitempty"`
}

const (
	ProxyModeSystem = "system"
	ProxyModeOff    = "off"
	ProxyModeManual = "manual"
)

type proxyState struct {
	cfg ProxyConfig
	url *url.URL
}

type Client struct {
	hc    *http.Client
	jar   *persistentJar
	proxy atomic.Value // proxyState
}

func NormalizeProxyConfig(cfg ProxyConfig) ProxyConfig {
	cfg.Mode = strings.ToLower(strings.TrimSpace(cfg.Mode))
	if cfg.Mode == "" {
		cfg.Mode = ProxyModeSystem
	}
	cfg.URL = strings.TrimSpace(cfg.URL)
	cfg.NoProxy = strings.TrimSpace(cfg.NoProxy)
	return cfg
}

// SetProxyConfig updates the proxy used by subsequent requests. Existing
// in-flight requests keep the proxy they already selected.
func (c *Client) SetProxyConfig(cfg ProxyConfig) error {
	if c == nil {
		return nil
	}
	cfg = NormalizeProxyConfig(cfg)
	state := proxyState{cfg: cfg}
	if cfg.Mode == ProxyModeManual {
		raw := cfg.URL
		if raw == "" {
			return errors.New("手动代理地址不能为空")
		}
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return errors.New("代理地址无效")
		}
		scheme := strings.ToLower(u.Scheme)
		if scheme != "http" && scheme != "https" {
			return errors.New("代理仅支持 http:// 或 https://")
		}
		cfg.URL = raw
		state.cfg = cfg
		state.url = u
	}
	c.proxy.Store(state)
	return nil
}

func (c *Client) proxyForRequest(req *http.Request) (*url.URL, error) {
	state, _ := c.proxy.Load().(proxyState)
	switch state.cfg.Mode {
	case ProxyModeOff:
		return nil, nil
	case ProxyModeManual:
		if state.url == nil || bypassProxy(req.URL.Hostname(), state.cfg.NoProxy) {
			return nil, nil
		}
		return state.url, nil
	default:
		return http.ProxyFromEnvironment(req)
	}
}

func bypassProxy(host, noProxy string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	for _, raw := range strings.FieldsFunc(noProxy, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		rule := strings.ToLower(strings.TrimSpace(raw))
		if rule == "" {
			continue
		}
		if rule == "*" {
			return true
		}
		rule = strings.TrimPrefix(rule, ".")
		if host == rule || strings.HasSuffix(host, "."+rule) {
			return true
		}
	}
	return false
}

func NewClient() *Client {
	jar := newPersistentJar()
	c := &Client{jar: jar}
	_ = c.SetProxyConfig(ProxyConfig{Mode: ProxyModeSystem})
	transport := &http.Transport{
		Proxy: c.proxyForRequest,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
		// Let Go ask for gzip and decompress it; other encodings are handled
		// below when the user asked for them explicitly.
		DisableCompression: false,
	}
	hc := &http.Client{
		Transport: transport,
		Jar:       jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			return nil
		},
	}
	c.hc = hc
	return c
}

// httpClientWithoutJar returns hc without its cookie jar, cloned so other
// requests keep their cookies. Auth type Cookie is the only opt-in.
func httpClientWithoutJar(hc *http.Client) *http.Client {
	if hc == nil || hc.Jar == nil {
		return hc
	}
	clone := *hc
	clone.Jar = nil
	return &clone
}

func (c *Client) SnapshotCookies() []CookieRecord {
	if c == nil || c.jar == nil {
		return nil
	}
	return c.jar.snapshot()
}

func (c *Client) RestoreCookies(records []CookieRecord) {
	if c != nil && c.jar != nil {
		c.jar.restore(records)
	}
}

func (c *Client) ClearCookies() {
	if c != nil && c.jar != nil {
		c.jar.clear()
	}
}

// ReplaceCookies rebuilds the jar from an edited snapshot.
func (c *Client) ReplaceCookies(records []CookieRecord) {
	if c == nil || c.jar == nil {
		return
	}
	c.jar.clear()
	c.jar.restore(records)
}

func (c *Client) CloseIdleConnections() {
	if c != nil && c.hc != nil {
		if tr, ok := c.hc.Transport.(*http.Transport); ok {
			tr.CloseIdleConnections()
		}
	}
}

// Execute sends spec and streams the response to h. It returns after
// OnDone; OnDone always runs, including on cancellation and timeout.
func (c *Client) Execute(ctx context.Context, spec Spec, h Handler) {
	if h == nil {
		return
	}
	err := c.execute(ctx, spec, h)
	h.OnDone(err)
}

func (c *Client) execute(ctx context.Context, spec Spec, h Handler) error {
	method := strings.ToUpper(strings.TrimSpace(spec.Method))
	if method == "" {
		method = "GET"
	}
	if strings.TrimSpace(spec.URL) == "" {
		return fmt.Errorf("URL 为空")
	}
	var body io.Reader
	var multipartContentType string
	var pipeWriter *io.PipeWriter
	if len(spec.Multipart) > 0 {
		pr, pw := io.Pipe()
		pipeWriter = pw
		body = pr
		var total int64
		for _, part := range spec.Multipart {
			total += part.Size
		}
		counted := &uploadCounter{writer: pw, total: total}
		if progress, ok := h.(UploadProgressHandler); ok {
			counted.progress = progress
		}
		writer := multipart.NewWriter(counted)
		if spec.MultipartBoundary != "" {
			_ = writer.SetBoundary(spec.MultipartBoundary)
		}
		multipartContentType = writer.FormDataContentType()
		go writeMultipartBody(writer, pw, spec.Multipart)
	} else if len(spec.Body) > 0 {
		body = bytes.NewReader(spec.Body)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSpace(spec.URL), body)
	if err != nil {
		if pipeWriter != nil {
			_ = pipeWriter.CloseWithError(err)
		}
		return err
	}
	if err != nil {
		return err
	}
	host := ""
	for _, hd := range spec.Headers {
		name := strings.TrimSpace(hd.Name)
		if name == "" {
			continue
		}
		switch strings.ToLower(name) {
		case "host":
			host = hd.Value
		case "content-length", "transfer-encoding", "connection", "upgrade", "expect":
			continue
		default:
			req.Header.Add(name, hd.Value)
		}
	}
	if host != "" {
		req.Host = host
	}
	if multipartContentType != "" {
		req.Header.Set("Content-Type", multipartContentType)
	}
	hc := c.hc
	if !spec.UseCookies {
		hc = httpClientWithoutJar(hc)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	contentType := resp.Header.Get("Content-Type")
	isSSE := strings.Contains(strings.ToLower(contentType), "text/event-stream")
	h.OnHeaders(resp.StatusCode, resp.Header, contentType, isSSE)

	reader, err := decodedReader(resp)
	if err != nil {
		return err
	}
	buf := make([]byte, 32*1024)
	for {
		n, rerr := reader.Read(buf)
		if n > 0 {
			h.OnChunk(buf[:n])
		}
		if rerr != nil {
			if rerr == io.EOF {
				return nil
			}
			return rerr
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

type uploadCounter struct {
	writer   io.Writer
	total    int64
	written  int64
	progress UploadProgressHandler
}

func (w *uploadCounter) Write(p []byte) (int, error) {
	n, err := w.writer.Write(p)
	if n > 0 {
		w.written += int64(n)
		if w.progress != nil {
			written := w.written
			if w.total > 0 && written > w.total {
				written = w.total
			}
			w.progress.OnUploadProgress(written, w.total)
		}
	}
	return n, err
}

func writeMultipartBody(writer *multipart.Writer, pipe *io.PipeWriter, parts []MultipartField) {
	var err error
	for _, part := range parts {
		if part.FilePath == "" {
			if err = writer.WriteField(part.Name, part.Value); err != nil {
				break
			}
			continue
		}
		header := make(textproto.MIMEHeader)
		fileName := part.FileName
		if fileName == "" {
			fileName = filepath.Base(part.FilePath)
		}
		contentType := part.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, part.Name, fileName))
		header.Set("Content-Type", contentType)
		var w io.Writer
		w, err = writer.CreatePart(header)
		if err != nil {
			break
		}
		f, openErr := os.Open(part.FilePath)
		if openErr != nil {
			err = openErr
			break
		}
		_, err = io.Copy(w, f)
		_ = f.Close()
		if err != nil {
			break
		}
	}
	if err != nil {
		_ = writer.Close()
		_ = pipe.CloseWithError(err)
		return
	}
	if err := writer.Close(); err != nil {
		_ = pipe.CloseWithError(err)
		return
	}
	_ = pipe.Close()
}

func decodedReader(resp *http.Response) (io.Reader, error) {
	if resp.Uncompressed {
		return resp.Body, nil
	}
	encoding := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding")))
	switch encoding {
	case "", "identity":
		return resp.Body, nil
	case "gzip", "x-gzip":
		r, err := newGzipReader(resp.Body)
		if err != nil {
			return nil, err
		}
		return r, nil
	case "deflate":
		return newDeflateReader(resp.Body)
	case "br":
		return brotli.NewReader(resp.Body), nil
	default:
		// Unknown encoding: hand the bytes through rather than lose them.
		return resp.Body, nil
	}
}
