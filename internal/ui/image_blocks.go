package ui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
)

const (
	overviewImageRows = 20
	noteImageRows     = 12
	noteImageCols     = 80
)

type docPart struct {
	text  string
	image *imageRef
}

type imageRef struct {
	alt    string
	source forge.ImageSource
}

type imageStatus int

const (
	imageLoaded imageStatus = iota
	imageLoading
	imageFailed
	imageNotLoaded
	imageExternal
	imageBrowserOnly
	imageUnusable
)

// placedImage is an image block in a list of lines: its first line and how many lines it takes, the caption
// being the last.
type placedImage struct {
	ref   imageRef
	start int
	lines int
	width int
}

func (p placedImage) captionLine() int {
	return p.start + p.lines - 1
}

func (p placedImage) visibleIn(top, height int) bool {
	return p.start < top+height && p.start+p.lines > top
}

func (m *Model) imageStatus(ref imageRef) (imageStatus, images.Picture, error) {
	switch ref.source.Kind {
	case forge.ImageExternal:
		return imageExternal, images.Picture{}, nil
	case forge.ImageBrowser:
		return imageBrowserOnly, images.Picture{}, nil
	case forge.ImageUnusable:
		return imageUnusable, images.Picture{}, nil
	}

	link := ref.source.URL

	if picture, ok := m.images.cache.Get(link); ok {
		return imageLoaded, picture, nil
	}

	if m.images.isLoading(link) {
		return imageLoading, images.Picture{}, nil
	}

	if err, ok := m.images.failed[link]; ok {
		return imageFailed, images.Picture{}, err
	}

	return imageNotLoaded, images.Picture{}, nil
}

// imageLines is an image block: the picture (when loaded) in at most maxCols×maxRows cells, then its caption.
func (m *Model) imageLines(ref imageRef, maxCols, maxRows int, bg color.Color) ([]string, []segment) {
	status, picture, err := m.imageStatus(ref)
	caption := m.imageCaption(ref, status, err, maxCols, false)

	if status != imageLoaded {
		return nil, caption
	}

	cols, rows := m.imageBox(picture, maxCols, maxRows)

	return m.pictureLines(ref.source.URL, picture, cols, rows, bg), caption
}

func (m *Model) imageBox(picture images.Picture, maxCols, maxRows int) (int, int) {
	return images.Box(picture.Width, picture.Height, min(maxCols, images.MaxPlaceholderCells), maxRows, m.images.cellW, m.images.cellH)
}

func (m *Model) pictureLines(link string, picture images.Picture, cols, rows int, bg color.Color) []string {
	if m.images.protocol == protocolKitty {
		if id, ok := m.images.kitty.ids[kittyKey{url: link, cols: cols, rows: rows}]; ok {
			return images.KittyPlaceholders(id, cols, rows, bg)
		}
	}

	key := renderKey{url: link, cols: cols, rows: rows, background: fmt.Sprint(bg)}

	if lines, ok := m.images.rendered[key]; ok {
		return lines
	}

	if len(m.images.rendered) >= renderedImageLimit {
		clear(m.images.rendered)
	}

	lines := images.HalfBlocks(picture.Image, cols, rows, bg)
	m.images.rendered[key] = lines

	return lines
}

func (m *Model) imageCaption(ref imageRef, status imageStatus, err error, width int, selected bool) []segment {
	glyph := segment{style: m.styles.dim, text: imageGlyph + " "}

	if selected {
		glyph.style = m.styles.accent
	}

	note := m.imageNote(status, err, selected)
	alt := ref.alt

	if alt == "" {
		alt = "image"
	}

	room := max(width-lipgloss.Width(glyph.text)-lipgloss.Width(note), 1)

	return []segment{glyph, {style: m.styles.subtext, text: ansi.Truncate(alt, room, ellipsis)}, {style: m.styles.dim, text: note}}
}

func (m *Model) imageNote(status imageStatus, err error, selected bool) string {
	note := imageStatusNote(status, err)

	if selected {
		note += " · " + keyText(m.keys.openImage) + " open"
	}

	return note
}

func imageStatusNote(status imageStatus, err error) string {
	switch status {
	case imageLoading:
		return " · loading image…"
	case imageFailed:
		return " · can't load image: " + strings.Join(strings.Fields(err.Error()), " ")
	case imageNotLoaded:
		return " (not loaded)"
	case imageExternal:
		return " (external image)"
	case imageBrowserOnly:
		return " (opens in the browser)"
	case imageUnusable:
		return " (not shown)"
	}

	return ""
}

func (m *Model) renderSegments(segments []segment) string {
	text := ""

	for _, part := range segments {
		text += part.style.Render(part.text)
	}

	return text
}

func (m *Model) selectedCaption(placed placedImage) string {
	status, _, err := m.imageStatus(placed.ref)

	return m.renderSegments(m.imageCaption(placed.ref, status, err, placed.width, true))
}

func firstVisibleImage(placed []placedImage, top, height int) (placedImage, bool) {
	index := slices.IndexFunc(placed, func(p placedImage) bool { return p.visibleIn(top, height) })

	if index < 0 {
		return placedImage{}, false
	}

	return placed[index], true
}
