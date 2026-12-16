package github

import (
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func TestMapState(t *testing.T) {
	tests := []struct {
		state string
		draft bool
		want  forge.State
	}{
		{state: "OPEN", want: forge.StateOpen},
		{state: "OPEN", draft: true, want: forge.StateDraft},
		{state: "MERGED", want: forge.StateMerged},
		{state: "CLOSED", want: forge.StateClosed},
		{state: "CLOSED", draft: true, want: forge.StateClosed},
		{state: "SOMETHING_NEW", want: forge.StateOpen},
		{state: "", draft: true, want: forge.StateDraft},
	}

	for _, tt := range tests {
		if got := mapState(tt.state, tt.draft); got != tt.want {
			t.Errorf("mapState(%q, %v) = %q, want %q", tt.state, tt.draft, got, tt.want)
		}
	}
}

func TestMapMergeStatusByMergeState(t *testing.T) {
	tests := []struct {
		value string
		want  forge.MergeStatus
	}{
		{value: "CLEAN", want: forge.MergeReady},
		{value: "HAS_HOOKS", want: forge.MergeReady},
		{value: "UNSTABLE", want: forge.MergeReady},
		{value: "UNKNOWN", want: forge.MergeChecking},
		{value: "", want: forge.MergeChecking},
		{value: "DIRTY", want: forge.MergeConflicts},
		{value: "DRAFT", want: forge.MergeDraft},
		{value: "BEHIND", want: forge.MergeRebase},
		{value: "BLOCKED", want: forge.MergeBlocked},
		{value: "SOMETHING_NEW", want: forge.MergeBlocked},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if got := mapMergeStatus(mergeInputs{state: forge.StateOpen, mergeState: tt.value}); got != tt.want {
				t.Errorf("mapMergeStatus(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestMapMergeStatusOverridesAndBlockedReasons(t *testing.T) {
	tests := []struct {
		name string
		in   mergeInputs
		want forge.MergeStatus
	}{
		{name: "merged wins", in: mergeInputs{state: forge.StateMerged, conflicts: true, mergeState: "DIRTY"}, want: forge.MergeMerged},
		{name: "closed wins", in: mergeInputs{state: forge.StateClosed, mergeState: "CLEAN"}, want: forge.MergeClosed},
		{name: "draft wins over conflicts", in: mergeInputs{state: forge.StateDraft, conflicts: true, mergeState: "DIRTY"}, want: forge.MergeDraft},
		{name: "conflicts while still computing", in: mergeInputs{state: forge.StateOpen, conflicts: true, mergeState: "UNKNOWN"}, want: forge.MergeConflicts},
		{name: "blocked by review", in: mergeInputs{state: forge.StateOpen, mergeState: "BLOCKED", reviewDecision: "REVIEW_REQUIRED", rollupState: "FAILURE"}, want: forge.MergeApproval},
		{name: "blocked by requested changes", in: mergeInputs{state: forge.StateOpen, mergeState: "BLOCKED", reviewDecision: "CHANGES_REQUESTED"}, want: forge.MergeApproval},
		{name: "blocked by failing checks", in: mergeInputs{state: forge.StateOpen, mergeState: "BLOCKED", reviewDecision: "APPROVED", rollupState: "FAILURE"}, want: forge.MergePipeline},
		{name: "blocked by running checks", in: mergeInputs{state: forge.StateOpen, mergeState: "BLOCKED", rollupState: "PENDING"}, want: forge.MergePipeline},
		{name: "blocked by expected checks", in: mergeInputs{state: forge.StateOpen, mergeState: "BLOCKED", rollupState: "EXPECTED"}, want: forge.MergePipeline},
		{name: "blocked for another reason", in: mergeInputs{state: forge.StateOpen, mergeState: "BLOCKED", reviewDecision: "APPROVED", rollupState: "SUCCESS"}, want: forge.MergeBlocked},
		{name: "blocked without checks", in: mergeInputs{state: forge.StateOpen, mergeState: "BLOCKED"}, want: forge.MergeBlocked},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mapMergeStatus(tt.in); got != tt.want {
				t.Errorf("mapMergeStatus(%+v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestMissingApprovals(t *testing.T) {
	tests := map[string]int{"APPROVED": 0, "REVIEW_REQUIRED": 1, "CHANGES_REQUESTED": 1, "": 0, "SOMETHING_NEW": 0}

	for decision, want := range tests {
		if got := missingApprovals(decision); got != want {
			t.Errorf("missingApprovals(%q) = %d, want %d", decision, got, want)
		}
	}
}

func TestConflictsByMergeable(t *testing.T) {
	tests := map[string]bool{"MERGEABLE": false, "CONFLICTING": true, "UNKNOWN": false, "": false}

	for value, want := range tests {
		if got := conflictsByMergeable[value]; got != want {
			t.Errorf("conflictsByMergeable[%q] = %v, want %v", value, got, want)
		}
	}
}

func TestMapRollupStatus(t *testing.T) {
	tests := map[string]forge.PipelineStatus{
		"SUCCESS":       forge.PipelinePassed,
		"FAILURE":       forge.PipelineFailed,
		"ERROR":         forge.PipelineFailed,
		"PENDING":       forge.PipelineRunning,
		"EXPECTED":      forge.PipelinePending,
		"":              forge.PipelineNone,
		"SOMETHING_NEW": forge.PipelineNone,
	}

	for value, want := range tests {
		if got := mapRollupStatus(value); got != want {
			t.Errorf("mapRollupStatus(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestMapCheckRun(t *testing.T) {
	tests := []struct {
		status     string
		conclusion string
		want       forge.PipelineStatus
	}{
		{status: "REQUESTED", want: forge.PipelinePending},
		{status: "QUEUED", want: forge.PipelinePending},
		{status: "WAITING", want: forge.PipelinePending},
		{status: "PENDING", want: forge.PipelinePending},
		{status: "IN_PROGRESS", want: forge.PipelineRunning},
		{status: "COMPLETED", want: forge.PipelineNone},
		{status: "SOMETHING_NEW", want: forge.PipelinePending},
		{status: "COMPLETED", conclusion: "SUCCESS", want: forge.PipelinePassed},
		{status: "COMPLETED", conclusion: "NEUTRAL", want: forge.PipelinePassed},
		{status: "COMPLETED", conclusion: "FAILURE", want: forge.PipelineFailed},
		{status: "COMPLETED", conclusion: "TIMED_OUT", want: forge.PipelineFailed},
		{status: "COMPLETED", conclusion: "STARTUP_FAILURE", want: forge.PipelineFailed},
		{status: "COMPLETED", conclusion: "CANCELLED", want: forge.PipelineCanceled},
		{status: "COMPLETED", conclusion: "STALE", want: forge.PipelineCanceled},
		{status: "COMPLETED", conclusion: "SKIPPED", want: forge.PipelineSkipped},
		{status: "COMPLETED", conclusion: "ACTION_REQUIRED", want: forge.PipelineManual},
		{status: "COMPLETED", conclusion: "SOMETHING_NEW", want: forge.PipelineNone},
	}

	for _, tt := range tests {
		if got := mapCheckRun(tt.status, tt.conclusion); got != tt.want {
			t.Errorf("mapCheckRun(%q, %q) = %q, want %q", tt.status, tt.conclusion, got, tt.want)
		}
	}
}

func TestMapReviewState(t *testing.T) {
	tests := map[string]forge.ReviewState{
		"PENDING":           forge.ReviewStarted,
		"COMMENTED":         forge.ReviewReviewed,
		"APPROVED":          forge.ReviewApproved,
		"CHANGES_REQUESTED": forge.ReviewChangesRequested,
		"DISMISSED":         forge.ReviewPending,
		"SOMETHING_NEW":     forge.ReviewPending,
	}

	for value, want := range tests {
		if got := mapReviewState(value); got != want {
			t.Errorf("mapReviewState(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestStageStatus(t *testing.T) {
	jobs := func(statuses ...forge.PipelineStatus) []forge.Job {
		var list []forge.Job
		for _, status := range statuses {
			list = append(list, forge.Job{Status: status})
		}

		return list
	}

	tests := []struct {
		name string
		jobs []forge.Job
		want forge.PipelineStatus
	}{
		{name: "failure wins", jobs: jobs(forge.PipelinePassed, forge.PipelineRunning, forge.PipelineFailed), want: forge.PipelineFailed},
		{name: "running over pending", jobs: jobs(forge.PipelinePending, forge.PipelineRunning, forge.PipelinePassed), want: forge.PipelineRunning},
		{name: "pending over manual", jobs: jobs(forge.PipelineManual, forge.PipelinePending), want: forge.PipelinePending},
		{name: "manual over canceled", jobs: jobs(forge.PipelineCanceled, forge.PipelineManual), want: forge.PipelineManual},
		{name: "canceled over passed", jobs: jobs(forge.PipelinePassed, forge.PipelineCanceled), want: forge.PipelineCanceled},
		{name: "passed with skipped", jobs: jobs(forge.PipelineSkipped, forge.PipelinePassed), want: forge.PipelinePassed},
		{name: "all skipped", jobs: jobs(forge.PipelineSkipped, forge.PipelineSkipped), want: forge.PipelineSkipped},
		{name: "unknown only", jobs: jobs(forge.PipelineNone), want: forge.PipelineNone},
		{name: "no jobs", want: forge.PipelineNone},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stageStatus(tt.jobs); got != tt.want {
				t.Errorf("stageStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGitHubSort(t *testing.T) {
	tests := []struct {
		order forge.Order
		want  string
	}{
		{order: forge.OrderUpdatedDesc, want: "updated-desc"},
		{order: forge.OrderUpdatedAsc, want: "updated-asc"},
		{order: forge.OrderCreatedDesc, want: "created-desc"},
		{order: forge.OrderCreatedAsc, want: "created-asc"},
		{order: "", want: "updated-desc"},
		{order: "title-asc", want: "updated-desc"},
	}

	for _, tt := range tests {
		if got := githubSort(tt.order); got != tt.want {
			t.Errorf("githubSort(%q) = %q, want %q", tt.order, got, tt.want)
		}
	}
}
