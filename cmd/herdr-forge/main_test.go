package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/gitlab"
	"github.com/Ribas160/herdr-forge/internal/ui"
)

const mrURL = "https://gitlab.example.com/group/repo/-/merge_requests/7"

func testEnvironment(vars map[string]string, glabHost string) environment {
	return environment{
		getenv:   func(key string) string { return vars[key] },
		glabHost: func() (string, error) { return glabHost, nil },
		runUI:    func(ui.Config) error { return errors.New("runUI not expected") },
		runHerdr: func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("herdr not expected") },
	}
}

func activeDriver(cfg ui.Config) ui.Driver {
	for _, driver := range cfg.Drivers {
		if driver.ID == cfg.Active {
			return driver
		}
	}

	return ui.Driver{}
}

func TestParseOptions(t *testing.T) {
	tests := []struct {
		name string
		args []string
		vars map[string]string
		want options
	}{
		{
			name: "default command is run",
			args: []string{"--host", "gitlab.example.com"},
			want: options{host: "gitlab.example.com", command: commandRun},
		},
		{
			name: "explicit run",
			args: []string{"--host", "gitlab.example.com", "run"},
			want: options{host: "gitlab.example.com", command: commandRun},
		},
		{
			name: "toggle",
			args: []string{"--host=gitlab.example.com", "toggle"},
			want: options{host: "gitlab.example.com", command: commandToggle},
		},
		{
			name: "open-url from env only",
			args: []string{"--host", "gitlab.example.com", "open-url"},
			vars: map[string]string{clickedURLEnv: mrURL},
			want: options{host: "gitlab.example.com", command: commandOpenURL, url: mrURL},
		},
		{
			name: "open-url from arg only",
			args: []string{"--host", "gitlab.example.com", "open-url", mrURL},
			want: options{host: "gitlab.example.com", command: commandOpenURL, url: mrURL},
		},
		{
			name: "open-url prefers env over arg",
			args: []string{"--host", "gitlab.example.com", "open-url", "https://other/-/merge_requests/1"},
			vars: map[string]string{clickedURLEnv: mrURL},
			want: options{host: "gitlab.example.com", command: commandOpenURL, url: mrURL},
		},
		{
			name: "no host flag leaves resolution to run",
			args: []string{"run"},
			want: options{command: commandRun},
		},
		{
			name: "blank host flag",
			args: []string{"--host", " ", "toggle"},
			want: options{command: commandToggle},
		},
		{
			name: "open-url without host",
			args: []string{"open-url", "http://gitlab.example.com/acme/shop/-/merge_requests/7"},
			want: options{command: commandOpenURL, url: "http://gitlab.example.com/acme/shop/-/merge_requests/7"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseOptions(tt.args, testEnvironment(tt.vars, ""))

			if err != nil {
				t.Fatalf("parseOptions: %v", err)
			}

			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseOptionsNeverAsksGlab(t *testing.T) {
	env := testEnvironment(map[string]string{clickedURLEnv: mrURL}, "")
	env.glabHost = func() (string, error) {
		t.Fatal("glab must not be asked while parsing options")

		return "", nil
	}

	for _, args := range [][]string{nil, {"toggle"}, {"open-url"}} {
		if _, err := parseOptions(args, env); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
	}
}

const (
	glabMissingText = "glab not found: herdr-forge talks to GitLab through the glab CLI. Install it from any shell pane (brew install glab), then reopen this tab"
	noHostText      = "no GitLab host: pass --host HOST, set host under [gitlab] in the plugin's config.toml, or set glab's default host with glab config set host HOST --global"
)

func TestHostSetupError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantText string
	}{
		{name: "glab missing", err: &exec.Error{Name: "glab", Err: exec.ErrNotFound}, wantText: glabMissingText},
		{name: "glab has no host", err: errors.New("exit status 1"), wantText: noHostText},
		{name: "empty answer", wantText: noHostText},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hostSetupError(gitlab.Terms(), tt.err); got.Error() != tt.wantText {
				t.Fatalf("got %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestParseOptionsUsageErrors(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		glabHost string
		wantText string
	}{
		{name: "unknown command", args: []string{"--host", "h", "frobnicate"}, wantText: `unknown command "frobnicate"`},
		{name: "open-url without url", args: []string{"--host", "h", "open-url"}, wantText: "open-url needs a URL"},
		{name: "open-url with two urls", args: []string{"--host", "h", "open-url", "a", "b"}, wantText: "at most one URL"},
		{name: "toggle with argument", args: []string{"--host", "h", "toggle", "x"}, wantText: "toggle takes no arguments"},
		{name: "run with argument", args: []string{"--host", "h", "run", "x"}, wantText: "run takes no arguments"},
		{name: "open-url with malformed url", args: []string{"open-url", "https://%zz"}, wantText: "needs an http(s) URL"},
		{name: "open-url without scheme", args: []string{"open-url", "gitlab.example.com/acme/shop/-/merge_requests/1"}, wantText: "needs an http(s) URL"},
		{name: "open-url with other scheme", args: []string{"open-url", "ftp://gitlab.example.com/x"}, wantText: "needs an http(s) URL"},
		{name: "host without value", args: []string{"--host"}, wantText: "flag needs an argument"},
		{name: "unknown flag", args: []string{"--port", "1"}, wantText: "flag provided but not defined"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseOptions(tt.args, testEnvironment(nil, tt.glabHost))

			var usageErr usageError

			if !errors.As(err, &usageErr) {
				t.Fatalf("got %v, want usage error", err)
			}

			if !strings.Contains(err.Error(), tt.wantText) {
				t.Fatalf("error %q does not contain %q", err, tt.wantText)
			}
		})
	}
}

func TestParseOptionsHelp(t *testing.T) {
	_, err := parseOptions([]string{"--help"}, testEnvironment(nil, ""))

	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("got %v, want flag.ErrHelp", err)
	}
}

func TestRunMainExitCodes(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantText string
	}{
		{name: "unknown command prints usage", args: []string{"--host", "h", "nope"}, wantCode: 2, wantText: "usage: herdr-forge"},
		{name: "open-url without url prints usage", args: []string{"--host", "h", "open-url"}, wantCode: 2, wantText: "usage: herdr-forge"},
		{name: "help", args: []string{"-h"}, wantCode: 0, wantText: "usage: herdr-forge"},
		{name: "open-url with malformed url prints usage", args: []string{"open-url", "not a url"}, wantCode: 2, wantText: "usage: herdr-forge"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			code := runMain(tt.args, io.Discard, &stderr, testEnvironment(nil, ""))

			if code != tt.wantCode {
				t.Fatalf("exit code %d, want %d", code, tt.wantCode)
			}

			if !strings.Contains(stderr.String(), tt.wantText) {
				t.Fatalf("stderr %q does not contain %q", stderr.String(), tt.wantText)
			}
		})
	}
}

func TestRunMainPrintsVersion(t *testing.T) {
	previous := version
	version = "1.2.3"
	t.Cleanup(func() { version = previous })

	var stdout, stderr bytes.Buffer
	code := runMain([]string{"--version"}, &stdout, &stderr, testEnvironment(nil, ""))

	if code != 0 || stdout.String() != "herdr-forge 1.2.3\n" || stderr.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout.String(), stderr.String(), "herdr-forge 1.2.3\n")
	}
}

type uiRecorder struct {
	configs []ui.Config
	err     error
}

func (r *uiRecorder) run(cfg ui.Config) error {
	r.configs = append(r.configs, cfg)

	return r.err
}

func isolateConfig(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("HERDR_CONFIG_PATH", filepath.Join(dir, "missing.toml"))
	t.Setenv("HERDR_PLUGIN_STATE_DIR", dir)

	return dir
}

func runWithRecorder(t *testing.T, args []string, glabHost string, recorder *uiRecorder) (int, string) {
	t.Helper()

	env := testEnvironment(nil, glabHost)
	env.runUI = recorder.run

	var stderr bytes.Buffer
	code := runMain(args, io.Discard, &stderr, env)

	return code, stderr.String()
}

func TestRunStartsUIWithProvider(t *testing.T) {
	isolateConfig(t)
	recorder := &uiRecorder{}

	code, stderr := runWithRecorder(t, []string{"--host", "gitlab.example.com"}, "", recorder)

	if code != 0 || len(recorder.configs) != 1 {
		t.Fatalf("exit %d, configs %d, stderr %q", code, len(recorder.configs), stderr)
	}

	cfg := recorder.configs[0]

	active := activeDriver(cfg)

	if active.Provider == nil || active.Host != "gitlab.example.com" || active.SetupErr != nil || active.Saver == nil || cfg.SetupErr != nil || cfg.Now == nil || cfg.OpenURL == nil {
		t.Fatalf("config %+v", cfg)
	}

	if len(cfg.Warnings) != 0 || active.State.ActiveTab != filter.TabAssigned || cfg.OnSwitch == nil {
		t.Fatalf("warnings %v, state %+v", cfg.Warnings, active.State)
	}
}

func TestRunLoadsSavedState(t *testing.T) {
	dir := isolateConfig(t)
	writeFile(t, filepath.Join(dir, "state.json"), `{"active_tab":"review","filters":[{"tab":"custom","states":["merged"],"repos":["acme/shop"],"author":"bob"}]}`)
	recorder := &uiRecorder{}

	code, stderr := runWithRecorder(t, []string{"--driver", "gitlab", "--host", "gitlab.example.com"}, "", recorder)

	if code != 0 || len(recorder.configs) != 1 {
		t.Fatalf("exit %d, configs %d, stderr %q", code, len(recorder.configs), stderr)
	}

	cfg := recorder.configs[0]
	state := activeDriver(cfg).State
	custom := state.Filter(filter.TabCustom, "alice")

	if len(cfg.Warnings) != 0 || state.ActiveTab != filter.TabReview {
		t.Fatalf("warnings %v, state %+v", cfg.Warnings, state)
	}

	if custom.Author != "bob" || !slices.Equal(custom.Repos, []string{"acme/shop"}) || !slices.Equal(custom.States, []forge.State{forge.StateMerged}) {
		t.Fatalf("custom filter %+v", custom)
	}
}

func TestRunWithoutHostShowsSetupErrorInUI(t *testing.T) {
	tests := []struct {
		name     string
		glabErr  error
		wantText string
	}{
		{name: "glab has no host", wantText: "glab config set host"},
		{name: "glab missing", glabErr: &exec.Error{Name: "glab", Err: exec.ErrNotFound}, wantText: "glab not found"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateConfig(t)
			recorder := &uiRecorder{}
			env := testEnvironment(nil, "")
			env.glabHost = func() (string, error) { return "", tt.glabErr }
			env.runUI = recorder.run

			var stderr bytes.Buffer
			code := runMain([]string{"--driver", "gitlab"}, io.Discard, &stderr, env)

			if code != 0 || len(recorder.configs) != 1 {
				t.Fatalf("exit %d, configs %d, stderr %q", code, len(recorder.configs), stderr.String())
			}

			cfg := recorder.configs[0]

			if active := activeDriver(cfg); active.Provider != nil || active.SetupErr == nil || !strings.Contains(active.SetupErr.Error(), tt.wantText) {
				t.Fatalf("config %+v", cfg)
			}
		})
	}
}

func TestRunReportsUIFailure(t *testing.T) {
	isolateConfig(t)
	recorder := &uiRecorder{err: errors.New("no tty")}

	code, stderr := runWithRecorder(t, []string{"--host", "gitlab.example.com", "run"}, "", recorder)

	if code != 1 || !strings.Contains(stderr, "no tty") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestRunPassesLoadWarnings(t *testing.T) {
	dir := isolateConfig(t)
	themePath := filepath.Join(dir, "config.toml")
	t.Setenv("HERDR_CONFIG_PATH", themePath)
	writeFile(t, themePath, "[theme\n")
	writeFile(t, filepath.Join(dir, "state.json"), "{not json")
	recorder := &uiRecorder{}

	code, stderr := runWithRecorder(t, []string{"--host", "gitlab.example.com"}, "", recorder)

	if code != 0 || len(recorder.configs) != 1 {
		t.Fatalf("exit %d, configs %d, stderr %q", code, len(recorder.configs), stderr)
	}

	cfg := recorder.configs[0]

	if len(cfg.Warnings) != 2 {
		t.Fatalf("warnings %v, want theme and state", cfg.Warnings)
	}

	if !strings.HasPrefix(cfg.Warnings[0].Error(), "theme: ") || !strings.HasPrefix(cfg.Warnings[1].Error(), "state: ") {
		t.Fatalf("warnings %v", cfg.Warnings)
	}

	if active := activeDriver(cfg); active.Saver == nil || active.State.ActiveTab != filter.TabAssigned {
		t.Fatalf("corrupt state must fall back to defaults with a saver: %+v", cfg)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestImageConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HERDR_PLUGIN_STATE_DIR", dir)

	tests := []struct {
		name      string
		term      string
		wantHerdr bool
	}{
		{name: "herdr pane", term: "herdr", wantHerdr: true},
		{name: "other terminal", term: "iTerm.app"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := environment{getenv: func(key string) string {
				if key == "TERM_PROGRAM" {
					return tt.term
				}

				return ""
			}}
			got := imageConfig("halfblocks", env)

			if got.Mode != "halfblocks" || got.Herdr != tt.wantHerdr || got.Dir != filepath.Join(dir, "images") || got.OpenFile == nil {
				t.Errorf("imageConfig() = %+v", got)
			}
		})
	}
}
