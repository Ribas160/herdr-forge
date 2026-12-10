package ui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
)

const (
	ImagesAuto       = "auto"
	ImagesHalfBlocks = "halfblocks"
	ImagesOff        = "off"

	maxImagesPerDetail = 20
	imageCacheBytes    = 96 << 20
	imageFetchWorkers  = 3
	renderedImageLimit = 64
	kittyReplyOK       = "OK"
)

// ImageConfig says how images are drawn and opened. Mode is auto (Kitty graphics when the terminal draws
// them, else half blocks), halfblocks or off (nothing is fetched). Herdr marks a herdr pane: its emulator
// (libghostty-vt) draws Kitty Unicode placeholders whenever it answers the Kitty query.
type ImageConfig struct {
	Mode     string
	Herdr    bool
	Dir      string
	OpenFile func(string) error
}

type imageProtocol int

const (
	protocolHalfBlocks imageProtocol = iota
	protocolKitty
)

type imageState struct {
	mode      string
	herdr     bool
	dir       string
	openFile  func(string) error
	protocol  imageProtocol
	kittyOK   bool
	cellW     int
	cellH     int
	cache     *images.Cache
	loading   []string
	failed    map[string]error
	workers   chan struct{}
	rendered  map[renderKey][]string
	kitty     kittyUploads
	requested bool
	closed    bool
}

type renderKey struct {
	url        string
	cols, rows int
	background string
}

type imageResult struct {
	url     string
	picture images.Picture
}

func newImageState(cfg ImageConfig) imageState {
	mode := cfg.Mode

	if mode == "" {
		mode = ImagesAuto
	}

	return imageState{
		mode:     mode,
		herdr:    cfg.Herdr,
		dir:      cfg.Dir,
		openFile: cfg.OpenFile,
		cellW:    images.DefaultCellWidth,
		cellH:    images.DefaultCellHeight,
		cache:    images.NewCache(imageCacheBytes),
		failed:   map[string]error{},
		workers:  make(chan struct{}, imageFetchWorkers),
		rendered: map[renderKey][]string{},
		kitty:    newKittyUploads(),
	}
}

// requestSupport asks Bubble Tea to check the terminal once; it answers within a second even when the
// terminal stays silent.
func (s *imageState) requestSupport() tea.Cmd {
	if s.mode != ImagesAuto || s.requested {
		return nil
	}

	s.requested = true

	return tea.RequestImageSupport
}

func (s *imageState) handleKittyReply(msg uv.KittyGraphicsEvent) {
	if string(msg.Payload) == kittyReplyOK {
		s.kittyOK = true
	}
}

// handleSupport takes Bubble Tea's terminal check: Kitty when Bubble Tea itself picked it (kitty, Ghostty) or
// a herdr pane answered the Kitty query; half blocks otherwise, also when the terminal never answered.
func (s *imageState) handleSupport(msg tea.ImageSupportMsg) {
	s.cellW, s.cellH = msg.CellWidth, msg.CellHeight
	s.protocol = chooseProtocol(s.mode, s.herdr, s.kittyOK, msg.Protocol)
	clear(s.rendered)
}

func chooseProtocol(mode string, herdr, kittyOK bool, detected tea.ImageProtocol) imageProtocol {
	if mode != ImagesAuto {
		return protocolHalfBlocks
	}

	if detected == tea.ImageProtocolKitty || (herdr && kittyOK) {
		return protocolKitty
	}

	return protocolHalfBlocks
}

func imageSlot(link string) slot {
	return slot("image:" + link)
}

func (s *imageState) isLoading(link string) bool {
	return slices.Contains(s.loading, link)
}

func (s *imageState) known(link string) bool {
	_, cached := s.cache.Get(link)
	_, failed := s.failed[link]

	return cached || failed || s.isLoading(link)
}

func (s *imageState) forget(link string) {
	s.loading = slices.DeleteFunc(s.loading, func(l string) bool { return l == link })
}

func (s *imageState) reset() {
	s.loading = nil
	clear(s.failed)
}

func (m *Model) fetchImages() tea.Cmd {
	if m.images.mode == ImagesOff || m.detail == nil || m.detail.data == nil {
		return nil
	}

	var cmds []tea.Cmd

	for _, link := range m.detail.fetchable {
		if !m.images.known(link) {
			cmds = append(cmds, m.fetchImage(link))
		}
	}

	return tea.Batch(cmds...)
}

func (m *Model) fetchImage(link string) tea.Cmd {
	m.images.loading = append(m.images.loading, link)
	provider, ref, workers := m.provider, m.detail.ref, m.images.workers
	fetch := func(ctx context.Context) (imageResult, error) {
		select {
		case workers <- struct{}{}:
		case <-ctx.Done():
			return imageResult{url: link}, ctx.Err()
		}

		defer func() { <-workers }()

		data, err := provider.FetchImage(ctx, ref, link, images.MaxBytes)

		if err != nil {
			return imageResult{url: link}, err
		}

		picture, err := images.Decode(data)

		return imageResult{url: link, picture: picture}, err
	}

	return issue(m.requests, imageSlot(link), fetch)
}

func (m *Model) handleImage(res response[imageResult]) {
	link := res.value.url
	m.images.forget(link)

	if res.err != nil {
		m.images.failed[link] = res.err
	} else {
		m.images.cache.Put(link, res.value.picture)
	}

	m.relayoutImages()
}

func (m *Model) relayoutImages() {
	if m.detail == nil || m.detail.data == nil {
		return
	}

	m.detail.descriptionWidth = 0
	m.layoutDetail()
}

func (m *Model) retryFailedImages() {
	if m.detail == nil {
		return
	}

	for _, link := range m.detail.fetchable {
		delete(m.images.failed, link)
	}
}

// fetchableImages lists the downloadable images of a detail once, in reading order, at most
// maxImagesPerDetail; the rest stay placeholders.
func (m *Model) fetchableImages(detail forge.Detail) []string {
	var links []string

	for _, body := range detailBodies(detail) {
		for _, part := range m.docParts(body) {
			if part.image == nil || part.image.source.Kind != forge.ImageFetch || slices.Contains(links, part.image.source.URL) {
				continue
			}

			links = append(links, part.image.source.URL)
		}
	}

	return links[:min(len(links), maxImagesPerDetail)]
}

func detailBodies(detail forge.Detail) []string {
	bodies := []string{detail.Description}

	for _, thread := range detail.Threads {
		for _, note := range thread.Notes {
			bodies = append(bodies, note.Body)
		}
	}

	return bodies
}

func (m *Model) docParts(body string) []docPart {
	if parts, ok := m.detail.parts[body]; ok {
		return parts
	}

	parts := splitDoc(body, func(src string) forge.ImageSource {
		return m.provider.ImageSource(m.detail.ref, src)
	})
	m.detail.parts[body] = parts

	return parts
}

func splitDoc(body string, resolve func(string) forge.ImageSource) []docPart {
	var parts []docPart

	for _, segment := range images.Split(body) {
		if segment.Image == nil {
			parts = append(parts, docPart{text: segment.Text})

			continue
		}

		alt := strings.Join(strings.Fields(segment.Image.Alt), " ")
		parts = append(parts, docPart{image: &imageRef{alt: alt, source: resolve(segment.Image.Src)}})
	}

	return parts
}

func hasImages(parts []docPart) bool {
	return slices.ContainsFunc(parts, func(part docPart) bool { return part.image != nil })
}
