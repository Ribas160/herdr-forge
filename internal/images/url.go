package images

import (
	"net/url"
	"strings"
)

// unsafeURLRunes would be read as something else by a CLI (gh fills {owner}, glab :id) or a shell, or
// smuggle a second line into an argument.
const unsafeURLRunes = "{}\\ \t\r\n\"'<>`|^"

// ParseHTTPS accepts only an absolute https URL without credentials or characters a CLI would rewrite.
func ParseHTTPS(raw string) (*url.URL, bool) {
	if raw == "" || strings.ContainsAny(raw, unsafeURLRunes) || hasControl(raw) {
		return nil, false
	}

	parsed, err := url.Parse(raw)

	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Opaque != "" {
		return nil, false
	}

	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Fragment = ""

	return parsed, true
}

func hasControl(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool {
		return r < ' ' || (r >= 0x7f && r <= 0x9f) || r == '\uFFFD'
	})
}

// IsRootRelative is a path on the forge itself, such as GitLab's /uploads/<secret>/<file>.
func IsRootRelative(raw string) bool {
	return strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//")
}
