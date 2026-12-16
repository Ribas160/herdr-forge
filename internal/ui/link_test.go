package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/store"
	"github.com/Ribas160/herdr-forge/internal/theme"
)

const (
	cartURL      = "https://gitlab.example.com/acme/cart/-/merge_requests/409"
	cartDiffsURL = cartURL + "/diffs"
	apiURL       = "https://gitlab.example.com/acme/api/-/merge_requests/31"
)

var apiRef = forge.Ref{Repo: "acme/api", Number: 31}

func linkHarness(t *testing.T) *harness {
	t.Helper()
	h := detailHarness(t)
	h.provider.links = map[string]forge.Ref{cartURL: cartRef, cartDiffsURL: cartRef, apiURL: apiRef}

	return h
}

func (h *harness) followLink(link LinkRequest) {
	h.t.Helper()
	h.deliver(h.send(link))
}

func TestOpenedFromLinkGolden(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: cartURL, FromPane: "w1:p1 claude"})

	requireGolden(t, h.model)
}

func TestForeignHostLinkGolden(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: "https://git.other.org/acme/cart/-/merge_requests/409"})

	requireView(t, h.model, "MR is on another GitLab host (git.other.org)")
	requireGolden(t, h.model)
}

func TestUnrecognisedLinkGolden(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: "https://gitlab.example.com/acme/cart/-/issues/3"})

	requireView(t, h.model, "MR link not recognised: https://gitlab.example.com/acme/cart/-/issues/3")
	requireGolden(t, h.model)
}

func TestLinkOpensDetailWithBreadcrumb(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: cartDiffsURL, FromPane: "w1:p1 claude"})

	if !h.model.viewingDetail(cartRef) || h.model.detail.data == nil {
		t.Fatalf("link did not open the cart detail: screen %s", h.model.screen)
	}

	lines := strings.Split(viewText(h.model), "\n")

	if !strings.HasPrefix(lines[0], "↩ opened from a link in pane w1:p1 claude · esc back to list") {
		t.Fatalf("first line %q", lines[0])
	}

	if !strings.HasPrefix(lines[1], "● open  !409  fix: refresh cart totals") || len(lines) != 40 {
		t.Fatalf("header moved or view height %d:\n%s", len(lines), viewText(h.model))
	}

	if h.model.detailBodyHeight() != 40-detailHeaderLines-1-footerLines {
		t.Fatalf("body height %d does not leave room for the breadcrumb", h.model.detailBodyHeight())
	}
}

func TestLinkBreadcrumbWithoutSourcePane(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: cartURL})

	if line := strings.Split(viewText(h.model), "\n")[0]; !strings.HasPrefix(line, "↩ opened from a link · esc back to list") {
		t.Fatalf("first line %q", line)
	}
}

func TestLinkEscReturnsToList(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: cartURL})
	h.press("esc")

	if h.model.screen != screenList || h.model.detail != nil {
		t.Fatalf("esc did not return to the list: screen %s", h.model.screen)
	}

	h.deliver(h.press("enter"))

	if strings.Contains(viewText(h.model), "opened from a link") {
		t.Fatalf("detail opened from the list shows the breadcrumb:\n%s", viewText(h.model))
	}
}

func TestLinkShowsCachedDetailAndRefreshesIt(t *testing.T) {
	h := linkHarness(t)
	h.openCart()
	h.press("esc")
	updated := designDetail()
	updated.Title = "fix: refresh cart totals (SHOP-877)"
	h.provider.details[cartRef] = updated

	msgs := h.send(LinkRequest{URL: cartURL})

	if h.model.detail.data == nil || h.model.detail.data.Title == updated.Title {
		t.Fatalf("cached detail not shown before the refresh: %+v", h.model.detail.data)
	}

	if countMsgs[response[detailResult]](msgs) != 1 || len(h.provider.detailCalls) != 2 || h.provider.detailCalls[1] != cartRef {
		t.Fatalf("cached link not refreshed: calls %v", h.provider.detailCalls)
	}

	if !strings.Contains(viewText(h.model), "refreshing…") {
		t.Fatalf("refresh not shown in the header:\n%s", viewText(h.model))
	}

	h.deliver(msgs)

	if h.model.detail.data.Title != updated.Title {
		t.Fatalf("refresh did not replace the cached detail: %q", h.model.detail.data.Title)
	}
}

func TestLinkOutsideListSeedsFromRef(t *testing.T) {
	h := linkHarness(t)
	msgs := h.send(LinkRequest{URL: apiURL, FromPane: "w1:p1"})

	if countMsgs[response[detailResult]](msgs) != 1 || h.provider.detailCalls[0] != apiRef {
		t.Fatalf("link did not request the detail: %v", h.provider.detailCalls)
	}

	view := viewText(h.model)

	for _, text := range []string{"↩ opened from a link in pane w1:p1", "!31", "Loading !31 · acme/api"} {
		if !strings.Contains(view, text) {
			t.Errorf("view misses %q:\n%s", text, view)
		}
	}

	if strings.Contains(view, "● open  !31") {
		t.Fatalf("unknown state shown as open:\n%s", view)
	}

	if h.model.detail.change().URL != apiURL {
		t.Fatalf("seed URL %q", h.model.detail.change().URL)
	}
}

func TestLinkRejections(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "foreign host", url: "https://git.other.org/acme/cart/-/merge_requests/409", want: "MR is on another GitLab host (git.other.org)"},
		{name: "foreign host in upper case", url: "https://GITLAB.example.org/acme/cart/-/merge_requests/409", want: "MR is on another GitLab host (GITLAB.example.org)"},
		{name: "malformed url", url: "https://%zz/x", want: "MR link not recognised: https://%zz/x"},
		{name: "no host", url: "acme/cart/-/merge_requests/409", want: "MR link not recognised: acme/cart/-/merge_requests/409"},
		{name: "not a merge request", url: "https://gitlab.example.com/acme/cart/-/issues/3", want: "MR link not recognised: https://gitlab.example.com/acme/cart/-/issues/3"},
		{name: "control characters are dropped", url: "acme/\x1b]8;;x\x07cart\u009b2J", want: "MR link not recognised: acme/]8;;xcart2J"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := linkHarness(t)
			msgs := h.send(LinkRequest{URL: tt.url, FromPane: "w1:p1"})

			if h.model.screen != screenList || len(h.provider.detailCalls) != 0 || len(msgs) != 0 {
				t.Fatalf("rejected link changed the screen to %s or fetched %v", h.model.screen, h.provider.detailCalls)
			}

			if h.model.status.text != tt.want || !h.model.status.isError {
				t.Fatalf("status %+v, want %q", h.model.status, tt.want)
			}

			if !strings.Contains(viewText(h.model), tt.want) {
				t.Fatalf("status line missing:\n%s", viewText(h.model))
			}
		})
	}
}

func TestLinkHostMatchIgnoresCase(t *testing.T) {
	h := linkHarness(t)
	upper := "https://GitLab.Example.com/acme/cart/-/merge_requests/409"
	h.provider.links[upper] = cartRef
	h.followLink(LinkRequest{URL: upper})

	if !h.model.viewingDetail(cartRef) {
		t.Fatalf("link with upper-case host not opened: status %q", h.model.status.text)
	}
}

func TestLinkClosesOverlays(t *testing.T) {
	tests := []struct {
		name   string
		keys   []string
		opened func(m *Model) bool
	}{
		{name: "help", keys: []string{"?"}, opened: func(m *Model) bool { return m.help.open }},
		{name: "filter form", keys: []string{"f"}, opened: func(m *Model) bool { return m.form != nil }},
		{name: "repo picker", keys: []string{"R"}, opened: func(m *Model) bool { return m.picker != nil }},
		{name: "picker from the form", keys: []string{"f", "R"}, opened: func(m *Model) bool { return m.picker != nil }},
		{name: "user picker", keys: []string{"f", "down", "down", "space", "b", "o"}, opened: func(m *Model) bool { return m.userPicker != nil }},
		{name: "sort menu", keys: []string{"s"}, opened: func(m *Model) bool { return m.sortMenu != nil }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := linkHarness(t)

			for _, key := range tt.keys {
				h.press(key)
			}

			if !tt.opened(h.model) {
				t.Fatalf("%s did not open", tt.name)
			}

			h.followLink(LinkRequest{URL: cartURL})

			if h.model.help.open || h.model.form != nil || h.model.picker != nil || h.model.userPicker != nil || h.model.sortMenu != nil || !h.model.viewingDetail(cartRef) {
				t.Fatalf("overlays left open: help %v, form %v, picker %v, user picker %v, sort menu %v",
					h.model.help.open, h.model.form != nil, h.model.picker != nil, h.model.userPicker != nil, h.model.sortMenu != nil)
			}

			if h.model.requests.busy(slotRepos) || h.model.requests.busy(slotUsers) {
				t.Fatal("repo or user search left running")
			}
		})
	}
}

func TestLinkOpensDetailUnderEverySort(t *testing.T) {
	for _, sort := range filter.AllSorts() {
		t.Run(string(sort), func(t *testing.T) {
			h := newHarness(t, &fakeProvider{
				me:      forge.User{Username: "alice"},
				pages:   []forge.Page{designPage()},
				details: map[forge.Ref]forge.Detail{cartRef: designDetail()},
				links:   map[string]forge.Ref{cartURL: cartRef},
			})
			assigned := filter.Default(filter.TabAssigned, "alice")
			assigned.Sort = sort
			h.model.state.SetFilter(assigned)
			h.startLoaded()
			h.press("s")

			if h.model.sortMenu == nil {
				t.Fatal("s did not open the sort menu")
			}

			h.followLink(LinkRequest{URL: cartURL})

			if h.model.sortMenu != nil || !h.model.viewingDetail(cartRef) {
				t.Fatalf("sort menu open %v, screen %s", h.model.sortMenu != nil, h.model.screen)
			}

			if got := h.model.activeFilter().Sort; got != sort {
				t.Fatalf("sort %q after the link, want %q", got, sort)
			}
		})
	}
}

func TestStartupLinkOpensDetail(t *testing.T) {
	provider := &fakeProvider{
		me:      forge.User{Username: "alice"},
		pages:   []forge.Page{designPage()},
		details: map[forge.Ref]forge.Detail{cartRef: designDetail()},
		links:   map[string]forge.Ref{cartURL: cartRef},
	}
	h := newHarness(t, provider)
	h.model.startLink = LinkRequest{URL: cartURL, FromPane: "w1:p1 claude"}

	msgs := h.init()

	if provider.meCalls != 1 || len(provider.detailCalls) != 1 || !h.model.viewingDetail(cartRef) {
		t.Fatalf("Init: me calls %d, detail calls %v, screen %s", provider.meCalls, provider.detailCalls, h.model.screen)
	}

	h.deliver(h.deliver(msgs))

	if h.model.detail.data == nil || !h.model.list.loaded {
		t.Fatalf("detail %v, list loaded %v", h.model.detail.data != nil, h.model.list.loaded)
	}

	if !strings.Contains(viewText(h.model), "↩ opened from a link in pane w1:p1 claude") {
		t.Fatalf("breadcrumb missing:\n%s", viewText(h.model))
	}

	h.press("esc")

	if h.model.screen != screenList || len(h.model.list.page.Items) != len(designPage().Items) {
		t.Fatalf("esc did not show the loaded list: screen %s", h.model.screen)
	}
}

func TestStartupForeignLinkShowsStatus(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{designPage()}}
	h := newHarness(t, provider)
	h.model.startLink = LinkRequest{URL: "https://git.other.org/acme/cart/-/merge_requests/409"}

	h.deliver(h.deliver(h.init()))

	if h.model.screen != screenList || h.model.status.text != "MR is on another GitLab host (git.other.org)" {
		t.Fatalf("screen %s, status %q", h.model.screen, h.model.status.text)
	}
}

func TestLinksFromChannel(t *testing.T) {
	links := make(chan LinkRequest, 1)
	provider := &fakeProvider{
		me:      forge.User{Username: "alice"},
		pages:   []forge.Page{designPage()},
		details: map[forge.Ref]forge.Detail{cartRef: designDetail()},
		links:   map[string]forge.Ref{cartURL: cartRef},
	}
	m := New(Config{Drivers: []Driver{{ID: "gitlab", Provider: provider, Host: "gitlab.example.com", State: store.Default()}}, Palette: theme.Mocha(), Links: links})
	wait := m.waitForLink()

	if wait == nil {
		t.Fatal("no link subscription with a channel")
	}

	links <- LinkRequest{URL: cartURL, FromPane: "w1:p1"}

	msg := wait()

	if msg != (LinkRequest{URL: cartURL, FromPane: "w1:p1"}) {
		t.Fatalf("msg %#v", msg)
	}

	_, cmd := m.Update(msg)

	if cmd == nil || !m.viewingDetail(cartRef) {
		t.Fatalf("link msg did not open the detail and resubscribe: screen %s", m.screen)
	}

	close(links)

	if msg := m.waitForLink()(); msg != nil {
		t.Fatalf("closed channel gave %#v", msg)
	}
}

func TestInitSubscribesToLinksAndResubscribes(t *testing.T) {
	shopLink := "https://gitlab.example.com/acme/shop/-/merge_requests/412"
	provider := &fakeProvider{
		me:      forge.User{Username: "alice"},
		pages:   []forge.Page{designPage()},
		details: map[forge.Ref]forge.Detail{cartRef: designDetail(), shopRef: shopDetail()},
		links:   map[string]forge.Ref{cartURL: cartRef, shopLink: shopRef},
	}
	h := newHarness(t, provider)
	links := make(chan LinkRequest, 2)
	h.model.links = links
	h.model.details[cartRef] = designDetail()
	links <- LinkRequest{URL: cartURL, FromPane: "w1:p1"}

	initMsgs := h.init()

	if !slices.Contains(initMsgs, tea.Msg(LinkRequest{URL: cartURL, FromPane: "w1:p1"})) {
		t.Fatalf("Init did not read the link channel: %#v", initMsgs)
	}

	links <- LinkRequest{URL: shopLink}
	close(links)

	next := h.deliver(initMsgs)

	if !h.model.viewingDetail(cartRef) || h.model.detail.data == nil || !slices.Equal(provider.detailCalls, []forge.Ref{cartRef}) {
		t.Fatalf("cached link: screen %s, detail calls %v", h.model.screen, provider.detailCalls)
	}

	if !slices.Contains(next, tea.Msg(LinkRequest{URL: shopLink})) {
		t.Fatalf("handling a link did not resubscribe: %#v", next)
	}

	h.deliver(h.deliver(next))

	if !h.model.viewingDetail(shopRef) || h.model.detail.data == nil {
		t.Fatalf("second link not opened: screen %s", h.model.screen)
	}
}

func TestNoLinkSubscriptionWithoutChannel(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}})

	if h.model.waitForLink() != nil {
		t.Fatal("subscription without a channel")
	}
}

func TestLinkIgnoredOnSetupScreen(t *testing.T) {
	m := New(Config{Palette: theme.Mocha(), SetupErr: errors.New("no GitLab host"), Links: make(chan LinkRequest)})
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})

	_, cmd := m.Update(LinkRequest{URL: cartURL})

	if cmd != nil || m.screen != screenSetup || m.Init() != nil {
		t.Fatalf("setup screen handled a link: screen %s", m.screen)
	}
}
