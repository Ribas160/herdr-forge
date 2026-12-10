package forge

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

var (
	gitlabTerms = Terms{Name: "GitLab", Noun: "MR", NounPlural: "MRs", RefPrefix: "!", PipelineNoun: "Pipeline", ExactApprovals: true}
	githubTerms = Terms{Name: "GitHub", Noun: "PR", NounPlural: "PRs", RefPrefix: "#", PipelineNoun: "Checks"}
)

func TestRefString(t *testing.T) {
	ref := Ref{Repo: "acme/shop", Number: 409}

	if got := ref.String(gitlabTerms); got != "!409" {
		t.Errorf("String() = %q, want %q", got, "!409")
	}

	if got := ref.String(Terms{RefPrefix: "#"}); got != "#409" {
		t.Errorf("String() = %q, want %q", got, "#409")
	}
}

func TestThreadsOpen(t *testing.T) {
	tests := []struct {
		name       string
		resolved   int
		resolvable int
		want       int
	}{
		{name: "zero threads", want: 0},
		{name: "some open", resolved: 3, resolvable: 7, want: 4},
		{name: "all resolved", resolved: 5, resolvable: 5, want: 0},
		{name: "inconsistent counts never go negative", resolved: 6, resolvable: 5, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cr := ChangeRequest{ThreadsResolved: tt.resolved, ThreadsResolvable: tt.resolvable}

			if got := cr.ThreadsOpen(); got != tt.want {
				t.Errorf("ThreadsOpen() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestApprovalsMissing(t *testing.T) {
	tests := []struct {
		name     string
		given    int
		required int
		want     int
	}{
		{name: "no rules", want: 0},
		{name: "one missing", given: 0, required: 1, want: 1},
		{name: "more given than required", given: 3, required: 2, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cr := ChangeRequest{ApprovalsGiven: tt.given, ApprovalsRequired: tt.required}

			if got := cr.ApprovalsMissing(); got != tt.want {
				t.Errorf("ApprovalsMissing() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestMergeBlockers(t *testing.T) {
	tests := []struct {
		name   string
		detail Detail
		want   []string
	}{
		{
			name: "design example",
			detail: detail(ChangeRequest{
				State:             StateOpen,
				Merge:             MergeConflicts,
				HasConflicts:      true,
				PipelineStatus:    PipelineFailed,
				ApprovalsRequired: 1,
				ThreadsResolved:   3,
				ThreadsResolvable: 7,
			}),
			want: []string{"conflicts", "1 approval missing"},
		},
		{
			name:   "failed pipeline that must pass",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergePipeline, PipelineStatus: PipelineFailed}),
			want:   []string{"failed pipeline"},
		},
		{
			name:   "failed pipeline and open threads that do not block",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeApproval, PipelineStatus: PipelineFailed, ApprovalsRequired: 1, ThreadsResolvable: 1}),
			want:   []string{"1 approval missing"},
		},
		{
			name:   "checking lists only definite blockers",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeChecking, PipelineStatus: PipelineFailed, ThreadsResolvable: 2, HasConflicts: true}),
			want:   []string{"conflicts"},
		},
		{
			name:   "ready to merge has no blockers",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeReady, ThreadsResolvable: 2}),
			want:   nil,
		},
		{
			name: "merged MR has no blockers",
			detail: detail(ChangeRequest{
				State:             StateMerged,
				Merge:             MergeMerged,
				ApprovalsRequired: 2,
				ThreadsResolvable: 3,
			}),
			want: nil,
		},
		{
			name:   "closed MR has no blockers",
			detail: detail(ChangeRequest{State: StateClosed, Merge: MergeClosed, HasConflicts: true}),
			want:   nil,
		},
		{
			name:   "checking status is not a blocker",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeChecking, PipelineStatus: PipelinePassed}),
			want:   nil,
		},
		{
			name:   "no pipeline and zero threads",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergePipeline, PipelineStatus: PipelineNone}),
			want:   []string{"pipeline must pass"},
		},
		{
			name:   "draft",
			detail: detail(ChangeRequest{State: StateDraft, Merge: MergeDraft}),
			want:   []string{"draft"},
		},
		{
			name:   "needs rebase from detail flag",
			detail: Detail{ChangeRequest: ChangeRequest{State: StateOpen, Merge: MergeChecking}, NeedsRebase: true},
			want:   []string{"needs rebase"},
		},
		{
			name:   "needs rebase from merge status",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeRebase}),
			want:   []string{"needs rebase"},
		},
		{
			name:   "approval status without missing count",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeApproval}),
			want:   []string{"needs approval"},
		},
		{
			name:   "several approvals missing",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeApproval, ApprovalsGiven: 1, ApprovalsRequired: 3}),
			want:   []string{"2 approvals missing"},
		},
		{
			name:   "one open thread",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeThreads, ThreadsResolved: 1, ThreadsResolvable: 2}),
			want:   []string{"1 open thread"},
		},
		{
			name:   "threads status without counts",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeThreads}),
			want:   []string{"open threads"},
		},
		{
			name:   "blocked without known reason",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeBlocked}),
			want:   []string{"blocked"},
		},
		{
			name:   "blocked with a known reason lists only the reason",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeBlocked, PipelineStatus: PipelineFailed, ApprovalsRequired: 1}),
			want:   []string{"1 approval missing"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.detail.MergeBlockers(gitlabTerms)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("MergeBlockers() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestMergeBlockersWithoutExactApprovals(t *testing.T) {
	changesRequested := []Reviewer{{User: User{Username: "bob"}, State: ReviewChangesRequested}}
	tests := []struct {
		name   string
		detail Detail
		want   []string
	}{
		{
			name:   "review required",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeApproval, ApprovalsGiven: 1, ApprovalsRequired: 2}),
			want:   []string{"review required"},
		},
		{
			name:   "changes requested",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergeApproval, ApprovalsRequired: 1, Reviewers: changesRequested}),
			want:   []string{"changes requested"},
		},
		{
			name:   "failed checks",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergePipeline, PipelineStatus: PipelineFailed}),
			want:   []string{"failed checks"},
		},
		{
			name:   "checks must pass",
			detail: detail(ChangeRequest{State: StateOpen, Merge: MergePipeline, PipelineStatus: PipelineRunning}),
			want:   []string{"checks must pass"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.detail.MergeBlockers(githubTerms); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("MergeBlockers() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestReviewDecision(t *testing.T) {
	changesRequested := []Reviewer{{User: User{Username: "bob"}, State: ReviewChangesRequested}}
	tests := []struct {
		name   string
		change ChangeRequest
		want   string
	}{
		{name: "nothing required", change: ChangeRequest{}, want: ""},
		{name: "review required", change: ChangeRequest{ApprovalsRequired: 1}, want: "review required"},
		{name: "changes requested", change: ChangeRequest{ApprovalsGiven: 1, ApprovalsRequired: 2, Reviewers: changesRequested}, want: "changes requested"},
		{name: "approved", change: ChangeRequest{ApprovalsGiven: 2, ApprovalsRequired: 2}, want: "approved"},
		{name: "approved without rules", change: ChangeRequest{ApprovalsGiven: 1}, want: "approved"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.change.ReviewDecision(); got != tt.want {
				t.Errorf("ReviewDecision() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPartialError(t *testing.T) {
	err := PartialError{Messages: []string{"first", "second"}}

	if err.Error() != "first" {
		t.Errorf("Error() = %q, want %q", err.Error(), "first")
	}

	if (PartialError{}).Error() != "partial result" {
		t.Errorf("empty Error() = %q", PartialError{}.Error())
	}

	var partial PartialError

	if !errors.As(fmt.Errorf("list: %w", err), &partial) {
		t.Fatal("errors.As did not find PartialError")
	}
}

func TestUserNotFoundError(t *testing.T) {
	err := fmt.Errorf("list: %w", UserNotFoundError{Username: "bob"})

	if errors.Is(err, ErrUnauthorized) {
		t.Error("errors.Is(err, ErrUnauthorized) = true")
	}

	var notFound UserNotFoundError

	if !errors.As(err, &notFound) || notFound.Username != "bob" {
		t.Errorf("errors.As gave %#v", notFound)
	}

	if got := notFound.Error(); got != "user @bob not found" {
		t.Errorf("Error() = %q", got)
	}
}

func TestAuthError(t *testing.T) {
	err := fmt.Errorf("me: %w", AuthError{Status: 401, Message: "HTTP 401"})

	if !errors.Is(err, ErrUnauthorized) {
		t.Error("errors.Is(err, ErrUnauthorized) = false")
	}

	var auth AuthError

	if !errors.As(err, &auth) || auth.Status != 401 {
		t.Errorf("errors.As gave %#v", auth)
	}

	if got := auth.Error(); got != "not authorized: HTTP 401" {
		t.Errorf("Error() = %q", got)
	}
}

func detail(cr ChangeRequest) Detail {
	return Detail{ChangeRequest: cr}
}
