package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	DefaultHost     = "github.com"
	pullPathSegment = "pull"
)

var _ forge.Provider = (*Provider)(nil)

type Provider struct {
	host   string
	runner Runner
	orgs   orgCache
}

func NewProvider(host string, runner Runner) *Provider {
	return &Provider{host: host, runner: runner}
}

func Terms() forge.Terms {
	return forge.Terms{Name: "GitHub", Noun: "PR", NounPlural: "PRs", LongNounPlural: "pull requests", RefPrefix: "#", Tool: "gh", PipelineNoun: "Checks"}
}

func (p *Provider) Terms() forge.Terms {
	return Terms()
}

func (p *Provider) Me(ctx context.Context) (forge.User, error) {
	return fetchMe(ctx, p.runner)
}

func (p *Provider) List(ctx context.Context, q forge.Query) (forge.Page, error) {
	return fetchList(ctx, p.runner, q)
}

func (p *Provider) Detail(ctx context.Context, ref forge.Ref) (forge.Detail, error) {
	return fetchDetail(ctx, p.runner, ref)
}

func (p *Provider) SearchRepos(ctx context.Context, text string) ([]string, error) {
	return searchRepos(ctx, p.runner, &p.orgs, text)
}

func (p *Provider) SearchUsers(ctx context.Context, text string) ([]forge.User, error) {
	return searchUsers(ctx, p.runner, text)
}

func (p *Provider) ParseURL(raw string) (forge.Ref, bool) {
	return parsePullRequestURL(p.host, raw)
}

func (p *Provider) ListURL(q forge.Query) string {
	return listURL(p.host, q)
}

type orgCache struct {
	mu     sync.Mutex
	logins []string
	loaded bool
}

func fetchMe(ctx context.Context, runner Runner) (forge.User, error) {
	data, err := runner.GraphQL(ctx, meQuery, nil)
	partial, err := splitPartial(err)

	if err != nil {
		return forge.User{}, err
	}

	var response struct {
		Viewer *struct {
			Login string `json:"login"`
			Name  string `json:"name"`
		} `json:"viewer"`
	}

	if err := json.Unmarshal(data, &response); err != nil {
		return forge.User{}, fmt.Errorf("decode viewer: %w", err)
	}

	if response.Viewer == nil || response.Viewer.Login == "" {
		return forge.User{}, fmt.Errorf("%w: no viewer in the response", forge.ErrUnauthorized)
	}

	return forge.User{Username: response.Viewer.Login, Name: response.Viewer.Name}, partial
}

func parsePullRequestURL(host, raw string) (forge.Ref, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))

	if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Host, host) {
		return forge.Ref{}, false
	}

	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")

	if len(segments) < 4 || segments[2] != pullPathSegment {
		return forge.Ref{}, false
	}

	repo := segments[0] + "/" + segments[1]
	number, ok := pullNumber(segments[3])

	if !ok || checkRepo(repo) != nil {
		return forge.Ref{}, false
	}

	return forge.Ref{Repo: repo, Number: number}, true
}

func pullNumber(segment string) (int, bool) {
	text := strings.TrimRightFunc(segment, unicode.IsPunct)
	number, err := strconv.Atoi(text)

	if err != nil || number <= 0 || strconv.Itoa(number) != text {
		return 0, false
	}

	return number, true
}

func (p *Provider) Changes(ctx context.Context, ref forge.Ref) (forge.Changes, error) {
	return fetchChanges(ctx, p.runner, p.host, ref)
}

func (p *Provider) LineURL(file forge.ChangedFile, hunk, line int) string {
	return lineURL(file, hunk, line)
}
