package herdr

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

const (
	workspaceSocketPrefix = "ws-"
	socketHashBytes       = 6
	idKeyPrefix           = "id:"
)

type workspaceList struct {
	Result struct {
		Workspaces []workspaceEntry `json:"workspaces"`
	} `json:"result"`
}

type workspaceEntry struct {
	WorkspaceID string `json:"workspace_id"`
	Label       string `json:"label"`
}

// Workspace ids reach 16 characters and macOS caps a unix socket path at 104 bytes, so the
// name is a fixed-length hash: the path is only four bytes longer than the legacy one.
func WorkspaceSocketPath(dir, workspaceID string) string {
	if workspaceID == "" {
		return SocketPath(dir)
	}

	sum := sha256.Sum256([]byte(workspaceID))

	return filepath.Join(dir, workspaceSocketPrefix+hex.EncodeToString(sum[:socketHashBytes])+".sock")
}

func (c *CLI) PaneWorkspace(ctx context.Context, paneID string) (string, error) {
	return c.paneField(ctx, paneID, func(pane paneEntry) string { return pane.WorkspaceID })
}

// The pane list goes first: like HERDR_TAB_ID, HERDR_WORKSPACE_ID is fixed at spawn.
func ResolveWorkspace(ctx context.Context, cli *CLI, paneID, envWorkspaceID string) (string, error) {
	workspaceID, err := cli.PaneWorkspace(ctx, paneID)

	return listedOrEnv(workspaceID, err, envWorkspaceID)
}

// InvokingWorkspace returns "" when nothing names a workspace; callers then use the legacy socket.
func InvokingWorkspace(ctx context.Context, cli *CLI, invocation InvocationContext, envWorkspaceID, envPaneID string) string {
	if workspaceID := cmp.Or(strings.TrimSpace(invocation.WorkspaceID), strings.TrimSpace(envWorkspaceID)); workspaceID != "" {
		return workspaceID
	}

	paneID := cmp.Or(strings.TrimSpace(invocation.FocusedPaneID), strings.TrimSpace(envPaneID))

	if paneID == "" {
		return ""
	}

	workspaceID, err := cli.PaneWorkspace(ctx, paneID)

	if err != nil {
		return ""
	}

	return workspaceID
}

// Labels survive a herdr restart while ids can be renumbered, so state is keyed by label.
func (c *CLI) WorkspaceKey(ctx context.Context, workspaceID string) (string, error) {
	out, err := c.run(ctx, c.bin, "workspace", "list")

	if err != nil {
		return "", err
	}

	var list workspaceList

	if err := json.Unmarshal(out, &list); err != nil {
		return "", fmt.Errorf("parse herdr workspace list: %w", err)
	}

	return workspaceKey(list.Result.Workspaces, workspaceID)
}

func IDKey(workspaceID string) string {
	return idKeyPrefix + workspaceID
}

func workspaceKey(workspaces []workspaceEntry, workspaceID string) (string, error) {
	index := slices.IndexFunc(workspaces, func(w workspaceEntry) bool { return w.WorkspaceID == workspaceID })

	if index < 0 {
		return "", fmt.Errorf("workspace %s not found in herdr workspace list", workspaceID)
	}

	label := strings.TrimSpace(workspaces[index].Label)

	if label == "" {
		return IDKey(workspaceID), nil
	}

	twins := sameLabelBefore(workspaces[:index], label)

	if twins == 0 {
		return label, nil
	}

	return fmt.Sprintf("%s#%d", label, twins+1), nil
}

func sameLabelBefore(workspaces []workspaceEntry, label string) int {
	count := 0

	for _, workspace := range workspaces {
		if strings.TrimSpace(workspace.Label) == label {
			count++
		}
	}

	return count
}
