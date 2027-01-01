package ui

import (
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/reanime"
	"aniyoru/internal/store"
)

func runeKey(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func TestSearchTypingDoesNotTriggerShortcuts(t *testing.T) {
	m := New(Config{DefaultAutoSkip: true})
	for _, r := range []rune("kjrq") {
		next, _ := m.Update(runeKey(r))
		m = next.(*Model)
	}
	if got := m.search.Value(); got != "kjrq" {
		t.Fatalf("search value = %q, want %q", got, "kjrq")
	}
	if m.showHistory {
		t.Fatal("typing switched to history")
	}
	if m.searching {
		t.Fatal("typing triggered a search")
	}
}

func TestSearchArrowKeysMoveResults(t *testing.T) {
	m := New(Config{})
	m.searchResults = []reanime.Anime{{Title: "A"}, {Title: "B"}, {Title: "C"}}
	m.setResults()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(*Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(*Model)
	if m.results.Index() != 2 {
		t.Fatalf("cursor = %d, want 2", m.results.Index())
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = next.(*Model)
	if m.results.Index() != 1 {
		t.Fatalf("cursor = %d, want 1", m.results.Index())
	}
}

func TestHistoryTabUsesShortcutsAndReturnsToSearch(t *testing.T) {
	m := New(Config{})
	m.history = []store.Entry{
		{Slug: "a", AnimeTitle: "A", Episode: 1},
		{Slug: "b", AnimeTitle: "B", Episode: 2},
	}
	m.setHistory()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(*Model)
	if !m.showHistory {
		t.Fatal("tab did not open history")
	}
	if m.search.Focused() {
		t.Fatal("search input should be blurred in history")
	}

	next, _ = m.Update(runeKey('j'))
	m = next.(*Model)
	if m.recent.Index() != 1 {
		t.Fatalf("history cursor = %d, want 1", m.recent.Index())
	}
	next, _ = m.Update(runeKey('k'))
	m = next.(*Model)
	if m.recent.Index() != 0 {
		t.Fatalf("history cursor = %d, want 0", m.recent.Index())
	}

	_, cmd := m.Update(runeKey('q'))
	if cmd == nil {
		t.Fatal("q in history should quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("q in history did not return a quit command")
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(*Model)
	if m.showHistory || !m.search.Focused() {
		t.Fatal("tab from history should refocus search")
	}
	next, _ = m.Update(runeKey('k'))
	m = next.(*Model)
	if m.search.Value() != "k" {
		t.Fatalf("search value after returning = %q, want k", m.search.Value())
	}
}

func TestHeadingShowsCountAndPage(t *testing.T) {
	l := newList(false)
	l.SetSize(80, 10)
	rows := make([]list.Item, 25)
	for i := range rows {
		rows[i] = row{label: "row"}
	}
	setRows(&l, rows)
	l.Select(12)
	got := stripANSI(heading("Results", l))
	for _, want := range []string{"Results", "25 total", "page 2/3"} {
		if !strings.Contains(got, want) {
			t.Errorf("heading %q missing %q", got, want)
		}
	}
}

func stripANSI(s string) string {
	var b strings.Builder
	inEscape := false
	for _, r := range s {
		if r == '\x1b' {
			inEscape = true
			continue
		}
		if inEscape {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEscape = false
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func newAutoNextModel(t *testing.T) *Model {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/history.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	m := New(Config{
		Store:           st,
		DefaultAutoSkip: true,
		DefaultAutoNext: true,
	})
	m.width, m.height = 110, 34
	m.anime = &reanime.AnimeDetail{
		Slug:  "series",
		Title: "Series",
		Episodes: []reanime.Episode{
			{Number: 1, Title: "One", HasSub: true, HasDub: true, Token: "t1"},
			{Number: 2, Title: "Two", HasSub: true, HasDub: true, Token: "t2"},
		},
	}
	m.setEpisodes()
	m.episode = m.anime.Episodes[0]
	m.view = viewServers
	m.groups = reanime.ServerGroups{
		Sub: []reanime.Server{{ID: "s1", Name: "HD"}, {ID: "s2", Name: "Vidstream-2"}},
		Dub: []reanime.Server{{ID: "d1", Name: "Vidstream-1"}},
	}
	m.lang = "sub"
	m.serverCursor = 1 // Vidstream-2
	m.autoSkip = true
	m.together = true
	m.room = "custom-room"
	return m
}

func TestPlaybackCompleted(t *testing.T) {
	cases := []struct {
		name     string
		mode     string
		entry    store.Entry
		hasEntry bool
		want     bool
	}{
		{"mpv near end", "mpv", store.Entry{Position: 1415, Duration: 1420}, true, true},
		{"mpv mid episode", "mpv", store.Entry{Position: 300, Duration: 1420}, true, false},
		{"mpv just before cutoff", "mpv", store.Entry{Position: 1399, Duration: 1420}, true, false},
		{"mpv at cutoff", "mpv", store.Entry{Position: 1400, Duration: 1420}, true, true},
		{"mpv short episode 90pct", "mpv", store.Entry{Position: 91, Duration: 100}, true, true},
		{"mpv closed before loading", "mpv", store.Entry{}, true, runtime.GOOS == "windows"},
		{"syncplay quit halfway", "syncplay", store.Entry{Position: 300, Duration: 1420}, true, false},
		{"syncplay quit at end", "syncplay", store.Entry{Position: 1420, Duration: 1420}, true, true},
	}
	for _, tc := range cases {
		if got := playbackCompleted(tc.mode, tc.entry, tc.hasEntry, false, nil); got != tc.want {
			t.Errorf("%s: playbackCompleted = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAutoNextKeepsSameConfig(t *testing.T) {
	m := newAutoNextModel(t)
	if err := m.cfg.Store.SaveProgress(store.Entry{
		Slug: "series", AnimeTitle: "Series", Episode: 1,
		Lang: "sub", Server: "Vidstream-2", Position: 1415, Duration: 1420,
	}); err != nil {
		t.Fatalf("seed progress: %v", err)
	}

	next, cmd := m.Update(playbackDoneMsg{mode: "mpv"})
	m = next.(*Model)
	if cmd == nil || !m.autoNextPending || !m.loading {
		t.Fatalf("playback finish should start auto-next: cmd=%v pending=%v loading=%v", cmd != nil, m.autoNextPending, m.loading)
	}
	if m.autoNextLang != "sub" || m.autoNextServer != "Vidstream-2" {
		t.Fatalf("auto-next config = %s/%s, want sub/Vidstream-2", m.autoNextLang, m.autoNextServer)
	}

	groups := reanime.ServerGroups{
		Sub: []reanime.Server{{ID: "n1", Name: "HD"}, {ID: "n2", Name: "Vidstream-2"}, {ID: "n3", Name: "Vidstream-1"}},
		Dub: []reanime.Server{{ID: "n4", Name: "Vidstream-1"}},
	}
	next, cmd = m.Update(serversLoadedMsg{episode: m.anime.Episodes[1], groups: groups})
	m = next.(*Model)
	if cmd == nil {
		t.Fatal("auto-next should resolve the stream without waiting for Enter")
	}
	if m.view != viewServers || m.episode.Number != 2 || m.episodes.Index() != 1 {
		t.Fatalf("episode state wrong: view=%v ep=%d cursor=%d", m.view, m.episode.Number, m.episodes.Index())
	}
	if m.lang != "sub" {
		t.Fatalf("lang = %q, want sub", m.lang)
	}
	if srv, ok := m.selectedServer(); !ok || srv.Name != "Vidstream-2" || srv.ID != "n2" {
		t.Fatalf("selected server = %+v, want next episode's Vidstream-2 (n2)", srv)
	}
	if !m.autoSkip || !m.together || m.room != "custom-room" || !m.autoNextResolving || !m.loading {
		t.Fatalf("config not preserved: autoSkip=%v together=%v room=%q resolving=%v loading=%v",
			m.autoSkip, m.together, m.room, m.autoNextResolving, m.loading)
	}

	// A resolve failure tries the other servers of the same language. Once all
	// have failed, auto-next stops on the next episode's server screen.
	for _, want := range []string{"Vidstream-1", "HD"} {
		next, cmd = m.Update(resolvedMsg{err: errFakeResolve})
		m = next.(*Model)
		if srv, _ := m.selectedServer(); cmd == nil || srv.Name != want || m.lang != "sub" {
			t.Fatalf("fallback = %s/%s, want sub/%s", m.lang, srv.Name, want)
		}
	}
	next, _ = m.Update(resolvedMsg{err: errFakeResolve})
	m = next.(*Model)
	if m.loading || m.resolving || m.autoNextResolving || m.episode.Number != 2 {
		t.Fatalf("resolve failure state wrong: loading=%v resolving=%v autoResolving=%v ep=%d", m.loading, m.resolving, m.autoNextResolving, m.episode.Number)
	}
	if !strings.Contains(m.errMsg, "Auto-next failed") {
		t.Fatalf("errMsg = %q, want Auto-next failed", m.errMsg)
	}
}

var errFakeResolve = &fakeError{"signing failed"}

type fakeError struct{ s string }

func (e *fakeError) Error() string { return e.s }

func TestAutoNextStopsWhenLanguageUnavailable(t *testing.T) {
	m := newAutoNextModel(t)
	m.episode = m.anime.Episodes[0]
	m.autoNextPending = true
	m.autoNextLang = "dub"
	m.autoNextServer = "Vidstream-1"
	m.loading = true

	groups := reanime.ServerGroups{
		Sub: []reanime.Server{{ID: "n1", Name: "HD"}, {ID: "n2", Name: "Vidstream-2"}},
	}
	next, cmd := m.Update(serversLoadedMsg{episode: m.anime.Episodes[1], groups: groups})
	m = next.(*Model)
	if cmd != nil {
		t.Fatal("auto-next must not silently switch language and auto-play")
	}
	if m.loading || m.autoNextPending || m.autoNextResolving {
		t.Fatalf("auto-next state not cleared: loading=%v pending=%v resolving=%v", m.loading, m.autoNextPending, m.autoNextResolving)
	}
	if m.view != viewServers || m.episode.Number != 2 {
		t.Fatalf("should show next episode server screen: view=%v ep=%d", m.view, m.episode.Number)
	}
	if m.lang != "sub" {
		t.Fatalf("fallback screen language = %q, want available sub", m.lang)
	}
	if !strings.Contains(m.errMsg, "no dub servers") {
		t.Fatalf("errMsg = %q, want missing dub message", m.errMsg)
	}
	if m.room != "custom-room" {
		t.Fatalf("custom room changed to %q", m.room)
	}
}

func TestAutoNextStopsWhenServerUnavailable(t *testing.T) {
	m := newAutoNextModel(t)
	m.autoNextPending = true
	m.autoNextLang = "sub"
	m.autoNextServer = "Hoshi"
	m.loading = true

	groups := reanime.ServerGroups{
		Sub: []reanime.Server{{ID: "n1", Name: "HD"}, {ID: "n2", Name: "Vidstream-2"}},
	}
	next, cmd := m.Update(serversLoadedMsg{episode: m.anime.Episodes[1], groups: groups})
	m = next.(*Model)
	if cmd != nil {
		t.Fatal("auto-next must not substitute a different server")
	}
	if m.lang != "sub" || m.view != viewServers || m.episode.Number != 2 {
		t.Fatalf("state = lang %q view %v ep %d", m.lang, m.view, m.episode.Number)
	}
	if !strings.Contains(m.errMsg, "Hoshi is not available for episode 2") {
		t.Fatalf("errMsg = %q, want missing server message", m.errMsg)
	}
}

func TestAutoNextStopsOnMidEpisodeQuit(t *testing.T) {
	m := newAutoNextModel(t)
	if err := m.cfg.Store.SaveProgress(store.Entry{
		Slug: "series", AnimeTitle: "Series", Episode: 1,
		Lang: "sub", Server: "Vidstream-2", Position: 300, Duration: 1420,
	}); err != nil {
		t.Fatalf("seed progress: %v", err)
	}
	next, cmd := m.Update(playbackDoneMsg{mode: "mpv"})
	m = next.(*Model)
	if cmd == nil {
		t.Fatal("history should still reload")
	}
	if m.autoNextPending || m.loading {
		t.Fatalf("mid-episode quit should not auto-next: pending=%v loading=%v", m.autoNextPending, m.loading)
	}
	if m.status != "Playback stopped" {
		t.Fatalf("status = %q, want Playback stopped", m.status)
	}
}

func TestAutoNextAtLastEpisodeAndWhenDisabled(t *testing.T) {
	m := newAutoNextModel(t)
	m.episode = m.anime.Episodes[1]
	if err := m.cfg.Store.SaveProgress(store.Entry{
		Slug: "series", AnimeTitle: "Series", Episode: 2,
		Lang: "sub", Server: "Vidstream-2", Position: 1415, Duration: 1420,
	}); err != nil {
		t.Fatalf("seed progress: %v", err)
	}
	next, _ := m.Update(playbackDoneMsg{mode: "mpv"})
	m = next.(*Model)
	if m.autoNextPending || !strings.Contains(m.status, "no next episode") {
		t.Fatalf("last episode state: pending=%v status=%q", m.autoNextPending, m.status)
	}

	// Disabled auto-next on a non-final episode returns to the server screen.
	m = newAutoNextModel(t)
	m.autoNext = false
	if err := m.cfg.Store.SaveProgress(store.Entry{
		Slug: "series", AnimeTitle: "Series", Episode: 1,
		Lang: "sub", Server: "Vidstream-2", Position: 1415, Duration: 1420,
	}); err != nil {
		t.Fatalf("seed progress: %v", err)
	}
	next, _ = m.Update(playbackDoneMsg{mode: "mpv"})
	m = next.(*Model)
	if m.autoNextPending || m.status != "Playback finished" {
		t.Fatalf("disabled auto-next state: pending=%v status=%q", m.autoNextPending, m.status)
	}
	// n toggles auto-next on the server screen.
	next, _ = m.Update(runeKey('n'))
	m = next.(*Model)
	if !m.autoNext {
		t.Fatal("n should toggle auto-next back on")
	}
}

func TestAutoNextKeepsRoom(t *testing.T) {
	m := newAutoNextModel(t)
	m.room = "quiet-otter-4821"
	m.autoNextPending = true
	m.autoNextLang = "sub"
	m.autoNextServer = "Vidstream-2"
	m.loading = true

	groups := reanime.ServerGroups{Sub: []reanime.Server{{ID: "n2", Name: "Vidstream-2"}}}
	next, _ := m.Update(serversLoadedMsg{episode: m.anime.Episodes[1], groups: groups})
	m = next.(*Model)
	if m.room != "quiet-otter-4821" {
		t.Fatalf("room = %q, want it unchanged", m.room)
	}
}

func TestPlaybackCompletedAfterOutroSkip(t *testing.T) {
	outro := &reanime.Segment{Start: 1330, End: 1420}
	mid := store.Entry{Position: 1329, Duration: 1420}
	if !playbackCompleted("mpv", mid, true, true, outro) {
		t.Fatal("auto-skip outro jump to end should count as completed")
	}
	if playbackCompleted("mpv", mid, true, false, outro) {
		t.Fatal("without auto-skip, leaving before the end should not count as completed")
	}
	postCredits := store.Entry{Position: 1329, Duration: 1500}
	if playbackCompleted("mpv", postCredits, true, true, outro) {
		t.Fatal("outro far from episode end should not count as completed")
	}
}
