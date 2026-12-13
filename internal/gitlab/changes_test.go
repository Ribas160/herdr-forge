package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	headSHA       = "0123456789abcdef0123456789abcdef01234567"
	firstDiffPage = "GET projects/acme%2Fshop/merge_requests/409/diffs?page=1&per_page=100"
	mrDiffsURL    = "https://gitlab.example.com/acme/shop/-/merge_requests/409/diffs"
)

func TestChangesQueryGolden(t *testing.T) {
	goldenQuery(t, "changes", changesQuery)
}

func TestFetchChangesMixed(t *testing.T) {
	runner := newFixtureRunner(t, "changes_mixed.json")

	got, err := NewProvider(testHost, runner).Changes(context.Background(), shopRef())

	if err != nil {
		t.Fatalf("Changes() error = %v", err)
	}

	call := runner.call(t, "Changes")

	if want := map[string]any{"repo": "acme/shop", "iid": "409"}; !reflect.DeepEqual(call.vars, want) {
		t.Errorf("vars = %#v, want %#v", call.vars, want)
	}

	if got.Total != 8 || !got.Truncated || got.URL != mrDiffsURL || len(got.Files) != 7 {
		t.Fatalf("Changes() = total %d, truncated %v, url %q, %d files", got.Total, got.Truncated, got.URL, len(got.Files))
	}

	tests := []struct {
		index int
		want  forge.ChangedFile
	}{
		{index: 0, want: forge.ChangedFile{
			OldPath: "src/Service/CouponService.php", NewPath: "src/Service/CouponService.php", Status: forge.FileModified,
			Additions: 2, Deletions: 1, URL: mrDiffsURL + "#" + fileHash("src/Service/CouponService.php"),
			Hunks: forge.ParseDiff("@@ -10,3 +10,4 @@ final class CouponService\n     {\n-        return 0;\n+        $total = 0;\n+        return $total;\n     }\n"),
		}},
		{index: 2, want: forge.ChangedFile{
			OldPath: "src/Legacy.php", NewPath: "src/Legacy.php", Status: forge.FileDeleted, Deletions: 2,
			URL: mrDiffsURL + "#" + fileHash("src/Legacy.php"), Hunks: forge.ParseDiff("@@ -1,2 +0,0 @@\n-<?php\n-// gone\n"),
		}},
		{index: 4, want: forge.ChangedFile{
			OldPath: "public/img/banner.png", NewPath: "public/img/banner.png", Status: forge.FileAdded, Binary: true,
			URL:      mrDiffsURL + "#" + fileHash("public/img/banner.png"),
			ImageURL: "https://gitlab.example.com/acme/shop/-/raw/" + headSHA + "/public/img/banner.png",
		}},
		{index: 5, want: forge.ChangedFile{
			OldPath: "var/fixtures/orders.sql", NewPath: "var/fixtures/orders.sql", Status: forge.FileAdded, Additions: 4200,
			TooLarge: true, URL: mrDiffsURL + "#" + fileHash("var/fixtures/orders.sql"),
		}},
		{index: 6, want: forge.ChangedFile{
			OldPath: "docs/notes.md", NewPath: "docs/notes.md", Status: forge.FileModified, TooLarge: true,
			URL: mrDiffsURL + "#" + fileHash("docs/notes.md"),
		}},
	}

	for _, tt := range tests {
		if !reflect.DeepEqual(got.Files[tt.index], tt.want) {
			t.Errorf("file %d =\n%#v\nwant\n%#v", tt.index, got.Files[tt.index], tt.want)
		}
	}

	renamed := got.Files[3]

	if renamed.Status != forge.FileRenamed || renamed.OldPath != "src/OrderController.php" || len(renamed.Hunks[0].Lines) != 2 {
		t.Errorf("renamed file = %+v", renamed)
	}

	if added := got.Files[1]; added.Status != forge.FileAdded || added.Additions != 2 || added.ImageURL != "" {
		t.Errorf("added file = %+v", added)
	}
}

func TestFetchChangesPages(t *testing.T) {
	tests := []struct {
		name      string
		sizes     []int
		wantFiles int
		wantCalls int
		truncated bool
	}{
		{name: "one short page", sizes: []int{3}, wantFiles: 3, wantCalls: 1},
		{name: "full then short", sizes: []int{100, 20}, wantFiles: 120, wantCalls: 2},
		{name: "full then empty", sizes: []int{100, 0}, wantFiles: 100, wantCalls: 2},
		{name: "stops at the cap", sizes: []int{100, 100, 100, 100}, wantFiles: 300, wantCalls: 3, truncated: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := pagedRunner(t, tt.sizes, tt.wantFiles)

			got, err := fetchChanges(context.Background(), runner, testHost, shopRef())

			if err != nil {
				t.Fatalf("fetchChanges() error = %v", err)
			}

			if len(got.Files) != tt.wantFiles || got.Truncated != tt.truncated {
				t.Errorf("files %d, truncated %v; want %d, %v", len(got.Files), got.Truncated, tt.wantFiles, tt.truncated)
			}

			if calls := len(runner.operations()) - 1; calls != tt.wantCalls {
				t.Errorf("REST calls = %d, want %d", calls, tt.wantCalls)
			}
		})
	}
}

func pagedRunner(t *testing.T, sizes []int, fileCount int) *fixtureRunner {
	t.Helper()

	runner := newFixtureRunner(t, "")
	node := map[string]any{"project": map[string]any{"mergeRequest": map[string]any{
		"webUrl": "https://gitlab.example.com/acme/shop/-/merge_requests/409", "diffStatsSummary": map[string]any{"fileCount": fileCount},
	}}}
	runner.responses = map[string]fixtureResponse{"Changes": {Data: mustJSON(t, node)}}

	for page, size := range sizes {
		entries := make([]map[string]any, size)

		for i := range entries {
			path := fmt.Sprintf("src/File%d_%d.php", page, i)
			entries[i] = map[string]any{"diff": "@@ -1 +1 @@\n-a\n+b\n", "new_path": path, "old_path": path}
		}

		endpoint := fmt.Sprintf("GET projects/acme%%2Fshop/merge_requests/409/diffs?page=%d&per_page=100", page+1)
		runner.responses[endpoint] = fixtureResponse{Data: mustJSON(t, entries)}
	}

	return runner
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()

	data, err := json.Marshal(value)

	if err != nil {
		t.Fatal(err)
	}

	return data
}

func TestFetchChangesFailures(t *testing.T) {
	notFound := newFixtureRunner(t, "")
	notFound.responses = map[string]fixtureResponse{"Changes": {Data: json.RawMessage(`{"project":{"mergeRequest":null}}`)}}

	if _, err := fetchChanges(context.Background(), notFound, testHost, shopRef()); err == nil || !strings.Contains(err.Error(), "not found or no access") {
		t.Errorf("missing MR: error = %v", err)
	}

	restFailure := newFixtureRunner(t, "changes_mixed.json")
	restFailure.failures[firstDiffPage] = forge.ErrTimeout

	if _, err := fetchChanges(context.Background(), restFailure, testHost, shopRef()); !errors.Is(err, forge.ErrTimeout) {
		t.Errorf("REST failure: error = %v, want ErrTimeout", err)
	}

	badJSON := newFixtureRunner(t, "changes_mixed.json")
	badJSON.responses[firstDiffPage] = fixtureResponse{Data: json.RawMessage(`{"message":"odd"}`)}

	if _, err := fetchChanges(context.Background(), badJSON, testHost, shopRef()); err == nil || !strings.Contains(err.Error(), "decode merge request diffs") {
		t.Errorf("bad JSON: error = %v", err)
	}

	if _, err := fetchChanges(context.Background(), newFixtureRunner(t, ""), testHost, forge.Ref{Repo: "acme/shop"}); !errors.Is(err, errInvalidRef) {
		t.Errorf("invalid ref: error = %v", err)
	}
}

func TestFetchChangesKeepsPartialErrors(t *testing.T) {
	runner := newFixtureRunner(t, "changes_mixed.json")
	response := runner.responses["Changes"]
	response.Errors = []string{"diffStats unavailable"}
	runner.responses["Changes"] = response

	changes, err := fetchChanges(context.Background(), runner, testHost, shopRef())

	var partial forge.PartialError

	if !errors.As(err, &partial) || len(changes.Files) != 7 {
		t.Errorf("fetchChanges() = %d files, %v; want the files and a partial error", len(changes.Files), err)
	}
}

func TestLineURL(t *testing.T) {
	file := forge.ChangedFile{
		NewPath: "src/a.php",
		URL:     mrDiffsURL + "#abc",
		Hunks:   forge.ParseDiff("@@ -10,4 +10,4 @@\n a\n-b\n-c\n+d\n+e\n f\n"),
	}

	tests := []struct {
		name       string
		hunk, line int
		want       string
	}{
		{name: "context line", hunk: 0, line: 0, want: mrDiffsURL + "#abc_10_10"},
		{name: "removed line carries the new side's next line", hunk: 0, line: 2, want: mrDiffsURL + "#abc_12_11"},
		{name: "added line carries the old side's next line", hunk: 0, line: 4, want: mrDiffsURL + "#abc_13_12"},
		{name: "context after the change", hunk: 0, line: 5, want: mrDiffsURL + "#abc_13_13"},
		{name: "out of range", hunk: 1, line: 0, want: ""},
		{name: "negative line", hunk: 0, line: -1, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewProvider(testHost, nil).LineURL(file, tt.hunk, tt.line); got != tt.want {
				t.Errorf("LineURL() = %q, want %q", got, tt.want)
			}
		})
	}

	if got := lineURL(forge.ChangedFile{Hunks: file.Hunks}, 0, 0); got != "" {
		t.Errorf("lineURL() without a file URL = %q", got)
	}
}

func TestFileHashIsSHA1OfThePath(t *testing.T) {
	if got := fileHash("README.md"); got != "8ec9a00bfd09b3190ac6b22251dbb1aa95a0579d" {
		t.Errorf("fileHash() = %s", got)
	}
}
