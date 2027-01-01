package ui

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

// mpvCannotPlay is mpv's exit status when a file could not be played.
const mpvCannotPlay = 2

func unplayable(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == mpvCannotPlay
}

// resetFallback forgets which servers failed, before a new attempt.
func (m *Model) resetFallback() {
	m.tried, m.firstFailed, m.fallbackNote = map[string]bool{}, "", ""
}

// tryNextServer marks the selected server as failed and starts the next untried
// one in the same language, preferred servers first. It reports false when
// there is none left.
func (m *Model) tryNextServer() (tea.Cmd, bool) {
	failed, ok := m.selectedServer()
	if !ok || m.anime == nil {
		return nil, false
	}
	m.tried[failed.ID] = true
	untried := slices.Clone(m.currentServers())
	index := -1
	for len(untried) > 0 {
		i := preferredServerIndex(untried)
		if !m.tried[untried[i].ID] {
			index = findServerIndex(m.currentServers(), untried[i].Name)
			break
		}
		untried = slices.Delete(untried, i, i+1)
	}
	if index < 0 {
		return nil, false
	}
	// The cursor moves without changing the remembered server.
	m.serverCursor = index
	srv := m.currentServers()[index]
	if m.firstFailed == "" {
		m.firstFailed = failed.Name
	}
	m.fallbackNote = fmt.Sprintf("%s failed, so %s was used", m.firstFailed, srv.Name)
	m.resolving, m.loading = true, true
	m.loadingText = fmt.Sprintf("%s failed, trying %s...", failed.Name, srv.Name)
	m.errMsg, m.status = "", ""
	return resolveCmd(m.cfg, m.anime.Slug, m.anime.Title, m.episode, m.lang, srv.ID, srv.Name, m.autoSkip, m.together, m.room), true
}

// noteFallback adds to the status that another server stood in.
func (m *Model) noteFallback() {
	if m.fallbackNote != "" && m.status != "" {
		m.status += " · " + m.fallbackNote
	}
}
