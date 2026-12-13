package ui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	overviewStatusWidth = 80
	overviewGap         = 2
	statusRightGap      = 1
	bannerPadding       = 1
)

func (m *Model) overviewColumns() (int, int) {
	status := min(overviewStatusWidth, m.width*3/5)
	description := max(m.width-status-lipgloss.Width(dividerGlyph)-overviewGap, 1)

	return status, description
}

func (m *Model) layoutDetail() {
	detail := m.detail
	m.scrollChanges()

	if detail == nil || detail.data == nil {
		return
	}

	_, width := m.overviewColumns()
	detail.description.SetWidth(width)
	detail.description.SetHeight(max(m.detailBodyHeight()-1, 1))
	m.scrollThreads()
	m.scrollPipeline()

	if detail.descriptionWidth == width {
		return
	}

	detail.descriptionWidth = width
	content, shots := m.descriptionContent(width)
	detail.descriptionShots = shots
	detail.description.SetContent(content)
}

// descriptionContent renders the markdown between images with glamour and each image as its own block.
func (m *Model) descriptionContent(width int) (string, []placedImage) {
	description := m.detail.data.Description
	parts := m.docParts(description)

	if !hasImages(parts) {
		return m.renderMarkdown(description, width), nil
	}

	maxCols, maxRows := m.descriptionImageArea()
	var lines []string
	var shots []placedImage

	for _, part := range parts {
		block, shot := m.descriptionBlock(part, maxCols, maxRows)

		if len(block) == 0 {
			continue
		}

		if len(lines) > 0 {
			lines = append(lines, "")
		}

		if shot != nil {
			shot.start = len(lines)
			shots = append(shots, *shot)
		}

		lines = append(lines, block...)
	}

	return strings.Join(lines, "\n"), shots
}

func (m *Model) descriptionBlock(part docPart, maxCols, maxRows int) ([]string, *placedImage) {
	if part.image == nil {
		if strings.TrimSpace(part.text) == "" {
			return nil, nil
		}

		return strings.Split(m.renderMarkdown(part.text, maxCols), "\n"), nil
	}

	picture, caption := m.imageLines(*part.image, maxCols, maxRows, nil)
	block := append(slices.Clone(picture), m.renderSegments(caption))

	return block, &placedImage{ref: *part.image, lines: len(block), width: maxCols}
}

// descriptionImageArea leaves room for the caption under an image in the description viewport.
func (m *Model) descriptionImageArea() (int, int) {
	_, width := m.overviewColumns()

	return width, min(overviewImageRows, max(m.detailBodyHeight()-2, 1))
}

func (m *Model) handleOverviewKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.scrollUp):
		m.detail.description.ScrollUp(1)
	case key.Matches(msg, m.keys.scrollDown):
		m.detail.description.ScrollDown(1)
	case key.Matches(msg, m.keys.openImage):
		shot, ok := m.selectedDescriptionImage()

		if !ok {
			return m.noImageHere()
		}

		return m.openImage(shot.ref)
	}

	return nil
}

func (m *Model) selectedDescriptionImage() (placedImage, bool) {
	viewport := m.detail.description

	return firstVisibleImage(m.detail.descriptionShots, viewport.YOffset(), viewport.Height())
}

func (m *Model) renderOverview(height int) string {
	statusWidth, descriptionWidth := m.overviewColumns()
	status := fitBlock(m.statusLines(*m.detail.data, statusWidth-statusRightGap), statusWidth, height)
	separator := m.verticalDivider(height)
	description := indentBlock(fitBlock(m.descriptionLines(), descriptionWidth, height), overviewGap)

	return lipgloss.JoinHorizontal(lipgloss.Top, status, separator, description)
}

func (m *Model) descriptionLines() []string {
	heading := m.styles.subtext.Bold(true).Render("DESCRIPTION")
	lines := strings.Split(m.detail.description.View(), "\n")

	if shot, ok := m.selectedDescriptionImage(); ok {
		if row := shot.captionLine() - m.detail.description.YOffset(); row >= 0 && row < len(lines) {
			lines[row] = m.selectedCaption(shot)
		}
	}

	return append([]string{heading}, lines...)
}

func (m *Model) statusLines(detail forge.Detail, width int) []string {
	lines := []string{m.styles.subtext.Bold(true).Render("STATUS")}
	lines = append(lines, m.statusField("Merge", m.mergeText(detail.ChangeRequest), m.mergeNote(detail))...)
	lines = append(lines, m.statusField(m.terms.PipelineNoun, m.pipelineSummary(detail.PipelineStatus, detail.Pipeline, true), m.pipelineNote(detail))...)
	lines = append(lines, m.statusField("Approvals", m.styles.text.Render(approvalsDetail(detail.ChangeRequest, m.terms)), "")...)
	lines = append(lines, m.statusField("Threads", m.threadsDetail(detail.ChangeRequest), m.threadsNote(detail))...)
	lines = append(lines, m.statusField("Changes", m.changesText(detail.ChangeRequest)+m.styles.text.Render(" · "+forge.CountPhrase(detail.Commits, "commit", "commits")), "")...)

	if blockers := detail.MergeBlockers(m.terms); len(blockers) > 0 {
		lines = append(lines, "")
		lines = append(lines, m.cantMergeBanner(blockers, width)...)
	}

	return lines
}

func (m *Model) statusField(name, value, note string) []string {
	lines := []string{m.styles.dim.Render(padRight(name, fieldLabelWidth)) + value}

	if note != "" {
		lines = append(lines, strings.Repeat(" ", fieldLabelWidth)+m.styles.dim.Render(note))
	}

	return lines
}

func (m *Model) mergeNote(detail forge.Detail) string {
	rebase := detail.HasConflicts || detail.NeedsRebase
	hint := "rebase locally or in " + m.terms.Name

	switch {
	case detail.Diverged && rebase:
		return "diverged from " + detail.TargetBranch + " · " + hint
	case detail.Diverged:
		return "diverged from " + detail.TargetBranch
	case rebase:
		return hint
	}

	return ""
}

func (m *Model) pipelineNote(detail forge.Detail) string {
	if detail.Pipeline == nil {
		return ""
	}

	return "press " + sectionKeys[sectionPipeline] + " for the jobs"
}

func (m *Model) threadsDetail(change forge.ChangeRequest) string {
	text := m.styles.text.Render(threadsText(change))

	if open := change.ThreadsOpen(); open > 0 {
		text += m.styles.text.Render(" · ") + m.styles.yellow.Render(fmt.Sprintf("%d open", open))
	}

	return text
}

func (m *Model) threadsNote(detail forge.Detail) string {
	if len(detail.Threads) == 0 {
		return ""
	}

	return "press " + sectionKeys[sectionDiscussions] + " for the threads"
}

func approvalsDetail(change forge.ChangeRequest, terms forge.Terms) string {
	text := approvalsCount(change, terms, " required")

	if len(change.Reviewers) == 0 {
		return text
	}

	return text + " · " + strings.Join(reviewerNames(change.Reviewers), ", ")
}

func (m *Model) cantMergeBanner(blockers []string, width int) []string {
	style := m.styles.errText.Background(m.styles.palette.ErrorBg)
	pad := strings.Repeat(" ", bannerPadding)
	textWidth := max(width-2*bannerPadding, 1)
	lines := wrapWords("Can't merge: "+strings.Join(blockers, ", "), textWidth)

	for i, line := range lines {
		lines[i] = style.Render(pad + padRight(line, textWidth) + pad)
	}

	return lines
}

func (m *Model) pipelineSummary(status forge.PipelineStatus, pipeline *forge.Pipeline, withJob bool) string {
	base := m.styles.pipelineLabel(status)

	if pipeline == nil {
		return base.style.Render(base.text)
	}

	parts := []string{base.text}

	if stage, job, ok := failedAt(pipeline); ok && status == forge.PipelineFailed {
		parts[0] += " at " + stage

		if withJob && job != "" {
			parts = append(parts, job)
		}
	}

	if pipeline.Duration > 0 {
		parts = append(parts, formatDuration(pipeline.Duration))
	}

	return base.style.Render(strings.Join(parts, " · "))
}

func failedAt(pipeline *forge.Pipeline) (string, string, bool) {
	stageIndex, jobIndex, ok := firstFailure(pipeline)

	if !ok {
		return "", "", false
	}

	stage := pipeline.Stages[stageIndex]

	if jobIndex < 0 {
		return stage.Name, "", true
	}

	return stage.Name, stage.Jobs[jobIndex].Name, true
}
