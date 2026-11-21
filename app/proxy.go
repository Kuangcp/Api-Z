package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"api-z/httpclient"
)

type ProxyFile struct {
	Proxy httpclient.ProxyConfig `json:"proxy"`
}

func ProxyPrefsPath(configDir string) string {
	return filepath.Join(configDir, "proxy.json")
}

func LoadProxyPrefs(path string) httpclient.ProxyConfig {
	cfg := httpclient.ProxyConfig{Mode: httpclient.ProxyModeSystem}
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	var f ProxyFile
	if json.Unmarshal(b, &f) != nil {
		return cfg
	}
	cfg = httpclient.NormalizeProxyConfig(f.Proxy)
	if cfg.Mode == "" {
		cfg.Mode = httpclient.ProxyModeSystem
	}
	return cfg
}

func SaveProxyPrefs(path string, cfg httpclient.ProxyConfig) error {
	cfg = httpclient.NormalizeProxyConfig(cfg)
	return writeJSON(path, ProxyFile{Proxy: cfg})
}
