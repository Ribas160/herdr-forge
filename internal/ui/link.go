package ui

import (
	"errors"
	"net/url"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

type LinkRequest struct {
	URL      string
	FromPane string
}

func (m *Model) waitForLink() tea.Cmd {
	links := m.links

	if links == nil {
		return nil
	}

	return func() tea.Msg {
		link, ok := <-links

		if !ok {
			return nil
		}

		return link
	}
}

func (m *Model) handleLink(link LinkRequest) tea.Cmd {
	return tea.Batch(m.openLink(link), m.waitForLink())
}

func (m *Model) openLink(link LinkRequest) tea.Cmd {
	link.URL = forge.CleanText(link.URL)
	link.FromPane = forge.CleanText(link.FromPane)
	index, ref, err := m.routeLink(link.URL)

	if err != nil {
		m.status = statusMessage{text: err.Error(), isError: true}

		return nil
	}

	var switched tea.Cmd

	if index != m.active {
		switched = m.activateDriver(index)
	}

	m.closeOverlays()

	return tea.Batch(switched, m.openDetail(m.linkSeed(ref, link.URL), &link))
}

func (m *Model) routeLink(raw string) (int, forge.Ref, error) {
	for _, index := range m.driverOrder() {
		provider := m.drivers[index].Provider

		if provider == nil {
			continue
		}

		if ref, ok := provider.ParseURL(raw); ok {
			return index, ref, nil
		}
	}

	return m.active, forge.Ref{}, m.linkError(raw)
}

func (m *Model) linkError(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))

	if err != nil || parsed.Host == "" {
		return unknownLinkError(m.terms, raw)
	}

	for _, driver := range m.drivers {
		if driver.Provider != nil && strings.EqualFold(parsed.Host, driver.Host) {
			return unknownLinkError(driver.Terms, raw)
		}
	}

	return errors.New(m.terms.Noun + " is on another " + m.terms.Name + " host (" + parsed.Host + ")")
}

func unknownLinkError(terms forge.Terms, raw string) error {
	return errors.New(terms.Noun + " link not recognised: " + raw)
}

func (m *Model) linkSeed(ref forge.Ref, raw string) forge.ChangeRequest {
	for _, item := range m.list.page.Items {
		if item.Ref == ref {
			return item
		}
	}

	return forge.ChangeRequest{Ref: ref, URL: raw}
}

func (m *Model) closeOverlays() {
	m.help.open = false
	m.closeRepoPicker()
	m.closeUserPicker()
	m.form = nil
	m.sortMenu = nil
}

func (m *Model) renderBreadcrumb() string {
	origin := "↩ opened from a link"

	if from := m.detail.link.FromPane; from != "" {
		origin += " in pane " + from
	}

	return fitText(m.styles.dim.Render(origin+" · ")+m.styles.accent.Render("esc back to list"), m.width)
}
