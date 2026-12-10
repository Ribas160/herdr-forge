package ui

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

func usersProvider() *fakeProvider {
	return &fakeProvider{
		me:    forge.User{Username: "alice"},
		pages: []forge.Page{designPage()},
		users: map[string][]forge.User{
			"bo":    {{Username: "bob", Name: "Bob Stone"}, {Username: "bobby", Name: "Bobby Lane"}},
			"carol": {{Username: "carol", Name: "Carol Diaz"}},
			"bo b":  {{Username: "bob", Name: "Bob Stone"}},
		},
	}
}

func userPickerHarness(t *testing.T, provider *fakeProvider, saved filter.Filter, role forge.Role) *harness {
	t.Helper()
	h := newHarness(t, provider)
	h.model.state.SetFilter(saved)
	h.model.state.ActiveTab = saved.Tab
	h.startLoaded()
	h.openUserPicker(role)

	return h
}

func (h *harness) openUserPicker(role forge.Role) {
	h.t.Helper()
	h.press("f")

	for range 2 + slices.Index(filter.PeopleRoles(), role) {
		h.press("down")
	}

	if msgs := h.press("space"); len(msgs) != 0 {
		h.t.Fatalf("opening the user picker sent %v", msgs)
	}

	if h.model.userPicker == nil || h.model.userPicker.role != role {
		h.t.Fatalf("space on the %s row did not open the user picker", role)
	}
}

func (h *harness) searchUsers(text string) {
	h.t.Helper()
	due := dueMsgs[userSearchDueMsg](h.typeText(text))

	if len(due) == 0 {
		h.t.Fatalf("typing %q scheduled no user search", text)
	}

	h.deliver(h.deliver(due[len(due)-1:]))
}

func userRowNames(p *userPicker) []string {
	var names []string

	for _, row := range p.rows() {
		names = append(names, filter.PersonText(row.username))
	}

	return names
}

func customFilter(reviewer string) filter.Filter {
	custom := filter.Default(filter.TabCustom, "alice")
	custom.Repos = []string{"acme/shop"}
	custom.Reviewer = reviewer

	return custom
}

func TestUserPickerGolden(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), filter.Default(filter.TabAssigned, "alice"), forge.RoleAssignee)

	requireGolden(t, h.model)
}

func TestUserPickerResultsGolden(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter("carol"), forge.RoleReviewer)
	h.searchUsers("bo")
	h.press("down")

	requireGolden(t, h.model)
}

func TestUserPickerShowsDesignRows(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter("carol"), forge.RoleReviewer)
	h.searchUsers("bo")
	h.press("down")

	requireView(t, h.model,
		"Reviewer · Custom",
		"search bo█",
		"( ) any",
		"( ) @alice · you",
		"(•) @carol",
		"MATCHES FOR “bo”",
		"( ) @bob · Bob Stone",
		"( ) @bobby · Bobby Lane",
		"Type a name or username · any = no filter",
		"enter pick   esc cancel",
		"type search · ↑↓ move · enter pick · esc cancel",
	)

	if got := h.model.userPicker.picked(); got != "bob" {
		t.Fatalf("cursor on %q, want bob", got)
	}
}

func TestUserPickerPinnedRows(t *testing.T) {
	tests := []struct {
		name       string
		current    string
		wantRows   []string
		wantCursor string
	}{
		{name: "no filter", current: "", wantRows: []string{"any", "@alice"}, wantCursor: ""},
		{name: "the viewer", current: "alice", wantRows: []string{"any", "@alice"}, wantCursor: "alice"},
		{name: "someone else", current: "carol", wantRows: []string{"any", "@alice", "@carol"}, wantCursor: "carol"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := userPickerHarness(t, usersProvider(), customFilter(tt.current), forge.RoleReviewer)

			if got := userRowNames(h.model.userPicker); !reflect.DeepEqual(got, tt.wantRows) {
				t.Fatalf("rows = %v, want %v", got, tt.wantRows)
			}

			if got := h.model.userPicker.picked(); got != tt.wantCursor {
				t.Fatalf("cursor on %q, want %q", got, tt.wantCursor)
			}

			view := viewText(h.model)

			if strings.Contains(view, "MATCHES FOR") || len(h.provider.userQueries) != 0 {
				t.Fatalf("blank picker searched or shows a matches section:\n%s", view)
			}
		})
	}
}

func TestUserPickerDebouncesSearch(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter(""), forge.RoleReviewer)

	msgs := h.typeText("bo")
	due := dueMsgs[userSearchDueMsg](msgs)

	if len(msgs) != 2 || len(due) != 2 {
		t.Fatalf("typing sent %v, want two scheduled searches", msgs)
	}

	for _, msg := range msgs {
		if after := msg.(scheduledMsg).after; after != pickerSearchDelay {
			t.Fatalf("search scheduled after %v, want %v", after, pickerSearchDelay)
		}
	}

	requireView(t, h.model, "MATCHES FOR “bo”", "searching…")

	if sent := h.deliver(due[:1]); len(sent) != 0 || len(h.provider.userQueries) != 0 {
		t.Fatalf("superseded debounce tick searched: %q", h.provider.userQueries)
	}

	h.deliver(h.deliver(due[1:]))

	if !reflect.DeepEqual(h.provider.userQueries, []string{"bo"}) {
		t.Fatalf("searches = %q, want only the final text", h.provider.userQueries)
	}

	if got := userRowNames(h.model.userPicker); !reflect.DeepEqual(got, []string{"any", "@alice", "@bob", "@bobby"}) {
		t.Fatalf("rows = %v", got)
	}

	if strings.Contains(viewText(h.model), "searching…") {
		t.Fatalf("spinner kept after the results:\n%s", viewText(h.model))
	}
}

func TestUserPickerSearchKeepsSpacesAndTrims(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter(""), forge.RoleReviewer)

	h.searchUsers(" bo b ")

	if !reflect.DeepEqual(h.provider.userQueries, []string{"bo b"}) || h.model.userPicker.query != " bo b " {
		t.Fatalf("searches = %q, query %q", h.provider.userQueries, h.model.userPicker.query)
	}

	requireView(t, h.model, "MATCHES FOR “bo b”", "@bob · Bob Stone")
}

func TestUserPickerBlankQueryClearsMatches(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter(""), forge.RoleReviewer)
	h.searchUsers("bo")
	h.pressAll("down", "down", "down")

	msgs := h.pressAll("backspace", "backspace")

	if len(dueMsgs[userSearchDueMsg](msgs)) != 1 {
		t.Fatalf("backspaces scheduled %v, want one search for b", msgs)
	}

	if got := userRowNames(h.model.userPicker); !reflect.DeepEqual(got, []string{"any", "@alice"}) {
		t.Fatalf("rows = %v, want only the pinned rows", got)
	}

	if h.model.userPicker.cursor != 1 || strings.Contains(viewText(h.model), "MATCHES FOR") {
		t.Fatalf("cursor %d or matches section left:\n%s", h.model.userPicker.cursor, viewText(h.model))
	}

	if msgs := h.press("space"); len(msgs) != 0 {
		t.Fatalf("a blank query scheduled a search")
	}

	h.deliver(dueMsgs[userSearchDueMsg](msgs))

	if !reflect.DeepEqual(h.provider.userQueries, []string{"bo"}) {
		t.Fatalf("searches = %q, want no search after clearing", h.provider.userQueries)
	}
}

func TestUserPickerDropsStaleSearch(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter(""), forge.RoleReviewer)
	stale := h.deliver(dueMsgs[userSearchDueMsg](h.typeText("b")))

	if len(stale) != 1 || len(h.provider.userQueries) != 1 {
		t.Fatalf("search for b not sent: %v", stale)
	}

	h.press("o")

	if h.provider.userCtx[0].Err() == nil {
		t.Fatalf("typing did not cancel the in-flight search")
	}

	h.deliver(stale)

	if h.model.userPicker.matchesFor != "" || !strings.Contains(viewText(h.model), "searching…") {
		t.Fatalf("stale response for b applied: matches for %q", h.model.userPicker.matchesFor)
	}
}

func TestUserPickerDropsSearchAfterClose(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter(""), forge.RoleReviewer)
	due := dueMsgs[userSearchDueMsg](h.typeText("bo"))
	pending := h.deliver(due[1:])

	h.press("esc")
	h.deliver(pending)
	h.deliver(due)

	if h.model.userPicker != nil || h.model.form == nil {
		t.Fatalf("late search reopened the picker or closed the form")
	}

	if h.provider.userCtx[0].Err() == nil {
		t.Fatalf("closing the picker did not cancel its search")
	}

	if len(h.provider.userQueries) != 1 {
		t.Fatalf("debounce tick after close searched: %q", h.provider.userQueries)
	}
}

func TestUserPickerPickReturnsToForm(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter(""), forge.RoleReviewer)
	h.searchUsers("bo")
	h.pressAll("down", "down")

	msgs := h.press("enter")

	if h.model.userPicker != nil || h.model.form == nil || len(msgs) != 0 {
		t.Fatalf("enter did not return to the form quietly")
	}

	if h.model.form.draft.Reviewer != "bob" || h.model.activeFilter().Reviewer != "" || len(h.saver.saved) != 0 {
		t.Fatalf("draft reviewer %q, active %q, saved %d", h.model.form.draft.Reviewer, h.model.activeFilter().Reviewer, len(h.saver.saved))
	}

	requireView(t, h.model, "▸ Reviewer  @bob")
	h.press("enter")

	if query := h.provider.queries[len(h.provider.queries)-1]; query.Reviewer != "bob" || len(h.saver.saved) != 1 {
		t.Fatalf("apply sent %+v, saved %d", query, len(h.saver.saved))
	}
}

func TestUserPickerPickYou(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter("carol"), forge.RoleReviewer)
	h.pressAll("up", "enter")

	if h.model.form.draft.Reviewer != "alice" {
		t.Fatalf("draft reviewer = %q, want alice", h.model.form.draft.Reviewer)
	}
}

func TestUserPickerAnyClearsPerson(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter("carol"), forge.RoleReviewer)
	h.searchUsers("carol")
	h.pressAll("up", "up", "up", "up", "enter")

	if h.model.form.draft.Reviewer != "" {
		t.Fatalf("draft reviewer = %q, want cleared", h.model.form.draft.Reviewer)
	}

	requireView(t, h.model, "▸ Reviewer  any")
}

func TestUserPickerCancelKeepsDraft(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter("carol"), forge.RoleReviewer)
	h.searchUsers("bo")
	h.pressAll("down", "down")

	msgs := h.press("esc")

	if h.model.userPicker != nil || h.model.form == nil || len(msgs) != 0 {
		t.Fatalf("esc did not return to the form quietly")
	}

	if !reflect.DeepEqual(h.model.form.draft, customFilter("carol")) {
		t.Fatalf("cancel changed the draft: %+v", h.model.form.draft)
	}
}

func TestUserPickerNoMatches(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter(""), forge.RoleReviewer)

	h.searchUsers("zzz")

	requireView(t, h.model, "MATCHES FOR “zzz”", "No users match “zzz”", "( ) @alice · you")
}

func TestUserPickerSearchError(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter("carol"), forge.RoleReviewer)
	h.provider.usersErr = errors.New("connection refused")

	h.searchUsers("bo")

	requireView(t, h.model, "Search failed: connection refused", "(•) @carol")

	if strings.Contains(viewText(h.model), "No users match") {
		t.Fatalf("error also reported as no matches:\n%s", viewText(h.model))
	}
}

func TestUserPickerPartialSearchShowsStatus(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter(""), forge.RoleReviewer)
	h.provider.usersErr = forge.PartialError{Messages: []string{"some users hidden"}}

	h.searchUsers("bo")

	requireView(t, h.model, "@bobby · Bobby Lane", "some users hidden")
}

func TestUserPickerResultsKeepCursorOnPerson(t *testing.T) {
	provider := usersProvider()
	provider.users["bob"] = []forge.User{{Username: "bobcat"}, {Username: "bobby"}}
	h := userPickerHarness(t, provider, customFilter(""), forge.RoleReviewer)
	h.searchUsers("bo")
	h.pressAll("down", "down", "down")

	h.searchUsers("b")

	if got := h.model.userPicker.picked(); got != "bobby" {
		t.Fatalf("cursor on %q, want it to follow bobby", got)
	}

	h.press("backspace")
	h.searchUsers("zz")

	if got := h.model.userPicker.cursor; got != 1 {
		t.Fatalf("cursor = %d, want clamped to the last pinned row", got)
	}
}

func TestUserPickerKeysAreTyped(t *testing.T) {
	h := userPickerHarness(t, usersProvider(), customFilter(""), forge.RoleReviewer)
	queries := len(h.provider.queries)

	msgs := h.typeText("qrjR2?f ")
	h.press("backspace")

	if countMsgs[tea.QuitMsg](msgs) != 0 || h.model.userPicker == nil || h.model.picker != nil || h.model.help.open {
		t.Fatalf("other keys acted while the user picker was open")
	}

	if h.model.userPicker.query != "qrjR2?f" || h.model.state.ActiveTab != filter.TabCustom || len(h.provider.queries) != queries {
		t.Fatalf("query = %q, tab %s", h.model.userPicker.query, h.model.state.ActiveTab)
	}

	if countMsgs[tea.QuitMsg](h.press("ctrl+c")) != 1 {
		t.Fatalf("ctrl+c did not quit from the user picker")
	}
}

func TestUserPickerFitsSmallPane(t *testing.T) {
	provider := usersProvider()
	many := make([]forge.User, 0, 20)

	for i := range 20 {
		many = append(many, forge.User{Username: fmt.Sprintf("bob%02d", i), Name: "Bob Number " + strings.Repeat("x", 60)})
	}

	provider.users["bo"] = many
	h := userPickerHarness(t, provider, customFilter("carol"), forge.RoleReviewer)
	h.send(tea.WindowSizeMsg{Width: 60, Height: 16})
	requireFrameFits(t, h.model)

	h.searchUsers("bo")

	for range 12 {
		h.press("down")
	}

	view := viewText(h.model)

	if !strings.Contains(view, "@bob09") || strings.Contains(view, "( ) any") || strings.Contains(view, "@bob05") {
		t.Fatalf("window does not follow the cursor:\n%s", view)
	}

	requireFrameFits(t, h.model)

	for range 20 {
		h.press("up")
	}

	requireView(t, h.model, "( ) any", "enter pick")
	requireFrameFits(t, h.model)
}
