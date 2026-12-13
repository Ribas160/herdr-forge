package ui

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const detailHeaderLines = 5

type detailSection int

const (
	sectionOverview detailSection = iota
	sectionDiscussions
	sectionPipeline
	sectionChanges
)

type detailView struct {
	ref              forge.Ref
	seed             forge.ChangeRequest
	link             *LinkRequest
	data             *forge.Detail
	err              error
	section          detailSection
	description      viewport.Model
	descriptionWidth int
	descriptionShots []placedImage
	parts            map[string][]docPart
	fetchable        []string
	threads          discussionsState
	pipeline         pipelineState
	changes          *forge.Changes
	changesErr       error
	diff             changesState
}

type discussionsState struct {
	cursor     int
	offset     int
	scroll     int
	showSystem bool
}

type pipelineState struct {
	stageCursor int
	stageOffset int
	jobCursor   int
	jobOffset   int
}

type detailResult struct {
	ref    forge.Ref
	detail forge.Detail
}

func (d *detailView) change() forge.ChangeRequest {
	if d.data != nil {
		return d.data.ChangeRequest
	}

	return d.seed
}

func (m *Model) openSelectedDetail() tea.Cmd {
	item, ok := m.list.selectedItem()

	if !ok || m.list.footerSelected() {
		return nil
	}

	return m.openDetail(item, nil)
}

func (m *Model) openDetail(item forge.ChangeRequest, link *LinkRequest) tea.Cmd {
	m.requests.cancel(slotDetail)
	m.requests.cancel(slotChanges)
	m.detail = &detailView{ref: item.Ref, seed: item, link: link, description: viewport.New(), parts: map[string][]docPart{}}
	m.screen = screenDetail

	cached, ok := m.details[item.Ref]

	if !ok {
		return m.fetchDetail(item.Ref)
	}

	m.showDetail(cached)

	// dropStaleDetails keeps list opens fresh; a link can name an MR outside the current page, so refresh it.
	if link != nil {
		return tea.Batch(m.fetchImages(), m.fetchDetail(item.Ref))
	}

	return m.fetchImages()
}

func (m *Model) dropStaleDetails(items []forge.ChangeRequest) {
	for _, item := range items {
		cached, ok := m.details[item.Ref]

		if ok && (!cached.UpdatedAt.Equal(item.UpdatedAt) || cached.PipelineStatus != item.PipelineStatus) {
			delete(m.details, item.Ref)
			delete(m.changes, item.Ref)
		}
	}
}

func (m *Model) closeDetail() {
	m.requests.cancel(slotChanges)
	m.screen = screenList
	m.detail = nil
}

func (m *Model) fetchDetail(ref forge.Ref) tea.Cmd {
	provider := m.provider
	fetch := func(ctx context.Context) (detailResult, error) {
		detail, err := provider.Detail(ctx, ref)

		return detailResult{ref: ref, detail: detail}, err
	}

	return tea.Batch(issue(m.requests, slotDetail, fetch), m.spinner.Tick)
}

func (m *Model) handleDetail(res response[detailResult]) tea.Cmd {
	ref := res.value.ref
	partial, err := partialText(res.err)

	if err != nil {
		m.recordDetailError(ref, err)

		return nil
	}

	m.details[ref] = res.value.detail

	if !m.viewingDetail(ref) {
		return nil
	}

	m.showDetail(res.value.detail)
	m.showPartial(partial)

	return m.fetchImages()
}

func (m *Model) recordDetailError(ref forge.Ref, err error) {
	if !m.viewingDetail(ref) {
		return
	}

	if m.detail.data == nil {
		m.detail.err = err

		return
	}

	m.status = statusMessage{text: "Can't refresh " + ref.String(m.terms) + ": " + err.Error(), isError: true}
}

func (m *Model) viewingDetail(ref forge.Ref) bool {
	return m.screen == screenDetail && m.detail != nil && m.detail.ref == ref
}

func (m *Model) showDetail(detail forge.Detail) {
	first := m.detail.data == nil
	m.detail.data = &detail
	m.detail.err = nil
	m.detail.descriptionWidth = 0
	m.detail.fetchable = m.fetchableImages(detail)
	m.detail.diff.anchors = nil
	m.clampThreads()
	m.placeJobCursor(first)
	m.layoutDetail()
}

func (m *Model) handleDetailKey(msg tea.KeyPressMsg) tea.Cmd {
	if section, ok := sectionForKey(msg); ok {
		return m.showSection(section)
	}

	if m.detail.section == sectionChanges {
		if cmd, handled := m.handleChangesKey(msg); handled {
			return cmd
		}
	}

	switch {
	case key.Matches(msg, m.keys.back):
		m.closeDetail()
	case key.Matches(msg, m.keys.refresh):
		m.detail.err = nil
		m.retryFailedImages()

		return tea.Batch(m.fetchDetail(m.detail.ref), m.refreshChanges())
	case key.Matches(msg, m.keys.help):
		m.openHelp()
	case key.Matches(msg, m.keys.browser):
		return m.openInBrowser(m.detail.change().URL)
	case key.Matches(msg, m.keys.copyURL):
		return m.copyToClipboard(m.detail.change().URL)
	default:
		return m.handleSectionKey(msg)
	}

	return nil
}

func (m *Model) showSection(section detailSection) tea.Cmd {
	if section == sectionDiscussions && m.detail.section == sectionChanges && m.detail.data != nil {
		m.selectDiscussion()
	}

	m.detail.section = section

	if section == sectionChanges {
		return m.enterChanges()
	}

	return nil
}

func (m *Model) handleSectionKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.detail.data == nil {
		return nil
	}

	switch m.detail.section {
	case sectionOverview:
		return m.handleOverviewKey(msg)
	case sectionDiscussions:
		return m.handleDiscussionsKey(msg)
	case sectionPipeline:
		return m.handlePipelineKey(msg)
	}

	return nil
}

func sectionForKey(msg tea.KeyPressMsg) (detailSection, bool) {
	index := slices.Index(sectionKeys, msg.String())

	if index < 0 {
		return 0, false
	}

	return detailSection(index), true
}

func (m *Model) detailBodyHeight() int {
	return max(m.height-m.detailHeaderHeight()-footerLines, 0)
}

func (m *Model) detailHeaderHeight() int {
	if m.detail.link != nil {
		return detailHeaderLines + 1
	}

	return detailHeaderLines
}

func (m *Model) detailHints() []key.Binding {
	if m.detail.section == sectionChanges {
		return m.changesHints()
	}

	if m.detail.data == nil {
		return m.keys.detailHints()
	}

	switch m.detail.section {
	case sectionOverview:
		return m.keys.overviewHints(len(m.detail.descriptionShots) > 0)
	case sectionDiscussions:
		return m.keys.discussionsHints(m.selectedThreadHasImages())
	case sectionPipeline:
		return m.pipelineHints()
	}

	return m.keys.detailHints()
}

func (m *Model) pipelineHints() []key.Binding {
	if len(m.pipelineStages()) > 0 {
		return m.keys.pipelineHints()
	}

	return m.keys.detailHints()
}

func (m *Model) renderDetail() string {
	height := m.detailBodyHeight()
	body := fitBlock(strings.Split(m.renderDetailBody(height), "\n"), m.width, height)

	return strings.Join([]string{m.renderDetailHeader(), body, m.renderFooter()}, "\n")
}

func (m *Model) renderDetailHeader() string {
	change := m.detail.change()
	var lines []string

	if m.detail.link != nil {
		lines = append(lines, m.renderBreadcrumb())
	}

	lines = append(lines,
		m.spreadFit(m.detailTitle(change), m.detailStatus(change)),
		fitText(m.detailBranchLine(change), m.width),
		fitText(m.detailPeopleLine(), m.width),
		ansi.Truncate(m.renderSectionTabs(change), m.width, ellipsis),
		m.styles.divider.Render(strings.Repeat("─", m.width)),
	)

	return strings.Join(lines, "\n")
}

func (m *Model) detailTitle(change forge.ChangeRequest) string {
	bold := m.styles.text.Bold(true)
	title := bold.Render(change.Ref.String(m.terms)) + "  " + bold.Render(change.Title)

	if change.State == "" {
		return title
	}

	state := m.styles.stateLabel(change.State)

	return state.style.Render(state.text) + "  " + title
}

func (m *Model) detailStatus(change forge.ChangeRequest) string {
	if m.detail.data != nil && m.requests.busy(slotDetail) {
		return m.spinner.View() + m.styles.accent.Render(" refreshing…")
	}

	if change.UpdatedAt.IsZero() {
		return ""
	}

	return m.styles.dim.Render("updated " + shortAge(m.now().Sub(change.UpdatedAt)) + " ago")
}

func (m *Model) detailBranchLine(change forge.ChangeRequest) string {
	var parts []string

	if change.SourceBranch != "" {
		parts = append(parts, change.SourceBranch+" → "+change.TargetBranch)
	}

	if change.Author.Username != "" {
		parts = append(parts, "by @"+change.Author.Username)
	}

	if m.detail.data != nil && !m.detail.data.CreatedAt.IsZero() {
		parts = append(parts, "opened "+shortAge(m.now().Sub(m.detail.data.CreatedAt))+" ago")
	}

	line := m.styles.subtext.Render(change.Ref.Repo)

	for _, part := range parts {
		line += m.styles.dim.Render(" · " + part)
	}

	return line
}

func (m *Model) detailPeopleLine() string {
	detail := m.detail.data

	if detail == nil {
		return ""
	}

	parts := []string{
		m.peopleField("assignee", "assignees", assigneeNames(detail.Assignees)),
		m.peopleField("reviewer", "reviewers", reviewerNames(detail.Reviewers)),
	}

	if len(detail.Labels) > 0 {
		parts = append(parts, m.styles.dim.Render("labels ")+m.styles.teal.Render(strings.Join(detail.Labels, " ")))
	}

	return strings.Join(parts, m.styles.dim.Render(" · "))
}

func (m *Model) peopleField(singular, pluralName string, names []string) string {
	switch len(names) {
	case 0:
		return m.styles.dim.Render(singular+" ") + m.styles.text.Render("none")
	case 1:
		return m.styles.dim.Render(singular+" ") + m.styles.text.Render(names[0])
	}

	return m.styles.dim.Render(pluralName+" ") + m.styles.text.Render(strings.Join(names, ", "))
}

func assigneeNames(users []forge.User) []string {
	names := make([]string, 0, len(users))

	for _, user := range users {
		names = append(names, "@"+user.Username)
	}

	return names
}

func reviewerNames(reviewers []forge.Reviewer) []string {
	names := make([]string, 0, len(reviewers))

	for _, reviewer := range reviewers {
		names = append(names, "@"+reviewer.Username+" "+reviewStateWord(reviewer))
	}

	return names
}

func (m *Model) sectionNames() []string {
	return []string{"Overview", "Discussions", m.terms.PipelineNoun, "Changes"}
}

func (m *Model) renderSectionTabs(change forge.ChangeRequest) string {
	badges := [][]label{nil, {m.discussionsBadge(change)}, {m.styles.pipelineLabel(change.PipelineStatus)}, m.changesBadges(change)}
	names := m.sectionNames()
	tabs := make([]string, 0, len(names))

	for i, name := range names {
		tabs = append(tabs, m.renderTabItem(sectionKeys[i], name, label{}, detailSection(i) == m.detail.section, badges[i]...))
	}

	return strings.Join(tabs, " ")
}

func (m *Model) discussionsBadge(change forge.ChangeRequest) label {
	open := change.ThreadsOpen()

	if open == 0 {
		return label{}
	}

	return label{text: strconv.Itoa(open) + " open", style: m.styles.yellow}
}

func (m *Model) renderDetailBody(height int) string {
	detail := m.detail

	switch {
	case detail.section == sectionChanges:
		return m.renderChanges(height)
	case detail.data == nil && detail.err != nil:
		return m.renderDetailError()
	case detail.data == nil:
		return m.styles.accent.Render(m.spinner.View()) + m.styles.subtext.Render(" Loading "+detail.ref.String(m.terms)+" · "+detail.ref.Repo)
	case detail.section == sectionOverview:
		return m.renderOverview(height)
	case detail.section == sectionDiscussions:
		return m.renderDiscussions(height)
	}

	return m.renderPipeline(height)
}

func (m *Model) renderDetailError() string {
	return strings.Join([]string{
		m.styles.errText.Bold(true).Render(failedGlyph + " Can't load " + m.detail.ref.String(m.terms)),
		m.styles.text.Render(m.detail.err.Error()),
		"",
		renderHints(m.styles, []key.Binding{m.keys.retry, m.keys.back}),
	}, "\n")
}

func (m *Model) spreadFit(left, right string) string {
	room := max(m.width-lipgloss.Width(right)-1, 0)

	return m.spread(fitText(left, room), right)
}
