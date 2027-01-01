package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/lipgloss"

	"aniyoru/internal/store"
)

// View renders the TUI.
func (m *Model) View() string {
	return m.withPoster(m.screen())
}

func (m *Model) screen() string {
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
		if m.showResume {
			return m.viewResume()
		}
		if m.showHistory {
			return m.viewHistory()
		}
		return m.viewSearch()
	}
}

func (m *Model) tabs() string {
	tab := func(label string, on bool) string {
		if on {
			return selectedStyle.Render(" " + label + " ")
		}
		return dimStyle.Render(" " + label + " ")
	}
	out := tab("Search", !m.showHistory && !m.showResume) + " " + tab("History", m.showHistory)
	if len(m.resume) > 0 {
		out = tab("Continue", m.showResume) + " " + out
	}
	return out
}

// wrap folds text to width, for the details pane.
func wrap(s string, width int) string {
	return lipgloss.NewStyle().Width(width).Render(s)
}

// episodeTitle is empty when the site's title only repeats the number.
func episodeTitle(title string, number int) string {
	if strings.EqualFold(strings.TrimSpace(title), "Episode "+strconv.Itoa(number)) {
		return ""
	}
	return title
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

// progress maps episode number to watch history for the open anime.
func (m *Model) progress() map[int]store.Entry {
	out := make(map[int]store.Entry)
	if m.anime == nil {
		return out
	}
	for _, e := range m.history {
		if e.Slug == m.anime.Slug {
			out[e.Episode] = e
		}
	}
	return out
}

func progressBar(e store.Entry, width int) string {
	if e.Duration <= 0 {
		return dimStyle.Render(progressText(e))
	}
	bar := progress.New(progress.WithSolidFill("213"), progress.WithoutPercentage())
	bar.Width = max(8, min(30, width))
	bar.Full, bar.Empty, bar.EmptyColor = '━', '─', "240"
	done := min(1, max(0, e.Position/e.Duration))
	if watched(e) {
		done = 1
	}
	return bar.ViewAs(done) + "\n" + dimStyle.Render(progressText(e))
}

func (m *Model) viewSearch() string {
	title := "All anime"
	if m.lastQuery != "" {
		title = fmt.Sprintf("Results for “%s”", truncatePlain(m.lastQuery, 30))
	}
	empty := "No results. Try another title, or press esc to browse all."
	if m.searching {
		empty = "Searching..."
	}
	if m.nextPage > 0 {
		title += " (scroll for more)"
	}
	body := section(title, empty, m.results)

	details := func(width int) string {
		if i := m.results.Index(); i < 0 || i >= len(m.searchResults) {
			return dimStyle.Render("Nothing selected")
		}
		a := m.searchResults[m.results.Index()]
		out := titleStyle.Render(wrap(a.Title, width)) + "\n\n"
		if a.Rating != "" {
			out += ratingStyle.Render("★ "+a.Rating) + "\n"
		}
		counts := []string{}
		if a.SubCount != "" {
			counts = append(counts, sectionStyle.Render(a.SubCount+" sub"))
		}
		if a.DubCount != "" {
			counts = append(counts, okStyle.Bold(true).Render(a.DubCount+" dub"))
		}
		out += strings.Join(counts, dimStyle.Render("  ·  ")) + "\n"
		for _, e := range m.history { // newest first
			if e.Slug == a.Slug {
				out += "\n" + sectionStyle.Render("Last watched") + "\n" +
					normalStyle.Render("Episode "+strconv.Itoa(e.Episode)) + "\n" + progressBar(e, width)
				break
			}
		}
		_, rows := m.posterSize()
		return m.withSynopsis(strings.Repeat("\n", rows)+out, "", m.synopses[a.Slug], width)
	}

	return m.frame([]string{"browse"}, m.tabs()+"   "+m.search.View(), m.body(body, details), [][2]string{
		{"enter", "open"}, {"↑/↓", "select"}, {"tab", "history"}, {"esc", "clear"}, {"ctrl+c", "quit"},
	})
}

// listKeys is the footer for a filterable list.
func (m *Model) listKeys(rest ...[2]string) [][2]string {
	if m.filtering() {
		return [][2]string{{"enter", "open"}, {"↑/↓", "move"}, {"esc", "clear filter"}}
	}
	return append([][2]string{{"enter", "open"}, {"↑/↓", "move"}, {"←/→", "page"}, {"/", "filter"}}, rest...)
}

func (m *Model) viewHistory() string {
	empty := "No history yet. Watch something first."
	if m.filtering() {
		empty = "Nothing matches."
	}
	body := section("Recently watched", empty, m.recent)

	details := func(width int) string {
		index := m.recent.GlobalIndex()
		if len(m.recent.VisibleItems()) == 0 || index >= len(m.history) {
			return dimStyle.Render("Nothing selected")
		}
		e := m.history[index]
		out := titleStyle.Render(wrap(e.AnimeTitle, width)) + "\n\n" +
			sectionStyle.Render("Episode "+strconv.Itoa(e.Episode)) + "\n"
		if title := episodeTitle(e.EpisodeTitle, e.Episode); title != "" {
			out += normalStyle.Render(wrap(title, width)) + "\n"
		}
		return out + "\n" + progressBar(e, width) + "\n\n" +
			dimStyle.Render(strings.Trim(e.Lang+" / "+e.Server, " /"))
	}

	sub := m.tabs()
	if m.filtering() {
		sub += "   " + m.recent.FilterInput.View()
	}
	return m.frame([]string{"history"}, sub, m.body(body, details),
		m.listKeys([2]string{"tab", "search"}, [2]string{"r", "reload"}, [2]string{"q", "quit"}))
}

func (m *Model) viewAnime() string {
	if m.anime == nil {
		return m.headerLine("anime") + "\n\n" + dimStyle.Render("  No anime loaded.")
	}
	progress := m.progress()
	empty := "No episodes found."
	if m.filtering() {
		empty = "Nothing matches."
	}
	body := section("Episodes", empty, m.episodes)

	details := func(width int) string {
		out := titleStyle.Render(wrap(m.anime.Title, width)) + "\n" +
			dimStyle.Render(episodeCountLabel(len(m.anime.Episodes))) + "\n\n"
		index := m.episodes.GlobalIndex()
		if len(m.episodes.VisibleItems()) == 0 || index >= len(m.anime.Episodes) {
			return out
		}
		ep := m.anime.Episodes[index]
		out += sectionStyle.Render("Episode "+strconv.Itoa(ep.Number)) + "\n"
		if title := episodeTitle(ep.Title, ep.Number); title != "" {
			out += normalStyle.Render(wrap(title, width)) + "\n"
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
		// The site has one description per series, none per episode.
		return m.withSynopsis(out, "About the series", m.anime.Synopsis, width)
	}

	sub := dimStyle.Render(truncatePlain(m.anime.Title, max(10, m.widthOrDefault()-50)))
	if m.filtering() {
		sub = m.episodes.FilterInput.View()
	}
	return m.frame([]string{"browse", truncatePlain(m.anime.Title, 50)}, sub, m.body(body, details),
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
	name := titleStyle.Render(truncatePlain(m.cfg.SyncplayName, max(8, width-6)))
	if m.editingName {
		name = m.nameInput.View()
	}
	host := m.cfg.SyncplayHost
	if m.cfg.SyncplayPort != "" && !strings.Contains(host, ":") {
		host += ":" + m.cfg.SyncplayPort
	}
	return out + "\n\n" + keyStyle.Render("r") + "  " + normalStyle.Render("Room") + "\n" + room + "\n" +
		keyStyle.Render("u") + "  " + normalStyle.Render("Your name") + "\n" + name + "\n" +
		dimStyle.Render(wrap(fmt.Sprintf("Send your friend the room, or press r to enter theirs. Server: %s", host), width))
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

	rows := []list.Item{}
	for _, srv := range m.currentServers() {
		rows = append(rows, row{label: srv.Name, meta: serverMeta(srv.Name)})
	}
	mainW, _ := m.panes()
	servers := newList(false)
	servers.SetSize(textWidth(mainW), max(3, min(len(rows), 8)))
	setRows(&servers, rows)
	servers.Select(m.serverCursor)
	left := section("Servers", "No servers for this language.", servers)
	main, side := m.panes()
	if side == 0 { // no details pane: options go under the servers
		left += "\n\n" + m.options(textWidth(main))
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
	if m.editingName {
		keys = [][2]string{{"enter", "save name"}, {"esc", "cancel"}}
	}
	return m.frame([]string{"browse", truncatePlain(animeTitle, 30), fmt.Sprintf("episode %d", m.episode.Number)},
		sub, m.body(left, m.options), keys)
}
