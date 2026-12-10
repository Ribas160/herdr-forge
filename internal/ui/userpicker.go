package ui

import (
	"context"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

const userPickerNote = "Type a name or username · any = no filter"

type userRow struct {
	username string
	note     string
}

type userSearch struct {
	text  string
	users []forge.User
}

type userSearchDueMsg struct {
	seq int
}

type userPicker struct {
	tab        filter.Tab
	role       forge.Role
	me         string
	current    string
	query      string
	searchSeq  int
	matches    []forge.User
	matchesFor string
	searchErr  error
	cursor     int
	offset     int
}

func newUserPicker(draft filter.Filter, role forge.Role, me string) *userPicker {
	picker := &userPicker{tab: draft.Tab, role: role, me: me, current: draft.Person(role)}
	picker.cursor = max(slices.IndexFunc(picker.pinnedRows(), func(row userRow) bool {
		return row.username == picker.current
	}), 0)

	return picker
}

func (p *userPicker) pinnedRows() []userRow {
	rows := []userRow{{}, {username: p.me, note: "you"}}

	if p.current != "" && p.current != p.me {
		rows = append(rows, userRow{username: p.current})
	}

	return rows
}

func (p *userPicker) rows() []userRow {
	rows := p.pinnedRows()

	for _, user := range p.matches {
		rows = append(rows, userRow{username: user.Username, note: user.Name})
	}

	return rows
}

func (p *userPicker) move(delta int) {
	p.cursor = min(max(p.cursor+delta, 0), len(p.rows())-1)
}

func (p *userPicker) edit(msg tea.KeyPressMsg) bool {
	query, ok := editSearchText(p.query, msg)
	p.query = query

	return ok
}

func (p *userPicker) searchText() string {
	return strings.TrimSpace(p.query)
}

func (p *userPicker) searching() bool {
	return p.searchText() != p.matchesFor
}

func (p *userPicker) applyResults(text string, users []forge.User, err error) {
	pinned := len(p.pinnedRows())
	username := p.rows()[p.cursor].username
	p.matches = users
	p.matchesFor = text
	p.searchErr = err

	if p.cursor < pinned {
		return
	}

	index := slices.IndexFunc(users, func(user forge.User) bool {
		return user.Username == username
	})

	if index >= 0 {
		p.cursor = pinned + index

		return
	}

	p.cursor = min(p.cursor, len(p.rows())-1)
}

func (p *userPicker) picked() string {
	return p.rows()[p.cursor].username
}

func (p *userPicker) regionLines() []pickerLine {
	rows := p.rows()
	pinned := len(p.pinnedRows())
	lines := make([]pickerLine, 0, len(rows)+2)

	for i := range pinned {
		lines = append(lines, pickerLine{kind: lineRow, row: i})
	}

	if p.searchText() == "" && p.matchesFor == "" {
		return lines
	}

	lines = append(lines, pickerLine{kind: lineMatchesHeader})

	for i := pinned; i < len(rows); i++ {
		lines = append(lines, pickerLine{kind: lineRow, row: i})
	}

	switch {
	case p.searchErr != nil:
		lines = append(lines, pickerLine{kind: lineSearchError})
	case p.matchesFor != "" && len(p.matches) == 0:
		lines = append(lines, pickerLine{kind: lineNoMatches})
	}

	return lines
}

func (p *userPicker) scroll(height int) {
	p.offset = scrollRegion(p.regionLines(), p.cursor, p.offset, height)
}

func (m *Model) openUserPicker(role forge.Role) {
	m.userPicker = newUserPicker(m.form.draft, role, m.me.Username)
	m.scrollPicker()
}

func (m *Model) handleUserPickerKey(msg tea.KeyPressMsg) tea.Cmd {
	picker := m.userPicker
	previousQuery := picker.query

	if picker.edit(msg) {
		if picker.query == previousQuery {
			return nil
		}

		return m.scheduleUserSearch()
	}

	switch {
	case key.Matches(msg, m.keys.pickerUp):
		picker.move(-1)
	case key.Matches(msg, m.keys.pickerDown):
		picker.move(1)
	case key.Matches(msg, m.keys.pickerCancel):
		m.closeUserPicker()

		return nil
	case key.Matches(msg, m.keys.pickerPick):
		m.form.draft.SetPerson(picker.role, picker.picked())
		m.closeUserPicker()

		return nil
	}

	m.scrollPicker()

	return nil
}

func (m *Model) scheduleUserSearch() tea.Cmd {
	picker := m.userPicker
	m.requests.cancel(slotUsers)
	picker.searchSeq++

	if picker.searchText() == "" {
		picker.applyResults("", nil, nil)
		m.scrollPicker()

		return nil
	}

	seq := picker.searchSeq

	return m.after(pickerSearchDelay, func(time.Time) tea.Msg {
		return userSearchDueMsg{seq: seq}
	})
}

func (m *Model) handleUserSearchDue(msg userSearchDueMsg) tea.Cmd {
	if m.userPicker == nil || msg.seq != m.userPicker.searchSeq {
		return nil
	}

	provider := m.provider
	text := m.userPicker.searchText()
	search := func(ctx context.Context) (userSearch, error) {
		users, err := provider.SearchUsers(ctx, text)

		return userSearch{text: text, users: users}, err
	}

	return tea.Batch(issue(m.requests, slotUsers, search), m.spinner.Tick)
}

func (m *Model) handleUserSearch(res response[userSearch]) {
	if m.userPicker == nil {
		return
	}

	partial, err := partialText(res.err)
	m.userPicker.applyResults(res.value.text, res.value.users, err)
	m.scrollPicker()
	m.showPartial(partial)
}

func (m *Model) closeUserPicker() {
	m.requests.cancel(slotUsers)
	m.userPicker = nil
}

func (m *Model) renderUserPicker() string {
	picker := m.userPicker
	lines := []string{m.renderPickerSearch(picker.query)}
	region := picker.regionLines()
	end := min(picker.offset+m.pickerRegionHeight(), len(region))

	for _, line := range region[picker.offset:end] {
		lines = append(lines, m.renderUserPickerLine(line))
	}

	lines = append(lines,
		m.styles.dim.Render(fitText(userPickerNote, m.boxWidth())),
		m.styles.divider.Render(strings.Repeat("─", m.boxWidth())),
		m.renderBoxKeys(m.keys.pickerPick, m.keys.pickerCancel),
	)

	return m.titledBox(capitalize(string(picker.role))+" · "+picker.tab.Label(), strings.Join(lines, "\n"))
}

func (m *Model) renderUserPickerLine(line pickerLine) string {
	picker := m.userPicker

	switch line.kind {
	case lineMatchesHeader:
		return m.renderUserMatchesHeader()
	case lineNoMatches:
		return m.styles.dim.Render(fitText("No users match “"+picker.matchesFor+"”", m.boxWidth()))
	case lineSearchError:
		return m.styles.errText.Render(fitText("Search failed: "+picker.searchErr.Error(), m.boxWidth()))
	}

	return m.renderUserRow(picker.rows()[line.row], line.row == picker.cursor)
}

func (m *Model) renderUserMatchesHeader() string {
	picker := m.userPicker
	text := picker.matchesFor

	if text == "" {
		text = picker.searchText()
	}

	return m.styles.subtext.Bold(true).Render(ansi.Truncate("MATCHES FOR “"+text+"”", m.boxWidth()-lipgloss.Width(m.searchingText(true)), ellipsis)) +
		m.searchingText(picker.searching())
}

func (m *Model) renderUserRow(row userRow, focused bool) string {
	p := painter{background: m.styles.palette.Selection, selected: focused}
	mark := m.styles.radio(row.username == m.userPicker.current)
	nameStyle := m.styles.text

	if focused {
		nameStyle = nameStyle.Bold(true)
	}

	width := m.boxWidth() - pickerBoxWidth
	name := ansi.Truncate(filter.PersonText(row.username), width, ellipsis)
	line := p.paint(mark.style, mark.text) + p.gap(" ") + p.paint(nameStyle, name)

	if row.note != "" {
		line += p.paint(m.styles.dim, ansi.Truncate(" · "+row.note, width-lipgloss.Width(name), ellipsis))
	}

	return line + p.gap(strings.Repeat(" ", max(m.boxWidth()-lipgloss.Width(line), 0)))
}
