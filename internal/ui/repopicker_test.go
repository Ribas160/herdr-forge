package ui

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

func reposOf(paths ...string) []string {
	repos := make([]string, 0, len(paths))

	for _, path := range paths {
		repos = append(repos, path)
	}

	return repos
}

func pickerProvider() *fakeProvider {
	return &fakeProvider{
		me:    forge.User{Username: "alice"},
		pages: []forge.Page{designPage()},
		repos: map[string][]string{
			"":    reposOf("acme/cart", "acme/shop", "acme/docs"),
			"sho": reposOf("acme/shop", "acme/shop-admin"),
		},
	}
}

func pickerHarness(t *testing.T, provider *fakeProvider, selected ...string) *harness {
	t.Helper()
	h := newHarness(t, provider)

	if len(selected) > 0 {
		saved := filter.Default(filter.TabAssigned, "alice")
		saved.Repos = selected
		h.model.state.SetFilter(saved)
	}

	h.startLoaded()
	h.deliver(h.press("R"))

	if h.model.picker == nil || !h.model.picker.searched {
		t.Fatalf("R did not open the repo picker with member projects")
	}

	return h
}

func dueSearches(msgs []tea.Msg) []tea.Msg {
	return dueMsgs[repoSearchDueMsg](msgs)
}

func dueMsgs[T any](msgs []tea.Msg) []tea.Msg {
	var due []tea.Msg

	for _, msg := range msgs {
		scheduled, ok := msg.(scheduledMsg)

		if !ok {
			continue
		}

		if _, ok := scheduled.msg.(T); ok {
			due = append(due, scheduled.msg)
		}
	}

	return due
}

func (h *harness) typeText(text string) []tea.Msg {
	var msgs []tea.Msg

	for _, r := range text {
		msgs = append(msgs, h.press(string(r))...)
	}

	return msgs
}

func (h *harness) search(text string) {
	h.t.Helper()
	due := dueSearches(h.typeText(text))

	if len(due) == 0 {
		h.t.Fatalf("typing %q scheduled no search", text)
	}

	h.deliver(h.deliver(due[len(due)-1:]))
}

func pickerPaths(p *repoPicker) []string {
	var paths []string

	for _, row := range p.rows() {
		paths = append(paths, row.path)
	}

	return paths
}

func TestRepoPickerGolden(t *testing.T) {
	h := pickerHarness(t, pickerProvider(), "acme/cart")
	h.search("sho")
	h.press("down")

	requireGolden(t, h.model)
}

func TestRepoPickerShowsDesignRows(t *testing.T) {
	h := pickerHarness(t, pickerProvider(), "acme/cart")
	h.search("sho")
	h.press("down")
	view := viewText(h.model)

	for _, want := range []string{
		"Repos · Assigned to me",
		"search sho█",
		"SELECTED",
		"[x] acme/cart",
		"MATCHES FOR “sho” · your projects",
		"[ ] acme/shop ",
		"[ ] acme/shop-admin",
		"Nothing selected = all repos",
		"enter done   esc cancel",
		"type search · ↑↓ move · space toggle · enter done · esc cancel",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("view lacks %q:\n%s", want, view)
		}
	}

	if path := h.model.picker.cursorPath(); path != "acme/shop" {
		t.Fatalf("cursor on %q, want acme/shop", path)
	}
}

func TestRepoPickerOpensWithMemberProjects(t *testing.T) {
	h := newHarness(t, pickerProvider())
	h.startLoaded()

	msgs := h.press("R")

	if !strings.Contains(viewText(h.model), "YOUR PROJECTS") || !strings.Contains(viewText(h.model), "searching…") {
		t.Fatalf("picker does not show the pending member search:\n%s", viewText(h.model))
	}

	h.deliver(msgs)

	if !reflect.DeepEqual(h.provider.searches, []string{""}) {
		t.Fatalf("searches = %q, want one blank search", h.provider.searches)
	}

	if got := pickerPaths(h.model.picker); !reflect.DeepEqual(got, []string{"acme/cart", "acme/shop", "acme/docs"}) {
		t.Fatalf("rows = %v", got)
	}

	view := viewText(h.model)

	if strings.Contains(view, "SELECTED") || strings.Contains(view, "searching…") {
		t.Fatalf("empty selection shows a SELECTED section or a spinner:\n%s", view)
	}
}

func TestRepoPickerDebouncesSearch(t *testing.T) {
	h := pickerHarness(t, pickerProvider())

	msgs := h.typeText("sho")

	if len(msgs) != 3 || len(dueSearches(msgs)) != 3 {
		t.Fatalf("typing sent %v, want three scheduled searches", msgs)
	}

	for _, msg := range msgs {
		if after := msg.(scheduledMsg).after; after != pickerSearchDelay {
			t.Fatalf("search scheduled after %v, want %v", after, pickerSearchDelay)
		}
	}

	due := dueSearches(msgs)

	if sent := h.deliver(due[:2]); len(sent) != 0 || len(h.provider.searches) != 1 {
		t.Fatalf("superseded debounce ticks searched: %q", h.provider.searches)
	}

	h.deliver(h.deliver(due[2:]))

	if msgs := h.press("backspace"); len(msgs) != 1 {
		t.Fatalf("backspace scheduled %d searches, want 1", len(msgs))
	}

	h.pressAll("backspace", "backspace")

	if msgs := h.press("backspace"); len(msgs) != 0 {
		t.Fatalf("backspace on an empty query scheduled a search")
	}

	if !reflect.DeepEqual(h.provider.searches, []string{"", "sho"}) {
		t.Fatalf("searches = %q, want the blank and the final text", h.provider.searches)
	}

	if got := pickerPaths(h.model.picker); !reflect.DeepEqual(got, []string{"acme/shop", "acme/shop-admin"}) {
		t.Fatalf("rows = %v", got)
	}
}

func TestRepoPickerTogglePinsSelection(t *testing.T) {
	h := pickerHarness(t, pickerProvider())

	h.pressAll("down", "space")

	if got := pickerPaths(h.model.picker); !reflect.DeepEqual(got, []string{"acme/shop", "acme/cart", "acme/docs"}) {
		t.Fatalf("rows after selecting shop = %v", got)
	}

	if h.model.picker.cursor != 0 {
		t.Fatalf("cursor = %d, want it to follow acme/shop to the top", h.model.picker.cursor)
	}

	h.pressAll("down", "space")

	if !reflect.DeepEqual(h.model.picker.selected, []string{"acme/shop", "acme/cart"}) || h.model.picker.cursorPath() != "acme/cart" {
		t.Fatalf("selected = %v, cursor on %q", h.model.picker.selected, h.model.picker.cursorPath())
	}

	h.pressAll("up", "space")

	if got := pickerPaths(h.model.picker); !reflect.DeepEqual(got, []string{"acme/cart", "acme/shop", "acme/docs"}) {
		t.Fatalf("rows after unselecting shop = %v", got)
	}

	if h.model.picker.cursorPath() != "acme/shop" {
		t.Fatalf("cursor on %q, want acme/shop back in the matches", h.model.picker.cursorPath())
	}
}

func TestRepoPickerUnselectedRepoOutsideMatchesDisappears(t *testing.T) {
	h := pickerHarness(t, pickerProvider(), "acme/legacy")

	h.press("space")

	if len(h.model.picker.selected) != 0 || h.model.picker.cursor != 0 {
		t.Fatalf("selected = %v, cursor %d", h.model.picker.selected, h.model.picker.cursor)
	}

	if got := pickerPaths(h.model.picker); !reflect.DeepEqual(got, []string{"acme/cart", "acme/shop", "acme/docs"}) {
		t.Fatalf("rows = %v", got)
	}
}

func TestRepoPickerCapsSelection(t *testing.T) {
	selected := make([]string, 0, filter.MaxRepos)

	for i := range filter.MaxRepos {
		selected = append(selected, fmt.Sprintf("acme/r%02d", i))
	}

	h := pickerHarness(t, pickerProvider(), selected...)

	for range filter.MaxRepos {
		h.press("down")
	}

	if h.model.picker.cursorPath() != "acme/cart" {
		t.Fatalf("cursor on %q, want the first match", h.model.picker.cursorPath())
	}

	h.press("space")

	if len(h.model.picker.selected) != filter.MaxRepos {
		t.Fatalf("selected %d repos, want the cap of %d", len(h.model.picker.selected), filter.MaxRepos)
	}

	view := viewText(h.model)

	if !strings.Contains(view, "A filter holds at most 50 repos · unselect one first") || !strings.Contains(view, "[ ] acme/cart") {
		t.Fatalf("cap reason or cursor row missing:\n%s", view)
	}

	h.press("up")

	if strings.Contains(viewText(h.model), "holds at most") {
		t.Fatalf("cap reason kept after the next key")
	}

	h.pressAll("space", "space")

	if len(h.model.picker.selected) != filter.MaxRepos || h.model.picker.selected[filter.MaxRepos-1] != "acme/cart" {
		t.Fatalf("unselecting one did not free a slot: %v", h.model.picker.selected[filter.MaxRepos-2:])
	}
}

func TestRepoPickerScrollKeepsCursorVisible(t *testing.T) {
	provider := pickerProvider()
	paths := make([]string, 0, 30)

	for i := range 30 {
		paths = append(paths, fmt.Sprintf("acme/p%02d", i))
	}

	provider.repos[""] = reposOf(paths...)
	h := newHarness(t, provider)
	h.send(tea.WindowSizeMsg{Width: 140, Height: 20})
	h.startLoaded()
	h.deliver(h.press("R"))

	for range 20 {
		h.press("down")
	}

	view := viewText(h.model)

	if !strings.Contains(view, "acme/p20") || strings.Contains(view, "acme/p00") || strings.Contains(view, "YOUR PROJECTS") {
		t.Fatalf("window does not follow the cursor:\n%s", view)
	}

	for range 20 {
		h.press("up")
	}

	if view := viewText(h.model); !strings.Contains(view, "YOUR PROJECTS") || !strings.Contains(view, "acme/p00") {
		t.Fatalf("scrolling back up hides the section header:\n%s", view)
	}
}

func TestRepoPickerCancelKeepsFilter(t *testing.T) {
	h := pickerHarness(t, pickerProvider(), "acme/cart")
	before := h.model.activeFilter()
	queries := len(h.provider.queries)
	h.pressAll("down", "space")

	msgs := h.press("esc")

	if h.model.picker != nil || len(msgs) != 0 {
		t.Fatalf("esc did not close the picker quietly")
	}

	if !reflect.DeepEqual(h.model.activeFilter(), before) || len(h.saver.saved) != 0 || len(h.provider.queries) != queries {
		t.Fatalf("cancel changed, saved or refetched the filter")
	}
}

func TestRepoPickerDoneAppliesToList(t *testing.T) {
	h := pickerHarness(t, pickerProvider())
	h.pressAll("down", "space", "down", "space")

	msgs := h.press("enter")

	if h.model.picker != nil {
		t.Fatalf("enter left the picker open")
	}

	want := []string{"acme/shop", "acme/cart"}

	if len(h.saver.saved) != 1 || !reflect.DeepEqual(h.saver.saved[0].Filter(filter.TabAssigned, "alice").Repos, want) {
		t.Fatalf("saved %+v, want repos %v", h.saver.saved, want)
	}

	if query := h.provider.queries[len(h.provider.queries)-1]; !reflect.DeepEqual(query.Repos, want) {
		t.Fatalf("refetch repos = %v, want %v", query.Repos, want)
	}

	h.deliver(msgs)

	if !h.model.list.loaded || !strings.Contains(viewText(h.model), "repos acme/shop, acme/cart") {
		t.Fatalf("list not reloaded with the picked repos:\n%s", viewText(h.model))
	}
}

func TestRepoPickerDoneClearsSelection(t *testing.T) {
	h := pickerHarness(t, pickerProvider(), "acme/cart")
	h.press("space")

	h.press("enter")

	if repos := h.model.activeFilter().Repos; repos != nil {
		t.Fatalf("repos = %#v, want nil (all repos)", repos)
	}

	if len(h.saver.saved) != 1 {
		t.Fatalf("cleared selection not saved")
	}
}

func TestRepoPickerDoneUnchangedKeepsList(t *testing.T) {
	h := pickerHarness(t, pickerProvider(), "acme/cart")
	queries := len(h.provider.queries)

	msgs := h.press("enter")

	if h.model.picker != nil || len(msgs) != 0 || len(h.saver.saved) != 0 || len(h.provider.queries) != queries || !h.model.list.loaded {
		t.Fatalf("unchanged selection saved or refetched")
	}
}

func TestRepoPickerFromFormEditsDraft(t *testing.T) {
	h := newHarness(t, pickerProvider())
	h.startLoaded()
	h.press("f")
	h.deliver(h.press("R"))

	if h.model.picker == nil || !h.model.picker.forForm || h.model.form == nil {
		t.Fatalf("R in the form did not open the picker over it")
	}

	h.pressAll("down", "space")
	h.press("enter")

	if h.model.picker != nil || h.model.form == nil {
		t.Fatalf("done did not return to the form")
	}

	if !reflect.DeepEqual(h.model.form.draft.Repos, []string{"acme/shop"}) || h.model.activeFilter().Repos != nil {
		t.Fatalf("draft repos = %v, active repos = %v", h.model.form.draft.Repos, h.model.activeFilter().Repos)
	}

	if len(h.saver.saved) != 0 || !strings.Contains(viewText(h.model), "Repos     acme/shop") {
		t.Fatalf("picker saved before the form was applied, or the form lacks the repo:\n%s", viewText(h.model))
	}

	h.press("enter")

	if len(h.saver.saved) != 1 || !reflect.DeepEqual(h.model.activeFilter().Repos, []string{"acme/shop"}) {
		t.Fatalf("form apply did not persist the picked repos")
	}
}

func TestRepoPickerFromFormCancelKeepsDraft(t *testing.T) {
	h := newHarness(t, pickerProvider())
	h.startLoaded()
	h.press("f")
	h.press("right")
	h.press("space")
	h.deliver(h.press("R"))
	h.pressAll("down", "space")

	h.press("esc")

	if h.model.picker != nil || h.model.form == nil {
		t.Fatalf("esc did not return to the form")
	}

	if h.model.form.draft.Repos != nil || !reflect.DeepEqual(h.model.form.draft.States, []forge.State{forge.StateOpen}) {
		t.Fatalf("cancel changed the draft: %+v", h.model.form.draft)
	}
}

func TestRepoPickerDropsStaleSearch(t *testing.T) {
	h := pickerHarness(t, pickerProvider())
	stale := h.deliver(dueSearches(h.typeText("s")))

	if len(stale) != 1 || len(h.provider.searches) != 2 {
		t.Fatalf("search for s not sent: %v", stale)
	}

	h.press("h")

	if h.provider.searchCtx[1].Err() == nil {
		t.Fatalf("typing did not cancel the in-flight search")
	}

	h.deliver(stale)

	if h.model.picker.matchesFor != "" || !strings.Contains(viewText(h.model), "searching…") {
		t.Fatalf("stale response for s applied: matches for %q", h.model.picker.matchesFor)
	}
}

func TestRepoPickerDropsSearchAfterClose(t *testing.T) {
	h := newHarness(t, pickerProvider())
	h.startLoaded()
	pending := h.press("R")

	h.press("esc")
	h.deliver(pending)

	if h.model.picker != nil {
		t.Fatalf("late search reopened the picker")
	}

	if h.provider.searchCtx[0].Err() == nil {
		t.Fatalf("closing the picker did not cancel its search")
	}

	h.deliver(dueSearches([]tea.Msg{scheduledMsg{msg: repoSearchDueMsg{seq: 1}}}))

	if len(h.provider.searches) != 1 {
		t.Fatalf("debounce tick after close searched: %q", h.provider.searches)
	}
}

func TestRepoPickerNoMatches(t *testing.T) {
	h := pickerHarness(t, pickerProvider())

	h.search("zzz")

	if !strings.Contains(viewText(h.model), "No projects match “zzz”") {
		t.Fatalf("empty result not reported:\n%s", viewText(h.model))
	}
}

func TestRepoPickerSearchError(t *testing.T) {
	h := pickerHarness(t, pickerProvider(), "acme/cart")
	h.provider.reposErr = errors.New("connection refused")

	h.search("sho")

	view := viewText(h.model)

	if !strings.Contains(view, "Search failed: connection refused") || !strings.Contains(view, "[x] acme/cart") {
		t.Fatalf("search error not shown beside the selection:\n%s", view)
	}
}

func TestRepoPickerPartialSearchShowsStatus(t *testing.T) {
	h := pickerHarness(t, pickerProvider())
	h.provider.reposErr = forge.PartialError{Messages: []string{"some projects hidden"}}

	h.search("sho")

	view := viewText(h.model)

	if !strings.Contains(view, "[ ] acme/shop-admin") || !strings.Contains(view, "some projects hidden") {
		t.Fatalf("partial search lost data or the status:\n%s", view)
	}
}

func TestRepoPickerKeysAreTyped(t *testing.T) {
	h := pickerHarness(t, pickerProvider())
	queries := len(h.provider.queries)

	msgs := h.typeText("qrjR2?f")
	h.press("backspace")

	if countMsgs[tea.QuitMsg](msgs) != 0 || h.model.picker == nil || h.model.help.open || h.model.form != nil {
		t.Fatalf("list keys acted while the picker was open")
	}

	if h.model.picker.query != "qrjR2?" || h.model.state.ActiveTab != filter.TabAssigned || len(h.provider.queries) != queries {
		t.Fatalf("query = %q, tab %s", h.model.picker.query, h.model.state.ActiveTab)
	}

	if countMsgs[tea.QuitMsg](h.press("ctrl+c")) != 1 {
		t.Fatalf("ctrl+c did not quit from the picker")
	}
}

func TestRepoPickerNeedsCurrentUser(t *testing.T) {
	h := newHarness(t, pickerProvider())

	h.press("R")

	if h.model.picker != nil || len(h.provider.searches) != 0 {
		t.Fatalf("picker opened before the current user is known")
	}
}
