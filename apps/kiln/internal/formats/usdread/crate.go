package usdread

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"path"
	"strings"
)

// Binary USD, the crate format, has no specification beyond OpenUSD's own implementation, pxr/usd/sdf/crateFile.cpp and crateDataTypes.h (Copyright 2016 Pixar, Tomorrow Open Source Technology License 1.0), which this reader and EncodeCrate follow. A crate holds tables of tokens, strings, fields (a name and a value), field sets, paths and specs (a path, its kind and its field set) found through a table of contents, and values stored in 64-bit value reps or at the offset one gives.

// crateMagic begins every crate.
const crateMagic = "PXR-USDC"

// Crate versions, major<<16 | minor<<8 | patch, that changed what the reader reads.
const (
	crate001 = 1      // paths, fields and specs padded
	crate040 = 4 << 8 // compressed tables
	crate050 = 5 << 8 // compressed integer arrays, no array rank
	crate060 = 6 << 8 // compressed floating point arrays
	crate070 = 7 << 8 // 64-bit array sizes
	crate080 = 8 << 8 // layer offsets of payloads
	crateMax = 14<<8 | 255
)

// crateType is the type of a value, the enumerants of crateDataTypes.h.
type crateType uint8

const (
	ctBool              crateType = 1
	ctUChar             crateType = 2
	ctInt               crateType = 3
	ctUInt              crateType = 4
	ctInt64             crateType = 5
	ctUInt64            crateType = 6
	ctHalf              crateType = 7
	ctFloat             crateType = 8
	ctDouble            crateType = 9
	ctString            crateType = 10
	ctToken             crateType = 11
	ctAsset             crateType = 12
	ctMatrix2d          crateType = 13
	ctMatrix3d          crateType = 14
	ctMatrix4d          crateType = 15
	ctQuatd             crateType = 16
	ctQuatf             crateType = 17
	ctQuath             crateType = 18
	ctVec2d             crateType = 19
	ctVec2f             crateType = 20
	ctVec2h             crateType = 21
	ctVec2i             crateType = 22
	ctVec3d             crateType = 23
	ctVec3f             crateType = 24
	ctVec3h             crateType = 25
	ctVec3i             crateType = 26
	ctVec4d             crateType = 27
	ctVec4f             crateType = 28
	ctVec4h             crateType = 29
	ctVec4i             crateType = 30
	ctDictionary        crateType = 31
	ctTokenListOp       crateType = 32
	ctStringListOp      crateType = 33
	ctPathListOp        crateType = 34
	ctReferenceListOp   crateType = 35
	ctIntListOp         crateType = 36
	ctInt64ListOp       crateType = 37
	ctUIntListOp        crateType = 38
	ctUInt64ListOp      crateType = 39
	ctPathVector        crateType = 40
	ctTokenVector       crateType = 41
	ctSpecifier         crateType = 42
	ctPermission        crateType = 43
	ctVariability       crateType = 44
	ctVariantSelections crateType = 45
	ctTimeSamples       crateType = 46
	ctPayload           crateType = 47
	ctDoubleVector      crateType = 48
	ctLayerOffsets      crateType = 49
	ctStringVector      crateType = 50
	ctValueBlock        crateType = 51
	ctValue             crateType = 52
	ctPayloadListOp     crateType = 55
	ctTimeCode          crateType = 56
)

// The bits of a value rep beside its type (bits 48 to 55) and its payload (the low 48).
const (
	repArray      = 1 << 63
	repInlined    = 1 << 62
	repCompressed = 1 << 61
	repArrayEdit  = 1 << 60
	repPayload    = 1<<48 - 1
)

// Kinds of specs, SdfSpecType.
const (
	specAttribute    = 1
	specPrim         = 6
	specPseudoRoot   = 7
	specRelationship = 8
	specVariant      = 10
	specVariantSet   = 11
)

// crateNoIndex ends a field set and stands for no index.
const crateNoIndex = math.MaxUint32

type crateNumbers struct {
	// scalar is the type of one number, size its bytes and width the numbers of an element.
	scalar      crateType
	size, width int
	quat        bool
}

// crateNumeric returns how the numbers of type t are stored, ok false for a type that is not one number or more.
func crateNumeric(t crateType) (n crateNumbers, ok bool) {
	switch t {
	case ctBool, ctUChar:
		return crateNumbers{scalar: t, size: 1, width: 1}, true
	case ctInt, ctUInt, ctFloat:
		return crateNumbers{scalar: t, size: 4, width: 1}, true
	case ctInt64, ctUInt64, ctDouble:
		return crateNumbers{scalar: t, size: 8, width: 1}, true
	case ctHalf:
		return crateNumbers{scalar: t, size: 2, width: 1}, true
	case ctTimeCode:
		return crateNumbers{scalar: ctDouble, size: 8, width: 1}, true
	case ctMatrix2d, ctMatrix3d, ctMatrix4d:
		w := int(t-ctMatrix2d) + 2
		return crateNumbers{scalar: ctDouble, size: 8, width: w * w}, true
	case ctQuatd:
		return crateNumbers{scalar: ctDouble, size: 8, width: 4, quat: true}, true
	case ctQuatf:
		return crateNumbers{scalar: ctFloat, size: 4, width: 4, quat: true}, true
	case ctQuath:
		return crateNumbers{scalar: ctHalf, size: 2, width: 4, quat: true}, true
	}
	if t >= ctVec2d && t <= ctVec4i {
		n = crateNumbers{width: 2 + int(t-ctVec2d)/4}
		switch (t - ctVec2d) % 4 {
		case 0:
			n.scalar, n.size = ctDouble, 8
		case 1:
			n.scalar, n.size = ctFloat, 4
		case 2:
			n.scalar, n.size = ctHalf, 2
		case 3:
			n.scalar, n.size = ctInt, 4
		}
		return n, true
	}
	return crateNumbers{}, false
}

// halfToFloat widens an IEEE 754 half.
func halfToFloat(h uint16) float64 {
	m, e := float64(h&0x3FF), int(h>>10&31)
	var v float64
	switch e {
	case 0:
		v = math.Ldexp(m, -24)
	case 31:
		if v = math.Inf(1); m != 0 {
			return math.NaN()
		}
	default:
		v = math.Ldexp(m+1024, e-25)
	}
	if h&0x8000 != 0 {
		v = -v
	}
	return v
}

func isCrate(data []byte) bool { return bytes.HasPrefix(data, []byte(crateMagic)) }

// Kinds of path nodes.
const (
	nodeNone = iota
	nodeRoot
	nodePrim
	nodeProp
	nodeVariant // {set=variant}, or {set=} for the set itself
	nodeOther   // a relationship target or another path below a property
)

// crateNode is an entry of the path table: the element it adds to the path parent, an index into the table, -1 for the root.
type crateNode struct {
	parent int32
	depth  int16
	kind   uint8
	text   string
}

type crateField struct {
	name string
	rep  uint64
}

type crateSpec struct{ path, fields, kind uint32 }

type crate struct {
	data []byte
	dir  string // the layer's directory, against which asset paths resolve
	name string
	ver  int

	tokens    []string
	strings   []uint32 // indices of tokens
	fields    []crateField
	fieldSets []uint32
	nodes     []crateNode
	specs     []crateSpec

	// values holds what the reps read so far decode to, so that fields sharing a value share its memory; open holds those being read, which a corrupt file can nest in themselves.
	values map[uint64]*Value
	open   map[uint64]bool
	paths  map[uint32]string
	// budget is how many more bytes the tables and values may take in memory. Packed blocks unpack to a thousand times their size and more, and many reps can name one array, so the file's size alone bounds too little.
	budget int
}

// crateBudget is the memory the tables and values of a crate of n bytes may take.
func crateBudget(n int) int { return 1<<29 + 64*n }

// crateValueCost is what a Value counts for beside the numbers it packs.
const crateValueCost = 200

var errCrateBounds = errors.New("the file is truncated or corrupt: a value runs past its end")

func (c *crate) spend(n int) error {
	if n < 0 || n > c.budget {
		return errors.New("the file unpacks to far more than one of its size holds")
	}
	c.budget -= n
	return nil
}

// parseCrate parses a binary layer.
func parseCrate(data []byte, name string) (*Layer, error) {
	c := &crate{data: data, dir: path.Dir(name), name: name, budget: crateBudget(len(data)), values: map[uint64]*Value{}, open: map[uint64]bool{}, paths: map[uint32]string{}}
	l, err := c.parse()
	if err != nil {
		return nil, fmt.Errorf("%s: binary USD: %w", name, err)
	}
	return l, nil
}

func (c *crate) parse() (*Layer, error) {
	const bootSize = 88
	if len(c.data) < bootSize {
		return nil, errCrateBounds
	}
	v := c.data[8:11]
	c.ver = int(v[0])<<16 | int(v[1])<<8 | int(v[2])
	if c.ver == 0 || c.ver > crateMax {
		return nil, fmt.Errorf("version %d.%d.%d of the format is not one kiln reads (0.0.1 to 0.14); save the stage as text with usdcat -o <file>.usda", v[0], v[1], v[2])
	}
	secs := map[string]*crateCursor{}
	toc := &crateCursor{b: c.data}
	toc.seek(binary.LittleEndian.Uint64(c.data[16:]))
	for range toc.count(32) {
		nm := string(bytes.TrimRight(toc.bytes(16), "\x00"))
		start, size := toc.u64(), toc.u64()
		if toc.err != nil {
			return nil, toc.err
		}
		if n := uint64(len(c.data)); start > n || size > n-start {
			return nil, fmt.Errorf("the %s section runs past the end of the file", nm)
		}
		if secs[nm] == nil {
			secs[nm] = &crateCursor{b: c.data[:start+size], pos: int(start)}
		}
	}
	if toc.err != nil {
		return nil, toc.err
	}
	for _, s := range []struct {
		name string
		read func(*crateCursor) error
	}{{"TOKENS", c.readTokens}, {"STRINGS", c.readStrings}, {"FIELDS", c.readFields}, {"FIELDSETS", c.readFieldSets}, {"PATHS", c.readPaths}, {"SPECS", c.readSpecs}} {
		cur := secs[s.name]
		if cur == nil {
			return nil, fmt.Errorf("the file has no %s section", s.name)
		}
		err := s.read(cur)
		if err == nil {
			err = cur.err
		}
		if err != nil {
			return nil, fmt.Errorf("the %s section: %w", s.name, err)
		}
	}
	return c.layer()
}

// crateCursor reads little-endian data. Once a read runs past its end, err is set and every read returns zeros.
type crateCursor struct {
	b   []byte
	pos int
	err error
}

func (r *crateCursor) seek(pos uint64) {
	if pos > uint64(len(r.b)) {
		r.err = errCrateBounds
		return
	}
	r.pos = int(pos)
}

func (r *crateCursor) left() int { return len(r.b) - r.pos }

// bytes returns the next n bytes, nil at an error.
func (r *crateCursor) bytes(n int) []byte {
	if r.err == nil && (n < 0 || n > r.left()) {
		r.err = errCrateBounds
	}
	if r.err != nil {
		return nil
	}
	r.pos += n
	return r.b[r.pos-n : r.pos : r.pos]
}

func (r *crateCursor) u8() uint8 {
	if b := r.bytes(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *crateCursor) u32() uint32 {
	if b := r.bytes(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (r *crateCursor) u64() uint64 {
	if b := r.bytes(8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

// fits checks a count of elements of size bytes each against what is left, returning it, 0 at an error.
func (r *crateCursor) fits(n uint64, size int) int {
	if r.err == nil && n > uint64(r.left()/size) {
		r.err = errCrateBounds
	}
	if r.err != nil {
		return 0
	}
	return int(n)
}

// count reads a 64-bit count of elements that take at least size bytes each.
func (r *crateCursor) count(size int) int { return r.fits(r.u64(), size) }

// block reads a 64-bit size and that many bytes.
func (r *crateCursor) block() []byte { return r.bytes(r.count(1)) }

// packedCount reads a count of elements, each taking size bytes in memory, that are packed too tightly for the file's size to bound it.
func (c *crate) packedCount(r *crateCursor, size int) (int, error) {
	n := r.u64()
	if r.err != nil {
		return 0, r.err
	}
	if n > maxCount {
		return 0, errCrateBounds
	}
	return int(n), c.spend(int(n) * size)
}

// indices reads n packed 32-bit integers after their size.
func (r *crateCursor) indices(n int) ([]uint32, error) {
	b := r.block()
	if r.err != nil {
		return nil, r.err
	}
	var out []uint32
	err := decodeInts(b, n, 4, func() error { out = make([]uint32, n); return nil }, func(i int, v int64) { out[i] = uint32(v) })
	return out, err
}

func (c *crate) readTokens(r *crateCursor) error {
	n := r.u64()
	var text []byte
	if c.ver < crate040 {
		text = r.block()
	} else {
		size := r.u64()
		b := r.block()
		if r.err != nil {
			return r.err
		}
		if size > uint64(len(b))*lz4MaxRatio {
			return errLZ4
		}
		if err := c.spend(int(size)); err != nil {
			return err
		}
		var err error
		if text, err = fastDecompress(b, int(size)); err != nil {
			return err
		}
	}
	if r.err != nil {
		return r.err
	}
	// Every token ends in a zero byte, so there are at most as many as bytes.
	if n > uint64(len(text)) {
		return errCrateBounds
	}
	if err := c.spend(16 * int(n)); err != nil {
		return err
	}
	c.tokens = make([]string, n)
	all := string(text)
	for i := range c.tokens {
		end := strings.IndexByte(all, 0)
		if end < 0 {
			return fmt.Errorf("it holds %d tokens of the %d it counts", i, n)
		}
		c.tokens[i], all = all[:end], all[end+1:]
	}
	return nil
}

func (c *crate) token(i uint32) (string, error) {
	if uint64(i) >= uint64(len(c.tokens)) {
		return "", fmt.Errorf("token %d of %d", i, len(c.tokens))
	}
	return c.tokens[i], nil
}

func (c *crate) str(i uint32) (string, error) {
	if uint64(i) >= uint64(len(c.strings)) {
		return "", fmt.Errorf("string %d of %d", i, len(c.strings))
	}
	return c.token(c.strings[i])
}

func (c *crate) readStrings(r *crateCursor) error {
	c.strings = make([]uint32, r.count(4))
	for i := range c.strings {
		c.strings[i] = r.u32()
	}
	return r.err
}

func (c *crate) readFields(r *crateCursor) error {
	if c.ver < crate040 {
		c.fields = make([]crateField, r.count(16))
		for i := range c.fields {
			r.u32() // padding
			tok, err := c.token(r.u32())
			if err != nil {
				return err
			}
			c.fields[i] = crateField{name: tok, rep: r.u64()}
		}
		return r.err
	}
	n, err := c.packedCount(r, 40)
	if err != nil {
		return err
	}
	toks, err := r.indices(n)
	if err != nil {
		return err
	}
	b := r.block()
	if r.err != nil {
		return r.err
	}
	reps, err := fastDecompress(b, 8*n)
	if err != nil {
		return err
	}
	if len(reps) < 8*n {
		return errLZ4
	}
	c.fields = make([]crateField, n)
	for i, t := range toks {
		tok, err := c.token(t)
		if err != nil {
			return err
		}
		c.fields[i] = crateField{name: tok, rep: binary.LittleEndian.Uint64(reps[8*i:])}
	}
	return nil
}

func (c *crate) readFieldSets(r *crateCursor) error {
	if c.ver < crate040 {
		c.fieldSets = make([]uint32, r.count(4))
		for i := range c.fieldSets {
			c.fieldSets[i] = r.u32()
		}
	} else {
		n, err := c.packedCount(r, 8)
		if err != nil {
			return err
		}
		if c.fieldSets, err = r.indices(n); err != nil {
			return err
		}
	}
	for _, f := range c.fieldSets {
		if f != crateNoIndex && uint64(f) >= uint64(len(c.fields)) {
			return fmt.Errorf("field %d of %d", f, len(c.fields))
		}
	}
	return r.err
}

func (c *crate) readSpecs(r *crateCursor) error {
	if c.ver < crate040 {
		size := 12
		if c.ver == crate001 {
			size = 16
		}
		c.specs = make([]crateSpec, r.count(size))
		for i := range c.specs {
			if c.ver == crate001 {
				r.u32() // padding
			}
			c.specs[i] = crateSpec{r.u32(), r.u32(), r.u32()}
		}
		return r.err
	}
	n, err := c.packedCount(r, 24)
	if err != nil {
		return err
	}
	var cols [3][]uint32
	for k := range cols {
		if cols[k], err = r.indices(n); err != nil {
			return err
		}
	}
	c.specs = make([]crateSpec, n)
	for i := range c.specs {
		c.specs[i] = crateSpec{cols[0][i], cols[1][i], cols[2][i]}
	}
	return nil
}

// addNode puts the path that element text adds to parent at index i of the table; prop marks a property's name.
func (c *crate) addNode(i uint32, parent int32, tok int64, prop bool) error {
	if uint64(i) >= uint64(len(c.nodes)) {
		return fmt.Errorf("path %d of %d", i, len(c.nodes))
	}
	if c.nodes[i].kind != nodeNone {
		return fmt.Errorf("path %d is written twice", i)
	}
	if parent < 0 {
		c.nodes[i] = crateNode{parent: -1, kind: nodeRoot}
		return nil
	}
	if tok < 0 || tok >= int64(len(c.tokens)) {
		return fmt.Errorf("token %d of %d", tok, len(c.tokens))
	}
	up := &c.nodes[parent]
	if up.depth >= maxNesting {
		return fmt.Errorf("paths nest more than %d deep", maxNesting)
	}
	n := crateNode{parent: parent, depth: up.depth + 1, kind: nodePrim, text: c.tokens[tok]}
	switch {
	case up.kind == nodeProp || up.kind == nodeOther || strings.HasPrefix(n.text, "[") || strings.HasPrefix(n.text, "."):
		n.kind = nodeOther
	case prop:
		n.kind = nodeProp
	case strings.HasPrefix(n.text, "{"):
		n.kind = nodeVariant
	}
	c.nodes[i] = n
	return nil
}

func (c *crate) readPaths(r *crateCursor) error {
	total, err := c.packedCount(r, 40)
	if err != nil {
		return err
	}
	if c.ver < crate040 {
		return c.readPathTree(r, total)
	}
	n, err := c.packedCount(r, 16)
	if err != nil {
		return err
	}
	index, err := r.indices(n)
	if err != nil {
		return err
	}
	elem, err := r.indices(n)
	if err != nil {
		return err
	}
	jump, err := r.indices(n)
	if err != nil {
		return err
	}
	// The table holds the encoded paths and the empty one.
	if total > 4*n+1024 {
		return errCrateBounds
	}
	c.nodes = make([]crateNode, total)
	type branch struct {
		at     int
		parent int32
	}
	stack := []branch{{0, -1}}
	if n == 0 {
		stack = nil
	}
	root := int32(-1)
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for {
			if b.at >= n {
				return errCrateBounds
			}
			tok := int64(int32(elem[b.at]))
			prop := tok < 0
			if err := c.addNode(index[b.at], b.parent, max(tok, -tok), prop); err != nil {
				return err
			}
			if root < 0 {
				root = int32(index[b.at])
				b.parent = root
			}
			j := int(int32(jump[b.at]))
			child, sibling := j > 0 || j == -1, j >= 0
			if child && sibling {
				stack = append(stack, branch{b.at + j, b.parent})
			}
			if child {
				b.parent = int32(index[b.at])
			}
			if !child && !sibling {
				break
			}
			b.at++
		}
	}
	return nil
}

// readPathTree reads the paths of a crate older than 0.4.0: a header per path, the offset of its next sibling after one that has children too.
func (c *crate) readPathTree(r *crateCursor, total int) error {
	if total > r.left()/12+1024 {
		return errCrateBounds
	}
	c.nodes = make([]crateNode, total)
	type branch struct {
		at     uint64
		parent int32
	}
	stack := []branch{{uint64(r.pos), -1}}
	if total == 0 {
		stack = nil
	}
	root := int32(-1)
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		r.seek(b.at)
		for {
			if c.ver == crate001 {
				r.u32() // padding
			}
			index, tok, bits := r.u32(), r.u32(), r.u32()
			if r.err != nil {
				return r.err
			}
			if err := c.addNode(index, b.parent, int64(tok), bits&4 != 0); err != nil {
				return err
			}
			if root < 0 {
				root = int32(index)
				b.parent = root
			}
			child, sibling := bits&1 != 0, bits&2 != 0
			if child && sibling {
				stack = append(stack, branch{r.u64(), b.parent})
			}
			if child {
				b.parent = int32(index)
			}
			if !child && !sibling {
				break
			}
		}
	}
	return nil
}

// path returns path i as text, without the variant selections on it, which a connection or target names its prim without. An index of no path gives "".
func (c *crate) path(i uint32) (string, error) {
	if s, ok := c.paths[i]; ok {
		return s, nil
	}
	if uint64(i) >= uint64(len(c.nodes)) || c.nodes[i].kind == nodeNone {
		return "", nil
	}
	size := 1
	var up []*crateNode
	for k := int32(i); k >= 0; k = c.nodes[k].parent {
		if n := &c.nodes[k]; n.kind != nodeRoot && n.kind != nodeVariant {
			up = append(up, n)
			size += 1 + len(n.text)
		}
	}
	if err := c.spend(size); err != nil {
		return "", err
	}
	var b strings.Builder
	b.Grow(size)
	for k := len(up) - 1; k >= 0; k-- {
		switch up[k].kind {
		case nodePrim:
			b.WriteByte('/')
		case nodeProp:
			b.WriteByte('.')
		}
		b.WriteString(up[k].text)
	}
	if len(up) == 0 {
		b.WriteByte('/')
	}
	c.paths[i] = b.String()
	return c.paths[i], nil
}
