package herdr

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

const testMRURL = "https://gitlab.example.com/acme/shop/-/merge_requests/7"

type openRecorder struct {
	requests chan Request
	err      error
}

func newOpenRecorder() *openRecorder {
	return &openRecorder{requests: make(chan Request, 4)}
}

func (r *openRecorder) handle(req Request) error {
	if r.err != nil {
		return r.err
	}

	r.requests <- req

	return nil
}

func listenWithOpen(t *testing.T, path, paneID string, onOpen OpenHandler) {
	t.Helper()

	server, err := Listen(path, paneID, nil, onOpen)

	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	t.Cleanup(func() { server.Close() })
}

func TestParseInvocationContext(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    InvocationContext
		wantErr bool
	}{
		{name: "empty", raw: ""},
		{name: "blank", raw: "  \n"},
		{
			name: "link click",
			raw:  `{"invocation_source":"link_click","clicked_url":"` + testMRURL + `","focused_pane_id":"w1:p1","focused_pane_agent":"claude","tab_label":"api","link_handler_id":"gitlab-mr","workspace_id":"w1","workspace_label":"shop","workspace_cwd":"/home/alice/acme/shop"}`,
			want: InvocationContext{WorkspaceID: "w1", FocusedPaneID: "w1:p1", FocusedPaneAgent: "claude"},
		},
		{
			name: "nulls",
			raw:  `{"focused_pane_id":"w1:p1","focused_pane_agent":null}`,
			want: InvocationContext{FocusedPaneID: "w1:p1"},
		},
		{name: "malformed", raw: `{"focused_pane_id":`, wantErr: true},
		{name: "not an object", raw: `["w1:p1"]`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseInvocationContext(tt.raw)

			if (err != nil) != tt.wantErr {
				t.Fatalf("err %v, wantErr %v", err, tt.wantErr)
			}

			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSourcePane(t *testing.T) {
	tests := []struct {
		name       string
		invocation InvocationContext
		want       string
	}{
		{name: "pane and agent", invocation: InvocationContext{FocusedPaneID: "w1:p1", FocusedPaneAgent: "claude"}, want: "w1:p1 claude"},
		{name: "pane only", invocation: InvocationContext{FocusedPaneID: "w1:p1"}, want: "w1:p1"},
		{name: "agent only", invocation: InvocationContext{FocusedPaneAgent: "claude"}, want: "claude"},
		{name: "nothing", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.invocation.SourcePane(); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestServerOpenCallsHandler(t *testing.T) {
	path := shortSocketPath(t)
	recorder := newOpenRecorder()
	listenWithOpen(t, path, "w1:p2", recorder.handle)

	resp, err := Send(path, Request{Op: OpOpen, URL: testMRURL, FromPane: "w1:p1"})

	if err != nil || resp.PaneID != "w1:p2" {
		t.Fatalf("resp %+v, err %v", resp, err)
	}

	if got := <-recorder.requests; got != (Request{Op: OpOpen, URL: testMRURL, FromPane: "w1:p1"}) {
		t.Fatalf("handler got %+v", got)
	}
}

func TestServerOpenRejections(t *testing.T) {
	tests := []struct {
		name    string
		onOpen  OpenHandler
		req     Request
		wantErr string
	}{
		{name: "no url", onOpen: newOpenRecorder().handle, req: Request{Op: OpOpen}, wantErr: "open needs a url"},
		{name: "handler error", onOpen: func(Request) error { return errors.New("queue full") }, req: Request{Op: OpOpen, URL: testMRURL}, wantErr: "queue full"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := shortSocketPath(t)
			listenWithOpen(t, path, "w1:p2", tt.onOpen)

			resp, err := Send(path, tt.req)

			if err == nil || err.Error() != tt.wantErr || resp.Error != tt.wantErr {
				t.Fatalf("resp %+v, err %v, want %q", resp, err, tt.wantErr)
			}
		})
	}
}

func TestOpenURLLiveInstanceFocusesPane(t *testing.T) {
	path := shortSocketPath(t)
	recorder := newOpenRecorder()
	listenWithOpen(t, path, "w1:p2", recorder.handle)
	fake := newFakeHerdr()

	if err := OpenURL(context.Background(), path, "", NewCLI("herdr", fake.run), testMRURL, "w1:p1 claude"); err != nil {
		t.Fatal(err)
	}

	if got := <-recorder.requests; got.URL != testMRURL || got.FromPane != "w1:p1 claude" {
		t.Fatalf("handler got %+v", got)
	}

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, []string{"plugin", "pane", "focus", "w1:p2"}) {
		t.Fatalf("calls %+v", fake.calls)
	}
}

func TestOpenURLColdStartOpensPane(t *testing.T) {
	tests := []struct {
		name     string
		fromPane string
		wantEnv  []string
	}{
		{name: "with source pane", fromPane: "w1:p1 claude", wantEnv: []string{"--env", OpenURLEnv + "=" + testMRURL, "--env", FromPaneEnv + "=w1:p1 claude"}},
		{name: "without source pane", wantEnv: []string{"--env", OpenURLEnv + "=" + testMRURL}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeHerdr()

			if err := OpenURL(context.Background(), shortSocketPath(t), "", NewCLI("herdr", fake.run), testMRURL, tt.fromPane); err != nil {
				t.Fatal(err)
			}

			want := append(openPaneArgs("", nil), tt.wantEnv...)

			if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, want) {
				t.Fatalf("calls %+v, want %q", fake.calls, want)
			}
		})
	}
}

func TestOpenURLStaleSocketOpensPane(t *testing.T) {
	path := shortSocketPath(t)
	writeStaleSocket(t, path)
	fake := newFakeHerdr()

	if err := OpenURL(context.Background(), path, "", NewCLI("herdr", fake.run), testMRURL, ""); err != nil {
		t.Fatal(err)
	}

	if len(fake.calls) != 1 || fake.calls[0].args[2] != "open" {
		t.Fatalf("calls %+v", fake.calls)
	}
}

func TestOpenURLRefusedLinkDoesNotOpenPane(t *testing.T) {
	path := shortSocketPath(t)
	listenWithOpen(t, path, "w1:p2", func(Request) error { return errors.New("queue full") })
	fake := newFakeHerdr()

	err := OpenURL(context.Background(), path, "", NewCLI("herdr", fake.run), testMRURL, "")

	if err == nil || !strings.Contains(err.Error(), "queue full") || len(fake.calls) != 0 {
		t.Fatalf("err %v, calls %+v", err, fake.calls)
	}
}

func TestOpenURLReportsHerdrErrors(t *testing.T) {
	fake := newFakeHerdr()
	fake.err = errors.New("plugin not linked")

	err := OpenURL(context.Background(), shortSocketPath(t), "", NewCLI("herdr", fake.run), testMRURL, "")

	if err == nil || !strings.Contains(err.Error(), "plugin not linked") {
		t.Fatalf("err %v", err)
	}
}

func TestFocusAnsweringBrowserNeedsPaneID(t *testing.T) {
	fake := newFakeHerdr()

	if err := focusAnsweringBrowser(context.Background(), NewCLI("herdr", fake.run), Response{TabID: "w1:t3"}); err == nil || len(fake.calls) != 0 {
		t.Fatalf("err %v, calls %+v", err, fake.calls)
	}
}

func TestOpenURLPeerClosingWithoutReplyOpensPane(t *testing.T) {
	path := shortSocketPath(t)
	silentPeer(t, path, true)
	fake := newFakeHerdr()

	if err := OpenURL(context.Background(), path, "", NewCLI("herdr", fake.run), testMRURL, ""); err != nil {
		t.Fatal(err)
	}

	if len(fake.calls) != 1 || fake.calls[0].args[2] != "open" {
		t.Fatalf("calls %+v", fake.calls)
	}
}
