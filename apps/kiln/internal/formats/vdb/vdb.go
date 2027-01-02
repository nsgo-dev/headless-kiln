// Package vdb writes OpenVDB files: sparse volumes that Blender, Houdini, Unreal Engine and path tracers read. It follows the description of the file format in "VDB: A Deep Dive" by Said Al Attrach of JangaFX (https://jangafx.com/insights/vdb-a-deep-dive) and was checked against files that Blender writes and by having Blender read its own, without reference to OpenVDB's source code.
package vdb

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// The classes of a grid, which say what its values mean.
const (
	// Fog is a density or another quantity, zero where there is nothing.
	Fog = "fog volume"
	// LevelSet is the distance to a surface in metres, negative inside, known near it.
	LevelSet = "level set"
	// Staggered and other classes are not written; a velocity at the cells' centres has none.
	None = "unknown"
)

// Grid is one named quantity on the cells of a box.
type Grid struct {
	Name  string
	Class string
	// Dims is the cells along x, y and z, and Cell their size in metres. Origin is the centre of cell (0, 0, 0).
	Dims         [3]int
	Cell, Origin [3]float64
	// Components is how many values a cell has, 1 or 3.
	Components int
	// Values holds the components of each cell, x fastest, then y, then z.
	Values []float32
	// Active reports whether the cell with that number is part of the volume. Programs draw and change active cells only; the others cost nothing where they are all alike.
	Active func(cell int) bool
	// Background is the value of every component outside the box.
	Background float32
}

// The tree of a grid: the root has nodes of 32³ children, those nodes of 16³, those leaves of 8³ cells.
const (
	leafBits  = 3
	lowerBits = 4
	upperBits = 5
	leafDim   = 1 << leafBits
	lowerDim  = 1 << lowerBits
	upperDim  = 1 << upperBits
	leafSize  = 1 << (3 * leafBits)
	lowerSize = 1 << (3 * lowerBits)
	upperSize = 1 << (3 * upperBits)
	// span is how many cells a child of the root spans.
	span = leafDim * lowerDim * upperDim
)

const (
	fileVersion   = 224
	libraryMajor  = 8
	libraryMinor  = 1
	compressedZip = 1
	// allValues says that the values of a node follow for every child, active or not.
	allValues = 6
)

// Encode returns grids as one .vdb file, its values 16-bit floats, the same bytes for the same grids.
func Encode(grids []*Grid) ([]byte, error) {
	if len(grids) == 0 {
		return nil, errors.New("vdb: no grids to write")
	}
	names := map[string]bool{}
	w := &writer{}
	w.raw([]byte(" BDV\x00\x00\x00\x00"))
	w.u32(fileVersion)
	w.u32(libraryMajor)
	w.u32(libraryMinor)
	w.byte(1)
	id := len(w.b)
	w.raw(make([]byte, 36))
	w.u32(0)
	w.u32(uint32(len(grids)))
	for _, g := range grids {
		if err := g.validate(); err != nil {
			return nil, err
		}
		if names[g.Name] {
			return nil, fmt.Errorf("vdb: two grids are called %q", g.Name)
		}
		names[g.Name] = true
		if err := w.grid(g); err != nil {
			return nil, err
		}
	}
	copy(w.b[id:], uuid(w.b))
	return w.b, nil
}

func (g *Grid) validate() error {
	n := g.Dims[0] * g.Dims[1] * g.Dims[2]
	switch {
	case g.Name == "":
		return errors.New("vdb: a grid needs a name")
	case min(g.Dims[0], g.Dims[1], g.Dims[2]) < 1 || max(g.Dims[0], g.Dims[1], g.Dims[2]) > span:
		return fmt.Errorf("vdb: grid %q has %v cells, want 1 to %d along each axis", g.Name, g.Dims, span)
	case g.Components != 1 && g.Components != 3:
		return fmt.Errorf("vdb: grid %q has %d components, want 1 or 3", g.Name, g.Components)
	case len(g.Values) != n*g.Components:
		return fmt.Errorf("vdb: grid %q has %d values, want %d", g.Name, len(g.Values), n*g.Components)
	case !(min(g.Cell[0], g.Cell[1], g.Cell[2]) > 0):
		return fmt.Errorf("vdb: grid %q has cells of %v m", g.Name, g.Cell)
	}
	return nil
}

// uuid is an identifier made of what the file holds, so that the same volume always has the same one.
func uuid(data []byte) string {
	h := sha256.Sum256(data)
	h[6], h[8] = h[6]&0x0f|0x80, h[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

type writer struct {
	b   []byte
	zip *zlib.Writer
	buf bytes.Buffer
	// vals is scratch for the values of one node.
	vals []uint16
}

func (w *writer) raw(p []byte)  { w.b = append(w.b, p...) }
func (w *writer) byte(v byte)   { w.b = append(w.b, v) }
func (w *writer) u32(v uint32)  { w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *writer) u64(v uint64)  { w.b = binary.LittleEndian.AppendUint64(w.b, v) }
func (w *writer) f64(v float64) { w.u64(math.Float64bits(v)) }

func (w *writer) text(s string) {
	w.u32(uint32(len(s)))
	w.raw([]byte(s))
}

func (w *writer) meta(name, kind string, value []byte) {
	w.text(name)
	w.text(kind)
	w.u32(uint32(len(value)))
	w.raw(value)
}

func (w *writer) mask(m []uint64) {
	for _, v := range m {
		w.u64(v)
	}
}

// values writes the values of one node, compressed where that makes them smaller: their size and then a zlib stream, or for the size below zero the values as they are.
func (w *writer) values(v []uint16) error {
	w.byte(allValues)
	raw := make([]byte, 0, 2*len(v))
	for _, x := range v {
		raw = binary.LittleEndian.AppendUint16(raw, x)
	}
	w.buf.Reset()
	if w.zip == nil {
		w.zip = zlib.NewWriter(&w.buf)
	} else {
		w.zip.Reset(&w.buf)
	}
	if _, err := w.zip.Write(raw); err != nil {
		return err
	}
	if err := w.zip.Close(); err != nil {
		return err
	}
	if w.buf.Len() < len(raw) {
		w.u64(uint64(w.buf.Len()))
		w.raw(w.buf.Bytes())
		return nil
	}
	w.u64(uint64(-int64(len(raw))))
	w.raw(raw)
	return nil
}

func (w *writer) grid(g *Grid) error {
	w.text(g.Name)
	kind := "Tree_float_5_4_3_HalfFloat"
	if g.Components == 3 {
		kind = "Tree_vec3s_5_4_3_HalfFloat"
	}
	w.text(kind)
	w.text("")
	offsets := len(w.b)
	w.raw(make([]byte, 24))
	start := uint64(len(w.b))

	t := g.tree()
	w.u32(compressedZip)
	i3 := func(v [3]int) []byte {
		var b []byte
		for _, x := range v {
			b = binary.LittleEndian.AppendUint32(b, uint32(int32(x)))
		}
		return b
	}
	w.u32(7)
	w.meta("class", "string", []byte(g.Class))
	w.meta("file_bbox_max", "vec3i", i3(t.hi))
	w.meta("file_bbox_min", "vec3i", i3(t.lo))
	w.meta("file_compression", "string", []byte("zip"))
	w.meta("file_voxel_count", "int64", binary.LittleEndian.AppendUint64(nil, uint64(t.active)))
	w.meta("is_saved_as_half_float", "bool", []byte{1})
	w.meta("name", "string", []byte(g.Name))

	w.text("AffineMap")
	for r := range 4 {
		for c := range 4 {
			switch {
			case r < 3 && r == c:
				w.f64(g.Cell[c])
			case r == 3 && c < 3:
				w.f64(g.Origin[c])
			case r == 3:
				w.f64(1)
			default:
				w.f64(0)
			}
		}
	}

	w.u32(1)
	for range g.Components {
		w.u32(math.Float32bits(g.Background))
	}
	w.u32(0)
	w.u32(uint32(1))
	// The one child of the root starts at cell (0, 0, 0).
	w.raw(i3([3]int{}))
	w.mask(t.children)
	w.mask(make([]uint64, upperSize/64))
	if err := w.values(t.tiles); err != nil {
		return err
	}
	for _, n := range t.nodes {
		w.mask(n.children)
		w.mask(make([]uint64, lowerSize/64))
		if err := w.values(n.tiles); err != nil {
			return err
		}
		for _, l := range n.leaves {
			w.mask(l.active[:])
		}
	}
	blocks := uint64(len(w.b))
	for _, n := range t.nodes {
		for _, l := range n.leaves {
			w.mask(l.active[:])
			if err := w.values(g.leafValues(l.at, w)); err != nil {
				return err
			}
		}
	}
	for i, v := range []uint64{start, blocks, uint64(len(w.b))} {
		binary.LittleEndian.PutUint64(w.b[offsets+8*i:], v)
	}
	return nil
}

// tree is which parts of a grid its file holds cell by cell.
type tree struct {
	// children has a bit for each of nodes, and tiles the values of every child, which count where it has none.
	children []uint64
	tiles    []uint16
	nodes    []*lower
	lo, hi   [3]int
	active   int64
}

type lower struct {
	children []uint64
	tiles    []uint16
	leaves   []*leaf
}

type leaf struct {
	// at is the leaf's first cell.
	at     [3]int
	active [leafSize / 64]uint64
}

// bit is the number of a child at (x, y, z) in its node, 1<<dim of them to a side.
func bit(x, y, z, dim int) int { return z | y<<dim | x<<(2*dim) }

func (g *Grid) tree() *tree {
	t := &tree{children: make([]uint64, upperSize/64), tiles: g.fill(upperSize)}
	t.lo = [3]int{span, span, span}
	t.hi = [3]int{-1, -1, -1}
	const wide = leafDim * lowerDim
	n := [3]int{}
	for c, d := range g.Dims {
		n[c] = (d + wide - 1) / wide
	}
	outside := slices.Repeat([]uint16{mediaexr.Float32ToHalf(g.Background)}, g.Components)
	for x := range n[0] {
		for y := range n[1] {
			for z := range n[2] {
				node := &lower{children: make([]uint64, lowerSize/64), tiles: g.fill(lowerSize)}
				same := true
				for i := range lowerSize {
					at := [3]int{x*wide + i>>(2*lowerBits)*leafDim, y*wide + i>>lowerBits&(lowerDim-1)*leafDim, z*wide + i&(lowerDim-1)*leafDim}
					if at[0] >= g.Dims[0] || at[1] >= g.Dims[1] || at[2] >= g.Dims[2] {
						same = same && slices.Equal(node.tiles[:g.Components], outside)
						continue
					}
					l, tile := g.leaf(at, t)
					if l != nil {
						node.children[i/64] |= 1 << (i % 64)
						node.leaves = append(node.leaves, l)
						continue
					}
					copy(node.tiles[i*g.Components:], tile)
					same = same && slices.Equal(node.tiles[:g.Components], tile)
				}
				i := bit(x, y, z, upperBits)
				if len(node.leaves) == 0 && same {
					copy(t.tiles[i*g.Components:], node.tiles[:g.Components])
					continue
				}
				t.children[i/64] |= 1 << (i % 64)
				t.nodes = append(t.nodes, node)
			}
		}
	}
	if t.active == 0 {
		t.lo, t.hi = [3]int{}, [3]int{}
	}
	return t
}

// fill is the values of n children that are all background.
func (g *Grid) fill(n int) []uint16 {
	out := make([]uint16, n*g.Components)
	if h := mediaexr.Float32ToHalf(g.Background); h != 0 {
		for i := range out {
			out[i] = h
		}
	}
	return out
}

// leaf is the leaf whose first cell is at, or nil and the value its cells share when none of them is active and they do. It counts the active ones into t.
func (g *Grid) leaf(at [3]int, t *tree) (*leaf, []uint16) {
	l := &leaf{at: at}
	var first [3]uint16
	same := true
	for i := range leafSize {
		p := [3]int{at[0] + i>>(2*leafBits), at[1] + i>>leafBits&(leafDim-1), at[2] + i&(leafDim-1)}
		in := p[0] < g.Dims[0] && p[1] < g.Dims[1] && p[2] < g.Dims[2]
		cell := p[0] + g.Dims[0]*(p[1]+g.Dims[1]*p[2])
		for c := range g.Components {
			v := mediaexr.Float32ToHalf(g.Background)
			if in {
				v = mediaexr.Float32ToHalf(g.Values[cell*g.Components+c])
			}
			if i == 0 {
				first[c] = v
			}
			same = same && v == first[c]
		}
		if in && g.Active(cell) {
			l.active[i/64] |= 1 << (i % 64)
			for c := range 3 {
				t.lo[c], t.hi[c] = min(t.lo[c], p[c]), max(t.hi[c], p[c])
			}
		}
	}
	n := 0
	for _, m := range l.active {
		n += bits.OnesCount64(m)
	}
	t.active += int64(n)
	if n == 0 && same {
		return nil, first[:g.Components]
	}
	return l, nil
}

// leafValues is the values of the leaf whose first cell is at, in the order of its bits.
func (g *Grid) leafValues(at [3]int, w *writer) []uint16 {
	out := w.vals[:0]
	for i := range leafSize {
		p := [3]int{at[0] + i>>(2*leafBits), at[1] + i>>leafBits&(leafDim-1), at[2] + i&(leafDim-1)}
		in := p[0] < g.Dims[0] && p[1] < g.Dims[1] && p[2] < g.Dims[2]
		cell := p[0] + g.Dims[0]*(p[1]+g.Dims[1]*p[2])
		for c := range g.Components {
			v := g.Background
			if in {
				v = g.Values[cell*g.Components+c]
			}
			out = append(out, mediaexr.Float32ToHalf(v))
		}
	}
	w.vals = out
	return out
}
