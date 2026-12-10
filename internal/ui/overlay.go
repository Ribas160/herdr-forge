package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	titleBorderLead    = "╭─ "
	boxBorderWidth     = 2
	boxPadding         = 2
	boxVerticalPadding = 1
	maxBoxWidth        = 64
	narrowBoxPadding   = 1
	boxChromeHeight    = 4
)

func (m *Model) titledBox(title, body string) string {
	border := lipgloss.NewStyle().Foreground(m.styles.palette.Accent)
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.styles.palette.Accent).
		Padding(boxVerticalPadding, m.boxPadding()).
		Render(body)
	lines := strings.Split(box, "\n")
	width := lipgloss.Width(lines[0])
	fill := max(width-lipgloss.Width(titleBorderLead)-lipgloss.Width(title)-2, 0)
	lines[0] = border.Render(titleBorderLead) + m.styles.title.Render(title) + border.Render(" "+strings.Repeat("─", fill)+"╮")

	return strings.Join(lines, "\n")
}

func (m *Model) boxPadding() int {
	if m.width < maxBoxWidth+boxBorderWidth+2*boxPadding {
		return narrowBoxPadding
	}

	return boxPadding
}

func (m *Model) boxWidth() int {
	return max(min(maxBoxWidth, m.width-m.boxChromeWidth()), 1)
}

func (m *Model) boxChromeWidth() int {
	return boxBorderWidth + 2*m.boxPadding()
}

func (m *Model) overlay(base, box string) string {
	backdrop := m.styles.dim.Render(ansi.Strip(base))
	x := max((m.width-lipgloss.Width(box))/2, 0)
	y := max((m.height-lipgloss.Height(box))/2, 0)

	return lipgloss.NewCompositor(
		lipgloss.NewLayer(backdrop),
		lipgloss.NewLayer(box).X(x).Y(y).Z(1),
	).Render()
}
