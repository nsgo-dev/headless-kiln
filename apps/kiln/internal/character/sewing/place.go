package sewing

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
)

// v3 is a point or direction in the body's world: metres, Y up, the body facing +Z with its left toward +X.
type v3 = [3]float64

func sub3(a, b v3) v3           { return v3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func add3(a, b v3) v3           { return v3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func scale3(a v3, s float64) v3 { return v3{a[0] * s, a[1] * s, a[2] * s} }
func dot3(a, b v3) float64      { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross3(a, b v3) v3 {
	return v3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func len3(a v3) float64 { return math.Sqrt(dot3(a, a)) }
func norm3(a v3) v3 {
	if l := len3(a); l > 0 {
		return scale3(a, 1/l)
	}
	return a
}

// Region is the part of the body a triangle belongs to, which the arrangement surfaces are fitted to.
type Region uint8

// The regions.
const (
	RegionOther Region = iota
	RegionTorso
	RegionArmL
	RegionArmR
	RegionLegL
	RegionLegR
)

// Body is what a garment is draped on: the body's triangles at rest in world space, the region of each, and its skeleton's joints at rest.
type Body struct {
	Tris    [][3]v3
	Regions []Region
	Joints  []Joint
}

// Joint is a skeleton joint at rest.
type Joint struct {
	Name string
	Pos  v3
}

// JointRegion is the region of the body a joint's weights belong to, by its humanoid role and whether it lies left (+X) of the body's middle, centerX.
func JointRegion(name string, pos v3, centerX float64) Region {
	left := pos[0] > centerX
	switch collision.ClassifyBoneRole(name) {
	case collision.RoleHips, collision.RoleSpine, collision.RoleChest:
		return RegionTorso
	case collision.RoleUpperArm, collision.RoleLowerArm:
		if left {
			return RegionArmL
		}
		return RegionArmR
	case collision.RoleUpperLeg, collision.RoleLowerLeg:
		if left {
			return RegionLegL
		}
		return RegionLegR
	}
	return RegionOther
}

// landmarks are the joints the arrangement surfaces hang from.
type landmarks struct {
	hips              v3
	shoulderReach     float64
	shoulder, wrist   [2]v3 // left, right
	hip, ankle        [2]v3
	haveArm, haveLeg  [2]bool
	shoulderY, center float64
}

// findLandmarks picks the joints by role: per side the highest upper-arm, hand, upper-leg and foot joint.
func findLandmarks(joints []Joint) (*landmarks, error) {
	l := &landmarks{}
	var hips *Joint
	for i := range joints {
		if collision.ClassifyBoneRole(joints[i].Name) == collision.RoleHips && (hips == nil || joints[i].Pos[1] > hips.Pos[1]) {
			hips = &joints[i]
		}
	}
	if hips == nil {
		return nil, fmt.Errorf("the body's skeleton has no hips joint")
	}
	l.hips, l.center = hips.Pos, hips.Pos[0]
	pick := func(role collision.BoneRole, side int) (v3, bool) {
		var best *Joint
		for i := range joints {
			j := &joints[i]
			if collision.ClassifyBoneRole(j.Name) != role || (j.Pos[0] > l.center) != (side == 0) {
				continue
			}
			if best == nil || j.Pos[1] > best.Pos[1] {
				best = j
			}
		}
		if best == nil {
			return v3{}, false
		}
		return best.Pos, true
	}
	for k := range 2 {
		var ok1, ok2, ok3, ok4 bool
		l.shoulder[k], ok1 = pick(collision.RoleUpperArm, k)
		l.wrist[k], ok2 = pick(collision.RoleHand, k)
		l.hip[k], ok3 = pick(collision.RoleUpperLeg, k)
		l.ankle[k], ok4 = pick(collision.RoleFoot, k)
		l.haveArm[k] = ok1 && ok2 && l.shoulder[k][1] > l.wrist[k][1]-0.5
		l.haveLeg[k] = ok3 && ok4 && l.hip[k][1] > l.ankle[k][1]
	}
	if !l.haveArm[0] || !l.haveArm[1] {
		return nil, fmt.Errorf("the body's skeleton has no upper arm and hand joints on both sides")
	}
	l.shoulderY = (l.shoulder[0][1] + l.shoulder[1][1]) / 2
	l.shoulderReach = 0.15 * (len3(sub3(l.shoulder[0], l.wrist[0])) + len3(sub3(l.shoulder[1], l.wrist[1]))) / 2
	return l, nil
}

// topOfShoulders raises the torso surfaces' anchor from the shoulder joints to the top of the shoulders: the highest arm vertex within shoulderReach of either shoulder joint.
func (l *landmarks) topOfShoulders(verts []v3, regions []Region) {
	top := math.Inf(-1)
	for i, p := range verts {
		if regions[i] != RegionArmL && regions[i] != RegionArmR {
			continue
		}
		for _, s := range l.shoulder {
			if len3(sub3(p, s)) < l.shoulderReach {
				top = max(top, p[1])
			}
		}
	}
	if !math.IsInf(top, -1) {
		l.shoulderY = top
	}
}

// surface is an arrangement surface: a cylinder of elliptic section round axis o + y·u, whose point at arc length s from the panel's centre line runs from n0 toward t, the panel's right as seen from outside.
type surface struct {
	o, u, n0, t v3
	region      Region
	// shoulders, on a torso surface, are the shoulder joints whose arm vertices within shoulderReach also size the rings, so the torso's top rings take in the shoulders.
	shoulders     []v3
	shoulderReach float64
	wrap          bool
}

func (l *landmarks) surface(name string) (surface, error) {
	up := v3{0, 1, 0}
	torso := func(n0 v3) surface {
		return surface{o: v3{l.hips[0], l.shoulderY, l.hips[2]}, u: up, n0: n0, t: cross3(up, n0), region: RegionTorso, shoulders: l.shoulder[:], shoulderReach: l.shoulderReach}
	}
	limb := func(top, bottom v3, ref v3, r Region) surface {
		u := norm3(sub3(top, bottom))
		n0 := norm3(sub3(ref, scale3(u, dot3(ref, u))))
		return surface{o: top, u: u, n0: n0, t: cross3(u, n0), region: r, wrap: true}
	}
	switch name {
	case SurfaceFront:
		return torso(v3{0, 0, 1}), nil
	case SurfaceBack:
		return torso(v3{0, 0, -1}), nil
	case SurfaceLeft:
		return torso(v3{1, 0, 0}), nil
	case SurfaceRight:
		return torso(v3{-1, 0, 0}), nil
	case SurfaceLeftArm, SurfaceRightArm:
		k := 0
		if name == SurfaceRightArm {
			k = 1
		}
		return limb(l.shoulder[k], l.wrist[k], up, [2]Region{RegionArmL, RegionArmR}[k]), nil
	case SurfaceLeftLeg, SurfaceRightLeg:
		k := 0
		if name == SurfaceRightLeg {
			k = 1
		}
		if !l.haveLeg[k] {
			return surface{}, fmt.Errorf("the body's skeleton has no %s upper leg and foot joints", strings.TrimSuffix(name, "-leg"))
		}
		return limb(l.hip[k], l.ankle[k], v3{0, 0, 1}, [2]Region{RegionLegL, RegionLegR}[k]), nil
	}
	return surface{}, fmt.Errorf("no surface %q", name)
}

// ellipse is a section of semi-axis a along t and b along n0, centred c from the surface's axis, with its arc length tabulated from the centre line.
type ellipse struct {
	a, b, ct, cn float64
	phi, arc     []float64
	perimeter    float64
}

// ellipseSamples is how finely an arrangement ellipse's arc length is tabulated.
const ellipseSamples = 2048

func newEllipse(a, b, ct, cn float64) *ellipse {
	e := &ellipse{a: a, b: b, ct: ct, cn: cn}
	e.phi = make([]float64, ellipseSamples+1)
	e.arc = make([]float64, ellipseSamples+1)
	prev := v2{b, 0}
	for k := range e.phi {
		phi := -math.Pi + 2*math.Pi*float64(k)/ellipseSamples
		p := v2{b * math.Cos(phi), a * math.Sin(phi)}
		e.phi[k] = phi
		if k > 0 {
			e.arc[k] = e.arc[k-1] + len2(sub2(p, prev))
		}
		prev = p
	}
	e.perimeter = e.arc[ellipseSamples]
	// arc length from phi = 0, the centre line
	mid := e.arc[ellipseSamples/2]
	for k := range e.arc {
		e.arc[k] -= mid
	}
	return e
}

// angle is the angle at arc length s from the centre line, wrapping round past half the perimeter.
func (e *ellipse) angle(s float64) float64 {
	turns := math.Floor((s + e.perimeter/2) / e.perimeter)
	s -= turns * e.perimeter
	lo, hi := 0, ellipseSamples
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if e.arc[mid] <= s {
			lo = mid
		} else {
			hi = mid
		}
	}
	t := 0.0
	if d := e.arc[hi] - e.arc[lo]; d > 0 {
		t = (s - e.arc[lo]) / d
	}
	return e.phi[lo] + t*(e.phi[hi]-e.phi[lo]) + turns*2*math.Pi
}

// holds reports whether a body vertex in region r sizes the surface: one of its own region's, or on a torso surface one of an arm's near the shoulder.
func (sf *surface) holds(p v3, r Region) bool {
	if r == sf.region {
		return true
	}
	if r != RegionArmL && r != RegionArmR {
		return false
	}
	for _, s := range sf.shoulders {
		if len3(sub3(p, s)) < sf.shoulderReach {
			return true
		}
	}
	return false
}

// ringAt is ring e's point at arc length s and height y, both in metres.
func (sf *surface) ringAt(e *ellipse, s, y float64) v3 {
	phi := e.angle(s)
	p := add3(sf.o, scale3(sf.u, y))
	p = add3(p, scale3(sf.n0, e.cn+e.b*math.Cos(phi)))
	return add3(p, scale3(sf.t, e.ct+e.a*math.Sin(phi)))
}

// loft is a panel's arrangement surface: a ring every dy metres of height from y0, blended between.
type loft struct {
	y0, dy float64
	rings  []*ellipse
}

// at is the loft's point at arc length s and height y, both in metres.
func (lf *loft) at(sf *surface, s, y float64) v3 {
	if len(lf.rings) == 1 {
		return sf.ringAt(lf.rings[0], s, y)
	}
	f := (y - lf.y0) / lf.dy
	i := min(max(int(math.Floor(f)), 0), len(lf.rings)-2)
	t := min(max(f-float64(i), 0), 1)
	p0, p1 := sf.ringAt(lf.rings[i], s, y), sf.ringAt(lf.rings[i+1], s, y)
	return add3(scale3(p0, 1-t), scale3(p1, t))
}

// loftStep is the height between a torso loft's rings, and loftReach how far above and below a ring the body's vertices size it.
const (
	loftStep   = 0.01
	loftReach  = 0.04
	loftSmooth = 3
)

// fit sizes a panel's arrangement surface to the body region's vertices near the panel's placed points pts (arc length and height in metres): each ring the region's extent there plus the clearance d, grown until the panel's arc at that height reaches no more than a third of the way round either side of its centre line, or round all of it for a wrapping surface. A torso surface follows the body's section ring by ring; a limb's is one cylinder.
func (sf *surface) fit(verts []v3, regions []Region, pts []v2, d float64) *loft {
	y0, y1 := math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		y0, y1 = min(y0, p[1]), max(y1, p[1])
	}
	lofted := sf.region == RegionTorso
	n := 1
	if lofted {
		y0, y1 = y0-loftStep, y1+loftStep
		n = max(2, int(math.Ceil((y1-y0)/loftStep))+1)
	}
	type ext struct {
		lo, hi v2
		ok     bool
	}
	exts := make([]ext, n)
	for b := range exts {
		exts[b].lo, exts[b].hi = v2{math.Inf(1), math.Inf(1)}, v2{math.Inf(-1), math.Inf(-1)}
	}
	bin := func(y float64) (int, int) {
		if !lofted {
			return 0, 0
		}
		return max(0, int(math.Ceil((y-loftReach-y0)/loftStep))), min(n-1, int(math.Floor((y+loftReach-y0)/loftStep)))
	}
	scan := func(all bool) {
		for i, p := range verts {
			if !sf.holds(p, regions[i]) {
				continue
			}
			q := sub3(p, sf.o)
			y := dot3(q, sf.u)
			if !all && !lofted && (y < y0-0.02 || y > y1+0.02) {
				continue
			}
			b0, b1 := bin(y)
			if all {
				b0, b1 = 0, n-1
			}
			tn := v2{dot3(q, sf.t), dot3(q, sf.n0)}
			for b := b0; b <= b1; b++ {
				e := &exts[b]
				e.lo, e.hi, e.ok = v2{min(e.lo[0], tn[0]), min(e.lo[1], tn[1])}, v2{max(e.hi[0], tn[0]), max(e.hi[1], tn[1])}, true
			}
		}
	}
	scan(false)
	found := false
	for _, e := range exts {
		found = found || e.ok
	}
	if !found {
		scan(true)
	}
	// Rings with no body vertices near them take the nearest ring's extent.
	for b := range exts {
		if exts[b].ok {
			continue
		}
		for k := 1; k < n; k++ {
			if b-k >= 0 && exts[b-k].ok {
				exts[b] = exts[b-k]
				break
			}
			if b+k < n && exts[b+k].ok {
				exts[b] = exts[b+k]
				break
			}
		}
	}
	// What each ring must hold: the panel's widest arc near its height.
	need := make([]float64, n)
	xlo, xhi := make([]float64, n), make([]float64, n)
	for b := range n {
		xlo[b], xhi[b] = math.Inf(1), math.Inf(-1)
	}
	for _, p := range pts {
		b0, b1 := 0, n-1
		if lofted {
			c := int(math.Round((p[1] - y0) / loftStep))
			b0, b1 = max(0, c-loftSmooth), min(n-1, c+loftSmooth)
		}
		for b := b0; b <= b1; b++ {
			xlo[b], xhi[b] = min(xlo[b], p[0]), max(xhi[b], p[0])
		}
	}
	for b := range n {
		if math.IsInf(xlo[b], 1) {
			continue
		}
		need[b] = 3 * max(math.Abs(xlo[b]), math.Abs(xhi[b])) // a half-surface panel reaches at most a third of the way round either side, so the front and back may overlap a little at the sides
		if sf.wrap {
			need[b] = xhi[b] - xlo[b]
		}
		need[b] /= 0.95
	}
	axes := make([][4]float64, n)
	for b, e := range exts {
		a, bb, ct, cn := 0.05, 0.05, 0.0, 0.0
		if e.ok {
			a, bb = (e.hi[0]-e.lo[0])/2, (e.hi[1]-e.lo[1])/2
			ct, cn = (e.hi[0]+e.lo[0])/2, (e.hi[1]+e.lo[1])/2
		}
		a, bb = max(a, 0.01)+d, max(bb, 0.01)+d
		if per := newEllipse(a, bb, ct, cn).perimeter; need[b] > per {
			a, bb = a*need[b]/per, bb*need[b]/per
		}
		axes[b] = [4]float64{a, bb, ct, cn}
	}
	lf := &loft{y0: y0, dy: loftStep}
	for b := range n {
		var sum [4]float64
		cnt := 0
		for k := max(0, b-loftSmooth); k <= min(n-1, b+loftSmooth); k++ {
			for c := range 4 {
				sum[c] += axes[k][c]
			}
			cnt++
		}
		lf.rings = append(lf.rings, newEllipse(sum[0]/float64(cnt), sum[1]/float64(cnt), sum[2]/float64(cnt), sum[3]/float64(cnt)))
	}
	return lf
}
