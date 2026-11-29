package rmscene

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestCrdtSequenceToposort(t *testing.T) {
	// Insert B after A, and C concurrently after A with higher author ID (Part1=2 > Part1=1).
	// reMarkable places higher Part1 first when concurrent.
	a := CrdtID{Part1: 1, Part2: 1}
	b := CrdtID{Part1: 1, Part2: 2}
	c := CrdtID{Part1: 2, Part2: 1}

	seq := NewCrdtSequence([]CrdtSequenceItem[string]{
		{ItemID: b, LeftID: a, RightID: EndMarker, Value: "B", HasValue: true},
		{ItemID: a, LeftID: EndMarker, RightID: EndMarker, Value: "A", HasValue: true},
		{ItemID: c, LeftID: a, RightID: EndMarker, Value: "C", HasValue: true},
	})

	got, err := seq.Values()
	if err != nil {
		t.Fatalf("Values() error = %v", err)
	}
	want := []string{"A", "C", "B"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Values() = %v, want %v", got, want)
	}
}

func TestParseTextDocument(t *testing.T) {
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
		t.Fatalf("ParseTextDocument() error = %v", err)
	}
	if got := doc.String(); got != "Hello World" {
		t.Fatalf("doc.String() = %q, want %q", got, "Hello World")
	}
	if len(doc.Paragraphs) != 1 || len(doc.Paragraphs[0].Contents) != 2 {
		t.Fatalf("unexpected paragraph spans: %+v", doc.Paragraphs)
	}
	if doc.Paragraphs[0].Contents[1].FontWeight != "bold" {
		t.Fatalf("expected second span bold, got %q", doc.Paragraphs[0].Contents[1].FontWeight)
	}
}

func TestRenderSVG(t *testing.T) {
	tree := NewSceneTree()
	layer := NewGroup(CrdtID{0, 11})
	tree.nodes[layer.NodeID] = layer
	_ = tree.AddItem(CrdtSequenceItem[SceneItem]{
		ItemID: CrdtID{0, 12}, LeftID: EndMarker, RightID: EndMarker, Value: layer, HasValue: true,
	}, RootID)
	_ = tree.AddItem(CrdtSequenceItem[SceneItem]{
		ItemID: CrdtID{1, 1}, LeftID: EndMarker, RightID: EndMarker,
		Value: &Line{
			Color: PenColorBlack,
			Tool:  PenBallpoint2,
			Points: []Point{
				{X: -100, Y: 50, Width: 8},
				{X: 100, Y: 150, Width: 8},
			},
			ThicknessScale: 2,
		},
		HasValue: true,
	}, layer.NodeID)

	var buf bytes.Buffer
	if err := RenderSVG(tree, &buf, SVGOptions{Background: "#ffffff"}); err != nil {
		t.Fatalf("RenderSVG() error = %v", err)
	}
	svg := buf.String()
	if !strings.Contains(svg, "<svg ") || !strings.Contains(svg, "<path ") {
		t.Fatalf("unexpected SVG output: %s", svg)
	}
	// Verify v6 x-offset (+702): -100 + 702 = 602.00
	if !strings.Contains(svg, "M602.00 50.00") {
		t.Fatalf("expected centered v6 x-offset in path, got: %s", svg)
	}
}
