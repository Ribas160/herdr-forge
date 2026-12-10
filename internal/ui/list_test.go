package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

func designPage() forge.Page {
	items := []forge.ChangeRequest{
		{
			Ref: forge.Ref{Repo: "acme/shop", Number: 412}, Title: "feat: add stock filter to product search (SHOP-1182)",
			URL: "https://gitlab.example.com/acme/shop/-/merge_requests/412", State: forge.StateOpen, Author: forge.User{Username: "alice"},
			Reviewers:    []forge.Reviewer{{User: forge.User{Username: "bob"}, State: forge.ReviewApproved, Approved: true}},
			SourceBranch: "feature/SHOP-1182-stock-filter-for-search", TargetBranch: "master", UpdatedAt: startTime.Add(-2 * time.Hour),
			Merge: forge.MergeReady, PipelineStatus: forge.PipelinePassed, ApprovalsGiven: 2, ApprovalsRequired: 2, Comments: 6,
			ThreadsResolved: 2, ThreadsResolvable: 2, Additions: 140, Deletions: 12, Files: 6,
		},
		{
			Ref: forge.Ref{Repo: "acme/cart", Number: 409}, Title: "fix: refresh cart totals after promo code removal (SHOP-877)",
			URL: "https://gitlab.example.com/acme/cart/-/merge_requests/409", State: forge.StateOpen, Author: forge.User{Username: "alice"},
			Reviewers:    []forge.Reviewer{{User: forge.User{Username: "bob"}, State: forge.ReviewPending}},
			SourceBranch: "fix/SHOP-877-promo-totals", TargetBranch: "master", UpdatedAt: startTime.Add(-25 * time.Hour), HasConflicts: true,
			Merge: forge.MergeConflicts, PipelineStatus: forge.PipelineFailed, ApprovalsRequired: 1, Comments: 11,
			ThreadsResolved: 3, ThreadsResolvable: 7, Additions: 92, Deletions: 18, Files: 4,
		},
		{
			Ref: forge.Ref{Repo: "acme/shop", Number: 405}, Title: "wip: split checkout steps into components",
			URL: "https://gitlab.example.com/acme/shop/-/merge_requests/405", State: forge.StateDraft, Author: forge.User{Username: "alice"},
			SourceBranch: "feature/checkout-steps", TargetBranch: "master", UpdatedAt: startTime.Add(-3 * time.Hour),
			Merge: forge.MergeDraft, PipelineStatus: forge.PipelineRunning, ApprovalsRequired: 1, Comments: 2,
		},
		{
			Ref: forge.Ref{Repo: "acme/shop-admin", Number: 77}, Title: "chore: bump php to 8.4",
			URL: "https://gitlab.example.com/acme/shop-admin/-/merge_requests/77", State: forge.StateOpen, Author: forge.User{Username: "carol"},
			SourceBranch: "chore/php-8.4", TargetBranch: "main", UpdatedAt: startTime.Add(-40 * time.Minute),
			Merge: forge.MergeRebase, PipelineStatus: forge.PipelinePending, ApprovalsRequired: 1, ApprovalsGiven: 1, Comments: 0,
		},
		{
			Ref: forge.Ref{Repo: "acme/docs", Number: 1203}, Title: "docs: describe the release checklist",
			URL: "https://gitlab.example.com/acme/docs/-/merge_requests/1203", State: forge.StateOpen, Author: forge.User{Username: "dave"},
			SourceBranch: "docs/release-checklist", TargetBranch: "main", UpdatedAt: startTime.Add(-50 * time.Hour),
			Merge: forge.MergeChecking, PipelineStatus: forge.PipelineNone, Comments: 1, ThreadsResolvable: 1,
		},
	}

	return forge.Page{Items: items, Total: len(items), TabCounts: map[string]int{"assigned": 5, "review": 3, "authored": 4, "custom": 3}}
}

func cappedPage() forge.Page {
	page := designPage()
	page.Total = 132
	page.Capped = true

	return page
}

func manyItemsPage(count int) forge.Page {
	items := make([]forge.ChangeRequest, 0, count)

	for i := range count {
		items = append(items, item("acme/shop", 1000-i))
	}

	return forge.Page{Items: items, Total: count}
}

func loadedHarness(t *testing.T, pages ...forge.Page) *harness {
	t.Helper()
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, pages: pages})
	h.startLoaded()

	return h
}

func requireGolden(t *testing.T, m *Model) {
	t.Helper()
	teatest.RequireEqualOutput(t, []byte(m.View().Content))
}

func TestListGolden(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("down")

	requireGolden(t, h.model)
}

func TestTabsGolden(t *testing.T) {
	for i, tab := range filter.AllTabs() {
		t.Run(string(tab), func(t *testing.T) {
			h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}})
			custom := filter.Default(filter.TabCustom, "alice")
			custom.Repos = []string{"acme/shop", "acme/cart"}
			custom.Reviewer = "bob"
			h.model.state.SetFilter(custom)
			review := filter.Default(filter.TabReview, "alice")
			review.Search = "promo code"
			h.model.state.SetFilter(review)
			h.startLoaded()

			h.deliver(h.press(tabKeys[i]))

			requireGolden(t, h.model)
		})
	}
}

func TestCappedFooterGolden(t *testing.T) {
	h := loadedHarness(t, cappedPage())

	for range len(cappedPage().Items) {
		h.press("down")
	}

	if !h.model.list.footerSelected() {
		t.Fatalf("footer not selected: %d", h.model.list.selected)
	}

	requireGolden(t, h.model)
}

func TestHelpOverlayGolden(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("?")

	requireGolden(t, h.model)
}

func TestListRowsShowDesignColumns(t *testing.T) {
	h := loadedHarness(t, designPage())
	view := viewText(h.model)

	for _, want := range []string{
		"● !412   feat: add stock filter to product search (SHOP-1182)",
		"✓ passed      2h",
		"shop · @alice · feature/SHOP-1182-stock-filter…",
		"✓ 2/2  ✎ 6       ready to merge",
		"✗ failed      1d",
		"✓ 0/1  ✎ 11         ✗ conflicts",
		"◐ !405",
		"needs rebase",
		"– no CI",
		"checking…",
		"state open, draft   repos all repos   assignee @alice   reviewer any   author any",
		"f filters   / search   R repos",
		"1 Assigned to me 5   2 Review requested 3   3 Authored by me 4   4 Custom –",
		"↑↓ move · enter open · 1-4 list · f filters · / search · R repos · o browser · y copy url · r refresh · ? help · q close",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("view misses %q:\n%s", want, view)
		}
	}
}

func TestPreviewShowsSelectedChange(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("down")
	view := viewText(h.model)

	for _, want := range []string{
		"!409  ● open",
		"fix: refresh cart totals after promo code",
		"removal (SHOP-877)",
		"acme/cart",
		"fix/SHOP-877-promo-totals → master",
		"Pipeline   ✗ failed",
		"Merge      ✗ conflicts with master",
		"Approvals  0 of 1 · waiting for @bob",
		"Threads    3 of 7 resolved",
		"Changes    +92 −18 · 4 files",
		"Updated    1 day ago",
		"enter open · o browser · y copy url",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("preview misses %q:\n%s", want, view)
		}
	}
}

func TestPreviewHiddenOnNarrowTerminal(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.send(tea.WindowSizeMsg{Width: 90, Height: 30})

	if strings.Contains(viewText(h.model), "Approvals") {
		t.Fatalf("preview shown at width 90:\n%s", viewText(h.model))
	}
}

func TestSelectionStopsAtLastRowWhenNotCapped(t *testing.T) {
	h := loadedHarness(t, designPage())

	for range 10 {
		h.press("down")
	}

	if h.model.list.selected != len(designPage().Items)-1 || h.model.list.footerSelected() {
		t.Fatalf("selected %d", h.model.list.selected)
	}
}

func TestSelectionReachesCappedFooter(t *testing.T) {
	h := loadedHarness(t, cappedPage())
	items := len(cappedPage().Items)

	for range items + 3 {
		h.press("down")
	}

	if h.model.list.selected != items || !h.model.list.footerSelected() {
		t.Fatalf("selected %d, want the footer at %d", h.model.list.selected, items)
	}

	if _, ok := h.model.list.selectedItem(); ok {
		t.Fatalf("footer selection returned an item")
	}

	if !strings.Contains(viewText(h.model), "showing 5 of 132 · o opens the full list in GitLab") {
		t.Fatalf("capped footer missing:\n%s", viewText(h.model))
	}

	h.press("up")

	if h.model.list.selected != items-1 {
		t.Fatalf("up from the footer selected %d", h.model.list.selected)
	}
}

func TestScrollKeepsSelectionVisible(t *testing.T) {
	h := loadedHarness(t, manyItemsPage(40))
	rows := h.model.visibleRows()

	for range rows {
		h.press("down")
	}

	if h.model.list.offset != 1 {
		t.Fatalf("offset %d after moving %d rows, want 1", h.model.list.offset, rows)
	}

	if !strings.Contains(viewText(h.model), fmt.Sprintf("!%d", 1000-rows)) || strings.Contains(viewText(h.model), "!1000 ") {
		t.Fatalf("view does not follow the selection:\n%s", viewText(h.model))
	}

	for range rows {
		h.press("up")
	}

	if h.model.list.offset != 0 || h.model.list.selected != 0 {
		t.Fatalf("offset %d, selected %d after moving back up", h.model.list.offset, h.model.list.selected)
	}
}

func TestScrollClampsAfterShorterReload(t *testing.T) {
	h := loadedHarness(t, manyItemsPage(40), pageOf(item("acme/shop", 1)))

	for range 39 {
		h.press("down")
	}

	h.deliver(h.press("r"))

	if h.model.list.offset != 0 || h.model.list.selected != 0 {
		t.Fatalf("offset %d, selected %d after a shorter reload", h.model.list.offset, h.model.list.selected)
	}
}

func TestTabKeysSwitchTabsAndKeepCounts(t *testing.T) {
	review := pageOf(item("acme/shop", 7), item("acme/cart", 8))
	review.TabCounts = map[string]int{"assigned": 5, "authored": 4}
	h := loadedHarness(t, designPage(), review)

	switched := h.press("2")

	if h.model.state.ActiveTab != filter.TabReview {
		t.Fatalf("active tab %s", h.model.state.ActiveTab)
	}

	if !strings.Contains(viewText(h.model), "1 Assigned to me 5   2 Review requested 3   3 Authored by me 4") {
		t.Fatalf("counts lost while the tab loads:\n%s", viewText(h.model))
	}

	h.deliver(switched)

	if !strings.Contains(viewText(h.model), "2 Review requested 2") {
		t.Fatalf("active tab count is not the page total:\n%s", viewText(h.model))
	}

	h.press("4")

	view := viewText(h.model)

	if !strings.Contains(view, "1 Assigned to me 5   2 Review requested 2   3 Authored by me 4   4 Custom –") {
		t.Fatalf("counts lost while Custom is blocked:\n%s", view)
	}
}

func TestAuthoredTabShowsAuthorField(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.deliver(h.press("3"))

	if !strings.Contains(viewText(h.model), "assignee any   reviewer any   author @alice") {
		t.Fatalf("authored summary:\n%s", viewText(h.model))
	}
}

func TestHelpOverlayOpensAndCloses(t *testing.T) {
	for _, closeKey := range []string{"?", "esc", "q"} {
		t.Run(closeKey, func(t *testing.T) {
			h := loadedHarness(t, designPage())
			h.press("?")

			if !h.model.help.open || !strings.Contains(viewText(h.model), "Repo picker") {
				t.Fatalf("help not shown:\n%s", viewText(h.model))
			}

			h.press("down")

			if h.model.list.selected != 0 {
				t.Fatalf("list moved under the help overlay")
			}

			msgs := h.press(closeKey)

			if h.model.help.open || countMsgs[tea.QuitMsg](msgs) != 0 {
				t.Fatalf("%s: help open %v, msgs %v", closeKey, h.model.help.open, msgs)
			}
		})
	}
}

func TestHelpOverlayForceQuit(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("?")

	if countMsgs[tea.QuitMsg](h.press("ctrl+c")) != 1 {
		t.Fatalf("ctrl+c did not quit from the help overlay")
	}
}

func TestShortRepo(t *testing.T) {
	tests := map[string]string{
		"acme/shop":        "shop",
		"acme/team/cart":   "team/cart",
		"standalone":       "standalone",
		"acme/shop-admin/": "shop-admin/",
	}

	for path, want := range tests {
		if got := shortRepo(path); got != want {
			t.Errorf("shortRepo(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestRelativeAge(t *testing.T) {
	tests := []struct {
		age  time.Duration
		want string
	}{
		{age: 30 * time.Second, want: "just now"},
		{age: time.Minute, want: "1 minute ago"},
		{age: 5 * time.Minute, want: "5 minutes ago"},
		{age: 3 * time.Hour, want: "3 hours ago"},
		{age: 25 * time.Hour, want: "1 day ago"},
		{age: 72 * time.Hour, want: "3 days ago"},
	}

	for _, tt := range tests {
		if got := relativeAge(tt.age); got != tt.want {
			t.Errorf("relativeAge(%v) = %q, want %q", tt.age, got, tt.want)
		}
	}
}

func TestWrapWords(t *testing.T) {
	tests := []struct {
		text  string
		width int
		want  []string
	}{
		{text: "", width: 10, want: nil},
		{text: "fix: refresh (SHOP-877)", width: 12, want: []string{"fix: refresh", "(SHOP-877)"}},
		{text: "a  b   c", width: 3, want: []string{"a b", "c"}},
		{text: "averyverylongword x", width: 5, want: []string{"averyverylongword", "x"}},
	}

	for _, tt := range tests {
		if got := wrapWords(tt.text, tt.width); fmt.Sprint(got) != fmt.Sprint(tt.want) {
			t.Errorf("wrapWords(%q, %d) = %q, want %q", tt.text, tt.width, got, tt.want)
		}
	}
}
