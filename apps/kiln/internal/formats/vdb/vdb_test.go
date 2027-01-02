package vdb

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"math"
	"math/bits"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// reader takes a file Encode wrote apart again.
type reader struct {
	t *testing.T
	b []byte
	i int
}

func (r *reader) next(n int) []byte {
	r.i += n
	return r.b[r.i-n : r.i]
}
func (r *reader) u32() int     { return int(binary.LittleEndian.Uint32(r.next(4))) }
func (r *reader) u64() uint64  { return binary.LittleEndian.Uint64(r.next(8)) }
func (r *reader) text() string { return string(r.next(r.u32())) }

func (r *reader) mask(n int) []int {
	var on []int
	for w := range n / 64 {
		for m := r.u64(); m != 0; m &= m - 1 {
			on = append(on, 64*w+bits.TrailingZeros64(m))
		}
	}
	return on
}

func (r *reader) values(n int) []float64 {
	if c := r.next(1)[0]; c != allValues {
		r.t.Fatalf("the values at %d say %d, want all of them", r.i, c)
	}
	size := int64(r.u64())
	var raw []byte
	if size <= 0 {
		raw = r.next(int(-size))
	} else {
		z, err := zlib.NewReader(bytes.NewReader(r.next(int(size))))
		if err != nil {
			r.t.Fatal(err)
		}
		if raw, err = io.ReadAll(z); err != nil {
			r.t.Fatal(err)
		}
	}
	if len(raw) != 2*n {
		r.t.Fatalf("%d bytes of values, want %d", len(raw), 2*n)
	}
	out := make([]float64, n)
	for i := range out {
		h := binary.LittleEndian.Uint16(raw[2*i:])
		m, e := float64(h&0x3ff), int(h>>10&31)
		out[i] = math.Ldexp(1+m/1024, e-15)
		if e == 0 {
			out[i] = math.Ldexp(m, -24)
		}
		if h>>15 != 0 {
			out[i] = -out[i]
		}
	}
	return out
}

// read is every value of a grid on dims cells and which cells are active.
func (r *reader) read(dims [3]int) (name string, vals []float64, active []bool) {
	name = r.text()
	n := 1
	if r.text() == "Tree_vec3s_5_4_3_HalfFloat" {
		n = 3
	}
	r.text()
	start, data, end := int(r.u64()), int(r.u64()), int(r.u64())
	if r.i != start {
		r.t.Errorf("%s starts at %d, its offset says %d", name, r.i, start)
	}
	r.u32()
	for range r.u32() {
		r.text()
		r.text()
		r.next(r.u32())
	}
	r.text()
	r.next(16 * 8)
	r.u32()
	r.next(4 * n)
	if tiles, nodes := r.u32(), r.u32(); tiles != 0 || nodes != 1 {
		r.t.Fatalf("%s has %d tiles and %d nodes at its root", name, tiles, nodes)
	}
	r.next(12)
	vals, active = make([]float64, n*dims[0]*dims[1]*dims[2]), make([]bool, dims[0]*dims[1]*dims[2])
	set := func(at [3]int, side int, v []float64) {
		for x := at[0]; x < min(at[0]+side, dims[0]); x++ {
			for y := at[1]; y < min(at[1]+side, dims[1]); y++ {
				for z := at[2]; z < min(at[2]+side, dims[2]); z++ {
					copy(vals[n*(x+dims[0]*(y+dims[1]*z)):], v)
				}
			}
		}
	}
	place := func(i, dim, side int, at [3]int) [3]int {
		return [3]int{at[0] + i>>(2*dim)*side, at[1] + i>>dim&(1<<dim-1)*side, at[2] + i&(1<<dim-1)*side}
	}
	upper := r.mask(upperSize)
	r.mask(upperSize)
	tiles := r.values(n * upperSize)
	for i := range upperSize {
		set(place(i, upperBits, 128, [3]int{}), 128, tiles[n*i:][:n])
	}
	var leaves [][3]int
	for _, u := range upper {
		at := place(u, upperBits, 128, [3]int{})
		lower := r.mask(lowerSize)
		r.mask(lowerSize)
		tiles := r.values(n * lowerSize)
		for i := range lowerSize {
			set(place(i, lowerBits, 8, at), 8, tiles[n*i:][:n])
		}
		for _, l := range lower {
			leaves = append(leaves, place(l, lowerBits, 8, at))
			r.mask(leafSize)
		}
	}
	if r.i != data {
		r.t.Errorf("the cells of %s start at %d, its offset says %d", name, r.i, data)
	}
	for _, at := range leaves {
		for _, i := range r.mask(leafSize) {
			p := place(i, leafBits, 1, at)
			active[p[0]+dims[0]*(p[1]+dims[1]*p[2])] = true
		}
		v := r.values(n * leafSize)
		for i := range leafSize {
			set(place(i, leafBits, 1, at), 1, v[n*i:][:n])
		}
	}
	if r.i != end {
		r.t.Errorf("%s ends at %d, its offset says %d", name, r.i, end)
	}
	return name, vals, active
}

// TestEncode reads back a ball of fog with its velocity and the level set of its surface, which reach over two nodes and leave cells past the grid's own.
func TestEncode(t *testing.T) {
	dims := [3]int{20, 140, 13}
	n := dims[0] * dims[1] * dims[2]
	fog, vel, dist := make([]float32, n), make([]float32, 3*n), make([]float32, n)
	for i := range n {
		x, y, z := float64(i%dims[0]), float64(i/dims[0]%dims[1]), float64(i/dims[0]/dims[1])
		r := math.Sqrt((x-9)*(x-9) + (y-120)*(y-120) + (z-6)*(z-6))
		fog[i] = float32(max(0, 1-r/12))
		if fog[i] > 0 {
			vel[3*i], vel[3*i+1], vel[3*i+2] = float32(x), float32(-y), 0.5
		}
		dist[i] = float32(min(max(r-16, -3), 3))
	}
	cell, origin := [3]float64{0.1, 0.1, 0.1}, [3]float64{1, 2, 3}
	grids := []*Grid{
		{Name: "density", Class: Fog, Dims: dims, Cell: cell, Origin: origin, Components: 1, Values: fog, Active: func(i int) bool { return fog[i] > 0 }},
		{Name: "velocity", Class: None, Dims: dims, Cell: cell, Origin: origin, Components: 3, Values: vel, Active: func(i int) bool { return fog[i] > 0 }},
		{Name: "surface", Class: LevelSet, Dims: dims, Cell: cell, Origin: origin, Components: 1, Values: dist, Background: 3, Active: func(i int) bool { return math.Abs(float64(dist[i])) < 3 }},
	}
	data, err := Encode(grids)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := Encode(grids); err != nil || !bytes.Equal(data, again) {
		t.Errorf("the same grids gave other bytes, %v", err)
	}
	if len(data) > 4*n {
		t.Errorf("%d bytes for %d cells, most of them empty", len(data), n)
	}
	r := &reader{t: t, b: data, i: 8 + 12 + 1 + 36 + 4}
	if got := r.u32(); got != len(grids) {
		t.Fatalf("%d grids, want %d", got, len(grids))
	}
	for _, g := range grids {
		name, vals, active := r.read(dims)
		if name != g.Name {
			t.Fatalf("grid %q, want %q", name, g.Name)
		}
		for i, v := range g.Values {
			if !(math.Abs(vals[i]-float64(v)) <= 1e-3*math.Abs(float64(v))) {
				t.Fatalf("%s: value %d is %g, want %g", name, i, vals[i], v)
			}
		}
		for i := range active {
			if active[i] != g.Active(i) {
				t.Fatalf("%s: cell %d active %v, want %v", name, i, active[i], g.Active(i))
			}
		}
	}
	if r.i != len(data) {
		t.Errorf("%d bytes after the last grid", len(data)-r.i)
	}
	// NSGo Game's reader, which knows nothing of this writer, finds the same.
	f, err := render3d.LoadOpenVDBBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range grids {
		got := f.Grid(g.Name)
		if got == nil {
			t.Fatalf("no grid %q in %v", g.Name, f.GridNames())
		}
		if b := float64(got.Background()); !(math.Abs(b-float64(g.Background)) < 1e-6) {
			t.Errorf("%s: background %g, want %g", g.Name, b, g.Background)
		}
		m := got.TransformInfo.Matrix
		for i := range 3 {
			if !(math.Abs(float64(m[5*i])-cell[i]) < 1e-6) || !(math.Abs(float64(m[12+i])-origin[i]) < 1e-6) {
				t.Errorf("%s: transform %v, want cells of %v from %v", g.Name, m, cell, origin)
			}
		}
		for i := range n {
			x, y, z := int32(i%dims[0]), int32(i/dims[0]%dims[1]), int32(i/dims[0]/dims[1])
			if got.IsActive(x, y, z) != g.Active(i) {
				t.Fatalf("%s: cell %d %d %d active %v", g.Name, x, y, z, !g.Active(i))
			}
			v := got.ValueVec3(x, y, z)
			for c := range g.Components {
				if want := float64(g.Values[g.Components*i+c]); !(math.Abs(float64(v[c])-want) <= 1e-3*math.Abs(want)) {
					t.Fatalf("%s: cell %d %d %d is %v, want %g", g.Name, x, y, z, v, want)
				}
			}
		}
	}
	if _, err := Encode([]*Grid{grids[0], grids[0]}); err == nil {
		t.Error("two grids of one name were written")
	}
}
