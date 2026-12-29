package authormeshglobe

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mgerDefaultStyle     = "spur"
	mgerDefaultTeeth     = 16
	mgerDefaultRadius    = 0.5
	mgerDefaultThickness = 0.14
	mgerDefaultBore      = 0.2
	mgerDefaultSpokes    = 5
	mgerDefaultSkew      = 20.0
	mgerDefaultGearColor = "#b8924a"
	mgerDefaultHubColor  = "#464c56"

	mgerMinTeeth  = 6
	mgerMaxTeeth  = 64
	mgerMinBore   = 0.05
	mgerMaxBore   = 0.5
	mgerMinSpokes = 3
	mgerMaxSpokes = 8
	mgerMinSkew   = -45.0
	mgerMaxSkew   = 45.0

	mgerGearMetallic  = 0.85
	mgerGearRoughness = 0.32
	mgerHubMetallic   = 0.80
	mgerHubRoughness  = 0.38
)

// MeshGearOptions configures BuildMeshGear and WriteMeshGearGLB.
type MeshGearOptions struct {
	Style     string
	Teeth     int
	Radius    float64
	Thickness float64
	Bore      float64
	Spokes    int
	Skew      float64
	GearColor string
	HubColor  string
}

// DefaultMeshGearOptions returns the default procedural mechanical gear options.
func DefaultMeshGearOptions() MeshGearOptions {
	return MeshGearOptions{
		Style:     mgerDefaultStyle,
		Teeth:     mgerDefaultTeeth,
		Radius:    mgerDefaultRadius,
		Thickness: mgerDefaultThickness,
		Bore:      mgerDefaultBore,
		Spokes:    mgerDefaultSpokes,
		Skew:      mgerDefaultSkew,
		GearColor: mgerDefaultGearColor,
		HubColor:  mgerDefaultHubColor,
	}
}

// MeshGearReport summarizes a BuildMeshGear or WriteMeshGearGLB run.
type MeshGearReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Teeth     int        `json:"teeth"`
	Radius    float64    `json:"radius"`
	Thickness float64    `json:"thickness"`
	Bore      float64    `json:"bore"`
	Spokes    int        `json:"spokes"`
	Skew      float64    `json:"skew"`
	Parts     int        `json:"parts"`
	Materials int        `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgerNormalizedOpts struct {
	style     string
	teeth     int
	radius    float64
	thickness float64
	bore      float64
	spokes    int
	skew      float64
	gearColor [3]float64
	hubColor  [3]float64
}

func mgerNormalizeOptions(opts MeshGearOptions) (mgerNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mgerDefaultStyle
	}
	switch style {
	case "spur", "spoked", "helical", "bevel", "sprocket":
	default:
		return mgerNormalizedOpts{}, fmt.Errorf("gen mesh gear: style must be spur, spoked, helical, bevel, or sprocket, got %q", opts.Style)
	}

	if opts.Teeth < mgerMinTeeth || opts.Teeth > mgerMaxTeeth {
		return mgerNormalizedOpts{}, fmt.Errorf("gen mesh gear: teeth must be in [%d, %d], got %d", mgerMinTeeth, mgerMaxTeeth, opts.Teeth)
	}
	if !mgerIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mgerNormalizedOpts{}, fmt.Errorf("gen mesh gear: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mgerIsFinite(opts.Thickness) || opts.Thickness <= 0 {
		return mgerNormalizedOpts{}, fmt.Errorf("gen mesh gear: thickness must be finite and > 0, got %v", opts.Thickness)
	}
	if !mgerIsFinite(opts.Bore) || opts.Bore < mgerMinBore || opts.Bore > mgerMaxBore {
		return mgerNormalizedOpts{}, fmt.Errorf("gen mesh gear: bore must be in [%g, %g], got %v", mgerMinBore, mgerMaxBore, opts.Bore)
	}
	if opts.Spokes < mgerMinSpokes || opts.Spokes > mgerMaxSpokes {
		return mgerNormalizedOpts{}, fmt.Errorf("gen mesh gear: spokes must be in [%d, %d], got %d", mgerMinSpokes, mgerMaxSpokes, opts.Spokes)
	}
	if !mgerIsFinite(opts.Skew) || opts.Skew < mgerMinSkew || opts.Skew > mgerMaxSkew {
		return mgerNormalizedOpts{}, fmt.Errorf("gen mesh gear: skew must be in [%g, %g], got %v", mgerMinSkew, mgerMaxSkew, opts.Skew)
	}

	gearHex := strings.TrimSpace(opts.GearColor)
	if gearHex == "" {
		gearHex = mgerDefaultGearColor
	}
	gearColor, err := mgerParseHexRGBLinear(gearHex)
	if err != nil {
		return mgerNormalizedOpts{}, diag.Usagef("-gear-color: %v", err)
	}

	hubHex := strings.TrimSpace(opts.HubColor)
	if hubHex == "" {
		hubHex = mgerDefaultHubColor
	}
	hubColor, err := mgerParseHexRGBLinear(hubHex)
	if err != nil {
		return mgerNormalizedOpts{}, diag.Usagef("-hub-color: %v", err)
	}

	return mgerNormalizedOpts{
		style:     style,
		teeth:     opts.Teeth,
		radius:    opts.Radius,
		thickness: opts.Thickness,
		bore:      opts.Bore,
		spokes:    opts.Spokes,
		skew:      opts.Skew,
		gearColor: gearColor,
		hubColor:  hubColor,
	}, nil
}

// mgerVec3 is a float64 3D vector for intermediate geometry construction.
type mgerVec3 struct {
	x, y, z float64
}

// mgerPolarPt is a 2D polar coordinate on a gear cross-section.
type mgerPolarPt struct {
	theta float64
	r     float64
}

// mgerMeshBuilder accumulates vertices and triangles for one material part.
type mgerMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mgerMeshBuilder) AddTri(p0, p1, p2 mgerVec3, uv0, uv1, uv2 [2]float64) {
	ux, uy, uz := p1.x-p0.x, p1.y-p0.y, p1.z-p0.z
	vx, vy, vz := p2.x-p0.x, p2.y-p0.y, p2.z-p0.z
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l <= 1e-12 {
		return
	}
	n := math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
	base := uint32(len(b.positions))
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
	)
	b.normals = append(b.normals, n, n, n)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mgerMeshBuilder) AddQuad(p0, p1, p2, p3 mgerVec3, uv0, uv1, uv2, uv3 [2]float64) {
	// Average normal of the two diagonals for planar or mildly warped quads.
	dx1, dy1, dz1 := p2.x-p0.x, p2.y-p0.y, p2.z-p0.z
	dx2, dy2, dz2 := p3.x-p1.x, p3.y-p1.y, p3.z-p1.z
	nx := dy1*dz2 - dz1*dy2
	ny := dz1*dx2 - dx1*dz2
	nz := dx1*dy2 - dy1*dx2
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l <= 1e-12 {
		b.AddTri(p0, p1, p2, uv0, uv1, uv2)
		b.AddTri(p0, p2, p3, uv0, uv2, uv3)
		return
	}
	n := math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
	base := uint32(len(b.positions))
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
		math3d.Vec3{X: float32(p3.x), Y: float32(p3.y), Z: float32(p3.z)},
	)
	b.normals = append(b.normals, n, n, n, n)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mgerMeshBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	})
}

func mgerPlanarUV(x, y, rScale float64) [2]float64 {
	if rScale <= 1e-9 {
		return [2]float64{0.5, 0.5}
	}
	return [2]float64{
		0.5 + x/(2.0*rScale),
		0.5 + y/(2.0*rScale),
	}
}

// mgerInvoluteProfile generates the closed 2D polar tooth profile for spur, spoked, helical, and bevel gears.
func mgerInvoluteProfile(teeth int, rRoot, rPitch, rTip float64) []mgerPolarPt {
	const ptsPerTooth = 7
	out := make([]mgerPolarPt, 0, teeth*ptsPerTooth)
	pitch := 2.0 * math.Pi / float64(teeth)
	for i := 0; i < teeth; i++ {
		base := float64(i) * pitch
		out = append(out,
			mgerPolarPt{theta: base + 0.00*pitch, r: rRoot},
			mgerPolarPt{theta: base + 0.16*pitch, r: rRoot},
			mgerPolarPt{theta: base + 0.25*pitch, r: rPitch},
			mgerPolarPt{theta: base + 0.35*pitch, r: rTip},
			mgerPolarPt{theta: base + 0.55*pitch, r: rTip},
			mgerPolarPt{theta: base + 0.65*pitch, r: rPitch},
			mgerPolarPt{theta: base + 0.74*pitch, r: rRoot},
		)
	}
	return out
}

// mgerSprocketProfile generates a chain-drive sprocket profile with concave circular roller gullets
// and narrow, slightly pointed teeth.
func mgerSprocketProfile(teeth int, rRoot, rPitch, rTip float64) []mgerPolarPt {
	const ptsPerTooth = 8
	out := make([]mgerPolarPt, 0, teeth*ptsPerTooth)
	pitch := 2.0 * math.Pi / float64(teeth)
	rGulletMid := rRoot + (rPitch-rRoot)*0.22
	rShoulder := rPitch + (rTip-rPitch)*0.45
	for i := 0; i < teeth; i++ {
		base := float64(i) * pitch
		// Concave roller gullet arc across [0.00..0.44] of pitch, narrow tooth across [0.50..0.88].
		out = append(out,
			mgerPolarPt{theta: base + 0.00*pitch, r: rGulletMid},
			mgerPolarPt{theta: base + 0.12*pitch, r: rRoot},
			mgerPolarPt{theta: base + 0.24*pitch, r: rRoot},
			mgerPolarPt{theta: base + 0.36*pitch, r: rGulletMid},
			mgerPolarPt{theta: base + 0.48*pitch, r: rShoulder},
			mgerPolarPt{theta: base + 0.60*pitch, r: rTip},
			mgerPolarPt{theta: base + 0.68*pitch, r: rTip},
			mgerPolarPt{theta: base + 0.80*pitch, r: rShoulder},
		)
	}
	return out
}

type mgerSliceSpec struct {
	z        float64
	rScale   float64
	rInset   float64
	twistRad float64
	vCoord   float64
}

// mgerAddToothedRim builds a watertight toothed rim extruded through slices along Z,
// bounded internally by a circular inner bore of radius rRimInner*rScale at each slice.
func mgerAddToothedRim(b *mgerMeshBuilder, profile []mgerPolarPt, slices []mgerSliceSpec, rRimInner, uvScale float64) {
	n := len(profile)
	m := len(slices)
	if n < 3 || m < 2 {
		return
	}

	outerRings := make([][]mgerVec3, m)
	innerRings := make([][]mgerVec3, m)
	for s, sl := range slices {
		oRing := make([]mgerVec3, n)
		iRing := make([]mgerVec3, n)
		rIn := rRimInner * sl.rScale
		for i, pt := range profile {
			ang := pt.theta + sl.twistRad
			c, sn := math.Cos(ang), math.Sin(ang)
			rOut := pt.r*sl.rScale - sl.rInset
			if rOut < rIn+1e-4 {
				rOut = rIn + 1e-4
			}
			oRing[i] = mgerVec3{x: rOut * c, y: rOut * sn, z: sl.z}
			iRing[i] = mgerVec3{x: rIn * c, y: rIn * sn, z: sl.z}
		}
		outerRings[s] = oRing
		innerRings[s] = iRing
	}

	// Outer toothed wall strips across consecutive Z slices (outward radial normal).
	for s := 0; s < m-1; s++ {
		rA := outerRings[s]
		rB := outerRings[s+1]
		vA := slices[s].vCoord
		vB := slices[s+1].vCoord
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			u0 := float64(i) / float64(n)
			u1 := float64(i+1) / float64(n)
			b.AddQuad(rA[i], rA[j], rB[j], rB[i], [2]float64{u0, vA}, [2]float64{u1, vA}, [2]float64{u1, vB}, [2]float64{u0, vB})
		}
	}

	// Inner rim cylindrical wall connecting backmost inner ring to frontmost inner ring (inward normal toward Z axis).
	inBack := innerRings[0]
	inFront := innerRings[m-1]
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)
		b.AddQuad(inBack[i], inFront[i], inFront[j], inBack[j], [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}

	// Back face cap (-Z normal) at slice 0.
	oBack := outerRings[0]
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		b.AddQuad(
			inBack[i], inBack[j], oBack[j], oBack[i],
			mgerPlanarUV(inBack[i].x, inBack[i].y, uvScale),
			mgerPlanarUV(inBack[j].x, inBack[j].y, uvScale),
			mgerPlanarUV(oBack[j].x, oBack[j].y, uvScale),
			mgerPlanarUV(oBack[i].x, oBack[i].y, uvScale),
		)
	}

	// Front face cap (+Z normal) at slice m-1.
	oFront := outerRings[m-1]
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		b.AddQuad(
			inFront[i], oFront[i], oFront[j], inFront[j],
			mgerPlanarUV(inFront[i].x, inFront[i].y, uvScale),
			mgerPlanarUV(oFront[i].x, oFront[i].y, uvScale),
			mgerPlanarUV(oFront[j].x, oFront[j].y, uvScale),
			mgerPlanarUV(inFront[j].x, inFront[j].y, uvScale),
		)
	}
}

// mgerAddAnnularTube builds a closed hollow cylinder (or frustum) between zBack and zFront
// with optional front/back outer edge chamfers.
func mgerAddAnnularTube(b *mgerMeshBuilder, rInBack, rOutBack, rInFront, rOutFront, zBack, zFront, chamfer float64, segs int, uvScale float64) {
	if segs < 3 {
		segs = 3
	}
	if chamfer < 0 {
		chamfer = 0
	}
	maxChamf := math.Min((zFront-zBack)*0.22, math.Min(rOutBack-rInBack, rOutFront-rInFront)*0.25)
	if chamfer > maxChamf {
		chamfer = maxChamf
	}

	type ringLevel struct {
		z    float64
		rOut float64
		v    float64
	}
	var levels []ringLevel
	if chamfer > 1e-6 {
		levels = []ringLevel{
			{z: zBack, rOut: rOutBack - chamfer, v: 0.0},
			{z: zBack + chamfer, rOut: rOutBack, v: 0.12},
			{z: zFront - chamfer, rOut: rOutFront, v: 0.88},
			{z: zFront, rOut: rOutFront - chamfer, v: 1.0},
		}
	} else {
		levels = []ringLevel{
			{z: zBack, rOut: rOutBack, v: 0.0},
			{z: zFront, rOut: rOutFront, v: 1.0},
		}
	}

	outerRings := make([][]mgerVec3, len(levels))
	for l, lv := range levels {
		ring := make([]mgerVec3, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ring[i] = mgerVec3{x: lv.rOut * math.Cos(ang), y: lv.rOut * math.Sin(ang), z: lv.z}
		}
		outerRings[l] = ring
	}

	inBack := make([]mgerVec3, segs)
	inFront := make([]mgerVec3, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		c, s := math.Cos(ang), math.Sin(ang)
		inBack[i] = mgerVec3{x: rInBack * c, y: rInBack * s, z: zBack}
		inFront[i] = mgerVec3{x: rInFront * c, y: rInFront * s, z: zFront}
	}

	// Outer wall (outward normal).
	for l := 0; l < len(levels)-1; l++ {
		rA, rB := outerRings[l], outerRings[l+1]
		vA, vB := levels[l].v, levels[l+1].v
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			b.AddQuad(rA[i], rA[j], rB[j], rB[i], [2]float64{u0, vA}, [2]float64{u1, vA}, [2]float64{u1, vB}, [2]float64{u0, vB})
		}
	}

	// Inner bore wall (inward radial normal).
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		b.AddQuad(inBack[i], inFront[i], inFront[j], inBack[j], [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}

	// Back cap (-Z normal).
	oBack := outerRings[0]
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		b.AddQuad(
			inBack[i], inBack[j], oBack[j], oBack[i],
			mgerPlanarUV(inBack[i].x, inBack[i].y, uvScale),
			mgerPlanarUV(inBack[j].x, inBack[j].y, uvScale),
			mgerPlanarUV(oBack[j].x, oBack[j].y, uvScale),
			mgerPlanarUV(oBack[i].x, oBack[i].y, uvScale),
		)
	}

	// Front cap (+Z normal).
	oFront := outerRings[len(levels)-1]
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		b.AddQuad(
			inFront[i], oFront[i], oFront[j], inFront[j],
			mgerPlanarUV(inFront[i].x, inFront[i].y, uvScale),
			mgerPlanarUV(oFront[i].x, oFront[i].y, uvScale),
			mgerPlanarUV(oFront[j].x, oFront[j].y, uvScale),
			mgerPlanarUV(inFront[j].x, inFront[j].y, uvScale),
		)
	}
}

// mgerAddRadialSpoke adds a closed tapered radial spoke prism spanning [rStart, rEnd]
// along angle theta, centered on Z=0 with thickness 2*halfZ.
func mgerAddRadialSpoke(b *mgerMeshBuilder, theta, rStart, rEnd, halfWStart, halfWEnd, halfZ, uvScale float64) {
	c, s := math.Cos(theta), math.Sin(theta)
	// Perpendicular CCW tangent unit vector (-sin, cos).
	tx, ty := -s, c

	pt := func(r, w, z float64) mgerVec3 {
		return mgerVec3{
			x: r*c + w*tx,
			y: r*s + w*ty,
			z: z,
		}
	}

	// 8 corners of the tapered spoke prism.
	// Inner end (rStart): right (-w), left (+w), back (-z), front (+z).
	irb := pt(rStart, -halfWStart, -halfZ)
	ilb := pt(rStart, +halfWStart, -halfZ)
	irf := pt(rStart, -halfWStart, +halfZ)
	ilf := pt(rStart, +halfWStart, +halfZ)

	orb := pt(rEnd, -halfWEnd, -halfZ)
	olb := pt(rEnd, +halfWEnd, -halfZ)
	orf := pt(rEnd, -halfWEnd, +halfZ)
	olf := pt(rEnd, +halfWEnd, +halfZ)

	// Front face (+Z): irf -> orf -> olf -> ilf
	b.AddQuad(irf, orf, olf, ilf,
		mgerPlanarUV(irf.x, irf.y, uvScale), mgerPlanarUV(orf.x, orf.y, uvScale),
		mgerPlanarUV(olf.x, olf.y, uvScale), mgerPlanarUV(ilf.x, ilf.y, uvScale))
	// Back face (-Z): irb -> ilb -> olb -> orb
	b.AddQuad(irb, ilb, olb, orb,
		mgerPlanarUV(irb.x, irb.y, uvScale), mgerPlanarUV(ilb.x, ilb.y, uvScale),
		mgerPlanarUV(olb.x, olb.y, uvScale), mgerPlanarUV(orb.x, orb.y, uvScale))
	// Right side (-tangent): irb -> orb -> orf -> irf
	b.AddQuad(irb, orb, orf, irf, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	// Left side (+tangent): ilb -> ilf -> olf -> olb
	b.AddQuad(ilb, ilf, olf, olb, [2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
	// Inner cap (-radial): irb -> irf -> ilf -> ilb
	b.AddQuad(irb, irf, ilf, ilb, [2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
	// Outer cap (+radial): orb -> olb -> olf -> orf
	b.AddQuad(orb, olb, olf, orf, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
}

// mgerAddHexBolt adds a closed hexagonal bolt head protruding from zBase to zTop (may be +Z or -Z).
func mgerAddHexBolt(b *mgerMeshBuilder, cx, cy, zBase, zTop, rBolt float64) {
	const sides = 6
	zLow, zHigh := zBase, zTop
	if zLow > zHigh {
		zLow, zHigh = zHigh, zLow
	}
	bot := make([]mgerVec3, sides)
	top := make([]mgerVec3, sides)
	for i := 0; i < sides; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(sides)
		x := cx + rBolt*math.Cos(ang)
		y := cy + rBolt*math.Sin(ang)
		bot[i] = mgerVec3{x: x, y: y, z: zLow}
		top[i] = mgerVec3{x: x, y: y, z: zHigh}
	}
	// Side faces (outward radial).
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		b.AddQuad(bot[i], bot[j], top[j], top[i], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
	}
	// Top (+Z) and bottom (-Z) fan caps.
	cTop := mgerVec3{x: cx, y: cy, z: zHigh}
	cBot := mgerVec3{x: cx, y: cy, z: zLow}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		b.AddTri(cTop, top[i], top[j], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		b.AddTri(cBot, bot[j], bot[i], [2]float64{0.5, 0.5}, [2]float64{0.5, 1}, [2]float64{1, 0.5})
	}
}

// BuildMeshGear constructs a deterministic procedural mechanical gear scene model according to opts.
func BuildMeshGear(opts MeshGearOptions) (*scenemodel.Built, MeshGearReport, error) {
	cfg, err := mgerNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGearReport{}, err
	}

	rPitch := cfg.radius
	module := 2.0 * rPitch / float64(cfg.teeth)
	addendum := math.Min(0.90*module, 0.16*rPitch)
	dedendum := math.Min(1.15*module, 0.20*rPitch)
	rTip := rPitch + addendum
	rRoot := rPitch - dedendum
	rBore := cfg.bore * rPitch

	halfT := cfg.thickness * 0.5
	uvScale := rTip
	hubSegs := max(24, cfg.teeth*2)
	if hubSegs > 72 {
		hubSegs = 72
	}

	var gearBuilder mgerMeshBuilder
	var hubBuilder mgerMeshBuilder

	switch cfg.style {
	case "spur":
		rHubOuter := rBore + (rRoot-rBore)*0.28
		rRimInner := rRoot - (rRoot-rBore)*0.22
		chamf := math.Min(cfg.thickness*0.09, math.Min(addendum*0.35, (rRoot-rRimInner)*0.30))
		profile := mgerInvoluteProfile(cfg.teeth, rRoot, rPitch, rTip)
		slices := []mgerSliceSpec{
			{z: -halfT, rScale: 1.0, rInset: chamf * 0.7, twistRad: 0, vCoord: 0.0},
			{z: -halfT + chamf, rScale: 1.0, rInset: 0, twistRad: 0, vCoord: 0.12},
			{z: +halfT - chamf, rScale: 1.0, rInset: 0, twistRad: 0, vCoord: 0.88},
			{z: +halfT, rScale: 1.0, rInset: chamf * 0.7, twistRad: 0, vCoord: 1.0},
		}
		mgerAddToothedRim(&gearBuilder, profile, slices, rRimInner, uvScale)
		// Machined recessed solid web connecting hub collar to outer toothed rim.
		webHalfT := halfT * 0.68
		mgerAddAnnularTube(&gearBuilder, rHubOuter*0.97, rRimInner*1.02, rHubOuter*0.97, rRimInner*1.02, -webHalfT, webHalfT, 0, hubSegs, uvScale)
		// Raised central axle hub boss with bore hole.
		hubHalfT := halfT * 1.24
		mgerAddAnnularTube(&hubBuilder, rBore, rHubOuter, rBore, rHubOuter, -hubHalfT, hubHalfT, chamf*0.8, hubSegs, uvScale)

	case "spoked":
		rHubOuter := rBore + (rRoot-rBore)*0.28
		rRimInner := rRoot - (rRoot-rBore)*0.22
		chamf := math.Min(cfg.thickness*0.09, math.Min(addendum*0.35, (rRoot-rRimInner)*0.30))
		profile := mgerInvoluteProfile(cfg.teeth, rRoot, rPitch, rTip)
		slices := []mgerSliceSpec{
			{z: -halfT, rScale: 1.0, rInset: chamf * 0.7, twistRad: 0, vCoord: 0.0},
			{z: -halfT + chamf, rScale: 1.0, rInset: 0, twistRad: 0, vCoord: 0.12},
			{z: +halfT - chamf, rScale: 1.0, rInset: 0, twistRad: 0, vCoord: 0.88},
			{z: +halfT, rScale: 1.0, rInset: chamf * 0.7, twistRad: 0, vCoord: 1.0},
		}
		mgerAddToothedRim(&gearBuilder, profile, slices, rRimInner, uvScale)

		// Radial spokes with hollow cut-out windows between them.
		spokeHalfZ := halfT * 0.62
		maxHalfW := math.Pi * rHubOuter / float64(cfg.spokes) * 0.42
		halfWStart := math.Min(maxHalfW, (rRimInner-rHubOuter)*0.24)
		halfWEnd := halfWStart * 0.72
		rSpokeStart := rHubOuter * 0.94
		rSpokeEnd := rRimInner * 1.03
		for i := 0; i < cfg.spokes; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(cfg.spokes)
			mgerAddRadialSpoke(&gearBuilder, ang, rSpokeStart, rSpokeEnd, halfWStart, halfWEnd, spokeHalfZ, uvScale)
		}

		// Raised central axle hub boss with bore hole.
		hubHalfT := halfT * 1.24
		mgerAddAnnularTube(&hubBuilder, rBore, rHubOuter, rBore, rHubOuter, -hubHalfT, hubHalfT, chamf*0.8, hubSegs, uvScale)

	case "helical":
		rHubOuter := rBore + (rRoot-rBore)*0.28
		rRimInner := rRoot - (rRoot-rBore)*0.22
		chamf := math.Min(cfg.thickness*0.08, math.Min(addendum*0.32, (rRoot-rRimInner)*0.28))
		profile := mgerInvoluteProfile(cfg.teeth, rRoot, rPitch, rTip)

		skewRad := cfg.skew * math.Pi / 180.0
		totalTwist := (cfg.thickness * math.Tan(skewRad)) / rPitch
		const axialSteps = 8
		slices := make([]mgerSliceSpec, 0, axialSteps+3)
		zSpan := cfg.thickness - 2.0*chamf
		// Back chamfer slice.
		slices = append(slices, mgerSliceSpec{
			z:        -halfT,
			rScale:   1.0,
			rInset:   chamf * 0.65,
			twistRad: -0.5 * totalTwist,
			vCoord:   0.0,
		})
		for s := 0; s <= axialSteps; s++ {
			t := float64(s) / float64(axialSteps)
			z := (-halfT + chamf) + t*zSpan
			twist := (z / cfg.thickness) * totalTwist
			slices = append(slices, mgerSliceSpec{
				z:        z,
				rScale:   1.0,
				rInset:   0,
				twistRad: twist,
				vCoord:   0.08 + 0.84*t,
			})
		}
		// Front chamfer slice.
		slices = append(slices, mgerSliceSpec{
			z:        +halfT,
			rScale:   1.0,
			rInset:   chamf * 0.65,
			twistRad: +0.5 * totalTwist,
			vCoord:   1.0,
		})

		mgerAddToothedRim(&gearBuilder, profile, slices, rRimInner, uvScale)
		// Machined recessed web.
		webHalfT := halfT * 0.72
		mgerAddAnnularTube(&gearBuilder, rHubOuter*0.97, rRimInner*1.02, rHubOuter*0.97, rRimInner*1.02, -webHalfT, webHalfT, 0, hubSegs, uvScale)
		// Raised central axle hub boss.
		hubHalfT := halfT * 1.24
		mgerAddAnnularTube(&hubBuilder, rBore, rHubOuter, rBore, rHubOuter, -hubHalfT, hubHalfT, chamf*0.8, hubSegs, uvScale)

	case "bevel":
		const frontScale = 0.68
		rFrontRoot := rRoot * frontScale
		rHubOuter := rBore + (rFrontRoot-rBore)*0.42
		rRimInnerBack := rRoot - (rRoot-rHubOuter)*0.28
		chamf := math.Min(cfg.thickness*0.08, math.Min(addendum*0.30, (rRoot-rRimInnerBack)*0.25))
		profile := mgerInvoluteProfile(cfg.teeth, rRoot, rPitch, rTip)

		const axialSteps = 4
		slices := make([]mgerSliceSpec, 0, axialSteps+3)
		zSpan := cfg.thickness - 2.0*chamf
		scaleAtZ := func(z float64) float64 {
			t := (z + halfT) / cfg.thickness
			return 1.0 + (frontScale-1.0)*t
		}
		slices = append(slices, mgerSliceSpec{
			z:      -halfT,
			rScale: 1.0,
			rInset: chamf * 0.6,
			vCoord: 0.0,
		})
		for s := 0; s <= axialSteps; s++ {
			t := float64(s) / float64(axialSteps)
			z := (-halfT + chamf) + t*zSpan
			slices = append(slices, mgerSliceSpec{
				z:      z,
				rScale: scaleAtZ(z),
				rInset: 0,
				vCoord: 0.1 + 0.8*t,
			})
		}
		slices = append(slices, mgerSliceSpec{
			z:      +halfT,
			rScale: frontScale,
			rInset: chamf * 0.6,
			vCoord: 1.0,
		})
		mgerAddToothedRim(&gearBuilder, profile, slices, rRimInnerBack, uvScale)

		// Conical inner web bridging the tapered rim down to the hub collar.
		rRimInnerFront := rRimInnerBack * frontScale
		mgerAddAnnularTube(&gearBuilder, rHubOuter*0.97, rRimInnerBack*1.02, rHubOuter*0.97, rRimInnerFront*1.02, -halfT*0.82, halfT*0.82, 0, hubSegs, uvScale)

		// Central mounting hub collar extending symmetrically around Z=0.
		hubHalfT := halfT * 1.28
		mgerAddAnnularTube(&hubBuilder, rBore, rHubOuter, rBore, rHubOuter, -hubHalfT, hubHalfT, chamf*0.8, hubSegs, uvScale)

	case "sprocket":
		rHubOuter := rBore + (rRoot-rBore)*0.36
		rRimInner := rRoot - (rRoot-rBore)*0.22
		plateHalfT := halfT * 0.78
		chamf := math.Min(plateHalfT*0.24, math.Min(addendum*0.40, (rRoot-rRimInner)*0.30))
		profile := mgerSprocketProfile(cfg.teeth, rRoot, rPitch, rTip)
		slices := []mgerSliceSpec{
			{z: -plateHalfT, rScale: 1.0, rInset: chamf * 0.75, vCoord: 0.0},
			{z: -plateHalfT + chamf, rScale: 1.0, rInset: 0, vCoord: 0.16},
			{z: +plateHalfT - chamf, rScale: 1.0, rInset: 0, vCoord: 0.84},
			{z: +plateHalfT, rScale: 1.0, rInset: chamf * 0.75, vCoord: 1.0},
		}
		mgerAddToothedRim(&gearBuilder, profile, slices, rRimInner, uvScale)

		// Radial spokes leaving recessed lightening cutouts around the hub flange.
		spokeHalfZ := plateHalfT * 0.76
		maxHalfW := math.Pi * rHubOuter / float64(cfg.spokes) * 0.42
		halfWStart := math.Min(maxHalfW, (rRimInner-rHubOuter)*0.28)
		halfWEnd := halfWStart * 0.75
		for i := 0; i < cfg.spokes; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(cfg.spokes)
			mgerAddRadialSpoke(&gearBuilder, ang, rHubOuter*0.94, rRimInner*1.03, halfWStart, halfWEnd, spokeHalfZ, uvScale)
		}

		// Bolted hub flange with contrasting hex bolt heads on front and back faces.
		hubHalfT := halfT * 1.18
		mgerAddAnnularTube(&hubBuilder, rBore, rHubOuter, rBore, rHubOuter, -hubHalfT, hubHalfT, chamf*0.7, hubSegs, uvScale)

		boltRingR := 0.5 * (rBore + rHubOuter)
		boltRadius := math.Min((rHubOuter-rBore)*0.26, math.Pi*boltRingR/float64(cfg.spokes)*0.38)
		boltHeight := halfT * 0.22
		if boltRadius > 1e-4 {
			for i := 0; i < cfg.spokes; i++ {
				ang := 2.0*math.Pi*float64(i)/float64(cfg.spokes) + math.Pi/float64(cfg.spokes)
				bx := boltRingR * math.Cos(ang)
				by := boltRingR * math.Sin(ang)
				mgerAddHexBolt(&hubBuilder, bx, by, hubHalfT*0.98, hubHalfT+boltHeight, boltRadius)
				mgerAddHexBolt(&hubBuilder, bx, by, -hubHalfT*0.98, -hubHalfT-boltHeight, boltRadius)
			}
		}
	}

	gearMat := scenemodel.Material{
		Name: "gear_body",
		BaseColor: math3d.Vec4{
			X: float32(cfg.gearColor[0]),
			Y: float32(cfg.gearColor[1]),
			Z: float32(cfg.gearColor[2]),
			W: 1.0,
		},
		Metallic:  mgerGearMetallic,
		Roughness: mgerGearRoughness,
	}
	hubMat := scenemodel.Material{
		Name: "gear_hub",
		BaseColor: math3d.Vec4{
			X: float32(cfg.hubColor[0]),
			Y: float32(cfg.hubColor[1]),
			Z: float32(cfg.hubColor[2]),
			W: 1.0,
		},
		Metallic:  mgerHubMetallic,
		Roughness: mgerHubRoughness,
	}

	parts := []scenemodel.Part{
		{
			Mesh:       gearBuilder.ToMesh(),
			MeshID:     0,
			MaterialID: 0,
			Material:   gearMat,
		},
		{
			Mesh:       hubBuilder.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   hubMat,
		},
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gear")
	if err := root.AddChild(node); err != nil {
		return nil, MeshGearReport{}, fmt.Errorf("gen mesh gear: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gear": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gear",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: 2,
	}

	totalVerts := len(gearBuilder.positions) + len(hubBuilder.positions)
	totalTris := (len(gearBuilder.indices) + len(hubBuilder.indices)) / 3
	bMin, bMax := mgerComputeBounds(gearBuilder.positions, hubBuilder.positions)

	rep := MeshGearReport{
		Style:     cfg.style,
		Teeth:     cfg.teeth,
		Radius:    cfg.radius,
		Thickness: cfg.thickness,
		Bore:      cfg.bore,
		Spokes:    cfg.spokes,
		Skew:      cfg.skew,
		Parts:     len(parts),
		Materials: 2,
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: mgerCleanVec3(bMin),
		BoundsMax: mgerCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshGearGLB generates a mechanical gear GLB and writes it atomically to outPath.
func WriteMeshGearGLB(outPath string, opts MeshGearOptions) (MeshGearReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGearReport{}, errors.New("gen mesh gear: output path is required")
	}

	built, rep, err := BuildMeshGear(opts)
	if err != nil {
		return MeshGearReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGearReport{}, fmt.Errorf("gen mesh gear: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGearReport{}, fmt.Errorf("gen mesh gear: mkdir: %w", err)
	}
	if err := mgerWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGearReport{}, fmt.Errorf("gen mesh gear: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mgerComputeBounds(slices ...[]math3d.Vec3) ([3]float64, [3]float64) {
	first := true
	var bMin, bMax [3]float64
	for _, pos := range slices {
		for _, p := range pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if first {
				bMin = [3]float64{x, y, z}
				bMax = bMin
				first = false
				continue
			}
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}
	return bMin, bMax
}

func mgerCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgerCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgerCleanZero(v[0]), mgerCleanZero(v[1]), mgerCleanZero(v[2])}
}

func mgerIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgerParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mgerSRGBToLinear(float64(r) / 255.0),
		mgerSRGBToLinear(float64(g) / 255.0),
		mgerSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mgerSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mgerWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgear-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
