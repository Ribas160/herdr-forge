package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const userSearchLimit = 20

type userSearchResponse struct {
	Users *struct {
		Nodes []*userSearchNode `json:"nodes"`
	} `json:"users"`
}

type userSearchNode struct {
	Username string `json:"username"`
	Name     string `json:"name"`
}

func searchUsers(ctx context.Context, runner Runner, text string) ([]forge.User, error) {
	text = strings.TrimSpace(text)

	if text == "" {
		return nil, nil
	}

	doc := userSearchDocument(text)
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
	var response userSearchResponse

	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode user search: %w", err)
	}

	users := []forge.User{}

	if response.Users == nil {
		return users, nil
	}

	for _, node := range response.Users.Nodes {
		if node == nil || node.Username == "" {
			continue
		}

		users = append(users, forge.User{Username: node.Username, Name: node.Name})
	}

	return users, nil
}
