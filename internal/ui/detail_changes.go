package ui

import (
	"context"
	"path"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

// largeDiffLines collapses a file with more changed lines than this until enter loads it.
const largeDiffLines = 1000

type changesState struct {
	file       int
	cursor     int
	offset     int
	listOffset int
	hideFiles  bool
	split      bool
	threadOpen bool
	threadRow  int
	loaded     []int
	anchors    map[forge.LinePosition][]int
	anchorsFor int
}

type changesResult struct {
	ref     forge.Ref
	changes forge.Changes
}

type fileView int

const (
	viewDiff fileView = iota
	viewBinary
	viewLarge
	viewNoContent
)

func (m *Model) enterChanges() tea.Cmd {
	d := m.detail

	if d.changes != nil {
		return m.fetchChangesImage()
	}

	if cached, ok := m.changes[d.ref]; ok {
		m.showChanges(cached)

		return m.fetchChangesImage()
	}

	if m.requests.busy(slotChanges) {
		return nil
	}

	return m.fetchChanges(d.ref)
}

func (m *Model) fetchChanges(ref forge.Ref) tea.Cmd {
	provider := m.provider
	fetch := func(ctx context.Context) (changesResult, error) {
		changes, err := provider.Changes(ctx, ref)

		return changesResult{ref: ref, changes: changes}, err
	}

	return tea.Batch(issue(m.requests, slotChanges, fetch), m.spinner.Tick)
}

func (m *Model) handleChanges(res response[changesResult]) tea.Cmd {
	ref := res.value.ref
	partial, err := partialText(res.err)

	if err != nil {
		m.recordChangesError(ref, err)

		return nil
	}

	m.changes[ref] = res.value.changes

	if !m.viewingDetail(ref) {
		return nil
	}

	m.showChanges(res.value.changes)
	m.showPartial(partial)

	return m.fetchChangesImage()
}

func (m *Model) recordChangesError(ref forge.Ref, err error) {
	if !m.viewingDetail(ref) {
		return
	}

	if m.detail.changes == nil {
		m.detail.changesErr = err

		return
	}

	m.status = statusMessage{text: "Can't refresh the changes of " + ref.String(m.terms) + ": " + err.Error(), isError: true}
}

// showChanges shows loaded changes; a refresh keeps the file and line the cursor is on when they still exist.
func (m *Model) showChanges(changes forge.Changes) {
	d := m.detail
	refresh := d.changes != nil
	d.changes = &changes
	d.changesErr = nil
	d.diff.file = max(min(d.diff.file, len(changes.Files)-1), 0)
	d.diff.anchors = nil

	if !refresh {
		d.diff.loaded = nil
		m.resetFileView()

		return
	}

	_, rows := m.currentRows()
	d.diff.cursor = max(min(d.diff.cursor, len(rows)-1), 0)
	d.diff.threadOpen = d.diff.threadOpen && d.diff.threadRow < len(rows)
	m.scrollChanges()
}

func (m *Model) refreshChanges() tea.Cmd {
	d := m.detail

	if d.section != sectionChanges {
		return nil
	}

	d.changesErr = nil

	if file, ok := m.currentFile(); ok && file.ImageURL != "" {
		delete(m.images.failed, m.fileImage(file).source.URL)
	}

	return m.fetchChanges(d.ref)
}

func (m *Model) currentFile() (forge.ChangedFile, bool) {
	d := m.detail

	if d.changes == nil || d.diff.file >= len(d.changes.Files) {
		return forge.ChangedFile{}, false
	}

	return d.changes.Files[d.diff.file], true
}

func (m *Model) fileView(file forge.ChangedFile) fileView {
	switch {
	case file.Binary:
		return viewBinary
	case file.TooLarge && len(file.Hunks) == 0:
		return viewLarge
	case file.ChangedLines() > largeDiffLines && !slices.Contains(m.detail.diff.loaded, m.detail.diff.file):
		return viewLarge
	case len(file.Hunks) == 0:
		return viewNoContent
	}

	return viewDiff
}

func (m *Model) currentRows() (forge.ChangedFile, []diffRow) {
	file, ok := m.currentFile()

	if !ok || m.fileView(file) != viewDiff {
		return file, nil
	}

	return file, fileRows(file)
}

// fileAnchors maps the current file's lines to the detail's threads, cached until the file or the data change.
func (m *Model) fileAnchors() map[forge.LinePosition][]int {
	d := m.detail
	file, ok := m.currentFile()

	if !ok || d.data == nil {
		return nil
	}

	if d.diff.anchors == nil || d.diff.anchorsFor != d.diff.file {
		d.diff.anchors = file.LineThreads(d.data.Threads)
		d.diff.anchorsFor = d.diff.file
	}

	return d.diff.anchors
}

func (m *Model) rowThreads(rows []diffRow, index int) []forge.Thread {
	if index < 0 || index >= len(rows) || rows[index].isHeader() {
		return nil
	}

	row := rows[index]
	var threads []forge.Thread

	for _, thread := range m.fileAnchors()[forge.LinePosition{Hunk: row.hunk, Line: row.line}] {
		threads = append(threads, m.detail.data.Threads[thread])
	}

	return threads
}

func (m *Model) resetFileView() {
	d := m.detail
	d.diff.cursor = 0
	d.diff.offset = 0
	d.diff.threadOpen = false
	d.diff.anchors = nil
	m.scrollChanges()
}

func (m *Model) handleChangesKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.detail.changes == nil {
		return nil, false
	}

	switch {
	case key.Matches(msg, m.keys.diffUp):
		m.moveDiffCursor(-1)
	case key.Matches(msg, m.keys.diffDown):
		m.moveDiffCursor(1)
	case key.Matches(msg, m.keys.nextFile):
		return m.selectFile(m.detail.diff.file + 1), true
	case key.Matches(msg, m.keys.prevFile):
		return m.selectFile(m.detail.diff.file - 1), true
	case key.Matches(msg, m.keys.nextHunk):
		return m.moveHunk(1), true
	case key.Matches(msg, m.keys.prevHunk):
		return m.moveHunk(-1), true
	case key.Matches(msg, m.keys.fileList):
		m.toggleFileList()
	case key.Matches(msg, m.keys.splitView):
		m.detail.diff.split = !m.detail.diff.split
		m.scrollChanges()
	case key.Matches(msg, m.keys.diffThread):
		m.enterOnLine()
	case key.Matches(msg, m.keys.copyLine):
		return m.copyLineLink(), true
	case key.Matches(msg, m.keys.browser):
		return m.openInBrowser(m.changesLink()), true
	case key.Matches(msg, m.keys.openFileImage):
		return m.openFileImage(), true
	default:
		return nil, false
	}

	return nil, true
}

func (m *Model) moveDiffCursor(delta int) {
	d := m.detail
	file, rows := m.currentRows()

	if len(rows) == 0 {
		return
	}

	if d.diff.split {
		pairs := splitPairs(file, rows)
		index := max(min(pairOf(pairs, d.diff.cursor)+delta, len(pairs)-1), 0)
		d.diff.cursor = pairs[index].cursorRow()
	} else {
		d.diff.cursor = max(min(d.diff.cursor+delta, len(rows)-1), 0)
	}

	m.scrollChanges()
}

func (m *Model) selectFile(index int) tea.Cmd {
	count := len(m.detail.changes.Files)

	if count == 0 {
		return nil
	}

	m.detail.diff.file = (index%count + count) % count
	m.resetFileView()

	return m.fetchChangesImage()
}

// moveHunk goes to the next or previous hunk header, across files at either end of the current one (no wrap).
func (m *Model) moveHunk(delta int) tea.Cmd {
	d := m.detail
	_, rows := m.currentRows()
	var target int
	var ok bool

	if delta > 0 {
		target, ok = nextHeader(rows, d.diff.cursor)
	} else {
		target, ok = previousHeader(rows, d.diff.cursor)
	}

	if ok {
		d.diff.cursor = target
		d.diff.threadOpen = false
		m.scrollChanges()

		return nil
	}

	next := d.diff.file + delta

	if next < 0 || next >= len(d.changes.Files) {
		return nil
	}

	cmd := m.selectFile(next)

	if _, rows := m.currentRows(); delta < 0 && len(rows) > 0 {
		d.diff.cursor = lastHeader(rows)
		m.scrollChanges()
	}

	return cmd
}

func (m *Model) toggleFileList() {
	d := m.detail

	if d.diff.split {
		d.diff.split = false
		d.diff.hideFiles = false
	} else {
		d.diff.hideFiles = !d.diff.hideFiles
	}

	m.scrollChanges()
}

func (m *Model) enterOnLine() {
	d := m.detail
	file, ok := m.currentFile()

	if !ok {
		return
	}

	if m.fileView(file) == viewLarge && len(file.Hunks) > 0 {
		d.diff.loaded = append(d.diff.loaded, d.diff.file)
		m.resetFileView()

		return
	}

	_, rows := m.currentRows()

	if d.diff.split || len(m.rowThreads(rows, d.diff.cursor)) == 0 {
		return
	}

	d.diff.threadOpen = !(d.diff.threadOpen && d.diff.threadRow == d.diff.cursor)
	d.diff.threadRow = d.diff.cursor
	m.scrollChanges()
}

// openThreads are the threads expanded under the cursor's line, if any.
func (m *Model) openThreads() []forge.Thread {
	d := m.detail

	if !d.diff.threadOpen || d.diff.split {
		return nil
	}

	_, rows := m.currentRows()

	return m.rowThreads(rows, d.diff.threadRow)
}

func (m *Model) copyLineLink() tea.Cmd {
	d := m.detail
	file, rows := m.currentRows()

	if len(rows) == 0 {
		return m.copyToClipboard(m.fileLink(file))
	}

	if !rows[d.diff.cursor].isHeader() {
		if link := m.provider.LineURL(file, rows[d.diff.cursor].hunk, rows[d.diff.cursor].line); link != "" {
			return m.copyToClipboard(link)
		}
	}

	link := m.fileLink(file)
	cmd := m.copyToClipboard(link)

	if link != "" {
		m.status = statusMessage{text: "copied " + link + " (no link to the line, this is the file)"}
	}

	return cmd
}

// changesLink is what o opens: the thread expanded under the cursor, else the file on the changes page.
func (m *Model) changesLink() string {
	if threads := m.openThreads(); len(threads) > 0 && threads[0].URL != "" {
		return threads[0].URL
	}

	file, _ := m.currentFile()

	return m.fileLink(file)
}

func (m *Model) fileLink(file forge.ChangedFile) string {
	switch {
	case file.URL != "":
		return file.URL
	case m.detail.changes != nil && m.detail.changes.URL != "":
		return m.detail.changes.URL
	}

	return m.detail.change().URL
}

func (m *Model) fileImage(file forge.ChangedFile) imageRef {
	return imageRef{alt: path.Base(file.Path()), source: m.provider.ImageSource(m.detail.ref, file.ImageURL)}
}

func (m *Model) currentImage() (imageRef, bool) {
	file, ok := m.currentFile()

	if !ok || !file.Binary || file.ImageURL == "" {
		return imageRef{}, false
	}

	return m.fileImage(file), true
}

func (m *Model) fetchChangesImage() tea.Cmd {
	ref, ok := m.currentImage()

	if !ok || m.images.mode == ImagesOff || ref.source.Kind != forge.ImageFetch || m.images.known(ref.source.URL) {
		return nil
	}

	return m.fetchImage(ref.source.URL)
}

func (m *Model) openFileImage() tea.Cmd {
	ref, ok := m.currentImage()

	if !ok {
		return m.noImageHere()
	}

	return m.openImage(ref)
}

// selectDiscussion points the Discussions cursor at the thread expanded in Changes, when 2 jumps there.
func (m *Model) selectDiscussion() {
	threads := m.openThreads()

	if len(threads) == 0 {
		return
	}

	for i, shown := range m.shownThreads() {
		if shown.thread.URL == threads[0].URL {
			m.detail.threads.cursor = i
			m.detail.threads.scroll = 0
			m.scrollThreads()

			return
		}
	}
}

func (m *Model) scrollChanges() {
	d := m.detail

	if d == nil || d.changes == nil {
		return
	}

	file, rows := m.currentRows()
	layout := m.changesLayout(m.detailBodyHeight())
	height := layout.content
	m.scrollFileList(layout.rows - 1)

	if len(rows) == 0 || height <= 0 {
		d.diff.offset = 0

		return
	}

	if d.diff.split {
		pairs := splitPairs(file, rows)
		d.diff.offset = scrollWindow(d.diff.offset, pairOf(pairs, d.diff.cursor), height, len(pairs))

		return
	}

	m.scrollUnified(rows, height)
}

func (m *Model) scrollUnified(rows []diffRow, height int) {
	d := m.detail
	box := m.threadBoxHeight()
	position := d.diff.cursor
	below := 0

	if box > 0 && d.diff.threadRow < d.diff.cursor {
		position += box
	}

	if box > 0 && d.diff.threadRow == d.diff.cursor {
		below = box
	}

	total := len(rows) + box
	offset := min(d.diff.offset, position)

	if position+below >= offset+height {
		offset = min(position+below-height+1, position)
	}

	d.diff.offset = max(min(offset, total-height), 0)
	d.diff.offset = min(d.diff.offset, position)
}

func (m *Model) scrollFileList(rows int) {
	d := m.detail
	d.diff.listOffset = scrollWindow(d.diff.listOffset, d.diff.file, max(rows, 1), len(d.changes.Files))
}
