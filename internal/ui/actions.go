package ui

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"

	tea "charm.land/bubbletea/v2"
)

type browserOpenedMsg struct {
	url string
	err error
}

func SystemOpener() func(string) error {
	return func(link string) error {
		if !IsWebURL(link) {
			return fmt.Errorf("not an http(s) link: %s", link)
		}

		return openCommand(runtime.GOOS, link).Run()
	}
}

func IsWebURL(raw string) bool {
	parsed, err := url.Parse(raw)

	if err != nil || parsed.Host == "" {
		return false
	}

	return parsed.Scheme == "https" || parsed.Scheme == "http"
}

// Windows goes through rundll32, not cmd /c start: cmd would treat & in a URL as a command separator.
func openCommand(goos, link string) *exec.Cmd {
	switch goos {
	case "darwin":
		return exec.Command("open", link)
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	default:
		return exec.Command("xdg-open", link)
	}
}

func (m *Model) openInBrowser(link string) tea.Cmd {
	if link == "" {
		return nil
	}

	open := m.openURL

	return func() tea.Msg {
		return browserOpenedMsg{url: link, err: open(link)}
	}
}

func (m *Model) handleBrowserOpened(msg browserOpenedMsg) {
	if msg.err != nil {
		m.status = statusMessage{text: "Can't open the browser: " + msg.err.Error(), isError: true}

		return
	}

	m.status = statusMessage{text: "opened in the browser"}
}

func (m *Model) copyToClipboard(link string) tea.Cmd {
	if link == "" {
		return nil
	}

	m.status = statusMessage{text: "copied " + link}

	return tea.SetClipboard(link)
}

func (m *Model) withSelectionURL(act func(string) tea.Cmd) tea.Cmd {
	link, ok := m.selectionURL()

	if !ok {
		m.status = statusMessage{text: "No single " + m.terms.Name + " page shows this filter (several repos or a mix of states)"}

		return nil
	}

	return act(link)
}

func (m *Model) selectionURL() (string, bool) {
	if m.list.footerSelected() {
		return m.fullListURL()
	}

	item, ok := m.list.selectedItem()

	if !ok {
		return "", true
	}

	return item.URL, true
}

func (m *Model) fullListURL() (string, bool) {
	query, err := m.activeFilter().Query(m.me.Username)

	if err != nil {
		return "", true
	}

	link := m.provider.ListURL(query)

	return link, link != ""
}
