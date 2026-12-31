package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json")
	s, err := Load(path)
	if err != nil || s != Default() {
		t.Fatalf("missing file: %+v, %v", s, err)
	}
	s.Lang, s.AutoSkip = "dub", false
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || got != s {
		t.Fatalf("round trip: %+v, %v", got, err)
	}
	os.WriteFile(path, []byte("{broken"), 0o600)
	if got, err := Load(path); err == nil || got != Default() {
		t.Fatalf("damaged file: %+v, %v", got, err)
	}
}
