package herdr

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type TabResolver func(context.Context) (string, error)

type paneList struct {
	Result struct {
		Panes []paneEntry `json:"panes"`
	} `json:"result"`
}

type paneEntry struct {
	PaneID      string `json:"pane_id"`
	TabID       string `json:"tab_id"`
	WorkspaceID string `json:"workspace_id"`
}

func (c *CLI) FocusTab(ctx context.Context, tabID string) error {
	_, err := c.run(ctx, c.bin, "tab", "focus", tabID)

	return err
}

func (c *CLI) RenameTab(ctx context.Context, tabID, title string) error {
	_, err := c.run(ctx, c.bin, "tab", "rename", tabID, title)

	return err
}

func (c *CLI) PaneTab(ctx context.Context, paneID string) (string, error) {
	return c.paneField(ctx, paneID, func(pane paneEntry) string { return pane.TabID })
}

func (c *CLI) paneField(ctx context.Context, paneID string, field func(paneEntry) string) (string, error) {
	panes, err := c.panes(ctx)

	if err != nil {
		return "", err
	}

	for _, pane := range panes {
		if pane.PaneID == paneID && field(pane) != "" {
			return field(pane), nil
		}
	}

	return "", fmt.Errorf("pane %s not found in herdr pane list", paneID)
}

func (c *CLI) panes(ctx context.Context) ([]paneEntry, error) {
	out, err := c.run(ctx, c.bin, "pane", "list")

	if err != nil {
		return nil, err
	}

	var list paneList

	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("parse herdr pane list: %w", err)
	}

	return list.Result.Panes, nil
}

// The pane list goes first because HERDR_TAB_ID is fixed at spawn and goes stale
// once the pane is moved with `herdr pane move --tab`.
func ResolveTab(ctx context.Context, cli *CLI, paneID, envTabID string) (string, error) {
	tabID, err := cli.PaneTab(ctx, paneID)

	return listedOrEnv(tabID, err, envTabID)
}

func listedOrEnv(listed string, listErr error, envValue string) (string, error) {
	if listErr == nil {
		return listed, nil
	}

	if envValue = strings.TrimSpace(envValue); envValue != "" {
		return envValue, nil
	}

	return "", listErr
}

func (c *CLI) FocusTabIfKnown(ctx context.Context, tabID string) error {
	if tabID == "" {
		return nil
	}

	return c.FocusTab(ctx, tabID)
}
