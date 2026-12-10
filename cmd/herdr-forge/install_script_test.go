package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const releaseBase = "https://github.com/Ribas160/herdr-forge/releases/download/v"

const fakeFetch = `#!/bin/sh
prev=""
out=""
for arg in "$@"; do
	if [ "$prev" = "-o" ] || [ "$prev" = "-O" ]; then
		out=$arg
	fi
	prev=$arg
done
echo "fetch $prev" >>"$FAKE_LOG"
case "$prev" in
"$FAKE_BASE"/*) ;;
*) exit 22 ;;
esac
file="$FAKE_RELEASE/${prev##*/}"
if [ ! -f "$file" ]; then
	exit 22
fi
cp "$file" "$out"
`

const fakeUname = `#!/bin/sh
case "$1" in
-s) echo "$FAKE_UNAME_S" ;;
-m) echo "$FAKE_UNAME_M" ;;
esac
`

const fakeGo = `#!/bin/sh
echo "go $*" >>"$FAKE_LOG"
if [ "$1" = version ]; then
	echo "go version go1.27 fake"
fi
if [ "$1" = build ]; then
	mkdir -p "$(dirname "$3")"
	printf 'built from source' >"$3"
fi
`

type installCase struct {
	name     string
	uname    [2]string
	fetcher  string
	withGo   bool
	manifest string
	release  map[string]string
	wantExit int
	wantLog  []string
	wantBin  string
	wantText string
	noBinary bool
}

func TestInstallScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is the macOS and Linux build step; Windows runs install.ps1")
	}

	sums := hasherOnHost(t)
	v := manifestVersion(t)
	base := releaseBase + v

	tests := []installCase{
		{
			name: "macOS arm64 with curl", uname: [2]string{"Darwin", "arm64"}, fetcher: "curl",
			release: release("herdr-forge-darwin-arm64", "herdr-forge-linux-amd64"),
			wantLog: []string{"fetch " + base + "/checksums.txt", "fetch " + base + "/herdr-forge-darwin-arm64"},
			wantBin: "binary herdr-forge-darwin-arm64",
		},
		{
			name: "macOS Intel", uname: [2]string{"Darwin", "x86_64"}, fetcher: "curl", withGo: true,
			release: release("herdr-forge-darwin-amd64"),
			wantLog: []string{"fetch " + base + "/checksums.txt", "fetch " + base + "/herdr-forge-darwin-amd64"},
			wantBin: "binary herdr-forge-darwin-amd64",
		},
		{
			name: "Linux aarch64 with wget", uname: [2]string{"Linux", "aarch64"}, fetcher: "wget",
			release: release("herdr-forge-linux-arm64"),
			wantLog: []string{"fetch " + base + "/checksums.txt", "fetch " + base + "/herdr-forge-linux-arm64"},
			wantBin: "binary herdr-forge-linux-arm64",
		},
		{
			name: "Linux x86_64", uname: [2]string{"Linux", "x86_64"}, fetcher: "curl",
			release: release("herdr-forge-linux-amd64"),
			wantLog: []string{"fetch " + base + "/checksums.txt", "fetch " + base + "/herdr-forge-linux-amd64"},
			wantBin: "binary herdr-forge-linux-amd64",
		},
		{
			name: "version comes from the top-level manifest key", uname: [2]string{"Linux", "amd64"}, fetcher: "curl",
			manifest: "id = \"herdr-forge\"\nversion = \"2.3.4\"\n\n[[build]]\nversion = \"9.9.9\"\n",
			release:  release("herdr-forge-linux-amd64"),
			wantLog:  []string{"fetch " + releaseBase + "2.3.4/checksums.txt", "fetch " + releaseBase + "2.3.4/herdr-forge-linux-amd64"},
			wantBin:  "binary herdr-forge-linux-amd64",
		},
		{
			name: "checksum mismatch fails without building", uname: [2]string{"Linux", "x86_64"}, fetcher: "curl", withGo: true,
			release:  tampered(release("herdr-forge-linux-amd64"), "herdr-forge-linux-amd64"),
			wantExit: 1, wantText: "checksum mismatch", noBinary: true,
			wantLog: []string{"fetch " + base + "/checksums.txt", "fetch " + base + "/herdr-forge-linux-amd64"},
		},
		{
			name: "asset missing from checksums fails", uname: [2]string{"Linux", "x86_64"}, fetcher: "curl", withGo: true,
			release:  withoutChecksum(release("herdr-forge-linux-amd64")),
			wantExit: 1, wantText: "no entry for herdr-forge-linux-amd64", noBinary: true,
			wantLog: []string{"fetch " + base + "/checksums.txt", "fetch " + base + "/herdr-forge-linux-amd64"},
		},
		{
			name: "no release builds with go", uname: [2]string{"Darwin", "arm64"}, fetcher: "curl", withGo: true,
			release: map[string]string{},
			wantLog: []string{"fetch " + base + "/checksums.txt", "go version", "go build -o bin/herdr-forge ./cmd/herdr-forge"},
			wantBin: "built from source",
		},
		{
			name: "release without the platform's asset builds with go", uname: [2]string{"Linux", "aarch64"}, fetcher: "wget", withGo: true,
			release: release("herdr-forge-linux-amd64"),
			wantLog: []string{"fetch " + base + "/checksums.txt", "fetch " + base + "/herdr-forge-linux-arm64", "go version", "go build -o bin/herdr-forge ./cmd/herdr-forge"},
			wantBin: "built from source",
		},
		{
			name: "unsupported system builds with go", uname: [2]string{"FreeBSD", "amd64"}, fetcher: "curl", withGo: true,
			release: release("herdr-forge-linux-amd64"),
			wantLog: []string{"go version", "go build -o bin/herdr-forge ./cmd/herdr-forge"},
			wantBin: "built from source",
		},
		{
			name: "no release and no go fails with what to install", uname: [2]string{"Linux", "x86_64"}, fetcher: "curl",
			release:  map[string]string{},
			wantExit: 1, wantText: "Go is not on PATH", noBinary: true,
			wantLog: []string{"fetch " + base + "/checksums.txt"},
		},
		{
			name: "no downloader and no go fails", uname: [2]string{"Linux", "x86_64"},
			release:  release("herdr-forge-linux-amd64"),
			wantExit: 1, wantText: "neither curl nor wget", noBinary: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runInstallCase(t, tt, sums)
		})
	}
}

func runInstallCase(t *testing.T, tt installCase, hasher string) {
	t.Helper()

	root := pluginCopy(t, tt.manifest)
	releaseDir := writeRelease(t, tt.release)
	logPath := filepath.Join(t.TempDir(), "log")
	bin := fakeBin(t, tt, hasher)
	version := manifestVersionIn(t, root)

	cmd := exec.Command(filepath.Join(bin, "sh"), "scripts/install.sh")
	cmd.Dir = root
	cmd.Env = []string{
		"PATH=" + bin,
		"TMPDIR=" + t.TempDir(),
		"FAKE_LOG=" + logPath,
		"FAKE_RELEASE=" + releaseDir,
		"FAKE_BASE=" + releaseBase + version,
		"FAKE_UNAME_S=" + tt.uname[0],
		"FAKE_UNAME_M=" + tt.uname[1],
	}
	out, err := cmd.CombinedOutput()

	if code := cmd.ProcessState.ExitCode(); code != tt.wantExit {
		t.Fatalf("exit %d (%v), want %d; output:\n%s", code, err, tt.wantExit, out)
	}

	if !strings.Contains(string(out), tt.wantText) {
		t.Errorf("output %q does not contain %q", out, tt.wantText)
	}

	if got := readLog(t, logPath); !slices.Equal(got, tt.wantLog) {
		t.Errorf("calls %q, want %q", got, tt.wantLog)
	}

	checkInstalled(t, filepath.Join(root, "bin", "herdr-forge"), tt)
}

func checkInstalled(t *testing.T, path string, tt installCase) {
	t.Helper()

	data, err := os.ReadFile(path)

	if tt.noBinary {
		if err == nil {
			t.Errorf("%s exists, want nothing installed", path)
		}

		return
	}

	if err != nil {
		t.Fatalf("read installed binary: %v", err)
	}

	if string(data) != tt.wantBin {
		t.Errorf("installed %q, want %q", data, tt.wantBin)
	}

	info, err := os.Stat(path)

	if err != nil {
		t.Fatalf("stat installed binary: %v", err)
	}

	if tt.wantBin != "built from source" && info.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755", info.Mode().Perm())
	}
}

func release(assets ...string) map[string]string {
	files := map[string]string{}
	var sums strings.Builder

	for _, asset := range assets {
		files[asset] = "binary " + asset
		sum := sha256.Sum256([]byte(files[asset]))
		sums.WriteString(hex.EncodeToString(sum[:]) + "  " + asset + "\n")
	}

	files["checksums.txt"] = sums.String()

	return files
}

func tampered(files map[string]string, asset string) map[string]string {
	files[asset] = "something else"

	return files
}

func withoutChecksum(files map[string]string) map[string]string {
	files["checksums.txt"] = strings.Repeat("0", 64) + "  herdr-forge-other\n"

	return files
}

func pluginCopy(t *testing.T, manifestContent string) string {
	t.Helper()

	root := t.TempDir()
	script, err := os.ReadFile("../../scripts/install.sh")

	if err != nil {
		t.Fatalf("read install.sh: %v", err)
	}

	if manifestContent == "" {
		data, err := os.ReadFile(manifestPath)

		if err != nil {
			t.Fatalf("read manifest: %v", err)
		}

		manifestContent = string(data)
	}

	writeFixture(t, filepath.Join(root, "scripts", "install.sh"), string(script), 0o755)
	writeFixture(t, filepath.Join(root, "herdr-plugin.toml"), manifestContent, 0o644)

	return root
}

func writeRelease(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	for name, content := range files {
		writeFixture(t, filepath.Join(dir, name), content, 0o644)
	}

	return dir
}

func fakeBin(t *testing.T, tt installCase, hasher string) string {
	t.Helper()

	dir := t.TempDir()

	for _, tool := range []string{"sh", "awk", "cut", "cp", "chmod", "mv", "mkdir", "mktemp", "rm", "dirname", hasher} {
		path, err := exec.LookPath(tool)

		if err != nil {
			t.Skipf("%s not found: %v", tool, err)
		}

		if err := os.Symlink(path, filepath.Join(dir, tool)); err != nil {
			t.Fatalf("link %s: %v", tool, err)
		}
	}

	writeFixture(t, filepath.Join(dir, "uname"), fakeUname, 0o755)

	if tt.fetcher != "" {
		writeFixture(t, filepath.Join(dir, tt.fetcher), fakeFetch, 0o755)
	}

	if tt.withGo {
		writeFixture(t, filepath.Join(dir, "go"), fakeGo, 0o755)
	}

	return dir
}

func hasherOnHost(t *testing.T) string {
	t.Helper()

	for _, tool := range []string{"sha256sum", "shasum"} {
		if _, err := exec.LookPath(tool); err == nil {
			return tool
		}
	}

	t.Skip("neither sha256sum nor shasum is installed")

	return ""
}

func manifestVersion(t *testing.T) string {
	t.Helper()

	return loadManifest(t).Version
}

func manifestVersionIn(t *testing.T, root string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(root, "herdr-plugin.toml"))

	if err != nil {
		t.Fatalf("read manifest copy: %v", err)
	}

	for _, line := range strings.Split(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, "version = "); ok {
			return strings.Trim(value, `"`)
		}
	}

	t.Fatal("manifest copy has no version")

	return ""
}

func readLog(t *testing.T, path string) []string {
	t.Helper()

	data, err := os.ReadFile(path)

	if os.IsNotExist(err) {
		return nil
	}

	if err != nil {
		t.Fatalf("read log: %v", err)
	}

	var lines []string

	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.HasPrefix(line, "go version") {
			line = "go version"
		}

		lines = append(lines, line)
	}

	return lines
}

func writeFixture(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestInstallPowerShellScriptParses(t *testing.T) {
	pwsh, err := exec.LookPath("pwsh")

	if err != nil {
		t.Skip("pwsh not installed")
	}

	script, err := filepath.Abs("../../scripts/install.ps1")

	if err != nil {
		t.Fatal(err)
	}

	quoted := "'" + strings.ReplaceAll(script, "'", "''") + "'"
	check := `$errors = $null; [void][System.Management.Automation.Language.Parser]::ParseFile(` + quoted + `, [ref]$null, [ref]$errors); ` +
		`if ($errors) { $errors | ForEach-Object { $_.ToString() }; exit 1 }`
	out, err := exec.Command(pwsh, "-NoProfile", "-NonInteractive", "-Command", check).CombinedOutput()

	if err != nil {
		t.Fatalf("install.ps1 does not parse: %v\n%s", err, out)
	}
}
