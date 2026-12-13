package theme

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"charm.land/lipgloss/v2"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return path
}

func loadConfig(t *testing.T, content string) Palette {
	t.Helper()
	palette, err := loadFile(writeConfig(t, content))

	if err != nil {
		t.Fatalf("loadFile: %v", err)
	}

	return palette
}

func TestMochaMatchesDesignPalette(t *testing.T) {
	palette := Mocha()
	tests := []struct {
		name string
		got  color.Color
		want color.RGBA
	}{
		{name: "panel", got: palette.Panel, want: color.RGBA{0x1e, 0x1e, 0x2e, 0xff}},
		{name: "selection", got: palette.Selection, want: color.RGBA{0x31, 0x32, 0x44, 0xff}},
		{name: "border", got: palette.Border, want: color.RGBA{0x45, 0x47, 0x5a, 0xff}},
		{name: "text", got: palette.Text, want: color.RGBA{0xcd, 0xd6, 0xf4, 0xff}},
		{name: "subtext", got: palette.Subtext, want: color.RGBA{0xa6, 0xad, 0xc8, 0xff}},
		{name: "dim", got: palette.Dim, want: color.RGBA{0x93, 0x99, 0xb2, 0xff}},
		{name: "accent", got: palette.Accent, want: color.RGBA{0x89, 0xb4, 0xfa, 0xff}},
		{name: "green", got: palette.Green, want: color.RGBA{0xa6, 0xe3, 0xa1, 0xff}},
		{name: "red", got: palette.Red, want: color.RGBA{0xf3, 0x8b, 0xa8, 0xff}},
		{name: "yellow", got: palette.Yellow, want: color.RGBA{0xf9, 0xe2, 0xaf, 0xff}},
		{name: "peach", got: palette.Peach, want: color.RGBA{0xfa, 0xb3, 0x87, 0xff}},
		{name: "mauve", got: palette.Mauve, want: color.RGBA{0xcb, 0xa6, 0xf7, 0xff}},
		{name: "teal", got: palette.Teal, want: color.RGBA{0x94, 0xe2, 0xd5, 0xff}},
		{name: "error banner", got: palette.ErrorBg, want: color.RGBA{0x3b, 0x25, 0x33, 0xff}},
	}

	for _, test := range tests {
		if test.got != test.want {
			t.Errorf("%s = %v, want %v", test.name, test.got, test.want)
		}
	}
}

func TestLoadFileMissingFileGivesMocha(t *testing.T) {
	palette, err := loadFile(filepath.Join(t.TempDir(), "absent.toml"))

	if err != nil {
		t.Fatalf("loadFile: %v", err)
	}

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadFileEmptyPathGivesMocha(t *testing.T) {
	palette, err := loadFile("")

	if err != nil {
		t.Fatalf("loadFile: %v", err)
	}

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadFileWithoutThemeSectionGivesMocha(t *testing.T) {
	palette := loadConfig(t, "[ui]\nsidebar_width = 30\n\n[keys]\nprefix = \"ctrl+b\"\n")

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadFileThemeNameFallsBackToMocha(t *testing.T) {
	names := []string{"catppuccin", "catppuccin-latte", "no-such-theme"}

	for _, name := range names {
		palette := loadConfig(t, "[theme]\nname = \""+name+"\"\n")

		if palette != Mocha() {
			t.Errorf("theme %q: palette = %+v, want mocha", name, palette)
		}
	}
}

func TestLoadFileAppliesOverrides(t *testing.T) {
	palette := loadConfig(t, `[theme]
name = "catppuccin"

[theme.custom]
accent = "#F5C2E7"
red = "light red"
green = "Green"
mauve = "bright_magenta"
teal = "dark-grey"
yellow = "rgb(250, 200, 100)"
selection_bg = "reset"
panel_bg = "#000000"
surface1 = "#111111"
text = "#222222"
subtext0 = "#333333"
overlay1 = "#444444"
peach = "#666666"
`)
	tests := []struct {
		name string
		got  color.Color
		want color.Color
	}{
		{name: "hex accent", got: palette.Accent, want: color.RGBA{0xf5, 0xc2, 0xe7, 0xff}},
		{name: "named red", got: palette.Red, want: lipgloss.BrightRed},
		{name: "named green", got: palette.Green, want: lipgloss.Green},
		{name: "bright alias", got: palette.Mauve, want: lipgloss.BrightMagenta},
		{name: "grey alias", got: palette.Teal, want: lipgloss.BrightBlack},
		{name: "rgb yellow", got: palette.Yellow, want: color.RGBA{250, 200, 100, 0xff}},
		{name: "reset selection", got: palette.Selection, want: lipgloss.NoColor{}},
		{name: "panel", got: palette.Panel, want: color.RGBA{0, 0, 0, 0xff}},
		{name: "border", got: palette.Border, want: color.RGBA{0x11, 0x11, 0x11, 0xff}},
		{name: "text", got: palette.Text, want: color.RGBA{0x22, 0x22, 0x22, 0xff}},
		{name: "subtext", got: palette.Subtext, want: color.RGBA{0x33, 0x33, 0x33, 0xff}},
		{name: "dim", got: palette.Dim, want: color.RGBA{0x44, 0x44, 0x44, 0xff}},
		{name: "peach", got: palette.Peach, want: color.RGBA{0x66, 0x66, 0x66, 0xff}},
		{name: "error banner untouched", got: palette.ErrorBg, want: Mocha().ErrorBg},
	}

	for _, test := range tests {
		if test.got != test.want {
			t.Errorf("%s = %v, want %v", test.name, test.got, test.want)
		}
	}
}

func TestLoadFileIgnoresInvalidColours(t *testing.T) {
	values := []string{
		`"#12345"`,
		`"#1234567"`,
		`"#gggggg"`,
		`"12345f"`,
		`"rgb(1, 2)"`,
		`"rgb(256, 0, 0)"`,
		`"rgb(-1, 0, 0)"`,
		`"rgb(a, b, c)"`,
		`"chartreuse"`,
		`""`,
		`42`,
		`true`,
	}

	for _, value := range values {
		palette := loadConfig(t, "[theme.custom]\nred = "+value+"\n")

		if palette.Red != Mocha().Red {
			t.Errorf("red = %s: got %v, want mocha red", value, palette.Red)
		}
	}
}

func TestLoadFileIgnoresUnknownTokensAndAppearanceTables(t *testing.T) {
	palette := loadConfig(t, `[theme.custom]
sidebar_bg = "#000000"
surface_dim = "#000000"
not_a_token = "#000000"

[theme.custom.light]
panel_bg = "#eff1f5"
text = "#4c4f69"

[theme.custom.dark]
panel_bg = "#000000"
`)

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadFileMalformedConfigReturnsMochaAndError(t *testing.T) {
	palette, err := loadFile(writeConfig(t, "[theme\nname = \n"))

	if err == nil {
		t.Fatal("loadFile: want error for malformed TOML")
	}

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadFileUnreadableReturnsMochaAndError(t *testing.T) {
	palette, err := loadFile(t.TempDir())

	if err == nil {
		t.Fatal("loadFile: want error for a directory path")
	}

	if palette != Mocha() {
		t.Errorf("palette = %+v, want mocha", palette)
	}
}

func TestLoadHonoursHerdrConfigPath(t *testing.T) {
	path := writeConfig(t, "[theme.custom]\naccent = \"#010203\"\n")
	t.Setenv("HERDR_CONFIG_PATH", path)
	palette, err := Load()

	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	want := color.RGBA{0x01, 0x02, 0x03, 0xff}

	if palette.Accent != want {
		t.Errorf("accent = %v, want %v", palette.Accent, want)
	}
}

func TestConfigPath(t *testing.T) {
	tests := []struct {
		name string
		goos string
		env  map[string]string
		want string
	}{
		{
			name: "override wins",
			goos: "windows",
			env:  map[string]string{"HERDR_CONFIG_PATH": "/etc/herdr/custom.toml", "XDG_CONFIG_HOME": "/xdg", "APPDATA": "/appdata"},
			want: "/etc/herdr/custom.toml",
		},
		{name: "XDG on macOS", goos: "darwin", env: map[string]string{"XDG_CONFIG_HOME": "/xdg", "HOME": "/home/alice"}, want: filepath.Join("/xdg", "herdr", "config.toml")},
		{name: "XDG on Windows", goos: "windows", env: map[string]string{"XDG_CONFIG_HOME": "/xdg", "APPDATA": "/appdata"}, want: filepath.Join("/xdg", "herdr", "config.toml")},
		{name: "home on Linux", goos: "linux", env: map[string]string{"HOME": "/home/alice"}, want: filepath.Join("/home/alice", ".config", "herdr", "config.toml")},
		{name: "home on macOS", goos: "darwin", env: map[string]string{"HOME": "/home/bob", "APPDATA": "/appdata"}, want: filepath.Join("/home/bob", ".config", "herdr", "config.toml")},
		{name: "APPDATA on Windows", goos: "windows", env: map[string]string{"APPDATA": "/appdata", "USERPROFILE": "/profile", "HOME": "/home/alice"}, want: filepath.Join("/appdata", "herdr", "config.toml")},
		{name: "USERPROFILE on Windows", goos: "windows", env: map[string]string{"USERPROFILE": "/profile", "HOME": "/home/alice"}, want: filepath.Join("/profile", "AppData", "Roaming", "herdr", "config.toml")},
		{name: "HOME on Windows", goos: "windows", env: map[string]string{"HOME": "/home/alice"}, want: filepath.Join("/home/alice", ".config", "herdr", "config.toml")},
		{name: "nothing set", goos: "linux", env: map[string]string{}, want: ""},
		{name: "nothing set on Windows", goos: "windows", env: map[string]string{}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(key string) string { return tt.env[key] }

			if got := configPath(tt.goos, getenv); got != tt.want {
				t.Errorf("configPath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTint(t *testing.T) {
	mocha := Mocha()
	reset := mocha
	reset.Panel = lipgloss.NoColor{}

	tests := []struct {
		name    string
		palette Palette
		over    color.Color
		ratio   float64
		want    color.Color
	}{
		{name: "green on the mocha panel", palette: mocha, over: mocha.Green, ratio: 0.12, want: color.RGBA{0x2e, 0x36, 0x3c, 0xff}},
		{name: "nothing of the colour", palette: mocha, over: mocha.Red, ratio: 0, want: color.RGBA{0x1e, 0x1e, 0x2e, 0xff}},
		{name: "all of the colour", palette: mocha, over: mocha.Red, ratio: 1, want: color.RGBA{0xf3, 0x8b, 0xa8, 0xff}},
		{name: "reset panel mixes with mocha", palette: reset, over: mocha.Green, ratio: 0.12, want: color.RGBA{0x2e, 0x36, 0x3c, 0xff}},
		{name: "reset colour has no tint", palette: mocha, over: lipgloss.NoColor{}, ratio: 0.12, want: lipgloss.NoColor{}},
		{name: "named colour", palette: mocha, over: lipgloss.Green, ratio: 0.5, want: color.RGBA{0x0f, 0x4f, 0x17, 0xff}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.palette.Tint(tt.over, tt.ratio); got != tt.want {
				t.Errorf("Tint() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
