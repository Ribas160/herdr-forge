package filter

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

type Sort string

const (
	SortUpdatedDesc   Sort = "updated-desc"
	SortUpdatedAsc    Sort = "updated-asc"
	SortCreatedDesc   Sort = "created-desc"
	SortCreatedAsc    Sort = "created-asc"
	SortRepoAZ        Sort = "repo-az"
	SortRepoZA        Sort = "repo-za"
	SortStatusBlocked Sort = "status-blocked"
	SortStatusReady   Sort = "status-ready"
)

type SortField string

const (
	SortFieldUpdated SortField = "updated"
	SortFieldCreated SortField = "created"
	SortFieldRepo    SortField = "repo"
	SortFieldStatus  SortField = "status"
)

const (
	conflictsRank      = 0
	failedPipelineRank = 1
	firstMergeRank     = 2
)

var mergeRankOrder = []forge.MergeStatus{
	forge.MergeBlocked,
	forge.MergeRebase,
	forge.MergeThreads,
	forge.MergeApproval,
	forge.MergePipeline,
	forge.MergeChecking,
	forge.MergeReady,
	forge.MergeDraft,
	forge.MergeMerged,
	forge.MergeClosed,
}

type sortSpec struct {
	sort      Sort
	field     SortField
	direction string
	label     string
	order     forge.Order
	compare   func(a, b forge.ChangeRequest) int
}

var sortSpecs = []sortSpec{
	{
		sort: SortUpdatedDesc, field: SortFieldUpdated, direction: "newest first", label: "updated ↓",
		order: forge.OrderUpdatedDesc,
	},
	{
		sort: SortUpdatedAsc, field: SortFieldUpdated, direction: "oldest first", label: "updated ↑",
		order: forge.OrderUpdatedAsc,
	},
	{
		sort: SortCreatedDesc, field: SortFieldCreated, direction: "newest first", label: "created ↓",
		order: forge.OrderCreatedDesc,
	},
	{
		sort: SortCreatedAsc, field: SortFieldCreated, direction: "oldest first", label: "created ↑",
		order: forge.OrderCreatedAsc,
	},
	{
		sort: SortRepoAZ, field: SortFieldRepo, direction: "A–Z", label: "repo A–Z",
		order: forge.OrderUpdatedDesc, compare: compareRepos,
	},
	{
		sort: SortRepoZA, field: SortFieldRepo, direction: "Z–A", label: "repo Z–A",
		order: forge.OrderUpdatedDesc, compare: reversed(compareRepos),
	},
	{
		sort: SortStatusBlocked, field: SortFieldStatus, direction: "blocked first", label: "status blocked first",
		order: forge.OrderUpdatedDesc, compare: compareStatus,
	},
	{
		sort: SortStatusReady, field: SortFieldStatus, direction: "ready first", label: "status ready first",
		order: forge.OrderUpdatedDesc, compare: compareStatusReadyFirst,
	},
}

func AllSorts() []Sort {
	sorts := make([]Sort, 0, len(sortSpecs))

	for _, spec := range sortSpecs {
		sorts = append(sorts, spec.sort)
	}

	return sorts
}

func AllSortFields() []SortField {
	fields := make([]SortField, 0, len(sortSpecs))

	for _, spec := range sortSpecs {
		if !slices.Contains(fields, spec.field) {
			fields = append(fields, spec.field)
		}
	}

	return fields
}

func (f SortField) Label() string {
	if f == "" {
		return ""
	}

	return strings.ToUpper(string(f[:1])) + string(f[1:])
}

func (f SortField) First() Sort {
	index := slices.IndexFunc(sortSpecs, func(spec sortSpec) bool {
		return spec.field == f
	})

	if index < 0 {
		return sortSpecs[0].sort
	}

	return sortSpecs[index].sort
}

func (s Sort) spec() sortSpec {
	index := slices.IndexFunc(sortSpecs, func(spec sortSpec) bool {
		return spec.sort == s
	})

	if index < 0 {
		return sortSpecs[0]
	}

	return sortSpecs[index]
}

func (s Sort) Normalized() Sort {
	return s.spec().sort
}

func (s Sort) Label() string {
	return s.spec().label
}

func (s Sort) MenuLabel() string {
	spec := s.spec()

	return spec.field.Label() + " · " + spec.direction
}

func (s Sort) Field() SortField {
	return s.spec().field
}

func (s Sort) DirectionLabel() string {
	return s.spec().direction
}

func (s Sort) Flipped() Sort {
	current := s.spec()
	index := slices.IndexFunc(sortSpecs, func(spec sortSpec) bool {
		return spec.field == current.field && spec.sort != current.sort
	})

	return sortSpecs[index].sort
}

func (s Sort) Order() forge.Order {
	return s.spec().order
}

func (s Sort) Local() bool {
	return s.spec().compare != nil
}

func (s Sort) ShowsCreated() bool {
	order := s.Order()

	return order == forge.OrderCreatedDesc || order == forge.OrderCreatedAsc
}

func Arrange(items []forge.ChangeRequest, s Sort) []forge.ChangeRequest {
	spec := s.spec()

	if spec.compare == nil {
		return forge.SortItems(items, spec.order)
	}

	return arrangeBy(items, spec.compare)
}

func arrangeBy(items []forge.ChangeRequest, compare func(a, b forge.ChangeRequest) int) []forge.ChangeRequest {
	sorted := forge.SortItems(items, forge.OrderUpdatedDesc)
	slices.SortStableFunc(sorted, compare)

	return sorted
}

func compareRepos(a, b forge.ChangeRequest) int {
	return cmp.Compare(strings.ToLower(a.Ref.Repo), strings.ToLower(b.Ref.Repo))
}

func reversed(compare func(a, b forge.ChangeRequest) int) func(a, b forge.ChangeRequest) int {
	return func(a, b forge.ChangeRequest) int {
		return compare(b, a)
	}
}

func compareStatus(a, b forge.ChangeRequest) int {
	return cmp.Compare(statusRank(a), statusRank(b))
}

func compareStatusReadyFirst(a, b forge.ChangeRequest) int {
	return cmp.Compare(readyFirstRank(a), readyFirstRank(b))
}

func readyFirstRank(c forge.ChangeRequest) int {
	rank := statusRank(c)
	readyRank := mergeRank(forge.MergeReady)

	if rank > readyRank {
		return rank
	}

	return readyRank - rank
}

func statusRank(c forge.ChangeRequest) int {
	if hasConflicts(c) {
		return conflictsRank
	}

	if c.State == forge.StateOpen && c.PipelineStatus == forge.PipelineFailed {
		return failedPipelineRank
	}

	return mergeRank(c.Merge)
}

func hasConflicts(c forge.ChangeRequest) bool {
	unfinished := c.State == forge.StateOpen || c.State == forge.StateDraft

	return c.Merge == forge.MergeConflicts || (unfinished && c.HasConflicts)
}

func mergeRank(status forge.MergeStatus) int {
	index := slices.Index(mergeRankOrder, status)

	if index < 0 {
		index = len(mergeRankOrder)
	}

	return firstMergeRank + index
}
