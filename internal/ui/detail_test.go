package ui

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/theme"
)

const designDescription = `## What

Cart totals were not refreshed after a promo code was removed, so checkout kept showing the old discount.

## How

- recalculate the totals in ` + "`PromoCodeService::remove()`" + `
- [x] unit tests for the cart totals
- [ ] update the API docs
`

var (
	shopRef = forge.Ref{Repo: "acme/shop", Number: 412}
	cartRef = forge.Ref{Repo: "acme/cart", Number: 409}
)

func designDetail() forge.Detail {
	item := designPage().Items[1]
	item.CreatedAt = startTime.Add(-50 * time.Hour)

	return forge.Detail{
		ChangeRequest: item,
		Assignees:     []forge.User{{Username: "alice"}},
		Description:   designDescription,
		Labels:        []string{"bug", "cart"},
		Diverged:      true,
		Commits:       5,
		Threads:       designThreads(),
		Pipeline:      designPipeline(),
	}
}

func note(author string, age time.Duration, body string) forge.Note {
	return forge.Note{Author: forge.User{Username: author}, Body: body, CreatedAt: startTime.Add(-age)}
}

func systemNote(body string) forge.Note {
	systemNote := note("alice", 30*time.Hour, body)
	systemNote.System = true

	return systemNote
}

func threadURL(id int) string {
	return "https://gitlab.example.com/acme/cart/-/merge_requests/409#note_" + strconv.Itoa(id)
}

func designThreads() []forge.Thread {
	day := 24 * time.Hour

	return []forge.Thread{
		{Resolvable: true, File: "src/Cart/PromoCodeService.php", Line: 88, URL: threadURL(1), Notes: []forge.Note{
			note("bob", day, "This runs inside the transaction. If recalculate() throws, the promo code is removed but the totals are not. Can we move it after commit?"),
			note("alice", day, "Good catch, moving it after commit."),
		}},
		{Resolvable: true, File: "src/Http/CartController.php", Line: 142, URL: threadURL(2), Notes: []forge.Note{
			note("bob", day, "Should this return 409 instead of 400 when the promo code is already gone?"),
		}},
		{Resolvable: true, Resolved: true, URL: threadURL(3), Notes: []forge.Note{
			note("bob", 2*day, "Can we add a test for removing one of several promo codes?"),
			note("alice", 2*day, "Added in `3f2a1c9`."),
		}},
		{URL: threadURL(4), Notes: []forge.Note{systemNote("added 1 commit")}},
		{Resolvable: true, File: "tests/Cart/PromoCodeServiceTest.php", URL: threadURL(5), Notes: []forge.Note{
			note("bob", day, "A data provider would keep these cases short."),
		}},
		{Resolvable: true, Resolved: true, File: "src/Cart/Totals.php", Line: 31, URL: threadURL(6), Notes: []forge.Note{
			note("bob", 2*day, "Rounding should happen once, at the end."),
			note("alice", 2*day, "Done."),
		}},
		{URL: threadURL(7), Notes: []forge.Note{systemNote("requested review from @bob")}},
		{Resolvable: true, URL: threadURL(8), Notes: []forge.Note{
			note("bob", day, "Please add the ticket to the changelog."),
		}},
		{Resolvable: true, Resolved: true, File: "src/Cart/Cart.php", Line: 54, URL: threadURL(9), Notes: []forge.Note{
			note("bob", 2*day, "Unused import."),
		}},
		{URL: threadURL(10), Notes: []forge.Note{systemNote("marked this merge request as ready")}},
		{URL: threadURL(11), Notes: []forge.Note{systemNote("changed the description")}},
	}
}

func jobURL(id int) string {
	return "https://gitlab.example.com/acme/cart/-/jobs/" + strconv.Itoa(88000+id)
}

func designPipeline() *forge.Pipeline {
	return &forge.Pipeline{
		ID: "20517", Status: forge.PipelineFailed, Duration: 6*time.Minute + 41*time.Second, SHA: "9e4b7d2c", CreatedAt: startTime.Add(-25 * time.Hour),
		User: forge.User{Username: "alice"},
		Stages: []forge.Stage{
			{Name: "build", Status: forge.PipelinePassed, Jobs: []forge.Job{
				{Name: "composer-install", Status: forge.PipelinePassed, Duration: 48 * time.Second, URL: jobURL(1)},
				{Name: "docker-build", Status: forge.PipelinePassed, Duration: 112 * time.Second, URL: jobURL(2)},
			}},
			{Name: "test", Status: forge.PipelineFailed, Jobs: []forge.Job{
				{Name: "phpunit", Status: forge.PipelineFailed, Duration: 190 * time.Second, URL: jobURL(3)},
				{Name: "phpstan", Status: forge.PipelinePassed, Duration: 65 * time.Second, URL: jobURL(4)},
				{Name: "phpcs", Status: forge.PipelinePassed, Duration: 22 * time.Second, URL: jobURL(5)},
			}},
			{Name: "deploy", Status: forge.PipelineCanceled, Jobs: []forge.Job{{Name: "deploy-staging", Status: forge.PipelineSkipped, URL: jobURL(6)}}},
		},
	}
}

func shopDetail() forge.Detail {
	return forge.Detail{ChangeRequest: designPage().Items[0], Description: "Adds a stock filter.", Commits: 2}
}

func detailHarness(t *testing.T) *harness {
	t.Helper()
	provider := &fakeProvider{
		me:      forge.User{Username: "alice"},
		pages:   []forge.Page{designPage()},
		details: map[forge.Ref]forge.Detail{cartRef: designDetail(), shopRef: shopDetail()},
	}
	h := newHarness(t, provider)
	h.startLoaded()

	return h
}

func (h *harness) openCart() {
	h.t.Helper()
	h.press("down")
	h.deliver(h.press("enter"))

	if !h.model.viewingDetail(cartRef) || h.model.detail.data == nil {
		h.t.Fatalf("cart detail not shown: screen %s", h.model.screen)
	}
}

func TestDetailOverviewGolden(t *testing.T) {
	h := detailHarness(t)
	h.openCart()

	requireGolden(t, h.model)
}

func TestDetailOverviewShowsDesignTexts(t *testing.T) {
	h := detailHarness(t)
	h.openCart()

	view := viewText(h.model)
	want := []string{
		"● open  !409  fix: refresh cart totals after promo code removal (SHOP-877)",
		"updated 1d ago",
		"acme/cart · fix/SHOP-877-promo-totals → master · by @alice · opened 2d ago",
		"assignee @alice · reviewer @bob pending · labels bug cart",
		" 1 Overview   2 Discussions 4 open   3 Pipeline ✗ failed ",
		"Merge      ✗ conflicts with master",
		"           diverged from master · rebase locally or in GitLab",
		"Pipeline   ✗ failed at test · phpunit · 6m 41s",
		"           press 3 for the jobs",
		"Approvals  0 of 1 required · @bob pending",
		"Threads    3 of 7 resolved · 4 open",
		"           press 2 for the threads",
		"Changes    +92 −18 · 4 files · 5 commits",
		"Can't merge: conflicts, 1 approval missing",
		"DESCRIPTION",
		"## What",
		"[x] unit tests for the cart totals",
		"1-4 section · ↑↓ scroll · o browser · y copy url · r refresh · esc back",
	}

	for _, text := range want {
		if !strings.Contains(view, text) {
			t.Errorf("view misses %q:\n%s", text, view)
		}
	}
}

func TestDetailFetchesOnceAndCaches(t *testing.T) {
	h := detailHarness(t)
	h.openCart()
	h.press("esc")

	if h.model.screen != screenList || h.model.list.selected != 1 {
		t.Fatalf("esc did not return to the list: screen %s, selected %d", h.model.screen, h.model.list.selected)
	}

	msgs := h.press("enter")

	if len(msgs) != 0 || len(h.provider.detailCalls) != 1 {
		t.Fatalf("cache hit fetched again: %d calls, %d msgs", len(h.provider.detailCalls), len(msgs))
	}

	if h.model.detail.data == nil || !strings.Contains(viewText(h.model), "Merge      ✗ conflicts with master") {
		t.Fatalf("cached detail not shown:\n%s", viewText(h.model))
	}
}

func TestListRefreshDropsStaleCachedDetail(t *testing.T) {
	tests := []struct {
		name      string
		change    func(item *forge.ChangeRequest)
		wantCalls int
	}{
		{name: "unchanged item keeps the cache", change: func(*forge.ChangeRequest) {}, wantCalls: 1},
		{name: "newer update refetches", change: func(item *forge.ChangeRequest) { item.UpdatedAt = item.UpdatedAt.Add(time.Minute) }, wantCalls: 2},
		{name: "new pipeline status refetches", change: func(item *forge.ChangeRequest) { item.PipelineStatus = forge.PipelinePassed }, wantCalls: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := detailHarness(t)
			h.openCart()
			h.press("esc")
			page := designPage()
			tt.change(&page.Items[1])
			h.provider.pages = []forge.Page{page}
			h.deliver(h.press("r"))
			h.deliver(h.press("enter"))

			if len(h.provider.detailCalls) != tt.wantCalls {
				t.Fatalf("detail calls %d, want %d", len(h.provider.detailCalls), tt.wantCalls)
			}
		})
	}
}

func TestPreviewIgnoresCachedPipelineOfAnotherStatus(t *testing.T) {
	h := detailHarness(t)
	h.openCart()
	h.press("esc")
	h.model.list.page.Items[1].PipelineStatus = forge.PipelinePassed

	view := viewText(h.model)

	if !strings.Contains(view, "Pipeline   ✓ passed") || strings.Contains(view, "at test") || strings.Contains(view, "6m 41s") {
		t.Fatalf("preview mixes the fresh status with the cached pipeline:\n%s", view)
	}
}

func TestDetailErrorAfterEscIsDropped(t *testing.T) {
	h := detailHarness(t)
	h.provider.detailErr = errors.New("glab api graphql timed out after 15s")
	h.press("down")
	msgs := h.press("enter")
	h.press("esc")
	h.deliver(msgs)

	if h.model.screen != screenList || h.model.detail != nil || h.model.status.text != "" {
		t.Fatalf("late detail error leaked: screen %s, status %q", h.model.screen, h.model.status.text)
	}

	if _, cached := h.model.details[cartRef]; cached {
		t.Fatal("failed detail was cached")
	}
}

func TestDetailLoadingShowsSeedHeader(t *testing.T) {
	h := detailHarness(t)
	h.press("down")
	msgs := h.press("enter")

	if countMsgs[response[detailResult]](msgs) != 1 || h.provider.detailCalls[0] != cartRef {
		t.Fatalf("enter did not request the detail: %v", h.provider.detailCalls)
	}

	view := viewText(h.model)

	for _, text := range []string{"!409  fix: refresh cart totals", "Loading !409 · acme/cart", "1-4 section · o browser"} {
		if !strings.Contains(view, text) {
			t.Errorf("loading view misses %q:\n%s", text, view)
		}
	}
}

func TestDetailRefetchReplacesData(t *testing.T) {
	h := detailHarness(t)
	h.openCart()

	updated := designDetail()
	updated.Title = "fix: refresh cart totals (SHOP-877)"
	h.provider.details[cartRef] = updated
	msgs := h.press("r")

	if len(h.provider.detailCalls) != 2 {
		t.Fatalf("r did not refetch: %d calls", len(h.provider.detailCalls))
	}

	if !strings.Contains(viewText(h.model), "refreshing…") {
		t.Fatalf("refetch not shown in the header:\n%s", viewText(h.model))
	}

	h.deliver(msgs)

	if h.model.detail.data.Title != updated.Title || h.model.details[cartRef].Title != updated.Title {
		t.Fatalf("refetch did not replace the data: %q", h.model.detail.data.Title)
	}
}

func TestDetailErrorShownInsidePane(t *testing.T) {
	h := detailHarness(t)
	h.provider.detailErr = errors.New("glab api graphql timed out after 15s")
	h.press("down")
	h.deliver(h.press("enter"))

	view := viewText(h.model)

	for _, text := range []string{"!409  fix: refresh cart totals", "✗ Can't load !409", "glab api graphql timed out after 15s", "r retry · esc back"} {
		if !strings.Contains(view, text) {
			t.Errorf("error view misses %q:\n%s", text, view)
		}
	}

	if h.model.loadErr != nil || h.model.list.refreshErr != nil {
		t.Fatalf("detail error leaked into the list: %v %v", h.model.loadErr, h.model.list.refreshErr)
	}

	h.provider.detailErr = nil
	h.deliver(h.press("r"))

	if h.model.detail.err != nil || h.model.detail.data == nil {
		t.Fatalf("retry did not load the detail: %v", h.model.detail.err)
	}
}

func TestDetailRefreshFailureKeepsData(t *testing.T) {
	h := detailHarness(t)
	h.openCart()
	h.provider.detailErr = errors.New("network down")
	h.deliver(h.press("r"))

	if h.model.detail.data == nil || h.model.detail.err != nil {
		t.Fatalf("refresh failure dropped the data: %v", h.model.detail.err)
	}

	if !strings.Contains(viewText(h.model), "Can't refresh !409: network down") {
		t.Fatalf("refresh failure not in the status line:\n%s", viewText(h.model))
	}
}

func TestDetailPartialShowsDataAndStatus(t *testing.T) {
	h := detailHarness(t)
	h.provider.detailErr = forge.PartialError{Messages: []string{"pipeline unavailable"}}
	h.openCart()

	if !strings.Contains(viewText(h.model), "pipeline unavailable") {
		t.Fatalf("partial error not shown:\n%s", viewText(h.model))
	}
}

func TestDetailStaleResponseDropped(t *testing.T) {
	h := detailHarness(t)
	h.press("down")
	cartMsgs := h.press("enter")
	h.press("esc")
	h.press("up")
	shopMsgs := h.press("enter")

	if h.provider.detailCtx[0].Err() == nil {
		t.Fatal("opening another detail did not cancel the first request")
	}

	h.deliver(cartMsgs)

	if _, cached := h.model.details[cartRef]; cached || h.model.detail.data != nil {
		t.Fatal("stale detail response was applied")
	}

	h.deliver(shopMsgs)

	if !h.model.viewingDetail(shopRef) || h.model.detail.data == nil {
		t.Fatal("current detail response not applied")
	}
}

func TestDetailResponseAfterEscFillsPreview(t *testing.T) {
	h := detailHarness(t)
	h.press("down")
	msgs := h.press("enter")
	h.press("esc")
	h.deliver(msgs)

	if h.model.screen != screenList {
		t.Fatalf("late response changed the screen to %s", h.model.screen)
	}

	view := viewText(h.model)

	for _, text := range []string{"Pipeline   ✗ failed at test · 6m 41s", "What Cart totals were not refreshed after a"} {
		if !strings.Contains(view, text) {
			t.Errorf("preview misses %q:\n%s", text, view)
		}
	}
}

func TestPreviewWithoutDetailShowsListFields(t *testing.T) {
	h := detailHarness(t)
	h.press("down")

	view := viewText(h.model)

	if !strings.Contains(view, "Pipeline   ✗ failed") || strings.Contains(view, "failed at") || strings.Contains(view, "Cart totals") {
		t.Fatalf("preview shows detail parts without a cached detail:\n%s", view)
	}
}

func TestDetailSectionKeys(t *testing.T) {
	h := detailHarness(t)
	h.openCart()

	h.press("2")

	if h.model.detail.section != sectionDiscussions || strings.Contains(viewText(h.model), "↑↓ scroll") {
		t.Fatalf("2 did not switch to discussions: %d", h.model.detail.section)
	}

	h.press("3")

	if h.model.detail.section != sectionPipeline {
		t.Fatalf("3 did not switch to pipeline: %d", h.model.detail.section)
	}

	h.press("4")

	if h.model.detail.section != sectionChanges || h.model.state.ActiveTab != "assigned" {
		t.Fatalf("4 did not switch to changes, or switched the list tab: %d", h.model.detail.section)
	}

	h.press("1")

	if h.model.detail.section != sectionOverview {
		t.Fatalf("1 did not switch to overview: %d", h.model.detail.section)
	}
}

func TestDetailScrollsDescription(t *testing.T) {
	h := detailHarness(t)
	h.openCart()
	h.send(tea.WindowSizeMsg{Width: 140, Height: 12})

	if h.model.detail.description.AtBottom() {
		t.Fatal("description fits, test needs a smaller terminal")
	}

	h.press("down")
	h.press("down")

	if h.model.detail.description.YOffset() != 2 {
		t.Fatalf("down did not scroll: offset %d", h.model.detail.description.YOffset())
	}

	h.press("up")

	if h.model.detail.description.YOffset() != 1 {
		t.Fatalf("up did not scroll: offset %d", h.model.detail.description.YOffset())
	}
}

func TestDetailRewrapsDescriptionOnResize(t *testing.T) {
	h := detailHarness(t)
	h.openCart()
	before := h.model.detail.descriptionWidth
	h.send(tea.WindowSizeMsg{Width: 120, Height: 40})

	if h.model.detail.descriptionWidth == before {
		t.Fatalf("description not re-rendered for the new width %d", before)
	}
}

func TestDetailOpenInBrowser(t *testing.T) {
	h := detailHarness(t)
	h.openCart()

	opened := h.recordOpener()
	h.press("o")

	if len(*opened) != 1 || (*opened)[0] != designDetail().URL {
		t.Fatalf("o opened %+v", *opened)
	}
}

func TestDetailHelpAndQuit(t *testing.T) {
	h := detailHarness(t)
	h.openCart()
	h.press("?")

	if !h.model.help.open {
		t.Fatal("? did not open help in the detail view")
	}

	h.press("esc")

	if h.model.help.open || h.model.screen != screenDetail {
		t.Fatal("esc in help left the detail view")
	}

	msgs := h.press("q")

	if countMsgs[tea.QuitMsg](msgs) != 1 {
		t.Fatalf("q did not quit: %v", msgs)
	}
}

func TestEnterOnCappedFooterDoesNothing(t *testing.T) {
	h := loadedHarness(t, cappedPage())

	for range len(cappedPage().Items) {
		h.press("down")
	}

	h.press("enter")

	if h.model.screen != screenList || len(h.provider.detailCalls) != 0 {
		t.Fatalf("enter on the footer opened a detail: %s", h.model.screen)
	}
}

func TestDetailWithoutPipelineOrDescription(t *testing.T) {
	h := detailHarness(t)
	h.deliver(h.press("enter"))

	view := viewText(h.model)

	for _, text := range []string{"Pipeline   ✓ passed", "Approvals  2 of 2 required · @bob approved", "Threads    2 of 2 resolved", "assignee none"} {
		if !strings.Contains(view, text) {
			t.Errorf("view misses %q:\n%s", text, view)
		}
	}

	if strings.Contains(view, "Can't merge") || strings.Contains(view, "press 3") || strings.Contains(view, "labels") {
		t.Fatalf("view shows parts the detail does not have:\n%s", view)
	}
}

func TestMergeNote(t *testing.T) {
	m := New(Config{Drivers: providerDrivers(&fakeProvider{}), Palette: theme.Mocha()})
	tests := []struct {
		name   string
		detail forge.Detail
		want   string
	}{
		{name: "clean", detail: forge.Detail{}, want: ""},
		{name: "diverged only", detail: forge.Detail{ChangeRequest: forge.ChangeRequest{TargetBranch: "main"}, Diverged: true}, want: "diverged from main"},
		{name: "needs rebase", detail: forge.Detail{NeedsRebase: true}, want: "rebase locally or in GitLab"},
		{name: "diverged with conflicts", detail: forge.Detail{ChangeRequest: forge.ChangeRequest{TargetBranch: "main", HasConflicts: true}, Diverged: true}, want: "diverged from main · rebase locally or in GitLab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := m.mergeNote(tt.detail); got != tt.want {
				t.Fatalf("mergeNote = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPipelineSummary(t *testing.T) {
	m := New(Config{Drivers: providerDrivers(&fakeProvider{}), Palette: theme.Mocha()})
	passed := &forge.Pipeline{Status: forge.PipelinePassed, Duration: 4*time.Minute + 2*time.Second}
	failedNoJob := &forge.Pipeline{Status: forge.PipelineFailed, Stages: []forge.Stage{{Name: "lint", Status: forge.PipelineFailed}}}
	tests := []struct {
		name     string
		status   forge.PipelineStatus
		pipeline *forge.Pipeline
		withJob  bool
		want     string
	}{
		{name: "no pipeline", status: forge.PipelineNone, want: "– no CI"},
		{name: "list only", status: forge.PipelineFailed, want: "✗ failed"},
		{name: "failed with job", status: forge.PipelineFailed, pipeline: designPipeline(), withJob: true, want: "✗ failed at test · phpunit · 6m 41s"},
		{name: "failed preview", status: forge.PipelineFailed, pipeline: designPipeline(), want: "✗ failed at test · 6m 41s"},
		{name: "failed stage without failed job", status: forge.PipelineFailed, pipeline: failedNoJob, withJob: true, want: "✗ failed at lint"},
		{name: "passed", status: forge.PipelinePassed, pipeline: passed, withJob: true, want: "✓ passed · 4m 02s"},
		{name: "passed status never says failed at", status: forge.PipelinePassed, pipeline: designPipeline(), withJob: true, want: "✓ passed · 6m 41s"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stripANSI(m.pipelineSummary(tt.status, tt.pipeline, tt.withJob))

			if got != tt.want {
				t.Fatalf("pipelineSummary = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCantMergeBannerWraps(t *testing.T) {
	m := New(Config{Drivers: providerDrivers(&fakeProvider{}), Palette: theme.Mocha()})
	lines := m.cantMergeBanner([]string{"conflicts", "failed pipeline", "1 approval missing", "4 open threads"}, 40)

	if len(lines) != 3 {
		t.Fatalf("banner lines = %d, want 3: %q", len(lines), lines)
	}

	for _, line := range lines {
		if lipgloss.Width(line) != 40 {
			t.Fatalf("banner line width %d, want 40: %q", lipgloss.Width(line), stripANSI(line))
		}
	}

	if !strings.HasPrefix(stripANSI(lines[0]), " Can't merge: conflicts,") {
		t.Fatalf("banner starts with %q", stripANSI(lines[0]))
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want string
	}{
		{in: 0, want: "0s"},
		{in: 48 * time.Second, want: "48s"},
		{in: 65 * time.Second, want: "1m 05s"},
		{in: 6*time.Minute + 41*time.Second, want: "6m 41s"},
		{in: 2*time.Hour + 3*time.Minute + 10*time.Second, want: "2h 03m"},
	}

	for _, tt := range tests {
		if got := formatDuration(tt.in); got != tt.want {
			t.Errorf("formatDuration(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestReviewStateText(t *testing.T) {
	tests := []struct {
		reviewer forge.Reviewer
		want     string
	}{
		{reviewer: forge.Reviewer{State: forge.ReviewPending}, want: "pending"},
		{reviewer: forge.Reviewer{State: forge.ReviewStarted}, want: "reviewing"},
		{reviewer: forge.Reviewer{State: forge.ReviewReviewed}, want: "reviewed"},
		{reviewer: forge.Reviewer{State: forge.ReviewChangesRequested}, want: "requested changes"},
		{reviewer: forge.Reviewer{State: forge.ReviewApproved}, want: "approved"},
		{reviewer: forge.Reviewer{State: forge.ReviewPending, Approved: true}, want: "approved"},
	}

	for _, tt := range tests {
		if got := reviewStateWord(tt.reviewer); got != tt.want {
			t.Errorf("reviewStateWord(%+v) = %q, want %q", tt.reviewer, got, tt.want)
		}
	}
}

func TestPeopleFieldPlural(t *testing.T) {
	m := New(Config{Drivers: providerDrivers(&fakeProvider{}), Palette: theme.Mocha()})

	if got := stripANSI(m.peopleField("assignee", "assignees", []string{"@alice", "@bob"})); got != "assignees @alice, @bob" {
		t.Fatalf("peopleField = %q", got)
	}
}

func TestPlainDescription(t *testing.T) {
	got := plainDescription("## What\n\n> quoted\nplain   text\n\n")

	if got != "What quoted plain   text" {
		t.Fatalf("plainDescription = %q", got)
	}
}

func TestPreviewExcerptTruncates(t *testing.T) {
	h := detailHarness(t)
	long := shopDetail()
	long.Description = strings.Repeat("word ", 200)
	h.model.details[shopRef] = long

	excerpt := h.model.previewExcerpt(designPage().Items[0], 20)

	if len(excerpt) != previewExcerptLines+1 || !strings.HasSuffix(stripANSI(excerpt[len(excerpt)-1]), "…") {
		t.Fatalf("excerpt = %q", excerpt)
	}
}

func TestMarkdownStyleUsesPalette(t *testing.T) {
	m := New(Config{Drivers: providerDrivers(&fakeProvider{}), Palette: theme.Mocha()})
	heading := m.styles.markdown.Heading.Color
	code := m.styles.markdown.Code.Color

	if heading == nil || *heading != "#cba6f7" || code == nil || *code != "#fab387" {
		t.Fatalf("markdown colours: heading %v, code %v", heading, code)
	}

	if hexColor(lipgloss.NoColor{}) != nil || hexColor(nil) != nil {
		t.Fatal("reset colours must leave the markdown colour unset")
	}
}

func TestEmptyDescription(t *testing.T) {
	m := New(Config{Drivers: providerDrivers(&fakeProvider{}), Palette: theme.Mocha()})

	if got := stripANSI(m.renderMarkdown("  \n", 40)); got != "No description" {
		t.Fatalf("renderMarkdown = %q", got)
	}
}
