package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"api-z/httpclient"
)

type CookieFile struct {
	Cookies []httpclient.CookieRecord `json:"cookies"`
}

func CookiePath(configDir string) string {
	return filepath.Join(configDir, "cookies.json")
}

func LoadCookies(path string) []httpclient.CookieRecord {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var f CookieFile
	if json.Unmarshal(b, &f) != nil {
		return nil
	}
	return f.Cookies
}

func SaveCookies(path string, cookies []httpclient.CookieRecord) error {
	if len(cookies) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return writeJSON(path, CookieFile{Cookies: cookies})
}
