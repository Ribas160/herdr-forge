package forge

// ImageKind says what the UI may do with an image a description or note refers to.
type ImageKind int

const (
	// ImageUnusable has no URL the UI may fetch or open: data:, file:, javascript: or an unresolvable path.
	ImageUnusable ImageKind = iota
	// ImageFetch is on the forge or one of its asset hosts and is downloaded through the provider's CLI.
	ImageFetch
	// ImageBrowser is on the forge but not downloadable through the CLI; the browser can still open it.
	ImageBrowser
	// ImageExternal is on another host: never fetched (no tracking pixels, no requests to third parties).
	ImageExternal
)

type ImageSource struct {
	Kind ImageKind
	URL  string
}

func (s ImageSource) clean() ImageSource {
	s.URL = CleanText(s.URL)

	return s
}
