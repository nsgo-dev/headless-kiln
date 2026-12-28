package authormeshglobe

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshGeneratorStyle identifies one of the 5 procedural power-generator archetypes.
type MeshGeneratorStyle string

const (
	MeshGeneratorDiesel      MeshGeneratorStyle = "diesel"
	MeshGeneratorPortable    MeshGeneratorStyle = "portable"
	MeshGeneratorTransformer MeshGeneratorStyle = "transformer"
	MeshGeneratorSteam       MeshGeneratorStyle = "steam"
	MeshGeneratorFusion      MeshGeneratorStyle = "fusion"

	mgnrDefaultStyle MeshGeneratorStyle = MeshGeneratorDiesel
	mgnrDefaultScale float64            = 1.0
	mgnrMinScale     float64            = 0.5
	mgnrMaxScale     float64            = 2.0
	mgnrNormalEps    float64            = 1e-12
)

// MeshGeneratorStyles returns all 5 supported power-generator styles in canonical order.
func MeshGeneratorStyles() []MeshGeneratorStyle {
	return []MeshGeneratorStyle{
		MeshGeneratorDiesel,
		MeshGeneratorPortable,
		MeshGeneratorTransformer,
		MeshGeneratorSteam,
		MeshGeneratorFusion,
	}
}

// MeshGeneratorStyleNames returns the canonical string names of all supported generator styles.
func MeshGeneratorStyleNames() []string {
	styles := MeshGeneratorStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// MeshGeneratorOptions configures BuildMeshGenerator and WriteMeshGeneratorGLB.
type MeshGeneratorOptions struct {
	// Style selects the generator archetype (default "diesel").
	Style MeshGeneratorStyle
	// Scale is the overall uniform scale multiplier in [0.5, 2.0] (0 uses default 1.0).
	Scale float64
	// Lit enables emissive illumination on status LEDs, floodlights, firebox, or fusion core (default true).
	Lit bool
	// BodyColor is an optional sRGB #RRGGBB override for the painted housing/engine/tank/armor material.
	BodyColor string
	// FrameColor is an optional sRGB #RRGGBB override for the structural frame/skid/muffler material.
	FrameColor string
	// GlowColor is an optional sRGB #RRGGBB override for the emissive indicator/worklight/core material.
	GlowColor string
}

// DefaultMeshGeneratorOptions returns the default procedural power-generator options.
func DefaultMeshGeneratorOptions() MeshGeneratorOptions {
	return MeshGeneratorOptions{
		Style: mgnrDefaultStyle,
		Scale: mgnrDefaultScale,
		Lit:   true,
	}
}

// MeshGeneratorReport summarizes a BuildMeshGenerator or WriteMeshGeneratorGLB run.
type MeshGeneratorReport struct {
	Output      string             `json:"output,omitempty"`
	Style       MeshGeneratorStyle `json:"style"`
	Scale       float64            `json:"scale"`
	Lit         bool               `json:"lit"`
	BodyColor   string             `json:"bodyColor"`
	FrameColor  string             `json:"frameColor"`
	GlowColor   string             `json:"glowColor"`
	Meshes      int                `json:"meshes"`
	Vertices    int                `json:"vertices"`
	Triangles   int                `json:"triangles"`
	Materials   []string           `json:"materials"`
	Bounds      scenecore4.Box     `json:"bounds"`
	HasUVs      bool               `json:"hasUVs"`
	HasTangents bool               `json:"hasTangents"`
}

type mgnrNormalizedOpts struct {
	style    MeshGeneratorStyle
	scale    float64
	lit      bool
	bodyHex  string
	frameHex string
	glowHex  string
	bodyLin  [3]float32
	frameLin [3]float32
	glowLin  [3]float32
}

func mgnrDefaultColors(style MeshGeneratorStyle) (bodyHex, frameHex, glowHex string) {
	switch style {
	case MeshGeneratorPortable:
		return "#c83228", "#23262b", "#44ee66"
	case MeshGeneratorTransformer:
		return "#5d6d68", "#2d3236", "#ffaa22"
	case MeshGeneratorSteam:
		return "#8a6632", "#2a2c30", "#ff6b1a"
	case MeshGeneratorFusion:
		return "#3a4858", "#1e232a", "#22e6ff"
	default: // diesel
		return "#c98b1e", "#2b2e33", "#ffd966"
	}
}

func mgnrParseHexColor(raw, fallback, label string) (string, [3]float32, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	hexStr := strings.TrimPrefix(s, "#")
	if len(hexStr) != 6 {
		return "", [3]float32{}, fmt.Errorf("gen mesh generator: %s %q must be #RRGGBB", label, raw)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return "", [3]float32{}, fmt.Errorf("gen mesh generator: invalid hex %s %q", label, raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	normHex := "#" + strings.ToLower(hexStr)
	return normHex, [3]float32{
		float32(authorcrowd.SrgbToLinear(r)),
		float32(authorcrowd.SrgbToLinear(g)),
		float32(authorcrowd.SrgbToLinear(b)),
	}, nil
}

func mgnrNormalizeOptions(opts MeshGeneratorOptions) (mgnrNormalizedOpts, error) {
	style := MeshGeneratorStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = mgnrDefaultStyle
	}
	switch style {
	case MeshGeneratorDiesel, MeshGeneratorPortable, MeshGeneratorTransformer, MeshGeneratorSteam, MeshGeneratorFusion:
	default:
		return mgnrNormalizedOpts{}, diag.Usagef("-style must be one of %s, got %q", strings.Join(MeshGeneratorStyleNames(), ", "), opts.Style)
	}

	sc := opts.Scale
	if math.IsNaN(sc) || math.IsInf(sc, 0) {
		return mgnrNormalizedOpts{}, fmt.Errorf("gen mesh generator: scale must be finite, got %v", opts.Scale)
	}
	if sc == 0 {
		sc = mgnrDefaultScale
	}
	if sc < mgnrMinScale || sc > mgnrMaxScale {
		return mgnrNormalizedOpts{}, fmt.Errorf("gen mesh generator: scale must be in [%g, %g], got %v", mgnrMinScale, mgnrMaxScale, opts.Scale)
	}

	defBody, defFrame, defGlow := mgnrDefaultColors(style)
	bodyHex, bodyLin, err := mgnrParseHexColor(opts.BodyColor, defBody, "body-color")
	if err != nil {
		return mgnrNormalizedOpts{}, err
	}
	frameHex, frameLin, err := mgnrParseHexColor(opts.FrameColor, defFrame, "frame-color")
	if err != nil {
		return mgnrNormalizedOpts{}, err
	}
	glowHex, glowLin, err := mgnrParseHexColor(opts.GlowColor, defGlow, "glow-color")
	if err != nil {
		return mgnrNormalizedOpts{}, err
	}

	return mgnrNormalizedOpts{
		style:    style,
		scale:    sc,
		lit:      opts.Lit,
		bodyHex:  bodyHex,
		frameHex: frameHex,
		glowHex:  glowHex,
		bodyLin:  bodyLin,
		frameLin: frameLin,
		glowLin:  glowLin,
	}, nil
}

// mgnrMeshBuilder accumulates indexed triangle geometry for one PBR material slot.
type mgnrMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mgnrBuilderSet struct {
	body   mgnrMeshBuilder
	frame  mgnrMeshBuilder
	detail mgnrMeshBuilder
	glow   mgnrMeshBuilder
}

func (bs *mgnrBuilderSet) AllBuilders() []*mgnrMeshBuilder {
	return []*mgnrMeshBuilder{&bs.body, &bs.frame, &bs.detail, &bs.glow}
}

func mgnrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mgnrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mgnrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mgnrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mgnrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgnrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mgnrVecNorm(a [3]float64) [3]float64 {
	l := mgnrVecLen(a)
	if l < mgnrNormalEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mgnrToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func mgnrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func (b *mgnrMeshBuilder) AddQuad(a, p1, c, d [3]float64) {
	n := mgnrVecNorm(mgnrVecCross(mgnrVecSub(p1, a), mgnrVecSub(c, a)))
	vn := mgnrToVec3(n)
	base := uint32(len(b.pos))
	b.pos = append(b.pos, mgnrToVec3(a), mgnrToVec3(p1), mgnrToVec3(c), mgnrToVec3(d))
	b.nrm = append(b.nrm, vn, vn, vn, vn)
	b.uv = append(b.uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *mgnrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	// +Z front
	b.AddQuad(p001, p101, p111, p011)
	// -Z back
	b.AddQuad(p100, p000, p010, p110)
	// +X right
	b.AddQuad(p101, p100, p110, p111)
	// -X left
	b.AddQuad(p000, p001, p011, p010)
	// +Y top
	b.AddQuad(p011, p111, p110, p010)
	// -Y bottom
	b.AddQuad(p000, p100, p101, p001)
}

// addRotatedBox adds a box centered at center with half-extents (hx, hy, hz) rotated by Euler (rx, ry, rz).
func (b *mgnrMeshBuilder) AddRotatedBox(center [3]float64, hx, hy, hz, rx, ry, rz float64) {
	pt := func(sx, sy, sz float64) [3]float64 {
		p := mgnrRotEuler([3]float64{sx * hx, sy * hy, sz * hz}, rx, ry, rz)
		return mgnrVecAdd(center, p)
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	b.AddQuad(p001, p101, p111, p011)
	b.AddQuad(p100, p000, p010, p110)
	b.AddQuad(p101, p100, p110, p111)
	b.AddQuad(p000, p001, p011, p010)
	b.AddQuad(p011, p111, p110, p010)
	b.AddQuad(p000, p100, p101, p001)
}

// addTubeBetween adds a tapered cylinder from p0 (radius r0) to p1 (radius r1) with optional end caps.
func (b *mgnrMeshBuilder) AddTubeBetween(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	axis := mgnrVecSub(p1, p0)
	length := mgnrVecLen(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	dir := mgnrVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mgnrVecDot(dir, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := mgnrVecNorm(mgnrVecCross(dir, ref))
	v := mgnrVecCross(dir, u)

	slope := (r0 - r1) / length

	for s := range segs {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		rad0 := mgnrVecAdd(mgnrVecScale(u, c0), mgnrVecScale(v, s0))
		rad1 := mgnrVecAdd(mgnrVecScale(u, c1), mgnrVecScale(v, s1))

		q00 := mgnrVecAdd(p0, mgnrVecScale(rad0, r0))
		q10 := mgnrVecAdd(p0, mgnrVecScale(rad1, r0))
		q01 := mgnrVecAdd(p1, mgnrVecScale(rad0, r1))
		q11 := mgnrVecAdd(p1, mgnrVecScale(rad1, r1))

		n0 := mgnrVecNorm(mgnrVecAdd(rad0, mgnrVecScale(dir, slope)))
		n1 := mgnrVecNorm(mgnrVecAdd(rad1, mgnrVecScale(dir, slope)))

		u0 := float32(float64(s) / float64(segs))
		u1 := float32(float64(s+1) / float64(segs))

		base := uint32(len(b.pos))
		// Winding: (q00, q01, q11) -> (dir) x (rad1 - rad0) points outward.
		// Verify sign: dir x (u*(-sin) + v*(cos)) = v*(-sin) - u*(cos) = -rad, so reverse to (q00, q10, q11, q01).
		b.pos = append(b.pos, mgnrToVec3(q00), mgnrToVec3(q10), mgnrToVec3(q11), mgnrToVec3(q01))
		b.nrm = append(b.nrm, mgnrToVec3(n0), mgnrToVec3(n1), mgnrToVec3(n1), mgnrToVec3(n0))
		b.uv = append(b.uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: 1},
			math3d.Vec2{X: u0, Y: 1},
		)
		b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
	}

	if capEnds {
		if r0 > 1e-7 {
			nBot := mgnrVecScale(dir, -1)
			vn := mgnrToVec3(nBot)
			cIdx := uint32(len(b.pos))
			b.pos = append(b.pos, mgnrToVec3(p0))
			b.nrm = append(b.nrm, vn)
			b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
			for s := range segs {
				t0 := 2.0 * math.Pi * float64(s) / float64(segs)
				t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
				c0, s0 := math.Cos(t0), math.Sin(t0)
				c1, s1 := math.Cos(t1), math.Sin(t1)
				a := mgnrVecAdd(p0, mgnrVecScale(mgnrVecAdd(mgnrVecScale(u, c0), mgnrVecScale(v, s0)), r0))
				q := mgnrVecAdd(p0, mgnrVecScale(mgnrVecAdd(mgnrVecScale(u, c1), mgnrVecScale(v, s1)), r0))
				i0 := uint32(len(b.pos))
				b.pos = append(b.pos, mgnrToVec3(a), mgnrToVec3(q))
				b.nrm = append(b.nrm, vn, vn)
				b.uv = append(b.uv,
					math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)},
					math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)},
				)
				// (q - p0) x (a - p0) aligns with -dir.
				b.idx = append(b.idx, cIdx, i0+1, i0)
			}
		}
		if r1 > 1e-7 {
			vn := mgnrToVec3(dir)
			cIdx := uint32(len(b.pos))
			b.pos = append(b.pos, mgnrToVec3(p1))
			b.nrm = append(b.nrm, vn)
			b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
			for s := range segs {
				t0 := 2.0 * math.Pi * float64(s) / float64(segs)
				t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
				c0, s0 := math.Cos(t0), math.Sin(t0)
				c1, s1 := math.Cos(t1), math.Sin(t1)
				a := mgnrVecAdd(p1, mgnrVecScale(mgnrVecAdd(mgnrVecScale(u, c0), mgnrVecScale(v, s0)), r1))
				q := mgnrVecAdd(p1, mgnrVecScale(mgnrVecAdd(mgnrVecScale(u, c1), mgnrVecScale(v, s1)), r1))
				i0 := uint32(len(b.pos))
				b.pos = append(b.pos, mgnrToVec3(a), mgnrToVec3(q))
				b.nrm = append(b.nrm, vn, vn)
				b.uv = append(b.uv,
					math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)},
					math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)},
				)
				// (a - p1) x (q - p1) aligns with +dir.
				b.idx = append(b.idx, cIdx, i0, i0+1)
			}
		}
	}
}

// addPolylineTube extrudes a constant-radius tube along a 3D polyline with capped ends.
func (b *mgnrMeshBuilder) AddPolylineTube(pts [][3]float64, radius float64, segs int) {
	for i := 0; i < len(pts)-1; i++ {
		b.AddTubeBetween(pts[i], pts[i+1], radius, radius, segs, true)
	}
}

// addLathe revolves a (radius, y) profile around the vertical axis at (cx, cz).
// Profile points must be ordered from bottom to top.
func (b *mgnrMeshBuilder) AddLathe(cx, cz float64, profile [][2]float64, segs int, phase float64, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)
	vCoords := make([]float64, nProf)
	totalLen := 0.0
	for i := 1; i < nProf; i++ {
		dr := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		totalLen += math.Hypot(dr, dy)
		vCoords[i] = totalLen
	}
	if totalLen > 1e-9 {
		for i := range vCoords {
			vCoords[i] /= totalLen
		}
	}

	for i := 0; i < nProf-1; i++ {
		r0, y0 := profile[i][0], profile[i][1]
		r1, y1 := profile[i+1][0], profile[i+1][1]
		dr, dy := r1-r0, y1-y0
		l := math.Hypot(dr, dy)
		if l < 1e-7 {
			continue
		}
		nr, ny := dy/l, -dr/l
		v0, v1 := float32(vCoords[i]), float32(vCoords[i+1])

		for s := range segs {
			t0 := phase + 2.0*math.Pi*float64(s)/float64(segs)
			t1 := phase + 2.0*math.Pi*float64(s+1)/float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			u0 := float32(float64(s) / float64(segs))
			u1 := float32(float64(s+1) / float64(segs))

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}

			n0 := mgnrVecNorm([3]float64{nr * c0, ny, nr * s0})
			n1 := mgnrVecNorm([3]float64{nr * c1, ny, nr * s1})

			base := uint32(len(b.pos))
			// With X=r*cos(t), Z=r*sin(t), (p01-p00) x (p10-p00) points radially outward.
			b.pos = append(b.pos, mgnrToVec3(p00), mgnrToVec3(p01), mgnrToVec3(p11), mgnrToVec3(p10))
			b.nrm = append(b.nrm, mgnrToVec3(n0), mgnrToVec3(n0), mgnrToVec3(n1), mgnrToVec3(n1))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}

	if capBot && profile[0][0] > 1e-7 {
		r, y := profile[0][0], profile[0][1]
		vn := math3d.Vec3{X: 0, Y: -1, Z: 0}
		cIdx := uint32(len(b.pos))
		b.pos = append(b.pos, mgnrToVec3([3]float64{cx, y, cz}))
		b.nrm = append(b.nrm, vn)
		b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
		for s := range segs {
			t0 := phase + 2.0*math.Pi*float64(s)/float64(segs)
			t1 := phase + 2.0*math.Pi*float64(s+1)/float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			i0 := uint32(len(b.pos))
			b.pos = append(b.pos,
				mgnrToVec3([3]float64{cx + r*c0, y, cz + r*s0}),
				mgnrToVec3([3]float64{cx + r*c1, y, cz + r*s1}),
			)
			b.nrm = append(b.nrm, vn, vn)
			b.uv = append(b.uv,
				math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)},
				math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)},
			)
			// (p0 - c) x (p1 - c) = (r*c0, 0, r*s0) x (r*c1, 0, r*s1) = (0, -r^2 sin(dt), 0) -> -Y!
			b.idx = append(b.idx, cIdx, i0, i0+1)
		}
	}

	if capTop && profile[nProf-1][0] > 1e-7 {
		r, y := profile[nProf-1][0], profile[nProf-1][1]
		vn := math3d.Vec3{X: 0, Y: 1, Z: 0}
		cIdx := uint32(len(b.pos))
		b.pos = append(b.pos, mgnrToVec3([3]float64{cx, y, cz}))
		b.nrm = append(b.nrm, vn)
		b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
		for s := range segs {
			t0 := phase + 2.0*math.Pi*float64(s)/float64(segs)
			t1 := phase + 2.0*math.Pi*float64(s+1)/float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			i0 := uint32(len(b.pos))
			b.pos = append(b.pos,
				mgnrToVec3([3]float64{cx + r*c0, y, cz + r*s0}),
				mgnrToVec3([3]float64{cx + r*c1, y, cz + r*s1}),
			)
			b.nrm = append(b.nrm, vn, vn)
			b.uv = append(b.uv,
				math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)},
				math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)},
			)
			// Reverse for +Y normal.
			b.idx = append(b.idx, cIdx, i0+1, i0)
		}
	}
}

// addTorus adds a closed torus centered at center (initially in XZ plane) rotated by Euler (rx, ry, rz).
func (b *mgnrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	eval := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		pLocal := [3]float64{r * cu, minorR * sv, r * su}
		nLocal := [3]float64{cv * cu, sv, cv * su}
		p := mgnrVecAdd(center, mgnrRotEuler(pLocal, rx, ry, rz))
		n := mgnrVecNorm(mgnrRotEuler(nLocal, rx, ry, rz))
		return p, n
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		uu0 := float32(float64(i) / float64(majorSegs))
		uu1 := float32(float64(i+1) / float64(majorSegs))
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			vv0 := float32(float64(j) / float64(minorSegs))
			vv1 := float32(float64(j+1) / float64(minorSegs))

			p00, n00 := eval(u0, v0)
			p10, n10 := eval(u1, v0)
			p01, n01 := eval(u0, v1)
			p11, n11 := eval(u1, v1)

			// dp/du = (-r*su, 0, r*cu), dp/dv = (-m*sv*cu, m*cv, -m*sv*su).
			// (dp/dv) x (dp/du) = (r*m*cv*cu, r*m*sv, r*m*cv*su) -> outward!
			base := uint32(len(b.pos))
			b.pos = append(b.pos, mgnrToVec3(p00), mgnrToVec3(p01), mgnrToVec3(p11), mgnrToVec3(p10))
			b.nrm = append(b.nrm, mgnrToVec3(n00), mgnrToVec3(n01), mgnrToVec3(n11), mgnrToVec3(n10))
			b.uv = append(b.uv,
				math3d.Vec2{X: uu0, Y: vv0},
				math3d.Vec2{X: uu0, Y: vv1},
				math3d.Vec2{X: uu1, Y: vv1},
				math3d.Vec2{X: uu1, Y: vv0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *mgnrMeshBuilder) ScaleAndGround(scale, shiftY float64) {
	sc := float32(scale)
	sy := float32(shiftY)
	for i := range b.pos {
		b.pos[i].X = b.pos[i].X * sc
		b.pos[i].Y = (b.pos[i].Y + sy) * sc
		b.pos[i].Z = b.pos[i].Z * sc
	}
}

func mgnrSetBoundsY(bs *mgnrBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
		for _, p := range b.pos {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minY, maxY
}

func mgnrComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && authorcore.GenerateGLTFAwareTangents(mesh) == nil {
		return
	}
	n := len(mesh.Positions)
	tan1 := make([]math3d.Vec3, n)
	tan2 := make([]math3d.Vec3, n)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		w0, w1, w2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1, y1, z1 := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		x2, y2, z2 := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		s1, t1 := float64(w1.X-w0.X), float64(w1.Y-w0.Y)
		s2, t2 := float64(w2.X-w0.X), float64(w2.Y-w0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		inv := 1.0 / det
		sdir := math3d.Vec3{
			X: float32((t2*x1 - t1*x2) * inv),
			Y: float32((t2*y1 - t1*y2) * inv),
			Z: float32((t2*z1 - t1*z2) * inv),
		}
		tdir := math3d.Vec3{
			X: float32((s1*x2 - s2*x1) * inv),
			Y: float32((s1*y2 - s2*y1) * inv),
			Z: float32((s1*z2 - s2*z1) * inv),
		}
		for _, idx := range [3]uint32{i0, i1, i2} {
			tan1[idx].X += sdir.X
			tan1[idx].Y += sdir.Y
			tan1[idx].Z += sdir.Z
			tan2[idx].X += tdir.X
			tan2[idx].Y += tdir.Y
			tan2[idx].Z += tdir.Z
		}
	}

	mesh.Tangents = make([]math3d.Vec4, n)
	for i := range n {
		nv := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		tv := [3]float64{float64(tan1[i].X), float64(tan1[i].Y), float64(tan1[i].Z)}
		// Gram-Schmidt orthogonalize.
		dot := mgnrVecDot(nv, tv)
		ortho := mgnrVecSub(tv, mgnrVecScale(nv, dot))
		if mgnrVecLen(ortho) < 1e-8 {
			ref := [3]float64{1, 0, 0}
			if math.Abs(mgnrVecDot(nv, ref)) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			ortho = mgnrVecCross(nv, ref)
		}
		ortho = mgnrVecNorm(ortho)
		cr := mgnrVecCross(nv, ortho)
		t2 := [3]float64{float64(tan2[i].X), float64(tan2[i].Y), float64(tan2[i].Z)}
		w := float32(1.0)
		if mgnrVecDot(cr, t2) < 0 {
			w = -1.0
		}
		mesh.Tangents[i] = math3d.Vec4{
			X: float32(ortho[0]),
			Y: float32(ortho[1]),
			Z: float32(ortho[2]),
			W: w,
		}
	}
}

// ============================================================================
// Style 1: Diesel — Survival/horror open-frame industrial diesel generator
// ============================================================================

func mgnrBuildDiesel(bs *mgnrBuilderSet) {
	// Dual heavy steel skid rails grounded at Y = 0.
	for _, sz := range []float64{-0.34, 0.34} {
		// Lower flange, web, upper flange.
		bs.frame.AddBox(-0.78, 0.00, sz-0.055, 0.78, 0.025, sz+0.055)
		bs.frame.AddBox(-0.75, 0.025, sz-0.020, 0.75, 0.095, sz+0.020)
		bs.frame.AddBox(-0.78, 0.095, sz-0.050, 0.78, 0.120, sz+0.050)
	}
	// Cross-member beams & deck plate.
	for _, sx := range []float64{-0.64, -0.10, 0.56} {
		bs.frame.AddBox(sx-0.04, 0.04, -0.34, sx+0.04, 0.115, 0.34)
	}
	bs.frame.AddBox(-0.68, 0.115, -0.32, 0.64, 0.145, 0.32)

	// Tubular steel roll-cage frame around the generator.
	const cageR = 0.024
	const xL, xR = -0.70, 0.66
	const zB, zF = -0.36, 0.36
	const yBot, yTop = 0.12, 1.14

	// 4 vertical corner posts.
	for _, cx := range []float64{xL, xR} {
		for _, cz := range []float64{zB, zF} {
			bs.frame.AddTubeBetween([3]float64{cx, yBot, cz}, [3]float64{cx, yTop, cz}, cageR, cageR, 10, true)
		}
	}
	// Top longitudinal & transverse rails.
	bs.frame.AddTubeBetween([3]float64{xL, yTop, zB}, [3]float64{xR, yTop, zB}, cageR, cageR, 10, true)
	bs.frame.AddTubeBetween([3]float64{xL, yTop, zF}, [3]float64{xR, yTop, zF}, cageR, cageR, 10, true)
	bs.frame.AddTubeBetween([3]float64{xL, yTop, zB}, [3]float64{xL, yTop, zF}, cageR, cageR, 10, true)
	bs.frame.AddTubeBetween([3]float64{xR, yTop, zB}, [3]float64{xR, yTop, zF}, cageR, cageR, 10, true)
	// Mid-height side guard rails & diagonal corner braces.
	bs.frame.AddTubeBetween([3]float64{xL, 0.52, zB}, [3]float64{xR, 0.52, zB}, cageR*0.78, cageR*0.78, 8, true)
	bs.frame.AddTubeBetween([3]float64{xL, 0.52, zF}, [3]float64{xL + 0.45, 0.52, zF}, cageR*0.78, cageR*0.78, 8, true)
	bs.frame.AddTubeBetween([3]float64{xL, 0.84, zB}, [3]float64{xL + 0.24, yTop, zB}, cageR*0.75, cageR*0.75, 8, true)
	bs.frame.AddTubeBetween([3]float64{xR, 0.84, zB}, [3]float64{xR - 0.24, yTop, zB}, cageR*0.75, cageR*0.75, 8, true)

	// Ribbed industrial diesel engine block (left half: x = -0.58..-0.02).
	bs.body.AddBox(-0.56, 0.15, -0.22, -0.02, 0.68, 0.22)
	// Cylinder head & valve cover.
	bs.frame.AddBox(-0.54, 0.68, -0.18, -0.04, 0.78, 0.18)
	// Cooling ribs along engine sides.
	for i := range 5 {
		ry := 0.24 + float64(i)*0.085
		bs.frame.AddBox(-0.57, ry, -0.245, -0.03, ry+0.022, 0.245)
	}
	// Front radiator housing at -X with louver slats.
	bs.frame.AddBox(-0.66, 0.18, -0.24, -0.56, 0.74, 0.24)
	for i := range 6 {
		ry := 0.23 + float64(i)*0.082
		bs.detail.AddBox(-0.675, ry, -0.20, -0.655, ry+0.028, 0.20)
	}
	// Oil filter canister on front side of engine block.
	bs.detail.AddTubeBetween([3]float64{-0.34, 0.26, 0.25}, [3]float64{-0.34, 0.46, 0.25}, 0.055, 0.055, 12, true)

	// Cylindrical alternator drum (right half: x = 0.00..0.54).
	bs.body.AddTubeBetween([3]float64{0.00, 0.44, 0.0}, [3]float64{0.50, 0.44, 0.0}, 0.22, 0.22, 18, true)
	// Slotted end-bell & copper stator trim ring.
	bs.frame.AddTubeBetween([3]float64{0.50, 0.44, 0.0}, [3]float64{0.58, 0.44, 0.0}, 0.19, 0.15, 16, true)
	bs.detail.AddTubeBetween([3]float64{-0.02, 0.44, 0.0}, [3]float64{0.03, 0.44, 0.0}, 0.235, 0.235, 18, true)
	// Alternator mounting cradle.
	bs.frame.AddBox(0.14, 0.145, -0.18, 0.42, 0.26, 0.18)

	// Top horizontal fuel tank with beveled caps and brass filler cap.
	bs.body.AddBox(-0.58, 0.86, -0.26, 0.48, 1.08, 0.26)
	bs.frame.AddBox(-0.56, 0.83, -0.28, -0.46, 0.87, 0.28)
	bs.frame.AddBox(0.36, 0.83, -0.28, 0.46, 0.87, 0.28)
	// Brass fuel cap.
	bs.detail.AddLathe(-0.36, 0.0, [][2]float64{
		{0.052, 1.08},
		{0.052, 1.125},
		{0.042, 1.145},
	}, 12, 0, false, true)

	// Exhaust muffler drum & vertical stack rising on rear-left.
	bs.frame.AddTubeBetween([3]float64{-0.42, 0.78, -0.22}, [3]float64{-0.42, 0.96, -0.22}, 0.032, 0.032, 10, true)
	bs.frame.AddTubeBetween([3]float64{-0.42, 0.96, -0.22}, [3]float64{-0.42, 1.32, -0.22}, 0.075, 0.075, 14, true)
	bs.frame.AddPolylineTube([][3]float64{
		{-0.42, 1.32, -0.22},
		{-0.42, 1.54, -0.22},
		{-0.48, 1.62, -0.28},
	}, 0.032, 10)

	// Front control gauge panel (+Z face on right side).
	bs.frame.AddBox(0.08, 0.42, 0.28, 0.56, 0.82, 0.37)
	bs.detail.AddBox(0.11, 0.46, 0.365, 0.53, 0.78, 0.382)
	// Twin circular pressure/voltage gauge bezels.
	bs.frame.AddTubeBetween([3]float64{0.21, 0.68, 0.375}, [3]float64{0.21, 0.68, 0.398}, 0.058, 0.058, 14, true)
	bs.frame.AddTubeBetween([3]float64{0.37, 0.68, 0.375}, [3]float64{0.37, 0.68, 0.398}, 0.058, 0.058, 14, true)
	// Breaker switch lever.
	bs.frame.AddBox(0.18, 0.50, 0.38, 0.25, 0.57, 0.415)
	// Illuminated gauge status LEDs (glow).
	bs.glow.AddTubeBetween([3]float64{0.46, 0.55, 0.378}, [3]float64{0.46, 0.55, 0.402}, 0.022, 0.022, 10, true)
	bs.glow.AddTubeBetween([3]float64{0.38, 0.55, 0.378}, [3]float64{0.38, 0.55, 0.402}, 0.022, 0.022, 10, true)

	// Overhead telescoping work-floodlight mast (iconic survival-horror beacon).
	bs.frame.AddTubeBetween([3]float64{0.02, 1.12, -0.28}, [3]float64{0.02, 1.72, -0.28}, 0.036, 0.032, 10, true)
	bs.frame.AddTubeBetween([3]float64{0.02, 1.72, -0.28}, [3]float64{0.02, 2.24, -0.28}, 0.024, 0.022, 10, true)
	// Mast collar clamp.
	bs.detail.AddTubeBetween([3]float64{0.02, 1.69, -0.28}, [3]float64{0.02, 1.76, -0.28}, 0.045, 0.045, 10, true)
	// Crossbar T-arm.
	bs.frame.AddTubeBetween([3]float64{-0.26, 2.24, -0.28}, [3]float64{0.30, 2.24, -0.28}, 0.020, 0.020, 8, true)
	// Twin floodlight housings + glowing halogen lenses angled slightly downward toward +Z.
	for _, lx := range []float64{-0.18, 0.22} {
		bs.body.AddRotatedBox([3]float64{lx, 2.26, -0.22}, 0.11, 0.085, 0.065, 0.18, 0, 0)
		bs.frame.AddRotatedBox([3]float64{lx, 2.26, -0.155}, 0.118, 0.092, 0.014, 0.18, 0, 0)
		bs.glow.AddRotatedBox([3]float64{lx, 2.255, -0.145}, 0.092, 0.068, 0.012, 0.18, 0, 0)
	}
}

// ============================================================================
// Style 2: Portable — Compact worksite/camp inverter gas generator on wheels
// ============================================================================

func mgnrBuildPortable(bs *mgnrBuilderSet) {
	const xL, xR = -0.34, 0.34
	const zB, zF = -0.23, 0.23
	const yBase, yTop = 0.09, 0.56
	const tubeR = 0.017

	// 2 rubber anti-vibration support feet on the -X end (grounded at Y = 0).
	for _, fz := range []float64{-0.18, 0.18} {
		bs.frame.AddTubeBetween([3]float64{-0.26, 0.00, fz}, [3]float64{-0.26, yBase, fz}, 0.032, 0.026, 12, true)
	}

	// 2 transport wheels on the +X axle (radius 0.105m, grounded at Y = 0).
	const wheelR = 0.105
	bs.frame.AddTubeBetween([3]float64{0.25, wheelR, -0.295}, [3]float64{0.25, wheelR, 0.295}, 0.014, 0.014, 10, true)
	for _, wz := range []float64{-0.275, 0.275} {
		bs.frame.AddTubeBetween([3]float64{0.25, wheelR, wz - 0.026}, [3]float64{0.25, wheelR, wz + 0.026}, wheelR, wheelR, 18, true)
		bs.detail.AddTubeBetween([3]float64{0.25, wheelR, wz - 0.030}, [3]float64{0.25, wheelR, wz + 0.030}, wheelR*0.52, wheelR*0.52, 14, true)
	}

	// Rectangular tubular carry frame.
	// Bottom perimeter.
	bs.frame.AddTubeBetween([3]float64{xL, yBase, zB}, [3]float64{xR, yBase, zB}, tubeR, tubeR, 8, true)
	bs.frame.AddTubeBetween([3]float64{xL, yBase, zF}, [3]float64{xR, yBase, zF}, tubeR, tubeR, 8, true)
	bs.frame.AddTubeBetween([3]float64{xL, yBase, zB}, [3]float64{xL, yBase, zF}, tubeR, tubeR, 8, true)
	bs.frame.AddTubeBetween([3]float64{xR, yBase, zB}, [3]float64{xR, yBase, zF}, tubeR, tubeR, 8, true)
	// Top perimeter.
	bs.frame.AddTubeBetween([3]float64{xL, yTop, zB}, [3]float64{xR, yTop, zB}, tubeR, tubeR, 8, true)
	bs.frame.AddTubeBetween([3]float64{xL, yTop, zF}, [3]float64{xR, yTop, zF}, tubeR, tubeR, 8, true)
	bs.frame.AddTubeBetween([3]float64{xL, yTop, zB}, [3]float64{xL, yTop, zF}, tubeR, tubeR, 8, true)
	bs.frame.AddTubeBetween([3]float64{xR, yTop, zB}, [3]float64{xR, yTop, zF}, tubeR, tubeR, 8, true)
	// 4 vertical corner posts.
	for _, cx := range []float64{xL, xR} {
		for _, cz := range []float64{zB, zF} {
			bs.frame.AddTubeBetween([3]float64{cx, yBase, cz}, [3]float64{cx, yTop, cz}, tubeR, tubeR, 8, true)
		}
	}
	// Pull-handle loop extending from -X top.
	bs.frame.AddPolylineTube([][3]float64{
		{xL, yTop - 0.04, -0.17},
		{xL - 0.16, yTop + 0.04, -0.17},
		{xL - 0.16, yTop + 0.04, 0.17},
		{xL, yTop - 0.04, 0.17},
	}, tubeR*0.85, 8)

	// Base pan plate.
	bs.frame.AddBox(-0.31, yBase, -0.20, 0.31, yBase+0.025, 0.20)

	// Top painted fuel tank.
	bs.body.AddBox(-0.30, 0.40, -0.19, 0.30, 0.535, 0.19)
	// Fuel cap on top.
	bs.frame.AddLathe(-0.16, 0.0, [][2]float64{
		{0.038, 0.535},
		{0.038, 0.568},
		{0.030, 0.580},
	}, 12, 0, false, true)

	// Engine block, cylinder head, and alternator barrel inside frame.
	bs.frame.AddBox(-0.26, 0.115, -0.14, 0.02, 0.36, 0.12)
	// Pull-start recoil cover on -Z face.
	bs.body.AddTubeBetween([3]float64{-0.12, 0.24, -0.14}, [3]float64{-0.12, 0.24, -0.19}, 0.095, 0.088, 16, true)
	bs.detail.AddTubeBetween([3]float64{-0.12, 0.24, -0.19}, [3]float64{-0.12, 0.24, -0.205}, 0.040, 0.040, 12, true)
	// Compact alternator housing on +X side.
	bs.body.AddTubeBetween([3]float64{0.02, 0.24, 0.0}, [3]float64{0.27, 0.24, 0.0}, 0.115, 0.115, 16, true)
	// Side muffler box with exhaust tip.
	bs.frame.AddBox(0.10, 0.24, -0.20, 0.28, 0.37, -0.12)
	bs.detail.AddTubeBetween([3]float64{0.28, 0.30, -0.16}, [3]float64{0.33, 0.30, -0.16}, 0.018, 0.018, 8, true)

	// Front power-outlet faceplate (+Z face).
	bs.frame.AddBox(-0.28, 0.13, 0.17, 0.28, 0.38, 0.225)
	bs.detail.AddBox(-0.25, 0.155, 0.222, 0.25, 0.355, 0.234)
	// Twin AC duplex outlet housings.
	for _, ox := range []float64{-0.16, -0.04} {
		bs.frame.AddBox(ox-0.036, 0.19, 0.232, ox+0.036, 0.29, 0.248)
	}
	// Twist-lock 240V round receptacle.
	bs.frame.AddTubeBetween([3]float64{0.10, 0.24, 0.232}, [3]float64{0.10, 0.24, 0.252}, 0.036, 0.036, 14, true)
	// Glowing power-ready status LEDs.
	bs.glow.AddTubeBetween([3]float64{0.19, 0.31, 0.232}, [3]float64{0.19, 0.31, 0.250}, 0.014, 0.014, 10, true)
	bs.glow.AddBox(0.16, 0.20, 0.233, 0.22, 0.255, 0.248)
}

// ============================================================================
// Style 3: Transformer — Heavy industrial pad-mounted substation transformer
// ============================================================================

func mgnrBuildTransformer(bs *mgnrBuilderSet) {
	// Concrete/steel mounting pad grounded at Y = 0.
	bs.frame.AddBox(-0.74, 0.00, -0.56, 0.74, 0.12, 0.56)

	// Main sealed steel oil-filled transformer tank.
	bs.body.AddBox(-0.52, 0.12, -0.38, 0.52, 1.26, 0.38)
	// Bolted top lid flange rim.
	bs.frame.AddBox(-0.56, 1.24, -0.42, 0.56, 1.30, 0.42)
	// Corner lifting lugs.
	for _, lx := range []float64{-0.52, 0.52} {
		for _, lz := range []float64{-0.38, 0.38} {
			bs.frame.AddBox(lx-0.04, 1.30, lz-0.04, lx+0.04, 1.39, lz+0.04)
		}
	}

	// Vertical cooling radiator fin banks on both -X and +X sides.
	for _, side := range []float64{-1.0, 1.0} {
		xInner := side * 0.52
		xOuter := side * 0.72
		// Top & bottom oil manifold pipes connecting fins to main tank.
		bs.frame.AddTubeBetween([3]float64{xInner, 1.12, -0.30}, [3]float64{xInner, 1.12, 0.30}, 0.036, 0.036, 10, true)
		bs.frame.AddTubeBetween([3]float64{xInner, 0.28, -0.30}, [3]float64{xInner, 0.28, 0.30}, 0.036, 0.036, 10, true)
		bs.frame.AddTubeBetween([3]float64{xInner, 1.12, 0}, [3]float64{xOuter, 1.12, 0}, 0.034, 0.034, 10, true)
		bs.frame.AddTubeBetween([3]float64{xInner, 0.28, 0}, [3]float64{xOuter, 0.28, 0}, 0.034, 0.034, 10, true)

		// 7 vertical radiator cooling fins per side.
		for i := range 7 {
			fz := -0.30 + float64(i)*0.10
			bs.frame.AddBox(min(xInner, xOuter), 0.24, fz-0.012, max(xInner, xOuter), 1.16, fz+0.012)
		}
	}

	// Overhead cylindrical oil conservator expansion tank mounted at rear top.
	bs.body.AddTubeBetween([3]float64{-0.38, 1.50, -0.22}, [3]float64{0.38, 1.50, -0.22}, 0.13, 0.13, 16, true)
	for _, sx := range []float64{-0.26, 0.26} {
		bs.frame.AddBox(sx-0.025, 1.30, -0.26, sx+0.025, 1.42, -0.18)
	}

	// 3 ribbed ceramic high-voltage insulator bushings along top front lid.
	bushingProfile := [][2]float64{
		{0.068, 1.30},
		{0.068, 1.34},
		{0.045, 1.35},
		{0.082, 1.39},
		{0.044, 1.42},
		{0.080, 1.46},
		{0.042, 1.49},
		{0.076, 1.53},
		{0.040, 1.56},
		{0.072, 1.60},
		{0.038, 1.63},
		{0.056, 1.66},
		{0.036, 1.69},
	}
	for _, bx := range []float64{-0.32, 0.0, 0.32} {
		bs.detail.AddLathe(bx, 0.14, bushingProfile, 14, 0, false, true)
		// Brass high-voltage terminal stud on top.
		bs.frame.AddTubeBetween([3]float64{bx, 1.69, 0.14}, [3]float64{bx, 1.77, 0.14}, 0.016, 0.016, 10, true)
	}

	// Front junction control cabinet & high-voltage warning badge (+Z face).
	bs.frame.AddBox(-0.32, 0.34, 0.38, 0.32, 1.04, 0.50)
	// Warning plaque badge.
	bs.detail.AddBox(-0.18, 0.68, 0.498, 0.18, 0.90, 0.514)
	// Cabinet latch handle.
	bs.detail.AddBox(0.20, 0.56, 0.50, 0.24, 0.72, 0.535)
	// Status beacon lamp & cabinet fault/power indicator (glow).
	bs.frame.AddLathe(0.42, 0.30, [][2]float64{
		{0.048, 1.30},
		{0.044, 1.35},
	}, 12, 0, false, true)
	bs.glow.AddLathe(0.42, 0.30, [][2]float64{
		{0.038, 1.35},
		{0.042, 1.41},
		{0.032, 1.45},
		{0.014, 1.47},
	}, 12, 0, false, true)
	bs.glow.AddBox(-0.12, 0.46, 0.498, 0.04, 0.53, 0.514)
}

// ============================================================================
// Style 4: Steam — Steampunk/vintage riveted brass-and-iron steam boiler dynamo
// ============================================================================

func mgnrBuildSteam(bs *mgnrBuilderSet) {
	// Heavy cast-iron pedestal bedplate grounded at Y = 0.
	bs.frame.AddBox(-0.78, 0.00, -0.40, 0.76, 0.12, 0.40)
	// Raised bolt flange trim around bedplate.
	bs.frame.AddBox(-0.74, 0.12, -0.36, 0.72, 0.16, 0.36)

	// Cast-iron boiler cradle saddles supporting horizontal pressure boiler.
	for _, sx := range []float64{-0.52, 0.02} {
		bs.frame.AddBox(sx-0.06, 0.16, -0.26, sx+0.06, 0.42, 0.26)
	}

	// Horizontal cylindrical riveted brass/iron pressure boiler.
	const bY = 0.56
	const bR = 0.26
	bs.body.AddTubeBetween([3]float64{-0.68, bY, 0}, [3]float64{0.14, bY, 0}, bR, bR, 20, true)
	// 3 circumferential riveted iron/brass boiler straps.
	for _, bx := range []float64{-0.52, -0.27, -0.02} {
		bs.frame.AddTubeBetween([3]float64{bx - 0.022, bY, 0}, [3]float64{bx + 0.022, bY, 0}, bR+0.015, bR+0.015, 20, true)
	}
	// Front smokebox collar (-X end) & firebox ember grate window.
	bs.frame.AddTubeBetween([3]float64{-0.73, bY, 0}, [3]float64{-0.67, bY, 0}, bR+0.012, bR+0.012, 20, true)
	bs.frame.AddBox(-0.76, bY-0.11, -0.12, -0.72, bY+0.11, 0.12)
	// Glowing coal firebox ember window (-X face).
	bs.glow.AddBox(-0.768, bY-0.075, -0.085, -0.752, bY+0.075, 0.085)

	// Top brass steam dome & pressure gauge.
	bs.detail.AddLathe(-0.27, 0.0, [][2]float64{
		{0.115, 0.80},
		{0.115, 0.96},
		{0.095, 1.02},
		{0.055, 1.05},
		{0.020, 1.06},
	}, 16, 0, false, true)
	// Curved copper steam feed pipe from steam dome to dynamo piston.
	bs.detail.AddPolylineTube([][3]float64{
		{-0.18, 0.94, 0.0},
		{0.08, 0.94, 0.0},
		{0.20, 0.84, 0.0},
		{0.24, 0.62, 0.0},
	}, 0.026, 10)

	// Tall flared cast-iron smokestack at -X end.
	bs.frame.AddLathe(-0.58, 0.0, [][2]float64{
		{0.095, 0.80},
		{0.082, 0.92},
		{0.072, 1.48},
		{0.105, 1.56},
		{0.112, 1.61},
		{0.088, 1.63},
	}, 16, 0, false, true)

	// Electrical dynamo copper-wound coil drum (+X end).
	const dY = 0.46
	bs.frame.AddBox(0.24, 0.16, -0.22, 0.62, 0.30, 0.22)
	// Copper stator coil cylinder.
	bs.detail.AddTubeBetween([3]float64{0.24, dY, 0}, [3]float64{0.62, dY, 0}, 0.18, 0.18, 18, true)
	// Cast-iron end-frames clamping the copper coil drum.
	bs.frame.AddTubeBetween([3]float64{0.20, dY, 0}, [3]float64{0.25, dY, 0}, 0.20, 0.20, 18, true)
	bs.frame.AddTubeBetween([3]float64{0.61, dY, 0}, [3]float64{0.66, dY, 0}, 0.20, 0.20, 18, true)
	// Drive shaft connecting boiler piston crank to dynamo & flywheel.
	bs.frame.AddTubeBetween([3]float64{0.14, dY, 0}, [3]float64{0.72, dY, 0}, 0.036, 0.036, 12, true)

	// Large spoked cast-iron flywheel on +Z side of dynamo shaft.
	const fwX, fwY, fwZ = 0.36, 0.48, 0.31
	const fwR = 0.28
	// Axle stub to flywheel.
	bs.frame.AddTubeBetween([3]float64{fwX, fwY, 0.16}, [3]float64{fwX, fwY, fwZ + 0.05}, 0.038, 0.038, 12, true)
	// Outer rim torus (rotated PI/2 around X so ring lies in XY plane).
	bs.frame.AddTorus([3]float64{fwX, fwY, fwZ}, fwR, 0.034, 24, 10, math.Pi/2, 0, 0)
	// Brass rim trim ring.
	bs.detail.AddTorus([3]float64{fwX, fwY, fwZ}, fwR-0.028, 0.014, 24, 8, math.Pi/2, 0, 0)
	// 6 radial cast-iron spokes.
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		pEnd := [3]float64{fwX + (fwR-0.02)*math.Cos(ang), fwY + (fwR-0.02)*math.Sin(ang), fwZ}
		bs.frame.AddTubeBetween([3]float64{fwX, fwY, fwZ}, pEnd, 0.020, 0.016, 8, true)
	}
	// Pressure gauge dial with warm backlit face on +Z boiler side.
	bs.detail.AddTubeBetween([3]float64{-0.27, 0.62, 0.24}, [3]float64{-0.27, 0.62, 0.31}, 0.068, 0.068, 14, true)
	bs.glow.AddTubeBetween([3]float64{-0.27, 0.62, 0.305}, [3]float64{-0.27, 0.62, 0.320}, 0.052, 0.052, 14, true)
}

// ============================================================================
// Style 5: Fusion — Futuristic sci-fi armored fusion power reactor core
// ============================================================================

func mgnrBuildFusion(bs *mgnrBuilderSet) {
	// Octagonal heavy armored pedestal base grounded at Y = 0.
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.64, 0.00},
		{0.64, 0.10},
		{0.56, 0.22},
		{0.50, 0.24},
	}, 8, math.Pi/8, true, true)

	// 4 splayed stabilizer landing feet at 45-degree diagonals (grounded at Y = 0).
	for i := range 4 {
		ang := math.Pi/4 + float64(i)*math.Pi/2
		ca, sa := math.Cos(ang), math.Sin(ang)
		footCenter := [3]float64{0.62 * ca, 0.075, 0.62 * sa}
		bs.body.AddRotatedBox(footCenter, 0.16, 0.075, 0.11, 0, -ang, 0)
	}

	// Bottom plasma manifold ring.
	bs.body.AddLathe(0, 0, [][2]float64{
		{0.50, 0.24},
		{0.48, 0.38},
		{0.38, 0.46},
		{0.28, 0.48},
	}, 8, math.Pi/8, false, true)
	// Copper/gold electromagnetic collector collar at bottom & top of core.
	bs.detail.AddLathe(0, 0, [][2]float64{
		{0.34, 0.44},
		{0.34, 0.50},
		{0.28, 0.52},
	}, 16, 0, false, true)

	// Glowing vertical plasma energy core column.
	bs.glow.AddLathe(0, 0, [][2]float64{
		{0.22, 0.48},
		{0.24, 0.80},
		{0.21, 1.10},
		{0.24, 1.40},
		{0.22, 1.72},
	}, 20, 0, true, true)

	// 3 horizontal magnetic containment torus rings encircling the plasma column.
	for _, ry := range []float64{0.76, 1.10, 1.44} {
		bs.detail.AddTorus([3]float64{0, ry, 0}, 0.36, 0.030, 24, 10, 0, 0, 0)
		bs.glow.AddTorus([3]float64{0, ry, 0}, 0.32, 0.015, 24, 8, 0, 0, 0)
	}

	// Top plasma manifold & armored cap dome.
	bs.detail.AddLathe(0, 0, [][2]float64{
		{0.28, 1.68},
		{0.34, 1.70},
		{0.34, 1.76},
	}, 16, 0, false, true)
	bs.body.AddLathe(0, 0, [][2]float64{
		{0.38, 1.74},
		{0.50, 1.82},
		{0.52, 1.96},
		{0.40, 2.08},
		{0.24, 2.16},
		{0.10, 2.20},
	}, 8, math.Pi/8, true, true)

	// 4 armored vertical containment ribs spaced every 90 degrees around the reactor.
	for i := range 4 {
		ang := float64(i) * math.Pi / 2
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Outer armored rib strut.
		ribPts := [][3]float64{
			{0.48 * ca, 0.30, 0.48 * sa},
			{0.58 * ca, 0.62, 0.58 * sa},
			{0.58 * ca, 1.58, 0.58 * sa},
			{0.48 * ca, 1.90, 0.48 * sa},
		}
		bs.frame.AddPolylineTube(ribPts, 0.055, 8)
		// Armored shoulder plates on each rib.
		bs.body.AddRotatedBox([3]float64{0.58 * ca, 1.10, 0.58 * sa}, 0.085, 0.44, 0.095, 0, -ang, 0)
		// Vertical glowing status strip embedded on the outer face of each rib.
		bs.glow.AddRotatedBox([3]float64{0.665 * ca, 1.10, 0.665 * sa}, 0.014, 0.34, 0.024, 0, -ang, 0)
	}

	// 4 vertical coolant conduit pipes at 45-degree diagonals.
	for i := range 4 {
		ang := math.Pi/4 + float64(i)*math.Pi/2
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.frame.AddTubeBetween([3]float64{0.44 * ca, 0.36, 0.44 * sa}, [3]float64{0.44 * ca, 1.84, 0.44 * sa}, 0.026, 0.026, 10, true)
	}

	// Front holographic diagnostic console pedestal (+Z).
	bs.frame.AddBox(-0.14, 0.00, 0.62, 0.14, 0.86, 0.78)
	bs.body.AddRotatedBox([3]float64{0, 0.90, 0.72}, 0.18, 0.04, 0.13, 0.45, 0, 0)
	bs.glow.AddRotatedBox([3]float64{0, 0.935, 0.735}, 0.145, 0.012, 0.095, 0.45, 0, 0)
}

// BuildMeshGenerator builds a deterministic procedural power generator grounded at Y = 0
// with outward unit normals, clean UVs, tangents, and multi-material PBR slots.
func BuildMeshGenerator(opts MeshGeneratorOptions) (*scenemodel.Built, MeshGeneratorReport, error) {
	cfg, err := mgnrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGeneratorReport{}, err
	}

	var bs mgnrBuilderSet
	switch cfg.style {
	case MeshGeneratorDiesel:
		mgnrBuildDiesel(&bs)
	case MeshGeneratorPortable:
		mgnrBuildPortable(&bs)
	case MeshGeneratorTransformer:
		mgnrBuildTransformer(&bs)
	case MeshGeneratorSteam:
		mgnrBuildSteam(&bs)
	case MeshGeneratorFusion:
		mgnrBuildFusion(&bs)
	}

	minY, maxY := mgnrSetBoundsY(&bs)
	rawH := maxY - minY
	if math.IsInf(rawH, 0) || rawH <= 1e-9 {
		return nil, MeshGeneratorReport{}, fmt.Errorf("gen mesh generator: style %q produced degenerate geometry", cfg.style)
	}
	shiftY := -minY
	for _, b := range bs.AllBuilders() {
		b.ScaleAndGround(cfg.scale, shiftY)
	}

	// Style-tuned PBR parameters for body, frame, detail, and glowing emissive slots.
	var (
		bodyMetal, bodyRough     float32
		frameMetal, frameRough   float32
		detailColor              math3d.Vec4
		detailMetal, detailRough float32
		glowRough                float32
		emissiveStrength         float32
	)
	switch cfg.style {
	case MeshGeneratorPortable:
		bodyMetal, bodyRough = 0.25, 0.42
		frameMetal, frameRough = 0.82, 0.48
		detailColor = math3d.Vec4{X: 0.62, Y: 0.64, Z: 0.66, W: 1.0} // brushed steel faceplate & hubs
		detailMetal, detailRough = 0.85, 0.36
		glowRough = 0.20
		emissiveStrength = 2.6
	case MeshGeneratorTransformer:
		bodyMetal, bodyRough = 0.55, 0.56
		frameMetal, frameRough = 0.72, 0.58
		detailColor = math3d.Vec4{X: 0.72, Y: 0.68, Z: 0.60, W: 1.0} // glazed porcelain bushings & badge
		detailMetal, detailRough = 0.08, 0.26
		glowRough = 0.22
		emissiveStrength = 2.8
	case MeshGeneratorSteam:
		bodyMetal, bodyRough = 0.88, 0.36
		frameMetal, frameRough = 0.84, 0.54
		detailColor = math3d.Vec4{X: 0.72, Y: 0.34, Z: 0.14, W: 1.0} // wound copper coils & brass fittings
		detailMetal, detailRough = 0.92, 0.28
		glowRough = 0.45
		emissiveStrength = 3.0
	case MeshGeneratorFusion:
		bodyMetal, bodyRough = 0.78, 0.34
		frameMetal, frameRough = 0.88, 0.40
		detailColor = math3d.Vec4{X: 0.74, Y: 0.54, Z: 0.18, W: 1.0} // gold/copper containment coils
		detailMetal, detailRough = 0.94, 0.24
		glowRough = 0.12
		emissiveStrength = 4.2
	default: // diesel
		bodyMetal, bodyRough = 0.38, 0.48
		frameMetal, frameRough = 0.85, 0.50
		detailColor = math3d.Vec4{X: 0.62, Y: 0.46, Z: 0.20, W: 1.0} // brass filler cap, copper ring, panel trim
		detailMetal, detailRough = 0.88, 0.34
		glowRough = 0.16
		emissiveStrength = 3.2
	}

	glowBase := math3d.Vec4{X: cfg.glowLin[0], Y: cfg.glowLin[1], Z: cfg.glowLin[2], W: 1.0}
	glowEmissive := math3d.Vec3{
		X: cfg.glowLin[0] * emissiveStrength,
		Y: cfg.glowLin[1] * emissiveStrength,
		Z: cfg.glowLin[2] * emissiveStrength,
	}
	if !cfg.lit {
		glowBase = math3d.Vec4{
			X: cfg.glowLin[0] * 0.15,
			Y: cfg.glowLin[1] * 0.15,
			Z: cfg.glowLin[2] * 0.15,
			W: 1.0,
		}
		glowEmissive = math3d.Vec3{}
		glowRough = min(glowRough+0.22, 0.95)
	}

	type mgnrMatSlot struct {
		name      string
		builder   *mgnrMeshBuilder
		color     math3d.Vec4
		metallic  float32
		roughness float32
		emissive  math3d.Vec3
	}

	slots := []mgnrMatSlot{
		{
			name:      "generator_body",
			builder:   &bs.body,
			color:     math3d.Vec4{X: cfg.bodyLin[0], Y: cfg.bodyLin[1], Z: cfg.bodyLin[2], W: 1.0},
			metallic:  bodyMetal,
			roughness: bodyRough,
		},
		{
			name:      "generator_frame",
			builder:   &bs.frame,
			color:     math3d.Vec4{X: cfg.frameLin[0], Y: cfg.frameLin[1], Z: cfg.frameLin[2], W: 1.0},
			metallic:  frameMetal,
			roughness: frameRough,
		},
		{
			name:      "generator_detail",
			builder:   &bs.detail,
			color:     detailColor,
			metallic:  detailMetal,
			roughness: detailRough,
		},
		{
			name:      "generator_glow",
			builder:   &bs.glow,
			color:     glowBase,
			metallic:  0.0,
			roughness: glowRough,
			emissive:  glowEmissive,
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		matNames    = make(map[uint32]string, len(slots))
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mgnrComputeTangents(&mesh)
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
			Metallic:  sl.metallic,
			Roughness: sl.roughness,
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

	nodeName := "mesh_generator_" + string(cfg.style)
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshGeneratorReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNames)

	report := MeshGeneratorReport{
		Style:       cfg.style,
		Scale:       cfg.scale,
		Lit:         cfg.lit,
		BodyColor:   cfg.bodyHex,
		FrameColor:  cfg.frameHex,
		GlowColor:   cfg.glowHex,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, report, nil
}

// WriteMeshGeneratorGLB generates a procedural power generator and writes it as a binary glTF (.glb) file.
func WriteMeshGeneratorGLB(outPath string, opts MeshGeneratorOptions) (MeshGeneratorReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshGeneratorReport{}, fmt.Errorf("gen mesh generator: output path is empty")
	}
	built, report, err := BuildMeshGenerator(opts)
	if err != nil {
		return MeshGeneratorReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGeneratorReport{}, fmt.Errorf("gen mesh generator: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGeneratorReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshGeneratorReport{}, err
	}
	report.Output = outPath
	return report, nil
}
