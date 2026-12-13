package github

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	listPageSize    = 30
	reviewerLimit   = 20
	threadLimit     = 100
	repoSearchLimit = 20
	userSearchLimit = 20
	orgLimit        = 100
)

const (
	listAlias  = "list"
	reposAlias = "repos"
	rootAlias  = "root"
)

var prFieldsFragment = fmt.Sprintf(`fragment PRFields on PullRequest {
  number
  title
  url
  isDraft
  state
  repository { nameWithOwner }
  author { login }
  reviewRequests(first: %[1]d) { nodes { requestedReviewer { ... on User { login } ... on Bot { login } ... on Mannequin { login } ... on Team { combinedSlug } } } }
  latestReviews(first: %[1]d) { nodes { state author { login } } }
  headRefName
  baseRefName
  updatedAt
  reviewDecision
  statusCheckRollup { state }
  totalCommentsCount
  reviewThreads(first: %[2]d) { totalCount nodes { isResolved } }
  additions
  deletions
  changedFiles
}
`, reviewerLimit, threadLimit)

// mergeability is computed on demand and slows a list search until GitHub answers HTTP 502,
// so only open lists ask for it.
const mergeFieldsFragment = `fragment MergeFields on PullRequest {
  mergeable
  mergeStateStatus
}
`

const meQuery = `query Me {
  viewer { login name }
}
`

var detailQuery = fmt.Sprintf(`query Detail($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      ...PRFields
      ...MergeFields
      createdAt
      body
      assignees(first: %[1]d) { nodes { login } }
      labels(first: %[1]d) { nodes { name } }
      commits { totalCount }
      headRefOid
      comments(first: %[1]d) { pageInfo { hasNextPage } nodes { url author { login } body createdAt } }
      reviews(first: %[1]d) { pageInfo { hasNextPage } nodes { url author { login } body state submittedAt } }
      reviewThreads(first: %[1]d) {
        pageInfo { hasNextPage }
        nodes {
          isResolved
          path
          line
          originalLine
          diffSide
          comments(first: %[1]d) { nodes { url author { login } body createdAt } }
        }
      }
      statusCheckRollup {
        contexts(first: %[1]d) {
          pageInfo { hasNextPage }
          nodes {
            __typename
            ... on CheckRun { name status conclusion detailsUrl url startedAt completedAt checkSuite { app { name } workflowRun { databaseId workflow { name } } } }
            ... on StatusContext { context state targetUrl createdAt }
          }
        }
      }
    }
  }
}

`, threadLimit) + prFieldsFragment + mergeFieldsFragment

var (
	errNoScope  = errors.New("pull request query needs repos or a person")
	errNoGroups = errors.New("pull request query needs at least one state group")
)

type source struct {
	search   prSearch
	repos    []string
	rootUser string
}

type document struct {
	text string
	vars map[string]any
}

type countSource struct {
	tab    string
	src    source
	groups []forge.StateGroup
}

func newSource(q forge.Query) (source, error) {
	if len(q.Groups) == 0 {
		return source{}, errNoGroups
	}

	search, err := newPRSearch(q)

	if err != nil {
		return source{}, err
	}

	src := source{search: search, repos: q.Repos}

	if len(q.Repos) > 0 {
		return src, nil
	}

	root := rootLogin(q)

	if root == "" {
		return source{}, errNoScope
	}

	if !q.RootIsViewer {
		src.rootUser = root
	}

	return src, nil
}

func rootLogin(q forge.Query) string {
	switch q.Root {
	case forge.RoleAssignee:
		return q.Assignee
	case forge.RoleReviewer:
		return q.Reviewer
	case forge.RoleAuthor:
		return q.Author
	}

	return ""
}

type param struct {
	name    string
	gqlType string
	value   any
}

func listDocument(src source, group forge.StateGroup, withScope bool) document {
	params := []param{{name: "query", gqlType: "String!", value: src.search.query(stateQualifiers(group))}}
	checkRepos := withScope && len(src.repos) > 0
	checkRoot := withScope && src.rootUser != ""

	if checkRepos {
		params = append(params, param{name: "repos", gqlType: "String!", value: repoExistenceQuery(src.repos)})
	}

	if checkRoot {
		params = append(params, param{name: "root", gqlType: "String!", value: src.rootUser})
	}

	w := &queryWriter{}
	w.open("query " + listOperation(group) + declarations(params))
	w.open(fmt.Sprintf("%s: search(query: $query, type: ISSUE, first: %d)", listAlias, listPageSize))
	w.line("issueCount")
	w.line("nodes { " + nodeSpreads(group) + " }")
	w.close()

	if checkRepos {
		w.line(fmt.Sprintf("%s: search(query: $repos, type: REPOSITORY, first: %d) { nodes { ... on Repository { nameWithOwner } } }", reposAlias, len(src.repos)))
	}

	if checkRoot {
		w.line(rootAlias + ": user(login: $root) { login }")
	}

	w.close()
	w.line("")

	return document{text: w.String() + listFragments(group), vars: values(params)}
}

func nodeSpreads(group forge.StateGroup) string {
	if group.State == forge.StateOpen {
		return "...PRFields ...MergeFields"
	}

	return "...PRFields"
}

func listFragments(group forge.StateGroup) string {
	if group.State == forge.StateOpen {
		return prFieldsFragment + "\n" + mergeFieldsFragment
	}

	return prFieldsFragment
}

func countsDocument(counts []countSource) document {
	var params []param

	for i, count := range counts {
		for j, group := range count.groups {
			params = append(params, param{name: countAlias(i, j), gqlType: "String!", value: count.src.search.query(stateQualifiers(group))})
		}
	}

	w := &queryWriter{}
	w.open("query TabCounts" + declarations(params))

	for _, p := range params {
		w.line(fmt.Sprintf("%[1]s: search(query: $%[1]s, type: ISSUE, first: 0) { issueCount }", p.name))
	}

	w.close()

	return document{text: w.String(), vars: values(params)}
}

func declarations(params []param) string {
	if len(params) == 0 {
		return ""
	}

	parts := make([]string, 0, len(params))
	for _, p := range params {
		parts = append(parts, fmt.Sprintf("$%s: %s", p.name, p.gqlType))
	}

	return "(" + strings.Join(parts, ", ") + ")"
}

func values(params []param) map[string]any {
	if len(params) == 0 {
		return nil
	}

	vars := make(map[string]any, len(params))
	for _, p := range params {
		vars[p.name] = p.value
	}

	return vars
}

func listOperation(group forge.StateGroup) string {
	switch group.State {
	case forge.StateMerged:
		return "ListMerged"
	case forge.StateClosed:
		return "ListClosed"
	}

	return "ListOpen"
}

func countAlias(count, group int) string {
	return fmt.Sprintf("c%d_g%d", count, group)
}

type queryWriter struct {
	builder strings.Builder
	depth   int
}

func (w *queryWriter) line(text string) {
	if text != "" {
		w.builder.WriteString(strings.Repeat("  ", w.depth))
		w.builder.WriteString(text)
	}

	w.builder.WriteByte('\n')
}

func (w *queryWriter) open(text string) {
	w.line(text + " {")
	w.depth++
}

func (w *queryWriter) close() {
	w.depth--
	w.line("}")
}

func (w *queryWriter) String() string {
	return w.builder.String()
}

func viewerReposDocument() document {
	return document{text: fmt.Sprintf(`query SearchRepos {
  viewer {
    repositories(first: %d, isArchived: false, affiliations: [OWNER, COLLABORATOR, ORGANIZATION_MEMBER], ownerAffiliations: [OWNER, COLLABORATOR, ORGANIZATION_MEMBER], orderBy: {field: PUSHED_AT, direction: DESC}) { nodes { nameWithOwner } }
  }
}
`, repoSearchLimit)}
}

func repoSearchDocument(query string) document {
	return document{
		text: fmt.Sprintf(`query SearchRepos($query: String!) {
  search(query: $query, type: REPOSITORY, first: %d) { nodes { ... on Repository { nameWithOwner } } }
}
`, repoSearchLimit),
		vars: map[string]any{"query": query},
	}
}

func viewerOrgsDocument() document {
	return document{text: fmt.Sprintf(`query ViewerOrgs {
  viewer { organizations(first: %d) { nodes { login } } }
}
`, orgLimit)}
}

func userSearchDocument(query string) document {
	return document{
		text: fmt.Sprintf(`query SearchUsers($query: String!) {
  search(query: $query, type: USER, first: %d) { nodes { ... on User { login name } } }
}
`, userSearchLimit),
		vars: map[string]any{"query": query},
	}
}
