package github

import "github.com/Ribas160/herdr-forge/internal/forge"

const (
	mergeStateBlocked = "BLOCKED"
	reviewApproved    = "APPROVED"
)

var stateByGitHub = map[string]forge.State{
	"OPEN":   forge.StateOpen,
	"MERGED": forge.StateMerged,
	"CLOSED": forge.StateClosed,
}

var conflictsByMergeable = map[string]bool{
	"MERGEABLE":   false,
	"CONFLICTING": true,
	"UNKNOWN":     false,
}

var mergeStatusByGitHub = map[string]forge.MergeStatus{
	"CLEAN":     forge.MergeReady,
	"HAS_HOOKS": forge.MergeReady,
	"UNSTABLE":  forge.MergeReady,
	"UNKNOWN":   forge.MergeChecking,
	"DIRTY":     forge.MergeConflicts,
	"DRAFT":     forge.MergeDraft,
	"BEHIND":    forge.MergeRebase,
	"BLOCKED":   forge.MergeBlocked,
}

var missingApprovalsByDecision = map[string]int{
	"APPROVED":          0,
	"REVIEW_REQUIRED":   1,
	"CHANGES_REQUESTED": 1,
}

var pipelineStatusByRollup = map[string]forge.PipelineStatus{
	"SUCCESS":  forge.PipelinePassed,
	"FAILURE":  forge.PipelineFailed,
	"ERROR":    forge.PipelineFailed,
	"PENDING":  forge.PipelineRunning,
	"EXPECTED": forge.PipelinePending,
}

var pipelineStatusByCheckStatus = map[string]forge.PipelineStatus{
	"REQUESTED":   forge.PipelinePending,
	"QUEUED":      forge.PipelinePending,
	"WAITING":     forge.PipelinePending,
	"PENDING":     forge.PipelinePending,
	"IN_PROGRESS": forge.PipelineRunning,
	"COMPLETED":   forge.PipelineNone,
}

var pipelineStatusByConclusion = map[string]forge.PipelineStatus{
	"SUCCESS":         forge.PipelinePassed,
	"NEUTRAL":         forge.PipelinePassed,
	"FAILURE":         forge.PipelineFailed,
	"TIMED_OUT":       forge.PipelineFailed,
	"STARTUP_FAILURE": forge.PipelineFailed,
	"CANCELLED":       forge.PipelineCanceled,
	"STALE":           forge.PipelineCanceled,
	"SKIPPED":         forge.PipelineSkipped,
	"ACTION_REQUIRED": forge.PipelineManual,
}

var reviewStateByGitHub = map[string]forge.ReviewState{
	"PENDING":           forge.ReviewStarted,
	"COMMENTED":         forge.ReviewReviewed,
	"APPROVED":          forge.ReviewApproved,
	"CHANGES_REQUESTED": forge.ReviewChangesRequested,
	"DISMISSED":         forge.ReviewPending,
}

var sortByOrder = map[forge.Order]string{
	forge.OrderUpdatedDesc: "updated-desc",
	forge.OrderUpdatedAsc:  "updated-asc",
	forge.OrderCreatedDesc: "created-desc",
	forge.OrderCreatedAsc:  "created-asc",
}

var stagePrecedence = []forge.PipelineStatus{
	forge.PipelineFailed,
	forge.PipelineRunning,
	forge.PipelinePending,
	forge.PipelineManual,
	forge.PipelineCanceled,
	forge.PipelinePassed,
	forge.PipelineSkipped,
}

func mapState(state string, draft bool) forge.State {
	mapped := lookup(stateByGitHub, state, forge.StateOpen)

	if mapped == forge.StateOpen && draft {
		return forge.StateDraft
	}

	return mapped
}

type mergeInputs struct {
	state          forge.State
	conflicts      bool
	mergeState     string
	reviewDecision string
	rollupState    string
}

func mapMergeStatus(in mergeInputs) forge.MergeStatus {
	switch in.state {
	case forge.StateMerged:
		return forge.MergeMerged
	case forge.StateClosed:
		return forge.MergeClosed
	case forge.StateDraft:
		return forge.MergeDraft
	}

	if in.conflicts {
		return forge.MergeConflicts
	}

	status, ok := mergeStatusByGitHub[in.mergeState]

	switch {
	case in.mergeState == "":
		return forge.MergeChecking
	case !ok:
		return forge.MergeBlocked
	case in.mergeState == mergeStateBlocked:
		return blockedReason(in)
	}

	return status
}

func blockedReason(in mergeInputs) forge.MergeStatus {
	if missingApprovals(in.reviewDecision) > 0 {
		return forge.MergeApproval
	}

	if pipeline := mapRollupStatus(in.rollupState); pipeline != forge.PipelineNone && pipeline != forge.PipelinePassed {
		return forge.MergePipeline
	}

	return forge.MergeBlocked
}

func missingApprovals(decision string) int {
	return missingApprovalsByDecision[decision]
}

func mapRollupStatus(state string) forge.PipelineStatus {
	return lookup(pipelineStatusByRollup, state, forge.PipelineNone)
}

func mapCheckRun(status, conclusion string) forge.PipelineStatus {
	if conclusion != "" {
		return lookup(pipelineStatusByConclusion, conclusion, forge.PipelineNone)
	}

	return lookup(pipelineStatusByCheckStatus, status, forge.PipelinePending)
}

func mapReviewState(state string) forge.ReviewState {
	return lookup(reviewStateByGitHub, state, forge.ReviewPending)
}

func githubSort(order forge.Order) string {
	return lookup(sortByOrder, order, sortByOrder[forge.OrderUpdatedDesc])
}

func lookup[K comparable, V any](table map[K]V, key K, fallback V) V {
	if mapped, ok := table[key]; ok {
		return mapped
	}

	return fallback
}

func stageStatus(jobs []forge.Job) forge.PipelineStatus {
	for _, status := range stagePrecedence {
		for _, job := range jobs {
			if job.Status == status {
				return status
			}
		}
	}

	return forge.PipelineNone
}
