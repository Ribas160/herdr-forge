package herdr

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const openPaneOutput = `{"id":"1","result":{"type":"plugin_pane_opened","plugin_pane":{"pane":{"pane_id":"w1:p9","tab_id":"w1:t3"}}}}`

var browserPane = BrowserEntrypoint(runtime.GOOS)

type herdrCall struct {
	bin  string
	args []string
}

type fakeHerdr struct {
	calls    []herdrCall
	err      error
	failures map[string]error
	outputs  map[string]string
}

func (f *fakeHerdr) run(_ context.Context, bin string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, herdrCall{bin: bin, args: args})

	if f.err != nil {
		return nil, f.err
	}

	key := subcommand(args)

	if err := f.failures[key]; err != nil {
		return nil, err
	}

	if out, ok := f.outputs[key]; ok {
		return []byte(out), nil
	}

	return []byte(openPaneOutput), nil
}

func subcommand(args []string) string {
	if args[0] == "plugin" {
		args = args[1:]
	}

	return args[0] + " " + args[1]
}

func newFakeHerdr() *fakeHerdr {
	return &fakeHerdr{}
}

func acceptOpen(Request) error {
	return nil
}

func shortSocketPath(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "hf")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { os.RemoveAll(dir) })

	return SocketPath(dir)
}

func listen(t *testing.T, path, paneID string) *Server {
	t.Helper()

	server, err := Listen(path, paneID, nil, acceptOpen)

	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	t.Cleanup(func() { server.Close() })

	return server
}

func writeStaleSocket(t *testing.T, path string) {
	t.Helper()

	listener, err := net.Listen("unix", path)

	if err != nil {
		t.Fatal(err)
	}

	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	listener.Close()

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stale socket missing: %v", err)
	}
}

func TestNewCLIBinary(t *testing.T) {
	tests := []struct {
		name string
		bin  string
		want string
	}{
		{name: "HERDR_BIN_PATH value", bin: "/opt/herdr/bin/herdr", want: "/opt/herdr/bin/herdr"},
		{name: "empty falls back to PATH lookup", bin: "", want: "herdr"},
		{name: "blank falls back to PATH lookup", bin: "  ", want: "herdr"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeHerdr()

			if err := NewCLI(tt.bin, fake.run).FocusPane(context.Background(), "w1:p2"); err != nil {
				t.Fatal(err)
			}

			if fake.calls[0].bin != tt.want {
				t.Fatalf("bin %q, want %q", fake.calls[0].bin, tt.want)
			}
		})
	}
}

func TestFocusPaneArgs(t *testing.T) {
	fake := newFakeHerdr()

	if err := NewCLI("herdr", fake.run).FocusPane(context.Background(), "w1:p2"); err != nil {
		t.Fatal(err)
	}

	want := []string{"plugin", "pane", "focus", "w1:p2"}

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, want) {
		t.Fatalf("calls %+v, want %v", fake.calls, want)
	}
}

func TestBrowserEntrypoint(t *testing.T) {
	tests := []struct {
		goos string
		want string
	}{
		{goos: "darwin", want: "browser"},
		{goos: "linux", want: "browser"},
		{goos: "windows", want: "browser-windows"},
	}

	for _, tt := range tests {
		if got := BrowserEntrypoint(tt.goos); got != tt.want {
			t.Errorf("BrowserEntrypoint(%q) = %q, want %q", tt.goos, got, tt.want)
		}
	}
}

func TestOpenPaneArgsAndEnv(t *testing.T) {
	tests := []struct {
		name string
		env  []string
		want []string
	}{
		{
			name: "no env",
			want: []string{"plugin", "pane", "open", "--plugin", "herdr-forge", "--entrypoint", browserPane, "--placement", "tab", "--focus", "--env", "HERDR_FORGE_FOCUS=1"},
		},
		{
			name: "env pairs in order",
			env:  []string{"HERDR_FORGE_OPEN_URL=https://gitlab.example.com/acme/shop/-/merge_requests/7", "HERDR_FORGE_FROM_PANE=w1:p1"},
			want: []string{
				"plugin", "pane", "open", "--plugin", "herdr-forge", "--entrypoint", browserPane, "--placement", "tab", "--focus", "--env", "HERDR_FORGE_FOCUS=1",
				"--env", "HERDR_FORGE_OPEN_URL=https://gitlab.example.com/acme/shop/-/merge_requests/7",
				"--env", "HERDR_FORGE_FROM_PANE=w1:p1",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeHerdr()

			if err := NewCLI("herdr", fake.run).OpenPane(context.Background(), "", tt.env); err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(fake.calls[0].args, tt.want) {
				t.Fatalf("args %q\nwant %q", fake.calls[0].args, tt.want)
			}
		})
	}
}

func TestOpenPaneReportsRunnerError(t *testing.T) {
	fake := &fakeHerdr{err: errors.New("exit status 1: plugin not found")}

	err := NewCLI("herdr", fake.run).OpenPane(context.Background(), "", nil)

	if err == nil || !strings.Contains(err.Error(), "plugin not found") {
		t.Fatalf("error %v", err)
	}
}

func TestExecRunner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh")
	}

	out, err := ExecRunner(context.Background(), "/bin/sh", "-c", "printf ok")

	if err != nil || string(out) != "ok" {
		t.Fatalf("out %q, err %v", out, err)
	}

	_, err = ExecRunner(context.Background(), "/bin/sh", "-c", "echo 'pane not found' >&2; exit 3")

	if err == nil || !strings.Contains(err.Error(), "pane not found") || !strings.Contains(err.Error(), "exit status 3") {
		t.Fatalf("error %v", err)
	}

	_, err = ExecRunner(context.Background(), "/bin/sh", "-c", "echo '{\"error\":\"bad\"}'; exit 1")

	if err == nil || !strings.Contains(err.Error(), `{"error":"bad"}`) {
		t.Fatalf("stdout must be the detail when stderr is empty: %v", err)
	}

	_, err = ExecRunner(context.Background(), filepath.Join(t.TempDir(), "missing"))

	if err == nil {
		t.Fatal("missing binary must fail")
	}
}

func TestPingAnswersPaneID(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")

	resp, err := Ping(path)

	if err != nil || resp != (Response{PaneID: "w1:p2"}) {
		t.Fatalf("reply %+v, err %v", resp, err)
	}
}

func TestServerRejectsBadRequests(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")

	if _, err := Send(path, Request{Op: "frobnicate"}); err == nil || !strings.Contains(err.Error(), `unknown op "frobnicate"`) {
		t.Fatalf("unknown op error %v", err)
	}

	conn, err := net.Dial("unix", path)

	if err != nil {
		t.Fatal(err)
	}

	defer conn.Close()

	if _, err := conn.Write([]byte("{not json\n{\"op\":\"ping\"}\n")); err != nil {
		t.Fatal(err)
	}

	reader := bufio.NewReader(conn)
	first, _ := reader.ReadString('\n')
	second, _ := reader.ReadString('\n')

	if strings.TrimSpace(first) != `{"error":"malformed request"}` || strings.TrimSpace(second) != `{"pane_id":"w1:p2"}` {
		t.Fatalf("replies %q, %q", first, second)
	}
}

func TestPingWithoutListener(t *testing.T) {
	if _, err := Ping(shortSocketPath(t)); err == nil {
		t.Fatal("ping without a listener must fail")
	}
}

func TestListenReplacesStaleSocket(t *testing.T) {
	path := shortSocketPath(t)
	writeStaleSocket(t, path)

	listen(t, path, "w1:p2")

	if resp, err := Ping(path); err != nil || resp.PaneID != "w1:p2" {
		t.Fatalf("pane %q, err %v", resp.PaneID, err)
	}
}

func TestListenCreatesStateDir(t *testing.T) {
	path := shortSocketPath(t)
	nested := filepath.Join(filepath.Dir(path), "state", socketName)

	listen(t, nested, "w1:p2")

	if _, err := Ping(nested); err != nil {
		t.Fatal(err)
	}
}

func TestSecondInstanceIsRejected(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")

	second, err := Listen(path, "w2:p5", nil, acceptOpen)

	var running AlreadyRunningError

	if !errors.As(err, &running) || second != nil {
		t.Fatalf("got server %v, err %v", second, err)
	}

	if running.PaneID != "w1:p2" || err.Error() != "already running in pane w1:p2" {
		t.Fatalf("error %+v", running)
	}

	if resp, err := Ping(path); err != nil || resp.PaneID != "w1:p2" {
		t.Fatalf("first instance must keep answering: %q, %v", resp.PaneID, err)
	}
}

func TestCloseRemovesSocket(t *testing.T) {
	path := shortSocketPath(t)
	server := listen(t, path, "w1:p2")

	if err := server.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("socket still exists: %v", err)
	}

	if err := server.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
}

func TestToggle(t *testing.T) {
	tests := []struct {
		name     string
		setup    func(t *testing.T, path string)
		wantArgs []string
	}{
		{
			name:     "live instance is focused",
			setup:    func(t *testing.T, path string) { listen(t, path, "w1:p2") },
			wantArgs: []string{"plugin", "pane", "focus", "w1:p2"},
		},
		{
			name:     "no listener opens a pane",
			setup:    func(*testing.T, string) {},
			wantArgs: []string{"plugin", "pane", "open", "--plugin", "herdr-forge", "--entrypoint", browserPane, "--placement", "tab", "--focus", "--env", "HERDR_FORGE_FOCUS=1"},
		},
		{
			name:     "stale socket opens a pane",
			setup:    writeStaleSocket,
			wantArgs: []string{"plugin", "pane", "open", "--plugin", "herdr-forge", "--entrypoint", browserPane, "--placement", "tab", "--focus", "--env", "HERDR_FORGE_FOCUS=1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := shortSocketPath(t)
			tt.setup(t, path)
			fake := newFakeHerdr()

			if err := Toggle(context.Background(), path, "", NewCLI("/opt/herdr", fake.run)); err != nil {
				t.Fatal(err)
			}

			if len(fake.calls) != 1 || fake.calls[0].bin != "/opt/herdr" || !slices.Equal(fake.calls[0].args, tt.wantArgs) {
				t.Fatalf("calls %+v, want %q", fake.calls, tt.wantArgs)
			}
		})
	}
}

func TestToggleReportsHerdrErrors(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")
	fake := &fakeHerdr{err: errors.New("pane w1:p2 not found")}

	err := Toggle(context.Background(), path, "", NewCLI("herdr", fake.run))

	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("error %v", err)
	}
}

func TestToggleOpensPaneWhenFocusFails(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")
	fake := &fakeHerdr{failures: map[string]error{"pane focus": errors.New("pane w1:p2 not found")}}

	if err := Toggle(context.Background(), path, "", NewCLI("herdr", fake.run)); err != nil {
		t.Fatal(err)
	}

	if len(fake.calls) != 2 || fake.calls[0].args[2] != "focus" || fake.calls[1].args[2] != "open" {
		t.Fatalf("calls %+v", fake.calls)
	}
}

func silentPeer(t *testing.T, path string, closeConn bool) {
	t.Helper()

	listener, err := net.Listen("unix", path)

	if err != nil {
		t.Fatal(err)
	}

	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	t.Cleanup(func() { listener.Close() })

	go holdConnections(listener, closeConn)
}

func holdConnections(listener net.Listener, closeConn bool) {
	for {
		conn, err := listener.Accept()

		if err != nil {
			return
		}

		if closeConn {
			bufio.NewReader(conn).ReadString('\n')
			conn.Close()
		}
	}
}

func TestPingSilentPeer(t *testing.T) {
	tests := []struct {
		name      string
		closeConn bool
		wantText  string
	}{
		{name: "closes without replying", closeConn: true, wantText: "read ping reply"},
		{name: "never replies", closeConn: false, wantText: "i/o timeout"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := shortSocketPath(t)
			silentPeer(t, path, tt.closeConn)

			if _, err := Ping(path); err == nil || !strings.Contains(err.Error(), tt.wantText) {
				t.Fatalf("error %v, want %q", err, tt.wantText)
			}
		})
	}
}

func TestListenReplacesSilentPeer(t *testing.T) {
	path := shortSocketPath(t)
	silentPeer(t, path, false)

	listen(t, path, "w1:p2")

	if resp, err := Ping(path); err != nil || resp.PaneID != "w1:p2" {
		t.Fatalf("pane %q, err %v", resp.PaneID, err)
	}
}

func TestListenLockedByUnresponsiveInstance(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	server, err := Listen(path, "w2:p5", nil, acceptOpen)

	var running AlreadyRunningError

	if server != nil || err == nil || errors.As(err, &running) || !strings.Contains(err.Error(), "does not answer") {
		t.Fatalf("server %v, err %v", server, err)
	}

	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("locked listen must not create a socket: %v", statErr)
	}
}

func TestConcurrentListenHasOneWinner(t *testing.T) {
	path := shortSocketPath(t)
	results := make(chan error, 2)

	for _, paneID := range []string{"w1:p2", "w2:p5"} {
		go func() {
			server, err := Listen(path, paneID, nil, acceptOpen)

			if server != nil {
				t.Cleanup(func() { server.Close() })
			}

			results <- err
		}()
	}

	failures := 0

	for range 2 {
		if err := <-results; err != nil {
			failures++
		}
	}

	if failures != 1 {
		t.Fatalf("%d listens failed, want exactly 1", failures)
	}

	if _, err := Ping(path); err != nil {
		t.Fatalf("winner must answer: %v", err)
	}
}

func TestListenAfterCloseTakesOver(t *testing.T) {
	path := shortSocketPath(t)
	first := listen(t, path, "w1:p2")

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	listen(t, path, "w2:p5")

	if resp, err := Ping(path); err != nil || resp.PaneID != "w2:p5" {
		t.Fatalf("pane %q, err %v", resp.PaneID, err)
	}
}
