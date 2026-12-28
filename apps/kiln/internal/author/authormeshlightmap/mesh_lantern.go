package authormeshlightmap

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

// MeshLanternStyle identifies one of the 5 procedural lantern styles.
type MeshLanternStyle string

const (
	MeshLanternMedieval  MeshLanternStyle = "medieval"
	MeshLanternPaper     MeshLanternStyle = "paper"
	MeshLanternStone     MeshLanternStyle = "stone"
	MeshLanternHurricane MeshLanternStyle = "hurricane"
	MeshLanternWall      MeshLanternStyle = "wall"

	mlntDefaultStyle       MeshLanternStyle = MeshLanternMedieval
	mlntDefaultHeight      float64          = 0.42
	mlntDefaultStoneHeight float64          = 1.4
	mlntDefaultSeed        int64            = 1
	mlntMinHeight          float64          = 0.05
	mlntMaxHeight          float64          = 20.0
	mlntNormalEps          float64          = 1e-12
)

// MeshLanternStyles returns all 5 supported lantern styles in canonical order.
func MeshLanternStyles() []MeshLanternStyle {
	return []MeshLanternStyle{
		MeshLanternMedieval,
		MeshLanternPaper,
		MeshLanternStone,
		MeshLanternHurricane,
		MeshLanternWall,
	}
}

// MeshLanternStyleNames returns the canonical string names of all supported lantern styles.
func MeshLanternStyleNames() []string {
	styles := MeshLanternStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// MeshLanternDefaultHeight returns the canonical default height in metres for a style.
func MeshLanternDefaultHeight(style MeshLanternStyle) float64 {
	if style == MeshLanternStone {
		return mlntDefaultStoneHeight
	}
	return mlntDefaultHeight
}

// MeshLanternOptions configures BuildMeshLantern and WriteMeshLanternGLB.
type MeshLanternOptions struct {
	// Style selects the lantern archetype (default "medieval").
	Style MeshLanternStyle
	// Height is the overall lantern height in metres (<= 0 uses the style default: 0.42m, or 1.4m for stone).
	Height float64
	// Lit enables emissive illumination on the glass/paper core (default true).
	Lit bool
	// Handle includes the top carrying bail ring, hanging chain hook, or roof finial ring (default true).
	Handle bool
	// FrameColor is an optional sRGB #RRGGBB override for the frame material.
	FrameColor string
	// GlowColor is an optional sRGB #RRGGBB override for the glowing glass/paper core material.
	GlowColor string
	// Seed controls deterministic subtle variation (default 1).
	Seed int64
}

// DefaultMeshLanternOptions returns the default procedural lantern generator options.
func DefaultMeshLanternOptions() MeshLanternOptions {
	return MeshLanternOptions{
		Style:  mlntDefaultStyle,
		Height: 0,
		Lit:    true,
		Handle: true,
		Seed:   mlntDefaultSeed,
	}
}

// MeshLanternReport summarizes a BuildMeshLantern or WriteMeshLanternGLB run.
type MeshLanternReport struct {
	Output      string           `json:"output,omitempty"`
	Style       MeshLanternStyle `json:"style"`
	Height      float64          `json:"height"`
	Lit         bool             `json:"lit"`
	Handle      bool             `json:"handle"`
	FrameColor  string           `json:"frameColor"`
	GlowColor   string           `json:"glowColor"`
	Seed        int64            `json:"seed"`
	Meshes      int              `json:"meshes"`
	Vertices    int              `json:"vertices"`
	Triangles   int              `json:"triangles"`
	Materials   []string         `json:"materials"`
	Bounds      scenecore4.Box   `json:"bounds"`
	HasUVs      bool             `json:"hasUVs"`
	HasTangents bool             `json:"hasTangents"`
}

type mlntNormalizedOpts struct {
	style    MeshLanternStyle
	height   float64
	lit      bool
	handle   bool
	frameHex string
	glowHex  string
	frameLin [3]float32
	glowLin  [3]float32
	seed     int64
}

func mlntDefaultColors(style MeshLanternStyle) (frameHex, glowHex string) {
	switch style {
	case MeshLanternPaper:
		return "#2c1b12", "#ff6a2b"
	case MeshLanternStone:
		return "#7d7b74", "#ff9933"
	case MeshLanternHurricane:
		return "#8c6d3b", "#ffae38"
	case MeshLanternWall:
		return "#26282c", "#ff9f2e"
	default: // medieval
		return "#2b2d30", "#ffaa33"
	}
}

func mlntParseHexColor(raw, fallback, label string) (string, [3]float32, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	hexStr := strings.TrimPrefix(s, "#")
	if len(hexStr) != 6 {
		return "", [3]float32{}, fmt.Errorf("gen mesh lantern: %s %q must be #RRGGBB", label, raw)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return "", [3]float32{}, fmt.Errorf("gen mesh lantern: invalid hex %s %q", label, raw)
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

func mlntNormalizeOptions(opts MeshLanternOptions) (mlntNormalizedOpts, error) {
	style := MeshLanternStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = mlntDefaultStyle
	}
	switch style {
	case MeshLanternMedieval, MeshLanternPaper, MeshLanternStone, MeshLanternHurricane, MeshLanternWall:
	default:
		return mlntNormalizedOpts{}, diag.Usagef("-style must be one of %s, got %q", strings.Join(MeshLanternStyleNames(), ", "), opts.Style)
	}

	h := opts.Height
	if math.IsNaN(h) || math.IsInf(h, 0) {
		return mlntNormalizedOpts{}, fmt.Errorf("gen mesh lantern: height must be finite, got %v", opts.Height)
	}
	if h == 0 {
		h = MeshLanternDefaultHeight(style)
	}
	if h < mlntMinHeight || h > mlntMaxHeight {
		return mlntNormalizedOpts{}, fmt.Errorf("gen mesh lantern: height must be in [%g, %g], got %v", mlntMinHeight, mlntMaxHeight, opts.Height)
	}

	defFrame, defGlow := mlntDefaultColors(style)
	frameHex, frameLin, err := mlntParseHexColor(opts.FrameColor, defFrame, "frame-color")
	if err != nil {
		return mlntNormalizedOpts{}, err
	}
	glowHex, glowLin, err := mlntParseHexColor(opts.GlowColor, defGlow, "glow-color")
	if err != nil {
		return mlntNormalizedOpts{}, err
	}

	return mlntNormalizedOpts{
		style:    style,
		height:   h,
		lit:      opts.Lit,
		handle:   opts.Handle,
		frameHex: frameHex,
		glowHex:  glowHex,
		frameLin: frameLin,
		glowLin:  glowLin,
		seed:     opts.Seed,
	}, nil
}

// mlntRNG is a deterministic xorshift64* PRNG for subtle lantern variations.
type mlntRNG struct {
	state uint64
}

func mlntNewRNG(seed int64) *mlntRNG {
	s := uint64(seed) ^ 0x4c414e5445524e31
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &mlntRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *mlntRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mlntRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mlntRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// mlntMeshBuilder accumulates indexed triangle geometry for one PBR material slot.
type mlntMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mlntBuilderSet struct {
	frame  mlntMeshBuilder
	accent mlntMeshBuilder
	glow   mlntMeshBuilder
}

func (bs *mlntBuilderSet) AllBuilders() []*mlntMeshBuilder {
	return []*mlntMeshBuilder{&bs.frame, &bs.accent, &bs.glow}
}

func mlntVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mlntVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mlntVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mlntVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mlntVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlntVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mlntVecNorm(a [3]float64) [3]float64 {
	l := mlntVecLen(a)
	if l < mlntNormalEps {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mlntToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func mlntRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *mlntMeshBuilder) AddQuad(a, p1, c, d [3]float64) {
	n := mlntVecNorm(mlntVecCross(mlntVecSub(p1, a), mlntVecSub(c, a)))
	vn := mlntToVec3(n)
	base := uint32(len(b.pos))
	b.pos = append(b.pos, mlntToVec3(a), mlntToVec3(p1), mlntToVec3(c), mlntToVec3(d))
	b.nrm = append(b.nrm, vn, vn, vn, vn)
	b.uv = append(b.uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *mlntMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

// addLathe revolves a (radius, y) profile around the vertical axis at (cx, cz).
// Profile points must be ordered from bottom to top.
func (b *mlntMeshBuilder) AddLathe(cx, cz float64, profile [][2]float64, segs int, phase float64, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)
	// Compute cumulative arc length for clean V coordinates.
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

	// Per-segment outward (nr, ny) normals in the radial-vertical plane.
	segNr := make([]float64, nProf-1)
	segNy := make([]float64, nProf-1)
	for i := 0; i < nProf-1; i++ {
		dr := profile[i+1][0] - profile[i][0]
		dy := profile[i+1][1] - profile[i][1]
		l := math.Hypot(dr, dy)
		if l < mlntNormalEps {
			segNr[i], segNy[i] = 1, 0
		} else {
			segNr[i], segNy[i] = dy/l, -dr/l
		}
	}

	for i := 0; i < nProf-1; i++ {
		r0, y0 := profile[i][0], profile[i][1]
		r1, y1 := profile[i+1][0], profile[i+1][1]
		if math.Hypot(r1-r0, y1-y0) < 1e-7 {
			continue
		}
		nr, ny := segNr[i], segNy[i]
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
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			n0 := mlntVecNorm([3]float64{nr * c0, ny, nr * s0})
			n1 := mlntVecNorm([3]float64{nr * c1, ny, nr * s1})

			if r0 < 1e-6 && r1 < 1e-6 {
				continue
			}
			if r0 < 1e-6 {
				// Bottom apex triangle: (p00, p01, p11)
				base := uint32(len(b.pos))
				nMid := mlntVecNorm(mlntVecAdd(n0, n1))
				b.pos = append(b.pos, mlntToVec3(p00), mlntToVec3(p01), mlntToVec3(p11))
				b.nrm = append(b.nrm, mlntToVec3(nMid), mlntToVec3(n0), mlntToVec3(n1))
				b.uv = append(b.uv,
					math3d.Vec2{X: (u0 + u1) * 0.5, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
				)
				b.idx = append(b.idx, base, base+1, base+2)
				continue
			}
			if r1 < 1e-6 {
				// Top apex triangle: (p00, p01, p10)
				base := uint32(len(b.pos))
				nMid := mlntVecNorm(mlntVecAdd(n0, n1))
				b.pos = append(b.pos, mlntToVec3(p00), mlntToVec3(p01), mlntToVec3(p10))
				b.nrm = append(b.nrm, mlntToVec3(n0), mlntToVec3(nMid), mlntToVec3(n1))
				b.uv = append(b.uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: (u0 + u1) * 0.5, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
				b.idx = append(b.idx, base, base+1, base+2)
				continue
			}

			base := uint32(len(b.pos))
			b.pos = append(b.pos, mlntToVec3(p00), mlntToVec3(p01), mlntToVec3(p11), mlntToVec3(p10))
			b.nrm = append(b.nrm, mlntToVec3(n0), mlntToVec3(n0), mlntToVec3(n1), mlntToVec3(n1))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}

	if capBot && profile[0][0] > 1e-6 {
		r, y := profile[0][0], profile[0][1]
		center := math3d.Vec3{X: float32(cx), Y: float32(y), Z: float32(cz)}
		dn := math3d.Vec3{X: 0, Y: -1, Z: 0}
		for s := range segs {
			t0 := phase + 2.0*math.Pi*float64(s)/float64(segs)
			t1 := phase + 2.0*math.Pi*float64(s+1)/float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			p0 := math3d.Vec3{X: float32(cx + r*c0), Y: float32(y), Z: float32(cz + r*s0)}
			p1 := math3d.Vec3{X: float32(cx + r*c1), Y: float32(y), Z: float32(cz + r*s1)}
			base := uint32(len(b.pos))
			b.pos = append(b.pos, center, p0, p1)
			b.nrm = append(b.nrm, dn, dn, dn)
			b.uv = append(b.uv,
				math3d.Vec2{X: 0.5, Y: 0.5},
				math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)},
				math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)},
			)
			b.idx = append(b.idx, base, base+1, base+2)
		}
	}

	if capTop && profile[nProf-1][0] > 1e-6 {
		r, y := profile[nProf-1][0], profile[nProf-1][1]
		center := math3d.Vec3{X: float32(cx), Y: float32(y), Z: float32(cz)}
		up := math3d.Vec3{X: 0, Y: 1, Z: 0}
		for s := range segs {
			t0 := phase + 2.0*math.Pi*float64(s)/float64(segs)
			t1 := phase + 2.0*math.Pi*float64(s+1)/float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)
			p0 := math3d.Vec3{X: float32(cx + r*c0), Y: float32(y), Z: float32(cz + r*s0)}
			p1 := math3d.Vec3{X: float32(cx + r*c1), Y: float32(y), Z: float32(cz + r*s1)}
			base := uint32(len(b.pos))
			b.pos = append(b.pos, center, p1, p0)
			b.nrm = append(b.nrm, up, up, up)
			b.uv = append(b.uv,
				math3d.Vec2{X: 0.5, Y: 0.5},
				math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)},
				math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)},
			)
			b.idx = append(b.idx, base, base+1, base+2)
		}
	}
}

func (b *mlntMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, phase float64, capBot, capTop bool) {
	b.AddLathe(cx, cz, [][2]float64{{rBot, y0}, {rTop, y0 + h}}, segs, phase, capBot, capTop)
}

func (b *mlntMeshBuilder) AddTubeBetween(a, pEnd [3]float64, r0, r1 float64, segs int, caps bool) {
	axis := mlntVecSub(pEnd, a)
	length := mlntVecLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := mlntVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mlntVecDot(dir, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mlntVecNorm(mlntVecCross(ref, dir))
	vAxis := mlntVecNorm(mlntVecCross(dir, uAxis))

	for s := range segs {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)
		u0 := float32(float64(s) / float64(segs))
		u1 := float32(float64(s+1) / float64(segs))

		rad0 := mlntVecAdd(mlntVecScale(uAxis, c0), mlntVecScale(vAxis, s0))
		rad1 := mlntVecAdd(mlntVecScale(uAxis, c1), mlntVecScale(vAxis, s1))

		p00 := mlntVecAdd(a, mlntVecScale(rad0, r0))
		p10 := mlntVecAdd(a, mlntVecScale(rad1, r0))
		p11 := mlntVecAdd(pEnd, mlntVecScale(rad1, r1))
		p01 := mlntVecAdd(pEnd, mlntVecScale(rad0, r1))

		// Verify winding: (p10 - p00) x (p01 - p00) should point along rad0.
		faceN := mlntVecCross(mlntVecSub(p10, p00), mlntVecSub(p01, p00))
		base := uint32(len(b.pos))
		if mlntVecDot(faceN, rad0) >= 0 {
			b.pos = append(b.pos, mlntToVec3(p00), mlntToVec3(p10), mlntToVec3(p11), mlntToVec3(p01))
			b.nrm = append(b.nrm, mlntToVec3(rad0), mlntToVec3(rad1), mlntToVec3(rad1), mlntToVec3(rad0))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: 1},
				math3d.Vec2{X: u0, Y: 1},
			)
		} else {
			b.pos = append(b.pos, mlntToVec3(p00), mlntToVec3(p01), mlntToVec3(p11), mlntToVec3(p10))
			b.nrm = append(b.nrm, mlntToVec3(rad0), mlntToVec3(rad0), mlntToVec3(rad1), mlntToVec3(rad1))
			b.uv = append(b.uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: 1},
				math3d.Vec2{X: u1, Y: 1},
				math3d.Vec2{X: u1, Y: 0},
			)
		}
		b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)

		if caps {
			// Start cap (normal = -dir)
			dn := mlntVecScale(dir, -1)
			cb := uint32(len(b.pos))
			capN := mlntVecCross(mlntVecSub(p00, a), mlntVecSub(p10, a))
			if mlntVecDot(capN, dn) >= 0 {
				b.pos = append(b.pos, mlntToVec3(a), mlntToVec3(p00), mlntToVec3(p10))
			} else {
				b.pos = append(b.pos, mlntToVec3(a), mlntToVec3(p10), mlntToVec3(p00))
			}
			b.nrm = append(b.nrm, mlntToVec3(dn), mlntToVec3(dn), mlntToVec3(dn))
			b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)}, math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)})
			b.idx = append(b.idx, cb, cb+1, cb+2)

			// End cap (normal = +dir)
			ce := uint32(len(b.pos))
			endN := mlntVecCross(mlntVecSub(p01, pEnd), mlntVecSub(p11, pEnd))
			if mlntVecDot(endN, dir) >= 0 {
				b.pos = append(b.pos, mlntToVec3(pEnd), mlntToVec3(p01), mlntToVec3(p11))
			} else {
				b.pos = append(b.pos, mlntToVec3(pEnd), mlntToVec3(p11), mlntToVec3(p01))
			}
			b.nrm = append(b.nrm, mlntToVec3(dir), mlntToVec3(dir), mlntToVec3(dir))
			b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: float32(0.5 + 0.5*c0), Y: float32(0.5 + 0.5*s0)}, math3d.Vec2{X: float32(0.5 + 0.5*c1), Y: float32(0.5 + 0.5*s1)})
			b.idx = append(b.idx, ce, ce+1, ce+2)
		}
	}
}

func (b *mlntMeshBuilder) AddPolylineTube(pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.AddTubeBetween(pts[i], pts[i+1], radius, radius, segs, i == 0 || i == len(pts)-2)
	}
}

func (b *mlntMeshBuilder) AddTorusArc(center [3]float64, majorR, minorR, startA, endA float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := mlntVecAdd(center, mlntRotEuler(lp, rx, ry, rz))
		n := mlntVecNorm(mlntRotEuler(ln, rx, ry, rz))
		return p, n
	}
	for i := range majorSegs {
		u0 := startA + (endA-startA)*float64(i)/float64(majorSegs)
		u1 := startA + (endA-startA)*float64(i+1)/float64(majorSegs)
		tu0 := float32(float64(i) / float64(majorSegs))
		tu1 := float32(float64(i+1) / float64(majorSegs))
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			tv0 := float32(float64(j) / float64(minorSegs))
			tv1 := float32(float64(j+1) / float64(minorSegs))

			p00, n00 := ptAndNrm(u0, v0)
			p10, n10 := ptAndNrm(u1, v0)
			p11, n11 := ptAndNrm(u1, v1)
			p01, n01 := ptAndNrm(u0, v1)

			// Check outward winding against n00.
			fn := mlntVecCross(mlntVecSub(p01, p00), mlntVecSub(p11, p00))
			base := uint32(len(b.pos))
			if mlntVecDot(fn, n00) >= 0 {
				b.pos = append(b.pos, mlntToVec3(p00), mlntToVec3(p01), mlntToVec3(p11), mlntToVec3(p10))
				b.nrm = append(b.nrm, mlntToVec3(n00), mlntToVec3(n01), mlntToVec3(n11), mlntToVec3(n10))
				b.uv = append(b.uv,
					math3d.Vec2{X: tu0, Y: tv0},
					math3d.Vec2{X: tu0, Y: tv1},
					math3d.Vec2{X: tu1, Y: tv1},
					math3d.Vec2{X: tu1, Y: tv0},
				)
			} else {
				b.pos = append(b.pos, mlntToVec3(p00), mlntToVec3(p10), mlntToVec3(p11), mlntToVec3(p01))
				b.nrm = append(b.nrm, mlntToVec3(n00), mlntToVec3(n10), mlntToVec3(n11), mlntToVec3(n01))
				b.uv = append(b.uv,
					math3d.Vec2{X: tu0, Y: tv0},
					math3d.Vec2{X: tu1, Y: tv0},
					math3d.Vec2{X: tu1, Y: tv1},
					math3d.Vec2{X: tu0, Y: tv1},
				)
			}
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *mlntMeshBuilder) AddEllipsoid(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 3 {
		return
	}
	ptAndNrm := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{
			center[0] + rx*sp*ct,
			center[1] + ry*cp,
			center[2] + rz*sp*st,
		}
		n := mlntVecNorm([3]float64{sp * ct / rx, cp / ry, sp * st / rz})
		return p, n
	}
	for r := range rings {
		p0 := math.Pi * float64(r) / float64(rings)
		p1 := math.Pi * float64(r+1) / float64(rings)
		v0 := float32(float64(r) / float64(rings))
		v1 := float32(float64(r+1) / float64(rings))
		for s := range segs {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float32(float64(s) / float64(segs))
			u1 := float32(float64(s+1) / float64(segs))

			a, na := ptAndNrm(p0, t0)
			bPt, nb := ptAndNrm(p1, t0)
			c, nc := ptAndNrm(p1, t1)
			d, nd := ptAndNrm(p0, t1)

			if r == 0 {
				// North pole cap: (a, c, bPt) or check outward
				fn := mlntVecCross(mlntVecSub(c, a), mlntVecSub(bPt, a))
				base := uint32(len(b.pos))
				if mlntVecDot(fn, nb) >= 0 {
					b.pos = append(b.pos, mlntToVec3(a), mlntToVec3(c), mlntToVec3(bPt))
					b.nrm = append(b.nrm, mlntToVec3(na), mlntToVec3(nc), mlntToVec3(nb))
					b.uv = append(b.uv, math3d.Vec2{X: (u0 + u1) * 0.5, Y: v0}, math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1})
				} else {
					b.pos = append(b.pos, mlntToVec3(a), mlntToVec3(bPt), mlntToVec3(c))
					b.nrm = append(b.nrm, mlntToVec3(na), mlntToVec3(nb), mlntToVec3(nc))
					b.uv = append(b.uv, math3d.Vec2{X: (u0 + u1) * 0.5, Y: v0}, math3d.Vec2{X: u0, Y: v1}, math3d.Vec2{X: u1, Y: v1})
				}
				b.idx = append(b.idx, base, base+1, base+2)
				continue
			}
			if r == rings-1 {
				fn := mlntVecCross(mlntVecSub(bPt, a), mlntVecSub(d, a))
				base := uint32(len(b.pos))
				if mlntVecDot(fn, na) >= 0 {
					b.pos = append(b.pos, mlntToVec3(a), mlntToVec3(bPt), mlntToVec3(d))
					b.nrm = append(b.nrm, mlntToVec3(na), mlntToVec3(nb), mlntToVec3(nd))
					b.uv = append(b.uv, math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: (u0 + u1) * 0.5, Y: v1}, math3d.Vec2{X: u1, Y: v0})
				} else {
					b.pos = append(b.pos, mlntToVec3(a), mlntToVec3(d), mlntToVec3(bPt))
					b.nrm = append(b.nrm, mlntToVec3(na), mlntToVec3(nd), mlntToVec3(nb))
					b.uv = append(b.uv, math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v0}, math3d.Vec2{X: (u0 + u1) * 0.5, Y: v1})
				}
				b.idx = append(b.idx, base, base+1, base+2)
				continue
			}
			fn := mlntVecCross(mlntVecSub(bPt, a), mlntVecSub(c, a))
			base := uint32(len(b.pos))
			if mlntVecDot(fn, na) >= 0 {
				b.pos = append(b.pos, mlntToVec3(a), mlntToVec3(bPt), mlntToVec3(c), mlntToVec3(d))
				b.nrm = append(b.nrm, mlntToVec3(na), mlntToVec3(nb), mlntToVec3(nc), mlntToVec3(nd))
				b.uv = append(b.uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
			} else {
				b.pos = append(b.pos, mlntToVec3(a), mlntToVec3(d), mlntToVec3(c), mlntToVec3(bPt))
				b.nrm = append(b.nrm, mlntToVec3(na), mlntToVec3(nd), mlntToVec3(nc), mlntToVec3(nb))
				b.uv = append(b.uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
			}
			b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *mlntMeshBuilder) ScaleAndGround(scale, shiftY float64) {
	for i := range b.pos {
		b.pos[i].X = float32(float64(b.pos[i].X) * scale)
		b.pos[i].Y = float32((float64(b.pos[i].Y) + shiftY) * scale)
		b.pos[i].Z = float32(float64(b.pos[i].Z) * scale)
	}
}

func mlntSetBoundsY(bs *mlntBuilderSet) (float64, float64) {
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

func mlntComputeTangents(m *render3d.Mesh) {
	if n := len(m.Positions); n > 0 && len(m.Normals) == n && len(m.UVs) == n && authorcore.GenerateGLTFAwareTangents(m) == nil {
		return
	}
	n := len(m.Positions)
	if n == 0 || len(m.UVs) != n || len(m.Normals) != n {
		return
	}
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		uv0, uv1, uv2 := m.UVs[i0], m.UVs[i1], m.UVs[i2]

		x1, y1, z1 := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		x2, y2, z2 := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		s1, t1 := float64(uv1.X-uv0.X), float64(uv1.Y-uv0.Y)
		s2, t2 := float64(uv2.X-uv0.X), float64(uv2.Y-uv0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, vi := range []uint32{i0, i1, i2} {
			tan1[vi] = mlntVecAdd(tan1[vi], sdir)
			tan2[vi] = mlntVecAdd(tan2[vi], tdir)
		}
	}

	m.Tangents = make([]math3d.Vec4, n)
	for i := range n {
		nrm := mlntVecNorm([3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)})
		t := tan1[i]
		t = mlntVecSub(t, mlntVecScale(nrm, mlntVecDot(nrm, t)))
		if mlntVecLen(t) < 1e-8 {
			ref := [3]float64{1, 0, 0}
			if math.Abs(mlntVecDot(nrm, ref)) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			t = mlntVecNorm(mlntVecCross(ref, nrm))
			m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: 1}
			continue
		}
		t = mlntVecNorm(t)
		w := float32(1)
		if mlntVecDot(mlntVecCross(nrm, t), tan2[i]) < 0 {
			w = -1
		}
		m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: w}
	}
}

// -----------------------------------------------------------------------------
// Style 1: medieval — Hexagonal wrought-iron RPG lantern
// -----------------------------------------------------------------------------

func mlntBuildMedieval(bs *mlntBuilderSet, handle bool, rng *mlntRNG) {
	// Canonical unscaled height ~ 0.42m (scaled accurately to target height afterwards).
	flare := rng.RangeF(0.96, 1.05)

	// Stepped hexagonal forged-iron base.
	baseProfile := [][2]float64{
		{0.088 * flare, 0.000},
		{0.092 * flare, 0.012},
		{0.080 * flare, 0.022},
		{0.076 * flare, 0.036},
		{0.068 * flare, 0.048},
	}
	bs.frame.AddLathe(0, 0, baseProfile, 6, 0, true, true)

	// Lower candle plate accent inside base.
	bs.accent.AddCylinder(0, 0.048, 0, 0.042, 0.036, 0.016, 10, 0, false, true)

	// Glowing hexagonal amber glass chamber (tapers slightly outward toward the top).
	glassBotY := 0.050
	glassTopY := 0.240
	rGlassBot := 0.056 * flare
	rGlassTop := 0.068 * flare
	bs.glow.AddLathe(0, 0, [][2]float64{
		{rGlassBot, glassBotY},
		{rGlassTop, glassTopY},
	}, 6, 0, true, true)

	// 6 vertical corner cage bars with top & bottom collar rings and mid guard ring.
	for i := range 6 {
		a := 2.0 * math.Pi * float64(i) / 6.0
		ca, sa := math.Cos(a), math.Sin(a)
		pBot := [3]float64{(rGlassBot + 0.009) * ca, glassBotY - 0.004, (rGlassBot + 0.009) * sa}
		pTop := [3]float64{(rGlassTop + 0.009) * ca, glassTopY + 0.004, (rGlassTop + 0.009) * sa}
		bs.frame.AddTubeBetween(pBot, pTop, 0.0065, 0.0065, 6, true)

		// Small brass/iron corner rivets at top and bottom of each cage bar.
		bs.accent.AddEllipsoid([3]float64{(rGlassBot + 0.012) * ca, glassBotY + 0.008, (rGlassBot + 0.012) * sa}, 0.006, 0.006, 0.006, 4, 6)
		bs.accent.AddEllipsoid([3]float64{(rGlassTop + 0.012) * ca, glassTopY - 0.008, (rGlassTop + 0.012) * sa}, 0.006, 0.006, 0.006, 4, 6)
	}

	// Mid horizontal protective iron band around cage.
	midY := 0.5 * (glassBotY + glassTopY)
	midR := 0.5*(rGlassBot+rGlassTop) + 0.010
	bs.frame.AddTorusArc([3]float64{0, midY, 0}, midR, 0.0045, 0, 2.0*math.Pi, 12, 6, 0, 0, 0)

	// Pitched hexagonal vent hood and chimney cap.
	hoodProfile := [][2]float64{
		{0.082 * flare, 0.236},
		{0.094 * flare, 0.246},
		{0.088 * flare, 0.258},
		{0.056 * flare, 0.305},
		{0.036 * flare, 0.320},
		{0.038 * flare, 0.342},
		{0.022 * flare, 0.356},
		{0.006, 0.365},
	}
	bs.frame.AddLathe(0, 0, hoodProfile, 6, 0, true, true)

	// Accent vent ring under chimney top.
	bs.accent.AddTorusArc([3]float64{0, 0.332, 0}, 0.039*flare, 0.0045, 0, 2.0*math.Pi, 12, 6, 0, 0, 0)

	if handle {
		// Forged bail ring mounted vertically atop the chimney finial.
		bs.accent.AddTorusArc([3]float64{0, 0.392, 0}, 0.028, 0.0055, 0, 2.0*math.Pi, 16, 6, math.Pi/2, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Style 2: paper — East-Asian ribbed festival paper lantern (chochin)
// -----------------------------------------------------------------------------

func mlntBuildPaper(bs *mlntBuilderSet, handle bool, rng *mlntRNG) {
	sway := rng.RangeF(-0.006, 0.006)

	// Hanging silk tassel at the bottom (starts at y = 0).
	bs.accent.AddLathe(sway*0.5, 0, [][2]float64{
		{0.016, 0.000},
		{0.013, 0.035},
		{0.007, 0.068},
		{0.011, 0.078},
		{0.005, 0.090},
	}, 10, 0, true, true)
	// Cord connecting tassel to bottom collar.
	bs.accent.AddTubeBetween([3]float64{sway * 0.5, 0.085, 0}, [3]float64{0, 0.115, 0}, 0.0035, 0.0035, 6, false)

	// Bottom dark lacquered wood collar.
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.056, 0.112},
		{0.062, 0.120},
		{0.062, 0.132},
		{0.058, 0.138},
	}, 16, 0, true, true)

	// Ribbed ovoid glowing paper body (chochin ribs via cosine modulation).
	bodyBot := 0.136
	bodyTop := 0.348
	bodySegs := 28
	ribCount := 7.0
	profile := make([][2]float64, bodySegs+1)
	for i := 0; i <= bodySegs; i++ {
		t := float64(i) / float64(bodySegs)
		y := bodyBot + t*(bodyTop-bodyBot)
		// Smooth ovoid envelope from collar radius to belly radius.
		belly := math.Sin(t * math.Pi)
		baseR := 0.056 + 0.066*math.Pow(belly, 0.72)
		rib := 0.0045 * math.Abs(math.Sin(t*math.Pi*ribCount)) * (0.35 + 0.65*belly)
		profile[i] = [2]float64{baseR + rib, y}
	}
	bs.glow.AddLathe(0, 0, profile, 18, 0, false, false)

	// Dark bamboo rib rings accentuating the paper grooves.
	for r := 1; r < int(ribCount); r++ {
		t := float64(r) / ribCount
		y := bodyBot + t*(bodyTop-bodyBot)
		belly := math.Sin(t * math.Pi)
		rad := 0.056 + 0.066*math.Pow(belly, 0.72) + 0.001
		bs.frame.AddTorusArc([3]float64{0, y, 0}, rad, 0.0022, 0, 2.0*math.Pi, 18, 5, 0, 0, 0)
	}

	// Top dark lacquered wood collar.
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.058, 0.346},
		{0.064, 0.352},
		{0.064, 0.366},
		{0.056, 0.374},
		{0.022, 0.378},
	}, 16, 0, true, true)

	if handle {
		// Wire bail arch & top hanging hook.
		bs.accent.AddTorusArc([3]float64{0, 0.376, 0}, 0.044, 0.0038, 0, math.Pi, 12, 6, -math.Pi/2, 0, 0)
		bs.accent.AddTorusArc([3]float64{0, 0.428, 0}, 0.012, 0.0035, 0, 2.0*math.Pi, 10, 5, math.Pi/2, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Style 3: stone — Traditional Japanese stone garden lantern (toro)
// -----------------------------------------------------------------------------

func mlntBuildStone(bs *mlntBuilderSet, handle bool, rng *mlntRNG) {
	// Canonical unscaled height ~ 1.4m.
	roofScale := rng.RangeF(0.96, 1.04)

	// Stepped hexagonal stone pedestal base (kiso).
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.26, 0.00},
		{0.25, 0.08},
		{0.21, 0.10},
		{0.19, 0.16},
		{0.14, 0.20},
	}, 6, 0, true, true)

	// Carved cylindrical stone pillar (sao) with central decorative ring.
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.115, 0.19},
		{0.095, 0.26},
		{0.092, 0.46},
		{0.106, 0.49},
		{0.106, 0.52},
		{0.092, 0.55},
		{0.096, 0.74},
		{0.115, 0.78},
	}, 12, 0, true, true)

	// Middle platform (chudai) supporting the fire-box.
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.13, 0.77},
		{0.21, 0.84},
		{0.23, 0.89},
		{0.21, 0.92},
	}, 6, 0, true, true)

	// Fire-box chamber (hibukuro): 6 corner stone posts around glowing inner flame core.
	fbBot := 0.91
	fbTop := 1.12
	for i := range 6 {
		a := 2.0 * math.Pi * float64(i) / 6.0
		ca, sa := math.Cos(a), math.Sin(a)
		bs.frame.AddTubeBetween(
			[3]float64{0.165 * ca, fbBot, 0.165 * sa},
			[3]float64{0.165 * ca, fbTop, 0.165 * sa},
			0.024, 0.024, 6, true,
		)
	}
	// Recessed stone window sill & lintel trim.
	bs.accent.AddLathe(0, 0, [][2]float64{
		{0.155, fbBot},
		{0.155, fbBot + 0.025},
	}, 6, 0, true, true)
	bs.accent.AddLathe(0, 0, [][2]float64{
		{0.155, fbTop - 0.025},
		{0.155, fbTop},
	}, 6, 0, true, true)

	// Glowing inner paper/flame core inside fire-box.
	bs.glow.AddLathe(0, 0, [][2]float64{
		{0.110, fbBot + 0.020},
		{0.115, 0.5 * (fbBot + fbTop)},
		{0.105, fbTop - 0.020},
	}, 6, 0, true, true)

	// Wide flared curved stone pagoda roof (kasa).
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.19 * roofScale, 1.11},
		{0.34 * roofScale, 1.13},
		{0.36 * roofScale, 1.16},
		{0.28 * roofScale, 1.22},
		{0.18 * roofScale, 1.29},
		{0.09 * roofScale, 1.34},
		{0.05 * roofScale, 1.36},
	}, 6, 0, true, true)

	if handle {
		// Traditional lotus-bud finial jewel (hoju) + bronze temple ring at apex.
		bs.accent.AddLathe(0, 0, [][2]float64{
			{0.055, 1.355},
			{0.068, 1.375},
			{0.048, 1.405},
			{0.036, 1.430},
			{0.018, 1.455},
			{0.002, 1.475},
		}, 10, 0, true, true)
		bs.accent.AddTorusArc([3]float64{0, 1.490, 0}, 0.022, 0.0055, 0, 2.0*math.Pi, 12, 6, math.Pi/2, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Style 4: hurricane — Vintage brass/tin oil hurricane camp lantern
// -----------------------------------------------------------------------------

func mlntBuildHurricane(bs *mlntBuilderSet, handle bool, rng *mlntRNG) {
	globeBulge := rng.RangeF(0.96, 1.05)

	// Round fuel reservoir tank with rolled bottom lip and filler cap.
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.088, 0.000},
		{0.094, 0.008},
		{0.092, 0.036},
		{0.084, 0.066},
		{0.064, 0.084},
		{0.054, 0.094},
	}, 18, 0, true, true)

	// Side fuel filler cap on tank shoulder.
	bs.accent.AddCylinder(0.062, 0.072, 0.032, 0.011, 0.010, 0.016, 8, 0, true, true)

	// Burner collar & wick adjuster knob.
	bs.accent.AddLathe(0, 0, [][2]float64{
		{0.054, 0.092},
		{0.058, 0.104},
		{0.046, 0.118},
	}, 16, 0, true, true)
	bs.accent.AddTubeBetween([3]float64{0.048, 0.106, 0}, [3]float64{0.080, 0.106, 0}, 0.004, 0.004, 6, true)
	bs.accent.AddEllipsoid([3]float64{0.082, 0.106, 0}, 0.007, 0.011, 0.011, 5, 8)

	// Curved bulbous hurricane glass globe (glowing core).
	bs.glow.AddLathe(0, 0, [][2]float64{
		{0.044, 0.116},
		{0.056 * globeBulge, 0.145},
		{0.064 * globeBulge, 0.180},
		{0.060 * globeBulge, 0.215},
		{0.046, 0.244},
		{0.040, 0.258},
	}, 18, 0, true, true)

	// Upper chimney hood and dome vent cap.
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.048, 0.254},
		{0.066, 0.264},
		{0.060, 0.274},
		{0.044, 0.296},
		{0.038, 0.322},
		{0.048, 0.334},
		{0.036, 0.348},
		{0.014, 0.358},
	}, 16, 0, true, true)

	// Twin side curved air return tubes (signature hurricane lamp silhouette).
	for _, sx := range []float64{-1, 1} {
		pts := [][3]float64{
			{sx * 0.082, 0.056, 0},
			{sx * 0.102, 0.082, 0},
			{sx * 0.106, 0.180, 0},
			{sx * 0.098, 0.270, 0},
			{sx * 0.072, 0.304, 0},
			{sx * 0.042, 0.312, 0},
		}
		bs.frame.AddPolylineTube(pts, 0.0085, 8)
	}

	if handle {
		// Wire carrying bail arch anchored to upper air-tube shoulders + top loop.
		bailPts := [][3]float64{
			{-0.098, 0.270, 0},
			{-0.106, 0.335, 0},
			{-0.072, 0.392, 0},
			{0.000, 0.415, 0},
			{0.072, 0.392, 0},
			{0.106, 0.335, 0},
			{0.098, 0.270, 0},
		}
		bs.accent.AddPolylineTube(bailPts, 0.0045, 6)
		bs.accent.AddTorusArc([3]float64{0, 0.372, 0}, 0.016, 0.004, 0, 2.0*math.Pi, 12, 5, math.Pi/2, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Style 5: wall — Dungeon wall-mounted scroll bracket with hanging cage lantern
// -----------------------------------------------------------------------------

func mlntBuildWall(bs *mlntBuilderSet, handle bool, rng *mlntRNG) {
	bracketLen := 0.22 + rng.RangeF(-0.01, 0.015)

	// Wall mounting backplate at Z = -bracketLen (vertical forged iron plate).
	plateZ := -bracketLen
	bs.frame.AddBox(-0.036, 0.12, plateZ-0.014, 0.036, 0.40, plateZ)
	// Decorative iron rivets on backplate.
	for _, ry := range []float64{0.155, 0.365} {
		bs.accent.AddEllipsoid([3]float64{0, ry, plateZ + 0.003}, 0.009, 0.009, 0.007, 4, 8)
	}

	// Horizontal cantilevered iron bracket arm extending from backplate to Z = 0.
	armY := 0.355
	bs.frame.AddBox(-0.011, armY-0.011, plateZ, 0.011, armY+0.011, 0.025)

	// Curved S-scroll wrought-iron brace under the bracket arm.
	bracePts := [][3]float64{
		{0, 0.165, plateZ},
		{0, 0.215, plateZ + 0.045},
		{0, 0.285, plateZ + 0.105},
		{0, 0.335, plateZ + 0.160},
		{0, armY, -0.025},
	}
	bs.frame.AddPolylineTube(bracePts, 0.008, 6)
	// Decorative lower spiral curl on scroll brace.
	bs.accent.AddTorusArc([3]float64{0, 0.235, plateZ + 0.032}, 0.022, 0.005, 0, 1.65*math.Pi, 12, 5, 0, 0, math.Pi/2)

	// Suspended square dungeon iron cage lantern centered at X=0, Z=0.
	// Stepped square base (4-sided lathe rotated 45 deg).
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.020, 0.000},
		{0.068, 0.018},
		{0.078, 0.032},
		{0.072, 0.044},
	}, 4, math.Pi/4, true, true)

	// Glowing square glass core.
	glassBot := 0.044
	glassTop := 0.205
	bs.glow.AddLathe(0, 0, [][2]float64{
		{0.054, glassBot},
		{0.066, glassTop},
	}, 4, math.Pi/4, true, true)

	// 4 wrought-iron corner cage bars.
	for i := range 4 {
		a := math.Pi/4 + 2.0*math.Pi*float64(i)/4.0
		ca, sa := math.Cos(a), math.Sin(a)
		bs.frame.AddTubeBetween(
			[3]float64{0.066 * ca, glassBot - 0.004, 0.066 * sa},
			[3]float64{0.078 * ca, glassTop + 0.004, 0.078 * sa},
			0.007, 0.007, 6, true,
		)
	}

	// Pyramid hood cap.
	bs.frame.AddLathe(0, 0, [][2]float64{
		{0.092, 0.202},
		{0.096, 0.214},
		{0.062, 0.254},
		{0.032, 0.274},
		{0.012, 0.286},
	}, 4, math.Pi/4, true, true)

	if handle {
		// Suspension chain links & hook connecting lantern apex to bracket arm.
		bs.accent.AddTorusArc([3]float64{0, 0.298, 0}, 0.014, 0.0045, 0, 2.0*math.Pi, 12, 5, math.Pi/2, 0, 0)
		bs.accent.AddTorusArc([3]float64{0, 0.320, 0}, 0.014, 0.0045, 0, 2.0*math.Pi, 12, 5, math.Pi/2, math.Pi/2, 0)
		bs.accent.AddTorusArc([3]float64{0, 0.340, 0}, 0.014, 0.0045, 0, 2.0*math.Pi, 12, 5, math.Pi/2, 0, 0)
	}
}

// BuildMeshLantern builds a deterministic procedural lantern grounded at Y = 0
// with outward unit normals, clean UVs, tangents, and multi-material PBR slots.
func BuildMeshLantern(opts MeshLanternOptions) (*scenemodel.Built, MeshLanternReport, error) {
	cfg, err := mlntNormalizeOptions(opts)
	if err != nil {
		return nil, MeshLanternReport{}, err
	}

	rng := mlntNewRNG(cfg.seed)
	var bs mlntBuilderSet

	switch cfg.style {
	case MeshLanternMedieval:
		mlntBuildMedieval(&bs, cfg.handle, rng)
	case MeshLanternPaper:
		mlntBuildPaper(&bs, cfg.handle, rng)
	case MeshLanternStone:
		mlntBuildStone(&bs, cfg.handle, rng)
	case MeshLanternHurricane:
		mlntBuildHurricane(&bs, cfg.handle, rng)
	case MeshLanternWall:
		mlntBuildWall(&bs, cfg.handle, rng)
	}

	minY, maxY := mlntSetBoundsY(&bs)
	rawH := maxY - minY
	if math.IsInf(rawH, 0) || rawH <= 1e-9 {
		return nil, MeshLanternReport{}, fmt.Errorf("gen mesh lantern: style %q produced degenerate geometry", cfg.style)
	}
	scale := cfg.height / rawH
	shiftY := -minY
	for _, b := range bs.AllBuilders() {
		b.ScaleAndGround(scale, shiftY)
	}

	// Style-tuned PBR parameters for frame, accent, and glowing core.
	var (
		frameMetal, frameRough   float32
		accentColor              math3d.Vec4
		accentMetal, accentRough float32
		glowRough                float32
		emissiveStrength         float32
	)
	switch cfg.style {
	case MeshLanternPaper:
		frameMetal, frameRough = 0.05, 0.62
		accentColor = math3d.Vec4{X: 0.45, Y: 0.06, Z: 0.05, W: 1.0} // crimson silk tassel & brass wire
		accentMetal, accentRough = 0.12, 0.72
		glowRough = 0.78
		emissiveStrength = 2.2
	case MeshLanternStone:
		frameMetal, frameRough = 0.00, 0.88
		accentColor = math3d.Vec4{X: cfg.frameLin[0] * 0.72, Y: cfg.frameLin[1] * 0.72, Z: cfg.frameLin[2] * 0.70, W: 1.0}
		accentMetal, accentRough = 0.08, 0.82
		glowRough = 0.65
		emissiveStrength = 2.6
	case MeshLanternHurricane:
		frameMetal, frameRough = 0.88, 0.34
		accentColor = math3d.Vec4{X: cfg.frameLin[0] * 1.15, Y: cfg.frameLin[1] * 1.05, Z: cfg.frameLin[2] * 0.75, W: 1.0}
		accentMetal, accentRough = 0.92, 0.28
		glowRough = 0.16
		emissiveStrength = 3.0
	default: // medieval, wall
		frameMetal, frameRough = 0.85, 0.45
		accentColor = math3d.Vec4{X: 0.42, Y: 0.30, Z: 0.14, W: 1.0} // aged bronze rivets/ring
		accentMetal, accentRough = 0.88, 0.36
		glowRough = 0.18
		emissiveStrength = 2.8
	}

	glowBase := math3d.Vec4{X: cfg.glowLin[0], Y: cfg.glowLin[1], Z: cfg.glowLin[2], W: 1.0}
	glowEmissive := math3d.Vec3{
		X: cfg.glowLin[0] * emissiveStrength,
		Y: cfg.glowLin[1] * emissiveStrength,
		Z: cfg.glowLin[2] * emissiveStrength,
	}
	if !cfg.lit {
		glowBase = math3d.Vec4{
			X: cfg.glowLin[0] * 0.16,
			Y: cfg.glowLin[1] * 0.16,
			Z: cfg.glowLin[2] * 0.16,
			W: 1.0,
		}
		glowEmissive = math3d.Vec3{}
		glowRough = min(glowRough+0.18, 0.95)
	}

	type mlntMatSlot struct {
		name      string
		builder   *mlntMeshBuilder
		color     math3d.Vec4
		metallic  float32
		roughness float32
		emissive  math3d.Vec3
	}

	slots := []mlntMatSlot{
		{
			name:      "lantern_frame",
			builder:   &bs.frame,
			color:     math3d.Vec4{X: cfg.frameLin[0], Y: cfg.frameLin[1], Z: cfg.frameLin[2], W: 1.0},
			metallic:  frameMetal,
			roughness: frameRough,
		},
		{
			name:      "lantern_accent",
			builder:   &bs.accent,
			color:     accentColor,
			metallic:  accentMetal,
			roughness: accentRough,
		},
		{
			name:      "lantern_glow",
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
		mlntComputeTangents(&mesh)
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

	nodeName := "mesh_lantern_" + string(cfg.style)
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshLanternReport{}, err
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

	report := MeshLanternReport{
		Style:       cfg.style,
		Height:      bounds.Max[1] - bounds.Min[1],
		Lit:         cfg.lit,
		Handle:      cfg.handle,
		FrameColor:  cfg.frameHex,
		GlowColor:   cfg.glowHex,
		Seed:        cfg.seed,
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

// WriteMeshLanternGLB generates a procedural lantern and writes it as a binary glTF (.glb) file.
func WriteMeshLanternGLB(outPath string, opts MeshLanternOptions) (MeshLanternReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshLanternReport{}, fmt.Errorf("gen mesh lantern: output path is empty")
	}
	built, report, err := BuildMeshLantern(opts)
	if err != nil {
		return MeshLanternReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshLanternReport{}, fmt.Errorf("gen mesh lantern: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshLanternReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshLanternReport{}, err
	}
	report.Output = outPath
	return report, nil
}
