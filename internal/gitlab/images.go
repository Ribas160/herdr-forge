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
	rawFilePath       = regexp.MustCompile(`^/(.+?)/-/raw/([0-9a-f]{40}|[0-9a-f]{64})/(.+)$`)
)

// imageSource resolves GitLab's project-relative /uploads/<secret>/<file> against the MR's project; only
// uploads (the files attached to descriptions and notes) and the MR project's files at a commit (an image in
// the changes) can be downloaded, through the uploads and repository files APIs.
func imageSource(host string, ref forge.Ref, src string) forge.ImageSource {
	src = strings.TrimSpace(src)

	if strings.HasPrefix(src, projectUploadPrefix) && ref.Repo != "" {
		src = "/" + ref.Repo + src
	}

	return images.Classify(src, host, func(u *url.URL) bool {
		return u.Host == strings.ToLower(host) && u.RawQuery == "" && imageEndpoint(ref, u.Path) != ""
	})
}

func imageEndpoint(ref forge.Ref, path string) string {
	if endpoint := uploadEndpoint(path); endpoint != "" {
		return endpoint
	}

	return rawFileEndpoint(ref, path)
}

// rawFileEndpoint maps /<project>/-/raw/<sha>/<file> of the MR's own project to the repository files API, the
// file path escaped as one segment.
func rawFileEndpoint(ref forge.Ref, path string) string {
	parts := rawFilePath.FindStringSubmatch(path)

	if parts == nil || ref.Repo == "" || parts[1] != ref.Repo {
		return ""
	}

	return "projects/" + escapeSegment(parts[1]) + "/repository/files/" + escapeSegment(parts[3]) + "/raw?ref=" + parts[2]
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

func (p *Provider) FetchImage(ctx context.Context, ref forge.Ref, link string, limit int64) ([]byte, error) {
	parsed, ok := images.ParseHTTPS(link)

	if !ok || parsed.Host != strings.ToLower(p.host) || parsed.RawQuery != "" {
		return nil, images.ErrNotAllowed
	}

	endpoint := imageEndpoint(ref, parsed.Path)

	if endpoint == "" {
		return nil, images.ErrNotAllowed
	}

	return p.runner.Download(ctx, endpoint, limit)
}
