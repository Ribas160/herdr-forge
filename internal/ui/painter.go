package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

type painter struct {
	background color.Color
	selected   bool
}

func (p painter) paint(style lipgloss.Style, text string) string {
	if p.selected {
		style = style.Background(p.background)
	}

	return style.Render(text)
}

func (p painter) gap(text string) string {
	return p.paint(lipgloss.NewStyle(), text)
}

type segment struct {
	style lipgloss.Style
	text  string
}
