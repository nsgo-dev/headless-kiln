package authormeshbook

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mstrLayoutStraight = "straight"
	mstrLayoutLTurn    = "l-turn"
	mstrLayoutUTurn    = "u-turn"
	mstrLayoutSpiral   = "spiral"

	mstrMinSteps = 2
	mstrMaxSteps = 128

	mstrDefaultSteps     = 12
	mstrDefaultWidth     = 1.5
	mstrDefaultHeight    = 3.0
	mstrDefaultDepth     = 0.3
	mstrDefaultSpiralDeg = 360.0
	mstrDefaultColor     = "#9a948c"
	mstrDefaultRailColor = "#3a3e44"

	mstrRailHeight   = 0.9
	mstrRailInset    = 0.04
	mstrPostHalf     = 0.025
	mstrBeamHalf     = 0.028
	mstrColumnSegs   = 24
	mstrMaxArcSegRad = math.Pi / 12.0 // 15 degrees per spiral step arc segment
	mstrEps          = 1e-12
)

// MeshStairsOptions configures BuildMeshStairs and WriteMeshStairsGLB
// (procedural modular game-level staircase generator).
type MeshStairsOptions struct {
	// Layout selects the staircase layout: "straight", "l-turn", "u-turn", or "spiral"
	// (default "straight").
	Layout string
	// Steps is the number of risers in [2, 128] (default 12).
	Steps int
	// Width is the stair tread width in metres (> 0, default 1.5).
	Width float64
	// Height is the total vertical rise in metres (> 0, default 3.0).
	Height float64
	// Depth is the per-step tread run in metres (> 0, default 0.3).
	// For spiral stairs, outer radius = Width + innerRadius.
	Depth float64
	// Solid extrudes the underside down to Y=0 when true; when false, emits
	// floating treads of thickness min(0.08, stepRise*0.6) (default true).
	Solid bool
	// Railings adds left and right handrails with vertical support posts in a
	// distinct "railing" material when true (default false).
	Railings bool
	// SpiralDeg is the total sweep angle in degrees around +Y for spiral stairs
	// (non-zero, default 360).
	SpiralDeg float64
	// Color is the sRGB #RRGGBB hex base color of the stairs material
	// (default "#9a948c").
	Color string
	// RailColor is the sRGB #RRGGBB hex base color of the railing material
	// (default "#3a3e44").
	RailColor string
}

// DefaultMeshStairsOptions returns the default modular staircase options.
func DefaultMeshStairsOptions() MeshStairsOptions {
	return MeshStairsOptions{
		Layout:    mstrLayoutStraight,
		Steps:     mstrDefaultSteps,
		Width:     mstrDefaultWidth,
		Height:    mstrDefaultHeight,
		Depth:     mstrDefaultDepth,
		Solid:     true,
		Railings:  false,
		SpiralDeg: mstrDefaultSpiralDeg,
		Color:     mstrDefaultColor,
		RailColor: mstrDefaultRailColor,
	}
}

// MeshStairsReport summarizes a BuildMeshStairs or WriteMeshStairsGLB run.
type MeshStairsReport struct {
	Output    string     `json:"output,omitempty"`
	Layout    string     `json:"layout"`
	Steps     int        `json:"steps"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	StepRise  float64    `json:"stepRise"`
	StepRun   float64    `json:"stepRun"`
	Solid     bool       `json:"solid"`
	Railings  bool       `json:"railings"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mstrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mstrCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mstrCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mstrParseHexColor(raw, field string) (string, math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return "", math3d.Vec4{}, fmt.Errorf("gen mesh stairs: %s %q must be #RRGGBB", field, raw)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, fmt.Errorf("gen mesh stairs: invalid hex %s %q: %w", field, raw, err)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, fmt.Errorf("gen mesh stairs: invalid hex %s %q: %w", field, raw, err)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, fmt.Errorf("gen mesh stairs: invalid hex %s %q: %w", field, raw, err)
	}
	lin := SRGBToLinearRGB([3]float64{
		float64(rv) / 255.0,
		float64(gv) / 255.0,
		float64(bv) / 255.0,
	})
	return "#" + strings.ToLower(s[1:]), math3d.Vec4{
		X: float32(lin[0]),
		Y: float32(lin[1]),
		Z: float32(lin[2]),
		W: 1.0,
	}, nil
}

func mstrNormalizeOptions(o *MeshStairsOptions) (stairColor, railColor math3d.Vec4, err error) {
	o.Layout = strings.ToLower(strings.TrimSpace(o.Layout))
	switch o.Layout {
	case mstrLayoutStraight, mstrLayoutLTurn, mstrLayoutUTurn, mstrLayoutSpiral:
	default:
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh stairs: unknown layout %q (want straight, l-turn, u-turn, or spiral)", o.Layout)
	}
	if o.Steps < mstrMinSteps || o.Steps > mstrMaxSteps {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh stairs: steps must be in [%d, %d], got %d", mstrMinSteps, mstrMaxSteps, o.Steps)
	}
	if !mstrIsFinite(o.Width) || o.Width <= 0 {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh stairs: width must be finite and > 0, got %v", o.Width)
	}
	if !mstrIsFinite(o.Height) || o.Height <= 0 {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh stairs: height must be finite and > 0, got %v", o.Height)
	}
	if !mstrIsFinite(o.Depth) || o.Depth <= 0 {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh stairs: depth must be finite and > 0, got %v", o.Depth)
	}
	if !mstrIsFinite(o.SpiralDeg) {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh stairs: spiral-deg must be finite, got %v", o.SpiralDeg)
	}
	if o.Layout == mstrLayoutSpiral && math.Abs(o.SpiralDeg) < 1e-6 {
		return math3d.Vec4{}, math3d.Vec4{}, fmt.Errorf("gen mesh stairs: spiral-deg must be non-zero for spiral layout, got %v", o.SpiralDeg)
	}
	if strings.TrimSpace(o.Color) == "" {
		o.Color = mstrDefaultColor
	}
	if strings.TrimSpace(o.RailColor) == "" {
		o.RailColor = mstrDefaultRailColor
	}
	o.Color, stairColor, err = mstrParseHexColor(o.Color, "base-color")
	if err != nil {
		return math3d.Vec4{}, math3d.Vec4{}, err
	}
	o.RailColor, railColor, err = mstrParseHexColor(o.RailColor, "rail-color")
	if err != nil {
		return math3d.Vec4{}, math3d.Vec4{}, err
	}
	return stairColor, railColor, nil
}

type mstrVec3 struct {
	x, y, z float64
}

func mstrSub(a, b mstrVec3) mstrVec3 {
	return mstrVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mstrAdd(a, b mstrVec3) mstrVec3 {
	return mstrVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mstrScale(a mstrVec3, s float64) mstrVec3 {
	return mstrVec3{a.x * s, a.y * s, a.z * s}
}

func mstrCross(a, b mstrVec3) mstrVec3 {
	return mstrVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mstrNorm(v mstrVec3) (mstrVec3, bool) {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < mstrEps || !mstrIsFinite(l) {
		return mstrVec3{}, false
	}
	return mstrVec3{v.x / l, v.y / l, v.z / l}, true
}

// mstrBoxUV projects world-space box UVs at 1 world unit = 1 UV tile.
func mstrBoxUV(p, n mstrVec3) math3d.Vec2 {
	ax, ay, az := math.Abs(n.x), math.Abs(n.y), math.Abs(n.z)
	var u, v float64
	switch {
	case ay >= ax && ay >= az:
		u, v = p.x, p.z
	case ax >= az:
		u, v = p.z, p.y
	default:
		u, v = p.x, p.y
	}
	return math3d.Vec2{
		X: mstrCleanZero32(float32(u)),
		Y: mstrCleanZero32(float32(v)),
	}
}

type mstrMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mstrMeshBuilder) AddTri(p0, p1, p2 mstrVec3) {
	n, ok := mstrNorm(mstrCross(mstrSub(p1, p0), mstrSub(p2, p0)))
	if !ok {
		return
	}
	base := uint32(len(b.positions))
	nf := math3d.Vec3{
		X: mstrCleanZero32(float32(n.x)),
		Y: mstrCleanZero32(float32(n.y)),
		Z: mstrCleanZero32(float32(n.z)),
	}
	pts := [3]mstrVec3{p0, p1, p2}
	for _, p := range pts {
		b.positions = append(b.positions, math3d.Vec3{
			X: mstrCleanZero32(float32(p.x)),
			Y: mstrCleanZero32(float32(p.y)),
			Z: mstrCleanZero32(float32(p.z)),
		})
		b.normals = append(b.normals, nf)
		b.uvs = append(b.uvs, mstrBoxUV(p, n))
	}
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *mstrMeshBuilder) AddQuad(p0, p1, p2, p3 mstrVec3) {
	n, ok := mstrNorm(mstrCross(mstrSub(p1, p0), mstrSub(p2, p0)))
	if !ok {
		n, ok = mstrNorm(mstrCross(mstrSub(p2, p0), mstrSub(p3, p0)))
		if !ok {
			return
		}
	}
	base := uint32(len(b.positions))
	nf := math3d.Vec3{
		X: mstrCleanZero32(float32(n.x)),
		Y: mstrCleanZero32(float32(n.y)),
		Z: mstrCleanZero32(float32(n.z)),
	}
	pts := [4]mstrVec3{p0, p1, p2, p3}
	for _, p := range pts {
		b.positions = append(b.positions, math3d.Vec3{
			X: mstrCleanZero32(float32(p.x)),
			Y: mstrCleanZero32(float32(p.y)),
			Z: mstrCleanZero32(float32(p.z)),
		})
		b.normals = append(b.normals, nf)
		b.uvs = append(b.uvs, mstrBoxUV(p, n))
	}
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mstrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < mstrEps || y1-y0 < mstrEps || z1-z0 < mstrEps {
		return
	}
	// +Z front
	b.AddQuad(mstrVec3{x0, y0, z1}, mstrVec3{x1, y0, z1}, mstrVec3{x1, y1, z1}, mstrVec3{x0, y1, z1})
	// -Z back
	b.AddQuad(mstrVec3{x1, y0, z0}, mstrVec3{x0, y0, z0}, mstrVec3{x0, y1, z0}, mstrVec3{x1, y1, z0})
	// +X right
	b.AddQuad(mstrVec3{x1, y0, z1}, mstrVec3{x1, y0, z0}, mstrVec3{x1, y1, z0}, mstrVec3{x1, y1, z1})
	// -X left
	b.AddQuad(mstrVec3{x0, y0, z0}, mstrVec3{x0, y0, z1}, mstrVec3{x0, y1, z1}, mstrVec3{x0, y1, z0})
	// +Y top
	b.AddQuad(mstrVec3{x0, y1, z1}, mstrVec3{x1, y1, z1}, mstrVec3{x1, y1, z0}, mstrVec3{x0, y1, z0})
	// -Y bottom
	b.AddQuad(mstrVec3{x0, y0, z0}, mstrVec3{x1, y0, z0}, mstrVec3{x1, y0, z1}, mstrVec3{x0, y0, z1})
}

// addOrientedBeam emits a closed rectangular prism along segment a -> b.
func (b *mstrMeshBuilder) AddOrientedBeam(a, c mstrVec3, halfW, halfH float64) {
	dir, ok := mstrNorm(mstrSub(c, a))
	if !ok {
		return
	}
	upRef := mstrVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.99 {
		upRef = mstrVec3{1, 0, 0}
	}
	right, ok := mstrNorm(mstrCross(upRef, dir))
	if !ok {
		return
	}
	up, ok := mstrNorm(mstrCross(dir, right))
	if !ok {
		return
	}

	rw := mstrScale(right, halfW)
	uh := mstrScale(up, halfH)

	a0 := mstrSub(mstrSub(a, rw), uh)
	a1 := mstrSub(mstrAdd(a, rw), uh)
	a2 := mstrAdd(mstrAdd(a, rw), uh)
	a3 := mstrAdd(mstrSub(a, rw), uh)

	b0 := mstrSub(mstrSub(c, rw), uh)
	b1 := mstrSub(mstrAdd(c, rw), uh)
	b2 := mstrAdd(mstrAdd(c, rw), uh)
	b3 := mstrAdd(mstrSub(c, rw), uh)

	// Start cap (-dir) and end cap (+dir)
	b.AddQuad(a1, a0, a3, a2)
	b.AddQuad(b0, b1, b2, b3)
	// Top (+up) and bottom (-up)
	b.AddQuad(b3, b2, a2, a3)
	b.AddQuad(a0, a1, b1, b0)
	// Right (+right) and left (-right)
	b.AddQuad(b1, a1, a2, b2)
	b.AddQuad(a0, b0, b3, a3)
}

func (b *mstrMeshBuilder) AddCylinderY(cx, cz, y0, y1, radius float64, segs int) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if radius < mstrEps || y1-y0 < mstrEps || segs < 3 {
		return
	}
	cBot := mstrVec3{cx, y0, cz}
	cTop := mstrVec3{cx, y1, cz}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		x0, z0 := cx+radius*math.Cos(a0), cz+radius*math.Sin(a0)
		x1, z1 := cx+radius*math.Cos(a1), cz+radius*math.Sin(a1)
		p0b := mstrVec3{x0, y0, z0}
		p1b := mstrVec3{x1, y0, z1}
		p0t := mstrVec3{x0, y1, z0}
		p1t := mstrVec3{x1, y1, z1}
		// Outward side quad
		b.AddQuad(p1b, p0b, p0t, p1t)
		// Top cap (+Y) and bottom cap (-Y)
		b.AddTri(cTop, p1t, p0t)
		b.AddTri(cBot, p0b, p1b)
	}
}

// addSectorPrismY emits a watertight annular sector prism around (cx, cz).
func (b *mstrMeshBuilder) addSectorPrismY(cx, cz, y0, y1, rInner, rOuter, a0, a1 float64) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if a0 > a1 {
		a0, a1 = a1, a0
	}
	span := a1 - a0
	if span < mstrEps || rOuter-rInner < mstrEps || y1-y0 < mstrEps {
		return
	}
	segs := max(1, int(math.Ceil(span/mstrMaxArcSegRad)))
	for s := range segs {
		t0 := a0 + span*float64(s)/float64(segs)
		t1 := a0 + span*float64(s+1)/float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		i0b := mstrVec3{cx + rInner*c0, y0, cz + rInner*s0}
		o0b := mstrVec3{cx + rOuter*c0, y0, cz + rOuter*s0}
		o1b := mstrVec3{cx + rOuter*c1, y0, cz + rOuter*s1}
		i1b := mstrVec3{cx + rInner*c1, y0, cz + rInner*s1}

		i0t := mstrVec3{cx + rInner*c0, y1, cz + rInner*s0}
		o0t := mstrVec3{cx + rOuter*c0, y1, cz + rOuter*s0}
		o1t := mstrVec3{cx + rOuter*c1, y1, cz + rOuter*s1}
		i1t := mstrVec3{cx + rInner*c1, y1, cz + rInner*s1}

		// Outer arc (+radial) and inner arc (-radial)
		b.AddQuad(o1b, o0b, o0t, o1t)
		b.AddQuad(i0b, i1b, i1t, i0t)
		// Top (+Y) and bottom (-Y)
		b.AddQuad(i0t, i1t, o1t, o0t)
		b.AddQuad(i0b, o0b, o1b, i1b)
		// Radial end caps only on the first and last arc segment
		if s == 0 {
			b.AddQuad(o0b, i0b, i0t, o0t)
		}
		if s == segs-1 {
			b.AddQuad(i1b, o1b, o1t, i1t)
		}
	}
}

func (b *mstrMeshBuilder) addPost(x, yBase, z, height float64) {
	b.AddBox(x-mstrPostHalf, yBase, z-mstrPostHalf, x+mstrPostHalf, yBase+height, z+mstrPostHalf)
}

func (b *mstrMeshBuilder) Mesh() render3d.Mesh {
	return render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	}
}

// mstrAddFlightRailings adds posts and sloped handrails along a linear flight.
// Origin (ox, oy, oz) is the start of the flight at Y = oy (before the first riser);
// dir is the unit horizontal travel direction (dx, dz); side is the unit horizontal
// right vector (sx, sz) perpendicular to dir.
func mstrAddFlightRailings(rails *mstrMeshBuilder, steps int, width, stepRise, stepRun float64, ox, oy, oz, dx, dz, sx, sz float64) {
	inset := min(mstrRailInset, width*0.2)
	halfSpan := width*0.5 - inset
	postStride := max(1, steps/4)

	for _, sideSign := range []float64{-1.0, 1.0} {
		off := sideSign * halfSpan
		// Place vertical posts on the first step, evenly spaced intermediate steps, and the last step.
		for i := range steps {
			if i != 0 && i != steps-1 && i%postStride != 0 {
				continue
			}
			dist := (float64(i) + 0.5) * stepRun
			yStep := oy + float64(i+1)*stepRise
			px := ox + dx*dist + sx*off
			pz := oz + dz*dist + sz*off
			rails.addPost(px, yStep, pz, mstrRailHeight)
		}
		// Continuous sloped handrail from first post top to last post top.
		startDist := 0.5 * stepRun
		endDist := (float64(steps) - 0.5) * stepRun
		pStart := mstrVec3{
			x: ox + dx*startDist + sx*off,
			y: oy + stepRise + mstrRailHeight,
			z: oz + dz*startDist + sz*off,
		}
		pEnd := mstrVec3{
			x: ox + dx*endDist + sx*off,
			y: oy + float64(steps)*stepRise + mstrRailHeight,
			z: oz + dz*endDist + sz*off,
		}
		if steps == 1 {
			pStart = mstrVec3{
				x: ox + sx*off,
				y: oy + stepRise + mstrRailHeight,
				z: oz + sz*off,
			}
			pEnd = mstrVec3{
				x: ox + dx*stepRun + sx*off,
				y: oy + stepRise + mstrRailHeight,
				z: oz + dz*stepRun + sz*off,
			}
		}
		rails.AddOrientedBeam(pStart, pEnd, mstrBeamHalf, mstrBeamHalf)
	}
}

func mstrAddStraight(stairs, rails *mstrMeshBuilder, opts MeshStairsOptions, stepRise, treadThick float64) float64 {
	halfW := opts.Width * 0.5
	for i := range opts.Steps {
		yTop := float64(i+1) * stepRise
		yBot := 0.0
		if !opts.Solid {
			yBot = yTop - treadThick
		}
		z0 := float64(i) * opts.Depth
		z1 := float64(i+1) * opts.Depth
		stairs.AddBox(-halfW, yBot, z0, halfW, yTop, z1)
	}
	if opts.Railings {
		mstrAddFlightRailings(rails, opts.Steps, opts.Width, stepRise, opts.Depth,
			0, 0, 0,
			0, 1,
			1, 0)
	}
	return opts.Depth
}

func mstrAddLTurn(stairs, rails *mstrMeshBuilder, opts MeshStairsOptions, stepRise, treadThick float64) float64 {
	firstSteps := opts.Steps / 2
	secondSteps := opts.Steps - firstSteps
	halfW := opts.Width * 0.5

	// Flight 1: ascending along +Z, centered on X=0.
	for i := range firstSteps {
		yTop := float64(i+1) * stepRise
		yBot := 0.0
		if !opts.Solid {
			yBot = yTop - treadThick
		}
		z0 := float64(i) * opts.Depth
		z1 := float64(i+1) * opts.Depth
		stairs.AddBox(-halfW, yBot, z0, halfW, yTop, z1)
	}

	// Square mid-landing (Width x Width) at top of Flight 1.
	landY := float64(firstSteps) * stepRise
	landBot := 0.0
	if !opts.Solid {
		landBot = landY - treadThick
	}
	landZ0 := float64(firstSteps) * opts.Depth
	landZ1 := landZ0 + opts.Width
	stairs.AddBox(-halfW, landBot, landZ0, halfW, landY, landZ1)

	// Flight 2: turns 90 degrees toward +X from the right edge of the landing.
	for j := range secondSteps {
		yTop := float64(firstSteps+j+1) * stepRise
		yBot := 0.0
		if !opts.Solid {
			yBot = yTop - treadThick
		}
		x0 := halfW + float64(j)*opts.Depth
		x1 := halfW + float64(j+1)*opts.Depth
		stairs.AddBox(x0, yBot, landZ0, x1, yTop, landZ1)
	}

	if opts.Railings {
		mstrAddFlightRailings(rails, firstSteps, opts.Width, stepRise, opts.Depth,
			0, 0, 0,
			0, 1,
			1, 0)
		mstrAddFlightRailings(rails, secondSteps, opts.Width, stepRise, opts.Depth,
			halfW, landY, landZ0+halfW,
			1, 0,
			0, 1)

		// Outer corner landing guardrails along X = -halfW + inset and Z = landZ1 - inset.
		inset := min(mstrRailInset, opts.Width*0.2)
		lx := -halfW + inset
		lz := landZ1 - inset
		pCorner := mstrVec3{lx, landY + mstrRailHeight, lz}
		pStart1 := mstrVec3{lx, landY + mstrRailHeight, landZ0}
		pEnd2 := mstrVec3{halfW, landY + mstrRailHeight, lz}
		rails.addPost(lx, landY, lz, mstrRailHeight)
		rails.addPost(lx, landY, landZ0+inset, mstrRailHeight)
		rails.addPost(halfW-inset, landY, lz, mstrRailHeight)
		rails.AddOrientedBeam(pStart1, pCorner, mstrBeamHalf, mstrBeamHalf)
		rails.AddOrientedBeam(pCorner, pEnd2, mstrBeamHalf, mstrBeamHalf)
	}
	return opts.Depth
}

func mstrAddUTurn(stairs, rails *mstrMeshBuilder, opts MeshStairsOptions, stepRise, treadThick float64) float64 {
	firstSteps := opts.Steps / 2
	secondSteps := opts.Steps - firstSteps
	wellGap := max(0.1, opts.Width*0.15)
	halfGap := wellGap * 0.5

	// Flight 1 occupies X in [-Width - halfGap, -halfGap], ascending along +Z.
	f1x0 := -opts.Width - halfGap
	f1x1 := -halfGap
	for i := range firstSteps {
		yTop := float64(i+1) * stepRise
		yBot := 0.0
		if !opts.Solid {
			yBot = yTop - treadThick
		}
		z0 := float64(i) * opts.Depth
		z1 := float64(i+1) * opts.Depth
		stairs.AddBox(f1x0, yBot, z0, f1x1, yTop, z1)
	}

	// Wide mid-landing spanning both flights and the stairwell gap.
	landY := float64(firstSteps) * stepRise
	landBot := 0.0
	if !opts.Solid {
		landBot = landY - treadThick
	}
	landZ0 := float64(firstSteps) * opts.Depth
	landZ1 := landZ0 + opts.Width
	f2x0 := halfGap
	f2x1 := opts.Width + halfGap
	stairs.AddBox(f1x0, landBot, landZ0, f2x1, landY, landZ1)

	// Flight 2 occupies X in [halfGap, Width + halfGap], ascending back along -Z.
	for j := range secondSteps {
		yTop := float64(firstSteps+j+1) * stepRise
		yBot := 0.0
		if !opts.Solid {
			yBot = yTop - treadThick
		}
		z1 := landZ0 - float64(j)*opts.Depth
		z0 := landZ0 - float64(j+1)*opts.Depth
		stairs.AddBox(f2x0, yBot, z0, f2x1, yTop, z1)
	}

	if opts.Railings {
		f1CenterX := 0.5 * (f1x0 + f1x1)
		f2CenterX := 0.5 * (f2x0 + f2x1)
		mstrAddFlightRailings(rails, firstSteps, opts.Width, stepRise, opts.Depth,
			f1CenterX, 0, 0,
			0, 1,
			1, 0)
		mstrAddFlightRailings(rails, secondSteps, opts.Width, stepRise, opts.Depth,
			f2CenterX, landY, landZ0,
			0, -1,
			-1, 0)

		// Outer U-shaped perimeter guardrail around the wide mid-landing.
		inset := min(mstrRailInset, opts.Width*0.2)
		xL := f1x0 + inset
		xR := f2x1 - inset
		zBack := landZ1 - inset
		yRail := landY + mstrRailHeight

		rails.addPost(xL, landY, landZ0+inset, mstrRailHeight)
		rails.addPost(xL, landY, zBack, mstrRailHeight)
		rails.addPost(0, landY, zBack, mstrRailHeight)
		rails.addPost(xR, landY, zBack, mstrRailHeight)
		rails.addPost(xR, landY, landZ0+inset, mstrRailHeight)

		rails.AddOrientedBeam(mstrVec3{xL, yRail, landZ0}, mstrVec3{xL, yRail, zBack}, mstrBeamHalf, mstrBeamHalf)
		rails.AddOrientedBeam(mstrVec3{xL, yRail, zBack}, mstrVec3{xR, yRail, zBack}, mstrBeamHalf, mstrBeamHalf)
		rails.AddOrientedBeam(mstrVec3{xR, yRail, zBack}, mstrVec3{xR, yRail, landZ0}, mstrBeamHalf, mstrBeamHalf)
	}
	return opts.Depth
}

func mstrAddSpiral(stairs, rails *mstrMeshBuilder, opts MeshStairsOptions, stepRise, treadThick float64) float64 {
	innerRadius := max(0.12, opts.Width*0.18)
	outerRadius := opts.Width + innerRadius
	totalRad := opts.SpiralDeg * math.Pi / 180.0
	stepAngle := totalRad / float64(opts.Steps)

	// Central support column from Y=0 to Y=Height.
	stairs.AddCylinderY(0, 0, 0, opts.Height, innerRadius, mstrColumnSegs)

	for i := range opts.Steps {
		a0 := float64(i) * stepAngle
		a1 := float64(i+1) * stepAngle
		yTop := float64(i+1) * stepRise
		yBot := 0.0
		if !opts.Solid {
			yBot = yTop - treadThick
		}
		stairs.addSectorPrismY(0, 0, yBot, yTop, innerRadius, outerRadius, a0, a1)
	}

	if opts.Railings {
		rRail := outerRadius - min(mstrRailInset, opts.Width*0.2)
		postStride := max(1, opts.Steps/32)
		var prevTop mstrVec3
		for i := range opts.Steps {
			aMid := (float64(i) + 0.5) * stepAngle
			yTop := float64(i+1) * stepRise
			px := rRail * math.Cos(aMid)
			pz := rRail * math.Sin(aMid)
			if i == 0 || i == opts.Steps-1 || i%postStride == 0 {
				rails.addPost(px, yTop, pz, mstrRailHeight)
			}
			curTop := mstrVec3{px, yTop + mstrRailHeight, pz}
			if i > 0 {
				rails.AddOrientedBeam(prevTop, curTop, mstrBeamHalf, mstrBeamHalf)
			}
			prevTop = curTop
		}
	}

	// Effective tread run measured as arc length at mid-tread radius.
	return math.Abs(stepAngle) * (innerRadius + opts.Width*0.5)
}

// BuildMeshStairs generates a modular staircase scenemodel.Built and summary report.
func BuildMeshStairs(opts MeshStairsOptions) (*scenemodel.Built, MeshStairsReport, error) {
	stairColor, railColor, err := mstrNormalizeOptions(&opts)
	if err != nil {
		return nil, MeshStairsReport{}, err
	}

	stepRise := opts.Height / float64(opts.Steps)
	treadThick := min(0.08, stepRise*0.6)

	var stairs, rails mstrMeshBuilder
	var stepRun float64
	switch opts.Layout {
	case mstrLayoutStraight:
		stepRun = mstrAddStraight(&stairs, &rails, opts, stepRise, treadThick)
	case mstrLayoutLTurn:
		stepRun = mstrAddLTurn(&stairs, &rails, opts, stepRise, treadThick)
	case mstrLayoutUTurn:
		stepRun = mstrAddUTurn(&stairs, &rails, opts, stepRise, treadThick)
	case mstrLayoutSpiral:
		stepRun = mstrAddSpiral(&stairs, &rails, opts, stepRise, treadThick)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("stairs")
	root.AddChild(node)

	parts := []scenemodel.Part{
		{
			Mesh:       stairs.Mesh(),
			MeshID:     0,
			MaterialID: 0,
			Material: scenemodel.Material{
				Name:      "stairs",
				BaseColor: stairColor,
				Roughness: 0.8,
				Metallic:  0.0,
			},
		},
	}
	if opts.Railings && len(rails.indices) > 0 {
		parts = append(parts, scenemodel.Part{
			Mesh:       rails.Mesh(),
			MeshID:     1,
			MaterialID: 1,
			Material: scenemodel.Material{
				Name:      "railing",
				BaseColor: railColor,
				Roughness: 0.35,
				Metallic:  0.7,
			},
		})
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"stairs": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "stairs",
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	var bMin, bMax [3]float64
	hasBounds := false
	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasBounds {
				bMin, bMax = pt, pt
				hasBounds = true
				continue
			}
			for axis := range 3 {
				bMin[axis] = min(bMin[axis], pt[axis])
				bMax[axis] = max(bMax[axis], pt[axis])
			}
		}
	}
	for axis := range 3 {
		bMin[axis] = mstrCleanZero64(bMin[axis])
		bMax[axis] = mstrCleanZero64(bMax[axis])
	}

	rep := MeshStairsReport{
		Layout:    opts.Layout,
		Steps:     opts.Steps,
		Width:     mstrCleanZero64(opts.Width),
		Height:    mstrCleanZero64(opts.Height),
		StepRise:  mstrCleanZero64(stepRise),
		StepRun:   mstrCleanZero64(stepRun),
		Solid:     opts.Solid,
		Railings:  opts.Railings,
		Vertices:  totalVerts,
		Triangles: totalTris,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// WriteMeshStairsGLB generates a modular staircase and writes it atomically to outPath as a GLB file.
func WriteMeshStairsGLB(outPath string, opts MeshStairsOptions) (MeshStairsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshStairsReport{}, errors.New("gen mesh stairs: output path is required")
	}
	built, rep, err := BuildMeshStairs(opts)
	if err != nil {
		return MeshStairsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshStairsReport{}, fmt.Errorf("gen mesh stairs: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshStairsReport{}, fmt.Errorf("gen mesh stairs: mkdir: %w", err)
	}
	if err := mstrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshStairsReport{}, fmt.Errorf("gen mesh stairs: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mstrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshstairs-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
