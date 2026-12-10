package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/config"
	"github.com/Ribas160/herdr-forge/internal/herdr"
	"github.com/Ribas160/herdr-forge/internal/store"
	"github.com/Ribas160/herdr-forge/internal/theme"
	"github.com/Ribas160/herdr-forge/internal/ui"
)

const usage = `usage: herdr-forge [--driver github|gitlab] [--host HOST] [--demo] [--version] [command]

commands:
  run             open the pull/merge request browser (default)
  toggle          focus this workspace's browser or open one here
  open-url [URL]  open a pull or merge request URL ($HERDR_PLUGIN_CLICKED_URL wins over URL)

flags:
  --driver NAME   driver to start with: github or gitlab (default: the one this workspace
                  last switched to, else driver in the plugin's config.toml, else github)
  --host HOST     host for the starting driver (default: [github] / [gitlab] host in
                  config.toml, else $GH_HOST or github.com for gh, glab config get host for glab)
  --demo          run with built-in sample data (starts on GitLab; no gh, glab, herdr or network)
  --version       print the version and exit
`

var errVersion = errors.New("version requested")

const (
	clickedURLEnv  = "HERDR_PLUGIN_CLICKED_URL"
	contextJSONEnv = "HERDR_PLUGIN_CONTEXT_JSON"
	paneIDEnv      = "HERDR_PANE_ID"
	tabIDEnv       = "HERDR_TAB_ID"
	workspaceIDEnv = "HERDR_WORKSPACE_ID"
	herdrBinEnv    = "HERDR_BIN_PATH"
)

const (
	herdrTimeout    = 10 * time.Second
	glabHostTimeout = 5 * time.Second
	linkQueueSize   = 8
)

type command string

const (
	commandRun     command = "run"
	commandToggle  command = "toggle"
	commandOpenURL command = "open-url"
)

type options struct {
	driver  string
	host    string
	command command
	url     string
	demo    bool
}

type environment struct {
	getenv   func(string) string
	glabHost func() (string, error)
	runUI    func(ui.Config) error
	runHerdr herdr.Runner
}

type usageError struct {
	message string
}

func (e usageError) Error() string {
	return e.message
}

func main() {
	env := environment{getenv: os.Getenv, glabHost: glabConfigHost, runUI: runProgram, runHerdr: herdr.ExecRunner}
	os.Exit(runMain(os.Args[1:], os.Stdout, os.Stderr, env))
}

func runMain(args []string, stdout, stderr io.Writer, env environment) int {
	opts, err := parseOptions(args, env)

	if errors.Is(err, errVersion) {
		fmt.Fprintf(stdout, "herdr-forge %s\n", buildVersion())
		return 0
	}

	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stderr, usage)
		return 0
	}

	var usageErr usageError

	if errors.As(err, &usageErr) {
		fmt.Fprintf(stderr, "herdr-forge: %v\n\n%s", err, usage)
		return 2
	}

	if err := execute(opts, env); err != nil {
		fmt.Fprintf(stderr, "herdr-forge: %v\n", err)
		return 1
	}

	return 0
}

func parseOptions(args []string, env environment) (options, error) {
	flags := flag.NewFlagSet("herdr-forge", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	host := flags.String("host", "", "host for the starting driver")
	driver := flags.String("driver", "", "driver to start with")
	demoMode := flags.Bool("demo", false, "run with built-in sample data")
	showVersion := flags.Bool("version", false, "print the version")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return options{}, err
		}

		return options{}, usageError{message: err.Error()}
	}

	if *showVersion {
		return options{}, errVersion
	}

	opts, err := parseCommand(flags.Args(), env.getenv)

	if err != nil {
		return options{}, err
	}

	opts.host = strings.TrimSpace(*host)
	opts.driver = strings.TrimSpace(*driver)
	opts.demo = *demoMode

	if opts.driver != "" && !validDriver(opts.driver) {
		return options{}, usageError{message: fmt.Sprintf("unknown driver %q, use %s", opts.driver, strings.Join(config.Drivers, " or "))}
	}

	if err := validateDemo(opts); err != nil {
		return options{}, err
	}

	return opts, nil
}

func parseCommand(args []string, getenv func(string) string) (options, error) {
	if len(args) == 0 {
		return options{command: commandRun}, nil
	}

	name, rest := command(args[0]), args[1:]
	switch name {
	case commandRun, commandToggle:
		if len(rest) > 0 {
			return options{}, usageError{message: fmt.Sprintf("%s takes no arguments", name)}
		}

		return options{command: name}, nil
	case commandOpenURL:
		return parseOpenURL(rest, getenv)
	default:
		return options{}, usageError{message: fmt.Sprintf("unknown command %q", name)}
	}
}

func parseOpenURL(args []string, getenv func(string) string) (options, error) {
	if len(args) > 1 {
		return options{}, usageError{message: "open-url takes at most one URL"}
	}

	link := strings.TrimSpace(getenv(clickedURLEnv))

	if link == "" && len(args) == 1 {
		link = strings.TrimSpace(args[0])
	}

	if link == "" {
		return options{}, usageError{message: "open-url needs a URL argument or " + clickedURLEnv}
	}

	if !ui.IsWebURL(link) {
		return options{}, usageError{message: fmt.Sprintf("open-url needs an http(s) URL, got %q", link)}
	}

	return options{command: commandOpenURL, url: link}, nil
}

func glabConfigHost() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), glabHostTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, "glab", "config", "get", "host").Output()

	return string(out), err
}

func execute(opts options, env environment) error {
	switch opts.command {
	case commandRun:
		if opts.demo {
			return runDemo(opts, env)
		}

		return runBrowser(opts, env)
	case commandToggle:
		return toggle(env)
	case commandOpenURL:
		return openURL(opts.url, env)
	default:
		return fmt.Errorf("unknown command %q", opts.command)
	}
}

func runBrowser(opts options, env environment) error {
	workspaceID, workspaceErr := ownWorkspace(env)
	links := make(chan ui.LinkRequest, linkQueueSize)
	server, err := listenForHandOff(env, workspaceID, queueLink(links))

	var running herdr.AlreadyRunningError

	if errors.As(err, &running) {
		err = handOffToRunningBrowser(env, workspaceID, running, startupLink(env))

		if err == nil {
			return errors.Join(running, focusRunningTab(env, running.TabID))
		}
	}

	if server != nil {
		defer server.Close()
	}

	stateKey, keyErr := workspaceStateKey(env, workspaceID)
	cfg := newUIConfig(opts, env, stateKey)
	tabErr := claimOwnTab(env, specFor(cfg.Active).terms.Name)
	cfg.Link = startupLink(env)
	cfg.Warnings = appendWarning(cfg.Warnings, "hand-off", err)
	cfg.Warnings = appendWarning(cfg.Warnings, "tab", tabErr)
	cfg.Warnings = appendWarning(cfg.Warnings, "workspace", errors.Join(workspaceErr, keyErr))

	if server != nil {
		cfg.Links = links
	}

	return env.runUI(cfg)
}

func queueLink(links chan<- ui.LinkRequest) herdr.OpenHandler {
	return func(req herdr.Request) error {
		select {
		case links <- ui.LinkRequest{URL: req.URL, FromPane: req.FromPane}:
			return nil
		default:
			return errors.New("too many links waiting, try again")
		}
	}
}

func startupLink(env environment) ui.LinkRequest {
	return ui.LinkRequest{
		URL:      strings.TrimSpace(env.getenv(herdr.OpenURLEnv)),
		FromPane: strings.TrimSpace(env.getenv(herdr.FromPaneEnv)),
	}
}

// Without a resolved workspace the browser keeps the legacy socket and state, as outside herdr.
func ownWorkspace(env environment) (string, error) {
	paneID := env.getenv(paneIDEnv)

	if paneID == "" {
		return "", nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	return herdr.ResolveWorkspace(ctx, newHerdrCLI(env), paneID, env.getenv(workspaceIDEnv))
}

// A failed label lookup keys the state by the workspace id: a fresh state for this run, never a crash.
func workspaceStateKey(env environment, workspaceID string) (string, error) {
	if workspaceID == "" {
		return "", nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	key, err := newHerdrCLI(env).WorkspaceKey(ctx, workspaceID)

	if err != nil {
		return herdr.IDKey(workspaceID), err
	}

	return key, nil
}

func listenForHandOff(env environment, workspaceID string, onOpen herdr.OpenHandler) (*herdr.Server, error) {
	paneID := env.getenv(paneIDEnv)

	if paneID == "" {
		return nil, nil
	}

	path, err := socketPath(workspaceID)

	if err != nil {
		return nil, err
	}

	return herdr.Listen(path, paneID, ownTab(env, paneID), onOpen)
}

func ownTab(env environment, paneID string) herdr.TabResolver {
	cli := newHerdrCLI(env)
	envTabID := env.getenv(tabIDEnv)

	return func(ctx context.Context) (string, error) {
		return herdr.ResolveTab(ctx, cli, paneID, envTabID)
	}
}

func claimOwnTab(env environment, title string) error {
	return renameOwnTab(env, title, focusRequested(env))
}

// The tab is resolved fresh on every rename: the pane may have moved tabs since the last one.
func renameOwnTab(env environment, title string, focus bool) error {
	paneID := env.getenv(paneIDEnv)

	if paneID == "" {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	tabID, err := ownTab(env, paneID)(ctx)

	if err != nil {
		return err
	}

	cli := newHerdrCLI(env)
	renameErr := cli.RenameTab(ctx, tabID, title)

	if !focus {
		return renameErr
	}

	return errors.Join(renameErr, cli.FocusTab(ctx, tabID))
}

func focusRequested(env environment) bool {
	return strings.TrimSpace(env.getenv(herdr.FocusEnv)) != ""
}

func focusRunningTab(env environment, tabID string) error {
	if !focusRequested(env) {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	if err := newHerdrCLI(env).FocusTabIfKnown(ctx, tabID); err != nil {
		return fmt.Errorf("tab %s cannot be focused: %w", tabID, err)
	}

	return nil
}

func handOffToRunningBrowser(env environment, workspaceID string, running herdr.AlreadyRunningError, link ui.LinkRequest) error {
	if err := forwardLink(workspaceID, link); err != nil {
		return fmt.Errorf("pane %s answers but did not take the link: %w", running.PaneID, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	if err := newHerdrCLI(env).FocusPane(ctx, running.PaneID); err != nil {
		return fmt.Errorf("pane %s answers but cannot be focused: %w", running.PaneID, err)
	}

	return nil
}

func forwardLink(workspaceID string, link ui.LinkRequest) error {
	if link.URL == "" {
		return nil
	}

	path, err := socketPath(workspaceID)

	if err != nil {
		return err
	}

	_, err = herdr.SendLink(path, link.URL, link.FromPane)

	return err
}

func toggle(env environment) error {
	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	cli := newHerdrCLI(env)
	workspaceID := invokingWorkspace(ctx, env, cli)
	path, err := socketPath(workspaceID)

	if err != nil {
		return err
	}

	return herdr.Toggle(ctx, path, workspaceID, cli)
}

func openURL(link string, env environment) error {
	ctx, cancel := context.WithTimeout(context.Background(), herdrTimeout)
	defer cancel()

	cli := newHerdrCLI(env)
	workspaceID := invokingWorkspace(ctx, env, cli)
	path, err := socketPath(workspaceID)

	if err != nil {
		return err
	}

	return herdr.OpenURL(ctx, path, workspaceID, cli, link, invocation(env).SourcePane())
}

func invokingWorkspace(ctx context.Context, env environment, cli *herdr.CLI) string {
	return herdr.InvokingWorkspace(ctx, cli, invocation(env), env.getenv(workspaceIDEnv), env.getenv(paneIDEnv))
}

func socketPath(workspaceID string) (string, error) {
	dir, err := store.Dir()

	if err != nil {
		return "", err
	}

	return herdr.WorkspaceSocketPath(dir, workspaceID), nil
}

func invocation(env environment) herdr.InvocationContext {
	parsed, err := herdr.ParseInvocationContext(env.getenv(contextJSONEnv))

	if err != nil {
		return herdr.InvocationContext{}
	}

	return parsed
}

func newHerdrCLI(env environment) *herdr.CLI {
	return herdr.NewCLI(env.getenv(herdrBinEnv), env.runHerdr)
}

func newUIConfig(opts options, env environment, stateKey string) ui.Config {
	cfg := ui.Config{Now: time.Now, OpenURL: ui.SystemOpener()}

	palette, err := theme.Load()
	cfg.Palette = palette
	cfg.Warnings = appendWarning(cfg.Warnings, "theme", err)

	plugin, configWarnings, configErr := config.Load(config.Path(runtime.GOOS, env.getenv))
	cfg.SetupErr = configErr

	for _, warning := range configWarnings {
		cfg.Warnings = appendWarning(cfg.Warnings, "config", errors.New(warning))
	}

	stateStore, saved, stateWarnings := openState(stateKey)
	cfg.Warnings = append(cfg.Warnings, stateWarnings...)
	cfg.Active = chooseDriver(opts.driver, saved.Driver, plugin.Driver)
	cfg.Drivers = newDrivers(opts, env, plugin, cfg.Active, saved, stateStore)
	cfg.OnSwitch = onSwitch(env, stateStore)
	cfg.Images = imageConfig(plugin.Images, env)

	return cfg
}

// imageConfig writes opened images next to the state; herdr panes say TERM_PROGRAM=herdr (herdr 0.9.5).
func imageConfig(mode string, env environment) ui.ImageConfig {
	images := ui.ImageConfig{Mode: mode, Herdr: env.getenv("TERM_PROGRAM") == "herdr", OpenFile: ui.SystemFileOpener()}

	if dir, err := store.Dir(); err == nil {
		images.Dir = filepath.Join(dir, "images")
	}

	return images
}

func newDrivers(opts options, env environment, plugin config.File, active string, saved store.Saved, stateStore *store.Store) []ui.Driver {
	var drivers []ui.Driver

	for _, spec := range driverSpecs() {
		host, hostErr := driverHost(spec, active, opts.host, plugin, env)
		driver := newDriver(spec, host, hostErr)
		driver.State = saved.State(spec.id)

		if stateStore != nil {
			driver.Saver = stateStore.Driver(spec.id)
		}

		drivers = append(drivers, driver)
	}

	return drivers
}

func openState(stateKey string) (*store.Store, store.Saved, []error) {
	stateStore, err := store.OpenWorkspace(stateKey)
	warnings := appendWarning(nil, "state", err)

	if stateStore == nil {
		return nil, store.Saved{}, warnings
	}

	saved, err := stateStore.Load()

	return stateStore, saved, appendWarning(warnings, "state", err)
}

// A switch is remembered for the workspace and renames the tab; neither failure stops the switch.
func onSwitch(env environment, stateStore *store.Store) func(string) error {
	return func(id string) error {
		var warnings []error

		if stateStore != nil {
			warnings = appendWarning(warnings, "state", stateStore.Remember(id))
		}

		warnings = appendWarning(warnings, "tab", renameOwnTab(env, specFor(id).terms.Name, false))

		return errors.Join(warnings...)
	}
}

func appendWarning(warnings []error, source string, err error) []error {
	if err == nil {
		return warnings
	}

	return append(warnings, fmt.Errorf("%s: %w", source, err))
}

func runProgram(cfg ui.Config) error {
	_, err := tea.NewProgram(ui.New(cfg)).Run()

	return err
}
