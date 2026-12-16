package github

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const testHost = "github.com"

func shopRef() forge.Ref {
	return forge.Ref{Repo: "acme/shop", Number: 409}
}

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()

	parsed, err := time.Parse(time.RFC3339, value)

	if err != nil {
		t.Fatalf("parse time %q: %v", value, err)
	}

	return parsed
}

func shopURL(suffix string) string {
	return "https://github.com/acme/shop/" + suffix
}

func TestDetailQueryGolden(t *testing.T) {
	goldenQuery(t, "detail", detailQuery)
}

func TestFetchDetailSendsOwnerNameAndNumber(t *testing.T) {
	runner := newFixtureRunner(t, "detail_full.json")

	if _, err := fetchDetail(context.Background(), runner, shopRef()); err != nil {
		t.Fatalf("fetchDetail() error = %v", err)
	}

	call := runner.call(t, "Detail")
	want := map[string]any{"owner": "acme", "name": "shop", "number": 409}

	if !reflect.DeepEqual(call.vars, want) {
		t.Errorf("vars = %#v, want %#v", call.vars, want)
	}
}

func TestFetchDetailFull(t *testing.T) {
	got, err := fetchDetail(context.Background(), newFixtureRunner(t, "detail_full.json"), shopRef())

	if err != nil {
		t.Fatalf("fetchDetail() error = %v", err)
	}

	want := forge.Detail{
		ChangeRequest: forge.ChangeRequest{
			Ref:    shopRef(),
			Title:  "Recalculate order totals after coupon removal",
			URL:    shopURL("pull/409"),
			State:  forge.StateOpen,
			Author: forge.User{Username: "carol"},
			Reviewers: []forge.Reviewer{
				{User: forge.User{Username: "dave"}, State: forge.ReviewReviewed},
				{User: forge.User{Username: "bob"}, State: forge.ReviewPending},
			},
			SourceBranch:      "fix/coupon-totals",
			TargetBranch:      "main",
			CreatedAt:         mustTime(t, "2026-12-01T08:00:00Z"),
			UpdatedAt:         mustTime(t, "2026-12-09T10:00:00Z"),
			Merge:             forge.MergeRebase,
			PipelineStatus:    forge.PipelineFailed,
			ApprovalsGiven:    0,
			ApprovalsRequired: 1,
			Comments:          6,
			ThreadsResolved:   1,
			ThreadsResolvable: 3,
			Additions:         25,
			Deletions:         4,
			Files:             2,
		},
		Assignees:   []forge.User{{Username: "carol"}, {Username: "alice"}},
		Description: "Fixes SHOP-123.\n\n- recalculates totals",
		Labels:      []string{"bug", "backend"},
		Diverged:    true,
		NeedsRebase: true,
		Commits:     3,
		Threads: []forge.Thread{
			{
				Resolved:   true,
				Resolvable: true,
				File:       "app/coupon.go",
				Line:       7,
				OldSide:    true,
				Outdated:   true,
				URL:        shopURL("pull/409#discussion_r103"),
				Notes:      []forge.Note{{Body: "Outdated remark.", CreatedAt: mustTime(t, "2026-12-07T09:00:00Z")}},
			},
			{
				URL:   shopURL("pull/409#pullrequestreview-301"),
				Notes: []forge.Note{{Author: forge.User{Username: "dave"}, Body: "A few nits.", CreatedAt: mustTime(t, "2026-12-08T09:30:00Z")}},
			},
			{
				Resolvable: true,
				File:       "app/totals.go",
				Line:       42,
				URL:        shopURL("pull/409#discussion_r101"),
				Notes: []forge.Note{
					{Author: forge.User{Username: "bob"}, Body: "Round before summing?", CreatedAt: mustTime(t, "2026-12-08T10:00:00Z")},
					{Author: forge.User{Username: "carol"}, Body: "Done.", CreatedAt: mustTime(t, "2026-12-08T11:00:00Z")},
				},
			},
			{
				URL:   shopURL("pull/409#issuecomment-201"),
				Notes: []forge.Note{{Author: forge.User{Username: "dave"}, Body: "Looks close.", CreatedAt: mustTime(t, "2026-12-08T12:00:00Z")}},
			},
		},
		ThreadsTruncated: true,
		Pipeline: &forge.Pipeline{
			ID:        "7001",
			Status:    forge.PipelineFailed,
			Duration:  6 * time.Minute,
			SHA:       "0a1b2c3d4e5f60718293a4b5c6d7e8f901234567",
			CreatedAt: mustTime(t, "2026-12-09T09:00:00Z"),
			Stages: []forge.Stage{{
				Name:   "CI",
				Status: forge.PipelineFailed,
				Jobs: []forge.Job{
					{Name: "build", Status: forge.PipelinePassed, Duration: 150 * time.Second, URL: shopURL("actions/runs/7001/job/8001")},
					{Name: "test", Status: forge.PipelineFailed, Duration: 200 * time.Second, URL: shopURL("runs/8002")},
					{Name: "deploy-preview", Status: forge.PipelineSkipped, URL: shopURL("actions/runs/7001/job/8003")},
				},
			}},
		},
	}

	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.MarshalIndent(got, "", "  ")
		wantJSON, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("fetchDetail() mismatch\n--- got ---\n%s\n--- want ---\n%s", gotJSON, wantJSON)
	}
}

func TestFetchDetailMixedChecks(t *testing.T) {
	ref := forge.Ref{Repo: "acme/shop", Number: 52}

	got, err := fetchDetail(context.Background(), newFixtureRunner(t, "detail_mixed_checks.json"), ref)

	if err != nil {
		t.Fatalf("fetchDetail() error = %v", err)
	}

	if got.Merge != forge.MergePipeline || got.ApprovalsGiven != 1 || got.ApprovalsRequired != 1 || got.Labels != nil || got.ThreadsTruncated {
		t.Errorf("merge %q, approvals %d/%d, labels %v, truncated %v", got.Merge, got.ApprovalsGiven, got.ApprovalsRequired, got.Labels, got.ThreadsTruncated)
	}

	want := &forge.Pipeline{
		Status:    forge.PipelineRunning,
		SHA:       "1111111111111111111111111111111111111111",
		CreatedAt: mustTime(t, "2026-12-05T10:58:00Z"),
		Stages: []forge.Stage{
			{Name: "CI", Status: forge.PipelineRunning, Jobs: []forge.Job{
				{Name: "lint", Status: forge.PipelinePassed, Duration: time.Minute, URL: shopURL("actions/runs/7101/job/8101")},
				{Name: "e2e", Status: forge.PipelineRunning, URL: shopURL("actions/runs/7101/job/8102")},
			}},
			{Name: "Docs", Status: forge.PipelinePending, Jobs: []forge.Job{
				{Name: "publish docs", Status: forge.PipelinePending, URL: shopURL("runs/8201")},
			}},
			{Name: "Example Coverage", Status: forge.PipelinePassed, Jobs: []forge.Job{
				{Name: "coverage", Status: forge.PipelinePassed, Duration: 90 * time.Second, URL: "https://ci.example.com/acme/shop/coverage/1"},
			}},
			{Name: "statuses", Status: forge.PipelinePending, Jobs: []forge.Job{
				{Name: "ci/example: build", Status: forge.PipelinePassed, URL: "https://ci.example.com/acme/shop/build/9"},
				{Name: "ci/example: deploy", Status: forge.PipelinePending},
			}},
		},
	}

	if !reflect.DeepEqual(got.Pipeline, want) {
		gotJSON, _ := json.MarshalIndent(got.Pipeline, "", "  ")
		wantJSON, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("Pipeline mismatch\n--- got ---\n%s\n--- want ---\n%s", gotJSON, wantJSON)
	}
}

func TestFetchDetailWithoutChecks(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.responses["Detail"] = fixtureResponse{Data: json.RawMessage(`{"repository":{"pullRequest":{
		"number": 409, "state": "OPEN", "isDraft": true, "repository": {"nameWithOwner": "acme/shop"},
		"statusCheckRollup": null, "reviewThreads": {"nodes": null}, "comments": null, "reviews": null
	}}}`)}

	got, err := fetchDetail(context.Background(), runner, shopRef())

	if err != nil {
		t.Fatalf("fetchDetail() error = %v", err)
	}

	if got.Pipeline != nil || got.PipelineStatus != forge.PipelineNone || got.Threads != nil || got.State != forge.StateDraft || got.Merge != forge.MergeDraft {
		t.Errorf("fetchDetail() = %+v, want a draft without checks or threads", got)
	}
}

func TestFetchDetailNotFound(t *testing.T) {
	tests := []struct {
		name     string
		response fixtureResponse
		wantText string
	}{
		{
			name:     "null repository",
			response: fixtureResponse{Data: json.RawMessage(`{"repository":null}`), Errors: []string{"Could not resolve to a Repository with the name 'acme/shop'."}},
			wantText: "pull request acme/shop#409: not found or no access",
		},
		{
			name:     "null pull request",
			response: fixtureResponse{Data: json.RawMessage(`{"repository":{"pullRequest":null}}`)},
			wantText: "pull request acme/shop#409: not found or no access",
		},
		{name: "malformed", response: fixtureResponse{Data: json.RawMessage(`[]`)}, wantText: "decode pull request detail"},
		{name: "malformed node", response: fixtureResponse{Data: json.RawMessage(`{"repository":{"pullRequest":{"number":"x"}}}`)}, wantText: "decode pull request detail"},
		{name: "malformed extras", response: fixtureResponse{Data: json.RawMessage(`{"repository":{"pullRequest":{"body":5}}}`)}, wantText: "decode pull request detail"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newFixtureRunner(t, "")
			runner.responses["Detail"] = tt.response

			_, err := fetchDetail(context.Background(), runner, shopRef())

			if err == nil || !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("fetchDetail() error = %v, want %q", err, tt.wantText)
			}
		})
	}
}

func TestFetchDetailKeepsPartialData(t *testing.T) {
	runner := newFixtureRunner(t, "detail_full.json")
	response := runner.responses["Detail"]
	response.Errors = []string{"Something went wrong while executing your query."}
	runner.responses["Detail"] = response

	got, err := fetchDetail(context.Background(), runner, shopRef())

	var partial forge.PartialError

	if !errors.As(err, &partial) || got.Ref != shopRef() {
		t.Errorf("fetchDetail() = %v, %v, want the detail with a PartialError", got.Ref, err)
	}
}

func TestFetchDetailRunnerFailure(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.failures["Detail"] = forge.ErrTimeout

	if _, err := fetchDetail(context.Background(), runner, shopRef()); !errors.Is(err, forge.ErrTimeout) {
		t.Errorf("fetchDetail() error = %v, want ErrTimeout", err)
	}
}

func TestFetchDetailRejectsInvalidRefs(t *testing.T) {
	refs := []forge.Ref{
		{Repo: "acme/shop", Number: 0},
		{Repo: "acme", Number: 1},
		{Repo: "acme/shop/extra", Number: 1},
		{Repo: "acme shop/x", Number: 1},
		{Repo: "", Number: 1},
	}

	for _, ref := range refs {
		runner := newFixtureRunner(t, "")

		if _, err := fetchDetail(context.Background(), runner, ref); !errors.Is(err, errInvalidRef) {
			t.Errorf("fetchDetail(%v) error = %v, want errInvalidRef", ref, err)
		}

		if len(runner.calls) != 0 {
			t.Errorf("fetchDetail(%v) sent a request", ref)
		}
	}
}

func TestPipelineDurationNeedsFinishedSingleRun(t *testing.T) {
	started := mustTime(t, "2026-12-05T11:00:00Z")
	ended := started.Add(time.Minute)
	run := &checkSuiteRef{WorkflowRun: &workflowRunRef{DatabaseID: 7}}

	tests := []struct {
		name         string
		nodes        []*contextNode
		wantID       string
		wantDuration time.Duration
	}{
		{
			name:         "one finished run",
			nodes:        []*contextNode{{Typename: typeCheckRun, Conclusion: "SUCCESS", StartedAt: &started, CompletedAt: &ended, CheckSuite: run}},
			wantID:       "7",
			wantDuration: time.Minute,
		},
		{
			name:   "one running run",
			nodes:  []*contextNode{{Typename: typeCheckRun, Status: "IN_PROGRESS", StartedAt: &started, CheckSuite: run}},
			wantID: "7",
		},
		{
			name:  "run plus a status",
			nodes: []*contextNode{{Typename: typeCheckRun, Conclusion: "SUCCESS", StartedAt: &started, CompletedAt: &ended, CheckSuite: run}, {Typename: typeStatusContext, State: "SUCCESS"}},
		},
		{
			name:  "check run without a suite",
			nodes: []*contextNode{{Typename: typeCheckRun, Name: "lone", Conclusion: "SUCCESS"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rollup := &rollupNode{State: "SUCCESS"}
			rollup.Contexts.Nodes = tt.nodes

			pipeline := rollup.pipeline("")

			if pipeline.ID != tt.wantID || pipeline.Duration != tt.wantDuration {
				t.Errorf("pipeline ID %q, duration %v, want %q, %v", pipeline.ID, pipeline.Duration, tt.wantID, tt.wantDuration)
			}
		})
	}
}

func TestPipelineStageWithoutSuiteIsChecks(t *testing.T) {
	rollup := &rollupNode{State: "SUCCESS"}
	rollup.Contexts.Nodes = []*contextNode{{Typename: typeCheckRun, Name: "lone", Conclusion: "SUCCESS"}}

	if stages := rollup.pipeline("").Stages; len(stages) != 1 || stages[0].Name != checksStage {
		t.Errorf("stages = %+v, want one %q stage", stages, checksStage)
	}
}

func TestSpanIgnoresMissingOrReversedTimes(t *testing.T) {
	started := mustTime(t, "2026-12-05T11:00:00Z")
	earlier := started.Add(-time.Minute)

	for _, tt := range []struct{ started, ended *time.Time }{{nil, &started}, {&started, nil}, {&started, &earlier}} {
		if got := span(tt.started, tt.ended); got != 0 {
			t.Errorf("span(%v, %v) = %v, want 0", tt.started, tt.ended, got)
		}
	}
}
