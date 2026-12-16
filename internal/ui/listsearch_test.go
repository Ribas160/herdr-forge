package ui

import (
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

func searchHarness(t *testing.T) *harness {
	t.Helper()
	h := loadedHarness(t, designPage())
	h.press("/")

	if h.model.search == nil {
		t.Fatalf("/ did not open the search box")
	}

	return h
}

func dueListSearches(t *testing.T, msgs []tea.Msg) []listSearchDueMsg {
	t.Helper()
	var due []listSearchDueMsg

	for _, msg := range msgs {
		scheduled, ok := msg.(scheduledMsg)

		if !ok {
			continue
		}

		if scheduled.after != listSearchDelay {
			t.Fatalf("search scheduled after %v, want %v", scheduled.after, listSearchDelay)
		}

		due = append(due, scheduled.msg.(listSearchDueMsg))
	}

	return due
}

func TestSearchBoxGolden(t *testing.T) {
	h := searchHarness(t)
	h.pressAll("f", "i", "x", "space", "c", "a", "r", "t")

	requireView(t, h.model, "search fix cart█", "type search title and description · enter done · esc clear")
	requireGolden(t, h.model)
}

func TestSearchAppliesAfterPause(t *testing.T) {
	h := searchHarness(t)
	queries := len(h.provider.queries)
	var due []listSearchDueMsg

	for _, k := range []string{"c", "a", "r", "t"} {
		due = append(due, dueListSearches(t, h.press(k))...)
	}

	if len(due) != 4 || len(h.provider.queries) != queries {
		t.Fatalf("scheduled %d searches, sent %d queries while typing", len(due), len(h.provider.queries)-queries)
	}

	for _, stale := range due[:3] {
		h.send(stale)
	}

	if len(h.provider.queries) != queries {
		t.Fatalf("a stale pause applied the search")
	}

	h.deliver(h.send(due[3]))

	if len(h.provider.queries) != queries+1 || h.provider.queries[queries].Search != "cart" {
		t.Fatalf("queries after the pause: %+v", h.provider.queries[queries:])
	}

	if h.model.search == nil || h.model.activeFilter().Search != "cart" || len(h.saver.saved) != 1 {
		t.Fatalf("pause closed the box or did not save: box %v, filter %+v", h.model.search, h.model.activeFilter())
	}

	requireView(t, h.model, "search cart█", "1 Assigned to me* 5")
}

func TestSearchEnterAppliesAtOnceAndCloses(t *testing.T) {
	h := searchHarness(t)
	queries := len(h.provider.queries)
	due := dueListSearches(t, h.pressAll("c", "a", "r", "t", "space"))

	h.deliver(h.press("enter"))

	if h.model.search != nil {
		t.Fatalf("enter left the search box open")
	}

	if len(h.provider.queries) != queries+1 || h.provider.queries[queries].Search != "cart" {
		t.Fatalf("enter sent %+v", h.provider.queries[queries:])
	}

	h.send(due[len(due)-1])

	if len(h.provider.queries) != queries+1 {
		t.Fatalf("a pause after enter searched again")
	}

	requireView(t, h.model, "assignee @alice   reviewer any   author any   search “cart”   sort updated ↓")
}

func TestSearchEnterWithoutChangeKeepsList(t *testing.T) {
	h := searchHarness(t)
	queries := len(h.provider.queries)

	h.press("enter")

	if h.model.search != nil || len(h.provider.queries) != queries || !h.model.list.loaded || len(h.saver.saved) != 0 {
		t.Fatalf("enter on an unchanged search reloaded or saved")
	}
}

func TestSearchEscClearsAndCloses(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}}
	h := newHarness(t, provider)
	saved := filter.Default(filter.TabAssigned, "alice")
	saved.Search = "cart"
	h.model.state.SetFilter(saved)
	h.startLoaded()
	h.press("/")

	requireView(t, h.model, "search cart█")
	h.press("x")
	queries := len(provider.queries)

	h.deliver(h.press("esc"))

	if h.model.search != nil || h.model.activeFilter().Search != "" {
		t.Fatalf("esc kept the box %v or the search %q", h.model.search, h.model.activeFilter().Search)
	}

	if len(provider.queries) != queries+1 || provider.queries[queries].Search != "" {
		t.Fatalf("esc sent %+v", provider.queries[queries:])
	}

	requireView(t, h.model, "1 Assigned to me 5")
}

func TestSearchEscWithoutSearchKeepsList(t *testing.T) {
	h := searchHarness(t)
	queries := len(h.provider.queries)

	h.press("esc")

	if h.model.search != nil || len(h.provider.queries) != queries || len(h.saver.saved) != 0 {
		t.Fatalf("esc on an empty search reloaded or saved")
	}
}

func TestSearchBoxSwallowsListKeys(t *testing.T) {
	h := searchHarness(t)

	msgs := h.pressAll("q", "2", "f", "R", "?", "/", "r")

	if countMsgs[tea.QuitMsg](msgs) != 0 || h.model.form != nil || h.model.picker != nil || h.model.help.open {
		t.Fatalf("list keys acted while the search box was open")
	}

	if h.model.state.ActiveTab != filter.TabAssigned || h.model.search.text != "q2fR?/r" {
		t.Fatalf("tab %q, search text %q", h.model.state.ActiveTab, h.model.search.text)
	}

	if countMsgs[tea.QuitMsg](h.press("ctrl+c")) != 1 {
		t.Fatalf("ctrl+c did not quit from the search box")
	}
}

func TestSearchBoxIsCapped(t *testing.T) {
	h := searchHarness(t)

	for range filter.MaxSearchRunes + 5 {
		h.press("x")
	}

	if got := len(h.model.search.text); got != filter.MaxSearchRunes {
		t.Fatalf("search box holds %d runes, want %d", got, filter.MaxSearchRunes)
	}

	requireFrameFits(t, h.model)
}

func TestSearchNeedsCurrentUser(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}})

	h.press("/")

	if h.model.search != nil {
		t.Fatalf("search box opened before the current user is known")
	}
}

func TestSearchIsKeptPerTabAndCounted(t *testing.T) {
	h := searchHarness(t)
	h.pressAll("c", "a", "r", "t")
	h.deliver(h.press("enter"))

	h.deliver(h.press("2"))
	query := h.provider.queries[len(h.provider.queries)-1]

	if query.Search != "" {
		t.Fatalf("review tab inherited the search: %+v", query)
	}

	var assignedCount forge.Query

	for _, count := range query.Counts {
		if count.Tab == string(filter.TabAssigned) {
			assignedCount = count.Query
		}
	}

	want := forge.Query{
		Groups:       []forge.StateGroup{{State: forge.StateOpen, Draft: forge.DraftAny}},
		Root:         forge.RoleAssignee,
		RootIsViewer: true,
		Assignee:     "alice",
		Search:       "cart",
		Order:        forge.OrderUpdatedDesc,
	}

	if !reflect.DeepEqual(assignedCount, want) {
		t.Fatalf("assigned count query = %+v, want %+v", assignedCount, want)
	}

	h.deliver(h.press("1"))

	if got := h.provider.queries[len(h.provider.queries)-1].Search; got != "cart" {
		t.Fatalf("assigned tab lost its search: %q", got)
	}
}

func TestSearchEmptyStateMentionsSearch(t *testing.T) {
	h := loadedHarness(t, designPage(), forge.Page{Items: []forge.ChangeRequest{}})
	h.press("/")
	h.pressAll("c", "a", "r", "t")
	h.deliver(h.press("enter"))

	requireView(t, h.model, "Nothing in Assigned to me is open or draft in all repos and matches “cart”.")
}
