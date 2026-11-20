package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	mcpclient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	mcpsdk "github.com/mark3labs/mcp-go/mcp"
)

const clientName = "Api-Z"
const clientVersion = "0.1.0"

type Config struct {
	Endpoint        string
	ProtocolVersion string // empty = let mcp-go prefer the newest and negotiate down
	Headers         map[string]string
	Timeout         time.Duration
	OnLog           func(LogEntry)
}

type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type PromptArg struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

type Kind string

const (
	KindTool             Kind = "tool"
	KindResource         Kind = "resource"
	KindResourceTemplate Kind = "resource_template"
	KindPrompt           Kind = "prompt"
)

type Item struct {
	Kind        Kind            `json:"kind"`
	Identity    string          `json:"identity"`
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	URI         string          `json:"uri,omitempty"`
	MIMEType    string          `json:"mimeType,omitempty"`
	Schema      json.RawMessage `json:"schema,omitempty"`
	Arguments   []PromptArg     `json:"arguments,omitempty"`
}

type Catalog struct {
	Items           []Item
	ProtocolVersion string
	SessionID       string
	ServerInfo      ServerInfo
	Capabilities    json.RawMessage
	Instructions    string
}

type SessionInfo struct {
	Endpoint        string
	ProtocolVersion string
	SessionID       string
	ServerInfo      ServerInfo
}

type Session struct {
	client      *mcpclient.Client
	endpoint    string
	version     string
	sessionID   string
	info        ServerInfo
	caps        json.RawMessage
	instruction string
}

func NewSession(ctx context.Context, cfg Config) (*Session, error) {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	opts := []transport.StreamableHTTPCOption{
		transport.WithHTTPTimeout(cfg.Timeout),
	}
	if len(cfg.Headers) > 0 {
		opts = append(opts, transport.WithHTTPHeaders(cfg.Headers))
	}
	httpTransport, err := transport.NewStreamableHTTP(cfg.Endpoint, opts...)
	if err != nil {
		return nil, err
	}
	var tr transport.Interface = httpTransport
	if cfg.OnLog != nil {
		tr = &loggingTransport{inner: httpTransport, onLog: cfg.OnLog}
	}
	clientOpts := []mcpclient.ClientOption{}
	if cfg.ProtocolVersion != "" {
		clientOpts = append(clientOpts, mcpclient.WithProtocolVersion(cfg.ProtocolVersion))
	}
	cli := mcpclient.NewClient(tr, clientOpts...)
	if err := cli.Start(ctx); err != nil {
		_ = cli.Close()
		return nil, err
	}
	initReq := mcpsdk.InitializeRequest{Params: mcpsdk.InitializeParams{
		ProtocolVersion: cfg.ProtocolVersion,
		ClientInfo:      mcpsdk.Implementation{Name: clientName, Version: clientVersion},
	}}
	result, err := cli.Initialize(ctx, initReq)
	if err != nil {
		_ = cli.Close()
		return nil, fmt.Errorf("MCP 初始化失败: %w", err)
	}
	caps, _ := json.Marshal(result.Capabilities)
	return &Session{
		client:      cli,
		endpoint:    cfg.Endpoint,
		version:     result.ProtocolVersion,
		sessionID:   cli.GetSessionId(),
		info:        ServerInfo{Name: result.ServerInfo.Name, Version: result.ServerInfo.Version},
		caps:        caps,
		instruction: result.Instructions,
	}, nil
}

func (s *Session) Close() error {
	if s == nil || s.client == nil {
		return nil
	}
	return s.client.Close()
}

func (s *Session) ProtocolVersion() string       { return s.version }
func (s *Session) SessionID() string             { return s.sessionID }
func (s *Session) Endpoint() string              { return s.endpoint }
func (s *Session) ServerInfo() ServerInfo        { return s.info }
func (s *Session) Capabilities() json.RawMessage { return s.caps }
func (s *Session) Instructions() string          { return s.instruction }

// Catalog fetches the supported MCP catalogs. A capability the server did not
// advertise is skipped rather than treated as an error.
func (s *Session) Catalog(ctx context.Context) (Catalog, error) {
	caps := s.client.GetServerCapabilities()
	out := Catalog{
		ProtocolVersion: s.version,
		SessionID:       s.sessionID,
		ServerInfo:      s.info,
		Capabilities:    s.caps,
		Instructions:    s.instruction,
	}
	if caps.Tools != nil {
		res, err := s.client.ListTools(ctx, mcpsdk.ListToolsRequest{})
		if err != nil {
			return out, fmt.Errorf("tools/list: %w", err)
		}
		for _, tool := range res.Tools {
			schema, _ := json.Marshal(tool.InputSchema)
			out.Items = append(out.Items, Item{
				Kind: KindTool, Identity: tool.Name, Name: tool.Name, Title: tool.Title,
				Description: tool.Description, Schema: schema,
			})
		}
	}
	if caps.Resources != nil {
		res, err := s.client.ListResources(ctx, mcpsdk.ListResourcesRequest{})
		if err != nil {
			return out, fmt.Errorf("resources/list: %w", err)
		}
		for _, r := range res.Resources {
			name := r.Name
			if name == "" {
				name = r.URI
			}
			out.Items = append(out.Items, Item{
				Kind: KindResource, Identity: r.URI, Name: name, Title: r.Title,
				Description: r.Description, URI: r.URI, MIMEType: r.MIMEType,
			})
		}
		templates, err := s.client.ListResourceTemplates(ctx, mcpsdk.ListResourceTemplatesRequest{})
		if err != nil {
			return out, fmt.Errorf("resources/templates/list: %w", err)
		}
		for _, tpl := range templates.ResourceTemplates {
			uri := ""
			if tpl.URITemplate != nil {
				uri = tpl.URITemplate.Raw()
			}
			name := tpl.Name
			if name == "" {
				name = uri
			}
			out.Items = append(out.Items, Item{
				Kind: KindResourceTemplate, Identity: uri, Name: name, Title: tpl.Title,
				Description: tpl.Description, URI: uri, MIMEType: tpl.MIMEType,
			})
		}
	}
	if caps.Prompts != nil {
		res, err := s.client.ListPrompts(ctx, mcpsdk.ListPromptsRequest{})
		if err != nil {
			return out, fmt.Errorf("prompts/list: %w", err)
		}
		for _, p := range res.Prompts {
			args := make([]PromptArg, 0, len(p.Arguments))
			for _, a := range p.Arguments {
				args = append(args, PromptArg{Name: a.Name, Description: a.Description, Required: a.Required})
			}
			out.Items = append(out.Items, Item{
				Kind: KindPrompt, Identity: p.Name, Name: p.Name, Title: p.Title,
				Description: p.Description, Arguments: args,
			})
		}
	}
	return out, nil
}
