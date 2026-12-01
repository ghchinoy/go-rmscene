package rmscene

import (
	"fmt"
	"strings"
)

// DefaultImageInts is the observed trailing integer sequence on firmware 3.27+
// native image placement blocks (0x0F).
var DefaultImageInts = []uint32{0, 1, 2, 2, 3, 0}

// LayerItem represents a scene item that can be inserted into a named layer
// via UpsertLayer.
type LayerItem interface {
	layerItem()
}

type lineLayerItem struct {
	line *Line
}

func (*lineLayerItem) layerItem() {}

// LineLayerItem wraps a handwritten or vector Line stroke for UpsertLayer.
func LineLayerItem(line *Line) LayerItem {
	return &lineLayerItem{line: line}
}

// ImagePlacement describes a positioned PNG card placed via 0x0E/0x0F blocks.
// Coordinates use .rm v6 page space (x=0 at horizontal center, y>=0).
type ImagePlacement struct {
	// AssetID is the canonical UUID of the image asset; if empty, a random v4 UUID is generated.
	AssetID string
	// Filename is the PNG filename stored in the sibling <pageUUID>/ directory on the tablet.
	Filename string
	// X, Y, W, H define the axis-aligned placement rectangle in .rm v6 coordinates.
	X float32
	Y float32
	W float32
	H float32
}

type imageLayerItem struct {
	placement ImagePlacement
}

func (*imageLayerItem) layerItem() {}

// ImageLayerItem wraps a positioned PNG ImagePlacement for UpsertLayer.
func ImageLayerItem(p ImagePlacement) LayerItem {
	return &imageLayerItem{placement: p}
}

// AllocateAuthorID returns a non-colliding uint8 author index (1..255) for
// authorUUID inside blocks' AuthorIDsBlock, reusing an existing slot if
// authorUUID is already registered. If no AuthorIDsBlock exists, one is prepended.
func AllocateAuthorID(blocks []Block, authorUUID string) (uint8, []Block, error) {
	uuid := strings.ToLower(strings.TrimSpace(authorUUID))
	if uuid == "" {
		uuid = newRandomUUIDv4()
	}
	if _, err := parseUUIDLE(uuid); err != nil {
		return 0, nil, err
	}

	out := make([]Block, len(blocks))
	copy(out, blocks)

	for idx, blk := range out {
		ab, ok := blk.(*AuthorIDsBlock)
		if !ok {
			continue
		}
		used := make(map[uint16]bool, len(ab.AuthorUUIDs))
		for aid, existing := range ab.AuthorUUIDs {
			used[aid] = true
			if aid >= 1 && aid <= 255 && strings.EqualFold(existing, uuid) {
				return uint8(aid), out, nil
			}
		}
		for cand := uint16(1); cand <= 255; cand++ {
			if !used[cand] {
				cloned := make(map[uint16]string, len(ab.AuthorUUIDs)+1)
				for k, v := range ab.AuthorUUIDs {
					cloned[k] = v
				}
				cloned[cand] = uuid
				out[idx] = &AuthorIDsBlock{
					AuthorUUIDs: cloned,
					ExtraData:   ab.ExtraData,
				}
				return uint8(cand), out, nil
			}
		}
		return 0, nil, fmt.Errorf("rmscene: no free uint8 author IDs remaining in AuthorIDsBlock")
	}

	newAuth := &AuthorIDsBlock{
		AuthorUUIDs: map[uint16]string{1: uuid},
	}
	out = append([]Block{newAuth}, out...)
	return 1, out, nil
}

// UpsertLayer creates or replaces a named toggleable Group layer under RootID
// (Label: label, Visible: true) containing items (strokes and/or positioned
// 0x0E/0x0F image cards). All other layers, PDF highlights, RootTextBlock,
// SceneInfoBlock.CurrentLayer, user-owned image assets, and UnreadableBlock
// entries are preserved verbatim.
func UpsertLayer(existingBlocks []Block, authorUUID, label string, items []LayerItem) ([]Block, error) {
	if strings.TrimSpace(label) == "" {
		return nil, fmt.Errorf("rmscene: layer label must not be empty")
	}

	authorID, blocks, err := AllocateAuthorID(existingBlocks, authorUUID)
	if err != nil {
		return nil, err
	}

	blocks = ensureBaseBlocks(blocks, authorID)

	clock := maxPart2ForAuthor(blocks, authorID)
	if clock < 15 {
		clock = 15
	}
	nextID := func() CrdtID {
		clock++
		return CrdtID{Part1: authorID, Part2: clock}
	}

	layerNodeID, hasLayer, lastRootItemID := findNamedLayer(blocks, label)

	// Track which image assets are used by OTHER layers so we only prune stale
	// assets that belonged exclusively to the replaced target layer.
	otherLayerAssets := make(map[string]bool)
	oldTargetAssets := make(map[string]bool)
	if hasLayer {
		for _, blk := range blocks {
			ib, ok := blk.(*SceneImageItemBlock)
			if !ok || !ib.Item.HasValue || ib.Item.Value == nil {
				continue
			}
			aid := ib.Item.Value.AssetID()
			if aid == "" {
				continue
			}
			if ib.ParentID == layerNodeID {
				oldTargetAssets[aid] = true
			} else {
				otherLayerAssets[aid] = true
			}
		}
	}

	// Build filtered block list, preserving all non-target-layer blocks verbatim.
	var out []Block
	mergedImages := make(map[string]*ImageInfo)
	imageInfoIdx := -1
	var imageInfoExtra []byte

	for _, blk := range blocks {
		if hasLayer {
			switch b := blk.(type) {
			case *SceneLineItemBlock:
				if b.ParentID == layerNodeID {
					continue
				}
			case *SceneImageItemBlock:
				if b.ParentID == layerNodeID {
					continue
				}
			case *TreeNodeBlock:
				if b.Group != nil && b.Group.NodeID == layerNodeID {
					gCopy := *b.Group
					gCopy.Visible = LwwValue[bool]{Timestamp: nextID(), Value: true}
					out = append(out, &TreeNodeBlock{Group: &gCopy, ExtraData: b.ExtraData})
					continue
				}
			}
		}
		if infoBlk, ok := blk.(*SceneImageInfoBlock); ok {
			if imageInfoIdx == -1 {
				imageInfoIdx = len(out)
				out = append(out, nil) // placeholder updated after new items are added
				imageInfoExtra = infoBlk.ExtraData
			}
			for aid, info := range infoBlk.Images {
				if oldTargetAssets[aid] && !otherLayerAssets[aid] {
					continue
				}
				mergedImages[aid] = info
			}
			continue
		}
		out = append(out, blk)
	}

	// If target layer did not exist, create SceneTreeBlock, TreeNodeBlock, and SceneGroupItemBlock.
	if !hasLayer {
		layerNodeID = nextID()
		labelTS := nextID()
		visTS := nextID()
		groupItemID := nextID()

		layerGroup := NewGroup(layerNodeID)
		layerGroup.Label = LwwValue[string]{Timestamp: labelTS, Value: label}
		layerGroup.Visible = LwwValue[bool]{Timestamp: visTS, Value: true}

		out = append(out,
			&SceneTreeBlock{
				TreeID:   layerNodeID,
				NodeID:   EndMarker,
				IsUpdate: true,
				ParentID: RootID,
			},
			&TreeNodeBlock{Group: layerGroup},
			&SceneGroupItemBlock{
				ParentID: RootID,
				Item: CrdtSequenceItem[CrdtID]{
					ItemID:   groupItemID,
					LeftID:   lastRootItemID,
					RightID:  EndMarker,
					Value:    layerNodeID,
					HasValue: true,
				},
			},
		)
	}

	// Emit new layer items chained cleanly under layerNodeID.
	prevItemID := EndMarker
	var newItemBlocks []Block
	for _, rawItem := range items {
		switch it := rawItem.(type) {
		case *lineLayerItem:
			if it == nil || it.line == nil {
				return nil, fmt.Errorf("rmscene: nil Line in LayerItem")
			}
			id := nextID()
			newItemBlocks = append(newItemBlocks, &SceneLineItemBlock{
				ParentID: layerNodeID,
				Item: CrdtSequenceItem[*Line]{
					ItemID:   id,
					LeftID:   prevItemID,
					RightID:  EndMarker,
					Value:    it.line,
					HasValue: true,
				},
			})
			prevItemID = id

		case *imageLayerItem:
			if it == nil {
				return nil, fmt.Errorf("rmscene: nil ImagePlacement in LayerItem")
			}
			p := it.placement
			if strings.TrimSpace(p.Filename) == "" {
				return nil, fmt.Errorf("rmscene: image placement filename must not be empty")
			}
			if p.W <= 0 || p.H <= 0 {
				return nil, fmt.Errorf("rmscene: image placement dimensions must be positive (got %gx%g)", p.W, p.H)
			}
			assetUUID := strings.ToLower(strings.TrimSpace(p.AssetID))
			if assetUUID == "" {
				assetUUID = newRandomUUIDv4()
			}
			rawUUID, err := parseUUIDLE(assetUUID)
			if err != nil {
				return nil, err
			}
			infoTS := nextID()
			mergedImages[assetUUID] = &ImageInfo{
				Filename: LwwValue[string]{Timestamp: infoTS, Value: p.Filename},
				Flags:    LwwValue[[]byte]{Timestamp: infoTS, Value: []byte{0x11, 0x00}},
			}

			uuidTS := nextID()
			imgTS := nextID()
			itemID := nextID()
			verts := []ImageVertex{
				{X: p.X, Y: p.Y, U: 0, V: 0},
				{X: p.X + p.W, Y: p.Y, U: 1, V: 0},
				{X: p.X + p.W, Y: p.Y + p.H, U: 1, V: 1},
				{X: p.X, Y: p.Y + p.H, U: 0, V: 1},
			}
			intsCopy := make([]uint32, len(DefaultImageInts))
			copy(intsCopy, DefaultImageInts)

			newItemBlocks = append(newItemBlocks, &SceneImageItemBlock{
				ParentID: layerNodeID,
				Item: CrdtSequenceItem[*Image]{
					ItemID:  itemID,
					LeftID:  prevItemID,
					RightID: EndMarker,
					Value: &Image{
						UUID:        LwwValue[[]byte]{Timestamp: uuidTS, Value: rawUUID},
						Vertices:    verts,
						Timestamp:   imgTS,
						Filename:    p.Filename,
						UnknownInts: intsCopy,
					},
					HasValue: true,
				},
			})
			prevItemID = itemID

		default:
			return nil, fmt.Errorf("rmscene: unsupported LayerItem type %T", rawItem)
		}
	}

	// Place or remove SceneImageInfoBlock (0x0E) before newly appended 0x0F items.
	if len(mergedImages) > 0 {
		infoBlk := &SceneImageInfoBlock{
			Images:    mergedImages,
			ExtraData: imageInfoExtra,
		}
		if imageInfoIdx >= 0 {
			out[imageInfoIdx] = infoBlk
		} else {
			out = append(out, infoBlk)
		}
	} else if imageInfoIdx >= 0 {
		out = append(out[:imageInfoIdx], out[imageInfoIdx+1:]...)
	}

	out = append(out, newItemBlocks...)
	return out, nil
}

// RemoveLayer removes a named layer under RootID along with all items and
// exclusively-owned 0x0E image declarations belonging to that layer.
// If no layer matches label, a shallow copy of existingBlocks is returned.
func RemoveLayer(existingBlocks []Block, label string) ([]Block, error) {
	if strings.TrimSpace(label) == "" {
		return nil, fmt.Errorf("rmscene: layer label must not be empty")
	}

	layerNodeID, hasLayer, _ := findNamedLayer(existingBlocks, label)
	if !hasLayer {
		out := make([]Block, len(existingBlocks))
		copy(out, existingBlocks)
		return out, nil
	}

	// Identify the removed SceneGroupItemBlock so we can relink any successor under RootID.
	var removedItemID, removedLeftID CrdtID
	otherAssets := make(map[string]bool)
	removedAssets := make(map[string]bool)
	for _, blk := range existingBlocks {
		switch b := blk.(type) {
		case *SceneGroupItemBlock:
			if b.ParentID == RootID && b.Item.HasValue && b.Item.Value == layerNodeID {
				removedItemID = b.Item.ItemID
				removedLeftID = b.Item.LeftID
			}
		case *SceneImageItemBlock:
			if b.Item.HasValue && b.Item.Value != nil {
				aid := b.Item.Value.AssetID()
				if aid == "" {
					continue
				}
				if b.ParentID == layerNodeID {
					removedAssets[aid] = true
				} else {
					otherAssets[aid] = true
				}
			}
		}
	}

	var out []Block
	for _, blk := range existingBlocks {
		switch b := blk.(type) {
		case *SceneTreeBlock:
			if b.TreeID == layerNodeID {
				continue
			}
		case *TreeNodeBlock:
			if b.Group != nil && b.Group.NodeID == layerNodeID {
				continue
			}
		case *SceneGroupItemBlock:
			if b.ParentID == RootID && b.Item.HasValue && b.Item.Value == layerNodeID {
				continue
			}
			if b.ParentID == RootID && removedItemID != EndMarker && b.Item.LeftID == removedItemID {
				bCopy := *b
				bCopy.Item.LeftID = removedLeftID
				out = append(out, &bCopy)
				continue
			}
		case *SceneLineItemBlock:
			if b.ParentID == layerNodeID {
				continue
			}
		case *SceneImageItemBlock:
			if b.ParentID == layerNodeID {
				continue
			}
		case *SceneImageInfoBlock:
			kept := make(map[string]*ImageInfo)
			for aid, info := range b.Images {
				if removedAssets[aid] && !otherAssets[aid] {
					continue
				}
				kept[aid] = info
			}
			if len(kept) > 0 {
				out = append(out, &SceneImageInfoBlock{Images: kept, ExtraData: b.ExtraData})
			}
			continue
		}
		out = append(out, blk)
	}
	return out, nil
}

func ensureBaseBlocks(blocks []Block, authorID uint8) []Block {
	var hasMigration, hasPageInfo, hasRootNode bool
	for _, blk := range blocks {
		switch b := blk.(type) {
		case *MigrationInfoBlock:
			hasMigration = true
		case *PageInfoBlock:
			hasPageInfo = true
		case *TreeNodeBlock:
			if b.Group != nil && b.Group.NodeID == RootID {
				hasRootNode = true
			}
		}
	}

	out := blocks
	if !hasMigration {
		out = append(out, &MigrationInfoBlock{
			MigrationID: CrdtID{Part1: authorID, Part2: 1},
			IsDevice:    true,
		})
	}
	if !hasPageInfo {
		out = append(out, &PageInfoBlock{LoadsCount: 1})
	}
	if !hasRootNode {
		out = append(out, &TreeNodeBlock{Group: NewGroup(RootID)})
	}
	return out
}

func findNamedLayer(blocks []Block, label string) (nodeID CrdtID, found bool, lastRootItemID CrdtID) {
	rootChildren := make(map[CrdtID]bool)
	for _, blk := range blocks {
		gb, ok := blk.(*SceneGroupItemBlock)
		if !ok || gb.ParentID != RootID {
			continue
		}
		lastRootItemID = gb.Item.ItemID
		if gb.Item.HasValue && gb.Item.DeletedLength == 0 {
			rootChildren[gb.Item.Value] = true
		}
	}
	for _, blk := range blocks {
		tb, ok := blk.(*TreeNodeBlock)
		if !ok || tb.Group == nil {
			continue
		}
		if rootChildren[tb.Group.NodeID] && tb.Group.Label.Value == label {
			return tb.Group.NodeID, true, lastRootItemID
		}
	}
	return EndMarker, false, lastRootItemID
}

func maxPart2ForAuthor(blocks []Block, authorID uint8) uint64 {
	var maxP2 uint64
	bump := func(id CrdtID) {
		if id.Part1 == authorID && id.Part2 > maxP2 {
			maxP2 = id.Part2
		}
	}
	bumpPtr := func(id *CrdtID) {
		if id != nil {
			bump(*id)
		}
	}

	for _, blk := range blocks {
		switch b := blk.(type) {
		case *MigrationInfoBlock:
			bump(b.MigrationID)
		case *SceneTreeBlock:
			bump(b.TreeID)
			bump(b.NodeID)
			bump(b.ParentID)
		case *TreeNodeBlock:
			if b.Group != nil {
				bump(b.Group.NodeID)
				bump(b.Group.Label.Timestamp)
				bump(b.Group.Visible.Timestamp)
				if b.Group.AnchorID != nil {
					bump(b.Group.AnchorID.Timestamp)
					bump(b.Group.AnchorID.Value)
				}
				if b.Group.AnchorType != nil {
					bump(b.Group.AnchorType.Timestamp)
				}
				if b.Group.AnchorThreshold != nil {
					bump(b.Group.AnchorThreshold.Timestamp)
				}
				if b.Group.AnchorOriginX != nil {
					bump(b.Group.AnchorOriginX.Timestamp)
				}
			}
		case *SceneGroupItemBlock:
			bump(b.ParentID)
			bump(b.Item.ItemID)
			bump(b.Item.LeftID)
			bump(b.Item.RightID)
			bump(b.Item.Value)
		case *SceneLineItemBlock:
			bump(b.ParentID)
			bump(b.Item.ItemID)
			bump(b.Item.LeftID)
			bump(b.Item.RightID)
			if b.Item.HasValue && b.Item.Value != nil {
				bumpPtr(b.Item.Value.MoveID)
			}
		case *SceneGlyphItemBlock:
			bump(b.ParentID)
			bump(b.Item.ItemID)
			bump(b.Item.LeftID)
			bump(b.Item.RightID)
		case *SceneTextItemBlock:
			bump(b.ParentID)
			bump(b.Item.ItemID)
			bump(b.Item.LeftID)
			bump(b.Item.RightID)
		case *SceneTombstoneItemBlock:
			bump(b.ParentID)
			bump(b.Item.ItemID)
			bump(b.Item.LeftID)
			bump(b.Item.RightID)
		case *SceneInfoBlock:
			bump(b.CurrentLayer.Timestamp)
			bump(b.CurrentLayer.Value)
			if b.BackgroundVisible != nil {
				bump(b.BackgroundVisible.Timestamp)
			}
			if b.RootDocumentVisible != nil {
				bump(b.RootDocumentVisible.Timestamp)
			}
			if b.Viewport != nil {
				bump(b.Viewport.Timestamp)
			}
			if b.PaperSizeLWW != nil {
				bump(b.PaperSizeLWW.Timestamp)
			}
			if b.UnknownByte9 != nil {
				bump(b.UnknownByte9.Timestamp)
			}
		case *SceneImageInfoBlock:
			for _, info := range b.Images {
				if info != nil {
					bump(info.Filename.Timestamp)
					bump(info.Flags.Timestamp)
				}
			}
		case *SceneImageItemBlock:
			bump(b.ParentID)
			bump(b.Item.ItemID)
			bump(b.Item.LeftID)
			bump(b.Item.RightID)
			if b.Item.HasValue && b.Item.Value != nil {
				bump(b.Item.Value.UUID.Timestamp)
				bump(b.Item.Value.Timestamp)
				bumpPtr(b.Item.Value.MoveID)
			}
		case *RootTextBlock:
			bump(b.BlockID)
			if b.Value != nil {
				for _, it := range b.Value.Items.SequenceItems() {
					bump(it.ItemID)
					if n := uint64(len([]rune(it.Value.Text))); n > 1 {
						bump(CrdtID{Part1: it.ItemID.Part1, Part2: it.ItemID.Part2 + n - 1})
					}
					bump(it.LeftID)
					bump(it.RightID)
				}
				for cid, st := range b.Value.Styles {
					bump(cid)
					bump(st.Timestamp)
				}
			}
		}
	}
	return maxP2
}
