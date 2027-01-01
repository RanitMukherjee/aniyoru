// Package settings remembers the user's choices between launches.
package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Settings holds the remembered choices. The Syncplay password and room are
// deliberately not stored.
type Settings struct {
	Lang     string `json:"lang,omitempty"`   // sub or dub
	Server   string `json:"server,omitempty"` // server name
	SubLang  string `json:"sub_lang"`
	Name     string `json:"name,omitempty"` // Syncplay username
	AutoSkip bool   `json:"auto_skip"`
	AutoNext bool   `json:"auto_next"`
	Together bool   `json:"together"`
}

// Default is used for anything not yet saved.
func Default() Settings {
	return Settings{SubLang: "english", AutoSkip: true, AutoNext: true}
}

// Load reads path. A missing file is not an error; an unreadable or damaged
// one returns the defaults with the error.
func Load(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	s := Default()
	if err := json.Unmarshal(data, &s); err != nil {
		return Default(), err
	}
	return s, nil
}

// Save writes s to path, replacing it atomically.
func Save(path string, s Settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
