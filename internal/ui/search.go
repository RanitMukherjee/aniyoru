package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// searchDelay is how long typing must pause before a live search is sent.
const searchDelay = 350 * time.Millisecond

type searchTickMsg struct{ seq int }

// scheduleSearch restarts the pause timer; earlier timers become stale.
func (m *Model) scheduleSearch() tea.Cmd {
	m.searchSeq++
	seq := m.searchSeq
	return tea.Tick(searchDelay, func(time.Time) tea.Msg { return searchTickMsg{seq: seq} })
}

func (m *Model) liveSearch(msg searchTickMsg) tea.Cmd {
	if msg.seq != m.searchSeq {
		return nil
	}
	query := strings.TrimSpace(m.search.Value())
	// A single letter is too broad to be worth a request; Enter still sends it.
	if query == m.lastQuery || len([]rune(query)) == 1 {
		m.searching = false
		return nil
	}
	m.searching = true
	m.errMsg = ""
	return loadBrowseCmd(m.cfg.Client, query)
}
