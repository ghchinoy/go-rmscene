package rmscene

import "fmt"

// CrdtID is a two-part CRDT identifier or Lamport-style timestamp.
type CrdtID struct {
	Part1 uint8  `json:"part1"`
	Part2 uint64 `json:"part2"`
}

// String formats a CrdtID matching rmscene's representation.
func (id CrdtID) String() string {
	return fmt.Sprintf("CrdtId(%d, %d)", id.Part1, id.Part2)
}

// EndMarker is the sentinel CrdtID(0, 0) used at sequence boundaries.
var EndMarker = CrdtID{Part1: 0, Part2: 0}

// RootID is the default root Group node ID CrdtID(0, 1).
var RootID = CrdtID{Part1: 0, Part2: 1}

// LwwValue is a Last-Write-Wins container holding a value and its timestamp.
type LwwValue[T any] struct {
	Timestamp CrdtID `json:"timestamp"`
	Value     T      `json:"value"`
}

// RGBA represents a 32-bit color with 8-bit channels.
type RGBA struct {
	R uint8 `json:"r"`
	G uint8 `json:"g"`
	B uint8 `json:"b"`
	A uint8 `json:"a"`
}

// SceneItem is the interface implemented by items stored in a SceneTree.
type SceneItem interface {
	sceneItem()
}

// Group represents a layer or nested group of SceneItems.
type Group struct {
	NodeID          CrdtID                   `json:"node_id"`
	Children        *CrdtSequence[SceneItem] `json:"-"`
	Label           LwwValue[string]         `json:"label"`
	Visible         LwwValue[bool]           `json:"visible"`
	AnchorID        *LwwValue[CrdtID]        `json:"anchor_id,omitempty"`
	AnchorType      *LwwValue[uint8]         `json:"anchor_type,omitempty"`
	AnchorThreshold *LwwValue[float32]       `json:"anchor_threshold,omitempty"`
	AnchorOriginX   *LwwValue[float32]       `json:"anchor_origin_x,omitempty"`
}

func (*Group) sceneItem() {}

// NewGroup initializes a Group with an empty CrdtSequence and default visibility.
func NewGroup(nodeID CrdtID) *Group {
	return &Group{
		NodeID:   nodeID,
		Children: NewCrdtSequence[SceneItem](nil),
		Label:    LwwValue[string]{Timestamp: EndMarker, Value: ""},
		Visible:  LwwValue[bool]{Timestamp: EndMarker, Value: true},
	}
}

// PenColor identifies a reMarkable palette color index.
type PenColor uint32

const (
	PenColorBlack       PenColor = 0
	PenColorGray        PenColor = 1
	PenColorWhite       PenColor = 2
	PenColorYellow      PenColor = 3
	PenColorGreen       PenColor = 4
	PenColorPink        PenColor = 5
	PenColorBlue        PenColor = 6
	PenColorRed         PenColor = 7
	PenColorGrayOverlap PenColor = 8
	PenColorHighlight   PenColor = 9
	PenColorGreen2      PenColor = 10
	PenColorCyan        PenColor = 11
	PenColorMagenta     PenColor = 12
	PenColorYellow2     PenColor = 13
)

// Pen identifies a reMarkable drawing tool.
type Pen uint32

const (
	PenPaintbrush1       Pen = 0
	PenPencil1           Pen = 1
	PenBallpoint1        Pen = 2
	PenMarker1           Pen = 3
	PenFineliner1        Pen = 4
	PenHighlighter1      Pen = 5
	PenEraser            Pen = 6
	PenMechanicalPencil1 Pen = 7
	PenEraserArea        Pen = 8
	PenPaintbrush2       Pen = 12
	PenMechanicalPencil2 Pen = 13
	PenPencil2           Pen = 14
	PenBallpoint2        Pen = 15
	PenMarker2           Pen = 16
	PenFineliner2        Pen = 17
	PenHighlighter2      Pen = 18
	PenCalligraphy       Pen = 21
	PenShader            Pen = 23
)

// IsHighlighter reports whether the pen is a highlighter tool.
func (p Pen) IsHighlighter() bool {
	return p == PenHighlighter1 || p == PenHighlighter2
}

// IsEraser reports whether the pen is an eraser tool.
func (p Pen) IsEraser() bool {
	return p == PenEraser || p == PenEraserArea
}

// Point is a single sampled stylus point along a stroke.
type Point struct {
	X         float32 `json:"x"`
	Y         float32 `json:"y"`
	Speed     uint16  `json:"speed"`
	Direction uint8   `json:"direction"`
	Width     uint16  `json:"width"`
	Pressure  uint8   `json:"pressure"`
}

// Line represents a single handwritten stroke.
type Line struct {
	Color          PenColor `json:"color"`
	Tool           Pen      `json:"tool"`
	Points         []Point  `json:"points"`
	ThicknessScale float64  `json:"thickness_scale"`
	StartingLength float32  `json:"starting_length"`
	MoveID         *CrdtID  `json:"move_id,omitempty"`
	ColorRGBA      *RGBA    `json:"color_rgba,omitempty"`
}

func (*Line) sceneItem() {}

// ParagraphStyle identifies paragraph-level formatting in typed text.
type ParagraphStyle uint8

const (
	ParagraphStyleBasic           ParagraphStyle = 0
	ParagraphStylePlain           ParagraphStyle = 1
	ParagraphStyleHeading         ParagraphStyle = 2
	ParagraphStyleBold            ParagraphStyle = 3
	ParagraphStyleBullet          ParagraphStyle = 4
	ParagraphStyleBullet2         ParagraphStyle = 5
	ParagraphStyleCheckbox        ParagraphStyle = 6
	ParagraphStyleCheckboxChecked ParagraphStyle = 7
	ParagraphStyleNumbered        ParagraphStyle = 10
	ParagraphStyleNumberedNested  ParagraphStyle = 11
)

// ParagraphStyleFields holds optional trailing fields written by firmware 3.2x
// after a paragraph style byte (nested list levels and second-level headings).
type ParagraphStyleFields struct {
	Field2 *uint8  `json:"field_2,omitempty"`
	Field3 *uint32 `json:"field_3,omitempty"`
}

// ListLevel returns the 0-based nesting level of a list item if known.
func (f *ParagraphStyleFields) ListLevel() (int, bool) {
	if f == nil || f.Field2 == nil || *f.Field2 != 3 || f.Field3 == nil {
		return 0, false
	}
	return int(*f.Field3 &^ 0x20), true
}

// TextItemValue holds either a string span or an inline formatting code.
type TextItemValue struct {
	Text       string `json:"text,omitempty"`
	FormatCode *int   `json:"format_code,omitempty"`
}

// Text represents a typed text block (RootTextBlock).
type Text struct {
	Items          *CrdtSequence[TextItemValue]        `json:"-"`
	Styles         map[CrdtID]LwwValue[ParagraphStyle] `json:"-"`
	StyleFields    map[CrdtID]ParagraphStyleFields     `json:"-"`
	StyleExtraData map[CrdtID][]byte                   `json:"-"`
	PosX           float64                             `json:"pos_x"`
	PosY           float64                             `json:"pos_y"`
	Width          float32                             `json:"width"`
}

func (*Text) sceneItem() {}

// AssetIDBytes is the raw byte length of an image asset UUID (mixed-endian LE).
const AssetIDBytes = 16

// ImageInfo declares an image asset in a SceneImageInfoBlock (0x0E).
type ImageInfo struct {
	Filename LwwValue[string] `json:"filename"`
	Flags    LwwValue[[]byte] `json:"flags"`
}

// ImageVertex represents one corner of an image placement quad.
type ImageVertex struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
	U float32 `json:"u"`
	V float32 `json:"v"`
}

// Image represents a native image asset placed in the scene (0x0F, item type 0x07).
type Image struct {
	UUID        LwwValue[[]byte] `json:"uuid"`
	Vertices    []ImageVertex    `json:"vertices"`
	Timestamp   CrdtID           `json:"timestamp"`
	MoveID      *CrdtID          `json:"move_id,omitempty"`
	Filename    string           `json:"filename,omitempty"`
	UnknownInts []uint32         `json:"unknown_ints,omitempty"`
}

func (*Image) sceneItem() {}

// AssetID returns the formatted UUID string of the referenced image asset.
func (img *Image) AssetID() string {
	if len(img.UUID.Value) != AssetIDBytes {
		return ""
	}
	return formatUUIDLE(img.UUID.Value)
}

// BoundingRect returns the axis-aligned bounding box of the placement quad.
func (img *Image) BoundingRect() (Rectangle, bool) {
	if len(img.Vertices) == 0 {
		return Rectangle{}, false
	}
	minX, maxX := img.Vertices[0].X, img.Vertices[0].X
	minY, maxY := img.Vertices[0].Y, img.Vertices[0].Y
	for _, v := range img.Vertices[1:] {
		if v.X < minX {
			minX = v.X
		}
		if v.X > maxX {
			maxX = v.X
		}
		if v.Y < minY {
			minY = v.Y
		}
		if v.Y > maxY {
			maxY = v.Y
		}
	}
	return Rectangle{
		X: float64(minX),
		Y: float64(minY),
		W: float64(maxX - minX),
		H: float64(maxY - minY),
	}, true
}

// Rectangle represents a highlight bounding box.
type Rectangle struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// GlyphRange represents highlighted text on a PDF or EPUB page.
type GlyphRange struct {
	Start      *uint32     `json:"start,omitempty"`
	Length     uint32      `json:"length"`
	Text       string      `json:"text"`
	Color      PenColor    `json:"color"`
	Rectangles []Rectangle `json:"rectangles"`
	ColorRGBA  *RGBA       `json:"color_rgba,omitempty"`
}

func (*GlyphRange) sceneItem() {}
