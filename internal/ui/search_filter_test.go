package ui

import (
	"testing"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/reanime"
	"aniyoru/internal/settings"
)

func press(m *Model, keys ...tea.KeyMsg) *Model {
	for _, k := range keys {
		next, cmd := m.Update(k)
		m = next.(*Model)
		deliverMatches(m, cmd)
	}
	return m
}

// deliverMatches runs the command so the list's filter results reach the model.
func deliverMatches(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			deliverMatches(m, c)
		}
	case list.FilterMatchesMsg:
		m.Update(msg)
	}
}

func TestLiveSearchSendsOnlyTheLatestQuery(t *testing.T) {
	m := New(Config{})
	m = press(m, runeKey('r'), runeKey('e'))
	if _, cmd := m.Update(searchTickMsg{seq: m.searchSeq - 1}); cmd != nil || m.searching {
		t.Fatal("a stale timer must not search")
	}
	if _, cmd := m.Update(searchTickMsg{seq: m.searchSeq}); cmd == nil || !m.searching {
		t.Fatal("the latest timer should search")
	}
	m.Update(browseMsg{keyword: "r", items: []reanime.Anime{{Title: "old"}}})
	if len(m.searchResults) != 0 {
		t.Fatal("a late reply for an older query must be ignored")
	}
	m.Update(browseMsg{keyword: "re", items: []reanime.Anime{{Title: "new"}}})
	if m.searching || len(m.searchResults) != 1 {
		t.Fatalf("searching=%v results=%v", m.searching, m.searchResults)
	}
}

func TestEpisodeFilter(t *testing.T) {
	m := New(Config{})
	m.view = viewAnime
	m.anime = &reanime.AnimeDetail{Slug: "s"}
	for n := 1; n <= 20; n++ {
		m.anime.Episodes = append(m.anime.Episodes, reanime.Episode{Number: n})
	}
	m.anime.Episodes[6].Title = "Return by death"
	m.setEpisodes()

	m = press(m, runeKey('/'), runeKey('1'), runeKey('2'))
	if m.episodes.GlobalIndex() != 11 || len(m.episodes.VisibleItems()) != 1 {
		t.Fatalf("number filter: index=%d visible=%d", m.episodes.GlobalIndex(), len(m.episodes.VisibleItems()))
	}
	m = press(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.filtering() || len(m.episodes.VisibleItems()) != 20 || m.episodes.Index() != 11 {
		t.Fatal("esc should restore the list and keep the selection")
	}
	m = press(m, runeKey('/'), runeKey('r'), runeKey('t'), runeKey('n'))
	if m.episodes.GlobalIndex() != 6 {
		t.Fatalf("fuzzy filter index = %d, want 6", m.episodes.GlobalIndex())
	}
	// Letters that are shortcuts elsewhere are text here.
	m = press(m, runeKey('q'), runeKey('j'))
	if !m.filtering() || m.episodes.FilterValue() != "rtnqj" {
		t.Fatalf("filter = %q", m.episodes.FilterValue())
	}
}

func TestServerScreenChoicesAreRemembered(t *testing.T) {
	var saved settings.Settings
	m := New(Config{DefaultAutoSkip: true, DefaultAutoNext: true, Prefs: settings.Default(), SavePrefs: func(s settings.Settings) error { saved = s; return nil }})
	m.view = viewServers
	m.lang = "sub"
	m.groups = reanime.ServerGroups{
		Sub: []reanime.Server{{Name: "HD"}, {Name: "Vidstream-2"}},
		Dub: []reanime.Server{{Name: "Vidstream-1"}},
	}
	press(m, tea.KeyMsg{Type: tea.KeyDown}, runeKey('a'), runeKey('l'))
	if saved.Server != "Vidstream-2" || saved.AutoSkip || saved.Lang != "dub" || !saved.AutoNext {
		t.Fatalf("saved = %+v", saved)
	}
}

func TestArrowKeysPageThroughEpisodes(t *testing.T) {
	m := New(Config{})
	m.view = viewAnime
	m.anime = &reanime.AnimeDetail{Slug: "s"}
	for n := 1; n <= 100; n++ {
		m.anime.Episodes = append(m.anime.Episodes, reanime.Episode{Number: n})
	}
	m.setEpisodes()
	m = press(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.episodes.Paginator.Page != 1 {
		t.Fatalf("page after right = %d", m.episodes.Paginator.Page)
	}
	m = press(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.episodes.Paginator.Page != 0 {
		t.Fatalf("page after left = %d", m.episodes.Paginator.Page)
	}
}
