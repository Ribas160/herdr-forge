package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	rowHeight       = 2
	pipelineWidth   = 10
	ageWidth        = 3
	approvalsWidth  = 5
	commentsWidth   = 4
	mergeWidth      = 18
	columnGap       = "   "
	narrowColumnGap = "  "
	rowEdgeSpaces   = 2
	noDate          = "–"
)

type listState struct {
	page        forge.Page
	loaded      bool
	selected    int
	offset      int
	updatedAt   time.Time
	attemptedAt time.Time
	refreshErr  error
	blocked     error
	reordering  bool
}

func (l listState) selectedItem() (forge.ChangeRequest, bool) {
	if l.selected < 0 || l.selected >= len(l.page.Items) {
		return forge.ChangeRequest{}, false
	}

	return l.page.Items[l.selected], true
}

func (l listState) footerSelected() bool {
	return l.page.Capped && l.selected == len(l.page.Items)
}

func (l listState) lastIndex() int {
	last := len(l.page.Items) - 1

	if l.page.Capped {
		last++
	}

	return last
}

func (l *listState) apply(page forge.Page) {
	previous, hadSelection := l.selectedItem()
	l.page = page
	l.loaded = true
	l.selected = l.indexAfterReload(previous.Ref, hadSelection)
}

func (l *listState) arrange(sort filter.Sort) {
	if !l.loaded {
		return
	}

	page := l.page
	page.Items = filter.Arrange(l.page.Items, sort)
	l.apply(page)
}

func (l listState) indexAfterReload(ref forge.Ref, hadSelection bool) int {
	if hadSelection {
		index := slices.IndexFunc(l.page.Items, func(item forge.ChangeRequest) bool {
			return item.Ref == ref
		})

		if index >= 0 {
			return index
		}
	}

	return min(l.selected, max(l.lastIndex(), 0))
}

func (l *listState) move(delta int) {
	if l.lastIndex() < 0 {
		return
	}

	l.selected = min(max(l.selected+delta, 0), l.lastIndex())
}

func (l *listState) scroll(rows int) {
	target := min(l.selected, len(l.page.Items)-1)
	l.offset = scrollWindow(l.offset, target, rows, len(l.page.Items))
}

func (m *Model) renderList(width, height int) string {
	rowLines := height
	var footer []string

	if m.list.page.Capped {
		rowLines--
		footer = []string{m.renderCappedFooter(width)}
	}

	items := m.list.page.Items
	end := min(m.list.offset+rowLines/rowHeight, len(items))
	refWidth := m.refWidth(items)
	lines := make([]string, 0, height)

	for i := m.list.offset; i < end; i++ {
		lines = append(lines, m.renderRow(items[i], width, refWidth, i == m.list.selected)...)
	}

	lines = fitLines(lines, rowLines)

	return fitBlock(append(lines, footer...), width, height)
}

func (m *Model) refWidth(items []forge.ChangeRequest) int {
	width := 0

	for _, item := range items {
		width = max(width, lipgloss.Width(item.Ref.String(m.terms)))
	}

	return width
}

func (m *Model) renderRow(item forge.ChangeRequest, width, refWidth int, selected bool) []string {
	p := painter{background: m.styles.palette.Selection, selected: selected}
	glyph := m.styles.stateGlyph(item.State)
	ref := " " + padRight(item.Ref.String(m.terms), refWidth) + narrowColumnGap
	pipeline := m.styles.pipelineLabel(item.PipelineStatus)
	age := padLeft(m.ageText(m.listDate(item), shortAge), ageWidth)
	indent := lipgloss.Width(glyph.text + ref)
	titleWidth := width - indent - pipelineWidth - len(columnGap) - ageWidth - rowEdgeSpaces
	titleStyle := m.styles.text

	if selected {
		titleStyle = titleStyle.Bold(true)
	}

	first := p.paint(glyph.style, glyph.text) +
		p.paint(m.styles.text, ref) +
		p.paint(titleStyle, fitText(item.Title, titleWidth)+" ") +
		p.paint(pipeline.style, padRight(pipeline.text, pipelineWidth)) +
		p.gap(columnGap) +
		p.paint(m.styles.dim, age) +
		p.gap(" ")

	return []string{first, m.renderRowDetails(item, width, indent, p)}
}

func (m *Model) listDate(item forge.ChangeRequest) time.Time {
	if m.activeFilter().Sort.ShowsCreated() {
		return item.CreatedAt
	}

	return item.UpdatedAt
}

func (m *Model) ageText(at time.Time, format func(time.Duration) string) string {
	if at.IsZero() {
		return noDate
	}

	return format(m.now().Sub(at))
}

func (m *Model) renderRowDetails(item forge.ChangeRequest, width, indent int, p painter) string {
	approvals := m.styles.approvalsLabel(item, m.terms)
	comments := commentsGlyph + " " + strconv.Itoa(item.Comments)
	merge := m.styles.mergeLabel(item.Merge, m.terms)
	meta := shortRepo(item.Ref.Repo) + " · @" + item.Author.Username + " · " + item.SourceBranch
	metaWidth := width - indent - approvalsWidth - commentsWidth - mergeWidth - 2*len(narrowColumnGap) - rowEdgeSpaces

	return p.gap(strings.Repeat(" ", indent)) +
		p.paint(m.styles.dim, fitText(meta, metaWidth)+" ") +
		p.paint(approvals.style, padRight(approvals.text, approvalsWidth)) +
		p.gap(narrowColumnGap) +
		p.paint(m.styles.dim, padRight(comments, commentsWidth)) +
		p.gap(narrowColumnGap) +
		p.paint(merge.style, padLeft(merge.text, mergeWidth)) +
		p.gap(" ")
}

func (m *Model) renderCappedFooter(width int) string {
	p := painter{background: m.styles.palette.Selection, selected: m.list.footerSelected()}
	shown := fmt.Sprintf("showing %d of %d · ", len(m.list.page.Items), m.list.page.Total)
	note := m.cappedSortNote()
	rest := " opens the full list in " + m.terms.Name
	used := lipgloss.Width(shown) + lipgloss.Width(note) + lipgloss.Width(keyText(m.keys.browser)) + lipgloss.Width(rest)

	return p.paint(m.styles.dim, shown) +
		p.paint(m.styles.yellow, note) +
		p.paint(m.styles.accent, keyText(m.keys.browser)) +
		p.paint(m.styles.dim, rest) +
		p.gap(strings.Repeat(" ", max(width-used, 0)))
}

func (m *Model) cappedSortNote() string {
	if !m.activeFilter().Sort.Local() {
		return ""
	}

	return fmt.Sprintf("sorted within the %d loaded · ", len(m.list.page.Items))
}

func shortRepo(path string) string {
	_, rest, found := strings.Cut(path, "/")

	if !found {
		return path
	}

	return rest
}
