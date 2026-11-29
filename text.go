package rmscene

import "strings"

// CrdtStr represents a contiguous span of characters with uniform inline styling.
type CrdtStr struct {
	Text       string
	IDs        []CrdtID
	FontWeight string // "normal" or "bold"
	FontStyle  string // "normal" or "italic"
}

// Paragraph represents a single paragraph of typed text.
type Paragraph struct {
	Contents []CrdtStr
	StartID  CrdtID
	Style    LwwValue[ParagraphStyle]
}

// String concatenates all spans in the paragraph.
func (p Paragraph) String() string {
	var sb strings.Builder
	for _, c := range p.Contents {
		sb.WriteString(c.Text)
	}
	return sb.String()
}

// TextDocument holds the ordered paragraphs decoded from a RootTextBlock.
type TextDocument struct {
	Paragraphs []Paragraph
}

// String joins all paragraphs with newlines.
func (d *TextDocument) String() string {
	lines := make([]string, len(d.Paragraphs))
	for i, p := range d.Paragraphs {
		lines[i] = p.String()
	}
	return strings.Join(lines, "\n")
}

// ExpandTextItems expands multi-character TextItem spans into single-character
// CrdtSequenceItems with sequential CrdtIDs, matching rmscene's expand_text_items.
func ExpandTextItems(items []CrdtSequenceItem[TextItemValue]) []CrdtSequenceItem[TextItemValue] {
	var out []CrdtSequenceItem[TextItemValue]
	for _, item := range items {
		if item.DeletedLength > 0 {
			n := int(item.DeletedLength)
			itemID := item.ItemID
			leftID := item.LeftID
			for i := 0; i < n; i++ {
				rightID := item.RightID
				if i < n-1 {
					rightID = CrdtID{Part1: itemID.Part1, Part2: itemID.Part2 + 1}
				}
				out = append(out, CrdtSequenceItem[TextItemValue]{
					ItemID:        itemID,
					LeftID:        leftID,
					RightID:       rightID,
					DeletedLength: 1,
					Value:         TextItemValue{Text: ""},
					HasValue:      true,
				})
				leftID = itemID
				itemID = rightID
			}
			continue
		}
		if item.Value.FormatCode != nil {
			out = append(out, item)
			continue
		}
		runes := []rune(item.Value.Text)
		if len(runes) == 0 {
			continue
		}
		itemID := item.ItemID
		leftID := item.LeftID
		for i, r := range runes {
			rightID := item.RightID
			if i < len(runes)-1 {
				rightID = CrdtID{Part1: itemID.Part1, Part2: itemID.Part2 + 1}
			}
			out = append(out, CrdtSequenceItem[TextItemValue]{
				ItemID:        itemID,
				LeftID:        leftID,
				RightID:       rightID,
				DeletedLength: 0,
				Value:         TextItemValue{Text: string(r)},
				HasValue:      true,
			})
			leftID = itemID
			itemID = rightID
		}
	}
	return out
}

// ParseTextDocument converts a Text SceneItem into formatted paragraphs.
func ParseTextDocument(text *Text) (*TextDocument, error) {
	if text == nil || text.Items == nil {
		return &TextDocument{}, nil
	}

	expanded := ExpandTextItems(text.Items.SequenceItems())
	charSeq := NewCrdtSequence(expanded)
	keys, err := charSeq.Keys()
	if err != nil {
		return nil, err
	}

	fontWeight := "normal"
	fontStyle := "normal"

	var paragraphs []Paragraph
	idx := 0
	for idx < len(keys) {
		startID := EndMarker
		if first, ok := charSeq.Get(keys[idx]); ok && first.Value.FormatCode == nil && first.Value.Text == "\n" {
			startID = keys[idx]
			idx++
		}

		var spans []CrdtStr
		for idx < len(keys) {
			k := keys[idx]
			it, ok := charSeq.Get(k)
			if !ok {
				idx++
				continue
			}
			if it.Value.FormatCode != nil {
				switch *it.Value.FormatCode {
				case 1:
					fontWeight = "bold"
				case 2:
					fontWeight = "normal"
				case 3:
					fontStyle = "italic"
				case 4:
					fontStyle = "normal"
				}
				idx++
				continue
			}
			if it.Value.Text == "\n" {
				break
			}
			if it.Value.Text != "" {
				if len(spans) == 0 || spans[len(spans)-1].FontWeight != fontWeight || spans[len(spans)-1].FontStyle != fontStyle {
					spans = append(spans, CrdtStr{
						FontWeight: fontWeight,
						FontStyle:  fontStyle,
					})
				}
				last := &spans[len(spans)-1]
				last.Text += it.Value.Text
				last.IDs = append(last.IDs, k)
			}
			idx++
		}

		style := LwwValue[ParagraphStyle]{Timestamp: EndMarker, Value: ParagraphStylePlain}
		if st, ok := text.Styles[startID]; ok {
			style = st
		}
		paragraphs = append(paragraphs, Paragraph{
			Contents: spans,
			StartID:  startID,
			Style:    style,
		})
	}

	return &TextDocument{Paragraphs: paragraphs}, nil
}

// ExtractText returns the plain text from a Text SceneItem.
func ExtractText(text *Text) (string, error) {
	doc, err := ParseTextDocument(text)
	if err != nil {
		return "", err
	}
	return doc.String(), nil
}

// ExtractHighlights returns all GlyphRange highlights in a SceneTree in order.
func ExtractHighlights(tree *SceneTree) ([]*GlyphRange, error) {
	var out []*GlyphRange
	err := tree.Walk(func(item SceneItem) error {
		if gr, ok := item.(*GlyphRange); ok {
			out = append(out, gr)
		}
		return nil
	})
	return out, err
}
