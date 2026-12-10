package ui

import (
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
)

const listSearchDelay = 300 * time.Millisecond

type listSearch struct {
	text string
	seq  int
}

type listSearchDueMsg struct {
	seq int
}

func (m *Model) openListSearch() {
	if m.me.Username == "" {
		return
	}

	m.search = &listSearch{text: m.activeFilter().SearchText()}
}

func (m *Model) handleSearchKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.searchDone):
		text := m.search.text
		m.search = nil

		return m.applySearch(text)
	case key.Matches(msg, m.keys.searchClear):
		m.search = nil

		return m.applySearch("")
	}

	text, ok := editSearchText(m.search.text, msg)

	if !ok || text == m.search.text {
		return nil
	}

	m.search.text = text
	m.search.seq++
	seq := m.search.seq

	return m.after(listSearchDelay, func(time.Time) tea.Msg {
		return listSearchDueMsg{seq: seq}
	})
}

func (m *Model) handleListSearchDue(msg listSearchDueMsg) tea.Cmd {
	if m.search == nil || msg.seq != m.search.seq {
		return nil
	}

	return m.applySearch(m.search.text)
}

func (m *Model) applySearch(text string) tea.Cmd {
	current := m.activeFilter()
	search := filter.NormalizeSearch(text)

	if current.SearchText() == search {
		return nil
	}

	current.Search = search
	m.state.SetFilter(current)
	m.saveState()

	return m.reloadList()
}

func (m *Model) renderSearchBox() string {
	prefix := "search "
	text := fitTail(m.search.text, m.width-lipgloss.Width(prefix+textCursor))

	return m.styles.dim.Render(prefix) + m.styles.text.Render(text) + m.styles.accent.Render(textCursor)
}
