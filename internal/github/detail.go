package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	mergeStateBehind = "BEHIND"
	reviewPending    = "PENDING"
	diffSideLeft     = "LEFT"
)

var errInvalidRef = errors.New("pull request reference needs an owner/name repo and a positive number")

type detailResponse struct {
	Repository *struct {
		PullRequest json.RawMessage `json:"pullRequest"`
	} `json:"repository"`
}

type detailExtras struct {
	CreatedAt   time.Time    `json:"createdAt"`
	Body        string       `json:"body"`
	Assignees   actorNodes   `json:"assignees"`
	Labels      labelNodes   `json:"labels"`
	Commits     countNode    `json:"commits"`
	HeadRefOID  string       `json:"headRefOid"`
	Comments    commentNodes `json:"comments"`
	Reviews     reviewNodes  `json:"reviews"`
	Threads     threadNodes  `json:"reviewThreads"`
	CheckRollup *rollupNode  `json:"statusCheckRollup"`
}

type actorNodes struct {
	Nodes []*actorNode `json:"nodes"`
}

type labelNodes struct {
	Nodes []*struct {
		Name string `json:"name"`
	} `json:"nodes"`
}

type countNode struct {
	TotalCount int `json:"totalCount"`
}

type pageInfo struct {
	HasNextPage bool `json:"hasNextPage"`
}

type commentNode struct {
	URL       string     `json:"url"`
	Author    *actorNode `json:"author"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"createdAt"`
}

type commentNodes struct {
	PageInfo pageInfo       `json:"pageInfo"`
	Nodes    []*commentNode `json:"nodes"`
}

type reviewNodes struct {
	PageInfo pageInfo `json:"pageInfo"`
	Nodes    []*struct {
		URL         string     `json:"url"`
		Author      *actorNode `json:"author"`
		Body        string     `json:"body"`
		State       string     `json:"state"`
		SubmittedAt time.Time  `json:"submittedAt"`
	} `json:"nodes"`
}

type threadNodes struct {
	PageInfo pageInfo      `json:"pageInfo"`
	Nodes    []*threadNode `json:"nodes"`
}

type threadNode struct {
	IsResolved   bool         `json:"isResolved"`
	Path         string       `json:"path"`
	Line         int          `json:"line"`
	OriginalLine int          `json:"originalLine"`
	DiffSide     string       `json:"diffSide"`
	Comments     commentNodes `json:"comments"`
}

func fetchDetail(ctx context.Context, runner Runner, ref forge.Ref) (forge.Detail, error) {
	owner, name, ok := splitRepo(ref.Repo)

	if !ok || ref.Number <= 0 {
		return forge.Detail{}, errInvalidRef
	}

	vars := map[string]any{"owner": owner, "name": name, "number": ref.Number}
	data, err := runner.GraphQL(ctx, detailQuery, vars)
	partial, err := splitPartial(err)

	if err != nil {
		return forge.Detail{}, err
	}

	detail, err := parseDetail(data, ref)

	if err != nil {
		return forge.Detail{}, err
	}

	return detail, partial
}

func parseDetail(data json.RawMessage, ref forge.Ref) (forge.Detail, error) {
	var response detailResponse

	if err := json.Unmarshal(data, &response); err != nil {
		return forge.Detail{}, fmt.Errorf("decode pull request detail: %w", err)
	}

	if response.Repository == nil || isNull(response.Repository.PullRequest) {
		return forge.Detail{}, fmt.Errorf("pull request %s#%d: not found or no access", ref.Repo, ref.Number)
	}

	return detailFromNode(response.Repository.PullRequest)
}

func detailFromNode(raw json.RawMessage) (forge.Detail, error) {
	var node pullRequestNode
	var extras detailExtras

	if err := json.Unmarshal(raw, &node); err != nil {
		return forge.Detail{}, fmt.Errorf("decode pull request detail: %w", err)
	}

	if err := json.Unmarshal(raw, &extras); err != nil {
		return forge.Detail{}, fmt.Errorf("decode pull request detail: %w", err)
	}

	behind := node.MergeStateStatus == mergeStateBehind

	return forge.Detail{
		ChangeRequest:    node.changeRequest(),
		Assignees:        extras.Assignees.users(),
		CreatedAt:        extras.CreatedAt,
		Description:      extras.Body,
		Labels:           extras.Labels.names(),
		Diverged:         behind,
		NeedsRebase:      behind,
		Commits:          extras.Commits.TotalCount,
		Threads:          extras.threads(),
		ThreadsTruncated: extras.Threads.PageInfo.HasNextPage || extras.Comments.PageInfo.HasNextPage || extras.Reviews.PageInfo.HasNextPage,
		Pipeline:         extras.CheckRollup.pipeline(extras.HeadRefOID),
	}, nil
}

func (a actorNodes) users() []forge.User {
	var users []forge.User

	for _, node := range a.Nodes {
		if node != nil {
			users = append(users, node.user())
		}
	}

	return users
}

func (l labelNodes) names() []string {
	var names []string

	for _, node := range l.Nodes {
		if node != nil {
			names = append(names, node.Name)
		}
	}

	return names
}

func (d detailExtras) threads() []forge.Thread {
	var threads []forge.Thread

	for _, node := range d.Threads.Nodes {
		if node == nil {
			continue
		}

		if thread, ok := node.thread(); ok {
			threads = append(threads, thread)
		}
	}

	for _, comment := range d.Comments.Nodes {
		if comment != nil {
			threads = append(threads, commentThread(comment.URL, comment.note()))
		}
	}

	for _, review := range d.Reviews.Nodes {
		if review == nil || review.Body == "" || review.State == reviewPending {
			continue
		}

		note := forge.Note{Author: review.Author.user(), Body: review.Body, CreatedAt: review.SubmittedAt}
		threads = append(threads, commentThread(review.URL, note))
	}

	slices.SortStableFunc(threads, func(a, b forge.Thread) int {
		return a.Notes[0].CreatedAt.Compare(b.Notes[0].CreatedAt)
	})

	return threads
}

func (t threadNode) thread() (forge.Thread, bool) {
	var notes []forge.Note
	var url string

	for _, comment := range t.Comments.Nodes {
		if comment == nil {
			continue
		}

		if url == "" {
			url = comment.URL
		}

		notes = append(notes, comment.note())
	}

	if len(notes) == 0 {
		return forge.Thread{}, false
	}

	thread := forge.Thread{Resolved: t.IsResolved, Resolvable: true, File: t.Path, Line: t.Line, OldSide: t.DiffSide == diffSideLeft, URL: url, Notes: notes}

	// GitHub sends no line for a thread on code that changed since; originalLine is where it was then.
	if thread.Line <= 0 && t.OriginalLine > 0 {
		thread.Line = t.OriginalLine
		thread.Outdated = true
	}

	return thread, true
}

func commentThread(url string, note forge.Note) forge.Thread {
	return forge.Thread{URL: url, Notes: []forge.Note{note}}
}

func (c commentNode) note() forge.Note {
	return forge.Note{Author: c.Author.user(), Body: c.Body, CreatedAt: c.CreatedAt}
}
