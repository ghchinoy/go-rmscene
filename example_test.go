package rmscene_test

import (
	"bytes"
	"fmt"
	"strings"

	rmscene "github.com/ghchinoy/go-rmscene"
)

func ExampleMarkdownToRM() {
	md := "# Weekly Agenda\n- [ ] Review design\n- [x] Ship release\n"

	var rmBuf bytes.Buffer
	if err := rmscene.MarkdownToRM(md, &rmBuf); err != nil {
		panic(err)
	}

	tree, err := rmscene.ReadTree(bytes.NewReader(rmBuf.Bytes()))
	if err != nil {
		panic(err)
	}
	doc, err := rmscene.ParseTextDocument(tree.RootText)
	if err != nil {
		panic(err)
	}
	fmt.Print(rmscene.FormatMarkdown(doc, nil))
	// Output:
	// # Weekly Agenda
	// - [ ] Review design
	// - [x] Ship release
}

func ExampleRenderSVG() {
	tree := rmscene.NewSceneTree()
	layer := rmscene.NewGroup(rmscene.CrdtID{Part1: 0, Part2: 11})
	_ = tree.AddNode(layer.NodeID)
	node, _ := tree.Node(layer.NodeID)
	_ = tree.AddItem(rmscene.CrdtSequenceItem[rmscene.SceneItem]{
		ItemID:   rmscene.CrdtID{Part1: 0, Part2: 12},
		LeftID:   rmscene.EndMarker,
		RightID:  rmscene.EndMarker,
		Value:    node,
		HasValue: true,
	}, rmscene.RootID)
	_ = tree.AddItem(rmscene.CrdtSequenceItem[rmscene.SceneItem]{
		ItemID:  rmscene.CrdtID{Part1: 1, Part2: 1},
		LeftID:  rmscene.EndMarker,
		RightID: rmscene.EndMarker,
		Value: &rmscene.Line{
			Color: rmscene.PenColorBlack,
			Tool:  rmscene.PenBallpoint2,
			Points: []rmscene.Point{
				{X: -100, Y: 50, Width: 8},
				{X: 100, Y: 50, Width: 8},
			},
		},
		HasValue: true,
	}, layer.NodeID)

	var svg bytes.Buffer
	if err := rmscene.RenderSVG(tree, &svg, rmscene.SVGOptions{Background: "#ffffff"}); err != nil {
		panic(err)
	}
	fmt.Println(strings.HasPrefix(svg.String(), "<svg "))
	// Output:
	// true
}
