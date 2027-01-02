package furcoat

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/hex"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// laid is where a coat lies on its surface, which takes nearly all the time of growing one and which no colour changes: the corners and triangles of its skin, the furry triangle nearest each corner with the place on it, how long the fur is there and how far it is lifted.
type laid struct {
	Positions []math3d.Vec3
	Indices   []uint32
	Tri       []int32
	Bary      [][3]float64
	Len, Lift []float64
}

// plant readies the searches over the surfaces, which a coat laid before does without.
func (s *source) plant() {
	if s.furry != nil {
		return
	}
	s.furry, s.all, s.bare = scenecore8.NewSurfaceBVH(s.world), scenecore8.NewSurfaceBVH(s.allTris), scenecore8.NewSurfaceBVH(s.bareTris)
	if len(s.faceTris) > 0 {
		s.face = scenecore8.NewSurfaceBVH(s.faceTris)
	}
}

// name names all that laid depends on: every surface as it stands, what of it is furry and how long the fur is to be.
func (s *source) name(tris int, o Options) string {
	h := sha256.New()
	var buf []byte
	word := func(v uint64) {
		if buf = binary.LittleEndian.AppendUint64(buf, v); len(buf) >= 1<<16 {
			h.Write(buf)
			buf = buf[:0]
		}
	}
	ints := func(vs ...int) {
		for _, v := range vs {
			word(uint64(v))
		}
	}
	floats := func(vs ...float64) {
		for _, v := range vs {
			word(math.Float64bits(v))
		}
	}
	ints(tris, len(s.places), len(s.d.Parts))
	floats(o.Length, s.floor)
	if o.Flat > 0 || s.pieces() != nil {
		// How long flat fur is, and fur inside another piece, goes by the way it lies.
		floats(o.Flat, o.Clump)
		floats(o.Comb[:]...)
		ints(int(o.Seed), len(o.Strokes))
		for _, stroke := range o.Strokes {
			ints(len(stroke))
			for _, p := range stroke {
				floats(p[:]...)
			}
		}
	}
	for _, p := range s.places {
		floats(p[:]...)
	}
	for _, ts := range [][][3][3]float64{s.world, s.allTris, s.bareTris, s.faceTris} {
		ints(len(ts))
		for i := range ts {
			for k := range ts[i] {
				floats(ts[i][k][:]...)
			}
		}
	}
	for _, t := range s.tris {
		ints(t.part, int(t.v[0]), int(t.v[1]), int(t.v[2]))
	}
	for pi, covers := range s.covers {
		ints(len(covers))
		for v := range covers {
			floats(covers[v].Share, covers[v].Bare, covers[v].Line)
			floats(s.normals[pi][v][:]...)
			ints(int(s.weld[pi][v]))
			if covers[v].Laid {
				ints(1)
			}
			if covers[v].Under {
				ints(2)
			}
		}
	}
	h.Write(buf)
	return hex.EncodeToString(h.Sum(nil))
}

// kept is what Keep stored as name for a surface of so many furry triangles, or nil.
func (o *Options) kept(name string, tris int) *laid {
	data, ok := o.Kept.Kept(name)
	if !ok {
		return nil
	}
	l := &laid{}
	if gob.NewDecoder(bytes.NewReader(data)).Decode(l) != nil {
		return nil
	}
	n := len(l.Positions)
	if len(l.Tri) != n || len(l.Bary) != n || len(l.Len) != n || len(l.Lift) != n || len(l.Indices)%3 != 0 {
		return nil
	}
	for _, i := range l.Indices {
		if int(i) >= n {
			return nil
		}
	}
	for _, t := range l.Tri {
		if t < 0 || int(t) >= tris {
			return nil
		}
	}
	return l
}

// keep stores l as name.
func (o *Options) keep(name string, l *laid) {
	var data bytes.Buffer
	if gob.NewEncoder(&data).Encode(l) == nil {
		o.Kept.Keep(name, data.Bytes())
	}
}
