package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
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
			SourceBranch: "feature/SHOP-1182-stock-filter-for-search", TargetBranch: "master", UpdatedAt: startTime.Add(-2 * time.Hour), CreatedAt: startTime.Add(-4 * day),
			Merge: forge.MergeReady, PipelineStatus: forge.PipelinePassed, ApprovalsGiven: 2, ApprovalsRequired: 2, Comments: 6,
			ThreadsResolved: 2, ThreadsResolvable: 2, Additions: 140, Deletions: 12, Files: 6,
		},
		{
			Ref: forge.Ref{Repo: "acme/cart", Number: 409}, Title: "fix: refresh cart totals after promo code removal (SHOP-877)",
			URL: "https://gitlab.example.com/acme/cart/-/merge_requests/409", State: forge.StateOpen, Author: forge.User{Username: "alice"},
			Reviewers:    []forge.Reviewer{{User: forge.User{Username: "bob"}, State: forge.ReviewPending}},
			SourceBranch: "fix/SHOP-877-promo-totals", TargetBranch: "master", UpdatedAt: startTime.Add(-25 * time.Hour), CreatedAt: startTime.Add(-50 * time.Hour), HasConflicts: true,
			Merge: forge.MergeConflicts, PipelineStatus: forge.PipelineFailed, ApprovalsRequired: 1, Comments: 11,
			ThreadsResolved: 3, ThreadsResolvable: 7, Additions: 92, Deletions: 18, Files: 4,
		},
		{
			Ref: forge.Ref{Repo: "acme/shop", Number: 405}, Title: "wip: split checkout steps into components",
			URL: "https://gitlab.example.com/acme/shop/-/merge_requests/405", State: forge.StateDraft, Author: forge.User{Username: "alice"},
			SourceBranch: "feature/checkout-steps", TargetBranch: "master", UpdatedAt: startTime.Add(-27 * time.Hour), CreatedAt: startTime.Add(-15 * day),
			Merge: forge.MergeDraft, PipelineStatus: forge.PipelineRunning, ApprovalsRequired: 1, Comments: 2,
		},
		{
			Ref: forge.Ref{Repo: "acme/shop-admin", Number: 77}, Title: "chore: bump php to 8.4",
			URL: "https://gitlab.example.com/acme/shop-admin/-/merge_requests/77", State: forge.StateOpen, Author: forge.User{Username: "carol"},
			SourceBranch: "chore/php-8.4", TargetBranch: "main", UpdatedAt: startTime.Add(-40 * time.Hour), CreatedAt: startTime.Add(-6 * day),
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
		"↑↓ move · enter open · 1-4 list · f filters · / search · s sort · R repos · o browser · y copy url · r refresh · ? help · q close",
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

func sortedHarness(t *testing.T, sort filter.Sort, pages ...forge.Page) *harness {
	t.Helper()
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, pages: pages})
	assigned := filter.Default(filter.TabAssigned, "alice")
	assigned.Sort = sort
	h.model.state.SetFilter(assigned)
	h.startLoaded()

	return h
}

func listNumbers(m *Model) []int {
	numbers := make([]int, 0, len(m.list.page.Items))

	for _, item := range m.list.page.Items {
		numbers = append(numbers, item.Ref.Number)
	}

	return numbers
}

func olderMR() forge.ChangeRequest {
	older := item("acme/billing", 88)
	older.UpdatedAt = startTime.Add(-30 * day)
	older.CreatedAt = startTime.Add(-60 * day)

	return older
}

func designPageWithOlderMR(without int, sort filter.Sort) forge.Page {
	page := designPage()
	page.Items = slices.DeleteFunc(page.Items, func(c forge.ChangeRequest) bool {
		return c.Ref.Number == without
	})
	page.Items = filter.Arrange(append(page.Items, olderMR()), sort)
	page.Total = len(page.Items)

	return page
}

func requireNumbers(t *testing.T, m *Model, want ...int) {
	t.Helper()

	if got := listNumbers(m); !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
}

func requireSelected(t *testing.T, m *Model, number int) {
	t.Helper()

	if selected, ok := m.list.selectedItem(); !ok || selected.Ref.Number != number {
		t.Fatalf("selected %+v (ok %v), want !%d", selected.Ref, ok, number)
	}
}

func TestNewestSortGolden(t *testing.T) {
	h := sortedHarness(t, filter.SortCreatedDesc, designPage())

	if got := h.provider.queries[0].Order; got != forge.OrderCreatedDesc {
		t.Fatalf("query order %q", got)
	}

	requireNumbers(t, h.model, 409, 412, 77, 405, 1203)
	requireView(t, h.model, "sort created ↓", "✗ failed      2d", "✓ passed      4d", "– no CI        –", "Created    2 days ago", "Updated    1 day ago")
	requireGolden(t, h.model)
}

func TestCappedFooterStatusGolden(t *testing.T) {
	h := sortedHarness(t, filter.SortStatusBlocked, cappedPage())

	for range len(cappedPage().Items) {
		h.press("down")
	}

	requireNumbers(t, h.model, 409, 77, 1203, 412, 405)
	requireView(t, h.model, "showing 5 of 132 · sorted within the 5 loaded · o opens the full list in GitLab")
	requireGolden(t, h.model)
}

func TestCappedFooterNoteOnlyForLocalSorts(t *testing.T) {
	for _, sort := range filter.AllSorts() {
		t.Run(string(sort), func(t *testing.T) {
			h := sortedHarness(t, sort, cappedPage())
			shown := strings.Contains(viewText(h.model), "sorted within the 5 loaded · ")

			if shown != sort.Local() {
				t.Fatalf("note shown %v, local %v:\n%s", shown, sort.Local(), viewText(h.model))
			}
		})
	}
}

func TestLongSummaryGolden(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}})
	assigned := filter.Default(filter.TabAssigned, "alice")
	assigned.Repos = []string{"acme/shop", "acme/cart", "acme/shop-admin", "acme/docs", "acme/billing"}
	assigned.Search = "promo code totals after removal"
	assigned.Sort = filter.SortStatusBlocked
	h.model.state.SetFilter(assigned)
	h.startLoaded()

	summary := strings.Split(viewText(h.model), "\n")[2]

	if lipgloss.Width(summary) > 140 || strings.Contains(summary, "f filters") || !strings.HasSuffix(summary, "   sort status blocked first") {
		t.Fatalf("summary line %q", summary)
	}

	if !strings.Contains(summary, ellipsis) {
		t.Fatalf("summary not cut: %q", summary)
	}

	requireGolden(t, h.model)
}

func TestSummaryStopsAtOneCellPerValueInSmallPanes(t *testing.T) {
	floor := "state …   repos …   assignee …   reviewer …   author …   sort updated ↓"

	for _, width := range []int{80, 60, 40} {
		h := loadedHarness(t, designPage())
		h.send(tea.WindowSizeMsg{Width: width, Height: 16})
		summary := strings.Split(viewText(h.model), "\n")[2]

		if lipgloss.Width(summary) > max(width, lipgloss.Width(floor)) || !strings.HasSuffix(summary, "   sort updated ↓") {
			t.Fatalf("summary at %d columns: %q", width, summary)
		}

		if width < lipgloss.Width(floor) && summary != floor {
			t.Fatalf("summary at %d columns: %q, want the floor %q", width, summary, floor)
		}
	}
}

func TestFitSummary(t *testing.T) {
	items := []filter.SummaryItem{
		{Key: "state", Value: "open"},
		{Key: "repos", Value: "acme/shop, acme/cart"},
		{Key: "search", Value: "“promo”"},
		{Key: "sort", Value: "updated ↓"},
	}
	full := summaryWidth(items)

	cases := []struct {
		name  string
		width int
		want  []string
	}{
		{name: "fits", width: full, want: []string{"open", "acme/shop, acme/cart", "“promo”", "updated ↓"}},
		{name: "longest cut first", width: full - 5, want: []string{"open", "acme/shop, acm…", "“promo”", "updated ↓"}},
		{name: "longest values level out", width: full - 14, want: []string{"open", "acme/…", "“promo”", "updated ↓"}},
		{name: "then both cut", width: full - 16, want: []string{"open", "acme…", "“prom…", "updated ↓"}},
		{name: "sort never cut", width: 10, want: []string{"…", "…", "…", "updated ↓"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fitted := fitSummary(items, tc.width)
			values := make([]string, 0, len(fitted))

			for _, item := range fitted {
				values = append(values, item.Value)
			}

			if !slices.Equal(values, tc.want) {
				t.Fatalf("values %q, want %q", values, tc.want)
			}

			if items[1].Value != "acme/shop, acme/cart" {
				t.Fatalf("input mutated: %q", items[1].Value)
			}
		})
	}
}

func TestAgeColumnShowsDashForZeroDate(t *testing.T) {
	h := loadedHarness(t, pageOf(item("acme/shop", 1)))

	requireView(t, h.model, "– no CI        –", "Created    –", "Updated    –")
}

func TestPreviewBoldsTheDateTheAgeColumnShows(t *testing.T) {
	for _, sort := range filter.AllSorts() {
		t.Run(string(sort), func(t *testing.T) {
			h := sortedHarness(t, sort, designPage())
			item, _ := h.model.list.selectedItem()
			want := map[string]lipgloss.Style{
				"Merge":   h.model.styles.dim,
				"Created": h.model.styles.subtext,
				"Updated": h.model.styles.text.Bold(true),
			}

			if sort.ShowsCreated() {
				want["Created"], want["Updated"] = want["Updated"], want["Created"]
			}

			for _, field := range h.model.previewFields(item) {
				style, ok := want[field.name]

				if !ok {
					continue
				}

				if field.label.Render(field.name) != style.Render(field.name) {
					t.Fatalf("%s label %q, want %q", field.name, field.label.Render(field.name), style.Render(field.name))
				}

				if field.name != "Merge" && field.value != style.Render(ansi.Strip(field.value)) {
					t.Fatalf("%s value %q, want the label's style", field.name, field.value)
				}
			}
		})
	}
}

func TestLocalSortKeepsSelectionWithoutRequest(t *testing.T) {
	h := loadedHarness(t, designPage())
	requireNumbers(t, h.model, 412, 409, 405, 77, 1203)
	h.press("down")
	h.press("down")
	requireSelected(t, h.model, 405)

	if msgs := runCmd(h.model.applySort(filter.SortStatusBlocked)); len(msgs) != 0 || len(h.provider.queries) != 1 {
		t.Fatalf("local sort sent %d queries, msgs %v", len(h.provider.queries), msgs)
	}

	requireNumbers(t, h.model, 409, 77, 1203, 412, 405)
	requireSelected(t, h.model, 405)

	runCmd(h.model.applySort(filter.SortRepoAZ))
	requireNumbers(t, h.model, 409, 1203, 412, 405, 77)
	requireSelected(t, h.model, 405)

	if len(h.provider.queries) != 1 {
		t.Fatalf("repo sort sent a request: %d queries", len(h.provider.queries))
	}
}

func TestStatusBackToRecentlyUpdatedRestoresOrderWithoutRequest(t *testing.T) {
	h := sortedHarness(t, filter.SortStatusBlocked, designPage())
	requireNumbers(t, h.model, 409, 77, 1203, 412, 405)

	runCmd(h.model.applySort(filter.SortUpdatedDesc))

	requireNumbers(t, h.model, 412, 409, 405, 77, 1203)

	if len(h.provider.queries) != 1 || h.model.list.reordering {
		t.Fatalf("queries %d, reordering %v", len(h.provider.queries), h.model.list.reordering)
	}
}

func TestOrderChangeRefetchesAndKeepsRows(t *testing.T) {
	newest := designPageWithOlderMR(405, filter.SortCreatedDesc)
	h := loadedHarness(t, designPage(), newest)
	h.press("down")
	h.press("down")
	requireSelected(t, h.model, 405)

	msgs := runCmd(h.model.applySort(filter.SortCreatedDesc))

	if len(h.provider.queries) != 2 || h.provider.queries[1].Order != forge.OrderCreatedDesc {
		t.Fatalf("queries %+v", h.provider.queries)
	}

	if !h.model.list.loaded || !h.model.list.reordering {
		t.Fatalf("loaded %v, reordering %v while the new order loads", h.model.list.loaded, h.model.list.reordering)
	}

	requireNumbers(t, h.model, 409, 412, 77, 405, 1203)
	requireSelected(t, h.model, 405)
	requireView(t, h.model, "loading…", "sort created ↓", "wip: split checkout steps")

	h.deliver(msgs)

	requireNumbers(t, h.model, 409, 412, 77, 88, 1203)
	requireSelected(t, h.model, 88)

	if h.model.list.reordering || strings.Contains(viewText(h.model), "loading…") {
		t.Fatalf("still loading after the response:\n%s", viewText(h.model))
	}
}

func TestOrderChangeCancelsInFlightRefresh(t *testing.T) {
	h := loadedHarness(t, designPage())
	refresh := h.press("r")
	sorted := runCmd(h.model.applySort(filter.SortCreatedAsc))

	if h.provider.listContext[1].Err() == nil {
		t.Fatalf("refresh with the old order not cancelled")
	}

	h.deliver(refresh)

	if !h.model.list.reordering {
		t.Fatalf("stale refresh ended the reorder")
	}

	h.deliver(sorted)

	if h.model.list.reordering {
		t.Fatalf("reorder not finished by its own response")
	}
}

func TestResponseFollowsSortCurrentAtArrival(t *testing.T) {
	h := loadedHarness(t, designPage(), designPageWithOlderMR(77, filter.SortUpdatedDesc))
	refresh := h.press("r")
	runCmd(h.model.applySort(filter.SortRepoAZ))
	requireNumbers(t, h.model, 409, 1203, 412, 405, 77)
	h.deliver(refresh)

	requireNumbers(t, h.model, 88, 409, 1203, 412, 405)
}

func TestFailedReorderShowsRefreshFailure(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.provider.listErr = forge.ErrNetwork
	h.deliver(runCmd(h.model.applySort(filter.SortCreatedDesc)))

	if h.model.list.reordering || h.model.list.refreshErr == nil {
		t.Fatalf("reordering %v, refreshErr %v", h.model.list.reordering, h.model.list.refreshErr)
	}

	requireView(t, h.model, "refresh failed", "sort created ↓")
}

func TestLocalSortsQueryRecentlyUpdated(t *testing.T) {
	for _, sort := range []filter.Sort{filter.SortRepoAZ, filter.SortRepoZA, filter.SortStatusBlocked, filter.SortStatusReady} {
		t.Run(string(sort), func(t *testing.T) {
			h := sortedHarness(t, sort, designPage())
			h.deliver(h.press("r"))

			for _, query := range h.provider.queries {
				if query.Order != forge.OrderUpdatedDesc {
					t.Fatalf("query order %q", query.Order)
				}
			}
		})
	}
}

func TestApplySortSavesTheFilter(t *testing.T) {
	h := loadedHarness(t, designPage())
	runCmd(h.model.applySort(filter.SortStatusBlocked))

	if len(h.saver.saved) == 0 {
		t.Fatalf("sort not saved")
	}

	saved := h.saver.saved[len(h.saver.saved)-1].Filter(filter.TabAssigned, "alice")

	if saved.Sort != filter.SortStatusBlocked {
		t.Fatalf("saved sort %q", saved.Sort)
	}

	if !strings.Contains(viewText(h.model), "1 Assigned to me*") {
		t.Fatalf("tab not marked modified:\n%s", viewText(h.model))
	}
}
