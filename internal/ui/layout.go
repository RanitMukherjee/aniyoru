package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// twoPaneWidth is the narrowest terminal that gets a details pane.
const twoPaneWidth = 96

// chromeRows is everything outside the panel contents: header, gaps, tab and
// input lines, panel border, status lines and footer.
const chromeRows = 9

func (m *Model) widthOrDefault() int {
	if m.width > 20 {
		return m.width
	}
	return 100
}

func (m *Model) panelRows() int {
	h := m.height
	if h <= 0 {
		h = 30
	}
	return max(6, h-chromeRows)
}

// listRows is the panel height less the list heading.
func (m *Model) listRows() int { return m.panelRows() - 1 }

// panes splits the screen into list and details widths. side is zero when the
// terminal is too narrow for details.
func (m *Model) panes() (main, side int) {
	w := m.widthOrDefault()
	if w < twoPaneWidth {
		return w, 0
	}
	// A little over a third for details, up to a comfortable reading width.
	side = min(100, w*36/100)
	return w - side, side
}

// textWidth is the room inside a panel of the given outer width.
func textWidth(outer int) int { return max(10, outer-4) }

// panel draws content in a border, clipped to exactly rows lines.
func panel(content string, outer, rows int) string {
	lines := strings.Split(content, "\n")
	if len(lines) > rows {
		lines = lines[:rows]
	}
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], textWidth(outer), "…")
	}
	return panelStyle.Width(outer - 2).Height(rows).Render(strings.Join(lines, "\n"))
}

// body places the list beside its details, or alone on narrow terminals.
func (m *Model) body(list string, details func(width int) string) string {
	main, side := m.panes()
	rows := m.panelRows()
	left := panel(list, main, rows)
	if side == 0 {
		return left
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, left, panel(details(textWidth(side)), side, rows))
}

// frame stacks the parts of a screen.
func (m *Model) frame(crumbs []string, subheader, body string, keys [][2]string) string {
	return strings.Join([]string{
		m.headerLine(crumbs...),
		"",
		" " + subheader,
		body,
		m.statusLines(),
		m.footer(keys),
	}, "\n")
}

func (m *Model) headerLine(parts ...string) string {
	line := headerStyle.Render("aniyoru")
	if len(parts) > 0 {
		line += " " + dimStyle.Render(truncatePlain(strings.Join(parts, "  ›  "), max(10, m.widthOrDefault()-12)))
	}
	return line
}

// footer shows the keys that apply here; help drops those that do not fit.
func (m *Model) footer(keys [][2]string) string {
	bindings := make([]key.Binding, len(keys))
	for i, kv := range keys {
		bindings[i] = key.NewBinding(key.WithKeys(kv[0]), key.WithHelp(kv[0], kv[1]))
	}
	h := help.New()
	h.Width = m.widthOrDefault() - 3
	h.Styles.ShortKey, h.Styles.ShortDesc = keyStyle, dimStyle
	h.Styles.ShortSeparator, h.Styles.Ellipsis = dimStyle, dimStyle
	return " " + h.ShortHelpView(bindings)
}

// statusLines is always two lines, so the screen does not jump.
func (m *Model) statusLines() string {
	w := m.widthOrDefault() - 2
	first := ""
	switch {
	case m.errMsg != "":
		first = errStyle.Render(truncatePlain("Error: "+m.errMsg, w))
	case m.resolving:
		first = m.spinner.View() + dimStyle.Render("Resolving stream...")
	case m.searching:
		first = m.spinner.View() + dimStyle.Render("Searching...")
	case m.status != "":
		first = okStyle.Render(truncatePlain(m.status, w))
	}
	return " " + first + "\n " + badgeStyle.Render(truncatePlain(m.cfg.UpdateNotice, w))
}

// truncatePlain shortens unstyled text to w terminal cells.
func truncatePlain(s string, w int) string {
	if w <= 0 {
		return s
	}
	return ansi.Truncate(s, w, "…")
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
