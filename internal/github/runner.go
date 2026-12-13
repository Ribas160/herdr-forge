package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
)

const (
	ghBinary       = "gh"
	requestTimeout = 15 * time.Second
	waitDelay      = time.Second
	restLimit      = 64 << 20
)

var (
	authPattern       = regexp.MustCompile(`(?i)\b(bad credentials|unauthorized|forbidden|requires authentication|be authenticated|gh auth login|http 40[13])\b`)
	authStatusPattern = regexp.MustCompile(`\b40[13]\b`)
	rateLimitMarkers  = []string{"rate limit"}
	timeoutMarkers    = []string{"i/o timeout", "deadline exceeded", "client.timeout", "timeout awaiting", "http 502", "http 504"}
	networkMarkers    = []string{"error connecting to", "no such host", "dial tcp", "connection refused", "connection reset", "network is unreachable", "tls handshake"}
)

type Runner interface {
	GraphQL(ctx context.Context, query string, vars map[string]any) (json.RawMessage, error)
	// Download GETs an image endpoint the provider has allow-listed and returns at most limit bytes.
	Download(ctx context.Context, endpoint string, limit int64) ([]byte, error)
	// Get GETs a REST endpoint the provider built and returns its JSON body.
	Get(ctx context.Context, endpoint string) (json.RawMessage, error)
}

type graphQLError struct {
	Messages []string
}

func (e graphQLError) Error() string {
	if len(e.Messages) == 0 {
		return "GraphQL request failed"
	}

	return e.Messages[0]
}

type timeoutError struct {
	command string
	after   time.Duration
}

func (e timeoutError) Error() string {
	return fmt.Sprintf("%s timed out after %s", e.command, e.after)
}

func (e timeoutError) Unwrap() error {
	return forge.ErrTimeout
}

type commandFunc func(ctx context.Context, name string, args ...string) *exec.Cmd

type ghRunner struct {
	host      string
	binary    string
	timeout   time.Duration
	restLimit int64
	command   commandFunc
}

func NewRunner(host string) Runner {
	return &ghRunner{host: host, binary: ghBinary, timeout: requestTimeout, restLimit: restLimit, command: exec.CommandContext}
}

type graphQLRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type graphQLResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []graphQLIssue  `json:"errors"`
}

type graphQLIssue struct {
	Message string `json:"message"`
}

func (r *ghRunner) GraphQL(ctx context.Context, query string, vars map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(graphQLRequest{Query: query, Variables: vars})

	if err != nil {
		return nil, fmt.Errorf("encode graphql request: %w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	stdout, stderr, runErr := r.execute(runCtx, body)

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return nil, timeoutError{command: "gh api graphql", after: r.timeout}
	}

	if resp, ok := parseResponse(stdout); ok {
		return resp.result()
	}

	return nil, classifyFailure(runErr, stderr)
}

func (r *ghRunner) Download(ctx context.Context, endpoint string, limit int64) ([]byte, error) {
	start := func(runCtx context.Context) *exec.Cmd {
		return r.command(runCtx, r.binary, "api", "--hostname", r.host, "--method", "GET", endpoint)
	}
	stdout, stderr, runErr, err := images.Run(ctx, start, limit, images.FetchTimeout)

	if err != nil {
		return nil, err
	}

	if runErr != nil {
		return nil, classifyFailure(runErr, stderr)
	}

	return stdout, nil
}

// Get runs a REST GET with the GraphQL timeout and at most restLimit bytes of output; the caller decodes it.
func (r *ghRunner) Get(ctx context.Context, endpoint string) (json.RawMessage, error) {
	start := func(runCtx context.Context) *exec.Cmd {
		return r.command(runCtx, r.binary, "api", "--hostname", r.host, "--method", "GET", endpoint)
	}
	stdout, stderr, runErr, err := images.Run(ctx, start, r.restLimit, r.timeout)

	switch {
	case errors.Is(err, images.ErrTooLarge):
		return nil, fmt.Errorf("%s answered more than %d MiB", endpoint, r.restLimit>>20)
	case errors.Is(err, forge.ErrTimeout):
		return nil, timeoutError{command: "gh api", after: r.timeout}
	case err != nil:
		return nil, err
	case runErr != nil:
		return nil, classifyFailure(runErr, stderr)
	}

	return stdout, nil
}

func (r *ghRunner) args() []string {
	return []string{"api", "graphql", "--hostname", r.host, "--input", "-"}
}

func (r *ghRunner) execute(ctx context.Context, body []byte) ([]byte, []byte, error) {
	var stdout, stderr bytes.Buffer

	cmd := r.command(ctx, r.binary, r.args()...)
	cmd.Stdin = bytes.NewReader(body)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = waitDelay

	err := cmd.Run()

	return stdout.Bytes(), stderr.Bytes(), err
}

func parseResponse(stdout []byte) (graphQLResponse, bool) {
	var resp graphQLResponse

	if err := json.Unmarshal(stdout, &resp); err != nil {
		return resp, false
	}

	return resp, resp.hasData() || len(resp.Errors) > 0
}

func (resp graphQLResponse) hasData() bool {
	return len(resp.Data) > 0 && string(resp.Data) != "null"
}

func (resp graphQLResponse) messages() []string {
	messages := make([]string, 0, len(resp.Errors))
	for _, issue := range resp.Errors {
		messages = append(messages, issue.Message)
	}

	return messages
}

func (resp graphQLResponse) result() (json.RawMessage, error) {
	messages := resp.messages()

	if !resp.hasData() {
		return nil, errorsOnly(messages)
	}

	if len(messages) > 0 {
		return resp.Data, forge.PartialError{Messages: messages}
	}

	return resp.Data, nil
}

func errorsOnly(messages []string) error {
	if isAuthMessage(messages[0]) {
		return authError(messages[0])
	}

	return graphQLError{Messages: messages}
}

func isAuthMessage(message string) bool {
	return authPattern.MatchString(message) && !containsAny(message, rateLimitMarkers)
}

func authError(message string) error {
	status, _ := strconv.Atoi(authStatusPattern.FindString(message))

	return forge.AuthError{Status: status, Message: message}
}

func classifyFailure(runErr error, stderr []byte) error {
	if errors.Is(runErr, exec.ErrNotFound) || errors.Is(runErr, fs.ErrNotExist) {
		return forge.ErrToolMissing
	}

	message := cleanStderr(stderr)

	switch {
	case containsAny(message, timeoutMarkers):
		return fmt.Errorf("%w: %s", forge.ErrTimeout, message)
	case containsAny(message, networkMarkers):
		return fmt.Errorf("%w: %s", forge.ErrNetwork, message)
	case isAuthMessage(message):
		return authError(message)
	case message != "":
		return fmt.Errorf("gh: %s", message)
	case runErr != nil:
		return fmt.Errorf("gh: %w", runErr)
	}

	return errors.New("gh: no GraphQL response")
}

func cleanStderr(stderr []byte) string {
	message := strings.Join(strings.Fields(string(stderr)), " ")

	return strings.TrimPrefix(message, "gh: ")
}

func containsAny(text string, markers []string) bool {
	lower := strings.ToLower(text)
	for _, marker := range markers {
		if strings.Contains(lower, marker) {
			return true
		}
	}

	return false
}

func splitPartial(err error) (partial error, fatal error) {
	var partialErr forge.PartialError

	if errors.As(err, &partialErr) {
		return err, nil
	}

	return nil, err
}
