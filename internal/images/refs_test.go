package images

import (
	"reflect"
	"testing"
)

func TestSplit(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []Segment
	}{
		{name: "no images", text: "plain **text**\n", want: []Segment{{Text: "plain **text**\n"}}},
		{
			name: "markdown image on its own line",
			text: "before\n![Screen shot](/uploads/abc/a.png)\nafter",
			want: []Segment{{Text: "before\n"}, {Image: &Ref{Alt: "Screen shot", Src: "/uploads/abc/a.png"}}, {Text: "\nafter"}},
		},
		{
			name: "title and angle brackets",
			text: `![a](<https://github.com/x y.png> "Title") ![b](https://github.com/b.png 'T')`,
			want: []Segment{{Image: &Ref{Alt: "a", Src: "https://github.com/x y.png"}}, {Text: " "}, {Image: &Ref{Alt: "b", Src: "https://github.com/b.png"}}},
		},
		{
			name: "HTML image as GitHub inserts it",
			text: `<img width="755" alt="Cart &amp; totals" src="https://github.com/user-attachments/assets/1" />`,
			want: []Segment{{Image: &Ref{Alt: "Cart & totals", Src: "https://github.com/user-attachments/assets/1"}}},
		},
		{
			name: "linked image becomes the image",
			text: "x [![badge](https://ci.example.com/b.svg)](https://ci.example.com) y",
			want: []Segment{{Text: "x "}, {Image: &Ref{Alt: "badge", Src: "https://ci.example.com/b.svg"}}, {Text: " y"}},
		},
		{
			name: "code span and fenced block stay text",
			text: "`![a](b.png)`\n```md\n![c](d.png)\n<img src=\"e.png\">\n```\n~~~\n![f](g.png)\n~~~\n",
			want: []Segment{{Text: "`![a](b.png)`\n```md\n![c](d.png)\n<img src=\"e.png\">\n```\n~~~\n![f](g.png)\n~~~\n"}},
		},
		{name: "image without a source stays text", text: `![a]() <img alt="x">`, want: []Segment{{Text: `![a]() <img alt="x">`}}},
		{name: "plain link stays text", text: "[docs](https://example.com/a.png)", want: []Segment{{Text: "[docs](https://example.com/a.png)"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Split(tt.text); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Split(%q)\n got %s\nwant %s", tt.text, segmentsText(got), segmentsText(tt.want))
			}
		})
	}
}

func segmentsText(segments []Segment) string {
	text := ""

	for _, segment := range segments {
		if segment.Image != nil {
			text += "[img " + segment.Image.Alt + " " + segment.Image.Src + "]"

			continue
		}

		text += "[" + segment.Text + "]"
	}

	return text
}
