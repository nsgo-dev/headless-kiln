package alembic

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Read parses an Ogawa archive: the object hierarchy with its metadata, the property headers and every sample's bytes. It follows the same AbcCoreOgawa sources as the writer (ReadUtil.cpp, ArImpl.cpp, OrData.cpp, CprData.cpp), reads the archives Alembic's own library writes as well as those Encode writes, and rejects what it does not understand with an error: a malformed or hostile file never panics, loops or reads past its end.
func Read(data []byte) (*ArchiveInfo, error) {
	// Each group of a well-formed archive is read once and its child offsets take 8 bytes of the file each, so more children than the file has room for means groups that overlap or loop.
	r := &reader{data: data, budget: uint64(len(data)) / 8}
	if len(data) < 16 || string(data[:5]) != "Ogawa" {
		return nil, errors.New("alembic: not an Ogawa file")
	}
	if data[5] != 0xff {
		return nil, errors.New("alembic: the archive was not frozen")
	}
	if v := uint16(data[6])<<8 | uint16(data[7]); v != 1 {
		return nil, fmt.Errorf("alembic: Ogawa version %d", v)
	}
	root, err := r.group(binary.LittleEndian.Uint64(data[8:]))
	if err != nil {
		return nil, err
	}
	if len(root) < 6 {
		return nil, fmt.Errorf("alembic: the root group has %d children", len(root))
	}
	a := &ArchiveInfo{}
	if b, err := r.block(root[0]); err != nil || len(b) != 4 {
		return nil, fmt.Errorf("alembic: bad file version: %v", err)
	}
	if b, err := r.block(root[1]); err != nil || len(b) != 4 {
		return nil, fmt.Errorf("alembic: bad library version: %v", err)
	} else {
		a.LibraryVersion = int32(binary.LittleEndian.Uint32(b))
	}
	b, err := r.block(root[3])
	if err != nil {
		return nil, err
	}
	a.Meta = parseMeta(string(b))
	if b, err = r.block(root[4]); err != nil {
		return nil, err
	}
	for len(b) > 0 {
		if len(b) < 16 {
			return nil, errors.New("alembic: truncated time sampling")
		}
		ts := TimeSampling{MaxSamples: binary.LittleEndian.Uint32(b), TimePerCycle: math.Float64frombits(binary.LittleEndian.Uint64(b[4:]))}
		n64 := uint64(binary.LittleEndian.Uint32(b[12:]))
		b = b[16:]
		if uint64(len(b))/8 < n64 {
			return nil, errors.New("alembic: truncated time sampling")
		}
		n := int(n64)
		for i := range n {
			ts.Times = append(ts.Times, math.Float64frombits(binary.LittleEndian.Uint64(b[8*i:])))
		}
		b = b[8*n:]
		a.TimeSamplings = append(a.TimeSamplings, ts)
	}
	if b, err = r.block(root[5]); err != nil {
		return nil, err
	}
	r.meta = []string{""}
	for len(b) > 0 {
		n := int(b[0])
		if len(b) < 1+n {
			return nil, errors.New("alembic: truncated metadata table")
		}
		r.meta = append(r.meta, string(b[1:1+n]))
		b = b[1+n:]
	}
	if a.Top, err = r.object(root[2], "ABC", a.Meta, 0); err != nil {
		return nil, err
	}
	return a, nil
}

// ArchiveInfo is an archive Read parsed.
type ArchiveInfo struct {
	LibraryVersion int32
	Meta           map[string]string
	TimeSamplings  []TimeSampling
	Top            *Object
}

// TimeSampling is a stored time sampling: its time per cycle, its stored times and the most samples a property on it holds.
type TimeSampling struct {
	TimePerCycle float64
	Times        []float64
	MaxSamples   uint32
}

// Object is a read object.
type Object struct {
	Name     string
	Meta     map[string]string
	Props    []*Property
	Children []*Object
}

// Child returns the child object named name, or nil.
func (o *Object) Child(name string) *Object {
	for _, c := range o.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Find follows a slash-separated path of child names.
func (o *Object) Find(path string) *Object {
	for _, n := range strings.Split(path, "/") {
		if o = o.Child(n); o == nil {
			return nil
		}
	}
	return o
}

// Prop returns the top-level property named name, or nil.
func (o *Object) Prop(name string) *Property { return findProp(o.Props, name) }

// Property is a read property: a compound with its children, or a scalar or array property with its samples.
type Property struct {
	Name         string
	Meta         map[string]string
	Compound     bool
	Array        bool
	Pod          uint8
	Extent       int
	TimeSampling uint32
	NumSamples   int
	// FirstChanged and LastChanged are the first and last sample indices that differ from the one before; both 0 for a constant property.
	FirstChanged, LastChanged int
	Props                     []*Property

	r        *reader
	children []uint64
}

// Prop returns the child property named name, or nil.
func (p *Property) Prop(name string) *Property { return findProp(p.Props, name) }

func findProp(ps []*Property, name string) *Property {
	for _, p := range ps {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// Constant reports whether every sample equals the first.
func (p *Property) Constant() bool { return p.FirstChanged == 0 && p.LastChanged == 0 }

// Sample returns sample i's bytes, as AprImpl and SprImpl find them: an index before the first change reads sample 0, one after the last change the last written sample, and one between them its own.
func (p *Property) Sample(i int) ([]byte, error) {
	if p.Compound {
		return nil, fmt.Errorf("alembic: %s is a compound", p.Name)
	}
	if i < 0 || i >= p.NumSamples {
		return nil, fmt.Errorf("alembic: %s has no sample %d of %d", p.Name, i, p.NumSamples)
	}
	k := 0
	switch {
	case p.Constant() || i < p.FirstChanged:
	case i > p.LastChanged:
		k = p.LastChanged - p.FirstChanged + 1
	default:
		k = i - p.FirstChanged + 1
	}
	if p.Array {
		k *= 2
	}
	if k >= len(p.children) {
		return nil, fmt.Errorf("alembic: %s stores no sample %d", p.Name, i)
	}
	b, err := p.r.block(p.children[k])
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, nil
	}
	if len(b) < 16 {
		return nil, fmt.Errorf("alembic: %s sample %d is shorter than its key", p.Name, i)
	}
	return b[16:], nil
}

// Float32s decodes sample i as little-endian float32 values.
func (p *Property) Float32s(i int) ([]float32, error) {
	b, err := p.Sample(i)
	if err != nil {
		return nil, err
	}
	out := make([]float32, len(b)/4)
	for k := range out {
		out[k] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*k:]))
	}
	return out, nil
}

// Float64s decodes sample i as little-endian float64 values.
func (p *Property) Float64s(i int) ([]float64, error) {
	b, err := p.Sample(i)
	if err != nil {
		return nil, err
	}
	out := make([]float64, len(b)/8)
	for k := range out {
		out[k] = math.Float64frombits(binary.LittleEndian.Uint64(b[8*k:]))
	}
	return out, nil
}

// Int32s decodes sample i as little-endian int32 values.
func (p *Property) Int32s(i int) ([]int32, error) {
	b, err := p.Sample(i)
	if err != nil {
		return nil, err
	}
	out := make([]int32, len(b)/4)
	for k := range out {
		out[k] = int32(binary.LittleEndian.Uint32(b[4*k:]))
	}
	return out, nil
}

type reader struct {
	data []byte
	meta []string
	// budget is how many more group children the file has room for.
	budget uint64
}

// maxDepth bounds how deeply objects and compound properties nest, far past any scene's hierarchy, so a file cannot exhaust the stack.
const maxDepth = 1024

func (r *reader) u64(pos uint64) (uint64, error) {
	if pos > uint64(len(r.data)) || uint64(len(r.data))-pos < 8 {
		return 0, fmt.Errorf("alembic: offset %d is past the end", pos)
	}
	return binary.LittleEndian.Uint64(r.data[pos:]), nil
}

// group reads the child references of the group at ref; 0 is the empty group.
func (r *reader) group(ref uint64) ([]uint64, error) {
	if ref&emptyData != 0 {
		return nil, fmt.Errorf("alembic: %#x is data, not a group", ref)
	}
	if ref == 0 {
		return nil, nil
	}
	n, err := r.u64(ref)
	if err != nil {
		return nil, err
	}
	if n > r.budget {
		return nil, fmt.Errorf("alembic: group at %d claims %d children, more than the file holds", ref, n)
	}
	r.budget -= n
	out := make([]uint64, n)
	for i := range out {
		if out[i], err = r.u64(ref + 8 + 8*uint64(i)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// block reads the data at ref; the bare data flag is empty data.
func (r *reader) block(ref uint64) ([]byte, error) {
	if ref&emptyData == 0 {
		return nil, fmt.Errorf("alembic: %#x is a group, not data", ref)
	}
	pos := ref &^ emptyData
	if pos == 0 {
		return nil, nil
	}
	n, err := r.u64(pos)
	if err != nil {
		return nil, err
	}
	if n > uint64(len(r.data))-pos-8 {
		return nil, fmt.Errorf("alembic: data at %d claims %d bytes", pos, n)
	}
	return r.data[pos+8 : pos+8+n], nil
}

func parseMeta(s string) map[string]string {
	m := map[string]string{}
	if s == "" {
		return m
	}
	for _, kv := range strings.Split(s, ";") {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

// object reads an object group: its properties, its children and, last, their headers followed by four hash words (OwData::writeHeaders).
func (r *reader) object(ref uint64, name string, meta map[string]string, depth int) (*Object, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("alembic: objects nest more than %d deep", maxDepth)
	}
	kids, err := r.group(ref)
	if err != nil {
		return nil, err
	}
	if len(kids) < 2 {
		return nil, fmt.Errorf("alembic: object %s has %d children", name, len(kids))
	}
	o := &Object{Name: name, Meta: meta}
	if o.Props, err = r.compound(kids[0], depth); err != nil {
		return nil, fmt.Errorf("alembic: object %s: %w", name, err)
	}
	h, err := r.block(kids[len(kids)-1])
	if err != nil {
		return nil, err
	}
	if len(h) < 32 {
		return nil, fmt.Errorf("alembic: object %s has no child hashes", name)
	}
	h = h[:len(h)-32]
	pos := 0
	for i := 1; i < len(kids)-1; i++ {
		if pos+4 > len(h) {
			return nil, fmt.Errorf("alembic: object %s has more children than headers", name)
		}
		n64 := uint64(binary.LittleEndian.Uint32(h[pos:]))
		pos += 4
		if n64+1 > uint64(len(h)-pos) {
			return nil, fmt.Errorf("alembic: object %s has a truncated child header", name)
		}
		n := int(n64)
		cname := string(h[pos : pos+n])
		pos += n
		idx := uint32(h[pos])
		pos++
		md, err := r.metaAt(h, &pos, idx, 4)
		if err != nil {
			return nil, err
		}
		c, err := r.object(kids[i], cname, md, depth+1)
		if err != nil {
			return nil, err
		}
		o.Children = append(o.Children, c)
	}
	if pos != len(h) {
		return nil, fmt.Errorf("alembic: object %s has %d bytes of headers left", name, len(h)-pos)
	}
	return o, nil
}

// metaAt resolves metadata index idx, reading the inline metadata at *pos for index 255, its length in sizeBytes bytes.
func (r *reader) metaAt(b []byte, pos *int, idx uint32, sizeBytes int) (map[string]string, error) {
	if idx != 0xff {
		if int(idx) >= len(r.meta) {
			return nil, fmt.Errorf("alembic: metadata index %d of %d", idx, len(r.meta))
		}
		return parseMeta(r.meta[idx]), nil
	}
	n, err := hinted(b, pos, sizeBytes)
	if err != nil {
		return nil, err
	}
	if uint64(n) > uint64(len(b)-*pos) {
		return nil, errors.New("alembic: truncated inline metadata")
	}
	s := string(b[*pos : *pos+int(n)])
	*pos += int(n)
	return parseMeta(s), nil
}

func hinted(b []byte, pos *int, size int) (uint32, error) {
	if *pos+size > len(b) {
		return 0, errors.New("alembic: truncated header")
	}
	var v uint32
	switch size {
	case 1:
		v = uint32(b[*pos])
	case 2:
		v = uint32(binary.LittleEndian.Uint16(b[*pos:]))
	default:
		v = binary.LittleEndian.Uint32(b[*pos:])
	}
	*pos += size
	return v, nil
}

// compound reads a compound property's group: its properties' groups, then their headers (ReadPropertyHeaders).
func (r *reader) compound(ref uint64, depth int) ([]*Property, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("alembic: properties nest more than %d deep", maxDepth)
	}
	kids, err := r.group(ref)
	if err != nil || len(kids) == 0 {
		return nil, err
	}
	h, err := r.block(kids[len(kids)-1])
	if err != nil {
		return nil, err
	}
	var props []*Property
	pos := 0
	for i := 0; pos < len(h); i++ {
		if i >= len(kids)-1 {
			return nil, errors.New("alembic: more property headers than properties")
		}
		info, err := hinted(h, &pos, 4)
		if err != nil {
			return nil, err
		}
		size := []int{1, 2, 4, 4}[(info&0x000c)>>2]
		p := &Property{r: r}
		ptype := info & 0x0003
		if ptype == 0 {
			p.Compound = true
		} else {
			p.Array = ptype != 1
			p.Pod = uint8((info & 0x00f0) >> 4)
			p.Extent = int((info & 0xff000) >> 12)
			n, err := hinted(h, &pos, size)
			if err != nil {
				return nil, err
			}
			p.NumSamples = int(n)
			switch {
			case info&0x0200 != 0:
				f, err := hinted(h, &pos, size)
				if err != nil {
					return nil, err
				}
				l, err := hinted(h, &pos, size)
				if err != nil {
					return nil, err
				}
				p.FirstChanged, p.LastChanged = int(f), int(l)
			case info&0x0800 != 0:
			default:
				p.FirstChanged, p.LastChanged = 1, p.NumSamples-1
			}
			// A property of fewer than two samples cannot change; otherwise the changes must lie among its samples, after the first.
			if p.NumSamples < 2 {
				p.FirstChanged, p.LastChanged = 0, 0
			} else if !p.Constant() && (p.FirstChanged < 1 || p.FirstChanged > p.LastChanged || p.LastChanged >= p.NumSamples) {
				return nil, fmt.Errorf("alembic: a property changes from sample %d to %d of %d", p.FirstChanged, p.LastChanged, p.NumSamples)
			}
			if info&0x0100 != 0 {
				t, err := hinted(h, &pos, size)
				if err != nil {
					return nil, err
				}
				p.TimeSampling = t
			}
		}
		n, err := hinted(h, &pos, size)
		if err != nil {
			return nil, err
		}
		if uint64(n) > uint64(len(h)-pos) {
			return nil, errors.New("alembic: truncated property name")
		}
		p.Name = string(h[pos : pos+int(n)])
		pos += int(n)
		mdi := (info & 0xff00000) >> 20
		if p.Meta, err = r.metaAt(h, &pos, mdi, size); err != nil {
			return nil, err
		}
		if p.Compound {
			if p.Props, err = r.compound(kids[i], depth+1); err != nil {
				return nil, err
			}
		} else if p.children, err = r.group(kids[i]); err != nil {
			return nil, err
		}
		props = append(props, p)
	}
	if len(props) != len(kids)-1 {
		return nil, fmt.Errorf("alembic: %d property headers for %d properties", len(props), len(kids)-1)
	}
	return props, nil
}
