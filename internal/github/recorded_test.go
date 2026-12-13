package github

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	recordedShopRepo    = "acme/shop"
	recordedBillingRepo = "globex/billing"
	recordedMissingRepo = "herdr-forge-missing/none"
	recordedMissingUser = "herdr-forge-no-such-user-zz"
)

var allGroups = []forge.StateGroup{openAnyGroup, mergedGroup, closedGroup}

func recordedProvider(t *testing.T, name string) *Provider {
	t.Helper()

	return NewProvider(testHost, newFixtureRunner(t, filepath.Join("recorded", name+".json")))
}

func goldenParsed(t *testing.T, name string, value any) {
	t.Helper()

	data, err := json.MarshalIndent(value, "", "  ")

	if err != nil {
		t.Fatalf("encode parsed %s: %v", name, err)
	}

	compareGolden(t, filepath.Join("testdata", "golden", "parsed_"+name+".json"), string(data)+"\n")
}

func assertRecordedPage(t *testing.T, provider *Provider, page forge.Page) {
	t.Helper()

	if !slices.IsSortedFunc(page.Items, func(a, b forge.ChangeRequest) int { return b.UpdatedAt.Compare(a.UpdatedAt) }) {
		t.Errorf("items are not sorted by UpdatedAt desc")
	}

	for _, item := range page.Items {
		if ref, ok := provider.ParseURL(item.URL); !ok || ref != item.Ref {
			t.Errorf("ParseURL(%q) = %v, %v, want %v", item.URL, ref, ok, item.Ref)
		}
	}
}

func TestRecordedMe(t *testing.T) {
	got, err := recordedProvider(t, "me").Me(context.Background())

	if err != nil || got != (forge.User{Username: "alice", Name: "Alice Example"}) {
		t.Fatalf("Me() = %#v, %v, want alice", got, err)
	}
}

func TestRecordedListViewer(t *testing.T) {
	provider := recordedProvider(t, "list_viewer")
	query := viewerQuery(forge.RoleAuthor, allGroups...)
	query.Counts = []forge.CountQuery{
		{Tab: "assigned", Query: viewerQuery(forge.RoleAssignee, openExcluded, draftOnly)},
		{Tab: "review", Query: viewerQuery(forge.RoleReviewer, openAnyGroup)},
		{Tab: "custom", Query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Repos: []string{recordedShopRepo, recordedBillingRepo}}},
	}

	page, err := provider.List(context.Background(), query)

	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if page.Total != 1+39+2 || !page.Capped || len(page.Items) != 1+6+2 {
		t.Errorf("Total = %d, Capped = %v, items = %d, want 42, true, 9", page.Total, page.Capped, len(page.Items))
	}

	if want := map[string]int{"assigned": 0, "review": 5, "custom": 87}; !reflect.DeepEqual(page.TabCounts, want) {
		t.Errorf("TabCounts = %v, want %v", page.TabCounts, want)
	}

	assertRecordedPage(t, provider, page)
	goldenParsed(t, "list_viewer", page)
}

func TestRecordedListRepos(t *testing.T) {
	provider := recordedProvider(t, "list_repos")
	query := forge.Query{Groups: allGroups, Repos: []string{recordedShopRepo, recordedBillingRepo, recordedMissingRepo}, Search: "fix"}

	page, err := provider.List(context.Background(), query)

	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if page.Total != 44+354+75 || !page.Capped || len(page.Items) != 18 {
		t.Errorf("Total = %d, Capped = %v, items = %d, want 473, true, 18", page.Total, page.Capped, len(page.Items))
	}

	if want := []string{recordedMissingRepo}; !reflect.DeepEqual(page.MissingRepos, want) {
		t.Errorf("MissingRepos = %v, want %v", page.MissingRepos, want)
	}

	for _, item := range page.Items {
		if item.Ref.Repo != recordedShopRepo && item.Ref.Repo != recordedBillingRepo {
			t.Errorf("item %v is outside the requested repos", item.Ref)
		}
	}

	assertRecordedPage(t, provider, page)
	goldenParsed(t, "list_repos", page)
}

func TestRecordedListUserNotFound(t *testing.T) {
	query := forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Root: forge.RoleAssignee, Assignee: recordedMissingUser}

	_, err := recordedProvider(t, "list_user_not_found").List(context.Background(), query)

	var notFound forge.UserNotFoundError

	if !errors.As(err, &notFound) || notFound.Username != recordedMissingUser {
		t.Fatalf("List() error = %v, want UserNotFoundError for %s", err, recordedMissingUser)
	}
}

func TestRecordedDetailWithChecks(t *testing.T) {
	provider := recordedProvider(t, "detail_checks")
	ref := forge.Ref{Repo: recordedShopRepo, Number: 101}

	detail, err := provider.Detail(context.Background(), ref)

	if err != nil {
		t.Fatalf("Detail() error = %v", err)
	}

	if detail.Ref != ref || detail.State != forge.StateMerged || detail.Pipeline == nil || len(detail.Pipeline.Stages) != 6 {
		t.Fatalf("Detail() = ref %v, state %q, pipeline %+v, want merged %v with 6 stages", detail.Ref, detail.State, detail.Pipeline, ref)
	}

	if detail.Pipeline.Status != forge.PipelineFailed || detail.Pipeline.ID != "" || detail.Pipeline.Duration != 0 {
		t.Errorf("pipeline status %q, ID %q, duration %v, want failed without a single run", detail.Pipeline.Status, detail.Pipeline.ID, detail.Pipeline.Duration)
	}

	for _, stage := range detail.Pipeline.Stages {
		for _, job := range stage.Jobs {
			if !strings.HasPrefix(job.URL, "https://github.com/acme/shop/") {
				t.Errorf("job %s URL = %q, want a URL in the scrubbed repo", job.Name, job.URL)
			}
		}
	}

	assertRecordedThreads(t, provider, ref, detail.Threads, 11)
	goldenParsed(t, "detail_checks", detail)
}

func assertRecordedThreads(t *testing.T, provider *Provider, ref forge.Ref, threads []forge.Thread, want int) {
	t.Helper()

	if len(threads) != want {
		t.Errorf("threads = %d, want %d", len(threads), want)
	}

	if !slices.IsSortedFunc(threads, func(a, b forge.Thread) int { return a.Notes[0].CreatedAt.Compare(b.Notes[0].CreatedAt) }) {
		t.Errorf("threads are not in chronological order")
	}

	for _, thread := range threads {
		if got, ok := provider.ParseURL(thread.URL); !ok || got != ref {
			t.Errorf("thread URL %q parses to %v, %v, want %v", thread.URL, got, ok, ref)
		}
	}
}

func TestRecordedDetailWithoutChecks(t *testing.T) {
	provider := recordedProvider(t, "detail_plain")
	ref := forge.Ref{Repo: recordedShopRepo, Number: 102}

	detail, err := provider.Detail(context.Background(), ref)

	if err != nil {
		t.Fatalf("Detail() error = %v", err)
	}

	if detail.Pipeline != nil || detail.PipelineStatus != forge.PipelineNone || detail.State != forge.StateDraft {
		t.Errorf("Pipeline = %+v, status %q, state %q, want a draft without checks", detail.Pipeline, detail.PipelineStatus, detail.State)
	}

	if !slices.ContainsFunc(detail.Threads, func(thread forge.Thread) bool { return thread.Resolvable && thread.File != "" }) {
		t.Errorf("want a recorded review thread on a file")
	}

	assertRecordedThreads(t, provider, ref, detail.Threads, len(detail.Threads))
	goldenParsed(t, "detail_plain", detail)
}

func TestRecordedSearchRepos(t *testing.T) {
	tests := []struct {
		fixture string
		text    string
		want    int
	}{
		{fixture: "repos_viewer", text: "", want: repoSearchLimit},
		{fixture: "repos_search", text: "a", want: 6},
		{fixture: "repos_owner", text: "acme/", want: 6},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			repos, err := recordedProvider(t, tt.fixture).SearchRepos(context.Background(), tt.text)

			if err != nil {
				t.Fatalf("SearchRepos() error = %v", err)
			}

			if len(repos) != tt.want {
				t.Errorf("repos = %d, want %d", len(repos), tt.want)
			}

			for _, repo := range repos {
				if checkRepo(repo) != nil {
					t.Errorf("repo %q is not an owner/name path", repo)
				}
			}
		})
	}
}

func TestRecordedSearchUsers(t *testing.T) {
	users, err := recordedProvider(t, "users").SearchUsers(context.Background(), "alice")

	if err != nil || len(users) != 6 {
		t.Fatalf("SearchUsers() = %d users, %v, want 6", len(users), err)
	}

	for _, user := range users {
		if checkLogin(user.Username) != nil {
			t.Errorf("user %q is not a valid login", user.Username)
		}
	}
}

func TestRecordedChanges(t *testing.T) {
	tests := []struct {
		fixture string
		number  int
		check   func(forge.ChangedFile) bool
	}{
		{fixture: "changes_renamed", number: 101, check: func(f forge.ChangedFile) bool { return f.Status == forge.FileRenamed && f.OldPath != f.NewPath }},
		{fixture: "changes_image", number: 102, check: func(f forge.ChangedFile) bool { return f.Binary && f.ImageURL != "" }},
		{fixture: "changes_large", number: 103, check: func(f forge.ChangedFile) bool { return f.TooLarge && len(f.Hunks) == 0 }},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			changes, err := recordedProvider(t, tt.fixture).Changes(context.Background(), forge.Ref{Repo: "acme/shop", Number: tt.number})

			if err != nil {
				t.Fatalf("Changes() error = %v", err)
			}

			if !slices.ContainsFunc(changes.Files, tt.check) {
				t.Errorf("no file of the expected kind in %+v", changes.Files)
			}

			for _, file := range changes.Files {
				added, removed := forge.CountLines(file.Hunks)

				if len(file.Hunks) > 0 && (added != file.Additions || removed != file.Deletions) {
					t.Errorf("%s: hunks count +%d −%d, GitHub says +%d −%d", file.NewPath, added, removed, file.Additions, file.Deletions)
				}
			}

			goldenParsed(t, tt.fixture, changes)
		})
	}
}
