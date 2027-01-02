package scenesculpt

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadhand"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
)

// A panel is a thin sheet cut from a 2D outline, for cloth such as collars, sashes, capes and tabards. Its outline is a closed polygon in (u, v) metres, each corner optionally rounded by a third value, its radius. Flat, u runs along the panel's X, v along its Y and the sheet is thickness thick along Z, about pos and turned by rot. With folds it hangs from its upper edge in folds, and hem adds a strip over its outline. With wrap, a meridian of [r, y] points, the sheet instead lies on the surface the meridian sweeps about the panel's Y axis, its depth (Z) scaled by aspect: v is the distance along the meridian from its first point, u the distance around at that radius, from 0 at +Z, so an outline drawn flat bends over shoulders or flares into a skirt. The rim is rounded by half the thickness.

// Panel limits: the corners of an outline and the points of a wrap.
const (
	SculptPanelMaxPoints = 256
	sculptPanelArcSegs   = 8
)

// compiledPanel is a panel in its own frame: the outline after rounding (counter-clockwise), the half-thickness, the meridian when it wraps, the depth scale, the local box it fills, and lip, the depth scale's shrinking of distances. reach is the meridian run on over the outline's v range, the curve every point of a wrapped sheet lies within half of.
type compiledPanel struct {
	Poly   [][2]float64 `json:"-" yaml:"-" xml:"-"`
	half   float64
	Wrap   [][2]float64 `json:"-" yaml:"-" xml:"-"`
	wcum   []float64
	reach  [][2]float64
	aspect float64
	Lo, Hi [3]float64 `json:"-" yaml:"-" xml:"-"`
	Lip    float64
	// scale is a repeated copy's scale.
	Scale float64 `json:"-" yaml:"-" xml:"-"`
	// body is the solid a conforming panel lies on (sculpt_conform.go), nil for none, and roll the radius of the bead its rim rolls into, 0 for none.
	Body *PanelBody `json:"-" yaml:"-" xml:"-"`
	roll float64
	// skirt is how far the solid of a cover's plate goes on along the normal under its sheet, whose rim keeps its rounding: negative where the underside is at negative offsets, 0 for none.
	skirt float64
	// narrow tells a small piece of a wide wrap, such as a plate of a cover.
	narrow bool
	// pleats are the folds the sheet is laid in, nil for none, and hem how wide it is when it is only the turned edge of another panel, standing out of that one's faces by rise, 0 for a whole sheet.
	pleats    *pleats
	hem, rise float64
}

// Deepen has the panel's solid go on by, in its frame's units, on its underside, which is the side towards the axis when it wraps up the way a cover's plates do.
func (pn *compiledPanel) Deepen(by float64) {
	if pn.skirt = -by; pn.Wrap != nil {
		pn.skirt = by
	}
	pn.Bounds()
}

// Skirted reports whether the primitive is a plate that closes the space under it.
func (cp *CompiledPrim) Skirted() bool { return cp.Panel != nil && cp.Panel.skirt != 0 }

// Narrow fits the panel's box to what it fills of its wrap, which for a small piece of a wide one is far less than the pad of a sheet that goes all the way round.
func (pn *compiledPanel) Narrow() {
	pn.narrow = true
	pn.Bounds()
}

// compilePanel validates a panel primitive's outline, thickness, wrap and aspect.
func CompilePanel(field func(parts ...any) string, p *SculptPrimitive) (*compiledPanel, error) {
	n := len(p.Outline)
	if n < 3 || n > SculptPanelMaxPoints {
		return nil, SculptFieldErrFix(field("outline"), "give the outline's corners as [u, v] or [u, v, radius]", "a panel's outline needs 3 to %d corners, got %d", SculptPanelMaxPoints, n)
	}
	verts := make([][2]float64, n)
	radii := make([]float64, n)
	for k, c := range p.Outline {
		if len(c) != 2 && len(c) != 3 {
			return nil, SculptFieldErrFix(field("outline", k), "write [u, v] or [u, v, radius]", "a corner has 2 or 3 numbers, got %d", len(c))
		}
		if err := CheckFinite(field("outline", k), c...); err != nil {
			return nil, err
		}
		verts[k] = [2]float64{c[0], c[1]}
		if len(c) == 3 {
			if c[2] < 0 {
				return nil, SculptFieldErr(field("outline", k, 2), "a corner radius must be non-negative, got %v", c[2])
			}
			radii[k] = c[2]
		}
	}
	if err := CheckFinite(field("thickness"), p.Thickness); err != nil {
		return nil, err
	}
	if p.Thickness <= 0 {
		return nil, SculptFieldErrFix(field("thickness"), "set thickness, the sheet's thickness in metres", "a panel needs a positive thickness, got %v", p.Thickness)
	}
	area := 0.0
	for k := range verts {
		a, b := verts[k], verts[(k+1)%n]
		area += a[0]*b[1] - b[0]*a[1]
	}
	if math.Abs(area) < 1e-12 {
		return nil, SculptFieldErr(field("outline"), "the outline encloses no area")
	}
	if area < 0 {
		// Corners clockwise: reverse them, so rounding knows which side is inside.
		for a, b := 0, n-1; a < b; a, b = a+1, b-1 {
			verts[a], verts[b] = verts[b], verts[a]
			radii[a], radii[b] = radii[b], radii[a]
		}
	}
	poly, err := roundPolygon(field, verts, radii, area < 0)
	if err != nil {
		return nil, err
	}
	pn := &compiledPanel{Poly: poly, half: p.Thickness / 2, aspect: 1, Lip: 1, Scale: 1, roll: p.Roll}
	if err := CheckFinite(field("roll"), p.Roll); err != nil {
		return nil, err
	}
	if p.Roll < 0 {
		return nil, SculptFieldErr(field("roll"), "must be non-negative, got %v", p.Roll)
	}
	if p.Aspect != nil {
		if err := CheckFinite(field("aspect"), *p.Aspect); err != nil {
			return nil, err
		}
		if *p.Aspect <= 0 {
			return nil, SculptFieldErr(field("aspect"), "must be positive, got %v", *p.Aspect)
		}
		if len(p.Wrap) == 0 {
			return nil, SculptFieldErrFix(field("aspect"), "add wrap, or drop aspect", "aspect scales the depth of a wrapped panel, and this one is flat")
		}
		pn.aspect = *p.Aspect
	}
	if len(p.Wrap) > 0 {
		if len(p.Wrap) < 2 || len(p.Wrap) > SculptPanelMaxPoints {
			return nil, SculptFieldErr(field("wrap"), "a wrap needs 2 to %d [r, y] points, got %d", SculptPanelMaxPoints, len(p.Wrap))
		}
		pn.wcum = make([]float64, len(p.Wrap))
		for k, w := range p.Wrap {
			if err := CheckFinite(field("wrap", k), w[:]...); err != nil {
				return nil, err
			}
			if w[0] <= 0 {
				return nil, SculptFieldErrFix(field("wrap", k), "keep every radius positive, off the axis the sheet wraps about", "a wrap's radius must be positive, got %v", w[0])
			}
			if k > 0 {
				d := math.Hypot(w[0]-p.Wrap[k-1][0], w[1]-p.Wrap[k-1][1])
				if d < sculptTubeMinGap {
					return nil, SculptFieldErr(field("wrap", k), "repeats the point before it; drop it")
				}
				pn.wcum[k] = pn.wcum[k-1] + d
			}
		}
		pn.Wrap = p.Wrap
		// A depth scale under 1 stretches distances measured in the unscaled frame by up to 1/aspect.
		pn.Lip = math.Min(1, pn.aspect)
		pn.reach = pn.reachCurve()
	}
	pn.Bounds()
	return pn, nil
}

// pleats are the folds of a panel: n of them from the edge at from, across it or, when turn is set, round the whole of its wrap, each pitch wide and standing out to both sides by depth, or round a wrap outwards by twice that. They hang from the edge at held over long metres of v, which runs away from it when down is 1. inv scales the distance so that it changes by at most 1 per metre.
type pleats struct {
	scenelay.Folds
	turn             bool
	from, pitch      float64
	held, down, long float64
	inv              float64
}

func (c *pleats) at(u, v, angle float64) float64 {
	t := ClampF64((v-c.held)*c.down/c.long, 0, 1)
	if c.turn {
		return 2 * c.Depth * c.Round(angle, .25+.75*t, c.Count, "")
	}
	return c.Depth * cadhand.FoldAt((u-c.from)/c.pitch, .25+.75*t, c.Name, c.Seed)
}

// lay is how far over the middle of the folded sheet, half thick to each side, a place at the height n over the flat one lies. On the flank of a fold that is measured aslant, so the sheet fills more of it there to be as thick as it is anywhere.
func (c *pleats) lay(u, v, n, angle, half float64) float64 {
	n -= c.at(u, v, angle)
	if math.Abs(n) > 8*half {
		return n
	}
	step, turn := .02*c.pitch, 2*math.Pi*.02/float64(c.Count)
	if c.turn && math.Abs(angle) > 1e-6 {
		// Round an axis a fold is wider the further out it lies.
		step = turn * u / angle
	}
	slope := (c.at(u+step, v, angle+turn) - c.at(u-step, v, angle-turn)) / (2 * step)
	more := half * (math.Hypot(1, slope) - 1) * ClampF64((8-math.Abs(n)/half)/6, 0, 1)
	return math.Copysign(max(math.Abs(n)-more, 0), n)
}

// stand is how far folds and a hem carry the sheet past its faces and its outline.
func (pn *compiledPanel) stand() float64 {
	if pn.pleats != nil {
		return pn.rise + 2*pn.pleats.Depth
	}
	return pn.rise
}

// span is the box of the panel's outline.
func (pn *compiledPanel) span() (ulo, uhi, vlo, vhi float64) {
	ulo, uhi, vlo, vhi = math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, c := range pn.Poly {
		ulo, uhi, vlo, vhi = min(ulo, c[0]), max(uhi, c[0]), min(vlo, c[1]), max(vhi, c[1])
	}
	return
}

// Pleat lays the panel in the folds o. They hang from its upper edge.
func (pn *compiledPanel) Pleat(field func(parts ...any) string, o *scenelay.Folds) error {
	if o == nil {
		return nil
	}
	ulo, uhi, vlo, vhi := pn.span()
	c := &pleats{Folds: *o, from: ulo, held: vhi, down: -1, long: vhi - vlo}
	wide := uhi - ulo
	if w := pn.Wrap; w != nil {
		if w[0][1] >= w[len(w)-1][1] {
			c.held, c.down = vlo, 1
		}
		least := w[0][0]
		for _, q := range w {
			least = min(least, q[0])
		}
		if c.turn = wide >= 2*math.Pi*least; c.turn {
			wide = 2 * math.Pi * least
		}
	}
	if c.Count < 0 || c.Count > 96 || c.turn && c.Count > 0 && c.Count < 4 {
		return SculptFieldErrFix(field("folds"), "write folds: true for as many as suit it", "a panel has up to 96 folds, and one that goes round at least 4, got %d", c.Count)
	}
	if c.Count == 0 {
		c.Count = int(ClampF64(math.Round(wide/(.13*c.long)), 3, 12))
		if c.turn {
			c.Count = 18
		}
	}
	c.pitch = wide / float64(c.Count)
	if c.Depth == 0 {
		c.Depth = min(.25*c.pitch, .12*c.long)
	}
	if !(c.Depth > 0) || c.Depth > .6*c.pitch {
		return SculptFieldErrFix(field("folds"), "drop depth, or give less of them", "%d folds of %.4g m stand out by up to %.4g m each, got %v", c.Count, c.pitch, .6*c.pitch, c.Depth)
	}
	c.inv = 1 / math.Hypot(1, 9*c.Depth/c.pitch)
	pn.pleats = c
	pn.Bounds()
	return nil
}

// Hemmed is the turned edge of the panel, width wide or as wide as suits it at 0: a strip of its own that lies on both faces of the sheet.
func (pn *compiledPanel) Hemmed(field func(parts ...any) string, width float64) (*compiledPanel, error) {
	ulo, uhi, vlo, vhi := pn.span()
	least := min(uhi-ulo, vhi-vlo)
	if width == 0 {
		width = min(max(.05*least, 4*pn.half), .3*least)
	}
	width /= pn.Scale
	if !(width > 0) || width > .45*least {
		return nil, SculptFieldErrFix(field("hem"), "write hem: true for what suits the panel, or a smaller width", "a hem is narrower than half the panel, got %v", width*pn.Scale)
	}
	c := *pn
	c.hem, c.rise, c.roll, c.skirt = width, .8*pn.half, 0, 0
	if c.Body == nil {
		c.Bounds()
	} else {
		c.ConformBounds()
	}
	return &c, nil
}

// roundPolygon replaces each corner of the counter-clockwise polygon verts with a radius by the arc of that radius tangent to both its edges.
func roundPolygon(field func(parts ...any) string, verts [][2]float64, radii []float64, reversed bool) ([][2]float64, error) {
	n := len(verts)
	out := make([][2]float64, 0, n)
	for k, v := range verts {
		r := radii[k]
		if r == 0 {
			out = append(out, v)
			continue
		}
		idx := k
		if reversed {
			idx = n - 1 - k
		}
		prev, next := verts[(k-1+n)%n], verts[(k+1)%n]
		u1, u2 := sub2(prev, v), sub2(next, v)
		l1, l2 := math.Hypot(u1[0], u1[1]), math.Hypot(u2[0], u2[1])
		if l1 < 1e-12 || l2 < 1e-12 {
			return nil, SculptFieldErr(field("outline", idx), "repeats its neighbour, so it has no corner to round")
		}
		u1, u2 = [2]float64{u1[0] / l1, u1[1] / l1}, [2]float64{u2[0] / l2, u2[1] / l2}
		theta := math.Acos(ClampF64(u1[0]*u2[0]+u1[1]*u2[1], -1, 1))
		if theta < 1e-6 || theta > math.Pi-1e-6 {
			out = append(out, v)
			continue
		}
		tan := r / math.Tan(theta/2)
		if tan > math.Min(l1, l2)/2*(1+1e-9) {
			return nil, SculptFieldErrFix(field("outline", idx, 2), "use a smaller corner radius", "the corner radius %v needs %.4g of edges %.4g and %.4g long; at most half of each", r, tan, l1, l2)
		}
		t1, t2 := [2]float64{v[0] + u1[0]*tan, v[1] + u1[1]*tan}, [2]float64{v[0] + u2[0]*tan, v[1] + u2[1]*tan}
		bis := [2]float64{u1[0] + u2[0], u1[1] + u2[1]}
		bl := math.Hypot(bis[0], bis[1])
		d := math.Hypot(tan, r)
		c := [2]float64{v[0] + bis[0]/bl*d, v[1] + bis[1]/bl*d}
		a1, a2 := math.Atan2(t1[1]-c[1], t1[0]-c[0]), math.Atan2(t2[1]-c[1], t2[0]-c[0])
		sweep := math.Remainder(a2-a1, 2*math.Pi)
		for s := 0; s <= sculptPanelArcSegs; s++ {
			a := a1 + sweep*float64(s)/sculptPanelArcSegs
			out = append(out, [2]float64{c[0] + r*math.Cos(a), c[1] + r*math.Sin(a)})
		}
	}
	return out, nil
}

func sub2(a, b [2]float64) [2]float64 { return [2]float64{a[0] - b[0], a[1] - b[1]} }

// outline is the signed distance from (u, v) to the outline, negative inside.
func (pn *compiledPanel) outline(u, v float64) float64 {
	poly := pn.Poly
	n := len(poly)
	d := math.Inf(1)
	inside := false
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		a, b := poly[j], poly[i]
		ex, ey := b[0]-a[0], b[1]-a[1]
		wx, wy := u-a[0], v-a[1]
		e2 := ex*ex + ey*ey
		h := 0.0
		if e2 > 0 {
			h = ClampF64((wx*ex+wy*ey)/e2, 0, 1)
		}
		dx, dy := wx-ex*h, wy-ey*h
		d = min(d, dx*dx+dy*dy)
		if (a[1] > v) != (b[1] > v) && u < a[0]+(v-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
			inside = !inside
		}
	}
	d = math.Sqrt(d)
	if inside {
		return -d
	}
	return d
}

// meridian is the place of (rho, y) relative to the wrap: v, the distance along it from its first point, n, the signed distance off it (outward positive), and r, the radius of the nearest point. Beyond either end the meridian runs on straight along its end segment.
func (pn *compiledPanel) meridian(rho, y float64) (v, n, r float64) {
	w := pn.Wrap
	best := math.Inf(1)
	// corner is the wrap's point the nearest place is, 0 for a place between two.
	corner, last := 0, len(w)-2
	for k := 0; k <= last; k++ {
		a, b := w[k], w[k+1]
		dr, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dr, dy)
		tr, ty := dr/l, dy/l
		s := (rho-a[0])*tr + (y-a[1])*ty
		if k > 0 {
			s = max(s, 0)
		}
		if k < last {
			s = min(s, l)
		}
		px, py := a[0]+tr*s, a[1]+ty*s
		d := math.Hypot(rho-px, y-py)
		if d < best {
			// The outward normal is the direction turned a right angle clockwise in (r, y): down the meridian it points away from the axis.
			best, v, n, r = d, pn.wcum[k]+s, (rho-px)*(-ty)+(y-py)*tr, px
			switch {
			case k > 0 && s == 0:
				corner = k
			case k < last && s == l:
				corner = k + 1
			default:
				corner = 0
			}
		}
	}
	if pn.skirt != 0 && corner > 0 {
		// Around a sharp corner the normal of neither edge says how far off it is or on which side, and a skirt would grow out of the wrong one.
		a, b, c := w[corner-1], w[corner], w[corner+1]
		l0, l1 := math.Hypot(b[0]-a[0], b[1]-a[1]), math.Hypot(c[0]-b[0], c[1]-b[1])
		tr, ty := (b[0]-a[0])/l0+(c[0]-b[0])/l1, (b[1]-a[1])/l0+(c[1]-b[1])/l1
		if n = best; (rho-b[0])*(-ty)+(y-b[1])*tr < 0 {
			n = -best
		}
	}
	return v, n, r
}

// local is the panel's (u, v, n) at q in its own frame.
func (pn *compiledPanel) Local(q [3]float64) (u, v, n float64) {
	if pn.Wrap == nil {
		return q[0], q[1], q[2]
	}
	x, z := q[0], q[2]/pn.aspect
	rho := math.Hypot(x, z)
	v, n, r := pn.meridian(rho, q[1])
	return math.Atan2(x, z) * max(r, 0), v, n
}

// dist is the panel's distance at q in its own frame: the outline extruded thickness thick and rounded by half of it.
func (pn *compiledPanel) Dist(q [3]float64) float64 {
	if pn.Scale != 1 {
		q = Scale3(q, 1/pn.Scale)
	}
	u, v, n := pn.Local(q)
	off := 0.0
	if pn.Body != nil {
		// Off the wrap's band the sheet ends, however near the solid there.
		off = math.Abs(n) - pn.Body.Band
		n = pn.Body.At(q) - pn.Body.Gap
	}
	o := pn.outline(u, v)
	if pn.pleats != nil {
		n = pn.pleats.lay(u, v, n, math.Atan2(q[0], q[2]/pn.aspect), pn.half+pn.rise)
	}
	e := o + pn.half
	var d float64
	if pn.hem > 0 {
		half := pn.half + pn.rise
		r := .6 * half
		a, b := math.Abs(n)-half+r, max(-o-pn.hem, o-pn.rise)+r
		d = min(max(a, b), 0) + math.Hypot(max(a, 0), max(b, 0)) - r
	} else if e > 0 {
		d = math.Hypot(e, n) - pn.half
	} else {
		d = math.Abs(n) - pn.half
	}
	if s := pn.skirt; s != 0 {
		// Under it, the middle of the solid fills a rectangle from the sheet's down to the skirt's end rather than a line. A wrap has that only between its ends: where the plate hangs over a rim, the line its meridian runs on along says nothing of the body.
		f, w := e, math.Abs(n-s/2)-math.Abs(s)/2
		if pn.Wrap != nil {
			f = max(f, pn.half-v, pn.half+v-pn.wcum[len(pn.wcum)-1])
		}
		d = min(d, math.Hypot(max(f, 0), max(w, 0))+min(max(f, w), 0)-pn.half)
	}
	if r := pn.roll; r > 0 {
		// The rim rolls outwards into a bead of radius roll lying on the sheet's inner face, its centre roll inside the outline.
		d = min(d, math.Hypot(o+r, n-r+pn.half)-r)
	}
	if pn.Body != nil {
		d = max(d, off)
	}
	d *= pn.Lip
	if pn.Body != nil {
		d *= pn.Body.Inv
	}
	if pn.pleats != nil {
		d *= pn.pleats.inv
	}
	if pn.Wrap != nil || pn.Body != nil {
		// Measured around the axis at the radius of the nearest meridian point, the distance can exceed the true one where the radius changes along the meridian or near the axis; the floor keeps it no lower than a bound that never does, without moving the surface.
		d = max(d, pn.floor(q))
	}
	return d * pn.Scale
}

// reachCurve is the wrap's meridian with its end segments run on to cover the outline's v range, as meridian and place extend them.
func (pn *compiledPanel) reachCurve() [][2]float64 {
	vlo, vhi := math.Inf(1), math.Inf(-1)
	for _, c := range pn.Poly {
		vlo, vhi = math.Min(vlo, c[1]), math.Max(vhi, c[1])
	}
	w := append([][2]float64(nil), pn.Wrap...)
	run := func(at, from int, by float64) {
		a, b := pn.Wrap[at], pn.Wrap[from]
		l := math.Hypot(a[0]-b[0], a[1]-b[1])
		w[at] = [2]float64{a[0] + (a[0]-b[0])/l*by, a[1] + (a[1]-b[1])/l*by}
	}
	last := len(w) - 1
	if vlo < 0 {
		run(0, 1, -vlo)
	}
	if total := pn.wcum[last]; vhi > total {
		run(last, last-1, vhi-total)
	}
	return w
}

// box is the distance at q, in the panel's own frame, from the box that holds it.
func (pn *compiledPanel) box(q [3]float64) float64 {
	out, inside := 0.0, math.Inf(-1)
	for c := range 3 {
		e := max(pn.Lo[c]-q[c], q[c]-pn.Hi[c])
		out += Sq(max(e, 0))
		inside = max(inside, e)
	}
	return math.Sqrt(out) + min(inside, 0)
}

// floor is a lower bound of a wrapped panel's true distance at q in its unscaled frame that changes by at most 1 per metre: the larger of the signed distance to its local box and the distance to the solid the reach curve, thickened by half the thickness, sweeps about the axis. Every point of the sheet lies in both, so neither is ever above dist's own value inside it.
func (pn *compiledPanel) floor(q [3]float64) float64 {
	box := pn.box(q)
	if pn.Body != nil {
		// A conforming sheet lies on the body rather than on the wrap, so only its box bounds it.
		return box
	}
	rho, y := math.Hypot(q[0], q[2]/pn.aspect), q[1]
	// A point placed past an end of the meridian can fall on the far side of the axis, so the curve's mirror counts too.
	best := math.Inf(1)
	for k := 0; k+1 < len(pn.reach); k++ {
		a, b := pn.reach[k], pn.reach[k+1]
		for _, r := range []float64{rho, -rho} {
			best = min(best, segDist2(r, y, a, b))
		}
	}
	shell := (math.Sqrt(best) - pn.half - 2*pn.roll - math.Abs(pn.skirt) - pn.stand()) * pn.Lip
	return max(shell, box)
}

// segDist2 is the squared distance from (x, y) to the segment from a to b.
func segDist2(x, y float64, a, b [2]float64) float64 {
	ex, ey := b[0]-a[0], b[1]-a[1]
	wx, wy := x-a[0], y-a[1]
	h := ClampF64((wx*ex+wy*ey)/(ex*ex+ey*ey), 0, 1)
	return Sq(wx-ex*h) + Sq(wy-ey*h)
}

// interval bounds a panel's distance over the ball of radius r about (x, y, z) in sculpt space. A flat panel's distance is exact, so it changes by at most 1 per metre; a wrapped one's is bounded below by its floor and has no useful upper bound.
func (cp *CompiledPrim) panelInterval(x, y, z, r float64) (lo, hi float64) {
	pn := cp.Panel
	if pn.Wrap == nil && pn.Body == nil {
		d := EvalPrim(cp, x, y, z)
		return d - r, d + r
	}
	lx, ly, lz := cp.Local(x, y, z)
	q := [3]float64{lx, ly, lz}
	if pn.Scale != 1 {
		q = Scale3(q, 1/pn.Scale)
	}
	return pn.floor(q)*pn.Scale - r, 1e9
}

// place is the point of the panel's frame at (u, v) and normal offset n, the inverse of local.
func (pn *compiledPanel) Place(u, v, n float64) [3]float64 {
	if pn.Wrap == nil {
		return [3]float64{u, v, n}
	}
	w := pn.Wrap
	k := 0
	for k < len(w)-2 && pn.wcum[k+1] < v {
		k++
	}
	a, b := w[k], w[k+1]
	l := pn.wcum[k+1] - pn.wcum[k]
	tr, ty := (b[0]-a[0])/l, (b[1]-a[1])/l
	s := v - pn.wcum[k]
	r := a[0] + tr*s
	y := a[1] + ty*s
	rr, yy := r+n*(-ty), y+n*tr
	ang := 0.0
	if r > 1e-9 {
		ang = u / r
	}
	return [3]float64{rr * math.Sin(ang), yy, rr * math.Cos(ang) * pn.aspect}
}

// bounds sets the local box the panel fills: its outline, densely sampled, placed on both faces, padded by half its thickness.
func (pn *compiledPanel) Bounds() {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	add := func(p [3]float64) {
		for c := range 3 {
			lo[c], hi[c] = math.Min(lo[c], p[c]), math.Max(hi[c], p[c])
		}
	}
	// The outline's box, sampled on a grid, catches a wrapped sheet bulging between its corners.
	ulo, uhi, vlo, vhi := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, c := range pn.Poly {
		ulo, uhi, vlo, vhi = math.Min(ulo, c[0]), math.Max(uhi, c[0]), math.Min(vlo, c[1]), math.Max(vhi, c[1])
	}
	const steps = 48
	for i := range steps + 1 {
		for j := range steps + 1 {
			u, v := ulo+(uhi-ulo)*float64(i)/steps, vlo+(vhi-vlo)*float64(j)/steps
			if pn.Wrap == nil && (i > 0 && i < steps && j > 0 && j < steps) {
				continue
			}
			for _, s := range []float64{-1, 1} {
				add(pn.Place(u, v, s*pn.half))
			}
			if pn.skirt != 0 {
				add(pn.Place(u, v, pn.skirt+math.Copysign(pn.half, pn.skirt)))
			}
		}
	}
	pad := pn.half*1.5 + 2*pn.roll + pn.stand()
	if pn.narrow {
		// Between grid samples the sheet strays from their chord by less than a quarter of their distance.
		pad += .25 * (uhi - ulo + vhi - vlo) / steps
	} else if pn.Wrap != nil {
		// Between grid samples the swept surface curves by less than a hundredth of its radius.
		rmax := 0.0
		for _, w := range pn.Wrap {
			rmax = math.Max(rmax, w[0])
		}
		pad += 0.02 * rmax * math.Max(1, pn.aspect)
	}
	for c := range 3 {
		lo[c] -= pad
		hi[c] += pad
	}
	pn.Lo, pn.Hi = lo, hi
}

// panelBounds is the box of a compiled panel in sculpt space: the corners of its local box, scaled, turned and moved.
func panelBounds(cp *CompiledPrim) (lo, hi [3]float64) {
	pn := cp.Panel
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for k := range 8 {
		q := [3]float64{pn.Lo[0], pn.Lo[1], pn.Lo[2]}
		for c := range 3 {
			if k>>c&1 == 1 {
				q[c] = pn.Hi[c]
			}
		}
		q = Scale3(q, pn.Scale)
		if cp.Rotated {
			q = RotateAbout(cp.Rot, [3]float64{}, q)
		}
		for c := range 3 {
			lo[c], hi[c] = math.Min(lo[c], cp.Pos[c]+q[c]), math.Max(hi[c], cp.Pos[c]+q[c])
		}
	}
	return lo, hi
}
