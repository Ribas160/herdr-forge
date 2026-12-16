package ui

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	formMarkerWidth = 2
	formLabelWidth  = 10
	formNoteGap     = 10
	formOptionGap   = "  "
	formKeysGap     = "   "
	formValueGap    = " "
	textCursor      = "█"
	sortPrevArrow   = "‹ "
	sortNextArrow   = " ›"
)

type formRowKind string

const (
	rowStates formRowKind = "states"
	rowRepos  formRowKind = "repos"
	rowPerson formRowKind = "person"
	rowSearch formRowKind = "search"
	rowSort   formRowKind = "sort"
)

type formRow struct {
	kind formRowKind
	role forge.Role
}

type filterForm struct {
	draft  filter.Filter
	rows   []formRow
	cursor int
	option int
}

func newFilterForm(current filter.Filter) *filterForm {
	return &filterForm{draft: current, rows: formRows()}
}

func formRows() []formRow {
	rows := []formRow{{kind: rowStates}, {kind: rowRepos}}

	for _, role := range filter.PeopleRoles() {
		rows = append(rows, formRow{kind: rowPerson, role: role})
	}

	return append(rows, formRow{kind: rowSearch}, formRow{kind: rowSort})
}

func (f *filterForm) focused() formRow {
	return f.rows[f.cursor]
}

func (f *filterForm) move(delta int) {
	f.cursor = min(max(f.cursor+delta, 0), len(f.rows)-1)
}

func (f *filterForm) moveOption(delta int) {
	switch f.focused().kind {
	case rowStates:
		f.option = min(max(f.option+delta, 0), len(filter.AllStates())-1)
	case rowSort:
		f.cycleSort(delta)
	}
}

func (f *filterForm) cycleSort(delta int) {
	sorts := filter.AllSorts()
	next := (sortIndex(f.draft.Sort) + delta + len(sorts)) % len(sorts)
	f.draft.Sort = sorts[next]
}

func sortIndex(sort filter.Sort) int {
	return slices.Index(filter.AllSorts(), sort.Normalized())
}

func (f *filterForm) toggle() {
	if f.focused().kind != rowStates {
		return
	}

	f.draft.ToggleState(filter.AllStates()[f.option])
}

func (f *filterForm) reset(me string) {
	f.draft = filter.Default(f.draft.Tab, me)
}

func (f *filterForm) validationError() error {
	if err := f.draft.Validate(); errors.Is(err, filter.ErrNoState) {
		return err
	}

	return nil
}

func (f *filterForm) edit(msg tea.KeyPressMsg) bool {
	if f.focused().kind != rowSearch {
		return false
	}

	value, ok := editSearchText(f.draft.Search, msg)
	f.draft.Search = value

	return ok
}

func editText(value string, msg tea.KeyPressMsg) (string, bool) {
	return editTextWith(value, msg, isTypedText)
}

func editSearchText(value string, msg tea.KeyPressMsg) (string, bool) {
	edited, ok := editTextWith(value, msg, isTypedSearchText)

	if utf8.RuneCountInString(edited) > filter.MaxSearchRunes {
		return value, true
	}

	return edited, ok
}

func editTextWith(value string, msg tea.KeyPressMsg, typed func(tea.KeyPressMsg) bool) (string, bool) {
	if msg.String() == "backspace" {
		runes := []rune(value)

		return string(runes[:max(len(runes)-1, 0)]), true
	}

	if !typed(msg) {
		return value, false
	}

	return value + msg.Text, true
}

func isTypedText(msg tea.KeyPressMsg) bool {
	return isTypedSearchText(msg) && !strings.ContainsFunc(msg.Text, unicode.IsSpace)
}

func isTypedSearchText(msg tea.KeyPressMsg) bool {
	if msg.Text == "" || msg.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return false
	}

	return !strings.ContainsFunc(msg.Text, func(r rune) bool {
		return !unicode.IsPrint(r)
	})
}

func (m *Model) openFilterForm() {
	if m.me.Username == "" {
		return
	}

	m.form = newFilterForm(m.activeFilter())
}

func (m *Model) handleFormKey(msg tea.KeyPressMsg) tea.Cmd {
	form := m.form

	if form.edit(msg) {
		return nil
	}

	onPerson := form.focused().kind == rowPerson

	switch {
	case key.Matches(msg, m.keys.formUp):
		form.move(-1)
	case key.Matches(msg, m.keys.formDown):
		form.move(1)
	case key.Matches(msg, m.keys.formLeft):
		form.moveOption(-1)
	case key.Matches(msg, m.keys.formRight):
		form.moveOption(1)
	case onPerson && key.Matches(msg, m.keys.formPerson):
		m.openUserPicker(form.focused().role)
	case key.Matches(msg, m.keys.formToggle):
		form.toggle()
	case key.Matches(msg, m.keys.formReset):
		form.reset(m.me.Username)
	case key.Matches(msg, m.keys.formCancel):
		m.form = nil
	case key.Matches(msg, m.keys.formRepos):
		return m.openRepoPicker(true)
	case key.Matches(msg, m.keys.formApply):
		return m.applyFilterForm()
	}

	return nil
}

func (m *Model) applyFilterForm() tea.Cmd {
	if m.form.validationError() != nil {
		return nil
	}

	draft := m.form.draft
	draft.Search = draft.SearchText()
	m.form = nil

	if current := m.activeFilter(); m.canRearrangeList() && onlySortChanged(draft, current, m.me.Username) {
		return m.applySort(draft.Sort)
	}

	m.state.SetFilter(draft)
	m.saveState()

	return m.reloadList()
}

func onlySortChanged(draft, current filter.Filter, me string) bool {
	if draft.Sort.Normalized() == current.Sort.Normalized() {
		return false
	}

	draft.Sort = current.Sort
	draftQuery, draftErr := draft.Query(me)
	currentQuery, currentErr := current.Query(me)

	return draftErr == nil && currentErr == nil && reflect.DeepEqual(draftQuery, currentQuery)
}

func (m *Model) renderFilterForm() string {
	form := m.form
	lines := make([]string, 0, len(form.rows)+3)

	for i, row := range form.rows {
		lines = append(lines, m.renderFormRow(row, i == form.cursor))

		if row.kind == rowStates {
			lines = append(lines, m.renderFormError()...)
		}
	}

	lines = append(lines,
		m.styles.divider.Render(strings.Repeat("─", m.boxWidth())),
		m.renderBoxKeys(m.keys.formApply, m.keys.formCancel, m.keys.formReset),
	)

	return m.titledBox("Filters · "+form.draft.Tab.Label(), strings.Join(lines, "\n"))
}

func (m *Model) renderFormError() []string {
	err := m.form.validationError()

	if err == nil {
		return nil
	}

	indent := strings.Repeat(" ", formMarkerWidth+formLabelWidth)

	return []string{indent + m.styles.errText.Render(capitalize(err.Error()))}
}

func (m *Model) renderFormRow(row formRow, focused bool) string {
	p := painter{background: m.styles.palette.Selection, selected: focused}
	marker := "  "
	labelStyle := m.styles.subtext

	if focused {
		marker = selectionMarker
		labelStyle = m.styles.text.Bold(true)
	}

	line := p.paint(m.styles.accent, marker) + p.paint(labelStyle, padRight(formRowLabel(row), formLabelWidth))

	switch row.kind {
	case rowStates:
		line += m.renderStateOptions(p, focused)
	case rowRepos:
		line += m.renderFormValue(p, m.form.draft.ReposText()) +
			p.paint(m.styles.accent, m.keys.formRepos.Help().Key) + p.paint(m.styles.dim, " pick")
	case rowPerson:
		line += m.renderPersonValue(p, m.form.draft.Person(row.role), focused)
	case rowSearch:
		line += m.renderSearchValue(p, m.form.draft.Search, focused)
	case rowSort:
		line += m.renderSortValue(p, m.form.draft.Sort, focused)
	}

	return line + p.gap(strings.Repeat(" ", max(m.boxWidth()-lipgloss.Width(line), 0)))
}

func (m *Model) renderStateOptions(p painter, focused bool) string {
	parts := make([]string, 0, len(filter.AllStates()))

	for i, state := range filter.AllStates() {
		box := m.styles.checkbox(slices.Contains(m.form.draft.States, state))
		nameStyle := m.styles.text

		if focused && i == m.form.option {
			nameStyle = m.styles.accent.Bold(true)
		}

		parts = append(parts, p.paint(box.style, box.text)+p.gap(" ")+p.paint(nameStyle, stateName(state)))
	}

	return strings.Join(parts, p.gap(formOptionGap))
}

func (m *Model) renderSearchValue(p painter, value string, focused bool) string {
	width := m.formValueWidth() - lipgloss.Width(textCursor)

	if !focused {
		return p.paint(m.styles.text, ansi.Truncate(searchText(value), width, ellipsis))
	}

	return p.paint(m.styles.text, fitTail(value, width)) + p.paint(m.styles.accent, textCursor)
}

func (m *Model) renderSortValue(p painter, sort filter.Sort, focused bool) string {
	if !focused {
		return m.renderUnfocusedValue(p, sort.MenuLabel())
	}

	width := m.notedValueWidth()
	nameWidth := max(width-lipgloss.Width(sortPrevArrow+sortNextArrow+formValueGap), 0)
	value := p.paint(m.styles.accent, sortPrevArrow) + p.paint(m.styles.text, ansi.Truncate(sort.MenuLabel(), nameWidth, ellipsis)) +
		p.paint(m.styles.accent, sortNextArrow)
	pad := p.gap(strings.Repeat(" ", max(width-lipgloss.Width(value), 0)))

	return value + pad + p.paint(m.styles.accent, keyText(m.keys.formSort)) + p.paint(m.styles.dim, " change")
}

func (m *Model) renderPersonValue(p painter, username string, focused bool) string {
	value := filter.PersonText(username)

	if !focused {
		return m.renderUnfocusedValue(p, value)
	}

	return m.renderFormValue(p, value) + p.paint(m.styles.accent, keyText(m.keys.formPerson)) + p.paint(m.styles.dim, " pick")
}

func (m *Model) renderUnfocusedValue(p painter, value string) string {
	return p.paint(m.styles.text, ansi.Truncate(value, m.formValueWidth(), ellipsis))
}

func (m *Model) renderFormValue(p painter, value string) string {
	return p.paint(m.styles.text, fitText(value, m.notedValueWidth()-lipgloss.Width(formValueGap))+formValueGap)
}

func (m *Model) formValueWidth() int {
	return m.boxWidth() - formMarkerWidth - formLabelWidth
}

func (m *Model) notedValueWidth() int {
	return m.formValueWidth() - formNoteGap
}

func searchText(text string) string {
	if search := filter.NormalizeSearch(text); search != "" {
		return filter.QuotedSearch(search)
	}

	return "none"
}

func formRowLabel(row formRow) string {
	switch row.kind {
	case rowStates:
		return "State"
	case rowRepos:
		return "Repos"
	case rowSearch:
		return "Search"
	case rowSort:
		return "Sort"
	}

	return capitalize(string(row.role))
}

func stateName(state forge.State) string {
	return capitalize(string(state))
}

func (m *Model) renderBoxKeys(bindings ...key.Binding) string {
	return strings.Join(hintParts(m.styles, bindings), formKeysGap)
}
