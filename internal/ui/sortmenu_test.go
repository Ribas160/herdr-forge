package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

func (h *harness) pickSort(downs int) []tea.Msg {
	h.t.Helper()
	h.press("s")

	for range downs {
		h.press("down")
	}

	return h.press("enter")
}

func lastSavedSort(t *testing.T, h *harness) filter.Sort {
	t.Helper()

	if len(h.saver.saved) == 0 {
		t.Fatal("nothing saved")
	}

	return h.saver.saved[len(h.saver.saved)-1].Filter(filter.TabAssigned, "alice").Sort
}

func TestSortMenuGolden(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("s")
	h.press("down")
	h.press("right")

	requireView(t, h.model,
		"Sort · Assigned to me",
		"  ● Updated     newest first",
		"▸ ○ Created   ‹ oldest first ›",
		"    ○ Repo        A–Z",
		"loaded rows",
		"    ○ Status      blocked first",
		"↑↓ field · ←→ direction · enter apply · esc cancel",
	)
	requireGolden(t, h.model)
}

func TestSortMenuFooterHints(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("s")

	if got := plainHints(h.model.hints()...); got != "↑↓ field · ←→ direction · enter apply · esc cancel" {
		t.Fatalf("footer hints %q", got)
	}
}

func TestSortMenuCursorStartsOnTheCurrentField(t *testing.T) {
	for _, sort := range filter.AllSorts() {
		t.Run(string(sort), func(t *testing.T) {
			h := sortedHarness(t, sort, designPage())
			h.press("s")

			want := make([]filter.Sort, 0, len(filter.AllSortFields()))

			for _, field := range filter.AllSortFields() {
				want = append(want, field.First())
			}

			cursor := slices.Index(filter.AllSortFields(), sort.Field())
			want[cursor] = sort

			if h.model.sortMenu == nil || h.model.sortMenu.cursor != cursor || !slices.Equal(h.model.sortMenu.sorts, want) {
				t.Fatalf("menu %+v, want cursor %d with %v", h.model.sortMenu, cursor, want)
			}

			requireView(t, h.model, "▸ ● "+sort.Field().Label(), "‹ "+sort.DirectionLabel()+" ›")
		})
	}
}

func TestSortMenuCursorStaysInBounds(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("s")
	h.press("up")

	if h.model.sortMenu.cursor != 0 {
		t.Fatalf("cursor %d after up on the first row", h.model.sortMenu.cursor)
	}

	for range len(filter.AllSortFields()) + 2 {
		h.press("j")
	}

	if h.model.sortMenu.cursor != len(filter.AllSortFields())-1 {
		t.Fatalf("cursor %d after moving past the last row", h.model.sortMenu.cursor)
	}
}

func TestSortMenuFlipsOnlyTheCursorRow(t *testing.T) {
	for _, flip := range []string{"left", "right", "h", "l"} {
		t.Run(flip, func(t *testing.T) {
			h := loadedHarness(t, designPage())
			h.press("s")
			h.press(flip)
			h.pressTimes("down", 2)
			h.press(flip)
			h.pressTimes("up", 2)

			want := []filter.Sort{filter.SortUpdatedAsc, filter.SortCreatedDesc, filter.SortRepoZA, filter.SortStatusBlocked}

			if !slices.Equal(h.model.sortMenu.sorts, want) {
				t.Fatalf("rows %v, want %v", h.model.sortMenu.sorts, want)
			}

			requireView(t, h.model, "▸ ● Updated   ‹ oldest first ›", "    ○ Repo        Z–A")

			if len(h.saver.saved) != 0 || len(h.provider.queries) != 1 {
				t.Fatalf("flipping saved %d times, sent %d queries", len(h.saver.saved), len(h.provider.queries))
			}
		})
	}
}

func TestSortMenuForgetsFlipsOnEsc(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("s")
	h.press("right")
	h.press("down")
	h.press("right")
	h.press("esc")
	h.press("s")

	want := []filter.Sort{filter.SortUpdatedDesc, filter.SortCreatedDesc, filter.SortRepoAZ, filter.SortStatusBlocked}

	if h.model.sortMenu.cursor != 0 || !slices.Equal(h.model.sortMenu.sorts, want) {
		t.Fatalf("reopened menu %+v, want cursor 0 with %v", h.model.sortMenu, want)
	}

	if len(h.saver.saved) != 0 || len(h.provider.queries) != 1 {
		t.Fatalf("esc saved %d times, sent %d queries", len(h.saver.saved), len(h.provider.queries))
	}
}

func TestSortMenuNewestRefetchesAndKeepsRows(t *testing.T) {
	newest := designPageWithOlderMR(1203, filter.SortCreatedDesc)
	h := loadedHarness(t, designPage(), newest)
	h.press("down")
	h.press("down")
	requireSelected(t, h.model, 405)

	msgs := h.pickSort(1)

	if h.model.sortMenu != nil {
		t.Fatal("menu still open after enter")
	}

	if len(h.provider.queries) != 2 || h.provider.queries[1].Order != forge.OrderCreatedDesc {
		t.Fatalf("queries %+v", h.provider.queries)
	}

	if !h.model.list.loaded || !h.model.list.reordering {
		t.Fatalf("rows dropped while the new order loads: loaded %v, reordering %v", h.model.list.loaded, h.model.list.reordering)
	}

	requireNumbers(t, h.model, 409, 412, 77, 405, 1203)
	requireSelected(t, h.model, 405)
	requireView(t, h.model, "loading…", "sort created ↓")

	h.deliver(msgs)

	requireNumbers(t, h.model, 409, 412, 77, 405, 88)
	requireSelected(t, h.model, 405)

	if got := lastSavedSort(t, h); got != filter.SortCreatedDesc {
		t.Fatalf("saved sort %q", got)
	}
}

func TestSortMenuFlippedCreatedRefetchesOldestFirst(t *testing.T) {
	oldest := designPageWithOlderMR(1203, filter.SortCreatedAsc)
	h := loadedHarness(t, designPage(), oldest)
	h.press("s")
	h.press("down")
	h.press("right")
	msgs := h.press("enter")

	if len(h.provider.queries) != 2 || h.provider.queries[1].Order != forge.OrderCreatedAsc {
		t.Fatalf("queries %+v", h.provider.queries)
	}

	requireView(t, h.model, "loading…", "sort created ↑")
	h.deliver(msgs)

	want := make([]int, 0, len(oldest.Items))

	for _, item := range oldest.Items {
		want = append(want, item.Ref.Number)
	}

	requireNumbers(t, h.model, want...)

	if got := lastSavedSort(t, h); got != filter.SortCreatedAsc {
		t.Fatalf("saved sort %q", got)
	}
}

func TestSortMenuLocalSortsReorderWithoutRequest(t *testing.T) {
	cases := []struct {
		name  string
		downs int
		flip  bool
		sort  filter.Sort
		label string
		order []int
	}{
		{"repo A–Z", 2, false, filter.SortRepoAZ, "sort repo A–Z", []int{409, 1203, 412, 405, 77}},
		{"repo Z–A", 2, true, filter.SortRepoZA, "sort repo Z–A", []int{77, 412, 405, 1203, 409}},
		{"status blocked first", 3, false, filter.SortStatusBlocked, "sort status blocked first", []int{409, 77, 1203, 412, 405}},
		{"status ready first", 3, true, filter.SortStatusReady, "sort status ready first", []int{412, 1203, 77, 409, 405}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := loadedHarness(t, designPage())
			h.press("s")
			h.pressTimes("down", tc.downs)

			if tc.flip {
				h.press("right")
			}

			if msgs := h.press("enter"); len(msgs) != 0 {
				t.Fatalf("local sort returned messages %v", msgs)
			}

			if len(h.provider.queries) != 1 || h.model.list.reordering {
				t.Fatalf("queries %d, reordering %v", len(h.provider.queries), h.model.list.reordering)
			}

			requireNumbers(t, h.model, tc.order...)
			requireView(t, h.model, tc.label, "1 Assigned to me*")

			if got := lastSavedSort(t, h); got != tc.sort {
				t.Fatalf("saved sort %q", got)
			}
		})
	}
}

func TestSortMenuEscKeepsTheSort(t *testing.T) {
	h := sortedHarness(t, filter.SortRepoAZ, designPage())
	before := listNumbers(h.model)
	h.press("s")
	h.press("down")
	h.press("esc")

	if h.model.sortMenu != nil {
		t.Fatal("menu still open after esc")
	}

	if h.model.activeFilter().Sort != filter.SortRepoAZ || len(h.saver.saved) != 0 || len(h.provider.queries) != 1 {
		t.Fatalf("sort %q, saves %d, queries %d", h.model.activeFilter().Sort, len(h.saver.saved), len(h.provider.queries))
	}

	if !slices.Equal(listNumbers(h.model), before) {
		t.Fatalf("rows %v, want %v", listNumbers(h.model), before)
	}
}

func TestSortMenuEnterOnTheCurrentSortChangesNothing(t *testing.T) {
	cases := []struct {
		name string
		keys []string
	}{
		{"untouched", nil},
		{"flipped back", []string{"right", "left"}},
		{"other row flipped", []string{"down", "right", "up"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := loadedHarness(t, designPage())
			h.press("s")

			for _, key := range tc.keys {
				h.press(key)
			}

			if msgs := h.press("enter"); len(msgs) != 0 {
				t.Fatalf("messages %v", msgs)
			}

			if h.model.sortMenu != nil || len(h.saver.saved) != 0 || len(h.provider.queries) != 1 {
				t.Fatalf("menu open %v, saves %d, queries %d", h.model.sortMenu != nil, len(h.saver.saved), len(h.provider.queries))
			}
		})
	}
}

func TestSortMenuSwallowsOtherKeys(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("s")

	for _, key := range []string{"q", "2", "f", "r", "?", "d", "/"} {
		if msgs := h.press(key); len(msgs) != 0 {
			t.Fatalf("%q returned messages %v", key, msgs)
		}
	}

	if h.model.sortMenu == nil || h.model.state.ActiveTab != filter.TabAssigned || h.model.form != nil || h.model.help.open || h.model.search != nil {
		t.Fatalf("a key went past the menu: menu %v, tab %s", h.model.sortMenu != nil, h.model.state.ActiveTab)
	}

	if len(h.provider.queries) != 1 {
		t.Fatalf("queries %d", len(h.provider.queries))
	}
}

func TestSortMenuOnlyFromTheList(t *testing.T) {
	t.Run("first load", func(t *testing.T) {
		h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}})
		h.deliver(h.init())
		h.press("s")

		if h.model.sortMenu != nil {
			t.Fatal("menu opened during the first load")
		}
	})

	t.Run("me error", func(t *testing.T) {
		h := errorHarness(t, &fakeProvider{meErr: forge.ErrNetwork})
		h.press("s")

		if h.model.sortMenu != nil {
			t.Fatal("menu opened on the error screen")
		}
	})

	t.Run("first list load error", func(t *testing.T) {
		h := errorHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, listErr: forge.ErrNetwork})
		h.press("s")

		if h.model.sortMenu != nil {
			t.Fatal("menu opened on the error screen")
		}
	})

	t.Run("custom without scope", func(t *testing.T) {
		h := loadedHarness(t)
		h.press("4")
		h.press("s")

		if h.model.sortMenu != nil {
			t.Fatal("menu opened on the blocked screen")
		}
	})

	t.Run("detail", func(t *testing.T) {
		h := detailHarness(t)
		h.openCart()
		h.press("s")

		if h.model.sortMenu != nil {
			t.Fatal("menu opened from the detail")
		}
	})

	t.Run("refresh failed", func(t *testing.T) {
		h := loadedHarness(t, designPage())
		h.provider.listErr = forge.ErrNetwork
		h.deliver(h.press("r"))
		h.press("s")

		if h.model.list.refreshErr == nil || h.model.sortMenu == nil {
			t.Fatalf("refreshErr %v, menu open %v", h.model.list.refreshErr, h.model.sortMenu != nil)
		}
	})
}

func TestSortMenuClosedByADriverSwitch(t *testing.T) {
	t.Run("link to the other forge", func(t *testing.T) {
		h := newDriversHarness(t, "gitlab")
		h.settle(h.init())
		h.press("s")

		if h.model.sortMenu == nil {
			t.Fatal("menu did not open")
		}

		h.settle(h.send(LinkRequest{URL: githubPullURL}))

		if h.model.sortMenu != nil || h.model.terms.Name != "GitHub" {
			t.Fatalf("menu open %v on %s", h.model.sortMenu != nil, h.model.terms.Name)
		}
	})

	t.Run("switch", func(t *testing.T) {
		h := newDriversHarness(t, "gitlab")
		h.settle(h.init())
		h.press("s")

		if h.model.sortMenu == nil {
			t.Fatal("menu did not open")
		}

		h.settle(runCmd(h.model.switchDriver()))

		if h.model.sortMenu != nil || h.model.terms.Name != "GitHub" {
			t.Fatalf("menu open %v on %s", h.model.sortMenu != nil, h.model.terms.Name)
		}

		h.press("s")

		if h.model.sortMenu == nil {
			t.Fatal("menu did not open on the new driver")
		}

		requireView(t, h.model, "Sort · Assigned to me")
	})
}

func TestSortIsPerTab(t *testing.T) {
	h := sortedHarness(t, filter.SortStatusBlocked, designPage(), designPage(), designPage())
	requireNumbers(t, h.model, 409, 77, 1203, 412, 405)

	h.deliver(h.press("2"))

	if got := h.provider.queries[1].Order; got != forge.OrderUpdatedDesc {
		t.Fatalf("review tab query order %q", got)
	}

	requireNumbers(t, h.model, 412, 409, 405, 77, 1203)
	h.press("s")
	requireView(t, h.model, "Sort · Review requested", "▸ ● Updated   ‹ newest first ›", "sort updated ↓")
	h.press("esc")

	h.deliver(h.press("1"))

	requireNumbers(t, h.model, 409, 77, 1203, 412, 405)
	h.press("s")
	requireView(t, h.model, "Sort · Assigned to me", "▸ ● Status    ‹ blocked first ›")
}

func TestSortMenuDropsTheLoadedRowsNoteWhenTheRowIsTooNarrow(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("s")
	h.send(tea.WindowSizeMsg{Width: 40, Height: 16})

	var repo, status string

	for _, line := range strings.Split(viewText(h.model), "\n") {
		switch {
		case strings.Contains(line, "○ Repo        A–Z"):
			repo = line
		case strings.Contains(line, "○ Status      blocked first"):
			status = line
		}
	}

	if !strings.Contains(repo, sortLocalNote) {
		t.Fatalf("repo row lost the note: %q", repo)
	}

	if status == "" || strings.Contains(status, sortLocalNote) {
		t.Fatalf("status row %q, want the full name without the note", status)
	}
}

func TestSortNoteNeedsRoomForAGap(t *testing.T) {
	room := lipgloss.Width(sortLocalNote) + len(sortNoteGap)

	if got := sortNote(filter.SortRepoAZ, room); got != sortLocalNote {
		t.Fatalf("note %q with room %d", got, room)
	}

	if got := sortNote(filter.SortRepoAZ, room-1); got != "" {
		t.Fatalf("note %q with room %d", got, room-1)
	}

	if got := sortNote(filter.SortCreatedDesc, 80); got != "" {
		t.Fatalf("note %q on a forge sort", got)
	}
}

func TestSortMenuAppliedAfterARefreshBlockedTheList(t *testing.T) {
	custom := filter.Default(filter.TabCustom, "alice")
	custom.Assignee = "zed"
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}}
	h := customHarness(t, provider, custom)

	provider.listErr = forge.UserNotFoundError{Username: "zed"}
	refresh := h.press("r")
	h.press("s")
	h.deliver(refresh)

	if h.model.sortMenu == nil || h.model.list.blocked == nil {
		t.Fatalf("menu %v, blocked %v: want the menu open over the blocked list", h.model.sortMenu, h.model.list.blocked)
	}

	h.pressTimes("down", 3)
	h.press("enter")

	if h.model.list.loaded || h.model.list.reordering {
		t.Fatalf("blocked list shown as loaded: loaded %v, reordering %v", h.model.list.loaded, h.model.list.reordering)
	}

	requireView(t, h.model, "User @zed not found")
}

func TestSortMenuFitsNarrowPanes(t *testing.T) {
	cases := []struct {
		width int
		wants []string
	}{
		{60, []string{"▸ ● Updated   ‹ newest first ›", "↑↓ field   ←→ direction   enter apply   esc cancel"}},
		{40, []string{"▸ ● Updated   ‹ newest first ›", "↑↓ field   ←→ direction", "enter apply   esc cancel"}},
		{30, []string{"▸ ● Updated   ‹ newest fi…", "○ Status      blocked f…", "↑↓ field   ←→ direction", "enter apply   esc cancel"}},
	}

	for _, tc := range cases {
		h := loadedHarness(t, designPage())
		h.press("s")
		h.send(tea.WindowSizeMsg{Width: tc.width, Height: 16})

		requireView(t, h.model, tc.wants...)
		requireFrameFits(t, h.model)
	}
}
