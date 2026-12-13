package forge

import "context"

type Provider interface {
	Terms() Terms
	Me(ctx context.Context) (User, error)
	List(ctx context.Context, q Query) (Page, error)
	Detail(ctx context.Context, ref Ref) (Detail, error)
	// Changes loads the changed files and their diffs; the UI asks only when the Changes section opens.
	Changes(ctx context.Context, ref Ref) (Changes, error)
	// LineURL links to one line of a file from Changes (Hunks[hunk].Lines[line]); "" when the forge has no
	// link for it.
	LineURL(file ChangedFile, hunk, line int) string
	SearchRepos(ctx context.Context, text string) ([]string, error)
	SearchUsers(ctx context.Context, text string) ([]User, error)
	ParseURL(raw string) (Ref, bool)
	ListURL(q Query) string
	// ImageSource resolves an image reference from ref's description or notes and says whether it may be fetched.
	ImageSource(ref Ref, src string) ImageSource
	// FetchImage downloads an ImageFetch URL through the CLI, at most limit bytes.
	FetchImage(ctx context.Context, ref Ref, url string, limit int64) ([]byte, error)
}
