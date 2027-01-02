// Package cadhand takes the machine out of a CAD model: it makes it a little crooked, as a thing made by hand is, and gives thin sheets the folds and hems of cloth.
package cadhand

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
)

const (
	// cell is how long a straight line may stay, as a share of the model's diagonal: over one cell the lean bends it by less than a picture shows.
	cell = .14
	// slender is how many times its width a part is long that is cut to length and planed by hand.
	slender = 2.5
)

// Lean is how a whole model is out of true: one smooth field that moves what touches alike, so that nothing comes apart, and that leaves the ground level.
type Lean struct {
	diag, amount float64
	low, tall    float64
	seed         int64
	waves        [3][5]wave
}

type wave struct {
	k          cadcore.Vec3
	phase, amp float64
}

// NewLean is the lean of a model with the given bounds. An amount of 1 is that of a careful workshop.
func NewLean(box cadcore.BBox, amount float64, seed int64) *Lean {
	l := &Lean{diag: box.Size().Len(), amount: amount, low: box.Min.Y, tall: box.Size().Y, seed: seed}
	if l.diag == 0 || amount == 0 {
		return l
	}
	n := uint64(0)
	draw := func() float64 { n++; return expr.Unit("handmade/lean", seed, n) }
	for a := range l.waves {
		for i := range l.waves[a] {
			// Two long waves that lean and bow the whole and three short ones that no two places share.
			long, amp := 1.15, .008
			if i > 1 {
				long, amp = .55, .0013
			}
			up, turn := 2*draw()-1, 2*math.Pi*draw()
			flat := math.Sqrt(1 - up*up)
			k := 2 * math.Pi / (long * (.8 + .4*draw()) * l.diag)
			sin, cos := math.Sincos(turn)
			l.waves[a][i] = wave{cadcore.Vec3{X: flat * cos, Y: up, Z: flat * sin}.Scale(k), 2 * math.Pi * draw(), amp * l.diag * amount}
		}
	}
	return l
}

// At is how far the lean moves what is at p.
func (l *Lean) At(p cadcore.Vec3) cadcore.Vec3 {
	var out cadcore.Vec3
	for a := range l.waves {
		s := 0.0
		for _, w := range l.waves[a] {
			s += w.amp * math.Sin(p.Dot(w.k)+w.phase)
		}
		if a == 1 {
			t := 1.0
			if l.tall > 0 {
				t = min(max((p.Y-l.low)/(.3*l.tall), 0), 1)
			}
			s *= .6 * t * t * (3 - 2*t)
		}
		out.SetAxis(a, s)
	}
	return out
}

// frame is where a part lies: its middle, its axes from the longest to the shortest and half its size along each.
type frame struct {
	mid  cadcore.Vec3
	axes [3]cadcore.Vec3
	half [3]float64
}

// frameOf finds the axes of m from how its surface is spread.
func frameOf(m *cadcore.PolyMesh) frame {
	var mid cadcore.Vec3
	sum := 0.0
	type tri struct {
		p [3]cadcore.Vec3
		a float64
	}
	var tris []tri
	for _, f := range m.Faces {
		for i := 1; i+1 < len(f.Verts); i++ {
			p := [3]cadcore.Vec3{m.Verts[f.Verts[0]], m.Verts[f.Verts[i]], m.Verts[f.Verts[i+1]]}
			a := p[1].Sub(p[0]).Cross(p[2].Sub(p[0])).Len()
			tris = append(tris, tri{p, a})
			mid = mid.Add(p[0].Add(p[1]).Add(p[2]).Scale(a / 3))
			sum += a
		}
	}
	out := frame{axes: [3]cadcore.Vec3{{X: 1}, {Y: 1}, {Z: 1}}}
	if sum == 0 {
		return out
	}
	mid = mid.Scale(1 / sum)
	var c [3][3]float64
	for _, t := range tris {
		// The middles of a triangle's sides give its second moment exactly.
		for i := range 3 {
			d := t.p[i].Add(t.p[(i+1)%3]).Scale(.5).Sub(mid)
			for r := range 3 {
				for k := range 3 {
					c[r][k] += t.a * d.Axis(r) * d.Axis(k)
				}
			}
		}
	}
	out.axes = principal(c)
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range m.Verts {
		for a, d := range out.axes {
			h := p.Dot(d)
			lo[a], hi[a] = min(lo[a], h), max(hi[a], h)
		}
	}
	for a, d := range out.axes {
		out.mid = out.mid.Add(d.Scale((lo[a] + hi[a]) / 2))
		out.half[a] = (hi[a] - lo[a]) / 2
	}
	for range 2 {
		for a := range 2 {
			if out.half[a] < out.half[a+1] {
				out.axes[a], out.axes[a+1] = out.axes[a+1], out.axes[a]
				out.half[a], out.half[a+1] = out.half[a+1], out.half[a]
			}
		}
	}
	// Swapping two axes may have turned the frame inside out.
	if out.axes[0].Cross(out.axes[1]).Dot(out.axes[2]) < 0 {
		out.axes[2] = out.axes[2].Neg()
	}
	return out
}

// principal are the axes of the symmetric matrix c, by Jacobi's rotations.
func principal(c [3][3]float64) [3]cadcore.Vec3 {
	v := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	size := c[0][0] + c[1][1] + c[2][2]
	for range 24 {
		for _, pq := range [][2]int{{0, 1}, {0, 2}, {1, 2}} {
			p, q := pq[0], pq[1]
			if math.Abs(c[p][q]) <= 1e-12*size {
				continue
			}
			th := (c[q][q] - c[p][p]) / (2 * c[p][q])
			t := math.Copysign(1, th) / (math.Abs(th) + math.Sqrt(th*th+1))
			cs := 1 / math.Sqrt(t*t+1)
			sn := t * cs
			for k := range 3 {
				a, b := c[k][p], c[k][q]
				c[k][p], c[k][q] = cs*a-sn*b, sn*a+cs*b
			}
			for k := range 3 {
				a, b := c[p][k], c[q][k]
				c[p][k], c[q][k] = cs*a-sn*b, sn*a+cs*b
				a, b = v[k][p], v[k][q]
				v[k][p], v[k][q] = cs*a-sn*b, sn*a+cs*b
			}
		}
	}
	var out [3]cadcore.Vec3
	for a := range 3 {
		out[a] = cadcore.Vec3{X: v[0][a], Y: v[1][a], Z: v[2][a]}
	}
	return out
}

// Shape is m made by hand: planed a little narrower here and wider there and cut a little long or short when it is long and thin, and out of true with the model it is part of. Name makes it unlike its copies, and whole leaves it to the lean alone, for a head or what lies on another part's face. Moved, when not nil, is how far all of it goes instead of leaning, for what turns on an axle and must stay round.
func (l *Lean) Shape(m *cadcore.PolyMesh, name string, whole bool, moved *cadcore.Vec3) *cadcore.PolyMesh {
	if l.diag == 0 || l.amount == 0 || len(m.Verts) == 0 {
		return m
	}
	f := frameOf(m)
	if m.Finished {
		m = m.Pliant()
	}
	long := f.half[0] >= slender*f.half[1]
	own := long && !whole
	out := m
	if !whole || f.half[0] > cell*l.diag/2 {
		step := cell * l.diag
		for a := range 2 {
			n := int(math.Ceil(2*f.half[a]/step - .2))
			if moved != nil {
				n = 1
			}
			if a == 0 && own && f.half[0] > .05*l.diag {
				n = max(n, 3)
			}
			if n > 1 {
				out = slice(out, f.axes[a], f.axes[(a+1)%3], n)
			}
		}
	}
	if out == m {
		out = m.Clone()
	}
	n := uint64(0)
	draw := func() float64 { n++; return 2*expr.Unit("handmade/"+name, l.seed, n) - 1 }
	// Across the face of a board the width changes and its thickness does not, so that what lies on it stays on it. A rod is as thick as it is wide.
	round := f.half[2] > .6*f.half[1]
	taper, wave, phase := .06*draw()*l.amount, .05*draw()*l.amount, math.Pi*draw()
	ends := [2]float64{draw(), draw()}
	trim := min(.016*f.half[0], .25*f.half[1]) * l.amount
	// What stands on the ground goes on doing so.
	for i, d := range []float64{1, -1} {
		if f.mid.Y+d*f.half[0]*f.axes[0].Y-l.low < .01*l.diag {
			ends[i] = 0
		}
	}
	for i, p := range out.Verts {
		ground := p.Y-l.low < 1e-6*l.diag
		if own {
			d := p.Sub(f.mid)
			s, w, t := d.Dot(f.axes[0]), d.Dot(f.axes[1]), d.Dot(f.axes[2])
			x := s / f.half[0]
			k := 1 + taper*x + wave*math.Sin(2.2*x+phase)
			e := ends[0]
			if x < 0 {
				e = ends[1]
			}
			s += trim * e * x
			w *= k
			if round {
				t *= k
			}
			p = f.mid.Add(f.axes[0].Scale(s)).Add(f.axes[1].Scale(w)).Add(f.axes[2].Scale(t))
		}
		if moved != nil {
			p = p.Add(*moved)
		} else {
			p = p.Add(l.At(p))
		}
		if ground && moved == nil {
			p.Y = out.Verts[i].Y
		}
		out.Verts[i] = p
	}
	for i := range out.Faces {
		out.Faces[i].Surface = nil
	}
	return out
}

// slice cuts m by n-1 planes across d.
func slice(m *cadcore.PolyMesh, d, e cadcore.Vec3, n int) *cadcore.PolyMesh {
	u := e.Sub(d.Scale(e.Dot(d))).Norm()
	w := u.Cross(d)
	turned := m.Clone()
	for i, p := range turned.Verts {
		turned.Verts[i] = cadcore.Vec3{X: p.Dot(u), Y: p.Dot(d), Z: p.Dot(w)}
	}
	out := cadcore.SliceAlong(turned, 1, n)
	for i, p := range out.Verts {
		out.Verts[i] = u.Scale(p.X).Add(d.Scale(p.Y)).Add(w.Scale(p.Z))
	}
	out.Finished, out.Marks = m.Finished, m.Marks
	return out
}
