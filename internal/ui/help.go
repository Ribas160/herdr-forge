package ui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	helpKeyWidth   = 8
	helpColumnGap  = "    "
	helpCloseLines = 2
)

type helpState struct {
	open   bool
	scroll int
}

type helpEntry struct {
	key  string
	desc string
}

type helpSection struct {
	title   string
	entries []helpEntry
}

func (k keyMap) helpColumns() [][]helpSection {
	return [][]helpSection{
		{
			{title: "List", entries: []helpEntry{
				bindingEntry(k.up),
				bindingEntry(k.open),
				describedEntry(k.tabs, "switch list"),
				bindingEntry(k.filters),
				describedEntry(k.search, "search title and description"),
				bindingEntry(k.sort),
				bindingEntry(k.repos),
				describedEntry(k.browser, "open in browser (full list on the footer)"),
				bindingEntry(k.copyURL),
				bindingEntry(k.refresh),
				bindingEntry(k.switchDriver),
				bindingEntry(k.help),
				bindingEntry(k.quit),
			}},
			{title: "Detail", entries: []helpEntry{
				bindingEntry(k.sections),
				describedEntry(k.scrollUp, "scroll · thread · job · line"),
				bindingEntry(k.stageLeft),
				describedEntry(k.threadOpen, "thread or job in browser · line's thread"),
				describedEntry(k.openImage, "open the marked image"),
				bindingEntry(k.systemNotes),
				describedEntry(k.nextFile, "next/previous changed file"),
				describedEntry(k.nextHunk, "next/previous hunk"),
				describedEntry(k.fileList, "hide or show the file list"),
				describedEntry(k.splitView, "side-by-side or unified diff"),
				describedEntry(k.browser, "open in browser"),
				describedEntry(k.copyURL, "copy url · line link in Changes"),
				bindingEntry(k.refresh),
				bindingEntry(k.back),
			}},
		},
		{
			{title: "Filters", entries: []helpEntry{
				bindingEntry(k.formUp),
				describedEntry(k.formLeft, "state · sort on the Sort row"),
				describedEntry(k.formToggle, "toggle state · pick person"),
				{key: "type", desc: "edit search"},
				bindingEntry(k.formApply),
				bindingEntry(k.formRepos),
				bindingEntry(k.formReset),
				bindingEntry(k.formCancel),
			}},
			{title: "Sort menu", entries: []helpEntry{
				bindingEntry(k.formUp),
				bindingEntry(k.sortFlip),
				bindingEntry(k.formApply),
				bindingEntry(k.formCancel),
			}},
			{title: "Search", entries: []helpEntry{
				bindingEntry(k.searchType),
				describedEntry(k.searchDone, "apply now and close"),
				describedEntry(k.searchClear, "clear the search and close"),
			}},
			{title: "Repo picker", entries: []helpEntry{
				bindingEntry(k.pickerSearch),
				bindingEntry(k.pickerUp),
				bindingEntry(k.pickerToggle),
				bindingEntry(k.pickerDone),
				bindingEntry(k.pickerCancel),
			}},
			{title: "User picker", entries: []helpEntry{
				describedEntry(k.pickerSearch, "search name or username"),
				bindingEntry(k.pickerUp),
				describedEntry(k.pickerPick, "pick and return"),
				bindingEntry(k.pickerCancel),
			}},
		},
	}
}

func bindingEntry(binding key.Binding) helpEntry {
	return describedEntry(binding, binding.Help().Desc)
}

func describedEntry(binding key.Binding, desc string) helpEntry {
	return helpEntry{key: keyText(binding), desc: desc}
}

func (m *Model) renderHelp() string {
	lines := m.helpLines()
	rows := m.helpRows(len(lines))
	offset := min(m.help.scroll, len(lines)-rows)
	body := slices.Clone(lines[offset : offset+rows])

	if rows < len(lines) {
		body = append(body, m.helpScrollLine(offset, len(lines)-offset-rows))
	}

	body = append(body, "", m.styles.accent.Render(m.helpCloseText()))

	return m.titledBox("Keys", strings.Join(body, "\n"))
}

func (m *Model) helpCloseText() string {
	return keyText(m.keys.help) + " or " + keyText(m.keys.closeHelp) + " closes help"
}

func (m *Model) helpLines() []string {
	columns := m.renderHelpColumns()

	if lipgloss.Width(columns)+m.boxChromeWidth() <= m.width {
		return strings.Split(columns, "\n")
	}

	return m.renderHelpStacked()
}

func (m *Model) renderHelpColumns() string {
	helpColumns := m.keys.helpColumns()
	columns := make([]string, 0, len(helpColumns)*2)

	for i, sections := range helpColumns {
		if i > 0 {
			columns = append(columns, helpColumnGap)
		}

		columns = append(columns, m.renderHelpColumn(sections))
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, columns...)
}

func (m *Model) renderHelpStacked() []string {
	lines := strings.Split(m.renderHelpColumn(slices.Concat(m.keys.helpColumns()...)), "\n")
	width := max(m.width-m.boxChromeWidth(), 1)

	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, ellipsis)
	}

	return lines
}

func (m *Model) helpRows(total int) int {
	room := m.height - footerLines - boxChromeHeight - helpCloseLines

	if total <= room {
		return total
	}

	return max(room-1, 1)
}

func (m *Model) helpScrollLine(above, below int) string {
	return m.styles.dim.Render(strings.Join(moreLinesParts(above, below), " · "))
}

func (m *Model) helpScrollable() bool {
	total := len(m.helpLines())

	return m.helpRows(total) < total
}

func (m *Model) openHelp() {
	m.help.open = true
	m.help.scroll = 0
}

func (m *Model) scrollHelp(delta int) {
	total := len(m.helpLines())
	m.help.scroll = max(min(m.help.scroll+delta, total-m.helpRows(total)), 0)
}

func (m *Model) renderHelpColumn(sections []helpSection) string {
	var lines []string

	for i, section := range sections {
		if i > 0 {
			lines = append(lines, "")
		}

		lines = append(lines, m.styles.mauve.Bold(true).Render(section.title))

		for _, entry := range section.entries {
			lines = append(lines, m.styles.accent.Render(padRight(entry.key, helpKeyWidth))+m.styles.text.Render(entry.desc))
		}
	}

	return strings.Join(lines, "\n")
}
