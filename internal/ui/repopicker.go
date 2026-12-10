package ui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/filter"
)

const (
	pickerSearchDelay  = 250 * time.Millisecond
	pickerChromeLines  = 8
	pickerScreenMargin = 4
	pickerMinRegion    = 3
	pickerBoxWidth     = len("[x] ")
)

type pickerLineKind string

const (
	lineSelectedHeader pickerLineKind = "selected-header"
	lineMatchesHeader  pickerLineKind = "matches-header"
	lineRow            pickerLineKind = "row"
	lineNoMatches      pickerLineKind = "no-matches"
	lineSearchError    pickerLineKind = "search-error"
)

type pickerLine struct {
	kind pickerLineKind
	row  int
}

type pickerRow struct {
	path     string
	selected bool
}

type repoSearch struct {
	text  string
	repos []string
}

type repoSearchDueMsg struct {
	seq int
}

type repoPicker struct {
	tab        filter.Tab
	forForm    bool
	selected   []string
	query      string
	searchSeq  int
	matches    []string
	matchesFor string
	searched   bool
	searchErr  error
	cursor     int
	offset     int
	capReached bool
}

func newRepoPicker(f filter.Filter, forForm bool) *repoPicker {
	return &repoPicker{tab: f.Tab, forForm: forForm, selected: slices.Clone(f.Repos)}
}

func (p *repoPicker) rows() []pickerRow {
	rows := make([]pickerRow, 0, len(p.selected)+len(p.matches))

	for _, path := range p.selected {
		rows = append(rows, pickerRow{path: path, selected: true})
	}

	for _, repo := range p.matches {
		if !slices.Contains(p.selected, repo) {
			rows = append(rows, pickerRow{path: repo})
		}
	}

	return rows
}

func (p *repoPicker) move(delta int) {
	p.cursor = min(max(p.cursor+delta, 0), max(len(p.rows())-1, 0))
}

func (p *repoPicker) toggle() {
	rows := p.rows()

	if p.cursor >= len(rows) {
		return
	}

	row := rows[p.cursor]

	switch {
	case row.selected:
		p.selected = slices.DeleteFunc(p.selected, func(path string) bool {
			return path == row.path
		})
	case len(p.selected) >= filter.MaxRepos:
		p.capReached = true

		return
	default:
		p.selected = append(p.selected, row.path)
	}

	p.follow(row.path)
}

func (p *repoPicker) follow(path string) {
	rows := p.rows()
	index := slices.IndexFunc(rows, func(row pickerRow) bool {
		return row.path == path
	})

	if index >= 0 {
		p.cursor = index

		return
	}

	p.cursor = min(p.cursor, max(len(rows)-1, 0))
}

func (p *repoPicker) cursorPath() string {
	rows := p.rows()

	if p.cursor >= len(rows) {
		return ""
	}

	return rows[p.cursor].path
}

func (p *repoPicker) edit(msg tea.KeyPressMsg) bool {
	query, ok := editText(p.query, msg)

	if ok {
		p.query = query
	}

	return ok
}

func (p *repoPicker) applyResults(text string, repos []string, err error) {
	path := p.cursorPath()
	p.matches = repos
	p.matchesFor = text
	p.searched = true
	p.searchErr = err
	p.follow(path)
}

func (p *repoPicker) searching() bool {
	return !p.searched || p.query != p.matchesFor
}

func (p *repoPicker) result() []string {
	if len(p.selected) == 0 {
		return nil
	}

	return slices.Clone(p.selected)
}

func (p *repoPicker) regionLines() []pickerLine {
	rows := p.rows()
	lines := make([]pickerLine, 0, len(rows)+3)

	if len(p.selected) > 0 {
		lines = append(lines, pickerLine{kind: lineSelectedHeader})
	}

	for i := range p.selected {
		lines = append(lines, pickerLine{kind: lineRow, row: i})
	}

	lines = append(lines, pickerLine{kind: lineMatchesHeader})

	for i := len(p.selected); i < len(rows); i++ {
		lines = append(lines, pickerLine{kind: lineRow, row: i})
	}

	switch {
	case p.searchErr != nil:
		lines = append(lines, pickerLine{kind: lineSearchError})
	case p.searched && len(p.matches) == 0:
		lines = append(lines, pickerLine{kind: lineNoMatches})
	}

	return lines
}

func (p *repoPicker) scroll(height int) {
	p.offset = scrollRegion(p.regionLines(), p.cursor, p.offset, height)
}

func scrollRegion(lines []pickerLine, cursor, offset, height int) int {
	cursorLine := max(slices.IndexFunc(lines, func(line pickerLine) bool {
		return line.kind == lineRow && line.row == cursor
	}), 0)
	top := cursorLine

	if top > 0 && lines[top-1].kind != lineRow {
		top--
	}

	if top < offset {
		offset = top
	}

	if cursorLine >= offset+height {
		offset = cursorLine - height + 1
	}

	return max(min(offset, len(lines)-height), 0)
}

func (m *Model) openRepoPicker(forForm bool) tea.Cmd {
	if m.me.Username == "" {
		return nil
	}

	current := m.activeFilter()

	if forForm {
		current = m.form.draft
	}

	m.picker = newRepoPicker(current, forForm)

	return m.searchRepos("")
}

func (m *Model) searchRepos(text string) tea.Cmd {
	provider := m.provider
	search := func(ctx context.Context) (repoSearch, error) {
		repos, err := provider.SearchRepos(ctx, text)

		return repoSearch{text: text, repos: repos}, err
	}

	return tea.Batch(issue(m.requests, slotRepos, search), m.spinner.Tick)
}

func (m *Model) handlePickerKey(msg tea.KeyPressMsg) tea.Cmd {
	picker := m.picker
	picker.capReached = false
	previousQuery := picker.query

	if picker.edit(msg) {
		if picker.query == previousQuery {
			return nil
		}

		return m.scheduleRepoSearch()
	}

	switch {
	case key.Matches(msg, m.keys.pickerUp):
		picker.move(-1)
	case key.Matches(msg, m.keys.pickerDown):
		picker.move(1)
	case key.Matches(msg, m.keys.pickerToggle):
		picker.toggle()
	case key.Matches(msg, m.keys.pickerCancel):
		m.closeRepoPicker()

		return nil
	case key.Matches(msg, m.keys.pickerDone):
		return m.finishRepoPicker()
	}

	m.scrollPicker()

	return nil
}

func (m *Model) scheduleRepoSearch() tea.Cmd {
	m.requests.cancel(slotRepos)
	m.picker.searchSeq++
	seq := m.picker.searchSeq

	return m.after(pickerSearchDelay, func(time.Time) tea.Msg {
		return repoSearchDueMsg{seq: seq}
	})
}

func (m *Model) handleRepoSearchDue(msg repoSearchDueMsg) tea.Cmd {
	if m.picker == nil || msg.seq != m.picker.searchSeq {
		return nil
	}

	return m.searchRepos(m.picker.query)
}

func (m *Model) handleRepoSearch(res response[repoSearch]) {
	if m.picker == nil {
		return
	}

	partial, err := partialText(res.err)
	m.picker.applyResults(res.value.text, res.value.repos, err)
	m.scrollPicker()
	m.showPartial(partial)
}

func (m *Model) closeRepoPicker() {
	m.requests.cancel(slotRepos)
	m.picker = nil
}

func (m *Model) finishRepoPicker() tea.Cmd {
	picker := m.picker
	repos := picker.result()
	m.closeRepoPicker()

	if picker.forForm {
		m.form.draft.Repos = repos

		return nil
	}

	current := m.activeFilter()

	if slices.Equal(current.Repos, repos) {
		return nil
	}

	current.Repos = repos
	m.state.SetFilter(current)
	m.saveState()

	return m.reloadList()
}

func (m *Model) scrollPicker() {
	if m.picker != nil {
		m.picker.scroll(m.pickerRegionHeight())
	}

	if m.userPicker != nil {
		m.userPicker.scroll(m.pickerRegionHeight())
	}
}

func (m *Model) pickerRegionHeight() int {
	return max(m.height-pickerChromeLines-pickerScreenMargin, pickerMinRegion)
}

func (m *Model) renderRepoPicker() string {
	picker := m.picker
	lines := []string{m.renderPickerSearch(picker.query)}
	region := picker.regionLines()
	end := min(picker.offset+m.pickerRegionHeight(), len(region))

	for _, line := range region[picker.offset:end] {
		lines = append(lines, m.renderPickerLine(line))
	}

	lines = append(lines,
		m.renderPickerNote(),
		m.styles.divider.Render(strings.Repeat("─", m.boxWidth())),
		m.renderBoxKeys(m.keys.pickerDone, m.keys.pickerCancel),
	)

	return m.titledBox("Repos · "+picker.tab.Label(), strings.Join(lines, "\n"))
}

func (m *Model) renderPickerSearch(text string) string {
	query := ansi.Truncate(text, m.boxWidth()-len("search ")-1, ellipsis)

	return m.styles.dim.Render("search ") + m.styles.text.Render(query) + m.styles.accent.Render(textCursor)
}

func (m *Model) renderPickerLine(line pickerLine) string {
	switch line.kind {
	case lineSelectedHeader:
		return m.styles.subtext.Bold(true).Render("SELECTED")
	case lineMatchesHeader:
		return m.renderMatchesHeader()
	case lineNoMatches:
		return m.styles.dim.Render(fitText(noMatchesText(m.picker.matchesFor), m.boxWidth()))
	case lineSearchError:
		return m.styles.errText.Render(fitText("Search failed: "+m.picker.searchErr.Error(), m.boxWidth()))
	}

	return m.renderPickerRow(m.picker.rows()[line.row], line.row == m.picker.cursor)
}

func (m *Model) renderMatchesHeader() string {
	picker := m.picker
	header := m.styles.subtext.Bold(true).Render("YOUR PROJECTS")

	if picker.matchesFor != "" {
		header = m.styles.subtext.Bold(true).Render("MATCHES FOR “"+picker.matchesFor+"”") + m.styles.dim.Render(" · your projects")
	}

	return header + m.searchingText(picker.searching())
}

func (m *Model) searchingText(searching bool) string {
	if !searching {
		return ""
	}

	return "  " + m.styles.accent.Render(m.spinner.View()) + m.styles.dim.Render(" searching…")
}

func (m *Model) renderPickerRow(row pickerRow, focused bool) string {
	p := painter{background: m.styles.palette.Selection, selected: focused}
	box := m.styles.checkbox(row.selected)

	pathStyle := m.styles.text

	if focused {
		pathStyle = pathStyle.Bold(true)
	}

	line := p.paint(box.style, box.text) + p.gap(" ") + p.paint(pathStyle, fitText(row.path, m.boxWidth()-pickerBoxWidth))

	return line + p.gap(strings.Repeat(" ", max(m.boxWidth()-lipgloss.Width(line), 0)))
}

func (m *Model) renderPickerNote() string {
	if m.picker.capReached {
		return m.styles.yellow.Render("A filter holds at most " + strconv.Itoa(filter.MaxRepos) + " repos · unselect one first")
	}

	return m.styles.dim.Render("Nothing selected = all repos")
}

func noMatchesText(text string) string {
	if text == "" {
		return "No projects found"
	}

	return "No projects match “" + text + "”"
}
