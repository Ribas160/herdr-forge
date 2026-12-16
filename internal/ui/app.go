package ui

import (
	"context"
	"errors"
	"maps"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/store"
	"github.com/Ribas160/herdr-forge/internal/theme"
)

const refreshInterval = 60 * time.Second

type screen string

const (
	screenSetup  screen = "setup"
	screenList   screen = "list"
	screenDetail screen = "detail"
)

type StateSaver interface {
	Save(store.State) error
}

// Driver is one provider the tab can show; each keeps its own host, state and setup error.
type Driver struct {
	ID       string
	Terms    forge.Terms
	Provider forge.Provider
	Host     string
	SetupErr error
	State    store.State
	Saver    StateSaver
}

type Config struct {
	Drivers  []Driver
	Active   string
	SetupErr error
	OnSwitch func(driverID string) error
	Palette  theme.Palette
	Warnings []error
	Now      func() time.Time
	OpenURL  func(string) error
	Link     LinkRequest
	Links    <-chan LinkRequest
	Images   ImageConfig
}

type Model struct {
	drivers  []Driver
	active   int
	onSwitch func(string) error
	fatalErr error
	ticking  bool
	provider forge.Provider
	terms    forge.Terms
	host     string
	styles   styles
	keys     keyMap
	saver    StateSaver
	state    store.State
	now      func() time.Time
	after    func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	requests *requestTracker
	spinner  spinner.Model

	width      int
	height     int
	screen     screen
	setupErr   error
	me         forge.User
	loadErr    error
	status     statusMessage
	list       listState
	tabCounts  map[string]int
	help       helpState
	form       *filterForm
	search     *listSearch
	picker     *repoPicker
	userPicker *userPicker
	sortMenu   *sortMenu
	openURL    func(string) error
	startLink  LinkRequest
	links      <-chan LinkRequest
	details    map[forge.Ref]forge.Detail
	changes    map[forge.Ref]forge.Changes
	detail     *detailView
	images     imageState
}

func New(cfg Config) *Model {
	m := &Model{
		drivers:   cleanDrivers(cfg.Drivers),
		onSwitch:  cfg.OnSwitch,
		fatalErr:  cfg.SetupErr,
		styles:    newStyles(cfg.Palette),
		keys:      defaultKeys(),
		now:       cfg.Now,
		openURL:   cfg.OpenURL,
		startLink: cfg.Link,
		links:     cfg.Links,
		after:     tea.Tick,
		requests:  newRequestTracker(context.Background()),
		status:    warningStatus(cfg.Warnings),
		details:   map[forge.Ref]forge.Detail{},
		changes:   map[forge.Ref]forge.Changes{},
		images:    newImageState(cfg.Images),
	}

	m.spinner = spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(m.styles.accent))

	if m.now == nil {
		m.now = time.Now
	}

	m.useDriver(m.driverIndex(cfg.Active))

	return m
}

func (m *Model) Init() tea.Cmd {
	if m.fatalErr != nil {
		return nil
	}

	cmds := []tea.Cmd{m.begin(), m.waitForLink()}

	if m.startLink.URL != "" {
		cmds = append(cmds, m.openLink(m.startLink))
	}

	return tea.Batch(cmds...)
}

func (m *Model) begin() tea.Cmd {
	if m.screen == screenSetup {
		return nil
	}

	cmds := []tea.Cmd{m.startMe(), m.images.requestSupport()}

	if !m.ticking {
		m.ticking = true
		cmds = append(cmds, m.clockTick())
	}

	return tea.Batch(cmds...)
}

// Update handles msg, then brings the terminal's Kitty images in line with what the frame shows.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := m.update(msg)

	return m, tea.Batch(cmd, m.syncKitty())
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if res, ok := msg.(trackedResponse); ok && !m.requests.finish(res.requestID()) {
		return m, nil
	}

	if m.screen == screenSetup {
		return m, m.updateSetup(msg)
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.scrollList()
		m.scrollPicker()
		m.layoutDetail()
	case tea.KeyPressMsg:
		return m, m.handleKey(msg)
	case response[forge.User]:
		return m, m.handleMe(msg)
	case response[forge.Page]:
		return m, m.handleList(msg)
	case response[detailResult]:
		return m, m.handleDetail(msg)
	case response[changesResult]:
		return m, m.handleChanges(msg)
	case response[imageResult]:
		m.handleImage(msg)
	case uv.KittyGraphicsEvent:
		m.images.handleKittyReply(msg)
	case tea.ImageSupportMsg:
		m.images.handleSupport(msg)
		m.relayoutImages()
	case response[repoSearch]:
		m.handleRepoSearch(msg)
	case response[userSearch]:
		m.handleUserSearch(msg)
	case LinkRequest:
		return m, m.handleLink(msg)
	case driverSwitchedMsg:
		m.handleDriverSwitched(msg)
	case browserOpenedMsg:
		m.handleBrowserOpened(msg)
	case imageOpenedMsg:
		m.handleImageOpened(msg)
	case repoSearchDueMsg:
		return m, m.handleRepoSearchDue(msg)
	case userSearchDueMsg:
		return m, m.handleUserSearchDue(msg)
	case listSearchDueMsg:
		return m, m.handleListSearchDue(msg)
	case clockTickMsg:
		return m, m.handleClock()
	case spinner.TickMsg:
		return m, m.handleSpinner(msg)
	}

	return m, nil
}

func (m *Model) updateSetup(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		if m.canSwitch() && key.Matches(msg, m.keys.switchDriver) {
			return m.switchDriver()
		}

		return m.quit()
	case LinkRequest:
		if m.fatalErr != nil {
			return nil
		}

		return m.handleLink(msg)
	case driverSwitchedMsg:
		m.handleDriverSwitched(msg)
	case clockTickMsg:
		m.ticking = false
	}

	return nil
}

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	m.status = statusMessage{}

	if key.Matches(msg, m.keys.forceQuit) {
		return m.quit()
	}

	if m.help.open {
		m.handleHelpKey(msg)

		return nil
	}

	if m.picker != nil {
		return m.handlePickerKey(msg)
	}

	if m.userPicker != nil {
		return m.handleUserPickerKey(msg)
	}

	if m.form != nil {
		return m.handleFormKey(msg)
	}

	if m.search != nil {
		return m.handleSearchKey(msg)
	}

	if m.sortMenu != nil {
		return m.handleSortMenuKey(msg)
	}

	if key.Matches(msg, m.keys.quit) {
		return m.quit()
	}

	if m.screen == screenDetail {
		return m.handleDetailKey(msg)
	}

	if key.Matches(msg, m.keys.refresh) {
		return m.refresh()
	}

	return m.handleListKey(msg)
}

func (m *Model) handleListKey(msg tea.KeyPressMsg) tea.Cmd {
	if tab, ok := tabForKey(msg); ok {
		return m.switchTab(tab)
	}

	switch {
	case key.Matches(msg, m.keys.up):
		m.moveSelection(-1)
	case key.Matches(msg, m.keys.down):
		m.moveSelection(1)
	case key.Matches(msg, m.keys.help):
		m.openHelp()
	case key.Matches(msg, m.keys.open):
		return m.openSelectedDetail()
	case key.Matches(msg, m.keys.filters):
		m.openFilterForm()
	case key.Matches(msg, m.keys.search):
		m.openListSearch()
	case key.Matches(msg, m.keys.sort):
		m.openSortMenu()
	case key.Matches(msg, m.keys.repos):
		return m.openRepoPicker(false)
	case key.Matches(msg, m.keys.browser):
		return m.withSelectionURL(m.openInBrowser)
	case key.Matches(msg, m.keys.copyURL):
		return m.withSelectionURL(m.copyToClipboard)
	case key.Matches(msg, m.keys.switchDriver):
		return m.switchDriver()
	}

	return nil
}

func (m *Model) handleHelpKey(msg tea.KeyPressMsg) {
	switch {
	case key.Matches(msg, m.keys.closeHelp):
		m.help.open = false
	case key.Matches(msg, m.keys.up):
		m.scrollHelp(-1)
	case key.Matches(msg, m.keys.down):
		m.scrollHelp(1)
	}
}

func (m *Model) moveSelection(delta int) {
	m.list.move(delta)
	m.scrollList()
}

func (m *Model) scrollList() {
	m.list.scroll(m.visibleRows())
}

func (m *Model) quit() tea.Cmd {
	m.requests.cancelAll()
	m.images.closed = true

	if deletes := m.kittyDeleteAll(); deletes != "" {
		return tea.Sequence(tea.Raw(deletes), tea.Quit)
	}

	return tea.Quit
}

func (m *Model) refresh() tea.Cmd {
	if m.me.Username == "" {
		return m.startMe()
	}

	return m.startList()
}

func (m *Model) switchTab(tab filter.Tab) tea.Cmd {
	if tab == m.state.ActiveTab {
		return nil
	}

	m.state.ActiveTab = tab
	m.saveState()

	return m.reloadList()
}

func (m *Model) applySort(sort filter.Sort) tea.Cmd {
	active := m.activeFilter()
	orderChanged := active.Sort.Order() != sort.Order()
	active.Sort = sort
	m.state.SetFilter(active)
	m.saveState()
	m.list.arrange(sort)
	m.scrollList()

	if !orderChanged {
		return nil
	}

	m.list.reordering = m.list.loaded

	return m.startList()
}

func (m *Model) reloadList() tea.Cmd {
	m.list = listState{}

	if m.me.Username == "" {
		return nil
	}

	m.loadErr = nil

	return m.startList()
}

func (m *Model) saveState() {
	if m.saver == nil {
		return
	}

	if err := m.saver.Save(m.state); err != nil {
		m.status = statusMessage{text: "Can't save state: " + err.Error(), isError: true}
	}
}

func (m *Model) startMe() tea.Cmd {
	m.loadErr = nil

	return tea.Batch(issue(m.requests, slotMe, m.provider.Me), m.spinner.Tick)
}

func (m *Model) startList() tea.Cmd {
	query, err := m.listQuery()
	m.list.blocked = err

	if err != nil {
		m.requests.cancel(slotList)

		return nil
	}

	m.list.attemptedAt = m.now()
	provider := m.provider
	fetch := func(ctx context.Context) (forge.Page, error) {
		return provider.List(ctx, query)
	}

	return tea.Batch(issue(m.requests, slotList, fetch), m.spinner.Tick)
}

func (m *Model) activeFilter() filter.Filter {
	return m.state.Filter(m.state.ActiveTab, m.me.Username)
}

func (m *Model) listQuery() (forge.Query, error) {
	active := m.activeFilter()
	query, err := active.Query(m.me.Username)

	if err != nil {
		return forge.Query{}, err
	}

	query.Counts = m.countQueries(active.Tab)

	return query, nil
}

func (m *Model) countQueries(active filter.Tab) []forge.CountQuery {
	var counts []forge.CountQuery

	for _, tab := range filter.AllTabs() {
		if tab == active {
			continue
		}

		query, err := m.state.Filter(tab, m.me.Username).Query(m.me.Username)

		if err != nil {
			continue
		}

		counts = append(counts, forge.CountQuery{Tab: string(tab), Query: query})
	}

	return counts
}

func (m *Model) handleMe(res response[forge.User]) tea.Cmd {
	partial, err := partialText(res.err)

	if err != nil {
		m.loadErr = err

		return nil
	}

	m.me = res.value
	m.state.Upgrade(m.me.Username)
	m.showPartial(partial)

	return m.startList()
}

func (m *Model) handleList(res response[forge.Page]) tea.Cmd {
	partial, err := partialText(res.err)

	if err != nil {
		m.recordListError(err)

		return nil
	}

	page := res.value
	page.Items = filter.Arrange(page.Items, m.activeFilter().Sort)
	m.list.apply(page)
	m.dropStaleDetails(page.Items)
	m.list.updatedAt = m.now()
	m.list.refreshErr = nil
	m.list.reordering = false
	m.loadErr = nil
	m.scrollList()
	m.rememberTabCounts(res.value)
	m.showPartial(partial)

	return nil
}

func (m *Model) rememberTabCounts(page forge.Page) {
	counts := maps.Clone(page.TabCounts)

	if counts == nil {
		counts = map[string]int{}
	}

	counts[string(m.state.ActiveTab)] = page.Total
	m.tabCounts = counts
}

func (m *Model) recordListError(err error) {
	var notFound forge.UserNotFoundError

	switch {
	case errors.As(err, &notFound):
		m.list = listState{blocked: err}
		delete(m.tabCounts, string(m.state.ActiveTab))
	case m.list.loaded:
		m.list.refreshErr = err
		m.list.reordering = false
		m.scrollList()
	default:
		m.loadErr = err
	}
}

func (m *Model) showPartial(text string) {
	if text == "" {
		return
	}

	m.status = statusMessage{text: text, isError: true}
}

func (m *Model) handleClock() tea.Cmd {
	if !m.refreshDue() {
		return m.clockTick()
	}

	return tea.Batch(m.clockTick(), m.startList())
}

func (m *Model) refreshDue() bool {
	if m.me.Username == "" || m.list.blocked != nil || m.requests.busy(slotList) {
		return false
	}

	return m.now().Sub(m.list.attemptedAt) >= refreshInterval
}

func (m *Model) handleSpinner(msg spinner.TickMsg) tea.Cmd {
	if !m.requests.anyBusy() {
		return nil
	}

	var cmd tea.Cmd
	m.spinner, cmd = m.spinner.Update(msg)

	return cmd
}

func warningStatus(warnings []error) statusMessage {
	if len(warnings) == 0 {
		return statusMessage{}
	}

	return statusMessage{text: errors.Join(warnings...).Error(), isError: true}
}
