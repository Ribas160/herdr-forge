package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const injected = "\x1bP+q544e\x1b\\\x1b_Gi=1;AAAA\x1b\\\x1b]8;;https://evil.example.com\x1b\\spoof\x1b]8;;\x1b\\\u009b2J\x07"

const injectedReferences = "&#x1b;P+q544e&#x1b;\\ &#27;]8;;https://evil.example.com&#7;click&#27;]8;;&#7; &#x9b;2J &#7; &#127;"

const deceptiveLink = "[https://gitlab.example.com/acme/shop/-/merge_requests/1](https://evil.example.com/x)"

func hostileCartHarness(t *testing.T) *harness {
	t.Helper()
	page := designPage()
	cart := &page.Items[1]
	cart.Title = "fix: refresh cart totals" + injected
	cart.SourceBranch = "fix/promo" + injected
	cart.Author.Username = "alice" + injected

	detail := designDetail()
	detail.ChangeRequest = *cart
	detail.Description = "## What\n\nTotals" + injected + " " + injectedReferences + "\n\nSee " + deceptiveLink + "\n"
	detail.Labels = []string{"bug" + injected}
	detail.Threads[0].Notes[0].Body = "This runs inside the transaction" + injected
	detail.Pipeline.Stages[0].Jobs[0].Name = "composer" + injected

	provider := &fakeProvider{
		me:      forge.User{Username: "alice"},
		pages:   []forge.Page{page},
		details: map[forge.Ref]forge.Detail{cartRef: detail},
	}
	h := newHarness(t, provider)
	h.startLoaded()

	return h
}

func requireOnlyCSI(t *testing.T, screen, view string) {
	t.Helper()

	if strings.ContainsAny(view, "\x07\u009b") {
		t.Errorf("%s: control character reached the view", screen)
	}

	for i := range len(view) {
		if view[i] != '\x1b' {
			continue
		}

		if i+1 >= len(view) || view[i+1] != '[' {
			t.Fatalf("%s: non-CSI escape reached the view at %d: %q", screen, i, view[i:min(i+20, len(view))])
		}
	}
}

func TestProviderEscapeSequencesNeverReachTheView(t *testing.T) {
	h := hostileCartHarness(t)
	h.press("down")
	requireOnlyCSI(t, "list", h.model.View().Content)

	h.deliver(h.press("enter"))
	requireOnlyCSI(t, "overview", h.model.View().Content)

	if view := viewText(h.model); !strings.Contains(view, "Totals") || !strings.Contains(view, "evil.example.com/x") {
		t.Fatalf("overview misses the cleaned description or the real link target:\n%s", view)
	}

	h.press("2")
	requireOnlyCSI(t, "discussions", h.model.View().Content)

	h.press("3")
	requireOnlyCSI(t, "pipeline", h.model.View().Content)
}

func TestUserSearchEscapeSequencesNeverReachTheView(t *testing.T) {
	provider := usersProvider()
	provider.users["bo"] = []forge.User{{Username: "bob" + injected}, {Username: "bobby", Name: "Bob" + injected}}
	h := userPickerHarness(t, provider, customFilter(""), forge.RoleReviewer)

	h.searchUsers("bo")
	requireOnlyCSI(t, "user picker", h.model.View().Content)

	if view := viewText(h.model); !strings.Contains(view, "@bobP+q544e") || !strings.Contains(view, "@bobby · BobP+q544e") {
		t.Fatalf("user picker misses the cleaned result:\n%s", view)
	}
}

func TestProviderErrorEscapeSequencesNeverReachTheView(t *testing.T) {
	h := detailHarness(t)
	h.provider.detailErr = errors.New("glab: request failed" + injected)
	h.press("down")
	h.deliver(h.press("enter"))

	requireOnlyCSI(t, "detail error", h.model.View().Content)

	if view := viewText(h.model); !strings.Contains(view, "glab: request failed") {
		t.Fatalf("error view misses the cleaned error:\n%s", view)
	}
}

func TestRenderMarkdownKeepsOnlyStyling(t *testing.T) {
	h := detailHarness(t)
	source := "**Totals** " + injectedReferences + "\n\nSee " + deceptiveLink + " and <https://gitlab.example.com/acme/shop>\n"
	rendered := h.model.renderMarkdown(source, 80)

	requireOnlyCSI(t, "markdown", rendered)

	for i := 0; i < len(rendered); i++ {
		if rendered[i] < 0x20 && rendered[i] != '\n' && rendered[i] != '\x1b' {
			t.Fatalf("control byte %#x at %d: %q", rendered[i], i, rendered)
		}
	}

	if !strings.Contains(rendered, "\x1b[") {
		t.Fatalf("colours were dropped: %q", rendered)
	}

	text := stripANSI(rendered)

	for _, want := range []string{"Totals", "click", "https://evil.example.com/x", "https://gitlab.example.com/acme/shop"} {
		if !strings.Contains(text, want) {
			t.Errorf("rendered text misses %q:\n%s", want, text)
		}
	}
}
