package github

import (
	"context"
	"net/url"
	"slices"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
)

// assetHosts serve github.com attachments besides github.com itself: user-attachments/assets URLs redirect
// to private-user-images (signed, short-lived), older uploads live on user-images, repository files on raw.
// camo (a proxy that fetches third-party images) is left out on purpose.
var assetHosts = []string{
	"user-images.githubusercontent.com",
	"private-user-images.githubusercontent.com",
	"raw.githubusercontent.com",
}

func imageSource(host, src string) forge.ImageSource {
	return images.Classify(src, host, func(u *url.URL) bool {
		return fetchableHost(host, u.Host)
	})
}

func fetchableHost(forgeHost, host string) bool {
	if host == forgeHost {
		return true
	}

	return forgeHost == DefaultHost && slices.Contains(assetHosts, host)
}

func (p *Provider) ImageSource(_ forge.Ref, src string) forge.ImageSource {
	return imageSource(p.host, src)
}

func (p *Provider) FetchImage(ctx context.Context, _ forge.Ref, link string, limit int64) ([]byte, error) {
	source := imageSource(p.host, link)

	if source.Kind != forge.ImageFetch || source.URL != link {
		return nil, images.ErrNotAllowed
	}

	return p.runner.Download(ctx, link, limit)
}
