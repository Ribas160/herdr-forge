package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
)

const (
	previewWidth        = 50
	previewPadding      = 2
	fieldLabelWidth     = 11
	minWidthToPreview   = 100
	previewExcerptLines = 6
)

type previewField struct {
	name  string
	value string
	label lipgloss.Style
}

func (m *Model) renderPreview(height int) string {
	width := previewWidth - previewPadding
	item, ok := m.list.selectedItem()

	if !ok {
		return indentBlock(fitBlock(nil, width, height), previewPadding)
	}

	lines := m.previewHeading(item, width)
	lines = append(lines, "")

	for _, field := range m.previewFields(item) {
		lines = append(lines, m.renderPreviewField(field))
	}

	lines = append(lines, m.previewExcerpt(item, width)...)

	lines = fitLines(lines, height-1)
	lines = append(lines, m.styles.accent.Render(plainHints(m.keys.open, m.keys.browser, m.keys.copyURL)))

	return indentBlock(fitBlock(lines, width, height), previewPadding)
}

func (m *Model) previewHeading(item forge.ChangeRequest, width int) []string {
	state := m.styles.stateLabel(item.State)
	lines := []string{m.styles.text.Bold(true).Render(item.Ref.String(m.terms)) + "  " + state.style.Render(state.text)}

	for _, line := range wrapWords(item.Title, width) {
		lines = append(lines, m.styles.text.Bold(true).Render(line))
	}

	branches := fitText(item.SourceBranch+" → "+item.TargetBranch, width)

	return append(lines, m.styles.subtext.Render(item.Ref.Repo), m.styles.dim.Render(branches))
}

func (m *Model) previewFields(item forge.ChangeRequest) []previewField {
	showsCreated := m.activeFilter().Sort.ShowsCreated()

	return []previewField{
		m.previewTextField(m.terms.PipelineNoun, m.previewPipeline(item)),
		m.previewTextField("Merge", m.mergeText(item)),
		m.previewTextField("Approvals", m.styles.text.Render(approvalsText(item, m.terms))),
		m.previewTextField("Threads", m.styles.text.Render(threadsText(item))),
		m.previewTextField("Changes", m.changesText(item)),
		m.dateField("Created", item.CreatedAt, showsCreated),
		m.dateField("Updated", item.UpdatedAt, !showsCreated),
	}
}

func (m *Model) previewTextField(name, value string) previewField {
	return previewField{name: name, value: value, label: m.styles.dim}
}

func (m *Model) dateField(name string, at time.Time, shown bool) previewField {
	text := m.ageText(at, relativeAge)
	style := m.styles.subtext

	if shown {
		style = m.styles.text.Bold(true)
	}

	return previewField{name: name, value: style.Render(text), label: style}
}

func (m *Model) renderPreviewField(field previewField) string {
	return field.label.Render(padRight(field.name, fieldLabelWidth)) + field.value
}

func (m *Model) previewPipeline(item forge.ChangeRequest) string {
	var pipeline *forge.Pipeline

	if detail, ok := m.details[item.Ref]; ok && detail.Pipeline != nil && detail.Pipeline.Status == item.PipelineStatus {
		pipeline = detail.Pipeline
	}

	return m.pipelineSummary(item.PipelineStatus, pipeline, false)
}

func (m *Model) mergeText(item forge.ChangeRequest) string {
	merge := m.styles.mergeLabel(item.Merge, m.terms)
	text := merge.text

	if item.Merge == forge.MergeConflicts && item.TargetBranch != "" {
		text += " with " + item.TargetBranch
	}

	return merge.style.Render(text)
}

func (m *Model) previewExcerpt(item forge.ChangeRequest, width int) []string {
	detail, ok := m.details[item.Ref]

	if !ok {
		return nil
	}

	lines := wrapWords(plainDescription(detail.Description), width)

	if len(lines) == 0 {
		return nil
	}

	if len(lines) > previewExcerptLines {
		lines = lines[:previewExcerptLines]
		lines[previewExcerptLines-1] = ansi.Truncate(lines[previewExcerptLines-1]+" "+ellipsis, width, ellipsis)
	}

	excerpt := []string{""}

	for _, line := range lines {
		excerpt = append(excerpt, m.styles.subtext.Render(line))
	}

	return excerpt
}

// plainDescription flattens markdown for the one-line excerpt; an image becomes its glyph and alt text.
func plainDescription(markdown string) string {
	var parts []string

	for line := range strings.SplitSeq(imagesAsText(markdown), "\n") {
		if text := strings.TrimLeft(strings.TrimSpace(line), "#> "); text != "" {
			parts = append(parts, text)
		}
	}

	return strings.Join(parts, " ")
}

func imagesAsText(markdown string) string {
	var text strings.Builder

	for _, segment := range images.Split(markdown) {
		if segment.Image == nil {
			text.WriteString(segment.Text)

			continue
		}

		text.WriteString(strings.TrimSpace(imageGlyph + " " + strings.Join(strings.Fields(segment.Image.Alt), " ")))
	}

	return text.String()
}

func approvalsText(item forge.ChangeRequest, terms forge.Terms) string {
	text := approvalsCount(item, terms, "")
	waiting := waitingReviewers(item.Reviewers)

	if item.ApprovalsMissing() == 0 || len(waiting) == 0 {
		return text
	}

	return text + " · waiting for " + strings.Join(waiting, ", ")
}

func waitingReviewers(reviewers []forge.Reviewer) []string {
	var names []string

	for _, reviewer := range reviewers {
		if !reviewer.Approved {
			names = append(names, "@"+reviewer.Username)
		}
	}

	return names
}

func threadsText(item forge.ChangeRequest) string {
	if item.ThreadsResolvable == 0 {
		return "none"
	}

	return fmt.Sprintf("%d of %d resolved", item.ThreadsResolved, item.ThreadsResolvable)
}

func (m *Model) changesText(item forge.ChangeRequest) string {
	return m.styles.green.Render(fmt.Sprintf("+%d", item.Additions)) + " " +
		m.styles.errText.Render(fmt.Sprintf("−%d", item.Deletions)) +
		m.styles.text.Render(" · "+forge.CountPhrase(item.Files, "file", "files"))
}
