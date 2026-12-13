package gitlab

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
	recordedOrdersRepo  = "acme/platform/services/orders"
	recordedOtherRepo   = "acme/group/repo-9"
	recordedMissingRepo = "herdr-forge-missing/none"
	recordedMissingUser = "herdr-forge-no-such-user-zz"
)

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

	if err != nil || got.Username != "alice" {
		t.Fatalf("Me() = %#v, %v, want alice", got, err)
	}
}

func TestRecordedListViewer(t *testing.T) {
	provider := recordedProvider(t, "list_viewer")
	query := viewerQuery(forge.RoleAssignee, openAny, mergedGroup, closedGroup)
	query.Counts = []forge.CountQuery{
		{Tab: "review", Query: viewerQuery(forge.RoleReviewer, openAny)},
		{Tab: "authored", Query: viewerQuery(forge.RoleAuthor, openAny)},
		{Tab: "custom", Query: forge.Query{Groups: []forge.StateGroup{openAny}, Repos: []string{recordedOrdersRepo, recordedOtherRepo}}},
	}

	page, err := provider.List(context.Background(), query)

	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if page.Total != 18+579+32 || !page.Capped || len(page.Items) != 18 {
		t.Errorf("Total = %d, Capped = %v, items = %d, want 629, true, 18", page.Total, page.Capped, len(page.Items))
	}

	if want := map[string]int{"review": 1, "authored": 17, "custom": 1}; !reflect.DeepEqual(page.TabCounts, want) {
		t.Errorf("TabCounts = %v, want %v", page.TabCounts, want)
	}

	assertRecordedPage(t, provider, page)
	goldenParsed(t, "list_viewer", page)
}

func TestRecordedListProjects(t *testing.T) {
	provider := recordedProvider(t, "list_projects")
	query := forge.Query{
		Groups: []forge.StateGroup{openAny, mergedGroup, closedGroup},
		Repos:  []string{recordedOrdersRepo, recordedOtherRepo, recordedMissingRepo},
	}

	page, err := provider.List(context.Background(), query)

	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if page.Total != 2 || page.Capped || len(page.Items) != 2 {
		t.Errorf("Total = %d, Capped = %v, items = %d, want 2, false, 2", page.Total, page.Capped, len(page.Items))
	}

	if want := []string{recordedMissingRepo}; !reflect.DeepEqual(page.MissingRepos, want) {
		t.Errorf("MissingRepos = %v, want %v", page.MissingRepos, want)
	}

	assertRecordedPage(t, provider, page)
	goldenParsed(t, "list_projects", page)
}

func TestRecordedListUserEmpty(t *testing.T) {
	query := forge.Query{Groups: []forge.StateGroup{openAny, mergedGroup}, Root: forge.RoleReviewer, Reviewer: "alice", Author: "bob"}

	page, err := recordedProvider(t, "list_user").List(context.Background(), query)

	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if page.Total != 0 || page.Capped || len(page.Items) != 0 || len(page.MissingRepos) != 0 {
		t.Errorf("List() = %+v, want an empty page", page)
	}
}

func TestRecordedListUserNotFound(t *testing.T) {
	query := forge.Query{Groups: []forge.StateGroup{openAny}, Root: forge.RoleAssignee, Assignee: recordedMissingUser}

	_, err := recordedProvider(t, "list_user_not_found").List(context.Background(), query)

	var notFound forge.UserNotFoundError

	if !errors.As(err, &notFound) || notFound.Username != recordedMissingUser {
		t.Fatalf("List() error = %v, want UserNotFoundError for %s", err, recordedMissingUser)
	}
}

func TestRecordedDetailWithPipeline(t *testing.T) {
	provider := recordedProvider(t, "detail_pipeline")
	ref := forge.Ref{Repo: "acme/platform/auth", Number: 121}

	detail, err := provider.Detail(context.Background(), ref)

	if err != nil {
		t.Fatalf("Detail() error = %v", err)
	}

	if detail.Ref != ref || detail.Pipeline == nil || detail.Pipeline.ID != "3001" || len(detail.Pipeline.Stages) != 2 {
		t.Fatalf("Detail() = ref %v, pipeline %+v, want %v with pipeline 3001 in 2 stages", detail.Ref, detail.Pipeline, ref)
	}

	for _, stage := range detail.Pipeline.Stages {
		for _, job := range stage.Jobs {
			if !strings.HasPrefix(job.URL, "https://gitlab.example.com/acme/platform/auth/-/jobs/") {
				t.Errorf("job %s URL = %q, want a job URL on the test host", job.Name, job.URL)
			}
		}
	}

	assertRecordedThreads(t, provider, ref, detail.Threads)
	goldenParsed(t, "detail_pipeline", detail)
}

func assertRecordedThreads(t *testing.T, provider *Provider, ref forge.Ref, threads []forge.Thread) {
	t.Helper()

	if len(threads) != 9 {
		t.Errorf("threads = %d, want 9", len(threads))
	}

	fileLevel := slices.ContainsFunc(threads, func(thread forge.Thread) bool { return thread.File != "" && thread.Line == 0 })

	if !fileLevel {
		t.Errorf("want a recorded thread with a file but no line (both position lines null)")
	}

	for _, thread := range threads {
		if got, ok := provider.ParseURL(thread.URL); !ok || got != ref {
			t.Errorf("thread URL %q parses to %v, %v, want %v", thread.URL, got, ok, ref)
		}
	}
}

func TestRecordedDetailWithoutPipeline(t *testing.T) {
	ref := forge.Ref{Repo: "acme/tools/cli", Number: 109}

	detail, err := recordedProvider(t, "detail_no_pipeline").Detail(context.Background(), ref)

	if err != nil {
		t.Fatalf("Detail() error = %v", err)
	}

	if detail.Pipeline != nil || detail.PipelineStatus != forge.PipelineNone {
		t.Errorf("Pipeline = %+v, status %q, want none", detail.Pipeline, detail.PipelineStatus)
	}

	goldenParsed(t, "detail_no_pipeline", detail)
}

func TestRecordedSearchRepos(t *testing.T) {
	tests := []struct {
		fixture string
		text    string
	}{
		{fixture: "repos_membership", text: ""},
		{fixture: "repos_search", text: "orde"},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			repos, err := recordedProvider(t, tt.fixture).SearchRepos(context.Background(), tt.text)

			if err != nil {
				t.Fatalf("SearchRepos() error = %v", err)
			}

			if len(repos) != repoSearchLimit {
				t.Errorf("repos = %d, want %d", len(repos), repoSearchLimit)
			}

			for _, repo := range repos {
				if !strings.HasPrefix(repo, "acme/") {
					t.Errorf("repo %q, want a scrubbed acme/ path", repo)
				}
			}
		})
	}
}

func TestRecordedChangesRenamedBinary(t *testing.T) {
	ref := forge.Ref{Repo: "acme/shop", Number: 501}

	changes, err := recordedProvider(t, "changes_binary").Changes(context.Background(), ref)

	if err != nil {
		t.Fatalf("Changes() error = %v", err)
	}

	if changes.Truncated || len(changes.Files) != 2 {
		t.Fatalf("Changes() = %d files, truncated %v, want 2 whole", len(changes.Files), changes.Truncated)
	}

	binary := changes.Files[1]

	if !binary.Binary || binary.Status != forge.FileRenamed || binary.OldPath == binary.NewPath || len(binary.Hunks) != 0 {
		t.Errorf("renamed binary = %+v", binary)
	}

	goldenParsed(t, "changes_binary", changes)
}

func TestRecordedChangesFiles(t *testing.T) {
	ref := forge.Ref{Repo: "acme/shop", Number: 502}

	changes, err := recordedProvider(t, "changes_files").Changes(context.Background(), ref)

	if err != nil {
		t.Fatalf("Changes() error = %v", err)
	}

	if changes.Total != 6 || len(changes.Files) != 6 {
		t.Fatalf("Changes() = %d of %d files, want 6", len(changes.Files), changes.Total)
	}

	for _, file := range changes.Files {
		added, removed := forge.CountLines(file.Hunks)

		if !file.TooLarge && (added != file.Additions || removed != file.Deletions) {
			t.Errorf("%s: hunks count +%d −%d, GitLab says +%d −%d", file.NewPath, added, removed, file.Additions, file.Deletions)
		}
	}

	goldenParsed(t, "changes_files", changes)
}
