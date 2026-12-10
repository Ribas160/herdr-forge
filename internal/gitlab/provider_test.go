package gitlab

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func TestProviderTerms(t *testing.T) {
	want := forge.Terms{Name: "GitLab", Noun: "MR", NounPlural: "MRs", LongNounPlural: "merge requests", RefPrefix: "!", Tool: "glab", PipelineNoun: "Pipeline", ExactApprovals: true}

	if got := NewProvider(testHost, nil).Terms(); got != want {
		t.Errorf("Terms() = %#v, want %#v", got, want)
	}
}

func TestProviderMe(t *testing.T) {
	runner := newFixtureRunner(t, "me.json")

	got, err := NewProvider(testHost, runner).Me(context.Background())

	if err != nil {
		t.Fatalf("Me() error = %v", err)
	}

	if got.Username != "alice" {
		t.Errorf("Me() = %#v, want alice", got)
	}

	if call := runner.call(t, "Me"); call.vars != nil {
		t.Errorf("Me vars = %#v, want nil", call.vars)
	}
}

func TestProviderMeFailures(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		failure error
		want    error
	}{
		{name: "null current user", data: `{"currentUser":null}`, want: forge.ErrUnauthorized},
		{name: "blank username", data: `{"currentUser":{"username":""}}`, want: forge.ErrUnauthorized},
		{name: "runner failure", failure: forge.ErrToolMissing, want: forge.ErrToolMissing},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &fixtureRunner{
				failures:  map[string]error{},
				responses: map[string]fixtureResponse{"Me": {Data: []byte(tt.data)}},
			}

			if tt.failure != nil {
				runner.failures["Me"] = tt.failure
			}

			_, err := NewProvider(testHost, runner).Me(context.Background())

			if !errors.Is(err, tt.want) {
				t.Errorf("Me() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestProviderMePartial(t *testing.T) {
	runner := &fixtureRunner{
		failures: map[string]error{},
		responses: map[string]fixtureResponse{
			"Me": {Data: []byte(`{"currentUser":{"username":"alice"}}`), Errors: []string{"rate limited field"}},
		},
	}

	got, err := NewProvider(testHost, runner).Me(context.Background())

	var partial forge.PartialError

	if !errors.As(err, &partial) || got.Username != "alice" {
		t.Errorf("Me() = %#v, %v, want alice with PartialError", got, err)
	}
}

func TestProviderSearchRepos(t *testing.T) {
	runner := newFixtureRunner(t, "repos_search.json")

	got, err := NewProvider(testHost, runner).SearchRepos(context.Background(), "  shop  ")

	if err != nil {
		t.Fatalf("SearchRepos() error = %v", err)
	}

	want := []string{"acme/shop", "acme/platform/api"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("SearchRepos() = %#v, want %#v", got, want)
	}

	call := runner.call(t, "SearchRepos")

	if !reflect.DeepEqual(call.vars, map[string]any{"search": "shop"}) {
		t.Errorf("vars = %#v, want search shop", call.vars)
	}

	if !strings.Contains(call.query, "search: $search, searchNamespaces: true, first: 20") {
		t.Errorf("query lacks search arguments:\n%s", call.query)
	}
}

func TestProviderSearchReposBlankText(t *testing.T) {
	runner := newFixtureRunner(t, "repos_empty.json")

	got, err := NewProvider(testHost, runner).SearchRepos(context.Background(), " ")

	if err != nil {
		t.Fatalf("SearchRepos() error = %v", err)
	}

	if got == nil || len(got) != 0 {
		t.Errorf("SearchRepos() = %#v, want empty slice", got)
	}

	call := runner.call(t, "SearchRepos")

	if call.vars != nil || strings.Contains(call.query, "search:") {
		t.Errorf("blank search sent vars %#v and query:\n%s", call.vars, call.query)
	}
}

func TestRepoSearchDocumentGolden(t *testing.T) {
	goldenQuery(t, "repos_search", repoSearchDocument("shop").text)
	goldenQuery(t, "repos_membership", repoSearchDocument("").text)
}

func TestProviderSearchReposFailures(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		failure error
		wantErr error
		want    []string
	}{
		{name: "null projects", data: `{"projects":null}`, want: []string{}},
		{name: "runner failure", failure: forge.ErrTimeout, wantErr: forge.ErrTimeout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &fixtureRunner{
				failures:  map[string]error{},
				responses: map[string]fixtureResponse{"SearchRepos": {Data: []byte(tt.data)}},
			}

			if tt.failure != nil {
				runner.failures["SearchRepos"] = tt.failure
			}

			got, err := NewProvider(testHost, runner).SearchRepos(context.Background(), "shop")

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("SearchRepos() error = %v, want %v", err, tt.wantErr)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("SearchRepos() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestProviderListAndDetailDelegate(t *testing.T) {
	runner := newFixtureRunner(t, "detail_full.json")
	provider := NewProvider(testHost, runner)

	detail, err := provider.Detail(context.Background(), shopRef())

	if err != nil {
		t.Fatalf("Detail() error = %v", err)
	}

	if detail.Pipeline == nil || detail.Pipeline.Stages[0].Jobs[0].URL != "https://gitlab.example.com/acme/shop/-/jobs/1001" {
		t.Errorf("Detail() job URL not built from the provider host: %#v", detail.Pipeline)
	}

	_, err = provider.List(context.Background(), forge.Query{})

	if !errors.Is(err, errNoGroups) {
		t.Errorf("List() error = %v, want errNoGroups", err)
	}
}

func TestProviderParseURL(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		want   forge.Ref
		wantOK bool
	}{
		{
			name:   "plain",
			raw:    "https://gitlab.example.com/acme/shop/-/merge_requests/409",
			want:   forge.Ref{Repo: "acme/shop", Number: 409},
			wantOK: true,
		},
		{
			name:   "nested groups",
			raw:    "https://gitlab.example.com/acme/platform/payments/api/-/merge_requests/7",
			want:   forge.Ref{Repo: "acme/platform/payments/api", Number: 7},
			wantOK: true,
		},
		{
			name:   "diffs",
			raw:    "https://gitlab.example.com/acme/shop/-/merge_requests/409/diffs",
			want:   forge.Ref{Repo: "acme/shop", Number: 409},
			wantOK: true,
		},
		{
			name:   "trailing sentence punctuation",
			raw:    "https://gitlab.example.com/acme/shop/-/merge_requests/12).",
			want:   forge.Ref{Repo: "acme/shop", Number: 12},
			wantOK: true,
		},
		{
			name:   "trailing comma",
			raw:    "https://gitlab.example.com/acme/shop/-/merge_requests/12,",
			want:   forge.Ref{Repo: "acme/shop", Number: 12},
			wantOK: true,
		},
		{
			name: "letters after the number",
			raw:  "https://gitlab.example.com/acme/shop/-/merge_requests/12abc",
		},
		{
			name:   "note anchor",
			raw:    "https://gitlab.example.com/acme/shop/-/merge_requests/409#note_123456",
			want:   forge.Ref{Repo: "acme/shop", Number: 409},
			wantOK: true,
		},
		{
			name:   "diffs with note anchor and query",
			raw:    "https://gitlab.example.com/acme/shop/-/merge_requests/409/diffs?commit_id=abc#note_1",
			want:   forge.Ref{Repo: "acme/shop", Number: 409},
			wantOK: true,
		},
		{
			name:   "trailing slash and spaces",
			raw:    "  https://gitlab.example.com/acme/shop/-/merge_requests/409/  ",
			want:   forge.Ref{Repo: "acme/shop", Number: 409},
			wantOK: true,
		},
		{
			name:   "host case-insensitive",
			raw:    "https://GitLab.Example.com/acme/shop/-/merge_requests/409",
			want:   forge.Ref{Repo: "acme/shop", Number: 409},
			wantOK: true,
		},
		{name: "other host", raw: "https://gitlab.com/acme/shop/-/merge_requests/409"},
		{name: "host suffix", raw: "https://gitlab.example.com.evil.io/acme/shop/-/merge_requests/409"},
		{name: "http scheme", raw: "http://gitlab.example.com/acme/shop/-/merge_requests/409"},
		{name: "issue", raw: "https://gitlab.example.com/acme/shop/-/issues/409"},
		{name: "merge request list", raw: "https://gitlab.example.com/acme/shop/-/merge_requests"},
		{name: "no repo", raw: "https://gitlab.example.com/-/merge_requests/409"},
		{name: "non-numeric", raw: "https://gitlab.example.com/acme/shop/-/merge_requests/new"},
		{name: "number with suffix", raw: "https://gitlab.example.com/acme/shop/-/merge_requests/409abc"},
		{name: "zero", raw: "https://gitlab.example.com/acme/shop/-/merge_requests/0"},
		{name: "not a URL", raw: "acme/shop!409"},
		{name: "empty", raw: ""},
	}

	provider := NewProvider(testHost, nil)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := provider.ParseURL(tt.raw)

			if ok != tt.wantOK || got != tt.want {
				t.Errorf("ParseURL(%q) = %#v, %v, want %#v, %v", tt.raw, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
