package images

import (
	"fmt"
	"image"
	"image/color"
	"strings"
)

const (
	upperHalf = "▀"
	lowerHalf = "▄"
	// opaque is the alpha from which a half-cell pixel is drawn instead of showing the background.
	opaque = 0x80
)

// HalfBlocks draws img in cols×rows cells, two pixels per cell: the upper one in the foreground of ▀, the
// lower one in its background. Transparent pixels show bg (nil: the terminal's own background). Every line
// ends with an SGR reset and holds nothing but text and SGR colours.
func HalfBlocks(img image.Image, cols, rows int, bg color.Color) []string {
	if img == nil || cols <= 0 || rows <= 0 {
		return nil
	}

	pixels := resize(img, cols, rows*2)
	lines := make([]string, 0, rows)

	for y := range rows {
		lines = append(lines, halfBlockLine(pixels, y*2, cols, bg))
	}

	return lines
}

func halfBlockLine(pixels *image.NRGBA, y, cols int, bg color.Color) string {
	var line strings.Builder

	for x := range cols {
		line.WriteString(halfBlockCell(pixels.NRGBAAt(x, y), pixels.NRGBAAt(x, y+1), bg))
	}

	line.WriteString("\x1b[m")

	return line.String()
}

func halfBlockCell(top, bottom color.NRGBA, bg color.Color) string {
	topShown, bottomShown := top.A >= opaque, bottom.A >= opaque

	switch {
	case topShown && bottomShown:
		return foreground(top) + background(bottom) + upperHalf
	case topShown:
		return foreground(top) + background(bg) + upperHalf
	case bottomShown:
		return foreground(bottom) + background(bg) + lowerHalf
	}

	return "\x1b[39m" + background(bg) + " "
}

func foreground(c color.Color) string {
	r, g, b := rgb(c)

	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b)
}

func background(c color.Color) string {
	if c == nil {
		return "\x1b[49m"
	}

	r, g, b := rgb(c)

	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r, g, b)
}

func rgb(c color.Color) (uint8, uint8, uint8) {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)

	return n.R, n.G, n.B
}
