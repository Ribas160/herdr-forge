package ui

import (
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
	stageGap            = 1
	stageChrome         = 4
	minStageWidth       = 24
	maxStageWidth       = 40
	shortSHALength      = 7
	pipelineHeaderLines = 2
	pipelineFooterLines = 2
	stageBorderLines    = 2
	stageTitleFill      = 2
	stageTopChrome      = 3
	minStageTopFill     = 1
	jobRowSpaces        = 4
)

type pipelineLayout struct {
	cardWidth int
	visible   int
	jobRows   int
}

func (m *Model) pipelineStages() []forge.Stage {
	if m.detail.data.Pipeline == nil {
		return nil
	}

	return m.detail.data.Pipeline.Stages
}

func (m *Model) selectedStage() (forge.Stage, bool) {
	stages := m.pipelineStages()

	if m.detail.pipeline.stageCursor >= len(stages) {
		return forge.Stage{}, false
	}

	return stages[m.detail.pipeline.stageCursor], true
}

func (m *Model) selectedJob() (forge.Job, bool) {
	stage, ok := m.selectedStage()

	if !ok || m.detail.pipeline.jobCursor >= len(stage.Jobs) {
		return forge.Job{}, false
	}

	return stage.Jobs[m.detail.pipeline.jobCursor], true
}

func (m *Model) handlePipelineKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.stageLeft):
		m.moveStage(-1)
	case key.Matches(msg, m.keys.stageRight):
		m.moveStage(1)
	case key.Matches(msg, m.keys.jobUp):
		m.moveJob(-1)
	case key.Matches(msg, m.keys.jobDown):
		m.moveJob(1)
	case key.Matches(msg, m.keys.jobOpen):
		return m.openSelectedJob()
	}

	return nil
}

func (m *Model) moveStage(delta int) {
	d := m.detail
	d.pipeline.stageCursor = max(min(d.pipeline.stageCursor+delta, len(m.pipelineStages())-1), 0)
	d.pipeline.jobOffset = 0
	m.clampJobs()
	m.scrollPipeline()
}

func (m *Model) moveJob(delta int) {
	stage, ok := m.selectedStage()

	if !ok {
		return
	}

	m.detail.pipeline.jobCursor = max(min(m.detail.pipeline.jobCursor+delta, len(stage.Jobs)-1), 0)
	m.scrollPipeline()
}

func (m *Model) openSelectedJob() tea.Cmd {
	job, ok := m.selectedJob()

	if !ok || job.URL == "" {
		return nil
	}

	return m.openInBrowser(job.URL)
}

func (m *Model) placeJobCursor(first bool) {
	if first && m.detail.data.Pipeline != nil {
		m.detail.pipeline.stageCursor, m.detail.pipeline.jobCursor = failedJobPosition(m.detail.data.Pipeline)
	}

	m.detail.pipeline.stageCursor = max(min(m.detail.pipeline.stageCursor, len(m.pipelineStages())-1), 0)
	m.clampJobs()
}

func (m *Model) clampJobs() {
	stage, _ := m.selectedStage()
	m.detail.pipeline.jobCursor = max(min(m.detail.pipeline.jobCursor, len(stage.Jobs)-1), 0)
}

func failedJobPosition(pipeline *forge.Pipeline) (int, int) {
	stageIndex, jobIndex, ok := firstFailure(pipeline)

	if !ok {
		return 0, 0
	}

	return stageIndex, max(jobIndex, 0)
}

func firstFailure(pipeline *forge.Pipeline) (int, int, bool) {
	stageIndex := slices.IndexFunc(pipeline.Stages, func(stage forge.Stage) bool {
		return stage.Status == forge.PipelineFailed
	})

	if stageIndex < 0 {
		return 0, 0, false
	}

	jobIndex := slices.IndexFunc(pipeline.Stages[stageIndex].Jobs, func(job forge.Job) bool {
		return job.Status == forge.PipelineFailed
	})

	return stageIndex, jobIndex, true
}

func (m *Model) scrollPipeline() {
	stages := m.pipelineStages()

	if len(stages) == 0 {
		return
	}

	d := m.detail
	layout := m.pipelineLayout(stages, m.detailBodyHeight())
	d.pipeline.stageOffset = scrollWindow(d.pipeline.stageOffset, d.pipeline.stageCursor, layout.visible, len(stages))
	d.pipeline.jobOffset = scrollWindow(d.pipeline.jobOffset, d.pipeline.jobCursor, layout.jobRows, len(stages[d.pipeline.stageCursor].Jobs))
}

func (m *Model) pipelineLayout(stages []forge.Stage, height int) pipelineLayout {
	cardWidth, visible := stageColumns(m.naturalStageWidth(stages), len(stages), m.width)
	chrome := pipelineHeaderLines + stageBorderLines + pipelineFooterLines

	if visible < len(stages) {
		chrome++
	}

	return pipelineLayout{cardWidth: cardWidth, visible: visible, jobRows: max(min(mostJobs(stages), height-chrome), 1)}
}

func stageColumns(natural, count, width int) (int, int) {
	fitAll := (width - stageGap*(count-1)) / count

	if natural <= fitAll {
		return natural, count
	}

	if fitAll >= minStageWidth {
		return fitAll, count
	}

	card := min(max(min(natural, maxStageWidth), minStageWidth), width)

	return card, max((width+stageGap)/(card+stageGap), 1)
}

func mostJobs(stages []forge.Stage) int {
	most := 1

	for _, stage := range stages {
		most = max(most, len(stage.Jobs))
	}

	return most
}

func (m *Model) naturalStageWidth(stages []forge.Stage) int {
	widest := 0

	for _, stage := range stages {
		widest = max(widest, lipgloss.Width(m.stageTitle(stage))+stageTitleFill)

		for _, job := range stage.Jobs {
			widest = max(widest, lipgloss.Width(selectionMarker+m.jobText(job)))
		}
	}

	return widest + stageChrome
}

func (m *Model) stageTitle(stage forge.Stage) string {
	return stage.Name + " " + m.styles.pipelineGlyph(stage.Status).text
}

func (m *Model) jobText(job forge.Job) string {
	return m.styles.pipelineGlyph(job.Status).text + " " + job.Name + " " + jobSuffix(m.styles, job)
}

func jobSuffix(s styles, job forge.Job) string {
	if job.Duration > 0 {
		return formatDuration(job.Duration)
	}

	return statusWord(s, job.Status)
}

func statusWord(s styles, status forge.PipelineStatus) string {
	if status == forge.PipelineNone {
		return "unknown"
	}

	return s.pipelineLabel(status).word
}

func (m *Model) renderPipeline(height int) string {
	pipeline := m.detail.data.Pipeline

	if pipeline == nil {
		return m.styles.dim.Render("No " + strings.ToLower(m.terms.PipelineNoun))
	}

	lines := []string{fitText(m.pipelineHeader(pipeline), m.width), ""}

	if len(pipeline.Stages) == 0 {
		return strings.Join(append(lines, m.styles.dim.Render("No jobs")), "\n")
	}

	layout := m.pipelineLayout(pipeline.Stages, height)
	lines = append(lines, m.renderStageCards(pipeline.Stages, layout)...)

	if layout.visible < len(pipeline.Stages) {
		lines = append(lines, m.stageWindowLine(len(pipeline.Stages), layout.visible))
	}

	return strings.Join(append(lines, "", fitText(m.jobInfo(), m.width)), "\n")
}

func (m *Model) pipelineHeader(pipeline *forge.Pipeline) string {
	status := m.styles.pipelineLabel(pipeline.Status)
	parts := []string{m.styles.text.Bold(true).Render(m.pipelineTitle(pipeline)), status.style.Render(status.text)}

	if pipeline.Duration > 0 {
		parts = append(parts, m.styles.subtext.Render(formatDuration(pipeline.Duration)))
	}

	if revision := m.pipelineRevision(pipeline); revision != "" {
		parts = append(parts, m.styles.subtext.Render(revision))
	}

	if started := m.pipelineStarted(pipeline); started != "" {
		parts = append(parts, m.styles.dim.Render(started))
	}

	return strings.Join(parts, m.styles.dim.Render(" · "))
}

// A provider leaves the ID empty when the checks come from several runs; there is no single number then.
func (m *Model) pipelineTitle(pipeline *forge.Pipeline) string {
	if pipeline.ID == "" {
		return m.terms.PipelineNoun
	}

	return m.terms.PipelineNoun + " #" + pipeline.ID
}

func (m *Model) pipelineRevision(pipeline *forge.Pipeline) string {
	var parts []string

	if branch := m.detail.change().SourceBranch; branch != "" {
		parts = append(parts, branch)
	}

	if pipeline.SHA != "" {
		parts = append(parts, "@ "+ansi.Truncate(pipeline.SHA, shortSHALength, ""))
	}

	return strings.Join(parts, " ")
}

func (m *Model) pipelineStarted(pipeline *forge.Pipeline) string {
	var parts []string

	if !pipeline.CreatedAt.IsZero() {
		parts = append(parts, "started "+shortAge(m.now().Sub(pipeline.CreatedAt))+" ago")
	}

	if pipeline.User.Username != "" {
		parts = append(parts, "by @"+pipeline.User.Username)
	}

	return strings.Join(parts, " ")
}

func (m *Model) renderStageCards(stages []forge.Stage, layout pipelineLayout) []string {
	end := min(m.detail.pipeline.stageOffset+layout.visible, len(stages))
	var lines []string

	for index := m.detail.pipeline.stageOffset; index < end; index++ {
		card := m.renderStageCard(stages[index], index, layout)

		if lines == nil {
			lines = card

			continue
		}

		for row := range lines {
			lines[row] += strings.Repeat(" ", stageGap) + card[row]
		}
	}

	return lines
}

func (m *Model) renderStageCard(stage forge.Stage, index int, layout pipelineLayout) []string {
	border := m.styles.divider
	selected := index == m.detail.pipeline.stageCursor
	inner := max(layout.cardWidth-stageBorderLines, 0)
	offset := 0

	if stage.Status == forge.PipelineFailed {
		border = m.styles.errText
	}

	if selected {
		offset = m.detail.pipeline.jobOffset
	}

	lines := []string{m.stageTop(stage, selected, border, inner)}

	for row := range layout.jobRows {
		lines = append(lines, border.Render("│")+m.stageRow(stage, selected, offset+row, inner)+border.Render("│"))
	}

	return append(lines, m.stageBottom(len(stage.Jobs), offset, layout.jobRows, border, inner))
}

func (m *Model) stageTop(stage forge.Stage, selected bool, border lipgloss.Style, inner int) string {
	glyph := m.styles.pipelineGlyph(stage.Status)
	nameStyle := m.styles.text

	if selected {
		nameStyle = m.styles.accent.Bold(true)
	}

	room := max(inner-lipgloss.Width(glyph.text)-stageTopChrome-minStageTopFill, 0)
	name := ansi.Truncate(stage.Name, room, ellipsis)
	fill := max(inner-lipgloss.Width(name)-lipgloss.Width(glyph.text)-stageTopChrome, 0)

	return border.Render("┌ ") + nameStyle.Render(name) + " " + glyph.style.Render(glyph.text) + " " + border.Render(strings.Repeat("─", fill)+"┐")
}

func (m *Model) stageRow(stage forge.Stage, selected bool, index, inner int) string {
	if index >= len(stage.Jobs) {
		if index == 0 {
			return padRight(" "+m.styles.dim.Render("no jobs"), inner)
		}

		return strings.Repeat(" ", inner)
	}

	return m.jobRow(stage.Jobs[index], selected && index == m.detail.pipeline.jobCursor, inner)
}

func (m *Model) jobRow(job forge.Job, selected bool, inner int) string {
	p := painter{background: m.styles.palette.Selection, selected: selected}
	glyph := m.styles.pipelineGlyph(job.Status)
	suffix := jobSuffix(m.styles, job)
	marker := strings.Repeat(" ", lipgloss.Width(selectionMarker))

	if selected {
		marker = selectionMarker
	}

	fixed := jobRowSpaces + lipgloss.Width(marker) + lipgloss.Width(glyph.text) + lipgloss.Width(suffix)
	name := ansi.Truncate(job.Name, max(inner-fixed, 0), ellipsis)
	used := fixed + lipgloss.Width(name)

	return p.gap(" ") + p.paint(m.styles.accent, marker) + p.paint(glyph.style, glyph.text) + p.gap(" ") +
		p.paint(m.styles.text, name) + p.gap(" ") + p.paint(m.styles.dim, suffix) + p.gap(strings.Repeat(" ", max(inner-used, 0)+1))
}

func (m *Model) stageBottom(jobs, offset, rows int, border lipgloss.Style, inner int) string {
	var hidden []string

	if offset > 0 {
		hidden = append(hidden, "↑ "+strconv.Itoa(offset))
	}

	if below := jobs - offset - rows; below > 0 {
		hidden = append(hidden, "↓ "+strconv.Itoa(below))
	}

	text := ""

	if len(hidden) > 0 {
		text = " " + strings.Join(hidden, " ") + " more "
	}

	if lipgloss.Width(text)+1 > inner {
		text = ""
	}

	fill := inner - lipgloss.Width(text)

	if text == "" {
		return border.Render("└" + strings.Repeat("─", fill) + "┘")
	}

	return border.Render("└─") + m.styles.dim.Render(text) + border.Render(strings.Repeat("─", fill-1)+"┘")
}

func (m *Model) stageWindowLine(count, visible int) string {
	left, right := "", ""

	if before := m.detail.pipeline.stageOffset; before > 0 {
		left = "← " + forge.CountPhrase(before, "more stage", "more stages")
	}

	if after := count - m.detail.pipeline.stageOffset - visible; after > 0 {
		right = forge.CountPhrase(after, "more stage", "more stages") + " →"
	}

	return m.styles.dim.Render(m.spread(left, right))
}

func (m *Model) jobInfo() string {
	stage, ok := m.selectedStage()

	if !ok {
		return ""
	}

	job, ok := m.selectedJob()

	if !ok {
		return m.styles.dim.Render(stage.Name + " has no jobs")
	}

	status := m.styles.pipelineLabel(job.Status)
	info := m.styles.text.Render(job.Name) + " " + status.style.Render(jobPhrase(m.styles, job))

	if job.URL != "" {
		info += m.styles.dim.Render(" · " + keyText(m.keys.jobOpen) + " opens the job log in the browser")
	}

	return info
}

func jobPhrase(s styles, job forge.Job) string {
	word := statusWord(s, job.Status)

	if job.Duration <= 0 {
		return word
	}

	duration := formatDuration(job.Duration)

	switch job.Status {
	case forge.PipelineFailed, forge.PipelineCanceled:
		return word + " after " + duration
	case forge.PipelinePassed:
		return word + " in " + duration
	case forge.PipelineRunning:
		return word + " for " + duration
	}

	return word + " · " + duration
}
