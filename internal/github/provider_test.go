package github

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func TestProviderTerms(t *testing.T) {
	want := forge.Terms{Name: "GitHub", Noun: "PR", NounPlural: "PRs", LongNounPlural: "pull requests", RefPrefix: "#", Tool: "gh", PipelineNoun: "Checks"}

	if got := NewProvider(testHost, nil).Terms(); got != want {
		t.Errorf("Terms() = %#v, want %#v", got, want)
	}

	if got := (forge.Ref{Repo: "acme/shop", Number: 12}).String(Terms()); got != "#12" {
		t.Errorf("Ref.String() = %q, want #12", got)
	}
}

func TestProviderMe(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.responses["Me"] = fixtureResponse{Data: json.RawMessage(`{"viewer":{"login":"alice","name":"Alice Example"}}`)}

	got, err := NewProvider(testHost, runner).Me(context.Background())

	if err != nil || got != (forge.User{Username: "alice", Name: "Alice Example"}) {
		t.Fatalf("Me() = %#v, %v, want alice", got, err)
	}

	if call := runner.call(t, "Me"); call.vars != nil {
		t.Errorf("Me vars = %#v, want nil", call.vars)
	}
}

func TestProviderMeFailures(t *testing.T) {
	tests := []struct {
		name     string
		response fixtureResponse
		failure  error
		want     error
	}{
		{name: "null viewer", response: fixtureResponse{Data: json.RawMessage(`{"viewer":null}`)}, want: forge.ErrUnauthorized},
		{name: "blank login", response: fixtureResponse{Data: json.RawMessage(`{"viewer":{"login":""}}`)}, want: forge.ErrUnauthorized},
		{name: "runner failure", failure: forge.ErrToolMissing, want: forge.ErrToolMissing},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newFixtureRunner(t, "")
			runner.responses["Me"] = tt.response

			if tt.failure != nil {
				runner.failures["Me"] = tt.failure
			}

			if _, err := NewProvider(testHost, runner).Me(context.Background()); !errors.Is(err, tt.want) {
				t.Errorf("Me() error = %v, want %v", err, tt.want)
			}
		})
	}

	runner := newFixtureRunner(t, "")
	runner.responses["Me"] = fixtureResponse{Data: json.RawMessage(`[]`)}

	if _, err := NewProvider(testHost, runner).Me(context.Background()); err == nil || !strings.Contains(err.Error(), "decode viewer") {
		t.Errorf("Me() error = %v, want a decode error", err)
	}
}

func TestProviderMePartial(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.responses["Me"] = fixtureResponse{Data: json.RawMessage(`{"viewer":{"login":"alice"}}`), Errors: []string{"rate limited field"}}

	got, err := NewProvider(testHost, runner).Me(context.Background())

	var partial forge.PartialError

	if !errors.As(err, &partial) || got.Username != "alice" {
		t.Errorf("Me() = %#v, %v, want alice with PartialError", got, err)
	}
}

func TestMeQueryGolden(t *testing.T) {
	goldenQuery(t, "me", meQuery)
}

func TestProviderListAndDetailDelegate(t *testing.T) {
	provider := NewProvider(testHost, newFixtureRunner(t, "detail_full.json"))

	if detail, err := provider.Detail(context.Background(), shopRef()); err != nil || detail.Ref != shopRef() {
		t.Errorf("Detail() = %v, %v, want %v", detail.Ref, err, shopRef())
	}

	if _, err := provider.List(context.Background(), forge.Query{}); !errors.Is(err, errNoGroups) {
		t.Errorf("List() error = %v, want errNoGroups", err)
	}
}

func TestProviderParseURL(t *testing.T) {
	pr := forge.Ref{Repo: "acme/shop", Number: 409}

	tests := []struct {
		name   string
		host   string
		raw    string
		want   forge.Ref
		wantOK bool
	}{
		{name: "plain", raw: "https://github.com/acme/shop/pull/409", want: pr, wantOK: true},
		{name: "files", raw: "https://github.com/acme/shop/pull/409/files", want: pr, wantOK: true},
		{name: "commits", raw: "https://github.com/acme/shop/pull/409/commits/0a1b2c3", want: pr, wantOK: true},
		{name: "checks", raw: "https://github.com/acme/shop/pull/409/checks?check_run_id=1", want: pr, wantOK: true},
		{name: "review comment anchor", raw: "https://github.com/acme/shop/pull/409#discussion_r123456", want: pr, wantOK: true},
		{name: "issue comment anchor", raw: "https://github.com/acme/shop/pull/409#issuecomment-1", want: pr, wantOK: true},
		{name: "files with query and anchor", raw: "https://github.com/acme/shop/pull/409/files?diff=split#diff-abc", want: pr, wantOK: true},
		{name: "trailing slash and spaces", raw: "  https://github.com/acme/shop/pull/409/  ", want: pr, wantOK: true},
		{name: "trailing sentence punctuation", raw: "https://github.com/acme/shop/pull/409).", want: pr, wantOK: true},
		{name: "trailing comma", raw: "https://github.com/acme/shop/pull/409,", want: pr, wantOK: true},
		{name: "host case-insensitive", raw: "https://GitHub.com/acme/shop/pull/409", want: pr, wantOK: true},
		{name: "repo with dots", raw: "https://github.com/acme/shop.web/pull/7", want: forge.Ref{Repo: "acme/shop.web", Number: 7}, wantOK: true},
		{name: "enterprise host", host: "github.example.com", raw: "https://github.example.com/acme/shop/pull/409", want: pr, wantOK: true},
		{name: "github.com link on an enterprise host", host: "github.example.com", raw: "https://github.com/acme/shop/pull/409"},
		{name: "other host", raw: "https://gitlab.example.com/acme/shop/pull/409"},
		{name: "host suffix", raw: "https://github.com.evil.io/acme/shop/pull/409"},
		{name: "http scheme", raw: "http://github.com/acme/shop/pull/409"},
		{name: "issue", raw: "https://github.com/acme/shop/issues/409"},
		{name: "pull list", raw: "https://github.com/acme/shop/pulls"},
		{name: "pull without number", raw: "https://github.com/acme/shop/pull"},
		{name: "no repo", raw: "https://github.com/acme/pull/409"},
		{name: "letters after the number", raw: "https://github.com/acme/shop/pull/409abc"},
		{name: "non-numeric", raw: "https://github.com/acme/shop/pull/new"},
		{name: "zero", raw: "https://github.com/acme/shop/pull/0"},
		{name: "leading zero", raw: "https://github.com/acme/shop/pull/0409"},
		{name: "invalid owner", raw: "https://github.com/-acme/shop/pull/409"},
		{name: "not a URL", raw: "acme/shop#409"},
		{name: "empty", raw: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host := tt.host

			if host == "" {
				host = testHost
			}

			got, ok := NewProvider(host, nil).ParseURL(tt.raw)

			if ok != tt.wantOK || got != tt.want {
				t.Errorf("ParseURL(%q) = %#v, %v, want %#v, %v", tt.raw, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func repoRunner(t *testing.T) *fixtureRunner {
	t.Helper()

	runner := newFixtureRunner(t, "")
	runner.responses["ViewerOrgs"] = fixtureResponse{Data: json.RawMessage(`{"viewer":{"organizations":{"nodes":[{"login":"acme"},null,{"login":"bad org"},{"login":"globex"}]}}}`)}
	runner.responses["SearchRepos"] = fixtureResponse{Data: json.RawMessage(`{"search":{"nodes":[{"nameWithOwner":"acme/shop"},{},null,{"nameWithOwner":"globex/shop-api"}]}}`)}

	return runner
}

func TestProviderSearchReposScopesToViewerAndOrgs(t *testing.T) {
	runner := repoRunner(t)
	provider := NewProvider(testHost, runner)

	got, err := provider.SearchRepos(context.Background(), "  shop is:private  ")

	if err != nil {
		t.Fatalf("SearchRepos() error = %v", err)
	}

	if want := []string{"acme/shop", "globex/shop-api"}; !reflect.DeepEqual(got, want) {
		t.Errorf("SearchRepos() = %#v, want %#v", got, want)
	}

	want := map[string]any{"query": `"shop" "is:private" in:name fork:true archived:false user:@me org:acme org:globex`}

	if call := runner.call(t, "SearchRepos"); !reflect.DeepEqual(call.vars, want) {
		t.Errorf("vars = %#v, want %#v", call.vars, want)
	}

	if _, err := provider.SearchRepos(context.Background(), "billing"); err != nil {
		t.Fatalf("second SearchRepos() error = %v", err)
	}

	if got, want := runner.operations(), []string{"SearchRepos", "SearchRepos", "ViewerOrgs"}; !reflect.DeepEqual(got, want) {
		t.Errorf("operations = %q, want the organizations loaded once: %q", got, want)
	}
}

func TestProviderSearchReposOwnerPrefix(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{text: "globex/shop", want: `"shop" in:name fork:true archived:false user:globex`},
		{text: "globex/", want: "fork:true archived:false user:globex"},
		{text: "bad owner/shop", want: `"bad" "owner/shop" in:name fork:true archived:false user:@me org:acme org:globex`},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			runner := repoRunner(t)

			if _, err := NewProvider(testHost, runner).SearchRepos(context.Background(), tt.text); err != nil {
				t.Fatalf("SearchRepos() error = %v", err)
			}

			if got := runner.call(t, "SearchRepos").vars["query"]; got != tt.want {
				t.Errorf("query = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestProviderSearchReposBlankTextListsViewerRepos(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.responses["SearchRepos"] = fixtureResponse{Data: json.RawMessage(`{"viewer":{"repositories":{"nodes":[{"nameWithOwner":"alice/dotfiles"},{"nameWithOwner":"acme/shop"}]}}}`)}

	got, err := NewProvider(testHost, runner).SearchRepos(context.Background(), " ")

	if err != nil || !reflect.DeepEqual(got, []string{"alice/dotfiles", "acme/shop"}) {
		t.Fatalf("SearchRepos() = %#v, %v", got, err)
	}

	if call := runner.call(t, "SearchRepos"); call.vars != nil || strings.Contains(call.query, "search(") {
		t.Errorf("blank search sent vars %#v and query:\n%s", call.vars, call.query)
	}

	if ops := runner.operations(); len(ops) != 1 {
		t.Errorf("operations = %q, want only the viewer's repos", ops)
	}
}

func TestRepoDocumentsGolden(t *testing.T) {
	goldenQuery(t, "repos_search", repoSearchDocument(`"shop" in:name`).text)
	goldenQuery(t, "repos_viewer", viewerReposDocument().text)
	goldenQuery(t, "viewer_orgs", viewerOrgsDocument().text)
}

func TestProviderSearchReposFailures(t *testing.T) {
	tests := []struct {
		name      string
		orgs      fixtureResponse
		orgsErr   error
		repos     fixtureResponse
		reposErr  error
		wantErr   error
		wantText  string
		wantRepos []string
	}{
		{name: "orgs fail", orgsErr: forge.ErrTimeout, wantErr: forge.ErrTimeout},
		{name: "orgs malformed", orgs: fixtureResponse{Data: json.RawMessage(`[]`)}, wantText: "decode organizations"},
		{name: "search fails", orgs: fixtureResponse{Data: json.RawMessage(`{"viewer":null}`)}, reposErr: forge.ErrNetwork, wantErr: forge.ErrNetwork},
		{name: "search malformed", orgs: fixtureResponse{Data: json.RawMessage(`{"viewer":null}`)}, repos: fixtureResponse{Data: json.RawMessage(`[]`)}, wantText: "decode repo search"},
		{name: "null search", orgs: fixtureResponse{Data: json.RawMessage(`{"viewer":null}`)}, repos: fixtureResponse{Data: json.RawMessage(`{"search":null}`)}, wantRepos: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newFixtureRunner(t, "")
			runner.responses["ViewerOrgs"] = tt.orgs
			runner.responses["SearchRepos"] = tt.repos

			if tt.orgsErr != nil {
				runner.failures["ViewerOrgs"] = tt.orgsErr
			}

			if tt.reposErr != nil {
				runner.failures["SearchRepos"] = tt.reposErr
			}

			got, err := NewProvider(testHost, runner).SearchRepos(context.Background(), "shop")

			switch {
			case tt.wantErr != nil && !errors.Is(err, tt.wantErr):
				t.Errorf("SearchRepos() error = %v, want %v", err, tt.wantErr)
			case tt.wantText != "" && (err == nil || !strings.Contains(err.Error(), tt.wantText)):
				t.Errorf("SearchRepos() error = %v, want %q", err, tt.wantText)
			case tt.wantErr == nil && tt.wantText == "" && (err != nil || !reflect.DeepEqual(got, tt.wantRepos)):
				t.Errorf("SearchRepos() = %#v, %v, want %#v", got, err, tt.wantRepos)
			}
		})
	}
}

func TestProviderSearchReposPartialOrgsAreNotCached(t *testing.T) {
	runner := repoRunner(t)
	orgs := runner.responses["ViewerOrgs"]
	orgs.Errors = []string{"organizations timed out"}
	runner.responses["ViewerOrgs"] = orgs
	search := runner.responses["SearchRepos"]
	search.Errors = []string{"search timed out"}
	runner.responses["SearchRepos"] = search
	provider := NewProvider(testHost, runner)

	got, err := provider.SearchRepos(context.Background(), "shop")

	var partial forge.PartialError

	if !errors.As(err, &partial) || !reflect.DeepEqual(partial.Messages, []string{"organizations timed out", "search timed out"}) || len(got) != 2 {
		t.Fatalf("SearchRepos() = %#v, %v, want both partial messages with the repos", got, err)
	}

	_, _ = provider.SearchRepos(context.Background(), "shop")

	if got, want := runner.operations(), []string{"SearchRepos", "SearchRepos", "ViewerOrgs", "ViewerOrgs"}; !reflect.DeepEqual(got, want) {
		t.Errorf("operations = %q, want the partial organizations fetched again: %q", got, want)
	}
}

func TestProviderSearchUsers(t *testing.T) {
	runner := newFixtureRunner(t, "")
	runner.responses["SearchUsers"] = fixtureResponse{Data: json.RawMessage(`{"search":{"nodes":[{"login":"bob","name":"Bob Stone"},{},null,{"login":"bobby","name":null}]}}`)}

	got, err := NewProvider(testHost, runner).SearchUsers(context.Background(), "  bob type:org  ")

	if err != nil {
		t.Fatalf("SearchUsers() error = %v", err)
	}

	if want := []forge.User{{Username: "bob", Name: "Bob Stone"}, {Username: "bobby"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("SearchUsers() = %#v, want %#v", got, want)
	}

	if want := map[string]any{"query": `"bob" "type:org" type:user`}; !reflect.DeepEqual(runner.call(t, "SearchUsers").vars, want) {
		t.Errorf("vars = %#v, want %#v", runner.call(t, "SearchUsers").vars, want)
	}
}

func TestProviderSearchUsersBlankTextSendsNothing(t *testing.T) {
	for _, text := range []string{" \t ", `""`, `\`} {
		runner := newFixtureRunner(t, "")

		got, err := NewProvider(testHost, runner).SearchUsers(context.Background(), text)

		if err != nil || got != nil || len(runner.calls) != 0 {
			t.Errorf("SearchUsers(%q) = %#v, %v with %d requests, want nothing sent", text, got, err, len(runner.calls))
		}
	}
}

func TestProviderSearchUsersFailures(t *testing.T) {
	tests := []struct {
		name     string
		response fixtureResponse
		failure  error
		wantErr  error
		wantText string
		want     []forge.User
	}{
		{name: "null search", response: fixtureResponse{Data: json.RawMessage(`{"search":null}`)}, want: []forge.User{}},
		{name: "malformed", response: fixtureResponse{Data: json.RawMessage(`[]`)}, wantText: "decode user search"},
		{name: "runner failure", failure: forge.ErrTimeout, wantErr: forge.ErrTimeout},
		{name: "partial", response: fixtureResponse{Data: json.RawMessage(`{"search":{"nodes":[]}}`), Errors: []string{"slow"}}, wantErr: forge.PartialError{Messages: []string{"slow"}}, want: []forge.User{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newFixtureRunner(t, "")
			runner.responses["SearchUsers"] = tt.response

			if tt.failure != nil {
				runner.failures["SearchUsers"] = tt.failure
			}

			got, err := NewProvider(testHost, runner).SearchUsers(context.Background(), "bob")

			if tt.wantText != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantText) {
					t.Errorf("SearchUsers() error = %v, want %q", err, tt.wantText)
				}

				return
			}

			if !reflect.DeepEqual(err, tt.wantErr) && !errors.Is(err, tt.wantErr) {
				t.Errorf("SearchUsers() error = %v, want %v", err, tt.wantErr)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("SearchUsers() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestUserSearchDocumentGolden(t *testing.T) {
	goldenQuery(t, "users_search", userSearchDocument(`"bob" type:user`).text)
}
