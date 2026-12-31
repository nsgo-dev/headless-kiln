package cadcore

import (
	"fmt"
	"math"
	"slices"
)

// GearOptions configures an involute spur gear.
type GearOptions struct {
	Teeth         int     // number of teeth (>= 4)
	Module        float64 // pitch diameter / teeth (> 0)
	Thickness     float64 // axial height (> 0)
	PressureAngle float64 // pressure angle in radians (default 20 deg)
	BoreRadius    float64 // optional central circular bore radius (>= 0)
	BoreSegs      int     // segments for the bore hole (default GearBoreSegs)
	FlankSegs     int     // segments along each side of a tooth (default GearFlankSegs)
	// RootFillet is the radius that rounds the foot of each tooth and Chamfer the width of the 45 degree chamfer round both faces and the bore. Negative asks for the default, a share of the module (GearRootFillet, GearChamfer), and 0 for none. Either is as large as the gap between the teeth, or the tooth's tip, leaves room for.
	RootFillet, Chamfer float64
}

// The gear's defaults; the last two are shares of the module.
const (
	GearBoreSegs   = 48
	GearFlankSegs  = 6
	GearRootFillet = 0.38 // the root radius of the ISO 53 basic rack
	GearChamfer    = 0.2
)

// gearSmoothTurn is the angle in radians at which the outline of a gear turns a corner instead of running on.
const gearSmoothTurn = 25 * math.Pi / 180

// gearFlank is the side of a tooth centred on angle 0 that faces negative angles: a radial line from the root circle to the base circle, when the root is the smaller of the two, and the involute of the base circle beyond it. Places on it are lengths along the curve from the base circle, negative on the line.
type gearFlank struct {
	rb   float64 // base circle radius
	half float64 // half the tooth's angle at the base circle
}

// at returns the point at length l and the unit normal there, which points into the gap beside the tooth.
func (g gearFlank) at(l float64) (p, n Vec2) {
	r, t := g.rb+l, 0.0
	if l > 0 {
		t = math.Sqrt(2 * l / g.rb)
		r = g.rb * math.Sqrt(1+t*t)
	}
	th := t - math.Atan(t) - g.half
	return polar(r, th), Vec2{math.Sin(t - g.half), -math.Cos(t - g.half)}
}

// reach returns the length at which the flank is r from the gear's axis.
func (g gearFlank) reach(r float64) float64 {
	if r <= g.rb {
		return r - g.rb
	}
	return 0.5 * ((r/g.rb)*(r/g.rb) - 1) * g.rb
}

// offset returns the length between lo and hi at which the point d off the flank along its normal is r from the axis, and that point.
func (g gearFlank) offset(lo, hi, d, r float64) (float64, Vec2) {
	for range 60 {
		l := 0.5 * (lo + hi)
		p, n := g.at(l)
		if p.Add(n.Scale(d)).Len() < r {
			lo = l
		} else {
			hi = l
		}
	}
	p, n := g.at(hi)
	return hi, p.Add(n.Scale(d))
}

func polar(r, th float64) Vec2 { return Vec2{r * math.Cos(th), r * math.Sin(th)} }

func (p Vec2) angle() float64 { return math.Atan2(p.Y, p.X) }

// largest returns the largest value up to w that fits accepts, taking values below one it accepts to fit too, or 0 when none does.
func largest(w float64, fits func(float64) bool) float64 {
	if fits(w) {
		return w
	}
	lo, hi := 0.0, w
	for range 40 {
		if mid := 0.5 * (lo + hi); fits(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

// Gear builds a watertight involute spur gear centered at the origin (Y-up): teeth with rounded feet and slightly rounded tips, their sides shaded as one curve, and a chamfer round both faces and the bore. The outside, pitch and bore diameters are those of a plain gear.
func Gear(opts GearOptions) (*PolyMesh, error) {
	if opts.Teeth < 4 {
		return nil, fmt.Errorf("gear teeth must be >= 4, got %d", opts.Teeth)
	}
	if opts.Module <= 0 {
		return nil, fmt.Errorf("gear module must be positive, got %g", opts.Module)
	}
	if opts.Thickness <= 0 {
		return nil, fmt.Errorf("gear thickness must be positive, got %g", opts.Thickness)
	}
	pa := opts.PressureAngle
	if pa <= 0 {
		pa = 20.0 * math.Pi / 180.0
	}
	if pa >= math.Pi/3 {
		return nil, fmt.Errorf("gear pressure angle must be < 60 deg, got %g rad", pa)
	}
	segs := opts.FlankSegs
	if segs == 0 {
		segs = GearFlankSegs
	}
	if segs < 1 || segs > 256 {
		return nil, fmt.Errorf("gear flankSegments must be 1 to 256, got %d", segs)
	}

	z := float64(opts.Teeth)
	m := opts.Module
	rp := 0.5 * m * z             // pitch radius
	ra := rp + m                  // addendum (outer) radius
	rf := max(rp-1.25*m, 0.1*m)   // dedendum (root) radius
	invAlpha := math.Tan(pa) - pa // involute function: inv(alpha) = tan(alpha) - alpha
	g := gearFlank{rb: rp * math.Cos(pa), half: math.Pi/(2*z) + invAlpha}
	gap := -math.Pi / z // the middle of the gap beside the tooth
	if opts.BoreRadius < 0 {
		return nil, fmt.Errorf("gear boreRadius must be non-negative, got %g", opts.BoreRadius)
	}
	if opts.BoreRadius >= rf*0.92 {
		return nil, fmt.Errorf("gear boreRadius (%g) is too large for root radius (%g)", opts.BoreRadius, rf)
	}
	foot, top := g.reach(rf), g.reach(ra)
	tip, _ := g.at(top)
	if tip.angle() >= 0 {
		return nil, fmt.Errorf("gear teeth come to a point at radius %g, inside the outside radius %g; use more teeth or a smaller pressureAngle", largest(ra, func(r float64) bool { p, _ := g.at(g.reach(r)); return p.angle() < 0 }), ra)
	}

	// The fillet's circle touches the root circle from outside and the flank, on the tooth's own side of the gap.
	fillet := opts.RootFillet
	if fillet < 0 {
		fillet = GearRootFillet * m
	}
	fillet = largest(fillet, func(r float64) bool {
		_, c := g.offset(foot, top, r, rf+r)
		return c.angle() > gap
	})
	// The tip's corners are rounded a little less than the chamfer is wide, so they catch light along the tooth without changing the outside diameter.
	cham := opts.Chamfer
	if cham < 0 {
		cham = GearChamfer * m
	}
	cham = min(cham, 0.2*opts.Thickness)
	if opts.BoreRadius > 0 {
		cham = min(cham, 0.3*(rf-opts.BoreRadius))
	}
	cham = largest(cham, func(w float64) bool {
		_, c := g.offset(foot, top, -w, ra-w)
		return c.angle() < 0.3*tip.angle()
	})
	round := 0.6 * cham

	// Half a tooth, from the middle of the gap to the middle of the tip, as points of the outline and the places cham inside it where the chamfer meets the faces.
	var out, in []Vec2
	add := func(p, q Vec2) { out, in = append(out, p), append(in, q) }
	start := foot
	if fillet > 1e-6*m {
		l, c := g.offset(foot, top, fillet, rf+fillet)
		start = l
		if a := c.angle(); a > gap+1e-9 {
			add(polar(rf, gap), polar(rf-cham, gap))
		}
		_, n := g.at(l)
		from, to := c.Scale(-1).angle(), n.Scale(-1).angle()
		turn := math.Remainder(to-from, 2*math.Pi)
		steps := max(2, (2*segs+2)/3)
		for i := range steps {
			d := polar(1, from+turn*float64(i)/float64(steps))
			add(c.Add(d.Scale(fillet)), c.Add(d.Scale(fillet+cham)))
		}
	} else {
		add(polar(rf, gap), polar(rf-cham, gap))
	}
	end := top
	var tipC Vec2 // the centre of the tip's rounding
	if round > 0 {
		end, tipC = g.offset(foot, top, -round, ra-round)
	}
	last, corner := g.offset(foot, top, -cham, ra-cham)
	inner := func(l float64) Vec2 {
		if l >= last {
			return corner
		}
		p, n := g.at(l)
		return p.Sub(n.Scale(cham))
	}
	for i := range segs + 1 {
		l := start + (end-start)*float64(i)/float64(segs)
		p, _ := g.at(l)
		q := inner(l)
		if i == 0 && fillet <= 1e-6*m && cham > 0 {
			// At a square foot the offsets of the root circle and the flank meet beside the flank's own offset.
			_, q = g.offset(foot-3*cham, top, -cham, rf-cham)
		}
		add(p, q)
	}
	if round > 0 {
		_, n := g.at(end)
		from, to := n.angle(), tipC.angle()
		add(tipC.Add(polar(round, 0.5*(from+to))), corner)
		add(polar(ra, to), corner)
	}
	add(polar(ra, 0), polar(ra-cham, 0))

	// The other half mirrors it, the middles of tip and gap being shared, and the tooth repeats round the gear.
	n := len(out)
	outline, inset := make([]Vec2, 0, opts.Teeth*2*(n-1)), make([]Vec2, 0, opts.Teeth*2*(n-1))
	for k := range opts.Teeth {
		s, c := math.Sincos(float64(k) * 2 * math.Pi / z)
		turn := func(p Vec2, flip float64) Vec2 {
			y := p.Y * flip
			return Vec2{p.X*c - y*s, p.X*s + y*c}
		}
		for i := range n {
			outline, inset = append(outline, turn(out[i], 1)), append(inset, turn(in[i], 1))
		}
		for i := n - 2; i > 0; i-- {
			outline, inset = append(outline, turn(out[i], -1)), append(inset, turn(in[i], -1))
		}
	}

	rims := []gearRim{{outline, inset}}
	if opts.BoreRadius > 0 {
		bs := opts.BoreSegs
		if bs < 8 {
			bs = GearBoreSegs
		}
		var bore gearRim
		for i := range bs {
			th := -2 * math.Pi * float64(i) / float64(bs) // clockwise
			bore.wall, bore.face = append(bore.wall, polar(opts.BoreRadius, th)), append(bore.face, polar(opts.BoreRadius+cham, th))
		}
		rims = append(rims, bore)
	}
	mesh, err := chamferedPrism(rims, opts.Thickness, cham)
	if err != nil {
		return nil, fmt.Errorf("gear: %w", err)
	}
	return mesh, nil
}

// gearRim is one outline of a prism, the first counter-clockwise and a hole's clockwise: where its wall stands, and for each point of the wall the one the chamfer reaches on the flat faces.
type gearRim struct{ wall, face []Vec2 }

// chamferedPrism builds a Y-up prism of the given height from its outlines, with a chamfer cham high between each wall and the flat faces, or none when cham is 0. Walls are smooth where an outline bends gently and creased at its corners.
func chamferedPrism(rims []gearRim, height, cham float64) (*PolyMesh, error) {
	m := NewPolyMesh()
	hy := 0.5 * height
	var flat []Vec2 // the outlines of the flat faces, end to end
	var topIdx, botIdx, starts []int
	var holes [][]Vec2
	for ri, r := range rims {
		n := len(r.wall)
		ring := func(pts []Vec2, y float64) []int {
			ids := make([]int, n)
			for i, p := range pts {
				if i > 0 && p == pts[i-1] {
					ids[i] = ids[i-1]
					continue
				}
				ids[i] = m.AddVert(Vec3{p.X, y, -p.Y})
			}
			return ids
		}
		lo, hi := ring(r.wall, -hy+cham), ring(r.wall, hy-cham)
		bot, top := lo, hi
		if cham > 0 {
			bot, top = ring(r.face, -hy), ring(r.face, hy)
		} else {
			r.face = r.wall
		}
		tag := "sides"
		if ri > 0 {
			tag = "inner"
		}
		face := func(tag string, vs ...int) {
			if vs = dedupRing(vs); len(vs) > 2 {
				m.AddFace(vs, tag, true)
			}
		}
		for i := range n {
			j := (i + 1) % n
			face(tag, lo[i], lo[j], hi[j], hi[i])
			if cham > 0 {
				face(chamferTag, bot[i], bot[j], lo[j], lo[i])
				face(chamferTag, hi[i], hi[j], top[j], top[i])
			}
			for _, l := range [][]int{lo, hi, bot, top} {
				m.SetEdgeSharp(l[i], l[j], 1)
			}
			a, b, c := r.wall[(i+n-1)%n], r.wall[i], r.wall[j]
			d, e := b.Sub(a), c.Sub(b)
			if math.Abs(math.Atan2(d.X*e.Y-d.Y*e.X, d.X*e.X+d.Y*e.Y)) > gearSmoothTurn {
				m.SetEdgeSharp(lo[i], hi[i], 1)
				m.SetEdgeSharp(bot[i], lo[i], 1)
				m.SetEdgeSharp(hi[i], top[i], 1)
			}
		}
		var pts []Vec2
		starts = append(starts, len(flat))
		for i := range n {
			if i > 0 && bot[i] == bot[i-1] {
				continue
			}
			pts, topIdx, botIdx = append(pts, r.face[i]), append(topIdx, top[i]), append(botIdx, bot[i])
		}
		flat = append(flat, pts...)
		if ri > 0 {
			holes = append(holes, pts)
		}
	}
	if len(holes) == 0 {
		m.AddFace(topIdx, "top", false)
		slices.Reverse(botIdx)
		m.AddFace(botIdx, "bottom", false)
		return m, nil
	}
	tris, err := triangulate2DWithHoles(flat, starts[1], holes, starts[1:])
	if err != nil {
		return nil, err
	}
	for _, t := range tris {
		m.AddFace([]int{topIdx[t[0]], topIdx[t[1]], topIdx[t[2]]}, "top", false)
		m.AddFace([]int{botIdx[t[0]], botIdx[t[2]], botIdx[t[1]]}, "bottom", false)
	}
	return m, nil
}
