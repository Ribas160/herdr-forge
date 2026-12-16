package gitlab

import (
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

var mergeStatusByGitLab = map[string]forge.MergeStatus{
	"MERGEABLE":                      forge.MergeReady,
	"UNCHECKED":                      forge.MergeChecking,
	"CHECKING":                       forge.MergeChecking,
	"PREPARING":                      forge.MergeChecking,
	"APPROVALS_SYNCING":              forge.MergeChecking,
	"CONFLICT":                       forge.MergeConflicts,
	"DRAFT_STATUS":                   forge.MergeDraft,
	"CI_MUST_PASS":                   forge.MergePipeline,
	"CI_STILL_RUNNING":               forge.MergePipeline,
	"SECURITY_POLICY_PIPELINE_CHECK": forge.MergePipeline,
	"NEED_REBASE":                    forge.MergeRebase,
	"NOT_APPROVED":                   forge.MergeApproval,
	"REQUESTED_CHANGES":              forge.MergeApproval,
	"DISCUSSIONS_NOT_RESOLVED":       forge.MergeThreads,
	"COMMITS_STATUS":                 forge.MergeBlocked,
	"NOT_OPEN":                       forge.MergeBlocked,
	"BLOCKED_STATUS":                 forge.MergeBlocked,
	"EXTERNAL_STATUS_CHECKS":         forge.MergeBlocked,
	"JIRA_ASSOCIATION":               forge.MergeBlocked,
	"LOCKED_PATHS":                   forge.MergeBlocked,
	"LOCKED_LFS_FILES":               forge.MergeBlocked,
	"MERGE_TIME":                     forge.MergeBlocked,
	"SECURITY_POLICIES_VIOLATIONS":   forge.MergeBlocked,
	"TITLE_NOT_MATCHING":             forge.MergeBlocked,
}

var pipelineStatusByGitLab = map[string]forge.PipelineStatus{
	"SUCCESS":              forge.PipelinePassed,
	"FAILED":               forge.PipelineFailed,
	"RUNNING":              forge.PipelineRunning,
	"CANCELING":            forge.PipelineRunning,
	"CREATED":              forge.PipelinePending,
	"PENDING":              forge.PipelinePending,
	"WAITING_FOR_RESOURCE": forge.PipelinePending,
	"WAITING_FOR_CALLBACK": forge.PipelinePending,
	"PREPARING":            forge.PipelinePending,
	"SCHEDULED":            forge.PipelinePending,
	"CANCELED":             forge.PipelineCanceled,
	"SKIPPED":              forge.PipelineSkipped,
	"MANUAL":               forge.PipelineManual,
}

var sortByOrder = map[forge.Order]string{
	forge.OrderUpdatedDesc: "UPDATED_DESC",
	forge.OrderUpdatedAsc:  "UPDATED_ASC",
	forge.OrderCreatedDesc: "CREATED_DESC",
	forge.OrderCreatedAsc:  "CREATED_ASC",
}

// The web list's sort keys are not the GraphQL enum lowercased: GitLab's Vue list calls newest first created_date.
var webSortByOrder = map[forge.Order]string{
	forge.OrderUpdatedDesc: "updated_desc",
	forge.OrderUpdatedAsc:  "updated_asc",
	forge.OrderCreatedDesc: "created_date",
	forge.OrderCreatedAsc:  "created_asc",
}

var stateByGitLab = map[string]forge.State{
	"opened": forge.StateOpen,
	"locked": forge.StateOpen,
	"merged": forge.StateMerged,
	"closed": forge.StateClosed,
	"all":    forge.StateOpen,
}

var reviewStateByGitLab = map[string]forge.ReviewState{
	"UNREVIEWED":        forge.ReviewPending,
	"REVIEW_STARTED":    forge.ReviewStarted,
	"REVIEWED":          forge.ReviewReviewed,
	"REQUESTED_CHANGES": forge.ReviewChangesRequested,
	"APPROVED":          forge.ReviewApproved,
	"UNAPPROVED":        forge.ReviewPending,
}

func mapMergeStatus(detailedMergeStatus string, state forge.State) forge.MergeStatus {
	switch state {
	case forge.StateMerged:
		return forge.MergeMerged
	case forge.StateClosed:
		return forge.MergeClosed
	}

	if detailedMergeStatus == "" {
		return forge.MergeChecking
	}

	if status, ok := mergeStatusByGitLab[detailedMergeStatus]; ok {
		return status
	}

	return forge.MergeBlocked
}

func mapPipelineStatus(status string) forge.PipelineStatus {
	if mapped, ok := pipelineStatusByGitLab[strings.ToUpper(status)]; ok {
		return mapped
	}

	return forge.PipelineNone
}

func gitlabSort(order forge.Order) string {
	return sortFor(sortByOrder, order)
}

func webSort(order forge.Order) string {
	return sortFor(webSortByOrder, order)
}

func sortFor(table map[forge.Order]string, order forge.Order) string {
	if sort, ok := table[order]; ok {
		return sort
	}

	return table[forge.OrderUpdatedDesc]
}

func mapState(state string, draft bool) forge.State {
	mapped, ok := stateByGitLab[state]

	if !ok {
		mapped = forge.StateOpen
	}

	if mapped == forge.StateOpen && draft {
		return forge.StateDraft
	}

	return mapped
}

func mapReviewState(state string) forge.ReviewState {
	if mapped, ok := reviewStateByGitLab[state]; ok {
		return mapped
	}

	return forge.ReviewPending
}
