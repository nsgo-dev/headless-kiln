package scenepiece

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// seedShift is how far off the middle of its outline a piece started to grow, in half the outline's size, and seedWay where to: up, and back from the front, +Z, as the scutes of a shell did.
const seedShift = .5

var seedWay = [3]float64{0, .86, -.5}

// growth is how a piece grew: from seed on its outline, whose copies round it its rings are, and wide, how far the middle lies in from the rim, in metres.
type growth struct {
	seed [2]float64
	wide float64
}

// Measure finds how the pieces cut from an outline grew whose material mat tells, which Inset then places points by.
func (s *Set) Measure(mat func(int) bool) {
	if s == nil {
		return
	}
	for i, k := range s.of {
		if cp := &s.prims[i]; k >= 0 && cp.Panel != nil && mat(cp.Mat) {
			s.list[k].grew = grow(cp)
		}
	}
}

func grow(cp *scenesculpt.CompiledPrim) *growth {
	g := &growth{wide: cp.Inradius()}
	if !(g.wide > 0) {
		return nil
	}
	r := rival{cp: cp, flip: -1}
	lo, hi := r.span()
	mid := [2]float64{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2}
	var to [2]float64
	at := r.place(mid[0], mid[1])
	for a := range to {
		q := mid
		q[a] += (hi[a] - lo[a]) / 8
		along := scenecore3.Sub3(r.place(q[0], q[1]), at)
		to[a] = seedShift * (hi[a] - lo[a]) / 2 * scenecore3.Dot3(seedWay, along) / max(scenesculpt.Norm3(along), 1e-12)
	}
	// It stays well inside an outline that is no rectangle.
	for t := 1.0; t >= 0; t -= .125 {
		g.seed = [2]float64{mid[0] + t*to[0], mid[1] + t*to[1]}
		if in, _ := cp.Inset(r.place(g.seed[0], g.seed[1])); in > .45*g.wide {
			break
		}
	}
	return g
}

// out is how far the outline poly lies from g's seed towards uv, and how far uv itself.
func (g *growth) out(poly [][2]float64, uv [2]float64) (rim, at float64) {
	dx, dy := uv[0]-g.seed[0], uv[1]-g.seed[1]
	at = math.Hypot(dx, dy)
	if at < 1e-12 {
		return 0, 0
	}
	dx, dy = dx/at, dy/at
	for k, b := range poly {
		a := poly[(k+len(poly)-1)%len(poly)]
		// Where the ray meets the side from a to b.
		ex, ey := b[0]-a[0], b[1]-a[1]
		det := ex*dy - ey*dx
		if det == 0 {
			continue
		}
		ax, ay := a[0]-g.seed[0], a[1]-g.seed[1]
		if t := (dx*ay - dy*ax) / det; t >= -1e-9 && t <= 1+1e-9 {
			rim = max(rim, (ex*ay-ey*ax)/det)
		}
	}
	return rim, at
}

// Inset is where the point p of primitive i, a piece, lies within its outline: nothing where that was not measured.
func (s *Set) Inset(i int, p [3]float64) scenelook.Inset {
	pc, cp := &s.list[s.of[i]], &s.prims[i]
	g := pc.grew
	if g == nil {
		return scenelook.Inset{}
	}
	flip := -1
	if a := pc.mirror; a >= 0 {
		r := p
		r[a] = -r[a]
		if scenesculpt.EvalPrim(cp, r[0], r[1], r[2]) < scenesculpt.EvalPrim(cp, p[0], p[1], p[2]) {
			p, flip = r, a
		}
	}
	in := scenelook.Inset{At: 1, Wide: g.wide, Mid: g.wide}
	share := func(q [3]float64) float64 {
		rim, at := g.out(cp.Panel.Poly, cp.Flat(q))
		if rim <= 0 {
			return 1
		}
		in.Wide = rim * cp.Panel.Scale
		return 1 - at/rim
	}
	h := 1e-3 * g.wide
	for a := range in.Toward {
		b, c := p, p
		b[a] += h
		c[a] -= h
		in.Toward[a] = (share(b) - share(c)) / (2 * h)
	}
	in.At = share(p)
	if flip >= 0 {
		in.Toward[flip] = -in.Toward[flip]
	}
	return in
}
