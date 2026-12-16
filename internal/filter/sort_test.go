package filter

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

var sortNow = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

type sortItem struct {
	number   int
	repo     string
	state    forge.State
	merge    forge.MergeStatus
	pipeline forge.PipelineStatus
	updated  int
	created  int
}

func (s sortItem) changeRequest() forge.ChangeRequest {
	c := forge.ChangeRequest{
		Ref:            forge.Ref{Repo: s.repo, Number: s.number},
		State:          s.state,
		Merge:          s.merge,
		PipelineStatus: s.pipeline,
		UpdatedAt:      sortNow.Add(-time.Duration(s.updated) * time.Hour),
	}

	if s.created > 0 {
		c.CreatedAt = sortNow.Add(-time.Duration(s.created) * time.Hour)
	}

	return c
}

func mixedItems() []forge.ChangeRequest {
	items := []sortItem{
		{number: 7, repo: "acme/api", state: closed, merge: forge.MergeClosed, pipeline: forge.PipelineNone, updated: 7, created: 60},
		{number: 3, repo: "acme/shop", state: open, merge: forge.MergePipeline, pipeline: forge.PipelineFailed, updated: 3, created: 50},
		{number: 12, repo: "acme/web", state: open, merge: forge.MergePipeline, pipeline: forge.PipelineRunning, updated: 12, created: 90},
		{number: 1, repo: "acme/Shop", state: open, merge: forge.MergeReady, pipeline: forge.PipelinePassed, updated: 1, created: 100},
		{number: 9, repo: "acme/api", state: open, merge: forge.MergeThreads, pipeline: forge.PipelinePassed, updated: 9, created: 40},
		{number: 4, repo: "acme/api", state: draft, merge: forge.MergeDraft, pipeline: forge.PipelineFailed, updated: 4},
		{number: 13, repo: "acme/web", state: open, merge: forge.MergeReady, pipeline: forge.PipelinePassed, updated: 13, created: 15},
		{number: 2, repo: "acme/billing", state: open, merge: forge.MergeConflicts, pipeline: forge.PipelinePassed, updated: 2, created: 10},
		{number: 10, repo: "acme/billing", state: open, merge: forge.MergeApproval, pipeline: forge.PipelinePassed, updated: 10, created: 70},
		{number: 5, repo: "acme/billing", state: open, merge: forge.MergeBlocked, pipeline: forge.PipelinePassed, updated: 5, created: 200},
		{number: 11, repo: "acme/SHOP", state: open, merge: forge.MergeChecking, pipeline: forge.PipelineRunning, updated: 11, created: 80},
		{number: 6, repo: "acme/Shop", state: merged, merge: forge.MergeMerged, pipeline: forge.PipelinePassed, updated: 6, created: 30},
		{number: 8, repo: "acme/web", state: open, merge: forge.MergeRebase, pipeline: forge.PipelinePassed, updated: 8, created: 20},
	}
	result := make([]forge.ChangeRequest, 0, len(items))

	for _, item := range items {
		result = append(result, item.changeRequest())
	}

	return result
}

func numbers(items []forge.ChangeRequest) []int {
	result := make([]int, 0, len(items))

	for _, item := range items {
		result = append(result, item.Ref.Number)
	}

	return result
}

func TestArrange(t *testing.T) {
	tests := []struct {
		sort Sort
		want []int
	}{
		{sort: SortUpdatedDesc, want: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}},
		{sort: "", want: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}},
		{sort: "random", want: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}},
		{sort: SortUpdatedAsc, want: []int{13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}},
		{sort: SortCreatedDesc, want: []int{2, 13, 8, 6, 9, 3, 7, 10, 11, 12, 1, 5, 4}},
		{sort: SortCreatedAsc, want: []int{5, 1, 12, 11, 10, 7, 3, 9, 6, 8, 13, 2, 4}},
		{sort: SortRepoAZ, want: []int{4, 7, 9, 2, 5, 10, 1, 3, 6, 11, 8, 12, 13}},
		{sort: SortRepoZA, want: []int{8, 12, 13, 1, 3, 6, 11, 2, 5, 10, 4, 7, 9}},
		{sort: SortStatusBlocked, want: []int{2, 3, 5, 8, 9, 10, 12, 11, 1, 13, 4, 6, 7}},
		{sort: SortStatusReady, want: []int{1, 13, 11, 12, 10, 9, 8, 5, 3, 2, 4, 6, 7}},
		{sort: "repo", want: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}},
		{sort: "status", want: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}},
	}

	for _, tt := range tests {
		t.Run(string(tt.sort), func(t *testing.T) {
			if got := numbers(Arrange(mixedItems(), tt.sort)); !slices.Equal(got, tt.want) {
				t.Errorf("Arrange(%q) = %v, want %v", tt.sort, got, tt.want)
			}
		})
	}
}

func TestArrangeDoesNotMutateInput(t *testing.T) {
	for _, sort := range AllSorts() {
		t.Run(string(sort), func(t *testing.T) {
			items := mixedItems()
			before := slices.Clone(items)

			Arrange(items, sort)

			if !reflect.DeepEqual(items, before) {
				t.Errorf("Arrange(%q) changed its input", sort)
			}
		})
	}
}

func TestArrangeBackToUpdatedRestoresUpdatedOrder(t *testing.T) {
	for _, sort := range []Sort{SortStatusBlocked, SortStatusReady, SortRepoAZ, SortRepoZA, SortCreatedAsc} {
		t.Run(string(sort), func(t *testing.T) {
			got := numbers(Arrange(Arrange(mixedItems(), sort), SortUpdatedDesc))
			want := numbers(Arrange(mixedItems(), SortUpdatedDesc))

			if !slices.Equal(got, want) {
				t.Errorf("%q then updated-desc = %v, want %v", sort, got, want)
			}
		})
	}
}

func TestArrangeTiesKeepInputOrder(t *testing.T) {
	items := []forge.ChangeRequest{
		{Ref: forge.Ref{Repo: "acme/shop", Number: 1}, State: open, Merge: forge.MergeReady, UpdatedAt: sortNow},
		{Ref: forge.Ref{Repo: "acme/Shop", Number: 2}, State: open, Merge: forge.MergeReady, UpdatedAt: sortNow},
	}

	for _, sort := range AllSorts() {
		t.Run(string(sort), func(t *testing.T) {
			if got := numbers(Arrange(items, sort)); !slices.Equal(got, []int{1, 2}) {
				t.Errorf("Arrange(%q) = %v, want [1 2]", sort, got)
			}
		})
	}
}

func TestArrangeStatusKeepsInactiveLast(t *testing.T) {
	items := []forge.ChangeRequest{
		{Ref: forge.Ref{Number: 1}, State: open, Merge: "mystery", UpdatedAt: sortNow},
		{Ref: forge.Ref{Number: 2}, State: closed, Merge: forge.MergeClosed, UpdatedAt: sortNow.Add(-time.Hour)},
		{Ref: forge.Ref{Number: 3}, State: draft, Merge: forge.MergeDraft, UpdatedAt: sortNow.Add(-2 * time.Hour)},
		{Ref: forge.Ref{Number: 4}, State: open, Merge: forge.MergeReady, UpdatedAt: sortNow.Add(-3 * time.Hour)},
		{Ref: forge.Ref{Number: 5}, State: open, Merge: forge.MergeConflicts, UpdatedAt: sortNow.Add(-4 * time.Hour)},
	}
	tests := []struct {
		sort Sort
		want []int
	}{
		{sort: SortStatusBlocked, want: []int{5, 4, 3, 2, 1}},
		{sort: SortStatusReady, want: []int{4, 5, 3, 2, 1}},
	}

	for _, tt := range tests {
		t.Run(string(tt.sort), func(t *testing.T) {
			if got := numbers(Arrange(items, tt.sort)); !slices.Equal(got, tt.want) {
				t.Errorf("Arrange(%q) = %v, want %v", tt.sort, got, tt.want)
			}
		})
	}
}

func TestStatusRank(t *testing.T) {
	tests := []struct {
		name string
		item forge.ChangeRequest
		want int
	}{
		{name: "conflicts", item: forge.ChangeRequest{State: open, Merge: forge.MergeConflicts, PipelineStatus: forge.PipelineFailed}, want: 0},
		{name: "conflicts on a draft", item: forge.ChangeRequest{State: draft, Merge: forge.MergeConflicts}, want: 0},
		{name: "conflicts flag while checking", item: forge.ChangeRequest{State: open, HasConflicts: true, Merge: forge.MergeChecking}, want: 0},
		{name: "conflicts flag on a draft", item: forge.ChangeRequest{State: draft, HasConflicts: true, Merge: forge.MergeDraft}, want: 0},
		{name: "conflicts flag on a merged MR", item: forge.ChangeRequest{State: merged, HasConflicts: true, Merge: forge.MergeMerged}, want: 10},
		{name: "conflicts flag on a closed MR", item: forge.ChangeRequest{State: closed, HasConflicts: true, Merge: forge.MergeClosed}, want: 11},
		{name: "failed pipeline on an open MR", item: forge.ChangeRequest{State: open, Merge: forge.MergeReady, PipelineStatus: forge.PipelineFailed}, want: 1},
		{name: "failed pipeline on a draft", item: forge.ChangeRequest{State: draft, Merge: forge.MergeDraft, PipelineStatus: forge.PipelineFailed}, want: 9},
		{name: "failed pipeline on a merged MR", item: forge.ChangeRequest{State: merged, Merge: forge.MergeMerged, PipelineStatus: forge.PipelineFailed}, want: 10},
		{name: "blocked", item: forge.ChangeRequest{State: open, Merge: forge.MergeBlocked}, want: 2},
		{name: "rebase", item: forge.ChangeRequest{State: open, Merge: forge.MergeRebase}, want: 3},
		{name: "threads", item: forge.ChangeRequest{State: open, Merge: forge.MergeThreads}, want: 4},
		{name: "approval", item: forge.ChangeRequest{State: open, Merge: forge.MergeApproval}, want: 5},
		{name: "pipeline", item: forge.ChangeRequest{State: open, Merge: forge.MergePipeline, PipelineStatus: forge.PipelineRunning}, want: 6},
		{name: "checking", item: forge.ChangeRequest{State: open, Merge: forge.MergeChecking}, want: 7},
		{name: "ready", item: forge.ChangeRequest{State: open, Merge: forge.MergeReady}, want: 8},
		{name: "draft", item: forge.ChangeRequest{State: draft, Merge: forge.MergeDraft}, want: 9},
		{name: "merged", item: forge.ChangeRequest{State: merged, Merge: forge.MergeMerged}, want: 10},
		{name: "closed", item: forge.ChangeRequest{State: closed, Merge: forge.MergeClosed}, want: 11},
		{name: "unknown merge status last", item: forge.ChangeRequest{State: open, Merge: "mystery"}, want: 12},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := statusRank(tt.item); got != tt.want {
				t.Errorf("statusRank() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSortProperties(t *testing.T) {
	tests := []struct {
		sort         Sort
		normalized   Sort
		label        string
		menuLabel    string
		direction    string
		field        SortField
		flipped      Sort
		order        forge.Order
		local        bool
		showsCreated bool
	}{
		{
			sort: SortUpdatedDesc, normalized: SortUpdatedDesc, label: "updated ↓", menuLabel: "Updated · newest first",
			direction: "newest first", field: SortFieldUpdated, flipped: SortUpdatedAsc, order: forge.OrderUpdatedDesc,
		},
		{
			sort: SortUpdatedAsc, normalized: SortUpdatedAsc, label: "updated ↑", menuLabel: "Updated · oldest first",
			direction: "oldest first", field: SortFieldUpdated, flipped: SortUpdatedDesc, order: forge.OrderUpdatedAsc,
		},
		{
			sort: SortCreatedDesc, normalized: SortCreatedDesc, label: "created ↓", menuLabel: "Created · newest first",
			direction: "newest first", field: SortFieldCreated, flipped: SortCreatedAsc, order: forge.OrderCreatedDesc,
			showsCreated: true,
		},
		{
			sort: SortCreatedAsc, normalized: SortCreatedAsc, label: "created ↑", menuLabel: "Created · oldest first",
			direction: "oldest first", field: SortFieldCreated, flipped: SortCreatedDesc, order: forge.OrderCreatedAsc,
			showsCreated: true,
		},
		{
			sort: SortRepoAZ, normalized: SortRepoAZ, label: "repo A–Z", menuLabel: "Repo · A–Z",
			direction: "A–Z", field: SortFieldRepo, flipped: SortRepoZA, order: forge.OrderUpdatedDesc, local: true,
		},
		{
			sort: SortRepoZA, normalized: SortRepoZA, label: "repo Z–A", menuLabel: "Repo · Z–A",
			direction: "Z–A", field: SortFieldRepo, flipped: SortRepoAZ, order: forge.OrderUpdatedDesc, local: true,
		},
		{
			sort: SortStatusBlocked, normalized: SortStatusBlocked, label: "status blocked first",
			menuLabel: "Status · blocked first", direction: "blocked first", field: SortFieldStatus,
			flipped: SortStatusReady, order: forge.OrderUpdatedDesc, local: true,
		},
		{
			sort: SortStatusReady, normalized: SortStatusReady, label: "status ready first",
			menuLabel: "Status · ready first", direction: "ready first", field: SortFieldStatus,
			flipped: SortStatusBlocked, order: forge.OrderUpdatedDesc, local: true,
		},
		{
			sort: "", normalized: SortUpdatedDesc, label: "updated ↓", menuLabel: "Updated · newest first",
			direction: "newest first", field: SortFieldUpdated, flipped: SortUpdatedAsc, order: forge.OrderUpdatedDesc,
		},
		{
			sort: "random", normalized: SortUpdatedDesc, label: "updated ↓", menuLabel: "Updated · newest first",
			direction: "newest first", field: SortFieldUpdated, flipped: SortUpdatedAsc, order: forge.OrderUpdatedDesc,
		},
		{
			sort: "repo", normalized: SortUpdatedDesc, label: "updated ↓", menuLabel: "Updated · newest first",
			direction: "newest first", field: SortFieldUpdated, flipped: SortUpdatedAsc, order: forge.OrderUpdatedDesc,
		},
		{
			sort: "status", normalized: SortUpdatedDesc, label: "updated ↓", menuLabel: "Updated · newest first",
			direction: "newest first", field: SortFieldUpdated, flipped: SortUpdatedAsc, order: forge.OrderUpdatedDesc,
		},
	}

	for _, tt := range tests {
		t.Run(string(tt.sort), func(t *testing.T) {
			if got := tt.sort.Normalized(); got != tt.normalized {
				t.Errorf("Normalized() = %q, want %q", got, tt.normalized)
			}

			if got := tt.sort.Label(); got != tt.label {
				t.Errorf("Label() = %q, want %q", got, tt.label)
			}

			if got := tt.sort.MenuLabel(); got != tt.menuLabel {
				t.Errorf("MenuLabel() = %q, want %q", got, tt.menuLabel)
			}

			if got := tt.sort.DirectionLabel(); got != tt.direction {
				t.Errorf("DirectionLabel() = %q, want %q", got, tt.direction)
			}

			if got := tt.sort.Field(); got != tt.field {
				t.Errorf("Field() = %q, want %q", got, tt.field)
			}

			if got := tt.sort.Flipped(); got != tt.flipped {
				t.Errorf("Flipped() = %q, want %q", got, tt.flipped)
			}

			if got := tt.sort.Order(); got != tt.order {
				t.Errorf("Order() = %q, want %q", got, tt.order)
			}

			if got := tt.sort.Local(); got != tt.local {
				t.Errorf("Local() = %v, want %v", got, tt.local)
			}

			if got := tt.sort.ShowsCreated(); got != tt.showsCreated {
				t.Errorf("ShowsCreated() = %v, want %v", got, tt.showsCreated)
			}
		})
	}
}

func TestFlippedRoundTrip(t *testing.T) {
	for _, sort := range AllSorts() {
		t.Run(string(sort), func(t *testing.T) {
			flipped := sort.Flipped()

			if flipped == sort || flipped.Field() != sort.Field() {
				t.Errorf("Flipped() = %q, want the other direction of %q", flipped, sort.Field())
			}

			if got := flipped.Flipped(); got != sort {
				t.Errorf("Flipped().Flipped() = %q, want %q", got, sort)
			}
		})
	}
}

func TestAllSortsInMenuOrder(t *testing.T) {
	want := []Sort{
		SortUpdatedDesc, SortUpdatedAsc, SortCreatedDesc, SortCreatedAsc,
		SortRepoAZ, SortRepoZA, SortStatusBlocked, SortStatusReady,
	}

	if got := AllSorts(); !slices.Equal(got, want) {
		t.Errorf("AllSorts() = %v, want %v", got, want)
	}
}

func TestAllSortFieldsInMenuOrder(t *testing.T) {
	want := []SortField{SortFieldUpdated, SortFieldCreated, SortFieldRepo, SortFieldStatus}

	if got := AllSortFields(); !slices.Equal(got, want) {
		t.Errorf("AllSortFields() = %v, want %v", got, want)
	}
}

func TestSortFieldProperties(t *testing.T) {
	tests := []struct {
		field SortField
		label string
		first Sort
	}{
		{field: SortFieldUpdated, label: "Updated", first: SortUpdatedDesc},
		{field: SortFieldCreated, label: "Created", first: SortCreatedDesc},
		{field: SortFieldRepo, label: "Repo", first: SortRepoAZ},
		{field: SortFieldStatus, label: "Status", first: SortStatusBlocked},
		{field: "", label: "", first: SortUpdatedDesc},
		{field: "stars", label: "Stars", first: SortUpdatedDesc},
	}

	for _, tt := range tests {
		t.Run(string(tt.field), func(t *testing.T) {
			if got := tt.field.Label(); got != tt.label {
				t.Errorf("Label() = %q, want %q", got, tt.label)
			}

			if got := tt.field.First(); got != tt.first {
				t.Errorf("First() = %q, want %q", got, tt.first)
			}
		})
	}
}

func TestQueryOrderFollowsSort(t *testing.T) {
	tests := []struct {
		sort Sort
		want forge.Order
	}{
		{sort: SortUpdatedDesc, want: forge.OrderUpdatedDesc},
		{sort: SortUpdatedAsc, want: forge.OrderUpdatedAsc},
		{sort: SortCreatedDesc, want: forge.OrderCreatedDesc},
		{sort: SortCreatedAsc, want: forge.OrderCreatedAsc},
		{sort: SortRepoAZ, want: forge.OrderUpdatedDesc},
		{sort: SortRepoZA, want: forge.OrderUpdatedDesc},
		{sort: SortStatusBlocked, want: forge.OrderUpdatedDesc},
		{sort: SortStatusReady, want: forge.OrderUpdatedDesc},
		{sort: "", want: forge.OrderUpdatedDesc},
		{sort: "random", want: forge.OrderUpdatedDesc},
	}

	for _, tt := range tests {
		t.Run(string(tt.sort), func(t *testing.T) {
			f := Default(TabAssigned, "alice")
			f.Sort = tt.sort

			q, err := f.Query("alice")

			if err != nil {
				t.Fatalf("Query() error = %v", err)
			}

			if q.Order != tt.want {
				t.Errorf("Query().Order = %q, want %q", q.Order, tt.want)
			}
		})
	}
}

func TestSummaryEndsWithSort(t *testing.T) {
	tests := []struct {
		sort Sort
		want string
	}{
		{sort: SortUpdatedDesc, want: "updated ↓"},
		{sort: SortUpdatedAsc, want: "updated ↑"},
		{sort: SortCreatedDesc, want: "created ↓"},
		{sort: SortCreatedAsc, want: "created ↑"},
		{sort: SortRepoAZ, want: "repo A–Z"},
		{sort: SortRepoZA, want: "repo Z–A"},
		{sort: SortStatusBlocked, want: "status blocked first"},
		{sort: SortStatusReady, want: "status ready first"},
		{sort: "status", want: "updated ↓"},
		{sort: "", want: "updated ↓"},
	}

	for _, tt := range tests {
		t.Run(string(tt.sort), func(t *testing.T) {
			f := Default(TabReview, "alice")
			f.Search = "cart"
			f.Sort = tt.sort

			summary := f.Summary()
			last := summary[len(summary)-1]

			if last != (SummaryItem{Key: "sort", Value: tt.want}) {
				t.Errorf("last summary item = %+v, want sort %q", last, tt.want)
			}
		})
	}
}
