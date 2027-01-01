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

// seriesMsg carries what a series page says about an anime.
type seriesMsg struct{ detail *reanime.AnimeDetail }

// learn keeps the full description and poster address from a series page.
func (m *Model) learn(d *reanime.AnimeDetail) {
	m.synopses[d.Slug] = d.Synopsis
	m.images[d.Slug] = d.Image
	m.detailed[d.Slug] = true
}

// resultID is the site ID of the listed anime with this slug.
func (m *Model) resultID(slug string) string {
	for _, a := range m.searchResults {
		if a.Slug == slug {
			return a.ID
		}
	}
	return ""
}

// wantSynopsis schedules a fetch when the selection moves to an anime whose
// description is not known yet and there is a pane to show it.
func (m *Model) wantSynopsis() tea.Cmd {
	slug := m.selectedSlug()
	key := slug
	if m.showResume {
		key = "resume " + slug // Continue needs more than a search preview
	}
	if key == m.synopsisKey {
		return nil
	}
	m.synopsisKey = key
	if slug == "" || m.knows(slug) {
		return nil
	}
	return tea.Tick(searchDelay, func(time.Time) tea.Msg { return synopsisTickMsg{slug: slug} })
}

// knows reports whether the selected tab has what it needs about an anime.
func (m *Model) knows(slug string) bool {
	if m.showResume {
		return m.detailed[slug]
	}
	_, ok := m.synopses[slug]
	return ok
}

// selectedSlug is the anime highlighted on a screen with a details pane for it.
func (m *Model) selectedSlug() string {
	if _, side := m.panes(); side == 0 || m.view != viewSearch || m.showHistory {
		return ""
	}
	if m.showResume {
		if i := m.resumeList.Index(); i >= 0 && i < len(m.resume) {
			return m.resume[i].entry.Slug
		}
		return ""
	}
	if i := m.results.Index(); i >= 0 && i < len(m.searchResults) {
		return m.searchResults[i].Slug
	}
	return ""
}

// fetchSelected loads the description: the whole series page on Continue, since
// history has no poster address, and the small preview on Search.
func (m *Model) fetchSelected(slug string) tea.Cmd {
	if slug != m.selectedSlug() || m.knows(slug) {
		return nil
	}
	if m.showResume {
		return loadSeriesCmd(m.cfg.Client, slug)
	}
	if id := m.resultID(slug); id != "" {
		return loadSynopsisCmd(m.cfg.Client, slug, id)
	}
	return nil
}

func loadSeriesCmd(client *reanime.Client, slug string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		detail, err := client.AnimeDetails(ctx, slug)
		if err != nil {
			return nil // optional; moving back retries
		}
		return seriesMsg{detail: detail}
	}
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
