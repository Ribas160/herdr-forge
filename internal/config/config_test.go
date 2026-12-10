package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPath(t *testing.T) {
	tests := []struct {
		name string
		goos string
		env  map[string]string
		want string
	}{
		{name: "herdr plugin config dir", goos: "darwin", env: map[string]string{"HERDR_PLUGIN_CONFIG_DIR": "/cfg/plugin", "HOME": "/home/alice"}, want: "/cfg/plugin/config.toml"},
		{name: "xdg config home", goos: "linux", env: map[string]string{"XDG_CONFIG_HOME": "/xdg", "HOME": "/home/alice"}, want: "/xdg/herdr/plugins/config/herdr-forge/config.toml"},
		{name: "home", goos: "darwin", env: map[string]string{"HOME": "/home/alice"}, want: "/home/alice/.config/herdr/plugins/config/herdr-forge/config.toml"},
		{name: "herdr config path does not move it", goos: "linux", env: map[string]string{"HERDR_CONFIG_PATH": "/etc/herdr.toml", "HOME": "/home/alice"}, want: "/home/alice/.config/herdr/plugins/config/herdr-forge/config.toml"},
		{name: "windows appdata", goos: "windows", env: map[string]string{"APPDATA": "/appdata", "HOME": "/home/alice"}, want: "/appdata/herdr/plugins/config/herdr-forge/config.toml"},
		{name: "windows user profile", goos: "windows", env: map[string]string{"USERPROFILE": "/profile/alice"}, want: "/profile/alice/AppData/Roaming/herdr/plugins/config/herdr-forge/config.toml"},
		{name: "nothing known", goos: "linux", env: map[string]string{}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(key string) string {
				return tt.env[key]
			}

			if got := Path(tt.goos, getenv); got != filepath.FromSlash(tt.want) {
				t.Errorf("Path() = %q, want %q", got, filepath.FromSlash(tt.want))
			}
		})
	}
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name         string
		content      string
		want         File
		wantWarnings []string
		wantErr      string
	}{
		{name: "empty", content: "", want: File{Hosts: map[string]string{}}},
		{name: "driver only", content: `driver = "gitlab"`, want: File{Driver: "gitlab", Hosts: map[string]string{}}},
		{
			name:    "driver and hosts",
			content: "driver = \"github\"\n\n[github]\nhost = \"github.example.com\"\n\n[gitlab]\nhost = \" gitlab.example.com \"\n",
			want:    File{Driver: "github", Hosts: map[string]string{"github": "github.example.com", "gitlab": "gitlab.example.com"}},
		},
		{name: "blank host is no host", content: "[gitlab]\nhost = \"\"\n", want: File{Hosts: map[string]string{}}},
		{name: "unknown driver", content: `driver = "gitea"`, wantErr: `unknown driver "gitea", use github or gitlab`},
		{name: "images mode", content: `images = " halfblocks "`, want: File{Hosts: map[string]string{}, Images: "halfblocks"}},
		{name: "images off", content: `images = "off"`, want: File{Hosts: map[string]string{}, Images: "off"}},
		{name: "unknown images mode", content: `images = "sixel"`, wantErr: `unknown images value "sixel", use auto, halfblocks, off`},
		{name: "invalid toml", content: `driver = `, wantErr: "parse "},
		{name: "wrong type", content: `driver = 1`, wantErr: "parse "},
		{
			name:         "unknown keys are warnings",
			content:      "driver = \"gitlab\"\ntheme = \"x\"\n\n[gitlab]\ntoken = \"x\"\n",
			want:         File{Driver: "gitlab", Hosts: map[string]string{}},
			wantWarnings: []string{"config.toml: unknown key theme", "config.toml: unknown key gitlab.token"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), FileName)

			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}

			got, warnings, err := Load(path)

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || !strings.Contains(err.Error(), path) {
					t.Fatalf("err = %v, want one naming %s with %q", err, path, tt.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) || !reflect.DeepEqual(warnings, tt.wantWarnings) {
				t.Errorf("Load() = %#v, %q, want %#v, %q", got, warnings, tt.want, tt.wantWarnings)
			}
		})
	}
}

func TestLoadMissingFileIsDefaults(t *testing.T) {
	for _, path := range []string{"", filepath.Join(t.TempDir(), "missing", FileName)} {
		got, warnings, err := Load(path)

		if err != nil || warnings != nil || !reflect.DeepEqual(got, File{}) {
			t.Errorf("Load(%q) = %#v, %v, %v", path, got, warnings, err)
		}
	}
}

func TestLoadUnreadableFile(t *testing.T) {
	dir := t.TempDir()

	if _, _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "read "+dir) {
		t.Fatalf("err = %v, want a read error", err)
	}
}
