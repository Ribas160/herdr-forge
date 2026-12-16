package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/filter"
)

const (
	sortCurrentGlyph   = "●"
	sortOtherGlyph     = "○"
	sortPrevGlyph      = "‹"
	sortNextGlyph      = "›"
	sortLocalNote      = "loaded rows"
	sortNoteGap        = " "
	sortDirectionGap   = "   "
	sortDirectionSpace = " "
)

type sortMenu struct {
	cursor int
	sorts  []filter.Sort
}

func newSortMenu(current filter.Sort) *sortMenu {
	current = current.Normalized()
	fields := filter.AllSortFields()
	menu := &sortMenu{sorts: make([]filter.Sort, 0, len(fields))}

	for i, field := range fields {
		sort := field.First()

		if field == current.Field() {
			sort = current
			menu.cursor = i
		}

		menu.sorts = append(menu.sorts, sort)
	}

	return menu
}

func (s *sortMenu) move(delta int) {
	s.cursor = min(max(s.cursor+delta, 0), len(s.sorts)-1)
}

func (s *sortMenu) flip() {
	s.sorts[s.cursor] = s.sorts[s.cursor].Flipped()
}

func (s *sortMenu) chosen() filter.Sort {
	return s.sorts[s.cursor]
}

func (m *Model) canRearrangeList() bool {
	return m.list.loaded && m.list.blocked == nil
}

func (m *Model) openSortMenu() {
	if !m.canRearrangeList() {
		return
	}

	m.sortMenu = newSortMenu(m.activeFilter().Sort)
}

func (m *Model) handleSortMenuKey(msg tea.KeyPressMsg) tea.Cmd {
	menu := m.sortMenu

	switch {
	case key.Matches(msg, m.keys.up):
		menu.move(-1)
	case key.Matches(msg, m.keys.down):
		menu.move(1)
	case key.Matches(msg, m.keys.sortFlip):
		menu.flip()
	case key.Matches(msg, m.keys.formCancel):
		m.sortMenu = nil
	case key.Matches(msg, m.keys.formApply):
		m.sortMenu = nil

		if chosen := menu.chosen(); chosen != m.activeFilter().Sort.Normalized() {
			return m.applySort(chosen)
		}
	}

	return nil
}

func (m *Model) renderSortMenu() string {
	current := m.activeFilter().Sort.Field()
	lines := make([]string, 0, len(m.sortMenu.sorts)+2)

	for i, sort := range m.sortMenu.sorts {
		lines = append(lines, m.renderSortRow(sort, sort.Field() == current, i == m.sortMenu.cursor))
	}

	lines = append(lines,
		m.styles.divider.Render(strings.Repeat("─", m.boxWidth())),
		m.renderWrappedBoxKeys(m.keys.sortHints()...),
	)

	return m.titledBox("Sort · "+m.state.ActiveTab.Label(), strings.Join(lines, "\n"))
}

func (m *Model) renderSortRow(sort filter.Sort, current, focused bool) string {
	p := painter{background: m.styles.palette.Selection, selected: focused}
	marker := strings.Repeat(" ", lipgloss.Width(selectionMarker))
	dot := label{text: sortOtherGlyph, style: m.styles.dim}

	if focused {
		marker = selectionMarker
	}

	if current {
		dot = label{text: sortCurrentGlyph, style: m.styles.accent}
	}

	line := p.paint(m.styles.accent, marker) + p.paint(dot.style, dot.text) + p.gap(" ")
	room := max(m.boxWidth()-lipgloss.Width(line), 0)
	body, width := paintFitted(p, m.sortRowSegments(sort, focused), room)
	line += body
	rest := room - width

	if note := sortNote(sort, rest); note != "" {
		line += p.gap(strings.Repeat(" ", rest-lipgloss.Width(note))) + p.paint(m.styles.dim, note)
	}

	return line + p.gap(strings.Repeat(" ", max(m.boxWidth()-lipgloss.Width(line), 0)))
}

func (m *Model) sortRowSegments(sort filter.Sort, focused bool) []segment {
	nameStyle := m.styles.text
	prev, next := " ", " "

	if focused {
		nameStyle = nameStyle.Bold(true)
		prev, next = sortPrevGlyph, sortNextGlyph
	}

	field := sort.Field().Label()
	padding := strings.Repeat(" ", sortFieldWidth()-lipgloss.Width(field))
	plain := lipgloss.NewStyle()

	return []segment{
		{style: nameStyle, text: field},
		{style: plain, text: padding + sortDirectionGap},
		{style: m.styles.accent, text: prev},
		{style: plain, text: sortDirectionSpace},
		{style: nameStyle, text: sort.DirectionLabel()},
		{style: plain, text: sortDirectionSpace},
		{style: m.styles.accent, text: next},
	}
}

func sortFieldWidth() int {
	width := 0

	for _, field := range filter.AllSortFields() {
		width = max(width, lipgloss.Width(field.Label()))
	}

	return width
}

func paintFitted(p painter, segments []segment, room int) (string, int) {
	text := ""
	width := 0

	for _, part := range segments {
		fitted := ansi.Truncate(part.text, room-width, ellipsis)
		text += p.paint(part.style, fitted)
		width += lipgloss.Width(fitted)

		if fitted != part.text {
			break
		}
	}

	return text, width
}

func (m *Model) renderWrappedBoxKeys(bindings ...key.Binding) string {
	width := m.boxWidth()
	var lines []string
	line := ""

	for _, part := range hintParts(m.styles, bindings) {
		if line != "" && lipgloss.Width(line+formKeysGap+part) > width {
			lines = append(lines, line)
			line = ""
		}

		if line != "" {
			line += formKeysGap
		}

		line = ansi.Truncate(line+part, width, ellipsis)
	}

	return strings.Join(append(lines, line), "\n")
}

func sortNote(sort filter.Sort, room int) string {
	if !sort.Local() || room < lipgloss.Width(sortLocalNote)+len(sortNoteGap) {
		return ""
	}

	return sortLocalNote
}
