package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"aniyoru/internal/store"
)

func (m *Model) widthOrDefault() int {
	if m.width > 20 {
		return m.width
	}
	return 100
}

func (m *Model) listRows() int {
	h := m.height
	if h <= 0 {
		h = 30
	}
	rows := h - 12
	if rows < 5 {
		rows = 5
	}
	return rows
}

func truncatePlain(s string, w int) string {
	if w <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w <= 1 {
		return string(r[:w])
	}
	return string(r[:w-1]) + "…"
}

func episodeCountLabel(n int) string {
	if n == 1 {
		return "1 episode"
	}
	return fmt.Sprintf("%d episodes", n)
}

func formatTime(sec float64) string {
	if sec <= 0 {
		return "0:00"
	}
	t := int(sec)
	h := t / 3600
	mm := (t % 3600) / 60
	ss := t % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, mm, ss)
	}
	return fmt.Sprintf("%d:%02d", mm, ss)
}

func windowStart(cursor, n, maxRows int) int {
	if maxRows < 1 {
		maxRows = 1
	}
	if n <= maxRows {
		return 0
	}
	start := cursor - maxRows/2
	if start < 0 {
		start = 0
	}
	if start+maxRows > n {
		start = n - maxRows
	}
	return start
}

type listItem struct {
	Label string
	Meta  string
}

func (m *Model) rowWidth() int {
	w := m.widthOrDefault() - 2
	if w < 24 {
		w = 24
	}
	return w
}

// renderList draws items as two-column rows. Label is left aligned, Meta is
// right aligned, and the selected row spans the full row width.
func (m *Model) renderList(items []listItem, cursor, maxRows int) string {
	if len(items) == 0 {
		return dimStyle.Render("   (nothing here)")
	}
	if maxRows < 1 {
		maxRows = 1
	}
	start := windowStart(cursor, len(items), maxRows)
	end := min(len(items), start+maxRows)
	rowW := m.rowWidth()
	var b strings.Builder
	for i := start; i < end; i++ {
		it := items[i]
		meta := it.Meta
		maxMeta := rowW - 3 - 14 - 2
		if maxMeta < 0 {
			maxMeta = 0
		}
		meta = truncatePlain(meta, maxMeta)
		metaW := lipgloss.Width(meta)
		labelW := rowW - 3
		if metaW > 0 {
			labelW = rowW - 3 - metaW - 2
			if labelW < 4 {
				labelW = 4
			}
		}
		label := truncatePlain(it.Label, labelW)
		gap := 0
		if metaW > 0 {
			gap = rowW - 3 - lipgloss.Width(label) - metaW
			if gap < 2 {
				gap = 2
			}
		}
		if i == cursor {
			text := " ▸ " + label
			if metaW > 0 {
				text += strings.Repeat(" ", gap) + meta
			}
			b.WriteString(selectedStyle.Width(rowW).Render(text))
		} else {
			b.WriteString("   " + normalStyle.Render(label))
			if metaW > 0 {
				b.WriteString(strings.Repeat(" ", gap) + dimStyle.Render(meta))
			}
		}
		if i < end-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// listHeading renders a section title plus list count and scroll position.
func (m *Model) listHeading(title string, cursor, total, maxRows int) string {
	line := "  " + sectionStyle.Render(title)
	if total <= 0 {
		return line
	}
	var details string
	if total > maxRows && maxRows > 0 {
		start := windowStart(cursor, total, maxRows)
		end := min(total, start+maxRows)
		details = fmt.Sprintf("showing %d–%d of %d", start+1, end, total)
		if start > 0 && end < total {
			details += fmt.Sprintf("  ·  ↑ %d above, ↓ %d below", start, total-end)
		} else if start > 0 {
			details += fmt.Sprintf("  ·  ↑ %d above", start)
		} else if end < total {
			details += fmt.Sprintf("  ·  ↓ %d below", total-end)
		}
	} else {
		details = fmt.Sprintf("%d total", total)
	}
	room := m.widthOrDefault() - 4 - lipgloss.Width(title) - 2
	if room < 6 {
		return line
	}
	return line + "  " + dimStyle.Render(truncatePlain(details, room))
}

func (m *Model) headerLine(parts ...string) string {
	left := " aniyoru "
	line := headerStyle.Render(left)
	if len(parts) > 0 {
		line += " " + dimStyle.Render(strings.Join(parts, "  ›  "))
	}
	return line
}

func (m *Model) footer(keys [][2]string) string {
	parts := make([]string, 0, len(keys))
	for _, kv := range keys {
		parts = append(parts, keyStyle.Render(kv[0])+" "+dimStyle.Render(kv[1]))
	}
	return dimStyle.Render(" ") + strings.Join(parts, dimStyle.Render(" • "))
}

func (m *Model) statusLines() string {
	var b strings.Builder
	if m.errMsg != "" {
		b.WriteString("\n" + errStyle.Render(truncatePlain("Error: "+m.errMsg, m.widthOrDefault()-2)))
	}
	if m.status != "" {
		b.WriteString("\n" + okStyle.Render(truncatePlain(m.status, m.widthOrDefault()-2)))
	}
	if m.searching {
		b.WriteString("\n" + dimStyle.Render(m.spinner.View()+" searching..."))
	}
	if m.cfg.UpdateNotice != "" {
		b.WriteString("\n" + badgeStyle.Render(truncatePlain(m.cfg.UpdateNotice, m.widthOrDefault()-2)))
	}
	return b.String()
}

func (m *Model) renderTabs(activeHistory bool) string {
	searchTab := " Search "
	historyTab := " History "
	var b strings.Builder
	if activeHistory {
		b.WriteString(normalStyle.Render(searchTab))
		b.WriteString("  ")
		b.WriteString(selectedStyle.Render(historyTab))
	} else {
		b.WriteString(selectedStyle.Render(searchTab))
		b.WriteString("  ")
		b.WriteString(normalStyle.Render(historyTab))
	}
	b.WriteString(dimStyle.Render("   tab switches"))
	return b.String()
}

// View renders the TUI.
func (m *Model) View() string {
	if m.loading {
		return fmt.Sprintf("%s\n\n  %s %s\n\n%s",
			m.headerLine("loading"),
			m.spinner.View(),
			normalStyle.Render(m.loadingText),
			dimStyle.Render(" ctrl+c quit"),
		)
	}
	switch m.view {
	case viewAnime:
		return m.viewAnime()
	case viewServers:
		return m.viewServers()
	default:
		return m.viewSearch()
	}
}

func (m *Model) viewSearch() string {
	var b strings.Builder
	b.WriteString(m.headerLine("browse"))
	b.WriteString("\n\n ")
	b.WriteString(m.renderTabs(m.showHistory))
	b.WriteString("\n\n")

	if m.showHistory {
		rows := make([]listItem, 0, len(m.history))
		for _, e := range m.history {
			label := fmt.Sprintf("%s  ·  EP %d", e.AnimeTitle, e.Episode)
			if e.EpisodeTitle != "" {
				label += "  —  " + e.EpisodeTitle
			}
			meta := make([]string, 0, 2)
			if e.Lang != "" || e.Server != "" {
				meta = append(meta, strings.Trim(e.Lang+" / "+e.Server, " /"))
			}
			if e.Position > 0 || e.Duration > 0 {
				prog := "▶ " + formatTime(e.Position)
				if e.Duration > 0 {
					prog += " / " + formatTime(e.Duration)
				}
				if e.Duration > 0 && e.Position >= e.Duration-15 {
					prog = "✓ watched"
				}
				meta = append(meta, prog)
			}
			rows = append(rows, listItem{Label: label, Meta: strings.Join(meta, "  ·  ")})
		}
		b.WriteString(" " + m.listHeading("Recently watched", m.historyCursor, len(rows), m.listRows()))
		b.WriteString("\n")
		if len(rows) == 0 {
			b.WriteString("   " + dimStyle.Render("No history yet — watch something first."))
		} else {
			b.WriteString(m.renderList(rows, m.historyCursor, m.listRows()))
		}
		b.WriteString("\n")
		b.WriteString(m.statusLines())
		b.WriteString("\n\n")
		b.WriteString(m.footer([][2]string{
			{"enter", "open"},
			{"tab/esc", "search"},
			{"↑/↓", "move"},
			{"r", "reload"},
			{"q", "quit"},
		}))
		return b.String()
	}

	b.WriteString(" " + m.search.View())
	b.WriteString("\n")

	query := strings.TrimSpace(m.search.Value())
	hint := "Type a title and press Enter to search; Enter again on a result opens it."
	switch {
	case m.searching:
		hint = "Searching for results…"
	case query != "" && query != m.lastQuery:
		hint = fmt.Sprintf("Press Enter to search for “%s”.", truncatePlain(query, 50))
	case m.lastQuery != "":
		hint = fmt.Sprintf("Results for “%s”. Edit the query and press Enter to search again.", truncatePlain(m.lastQuery, 50))
	}
	b.WriteString(" " + dimStyle.Render(truncatePlain(hint, max(10, m.widthOrDefault()-4))))
	b.WriteString("\n\n")

	rows := make([]listItem, 0, len(m.searchResults))
	for _, a := range m.searchResults {
		title := a.Title
		if title == "" {
			title = a.Slug
		}
		meta := make([]string, 0, 3)
		if a.Rating != "" {
			meta = append(meta, "★ "+a.Rating)
		}
		if a.SubCount != "" {
			meta = append(meta, a.SubCount+" sub")
		}
		if a.DubCount != "" {
			meta = append(meta, a.DubCount+" dub")
		}
		rows = append(rows, listItem{Label: title, Meta: strings.Join(meta, "  ·  ")})
	}
	listTitle := "Browse all anime"
	if m.lastQuery != "" {
		listTitle = fmt.Sprintf("Results for “%s”", truncatePlain(m.lastQuery, 42))
	}
	b.WriteString(" " + m.listHeading(listTitle, m.searchCursor, len(rows), m.listRows()))
	b.WriteString("\n")
	if len(rows) == 0 {
		if m.searching {
			b.WriteString("   " + dimStyle.Render("Searching…"))
		} else {
			b.WriteString("   " + dimStyle.Render("No results. Try another title, or clear the box and press Enter to browse all anime."))
		}
	} else {
		b.WriteString(m.renderList(rows, m.searchCursor, m.listRows()))
	}
	b.WriteString("\n")
	b.WriteString(m.statusLines())
	b.WriteString("\n\n")
	b.WriteString(m.footer([][2]string{
		{"enter", "search/open"},
		{"tab", "history"},
		{"↑/↓", "select"},
		{"esc", "clear"},
		{"ctrl+c", "quit"},
	}))
	return b.String()
}

func (m *Model) viewAnime() string {
	var b strings.Builder
	if m.anime == nil {
		b.WriteString(m.headerLine("anime"))
		b.WriteString("\n\n" + dimStyle.Render("  No anime loaded."))
		return b.String()
	}
	b.WriteString(m.headerLine("browse", truncatePlain(m.anime.Title, 50)))
	b.WriteString("\n\n ")
	b.WriteString(titleStyle.Render(truncatePlain(m.anime.Title, max(10, m.widthOrDefault()-4))))
	b.WriteString("\n ")
	b.WriteString(dimStyle.Render(episodeCountLabel(len(m.anime.Episodes))))
	b.WriteString("\n\n")

	progress := make(map[int]store.Entry)
	for _, e := range m.history {
		if e.Slug == m.anime.Slug {
			progress[e.Episode] = e
		}
	}
	rows := make([]listItem, 0, len(m.anime.Episodes))
	for _, ep := range m.anime.Episodes {
		langs := make([]string, 0, 2)
		if ep.HasSub {
			langs = append(langs, "sub")
		}
		if ep.HasDub {
			langs = append(langs, "dub")
		}
		label := fmt.Sprintf("EP %02d", ep.Number)
		if ep.Title != "" {
			label += "  " + ep.Title
		}
		meta := make([]string, 0, 2)
		if e, ok := progress[ep.Number]; ok && e.Position > 5 {
			if e.Duration > 0 && e.Position >= e.Duration-15 {
				meta = append(meta, "✓ watched")
			} else {
				prog := "▶ " + formatTime(e.Position)
				if e.Duration > 0 {
					prog += " / " + formatTime(e.Duration)
				}
				meta = append(meta, prog)
			}
		}
		if len(langs) > 0 {
			meta = append(meta, strings.Join(langs, "/"))
		}
		rows = append(rows, listItem{Label: label, Meta: strings.Join(meta, "  ·  ")})
	}
	b.WriteString(" " + m.listHeading("Episodes", m.epCursor, len(rows), m.listRows()))
	b.WriteString("\n")
	if len(rows) == 0 {
		b.WriteString("   " + dimStyle.Render("No episodes found on the series page."))
	} else {
		b.WriteString(m.renderList(rows, m.epCursor, m.listRows()))
	}
	b.WriteString("\n")
	b.WriteString(m.statusLines())
	b.WriteString("\n\n")
	b.WriteString(m.footer([][2]string{
		{"enter", "choose servers"},
		{"↑/↓", "move"},
		{"esc", "back"},
		{"q", "quit"},
	}))
	return b.String()
}

func serverMeta(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "vidstream"):
		return "intro/outro skip timings"
	case strings.Contains(lower, "hoshi"):
		return "skip timings on some episodes"
	case strings.Contains(lower, "hd"):
		return "no skip timings"
	default:
		return ""
	}
}

func (m *Model) viewServers() string {
	var b strings.Builder
	animeTitle := ""
	if m.anime != nil {
		animeTitle = m.anime.Title
	}
	b.WriteString(m.headerLine("browse", truncatePlain(animeTitle, 30), fmt.Sprintf("episode %d", m.episode.Number)))
	b.WriteString("\n\n ")
	b.WriteString(titleStyle.Render(truncatePlain(animeTitle, max(10, m.widthOrDefault()-4))))
	epTitle := fmt.Sprintf("Episode %d", m.episode.Number)
	if m.episode.Title != "" {
		epTitle += ": " + m.episode.Title
	}
	b.WriteString("\n ")
	b.WriteString(normalStyle.Render(truncatePlain(epTitle, max(10, m.widthOrDefault()-4))))
	b.WriteString("\n\n ")

	// Language selector
	subLabel := " Sub "
	dubLabel := " Dub "
	if m.lang == "sub" {
		b.WriteString(selectedStyle.Render(subLabel))
	} else if m.groups.Has("sub") {
		b.WriteString(normalStyle.Render(subLabel))
	} else {
		b.WriteString(dimStyle.Render(subLabel))
	}
	b.WriteString("  ")
	if m.lang == "dub" {
		b.WriteString(selectedStyle.Render(dubLabel))
	} else if m.groups.Has("dub") {
		b.WriteString(normalStyle.Render(dubLabel))
	} else {
		b.WriteString(dimStyle.Render(dubLabel))
	}
	b.WriteString(dimStyle.Render("   [l] switch language"))
	b.WriteString("\n\n ")

	servers := m.currentServers()
	rows := make([]listItem, 0, len(servers))
	for _, s := range servers {
		rows = append(rows, listItem{Label: s.Name, Meta: serverMeta(s.Name)})
	}
	maxRows := max(3, min(len(rows), 8))
	b.WriteString(m.listHeading("Servers", m.serverCursor, len(rows), maxRows))
	b.WriteString("\n")
	if len(rows) == 0 {
		b.WriteString("   " + dimStyle.Render("No servers available for this language."))
	} else {
		b.WriteString(m.renderList(rows, m.serverCursor, maxRows))
	}
	b.WriteString("\n ")
	b.WriteString(dimStyle.Render(truncatePlain("Vidstream uses Re:ANIME's own intro/outro timings; HD has none.", max(10, m.widthOrDefault()-4))))
	b.WriteString("\n\n ")

	// Options
	if m.autoSkip {
		b.WriteString(okStyle.Render("Auto-skip: ON"))
	} else {
		b.WriteString(dimStyle.Render("Auto-skip: OFF"))
	}
	b.WriteString(dimStyle.Render("  [a]"))
	b.WriteString("   ")
	if m.autoNext {
		b.WriteString(okStyle.Render("Auto-next: ON"))
	} else {
		b.WriteString(dimStyle.Render("Auto-next: OFF"))
	}
	b.WriteString(dimStyle.Render("  [n]"))
	b.WriteString("   ")
	if m.together {
		b.WriteString(okStyle.Render("Watch together: ON"))
	} else {
		b.WriteString(dimStyle.Render("Watch together: OFF"))
	}
	b.WriteString(dimStyle.Render("  [t]"))
	b.WriteString("\n ")

	if m.together {
		b.WriteString(normalStyle.Render("Room: "))
		if m.editingRoom {
			b.WriteString(m.roomInput.View())
		} else {
			b.WriteString(titleStyle.Render(m.room))
			b.WriteString(dimStyle.Render("  [r] edit"))
		}
		b.WriteString("\n ")
		host := m.cfg.SyncplayHost
		if m.cfg.SyncplayPort != "" && !strings.Contains(host, ":") {
			host += ":" + m.cfg.SyncplayPort
		}
		b.WriteString(dimStyle.Render(fmt.Sprintf("Syncplay: %s as %s — both peers must join the same room.", host, m.cfg.SyncplayName)))
		b.WriteString("\n ")
	}

	b.WriteString(m.statusLines())
	if m.resolving {
		b.WriteString("\n " + dimStyle.Render(m.spinner.View()+" resolving stream..."))
	}
	b.WriteString("\n\n")
	if m.editingRoom {
		b.WriteString(m.footer([][2]string{{"enter", "save room"}, {"esc", "cancel"}}))
	} else {
		b.WriteString(m.footer([][2]string{
			{"enter", "play"},
			{"↑/↓", "server"},
			{"esc", "back"},
		}))
	}
	return b.String()
}
