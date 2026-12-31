package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type listItem struct {
	Label string
	Meta  string
}

func windowStart(cursor, n, maxRows int) int {
	if maxRows < 1 {
		maxRows = 1
	}
	if n <= maxRows {
		return 0
	}
	return min(max(0, cursor-maxRows/2), n-maxRows)
}

// renderList draws items as two-column rows: label left, meta right, with the
// selected row filled to the full width.
func renderList(items []listItem, cursor, maxRows, width int) string {
	start := windowStart(cursor, len(items), maxRows)
	end := min(len(items), start+max(1, maxRows))
	lines := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		meta := truncatePlain(items[i].Meta, max(1, width-18))
		labelW := width - 2
		if meta != "" {
			labelW -= lipgloss.Width(meta) + 2
		}
		label := truncatePlain(items[i].Label, max(4, labelW))
		gap := ""
		if meta != "" {
			gap = strings.Repeat(" ", max(2, width-2-lipgloss.Width(label)-lipgloss.Width(meta)))
		}
		if i == cursor {
			lines = append(lines, selectedStyle.Width(width).Render("▌ "+label+gap+meta))
		} else {
			lines = append(lines, "  "+normalStyle.Render(label)+gap+dimStyle.Render(meta))
		}
	}
	return strings.Join(lines, "\n")
}

// listHeading renders a section title plus list count and scroll position.
func (m *Model) listHeading(title string, cursor, total, maxRows int) string {
	line := sectionStyle.Render(title)
	if total <= 0 {
		return line
	}
	details := fmt.Sprintf("%d total", total)
	if total > maxRows && maxRows > 0 {
		start := windowStart(cursor, total, maxRows)
		end := min(total, start+maxRows)
		details = fmt.Sprintf("showing %d–%d of %d", start+1, end, total)
		if start > 0 {
			details += fmt.Sprintf("  ·  ↑ %d above", start)
		}
		if end < total {
			details += fmt.Sprintf("  ·  ↓ %d below", total-end)
		}
	}
	return line + "  " + dimStyle.Render(details)
}

// section is a heading followed by the visible rows. rows holds the whole
// list; visible selects which to show and cursor indexes the whole list.
func (m *Model) section(title, empty string, rows []listItem, visible []int, cursor, maxRows int) string {
	shown := make([]listItem, 0, len(visible))
	for _, i := range visible {
		shown = append(shown, rows[i])
	}
	pos := max(0, slices.Index(visible, cursor))
	out := m.listHeading(title, pos, len(shown), maxRows) + "\n"
	if len(shown) == 0 {
		return out + "  " + dimStyle.Render(empty)
	}
	main, _ := m.panes()
	return out + renderList(shown, pos, maxRows, textWidth(main))
}
