package ui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"aniyoru/internal/reanime"
)

type synopsisTickMsg struct{ slug string }

type synopsisMsg struct{ slug, text string }

// resultID is the site ID of the listed anime with this slug.
func (m *Model) resultID(slug string) string {
	for _, a := range m.searchResults {
		if a.Slug == slug {
			return a.ID
		}
	}
	return ""
}

// wantSynopsis schedules a description fetch when the search selection moves to
// an anime whose description is not known yet and there is a pane to show it.
func (m *Model) wantSynopsis() tea.Cmd {
	slug := m.selectedResult()
	if slug == m.synopsisSlug {
		return nil
	}
	m.synopsisSlug = slug
	if _, known := m.synopses[slug]; known || slug == "" {
		return nil
	}
	return tea.Tick(searchDelay, func(time.Time) tea.Msg { return synopsisTickMsg{slug: slug} })
}

func (m *Model) selectedResult() string {
	if _, side := m.panes(); side == 0 || m.view != viewSearch || m.showHistory || m.showResume {
		return ""
	}
	if i := m.results.Index(); i >= 0 && i < len(m.searchResults) {
		return m.searchResults[i].Slug
	}
	return ""
}

func loadSynopsisCmd(client *reanime.Client, slug, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		text, err := client.Preview(ctx, id)
		if err != nil {
			return nil // the description is optional; moving back retries
		}
		return synopsisMsg{slug: slug, text: text}
	}
}

// clipText wraps s to width and cuts it to at most rows lines.
func clipText(s string, width, rows int) string {
	if s == "" || rows < 1 {
		return ""
	}
	lines := strings.Split(wrap(s, width), "\n")
	if len(lines) > rows {
		lines = lines[:rows]
		lines[rows-1] = ansi.Truncate(strings.TrimRight(lines[rows-1], " "), width-1, "") + "…"
	}
	return normalStyle.Render(strings.Join(lines, "\n"))
}

// withSynopsis appends the description, under an optional heading, in whatever
// height the pane has left.
func (m *Model) withSynopsis(out, heading, synopsis string, width int) string {
	if synopsis == "" {
		return out
	}
	head := strings.TrimRight(out, "\n") + "\n\n"
	if heading != "" {
		head += sectionStyle.Render(heading) + "\n"
	}
	text := clipText(synopsis, width, m.panelRows()-strings.Count(head, "\n"))
	if text == "" {
		return out
	}
	return head + text
}
