package ui

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/theme"
)

var (
	moreBelow = regexp.MustCompile(`↓ \d+ more line`)
	moreAbove = regexp.MustCompile(`↑ \d+ more line`)
)

const setupGlabMissing = "glab not found: herdr-forge talks to GitLab through the glab CLI. Install it from any shell pane (brew install glab), then reopen this tab"

func helpEntryTexts() []string {
	var texts []string

	for _, column := range defaultKeys().helpColumns() {
		for _, section := range column {
			texts = append(texts, section.title)

			for _, entry := range section.entries {
				texts = append(texts, entry.desc)
			}
		}
	}

	return texts
}

func smallHelpHarness(t *testing.T, width, height int) *harness {
	t.Helper()
	h := loadedHarness(t, designPage())
	h.send(tea.WindowSizeMsg{Width: width, Height: height})
	h.press("?")

	return h
}

func requireFrameFits(t *testing.T, m *Model) {
	t.Helper()
	lines := strings.Split(viewText(m), "\n")

	if len(lines) > m.height {
		t.Fatalf("view is %d lines, pane is %d:\n%s", len(lines), m.height, viewText(m))
	}

	for _, line := range lines {
		corner := strings.Index(line, "╮")

		if corner >= 0 && ansi.StringWidth(line[:corner])+1 > m.width {
			t.Fatalf("box is wider than the %d-column pane:\n%s", m.width, viewText(m))
		}
	}
}

func readAllHelp(t *testing.T, h *harness) string {
	t.Helper()
	seen := viewText(h.model)

	for range 60 {
		h.press("down")
		seen += viewText(h.model)
	}

	return seen
}

func TestHelpOverlaySmallGolden(t *testing.T) {
	h := smallHelpHarness(t, 100, 24)

	requireGolden(t, h.model)
}

func TestHelpOverlayScrollsInSmallPane(t *testing.T) {
	for _, size := range [][2]int{{100, 24}, {70, 20}, {60, 16}} {
		h := smallHelpHarness(t, size[0], size[1])
		requireView(t, h.model, "? or esc closes help", "↑↓ scroll · esc close help")
		requireFrameFits(t, h.model)

		if !moreBelow.MatchString(viewText(h.model)) {
			t.Fatalf("%dx%d: no line count below:\n%s", size[0], size[1], viewText(h.model))
		}

		seen := readAllHelp(t, h)

		for _, want := range helpEntryTexts() {
			if !strings.Contains(seen, want) {
				t.Fatalf("%dx%d: %q never shown while scrolling", size[0], size[1], want)
			}
		}

		requireView(t, h.model, "? or esc closes help")
		requireFrameFits(t, h.model)

		if moreBelow.MatchString(viewText(h.model)) || !moreAbove.MatchString(viewText(h.model)) {
			t.Fatalf("%dx%d: still more lines below at the end:\n%s", size[0], size[1], viewText(h.model))
		}
	}
}

func TestHelpOverlayFitsWithoutScrolling(t *testing.T) {
	h := loadedHarness(t, designPage())
	h.press("?")
	h.press("down")

	view := viewText(h.model)

	if strings.Contains(view, "more lines") || strings.Contains(view, "↑↓ scroll") || h.model.help.scroll != 0 {
		t.Fatalf("help scrolls although it fits:\n%s", view)
	}

	requireView(t, h.model, "Sort menu", "←→      direction", "space   toggle state · pick person")
}

func TestHelpOverlayReopensAtTop(t *testing.T) {
	h := smallHelpHarness(t, 100, 24)
	h.press("down")
	h.press("down")
	h.press("esc")
	h.press("?")

	if h.model.help.scroll != 0 {
		t.Fatalf("help reopened at line %d", h.model.help.scroll)
	}

	requireView(t, h.model, "List", "↓ 17 more lines")
}

func TestHelpOverlayClampsScrollAfterResize(t *testing.T) {
	h := smallHelpHarness(t, 70, 20)

	for range 60 {
		h.press("down")
	}

	h.send(tea.WindowSizeMsg{Width: 140, Height: 40})
	requireView(t, h.model, "List", "Repo picker", "? or esc closes help")
	requireFrameFits(t, h.model)
}

func TestFramesFitSmallPanes(t *testing.T) {
	screens := []struct {
		name string
		open func(t *testing.T) *Model
	}{
		{"setup", func(*testing.T) *Model {
			return New(Config{SetupErr: errors.New(setupGlabMissing), Palette: theme.Mocha()})
		}},
		{"list", func(t *testing.T) *Model { return loadedHarness(t, designPage()).model }},
		{"filter form", func(t *testing.T) *Model {
			h := loadedHarness(t, designPage())
			h.press("f")
			h.press("space")

			return h.model
		}},
		{"sort menu", func(t *testing.T) *Model {
			h := loadedHarness(t, designPage())
			h.press("s")
			h.press("down")

			return h.model
		}},
		{"long search in the form", func(t *testing.T) *Model {
			h := loadedHarness(t, designPage())
			h.press("f")

			for range 5 {
				h.press("down")
			}

			for range 80 {
				h.press("x")
			}

			return h.model
		}},
		{"list with a long search", func(t *testing.T) *Model {
			h := loadedHarness(t, designPage())
			h.press("/")

			for range 80 {
				h.press("x")
			}

			h.deliver(h.press("enter"))

			return h.model
		}},
		{"search box", func(t *testing.T) *Model {
			h := loadedHarness(t, designPage())
			h.press("/")

			for range 80 {
				h.press("x")
			}

			return h.model
		}},
		{"repo picker", func(t *testing.T) *Model {
			h := newHarness(t, &fakeProvider{
				me:    forge.User{Username: "alice"},
				pages: []forge.Page{designPage()},
				repos: map[string][]string{"": {"acme/shop", "acme/cart", "acme/docs", "acme/shop-admin", "acme/billing"}},
			})
			h.startLoaded()
			h.deliver(h.press("R"))

			return h.model
		}},
		{"user picker", func(t *testing.T) *Model {
			h := userPickerHarness(t, usersProvider(), customFilter("carol"), forge.RoleReviewer)
			h.searchUsers("bo")

			return h.model
		}},
		{"load error", func(t *testing.T) *Model {
			return errorHarness(t, &fakeProvider{meErr: forge.ErrToolMissing}).model
		}},
		{"detail help", func(t *testing.T) *Model {
			h := detailHarness(t)
			h.openCart()
			h.press("?")

			return h.model
		}},
	}

	for _, screen := range screens {
		for _, size := range [][2]int{{60, 16}, {40, 10}} {
			m := screen.open(t)
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})

			if len(strings.Split(viewText(m), "\n")) > size[1] {
				t.Fatalf("%s at %dx%d is taller than the pane:\n%s", screen.name, size[0], size[1], viewText(m))
			}

			if size[0] == 60 {
				requireFrameFits(t, m)
			}
		}
	}
}

func TestKeyTextsFollowRebinding(t *testing.T) {
	m := New(Config{Palette: theme.Mocha()})
	m.keys.systemNotes = key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "system notes"))
	m.keys.browser = key.NewBinding(key.WithKeys("b"), key.WithHelp("b", "browser"))
	m.keys.filters = key.NewBinding(key.WithKeys("F"), key.WithHelp("F", "filters"))

	m.detail = &detailView{}

	if got := m.systemNotesText(2); got != "2 system notes hidden (x shows them)" {
		t.Errorf("systemNotesText = %q", got)
	}

	if got := m.emptyStateKeys(); got != "F change filters · 1-4 other lists" {
		t.Errorf("emptyStateKeys = %q", got)
	}

	if !slices.Contains(m.keys.helpColumns()[0][0].entries, helpEntry{key: "b", desc: "open in browser (full list on the footer)"}) {
		t.Error("help does not use the rebound browser key")
	}
}
