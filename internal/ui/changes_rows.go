package ui

import (
	"strconv"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	headerLine     = -1
	minNumberWidth = 3
	noRow          = -1
)

// diffRow is one row of the unified diff: a hunk's header (line headerLine) or one of its lines.
type diffRow struct {
	hunk int
	line int
}

// splitPair is one row of the side-by-side diff: unified row indexes for each side, noRow where a side is
// empty. Removed and added runs pair up line by line; headers and context lines fill both sides.
type splitPair struct {
	left  int
	right int
}

func fileRows(file forge.ChangedFile) []diffRow {
	var rows []diffRow

	for h, hunk := range file.Hunks {
		rows = append(rows, diffRow{hunk: h, line: headerLine})

		for l := range hunk.Lines {
			rows = append(rows, diffRow{hunk: h, line: l})
		}
	}

	return rows
}

func (r diffRow) isHeader() bool {
	return r.line == headerLine
}

func rowLine(file forge.ChangedFile, row diffRow) forge.DiffLine {
	if row.isHeader() {
		return forge.DiffLine{}
	}

	return file.Hunks[row.hunk].Lines[row.line]
}

func splitPairs(file forge.ChangedFile, rows []diffRow) []splitPair {
	var pairs []splitPair
	var removed, added []int

	flush := func() {
		for i := range max(len(removed), len(added)) {
			pair := splitPair{left: noRow, right: noRow}

			if i < len(removed) {
				pair.left = removed[i]
			}

			if i < len(added) {
				pair.right = added[i]
			}

			pairs = append(pairs, pair)
		}

		removed, added = nil, nil
	}

	for index, row := range rows {
		switch rowLine(file, row).Kind {
		case forge.LineRemoved:
			removed = append(removed, index)
		case forge.LineAdded:
			added = append(added, index)
		default:
			flush()
			pairs = append(pairs, splitPair{left: index, right: index})
		}
	}

	flush()

	return pairs
}

func pairOf(pairs []splitPair, row int) int {
	for i, pair := range pairs {
		if pair.left == row || pair.right == row {
			return i
		}
	}

	return 0
}

// cursorRow is the unified row a side-by-side row stands for: its new side when it has one.
func (p splitPair) cursorRow() int {
	if p.right != noRow {
		return p.right
	}

	return p.left
}

func numberWidth(file forge.ChangedFile) int {
	widest := 0

	for _, hunk := range file.Hunks {
		widest = max(widest, hunk.OldStart+hunk.OldLines, hunk.NewStart+hunk.NewLines)

		for _, line := range hunk.Lines {
			widest = max(widest, line.OldNo, line.NewNo)
		}
	}

	return max(len(strconv.Itoa(widest)), minNumberWidth)
}

func lineNumber(number int) string {
	if number <= 0 {
		return ""
	}

	return strconv.Itoa(number)
}

func nextHeader(rows []diffRow, cursor int) (int, bool) {
	for i := cursor + 1; i < len(rows); i++ {
		if rows[i].isHeader() {
			return i, true
		}
	}

	return 0, false
}

func previousHeader(rows []diffRow, cursor int) (int, bool) {
	for i := min(cursor, len(rows)) - 1; i >= 0; i-- {
		if rows[i].isHeader() {
			return i, true
		}
	}

	return 0, false
}

func lastHeader(rows []diffRow) int {
	index, _ := previousHeader(rows, len(rows))

	return index
}
