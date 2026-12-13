package github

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
	firstFilesPage = "GET repos/acme/shop/pulls/409/files?per_page=100&page=1"
	headRaw        = "https://github.com/acme/shop/raw/2222222222222222222222222222222222222222/"
)

func filesURL(path string) string {
	return shopURL("pull/409/files#diff-") + fileHash(path)
}

func TestFetchChangesMixed(t *testing.T) {
	runner := newFixtureRunner(t, "changes_mixed.json")

	got, err := NewProvider(testHost, runner).Changes(context.Background(), shopRef())

	if err != nil {
		t.Fatalf("Changes() error = %v", err)
	}

	if got.Total != 0 || got.Truncated || got.URL != shopURL("pull/409/files") || len(got.Files) != 7 {
		t.Fatalf("Changes() = total %d, truncated %v, url %q, %d files", got.Total, got.Truncated, got.URL, len(got.Files))
	}

	want := []forge.ChangedFile{
		{
			OldPath: "app/totals.go", NewPath: "app/totals.go", Status: forge.FileModified, Additions: 2, Deletions: 1,
			URL:   filesURL("app/totals.go"),
			Hunks: forge.ParseDiff("@@ -40,3 +40,4 @@ func Totals() {\n \tsum := 0\n-\treturn sum\n+\tsum = round(sum)\n+\treturn sum\n }"),
		},
		{OldPath: "app/coupon.go", NewPath: "app/coupon_new.go", Status: forge.FileRenamed, URL: filesURL("app/coupon_new.go")},
		{
			OldPath: "docs/img/flow.png", NewPath: "docs/img/flow.png", Status: forge.FileAdded, Binary: true,
			URL: filesURL("docs/img/flow.png"), ImageURL: headRaw + "docs/img/flow.png",
		},
		{
			OldPath: "package-lock.json", NewPath: "package-lock.json", Status: forge.FileModified, Additions: 5120, Deletions: 3314,
			TooLarge: true, URL: filesURL("package-lock.json"),
		},
		{OldPath: "docs/old.png", NewPath: "docs/old.png", Status: forge.FileDeleted, Binary: true, URL: filesURL("docs/old.png")},
		{
			OldPath: "app/extra.go", NewPath: "app/extra.go", Status: forge.FileAdded, Additions: 1, URL: filesURL("app/extra.go"),
			Hunks: forge.ParseDiff("@@ -0,0 +1 @@\n+package app"),
		},
		{
			OldPath: "app/mode.sh", NewPath: "app/mode.sh", Status: forge.FileModified, Additions: 1, Deletions: 1,
			URL: filesURL("app/mode.sh"), Hunks: forge.ParseDiff("@@ -1 +1 @@\n-a\n+b"),
		},
	}

	for i := range want {
		if !reflect.DeepEqual(got.Files[i], want[i]) {
			t.Errorf("file %d =\n%#v\nwant\n%#v", i, got.Files[i], want[i])
		}
	}
}

func TestFetchChangesPages(t *testing.T) {
	tests := []struct {
		name      string
		sizes     []int
		wantFiles int
		truncated bool
	}{
		{name: "one short page", sizes: []int{2}, wantFiles: 2},
		{name: "full then short", sizes: []int{100, 1}, wantFiles: 101},
		{name: "stops at the cap", sizes: []int{100, 100, 100, 100}, wantFiles: 300, truncated: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := newFixtureRunner(t, "")
			runner.responses = map[string]fixtureResponse{}

			for page, size := range tt.sizes {
				files := make([]map[string]any, size)

				for i := range files {
					files[i] = map[string]any{"filename": fmt.Sprintf("f%d_%d.go", page, i), "status": "modified", "changes": 2, "patch": "@@ -1 +1 @@\n-a\n+b"}
				}

				data, _ := json.Marshal(files)
				runner.responses[fmt.Sprintf("GET repos/acme/shop/pulls/409/files?per_page=100&page=%d", page+1)] = fixtureResponse{Data: data}
			}

			got, err := fetchChanges(context.Background(), runner, testHost, shopRef())

			if err != nil {
				t.Fatalf("fetchChanges() error = %v", err)
			}

			if len(got.Files) != tt.wantFiles || got.Truncated != tt.truncated {
				t.Errorf("files %d, truncated %v; want %d, %v", len(got.Files), got.Truncated, tt.wantFiles, tt.truncated)
			}
		})
	}
}

func TestFetchChangesFailures(t *testing.T) {
	runner := newFixtureRunner(t, "changes_mixed.json")
	runner.failures[firstFilesPage] = forge.ErrTimeout

	if _, err := fetchChanges(context.Background(), runner, testHost, shopRef()); !errors.Is(err, forge.ErrTimeout) {
		t.Errorf("REST failure: error = %v, want ErrTimeout", err)
	}

	runner = newFixtureRunner(t, "changes_mixed.json")
	runner.responses[firstFilesPage] = fixtureResponse{Data: json.RawMessage(`{"message":"Not Found"}`)}

	if _, err := fetchChanges(context.Background(), runner, testHost, shopRef()); err == nil || !strings.Contains(err.Error(), "decode pull request files") {
		t.Errorf("bad JSON: error = %v", err)
	}

	for _, ref := range []forge.Ref{{Repo: "acme/shop"}, {Repo: "{owner}/shop", Number: 1}, {Repo: "shop", Number: 1}} {
		if _, err := fetchChanges(context.Background(), newFixtureRunner(t, ""), testHost, ref); !errors.Is(err, errInvalidRef) {
			t.Errorf("%+v: error = %v, want errInvalidRef", ref, err)
		}
	}
}

func TestLineURL(t *testing.T) {
	file := forge.ChangedFile{URL: filesURL("a.go"), Hunks: forge.ParseDiff("@@ -10,2 +10,2 @@\n a\n-b\n+c\n")}

	tests := []struct {
		hunk, line int
		want       string
	}{
		{hunk: 0, line: 0, want: filesURL("a.go") + "R10"},
		{hunk: 0, line: 1, want: filesURL("a.go") + "L11"},
		{hunk: 0, line: 2, want: filesURL("a.go") + "R11"},
		{hunk: 0, line: 3, want: ""},
		{hunk: 2, line: 0, want: ""},
	}

	for _, tt := range tests {
		if got := NewProvider(testHost, nil).LineURL(file, tt.hunk, tt.line); got != tt.want {
			t.Errorf("LineURL(%d, %d) = %q, want %q", tt.hunk, tt.line, got, tt.want)
		}
	}
}

func TestFileHashIsSHA256OfThePath(t *testing.T) {
	if got := fileHash("README.md"); got != "b335630551682c19a781afebcf4d07bf978fb1f8ac04c6bf87428ed5106870f5" {
		t.Errorf("fileHash() = %s", got)
	}
}
