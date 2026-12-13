package gitlab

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
	helperScenarioEnv = "HERDR_FORGE_GLAB_HELPER_SCENARIO"
	helperStdinEnv    = "HERDR_FORGE_GLAB_HELPER_STDIN"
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
	"image":          {stdout: "\x89PNG\r\n\x1a\nimage-bytes"},
	"rest":           {stdout: `[{"new_path":"a.php"}]`},
	"rest-404":       {stdout: `{"message":"404 Not found"}`, stderr: "glab: 404 Not found (HTTP 404)\n", exit: 1},
	"not-found":      {stderr: "HTTP 404 Not Found\n", exit: 1},
	"success":        {stdout: `{"data":{"currentUser":{"username":"alice"}}}`},
	"partial":        {stdout: `{"data":{"projects":{"nodes":[]}},"errors":[{"message":"first problem"},{"message":"second problem"}]}`},
	"graphql-error":  {stdout: `{"errors":[{"message":"Field 'nope' doesn't exist on type 'Query' (Did you mean ` + "`note`" + `?)","locations":[{"line":1,"column":9}]}]}`, stderr: "glab: Field 'nope' doesn't exist on type 'Query' (Did you mean `note`?)\n", exit: 1},
	"null-data":      {stdout: `{"data":null,"errors":[{"message":"Something went wrong"}]}`},
	"invalid-token":  {stdoutFile: "unauthorized.stdout", stderrFile: "unauthorized.stderr", exit: 1},
	"not-logged-in":  {stderrFile: "not_logged_in.stderr", exit: 1},
	"forbidden":      {stderr: "glab: 403 Forbidden\n", exit: 1},
	"dns":            {stderrFile: "dns.stderr", exit: 1},
	"refused":        {stderr: "Post \"https://gitlab.example.com/api/graphql\": dial tcp 10.0.0.1:443: connect: connection refused\n", exit: 1},
	"io-timeout":     {stderr: "Post \"https://gitlab.example.com/api/graphql\": dial tcp 10.0.0.1:443: i/o timeout\n", exit: 1},
	"unknown":        {stderr: "something odd happened\n", exit: 1},
	"silent-failure": {exit: 3},
	"empty":          {},
	"not-json":       {stdout: "<html>gateway</html>"},
	"slow":           {stdout: `{"data":{}}`, sleep: 10 * time.Second},
	"complexity-403": {stdout: `{"errors":[{"message":"Query has complexity of 403, which exceeds max complexity of 250"}]}`, exit: 1},
	"refused-4401":   {stderr: "Post \"https://gitlab.example.com/api/graphql\": dial tcp 10.0.0.1:4401: connect: connection refused\n", exit: 1},
	"http-401":       {stderr: "glab: HTTP 401\n", exit: 1},
	"port-403":       {stderr: "proxy on port 8403 said something odd\n", exit: 1},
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

	data, err := os.ReadFile(filepath.Join("testdata", "glab", name))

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

func fakeRunner(t *testing.T, scenario string) (*glabRunner, *commandRecord) {
	t.Helper()

	record := &commandRecord{stdinPath: filepath.Join(t.TempDir(), "stdin.json")}
	command := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		record.name = name
		record.args = args
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperProcess$")
		cmd.Env = append(os.Environ(), helperScenarioEnv+"="+scenario, helperStdinEnv+"="+record.stdinPath)

		return cmd
	}

	runner := &glabRunner{host: "gitlab.example.com", binary: glabBinary, timeout: 5 * time.Second, restLimit: restLimit, command: command}

	return runner, record
}

func TestNewRunnerDefaults(t *testing.T) {
	runner, ok := NewRunner("gitlab.example.com").(*glabRunner)

	if !ok {
		t.Fatalf("NewRunner() returned %T, want *glabRunner", runner)
	}

	if runner.host != "gitlab.example.com" || runner.binary != "glab" || runner.timeout != 15*time.Second || runner.command == nil {
		t.Errorf("NewRunner() = %+v, want host gitlab.example.com, binary glab, 15s timeout and a command", runner)
	}
}

func TestGraphQLSendsArgvAndBody(t *testing.T) {
	runner, record := fakeRunner(t, "success")
	query := "query($fullPaths: [String!], $username: String!) { currentUser { username } }"
	vars := map[string]any{"fullPaths": []string{"acme/shop", "acme/billing"}, "username": "@alice"}

	data, err := runner.GraphQL(context.Background(), query, vars)

	if err != nil {
		t.Fatalf("GraphQL() error = %v", err)
	}

	if string(data) != `{"currentUser":{"username":"alice"}}` {
		t.Errorf("GraphQL() data = %s", data)
	}

	wantArgs := []string{"api", "graphql", "--hostname", "gitlab.example.com", "--header", "Content-Type: application/json", "--input", "-"}

	if record.name != "glab" || !reflect.DeepEqual(record.args, wantArgs) {
		t.Errorf("command = %s %q, want glab %q", record.name, record.args, wantArgs)
	}

	wantBody := `{"query":"query($fullPaths: [String!], $username: String!) { currentUser { username } }",` +
		`"variables":{"fullPaths":["acme/shop","acme/billing"],"username":"@alice"}}`

	if got := record.stdin(t); got != wantBody {
		t.Errorf("stdin = %s\nwant    %s", got, wantBody)
	}
}

func TestGraphQLOmitsEmptyVariables(t *testing.T) {
	runner, record := fakeRunner(t, "success")

	if _, err := runner.GraphQL(context.Background(), "{ currentUser { username } }", nil); err != nil {
		t.Fatalf("GraphQL() error = %v", err)
	}

	if got, want := record.stdin(t), `{"query":"{ currentUser { username } }"}`; got != want {
		t.Errorf("stdin = %s, want %s", got, want)
	}
}

func TestGraphQLPartialResult(t *testing.T) {
	runner, _ := fakeRunner(t, "partial")

	data, err := runner.GraphQL(context.Background(), "{ x }", nil)

	if string(data) != `{"projects":{"nodes":[]}}` {
		t.Errorf("GraphQL() data = %s, want the data despite errors", data)
	}

	var partial forge.PartialError

	if !errors.As(err, &partial) {
		t.Fatalf("GraphQL() error = %v, want forge.PartialError", err)
	}

	if want := []string{"first problem", "second problem"}; !reflect.DeepEqual(partial.Messages, want) {
		t.Errorf("PartialError.Messages = %q, want %q", partial.Messages, want)
	}
}

func TestGraphQLErrorsOnly(t *testing.T) {
	tests := []struct {
		scenario string
		want     string
	}{
		{scenario: "graphql-error", want: "Field 'nope' doesn't exist on type 'Query' (Did you mean `note`?)"},
		{scenario: "null-data", want: "Something went wrong"},
		{scenario: "complexity-403", want: "Query has complexity of 403, which exceeds max complexity of 250"},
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
		{scenario: "invalid-token", wantKind: forge.ErrUnauthorized, wantMessage: "Invalid token"},
		{scenario: "not-logged-in", wantKind: forge.ErrUnauthorized, wantMessage: "Unauthenticated."},
		{scenario: "forbidden", wantKind: forge.ErrUnauthorized, wantMessage: "403 Forbidden", wantStatus: 403},
		{scenario: "dns", wantKind: forge.ErrNetwork, wantMessage: `Post "https://nonexistent.invalid/api/graphql": dial tcp: lookup nonexistent.invalid: no such host.`},
		{scenario: "refused", wantKind: forge.ErrNetwork, wantMessage: "connection refused"},
		{scenario: "io-timeout", wantKind: forge.ErrTimeout, wantMessage: "i/o timeout"},
		{scenario: "refused-4401", wantKind: forge.ErrNetwork, wantMessage: "10.0.0.1:4401"},
		{scenario: "http-401", wantKind: forge.ErrUnauthorized, wantMessage: "HTTP 401", wantStatus: 401},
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
		{scenario: "unknown", want: "glab: something odd happened"},
		{scenario: "port-403", want: "glab: proxy on port 8403 said something odd"},
		{scenario: "silent-failure", want: "glab: exit status 3"},
		{scenario: "empty", want: "glab: no GraphQL response"},
		{scenario: "not-json", want: "glab: no GraphQL response"},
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

	if err.Error() != "glab api graphql timed out after 100ms" {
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
	runner := &glabRunner{host: "gitlab.example.com", binary: "glab-missing-herdr-forge-test", timeout: time.Second, command: exec.CommandContext}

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
		t.Errorf("glab was run (%s) although the body could not be encoded", record.name)
	}
}

func TestGraphQLErrorWithoutMessages(t *testing.T) {
	if got := (graphQLError{}).Error(); got != "GraphQL request failed" {
		t.Errorf("Error() = %q", got)
	}
}

func TestParseResponseIgnoresEmptyEnvelope(t *testing.T) {
	for _, stdout := range []string{`{}`, `{"data":null}`, `[]`, ``} {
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
	endpoint := "projects/acme%2Fshop/merge_requests/409/diffs?page=1&per_page=100"

	data, err := runner.Get(context.Background(), endpoint)

	if err != nil || string(data) != `[{"new_path":"a.php"}]` {
		t.Fatalf("Get() = %s, %v", data, err)
	}

	want := []string{"api", "--hostname", "gitlab.example.com", "--method", "GET", endpoint}

	if record.name != "glab" || !reflect.DeepEqual(record.args, want) {
		t.Errorf("command = %s %q, want glab %q", record.name, record.args, want)
	}
}

func TestGetFailures(t *testing.T) {
	runner, _ := fakeRunner(t, "rest-404")

	if _, err := runner.Get(context.Background(), "projects/1/merge_requests/9/diffs"); err == nil || err.Error() != "glab: 404 Not found (HTTP 404)" {
		t.Errorf("not found: error = %v, want glab's message once", err)
	}

	runner, _ = fakeRunner(t, "rest")
	runner.restLimit = 4

	if _, err := runner.Get(context.Background(), "projects/1/merge_requests/9/diffs"); err == nil || !strings.Contains(err.Error(), "answered more than") {
		t.Errorf("over the limit: error = %v", err)
	}

	runner, _ = fakeRunner(t, "slow")
	runner.timeout = 100 * time.Millisecond

	if _, err := runner.Get(context.Background(), "projects/1/merge_requests/9/diffs"); !errors.Is(err, forge.ErrTimeout) || err.Error() != "glab api timed out after 100ms" {
		t.Errorf("slow: error = %v, want the glab api timeout", err)
	}

	runner, _ = fakeRunner(t, "slow")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := runner.Get(ctx, "projects/1/merge_requests/9/diffs"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: error = %v", err)
	}
}
