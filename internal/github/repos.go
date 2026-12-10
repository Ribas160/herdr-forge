package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

type repoNodes struct {
	Nodes []*repositoryNode `json:"nodes"`
}

func searchRepos(ctx context.Context, runner Runner, orgs *orgCache, text string) ([]string, error) {
	text = strings.TrimSpace(text)

	if text == "" {
		return runRepoSearch(ctx, runner, viewerReposDocument(), nil)
	}

	owner, words, scoped := ownerScope(text)

	if scoped {
		return runRepoSearch(ctx, runner, repoSearchDocument(repoQuery(words, []string{"user:" + owner})), nil)
	}

	logins, err := orgs.load(ctx, runner)
	partial, err := splitPartial(err)

	if err != nil {
		return nil, err
	}

	scope := []string{"user:@me"}
	for _, login := range logins {
		scope = append(scope, "org:"+login)
	}

	return runRepoSearch(ctx, runner, repoSearchDocument(repoQuery(words, scope)), partial)
}

func ownerScope(text string) (string, string, bool) {
	owner, rest, found := strings.Cut(text, "/")

	if !found || !loginPattern.MatchString(owner) {
		return "", text, false
	}

	return owner, rest, true
}

func repoQuery(words string, scope []string) string {
	parts := searchTerms(words)

	if len(parts) > 0 {
		parts = append(parts, "in:name")
	}

	parts = append(parts, "fork:true", "archived:false")

	return strings.Join(append(parts, scope...), " ")
}

func runRepoSearch(ctx context.Context, runner Runner, doc document, earlier error) ([]string, error) {
	data, err := runner.GraphQL(ctx, doc.text, doc.vars)
	partial, err := splitPartial(err)

	if err != nil {
		return nil, err
	}

	repos, err := parseRepos(data)

	if err != nil {
		return nil, err
	}

	return repos, joinPartial(earlier, partial)
}

func parseRepos(data json.RawMessage) ([]string, error) {
	var response struct {
		Search *repoNodes `json:"search"`
		Viewer *struct {
			Repositories *repoNodes `json:"repositories"`
		} `json:"viewer"`
	}

	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode repo search: %w", err)
	}

	nodes := response.Search

	if response.Viewer != nil {
		nodes = response.Viewer.Repositories
	}

	return nodes.paths(), nil
}

func (r *repoNodes) paths() []string {
	paths := []string{}

	if r == nil {
		return paths
	}

	for _, node := range r.Nodes {
		if node != nil && node.NameWithOwner != "" {
			paths = append(paths, node.NameWithOwner)
		}
	}

	return paths
}

func (c *orgCache) load(ctx context.Context, runner Runner) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.loaded {
		return c.logins, nil
	}

	doc := viewerOrgsDocument()
	data, err := runner.GraphQL(ctx, doc.text, doc.vars)
	partial, err := splitPartial(err)

	if err != nil {
		return nil, err
	}

	logins, err := parseOrgs(data)

	if err != nil {
		return nil, err
	}

	if partial == nil {
		c.logins, c.loaded = logins, true
	}

	return logins, partial
}

func parseOrgs(data json.RawMessage) ([]string, error) {
	var response struct {
		Viewer *struct {
			Organizations actorNodes `json:"organizations"`
		} `json:"viewer"`
	}

	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode organizations: %w", err)
	}

	if response.Viewer == nil {
		return nil, nil
	}

	var logins []string

	for _, org := range response.Viewer.Organizations.users() {
		if loginPattern.MatchString(org.Username) {
			logins = append(logins, org.Username)
		}
	}

	return logins, nil
}

func joinPartial(errs ...error) error {
	var messages []string

	for _, err := range errs {
		var partial forge.PartialError

		if errors.As(err, &partial) {
			messages = append(messages, partial.Messages...)
		}
	}

	if len(messages) == 0 {
		return nil
	}

	return forge.PartialError{Messages: messages}
}
