// Package rmscene decodes reMarkable .rm v6 (CRDT scene graph) and legacy v5
// binary files, extracts typed text and highlights, and renders strokes to SVG.
//
// Attributed Go port of Rick Lupton's rmscene (https://github.com/ricklupton/rmscene),
// licensed under the MIT License.
package rmscene

import (
	"bytes"
	"fmt"
	"io"
	"os"
)

// SceneTree holds the assembled hierarchy of layers, strokes, highlights, images, and typed text.
type SceneTree struct {
	Version    int
	Root       *Group
	nodes      map[CrdtID]*Group
	SceneInfo  *SceneInfoBlock
	ImageInfo  *SceneImageInfoBlock
	RootText   *Text
	Unreadable []*UnreadableBlock
}

// NewSceneTree initializes an empty SceneTree with a Root group at RootID.
func NewSceneTree() *SceneTree {
	root := NewGroup(RootID)
	return &SceneTree{
		Version: 6,
		Root:    root,
		nodes:   map[CrdtID]*Group{RootID: root},
	}
}

// Node returns the Group registered under nodeID, if present.
func (t *SceneTree) Node(nodeID CrdtID) (*Group, bool) {
	g, ok := t.nodes[nodeID]
	return g, ok
}

// AddNode registers a new Group node in the tree.
func (t *SceneTree) AddNode(nodeID CrdtID) error {
	if _, exists := t.nodes[nodeID]; exists {
		return fmt.Errorf("rmscene: node %s already exists", nodeID)
	}
	t.nodes[nodeID] = NewGroup(nodeID)
	return nil
}

// AddItem inserts a CRDT sequence item under parentID.
func (t *SceneTree) AddItem(item CrdtSequenceItem[SceneItem], parentID CrdtID) error {
	parent, ok := t.nodes[parentID]
	if !ok {
		return fmt.Errorf("rmscene: unknown parent node %s", parentID)
	}
	return parent.Children.Add(item)
}

// Walk invokes fn for every non-Group leaf SceneItem in topological order.
func (t *SceneTree) Walk(fn func(SceneItem) error) error {
	return walkGroup(t.Root, fn)
}

func walkGroup(g *Group, fn func(SceneItem) error) error {
	vals, err := g.Children.Values()
	if err != nil {
		return err
	}
	for _, child := range vals {
		if child == nil {
			continue
		}
		if sub, ok := child.(*Group); ok {
			if err := walkGroup(sub, fn); err != nil {
				return err
			}
			continue
		}
		if err := fn(child); err != nil {
			return err
		}
	}
	return nil
}

// ImageFilename resolves the PNG filename for an Image placement against the
// scene's SceneImageInfoBlock, returning ("", false) if undeclared.
func (t *SceneTree) ImageFilename(img *Image) (string, bool) {
	if t.ImageInfo == nil || img == nil {
		return "", false
	}
	info, ok := t.ImageInfo.Images[img.AssetID()]
	if !ok || info == nil {
		return "", false
	}
	return info.Filename.Value, true
}

// Summary captures high-level metrics for a parsed .rm page.
type Summary struct {
	Version         int          `json:"version"`
	Layers          int          `json:"layers"`
	Lines           int          `json:"lines"`
	Points          int          `json:"points"`
	Highlights      int          `json:"highlights"`
	Images          int          `json:"images"`
	HasTypedText    bool         `json:"has_typed_text"`
	TypedTextChars  int          `json:"typed_text_chars"`
	UnreadableCount int          `json:"unreadable_blocks"`
	PaperSize       *[2]uint32   `json:"paper_size,omitempty"`
	Text            string       `json:"text,omitempty"`
	GlyphHighlights []GlyphRange `json:"glyph_highlights,omitempty"`
}

// Summarize computes a Summary of the SceneTree.
func (t *SceneTree) Summarize() (Summary, error) {
	s := Summary{
		Version:         t.Version,
		UnreadableCount: len(t.Unreadable),
	}
	if t.SceneInfo != nil && t.SceneInfo.PaperSize != nil {
		s.PaperSize = t.SceneInfo.PaperSize
	}
	if vals, err := t.Root.Children.Values(); err == nil {
		for _, v := range vals {
			if _, ok := v.(*Group); ok {
				s.Layers++
			}
		}
	}
	if err := t.Walk(func(item SceneItem) error {
		switch v := item.(type) {
		case *Line:
			s.Lines++
			s.Points += len(v.Points)
		case *GlyphRange:
			s.Highlights++
			s.GlyphHighlights = append(s.GlyphHighlights, *v)
		case *Image:
			s.Images++
		}
		return nil
	}); err != nil {
		return s, err
	}
	if t.RootText != nil {
		s.HasTypedText = true
		if txt, err := ExtractText(t.RootText); err == nil {
			s.Text = txt
			s.TypedTextChars = len([]rune(txt))
		}
	}
	return s, nil
}

// ReadBlocks parses all top-level blocks from a v6 .rm stream.
func ReadBlocks(r io.ReadSeeker) ([]Block, error) {
	reader := NewTaggedBlockReader(r)
	if err := reader.ReadHeader(); err != nil {
		return nil, err
	}
	var blocks []Block
	for {
		blk, err := ReadNextBlock(reader)
		if err != nil {
			return blocks, err
		}
		if blk == nil {
			return blocks, nil
		}
		blocks = append(blocks, blk)
	}
}

// BuildTree populates tree from a slice of v6 blocks.
func BuildTree(tree *SceneTree, blocks []Block) error {
	for _, b := range blocks {
		switch blk := b.(type) {
		case *SceneTreeBlock:
			if err := tree.AddNode(blk.TreeID); err != nil {
				return err
			}
		case *TreeNodeBlock:
			node, ok := tree.Node(blk.Group.NodeID)
			if !ok {
				return fmt.Errorf("rmscene: node %s does not exist for TreeNodeBlock", blk.Group.NodeID)
			}
			node.Label = blk.Group.Label
			node.Visible = blk.Group.Visible
			node.AnchorID = blk.Group.AnchorID
			node.AnchorType = blk.Group.AnchorType
			node.AnchorThreshold = blk.Group.AnchorThreshold
			node.AnchorOriginX = blk.Group.AnchorOriginX
		case *SceneGroupItemBlock:
			if !blk.Item.HasValue {
				continue
			}
			node, ok := tree.Node(blk.Item.Value)
			if !ok {
				return fmt.Errorf("rmscene: node %s does not exist for SceneGroupItemBlock", blk.Item.Value)
			}
			item := CrdtSequenceItem[SceneItem]{
				ItemID:        blk.Item.ItemID,
				LeftID:        blk.Item.LeftID,
				RightID:       blk.Item.RightID,
				DeletedLength: blk.Item.DeletedLength,
				Value:         node,
				HasValue:      true,
			}
			if err := tree.AddItem(item, blk.ParentID); err != nil {
				return err
			}
		case *SceneLineItemBlock:
			item := CrdtSequenceItem[SceneItem]{
				ItemID:        blk.Item.ItemID,
				LeftID:        blk.Item.LeftID,
				RightID:       blk.Item.RightID,
				DeletedLength: blk.Item.DeletedLength,
				Value:         blk.Item.Value,
				HasValue:      blk.Item.HasValue,
			}
			if err := tree.AddItem(item, blk.ParentID); err != nil {
				return err
			}
		case *SceneGlyphItemBlock:
			item := CrdtSequenceItem[SceneItem]{
				ItemID:        blk.Item.ItemID,
				LeftID:        blk.Item.LeftID,
				RightID:       blk.Item.RightID,
				DeletedLength: blk.Item.DeletedLength,
				Value:         blk.Item.Value,
				HasValue:      blk.Item.HasValue,
			}
			if err := tree.AddItem(item, blk.ParentID); err != nil {
				return err
			}
		case *SceneImageItemBlock:
			var val SceneItem
			if blk.Item.HasValue {
				val = blk.Item.Value
			}
			item := CrdtSequenceItem[SceneItem]{
				ItemID:        blk.Item.ItemID,
				LeftID:        blk.Item.LeftID,
				RightID:       blk.Item.RightID,
				DeletedLength: blk.Item.DeletedLength,
				Value:         val,
				HasValue:      blk.Item.HasValue,
			}
			if err := tree.AddItem(item, blk.ParentID); err != nil {
				return err
			}
		case *SceneInfoBlock:
			tree.SceneInfo = blk
		case *SceneImageInfoBlock:
			tree.ImageInfo = blk
		case *RootTextBlock:
			tree.RootText = blk.Value
		case *UnreadableBlock:
			tree.Unreadable = append(tree.Unreadable, blk)
		}
	}

	// Second pass: resolve image filenames even when 0x0E appears after 0x0F.
	if tree.ImageInfo != nil {
		_ = tree.Walk(func(item SceneItem) error {
			if img, ok := item.(*Image); ok {
				if name, found := tree.ImageFilename(img); found {
					img.Filename = name
				}
			}
			return nil
		})
	}
	return nil
}

// ReadTree auto-detects .rm version 5 or version 6 from r and returns a SceneTree.
func ReadTree(r io.ReadSeeker) (*SceneTree, error) {
	ds := NewDataStream(r)
	hdr, err := ds.ReadBytes(len(HeaderV6))
	if err != nil {
		return nil, fmt.Errorf("rmscene: read header: %w", err)
	}
	switch string(hdr) {
	case HeaderV6:
		if err := ds.SeekTo(0); err != nil {
			return nil, err
		}
		blocks, err := ReadBlocks(r)
		if err != nil {
			return nil, err
		}
		tree := NewSceneTree()
		if err := BuildTree(tree, blocks); err != nil {
			return nil, err
		}
		return tree, nil
	case HeaderV5:
		return readV5Tree(ds)
	default:
		return nil, fmt.Errorf("rmscene: unsupported .rm header %q", string(hdr))
	}
}

// ReadFile opens and parses a .rm v5 or v6 file from disk.
func ReadFile(path string) (*SceneTree, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ReadTree(bytes.NewReader(data))
}
