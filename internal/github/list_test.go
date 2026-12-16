package github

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
	openExcluded = forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftExcluded}
	draftOnly    = forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftOnly}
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

	runner := &fixtureRunner{failures: map[string]error{}, responses: map[string]fixtureResponse{}}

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

func setPerson(q *forge.Query, role forge.Role, login string) {
	switch role {
	case forge.RoleAssignee:
		q.Assignee = login
	case forge.RoleReviewer:
		q.Reviewer = login
	case forge.RoleAuthor:
		q.Author = login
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

	tests := []struct {
		name      string
		query     forge.Query
		group     forge.StateGroup
		withScope bool
		wantVars  map[string]any
	}{
		{
			name:      "viewer_assigned_open",
			query:     viewerQuery(forge.RoleAssignee, openAnyGroup),
			group:     openAnyGroup,
			withScope: true,
			wantVars:  map[string]any{"query": "is:pr archived:false is:open assignee:alice sort:updated-desc"},
		},
		{
			name:      "viewer_review_open_not_draft_by_author",
			query:     reviewWithAuthor,
			group:     openExcluded,
			withScope: true,
			wantVars:  map[string]any{"query": "is:pr archived:false is:open draft:false review-requested:alice author:bob sort:updated-desc"},
		},
		{
			name:     "viewer_authored_draft",
			query:    viewerQuery(forge.RoleAuthor, draftOnly),
			group:    draftOnly,
			wantVars: map[string]any{"query": "is:pr archived:false is:open draft:true author:alice sort:updated-desc"},
		},
		{
			name:      "user_reviewer_merged_by_author",
			query:     forge.Query{Groups: []forge.StateGroup{mergedGroup}, Root: forge.RoleReviewer, Reviewer: "bob", Author: "carol"},
			group:     mergedGroup,
			withScope: true,
			wantVars: map[string]any{
				"query": "is:pr archived:false is:merged review-requested:bob author:carol sort:updated-desc",
				"root":  "bob",
			},
		},
		{
			name:     "user_assignee_closed_without_scope_check",
			query:    forge.Query{Groups: []forge.StateGroup{closedGroup}, Root: forge.RoleAssignee, Assignee: "carol", Reviewer: "bob", Author: "dave"},
			group:    closedGroup,
			wantVars: map[string]any{"query": "is:pr archived:false is:closed is:unmerged assignee:carol review-requested:bob author:dave sort:updated-desc"},
		},
		{
			name: "repos_open_with_people",
			query: forge.Query{
				Groups:       []forge.StateGroup{openAnyGroup},
				Repos:        []string{"acme/shop", "acme/billing"},
				Root:         forge.RoleAssignee,
				RootIsViewer: true,
				Assignee:     "alice",
				Reviewer:     "bob",
			},
			group:     openAnyGroup,
			withScope: true,
			wantVars: map[string]any{
				"query": "is:pr archived:false is:open repo:acme/shop repo:acme/billing assignee:alice review-requested:bob sort:updated-desc",
				"repos": "repo:acme/shop repo:acme/billing fork:true",
			},
		},
		{
			name:      "viewer_review_search",
			query:     forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Root: forge.RoleReviewer, RootIsViewer: true, Reviewer: "alice", Search: "fix cart"},
			group:     openAnyGroup,
			withScope: true,
			wantVars:  map[string]any{"query": `is:pr archived:false is:open review-requested:alice "fix" "cart" in:title,body sort:updated-desc`},
		},
		{
			name:      "repos_search_injection",
			query:     forge.Query{Groups: []forge.StateGroup{mergedGroup}, Repos: []string{"acme/shop"}, Search: `"quoted" is:open repo:evil/x -label:bug OR \"`},
			group:     mergedGroup,
			withScope: true,
			wantVars: map[string]any{
				"query": `is:pr archived:false is:merged repo:acme/shop "quoted" "is:open" "repo:evil/x" "-label:bug" "OR" in:title,body sort:updated-desc`,
				"repos": "repo:acme/shop fork:true",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, err := newSource(tt.query)

			if err != nil {
				t.Fatalf("newSource() error = %v", err)
			}

			doc := listDocument(src, tt.group, tt.withScope)
			goldenQuery(t, tt.name, doc.text)

			if !reflect.DeepEqual(doc.vars, tt.wantVars) {
				t.Errorf("vars = %#v, want %#v", doc.vars, tt.wantVars)
			}
		})
	}
}

func TestCountsDocumentGolden(t *testing.T) {
	review := viewerQuery(forge.RoleReviewer, openAnyGroup, mergedGroup)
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
		{Tab: "custom", Query: forge.Query{Groups: []forge.StateGroup{draftOnly, closedGroup}, Root: forge.RoleReviewer, Reviewer: "bob", Author: "carol", Order: forge.OrderCreatedAsc}},
	})

	if err != nil {
		t.Fatal(err)
	}

	doc := countsDocument(counts)
	goldenQuery(t, "counts", doc.text)

	wantVars := map[string]any{
		"c0_g0": `is:pr archived:false is:open review-requested:alice "cart" in:title,body sort:updated-desc`,
		"c0_g1": `is:pr archived:false is:merged review-requested:alice "cart" in:title,body sort:updated-desc`,
		"c1_g0": "is:pr archived:false is:open draft:false repo:acme/shop author:alice sort:updated-desc",
		"c2_g0": "is:pr archived:false is:open draft:true review-requested:bob author:carol sort:created-asc",
		"c2_g1": "is:pr archived:false is:closed is:unmerged review-requested:bob author:carol sort:created-asc",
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
		{name: "no repos and no root", query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}}},
		{name: "root without login", query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Root: forge.RoleReviewer, Author: "bob"}},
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
	q := viewerQuery(forge.RoleAssignee, openAnyGroup, mergedGroup, closedGroup)
	q.Counts = []forge.CountQuery{
		{Tab: "review", Query: viewerQuery(forge.RoleReviewer, openAnyGroup, mergedGroup, closedGroup)},
		{Tab: "authored", Query: forge.Query{
			Groups:       []forge.StateGroup{openAnyGroup, mergedGroup, closedGroup},
			Repos:        []string{"acme/shop", "acme/billing"},
			Root:         forge.RoleAuthor,
			RootIsViewer: true,
			Author:       "alice",
		}},
		{Tab: "custom", Query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Root: forge.RoleAuthor, Author: "ghost"}},
	}

	page, err := fetchList(context.Background(), runner, q)

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	if got, want := runner.operations(), []string{"ListClosed", "ListMerged", "ListOpen", "TabCounts"}; !reflect.DeepEqual(got, want) {
		t.Errorf("operations = %q, want %q", got, want)
	}

	if got, want := refNumbers(page.Items), []int{409, 401, 17, 12, 52}; !reflect.DeepEqual(got, want) {
		t.Errorf("items by UpdatedAt desc = %v, want %v", got, want)
	}

	if page.Total != 6 || !page.Capped {
		t.Errorf("Total = %d, Capped = %v, want 6, true (one open node is not a pull request)", page.Total, page.Capped)
	}

	if want := map[string]int{"review": 14, "authored": 11, "custom": 0}; !reflect.DeepEqual(page.TabCounts, want) {
		t.Errorf("TabCounts = %v, want %v", page.TabCounts, want)
	}

	if page.MissingRepos != nil {
		t.Errorf("MissingRepos = %v, want nil", page.MissingRepos)
	}

	wantStates := map[int]forge.State{409: forge.StateOpen, 401: forge.StateMerged, 17: forge.StateDraft, 12: forge.StateClosed, 52: forge.StateOpen}
	wantMerge := map[int]forge.MergeStatus{409: forge.MergeReady, 401: forge.MergeMerged, 17: forge.MergeDraft, 12: forge.MergeClosed, 52: forge.MergeConflicts}

	for _, item := range page.Items {
		if item.State != wantStates[item.Ref.Number] || item.Merge != wantMerge[item.Ref.Number] {
			t.Errorf("#%d State/Merge = %q/%q, want %q/%q", item.Ref.Number, item.State, item.Merge, wantStates[item.Ref.Number], wantMerge[item.Ref.Number])
		}
	}
}

func TestFetchListMergesGroupsByOrder(t *testing.T) {
	tests := []struct {
		order    forge.Order
		wantSort string
		want     []int
	}{
		{order: "", wantSort: "sort:updated-desc", want: []int{409, 401, 17, 12, 52}},
		{order: forge.OrderUpdatedDesc, wantSort: "sort:updated-desc", want: []int{409, 401, 17, 12, 52}},
		{order: forge.OrderUpdatedAsc, wantSort: "sort:updated-asc", want: []int{52, 12, 17, 401, 409}},
		{order: forge.OrderCreatedDesc, wantSort: "sort:created-desc", want: []int{52, 401, 409, 12, 17}},
		{order: forge.OrderCreatedAsc, wantSort: "sort:created-asc", want: []int{12, 409, 401, 52, 17}},
	}

	for _, tt := range tests {
		t.Run(string(tt.order), func(t *testing.T) {
			runner := newFixtureRunner(t, "list_mixed.json")
			q := viewerQuery(forge.RoleAssignee, openAnyGroup, mergedGroup, closedGroup)
			q.Order = tt.order

			page, err := fetchList(context.Background(), runner, q)

			if err != nil {
				t.Fatalf("fetchList() error = %v", err)
			}

			if got := refNumbers(page.Items); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("items = %v, want %v", got, tt.want)
			}

			for _, operation := range []string{"ListOpen", "ListMerged", "ListClosed"} {
				query, _ := runner.call(t, operation).vars["query"].(string)

				if !strings.HasSuffix(query, " "+tt.wantSort) {
					t.Errorf("%s search %q does not end with %s", operation, query, tt.wantSort)
				}
			}
		})
	}
}

func TestFetchListOnlyOpenDocumentAsksForMergeability(t *testing.T) {
	runner := newFixtureRunner(t, "list_mixed.json")

	if _, err := fetchList(context.Background(), runner, viewerQuery(forge.RoleAssignee, openAnyGroup, mergedGroup, closedGroup)); err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	for operation, want := range map[string]bool{"ListOpen": true, "ListMerged": false, "ListClosed": false} {
		if got := strings.Contains(runner.call(t, operation).query, "mergeStateStatus"); got != want {
			t.Errorf("%s asks for mergeStateStatus = %v, want %v", operation, got, want)
		}
	}
}

func TestFetchListMapsFields(t *testing.T) {
	page, err := fetchList(context.Background(), newFixtureRunner(t, "list_mixed.json"), viewerQuery(forge.RoleAssignee, openAnyGroup))

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	want := forge.ChangeRequest{
		Ref:          forge.Ref{Repo: "acme/shop", Number: 409},
		Title:        "Add order totals",
		URL:          "https://github.com/acme/shop/pull/409",
		State:        forge.StateOpen,
		Author:       forge.User{Username: "carol"},
		SourceBranch: "feature/totals",
		TargetBranch: "main",
		CreatedAt:    time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC),
		UpdatedAt:    time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC),
		Reviewers: []forge.Reviewer{
			{User: forge.User{Username: "bob"}, State: forge.ReviewApproved, Approved: true},
			{User: forge.User{Username: "erin"}, State: forge.ReviewReviewed},
			{User: forge.User{Username: "dave"}, State: forge.ReviewPending},
			{User: forge.User{Username: "acme/core"}, State: forge.ReviewPending},
		},
		Merge:             forge.MergeReady,
		PipelineStatus:    forge.PipelinePassed,
		ApprovalsGiven:    1,
		ApprovalsRequired: 1,
		Comments:          4,
		ThreadsResolved:   2,
		ThreadsResolvable: 3,
		Additions:         120,
		Deletions:         8,
		Files:             5,
	}

	if got := findItem(t, page, 409); !reflect.DeepEqual(got, want) {
		t.Errorf("#409 = %+v\nwant %+v", got, want)
	}

	conflicts := findItem(t, page, 52)
	wantReviewers := []forge.Reviewer{{User: forge.User{Username: "carol"}, State: forge.ReviewPending}}

	if !reflect.DeepEqual(conflicts.Reviewers, wantReviewers) {
		t.Errorf("#52 reviewers = %+v, want the re-requested reviewer pending: %+v", conflicts.Reviewers, wantReviewers)
	}

	if !conflicts.HasConflicts || conflicts.ApprovalsGiven != 0 || conflicts.ApprovalsRequired != 1 || conflicts.PipelineStatus != forge.PipelineFailed {
		t.Errorf("#52 = conflicts %v, approvals %d/%d, pipeline %q", conflicts.HasConflicts, conflicts.ApprovalsGiven, conflicts.ApprovalsRequired, conflicts.PipelineStatus)
	}
}

func TestFetchListNullFields(t *testing.T) {
	page, err := fetchList(context.Background(), newFixtureRunner(t, "list_mixed.json"), viewerQuery(forge.RoleAssignee, openAnyGroup))

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	want := forge.ChangeRequest{
		Ref:            forge.Ref{Repo: "acme/billing", Number: 17},
		Title:          "Try new index",
		URL:            "https://github.com/acme/billing/pull/17",
		State:          forge.StateDraft,
		SourceBranch:   "spike/index",
		TargetBranch:   "main",
		UpdatedAt:      time.Date(2026, 12, 7, 8, 30, 0, 0, time.UTC),
		Merge:          forge.MergeDraft,
		PipelineStatus: forge.PipelineNone,
	}

	if got := findItem(t, page, 17); !reflect.DeepEqual(got, want) {
		t.Errorf("#17 = %+v\nwant %+v", got, want)
	}
}

func TestFetchListEmpty(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.responses["ListOpen"] = fixtureResponse{Data: json.RawMessage(`{"list":{"issueCount":0,"nodes":[]}}`)}

	page, err := fetchList(context.Background(), runner, viewerQuery(forge.RoleReviewer, openAnyGroup))

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	if page.Items == nil || len(page.Items) != 0 || page.Total != 0 || page.Capped || page.TabCounts != nil {
		t.Errorf("page = %+v, want empty non-nil items, Total 0, not capped, no counts", page)
	}
}

func TestFetchListKeepsPartialData(t *testing.T) {
	runner := newFixtureRunner(t, "list_mixed.json")
	merged := runner.responses["ListMerged"]
	merged.Errors = []string{"Something went wrong while executing your query."}
	runner.responses["ListMerged"] = merged

	page, err := fetchList(context.Background(), runner, viewerQuery(forge.RoleAssignee, openAnyGroup, mergedGroup))

	var partial forge.PartialError

	if !errors.As(err, &partial) || !reflect.DeepEqual(partial.Messages, merged.Errors) {
		t.Fatalf("fetchList() error = %v, want the merged request's partial error", err)
	}

	if len(page.Items) != 4 {
		t.Errorf("items = %d, want 4", len(page.Items))
	}
}

func TestFetchListMissingRepo(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.responses["ListOpen"] = fixtureResponse{Data: json.RawMessage(`{
		"list": {"issueCount": 0, "nodes": []},
		"repos": {"nodes": [{"nameWithOwner": "Acme/Shop"}, null, {}]}
	}`)}
	runner.responses["ListMerged"] = fixtureResponse{Data: json.RawMessage(`{"list": {"issueCount": 0, "nodes": []}}`)}
	q := forge.Query{Groups: []forge.StateGroup{openAnyGroup, mergedGroup}, Repos: []string{"acme/shop", "acme/gone"}}

	page, err := fetchList(context.Background(), runner, q)

	if err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	if want := []string{"acme/gone"}; !reflect.DeepEqual(page.MissingRepos, want) {
		t.Errorf("MissingRepos = %v, want %v", page.MissingRepos, want)
	}

	if strings.Contains(runner.call(t, "ListMerged").query, "REPOSITORY") {
		t.Errorf("only the first group's document checks the repos")
	}
}

func TestFetchListUserNotFound(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.responses["ListOpen"] = fixtureResponse{
		Data:   json.RawMessage(`{"list": {"issueCount": 0, "nodes": []}, "root": null}`),
		Errors: []string{"Could not resolve to a User with the login of 'ghost'."},
	}
	q := forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Root: forge.RoleAuthor, Author: "ghost"}

	page, err := fetchList(context.Background(), runner, q)

	var notFound forge.UserNotFoundError

	if !errors.As(err, &notFound) || notFound.Username != "ghost" {
		t.Fatalf("fetchList() error = %v, want UserNotFoundError for ghost", err)
	}

	if page.Items != nil {
		t.Errorf("page = %+v, want zero page", page)
	}

	if got := runner.call(t, "ListOpen").vars["root"]; got != "ghost" {
		t.Errorf("root variable = %v, want ghost", got)
	}
}

func TestFetchListViewerRootIsNotLookedUp(t *testing.T) {
	runner := newFixtureRunner(t, "list_mixed.json")

	if _, err := fetchList(context.Background(), runner, viewerQuery(forge.RoleAuthor, openAnyGroup)); err != nil {
		t.Fatalf("fetchList() error = %v", err)
	}

	if call := runner.call(t, "ListOpen"); strings.Contains(call.query, "user(login:") || call.vars["root"] != nil {
		t.Errorf("viewer list looked the viewer up:\n%s", call.query)
	}
}

func countedQuery() forge.Query {
	q := viewerQuery(forge.RoleAssignee, openAnyGroup, mergedGroup)
	q.Counts = []forge.CountQuery{{Tab: "review", Query: viewerQuery(forge.RoleReviewer, openAnyGroup, mergedGroup)}}

	return q
}

func TestFetchListFailsWhenAGroupRequestFails(t *testing.T) {
	runner := newFixtureRunner(t, "list_mixed.json")
	failure := fmt.Errorf("%w: error connecting to github.com", forge.ErrNetwork)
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
		{name: "request error", failure: graphQLError{Messages: []string{"API rate limit exceeded"}}, wantText: "tab counts unavailable: API rate limit exceeded"},
		{name: "malformed data", response: &fixtureResponse{Data: json.RawMessage(`{"c0_g0":{"issueCount":"many"}}`)}, wantText: "tab counts unavailable: decode tab counts"},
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
	counts.Errors = []string{"timeout on c0_g1"}
	runner.responses["TabCounts"] = counts

	page, err := fetchList(context.Background(), runner, countedQuery())

	var partial forge.PartialError

	if !errors.As(err, &partial) || !reflect.DeepEqual(partial.Messages, counts.Errors) {
		t.Fatalf("fetchList() error = %v, want the counts' partial error", err)
	}

	if want := map[string]int{"review": 13}; !reflect.DeepEqual(page.TabCounts, want) {
		t.Errorf("TabCounts = %v, want %v", page.TabCounts, want)
	}
}

func TestFetchListRejectsInvalidQueries(t *testing.T) {
	tests := []struct {
		name  string
		query forge.Query
		want  error
	}{
		{name: "no groups", query: forge.Query{Repos: []string{"acme/shop"}}, want: errNoGroups},
		{name: "no scope", query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}}, want: errNoScope},
		{name: "login with a space", query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Root: forge.RoleAuthor, Author: "bob is:merged"}, want: errInvalidLogin},
		{name: "repo with a qualifier", query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Repos: []string{"acme/shop author:bob"}}, want: errInvalidRepo},
		{
			name: "invalid count query",
			query: forge.Query{
				Groups: []forge.StateGroup{openAnyGroup},
				Repos:  []string{"acme/shop"},
				Counts: []forge.CountQuery{{Tab: "custom", Query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Root: forge.RoleReviewer, Reviewer: `bob"`}}},
			},
			want: errInvalidLogin,
		},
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

func TestFetchListMalformedResponses(t *testing.T) {
	tests := []struct {
		name     string
		data     string
		wantText string
	}{
		{name: "data not an object", data: `[1]`, wantText: "decode pull requests"},
		{name: "list not an object", data: `{"list":"x"}`, wantText: "decode pull requests"},
		{name: "node not an object", data: `{"list":{"issueCount":1,"nodes":["x"]}}`, wantText: "decode pull request"},
		{name: "number not a number", data: `{"list":{"issueCount":1,"nodes":[{"number":"7"}]}}`, wantText: "decode pull request"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newFixtureRunner(t, "")
			runner.responses["ListOpen"] = fixtureResponse{Data: json.RawMessage(tt.data)}

			if _, err := fetchList(context.Background(), runner, viewerQuery(forge.RoleAssignee, openAnyGroup)); err == nil || !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("fetchList() error = %v, want %q", err, tt.wantText)
			}
		})
	}
}

func TestFetchListNullSearch(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.responses["ListOpen"] = fixtureResponse{Data: json.RawMessage(`{"list":null}`)}

	page, err := fetchList(context.Background(), runner, viewerQuery(forge.RoleAssignee, openAnyGroup))

	if err != nil || len(page.Items) != 0 || page.Total != 0 {
		t.Errorf("fetchList() = %+v, %v, want an empty page", page, err)
	}
}

func TestFetchListPassesCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := fetchList(ctx, newFixtureRunner(t, "list_mixed.json"), viewerQuery(forge.RoleAssignee, openAnyGroup, mergedGroup))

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
	q := viewerQuery(forge.RoleAssignee, openAnyGroup, mergedGroup, closedGroup)
	q.Counts = []forge.CountQuery{{Tab: "review", Query: viewerQuery(forge.RoleReviewer, openAnyGroup, mergedGroup, closedGroup)}}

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

	t.Fatalf("no #%d in page", number)

	return forge.ChangeRequest{}
}
