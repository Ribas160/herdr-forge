package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

var updateGolden = flag.Bool("update", false, "rewrite golden query files")

var operationPattern = regexp.MustCompile(`^query (\w+)`)

var (
	openAny      = forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftAny}
	openExcluded = forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftExcluded}
	draftOnly    = forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftOnly}
	mergedGroup  = forge.StateGroup{State: forge.StateMerged, Draft: forge.DraftAny}
	closedGroup  = forge.StateGroup{State: forge.StateClosed, Draft: forge.DraftAny}
)

type fixtureResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []string        `json:"errors"`
}

type recordedCall struct {
	operation string
	query     string
	vars      map[string]any
}

type fixtureRunner struct {
	mu        sync.Mutex
	responses map[string]fixtureResponse
	failures  map[string]error
	calls     []recordedCall
}

func newFixtureRunner(t *testing.T, name string) *fixtureRunner {
	t.Helper()

	runner := &fixtureRunner{failures: map[string]error{}}

	if name == "" {
		return runner
	}

	raw, err := os.ReadFile(filepath.Join("testdata", name))

	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	if err := json.Unmarshal(raw, &runner.responses); err != nil {
		t.Fatalf("decode fixture %s: %v", name, err)
	}

	return runner
}

func (r *fixtureRunner) Download(context.Context, string, int64) ([]byte, error) {
	return nil, errors.New("no downloads in this test")
}

// Get answers REST requests from the fixture entry "GET <endpoint>".
func (r *fixtureRunner) Get(ctx context.Context, endpoint string) (json.RawMessage, error) {
	operation := "GET " + endpoint

	r.mu.Lock()
	r.calls = append(r.calls, recordedCall{operation: operation})
	r.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err, ok := r.failures[operation]; ok {
		return nil, err
	}

	response, ok := r.responses[operation]

	if !ok {
		return nil, fmt.Errorf("no fixture for %s", operation)
	}

	return response.Data, nil
}

func (r *fixtureRunner) GraphQL(ctx context.Context, query string, vars map[string]any) (json.RawMessage, error) {
	operation := operationName(query)

	r.mu.Lock()
	r.calls = append(r.calls, recordedCall{operation: operation, query: query, vars: vars})
	r.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err, ok := r.failures[operation]; ok {
		return nil, err
	}

	response, ok := r.responses[operation]

	if !ok {
		return nil, fmt.Errorf("no fixture for %s", operation)
	}

	if len(response.Errors) > 0 {
		return response.Data, forge.PartialError{Messages: response.Errors}
	}

	return response.Data, nil
}

func (r *fixtureRunner) operations() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	operations := make([]string, 0, len(r.calls))
	for _, call := range r.calls {
		operations = append(operations, call.operation)
	}

	slices.Sort(operations)

	return operations
}

func (r *fixtureRunner) call(t *testing.T, operation string) recordedCall {
	t.Helper()

	r.mu.Lock()
	defer r.mu.Unlock()

	for _, call := range r.calls {
		if call.operation == operation {
			return call
		}
	}

	t.Fatalf("no %s request was sent", operation)

	return recordedCall{}
}

func operationName(query string) string {
	match := operationPattern.FindStringSubmatch(query)

	if match == nil {
		return ""
	}

	return match[1]
}

func viewerQuery(root forge.Role, groups ...forge.StateGroup) forge.Query {
	q := forge.Query{Groups: groups, Root: root, RootIsViewer: true}
	setPerson(&q, root, "alice")

	return q
}

func setPerson(q *forge.Query, role forge.Role, username string) {
	switch role {
	case forge.RoleAssignee:
		q.Assignee = username
	case forge.RoleReviewer:
		q.Reviewer = username
	case forge.RoleAuthor:
		q.Author = username
	}
}

func goldenQuery(t *testing.T, name, got string) {
	t.Helper()

	compareGolden(t, filepath.Join("testdata", "golden", "query_"+name+".graphql"), got)
}

func compareGolden(t *testing.T, path, got string) {
	t.Helper()

	if *updateGolden {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
	}

	want, err := os.ReadFile(path)

	if err != nil {
		t.Fatalf("read golden (run go test -update to create it): %v", err)
	}

	if got != string(want) {
		t.Errorf("%s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

func TestListDocumentGolden(t *testing.T) {
	reviewWithAuthor := viewerQuery(forge.RoleReviewer, openExcluded)
	reviewWithAuthor.Author = "bob"
	reviewSearch := viewerQuery(forge.RoleReviewer, openAny)
	reviewSearch.Search = "fix cart"
	assignedLeastRecent := viewerQuery(forge.RoleAssignee, openAny)
	assignedLeastRecent.Order = forge.OrderUpdatedAsc

	tests := []struct {
		name     string
		query    forge.Query
		group    forge.StateGroup
		wantVars map[string]any
	}{
		{
			name:  "viewer_assigned_opened",
			query: viewerQuery(forge.RoleAssignee, openAny),
			group: openAny,
		},
		{
			name:     "viewer_review_opened_not_draft_by_author",
			query:    reviewWithAuthor,
			group:    openExcluded,
			wantVars: map[string]any{"author": "bob"},
		},
		{
			name:  "viewer_authored_draft",
			query: viewerQuery(forge.RoleAuthor, draftOnly),
			group: draftOnly,
		},
		{
			name:     "user_reviewer_merged_by_author",
			query:    forge.Query{Groups: []forge.StateGroup{mergedGroup}, Root: forge.RoleReviewer, Reviewer: "bob", Author: "carol"},
			group:    mergedGroup,
			wantVars: map[string]any{"username": "bob", "author": "carol"},
		},
		{
			name:     "user_assignee_closed_with_reviewer_and_author",
			query:    forge.Query{Groups: []forge.StateGroup{closedGroup}, Root: forge.RoleAssignee, Assignee: "carol", Reviewer: "bob", Author: "dave"},
			group:    closedGroup,
			wantVars: map[string]any{"username": "carol", "reviewer": "bob", "author": "dave"},
		},
		{
			name: "projects_opened_with_people",
			query: forge.Query{
				Groups:       []forge.StateGroup{openAny},
				Repos:        []string{"acme/shop", "acme/billing"},
				Root:         forge.RoleAssignee,
				RootIsViewer: true,
				Assignee:     "alice",
				Reviewer:     "bob",
			},
			group: openAny,
			wantVars: map[string]any{
				"repos":    []string{"acme/shop", "acme/billing"},
				"assignee": "alice",
				"reviewer": "bob",
			},
		},
		{
			name:     "viewer_review_search",
			query:    reviewSearch,
			group:    openAny,
			wantVars: map[string]any{"search": "fix cart"},
		},
		{
			name:     "user_author_search",
			query:    forge.Query{Groups: []forge.StateGroup{mergedGroup}, Root: forge.RoleAuthor, Author: "bob", Search: "SHOP-123"},
			group:    mergedGroup,
			wantVars: map[string]any{"username": "bob", "search": "SHOP-123"},
		},
		{
			name:     "projects_search_no_people",
			query:    forge.Query{Groups: []forge.StateGroup{openExcluded}, Repos: []string{"acme/shop"}, Search: "\"quoted\" $text"},
			group:    openExcluded,
			wantVars: map[string]any{"repos": []string{"acme/shop"}, "search": "\"quoted\" $text"},
		},
		{
			name:     "projects_merged_no_people",
			query:    forge.Query{Groups: []forge.StateGroup{mergedGroup}, Repos: []string{"acme/shop"}},
			group:    mergedGroup,
			wantVars: map[string]any{"repos": []string{"acme/shop"}},
		},
		{
			name:  "viewer_assigned_opened_updated_asc",
			query: assignedLeastRecent,
			group: openAny,
		},
		{
			name:     "projects_merged_created_desc",
			query:    forge.Query{Groups: []forge.StateGroup{mergedGroup}, Repos: []string{"acme/shop"}, Order: forge.OrderCreatedDesc},
			group:    mergedGroup,
			wantVars: map[string]any{"repos": []string{"acme/shop"}},
		},
		{
			name:     "user_author_closed_created_asc",
			query:    forge.Query{Groups: []forge.StateGroup{closedGroup}, Root: forge.RoleAuthor, Author: "bob", Order: forge.OrderCreatedAsc},
			group:    closedGroup,
			wantVars: map[string]any{"username": "bob"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, err := newSource(tt.query)

			if err != nil {
				t.Fatalf("newSource() error = %v", err)
			}

			doc := listDocument(src, tt.group)
			goldenQuery(t, tt.name, doc.text)

			if !reflect.DeepEqual(doc.vars, tt.wantVars) {
				t.Errorf("vars = %#v, want %#v", doc.vars, tt.wantVars)
			}
		})
	}
}

func TestCountsDocumentGolden(t *testing.T) {
	review := viewerQuery(forge.RoleReviewer, openAny, mergedGroup)
	review.Search = "cart"
	counts, err := countSources([]forge.CountQuery{
		{Tab: "review", Query: review},
		{Tab: "authored", Query: forge.Query{
			Groups:       []forge.StateGroup{openExcluded},
			Repos:        []string{"acme/shop"},
			Root:         forge.RoleAuthor,
			RootIsViewer: true,
			Author:       "alice",
		}},
		{Tab: "custom", Query: forge.Query{Groups: []forge.StateGroup{draftOnly, closedGroup}, Root: forge.RoleReviewer, Reviewer: "bob", Author: "carol", Search: "promo"}},
	})

	if err != nil {
		t.Fatal(err)
	}

	doc := countsDocument(counts)
	goldenQuery(t, "counts", doc.text)

	wantVars := map[string]any{
		"c0_search":   "cart",
		"c1_repos":    []string{"acme/shop"},
		"c1_author":   "alice",
		"c2_username": "bob",
		"c2_author":   "carol",
		"c2_search":   "promo",
	}

	if !reflect.DeepEqual(doc.vars, wantVars) {
		t.Errorf("vars = %#v, want %#v", doc.vars, wantVars)
	}
}

func TestNewSourceRejectsQueriesWithoutScope(t *testing.T) {
	tests := []struct {
		name  string
		query forge.Query
	}{
		{name: "no repos and no root", query: forge.Query{Groups: []forge.StateGroup{openAny}}},
		{name: "user root without username", query: forge.Query{Groups: []forge.StateGroup{openAny}, Root: forge.RoleReviewer}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := newSource(tt.query); !errors.Is(err, errNoScope) {
				t.Errorf("newSource() error = %v, want errNoScope", err)
			}
		})
	}
}

func TestFetchListMixedStates(t *testing.T) {
	runner := newFixtureRunner(t, "list_mixed.json")
	q := viewerQuery(forge.RoleAssignee, openAny, mergedGroup, closedGroup)
	q.Counts = []forge.CountQuery{
		{Tab: "review", Query: viewerQuery(forge.RoleReviewer, openAny, mergedGroup, closedGroup)},
		{Tab: "authored", Query: forge.Query{
			Groups:       []forge.StateGroup{openAny, mergedGroup, closedGroup},
			Repos:        []string{"acme/shop", "acme/billing"},
			Root:         forge.RoleAuthor,
			RootIsViewer: true,
			Author:       "alice",
		}},
		{Tab: "custom", Query: forge.Query{Groups: []forge.StateGroup{openAny, mergedGroup, closedGroup}, Root: forge.RoleAuthor, Author: "ghost"}},
	}

	page, err := fetchList(context.Background(), runner, q)

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	if got, want := runner.operations(), []string{"ListClosed", "ListMerged", "ListOpened", "TabCounts"}; !reflect.DeepEqual(got, want) {
		t.Errorf("operations = %q, want %q", got, want)
	}

	if got, want := refNumbers(page.Items), []int{409, 401, 17, 12, 52}; !reflect.DeepEqual(got, want) {
		t.Errorf("items by UpdatedAt desc = %v, want %v", got, want)
	}

	if page.Total != 5 || page.Capped {
		t.Errorf("Total = %d, Capped = %v, want 5, false", page.Total, page.Capped)
	}

	if want := map[string]int{"review": 14, "authored": 11}; !reflect.DeepEqual(page.TabCounts, want) {
		t.Errorf("TabCounts = %v, want %v", page.TabCounts, want)
	}

	if page.MissingRepos != nil {
		t.Errorf("MissingRepos = %v, want nil", page.MissingRepos)
	}

	wantStates := map[int]forge.State{409: forge.StateOpen, 401: forge.StateMerged, 17: forge.StateDraft, 12: forge.StateClosed, 52: forge.StateOpen}
	wantMerge := map[int]forge.MergeStatus{409: forge.MergeReady, 401: forge.MergeMerged, 17: forge.MergeChecking, 12: forge.MergeClosed, 52: forge.MergeConflicts}

	for _, item := range page.Items {
		if item.State != wantStates[item.Ref.Number] || item.Merge != wantMerge[item.Ref.Number] {
			t.Errorf("!%d State/Merge = %q/%q, want %q/%q", item.Ref.Number, item.State, item.Merge, wantStates[item.Ref.Number], wantMerge[item.Ref.Number])
		}
	}
}

func TestFetchListMergesGroupsByOrder(t *testing.T) {
	tests := []struct {
		order    forge.Order
		wantSort string
		want     []int
	}{
		{order: "", wantSort: "UPDATED_DESC", want: []int{409, 401, 17, 12, 52}},
		{order: forge.OrderUpdatedDesc, wantSort: "UPDATED_DESC", want: []int{409, 401, 17, 12, 52}},
		{order: forge.OrderUpdatedAsc, wantSort: "UPDATED_ASC", want: []int{52, 12, 17, 401, 409}},
		{order: forge.OrderCreatedDesc, wantSort: "CREATED_DESC", want: []int{52, 401, 409, 12, 17}},
		{order: forge.OrderCreatedAsc, wantSort: "CREATED_ASC", want: []int{12, 409, 401, 52, 17}},
	}

	for _, tt := range tests {
		t.Run(string(tt.order), func(t *testing.T) {
			runner := newFixtureRunner(t, "list_mixed.json")
			q := viewerQuery(forge.RoleAssignee, openAny, mergedGroup, closedGroup)
			q.Order = tt.order

			page, err := fetchList(context.Background(), runner, q)

			if err != nil {
				t.Fatalf("fetchList() error = %v", err)
			}

			if got := refNumbers(page.Items); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("items = %v, want %v", got, tt.want)
			}

			for _, operation := range []string{"ListOpened", "ListMerged", "ListClosed"} {
				if query := runner.call(t, operation).query; !strings.Contains(query, "sort: "+tt.wantSort+",") {
					t.Errorf("%s does not sort by %s:\n%s", operation, tt.wantSort, query)
				}
			}
		})
	}
}

func TestFetchListMapsFields(t *testing.T) {
	page, err := fetchList(context.Background(), newFixtureRunner(t, "list_mixed.json"), viewerQuery(forge.RoleAssignee, openAny))

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	want := forge.ChangeRequest{
		Ref:               forge.Ref{Repo: "acme/shop", Number: 52},
		Title:             "Rework pricing rules",
		URL:               "https://gitlab.example.com/acme/shop/-/merge_requests/52",
		State:             forge.StateOpen,
		Author:            forge.User{Username: "dave"},
		Reviewers:         []forge.Reviewer{{User: forge.User{Username: "carol"}, State: forge.ReviewChangesRequested}},
		SourceBranch:      "feature/pricing",
		TargetBranch:      "master",
		CreatedAt:         time.Date(2026, 12, 3, 15, 0, 0, 0, time.UTC),
		UpdatedAt:         time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC),
		HasConflicts:      true,
		Merge:             forge.MergeConflicts,
		PipelineStatus:    forge.PipelineFailed,
		ApprovalsGiven:    0,
		ApprovalsRequired: 2,
		Comments:          11,
		ThreadsResolved:   3,
		ThreadsResolvable: 7,
		Additions:         40,
		Deletions:         60,
		Files:             9,
	}

	if got := findItem(t, page, 52); !reflect.DeepEqual(got, want) {
		t.Errorf("!52 = %+v\nwant %+v", got, want)
	}

	wantReviewers := []forge.Reviewer{
		{User: forge.User{Username: "bob"}, State: forge.ReviewApproved, Approved: true},
		{User: forge.User{Username: "dave"}, State: forge.ReviewPending},
	}

	ready := findItem(t, page, 409)

	if !reflect.DeepEqual(ready.Reviewers, wantReviewers) || ready.ApprovalsGiven != 1 || ready.ApprovalsRequired != 1 {
		t.Errorf("!409 reviewers = %+v, approvals %d/%d", ready.Reviewers, ready.ApprovalsGiven, ready.ApprovalsRequired)
	}
}

func TestFetchListNoPipelineAndNullFields(t *testing.T) {
	page, err := fetchList(context.Background(), newFixtureRunner(t, "list_mixed.json"), viewerQuery(forge.RoleAssignee, openAny))

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	want := forge.ChangeRequest{
		Ref:            forge.Ref{Repo: "acme/billing", Number: 17},
		Title:          "Draft: try new index",
		URL:            "https://gitlab.example.com/acme/billing/-/merge_requests/17",
		State:          forge.StateDraft,
		SourceBranch:   "spike/index",
		TargetBranch:   "master",
		UpdatedAt:      time.Date(2026, 12, 7, 8, 30, 0, 0, time.UTC),
		Merge:          forge.MergeChecking,
		PipelineStatus: forge.PipelineNone,
	}

	if got := findItem(t, page, 17); !reflect.DeepEqual(got, want) {
		t.Errorf("!17 = %+v\nwant %+v", got, want)
	}
}

func TestFetchListEmpty(t *testing.T) {
	page, err := fetchList(context.Background(), newFixtureRunner(t, "list_empty.json"), viewerQuery(forge.RoleReviewer, openAny))

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	if page.Items == nil || len(page.Items) != 0 || page.Total != 0 || page.Capped {
		t.Errorf("page = %+v, want empty non-nil items, Total 0, not capped", page)
	}

	if page.TabCounts != nil {
		t.Errorf("TabCounts = %v, want nil when no counts were asked", page.TabCounts)
	}
}

func TestFetchListCapped(t *testing.T) {
	page, err := fetchList(context.Background(), newFixtureRunner(t, "list_capped.json"), viewerQuery(forge.RoleAssignee, openAny, mergedGroup))

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	if len(page.Items) != 3 || page.Total != 133 || !page.Capped {
		t.Errorf("items = %d, Total = %d, Capped = %v, want 3, 133, true", len(page.Items), page.Total, page.Capped)
	}
}

func TestFetchListKeepsPartialData(t *testing.T) {
	page, err := fetchList(context.Background(), newFixtureRunner(t, "list_partial.json"), viewerQuery(forge.RoleAssignee, openAny, mergedGroup))

	var partial forge.PartialError

	if !errors.As(err, &partial) {
		t.Fatalf("fetchList() error = %v, want forge.PartialError", err)
	}

	if !slices.Contains(partial.Messages, "Timeout on MergeRequest.reviewers") || !slices.Contains(partial.Messages, "Timeout on MergeRequest.headPipeline") {
		t.Errorf("PartialError.Messages = %q, want both requests' messages", partial.Messages)
	}

	if got, want := refNumbers(page.Items), []int{409, 401, 408}; !reflect.DeepEqual(got, want) {
		t.Errorf("items = %v, want %v (null node skipped)", got, want)
	}

	if page.Total != 4 || !page.Capped {
		t.Errorf("Total = %d, Capped = %v, want 4, true", page.Total, page.Capped)
	}

	wantReviewers := []forge.Reviewer{{User: forge.User{Username: "bob"}, State: forge.ReviewPending}}

	if got := findItem(t, page, 409).Reviewers; !reflect.DeepEqual(got, wantReviewers) {
		t.Errorf("reviewers = %+v, want %+v (null reviewer skipped)", got, wantReviewers)
	}
}

func TestFetchListMissingRepo(t *testing.T) {
	runner := newFixtureRunner(t, "list_projects.json")
	q := forge.Query{
		Groups: []forge.StateGroup{openAny},
		Repos:  []string{"acme/shop", "acme/billing", "acme/gone"},
	}

	page, err := fetchList(context.Background(), runner, q)

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	if want := []string{"acme/gone"}; !reflect.DeepEqual(page.MissingRepos, want) {
		t.Errorf("MissingRepos = %v, want %v", page.MissingRepos, want)
	}

	if got, want := refNumbers(page.Items), []int{17, 409}; !reflect.DeepEqual(got, want) {
		t.Errorf("items = %v, want %v", got, want)
	}

	if page.Total != 5 || !page.Capped {
		t.Errorf("Total = %d, Capped = %v, want 5, true", page.Total, page.Capped)
	}

	if got := runner.call(t, "ListOpened").vars["repos"]; !reflect.DeepEqual(got, q.Repos) {
		t.Errorf("repos variable = %v, want %v", got, q.Repos)
	}
}

func TestFetchListUserNotFound(t *testing.T) {
	q := forge.Query{Groups: []forge.StateGroup{openAny}, Root: forge.RoleAuthor, Author: "ghost"}

	page, err := fetchList(context.Background(), newFixtureRunner(t, "list_user_not_found.json"), q)

	var notFound forge.UserNotFoundError

	if !errors.As(err, &notFound) || notFound.Username != "ghost" {
		t.Fatalf("fetchList() error = %v, want UserNotFoundError for ghost", err)
	}

	if page.Items != nil {
		t.Errorf("page = %+v, want zero page", page)
	}
}

func TestFetchListNullCurrentUserIsUnauthorized(t *testing.T) {
	_, err := fetchList(context.Background(), newFixtureRunner(t, "list_user_not_found.json"), viewerQuery(forge.RoleAssignee, openAny))

	if !errors.Is(err, forge.ErrUnauthorized) {
		t.Errorf("fetchList() error = %v, want ErrUnauthorized", err)
	}
}

func countedQuery() forge.Query {
	q := viewerQuery(forge.RoleAssignee, openAny, mergedGroup)
	q.Counts = []forge.CountQuery{{Tab: "review", Query: viewerQuery(forge.RoleReviewer, openAny, mergedGroup)}}

	return q
}

func TestFetchListFailsWhenAGroupRequestFails(t *testing.T) {
	runner := newFixtureRunner(t, "list_mixed.json")
	failure := fmt.Errorf("%w: dial tcp: no such host", forge.ErrNetwork)
	runner.failures["ListMerged"] = failure

	page, err := fetchList(context.Background(), runner, countedQuery())

	if !errors.Is(err, failure) {
		t.Errorf("fetchList() error = %v, want %v", err, failure)
	}

	if page.Items != nil || page.TabCounts != nil {
		t.Errorf("page = %+v, want zero page", page)
	}
}

func TestFetchListKeepsPageWhenCountsFail(t *testing.T) {
	tests := []struct {
		name     string
		failure  error
		response *fixtureResponse
		wantText string
	}{
		{name: "request error", failure: graphQLError{Messages: []string{"Query has complexity of 300"}}, wantText: "tab counts unavailable: Query has complexity of 300"},
		{name: "malformed data", response: &fixtureResponse{Data: json.RawMessage(`{"c0":{"g0":"many"}}`)}, wantText: "tab counts unavailable: decode merge requests"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newFixtureRunner(t, "list_mixed.json")

			if tt.failure != nil {
				runner.failures["TabCounts"] = tt.failure
			}

			if tt.response != nil {
				runner.responses["TabCounts"] = *tt.response
			}

			page, err := fetchList(context.Background(), runner, countedQuery())

			var partial forge.PartialError

			if !errors.As(err, &partial) || len(partial.Messages) != 1 || !strings.HasPrefix(partial.Messages[0], tt.wantText) {
				t.Fatalf("fetchList() error = %v, want a partial error starting %q", err, tt.wantText)
			}

			if len(page.Items) == 0 || page.TabCounts != nil {
				t.Errorf("items = %d, TabCounts = %v, want the list without counts", len(page.Items), page.TabCounts)
			}
		})
	}
}

func TestFetchListMergesPartialCounts(t *testing.T) {
	runner := newFixtureRunner(t, "list_mixed.json")
	counts := runner.responses["TabCounts"]
	counts.Errors = []string{"Timeout on Query.c0"}
	runner.responses["TabCounts"] = counts
	merged := runner.responses["ListMerged"]
	merged.Errors = []string{"Timeout on MergeRequest.headPipeline"}
	runner.responses["ListMerged"] = merged

	page, err := fetchList(context.Background(), runner, countedQuery())

	var partial forge.PartialError

	if !errors.As(err, &partial) {
		t.Fatalf("fetchList() error = %v, want forge.PartialError", err)
	}

	if want := []string{"Timeout on MergeRequest.headPipeline", "Timeout on Query.c0"}; !reflect.DeepEqual(partial.Messages, want) {
		t.Errorf("Messages = %q, want %q", partial.Messages, want)
	}

	if want := map[string]int{"review": 13}; !reflect.DeepEqual(page.TabCounts, want) {
		t.Errorf("TabCounts = %v, want %v", page.TabCounts, want)
	}
}

func TestCountSourcesRejectsInvalidQueries(t *testing.T) {
	_, err := countSources([]forge.CountQuery{{Tab: "custom", Query: forge.Query{Groups: []forge.StateGroup{openAny}}}})

	if !errors.Is(err, errNoScope) || !strings.Contains(err.Error(), "count custom") {
		t.Errorf("countSources() error = %v, want errNoScope for custom", err)
	}
}

func TestFetchListMalformedResponses(t *testing.T) {
	tests := []struct {
		name     string
		query    forge.Query
		data     string
		wantText string
	}{
		{name: "data not an object", query: viewerQuery(forge.RoleAssignee, openAny), data: `[1]`, wantText: "decode GraphQL response"},
		{name: "root not an object", query: viewerQuery(forge.RoleAssignee, openAny), data: `{"list":"x"}`, wantText: "decode GraphQL response"},
		{name: "connection not an object", query: viewerQuery(forge.RoleAssignee, openAny), data: `{"list":{"g0":[]}}`, wantText: "decode merge requests"},
		{name: "projects not an object", query: repoQuery(), data: `{"list":[]}`, wantText: "decode projects"},
		{name: "project not an object", query: repoQuery(), data: `{"list":{"nodes":["x"]}}`, wantText: "decode GraphQL response"},
		{name: "project without fullPath", query: repoQuery(), data: `{"list":{"nodes":[{"g0":{"count":0}}]}}`, wantText: "decode project fullPath"},
		{name: "project connection malformed", query: repoQuery(), data: `{"list":{"nodes":[{"fullPath":"acme/shop","g0":5}]}}`, wantText: "decode merge requests"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newFixtureRunner(t, "")
			runner.responses = map[string]fixtureResponse{"ListOpened": {Data: json.RawMessage(tt.data)}}

			if _, err := fetchList(context.Background(), runner, tt.query); err == nil || !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("fetchList() error = %v, want %q", err, tt.wantText)
			}
		})
	}
}

func TestFetchListTolerantShapes(t *testing.T) {
	tests := []struct {
		name        string
		query       forge.Query
		data        string
		wantMissing []string
	}{
		{name: "null projects", query: repoQuery(), data: `{"list":null}`, wantMissing: []string{"acme/shop"}},
		{name: "null project node", query: repoQuery(), data: `{"list":{"nodes":[null]}}`, wantMissing: []string{"acme/shop"}},
		{name: "missing group alias", query: viewerQuery(forge.RoleAssignee, openAny), data: `{"list":{}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newFixtureRunner(t, "")
			runner.responses = map[string]fixtureResponse{"ListOpened": {Data: json.RawMessage(tt.data)}}

			page, err := fetchList(context.Background(), runner, tt.query)

			if err != nil {
				t.Fatalf("fetchList() error = %v", err)
			}

			if len(page.Items) != 0 || page.Total != 0 || !reflect.DeepEqual(page.MissingRepos, tt.wantMissing) {
				t.Errorf("page = %+v, want empty with missing %v", page, tt.wantMissing)
			}
		})
	}
}

func repoQuery() forge.Query {
	return forge.Query{Groups: []forge.StateGroup{openAny}, Repos: []string{"acme/shop"}}
}

func TestFetchListRejectsInvalidQueries(t *testing.T) {
	tests := []struct {
		name  string
		query forge.Query
		want  error
	}{
		{name: "no groups", query: forge.Query{Repos: []string{"acme/shop"}}, want: errNoGroups},
		{name: "no scope", query: forge.Query{Groups: []forge.StateGroup{openAny}}, want: errNoScope},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newFixtureRunner(t, "")

			if _, err := fetchList(context.Background(), runner, tt.query); !errors.Is(err, tt.want) {
				t.Errorf("fetchList() error = %v, want %v", err, tt.want)
			}

			if len(runner.calls) != 0 {
				t.Errorf("sent %d requests, want none", len(runner.calls))
			}
		})
	}
}

func TestFetchListInvalidIID(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.responses = map[string]fixtureResponse{
		"ListOpened": {Data: json.RawMessage(`{"list":{"g0":{"count":1,"nodes":[{"iid":"x1","project":{"fullPath":"acme/shop"}}]}}}`)},
	}

	if _, err := fetchList(context.Background(), runner, viewerQuery(forge.RoleAssignee, openAny)); err == nil || !strings.Contains(err.Error(), `invalid iid "x1"`) {
		t.Errorf("fetchList() error = %v, want invalid iid error", err)
	}
}

func TestFetchListPassesCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := fetchList(ctx, newFixtureRunner(t, "list_mixed.json"), viewerQuery(forge.RoleAssignee, openAny, mergedGroup))

	if !errors.Is(err, context.Canceled) {
		t.Errorf("fetchList() error = %v, want context.Canceled", err)
	}
}

type barrierRunner struct {
	inner   Runner
	waiting sync.WaitGroup
}

func (r *barrierRunner) Download(context.Context, string, int64) ([]byte, error) {
	return nil, errors.New("no downloads in this test")
}

func (r *barrierRunner) Get(context.Context, string) (json.RawMessage, error) {
	return nil, errors.New("no REST requests in this test")
}

func (r *barrierRunner) GraphQL(ctx context.Context, query string, vars map[string]any) (json.RawMessage, error) {
	r.waiting.Done()

	done := make(chan struct{})
	go func() {
		r.waiting.Wait()
		close(done)
	}()

	select {
	case <-done:
		return r.inner.GraphQL(ctx, query, vars)
	case <-time.After(5 * time.Second):
		return nil, errors.New("requests were not sent concurrently")
	}
}

func TestFetchListRunsRequestsConcurrently(t *testing.T) {
	runner := &barrierRunner{inner: newFixtureRunner(t, "list_mixed.json")}
	runner.waiting.Add(4)
	q := viewerQuery(forge.RoleAssignee, openAny, mergedGroup, closedGroup)
	q.Counts = []forge.CountQuery{{Tab: "review", Query: viewerQuery(forge.RoleReviewer, openAny, mergedGroup, closedGroup)}}

	page, err := fetchList(context.Background(), runner, q)

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	if len(page.Items) != 5 {
		t.Errorf("items = %d, want 5", len(page.Items))
	}
}

func refNumbers(items []forge.ChangeRequest) []int {
	numbers := make([]int, 0, len(items))
	for _, item := range items {
		numbers = append(numbers, item.Ref.Number)
	}

	return numbers
}

func findItem(t *testing.T, page forge.Page, number int) forge.ChangeRequest {
	t.Helper()

	for _, item := range page.Items {
		if item.Ref.Number == number {
			return item
		}
	}

	t.Fatalf("no !%d in page", number)

	return forge.ChangeRequest{}
}
