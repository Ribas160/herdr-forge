package forge

import (
	"fmt"
	"strings"
)

func (d Detail) MergeBlockers(terms Terms) []string {
	if d.State == StateMerged || d.State == StateClosed || d.Merge == MergeReady {
		return nil
	}

	candidates := []string{
		d.draftBlocker(),
		d.conflictBlocker(),
		d.rebaseBlocker(),
		d.pipelineBlocker(strings.ToLower(terms.PipelineNoun)),
		d.approvalBlocker(terms.ExactApprovals),
		d.threadBlocker(),
	}

	var blockers []string
	for _, blocker := range candidates {
		if blocker != "" {
			blockers = append(blockers, blocker)
		}
	}

	if len(blockers) == 0 && d.Merge == MergeBlocked {
		return []string{"blocked"}
	}

	return blockers
}

func (d Detail) draftBlocker() string {
	if d.State == StateDraft || d.Merge == MergeDraft {
		return "draft"
	}

	return ""
}

func (d Detail) conflictBlocker() string {
	if d.HasConflicts || d.Merge == MergeConflicts {
		return "conflicts"
	}

	return ""
}

func (d Detail) rebaseBlocker() string {
	if d.NeedsRebase || d.Merge == MergeRebase {
		return "needs rebase"
	}

	return ""
}

func (d Detail) pipelineBlocker(noun string) string {
	switch {
	case d.Merge != MergePipeline:
		return ""
	case d.PipelineStatus == PipelineFailed:
		return "failed " + noun
	}

	return noun + " must pass"
}

func (d Detail) approvalBlocker(exact bool) string {
	missing := d.ApprovalsMissing()

	if missing > 0 && !exact {
		return d.ReviewDecision()
	}

	if missing > 0 {
		return CountPhrase(missing, "approval", "approvals") + " missing"
	}

	if d.Merge == MergeApproval {
		return "needs approval"
	}

	return ""
}

func (d Detail) threadBlocker() string {
	open := d.ThreadsOpen()

	switch {
	case d.Merge != MergeThreads:
		return ""
	case open > 0:
		return CountPhrase(open, "open thread", "open threads")
	}

	return "open threads"
}

func CountPhrase(count int, singular, plural string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}

	return fmt.Sprintf("%d %s", count, plural)
}
