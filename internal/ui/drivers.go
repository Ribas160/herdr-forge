package ui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

type driverSwitchedMsg struct {
	err error
}

func cleanDrivers(drivers []Driver) []Driver {
	cleaned := make([]Driver, 0, len(drivers))

	for _, driver := range drivers {
		driver.Provider = forge.Clean(driver.Provider)

		if driver.Provider != nil {
			driver.Terms = driver.Provider.Terms()
		}

		cleaned = append(cleaned, driver)
	}

	return cleaned
}

func (m *Model) driverIndex(id string) int {
	for i, driver := range m.drivers {
		if driver.ID == id {
			return i
		}
	}

	return 0
}

func (m *Model) useDriver(index int) {
	m.active = index
	m.screen = screenList

	if index < len(m.drivers) {
		driver := m.drivers[index]
		m.provider, m.terms, m.host, m.setupErr = driver.Provider, driver.Terms, driver.Host, driver.SetupErr
		m.state, m.saver = driver.State, driver.Saver
	}

	if m.fatalErr != nil || m.setupErr != nil || m.provider == nil {
		m.screen = screenSetup
	}
}

func (m *Model) canSwitch() bool {
	return m.fatalErr == nil && len(m.drivers) > 1
}

func (m *Model) nextDriver() int {
	return (m.active + 1) % len(m.drivers)
}

func (m *Model) switchDriver() tea.Cmd {
	if !m.canSwitch() {
		return nil
	}

	return m.activateDriver(m.nextDriver())
}

func (m *Model) activateDriver(index int) tea.Cmd {
	m.drivers[m.active].State = m.state
	m.requests.cancelAll()
	m.clearDriverView()
	m.useDriver(index)

	return tea.Batch(m.announceSwitch(), m.begin())
}

func (m *Model) clearDriverView() {
	m.closeOverlays()
	m.search = nil
	m.detail = nil
	m.details = map[forge.Ref]forge.Detail{}
	m.changes = map[forge.Ref]forge.Changes{}
	m.images.reset()
	m.me = forge.User{}
	m.loadErr = nil
	m.list = listState{}
	m.tabCounts = nil
	m.status = statusMessage{}
}

func (m *Model) announceSwitch() tea.Cmd {
	if m.onSwitch == nil {
		return nil
	}

	notify, id := m.onSwitch, m.drivers[m.active].ID

	return func() tea.Msg {
		return driverSwitchedMsg{err: notify(id)}
	}
}

func (m *Model) handleDriverSwitched(msg driverSwitchedMsg) {
	if msg.err != nil {
		m.status = statusMessage{text: msg.err.Error(), isError: true}
	}
}

// driverOrder tries the active driver first, so a link both could parse stays where the user is.
func (m *Model) driverOrder() []int {
	if len(m.drivers) == 0 {
		return nil
	}

	order := []int{m.active}

	for i := range m.drivers {
		if i != m.active {
			order = append(order, i)
		}
	}

	return order
}

func (m *Model) switchHint() key.Binding {
	binding := m.keys.switchDriver
	binding.SetHelp(keyText(binding), m.drivers[m.nextDriver()].Terms.Name)

	return binding
}

func (m *Model) withSwitchHint(hints []key.Binding) []key.Binding {
	if !m.canSwitch() || len(hints) == 0 {
		return hints
	}

	last := len(hints) - 1

	return append(append(hints[:last:last], m.switchHint()), hints[last])
}

func (m *Model) setupCloseText() string {
	if !m.canSwitch() {
		return "press any key to close"
	}

	return "press " + keyText(m.keys.switchDriver) + " for " + m.drivers[m.nextDriver()].Terms.Name + " · any other key to close"
}
