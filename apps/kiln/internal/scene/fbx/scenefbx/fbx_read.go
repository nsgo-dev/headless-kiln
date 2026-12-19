package scenefbx

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// fbxMaxDepth bounds how deeply records may nest, so a crafted file cannot exhaust the stack; real files nest under ten deep.
const fbxMaxDepth = 64

// fbxMaxArray bounds the decoded size of one array property, so a few compressed bytes cannot claim gigabytes.
const fbxMaxArray = 1 << 30

// errFBXASCII is returned for an ASCII FBX file, which the reader does not parse.
var ErrFBXASCII = errors.New("scene: ASCII FBX is not supported; export the file as binary FBX (7.x), as Blender, Maya, 3ds Max and Mixamo do by default")

// decodeFBXBinary parses a binary FBX 7.x file into its top-level records and returns them with the file's version. Records nest inside the byte range their header gives; every length is checked against the data, so a truncated or corrupt file returns an error.
func DecodeFBXBinary(data []byte) ([]*FbxNode, uint32, error) {
	roots, version, _, err := DecodeFBXRecords(data)
	return roots, version, err
}

// decodeFBXRecords is decodeFBXBinary that also returns the offset after the null record ending the top level, where the footer starts.
func DecodeFBXRecords(data []byte) ([]*FbxNode, uint32, int, error) {
	if !bytes.HasPrefix(data, FbxHeadMagic) {
		if isASCIIFBX(data) {
			return nil, 0, 0, ErrFBXASCII
		}
		return nil, 0, 0, errors.New("scene: not a binary FBX file: no Kaydara FBX Binary header")
	}
	if len(data) < len(FbxHeadMagic)+4 {
		return nil, 0, 0, errors.New("scene: FBX file ends inside its header")
	}
	version := binary.LittleEndian.Uint32(data[len(FbxHeadMagic):])
	if version < 7000 || version >= 8000 {
		return nil, version, 0, fmt.Errorf("scene: FBX version %d is not supported; the reader reads 7.x files", version)
	}
	d := &fbxDecoder{data: data, wide: version >= fbxWideVersion}
	var roots []*FbxNode
	pos := len(FbxHeadMagic) + 4
	for pos < len(data) {
		if d.isNull(pos, len(data)) {
			pos = min(pos+d.headerLen(), len(data))
			break
		}
		n, next, err := d.Node(pos, len(data), 0)
		if err != nil {
			return nil, version, 0, err
		}
		roots = append(roots, n)
		pos = next
	}
	return roots, version, pos, nil
}

// isASCIIFBX reports whether data looks like an ASCII FBX file: a comment or a FBXHeaderExtension record near its start.
func isASCIIFBX(data []byte) bool {
	head := data[:min(len(data), 1024)]
	return bytes.HasPrefix(bytes.TrimLeft(head, " \t\r\n\ufeff"), []byte("; FBX")) || bytes.Contains(head, []byte("FBXHeaderExtension:"))
}

type fbxDecoder struct {
	data []byte
	wide bool
}

func (d *fbxDecoder) headerLen() int {
	if d.wide {
		return 25
	}
	return 13
}

// isNull reports whether a null record, which ends a list of records, starts at pos.
func (d *fbxDecoder) isNull(pos, limit int) bool {
	n := d.headerLen()
	if limit-pos < n {
		return limit-pos > 0 && allZero(d.data[pos:limit])
	}
	return allZero(d.data[pos : pos+n])
}

func allZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}

func (d *fbxDecoder) Field(pos int) uint64 {
	if d.wide {
		return binary.LittleEndian.Uint64(d.data[pos:])
	}
	return uint64(binary.LittleEndian.Uint32(d.data[pos:]))
}

// node reads the record at pos, which must end by limit, and returns it with the offset after it.
func (d *fbxDecoder) Node(pos, limit, depth int) (*FbxNode, int, error) {
	if depth > fbxMaxDepth {
		return nil, 0, fmt.Errorf("scene: FBX records nest deeper than %d at byte %d", fbxMaxDepth, pos)
	}
	hl := d.headerLen()
	if limit-pos < hl {
		return nil, 0, fmt.Errorf("scene: FBX file ends inside a record header at byte %d", pos)
	}
	w := 4
	if d.wide {
		w = 8
	}
	end, nprops, plen := d.Field(pos), d.Field(pos+w), d.Field(pos+2*w)
	nameLen := int(d.data[pos+3*w])
	start := pos
	pos += hl
	if end > uint64(limit) || end < uint64(pos+nameLen) {
		return nil, 0, fmt.Errorf("scene: FBX record at byte %d ends at %d, outside its parent (%d)", start, end, limit)
	}
	stop := int(end)
	n := &FbxNode{Name: string(d.data[pos : pos+nameLen])}
	pos += nameLen
	if plen > uint64(stop-pos) || nprops > plen {
		return nil, 0, fmt.Errorf("scene: FBX record %s at byte %d: %d properties in %d bytes do not fit", n.Name, start, nprops, plen)
	}
	propEnd := pos + int(plen)
	n.Props = make([]any, 0, nprops)
	for range nprops {
		p, next, err := d.prop(pos, propEnd)
		if err != nil {
			return nil, 0, fmt.Errorf("scene: FBX record %s at byte %d: %w", n.Name, start, err)
		}
		n.Props = append(n.Props, p)
		pos = next
	}
	if pos != propEnd {
		return nil, 0, fmt.Errorf("scene: FBX record %s at byte %d: properties take %d bytes, header says %d", n.Name, start, pos-(propEnd-int(plen)), plen)
	}
	for pos < stop {
		if d.isNull(pos, stop) {
			break
		}
		c, next, err := d.Node(pos, stop, depth+1)
		if err != nil {
			return nil, 0, err
		}
		n.Children = append(n.Children, c)
		pos = next
	}
	return n, stop, nil
}

// prop reads the property at pos, which must end by limit.
func (d *fbxDecoder) prop(pos, limit int) (any, int, error) {
	le := binary.LittleEndian
	if pos >= limit {
		return nil, 0, errors.New("property list ends early")
	}
	code := d.data[pos]
	pos++
	take := func(n int) ([]byte, error) {
		if n < 0 || limit-pos < n {
			return nil, fmt.Errorf("property %q needs %d bytes, %d are left", code, n, limit-pos)
		}
		b := d.data[pos : pos+n]
		pos += n
		return b, nil
	}
	var (
		b   []byte
		err error
	)
	switch code {
	case 'C', 'B':
		if b, err = take(1); err != nil {
			return nil, 0, err
		}
		return b[0] != 0, pos, nil
	case 'Y':
		if b, err = take(2); err != nil {
			return nil, 0, err
		}
		return int16(le.Uint16(b)), pos, nil
	case 'I':
		if b, err = take(4); err != nil {
			return nil, 0, err
		}
		return int32(le.Uint32(b)), pos, nil
	case 'L':
		if b, err = take(8); err != nil {
			return nil, 0, err
		}
		return int64(le.Uint64(b)), pos, nil
	case 'F':
		if b, err = take(4); err != nil {
			return nil, 0, err
		}
		return math.Float32frombits(le.Uint32(b)), pos, nil
	case 'D':
		if b, err = take(8); err != nil {
			return nil, 0, err
		}
		return math.Float64frombits(le.Uint64(b)), pos, nil
	case 'S', 'R':
		if b, err = take(4); err != nil {
			return nil, 0, err
		}
		n := le.Uint32(b)
		if uint64(n) > uint64(limit-pos) {
			return nil, 0, fmt.Errorf("property %q of %d bytes runs past its record", code, n)
		}
		b, _ = take(int(n))
		if code == 'S' {
			return string(b), pos, nil
		}
		return bytes.Clone(b), pos, nil
	case 'b', 'c', 'i', 'l', 'f', 'd':
		if b, err = take(12); err != nil {
			return nil, 0, err
		}
		count, enc, clen := le.Uint32(b), le.Uint32(b[4:]), le.Uint32(b[8:])
		size := map[byte]uint64{'b': 1, 'c': 1, 'i': 4, 'l': 8, 'f': 4, 'd': 8}[code]
		total := uint64(count) * size
		if total > fbxMaxArray {
			return nil, 0, fmt.Errorf("array %q of %d elements is too large", code, count)
		}
		if uint64(clen) > uint64(limit-pos) {
			return nil, 0, fmt.Errorf("array %q of %d bytes runs past its record", code, clen)
		}
		raw, _ := take(int(clen))
		switch enc {
		case 0:
			if uint64(len(raw)) != total {
				return nil, 0, fmt.Errorf("array %q holds %d bytes for %d elements", code, len(raw), count)
			}
		case 1:
			zr, zerr := zlib.NewReader(bytes.NewReader(raw))
			if zerr != nil {
				return nil, 0, fmt.Errorf("array %q: %w", code, zerr)
			}
			// Read no more than the array claims, so a short stream of zeros cannot allocate what its header says.
			out, zerr := io.ReadAll(io.LimitReader(zr, int64(total)))
			if zerr != nil || uint64(len(out)) != total {
				return nil, 0, fmt.Errorf("array %q: %d of %d bytes decompress: %v", code, len(out), total, zerr)
			}
			raw = out
		default:
			return nil, 0, fmt.Errorf("array %q has unknown encoding %d", code, enc)
		}
		return decodeFBXArray(code, int(count), raw), pos, nil
	}
	return nil, 0, fmt.Errorf("unknown property type %q at byte %d", code, pos-1)
}

func decodeFBXArray(code byte, n int, raw []byte) any {
	le := binary.LittleEndian
	switch code {
	case 'b', 'c':
		out := make([]bool, n)
		for i := range out {
			out[i] = raw[i] != 0
		}
		return out
	case 'i':
		out := make([]int32, n)
		for i := range out {
			out[i] = int32(le.Uint32(raw[4*i:]))
		}
		return out
	case 'l':
		out := make([]int64, n)
		for i := range out {
			out[i] = int64(le.Uint64(raw[8*i:]))
		}
		return out
	case 'f':
		out := make([]float32, n)
		for i := range out {
			out[i] = math.Float32frombits(le.Uint32(raw[4*i:]))
		}
		return out
	default:
		out := make([]float64, n)
		for i := range out {
			out[i] = math.Float64frombits(le.Uint64(raw[8*i:]))
		}
		return out
	}
}
