package gitlab

import (
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func TestMapMergeStatus(t *testing.T) {
	tests := []struct {
		value string
		want  forge.MergeStatus
	}{
		{value: "MERGEABLE", want: forge.MergeReady},
		{value: "UNCHECKED", want: forge.MergeChecking},
		{value: "CHECKING", want: forge.MergeChecking},
		{value: "PREPARING", want: forge.MergeChecking},
		{value: "APPROVALS_SYNCING", want: forge.MergeChecking},
		{value: "", want: forge.MergeChecking},
		{value: "CONFLICT", want: forge.MergeConflicts},
		{value: "DRAFT_STATUS", want: forge.MergeDraft},
		{value: "CI_MUST_PASS", want: forge.MergePipeline},
		{value: "CI_STILL_RUNNING", want: forge.MergePipeline},
		{value: "SECURITY_POLICY_PIPELINE_CHECK", want: forge.MergePipeline},
		{value: "NEED_REBASE", want: forge.MergeRebase},
		{value: "NOT_APPROVED", want: forge.MergeApproval},
		{value: "REQUESTED_CHANGES", want: forge.MergeApproval},
		{value: "DISCUSSIONS_NOT_RESOLVED", want: forge.MergeThreads},
		{value: "COMMITS_STATUS", want: forge.MergeBlocked},
		{value: "NOT_OPEN", want: forge.MergeBlocked},
		{value: "BLOCKED_STATUS", want: forge.MergeBlocked},
		{value: "EXTERNAL_STATUS_CHECKS", want: forge.MergeBlocked},
		{value: "JIRA_ASSOCIATION", want: forge.MergeBlocked},
		{value: "LOCKED_PATHS", want: forge.MergeBlocked},
		{value: "LOCKED_LFS_FILES", want: forge.MergeBlocked},
		{value: "MERGE_TIME", want: forge.MergeBlocked},
		{value: "SECURITY_POLICIES_VIOLATIONS", want: forge.MergeBlocked},
		{value: "TITLE_NOT_MATCHING", want: forge.MergeBlocked},
		{value: "SOMETHING_NEW", want: forge.MergeBlocked},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if got := mapMergeStatus(tt.value, forge.StateOpen); got != tt.want {
				t.Errorf("mapMergeStatus(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestMapMergeStatusStateOverrides(t *testing.T) {
	tests := []struct {
		state forge.State
		want  forge.MergeStatus
	}{
		{state: forge.StateMerged, want: forge.MergeMerged},
		{state: forge.StateClosed, want: forge.MergeClosed},
		{state: forge.StateDraft, want: forge.MergeConflicts},
	}

	for _, tt := range tests {
		t.Run(string(tt.state), func(t *testing.T) {
			if got := mapMergeStatus("CONFLICT", tt.state); got != tt.want {
				t.Errorf("mapMergeStatus(CONFLICT, %q) = %q, want %q", tt.state, got, tt.want)
			}
		})
	}
}

func TestMapPipelineStatus(t *testing.T) {
	tests := []struct {
		value string
		want  forge.PipelineStatus
	}{
		{value: "SUCCESS", want: forge.PipelinePassed},
		{value: "FAILED", want: forge.PipelineFailed},
		{value: "RUNNING", want: forge.PipelineRunning},
		{value: "CANCELING", want: forge.PipelineRunning},
		{value: "CREATED", want: forge.PipelinePending},
		{value: "PENDING", want: forge.PipelinePending},
		{value: "WAITING_FOR_RESOURCE", want: forge.PipelinePending},
		{value: "WAITING_FOR_CALLBACK", want: forge.PipelinePending},
		{value: "PREPARING", want: forge.PipelinePending},
		{value: "SCHEDULED", want: forge.PipelinePending},
		{value: "CANCELED", want: forge.PipelineCanceled},
		{value: "SKIPPED", want: forge.PipelineSkipped},
		{value: "MANUAL", want: forge.PipelineManual},
		{value: "", want: forge.PipelineNone},
		{value: "SOMETHING_NEW", want: forge.PipelineNone},
		{value: "success", want: forge.PipelinePassed},
		{value: "waiting_for_resource", want: forge.PipelinePending},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if got := mapPipelineStatus(tt.value); got != tt.want {
				t.Errorf("mapPipelineStatus(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestMapState(t *testing.T) {
	tests := []struct {
		value string
		draft bool
		want  forge.State
	}{
		{value: "opened", want: forge.StateOpen},
		{value: "opened", draft: true, want: forge.StateDraft},
		{value: "locked", want: forge.StateOpen},
		{value: "locked", draft: true, want: forge.StateDraft},
		{value: "merged", want: forge.StateMerged},
		{value: "merged", draft: true, want: forge.StateMerged},
		{value: "closed", want: forge.StateClosed},
		{value: "closed", draft: true, want: forge.StateClosed},
		{value: "all", want: forge.StateOpen},
		{value: "reopened", want: forge.StateOpen},
		{value: "", draft: true, want: forge.StateDraft},
	}

	for _, tt := range tests {
		if got := mapState(tt.value, tt.draft); got != tt.want {
			t.Errorf("mapState(%q, %v) = %q, want %q", tt.value, tt.draft, got, tt.want)
		}
	}
}

func TestMapReviewState(t *testing.T) {
	tests := []struct {
		value string
		want  forge.ReviewState
	}{
		{value: "UNREVIEWED", want: forge.ReviewPending},
		{value: "REVIEW_STARTED", want: forge.ReviewStarted},
		{value: "REVIEWED", want: forge.ReviewReviewed},
		{value: "REQUESTED_CHANGES", want: forge.ReviewChangesRequested},
		{value: "APPROVED", want: forge.ReviewApproved},
		{value: "UNAPPROVED", want: forge.ReviewPending},
		{value: "", want: forge.ReviewPending},
		{value: "SOMETHING_NEW", want: forge.ReviewPending},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if got := mapReviewState(tt.value); got != tt.want {
				t.Errorf("mapReviewState(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestGitLabSort(t *testing.T) {
	tests := []struct {
		order forge.Order
		want  string
	}{
		{order: forge.OrderUpdatedDesc, want: "UPDATED_DESC"},
		{order: forge.OrderUpdatedAsc, want: "UPDATED_ASC"},
		{order: forge.OrderCreatedDesc, want: "CREATED_DESC"},
		{order: forge.OrderCreatedAsc, want: "CREATED_ASC"},
		{order: "", want: "UPDATED_DESC"},
		{order: "title-asc", want: "UPDATED_DESC"},
	}

	for _, tt := range tests {
		if got := gitlabSort(tt.order); got != tt.want {
			t.Errorf("gitlabSort(%q) = %q, want %q", tt.order, got, tt.want)
		}
	}
}

func TestWebSort(t *testing.T) {
	tests := []struct {
		order forge.Order
		want  string
	}{
		{order: forge.OrderUpdatedDesc, want: "updated_desc"},
		{order: forge.OrderUpdatedAsc, want: "updated_asc"},
		{order: forge.OrderCreatedDesc, want: "created_date"},
		{order: forge.OrderCreatedAsc, want: "created_asc"},
		{order: "", want: "updated_desc"},
		{order: "title-asc", want: "updated_desc"},
	}

	for _, tt := range tests {
		if got := webSort(tt.order); got != tt.want {
			t.Errorf("webSort(%q) = %q, want %q", tt.order, got, tt.want)
		}
	}
}
