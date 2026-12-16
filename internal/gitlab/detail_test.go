package gitlab

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const testHost = "gitlab.example.com"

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

func noteURL(id string) string {
	return "https://gitlab.example.com/acme/shop/-/merge_requests/409#note_" + id
}

func TestDetailQueryGolden(t *testing.T) {
	goldenQuery(t, "detail", detailQuery)
}

func TestFetchDetailSendsRepoAndIID(t *testing.T) {
	runner := newFixtureRunner(t, "detail_full.json")

	if _, err := fetchDetail(context.Background(), runner, testHost, shopRef()); err != nil {
		t.Fatalf("fetchDetail() error = %v", err)
	}

	call := runner.call(t, "Detail")
	want := map[string]any{"repo": "acme/shop", "iid": "409"}

	if !reflect.DeepEqual(call.vars, want) {
		t.Errorf("vars = %#v, want %#v", call.vars, want)
	}
}

func TestFetchDetailFull(t *testing.T) {
	runner := newFixtureRunner(t, "detail_full.json")

	got, err := fetchDetail(context.Background(), runner, testHost, shopRef())

	if err != nil {
		t.Fatalf("fetchDetail() error = %v", err)
	}

	want := forge.Detail{
		ChangeRequest: forge.ChangeRequest{
			Ref:               shopRef(),
			Title:             "fix: recalculate order totals after coupon removal",
			URL:               "https://gitlab.example.com/acme/shop/-/merge_requests/409",
			State:             forge.StateOpen,
			Author:            forge.User{Username: "carol"},
			Reviewers:         []forge.Reviewer{{User: forge.User{Username: "bob"}, State: forge.ReviewPending}},
			SourceBranch:      "fix/coupon-totals",
			TargetBranch:      "master",
			CreatedAt:         mustTime(t, "2026-12-08T10:00:00Z"),
			UpdatedAt:         mustTime(t, "2026-12-09T10:00:00Z"),
			HasConflicts:      true,
			Merge:             forge.MergeConflicts,
			PipelineStatus:    forge.PipelineFailed,
			ApprovalsGiven:    0,
			ApprovalsRequired: 1,
			Comments:          3,
			ThreadsResolved:   1,
			ThreadsResolvable: 3,
			Additions:         92,
			Deletions:         18,
			Files:             4,
		},
		Assignees:   []forge.User{{Username: "carol"}, {Username: "dave"}},
		Description: "## Why\n\nTotals were stale.",
		Labels:      []string{"bug", "orders"},
		Diverged:    true,
		NeedsRebase: true,
		Commits:     5,
		Threads: []forge.Thread{
			{
				Resolvable: true,
				File:       "src/Service/CouponService.php",
				Line:       88,
				URL:        noteURL("501"),
				Notes: []forge.Note{
					{Author: forge.User{Username: "bob"}, Body: "This runs inside the transaction.", CreatedAt: mustTime(t, "2026-12-09T08:00:00Z")},
					{Author: forge.User{Username: "carol"}, Body: "Good catch, moving it after commit.", CreatedAt: mustTime(t, "2026-12-09T08:30:00Z")},
				},
			},
			{
				Resolved:   true,
				Resolvable: true,
				URL:        noteURL("503"),
				Notes: []forge.Note{
					{Body: "Please add a changelog entry.", CreatedAt: mustTime(t, "2026-12-09T08:40:00Z")},
				},
			},
			{
				Resolvable: true,
				File:       "src/Order.php",
				Line:       12,
				OldSide:    true,
				URL:        noteURL("504"),
				Notes: []forge.Note{
					{Author: forge.User{Username: "dave"}, Body: "Why was this removed?", CreatedAt: mustTime(t, "2026-12-09T08:50:00Z")},
				},
			},
			{
				URL: noteURL("505"),
				Notes: []forge.Note{
					{Author: forge.User{Username: "carol"}, Body: "added 1 commit", CreatedAt: mustTime(t, "2026-12-09T09:00:00Z"), System: true},
				},
			},
		},
		Pipeline: &forge.Pipeline{
			ID:        "18342",
			Status:    forge.PipelineFailed,
			Duration:  401 * time.Second,
			SHA:       "3f2a1c9e0b7d4a6f8c1e2d3b4a5f6e7d8c9b0a1f",
			CreatedAt: mustTime(t, "2026-12-09T09:00:00Z"),
			User:      forge.User{Username: "carol"},
			Stages: []forge.Stage{
				{
					Name:   "build",
					Status: forge.PipelinePassed,
					Jobs: []forge.Job{
						{Name: "composer-install", Status: forge.PipelinePassed, Duration: 48 * time.Second, URL: "https://gitlab.example.com/acme/shop/-/jobs/1001"},
					},
				},
				{
					Name:   "test",
					Status: forge.PipelineFailed,
					Jobs: []forge.Job{
						{Name: "phpunit", Status: forge.PipelineFailed, Duration: 190 * time.Second, URL: "https://gitlab.example.com/acme/shop/-/jobs/1002"},
						{Name: "phpstan", Status: forge.PipelinePassed, Duration: 65 * time.Second, URL: "https://gitlab.example.com/acme/shop/-/jobs/1003"},
					},
				},
				{
					Name:   "deploy",
					Status: forge.PipelineSkipped,
					Jobs:   []forge.Job{{Name: "deploy-staging", Status: forge.PipelineSkipped}},
				},
			},
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("fetchDetail() =\n%#v\nwant\n%#v", got, want)
	}
}

func TestFetchDetailTruncatedWithoutPipeline(t *testing.T) {
	runner := newFixtureRunner(t, "detail_truncated.json")
	ref := forge.Ref{Repo: "acme/platform/api", Number: 17}

	got, err := fetchDetail(context.Background(), runner, testHost, ref)

	var partial forge.PartialError

	if !errors.As(err, &partial) {
		t.Fatalf("fetchDetail() error = %v, want PartialError", err)
	}

	if !got.ThreadsTruncated {
		t.Error("ThreadsTruncated = false, want true")
	}

	if got.Pipeline != nil {
		t.Errorf("Pipeline = %#v, want nil", got.Pipeline)
	}

	if got.PipelineStatus != forge.PipelineNone {
		t.Errorf("PipelineStatus = %q, want %q", got.PipelineStatus, forge.PipelineNone)
	}

	if got.State != forge.StateDraft || got.Merge != forge.MergeChecking {
		t.Errorf("State, Merge = %q, %q, want draft, checking", got.State, got.Merge)
	}

	if got.Description != "" || got.Labels != nil || got.Assignees != nil || got.Commits != 0 {
		t.Errorf("null fields mapped to %q, %#v, %#v, %d", got.Description, got.Labels, got.Assignees, got.Commits)
	}

	wantThreads := []forge.Thread{{
		Notes: []forge.Note{{
			Author:    forge.User{Username: "dave"},
			Body:      "marked this merge request as draft",
			CreatedAt: mustTime(t, "2026-12-06T10:05:00Z"),
			System:    true,
		}},
	}}

	if !reflect.DeepEqual(got.Threads, wantThreads) {
		t.Errorf("Threads = %#v, want %#v", got.Threads, wantThreads)
	}
}

func TestFetchDetailNotFound(t *testing.T) {
	for _, fixture := range []string{"detail_not_found.json", "detail_no_project.json"} {
		t.Run(fixture, func(t *testing.T) {
			runner := newFixtureRunner(t, fixture)

			_, err := fetchDetail(context.Background(), runner, testHost, shopRef())

			if err == nil || !strings.Contains(err.Error(), "acme/shop!409: not found or no access") {
				t.Errorf("fetchDetail() error = %v, want not found", err)
			}
		})
	}
}

func TestFetchDetailRunnerFailure(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.failures["Detail"] = forge.ErrNetwork

	_, err := fetchDetail(context.Background(), runner, testHost, shopRef())

	if !errors.Is(err, forge.ErrNetwork) {
		t.Errorf("fetchDetail() error = %v, want ErrNetwork", err)
	}
}

func TestFetchDetailRejectsInvalidRef(t *testing.T) {
	refs := []forge.Ref{
		{Number: 409},
		{Repo: "acme/shop"},
		{Repo: "acme/shop", Number: -1},
	}

	for _, ref := range refs {
		runner := newFixtureRunner(t, "")

		_, err := fetchDetail(context.Background(), runner, testHost, ref)

		if !errors.Is(err, errInvalidRef) {
			t.Errorf("fetchDetail(%#v) error = %v, want errInvalidRef", ref, err)
		}

		if len(runner.calls) != 0 {
			t.Errorf("fetchDetail(%#v) sent %d requests, want none", ref, len(runner.calls))
		}
	}
}

func TestFetchDetailInvalidIID(t *testing.T) {
	runner := &fixtureRunner{
		failures:  map[string]error{},
		responses: map[string]fixtureResponse{"Detail": {Data: []byte(`{"project":{"mergeRequest":{"iid":"x"}}}`)}},
	}

	_, err := fetchDetail(context.Background(), runner, testHost, shopRef())

	if err == nil || !strings.Contains(err.Error(), "invalid iid") {
		t.Errorf("fetchDetail() error = %v, want invalid iid", err)
	}
}
