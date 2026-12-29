package sceneprop

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural RPG/action game weapon types for BuildWeapon.
const (
	WeaponTypeSword  = "sword"
	WeaponTypeAxe    = "axe"
	WeaponTypeSpear  = "spear"
	WeaponTypeShield = "shield"
	WeaponTypeStaff  = "staff"
	WeaponTypeBow    = "bow"
	WeaponTypeHammer = "hammer"
	WeaponTypeDagger = "dagger"
)

// Default scale, seed, and material colors for procedural game weapons.
const (
	DefaultWeaponScale         = 1.0
	DefaultWeaponSeed          = int64(1)
	DefaultWeaponMetalColor    = "#b8c0c8"
	DefaultWeaponGuardColor    = "#c49a45"
	DefaultWeaponGripColor     = "#4a2e1b"
	DefaultWeaponWoodColor     = "#7a4f2a"
	DefaultWeaponEmissiveColor = "#44ccff"

	weaponMetalRoughness    = 0.26
	weaponMetalMetallic     = 0.92
	weaponGuardRoughness    = 0.32
	weaponGuardMetallic     = 0.88
	weaponGripRoughness     = 0.82
	weaponWoodRoughness     = 0.76
	weaponEmissiveRoughness = 0.12
	weaponEmissiveMetallic  = 0.05
	weaponEmissiveStrength  = 2.8
)

// WeaponKitTypes returns all 8 procedural RPG weapon types in canonical kit order.
func WeaponKitTypes() []string {
	return []string{
		WeaponTypeSword,
		WeaponTypeAxe,
		WeaponTypeSpear,
		WeaponTypeShield,
		WeaponTypeStaff,
		WeaponTypeBow,
		WeaponTypeHammer,
		WeaponTypeDagger,
	}
}

// WeaponSpec configures procedural game weapon and equipment generation.
// All weapons use a grip-center origin at (0, 0, 0) pointing along +Y so they
// attach directly to a character's WeaponSocket bone.
type WeaponSpec struct {
	Type          string  `json:"type"`
	Scale         float64 `json:"scale,omitempty"`
	Seed          int64   `json:"seed,omitempty"`
	MetalColor    string  `json:"metalColor,omitempty"`
	GuardColor    string  `json:"guardColor,omitempty"`
	GripColor     string  `json:"gripColor,omitempty"`
	WoodColor     string  `json:"woodColor,omitempty"`
	EmissiveColor string  `json:"emissiveColor,omitempty"`
}

// WeaponStats summarizes a generated procedural weapon mesh.
type WeaponStats struct {
	Type        string         `json:"type"`
	Scale       float64        `json:"scale"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type resolvedWeaponSpec struct {
	weaponType    string
	scale         float64
	seed          int64
	metalColor    math3d.Vec4
	guardColor    math3d.Vec4
	gripColor     math3d.Vec4
	woodColor     math3d.Vec4
	emissiveColor math3d.Vec4
}

func resolveWeaponSpec(spec WeaponSpec) (resolvedWeaponSpec, error) {
	weaponType := strings.ToLower(strings.TrimSpace(spec.Type))
	if weaponType == "" {
		weaponType = WeaponTypeSword
	}
	valid := false
	for _, t := range WeaponKitTypes() {
		if weaponType == t {
			valid = true
			break
		}
	}
	if !valid {
		return resolvedWeaponSpec{}, fmt.Errorf("scene: unsupported weapon type %q (want one of: %s)", spec.Type, strings.Join(WeaponKitTypes(), ", "))
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultWeaponScale
	}
	if !IsPositiveFinite(scale) {
		return resolvedWeaponSpec{}, fmt.Errorf("scene: weapon scale must be positive, got %v", spec.Scale)
	}

	parseColor := func(raw, def, label string) (math3d.Vec4, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		col, err := scenescatter.ParseCurveColor(s)
		if err != nil {
			return math3d.Vec4{}, diag.Usagef("-%s: %v", label, err)
		}
		return col, nil
	}

	metalCol, err := parseColor(spec.MetalColor, DefaultWeaponMetalColor, "metal-color")
	if err != nil {
		return resolvedWeaponSpec{}, err
	}
	guardCol, err := parseColor(spec.GuardColor, DefaultWeaponGuardColor, "guard-color")
	if err != nil {
		return resolvedWeaponSpec{}, err
	}
	gripCol, err := parseColor(spec.GripColor, DefaultWeaponGripColor, "grip-color")
	if err != nil {
		return resolvedWeaponSpec{}, err
	}
	woodCol, err := parseColor(spec.WoodColor, DefaultWeaponWoodColor, "wood-color")
	if err != nil {
		return resolvedWeaponSpec{}, err
	}
	emissiveCol, err := parseColor(spec.EmissiveColor, DefaultWeaponEmissiveColor, "emissive-color")
	if err != nil {
		return resolvedWeaponSpec{}, err
	}

	return resolvedWeaponSpec{
		weaponType:    weaponType,
		scale:         scale,
		seed:          spec.Seed,
		metalColor:    metalCol,
		guardColor:    guardCol,
		gripColor:     gripCol,
		woodColor:     woodCol,
		emissiveColor: emissiveCol,
	}, nil
}

// weaponMeshBuilder extends propMeshBuilder with hard-surface lofting, curved sweeps,
// bevelled blades, and faceted crystal primitives.
type weaponMeshBuilder struct {
	PropMeshBuilder
}

func wVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func wVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func wVecLerp(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

// addFacetedTri adds a triangle with its geometric outward normal computed from CCW winding.
func (b *weaponMeshBuilder) addFacetedTri(p0, p1, p2 [3]float64) {
	n := scenescatter.SVecCross(wVecSub(p1, p0), wVecSub(p2, p0))
	if scenescatter.CVecDot(n, n) <= 1e-18 {
		return
	}
	b.AddTri(p0, p1, p2, n)
}

// addFacetedQuad splits a quad into two faceted triangles with geometric outward normals.
// Vertices (p0, p1, p2, p3) should be ordered CCW as seen from outside.
func (b *weaponMeshBuilder) addFacetedQuad(p0, p1, p2, p3 [3]float64) {
	n1 := scenescatter.SVecCross(wVecSub(p1, p0), wVecSub(p2, p0))
	n2 := scenescatter.SVecCross(wVecSub(p2, p0), wVecSub(p3, p0))
	nSum := PVecAdd(n1, n2)
	if scenescatter.CVecDot(nSum, nSum) <= 1e-18 {
		if scenescatter.CVecDot(n1, n1) > 1e-18 {
			b.AddTri(p0, p1, p2, n1)
		}
		if scenescatter.CVecDot(n2, n2) > 1e-18 {
			b.AddTri(p0, p2, p3, n2)
		}
		return
	}
	nu := scenescatter.CVecNormalize(nSum)
	if scenescatter.CVecDot(n1, n1) > 1e-18 {
		b.AddTri(p0, p1, p2, nu)
	}
	if scenescatter.CVecDot(n2, n2) > 1e-18 {
		b.AddTri(p0, p2, p3, nu)
	}
}

// weaponRingCentroid returns the arithmetic mean of a closed vertex ring.
func weaponRingCentroid(ring [][3]float64) [3]float64 {
	var c [3]float64
	for _, p := range ring {
		c[0] += p[0]
		c[1] += p[1]
		c[2] += p[2]
	}
	inv := 1.0 / float64(len(ring))
	return [3]float64{c[0] * inv, c[1] * inv, c[2] * inv}
}

// addLoftedRings connects a sequence of closed N-vertex rings into a watertight loft.
// Each ring must have the same vertex count >= 3, ordered clockwise when viewed from
// the advancing direction (ring[i] -> ring[i+1]) so outward normals face away from the
// ring centerline. When smooth is false, crisp hard-surface faceted normals are emitted.
func (b *weaponMeshBuilder) AddLoftedRings(rings [][][3]float64, capStart, capEnd, smooth bool) {
	if len(rings) < 2 || len(rings[0]) < 3 {
		return
	}
	nRing := len(rings)
	nSeg := len(rings[0])

	// Precompute cumulative V along the loft and ring centroids for outward orientation checks.
	centroids := make([][3]float64, nRing)
	vCoord := make([]float64, nRing)
	for ri := range nRing {
		centroids[ri] = weaponRingCentroid(rings[ri])
		if ri > 0 {
			vCoord[ri] = vCoord[ri-1] + wVecLen(wVecSub(centroids[ri], centroids[ri-1]))
		}
	}

	// Precompute smooth vertex normals if requested.
	var smoothN [][][3]float64
	if smooth {
		smoothN = make([][][3]float64, nRing)
		for ri := range nRing {
			smoothN[ri] = make([][3]float64, nSeg)
		}
		for ri := 0; ri < nRing-1; ri++ {
			cMid := wVecLerp(centroids[ri], centroids[ri+1], 0.5)
			for si := range nSeg {
				sj := (si + 1) % nSeg
				p0 := rings[ri][si]
				p1 := rings[ri][sj]
				p2 := rings[ri+1][sj]
				p3 := rings[ri+1][si]
				fn := PVecAdd(
					scenescatter.SVecCross(wVecSub(p1, p0), wVecSub(p2, p0)),
					scenescatter.SVecCross(wVecSub(p2, p0), wVecSub(p3, p0)),
				)
				if scenescatter.CVecDot(fn, fn) <= 1e-18 {
					continue
				}
				fMid := PVecScale(PVecAdd(PVecAdd(p0, p1), PVecAdd(p2, p3)), 0.25)
				if scenescatter.CVecDot(fn, wVecSub(fMid, cMid)) < 0 {
					fn = PVecScale(fn, -1)
				}
				fn = scenescatter.CVecNormalize(fn)
				smoothN[ri][si] = PVecAdd(smoothN[ri][si], fn)
				smoothN[ri][sj] = PVecAdd(smoothN[ri][sj], fn)
				smoothN[ri+1][sj] = PVecAdd(smoothN[ri+1][sj], fn)
				smoothN[ri+1][si] = PVecAdd(smoothN[ri+1][si], fn)
			}
		}
		for ri := range nRing {
			for si := range nSeg {
				if scenescatter.CVecDot(smoothN[ri][si], smoothN[ri][si]) > 1e-18 {
					smoothN[ri][si] = scenescatter.CVecNormalize(smoothN[ri][si])
				} else {
					dir := wVecSub(rings[ri][si], centroids[ri])
					if scenescatter.CVecDot(dir, dir) > 1e-18 {
						smoothN[ri][si] = scenescatter.CVecNormalize(dir)
					} else {
						smoothN[ri][si] = [3]float64{0, 1, 0}
					}
				}
			}
		}
	}

	for ri := 0; ri < nRing-1; ri++ {
		cMid := wVecLerp(centroids[ri], centroids[ri+1], 0.5)
		// Compute ring perimeter for world-scale U coordinates.
		uAcc := make([]float64, nSeg+1)
		for si := range nSeg {
			sj := (si + 1) % nSeg
			d0 := wVecLen(wVecSub(rings[ri][sj], rings[ri][si]))
			d1 := wVecLen(wVecSub(rings[ri+1][sj], rings[ri+1][si]))
			uAcc[si+1] = uAcc[si] + 0.5*(d0+d1)
		}

		for si := range nSeg {
			sj := (si + 1) % nSeg
			p0 := rings[ri][si]
			p1 := rings[ri][sj]
			p2 := rings[ri+1][sj]
			p3 := rings[ri+1][si]

			fMid := PVecScale(PVecAdd(PVecAdd(p0, p1), PVecAdd(p2, p3)), 0.25)
			outDir := wVecSub(fMid, cMid)

			if !smooth {
				n1 := scenescatter.SVecCross(wVecSub(p1, p0), wVecSub(p2, p0))
				n2 := scenescatter.SVecCross(wVecSub(p2, p0), wVecSub(p3, p0))
				nSum := PVecAdd(n1, n2)
				if scenescatter.CVecDot(nSum, nSum) <= 1e-18 {
					continue
				}
				if scenescatter.CVecDot(nSum, outDir) < 0 {
					nSum = PVecScale(nSum, -1)
				}
				nu := scenescatter.CVecNormalize(nSum)
				if scenescatter.CVecDot(n1, n1) > 1e-18 {
					b.AddTri(p0, p1, p2, nu)
				}
				if scenescatter.CVecDot(n2, n2) > 1e-18 {
					b.AddTri(p0, p2, p3, nu)
				}
				continue
			}

			n0 := smoothN[ri][si]
			n1 := smoothN[ri][sj]
			n2 := smoothN[ri+1][sj]
			n3 := smoothN[ri+1][si]

			// Verify outward winding.
			e1 := wVecSub(p1, p0)
			e2 := wVecSub(p2, p0)
			if scenescatter.CVecDot(scenescatter.SVecCross(e1, e2), outDir) < 0 {
				p1, p3 = p3, p1
				n1, n3 = n3, n1
			}

			u0 := float32(uAcc[si])
			u1 := float32(uAcc[si+1])
			v0 := float32(vCoord[ri])
			v1 := float32(vCoord[ri+1])

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos,
				math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
				math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
				math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
				math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
			)
			b.Nrm = append(b.Nrm,
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
				math3d.Vec3{X: float32(n2[0]), Y: float32(n2[1]), Z: float32(n2[2])},
				math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])},
			)
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}

	if capStart {
		c := centroids[0]
		tan := wVecSub(centroids[0], centroids[1])
		if scenescatter.CVecDot(tan, tan) <= 1e-18 {
			tan = [3]float64{0, -1, 0}
		}
		capN := scenescatter.CVecNormalize(tan)
		for si := range nSeg {
			sj := (si + 1) % nSeg
			b.AddTri(c, rings[0][sj], rings[0][si], capN)
		}
	}
	if capEnd {
		c := centroids[nRing-1]
		tan := wVecSub(centroids[nRing-1], centroids[nRing-2])
		if scenescatter.CVecDot(tan, tan) <= 1e-18 {
			tan = [3]float64{0, 1, 0}
		}
		capN := scenescatter.CVecNormalize(tan)
		for si := range nSeg {
			sj := (si + 1) % nSeg
			b.AddTri(c, rings[nRing-1][si], rings[nRing-1][sj], capN)
		}
	}
}

// addRingToTip closes the final ring of a blade or spike smoothly to a sharp point.
func (b *weaponMeshBuilder) AddRingToTip(ring [][3]float64, tip [3]float64) {
	nSeg := len(ring)
	c := weaponRingCentroid(ring)
	for si := range nSeg {
		sj := (si + 1) % nSeg
		p0 := ring[si]
		p1 := ring[sj]
		n := scenescatter.SVecCross(wVecSub(p1, p0), wVecSub(tip, p0))
		if scenescatter.CVecDot(n, n) <= 1e-18 {
			continue
		}
		mid := PVecScale(PVecAdd(PVecAdd(p0, p1), tip), 1.0/3.0)
		if scenescatter.CVecDot(n, wVecSub(mid, c)) < 0 {
			n = PVecScale(n, -1)
		}
		b.AddTri(p0, p1, tip, n)
	}
}

// polygonRing returns a regular or elliptical N-gon ring in the XZ plane at height y.
func polygonRing(y, rx, rz float64, segs int, phase float64) [][3]float64 {
	ring := make([][3]float64, segs)
	for i := range segs {
		a := phase + 2.0*math.Pi*float64(i)/float64(segs)
		ring[i] = [3]float64{rx * math.Cos(a), y, -rz * math.Sin(a)}
	}
	return ring
}

// weaponCurveFrame defines a local orthonormal coordinate frame along a 3D spine curve.
type weaponCurveFrame struct {
	pos [3]float64
	u   [3]float64 // local X
	v   [3]float64 // local Z
	sx  float64    // profile scale along u
	sy  float64    // profile scale along v
}

// addCurveLoft sweeps a 2D closed profile along a slice of weaponCurveFrames.
func (b *weaponMeshBuilder) addCurveLoft(frames []weaponCurveFrame, profile [][2]float64, capStart, capEnd, smooth bool) {
	if len(frames) < 2 || len(profile) < 3 {
		return
	}
	rings := make([][][3]float64, len(frames))
	for fi, fr := range frames {
		ring := make([][3]float64, len(profile))
		for pi, pt := range profile {
			ring[pi] = PVecAdd(fr.pos, PVecAdd(PVecScale(fr.u, pt[0]*fr.sx), PVecScale(fr.v, pt[1]*fr.sy)))
		}
		rings[fi] = ring
	}
	b.AddLoftedRings(rings, capStart, capEnd, smooth)
}

// buildCurveFrames constructs parallel-transported orthonormal frames along a 3D polyline.
func buildCurveFrames(pts [][3]float64, initUp [3]float64, sx, sy []float64) []weaponCurveFrame {
	n := len(pts)
	frames := make([]weaponCurveFrame, n)
	var prevT, prevU [3]float64
	for i := range n {
		var tan [3]float64
		switch {
		case i == 0:
			tan = wVecSub(pts[1], pts[0])
		case i == n-1:
			tan = wVecSub(pts[n-1], pts[n-2])
		default:
			tan = wVecSub(pts[i+1], pts[i-1])
		}
		tan = scenescatter.CVecNormalize(tan)
		var u, v [3]float64
		if i == 0 {
			u = scenescatter.SVecCross(initUp, tan)
			if scenescatter.CVecDot(u, u) <= 1e-12 {
				u = scenescatter.SVecCross([3]float64{1, 0, 0}, tan)
			}
			u = scenescatter.CVecNormalize(u)
			v = scenescatter.CVecNormalize(scenescatter.SVecCross(tan, u))
		} else {
			// Project previous U perpendicular to new tangent for twist-free parallel transport.
			u = wVecSub(prevU, PVecScale(tan, scenescatter.CVecDot(prevU, tan)))
			if scenescatter.CVecDot(u, u) <= 1e-12 {
				u = scenescatter.SVecCross(prevT, tan)
			}
			u = scenescatter.CVecNormalize(u)
			v = scenescatter.CVecNormalize(scenescatter.SVecCross(tan, u))
		}
		prevT = tan
		prevU = u
		frames[i] = weaponCurveFrame{
			pos: pts[i],
			u:   u,
			v:   v,
			sx:  sx[i],
			sy:  sy[i],
		}
	}
	return frames
}

// chamferedRectProfile returns an 8-point chamfered rectangle unit profile in [-1, 1]^2.
func chamferedRectProfile(chamfer float64) [][2]float64 {
	c := 1.0 - chamfer
	return [][2]float64{
		{c, 1},
		{1, c},
		{1, -c},
		{c, -1},
		{-c, -1},
		{-1, -c},
		{-1, c},
		{-c, 1},
	}
}

// regularProfile returns an N-sided regular polygon unit profile.
func regularProfile(n int, phase float64) [][2]float64 {
	p := make([][2]float64, n)
	for i := range n {
		a := phase + 2.0*math.Pi*float64(i)/float64(n)
		p[i] = [2]float64{math.Cos(a), math.Sin(a)}
	}
	return p
}

// addWrappedGrip emits a ribbed leather-wrapped handle centered between y0 and y1.
func (b *weaponMeshBuilder) addWrappedGrip(y0, y1, rx, rz float64, ribs int, segs int) {
	if ribs < 2 {
		ribs = 2
	}
	steps := ribs * 2
	rings := make([][][3]float64, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		y := y0 + (y1-y0)*t
		// Gentle palm swell in the middle plus raised leather wrap ribs.
		swell := 1.0 + 0.08*math.Sin(math.Pi*t)
		rib := 1.0
		if i > 0 && i < steps {
			if i%2 == 1 {
				rib = 1.06
			} else {
				rib = 0.96
			}
		}
		rings = append(rings, polygonRing(y, rx*swell*rib, rz*swell*rib, segs, 0))
	}
	b.AddLoftedRings(rings, true, true, true)
}

// addFacetedCrystalOrb emits a faceted crystal orb (octahedral/geodesic diamond sphere)
// centered at center with radius r.
func (b *weaponMeshBuilder) addFacetedCrystalOrb(center [3]float64, r float64, latBands, lonSegs int) {
	if latBands < 3 {
		latBands = 3
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	south := [3]float64{center[0], center[1] - r, center[2]}
	north := [3]float64{center[0], center[1] + r, center[2]}

	rings := make([][][3]float64, latBands-1)
	for bi := 1; bi < latBands; bi++ {
		phi := -0.5*math.Pi + math.Pi*float64(bi)/float64(latBands)
		y := center[1] + r*math.Sin(phi)
		rad := r * math.Cos(phi)
		phase := 0.0
		if bi%2 == 1 {
			phase = math.Pi / float64(lonSegs)
		}
		ring := make([][3]float64, lonSegs)
		for si := range lonSegs {
			a := phase + 2.0*math.Pi*float64(si)/float64(lonSegs)
			ring[si] = [3]float64{center[0] + rad*math.Cos(a), y, center[2] - rad*math.Sin(a)}
		}
		rings[bi-1] = ring
	}

	// Bottom cap fan from south pole.
	for si := range lonSegs {
		sj := (si + 1) % lonSegs
		p0 := rings[0][si]
		p1 := rings[0][sj]
		n := scenescatter.SVecCross(wVecSub(p1, south), wVecSub(p0, south))
		mid := PVecScale(PVecAdd(PVecAdd(south, p0), p1), 1.0/3.0)
		if scenescatter.CVecDot(n, wVecSub(mid, center)) < 0 {
			n = PVecScale(n, -1)
		}
		b.AddTri(south, p1, p0, n)
	}

	// Middle faceted bands.
	for bi := 0; bi < len(rings)-1; bi++ {
		r0, r1 := rings[bi], rings[bi+1]
		for si := range lonSegs {
			sj := (si + 1) % lonSegs
			p0, p1, p2, p3 := r0[si], r0[sj], r1[sj], r1[si]
			// Split into two crisp crystal facets.
			for _, tri := range [2][3][3]float64{{p0, p1, p2}, {p0, p2, p3}} {
				n := scenescatter.SVecCross(wVecSub(tri[1], tri[0]), wVecSub(tri[2], tri[0]))
				mid := PVecScale(PVecAdd(PVecAdd(tri[0], tri[1]), tri[2]), 1.0/3.0)
				if scenescatter.CVecDot(n, wVecSub(mid, center)) < 0 {
					n = PVecScale(n, -1)
				}
				b.AddTri(tri[0], tri[1], tri[2], n)
			}
		}
	}

	// Top cap fan to north pole.
	topRing := rings[len(rings)-1]
	for si := range lonSegs {
		sj := (si + 1) % lonSegs
		p0 := topRing[si]
		p1 := topRing[sj]
		n := scenescatter.SVecCross(wVecSub(p0, north), wVecSub(p1, north))
		mid := PVecScale(PVecAdd(PVecAdd(north, p0), p1), 1.0/3.0)
		if scenescatter.CVecDot(n, wVecSub(mid, center)) < 0 {
			n = PVecScale(n, -1)
		}
		b.AddTri(north, p0, p1, n)
	}
}

// BuildWeapon generates a deterministic procedural RPG/action game weapon with a
// grip-center origin at (0, 0, 0) pointing along +Y, clean hard-surface bevels,
// world-scale UVs, unit normals, glTF tangents, and named PBR material slots
// ("metal", "guard", "grip", "wood", "emissive").
func BuildWeapon(spec WeaponSpec) (*sceneclothedit1.Scene, WeaponStats, error) {
	norm, err := resolveWeaponSpec(spec)
	if err != nil {
		return nil, WeaponStats{}, err
	}

	rng := NewPropRNG(norm.seed)
	var metalB, guardB, gripB, woodB, emissiveB weaponMeshBuilder

	switch norm.weaponType {
	case WeaponTypeSword:
		buildWeaponSword(&metalB, &guardB, &gripB, norm.scale, rng)
	case WeaponTypeAxe:
		buildWeaponAxe(&metalB, &guardB, &gripB, &woodB, norm.scale, rng)
	case WeaponTypeSpear:
		buildWeaponSpear(&metalB, &guardB, &gripB, &woodB, norm.scale, rng)
	case WeaponTypeShield:
		buildWeaponShield(&metalB, &guardB, &gripB, &woodB, norm.scale, rng)
	case WeaponTypeStaff:
		buildWeaponStaff(&metalB, &guardB, &gripB, &woodB, &emissiveB, norm.scale, rng)
	case WeaponTypeBow:
		buildWeaponBow(&guardB, &gripB, &woodB, norm.scale, rng)
	case WeaponTypeHammer:
		buildWeaponHammer(&metalB, &guardB, &gripB, &woodB, norm.scale, rng)
	case WeaponTypeDagger:
		buildWeaponDagger(&metalB, &guardB, &gripB, norm.scale, rng)
	}

	type slotSpec struct {
		name      string
		builder   *weaponMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []slotSpec{
		{name: "metal", builder: &metalB, color: norm.metalColor, roughness: weaponMetalRoughness, metallic: weaponMetalMetallic},
		{name: "guard", builder: &guardB, color: norm.guardColor, roughness: weaponGuardRoughness, metallic: weaponGuardMetallic},
		{name: "grip", builder: &gripB, color: norm.gripColor, roughness: weaponGripRoughness, metallic: 0},
		{name: "wood", builder: &woodB, color: norm.woodColor, roughness: weaponWoodRoughness, metallic: 0},
		{
			name:      "emissive",
			builder:   &emissiveB,
			color:     norm.emissiveColor,
			roughness: weaponEmissiveRoughness,
			metallic:  weaponEmissiveMetallic,
			emissive: math3d.Vec3{
				X: norm.emissiveColor.X * weaponEmissiveStrength,
				Y: norm.emissiveColor.Y * weaponEmissiveStrength,
				Z: norm.emissiveColor.Z * weaponEmissiveStrength,
			},
		},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   sl.builder.Idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, WeaponStats{}, fmt.Errorf("scene: weapon %s %s tangents: %w", norm.weaponType, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, WeaponStats{}, fmt.Errorf("scene: weapon %q produced no geometry", norm.weaponType)
	}

	nodeName := "weapon_" + strings.ReplaceAll(norm.weaponType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, WeaponStats{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := WeaponStats{
		Type:        norm.weaponType,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// buildWeaponSword builds a classic medieval arming/longsword with a tapered diamond-section
// blade featuring a central fuller groove, chamfered crossguard with swept quillons,
// ribbed leather grip centered at (0,0,0), and a faceted octagonal pommel.
func buildWeaponSword(metal, guard, grip *weaponMeshBuilder, s float64, rng *PropRNG) {
	bladeLen := rng.RangeF(0.82, 0.92) * s
	baseW := rng.RangeF(0.030, 0.036) * s
	baseT := 0.011 * s
	guardSpan := rng.RangeF(0.115, 0.145) * s
	guardSweep := rng.RangeF(-0.015, 0.025) * s

	// 1. Wrapped leather grip centered at Y = 0.
	gripY0, gripY1 := -0.105*s, 0.105*s
	grip.addWrappedGrip(gripY0, gripY1, 0.017*s, 0.013*s, 9, 12)

	// 2. Faceted octagonal pommel at the base of the grip.
	pommelRings := [][][3]float64{
		polygonRing(gripY0-0.062*s, 0.012*s, 0.010*s, 8, math.Pi/8),
		polygonRing(gripY0-0.048*s, 0.026*s, 0.021*s, 8, math.Pi/8),
		polygonRing(gripY0-0.024*s, 0.029*s, 0.023*s, 8, math.Pi/8),
		polygonRing(gripY0-0.010*s, 0.019*s, 0.015*s, 8, math.Pi/8),
		polygonRing(gripY0+0.002*s, 0.018*s, 0.014*s, 8, math.Pi/8),
	}
	guard.AddLoftedRings(pommelRings, true, true, false)

	// 3. Crossguard: chamfered central rain-guard block + symmetric swept quillons.
	guardY := gripY1 + 0.016*s
	centerGuard := [][][3]float64{
		polygonRing(gripY1-0.002*s, 0.024*s, 0.018*s, 8, math.Pi/8),
		polygonRing(gripY1+0.008*s, 0.038*s, 0.024*s, 8, math.Pi/8),
		polygonRing(gripY1+0.028*s, 0.038*s, 0.024*s, 8, math.Pi/8),
		polygonRing(gripY1+0.038*s, 0.034*s, 0.016*s, 8, math.Pi/8),
	}
	guard.AddLoftedRings(centerGuard, true, true, false)

	quillonProf := chamferedRectProfile(0.28)
	const qSteps = 8
	for _, sign := range []float64{-1, 1} {
		pts := make([][3]float64, qSteps)
		sx := make([]float64, qSteps)
		sy := make([]float64, qSteps)
		for i := range qSteps {
			t := float64(i) / float64(qSteps-1)
			x := sign * (0.022*s + (guardSpan-0.022*s)*t)
			y := guardY + guardSweep*t*t
			pts[i] = [3]float64{x, y, 0}
			// Taper through the middle and flare at the finial.
			flare := 1.0 - 0.35*t
			if i == qSteps-2 {
				flare = 0.85
			} else if i == qSteps-1 {
				flare = 0.52
			}
			sx[i] = 0.013 * s * flare
			sy[i] = 0.014 * s * flare
		}
		frames := buildCurveFrames(pts, [3]float64{0, 1, 0}, sx, sy)
		guard.addCurveLoft(frames, quillonProf, true, true, false)
	}

	// 4. Tapered diamond-section blade with central fuller groove.
	bladeY0 := gripY1 + 0.036*s
	bladeTipY := bladeY0 + bladeLen

	// 8-vertex cross-section ordered CW from +Y:
	// +X edge -> +X/+Z ridge -> +Z fuller/spine -> -X/+Z ridge -> -X edge -> -X/-Z ridge -> -Z fuller/spine -> +X/-Z ridge.
	bladeRing := func(y, halfW, spineZ, fullerDepth float64) [][3]float64 {
		ridgeX := halfW * 0.34
		ridgeZ := spineZ
		centerZ := max(spineZ-fullerDepth, spineZ*0.42)
		return [][3]float64{
			{halfW, y, 0},
			{ridgeX, y, -ridgeZ},
			{0, y, -centerZ},
			{-ridgeX, y, -ridgeZ},
			{-halfW, y, 0},
			{-ridgeX, y, ridgeZ},
			{0, y, centerZ},
			{ridgeX, y, ridgeZ},
		}
	}

	const bladeSlices = 14
	bladeRings := make([][][3]float64, 0, bladeSlices)
	for i := range bladeSlices {
		t := float64(i) / float64(bladeSlices)
		y := bladeY0 + bladeLen*t
		// Gentle taper until 78% length, then steeper point taper.
		var wScale, tScale float64
		if t < 0.78 {
			wScale = 1.0 - 0.32*(t/0.78)
			tScale = 1.0 - 0.36*(t/0.78)
		} else {
			u := (t - 0.78) / 0.22
			wScale = 0.68 * (1.0 - 0.84*u*u)
			tScale = 0.64 * (1.0 - 0.78*u)
		}
		fuller := 0.0
		if t > 0.06 && t < 0.68 {
			ft := (t - 0.06) / 0.62
			fuller = baseT * tScale * 0.42 * math.Sin(math.Pi*ft)
		}
		bladeRings = append(bladeRings, bladeRing(y, baseW*wScale, baseT*tScale, fuller))
	}
	metal.AddLoftedRings(bladeRings, true, false, false)
	metal.AddRingToTip(bladeRings[len(bladeRings)-1], [3]float64{0, bladeTipY, 0})
}

// buildWeaponAxe builds a battle axe with a tapered wooden haft, ribbed grip centered
// at (0,0,0), butt cap, iron socket collar, and a curved bearded or double-bit axe head.
func buildWeaponAxe(metal, guard, grip, wood *weaponMeshBuilder, s float64, rng *PropRNG) {
	doubleBit := rng.Intn(2) == 1
	haftLen := rng.RangeF(0.86, 0.96) * s
	haftY0 := -0.17 * s
	haftY1 := haftY0 + haftLen

	// 1. Tapered wooden haft with subtle ergonomic swell.
	const haftSteps = 12
	haftRings := make([][][3]float64, haftSteps)
	for i := range haftSteps {
		t := float64(i) / float64(haftSteps-1)
		y := haftY0 + haftLen*t
		rx := (0.017 + 0.005*t + 0.002*math.Sin(math.Pi*t)) * s
		rz := (0.014 + 0.003*t) * s
		haftRings[i] = polygonRing(y, rx, rz, 12, 0)
	}
	wood.AddLoftedRings(haftRings, true, true, true)

	// 2. Ribbed leather grip centered at Y = 0.
	grip.addWrappedGrip(-0.105*s, 0.105*s, 0.020*s, 0.0165*s, 8, 12)

	// 3. Chamfered butt cap at the bottom of the haft.
	buttRings := [][][3]float64{
		polygonRing(haftY0-0.036*s, 0.012*s, 0.010*s, 8, math.Pi/8),
		polygonRing(haftY0-0.022*s, 0.023*s, 0.019*s, 8, math.Pi/8),
		polygonRing(haftY0+0.006*s, 0.021*s, 0.017*s, 8, math.Pi/8),
	}
	guard.AddLoftedRings(buttRings, true, true, false)

	// 4. Iron socket collar + top finial spike.
	headCenterY := haftY1 - 0.09*s
	collarY0 := headCenterY - 0.075*s
	collarY1 := headCenterY + 0.075*s
	collarRings := [][][3]float64{
		polygonRing(collarY0-0.012*s, 0.022*s, 0.018*s, 8, math.Pi/8),
		polygonRing(collarY0, 0.030*s, 0.025*s, 8, math.Pi/8),
		polygonRing(collarY1, 0.031*s, 0.026*s, 8, math.Pi/8),
		polygonRing(collarY1+0.012*s, 0.024*s, 0.020*s, 8, math.Pi/8),
	}
	guard.AddLoftedRings(collarRings, true, true, false)

	// Top finial spike above the socket.
	finialBase := polygonRing(collarY1+0.010*s, 0.014*s, 0.014*s, 4, 0)
	finialMid := polygonRing(collarY1+0.028*s, 0.011*s, 0.011*s, 4, 0)
	metal.AddLoftedRings([][][3]float64{finialBase, finialMid}, true, false, false)
	metal.AddRingToTip(finialMid, [3]float64{0, collarY1 + 0.075*s, 0})

	// 5. Curved bearded axe blade(s) extending from the iron socket.
	addAxeBlade := func(dir float64, reach, topH, botH float64) {
		const uSteps = 7 // radial from socket to cutting edge
		const vSteps = 9 // vertical from lower beard toe to upper horn
		front := make([][][3]float64, uSteps)
		back := make([][][3]float64, uSteps)
		for ui := range uSteps {
			u := float64(ui) / float64(uSteps-1)
			front[ui] = make([][3]float64, vSteps)
			back[ui] = make([][3]float64, vSteps)
			// Vertical span flares smoothly outward into the bearded lower toe and upper horn.
			yLo := headCenterY - (0.048*s + (botH-0.048*s)*math.Pow(u, 1.35))
			yHi := headCenterY + (0.048*s + (topH-0.048*s)*math.Pow(u, 1.35))
			// Thickness tapers from solid socket cheek to bevelled cutting edge.
			var zHalf float64
			if u < 0.78 {
				zHalf = (0.021 - 0.011*(u/0.78)) * s
			} else {
				// Sharp bevel toward cutting edge.
				bt := (u - 0.78) / 0.22
				zHalf = 0.010 * s * (1.0 - bt)
			}
			for vi := range vSteps {
				v := float64(vi) / float64(vSteps-1)
				// Convex curved cutting edge arc.
				arcBulge := 0.024 * s * math.Sin(math.Pi*v) * u
				x := dir * (0.024*s + reach*u + arcBulge)
				y := yLo + (yHi-yLo)*v
				// Subtle cheek concavity in the middle of the blade.
				cheek := zHalf * (1.0 - 0.18*math.Sin(math.Pi*u)*math.Sin(math.Pi*v))
				front[ui][vi] = [3]float64{x, y, cheek}
				back[ui][vi] = [3]float64{x, y, -cheek}
			}
		}

		// Emit front (+Z) and back (-Z) cheek faces.
		for ui := 0; ui < uSteps-1; ui++ {
			for vi := 0; vi < vSteps-1; vi++ {
				if dir > 0 {
					metal.addFacetedQuad(front[ui][vi], front[ui+1][vi], front[ui+1][vi+1], front[ui][vi+1])
					metal.addFacetedQuad(back[ui][vi], back[ui][vi+1], back[ui+1][vi+1], back[ui+1][vi])
				} else {
					metal.addFacetedQuad(front[ui][vi], front[ui][vi+1], front[ui+1][vi+1], front[ui+1][vi])
					metal.addFacetedQuad(back[ui][vi], back[ui+1][vi], back[ui+1][vi+1], back[ui][vi+1])
				}
			}
		}
		// Emit top, bottom, and inner socket edge strips.
		for ui := 0; ui < uSteps-1; ui++ {
			if dir > 0 {
				// Bottom beard edge (-Y).
				metal.addFacetedQuad(back[ui][0], back[ui+1][0], front[ui+1][0], front[ui][0])
				// Top horn edge (+Y).
				metal.addFacetedQuad(front[ui][vSteps-1], front[ui+1][vSteps-1], back[ui+1][vSteps-1], back[ui][vSteps-1])
			} else {
				metal.addFacetedQuad(front[ui][0], front[ui+1][0], back[ui+1][0], back[ui][0])
				metal.addFacetedQuad(back[ui][vSteps-1], back[ui+1][vSteps-1], front[ui+1][vSteps-1], front[ui][vSteps-1])
			}
		}
		for vi := 0; vi < vSteps-1; vi++ {
			if dir > 0 {
				metal.addFacetedQuad(back[0][vi], front[0][vi], front[0][vi+1], back[0][vi+1])
			} else {
				metal.addFacetedQuad(front[0][vi], back[0][vi], back[0][vi+1], front[0][vi+1])
			}
		}
	}

	if doubleBit {
		addAxeBlade(1, 0.175*s, 0.125*s, 0.135*s)
		addAxeBlade(-1, 0.175*s, 0.125*s, 0.135*s)
	} else {
		addAxeBlade(1, 0.195*s, 0.110*s, 0.155*s)
		// Rear counterweight poll with chamfered striking hammer/spike.
		pollPts := [][3]float64{
			{-0.022 * s, headCenterY, 0},
			{-0.055 * s, headCenterY, 0},
			{-0.088 * s, headCenterY - 0.004*s, 0},
		}
		pollFrames := buildCurveFrames(pollPts, [3]float64{0, 1, 0}, []float64{0.020 * s, 0.017 * s, 0.011 * s}, []float64{0.024 * s, 0.020 * s, 0.013 * s})
		metal.addCurveLoft(pollFrames, chamferedRectProfile(0.32), true, true, false)
	}
}

// buildWeaponSpear builds a polearm spear with a long hardwood pole shaft, ribbed
// grip centered at (0,0,0), butt spike, winged socket collar, and a leaf-shaped
// diamond spearhead.
func buildWeaponSpear(metal, guard, grip, wood *weaponMeshBuilder, s float64, rng *PropRNG) {
	headLen := rng.RangeF(0.32, 0.38) * s
	headW := rng.RangeF(0.048, 0.058) * s

	shaftY0 := -0.68 * s
	shaftY1 := 1.06 * s

	// 1. Long tapered pole shaft.
	shaftRings := [][][3]float64{
		polygonRing(shaftY0, 0.0155*s, 0.0155*s, 12, 0),
		polygonRing(0, 0.0175*s, 0.0175*s, 12, 0),
		polygonRing(shaftY1, 0.0165*s, 0.0165*s, 12, 0),
	}
	wood.AddLoftedRings(shaftRings, true, true, true)

	// 2. Main leather grip centered at Y = 0 and secondary forward wrap.
	grip.addWrappedGrip(-0.14*s, 0.14*s, 0.0195*s, 0.0195*s, 10, 12)
	grip.addWrappedGrip(0.42*s, 0.56*s, 0.0190*s, 0.0190*s, 6, 12)

	// 3. Butt ferrule and 4-sided diamond butt spike.
	buttCollar := [][][3]float64{
		polygonRing(shaftY0-0.020*s, 0.014*s, 0.014*s, 8, math.Pi/8),
		polygonRing(shaftY0+0.025*s, 0.0185*s, 0.0185*s, 8, math.Pi/8),
	}
	guard.AddLoftedRings(buttCollar, true, true, false)
	buttSpikeRing := polygonRing(shaftY0-0.018*s, 0.012*s, 0.012*s, 4, 0)
	metal.AddLoftedRings([][][3]float64{
		polygonRing(shaftY0-0.055*s, 0.008*s, 0.008*s, 4, 0),
		buttSpikeRing,
	}, false, true, false)
	metal.AddRingToTip(polygonRing(shaftY0-0.055*s, 0.008*s, 0.008*s, 4, 0), [3]float64{0, shaftY0 - 0.14*s, 0})

	// 4. Stepped socket collar with defensive cross-lugs.
	sockY0 := shaftY1 - 0.04*s
	sockY1 := shaftY1 + 0.09*s
	socketRings := [][][3]float64{
		polygonRing(sockY0, 0.019*s, 0.019*s, 8, math.Pi/8),
		polygonRing(sockY0+0.022*s, 0.024*s, 0.024*s, 8, math.Pi/8),
		polygonRing(sockY0+0.045*s, 0.020*s, 0.020*s, 8, math.Pi/8),
		polygonRing(sockY1, 0.016*s, 0.012*s, 8, math.Pi/8),
	}
	guard.AddLoftedRings(socketRings, true, true, false)

	// Lateral lugs on the socket.
	lugProf := chamferedRectProfile(0.30)
	for _, sign := range []float64{-1, 1} {
		pts := [][3]float64{
			{sign * 0.016 * s, sockY0 + 0.055*s, 0},
			{sign * 0.048 * s, sockY0 + 0.068*s, 0},
			{sign * 0.064 * s, sockY0 + 0.082*s, 0},
		}
		frames := buildCurveFrames(pts, [3]float64{0, 1, 0}, []float64{0.008 * s, 0.0065 * s, 0.003 * s}, []float64{0.008 * s, 0.006 * s, 0.003 * s})
		guard.addCurveLoft(frames, lugProf, true, true, false)
	}

	// 5. Leaf-shaped diamond spearhead.
	headY0 := sockY1 - 0.005*s
	const headSlices = 12
	headRings := make([][][3]float64, 0, headSlices)
	for i := range headSlices {
		t := float64(i) / float64(headSlices)
		y := headY0 + headLen*t
		// Leaf contour: flares quickly to max width around t=0.28, then tapers smoothly to a point.
		leaf := math.Pow(math.Sin(math.Pi*math.Pow(t, 0.68)), 0.85)
		halfW := max(0.014*s*(1-t)+headW*leaf, 0.004*s)
		spineZ := (0.0125*(1.0-0.78*t) + 0.003*leaf) * s
		headRings = append(headRings, [][3]float64{
			{halfW, y, 0},
			{0, y, -spineZ},
			{-halfW, y, 0},
			{0, y, spineZ},
		})
	}
	metal.AddLoftedRings(headRings, true, false, false)
	metal.AddRingToTip(headRings[len(headRings)-1], [3]float64{0, headY0 + headLen, 0})
}

// buildWeaponShield builds a convex heater, round, or kite shield with a raised metal boss,
// bevelled metallic rim trim, and a rear leather grip strap centered at (0, 0, 0).
func buildWeaponShield(metal, guard, grip, wood *weaponMeshBuilder, s float64, rng *PropRNG) {
	variant := rng.Intn(3) // 0=heater, 1=round, 2=kite

	const angSegs = 28
	const radRings = 5
	thickness := 0.024 * s
	baseZ := 0.055 * s // sits in front of the hand grip at z = 0

	// Evaluate outer contour (x, y) for angle theta in [0, 2*pi).
	contour := func(theta float64) (float64, float64) {
		c := math.Cos(theta)
		sn := math.Sin(theta)
		switch variant {
		case 1: // Round Viking shield
			r := 0.34 * s
			return r * c, r * sn
		case 2: // Kite shield (rounded top, long tapered lower point)
			rx := 0.27 * s
			if sn >= 0 {
				return rx * c, 0.28 * s * sn
			}
			// Taper X toward bottom point at y = -0.52*s.
			t := -sn // 0 at equator -> 1 at bottom
			x := rx * c * (1.0 - 0.72*math.Pow(t, 1.35))
			y := -0.52 * s * math.Pow(t, 0.92)
			return x, y
		default: // Heater shield (flat-arched top, curved tapering point below)
			rx := 0.28 * s
			if sn >= 0 {
				// Slightly arched flat top.
				topY := 0.30 * s * (0.88 + 0.12*math.Cos(math.Pi*0.5*c))
				x := rx * c
				y := min(0.32*s*sn, topY)
				if math.Abs(c) < 0.78 && sn > 0.55 {
					y = topY
				}
				return x, y
			}
			t := -sn
			x := rx * c * (1.0 - 0.78*math.Pow(t, 1.55))
			y := -0.40 * s * math.Pow(t, 0.95)
			return x, y
		}
	}

	domeZ := func(rFrac float64) float64 {
		// Smooth convex dome bulging toward +Z.
		return baseZ + 0.055*s*(1.0-rFrac*rFrac)
	}

	// 1. Convex wooden shield body (front & back faces + outer edge).
	frontRings := make([][][3]float64, radRings)
	backRings := make([][][3]float64, radRings)
	for ri := range radRings {
		frac := float64(ri+1) / float64(radRings)
		zf := domeZ(frac)
		zb := zf - thickness
		frontRings[ri] = make([][3]float64, angSegs)
		backRings[ri] = make([][3]float64, angSegs)
		for si := range angSegs {
			th := 2.0 * math.Pi * float64(si) / float64(angSegs)
			ox, oy := contour(th)
			frontRings[ri][si] = [3]float64{ox * frac, oy * frac, zf}
			backRings[ri][si] = [3]float64{ox * frac, oy * frac, zb}
		}
	}

	frontCenter := [3]float64{0, 0, domeZ(0)}
	backCenter := [3]float64{0, 0, domeZ(0) - thickness}
	for si := range angSegs {
		sj := (si + 1) % angSegs
		wood.addFacetedTri(frontCenter, frontRings[0][si], frontRings[0][sj])
		wood.addFacetedTri(backCenter, backRings[0][sj], backRings[0][si])
	}
	for ri := 0; ri < radRings-1; ri++ {
		for si := range angSegs {
			sj := (si + 1) % angSegs
			wood.addFacetedQuad(frontRings[ri][si], frontRings[ri+1][si], frontRings[ri+1][sj], frontRings[ri][sj])
			wood.addFacetedQuad(backRings[ri][si], backRings[ri][sj], backRings[ri+1][sj], backRings[ri+1][si])
		}
	}
	outerF := frontRings[radRings-1]
	outerB := backRings[radRings-1]
	for si := range angSegs {
		sj := (si + 1) % angSegs
		wood.addFacetedQuad(outerB[si], outerF[si], outerF[sj], outerB[sj])
	}

	// 2. Bevelled metallic rim trim wrapping the shield perimeter.
	rimProf := chamferedRectProfile(0.28)
	rimPts := make([][3]float64, angSegs+1)
	rimSX := make([]float64, angSegs+1)
	rimSY := make([]float64, angSegs+1)
	rimZ := domeZ(1.0) - thickness*0.5
	for i := 0; i <= angSegs; i++ {
		th := 2.0 * math.Pi * float64(i%angSegs) / float64(angSegs)
		ox, oy := contour(th)
		rimPts[i] = [3]float64{ox, oy, rimZ}
		rimSX[i] = 0.016 * s
		rimSY[i] = 0.020 * s
	}
	rimFrames := buildCurveFrames(rimPts, [3]float64{0, 0, 1}, rimSX, rimSY)
	guard.addCurveLoft(rimFrames, rimProf, false, false, false)

	// 3. Raised metal boss (umbo) on the front center.
	bossZ0 := domeZ(0) - 0.004*s
	bossSteps := 6
	bossRings := make([][][3]float64, 0, bossSteps+2)
	// Flanged collar ring.
	bossRings = append(bossRings,
		circleRingZ(bossZ0, 0.095*s, 16),
		circleRingZ(bossZ0+0.008*s, 0.092*s, 16),
		circleRingZ(bossZ0+0.010*s, 0.072*s, 16),
	)
	for i := 1; i <= bossSteps; i++ {
		t := float64(i) / float64(bossSteps)
		ang := 0.5 * math.Pi * t
		r := max(0.072*s*math.Cos(ang), 0.006*s)
		z := bossZ0 + 0.010*s + 0.048*s*math.Sin(ang)
		bossRings = append(bossRings, circleRingZ(z, r, 16))
	}
	metal.AddLoftedRings(bossRings, true, true, true)

	// 4. Rear leather grip bar centered at (0, 0, 0) + attachment brackets + forearm strap.
	grip.addWrappedGrip(-0.075*s, 0.075*s, 0.016*s, 0.014*s, 6, 10)
	// Upper and lower grip brackets connecting grip (z=0) to shield back (z=backCenter[2]).
	backZ := backCenter[2] + 0.004*s
	guard.AddBox(-0.016*s, 0.016*s, 0.068*s, 0.090*s, -0.008*s, backZ)
	guard.AddBox(-0.016*s, 0.016*s, -0.090*s, -0.068*s, -0.008*s, backZ)

	// Forearm leather strap loop offset to -X on the shield back.
	strapPts := [][3]float64{
		{-0.11 * s, -0.08 * s, backZ},
		{-0.11 * s, -0.06 * s, backZ - 0.045*s},
		{-0.11 * s, 0.0, backZ - 0.060*s},
		{-0.11 * s, 0.06 * s, backZ - 0.045*s},
		{-0.11 * s, 0.08 * s, backZ},
	}
	strapFrames := buildCurveFrames(strapPts, [3]float64{1, 0, 0},
		[]float64{0.018 * s, 0.018 * s, 0.018 * s, 0.018 * s, 0.018 * s},
		[]float64{0.006 * s, 0.006 * s, 0.006 * s, 0.006 * s, 0.006 * s},
	)
	grip.addCurveLoft(strapFrames, chamferedRectProfile(0.25), true, true, true)
}

func circleRingZ(z, r float64, segs int) [][3]float64 {
	ring := make([][3]float64, segs)
	for i := range segs {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		ring[i] = [3]float64{r * math.Cos(a), r * math.Sin(a), z}
	}
	return ring
}

// buildWeaponStaff builds an arcane wizard/battle staff with a fluted tapered wooden
// shaft, ribbed grip centered at (0,0,0), metallic butt ferrule, crowned metallic prongs,
// and a glowing emissive faceted crystal orb.
func buildWeaponStaff(metal, guard, grip, wood, emissive *weaponMeshBuilder, s float64, rng *PropRNG) {
	shaftY0 := -0.82 * s
	shaftY1 := 0.72 * s
	prongCount := 4
	if rng.Intn(2) == 1 {
		prongCount = 3
	}

	// 1. Fluted, tapered wooden shaft (12 flutes = 24 alternating ridge/valley vertices).
	const fluteSegs = 24
	const shaftSteps = 10
	shaftRings := make([][][3]float64, shaftSteps)
	for si := range shaftSteps {
		t := float64(si) / float64(shaftSteps-1)
		y := shaftY0 + (shaftY1-shaftY0)*t
		baseR := (0.014 + 0.008*t) * s
		ring := make([][3]float64, fluteSegs)
		for i := range fluteSegs {
			a := 2.0 * math.Pi * float64(i) / float64(fluteSegs)
			r := baseR
			if i%2 == 1 {
				r = baseR * 0.87
			}
			ring[i] = [3]float64{r * math.Cos(a), y, -r * math.Sin(a)}
		}
		shaftRings[si] = ring
	}
	wood.AddLoftedRings(shaftRings, true, true, false)

	// 2. Ribbed leather grip centered at Y = 0.
	grip.addWrappedGrip(-0.12*s, 0.12*s, 0.021*s, 0.021*s, 9, 12)

	// 3. Butt metallic ferrule.
	buttRings := [][][3]float64{
		polygonRing(shaftY0-0.065*s, 0.007*s, 0.007*s, 8, math.Pi/8),
		polygonRing(shaftY0-0.015*s, 0.017*s, 0.017*s, 8, math.Pi/8),
		polygonRing(shaftY0+0.030*s, 0.018*s, 0.018*s, 8, math.Pi/8),
	}
	guard.AddLoftedRings(buttRings, true, true, false)

	// 4. Stepped crown collar at the top of the shaft.
	crownRings := [][][3]float64{
		polygonRing(shaftY1-0.035*s, 0.024*s, 0.024*s, 12, 0),
		polygonRing(shaftY1-0.010*s, 0.034*s, 0.034*s, 12, 0),
		polygonRing(shaftY1+0.020*s, 0.028*s, 0.028*s, 12, 0),
		polygonRing(shaftY1+0.048*s, 0.044*s, 0.044*s, 12, 0),
		polygonRing(shaftY1+0.065*s, 0.036*s, 0.036*s, 12, 0),
	}
	guard.AddLoftedRings(crownRings, true, true, false)

	// 5. Curved metallic prongs cradling the crystal orb.
	orbCenterY := shaftY1 + 0.165*s
	orbRadius := 0.072 * s
	prongProf := chamferedRectProfile(0.32)
	const pSteps = 9
	for pi := range prongCount {
		ang := 2.0 * math.Pi * float64(pi) / float64(prongCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := make([][3]float64, pSteps)
		sx := make([]float64, pSteps)
		sy := make([]float64, pSteps)
		for i := range pSteps {
			t := float64(i) / float64(pSteps-1)
			// Curve outward around the orb, then hook gracefully inward near the top.
			r := (0.032 + 0.072*math.Sin(math.Pi*math.Pow(t, 0.80))) * s
			y := shaftY1 + 0.045*s + 0.245*s*t
			pts[i] = [3]float64{r * ca, y, -r * sa}
			taper := 1.0 - 0.72*t
			sx[i] = 0.011 * s * taper
			sy[i] = 0.009 * s * taper
		}
		frames := buildCurveFrames(pts, [3]float64{0, 1, 0}, sx, sy)
		metal.addCurveLoft(frames, prongProf, true, true, false)
	}

	// 6. Glowing faceted emissive crystal orb nestled inside the crown prongs.
	emissive.addFacetedCrystalOrb([3]float64{0, orbCenterY, 0}, orbRadius, 5, 8)
}

// buildWeaponBow builds a recurved hunting/war bow with a sculpted leather riser grip
// centered at (0,0,0), metallic limb collars, recurved tapered wooden stave limbs,
// and a taut bowstring.
func buildWeaponBow(guard, grip, wood *weaponMeshBuilder, s float64, rng *PropRNG) {
	halfSpan := rng.RangeF(0.66, 0.74) * s
	depth := rng.RangeF(0.18, 0.23) * s

	// 1. Sculpted riser grip centered at Y = 0.
	grip.addWrappedGrip(-0.095*s, 0.095*s, 0.017*s, 0.021*s, 7, 12)

	// Metallic riser collars and subtle arrow-rest shelf.
	for _, sign := range []float64{-1, 1} {
		y0 := sign * 0.092 * s
		y1 := sign * 0.125 * s
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		guard.AddLoftedRings([][][3]float64{
			polygonRing(y0, 0.020*s, 0.023*s, 8, math.Pi/8),
			polygonRing(y1, 0.018*s, 0.020*s, 8, math.Pi/8),
		}, true, true, false)
	}
	// Arrow rest shelf on +X side just above the grip.
	guard.AddBox(0.014*s, 0.032*s, 0.088*s, 0.104*s, -0.012*s, 0.012*s)

	// 2. Symmetric upper (+Y) and lower (-Y) recurved tapered stave limbs.
	limbProf := chamferedRectProfile(0.28)
	const limbSteps = 14
	var upperNock, lowerNock [3]float64

	for _, sign := range []float64{-1, 1} {
		pts := make([][3]float64, limbSteps)
		sx := make([]float64, limbSteps)
		sy := make([]float64, limbSteps)
		for i := range limbSteps {
			t := float64(i) / float64(limbSteps-1)
			y := sign * (0.115*s + (halfSpan-0.115*s)*t)
			// Classic recurve profile: sweeps backward (-Z) through the working limb,
			// then reflexes forward (+Z) at the outer tip.
			belly := -depth * math.Sin(0.5*math.Pi*math.Pow(t, 1.15))
			recurve := 0.048 * s * math.Pow(max(t-0.62, 0)/0.38, 2.0)
			z := belly + recurve
			pts[i] = [3]float64{0, y, z}
			// Taper width and thickness smoothly toward the limb tips.
			sx[i] = (0.018 - 0.011*t) * s
			sy[i] = (0.013 - 0.0075*t) * s
		}
		frames := buildCurveFrames(pts, [3]float64{1, 0, 0}, sx, sy)
		wood.addCurveLoft(frames, limbProf, true, true, true)

		// Horn/brass nock cap at limb tip.
		tip := pts[limbSteps-1]
		prev := pts[limbSteps-2]
		dir := scenescatter.CVecNormalize(wVecSub(tip, prev))
		nockEnd := PVecAdd(tip, PVecScale(dir, 0.026*s))
		nockFrames := buildCurveFrames([][3]float64{prev, tip, nockEnd}, [3]float64{1, 0, 0},
			[]float64{0.0085 * s, 0.009 * s, 0.004 * s},
			[]float64{0.0075 * s, 0.008 * s, 0.004 * s},
		)
		guard.addCurveLoft(nockFrames, limbProf, true, true, false)

		if sign > 0 {
			upperNock = tip
		} else {
			lowerNock = tip
		}
	}

	// 3. Taut bowstring connecting lower and upper limb nocks.
	strPts := [][3]float64{lowerNock, upperNock}
	strFrames := buildCurveFrames(strPts, [3]float64{1, 0, 0},
		[]float64{0.0022 * s, 0.0022 * s},
		[]float64{0.0022 * s, 0.0022 * s},
	)
	grip.addCurveLoft(strFrames, regularProfile(6, 0), true, true, true)
}

// buildWeaponHammer builds a warhammer with a hardwood shaft, ribbed grip centered
// at (0,0,0), butt cap, reinforced octagonal collar with langets, chamfered octagonal
// warhammer striking head, and an armor-piercing rear spike.
func buildWeaponHammer(metal, guard, grip, wood *weaponMeshBuilder, s float64, rng *PropRNG) {
	haftY0 := -0.20 * s
	haftY1 := rng.RangeF(0.74, 0.82) * s
	headY := haftY1 - 0.08*s

	// 1. Sturdy octagonal hardwood shaft.
	wood.AddLoftedRings([][][3]float64{
		polygonRing(haftY0, 0.017*s, 0.015*s, 8, math.Pi/8),
		polygonRing(0, 0.019*s, 0.017*s, 8, math.Pi/8),
		polygonRing(haftY1, 0.022*s, 0.019*s, 8, math.Pi/8),
	}, true, true, false)

	// 2. Ribbed leather grip centered at Y = 0.
	grip.addWrappedGrip(-0.115*s, 0.115*s, 0.022*s, 0.0195*s, 9, 12)

	// 3. Chamfered butt cap.
	guard.AddLoftedRings([][][3]float64{
		polygonRing(haftY0-0.042*s, 0.013*s, 0.011*s, 8, math.Pi/8),
		polygonRing(haftY0-0.024*s, 0.025*s, 0.022*s, 8, math.Pi/8),
		polygonRing(haftY0+0.008*s, 0.022*s, 0.019*s, 8, math.Pi/8),
	}, true, true, false)

	// 4. Reinforced socket collar + side langet straps + top finial spike.
	collarY0 := headY - 0.085*s
	collarY1 := headY + 0.085*s
	guard.AddLoftedRings([][][3]float64{
		polygonRing(collarY0-0.015*s, 0.024*s, 0.021*s, 8, math.Pi/8),
		polygonRing(collarY0, 0.035*s, 0.032*s, 8, math.Pi/8),
		polygonRing(collarY1, 0.035*s, 0.032*s, 8, math.Pi/8),
		polygonRing(collarY1+0.015*s, 0.026*s, 0.023*s, 8, math.Pi/8),
	}, true, true, false)

	// Langet reinforcement straps running down the +/-Z sides of the shaft.
	guard.AddBox(-0.011*s, 0.011*s, collarY0-0.14*s, collarY0+0.01*s, 0.017*s, 0.025*s)
	guard.AddBox(-0.011*s, 0.011*s, collarY0-0.14*s, collarY0+0.01*s, -0.025*s, -0.017*s)

	// Top finial spike.
	topBase := polygonRing(collarY1+0.014*s, 0.015*s, 0.015*s, 4, 0)
	metal.AddLoftedRings([][][3]float64{
		topBase,
		polygonRing(collarY1+0.032*s, 0.012*s, 0.012*s, 4, 0),
	}, true, false, false)
	metal.AddRingToTip(polygonRing(collarY1+0.032*s, 0.012*s, 0.012*s, 4, 0), [3]float64{0, collarY1 + 0.095*s, 0})

	// 5. Chamfered octagonal warhammer striking head along +X.
	octProf := regularProfile(8, math.Pi/8)
	headPts := [][3]float64{
		{0.024 * s, headY, 0},
		{0.062 * s, headY, 0},
		{0.088 * s, headY, 0},
		{0.145 * s, headY, 0},
		{0.168 * s, headY, 0},
		{0.180 * s, headY, 0},
	}
	headRad := []float64{0.032 * s, 0.028 * s, 0.048 * s, 0.056 * s, 0.052 * s, 0.038 * s}
	headFrames := buildCurveFrames(headPts, [3]float64{0, 1, 0}, headRad, headRad)
	metal.addCurveLoft(headFrames, octProf, true, true, false)

	// 6. Curved armor-piercing rear spike along -X.
	spikeProf := regularProfile(4, 0)
	spikePts := [][3]float64{
		{-0.024 * s, headY, 0},
		{-0.065 * s, headY - 0.002*s, 0},
		{-0.115 * s, headY - 0.012*s, 0},
		{-0.165 * s, headY - 0.032*s, 0},
	}
	spikeRad := []float64{0.026 * s, 0.018 * s, 0.011 * s, 0.005 * s}
	spikeFrames := buildCurveFrames(spikePts, [3]float64{0, 1, 0}, spikeRad, spikeRad)
	metal.addCurveLoft(spikeFrames, spikeProf, true, false, false)
	// Close spike to a sharp tip.
	lastF := spikeFrames[len(spikeFrames)-1]
	lastRing := make([][3]float64, len(spikeProf))
	for i, pt := range spikeProf {
		lastRing[i] = PVecAdd(lastF.pos, PVecAdd(PVecScale(lastF.u, pt[0]*lastF.sx), PVecScale(lastF.v, pt[1]*lastF.sy)))
	}
	metal.AddRingToTip(lastRing, [3]float64{-0.205 * s, headY - 0.050*s, 0})
}

// buildWeaponDagger builds a compact leaf or stiletto dagger with a wrapped handle
// centered at (0,0,0), faceted pommel, and a swept S-guard.
func buildWeaponDagger(metal, guard, grip *weaponMeshBuilder, s float64, rng *PropRNG) {
	stiletto := rng.Intn(2) == 1
	bladeLen := rng.RangeF(0.25, 0.30) * s

	// 1. Compact wrapped leather handle centered at Y = 0.
	gripY0, gripY1 := -0.072*s, 0.068*s
	grip.addWrappedGrip(gripY0, gripY1, 0.0145*s, 0.0115*s, 6, 12)

	// 2. Faceted teardrop/octagonal pommel.
	guard.AddLoftedRings([][][3]float64{
		polygonRing(gripY0-0.044*s, 0.008*s, 0.007*s, 8, math.Pi/8),
		polygonRing(gripY0-0.030*s, 0.021*s, 0.017*s, 8, math.Pi/8),
		polygonRing(gripY0-0.014*s, 0.020*s, 0.016*s, 8, math.Pi/8),
		polygonRing(gripY0+0.002*s, 0.015*s, 0.012*s, 8, math.Pi/8),
	}, true, true, false)

	// 3. Swept S-guard (+X quillon sweeps forward +Y, -X quillon sweeps back -Y).
	guardY := gripY1 + 0.012*s
	guard.AddLoftedRings([][][3]float64{
		polygonRing(gripY1-0.002*s, 0.019*s, 0.014*s, 8, math.Pi/8),
		polygonRing(gripY1+0.022*s, 0.024*s, 0.016*s, 8, math.Pi/8),
		polygonRing(gripY1+0.030*s, 0.020*s, 0.012*s, 8, math.Pi/8),
	}, true, true, false)

	sProf := chamferedRectProfile(0.30)
	const sSteps = 11
	sPts := make([][3]float64, sSteps)
	sSX := make([]float64, sSteps)
	sSY := make([]float64, sSteps)
	for i := range sSteps {
		u := -1.0 + 2.0*float64(i)/float64(sSteps-1) // -1 -> +1
		x := 0.078 * s * u
		y := guardY + 0.024*s*math.Sin(0.5*math.Pi*u)*math.Abs(u)
		sPts[i] = [3]float64{x, y, 0}
		edge := 1.0 - 0.55*u*u
		sSX[i] = 0.0095 * s * edge
		sSY[i] = 0.0105 * s * edge
	}
	sFrames := buildCurveFrames(sPts, [3]float64{0, 1, 0}, sSX, sSY)
	guard.addCurveLoft(sFrames, sProf, true, true, false)

	// 4. Compact leaf or stiletto diamond blade.
	bladeY0 := gripY1 + 0.028*s
	const bladeSlices = 10
	bladeRings := make([][][3]float64, 0, bladeSlices)
	for i := range bladeSlices {
		t := float64(i) / float64(bladeSlices)
		y := bladeY0 + bladeLen*t
		var halfW, spineZ float64
		if stiletto {
			halfW = 0.016 * s * (1.0 - 0.88*t)
			spineZ = 0.0095 * s * (1.0 - 0.82*t)
		} else {
			// Leaf-shaped dagger blade: subtle waist near guard, fuller belly mid-blade, fine tip.
			leaf := 0.85 + 0.45*math.Sin(math.Pi*math.Pow(t, 0.85))
			taper := 1.0 - math.Pow(t, 1.55)
			halfW = max(0.023*s*leaf*taper, 0.0025*s)
			spineZ = max(0.0085*s*(1.0-0.82*t), 0.0018*s)
		}
		bladeRings = append(bladeRings, [][3]float64{
			{halfW, y, 0},
			{0, y, -spineZ},
			{-halfW, y, 0},
			{0, y, spineZ},
		})
	}
	metal.AddLoftedRings(bladeRings, true, false, false)
	metal.AddRingToTip(bladeRings[len(bladeRings)-1], [3]float64{0, bladeY0 + bladeLen, 0})
}
