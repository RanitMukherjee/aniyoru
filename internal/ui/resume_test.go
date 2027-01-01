package ui

import (
	"os/exec"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/graphics"
	"aniyoru/internal/reanime"
	"aniyoru/internal/store"
)

func TestResumeItemsOnePerSeries(t *testing.T) {
	got := resumeItems([]store.Entry{ // newest first
		{Slug: "a", Episode: 5, Position: 300, Duration: 1420},
		{Slug: "b", Episode: 2, Position: 1330, Duration: 1420},
		{Slug: "a", Episode: 4, Position: 1420, Duration: 1420},
	})
	if len(got) != 2 || got[0].episode != 5 || got[1].episode != 3 || !got[1].finished() {
		t.Fatalf("got %+v", got)
	}
}

func TestStartsOnContinueAndTypingSearches(t *testing.T) {
	m := New(Config{})
	m.Update(historyMsg{entries: []store.Entry{{Slug: "a", AnimeTitle: "A", Episode: 1}}})
	if !m.showResume || m.search.Focused() {
		t.Fatal("should start on Continue")
	}
	press(m, runeKey('q'))
	if m.showResume || !m.search.Focused() || m.search.Value() != "q" {
		t.Fatalf("typing should search: resume=%v value=%q", m.showResume, m.search.Value())
	}
	if empty := New(Config{}); true {
		empty.Update(historyMsg{})
		if empty.showResume {
			t.Fatal("Continue shown without history")
		}
	}
}

func TestContinueGoesToServers(t *testing.T) {
	m := New(Config{})
	m.Update(historyMsg{entries: []store.Entry{{Slug: "a", AnimeTitle: "A", Episode: 1, Position: 99, Duration: 100}}})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	detail := &reanime.AnimeDetail{Slug: "a", Title: "A", Episodes: []reanime.Episode{{Number: 1}, {Number: 2}}}
	_, cmd := m.Update(animeLoadedMsg{detail: detail})
	if cmd == nil || !m.loading || m.episodes.Index() != 1 {
		t.Fatalf("should load servers for episode 2: loading=%v index=%d", m.loading, m.episodes.Index())
	}

	// Caught up: stay on the episode list and say so.
	m.prefEpisode, m.continuing, m.loading = 3, true, false
	m.Update(animeLoadedMsg{detail: detail})
	if m.loading || m.view != viewAnime || m.status == "" {
		t.Fatalf("loading=%v view=%v status=%q", m.loading, m.view, m.status)
	}
}

func TestUnplayableStreamTriesNextServer(t *testing.T) {
	m := newAutoNextModel(t)
	m.together = false
	err := exec.Command("sh", "-c", "exit 2").Run()
	_, cmd := m.Update(playbackDoneMsg{mode: "mpv", err: err})
	if srv, _ := m.selectedServer(); cmd == nil || srv.Name != "HD" || !m.loading {
		t.Fatalf("server = %s, loading = %v", srv.Name, m.loading)
	}
	// Any other exit status is not the server's fault.
	m = newAutoNextModel(t)
	m.Update(playbackDoneMsg{mode: "mpv", err: exec.Command("sh", "-c", "exit 4").Run()})
	if srv, _ := m.selectedServer(); srv.Name != "Vidstream-2" || m.loading {
		t.Fatalf("server = %s, loading = %v", srv.Name, m.loading)
	}
}

func TestContinuePaneShowsPosterAndDescription(t *testing.T) {
	m := New(Config{Graphics: graphics.Terminal{CellW: 9, CellH: 20}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	_, cmd := m.Update(historyMsg{entries: []store.Entry{{Slug: "a", AnimeTitle: "A", Episode: 1, EpisodeTitle: "Episode 1"}}})
	if cmd == nil || m.synopsisKey != "resume a" {
		t.Fatalf("no fetch scheduled: %q", m.synopsisKey)
	}
	// A short preview from Search is not enough here.
	m.synopses["a"] = "short..."
	if m.fetchSelected("a") == nil {
		t.Fatal("series page not fetched")
	}
	_, cmd = m.Update(seriesMsg{detail: &reanime.AnimeDetail{Slug: "a", Synopsis: "A full description.", Image: "x"}})
	if cmd == nil || m.loadPoster(m.posterKey()) == nil {
		t.Fatal("poster not requested once its address is known")
	}
	m.Update(posterMsg{key: m.posterKey(), poster: poster{data: "\x1bPq~\x1b\\", width: 90}})
	view := stripANSI(m.View())
	if !strings.Contains(view, "A full description.") || !strings.Contains(m.View(), "\x1bPq~") {
		t.Fatalf("description or poster missing:\n%s", view)
	}
	if strings.Count(view, "Episode 1") != 1 {
		t.Fatalf("episode title repeated:\n%s", view)
	}
}
