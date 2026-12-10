package gitlab

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
)

const projectUploadPrefix = "/uploads/"

var (
	projectUploadPath = regexp.MustCompile(`^/([A-Za-z0-9_.][A-Za-z0-9_./-]*)/uploads/([0-9a-f]{10,64})/([^/]+)$`)
	idUploadPath      = regexp.MustCompile(`^/-/project/([0-9]+)/uploads/([0-9a-f]{10,64})/([^/]+)$`)
)

// imageSource resolves GitLab's project-relative /uploads/<secret>/<file> against the MR's project; only
// uploads (the files attached to descriptions and notes) can be downloaded, through the uploads API.
func imageSource(host string, ref forge.Ref, src string) forge.ImageSource {
	src = strings.TrimSpace(src)

	if strings.HasPrefix(src, projectUploadPrefix) && ref.Repo != "" {
		src = "/" + ref.Repo + src
	}

	return images.Classify(src, host, func(u *url.URL) bool {
		return u.Host == strings.ToLower(host) && u.RawQuery == "" && uploadEndpoint(u.Path) != ""
	})
}

// uploadEndpoint is the uploads API path for a project upload (GitLab 17.4+), with every segment escaped:
// glab would otherwise fill placeholders such as :id or :fullpath from the current directory's repo.
func uploadEndpoint(path string) string {
	if strings.Contains(path, "/-/") && !strings.HasPrefix(path, "/-/project/") {
		return ""
	}

	if parts := idUploadPath.FindStringSubmatch(path); parts != nil {
		return "projects/" + parts[1] + "/uploads/" + parts[2] + "/" + escapeSegment(parts[3])
	}

	if parts := projectUploadPath.FindStringSubmatch(path); parts != nil && !strings.Contains(parts[1], "..") {
		return "projects/" + escapeSegment(parts[1]) + "/uploads/" + parts[2] + "/" + escapeSegment(parts[3])
	}

	return ""
}

func escapeSegment(text string) string {
	return strings.ReplaceAll(url.PathEscape(text), ":", "%3A")
}

func (p *Provider) ImageSource(ref forge.Ref, src string) forge.ImageSource {
	return imageSource(p.host, ref, src)
}

func (p *Provider) FetchImage(ctx context.Context, _ forge.Ref, link string, limit int64) ([]byte, error) {
	parsed, ok := images.ParseHTTPS(link)

	if !ok || parsed.Host != strings.ToLower(p.host) || parsed.RawQuery != "" {
		return nil, images.ErrNotAllowed
	}

	endpoint := uploadEndpoint(parsed.Path)

	if endpoint == "" {
		return nil, images.ErrNotAllowed
	}

	return p.runner.Download(ctx, endpoint, limit)
}
