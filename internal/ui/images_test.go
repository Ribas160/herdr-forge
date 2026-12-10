package ui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
	"github.com/Ribas160/herdr-forge/internal/store"
)

const (
	cartScreenshot  = "https://gitlab.example.com/acme/cart/uploads/0123456789abcdef0123456789abcdef/totals.png"
	cartAvatar      = "https://gitlab.example.com/acme/cart/uploads/fedcba9876543210fedcba9876543210/avatar.png"
	trackingPixel   = "https://tracker.example.com/pixel.gif"
	imageAltTotals  = "Cart totals after removal"
	imageDescriptor = "## What\n\nRecalculate the totals.\n\n![" + imageAltTotals + "](/uploads/0123456789abcdef0123456789abcdef/totals.png)\n\n![badge](" + trackingPixel + ")\n\nDone."
)

// madeUpPNG is a small gradient with a transparent corner, standing in for a screenshot.
func madeUpPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))

	for y := range height {
		for x := range width {
			img.Set(x, y, color.NRGBA{R: uint8(255 * x / width), G: uint8(255 * y / height), B: 160, A: 255})
		}
	}

	img.Set(0, 0, color.NRGBA{})

	var out bytes.Buffer

	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}

	return out.Bytes()
}

func imageHarness(t *testing.T, description string, notes ...string) *harness {
	t.Helper()
	detail := designDetail()
	detail.Description = description

	for i, body := range notes {
		detail.Threads[i].Notes[0].Body = body
	}

	provider := &fakeProvider{
		me:        forge.User{Username: "alice"},
		pages:     []forge.Page{designPage()},
		details:   map[forge.Ref]forge.Detail{cartRef: detail},
		imageData: map[string][]byte{cartScreenshot: madeUpPNG(t, 320, 160), cartAvatar: madeUpPNG(t, 16, 16)},
	}
	h := &harness{t: t, provider: provider, saver: &fakeSaver{}, clock: &fakeClock{now: startTime}}
	h.start(Config{
		Drivers: []Driver{{ID: "gitlab", Provider: provider, Host: "gitlab.example.com", Saver: h.saver, State: store.Default()}},
		Images:  ImageConfig{Dir: filepath.Join(t.TempDir(), "images"), OpenFile: h.recordOpen},
	})
	h.startLoaded()

	return h
}

// openCartWithImages opens the cart detail and returns the image downloads it started, undelivered.
func (h *harness) openCartWithImages() []tea.Msg {
	h.t.Helper()
	h.press("down")
	var pending []tea.Msg

	for _, msg := range h.press("enter") {
		if _, ok := msg.(response[imageResult]); ok {
			pending = append(pending, msg)

			continue
		}

		pending = append(pending, h.send(msg)...)
	}

	if !h.model.viewingDetail(cartRef) || h.model.detail.data == nil {
		h.t.Fatalf("cart detail not shown")
	}

	return pending
}

func TestOverviewImageGolden(t *testing.T) {
	h := imageHarness(t, imageDescriptor)
	h.deliver(h.openCartWithImages())

	requireGolden(t, h.model)
}

func TestOverviewImageStates(t *testing.T) {
	h := imageHarness(t, imageDescriptor)
	pending := h.openCartWithImages()

	requireView(t, h.model, "▣ "+imageAltTotals+" · loading image…", "▣ badge (external image)", "Recalculate the totals.", "Done.", "i image")

	if len(pending) != 1 || !reflect.DeepEqual(h.provider.imageCalls, []string{cartScreenshot}) {
		t.Fatalf("downloads %v, want only the forge upload (never the tracking pixel)", h.provider.imageCalls)
	}

	h.deliver(pending)
	requireView(t, h.model, "▀", "▣ "+imageAltTotals+" · i open")

	if strings.Contains(viewText(h.model), "loading image") {
		t.Fatal("loaded image still says loading")
	}
}

func TestOverviewImageFailureText(t *testing.T) {
	h := imageHarness(t, imageDescriptor)
	h.provider.imageErr = errors.New("HTTP 404 Not Found")
	h.deliver(h.openCartWithImages())

	requireView(t, h.model, "· can't load image: HTTP 404 Not Found")

	h.provider.imageErr = nil
	h.provider.imageCalls = nil
	h.deliver(h.deliver(h.press("r")))

	if !reflect.DeepEqual(h.provider.imageCalls, []string{cartScreenshot}) {
		t.Fatalf("r did not retry the failed image: %v", h.provider.imageCalls)
	}
}

func TestMultiLineErrorStaysOnTheCaptionLine(t *testing.T) {
	h := imageHarness(t, imageDescriptor)
	h.provider.imageErr = errors.New("gh: Not Found\n(HTTP 404)")
	h.send(tea.WindowSizeMsg{Width: 200, Height: 40})
	h.deliver(h.openCartWithImages())

	requireView(t, h.model, "can't load image: gh: Not Found (HTTP 404)")
}

func TestImagesThatAreNotImagesFailCleanly(t *testing.T) {
	h := imageHarness(t, imageDescriptor)
	h.provider.imageData[cartScreenshot] = []byte("<html>sign in</html>")
	h.deliver(h.openCartWithImages())

	requireView(t, h.model, "can't load image: unsupported image format")
}

func TestDiscussionsImageGolden(t *testing.T) {
	h := imageHarness(t, "No images here.", "Totals after the fix:\n\n<img width=\"300\" alt=\"Fixed totals\" src=\""+cartScreenshot+"\">\n\nLooks right now.")
	h.deliver(h.openCartWithImages())
	h.press("2")

	requireGolden(t, h.model)
	requireView(t, h.model, "▣ Fixed totals · i open", "i image")
}

func TestImageLimitPerDetail(t *testing.T) {
	var description strings.Builder

	for i := range maxImagesPerDetail + 3 {
		fmt.Fprintf(&description, "![shot %d](/uploads/0123456789abcdef0123456789abcdef/shot-%02d.png)\n\n", i, i)
	}

	h := imageHarness(t, description.String())
	pending := h.openCartWithImages()

	if len(pending) != maxImagesPerDetail {
		t.Fatalf("started %d downloads, want %d", len(pending), maxImagesPerDetail)
	}

	for range maxImagesPerDetail + 3 {
		h.press("down")
	}

	requireView(t, h.model, "▣ shot 22 (not loaded)")
}

func TestImagesOffFetchesNothing(t *testing.T) {
	h := imageHarness(t, imageDescriptor)
	h.model.images.mode = ImagesOff

	if pending := h.openCartWithImages(); len(pending) != 0 || len(h.provider.imageCalls) != 0 {
		t.Fatalf("images off still downloaded %v", h.provider.imageCalls)
	}

	requireView(t, h.model, "▣ "+imageAltTotals+" (not loaded)")
}

func TestOpenImageWritesTheOriginalAndOpensIt(t *testing.T) {
	h := imageHarness(t, imageDescriptor)
	h.deliver(h.openCartWithImages())
	requireView(t, h.model, "▣ "+imageAltTotals+" · i open")

	h.deliver(h.press("i"))

	if len(h.opened) != 1 || h.model.status.text != "opened the image" {
		t.Fatalf("opened %v, status %+v", h.opened, h.model.status)
	}

	path := h.opened[0]
	data, err := os.ReadFile(path)

	if err != nil || !bytes.Equal(data, h.provider.imageData[cartScreenshot]) {
		t.Fatalf("written file %s: %v", path, err)
	}

	if filepath.Dir(path) != h.model.images.dir || !regexp.MustCompile(`^[0-9a-f]{16}\.png$`).MatchString(filepath.Base(path)) {
		t.Errorf("file %s, want <hash>.png in %s", path, h.model.images.dir)
	}
}

func TestOpenImageFailureIsAStatus(t *testing.T) {
	h := imageHarness(t, imageDescriptor)
	h.deliver(h.openCartWithImages())
	h.model.images.openFile = func(string) error { return errors.New("no viewer") }

	h.deliver(h.press("i"))

	if h.model.status.text != "Can't open the image: no viewer" || !h.model.status.isError {
		t.Fatalf("status %+v", h.model.status)
	}
}

func TestOpenExternalImageGoesToTheBrowser(t *testing.T) {
	h := imageHarness(t, "![badge]("+trackingPixel+")")
	h.openCartWithImages()

	h.deliver(h.press("i"))

	if !reflect.DeepEqual(h.opened, []string{trackingPixel}) || len(h.provider.imageCalls) != 0 {
		t.Fatalf("opened %v, downloads %v; want the link in the browser and no download", h.opened, h.provider.imageCalls)
	}
}

func TestOpenImageWithoutImages(t *testing.T) {
	h := imageHarness(t, "Just text.")
	h.openCartWithImages()

	h.press("i")

	if h.model.status.text != "No image on screen" || len(h.opened) != 0 {
		t.Fatalf("status %+v, opened %v", h.model.status, h.opened)
	}

	h.press("2")
	h.press("i")

	if h.model.status.text != "No image on screen" {
		t.Fatalf("discussions status %+v", h.model.status)
	}
}

func TestUnusableImageHasNothingToOpen(t *testing.T) {
	h := imageHarness(t, "![inline](data:image/png;base64,AAAA)")
	h.openCartWithImages()
	requireView(t, h.model, "▣ inline (not shown)")

	h.press("i")

	if h.model.status.text != "This image has no link to open" || len(h.opened) != 0 {
		t.Fatalf("status %+v, opened %v", h.model.status, h.opened)
	}
}

func TestChooseProtocol(t *testing.T) {
	tests := []struct {
		name     string
		mode     string
		herdr    bool
		kittyOK  bool
		detected tea.ImageProtocol
		want     imageProtocol
	}{
		{name: "kitty or Ghostty", mode: ImagesAuto, detected: tea.ImageProtocolKitty, want: protocolKitty},
		{name: "herdr answering the Kitty query", mode: ImagesAuto, herdr: true, kittyOK: true, detected: tea.ImageProtocolHalfBlocks, want: protocolKitty},
		{name: "herdr with Kitty graphics off", mode: ImagesAuto, herdr: true, detected: tea.ImageProtocolHalfBlocks, want: protocolHalfBlocks},
		{name: "another terminal answering the query", mode: ImagesAuto, kittyOK: true, detected: tea.ImageProtocolHalfBlocks, want: protocolHalfBlocks},
		{name: "iTerm2 outside herdr", mode: ImagesAuto, detected: tea.ImageProtocolITerm2, want: protocolHalfBlocks},
		{name: "Sixel terminal", mode: ImagesAuto, detected: tea.ImageProtocolSixel, want: protocolHalfBlocks},
		{name: "half blocks forced", mode: ImagesHalfBlocks, herdr: true, kittyOK: true, detected: tea.ImageProtocolKitty, want: protocolHalfBlocks},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := chooseProtocol(tt.mode, tt.herdr, tt.kittyOK, tt.detected); got != tt.want {
				t.Errorf("chooseProtocol() = %v, want %v", got, tt.want)
			}
		})
	}
}

func kittyHarness(t *testing.T, description string, notes ...string) *harness {
	t.Helper()
	h := imageHarness(t, description, notes...)
	h.model.images.herdr = true
	h.send(uv.KittyGraphicsEvent{Options: kitty.Options{ID: 7577}, Payload: []byte("OK")})
	h.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks, CellWidth: 8, CellHeight: 16})

	return h
}

func TestDetectionDefaultsToHalfBlocks(t *testing.T) {
	h := imageHarness(t, imageDescriptor)

	if h.model.images.protocol != protocolHalfBlocks {
		t.Fatalf("protocol before any answer %v, want half blocks", h.model.images.protocol)
	}

	if countMsgs[tea.Msg](runCmd(h.model.images.requestSupport())) != 0 {
		t.Fatal("the terminal check was requested twice")
	}

	h.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks, CellWidth: 9, CellHeight: 18})

	if h.model.images.protocol != protocolHalfBlocks || h.model.images.cellW != 9 || h.model.images.cellH != 18 {
		t.Fatalf("after a silent terminal: %+v", h.model.images)
	}
}

func TestDetectionIgnoresAnErrorReply(t *testing.T) {
	h := imageHarness(t, imageDescriptor)
	h.model.images.herdr = true
	h.send(uv.KittyGraphicsEvent{Options: kitty.Options{ID: 7577}, Payload: []byte("ENOTSUPPORTED:no graphics")})
	h.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks, CellWidth: 8, CellHeight: 16})

	if h.model.images.protocol != protocolHalfBlocks {
		t.Fatal("an error reply chose Kitty")
	}
}

var uploadOptions = regexp.MustCompile(`\x1b_G([^;\x1b]*)`)

func rawOutput(msgs []tea.Msg) string {
	var out strings.Builder

	for _, msg := range msgs {
		if raw, ok := msg.(tea.RawMsg); ok {
			out.WriteString(fmt.Sprint(raw.Msg))
		}
	}

	return out.String()
}

func TestKittyUploadsPlacesAndDeletes(t *testing.T) {
	h := kittyHarness(t, imageDescriptor)

	if h.model.images.protocol != protocolKitty {
		t.Fatal("a herdr pane answering OK did not choose Kitty")
	}

	pending := h.openCartWithImages()
	uploaded := rawOutput(h.send(pending[0]))

	options := uploadOptions.FindStringSubmatch(uploaded)

	if options == nil || !strings.Contains(options[1], "U=1") || !strings.Contains(options[1], "a=T") || !strings.Contains(options[1], "i=16") {
		t.Fatalf("upload %q, want a virtual placement of image 16", uploaded[:min(len(uploaded), 80)])
	}

	view := h.model.View().Content

	if got := strings.Count(view, string(kitty.Placeholder)); got == 0 || !strings.Contains(view, "\x1b[38;5;16m") {
		t.Fatalf("view has %d placeholder cells, want the image drawn with id 16 in the foreground", got)
	}

	if again := rawOutput(h.send(tea.WindowSizeMsg{Width: 140, Height: 40})); again != "" {
		t.Fatalf("an unchanged layout uploaded again: %q", again[:min(len(again), 40)])
	}

	deleted := rawOutput(h.press("esc"))

	if !strings.Contains(deleted, "a=d") || !strings.Contains(deleted, "i=16") {
		t.Fatalf("closing the detail sent %q, want the image deleted", deleted)
	}
}

func TestKittyResizeReplacesTheUpload(t *testing.T) {
	h := kittyHarness(t, imageDescriptor)
	h.send(h.openCartWithImages()[0])

	out := rawOutput(h.send(tea.WindowSizeMsg{Width: 60, Height: 40}))

	if !strings.Contains(out, "a=d") || !strings.Contains(out, "i=17") {
		t.Fatalf("resize sent %q, want the old upload deleted and a new one", out[:min(len(out), 120)])
	}
}

func TestQuitDeletesKittyImages(t *testing.T) {
	h := kittyHarness(t, imageDescriptor)
	h.send(h.openCartWithImages()[0])

	msg := h.model.quit()()
	steps := reflect.ValueOf(msg)

	if steps.Kind() != reflect.Slice || steps.Len() != 2 {
		t.Fatalf("quit = %T, want a sequence of the deletes and quit", msg)
	}

	first := steps.Index(0).Interface().(tea.Cmd)()
	raw, ok := first.(tea.RawMsg)

	if !ok || !strings.Contains(fmt.Sprint(raw.Msg), "a=d") {
		t.Fatalf("first step %#v, want the deletes", first)
	}

	if _, ok := steps.Index(1).Interface().(tea.Cmd)().(tea.QuitMsg); !ok {
		t.Fatal("second step is not quit")
	}

	if rawOutput(h.send(tea.WindowSizeMsg{Width: 140, Height: 40})) != "" {
		t.Fatal("images uploaded again after quit")
	}
}

func TestKittyNoteImagesInDiscussions(t *testing.T) {
	h := kittyHarness(t, "No images.", "Avatar ![avatar](/uploads/fedcba9876543210fedcba9876543210/avatar.png)")
	uploaded := rawOutput(h.send(h.openCartWithImages()[0]))

	if !strings.Contains(uploaded, "i=16") {
		t.Fatalf("note image not uploaded: %q", uploaded[:min(len(uploaded), 60)])
	}

	h.press("2")
	view := h.model.View().Content

	if !strings.Contains(view, string(kitty.Placeholder)) || !strings.Contains(view, "\x1b[38;5;16m") {
		t.Fatal("note image not drawn with placeholders")
	}
}

func TestImagesFitASmallPane(t *testing.T) {
	h := imageHarness(t, imageDescriptor, "Thumb ![shot]("+cartScreenshot+")")
	h.deliver(h.openCartWithImages())

	for _, size := range []tea.WindowSizeMsg{{Width: 40, Height: 12}, {Width: 20, Height: 8}, {Width: 140, Height: 9}} {
		h.send(size)

		for _, section := range []string{"1", "2"} {
			h.press(section)
			lines := strings.Split(h.model.View().Content, "\n")

			if len(lines) > size.Height {
				t.Errorf("%dx%d section %s: %d lines", size.Width, size.Height, section, len(lines))
			}

			// The header's tab line and the footer hints overflow narrow panes already; the body must not.
			body := lines[detailHeaderLines:max(len(lines)-footerLines, detailHeaderLines)]

			for i, line := range body {
				if w := ansiWidth(line); w > size.Width {
					t.Errorf("%dx%d section %s line %d is %d wide", size.Width, size.Height, section, i, w)
				}
			}
		}
	}
}

var onlyGraphicsCommands = regexp.MustCompile(`^(\x1b_G[a-zA-Z0-9=,]*;[A-Za-z0-9+/=]*\x1b\\)+$`)

func TestProviderTextCannotPlaceImages(t *testing.T) {
	hostileAlt := "x" + injected + "\U0010EEEE\u0305\u0305"
	description := "Text" + injected + "\U0010EEEE\u0305\u030D\n\n<img alt=\"" + hostileAlt + "\" src=\"/uploads/0123456789abcdef0123456789abcdef/totals.png\">\n\n<img alt=\"" + hostileAlt + "\" src=\"" + trackingPixel + injected + "\">"
	h := kittyHarness(t, description, "note \U0010EEEE\u0305 "+injected+" <img alt=\"a"+injected+"\" src=\""+cartScreenshot+"\">")
	pending := h.openCartWithImages()
	uploads := rawOutput(h.send(pending[0]))

	if !onlyGraphicsCommands.MatchString(uploads) {
		t.Fatalf("uploads are not just graphics commands with base64 pixels: %q", uploads[:min(len(uploads), 120)])
	}

	picture, _ := h.model.images.cache.Get(cartScreenshot)
	areas := map[string][2]int{}
	descCols, descRows := h.model.descriptionImageArea()
	noteCols, noteRows := h.model.noteImageArea()
	areas["1"] = [2]int{descCols, descRows}
	areas["2"] = [2]int{noteCols, noteRows}

	for _, section := range []string{"1", "2"} {
		h.press(section)
		view := h.model.View().Content
		requireOnlyCSI(t, "section "+section, view)
		cols, rows := h.model.imageBox(picture, areas[section][0], areas[section][1])

		if got := strings.Count(view, string(kitty.Placeholder)); got != cols*rows {
			t.Errorf("section %s has %d placeholder cells, want only the %d of the fetched image", section, got, cols*rows)
		}
	}
}

func ansiWidth(line string) int {
	return ansi.StringWidth(line)
}

func TestPlainDescriptionShowsImagesAsAltText(t *testing.T) {
	got := plainDescription("## Fix\n\nSee ![Cart  totals](/uploads/x/a.png) and <img src=\"https://github.com/a.png\">.")

	if got != "Fix See ▣ Cart totals and ▣." {
		t.Errorf("plainDescription() = %q", got)
	}
}

func TestSystemFileOpenerNeedsAnAbsolutePath(t *testing.T) {
	if err := SystemFileOpener()("images/a.png"); err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Errorf("relative path error = %v", err)
	}
}

func TestOldImageFilesArePruned(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "0000000000000000.png")

	if err := os.WriteFile(old, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	path, err := writeImageFile(dir, cartScreenshot, images.Picture{Data: []byte("png"), Format: "png"}, time.Now().Add(imageFileMaxAge+time.Hour))

	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("a file older than a day was kept: %v", err)
	}

	if data, _ := os.ReadFile(path); string(data) != "png" {
		t.Errorf("new file holds %q", data)
	}
}
