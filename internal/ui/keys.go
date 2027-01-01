package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateSearch(key tea.KeyMsg, keyStr string) (tea.Model, tea.Cmd) {
	if m.showResume {
		return m.updateResume(key, keyStr)
	}
	if m.showHistory {
		return m.updateHistory(key, keyStr)
	}
	switch keyStr {
	case "tab":
		m.showHistory = true
		m.search.Blur()
		m.errMsg = ""
		m.status = ""
		return m, loadHistoryCmd(m.cfg.Store)
	case "up", "down", "pgup", "pgdown":
		navigate(&m.results, key)
		return m, m.wantMore()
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
		item := m.searchResults[m.results.Index()]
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
	if m.filtering() {
		cmd, open := updateFilter(&m.recent, key)
		if !open {
			return m, cmd
		}
		keyStr = "enter"
	}
	switch keyStr {
	case "/":
		var cmd tea.Cmd
		m.recent, cmd = m.recent.Update(key)
		return m, cmd
	case "tab":
		return m, m.showTab(len(m.resume) > 0, false)
	case "esc", "shift+tab":
		return m, m.showTab(false, false)
	case "up", "k", "down", "j", "left", "right", "pgup", "pgdown", "home", "end":
		navigate(&m.recent, key)
		return m, nil
	case "enter":
		if len(m.history) == 0 {
			return m, nil
		}
		entry := m.history[m.recent.Index()]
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
	if m.filtering() {
		cmd, open := updateFilter(&m.episodes, key)
		if !open {
			return m, cmd
		}
		keyStr = "enter"
	}
	switch keyStr {
	case "/":
		var cmd tea.Cmd
		m.episodes, cmd = m.episodes.Update(key)
		return m, cmd
	case "esc":
		m.view = viewSearch
		m.errMsg = ""
		m.status = ""
		return m, nil
	case "up", "k", "down", "j", "left", "right", "pgup", "pgdown", "home", "end":
		navigate(&m.episodes, key)
		return m, nil
	case "q":
		return m, tea.Quit
	case "enter":
		index := m.episodes.Index()
		if m.anime == nil || index < 0 || index >= len(m.anime.Episodes) {
			return m, nil
		}
		ep := m.anime.Episodes[index]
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
		return m, nil
	case "u":
		if !m.together {
			return m, nil
		}
		m.nameInput.SetValue(m.cfg.SyncplayName)
		m.nameInput.CursorEnd()
		m.nameInput.Focus()
		m.editingName = true
		return m, textinput.Blink
	case "r":
		if !m.together {
			return m, nil
		}
		m.roomInput.SetValue(m.room)
		m.roomInput.Focus()
		m.editingRoom = true
		return m, textinput.Blink
	case "enter":
		srv, ok := m.selectedServer()
		if !ok {
			return m, nil
		}
		m.resetFallback()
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
