package github

import (
	"slices"
	"strconv"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	typeCheckRun      = "CheckRun"
	typeStatusContext = "StatusContext"
	statusesStage     = "statuses"
	checksStage       = "checks"
)

type rollupNode struct {
	State    string `json:"state"`
	Contexts struct {
		Nodes []*contextNode `json:"nodes"`
	} `json:"contexts"`
}

type contextNode struct {
	Typename    string         `json:"__typename"`
	Name        string         `json:"name"`
	Status      string         `json:"status"`
	Conclusion  string         `json:"conclusion"`
	DetailsURL  string         `json:"detailsUrl"`
	URL         string         `json:"url"`
	StartedAt   *time.Time     `json:"startedAt"`
	CompletedAt *time.Time     `json:"completedAt"`
	CheckSuite  *checkSuiteRef `json:"checkSuite"`
	Context     string         `json:"context"`
	State       string         `json:"state"`
	TargetURL   string         `json:"targetUrl"`
	CreatedAt   *time.Time     `json:"createdAt"`
}

type checkSuiteRef struct {
	App         *namedNode      `json:"app"`
	WorkflowRun *workflowRunRef `json:"workflowRun"`
}

type namedNode struct {
	Name string `json:"name"`
}

type workflowRunRef struct {
	DatabaseID int       `json:"databaseId"`
	Workflow   namedNode `json:"workflow"`
}

type pipelineBuilder struct {
	stages  []forge.Stage
	runIDs  []int
	others  int
	started *time.Time
	ended   *time.Time
	running bool
}

func (r *rollupNode) pipeline(sha string) *forge.Pipeline {
	if r == nil {
		return nil
	}

	builder := &pipelineBuilder{}

	for _, node := range r.Contexts.Nodes {
		if node != nil {
			builder.add(*node)
		}
	}

	pipeline := &forge.Pipeline{Status: mapRollupStatus(r.State), SHA: sha, Stages: builder.finishedStages()}

	if builder.started != nil {
		pipeline.CreatedAt = *builder.started
	}

	if runID, ok := builder.singleRun(); ok {
		pipeline.ID = strconv.Itoa(runID)
		pipeline.Duration = builder.duration()
	}

	return pipeline
}

func (b *pipelineBuilder) add(node contextNode) {
	switch node.Typename {
	case typeCheckRun:
		b.addCheckRun(node)
	case typeStatusContext:
		b.others++
		b.track(node.CreatedAt, nil, false)
		b.addJob(statusesStage, forge.Job{Name: node.Context, Status: mapRollupStatus(node.State), URL: node.TargetURL})
	}
}

func (b *pipelineBuilder) addCheckRun(node contextNode) {
	stage := checksStage

	switch {
	case node.CheckSuite != nil && node.CheckSuite.WorkflowRun != nil:
		stage = node.CheckSuite.WorkflowRun.Workflow.Name
		b.addRun(node.CheckSuite.WorkflowRun.DatabaseID)
	case node.CheckSuite != nil && node.CheckSuite.App != nil:
		stage = node.CheckSuite.App.Name
		b.others++
	default:
		b.others++
	}

	status := mapCheckRun(node.Status, node.Conclusion)
	b.track(node.StartedAt, node.CompletedAt, node.Conclusion == "")
	b.addJob(stage, forge.Job{Name: node.Name, Status: status, Duration: span(node.StartedAt, node.CompletedAt), URL: firstNonEmpty(node.DetailsURL, node.URL)})
}

func (b *pipelineBuilder) addRun(id int) {
	if !slices.Contains(b.runIDs, id) {
		b.runIDs = append(b.runIDs, id)
	}
}

func (b *pipelineBuilder) track(started, ended *time.Time, running bool) {
	if started != nil && (b.started == nil || started.Before(*b.started)) {
		b.started = started
	}

	if ended != nil && (b.ended == nil || ended.After(*b.ended)) {
		b.ended = ended
	}

	b.running = b.running || running
}

func (b *pipelineBuilder) addJob(stage string, job forge.Job) {
	for i := range b.stages {
		if b.stages[i].Name == stage {
			b.stages[i].Jobs = append(b.stages[i].Jobs, job)

			return
		}
	}

	b.stages = append(b.stages, forge.Stage{Name: stage, Jobs: []forge.Job{job}})
}

func (b *pipelineBuilder) finishedStages() []forge.Stage {
	for i := range b.stages {
		b.stages[i].Status = stageStatus(b.stages[i].Jobs)
	}

	return b.stages
}

func (b *pipelineBuilder) singleRun() (int, bool) {
	if len(b.runIDs) != 1 || b.others > 0 {
		return 0, false
	}

	return b.runIDs[0], true
}

func (b *pipelineBuilder) duration() time.Duration {
	if b.running {
		return 0
	}

	return span(b.started, b.ended)
}

func span(started, ended *time.Time) time.Duration {
	if started == nil || ended == nil || ended.Before(*started) {
		return 0
	}

	return ended.Sub(*started).Truncate(time.Second)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}

	return ""
}
