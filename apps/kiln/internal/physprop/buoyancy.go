package physprop

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// DefaultFluidDensity is fresh water's density in kg/m³; seawater is about 1025.
const DefaultFluidDensity = 1000

// Gravity is the standard gravity in m/s² that turns displaced volume into a pontoon's force.
const Gravity = 9.81

// MaxPontoons bounds -pontoons: engines sample each pontoon every physics step.
const MaxPontoons = 64

// BuoyancyOptions asks Analyze for each body's floating behaviour in still water.
type BuoyancyOptions struct {
	// FluidDensity is the water's kg/m³; zero takes DefaultFluidDensity.
	FluidDensity float64
	// Pontoons is how many buoyancy sample points to spread over the hull; zero picks 4 to 8 from the waterplane's aspect.
	Pontoons int
}

// Buoyancy is how a body floats upright, in its rest orientation, with gravity along -Y. Heights and points are in model space; a body that sinks has its waterline at its top, its stability that of the fully submerged body.
type Buoyancy struct {
	FluidDensity float64 `json:"fluidDensity"`
	Floats       bool    `json:"floats"`
	// Waterline is the water surface's Y at equilibrium; Draft is its depth to the body's lowest point and Freeboard the height above it to its highest.
	Waterline       float64 `json:"waterline"`
	Draft           float64 `json:"draft"`
	Freeboard       float64 `json:"freeboard"`
	SubmergedVolume float64 `json:"submergedVolume"`
	// ReserveBuoyancy is the extra mass in kg the body carries before its top goes under, negative for one that sinks.
	ReserveBuoyancy  float64    `json:"reserveBuoyancy"`
	CenterOfBuoyancy [3]float64 `json:"centerOfBuoyancy"`
	WaterplaneArea   float64    `json:"waterplaneArea"`
	// RollAxis is the waterplane's long axis, the one a boat rolls about, and PitchAxis the short one; GM is the metacentric height for each, positive when the body rights itself.
	RollAxis  [3]float64 `json:"rollAxis"`
	PitchAxis [3]float64 `json:"pitchAxis"`
	GMRoll    float64    `json:"gmRoll"`
	GMPitch   float64    `json:"gmPitch"`
	Stable    bool       `json:"stable"`
	Pontoons  []Pontoon  `json:"pontoons"`
}

// Pontoon is one buoyancy sample point, at the centre of buoyancy of its cell of the hull, as Unreal Water's BuoyancyComponent pontoons and Unity float points take them. Position is in model space and LocalPosition in the body node's; Radius is in metres, ForceShare its part of the body's buoyancy and Force that part in newtons at equilibrium.
type Pontoon struct {
	Name          string     `json:"name"`
	Position      [3]float64 `json:"position"`
	LocalPosition [3]float64 `json:"localPosition"`
	Radius        float64    `json:"radius"`
	Volume        float64    `json:"volume"`
	ForceShare    float64    `json:"forceShare"`
	Force         float64    `json:"force"`
}

// halfSpace keeps the points where n·p <= d.
type halfSpace struct {
	n cadcore.Vec3
	d float64
}

func (s halfSpace) dist(p cadcore.Vec3) float64 { return s.n.Dot(p) - s.d }

// clipPoly keeps the part of the convex polygon poly inside s, by Sutherland-Hodgman.
func clipPoly(poly []cadcore.Vec3, s halfSpace) []cadcore.Vec3 {
	var out []cadcore.Vec3
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		da, db := s.dist(a), s.dist(b)
		if da <= 0 {
			out = append(out, a)
		}
		if (da < 0 && db > 0) || (da > 0 && db < 0) {
			out = append(out, a.Add(b.Sub(a).Scale(da/(da-db))))
		}
	}
	return out
}

// waterInts are the integrals over the solid below y = h, inside the cells' vertical planes: its volume and first moments, and the area and second moments of its section at h. Each comes from the surface alone by the divergence theorem with a field along Y that vanishes on the section and runs parallel to the vertical planes, so neither needs a cap.
type waterInts struct {
	vol, mx, my, mz          float64
	a, ax, az, axx, azz, axz float64
	lo, hi                   [2]float64 // the extent of the kept surface along u and v
	pts                      bool
}

// submerged integrates tris, relative to the reference point, below h and inside cell, multiplied by sign for inward winding; u and v are the horizontal axes the extent is measured along.
func submerged(tris [][3]cadcore.Vec3, h, sign float64, cell []halfSpace, u, v cadcore.Vec3) waterInts {
	w := waterInts{lo: [2]float64{math.Inf(1), math.Inf(1)}, hi: [2]float64{math.Inf(-1), math.Inf(-1)}}
	below := halfSpace{n: cadcore.Vec3{Y: 1}, d: h}
	for _, t := range tris {
		poly := clipPoly(t[:], below)
		for _, s := range cell {
			if len(poly) < 3 {
				break
			}
			poly = clipPoly(poly, s)
		}
		if len(poly) < 3 {
			continue
		}
		for _, p := range poly {
			pu, pv := p.Dot(u), p.Dot(v)
			w.lo = [2]float64{min(w.lo[0], pu), min(w.lo[1], pv)}
			w.hi = [2]float64{max(w.hi[0], pu), max(w.hi[1], pv)}
			w.pts = true
		}
		for k := 1; k+1 < len(poly); k++ {
			p0, p1, p2 := poly[0], poly[k], poly[k+1]
			ny := sign * p1.Sub(p0).Cross(p2.Sub(p0)).Y / 2
			if ny == 0 {
				continue
			}
			// The edge midpoints integrate quadratics over a triangle exactly.
			m := [3]cadcore.Vec3{p0.Add(p1).Scale(0.5), p1.Add(p2).Scale(0.5), p2.Add(p0).Scale(0.5)}
			mean := func(f func(cadcore.Vec3) float64) float64 { return (f(m[0]) + f(m[1]) + f(m[2])) / 3 }
			w.vol += ny * mean(func(p cadcore.Vec3) float64 { return p.Y - h })
			w.mx += ny * mean(func(p cadcore.Vec3) float64 { return p.X * (p.Y - h) })
			w.my += ny * mean(func(p cadcore.Vec3) float64 { return (p.Y*p.Y - h*h) / 2 })
			w.mz += ny * mean(func(p cadcore.Vec3) float64 { return p.Z * (p.Y - h) })
			w.a -= ny
			w.ax -= ny * mean(func(p cadcore.Vec3) float64 { return p.X })
			w.az -= ny * mean(func(p cadcore.Vec3) float64 { return p.Z })
			w.axx -= ny * mean(func(p cadcore.Vec3) float64 { return p.X * p.X })
			w.azz -= ny * mean(func(p cadcore.Vec3) float64 { return p.Z * p.Z })
			w.axz -= ny * mean(func(p cadcore.Vec3) float64 { return p.X * p.Z })
		}
	}
	return w
}

// sectionAxes returns the principal axes of a horizontal section from its second moments about its centroid: u the long axis, v the short one, and the second moments of area about each (about u the smaller). Near-equal moments snap so a square section keeps X as its long axis on every architecture.
func sectionAxes(cxx, czz, cxz float64) (u, v cadcore.Vec3, iu, iv float64) {
	tr := math.Abs(cxx) + math.Abs(czz)
	if math.Abs(cxz) <= 1e-9*tr {
		cxz = 0
	}
	switch {
	case cxz == 0 && cxx >= czz-1e-9*tr:
		u = cadcore.Vec3{X: 1}
	case cxz == 0:
		u = cadcore.Vec3{Z: 1}
	default:
		th := math.Atan2(2*cxz, cxx-czz) / 2
		u = cadcore.Vec3{X: math.Cos(th), Z: math.Sin(th)}
		if math.Abs(u.Z) > math.Abs(u.X) && u.Z < 0 || math.Abs(u.X) >= math.Abs(u.Z) && u.X < 0 {
			u = u.Scale(-1)
		}
	}
	// v completes a right-handed frame with up: u × v = +Y.
	v = cadcore.Vec3{X: u.Z, Z: -u.X}
	moment := func(a cadcore.Vec3) float64 { return a.X*a.X*cxx + 2*a.X*a.Z*cxz + a.Z*a.Z*czz }
	// The moment about u is the spread across it, along v.
	return u, v, moment(v), moment(u)
}

// floatBody computes b's buoyancy under opts; w is its node's world matrix.
func floatBody(b Body, w world, opts BuoyancyOptions) (*Buoyancy, string, error) {
	rho := opts.FluidDensity
	if rho == 0 {
		rho = DefaultFluidDensity
	}
	if len(b.solid) == 0 {
		return nil, "", fmt.Errorf("physprop: body %s has no solid to float", b.Node)
	}
	lo, hi := b.solid[0][0], b.solid[0][0]
	for _, t := range b.solid {
		for _, p := range t {
			lo = cadcore.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
			hi = cadcore.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
		}
	}
	// Work about the bounding box centre so far-off models keep their precision.
	ref := lo.Add(hi).Scale(0.5)
	tris := make([][3]cadcore.Vec3, len(b.solid))
	for i, t := range b.solid {
		tris[i] = [3]cadcore.Vec3{t[0].Sub(ref), t[1].Sub(ref), t[2].Sub(ref)}
	}
	ylo, yhi := lo.Y-ref.Y, hi.Y-ref.Y
	x, z := cadcore.Vec3{X: 1}, cadcore.Vec3{Z: 1}
	whole := submerged(tris, yhi, 1, nil, x, z)
	sign := 1.0
	if whole.vol < 0 {
		sign, whole.vol = -1, -whole.vol
	}
	if whole.vol <= 0 {
		return nil, "", fmt.Errorf("physprop: body %s encloses no volume to float", b.Node)
	}
	target := b.Mass / rho
	bu := &Buoyancy{FluidDensity: rho, Floats: target <= whole.vol, ReserveBuoyancy: r9(whole.vol*rho - b.Mass), Pontoons: []Pontoon{}}
	h := yhi
	if bu.Floats {
		// Submerged volume grows with h; bisect to the float64 resolution of the body's height.
		a, c := ylo, yhi
		for range 200 {
			mid := (a + c) / 2
			if mid == a || mid == c {
				break
			}
			if submerged(tris, mid, sign, nil, x, z).vol < target {
				a = mid
			} else {
				c = mid
			}
		}
		h = (a + c) / 2
	}
	sub := submerged(tris, h, sign, nil, x, z)
	if sub.vol <= 0 {
		return nil, "", fmt.Errorf("physprop: body %s displaces no water", b.Node)
	}
	bu.Waterline, bu.Draft, bu.Freeboard = r6(h+ref.Y), r6(h-ylo), r6(yhi-h)
	bu.SubmergedVolume = r9(sub.vol)
	cb := cadcore.Vec3{X: sub.mx / sub.vol, Y: sub.my / sub.vol, Z: sub.mz / sub.vol}
	bu.CenterOfBuoyancy = r9v(cb.Add(ref))
	g := cadcore.Vec3{X: b.WorldCenterOfMass[0], Y: b.WorldCenterOfMass[1], Z: b.WorldCenterOfMass[2]}.Sub(ref)

	// The section the pontoons are laid out over: the waterplane, or for a body that sinks its section through the centre of buoyancy.
	sec := sub
	if !bu.Floats {
		sec = submerged(tris, cb.Y, sign, nil, x, z)
	}
	var c cadcore.Vec3
	var u, v cadcore.Vec3
	var iu, iv float64
	if sec.a > 0 {
		c = cadcore.Vec3{X: sec.ax / sec.a, Z: sec.az / sec.a}
		u, v, iu, iv = sectionAxes(sec.axx-sec.a*c.X*c.X, sec.azz-sec.a*c.Z*c.Z, sec.axz-sec.a*c.X*c.Z)
	} else {
		c, u, v = cadcore.Vec3{X: cb.X, Z: cb.Z}, x, z
	}
	bg := g.Y - cb.Y
	if bu.Floats {
		bu.WaterplaneArea = r9(sub.a)
		bu.GMRoll, bu.GMPitch = r6(iu/sub.vol-bg), r6(iv/sub.vol-bg)
	} else {
		// Under water there is no waterplane: the body rights itself only with its centre of mass below its centre of buoyancy.
		bu.GMRoll, bu.GMPitch = r6(-bg), r6(-bg)
	}
	bu.RollAxis, bu.PitchAxis = r6v(u), r6v(v)
	bu.Stable = bu.GMRoll > 0 && bu.GMPitch > 0

	// Pontoons: a grid of cells over the submerged footprint, along the long axis and, for two columns, across it.
	n := opts.Pontoons
	nv := 1
	switch {
	case n == 0:
		nv = 2
		aspect := 4.0
		if iu > 0 {
			aspect = math.Sqrt(iv / iu)
		}
		n = nv * min(4, max(2, int(math.Round(2*aspect))))
	case n >= 4 && n%2 == 0:
		nv = 2
	}
	nu := n / nv
	foot := submerged(tris, h, sign, nil, u, v)
	c3 := cadcore.Vec3{X: c.X, Z: c.Z}
	ulo, uhi := foot.lo[0]-c3.Dot(u), foot.hi[0]-c3.Dot(u)
	vlo, vhi := foot.lo[1]-c3.Dot(v), foot.hi[1]-c3.Dot(v)
	inv, ok := w.inverse()
	if !ok {
		return nil, "", fmt.Errorf("physprop: body %s has a degenerate transform", b.Node)
	}
	var warn string
	for i := range nu {
		for j := range nv {
			u0, u1 := ulo+(uhi-ulo)*float64(i)/float64(nu), ulo+(uhi-ulo)*float64(i+1)/float64(nu)
			v0, v1 := vlo+(vhi-vlo)*float64(j)/float64(nv), vlo+(vhi-vlo)*float64(j+1)/float64(nv)
			var cell []halfSpace
			if i > 0 {
				cell = append(cell, halfSpace{n: u.Scale(-1), d: -(u0 + c3.Dot(u))})
			}
			if i < nu-1 {
				cell = append(cell, halfSpace{n: u, d: u1 + c3.Dot(u)})
			}
			if j > 0 {
				cell = append(cell, halfSpace{n: v.Scale(-1), d: -(v0 + c3.Dot(v))})
			}
			if j < nv-1 {
				cell = append(cell, halfSpace{n: v, d: v1 + c3.Dot(v)})
			}
			ci := submerged(tris, h, sign, cell, u, v)
			p := c3.Add(u.Scale((u0 + u1) / 2)).Add(v.Scale((v0 + v1) / 2))
			p.Y = (h + ylo) / 2
			vol := max(ci.vol, 0)
			if vol > 1e-12*sub.vol {
				p = cadcore.Vec3{X: ci.mx / ci.vol, Y: ci.my / ci.vol, Z: ci.mz / ci.vol}
			} else {
				vol = 0
				warn = fmt.Sprintf("body %s: some pontoons' cells hold no hull below the waterline and carry no force", b.Node)
			}
			// The sphere of the cell's displaced volume, no wider than the cell.
			r := math.Cbrt(3 * vol / (4 * math.Pi))
			r = min(r, (u1-u0)/2, (v1-v0)/2)
			wp := p.Add(ref)
			bu.Pontoons = append(bu.Pontoons, Pontoon{
				Name:          fmt.Sprintf("%s_pontoon%d", b.Node, len(bu.Pontoons)),
				Position:      r9v(wp),
				LocalPosition: r9v(inv.point(wp)),
				Radius:        r6(r),
				Volume:        r9(vol),
				ForceShare:    r9(vol / sub.vol),
				Force:         r9(rho * Gravity * vol),
			})
		}
	}
	return bu, warn, nil
}
