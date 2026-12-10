package ui

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	skeletonIndent = 8
	errorTextWidth = 72
	errorBoxMargin = 10
)

var skeletonWidths = [][2]int{{62, 40}, {48, 34}, {70, 44}, {55, 30}, {66, 42}, {44, 36}}

type errorNotice struct {
	title   string
	text    string
	action  string
	command string
}

func (m *Model) errorHeadline() string {
	switch {
	case errors.Is(m.loadErr, forge.ErrUnauthorized):
		return "not logged in"
	case errors.Is(m.loadErr, forge.ErrToolMissing):
		return m.terms.Tool + " not found"
	}

	return "load failed"
}

func (m *Model) renderLoading() string {
	active := m.activeFilter()
	text := " Loading " + m.terms.LongNounPlural + " · " + active.Tab.Label() + " · " + active.StatesText() + " · " + active.ReposText()
	lines := []string{m.styles.accent.Render(m.spinner.View()) + m.styles.subtext.Render(text), ""}

	return strings.Join(append(lines, m.skeletonRows()...), "\n")
}

func (m *Model) skeletonRows() []string {
	bar := lipgloss.NewStyle().Background(m.styles.palette.Selection)
	usable := max(m.width-skeletonIndent, 0)
	lines := make([]string, 0, 3*len(skeletonWidths))

	for _, widths := range skeletonWidths {
		lines = append(lines,
			bar.Render(strings.Repeat(" ", usable*widths[0]/100)),
			strings.Repeat(" ", skeletonIndent)+bar.Render(strings.Repeat(" ", usable*widths[1]/100)),
			"",
		)
	}

	return lines
}

func (m *Model) renderEmpty(height int) string {
	active := m.activeFilter()
	text := fmt.Sprintf("Nothing in %s is %s in %s%s.", active.Tab.Label(), statesPhrase(active.SelectedStateNames()), reposPhrase(active.Repos), searchPhrase(active.SearchText()))

	return m.renderEmptyState(height, "No "+m.terms.LongNounPlural, text, m.emptyStateKeys())
}

func (m *Model) renderBlocked(height int) string {
	var notFound forge.UserNotFoundError

	switch {
	case errors.Is(m.list.blocked, filter.ErrNeedsScope):
		return m.renderEmptyState(height, capitalize(m.list.blocked.Error()), "Pick at least one repo, or set an assignee, reviewer or author.", m.scopeKeys())
	case errors.As(m.list.blocked, &notFound):
		return m.renderEmptyState(height, capitalize(notFound.Error()), "Check the people in the "+m.state.ActiveTab.Label()+" filters.", m.emptyStateKeys())
	}

	return m.renderEmptyState(height, capitalize(m.list.blocked.Error()), "", plainHints(m.keys.filters))
}

func (m *Model) emptyStateKeys() string {
	return fmt.Sprintf("%s change filters · %s other lists", keyText(m.keys.filters), keyText(m.keys.tabs))
}

func (m *Model) scopeKeys() string {
	return fmt.Sprintf("%s pick repos · %s", keyText(m.keys.repos), plainHints(m.keys.filters))
}

func (m *Model) renderEmptyState(height int, title, text, keys string) string {
	lines := []string{m.styles.text.Bold(true).Render(title)}

	if text != "" {
		lines = append(lines, m.styles.dim.Render(text))
	}

	lines = append(lines, "", m.styles.accent.Render(keys))

	return lipgloss.Place(m.width, height, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center, lines...))
}

func (m *Model) renderLoadError(height int) string {
	notice := m.loadErrorNotice()
	lines := []string{m.styles.errText.Bold(true).Render(notice.title)}

	for _, line := range wrapWords(notice.text, m.errorTextWidth()) {
		lines = append(lines, m.styles.text.Render(line))
	}

	lines = append(lines, m.styles.subtext.Render(notice.action))

	if notice.command != "" {
		lines = append(lines, m.styles.peach.Render(notice.command))
	}

	box := m.styles.errorBox.Render(strings.Join(lines, "\n"))

	return lipgloss.Place(m.width, height, lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) errorTextWidth() int {
	return max(min(errorTextWidth, m.width-errorBoxMargin), 1)
}

func (m *Model) loadErrorNotice() errorNotice {
	tool := m.terms.Tool

	switch {
	case errors.Is(m.loadErr, forge.ErrUnauthorized):
		return errorNotice{
			title:   "Can't reach " + m.terms.Name,
			text:    fmt.Sprintf("%s is not logged in to %s%s.", tool, m.host, authStatus(m.loadErr)),
			action:  "Log in from any shell pane, then press r here:",
			command: tool + " auth login --hostname " + m.host,
		}
	case errors.Is(m.loadErr, forge.ErrToolMissing):
		return errorNotice{
			title:   tool + " not found",
			text:    toolIntro(m.terms),
			action:  "Install it from any shell pane, then press r here:",
			command: installCommand(m.terms),
		}
	case errors.Is(m.loadErr, forge.ErrTimeout), errors.Is(m.loadErr, forge.ErrNetwork):
		return errorNotice{title: "Can't reach " + m.terms.Name, text: sentence(m.loadErr), action: "Check the connection, then press r here."}
	}

	return errorNotice{title: "Can't load " + m.terms.LongNounPlural, text: sentence(m.loadErr), action: "Press r to retry."}
}

func ToolMissingSetupText(terms forge.Terms) string {
	return fmt.Sprintf("%s not found: %s Install it from any shell pane (%s), then reopen this tab", terms.Tool, toolIntro(terms), installCommand(terms))
}

func toolIntro(terms forge.Terms) string {
	return fmt.Sprintf("herdr-forge talks to %s through the %s CLI.", terms.Name, terms.Tool)
}

func installCommand(terms forge.Terms) string {
	return "brew install " + terms.Tool
}

func authStatus(err error) string {
	var auth forge.AuthError

	if !errors.As(err, &auth) || auth.Status == 0 {
		return ""
	}

	return fmt.Sprintf(" (%d %s)", auth.Status, http.StatusText(auth.Status))
}

func (m *Model) listNotices() []string {
	var lines []string

	if m.list.refreshErr != nil {
		lines = append(lines, m.refreshBanner())
	}

	if missing := m.list.page.MissingRepos; len(missing) > 0 {
		lines = append(lines, m.styles.errText.Render(strings.Join(missing, ", ")+": not found or no access"))
	}

	return lines
}

func (m *Model) refreshBanner() string {
	background := m.styles.palette.ErrorBg
	retry := m.styles.accent.Background(background).Render(keyText(m.keys.retry)) +
		m.styles.dim.Background(background).Render(" "+m.keys.retry.Help().Desc+" ")
	age := longAge(m.now().Sub(m.list.updatedAt))
	text := fmt.Sprintf("%s Refresh failed: %s Showing the list from %s ago.", failedGlyph, sentence(m.list.refreshErr), age)
	textWidth := max(m.width-lipgloss.Width(retry)-1, 0)

	return m.styles.errText.Background(background).Render(" "+fitText(text, textWidth)) + retry
}

func statesPhrase(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}

	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

func searchPhrase(search string) string {
	if search == "" {
		return ""
	}

	return " and matches " + filter.QuotedSearch(search)
}

func reposPhrase(repos []string) string {
	switch len(repos) {
	case 0:
		return filter.AllReposText
	case 1:
		return repos[0]
	}

	return forge.CountPhrase(len(repos), "repo", "repos")
}
