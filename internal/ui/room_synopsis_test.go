package ui

import (
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/reanime"
	"aniyoru/internal/settings"
)

func TestRoomCodeIsRandomUnlessGiven(t *testing.T) {
	code := New(Config{}).room
	if !regexp.MustCompile(`^[a-z]+-[a-z]+-\d{4}$`).MatchString(code) || len(code) > 35 {
		t.Fatalf("room = %q", code)
	}
	if got := New(Config{DefaultRoom: "ours"}).room; got != "ours" {
		t.Fatalf("room = %q, want ours", got)
	}
}

func TestNameEditedInAppIsSaved(t *testing.T) {
	var saved settings.Settings
	m := New(Config{SyncplayName: "old", SavePrefs: func(s settings.Settings) error { saved = s; return nil }})
	m.view, m.together = viewServers, true
	press(m, runeKey('u'))
	m.nameInput.SetValue("new")
	press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.cfg.SyncplayName != "new" || saved.Name != "new" || m.editingName {
		t.Fatalf("name = %q, saved = %q, editing = %v", m.cfg.SyncplayName, saved.Name, m.editingName)
	}
}

func TestSearchPaneShowsFetchedSynopsis(t *testing.T) {
	m := New(Config{})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	_, cmd := m.Update(browseMsg{items: []reanime.Anime{{Slug: "a", Title: "A"}}})
	if cmd == nil || m.synopsisSlug != "a" {
		t.Fatal("no fetch scheduled for the selected result")
	}
	m.Update(synopsisMsg{slug: "a", text: "A pirate sets sail. " + strings.Repeat("More. ", 500)})
	view := stripANSI(m.View())
	if !strings.Contains(view, "A pirate sets sail.") || !strings.Contains(view, "…") {
		t.Fatalf("synopsis missing or not cut:\n%s", view)
	}
	if n := strings.Count(view, "\n") + 1; n > 30 {
		t.Fatalf("view is %d lines tall", n)
	}
}
