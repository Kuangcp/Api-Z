package mcpserver

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const DefaultListen = "127.0.0.1:4765"

type Permissions struct {
	Read    bool `json:"read"`
	Execute bool `json:"execute"`
	Secrets bool `json:"secrets"`
}

type Limits struct {
	MaxBodyBytes        int64 `json:"maxBodyBytes"`
	MaxConcurrentSends  int   `json:"maxConcurrentSends"`
	RequestTimeoutMS    int   `json:"requestTimeoutMs"`
	CollectionTimeoutMS int   `json:"collectionTimeoutMs"`
}

type Config struct {
	Enabled     bool        `json:"enabled"`
	Listen      string      `json:"listen"`
	Token       string      `json:"token"`
	Permissions Permissions `json:"permissions"`
	Limits      Limits      `json:"limits"`
}

func DefaultConfig() Config {
	return Config{
		Listen:      DefaultListen,
		Permissions: Permissions{Read: true},
		Limits: Limits{
			MaxBodyBytes:        1 << 20,
			MaxConcurrentSends:  4,
			RequestTimeoutMS:    120000,
			CollectionTimeoutMS: 600000,
		},
	}
}

func ConfigPath(configDir string) string {
	return filepath.Join(configDir, "mcp-server.json")
}

func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return DefaultConfig(), err
	}
	return NormalizeConfig(cfg), nil
}

func NormalizeConfig(cfg Config) Config {
	if strings.TrimSpace(cfg.Listen) == "" {
		cfg.Listen = DefaultListen
	}
	if cfg.Limits.MaxBodyBytes <= 0 || cfg.Limits.MaxBodyBytes > 1<<20 {
		cfg.Limits.MaxBodyBytes = 1 << 20
	}
	if cfg.Limits.MaxConcurrentSends <= 0 {
		cfg.Limits.MaxConcurrentSends = 4
	}
	if cfg.Limits.RequestTimeoutMS <= 0 {
		cfg.Limits.RequestTimeoutMS = 120000
	}
	if cfg.Limits.CollectionTimeoutMS <= 0 {
		cfg.Limits.CollectionTimeoutMS = 600000
	}
	return cfg
}

func SaveConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	cfg = NormalizeConfig(cfg)
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func NewToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
