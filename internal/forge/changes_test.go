package forge

import (
	"reflect"
	"testing"
)

func threadOn(file string, line int, oldSide bool) Thread {
	return Thread{File: file, Line: line, OldSide: oldSide, Notes: []Note{{Body: "x"}}}
}

func TestLineThreads(t *testing.T) {
	file := ChangedFile{
		OldPath: "src/Old.php",
		NewPath: "src/New.php",
		Hunks:   ParseDiff("@@ -10,3 +10,3 @@\n a\n-b\n+c\n d\n@@ -40,1 +40,2 @@\n e\n+f\n"),
	}
	outdated := threadOn("src/New.php", 10, false)
	outdated.Outdated = true
	system := Thread{File: "src/New.php", Line: 10, Notes: []Note{{Body: "changed", System: true}}}

	threads := []Thread{
		threadOn("src/New.php", 11, false),
		threadOn("src/New.php", 11, true),
		threadOn("src/Old.php", 12, true),
		threadOn("src/New.php", 41, false),
		threadOn("src/Other.php", 11, false),
		threadOn("src/New.php", 99, false),
		outdated,
		system,
		{Notes: []Note{{Body: "general"}}},
		threadOn("src/New.php", 10, false),
	}

	want := map[LinePosition][]int{
		{Hunk: 0, Line: 2}: {0},
		{Hunk: 0, Line: 1}: {1},
		{Hunk: 0, Line: 3}: {2},
		{Hunk: 1, Line: 1}: {3},
		{Hunk: 0, Line: 0}: {9},
	}

	if got := file.LineThreads(threads); !reflect.DeepEqual(got, want) {
		t.Errorf("LineThreads() = %v, want %v", got, want)
	}

	if got := file.Comments(threads); got != 7 {
		t.Errorf("Comments() = %d, want 7", got)
	}
}

func TestChangedFileHelpers(t *testing.T) {
	deleted := ChangedFile{OldPath: "a.txt", Hunks: ParseDiff("@@ -1,2 +0,0 @@\n-a\n-b\n")}

	if deleted.Path() != "a.txt" || deleted.ChangedLines() != 2 {
		t.Errorf("Path() = %q, ChangedLines() = %d", deleted.Path(), deleted.ChangedLines())
	}

	counted := ChangedFile{NewPath: "b.txt", Additions: 7, Deletions: 3}

	if counted.ChangedLines() != 10 {
		t.Errorf("ChangedLines() = %d, want the forge's 10", counted.ChangedLines())
	}

	for path, want := range map[string]bool{"img/Logo.PNG": true, "a.webp": true, "a.svg": false, "png": false, "a.php": false} {
		if IsImagePath(path) != want {
			t.Errorf("IsImagePath(%q) = %v", path, !want)
		}
	}
}
