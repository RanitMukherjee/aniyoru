package ui

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/reanime"
)

func TestMoreResultsLoadNearTheEnd(t *testing.T) {
	page := func(from, n int) (out []reanime.Anime) {
		for i := from; i < from+n; i++ {
			out = append(out, reanime.Anime{Slug: fmt.Sprint(i), Title: fmt.Sprint("Show ", i)})
		}
		return out
	}
	m := New(Config{})
	m.Update(browseMsg{items: page(0, 10), more: true})
	down := tea.KeyMsg{Type: tea.KeyDown}
	for range 4 {
		m.Update(down)
	}
	if m.loadingMore {
		t.Fatal("fetched too early")
	}
	if _, cmd := m.Update(down); cmd == nil || !m.loadingMore {
		t.Fatal("next page not requested near the end")
	}
	at := m.results.Index()
	m.Update(moreMsg{keyword: "old", page: 2, items: page(50, 3)})
	if len(m.searchResults) != 10 {
		t.Fatal("answer for another search was added")
	}
	m.Update(moreMsg{page: 2, items: page(9, 5)}) // one repeat
	if len(m.searchResults) != 14 || m.results.Index() != at || m.nextPage != 0 {
		t.Fatalf("results=%d index=%d next=%d", len(m.searchResults), m.results.Index(), m.nextPage)
	}
}
