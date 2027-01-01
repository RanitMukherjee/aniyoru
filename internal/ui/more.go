package ui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/reanime"
)

// loadAhead is how close to the end of the results the selection gets before
// the next page is fetched.
const loadAhead = 5

type moreMsg struct {
	keyword string
	page    int
	items   []reanime.Anime
	more    bool
	err     error
}

// wantMore fetches the next page of results when the selection nears the end.
// Pages are only fetched on demand: browsing everything has a great many.
func (m *Model) wantMore() tea.Cmd {
	if m.nextPage == 0 || m.loadingMore || m.results.Index() < len(m.searchResults)-loadAhead {
		return nil
	}
	m.loadingMore = true
	client, keyword, page := m.cfg.Client, m.lastQuery, m.nextPage
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		items, more, err := client.Search(ctx, keyword, page)
		return moreMsg{keyword: keyword, page: page, items: items, more: more, err: err}
	}
}

// addResults appends a further page, keeping the selection where it is.
func (m *Model) addResults(msg moreMsg) {
	if msg.keyword != m.lastQuery || msg.page != m.nextPage {
		return // an answer for an earlier search
	}
	m.loadingMore = false
	if msg.err != nil {
		m.errMsg = "Could not load more results: " + msg.err.Error()
		return
	}
	seen := map[string]bool{}
	for _, a := range m.searchResults {
		seen[a.Slug] = true
	}
	for _, a := range msg.items {
		if !seen[a.Slug] {
			m.searchResults = append(m.searchResults, a)
			m.images[a.Slug] = a.Image
		}
	}
	m.nextPage = 0
	if msg.more {
		m.nextPage = msg.page + 1
	}
	index := m.results.Index()
	m.setResults()
	m.results.Select(index)
}
