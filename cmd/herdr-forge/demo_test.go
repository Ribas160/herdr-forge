package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-forge/internal/config"
	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/theme"
	"github.com/Ribas160/herdr-forge/internal/ui"
)

func TestParseOptionsDemo(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		want     options
		wantText string
	}{
		{name: "demo", args: []string{"--demo"}, want: options{command: commandRun, demo: true}},
		{name: "demo on github", args: []string{"--demo", "--driver", "github", "run"}, want: options{command: commandRun, demo: true, driver: "github"}},
		{name: "demo with toggle", args: []string{"--demo", "toggle"}, wantText: "--demo works only with run"},
		{name: "demo with open-url", args: []string{"--demo", "open-url", mrURL}, wantText: "--demo works only with run"},
		{name: "demo with host", args: []string{"--demo", "--host", "gitlab.example.com"}, wantText: "--demo takes no --host"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseOptions(tt.args, testEnvironment(nil, ""))

			if tt.wantText != "" {
				var usageErr usageError

				if !errors.As(err, &usageErr) || !strings.Contains(err.Error(), tt.wantText) {
					t.Fatalf("got %v, want usage error %q", err, tt.wantText)
				}

				return
			}

			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

// forbidCommands puts gh, glab, herdr and the openers first on PATH; each one leaves a mark when run.
func forbidCommands(t *testing.T) func() {
	t.Helper()

	if runtime.GOOS == "windows" {
		return func() {}
	}

	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")

	for _, name := range []string{"gh", "glab", "herdr", "open", "xdg-open", "rundll32", "git"} {
		writeExecutable(t, filepath.Join(dir, name), "#!/bin/sh\necho \"$0 $*\" >> '"+marker+"'\n")
	}

	t.Setenv("PATH", dir)

	return func() {
		if ran, err := os.ReadFile(marker); err == nil {
			t.Errorf("demo mode ran commands:\n%s", ran)
		}
	}
}

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
}

func strictEnvironment(t *testing.T, recorder *uiRecorder) environment {
	vars := map[string]string{paneIDEnv: "p1", workspaceIDEnv: "w1", "TERM_PROGRAM": "herdr"}

	return environment{
		getenv: func(key string) string { return vars[key] },
		glabHost: func() (string, error) {
			t.Error("demo mode asked glab for its host")

			return "", errors.New("glab not expected")
		},
		runUI: recorder.run,
		runHerdr: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			t.Errorf("demo mode ran herdr %v", args)

			return nil, errors.New("herdr not expected")
		},
	}
}

func TestDemoStartsOnGitLabWithSampleData(t *testing.T) {
	checkCommands := forbidCommands(t)
	recorder := &uiRecorder{}

	var stderr bytes.Buffer
	code := runMain([]string{"--demo"}, io.Discard, &stderr, strictEnvironment(t, recorder))

	if code != 0 || len(recorder.configs) != 1 {
		t.Fatalf("exit %d, configs %d, stderr %q", code, len(recorder.configs), stderr.String())
	}

	cfg := recorder.configs[0]
	requireDemoConfig(t, cfg)

	for _, driver := range cfg.Drivers {
		exerciseProvider(t, driver.Provider)
	}

	checkCommands()
}

func requireDemoConfig(t *testing.T, cfg ui.Config) {
	t.Helper()

	var ids []string

	for _, driver := range cfg.Drivers {
		ids = append(ids, driver.ID)

		if driver.Provider == nil || driver.Host == "" || driver.Saver != nil || driver.SetupErr != nil {
			t.Errorf("driver %+v, want a provider and host, no saver", driver)
		}
	}

	if !reflect.DeepEqual(ids, config.Drivers) || cfg.Active != config.DriverGitLab {
		t.Errorf("drivers %v active %q, want %v active gitlab", ids, cfg.Active, config.Drivers)
	}

	if cfg.OnSwitch != nil || cfg.Links != nil || cfg.SetupErr != nil || len(cfg.Warnings) > 0 {
		t.Errorf("config %+v, want no switch hook, links, setup error or warnings", cfg)
	}

	if !reflect.DeepEqual(cfg.Palette, theme.Mocha()) || cfg.Images.Mode != ui.ImagesHalfBlocks || cfg.Images.Herdr {
		t.Errorf("palette or images %+v, want mocha and half blocks", cfg.Images)
	}

	if err := cfg.OpenURL("https://gitlab.example.com/acme/shop/-/merge_requests/479"); !errors.Is(err, errDemoOpensNothing) {
		t.Errorf("OpenURL: %v", err)
	}

	if err := cfg.Images.OpenFile(filepath.Join(cfg.Images.Dir, "a.png")); !errors.Is(err, errDemoOpensNothing) {
		t.Errorf("OpenFile: %v", err)
	}

	if _, err := os.Stat(cfg.Images.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("temp dir %s left behind: %v", cfg.Images.Dir, err)
	}
}

func exerciseProvider(t *testing.T, provider forge.Provider) {
	t.Helper()

	ctx := context.Background()
	me, err := provider.Me(ctx)

	if err != nil {
		t.Fatal(err)
	}

	for _, tab := range []filter.Tab{filter.TabAssigned, filter.TabReview, filter.TabAuthored} {
		f := filter.Default(tab, me.Username)
		f.States = filter.AllStates()
		q, _ := f.Query(me.Username)
		page, err := provider.List(ctx, q)

		if err != nil || len(page.Items) == 0 {
			t.Errorf("%s list: %d items, %v", tab, len(page.Items), err)
		}

		for _, item := range page.Items {
			detail, err := provider.Detail(ctx, item.Ref)

			if err != nil {
				t.Errorf("%v: %v", item.Ref, err)
			}

			provider.ListURL(q)
			provider.ImageSource(detail.Ref, "/uploads/0123456789abcdef/a.png")

			if changes, err := provider.Changes(ctx, item.Ref); err == nil && len(changes.Files) > 0 {
				provider.LineURL(changes.Files[0], 0, 0)
			}
		}
	}

	if _, err := provider.SearchRepos(ctx, "shop"); err != nil {
		t.Error(err)
	}

	if _, err := provider.SearchUsers(ctx, "bo"); err != nil {
		t.Error(err)
	}
}

func TestDemoRunsTheRealUIWithoutCommands(t *testing.T) {
	checkCommands := forbidCommands(t)
	model := ui.New(demoConfig("", t.TempDir(), time.Now()))
	tm := teatest.NewTestModel(t, model, teatest.WithInitialTermSize(140, 40))
	waitFor := func(text string) {
		t.Helper()
		teatest.WaitFor(t, tm.Output(), func(out []byte) bool { return bytes.Contains(out, []byte(text)) },
			teatest.WithDuration(5*time.Second))
	}

	waitFor("refresh cart totals")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	waitFor("Can't merge")
	tm.Send(tea.KeyPressMsg{Code: '4', Text: "4"})
	waitFor("FILES 5")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
	tm.Send(tea.KeyPressMsg{Code: 'd', Text: "d"})
	waitFor("share wishlists by link")
	tm.Send(tea.KeyPressMsg{Code: 'q', Text: "q"})
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	checkCommands()
}
