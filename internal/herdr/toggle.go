package herdr

import "context"

func Toggle(ctx context.Context, socketPath, workspaceID string, cli *CLI) error {
	live, err := Ping(socketPath)

	if err != nil {
		return cli.OpenPane(ctx, workspaceID, nil)
	}

	if err := cli.FocusPane(ctx, live.PaneID); err != nil {
		return cli.OpenPane(ctx, workspaceID, nil)
	}

	return cli.FocusTabIfKnown(ctx, live.TabID)
}
