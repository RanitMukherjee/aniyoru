package ui

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// row is one line in a list: label left, meta right.
type row struct{ label, meta string }

func (r row) FilterValue() string { return r.label }

// rowDelegate draws rows, with the selected one filled to the full width.
type rowDelegate struct{}

func (rowDelegate) Height() int                         { return 1 }
func (rowDelegate) Spacing() int                        { return 0 }
func (rowDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (rowDelegate) Render(w io.Writer, l list.Model, index int, item list.Item) {
	r, ok := item.(row)
	if !ok {
		return
	}
	width := l.Width()
	meta := truncatePlain(r.meta, max(1, width-18))
	labelW := width - 2
	if meta != "" {
		labelW -= lipgloss.Width(meta) + 2
	}
	label := truncatePlain(r.label, max(4, labelW))
	gap := ""
	if meta != "" {
		gap = strings.Repeat(" ", max(2, width-2-lipgloss.Width(label)-lipgloss.Width(meta)))
	}
	if index == l.Index() {
		fmt.Fprint(w, selectedStyle.Width(width).Render("▌ "+label+gap+meta))
		return
	}
	fmt.Fprint(w, "  "+normalStyle.Render(label)+gap+dimStyle.Render(meta))
}

// newList builds a bare list: the screens draw their own titles and help.
func newList(filterable bool) list.Model {
	l := list.New(nil, rowDelegate{}, 80, 10)
	l.SetShowTitle(false)
	l.SetShowFilter(false)
	l.SetShowStatusBar(false)
	l.SetShowPagination(false)
	l.SetShowHelp(false)
	l.DisableQuitKeybindings()
	l.SetFilteringEnabled(filterable)
	l.FilterInput.Prompt = "Filter: "
	l.FilterInput.Placeholder = "type to filter"
	return l
}

// episodeFilter treats a number as an episode number (exact match first) and
// anything else as a fuzzy match.
func episodeFilter(term string, targets []string) []list.Rank {
	if _, err := strconv.Atoi(term); err != nil {
		return list.DefaultFilter(term, targets)
	}
	var ranks []list.Rank
	for i, target := range targets {
		var n int
		if _, err := fmt.Sscanf(target, "EP %d", &n); err != nil {
			continue
		}
		if s := strconv.Itoa(n); s == term {
			ranks = slices.Insert(ranks, 0, list.Rank{Index: i})
		} else if strings.HasPrefix(s, term) {
			ranks = append(ranks, list.Rank{Index: i})
		}
	}
	return ranks
}

// setRows replaces a list's items, keeping the selection in range.
func setRows(l *list.Model, rows []list.Item) tea.Cmd {
	cmd := l.SetItems(rows)
	if l.Index() >= len(rows) {
		l.Select(max(0, len(rows)-1))
	}
	return cmd
}

func (m *Model) resize() {
	main, _ := m.panes()
	for _, l := range []*list.Model{&m.results, &m.recent, &m.episodes, &m.resumeList} {
		l.SetSize(textWidth(main), m.listRows())
	}
}

func (m *Model) setResults() {
	rows := make([]list.Item, 0, len(m.searchResults))
	for _, a := range m.searchResults {
		r := row{label: a.Title}
		if r.label == "" {
			r.label = a.Slug
		}
		if a.Rating != "" {
			r.meta = "★ " + a.Rating
		}
		rows = append(rows, r)
	}
	setRows(&m.results, rows)
	m.results.Select(0)
}

func (m *Model) setHistory() tea.Cmd {
	rows := make([]list.Item, 0, len(m.history))
	for _, e := range m.history {
		rows = append(rows, row{label: fmt.Sprintf("%s  ·  EP %d", e.AnimeTitle, e.Episode), meta: progressText(e)})
	}
	return setRows(&m.recent, rows)
}

// setEpisodes rebuilds the episode rows, including watch progress.
func (m *Model) setEpisodes() tea.Cmd {
	if m.anime == nil {
		return nil
	}
	progress := m.progress()
	rows := make([]list.Item, 0, len(m.anime.Episodes))
	for _, ep := range m.anime.Episodes {
		r := row{label: fmt.Sprintf("EP %02d", ep.Number)}
		if ep.Title != "" {
			r.label += "  " + ep.Title
		}
		if e, ok := progress[ep.Number]; ok && e.Position > 5 {
			r.meta = progressText(e)
		}
		rows = append(rows, r)
	}
	return setRows(&m.episodes, rows)
}

// filterableList is the list that "/" filters on this screen, if any.
func (m *Model) filterableList() *list.Model {
	switch {
	case m.view == viewAnime:
		return &m.episodes
	case m.view == viewSearch && m.showHistory:
		return &m.recent
	}
	return nil
}

func (m *Model) filtering() bool {
	l := m.filterableList()
	return l != nil && l.SettingFilter()
}

// clearFilter drops the filter and keeps the selected item selected.
func clearFilter(l *list.Model) {
	index := l.GlobalIndex()
	l.ResetFilter()
	l.Select(index)
}

// navigate passes a movement key to a list.
func navigate(l *list.Model, key tea.KeyMsg) {
	*l, _ = l.Update(key)
}

// updateFilter handles keys while filtering. open is true when the selected
// item should be opened by the screen's usual Enter handling.
func updateFilter(l *list.Model, key tea.KeyMsg) (cmd tea.Cmd, open bool) {
	switch key.String() {
	case "esc":
		clearFilter(l)
	case "up":
		l.CursorUp()
	case "down":
		l.CursorDown()
	case "pgup":
		l.PrevPage()
	case "pgdown":
		l.NextPage()
	case "enter":
		if len(l.VisibleItems()) == 0 {
			return nil, false
		}
		clearFilter(l)
		return nil, true
	case "tab", "shift+tab", "ctrl+j", "ctrl+k":
		// The list would "apply" the filter; we only open or clear.
	default:
		before := l.FilterValue()
		*l, cmd = l.Update(key)
		if l.FilterValue() != before {
			l.Select(0)
		}
	}
	return cmd, false
}

// heading is a section title with the item count and page.
func heading(title string, l list.Model) string {
	out := sectionStyle.Render(title)
	if n := len(l.VisibleItems()); n > 0 {
		details := fmt.Sprintf("%d total", n)
		if l.Paginator.TotalPages > 1 {
			details += fmt.Sprintf("  ·  page %d/%d", l.Paginator.Page+1, l.Paginator.TotalPages)
		}
		out += "  " + dimStyle.Render(details)
	}
	return out
}

// section is a heading followed by the list, or empty when it has no items.
func section(title, empty string, l list.Model) string {
	if len(l.VisibleItems()) == 0 {
		return heading(title, l) + "\n  " + dimStyle.Render(empty)
	}
	return heading(title, l) + "\n" + l.View()
}
