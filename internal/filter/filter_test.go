package filter

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	open   = forge.StateOpen
	draft  = forge.StateDraft
	merged = forge.StateMerged
	closed = forge.StateClosed
)

var (
	openAny       = forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftAny}
	openNoDraft   = forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftExcluded}
	openDraftOnly = forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftOnly}
	mergedGroup   = forge.StateGroup{State: forge.StateMerged, Draft: forge.DraftAny}
	closedGroup   = forge.StateGroup{State: forge.StateClosed, Draft: forge.DraftAny}
)

func TestStateGroupsForEveryCombination(t *testing.T) {
	tests := []struct {
		states []forge.State
		want   []forge.StateGroup
	}{
		{states: []forge.State{open}, want: []forge.StateGroup{openNoDraft}},
		{states: []forge.State{draft}, want: []forge.StateGroup{openDraftOnly}},
		{states: []forge.State{merged}, want: []forge.StateGroup{mergedGroup}},
		{states: []forge.State{closed}, want: []forge.StateGroup{closedGroup}},
		{states: []forge.State{open, draft}, want: []forge.StateGroup{openAny}},
		{states: []forge.State{open, merged}, want: []forge.StateGroup{openNoDraft, mergedGroup}},
		{states: []forge.State{open, closed}, want: []forge.StateGroup{openNoDraft, closedGroup}},
		{states: []forge.State{draft, merged}, want: []forge.StateGroup{openDraftOnly, mergedGroup}},
		{states: []forge.State{draft, closed}, want: []forge.StateGroup{openDraftOnly, closedGroup}},
		{states: []forge.State{merged, closed}, want: []forge.StateGroup{mergedGroup, closedGroup}},
		{states: []forge.State{open, draft, merged}, want: []forge.StateGroup{openAny, mergedGroup}},
		{states: []forge.State{open, draft, closed}, want: []forge.StateGroup{openAny, closedGroup}},
		{states: []forge.State{open, merged, closed}, want: []forge.StateGroup{openNoDraft, mergedGroup, closedGroup}},
		{states: []forge.State{draft, merged, closed}, want: []forge.StateGroup{openDraftOnly, mergedGroup, closedGroup}},
		{states: []forge.State{open, draft, merged, closed}, want: []forge.StateGroup{openAny, mergedGroup, closedGroup}},
	}

	for _, tt := range tests {
		t.Run(Filter{States: tt.states}.StatesText(), func(t *testing.T) {
			f := Filter{Tab: TabAssigned, States: tt.states, Assignee: "alice"}

			q, err := f.Query("alice")

			if err != nil {
				t.Fatalf("Query() error = %v", err)
			}

			if !reflect.DeepEqual(q.Groups, tt.want) {
				t.Errorf("Groups = %v, want %v", q.Groups, tt.want)
			}
		})
	}
}

func TestStateGroupsIgnoreSelectionOrder(t *testing.T) {
	f := Filter{Tab: TabAssigned, States: []forge.State{closed, draft, merged, open}, Assignee: "alice"}

	q, err := f.Query("alice")

	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}

	want := []forge.StateGroup{openAny, mergedGroup, closedGroup}

	if !reflect.DeepEqual(q.Groups, want) {
		t.Errorf("Groups = %v, want %v", q.Groups, want)
	}
}

func TestDefault(t *testing.T) {
	tests := []struct {
		tab  Tab
		want Filter
	}{
		{tab: TabAssigned, want: Filter{Tab: TabAssigned, States: []forge.State{open, draft}, Assignee: "alice"}},
		{tab: TabReview, want: Filter{Tab: TabReview, States: []forge.State{open, draft}, Reviewer: "alice"}},
		{tab: TabAuthored, want: Filter{Tab: TabAuthored, States: []forge.State{open, draft}, Author: "alice"}},
		{tab: TabCustom, want: Filter{Tab: TabCustom, States: []forge.State{open, draft}}},
	}

	for _, tt := range tests {
		t.Run(string(tt.tab), func(t *testing.T) {
			if got := Default(tt.tab, "alice"); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Default() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPresetQueries(t *testing.T) {
	tests := []struct {
		tab  Tab
		want forge.Query
	}{
		{tab: TabAssigned, want: forge.Query{Groups: []forge.StateGroup{openAny}, Root: forge.RoleAssignee, RootIsViewer: true, Assignee: "alice", Order: forge.OrderUpdatedDesc}},
		{tab: TabReview, want: forge.Query{Groups: []forge.StateGroup{openAny}, Root: forge.RoleReviewer, RootIsViewer: true, Reviewer: "alice", Order: forge.OrderUpdatedDesc}},
		{tab: TabAuthored, want: forge.Query{Groups: []forge.StateGroup{openAny}, Root: forge.RoleAuthor, RootIsViewer: true, Author: "alice", Order: forge.OrderUpdatedDesc}},
	}

	for _, tt := range tests {
		t.Run(string(tt.tab), func(t *testing.T) {
			q, err := Default(tt.tab, "alice").Query("alice")

			if err != nil {
				t.Fatalf("Query() error = %v", err)
			}

			if !reflect.DeepEqual(q, tt.want) {
				t.Errorf("Query() = %+v, want %+v", q, tt.want)
			}
		})
	}
}

func TestPresetRole(t *testing.T) {
	tests := []struct {
		tab      Tab
		wantRole forge.Role
		wantOK   bool
	}{
		{tab: TabAssigned, wantRole: forge.RoleAssignee, wantOK: true},
		{tab: TabReview, wantRole: forge.RoleReviewer, wantOK: true},
		{tab: TabAuthored, wantRole: forge.RoleAuthor, wantOK: true},
		{tab: TabCustom},
	}

	for _, tt := range tests {
		t.Run(string(tt.tab), func(t *testing.T) {
			if role, ok := tt.tab.PresetRole(); role != tt.wantRole || ok != tt.wantOK {
				t.Errorf("PresetRole() = (%q, %v), want (%q, %v)", role, ok, tt.wantRole, tt.wantOK)
			}
		})
	}
}

func TestEveryPersonCanBeClearedOnEveryTab(t *testing.T) {
	for _, tab := range AllTabs() {
		for _, cleared := range PeopleRoles() {
			t.Run(string(tab)+"/"+string(cleared), func(t *testing.T) {
				f := Default(tab, "alice")
				f.Assignee, f.Reviewer, f.Author = "alice", "bob", "carol"
				f.SetPerson(cleared, "")

				q, err := f.Query("alice")

				if err != nil {
					t.Fatalf("Query() error = %v", err)
				}

				if got := personOf(q, cleared); got != "" {
					t.Errorf("cleared %s = %q, want empty", cleared, got)
				}

				for _, role := range PeopleRoles() {
					if role != cleared && personOf(q, role) == "" {
						t.Errorf("%s was cleared along with %s", role, cleared)
					}
				}
			})
		}
	}
}

func personOf(q forge.Query, role forge.Role) string {
	switch role {
	case forge.RoleAssignee:
		return q.Assignee
	case forge.RoleReviewer:
		return q.Reviewer
	}

	return q.Author
}

func TestRootPrecedenceAndViewer(t *testing.T) {
	tests := []struct {
		name       string
		filter     Filter
		wantRoot   forge.Role
		wantViewer bool
	}{
		{name: "only author", filter: Filter{Author: "bob"}, wantRoot: forge.RoleAuthor},
		{name: "only reviewer", filter: Filter{Reviewer: "bob"}, wantRoot: forge.RoleReviewer},
		{name: "assignee and reviewer", filter: Filter{Assignee: "carol", Reviewer: "bob"}, wantRoot: forge.RoleAssignee},
		{name: "reviewer and author", filter: Filter{Reviewer: "bob", Author: "carol"}, wantRoot: forge.RoleReviewer},
		{name: "all three", filter: Filter{Assignee: "carol", Reviewer: "bob", Author: "alice"}, wantRoot: forge.RoleAssignee},
		{name: "repos only", filter: Filter{Repos: []string{"acme/shop"}}, wantRoot: ""},
		{name: "blank assignee is not a scope", filter: Filter{Assignee: " @ ", Author: "bob"}, wantRoot: forge.RoleAuthor},
		{name: "root person is the viewer", filter: Filter{Reviewer: "@alice", Author: "bob"}, wantRoot: forge.RoleReviewer, wantViewer: true},
		{name: "viewer match ignores case", filter: Filter{Author: "Alice"}, wantRoot: forge.RoleAuthor, wantViewer: true},
		{name: "viewer in a non-root field", filter: Filter{Assignee: "bob", Reviewer: "alice"}, wantRoot: forge.RoleAssignee},
		{name: "review tab with reviewer cleared", filter: Filter{Tab: TabReview, Author: "carol"}, wantRoot: forge.RoleAuthor},
		{name: "assigned tab handed to someone else", filter: Filter{Tab: TabAssigned, Assignee: "bob"}, wantRoot: forge.RoleAssignee},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := tt.filter
			f.States = []forge.State{open}

			if f.Tab == "" {
				f.Tab = TabCustom
			}

			q, err := f.Query("alice")

			if err != nil {
				t.Fatalf("Query() error = %v", err)
			}

			if q.Root != tt.wantRoot || q.RootIsViewer != tt.wantViewer {
				t.Errorf("Root = %q, RootIsViewer = %v, want %q, %v", q.Root, q.RootIsViewer, tt.wantRoot, tt.wantViewer)
			}
		})
	}
}

func TestQueryWithoutViewerNeverUsesViewerRoot(t *testing.T) {
	q, err := Filter{Tab: TabCustom, States: []forge.State{open}, Author: "alice"}.Query("")

	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}

	if q.RootIsViewer {
		t.Error("RootIsViewer = true without a known viewer")
	}
}

func TestQuerySearch(t *testing.T) {
	long := strings.Repeat("é", MaxSearchRunes+5)

	tests := []struct {
		name   string
		search string
		want   string
	}{
		{name: "none", search: "", want: ""},
		{name: "trimmed", search: "  fix cart\t", want: "fix cart"},
		{name: "blank", search: "   ", want: ""},
		{name: "inner spaces kept", search: "SHOP-123  promo", want: "SHOP-123  promo"},
		{name: "capped in runes", search: long, want: strings.Repeat("é", MaxSearchRunes)},
		{name: "cut then trimmed", search: strings.Repeat("a", MaxSearchRunes-1) + " b", want: strings.Repeat("a", MaxSearchRunes-1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := Default(TabAssigned, "alice")
			f.Search = tt.search

			q, err := f.Query("alice")

			if err != nil {
				t.Fatalf("Query() error = %v", err)
			}

			if q.Search != tt.want {
				t.Errorf("Search = %q, want %q", q.Search, tt.want)
			}
		})
	}
}

func TestSearchAloneIsNotAScope(t *testing.T) {
	for _, tab := range AllTabs() {
		t.Run(string(tab), func(t *testing.T) {
			f := Filter{Tab: tab, States: []forge.State{open}, Search: "cart"}

			if err := f.Validate(); !errors.Is(err, ErrNeedsScope) {
				t.Errorf("Validate() = %v, want ErrNeedsScope", err)
			}
		})
	}
}

func TestDiffersFromPreset(t *testing.T) {
	tests := []struct {
		name   string
		tab    Tab
		change func(*Filter)
		want   bool
	}{
		{name: "assigned preset", tab: TabAssigned, change: func(*Filter) {}},
		{name: "custom preset", tab: TabCustom, change: func(*Filter) {}},
		{name: "same states in another order", tab: TabReview, change: func(f *Filter) { f.States = []forge.State{draft, open} }},
		{name: "preset person with @ and other case", tab: TabReview, change: func(f *Filter) { f.Reviewer = " @Alice" }},
		{name: "blank search", tab: TabAuthored, change: func(f *Filter) { f.Search = "  " }},
		{name: "empty repos slice", tab: TabAssigned, change: func(f *Filter) { f.Repos = []string{} }},
		{name: "state added", tab: TabAssigned, change: func(f *Filter) { f.ToggleState(merged) }, want: true},
		{name: "repo picked", tab: TabCustom, change: func(f *Filter) { f.Repos = []string{"acme/shop"} }, want: true},
		{name: "preset person cleared", tab: TabAssigned, change: func(f *Filter) { f.Assignee = "" }, want: true},
		{name: "preset person replaced", tab: TabReview, change: func(f *Filter) { f.Reviewer = "bob" }, want: true},
		{name: "other person added", tab: TabAuthored, change: func(f *Filter) { f.Reviewer = "bob" }, want: true},
		{name: "search set", tab: TabAssigned, change: func(f *Filter) { f.Search = "cart" }, want: true},
		{name: "default sort spelled out", tab: TabAssigned, change: func(f *Filter) { f.Sort = SortUpdatedDesc }},
		{name: "unknown sort", tab: TabReview, change: func(f *Filter) { f.Sort = "random" }},
		{name: "forge sort", tab: TabAuthored, change: func(f *Filter) { f.Sort = SortCreatedAsc }, want: true},
		{name: "local sort", tab: TabCustom, change: func(f *Filter) { f.Sort = SortStatusReady }, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := Default(tt.tab, "alice")
			tt.change(&f)

			if got := f.DiffersFromPreset("alice"); got != tt.want {
				t.Errorf("DiffersFromPreset() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResetToPresetRestoresEveryField(t *testing.T) {
	for _, tab := range AllTabs() {
		t.Run(string(tab), func(t *testing.T) {
			edited := Filter{Tab: tab, States: []forge.State{closed}, Repos: []string{"acme/shop"}, Assignee: "bob", Reviewer: "carol", Author: "bob", Search: "cart", Sort: SortRepoZA}

			if !edited.DiffersFromPreset("alice") {
				t.Fatalf("edited filter matches the preset")
			}

			if reset := Default(edited.Tab, "alice"); reset.DiffersFromPreset("alice") {
				t.Errorf("reset filter %+v differs from its preset", reset)
			}
		})
	}
}

func TestQueryNormalizesPeopleAndCopiesRepos(t *testing.T) {
	repos := []string{"acme/shop"}
	f := Filter{Tab: TabCustom, States: []forge.State{merged}, Repos: repos, Assignee: " @alice ", Reviewer: "@bob"}

	q, err := f.Query("alice")

	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}

	if q.Assignee != "alice" || q.Reviewer != "bob" || q.Author != "" {
		t.Errorf("people = (%q, %q, %q), want (alice, bob, \"\")", q.Assignee, q.Reviewer, q.Author)
	}

	q.Repos[0] = "changed"

	if repos[0] != "acme/shop" {
		t.Errorf("Query() shares the Repos slice with the filter")
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		filter Filter
		want   error
	}{
		{name: "preset default", filter: Default(TabReview, "alice")},
		{name: "no state", filter: Filter{Tab: TabAssigned, Assignee: "alice"}, want: ErrNoState},
		{name: "no state wins over missing scope", filter: Filter{Tab: TabCustom}, want: ErrNoState},
		{name: "custom without scope", filter: Default(TabCustom, "alice"), want: ErrNeedsScope},
		{name: "custom with blank people", filter: Filter{Tab: TabCustom, States: []forge.State{open}, Assignee: "@", Reviewer: "  "}, want: ErrNeedsScope},
		{name: "assigned with its person cleared", filter: Filter{Tab: TabAssigned, States: []forge.State{open}}, want: ErrNeedsScope},
		{name: "review with only a search", filter: Filter{Tab: TabReview, States: []forge.State{open}, Search: "cart"}, want: ErrNeedsScope},
		{name: "authored with a repo instead", filter: Filter{Tab: TabAuthored, States: []forge.State{open}, Repos: []string{"acme/x"}}},
		{name: "custom with repo", filter: Filter{Tab: TabCustom, States: []forge.State{open}, Repos: []string{"acme/x"}}},
		{name: "custom with author", filter: Filter{Tab: TabCustom, States: []forge.State{open}, Author: "bob"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.filter.Validate()

			if !errors.Is(err, tt.want) {
				t.Fatalf("Validate() = %v, want %v", err, tt.want)
			}

			_, queryErr := tt.filter.Query("alice")

			if !errors.Is(queryErr, tt.want) {
				t.Errorf("Query() error = %v, want %v", queryErr, tt.want)
			}
		})
	}
}

func TestErrorTexts(t *testing.T) {
	if ErrNoState.Error() != "pick at least one state" {
		t.Errorf("ErrNoState = %q", ErrNoState.Error())
	}

	if ErrNeedsScope.Error() != "needs a scope" {
		t.Errorf("ErrNeedsScope = %q", ErrNeedsScope.Error())
	}
}

func TestSummary(t *testing.T) {
	tests := []struct {
		name   string
		filter Filter
		want   string
	}{
		{
			name:   "assigned default",
			filter: Default(TabAssigned, "alice"),
			want:   "state open, draft   repos all repos   assignee @alice   reviewer any   author any   sort updated ↓",
		},
		{
			name:   "review default",
			filter: Default(TabReview, "alice"),
			want:   "state open, draft   repos all repos   assignee any   reviewer @alice   author any   sort updated ↓",
		},
		{
			name:   "assigned with cleared assignee and a search",
			filter: Filter{Tab: TabAssigned, States: []forge.State{open}, Author: "bob", Search: " fix cart "},
			want:   "state open   repos all repos   assignee any   reviewer any   author @bob   search “fix cart”   sort updated ↓",
		},
		{
			name:   "authored default",
			filter: Default(TabAuthored, "alice"),
			want:   "state open, draft   repos all repos   assignee any   reviewer any   author @alice   sort updated ↓",
		},
		{
			name:   "custom with repos and people",
			filter: Filter{Tab: TabCustom, States: []forge.State{closed, merged}, Repos: []string{"acme/shop", "acme/x"}, Reviewer: "@bob"},
			want:   "state merged, closed   repos acme/shop, acme/x   assignee any   reviewer @bob   author any   sort updated ↓",
		},
		{
			name:   "sort after the search",
			filter: Filter{Tab: TabAuthored, States: []forge.State{open}, Author: "alice", Search: "cart", Sort: SortStatusBlocked},
			want:   "state open   repos all repos   assignee any   reviewer any   author @alice   search “cart”   sort status blocked first",
		},
		{
			name:   "unknown sort",
			filter: Filter{Tab: TabAssigned, States: []forge.State{open}, Assignee: "alice", Sort: "random"},
			want:   "state open   repos all repos   assignee @alice   reviewer any   author any   sort updated ↓",
		},
		{
			name:   "no state",
			filter: Filter{Tab: TabAssigned, Assignee: "alice"},
			want:   "state none   repos all repos   assignee @alice   reviewer any   author any   sort updated ↓",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := summaryText(tt.filter.Summary()); got != tt.want {
				t.Errorf("Summary() =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func summaryText(items []SummaryItem) string {
	parts := make([]string, 0, len(items))

	for _, item := range items {
		parts = append(parts, item.Key+" "+item.Value)
	}

	return strings.Join(parts, "   ")
}

func TestSummaryItems(t *testing.T) {
	got := Default(TabAssigned, "alice").Summary()
	want := []SummaryItem{
		{Key: "state", Value: "open, draft"},
		{Key: "repos", Value: "all repos"},
		{Key: "assignee", Value: "@alice"},
		{Key: "reviewer", Value: "any"},
		{Key: "author", Value: "any"},
		{Key: "sort", Value: "updated ↓"},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Summary() = %+v, want %+v", got, want)
	}
}

func TestTabLabels(t *testing.T) {
	want := []string{"Assigned to me", "Review requested", "Authored by me", "Custom"}
	var got []string

	for _, tab := range AllTabs() {
		got = append(got, tab.Label())
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("labels = %v, want %v", got, want)
	}
}

func TestToggleStateKeepsStateOrder(t *testing.T) {
	tests := []struct {
		name   string
		states []forge.State
		toggle forge.State
		want   []forge.State
	}{
		{name: "add merged", states: []forge.State{open, draft}, toggle: merged, want: []forge.State{open, draft, merged}},
		{name: "add open before draft", states: []forge.State{closed, draft}, toggle: open, want: []forge.State{open, draft, closed}},
		{name: "remove draft", states: []forge.State{open, draft}, toggle: draft, want: []forge.State{open}},
		{name: "remove last", states: []forge.State{open}, toggle: open, want: nil},
		{name: "add to empty", states: nil, toggle: closed, want: []forge.State{closed}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := Filter{Tab: TabCustom, States: tt.states}
			f.ToggleState(tt.toggle)

			if !reflect.DeepEqual(f.States, tt.want) {
				t.Fatalf("states = %v, want %v", f.States, tt.want)
			}
		})
	}
}

func TestAllStatesReturnsCopy(t *testing.T) {
	states := AllStates()
	states[0] = closed

	if AllStates()[0] != open {
		t.Fatalf("AllStates shares its backing array")
	}
}
