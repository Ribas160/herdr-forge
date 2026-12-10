package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-forge/internal/images"
)

const (
	imageFileMaxAge  = 24 * time.Hour
	imageFileNameLen = 16
)

type imageOpenedMsg struct {
	err error
}

// SystemFileOpener opens a file written by the UI with the OS default application.
func SystemFileOpener() func(string) error {
	return func(path string) error {
		if !filepath.IsAbs(path) {
			return fmt.Errorf("not an absolute path: %s", path)
		}

		return openCommand(runtime.GOOS, path).Run()
	}
}

func (m *Model) noImageHere() tea.Cmd {
	m.status = statusMessage{text: "No image on screen"}

	return nil
}

// openImage shows a loaded picture full size in the OS viewer; anything else opens its http(s) link in the
// browser, as a link would.
func (m *Model) openImage(ref imageRef) tea.Cmd {
	status, picture, _ := m.imageStatus(ref)

	if status == imageLoaded {
		return m.openPicture(ref.source.URL, picture)
	}

	if !IsWebURL(ref.source.URL) {
		m.status = statusMessage{text: "This image has no link to open", isError: true}

		return nil
	}

	return m.openInBrowser(ref.source.URL)
}

func (m *Model) openPicture(link string, picture images.Picture) tea.Cmd {
	dir, open, now := m.images.dir, m.images.openFile, m.now()

	if dir == "" || open == nil {
		m.status = statusMessage{text: "Can't open images here", isError: true}

		return nil
	}

	return func() tea.Msg {
		path, err := writeImageFile(dir, link, picture, now)

		if err != nil {
			return imageOpenedMsg{err: err}
		}

		return imageOpenedMsg{err: open(path)}
	}
}

func (m *Model) handleImageOpened(msg imageOpenedMsg) {
	if msg.err != nil {
		m.status = statusMessage{text: "Can't open the image: " + msg.err.Error(), isError: true}

		return
	}

	m.status = statusMessage{text: "opened the image"}
}

// writeImageFile names the file after the URL's hash and the decoded format, never after provider text, and
// removes files older than a day so the directory does not grow.
func writeImageFile(dir, link string, picture images.Picture, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}

	pruneImageFiles(dir, now)
	sum := sha256.Sum256([]byte(link))
	path := filepath.Join(dir, hex.EncodeToString(sum[:])[:imageFileNameLen]+picture.Extension())

	if err := os.WriteFile(path, picture.Data, 0o600); err != nil {
		return "", err
	}

	return path, nil
}

func pruneImageFiles(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)

	if err != nil {
		return
	}

	for _, entry := range entries {
		info, err := entry.Info()

		if err != nil || !info.Mode().IsRegular() || now.Sub(info.ModTime()) < imageFileMaxAge {
			continue
		}

		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}
