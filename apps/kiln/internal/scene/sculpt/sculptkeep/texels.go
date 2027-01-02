package sculptkeep

import (
	"encoding/binary"
	"math"
)

// Texel is what a bake measured of the detailed surface at one texel: the point it found there and whether it did, the surface's normal, how open it is and how it curves.
type Texel struct {
	Hit, Normal [3]float64
	Open, Curve float64
	Found       bool
	// GPU says that a GPU measured it.
	GPU bool
}

// texelBytes is the length of a stored texel: its column, the place it was measured from and the Texel.
const texelBytes = 4 + 8 + 8*8

// found marks a column whose texel found the surface, onGPU one that a GPU measured, and blank one without a texel.
const (
	found = 1 << 31
	onGPU = 1 << 30
	blank = 1<<31 - 1
)

// Texels holds the texels of a size x size bake by rows, each row's by column.
type Texels struct {
	data []byte
	// at is where each row begins in data, and the end.
	at []int
}

// NewTexels makes room for counts[y] texels in row y.
func NewTexels(counts []int) *Texels {
	t := &Texels{at: make([]int, len(counts)+1)}
	t.at[0] = 4 * len(counts)
	for y, n := range counts {
		t.at[y+1] = t.at[y] + n*texelBytes
	}
	t.data = make([]byte, t.at[len(counts)])
	for y, n := range counts {
		binary.LittleEndian.PutUint32(t.data[4*y:], uint32(n))
	}
	return t
}

// Bytes is t as ReadTexels takes it.
func (t *Texels) Bytes() []byte { return t.data }

// ReadTexels reads the texels of size rows that Bytes wrote, or returns nil for anything else.
func ReadTexels(data []byte, size int) *Texels {
	if len(data) < 4*size {
		return nil
	}
	t := &Texels{data: data, at: make([]int, size+1)}
	t.at[0] = 4 * size
	for y := range size {
		t.at[y+1] = t.at[y] + int(binary.LittleEndian.Uint32(data[4*y:]))*texelBytes
	}
	if t.at[size] != len(data) {
		return nil
	}
	return t
}

// Row is a place in one row of a Texels, moving from left to right. The zero Row holds nothing.
type Row struct{ rest []byte }

// Row is the start of row y, or of an empty one for nil.
func (t *Texels) Row(y int) Row {
	if t == nil {
		return Row{}
	}
	return Row{t.data[t.at[y]:t.at[y+1]]}
}

// Find returns the texel of column x if it was measured from place. Ask for columns in rising order.
func (r *Row) Find(x int, place uint64) (Texel, bool) {
	for len(r.rest) > 0 {
		b := r.rest[:texelBytes]
		col := binary.LittleEndian.Uint32(b)
		c := int(col &^ (found | onGPU))
		if c > x {
			break
		}
		r.rest = r.rest[texelBytes:]
		if c < x {
			continue
		}
		if binary.LittleEndian.Uint64(b[4:]) != place {
			break
		}
		var v [8]float64
		for i := range v {
			v[i] = math.Float64frombits(binary.LittleEndian.Uint64(b[12+8*i:]))
		}
		return Texel{Hit: [3]float64(v[:3]), Normal: [3]float64(v[3:6]), Open: v[6], Curve: v[7], Found: col&found != 0, GPU: col&onGPU != 0}, true
	}
	return Texel{}, false
}

// Put writes the texel of column x, measured from place, and moves on. A zero Row takes none.
func (r *Row) Put(x int, place uint64, t *Texel) {
	if len(r.rest) == 0 {
		return
	}
	b := r.rest[:texelBytes]
	r.rest = r.rest[texelBytes:]
	col := uint32(x)
	if t.Found {
		col |= found
	}
	if t.GPU {
		col |= onGPU
	}
	binary.LittleEndian.PutUint32(b, col)
	binary.LittleEndian.PutUint64(b[4:], place)
	for i, v := range [8]float64{t.Hit[0], t.Hit[1], t.Hit[2], t.Normal[0], t.Normal[1], t.Normal[2], t.Open, t.Curve} {
		binary.LittleEndian.PutUint64(b[12+8*i:], math.Float64bits(v))
	}
}

// End marks what is left of a row being written as holding no texel.
func (r *Row) End() {
	for ; len(r.rest) > 0; r.rest = r.rest[texelBytes:] {
		binary.LittleEndian.PutUint32(r.rest, blank)
	}
}

// Place names where a texel lies on the mesh: on surface tag at p, where the mesh's normal is n.
func Place(tag int32, p, n [3]float64) uint64 {
	h := uint64(uint32(tag)) + 0x9e3779b97f4a7c15
	for _, v := range [6]float64{p[0], p[1], p[2], n[0], n[1], n[2]} {
		// The finalizer of splitmix64, which spreads every bit over the word.
		h ^= math.Float64bits(v)
		h = (h ^ h>>30) * 0xbf58476d1ce4e5b9
		h = (h ^ h>>27) * 0x94d049bb133111eb
		h ^= h >> 31
		h += 0x9e3779b97f4a7c15
	}
	return h
}
