package images

import (
	"errors"
	"net/url"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

var ErrNotAllowed = errors.New("image URL is not on the forge")

// Classify resolves src against the forge host and sorts it: fetchable decides which https URLs the provider
// downloads; other URLs on the forge host open in the browser, any other host is external, everything else
// (data:, file:, javascript:, plain relative paths, URLs a CLI would rewrite) is unusable.
func Classify(src, forgeHost string, fetchable func(*url.URL) bool) forge.ImageSource {
	src = strings.TrimSpace(src)

	if IsRootRelative(src) {
		src = "https://" + forgeHost + src
	}

	if parsed, ok := ParseHTTPS(src); ok {
		return classifyHTTPS(parsed, forgeHost, fetchable)
	}

	return classifyOther(src, forgeHost)
}

func classifyHTTPS(parsed *url.URL, forgeHost string, fetchable func(*url.URL) bool) forge.ImageSource {
	switch {
	case fetchable(parsed):
		return forge.ImageSource{Kind: forge.ImageFetch, URL: parsed.String()}
	case parsed.Host == strings.ToLower(forgeHost):
		return forge.ImageSource{Kind: forge.ImageBrowser, URL: parsed.String()}
	}

	return forge.ImageSource{Kind: forge.ImageExternal, URL: parsed.String()}
}

func classifyOther(src, forgeHost string) forge.ImageSource {
	parsed, err := url.Parse(src)

	if err != nil || parsed.Scheme != "http" || parsed.Host == "" || strings.ContainsAny(src, unsafeURLRunes) || hasControl(src) {
		return forge.ImageSource{Kind: forge.ImageUnusable}
	}

	if strings.EqualFold(parsed.Host, forgeHost) {
		return forge.ImageSource{Kind: forge.ImageBrowser, URL: parsed.String()}
	}

	return forge.ImageSource{Kind: forge.ImageExternal, URL: parsed.String()}
}
