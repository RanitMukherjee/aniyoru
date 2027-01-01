package ui

import (
	"os"
	"path/filepath"
	"testing"

	"aniyoru/internal/store"
)

func TestSyncplayProgressDecidesAutoNext(t *testing.T) {
	for _, c := range []struct {
		report string
		next   bool
	}{{"300.0 1420.0\n", false}, {"1420.0 1420.0\n", true}} {
		m := newAutoNextModel(t)
		m.progressFile = filepath.Join(t.TempDir(), "p")
		m.playEntry = store.Entry{Slug: "series", AnimeTitle: "Series", Episode: 1, Lang: "sub", Server: "Vidstream-2"}
		if err := os.WriteFile(m.progressFile, []byte(c.report), 0o600); err != nil {
			t.Fatal(err)
		}
		m.Update(playbackDoneMsg{mode: "syncplay"})
		if m.autoNextPending != c.next {
			t.Fatalf("%q: auto-next = %v, want %v", c.report, m.autoNextPending, c.next)
		}
		if e, ok, _ := m.cfg.Store.Get("series", 1); !ok || e.Duration != 1420 {
			t.Fatalf("progress not saved: %+v", e)
		}
	}
}
