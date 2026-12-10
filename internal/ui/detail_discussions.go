package ui

import (
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	threadPadding     = 1
	replyIndent       = 4
	discussionsHeader = 2
	discussionsFooter = 2
)

type shownThread struct {
	index      int
	thread     forge.Thread
	notes      []forge.Note
	systemOnly bool
}

type threadLine struct {
	indent   int
	segments []segment
	image    *noteImage
}

// noteImage is one line of an image block in a note: a picture row, or the caption when caption is set.
type noteImage struct {
	ref        imageRef
	row        int
	cols, rows int
	caption    bool
	width      int
}

type footerCounts struct {
	linesAbove int
	linesBelow int
	threads    int
}

type threadCounts struct {
	total       int
	open        int
	resolved    int
	systemNotes int
}

func visibleThreads(threads []forge.Thread, showSystem bool) []shownThread {
	var shown []shownThread

	for i, thread := range threads {
		notes := thread.Notes

		if !showSystem {
			notes = userNotes(notes)
		}

		if len(notes) == 0 {
			continue
		}

		shown = append(shown, shownThread{index: i, thread: thread, notes: notes, systemOnly: len(userNotes(notes)) == 0})
	}

	return shown
}

func userNotes(notes []forge.Note) []forge.Note {
	var kept []forge.Note

	for _, note := range notes {
		if !note.System {
			kept = append(kept, note)
		}
	}

	return kept
}

func countThreads(threads []forge.Thread) threadCounts {
	var counts threadCounts

	for _, thread := range threads {
		users := len(userNotes(thread.Notes))
		counts.systemNotes += len(thread.Notes) - users

		if users == 0 {
			continue
		}

		counts.total++

		switch {
		case thread.Resolvable && thread.Resolved:
			counts.resolved++
		case thread.Resolvable:
			counts.open++
		}
	}

	return counts
}

func (m *Model) shownThreads() []shownThread {
	return visibleThreads(m.detail.data.Threads, m.detail.threads.showSystem)
}

func (m *Model) handleDiscussionsKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.threadUp):
		m.moveThread(-1)
	case key.Matches(msg, m.keys.threadDown):
		m.moveThread(1)
	case key.Matches(msg, m.keys.systemNotes):
		m.toggleSystemNotes()
	case key.Matches(msg, m.keys.threadOpen):
		return m.openSelectedThread()
	case key.Matches(msg, m.keys.openImage):
		ref, ok := m.selectedThreadImage()

		if !ok {
			return m.noImageHere()
		}

		return m.openImage(ref)
	}

	return nil
}

func (m *Model) moveThread(delta int) {
	if m.scrollSelectedThread(delta) {
		return
	}

	d := m.detail
	cursor := max(min(d.threads.cursor+delta, len(m.shownThreads())-1), 0)

	if cursor == d.threads.cursor {
		return
	}

	d.threads.cursor = cursor
	d.threads.scroll = 0

	if delta < 0 {
		d.threads.scroll = m.maxThreadScroll(m.threadArea())
	}

	m.scrollThreads()
}

func (m *Model) scrollSelectedThread(delta int) bool {
	d := m.detail
	next := d.threads.scroll + delta

	if next < 0 || next > m.maxThreadScroll(m.threadArea()) {
		return false
	}

	d.threads.scroll = next

	return true
}

func (m *Model) maxThreadScroll(area int) int {
	shown := m.shownThreads()
	cursor := m.detail.threads.cursor

	if cursor >= len(shown) {
		return 0
	}

	height := len(m.threadLines(shown[cursor], m.threadWidth()))

	if height <= m.threadRoom(area, len(shown)) {
		return 0
	}

	return height - clippedThreadRows(area)
}

func (m *Model) threadArea() int {
	return m.detailBodyHeight() - discussionsHeader
}

func (m *Model) threadRoom(area, count int) int {
	if m.detail.threads.cursor == count-1 && !m.detail.data.ThreadsTruncated {
		return area
	}

	return area - discussionsFooter
}

func clippedThreadRows(area int) int {
	return max(area-discussionsFooter, 1)
}

func (m *Model) toggleSystemNotes() {
	d := m.detail
	selected := -1

	if shown := m.shownThreads(); d.threads.cursor < len(shown) {
		selected = shown[d.threads.cursor].index
	}

	d.threads.showSystem = !d.threads.showSystem
	d.threads.cursor = cursorForThread(m.shownThreads(), selected)
	d.threads.offset = 0
	d.threads.scroll = 0
	m.scrollThreads()
}

func cursorForThread(shown []shownThread, index int) int {
	for i, thread := range shown {
		if thread.index >= index {
			return i
		}
	}

	return max(len(shown)-1, 0)
}

func (m *Model) openSelectedThread() tea.Cmd {
	shown := m.shownThreads()

	if m.detail.threads.cursor >= len(shown) {
		return nil
	}

	return m.openInBrowser(shown[m.detail.threads.cursor].thread.URL)
}

func (m *Model) clampThreads() {
	d := m.detail
	d.threads.cursor = max(min(d.threads.cursor, len(m.shownThreads())-1), 0)
	d.threads.offset = min(d.threads.offset, d.threads.cursor)
}

func (m *Model) scrollThreads() {
	d := m.detail
	heights := m.threadHeights(m.shownThreads())
	area := m.threadArea()
	d.threads.offset = min(d.threads.offset, d.threads.cursor)
	d.threads.scroll = min(d.threads.scroll, m.maxThreadScroll(area))

	for d.threads.offset < d.threads.cursor && m.threadWindowEnd(heights, area) <= d.threads.cursor {
		d.threads.offset++
	}
}

func (m *Model) threadHeights(shown []shownThread) []int {
	heights := make([]int, 0, len(shown))

	for _, thread := range shown {
		heights = append(heights, len(m.threadLines(thread, m.threadWidth())))
	}

	return heights
}

func (m *Model) threadWindowEnd(heights []int, area int) int {
	end := threadWindow(heights, m.detail.threads.offset, area)

	if end < len(heights) || m.detail.data.ThreadsTruncated {
		end = threadWindow(heights, m.detail.threads.offset, area-discussionsFooter)
	}

	return end
}

func threadWindow(heights []int, offset, room int) int {
	end, used := offset, 0

	for end < len(heights) {
		need := heights[end]

		if end > offset {
			need++
		}

		if used+need > room && end > offset {
			break
		}

		used += need
		end++
	}

	return end
}

func (m *Model) threadWidth() int {
	return max(m.width-2*threadPadding, 1)
}

func (m *Model) renderDiscussions(height int) string {
	d := m.detail
	lines := []string{m.discussionSummary()}
	shown := m.shownThreads()

	if len(shown) == 0 {
		return strings.Join(append(lines, m.discussionsFooter(footerCounts{})...), "\n")
	}

	lines = append(lines, "")
	area := height - discussionsHeader

	if d.threads.offset == d.threads.cursor && m.maxThreadScroll(area) > 0 {
		return strings.Join(append(lines, m.renderClippedThread(shown, area)...), "\n")
	}

	end := m.threadWindowEnd(m.threadHeights(shown), area)

	for i := d.threads.offset; i < end; i++ {
		if i > d.threads.offset {
			lines = append(lines, "")
		}

		lines = append(lines, m.renderThread(shown[i], i == d.threads.cursor)...)
	}

	return strings.Join(append(lines, m.discussionsFooter(footerCounts{threads: len(shown) - end})...), "\n")
}

func (m *Model) renderClippedThread(shown []shownThread, area int) []string {
	cursor := m.detail.threads.cursor
	start, rows := m.clippedWindow(shown[cursor], area)
	content := m.renderThreadWindow(shown[cursor], true, start, rows)
	end := min(start+rows, len(content))
	counts := footerCounts{linesAbove: start, linesBelow: len(content) - end, threads: len(shown) - cursor - 1}

	return append(content[start:end], m.discussionsFooter(counts)...)
}

func (m *Model) clippedWindow(thread shownThread, area int) (int, int) {
	rows := clippedThreadRows(area)
	height := len(m.threadLines(thread, m.threadWidth()))

	return min(m.detail.threads.scroll, max(height-rows, 0)), rows
}

// selectedThreadWindow is the part of the selected thread on screen: all of it unless it is clipped.
func (m *Model) selectedThreadWindow(shown []shownThread) (int, int) {
	area := m.threadArea()

	if m.detail.threads.offset == m.detail.threads.cursor && m.maxThreadScroll(area) > 0 {
		return m.clippedWindow(shown[m.detail.threads.cursor], area)
	}

	return 0, len(m.threadLines(shown[m.detail.threads.cursor], m.threadWidth()))
}

func (m *Model) selectedThreadImage() (imageRef, bool) {
	shown := m.shownThreads()

	if m.detail.threads.cursor >= len(shown) {
		return imageRef{}, false
	}

	lines := m.threadLines(shown[m.detail.threads.cursor], m.threadWidth())
	top, height := m.selectedThreadWindow(shown)
	marked := markedCaption(lines, top, height)

	if marked < 0 {
		return imageRef{}, false
	}

	return lines[marked].image.ref, true
}

func (m *Model) selectedThreadHasImages() bool {
	shown := m.shownThreads()

	if m.detail.threads.cursor >= len(shown) {
		return false
	}

	return slices.ContainsFunc(m.threadLines(shown[m.detail.threads.cursor], m.threadWidth()), func(line threadLine) bool {
		return line.image != nil
	})
}

// markedCaption is the caption line of the first image block with a line between top and top+height.
func markedCaption(lines []threadLine, top, height int) int {
	start := -1

	for i, line := range lines {
		if line.image == nil {
			start = -1

			continue
		}

		if start < 0 {
			start = i
		}

		if !line.image.caption {
			continue
		}

		if start < top+height && i >= top {
			return i
		}

		start = -1
	}

	return -1
}

func (m *Model) discussionSummary() string {
	counts := countThreads(m.detail.data.Threads)
	parts := []string{m.styles.dim.Render("No threads")}

	if counts.total > 0 {
		parts = []string{m.styles.dim.Render(forge.CountPhrase(counts.total, "thread", "threads"))}
	}

	if counts.open > 0 {
		parts = append(parts, m.styles.yellow.Render(strconv.Itoa(counts.open)+" open"))
	}

	if counts.resolved > 0 {
		parts = append(parts, m.styles.dim.Render(strconv.Itoa(counts.resolved)+" resolved"))
	}

	if counts.systemNotes > 0 {
		parts = append(parts, m.styles.dim.Render(m.systemNotesText(counts.systemNotes)))
	}

	return strings.Join(parts, m.styles.dim.Render(" · "))
}

func (m *Model) systemNotesText(count int) string {
	notes := forge.CountPhrase(count, "system note", "system notes")

	key := keyText(m.keys.systemNotes)

	if m.detail.threads.showSystem {
		return notes + " shown (" + key + " hides them)"
	}

	return notes + " hidden (" + key + " shows them)"
}

func (m *Model) discussionsFooter(counts footerCounts) []string {
	parts := moreLinesParts(counts.linesAbove, counts.linesBelow)

	if counts.threads > 0 {
		parts = append(parts, "↓ "+forge.CountPhrase(counts.threads, "more thread", "more threads"))
	}

	if m.detail.data.ThreadsTruncated {
		parts = append(parts, "more in browser")
	}

	if len(parts) == 0 {
		return nil
	}

	pad := strings.Repeat(" ", threadPadding)

	return []string{"", pad + m.styles.dim.Render(strings.Join(parts, " · "))}
}

func (m *Model) renderThread(thread shownThread, selected bool) []string {
	return m.renderThreadWindow(thread, selected, 0, math.MaxInt)
}

// renderThreadWindow paints a thread; in the selected one, the first image with a line between top and
// top+height gets the open-image mark.
func (m *Model) renderThreadWindow(thread shownThread, selected bool, top, height int) []string {
	p := painter{background: m.styles.palette.Selection, selected: selected}
	content := m.threadLines(thread, m.threadWidth())
	lines := make([]string, 0, len(content))
	marked := -1

	if selected {
		marked = markedCaption(content, top, height)
	}

	for i, line := range content {
		lines = append(lines, m.paintThreadLine(line, p, i == marked))
	}

	return lines
}

func (m *Model) paintThreadLine(line threadLine, p painter, marked bool) string {
	text := p.gap(strings.Repeat(" ", threadPadding+line.indent))
	used := line.indent

	if line.image != nil && !line.image.caption {
		text += m.noteImageRow(*line.image, p)
		used += line.image.cols
	} else {
		for _, part := range m.lineSegments(line, marked) {
			text += p.paint(part.style, part.text)
			used += lipgloss.Width(part.text)
		}
	}

	return text + p.gap(strings.Repeat(" ", max(m.threadWidth()-used, 0)+threadPadding))
}

func (m *Model) lineSegments(line threadLine, marked bool) []segment {
	if line.image == nil {
		return line.segments
	}

	status, _, err := m.imageStatus(line.image.ref)

	return m.imageCaption(line.image.ref, status, err, line.image.width, marked)
}

func (m *Model) noteImageRow(image noteImage, p painter) string {
	status, picture, _ := m.imageStatus(image.ref)

	if status != imageLoaded {
		return p.gap(strings.Repeat(" ", image.cols))
	}

	var bg color.Color

	if p.selected {
		bg = p.background
	}

	return m.pictureLines(image.ref.source.URL, picture, image.cols, image.rows, bg)[image.row]
}

func (m *Model) threadLines(thread shownThread, width int) []threadLine {
	lines := []threadLine{m.threadHeading(thread, width)}

	for i, note := range thread.notes {
		indent := 0
		prefix := ""

		if i > 0 {
			indent = replyIndent
			prefix = "↳ "
		}

		lines = append(lines, threadLine{indent: indent, segments: []segment{{style: m.styles.dim, text: prefix + m.noteByline(note)}}})
		lines = append(lines, m.noteBody(note, indent, width)...)
	}

	return lines
}

func (m *Model) threadHeading(thread shownThread, width int) threadLine {
	status := m.styles.threadStatusLabel(thread)
	separator := " · "
	room := max(width-lipgloss.Width(status.text+separator), 0)
	location := segment{style: m.styles.text, text: "general"}

	if thread.thread.File != "" {
		location = segment{style: m.styles.accent, text: ansi.Truncate(threadLocation(thread.thread), room, ellipsis)}
	}

	return threadLine{segments: []segment{{style: status.style, text: status.text}, {style: m.styles.text, text: separator}, location}}
}

func threadLocation(thread forge.Thread) string {
	if thread.Line > 0 {
		return thread.File + ":" + strconv.Itoa(thread.Line)
	}

	return thread.File
}

func (m *Model) noteByline(note forge.Note) string {
	author := "unknown user"

	if note.Author.Username != "" {
		author = "@" + note.Author.Username
	}

	if note.CreatedAt.IsZero() {
		return author
	}

	return author + " · " + shortAge(m.now().Sub(note.CreatedAt)) + " ago"
}

func (m *Model) noteBody(note forge.Note, indent, width int) []threadLine {
	style := m.styles.text

	if note.System {
		style = m.styles.dim
	}

	var lines []threadLine

	for _, part := range m.docParts(note.Body) {
		if part.image != nil {
			lines = append(lines, m.noteImageLines(*part.image, indent)...)

			continue
		}

		for _, text := range wrapBody(part.text, max(width-indent, 1)) {
			lines = append(lines, threadLine{indent: indent, segments: m.codeSegments(ansi.Truncate(text, width-indent, ellipsis), style)})
		}
	}

	return lines
}

func (m *Model) noteImageLines(ref imageRef, indent int) []threadLine {
	maxCols, maxRows := m.noteImageArea()
	status, picture, _ := m.imageStatus(ref)
	var lines []threadLine

	if status == imageLoaded {
		cols, rows := m.imageBox(picture, maxCols, maxRows)

		for row := range rows {
			lines = append(lines, threadLine{indent: indent, image: &noteImage{ref: ref, row: row, cols: cols, rows: rows}})
		}
	}

	caption := &noteImage{ref: ref, caption: true, width: max(m.threadWidth()-indent, 1)}

	return append(lines, threadLine{indent: indent, image: caption})
}

// noteImageArea is the same for every note, replies included, so one upload serves a picture wherever it is.
func (m *Model) noteImageArea() (int, int) {
	cols := min(max(m.threadWidth()-replyIndent, 1), noteImageCols)

	return cols, min(noteImageRows, max(clippedThreadRows(m.threadArea())-1, 1))
}

func (m *Model) codeSegments(text string, style lipgloss.Style) []segment {
	parts := strings.Split(text, "`")

	if len(parts)%2 == 0 {
		return []segment{{style: style, text: text}}
	}

	segments := make([]segment, 0, len(parts))

	for i, part := range parts {
		if i%2 == 1 {
			segments = append(segments, segment{style: m.styles.peach, text: part})

			continue
		}

		segments = append(segments, segment{style: style, text: part})
	}

	return segments
}

func wrapBody(body string, width int) []string {
	var lines []string

	for _, paragraph := range strings.Split(strings.TrimSpace(body), "\n") {
		wrapped := wrapWords(paragraph, width)

		if len(wrapped) == 0 && (len(lines) == 0 || lines[len(lines)-1] == "") {
			continue
		}

		if len(wrapped) == 0 {
			wrapped = []string{""}
		}

		lines = append(lines, wrapped...)
	}

	return lines
}
