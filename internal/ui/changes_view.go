package ui

import (
	"fmt"
	"image/color"
	"path"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	minFileListWidth = 16
	maxFileListWidth = 48
	fileListGap      = " │ "
	signWidth        = 2
	maxThreadBox     = 84
	minThreadBox     = 24
	binaryImageRows  = 20
	threadBoxChrome  = 4
	removedSign      = "− "
	addedSign        = "+ "
	openThreadMark   = "▾"
	closedThreadMark = "▸"
)

type changesLayout struct {
	listWidth int
	diffWidth int
	banner    bool
	note      string
	rows      int
	content   int
}

func (m *Model) changesLayout(height int) changesLayout {
	d := m.detail
	layout := changesLayout{diffWidth: m.width, rows: height}

	if m.truncationShown() {
		layout.banner = true
		layout.rows--
	}

	if !d.diff.hideFiles && !d.diff.split {
		layout.listWidth = min(max(m.width*3/10, minFileListWidth), maxFileListWidth, m.width/2)
		layout.diffWidth = max(m.width-layout.listWidth-lipgloss.Width(fileListGap), 1)
	}

	file, _ := m.currentFile()
	layout.note = m.fileNote(file)
	layout.content = layout.rows - 1

	if layout.note != "" {
		layout.content--
	}

	return layout
}

func (m *Model) truncationShown() bool {
	changes := m.detail.changes
	total := max(changes.Total, m.detail.change().Files)

	return changes.Truncated && (total == 0 || total > len(changes.Files))
}

func (m *Model) renderChanges(height int) string {
	d := m.detail

	switch {
	case d.changes == nil && d.changesErr != nil:
		return m.renderChangesError(height)
	case d.changes == nil:
		return m.renderChangesLoading()
	case len(d.changes.Files) == 0:
		return m.styles.dim.Render("No changed files")
	}

	layout := m.changesLayout(height)
	var lines []string

	if layout.banner {
		lines = append(lines, m.truncationBanner())
	}

	pane := m.renderDiffPane(layout)

	if layout.listWidth == 0 {
		return strings.Join(append(lines, pane...), "\n")
	}

	list := m.renderFileList(layout)
	divider := m.styles.divider.Render(strings.TrimSpace(fileListGap))

	for i := range layout.rows {
		lines = append(lines, fitText(list[i], layout.listWidth)+" "+divider+" "+pane[i])
	}

	return strings.Join(lines, "\n")
}

func (m *Model) renderChangesLoading() string {
	text := " Loading changes · " + m.detail.ref.String(m.terms)

	if files := m.detail.change().Files; files > 0 {
		text += " · " + forge.CountPhrase(files, "file", "files")
	}

	lines := []string{m.styles.accent.Render(m.spinner.View()) + m.styles.subtext.Render(text), ""}

	return strings.Join(append(lines, m.skeletonRows()...), "\n")
}

func (m *Model) renderChangesError(height int) string {
	lines := []string{m.styles.errText.Bold(true).Render("Can't load changes for " + m.detail.ref.String(m.terms))}

	for _, line := range wrapWords(sentence(m.detail.changesErr), m.errorTextWidth()) {
		lines = append(lines, m.styles.text.Render(line))
	}

	lines = append(lines,
		m.styles.dim.Render("The Overview, Discussions and "+m.terms.PipelineNoun+" sections still work."),
		m.styles.accent.Render(keyText(m.keys.retry)+" retry · "+keyText(m.keys.browser)+" open in "+m.terms.Name+" · "+plainHints(m.keys.back)),
	)

	return lipgloss.Place(m.width, height, lipgloss.Center, lipgloss.Center, m.styles.errorBox.Render(strings.Join(lines, "\n")))
}

func (m *Model) truncationBanner() string {
	changes := m.detail.changes
	shown := len(changes.Files)
	total := max(changes.Total, m.detail.change().Files)
	text := fmt.Sprintf("%s returned the first %d changed files.", m.terms.Name, shown)

	if total > shown {
		text = fmt.Sprintf("%s returned the first %d of %d changed files.", m.terms.Name, shown, total)
	}

	p := painter{background: m.styles.warnBg, selected: true}
	left := " " + text
	right := keyText(m.keys.browser) + " opens the full diff in " + m.terms.Name + " "
	gap := max(m.width-lipgloss.Width(left)-lipgloss.Width(right), 1)

	return fitText(p.paint(m.styles.yellow, left)+p.gap(strings.Repeat(" ", gap))+p.paint(m.styles.text, right), m.width)
}

func (m *Model) changeTotals() (int, int) {
	change := m.detail.change()

	if change.Additions > 0 || change.Deletions > 0 || m.detail.changes == nil {
		return change.Additions, change.Deletions
	}

	added, removed := 0, 0

	for _, file := range m.detail.changes.Files {
		added += file.Additions
		removed += file.Deletions
	}

	return added, removed
}

func (m *Model) countsText(added, removed int) string {
	return m.styles.green.Render("+"+strconv.Itoa(added)) + " " + m.styles.errText.Render("−"+strconv.Itoa(removed))
}

func (m *Model) renderFileList(layout changesLayout) []string {
	d := m.detail
	files := d.changes.Files
	added, removed := m.changeTotals()
	title := m.styles.dim.Bold(true).Render("FILES " + strconv.Itoa(len(files)))
	counts := m.countsText(added, removed)
	gap := max(layout.listWidth-lipgloss.Width(title)-lipgloss.Width(counts), 1)
	lines := []string{title + strings.Repeat(" ", gap) + counts}
	visible := layout.rows - 1

	for i := d.diff.listOffset; i < min(d.diff.listOffset+visible, len(files)); i++ {
		lines = append(lines, m.fileListRow(files[i], i == d.diff.file, layout.listWidth))
	}

	return fitLines(lines, layout.rows)
}

func (m *Model) fileListRow(file forge.ChangedFile, selected bool, width int) string {
	p := painter{background: m.styles.palette.Selection, selected: selected}
	kind := m.fileKind(file.Status)
	right := m.fileListCounts(file, p)
	room := max(width-lipgloss.Width(kind.text)-1-lipgloss.Width(ansi.Strip(right))-1, 1)
	dir, name := splitPath(fitTail(file.Path(), room))
	nameStyle := m.styles.text

	if selected {
		nameStyle = m.styles.accent.Bold(true)
	}

	used := lipgloss.Width(kind.text) + 1 + lipgloss.Width(dir+name) + lipgloss.Width(ansi.Strip(right))
	fill := strings.Repeat(" ", max(width-used, 1))

	return p.paint(kind.style.Bold(true), kind.text) + p.gap(" ") + p.paint(m.styles.dim, dir) + p.paint(nameStyle, name) + p.gap(fill) + right
}

func (m *Model) fileListCounts(file forge.ChangedFile, p painter) string {
	var parts []string

	if comments := m.fileComments(file); comments > 0 {
		parts = append(parts, p.paint(m.styles.yellow, commentsGlyph+strconv.Itoa(comments)))
	}

	switch {
	case file.Binary:
		parts = append(parts, p.paint(m.styles.dim, "bin"))
	default:
		if file.Additions > 0 {
			parts = append(parts, p.paint(m.styles.green, "+"+strconv.Itoa(file.Additions)))
		}

		if file.Deletions > 0 {
			parts = append(parts, p.paint(m.styles.errText, "−"+strconv.Itoa(file.Deletions)))
		}
	}

	return strings.Join(parts, p.gap(" "))
}

func (m *Model) fileComments(file forge.ChangedFile) int {
	if m.detail.data == nil {
		return 0
	}

	return file.Comments(m.detail.data.Threads)
}

func splitPath(text string) (string, string) {
	index := strings.LastIndex(text, "/")

	return text[:index+1], text[index+1:]
}

func (m *Model) fileKind(status forge.FileStatus) label {
	switch status {
	case forge.FileAdded:
		return label{text: "A", style: m.styles.green}
	case forge.FileDeleted:
		return label{text: "D", style: m.styles.errText}
	case forge.FileRenamed:
		return label{text: "R", style: m.styles.accent}
	}

	return label{text: "M", style: m.styles.yellow}
}

func (m *Model) fileNote(file forge.ChangedFile) string {
	view := m.fileView(file)

	switch {
	case file.Status == forge.FileRenamed && file.OldPath != file.NewPath:
		return "renamed from " + file.OldPath
	case view != viewDiff:
		return ""
	case file.Status == forge.FileAdded:
		return "new file · " + forge.CountPhrase(file.Additions, "line", "lines")
	case file.Status == forge.FileDeleted:
		return "deleted file · " + forge.CountPhrase(file.Deletions, "line", "lines")
	}

	return ""
}

func (m *Model) renderDiffPane(layout changesLayout) []string {
	file, _ := m.currentFile()
	lines := []string{m.fileBar(file, layout.diffWidth)}

	if layout.note != "" {
		lines = append(lines, fitText(" "+m.styles.accent.Render(layout.note), layout.diffWidth))
	}

	var content []string

	switch m.fileView(file) {
	case viewBinary:
		content = m.binaryLines(file, layout.diffWidth, layout.content)
	case viewLarge:
		content = m.largeLines(file)
	case viewNoContent:
		content = []string{"", " " + m.styles.dim.Render("No changes to the file's content")}
	default:
		content = m.diffLines(file, layout.diffWidth, layout.content)
	}

	for _, line := range fitLines(content, layout.content) {
		lines = append(lines, fitText(line, layout.diffWidth))
	}

	return lines
}

func (m *Model) fileBar(file forge.ChangedFile, width int) string {
	p := painter{background: m.styles.diffBar, selected: true}
	kind := m.fileKind(file.Status)
	position := strconv.Itoa(m.detail.diff.file+1) + "/" + strconv.Itoa(len(m.detail.changes.Files))
	var counts []string

	if !file.Binary {
		if file.Additions > 0 {
			counts = append(counts, p.paint(m.styles.green, "+"+strconv.Itoa(file.Additions)))
		}

		if file.Deletions > 0 {
			counts = append(counts, p.paint(m.styles.errText, "−"+strconv.Itoa(file.Deletions)))
		}
	}

	right := strings.Join(counts, p.gap(" "))

	if right != "" {
		right += p.gap("  ")
	}

	right += p.paint(m.styles.dim, position) + p.gap(" ")
	room := max(width-lipgloss.Width(ansi.Strip(right))-lipgloss.Width(kind.text)-4, 1)
	name := fitTail(file.Path(), room)
	fill := strings.Repeat(" ", max(width-lipgloss.Width(kind.text)-3-lipgloss.Width(name)-lipgloss.Width(ansi.Strip(right)), 1))

	return fitText(p.gap(" ")+p.paint(kind.style.Bold(true), kind.text)+p.gap("  ")+p.paint(m.styles.text.Bold(true), name)+p.gap(fill)+right, width)
}

func (m *Model) largeLines(file forge.ChangedFile) []string {
	title := "Large diff not shown"

	if changed := file.ChangedLines(); changed > 0 {
		title += " · " + groupDigits(changed) + " changed lines"
	}

	opens := keyText(m.keys.browser) + " opens the file in " + m.terms.Name
	reason := "Large files are collapsed so the list stays fast."
	action := keyText(m.keys.loadDiff) + " loads it here · " + opens

	if len(file.Hunks) == 0 {
		reason = m.terms.Name + " sent no diff for this file because it is too large."
		action = opens
	}

	return []string{"", " " + m.styles.yellow.Render(title), " " + m.styles.dim.Render(reason), " " + m.styles.accent.Render(action)}
}

func groupDigits(value int) string {
	text := strconv.Itoa(value)

	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}

	return text
}

func (m *Model) binaryLines(file forge.ChangedFile, width, height int) []string {
	info := "Binary file " + string(file.Status)
	opens := keyText(m.keys.browser) + " opens the file in " + m.terms.Name

	if file.ImageURL == "" {
		return []string{"", " " + m.styles.dim.Render(info), "", " " + m.styles.accent.Render(opens)}
	}

	ref := m.fileImage(file)
	status, picture, err := m.imageStatus(ref)

	if status == imageLoaded {
		info += fmt.Sprintf(" · %s · %d×%d · %s", strings.ToUpper(picture.Format), picture.Width, picture.Height, formatBytes(len(picture.Data)))
	}

	lines := []string{"", " " + m.styles.dim.Render(info), ""}
	cols, rows := m.binaryImageArea(width, height)

	if status == imageLoaded {
		boxCols, boxRows := m.imageBox(picture, cols, rows)

		for _, row := range m.pictureLines(ref.source.URL, picture, boxCols, boxRows, nil) {
			lines = append(lines, " "+row)
		}
	}

	caption := m.renderSegments(m.imageCaption(ref, status, err, max(width-lipgloss.Width(opens)-4, 1), true))

	return append(lines, " "+caption+m.styles.dim.Render(" · "+opens))
}

// binaryImageArea leaves room for the info line, the blank lines and the caption.
func (m *Model) binaryImageArea(width, height int) (int, int) {
	return min(max(width-1, 1), noteImageCols), max(min(binaryImageRows, height-4), 1)
}

func formatBytes(size int) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%d KB", (size+1<<9)>>10)
	}

	return strconv.Itoa(size) + " B"
}

func (m *Model) diffLines(file forge.ChangedFile, width, height int) []string {
	rows := fileRows(file)

	if m.detail.diff.split {
		return m.splitLines(file, rows, width, height)
	}

	return m.unifiedLines(file, rows, width, height)
}

func (m *Model) unifiedLines(file forge.ChangedFile, rows []diffRow, width, height int) []string {
	d := m.detail
	numbers := numberWidth(file)
	var box []string

	if d.diff.threadOpen {
		box = m.threadBox(m.rowThreads(rows, d.diff.threadRow), numbers, width)
	}

	lines := make([]string, 0, height)
	position := 0

	for index, row := range rows {
		if len(lines) >= height {
			break
		}

		if position >= d.diff.offset {
			lines = append(lines, m.unifiedRow(file, rows, index, row, numbers, width))
		}

		position++

		if index != d.diff.threadRow || len(box) == 0 {
			continue
		}

		for _, line := range box {
			if position >= d.diff.offset && len(lines) < height {
				lines = append(lines, line)
			}

			position++
		}
	}

	return lines
}

func (m *Model) rowBackground(kind forge.LineKind, header, selected bool) color.Color {
	switch {
	case selected:
		return m.styles.palette.Selection
	case header:
		return m.styles.diffHunk
	case kind == forge.LineAdded:
		return m.styles.diffAdd
	case kind == forge.LineRemoved:
		return m.styles.diffDel
	}

	return nil
}

func (m *Model) unifiedRow(file forge.ChangedFile, rows []diffRow, index int, row diffRow, numbers, width int) string {
	selected := index == m.detail.diff.cursor
	line := rowLine(file, row)
	background := m.rowBackground(line.Kind, row.isHeader(), selected)
	p := painter{background: background, selected: background != nil}
	marker := strings.Repeat(" ", lipgloss.Width(selectionMarker))

	if selected {
		marker = selectionMarker
	}

	gutter := padLeft(lineNumber(line.OldNo), numbers) + " " + padLeft(lineNumber(line.NewNo), numbers) + " "
	sign, signStyle := m.lineSign(line.Kind)
	text, textStyle := line.Text, m.lineStyle(line.Kind)

	if row.isHeader() {
		text, textStyle = file.Hunks[row.hunk].Header, m.styles.accent
	}

	mark := m.threadMark(m.rowThreads(rows, index), index)
	fixed := lipgloss.Width(marker) + lipgloss.Width(gutter) + signWidth
	text = ansi.Truncate(text, max(width-fixed-lipgloss.Width(mark), 0), ellipsis)
	fill := strings.Repeat(" ", max(width-fixed-lipgloss.Width(text)-lipgloss.Width(mark), 0))

	return p.paint(m.styles.mauve, marker) + p.paint(m.styles.dim, gutter) + p.paint(signStyle, sign) +
		p.paint(textStyle, text) + p.gap(fill) + p.paint(m.styles.yellow, mark)
}

func (m *Model) lineSign(kind forge.LineKind) (string, lipgloss.Style) {
	switch kind {
	case forge.LineRemoved:
		return removedSign, m.styles.errText
	case forge.LineAdded:
		return addedSign, m.styles.green
	}

	return strings.Repeat(" ", signWidth), m.styles.dim
}

func (m *Model) lineStyle(kind forge.LineKind) lipgloss.Style {
	if kind == forge.LineContext {
		return m.styles.subtext
	}

	return m.styles.text
}

func (m *Model) threadMark(threads []forge.Thread, index int) string {
	comments := 0

	for _, thread := range threads {
		comments += len(userNotes(thread.Notes))
	}

	if comments == 0 {
		return ""
	}

	state := closedThreadMark

	if m.detail.diff.threadOpen && m.detail.diff.threadRow == index {
		state = openThreadMark
	}

	return " " + commentsGlyph + " " + strconv.Itoa(comments) + " " + state + " "
}

func (m *Model) threadBoxHeight() int {
	d := m.detail

	if !d.diff.threadOpen || d.diff.split {
		return 0
	}

	file, rows := m.currentRows()
	layout := m.changesLayout(m.detailBodyHeight())

	return len(m.threadBox(m.rowThreads(rows, d.diff.threadRow), numberWidth(file), layout.diffWidth))
}

// threadBox draws the threads of one line under it: boxed, aligned with the code, yellow while one is open.
func (m *Model) threadBox(threads []forge.Thread, numbers, width int) []string {
	if len(threads) == 0 {
		return nil
	}

	indent := lipgloss.Width(selectionMarker) + 2*(numbers+1) + signWidth
	boxWidth := min(width-indent, maxThreadBox)

	if boxWidth < minThreadBox {
		indent = lipgloss.Width(selectionMarker)
		boxWidth = max(width-indent, threadBoxChrome+1)
	}

	inner := boxWidth - threadBoxChrome
	border := m.styles.divider

	for _, thread := range threads {
		if thread.Resolvable && !thread.Resolved {
			border = m.styles.yellow
		}
	}

	var content []string

	for i, thread := range threads {
		if i > 0 {
			content = append(content, "")
		}

		content = append(content, m.boxThreadLines(thread, inner)...)
	}

	footer := keyText(m.keys.diffThread) + " collapse · " + sectionKeys[sectionDiscussions] + " jumps to Discussions · " +
		keyText(m.keys.browser) + " opens the thread in " + m.terms.Name
	content = append(content, m.styles.dim.Render(ansi.Truncate(footer, inner, ellipsis)))
	pad := strings.Repeat(" ", indent)
	lines := []string{pad + border.Render("╭"+strings.Repeat("─", boxWidth-2)+"╮")}

	for _, line := range content {
		lines = append(lines, pad+border.Render("│ ")+padRight(line, inner)+border.Render(" │"))
	}

	return append(lines, pad+border.Render("╰"+strings.Repeat("─", boxWidth-2)+"╯"))
}

func (m *Model) boxThreadLines(thread forge.Thread, width int) []string {
	status := m.styles.threadStatusLabel(shownThread{thread: thread})
	location := path.Base(thread.File)

	if thread.Line > 0 {
		location += ":" + strconv.Itoa(thread.Line)
	}

	room := max(width-lipgloss.Width(status.text)-3, 1)
	lines := []string{status.style.Render(status.text) + m.styles.dim.Render(" · ") + m.styles.accent.Render(ansi.Truncate(location, room, ellipsis))}

	for i, note := range userNotes(thread.Notes) {
		indent, prefix := 0, ""

		if i > 0 {
			indent, prefix = replyIndent, "↳ "
		}

		pad := strings.Repeat(" ", indent)
		lines = append(lines, pad+m.styles.dim.Render(ansi.Truncate(prefix+m.noteByline(note), width-indent, ellipsis)))
		lines = append(lines, m.boxNoteBody(note, pad, max(width-indent, 1))...)
	}

	return lines
}

// boxNoteBody is a note's text without pictures: an image is its caption only; 2 shows it in Discussions.
func (m *Model) boxNoteBody(note forge.Note, pad string, width int) []string {
	var lines []string

	for _, part := range m.docParts(note.Body) {
		if part.image != nil {
			alt := part.image.alt

			if alt == "" {
				alt = "image"
			}

			lines = append(lines, pad+m.styles.dim.Render(ansi.Truncate(imageGlyph+" "+alt, width, ellipsis)))

			continue
		}

		for _, text := range wrapBody(part.text, width) {
			lines = append(lines, pad+m.renderSegments(m.codeSegments(ansi.Truncate(text, width, ellipsis), m.styles.text)))
		}
	}

	return lines
}

func (m *Model) splitLines(file forge.ChangedFile, rows []diffRow, width, height int) []string {
	d := m.detail
	pairs := splitPairs(file, rows)
	cursor := pairOf(pairs, d.diff.cursor)
	numbers := numberWidth(file)
	leftWidth := (width - 1) / 2
	rightWidth := width - 1 - leftWidth
	divider := m.styles.divider.Render(dividerGlyph)
	var lines []string

	for index := d.diff.offset; index < min(d.diff.offset+height, len(pairs)); index++ {
		pair := pairs[index]
		selected := index == cursor
		left := m.splitSide(file, rows, pair.left, true, numbers, leftWidth, selected)
		right := m.splitSide(file, rows, pair.right, false, numbers, rightWidth, selected)
		lines = append(lines, left+divider+right)
	}

	return lines
}

func (m *Model) splitSide(file forge.ChangedFile, rows []diffRow, index int, old bool, numbers, width int, selected bool) string {
	if index == noRow {
		background := m.styles.diffBar

		if selected {
			background = m.styles.palette.Selection
		}

		return painter{background: background, selected: true}.gap(strings.Repeat(" ", max(width, 0)))
	}

	row := rows[index]
	line := rowLine(file, row)
	background := m.rowBackground(line.Kind, row.isHeader(), selected)
	p := painter{background: background, selected: background != nil}

	if row.isHeader() {
		text := ""

		if old {
			text = " " + file.Hunks[row.hunk].Header
		}

		text = ansi.Truncate(text, max(width, 0), ellipsis)

		return p.paint(m.styles.accent, text) + p.gap(strings.Repeat(" ", max(width-lipgloss.Width(text), 0)))
	}

	number := line.NewNo

	if old {
		number = line.OldNo
	}

	gutter := padLeft(lineNumber(number), numbers) + " "
	sign, signStyle := m.lineSign(line.Kind)
	text := ansi.Truncate(line.Text, max(width-lipgloss.Width(gutter)-signWidth, 0), ellipsis)
	fill := strings.Repeat(" ", max(width-lipgloss.Width(gutter)-signWidth-lipgloss.Width(text), 0))

	return fitText(p.paint(m.styles.dim, gutter)+p.paint(signStyle, sign)+p.paint(m.lineStyle(line.Kind), text)+p.gap(fill), max(width, 0))
}

func (m *Model) changesHints() []key.Binding {
	d := m.detail
	k := m.keys

	switch {
	case d.changes == nil && d.changesErr != nil:
		return []key.Binding{k.retry, k.sections, k.browser, k.back}
	case d.changes == nil:
		return []key.Binding{k.sections, k.back}
	case len(d.changes.Files) == 0:
		return []key.Binding{k.sections, k.browser, k.back}
	}

	file, _ := m.currentFile()

	switch m.fileView(file) {
	case viewBinary:
		return k.binaryHints(file.ImageURL != "")
	case viewLarge:
		return k.largeHints(len(file.Hunks) > 0)
	case viewNoContent:
		return []key.Binding{k.nextFile, k.browser, k.back}
	}

	switch {
	case d.diff.split:
		return []key.Binding{k.diffUp, k.nextFile, k.nextHunk, k.showFiles, k.unifiedView, k.browser, k.back}
	case d.diff.hideFiles:
		return []key.Binding{k.diffUp, k.nextFile, k.nextHunk, k.showFiles, k.splitView, k.diffThread, k.browser, k.back}
	}

	return []key.Binding{k.diffUp, k.nextFile, k.nextHunk, k.fileList, k.splitView, k.diffThread, k.copyLine, k.browser, k.back}
}

func (m *Model) changesBadges(change forge.ChangeRequest) []label {
	if change.Additions == 0 && change.Deletions == 0 {
		return nil
	}

	return []label{
		{text: "+" + strconv.Itoa(change.Additions), style: m.styles.green},
		{text: "−" + strconv.Itoa(change.Deletions), style: m.styles.errText},
	}
}
