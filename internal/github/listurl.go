package github

import (
	"net/url"
	"slices"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const pullsPath = "/pulls"

var (
	openAnyGroup = forge.StateGroup{State: forge.StateOpen, Draft: forge.DraftAny}
	mergedGroup  = forge.StateGroup{State: forge.StateMerged, Draft: forge.DraftAny}
	closedGroup  = forge.StateGroup{State: forge.StateClosed, Draft: forge.DraftAny}
)

type stateUnion struct {
	groups     []forge.StateGroup
	qualifiers []string
}

var stateUnions = []stateUnion{
	{groups: []forge.StateGroup{openAnyGroup, mergedGroup, closedGroup}},
	{groups: []forge.StateGroup{mergedGroup, closedGroup}, qualifiers: []string{"is:closed"}},
	{groups: []forge.StateGroup{openAnyGroup, closedGroup}, qualifiers: []string{"is:unmerged"}},
}

func listURL(host string, q forge.Query) string {
	states, ok := urlStates(q.Groups)

	if !ok {
		return ""
	}

	src, err := newSource(q)

	if err != nil {
		return ""
	}

	link := url.URL{Scheme: "https", Host: host, Path: pullsPath, RawQuery: url.Values{"q": {src.search.query(states)}}.Encode()}

	return link.String()
}

func urlStates(groups []forge.StateGroup) ([]string, bool) {
	if len(groups) == 1 {
		return stateQualifiers(groups[0]), true
	}

	for _, union := range stateUnions {
		if sameGroups(groups, union.groups) {
			return union.qualifiers, true
		}
	}

	return nil, false
}

func sameGroups(got, want []forge.StateGroup) bool {
	if len(got) != len(want) {
		return false
	}

	for _, group := range want {
		if !slices.Contains(got, group) {
			return false
		}
	}

	return true
}
