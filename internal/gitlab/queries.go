package gitlab

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const listPageSize = 50

const listRootAlias = "list"

const mrFieldsFragment = `fragment MRFields on MergeRequest {
  iid
  title
  webUrl
  draft
  state
  project { fullPath }
  author { username }
  reviewers { nodes { username mergeRequestInteraction { reviewState approved } } }
  sourceBranch
  targetBranch
  createdAt
  updatedAt
  conflicts
  detailedMergeStatus
  headPipeline { status }
  approvalsLeft
  approvalsRequired
  userNotesCount
  resolvedDiscussionsCount
  resolvableDiscussionsCount
  diffStatsSummary { additions deletions fileCount }
}
`

const meQuery = `query Me {
  currentUser { username }
}
`

const detailQuery = `query Detail($repo: ID!, $iid: String!) {
  project(fullPath: $repo) {
    mergeRequest(iid: $iid) {
      ...MRFields
      assignees { nodes { username } }
      description
      labels { nodes { title } }
      divergedFromTargetBranch
      shouldBeRebased
      commitCount
      discussions(first: 100) {
        pageInfo { hasNextPage }
        nodes {
          resolved
          resolvable
          notes { nodes { url author { username } body createdAt system position { filePath newLine oldLine } } }
        }
      }
      headPipeline {
        id
        status
        duration
        sha
        createdAt
        user { username }
        stages { nodes { name status jobs(first: 100) { nodes { name status duration webPath } } } }
      }
    }
  }
}

` + mrFieldsFragment

var (
	errNoScope  = errors.New("merge request query needs repos or a root role")
	errNoGroups = errors.New("merge request query needs at least one state group")
)

var rootConnections = map[forge.Role]string{
	forge.RoleAssignee: "assignedMergeRequests",
	forge.RoleReviewer: "reviewRequestedMergeRequests",
	forge.RoleAuthor:   "authoredMergeRequests",
}

type sourceKind int

const (
	sourceViewer sourceKind = iota
	sourceUser
	sourceProjects
)

type personArg struct {
	role     forge.Role
	argument string
	username string
}

type source struct {
	kind       sourceKind
	connection string
	username   string
	repos      []string
	people     []personArg
	search     string
	order      forge.Order
}

type param struct {
	name    string
	gqlType string
	value   any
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

	people := peopleArgs(q)

	if len(q.Repos) > 0 {
		return source{kind: sourceProjects, connection: "mergeRequests", repos: q.Repos, people: people, search: q.Search, order: q.Order}, nil
	}

	connection, ok := rootConnections[q.Root]

	if !ok {
		return source{}, errNoScope
	}

	username, others := splitRoot(people, q.Root)

	if q.RootIsViewer {
		return source{kind: sourceViewer, connection: connection, people: others, search: q.Search, order: q.Order}, nil
	}

	if username == "" {
		return source{}, errNoScope
	}

	return source{kind: sourceUser, connection: connection, username: username, people: others, search: q.Search, order: q.Order}, nil
}

func peopleArgs(q forge.Query) []personArg {
	candidates := []personArg{
		{role: forge.RoleAssignee, argument: "assigneeUsername", username: q.Assignee},
		{role: forge.RoleReviewer, argument: "reviewerUsername", username: q.Reviewer},
		{role: forge.RoleAuthor, argument: "authorUsername", username: q.Author},
	}

	var people []personArg
	for _, person := range candidates {
		if person.username != "" {
			people = append(people, person)
		}
	}

	return people
}

func splitRoot(people []personArg, root forge.Role) (string, []personArg) {
	var username string
	var others []personArg

	for _, person := range people {
		if person.role == root {
			username = person.username

			continue
		}

		others = append(others, person)
	}

	return username, others
}

func (s source) params(prefix string) []param {
	var params []param

	switch s.kind {
	case sourceUser:
		params = append(params, param{name: prefix + "username", gqlType: "String!", value: s.username})
	case sourceProjects:
		params = append(params, param{name: prefix + "repos", gqlType: "[String!]!", value: s.repos})
	}

	for _, person := range s.people {
		params = append(params, param{name: prefix + string(person.role), gqlType: "String!", value: person.username})
	}

	if s.search != "" {
		params = append(params, param{name: prefix + "search", gqlType: "String!", value: s.search})
	}

	return params
}

func listDocument(src source, group forge.StateGroup) document {
	params := src.params("")
	w := &queryWriter{}

	w.open("query " + listOperation(group) + declarations(params))
	writeRoot(w, listRootAlias, src, "", []forge.StateGroup{group}, true)
	w.close()
	w.line("")

	return document{text: w.String() + mrFieldsFragment, vars: values(params)}
}

func countsDocument(counts []countSource) document {
	var params []param
	for i, count := range counts {
		params = append(params, count.src.params(countPrefix(i))...)
	}

	w := &queryWriter{}

	w.open("query TabCounts" + declarations(params))
	for i, count := range counts {
		writeRoot(w, countAlias(i), count.src, countPrefix(i), count.groups, false)
	}
	w.close()

	return document{text: w.String(), vars: values(params)}
}

func writeRoot(w *queryWriter, alias string, src source, prefix string, groups []forge.StateGroup, withNodes bool) {
	switch src.kind {
	case sourceViewer:
		w.open(alias + ": currentUser")
		writeConnections(w, src, prefix, groups, withNodes)
		w.close()
	case sourceUser:
		w.open(fmt.Sprintf("%s: user(username: $%susername)", alias, prefix))
		writeConnections(w, src, prefix, groups, withNodes)
		w.close()
	case sourceProjects:
		w.open(fmt.Sprintf("%s: projects(fullPaths: $%srepos, first: %d)", alias, prefix, len(src.repos)))
		w.open("nodes")
		w.line("fullPath")
		writeConnections(w, src, prefix, groups, withNodes)
		w.close()
		w.close()
	}
}

func writeConnections(w *queryWriter, src source, prefix string, groups []forge.StateGroup, withNodes bool) {
	for i, group := range groups {
		w.open(fmt.Sprintf("%s: %s(%s)", groupAlias(i), src.connection, connectionArgs(src, prefix, group, withNodes)))
		w.line("count")

		if withNodes {
			w.line("nodes { ...MRFields }")
		}

		w.close()
	}
}

func connectionArgs(src source, prefix string, group forge.StateGroup, withNodes bool) string {
	args := []string{"state: " + gitlabState(group.State)}

	if draft := draftArg(group); draft != "" {
		args = append(args, "draft: "+draft)
	}

	for _, person := range src.people {
		args = append(args, fmt.Sprintf("%s: $%s%s", person.argument, prefix, person.role))
	}

	if src.search != "" {
		args = append(args, fmt.Sprintf("search: $%ssearch", prefix))
	}

	if withNodes {
		args = append(args, "sort: "+gitlabSort(src.order), fmt.Sprintf("first: %d", listPageSize))
	}

	return strings.Join(args, ", ")
}

func gitlabState(state forge.State) string {
	switch state {
	case forge.StateMerged:
		return "merged"
	case forge.StateClosed:
		return "closed"
	}

	return "opened"
}

func draftArg(group forge.StateGroup) string {
	switch group.Draft {
	case forge.DraftOnly:
		return "true"
	case forge.DraftExcluded:
		return "false"
	}

	return ""
}

func listOperation(group forge.StateGroup) string {
	state := gitlabState(group.State)

	return "List" + strings.ToUpper(state[:1]) + state[1:]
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

func groupAlias(index int) string {
	return fmt.Sprintf("g%d", index)
}

func countAlias(index int) string {
	return fmt.Sprintf("c%d", index)
}

func countPrefix(index int) string {
	return countAlias(index) + "_"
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

func repoSearchDocument(text string) document {
	if text == "" {
		return document{text: fmt.Sprintf(`query SearchRepos {
  projects(membership: true, first: %d) { nodes { fullPath } }
}
`, repoSearchLimit)}
	}

	return document{
		text: fmt.Sprintf(`query SearchRepos($search: String!) {
  projects(membership: true, search: $search, searchNamespaces: true, first: %d) { nodes { fullPath } }
}
`, repoSearchLimit),
		vars: map[string]any{"search": text},
	}
}

func userSearchDocument(text string) document {
	return document{
		text: fmt.Sprintf(`query SearchUsers($search: String!) {
  users(search: $search, active: true, humans: true, first: %d) { nodes { username name } }
}
`, userSearchLimit),
		vars: map[string]any{"search": text},
	}
}
