package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	helperScenarioEnv = "HERDR_FORGE_GH_HELPER_SCENARIO"
	helperStdinEnv    = "HERDR_FORGE_GH_HELPER_STDIN"
)

type helperResponse struct {
	stdout     string
	stderr     string
	stdoutFile string
	stderrFile string
	exit       int
	sleep      time.Duration
}

var helperScenarios = map[string]helperResponse{
	"image":             {stdout: "\x89PNG\r\n\x1a\nimage-bytes"},
	"rest":              {stdout: `[{"filename":"a.go"}]`},
	"rest-404":          {stdout: `{"message":"Not Found","status":"404"}`, stderr: "gh: Not Found (HTTP 404)\n", exit: 1},
	"not-found":         {stderr: "HTTP 404 Not Found\n", exit: 1},
	"success":           {stdout: `{"data":{"viewer":{"login":"alice"}}}`},
	"partial":           {stdoutFile: "partial.stdout", stderrFile: "partial.stderr", exit: 1},
	"graphql-error":     {stdoutFile: "graphql_error.stdout", stderrFile: "graphql_error.stderr", exit: 1},
	"null-data":         {stdout: `{"data":null,"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded for user ID 1."}]}`, exit: 1},
	"bad-credentials":   {stdoutFile: "bad_credentials.stdout", stderrFile: "bad_credentials.stderr", exit: 1},
	"not-logged-in":     {stderrFile: "not_logged_in.stderr", exit: 4},
	"dns":               {stderrFile: "dns.stderr", exit: 1},
	"http-502":          {stdout: "<html>bad gateway</html>", stderrFile: "http_502.stderr", exit: 1},
	"forbidden":         {stderr: "gh: Resource not accessible by personal access token (HTTP 403)\n", exit: 1},
	"secondary-limit":   {stderr: "gh: You have exceeded a secondary rate limit. Please wait a few minutes before you try again. (HTTP 403)\n", exit: 1},
	"saml":              {stdout: `{"errors":[{"type":"FORBIDDEN","message":"Resource protected by organization SAML enforcement. You must grant your Personal Access token access to this organization."}]}`, exit: 1},
	"refused":           {stderr: "Post \"https://github.example.com/api/graphql\": dial tcp 10.0.0.1:443: connect: connection refused\n", exit: 1},
	"io-timeout":        {stderr: "Post \"https://api.github.com/graphql\": dial tcp 10.0.0.1:443: i/o timeout\n", exit: 1},
	"unknown":           {stderr: "something odd happened\n", exit: 1},
	"silent-failure":    {exit: 3},
	"empty":             {},
	"not-json":          {stdout: "<html>gateway</html>"},
	"slow":              {stdout: `{"data":{}}`, sleep: 10 * time.Second},
	"port-403":          {stderr: "proxy on port 8403 said something odd\n", exit: 1},
	"errors-only-login": {stdout: `{"errors":[{"message":"This endpoint requires you to be authenticated."}]}`, exit: 1},
}

func TestHelperProcess(t *testing.T) {
	scenario := os.Getenv(helperScenarioEnv)

	if scenario == "" {
		return
	}

	stdin, err := io.ReadAll(os.Stdin)

	if err != nil {
		os.Exit(90)
	}

	if err := os.WriteFile(os.Getenv(helperStdinEnv), stdin, 0o600); err != nil {
		os.Exit(91)
	}

	response := helperScenarios[scenario]
	time.Sleep(response.sleep)
	fmt.Fprint(os.Stdout, response.stdout+recordedOutput(response.stdoutFile))
	fmt.Fprint(os.Stderr, response.stderr+recordedOutput(response.stderrFile))
	os.Exit(response.exit)
}

func recordedOutput(name string) string {
	if name == "" {
		return ""
	}

	data, err := os.ReadFile(filepath.Join("testdata", "gh", name))

	if err != nil {
		os.Exit(92)
	}

	return string(data)
}

type commandRecord struct {
	name      string
	args      []string
	stdinPath string
}

func (r *commandRecord) stdin(t *testing.T) string {
	t.Helper()

	data, err := os.ReadFile(r.stdinPath)

	if err != nil {
		t.Fatalf("read helper stdin: %v", err)
	}

	return string(data)
}

func fakeRunner(t *testing.T, scenario string) (*ghRunner, *commandRecord) {
	t.Helper()

	record := &commandRecord{stdinPath: filepath.Join(t.TempDir(), "stdin.json")}
	command := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		record.name = name
		record.args = args
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperProcess$")
		cmd.Env = append(os.Environ(), helperScenarioEnv+"="+scenario, helperStdinEnv+"="+record.stdinPath)

		return cmd
	}

	runner := &ghRunner{host: "github.example.com", binary: ghBinary, timeout: 5 * time.Second, restLimit: restLimit, command: command}

	return runner, record
}

func TestNewRunnerDefaults(t *testing.T) {
	runner, ok := NewRunner("github.com").(*ghRunner)

	if !ok {
		t.Fatalf("NewRunner() returned %T, want *ghRunner", runner)
	}

	if runner.host != "github.com" || runner.binary != "gh" || runner.timeout != 15*time.Second || runner.command == nil {
		t.Errorf("NewRunner() = %+v, want host github.com, binary gh, 15s timeout and a command", runner)
	}
}

func TestGraphQLSendsArgvAndBody(t *testing.T) {
	runner, record := fakeRunner(t, "success")
	query := "query($query: String!, $number: Int!) { viewer { login } }"
	vars := map[string]any{"query": `is:pr "fix"`, "number": 12}

	data, err := runner.GraphQL(context.Background(), query, vars)

	if err != nil {
		t.Fatalf("GraphQL() error = %v", err)
	}

	if string(data) != `{"viewer":{"login":"alice"}}` {
		t.Errorf("GraphQL() data = %s", data)
	}

	wantArgs := []string{"api", "graphql", "--hostname", "github.example.com", "--input", "-"}

	if record.name != "gh" || !reflect.DeepEqual(record.args, wantArgs) {
		t.Errorf("command = %s %q, want gh %q", record.name, record.args, wantArgs)
	}

	wantBody := `{"query":"query($query: String!, $number: Int!) { viewer { login } }",` +
		`"variables":{"number":12,"query":"is:pr \"fix\""}}`

	if got := record.stdin(t); got != wantBody {
		t.Errorf("stdin = %s\nwant    %s", got, wantBody)
	}
}

func TestGraphQLOmitsEmptyVariables(t *testing.T) {
	runner, record := fakeRunner(t, "success")

	if _, err := runner.GraphQL(context.Background(), "{ viewer { login } }", nil); err != nil {
		t.Fatalf("GraphQL() error = %v", err)
	}

	if got, want := record.stdin(t), `{"query":"{ viewer { login } }"}`; got != want {
		t.Errorf("stdin = %s, want %s", got, want)
	}
}

func TestGraphQLPartialResult(t *testing.T) {
	runner, _ := fakeRunner(t, "partial")

	data, err := runner.GraphQL(context.Background(), "{ x }", nil)

	if string(data) != `{"viewer":{"login":"alice"},"missing":null}` {
		t.Errorf("GraphQL() data = %s, want the data despite errors and exit 1", data)
	}

	var partial forge.PartialError

	if !errors.As(err, &partial) {
		t.Fatalf("GraphQL() error = %v, want forge.PartialError", err)
	}

	if want := []string{"Could not resolve to a Repository with the name 'herdr-forge-missing/none'."}; !reflect.DeepEqual(partial.Messages, want) {
		t.Errorf("PartialError.Messages = %q, want %q", partial.Messages, want)
	}
}

func TestGraphQLErrorsOnly(t *testing.T) {
	tests := []struct {
		scenario string
		want     string
	}{
		{scenario: "graphql-error", want: "Field 'nope' doesn't exist on type 'Query'"},
		{scenario: "null-data", want: "API rate limit exceeded for user ID 1."},
		{scenario: "saml", want: "Resource protected by organization SAML enforcement. You must grant your Personal Access token access to this organization."},
	}

	for _, tt := range tests {
		t.Run(tt.scenario, func(t *testing.T) {
			runner, _ := fakeRunner(t, tt.scenario)

			data, err := runner.GraphQL(context.Background(), "{ x }", nil)

			if data != nil {
				t.Errorf("GraphQL() data = %s, want nil", data)
			}

			var graphQLErr graphQLError

			if !errors.As(err, &graphQLErr) {
				t.Fatalf("GraphQL() error = %v (%T), want graphQLError", err, err)
			}

			if graphQLErr.Error() != tt.want {
				t.Errorf("graphQLError = %q, want %q", graphQLErr.Error(), tt.want)
			}
		})
	}
}

func TestGraphQLClassifiesFailures(t *testing.T) {
	tests := []struct {
		scenario    string
		wantKind    error
		wantMessage string
		wantStatus  int
	}{
		{scenario: "bad-credentials", wantKind: forge.ErrUnauthorized, wantMessage: "Bad credentials (HTTP 401)", wantStatus: 401},
		{scenario: "not-logged-in", wantKind: forge.ErrUnauthorized, wantMessage: "please run: gh auth login"},
		{scenario: "forbidden", wantKind: forge.ErrUnauthorized, wantMessage: "Resource not accessible by personal access token (HTTP 403)", wantStatus: 403},
		{scenario: "errors-only-login", wantKind: forge.ErrUnauthorized, wantMessage: "This endpoint requires you to be authenticated."},
		{scenario: "dns", wantKind: forge.ErrNetwork, wantMessage: "error connecting to nonexistent.invalid check your internet connection or https://githubstatus.com"},
		{scenario: "refused", wantKind: forge.ErrNetwork, wantMessage: "connection refused"},
		{scenario: "io-timeout", wantKind: forge.ErrTimeout, wantMessage: "i/o timeout"},
		{scenario: "http-502", wantKind: forge.ErrTimeout, wantMessage: "HTTP 502"},
	}

	for _, tt := range tests {
		t.Run(tt.scenario, func(t *testing.T) {
			runner, _ := fakeRunner(t, tt.scenario)

			data, err := runner.GraphQL(context.Background(), "{ x }", nil)

			if data != nil {
				t.Errorf("GraphQL() data = %s, want nil", data)
			}

			if !errors.Is(err, tt.wantKind) {
				t.Fatalf("GraphQL() error = %v, want %v", err, tt.wantKind)
			}

			if !strings.Contains(err.Error(), tt.wantMessage) {
				t.Errorf("GraphQL() error = %q, want it to contain %q", err, tt.wantMessage)
			}

			var auth forge.AuthError

			if errors.As(err, &auth) && auth.Status != tt.wantStatus {
				t.Errorf("GraphQL() auth status = %d, want %d", auth.Status, tt.wantStatus)
			}
		})
	}
}

func TestGraphQLUnclassifiedFailures(t *testing.T) {
	tests := []struct {
		scenario string
		want     string
	}{
		{scenario: "secondary-limit", want: "gh: You have exceeded a secondary rate limit. Please wait a few minutes before you try again. (HTTP 403)"},
		{scenario: "unknown", want: "gh: something odd happened"},
		{scenario: "port-403", want: "gh: proxy on port 8403 said something odd"},
		{scenario: "silent-failure", want: "gh: exit status 3"},
		{scenario: "empty", want: "gh: no GraphQL response"},
		{scenario: "not-json", want: "gh: no GraphQL response"},
	}

	for _, tt := range tests {
		t.Run(tt.scenario, func(t *testing.T) {
			runner, _ := fakeRunner(t, tt.scenario)

			_, err := runner.GraphQL(context.Background(), "{ x }", nil)

			if err == nil || err.Error() != tt.want {
				t.Fatalf("GraphQL() error = %v, want %q", err, tt.want)
			}

			for _, kind := range []error{forge.ErrToolMissing, forge.ErrUnauthorized, forge.ErrTimeout, forge.ErrNetwork} {
				if errors.Is(err, kind) {
					t.Errorf("GraphQL() error = %v, unexpectedly classified as %v", err, kind)
				}
			}
		})
	}
}

func TestGraphQLTimeout(t *testing.T) {
	runner, _ := fakeRunner(t, "slow")
	runner.timeout = 100 * time.Millisecond

	started := time.Now()
	_, err := runner.GraphQL(context.Background(), "{ x }", nil)

	if !errors.Is(err, forge.ErrTimeout) {
		t.Fatalf("GraphQL() error = %v, want forge.ErrTimeout", err)
	}

	if err.Error() != "gh api graphql timed out after 100ms" {
		t.Errorf("GraphQL() error = %q, want the command and duration", err)
	}

	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("GraphQL() took %v, want it to stop at the timeout", elapsed)
	}
}

func TestGraphQLCancelled(t *testing.T) {
	runner, _ := fakeRunner(t, "slow")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)

	_, err := runner.GraphQL(ctx, "{ x }", nil)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("GraphQL() error = %v, want context.Canceled", err)
	}

	if errors.Is(err, forge.ErrTimeout) {
		t.Errorf("GraphQL() error = %v, a cancel must not look like a timeout", err)
	}
}

func TestGraphQLMissingBinary(t *testing.T) {
	runner := &ghRunner{host: "github.com", binary: "gh-missing-herdr-forge-test", timeout: time.Second, command: exec.CommandContext}

	_, err := runner.GraphQL(context.Background(), "{ x }", nil)

	if !errors.Is(err, forge.ErrToolMissing) {
		t.Fatalf("GraphQL() error = %v, want forge.ErrToolMissing", err)
	}
}

func TestGraphQLEncodeError(t *testing.T) {
	runner, record := fakeRunner(t, "success")

	_, err := runner.GraphQL(context.Background(), "{ x }", map[string]any{"bad": func() {}})

	if err == nil || !strings.HasPrefix(err.Error(), "encode graphql request") {
		t.Fatalf("GraphQL() error = %v, want an encode error", err)
	}

	if record.name != "" {
		t.Errorf("gh was run (%s) although the body could not be encoded", record.name)
	}
}

func TestGraphQLErrorWithoutMessages(t *testing.T) {
	if got := (graphQLError{}).Error(); got != "GraphQL request failed" {
		t.Errorf("Error() = %q", got)
	}
}

func TestParseResponseIgnoresEmptyEnvelope(t *testing.T) {
	for _, stdout := range []string{`{}`, `{"data":null}`, `[]`, ``, `{"message":"Bad credentials","status":"401"}`} {
		if _, ok := parseResponse([]byte(stdout)); ok {
			t.Errorf("parseResponse(%q) ok = true, want false", stdout)
		}
	}

	if resp, ok := parseResponse([]byte(`{"data":{"a":1}}`)); !ok || string(resp.Data) != `{"a":1}` {
		t.Errorf("parseResponse() = %s, %v", resp.Data, ok)
	}
}

func TestGetSendsArgvAndReturnsTheBody(t *testing.T) {
	runner, record := fakeRunner(t, "rest")
	endpoint := "repos/acme/shop/pulls/409/files?per_page=100&page=1"

	data, err := runner.Get(context.Background(), endpoint)

	if err != nil || string(data) != `[{"filename":"a.go"}]` {
		t.Fatalf("Get() = %s, %v", data, err)
	}

	want := []string{"api", "--hostname", "github.example.com", "--method", "GET", endpoint}

	if record.name != "gh" || !reflect.DeepEqual(record.args, want) {
		t.Errorf("command = %s %q, want gh %q", record.name, record.args, want)
	}
}

func TestGetFailures(t *testing.T) {
	runner, _ := fakeRunner(t, "rest-404")

	if _, err := runner.Get(context.Background(), "repos/acme/shop/pulls/1/files"); err == nil || err.Error() != "gh: Not Found (HTTP 404)" {
		t.Errorf("not found: error = %v, want gh's message", err)
	}

	runner, _ = fakeRunner(t, "rest")
	runner.restLimit = 4

	if _, err := runner.Get(context.Background(), "repos/acme/shop/pulls/1/files"); err == nil || !strings.Contains(err.Error(), "answered more than") {
		t.Errorf("over the limit: error = %v", err)
	}

	runner, _ = fakeRunner(t, "slow")
	runner.timeout = 100 * time.Millisecond

	if _, err := runner.Get(context.Background(), "repos/acme/shop/pulls/1/files"); !errors.Is(err, forge.ErrTimeout) || err.Error() != "gh api timed out after 100ms" {
		t.Errorf("slow: error = %v, want the gh api timeout", err)
	}
}
