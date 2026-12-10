package images

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const helperEnv = "HERDR_FORGE_IMAGES_HELPER"

func TestHelperProcess(t *testing.T) {
	switch os.Getenv(helperEnv) {
	case "":
		return
	case "ok":
		os.Stdout.WriteString("pixels")
		os.Stderr.WriteString("note")
	case "flood":
		os.Stdout.WriteString(strings.Repeat("x", 1<<20))
	case "slow":
		time.Sleep(10 * time.Second)
	case "fail":
		os.Stderr.WriteString("HTTP 404")
		os.Exit(1)
	}

	os.Exit(0)
}

func helper(scenario string) func(context.Context) *exec.Cmd {
	return func(ctx context.Context) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperProcess$")
		cmd.Env = append(os.Environ(), helperEnv+"="+scenario)

		return cmd
	}
}

func TestRun(t *testing.T) {
	stdout, stderr, runErr, err := Run(context.Background(), helper("ok"), 100, 5*time.Second)

	if err != nil || runErr != nil || string(stdout) != "pixels" || string(stderr) != "note" {
		t.Errorf("Run() = %q, %q, %v, %v", stdout, stderr, runErr, err)
	}

	_, stderr, runErr, err = Run(context.Background(), helper("fail"), 100, 5*time.Second)

	if err != nil || runErr == nil || string(stderr) != "HTTP 404" {
		t.Errorf("failing command: stderr %q, runErr %v, err %v", stderr, runErr, err)
	}
}

func TestRunStopsAtTheLimit(t *testing.T) {
	if _, _, _, err := Run(context.Background(), helper("flood"), 1000, 5*time.Second); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Run() error = %v, want ErrTooLarge", err)
	}
}

func TestRunTimesOutAndCancels(t *testing.T) {
	start := time.Now()

	if _, _, _, err := Run(context.Background(), helper("slow"), 100, 200*time.Millisecond); !errors.Is(err, forge.ErrTimeout) {
		t.Errorf("Run() error = %v, want ErrTimeout", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, _, _, err := Run(ctx, helper("slow"), 100, 5*time.Second); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Run() error = %v, want context.Canceled", err)
	}

	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("Run() waited %s for a stuck command", elapsed)
	}
}

func TestParseHTTPS(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{raw: "https://GitHub.com/a.png#frag", want: "https://github.com/a.png"},
		{raw: "https://gitlab.example.com/acme/shop/uploads/0123456789/é.png", want: "https://gitlab.example.com/acme/shop/uploads/0123456789/%C3%A9.png"},
		{raw: "http://github.com/a.png"},
		{raw: "https://github.com/{owner}/a.png"},
		{raw: "https://github.com/a b.png"},
		{raw: "https://alice@github.com/a.png"},
		{raw: "https:opaque"},
		{raw: "https://github.com/a\u0085.png"},
	}

	for _, tt := range tests {
		parsed, ok := ParseHTTPS(tt.raw)

		if ok != (tt.want != "") || (ok && parsed.String() != tt.want) {
			t.Errorf("ParseHTTPS(%q) = %v, %v, want %q", tt.raw, parsed, ok, tt.want)
		}
	}
}
