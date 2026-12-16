package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

type requestResult struct {
	data json.RawMessage
	err  error
}

type pullRequestNode struct {
	Number             int                `json:"number"`
	Title              string             `json:"title"`
	URL                string             `json:"url"`
	IsDraft            bool               `json:"isDraft"`
	State              string             `json:"state"`
	Repository         repositoryNode     `json:"repository"`
	Author             *actorNode         `json:"author"`
	ReviewRequests     reviewRequestNodes `json:"reviewRequests"`
	LatestReviews      latestReviewNodes  `json:"latestReviews"`
	HeadRefName        string             `json:"headRefName"`
	BaseRefName        string             `json:"baseRefName"`
	CreatedAt          time.Time          `json:"createdAt"`
	UpdatedAt          time.Time          `json:"updatedAt"`
	Mergeable          string             `json:"mergeable"`
	MergeStateStatus   string             `json:"mergeStateStatus"`
	ReviewDecision     string             `json:"reviewDecision"`
	StatusCheckRollup  *rollupStateNode   `json:"statusCheckRollup"`
	TotalCommentsCount int                `json:"totalCommentsCount"`
	ReviewThreads      threadStateNodes   `json:"reviewThreads"`
	Additions          int                `json:"additions"`
	Deletions          int                `json:"deletions"`
	ChangedFiles       int                `json:"changedFiles"`
}

type repositoryNode struct {
	NameWithOwner string `json:"nameWithOwner"`
}

type actorNode struct {
	Login string `json:"login"`
}

type reviewRequestNodes struct {
	Nodes []*struct {
		RequestedReviewer *requestedReviewerNode `json:"requestedReviewer"`
	} `json:"nodes"`
}

type requestedReviewerNode struct {
	Login        string `json:"login"`
	CombinedSlug string `json:"combinedSlug"`
}

type latestReviewNodes struct {
	Nodes []*struct {
		State  string     `json:"state"`
		Author *actorNode `json:"author"`
	} `json:"nodes"`
}

type rollupStateNode struct {
	State string `json:"state"`
}

type threadStateNodes struct {
	TotalCount int `json:"totalCount"`
	Nodes      []*struct {
		IsResolved bool `json:"isResolved"`
	} `json:"nodes"`
}

type searchConnection struct {
	IssueCount int               `json:"issueCount"`
	Nodes      []json.RawMessage `json:"nodes"`
}

type listResponse struct {
	List  *searchConnection `json:"list"`
	Repos *struct {
		Nodes []*repositoryNode `json:"nodes"`
	} `json:"repos"`
	Root json.RawMessage `json:"root"`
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
	page, partialMessages, err := listPage(src, listResults)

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

func listPage(src source, results []requestResult) (forge.Page, []string, error) {
	messages, err := requestErrors(results)

	if err != nil {
		return forge.Page{}, nil, err
	}

	responses, err := decodeListResponses(results)

	if err != nil {
		return forge.Page{}, nil, err
	}

	if src.rootUser != "" && isNull(responses[0].Root) {
		return forge.Page{}, nil, forge.UserNotFoundError{Username: src.rootUser}
	}

	page, err := buildPage(src, responses)

	return page, messages, err
}

func decodeListResponses(results []requestResult) ([]listResponse, error) {
	responses := make([]listResponse, len(results))

	for i, result := range results {
		if err := json.Unmarshal(result.data, &responses[i]); err != nil {
			return nil, fmt.Errorf("decode pull requests: %w", err)
		}
	}

	return responses, nil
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

func listDocuments(src source, groups []forge.StateGroup, counts []countSource) []document {
	docs := make([]document, 0, len(groups)+1)
	for i, group := range groups {
		docs = append(docs, listDocument(src, group, i == 0))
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

func buildPage(src source, responses []listResponse) (forge.Page, error) {
	page := forge.Page{Items: []forge.ChangeRequest{}}

	for _, response := range responses {
		if response.List == nil {
			continue
		}

		page.Total += response.List.IssueCount

		items, err := pullRequests(response.List.Nodes)

		if err != nil {
			return forge.Page{}, err
		}

		page.Items = append(page.Items, items...)
	}

	page.Items = forge.SortItems(page.Items, src.search.order)
	page.Capped = page.Total > len(page.Items)

	if len(src.repos) > 0 {
		page.MissingRepos = missingRepos(src.repos, responses[0])
	}

	return page, nil
}

func pullRequests(nodes []json.RawMessage) ([]forge.ChangeRequest, error) {
	var items []forge.ChangeRequest

	for _, raw := range nodes {
		if isNull(raw) {
			continue
		}

		var node pullRequestNode

		if err := json.Unmarshal(raw, &node); err != nil {
			return nil, fmt.Errorf("decode pull request: %w", err)
		}

		if node.Number <= 0 || node.Repository.NameWithOwner == "" {
			continue
		}

		items = append(items, node.changeRequest())
	}

	return items, nil
}

func missingRepos(requested []string, response listResponse) []string {
	var found []string

	if response.Repos != nil {
		for _, node := range response.Repos.Nodes {
			if node != nil {
				found = append(found, node.NameWithOwner)
			}
		}
	}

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

func parseTabCounts(data json.RawMessage, counts []countSource) (map[string]int, error) {
	var aliases map[string]*struct {
		IssueCount int `json:"issueCount"`
	}

	if err := json.Unmarshal(data, &aliases); err != nil {
		return nil, fmt.Errorf("decode tab counts: %w", err)
	}

	tabCounts := make(map[string]int, len(counts))

	for i, count := range counts {
		total := 0

		for j := range count.groups {
			if alias := aliases[countAlias(i, j)]; alias != nil {
				total += alias.IssueCount
			}
		}

		tabCounts[count.tab] = total
	}

	return tabCounts, nil
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

func (n pullRequestNode) changeRequest() forge.ChangeRequest {
	state := mapState(n.State, n.IsDraft)
	reviewers := n.reviewers()
	approvals := approvedCount(reviewers)
	conflicts := conflictsByMergeable[n.Mergeable]

	return forge.ChangeRequest{
		Ref:          forge.Ref{Repo: n.Repository.NameWithOwner, Number: n.Number},
		Title:        n.Title,
		URL:          n.URL,
		State:        state,
		Author:       n.Author.user(),
		Reviewers:    reviewers,
		SourceBranch: n.HeadRefName,
		TargetBranch: n.BaseRefName,
		CreatedAt:    n.CreatedAt,
		UpdatedAt:    n.UpdatedAt,
		HasConflicts: conflicts,
		Merge: mapMergeStatus(mergeInputs{
			state:          state,
			conflicts:      conflicts,
			mergeState:     n.MergeStateStatus,
			reviewDecision: n.ReviewDecision,
			rollupState:    n.StatusCheckRollup.state(),
		}),
		PipelineStatus:    mapRollupStatus(n.StatusCheckRollup.state()),
		ApprovalsGiven:    approvals,
		ApprovalsRequired: approvals + missingApprovals(n.ReviewDecision),
		Comments:          n.TotalCommentsCount,
		ThreadsResolved:   n.ReviewThreads.resolved(),
		ThreadsResolvable: n.ReviewThreads.TotalCount,
		Additions:         n.Additions,
		Deletions:         n.Deletions,
		Files:             n.ChangedFiles,
	}
}

func (a *actorNode) user() forge.User {
	if a == nil {
		return forge.User{}
	}

	return forge.User{Username: a.Login}
}

func (r *rollupStateNode) state() string {
	if r == nil {
		return ""
	}

	return r.State
}

func (t threadStateNodes) resolved() int {
	resolved := 0

	for _, node := range t.Nodes {
		if node != nil && node.IsResolved {
			resolved++
		}
	}

	return resolved
}

func (n pullRequestNode) reviewers() []forge.Reviewer {
	var reviewers []forge.Reviewer

	for _, review := range n.LatestReviews.Nodes {
		if review == nil || review.Author == nil || review.Author.Login == "" {
			continue
		}

		reviewers = append(reviewers, forge.Reviewer{
			User:     review.Author.user(),
			State:    mapReviewState(review.State),
			Approved: review.State == reviewApproved,
		})
	}

	for _, request := range n.ReviewRequests.Nodes {
		if request == nil || request.RequestedReviewer == nil {
			continue
		}

		reviewers = requestReview(reviewers, request.RequestedReviewer.name())
	}

	return reviewers
}

func (r requestedReviewerNode) name() string {
	if r.Login != "" {
		return r.Login
	}

	return r.CombinedSlug
}

func requestReview(reviewers []forge.Reviewer, login string) []forge.Reviewer {
	if login == "" {
		return reviewers
	}

	pending := forge.Reviewer{User: forge.User{Username: login}, State: forge.ReviewPending}

	for i, reviewer := range reviewers {
		if strings.EqualFold(reviewer.Username, login) {
			reviewers[i] = pending

			return reviewers
		}
	}

	return append(reviewers, pending)
}

func approvedCount(reviewers []forge.Reviewer) int {
	count := 0

	for _, reviewer := range reviewers {
		if reviewer.Approved {
			count++
		}
	}

	return count
}
