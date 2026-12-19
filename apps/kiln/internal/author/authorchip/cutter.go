package authorchip

import (
	"math"
	"math/rand/v2"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// chip is one cut: convex pieces in a frame on the edge, x along the edge, y across it and z out of the solid.
type chip struct {
	shape  string
	smooth bool
	// keep leaves the chip's faces in the source material, as a dent keeps its paint.
	keep     bool
	origin   cadcore.Vec3
	t, c, o  cadcore.Vec3
	pieces   [][]cadcore.Vec3
	axis     cadcore.Vec3
	scale    float64
	key      float64
	drawable int
	seq      int
	f1, f2   int
}

func (ch *chip) world(p cadcore.Vec3) cadcore.Vec3 {
	s := ch.scale
	return ch.origin.Add(ch.t.Scale(p.X * s)).Add(ch.c.Scale(p.Y * s)).Add(ch.o.Scale(p.Z * s))
}

func (ch *chip) worldPoints() []cadcore.Vec3 {
	var out []cadcore.Vec3
	for _, pc := range ch.pieces {
		for _, p := range pc {
			out = append(out, ch.world(p))
		}
	}
	return out
}

// extent is how far ch reaches from its origin along dir at scale 1.
func (ch *chip) extent(dir cadcore.Vec3) float64 {
	l := cadcore.Vec3{X: dir.Dot(ch.t), Y: dir.Dot(ch.c), Z: dir.Dot(ch.o)}
	e := 0.0
	for _, pc := range ch.pieces {
		for _, p := range pc {
			e = max(e, p.Dot(l))
		}
	}
	return e
}

// capsule is a segment and radius in world space enclosing the part of every piece below the plane through the origin facing out of the solid, the part that can cut; the rest is in the air.
func (ch *chip) capsule() (cadcore.Vec3, cadcore.Vec3, float64) {
	half, r := 0.0, 0.0
	for _, pc := range ch.biting() {
		for _, p := range pc {
			d := p.Dot(ch.axis)
			half = max(half, math.Abs(d))
			r = max(r, p.Sub(ch.axis.Scale(d)).Len())
		}
	}
	a, b := ch.world(ch.axis.Scale(-half)), ch.world(ch.axis.Scale(half))
	return a, b, r * ch.scale
}

// coverage is the length of edge ch takes.
func (ch *chip) coverage() float64 {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, pc := range ch.biting() {
		for _, p := range pc {
			lo, hi = min(lo, p.X), max(hi, p.X)
		}
	}
	return (hi - lo) * ch.scale
}

// cutters returns each piece of ch as a closed convex PolyMesh whose faces carry the chip's index k as their material.
func (ch *chip) cutters(k int) []*cadcore.PolyMesh {
	mat := "c" + strconv.Itoa(k)
	var out []*cadcore.PolyMesh
	for _, pc := range ch.pieces {
		tris, err := cadcore.QuickHull(pc)
		if err != nil || len(tris) < 4 {
			continue
		}
		m := cadcore.NewPolyMesh()
		remap := make(map[int]int, len(pc))
		vert := func(i int) int {
			if j, ok := remap[i]; ok {
				return j
			}
			j := m.AddVert(ch.world(pc[i]))
			remap[i] = j
			return j
		}
		for _, t := range tris {
			fi := m.AddFace([]int{vert(t[0]), vert(t[1]), vert(t[2])}, "chip", ch.smooth)
			m.Faces[fi].Material = mat
		}
		out = append(out, m)
	}
	return out
}

// makeChip shapes a chip for candidate c in the preset's style, at scale 1, or nil when the frame is degenerate.
func (env *placeEnv) makeChip(w *drawWork, c *candidate, r *rand.Rand) *chip {
	o := c.o
	t := c.t
	cc := o.Cross(t).Norm()
	if cc.LenSq() == 0 {
		return nil
	}
	s := env.sizeMin + (env.sizeMax-env.sizeMin)*r.Float64()
	ch := &chip{origin: c.p, t: t, c: cc, o: o, scale: 1, axis: cadcore.Vec3{X: 1}, f1: c.f1, f2: c.f2}
	d := env.opts.Depth * s
	rough := env.opts.Roughness
	switch env.opts.Preset {
	case PresetStone:
		ch.shape = "chunk"
		ch.pieces = [][]cadcore.Vec3{stoneChunk(r, s, d, rough, 0)}
		if r.Float64() < 0.45 {
			// A second, smaller flake beside the first breaks the outline up, as stone spalls in steps.
			off := (0.35 + 0.3*r.Float64()) * s
			if r.Float64() < 0.5 {
				off = -off
			}
			ch.pieces = append(ch.pieces, stoneChunk(r, 0.6*s, 0.8*d, rough, off))
		}
	case PresetWood:
		ch.shape = "splinter"
		g := env.grainLocal(ch)
		ch.axis = g
		ch.pieces = woodSplinter(r, s, d, rough, g)
	case PresetMetal:
		if r.Float64() < 0.3 {
			ch.shape, ch.smooth, ch.keep = "dent", true, true
			ch.pieces = [][]cadcore.Vec3{metalDent(r, s, d)}
		} else {
			ch.shape = "nick"
			ch.pieces = [][]cadcore.Vec3{metalNick(r, s, d, rough)}
		}
	}
	return ch
}

// grainLocal is the wood grain in the chip's frame, in the plane across the ridge: along the edge for auto, else the asked axis unless it runs nearly into the ridge.
func (env *placeEnv) grainLocal(ch *chip) cadcore.Vec3 {
	var g cadcore.Vec3
	switch env.opts.Grain {
	case "x":
		g = cadcore.Vec3{X: 1}
	case "y":
		g = cadcore.Vec3{Y: 1}
	case "z":
		g = cadcore.Vec3{Z: 1}
	default:
		return cadcore.Vec3{X: 1}
	}
	l := cadcore.Vec3{X: g.Dot(ch.t), Y: g.Dot(ch.c)}
	if n := l.Len(); n > 0.3 {
		l = l.Scale(1 / n)
		if l.X < 0 {
			l = l.Neg()
		}
		return l
	}
	return cadcore.Vec3{X: 1}
}

func randUnit(r *rand.Rand) cadcore.Vec3 {
	for {
		v := cadcore.Vec3{X: r.NormFloat64(), Y: r.NormFloat64(), Z: r.NormFloat64()}
		if l := v.Len(); l > 1e-6 {
			return v.Scale(1 / l)
		}
	}
}

func rotX(p cadcore.Vec3, a float64) cadcore.Vec3 {
	s, c := math.Sincos(a)
	return cadcore.Vec3{X: p.X, Y: c*p.Y - s*p.Z, Z: s*p.Y + c*p.Z}
}

func rotY(p cadcore.Vec3, a float64) cadcore.Vec3 {
	s, c := math.Sincos(a)
	return cadcore.Vec3{X: c*p.X + s*p.Z, Y: p.Y, Z: -s*p.X + c*p.Z}
}

// stoneChunk is the hull of a few jittered points of an ellipsoid on the edge, tilted towards one face, so the chip breaks off in a handful of flat conchoidal facets.
func stoneChunk(r *rand.Rand, s, d, rough, at float64) []cadcore.Vec3 {
	ax := 0.5 * s * (1 + 0.6*r.Float64())
	ay := 0.5 * s * (0.9 + 0.5*r.Float64())
	az := d * (0.9 + 0.4*r.Float64())
	tilt := (r.Float64()*2 - 1) * 0.5
	shift := cadcore.Vec3{X: at, Y: (r.Float64() - 0.5) * 0.4 * ay, Z: r.Float64() * 0.15 * az}
	k := 7 + r.IntN(5)
	pts := make([]cadcore.Vec3, 0, k+2)
	for range k {
		v := randUnit(r)
		f := 1 - rough*0.5*r.Float64()
		pts = append(pts, rotX(cadcore.Vec3{X: v.X * ax * f, Y: v.Y * ay * f, Z: v.Z * az * f}, tilt).Add(shift))
	}
	// Two points well outside keep the hull open to the air, so it never leaves a hidden void.
	pts = append(pts, cadcore.Vec3{X: at - 0.4*ax, Z: max(az, ay)}, cadcore.Vec3{X: at + 0.4*ax, Z: max(az, ay)})
	return pts
}

// woodSplinter is a long lens tapering to points along the grain, deeper at one end where the fibres tore out, with a staggered second sliver half the time.
func woodSplinter(r *rand.Rand, s, d, rough float64, g cadcore.Vec3) [][]cadcore.Vec3 {
	gp := cadcore.Vec3{X: -g.Y, Y: g.X}
	lens := func(l, ay, az, skew, off, side float64) []cadcore.Vec3 {
		const stations = 6
		var pts []cadcore.Vec3
		at := func(x, y, z float64) cadcore.Vec3 {
			return g.Scale(x + off).Add(gp.Scale(y + side)).Add(cadcore.Vec3{Z: z})
		}
		for i := range stations {
			xi := -1 + 2*float64(i)/(stations-1)
			taper := (1 - math.Pow(math.Abs(xi), 1.5)) * (1 + 0.45*skew*xi)
			taper = max(0.06, min(1.4, taper))
			x := xi * l / 2
			wy := ay * taper * (1 - rough*0.4*r.Float64())
			dz := az * taper * (1 - rough*0.5*r.Float64())
			y0 := rough * 0.3 * ay * (r.Float64()*2 - 1)
			pts = append(pts, at(x, y0-wy, 0.25*az), at(x, y0+wy, 0.25*az), at(x, y0, -dz), at(x, y0, max(az, ay)))
		}
		return pts
	}
	l := s * (2.2 + 2.3*r.Float64())
	ay := 0.3 * s * (0.8 + 0.4*r.Float64())
	az := 0.75 * d * (0.8 + 0.4*r.Float64())
	skew := r.Float64()*2 - 1
	pieces := [][]cadcore.Vec3{lens(l, ay, az, skew, 0, 0)}
	if r.Float64() < 0.5 {
		dir := 1.0
		if r.Float64() < 0.5 {
			dir = -1
		}
		pieces = append(pieces, lens(0.55*l, 0.8*ay, 0.7*az, -skew, dir*l*(0.3+0.2*r.Float64()), (r.Float64()-0.5)*ay))
	}
	return pieces
}

// metalNick is a short flat chamfer across the edge with 45 degree ends, as a knock bevels a painted metal corner, from a scraped paint chip to a deep gouge.
func metalNick(r *rand.Rand, s, d, rough float64) []cadcore.Vec3 {
	hl := 0.5 * s * (0.8 + 0.9*r.Float64())
	dd := d * (0.1 + 0.35*r.Float64())
	wy := 4 * dd
	top := 0.25 * s
	ax, ay := (r.Float64()*2-1)*0.12*(0.5+rough), (r.Float64()*2-1)*0.2*(0.5+rough)
	const ring = 9
	var pts []cadcore.Vec3
	for i := range ring {
		th := 2 * math.Pi * (float64(i) + 0.6*r.Float64()) / ring
		st, ct := math.Sincos(th)
		j := 1 - 0.35*rough*r.Float64()
		z := -dd * (1 - 0.2*rough*r.Float64())
		// The floor is a jittered ellipse, so the scraped facet has a torn outline, not a rectangle; the ring above it leans out at 45 degrees.
		pts = append(pts,
			rotX(rotY(cadcore.Vec3{X: ct * hl * j, Y: st * wy, Z: z}, ax), ay),
			rotX(rotY(cadcore.Vec3{X: ct * (hl*j + top + dd), Y: st * (wy + top), Z: top}, ax), ay))
	}
	return pts
}

// metalDent is a smooth shallow scoop: a low-poly ellipsoid centred just outside the edge, which bends the edge in without breaking its paint.
func metalDent(r *rand.Rand, s, d float64) []cadcore.Vec3 {
	ax := 0.7 * s * (0.8 + 0.5*r.Float64())
	ay := 0.6 * s * (0.8 + 0.4*r.Float64())
	az := 0.3 * d * (0.8 + 0.4*r.Float64())
	lift := 0.45 * az
	const segs, rings = 12, 7
	pts := []cadcore.Vec3{{Z: lift + az}, {Z: lift - az}}
	for i := 1; i < rings; i++ {
		phi := math.Pi * float64(i) / rings
		sp, cp := math.Sincos(phi)
		for j := range segs {
			th := 2 * math.Pi * (float64(j) + 0.5*float64(i%2)) / segs
			st, ct := math.Sincos(th)
			pts = append(pts, cadcore.Vec3{X: ax * sp * ct, Y: ay * sp * st, Z: lift + az*cp})
		}
	}
	return pts
}

// biting is each piece's hull clipped to z <= 0: its corners there and where its edges cross z = 0.
func (ch *chip) biting() [][]cadcore.Vec3 {
	out := make([][]cadcore.Vec3, 0, len(ch.pieces))
	for _, pc := range ch.pieces {
		tris, err := cadcore.QuickHull(pc)
		if err != nil {
			out = append(out, pc)
			continue
		}
		var pts []cadcore.Vec3
		for _, t := range tris {
			for k := range 3 {
				a, b := pc[t[k]], pc[t[(k+1)%3]]
				if a.Z <= 0 {
					pts = append(pts, a)
				}
				if (a.Z < 0) != (b.Z < 0) {
					pts = append(pts, a.Lerp(b, a.Z/(a.Z-b.Z)))
				}
			}
		}
		out = append(out, pts)
	}
	return out
}
