package mcpserver

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	mcpsdk "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"

	"api-z/app"
	"api-z/version"
)

type Options struct {
	Store       *app.Store
	Paths       app.Paths
	Config      Config
	OpenRequest func(context.Context, string) error
	SendRequest app.MCPSendFunc
}

type Server struct {
	store       *app.Store
	paths       app.Paths
	cfg         Config
	mcp         *mcpgo.MCPServer
	stream      *mcpgo.StreamableHTTPServer
	openRequest func(context.Context, string) error
	sendViaUI   app.MCPSendFunc
	sendSem     chan struct{}

	mu       sync.Mutex
	http     *http.Server
	listener net.Listener
	endpoint string
	running  bool
}

func New(opts Options) *Server {
	cfg := NormalizeConfig(opts.Config)
	s := &Server{store: opts.Store, paths: opts.Paths, cfg: cfg, openRequest: opts.OpenRequest, sendViaUI: opts.SendRequest}
	if cfg.Limits.MaxConcurrentSends > 0 {
		s.sendSem = make(chan struct{}, cfg.Limits.MaxConcurrentSends)
	}
	s.mcp = mcpgo.NewMCPServer("api-z", version.String(),
		mcpgo.WithInstructions("Api-Z local API debugger. Read the tree/request first; use send_request only when execute permission is enabled."),
	)
	s.registerTools()
	s.registerResources()
	return s
}

func (s *Server) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *Server) Endpoint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.endpoint
}

func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return errors.New("MCP Server 已在运行")
	}
	cfg := s.cfg
	listen := strings.TrimSpace(cfg.Listen)
	if listen == "" {
		listen = DefaultListen
	}
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("监听地址无效: %w", err)
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		s.mu.Unlock()
		return errors.New("第一版 MCP Server 只允许绑定回环地址")
	}
	if strings.TrimSpace(cfg.Token) == "" {
		s.mu.Unlock()
		return errors.New("MCP Server token 为空")
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	s.stream = mcpgo.NewStreamableHTTPServer(s.mcp)
	mux := http.NewServeMux()
	mux.Handle("/mcp", s.requireAuth(s.stream))
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	s.http = srv
	s.listener = ln
	s.running = true
	s.endpoint = "http://" + ln.Addr().String() + "/mcp"
	_ = ctx
	s.mu.Unlock()

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			app.LogWarn("mcp-server", "serve stopped", "err", err.Error())
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
		}
	}()
	app.LogInfo("mcp-server", "started", "endpoint", s.Endpoint())
	return nil
}

func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	srv, stream := s.http, s.stream
	s.running = false
	s.http = nil
	s.stream = nil
	s.listener = nil
	s.endpoint = ""
	s.mu.Unlock()
	if stream != nil {
		_ = stream.Shutdown(ctx)
	}
	if srv != nil {
		_ = srv.Shutdown(ctx)
	}
	app.LogInfo("mcp-server", "stopped")
	return nil
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		token := s.cfg.Token
		s.mu.Unlock()
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		got := strings.TrimPrefix(auth, "Bearer ")
		if token == "" || len(got) != len(token) || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="api-z"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) acquireSend(ctx context.Context) (func(), error) {
	if s.sendSem == nil {
		return func() {}, nil
	}
	select {
	case s.sendSem <- struct{}{}:
		return func() { <-s.sendSem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Server) toolAllowed(tool string) error {
	s.mu.Lock()
	perms := s.cfg.Permissions
	s.mu.Unlock()
	switch {
	case strings.HasPrefix(tool, "apiz_list_"), strings.HasPrefix(tool, "apiz_get_"):
		if !perms.Read {
			return errors.New("MCP Server 未开启 read 权限")
		}
	case tool == "apiz_send_request", tool == "apiz_run_collection", tool == "apiz_open_request":
		if !perms.Execute {
			return errors.New("MCP Server 未开启 execute 权限")
		}
	}
	return nil
}

func (s *Server) limits() Limits {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Limits
}

func (s *Server) secretsAllowed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Permissions.Secrets
}

func toolResult(v any) (*mcpsdk.CallToolResult, error) {
	b, err := jsonMarshal(v)
	if err != nil {
		return mcpsdk.NewToolResultError(err.Error()), nil
	}
	return mcpsdk.NewToolResultStructured(v, string(b)), nil
}

func toolErr(err error) (*mcpsdk.CallToolResult, error) {
	return mcpsdk.NewToolResultError(err.Error()), nil
}
