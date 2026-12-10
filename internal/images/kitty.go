package images

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// Kitty image IDs live in the 256-colour foreground of their placeholder cells. 0-15 are left out: some
// renderers write them as the basic SGR colours 30-37/90-97 instead of 38;5;n.
const (
	FirstKittyID = 16
	LastKittyID  = 255
	// MaxPlaceholderCells is the number of row/column diacritics the protocol defines.
	MaxPlaceholderCells = 297
)

// KittyUpload is the APC sequence sending img once as PNG and creating a virtual placement of cols×rows cells
// that placeholder cells show. Its only inputs are pixels and numbers: no provider text can reach it.
func KittyUpload(img image.Image, id, cols, rows, cellW, cellH int) string {
	if cellW <= 0 || cellH <= 0 {
		cellW, cellH = DefaultCellWidth, DefaultCellHeight
	}

	var out bytes.Buffer
	_ = kitty.EncodeGraphics(&out, uploadPixels(img, cols*cellW, rows*cellH), &kitty.Options{
		Action:           kitty.TransmitAndPut,
		ID:               id,
		Quiet:            2,
		Format:           kitty.PNG,
		Transmission:     kitty.Direct,
		VirtualPlacement: true,
		Columns:          cols,
		Rows:             rows,
		Chunk:            true,
	})

	return out.String()
}

func uploadPixels(img image.Image, maxWidth, maxHeight int) image.Image {
	bounds := img.Bounds()
	scale := min(1, float64(maxWidth)/float64(bounds.Dx()), float64(maxHeight)/float64(bounds.Dy()))

	if scale >= 1 {
		return img
	}

	return resize(img, max(int(float64(bounds.Dx())*scale), 1), max(int(float64(bounds.Dy())*scale), 1))
}

// KittyDelete frees an uploaded image and its placements.
func KittyDelete(id int) string {
	options := kitty.Options{Action: kitty.Delete, Delete: kitty.DeleteID, DeleteResources: true, ID: id, Quiet: 2}

	return ansi.KittyGraphics(nil, options.Options()...)
}

// KittyPlaceholders is the text showing image id in cols×rows cells: U+10EEEE with the row and column
// diacritics, its foreground the image id. bg (nil: none) fills transparent parts.
func KittyPlaceholders(id, cols, rows int, bg color.Color) []string {
	lines := make([]string, 0, rows)
	prefix := fmt.Sprintf("\x1b[38;5;%dm", id) + background(bg)

	for row := range min(rows, MaxPlaceholderCells) {
		var line strings.Builder
		line.WriteString(prefix)

		for col := range min(cols, MaxPlaceholderCells) {
			line.WriteRune(kitty.Placeholder)
			line.WriteRune(kitty.Diacritic(row))
			line.WriteRune(kitty.Diacritic(col))
		}

		line.WriteString("\x1b[m")
		lines = append(lines, line.String())
	}

	return lines
}
