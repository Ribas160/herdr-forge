package github

import (
	"net/url"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func TestProviderListURL(t *testing.T) {
	tests := []struct {
		name  string
		host  string
		query forge.Query
		want  string
	}{
		{
			name:  "assigned tab, open and draft",
			query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Root: forge.RoleAssignee, RootIsViewer: true, Assignee: "alice"},
			want:  "is:pr archived:false is:open assignee:alice sort:updated-desc",
		},
		{
			name:  "review tab, open without drafts",
			query: forge.Query{Groups: []forge.StateGroup{openExcluded}, Root: forge.RoleReviewer, Reviewer: "alice"},
			want:  "is:pr archived:false is:open draft:false review-requested:alice sort:updated-desc",
		},
		{
			name:  "drafts only",
			query: forge.Query{Groups: []forge.StateGroup{draftOnly}, Root: forge.RoleAuthor, Author: "alice"},
			want:  "is:pr archived:false is:open draft:true author:alice sort:updated-desc",
		},
		{
			name:  "merged",
			query: forge.Query{Groups: []forge.StateGroup{mergedGroup}, Root: forge.RoleAuthor, Author: "alice"},
			want:  "is:pr archived:false is:merged author:alice sort:updated-desc",
		},
		{
			name:  "closed",
			query: forge.Query{Groups: []forge.StateGroup{closedGroup}, Root: forge.RoleAuthor, Author: "alice"},
			want:  "is:pr archived:false is:closed is:unmerged author:alice sort:updated-desc",
		},
		{
			name:  "every state drops the state qualifier",
			query: forge.Query{Groups: []forge.StateGroup{openAnyGroup, mergedGroup, closedGroup}, Root: forge.RoleAssignee, Assignee: "alice"},
			want:  "is:pr archived:false assignee:alice sort:updated-desc",
		},
		{
			name:  "merged and closed are is:closed",
			query: forge.Query{Groups: []forge.StateGroup{mergedGroup, closedGroup}, Root: forge.RoleAssignee, Assignee: "alice"},
			want:  "is:pr archived:false is:closed assignee:alice sort:updated-desc",
		},
		{
			name:  "open and closed are is:unmerged",
			query: forge.Query{Groups: []forge.StateGroup{closedGroup, openAnyGroup}, Root: forge.RoleAssignee, Assignee: "alice"},
			want:  "is:pr archived:false is:unmerged assignee:alice sort:updated-desc",
		},
		{
			name:  "open and merged have no single page",
			query: forge.Query{Groups: []forge.StateGroup{openAnyGroup, mergedGroup}, Root: forge.RoleAssignee, Assignee: "alice"},
		},
		{
			name:  "every state but drafts has no single page",
			query: forge.Query{Groups: []forge.StateGroup{openExcluded, mergedGroup, closedGroup}, Root: forge.RoleAssignee, Assignee: "alice"},
		},
		{
			name:  "several repos with people and search",
			query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Repos: []string{"acme/shop", "acme/billing"}, Reviewer: "bob", Search: `fix "cart" is:merged`},
			want:  `is:pr archived:false is:open repo:acme/shop repo:acme/billing review-requested:bob "fix" "cart" "is:merged" in:title,body sort:updated-desc`,
		},
		{
			name:  "repo only",
			host:  "github.example.com",
			query: forge.Query{Groups: []forge.StateGroup{mergedGroup}, Repos: []string{"acme/shop"}},
			want:  "is:pr archived:false is:merged repo:acme/shop sort:updated-desc",
		},
		{
			name:  "least recently updated",
			query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Root: forge.RoleAuthor, Author: "alice", Order: forge.OrderUpdatedAsc},
			want:  "is:pr archived:false is:open author:alice sort:updated-asc",
		},
		{
			name:  "newest over every state",
			query: forge.Query{Groups: []forge.StateGroup{openAnyGroup, mergedGroup, closedGroup}, Root: forge.RoleAssignee, Assignee: "alice", Order: forge.OrderCreatedDesc},
			want:  "is:pr archived:false assignee:alice sort:created-desc",
		},
		{
			name:  "oldest over merged and closed",
			query: forge.Query{Groups: []forge.StateGroup{mergedGroup, closedGroup}, Repos: []string{"acme/shop"}, Order: forge.OrderCreatedAsc},
			want:  "is:pr archived:false is:closed repo:acme/shop sort:created-asc",
		},
		{
			name:  "newest over open and closed",
			query: forge.Query{Groups: []forge.StateGroup{openAnyGroup, closedGroup}, Root: forge.RoleAuthor, Author: "alice", Order: forge.OrderCreatedDesc},
			want:  "is:pr archived:false is:unmerged author:alice sort:created-desc",
		},
		{
			name:  "unknown order falls back to recently updated",
			query: forge.Query{Groups: []forge.StateGroup{mergedGroup}, Root: forge.RoleAuthor, Author: "alice", Order: "title-asc"},
			want:  "is:pr archived:false is:merged author:alice sort:updated-desc",
		},
		{
			name:  "no scope",
			query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}},
		},
		{
			name:  "invalid login",
			query: forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Root: forge.RoleAuthor, Author: "bob is:merged"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host := tt.host

			if host == "" {
				host = testHost
			}

			got := NewProvider(host, nil).ListURL(tt.query)

			if tt.want == "" {
				if got != "" {
					t.Errorf("ListURL() = %q, want no page", got)
				}

				return
			}

			want := "https://" + host + "/pulls?" + url.Values{"q": {tt.want}}.Encode()

			if got != want {
				t.Errorf("ListURL() = %q\nwant       %q", got, want)
			}
		})
	}
}

func TestProviderListURLEscapesQuery(t *testing.T) {
	got := NewProvider(testHost, nil).ListURL(forge.Query{Groups: []forge.StateGroup{openAnyGroup}, Repos: []string{"acme/shop"}, Search: "a&b=c #1"})
	want := "https://github.com/pulls?q=is%3Apr+archived%3Afalse+is%3Aopen+repo%3Aacme%2Fshop+%22a%26b%3Dc%22+%22%231%22+in%3Atitle%2Cbody+sort%3Aupdated-desc"

	if got != want {
		t.Errorf("ListURL() = %q\nwant       %q", got, want)
	}
}
