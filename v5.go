package rmscene

import (
	"fmt"
	"math"
)

// readV5Tree parses a legacy .rm version 5 file (after the 43-byte header) into a SceneTree.
func readV5Tree(d *DataStream) (*SceneTree, error) {
	numLayers, err := d.ReadUint32()
	if err != nil {
		return nil, fmt.Errorf("rmscene v5: read layer count: %w", err)
	}

	tree := NewSceneTree()
	tree.Version = 5

	var seq uint64 = 10
	prevLayerID := EndMarker
	for li := uint32(0); li < numLayers; li++ {
		numLines, err := d.ReadUint32()
		if err != nil {
			return nil, fmt.Errorf("rmscene v5: layer %d line count: %w", li, err)
		}
		seq++
		layerNodeID := CrdtID{Part1: 0, Part2: seq}
		layerGroup := NewGroup(layerNodeID)
		layerGroup.Label = LwwValue[string]{Value: fmt.Sprintf("Layer %d", li+1)}
		tree.nodes[layerNodeID] = layerGroup

		seq++
		layerItemID := CrdtID{Part1: 0, Part2: seq}
		_ = tree.Root.Children.Add(CrdtSequenceItem[SceneItem]{
			ItemID:   layerItemID,
			LeftID:   prevLayerID,
			RightID:  EndMarker,
			Value:    layerGroup,
			HasValue: true,
		})
		prevLayerID = layerItemID

		prevLineID := EndMarker
		for si := uint32(0); si < numLines; si++ {
			brushType, err := d.ReadUint32()
			if err != nil {
				return nil, err
			}
			color, err := d.ReadUint32()
			if err != nil {
				return nil, err
			}
			// unknown padding uint32
			if _, err := d.ReadUint32(); err != nil {
				return nil, err
			}
			brushBaseSize, err := d.ReadFloat32()
			if err != nil {
				return nil, err
			}
			// unknown float32 (present in v5)
			if _, err := d.ReadUint32(); err != nil {
				return nil, err
			}
			numPoints, err := d.ReadUint32()
			if err != nil {
				return nil, err
			}

			if err := d.checkAvailable(uint64(numPoints), 6*4); err != nil {
				return nil, err
			}
			pts := make([]Point, numPoints)
			for pi := uint32(0); pi < numPoints; pi++ {
				x, err := d.ReadFloat32()
				if err != nil {
					return nil, err
				}
				y, err := d.ReadFloat32()
				if err != nil {
					return nil, err
				}
				speed, err := d.ReadFloat32()
				if err != nil {
					return nil, err
				}
				dir, err := d.ReadFloat32()
				if err != nil {
					return nil, err
				}
				width, err := d.ReadFloat32()
				if err != nil {
					return nil, err
				}
				press, err := d.ReadFloat32()
				if err != nil {
					return nil, err
				}
				pts[pi] = Point{
					X:         x,
					Y:         y,
					Speed:     uint16(math.Round(float64(speed * 4))),
					Direction: uint8(math.Round(255 * float64(dir) / (math.Pi * 2))),
					Width:     uint16(math.Round(float64(width * 4))),
					Pressure:  uint8(math.Round(float64(press * 255))),
				}
			}

			line := &Line{
				Color:          PenColor(color),
				Tool:           Pen(brushType),
				Points:         pts,
				ThicknessScale: float64(brushBaseSize),
			}
			seq++
			lineID := CrdtID{Part1: 0, Part2: seq}
			_ = layerGroup.Children.Add(CrdtSequenceItem[SceneItem]{
				ItemID:   lineID,
				LeftID:   prevLineID,
				RightID:  EndMarker,
				Value:    line,
				HasValue: true,
			})
			prevLineID = lineID
		}
	}
	return tree, nil
}
