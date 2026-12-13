package forge

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxLineRunes cuts very long lines (minified files) so one line cannot cost a frame thousands of cells.
const MaxLineRunes = 1000

const cutMark = "…"

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// ParseDiff reads the hunks of one file's unified diff (git's format, with or without the ---/+++ lines).
// Lines outside a hunk, "\ No newline at end of file" and lines past a hunk's counts are skipped, so a
// truncated or odd diff still gives what it has; a hunk whose counts promise more keeps what is there.
func ParseDiff(text string) []Hunk {
	var hunks []Hunk
	var current *Hunk
	oldNo, newNo, oldLeft, newLeft := 0, 0, 0, 0

	for _, raw := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		line := strings.TrimSuffix(raw, "\r")

		if hunk, ok := parseHunkHeader(line); ok {
			hunks = append(hunks, hunk)
			current = &hunks[len(hunks)-1]
			oldNo, newNo, oldLeft, newLeft = hunk.OldStart, hunk.NewStart, hunk.OldLines, hunk.NewLines

			continue
		}

		if current == nil || (oldLeft <= 0 && newLeft <= 0) {
			continue
		}

		kind, body, ok := lineKind(line)

		if !ok {
			continue
		}

		diffLine := DiffLine{Kind: kind, Text: cutLine(body)}

		if kind != LineAdded {
			diffLine.OldNo = oldNo
			oldNo++
			oldLeft--
		}

		if kind != LineRemoved {
			diffLine.NewNo = newNo
			newNo++
			newLeft--
		}

		current.Lines = append(current.Lines, diffLine)
	}

	return hunks
}

func parseHunkHeader(line string) (Hunk, bool) {
	parts := hunkHeader.FindStringSubmatch(line)

	if parts == nil {
		return Hunk{}, false
	}

	return Hunk{
		OldStart: atoi(parts[1], 0),
		OldLines: atoi(parts[2], 1),
		NewStart: atoi(parts[3], 0),
		NewLines: atoi(parts[4], 1),
		Header:   cutLine(line),
	}, true
}

// lineKind reads a line's prefix; an empty line is a context line whose space an editor or a forge trimmed.
func lineKind(line string) (LineKind, string, bool) {
	if line == "" {
		return LineContext, "", true
	}

	switch line[0] {
	case ' ':
		return LineContext, line[1:], true
	case '+':
		return LineAdded, line[1:], true
	case '-':
		return LineRemoved, line[1:], true
	}

	return "", "", false
}

func atoi(text string, fallback int) int {
	if text == "" {
		return fallback
	}

	value, err := strconv.Atoi(text)

	if err != nil {
		return fallback
	}

	return value
}

func cutLine(text string) string {
	if utf8.RuneCountInString(text) <= MaxLineRunes {
		return text
	}

	runes := []rune(text)

	return string(runes[:MaxLineRunes]) + cutMark
}
