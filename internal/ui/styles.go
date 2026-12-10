package ui

import (
	mdansi "charm.land/glamour/v2/ansi"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/theme"
)

type styles struct {
	palette  theme.Palette
	title    lipgloss.Style
	text     lipgloss.Style
	subtext  lipgloss.Style
	dim      lipgloss.Style
	accent   lipgloss.Style
	errText  lipgloss.Style
	green    lipgloss.Style
	yellow   lipgloss.Style
	peach    lipgloss.Style
	mauve    lipgloss.Style
	teal     lipgloss.Style
	divider  lipgloss.Style
	errorBox lipgloss.Style
	markdown mdansi.StyleConfig
}

func newStyles(palette theme.Palette) styles {
	return styles{
		palette: palette,
		title:   lipgloss.NewStyle().Foreground(palette.Accent).Bold(true),
		text:    lipgloss.NewStyle().Foreground(palette.Text),
		subtext: lipgloss.NewStyle().Foreground(palette.Subtext),
		dim:     lipgloss.NewStyle().Foreground(palette.Dim),
		accent:  lipgloss.NewStyle().Foreground(palette.Accent),
		errText: lipgloss.NewStyle().Foreground(palette.Red),
		green:   lipgloss.NewStyle().Foreground(palette.Green),
		yellow:  lipgloss.NewStyle().Foreground(palette.Yellow),
		peach:   lipgloss.NewStyle().Foreground(palette.Peach),
		mauve:   lipgloss.NewStyle().Foreground(palette.Mauve),
		teal:    lipgloss.NewStyle().Foreground(palette.Teal),
		divider: lipgloss.NewStyle().Foreground(palette.Border),
		errorBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(palette.Red).
			Padding(boxVerticalPadding, boxPadding),
		markdown: markdownStyle(palette),
	}
}
