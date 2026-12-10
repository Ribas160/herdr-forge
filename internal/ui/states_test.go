package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/theme"
)

func errorHarness(t *testing.T, provider *fakeProvider) *harness {
	t.Helper()
	h := newHarness(t, provider)
	h.deliver(h.deliver(h.init()))

	if h.model.loadErr == nil {
		t.Fatalf("no load error after startup")
	}

	return h
}

func customHarness(t *testing.T, provider *fakeProvider, custom filter.Filter) *harness {
	t.Helper()
	h := newHarness(t, provider)
	h.model.state.SetFilter(custom)
	h.model.state.ActiveTab = filter.TabCustom
	h.deliver(h.deliver(h.init()))

	return h
}

func requireView(t *testing.T, m *Model, wants ...string) {
	t.Helper()
	view := viewText(m)

	for _, want := range wants {
		if !strings.Contains(view, want) {
			t.Fatalf("view misses %q:\n%s", want, view)
		}
	}
}

func TestLoadingGolden(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}})
	h.init()

	requireView(t, h.model, "⠋ loading…", "Loading merge requests · Assigned to me · open, draft · all repos")
	requireGolden(t, h.model)
}

func TestLoadingShowsSkeletonRows(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}})
	rows := h.model.skeletonRows()

	if len(rows) != 3*len(skeletonWidths) {
		t.Fatalf("skeleton lines %d, want %d", len(rows), 3*len(skeletonWidths))
	}

	if !strings.Contains(rows[0], "48;2;49;50;68") {
		t.Fatalf("skeleton bar not drawn in the selection colour: %q", rows[0])
	}
}

func TestEmptyGolden(t *testing.T) {
	h := loadedHarness(t, forge.Page{Items: []forge.ChangeRequest{}}, forge.Page{Items: []forge.ChangeRequest{}})
	review := filter.Default(filter.TabReview, "alice")
	review.States = []forge.State{forge.StateMerged}
	h.model.state.SetFilter(review)
	h.deliver(h.press("2"))

	requireView(t, h.model, "No merge requests", "Nothing in Review requested is merged in all repos.", "f change filters · 1-4 other lists")
	requireGolden(t, h.model)
}

func TestCustomNeedsScopeGolden(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("4")

	requireView(t, h.model, "Needs a scope", "Pick at least one repo, or set an assignee, reviewer or author.", "R pick repos · f filters", "4 Custom –")
	requireGolden(t, h.model)
}

func TestRefreshFailedGolden(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}}
	h := newHarness(t, provider)
	h.startLoaded()
	h.press("down")

	h.clock.advance(3 * time.Minute)
	provider.listErr = errors.New("glab api graphql timed out after 15s")
	h.deliver(h.press("r"))

	requireView(t, h.model,
		"✗ refresh failed · data from 3m ago",
		"✗ Refresh failed: glab api graphql timed out after 15s. Showing the list from 3 min ago.",
		"r retry",
		"!409",
	)
	requireGolden(t, h.model)
}

func TestRefreshBannerKeepsSelectionVisible(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{manyItemsPage(40)}}
	h := newHarness(t, provider)
	h.send(tea.WindowSizeMsg{Width: 140, Height: 41})
	h.startLoaded()
	rows := h.model.visibleRows()

	for range rows - 1 {
		h.press("down")
	}

	provider.listErr = forge.ErrTimeout
	h.deliver(h.press("r"))

	if h.model.visibleRows() != rows-1 {
		t.Fatalf("visible rows %d with banner, want %d", h.model.visibleRows(), rows-1)
	}

	if h.model.list.offset != 1 {
		t.Fatalf("offset %d, want 1 so the selection stays visible", h.model.list.offset)
	}
}

func TestNotLoggedInGolden(t *testing.T) {
	h := errorHarness(t, &fakeProvider{meErr: forge.AuthError{Status: 401, Message: "401 Unauthorized"}})

	requireView(t, h.model,
		"✗ not logged in",
		"Can't reach GitLab",
		"glab is not logged in to gitlab.example.com (401 Unauthorized).",
		"Log in from any shell pane, then press r here:",
		"glab auth login --hostname gitlab.example.com",
		"r retry · q close",
	)
	requireGolden(t, h.model)
}

func TestGlabMissingGolden(t *testing.T) {
	h := errorHarness(t, &fakeProvider{meErr: forge.ErrToolMissing})

	requireView(t, h.model,
		"✗ glab not found",
		"herdr-forge talks to GitLab through the glab CLI.",
		"brew install glab",
		"r retry · q close",
	)
	requireGolden(t, h.model)
}

func setupModel(width, height int) *Model {
	m := New(Config{SetupErr: errors.New(setupGlabMissing), Palette: theme.Mocha()})
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})

	return m
}

func requireSetupText(t *testing.T, m *Model) {
	t.Helper()
	words := strings.Join(strings.Fields(viewText(m)), " ")

	for _, line := range strings.Split(viewText(m), "\n") {
		if ansi.StringWidth(line) > m.width {
			t.Fatalf("line wider than %d columns: %q", m.width, line)
		}
	}

	for _, want := range []string{"Can't start herdr-forge", "(brew install glab), then reopen this tab", "press any key to close"} {
		if !strings.Contains(words, want) {
			t.Fatalf("setup screen misses %q:\n%s", want, viewText(m))
		}
	}
}

func TestSetupGolden(t *testing.T) {
	m := setupModel(140, 40)

	requireSetupText(t, m)
	requireGolden(t, m)
}

func TestSetupNarrowGolden(t *testing.T) {
	m := setupModel(60, 16)

	requireSetupText(t, m)
	requireGolden(t, m)
}

func TestNetworkFailureGolden(t *testing.T) {
	h := errorHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, listErr: fmt.Errorf("%w: dial tcp: no such host", forge.ErrNetwork)})

	requireView(t, h.model, "✗ load failed", "Can't reach GitLab", "network error: dial tcp: no such host.", "Check the connection, then press r here.")
	requireGolden(t, h.model)
}

func TestOtherFailureGolden(t *testing.T) {
	h := errorHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, listErr: errors.New("Field 'x' doesn't exist.")})

	requireView(t, h.model, "✗ load failed", "Can't load merge requests", "Field 'x' doesn't exist.", "Press r to retry.")
	requireGolden(t, h.model)
}

func TestUserNotFoundGolden(t *testing.T) {
	custom := filter.Default(filter.TabCustom, "alice")
	custom.Assignee = "zed"
	provider := &fakeProvider{me: forge.User{Username: "alice"}, listErr: forge.UserNotFoundError{Username: "zed"}}
	h := customHarness(t, provider, custom)

	var notFound forge.UserNotFoundError

	if h.model.loadErr != nil || !errors.As(h.model.list.blocked, &notFound) {
		t.Fatalf("loadErr %v, blocked %v", h.model.loadErr, h.model.list.blocked)
	}

	requireView(t, h.model, "User @zed not found", "Check the people in the Custom filters.", "f change filters · 1-4 other lists")
	requireGolden(t, h.model)
}

func TestUserNotFoundStopsAutoRefreshUntilRetry(t *testing.T) {
	custom := filter.Default(filter.TabCustom, "alice")
	custom.Assignee = "zed"
	provider := &fakeProvider{me: forge.User{Username: "alice"}, listErr: forge.UserNotFoundError{Username: "zed"}}
	h := customHarness(t, provider, custom)

	h.clock.advance(2 * refreshInterval)
	h.send(clockTickMsg{})

	if len(provider.queries) != 1 {
		t.Fatalf("auto-refresh ran for a missing user: %d queries", len(provider.queries))
	}

	provider.listErr = nil
	provider.pages = []forge.Page{designPage()}
	h.deliver(h.press("r"))

	if h.model.list.blocked != nil || !h.model.list.loaded || len(provider.queries) != 2 {
		t.Fatalf("retry: blocked %v, loaded %v, queries %d", h.model.list.blocked, h.model.list.loaded, len(provider.queries))
	}
}

func TestUserNotFoundOnRefreshDropsList(t *testing.T) {
	custom := filter.Default(filter.TabCustom, "alice")
	custom.Assignee = "zed"
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}}
	h := customHarness(t, provider, custom)

	provider.listErr = forge.UserNotFoundError{Username: "zed"}
	h.deliver(h.press("r"))

	if h.model.list.loaded || h.model.list.refreshErr != nil || len(h.model.list.page.Items) != 0 {
		t.Fatalf("list kept after the user vanished: %+v", h.model.list)
	}

	requireView(t, h.model, "User @zed not found")
}

func TestRepoNotFoundGolden(t *testing.T) {
	custom := filter.Default(filter.TabCustom, "alice")
	custom.Repos = []string{"acme/shop", "acme/x"}
	page := designPage()
	page.MissingRepos = []string{"acme/x"}
	h := customHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{page}}, custom)

	requireView(t, h.model, "acme/x: not found or no access", "!412")
	requireGolden(t, h.model)
}

func TestRepoNotFoundWithEmptyList(t *testing.T) {
	custom := filter.Default(filter.TabCustom, "alice")
	custom.Repos = []string{"acme/x", "acme/y"}
	page := forge.Page{Items: []forge.ChangeRequest{}, MissingRepos: []string{"acme/x", "acme/y"}}
	h := customHarness(t, &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{page}}, custom)

	requireView(t, h.model, "acme/x, acme/y: not found or no access", "No merge requests", "Nothing in Custom is open or draft in 2 repos.")
}

func TestStatesPhrase(t *testing.T) {
	tests := []struct {
		states []forge.State
		want   string
	}{
		{[]forge.State{forge.StateMerged}, "merged"},
		{[]forge.State{forge.StateDraft, forge.StateOpen}, "open or draft"},
		{[]forge.State{forge.StateClosed, forge.StateOpen, forge.StateMerged}, "open, merged or closed"},
		{nil, ""},
	}

	for _, tt := range tests {
		if got := statesPhrase(filter.Filter{States: tt.states}.SelectedStateNames()); got != tt.want {
			t.Errorf("statesPhrase(%v) = %q, want %q", tt.states, got, tt.want)
		}
	}
}

func TestReposPhrase(t *testing.T) {
	tests := []struct {
		repos []string
		want  string
	}{
		{nil, "all repos"},
		{[]string{"acme/cart"}, "acme/cart"},
		{[]string{"acme/cart", "acme/shop", "acme/docs"}, "3 repos"},
	}

	for _, tt := range tests {
		if got := reposPhrase(tt.repos); got != tt.want {
			t.Errorf("reposPhrase(%v) = %q, want %q", tt.repos, got, tt.want)
		}
	}
}

func TestLongAge(t *testing.T) {
	tests := []struct {
		age  time.Duration
		want string
	}{
		{-time.Second, "0 s"},
		{12 * time.Second, "12 s"},
		{3 * time.Minute, "3 min"},
		{5 * time.Hour, "5 h"},
		{24 * time.Hour, "1 day"},
		{72 * time.Hour, "3 days"},
	}

	for _, tt := range tests {
		if got := longAge(tt.age); got != tt.want {
			t.Errorf("longAge(%v) = %q, want %q", tt.age, got, tt.want)
		}
	}
}

func TestAuthStatus(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{forge.AuthError{Status: 401, Message: "HTTP 401"}, " (401 Unauthorized)"},
		{fmt.Errorf("me: %w", forge.AuthError{Status: 403, Message: "403 Forbidden"}), " (403 Forbidden)"},
		{forge.AuthError{Message: "run glab auth login"}, ""},
		{fmt.Errorf("%w: 401 in plain text", forge.ErrUnauthorized), ""},
	}

	for _, tt := range tests {
		if got := authStatus(tt.err); got != tt.want {
			t.Errorf("authStatus(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}

func TestSentence(t *testing.T) {
	if got := sentence(errors.New("timed out")); got != "timed out." {
		t.Errorf("sentence = %q", got)
	}

	if got := sentence(errors.New("timed out.")); got != "timed out." {
		t.Errorf("sentence keeps a double period: %q", got)
	}
}
