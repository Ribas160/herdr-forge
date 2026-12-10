package images

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const (
	MaxBytes  = 10 << 20
	MaxSide   = 8000
	MaxPixels = 40_000_000
	// maxDisplaySide bounds the copy kept for drawing; no box needs more pixels than this.
	maxDisplaySide = 2048
)

var (
	ErrTooLarge    = errors.New("image too large")
	ErrUnsupported = errors.New("unsupported image format")
)

// Picture is a decoded image: Image is a display copy at most maxDisplaySide pixels a side, Data the original
// bytes for opening it full size, Format the decoder's name (png, jpeg, gif, webp, bmp, tiff).
type Picture struct {
	Image  image.Image
	Data   []byte
	Format string
	Width  int
	Height int
}

// Decode checks the size and dimensions before decoding, so a small file announcing a huge image (a
// decompression bomb) is refused without allocating its pixels. GIFs show their first frame.
func Decode(data []byte) (Picture, error) {
	if len(data) > MaxBytes {
		return Picture{}, ErrTooLarge
	}

	config, format, err := image.DecodeConfig(bytes.NewReader(data))

	if err != nil {
		return Picture{}, ErrUnsupported
	}

	if err := checkDimensions(config.Width, config.Height); err != nil {
		return Picture{}, err
	}

	img, _, err := image.Decode(bytes.NewReader(data))

	if err != nil {
		return Picture{}, fmt.Errorf("decode %s: %w", format, err)
	}

	return Picture{Image: displayCopy(img), Data: data, Format: format, Width: config.Width, Height: config.Height}, nil
}

func checkDimensions(width, height int) error {
	if width <= 0 || height <= 0 {
		return ErrUnsupported
	}

	if width > MaxSide || height > MaxSide || width*height > MaxPixels {
		return fmt.Errorf("%w: %d×%d", ErrTooLarge, width, height)
	}

	return nil
}

func displayCopy(img image.Image) image.Image {
	bounds := img.Bounds()
	scale := min(1, float64(maxDisplaySide)/float64(bounds.Dx()), float64(maxDisplaySide)/float64(bounds.Dy()))

	if scale >= 1 {
		return img
	}

	return resize(img, max(int(float64(bounds.Dx())*scale), 1), max(int(float64(bounds.Dy())*scale), 1))
}

func resize(img image.Image, width, height int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(out, out.Bounds(), img, img.Bounds(), draw.Src, nil)

	return out
}

// Cost is what the picture takes in memory: its bytes plus the display copy's pixels.
func (p Picture) Cost() int64 {
	if p.Image == nil {
		return int64(len(p.Data))
	}

	bounds := p.Image.Bounds()

	return int64(len(p.Data)) + int64(bounds.Dx())*int64(bounds.Dy())*4
}

// Extension is the file extension for opening the original bytes; it comes from the decoder, never from the URL.
func (p Picture) Extension() string {
	if p.Format == "jpeg" {
		return ".jpg"
	}

	return "." + p.Format
}
