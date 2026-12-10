package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/config"
	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/herdr"
	"github.com/Ribas160/herdr-forge/internal/store"
	"github.com/Ribas160/herdr-forge/internal/ui"
)

func pluginConfigDir(t *testing.T, content string) string {
	t.Helper()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, config.FileName), content)

	return dir
}

func runAndCapture(t *testing.T, args []string, vars map[string]string, recorder *herdrRecorder, inUI func(ui.Config)) ui.Config {
	t.Helper()

	var cfg ui.Config
	runUI := func(got ui.Config) error {
		cfg = got

		if inUI != nil {
			inUI(got)
		}

		return nil
	}

	if code, stderr := runHandOff(args, vars, "gitlab.glab.example.com", recorder, runUI); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}

	return cfg
}

func driverByID(cfg ui.Config, id string) ui.Driver {
	for _, driver := range cfg.Drivers {
		if driver.ID == id {
			return driver
		}
	}

	return ui.Driver{}
}

func TestRunOffersBothDriversInSwitchOrder(t *testing.T) {
	shortStateDir(t)

	cfg := runAndCapture(t, nil, nil, &herdrRecorder{}, nil)

	if cfg.Active != "github" || len(cfg.Drivers) != 2 || cfg.Drivers[0].ID != "github" || cfg.Drivers[1].ID != "gitlab" {
		t.Fatalf("active %q, drivers %+v", cfg.Active, cfg.Drivers)
	}

	github, gitlab := cfg.Drivers[0], cfg.Drivers[1]

	if github.Host != "github.com" || github.Provider == nil || github.Terms.Tool != "gh" {
		t.Fatalf("github driver %+v", github)
	}

	if gitlab.Host != "gitlab.glab.example.com" || gitlab.Provider == nil || gitlab.Terms.Tool != "glab" {
		t.Fatalf("gitlab driver %+v", gitlab)
	}
}

func TestRunReadsPluginConfig(t *testing.T) {
	shortStateDir(t)
	recorder := &herdrRecorder{}
	vars := map[string]string{
		paneIDEnv:                 "w2:p5",
		"HERDR_PLUGIN_CONFIG_DIR": pluginConfigDir(t, "driver = \"gitlab\"\n\n[github]\nhost = \"github.example.com\"\n\n[gitlab]\nhost = \"gitlab.example.com\"\n"),
	}

	cfg := runAndCapture(t, nil, vars, recorder, nil)

	if cfg.Active != "gitlab" || cfg.SetupErr != nil || len(cfg.Warnings) != 0 {
		t.Fatalf("active %q, setup %v, warnings %v", cfg.Active, cfg.SetupErr, cfg.Warnings)
	}

	if driverByID(cfg, "gitlab").Host != "gitlab.example.com" || driverByID(cfg, "github").Host != "github.example.com" {
		t.Fatalf("hosts %+v", cfg.Drivers)
	}

	requireHerdrCalls(t, recorder, []string{"pane", "list"}, []string{"workspace", "list"}, []string{"pane", "list"}, []string{"tab", "rename", "w2:t4", "GitLab"})
}

func TestRunHostFlagGoesToTheActiveDriver(t *testing.T) {
	shortStateDir(t)
	vars := map[string]string{"HERDR_PLUGIN_CONFIG_DIR": pluginConfigDir(t, "driver = \"gitlab\"\n[gitlab]\nhost = \"gitlab.example.com\"\n")}

	cfg := runAndCapture(t, []string{"--host", "gitlab.flag.example.com"}, vars, &herdrRecorder{}, nil)

	if driverByID(cfg, "gitlab").Host != "gitlab.flag.example.com" || driverByID(cfg, "github").Host != "github.com" {
		t.Fatalf("hosts %+v", cfg.Drivers)
	}
}

func TestRunConfigProblems(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantSetup   string
		wantWarning string
	}{
		{name: "unknown driver", content: `driver = "gitea"`, wantSetup: `unknown driver "gitea", use github or gitlab`},
		{name: "invalid toml", content: `driver = `, wantSetup: "parse "},
		{name: "unknown key", content: "driver = \"gitlab\"\ntoken = \"x\"\n", wantWarning: "config: config.toml: unknown key token"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shortStateDir(t)
			vars := map[string]string{"HERDR_PLUGIN_CONFIG_DIR": pluginConfigDir(t, tt.content)}

			cfg := runAndCapture(t, nil, vars, &herdrRecorder{}, nil)

			if tt.wantSetup != "" && (cfg.SetupErr == nil || !strings.Contains(cfg.SetupErr.Error(), tt.wantSetup)) {
				t.Fatalf("setup error %v, want %q", cfg.SetupErr, tt.wantSetup)
			}

			if tt.wantWarning != "" && (len(cfg.Warnings) != 1 || cfg.Warnings[0].Error() != tt.wantWarning || cfg.SetupErr != nil) {
				t.Fatalf("warnings %v, setup %v; want %q", cfg.Warnings, cfg.SetupErr, tt.wantWarning)
			}

			if len(cfg.Drivers) != 2 || cfg.Active == "" {
				t.Fatalf("drivers %+v, active %q", cfg.Drivers, cfg.Active)
			}
		})
	}
}

func TestRunDriverPrecedence(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		config     string
		remembered string
		want       string
	}{
		{name: "default", want: "github"},
		{name: "config", config: `driver = "gitlab"`, want: "gitlab"},
		{name: "remembered beats config", config: `driver = "gitlab"`, remembered: "github", want: "github"},
		{name: "flag beats remembered", args: []string{"--driver", "gitlab"}, remembered: "github", want: "gitlab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shortStateDir(t)
			vars := map[string]string{"HERDR_PLUGIN_CONFIG_DIR": pluginConfigDir(t, tt.config)}

			if tt.remembered != "" {
				remember(t, tt.remembered)
			}

			if cfg := runAndCapture(t, tt.args, vars, &herdrRecorder{}, nil); cfg.Active != tt.want {
				t.Fatalf("active %q, want %q", cfg.Active, tt.want)
			}
		})
	}
}

func remember(t *testing.T, driver string) {
	t.Helper()

	legacy, err := store.OpenWorkspace("")

	if err != nil {
		t.Fatal(err)
	}

	if err := legacy.Remember(driver); err != nil {
		t.Fatal(err)
	}
}

func TestRunUnknownDriverFlagIsAUsageError(t *testing.T) {
	_, err := parseOptions([]string{"--driver", "gitea"}, testEnvironment(nil, ""))

	var usageErr usageError

	if !errors.As(err, &usageErr) || !strings.Contains(err.Error(), `unknown driver "gitea", use github or gitlab`) {
		t.Fatalf("err %v, want a usage error", err)
	}
}

func TestSwitchRemembersDriverAndRenamesTab(t *testing.T) {
	shortStateDir(t)
	recorder := &herdrRecorder{}
	vars := map[string]string{paneIDEnv: "w2:p5", herdr.FocusEnv: "1"}
	var switchErr error

	runAndCapture(t, nil, vars, recorder, func(cfg ui.Config) {
		switchErr = cfg.OnSwitch("gitlab")
	})

	if switchErr != nil {
		t.Fatalf("OnSwitch: %v", switchErr)
	}

	calls := recorder.recorded()
	last := calls[len(calls)-2:]

	if strings.Join(last[0], " ") != "pane list" || strings.Join(last[1], " ") != "tab rename w2:t4 GitLab" {
		t.Fatalf("calls after the switch %q, want a fresh pane lookup and a rename without focus", last)
	}

	if cfg := runAndCapture(t, nil, map[string]string{paneIDEnv: "w2:p5"}, &herdrRecorder{}, nil); cfg.Active != "gitlab" {
		t.Fatalf("next run starts with %q, want the remembered gitlab", cfg.Active)
	}
}

func TestSwitchReportsRenameAndStateFailures(t *testing.T) {
	shortStateDir(t)
	recorder := &herdrRecorder{}
	var switchErr error

	runAndCapture(t, nil, map[string]string{paneIDEnv: "w2:p5"}, recorder, func(cfg ui.Config) {
		recorder.failures = map[string]error{"tab rename": errors.New("rename refused")}
		switchErr = cfg.OnSwitch("gitlab")
	})

	if switchErr == nil || switchErr.Error() != "tab: rename refused" {
		t.Fatalf("OnSwitch error %v", switchErr)
	}
}

func TestRunKeepsEachDriversStateAndMigratesGitLab(t *testing.T) {
	dir := shortStateDir(t)
	writeFile(t, filepath.Join(dir, "state.json"), legacyState)
	var gitlab, github ui.Driver

	runAndCapture(t, nil, map[string]string{paneIDEnv: "w2:p5"}, &herdrRecorder{}, func(cfg ui.Config) {
		gitlab, github = driverByID(cfg, "gitlab"), driverByID(cfg, "github")
	})

	if gitlab.State.ActiveTab != filter.TabReview || github.State.ActiveTab != filter.TabAssigned {
		t.Fatalf("gitlab tab %q, github tab %q; want the legacy state for GitLab only", gitlab.State.ActiveTab, github.State.ActiveTab)
	}

	state := github.State
	state.ActiveTab = filter.TabCustom

	if err := github.Saver.Save(state); err != nil {
		t.Fatal(err)
	}

	runAndCapture(t, nil, map[string]string{paneIDEnv: "w2:p5"}, &herdrRecorder{}, func(cfg ui.Config) {
		gitlab, github = driverByID(cfg, "gitlab"), driverByID(cfg, "github")
	})

	if gitlab.State.ActiveTab != filter.TabReview || github.State.ActiveTab != filter.TabCustom {
		t.Fatalf("after a GitHub save: gitlab tab %q, github tab %q", gitlab.State.ActiveTab, github.State.ActiveTab)
	}
}
