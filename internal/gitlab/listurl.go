package gitlab

import (
	"net/url"
	"slices"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	dashboardMergeRequestsPath = "/dashboard/merge_requests"
	projectMergeRequestsPath   = "/-/merge_requests"
)

var allStateGroups = []forge.StateGroup{
	{State: forge.StateOpen, Draft: forge.DraftAny},
	{State: forge.StateMerged, Draft: forge.DraftAny},
	{State: forge.StateClosed, Draft: forge.DraftAny},
}

func listURL(host string, q forge.Query) string {
	path, pathOK := listPath(q)
	state, stateOK := listState(q.Groups)

	if !pathOK || !stateOK {
		return ""
	}

	link := url.URL{Scheme: "https", Host: host, Path: path, RawQuery: listParams(q, state).Encode()}

	return link.String()
}

func listPath(q forge.Query) (string, bool) {
	switch {
	case len(q.Repos) == 1:
		return "/" + q.Repos[0] + projectMergeRequestsPath, true
	case len(q.Repos) == 0 && q.Assignee+q.Reviewer+q.Author != "":
		return dashboardMergeRequestsPath, true
	}

	return "", false
}

func listState(groups []forge.StateGroup) (string, bool) {
	switch {
	case len(groups) == 1:
		return gitlabState(groups[0].State), true
	case coversAllStates(groups):
		return "all", true
	}

	return "", false
}

func coversAllStates(groups []forge.StateGroup) bool {
	for _, group := range allStateGroups {
		if !slices.Contains(groups, group) {
			return false
		}
	}

	return true
}

func listParams(q forge.Query, state string) url.Values {
	params := url.Values{"sort": {webSort(q.Order)}, "state": {state}}
	setIfPresent(params, "assignee_username", q.Assignee)
	setIfPresent(params, "reviewer_username", q.Reviewer)
	setIfPresent(params, "author_username", q.Author)
	setIfPresent(params, "search", q.Search)

	if len(q.Groups) == 1 {
		setIfPresent(params, "draft", draftParam(q.Groups[0].Draft))
	}

	return params
}

func draftParam(draft forge.DraftFilter) string {
	switch draft {
	case forge.DraftOnly:
		return "yes"
	case forge.DraftExcluded:
		return "no"
	default:
		return ""
	}
}

func setIfPresent(params url.Values, name, value string) {
	if value == "" {
		return
	}

	params.Set(name, value)
}
