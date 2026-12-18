package scene

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"math"
)

// fbxNode is one record of an FBX document: a name, typed properties and child records. A property is a bool (C), int16 (Y), int32 (I), int64 (L), float32 (F), float64 (D), string (S), []byte (R) or a []bool, []int32, []int64, []float32 or []float64 array (b, i, l, f, d).
type fbxNode struct {
	name     string
	props    []any
	children []*fbxNode
}

// add appends a child record named name with props and returns it.
func (n *fbxNode) add(name string, props ...any) *fbxNode {
	c := &fbxNode{name: name, props: props}
	n.children = append(n.children, c)
	return c
}

const (
	fbxVersion = 7400
	// fbxKTime is the number of FBX time units in one second for FBX 7.x files.
	fbxKTime = 46186158000
)

// The magic bytes and fixed identifiers of a binary FBX file, as Blender's encoder (io_scene_fbx/encode_bin.py) writes them, so the file carries no time of creation.
var (
	fbxHeadMagic = []byte("Kaydara FBX Binary  \x00\x1a\x00")
	fbxFileID    = []byte{0x28, 0xb3, 0x2a, 0xeb, 0xb6, 0x24, 0xcc, 0xc2, 0xbf, 0xc8, 0xb0, 0x2a, 0xa9, 0x2b, 0xfc, 0xf1}
	fbxTimeID    = "1970-01-01 10:00:00:000"
	fbxFootID    = []byte{0xfa, 0xbc, 0xab, 0x09, 0xd0, 0xc8, 0xd4, 0x66, 0xb1, 0x76, 0xfb, 0x83, 0x1c, 0xf7, 0x26, 0x7e}
	fbxFootMagic = []byte{0xf8, 0x5a, 0x8c, 0x6a, 0xde, 0xf5, 0xd9, 0x7e, 0xec, 0xe9, 0x0c, 0xe3, 0x75, 0x8f, 0x29, 0x0b}
)

// fbxNullRecord is the 13-byte record that ends a list of child records in a 7.4 file; a 7.5 file, whose record headers hold 64-bit fields, ends them with 25 zero bytes.
var fbxNullRecord = make([]byte, 13)

// fbxWideVersion is the first FBX version whose record headers hold 64-bit end offsets and property counts.
const fbxWideVersion = 7500

// fbxAlwaysNull names the records that end with a null record even without children, as the FBX SDK writes them.
var fbxAlwaysNull = map[string]bool{"AnimationStack": true, "AnimationLayer": true}

// encodeFBXBinary writes the top-level records roots as a binary FBX 7.4 file: header, records, null record and footer.
func encodeFBXBinary(roots []*fbxNode) ([]byte, error) {
	return encodeFBXBinaryVersion(roots, fbxVersion)
}

// encodeFBXBinaryVersion is encodeFBXBinary writing version, with 64-bit record headers from 7.5 on; Kiln writes 7.4, and the reader's tests write 7.5.
func encodeFBXBinaryVersion(roots []*fbxNode, version uint32) ([]byte, error) {
	wide := version >= fbxWideVersion
	null := fbxNullRecord
	if wide {
		null = make([]byte, 25)
	}
	var buf bytes.Buffer
	buf.Write(fbxHeadMagic)
	writeU32(&buf, version)
	for i, n := range roots {
		if err := writeFBXNode(&buf, n, i == len(roots)-1, wide); err != nil {
			return nil, err
		}
	}
	buf.Write(null)
	buf.Write(fbxFootID)
	buf.Write(make([]byte, 4))
	pad := ((buf.Len() + 15) &^ 15) - buf.Len()
	if pad == 0 {
		pad = 16
	}
	buf.Write(make([]byte, pad))
	writeU32(&buf, version)
	buf.Write(make([]byte, 120))
	buf.Write(fbxFootMagic)
	return buf.Bytes(), nil
}

func writeU32(buf *bytes.Buffer, v uint32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	buf.Write(b[:])
}

// writeFBXNode writes n and its children; last tells whether n is the last record of its list, which decides, as in the FBX SDK, whether a record without properties or children ends with a null record, and wide whether its header holds 64-bit fields.
func writeFBXNode(buf *bytes.Buffer, n *fbxNode, last, wide bool) error {
	if len(n.name) > 255 {
		return fmt.Errorf("scene: FBX record name %q is too long", n.name)
	}
	start := buf.Len()
	field, null := 4, fbxNullRecord
	if wide {
		field, null = 8, make([]byte, 25)
	}
	buf.Write(make([]byte, 3*field))
	buf.WriteByte(byte(len(n.name)))
	buf.WriteString(n.name)
	propStart := buf.Len()
	for _, p := range n.props {
		if err := writeFBXProp(buf, p); err != nil {
			return fmt.Errorf("scene: FBX record %s: %w", n.name, err)
		}
	}
	propLen := buf.Len() - propStart
	for i, c := range n.children {
		if err := writeFBXNode(buf, c, i == len(n.children)-1, wide); err != nil {
			return err
		}
	}
	if len(n.children) > 0 || (len(n.props) == 0 && !last) || fbxAlwaysNull[n.name] {
		buf.Write(null)
	}
	b := buf.Bytes()
	if wide {
		binary.LittleEndian.PutUint64(b[start:], uint64(buf.Len()))
		binary.LittleEndian.PutUint64(b[start+8:], uint64(len(n.props)))
		binary.LittleEndian.PutUint64(b[start+16:], uint64(propLen))
		return nil
	}
	if buf.Len() > math.MaxUint32 {
		return fmt.Errorf("scene: FBX file exceeds 4 GiB, which a 7.4 file cannot address")
	}
	binary.LittleEndian.PutUint32(b[start:], uint32(buf.Len()))
	binary.LittleEndian.PutUint32(b[start+4:], uint32(len(n.props)))
	binary.LittleEndian.PutUint32(b[start+8:], uint32(propLen))
	return nil
}

func writeFBXProp(buf *bytes.Buffer, p any) error {
	le := binary.LittleEndian
	switch v := p.(type) {
	case bool:
		buf.WriteByte('C')
		if v {
			buf.WriteByte(1)
		} else {
			buf.WriteByte(0)
		}
	case int16:
		buf.WriteByte('Y')
		buf.Write(le.AppendUint16(nil, uint16(v)))
	case int32:
		buf.WriteByte('I')
		buf.Write(le.AppendUint32(nil, uint32(v)))
	case int64:
		buf.WriteByte('L')
		buf.Write(le.AppendUint64(nil, uint64(v)))
	case float32:
		buf.WriteByte('F')
		buf.Write(le.AppendUint32(nil, math.Float32bits(v)))
	case float64:
		buf.WriteByte('D')
		buf.Write(le.AppendUint64(nil, math.Float64bits(v)))
	case string:
		buf.WriteByte('S')
		writeU32(buf, uint32(len(v)))
		buf.WriteString(v)
	case []byte:
		buf.WriteByte('R')
		writeU32(buf, uint32(len(v)))
		buf.Write(v)
	case []bool:
		raw := make([]byte, len(v))
		for i, b := range v {
			if b {
				raw[i] = 1
			}
		}
		return writeFBXArray(buf, 'b', len(v), raw)
	case []int32:
		raw := make([]byte, 0, 4*len(v))
		for _, x := range v {
			raw = le.AppendUint32(raw, uint32(x))
		}
		return writeFBXArray(buf, 'i', len(v), raw)
	case []int64:
		raw := make([]byte, 0, 8*len(v))
		for _, x := range v {
			raw = le.AppendUint64(raw, uint64(x))
		}
		return writeFBXArray(buf, 'l', len(v), raw)
	case []float32:
		raw := make([]byte, 0, 4*len(v))
		for _, x := range v {
			raw = le.AppendUint32(raw, math.Float32bits(x))
		}
		return writeFBXArray(buf, 'f', len(v), raw)
	case []float64:
		raw := make([]byte, 0, 8*len(v))
		for _, x := range v {
			raw = le.AppendUint64(raw, math.Float64bits(x))
		}
		return writeFBXArray(buf, 'd', len(v), raw)
	default:
		return fmt.Errorf("unsupported property type %T", p)
	}
	return nil
}

// fbxCompressAbove is the size in bytes over which an array property is zlib-compressed, as Blender and the FBX converter do; the reader's tests change it to write the same arrays both ways.
var fbxCompressAbove = 128

// writeFBXArray writes an array property, zlib-compressed (encoding 1) when its data is over fbxCompressAbove bytes.
func writeFBXArray(buf *bytes.Buffer, code byte, n int, raw []byte) error {
	buf.WriteByte(code)
	writeU32(buf, uint32(n))
	if len(raw) <= fbxCompressAbove {
		writeU32(buf, 0)
		writeU32(buf, uint32(len(raw)))
		buf.Write(raw)
		return nil
	}
	var z bytes.Buffer
	zw, err := zlib.NewWriterLevel(&z, zlib.BestSpeed)
	if err != nil {
		return err
	}
	if _, err := zw.Write(raw); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	writeU32(buf, 1)
	writeU32(buf, uint32(z.Len()))
	buf.Write(z.Bytes())
	return nil
}

// fbxName joins an object's name and class as FBX stores them, "name\x00\x01Class".
func fbxName(name, class string) string {
	return name + "\x00\x01" + class
}

// fbxProps70 builds a Properties70 record.
type fbxProps70 struct{ n *fbxNode }

func newProps70(parent *fbxNode) fbxProps70 { return fbxProps70{parent.add("Properties70")} }

func (p fbxProps70) set(name, typ, label, flags string, values ...any) {
	p.n.add("P", append([]any{name, typ, label, flags}, values...)...)
}

func (p fbxProps70) int(name string, v int32)  { p.set(name, "int", "Integer", "", v) }
func (p fbxProps70) enum(name string, v int32) { p.set(name, "enum", "", "", v) }
func (p fbxProps70) bool(name string, v bool) {
	i := int32(0)
	if v {
		i = 1
	}
	p.set(name, "bool", "", "", i)
}
func (p fbxProps70) double(name string, v float64) { p.set(name, "double", "Number", "", v) }
func (p fbxProps70) number(name string, v float64) { p.set(name, "Number", "", "A", v) }
func (p fbxProps70) str(name, v string)            { p.set(name, "KString", "", "", v) }
func (p fbxProps70) time(name string, v int64)     { p.set(name, "KTime", "Time", "", v) }
func (p fbxProps70) color(name string, c [3]float64) {
	p.set(name, "Color", "", "A", c[0], c[1], c[2])
}
func (p fbxProps70) colorRGB(name string, c [3]float64) {
	p.set(name, "ColorRGB", "Color", "", c[0], c[1], c[2])
}
func (p fbxProps70) vector3(name string, v [3]float64) {
	p.set(name, "Vector3D", "Vector", "", v[0], v[1], v[2])
}
func (p fbxProps70) lcl(name string, v [3]float64) { p.set(name, name, "", "A", v[0], v[1], v[2]) }
