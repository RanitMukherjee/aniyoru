package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"aniyoru/internal/graphics"
	"aniyoru/internal/reanime"
)

func TestPosterSurvivesTruncationAndKeepsLayout(t *testing.T) {
	m := New(Config{Graphics: graphics.Terminal{CellW: 9, CellH: 20}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.Update(browseMsg{items: []reanime.Anime{{Slug: "a", Title: "A", Image: "x"}}})
	plain := m.View()
	const sixel = "\x1bPq#0;2;0;0;0#0~~~\x1b\\"
	m.Update(posterMsg{key: m.posterKey(), poster: poster{data: sixel, width: 90}})
	drawn := m.View()

	before, after := strings.Split(plain, "\n"), strings.Split(drawn, "\n")
	if len(before) != len(after) || len(after) > 30 {
		t.Fatalf("lines %d -> %d", len(before), len(after))
	}
	for i := range after {
		// Bubble Tea truncates every line to the window width.
		cut := ansi.Truncate(after[i], 120, "")
		if ansi.StringWidth(cut) != ansi.StringWidth(before[i]) {
			t.Fatalf("line %d changed width", i)
		}
		if _, rows := m.posterSize(); i >= posterTop && i < posterTop+rows && cut == before[i] {
			t.Fatalf("line %d under the poster is not marked", i)
		}
	}
	if last := ansi.Truncate(after[len(after)-1], 120, ""); !strings.Contains(last, sixel) {
		t.Fatalf("image lost in truncation: %q", last)
	}

	// Without Sixel support nothing is reserved or drawn.
	off := New(Config{})
	off.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	off.Update(browseMsg{items: []reanime.Anime{{Slug: "a", Title: "A", Image: "x"}}})
	if off.posterKey() != "" || strings.Contains(off.View(), "\x1bP") {
		t.Fatal("poster used without support")
	}
}
