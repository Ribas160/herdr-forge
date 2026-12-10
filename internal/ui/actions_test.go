package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const shopURL = "https://gitlab.example.com/acme/shop/-/merge_requests/412"

func (h *harness) recordOpener() *[]string {
	return &h.opened
}

func (h *harness) selectCappedFooter() {
	h.t.Helper()

	for range len(cappedPage().Items) {
		h.press("down")
	}

	if !h.model.list.footerSelected() {
		h.t.Fatal("capped footer not selected")
	}
}

func clipboardText(t *testing.T, msgs []tea.Msg) string {
	t.Helper()

	for _, text := range []string{shopURL, designDetail().URL, "https://gitlab.example.com/dashboard/merge_requests?assignee_username=alice"} {
		if slices.Contains(msgs, tea.SetClipboard(text)()) {
			return text
		}
	}

	t.Fatalf("no clipboard message in %#v", msgs)

	return ""
}

func TestOpenCommandPerPlatform(t *testing.T) {
	listURL := "https://gitlab.example.com/acme/shop/-/merge_requests?state=opened&author_username=alice"
	tests := []struct {
		goos string
		link string
		want []string
	}{
		{goos: "darwin", link: shopURL, want: []string{"open", shopURL}},
		{goos: "linux", link: shopURL, want: []string{"xdg-open", shopURL}},
		{goos: "freebsd", link: shopURL, want: []string{"xdg-open", shopURL}},
		{goos: "windows", link: shopURL, want: []string{"rundll32", "url.dll,FileProtocolHandler", shopURL}},
		{goos: "windows", link: listURL, want: []string{"rundll32", "url.dll,FileProtocolHandler", listURL}},
	}

	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			if got := openCommand(tt.goos, tt.link).Args; !slices.Equal(got, tt.want) {
				t.Fatalf("openCommand(%q) args = %q, want %q", tt.goos, got, tt.want)
			}
		})
	}
}

func TestSystemOpenerRejectsNonWebLinks(t *testing.T) {
	for _, link := range []string{"file:///etc/hosts", "/Applications/Calculator.app", "javascript:alert(1)", "https:///no-host", "ssh://gitlab.example.com/acme/shop"} {
		if err := SystemOpener()(link); err == nil || !strings.Contains(err.Error(), "not an http(s) link") {
			t.Errorf("SystemOpener(%q) = %v, want a rejection", link, err)
		}
	}
}

func TestIsWebURL(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{url: shopURL, want: true},
		{url: "http://gitlab.example.com/acme/shop/-/merge_requests/1", want: true},
		{url: "file:///etc/hosts"},
		{url: "gitlab.example.com/acme/shop"},
		{url: "https://%zz"},
	}

	for _, tt := range tests {
		if got := IsWebURL(tt.url); got != tt.want {
			t.Errorf("IsWebURL(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestOpenRowRunsOpener(t *testing.T) {
	h := loadedHarness(t, designPage())
	opened := h.recordOpener()
	h.deliver(h.press("o"))

	if !slices.Equal(*opened, []string{shopURL}) {
		t.Fatalf("opened %q", *opened)
	}

	if !strings.Contains(viewText(h.model), "opened in the browser") {
		t.Fatalf("no feedback after opening:\n%s", viewText(h.model))
	}
}

func TestOpenFailureShowsError(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.model.openURL = func(string) error {
		return errors.New("exec: \"open\": executable file not found")
	}
	h.deliver(h.press("o"))

	if !strings.Contains(viewText(h.model), "Can't open the browser: exec: \"open\": executable file not found") || !h.model.status.isError {
		t.Fatalf("opener failure not shown:\n%s", viewText(h.model))
	}
}

func TestOpenRowWithoutURLDoesNothing(t *testing.T) {
	page := designPage()
	page.Items[0].URL = ""
	h := loadedHarness(t, page)
	opened := h.recordOpener()

	if msgs := h.press("o"); len(msgs) != 0 || len(*opened) != 0 {
		t.Fatalf("o without URL opened %q, msgs %#v", *opened, msgs)
	}

	if msgs := h.press("y"); len(msgs) != 0 || h.model.status.text != "" {
		t.Fatalf("y without URL copied: msgs %#v, status %q", msgs, h.model.status.text)
	}
}

func TestOpenCappedFooterBuildsListURLFromActiveFilter(t *testing.T) {
	h := loadedHarness(t, cappedPage())
	opened := h.recordOpener()
	h.selectCappedFooter()
	h.press("o")

	queries := h.provider.listURLQueries

	if len(queries) != 1 {
		t.Fatalf("ListURL called %d times", len(queries))
	}

	query := queries[0]

	if query.Assignee != "alice" || query.Root != forge.RoleAssignee || len(query.Counts) != 0 {
		t.Fatalf("list URL query %+v", query)
	}

	if !slices.Equal(*opened, []string{"https://gitlab.example.com/dashboard/merge_requests?assignee_username=alice"}) {
		t.Fatalf("opened %q", *opened)
	}
}

func TestCappedFooterWithoutListPageShowsStatus(t *testing.T) {
	h := loadedHarness(t, cappedPage())
	h.provider.noListURL = true
	opened := h.recordOpener()
	h.selectCappedFooter()

	if msgs := h.press("o"); len(msgs) != 0 || len(*opened) != 0 {
		t.Fatalf("o opened %q, msgs %#v", *opened, msgs)
	}

	if !strings.Contains(viewText(h.model), "No single GitLab page shows this filter (several repos or a mix of states)") || h.model.status.isError {
		t.Fatalf("no status for a filter without a list page:\n%s", viewText(h.model))
	}

	if msgs := h.press("y"); len(msgs) != 0 {
		t.Fatalf("y copied without a list page: %#v", msgs)
	}
}

func TestCopyRowURL(t *testing.T) {
	h := loadedHarness(t, designPage())
	opened := h.recordOpener()
	msgs := h.press("y")

	if got := clipboardText(t, msgs); got != shopURL {
		t.Fatalf("copied %q", got)
	}

	if !strings.Contains(viewText(h.model), "copied "+shopURL) || h.model.status.isError {
		t.Fatalf("no copy feedback:\n%s", viewText(h.model))
	}

	if len(*opened) != 0 {
		t.Fatalf("y opened the browser: %q", *opened)
	}
}

func TestCopyCappedFooterCopiesListURL(t *testing.T) {
	h := loadedHarness(t, cappedPage())
	h.selectCappedFooter()

	if got := clipboardText(t, h.press("y")); got != "https://gitlab.example.com/dashboard/merge_requests?assignee_username=alice" {
		t.Fatalf("copied %q", got)
	}
}

func TestCopyInDetailSections(t *testing.T) {
	for _, section := range []string{"1", "2", "3"} {
		t.Run(section, func(t *testing.T) {
			h := detailHarness(t)
			h.openCart()
			h.press(section)

			if got := clipboardText(t, h.press("y")); got != designDetail().URL {
				t.Fatalf("copied %q", got)
			}

			if !strings.Contains(viewText(h.model), "copied "+designDetail().URL) {
				t.Fatalf("no copy feedback:\n%s", viewText(h.model))
			}
		})
	}
}

func TestCopyStatusClearsOnNextKey(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("y")
	h.press("down")

	if strings.Contains(viewText(h.model), "copied") {
		t.Fatalf("copy status kept after the next key:\n%s", viewText(h.model))
	}
}

func TestCappedFooterListURLCarriesSearch(t *testing.T) {
	h := loadedHarness(t, cappedPage())
	h.press("/")
	h.pressAll("c", "a", "r", "t")
	h.deliver(h.press("enter"))
	h.recordOpener()
	h.selectCappedFooter()
	h.press("o")

	queries := h.provider.listURLQueries

	if len(queries) != 1 || queries[0].Search != "cart" {
		t.Fatalf("list URL queries %+v, want one with the search", queries)
	}
}
