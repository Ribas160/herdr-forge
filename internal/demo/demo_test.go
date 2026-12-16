package demo

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ribas160/herdr-forge/internal/filter"
	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/images"
)

var now = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

var (
	allowedHosts   = []string{GitLabHost, GitHubHost}
	allowedPeople  = []string{"alice", "bob", "bobby", "carol", "dave"}
	allowedTickets = []string{"SHOP", "BILL"}

	urlPattern     = regexp.MustCompile(`https?://([^/\s)"]+)`)
	mentionPattern = regexp.MustCompile(`(?:^|[\s(])@([A-Za-z0-9_.-]+)`)
	emailPattern   = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.[A-Za-z0-9.]+`)
	ticketPattern  = regexp.MustCompile(`\b([A-Z][A-Z0-9]+)-[0-9]+\b`)
	localPath      = regexp.MustCompile(`/(Users|home)/|[A-Za-z]:\\`)
)

func providers() map[string]*Provider {
	return map[string]*Provider{"gitlab": NewGitLab(now), "github": NewGitHub(now)}
}

func TestFixturesHoldOnlyMadeUpData(t *testing.T) {
	for name, p := range providers() {
		t.Run(name, func(t *testing.T) {
			var texts []string
			collectStrings(reflect.ValueOf(p.details), &texts)
			collectStrings(reflect.ValueOf(p.changes), &texts)
			collectStrings(reflect.ValueOf(p.users), &texts)
			texts = append(texts, p.repos...)

			for _, text := range texts {
				if problems := notMadeUp(text); len(problems) > 0 {
					t.Errorf("%q: %v", text, problems)
				}
			}

			for _, repo := range append(slices.Clone(p.repos), detailRepos(p.details)...) {
				if !strings.HasPrefix(repo, "acme/") {
					t.Errorf("repo %q is not under acme/", repo)
				}
			}

			for _, u := range append(slices.Clone(p.users), detailUsers(p.details)...) {
				if !slices.Contains(allowedPeople, u.Username) {
					t.Errorf("user %q is not one of %v", u.Username, allowedPeople)
				}
			}
		})
	}
}

func notMadeUp(text string) []string {
	var problems []string

	for _, match := range urlPattern.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(allowedHosts, match[1]) {
			problems = append(problems, "host "+match[1])
		}
	}

	for _, match := range mentionPattern.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(allowedPeople, match[1]) {
			problems = append(problems, "mention @"+match[1])
		}
	}

	for _, match := range ticketPattern.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(allowedTickets, match[1]) {
			problems = append(problems, "ticket "+match[0])
		}
	}

	if emailPattern.MatchString(text) {
		problems = append(problems, "e-mail address")
	}

	if localPath.MatchString(text) {
		problems = append(problems, "local path")
	}

	return problems
}

func TestNotMadeUpCatchesRealLookingData(t *testing.T) {
	tests := []struct {
		text string
		want int
	}{
		{text: "see https://gitlab.example.com/acme/shop/-/merge_requests/1 and @bob, SHOP-1", want: 0},
		{text: "see https://git.corp.example.org/x", want: 1},
		{text: "thanks @mallory", want: 1},
		{text: "fixes OPS-12", want: 1},
		{text: "mail eve@corp.example.org", want: 1},
		{text: "built in /home/eve/src", want: 1},
	}

	for _, tt := range tests {
		if got := notMadeUp(tt.text); len(got) != tt.want {
			t.Errorf("notMadeUp(%q) = %v, want %d problems", tt.text, got, tt.want)
		}
	}
}

func collectStrings(v reflect.Value, texts *[]string) {
	switch v.Kind() {
	case reflect.String:
		*texts = append(*texts, v.String())
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			collectStrings(v.Elem(), texts)
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			collectStrings(v.Index(i), texts)
		}
	case reflect.Map:
		for _, key := range v.MapKeys() {
			collectStrings(key, texts)
			collectStrings(v.MapIndex(key), texts)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				collectStrings(v.Field(i), texts)
			}
		}
	}
}

func detailRepos(details []forge.Detail) []string {
	var repos []string

	for _, d := range details {
		repos = append(repos, d.Ref.Repo)
	}

	return repos
}

func detailUsers(details []forge.Detail) []forge.User {
	var found []forge.User

	for _, d := range details {
		found = append(found, d.Author)
		found = append(found, d.Assignees...)

		for _, r := range d.Reviewers {
			found = append(found, r.User)
		}

		for _, thread := range d.Threads {
			for _, n := range thread.Notes {
				found = append(found, n.Author)
			}
		}

		if d.Pipeline != nil {
			found = append(found, d.Pipeline.User)
		}
	}

	return found
}

func TestEveryPresetListHasItemsAndCounts(t *testing.T) {
	for name, p := range providers() {
		t.Run(name, func(t *testing.T) {
			me, err := p.Me(context.Background())

			if err != nil || me.Username != viewer {
				t.Fatalf("Me = %v, %v", me, err)
			}

			for _, tab := range []filter.Tab{filter.TabAssigned, filter.TabReview, filter.TabAuthored} {
				q := presetQuery(t, tab)
				q.Counts = []forge.CountQuery{{Tab: "other", Query: presetQuery(t, filter.TabReview)}}
				page, err := p.List(context.Background(), q)

				if err != nil || len(page.Items) < 3 || page.Total != len(page.Items) {
					t.Errorf("%s: %d items, total %d, %v; want at least 3", tab, len(page.Items), page.Total, err)
				}

				if page.TabCounts["other"] == 0 {
					t.Errorf("%s: tab counts %v", tab, page.TabCounts)
				}

				if !slices.IsSortedFunc(page.Items, func(a, b forge.ChangeRequest) int { return b.UpdatedAt.Compare(a.UpdatedAt) }) {
					t.Errorf("%s: not sorted newest first", tab)
				}
			}
		})
	}
}

func presetQuery(t *testing.T, tab filter.Tab) forge.Query {
	t.Helper()

	q, err := filter.Default(tab, viewer).Query(viewer)

	if err != nil {
		t.Fatal(err)
	}

	return q
}

func TestListFollowsTheOrder(t *testing.T) {
	updated := func(c forge.ChangeRequest) time.Time { return c.UpdatedAt }
	created := func(c forge.ChangeRequest) time.Time { return c.CreatedAt }

	tests := []struct {
		order      forge.Order
		date       func(forge.ChangeRequest) time.Time
		descending bool
	}{
		{order: "", date: updated, descending: true},
		{order: forge.OrderUpdatedDesc, date: updated, descending: true},
		{order: forge.OrderUpdatedAsc, date: updated},
		{order: forge.OrderCreatedDesc, date: created, descending: true},
		{order: forge.OrderCreatedAsc, date: created},
	}

	for name, p := range providers() {
		for _, tt := range tests {
			t.Run(name+"/"+string(tt.order), func(t *testing.T) {
				page, err := p.List(context.Background(), everythingQuery(tt.order))

				if err != nil || len(page.Items) != len(p.details) {
					t.Fatalf("%d items of %d, %v", len(page.Items), len(p.details), err)
				}

				for i := 1; i < len(page.Items); i++ {
					previous, current := tt.date(page.Items[i-1]), tt.date(page.Items[i])
					ordered := previous.After(current)

					if !tt.descending {
						ordered = previous.Before(current)
					}

					if !ordered {
						t.Errorf("%s before %s breaks %q", refText(page.Items[i-1]), refText(page.Items[i]), tt.order)
					}
				}
			})
		}
	}
}

func TestEverySortShowsADifferentOrder(t *testing.T) {
	queries := map[string]func(*testing.T, forge.Order) forge.Query{
		"everything": func(_ *testing.T, order forge.Order) forge.Query { return everythingQuery(order) },
		"assigned": func(t *testing.T, order forge.Order) forge.Query {
			q := presetQuery(t, filter.TabAssigned)
			q.Order = order

			return q
		},
	}

	for name, p := range providers() {
		for list, query := range queries {
			t.Run(name+"/"+list, func(t *testing.T) {
				seen := map[string]filter.Sort{}

				for _, s := range filter.AllSorts() {
					page, err := p.List(context.Background(), query(t, s.Order()))

					if err != nil {
						t.Fatal(err)
					}

					order := orderText(filter.Arrange(page.Items, s))

					if other, ok := seen[order]; ok {
						t.Errorf("%s shows the same order as %s: %s", s, other, order)
					}

					seen[order] = s
				}
			})
		}
	}
}

func TestCreatedIsNeverAfterTheFirstActivity(t *testing.T) {
	for name, p := range providers() {
		t.Run(name, func(t *testing.T) {
			for _, d := range p.details {
				if d.CreatedAt.After(d.UpdatedAt) {
					t.Errorf("%s: created after its last update", refText(d.ChangeRequest))
				}

				if d.Pipeline != nil && d.CreatedAt.After(d.Pipeline.CreatedAt) {
					t.Errorf("%s: created after its pipeline started", refText(d.ChangeRequest))
				}
			}
		})
	}
}

func everythingQuery(order forge.Order) forge.Query {
	return forge.Query{
		Groups: []forge.StateGroup{
			{State: forge.StateOpen, Draft: forge.DraftAny},
			{State: forge.StateMerged, Draft: forge.DraftAny},
			{State: forge.StateClosed, Draft: forge.DraftAny},
		},
		Order: order,
	}
}

func orderText(items []forge.ChangeRequest) string {
	var refs []string

	for _, item := range items {
		refs = append(refs, refText(item))
	}

	return strings.Join(refs, " ")
}

func refText(c forge.ChangeRequest) string {
	return c.Ref.Repo + "#" + strconv.Itoa(c.Ref.Number)
}

func TestFixturesShowEveryKindOfState(t *testing.T) {
	for name, p := range providers() {
		t.Run(name, func(t *testing.T) {
			var states []forge.State
			var pipelines []forge.PipelineStatus
			conflicts, approvals, comments := false, false, false

			for _, d := range p.details {
				states = append(states, d.State)
				pipelines = append(pipelines, d.PipelineStatus)
				conflicts = conflicts || d.HasConflicts
				approvals = approvals || d.ApprovalsGiven > 0
				comments = comments || d.Comments > 0
			}

			for _, state := range filter.AllStates() {
				if !slices.Contains(states, state) {
					t.Errorf("no %s item", state)
				}
			}

			for _, status := range []forge.PipelineStatus{forge.PipelinePassed, forge.PipelineFailed, forge.PipelineRunning} {
				if !slices.Contains(pipelines, status) {
					t.Errorf("no %s pipeline", status)
				}
			}

			if !conflicts || !approvals || !comments {
				t.Errorf("conflicts %v, approvals %v, comments %v; want all", conflicts, approvals, comments)
			}
		})
	}
}

func TestListFiltersByTheQuery(t *testing.T) {
	p := NewGitLab(now)
	merged := forge.Query{Groups: []forge.StateGroup{{State: forge.StateMerged, Draft: forge.DraftAny}}, Assignee: viewer}
	draftOnly := forge.Query{Groups: []forge.StateGroup{{State: forge.StateOpen, Draft: forge.DraftOnly}}, Author: viewer}
	open := []forge.StateGroup{{State: forge.StateOpen, Draft: forge.DraftAny}}

	tests := []struct {
		name  string
		query forge.Query
		check func(forge.ChangeRequest) bool
	}{
		{name: "merged", query: merged, check: func(c forge.ChangeRequest) bool { return c.State == forge.StateMerged }},
		{name: "draft only", query: draftOnly, check: func(c forge.ChangeRequest) bool { return c.State == forge.StateDraft }},
		{name: "repo", query: forge.Query{Groups: open, Repos: []string{"acme/billing"}}, check: func(c forge.ChangeRequest) bool { return c.Ref.Repo == "acme/billing" }},
		{name: "reviewer", query: forge.Query{Groups: open, Reviewer: "bob"}, check: func(c forge.ChangeRequest) bool {
			return slices.ContainsFunc(c.Reviewers, func(r forge.Reviewer) bool { return r.Username == "bob" })
		}},
		{name: "search", query: forge.Query{Groups: open, Assignee: viewer, Search: "Cart TOTALS"}, check: func(c forge.ChangeRequest) bool { return c.Ref.Number == 479 }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := p.List(context.Background(), tt.query)

			if err != nil || len(page.Items) == 0 {
				t.Fatalf("%d items, %v", len(page.Items), err)
			}

			for _, item := range page.Items {
				if !tt.check(item) {
					t.Errorf("%s %d does not match the query", item.Ref.Repo, item.Ref.Number)
				}
			}
		})
	}
}

func TestEveryItemHasADetail(t *testing.T) {
	for name, p := range providers() {
		t.Run(name, func(t *testing.T) {
			for _, d := range p.details {
				got, err := p.Detail(context.Background(), d.Ref)

				if err != nil || got.Description == "" || got.URL == "" {
					t.Errorf("%v: %v, description %q", d.Ref, err, got.Description)
				}

				if ref, ok := p.ParseURL(d.URL); !ok || ref != d.Ref {
					t.Errorf("%s parses as %v, %v", d.URL, ref, ok)
				}

				if got.Pipeline != nil && slices.ContainsFunc(got.Pipeline.Stages, func(s forge.Stage) bool { return len(s.Jobs) == 0 }) {
					t.Errorf("%v: a stage without jobs", d.Ref)
				}
			}

			if _, err := p.Detail(context.Background(), forge.Ref{Repo: "acme/shop", Number: 1}); err == nil {
				t.Error("an unknown item has a detail")
			}
		})
	}
}

func TestShowcaseDetails(t *testing.T) {
	tests := []struct {
		name     string
		provider *Provider
		ref      forge.Ref
	}{
		{name: "gitlab", provider: NewGitLab(now), ref: forge.Ref{Repo: "acme/shop", Number: 479}},
		{name: "github", provider: NewGitHub(now), ref: forge.Ref{Repo: "acme/shop", Number: 214}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := tt.provider.Detail(context.Background(), tt.ref)

			if err != nil || d.Pipeline == nil || len(d.Threads) < 2 {
				t.Fatalf("detail %+v, %v", d, err)
			}

			requireFetchableImage(t, tt.provider, d)
		})
	}
}

func TestGitLabShowcaseHasEverySection(t *testing.T) {
	p := NewGitLab(now)
	d, err := p.Detail(context.Background(), forge.Ref{Repo: "acme/shop", Number: 479})

	if err != nil {
		t.Fatal(err)
	}

	if len(d.MergeBlockers(p.Terms())) == 0 {
		t.Error("no merge blockers, want a Can't merge line")
	}

	system := slices.ContainsFunc(d.Threads, func(th forge.Thread) bool { return len(th.Notes) == 1 && th.Notes[0].System })
	replies := slices.ContainsFunc(d.Threads, func(th forge.Thread) bool { return len(th.Notes) > 2 })

	if !system || !replies {
		t.Errorf("system notes %v, replies %v; want both", system, replies)
	}

	if d.Pipeline.Status != forge.PipelineFailed || len(d.Pipeline.Stages) < 3 {
		t.Errorf("pipeline %+v, want a failed one with three stages", d.Pipeline)
	}
}

func requireFetchableImage(t *testing.T, p *Provider, d forge.Detail) {
	t.Helper()

	parts := images.Split(d.Description)
	index := slices.IndexFunc(parts, func(part images.Segment) bool { return part.Image != nil })

	if index < 0 {
		t.Fatal("no image in the description")
	}

	source := p.ImageSource(d.Ref, parts[index].Image.Src)

	if source.Kind != forge.ImageFetch {
		t.Fatalf("image source %+v, want ImageFetch", source)
	}

	data, err := p.FetchImage(context.Background(), d.Ref, source.URL, images.MaxBytes)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := images.Decode(data); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

func TestOnlyThePicturesLeaveTheRunner(t *testing.T) {
	for name, p := range providers() {
		t.Run(name, func(t *testing.T) {
			foreign := "https://images.example.net/a.png"

			if _, err := p.FetchImage(context.Background(), forge.Ref{Repo: "acme/shop", Number: 1}, foreign, images.MaxBytes); !errors.Is(err, images.ErrNotAllowed) {
				t.Errorf("foreign image: %v, want ErrNotAllowed", err)
			}

			if _, err := (pictureRunner{}).GraphQL(context.Background(), "{}", nil); !errors.Is(err, ErrNoRequests) {
				t.Errorf("GraphQL: %v, want ErrNoRequests", err)
			}

			if _, err := (pictureRunner{pictures: map[string][]byte{"a.png": []byte("png")}}).Download(context.Background(), "x/a.png", 2); err == nil {
				t.Error("a picture past the limit was served")
			}
		})
	}
}

func TestSearches(t *testing.T) {
	p := NewGitLab(now)
	users, _ := p.SearchUsers(context.Background(), "bob")
	blank, _ := p.SearchUsers(context.Background(), " ")
	repos, _ := p.SearchRepos(context.Background(), "BILL")
	all, _ := p.SearchRepos(context.Background(), "")

	if len(users) != 2 || users[0].Username != "bob" || blank != nil {
		t.Errorf("users %v, blank %v", users, blank)
	}

	if !slices.Equal(repos, []string{"acme/billing"}) || len(all) != len(p.repos) {
		t.Errorf("repos %v, all %v", repos, all)
	}
}

func TestPicturesArePNGs(t *testing.T) {
	for name, data := range map[string][]byte{"checkout": checkoutPicture(), "wishlist": wishlistPicture()} {
		picture, err := images.Decode(data)

		if err != nil || picture.Width != gridWidth*gridScale || picture.Height != gridHeight*gridScale {
			t.Errorf("%s: %dx%d, %v", name, picture.Width, picture.Height, err)
		}
	}

	banner, err := images.Decode(bannerPicture())

	if err != nil || banner.Width != bannerWidth*gridScale || banner.Height != bannerRows*gridScale {
		t.Errorf("banner: %dx%d, %v", banner.Width, banner.Height, err)
	}
}

func TestShowcaseChanges(t *testing.T) {
	tests := []struct {
		name     string
		provider *Provider
		ref      forge.Ref
		files    int
	}{
		{name: "gitlab", provider: NewGitLab(now), ref: forge.Ref{Repo: "acme/shop", Number: 479}, files: 5},
		{name: "github", provider: NewGitHub(now), ref: forge.Ref{Repo: "acme/shop", Number: 214}, files: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changes, err := tt.provider.Changes(context.Background(), tt.ref)

			if err != nil || len(changes.Files) != tt.files {
				t.Fatalf("Changes() = %d files, %v; want %d", len(changes.Files), err, tt.files)
			}

			detail, _ := tt.provider.Detail(context.Background(), tt.ref)
			anchored := 0

			for _, file := range changes.Files {
				anchored += len(file.LineThreads(detail.Threads))

				if added, removed := forge.CountLines(file.Hunks); added != file.Additions || removed != file.Deletions {
					t.Errorf("%s: counts +%d −%d, hunks +%d −%d", file.NewPath, file.Additions, file.Deletions, added, removed)
				}

				if link := tt.provider.LineURL(file, 0, 0); len(file.Hunks) > 0 && !strings.HasPrefix(link, file.URL) {
					t.Errorf("%s: line link %q is not on the file %q", file.NewPath, link, file.URL)
				}
			}

			if anchored == 0 {
				t.Error("no thread sits on a diff line")
			}

			requireChangesImage(t, tt.provider, tt.ref, changes)

			if _, err := tt.provider.Changes(context.Background(), forge.Ref{Repo: "acme/shop", Number: 1}); err == nil {
				t.Error("an unknown item has changes")
			}
		})
	}
}

func requireChangesImage(t *testing.T, p *Provider, ref forge.Ref, changes forge.Changes) {
	t.Helper()

	index := slices.IndexFunc(changes.Files, func(f forge.ChangedFile) bool { return f.Binary && f.ImageURL != "" })

	if index < 0 {
		t.Fatal("no binary image in the changes")
	}

	link := changes.Files[index].ImageURL

	if source := p.ImageSource(ref, link); source.Kind != forge.ImageFetch || source.URL != link {
		t.Fatalf("image source %+v, want ImageFetch of %s", source, link)
	}

	data, err := p.FetchImage(context.Background(), ref, link, images.MaxBytes)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := images.Decode(data); err != nil {
		t.Fatalf("decode: %v", err)
	}
}
