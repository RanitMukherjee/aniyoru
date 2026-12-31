package store

import (
	"path/filepath"
	"testing"
)

func TestHistorySaveAndLoad(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	entry := Entry{
		Slug:         "slug",
		AnimeTitle:   "Anime",
		Episode:      2,
		EpisodeTitle: "Episode 2",
		Lang:         "sub",
		Server:       "Vidstream-2",
	}
	if err := st.SaveMeta(entry); err != nil {
		t.Fatalf("SaveMeta: %v", err)
	}
	got, ok, err := st.Get("slug", 2)
	if err != nil || !ok {
		t.Fatalf("Get after SaveMeta: ok=%v err=%v", ok, err)
	}
	if got.Server != "Vidstream-2" || got.Position != 0 {
		t.Errorf("unexpected entry after SaveMeta: %+v", got)
	}

	entry.Position = 123.5
	entry.Duration = 1420
	entry.UpdatedAt = 100
	if err := st.SaveProgress(entry); err != nil {
		t.Fatalf("SaveProgress: %v", err)
	}
	// Saving metadata later must not clobber resume progress.
	entry.Lang = "dub"
	entry.Server = "Vidstream-1"
	if err := st.SaveMeta(entry); err != nil {
		t.Fatalf("SaveMeta second: %v", err)
	}
	got, _, err = st.Get("slug", 2)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Lang != "dub" || got.Server != "Vidstream-1" || got.Position != 123.5 || got.Duration != 1420 {
		t.Errorf("unexpected merged entry: %+v", got)
	}

	recent, err := st.Recent(10)
	if err != nil || len(recent) != 1 || recent[0].Slug != "slug" {
		t.Errorf("Recent = %+v, err=%v", recent, err)
	}
}
