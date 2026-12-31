package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"aniyoru/internal/store"
)

// View renders the TUI.
func (m *Model) View() string {
	if m.loading {
		main, side := m.panes()
		content := "\n  " + m.spinner.View() + normalStyle.Render(m.loadingText)
		return strings.Join([]string{
			m.headerLine("loading"), "", "",
			panel(content, main+side, m.panelRows()),
			m.statusLines(),
			m.footer([][2]string{{"ctrl+c", "quit"}}),
		}, "\n")
	}
	switch m.view {
	case viewAnime:
		return m.viewAnime()
	case viewServers:
		return m.viewServers()
	default:
		if m.showHistory {
			return m.viewHistory()
		}
		return m.viewSearch()
	}
}

func tabs(history bool) string {
	on, off := selectedStyle, dimStyle
	if history {
		return off.Render(" Search ") + " " + on.Render(" History ")
	}
	return on.Render(" Search ") + " " + off.Render(" History ")
}

// wrap folds text to width, for the details pane.
func wrap(s string, width int) string {
	return lipgloss.NewStyle().Width(width).Render(s)
}

func watched(e store.Entry) bool {
	return e.Duration > 0 && e.Position >= e.Duration-15
}

func progressText(e store.Entry) string {
	if watched(e) {
		return "✓ watched"
	}
	out := "▶ " + formatTime(e.Position)
	if e.Duration > 0 {
		out += " / " + formatTime(e.Duration)
	}
	return out
}

func progressBar(e store.Entry, width int) string {
	if e.Duration <= 0 {
		return dimStyle.Render(progressText(e))
	}
	w := max(8, min(30, width))
	done := min(w, max(0, int(e.Position/e.Duration*float64(w))))
	if watched(e) {
		done = w
	}
	return keyStyle.Render(strings.Repeat("━", done)) + dimStyle.Render(strings.Repeat("─", w-done)) +
		"\n" + dimStyle.Render(progressText(e))
}

func (m *Model) viewSearch() string {
	rows := make([]listItem, 0, len(m.searchResults))
	visible := make([]int, 0, len(m.searchResults))
	for i, a := range m.searchResults {
		title := a.Title
		if title == "" {
			title = a.Slug
		}
		meta := ""
		if a.Rating != "" {
			meta = "★ " + a.Rating
		}
		rows = append(rows, listItem{Label: title, Meta: meta})
		visible = append(visible, i)
	}
	title := "All anime"
	if m.lastQuery != "" {
		title = fmt.Sprintf("Results for “%s”", truncatePlain(m.lastQuery, 30))
	}
	empty := "No results. Try another title, or press esc to browse all."
	if m.searching {
		empty = "Searching..."
	}
	list := m.section(title, empty, rows, visible, m.searchCursor, m.listRows())

	details := func(width int) string {
		if m.searchCursor < 0 || m.searchCursor >= len(m.searchResults) {
			return dimStyle.Render("Nothing selected")
		}
		a := m.searchResults[m.searchCursor]
		out := titleStyle.Render(wrap(a.Title, width)) + "\n\n"
		if a.Rating != "" {
			out += normalStyle.Render("★ "+a.Rating) + "\n"
		}
		counts := []string{}
		if a.SubCount != "" {
			counts = append(counts, a.SubCount+" sub")
		}
		if a.DubCount != "" {
			counts = append(counts, a.DubCount+" dub")
		}
		out += normalStyle.Render(strings.Join(counts, "  ·  ")) + "\n"
		for _, e := range m.history { // newest first
			if e.Slug == a.Slug {
				out += "\n" + sectionStyle.Render("Last watched") + "\n" +
					normalStyle.Render("Episode "+strconv.Itoa(e.Episode)) + "\n" + progressBar(e, width)
				break
			}
		}
		return out
	}

	return m.frame([]string{"browse"}, tabs(false)+"   "+m.search.View(), m.body(list, details), [][2]string{
		{"enter", "open"}, {"↑/↓", "select"}, {"tab", "history"}, {"esc", "clear"}, {"ctrl+c", "quit"},
	})
}

// listKeys is the footer for a filterable list.
func (m *Model) listKeys(rest ...[2]string) [][2]string {
	if m.filtering {
		return [][2]string{{"enter", "open"}, {"↑/↓", "move"}, {"esc", "clear filter"}}
	}
	return append([][2]string{{"enter", "open"}, {"↑/↓", "move"}, {"/", "filter"}}, rest...)
}

func (m *Model) viewHistory() string {
	rows := make([]listItem, 0, len(m.history))
	for _, e := range m.history {
		rows = append(rows, listItem{Label: fmt.Sprintf("%s  ·  EP %d", e.AnimeTitle, e.Episode), Meta: progressText(e)})
	}
	empty := "No history yet. Watch something first."
	if m.filtering {
		empty = "Nothing matches."
	}
	list := m.section("Recently watched", empty, rows, m.visible(), m.historyCursor, m.listRows())

	details := func(width int) string {
		if m.historyCursor < 0 || m.historyCursor >= len(m.history) {
			return dimStyle.Render("Nothing selected")
		}
		e := m.history[m.historyCursor]
		out := titleStyle.Render(wrap(e.AnimeTitle, width)) + "\n\n" +
			sectionStyle.Render("Episode "+strconv.Itoa(e.Episode)) + "\n"
		if e.EpisodeTitle != "" {
			out += normalStyle.Render(wrap(e.EpisodeTitle, width)) + "\n"
		}
		return out + "\n" + progressBar(e, width) + "\n\n" +
			dimStyle.Render(strings.Trim(e.Lang+" / "+e.Server, " /"))
	}

	sub := tabs(true)
	if m.filtering {
		sub += "   " + m.filter.View()
	}
	return m.frame([]string{"history"}, sub, m.body(list, details),
		m.listKeys([2]string{"tab", "search"}, [2]string{"r", "reload"}, [2]string{"q", "quit"}))
}

func (m *Model) viewAnime() string {
	if m.anime == nil {
		return m.headerLine("anime") + "\n\n" + dimStyle.Render("  No anime loaded.")
	}
	progress := make(map[int]store.Entry)
	for _, e := range m.history {
		if e.Slug == m.anime.Slug {
			progress[e.Episode] = e
		}
	}
	rows := make([]listItem, 0, len(m.anime.Episodes))
	for _, ep := range m.anime.Episodes {
		label := fmt.Sprintf("EP %02d", ep.Number)
		if ep.Title != "" {
			label += "  " + ep.Title
		}
		meta := ""
		if e, ok := progress[ep.Number]; ok && e.Position > 5 {
			meta = progressText(e)
		}
		rows = append(rows, listItem{Label: label, Meta: meta})
	}
	empty := "No episodes found."
	if m.filtering {
		empty = "Nothing matches."
	}
	list := m.section("Episodes", empty, rows, m.visible(), m.epCursor, m.listRows())

	details := func(width int) string {
		out := titleStyle.Render(wrap(m.anime.Title, width)) + "\n" +
			dimStyle.Render(episodeCountLabel(len(m.anime.Episodes))) + "\n\n"
		if m.epCursor < 0 || m.epCursor >= len(m.anime.Episodes) {
			return out
		}
		ep := m.anime.Episodes[m.epCursor]
		out += sectionStyle.Render("Episode "+strconv.Itoa(ep.Number)) + "\n"
		if ep.Title != "" {
			out += normalStyle.Render(wrap(ep.Title, width)) + "\n"
		}
		langs := []string{}
		if ep.HasSub {
			langs = append(langs, "sub")
		}
		if ep.HasDub {
			langs = append(langs, "dub")
		}
		out += dimStyle.Render(strings.Join(langs, " / ")) + "\n"
		if e, ok := progress[ep.Number]; ok && e.Position > 5 {
			out += "\n" + progressBar(e, width)
		}
		return out
	}

	sub := dimStyle.Render(truncatePlain(m.anime.Title, max(10, m.widthOrDefault()-50)))
	if m.filtering {
		sub = m.filter.View()
	}
	return m.frame([]string{"browse", truncatePlain(m.anime.Title, 50)}, sub, m.body(list, details),
		m.listKeys([2]string{"esc", "back"}, [2]string{"q", "quit"}))
}

func serverMeta(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "vidstream"):
		return "skips intro/outro"
	case strings.Contains(lower, "hoshi"):
		return "skips on some"
	case strings.Contains(lower, "hd"):
		return "no skipping"
	default:
		return ""
	}
}

func toggle(key, label string, on bool) string {
	state := dimStyle.Render("○ off")
	if on {
		state = okStyle.Render("● on")
	}
	return keyStyle.Render(key) + "  " + normalStyle.Render(fmt.Sprintf("%-15s", label)) + state
}

func (m *Model) options(width int) string {
	out := sectionStyle.Render("Options") + "\n" +
		toggle("a", "Auto-skip", m.autoSkip) + "\n" +
		toggle("n", "Auto-next", m.autoNext) + "\n" +
		toggle("t", "Watch together", m.together)
	if !m.together {
		return out
	}
	room := titleStyle.Render(truncatePlain(m.room, max(8, width-6)))
	if m.editingRoom {
		room = m.roomInput.View()
	}
	host := m.cfg.SyncplayHost
	if m.cfg.SyncplayPort != "" && !strings.Contains(host, ":") {
		host += ":" + m.cfg.SyncplayPort
	}
	return out + "\n\n" + keyStyle.Render("r") + "  " + normalStyle.Render("Room") + "\n" + room + "\n" +
		dimStyle.Render(wrap(fmt.Sprintf("%s as %s. Use the same room as your friend.", host, m.cfg.SyncplayName), width))
}

func (m *Model) viewServers() string {
	animeTitle := ""
	if m.anime != nil {
		animeTitle = m.anime.Title
	}

	langs := make([]string, 0, 2)
	for _, l := range []struct{ id, label string }{{"sub", " Sub "}, {"dub", " Dub "}} {
		switch {
		case m.lang == l.id:
			langs = append(langs, selectedStyle.Render(l.label))
		case m.groups.Has(l.id):
			langs = append(langs, normalStyle.Render(l.label))
		default:
			langs = append(langs, dimStyle.Strikethrough(true).Render(l.label))
		}
	}

	servers := m.currentServers()
	rows := make([]listItem, 0, len(servers))
	visible := make([]int, 0, len(servers))
	for i, s := range servers {
		rows = append(rows, listItem{Label: s.Name, Meta: serverMeta(s.Name)})
		visible = append(visible, i)
	}
	maxRows := max(3, min(len(rows), 8))
	list := m.section("Servers", "No servers for this language.", rows, visible, m.serverCursor, maxRows)
	main, side := m.panes()
	if side == 0 { // no details pane: options go under the servers
		list += "\n\n" + m.options(textWidth(main))
	}

	epTitle := fmt.Sprintf("Episode %d", m.episode.Number)
	if m.episode.Title != "" {
		epTitle += ": " + m.episode.Title
	}
	sub := strings.Join(langs, " ") + dimStyle.Render("  l switch") + "   " +
		normalStyle.Render(truncatePlain(epTitle, max(10, m.widthOrDefault()-32)))

	keys := [][2]string{{"enter", "play"}, {"↑/↓", "server"}, {"a/n/t", "options"}, {"esc", "back"}, {"q", "quit"}}
	if m.editingRoom {
		keys = [][2]string{{"enter", "save room"}, {"esc", "cancel"}}
	}
	return m.frame([]string{"browse", truncatePlain(animeTitle, 30), fmt.Sprintf("episode %d", m.episode.Number)},
		sub, m.body(list, m.options), keys)
}
