package images

import (
	"image"
	"image/color"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/charmbracelet/x/exp/teatest/v2"
)

var sgrOnly = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestHalfBlocksGolden(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))

	for y := range 4 {
		for x := range 4 {
			img.Set(x, y, color.NRGBA{R: uint8(x * 80), G: uint8(y * 80), B: 40, A: 255})
		}
	}

	img.Set(3, 3, color.NRGBA{})
	img.Set(0, 3, color.NRGBA{})
	img.Set(0, 2, color.NRGBA{})

	lines := HalfBlocks(img, 4, 2, nil)
	teatest.RequireEqualOutput(t, []byte(strings.Join(lines, "\n")))

	for _, line := range lines {
		if ansi.StringWidth(line) != 4 || sgrOnly.ReplaceAllString(line, "") == line {
			t.Errorf("line %q: width %d, want 4 cells of SGR-coloured text", line, ansi.StringWidth(line))
		}

		if rest := sgrOnly.ReplaceAllString(line, ""); strings.ContainsRune(rest, '\x1b') {
			t.Errorf("non-SGR escape in %q", line)
		}
	}
}

func TestHalfBlocksTransparencyShowsTheBackground(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 2))
	lines := HalfBlocks(img, 1, 1, color.NRGBA{R: 1, G: 2, B: 3, A: 255})

	if lines[0] != "\x1b[39m\x1b[48;2;1;2;3m \x1b[m" {
		t.Errorf("transparent cell = %q", lines[0])
	}

	if HalfBlocks(nil, 1, 1, nil) != nil || HalfBlocks(img, 0, 1, nil) != nil {
		t.Error("nothing to draw should give no lines")
	}
}

func TestKittyPlaceholders(t *testing.T) {
	lines := KittyPlaceholders(42, 3, 2, nil)

	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(lines))
	}

	for row, line := range lines {
		if !strings.HasPrefix(line, "\x1b[38;5;42m\x1b[49m") || !strings.HasSuffix(line, "\x1b[m") {
			t.Errorf("row %d = %q, want the id as 256-colour foreground and a reset", row, line)
		}

		cells := []rune(sgrOnly.ReplaceAllString(line, ""))

		if len(cells) != 9 {
			t.Fatalf("row %d has %d runes, want 3 cells of placeholder + row + column", row, len(cells))
		}

		for col := range 3 {
			cell := cells[col*3 : col*3+3]

			if cell[0] != kitty.Placeholder || cell[1] != kitty.Diacritic(row) || cell[2] != kitty.Diacritic(col) {
				t.Errorf("cell %d,%d = %U", row, col, cell)
			}
		}

		if ansi.StringWidth(line) != 3 {
			t.Errorf("row %d is %d cells wide, want 3", row, ansi.StringWidth(line))
		}
	}

	if bg := KittyPlaceholders(16, 1, 1, color.NRGBA{R: 9, A: 255})[0]; !strings.Contains(bg, "\x1b[48;2;9;0;0m") {
		t.Errorf("background not kept: %q", bg)
	}
}

var apcPattern = regexp.MustCompile(`\x1b_G([^;\x1b]*)(?:;([^\x1b]*))?\x1b\\`)

func TestKittyUploadChunksAPNGVirtualPlacement(t *testing.T) {
	noisy := image.NewNRGBA(image.Rect(0, 0, 200, 120))

	noise := rand.New(rand.NewPCG(1, 2))

	for i := range noisy.Pix {
		noisy.Pix[i] = uint8(noise.Uint32())
	}

	upload := KittyUpload(noisy, 77, 20, 6, 10, 20)
	chunks := apcPattern.FindAllStringSubmatch(upload, -1)

	if len(chunks) < 2 || apcPattern.ReplaceAllString(upload, "") != "" {
		t.Fatalf("upload is %d APC chunks with %q left over, want several chunks and nothing else", len(chunks), apcPattern.ReplaceAllString(upload, ""))
	}

	first := chunks[0][1]

	for _, want := range []string{"a=T", "i=77", "f=100", "U=1", "c=20", "r=6", "q=2", "m=1"} {
		if !strings.Contains(","+first+",", ","+want+",") {
			t.Errorf("first chunk options %q miss %s", first, want)
		}
	}

	for i, chunk := range chunks {
		if len(chunk[2]) > kitty.MaxChunkSize {
			t.Errorf("chunk %d carries %d bytes, more than %d", i, len(chunk[2]), kitty.MaxChunkSize)
		}

		wantMore := "m=1"

		if i == len(chunks)-1 {
			wantMore = "m=0"
		}

		if i > 0 && !strings.Contains(chunk[1], wantMore) {
			t.Errorf("chunk %d options %q, want %s", i, chunk[1], wantMore)
		}
	}
}

func TestKittyUploadScalesToTheBox(t *testing.T) {
	big := uploadPixels(image.NewNRGBA(image.Rect(0, 0, 4000, 2000)), 200, 100)
	small := uploadPixels(image.NewNRGBA(image.Rect(0, 0, 50, 20)), 200, 100)

	if big.Bounds().Dx() != 200 || big.Bounds().Dy() != 100 || small.Bounds().Dx() != 50 {
		t.Errorf("scaled to %v and %v, want 200×100 and the small one unchanged", big.Bounds(), small.Bounds())
	}
}

func TestKittyDelete(t *testing.T) {
	parts := apcPattern.FindStringSubmatch(KittyDelete(77))

	if parts == nil || parts[2] != "" {
		t.Fatalf("KittyDelete() = %q, want one APC without payload", KittyDelete(77))
	}

	for _, want := range []string{"a=d", "d=I", "i=77", "q=2"} {
		if !strings.Contains(","+parts[1]+",", ","+want+",") {
			t.Errorf("delete options %q miss %s", parts[1], want)
		}
	}
}
