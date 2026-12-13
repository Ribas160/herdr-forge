package forge

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseDiff(t *testing.T) {
	long := strings.Repeat("x", MaxLineRunes+5)

	tests := []struct {
		name string
		text string
		want []Hunk
	}{
		{name: "empty", text: "", want: nil},
		{
			name: "one hunk with section text",
			text: "@@ -78,4 +78,5 @@ final class PromoCodeService\n     {\n-        old();\n+        first();\n+        second();\n     }\n",
			want: []Hunk{{OldStart: 78, OldLines: 4, NewStart: 78, NewLines: 5, Header: "@@ -78,4 +78,5 @@ final class PromoCodeService", Lines: []DiffLine{
				{Kind: LineContext, OldNo: 78, NewNo: 78, Text: "    {"},
				{Kind: LineRemoved, OldNo: 79, Text: "        old();"},
				{Kind: LineAdded, NewNo: 79, Text: "        first();"},
				{Kind: LineAdded, NewNo: 80, Text: "        second();"},
				{Kind: LineContext, OldNo: 80, NewNo: 81, Text: "    }"},
			}}},
		},
		{
			name: "git headers before the hunk and counts left out",
			text: "diff --git a/x b/x\nindex 1..2 100644\n--- a/x\n+++ b/x\n@@ -3 +3 @@\n-a\n+b\n",
			want: []Hunk{{OldStart: 3, OldLines: 1, NewStart: 3, NewLines: 1, Header: "@@ -3 +3 @@", Lines: []DiffLine{
				{Kind: LineRemoved, OldNo: 3, Text: "a"},
				{Kind: LineAdded, NewNo: 3, Text: "b"},
			}}},
		},
		{
			name: "no newline at end of file and CRLF",
			text: "@@ -1,1 +1,1 @@\r\n-a\r\n\\ No newline at end of file\r\n+b\r\n\\ No newline at end of file\r\n",
			want: []Hunk{{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Header: "@@ -1,1 +1,1 @@", Lines: []DiffLine{
				{Kind: LineRemoved, OldNo: 1, Text: "a"},
				{Kind: LineAdded, NewNo: 1, Text: "b"},
			}}},
		},
		{
			name: "new file",
			text: "@@ -0,0 +1,2 @@\n+<?php\n+\n",
			want: []Hunk{{OldStart: 0, OldLines: 0, NewStart: 1, NewLines: 2, Header: "@@ -0,0 +1,2 @@", Lines: []DiffLine{
				{Kind: LineAdded, NewNo: 1, Text: "<?php"},
				{Kind: LineAdded, NewNo: 2, Text: ""},
			}}},
		},
		{
			name: "trimmed empty context line inside a hunk",
			text: "@@ -1,3 +1,3 @@\n a\n\n-b\n+c\n",
			want: []Hunk{{OldStart: 1, OldLines: 3, NewStart: 1, NewLines: 3, Header: "@@ -1,3 +1,3 @@", Lines: []DiffLine{
				{Kind: LineContext, OldNo: 1, NewNo: 1, Text: "a"},
				{Kind: LineContext, OldNo: 2, NewNo: 2, Text: ""},
				{Kind: LineRemoved, OldNo: 3, Text: "b"},
				{Kind: LineAdded, NewNo: 3, Text: "c"},
			}}},
		},
		{
			name: "two hunks, lines past the counts skipped",
			text: "@@ -1,1 +1,1 @@\n-a\n+b\n stray\n@@ -9,1 +9,2 @@\n x\n+y\n",
			want: []Hunk{
				{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Header: "@@ -1,1 +1,1 @@", Lines: []DiffLine{
					{Kind: LineRemoved, OldNo: 1, Text: "a"},
					{Kind: LineAdded, NewNo: 1, Text: "b"},
				}},
				{OldStart: 9, OldLines: 1, NewStart: 9, NewLines: 2, Header: "@@ -9,1 +9,2 @@", Lines: []DiffLine{
					{Kind: LineContext, OldNo: 9, NewNo: 9, Text: "x"},
					{Kind: LineAdded, NewNo: 10, Text: "y"},
				}},
			},
		},
		{
			name: "tabs and escapes are kept for Clean",
			text: "@@ -1 +1 @@\n-\tx\x1b[2J\n+\ty\n",
			want: []Hunk{{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Header: "@@ -1 +1 @@", Lines: []DiffLine{
				{Kind: LineRemoved, OldNo: 1, Text: "\tx\x1b[2J"},
				{Kind: LineAdded, NewNo: 1, Text: "\ty"},
			}}},
		},
		{
			name: "very long line is cut",
			text: "@@ -1 +1 @@\n+" + long + "\n",
			want: []Hunk{{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Header: "@@ -1 +1 @@", Lines: []DiffLine{
				{Kind: LineAdded, NewNo: 1, Text: long[:MaxLineRunes] + "…"},
			}}},
		},
		{name: "binary notice has no hunks", text: "Binary files a/logo.png and b/logo.png differ\n", want: nil},
		{name: "malformed header is not a hunk", text: "@@ -x +1 @@\n+a\n", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseDiff(tt.text)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseDiff() =\n%#v\nwant\n%#v", got, tt.want)
			}
		})
	}
}

func TestCountLines(t *testing.T) {
	added, removed := CountLines(ParseDiff("@@ -1,2 +1,3 @@\n a\n-b\n+c\n+d\n"))

	if added != 2 || removed != 1 {
		t.Errorf("CountLines() = %d, %d, want 2, 1", added, removed)
	}
}
