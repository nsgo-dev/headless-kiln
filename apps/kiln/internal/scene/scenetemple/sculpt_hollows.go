package scenetemple

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenehollow"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sculptkeep"
)

const (
	// hollowStep is the most texels apart a bake looks round, and hollowLooks how many looks it takes over the shortest reach at least; between two of them it interpolates.
	hollowStep  = 16
	hollowLooks = 3
	// hollowFine is how many times closer it looks beside the borders of the atlas's charts. There some of the places around a texel lie on no chart or on another, and what the rest see would stand for a whole cell of the grid, so that a coat would end along the edges of the triangles the border runs by.
	hollowFine = 4
)

// hollows is what the coats see of the whole sculpt from every texel of a bake (scenelook.Around): a texel's own surface from its field, the others from their triangles. It looks only where a coat asks, since few materials wear one that looks far.
type hollows struct {
	at      *scenepagoda.AtlasBake
	gpu     *scenepagoda.GPUTexels
	shader  *sceneclothedit2.SurfaceShader
	reaches []float64
	// near is the sculpt within each reach, nil for one without other surfaces, far the distance in metres past which two looks are not neighbours on the surface.
	near func() []*scenehollow.Near
	far  float64
	step int
	side int
	// grooves is set for a look at seams no wider than the one reach, where the feathers of one plumage stand beside each other too.
	grooves bool
	// looks holds the looks taken at every step-th texel of every step-th row, those of one texel together.
	looks []keptLook
	found []place
	// fine looks hollowFine times closer, for the texels beside a border, nil where this one already looks close enough.
	fine *hollows
	// fresh is set once a look was taken that no earlier bake left.
	fresh atomic.Bool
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

// place is where a look was taken: the point, the way the surface faces there, the surface and the mesh it lies on, which is -1 for a texel that holds none, and the texel's sculptkeep.Place.
type place struct {
	p, n      [3]float32
	tag, mesh int32
	key       uint64
	// hit and normal are the detailed surface as an earlier bake measured it, when was is set.
	hit, normal [3]float64
	was         bool
}

// newGrooves is ready to look for what stands close beside the texels of at, no further off than a groove is wide or than a few texels (scenelook.Around.Groove). The rest is as for newHollows.
func newGrooves(ctx context.Context, f *sceneclothedit2.SculptField, at *scenepagoda.AtlasBake, gpu *scenepagoda.GPUTexels, kept *sculptkeep.Texels, shader *sceneclothedit2.SurfaceShader) (*hollows, error) {
	return lookRound(ctx, f, &hollows{at: at, gpu: gpu, shader: shader, reaches: []float64{max(scenelook.GrooveReach(f.Span()), 2.5*at.TexelSize())}, grooves: true}, kept, 0)
}

// newHollows is ready to look round from the texels of at, of which gpu holds those a GPU baked and kept those an earlier bake left, as far as the coats of shader do, where 0 stands for usual. It is nil when none does.
func newHollows(ctx context.Context, f *sceneclothedit2.SculptField, at *scenepagoda.AtlasBake, gpu *scenepagoda.GPUTexels, kept *sculptkeep.Texels, shader *sceneclothedit2.SurfaceShader, usual float64) (*hollows, error) {
	reaches := shader.Reaches()
	if len(reaches) == 0 {
		return nil, nil
	}
	return lookRound(ctx, f, &hollows{at: at, gpu: gpu, shader: shader, reaches: reaches}, kept, usual)
}

// finer is h.fine, nil for a nil h.
func (h *hollows) finer() *hollows {
	if h == nil {
		return nil
	}
	return h.fine
}

// lookRound readies h, which has its reaches.
func lookRound(ctx context.Context, f *sceneclothedit2.SculptField, h *hollows, kept *sculptkeep.Texels, usual float64) (*hollows, error) {
	at, reaches := h.at, h.reaches
	shortest := math.Inf(1)
	for _, r := range reaches {
		if r == 0 {
			r = usual
		}
		shortest = min(shortest, r)
	}
	texel := at.TexelSize()
	h.step = int(min(hollowStep, max(1, shortest/(hollowLooks*max(texel, 1e-9)))))
	h.near = sync.OnceValue(func() []*scenehollow.Near {
		near := make([]*scenehollow.Near, len(reaches))
		if f.HasShells() {
			m := scenehollow.New(at.Pieces())
			for i, r := range reaches {
				if r == 0 {
					r = usual
				}
				near[i] = m.Within(r)
			}
		}
		return near
	})
	if h.step > hollowFine && !h.grooves {
		h.fine = &hollows{at: h.at, gpu: h.gpu, shader: h.shader, reaches: h.reaches, near: h.near, step: (h.step + hollowFine/2) / hollowFine}
		if err := h.fine.places(ctx, kept); err != nil {
			return nil, err
		}
	}
	return h, h.places(ctx, kept)
}

// places finds where the looks of h, which has its step, are taken.
func (h *hollows) places(ctx context.Context, kept *sculptkeep.Texels) error {
	at := h.at
	h.side = (at.Size + h.step - 1) / h.step
	h.far = 3 * float64(h.step) * at.TexelSize()
	h.looks, h.found = make([]keptLook, h.side*h.side*len(h.reaches)), make([]place, h.side*h.side)
	return scenesculpt.ParallelCtx(ctx, h.side, func(gy int) {
		row := kept.Row(gy * h.step)
		for gx := range h.side {
			p := &h.found[gy*h.side+gx]
			p.mesh = -1
			if t, ok := at.Place(gx*h.step, gy*h.step); ok {
				*p = place{p: single(t.Point), n: single(scenepagoda.BakeUnit(t.Normal)), tag: t.Tag, mesh: int32(t.Tri.Mesh), key: sculptkeep.Place(t.Tag, t.Point, t.Normal)}
				var b sculptkeep.Texel
				if b, p.was = row.Find(gx*h.step, p.key); p.was {
					p.hit, p.normal = b.Hit, b.Normal
				}
			}
		}
	})
}

// lookBytes is the length of a look as bytes writes it: where it lies among the looks, the place it was taken from, and the look.
const lookBytes = 4 + 8 + 3*4

// keptAs names the looks for the next bake of the texels measured: what they depend on besides is every triangle of the sculpt and how far they reach.
func (h *hollows) keptAs(measured string, usual float64) string {
	sum := sha256.New()
	var b []byte
	for mi := range h.at.Meshes {
		m := &h.at.Meshes[mi]
		b = b[:0]
		for i, p := range m.Positions {
			for _, v := range [3]float32{p.X, p.Y, p.Z} {
				if v == 0 {
					// Surfaces an earlier build kept come back without the sign of a zero.
					v = 0
				}
				b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
			}
			b = binary.LittleEndian.AppendUint32(b, uint32(h.at.Tag(mi, i)))
		}
		for _, i := range m.Indices {
			b = binary.LittleEndian.AppendUint32(b, i)
		}
		fmt.Fprintf(sum, "%d %d ", len(m.Positions), len(m.Indices))
		sum.Write(b)
	}
	what := "views"
	if h.grooves {
		what = "grooves"
	}
	return fmt.Sprintf("%s %s %x %d %x %x", measured, what, sum.Sum(nil), h.step, usual, h.reaches)
}

// allLooks is the looks of one bake, those of the coats, those at the seams and those of the coats beside the borders of the charts, kept together as a store holds one thing for a bake. Each may be nil.
type allLooks [3]*hollows

// keptAs is hollows.keptAs for all of them, and empty when there is none.
func (a allLooks) keptAs(measured string, usual float64) (as string) {
	for _, h := range a {
		if h != nil {
			as += h.keptAs(measured, usual) + "\n"
		}
	}
	return as
}

// fresh reports whether any look was taken that no earlier bake left.
func (a allLooks) fresh() bool {
	return slices.ContainsFunc(a[:], func(h *hollows) bool { return h != nil && h.fresh.Load() })
}

// bytes is the looks of each after their length.
func (a allLooks) bytes() (all []byte) {
	for _, h := range a {
		if h != nil {
			b := h.bytes()
			all = append(binary.LittleEndian.AppendUint64(all, uint64(len(b))), b...)
		}
	}
	return all
}

// takeUp takes the looks that bytes wrote.
func (a allLooks) takeUp(b []byte) {
	for _, h := range a {
		if h == nil {
			continue
		}
		if len(b) < 8 || uint64(len(b)-8) < binary.LittleEndian.Uint64(b) {
			return
		}
		n := binary.LittleEndian.Uint64(b)
		h.takeUp(b[8 : 8+n])
		b = b[8+n:]
	}
}

// bytes is every look that was taken or taken up.
func (h *hollows) bytes() []byte {
	var b []byte
	for i := range h.looks {
		if l, ok := h.looks[i].get(); ok {
			b = binary.LittleEndian.AppendUint32(b, uint32(i))
			b = binary.LittleEndian.AppendUint64(b, h.found[i/len(h.reaches)].key)
			for _, v := range [3]float32{l.others, l.self, l.curv} {
				b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
			}
		}
	}
	return b
}

// takeUp takes the looks that bytes wrote, those whose place still is where it was.
func (h *hollows) takeUp(b []byte) {
	if len(b)%lookBytes != 0 {
		return
	}
	for ; len(b) > 0; b = b[lookBytes:] {
		i := int(binary.LittleEndian.Uint32(b))
		if i >= len(h.looks) {
			return
		}
		if p := &h.found[i/len(h.reaches)]; p.mesh < 0 || p.key != binary.LittleEndian.Uint64(b[4:]) {
			continue
		}
		v := func(k int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[12+4*k:])) }
		h.looks[i].put(look{v(0), v(1), v(2)})
	}
}

// hollowView reads hollows from one goroutine.
type hollowView struct {
	h *hollows
	// fine is the view of h.fine, nil without one.
	fine *hollowView
	s    scenepagoda.Sampler
	need []bool
	out  []scenelook.Around
}

func (h *hollows) view() hollowView {
	if h == nil {
		return hollowView{}
	}
	v := hollowView{h: h, need: make([]bool, len(h.reaches)), out: make([]scenelook.Around, 0, len(h.reaches))}
	if h.fine != nil {
		fine := h.fine.view()
		v.fine = &fine
	}
	return v
}

// look looks round as far as reach i from the texel t, where the detailed surface has the unit normal n.
func (v *hollowView) look(i int, t *scenepagoda.BakeTexel, n [3]float64) look {
	l := look{others: 1, self: 1}
	if m := v.h.near()[i]; m != nil && !m.Alone(t.Point, t.Tag) {
		// The normal is the surface's. A triangle that lies across a rim has one of its own, and its coat would end at its sides.
		out := n
		if v.h.at.On(&v.s, t.Tag); v.s.Own() != nil {
			out = scenepagoda.BakeUnit(v.h.at.NormalToSculpt(t.Normal))
		}
		l.others = float32(m.Open(t.Point, out, t.Tag))
	}
	if r := v.h.reaches[i]; r > 0 {
		v.h.at.On(&v.s, t.Tag)
		if v.h.grooves {
			if own := v.s.Own(); own != nil {
				l.self = float32(1 - own.Beside(t.Point, scenepagoda.BakeUnit(v.h.at.NormalToSculpt(t.Normal)), r))
				return l
			}
			// What a straight inner corner hides is a groove already.
			l.self = float32(max(0, 1-1.7*(1-evalSculptAO(&v.s, t.Hit, n, r))))
			return l
		}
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
	h.fresh.Store(true)
	if own != nil {
		l := v.look(i, own, n)
		k.put(l)
		return l
	}
	x, y := gx*h.step, gy*h.step
	t, _ := h.at.Place(x, y)
	o := y*h.at.Size + x
	if s, _ := h.gpu.At(o); s != nil {
		t.Hit, n = double(s.Hit), double(s.Normal)
		if h.gpu.Coarse(o) {
			h.at.On(&v.s, t.Tag)
			n = scenepagoda.BakeUnit(v.s.Shading(t.Hit))
		}
	} else {
		p := &h.found[gy*h.side+gx]
		if h.at.On(&v.s, t.Tag); p.was && v.s.Own() == nil {
			t.Hit, n = p.hit, p.normal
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
	if h.grooves {
		v.need[0] = h.shader.Grooves(ground)
	} else if h.shader.Sees(ground, v.need); h.reaches[0] == 0 {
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
	n, sum, border := 0, float32(0), false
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
		if c == 0 {
			continue
		}
		if cx >= h.side || cy >= h.side {
			border = true
			continue
		}
		p := &h.found[cy*h.side+cx]
		// The other side of a feather lies next to this one, in the atlas too.
		if p.mesh != int32(t.Tri.Mesh) || p.tag != t.Tag || p.n[0]*facing[0]+p.n[1]*facing[1]+p.n[2]*facing[2] < 0.5 || scenesculpt.Norm3(scenecore3.Sub3(t.Point, [3]float64{float64(p.p[0]), float64(p.p[1]), float64(p.p[2])})) > h.far {
			border = true
			continue
		}
		at[n], w[n] = [2]int{cx, cy}, c
		sum += c
		n++
	}
	border = false
	if border && v.fine != nil {
		return v.fine.at(x, y, t, hn, ao, ground)
	}
	if border && !h.grooves {
		// Even the closer looks around lie on other charts in part, so this texel looks for itself.
		n = 0
	}
	var own *scenepagoda.BakeTexel
	if x%h.step == 0 && y%h.step == 0 {
		// A feather's texels have normals of their own, while those around look by its surface's.
		if h.at.On(&v.s, t.Tag); v.s.Own() == nil {
			own = t
		}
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
