package cadwarp

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// Seen is a part of a model before and after the warps on it, the same mesh twice with no carry for one that has none. watched are those a viewer should go on seeing.
type Seen struct {
	Straight, Moved *cadcore.PolyMesh
	Carry           func(cadcore.Vec3) cadcore.Vec3
	// Loose is how far Moved may stand off Carry.
	Loose   float64
	Watched bool
}

// Covered is a part that had a side open to view, a share of which the warp put behind the part By.
type Covered struct {
	Part, By int
	Share    float64
}

// Cover walks round the model, whose axis up points up, before and after the warp, and tells which of the watched parts lost at least a third of what was in view. A face that lies level is looked at from straight above or below.
func Cover(parts []Seen, up int) []Covered {
	const places, enough = 48, 4
	var round [8]cadcore.Vec3
	for i := range round {
		sin, cos := math.Sincos(float64(i) * math.Pi / 4)
		round[i].SetAxis((up+1)%3, cos)
		round[i].SetAxis((up+2)%3, sin)
	}
	var out []Covered
	before, _ := sight(parts, func(p *Seen) *cadcore.PolyMesh { return p.Straight })
	after, of := sight(parts, func(p *Seen) *cadcore.PolyMesh { return p.Moved })
	size := cadcore.EmptyBBox()
	for i := range parts {
		size.ExpandBox(parts[i].Straight.Bounds())
	}
	off := 1e-5 * size.Size().Len()
	for i := range parts {
		p := &parts[i]
		if !p.Watched || p.Carry == nil {
			continue
		}
		open, total, lost := 0.0, 0.0, map[int]float64{}
		for _, l := range lookAt(p.Straight, places) {
			at := p.Carry(l.at)
			out := p.Carry(l.at.Add(l.side.Scale(off))).Sub(at).Cross(p.Carry(l.at.Add(l.up.Scale(off))).Sub(at)).Norm()
			see := func(d cadcore.Vec3, share float64) {
				if before.Raycast(l.at.Add(l.out.Scale(off)), d, 0, math.Inf(1)).Hit {
					return
				}
				open += share
				if h := after.Raycast(at.Add(out.Scale(off+2*p.Loose)), d, 0, math.Inf(1)); h.Hit {
					lost[of[h.TriIndex]] += share
					total += share
				}
			}
			if math.Abs(l.out.Axis(up)) > .9 {
				if out.Dot(l.out) > .1 {
					see(l.out, 1)
				}
				continue
			}
			for _, d := range round {
				// A glance along a face shows little of it, and nothing once the warp has turned it away.
				if c := l.out.Dot(d); c > .2 && out.Dot(d) > .1 {
					see(d, c)
				}
			}
		}
		if open < enough || 3*total < open {
			continue
		}
		c := Covered{Part: i, By: -1, Share: total / open}
		for k := range parts {
			if lost[k] > 0 && (c.By < 0 || lost[k] > lost[c.By]) {
				c.By = k
			}
		}
		out = append(out, c)
	}
	return out
}

// sight is the faces of all parts together and the part each triangle is of.
func sight(parts []Seen, mesh func(*Seen) *cadcore.PolyMesh) (*cadcore.TriBVH, []int) {
	var tris []cadcore.BVHTri
	var of []int
	for i := range parts {
		m := mesh(&parts[i])
		for _, f := range m.Faces {
			for _, t := range m.TriangulateFace(f.Verts) {
				a, b, c := m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]
				box := cadcore.EmptyBBox()
				box.Expand(a)
				box.Expand(b)
				box.Expand(c)
				tris = append(tris, cadcore.BVHTri{V: [3]cadcore.Vec3{a, b, c}, Normal: b.Sub(a).Cross(c.Sub(a)).Norm(), Bounds: box, Index: len(tris)})
				of = append(of, i)
			}
		}
	}
	return cadcore.NewTriBVH(tris), of
}

// look is a place of a face, the way out of it and two ways along it, side, up and out being right-handed.
type look struct{ at, out, side, up cadcore.Vec3 }

// lookAt spreads n looks over the surface of m by its area.
func lookAt(m *cadcore.PolyMesh, n int) []look {
	type tri struct {
		v     [3]cadcore.Vec3
		until float64
	}
	var tris []tri
	sum := 0.0
	for _, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			v := [3]cadcore.Vec3{m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]}
			sum += v[1].Sub(v[0]).Cross(v[2].Sub(v[0])).Len()
			tris = append(tris, tri{v, sum})
		}
	}
	var out []look
	for k := range n {
		want := (float64(k) + .5) / float64(n) * sum
		i, _ := slices.BinarySearchFunc(tris, want, func(t tri, w float64) int {
			if t.until < w {
				return -1
			}
			return 1
		})
		t := tris[min(i, len(tris)-1)]
		// The golden ratio's steps fill the triangle evenly.
		_, a := math.Modf(.5 + .7548776662*float64(k))
		_, b := math.Modf(.5 + .5698402910*float64(k))
		if a+b > 1 {
			a, b = 1-a, 1-b
		}
		e, g := t.v[1].Sub(t.v[0]), t.v[2].Sub(t.v[0])
		o := e.Cross(g).Norm()
		if o.LenSq() == 0 {
			continue
		}
		s := e.Norm()
		out = append(out, look{at: t.v[0].Add(e.Scale(a)).Add(g.Scale(b)), out: o, side: s, up: o.Cross(s)})
	}
	return out
}
