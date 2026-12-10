package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/herdr"
	"github.com/Ribas160/herdr-forge/internal/store"
	"github.com/Ribas160/herdr-forge/internal/ui"
)

const legacyState = `{"version": 1, "active_tab": "review"}`

func listenInTwoWorkspaces(t *testing.T, dir string) {
	t.Helper()
	listenInTab(t, herdr.WorkspaceSocketPath(dir, "w1"), "w1:p2", "w1:t3")
	listenInTab(t, herdr.WorkspaceSocketPath(dir, "w2"), "w2:p5", "w2:t4")
}

func TestToggleTargetsInvokingWorkspace(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want [][]string
	}{
		{
			name: "workspace from the plugin context",
			vars: map[string]string{contextJSONEnv: `{"workspace_id":"w2","focused_pane_id":"w1:p2"}`, workspaceIDEnv: "w1"},
			want: [][]string{{"plugin", "pane", "focus", "w2:p5"}, {"tab", "focus", "w2:t4"}},
		},
		{
			name: "workspace from the action env",
			vars: map[string]string{workspaceIDEnv: "w1"},
			want: [][]string{{"plugin", "pane", "focus", "w1:p2"}, {"tab", "focus", "w1:t3"}},
		},
		{
			name: "workspace of the focused pane",
			vars: map[string]string{contextJSONEnv: `{"focused_pane_id":"w2:p5"}`},
			want: [][]string{{"pane", "list"}, {"plugin", "pane", "focus", "w2:p5"}, {"tab", "focus", "w2:t4"}},
		},
		{
			name: "workspace without a browser opens one there",
			vars: map[string]string{contextJSONEnv: `{"workspace_id":"w3"}`},
			want: [][]string{{"plugin", "pane", "open", "--plugin", "herdr-forge", "--entrypoint", browserPane, "--placement", "tab", "--workspace", "w3", "--focus", "--env", "HERDR_FORGE_FOCUS=1"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listenInTwoWorkspaces(t, shortStateDir(t))
			recorder := &herdrRecorder{}

			code, stderr := runHandOff([]string{"toggle"}, tt.vars, "", recorder, nil)

			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}

			requireHerdrCalls(t, recorder, tt.want...)
		})
	}
}

func TestOpenURLTargetsClickedPaneWorkspace(t *testing.T) {
	tests := []struct {
		name    string
		context string
		want    [][]string
	}{
		{
			name:    "workspace from the click context",
			context: `{"invocation_source":"link_click","focused_pane_id":"w2:p6","workspace_id":"w2"}`,
			want:    [][]string{{"plugin", "pane", "focus", "w2:p5"}, {"tab", "focus", "w2:t4"}},
		},
		{
			name:    "workspace of the clicked pane",
			context: `{"invocation_source":"link_click","focused_pane_id":"w2:p5"}`,
			want:    [][]string{{"pane", "list"}, {"plugin", "pane", "focus", "w2:p5"}, {"tab", "focus", "w2:t4"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := shortStateDir(t)
			var inW1, inW2 []herdr.Request
			listenForLinks(t, herdr.WorkspaceSocketPath(dir, "w1"), "w1:p2", func(req herdr.Request) error {
				inW1 = append(inW1, req)

				return nil
			})
			listenInTabForLinks(t, herdr.WorkspaceSocketPath(dir, "w2"), "w2:p5", "w2:t4", func(req herdr.Request) error {
				inW2 = append(inW2, req)

				return nil
			})
			recorder := &herdrRecorder{}

			code, stderr := runHandOff([]string{"open-url", mrURL}, map[string]string{contextJSONEnv: tt.context}, "", recorder, nil)

			if code != 0 || len(inW1) != 0 || len(inW2) != 1 || inW2[0].URL != mrURL {
				t.Fatalf("exit %d, stderr %q, w1 got %+v, w2 got %+v", code, stderr, inW1, inW2)
			}

			requireHerdrCalls(t, recorder, tt.want...)
		})
	}
}

func TestBrowsersInTwoWorkspacesListenConcurrently(t *testing.T) {
	dir := shortStateDir(t)
	recorder := &herdrRecorder{}
	var pinged []herdr.Response
	pingBoth := func(ui.Config) error {
		for _, workspaceID := range []string{"w1", "w2"} {
			resp, err := herdr.Ping(herdr.WorkspaceSocketPath(dir, workspaceID))

			if err != nil {
				return err
			}

			pinged = append(pinged, resp)
		}

		return nil
	}
	startSecond := func(ui.Config) error {
		code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, map[string]string{paneIDEnv: "w2:p5"}, "", recorder, pingBoth)

		if code != 0 {
			return errors.New(stderr)
		}

		return nil
	}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, map[string]string{paneIDEnv: "w1:p2"}, "", recorder, startSecond)

	want := []herdr.Response{{PaneID: "w1:p2", TabID: "w1:t3"}, {PaneID: "w2:p5", TabID: "w2:t4"}}

	if code != 0 || !slices.Equal(pinged, want) {
		t.Fatalf("exit %d, stderr %q, pinged %+v", code, stderr, pinged)
	}
}

type startedBrowser struct {
	state store.State
	saver ui.StateSaver
}

func startBrowser(t *testing.T, paneID string, recorder *herdrRecorder) startedBrowser {
	t.Helper()

	var started startedBrowser
	runUI := func(cfg ui.Config) error {
		active := activeDriver(cfg)
		started = startedBrowser{state: active.State, saver: active.Saver}

		return errors.Join(cfg.Warnings...)
	}
	vars := map[string]string{}

	if paneID != "" {
		vars[paneIDEnv] = paneID
	}

	if code, stderr := runHandOff([]string{"--driver", "gitlab", "--host", "gitlab.example.com"}, vars, "", recorder, runUI); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	return started
}

func saveActiveTab(t *testing.T, browser startedBrowser, tab filter.Tab) {
	t.Helper()

	state := browser.state
	state.ActiveTab = tab

	if err := browser.saver.Save(state); err != nil {
		t.Fatal(err)
	}
}

func TestWorkspaceStatesAreIsolatedAndStartFromLegacyState(t *testing.T) {
	dir := shortStateDir(t)
	legacy := filepath.Join(dir, "state.json")
	writeFile(t, legacy, legacyState)
	recorder := &herdrRecorder{}

	shop := startBrowser(t, "w1:p2", recorder)

	if shop.state.ActiveTab != filter.TabReview {
		t.Fatalf("w1 starts with %q, want the legacy state", shop.state.ActiveTab)
	}

	saveActiveTab(t, shop, filter.TabAuthored)

	if billing := startBrowser(t, "w2:p5", recorder); billing.state.ActiveTab != filter.TabReview {
		t.Fatalf("w2 starts with %q, want the legacy state, not w1's", billing.state.ActiveTab)
	}

	if again := startBrowser(t, "w1:p4", recorder); again.state.ActiveTab != filter.TabAuthored {
		t.Fatalf("w1 restarts with %q, want its own state", again.state.ActiveTab)
	}

	if data, err := os.ReadFile(legacy); err != nil || string(data) != legacyState {
		t.Fatalf("legacy state must stay untouched: %q, %v", data, err)
	}
}

func TestWorkspaceStateFollowsLabelAcrossIDChanges(t *testing.T) {
	tests := []struct {
		name  string
		label string
		want  filter.Tab
	}{
		{name: "same label after a restart", label: "shop", want: filter.TabCustom},
		{name: "renamed workspace starts fresh", label: "shop-v2", want: filter.TabAssigned},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shortStateDir(t)
			saveActiveTab(t, startBrowser(t, "w1:p2", &herdrRecorder{}), filter.TabCustom)
			restored := &herdrRecorder{
				panes:      `{"result":{"panes":[{"pane_id":"w7:p1","tab_id":"w7:t1","workspace_id":"w7"}]}}`,
				workspaces: `{"result":{"workspaces":[{"workspace_id":"w7","label":"` + tt.label + `"}]}}`,
			}

			if got := startBrowser(t, "w7:p1", restored); got.state.ActiveTab != tt.want {
				t.Fatalf("active tab %q, want %q", got.state.ActiveTab, tt.want)
			}
		})
	}
}

func TestRunOutsideHerdrKeepsLegacyState(t *testing.T) {
	dir := shortStateDir(t)
	recorder := &herdrRecorder{}

	browser := startBrowser(t, "", recorder)
	saveActiveTab(t, browser, filter.TabCustom)
	legacy, err := store.OpenWorkspace("")

	if err != nil || len(recorder.recorded()) != 0 {
		t.Fatalf("open legacy store: %v, calls %q", err, recorder.recorded())
	}

	if saved, err := legacy.Load(); err != nil || saved.State(store.LegacyDriver).ActiveTab != filter.TabCustom || legacy.Path() != filepath.Join(dir, "state.json") {
		t.Fatalf("legacy state.json %+v, %v; want the saved tab", saved, err)
	}
}

func TestRunWithoutWorkspaceFallsBackToLegacySocket(t *testing.T) {
	dir := shortStateDir(t)
	listenAsBrowser(t, herdr.SocketPath(dir), "w1:p2")
	recorder := &herdrRecorder{failures: map[string]error{"pane list": errors.New("server not running")}}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, map[string]string{paneIDEnv: "w1:p4"}, "", recorder, nil)

	if code != 1 || !strings.Contains(stderr, "already running in pane w1:p2") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}
