package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

func searchUsers(ctx context.Context, runner Runner, text string) ([]forge.User, error) {
	terms := searchTerms(text)

	if len(terms) == 0 {
		return nil, nil
	}

	doc := userSearchDocument(strings.Join(append(terms, "type:user"), " "))
	data, err := runner.GraphQL(ctx, doc.text, doc.vars)
	partial, err := splitPartial(err)

	if err != nil {
		return nil, err
	}

	users, err := parseUsers(data)

	if err != nil {
		return nil, err
	}

	return users, partial
}

func parseUsers(data json.RawMessage) ([]forge.User, error) {
	var response struct {
		Search *struct {
			Nodes []*struct {
				Login string `json:"login"`
				Name  string `json:"name"`
			} `json:"nodes"`
		} `json:"search"`
	}

	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode user search: %w", err)
	}

	users := []forge.User{}

	if response.Search == nil {
		return users, nil
	}

	for _, node := range response.Search.Nodes {
		if node != nil && node.Login != "" {
			users = append(users, forge.User{Username: node.Login, Name: node.Name})
		}
	}

	return users, nil
}
