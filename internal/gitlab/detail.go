package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const pipelineGIDPrefix = "gid://gitlab/Ci::Pipeline/"

var errInvalidRef = errors.New("merge request reference needs a repo and a positive number")

type detailResponse struct {
	Project *struct {
		MergeRequest json.RawMessage `json:"mergeRequest"`
	} `json:"project"`
}

type detailExtras struct {
	CreatedAt   time.Time       `json:"createdAt"`
	Assignees   userNodes       `json:"assignees"`
	Description string          `json:"description"`
	Labels      labelNodes      `json:"labels"`
	Diverged    bool            `json:"divergedFromTargetBranch"`
	NeedsRebase bool            `json:"shouldBeRebased"`
	CommitCount int             `json:"commitCount"`
	Discussions discussions     `json:"discussions"`
	Pipeline    *detailPipeline `json:"headPipeline"`
}

type userNodes struct {
	Nodes []*userNode `json:"nodes"`
}

type labelNodes struct {
	Nodes []*struct {
		Title string `json:"title"`
	} `json:"nodes"`
}

type discussions struct {
	PageInfo struct {
		HasNextPage bool `json:"hasNextPage"`
	} `json:"pageInfo"`
	Nodes []*discussionNode `json:"nodes"`
}

type discussionNode struct {
	Resolved   bool `json:"resolved"`
	Resolvable bool `json:"resolvable"`
	Notes      struct {
		Nodes []*noteNode `json:"nodes"`
	} `json:"notes"`
}

type noteNode struct {
	URL       string        `json:"url"`
	Author    userNode      `json:"author"`
	Body      string        `json:"body"`
	CreatedAt time.Time     `json:"createdAt"`
	System    bool          `json:"system"`
	Position  *diffPosition `json:"position"`
}

type diffPosition struct {
	FilePath string `json:"filePath"`
	NewLine  int    `json:"newLine"`
	OldLine  int    `json:"oldLine"`
}

type detailPipeline struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	Duration  int       `json:"duration"`
	SHA       string    `json:"sha"`
	CreatedAt time.Time `json:"createdAt"`
	User      userNode  `json:"user"`
	Stages    struct {
		Nodes []*stageNode `json:"nodes"`
	} `json:"stages"`
}

type stageNode struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Jobs   struct {
		Nodes []*jobNode `json:"nodes"`
	} `json:"jobs"`
}

type jobNode struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Duration int    `json:"duration"`
	WebPath  string `json:"webPath"`
}

func fetchDetail(ctx context.Context, runner Runner, host string, ref forge.Ref) (forge.Detail, error) {
	if ref.Repo == "" || ref.Number <= 0 {
		return forge.Detail{}, errInvalidRef
	}

	vars := map[string]any{"repo": ref.Repo, "iid": strconv.Itoa(ref.Number)}
	data, err := runner.GraphQL(ctx, detailQuery, vars)
	partial, err := splitPartial(err)

	if err != nil {
		return forge.Detail{}, err
	}

	detail, err := parseDetail(data, host, ref)

	if err != nil {
		return forge.Detail{}, err
	}

	return detail, partial
}

func parseDetail(data json.RawMessage, host string, ref forge.Ref) (forge.Detail, error) {
	var response detailResponse

	if err := json.Unmarshal(data, &response); err != nil {
		return forge.Detail{}, fmt.Errorf("decode merge request detail: %w", err)
	}

	if response.Project == nil || isNull(response.Project.MergeRequest) {
		return forge.Detail{}, fmt.Errorf("merge request %s!%d: not found or no access", ref.Repo, ref.Number)
	}

	return detailFromNode(response.Project.MergeRequest, host)
}

func detailFromNode(raw json.RawMessage, host string) (forge.Detail, error) {
	var node mergeRequestNode
	var extras detailExtras

	if err := json.Unmarshal(raw, &node); err != nil {
		return forge.Detail{}, fmt.Errorf("decode merge request detail: %w", err)
	}

	if err := json.Unmarshal(raw, &extras); err != nil {
		return forge.Detail{}, fmt.Errorf("decode merge request detail: %w", err)
	}

	item, err := node.changeRequest()

	if err != nil {
		return forge.Detail{}, err
	}

	return forge.Detail{
		ChangeRequest:    item,
		Assignees:        extras.Assignees.users(),
		CreatedAt:        extras.CreatedAt,
		Description:      extras.Description,
		Labels:           extras.Labels.titles(),
		Diverged:         extras.Diverged,
		NeedsRebase:      extras.NeedsRebase,
		Commits:          extras.CommitCount,
		Threads:          extras.Discussions.threads(),
		ThreadsTruncated: extras.Discussions.PageInfo.HasNextPage,
		Pipeline:         extras.Pipeline.pipeline(host),
	}, nil
}

func (u userNodes) users() []forge.User {
	return mapNonNil(u.Nodes, userNode.user)
}

func (l labelNodes) titles() []string {
	var titles []string

	for _, node := range l.Nodes {
		if node == nil {
			continue
		}

		titles = append(titles, node.Title)
	}

	return titles
}

func (d discussions) threads() []forge.Thread {
	var threads []forge.Thread

	for _, node := range d.Nodes {
		if node == nil {
			continue
		}

		if thread, ok := node.thread(); ok {
			threads = append(threads, thread)
		}
	}

	return threads
}

func (d discussionNode) thread() (forge.Thread, bool) {
	var notes []*noteNode

	for _, note := range d.Notes.Nodes {
		if note != nil {
			notes = append(notes, note)
		}
	}

	if len(notes) == 0 {
		return forge.Thread{}, false
	}

	first := notes[0]
	thread := forge.Thread{Resolved: d.Resolved, Resolvable: d.Resolvable, URL: first.URL}

	if first.Position != nil {
		thread.File = first.Position.FilePath
		thread.Line = first.Position.line()
		thread.OldSide = first.Position.NewLine <= 0 && first.Position.OldLine > 0
	}

	for _, note := range notes {
		thread.Notes = append(thread.Notes, note.note())
	}

	return thread, true
}

func (p diffPosition) line() int {
	if p.NewLine > 0 {
		return p.NewLine
	}

	return p.OldLine
}

func (n noteNode) note() forge.Note {
	return forge.Note{
		Author:    n.Author.user(),
		Body:      n.Body,
		CreatedAt: n.CreatedAt,
		System:    n.System,
	}
}

func (p *detailPipeline) pipeline(host string) *forge.Pipeline {
	if p == nil {
		return nil
	}

	return &forge.Pipeline{
		ID:        strings.TrimPrefix(p.ID, pipelineGIDPrefix),
		Status:    mapPipelineStatus(p.Status),
		Duration:  seconds(p.Duration),
		SHA:       p.SHA,
		CreatedAt: p.CreatedAt,
		User:      p.User.user(),
		Stages: mapNonNil(p.Stages.Nodes, func(node stageNode) forge.Stage {
			return node.stage(host)
		}),
	}
}

func (s stageNode) stage(host string) forge.Stage {
	return forge.Stage{
		Name:   s.Name,
		Status: mapPipelineStatus(s.Status),
		Jobs: mapNonNil(s.Jobs.Nodes, func(node jobNode) forge.Job {
			return node.job(host)
		}),
	}
}

func (j jobNode) job(host string) forge.Job {
	return forge.Job{
		Name:     j.Name,
		Status:   mapPipelineStatus(j.Status),
		Duration: seconds(j.Duration),
		URL:      hostURL(host, j.WebPath),
	}
}

func seconds(value int) time.Duration {
	return time.Duration(value) * time.Second
}

func hostURL(host, path string) string {
	if path == "" {
		return ""
	}

	return "https://" + host + path
}
