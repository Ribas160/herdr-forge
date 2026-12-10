package ui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/theme"
)

func (h *harness) openCartPipeline() {
	h.t.Helper()
	h.openCart()
	h.press("3")
}

func (h *harness) jobPosition() (int, int) {
	return h.model.detail.pipeline.stageCursor, h.model.detail.pipeline.jobCursor
}

func cartWithPipeline(pipeline *forge.Pipeline) forge.Detail {
	detail := designDetail()
	detail.Pipeline = pipeline

	return detail
}

func manyJobs(count int) []forge.Job {
	jobs := make([]forge.Job, 0, count)

	for i := range count {
		jobs = append(jobs, forge.Job{Name: "rspec " + string(rune('a'+i%26)), Status: forge.PipelinePassed, Duration: time.Minute, URL: jobURL(100 + i)})
	}

	return jobs
}

func TestDetailPipelineGolden(t *testing.T) {
	h := detailHarness(t)
	h.openCartPipeline()

	requireGolden(t, h.model)
}

func TestPipelineShowsDesignTexts(t *testing.T) {
	h := detailHarness(t)
	h.openCartPipeline()

	view := viewText(h.model)
	want := []string{
		"Pipeline #20517 · ✗ failed · 6m 41s · fix/SHOP-877-promo-totals @ 9e4b7d2 · started 1d ago by @alice",
		"┌ build ✓ ─",
		"┌ test ✗ ─",
		"┌ deploy ⊘ ─",
		"│   ✓ composer-install 48s",
		"│ ▸ ✗ phpunit 3m 10s",
		"│   ✓ phpstan 1m 05s",
		"│   ✓ phpcs 22s",
		"│   ✓ docker-build 1m 52s",
		"│   ⊘ deploy-staging skipped",
		"phpunit failed after 3m 10s · enter opens the job log in the browser",
		"1-3 section · ←→ stage · ↑↓ job · enter job log in browser · r refresh · esc back",
	}

	for _, text := range want {
		if !strings.Contains(view, text) {
			t.Errorf("view misses %q:\n%s", text, view)
		}
	}
}

func TestPipelineFailedStageHasRedBorder(t *testing.T) {
	h := detailHarness(t)
	h.openCartPipeline()

	stages := h.model.pipelineStages()
	layout := h.model.pipelineLayout(stages, h.model.detailBodyHeight())
	red := h.model.styles.errText.Render("┌ ")
	border := h.model.styles.divider.Render("┌ ")

	if failed := h.model.renderStageCard(stages[1], 1, layout); !strings.HasPrefix(failed[0], red) {
		t.Fatalf("failed stage border not red: %q", failed[0])
	}

	if passed := h.model.renderStageCard(stages[0], 0, layout); !strings.HasPrefix(passed[0], border) {
		t.Fatalf("passed stage border not the border colour: %q", passed[0])
	}
}

func TestPipelineCardsKeepWidth(t *testing.T) {
	h := detailHarness(t)
	h.openCartPipeline()

	stages := h.model.pipelineStages()
	layout := h.model.pipelineLayout(stages, h.model.detailBodyHeight())

	for index, stage := range stages {
		for _, line := range h.model.renderStageCard(stage, index, layout) {
			if lipgloss.Width(line) != layout.cardWidth {
				t.Fatalf("stage %s line width %d, want %d: %q", stage.Name, lipgloss.Width(line), layout.cardWidth, stripANSI(line))
			}
		}
	}

	selected := h.model.jobRow(stages[1].Jobs[0], true, layout.cardWidth-2)
	plain := h.model.jobRow(stages[1].Jobs[0], false, layout.cardWidth-2)

	if selected == plain || !strings.HasPrefix(stripANSI(selected), " ▸ ") {
		t.Fatalf("selected job row not highlighted: %q", stripANSI(selected))
	}
}

func TestPipelineNavigationBounds(t *testing.T) {
	h := detailHarness(t)
	h.openCartPipeline()

	if stage, job := h.jobPosition(); stage != 1 || job != 0 {
		t.Fatalf("cursor does not start on the failed job: stage %d, job %d", stage, job)
	}

	h.pressAll("down", "down", "down", "down")

	if stage, job := h.jobPosition(); stage != 1 || job != 2 {
		t.Fatalf("down moved past the last job: stage %d, job %d", stage, job)
	}

	h.press("right")

	if stage, job := h.jobPosition(); stage != 2 || job != 0 {
		t.Fatalf("right did not clamp the job to the next stage: stage %d, job %d", stage, job)
	}

	h.press("right")

	if stage, _ := h.jobPosition(); stage != 2 {
		t.Fatalf("right moved past the last stage: %d", stage)
	}

	h.pressAll("left", "left", "left", "h")

	if stage, _ := h.jobPosition(); stage != 0 {
		t.Fatalf("left moved before the first stage: %d", stage)
	}

	h.pressAll("j", "up", "up", "k")

	if stage, job := h.jobPosition(); stage != 0 || job != 0 {
		t.Fatalf("up moved above the first job: stage %d, job %d", stage, job)
	}

	h.press("l")

	if stage, _ := h.jobPosition(); stage != 1 {
		t.Fatalf("l did not move right: %d", stage)
	}

	if !strings.Contains(viewText(h.model), "phpunit failed after 3m 10s") {
		t.Fatalf("info line does not follow the cursor:\n%s", viewText(h.model))
	}
}

func TestPipelineEnterOpensJob(t *testing.T) {
	h := detailHarness(t)
	h.openCartPipeline()
	opened := h.recordOpener()
	h.press("down")
	h.press("enter")

	if len(*opened) != 1 || (*opened)[0] != jobURL(4) {
		t.Fatalf("enter opened %+v", *opened)
	}
}

func TestPipelineEnterWithoutJobURLDoesNothing(t *testing.T) {
	pipeline := designPipeline()
	pipeline.Stages[1].Jobs[0].URL = ""
	h := detailHarness(t)
	h.provider.details[cartRef] = cartWithPipeline(pipeline)
	h.openCartPipeline()
	opened := h.recordOpener()
	h.press("enter")

	if len(*opened) != 0 || strings.Contains(viewText(h.model), "enter opens the job log") {
		t.Fatalf("job without URL is openable: %+v", *opened)
	}
}

func TestPipelineEmptyStages(t *testing.T) {
	pipeline := designPipeline()
	pipeline.Stages = append(pipeline.Stages, forge.Stage{Name: "cleanup", Status: forge.PipelineSkipped})
	h := detailHarness(t)
	h.provider.details[cartRef] = cartWithPipeline(pipeline)
	h.openCartPipeline()
	opened := h.recordOpener()
	h.pressAll("right", "right", "down", "up", "enter")

	if stage, job := h.jobPosition(); stage != 3 || job != 0 {
		t.Fatalf("cursor in the empty stage: stage %d, job %d", stage, job)
	}

	view := viewText(h.model)

	for _, text := range []string{"┌ cleanup ⊘ ─", "│ no jobs", "cleanup has no jobs"} {
		if !strings.Contains(view, text) {
			t.Errorf("view misses %q:\n%s", text, view)
		}
	}

	if len(*opened) != 0 {
		t.Fatalf("enter in an empty stage opened %+v", *opened)
	}
}

func TestPipelineWithoutStages(t *testing.T) {
	pipeline := designPipeline()
	pipeline.Stages = nil
	h := detailHarness(t)
	h.provider.details[cartRef] = cartWithPipeline(pipeline)
	h.openCartPipeline()
	h.pressAll("right", "down", "enter")

	view := viewText(h.model)

	if !strings.Contains(view, "Pipeline #20517") || !strings.Contains(view, "No jobs") || strings.Contains(view, "←→ stage") {
		t.Fatalf("pipeline without stages:\n%s", view)
	}
}

func TestNoPipeline(t *testing.T) {
	h := detailHarness(t)
	h.provider.details[cartRef] = cartWithPipeline(nil)
	h.openCartPipeline()
	opened := h.recordOpener()
	h.pressAll("right", "down", "enter")

	view := viewText(h.model)

	if !strings.Contains(view, "No pipeline") || strings.Contains(view, "←→ stage") || strings.Contains(view, "not available yet") {
		t.Fatalf("no pipeline state:\n%s", view)
	}

	if len(*opened) != 0 {
		t.Fatalf("enter without a pipeline opened %+v", *opened)
	}
}

func TestPipelineScrollsLongStage(t *testing.T) {
	pipeline := designPipeline()
	pipeline.Stages[0].Jobs = manyJobs(40)
	h := detailHarness(t)
	h.provider.details[cartRef] = cartWithPipeline(pipeline)
	h.openCartPipeline()
	h.press("left")

	rows := h.model.pipelineLayout(h.model.pipelineStages(), h.model.detailBodyHeight()).jobRows

	if rows >= 40 || !strings.Contains(viewText(h.model), "↓ "+strconv.Itoa(40-rows)+" more") {
		t.Fatalf("long stage not windowed (%d rows):\n%s", rows, viewText(h.model))
	}

	for range 39 {
		h.press("down")
	}

	if h.model.detail.pipeline.jobOffset != 40-rows || !strings.Contains(viewText(h.model), "↑ "+strconv.Itoa(40-rows)+" more") {
		t.Fatalf("cursor not kept visible: offset %d", h.model.detail.pipeline.jobOffset)
	}

	h.press("right")

	if h.model.detail.pipeline.jobOffset != 0 {
		t.Fatalf("job offset kept across stages: %d", h.model.detail.pipeline.jobOffset)
	}
}

func TestPipelineWindowsManyStages(t *testing.T) {
	pipeline := designPipeline()

	for _, name := range []string{"lint", "package", "scan", "release", "smoke", "notify"} {
		pipeline.Stages = append(pipeline.Stages, forge.Stage{Name: name, Status: forge.PipelinePassed, Jobs: []forge.Job{{Name: name + "-job", Status: forge.PipelinePassed, Duration: time.Second}}})
	}

	h := detailHarness(t)
	h.provider.details[cartRef] = cartWithPipeline(pipeline)
	h.send(tea.WindowSizeMsg{Width: 100, Height: 40})
	h.openCartPipeline()

	layout := h.model.pipelineLayout(pipeline.Stages, h.model.detailBodyHeight())

	if layout.visible >= len(pipeline.Stages) || !strings.Contains(viewText(h.model), "more stages →") {
		t.Fatalf("stages not windowed (%d visible):\n%s", layout.visible, viewText(h.model))
	}

	for range 10 {
		h.press("right")
	}

	view := viewText(h.model)

	if !strings.Contains(view, "┌ notify ✓") || !strings.Contains(view, "← ") || strings.Contains(view, "more stages →") {
		t.Fatalf("last stage not scrolled into view:\n%s", view)
	}

	for _, line := range strings.Split(view, "\n") {
		if lipgloss.Width(line) > 100 {
			t.Fatalf("line wider than the pane: %q", line)
		}
	}
}

func TestPipelineRefetchKeepsCursor(t *testing.T) {
	h := detailHarness(t)
	h.openCartPipeline()
	h.pressAll("right", "left", "left")

	fewer := designDetail()
	fewer.Pipeline.Stages = fewer.Pipeline.Stages[:1]
	fewer.Pipeline.Stages[0].Jobs = fewer.Pipeline.Stages[0].Jobs[:1]
	h.press("down")
	h.provider.details[cartRef] = fewer
	h.deliver(h.press("r"))

	if stage, job := h.jobPosition(); stage != 0 || job != 0 {
		t.Fatalf("cursor not clamped after refetch: stage %d, job %d", stage, job)
	}

	h.provider.details[cartRef] = designDetail()
	h.deliver(h.press("r"))

	if stage, _ := h.jobPosition(); stage != 0 {
		t.Fatalf("refetch moved the cursor to the failed job: stage %d", stage)
	}
}

func TestFailedJobPosition(t *testing.T) {
	failedStageOnly := designPipeline()
	failedStageOnly.Stages[1].Jobs[0].Status = forge.PipelinePassed
	tests := []struct {
		name      string
		pipeline  *forge.Pipeline
		wantStage int
		wantJob   int
	}{
		{name: "failed job", pipeline: designPipeline(), wantStage: 1, wantJob: 0},
		{name: "failed stage without failed job", pipeline: failedStageOnly, wantStage: 1, wantJob: 0},
		{name: "nothing failed", pipeline: &forge.Pipeline{Stages: []forge.Stage{{Name: "build"}}}, wantStage: 0, wantJob: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stage, job := failedJobPosition(tt.pipeline)

			if stage != tt.wantStage || job != tt.wantJob {
				t.Fatalf("got stage %d job %d, want %d %d", stage, job, tt.wantStage, tt.wantJob)
			}
		})
	}
}

func TestJobPhrase(t *testing.T) {
	s := newStyles(theme.Mocha())
	tests := []struct {
		job  forge.Job
		want string
	}{
		{job: forge.Job{Status: forge.PipelineFailed, Duration: 190 * time.Second}, want: "failed after 3m 10s"},
		{job: forge.Job{Status: forge.PipelinePassed, Duration: 48 * time.Second}, want: "passed in 48s"},
		{job: forge.Job{Status: forge.PipelineRunning, Duration: 65 * time.Second}, want: "running for 1m 05s"},
		{job: forge.Job{Status: forge.PipelineCanceled, Duration: 5 * time.Second}, want: "canceled after 5s"},
		{job: forge.Job{Status: forge.PipelineManual, Duration: 5 * time.Second}, want: "manual · 5s"},
		{job: forge.Job{Status: forge.PipelinePending}, want: "pending"},
		{job: forge.Job{Status: forge.PipelineSkipped}, want: "skipped"},
		{job: forge.Job{Status: forge.PipelineNone}, want: "unknown"},
	}

	for _, tt := range tests {
		if got := jobPhrase(s, tt.job); got != tt.want {
			t.Errorf("jobPhrase(%s) = %q, want %q", tt.job.Status, got, tt.want)
		}
	}
}

func TestStageColumns(t *testing.T) {
	tests := []struct {
		name               string
		natural, count     int
		width              int
		wantCard, wantSeen int
	}{
		{name: "natural width fits", natural: 30, count: 3, width: 140, wantCard: 30, wantSeen: 3},
		{name: "shrinks to fit all", natural: 60, count: 4, width: 140, wantCard: 34, wantSeen: 4},
		{name: "windows when too narrow", natural: 30, count: 9, width: 100, wantCard: 30, wantSeen: 3},
		{name: "caps wide cards", natural: 90, count: 9, width: 100, wantCard: maxStageWidth, wantSeen: 2},
		{name: "never wider than the pane", natural: 30, count: 2, width: 20, wantCard: 20, wantSeen: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			card, seen := stageColumns(tt.natural, tt.count, tt.width)

			if card != tt.wantCard || seen != tt.wantSeen {
				t.Fatalf("got card %d seen %d, want %d %d", card, seen, tt.wantCard, tt.wantSeen)
			}
		})
	}
}

func TestScrollWindow(t *testing.T) {
	tests := []struct {
		name                        string
		offset, cursor, size, count int
		want                        int
	}{
		{name: "cursor inside", offset: 2, cursor: 3, size: 5, count: 20, want: 2},
		{name: "cursor above", offset: 4, cursor: 1, size: 5, count: 20, want: 1},
		{name: "cursor below", offset: 0, cursor: 9, size: 5, count: 20, want: 5},
		{name: "window grew", offset: 8, cursor: 9, size: 5, count: 10, want: 5},
		{name: "everything fits", offset: 3, cursor: 3, size: 10, count: 4, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scrollWindow(tt.offset, tt.cursor, tt.size, tt.count); got != tt.want {
				t.Fatalf("scrollWindow = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPipelineRendersAtTinyWidths(t *testing.T) {
	for _, width := range []int{0, 1, 2, 3, 5} {
		h := detailHarness(t)
		h.openCartPipeline()
		h.model.Update(tea.WindowSizeMsg{Width: width, Height: 40})

		_ = h.model.View()
	}
}
