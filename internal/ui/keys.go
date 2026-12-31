package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateSearch(key tea.KeyMsg, keyStr string) (tea.Model, tea.Cmd) {
	if m.showHistory {
		return m.updateHistory(key, keyStr)
	}
	switch keyStr {
	case "tab":
		m.showHistory = true
		m.search.Blur()
		m.errMsg = ""
		m.status = ""
		if m.historyCursor >= len(m.history) {
			m.historyCursor = max(0, len(m.history)-1)
		}
		return m, loadHistoryCmd(m.cfg.Store)
	case "up":
		if m.searchCursor > 0 {
			m.searchCursor--
		}
		return m, nil
	case "down":
		if m.searchCursor < len(m.searchResults)-1 {
			m.searchCursor++
		}
		return m, nil
	case "enter":
		query := strings.TrimSpace(m.search.Value())
		if query != m.lastQuery {
			if m.searching {
				return m, nil
			}
			m.searchSeq++
			m.searching = true
			m.errMsg = ""
			m.status = ""
			return m, loadBrowseCmd(m.cfg.Client, query)
		}
		if len(m.searchResults) == 0 {
			return m, nil
		}
		item := m.searchResults[m.searchCursor]
		m.prefEpisode = 0
		m.prefLang = ""
		m.prefServer = ""
		m.loading = true
		m.loadingText = "Loading " + item.Title + "..."
		m.errMsg = ""
		return m, loadAnimeCmd(m.cfg.Client, item.Slug)
	case "ctrl+r":
		m.errMsg = ""
		m.searching = true
		return m, loadBrowseCmd(m.cfg.Client, strings.TrimSpace(m.search.Value()))
	case "esc":
		m.errMsg = ""
		m.status = ""
		if strings.TrimSpace(m.search.Value()) != "" {
			m.search.SetValue("")
			m.searchSeq++
			m.searching = true
			return m, loadBrowseCmd(m.cfg.Client, "")
		}
		return m, nil
	}
	// Every other key, including j/k/r/q, is text while the search field is
	// focused. Vim navigation and single-letter shortcuts only apply in the
	// history list and the other views.
	before := strings.TrimSpace(m.search.Value())
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(key)
	if strings.TrimSpace(m.search.Value()) != before {
		return m, tea.Batch(cmd, m.scheduleSearch())
	}
	return m, cmd
}

// updateHistory handles keys while the History tab is active. The search
// field is blurred here, so j/k/r/q can safely act as shortcuts.
func (m *Model) updateHistory(key tea.KeyMsg, keyStr string) (tea.Model, tea.Cmd) {
	page := max(1, m.listRows()-1)
	if m.filtering {
		cmd, open := m.updateFilter(key, &m.historyCursor)
		if !open {
			return m, cmd
		}
		keyStr = "enter"
	}
	switch keyStr {
	case "/":
		return m, m.startFilter()
	case "tab", "esc", "left", "shift+tab":
		m.showHistory = false
		m.errMsg = ""
		m.status = ""
		return m, m.search.Focus()
	case "up", "k":
		if m.historyCursor > 0 {
			m.historyCursor--
		}
		return m, nil
	case "down", "j":
		if m.historyCursor < len(m.history)-1 {
			m.historyCursor++
		}
		return m, nil
	case "pgup":
		m.historyCursor = max(0, m.historyCursor-page)
		return m, nil
	case "pgdown":
		m.historyCursor = min(max(0, len(m.history)-1), m.historyCursor+page)
		return m, nil
	case "home":
		m.historyCursor = 0
		return m, nil
	case "end":
		m.historyCursor = max(0, len(m.history)-1)
		return m, nil
	case "enter":
		if len(m.history) == 0 {
			return m, nil
		}
		entry := m.history[m.historyCursor]
		m.prefEpisode = entry.Episode
		m.prefLang = entry.Lang
		m.prefServer = entry.Server
		m.loading = true
		m.loadingText = "Loading " + entry.AnimeTitle + "..."
		m.errMsg = ""
		return m, loadAnimeCmd(m.cfg.Client, entry.Slug)
	case "r":
		m.errMsg = ""
		return m, loadHistoryCmd(m.cfg.Store)
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) updateAnime(key tea.KeyMsg, keyStr string) (tea.Model, tea.Cmd) {
	if m.filtering {
		cmd, open := m.updateFilter(key, &m.epCursor)
		if !open {
			return m, cmd
		}
		keyStr = "enter"
	}
	switch keyStr {
	case "/":
		return m, m.startFilter()
	case "esc":
		m.view = viewSearch
		m.errMsg = ""
		m.status = ""
		return m, nil
	case "up", "k":
		if m.epCursor > 0 {
			m.epCursor--
		}
		return m, nil
	case "down", "j":
		if m.anime != nil && m.epCursor < len(m.anime.Episodes)-1 {
			m.epCursor++
		}
		return m, nil
	case "q":
		return m, tea.Quit
	case "enter":
		if m.anime == nil || m.epCursor < 0 || m.epCursor >= len(m.anime.Episodes) {
			return m, nil
		}
		ep := m.anime.Episodes[m.epCursor]
		if ep.Number != m.prefEpisode {
			m.prefLang = ""
			m.prefServer = ""
		}
		m.loading = true
		m.loadingText = fmt.Sprintf("Loading servers for episode %d...", ep.Number)
		m.errMsg = ""
		return m, loadServersCmd(m.cfg.Client, m.anime.Slug, ep)
	}
	return m, nil
}

func (m *Model) updateServers(key tea.KeyMsg, keyStr string) (tea.Model, tea.Cmd) {
	servers := m.currentServers()
	switch keyStr {
	case "esc":
		m.view = viewAnime
		m.errMsg = ""
		m.status = ""
		return m, nil
	case "q":
		return m, tea.Quit
	case "up", "k":
		if m.serverCursor > 0 {
			m.serverCursor--
			m.rememberServer()
		}
		return m, nil
	case "down", "j":
		if m.serverCursor < len(servers)-1 {
			m.serverCursor++
			m.rememberServer()
		}
		return m, nil
	case "l":
		other := "dub"
		if m.lang == "dub" {
			other = "sub"
		}
		if !m.groups.Has(other) {
			m.status = fmt.Sprintf("No %s servers for this episode", other)
			return m, nil
		}
		currentName := ""
		if srv, ok := m.selectedServer(); ok {
			currentName = srv.Name
		}
		m.lang = other
		newServers := m.currentServers()
		if idx := findServerIndex(newServers, currentName); idx >= 0 {
			m.serverCursor = idx
		} else {
			m.serverCursor = preferredServerIndex(newServers)
		}
		m.status = ""
		m.prefs.Lang = m.lang
		m.savePrefs()
		return m, nil
	case "a":
		m.autoSkip = !m.autoSkip
		m.prefs.AutoSkip = m.autoSkip
		m.savePrefs()
		return m, nil
	case "n":
		m.autoNext = !m.autoNext
		m.prefs.AutoNext = m.autoNext
		m.savePrefs()
		return m, nil
	case "t":
		m.together = !m.together
		m.prefs.Together = m.together
		m.savePrefs()
		if m.together && (!m.roomCustom || m.room == "") && m.anime != nil {
			m.room = defaultRoomName(m.anime.Slug, m.episode.Number)
		}
		return m, nil
	case "r":
		m.roomInput.SetValue(m.room)
		m.roomInput.Focus()
		m.editingRoom = true
		return m, textinput.Blink
	case "enter":
		srv, ok := m.selectedServer()
		if !ok {
			return m, nil
		}
		if m.together {
			if m.room == "" && m.anime != nil {
				m.room = defaultRoomName(m.anime.Slug, m.episode.Number)
			}
		}
		m.resolving = true
		m.errMsg = ""
		m.status = ""
		animeTitle := ""
		slug := ""
		if m.anime != nil {
			animeTitle = m.anime.Title
			slug = m.anime.Slug
		}
		return m, resolveCmd(m.cfg, slug, animeTitle, m.episode, m.lang, srv.ID, srv.Name, m.autoSkip, m.together, m.room)
	}
	return m, nil
}

func (m *Model) rememberServer() {
	if srv, ok := m.selectedServer(); ok {
		m.prefs.Server = srv.Name
		m.savePrefs()
	}
}

func (m *Model) savePrefs() {
	if m.cfg.SavePrefs == nil {
		return
	}
	if err := m.cfg.SavePrefs(m.prefs); err != nil {
		m.errMsg = "Could not save settings: " + err.Error()
	}
}
