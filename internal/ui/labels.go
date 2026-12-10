package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	failedGlyph     = "✗"
	imageGlyph      = "▣"
	refreshGlyph    = "↻"
	commentsGlyph   = "✎"
	selectionMarker = "▸ "
	dividerGlyph    = "│"
	modifiedGlyph   = "*"
)

type label struct {
	text  string
	glyph string
	word  string
	style lipgloss.Style
}

func glyphLabel(glyph, word string, style lipgloss.Style) label {
	return label{text: glyph + " " + word, glyph: glyph, word: word, style: style}
}

func (s styles) stateLabel(state forge.State) label {
	switch state {
	case forge.StateDraft:
		return glyphLabel("◐", "draft", s.peach)
	case forge.StateMerged:
		return glyphLabel("◆", "merged", s.mauve)
	case forge.StateClosed:
		return glyphLabel("○", "closed", s.errText)
	}

	return glyphLabel("●", "open", s.green)
}

func (s styles) stateGlyph(state forge.State) label {
	full := s.stateLabel(state)

	return label{text: full.glyph, style: full.style}
}

func (s styles) pipelineLabel(status forge.PipelineStatus) label {
	switch status {
	case forge.PipelinePassed:
		return glyphLabel("✓", "passed", s.green)
	case forge.PipelineFailed:
		return glyphLabel(failedGlyph, "failed", s.errText)
	case forge.PipelineRunning:
		return glyphLabel("●", "running", s.accent)
	case forge.PipelinePending:
		return glyphLabel("○", "pending", s.yellow)
	case forge.PipelineCanceled:
		return glyphLabel("⊘", "canceled", s.dim)
	case forge.PipelineSkipped:
		return glyphLabel("⊘", "skipped", s.dim)
	case forge.PipelineManual:
		return glyphLabel("○", "manual", s.dim)
	}

	return glyphLabel("–", "no CI", s.dim)
}

func (s styles) pipelineGlyph(status forge.PipelineStatus) label {
	full := s.pipelineLabel(status)

	return label{text: full.glyph, style: full.style}
}

func (s styles) mergeLabel(status forge.MergeStatus, terms forge.Terms) label {
	switch status {
	case forge.MergeReady:
		return label{text: "ready to merge", style: s.green}
	case forge.MergeConflicts:
		return glyphLabel(failedGlyph, "conflicts", s.errText)
	case forge.MergeRebase:
		return label{text: "needs rebase", style: s.yellow}
	case forge.MergePipeline:
		return label{text: strings.ToLower(terms.PipelineNoun) + " must pass", style: s.yellow}
	case forge.MergeApproval:
		return label{text: "needs approval", style: s.yellow}
	case forge.MergeThreads:
		return label{text: "open threads", style: s.yellow}
	case forge.MergeBlocked:
		return label{text: "blocked", style: s.yellow}
	case forge.MergeDraft:
		return label{text: "draft", style: s.dim}
	case forge.MergeMerged:
		return label{text: "merged", style: s.mauve}
	case forge.MergeClosed:
		return label{text: "closed", style: s.dim}
	}

	return label{text: "checking…", style: s.dim}
}

func (s styles) approvalsLabel(cr forge.ChangeRequest, terms forge.Terms) label {
	text := fmt.Sprintf("✓ %d/%d", cr.ApprovalsGiven, cr.ApprovalsRequired)

	if !terms.ExactApprovals {
		text = fmt.Sprintf("✓ %d", cr.ApprovalsGiven)
	}

	switch {
	case cr.ApprovalsMissing() > 0:
		return label{text: text, style: s.yellow}
	case cr.ApprovalsRequired > 0:
		return label{text: text, style: s.green}
	}

	return label{text: text, style: s.dim}
}

func (s styles) threadStatusLabel(thread shownThread) label {
	switch {
	case thread.systemOnly:
		return label{text: "system", style: s.dim}
	case !thread.thread.Resolvable:
		return label{text: "comment", style: s.dim}
	case thread.thread.Resolved:
		return glyphLabel("✓", "resolved", s.green)
	}

	return glyphLabel("○", "open", s.yellow)
}

func (s styles) checkbox(selected bool) label {
	if selected {
		return label{text: "[x]", style: s.green}
	}

	return label{text: "[ ]", style: s.dim}
}

func (s styles) radio(picked bool) label {
	if picked {
		return label{text: "(•)", style: s.green}
	}

	return label{text: "( )", style: s.dim}
}

func approvalsCount(change forge.ChangeRequest, terms forge.Terms, suffix string) string {
	if decision := change.ReviewDecision(); !terms.ExactApprovals && decision != "" {
		return decision
	}

	if change.ApprovalsRequired == 0 {
		return "none required"
	}

	return fmt.Sprintf("%d of %d", change.ApprovalsGiven, change.ApprovalsRequired) + suffix
}

func reviewStateWord(reviewer forge.Reviewer) string {
	if reviewer.Approved {
		return "approved"
	}

	switch reviewer.State {
	case forge.ReviewStarted:
		return "reviewing"
	case forge.ReviewReviewed:
		return "reviewed"
	case forge.ReviewChangesRequested:
		return "requested changes"
	case forge.ReviewApproved:
		return "approved"
	}

	return "pending"
}
