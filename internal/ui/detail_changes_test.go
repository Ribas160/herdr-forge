package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	cartChangesURL = "https://gitlab.example.com/acme/cart/-/merge_requests/409/diffs"
	bannerImageURL = "https://gitlab.example.com/acme/cart/-/raw/0123456789abcdef0123456789abcdef01234567/public/img/promo-banner.png"
	promoThreadRow = 13
)

const promoServiceDiff = `@@ -80,9 +80,11 @@ final class PromoCodeService
     public function remove(Cart $cart, string $code): void
     {
         $promo = $this->repository->findActive($cart->id(), $code);

-        $this->db->transaction(function () use ($cart, $promo) {
-            $cart->detachPromo($promo);
-            $this->totals->recalculate($cart);
-        });
+        $this->db->transaction(function () use ($cart, $promo) {
+            $cart->detachPromo($promo);
+        });
+
+        $this->totals->recalculate($cart);
+        $this->events->dispatch(new PromoRemoved($cart->id(), $code));
     }
@@ -131,3 +133,8 @@ final class PromoCodeService
         return $this->repository->countActive($cart->id());
     }
+
+    public function hasActivePromos(Cart $cart): bool
+    {
+        return $this->countActive($cart) > 0;
+    }
 }
`

const cartTotalsDiff = `@@ -40,7 +40,11 @@ final class CartTotals
     public function recalculate(Cart $cart): void
     {
         $subtotal = $this->subtotal($cart);
-        $discount = $this->cachedDiscount[$cart->id()] ?? 0;
+        $discount = $cart->hasActivePromos()
+            ? $this->discounts->for($cart)
+            : 0;
+
+        unset($this->cachedDiscount[$cart->id()]);

         $cart->setTotals(new Totals($subtotal, $discount));
     }
`

const totalsTestDiff = `@@ -0,0 +1,9 @@
+<?php
+
+declare(strict_types=1);
+
+namespace Acme\Cart\Tests;
+
+final class CartTotalsTest extends TestCase
+{
+}
`

const controllerDiff = `@@ -12,7 +12,4 @@ final class CartController
     public function removePromo(Request $request, string $code): Response
     {
-        if (!$this->features->enabled('promo-remove')) {
-            return $this->notFound();
-        }
         $this->promos->remove($this->cart($request), $code);
`

func changedFile(status forge.FileStatus, oldPath, newPath, diff string) forge.ChangedFile {
	hunks := forge.ParseDiff(diff)
	added, removed := forge.CountLines(hunks)

	return forge.ChangedFile{
		OldPath: oldPath, NewPath: newPath, Status: status, Additions: added, Deletions: removed, Hunks: hunks,
		URL: cartChangesURL + "#" + strings.ReplaceAll(newPath, "/", "-"),
	}
}

func designChanges() forge.Changes {
	return forge.Changes{
		Total: 5,
		URL:   cartChangesURL,
		Files: []forge.ChangedFile{
			changedFile(forge.FileModified, "src/Cart/PromoCodeService.php", "src/Cart/PromoCodeService.php", promoServiceDiff),
			changedFile(forge.FileModified, "src/Cart/CartTotals.php", "src/Cart/CartTotals.php", cartTotalsDiff),
			changedFile(forge.FileAdded, "tests/Cart/CartTotalsTest.php", "tests/Cart/CartTotalsTest.php", totalsTestDiff),
			changedFile(forge.FileRenamed, "src/Http/CartController.php", "src/Http/Controller/CartController.php", controllerDiff),
			{
				OldPath: "public/img/promo-banner.png", NewPath: "public/img/promo-banner.png", Status: forge.FileAdded, Binary: true,
				URL: cartChangesURL + "#banner", ImageURL: bannerImageURL,
			},
		},
	}
}

func changesHarness(t *testing.T, changes forge.Changes) *harness {
	t.Helper()
	h := detailHarness(t)
	h.provider.changes = map[forge.Ref]forge.Changes{cartRef: changes}
	h.provider.imageData = map[string][]byte{bannerImageURL: madeUpPNG(t, 128, 32)}

	return h
}

func (h *harness) openCartChanges() {
	h.t.Helper()
	h.openCart()
	h.deliver(h.deliver(h.press("4")))

	if h.model.detail.changes == nil {
		h.t.Fatalf("changes not shown: err %v", h.model.detail.changesErr)
	}
}

func (h *harness) pressTimes(key string, times int) {
	for range times {
		h.press(key)
	}
}

func TestChangesUnifiedGolden(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.pressTimes("down", promoThreadRow)

	requireGolden(t, h.model)
}

func TestChangesThreadGolden(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.pressTimes("down", promoThreadRow)
	h.press("enter")

	requireGolden(t, h.model)
}

func TestChangesSplitGolden(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.pressTimes("down", 5)
	h.press("s")

	requireGolden(t, h.model)
}

func TestChangesFileListHiddenGolden(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.press("]")
	h.press("tab")

	requireGolden(t, h.model)
}

func TestChangesBinaryGolden(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.deliver(h.press("["))

	requireGolden(t, h.model)
}

func largeChanges() forge.Changes {
	changes := designChanges()
	changes.Files[1].Additions = 2431

	return changes
}

func TestChangesLargeGolden(t *testing.T) {
	h := changesHarness(t, largeChanges())
	h.openCartChanges()
	h.press("]")

	requireGolden(t, h.model)
}

func truncatedChanges() forge.Changes {
	changes := designChanges()
	changes.Total = 312
	changes.Truncated = true

	return changes
}

func TestChangesTruncatedGolden(t *testing.T) {
	h := changesHarness(t, truncatedChanges())
	h.openCartChanges()

	requireGolden(t, h.model)
}

func TestChangesLoadingGolden(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCart()
	h.press("4")

	requireGolden(t, h.model)
}

func TestChangesErrorGolden(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.provider.changesErr = errors.New("glab api timed out after 15s")
	h.openCart()
	h.deliver(h.press("4"))

	requireGolden(t, h.model)
}

func TestChangesGitHubGolden(t *testing.T) {
	h := newDriversHarness(t, "github")
	changes := truncatedChanges()
	changes.Total = 0
	h.github.changes = map[forge.Ref]forge.Changes{githubPullRef: changes}
	detail := h.github.details[githubPullRef]
	detail.Files = 120
	h.github.details[githubPullRef] = detail
	h.settle(h.init())
	h.settle(h.press("enter"))
	h.settle(h.press("4"))

	requireView(t, h.model, "4 Changes +48 −6", "GitHub returned the first 5 of 120 changed files.", "o opens the full diff in GitHub")
	requireGolden(t, h.model)
}

func TestChangesLoadOnlyWhenOpenedAndStayCached(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCart()
	h.press("2")
	h.press("3")

	if len(h.provider.changesCalls) != 0 {
		t.Fatalf("changes loaded before section 4 opened: %v", h.provider.changesCalls)
	}

	h.deliver(h.press("4"))
	h.press("1")
	h.deliver(h.press("4"))
	h.press("esc")
	h.deliver(h.press("enter"))
	h.deliver(h.press("4"))

	if len(h.provider.changesCalls) != 1 || h.model.detail.changes == nil {
		t.Errorf("Changes calls = %v, want one cached load", h.provider.changesCalls)
	}
}

func TestChangesRequestIsCancelledOnLeave(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCart()
	pending := h.press("4")
	h.press("esc")

	h.deliver(pending)

	if len(h.provider.changesCtx) != 1 || h.provider.changesCtx[0].Err() != context.Canceled {
		t.Fatalf("request context not cancelled on esc")
	}

	if _, cached := h.model.changes[cartRef]; cached {
		t.Error("a cancelled response was cached")
	}
}

func TestChangesErrorRetry(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.provider.changesErr = errors.New("glab: 500 Internal Server Error")
	h.openCart()
	h.deliver(h.press("4"))

	requireView(t, h.model, "Can't load changes for !409", "glab: 500 Internal Server Error.",
		"The Overview, Discussions and Pipeline sections still work.", "r retry · o open in GitLab · esc back")

	h.press("1")
	requireView(t, h.model, "DESCRIPTION")

	h.provider.changesErr = nil
	h.press("4")
	h.deliver(h.press("r"))

	requireView(t, h.model, "FILES 5", "PromoCodeService.php")
}

func TestChangesRefreshFailureKeepsTheDiff(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.provider.changesErr = errors.New("glab: 502 Bad Gateway")

	h.deliver(h.press("r"))

	requireView(t, h.model, "FILES 5", "Can't refresh the changes of !409: glab: 502 Bad Gateway")
}

func TestChangesCursorMovesAndScrolls(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.send(tea.WindowSizeMsg{Width: 100, Height: 16})
	rows := len(fileRows(designChanges().Files[0]))

	h.press("up")

	if h.model.detail.diff.cursor != 0 {
		t.Fatalf("up at the top moved the cursor to %d", h.model.detail.diff.cursor)
	}

	h.pressTimes("down", rows+5)

	if h.model.detail.diff.cursor != rows-1 {
		t.Fatalf("cursor = %d, want the last row %d", h.model.detail.diff.cursor, rows-1)
	}

	if h.model.detail.diff.offset == 0 {
		t.Error("the diff did not scroll with the cursor")
	}

	requireView(t, h.model, "133 140")
	requireFrameFits(t, h.model)
}

func TestChangesFileKeysWrap(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()

	h.press("[")

	if h.model.detail.diff.file != 4 {
		t.Fatalf("[ on the first file went to %d, want the last", h.model.detail.diff.file)
	}

	h.press("]")

	if h.model.detail.diff.file != 0 || h.model.detail.diff.cursor != 0 {
		t.Fatalf("] on the last file went to %d (cursor %d), want the first", h.model.detail.diff.file, h.model.detail.diff.cursor)
	}

	requireView(t, h.model, "1/5")
}

func TestChangesHunkKeys(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	secondHunk := len(designChanges().Files[0].Hunks[0].Lines) + 1

	h.press("n")

	if h.model.detail.diff.cursor != secondHunk {
		t.Fatalf("n: cursor = %d, want the second hunk at %d", h.model.detail.diff.cursor, secondHunk)
	}

	h.press("n")

	if h.model.detail.diff.file != 1 || h.model.detail.diff.cursor != 0 {
		t.Fatalf("n past the last hunk: file %d cursor %d, want the next file's first hunk", h.model.detail.diff.file, h.model.detail.diff.cursor)
	}

	h.press("p")

	if h.model.detail.diff.file != 0 || h.model.detail.diff.cursor != secondHunk {
		t.Fatalf("p before the first hunk: file %d cursor %d, want the previous file's last hunk", h.model.detail.diff.file, h.model.detail.diff.cursor)
	}

	h.press("p")
	h.press("p")

	if h.model.detail.diff.file != 0 || h.model.detail.diff.cursor != 0 {
		t.Fatalf("p on the first hunk of the first file: file %d cursor %d", h.model.detail.diff.file, h.model.detail.diff.cursor)
	}
}

func TestChangesTabAndSplit(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()

	requireView(t, h.model, "FILES 5", "tab file list · s split view")

	h.press("tab")
	requireView(t, h.model, "tab show files · s split view")

	if strings.Contains(viewText(h.model), "FILES 5") {
		t.Fatal("tab did not hide the file list")
	}

	h.press("tab")
	h.press("s")
	requireView(t, h.model, "tab show files · s unified view")

	if strings.Contains(viewText(h.model), "FILES 5") {
		t.Fatal("split view kept the file list")
	}

	h.press("tab")

	if h.model.detail.diff.split || h.model.detail.diff.hideFiles {
		t.Fatal("tab in split view did not go back to the unified view with files")
	}
}

func TestChangesSplitCursorFollowsRows(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.press("s")
	h.pressTimes("down", 5)
	removedFirst := h.model.detail.diff.cursor

	file := designChanges().Files[0]
	rows := fileRows(file)

	if rowLine(file, rows[removedFirst]).Kind != forge.LineAdded {
		t.Fatalf("split cursor on row %d (%v), want the added side of the first pair", removedFirst, rowLine(file, rows[removedFirst]))
	}

	h.press("s")

	if h.model.detail.diff.cursor != removedFirst {
		t.Errorf("unified cursor = %d, want %d kept from the split view", h.model.detail.diff.cursor, removedFirst)
	}
}

func TestChangesEnterTogglesTheThread(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.pressTimes("down", promoThreadRow)

	requireView(t, h.model, "✎ 2 ▸")
	h.press("enter")
	requireView(t, h.model, "✎ 2 ▾", "○ open · PromoCodeService.php:88", "↳ @alice · 1d ago", "enter collapse · 2 jumps to Discussions · o opens the thread in GitLab")

	h.press("o")

	if len(h.opened) != 1 || h.opened[0] != threadURL(1) {
		t.Errorf("o with the thread open opened %v, want the thread", h.opened)
	}

	h.press("2")

	if h.model.detail.section != sectionDiscussions || h.model.detail.threads.cursor != 0 {
		t.Errorf("2 went to section %d, thread %d", h.model.detail.section, h.model.detail.threads.cursor)
	}

	h.press("4")
	h.press("enter")

	if strings.Contains(viewText(h.model), "enter collapse") {
		t.Error("enter did not collapse the thread")
	}

	h.press("up")
	h.press("enter")

	if h.model.detail.diff.threadOpen {
		t.Error("enter on a line without threads opened one")
	}
}

func TestChangesCopyLineLink(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.pressTimes("down", 2)

	msgs := h.press("y")
	link := cartChangesURL + "#src-Cart-PromoCodeService.php-h0-l1"

	requireView(t, h.model, "copied "+link)

	if !containsClipboard(msgs) {
		t.Error("y did not set the clipboard")
	}

	h.provider.noLineURL = true
	h.press("y")

	requireView(t, h.model, "copied "+cartChangesURL+"#src-Cart-PromoCodeService.php (no link to the line, this is the file)")
}

func containsClipboard(msgs []tea.Msg) bool {
	for _, msg := range msgs {
		if strings.Contains(fmt.Sprintf("%T", msg), "Clipboard") {
			return true
		}
	}

	return false
}

func TestChangesOpenInBrowser(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.press("]")
	h.press("o")

	if len(h.opened) != 1 || h.opened[0] != cartChangesURL+"#src-Cart-CartTotals.php" {
		t.Errorf("o opened %v, want the file on the changes page", h.opened)
	}
}

func TestChangesBinaryImageOpens(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.model.images.dir = t.TempDir()
	var files []string
	h.model.images.openFile = func(path string) error {
		files = append(files, path)

		return nil
	}

	h.openCartChanges()
	h.deliver(h.press("["))

	requireView(t, h.model, "Binary file added · PNG · 128×32 · ", "▣ promo-banner.png · i open · o opens the file in GitLab", "]/[ file · i open image · o browser · esc back")

	h.deliver(h.press("i"))

	if len(files) != 1 || len(h.provider.imageCalls) != 1 || h.provider.imageCalls[0] != bannerImageURL {
		t.Errorf("i opened %v after fetching %v", files, h.provider.imageCalls)
	}
}

func TestChangesBinaryWithoutImage(t *testing.T) {
	changes := designChanges()
	changes.Files[4].ImageURL = ""
	changes.Files[4].NewPath = "public/fonts/shop.woff2"
	h := changesHarness(t, changes)
	h.openCartChanges()
	h.press("[")

	requireView(t, h.model, "Binary file added", "o opens the file in GitLab", "]/[ file · o browser · esc back")
	h.press("i")
	requireView(t, h.model, "No image on screen")
}

func TestChangesLargeFileLoadsOnEnter(t *testing.T) {
	h := changesHarness(t, largeChanges())
	h.openCartChanges()
	h.press("]")

	requireView(t, h.model, "Large diff not shown · 2,432 changed lines", "Large files are collapsed so the list stays fast.",
		"enter loads it here · o opens the file in GitLab", "]/[ file · enter load diff · o browser · esc back")

	h.press("enter")
	requireView(t, h.model, "@@ -40,7 +40,11 @@ final class CartTotals")
}

func TestChangesTooLargeForTheForge(t *testing.T) {
	changes := designChanges()
	changes.Files[1].Hunks = nil
	changes.Files[1].TooLarge = true
	h := changesHarness(t, changes)
	h.openCartChanges()
	h.press("]")

	requireView(t, h.model, "Large diff not shown · 6 changed lines", "GitLab sent no diff for this file because it is too large.",
		"o opens the file in GitLab", "]/[ file · o browser · esc back")
	h.press("enter")
	requireView(t, h.model, "Large diff not shown")
}

func TestChangesNotesAndEmptyStates(t *testing.T) {
	changes := designChanges()
	pureRename := forge.ChangedFile{OldPath: "docs/old.md", NewPath: "docs/new.md", Status: forge.FileRenamed, URL: cartChangesURL + "#r"}
	changes.Files = append(changes.Files, pureRename)
	h := changesHarness(t, changes)
	h.openCartChanges()

	h.pressTimes("]", 2)
	requireView(t, h.model, "new file · 9 lines")
	h.press("]")
	requireView(t, h.model, "renamed from src/Http/CartController.php", "R  src/Http/Controller/CartController.php")
	h.press("[")
	h.press("[")
	h.press("[")
	h.press("[")
	requireView(t, h.model, "renamed from docs/old.md", "No changes to the file's content", "]/[ file · o browser · esc back")

	empty := changesHarness(t, forge.Changes{URL: cartChangesURL})
	empty.openCartChanges()
	requireView(t, empty.model, "No changed files", "1-4 section · o browser · esc back")
}

func TestChangesFileListShowsCountsAndThreads(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()

	requireSpacedView(t, h.model, "FILES 5 +92 −18", "M src/Cart/PromoCodeService.php ✎2 +11 −4", "R …ttp/Controller/CartController.php ✎1 −3", "A public/img/promo-banner.png bin")
}

func TestChangesTruncationTexts(t *testing.T) {
	tests := []struct {
		name    string
		total   int
		files   int
		want    string
		without bool
	}{
		{name: "forge total", total: 312, want: "GitLab returned the first 5 of 312 changed files."},
		{name: "count from the MR", files: 40, want: "GitLab returned the first 5 of 40 changed files."},
		{name: "unknown total", want: "GitLab returned the first 5 changed files."},
		{name: "the MR has no more", files: 5, without: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changes := designChanges()
			changes.Total = tt.total
			changes.Truncated = true
			h := changesHarness(t, changes)
			detail := designDetail()
			detail.Files = tt.files
			h.provider.details[cartRef] = detail
			h.openCartChanges()
			view := viewText(h.model)

			if tt.without {
				if strings.Contains(view, "returned the first") {
					t.Fatalf("banner shown:\n%s", view)
				}

				return
			}

			requireView(t, h.model, tt.want, "o opens the full diff in GitLab")
		})
	}
}

func TestChangesProviderTextCannotEscape(t *testing.T) {
	hostile := "x\x1b]8;;https://evil.example.com\x1b\\link\x1b]8;;\x1b\\\x1b[2J\x1bP+q\x1b\\\x07\u009b31m\U0010EEEE"
	changes := designChanges()
	changes.Files[0].NewPath = "src/" + hostile + ".php"
	changes.Files[0].Hunks[0].Lines[4].Text = hostile
	changes.Files[0].Hunks[0].Header = "@@ -80,9 +80,11 @@ " + hostile
	h := changesHarness(t, changes)
	h.openCartChanges()
	h.press("s")

	for _, view := range []string{h.model.View().Content} {
		requireOnlySGR(t, view)
	}

	h.press("s")
	requireOnlySGR(t, h.model.View().Content)
}

func requireOnlySGR(t *testing.T, view string) {
	t.Helper()

	for _, bad := range []string{"\x1b]", "\x1bP", "\x1b_", "\x1b[2J", "\x07", "\u009b", "\U0010EEEE"} {
		if strings.Contains(view, bad) {
			t.Fatalf("view contains %q", bad)
		}
	}
}

func TestChangesFitSmallPanes(t *testing.T) {
	states := []struct {
		name string
		keys []string
		data forge.Changes
		err  error
	}{
		{name: "unified", keys: []string{"down"}},
		{name: "thread", keys: downs(promoThreadRow, "enter")},
		{name: "split", keys: []string{"s"}},
		{name: "binary", keys: []string{"["}},
		{name: "large", keys: []string{"]"}, data: largeChanges()},
		{name: "truncated", data: truncatedChanges()},
		{name: "error", err: errors.New("glab: 500 Internal Server Error")},
	}

	for _, state := range states {
		for _, size := range [][2]int{{60, 16}, {40, 10}} {
			t.Run(state.name+" "+strconv.Itoa(size[0]), func(t *testing.T) {
				data := state.data

				if data.Files == nil {
					data = designChanges()
				}

				h := changesHarness(t, data)
				h.provider.changesErr = state.err
				h.openCart()
				h.deliver(h.deliver(h.press("4")))
				h.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})

				for _, key := range state.keys {
					h.deliver(h.press(key))
				}

				if lines := strings.Split(viewText(h.model), "\n"); len(lines) > size[1] {
					t.Fatalf("%d lines in a %d-line pane:\n%s", len(lines), size[1], viewText(h.model))
				}

				for _, line := range strings.Split(viewText(h.model), "\n")[:size[1]-1] {
					if width := ansiWidth(line); width > size[0] {
						t.Fatalf("line is %d wide in a %d-column pane:\n%s", width, size[0], viewText(h.model))
					}
				}
			})
		}
	}
}

func downs(count int, then ...string) []string {
	keys := make([]string, 0, count+len(then))

	for range count {
		keys = append(keys, "down")
	}

	return append(keys, then...)
}

func TestChangesThreadsAnchorOnlyOnTheirSide(t *testing.T) {
	changes := designChanges()
	h := changesHarness(t, changes)
	detail := designDetail()
	detail.Threads = append(detail.Threads, forge.Thread{
		Resolvable: true, File: "src/Cart/PromoCodeService.php", Line: 86, OldSide: true, URL: threadURL(20),
		Notes: []forge.Note{note("carol", 0, "Why drop this here?")},
	})
	h.provider.details[cartRef] = detail
	h.openCartChanges()
	h.pressTimes("down", 7)

	requireView(t, h.model, "✎ 1 ▸")

	if row := fileRows(changes.Files[0])[7]; rowLine(changes.Files[0], row).OldNo != 86 {
		t.Fatalf("row 7 is %+v, want old line 86", rowLine(changes.Files[0], row))
	}
}

// requireSpacedView compares with runs of spaces collapsed, for rows whose padding follows the pane width.
func requireSpacedView(t *testing.T, m *Model, wants ...string) {
	t.Helper()
	view := strings.Join(strings.Fields(viewText(m)), " ")

	for _, want := range wants {
		if !strings.Contains(view, want) {
			t.Fatalf("view misses %q:\n%s", want, viewText(m))
		}
	}
}

func TestChangesRefreshKeepsThePlaceAndStaysLazy(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.openCartChanges()
	h.press("]")
	h.pressTimes("down", 3)

	h.deliver(h.press("r"))

	if len(h.provider.changesCalls) != 2 || h.model.detail.diff.file != 1 || h.model.detail.diff.cursor != 3 {
		t.Fatalf("after r: %d loads, file %d, cursor %d; want 2, 1, 3", len(h.provider.changesCalls), h.model.detail.diff.file, h.model.detail.diff.cursor)
	}

	h.press("1")
	h.deliver(h.press("r"))

	if len(h.provider.changesCalls) != 2 {
		t.Errorf("r in the Overview reloaded the changes: %d loads", len(h.provider.changesCalls))
	}
}

func TestKittyDrawsTheChangesImage(t *testing.T) {
	h := changesHarness(t, designChanges())
	h.model.images.herdr = true
	h.send(uv.KittyGraphicsEvent{Options: kitty.Options{ID: 7577}, Payload: []byte("OK")})
	h.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks, CellWidth: 8, CellHeight: 16})
	h.openCartChanges()

	uploaded := ""

	for _, msg := range h.press("[") {
		uploaded += rawOutput(h.send(msg))
	}

	if !strings.Contains(uploaded, "a=T") {
		t.Fatalf("binary image not uploaded: %q", uploaded[:min(len(uploaded), 60)])
	}

	if view := h.model.View().Content; !strings.Contains(view, string(kitty.Placeholder)) {
		t.Fatal("binary image not drawn with placeholders")
	}

	if deleted := rawOutput(h.press("]")); !strings.Contains(deleted, "a=d") {
		t.Fatalf("leaving the image sent %q, want it deleted", deleted)
	}
}
