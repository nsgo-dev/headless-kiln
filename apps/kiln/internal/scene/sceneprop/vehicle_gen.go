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

// Supported procedural hard-surface game vehicle types for BuildVehicle.
const (
	VehicleTypeSpaceship = "spaceship"
	VehicleTypeRover     = "rover"
	VehicleTypeBoat      = "boat"
	VehicleTypeCart      = "cart"
	VehicleTypeDrone     = "drone"
)

// Default scale, seed, and material colors for procedural game vehicles.
const (
	DefaultVehicleScale         = 1.0
	DefaultVehicleSeed          = int64(1)
	DefaultVehiclePrimaryColor  = "#4a6480"
	DefaultVehicleAccentColor   = "#d96b27"
	DefaultVehicleEmissiveColor = "#33ddff"

	vehicleMetalColorHex = "#4a4f57"
	vehicleGlassColorHex = "#1c3d56"

	vehicleHullMetalRoughness   = 0.38
	vehicleHullMetalMetallic    = 0.35
	vehicleHullWoodRoughness    = 0.72
	vehicleHullWoodMetallic     = 0.0
	vehicleAccentMetalRoughness = 0.44
	vehicleAccentMetalMetallic  = 0.22
	vehicleAccentWoodRoughness  = 0.68
	vehicleAccentWoodMetallic   = 0.04
	vehicleMetalRoughness       = 0.32
	vehicleMetalMetallic        = 0.88
	vehicleGlassRoughness       = 0.08
	vehicleGlassMetallic        = 0.10
	vehicleGlassTransmission    = 0.45
	vehicleGlassIOR             = 1.50
	vehicleEmissiveRoughness    = 0.15
	vehicleEmissiveStrength     = 2.8
)

// VehicleKitTypes returns all 5 procedural game vehicle types in canonical kit order.
func VehicleKitTypes() []string {
	return []string{
		VehicleTypeSpaceship,
		VehicleTypeRover,
		VehicleTypeBoat,
		VehicleTypeCart,
		VehicleTypeDrone,
	}
}

// VehicleSpec configures procedural hard-surface game vehicle generation.
// All vehicles are bottom-center pivoted at (0, 0, 0), face +Z, and are symmetric across X = 0.
type VehicleSpec struct {
	Type          string  `json:"type"`
	Scale         float64 `json:"scale,omitempty"`
	Seed          int64   `json:"seed,omitempty"`
	PrimaryColor  string  `json:"primaryColor,omitempty"`
	AccentColor   string  `json:"accentColor,omitempty"`
	EmissiveColor string  `json:"emissiveColor,omitempty"`
}

// VehicleStats summarizes a generated procedural game vehicle.
type VehicleStats struct {
	Type        string         `json:"type"`
	Scale       float64        `json:"scale"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type resolvedVehicleSpec struct {
	vehicleType   string
	scale         float64
	seed          int64
	primaryColor  math3d.Vec4
	accentColor   math3d.Vec4
	metalColor    math3d.Vec4
	glassColor    math3d.Vec4
	emissiveColor math3d.Vec4
}

func resolveVehicleSpec(spec VehicleSpec) (resolvedVehicleSpec, error) {
	vType := strings.ToLower(strings.TrimSpace(spec.Type))
	if vType == "" {
		vType = VehicleTypeSpaceship
	}
	valid := false
	for _, t := range VehicleKitTypes() {
		if vType == t {
			valid = true
			break
		}
	}
	if !valid {
		return resolvedVehicleSpec{}, fmt.Errorf("scene: unsupported vehicle type %q (want one of: %s)", spec.Type, strings.Join(VehicleKitTypes(), ", "))
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultVehicleScale
	}
	if !IsPositiveFinite(scale) {
		return resolvedVehicleSpec{}, fmt.Errorf("scene: vehicle scale must be positive, got %v", spec.Scale)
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

	primaryCol, err := parseColor(spec.PrimaryColor, DefaultVehiclePrimaryColor, "primary-color")
	if err != nil {
		return resolvedVehicleSpec{}, err
	}
	accentCol, err := parseColor(spec.AccentColor, DefaultVehicleAccentColor, "accent-color")
	if err != nil {
		return resolvedVehicleSpec{}, err
	}
	emissiveCol, err := parseColor(spec.EmissiveColor, DefaultVehicleEmissiveColor, "emissive-color")
	if err != nil {
		return resolvedVehicleSpec{}, err
	}
	metalCol, err := scenescatter.ParseCurveColor(vehicleMetalColorHex)
	if err != nil {
		return resolvedVehicleSpec{}, err
	}
	glassCol, err := scenescatter.ParseCurveColor(vehicleGlassColorHex)
	if err != nil {
		return resolvedVehicleSpec{}, err
	}

	return resolvedVehicleSpec{
		vehicleType:   vType,
		scale:         scale,
		seed:          spec.Seed,
		primaryColor:  primaryCol,
		accentColor:   accentCol,
		metalColor:    metalCol,
		glassColor:    glassCol,
		emissiveColor: emissiveCol,
	}, nil
}

// vehicleMeshBuilder wraps propMeshBuilder with hard-surface vehicle primitives.
type VehicleMeshBuilder struct {
	PropMeshBuilder
}

func VVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func vVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func vMirrorX(p [3]float64) [3]float64 {
	return [3]float64{-p[0], p[1], p[2]}
}

// vBasisFromAxis builds a deterministic right-handed orthonormal frame (u, v, axis)
// where axis is unit length and cross(u, v) == axis.
func VBasisFromAxis(axis [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(axis, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	u = scenescatter.CVecNormalize(scenescatter.SVecCross(ref, axis))
	v = scenescatter.CVecNormalize(scenescatter.SVecCross(axis, u))
	return u, v
}

// addMirroredBox emits a box on +X and its mirror across X = 0.
func (b *VehicleMeshBuilder) AddMirroredBox(x0, x1, y0, y1, z0, z1 float64) {
	b.AddBox(x0, x1, y0, y1, z0, z1)
	b.AddBox(-x1, -x0, y0, y1, z0, z1)
}

// addMirroredOrientedBox emits an oriented box and its exact X = 0 mirror.
func (b *VehicleMeshBuilder) AddMirroredOrientedBox(center, ax, ay, az [3]float64, sx, sy, sz float64) {
	b.AddOrientedBox(center, ax, ay, az, sx, sy, sz)
	mCenter := vMirrorX(center)
	mAx := scenescatter.CVecNormalize(vMirrorX(ax))
	mAy := scenescatter.CVecNormalize(vMirrorX(ay))
	mAz := scenescatter.CVecNormalize(scenescatter.SVecCross(mAx, mAy))
	b.AddOrientedBox(mCenter, mAx, mAy, mAz, sx, sy, sz)
}

// addCylinderAxis emits a tapered or straight closed cylinder/frustum along the segment
// from p0 (radius r0) to p1 (radius r1) with smooth or faceted normals and arc-length UVs.
func (b *VehicleMeshBuilder) AddCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 || (r0 <= 1e-9 && r1 <= 1e-9) {
		return
	}
	d := VVecSub(p1, p0)
	length := vVecLen(d)
	if length <= 1e-9 {
		return
	}
	axis := PVecScale(d, 1.0/length)
	uAxis, vAxis := VBasisFromAxis(axis)
	smooth := segs >= 12

	dr := r1 - r0
	slopeLen := math.Hypot(length, dr)
	nRadScale := length / slopeLen
	nAxScale := -dr / slopeLen
	avgCirc := 2.0 * math.Pi * max(0.5*(r0+r1), 1e-4)

	ringPt := func(basePt [3]float64, r, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return PVecAdd(basePt, PVecAdd(PVecScale(uAxis, r*c), PVecScale(vAxis, r*s)))
	}
	ringNrm := func(ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		radDir := PVecAdd(PVecScale(uAxis, c), PVecScale(vAxis, s))
		return scenescatter.CVecNormalize(PVecAdd(PVecScale(radDir, nRadScale), PVecScale(axis, nAxScale)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		q0 := ringPt(p0, r0, a0)
		q1 := ringPt(p0, r0, a1)
		q2 := ringPt(p1, r1, a1)
		q3 := ringPt(p1, r1, a0)

		if r0 <= 1e-9 {
			am := 0.5 * (a0 + a1)
			b.AddTri(p0, q2, q3, ringNrm(am))
		} else if r1 <= 1e-9 {
			am := 0.5 * (a0 + a1)
			b.AddTri(q0, q1, p1, ringNrm(am))
		} else {
			var n0, n1 [3]float64
			if smooth {
				n0 = ringNrm(a0)
				n1 = ringNrm(a1)
			} else {
				nm := ringNrm(0.5 * (a0 + a1))
				n0, n1 = nm, nm
			}
			// Verify outward winding: (q1-q0) x (q2-q0) should align with n0.
			e1 := VVecSub(q1, q0)
			e2 := VVecSub(q2, q0)
			u0 := float32(avgCirc * float64(i) / float64(segs))
			u1 := float32(avgCirc * float64(i+1) / float64(segs))
			v0 := float32(0)
			v1 := float32(slopeLen)

			if scenescatter.CVecDot(scenescatter.SVecCross(e1, e2), n0) < 0 {
				q0, q1 = q1, q0
				q2, q3 = q3, q2
				n0, n1 = n1, n0
				u0, u1 = u1, u0
			}
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos,
				math3d.Vec3{X: float32(q0[0]), Y: float32(q0[1]), Z: float32(q0[2])},
				math3d.Vec3{X: float32(q1[0]), Y: float32(q1[1]), Z: float32(q1[2])},
				math3d.Vec3{X: float32(q2[0]), Y: float32(q2[1]), Z: float32(q2[2])},
				math3d.Vec3{X: float32(q3[0]), Y: float32(q3[1]), Z: float32(q3[2])},
			)
			b.Nrm = append(b.Nrm,
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
				math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
				math3d.Vec3{X: float32(n0[0]), Y: float32(n0[1]), Z: float32(n0[2])},
			)
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}

		if cap0 && r0 > 1e-6 {
			b.AddTri(p0, q1, q0, PVecScale(axis, -1))
		}
		if cap1 && r1 > 1e-6 {
			b.AddTri(p1, q3, q2, axis)
		}
	}
}

// addMirroredCylinderAxis emits a cylinder along p0->p1 and its X = 0 mirror.
func (b *VehicleMeshBuilder) AddMirroredCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	b.AddCylinderAxis(p0, p1, r0, r1, segs, cap0, cap1)
	b.AddCylinderAxis(vMirrorX(p0), vMirrorX(p1), r0, r1, segs, cap0, cap1)
}

// addUVSphere emits a closed smooth ellipsoid centered at center with semi-axes (rx, ry, rz).
func (b *VehicleMeshBuilder) AddUVSphere(center [3]float64, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 1e-9 || ry <= 1e-9 || rz <= 1e-9 || latSegs < 3 || lonSegs < 4 {
		return
	}
	eval := func(lat, lon int) (pos, nrm [3]float64) {
		phi := -0.5*math.Pi + math.Pi*float64(lat)/float64(latSegs)
		theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
		cp, sp := math.Cos(phi), math.Sin(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		pos = [3]float64{
			center[0] + rx*cp*ct,
			center[1] + ry*sp,
			center[2] - rz*cp*st,
		}
		nrm = scenescatter.CVecNormalize([3]float64{
			(cp * ct) / rx,
			sp / ry,
			-(cp * st) / rz,
		})
		return pos, nrm
	}

	for lat := range latSegs {
		v0 := float32(float64(lat) / float64(latSegs))
		v1 := float32(float64(lat+1) / float64(latSegs))
		for lon := range lonSegs {
			u0 := float32(float64(lon) / float64(lonSegs))
			u1 := float32(float64(lon+1) / float64(lonSegs))

			p00, n00 := eval(lat, lon)
			p10, n10 := eval(lat, lon+1)
			p11, n11 := eval(lat+1, lon+1)
			p01, n01 := eval(lat+1, lon)

			if lat == 0 {
				// Bottom pole fan.
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos,
					math3d.Vec3{X: float32(p00[0]), Y: float32(p00[1]), Z: float32(p00[2])},
					math3d.Vec3{X: float32(p11[0]), Y: float32(p11[1]), Z: float32(p11[2])},
					math3d.Vec3{X: float32(p01[0]), Y: float32(p01[1]), Z: float32(p01[2])},
				)
				b.Nrm = append(b.Nrm,
					math3d.Vec3{X: float32(n00[0]), Y: float32(n00[1]), Z: float32(n00[2])},
					math3d.Vec3{X: float32(n11[0]), Y: float32(n11[1]), Z: float32(n11[2])},
					math3d.Vec3{X: float32(n01[0]), Y: float32(n01[1]), Z: float32(n01[2])},
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: 0.5 * (u0 + u1), Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2)
				continue
			}
			if lat == latSegs-1 {
				// Top pole fan.
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos,
					math3d.Vec3{X: float32(p00[0]), Y: float32(p00[1]), Z: float32(p00[2])},
					math3d.Vec3{X: float32(p10[0]), Y: float32(p10[1]), Z: float32(p10[2])},
					math3d.Vec3{X: float32(p01[0]), Y: float32(p01[1]), Z: float32(p01[2])},
				)
				b.Nrm = append(b.Nrm,
					math3d.Vec3{X: float32(n00[0]), Y: float32(n00[1]), Z: float32(n00[2])},
					math3d.Vec3{X: float32(n10[0]), Y: float32(n10[1]), Z: float32(n10[2])},
					math3d.Vec3{X: float32(n01[0]), Y: float32(n01[1]), Z: float32(n01[2])},
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: 0.5 * (u0 + u1), Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2)
				continue
			}

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos,
				math3d.Vec3{X: float32(p00[0]), Y: float32(p00[1]), Z: float32(p00[2])},
				math3d.Vec3{X: float32(p10[0]), Y: float32(p10[1]), Z: float32(p10[2])},
				math3d.Vec3{X: float32(p11[0]), Y: float32(p11[1]), Z: float32(p11[2])},
				math3d.Vec3{X: float32(p01[0]), Y: float32(p01[1]), Z: float32(p01[2])},
			)
			b.Nrm = append(b.Nrm,
				math3d.Vec3{X: float32(n00[0]), Y: float32(n00[1]), Z: float32(n00[2])},
				math3d.Vec3{X: float32(n10[0]), Y: float32(n10[1]), Z: float32(n10[2])},
				math3d.Vec3{X: float32(n11[0]), Y: float32(n11[1]), Z: float32(n11[2])},
				math3d.Vec3{X: float32(n01[0]), Y: float32(n01[1]), Z: float32(n01[2])},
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
}

// addLoftClosed lofts a sequence of closed cross-section rings ordered along +Z (from rear to front)
// with hard-surface faceted normals oriented outward from each section's centroid.
func (b *VehicleMeshBuilder) AddLoftClosed(sections [][][3]float64, capStart, capEnd bool) {
	if len(sections) < 2 {
		return
	}
	m := len(sections[0])
	if m < 3 {
		return
	}
	centroid := func(ring [][3]float64) [3]float64 {
		var c [3]float64
		for _, p := range ring {
			c[0] += p[0]
			c[1] += p[1]
			c[2] += p[2]
		}
		inv := 1.0 / float64(len(ring))
		return [3]float64{c[0] * inv, c[1] * inv, c[2] * inv}
	}

	for si := 0; si < len(sections)-1; si++ {
		r0, r1 := sections[si], sections[si+1]
		if len(r0) != m || len(r1) != m {
			continue
		}
		c0, c1 := centroid(r0), centroid(r1)
		midC := PVecScale(PVecAdd(c0, c1), 0.5)
		for i := range m {
			j := (i + 1) % m
			p0, p1, p2, p3 := r0[i], r0[j], r1[j], r1[i]
			e1 := VVecSub(p1, p0)
			e2 := VVecSub(p2, p0)
			n := scenescatter.SVecCross(e1, e2)
			if scenescatter.CVecDot(n, n) <= 1e-18 {
				e3 := VVecSub(p3, p0)
				n = scenescatter.SVecCross(e2, e3)
			}
			if scenescatter.CVecDot(n, n) <= 1e-18 {
				continue
			}
			n = scenescatter.CVecNormalize(n)
			faceMid := PVecScale(PVecAdd(PVecAdd(p0, p1), PVecAdd(p2, p3)), 0.25)
			if scenescatter.CVecDot(n, VVecSub(faceMid, midC)) < 0 {
				n = PVecScale(n, -1)
			}
			// Split into two triangles so slightly twisted loft quads stay planar and crisp.
			b.AddTri(p0, p1, p2, n)
			b.AddTri(p0, p2, p3, n)
		}
	}

	if capStart {
		r := sections[0]
		c := centroid(r)
		dir := scenescatter.CVecNormalize(VVecSub(c, centroid(sections[1])))
		for i := range m {
			j := (i + 1) % m
			b.AddTri(c, r[j], r[i], dir)
		}
	}
	if capEnd {
		r := sections[len(sections)-1]
		c := centroid(r)
		dir := scenescatter.CVecNormalize(VVecSub(c, centroid(sections[len(sections)-2])))
		for i := range m {
			j := (i + 1) % m
			b.AddTri(c, r[i], r[j], dir)
		}
	}
}

// addSweptWingPair emits a symmetric pair of 3D hard-surface wings mirrored across X = 0.
// rootLE/rootTE define the chord at the fuselage root (+X side), tipLE/tipTE at the wingtip.
func (b *VehicleMeshBuilder) addSweptWingPair(rootLE, rootTE, tipLE, tipTE [3]float64, rootThick, tipThick float64) {
	emitOne := func(rLE, rTE, tLE, tTE [3]float64) {
		rMid := PVecScale(PVecAdd(rLE, rTE), 0.5)
		tMid := PVecScale(PVecAdd(tLE, tTE), 0.5)
		// 4-point diamond/hex airfoil cross-section at root and tip.
		rTop := [3]float64{rMid[0], rMid[1] + 0.55*rootThick, rMid[2]}
		rBot := [3]float64{rMid[0], rMid[1] - 0.45*rootThick, rMid[2]}
		tTop := [3]float64{tMid[0], tMid[1] + 0.55*tipThick, tMid[2]}
		tBot := [3]float64{tMid[0], tMid[1] - 0.45*tipThick, tMid[2]}
		rootRing := [][3]float64{rLE, rTop, rTE, rBot}
		tipRing := [][3]float64{tLE, tTop, tTE, tBot}
		b.AddLoftClosed([][][3]float64{rootRing, tipRing}, true, true)
	}
	emitOne(rootLE, rootTE, tipLE, tipTE)
	emitOne(vMirrorX(rootLE), vMirrorX(rootTE), vMirrorX(tipLE), vMirrorX(tipTE))
}

// addFinPair emits a symmetric pair of canted vertical/angled tail stabilizers mirrored across X = 0.
func (b *VehicleMeshBuilder) addFinPair(rootLE, rootTE, tipLE, tipTE [3]float64, rootThick, tipThick float64) {
	emitOne := func(rLE, rTE, tLE, tTE [3]float64) {
		// Compute local normal perpendicular to fin plane.
		span := VVecSub(tLE, rLE)
		chord := VVecSub(rTE, rLE)
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(span, chord))
		rMid := PVecScale(PVecAdd(rLE, rTE), 0.5)
		tMid := PVecScale(PVecAdd(tLE, tTE), 0.5)
		rOut := PVecAdd(rMid, PVecScale(n, 0.5*rootThick))
		rIn := PVecAdd(rMid, PVecScale(n, -0.5*rootThick))
		tOut := PVecAdd(tMid, PVecScale(n, 0.5*tipThick))
		tIn := PVecAdd(tMid, PVecScale(n, -0.5*tipThick))
		rootRing := [][3]float64{rLE, rOut, rTE, rIn}
		tipRing := [][3]float64{tLE, tOut, tTE, tIn}
		b.AddLoftClosed([][][3]float64{rootRing, tipRing}, true, true)
	}
	emitOne(rootLE, rootTE, tipLE, tipTE)
	emitOne(vMirrorX(rootLE), vMirrorX(rootTE), vMirrorX(tipLE), vMirrorX(tipTE))
}

// BuildVehicle generates a deterministic, bottom-center-pivoted, +Z-facing, X-symmetric
// procedural game vehicle with named PBR material slots ("hull", "accent", "metal", "glass", "emissive"),
// clean hard-surface UVs, unit normals, and glTF tangents.
func BuildVehicle(spec VehicleSpec) (*sceneclothedit1.Scene, VehicleStats, error) {
	norm, err := resolveVehicleSpec(spec)
	if err != nil {
		return nil, VehicleStats{}, err
	}

	rng := NewPropRNG(norm.seed)
	var hullB, accentB, metalB, glassB, emissiveB VehicleMeshBuilder

	isWooden := norm.vehicleType == VehicleTypeBoat || norm.vehicleType == VehicleTypeCart

	switch norm.vehicleType {
	case VehicleTypeSpaceship:
		buildVehicleSpaceship(&hullB, &accentB, &metalB, &glassB, &emissiveB, norm.scale, rng)
	case VehicleTypeRover:
		buildVehicleRover(&hullB, &accentB, &metalB, &glassB, &emissiveB, norm.scale, rng)
	case VehicleTypeBoat:
		buildVehicleBoat(&hullB, &accentB, &metalB, norm.scale, rng)
	case VehicleTypeCart:
		buildVehicleCart(&hullB, &accentB, &metalB, norm.scale, rng)
	case VehicleTypeDrone:
		buildVehicleDrone(&hullB, &accentB, &metalB, &glassB, &emissiveB, norm.scale, rng)
	}

	hullRough := float32(vehicleHullMetalRoughness)
	hullMetal := float32(vehicleHullMetalMetallic)
	accentRough := float32(vehicleAccentMetalRoughness)
	accentMetal := float32(vehicleAccentMetalMetallic)
	if isWooden {
		hullRough = vehicleHullWoodRoughness
		hullMetal = vehicleHullWoodMetallic
		accentRough = vehicleAccentWoodRoughness
		accentMetal = vehicleAccentWoodMetallic
	}

	type slotSpec struct {
		name         string
		builder      *VehicleMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		transmission float32
		ior          float32
		emissive     math3d.Vec3
	}
	slots := []slotSpec{
		{name: "hull", builder: &hullB, color: norm.primaryColor, roughness: hullRough, metallic: hullMetal},
		{name: "accent", builder: &accentB, color: norm.accentColor, roughness: accentRough, metallic: accentMetal},
		{name: "metal", builder: &metalB, color: norm.metalColor, roughness: vehicleMetalRoughness, metallic: vehicleMetalMetallic},
		{
			name:         "glass",
			builder:      &glassB,
			color:        norm.glassColor,
			roughness:    vehicleGlassRoughness,
			metallic:     vehicleGlassMetallic,
			transmission: vehicleGlassTransmission,
			ior:          vehicleGlassIOR,
		},
		{
			name:      "emissive",
			builder:   &emissiveB,
			color:     norm.emissiveColor,
			roughness: vehicleEmissiveRoughness,
			metallic:  0,
			emissive: math3d.Vec3{
				X: norm.emissiveColor.X * vehicleEmissiveStrength,
				Y: norm.emissiveColor.Y * vehicleEmissiveStrength,
				Z: norm.emissiveColor.Z * vehicleEmissiveStrength,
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
			return nil, VehicleStats{}, fmt.Errorf("scene: vehicle %s %s tangents: %w", norm.vehicleType, sl.name, err)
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
			Name:         sl.name,
			DoubleSided:  sl.name == "hull", // seen from both sides
			BaseColor:    sl.color,
			Roughness:    sl.roughness,
			Metallic:     sl.metallic,
			Transmission: sl.transmission,
			IOR:          sl.ior,
			Emissive:     sl.emissive,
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
		return nil, VehicleStats{}, fmt.Errorf("scene: vehicle %q produced no geometry", norm.vehicleType)
	}

	nodeName := "vehicle_" + strings.ReplaceAll(norm.vehicleType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, VehicleStats{}, err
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
	stats := VehicleStats{
		Type:        norm.vehicleType,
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

// buildVehicleSpaceship constructs a starfighter with a faceted lofted fuselage,
// swept delta or forward-swept wings, tinted glass cockpit canopy, twin glowing
// engine thrusters, canted tail stabilizers, and grounded landing skids.
func buildVehicleSpaceship(hull, accent, metal, glass, emissive *VehicleMeshBuilder, s float64, rng *PropRNG) {
	forwardSwept := rng.Intn(2) == 1
	wingSpan := rng.RangeF(2.15, 2.45) * s
	baseY := 0.34 * s // Belly clearance above landing skids.

	// Helper to build a symmetric 6-point faceted fuselage cross-section at station z.
	fuseRing := func(z, halfW, botY, midY, topY, chineW float64) [][3]float64 {
		return [][3]float64{
			{0, topY, z},
			{chineW, midY + 0.35*(topY-midY), z},
			{halfW, midY, z},
			{chineW * 0.85, botY, z},
			{-chineW * 0.85, botY, z},
			{-halfW, midY, z},
			{-chineW, midY + 0.35*(topY-midY), z},
		}
	}

	// Main faceted fuselage lofted from rear engine bay (-Z) to pointed nose (+Z).
	fuseSections := [][][3]float64{
		fuseRing(-2.15*s, 0.58*s, baseY+0.04*s, baseY+0.26*s, baseY+0.52*s, 0.42*s),
		fuseRing(-1.20*s, 0.72*s, baseY, baseY+0.30*s, baseY+0.64*s, 0.50*s),
		fuseRing(-0.10*s, 0.76*s, baseY, baseY+0.32*s, baseY+0.68*s, 0.52*s),
		fuseRing(0.95*s, 0.62*s, baseY+0.02*s, baseY+0.28*s, baseY+0.58*s, 0.40*s),
		fuseRing(1.85*s, 0.34*s, baseY+0.08*s, baseY+0.22*s, baseY+0.38*s, 0.22*s),
		fuseRing(2.65*s, 0.08*s, baseY+0.15*s, baseY+0.19*s, baseY+0.24*s, 0.05*s),
	}
	hull.AddLoftClosed(fuseSections, true, true)

	// Nose cone tip sensor probe (metal).
	metal.AddCylinderAxis([3]float64{0, baseY + 0.19*s, 2.62 * s}, [3]float64{0, baseY + 0.19*s, 2.90 * s}, 0.045*s, 0.01*s, 8, false, true)

	// Accent dorsal spine and nose trim stripe.
	accent.AddBox(-0.11*s, 0.11*s, baseY+0.52*s, baseY+0.67*s, -2.05*s, -0.45*s)
	accent.AddBox(-0.14*s, 0.14*s, baseY+0.36*s, baseY+0.44*s, 1.35*s, 2.10*s)

	// Side intake cowlings flanking the mid-fuselage.
	hull.AddMirroredBox(0.58*s, 0.86*s, baseY+0.08*s, baseY+0.44*s, -0.85*s, 0.65*s)
	metal.AddMirroredBox(0.62*s, 0.83*s, baseY+0.12*s, baseY+0.40*s, 0.62*s, 0.72*s)
	accent.AddMirroredBox(0.83*s, 0.89*s, baseY+0.18*s, baseY+0.34*s, -0.75*s, 0.55*s)

	// Tinted glass faceted teardrop cockpit canopy.
	canopyRing := func(z, halfW, botY, topY float64) [][3]float64 {
		return [][3]float64{
			{0, topY, z},
			{halfW * 0.75, botY + 0.65*(topY-botY), z},
			{halfW, botY, z},
			{-halfW, botY, z},
			{-halfW * 0.75, botY + 0.65*(topY-botY), z},
		}
	}
	canopySections := [][][3]float64{
		canopyRing(-0.48*s, 0.24*s, baseY+0.62*s, baseY+0.78*s),
		canopyRing(0.05*s, 0.37*s, baseY+0.60*s, baseY+1.02*s),
		canopyRing(0.65*s, 0.34*s, baseY+0.55*s, baseY+0.96*s),
		canopyRing(1.22*s, 0.20*s, baseY+0.44*s, baseY+0.66*s),
		canopyRing(1.52*s, 0.08*s, baseY+0.36*s, baseY+0.44*s),
	}
	glass.AddLoftClosed(canopySections, true, true)
	// Cockpit frame bow ribs (metal).
	metal.AddBox(-0.37*s, 0.37*s, baseY+0.58*s, baseY+0.64*s, -0.46*s, 1.15*s)
	metal.AddCylinderAxis([3]float64{-0.35 * s, baseY + 0.61*s, 0.40 * s}, [3]float64{0, baseY + 1.01*s, 0.35 * s}, 0.022*s, 0.022*s, 6, true, true)
	metal.AddCylinderAxis([3]float64{0.35 * s, baseY + 0.61*s, 0.40 * s}, [3]float64{0, baseY + 1.01*s, 0.35 * s}, 0.022*s, 0.022*s, 6, true, true)

	// Swept delta or forward-swept main wings.
	wingY := baseY + 0.24*s
	var rootLE, rootTE, tipLE, tipTE [3]float64
	if forwardSwept {
		rootLE = [3]float64{0.68 * s, wingY, -0.15 * s}
		rootTE = [3]float64{0.68 * s, wingY, -1.75 * s}
		tipLE = [3]float64{wingSpan, wingY + 0.08*s, 0.65 * s}
		tipTE = [3]float64{wingSpan, wingY + 0.08*s, -0.25 * s}
	} else {
		rootLE = [3]float64{0.68 * s, wingY, 0.55 * s}
		rootTE = [3]float64{0.68 * s, wingY, -1.75 * s}
		tipLE = [3]float64{wingSpan, wingY - 0.05*s, -1.05 * s}
		tipTE = [3]float64{wingSpan, wingY - 0.05*s, -1.92 * s}
	}
	hull.addSweptWingPair(rootLE, rootTE, tipLE, tipTE, 0.17*s, 0.07*s)

	// Accent wingtip panels & wingtip laser cannons + nav strobes.
	tipMidZ := 0.5 * (tipLE[2] + tipTE[2])
	tipY := tipLE[1]
	accent.AddMirroredBox(wingSpan-0.28*s, wingSpan+0.02*s, tipY-0.045*s, tipY+0.055*s, tipTE[2], tipLE[2])
	metal.AddMirroredCylinderAxis(
		[3]float64{wingSpan + 0.03*s, tipY, tipMidZ - 0.35*s},
		[3]float64{wingSpan + 0.03*s, tipY, tipMidZ + 0.72*s},
		0.042*s, 0.026*s, 10, true, true,
	)
	emissive.AddMirroredBox(wingSpan+0.01*s, wingSpan+0.06*s, tipY-0.02*s, tipY+0.02*s, tipMidZ+0.68*s, tipMidZ+0.75*s)

	// Twin canted V-tail vertical stabilizers.
	hull.addFinPair(
		[3]float64{0.44 * s, baseY + 0.50*s, -0.95 * s},
		[3]float64{0.44 * s, baseY + 0.46*s, -2.05 * s},
		[3]float64{0.88 * s, baseY + 1.24*s, -1.65 * s},
		[3]float64{0.88 * s, baseY + 1.20*s, -2.28 * s},
		0.09*s, 0.045*s,
	)
	accent.addFinPair(
		[3]float64{0.78 * s, baseY + 1.08*s, -1.50 * s},
		[3]float64{0.78 * s, baseY + 1.04*s, -2.22 * s},
		[3]float64{0.89 * s, baseY + 1.25*s, -1.66 * s},
		[3]float64{0.89 * s, baseY + 1.21*s, -2.29 * s},
		0.055*s, 0.048*s,
	)

	// Twin engine nacelles + glowing emissive thruster nozzles.
	engY := baseY + 0.28*s
	engX := 0.36 * s
	metal.AddMirroredCylinderAxis([3]float64{engX, engY, -1.70 * s}, [3]float64{engX, engY, -2.42 * s}, 0.25*s, 0.21*s, 16, true, true)
	emissive.AddMirroredCylinderAxis([3]float64{engX, engY, -2.35 * s}, [3]float64{engX, engY, -2.46 * s}, 0.17*s, 0.15*s, 16, true, true)

	// Grounded tripod landing gear (1 nose skid + 2 main skids resting flush on Y = 0).
	// Nose strut & pad.
	metal.AddCylinderAxis([3]float64{0, baseY + 0.08*s, 1.35 * s}, [3]float64{0, 0.05 * s, 1.48 * s}, 0.04*s, 0.032*s, 8, true, true)
	metal.AddBox(-0.10*s, 0.10*s, 0, 0.05*s, 1.28*s, 1.68*s)
	// Rear main struts & pads.
	metal.AddMirroredCylinderAxis([3]float64{0.62 * s, baseY + 0.05*s, -0.92 * s}, [3]float64{0.82 * s, 0.05 * s, -1.00 * s}, 0.045*s, 0.038*s, 8, true, true)
	metal.AddMirroredBox(0.70*s, 0.94*s, 0, 0.05*s, -1.26*s, -0.74*s)
}

// buildVehicleRover constructs an armored 4- or 6-wheeled off-road/sci-fi rover
// with treaded wheels, flared wheel arches, sloped windshield cabin, roof cargo rack,
// and glowing headlights.
func buildVehicleRover(hull, accent, metal, glass, emissive *VehicleMeshBuilder, s float64, rng *PropRNG) {
	sixWheeled := rng.Intn(2) == 1
	wheelR := 0.44 * s
	wheelW := 0.28 * s
	wheelTrackX := 0.96 * s // Outer face at ~1.10*s.

	var axleZs []float64
	if sixWheeled {
		axleZs = []float64{-1.42 * s, 0.02 * s, 1.44 * s}
	} else {
		axleZs = []float64{-1.28 * s, 1.34 * s}
	}

	// Wheels, suspension axles, and flared wheel arches.
	for _, az := range axleZs {
		// Transverse axle housing.
		metal.AddCylinderAxis([3]float64{-wheelTrackX, wheelR, az}, [3]float64{wheelTrackX, wheelR, az}, 0.065*s, 0.065*s, 10, true, true)
		for _, sx := range []float64{-1, 1} {
			innerX := sx * (wheelTrackX - wheelW*0.5)
			outerX := sx * (wheelTrackX + wheelW*0.5)
			// Main tire drum.
			metal.AddCylinderAxis([3]float64{innerX, wheelR, az}, [3]float64{outerX, wheelR, az}, wheelR, wheelR, 20, true, true)
			// Accent recessed wheel rim ring & hubcap.
			rimOuter := sx * (wheelTrackX + wheelW*0.5 + 0.015*s)
			accent.AddCylinderAxis([3]float64{outerX, wheelR, az}, [3]float64{rimOuter, wheelR, az}, wheelR*0.56, wheelR*0.52, 12, true, true)
			metal.AddCylinderAxis([3]float64{rimOuter, wheelR, az}, [3]float64{sx * (wheelTrackX + wheelW*0.5 + 0.035*s), wheelR, az}, wheelR*0.22, wheelR*0.18, 8, true, true)

			// Raised tread lugs around tire circumference (kept inside radius so MinY stays 0).
			const treads = 12
			treadR := wheelR - 0.018*s
			for ti := range treads {
				ang := 2.0 * math.Pi * float64(ti) / float64(treads)
				cy := wheelR + treadR*math.Sin(ang)
				cz := az + treadR*math.Cos(ang)
				radDir := [3]float64{0, math.Sin(ang), math.Cos(ang)}
				tanDir := [3]float64{0, math.Cos(ang), -math.Sin(ang)}
				metal.AddOrientedBox([3]float64{sx * wheelTrackX, cy, cz}, [3]float64{1, 0, 0}, radDir, tanDir, wheelW*0.92, 0.036*s, 0.065*s)
			}
		}

		// Flared armored wheel arch fender over each wheel pair (accent).
		archY0 := wheelR + 0.48*s
		archY1 := archY0 + 0.11*s
		accent.AddMirroredBox(0.76*s, 1.13*s, archY0, archY1, az-0.44*s, az+0.44*s)
		// Front & rear angled arch lips.
		for _, dz := range []float64{-1, 1} {
			tilt := dz * 0.65
			ay := scenescatter.CVecNormalize([3]float64{0, 1, tilt})
			azDir := scenescatter.CVecNormalize([3]float64{0, -tilt, 1})
			accent.AddMirroredOrientedBox(
				[3]float64{0.945 * s, wheelR + 0.34*s, az + dz*0.50*s},
				[3]float64{1, 0, 0}, ay, azDir, 0.36*s, 0.09*s, 0.26*s,
			)
		}
	}

	// Lower armored chassis tub (lofted along Z from rear -2.02*s to front +2.05*s).
	tubRing := func(z, halfW, botY, midY, topY float64) [][3]float64 {
		return [][3]float64{
			{halfW * 0.88, topY, z},
			{halfW, midY, z},
			{halfW * 0.82, botY, z},
			{-halfW * 0.82, botY, z},
			{-halfW, midY, z},
			{-halfW * 0.88, topY, z},
		}
	}
	hull.AddLoftClosed([][][3]float64{
		tubRing(-2.02*s, 0.72*s, 0.56*s, 0.86*s, 1.12*s),
		tubRing(-1.68*s, 0.82*s, 0.44*s, 0.84*s, 1.16*s),
		tubRing(1.52*s, 0.82*s, 0.44*s, 0.84*s, 1.14*s),
		tubRing(2.05*s, 0.70*s, 0.58*s, 0.82*s, 1.02*s),
	}, true, true)

	// Side accent armor skirts between wheels.
	accent.AddMirroredBox(0.78*s, 0.86*s, 0.50*s, 0.82*s, -0.78*s, 0.82*s)

	// Heavy front & rear metal bumpers + skid plate.
	metal.AddBox(-0.84*s, 0.84*s, 0.54*s, 0.72*s, 2.02*s, 2.18*s)
	metal.AddBox(-0.80*s, 0.80*s, 0.54*s, 0.70*s, -2.14*s, -2.00*s)
	// Front bull-bar upright guards.
	metal.AddMirroredBox(0.32*s, 0.40*s, 0.68*s, 1.04*s, 2.08*s, 2.16*s)
	metal.AddCylinderAxis([3]float64{-0.40 * s, 1.00 * s, 2.12 * s}, [3]float64{0.40 * s, 1.00 * s, 2.12 * s}, 0.032*s, 0.032*s, 8, true, true)

	// Armored cabin superstructure (lofted with sloped front windshield).
	cabRing := func(z, halfW, botY, topY float64) [][3]float64 {
		return [][3]float64{
			{halfW * 0.86, topY, z},
			{halfW, botY, z},
			{-halfW, botY, z},
			{-halfW * 0.86, topY, z},
		}
	}
	hull.AddLoftClosed([][][3]float64{
		cabRing(-1.62*s, 0.74*s, 1.12*s, 1.72*s),
		cabRing(0.86*s, 0.74*s, 1.12*s, 1.72*s),
		cabRing(1.48*s, 0.68*s, 1.08*s, 1.18*s),
	}, true, true)

	// Sloped panoramic front windshield (glass) & side windows (glass).
	glass.AddLoftClosed([][][3]float64{
		cabRing(0.88*s, 0.63*s, 1.18*s, 1.66*s),
		cabRing(1.44*s, 0.61*s, 1.14*s, 1.22*s),
	}, true, true)
	glass.AddMirroredBox(0.66*s, 0.745*s, 1.22*s, 1.60*s, -0.55*s, 0.72*s)

	// Roof cargo rack rails + crossbars (metal) + cargo pods (accent).
	rackY := 1.84 * s
	metal.AddMirroredCylinderAxis([3]float64{0.56 * s, rackY, -1.50 * s}, [3]float64{0.56 * s, rackY, 0.70 * s}, 0.028*s, 0.028*s, 8, true, true)
	for _, pz := range []float64{-1.42 * s, -0.40 * s, 0.62 * s} {
		metal.AddMirroredCylinderAxis([3]float64{0.56 * s, 1.70 * s, pz}, [3]float64{0.56 * s, rackY, pz}, 0.026*s, 0.026*s, 8, true, true)
		metal.AddCylinderAxis([3]float64{-0.56 * s, rackY, pz}, [3]float64{0.56 * s, rackY, pz}, 0.024*s, 0.024*s, 8, true, true)
	}
	accent.AddMirroredBox(0.08*s, 0.48*s, 1.72*s, 1.94*s, -1.36*s, -0.52*s)
	// Rear comms mast.
	metal.AddMirroredCylinderAxis([3]float64{0.52 * s, 1.72 * s, -1.52 * s}, [3]float64{0.52 * s, 2.28 * s, -1.58 * s}, 0.018*s, 0.008*s, 6, true, true)

	// Headlights (front +Z), roof light bar, and rear brake lights (emissive).
	metal.AddMirroredBox(0.42*s, 0.66*s, 0.80*s, 0.94*s, 1.96*s, 2.06*s)
	emissive.AddMirroredBox(0.44*s, 0.64*s, 0.82*s, 0.92*s, 2.04*s, 2.09*s)
	// Roof light bar.
	metal.AddBox(-0.44*s, 0.44*s, 1.74*s, 1.84*s, 0.68*s, 0.80*s)
	emissive.AddBox(-0.40*s, 0.40*s, 1.76*s, 1.82*s, 0.78*s, 0.82*s)
	// Rear taillights.
	emissive.AddMirroredBox(0.44*s, 0.66*s, 0.84*s, 0.94*s, -2.05*s, -2.01*s)
}

// buildVehicleBoat constructs a tapered wooden/fiberglass hull boat with a grounded keel,
// bow stem, hollow open cockpit, gunwale rails, bench thwarts, transom, and optional mast/sail.
func buildVehicleBoat(hull, accent, metal *VehicleMeshBuilder, s float64, rng *PropRNG) {
	hasMastSail := rng.Intn(2) == 1

	// Station table from stern (-Z) to bow (+Z): (z, halfBeam, chineW, keelY, gunwaleY).
	type boatStation struct {
		z, halfW, chineW, keelY, gunY float64
	}
	stations := []boatStation{
		{-2.25 * s, 0.56 * s, 0.36 * s, 0.06 * s, 0.70 * s},
		{-1.45 * s, 0.74 * s, 0.50 * s, 0.05 * s, 0.68 * s},
		{-0.35 * s, 0.82 * s, 0.56 * s, 0.05 * s, 0.66 * s},
		{0.85 * s, 0.70 * s, 0.44 * s, 0.06 * s, 0.72 * s},
		{1.75 * s, 0.36 * s, 0.18 * s, 0.12 * s, 0.80 * s},
		{2.35 * s, 0.05 * s, 0.03 * s, 0.28 * s, 0.88 * s},
	}

	wallT := 0.065 * s
	// Build hollow U-shaped hull wall between consecutive stations so interior is open from above.
	for i := 0; i < len(stations)-1; i++ {
		st0, st1 := stations[i], stations[i+1]
		// 5-point outer profile (port gunwale -> port chine -> keel -> stbd chine -> stbd gunwale).
		outer := func(st boatStation) [5][3]float64 {
			midY := st.keelY + 0.36*(st.gunY-st.keelY)
			return [5][3]float64{
				{-st.halfW, st.gunY, st.z},
				{-st.chineW, midY, st.z},
				{0, st.keelY, st.z},
				{st.chineW, midY, st.z},
				{st.halfW, st.gunY, st.z},
			}
		}
		inner := func(st boatStation) [5][3]float64 {
			midY := st.keelY + 0.36*(st.gunY-st.keelY) + wallT*0.7
			iw := max(st.halfW-wallT, 0.01*s)
			ic := max(st.chineW-wallT, 0.008*s)
			return [5][3]float64{
				{-iw, st.gunY, st.z},
				{-ic, midY, st.z},
				{0, st.keelY + wallT, st.z},
				{ic, midY, st.z},
				{iw, st.gunY, st.z},
			}
		}

		o0, o1 := outer(st0), outer(st1)
		in0, in1 := inner(st0), inner(st1)
		for k := range 4 {
			// Outer hull plank.
			e1 := VVecSub(o0[k+1], o0[k])
			e2 := VVecSub(o1[k+1], o0[k])
			nOut := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
			midP := PVecScale(PVecAdd(o0[k], o0[k+1]), 0.5)
			if scenescatter.CVecDot(nOut, [3]float64{midP[0], midP[1] - 1.2*s, 0}) < 0 {
				nOut = PVecScale(nOut, -1)
			}
			hull.AddTri(o0[k], o0[k+1], o1[k+1], nOut)
			hull.AddTri(o0[k], o1[k+1], o1[k], nOut)

			// Inner hull lining.
			nIn := PVecScale(nOut, -1)
			hull.AddTri(in0[k], in1[k+1], in0[k+1], nIn)
			hull.AddTri(in0[k], in1[k], in1[k+1], nIn)
		}

		// Gunwale top cap rails (accent) on both port and starboard.
		for _, idx := range []int{0, 4} {
			accent.AddQuad(o0[idx], in0[idx], in1[idx], o1[idx], [3]float64{0, 1, 0})
		}
	}

	// Solid flat transom at stern (-Z) and bow stem cap at (+Z).
	stStern := stations[0]
	hull.AddBox(-stStern.halfW, stStern.halfW, stStern.keelY+0.04*s, stStern.gunY, stStern.z-0.06*s, stStern.z+0.02*s)
	accent.AddBox(-stStern.halfW-0.02*s, stStern.halfW+0.02*s, stStern.gunY-0.06*s, stStern.gunY+0.03*s, stStern.z-0.07*s, stStern.z+0.03*s)

	// Full-length grounded keel timber resting flush on Y = 0.
	accent.AddBox(-0.045*s, 0.045*s, 0, 0.09*s, -2.28*s, 1.70*s)
	// Curved/angled bow stem post rising from keel to bow peak (+Z).
	accent.AddCylinderAxis([3]float64{0, 0.06 * s, 1.68 * s}, [3]float64{0, 0.94 * s, 2.40 * s}, 0.055*s, 0.042*s, 8, true, true)

	// Slatted bottom floorboards inside the hull.
	for _, fx := range []float64{-0.22 * s, 0, 0.22 * s} {
		accent.AddBox(fx-0.075*s, fx+0.075*s, 0.14*s, 0.18*s, -1.95*s, 1.15*s)
	}

	// 3 transverse bench thwarts (stern, midship, bow).
	accent.AddBox(-0.56*s, 0.56*s, 0.44*s, 0.50*s, -2.18*s, -1.78*s)
	accent.AddBox(-0.74*s, 0.74*s, 0.44*s, 0.50*s, -0.35*s, 0.05*s)
	accent.AddBox(-0.52*s, 0.52*s, 0.46*s, 0.52*s, 1.05*s, 1.48*s)

	// Metal oarlocks on gunwales + bow mooring ring + transom rudder brackets.
	metal.AddMirroredCylinderAxis([3]float64{0.79 * s, 0.66 * s, -0.15 * s}, [3]float64{0.79 * s, 0.76 * s, -0.15 * s}, 0.018*s, 0.018*s, 8, true, true)
	metal.AddTorus([3]float64{0, 0.86 * s, 2.42 * s}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.055*s, 0.014*s, 12, 6)
	metal.AddBox(-0.04*s, 0.04*s, 0.14*s, 0.64*s, -2.35*s, -2.28*s)

	// Optional mast, boom, and billowed faceted sail.
	if hasMastSail {
		mastZ := 0.52 * s
		mastTopY := 3.15 * s
		// Mast stepped into keel.
		accent.AddCylinder(0, mastZ, 0.15*s, mastTopY, 0.048*s, 12)
		metal.AddCylinder(0, mastZ, 0.49*s, 0.56*s, 0.062*s, 12) // Mast partner collar.
		// Lower boom extending aft toward -Z.
		boomY := 1.02 * s
		accent.AddCylinderAxis([3]float64{0, boomY, mastZ}, [3]float64{0, boomY + 0.06*s, -1.78 * s}, 0.032*s, 0.026*s, 10, true, true)
		// Symmetric thin triangular mainsail panel along X = 0.
		sailHalfT := 0.014 * s
		sailMidZ := -0.45 * s
		pHead := [3]float64{0, mastTopY - 0.12*s, mastZ - 0.04*s}
		pTack := [3]float64{0, boomY + 0.04*s, mastZ - 0.04*s}
		pClew := [3]float64{0, boomY + 0.08*s, -1.72 * s}
		pMid := [3]float64{0, 0.5*(mastTopY+boomY) - 0.10*s, sailMidZ}
		for _, sx := range []float64{-1, 1} {
			off := [3]float64{sx * sailHalfT, 0, 0}
			n := [3]float64{sx, 0, 0}
			a, bPt, c, d := PVecAdd(pHead, off), PVecAdd(pTack, off), PVecAdd(pClew, off), PVecAdd(pMid, off)
			hull.AddTri(a, bPt, d, n)
			hull.AddTri(bPt, c, d, n)
			hull.AddTri(a, d, c, n)
		}
	}
}

// buildVehicleCart constructs a medieval wooden merchant cart with spoked wheels,
// axle, planked cargo bed, slatted side rails, pulling shafts, and front rest leg.
func buildVehicleCart(hull, accent, metal *VehicleMeshBuilder, s float64, rng *PropRNG) {
	spokes := 8
	if rng.Intn(2) == 1 {
		spokes = 10
	}
	hasCanopyHoops := rng.Intn(2) == 1

	wheelR := 0.56 * s
	wheelTrackX := 0.84 * s
	axleZ := -0.15 * s
	rimW := 0.095 * s
	rimT := 0.075 * s

	// Transverse wooden axle & iron linchpins.
	accent.AddBox(-wheelTrackX-0.12*s, wheelTrackX+0.12*s, wheelR-0.06*s, wheelR+0.06*s, axleZ-0.06*s, axleZ+0.06*s)
	metal.AddMirroredBox(wheelTrackX+0.08*s, wheelTrackX+0.12*s, wheelR-0.09*s, wheelR+0.09*s, axleZ-0.02*s, axleZ+0.02*s)

	// Two spoked wooden wheels with iron tires resting flush on Y = 0.
	const rimSegs = 20
	tireOuterR := wheelR
	tireInnerR := wheelR - 0.018*s
	woodOuterR := tireInnerR
	woodInnerR := wheelR - rimT
	for _, sx := range []float64{-1, 1} {
		cx := sx * wheelTrackX
		// Wooden hub + iron hub bands.
		accent.AddCylinderAxis([3]float64{cx - 0.09*s, wheelR, axleZ}, [3]float64{cx + 0.09*s, wheelR, axleZ}, 0.11*s, 0.11*s, 12, true, true)
		metal.AddCylinderAxis([3]float64{cx - 0.095*s, wheelR, axleZ}, [3]float64{cx - 0.065*s, wheelR, axleZ}, 0.116*s, 0.116*s, 12, true, true)
		metal.AddCylinderAxis([3]float64{cx + 0.065*s, wheelR, axleZ}, [3]float64{cx + 0.095*s, wheelR, axleZ}, 0.116*s, 0.116*s, 12, true, true)

		// Radial wooden spokes.
		for ki := range spokes {
			ang := 2.0 * math.Pi * float64(ki) / float64(spokes)
			p0 := [3]float64{cx, wheelR + 0.09*s*math.Sin(ang), axleZ + 0.09*s*math.Cos(ang)}
			p1 := [3]float64{cx, wheelR + (woodInnerR+0.02*s)*math.Sin(ang), axleZ + (woodInnerR+0.02*s)*math.Cos(ang)}
			accent.AddCylinderAxis(p0, p1, 0.026*s, 0.022*s, 8, false, false)
		}

		// Segmented wooden felloe rim + iron outer tire band (flat-bottomed regular polygon).
		for ri := range rimSegs {
			am := 2.0 * math.Pi * float64(ri) / float64(rimSegs)
			radDir := [3]float64{0, math.Sin(am), math.Cos(am)}
			tanDir := [3]float64{0, math.Cos(am), -math.Sin(am)}

			woodMidR := 0.5 * (woodInnerR + woodOuterR)
			segLen := 2.0 * woodOuterR * math.Tan(math.Pi/float64(rimSegs))
			hull.AddOrientedBox(
				[3]float64{cx, wheelR + woodMidR*math.Sin(am), axleZ + woodMidR*math.Cos(am)},
				[3]float64{1, 0, 0}, radDir, tanDir, rimW, woodOuterR-woodInnerR, segLen,
			)
			tireMidR := 0.5 * (tireInnerR + tireOuterR)
			tireSegLen := 2.0 * tireOuterR * math.Tan(math.Pi/float64(rimSegs))
			metal.AddOrientedBox(
				[3]float64{cx, wheelR + tireMidR*math.Sin(am), axleZ + tireMidR*math.Cos(am)},
				[3]float64{1, 0, 0}, radDir, tanDir, rimW+0.008*s, tireOuterR-tireInnerR, tireSegLen,
			)
		}
	}

	// Chassis longitudinal stringers & bolster above axle.
	bedY := wheelR + 0.14*s
	bedZ0 := -1.45 * s
	bedZ1 := 0.95 * s
	bedHalfW := 0.66 * s
	accent.AddMirroredBox(0.46*s, 0.56*s, wheelR+0.05*s, bedY, bedZ0, bedZ1)
	metal.AddMirroredBox(0.45*s, 0.57*s, wheelR-0.07*s, wheelR+0.09*s, axleZ-0.08*s, axleZ+0.08*s)

	// Planked cargo bed deck.
	const bedPlanks = 6
	plankW := (2 * bedHalfW) / float64(bedPlanks)
	for pi := range bedPlanks {
		x0 := -bedHalfW + float64(pi)*plankW + 0.006*s
		x1 := -bedHalfW + float64(pi+1)*plankW - 0.006*s
		hull.AddBox(x0, x1, bedY, bedY+0.055*s, bedZ0, bedZ1)
	}

	// Slatted side rails (vertical stanchions + 3 horizontal rails + top cap).
	railTopY := bedY + 0.66*s
	for _, pz := range []float64{-1.40 * s, -0.82 * s, -0.24 * s, 0.34 * s, 0.90 * s} {
		accent.AddMirroredBox(bedHalfW-0.06*s, bedHalfW, bedY+0.04*s, railTopY, pz-0.035*s, pz+0.035*s)
	}
	for _, ry := range []float64{bedY + 0.18*s, bedY + 0.38*s, bedY + 0.58*s} {
		hull.AddMirroredBox(bedHalfW-0.04*s, bedHalfW+0.025*s, ry-0.05*s, ry+0.05*s, bedZ0, bedZ1)
	}
	accent.AddMirroredBox(bedHalfW-0.07*s, bedHalfW+0.04*s, railTopY, railTopY+0.05*s, bedZ0-0.02*s, bedZ1+0.02*s)

	// Front bulkhead & rear tailgate with iron strap hinges.
	hull.AddBox(-bedHalfW, bedHalfW, bedY+0.05*s, railTopY, bedZ1-0.055*s, bedZ1)
	hull.AddBox(-bedHalfW, bedHalfW, bedY+0.05*s, railTopY-0.08*s, bedZ0, bedZ0+0.055*s)
	metal.AddMirroredBox(bedHalfW-0.08*s, bedHalfW+0.03*s, bedY+0.12*s, railTopY-0.06*s, bedZ0-0.01*s, bedZ0+0.06*s)
	metal.AddMirroredBox(bedHalfW-0.08*s, bedHalfW+0.03*s, bedY+0.12*s, railTopY-0.06*s, bedZ1-0.06*s, bedZ1+0.01*s)

	// Twin forward pulling shafts extending to +Z with front crossbar & iron hitch rings.
	accent.AddMirroredCylinderAxis(
		[3]float64{0.51 * s, bedY - 0.04*s, bedZ1 - 0.10*s},
		[3]float64{0.46 * s, bedY + 0.04*s, 2.28 * s},
		0.044*s, 0.032*s, 8, true, true,
	)
	accent.AddCylinderAxis([3]float64{-0.49 * s, bedY - 0.01*s, 1.38 * s}, [3]float64{0.49 * s, bedY - 0.01*s, 1.38 * s}, 0.032*s, 0.032*s, 8, true, true)
	metal.AddMirroredCylinderAxis([3]float64{0.46 * s, bedY + 0.04*s, 2.22 * s}, [3]float64{0.46 * s, bedY + 0.04*s, 2.32 * s}, 0.038*s, 0.038*s, 8, true, true)

	// Symmetric front rest legs descending to Y = 0 so the parked cart stands level.
	accent.AddMirroredBox(0.47*s, 0.55*s, 0, bedY-0.02*s, 0.80*s, 0.88*s)

	// Optional arched wooden canopy hoops (seed variant).
	if hasCanopyHoops {
		for _, hz := range []float64{-1.36 * s, -0.24 * s, 0.86 * s} {
			const hoopSegs = 12
			archR := bedHalfW
			for hi := range hoopSegs {
				a0 := math.Pi * float64(hi) / float64(hoopSegs)
				a1 := math.Pi * float64(hi+1) / float64(hoopSegs)
				p0 := [3]float64{archR * math.Cos(a0), railTopY + 0.58*s*math.Sin(a0), hz}
				p1 := [3]float64{archR * math.Cos(a1), railTopY + 0.58*s*math.Sin(a1), hz}
				accent.AddCylinderAxis(p0, p1, 0.022*s, 0.022*s, 6, true, true)
			}
		}
	}
}

// buildVehicleDrone constructs a sleek quad-rotor security drone with a faceted
// central chassis, 4 angled arms, shrouded rotor guards, landing skids, and a
// glowing forward-facing optical sensor eye.
func buildVehicleDrone(hull, accent, metal, glass, emissive *VehicleMeshBuilder, s float64, rng *PropRNG) {
	armReach := rng.RangeF(0.50, 0.58) * s
	bodyY := 0.28 * s

	// Twin grounded landing skids resting flush on Y = 0.
	metal.AddMirroredBox(0.228*s, 0.272*s, 0, 0.044*s, -0.34*s, 0.36*s)
	// Angled skid struts connecting skids to ventral chassis.
	for _, sz := range []float64{-0.20 * s, 0.20 * s} {
		metal.AddMirroredCylinderAxis([3]float64{0.25 * s, 0.025 * s, sz}, [3]float64{0.18 * s, bodyY, sz}, 0.018*s, 0.018*s, 8, true, true)
	}

	// Faceted central armored chassis (lofted along Z).
	chassisRing := func(z, halfW, botY, midY, topY float64) [][3]float64 {
		return [][3]float64{
			{0, topY, z},
			{halfW * 0.78, topY - 0.03*s, z},
			{halfW, midY, z},
			{halfW * 0.72, botY, z},
			{-halfW * 0.72, botY, z},
			{-halfW, midY, z},
			{-halfW * 0.78, topY - 0.03*s, z},
		}
	}
	hull.AddLoftClosed([][][3]float64{
		chassisRing(-0.46*s, 0.16*s, bodyY+0.04*s, bodyY+0.12*s, bodyY+0.20*s),
		chassisRing(-0.22*s, 0.28*s, bodyY, bodyY+0.13*s, bodyY+0.26*s),
		chassisRing(0.24*s, 0.28*s, bodyY, bodyY+0.13*s, bodyY+0.26*s),
		chassisRing(0.46*s, 0.18*s, bodyY+0.03*s, bodyY+0.12*s, bodyY+0.21*s),
	}, true, true)

	// Dorsal accent carapace & status beacon.
	accent.AddBox(-0.14*s, 0.14*s, bodyY+0.24*s, bodyY+0.30*s, -0.26*s, 0.18*s)
	emissive.AddBox(-0.04*s, 0.04*s, bodyY+0.29*s, bodyY+0.32*s, -0.22*s, -0.10*s)

	// Forward-facing (+Z) optical security sensor eye pod: metal bezel + glowing emissive iris + glass lens dome.
	eyeY := bodyY + 0.11*s
	metal.AddCylinderAxis([3]float64{0, eyeY, 0.40 * s}, [3]float64{0, eyeY, 0.54 * s}, 0.105*s, 0.095*s, 16, true, true)
	emissive.AddCylinderAxis([3]float64{0, eyeY, 0.51 * s}, [3]float64{0, eyeY, 0.555 * s}, 0.068*s, 0.058*s, 16, true, true)
	glass.AddUVSphere([3]float64{0, eyeY, 0.535 * s}, 0.082*s, 0.082*s, 0.045*s, 8, 16)

	// 4 angled arms (symmetric across X = 0), motor pods, propellers, and protective rotor guards.
	armAngles := []struct {
		sx, sz float64
	}{
		{1, 1},
		{1, -1},
		{-1, 1},
		{-1, -1},
	}
	guardR := 0.21 * s
	for _, a := range armAngles {
		pStart := [3]float64{a.sx * 0.20 * s, bodyY + 0.12*s, a.sz * 0.18 * s}
		pEnd := [3]float64{a.sx * armReach, bodyY + 0.19*s, a.sz * (armReach * 0.94)}
		// Diagonal arm strut + accent sleeve.
		metal.AddCylinderAxis(pStart, pEnd, 0.032*s, 0.024*s, 8, true, true)
		pMid0 := PVecAdd(pStart, PVecScale(VVecSub(pEnd, pStart), 0.25))
		pMid1 := PVecAdd(pStart, PVecScale(VVecSub(pEnd, pStart), 0.65))
		accent.AddCylinderAxis(pMid0, pMid1, 0.036*s, 0.031*s, 8, true, true)

		// Brushless motor housing.
		motorBot := pEnd[1] - 0.045*s
		motorTop := pEnd[1] + 0.065*s
		metal.AddCylinder(pEnd[0], pEnd[2], motorBot, motorTop, 0.045*s, 12)
		accent.AddCylinder(pEnd[0], pEnd[2], motorTop, motorTop+0.022*s, 0.022*s, 10)

		// Twin propeller blades (symmetric X-mirroring across left/right rotors).
		propY := motorTop + 0.008*s
		bladeDir := scenescatter.CVecNormalize([3]float64{a.sx * 0.7, 0, a.sz * 0.7})
		bladePerp := scenescatter.CVecNormalize(scenescatter.SVecCross([3]float64{0, 1, 0}, bladeDir))
		accent.AddOrientedBox([3]float64{pEnd[0], propY, pEnd[2]}, bladeDir, [3]float64{0, 1, 0}, bladePerp, guardR*1.65, 0.008*s, 0.028*s)

		// Circular protective rotor guard shroud (torus).
		hull.AddTorus(
			[3]float64{pEnd[0], pEnd[1] + 0.04*s, pEnd[2]},
			[3]float64{1, 0, 0},
			[3]float64{0, 0, 1},
			[3]float64{0, 1, 0},
			guardR, 0.018*s, 20, 6,
		)
		// 3 radial guard support struts connecting motor hub to shroud.
		for si := range 3 {
			ang := 2.0 * math.Pi * float64(si) / 3.0
			if a.sx < 0 {
				ang = math.Pi - ang
			}
			rimPt := [3]float64{
				pEnd[0] + guardR*math.Cos(ang),
				pEnd[1] + 0.03*s,
				pEnd[2] + guardR*math.Sin(ang),
			}
			metal.AddCylinderAxis([3]float64{pEnd[0], pEnd[1] + 0.01*s, pEnd[2]}, rimPt, 0.010*s, 0.010*s, 6, false, false)
		}
	}
}
