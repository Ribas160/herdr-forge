package demo

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

// Pictures are drawn on a coarse grid and scaled up, so they stay sharp as half blocks: one grid square is half
// a terminal cell at the natural size of 10×20 pixels per cell.
const (
	gridWidth   = 48
	gridHeight  = 32
	gridScale   = 10
	bannerWidth = 64
	bannerRows  = 16
)

type rect struct {
	x0, y0, x1, y1 int
	fill           color.RGBA
}

var (
	base     = rgb(0x1e1e2e)
	surface0 = rgb(0x313244)
	surface1 = rgb(0x45475a)
	surface2 = rgb(0x585b70)
	overlay0 = rgb(0x6c7086)
	text     = rgb(0xcdd6f4)
	subtext  = rgb(0xa6adc8)
	blue     = rgb(0x89b4fa)
	green    = rgb(0xa6e3a1)
	red      = rgb(0xf38ba8)
	mauve    = rgb(0xcba6f7)
	teal     = rgb(0x94e2d5)
)

// checkoutPicture is a made-up checkout summary: three items, a removed promo code struck through, the total.
func checkoutPicture() []byte {
	return drawPicture(gridWidth, gridHeight, []rect{
		{3, 2, 45, 30, surface0},
		{5, 4, 21, 6, blue},
		{5, 9, 21, 11, text}, {36, 9, 43, 11, subtext},
		{5, 13, 17, 15, text}, {37, 13, 43, 15, subtext},
		{5, 17, 24, 19, text}, {36, 17, 43, 19, subtext},
		{5, 21, 18, 23, surface2}, {38, 21, 43, 23, surface2}, {4, 22, 44, 23, red},
		{5, 25, 43, 26, overlay0},
		{5, 27, 13, 29, text}, {33, 27, 43, 29, green},
	})
}

// wishlistPicture is a made-up share dialog: a title, the link, two switches and a button.
func wishlistPicture() []byte {
	return drawPicture(gridWidth, gridHeight, []rect{
		{6, 2, 42, 30, surface0},
		{9, 5, 25, 7, mauve},
		{9, 10, 39, 14, surface1}, {11, 11, 31, 13, teal},
		{9, 16, 23, 18, subtext}, {33, 16, 39, 18, green}, {37, 16, 39, 18, text},
		{9, 20, 20, 22, subtext}, {33, 20, 39, 22, surface2}, {33, 20, 35, 22, overlay0},
		{27, 25, 39, 28, blue},
	})
}

// bannerPicture is a made-up promo banner (the binary file in the Changes showcase): a headline, two lines of
// text and a coupon badge.
func bannerPicture() []byte {
	return drawPicture(bannerWidth, bannerRows, []rect{
		{1, 1, 63, 15, surface0},
		{4, 3, 26, 6, mauve},
		{4, 8, 36, 10, text},
		{4, 11, 20, 13, subtext},
		{46, 3, 60, 13, green}, {49, 6, 57, 10, base},
	})
}

func drawPicture(width, height int, rects []rect) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width*gridScale, height*gridScale))
	draw.Draw(img, img.Bounds(), image.NewUniform(base), image.Point{}, draw.Src)

	for _, r := range rects {
		area := image.Rect(r.x0*gridScale, r.y0*gridScale, r.x1*gridScale, r.y1*gridScale)
		draw.Draw(img, area, image.NewUniform(r.fill), image.Point{}, draw.Src)
	}

	var out bytes.Buffer

	if err := png.Encode(&out, img); err != nil {
		return nil
	}

	return out.Bytes()
}

func rgb(hex uint32) color.RGBA {
	return color.RGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 0xff}
}
