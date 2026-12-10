package herdr

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	OpenURLEnv  = "HERDR_FORGE_OPEN_URL"
	FromPaneEnv = "HERDR_FORGE_FROM_PANE"
	FocusEnv    = "HERDR_FORGE_FOCUS"
)

type InvocationContext struct {
	WorkspaceID      string `json:"workspace_id"`
	FocusedPaneID    string `json:"focused_pane_id"`
	FocusedPaneAgent string `json:"focused_pane_agent"`
}

func ParseInvocationContext(raw string) (InvocationContext, error) {
	var invocation InvocationContext

	if strings.TrimSpace(raw) == "" {
		return invocation, nil
	}

	if err := json.Unmarshal([]byte(raw), &invocation); err != nil {
		return InvocationContext{}, fmt.Errorf("parse plugin context: %w", err)
	}

	return invocation, nil
}

func (c InvocationContext) SourcePane() string {
	parts := []string{strings.TrimSpace(c.FocusedPaneID), strings.TrimSpace(c.FocusedPaneAgent)}

	return strings.TrimSpace(strings.Join(parts, " "))
}

func OpenURL(ctx context.Context, socketPath, workspaceID string, cli *CLI, url, fromPane string) error {
	resp, err := SendLink(socketPath, url, fromPane)

	if err == nil {
		return focusAnsweringBrowser(ctx, cli, resp)
	}

	if resp.Error != "" {
		return fmt.Errorf("herdr-forge refused the link: %w", err)
	}

	return cli.OpenPane(ctx, workspaceID, linkEnv(url, fromPane))
}

func SendLink(socketPath, url, fromPane string) (Response, error) {
	return Send(socketPath, Request{Op: OpOpen, URL: url, FromPane: fromPane})
}

func focusAnsweringBrowser(ctx context.Context, cli *CLI, resp Response) error {
	if resp.PaneID == "" {
		return errNoPaneID
	}

	if err := cli.FocusPane(ctx, resp.PaneID); err != nil {
		return err
	}

	return cli.FocusTabIfKnown(ctx, resp.TabID)
}

func linkEnv(url, fromPane string) []string {
	env := []string{OpenURLEnv + "=" + url}

	if fromPane != "" {
		env = append(env, FromPaneEnv+"="+fromPane)
	}

	return env
}
