package images

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

func sample(width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))

	for y := range height {
		for x := range width {
			img.Set(x, y, color.NRGBA{R: uint8(x * 60), G: uint8(y * 120), B: 200, A: 255})
		}
	}

	return img
}

func encoded(t *testing.T, format string, img image.Image) []byte {
	t.Helper()

	var out bytes.Buffer
	var err error

	switch format {
	case "png":
		err = png.Encode(&out, img)
	case "jpeg":
		err = jpeg.Encode(&out, img, nil)
	case "gif":
		err = gif.Encode(&out, img, nil)
	case "bmp":
		err = bmp.Encode(&out, img)
	case "tiff":
		err = tiff.Encode(&out, img, nil)
	}

	if err != nil {
		t.Fatalf("encode %s: %v", format, err)
	}

	return out.Bytes()
}

func TestDecodeFormats(t *testing.T) {
	webp, err := os.ReadFile(filepath.Join("testdata", "tiny.webp"))

	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		format string
		ext    string
		data   []byte
		width  int
		height int
	}{
		{format: "png", ext: ".png", data: encoded(t, "png", sample(4, 2)), width: 4, height: 2},
		{format: "jpeg", ext: ".jpg", data: encoded(t, "jpeg", sample(4, 2)), width: 4, height: 2},
		{format: "gif", ext: ".gif", data: encoded(t, "gif", sample(4, 2)), width: 4, height: 2},
		{format: "bmp", ext: ".bmp", data: encoded(t, "bmp", sample(4, 2)), width: 4, height: 2},
		{format: "tiff", ext: ".tiff", data: encoded(t, "tiff", sample(4, 2)), width: 4, height: 2},
		{format: "webp", ext: ".webp", data: webp, width: 4, height: 2},
	}

	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			picture, err := Decode(tt.data)

			if err != nil {
				t.Fatalf("Decode() error = %v", err)
			}

			if picture.Format != tt.format || picture.Extension() != tt.ext || picture.Width != tt.width || picture.Height != tt.height {
				t.Errorf("Decode() = %s %s %d×%d, want %s %s %d×%d", picture.Format, picture.Extension(), picture.Width, picture.Height, tt.format, tt.ext, tt.width, tt.height)
			}

			if !bytes.Equal(picture.Data, tt.data) || picture.Image.Bounds().Dx() != tt.width {
				t.Errorf("Decode() lost the original bytes or pixels")
			}
		})
	}
}

func TestDecodeWebPPixels(t *testing.T) {
	data, _ := os.ReadFile(filepath.Join("testdata", "tiny.webp"))
	picture, err := Decode(data)

	if err != nil {
		t.Fatal(err)
	}

	r, g, b, _ := picture.Image.At(0, 0).RGBA()

	if r>>8 != 255 || g>>8 != 0 || b>>8 != 0 {
		t.Errorf("top-left pixel = %d,%d,%d, want red", r>>8, g>>8, b>>8)
	}
}

func TestDecodeGIFShowsTheFirstFrame(t *testing.T) {
	first := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})
	second := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})
	second.SetColorIndex(0, 0, 1)

	var out bytes.Buffer

	if err := gif.EncodeAll(&out, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}

	picture, err := Decode(out.Bytes())

	if err != nil {
		t.Fatal(err)
	}

	if r, _, _, _ := picture.Image.At(0, 0).RGBA(); r != 0 {
		t.Errorf("animated GIF shows a later frame")
	}
}

func TestDecodeRejects(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want error
	}{
		{name: "too many bytes", data: make([]byte, MaxBytes+1), want: ErrTooLarge},
		{name: "not an image", data: []byte("<html>sign in</html>"), want: ErrUnsupported},
		{name: "svg", data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), want: ErrUnsupported},
		{name: "empty", data: nil, want: ErrUnsupported},
		{name: "too wide", data: pngHeader(MaxSide+1, 1), want: ErrTooLarge},
		{name: "too many pixels", data: pngHeader(7000, 7000), want: ErrTooLarge},
		{name: "decompression bomb", data: pngHeader(100000, 100000), want: ErrTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Decode(tt.data); !errors.Is(err, tt.want) {
				t.Errorf("Decode() error = %v, want %v", err, tt.want)
			}
		})
	}
}

// pngHeader is a PNG that announces width×height but carries no pixels: DecodeConfig reads only this far.
func pngHeader(width, height int) []byte {
	header := make([]byte, 13)
	binary.BigEndian.PutUint32(header[0:], uint32(width))
	binary.BigEndian.PutUint32(header[4:], uint32(height))
	header[8], header[9] = 8, 6

	chunk := append([]byte("IHDR"), header...)
	out := append([]byte("\x89PNG\r\n\x1a\n"), binary.BigEndian.AppendUint32(nil, uint32(len(header)))...)
	out = append(out, chunk...)

	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(chunk))
}

func TestDecodeKeepsASmallerDisplayCopy(t *testing.T) {
	picture, err := Decode(encoded(t, "png", sample(maxDisplaySide*2, 10)))

	if err != nil {
		t.Fatal(err)
	}

	if got := picture.Image.Bounds(); got.Dx() != maxDisplaySide || got.Dy() != 5 {
		t.Errorf("display copy %v, want %d×5", got, maxDisplaySide)
	}

	if picture.Width != maxDisplaySide*2 {
		t.Errorf("Width = %d, want the original width", picture.Width)
	}
}

func TestBox(t *testing.T) {
	tests := []struct {
		name                       string
		width, height, cols, rows  int
		cellW, cellH, wantC, wantR int
	}{
		{name: "wide screenshot fits the width", width: 1600, height: 900, cols: 80, rows: 30, cellW: 10, cellH: 20, wantC: 80, wantR: 23},
		{name: "tall image fits the height", width: 500, height: 2000, cols: 80, rows: 12, cellW: 10, cellH: 20, wantC: 6, wantR: 12},
		{name: "small image keeps its size", width: 40, height: 40, cols: 80, rows: 12, cellW: 10, cellH: 20, wantC: 4, wantR: 2},
		{name: "tiny icon takes a cell", width: 2, height: 2, cols: 80, rows: 12, cellW: 10, cellH: 20, wantC: 1, wantR: 1},
		{name: "unknown cell size", width: 100, height: 100, cols: 80, rows: 12, wantC: 10, wantR: 5},
		{name: "no room", width: 100, height: 100, cols: 0, rows: 12, wantC: 0, wantR: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cols, rows := Box(tt.width, tt.height, tt.cols, tt.rows, tt.cellW, tt.cellH)

			if cols != tt.wantC || rows != tt.wantR {
				t.Errorf("Box() = %d×%d, want %d×%d", cols, rows, tt.wantC, tt.wantR)
			}
		})
	}
}
