package gitlab

import (
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func TestProviderListURL(t *testing.T) {
	openAny := forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftAny}
	merged := forge.StateGroup{State: forge.StateMerged, Draft: forge.DraftAny}
	closed := forge.StateGroup{State: forge.StateClosed, Draft: forge.DraftAny}

	tests := []struct {
		name  string
		query forge.Query
		want  string
	}{
		{
			name:  "assigned tab, open and draft",
			query: forge.Query{Groups: []forge.StateGroup{openAny}, Root: forge.RoleAssignee, RootIsViewer: true, Assignee: "alice"},
			want:  "https://gitlab.example.com/dashboard/merge_requests?assignee_username=alice&sort=updated_desc&state=opened",
		},
		{
			name:  "review tab, open without drafts",
			query: forge.Query{Groups: []forge.StateGroup{{State: forge.StateOpen, Draft: forge.DraftExcluded}}, Reviewer: "alice"},
			want:  "https://gitlab.example.com/dashboard/merge_requests?draft=no&reviewer_username=alice&sort=updated_desc&state=opened",
		},
		{
			name:  "drafts only",
			query: forge.Query{Groups: []forge.StateGroup{{State: forge.StateOpen, Draft: forge.DraftOnly}}, Author: "alice"},
			want:  "https://gitlab.example.com/dashboard/merge_requests?author_username=alice&draft=yes&sort=updated_desc&state=opened",
		},
		{
			name:  "merged",
			query: forge.Query{Groups: []forge.StateGroup{merged}, Author: "alice"},
			want:  "https://gitlab.example.com/dashboard/merge_requests?author_username=alice&sort=updated_desc&state=merged",
		},
		{
			name:  "closed",
			query: forge.Query{Groups: []forge.StateGroup{closed}, Author: "alice"},
			want:  "https://gitlab.example.com/dashboard/merge_requests?author_username=alice&sort=updated_desc&state=closed",
		},
		{
			name:  "every state is state all",
			query: forge.Query{Groups: []forge.StateGroup{openAny, merged, closed}, Assignee: "alice"},
			want:  "https://gitlab.example.com/dashboard/merge_requests?assignee_username=alice&sort=updated_desc&state=all",
		},
		{
			name:  "open and merged have no single page",
			query: forge.Query{Groups: []forge.StateGroup{openAny, merged}, Assignee: "alice"},
		},
		{
			name:  "every state but drafts has no single page",
			query: forge.Query{Groups: []forge.StateGroup{{State: forge.StateOpen, Draft: forge.DraftExcluded}, merged, closed}, Assignee: "alice"},
		},
		{
			name:  "one repo with people",
			query: forge.Query{Groups: []forge.StateGroup{openAny}, Repos: []string{"acme/platform/shop"}, Assignee: "bob", Reviewer: "alice"},
			want:  "https://gitlab.example.com/acme/platform/shop/-/merge_requests?assignee_username=bob&reviewer_username=alice&sort=updated_desc&state=opened",
		},
		{
			name:  "one repo without people",
			query: forge.Query{Groups: []forge.StateGroup{openAny}, Repos: []string{"acme/shop"}},
			want:  "https://gitlab.example.com/acme/shop/-/merge_requests?sort=updated_desc&state=opened",
		},
		{
			name:  "several repos have no single page",
			query: forge.Query{Groups: []forge.StateGroup{openAny}, Repos: []string{"acme/shop", "acme/cart"}, Author: "bob"},
		},
		{
			name:  "no repo and no people have no page",
			query: forge.Query{Groups: []forge.StateGroup{openAny}},
		},
		{
			name:  "search on the dashboard",
			query: forge.Query{Groups: []forge.StateGroup{openAny}, Reviewer: "alice", Search: "fix cart"},
			want:  "https://gitlab.example.com/dashboard/merge_requests?reviewer_username=alice&search=fix+cart&sort=updated_desc&state=opened",
		},
		{
			name:  "search in one repo",
			query: forge.Query{Groups: []forge.StateGroup{merged}, Repos: []string{"acme/shop"}, Search: "SHOP-123 & #1"},
			want:  "https://gitlab.example.com/acme/shop/-/merge_requests?search=SHOP-123+%26+%231&sort=updated_desc&state=merged",
		},
		{
			name:  "search alone has no page",
			query: forge.Query{Groups: []forge.StateGroup{openAny}, Search: "cart"},
		},
		{
			name:  "least recently updated",
			query: forge.Query{Groups: []forge.StateGroup{openAny}, Author: "alice", Order: forge.OrderUpdatedAsc},
			want:  "https://gitlab.example.com/dashboard/merge_requests?author_username=alice&sort=updated_asc&state=opened",
		},
		{
			name:  "newest",
			query: forge.Query{Groups: []forge.StateGroup{openAny, merged, closed}, Repos: []string{"acme/shop"}, Order: forge.OrderCreatedDesc},
			want:  "https://gitlab.example.com/acme/shop/-/merge_requests?sort=created_date&state=all",
		},
		{
			name:  "oldest",
			query: forge.Query{Groups: []forge.StateGroup{merged}, Reviewer: "bob", Order: forge.OrderCreatedAsc},
			want:  "https://gitlab.example.com/dashboard/merge_requests?reviewer_username=bob&sort=created_asc&state=merged",
		},
		{
			name:  "unknown order is recently updated",
			query: forge.Query{Groups: []forge.StateGroup{openAny}, Author: "alice", Order: "title-asc"},
			want:  "https://gitlab.example.com/dashboard/merge_requests?author_username=alice&sort=updated_desc&state=opened",
		},
		{
			name:  "usernames are escaped",
			query: forge.Query{Groups: []forge.StateGroup{openAny}, Assignee: "a&b"},
			want:  "https://gitlab.example.com/dashboard/merge_requests?assignee_username=a%26b&sort=updated_desc&state=opened",
		},
	}

	provider := NewProvider("gitlab.example.com", nil)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := provider.ListURL(tt.query); got != tt.want {
				t.Errorf("ListURL() = %q\nwant         %q", got, tt.want)
			}
		})
	}
}
