package scenetemple

import (
	"context"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenehollow"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const (
	// hollowStep is the most texels apart a bake looks round, and hollowLooks how many looks it takes over the shortest reach at least; between two of them it interpolates.
	hollowStep  = 16
	hollowLooks = 3
)

// hollows is what the coats see of the whole sculpt from every texel of a bake (scenelook.Around): a texel's own surface from its field, the others from their triangles.
type hollows struct {
	at      *scenepagoda.AtlasBake
	reaches []float64
	// near is the sculpt within each reach, far the distance in metres past which two looks are not neighbours on the surface.
	near []*scenehollow.Near
	far  float64
	step int
	side int
	// looks holds the looks at every step-th texel of every step-th row, those of one texel together.
	looks []look
	found []place
}

// look is what one reach shows from a texel: the sky the other surfaces leave open, and for a reach of the coat's own the sky this surface leaves and its curvature.
type look struct{ others, self, curv float32 }

// place is where a look was taken: the point, the way the surface faces there, the surface and the mesh it lies on, which is -1 for a texel that holds none.
type place struct {
	p, n      [3]float32
	tag, mesh int32
}

// newHollows looks round from the texels of at as far as reaches, where 0 stands for usual. It is nil without any.
func newHollows(ctx context.Context, f *sceneclothedit2.SculptField, at *scenepagoda.AtlasBake, reaches []float64, usual float64) (*hollows, error) {
	if len(reaches) == 0 {
		return nil, nil
	}
	h := &hollows{at: at, reaches: reaches, near: make([]*scenehollow.Near, len(reaches))}
	shortest := math.Inf(1)
	for _, r := range reaches {
		if r == 0 {
			r = usual
		}
		shortest = min(shortest, r)
	}
	texel := at.TexelSize()
	h.step = int(min(hollowStep, max(1, shortest/(hollowLooks*max(texel, 1e-9)))))
	h.side = (at.Size + h.step - 1) / h.step
	if f.HasShells() {
		m := scenehollow.New(at.Pieces())
		for i, r := range reaches {
			if r == 0 {
				r = usual
			}
			h.near[i] = m.Within(r)
		}
	}
	h.far = 3 * float64(h.step) * texel
	h.looks, h.found = make([]look, h.side*h.side*len(reaches)), make([]place, h.side*h.side)
	err := scenesculpt.ParallelCtx(ctx, h.side, func(gy int) {
		v := h.view()
		for gx := range h.side {
			g := gy*h.side + gx
			h.found[g].mesh = -1
			x, y := gx*h.step, gy*h.step
			t, ok := at.Place(x, y)
			if !ok {
				continue
			}
			if v.fields() {
				t, _ = at.Texel(&v.s, x, y)
			}
			h.found[g] = place{single(t.Point), single(scenepagoda.BakeUnit(t.Normal)), t.Tag, int32(t.Tri.Mesh)}
			for i := range reaches {
				h.looks[g*len(reaches)+i] = v.look(i, &t)
			}
		}
	})
	return h, err
}

// hollowView reads hollows from one goroutine.
type hollowView struct {
	h   *hollows
	s   scenepagoda.Sampler
	out []scenelook.Around
}

func (h *hollows) view() hollowView {
	if h == nil {
		return hollowView{}
	}
	return hollowView{h: h, out: make([]scenelook.Around, len(h.reaches))}
}

// fields reports whether a look reads the texel's own field, as one with a reach of its own does.
func (v *hollowView) fields() bool {
	for _, r := range v.h.reaches {
		if r > 0 {
			return true
		}
	}
	return false
}

// look looks round as far as reach i from the texel t.
func (v *hollowView) look(i int, t *scenepagoda.BakeTexel) look {
	l := look{others: 1, self: 1}
	if n := v.h.near[i]; n != nil && !n.Alone(t.Point, t.Tag) {
		l.others = float32(n.Open(t.Point, scenepagoda.BakeUnit(v.h.at.NormalToSculpt(t.Normal)), t.Tag))
	}
	if r := v.h.reaches[i]; r > 0 {
		v.h.at.On(&v.s, t.Tag)
		l.self = float32(evalSculptAO(&v.s, t.Hit, scenepagoda.BakeUnit(v.s.Shading(t.Hit)), r))
		l.curv = float32(sculptBend(&v.s, t.Hit, r/2))
	}
	return l
}

// at is what the coats see from texel (x, y), which lies at t and whose own surface leaves ao of the sky open, by reach. It is valid until the next call.
func (v *hollowView) at(x, y int, t *scenepagoda.BakeTexel, ao float64) []scenelook.Around {
	h := v.h
	if h == nil {
		return nil
	}
	facing := single(scenepagoda.BakeUnit(t.Normal))
	gx, gy := x/h.step, y/h.step
	fx, fy := float32(x%h.step)/float32(h.step), float32(y%h.step)/float32(h.step)
	var at [4]int
	var w [4]float32
	n, sum := 0, float32(0)
	for k := range 4 {
		cx, cy := gx+k&1, gy+k>>1
		c := (1 - fx) * (1 - fy)
		switch k {
		case 1:
			c = fx * (1 - fy)
		case 2:
			c = (1 - fx) * fy
		case 3:
			c = fx * fy
		}
		if c == 0 || cx >= h.side || cy >= h.side {
			continue
		}
		p := &h.found[cy*h.side+cx]
		// The other side of a feather lies next to this one, in the atlas too.
		if p.mesh != int32(t.Tri.Mesh) || p.tag != t.Tag || p.n[0]*facing[0]+p.n[1]*facing[1]+p.n[2]*facing[2] < 0.5 || scenesculpt.Norm3(scenecore3.Sub3(t.Point, [3]float64{float64(p.p[0]), float64(p.p[1]), float64(p.p[2])})) > h.far {
			continue
		}
		at[n], w[n] = cy*h.side+cx, c
		sum += c
		n++
	}
	for i, r := range h.reaches {
		var l look
		for k := range n {
			q := h.looks[at[k]*len(h.reaches)+i]
			c := w[k] / sum
			l.others, l.self, l.curv = l.others+c*q.others, l.self+c*q.self, l.curv+c*q.curv
		}
		if n == 0 {
			l = v.look(i, t)
		}
		a := scenelook.Around{Reach: r, Open: float64(l.others) * ao}
		if r > 0 {
			a.Open, a.Curv = float64(l.others)*float64(l.self), float64(l.curv)
		}
		v.out[i] = a
	}
	return v.out
}

func single(v [3]float64) [3]float32 {
	return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
}

// sculptBend is how the surface curves at hit over h metres, from -1 to 1, positive on an edge.
func sculptBend(s *scenepagoda.Sampler, hit [3]float64, h float64) float64 {
	h = max(h, 2*s.S.Eps)
	sum := -6 * s.Sdf(hit)
	for a := range 3 {
		p, q := hit, hit
		p[a] += h
		q[a] -= h
		sum += s.Sdf(p) + s.Sdf(q)
	}
	return min(1, max(-1, 0.5*sum/h))
}
