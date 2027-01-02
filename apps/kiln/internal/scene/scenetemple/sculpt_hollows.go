package scenetemple

import (
	"context"
	"math"
	"slices"
	"sync/atomic"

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

// hollows is what the coats see of the whole sculpt from every texel of a bake (scenelook.Around): a texel's own surface from its field, the others from their triangles. It looks only where a coat asks, since few materials wear one that looks far.
type hollows struct {
	at      *scenepagoda.AtlasBake
	gpu     *scenepagoda.GPUTexels
	shader  *sceneclothedit2.SurfaceShader
	reaches []float64
	// near is the sculpt within each reach, far the distance in metres past which two looks are not neighbours on the surface.
	near []*scenehollow.Near
	far  float64
	step int
	side int
	// looks holds the looks taken at every step-th texel of every step-th row, those of one texel together.
	looks []keptLook
	found []place
}

// look is what one reach shows from a texel: the sky the other surfaces leave open, and for a reach of the coat's own the sky this surface leaves and its curvature.
type look struct{ others, self, curv float32 }

// keptLook is a look that rows of the bake running side by side share. Two that need it at once both take it, which gives the same.
type keptLook struct{ a, b atomic.Uint64 }

// taken marks a keptLook that holds one.
const taken = 1 << 63

func (k *keptLook) get() (look, bool) {
	b := k.b.Load()
	if b&taken == 0 {
		return look{}, false
	}
	a := k.a.Load()
	return look{math.Float32frombits(uint32(a >> 32)), math.Float32frombits(uint32(a)), math.Float32frombits(uint32(b))}, true
}

func (k *keptLook) put(l look) {
	k.a.Store(uint64(math.Float32bits(l.others))<<32 | uint64(math.Float32bits(l.self)))
	k.b.Store(taken | uint64(math.Float32bits(l.curv)))
}

// place is where a look was taken: the point, the way the surface faces there, the surface and the mesh it lies on, which is -1 for a texel that holds none.
type place struct {
	p, n      [3]float32
	tag, mesh int32
}

// newHollows is ready to look round from the texels of at, of which gpu holds those a GPU baked, as far as the coats of shader do, where 0 stands for usual. It is nil when none does.
func newHollows(ctx context.Context, f *sceneclothedit2.SculptField, at *scenepagoda.AtlasBake, gpu *scenepagoda.GPUTexels, shader *sceneclothedit2.SurfaceShader, usual float64) (*hollows, error) {
	reaches := shader.Reaches()
	if len(reaches) == 0 {
		return nil, nil
	}
	h := &hollows{at: at, gpu: gpu, shader: shader, reaches: reaches, near: make([]*scenehollow.Near, len(reaches))}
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
	h.looks, h.found = make([]keptLook, h.side*h.side*len(reaches)), make([]place, h.side*h.side)
	err := scenesculpt.ParallelCtx(ctx, h.side, func(gy int) {
		for gx := range h.side {
			p := &h.found[gy*h.side+gx]
			p.mesh = -1
			if t, ok := at.Place(gx*h.step, gy*h.step); ok {
				*p = place{single(t.Point), single(scenepagoda.BakeUnit(t.Normal)), t.Tag, int32(t.Tri.Mesh)}
			}
		}
	})
	return h, err
}

// hollowView reads hollows from one goroutine.
type hollowView struct {
	h    *hollows
	s    scenepagoda.Sampler
	need []bool
	out  []scenelook.Around
}

func (h *hollows) view() hollowView {
	if h == nil {
		return hollowView{}
	}
	return hollowView{h: h, need: make([]bool, len(h.reaches)), out: make([]scenelook.Around, 0, len(h.reaches))}
}

// look looks round as far as reach i from the texel t, where the detailed surface has the unit normal n.
func (v *hollowView) look(i int, t *scenepagoda.BakeTexel, n [3]float64) look {
	l := look{others: 1, self: 1}
	if m := v.h.near[i]; m != nil && !m.Alone(t.Point, t.Tag) {
		l.others = float32(m.Open(t.Point, scenepagoda.BakeUnit(v.h.at.NormalToSculpt(t.Normal)), t.Tag))
	}
	if r := v.h.reaches[i]; r > 0 {
		v.h.at.On(&v.s, t.Tag)
		l.self = float32(evalSculptAO(&v.s, t.Hit, n, r))
		l.curv = float32(sculptBend(&v.s, t.Hit, r/2))
	}
	return l
}

// grid is the look as far as reach i from the texel at (gx, gy) of the grid, which own is, with the unit normal n of the detailed surface, unless it is nil.
func (v *hollowView) grid(i, gx, gy int, own *scenepagoda.BakeTexel, n [3]float64) look {
	h := v.h
	k := &h.looks[(gy*h.side+gx)*len(h.reaches)+i]
	if l, ok := k.get(); ok {
		return l
	}
	if own != nil {
		l := v.look(i, own, n)
		k.put(l)
		return l
	}
	x, y := gx*h.step, gy*h.step
	t, _ := h.at.Place(x, y)
	if h.reaches[i] > 0 {
		o := y*h.at.Size + x
		if s, _ := h.gpu.At(o); s != nil {
			t.Hit, n = double(s.Hit), double(s.Normal)
			if h.gpu.Coarse(o) {
				h.at.On(&v.s, t.Tag)
				n = scenepagoda.BakeUnit(v.s.Shading(t.Hit))
			}
		} else {
			h.at.Settle(&v.s, &t)
			n = scenepagoda.BakeUnit(v.s.Shading(t.Hit))
		}
	}
	l := v.look(i, &t, n)
	k.put(l)
	return l
}

// at is what the coats see from texel (x, y) where the primitives hold the shares ground, by reach. The texel lies at t, where the detailed surface has the unit normal hn and leaves ao of the sky open. It is valid until the next call.
func (v *hollowView) at(x, y int, t *scenepagoda.BakeTexel, hn [3]float64, ao float64, ground []float64) []scenelook.Around {
	h := v.h
	if h == nil {
		return nil
	}
	h.shader.Sees(ground, v.need)
	if h.reaches[0] == 0 {
		// The maps show it everywhere.
		v.need[0] = true
	}
	v.out = v.out[:0]
	if !slices.Contains(v.need, true) {
		return v.out
	}
	facing := single(scenepagoda.BakeUnit(t.Normal))
	gx, gy := x/h.step, y/h.step
	fx, fy := float32(x%h.step)/float32(h.step), float32(y%h.step)/float32(h.step)
	var at [4][2]int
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
		at[n], w[n] = [2]int{cx, cy}, c
		sum += c
		n++
	}
	var own *scenepagoda.BakeTexel
	if x%h.step == 0 && y%h.step == 0 {
		own = t
	}
	for i, r := range h.reaches {
		if !v.need[i] {
			continue
		}
		var l look
		for k := range n {
			q := v.grid(i, at[k][0], at[k][1], own, hn)
			c := w[k] / sum
			l.others, l.self, l.curv = l.others+c*q.others, l.self+c*q.self, l.curv+c*q.curv
		}
		if n == 0 {
			l = v.look(i, t, hn)
		}
		a := scenelook.Around{Reach: r, Open: float64(l.others) * ao}
		if r > 0 {
			a.Open, a.Curv = float64(l.others)*float64(l.self), float64(l.curv)
		}
		v.out = append(v.out, a)
	}
	return v.out
}

func single(v [3]float64) [3]float32 {
	return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
}

func double(v [3]float32) [3]float64 {
	return [3]float64{float64(v[0]), float64(v[1]), float64(v[2])}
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
