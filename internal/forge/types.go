package forge

import (
	"slices"
	"strconv"
	"time"
)

type State string

const (
	StateOpen   State = "open"
	StateDraft  State = "draft"
	StateMerged State = "merged"
	StateClosed State = "closed"
)

type PipelineStatus string

const (
	PipelinePassed   PipelineStatus = "passed"
	PipelineFailed   PipelineStatus = "failed"
	PipelineRunning  PipelineStatus = "running"
	PipelinePending  PipelineStatus = "pending"
	PipelineCanceled PipelineStatus = "canceled"
	PipelineSkipped  PipelineStatus = "skipped"
	PipelineManual   PipelineStatus = "manual"
	PipelineNone     PipelineStatus = "none"
)

type MergeStatus string

const (
	MergeReady     MergeStatus = "ready"
	MergeChecking  MergeStatus = "checking"
	MergeConflicts MergeStatus = "conflicts"
	MergeDraft     MergeStatus = "draft"
	MergePipeline  MergeStatus = "pipeline"
	MergeRebase    MergeStatus = "rebase"
	MergeApproval  MergeStatus = "approval"
	MergeThreads   MergeStatus = "threads"
	MergeBlocked   MergeStatus = "blocked"
	MergeMerged    MergeStatus = "merged"
	MergeClosed    MergeStatus = "closed"
)

type ReviewState string

const (
	ReviewPending          ReviewState = "pending"
	ReviewStarted          ReviewState = "started"
	ReviewReviewed         ReviewState = "reviewed"
	ReviewChangesRequested ReviewState = "changes_requested"
	ReviewApproved         ReviewState = "approved"
)

type Role string

const (
	RoleAssignee Role = "assignee"
	RoleReviewer Role = "reviewer"
	RoleAuthor   Role = "author"
)

type DraftFilter string

const (
	DraftAny      DraftFilter = "any"
	DraftOnly     DraftFilter = "only"
	DraftExcluded DraftFilter = "excluded"
)

type User struct {
	Username string
	Name     string
}

type Reviewer struct {
	User
	State    ReviewState
	Approved bool
}

type Ref struct {
	Repo   string
	Number int
}

type Terms struct {
	Name           string
	Noun           string
	NounPlural     string
	LongNounPlural string
	RefPrefix      string
	Tool           string
	PipelineNoun   string
	// ExactApprovals is false when the provider cannot say how many approvals a change needs, only whether
	// it still needs one; the UI then names the review decision instead of showing "N of M".
	ExactApprovals bool
}

type ChangeRequest struct {
	Ref               Ref
	Title             string
	URL               string
	State             State
	Author            User
	Reviewers         []Reviewer
	SourceBranch      string
	TargetBranch      string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	HasConflicts      bool
	Merge             MergeStatus
	PipelineStatus    PipelineStatus
	ApprovalsGiven    int
	ApprovalsRequired int
	Comments          int
	ThreadsResolved   int
	ThreadsResolvable int
	Additions         int
	Deletions         int
	Files             int
}

type Note struct {
	Author    User
	Body      string
	CreatedAt time.Time
	System    bool
}

type Thread struct {
	Resolved   bool
	Resolvable bool
	File       string
	Line       int
	// OldSide means Line counts in the old version of File (a comment on a removed line).
	OldSide bool
	// Outdated means the commented code changed since; Line is where it was then.
	Outdated bool
	URL      string
	Notes    []Note
}

type Job struct {
	Name     string
	Status   PipelineStatus
	Duration time.Duration
	URL      string
}

type Stage struct {
	Name   string
	Status PipelineStatus
	Jobs   []Job
}

type Pipeline struct {
	ID        string
	Status    PipelineStatus
	Duration  time.Duration
	SHA       string
	CreatedAt time.Time
	User      User
	Stages    []Stage
}

type Detail struct {
	ChangeRequest
	Assignees        []User
	Description      string
	Labels           []string
	Diverged         bool
	NeedsRebase      bool
	Commits          int
	Threads          []Thread
	ThreadsTruncated bool
	Pipeline         *Pipeline
}

type StateGroup struct {
	State State
	Draft DraftFilter
}

type Query struct {
	Groups       []StateGroup
	Repos        []string
	Root         Role
	RootIsViewer bool
	Assignee     string
	Reviewer     string
	Author       string
	Search       string
	Order        Order
	Counts       []CountQuery
}

type CountQuery struct {
	Tab   string
	Query Query
}

type Page struct {
	Items        []ChangeRequest
	Total        int
	Capped       bool
	TabCounts    map[string]int
	MissingRepos []string
}

func (r Ref) String(terms Terms) string {
	return terms.RefPrefix + strconv.Itoa(r.Number)
}

func (c ChangeRequest) ThreadsOpen() int {
	return max(c.ThreadsResolvable-c.ThreadsResolved, 0)
}

func (c ChangeRequest) ApprovalsMissing() int {
	return max(c.ApprovalsRequired-c.ApprovalsGiven, 0)
}

// ReviewDecision words the approval state for providers without exact approval counts; "" means none required.
func (c ChangeRequest) ReviewDecision() string {
	switch {
	case c.ApprovalsMissing() > 0 && c.changesRequested():
		return "changes requested"
	case c.ApprovalsMissing() > 0:
		return "review required"
	case c.ApprovalsGiven > 0:
		return "approved"
	}

	return ""
}

func (c ChangeRequest) changesRequested() bool {
	return slices.ContainsFunc(c.Reviewers, func(r Reviewer) bool {
		return r.State == ReviewChangesRequested
	})
}
