package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	DriverGitHub = "github"
	DriverGitLab = "gitlab"

	FileName = "config.toml"
	pluginID = "herdr-forge"
	dirEnv   = "HERDR_PLUGIN_CONFIG_DIR"
)

// Drivers lists every driver id in switch order; the first one is the default.
var Drivers = []string{DriverGitHub, DriverGitLab}

// ImageModes are the values of `images`: auto (Kitty graphics when the terminal draws them, else half
// blocks), halfblocks, or off (no image is downloaded).
var ImageModes = []string{"auto", "halfblocks", "off"}

type File struct {
	Driver string
	Hosts  map[string]string
	Images string
}

type driverSection struct {
	Host string `toml:"host"`
}

type fileFormat struct {
	Driver string        `toml:"driver"`
	Images string        `toml:"images"`
	GitHub driverSection `toml:"github"`
	GitLab driverSection `toml:"gitlab"`
}

// Path is $HERDR_PLUGIN_CONFIG_DIR/config.toml, which herdr sets for plugin commands; outside herdr it is the
// directory `herdr plugin config-dir herdr-forge` prints: <herdr config dir>/plugins/config/herdr-forge.
func Path(goos string, getenv func(string) string) string {
	if dir := getenv(dirEnv); dir != "" {
		return filepath.Join(dir, FileName)
	}

	dir := HerdrDir(goos, getenv)

	if dir == "" {
		return ""
	}

	return filepath.Join(dir, "plugins", "config", pluginID, FileName)
}

// HerdrDir follows herdr's own lookup (src/config/io.rs in herdr 0.9.5) without HERDR_CONFIG_PATH, which
// names herdr's config file and does not move the plugin config directories.
func HerdrDir(goos string, getenv func(string) string) string {
	base := baseDir(goos, getenv)

	if base == "" {
		return ""
	}

	return filepath.Join(base, "herdr")
}

func baseDir(goos string, getenv func(string) string) string {
	if dir := getenv("XDG_CONFIG_HOME"); dir != "" {
		return dir
	}

	if goos == "windows" {
		return windowsBaseDir(getenv)
	}

	return homeConfigDir(getenv)
}

func windowsBaseDir(getenv func(string) string) string {
	if dir := getenv("APPDATA"); dir != "" {
		return dir
	}

	if profile := getenv("USERPROFILE"); profile != "" {
		return filepath.Join(profile, "AppData", "Roaming")
	}

	return homeConfigDir(getenv)
}

func homeConfigDir(getenv func(string) string) string {
	home := getenv("HOME")

	if home == "" {
		return ""
	}

	return filepath.Join(home, ".config")
}

// Load reads the file at path; a missing file or empty path is the defaults. Unknown keys come back as
// warnings, an unreadable file, invalid TOML or an unknown driver as the error.
func Load(path string) (File, []string, error) {
	if path == "" {
		return File{}, nil, nil
	}

	data, err := os.ReadFile(path)

	if errors.Is(err, fs.ErrNotExist) {
		return File{}, nil, nil
	}

	if err != nil {
		return File{}, nil, fmt.Errorf("read %s: %w", path, err)
	}

	return parse(path, string(data))
}

func parse(path, data string) (File, []string, error) {
	var format fileFormat
	meta, err := toml.Decode(data, &format)

	if err != nil {
		return File{}, nil, fmt.Errorf("parse %s: %w", path, err)
	}

	file := File{Driver: strings.TrimSpace(format.Driver), Hosts: hosts(format), Images: strings.TrimSpace(format.Images)}

	if file.Driver != "" && !slices.Contains(Drivers, file.Driver) {
		return File{}, nil, fmt.Errorf("%s: unknown driver %q, use %s", path, file.Driver, strings.Join(Drivers, " or "))
	}

	if file.Images != "" && !slices.Contains(ImageModes, file.Images) {
		return File{}, nil, fmt.Errorf("%s: unknown images value %q, use %s", path, file.Images, strings.Join(ImageModes, ", "))
	}

	return file, unknownKeys(path, meta), nil
}

func hosts(format fileFormat) map[string]string {
	result := map[string]string{}

	for driver, host := range map[string]string{DriverGitHub: format.GitHub.Host, DriverGitLab: format.GitLab.Host} {
		if host = strings.TrimSpace(host); host != "" {
			result[driver] = host
		}
	}

	return result
}

func unknownKeys(path string, meta toml.MetaData) []string {
	var warnings []string

	for _, key := range meta.Undecoded() {
		warnings = append(warnings, fmt.Sprintf("%s: unknown key %s", filepath.Base(path), key.String()))
	}

	return warnings
}
