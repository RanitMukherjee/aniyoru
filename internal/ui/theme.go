package ui

import "github.com/charmbracelet/lipgloss"

// One palette, with a variant for light and dark terminals.
var (
	accent = lipgloss.AdaptiveColor{Light: "90", Dark: "213"}
	second = lipgloss.AdaptiveColor{Light: "25", Dark: "111"}
	text   = lipgloss.AdaptiveColor{Light: "235", Dark: "252"}
	muted  = lipgloss.AdaptiveColor{Light: "244", Dark: "243"}
	gold   = lipgloss.AdaptiveColor{Light: "130", Dark: "220"}
	good   = lipgloss.AdaptiveColor{Light: "28", Dark: "114"}
	bad    = lipgloss.AdaptiveColor{Light: "160", Dark: "203"}
	border = lipgloss.AdaptiveColor{Light: "250", Dark: "238"}
	onFill = lipgloss.AdaptiveColor{Light: "231", Dark: "231"}
	fill   = lipgloss.AdaptiveColor{Light: "97", Dark: "97"}

	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(accent)
	headerStyle   = lipgloss.NewStyle().Bold(true).Foreground(onFill).Background(fill).Padding(0, 1)
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(onFill).Background(fill)
	normalStyle   = lipgloss.NewStyle().Foreground(text)
	dimStyle      = lipgloss.NewStyle().Foreground(muted)
	okStyle       = lipgloss.NewStyle().Foreground(good)
	ratingStyle   = lipgloss.NewStyle().Bold(true).Foreground(gold)
	keyStyle      = lipgloss.NewStyle().Foreground(accent)
	errStyle      = lipgloss.NewStyle().Foreground(bad)
	badgeStyle    = lipgloss.NewStyle().Foreground(second)
	sectionStyle  = lipgloss.NewStyle().Bold(true).Foreground(second)
	panelStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Padding(0, 1)
)
