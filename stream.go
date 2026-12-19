package rmscene

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

const (
	// HeaderV6 is the 43-byte file header for reMarkable .rm version 6 files.
	HeaderV6 = "reMarkable .lines file, version=6          "
	// HeaderV5 is the 43-byte file header for legacy reMarkable .rm version 5 files.
	HeaderV5 = "reMarkable .lines file, version=5          "
)

// TagType identifies the wire encoding of a tagged field in .rm v6 streams.
type TagType uint8

const (
	TagByte1   TagType = 0x1
	TagByte4   TagType = 0x4
	TagByte8   TagType = 0x8
	TagLength4 TagType = 0xC
	TagID      TagType = 0xF
)

var (
	// ErrUnexpectedBlock indicates a tag index or type mismatch.
	ErrUnexpectedBlock = errors.New("rmscene: unexpected block tag")
	// ErrBlockOverflow indicates a reader read past a block or subblock boundary.
	ErrBlockOverflow = errors.New("rmscene: read past end of block")
)

// MainBlockInfo describes a top-level v6 block header.
type MainBlockInfo struct {
	Offset         int64
	Size           int64
	BlockType      uint8
	MinVersion     uint8
	CurrentVersion uint8
	ExtraData      []byte
}

// SubBlockInfo describes a length-prefixed subblock.
type SubBlockInfo struct {
	Offset    int64
	Size      int64
	ExtraData []byte
}

// minSubblockSize is the smallest encoding of a subblock: a one-byte tag and a uint32 length.
const minSubblockSize = 1 + 4

// DataStream reads low-level binary primitives from an io.ReadSeeker.
type DataStream struct {
	r io.ReadSeeker
}

// NewDataStream wraps an io.ReadSeeker.
func NewDataStream(r io.ReadSeeker) *DataStream {
	return &DataStream{r: r}
}

// Tell returns the current byte offset in the stream.
func (d *DataStream) Tell() (int64, error) {
	return d.r.Seek(0, io.SeekCurrent)
}

// SeekTo moves the stream to an absolute offset.
func (d *DataStream) SeekTo(pos int64) error {
	_, err := d.r.Seek(pos, io.SeekStart)
	return err
}

// remaining returns the number of unread bytes left in the stream.
func (d *DataStream) remaining() (int64, error) {
	pos, err := d.r.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	end, err := d.r.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	if _, err := d.r.Seek(pos, io.SeekStart); err != nil {
		return 0, err
	}
	return max(end-pos, 0), nil
}

// checkAvailable fails unless count elements of at least size bytes each fit in the unread input.
func (d *DataStream) checkAvailable(count, size uint64) error {
	rem, err := d.remaining()
	if err != nil {
		return err
	}
	if count > uint64(rem)/size {
		return fmt.Errorf("rmscene: %d elements of %d bytes exceed the %d bytes left in the stream: %w",
			count, size, rem, io.ErrUnexpectedEOF)
	}
	return nil
}

// ReadBytes reads exactly n bytes or returns io.EOF / io.ErrUnexpectedEOF.
func (d *DataStream) ReadBytes(n int) ([]byte, error) {
	if n == 0 {
		return nil, nil
	}
	if n < 0 {
		return nil, fmt.Errorf("rmscene: negative read length %d", n)
	}
	rem, err := d.remaining()
	if err != nil {
		return nil, err
	}
	if int64(n) > rem {
		// Fail as io.ReadFull would on a short stream, without allocating n bytes first.
		if _, err := d.r.Seek(0, io.SeekEnd); err != nil {
			return nil, err
		}
		if rem == 0 {
			return nil, io.EOF
		}
		return nil, io.ErrUnexpectedEOF
	}
	buf := make([]byte, n)
	_, err = io.ReadFull(d.r, buf)
	if err != nil {
		return nil, err
	}
	return buf, nil
}

// ReadHeader validates and consumes the 43-byte v6 header.
func (d *DataStream) ReadHeader() error {
	b, err := d.ReadBytes(len(HeaderV6))
	if err != nil {
		return err
	}
	if string(b) != HeaderV6 {
		return fmt.Errorf("rmscene: wrong header %q", string(b))
	}
	return nil
}

// ReadBool reads a 1-byte boolean.
func (d *DataStream) ReadBool() (bool, error) {
	v, err := d.ReadUint8()
	return v != 0, err
}

// ReadUint8 reads a single unsigned byte.
func (d *DataStream) ReadUint8() (uint8, error) {
	var b [1]byte
	if _, err := io.ReadFull(d.r, b[:]); err != nil {
		return 0, err
	}
	return b[0], nil
}

// ReadUint16 reads a little-endian uint16.
func (d *DataStream) ReadUint16() (uint16, error) {
	var b [2]byte
	if _, err := io.ReadFull(d.r, b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(b[:]), nil
}

// ReadUint32 reads a little-endian uint32.
func (d *DataStream) ReadUint32() (uint32, error) {
	var b [4]byte
	if _, err := io.ReadFull(d.r, b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}

// ReadFloat32 reads a little-endian IEEE 754 float32.
func (d *DataStream) ReadFloat32() (float32, error) {
	u, err := d.ReadUint32()
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(u), nil
}

// ReadFloat64 reads a little-endian IEEE 754 float64.
func (d *DataStream) ReadFloat64() (float64, error) {
	var b [8]byte
	if _, err := io.ReadFull(d.r, b[:]); err != nil {
		return 0, err
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(b[:])), nil
}

// ReadVaruint reads an unsigned LEB128 varint.
func (d *DataStream) ReadVaruint() (uint64, error) {
	var shift uint
	var result uint64
	for {
		b, err := d.ReadUint8()
		if err != nil {
			return 0, err
		}
		result |= uint64(b&0x7F) << shift
		shift += 7
		if (b & 0x80) == 0 {
			return result, nil
		}
		if shift > 63 {
			return 0, errors.New("rmscene: varuint overflow")
		}
	}
}

// ReadCrdtID reads a uint8 part1 followed by a varuint part2.
func (d *DataStream) ReadCrdtID() (CrdtID, error) {
	p1, err := d.ReadUint8()
	if err != nil {
		return CrdtID{}, err
	}
	p2, err := d.ReadVaruint()
	if err != nil {
		return CrdtID{}, err
	}
	return CrdtID{Part1: p1, Part2: p2}, nil
}

func (d *DataStream) readTagValues() (uint64, TagType, error) {
	x, err := d.ReadVaruint()
	if err != nil {
		return 0, 0, err
	}
	index := x >> 4
	tt := TagType(x & 0xF)
	switch tt {
	case TagByte1, TagByte4, TagByte8, TagLength4, TagID:
		return index, tt, nil
	default:
		pos, _ := d.Tell()
		return 0, 0, fmt.Errorf("rmscene: bad tag type 0x%X at offset %d", uint8(tt), pos)
	}
}

// CheckTag peeks the next tag without advancing the stream.
func (d *DataStream) CheckTag(expectedIndex uint64, expectedType TagType) bool {
	pos, err := d.Tell()
	if err != nil {
		return false
	}
	defer func() { _ = d.SeekTo(pos) }()
	idx, tt, err := d.readTagValues()
	return err == nil && idx == expectedIndex && tt == expectedType
}

// ReadTag reads a tag and verifies expectedIndex and expectedType, rewinding on mismatch.
func (d *DataStream) ReadTag(expectedIndex uint64, expectedType TagType) error {
	pos, err := d.Tell()
	if err != nil {
		return err
	}
	idx, tt, err := d.readTagValues()
	if err != nil {
		_ = d.SeekTo(pos)
		return err
	}
	if idx != expectedIndex || tt != expectedType {
		_ = d.SeekTo(pos)
		return fmt.Errorf("%w: expected (%d, 0x%X), got (%d, 0x%X) at offset %d",
			ErrUnexpectedBlock, expectedIndex, uint8(expectedType), idx, uint8(tt), pos)
	}
	return nil
}

// TaggedBlockReader reads structured v6 blocks, subblocks, and tagged values.
type TaggedBlockReader struct {
	Data          *DataStream
	CurrentBlock  *MainBlockInfo
	subblockStack []*SubBlockInfo
}

// NewTaggedBlockReader wraps an io.ReadSeeker.
func NewTaggedBlockReader(r io.ReadSeeker) *TaggedBlockReader {
	return &TaggedBlockReader{Data: NewDataStream(r)}
}

// ReadHeader validates the 43-byte v6 header.
func (t *TaggedBlockReader) ReadHeader() error {
	return t.Data.ReadHeader()
}

// ReadID reads a tagged CRDT ID.
func (t *TaggedBlockReader) ReadID(index uint64) (CrdtID, error) {
	if err := t.Data.ReadTag(index, TagID); err != nil {
		return CrdtID{}, err
	}
	return t.Data.ReadCrdtID()
}

// ReadBool reads a tagged bool.
func (t *TaggedBlockReader) ReadBool(index uint64) (bool, error) {
	if err := t.Data.ReadTag(index, TagByte1); err != nil {
		return false, err
	}
	return t.Data.ReadBool()
}

// ReadTaggedByte reads a tagged uint8.
func (t *TaggedBlockReader) ReadTaggedByte(index uint64) (uint8, error) {
	if err := t.Data.ReadTag(index, TagByte1); err != nil {
		return 0, err
	}
	return t.Data.ReadUint8()
}

// ReadInt reads a tagged uint32.
func (t *TaggedBlockReader) ReadInt(index uint64) (uint32, error) {
	if err := t.Data.ReadTag(index, TagByte4); err != nil {
		return 0, err
	}
	return t.Data.ReadUint32()
}

// ReadIDOptional reads a tagged CrdtID if present at index within the current region.
func (t *TaggedBlockReader) ReadIDOptional(index uint64) (*CrdtID, error) {
	if t.BytesRemainingInCurrentRegion() <= 0 || !t.Data.CheckTag(index, TagID) {
		return nil, nil
	}
	v, err := t.ReadID(index)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ReadByteOptional reads a tagged uint8 if present at index within the current region.
func (t *TaggedBlockReader) ReadByteOptional(index uint64) (*uint8, error) {
	if t.BytesRemainingInCurrentRegion() <= 0 || !t.Data.CheckTag(index, TagByte1) {
		return nil, nil
	}
	v, err := t.ReadTaggedByte(index)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ReadIntOptional reads a tagged uint32 if present at index within the current region.
func (t *TaggedBlockReader) ReadIntOptional(index uint64) (*uint32, error) {
	if t.BytesRemainingInCurrentRegion() <= 0 || !t.Data.CheckTag(index, TagByte4) {
		return nil, nil
	}
	v, err := t.ReadInt(index)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ReadFloat reads a tagged float32.
func (t *TaggedBlockReader) ReadFloat(index uint64) (float32, error) {
	if err := t.Data.ReadTag(index, TagByte4); err != nil {
		return 0, err
	}
	return t.Data.ReadFloat32()
}

// ReadDouble reads a tagged float64.
func (t *TaggedBlockReader) ReadDouble(index uint64) (float64, error) {
	if err := t.Data.ReadTag(index, TagByte8); err != nil {
		return 0, err
	}
	return t.Data.ReadFloat64()
}

// ReadColorOptional reads a packed BGRA uint32 into an RGBA value if present within the current region.
func (t *TaggedBlockReader) ReadColorOptional(index uint64) (*RGBA, error) {
	if t.BytesRemainingInCurrentRegion() <= 0 || !t.Data.CheckTag(index, TagByte4) {
		return nil, nil
	}
	packed, err := t.ReadInt(index)
	if err != nil {
		return nil, err
	}
	return &RGBA{
		R: uint8((packed >> 16) & 0xFF),
		G: uint8((packed >> 8) & 0xFF),
		B: uint8(packed & 0xFF),
		A: uint8((packed >> 24) & 0xFF),
	}, nil
}

// BeginBlock reads a top-level block header; returns (nil, nil) at clean EOF.
func (t *TaggedBlockReader) BeginBlock() (*MainBlockInfo, error) {
	if t.CurrentBlock != nil {
		return nil, fmt.Errorf("%w: already inside a block", ErrUnexpectedBlock)
	}
	blockLen, err := t.Data.ReadUint32()
	if errors.Is(err, io.EOF) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	unknown, err := t.Data.ReadUint8()
	if err != nil {
		return nil, err
	}
	minVer, err := t.Data.ReadUint8()
	if err != nil {
		return nil, err
	}
	curVer, err := t.Data.ReadUint8()
	if err != nil {
		return nil, err
	}
	blockType, err := t.Data.ReadUint8()
	if err != nil {
		return nil, err
	}
	if unknown != 0 || minVer > curVer {
		return nil, fmt.Errorf("rmscene: invalid block header (unknown=%d, min=%d, cur=%d, type=0x%02X)",
			unknown, minVer, curVer, blockType)
	}
	off, err := t.Data.Tell()
	if err != nil {
		return nil, err
	}
	info := &MainBlockInfo{
		Offset:         off,
		Size:           int64(blockLen),
		BlockType:      blockType,
		MinVersion:     minVer,
		CurrentVersion: curVer,
	}
	t.CurrentBlock = info
	return info, nil
}

// EndBlock finishes the current top-level block, capturing any unread trailing bytes.
func (t *TaggedBlockReader) EndBlock() error {
	if t.CurrentBlock == nil {
		return nil
	}
	info := t.CurrentBlock
	t.CurrentBlock = nil
	extra, err := t.finishRegion(info.Offset, info.Size)
	if err != nil {
		return err
	}
	info.ExtraData = extra
	return nil
}

// BytesRemainingInBlock returns the number of unread bytes in the active top-level block.
func (t *TaggedBlockReader) BytesRemainingInBlock() int64 {
	if t.CurrentBlock == nil {
		return 0
	}
	pos, err := t.Data.Tell()
	if err != nil {
		return 0
	}
	return t.CurrentBlock.Offset + t.CurrentBlock.Size - pos
}

// BytesRemainingInCurrentRegion returns the number of unread bytes in the
// innermost active subblock, or in the active top-level block if no subblock is open.
func (t *TaggedBlockReader) BytesRemainingInCurrentRegion() int64 {
	if n := len(t.subblockStack); n > 0 {
		sb := t.subblockStack[n-1]
		pos, err := t.Data.Tell()
		if err != nil {
			return 0
		}
		return sb.Offset + sb.Size - pos
	}
	return t.BytesRemainingInBlock()
}

// HasSubblock checks whether a length-prefixed subblock with index is next
// within the current block or subblock boundary.
func (t *TaggedBlockReader) HasSubblock(index uint64) bool {
	if (t.CurrentBlock != nil || len(t.subblockStack) > 0) && t.BytesRemainingInCurrentRegion() <= 0 {
		return false
	}
	return t.Data.CheckTag(index, TagLength4)
}

// ReadSubblock executes fn inside a length-prefixed subblock and advances past any extra bytes.
func (t *TaggedBlockReader) ReadSubblock(index uint64, fn func(*SubBlockInfo) error) (*SubBlockInfo, error) {
	if err := t.Data.ReadTag(index, TagLength4); err != nil {
		return nil, err
	}
	length, err := t.Data.ReadUint32()
	if err != nil {
		return nil, err
	}
	off, err := t.Data.Tell()
	if err != nil {
		return nil, err
	}
	sb := &SubBlockInfo{Offset: off, Size: int64(length)}
	t.subblockStack = append(t.subblockStack, sb)
	defer func() {
		t.subblockStack = t.subblockStack[:len(t.subblockStack)-1]
	}()
	if err := fn(sb); err != nil {
		return sb, err
	}
	extra, err := t.finishRegion(sb.Offset, sb.Size)
	if err != nil {
		return sb, err
	}
	sb.ExtraData = extra
	return sb, nil
}

func (t *TaggedBlockReader) finishRegion(offset, size int64) ([]byte, error) {
	pos, err := t.Data.Tell()
	if err != nil {
		return nil, err
	}
	end := offset + size
	if pos > end {
		return nil, fmt.Errorf("%w: started at %d, size %d, read to %d", ErrBlockOverflow, offset, size, pos)
	}
	if pos < end {
		return t.Data.ReadBytes(int(end - pos))
	}
	return nil, nil
}

// ReadLwwBool reads a Last-Write-Wins bool subblock.
func (t *TaggedBlockReader) ReadLwwBool(index uint64) (LwwValue[bool], error) {
	var out LwwValue[bool]
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		ts, err := t.ReadID(1)
		if err != nil {
			return err
		}
		v, err := t.ReadBool(2)
		if err != nil {
			return err
		}
		out = LwwValue[bool]{Timestamp: ts, Value: v}
		return nil
	})
	return out, err
}

// ReadLwwByte reads a Last-Write-Wins byte subblock.
func (t *TaggedBlockReader) ReadLwwByte(index uint64) (LwwValue[uint8], error) {
	var out LwwValue[uint8]
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		ts, err := t.ReadID(1)
		if err != nil {
			return err
		}
		v, err := t.ReadTaggedByte(2)
		if err != nil {
			return err
		}
		out = LwwValue[uint8]{Timestamp: ts, Value: v}
		return nil
	})
	return out, err
}

// ReadLwwFloat reads a Last-Write-Wins float32 subblock.
func (t *TaggedBlockReader) ReadLwwFloat(index uint64) (LwwValue[float32], error) {
	var out LwwValue[float32]
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		ts, err := t.ReadID(1)
		if err != nil {
			return err
		}
		v, err := t.ReadFloat(2)
		if err != nil {
			return err
		}
		out = LwwValue[float32]{Timestamp: ts, Value: v}
		return nil
	})
	return out, err
}

// ReadLwwID reads a Last-Write-Wins CrdtID subblock.
func (t *TaggedBlockReader) ReadLwwID(index uint64) (LwwValue[CrdtID], error) {
	var out LwwValue[CrdtID]
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		ts, err := t.ReadID(1)
		if err != nil {
			return err
		}
		v, err := t.ReadID(2)
		if err != nil {
			return err
		}
		out = LwwValue[CrdtID]{Timestamp: ts, Value: v}
		return nil
	})
	return out, err
}

// ReadLwwString reads a Last-Write-Wins string subblock.
func (t *TaggedBlockReader) ReadLwwString(index uint64) (LwwValue[string], error) {
	var out LwwValue[string]
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		ts, err := t.ReadID(1)
		if err != nil {
			return err
		}
		v, err := t.ReadString(2)
		if err != nil {
			return err
		}
		out = LwwValue[string]{Timestamp: ts, Value: v}
		return nil
	})
	return out, err
}

// ReadString reads a length-prefixed UTF-8 string subblock.
func (t *TaggedBlockReader) ReadString(index uint64) (string, error) {
	var out string
	_, err := t.ReadSubblock(index, func(sb *SubBlockInfo) error {
		strLen, err := t.Data.ReadVaruint()
		if err != nil {
			return err
		}
		isASCII, err := t.Data.ReadBool()
		if err != nil {
			return err
		}
		if !isASCII {
			return fmt.Errorf("rmscene: expected is_ascii=1 in string block")
		}
		if int64(strLen)+2 > sb.Size {
			return fmt.Errorf("rmscene: string length %d exceeds subblock size %d", strLen, sb.Size)
		}
		b, err := t.Data.ReadBytes(int(strLen))
		if err != nil {
			return err
		}
		out = string(b)
		return nil
	})
	return out, err
}

// ReadStringWithFormat reads a string subblock that may carry an optional uint32 format code.
func (t *TaggedBlockReader) ReadStringWithFormat(index uint64) (string, *int, error) {
	var text string
	var fmtCode *int
	_, err := t.ReadSubblock(index, func(sb *SubBlockInfo) error {
		strLen, err := t.Data.ReadVaruint()
		if err != nil {
			return err
		}
		isASCII, err := t.Data.ReadBool()
		if err != nil {
			return err
		}
		if !isASCII {
			return fmt.Errorf("rmscene: expected is_ascii=1 in formatted string block")
		}
		if int64(strLen)+2 > sb.Size {
			return fmt.Errorf("rmscene: string length %d exceeds subblock size %d", strLen, sb.Size)
		}
		b, err := t.Data.ReadBytes(int(strLen))
		if err != nil {
			return err
		}
		text = string(b)
		pos, err := t.Data.Tell()
		if err != nil {
			return err
		}
		if pos < sb.Offset+sb.Size && t.Data.CheckTag(2, TagByte4) {
			code, err := t.ReadInt(2)
			if err != nil {
				return err
			}
			c := int(code)
			fmtCode = &c
		}
		return nil
	})
	return text, fmtCode, err
}

// ReadIntPair reads a subblock containing two little-endian uint32 values.
func (t *TaggedBlockReader) ReadIntPair(index uint64) ([2]uint32, error) {
	var pair [2]uint32
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		a, err := t.Data.ReadUint32()
		if err != nil {
			return err
		}
		b, err := t.Data.ReadUint32()
		if err != nil {
			return err
		}
		pair = [2]uint32{a, b}
		return nil
	})
	return pair, err
}

// ReadDoublePair reads a subblock containing two little-endian float64 values.
func (t *TaggedBlockReader) ReadDoublePair(index uint64) ([2]float64, error) {
	var pair [2]float64
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		a, err := t.Data.ReadFloat64()
		if err != nil {
			return err
		}
		b, err := t.Data.ReadFloat64()
		if err != nil {
			return err
		}
		pair = [2]float64{a, b}
		return nil
	})
	return pair, err
}

// ReadLwwDoublePair reads a Last-Write-Wins subblock containing a pair of float64 values.
func (t *TaggedBlockReader) ReadLwwDoublePair(index uint64) (LwwValue[[2]float64], error) {
	var out LwwValue[[2]float64]
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		ts, err := t.ReadID(1)
		if err != nil {
			return err
		}
		pair, err := t.ReadDoublePair(2)
		if err != nil {
			return err
		}
		out = LwwValue[[2]float64]{Timestamp: ts, Value: pair}
		return nil
	})
	return out, err
}

// ReadLwwDoubleRect reads a Last-Write-Wins subblock containing four float64 values (x, y, w, h).
func (t *TaggedBlockReader) ReadLwwDoubleRect(index uint64) (LwwValue[Rectangle], error) {
	var out LwwValue[Rectangle]
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		ts, err := t.ReadID(1)
		if err != nil {
			return err
		}
		var rect Rectangle
		_, err = t.ReadSubblock(2, func(*SubBlockInfo) error {
			var err error
			if rect.X, err = t.Data.ReadFloat64(); err != nil {
				return err
			}
			if rect.Y, err = t.Data.ReadFloat64(); err != nil {
				return err
			}
			if rect.W, err = t.Data.ReadFloat64(); err != nil {
				return err
			}
			rect.H, err = t.Data.ReadFloat64()
			return err
		})
		if err != nil {
			return err
		}
		out = LwwValue[Rectangle]{Timestamp: ts, Value: rect}
		return nil
	})
	return out, err
}

// ReadLwwSubblockByte reads a Last-Write-Wins uint8 where the value is wrapped in subblock 2.
func (t *TaggedBlockReader) ReadLwwSubblockByte(index uint64) (LwwValue[uint8], error) {
	var out LwwValue[uint8]
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		ts, err := t.ReadID(1)
		if err != nil {
			return err
		}
		var v uint8
		_, err = t.ReadSubblock(2, func(*SubBlockInfo) error {
			var err error
			v, err = t.Data.ReadUint8()
			return err
		})
		if err != nil {
			return err
		}
		out = LwwValue[uint8]{Timestamp: ts, Value: v}
		return nil
	})
	return out, err
}

// ReadBytes reads an opaque length-prefixed subblock as raw bytes.
func (t *TaggedBlockReader) ReadBytes(index uint64) ([]byte, error) {
	var out []byte
	_, err := t.ReadSubblock(index, func(sb *SubBlockInfo) error {
		b, err := t.Data.ReadBytes(int(sb.Size))
		if err != nil {
			return err
		}
		out = b
		return nil
	})
	return out, err
}

// ReadLwwBytes reads a Last-Write-Wins opaque bytes subblock.
func (t *TaggedBlockReader) ReadLwwBytes(index uint64) (LwwValue[[]byte], error) {
	var out LwwValue[[]byte]
	_, err := t.ReadSubblock(index, func(*SubBlockInfo) error {
		ts, err := t.ReadID(1)
		if err != nil {
			return err
		}
		v, err := t.ReadBytes(2)
		if err != nil {
			return err
		}
		out = LwwValue[[]byte]{Timestamp: ts, Value: v}
		return nil
	})
	return out, err
}
