package ui

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
	"github.com/Ribas160/herdr-forge/internal/store"
	"github.com/Ribas160/herdr-forge/internal/theme"
)

var startTime = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

type fakeProvider struct {
	terms       forge.Terms
	me          forge.User
	meErr       error
	pages       []forge.Page
	listErr     error
	meCalls     int
	queries     []forge.Query
	listContext []context.Context
	repos       map[string][]string
	reposErr    error
	searches    []string
	searchCtx   []context.Context
	users       map[string][]forge.User
	usersErr    error
	userQueries []string
	userCtx     []context.Context
	details     map[forge.Ref]forge.Detail
	detailErr   error
	detailCalls []forge.Ref
	detailCtx   []context.Context

	listURLQueries []forge.Query
	links          map[string]forge.Ref
	noListURL      bool

	imageData  map[string][]byte
	imageErr   error
	imageCalls []string

	changes      map[forge.Ref]forge.Changes
	changesErr   error
	changesCalls []forge.Ref
	changesCtx   []context.Context
	noLineURL    bool
}

var (
	gitlabTerms = forge.Terms{Name: "GitLab", Noun: "MR", NounPlural: "MRs", LongNounPlural: "merge requests", RefPrefix: "!", Tool: "glab", PipelineNoun: "Pipeline", ExactApprovals: true}
	githubTerms = forge.Terms{Name: "GitHub", Noun: "PR", NounPlural: "PRs", LongNounPlural: "pull requests", RefPrefix: "#", Tool: "gh", PipelineNoun: "Checks"}
)

func (p *fakeProvider) Terms() forge.Terms {
	if p.terms.Name != "" {
		return p.terms
	}

	return gitlabTerms
}

func (p *fakeProvider) Me(context.Context) (forge.User, error) {
	p.meCalls++

	return p.me, p.meErr
}

func (p *fakeProvider) List(ctx context.Context, q forge.Query) (forge.Page, error) {
	p.queries = append(p.queries, q)
	p.listContext = append(p.listContext, ctx)

	if len(p.pages) == 0 {
		return forge.Page{}, p.listErr
	}

	page := p.pages[0]

	if len(p.pages) > 1 {
		p.pages = p.pages[1:]
	}

	return page, p.listErr
}

func (p *fakeProvider) Detail(ctx context.Context, ref forge.Ref) (forge.Detail, error) {
	p.detailCalls = append(p.detailCalls, ref)
	p.detailCtx = append(p.detailCtx, ctx)

	return p.details[ref], p.detailErr
}

func (p *fakeProvider) Changes(ctx context.Context, ref forge.Ref) (forge.Changes, error) {
	p.changesCalls = append(p.changesCalls, ref)
	p.changesCtx = append(p.changesCtx, ctx)

	return p.changes[ref], p.changesErr
}

func (p *fakeProvider) LineURL(file forge.ChangedFile, hunk, line int) string {
	if p.noLineURL {
		return ""
	}

	return fmt.Sprintf("%s-h%d-l%d", file.URL, hunk, line)
}

func (p *fakeProvider) SearchRepos(ctx context.Context, text string) ([]string, error) {
	p.searches = append(p.searches, text)
	p.searchCtx = append(p.searchCtx, ctx)

	return p.repos[text], p.reposErr
}

func (p *fakeProvider) SearchUsers(ctx context.Context, text string) ([]forge.User, error) {
	p.userQueries = append(p.userQueries, text)
	p.userCtx = append(p.userCtx, ctx)

	return p.users[text], p.usersErr
}

func (p *fakeProvider) ParseURL(raw string) (forge.Ref, bool) {
	ref, ok := p.links[raw]

	return ref, ok
}

func (p *fakeProvider) ListURL(q forge.Query) string {
	p.listURLQueries = append(p.listURLQueries, q)

	if p.noListURL {
		return ""
	}

	return "https://gitlab.example.com/dashboard/merge_requests?assignee_username=" + q.Assignee
}

func (p *fakeProvider) ImageSource(ref forge.Ref, src string) forge.ImageSource {
	if strings.HasPrefix(src, "/uploads/") {
		src = "/" + ref.Repo + src
	}

	return images.Classify(src, "gitlab.example.com", func(u *url.URL) bool {
		return u.Host == "gitlab.example.com" && (strings.Contains(u.Path, "/uploads/") || strings.Contains(u.Path, "/-/raw/"))
	})
}

func (p *fakeProvider) FetchImage(_ context.Context, _ forge.Ref, link string, _ int64) ([]byte, error) {
	p.imageCalls = append(p.imageCalls, link)

	return p.imageData[link], p.imageErr
}

func providerDrivers(provider forge.Provider) []Driver {
	return []Driver{{ID: "gitlab", Provider: provider}}
}

type fakeSaver struct {
	saved []store.State
	err   error
}

func (s *fakeSaver) Save(state store.State) error {
	s.saved = append(s.saved, state)

	return s.err
}

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.now = c.now.Add(d)
}

type scheduledMsg struct {
	after time.Duration
	msg   tea.Msg
}

type harness struct {
	t        *testing.T
	model    *Model
	provider *fakeProvider
	saver    *fakeSaver
	clock    *fakeClock
	opened   []string
}

func newHarness(t *testing.T, provider *fakeProvider) *harness {
	t.Helper()

	h := &harness{t: t, provider: provider, saver: &fakeSaver{}, clock: &fakeClock{now: startTime}}
	h.start(Config{Drivers: []Driver{{ID: "gitlab", Provider: provider, Host: "gitlab.example.com", Saver: h.saver, State: store.Default()}}})

	return h
}

func (h *harness) start(cfg Config) {
	cfg.Palette = theme.Mocha()
	cfg.Now = h.clock.Now
	cfg.OpenURL = h.recordOpen
	h.model = New(cfg)
	h.model.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		return func() tea.Msg {
			return scheduledMsg{after: d, msg: fn(h.clock.now.Add(d))}
		}
	}
	h.model.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
}

func (h *harness) recordOpen(url string) error {
	h.opened = append(h.opened, url)

	return nil
}

func (h *harness) send(msg tea.Msg) []tea.Msg {
	h.t.Helper()
	_, cmd := h.model.Update(msg)

	return runCmd(cmd)
}

func (h *harness) init() []tea.Msg {
	return runCmd(h.model.Init())
}

func (h *harness) press(text string) []tea.Msg {
	return h.send(keyPress(text))
}

func (h *harness) deliver(msgs []tea.Msg) []tea.Msg {
	var next []tea.Msg

	for _, msg := range msgs {
		if _, ok := msg.(scheduledMsg); ok {
			continue
		}

		next = append(next, h.send(msg)...)
	}

	return next
}

func (h *harness) startLoaded() {
	h.t.Helper()
	h.deliver(h.deliver(h.init()))

	if !h.model.list.loaded {
		h.t.Fatalf("list not loaded after startup: loadErr %v", h.model.loadErr)
	}
}

func runCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var msgs []tea.Msg

		for _, inner := range msg {
			msgs = append(msgs, runCmd(inner)...)
		}

		return msgs
	case spinner.TickMsg:
		return nil
	case nil:
		return nil
	default:
		return []tea.Msg{msg}
	}
}

func keyPress(text string) tea.KeyPressMsg {
	switch text {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "ctrl+r":
		return tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
	}

	r := []rune(text)[0]

	return tea.KeyPressMsg{Code: r, Text: text}
}

func item(repo string, number int) forge.ChangeRequest {
	return forge.ChangeRequest{
		Ref:   forge.Ref{Repo: repo, Number: number},
		Title: "change " + repo,
		State: forge.StateOpen,
	}
}

func pageOf(items ...forge.ChangeRequest) forge.Page {
	return forge.Page{Items: items, Total: len(items)}
}

func countMsgs[T any](msgs []tea.Msg) int {
	count := 0

	for _, msg := range msgs {
		if _, ok := msg.(T); ok {
			count++
		}
	}

	return count
}

func viewText(m *Model) string {
	return stripANSI(m.View().Content)
}

func stripANSI(text string) string {
	return ansi.Strip(text)
}

func TestStartupRequestsMeThenList(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{pageOf(item("acme/shop", 412))}}
	h := newHarness(t, provider)

	afterInit := h.init()

	if provider.meCalls != 1 || countMsgs[response[forge.User]](afterInit) != 1 {
		t.Fatalf("Init: Me calls %d, msgs %v", provider.meCalls, afterInit)
	}

	if countMsgs[scheduledMsg](afterInit) != 1 {
		t.Fatalf("Init does not schedule the clock: %v", afterInit)
	}

	afterMe := h.deliver(afterInit)

	if len(provider.queries) != 1 || countMsgs[response[forge.Page]](afterMe) != 1 {
		t.Fatalf("Me success did not request the list: queries %d", len(provider.queries))
	}

	query := provider.queries[0]

	if query.Root != forge.RoleAssignee || !query.RootIsViewer || query.Assignee != "alice" {
		t.Fatalf("list query %+v, want assigned to @alice", query)
	}

	if got := countTabs(query.Counts); got != "review,authored" {
		t.Fatalf("count tabs %q, want review,authored (custom has no scope)", got)
	}

	h.deliver(afterMe)

	if !h.model.list.loaded || len(h.model.list.page.Items) != 1 {
		t.Fatalf("page not applied: %+v", h.model.list)
	}

	if !strings.Contains(viewText(h.model), "gitlab.example.com · @alice") {
		t.Fatalf("header misses host and user:\n%s", viewText(h.model))
	}
}

func countTabs(counts []forge.CountQuery) string {
	tabs := make([]string, 0, len(counts))

	for _, count := range counts {
		tabs = append(tabs, count.Tab)
	}

	return strings.Join(tabs, ",")
}

func TestMeFailureShowsErrorState(t *testing.T) {
	provider := &fakeProvider{meErr: forge.ErrUnauthorized}
	h := newHarness(t, provider)

	h.deliver(h.init())

	if !errors.Is(h.model.loadErr, forge.ErrUnauthorized) {
		t.Fatalf("loadErr %v, want ErrUnauthorized", h.model.loadErr)
	}

	if len(provider.queries) != 0 {
		t.Fatalf("list requested after Me failure")
	}

	view := viewText(h.model)

	for _, want := range []string{"✗ not logged in", "r retry", "q close"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view misses %q:\n%s", want, view)
		}
	}

	provider.meErr = nil
	provider.me = forge.User{Username: "alice"}
	h.deliver(h.press("r"))

	if provider.meCalls != 2 || h.model.loadErr != nil || h.model.me.Username != "alice" {
		t.Fatalf("retry: Me calls %d, loadErr %v, me %+v", provider.meCalls, h.model.loadErr, h.model.me)
	}
}

func TestMePartialErrorContinues(t *testing.T) {
	provider := &fakeProvider{
		me:    forge.User{Username: "alice"},
		meErr: forge.PartialError{Messages: []string{"field deprecated"}},
	}
	h := newHarness(t, provider)

	h.deliver(h.init())

	if h.model.me.Username != "alice" || len(provider.queries) != 1 {
		t.Fatalf("partial Me not treated as success: me %+v, queries %d", h.model.me, len(provider.queries))
	}
}

func TestListPartialErrorShowsDataAndStatus(t *testing.T) {
	provider := &fakeProvider{
		me:      forge.User{Username: "alice"},
		pages:   []forge.Page{pageOf(item("acme/shop", 1))},
		listErr: forge.PartialError{Messages: []string{"acme/cart: timeout", "second"}},
	}
	h := newHarness(t, provider)
	h.startLoaded()

	if len(h.model.list.page.Items) != 1 || h.model.status.text != "acme/cart: timeout" {
		t.Fatalf("partial list: items %d, status %+v", len(h.model.list.page.Items), h.model.status)
	}

	if !strings.Contains(viewText(h.model), "acme/cart: timeout") {
		t.Fatalf("status line missing:\n%s", viewText(h.model))
	}
}

func TestFirstListFailureShowsErrorState(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, listErr: forge.ErrTimeout}
	h := newHarness(t, provider)

	h.deliver(h.deliver(h.init()))

	if !errors.Is(h.model.loadErr, forge.ErrTimeout) || h.model.list.loaded {
		t.Fatalf("loadErr %v, loaded %v", h.model.loadErr, h.model.list.loaded)
	}
}

func TestStaleListResponseDropped(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{pageOf(item("acme/shop", 1))}}
	h := newHarness(t, provider)
	h.startLoaded()

	provider.pages = []forge.Page{pageOf(item("acme/old", 2)), pageOf(item("acme/new", 3))}
	first := h.press("r")
	second := h.press("r")

	if provider.listContext[1].Err() == nil {
		t.Fatalf("first refresh context not cancelled by the second")
	}

	h.deliver(first)

	if got := h.model.list.page.Items[0].Ref.Repo; got != "acme/shop" {
		t.Fatalf("stale response applied: %s", got)
	}

	h.deliver(second)

	if got := h.model.list.page.Items[0].Ref.Repo; got != "acme/new" {
		t.Fatalf("current response not applied: %s", got)
	}

	h.deliver(second)

	if h.model.requests.busy(slotList) {
		t.Fatalf("duplicate delivery re-opened the slot")
	}
}

func TestRefreshKeepsSelectionByRef(t *testing.T) {
	a, b, c := item("acme/shop", 1), item("acme/shop", 2), item("acme/cart", 3)
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{pageOf(a, b, c)}}
	h := newHarness(t, provider)
	h.startLoaded()

	h.press("down")

	if selected, _ := h.model.list.selectedItem(); selected.Ref != b.Ref {
		t.Fatalf("down selected %+v", selected.Ref)
	}

	newest := item("acme/docs", 9)
	provider.pages = []forge.Page{pageOf(newest, c, a, b)}
	h.deliver(h.press("r"))

	if selected, _ := h.model.list.selectedItem(); selected.Ref != b.Ref {
		t.Fatalf("selection after refresh %+v, want %+v", selected.Ref, b.Ref)
	}

	provider.pages = []forge.Page{pageOf(newest)}
	h.deliver(h.press("r"))

	if h.model.list.selected != 0 {
		t.Fatalf("selection not clamped when its MR vanished: %d", h.model.list.selected)
	}
}

func TestSelectionStaysInBounds(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{pageOf(item("acme/shop", 1), item("acme/shop", 2))}}
	h := newHarness(t, provider)
	h.startLoaded()

	h.press("up")
	h.press("j")
	h.press("j")

	if h.model.list.selected != 1 {
		t.Fatalf("selected %d, want 1", h.model.list.selected)
	}

	h.press("k")

	if h.model.list.selected != 0 {
		t.Fatalf("selected %d, want 0", h.model.list.selected)
	}
}

func TestRefreshFailureKeepsList(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{pageOf(item("acme/shop", 1))}}
	h := newHarness(t, provider)
	h.startLoaded()

	h.clock.advance(3 * time.Minute)
	provider.listErr = forge.ErrTimeout
	h.deliver(h.press("r"))

	if !errors.Is(h.model.list.refreshErr, forge.ErrTimeout) || h.model.loadErr != nil || len(h.model.list.page.Items) != 1 {
		t.Fatalf("refresh failure: refreshErr %v, loadErr %v, items %d", h.model.list.refreshErr, h.model.loadErr, len(h.model.list.page.Items))
	}

	if !strings.Contains(viewText(h.model), "✗ refresh failed · data from 3m ago") {
		t.Fatalf("header misses refresh failure:\n%s", viewText(h.model))
	}

	provider.listErr = nil
	h.deliver(h.press("r"))

	if h.model.list.refreshErr != nil {
		t.Fatalf("successful refresh kept the error")
	}
}

func TestClockTickSchedulesRefresh(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{pageOf(item("acme/shop", 1))}}
	h := newHarness(t, provider)
	h.startLoaded()

	h.clock.advance(12 * time.Second)
	early := h.send(clockTickMsg{})

	if len(provider.queries) != 1 || countMsgs[scheduledMsg](early) != 1 {
		t.Fatalf("early tick: queries %d, msgs %v", len(provider.queries), early)
	}

	if !strings.Contains(viewText(h.model), "↻ updated 12s ago · every 60s") {
		t.Fatalf("header misses update age:\n%s", viewText(h.model))
	}

	h.clock.advance(48 * time.Second)
	due := h.send(clockTickMsg{})

	if len(provider.queries) != 2 || countMsgs[response[forge.Page]](due) != 1 || countMsgs[scheduledMsg](due) != 1 {
		t.Fatalf("due tick: queries %d, msgs %v", len(provider.queries), due)
	}

	h.clock.advance(time.Minute)
	h.send(clockTickMsg{})

	if len(provider.queries) != 2 {
		t.Fatalf("tick started a refresh while one is in flight")
	}

	h.deliver(due)

	if !h.model.list.updatedAt.Equal(h.clock.now) {
		t.Fatalf("updatedAt %v, want %v", h.model.list.updatedAt, h.clock.now)
	}
}

func TestClockTickRetriesFailedRefreshAfterInterval(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{pageOf(item("acme/shop", 1))}}
	h := newHarness(t, provider)
	h.startLoaded()

	provider.listErr = forge.ErrNetwork
	h.clock.advance(refreshInterval)
	h.deliver(h.send(clockTickMsg{}))
	h.clock.advance(time.Second)
	h.send(clockTickMsg{})

	if len(provider.queries) != 2 {
		t.Fatalf("failed refresh retried before the interval: %d queries", len(provider.queries))
	}
}

func TestClockTickRetriesFailedFirstLoad(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, listErr: forge.ErrNetwork}
	h := newHarness(t, provider)
	h.deliver(h.deliver(h.init()))

	if h.model.loadErr == nil || h.model.list.loaded {
		t.Fatalf("first load did not fail: loadErr %v", h.model.loadErr)
	}

	h.clock.advance(refreshInterval - time.Second)
	h.send(clockTickMsg{})

	if len(provider.queries) != 1 {
		t.Fatalf("failed first load retried early: %d queries", len(provider.queries))
	}

	provider.listErr = nil
	provider.pages = []forge.Page{pageOf(item("acme/shop", 1))}
	h.clock.advance(time.Second)
	h.deliver(h.send(clockTickMsg{}))

	if len(provider.queries) != 2 || !h.model.list.loaded || h.model.loadErr != nil {
		t.Fatalf("auto-retry: queries %d, loaded %v, loadErr %v", len(provider.queries), h.model.list.loaded, h.model.loadErr)
	}
}

func TestClockTickNeverRetriesAfterMeFailure(t *testing.T) {
	provider := &fakeProvider{meErr: forge.ErrUnauthorized}
	h := newHarness(t, provider)
	h.deliver(h.deliver(h.init()))

	for range 3 {
		h.clock.advance(refreshInterval)
		h.deliver(h.send(clockTickMsg{}))
	}

	if provider.meCalls != 1 || len(provider.queries) != 0 || !errors.Is(h.model.loadErr, forge.ErrUnauthorized) {
		t.Fatalf("me calls %d, queries %d, loadErr %v", provider.meCalls, len(provider.queries), h.model.loadErr)
	}
}

func TestTabSwitchCancelsAndPersists(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}, pages: []forge.Page{pageOf(item("acme/shop", 1))}}
	h := newHarness(t, provider)
	h.startLoaded()

	inflight := h.press("r")
	switched := h.press("2")

	if provider.listContext[1].Err() == nil {
		t.Fatalf("tab switch did not cancel the in-flight list request")
	}

	if h.model.state.ActiveTab != filter.TabReview || h.model.list.loaded {
		t.Fatalf("active tab %s, loaded %v", h.model.state.ActiveTab, h.model.list.loaded)
	}

	if len(h.saver.saved) != 1 || h.saver.saved[0].ActiveTab != filter.TabReview {
		t.Fatalf("tab not persisted: %+v", h.saver.saved)
	}

	query := provider.queries[len(provider.queries)-1]

	if query.Root != forge.RoleReviewer || query.Reviewer != "alice" {
		t.Fatalf("review query %+v", query)
	}

	h.deliver(inflight)

	if h.model.list.loaded {
		t.Fatalf("response of the previous tab was applied")
	}

	h.deliver(switched)

	if !h.model.list.loaded {
		t.Fatalf("response of the new tab was dropped")
	}

	h.press("2")

	if len(h.saver.saved) != 1 {
		t.Fatalf("pressing the active tab saved again")
	}
}

func TestTabSwitchSaveErrorShowsStatus(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}}
	h := newHarness(t, provider)
	h.startLoaded()
	h.saver.err = errors.New("disk full")

	h.press("3")

	if !strings.Contains(h.model.status.text, "disk full") || !h.model.status.isError {
		t.Fatalf("status %+v", h.model.status)
	}
}

func TestCustomWithoutScopeIsBlocked(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}}
	h := newHarness(t, provider)
	h.startLoaded()

	h.press("4")

	if !errors.Is(h.model.list.blocked, filter.ErrNeedsScope) || len(provider.queries) != 1 {
		t.Fatalf("blocked %v, queries %d", h.model.list.blocked, len(provider.queries))
	}

	h.clock.advance(2 * refreshInterval)
	h.send(clockTickMsg{})

	if len(provider.queries) != 1 {
		t.Fatalf("auto-refresh ran for a blocked filter")
	}

	if !strings.Contains(viewText(h.model), "Needs a scope") {
		t.Fatalf("view misses blocked text:\n%s", viewText(h.model))
	}
}

func TestQuitCancelsRequests(t *testing.T) {
	for _, keyText := range []string{"q", "ctrl+c"} {
		t.Run(keyText, func(t *testing.T) {
			provider := &fakeProvider{me: forge.User{Username: "alice"}}
			h := newHarness(t, provider)
			h.startLoaded()
			h.press("r")

			msgs := h.press(keyText)

			if countMsgs[tea.QuitMsg](msgs) != 1 {
				t.Fatalf("no quit: %v", msgs)
			}

			if provider.listContext[1].Err() == nil || h.model.requests.anyBusy() {
				t.Fatalf("in-flight request not cancelled on quit")
			}
		})
	}
}

func TestSetupErrorShownUntilKey(t *testing.T) {
	m := New(Config{SetupErr: errors.New("no GitLab host"), Palette: theme.Mocha()})
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})

	if m.Init() != nil {
		t.Fatalf("setup error must not start requests")
	}

	view := viewText(m)

	for _, want := range []string{"Can't start herdr-forge", "no GitLab host", "press any key to close"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view misses %q:\n%s", want, view)
		}
	}

	_, cmd := m.Update(clockTickMsg{})

	if cmd != nil {
		t.Fatalf("non-key message closed the setup screen")
	}

	_, cmd = m.Update(keyPress("x"))

	if countMsgs[tea.QuitMsg](runCmd(cmd)) != 1 {
		t.Fatalf("key press did not quit the setup screen")
	}
}

func TestWarningsShownUntilKey(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}}
	m := New(Config{
		Drivers:  providerDrivers(provider),
		Palette:  theme.Mocha(),
		Warnings: []error{errors.New("theme: bad toml"), errors.New("state: corrupt")},
		Now:      func() time.Time { return startTime },
	})
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})

	if !strings.Contains(viewText(m), "theme: bad toml") || !strings.Contains(viewText(m), "state: corrupt") {
		t.Fatalf("warnings not shown:\n%s", viewText(m))
	}

	m.Update(keyPress("j"))

	if strings.Contains(viewText(m), "bad toml") || !strings.Contains(viewText(m), "q close") {
		t.Fatalf("warning not cleared by a key:\n%s", viewText(m))
	}
}

func TestSpinnerTicksOnlyWhileLoading(t *testing.T) {
	provider := &fakeProvider{me: forge.User{Username: "alice"}}
	h := newHarness(t, provider)
	h.startLoaded()

	_, cmd := h.model.Update(h.model.spinner.Tick())

	if cmd != nil {
		t.Fatalf("spinner kept ticking while idle")
	}

	h.press("r")
	_, cmd = h.model.Update(h.model.spinner.Tick())

	if cmd == nil {
		t.Fatalf("spinner stopped while loading")
	}
}

func TestLoadingViewNamesTabAndFilter(t *testing.T) {
	h := newHarness(t, &fakeProvider{me: forge.User{Username: "alice"}})
	h.init()

	view := viewText(h.model)

	for _, want := range []string{"loading…", "Loading merge requests · Assigned to me · open, draft · all repos"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view misses %q:\n%s", want, view)
		}
	}
}

func TestShortAge(t *testing.T) {
	tests := []struct {
		age  time.Duration
		want string
	}{
		{age: -time.Second, want: "0s"},
		{age: 12 * time.Second, want: "12s"},
		{age: 3*time.Minute + 59*time.Second, want: "3m"},
		{age: 2 * time.Hour, want: "2h"},
		{age: 49 * time.Hour, want: "2d"},
	}

	for _, tt := range tests {
		if got := shortAge(tt.age); got != tt.want {
			t.Errorf("shortAge(%v) = %q, want %q", tt.age, got, tt.want)
		}
	}
}
