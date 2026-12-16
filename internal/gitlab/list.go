package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

type requestResult struct {
	data json.RawMessage
	err  error
}

type mergeRequestConnection struct {
	Count int                 `json:"count"`
	Nodes []*mergeRequestNode `json:"nodes"`
}

type mergeRequestNode struct {
	IID                        string        `json:"iid"`
	Title                      string        `json:"title"`
	WebURL                     string        `json:"webUrl"`
	Draft                      bool          `json:"draft"`
	State                      string        `json:"state"`
	Project                    projectNode   `json:"project"`
	Author                     userNode      `json:"author"`
	Reviewers                  reviewerNodes `json:"reviewers"`
	SourceBranch               string        `json:"sourceBranch"`
	TargetBranch               string        `json:"targetBranch"`
	CreatedAt                  time.Time     `json:"createdAt"`
	UpdatedAt                  time.Time     `json:"updatedAt"`
	Conflicts                  bool          `json:"conflicts"`
	DetailedMergeStatus        string        `json:"detailedMergeStatus"`
	HeadPipeline               pipelineNode  `json:"headPipeline"`
	ApprovalsLeft              int           `json:"approvalsLeft"`
	ApprovalsRequired          int           `json:"approvalsRequired"`
	UserNotesCount             int           `json:"userNotesCount"`
	ResolvedDiscussionsCount   int           `json:"resolvedDiscussionsCount"`
	ResolvableDiscussionsCount int           `json:"resolvableDiscussionsCount"`
	DiffStatsSummary           diffStatsNode `json:"diffStatsSummary"`
}

type projectNode struct {
	FullPath string `json:"fullPath"`
}

type userNode struct {
	Username string `json:"username"`
}

type reviewerNodes struct {
	Nodes []*reviewerNode `json:"nodes"`
}

type reviewerNode struct {
	userNode
	Interaction reviewerInteraction `json:"mergeRequestInteraction"`
}

type reviewerInteraction struct {
	ReviewState string `json:"reviewState"`
	Approved    bool   `json:"approved"`
}

type pipelineNode struct {
	Status string `json:"status"`
}

type diffStatsNode struct {
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
	FileCount int `json:"fileCount"`
}

type rootResult struct {
	present     bool
	connections []mergeRequestConnection
	repos       []string
}

func fetchList(ctx context.Context, runner Runner, q forge.Query) (forge.Page, error) {
	src, err := newSource(q)

	if err != nil {
		return forge.Page{}, err
	}

	counts, err := countSources(q.Counts)

	if err != nil {
		return forge.Page{}, err
	}

	results := runAll(ctx, runner, listDocuments(src, q.Groups, counts))
	listResults := results[:len(q.Groups)]
	partialMessages, err := requestErrors(listResults)

	if err != nil {
		return forge.Page{}, err
	}

	page, err := buildPage(src, listResults)

	if err != nil {
		return forge.Page{}, err
	}

	if len(counts) > 0 {
		var countMessages []string
		page.TabCounts, countMessages = tabCounts(results[len(q.Groups)], counts)
		partialMessages = append(partialMessages, countMessages...)
	}

	if len(partialMessages) > 0 {
		return page, forge.PartialError{Messages: partialMessages}
	}

	return page, nil
}

func countSources(counts []forge.CountQuery) ([]countSource, error) {
	sources := make([]countSource, 0, len(counts))

	for _, count := range counts {
		src, err := newSource(count.Query)

		if err != nil {
			return nil, fmt.Errorf("count %s: %w", count.Tab, err)
		}

		sources = append(sources, countSource{tab: count.Tab, src: src, groups: count.Query.Groups})
	}

	return sources, nil
}

func tabCounts(result requestResult, counts []countSource) (map[string]int, []string) {
	messages, err := requestErrors([]requestResult{result})

	if err != nil {
		return nil, []string{tabCountsUnavailable(err)}
	}

	parsed, err := parseTabCounts(result.data, counts)

	if err != nil {
		return nil, append(messages, tabCountsUnavailable(err))
	}

	return parsed, messages
}

func tabCountsUnavailable(err error) string {
	return "tab counts unavailable: " + err.Error()
}

func listDocuments(src source, groups []forge.StateGroup, counts []countSource) []document {
	docs := make([]document, 0, len(groups)+1)
	for _, group := range groups {
		docs = append(docs, listDocument(src, group))
	}

	if len(counts) > 0 {
		docs = append(docs, countsDocument(counts))
	}

	return docs
}

func runAll(ctx context.Context, runner Runner, docs []document) []requestResult {
	results := make([]requestResult, len(docs))

	var wg sync.WaitGroup
	for i, doc := range docs {
		wg.Go(func() {
			data, err := runner.GraphQL(ctx, doc.text, doc.vars)
			results[i] = requestResult{data: data, err: err}
		})
	}
	wg.Wait()

	return results
}

func requestErrors(results []requestResult) ([]string, error) {
	var messages []string

	for _, result := range results {
		var partial forge.PartialError

		if errors.As(result.err, &partial) {
			messages = append(messages, partial.Messages...)

			continue
		}

		if result.err != nil {
			return nil, result.err
		}
	}

	return messages, nil
}

func buildPage(src source, results []requestResult) (forge.Page, error) {
	page := forge.Page{Items: []forge.ChangeRequest{}}

	var found []string

	for _, result := range results {
		root, err := parseRoot(result.data, listRootAlias, src, 1)

		if err != nil {
			return forge.Page{}, err
		}

		if !root.present {
			return forge.Page{}, missingRootError(src)
		}

		if err := addConnections(&page, root.connections); err != nil {
			return forge.Page{}, err
		}

		found = append(found, root.repos...)
	}

	page.Items = forge.SortItems(page.Items, src.order)
	page.Capped = page.Total > len(page.Items)
	page.MissingRepos = missingRepos(src.repos, found)

	return page, nil
}

func addConnections(page *forge.Page, connections []mergeRequestConnection) error {
	for _, connection := range connections {
		page.Total += connection.Count

		for _, node := range connection.Nodes {
			if node == nil {
				continue
			}

			item, err := node.changeRequest()

			if err != nil {
				return err
			}

			page.Items = append(page.Items, item)
		}
	}

	return nil
}

func missingRootError(src source) error {
	if src.kind == sourceUser {
		return forge.UserNotFoundError{Username: src.username}
	}

	return fmt.Errorf("%w: no current user in the response", forge.ErrUnauthorized)
}

func missingRepos(requested, found []string) []string {
	var missing []string

	for _, repo := range requested {
		if !containsFold(found, repo) {
			missing = append(missing, repo)
		}
	}

	return missing
}

func containsFold(paths []string, target string) bool {
	return slices.ContainsFunc(paths, func(path string) bool {
		return strings.EqualFold(path, target)
	})
}

func parseTabCounts(data json.RawMessage, counts []countSource) (map[string]int, error) {
	tabCounts := make(map[string]int, len(counts))

	for i, count := range counts {
		root, err := parseRoot(data, countAlias(i), count.src, len(count.groups))

		if err != nil {
			return nil, err
		}

		if !root.present {
			continue
		}

		total := 0
		for _, connection := range root.connections {
			total += connection.Count
		}

		tabCounts[count.tab] = total
	}

	return tabCounts, nil
}

func parseRoot(data json.RawMessage, alias string, src source, groupCount int) (rootResult, error) {
	fields, err := decodeObject(data)

	if err != nil {
		return rootResult{}, err
	}

	raw := fields[alias]

	if src.kind == sourceProjects {
		return parseProjects(raw, groupCount)
	}

	if isNull(raw) {
		return rootResult{}, nil
	}

	rootFields, err := decodeObject(raw)

	if err != nil {
		return rootResult{}, err
	}

	connections, err := decodeConnections(rootFields, groupCount)

	return rootResult{present: true, connections: connections}, err
}

func parseProjects(raw json.RawMessage, groupCount int) (rootResult, error) {
	result := rootResult{present: true, connections: make([]mergeRequestConnection, groupCount)}

	if isNull(raw) {
		return result, nil
	}

	var projects struct {
		Nodes []json.RawMessage `json:"nodes"`
	}

	if err := json.Unmarshal(raw, &projects); err != nil {
		return rootResult{}, fmt.Errorf("decode projects: %w", err)
	}

	for _, node := range projects.Nodes {
		if err := addProject(&result, node, groupCount); err != nil {
			return rootResult{}, err
		}
	}

	return result, nil
}

func addProject(result *rootResult, raw json.RawMessage, groupCount int) error {
	if isNull(raw) {
		return nil
	}

	fields, err := decodeObject(raw)

	if err != nil {
		return err
	}

	var path string

	if err := json.Unmarshal(fields["fullPath"], &path); err != nil {
		return fmt.Errorf("decode project fullPath: %w", err)
	}

	connections, err := decodeConnections(fields, groupCount)

	if err != nil {
		return err
	}

	result.repos = append(result.repos, path)
	for i, connection := range connections {
		result.connections[i].Count += connection.Count
		result.connections[i].Nodes = append(result.connections[i].Nodes, connection.Nodes...)
	}

	return nil
}

func decodeConnections(fields map[string]json.RawMessage, groupCount int) ([]mergeRequestConnection, error) {
	connections := make([]mergeRequestConnection, groupCount)

	for i := range connections {
		raw, ok := fields[groupAlias(i)]

		if !ok {
			continue
		}

		if err := json.Unmarshal(raw, &connections[i]); err != nil {
			return nil, fmt.Errorf("decode merge requests: %w", err)
		}
	}

	return connections, nil
}

func decodeObject(raw json.RawMessage) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage

	if isNull(raw) {
		return fields, nil
	}

	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("decode GraphQL response: %w", err)
	}

	return fields, nil
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

func (n mergeRequestNode) changeRequest() (forge.ChangeRequest, error) {
	number, err := strconv.Atoi(n.IID)

	if err != nil {
		return forge.ChangeRequest{}, fmt.Errorf("merge request %s: invalid iid %q", n.Project.FullPath, n.IID)
	}

	state := mapState(n.State, n.Draft)

	return forge.ChangeRequest{
		Ref:               forge.Ref{Repo: n.Project.FullPath, Number: number},
		Title:             n.Title,
		URL:               n.WebURL,
		State:             state,
		Author:            n.Author.user(),
		Reviewers:         n.Reviewers.reviewers(),
		SourceBranch:      n.SourceBranch,
		TargetBranch:      n.TargetBranch,
		CreatedAt:         n.CreatedAt,
		UpdatedAt:         n.UpdatedAt,
		HasConflicts:      n.Conflicts,
		Merge:             mapMergeStatus(n.DetailedMergeStatus, state),
		PipelineStatus:    mapPipelineStatus(n.HeadPipeline.Status),
		ApprovalsGiven:    max(n.ApprovalsRequired-n.ApprovalsLeft, 0),
		ApprovalsRequired: n.ApprovalsRequired,
		Comments:          n.UserNotesCount,
		ThreadsResolved:   n.ResolvedDiscussionsCount,
		ThreadsResolvable: n.ResolvableDiscussionsCount,
		Additions:         n.DiffStatsSummary.Additions,
		Deletions:         n.DiffStatsSummary.Deletions,
		Files:             n.DiffStatsSummary.FileCount,
	}, nil
}

func (u userNode) user() forge.User {
	return forge.User{Username: u.Username}
}

func (r reviewerNodes) reviewers() []forge.Reviewer {
	return mapNonNil(r.Nodes, reviewerNode.reviewer)
}

func (r reviewerNode) reviewer() forge.Reviewer {
	return forge.Reviewer{
		User:     r.user(),
		State:    mapReviewState(r.Interaction.ReviewState),
		Approved: r.Interaction.Approved,
	}
}

func mapNonNil[N, T any](nodes []*N, convert func(N) T) []T {
	var mapped []T

	for _, node := range nodes {
		if node != nil {
			mapped = append(mapped, convert(*node))
		}
	}

	return mapped
}
