package filter

import (
	"errors"
	"slices"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

type Tab string

const (
	TabAssigned Tab = "assigned"
	TabReview   Tab = "review"
	TabAuthored Tab = "authored"
	TabCustom   Tab = "custom"
)

var (
	ErrNoState    = errors.New("pick at least one state")
	ErrNeedsScope = errors.New("needs a scope")
)

const (
	MaxRepos       = 50
	MaxSearchRunes = 100
	AllReposText   = "all repos"
)

var stateOrder = []forge.State{forge.StateOpen, forge.StateDraft, forge.StateMerged, forge.StateClosed}

type Filter struct {
	Tab      Tab           `json:"tab"`
	States   []forge.State `json:"states"`
	Repos    []string      `json:"repos"`
	Assignee string        `json:"assignee"`
	Reviewer string        `json:"reviewer"`
	Author   string        `json:"author"`
	Search   string        `json:"search,omitempty"`
	Sort     Sort          `json:"sort,omitempty"`
}

type SummaryItem struct {
	Key   string
	Value string
}

func AllStates() []forge.State {
	return slices.Clone(stateOrder)
}

func AllTabs() []Tab {
	return []Tab{TabAssigned, TabReview, TabAuthored, TabCustom}
}

func (t Tab) Label() string {
	switch t {
	case TabAssigned:
		return "Assigned to me"
	case TabReview:
		return "Review requested"
	case TabAuthored:
		return "Authored by me"
	case TabCustom:
		return "Custom"
	}

	return string(t)
}

func (t Tab) PresetRole() (forge.Role, bool) {
	switch t {
	case TabAssigned:
		return forge.RoleAssignee, true
	case TabReview:
		return forge.RoleReviewer, true
	case TabAuthored:
		return forge.RoleAuthor, true
	}

	return "", false
}

func PeopleRoles() []forge.Role {
	return []forge.Role{forge.RoleAssignee, forge.RoleReviewer, forge.RoleAuthor}
}

func Default(tab Tab, me string) Filter {
	f := Filter{Tab: tab, States: []forge.State{forge.StateOpen, forge.StateDraft}}

	if role, ok := tab.PresetRole(); ok {
		f.SetPerson(role, me)
	}

	return f
}

func (f Filter) DiffersFromPreset(me string) bool {
	preset := Default(f.Tab, me)

	if !slices.Equal(f.SelectedStateNames(), preset.SelectedStateNames()) || len(f.Repos) > 0 || f.SearchText() != "" {
		return true
	}

	if f.Sort.Normalized() != preset.Sort.Normalized() {
		return true
	}

	for _, role := range PeopleRoles() {
		if !strings.EqualFold(f.Person(role), preset.Person(role)) {
			return true
		}
	}

	return false
}

func (f Filter) Person(role forge.Role) string {
	switch role {
	case forge.RoleAssignee:
		return normalizeUsername(f.Assignee)
	case forge.RoleReviewer:
		return normalizeUsername(f.Reviewer)
	case forge.RoleAuthor:
		return normalizeUsername(f.Author)
	}

	return ""
}

func (f *Filter) SetPerson(role forge.Role, username string) {
	switch role {
	case forge.RoleAssignee:
		f.Assignee = username
	case forge.RoleReviewer:
		f.Reviewer = username
	case forge.RoleAuthor:
		f.Author = username
	}
}

func (f *Filter) ToggleState(state forge.State) {
	selected := slices.Contains(f.States, state)
	var states []forge.State

	for _, candidate := range stateOrder {
		keep := slices.Contains(f.States, candidate)

		if candidate == state {
			keep = !selected
		}

		if keep {
			states = append(states, candidate)
		}
	}

	f.States = states
}

func (f Filter) Validate() error {
	if len(f.States) == 0 {
		return ErrNoState
	}

	if len(f.Repos) == 0 && f.rootRole() == "" {
		return ErrNeedsScope
	}

	return nil
}

func (f Filter) Query(me string) (forge.Query, error) {
	if err := f.Validate(); err != nil {
		return forge.Query{}, err
	}

	root := f.rootRole()

	return forge.Query{
		Groups:       stateGroups(f.States),
		Repos:        slices.Clone(f.Repos),
		Root:         root,
		RootIsViewer: root != "" && me != "" && strings.EqualFold(f.Person(root), me),
		Assignee:     f.Person(forge.RoleAssignee),
		Reviewer:     f.Person(forge.RoleReviewer),
		Author:       f.Person(forge.RoleAuthor),
		Search:       f.SearchText(),
		Order:        f.Sort.Order(),
	}, nil
}

func (f Filter) SearchText() string {
	return NormalizeSearch(f.Search)
}

func NormalizeSearch(text string) string {
	runes := []rune(strings.TrimSpace(text))

	return strings.TrimSpace(string(runes[:min(len(runes), MaxSearchRunes)]))
}

func (f Filter) rootRole() forge.Role {
	for _, role := range PeopleRoles() {
		if f.Person(role) != "" {
			return role
		}
	}

	return ""
}

func stateGroups(states []forge.State) []forge.StateGroup {
	var groups []forge.StateGroup

	if group, ok := openGroup(states); ok {
		groups = append(groups, group)
	}

	for _, state := range []forge.State{forge.StateMerged, forge.StateClosed} {
		if slices.Contains(states, state) {
			groups = append(groups, forge.StateGroup{State: state, Draft: forge.DraftAny})
		}
	}

	return groups
}

func openGroup(states []forge.State) (forge.StateGroup, bool) {
	open := slices.Contains(states, forge.StateOpen)
	draft := slices.Contains(states, forge.StateDraft)

	switch {
	case open && draft:
		return forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftAny}, true
	case open:
		return forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftExcluded}, true
	case draft:
		return forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftOnly}, true
	}

	return forge.StateGroup{}, false
}

func (f Filter) SelectedStateNames() []string {
	var names []string

	for _, state := range stateOrder {
		if slices.Contains(f.States, state) {
			names = append(names, string(state))
		}
	}

	return names
}

func (f Filter) StatesText() string {
	names := f.SelectedStateNames()

	if len(names) == 0 {
		return "none"
	}

	return strings.Join(names, ", ")
}

func (f Filter) ReposText() string {
	if len(f.Repos) == 0 {
		return AllReposText
	}

	return strings.Join(f.Repos, ", ")
}

func (f Filter) Summary() []SummaryItem {
	summary := []SummaryItem{
		{Key: "state", Value: f.StatesText()},
		{Key: "repos", Value: f.ReposText()},
	}

	for _, role := range PeopleRoles() {
		summary = append(summary, SummaryItem{Key: string(role), Value: PersonText(f.Person(role))})
	}

	if search := f.SearchText(); search != "" {
		summary = append(summary, SummaryItem{Key: "search", Value: QuotedSearch(search)})
	}

	return append(summary, SummaryItem{Key: "sort", Value: f.Sort.Label()})
}

func QuotedSearch(text string) string {
	return "“" + text + "”"
}

func PersonText(username string) string {
	if username == "" {
		return "any"
	}

	return "@" + username
}

func normalizeUsername(username string) string {
	return strings.TrimPrefix(strings.TrimSpace(username), "@")
}
