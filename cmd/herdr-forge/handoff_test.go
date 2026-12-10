package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/herdr"
	"github.com/Ribas160/herdr-forge/internal/ui"
)

const (
	openPaneOutput = `{"result":{"plugin_pane":{"pane":{"pane_id":"w1:p9","tab_id":"w1:t3"}}}}`
	paneListOutput = `{"result":{"panes":[` +
		`{"pane_id":"w1:p2","tab_id":"w1:t3","workspace_id":"w1"},` +
		`{"pane_id":"w1:p4","tab_id":"w1:t5","workspace_id":"w1"},` +
		`{"pane_id":"w2:p5","tab_id":"w2:t4","workspace_id":"w2"}]}}`
	workspaceListOutput = `{"result":{"workspaces":[{"workspace_id":"w1","label":"shop"},{"workspace_id":"w2","label":"billing"}]}}`
)

var browserPane = herdr.BrowserEntrypoint(runtime.GOOS)

type herdrRecorder struct {
	mu         sync.Mutex
	bins       []string
	calls      [][]string
	err        error
	failures   map[string]error
	panes      string
	workspaces string
}

func (r *herdrRecorder) run(_ context.Context, bin string, args ...string) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.bins = append(r.bins, bin)
	r.calls = append(r.calls, args)

	if r.err != nil {
		return nil, r.err
	}

	if err := r.failures[strings.Join(args[:2], " ")]; err != nil {
		return nil, err
	}

	switch {
	case slices.Equal(args, []string{"pane", "list"}):
		return []byte(cmp.Or(r.panes, paneListOutput)), nil
	case slices.Equal(args, []string{"workspace", "list"}):
		return []byte(cmp.Or(r.workspaces, workspaceListOutput)), nil
	case slices.Contains(args, "open"):
		return []byte(openPaneOutput), nil
	default:
		return nil, nil
	}
}

func (r *herdrRecorder) recorded() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.calls)
}

func requireHerdrCalls(t *testing.T, recorder *herdrRecorder, want ...[]string) {
	t.Helper()

	got := recorder.recorded()

	if !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Fatalf("calls %q, want %q", got, want)
	}
}

func shortStateDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "hf")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("HERDR_PLUGIN_STATE_DIR", dir)
	t.Setenv("HERDR_CONFIG_PATH", filepath.Join(dir, "missing.toml"))

	return dir
}

func listenAsBrowser(t *testing.T, socket, paneID string) {
	t.Helper()
	listenInTab(t, socket, paneID, "")
}

func listenInTab(t *testing.T, socket, paneID, tabID string) {
	t.Helper()
	listenInTabForLinks(t, socket, paneID, tabID, func(herdr.Request) error { return nil })
}

func listenInTabForLinks(t *testing.T, socket, paneID, tabID string, onOpen herdr.OpenHandler) {
	t.Helper()

	var tabOf herdr.TabResolver

	if tabID != "" {
		tabOf = func(context.Context) (string, error) { return tabID, nil }
	}

	server, err := herdr.Listen(socket, paneID, tabOf, onOpen)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { server.Close() })
}

func runHandOff(args []string, vars map[string]string, glabHost string, recorder *herdrRecorder, runUI func(ui.Config) error) (int, string) {
	env := testEnvironment(vars, glabHost)
	env.runHerdr = recorder.run

	if runUI != nil {
		env.runUI = runUI
	}

	var stderr bytes.Buffer
	code := runMain(args, io.Discard, &stderr, env)

	return code, stderr.String()
}

func TestToggleOpensPaneWhenNothingListens(t *testing.T) {
	shortStateDir(t)
	recorder := &herdrRecorder{}
	vars := map[string]string{herdrBinEnv: "/opt/herdr/bin/herdr"}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com", "toggle"}, vars, "", recorder, nil)

	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	want := []string{"plugin", "pane", "open", "--plugin", "herdr-forge", "--entrypoint", browserPane, "--placement", "tab", "--focus", "--env", "HERDR_FORGE_FOCUS=1"}

	if len(recorder.calls) != 1 || !slices.Equal(recorder.calls[0], want) || recorder.bins[0] != "/opt/herdr/bin/herdr" {
		t.Fatalf("bins %q, calls %q", recorder.bins, recorder.calls)
	}
}

func TestToggleFocusesRunningBrowser(t *testing.T) {
	dir := shortStateDir(t)
	listenAsBrowser(t, herdr.SocketPath(dir), "w1:p2")
	recorder := &herdrRecorder{}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com", "toggle"}, nil, "", recorder, nil)

	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	if len(recorder.calls) != 1 || !slices.Equal(recorder.calls[0], []string{"plugin", "pane", "focus", "w1:p2"}) || recorder.bins[0] != "herdr" {
		t.Fatalf("bins %q, calls %q", recorder.bins, recorder.calls)
	}
}

func TestToggleWithoutHostStillOpensPane(t *testing.T) {
	shortStateDir(t)
	recorder := &herdrRecorder{}

	code, stderr := runHandOff([]string{"toggle"}, nil, "", recorder, nil)

	if code != 0 || len(recorder.calls) != 1 {
		t.Fatalf("exit %d, stderr %q, calls %q", code, stderr, recorder.calls)
	}
}

func TestToggleReportsHerdrFailure(t *testing.T) {
	shortStateDir(t)
	recorder := &herdrRecorder{err: errors.New("herdr plugin pane open: exit status 1: plugin not linked")}

	code, stderr := runHandOff([]string{"toggle"}, nil, "", recorder, nil)

	if code != 1 || !strings.Contains(stderr, "plugin not linked") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestRunServesPingWhileUIRuns(t *testing.T) {
	dir := shortStateDir(t)
	socket := herdr.WorkspaceSocketPath(dir, "w1")
	var pinged herdr.Response

	runUI := func(cfg ui.Config) error {
		resp, err := herdr.Ping(socket)
		pinged = resp

		if len(cfg.Warnings) != 0 {
			return errors.Join(cfg.Warnings...)
		}

		return err
	}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, map[string]string{paneIDEnv: "w1:p2"}, "", &herdrRecorder{}, runUI)

	if code != 0 || pinged != (herdr.Response{PaneID: "w1:p2", TabID: "w1:t3"}) {
		t.Fatalf("exit %d, stderr %q, pinged %+v", code, stderr, pinged)
	}

	if _, err := os.Stat(socket); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("socket must be removed after the UI exits: %v", err)
	}
}

func TestRunSecondInstanceFocusesFirstAndExits(t *testing.T) {
	dir := shortStateDir(t)
	socket := herdr.WorkspaceSocketPath(dir, "w1")
	listenAsBrowser(t, socket, "w1:p2")
	recorder := &herdrRecorder{}
	uiStarted := false
	runUI := func(ui.Config) error {
		uiStarted = true

		return nil
	}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, map[string]string{paneIDEnv: "w1:p4"}, "", recorder, runUI)

	if code != 1 || uiStarted || !strings.Contains(stderr, "already running in pane w1:p2") {
		t.Fatalf("exit %d, ui started %v, stderr %q", code, uiStarted, stderr)
	}

	requireHerdrCalls(t, recorder, []string{"pane", "list"}, []string{"plugin", "pane", "focus", "w1:p2"})

	if resp, err := herdr.Ping(socket); err != nil || resp.PaneID != "w1:p2" {
		t.Fatalf("first instance must keep its socket: %+v, %v", resp, err)
	}
}

func TestRunSecondInstanceStartsUIWhenFocusFails(t *testing.T) {
	dir := shortStateDir(t)
	listenAsBrowser(t, herdr.WorkspaceSocketPath(dir, "w1"), "w1:p2")
	recorder := &herdrRecorder{failures: map[string]error{"plugin pane": errors.New("pane w1:p2 not found")}}
	var cfg ui.Config
	runUI := func(got ui.Config) error {
		cfg = got

		return nil
	}

	code, stderr := runHandOff(nil, map[string]string{paneIDEnv: "w1:p4"}, "gitlab.example.com", recorder, runUI)

	if code != 0 || activeDriver(cfg).Provider == nil || cfg.Links != nil {
		t.Fatalf("exit %d, stderr %q, config %+v", code, stderr, cfg)
	}

	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0].Error(), "pane w1:p2 answers but cannot be focused") {
		t.Fatalf("warnings %v", cfg.Warnings)
	}
}

func TestRunSecondInstanceForwardsStartupLink(t *testing.T) {
	dir := shortStateDir(t)
	var received []herdr.Request
	listenForLinks(t, herdr.WorkspaceSocketPath(dir, "w1"), "w1:p2", func(req herdr.Request) error {
		received = append(received, req)

		return nil
	})
	recorder := &herdrRecorder{}
	vars := map[string]string{paneIDEnv: "w1:p4", herdr.OpenURLEnv: mrURL, herdr.FromPaneEnv: "w1:p1 claude"}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, vars, "", recorder, nil)

	if code != 1 || !strings.Contains(stderr, "already running in pane w1:p2") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	if len(received) != 1 || received[0].URL != mrURL || received[0].FromPane != "w1:p1 claude" {
		t.Fatalf("received %+v", received)
	}

	requireHerdrCalls(t, recorder, []string{"pane", "list"}, []string{"plugin", "pane", "focus", "w1:p2"})
}

func TestRunSecondInstanceOpensRefusedLinkItself(t *testing.T) {
	dir := shortStateDir(t)
	listenForLinks(t, herdr.WorkspaceSocketPath(dir, "w1"), "w1:p2", func(herdr.Request) error { return errors.New("too many links waiting, try again") })
	recorder := &herdrRecorder{}
	var cfg ui.Config
	runUI := func(got ui.Config) error {
		cfg = got

		return nil
	}
	vars := map[string]string{paneIDEnv: "w1:p4", herdr.OpenURLEnv: mrURL}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, vars, "", recorder, runUI)

	if code != 0 || cfg.Link.URL != mrURL {
		t.Fatalf("exit %d, stderr %q, link %+v", code, stderr, cfg.Link)
	}

	requireHerdrCalls(t, recorder, []string{"pane", "list"}, []string{"workspace", "list"}, []string{"pane", "list"}, []string{"tab", "rename", "w1:t5", "GitHub"})

	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0].Error(), "did not take the link") {
		t.Fatalf("warnings %v", cfg.Warnings)
	}
}

func TestRunShowsHandOffFailureAsWarning(t *testing.T) {
	dir := shortStateDir(t)
	blocker := filepath.Join(dir, "file")
	writeFile(t, blocker, "")
	t.Setenv("HERDR_PLUGIN_STATE_DIR", blocker)
	var warnings []error
	runUI := func(cfg ui.Config) error {
		warnings = cfg.Warnings

		return nil
	}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, map[string]string{paneIDEnv: "w1:p2"}, "", &herdrRecorder{}, runUI)

	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	found := slices.ContainsFunc(warnings, func(err error) bool { return strings.HasPrefix(err.Error(), "hand-off: ") })

	if !found {
		t.Fatalf("warnings %v, want a hand-off warning", warnings)
	}
}

const clickContext = `{"invocation_source":"link_click","clicked_url":"` + mrURL + `","focused_pane_id":"w1:p1","focused_pane_agent":"claude","link_handler_id":"gitlab-mr","workspace_id":"w1","workspace_label":"shop"}`

func listenForLinks(t *testing.T, socket, paneID string, onOpen herdr.OpenHandler) {
	t.Helper()
	listenInTabForLinks(t, socket, paneID, "", onOpen)
}

func TestOpenURLSendsLinkToRunningBrowser(t *testing.T) {
	dir := shortStateDir(t)
	var received []herdr.Request
	listenForLinks(t, herdr.WorkspaceSocketPath(dir, "w1"), "w1:p2", func(req herdr.Request) error {
		received = append(received, req)

		return nil
	})
	recorder := &herdrRecorder{}
	vars := map[string]string{clickedURLEnv: mrURL, contextJSONEnv: clickContext}

	code, stderr := runHandOff([]string{"open-url"}, vars, "", recorder, nil)

	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	want := herdr.Request{Op: herdr.OpOpen, URL: mrURL, FromPane: "w1:p1 claude"}

	if len(received) != 1 || received[0] != want {
		t.Fatalf("received %+v, want %+v", received, want)
	}

	if len(recorder.calls) != 1 || !slices.Equal(recorder.calls[0], []string{"plugin", "pane", "focus", "w1:p2"}) {
		t.Fatalf("calls %q", recorder.calls)
	}
}

func TestOpenURLColdStartOpensPaneWithLinkEnv(t *testing.T) {
	shortStateDir(t)
	recorder := &herdrRecorder{}
	vars := map[string]string{clickedURLEnv: mrURL, contextJSONEnv: clickContext}

	code, stderr := runHandOff([]string{"open-url"}, vars, "", recorder, nil)

	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	want := []string{
		"plugin", "pane", "open", "--plugin", "herdr-forge", "--entrypoint", browserPane, "--placement", "tab", "--workspace", "w1", "--focus",
		"--env", "HERDR_FORGE_FOCUS=1", "--env", "HERDR_FORGE_OPEN_URL=" + mrURL, "--env", "HERDR_FORGE_FROM_PANE=w1:p1 claude",
	}

	if len(recorder.calls) != 1 || !slices.Equal(recorder.calls[0], want) {
		t.Fatalf("calls %q", recorder.calls)
	}
}

func TestOpenURLFromArgWithoutContext(t *testing.T) {
	shortStateDir(t)
	recorder := &herdrRecorder{}

	code, stderr := runHandOff([]string{"open-url", mrURL}, nil, "", recorder, nil)

	if code != 0 || len(recorder.calls) != 1 {
		t.Fatalf("exit %d, stderr %q, calls %q", code, stderr, recorder.calls)
	}

	if slices.ContainsFunc(recorder.calls[0], func(arg string) bool { return strings.HasPrefix(arg, "HERDR_FORGE_FROM_PANE=") }) {
		t.Fatalf("no source pane expected: %q", recorder.calls[0])
	}
}

func TestOpenURLIgnoresMalformedContext(t *testing.T) {
	dir := shortStateDir(t)
	var received []herdr.Request
	listenForLinks(t, herdr.SocketPath(dir), "w1:p2", func(req herdr.Request) error {
		received = append(received, req)

		return nil
	})
	vars := map[string]string{clickedURLEnv: mrURL, contextJSONEnv: "{not json"}

	code, stderr := runHandOff([]string{"open-url"}, vars, "", &herdrRecorder{}, nil)

	if code != 0 || len(received) != 1 || received[0].FromPane != "" || received[0].URL != mrURL {
		t.Fatalf("exit %d, stderr %q, received %+v", code, stderr, received)
	}
}

func TestOpenURLReportsRefusedLink(t *testing.T) {
	dir := shortStateDir(t)
	listenForLinks(t, herdr.SocketPath(dir), "w1:p2", func(herdr.Request) error {
		return errors.New("too many links waiting")
	})
	recorder := &herdrRecorder{}

	code, stderr := runHandOff([]string{"open-url", mrURL}, nil, "", recorder, nil)

	if code != 1 || !strings.Contains(stderr, "too many links waiting") || len(recorder.calls) != 0 {
		t.Fatalf("exit %d, stderr %q, calls %q", code, stderr, recorder.calls)
	}
}

func TestOpenURLMalformedURLDoesNotCallHerdr(t *testing.T) {
	shortStateDir(t)
	recorder := &herdrRecorder{}

	code, stderr := runHandOff([]string{"open-url", "https://%zz/x"}, nil, "", recorder, nil)

	if code != 2 || !strings.Contains(stderr, "needs an http(s) URL") || len(recorder.calls) != 0 {
		t.Fatalf("exit %d, stderr %q, calls %q", code, stderr, recorder.calls)
	}
}

func TestRunPassesStartupLinkToUI(t *testing.T) {
	shortStateDir(t)
	var link ui.LinkRequest
	runUI := func(cfg ui.Config) error {
		link = cfg.Link

		return nil
	}
	vars := map[string]string{herdr.OpenURLEnv: mrURL, herdr.FromPaneEnv: "w1:p1 claude"}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, vars, "", &herdrRecorder{}, runUI)

	if code != 0 || link != (ui.LinkRequest{URL: mrURL, FromPane: "w1:p1 claude"}) {
		t.Fatalf("exit %d, stderr %q, link %+v", code, stderr, link)
	}
}

func TestRunForwardsOpenRequestsToUI(t *testing.T) {
	dir := shortStateDir(t)
	socket := herdr.WorkspaceSocketPath(dir, "w1")
	var link ui.LinkRequest
	runUI := func(cfg ui.Config) error {
		resp, err := herdr.Send(socket, herdr.Request{Op: herdr.OpOpen, URL: mrURL, FromPane: "w1:p1"})

		if err != nil {
			return err
		}

		if resp.PaneID != "w1:p2" {
			return errors.New("open answered pane " + resp.PaneID)
		}

		link = <-cfg.Links

		return nil
	}

	code, stderr := runHandOff(nil, map[string]string{paneIDEnv: "w1:p2"}, "gitlab.example.com", &herdrRecorder{}, runUI)

	if code != 0 || link != (ui.LinkRequest{URL: mrURL, FromPane: "w1:p1"}) {
		t.Fatalf("exit %d, stderr %q, link %+v", code, stderr, link)
	}
}

func TestRunOutsideHerdrHasNoLinkChannel(t *testing.T) {
	shortStateDir(t)
	recorder := &uiRecorder{}

	code, stderr := runWithRecorder(t, []string{"--host", "gitlab.example.com"}, "", recorder)

	if code != 0 || len(recorder.configs) != 1 || recorder.configs[0].Links != nil {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestQueueLinkRejectsWhenFull(t *testing.T) {
	links := make(chan ui.LinkRequest, 1)
	queue := queueLink(links)

	if err := queue(herdr.Request{Op: herdr.OpOpen, URL: mrURL}); err != nil {
		t.Fatalf("first link: %v", err)
	}

	if err := queue(herdr.Request{Op: herdr.OpOpen, URL: mrURL}); err == nil {
		t.Fatal("second link must be rejected while the queue is full")
	}
}

func TestToggleFocusesRunningBrowserTab(t *testing.T) {
	dir := shortStateDir(t)
	listenInTab(t, herdr.SocketPath(dir), "w1:p2", "w1:t3")
	recorder := &herdrRecorder{}

	code, stderr := runHandOff([]string{"toggle"}, nil, "", recorder, nil)

	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	requireHerdrCalls(t, recorder, []string{"plugin", "pane", "focus", "w1:p2"}, []string{"tab", "focus", "w1:t3"})
}

func TestOpenURLFocusesRunningBrowserTab(t *testing.T) {
	dir := shortStateDir(t)
	listenInTab(t, herdr.SocketPath(dir), "w1:p2", "w1:t3")
	recorder := &herdrRecorder{}

	code, stderr := runHandOff([]string{"open-url", mrURL}, nil, "", recorder, nil)

	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	requireHerdrCalls(t, recorder, []string{"plugin", "pane", "focus", "w1:p2"}, []string{"tab", "focus", "w1:t3"})
}

func TestRunSetsUpOwnTab(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want [][]string
	}{
		{
			name: "rename only without a focus request",
			vars: map[string]string{paneIDEnv: "w2:p5"},
			want: [][]string{{"pane", "list"}, {"workspace", "list"}, {"pane", "list"}, {"tab", "rename", "w2:t4", "GitHub"}},
		},
		{
			name: "rename and focus when the caller asks",
			vars: map[string]string{paneIDEnv: "w2:p5", herdr.FocusEnv: "1"},
			want: [][]string{{"pane", "list"}, {"workspace", "list"}, {"pane", "list"}, {"tab", "rename", "w2:t4", "GitHub"}, {"tab", "focus", "w2:t4"}},
		},
		{
			name: "pane list wins over a stale HERDR_TAB_ID",
			vars: map[string]string{paneIDEnv: "w2:p5", tabIDEnv: "w2:t1", herdr.FocusEnv: "1"},
			want: [][]string{{"pane", "list"}, {"workspace", "list"}, {"pane", "list"}, {"tab", "rename", "w2:t4", "GitHub"}, {"tab", "focus", "w2:t4"}},
		},
		{
			name: "outside herdr nothing is called",
			vars: map[string]string{herdr.FocusEnv: "1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shortStateDir(t)
			recorder := &herdrRecorder{}
			var warnings []error
			runUI := func(cfg ui.Config) error {
				warnings = cfg.Warnings

				return nil
			}

			code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, tt.vars, "", recorder, runUI)

			if code != 0 || len(warnings) != 0 {
				t.Fatalf("exit %d, stderr %q, warnings %v", code, stderr, warnings)
			}

			requireHerdrCalls(t, recorder, tt.want...)
		})
	}
}

func TestRunTabFailuresOnlyWarn(t *testing.T) {
	tests := []struct {
		name     string
		vars     map[string]string
		failures map[string]error
		want     []string
	}{
		{
			name:     "rename and focus fail",
			vars:     map[string]string{paneIDEnv: "w2:p5", herdr.FocusEnv: "1"},
			failures: map[string]error{"tab rename": errors.New("rename refused"), "tab focus": errors.New("focus refused")},
			want:     []string{"tab: rename refused\nfocus refused"},
		},
		{
			name: "own pane missing from the pane list",
			vars: map[string]string{paneIDEnv: "w9:p1", herdr.FocusEnv: "1"},
			want: []string{"tab: pane w9:p1 not found", "workspace: pane w9:p1 not found"},
		},
		{
			name:     "pane list fails and no HERDR_TAB_ID",
			vars:     map[string]string{paneIDEnv: "w2:p5"},
			failures: map[string]error{"pane list": errors.New("server not running")},
			want:     []string{"tab: server not running", "workspace: server not running"},
		},
		{
			name:     "workspace list fails",
			vars:     map[string]string{paneIDEnv: "w2:p5"},
			failures: map[string]error{"workspace list": errors.New("server busy")},
			want:     []string{"workspace: server busy"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shortStateDir(t)
			recorder := &herdrRecorder{failures: tt.failures}
			var cfg ui.Config
			started := false
			runUI := func(got ui.Config) error {
				cfg = got
				started = true

				return nil
			}

			code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, tt.vars, "", recorder, runUI)

			if code != 0 || !started || activeDriver(cfg).Provider == nil || len(cfg.Warnings) != len(tt.want) {
				t.Fatalf("exit %d, stderr %q, started %v, warnings %v", code, stderr, started, cfg.Warnings)
			}

			for i, want := range tt.want {
				if !strings.Contains(cfg.Warnings[i].Error(), want) {
					t.Fatalf("warning %q, want %q", cfg.Warnings[i], want)
				}
			}
		})
	}
}

func TestRunSecondInstanceFocusesLiveTabWhenAsked(t *testing.T) {
	dir := shortStateDir(t)
	listenInTab(t, herdr.WorkspaceSocketPath(dir, "w1"), "w1:p2", "w1:t3")
	recorder := &herdrRecorder{}
	vars := map[string]string{paneIDEnv: "w1:p4", herdr.FocusEnv: "1"}

	code, stderr := runHandOff([]string{"--host", "gitlab.example.com"}, vars, "", recorder, nil)

	if code != 1 || !strings.Contains(stderr, "already running in pane w1:p2") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	requireHerdrCalls(t, recorder, []string{"pane", "list"}, []string{"plugin", "pane", "focus", "w1:p2"}, []string{"tab", "focus", "w1:t3"})
}
