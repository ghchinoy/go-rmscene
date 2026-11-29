package rmscene

import (
	"crypto/rand"
	"fmt"
	"io"
	"strings"
)

// ParseMarkdown converts a subset of Markdown (headings H1–H3, inline bold/italic,
// bullets & nested bullets, numbered & nested numbered lists, checkboxes, and plain
// paragraphs) into a TextDocument suitable for BuildTextBlocks / MarkdownToRM.
func ParseMarkdown(md string) *TextDocument {
	normalized := strings.ReplaceAll(md, "\r\n", "\n")
	normalized = strings.TrimSuffix(normalized, "\n")
	if normalized == "" {
		return &TextDocument{}
	}

	rawLines := strings.Split(normalized, "\n")
	paragraphs := make([]Paragraph, 0, len(rawLines))
	for _, line := range rawLines {
		style, fields, body := parseMarkdownLinePrefix(line)
		spans := parseInlineMarkdown(body)
		paragraphs = append(paragraphs, Paragraph{
			Contents: spans,
			Style:    LwwValue[ParagraphStyle]{Value: style},
			Fields:   fields,
		})
	}
	return &TextDocument{Paragraphs: paragraphs}
}

func parseMarkdownLinePrefix(line string) (ParagraphStyle, *ParagraphStyleFields, string) {
	// Headings
	if strings.HasPrefix(line, "# ") {
		return ParagraphStyleHeading, nil, strings.TrimPrefix(line, "# ")
	}
	if strings.HasPrefix(line, "## ") {
		f2 := uint8(2)
		f3 := uint32(3)
		return ParagraphStyleBold, &ParagraphStyleFields{Field2: &f2, Field3: &f3}, strings.TrimPrefix(line, "## ")
	}
	if strings.HasPrefix(line, "### ") {
		return ParagraphStyleBold, nil, strings.TrimPrefix(line, "### ")
	}

	// Measure leading indentation (2 spaces or 1 tab = 1 nesting level).
	indentCols := 0
	i := 0
	for i < len(line) {
		switch line[i] {
		case ' ':
			indentCols++
			i++
		case '\t':
			indentCols += 2
			i++
		default:
			goto doneIndent
		}
	}
doneIndent:
	trimmed := line[i:]
	level := indentCols / 2

	// Checkboxes
	if strings.HasPrefix(trimmed, "- [x] ") || strings.HasPrefix(trimmed, "- [X] ") ||
		strings.HasPrefix(trimmed, "* [x] ") || strings.HasPrefix(trimmed, "* [X] ") {
		return ParagraphStyleCheckboxChecked, nil, trimmed[6:]
	}
	if strings.HasPrefix(trimmed, "- [ ] ") || strings.HasPrefix(trimmed, "* [ ] ") {
		return ParagraphStyleCheckbox, nil, trimmed[6:]
	}

	// Unordered bullets
	if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
		body := trimmed[2:]
		if level == 0 {
			return ParagraphStyleBullet, nil, body
		}
		f2 := uint8(3)
		f3 := uint32(level)
		return ParagraphStyleBullet2, &ParagraphStyleFields{Field2: &f2, Field3: &f3}, body
	}

	// Numbered lists (e.g. "1. ", "12. ")
	if numBody, ok := trimNumberedPrefix(trimmed); ok {
		if level == 0 {
			return ParagraphStyleNumbered, nil, numBody
		}
		f2 := uint8(3)
		f3 := uint32(0x20 | level)
		return ParagraphStyleNumberedNested, &ParagraphStyleFields{Field2: &f2, Field3: &f3}, numBody
	}

	return ParagraphStylePlain, nil, line
}

func trimNumberedPrefix(s string) (string, bool) {
	j := 0
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j == 0 || j+1 >= len(s) || s[j] != '.' || s[j+1] != ' ' {
		return "", false
	}
	return s[j+2:], true
}

// parseInlineMarkdown splits a paragraph body into normal/bold/italic CrdtStr spans.
func parseInlineMarkdown(s string) []CrdtStr {
	if s == "" {
		return nil
	}
	var spans []CrdtStr
	var plain strings.Builder
	flushPlain := func() {
		if plain.Len() > 0 {
			spans = append(spans, CrdtStr{
				Text:       plain.String(),
				FontWeight: "normal",
				FontStyle:  "normal",
			})
			plain.Reset()
		}
	}

	i := 0
	for i < len(s) {
		if strings.HasPrefix(s[i:], "***") {
			if end := strings.Index(s[i+3:], "***"); end > 0 {
				flushPlain()
				spans = append(spans, CrdtStr{
					Text:       s[i+3 : i+3+end],
					FontWeight: "bold",
					FontStyle:  "italic",
				})
				i += 3 + end + 3
				continue
			}
		}
		if strings.HasPrefix(s[i:], "**") {
			if end := strings.Index(s[i+2:], "**"); end > 0 {
				flushPlain()
				spans = append(spans, CrdtStr{
					Text:       s[i+2 : i+2+end],
					FontWeight: "bold",
					FontStyle:  "normal",
				})
				i += 2 + end + 2
				continue
			}
		}
		if s[i] == '*' {
			if end := strings.IndexByte(s[i+1:], '*'); end > 0 {
				flushPlain()
				spans = append(spans, CrdtStr{
					Text:       s[i+1 : i+1+end],
					FontWeight: "normal",
					FontStyle:  "italic",
				})
				i += 1 + end + 1
				continue
			}
		}
		plain.WriteByte(s[i])
		i++
	}
	flushPlain()
	return spans
}

// BuildTextBlocks constructs a complete, valid set of .rm v6 blocks representing doc
// as an editable typed-text page. If authorUUID is empty, a random v4 UUID is generated.
func BuildTextBlocks(doc *TextDocument, authorUUID string) []Block {
	if authorUUID == "" {
		authorUUID = newRandomUUIDv4()
	}

	const author uint8 = 1
	nextID := uint64(16)
	allocID := func(count uint64) CrdtID {
		id := CrdtID{Part1: author, Part2: nextID}
		nextID += count
		return id
	}

	var items []CrdtSequenceItem[TextItemValue]
	styles := make(map[CrdtID]LwwValue[ParagraphStyle])
	styleFields := make(map[CrdtID]ParagraphStyleFields)

	prevID := EndMarker
	bold := false
	italic := false
	totalChars := 0

	appendItem := func(val TextItemValue, idCount uint64) CrdtID {
		id := allocID(idCount)
		items = append(items, CrdtSequenceItem[TextItemValue]{
			ItemID:   id,
			LeftID:   prevID,
			RightID:  EndMarker,
			Value:    val,
			HasValue: true,
		})
		// ExpandTextItems advances sequential IDs across multi-rune strings, so the
		// logical predecessor of the next item is the last rune's CrdtID.
		prevID = CrdtID{Part1: id.Part1, Part2: id.Part2 + idCount - 1}
		return id
	}

	emitFormatCode := func(code int) {
		c := code
		appendItem(TextItemValue{FormatCode: &c}, 1)
	}

	if doc != nil {
		for pIdx, p := range doc.Paragraphs {
			// Reset inline styling at paragraph boundaries so styles never bleed.
			if bold {
				emitFormatCode(2)
				bold = false
			}
			if italic {
				emitFormatCode(4)
				italic = false
			}

			startID := EndMarker
			if pIdx > 0 {
				startID = appendItem(TextItemValue{Text: "\n"}, 1)
				totalChars++
			}
			styles[startID] = LwwValue[ParagraphStyle]{
				Timestamp: CrdtID{Part1: author, Part2: 15},
				Value:     p.Style.Value,
			}
			if p.Fields != nil && (p.Fields.Field2 != nil || p.Fields.Field3 != nil) {
				styleFields[startID] = *p.Fields
			}

			for _, sp := range p.Contents {
				if sp.Text == "" {
					continue
				}
				wantBold := sp.FontWeight == "bold"
				wantItalic := sp.FontStyle == "italic"
				if wantBold != bold {
					if wantBold {
						emitFormatCode(1)
					} else {
						emitFormatCode(2)
					}
					bold = wantBold
				}
				if wantItalic != italic {
					if wantItalic {
						emitFormatCode(3)
					} else {
						emitFormatCode(4)
					}
					italic = wantItalic
				}
				nRunes := uint64(len([]rune(sp.Text)))
				appendItem(TextItemValue{Text: sp.Text}, nRunes)
				totalChars += int(nRunes)
			}
		}
		if bold {
			emitFormatCode(2)
		}
		if italic {
			emitFormatCode(4)
		}
	}

	if len(styles) == 0 {
		styles[EndMarker] = LwwValue[ParagraphStyle]{
			Timestamp: CrdtID{Part1: author, Part2: 15},
			Value:     ParagraphStylePlain,
		}
	}

	lineCount := 1
	if doc != nil && len(doc.Paragraphs) > 0 {
		lineCount = len(doc.Paragraphs)
	}

	layerID := CrdtID{Part1: 0, Part2: 11}
	rootGroup := NewGroup(RootID)
	layerGroup := NewGroup(layerID)
	layerGroup.Label = LwwValue[string]{Timestamp: CrdtID{Part1: 0, Part2: 12}, Value: "Layer 1"}

	return []Block{
		&AuthorIDsBlock{AuthorUUIDs: map[uint16]string{1: authorUUID}},
		&MigrationInfoBlock{MigrationID: CrdtID{Part1: 1, Part2: 1}, IsDevice: true},
		&PageInfoBlock{
			LoadsCount:     1,
			MergesCount:    0,
			TextCharsCount: uint32(totalChars + 1),
			TextLinesCount: uint32(lineCount),
		},
		&SceneTreeBlock{
			TreeID:   layerID,
			NodeID:   EndMarker,
			IsUpdate: true,
			ParentID: RootID,
		},
		&RootTextBlock{
			BlockID: EndMarker,
			Value: &Text{
				Items:       NewCrdtSequence(items),
				Styles:      styles,
				StyleFields: styleFields,
				PosX:        -468.0,
				PosY:        234.0,
				Width:       936.0,
			},
		},
		&TreeNodeBlock{Group: rootGroup},
		&TreeNodeBlock{Group: layerGroup},
		&SceneGroupItemBlock{
			ParentID: RootID,
			Item: CrdtSequenceItem[CrdtID]{
				ItemID:   CrdtID{Part1: 0, Part2: 13},
				LeftID:   EndMarker,
				RightID:  EndMarker,
				Value:    layerID,
				HasValue: true,
			},
		},
	}
}

// MarkdownToRM parses Markdown into an editable .rm v6 typed-text page and writes
// the binary stream to w.
func MarkdownToRM(md string, w io.Writer) error {
	doc := ParseMarkdown(md)
	blocks := BuildTextBlocks(doc, "")
	return WriteBlocks(w, blocks)
}

func newRandomUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
