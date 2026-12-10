package forge

import "context"

type Provider interface {
	Terms() Terms
	Me(ctx context.Context) (User, error)
	List(ctx context.Context, q Query) (Page, error)
	Detail(ctx context.Context, ref Ref) (Detail, error)
	SearchRepos(ctx context.Context, text string) ([]string, error)
	SearchUsers(ctx context.Context, text string) ([]User, error)
	ParseURL(raw string) (Ref, bool)
	ListURL(q Query) string
	// ImageSource resolves an image reference from ref's description or notes and says whether it may be fetched.
	ImageSource(ref Ref, src string) ImageSource
	// FetchImage downloads an ImageFetch URL through the CLI, at most limit bytes.
	FetchImage(ctx context.Context, ref Ref, url string, limit int64) ([]byte, error)
}
