package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
)

type kittyKey struct {
	url        string
	cols, rows int
}

// kittyUploads tracks the images sent to the terminal: one upload per picture and box size, as the
// placement's cell size is fixed at upload.
type kittyUploads struct {
	ids  map[kittyKey]int
	next int
}

func newKittyUploads() kittyUploads {
	return kittyUploads{ids: map[kittyKey]int{}, next: images.FirstKittyID}
}

func (k *kittyUploads) assign(key kittyKey) int {
	id := k.next
	k.ids[key] = id
	k.next++

	if k.next > images.LastKittyID {
		k.next = images.FirstKittyID
	}

	return id
}

// syncKitty uploads the pictures the open detail shows and deletes the ones it no longer shows, so the
// terminal never keeps images of a closed detail. New uploads redraw the description with their placeholders.
func (m *Model) syncKitty() tea.Cmd {
	if m.images.closed {
		return nil
	}

	cmd, uploaded := m.updateKittyUploads()

	if uploaded {
		m.relayoutImages()
	}

	return cmd
}

func (m *Model) updateKittyUploads() (tea.Cmd, bool) {
	var needed []kittyNeed

	if m.images.protocol == protocolKitty {
		needed = m.kittyNeeds()
	}

	var cmds []tea.Cmd

	for key, id := range m.images.kitty.ids {
		if !slices.ContainsFunc(needed, func(n kittyNeed) bool { return n.key == key }) {
			delete(m.images.kitty.ids, key)
			cmds = append(cmds, tea.Raw(images.KittyDelete(id)))
		}
	}

	uploaded := false

	for _, need := range needed {
		if _, ok := m.images.kitty.ids[need.key]; !ok {
			cmds = append(cmds, m.kittyUpload(need))
			uploaded = true
		}
	}

	return tea.Batch(cmds...), uploaded
}

type kittyNeed struct {
	key     kittyKey
	picture images.Picture
}

func (m *Model) kittyUpload(need kittyNeed) tea.Cmd {
	id := m.images.kitty.assign(need.key)
	img, cellW, cellH := need.picture.Image, m.images.cellW, m.images.cellH

	return func() tea.Msg {
		return tea.RawMsg{Msg: images.KittyUpload(img, id, need.key.cols, need.key.rows, cellW, cellH)}
	}
}

func (m *Model) kittyNeeds() []kittyNeed {
	if m.screen != screenDetail || m.detail == nil || m.detail.data == nil {
		return nil
	}

	var needed []kittyNeed
	descriptionCols, descriptionRows := m.descriptionImageArea()
	needed = m.appendKittyNeeds(needed, m.detail.data.Description, descriptionCols, descriptionRows)
	noteCols, noteRows := m.noteImageArea()

	for _, thread := range m.detail.data.Threads {
		for _, note := range thread.Notes {
			needed = m.appendKittyNeeds(needed, note.Body, noteCols, noteRows)
		}
	}

	return m.appendChangesImage(needed)
}

// appendChangesImage adds the binary image Changes shows, in the box binaryLines draws it in.
func (m *Model) appendChangesImage(needed []kittyNeed) []kittyNeed {
	ref, ok := m.currentImage()

	if !ok || m.detail.section != sectionChanges || ref.source.Kind != forge.ImageFetch {
		return needed
	}

	picture, loaded := m.images.cache.Get(ref.source.URL)

	if !loaded {
		return needed
	}

	layout := m.changesLayout(m.detailBodyHeight())
	maxCols, maxRows := m.binaryImageArea(layout.diffWidth, layout.content)
	cols, rows := m.imageBox(picture, maxCols, maxRows)
	key := kittyKey{url: ref.source.URL, cols: cols, rows: rows}

	if slices.ContainsFunc(needed, func(n kittyNeed) bool { return n.key == key }) {
		return needed
	}

	return append(needed, kittyNeed{key: key, picture: picture})
}

func (m *Model) appendKittyNeeds(needed []kittyNeed, body string, maxCols, maxRows int) []kittyNeed {
	for _, part := range m.docParts(body) {
		if part.image == nil || part.image.source.Kind != forge.ImageFetch {
			continue
		}

		picture, ok := m.images.cache.Get(part.image.source.URL)

		if !ok {
			continue
		}

		cols, rows := m.imageBox(picture, maxCols, maxRows)
		key := kittyKey{url: part.image.source.URL, cols: cols, rows: rows}

		if !slices.ContainsFunc(needed, func(n kittyNeed) bool { return n.key == key }) {
			needed = append(needed, kittyNeed{key: key, picture: picture})
		}
	}

	return needed
}

// kittyDeleteAll is what quit sends before the program ends.
func (m *Model) kittyDeleteAll() string {
	var deletes strings.Builder

	for key, id := range m.images.kitty.ids {
		deletes.WriteString(images.KittyDelete(id))
		delete(m.images.kitty.ids, key)
	}

	return deletes.String()
}
