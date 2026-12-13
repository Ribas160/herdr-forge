package forge

import (
	"path"
	"slices"
	"strings"
)

type FileStatus string

const (
	FileModified FileStatus = "modified"
	FileAdded    FileStatus = "added"
	FileDeleted  FileStatus = "deleted"
	FileRenamed  FileStatus = "renamed"
)

type LineKind string

const (
	LineContext LineKind = "context"
	LineAdded   LineKind = "added"
	LineRemoved LineKind = "removed"
)

// MaxChangedFiles is how many changed files a provider loads at most (three pages of 100); a change request
// with more shows a truncation banner and opens the rest in the browser.
const MaxChangedFiles = 300

var imageExtensions = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff"}

// DiffLine is one line of a hunk; OldNo is 0 on an added line, NewNo on a removed one.
type DiffLine struct {
	Kind  LineKind
	OldNo int
	NewNo int
	Text  string
}

type Hunk struct {
	OldStart int
	OldLines int
	NewStart int
	NewLines int
	// Header is the hunk's whole "@@ -a,b +c,d @@ section" line.
	Header string
	Lines  []DiffLine
}

type ChangedFile struct {
	OldPath   string
	NewPath   string
	Status    FileStatus
	Additions int
	Deletions int
	Binary    bool
	// TooLarge means the forge left the diff out; Hunks is then empty.
	TooLarge bool
	Hunks    []Hunk
	// URL is the file on the forge's changes page.
	URL string
	// ImageURL is the new version of an image file, for the image pipeline; "" for anything else.
	ImageURL string
}

type Changes struct {
	Files []ChangedFile
	// Total is the number of changed files the forge counts, 0 when it does not say.
	Total int
	// Truncated means Files stops before the last changed file.
	Truncated bool
	URL       string
}

func (f ChangedFile) Path() string {
	if f.NewPath != "" {
		return f.NewPath
	}

	return f.OldPath
}

// ChangedLines counts the added and removed lines, from the forge's numbers when it sent them.
func (f ChangedFile) ChangedLines() int {
	if f.Additions > 0 || f.Deletions > 0 {
		return f.Additions + f.Deletions
	}

	added, removed := CountLines(f.Hunks)

	return added + removed
}

// Comments counts the user notes of the threads on the file.
func (f ChangedFile) Comments(threads []Thread) int {
	count := 0

	for _, thread := range threads {
		if f.hasPath(thread.File) {
			count += userNoteCount(thread.Notes)
		}
	}

	return count
}

func (f ChangedFile) hasPath(file string) bool {
	return file != "" && (file == f.NewPath || file == f.OldPath)
}

// LineThreads maps hunk lines to the threads on them as hunk/line positions → thread indexes. A thread anchors
// on the line with its number on its side; outdated threads and threads without user notes anchor nowhere.
func (f ChangedFile) LineThreads(threads []Thread) map[LinePosition][]int {
	anchors := map[LinePosition][]int{}

	for index, thread := range threads {
		if thread.Outdated || thread.Line <= 0 || userNoteCount(thread.Notes) == 0 || !f.hasPath(thread.File) {
			continue
		}

		if position, ok := f.find(thread); ok {
			anchors[position] = append(anchors[position], index)
		}
	}

	return anchors
}

type LinePosition struct {
	Hunk int
	Line int
}

func (f ChangedFile) find(thread Thread) (LinePosition, bool) {
	for h, hunk := range f.Hunks {
		index := slices.IndexFunc(hunk.Lines, func(line DiffLine) bool {
			if thread.OldSide {
				return line.Kind != LineAdded && line.OldNo == thread.Line
			}

			return line.Kind != LineRemoved && line.NewNo == thread.Line
		})

		if index >= 0 {
			return LinePosition{Hunk: h, Line: index}, true
		}
	}

	return LinePosition{}, false
}

func userNoteCount(notes []Note) int {
	count := 0

	for _, note := range notes {
		if !note.System {
			count++
		}
	}

	return count
}

func IsImagePath(file string) bool {
	return slices.Contains(imageExtensions, strings.ToLower(path.Ext(file)))
}

// CountLines counts the added and removed lines of hunks.
func CountLines(hunks []Hunk) (int, int) {
	added, removed := 0, 0

	for _, hunk := range hunks {
		for _, line := range hunk.Lines {
			switch line.Kind {
			case LineAdded:
				added++
			case LineRemoved:
				removed++
			}
		}
	}

	return added, removed
}
