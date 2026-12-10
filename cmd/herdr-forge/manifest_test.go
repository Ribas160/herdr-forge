package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/Ribas160/herdr-forge/internal/herdr"
)

const manifestPath = "../../herdr-plugin.toml"

type manifestEntry struct {
	ID        string   `toml:"id"`
	Platforms []string `toml:"platforms"`
	Command   []string `toml:"command"`
	Pattern   string   `toml:"pattern"`
	Action    string   `toml:"action"`
}

type manifest struct {
	Version      string          `toml:"version"`
	Platforms    []string        `toml:"platforms"`
	Build        []manifestEntry `toml:"build"`
	Panes        []manifestEntry `toml:"panes"`
	Actions      []manifestEntry `toml:"actions"`
	LinkHandlers []manifestEntry `toml:"link_handlers"`
}

type platform struct {
	name string
	goos string
}

var platforms = []platform{{name: "linux", goos: "linux"}, {name: "macos", goos: "darwin"}, {name: "windows", goos: "windows"}}

func loadManifest(t *testing.T) manifest {
	t.Helper()

	var m manifest

	if _, err := toml.DecodeFile(manifestPath, &m); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}

	return m
}

// Item platforms override the top-level list, as in herdr.
func (m manifest) on(p platform, entries []manifestEntry) []manifestEntry {
	var active []manifestEntry

	for _, entry := range entries {
		if slices.Contains(effectivePlatforms(entry.Platforms, m.Platforms), p.name) {
			active = append(active, entry)
		}
	}

	return active
}

func effectivePlatforms(item, top []string) []string {
	if item != nil {
		return item
	}

	return top
}

func buildCommand(goos string) []string {
	if goos == "windows" {
		return []string{"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "scripts/install.ps1"}
	}

	return []string{"sh", "scripts/install.sh"}
}

func pluginBinary(goos string) string {
	if goos == "windows" {
		return "bin/herdr-forge.exe"
	}

	return "bin/herdr-forge"
}

func ids(entries []manifestEntry) []string {
	var result []string

	for _, entry := range entries {
		result = append(result, entry.ID)
	}

	return result
}

func actionRunning(actions []manifestEntry, sub command) manifestEntry {
	for _, action := range actions {
		if len(action.Command) > 1 && action.Command[1] == string(sub) {
			return action
		}
	}

	return manifestEntry{}
}

func TestManifestIDsAreUnique(t *testing.T) {
	m := loadManifest(t)

	for kind, entries := range map[string][]manifestEntry{"pane": m.Panes, "action": m.Actions, "link handler": m.LinkHandlers} {
		seen := ids(entries)
		slices.Sort(seen)

		if len(slices.Compact(seen)) != len(entries) {
			t.Errorf("%s ids %v repeat: herdr rejects that even across platforms", kind, ids(entries))
		}
	}
}

func TestManifestBuildScriptsExist(t *testing.T) {
	m := loadManifest(t)

	for _, build := range m.Build {
		script := filepath.Join("../..", build.Command[len(build.Command)-1])

		if _, err := os.Stat(script); err != nil {
			t.Errorf("build %v: %v", build.Command, err)
		}
	}
}

var semverPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func TestManifestVersionIsReleased(t *testing.T) {
	m := loadManifest(t)

	if !semverPattern.MatchString(m.Version) {
		t.Fatalf("manifest version %q, want MAJOR.MINOR.PATCH: the install scripts download release v<version>", m.Version)
	}

	changelog, err := os.ReadFile("../../CHANGELOG.md")

	if err != nil {
		t.Fatalf("read changelog: %v", err)
	}

	if !strings.Contains(string(changelog), "\n## ["+m.Version+"] - ") {
		t.Errorf("CHANGELOG.md has no \"## [%s] - <date>\" section; the release workflow takes its notes from there", m.Version)
	}
}

func TestManifestDeclaresEveryPlatform(t *testing.T) {
	m := loadManifest(t)

	for _, p := range platforms {
		if !slices.Contains(m.Platforms, p.name) {
			t.Errorf("top-level platforms %v miss %s", m.Platforms, p.name)
		}
	}
}

func TestManifestCommandsLeaveHostAndDriverToConfig(t *testing.T) {
	m := loadManifest(t)
	env := testEnvironment(map[string]string{clickedURLEnv: mrURL}, "")

	for _, p := range platforms {
		for _, cmd := range m.on(p, slices.Concat(m.Panes, m.Actions)) {
			t.Run(p.name+"/"+cmd.ID, func(t *testing.T) {
				if len(cmd.Command) == 0 || cmd.Command[0] != pluginBinary(p.goos) {
					t.Fatalf("command %v does not run %s", cmd.Command, pluginBinary(p.goos))
				}

				if slices.Contains(cmd.Command, "--host") || slices.Contains(cmd.Command, "--driver") {
					t.Fatalf("command %v hardcodes --host or --driver", cmd.Command)
				}

				opts, err := parseOptions(cmd.Command[1:], env)

				if err != nil {
					t.Fatalf("parseOptions: %v", err)
				}

				if opts.host != "" || opts.driver != "" {
					t.Fatalf("host %q, driver %q; want both resolved at run time", opts.host, opts.driver)
				}
			})
		}
	}
}

func TestManifestEntriesPerPlatform(t *testing.T) {
	m := loadManifest(t)

	for _, p := range platforms {
		t.Run(p.name, func(t *testing.T) {
			builds := m.on(p, m.Build)

			if len(builds) != 1 || !slices.Equal(builds[0].Command, buildCommand(p.goos)) {
				t.Errorf("builds %v, want one running %v", builds, buildCommand(p.goos))
			}

			if got, want := ids(m.on(p, m.Panes)), []string{herdr.BrowserEntrypoint(p.goos)}; !slices.Equal(got, want) {
				t.Errorf("panes %v, want %v", got, want)
			}

			var subcommands []string

			for _, action := range m.on(p, m.Actions) {
				subcommands = append(subcommands, action.Command[1])
			}

			if want := []string{string(commandToggle), string(commandOpenURL)}; !slices.Equal(subcommands, want) {
				t.Errorf("action subcommands %v, want %v", subcommands, want)
			}

			handlers := m.on(p, m.LinkHandlers)

			if got := handlerKinds(handlers); !slices.Equal(got, []string{"gitlab-mr", "github-pr"}) {
				t.Fatalf("link handlers %v, want one GitLab and one GitHub handler", ids(handlers))
			}

			action := actionRunning(m.on(p, m.Actions), commandOpenURL)

			for _, handler := range handlers {
				if handler.Action != action.ID {
					t.Errorf("link handler %s action %q, want %q", handler.ID, handler.Action, action.ID)
				}
			}
		})
	}
}

func handlerKinds(handlers []manifestEntry) []string {
	var kinds []string

	for _, handler := range handlers {
		kinds = append(kinds, strings.TrimSuffix(handler.ID, "-windows"))
	}

	return kinds
}

var linkPatternCases = map[string][]struct {
	url  string
	want bool
}{
	"gitlab-mr": {
		{url: "https://gitlab.example.com/acme/shop/-/merge_requests/409", want: true},
		{url: "https://git.other.org/acme/platform/api/-/merge_requests/7/diffs", want: true},
		{url: "https://gitlab.example.com/acme/shop/-/merge_requests/409#note_123456", want: true},
		{url: "https://gitlab.example.com/acme/shop/-/merge_requests/new", want: false},
		{url: "https://gitlab.example.com/acme/shop/-/issues/409", want: false},
		{url: "http://gitlab.example.com/acme/shop/-/merge_requests/409", want: false},
		{url: "see https://gitlab.example.com/acme/shop/-/merge_requests/409", want: false},
		{url: "https://gitlab.example.com/-/merge_requests/409", want: false},
		{url: "https://github.com/acme/shop/pull/12", want: false},
	},
	"github-pr": {
		{url: "https://github.com/acme/shop/pull/12", want: true},
		{url: "https://github.com/acme/shop/pull/12/files", want: true},
		{url: "https://github.com/acme/shop/pull/12#discussion_r123", want: true},
		{url: "https://github.example.com/acme/shop/pull/7", want: true},
		{url: "https://github.com/acme/shop/pulls", want: false},
		{url: "https://github.com/acme/shop/pull/new/feature", want: false},
		{url: "https://github.com/acme/shop/issues/12", want: false},
		{url: "https://github.com/acme/pull/12", want: false},
		{url: "https://github.com/acme/shop/extra/pull/12", want: false},
		{url: "http://github.com/acme/shop/pull/12", want: false},
		{url: "see https://github.com/acme/shop/pull/12", want: false},
		{url: "https://gitlab.example.com/acme/shop/-/merge_requests/409", want: false},
	},
}

func TestManifestLinkPatterns(t *testing.T) {
	m := loadManifest(t)

	for _, handler := range m.LinkHandlers {
		kind := strings.TrimSuffix(handler.ID, "-windows")
		cases, ok := linkPatternCases[kind]

		if !ok {
			t.Fatalf("handler %s has no pattern cases", handler.ID)
		}

		pattern := regexp.MustCompile(handler.Pattern)

		for _, tt := range cases {
			if got := pattern.MatchString(tt.url); got != tt.want {
				t.Errorf("%s: match %q = %v, want %v", handler.ID, tt.url, got, tt.want)
			}
		}
	}
}

func TestManifestPlatformsShareLinkPatterns(t *testing.T) {
	m := loadManifest(t)
	patterns := map[string]string{}

	for _, handler := range m.LinkHandlers {
		kind := strings.TrimSuffix(handler.ID, "-windows")

		if seen, ok := patterns[kind]; ok && seen != handler.Pattern {
			t.Errorf("%s pattern %q differs from its other platform's %q", handler.ID, handler.Pattern, seen)
		}

		patterns[kind] = handler.Pattern
	}
}
