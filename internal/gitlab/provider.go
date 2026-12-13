package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const mergeRequestPathMarker = "/-/merge_requests/"

var _ forge.Provider = (*Provider)(nil)

type Provider struct {
	host   string
	runner Runner
}

func NewProvider(host string, runner Runner) *Provider {
	return &Provider{host: host, runner: runner}
}

func Terms() forge.Terms {
	return forge.Terms{Name: "GitLab", Noun: "MR", NounPlural: "MRs", LongNounPlural: "merge requests", RefPrefix: "!", Tool: "glab", PipelineNoun: "Pipeline", ExactApprovals: true}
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
	return fetchDetail(ctx, p.runner, p.host, ref)
}

func (p *Provider) SearchRepos(ctx context.Context, text string) ([]string, error) {
	return searchRepos(ctx, p.runner, text)
}

func (p *Provider) SearchUsers(ctx context.Context, text string) ([]forge.User, error) {
	return searchUsers(ctx, p.runner, text)
}

func (p *Provider) ParseURL(raw string) (forge.Ref, bool) {
	return parseMergeRequestURL(p.host, raw)
}

func (p *Provider) ListURL(q forge.Query) string {
	return listURL(p.host, q)
}

func fetchMe(ctx context.Context, runner Runner) (forge.User, error) {
	data, err := runner.GraphQL(ctx, meQuery, nil)
	partial, err := splitPartial(err)

	if err != nil {
		return forge.User{}, err
	}

	var response struct {
		CurrentUser *userNode `json:"currentUser"`
	}

	if err := json.Unmarshal(data, &response); err != nil {
		return forge.User{}, fmt.Errorf("decode current user: %w", err)
	}

	if response.CurrentUser == nil || response.CurrentUser.Username == "" {
		return forge.User{}, fmt.Errorf("%w: no current user in the response", forge.ErrUnauthorized)
	}

	return forge.User{Username: response.CurrentUser.Username}, partial
}

func parseMergeRequestURL(host, raw string) (forge.Ref, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))

	if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Host, host) {
		return forge.Ref{}, false
	}

	repo, rest, found := strings.Cut(parsed.Path, mergeRequestPathMarker)
	repo = strings.Trim(repo, "/")

	if !found || repo == "" {
		return forge.Ref{}, false
	}

	numberText, _, _ := strings.Cut(rest, "/")
	numberText = strings.TrimRightFunc(numberText, unicode.IsPunct)
	number, err := strconv.Atoi(numberText)

	if err != nil || number <= 0 || strconv.Itoa(number) != numberText {
		return forge.Ref{}, false
	}

	return forge.Ref{Repo: repo, Number: number}, true
}

func (p *Provider) Changes(ctx context.Context, ref forge.Ref) (forge.Changes, error) {
	return fetchChanges(ctx, p.runner, p.host, ref)
}

func (p *Provider) LineURL(file forge.ChangedFile, hunk, line int) string {
	return lineURL(file, hunk, line)
}
