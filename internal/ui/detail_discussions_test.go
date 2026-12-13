package ui

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func (h *harness) openCartDiscussions() {
	h.t.Helper()
	h.openCart()
	h.press("2")
}

func TestDetailDiscussionsGolden(t *testing.T) {
	h := detailHarness(t)
	h.openCartDiscussions()

	requireGolden(t, h.model)
}

func TestDiscussionsShowDesignTexts(t *testing.T) {
	h := detailHarness(t)
	h.openCartDiscussions()

	view := viewText(h.model)
	want := []string{
		"7 threads · 4 open · 3 resolved · 4 system notes hidden (S shows them)",
		" ○ open · src/Cart/PromoCodeService.php:88",
		" @bob · 1d ago",
		" This runs inside the transaction.",
		"     ↳ @alice · 1d ago",
		"     Good catch, moving it after commit.",
		"     Added in 3f2a1c9.",
		" ✓ resolved · general",
		" ○ open · tests/Cart/PromoCodeServiceTest.php ",
		"1-4 section · ↑↓ thread · enter thread in browser · S system notes · o browser · esc back",
	}

	for _, text := range want {
		if !strings.Contains(view, text) {
			t.Errorf("view misses %q:\n%s", text, view)
		}
	}

	if strings.Contains(view, "added 1 commit") || strings.Contains(view, "system ·") {
		t.Fatalf("system notes shown by default:\n%s", view)
	}
}

func TestDiscussionsSelectedThreadHasSelectionBackground(t *testing.T) {
	h := detailHarness(t)
	h.openCartDiscussions()

	shown := h.model.shownThreads()
	selected := h.model.renderThread(shown[0], true)
	plain := h.model.renderThread(shown[0], false)

	if selected[0] == plain[0] {
		t.Fatal("selected thread is not highlighted")
	}

	for _, line := range selected {
		if lipgloss.Width(line) != h.model.width {
			t.Fatalf("selected line width %d, want %d: %q", lipgloss.Width(line), h.model.width, stripANSI(line))
		}
	}
}

func TestDiscussionsSystemNoteToggle(t *testing.T) {
	h := detailHarness(t)
	h.openCartDiscussions()
	h.press("down")
	h.press("down")
	h.press("S")

	view := viewText(h.model)

	for _, text := range []string{"4 system notes shown (S hides them)", " system · general", "added 1 commit"} {
		if !strings.Contains(view, text) {
			t.Errorf("view misses %q after S:\n%s", text, view)
		}
	}

	if got := h.model.shownThreads()[h.model.detail.threads.cursor].index; got != 2 {
		t.Fatalf("toggle lost the selected thread: index %d", got)
	}

	h.press("down")

	if got := h.model.shownThreads()[h.model.detail.threads.cursor].index; got != 3 {
		t.Fatalf("down did not reach the system thread: index %d", got)
	}

	h.press("S")

	if got := h.model.shownThreads()[h.model.detail.threads.cursor].index; got != 4 {
		t.Fatalf("hiding system notes did not move to the next thread: index %d", got)
	}

	if strings.Contains(viewText(h.model), "added 1 commit") {
		t.Fatal("S did not hide system notes again")
	}
}

func TestDiscussionsThreadNavigationBounds(t *testing.T) {
	h := detailHarness(t)
	h.openCartDiscussions()
	h.press("up")

	if h.model.detail.threads.cursor != 0 {
		t.Fatalf("up moved above the first thread: %d", h.model.detail.threads.cursor)
	}

	for range 10 {
		h.press("down")
	}

	if h.model.detail.threads.cursor != 6 {
		t.Fatalf("down moved past the last thread: %d", h.model.detail.threads.cursor)
	}
}

func TestDiscussionsScrollKeepsSelectionVisible(t *testing.T) {
	h := detailHarness(t)
	h.openCartDiscussions()
	h.send(tea.WindowSizeMsg{Width: 140, Height: 25})

	if !strings.Contains(viewText(h.model), "↓ 4 more threads") {
		t.Fatalf("small terminal does not show the hidden thread count:\n%s", viewText(h.model))
	}

	for range 6 {
		h.press("down")
	}

	view := viewText(h.model)

	if h.model.detail.threads.offset == 0 || !strings.Contains(view, "✓ resolved · src/Cart/Cart.php:54") {
		t.Fatalf("last thread not scrolled into view (offset %d):\n%s", h.model.detail.threads.offset, view)
	}

	if strings.Contains(view, "more thread") {
		t.Fatalf("footer counts threads although the last one is shown:\n%s", view)
	}

	for range 6 {
		h.press("up")
	}

	if h.model.detail.threads.offset != 0 {
		t.Fatalf("up did not scroll back to the first thread: offset %d", h.model.detail.threads.offset)
	}
}

func TestDiscussionsTruncatedList(t *testing.T) {
	h := detailHarness(t)
	truncated := designDetail()
	truncated.ThreadsTruncated = true
	h.provider.details[cartRef] = truncated
	h.openCartDiscussions()

	if !strings.Contains(viewText(h.model), "↓ 1 more thread · more in browser") {
		t.Fatalf("truncated list does not point to the browser:\n%s", viewText(h.model))
	}

	h.send(tea.WindowSizeMsg{Width: 140, Height: 25})

	if !strings.Contains(viewText(h.model), "↓ 4 more threads · more in browser") {
		t.Fatalf("truncated list misses the combined footer:\n%s", viewText(h.model))
	}
}

func longThreadHarness(t *testing.T) *harness {
	t.Helper()
	h := detailHarness(t)
	body := make([]string, 0, 80)

	for i := range 80 {
		body = append(body, "line-"+strconv.Itoa(i))
	}

	long := designDetail()
	long.Threads = slices.Clone(long.Threads)
	long.Threads[0].Notes = []forge.Note{note("bob", 0, strings.Join(body, "\n"))}
	h.provider.details[cartRef] = long
	h.openCartDiscussions()

	return h
}

func requireDiscussionsFit(t *testing.T, view string) {
	t.Helper()
	lines := strings.Split(view, "\n")

	if len(lines) != 40 || !strings.HasPrefix(lines[len(lines)-1], "1-4 section") {
		t.Fatalf("view does not fit the pane (%d lines):\n%s", len(lines), view)
	}
}

func TestDiscussionsScrollInsideTallThread(t *testing.T) {
	h := longThreadHarness(t)
	view := viewText(h.model)
	requireDiscussionsFit(t, view)

	if !strings.Contains(view, "↓ 52 more lines · ↓ 6 more threads") || strings.Contains(view, "line-28") {
		t.Fatalf("tall thread not clipped with a footer:\n%s", view)
	}

	seen := map[string]bool{}

	for range 52 {
		h.press("down")
		view = viewText(h.model)
		requireDiscussionsFit(t, view)

		for _, line := range strings.Split(view, "\n") {
			seen[strings.TrimSpace(line)] = true
		}
	}

	for i := range 80 {
		if !seen["line-"+strconv.Itoa(i)] {
			t.Fatalf("line-%d never shown while scrolling", i)
		}
	}

	if h.model.detail.threads.cursor != 0 || !strings.Contains(view, "↑ 52 more lines · ↓ 6 more threads") {
		t.Fatalf("scrolling left the tall thread early (cursor %d):\n%s", h.model.detail.threads.cursor, view)
	}

	h.press("down")

	if h.model.detail.threads.cursor != 1 || h.model.detail.threads.scroll != 0 {
		t.Fatalf("down at the end of the tall thread did not move on: cursor %d, scroll %d", h.model.detail.threads.cursor, h.model.detail.threads.scroll)
	}
}

func TestDiscussionsUpEntersTallThreadAtItsEnd(t *testing.T) {
	h := longThreadHarness(t)

	for range 53 {
		h.press("down")
	}

	h.press("up")

	view := viewText(h.model)
	requireDiscussionsFit(t, view)

	if h.model.detail.threads.cursor != 0 || !strings.Contains(view, "line-79") {
		t.Fatalf("up did not return to the end of the tall thread (cursor %d):\n%s", h.model.detail.threads.cursor, view)
	}

	for range 52 {
		h.press("up")
	}

	view = viewText(h.model)

	if h.model.detail.threads.scroll != 0 || !strings.Contains(view, "○ open · src/Cart/PromoCodeService.php:88") {
		t.Fatalf("up did not scroll back to the thread heading (scroll %d):\n%s", h.model.detail.threads.scroll, view)
	}

	h.press("up")

	if h.model.detail.threads.cursor != 0 || h.model.detail.threads.scroll != 0 {
		t.Fatalf("up moved above the first thread: cursor %d, scroll %d", h.model.detail.threads.cursor, h.model.detail.threads.scroll)
	}
}

func TestDiscussionsTallThreadKeepsTruncatedFooter(t *testing.T) {
	h := longThreadHarness(t)
	long := h.provider.details[cartRef]
	long.Threads = long.Threads[:1]
	long.ThreadsTruncated = true
	h.provider.details[cartRef] = long
	h.deliver(h.press("r"))

	view := viewText(h.model)
	requireDiscussionsFit(t, view)

	if !strings.Contains(view, "↓ 52 more lines · more in browser") {
		t.Fatalf("tall thread lost the truncated footer:\n%s", view)
	}
}

func TestDiscussionsResizeClampsThreadScroll(t *testing.T) {
	h := longThreadHarness(t)

	for range 52 {
		h.press("down")
	}

	h.send(tea.WindowSizeMsg{Width: 140, Height: 60})

	if got, want := h.model.detail.threads.scroll, h.model.maxThreadScroll(h.model.threadArea()); got != want || want != 32 {
		t.Fatalf("resize kept scroll %d, want %d (32)", got, want)
	}

	if view := viewText(h.model); !strings.Contains(view, "line-79") || strings.Contains(view, "↓ 1 more line ") {
		t.Fatalf("taller pane does not end at the last line:\n%s", view)
	}
}

func TestDiscussionsEnterOpensThread(t *testing.T) {
	h := detailHarness(t)
	h.openCartDiscussions()
	opened := h.recordOpener()
	h.press("down")
	h.press("enter")

	if len(*opened) != 1 || (*opened)[0] != threadURL(2) {
		t.Fatalf("enter opened %+v", *opened)
	}
}

func TestDiscussionsWithoutThreads(t *testing.T) {
	h := detailHarness(t)
	h.deliver(h.press("enter"))
	h.press("2")
	h.press("enter")

	view := viewText(h.model)

	if !strings.Contains(view, "No threads") || strings.Contains(view, "not available yet") {
		t.Fatalf("empty discussions view:\n%s", view)
	}
}

func TestDiscussionsRefetchClampsCursor(t *testing.T) {
	h := detailHarness(t)
	h.openCartDiscussions()

	for range 6 {
		h.press("down")
	}

	fewer := designDetail()
	fewer.Threads = fewer.Threads[:2]
	h.provider.details[cartRef] = fewer
	h.deliver(h.press("r"))

	if h.model.detail.threads.cursor != 1 || h.model.detail.threads.offset > 1 {
		t.Fatalf("cursor not clamped after refetch: cursor %d, offset %d", h.model.detail.threads.cursor, h.model.detail.threads.offset)
	}
}

func TestCountThreads(t *testing.T) {
	got := countThreads(designThreads())
	want := threadCounts{total: 7, open: 4, resolved: 3, systemNotes: 4}

	if got != want {
		t.Fatalf("countThreads = %+v, want %+v", got, want)
	}

	mixed := []forge.Thread{{Resolvable: true, Notes: []forge.Note{systemNote("changed this line"), note("bob", 0, "Why?")}}}

	if got := countThreads(mixed); got != (threadCounts{total: 1, open: 1, systemNotes: 1}) {
		t.Fatalf("countThreads(mixed) = %+v", got)
	}
}

func TestThreadLocation(t *testing.T) {
	tests := []struct {
		thread forge.Thread
		want   string
	}{
		{thread: forge.Thread{File: "src/a.go", Line: 12}, want: "src/a.go:12"},
		{thread: forge.Thread{File: "src/a.go"}, want: "src/a.go"},
	}

	for _, tt := range tests {
		if got := threadLocation(tt.thread); got != tt.want {
			t.Errorf("threadLocation(%+v) = %q, want %q", tt.thread, got, tt.want)
		}
	}
}

func TestThreadStatusLabels(t *testing.T) {
	h := detailHarness(t)
	tests := []struct {
		name   string
		thread shownThread
		want   string
	}{
		{name: "open", thread: shownThread{thread: forge.Thread{Resolvable: true}}, want: "○ open"},
		{name: "resolved", thread: shownThread{thread: forge.Thread{Resolvable: true, Resolved: true}}, want: "✓ resolved"},
		{name: "comment", thread: shownThread{thread: forge.Thread{}}, want: "comment"},
		{name: "system", thread: shownThread{systemOnly: true}, want: "system"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := h.model.styles.threadStatusLabel(tt.thread).text; got != tt.want {
				t.Fatalf("threadStatusLabel = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNoteByline(t *testing.T) {
	h := detailHarness(t)

	if got := h.model.noteByline(forge.Note{}); got != "unknown user" {
		t.Fatalf("noteByline without author = %q", got)
	}

	if got := h.model.noteByline(note("bob", 0, "")); got != "@bob · 0s ago" {
		t.Fatalf("noteByline = %q", got)
	}
}

func TestWrapBody(t *testing.T) {
	got := wrapBody("\n\nfirst line here\n\n\n\nsecond\n\n", 10)
	want := []string{"first line", "here", "", "second"}

	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("wrapBody = %q, want %q", got, want)
	}
}

func TestThreadWindow(t *testing.T) {
	tests := []struct {
		name    string
		heights []int
		offset  int
		room    int
		want    int
	}{
		{name: "all fit", heights: []int{3, 3}, room: 7, want: 2},
		{name: "separator counts", heights: []int{3, 3}, room: 6, want: 1},
		{name: "too tall still shown", heights: []int{9, 3}, room: 4, want: 1},
		{name: "from offset", heights: []int{3, 3, 3}, offset: 1, room: 7, want: 3},
		{name: "empty", heights: nil, room: 5, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := threadWindow(tt.heights, tt.offset, tt.room); got != tt.want {
				t.Fatalf("threadWindow = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCodeSegments(t *testing.T) {
	h := detailHarness(t)
	tests := []struct {
		text string
		want []string
	}{
		{text: "Added in `3f2a1c9`.", want: []string{"Added in ", "3f2a1c9", "."}},
		{text: "plain", want: []string{"plain"}},
		{text: "odd ` tick", want: []string{"odd ` tick"}},
	}

	for _, tt := range tests {
		segments := h.model.codeSegments(tt.text, h.model.styles.text)
		got := make([]string, 0, len(segments))

		for _, part := range segments {
			got = append(got, part.text)
		}

		if strings.Join(got, "|") != strings.Join(tt.want, "|") {
			t.Errorf("codeSegments(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}

	if h.model.codeSegments("a `b`", h.model.styles.text)[1].style.GetForeground() != h.model.styles.palette.Peach {
		t.Fatal("inline code is not peach")
	}
}
