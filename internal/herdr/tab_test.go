package herdr

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

const paneListOutput = `{"id":"cli:pane:list","result":{"panes":[` +
	`{"pane_id":"w1:p1","tab_id":"w1:t1","workspace_id":"w1"},` +
	`{"pane_id":"w1:p2","tab_id":"w1:t3","workspace_id":"w1"}]}}`

func staticTab(tabID string) TabResolver {
	return func(context.Context) (string, error) {
		return tabID, nil
	}
}

func failingTab(context.Context) (string, error) {
	return "", errors.New("pane w1:p2 not found in herdr pane list")
}

func listenWithTab(t *testing.T, path, paneID string, tabOf TabResolver) {
	t.Helper()

	server, err := Listen(path, paneID, tabOf, acceptOpen)

	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	t.Cleanup(func() { server.Close() })
}

func callArgs(calls []herdrCall) [][]string {
	args := make([][]string, len(calls))

	for i, call := range calls {
		args[i] = call.args
	}

	return args
}

func requireCalls(t *testing.T, calls []herdrCall, want ...[]string) {
	t.Helper()

	got := callArgs(calls)

	if !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Fatalf("calls %q, want %q", got, want)
	}
}

func TestTabCommandArgs(t *testing.T) {
	fake := newFakeHerdr()
	cli := NewCLI("herdr", fake.run)

	if err := cli.FocusTab(context.Background(), "w1:t3"); err != nil {
		t.Fatal(err)
	}

	if err := cli.RenameTab(context.Background(), "w1:t3", "GitLab"); err != nil {
		t.Fatal(err)
	}

	requireCalls(t, fake.calls, []string{"tab", "focus", "w1:t3"}, []string{"tab", "rename", "w1:t3", "GitLab"})
}

func TestResolveTab(t *testing.T) {
	tests := []struct {
		name     string
		output   string
		listErr  error
		envTabID string
		want     string
		wantErr  string
	}{
		{name: "pane list without env", output: paneListOutput, want: "w1:t3"},
		{name: "pane list wins over a stale env", output: paneListOutput, envTabID: "w1:t9", want: "w1:t3"},
		{name: "pane not found falls back to env", output: `{"result":{"panes":[]}}`, envTabID: "w1:t9", want: "w1:t9"},
		{name: "pane not found without env", output: `{"result":{"panes":[{"pane_id":"w1:p1","tab_id":"w1:t1"}]}}`, wantErr: "pane w1:p2 not found"},
		{name: "pane without tab id", output: `{"result":{"panes":[{"pane_id":"w1:p2"}]}}`, wantErr: "pane w1:p2 not found"},
		{name: "malformed json without env", output: "{not json", wantErr: "parse herdr pane list"},
		{name: "malformed json falls back to env", output: "{not json", envTabID: " w1:t9 ", want: "w1:t9"},
		{name: "herdr error without env", listErr: errors.New("server not running"), wantErr: "server not running"},
		{name: "herdr error falls back to env", listErr: errors.New("server not running"), envTabID: "w1:t9", want: "w1:t9"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeHerdr{outputs: map[string]string{"pane list": tt.output}, failures: map[string]error{"pane list": tt.listErr}}

			got, err := ResolveTab(context.Background(), NewCLI("herdr", fake.run), "w1:p2", tt.envTabID)

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("tab %q, err %v, want %q", got, err, tt.wantErr)
				}

				return
			}

			if err != nil || got != tt.want {
				t.Fatalf("tab %q, err %v, want %q", got, err, tt.want)
			}

			requireCalls(t, fake.calls, []string{"pane", "list"})
		})
	}
}

func TestServerRepliesWithResolvedTab(t *testing.T) {
	tests := []struct {
		name  string
		tabOf TabResolver
		want  Response
	}{
		{name: "resolved tab", tabOf: staticTab("w1:t3"), want: Response{PaneID: "w1:p2", TabID: "w1:t3"}},
		{name: "resolver failure drops the tab", tabOf: failingTab, want: Response{PaneID: "w1:p2"}},
		{name: "no resolver", want: Response{PaneID: "w1:p2"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := shortSocketPath(t)
			listenWithTab(t, path, "w1:p2", tt.tabOf)

			ping, err := Ping(path)

			if err != nil || ping != tt.want {
				t.Fatalf("ping %+v, err %v, want %+v", ping, err, tt.want)
			}

			open, err := SendLink(path, testMRURL, "")

			if err != nil || open != tt.want {
				t.Fatalf("open %+v, err %v, want %+v", open, err, tt.want)
			}
		})
	}
}

func TestServerResolvesTabOnEveryRequest(t *testing.T) {
	path := shortSocketPath(t)
	tabs := []string{"w1:t3", "w1:t5"}
	calls := 0
	listenWithTab(t, path, "w1:p2", func(context.Context) (string, error) {
		tab := tabs[calls]
		calls++

		return tab, nil
	})

	for _, want := range tabs {
		if resp, err := Ping(path); err != nil || resp.TabID != want {
			t.Fatalf("reply %+v, err %v, want tab %q", resp, err, want)
		}
	}
}

func TestSecondInstanceLearnsLiveTab(t *testing.T) {
	path := shortSocketPath(t)
	listenWithTab(t, path, "w1:p2", staticTab("w1:t3"))

	_, err := Listen(path, "w2:p5", nil, acceptOpen)

	var running AlreadyRunningError

	if !errors.As(err, &running) || running != (AlreadyRunningError{PaneID: "w1:p2", TabID: "w1:t3"}) {
		t.Fatalf("err %v", err)
	}
}

func TestToggleFocusesLivePaneAndTab(t *testing.T) {
	path := shortSocketPath(t)
	listenWithTab(t, path, "w1:p2", staticTab("w1:t3"))
	fake := newFakeHerdr()

	if err := Toggle(context.Background(), path, "", NewCLI("herdr", fake.run)); err != nil {
		t.Fatal(err)
	}

	requireCalls(t, fake.calls, []string{"plugin", "pane", "focus", "w1:p2"}, []string{"tab", "focus", "w1:t3"})
}

func TestToggleReportsTabFocusFailureWithoutOpening(t *testing.T) {
	path := shortSocketPath(t)
	listenWithTab(t, path, "w1:p2", staticTab("w1:t3"))
	fake := &fakeHerdr{failures: map[string]error{"tab focus": errors.New("tab_not_found")}}

	err := Toggle(context.Background(), path, "", NewCLI("herdr", fake.run))

	if err == nil || !strings.Contains(err.Error(), "tab_not_found") {
		t.Fatalf("err %v", err)
	}

	requireCalls(t, fake.calls, []string{"plugin", "pane", "focus", "w1:p2"}, []string{"tab", "focus", "w1:t3"})
}

func TestOpenURLLiveInstanceFocusesPaneAndTab(t *testing.T) {
	path := shortSocketPath(t)
	recorder := newOpenRecorder()
	server, err := Listen(path, "w1:p2", staticTab("w1:t3"), recorder.handle)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { server.Close() })
	fake := newFakeHerdr()

	if err := OpenURL(context.Background(), path, "", NewCLI("herdr", fake.run), testMRURL, ""); err != nil {
		t.Fatal(err)
	}

	if got := <-recorder.requests; got.URL != testMRURL {
		t.Fatalf("handler got %+v", got)
	}

	requireCalls(t, fake.calls, []string{"plugin", "pane", "focus", "w1:p2"}, []string{"tab", "focus", "w1:t3"})
}
