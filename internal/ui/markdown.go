package ui

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/glamour/v2"
	mdansi "charm.land/glamour/v2/ansi"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/theme"
)

const (
	markdownListIndent = 2
	codeBlockMargin    = 2
)

func (m *Model) renderMarkdown(text string, width int) string {
	if strings.TrimSpace(text) == "" {
		return m.styles.dim.Render("No description")
	}

	renderer, err := glamour.NewTermRenderer(glamour.WithStyles(m.styles.markdown), glamour.WithWordWrap(width))

	if err != nil {
		return m.styles.text.Render(text)
	}

	rendered, err := renderer.Render(text)

	if err != nil {
		return m.styles.text.Render(text)
	}

	return strings.Trim(keepOnlyStyling(rendered), "\n")
}

// glamour decodes character references such as &#x1b; after forge.CleanText ran and adds its own OSC 8
// hyperlinks, so its output is filtered again: text, newlines and SGR colours survive, every other escape goes.
func keepOnlyStyling(rendered string) string {
	var out strings.Builder
	var state byte

	for rest := rendered; rest != ""; {
		seq, _, n, next := ansi.DecodeSequence(rest, state, nil)
		rest, state = rest[n:], next

		switch {
		case isSGR(seq):
			out.WriteString(seq)
		case !startsEscape(seq):
			out.WriteString(forge.CleanText(seq))
		}
	}

	return out.String()
}

func isSGR(seq string) bool {
	if !strings.HasPrefix(seq, "\x1b[") || !strings.HasSuffix(seq, "m") {
		return false
	}

	return strings.Trim(seq[2:len(seq)-1], "0123456789;:") == ""
}

func startsEscape(seq string) bool {
	return seq != "" && (seq[0] == ansi.ESC || (seq[0] >= 0x80 && seq[0] <= 0x9f))
}

func markdownStyle(palette theme.Palette) mdansi.StyleConfig {
	ticked := lipgloss.NewStyle().Foreground(palette.Green).Render("[x]") + " "

	return mdansi.StyleConfig{
		Document:       mdansi.StyleBlock{StylePrimitive: mdansi.StylePrimitive{Color: hexColor(palette.Text)}},
		BlockQuote:     mdansi.StyleBlock{StylePrimitive: mdansi.StylePrimitive{Color: hexColor(palette.Subtext)}, Indent: new(uint(1)), IndentToken: new("│ ")},
		List:           mdansi.StyleList{LevelIndent: markdownListIndent},
		Heading:        mdansi.StyleBlock{StylePrimitive: mdansi.StylePrimitive{BlockSuffix: "\n", Color: hexColor(palette.Mauve), Bold: new(true)}},
		H1:             headingStyle("# "),
		H2:             headingStyle("## "),
		H3:             headingStyle("### "),
		H4:             headingStyle("#### "),
		H5:             headingStyle("##### "),
		H6:             headingStyle("###### "),
		Strikethrough:  mdansi.StylePrimitive{CrossedOut: new(true)},
		Emph:           mdansi.StylePrimitive{Italic: new(true)},
		Strong:         mdansi.StylePrimitive{Bold: new(true)},
		HorizontalRule: mdansi.StylePrimitive{Color: hexColor(palette.Border), Format: "\n────────\n"},
		Item:           mdansi.StylePrimitive{BlockPrefix: "• "},
		Enumeration:    mdansi.StylePrimitive{BlockPrefix: ". "},
		Task:           mdansi.StyleTask{Ticked: ticked, Unticked: "[ ] "},
		Link:           mdansi.StylePrimitive{Color: hexColor(palette.Accent), Underline: new(true)},
		LinkText:       mdansi.StylePrimitive{Color: hexColor(palette.Accent)},
		Image:          mdansi.StylePrimitive{Color: hexColor(palette.Accent), Underline: new(true)},
		ImageText:      mdansi.StylePrimitive{Color: hexColor(palette.Dim), Format: "Image: {{.text}} →"},
		Code:           mdansi.StyleBlock{StylePrimitive: mdansi.StylePrimitive{Color: hexColor(palette.Peach)}},
		CodeBlock:      mdansi.StyleCodeBlock{StyleBlock: mdansi.StyleBlock{StylePrimitive: mdansi.StylePrimitive{Color: hexColor(palette.Peach)}, Margin: new(uint(codeBlockMargin))}},
		Table:          mdansi.StyleTable{CenterSeparator: new("┼"), ColumnSeparator: new("│"), RowSeparator: new("─")},
	}
}

func headingStyle(prefix string) mdansi.StyleBlock {
	return mdansi.StyleBlock{StylePrimitive: mdansi.StylePrimitive{Prefix: prefix}}
}

func hexColor(c color.Color) *string {
	if c == nil {
		return nil
	}

	if _, ok := c.(lipgloss.NoColor); ok {
		return nil
	}

	r, g, b, _ := c.RGBA()

	return new(fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8))
}
