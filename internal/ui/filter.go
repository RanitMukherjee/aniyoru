package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/sahilm/fuzzy"
)

// The filter narrows the episode or history list that is already loaded.
// Cursors always index the full list; filtering only limits what is shown.

func (m *Model) filterTargets() []string {
	var out []string
	switch {
	case m.view == viewAnime && m.anime != nil:
		for _, ep := range m.anime.Episodes {
			out = append(out, fmt.Sprintf("EP %02d %s", ep.Number, ep.Title))
		}
	case m.view == viewSearch && m.showHistory:
		for _, e := range m.history {
			out = append(out, fmt.Sprintf("%s EP %d %s", e.AnimeTitle, e.Episode, e.EpisodeTitle))
		}
	}
	return out
}

// visible returns the indices of the list items to show, best match first.
func (m *Model) visible() []int {
	targets := m.filterTargets()
	query := ""
	if m.filtering {
		query = strings.TrimSpace(m.filter.Value())
	}
	out := make([]int, 0, len(targets))
	if query == "" {
		for i := range targets {
			out = append(out, i)
		}
		return out
	}
	// A number on the episode list means an episode number, exact match first.
	if _, err := strconv.Atoi(query); err == nil && m.view == viewAnime {
		for i, ep := range m.anime.Episodes {
			n := strconv.Itoa(ep.Number)
			if n == query {
				out = slices.Insert(out, 0, i)
			} else if strings.HasPrefix(n, query) {
				out = append(out, i)
			}
		}
		return out
	}
	for _, match := range fuzzy.Find(query, targets) {
		out = append(out, match.Index)
	}
	return out
}

// moveWithin moves cursor by delta through the visible items.
func moveWithin(visible []int, cursor, delta int) int {
	if len(visible) == 0 {
		return cursor
	}
	pos := max(0, slices.Index(visible, cursor))
	return visible[min(max(0, pos+delta), len(visible)-1)]
}

func (m *Model) startFilter() tea.Cmd {
	m.filtering = true
	m.filter.SetValue("")
	return m.filter.Focus()
}

func (m *Model) stopFilter() {
	m.filtering = false
	m.filter.SetValue("")
	m.filter.Blur()
}

// updateFilter handles keys while filtering. open is true when the selected
// item should be opened by the screen's usual Enter handling.
func (m *Model) updateFilter(key tea.KeyMsg, cursor *int) (cmd tea.Cmd, open bool) {
	visible := m.visible()
	switch key.String() {
	case "esc":
		m.stopFilter()
	case "up":
		*cursor = moveWithin(visible, *cursor, -1)
	case "down":
		*cursor = moveWithin(visible, *cursor, 1)
	case "pgup":
		*cursor = moveWithin(visible, *cursor, -m.listRows())
	case "pgdown":
		*cursor = moveWithin(visible, *cursor, m.listRows())
	case "enter":
		if len(visible) == 0 {
			return nil, false
		}
		m.stopFilter()
		return nil, true
	default:
		before := m.filter.Value()
		m.filter, cmd = m.filter.Update(key)
		if m.filter.Value() != before {
			if v := m.visible(); len(v) > 0 {
				*cursor = v[0]
			}
		}
	}
	return cmd, false
}
