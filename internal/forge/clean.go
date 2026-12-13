package forge

import (
	"context"
	"errors"
	"strings"
)

const (
	tabSpaces = "    "
	// imagePlaceholder is the Kitty graphics Unicode placeholder: in provider text it could place images.
	imagePlaceholder = '\U0010EEEE'
)

type cleanProvider struct {
	Provider
}

type cleanError struct {
	text string
	err  error
}

func (e cleanError) Error() string {
	return e.text
}

func (e cleanError) Unwrap() error {
	return e.err
}

func CleanText(text string) string {
	return strings.ReplaceAll(strings.Map(dropControl, text), "\t", tabSpaces)
}

func dropControl(r rune) rune {
	if r == '\n' || r == '\t' {
		return r
	}

	if r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == imagePlaceholder {
		return -1
	}

	return r
}

func Clean(p Provider) Provider {
	if p == nil {
		return nil
	}

	if _, ok := p.(cleanProvider); ok {
		return p
	}

	return cleanProvider{Provider: p}
}

func (p cleanProvider) Me(ctx context.Context) (User, error) {
	user, err := p.Provider.Me(ctx)

	return user.clean(), cleanErr(err)
}

func (p cleanProvider) List(ctx context.Context, q Query) (Page, error) {
	page, err := p.Provider.List(ctx, q)

	return page.clean(), cleanErr(err)
}

func (p cleanProvider) Detail(ctx context.Context, ref Ref) (Detail, error) {
	detail, err := p.Provider.Detail(ctx, ref)

	return detail.clean(), cleanErr(err)
}

func (p cleanProvider) Changes(ctx context.Context, ref Ref) (Changes, error) {
	changes, err := p.Provider.Changes(ctx, ref)

	return changes.clean(), cleanErr(err)
}

func (p cleanProvider) LineURL(file ChangedFile, hunk, line int) string {
	return CleanText(p.Provider.LineURL(file, hunk, line))
}

func (p cleanProvider) SearchRepos(ctx context.Context, text string) ([]string, error) {
	repos, err := p.Provider.SearchRepos(ctx, text)

	return cleanSlice(repos, CleanText), cleanErr(err)
}

func (p cleanProvider) SearchUsers(ctx context.Context, text string) ([]User, error) {
	users, err := p.Provider.SearchUsers(ctx, text)

	return cleanSlice(users, User.clean), cleanErr(err)
}

func (p cleanProvider) ParseURL(raw string) (Ref, bool) {
	ref, ok := p.Provider.ParseURL(raw)

	return ref.clean(), ok
}

func (p cleanProvider) ImageSource(ref Ref, src string) ImageSource {
	return p.Provider.ImageSource(ref, src).clean()
}

func (p cleanProvider) FetchImage(ctx context.Context, ref Ref, url string, limit int64) ([]byte, error) {
	data, err := p.Provider.FetchImage(ctx, ref, url, limit)

	return data, cleanErr(err)
}

func cleanErr(err error) error {
	if err == nil {
		return nil
	}

	var partial PartialError

	if errors.As(err, &partial) {
		return PartialError{Messages: cleanSlice(partial.Messages, CleanText)}
	}

	text := CleanText(err.Error())

	if text == err.Error() {
		return err
	}

	return cleanError{text: text, err: err}
}

func cleanSlice[T any](items []T, clean func(T) T) []T {
	if items == nil {
		return nil
	}

	cleaned := make([]T, len(items))
	for i, item := range items {
		cleaned[i] = clean(item)
	}

	return cleaned
}

func (u User) clean() User {
	u.Username = CleanText(u.Username)
	u.Name = CleanText(u.Name)

	return u
}

func (r Reviewer) clean() Reviewer {
	r.User = r.User.clean()

	return r
}

func (r Ref) clean() Ref {
	r.Repo = CleanText(r.Repo)

	return r
}

func (c ChangeRequest) clean() ChangeRequest {
	c.Ref = c.Ref.clean()
	c.Title = CleanText(c.Title)
	c.URL = CleanText(c.URL)
	c.Author = c.Author.clean()
	c.Reviewers = cleanSlice(c.Reviewers, Reviewer.clean)
	c.SourceBranch = CleanText(c.SourceBranch)
	c.TargetBranch = CleanText(c.TargetBranch)

	return c
}

func (n Note) clean() Note {
	n.Author = n.Author.clean()
	n.Body = CleanText(n.Body)

	return n
}

func (t Thread) clean() Thread {
	t.File = CleanText(t.File)
	t.URL = CleanText(t.URL)
	t.Notes = cleanSlice(t.Notes, Note.clean)

	return t
}

func (j Job) clean() Job {
	j.Name = CleanText(j.Name)
	j.URL = CleanText(j.URL)

	return j
}

func (s Stage) clean() Stage {
	s.Name = CleanText(s.Name)
	s.Jobs = cleanSlice(s.Jobs, Job.clean)

	return s
}

func (p *Pipeline) clean() *Pipeline {
	if p == nil {
		return nil
	}

	cleaned := *p
	cleaned.ID = CleanText(p.ID)
	cleaned.SHA = CleanText(p.SHA)
	cleaned.User = p.User.clean()
	cleaned.Stages = cleanSlice(p.Stages, Stage.clean)

	return &cleaned
}

func (d Detail) clean() Detail {
	d.ChangeRequest = d.ChangeRequest.clean()
	d.Assignees = cleanSlice(d.Assignees, User.clean)
	d.Description = CleanText(d.Description)
	d.Labels = cleanSlice(d.Labels, CleanText)
	d.Threads = cleanSlice(d.Threads, Thread.clean)
	d.Pipeline = d.Pipeline.clean()

	return d
}

func (p Page) clean() Page {
	p.Items = cleanSlice(p.Items, ChangeRequest.clean)
	p.MissingRepos = cleanSlice(p.MissingRepos, CleanText)

	return p
}

func (l DiffLine) clean() DiffLine {
	l.Text = CleanText(l.Text)

	return l
}

func (h Hunk) clean() Hunk {
	h.Header = CleanText(h.Header)
	h.Lines = cleanSlice(h.Lines, DiffLine.clean)

	return h
}

func (f ChangedFile) clean() ChangedFile {
	f.OldPath = CleanText(f.OldPath)
	f.NewPath = CleanText(f.NewPath)
	f.Hunks = cleanSlice(f.Hunks, Hunk.clean)
	f.URL = CleanText(f.URL)
	f.ImageURL = CleanText(f.ImageURL)

	return f
}

func (c Changes) clean() Changes {
	c.Files = cleanSlice(c.Files, ChangedFile.clean)
	c.URL = CleanText(c.URL)

	return c
}
