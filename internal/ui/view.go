package ui

import (
	"errors"
	"fmt"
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
	titleGap      = "   "
	summaryGap    = "   "
	summaryKeyGap = " "
	headerLines   = 4
	footerLines   = 1
	ellipsis      = "…"
)

func (m *Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true

	return view
}

func (m *Model) render() string {
	return clipHeight(m.renderFrame(), m.height)
}

func (m *Model) renderFrame() string {
	if m.screen == screenSetup {
		return m.renderSetup()
	}

	screen := m.renderScreen()

	if m.help.open {
		return m.overlay(screen, m.renderHelp())
	}

	if m.picker != nil {
		return m.overlay(screen, m.renderRepoPicker())
	}

	if m.userPicker != nil {
		return m.overlay(screen, m.renderUserPicker())
	}

	if m.form != nil {
		return m.overlay(screen, m.renderFilterForm())
	}

	if m.sortMenu != nil {
		return m.overlay(screen, m.renderSortMenu())
	}

	return screen
}

func (m *Model) renderScreen() string {
	if m.screen == screenDetail {
		return m.renderDetail()
	}

	body := fitBlock(strings.Split(m.renderBody(m.bodyHeight()), "\n"), m.width, m.bodyHeight())

	return strings.Join([]string{m.renderHeader(), body, m.renderFooter()}, "\n")
}

func (m *Model) bodyHeight() int {
	return max(m.height-headerLines-footerLines, 0)
}

func (m *Model) visibleRows() int {
	height := m.bodyHeight() - len(m.listNotices())

	if m.list.page.Capped {
		height--
	}

	return max(height/rowHeight, 1)
}

func (m *Model) renderSetup() string {
	lines := []string{m.styles.errText.Bold(true).Render("Can't start herdr-forge")}

	for _, line := range wrapWords(m.setupError().Error(), m.errorTextWidth()) {
		lines = append(lines, m.styles.text.Render(line))
	}

	lines = append(lines, "", m.styles.dim.Render(m.setupCloseText()))
	box := m.styles.errorBox.Render(strings.Join(lines, "\n"))

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) setupError() error {
	if m.fatalErr != nil {
		return m.fatalErr
	}

	if m.setupErr != nil {
		return m.setupErr
	}

	return errors.New("no provider configured")
}

func (m *Model) renderHeader() string {
	return strings.Join([]string{
		m.spread(m.headerTitle(), m.headerStatus()),
		m.renderTabs(),
		m.renderSummaryLine(),
		m.styles.divider.Render(strings.Repeat("─", m.width)),
	}, "\n")
}

func (m *Model) renderTabs() string {
	tabs := make([]string, 0, len(filter.AllTabs()))

	for i, tab := range filter.AllTabs() {
		tabs = append(tabs, m.renderTab(tabKeys[i], tab))
	}

	return strings.Join(tabs, " ")
}

func (m *Model) renderTab(keyText string, tab filter.Tab) string {
	active := tab == m.state.ActiveTab
	count := label{text: m.tabCountText(tab), style: m.styles.dim}

	if active {
		count.style = m.styles.accent
	}

	mark := label{style: m.styles.dim}

	if m.tabModified(tab) {
		mark.text = modifiedGlyph
	}

	return m.renderTabItem(keyText, tab.Label(), mark, active, count)
}

func (m *Model) tabModified(tab filter.Tab) bool {
	return m.me.Username != "" && m.state.Filter(tab, m.me.Username).DiffersFromPreset(m.me.Username)
}

func (m *Model) renderTabItem(keyText, name string, mark label, active bool, badges ...label) string {
	labelStyle := m.styles.subtext

	if active {
		labelStyle = m.styles.title.Background(m.styles.palette.Selection)
		mark.style = mark.style.Background(m.styles.palette.Selection)
	}

	text := labelStyle.Render(" " + keyText + " " + name)

	if mark.text != "" {
		text += mark.style.Render(mark.text)
	}

	for _, badge := range badges {
		if active {
			badge.style = badge.style.Background(m.styles.palette.Selection)
		}

		if badge.text != "" {
			text += badge.style.Render(" " + badge.text)
		}
	}

	return text + labelStyle.Render(" ")
}

func (m *Model) tabCountText(tab filter.Tab) string {
	if err := m.state.Filter(tab, m.me.Username).Validate(); err != nil {
		return "–"
	}

	count, ok := m.tabCounts[string(tab)]

	if !ok {
		return ""
	}

	return strconv.Itoa(count)
}

func (m *Model) renderSummaryLine() string {
	if m.search != nil {
		return m.renderSearchBox()
	}

	items := m.activeFilter().Summary()
	keys := m.renderSummaryKeys()

	if summaryWidth(items)+len(summaryGap)+lipgloss.Width(keys) <= m.width {
		return m.spread(m.renderSummary(items), keys)
	}

	return m.renderSummary(fitSummary(items, m.width))
}

func (m *Model) renderSummary(items []filter.SummaryItem) string {
	parts := make([]string, 0, len(items))

	for _, item := range items {
		parts = append(parts, m.styles.dim.Render(item.Key)+summaryKeyGap+m.styles.text.Render(item.Value))
	}

	return strings.Join(parts, summaryGap)
}

func (m *Model) renderSummaryKeys() string {
	keys := []key.Binding{m.keys.filters, m.keys.search, m.keys.repos, m.keys.sort}

	return strings.Join(hintParts(m.styles, keys), summaryGap)
}

func summaryWidth(items []filter.SummaryItem) int {
	width := len(summaryGap) * max(len(items)-1, 0)

	for _, item := range items {
		width += lipgloss.Width(item.Key) + len(summaryKeyGap) + lipgloss.Width(item.Value)
	}

	return width
}

func fitSummary(items []filter.SummaryItem, width int) []filter.SummaryItem {
	widths := make([]int, len(items))

	for i, item := range items {
		widths[i] = lipgloss.Width(item.Value)
	}

	for excess := summaryWidth(items) - width; excess > 0; excess-- {
		longest := longestCuttable(widths)

		if longest < 0 {
			break
		}

		widths[longest]--
	}

	fitted := slices.Clone(items)

	for i, item := range items {
		fitted[i].Value = ansi.Truncate(item.Value, widths[i], ellipsis)
	}

	return fitted
}

// The last item is the sort, which the design never cuts.
func longestCuttable(widths []int) int {
	longest := -1

	for i, width := range widths[:max(len(widths)-1, 0)] {
		if width > 1 && (longest < 0 || width > widths[longest]) {
			longest = i
		}
	}

	return longest
}

func (m *Model) headerTitle() string {
	title := m.styles.title.Render(m.terms.Name + " " + m.terms.NounPlural)
	account := m.host

	if m.me.Username != "" {
		account += " · @" + m.me.Username
	}

	return title + titleGap + m.styles.subtext.Render(account)
}

func (m *Model) headerStatus() string {
	switch {
	case m.loadErr != nil:
		return m.styles.errText.Render(failedGlyph + " " + m.errorHeadline())
	case m.list.blocked != nil:
		return ""
	case !m.list.loaded || m.list.reordering:
		return m.styles.accent.Render(m.spinner.View() + " loading…")
	case m.list.refreshErr != nil:
		return m.styles.errText.Render(failedGlyph + " refresh failed · data from " + shortAge(m.now().Sub(m.list.updatedAt)) + " ago")
	}

	icon := m.styles.dim.Render(refreshGlyph)

	if m.requests.busy(slotList) {
		icon = m.spinner.View()
	}

	return icon + m.styles.dim.Render(fmt.Sprintf(" updated %s ago · every %ds", shortAge(m.now().Sub(m.list.updatedAt)), int(refreshInterval/time.Second)))
}

func (m *Model) renderBody(height int) string {
	switch {
	case m.loadErr != nil:
		return m.renderLoadError(height)
	case m.list.blocked != nil:
		return m.renderBlocked(height)
	case !m.list.loaded:
		return m.renderLoading()
	}

	notices := m.listNotices()
	listHeight := max(height-len(notices), 0)

	if len(m.list.page.Items) == 0 {
		return strings.Join(append(notices, m.renderEmpty(listHeight)), "\n")
	}

	return strings.Join(append(notices, m.renderListAndPreview(listHeight)), "\n")
}

func (m *Model) renderListAndPreview(height int) string {
	if m.width < minWidthToPreview {
		return m.renderList(m.width, height)
	}

	separator := m.verticalDivider(height)
	listWidth := m.width - previewWidth - lipgloss.Width(dividerGlyph)

	return lipgloss.JoinHorizontal(lipgloss.Top, m.renderList(listWidth, height), separator, m.renderPreview(height))
}

func (m *Model) verticalDivider(height int) string {
	return m.styles.divider.Render(strings.TrimSuffix(strings.Repeat(dividerGlyph+"\n", height), "\n"))
}

func (m *Model) renderFooter() string {
	if m.status.text != "" {
		return m.statusStyle().Render(strings.ReplaceAll(m.status.text, "\n", " · "))
	}

	return renderHints(m.styles, m.hints())
}

func (m *Model) statusStyle() lipgloss.Style {
	if m.status.isError {
		return m.styles.errText
	}

	return m.styles.accent
}

func (m *Model) hints() []key.Binding {
	if m.help.open {
		return m.keys.helpHints(m.helpScrollable())
	}

	if m.screen == screenDetail {
		return m.detailHints()
	}

	if m.picker != nil {
		return m.keys.pickerHints()
	}

	if m.userPicker != nil {
		return m.keys.userPickerHints()
	}

	if m.form != nil {
		return m.keys.formHints(m.form.focused().kind)
	}

	if m.search != nil {
		return m.keys.searchHints()
	}

	if m.sortMenu != nil {
		return m.keys.sortHints()
	}

	if m.loadErr != nil {
		return m.withSwitchHint(m.keys.errorHints())
	}

	return m.withSwitchHint(m.keys.listHints())
}

func (m *Model) spread(left, right string) string {
	gap := max(m.width-lipgloss.Width(left)-lipgloss.Width(right), 1)

	return left + strings.Repeat(" ", gap) + right
}
