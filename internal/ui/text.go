package ui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func fitText(text string, width int) string {
	if width <= 0 {
		return ""
	}

	return padRight(ansi.Truncate(text, width, ellipsis), width)
}

func fitTail(text string, width int) string {
	overflow := lipgloss.Width(text) - max(width, 1)

	if overflow <= 0 {
		return text
	}

	return ansi.TruncateLeft(text, overflow+lipgloss.Width(ellipsis), ellipsis)
}

func padRight(text string, width int) string {
	return text + strings.Repeat(" ", max(width-lipgloss.Width(text), 0))
}

func padLeft(text string, width int) string {
	return strings.Repeat(" ", max(width-lipgloss.Width(text), 0)) + text
}

func fitLines(lines []string, height int) []string {
	height = max(height, 0)

	if len(lines) > height {
		return lines[:height]
	}

	return append(lines, make([]string, height-len(lines))...)
}

func fitBlock(lines []string, width, height int) string {
	fitted := fitLines(slices.Clone(lines), height)

	for i, line := range fitted {
		fitted[i] = fitText(line, width)
	}

	return strings.Join(fitted, "\n")
}

func clipHeight(frame string, height int) string {
	lines := strings.Split(frame, "\n")

	if height <= 0 || len(lines) <= height {
		return frame
	}

	return strings.Join(lines[:height], "\n")
}

func indentBlock(block string, width int) string {
	pad := strings.Repeat(" ", width)

	return pad + strings.ReplaceAll(block, "\n", "\n"+pad)
}

func moreLinesParts(above, below int) []string {
	var parts []string

	if above > 0 {
		parts = append(parts, "↑ "+forge.CountPhrase(above, "more line", "more lines"))
	}

	if below > 0 {
		parts = append(parts, "↓ "+forge.CountPhrase(below, "more line", "more lines"))
	}

	return parts
}

func wrapWords(text string, width int) []string {
	var lines []string
	current := ""

	for _, word := range strings.Fields(text) {
		switch {
		case current == "":
			current = word
		case lipgloss.Width(current)+1+lipgloss.Width(word) <= width:
			current += " " + word
		default:
			lines = append(lines, current)
			current = word
		}
	}

	if current != "" {
		lines = append(lines, current)
	}

	return lines
}

func sentence(err error) string {
	return strings.TrimSuffix(err.Error(), ".") + "."
}

func capitalize(text string) string {
	if text == "" {
		return ""
	}

	return strings.ToUpper(text[:1]) + text[1:]
}

func scrollWindow(offset, cursor, size, count int) int {
	offset = min(offset, cursor, max(count-size, 0))

	if cursor >= offset+size {
		offset = cursor - size + 1
	}

	return max(offset, 0)
}
