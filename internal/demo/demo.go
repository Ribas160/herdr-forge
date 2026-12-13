// Package demo is the made-up data behind `herdr-forge --demo`: one in-memory provider per driver, used to
// record the README's GIF and screenshots without a forge, a CLI or the network.
package demo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/github"
	"github.com/Ribas160/herdr-forge/internal/gitlab"
)

const (
	GitLabHost = "gitlab.example.com"
	GitHubHost = github.DefaultHost
	viewer     = "alice"

	repositoryFilesPart = "/repository/files/"
)

var (
	ErrNoRequests = errors.New("demo mode makes no requests")
	errNotFound   = errors.New("not in the demo data")
)

// Provider answers from fixtures; Terms, ParseURL, ListURL, ImageSource and FetchImage are the real driver's,
// whose only way out is a runner that serves the demo pictures and refuses everything else.
type Provider struct {
	forge.Provider
	details []forge.Detail
	changes map[forge.Ref]forge.Changes
	users   []forge.User
	repos   []string
}

func NewGitLab(now time.Time) *Provider {
	runner := pictureRunner{pictures: gitlabPictures()}

	return &Provider{
		Provider: gitlab.NewProvider(GitLabHost, runner),
		details:  gitlabDetails(now),
		changes:  gitlabChanges(),
		users:    people(),
		repos:    []string{"acme/billing", "acme/docs", "acme/shop", "acme/shop-admin"},
	}
}

func NewGitHub(now time.Time) *Provider {
	runner := pictureRunner{pictures: githubPictures()}

	return &Provider{
		Provider: github.NewProvider(GitHubHost, runner),
		details:  githubDetails(now),
		changes:  githubChanges(),
		users:    people(),
		repos:    []string{"acme/billing", "acme/infra", "acme/shop", "acme/shop-ios"},
	}
}

func (p *Provider) Me(context.Context) (forge.User, error) {
	return forge.User{Username: viewer}, nil
}

func (p *Provider) List(_ context.Context, q forge.Query) (forge.Page, error) {
	items := p.matching(q)
	page := forge.Page{Items: items, Total: len(items)}

	for _, count := range q.Counts {
		if page.TabCounts == nil {
			page.TabCounts = map[string]int{}
		}

		page.TabCounts[count.Tab] = len(p.matching(count.Query))
	}

	return page, nil
}

func (p *Provider) matching(q forge.Query) []forge.ChangeRequest {
	var items []forge.ChangeRequest

	for _, detail := range p.details {
		if matches(q, detail) {
			items = append(items, detail.ChangeRequest)
		}
	}

	slices.SortFunc(items, func(a, b forge.ChangeRequest) int {
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})

	return items
}

func (p *Provider) Detail(_ context.Context, ref forge.Ref) (forge.Detail, error) {
	for _, detail := range p.details {
		if detail.Ref == ref {
			return detail, nil
		}
	}

	return forge.Detail{}, fmt.Errorf("%s %d: %w", ref.Repo, ref.Number, errNotFound)
}

func (p *Provider) SearchRepos(_ context.Context, text string) ([]string, error) {
	var found []string

	for _, repo := range p.repos {
		if containsFold(repo, text) {
			found = append(found, repo)
		}
	}

	return found, nil
}

func (p *Provider) SearchUsers(_ context.Context, text string) ([]forge.User, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}

	var found []forge.User

	for _, user := range p.users {
		if containsFold(user.Username, text) || containsFold(user.Name, text) {
			found = append(found, user)
		}
	}

	return found, nil
}

func matches(q forge.Query, d forge.Detail) bool {
	return slices.ContainsFunc(q.Groups, func(g forge.StateGroup) bool { return inGroup(g, d.State) }) &&
		(len(q.Repos) == 0 || slices.Contains(q.Repos, d.Ref.Repo)) &&
		(q.Assignee == "" || slices.ContainsFunc(d.Assignees, sameUser(q.Assignee))) &&
		(q.Reviewer == "" || slices.ContainsFunc(d.Reviewers, func(r forge.Reviewer) bool { return sameUser(q.Reviewer)(r.User) })) &&
		(q.Author == "" || sameUser(q.Author)(d.Author)) &&
		matchesSearch(q.Search, d)
}

func inGroup(group forge.StateGroup, state forge.State) bool {
	if group.State != forge.StateOpen {
		return group.State == state
	}

	switch group.Draft {
	case forge.DraftOnly:
		return state == forge.StateDraft
	case forge.DraftExcluded:
		return state == forge.StateOpen
	}

	return state == forge.StateOpen || state == forge.StateDraft
}

func sameUser(username string) func(forge.User) bool {
	return func(u forge.User) bool {
		return strings.EqualFold(u.Username, username)
	}
}

func matchesSearch(search string, d forge.Detail) bool {
	for _, word := range strings.Fields(search) {
		if !containsFold(d.Title, word) && !containsFold(d.Description, word) {
			return false
		}
	}

	return true
}

func containsFold(text, part string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(part)))
}

// pictureRunner stands in for gh and glab: the real providers' FetchImage checks the allow-list and hands it
// the endpoint, which ends in the picture's file name.
type pictureRunner struct {
	pictures map[string][]byte
}

func (r pictureRunner) GraphQL(context.Context, string, map[string]any) (json.RawMessage, error) {
	return nil, ErrNoRequests
}

func (r pictureRunner) Get(context.Context, string) (json.RawMessage, error) {
	return nil, ErrNoRequests
}

func (r pictureRunner) Download(_ context.Context, endpoint string, limit int64) ([]byte, error) {
	data, ok := r.pictures[pictureName(endpoint)]

	if !ok {
		return nil, fmt.Errorf("%s: %w", endpoint, errNotFound)
	}

	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", endpoint, limit)
	}

	return data, nil
}

// pictureName is the file an endpoint asks for: the last path segment, or for GitLab's repository files API
// (projects/<id>/repository/files/<escaped path>/raw?ref=<sha>) the escaped path's last segment.
func pictureName(endpoint string) string {
	if _, rest, ok := strings.Cut(endpoint, repositoryFilesPart); ok {
		escaped, _, _ := strings.Cut(rest, "/")

		if file, err := url.PathUnescape(escaped); err == nil {
			return path.Base(file)
		}
	}

	return path.Base(endpoint)
}

func people() []forge.User {
	return []forge.User{
		{Username: "alice", Name: "Alice Martin"},
		{Username: "bob", Name: "Bob Stone"},
		{Username: "bobby", Name: "Bobby Lane"},
		{Username: "carol", Name: "Carol Diaz"},
		{Username: "dave", Name: "Dave Kim"},
	}
}

func user(username string) forge.User {
	for _, person := range people() {
		if person.Username == username {
			return person
		}
	}

	return forge.User{Username: username}
}

func users(usernames ...string) []forge.User {
	var list []forge.User

	for _, username := range usernames {
		list = append(list, user(username))
	}

	return list
}

func reviewer(username string, state forge.ReviewState) forge.Reviewer {
	return forge.Reviewer{User: user(username), State: state, Approved: state == forge.ReviewApproved}
}

func note(author string, at time.Time, body string) forge.Note {
	return forge.Note{Author: user(author), CreatedAt: at, Body: body}
}

func systemNote(author string, at time.Time, body string) forge.Thread {
	return forge.Thread{Notes: []forge.Note{{Author: user(author), CreatedAt: at, Body: body, System: true}}}
}

func job(name string, status forge.PipelineStatus, duration time.Duration, link string) forge.Job {
	return forge.Job{Name: name, Status: status, Duration: duration, URL: link}
}

func stage(name string, jobs ...forge.Job) forge.Stage {
	return forge.Stage{Name: name, Status: stageStatus(jobs), Jobs: jobs}
}

func stageStatus(jobs []forge.Job) forge.PipelineStatus {
	order := []forge.PipelineStatus{forge.PipelineFailed, forge.PipelineRunning, forge.PipelinePending, forge.PipelineManual, forge.PipelinePassed, forge.PipelineCanceled}

	for _, status := range order {
		if slices.ContainsFunc(jobs, func(j forge.Job) bool { return j.Status == status }) {
			return status
		}
	}

	return forge.PipelineSkipped
}
