package main

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/config"
	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/github"
	"github.com/Ribas160/herdr-forge/internal/gitlab"
	"github.com/Ribas160/herdr-forge/internal/ui"
)

const ghHostEnv = "GH_HOST"

// driverSpec is one entry of the driver registry; specs follow config.Drivers, the switch order.
type driverSpec struct {
	id          string
	terms       forge.Terms
	defaultHost func(environment) (string, error)
	newProvider func(host string) forge.Provider
}

func driverSpecs() []driverSpec {
	return []driverSpec{
		{
			id:          config.DriverGitHub,
			terms:       github.Terms(),
			defaultHost: ghDefaultHost,
			newProvider: func(host string) forge.Provider { return github.NewProvider(host, github.NewRunner(host)) },
		},
		{
			id:          config.DriverGitLab,
			terms:       gitlab.Terms(),
			defaultHost: func(env environment) (string, error) { return env.glabHost() },
			newProvider: func(host string) forge.Provider { return gitlab.NewProvider(host, gitlab.NewRunner(host)) },
		},
	}
}

func specFor(id string) driverSpec {
	specs := driverSpecs()

	for _, spec := range specs {
		if spec.id == id {
			return spec
		}
	}

	return specs[0]
}

// gh has no configured default host: it uses $GH_HOST, else github.com.
func ghDefaultHost(env environment) (string, error) {
	if host := env.getenv(ghHostEnv); host != "" {
		return host, nil
	}

	return github.DefaultHost, nil
}

func validDriver(id string) bool {
	return slices.Contains(config.Drivers, id)
}

// The flag wins, then the driver last switched to in this workspace, then config.toml, then the first driver.
func chooseDriver(flagDriver, remembered, configured string) string {
	for _, id := range []string{flagDriver, remembered, configured} {
		if validDriver(id) {
			return id
		}
	}

	return config.Drivers[0]
}

func newDriver(spec driverSpec, host string, hostErr error) ui.Driver {
	driver := ui.Driver{ID: spec.id, Terms: spec.terms, Host: host}

	if host == "" {
		driver.SetupErr = hostSetupError(spec.terms, hostErr)

		return driver
	}

	driver.Provider = spec.newProvider(host)

	return driver
}

func driverHost(spec driverSpec, active string, flagHost string, plugin config.File, env environment) (string, error) {
	if spec.id == active && flagHost != "" {
		return flagHost, nil
	}

	if host := plugin.Hosts[spec.id]; host != "" {
		return host, nil
	}

	host, err := spec.defaultHost(env)

	return strings.TrimSpace(host), err
}

func hostSetupError(terms forge.Terms, err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New(ui.ToolMissingSetupText(terms))
	}

	return fmt.Errorf("no %s host: pass --host HOST, set host under [%s] in the plugin's %s, or set %s's default host with %s config set host HOST --global",
		terms.Name, strings.ToLower(terms.Name), config.FileName, terms.Tool, terms.Tool)
}
