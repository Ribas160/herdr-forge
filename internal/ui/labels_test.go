package ui

import (
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-forge/internal/forge"
	"github.com/Ribas160/herdr-forge/internal/theme"
)

func TestStateLabels(t *testing.T) {
	s := newStyles(theme.Mocha())
	tests := []struct {
		state forge.State
		want  label
	}{
		{state: forge.StateOpen, want: label{text: "● open", style: s.green}},
		{state: forge.StateDraft, want: label{text: "◐ draft", style: s.peach}},
		{state: forge.StateMerged, want: label{text: "◆ merged", style: s.mauve}},
		{state: forge.StateClosed, want: label{text: "○ closed", style: s.errText}},
	}

	for _, tt := range tests {
		t.Run(string(tt.state), func(t *testing.T) {
			requireLabel(t, s.stateLabel(tt.state), tt.want)
		})
	}
}

func TestMergeLabels(t *testing.T) {
	s := newStyles(theme.Mocha())
	tests := []struct {
		status forge.MergeStatus
		want   label
	}{
		{status: forge.MergeReady, want: label{text: "ready to merge", style: s.green}},
		{status: forge.MergeConflicts, want: label{text: "✗ conflicts", style: s.errText}},
		{status: forge.MergeRebase, want: label{text: "needs rebase", style: s.yellow}},
		{status: forge.MergePipeline, want: label{text: "pipeline must pass", style: s.yellow}},
		{status: forge.MergeApproval, want: label{text: "needs approval", style: s.yellow}},
		{status: forge.MergeThreads, want: label{text: "open threads", style: s.yellow}},
		{status: forge.MergeBlocked, want: label{text: "blocked", style: s.yellow}},
		{status: forge.MergeDraft, want: label{text: "draft", style: s.dim}},
		{status: forge.MergeMerged, want: label{text: "merged", style: s.mauve}},
		{status: forge.MergeClosed, want: label{text: "closed", style: s.dim}},
		{status: forge.MergeChecking, want: label{text: "checking…", style: s.dim}},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			requireLabel(t, s.mergeLabel(tt.status, gitlabTerms), tt.want)
		})
	}
}

func TestProviderWordedLabels(t *testing.T) {
	s := newStyles(theme.Mocha())
	reviewRequired := forge.ChangeRequest{ApprovalsGiven: 1, ApprovalsRequired: 2}

	requireLabel(t, s.mergeLabel(forge.MergePipeline, githubTerms), label{text: "checks must pass", style: s.yellow})
	requireLabel(t, s.approvalsLabel(reviewRequired, gitlabTerms), label{text: "✓ 1/2", style: s.yellow})
	requireLabel(t, s.approvalsLabel(reviewRequired, githubTerms), label{text: "✓ 1", style: s.yellow})
	requireLabel(t, s.approvalsLabel(forge.ChangeRequest{ApprovalsGiven: 1, ApprovalsRequired: 1}, githubTerms), label{text: "✓ 1", style: s.green})
	requireLabel(t, s.approvalsLabel(forge.ChangeRequest{}, githubTerms), label{text: "✓ 0", style: s.dim})
}

func TestApprovalsWording(t *testing.T) {
	bob := forge.Reviewer{User: forge.User{Username: "bob"}, State: forge.ReviewPending}
	carol := forge.Reviewer{User: forge.User{Username: "carol"}, State: forge.ReviewChangesRequested}
	tests := []struct {
		name       string
		change     forge.ChangeRequest
		terms      forge.Terms
		wantList   string
		wantDetail string
	}{
		{name: "gitlab counts", change: forge.ChangeRequest{ApprovalsGiven: 1, ApprovalsRequired: 2, Reviewers: []forge.Reviewer{bob}}, terms: gitlabTerms, wantList: "1 of 2 · waiting for @bob", wantDetail: "1 of 2 required · @bob pending"},
		{name: "gitlab none required", change: forge.ChangeRequest{}, terms: gitlabTerms, wantList: "none required", wantDetail: "none required"},
		{name: "github review required", change: forge.ChangeRequest{ApprovalsGiven: 1, ApprovalsRequired: 2, Reviewers: []forge.Reviewer{bob}}, terms: githubTerms, wantList: "review required · waiting for @bob", wantDetail: "review required · @bob pending"},
		{name: "github changes requested", change: forge.ChangeRequest{ApprovalsRequired: 1, Reviewers: []forge.Reviewer{carol}}, terms: githubTerms, wantList: "changes requested · waiting for @carol", wantDetail: "changes requested · @carol requested changes"},
		{name: "github approved", change: forge.ChangeRequest{ApprovalsGiven: 1, ApprovalsRequired: 1}, terms: githubTerms, wantList: "approved", wantDetail: "approved"},
		{name: "github nothing required", change: forge.ChangeRequest{}, terms: githubTerms, wantList: "none required", wantDetail: "none required"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := approvalsText(tt.change, tt.terms); got != tt.wantList {
				t.Errorf("approvalsText = %q, want %q", got, tt.wantList)
			}

			if got := approvalsDetail(tt.change, tt.terms); got != tt.wantDetail {
				t.Errorf("approvalsDetail = %q, want %q", got, tt.wantDetail)
			}
		})
	}
}

func requireLabel(t *testing.T, got, want label) {
	t.Helper()

	if got.text != want.text || !sameColour(got.style, want.style) {
		t.Fatalf("label %q (%v), want %q (%v)", got.text, got.style.GetForeground(), want.text, want.style.GetForeground())
	}
}

func sameColour(a, b lipgloss.Style) bool {
	return a.GetForeground() == b.GetForeground()
}

func TestGlyphsAndWords(t *testing.T) {
	s := newStyles(theme.Mocha())
	tests := []struct {
		name      string
		glyph     label
		word      string
		wantGlyph string
		wantWord  string
	}{
		{name: "draft state", glyph: s.stateGlyph(forge.StateDraft), wantGlyph: "◐"},
		{name: "failed pipeline", glyph: s.pipelineGlyph(forge.PipelineFailed), word: statusWord(s, forge.PipelineFailed), wantGlyph: "✗", wantWord: "failed"},
		{name: "no CI", glyph: s.pipelineGlyph(forge.PipelineNone), word: statusWord(s, forge.PipelineNone), wantGlyph: "–", wantWord: "unknown"},
		{name: "manual", glyph: s.pipelineGlyph(forge.PipelineManual), word: statusWord(s, forge.PipelineManual), wantGlyph: "○", wantWord: "manual"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.glyph.text != tt.wantGlyph || tt.word != tt.wantWord {
				t.Fatalf("glyph %q word %q, want %q %q", tt.glyph.text, tt.word, tt.wantGlyph, tt.wantWord)
			}
		})
	}
}

func TestCheckbox(t *testing.T) {
	s := newStyles(theme.Mocha())

	requireLabel(t, s.checkbox(true), label{text: "[x]", style: s.green})
	requireLabel(t, s.checkbox(false), label{text: "[ ]", style: s.dim})
	requireLabel(t, s.radio(true), label{text: "(•)", style: s.green})
	requireLabel(t, s.radio(false), label{text: "( )", style: s.dim})
}
