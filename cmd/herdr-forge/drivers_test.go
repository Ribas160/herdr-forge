package main

import (
	"errors"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/config"
)

func TestChooseDriver(t *testing.T) {
	tests := []struct {
		name       string
		flag       string
		remembered string
		configured string
		want       string
	}{
		{name: "code default", want: "github"},
		{name: "config", configured: "gitlab", want: "gitlab"},
		{name: "remembered wins over config", remembered: "github", configured: "gitlab", want: "github"},
		{name: "flag wins over everything", flag: "gitlab", remembered: "github", configured: "github", want: "gitlab"},
		{name: "unknown remembered driver is skipped", remembered: "gitea", configured: "gitlab", want: "gitlab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := chooseDriver(tt.flag, tt.remembered, tt.configured); got != tt.want {
				t.Errorf("chooseDriver() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDriverHost(t *testing.T) {
	glabErr := errors.New("exit status 1")
	plugin := config.File{Hosts: map[string]string{"gitlab": "gitlab.config.example.com"}}
	tests := []struct {
		name     string
		driver   string
		active   string
		flagHost string
		plugin   config.File
		vars     map[string]string
		glabHost string
		glabErr  error
		want     string
		wantErr  error
	}{
		{name: "flag for the active driver", driver: "gitlab", active: "gitlab", flagHost: "gitlab.example.com", plugin: plugin, glabHost: "gitlab.glab.example.com", want: "gitlab.example.com"},
		{name: "flag ignored for the other driver", driver: "gitlab", active: "github", flagHost: "github.example.com", glabHost: "gitlab.glab.example.com\n", want: "gitlab.glab.example.com"},
		{name: "config host wins over glab", driver: "gitlab", active: "gitlab", plugin: plugin, glabHost: "gitlab.glab.example.com", want: "gitlab.config.example.com"},
		{name: "glab failure", driver: "gitlab", active: "gitlab", glabErr: glabErr, wantErr: glabErr},
		{name: "glab has nothing", driver: "gitlab", active: "gitlab"},
		{name: "gh default", driver: "github", active: "github", want: "github.com"},
		{name: "GH_HOST", driver: "github", active: "github", vars: map[string]string{"GH_HOST": "github.example.com"}, want: "github.example.com"},
		{name: "config host wins over GH_HOST", driver: "github", active: "gitlab", plugin: config.File{Hosts: map[string]string{"github": "ghe.example.com"}}, vars: map[string]string{"GH_HOST": "github.example.com"}, want: "ghe.example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := testEnvironment(tt.vars, "")
			env.glabHost = func() (string, error) { return tt.glabHost, tt.glabErr }

			got, err := driverHost(specFor(tt.driver), tt.active, tt.flagHost, tt.plugin, env)

			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %q, %v; want %q, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestDriverRegistryFollowsConfig(t *testing.T) {
	specs := driverSpecs()

	if len(specs) != len(config.Drivers) {
		t.Fatalf("%d specs for %d drivers", len(specs), len(config.Drivers))
	}

	for i, spec := range specs {
		if spec.id != config.Drivers[i] || spec.terms.Name == "" || spec.newProvider("example.com") == nil {
			t.Errorf("spec %d = %+v, want driver %q with terms and a provider", i, spec, config.Drivers[i])
		}
	}

	if specFor("gitlab").terms.Name != "GitLab" || specFor("github").terms.Name != "GitHub" {
		t.Error("specFor picks the wrong driver")
	}
}
