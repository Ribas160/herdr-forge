package github

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func TestSearchTermsQuoteEveryWord(t *testing.T) {
	tests := []struct {
		text string
		want []string
	}{
		{text: "", want: nil},
		{text: "   \t\n ", want: nil},
		{text: "fix cart", want: []string{`"fix"`, `"cart"`}},
		{text: "SHOP-123", want: []string{`"SHOP-123"`}},
		{text: "is:merged", want: []string{`"is:merged"`}},
		{text: "repo:evil/x author:mallory", want: []string{`"repo:evil/x"`, `"author:mallory"`}},
		{text: "-label:bug NOT OR AND", want: []string{`"-label:bug"`, `"NOT"`, `"OR"`, `"AND"`}},
		{text: `"exact phrase"`, want: []string{`"exact"`, `"phrase"`}},
		{text: `a"b" is:open`, want: []string{`"ab"`, `"is:open"`}},
		{text: `\" sort:created-asc`, want: []string{`"sort:created-asc"`}},
		{text: `fix\" in:comments`, want: []string{`"fix"`, `"in:comments"`}},
		{text: `""`, want: nil},
		{text: "(cart) ünïcödé", want: []string{`"(cart)"`, `"ünïcödé"`}},
	}

	for _, tt := range tests {
		if got := searchTerms(tt.text); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("searchTerms(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestCheckLogin(t *testing.T) {
	valid := []string{"alice", "Bob", "carol-smith", "a", "user1", "dave_acme", "x-", "0x"}
	invalid := []string{"", "-alice", "_bob", "alice bob", "alice\tbob", "bob\n", `bob"`, "bob:x", "is:merged", "@alice", "alice/bob", "alice,bob", "bob*", "ålice"}

	for _, login := range valid {
		if err := checkLogin(login); err != nil {
			t.Errorf("checkLogin(%q) error = %v, want nil", login, err)
		}
	}

	for _, login := range invalid {
		if err := checkLogin(login); !errors.Is(err, errInvalidLogin) {
			t.Errorf("checkLogin(%q) error = %v, want errInvalidLogin", login, err)
		}
	}
}

func TestCheckRepo(t *testing.T) {
	valid := []string{"acme/shop", "Acme/Shop.Web", "acme/.github", "acme/shop_v2", "acme/shop-api", "alice/x"}
	invalid := []string{"", "acme", "acme/", "/shop", "acme/shop/extra", "acme/..", "acme/.", "acme/shop api", `acme/shop"`, "acme/shop:x", "acme shop/x", "-acme/shop", "acme/shop repo:evil/x"}

	for _, repo := range valid {
		if err := checkRepo(repo); err != nil {
			t.Errorf("checkRepo(%q) error = %v, want nil", repo, err)
		}
	}

	for _, repo := range invalid {
		if err := checkRepo(repo); !errors.Is(err, errInvalidRepo) {
			t.Errorf("checkRepo(%q) error = %v, want errInvalidRepo", repo, err)
		}
	}
}

func TestPRSearchQuery(t *testing.T) {
	tests := []struct {
		name  string
		query forge.Query
		group forge.StateGroup
		want  string
	}{
		{
			name:  "open with drafts",
			query: forge.Query{Author: "alice"},
			group: openAnyGroup,
			want:  "is:pr archived:false is:open author:alice sort:updated-desc",
		},
		{
			name:  "open without drafts",
			query: forge.Query{Assignee: "alice"},
			group: openExcluded,
			want:  "is:pr archived:false is:open draft:false assignee:alice sort:updated-desc",
		},
		{
			name:  "drafts only",
			query: forge.Query{Reviewer: "alice"},
			group: draftOnly,
			want:  "is:pr archived:false is:open draft:true review-requested:alice sort:updated-desc",
		},
		{
			name:  "merged",
			query: forge.Query{Author: "alice"},
			group: mergedGroup,
			want:  "is:pr archived:false is:merged author:alice sort:updated-desc",
		},
		{
			name:  "closed without merged",
			query: forge.Query{Author: "alice"},
			group: closedGroup,
			want:  "is:pr archived:false is:closed is:unmerged author:alice sort:updated-desc",
		},
		{
			name:  "every person and several repos",
			query: forge.Query{Repos: []string{"acme/shop", "acme/billing"}, Assignee: "alice", Reviewer: "bob", Author: "carol"},
			group: openAnyGroup,
			want:  "is:pr archived:false is:open repo:acme/shop repo:acme/billing assignee:alice review-requested:bob author:carol sort:updated-desc",
		},
		{
			name:  "search text cannot add qualifiers",
			query: forge.Query{Repos: []string{"acme/shop"}, Search: `is:merged repo:evil/x "-author:alice" sort:created-asc`},
			group: openAnyGroup,
			want:  `is:pr archived:false is:open repo:acme/shop "is:merged" "repo:evil/x" "-author:alice" "sort:created-asc" in:title,body sort:updated-desc`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			search, err := newPRSearch(tt.query)

			if err != nil {
				t.Fatalf("newPRSearch() error = %v", err)
			}

			if got := search.query(stateQualifiers(tt.group)); got != tt.want {
				t.Errorf("query = %q\nwant    %q", got, tt.want)
			}
		})
	}
}

func TestPRSearchRejectsInjectedPeopleAndRepos(t *testing.T) {
	tests := []struct {
		name  string
		query forge.Query
		want  error
	}{
		{name: "assignee with a qualifier", query: forge.Query{Assignee: "alice is:merged"}, want: errInvalidLogin},
		{name: "reviewer with a quote", query: forge.Query{Reviewer: `bob" OR "x`}, want: errInvalidLogin},
		{name: "author with a colon", query: forge.Query{Author: "repo:evil/x"}, want: errInvalidLogin},
		{name: "author with a newline", query: forge.Query{Author: "carol\nis:open"}, want: errInvalidLogin},
		{name: "repo with a space", query: forge.Query{Repos: []string{"acme/shop is:merged"}}, want: errInvalidRepo},
		{name: "repo with a quote", query: forge.Query{Repos: []string{`acme/shop"`}}, want: errInvalidRepo},
		{name: "repo without owner", query: forge.Query{Repos: []string{"shop"}}, want: errInvalidRepo},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := newPRSearch(tt.query); !errors.Is(err, tt.want) {
				t.Errorf("newPRSearch() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRepoExistenceQuery(t *testing.T) {
	if got, want := repoExistenceQuery([]string{"acme/shop", "acme/billing"}), "repo:acme/shop repo:acme/billing fork:true"; got != want {
		t.Errorf("repoExistenceQuery() = %q, want %q", got, want)
	}
}

func TestPRSearchQueryFollowsOrder(t *testing.T) {
	tests := []struct {
		order forge.Order
		want  string
	}{
		{order: "", want: "is:pr archived:false is:open author:alice sort:updated-desc"},
		{order: forge.OrderUpdatedDesc, want: "is:pr archived:false is:open author:alice sort:updated-desc"},
		{order: forge.OrderUpdatedAsc, want: "is:pr archived:false is:open author:alice sort:updated-asc"},
		{order: forge.OrderCreatedDesc, want: "is:pr archived:false is:open author:alice sort:created-desc"},
		{order: forge.OrderCreatedAsc, want: "is:pr archived:false is:open author:alice sort:created-asc"},
		{order: "title-asc", want: "is:pr archived:false is:open author:alice sort:updated-desc"},
	}

	for _, tt := range tests {
		t.Run(string(tt.order), func(t *testing.T) {
			search, err := newPRSearch(forge.Query{Author: "alice", Order: tt.order})

			if err != nil {
				t.Fatalf("newPRSearch() error = %v", err)
			}

			if got := search.query(stateQualifiers(openAnyGroup)); got != tt.want {
				t.Errorf("query = %q\nwant    %q", got, tt.want)
			}
		})
	}
}
