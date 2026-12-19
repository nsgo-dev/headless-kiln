package faceart

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
)

// eyeKit is one eye of the kit: its fissure's rest margins in the world and the parts drawn on it.
type eyeKit struct {
	e            int
	upper, lower func(u float64) V2
	// upperPx is the fissure's top edge in concept pixels, which the lash strip's columns find their place on.
	upperPx, lowerPx []Pt
	inner, outer     V2
	y0, y1, hh, hw   float64 // the fissure's box bottom and top, half height and half width
	center           V3
	r                float64
	white, iris      int
	lash, low        int
	lashAnchor       []anchor
	lowAnchor        []anchor
	// fissure is the opening's outline in world X and Y, the upper margin then the lower back; whiteBall and irisBall are the white's and the iris's vertices on the eyeball before any is pushed under the skin; px is a concept pixel's size in the world.
	fissure             []V2
	whiteBall, irisBall []V3
	px                  float64
}

// anchor ties a strip vertex to the margin: the point at u on it, or a corner for a vertex past the fissure's end.
type anchor struct{ u float64 }

func (k *Kit) addEye(e int) error {
	f, fr, h := k.Face, k.Frame, k.Head
	ce := &f.Eyes[e]
	spec := h.Spec.Eyes[e]
	ek := &k.eyes[e]
	ek.e = e
	ek.upper, ek.lower = basebody.Polyline(spec.Upper), basebody.Polyline(spec.Lower)
	ek.upperPx, ek.lowerPx = ce.Upper, ce.Lower
	ek.inner, ek.outer = spec.Upper[0], spec.Upper[len(spec.Upper)-1]
	ek.y0, ek.y1 = math.Inf(1), math.Inf(-1)
	x0, x1 := math.Inf(1), math.Inf(-1)
	for _, p := range append(append([]V2{}, spec.Upper...), spec.Lower...) {
		ek.y0, ek.y1 = min(ek.y0, p[1]), max(ek.y1, p[1])
		x0, x1 = min(x0, p[0]), max(x1, p[0])
	}
	ek.hh, ek.hw = (ek.y1-ek.y0)/2, (x1-x0)/2
	ek.center, ek.r = h.EyeCenter[e], h.EyeRadius[e]
	px := fr.Scale()
	ek.px = px
	ek.fissure = append([]V2{}, spec.Upper...)
	for i := len(spec.Lower) - 2; i > 0; i-- {
		ek.fissure = append(ek.fissure, spec.Lower[i])
	}
	onBall := func(x, y, lift float64) (V3, V3) {
		dx, dy := x-ek.center[0], y-ek.center[1]
		if d := math.Hypot(dx, dy); d > 0.98*ek.r {
			dx, dy = dx*0.98*ek.r/d, dy*0.98*ek.r/d
		}
		z := ek.center[2] + math.Sqrt(ek.r*ek.r-dx*dx-dy*dy)
		n := norm3(V3{dx, dy, z - ek.center[2]})
		return add3(V3{ek.center[0] + dx, ek.center[1] + dy, z}, scale3(n, lift)), n
	}
	// The white: the fissure's box and a margin, on the eyeball, still with the head.
	{
		c := ce.Center()
		hwPx, hhPx := 0.5*ce.Width()+0.3*ce.Width(), (ek.hh/px)+0.3*ce.Width()
		p := Part{Name: eyeName(e, "white"), Layer: LayerWhite, cell: len(k.Cells)}
		k.Cells = append(k.Cells, Cell{Name: p.Name, Kind: cellWhite, Eye: e, Win: [4]float64{c.X - hwPx, c.Y - hhPx, c.X + hwPx, c.Y + hhPx}, K: eyeTexels})
		const cols, rows = 24, 16
		base := p.grid(cols, rows, func(i, j int) (V3, V3, V2) {
			s := Pt{lerp(c.X-hwPx, c.X+hwPx, float64(i)/cols), lerp(c.Y-hhPx, c.Y+hhPx, float64(j)/rows)}
			wp := fr.World(s)
			pos, n := onBall(wp[0], wp[1], 0)
			return pos, n, V2{s.X, s.Y}
		})
		p.bind(base, BoneHead)
		p.faceFront()
		ek.whiteBall = p.Pos
		p.Pos = ek.under(p.Pos, ek.fissure, whiteUnder, whiteMargin)
		ek.white = len(k.Parts)
		k.Parts = append(k.Parts, p)
	}
	// The iris: its ellipse and a margin, on the eyeball just above the white, following the eye's joint.
	{
		ir := ce.Iris
		rx, ry := 1.12*ir.RX, 1.12*ir.RY
		bone := BoneEyeRight
		if e == 1 {
			bone = BoneEyeLeft
		}
		p := Part{Name: eyeName(e, "iris"), Layer: LayerIris, cell: len(k.Cells)}
		k.Cells = append(k.Cells, Cell{Name: p.Name, Kind: cellIris, Eye: e, Win: [4]float64{ir.C.X - rx, ir.C.Y - ry, ir.C.X + rx, ir.C.Y + ry}, K: eyeTexels})
		const cols, rows = 20, 20
		base := p.grid(cols, rows, func(i, j int) (V3, V3, V2) {
			s := Pt{lerp(ir.C.X-rx, ir.C.X+rx, float64(i)/cols), lerp(ir.C.Y-ry, ir.C.Y+ry, float64(j)/rows)}
			wp := fr.World(s)
			pos, n := onBall(wp[0], wp[1], irisLift)
			return pos, n, V2{s.X, s.Y}
		})
		p.bind(base, bone)
		p.faceFront()
		ek.irisBall = p.Pos
		p.Pos = ek.under(p.Pos, ek.fissure, irisUnder, irisMargin)
		ek.iris = len(k.Parts)
		k.Parts = append(k.Parts, p)
	}
	// The upper lash line: a strip from just inside the fissure's top edge to past the lashes' tips, from the inner corner out past the wing, riding on the upper margin.
	{
		maxLash := 0.0
		for _, t := range ce.Lash {
			maxLash = max(maxLash, t)
		}
		dir := 1.0
		if ce.Outer.X < ce.Inner.X {
			dir = -1
		}
		xs := ce.Inner.X - dir*2
		xe := ce.Wing.X + dir*3
		if dir*(xe-ce.Outer.X) < 3 {
			xe = ce.Outer.X + dir*3
		}
		top := func(x float64) float64 {
			y := math.Inf(1)
			for i, q := range ce.Upper {
				if math.Abs(q.X-x) < 3 {
					y = min(y, q.Y-ce.Lash[i])
				}
			}
			if math.IsInf(y, 1) {
				y = math.Min(ce.Wing.Y, ce.Outer.Y) - 2
			}
			return y - maxLash*0.35 - 3
		}
		bottom := func(x float64) float64 {
			y := math.Inf(-1)
			for _, q := range ce.Upper {
				if math.Abs(q.X-x) < 3 {
					y = max(y, q.Y)
				}
			}
			if math.IsInf(y, -1) {
				y = math.Max(ce.Wing.Y, ce.Outer.Y) + 2
			}
			return y + 1.5
		}
		p := Part{Name: eyeName(e, "lashes"), Layer: LayerLines}
		const cols, rows = 40, 4
		ek.lashAnchor = nil
		base := p.grid(cols, rows, func(i, j int) (V3, V3, V2) {
			x := lerp(xs, xe, float64(i)/cols)
			y := lerp(bottom(x), top(x), float64(j)/rows)
			s := Pt{x, y}
			wp := fr.World(s)
			pos, n := k.skinAt(wp[0], wp[1])
			ek.lashAnchor = append(ek.lashAnchor, anchor{ek.anchorU(x, true)})
			return add3(pos, scale3(n, lashLift)), n, V2{s.X, s.Y}
		})
		p.bind(base, BoneHead)
		// The lower lash line.
		maxLow := 0.0
		for _, t := range ce.LowerLash {
			maxLow = max(maxLow, t)
		}
		// The lower lash hint is drawn on every eye, whether or not the concept draws a lower lid line.
		maxLow = max(maxLow, lowerHint*ce.Width())
		{
			ek.lowAnchor = nil
			first := len(p.Pos)
			lx0, lx1 := ce.Inner.X-dir*1, ce.Outer.X+dir*2
			// The strip's near edge lies above the margin's highest point nearby and its far edge below its lowest, so it covers the line where the margin runs steep.
			below := func(x float64, far bool) float64 {
				lo, hi := math.Inf(-1), math.Inf(1)
				for i, q := range ce.Lower {
					if math.Abs(q.X-x) < 3 {
						lo, hi = max(lo, q.Y+ce.LowerLash[i]), min(hi, q.Y)
					}
				}
				if math.IsInf(lo, -1) {
					lo, hi = ce.Outer.Y, ce.Outer.Y
				}
				if far {
					return lo + maxLow*0.5 + 2
				}
				return hi - 1.5
			}
			p.grid(cols, 2, func(i, j int) (V3, V3, V2) {
				x := lerp(lx0, lx1, float64(i)/cols)
				y := lerp(below(x, false), below(x, true), float64(j)/2)
				s := Pt{x, y}
				wp := fr.World(s)
				pos, n := k.skinAt(wp[0], wp[1])
				ek.lowAnchor = append(ek.lowAnchor, anchor{ek.anchorU(x, false)})
				return add3(pos, scale3(n, lashLift)), n, V2{s.X, s.Y}
			})
			p.bind(first, BoneHead)
		}
		p.cell = len(k.Cells)
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, s := range p.src {
			x0, y0, x1, y1 = min(x0, s[0]), min(y0, s[1]), max(x1, s[0]), max(y1, s[1])
		}
		k.Cells = append(k.Cells, Cell{Name: p.Name, Kind: cellLashes, Eye: e, Win: [4]float64{x0, y0, x1, y1}, K: eyeTexels})
		p.faceFront()
		ek.lash = len(k.Parts)
		k.Parts = append(k.Parts, p)
	}
	return nil
}

func eyeName(e int, what string) string {
	if e == 0 {
		return "eyeRight_" + what
	}
	return "eyeLeft_" + what
}

// anchorU is the place along the upper (or lower) margin of the point above x in concept pixels, 0 or 1 past the corners.
func (ek *eyeKit) anchorU(x float64, upper bool) float64 {
	ps := ek.lowerPx
	if upper {
		ps = ek.upperPx
	}
	in, out := ps[0].X, ps[len(ps)-1].X
	t := (x - in) / (out - in)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	// Arc length along the polyline to the first point at x.
	total, at := 0.0, -1.0
	for i := 1; i < len(ps); i++ {
		seg := math.Hypot(ps[i].X-ps[i-1].X, ps[i].Y-ps[i-1].Y)
		if at < 0 && (ps[i].X-x)*(ps[i-1].X-x) <= 0 && ps[i].X != ps[i-1].X {
			at = total + seg*(x-ps[i-1].X)/(ps[i].X-ps[i-1].X)
		}
		total += seg
	}
	if at < 0 || total == 0 {
		return t
	}
	return at / total
}

// lids is the template's lid pose for state l, nil where the lids stay.
func (ek *eyeKit) lids(l Lids) basebody.Lid {
	if l.Close == 0 {
		return basebody.Lid{}
	}
	in, out := ek.inner, ek.outer
	meet := func(x float64) float64 {
		s := min(max((x-in[0])/(out[0]-in[0]), 0), 1)
		taper := math.Sqrt(math.Sin(math.Pi * s))
		corner := lerp(in[1], out[1], s)
		base := ek.y0 + l.At*(ek.y1-ek.y0)
		return corner + taper*(base-corner+l.Arc*ek.hh*math.Sin(math.Pi*s)+l.Tilt*ek.hh*(s-0.5))
	}
	var lid basebody.Lid
	lid.Upper = func(u float64) V2 {
		p := ek.upper(u)
		return V2{p[0], p[1] + l.Close*(meet(p[0])-p[1])}
	}
	if l.Lower != 0 {
		lid.Lower = func(u float64) V2 {
			p := ek.lower(u)
			return V2{p[0], p[1] + l.Close*l.Lower*(meet(p[0])-p[1])}
		}
	}
	return lid
}

// strip moves a lash strip's vertices, rest, by their anchors' margin's move under lid, which has shut the eye shut of the way: each column rides its margin point, kept off the skin where it lands.
func (k *Kit) strip(ek *eyeKit, rest []V3, anchors []anchor, lid basebody.Lid, shut float64, upper bool) []V3 {
	out := append([]V3(nil), rest...)
	move, from := lid.Upper, ek.upper
	if !upper {
		move, from = lid.Lower, ek.lower
	}
	if move == nil {
		return out
	}
	// A shut eye's line is drawn thinner than its open lashes: the strip narrows toward its margin as the lid closes.
	// The lower lash line, which a shut eye's single line replaces, narrows to nothing.
	thin := 1 - min(max(shut, 0), 1)
	if upper {
		thin = 1 - closedThin*min(max(shut, 0), 1)
	}
	dir := math.Copysign(1, ek.outer[0]-ek.inner[0])
	for v, a := range anchors {
		to, at := move(a.u), from(a.u)
		p := rest[v]
		x, y := p[0]+to[0]-at[0], to[1]+(p[1]-at[1])*thin
		// The wing past the outer corner folds into it as the eye shuts, so a shut eye's line ends at the corner rather than flicking up from it.
		if upper && dir*(p[0]-ek.outer[0]) > 0 {
			f := 1 - wingFold*min(max(shut, 0), 1)
			x, y = ek.outer[0]+(x-ek.outer[0])*f, ek.outer[1]+(y-ek.outer[1])*f
		}
		s0, _ := k.skinAt(p[0], p[1])
		s1, _ := k.skinAt(x, y)
		out[v] = V3{x, y, p[2] + s1[2] - s0[2]}
	}
	return out
}

// closedThin is how much of its width the upper lash strip loses when the eye is shut, and wingFold how much of its reach past the outer corner.
const (
	closedThin = 0.15
	wingFold   = 0.8
)

// How far back the white's and the iris's vertices lying outside the opening go, so no part of the eyeball shows through the skin around it, where the lids' facets cut under the eyeball's curve; and the margins outside the opening, in concept pixels, within which a vertex stays where it is, so what pushing back slopes lies under the skin. The iris's is wider: its triangles that slope back would fall behind the white, which would show in notches along the lid.
const (
	whiteUnder  = 0.008
	irisUnder   = 0.008
	whiteMargin = 0.8
	irisMargin  = 1.6
)

// under is pos with every point lying more than margin concept pixels outside opening, an eye's opening's outline, seen from the front, moved back by depth.
func (ek *eyeKit) under(pos []V3, opening []V2, depth, margin float64) []V3 {
	out := make([]V3, len(pos))
	m := margin * ek.px
	for v, p := range pos {
		out[v] = p
		if q := (V2{p[0], p[1]}); !inPoly(opening, q) && polyDist(opening, q) > m {
			out[v][2] -= depth
		}
	}
	return out
}

// inPoly reports whether q lies inside the closed polygon ps.
func inPoly(ps []V2, q V2) bool {
	in := false
	for i, j := 0, len(ps)-1; i < len(ps); j, i = i, i+1 {
		a, b := ps[i], ps[j]
		if (a[1] > q[1]) != (b[1] > q[1]) && q[0] < a[0]+(q[1]-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
			in = !in
		}
	}
	return in
}

// polyDist is q's distance to the closed polygon ps's outline.
func polyDist(ps []V2, q V2) float64 {
	d := math.Inf(1)
	for i, j := 0, len(ps)-1; i < len(ps); j, i = i, i+1 {
		a, b := ps[j], ps[i]
		ab := V2{b[0] - a[0], b[1] - a[1]}
		l2 := ab[0]*ab[0] + ab[1]*ab[1]
		t := 0.0
		if l2 > 0 {
			t = min(max(((q[0]-a[0])*ab[0]+(q[1]-a[1])*ab[1])/l2, 0), 1)
		}
		d = min(d, math.Hypot(q[0]-a[0]-t*ab[0], q[1]-a[1]-t*ab[1]))
	}
	return d
}

// opening is the eye's opening's outline with its lids posed by lid, in world X and Y.
func (ek *eyeKit) opening(lid basebody.Lid) []V2 {
	if lid.Upper == nil && lid.Lower == nil {
		return ek.fissure
	}
	up, lo := ek.upper, ek.lower
	if lid.Upper != nil {
		up = lid.Upper
	}
	if lid.Lower != nil {
		lo = lid.Lower
	}
	const n = 32
	var out []V2
	for i := 0; i <= n; i++ {
		out = append(out, up(float64(i)/n))
	}
	for i := n - 1; i > 0; i-- {
		out = append(out, lo(float64(i)/n))
	}
	return out
}

// sinkDepth is how far toward the eyeball's centre, in radii, a shut eye's parts sink.
const sinkDepth = 0.6

// sink pulls eye part points toward the eyeball's centre as the lids close by c, deepest when shut.
func (ek *eyeKit) sink(pos []V3, c float64) []V3 {
	out := make([]V3, len(pos))
	f := 1 - sinkDepth*c*c
	for v, p := range pos {
		out[v] = add3(ek.center, scale3(sub3(p, ek.center), f))
	}
	return out
}

// eyeLook turns eye part points about the eyeball's centre by look, in the eye's half widths across and half heights up, after growing them about the iris's centre by grow.
func (ek *eyeKit) eyeLook(rest []V3, look [2]float64, grow float64, iris V2) []V3 {
	out := append([]V3(nil), rest...)
	if look == [2]float64{} && grow == 0 {
		return out
	}
	c, r := ek.center, ek.r
	yaw := math.Asin(min(max(look[0]*ek.hw/r, -0.9), 0.9))
	pitch := math.Asin(min(max(look[1]*ek.hh/r, -0.9), 0.9))
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	for v, p := range rest {
		d := sub3(p, c)
		lift := len3(d) - r
		if grow != 0 {
			x := iris[0] + (p[0]-iris[0])*(1+grow) - c[0]
			y := iris[1] + (p[1]-iris[1])*(1+grow) - c[1]
			rr := r + lift
			z := math.Sqrt(max(rr*rr-x*x-y*y, 0))
			d = V3{x, y, z}
		}
		// Pitch about X, then yaw about Y.
		d = V3{d[0], d[1]*cp + d[2]*sp, -d[1]*sp + d[2]*cp}
		d = V3{d[0]*cy + d[2]*sy, d[1], -d[0]*sy + d[2]*cy}
		out[v] = add3(c, d)
	}
	return out
}
