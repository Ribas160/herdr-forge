package images

import (
	"html"
	"regexp"
	"slices"
	"strings"
)

// Ref is an image a description or note refers to, as written: the URL is resolved by the provider.
type Ref struct {
	Alt string
	Src string
}

// Segment is either markdown text or one image, in document order.
type Segment struct {
	Text  string
	Image *Ref
}

type match struct {
	start, end int
	ref        Ref
}

var (
	fencePattern     = regexp.MustCompile("^ {0,3}(```|~~~)")
	markdownImage    = regexp.MustCompile(`!\[([^\]\n]*)\]\(\s*(<[^>\n]*>|[^\s()]+)(?:\s+(?:"[^"\n]*"|'[^'\n]*'))?\s*\)`)
	linkedImage      = regexp.MustCompile(`\[\s*(!\[[^\]\n]*\]\([^)\n]*\))\s*\]\([^)\n]*\)`)
	htmlImage        = regexp.MustCompile(`(?i)<img\b[^>\n]*>`)
	htmlAttribute    = regexp.MustCompile(`(?i)\b(src|alt)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	codeSpanBoundary = regexp.MustCompile("`+")
)

// Split cuts markdown around its images: inline `![alt](src)`, a linked image `[![alt](src)](href)` and HTML
// `<img src alt>`. Images inside fenced code blocks and code spans stay text.
func Split(markdown string) []Segment {
	var segments []Segment
	var text strings.Builder
	inFence := ""

	for _, line := range strings.SplitAfter(markdown, "\n") {
		if fence := fencePattern.FindStringSubmatch(line); fence != nil {
			inFence = toggleFence(inFence, fence[1])
		}

		if inFence != "" || fencePattern.MatchString(line) {
			text.WriteString(line)

			continue
		}

		segments = appendLine(segments, &text, line)
	}

	return flushText(segments, &text)
}

func toggleFence(open, marker string) string {
	switch open {
	case "":
		return marker
	case marker:
		return ""
	}

	return open
}

func appendLine(segments []Segment, text *strings.Builder, line string) []Segment {
	last := 0

	for _, m := range findImages(line) {
		text.WriteString(line[last:m.start])
		segments = flushText(segments, text)
		segments = append(segments, Segment{Image: &Ref{Alt: m.ref.Alt, Src: m.ref.Src}})
		last = m.end
	}

	text.WriteString(line[last:])

	return segments
}

func flushText(segments []Segment, text *strings.Builder) []Segment {
	if text.Len() > 0 {
		segments = append(segments, Segment{Text: text.String()})
		text.Reset()
	}

	return segments
}

func findImages(line string) []match {
	code := codeSpans(line)
	var found []match

	for _, loc := range markdownImage.FindAllStringSubmatchIndex(line, -1) {
		found = appendMatch(found, code, markdownMatch(line, loc))
	}

	for _, loc := range htmlImage.FindAllStringIndex(line, -1) {
		found = appendMatch(found, code, htmlMatch(line, loc))
	}

	return widenLinked(line, sortMatches(found))
}

func markdownMatch(line string, loc []int) match {
	src := strings.TrimSuffix(strings.TrimPrefix(line[loc[4]:loc[5]], "<"), ">")

	return match{start: loc[0], end: loc[1], ref: Ref{Alt: strings.TrimSpace(line[loc[2]:loc[3]]), Src: src}}
}

func htmlMatch(line string, loc []int) match {
	ref := Ref{}

	for _, attr := range htmlAttribute.FindAllStringSubmatch(line[loc[0]:loc[1]], -1) {
		value := html.UnescapeString(attr[2] + attr[3] + attr[4])

		if strings.EqualFold(attr[1], "src") {
			ref.Src = value
		} else {
			ref.Alt = strings.TrimSpace(value)
		}
	}

	return match{start: loc[0], end: loc[1], ref: ref}
}

func appendMatch(found []match, code [][2]int, m match) []match {
	if m.ref.Src == "" || insideAny(code, m.start) {
		return found
	}

	for _, other := range found {
		if m.start < other.end && other.start < m.end {
			return found
		}
	}

	return append(found, m)
}

func sortMatches(found []match) []match {
	slices.SortFunc(found, func(a, b match) int {
		return a.start - b.start
	})

	return found
}

// widenLinked lets an image wrapped in a link replace the whole link: the image itself opens on its own.
func widenLinked(line string, found []match) []match {
	for _, loc := range linkedImage.FindAllStringSubmatchIndex(line, -1) {
		for i := range found {
			if found[i].start == loc[2] && found[i].end == loc[3] {
				found[i].start, found[i].end = loc[0], loc[1]
			}
		}
	}

	return found
}

func codeSpans(line string) [][2]int {
	var spans [][2]int
	runs := codeSpanBoundary.FindAllStringIndex(line, -1)

	for i := 0; i < len(runs); i++ {
		closing := closingRun(line, runs, i)

		if closing < 0 {
			continue
		}

		spans = append(spans, [2]int{runs[i][0], runs[closing][1]})
		i = closing
	}

	return spans
}

func closingRun(line string, runs [][]int, open int) int {
	length := runs[open][1] - runs[open][0]

	for j := open + 1; j < len(runs); j++ {
		if runs[j][1]-runs[j][0] == length {
			return j
		}
	}

	return -1
}

func insideAny(spans [][2]int, pos int) bool {
	for _, span := range spans {
		if pos >= span[0] && pos < span[1] {
			return true
		}
	}

	return false
}
