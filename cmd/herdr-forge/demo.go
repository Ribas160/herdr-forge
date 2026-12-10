package main

import (
	"cmp"
	"errors"
	"os"
	"time"

	"github.com/Ribas160/herdr-forge/internal/config"
	"github.com/Ribas160/herdr-forge/internal/demo"
	"github.com/Ribas160/herdr-forge/internal/store"
	"github.com/Ribas160/herdr-forge/internal/theme"
	"github.com/Ribas160/herdr-forge/internal/ui"
)

var errDemoOpensNothing = errors.New("demo mode opens nothing")

func validateDemo(opts options) error {
	switch {
	case !opts.demo:
		return nil
	case opts.command != commandRun:
		return usageError{message: "--demo works only with run"}
	case opts.host != "":
		return usageError{message: "--demo takes no --host"}
	}

	return nil
}

// runDemo shows the real UI over made-up data: no herdr, no hand-off socket, no tab rename, no config or saved
// state, no browser; only images opened with i are written, to a temp dir removed on exit.
func runDemo(opts options, env environment) error {
	dir, err := os.MkdirTemp("", "herdr-forge-demo-")

	if err != nil {
		return err
	}

	defer os.RemoveAll(dir)

	return env.runUI(demoConfig(opts.driver, dir, time.Now()))
}

func demoConfig(driver, dir string, now time.Time) ui.Config {
	openNothing := func(string) error { return errDemoOpensNothing }

	return ui.Config{
		Drivers: []ui.Driver{
			{ID: config.DriverGitHub, Provider: demo.NewGitHub(now), Host: demo.GitHubHost, State: store.Default()},
			{ID: config.DriverGitLab, Provider: demo.NewGitLab(now), Host: demo.GitLabHost, State: store.Default()},
		},
		Active:  cmp.Or(driver, config.DriverGitLab),
		Palette: theme.Mocha(),
		Now:     time.Now,
		OpenURL: openNothing,
		Images:  ui.ImageConfig{Mode: ui.ImagesHalfBlocks, Dir: dir, OpenFile: openNothing},
	}
}
