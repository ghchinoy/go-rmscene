package rmscene

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestCrdtSequence_Values(t *testing.T) {
	a := CrdtID{Part1: 1, Part2: 1}
	b := CrdtID{Part1: 1, Part2: 2}
	c := CrdtID{Part1: 2, Part2: 1}

	tests := []struct {
		name  string
		items []CrdtSequenceItem[string]
		want  []string
	}{
		{
			name:  "empty",
			items: nil,
			want:  nil,
		},
		{
			name: "concurrent_insert_higher_author_first",
			items: []CrdtSequenceItem[string]{
				{ItemID: b, LeftID: a, RightID: EndMarker, Value: "B", HasValue: true},
				{ItemID: a, LeftID: EndMarker, RightID: EndMarker, Value: "A", HasValue: true},
				{ItemID: c, LeftID: a, RightID: EndMarker, Value: "C", HasValue: true},
			},
			want: []string{"A", "C", "B"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			seq := NewCrdtSequence(tc.items)
			got, err := seq.Values()
			if err != nil {
				t.Fatalf("CrdtSequence.Values(%v) returned unexpected error: %v", tc.items, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("CrdtSequence.Values(%v) = %v, want %v", tc.items, got, tc.want)
			}
		})
	}
}

func TestParseTextDocument_Formatting(t *testing.T) {
	boldOn := 1
	boldOff := 2
	txt := &Text{
		Items: NewCrdtSequence([]CrdtSequenceItem[TextItemValue]{
			{ItemID: CrdtID{1, 1}, LeftID: EndMarker, RightID: EndMarker, Value: TextItemValue{Text: "Hello "}, HasValue: true},
			{ItemID: CrdtID{1, 10}, LeftID: CrdtID{1, 6}, RightID: EndMarker, Value: TextItemValue{FormatCode: &boldOn}, HasValue: true},
			{ItemID: CrdtID{1, 11}, LeftID: CrdtID{1, 10}, RightID: EndMarker, Value: TextItemValue{Text: "World"}, HasValue: true},
			{ItemID: CrdtID{1, 20}, LeftID: CrdtID{1, 15}, RightID: EndMarker, Value: TextItemValue{FormatCode: &boldOff}, HasValue: true},
		}),
		Styles: map[CrdtID]LwwValue[ParagraphStyle]{},
	}

	doc, err := ParseTextDocument(txt)
	if err != nil {
		t.Fatalf("ParseTextDocument(%+v) returned unexpected error: %v", txt, err)
	}
	if got, want := doc.String(), "Hello World"; got != want {
		t.Errorf("ParseTextDocument(%+v).String() = %q, want %q", txt, got, want)
	}
	if len(doc.Paragraphs) != 1 || len(doc.Paragraphs[0].Contents) != 2 {
		t.Fatalf("ParseTextDocument(%+v) paragraphs = %+v, want 1 paragraph with 2 spans", txt, doc.Paragraphs)
	}
	if got, want := doc.Paragraphs[0].Contents[1].FontWeight, "bold"; got != want {
		t.Errorf("ParseTextDocument(%+v) span[1].FontWeight = %q, want %q", txt, got, want)
	}
}

func TestRenderSVG_Coordinates(t *testing.T) {
	tests := []struct {
		name      string
		version   int
		x         float32
		wantCoord string
	}{
		{name: "v6_centered_origin", version: 6, x: -100, wantCoord: "M602.00 50.00"},
		{name: "v5_top_left_origin", version: 5, x: 100, wantCoord: "M100.00 50.00"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tree := NewSceneTree()
			tree.Version = tc.version
			layer := NewGroup(CrdtID{0, 11})
			tree.nodes[layer.NodeID] = layer
			if err := tree.AddItem(CrdtSequenceItem[SceneItem]{
				ItemID: CrdtID{0, 12}, LeftID: EndMarker, RightID: EndMarker, Value: layer, HasValue: true,
			}, RootID); err != nil {
				t.Fatalf("SceneTree.AddItem(layer) unexpected error: %v", err)
			}
			if err := tree.AddItem(CrdtSequenceItem[SceneItem]{
				ItemID: CrdtID{1, 1}, LeftID: EndMarker, RightID: EndMarker,
				Value: &Line{
					Color: PenColorBlack,
					Tool:  PenBallpoint2,
					Points: []Point{
						{X: tc.x, Y: 50, Width: 8},
						{X: tc.x + 200, Y: 150, Width: 8},
					},
					ThicknessScale: 2,
				},
				HasValue: true,
			}, layer.NodeID); err != nil {
				t.Fatalf("SceneTree.AddItem(line) unexpected error: %v", err)
			}

			opts := SVGOptions{Background: "#ffffff"}
			var buf bytes.Buffer
			if err := RenderSVG(tree, &buf, opts); err != nil {
				t.Fatalf("RenderSVG(v%d, %+v) returned unexpected error: %v", tc.version, opts, err)
			}
			svg := buf.String()
			if !strings.Contains(svg, tc.wantCoord) {
				t.Errorf("RenderSVG(v%d, x=%v) missing coordinate %q in SVG:\n%s", tc.version, tc.x, tc.wantCoord, svg)
			}
		})
	}
}

func TestReadTree_UnsupportedHeader(t *testing.T) {
	input := strings.Repeat("X", len(HeaderV6))
	_, err := ReadTree(strings.NewReader(input))
	if err == nil {
		t.Errorf("ReadTree(%q) = nil error, want unsupported header error", input)
	}
}
