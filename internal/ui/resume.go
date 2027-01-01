package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/store"
)

// resumeItem is where to pick up one series.
type resumeItem struct {
	entry   store.Entry // the series' most recently watched episode
	episode int         // the episode to open
}

// resumeItems keeps the newest entry of each series. A finished episode points
// to the one after it. history is newest first.
func resumeItems(history []store.Entry) []resumeItem {
	seen := map[string]bool{}
	var out []resumeItem
	for _, e := range history {
		if seen[e.Slug] {
			continue
		}
		seen[e.Slug] = true
		item := resumeItem{entry: e, episode: e.Episode}
		// Skipping the outro can end an episode a little early.
		if e.Duration > 0 && e.Position >= e.Duration*0.9 {
			item.episode++
		}
		out = append(out, item)
	}
	return out
}

func (r resumeItem) finished() bool { return r.episode != r.entry.Episode }

func (r resumeItem) meta() string {
	if r.finished() {
		return fmt.Sprintf("EP %d next", r.episode)
	}
	if r.entry.Position > 5 {
		return fmt.Sprintf("EP %d  ▶ %s", r.episode, formatTime(r.entry.Position))
	}
	return fmt.Sprintf("EP %d", r.episode)
}

func (m *Model) setResume() tea.Cmd {
	m.resume = resumeItems(m.history)
	rows := make([]list.Item, 0, len(m.resume))
	for _, r := range m.resume {
		rows = append(rows, row{label: r.entry.AnimeTitle, meta: r.meta()})
	}
	return setRows(&m.resumeList, rows)
}

func (m *Model) showTab(resume, history bool) tea.Cmd {
	m.showResume, m.showHistory = resume, history
	m.errMsg, m.status = "", ""
	if resume || history {
		m.search.Blur()
		return loadHistoryCmd(m.cfg.Store)
	}
	return m.search.Focus()
}

// updateResume handles keys on the Continue tab. Typing goes straight to search.
func (m *Model) updateResume(key tea.KeyMsg, keyStr string) (tea.Model, tea.Cmd) {
	if key.Type == tea.KeyRunes {
		focus := m.showTab(false, false)
		model, cmd := m.updateSearch(key, keyStr)
		return model, tea.Batch(focus, cmd)
	}
	switch keyStr {
	case "tab", "esc":
		return m, m.showTab(false, false)
	case "shift+tab":
		return m, m.showTab(false, true)
	case "up", "down", "left", "right", "pgup", "pgdown", "home", "end":
		navigate(&m.resumeList, key)
	case "enter":
		i := m.resumeList.Index()
		if i < 0 || i >= len(m.resume) {
			return m, nil
		}
		r := m.resume[i]
		m.continuing = true
		m.prefEpisode, m.prefLang, m.prefServer = r.episode, r.entry.Lang, r.entry.Server
		m.loading = true
		m.loadingText = "Loading " + r.entry.AnimeTitle + "..."
		m.errMsg = ""
		return m, loadAnimeCmd(m.cfg.Client, r.entry.Slug)
	}
	return m, nil
}

// continueEpisode goes on from the loaded series to the wanted episode's servers.
func (m *Model) continueEpisode() tea.Cmd {
	i := m.episodeIndex(m.prefEpisode)
	if i < 0 {
		m.episodes.Select(max(0, len(m.anime.Episodes)-1))
		m.status = fmt.Sprintf("You're up to date: there is no episode %d yet", m.prefEpisode)
		return nil
	}
	m.loading = true
	m.loadingText = fmt.Sprintf("Loading servers for episode %d...", m.prefEpisode)
	return loadServersCmd(m.cfg.Client, m.anime.Slug, m.anime.Episodes[i])
}

func (m *Model) viewResume() string {
	body := section("Continue watching", "Nothing to continue yet.", m.resumeList)
	details := func(width int) string {
		i := m.resumeList.Index()
		if i < 0 || i >= len(m.resume) {
			return dimStyle.Render("Nothing selected")
		}
		r := m.resume[i]
		out := titleStyle.Render(wrap(r.entry.AnimeTitle, width)) + "\n\n" +
			sectionStyle.Render("Episode "+strconv.Itoa(r.episode)) + "\n"
		if r.finished() {
			out += dimStyle.Render(fmt.Sprintf("Episode %d watched", r.entry.Episode)) + "\n"
		} else {
			if title := episodeTitle(r.entry.EpisodeTitle, r.episode); title != "" {
				out += normalStyle.Render(wrap(title, width)) + "\n"
			}
			if r.entry.Position > 5 {
				out += "\n" + progressBar(r.entry, width) + "\n"
			}
			out += "\n" + dimStyle.Render(strings.Trim(r.entry.Lang+" / "+r.entry.Server, " /"))
		}
		_, rows := m.posterSize()
		return m.withSynopsis(strings.Repeat("\n", rows)+out, "About the series", m.synopses[r.entry.Slug], width)
	}
	return m.frame([]string{"continue"}, m.tabs(), m.body(body, details), [][2]string{
		{"enter", "resume"}, {"↑/↓", "move"}, {"type", "search"}, {"tab", "next tab"}, {"ctrl+c", "quit"},
	})
}
