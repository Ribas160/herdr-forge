package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const repoSearchLimit = 20

type repoSearchResponse struct {
	Projects *struct {
		Nodes []*projectNode `json:"nodes"`
	} `json:"projects"`
}

func searchRepos(ctx context.Context, runner Runner, text string) ([]string, error) {
	doc := repoSearchDocument(strings.TrimSpace(text))
	data, err := runner.GraphQL(ctx, doc.text, doc.vars)
	partial, err := splitPartial(err)

	if err != nil {
		return nil, err
	}

	repos, err := parseRepos(data)

	if err != nil {
		return nil, err
	}

	return repos, partial
}

func parseRepos(data json.RawMessage) ([]string, error) {
	var response repoSearchResponse

	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode repo search: %w", err)
	}

	repos := []string{}

	if response.Projects == nil {
		return repos, nil
	}

	for _, node := range response.Projects.Nodes {
		if node == nil || node.FullPath == "" {
			continue
		}

		repos = append(repos, node.FullPath)
	}

	return repos, nil
}
