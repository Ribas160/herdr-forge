package ui

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/store"
)

func formHarness(t *testing.T) *harness {
	t.Helper()
	h := loadedHarness(t, designPage())
	h.press("f")

	if h.model.form == nil {
		t.Fatalf("f did not open the filter form")
	}

	return h
}

func (h *harness) pressAll(keys ...string) []tea.Msg {
	var msgs []tea.Msg

	for _, k := range keys {
		msgs = append(msgs, h.press(k)...)
	}

	return msgs
}

func TestFilterFormGolden(t *testing.T) {
	h := formHarness(t)

	requireGolden(t, h.model)
}

func TestFilterFormSearchGolden(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}})
	custom := filter.Default(filter.TabCustom, "alice")
	custom.Repos = []string{"acme/shop"}
	custom.Author = "bob"
	h.model.state.SetFilter(custom)
	h.model.state.ActiveTab = filter.TabCustom
	h.startLoaded()
	h.press("f")

	for range 5 {
		h.press("down")
	}

	h.pressAll("p", "r", "o", "m", "o", "space", "c", "o", "d", "e")

	requireGolden(t, h.model)
}

func TestFilterFormNoStateGolden(t *testing.T) {
	h := formHarness(t)
	h.pressAll("space", "right", "space")

	requireGolden(t, h.model)
}

func TestFilterFormShowsDesignRows(t *testing.T) {
	h := formHarness(t)
	view := viewText(h.model)

	for _, want := range []string{
		"Filters · Assigned to me",
		"▸ State     [x] Open  [x] Draft  [ ] Merged  [ ] Closed",
		"  Repos     all repos                                 R pick",
		"  Assignee  @alice",
		"  Reviewer  any",
		"  Author    any",
		"  Search    none",
		"enter apply   esc cancel   ctrl+r reset",
		"↑↓ field · ←→ state · space toggle · enter apply · R pick repos · ctrl+r reset · esc cancel",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("view lacks %q:\n%s", want, view)
		}
	}

	if strings.Contains(view, "Pick at least one state") {
		t.Fatalf("validation error shown with states selected")
	}
}

func TestFilterFormToggleStates(t *testing.T) {
	h := formHarness(t)

	h.pressAll("space", "right", "right", "space", "right", "right", "space")

	want := []forge.State{forge.StateDraft, forge.StateMerged, forge.StateClosed}

	if !reflect.DeepEqual(h.model.form.draft.States, want) {
		t.Fatalf("states = %v, want %v", h.model.form.draft.States, want)
	}

	if h.model.form.option != len(filter.AllStates())-1 {
		t.Fatalf("option cursor = %d, want clamped to the last state", h.model.form.option)
	}
}

func TestFilterFormToggleOnlyOnStateRow(t *testing.T) {
	h := formHarness(t)
	h.pressAll("down", "space", "left")

	if !reflect.DeepEqual(h.model.form.draft.States, []forge.State{forge.StateOpen, forge.StateDraft}) {
		t.Fatalf("space on the repos row changed states: %v", h.model.form.draft.States)
	}
}

func TestFilterFormApplyBlockedWithoutState(t *testing.T) {
	h := formHarness(t)
	queries := len(h.provider.queries)
	h.pressAll("space", "right", "space")

	msgs := h.press("enter")

	if h.model.form == nil || len(msgs) != 0 {
		t.Fatalf("apply without a state closed the form or sent %d messages", len(msgs))
	}

	if len(h.saver.saved) != 0 || len(h.provider.queries) != queries {
		t.Fatalf("blocked apply saved %d states, sent %d queries", len(h.saver.saved), len(h.provider.queries)-queries)
	}

	if !strings.Contains(viewText(h.model), "            Pick at least one state") {
		t.Fatalf("validation error missing:\n%s", viewText(h.model))
	}
}

func TestFilterFormResetRestoresTabDefaults(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}})
	saved := filter.Default(filter.TabAssigned, "alice")
	saved.States = []forge.State{forge.StateMerged}
	saved.Repos = []string{"acme/shop"}
	saved.Reviewer = "bob"
	saved.Assignee = ""
	saved.Author = "carol"
	saved.Search = "cart"
	h.model.state.SetFilter(saved)
	h.startLoaded()
	h.press("f")

	h.press("ctrl+r")

	if !reflect.DeepEqual(h.model.form.draft, filter.Default(filter.TabAssigned, "alice")) {
		t.Fatalf("reset draft = %+v", h.model.form.draft)
	}

	if !reflect.DeepEqual(h.model.activeFilter(), saved) {
		t.Fatalf("reset changed the active filter before apply: %+v", h.model.activeFilter())
	}

	requireView(t, h.model, "1 Assigned to me* 5")
	h.press("enter")

	if h.model.activeFilter().DiffersFromPreset("alice") {
		t.Fatalf("applied reset differs from the preset: %+v", h.model.activeFilter())
	}

	requireView(t, h.model, "1 Assigned to me 5")
}

func TestFilterFormCancelKeepsPreviousFilter(t *testing.T) {
	h := formHarness(t)
	before := h.model.activeFilter()
	queries := len(h.provider.queries)
	h.pressAll("right", "right", "space", "down", "down", "space", "up", "enter")

	msgs := h.press("esc")

	if h.model.form != nil || len(msgs) != 0 {
		t.Fatalf("esc did not close the form quietly")
	}

	if !reflect.DeepEqual(h.model.activeFilter(), before) {
		t.Fatalf("cancel changed the filter: %+v, want %+v", h.model.activeFilter(), before)
	}

	if len(h.saver.saved) != 0 || len(h.provider.queries) != queries || !h.model.list.loaded {
		t.Fatalf("cancel saved or refetched")
	}

	h.press("f")

	if !reflect.DeepEqual(h.model.form.draft, before) {
		t.Fatalf("reopened form shows the cancelled draft: %+v", h.model.form.draft)
	}
}

func TestFilterFormApplyPersistsAndRefetches(t *testing.T) {
	h := formHarness(t)
	h.provider.users = usersProvider().users
	h.pressAll("right", "right", "space", "down", "down", "down", "space")
	h.searchUsers("bo")
	h.pressAll("down", "down", "enter")

	msgs := h.press("enter")

	if h.model.form != nil {
		t.Fatalf("apply left the form open")
	}

	want := filter.Default(filter.TabAssigned, "alice")
	want.States = []forge.State{forge.StateOpen, forge.StateDraft, forge.StateMerged}
	want.Reviewer = "bob"

	if len(h.saver.saved) != 1 || !reflect.DeepEqual(h.saver.saved[0].Filter(filter.TabAssigned, "alice"), want) {
		t.Fatalf("saved states %+v, want filter %+v", h.saver.saved, want)
	}

	query := h.provider.queries[len(h.provider.queries)-1]
	wantGroups := []forge.StateGroup{{State: forge.StateOpen, Draft: forge.DraftAny}, {State: forge.StateMerged, Draft: forge.DraftAny}}

	if !reflect.DeepEqual(query.Groups, wantGroups) || query.Reviewer != "bob" || query.Assignee != "alice" {
		t.Fatalf("refetch query %+v", query)
	}

	if h.model.list.loaded {
		t.Fatalf("list kept the rows of the previous filter")
	}

	h.deliver(msgs)

	if !h.model.list.loaded {
		t.Fatalf("list not reloaded after apply")
	}
}

func TestFilterFormVisitsEveryRow(t *testing.T) {
	h := formHarness(t)
	want := []formRowKind{rowStates, rowRepos, rowPerson, rowPerson, rowPerson, rowSearch}
	var got []formRowKind

	for range want {
		got = append(got, h.model.form.focused().kind)
		h.press("down")
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}

	if row := h.model.form.focused(); row.kind != rowSearch {
		t.Fatalf("down past the last row moved to %+v", row)
	}
}

func TestFilterFormPicksEveryPersonOnEveryTab(t *testing.T) {
	for i, tab := range filter.AllTabs() {
		for _, role := range filter.PeopleRoles() {
			t.Run(string(tab)+"/"+string(role), func(t *testing.T) {
				h := newHarness(t, usersProvider())
				h.startLoaded()
				h.deliver(h.press(tabKeys[i]))
				h.openUserPicker(role)
				requireView(t, h.model, formRowLabel(formRow{kind: rowPerson, role: role})+" · "+tab.Label())

				h.pressAll("up", "up", "up", "enter")

				if got := h.model.form.draft.Person(role); got != "" {
					t.Fatalf("%s = %q after picking any, want cleared", role, got)
				}

				h.press("space")
				h.searchUsers("carol")
				h.pressAll("down", "down", "enter")
				h.press("enter")

				saved := h.model.activeFilter()

				if saved.Person(role) != "carol" {
					t.Fatalf("saved %s = %q, want carol", role, saved.Person(role))
				}

				query := h.provider.queries[len(h.provider.queries)-1]

				if query.Root != rootOf(saved) || query.RootIsViewer != (saved.Person(query.Root) == "alice") {
					t.Fatalf("query root %q viewer %v for %+v", query.Root, query.RootIsViewer, saved)
				}
			})
		}
	}
}

func rootOf(f filter.Filter) forge.Role {
	for _, role := range filter.PeopleRoles() {
		if f.Person(role) != "" {
			return role
		}
	}

	return ""
}

func TestFilterFormClearingPresetPersonBlocksWithoutScope(t *testing.T) {
	h := formHarness(t)
	queries := len(h.provider.queries)
	h.pressAll("down", "down", "space", "up", "enter")

	if !strings.Contains(viewText(h.model), "▸ Assignee  any") {
		t.Fatalf("cleared assignee not shown as any:\n%s", viewText(h.model))
	}

	h.press("enter")

	if !errors.Is(h.model.list.blocked, filter.ErrNeedsScope) || len(h.provider.queries) != queries {
		t.Fatalf("blocked %v, queries sent %d", h.model.list.blocked, len(h.provider.queries)-queries)
	}

	requireView(t, h.model, "Needs a scope", "1 Assigned to me* –", "assignee any   reviewer any   author any")
}

func TestFilterFormSearchField(t *testing.T) {
	h := formHarness(t)

	for range 5 {
		h.press("down")
	}

	h.pressAll("space", "f", "i", "x", "space", "R", "q", "space")

	if got := h.model.form.draft.Search; got != " fix Rq " {
		t.Fatalf("search draft = %q", got)
	}

	if !strings.Contains(viewText(h.model), "▸ Search     fix Rq █") {
		t.Fatalf("search field not shown with a cursor:\n%s", viewText(h.model))
	}

	h.press("enter")

	if got := h.model.activeFilter().Search; got != "fix Rq" {
		t.Fatalf("saved search = %q, want trimmed", got)
	}

	if query := h.provider.queries[len(h.provider.queries)-1]; query.Search != "fix Rq" || query.Assignee != "alice" || !query.RootIsViewer {
		t.Fatalf("query %+v", query)
	}

	requireView(t, h.model, "search “fix Rq”", "1 Assigned to me*")
}

func TestFilterFormSearchShowsQuotedValueWhenNotFocused(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}})
	saved := filter.Default(filter.TabAssigned, "alice")
	saved.Search = "cart"
	h.model.state.SetFilter(saved)
	h.startLoaded()
	h.press("f")

	requireView(t, h.model, "  Search    “cart”")
}

func TestFilterFormSearchIsCapped(t *testing.T) {
	h := formHarness(t)

	for range 5 {
		h.press("down")
	}

	for range filter.MaxSearchRunes + 10 {
		h.press("é")
	}

	if got := utf8.RuneCountInString(h.model.form.draft.Search); got != filter.MaxSearchRunes {
		t.Fatalf("search holds %d runes, want %d", got, filter.MaxSearchRunes)
	}

	requireFrameFits(t, h.model)
}

func TestFilterFormPersonGolden(t *testing.T) {
	h := formHarness(t)
	h.pressAll("down", "down", "down")

	requireGolden(t, h.model)
}

func TestFilterFormPersonRowShowsPickKey(t *testing.T) {
	h := formHarness(t)
	h.pressAll("down", "down")

	requireView(t, h.model,
		"▸ Assignee  @alice                                    space pick",
		"  Reviewer  any",
		"↑↓ field · ←→ state · space pick person · enter apply · R pick repos · ctrl+r reset · esc cancel",
	)

	h.press("down")

	if view := viewText(h.model); strings.Contains(view, "@alice                                    space pick") ||
		!strings.Contains(view, "▸ Reviewer  any") {
		t.Fatalf("pick key not moved to the focused row:\n%s", view)
	}
}

func TestFilterFormPersonRowIgnoresTyping(t *testing.T) {
	h := newHarness(t, usersProvider())
	h.model.state.SetFilter(customFilter("carol"))
	h.model.state.ActiveTab = filter.TabCustom
	h.startLoaded()
	h.press("f")
	h.pressAll("down", "down", "down")

	msgs := h.pressAll("q", "r", "j", "@", "b", "backspace", "left")

	if countMsgs[tea.QuitMsg](msgs) != 0 || h.model.form == nil || h.model.userPicker != nil || len(msgs) != 0 {
		t.Fatalf("typing on a person row quit, closed the form or opened the picker")
	}

	if !reflect.DeepEqual(h.model.form.draft, customFilter("carol")) {
		t.Fatalf("typing changed the draft: %+v", h.model.form.draft)
	}

	h.deliver(h.press("R"))

	if h.model.picker == nil || !h.model.picker.forForm {
		t.Fatalf("R on a person row did not open the repo picker")
	}
}

func TestFilterFormKeysDoNotReachList(t *testing.T) {
	h := formHarness(t)
	queries := len(h.provider.queries)

	msgs := h.pressAll("q", "r", "2", "?")

	if countMsgs[tea.QuitMsg](msgs) != 0 || h.model.form == nil || h.model.help.open {
		t.Fatalf("list keys acted while the form was open")
	}

	if h.model.state.ActiveTab != filter.TabAssigned || len(h.provider.queries) != queries {
		t.Fatalf("form keys switched tab or refetched")
	}

	if countMsgs[tea.QuitMsg](h.press("ctrl+c")) != 1 {
		t.Fatalf("ctrl+c did not quit from the form")
	}
}

func TestFilterFormApplyCustomWithoutScopeBlocksList(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}})
	custom := filter.Default(filter.TabCustom, "alice")
	custom.Reviewer = "bob"
	h.model.state.SetFilter(custom)
	h.model.state.ActiveTab = filter.TabCustom
	h.startLoaded()
	queries := len(h.provider.queries)
	h.press("f")
	h.pressAll("down", "down", "down", "space", "up", "up", "enter")

	h.press("enter")

	if h.model.form != nil || len(h.provider.queries) != queries {
		t.Fatalf("apply did not close the form or sent a query without scope")
	}

	if h.model.list.blocked != filter.ErrNeedsScope {
		t.Fatalf("list blocked = %v, want Custom needs a scope", h.model.list.blocked)
	}
}

func TestFilterFormNeedsCurrentUser(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}})

	h.press("f")

	if h.model.form != nil {
		t.Fatalf("form opened before the current user is known")
	}
}

func TestLegacyStateGetsViewerOnPresetTabs(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}}
	h := newHarness(t, provider)
	h.model.state = store.State{
		ActiveTab: filter.TabReview,
		Filters: []filter.Filter{
			{Tab: filter.TabReview, States: []forge.State{forge.StateOpen}, Reviewer: "old-me"},
		},
	}
	h.startLoaded()

	query := provider.queries[len(provider.queries)-1]

	if query.Reviewer != "alice" || !query.RootIsViewer {
		t.Fatalf("legacy review filter query %+v, want the viewer as reviewer", query)
	}

	requireView(t, h.model, "2 Review requested* 5")
}
