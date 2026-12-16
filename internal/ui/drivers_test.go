package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/store"
)

const githubPullURL = "https://github.com/acme/shop/pull/12"

var githubPullRef = forge.Ref{Repo: "acme/shop", Number: 12}

type switchRecorder struct {
	ids []string
	err error
}

func (r *switchRecorder) record(id string) error {
	r.ids = append(r.ids, id)

	return r.err
}

type driversHarness struct {
	*harness
	gitlab   *fakeProvider
	github   *fakeProvider
	switches *switchRecorder
	savers   map[string]*fakeSaver
}

func githubPage() forge.Page {
	items := []forge.ChangeRequest{{
		Ref: githubPullRef, Title: "feat: show stock badges (SHOP-1190)", URL: githubPullURL, State: forge.StateOpen,
		Author:       forge.User{Username: "alice"},
		Reviewers:    []forge.Reviewer{{User: forge.User{Username: "bob"}, State: forge.ReviewApproved, Approved: true}, {User: forge.User{Username: "carol"}, State: forge.ReviewPending}},
		SourceBranch: "feature/SHOP-1190-stock-badges", TargetBranch: "main", UpdatedAt: startTime.Add(-30 * time.Minute),
		Merge: forge.MergeApproval, PipelineStatus: forge.PipelineRunning, ApprovalsGiven: 1, ApprovalsRequired: 2, Comments: 3,
		ThreadsResolved: 1, ThreadsResolvable: 2, Additions: 48, Deletions: 6, Files: 3,
	}}

	return forge.Page{Items: items, Total: len(items), TabCounts: map[string]int{"assigned": 1, "review": 0, "authored": 1, "custom": 0}}
}

func githubDetail(pipelineID string) forge.Detail {
	item := githubPage().Items[0]
	item.CreatedAt = startTime.Add(-5 * time.Hour)

	return forge.Detail{
		ChangeRequest: item,
		Description:   "Adds stock badges to the product list.",
		Pipeline: &forge.Pipeline{
			ID: pipelineID, Status: forge.PipelineRunning, SHA: "4c1f0e9a7b", CreatedAt: startTime.Add(-20 * time.Minute),
			Stages: []forge.Stage{
				{Name: "ci", Status: forge.PipelinePassed, Jobs: []forge.Job{{Name: "lint", Status: forge.PipelinePassed, Duration: 40 * time.Second}}},
				{Name: "e2e", Status: forge.PipelineRunning, Jobs: []forge.Job{{Name: "playwright", Status: forge.PipelineRunning}}},
			},
		},
	}
}

func newDriversHarness(t *testing.T, active string, mutate ...func([]Driver)) *driversHarness {
	t.Helper()
	gitlab := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}, links: map[string]forge.Ref{cartURL: cartRef}, details: map[forge.Ref]forge.Detail{cartRef: designDetail()}}
	github := &fakeProvider{terms: githubTerms, me: forge.User{Username: "alice"}, pages: []forge.Page{githubPage()}, links: map[string]forge.Ref{githubPullURL: githubPullRef}, details: map[forge.Ref]forge.Detail{githubPullRef: githubDetail("")}}
	dh := &driversHarness{
		harness:  &harness{t: t, provider: gitlab, saver: &fakeSaver{}, clock: &fakeClock{now: startTime}},
		gitlab:   gitlab,
		github:   github,
		switches: &switchRecorder{},
		savers:   map[string]*fakeSaver{"gitlab": {}, "github": {}},
	}
	drivers := []Driver{
		{ID: "github", Terms: githubTerms, Provider: github, Host: "github.com", State: store.Default(), Saver: dh.savers["github"]},
		{ID: "gitlab", Terms: gitlabTerms, Provider: gitlab, Host: "gitlab.example.com", State: store.Default(), Saver: dh.savers["gitlab"]},
	}

	for _, change := range mutate {
		change(drivers)
	}

	dh.start(Config{Drivers: drivers, Active: active, OnSwitch: dh.switches.record})

	return dh
}

func (h *driversHarness) settle(msgs []tea.Msg) {
	for len(msgs) > 0 {
		msgs = h.deliver(msgs)
	}
}

func TestStartsWithTheActiveDriver(t *testing.T) {
	h := newDriversHarness(t, "gitlab")
	h.settle(h.init())

	requireView(t, h.model, "GitLab MRs", "gitlab.example.com · @alice", "r refresh · ? help · d GitHub · q close")

	if h.github.meCalls != 0 || h.gitlab.meCalls != 1 || len(h.switches.ids) != 0 {
		t.Fatalf("me calls github %d gitlab %d, switches %v", h.github.meCalls, h.gitlab.meCalls, h.switches.ids)
	}
}

func TestUnknownActiveDriverFallsBackToTheFirst(t *testing.T) {
	h := newDriversHarness(t, "gitea")

	if h.model.terms.Name != "GitHub" {
		t.Fatalf("active driver %q, want the first one", h.model.terms.Name)
	}
}

func TestSwitchKeyTogglesDriverAndKeepsEachState(t *testing.T) {
	h := newDriversHarness(t, "gitlab")
	h.settle(h.init())
	h.settle(h.press("2"))
	gitlabQueries := len(h.gitlab.queries)

	h.settle(h.press("d"))

	requireView(t, h.model, "GitHub PRs", "github.com · @alice", "feat: show stock badges", "d GitLab")

	if !slices.Equal(h.switches.ids, []string{"github"}) {
		t.Fatalf("switches %v, want github", h.switches.ids)
	}

	if h.model.state.ActiveTab != filter.TabAssigned || h.github.meCalls != 1 || len(h.github.queries) != 1 {
		t.Fatalf("GitHub tab %s, me calls %d, queries %d; want its own fresh state loaded", h.model.state.ActiveTab, h.github.meCalls, len(h.github.queries))
	}

	h.settle(h.press("3"))
	h.settle(h.press("d"))

	if !slices.Equal(h.switches.ids, []string{"github", "gitlab"}) || h.model.terms.Name != "GitLab" {
		t.Fatalf("switches %v, terms %s", h.switches.ids, h.model.terms.Name)
	}

	if h.model.state.ActiveTab != filter.TabReview || len(h.gitlab.queries) != gitlabQueries+1 {
		t.Fatalf("GitLab tab %s after switching back, queries %d; want its review tab reloaded", h.model.state.ActiveTab, len(h.gitlab.queries))
	}

	if saved := h.savers["github"].saved; len(saved) == 0 || saved[len(saved)-1].ActiveTab != filter.TabAuthored {
		t.Fatalf("GitHub saves %v, want its authored tab saved to its own store", saved)
	}

	if saved := h.savers["gitlab"].saved; len(saved) != 1 || saved[0].ActiveTab != filter.TabReview {
		t.Fatalf("GitLab saves %v, want only its own tab change", saved)
	}
}

func TestSwitchKeepsEachDriversSort(t *testing.T) {
	h := newDriversHarness(t, "gitlab")
	h.settle(h.init())
	h.press("f")
	h.focusSortRow()
	h.pressAll("right", "right")
	h.settle(h.press("enter"))

	h.settle(h.press("d"))

	if got := h.model.activeFilter().Sort; got != "" || h.github.queries[0].Order != forge.OrderUpdatedDesc {
		t.Fatalf("GitHub sort %q, query order %q; want its own default", got, h.github.queries[0].Order)
	}

	h.settle(h.press("d"))
	last := h.gitlab.queries[len(h.gitlab.queries)-1]

	if got := h.model.activeFilter().Sort; got != filter.SortCreatedDesc || last.Order != forge.OrderCreatedDesc {
		t.Fatalf("GitLab sort %q, query order %q after switching back; want created-desc", got, last.Order)
	}

	requireView(t, h.model, "sort created ↓", "1 Assigned to me*")
}

func TestSwitchDropsInFlightRequestsAndOverlays(t *testing.T) {
	h := newDriversHarness(t, "gitlab")
	h.settle(h.init())
	h.press("r")
	pending := h.gitlab.listContext[len(h.gitlab.listContext)-1]

	h.press("d")

	if pending.Err() == nil {
		t.Fatal("GitLab list request not cancelled by the switch")
	}

	if h.model.list.loaded || h.model.me.Username != "" || h.model.tabCounts != nil {
		t.Fatal("GitLab list, viewer or counts survived the switch")
	}
}

func TestSwitchKeyIgnoredInOverlaysAndDetail(t *testing.T) {
	h := newDriversHarness(t, "gitlab")
	h.settle(h.init())

	h.press("f")
	h.press("d")

	if h.model.terms.Name != "GitLab" {
		t.Fatal("filter form let the switch key through")
	}

	h.press("esc")
	h.press("down")
	h.settle(h.press("enter"))
	h.press("d")

	if h.model.terms.Name != "GitLab" || h.model.screen != screenDetail {
		t.Fatalf("detail switched driver: %s on %s", h.model.terms.Name, h.model.screen)
	}
}

func TestSwitchWarningShownWhenRenameFails(t *testing.T) {
	h := newDriversHarness(t, "gitlab")
	h.switches.err = errors.New("tab: rename failed")
	h.settle(h.init())

	h.settle(h.press("d"))

	requireView(t, h.model, "tab: rename failed")
}

func TestNoSwitchHintWithOneDriver(t *testing.T) {
	h := loadedHarness(t, designPage())

	h.press("d")

	if view := viewText(h.model); h.model.terms.Name != "GitLab" || containsAny(view, "d GitHub", "d GitLab") {
		t.Fatalf("single driver offered a switch:\n%s", view)
	}
}

func TestSetupScreenOffersTheSwitch(t *testing.T) {
	h := newDriversHarness(t, "gitlab", func(drivers []Driver) {
		drivers[1].Provider = nil
		drivers[1].SetupErr = errors.New(setupGlabMissing)
	})

	if cmd := h.model.Init(); h.model.screen != screenSetup || cmd != nil {
		t.Fatalf("screen %s, init %v; want the setup screen without requests", h.model.screen, cmd)
	}

	requireView(t, h.model, "glab not found", "press d for GitHub · any other key to close")
	h.settle(h.press("d"))

	if h.model.screen != screenList || h.model.terms.Name != "GitHub" || !h.model.list.loaded || !slices.Equal(h.switches.ids, []string{"github"}) {
		t.Fatalf("screen %s, terms %s, switches %v", h.model.screen, h.model.terms.Name, h.switches.ids)
	}

	h.settle(h.press("d"))
	requireView(t, h.model, "press d for GitHub · any other key to close")

	if countMsgs[tea.QuitMsg](h.press("x")) != 1 {
		t.Fatal("another key did not close the setup screen")
	}
}

func TestClockRestartsOnlyOnceAfterSetup(t *testing.T) {
	h := newDriversHarness(t, "gitlab", func(drivers []Driver) {
		drivers[1].Provider = nil
		drivers[1].SetupErr = errors.New(setupGlabMissing)
	})

	msgs := h.press("d")

	if countScheduled(msgs) != 1 {
		t.Fatalf("switch from setup scheduled %d clock ticks, want 1", countScheduled(msgs))
	}

	h.settle(msgs)
	h.settle(h.press("d"))
	h.send(clockTickMsg{})

	if msgs := h.press("d"); countScheduled(msgs) != 1 {
		t.Fatalf("second switch out of setup scheduled %d clock ticks, want 1", countScheduled(msgs))
	}
}

func TestErrorScreenOffersTheSwitch(t *testing.T) {
	h := newDriversHarness(t, "github")
	h.github.meErr = forge.ErrToolMissing
	h.deliver(h.deliver(h.init()))

	requireView(t, h.model, "✗ gh not found", "herdr-forge talks to GitHub through the gh CLI.", "brew install gh", "r retry · d GitLab · q close")
	h.settle(h.press("d"))

	if h.model.terms.Name != "GitLab" || !h.model.list.loaded {
		t.Fatalf("terms %s, loaded %v", h.model.terms.Name, h.model.list.loaded)
	}
}

func TestFatalSetupErrorHasNoSwitch(t *testing.T) {
	h := newDriversHarness(t, "gitlab")
	h.start(Config{Drivers: h.model.drivers, SetupErr: errors.New("config.toml: unknown driver")})

	requireView(t, h.model, "unknown driver", "press any key to close")

	if countMsgs[tea.QuitMsg](h.press("d")) != 1 {
		t.Fatal("d did not close a setup screen without a switch")
	}
}

func TestLinkSwitchesToTheDriverThatParsesIt(t *testing.T) {
	h := newDriversHarness(t, "gitlab")
	h.settle(h.init())

	h.settle(h.send(LinkRequest{URL: githubPullURL, FromPane: "w1:p1"}))

	if h.model.terms.Name != "GitHub" || !h.model.viewingDetail(githubPullRef) || !slices.Equal(h.github.detailCalls, []forge.Ref{githubPullRef}) {
		t.Fatalf("terms %s, screen %s, GitHub detail calls %v", h.model.terms.Name, h.model.screen, h.github.detailCalls)
	}

	if !slices.Equal(h.switches.ids, []string{"github"}) || len(h.gitlab.detailCalls) != 0 {
		t.Fatalf("switches %v, GitLab detail calls %v", h.switches.ids, h.gitlab.detailCalls)
	}

	h.press("esc")

	if h.model.screen != screenList || !h.model.list.loaded {
		t.Fatalf("back from the link: screen %s, loaded %v", h.model.screen, h.model.list.loaded)
	}
}

func TestLinkStaysOnTheActiveDriverWhenItParses(t *testing.T) {
	h := newDriversHarness(t, "gitlab")
	h.settle(h.init())

	h.settle(h.send(LinkRequest{URL: cartURL}))

	if h.model.terms.Name != "GitLab" || !h.model.viewingDetail(cartRef) || len(h.switches.ids) != 0 {
		t.Fatalf("terms %s, screen %s, switches %v", h.model.terms.Name, h.model.screen, h.switches.ids)
	}
}

func TestLinkNoDriverParses(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "foreign host", url: "https://git.other.org/acme/cart/-/merge_requests/409", want: "MR is on another GitLab host (git.other.org)"},
		{name: "other driver's host", url: "https://github.com/acme/shop/issues/3", want: "PR link not recognised: https://github.com/acme/shop/issues/3"},
		{name: "active driver's host", url: "https://gitlab.example.com/acme/cart/-/issues/3", want: "MR link not recognised: https://gitlab.example.com/acme/cart/-/issues/3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newDriversHarness(t, "gitlab")
			h.settle(h.init())

			h.settle(h.send(LinkRequest{URL: tt.url}))

			if h.model.terms.Name != "GitLab" || h.model.status.text != tt.want || len(h.switches.ids) != 0 {
				t.Fatalf("terms %s, status %q, switches %v", h.model.terms.Name, h.model.status.text, h.switches.ids)
			}
		})
	}
}

func TestStartupLinkPicksItsDriver(t *testing.T) {
	h := newDriversHarness(t, "gitlab")
	h.model.startLink = LinkRequest{URL: githubPullURL}

	h.settle(h.init())

	if h.model.terms.Name != "GitHub" || !h.model.viewingDetail(githubPullRef) || !slices.Equal(h.switches.ids, []string{"github"}) {
		t.Fatalf("terms %s, screen %s, switches %v", h.model.terms.Name, h.model.screen, h.switches.ids)
	}
}

func TestLinkLeavesTheSetupScreen(t *testing.T) {
	links := make(chan LinkRequest, 1)
	h := newDriversHarness(t, "gitlab", func(drivers []Driver) {
		drivers[1].Provider = nil
		drivers[1].SetupErr = errors.New(setupGlabMissing)
	})
	h.model.links = links
	links <- LinkRequest{URL: githubPullURL}
	close(links)

	h.settle(h.init())

	if h.model.terms.Name != "GitHub" || !h.model.viewingDetail(githubPullRef) {
		t.Fatalf("terms %s, screen %s; want the GitHub detail", h.model.terms.Name, h.model.screen)
	}
}

func TestGitHubListGolden(t *testing.T) {
	h := newDriversHarness(t, "github")
	h.settle(h.init())

	requireView(t, h.model, "GitHub PRs", "✓ 1", "needs approval", "review required · waiting for @carol", "d GitLab")
	requireGolden(t, h.model)
}

func TestGitHubChecksGolden(t *testing.T) {
	h := newDriversHarness(t, "github")
	h.settle(h.init())
	h.settle(h.press("enter"))
	h.press("3")

	requireView(t, h.model, "3 Checks", "Checks · ● running · feature/SHOP-1190-stock-badges @ 4c1f0e9 · started 20m ago")
	requireGolden(t, h.model)
}

func TestGitHubOverviewTexts(t *testing.T) {
	h := newDriversHarness(t, "github")
	h.settle(h.init())
	h.settle(h.press("enter"))

	requireView(t, h.model, "Checks", "review required · @bob approved, @carol pending", "Can't merge: review required")
}

func TestPipelineTitle(t *testing.T) {
	tests := []struct {
		terms forge.Terms
		id    string
		want  string
	}{
		{terms: gitlabTerms, id: "20517", want: "Pipeline #20517"},
		{terms: gitlabTerms, id: "", want: "Pipeline"},
		{terms: githubTerms, id: "", want: "Checks"},
		{terms: githubTerms, id: "8812", want: "Checks #8812"},
	}

	for _, tt := range tests {
		m := &Model{terms: tt.terms}

		if got := m.pipelineTitle(&forge.Pipeline{ID: tt.id}); got != tt.want {
			t.Errorf("pipelineTitle(%s, %q) = %q, want %q", tt.terms.Name, tt.id, got, tt.want)
		}
	}
}

func countScheduled(msgs []tea.Msg) int {
	count := 0

	for _, msg := range msgs {
		if scheduled, ok := msg.(scheduledMsg); ok {
			if _, tick := scheduled.msg.(clockTickMsg); tick {
				count++
			}
		}
	}

	return count
}

func containsAny(text string, parts ...string) bool {
	return slices.ContainsFunc(parts, func(part string) bool {
		return strings.Contains(text, part)
	})
}
