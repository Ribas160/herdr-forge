package herdr

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const workspaceListOutput = `{"id":"cli:workspace:list","result":{"type":"workspace_list","workspaces":[` +
	`{"workspace_id":"w1","label":"shop","number":1},` +
	`{"workspace_id":"w2","label":"billing","number":2},` +
	`{"workspace_id":"w3","label":"shop","number":3},` +
	`{"workspace_id":"w4","label":"  ","number":4},` +
	`{"workspace_id":"w5","label":"shop","number":5}]}}`

func TestWorkspaceSocketPath(t *testing.T) {
	dir := filepath.FromSlash("/home/alice/.local/state/herdr/plugins/herdr-forge")
	long := WorkspaceSocketPath(dir, "w654322fe686821abcdef0123456789")
	short := WorkspaceSocketPath(dir, "wK")

	if got := WorkspaceSocketPath(dir, ""); got != SocketPath(dir) {
		t.Fatalf("no workspace gives %q, want the legacy socket", got)
	}

	if filepath.Dir(long) != dir || len(long) != len(short) || len(long) != len(SocketPath(dir))+4 {
		t.Fatalf("paths %q and %q must share the dir and a fixed length", long, short)
	}

	if len(long) > 103 {
		t.Fatalf("path %q is %d bytes, over the macOS unix socket limit", long, len(long))
	}

	if long == short || short != WorkspaceSocketPath(dir, "wK") {
		t.Fatal("the socket name must be stable per workspace and differ between workspaces")
	}

	if !strings.HasPrefix(filepath.Base(short), "ws-") || !strings.HasSuffix(short, ".sock") {
		t.Fatalf("socket name %q", filepath.Base(short))
	}
}

func TestResolveWorkspace(t *testing.T) {
	tests := []struct {
		name    string
		output  string
		listErr error
		env     string
		want    string
		wantErr string
	}{
		{name: "pane list", output: paneListOutput, want: "w1"},
		{name: "pane list wins over a stale env", output: paneListOutput, env: "w9", want: "w1"},
		{name: "pane missing falls back to env", output: `{"result":{"panes":[]}}`, env: " w9 ", want: "w9"},
		{name: "pane without workspace id", output: `{"result":{"panes":[{"pane_id":"w1:p2","tab_id":"w1:t3"}]}}`, wantErr: "pane w1:p2 not found"},
		{name: "herdr error falls back to env", listErr: errors.New("server not running"), env: "w9", want: "w9"},
		{name: "herdr error without env", listErr: errors.New("server not running"), wantErr: "server not running"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeHerdr{outputs: map[string]string{"pane list": tt.output}, failures: map[string]error{"pane list": tt.listErr}}

			got, err := ResolveWorkspace(context.Background(), NewCLI("herdr", fake.run), "w1:p2", tt.env)

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("workspace %q, err %v, want %q", got, err, tt.wantErr)
				}

				return
			}

			if err != nil || got != tt.want {
				t.Fatalf("workspace %q, err %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestInvokingWorkspace(t *testing.T) {
	tests := []struct {
		name       string
		invocation InvocationContext
		envID      string
		envPane    string
		listErr    error
		want       string
		wantCalls  [][]string
	}{
		{name: "context wins", invocation: InvocationContext{WorkspaceID: "w2", FocusedPaneID: "w1:p2"}, envID: "w1", want: "w2"},
		{name: "action env", envID: " w3 ", want: "w3"},
		{name: "focused pane from the context", invocation: InvocationContext{FocusedPaneID: "w1:p2"}, envPane: "w9:p1", want: "w1", wantCalls: [][]string{{"pane", "list"}}},
		{name: "focused pane from the env", envPane: "w1:p1", want: "w1", wantCalls: [][]string{{"pane", "list"}}},
		{name: "pane list failure", envPane: "w1:p1", listErr: errors.New("server not running"), wantCalls: [][]string{{"pane", "list"}}},
		{name: "nothing names a workspace"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeHerdr{outputs: map[string]string{"pane list": paneListOutput}, failures: map[string]error{"pane list": tt.listErr}}

			got := InvokingWorkspace(context.Background(), NewCLI("herdr", fake.run), tt.invocation, tt.envID, tt.envPane)

			if got != tt.want {
				t.Fatalf("workspace %q, want %q", got, tt.want)
			}

			requireCalls(t, fake.calls, tt.wantCalls...)
		})
	}
}

func TestWorkspaceKey(t *testing.T) {
	tests := []struct {
		name        string
		workspaceID string
		output      string
		listErr     error
		want        string
		wantErr     string
	}{
		{name: "label", workspaceID: "w2", output: workspaceListOutput, want: "billing"},
		{name: "first of a shared label keeps it", workspaceID: "w1", output: workspaceListOutput, want: "shop"},
		{name: "second of a shared label", workspaceID: "w3", output: workspaceListOutput, want: "shop#2"},
		{name: "third of a shared label", workspaceID: "w5", output: workspaceListOutput, want: "shop#3"},
		{name: "blank label uses the id", workspaceID: "w4", output: workspaceListOutput, want: "id:w4"},
		{name: "unknown workspace", workspaceID: "w9", output: workspaceListOutput, wantErr: "workspace w9 not found"},
		{name: "malformed json", workspaceID: "w1", output: "{not json", wantErr: "parse herdr workspace list"},
		{name: "herdr error", workspaceID: "w1", listErr: errors.New("server not running"), wantErr: "server not running"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeHerdr{outputs: map[string]string{"workspace list": tt.output}, failures: map[string]error{"workspace list": tt.listErr}}

			got, err := NewCLI("herdr", fake.run).WorkspaceKey(context.Background(), tt.workspaceID)

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("key %q, err %v, want %q", got, err, tt.wantErr)
				}

				return
			}

			if err != nil || got != tt.want {
				t.Fatalf("key %q, err %v, want %q", got, err, tt.want)
			}

			requireCalls(t, fake.calls, []string{"workspace", "list"})
		})
	}
}

func TestToggleOpensPaneInItsWorkspace(t *testing.T) {
	fake := newFakeHerdr()

	if err := Toggle(context.Background(), shortSocketPath(t), "w2", NewCLI("herdr", fake.run)); err != nil {
		t.Fatal(err)
	}

	want := []string{"plugin", "pane", "open", "--plugin", "herdr-forge", "--entrypoint", browserPane, "--placement", "tab", "--workspace", "w2", "--focus", "--env", "HERDR_FORGE_FOCUS=1"}

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, want) {
		t.Fatalf("calls %+v, want %q", fake.calls, want)
	}
}

func TestOpenURLColdStartOpensPaneInItsWorkspace(t *testing.T) {
	fake := newFakeHerdr()

	if err := OpenURL(context.Background(), shortSocketPath(t), "w2", NewCLI("herdr", fake.run), testMRURL, ""); err != nil {
		t.Fatal(err)
	}

	want := append(openPaneArgs("w2", nil), "--env", OpenURLEnv+"="+testMRURL)

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, want) || !slices.Contains(want, "--workspace") {
		t.Fatalf("calls %+v, want %q", fake.calls, want)
	}
}
