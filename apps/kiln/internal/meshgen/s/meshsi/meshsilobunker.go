package meshsi

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mslbnStyleICBM    = "icbm"
	mslbnStylePillbox = "pillbox"
	mslbnStyleOrbital = "orbital"

	mslbnMatConcrete  = "concrete"
	mslbnMatWeathered = "weathered"
	mslbnMatOlive     = "olive"
	mslbnMatArctic    = "arctic"
	mslbnMatTitanium  = "titanium"

	mslbnDefaultStyle    = mslbnStyleICBM
	mslbnDefaultMaterial = mslbnMatConcrete
	mslbnDefaultOpen     = 0.35
	mslbnDefaultLit      = true
	mslbnDefaultSeed     = int64(1)

	mslbnMinWidth  = 6.0
	mslbnMaxWidth  = 60.0
	mslbnMinDepth  = 6.0
	mslbnMaxDepth  = 80.0
	mslbnMinHeight = 2.0
	mslbnMaxHeight = 24.0
)

var MeshsilobunkerCommand = &clikit.Command{
	Name:    "meshsilobunker",
	Summary: "Generate procedural missile silo and underground bunker hatch GLBs (icbm, pillbox, orbital)",
	Define:  mslbnDefine,
}

type mslbnOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Material string
	Seed     int64
}

type mslbnReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mslbnResult struct {
	clikit.Result
	mslbnReport
}

func mslbnValidStyle(s string) bool {
	switch s {
	case mslbnStyleICBM, mslbnStylePillbox, mslbnStyleOrbital:
		return true
	default:
		return false
	}
}

func mslbnValidMaterial(m string) bool {
	switch m {
	case mslbnMatConcrete, mslbnMatWeathered, mslbnMatOlive, mslbnMatArctic, mslbnMatTitanium:
		return true
	default:
		return false
	}
}

func mslbnStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case mslbnStylePillbox:
		return 14.0, 16.0, 4.8
	case mslbnStyleOrbital:
		return 20.0, 20.0, 5.5
	default: // icbm
		return 18.0, 22.0, 4.2
	}
}

func mslbnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		open     float64
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mslbnDefaultStyle, "silo bunker `style`: icbm, pillbox, or orbital; kiln gen mesh bunker is the full version of pillbox")
	fs.Float64Var(&width, "width", 0, "overall apron `width` in meters (0 uses style default; 6.0..60.0)")
	fs.Float64Var(&depth, "depth", 0, "overall apron `depth` in meters (0 uses style default; 6.0..80.0)")
	fs.Float64Var(&height, "height", 0, "superstructure `height` in meters (0 uses style default; 2.0..24.0)")
	fs.Float64Var(&open, "open", mslbnDefaultOpen, "blast door opening `fraction` in [0.0, 1.0] (0 = sealed, 1 = fully open)")
	fs.BoolVar(&lit, "lit", mslbnDefaultLit, "enable emissive perimeter warning strobe lights and interior shaft illumination")
	fs.StringVar(&material, "material", mslbnDefaultMaterial, "material `preset`: concrete, weathered, olive, arctic, or titanium")
	fs.Int64Var(&seed, "seed", mslbnDefaultSeed, "deterministic PRNG `seed` for conduit, bollard, and hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh silobunker takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh silobunker needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mslbnValidStyle(styleNorm) {
			return clikit.Usagef("-style must be icbm, pillbox, or orbital, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mslbnValidMaterial(matNorm) {
			return clikit.Usagef("-material must be concrete, weathered, olive, arctic, or titanium, got %q", material)
		}

		defW, defD, defH := mslbnStyleDefaults(styleNorm)
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < mslbnMinWidth || width > mslbnMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mslbnMinWidth, mslbnMaxWidth, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < mslbnMinDepth || depth > mslbnMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mslbnMinDepth, mslbnMaxDepth, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < mslbnMinHeight || height > mslbnMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mslbnMinHeight, mslbnMaxHeight, height)
		}

		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0.0 || open > 1.0 {
			return clikit.Usagef("-open must be finite and in [0.0, 1.0], got %v", open)
		}

		opts := mslbnOptions{
			Style:    styleNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     open,
			Lit:      lit,
			Material: matNorm,
			Seed:     seed,
		}

		rep, err := mslbnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mslbnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsilobunker"},
			mslbnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mslbnRNG struct {
	state uint64
}

func mslbnNewRNG(seed int64) *mslbnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mslbnRNG{state: s}
}

func (r *mslbnRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mslbnRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mslbnRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mslbnTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mslbnIdentity() mslbnTransform {
	return mslbnTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mslbnTranslate(x, y, z float64) mslbnTransform {
	t := mslbnIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mslbnRotX(rad float64) mslbnTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mslbnTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mslbnRotY(rad float64) mslbnTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mslbnTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mslbnRotZ(rad float64) mslbnTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mslbnTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mslbnTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mslbnTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mslbnTransform) then(local mslbnTransform) mslbnTransform {
	return mslbnTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mslbnTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mslbnTransform) normal(x, y, z float64) math3d.Vec3 {
	v := t.vec(x, y, z)
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / n
	return math3d.Vec3{X: float32(v[0] * inv), Y: float32(v[1] * inv), Z: float32(v[2] * inv)}
}

// -----------------------------------------------------------------------------
// Submesh accumulator & primitive builders
// -----------------------------------------------------------------------------

type mslbnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mslbnBuckets struct {
	concrete      *mslbnSubmesh
	steel         *mslbnSubmesh
	door          *mslbnSubmesh
	hydraulic     *mslbnSubmesh
	hazard        *mslbnSubmesh
	missile       *mslbnSubmesh
	strobe        *mslbnSubmesh
	interiorLight *mslbnSubmesh
}

func mslbnNewBuckets() *mslbnBuckets {
	return &mslbnBuckets{
		concrete:      &mslbnSubmesh{},
		steel:         &mslbnSubmesh{},
		door:          &mslbnSubmesh{},
		hydraulic:     &mslbnSubmesh{},
		hazard:        &mslbnSubmesh{},
		missile:       &mslbnSubmesh{},
		strobe:        &mslbnSubmesh{},
		interiorLight: &mslbnSubmesh{},
	}
}

func (b *mslbnBuckets) all() []*mslbnSubmesh {
	return []*mslbnSubmesh{
		b.concrete, b.steel, b.door, b.hydraulic,
		b.hazard, b.missile, b.strobe, b.interiorLight,
	}
}

func (m *mslbnSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func mslbnFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
	ux, uy, uz := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
	vx, vy, vz := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / l
	return math3d.Vec3{X: float32(nx * inv), Y: float32(ny * inv), Z: float32(nz * inv)}
}

func (m *mslbnSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mslbnSubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mslbnFaceNormal(p0, p1, p2)
	m.addQuad(p0, p1, p2, p3, n, u0, v0, u1, v1)
}

func (m *mslbnSubmesh) addTriAuto(p0, p1, p2 math3d.Vec3, u0, v0, u1, v1, u2, v2 float32) {
	n := mslbnFaceNormal(p0, p1, p2)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mslbnSubmesh) addBox(t mslbnTransform, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	uX, uY, uZ := float32(sx), float32(sy), float32(sz)

	// +Z face
	m.addQuad(
		t.point(-hx, -hy, hz), t.point(hx, -hy, hz),
		t.point(hx, hy, hz), t.point(-hx, hy, hz),
		t.normal(0, 0, 1), 0, 0, uX, uY,
	)
	// -Z face
	m.addQuad(
		t.point(hx, -hy, -hz), t.point(-hx, -hy, -hz),
		t.point(-hx, hy, -hz), t.point(hx, hy, -hz),
		t.normal(0, 0, -1), 0, 0, uX, uY,
	)
	// +X face
	m.addQuad(
		t.point(hx, -hy, hz), t.point(hx, -hy, -hz),
		t.point(hx, hy, -hz), t.point(hx, hy, hz),
		t.normal(1, 0, 0), 0, 0, uZ, uY,
	)
	// -X face
	m.addQuad(
		t.point(-hx, -hy, -hz), t.point(-hx, -hy, hz),
		t.point(-hx, hy, hz), t.point(-hx, hy, -hz),
		t.normal(-1, 0, 0), 0, 0, uZ, uY,
	)
	// +Y face
	m.addQuad(
		t.point(-hx, hy, hz), t.point(hx, hy, hz),
		t.point(hx, hy, -hz), t.point(-hx, hy, -hz),
		t.normal(0, 1, 0), 0, 0, uX, uZ,
	)
	// -Y face
	m.addQuad(
		t.point(-hx, -hy, -hz), t.point(hx, -hy, -hz),
		t.point(hx, -hy, hz), t.point(-hx, -hy, hz),
		t.normal(0, -1, 0), 0, 0, uX, uZ,
	)
}

// addSlopedFrustum builds a tapered rectangular frustum centered at t with bottom (bw, bd) and top (tw, td).
func (m *mslbnSubmesh) addSlopedFrustum(t mslbnTransform, bw, bd, tw, td, h float64) {
	if h <= 1e-6 || bw <= 1e-6 || bd <= 1e-6 || tw <= 1e-6 || td <= 1e-6 {
		return
	}
	bx, bz := bw*0.5, bd*0.5
	tx, tz := tw*0.5, td*0.5
	hy := h * 0.5
	uX, uZ, uY := float32(bw), float32(bd), float32(h)

	// +Z sloped face
	m.addQuadAuto(
		t.point(-bx, -hy, bz), t.point(bx, -hy, bz),
		t.point(tx, hy, tz), t.point(-tx, hy, tz),
		0, 0, uX, uY,
	)
	// -Z sloped face
	m.addQuadAuto(
		t.point(bx, -hy, -bz), t.point(-bx, -hy, -bz),
		t.point(-tx, hy, -tz), t.point(tx, hy, -tz),
		0, 0, uX, uY,
	)
	// +X sloped face
	m.addQuadAuto(
		t.point(bx, -hy, bz), t.point(bx, -hy, -bz),
		t.point(tx, hy, -tz), t.point(tx, hy, tz),
		0, 0, uZ, uY,
	)
	// -X sloped face
	m.addQuadAuto(
		t.point(-bx, -hy, -bz), t.point(-bx, -hy, bz),
		t.point(-tx, hy, tz), t.point(-tx, hy, -tz),
		0, 0, uZ, uY,
	)
	// +Y top cap
	m.addQuad(
		t.point(-tx, hy, tz), t.point(tx, hy, tz),
		t.point(tx, hy, -tz), t.point(-tx, hy, -tz),
		t.normal(0, 1, 0), 0, 0, float32(tw), float32(td),
	)
	// -Y bottom cap
	m.addQuad(
		t.point(-bx, -hy, -bz), t.point(bx, -hy, -bz),
		t.point(bx, -hy, bz), t.point(-bx, -hy, bz),
		t.normal(0, -1, 0), 0, 0, uX, uZ,
	)
}

// addBeam creates a rectangular strut connecting p0 to p1 with cross-section w x h.
func (m *mslbnSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	invL := 1.0 / length
	fwd := [3]float64{dx * invL, dy * invL, dz * invL}

	ref := [3]float64{0, 1, 0}
	if math.Abs(fwd[1]) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	rx := ref[1]*fwd[2] - ref[2]*fwd[1]
	ry := ref[2]*fwd[0] - ref[0]*fwd[2]
	rz := ref[0]*fwd[1] - ref[1]*fwd[0]
	rLen := math.Sqrt(rx*rx + ry*ry + rz*rz)
	if rLen < 1e-12 {
		return
	}
	right := [3]float64{rx / rLen, ry / rLen, rz / rLen}
	up := [3]float64{
		fwd[1]*right[2] - fwd[2]*right[1],
		fwd[2]*right[0] - fwd[0]*right[2],
		fwd[0]*right[1] - fwd[1]*right[0],
	}
	mid := [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5}
	t := mslbnTransform{pos: mid, right: right, up: up, fwd: fwd}
	m.addBox(t, w, h, length)
}

// addRod creates a cylindrical hydraulic shaft connecting p0 to p1.
func (m *mslbnSubmesh) addRod(p0, p1 [3]float64, radius float64, segs int) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius <= 1e-6 {
		return
	}
	invL := 1.0 / length
	up := [3]float64{dx * invL, dy * invL, dz * invL}
	ref := [3]float64{0, 0, 1}
	if math.Abs(up[2]) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	rx := ref[1]*up[2] - ref[2]*up[1]
	ry := ref[2]*up[0] - ref[0]*up[2]
	rz := ref[0]*up[1] - ref[1]*up[0]
	rLen := math.Sqrt(rx*rx + ry*ry + rz*rz)
	if rLen < 1e-12 {
		return
	}
	right := [3]float64{rx / rLen, ry / rLen, rz / rLen}
	fwd := [3]float64{
		right[1]*up[2] - right[2]*up[1],
		right[2]*up[0] - right[0]*up[2],
		right[0]*up[1] - right[1]*up[0],
	}
	mid := [3]float64{(p0[0] + p1[0]) * 0.5, (p0[1] + p1[1]) * 0.5, (p0[2] + p1[2]) * 0.5}
	t := mslbnTransform{pos: mid, right: right, up: up, fwd: fwd}
	m.addCylinder(t, radius, radius, length, segs, true, true)
}

func (m *mslbnSubmesh) addCylinder(t mslbnTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5
	slope := (rBot - rTop) / height
	nLen := math.Sqrt(1.0 + slope*slope)
	ny := slope / nLen
	nr := 1.0 / nLen

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := t.normal(ca*nr, ny, sa*nr)
		m.addVertex(t.point(ca*rBot, -hy, sa*rBot), n, float32(u), 0)
		m.addVertex(t.point(ca*rTop, hy, sa*rTop), n, float32(u), float32(height))
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i1, i3, i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		nTop := t.normal(0, 1, 0)
		center := m.addVertex(t.point(0, hy, 0), nTop, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(t.point(ca*rTop, hy, sa*rTop), nTop, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capBot && rBot > 1e-6 {
		nBot := t.normal(0, -1, 0)
		center := m.addVertex(t.point(0, -hy, 0), nBot, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(t.point(ca*rBot, -hy, sa*rBot), nBot, float32(0.5+0.5*ca), float32(0.5+0.5*sa))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addRing creates a hollow vertical cylindrical ring with inner radius rIn, outer radius rOut, and height h.
func (m *mslbnSubmesh) addRing(t mslbnTransform, rIn, rOut, h float64, segs int) {
	if h <= 1e-6 || rOut <= rIn+1e-6 || rIn <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	hy := h * 0.5
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0, a1 := u0*2.0*math.Pi, u1*2.0*math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Outer face
		po00 := t.point(c0*rOut, -hy, s0*rOut)
		po10 := t.point(c1*rOut, -hy, s1*rOut)
		po11 := t.point(c1*rOut, hy, s1*rOut)
		po01 := t.point(c0*rOut, hy, s0*rOut)
		m.addQuadAuto(po00, po01, po11, po10, float32(u0), 0, float32(u1), float32(h))

		// Inner face (inward normal)
		pi00 := t.point(c0*rIn, -hy, s0*rIn)
		pi10 := t.point(c1*rIn, -hy, s1*rIn)
		pi11 := t.point(c1*rIn, hy, s1*rIn)
		pi01 := t.point(c0*rIn, hy, s0*rIn)
		m.addQuadAuto(pi00, pi10, pi11, pi01, float32(u0), 0, float32(u1), float32(h))

		// Top annulus (+Y)
		m.addQuad(pi01, pi11, po11, po01, t.normal(0, 1, 0), float32(u0), 0, float32(u1), float32(rOut-rIn))
		// Bottom annulus (-Y)
		m.addQuad(po00, po10, pi10, pi00, t.normal(0, -1, 0), float32(u0), 0, float32(u1), float32(rOut-rIn))
	}
}

func (m *mslbnSubmesh) addDome(t mslbnTransform, radius, height float64, rings, segs int) {
	if radius <= 1e-6 || height <= 1e-6 {
		return
	}
	if rings < 3 {
		rings = 3
	}
	if segs < 6 {
		segs = 6
	}
	for r := 0; r < rings; r++ {
		phi0 := (float64(r) / float64(rings)) * (math.Pi * 0.5)
		phi1 := (float64(r+1) / float64(rings)) * (math.Pi * 0.5)
		r0, y0 := radius*math.Cos(phi0), height*math.Sin(phi0)
		r1, y1 := radius*math.Cos(phi1), height*math.Sin(phi1)
		for s := 0; s < segs; s++ {
			th0 := (float64(s) / float64(segs)) * 2.0 * math.Pi
			th1 := (float64(s+1) / float64(segs)) * 2.0 * math.Pi
			p00 := t.point(r0*math.Cos(th0), y0, r0*math.Sin(th0))
			p10 := t.point(r0*math.Cos(th1), y0, r0*math.Sin(th1))
			p11 := t.point(r1*math.Cos(th1), y1, r1*math.Sin(th1))
			p01 := t.point(r1*math.Cos(th0), y1, r1*math.Sin(th0))
			if r == rings-1 {
				m.addTriAuto(p00, p01, p10, float32(s)/float32(segs), float32(r)/float32(rings), float32(s)/float32(segs), 1, float32(s+1)/float32(segs), float32(r)/float32(rings))
			} else {
				m.addQuadAuto(p00, p01, p11, p10, float32(s)/float32(segs), float32(r)/float32(rings), float32(s+1)/float32(segs), float32(r+1)/float32(rings))
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Shared bunker & silo hardware builders
// -----------------------------------------------------------------------------

func mslbnAddSafetyBollard(b *mslbnBuckets, x, y, z, h, r float64) {
	// Bolted steel base flange
	b.steel.addCylinder(mslbnTranslate(x, y+0.04, z), r*1.65, r*1.55, 0.08, 10, true, true)
	// Lower steel bollard post
	b.steel.addCylinder(mslbnTranslate(x, y+0.08+h*0.42, z), r, r, h*0.84, 10, true, true)
	// High-visibility hazard collar band near top
	b.hazard.addCylinder(mslbnTranslate(x, y+0.08+h*0.78, z), r*1.08, r*1.08, h*0.20, 10, true, true)
	// Rounded steel dome cap
	b.steel.addDome(mslbnTranslate(x, y+0.08+h*0.84, z), r, r*0.75, 4, 10)
}

func mslbnAddWarningStrobe(b *mslbnBuckets, x, y, z, mastH float64, lit bool) {
	// Base mounting plate & stanchion mast
	b.steel.addBox(mslbnTranslate(x, y+0.05, z), 0.36, 0.10, 0.36)
	b.steel.addCylinder(mslbnTranslate(x, y+0.10+mastH*0.5, z), 0.065, 0.055, mastH, 8, true, true)
	// Hazard junction collar below strobe
	topY := y + 0.10 + mastH
	b.hazard.addCylinder(mslbnTranslate(x, topY+0.06, z), 0.14, 0.15, 0.12, 10, true, true)
	// Protective wire-cage posts around beacon lens
	for i := 0; i < 4; i++ {
		ang := float64(i) * (math.Pi * 0.5)
		px := x + math.Cos(ang)*0.13
		pz := z + math.Sin(ang)*0.13
		b.steel.addCylinder(mslbnTranslate(px, topY+0.24, pz), 0.014, 0.014, 0.28, 6, true, true)
	}
	b.steel.addRing(mslbnTranslate(x, topY+0.36, z), 0.11, 0.14, 0.03, 10)
	// Warning strobe dome
	b.strobe.addDome(mslbnTranslate(x, topY+0.12, z), 0.11, 0.24, 5, 10)
	if lit {
		// Glowing internal xenon flash tube
		b.strobe.addCylinder(mslbnTranslate(x, topY+0.22, z), 0.05, 0.03, 0.16, 8, true, true)
	}
}

func mslbnAddExhaustVentHood(b *mslbnBuckets, t mslbnTransform, w, h, d float64, louverCount int) {
	if louverCount < 3 {
		louverCount = 3
	}
	// Heavy sloped reinforced concrete hood housing
	b.concrete.addSlopedFrustum(t.then(mslbnTranslate(0, h*0.5, 0)), w, d, w*0.86, d*0.76, h)
	// Top blast-deflector armor cap plate
	b.steel.addBox(t.then(mslbnTranslate(0, h+0.07, -d*0.04)), w*0.90, 0.14, d*0.80)
	// Front (+Z) steel exhaust louver frame & angled flame-deflector vanes
	frameW := w * 0.72
	frameH := h * 0.66
	frontZ := d * 0.44
	frameY := h * 0.46
	b.steel.addBox(t.then(mslbnTranslate(-frameW*0.5-0.06, frameY, frontZ)), 0.12, frameH+0.16, 0.18)
	b.steel.addBox(t.then(mslbnTranslate(frameW*0.5+0.06, frameY, frontZ)), 0.12, frameH+0.16, 0.18)
	b.steel.addBox(t.then(mslbnTranslate(0, frameY+frameH*0.5+0.06, frontZ)), frameW+0.24, 0.12, 0.18)
	b.steel.addBox(t.then(mslbnTranslate(0, frameY-frameH*0.5-0.06, frontZ)), frameW+0.24, 0.12, 0.18)

	// Recessed dark exhaust throat behind louvers
	b.steel.addBox(t.then(mslbnTranslate(0, frameY, frontZ-0.14)), frameW*0.96, frameH*0.96, 0.08)

	for i := 0; i < louverCount; i++ {
		f := (float64(i) + 0.5) / float64(louverCount)
		ly := frameY - frameH*0.5 + f*frameH
		// Angled flame-deflector baffle blade
		lt := t.then(mslbnTranslate(0, ly, frontZ+0.02)).then(mslbnRotX(0.45))
		b.steel.addBox(lt, frameW*0.94, 0.045, 0.24)
	}
	// Hazard warning strip under vent mouth
	b.hazard.addBox(t.then(mslbnTranslate(0, 0.10, d*0.50)), w*0.84, 0.12, 0.10)
}

func mslbnAddShaftCollarAndMissile(b *mslbnBuckets, cx, baseY, deckY, cz, shaftR float64, lit bool, orbitalStyle bool) {
	collarH := deckY - baseY
	if collarH < 0.8 {
		collarH = 0.8
	}
	// Steel-lined launch shaft wall ring
	b.steel.addRing(mslbnTranslate(cx, baseY+collarH*0.5, cz), shaftR, shaftR+0.38, collarH, 20)
	// Concrete parapet coaming collar around top of shaft
	b.concrete.addRing(mslbnTranslate(cx, deckY-0.18, cz), shaftR+0.36, shaftR+1.05, 0.56, 20)
	// Hazard-painted lip ring at shaft rim
	b.hazard.addRing(mslbnTranslate(cx, deckY+0.11, cz), shaftR+0.02, shaftR+0.36, 0.08, 20)

	// Dark recessed shaft floor disc
	b.steel.addCylinder(mslbnTranslate(cx, baseY+0.08, cz), shaftR+0.05, shaftR+0.05, 0.16, 20, true, true)

	// Interior vertical guide rails & umbilical clamp arms
	railCount := 6
	if orbitalStyle {
		railCount = 8
	}
	for i := 0; i < railCount; i++ {
		ang := float64(i) / float64(railCount) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := cx + ca*(shaftR-0.12)
		rz := cz + sa*(shaftR-0.12)
		b.steel.addBox(mslbnTranslate(rx, baseY+collarH*0.5, rz).then(mslbnRotY(-ang)), 0.18, collarH*0.94, 0.22)
		// Umbilical clamp bracket reaching inward toward missile stage
		if i%2 == 0 {
			ux := cx + ca*(shaftR*0.72)
			uz := cz + sa*(shaftR*0.72)
			b.hydraulic.addBeam([3]float64{rx, baseY + collarH*0.55, rz}, [3]float64{ux, baseY + collarH*0.62, uz}, 0.12, 0.12)
		}
	}

	// Interior recessed shaft floodlights under collar rim
	lightCount := 4
	if orbitalStyle {
		lightCount = 6
	}
	for i := 0; i < lightCount; i++ {
		ang := (float64(i) + 0.5) / float64(lightCount) * 2.0 * math.Pi
		lx := cx + math.Cos(ang)*(shaftR-0.10)
		lz := cz + math.Sin(ang)*(shaftR-0.10)
		ly := deckY - 0.32
		lt := mslbnTranslate(lx, ly, lz).then(mslbnRotY(-ang))
		b.steel.addBox(lt, 0.14, 0.20, 0.36)
		b.interiorLight.addBox(lt.then(mslbnTranslate(-0.08, 0, 0)), 0.06, 0.14, 0.28)
		if lit {
			b.interiorLight.addCylinder(lt.then(mslbnTranslate(-0.11, 0, 0)).then(mslbnRotZ(math.Pi*0.5)), 0.05, 0.05, 0.05, 8, true, true)
		}
	}

	// Interior missile nosecone hint rising inside the launch tube (below closed lid clearance)
	missileR := shaftR * 0.44
	stageH := collarH * 0.44
	noseH := collarH * 0.40
	// Upper stage cylindrical body
	b.missile.addCylinder(mslbnTranslate(cx, baseY+0.16+stageH*0.5, cz), missileR, missileR*0.96, stageH, 16, true, true)
	// Separation collar band
	b.hazard.addCylinder(mslbnTranslate(cx, baseY+0.16+stageH, cz), missileR*0.98, missileR*0.98, 0.14, 16, true, true)
	// Conical/ogive warhead nosecone fairing
	b.missile.addCylinder(mslbnTranslate(cx, baseY+0.16+stageH+0.07+noseH*0.42, cz), missileR*0.94, missileR*0.32, noseH*0.84, 16, true, true)
	// Nosecone reentry tip cap
	b.steel.addDome(mslbnTranslate(cx, baseY+0.16+stageH+0.07+noseH*0.84, cz), missileR*0.32, noseH*0.24, 5, 12)

	if orbitalStyle {
		// Sleek orbital interceptor aero-fins around upper stage
		for i := 0; i < 4; i++ {
			ang := float64(i) * (math.Pi * 0.5)
			ft := mslbnTranslate(cx, baseY+0.16+stageH*0.48, cz).then(mslbnRotY(ang)).then(mslbnTranslate(missileR*1.12, 0, 0))
			b.steel.addBox(ft, missileR*0.56, stageH*0.55, 0.10)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 1: icbm — Cold-War Sliding Concrete ICBM Silo Blast Lid
// -----------------------------------------------------------------------------

func mslbnBuildICBM(b *mslbnBuckets, opts mslbnOptions, rng *mslbnRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	apronH := math.Min(h*0.36, 1.55)
	if apronH < 0.75 {
		apronH = 0.75
	}

	// Sloped reinforced concrete blast apron resting at y = 0.
	b.concrete.addSlopedFrustum(mslbnTranslate(0, apronH*0.5, 0), w, d, w*0.84, d*0.86, apronH)

	// Central launch shaft positioned toward -Z so the heavy blast lid slides open toward +Z.
	shaftR := math.Min(w*0.23, d*0.18)
	if shaftR < 1.8 {
		shaftR = 1.8
	}
	shaftZ := -d * 0.16

	// Raised concrete blast deck collar around the shaft (leaves clean clearance on +Z for slide rails).
	deckTop := apronH + 0.45
	b.concrete.addSlopedFrustum(mslbnTranslate(0, apronH+0.225, shaftZ), shaftR*2.9, shaftR*2.9, shaftR*2.55, shaftR*2.55, 0.45)

	// Interior launch shaft collar and ICBM nosecone hint.
	mslbnAddShaftCollarAndMissile(b, 0, 0.18, deckTop, shaftZ, shaftR, opts.Lit, false)

	// Heavy steel blast lid sliding along +Z on twin hydraulic rail tracks.
	lidW := shaftR * 2.45
	lidD := shaftR * 2.45
	lidH := math.Max(0.75, math.Min(h*0.26, 1.25))
	maxSlide := math.Min(d*0.42-lidD*0.35, shaftR*2.15)
	if maxSlide < shaftR*1.2 {
		maxSlide = shaftR * 1.2
	}
	lidZ := shaftZ + opts.Open*maxSlide
	lidBaseY := deckTop + 0.16

	// Beveled monolithic reinforced concrete & steel-armored sliding blast lid.
	b.door.addSlopedFrustum(mslbnTranslate(0, lidBaseY+lidH*0.5, lidZ), lidW, lidD, lidW*0.88, lidD*0.88, lidH)
	// Heavy perimeter steel armor skirt & blast seal collar on lid
	b.steel.addBox(mslbnTranslate(0, lidBaseY+0.12, lidZ), lidW+0.18, 0.24, lidD+0.18)
	// Top recessed steel access hatch & 4 heavy lifting lugs
	b.steel.addCylinder(mslbnTranslate(0, lidBaseY+lidH+0.05, lidZ), lidW*0.16, lidW*0.14, 0.10, 12, true, true)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * lidW * 0.34
			lz := lidZ + sz*lidD*0.34
			b.steel.addBox(mslbnTranslate(lx, lidBaseY+lidH+0.14, lz), 0.24, 0.28, 0.42)
			// Bogie roller housings under lid flanks riding on rails
			b.hydraulic.addBox(mslbnTranslate(sx*(lidW*0.48), lidBaseY-0.02, lidZ+sz*lidD*0.32), 0.36, 0.30, 0.68)
		}
	}
	// Hazard chevron edge bars on front/back of lid
	b.hazard.addBox(mslbnTranslate(0, lidBaseY+0.26, lidZ+lidD*0.49), lidW*0.72, 0.12, 0.10)
	b.hazard.addBox(mslbnTranslate(0, lidBaseY+0.26, lidZ-lidD*0.49), lidW*0.72, 0.12, 0.10)

	// Twin heavy steel hydraulic slide rails extending from shaft flank to +Z apron edge.
	railSpan := lidW * 0.48
	railZMin := shaftZ - lidD*0.52
	railZMax := math.Min(d*0.41, shaftZ+maxSlide+lidD*0.54)
	railLen := railZMax - railZMin
	railZMid := (railZMin + railZMax) * 0.5
	for _, sx := range []float64{-1, 1} {
		rx := sx * railSpan
		// Concrete rail sleeper beam
		b.concrete.addBox(mslbnTranslate(rx, apronH+0.24, railZMid), 0.72, 0.48, railLen)
		// Steel I-beam slide track
		b.steel.addBox(mslbnTranslate(rx, deckTop+0.08, railZMid), 0.28, 0.16, railLen)
		// Heavy steel bumper end-stops at both rail ends
		b.hazard.addBox(mslbnTranslate(rx, deckTop+0.34, railZMax-0.25), 0.56, 0.52, 0.44)
		b.steel.addBox(mslbnTranslate(rx, deckTop+0.30, railZMin+0.25), 0.52, 0.44, 0.38)
	}

	// Twin telescoping hydraulic actuator cylinders mounted on -Z concrete thrust blocks.
	actZAnchor := math.Max(-d*0.40, shaftZ-lidD*0.55-1.15)
	actY := lidBaseY + lidH*0.36
	for _, sx := range []float64{-1, 1} {
		ax := sx * lidW * 0.30
		// Concrete thrust anchor block
		b.concrete.addSlopedFrustum(mslbnTranslate(ax, apronH+0.65, actZAnchor-0.45), 1.25, 1.30, 0.95, 1.00, 1.30)
		// Outer hydraulic cylinder barrel
		cylLen := math.Max(1.4, (shaftZ-lidD*0.50)-actZAnchor+0.6)
		pAnchor := [3]float64{ax, actY, actZAnchor}
		pBarrelEnd := [3]float64{ax, actY, actZAnchor + cylLen}
		pLidClevis := [3]float64{ax, actY, lidZ - lidD*0.46}
		b.hydraulic.addRod(pAnchor, pBarrelEnd, 0.20, 10)
		// Telescoping chrome piston rod linking barrel to sliding lid clevis
		b.steel.addRod(pBarrelEnd, pLidClevis, 0.11, 10)
		// Clevis bracket on lid
		b.steel.addBox(mslbnTranslate(ax, actY, lidZ-lidD*0.48), 0.40, 0.38, 0.32)
	}

	// Twin exhaust flame-deflector vent hoods flanking -X and +X of the silo.
	ventW := math.Min(w*0.20, 3.2)
	ventH := math.Min(h*0.58, 2.2)
	ventD := math.Min(d*0.18, 3.0)
	ventX := w*0.36 - ventW*0.15
	for _, sx := range []float64{-1, 1} {
		rot := -sx * math.Pi * 0.5 // vent mouths face outward along -X and +X
		vt := mslbnTranslate(sx*ventX, apronH, shaftZ+rng.rangeF(-0.35, 0.35)).then(mslbnRotY(rot))
		mslbnAddExhaustVentHood(b, vt, ventW, ventH, ventD, 4)
	}

	// Communications antenna mast & blast-valve breather pipe near rear parapet.
	antX := -w * 0.30 * (1.0 - 0.15*rng.float64())
	antZ := -d * 0.34
	b.concrete.addBox(mslbnTranslate(antX, apronH+0.25, antZ), 0.90, 0.50, 0.90)
	b.steel.addCylinder(mslbnTranslate(antX, apronH+0.50+h*0.48, antZ), 0.09, 0.04, h*0.96, 8, true, true)
	b.steel.addBox(mslbnTranslate(antX, apronH+0.50+h*0.84, antZ), 1.10, 0.06, 0.06)

	// Perimeter steel safety bollards & 4 corner warning strobe stanchions.
	bolX := w * 0.39
	bolZ := d * 0.39
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mslbnAddWarningStrobe(b, sx*bolX, apronH, sz*bolZ, 1.35, opts.Lit)
		}
	}
	// Bollards along left/right flanks and front/rear edges
	flankCount := 4
	for _, sx := range []float64{-1, 1} {
		for i := 1; i <= flankCount; i++ {
			f := float64(i) / float64(flankCount+1)
			bz := -bolZ + f*(2.0*bolZ)
			mslbnAddSafetyBollard(b, sx*bolX, apronH, bz, 0.95, 0.13)
		}
	}
	for _, sz := range []float64{-1, 1} {
		for _, fx := range []float64{-0.55, 0.0, 0.55} {
			if sz > 0 && fx == 0.0 {
				continue // keep front slide runway clear
			}
			mslbnAddSafetyBollard(b, fx*bolX, apronH, sz*bolZ, 0.95, 0.13)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: pillbox — WWII Coastal Pillbox & Underground Ammo Bunker Entrance
// -----------------------------------------------------------------------------

func mslbnBuildPillbox(b *mslbnBuckets, opts mslbnOptions, rng *mslbnRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	apronH := math.Min(h*0.18, 0.85)
	if apronH < 0.45 {
		apronH = 0.45
	}

	// Wide grounded sloped reinforced concrete apron slab (y = 0).
	b.concrete.addSlopedFrustum(mslbnTranslate(0, apronH*0.5, 0), w, d, w*0.88, d*0.88, apronH)

	// Main battered reinforced concrete pillbox casemate block positioned toward -Z.
	caseW := w * 0.68
	caseD := d * 0.54
	caseH := math.Max(2.2, h-apronH-0.85)
	caseZ := -d * 0.10
	b.concrete.addSlopedFrustum(mslbnTranslate(0, apronH+caseH*0.5, caseZ), caseW, caseD, caseW*0.90, caseD*0.90, caseH)

	// Heavy overhanging concrete blast-eave brow slab on roof.
	roofY := apronH + caseH
	b.concrete.addSlopedFrustum(mslbnTranslate(0, roofY+0.24, caseZ), caseW*0.96, caseD*0.96, caseW*0.88, caseD*0.88, 0.48)

	// Armored cylindrical observation cupola / periscope turret on roof.
	cupR := math.Min(caseW*0.18, 1.55)
	cupH := math.Min(0.85, h*0.18)
	cupX := -caseW * 0.16 * (1.0 - 0.15*rng.float64())
	cupZ := caseZ - caseD*0.10
	b.concrete.addCylinder(mslbnTranslate(cupX, roofY+0.48+cupH*0.45, cupZ), cupR*1.12, cupR*1.02, cupH*0.9, 14, true, true)
	b.steel.addDome(mslbnTranslate(cupX, roofY+0.48+cupH*0.9, cupZ), cupR*1.02, cupH*0.42, 4, 14)
	// Cupola vision slit band
	b.steel.addRing(mslbnTranslate(cupX, roofY+0.48+cupH*0.62, cupZ), cupR*0.98, cupR*1.09, 0.14, 14)

	// Side horizontal firing embrasure slot on -X flank with stepped blast cheeks.
	embY := apronH + caseH*0.58
	embX := -caseW * 0.47
	b.concrete.addBox(mslbnTranslate(embX-0.12, embY+0.44, caseZ), 0.56, 0.24, caseD*0.46)
	b.concrete.addBox(mslbnTranslate(embX-0.12, embY-0.44, caseZ), 0.56, 0.24, caseD*0.46)
	b.steel.addBox(mslbnTranslate(embX-0.02, embY, caseZ), 0.18, 0.56, caseD*0.36)

	// Recessed underground ammo bunker entrance portal on +Z face with angled blast wing walls.
	portalZ := caseZ + caseD*0.46
	doorW := math.Min(caseW*0.34, 2.6)
	doorH := math.Min(caseH*0.76, 2.5)
	doorY := apronH + doorH*0.5

	// Angled concrete blast-deflecting wing walls flanking the entry forecourt.
	wingLen := d * 0.24
	for _, sx := range []float64{-1, 1} {
		wt := mslbnTranslate(sx*(doorW*0.5+0.85), apronH+caseH*0.42, portalZ+wingLen*0.45).then(mslbnRotY(-sx * 0.18))
		b.concrete.addSlopedFrustum(wt, 0.72, wingLen, 0.52, wingLen*0.92, caseH*0.84)
	}

	// Heavy steel blast doorframe jambs, lintel, and threshold sill.
	b.steel.addBox(mslbnTranslate(-doorW*0.5-0.14, doorY, portalZ+0.12), 0.28, doorH+0.32, 0.42)
	b.steel.addBox(mslbnTranslate(doorW*0.5+0.14, doorY, portalZ+0.12), 0.28, doorH+0.32, 0.42)
	b.steel.addBox(mslbnTranslate(0, apronH+doorH+0.14, portalZ+0.12), doorW+0.56, 0.28, 0.46)
	b.hazard.addBox(mslbnTranslate(0, apronH+0.06, portalZ+0.26), doorW+0.20, 0.12, 0.34)

	// Interior dark bunker vestibule + internal vertical ammo-hoist shaft collar & warhead silhouette hint.
	vestD := 1.45
	b.steel.addBox(mslbnTranslate(0, doorY, portalZ-vestD*0.5), doorW*0.98, doorH*0.96, 0.12)
	// Internal ammo-hoist shaft collar ring and vertical ordnance nosecone hint inside vestibule
	hoistR := math.Min(doorW*0.30, 0.65)
	b.steel.addRing(mslbnTranslate(0, apronH+0.32, portalZ-0.55), hoistR*0.82, hoistR, 0.64, 14)
	b.missile.addCylinder(mslbnTranslate(0, apronH+0.68, portalZ-0.55), hoistR*0.46, hoistR*0.42, 0.78, 12, true, true)
	b.missile.addCylinder(mslbnTranslate(0, apronH+1.26, portalZ-0.55), hoistR*0.42, hoistR*0.08, 0.42, 12, true, true)
	b.hazard.addCylinder(mslbnTranslate(0, apronH+1.06, portalZ-0.55), hoistR*0.44, hoistR*0.44, 0.08, 12, true, true)

	// Caged interior bulkhead lamp above the bunker doorway lintel.
	b.steel.addBox(mslbnTranslate(0, apronH+doorH+0.42, portalZ+0.38), 0.46, 0.24, 0.22)
	b.interiorLight.addDome(mslbnTranslate(0, apronH+doorH+0.42, portalZ+0.46).then(mslbnRotX(math.Pi*0.5)), 0.14, 0.12, 4, 10)
	if opts.Lit {
		b.interiorLight.addCylinder(mslbnTranslate(0, apronH+doorH+0.42, portalZ+0.50).then(mslbnRotX(math.Pi*0.5)), 0.08, 0.08, 0.06, 8, true, true)
	}

	// Articulated hinged armored vault blast door swinging outward around right jamb (+X).
	hingeX := doorW * 0.5
	hingeZ := portalZ + 0.28
	openAngle := opts.Open * (105.0 * math.Pi / 180.0)
	doorT := mslbnTranslate(hingeX, apronH, hingeZ).then(mslbnRotY(-openAngle))
	doorThick := 0.28

	// Main armored door leaf
	b.door.addBox(doorT.then(mslbnTranslate(-doorW*0.5, doorH*0.5, doorThick*0.5)), doorW, doorH, doorThick)
	// Perimeter bolted armor frame & cross-stiffening ribs on outer face
	b.steel.addBox(doorT.then(mslbnTranslate(-doorW*0.5, doorH-0.14, doorThick+0.04)), doorW*0.94, 0.16, 0.08)
	b.steel.addBox(doorT.then(mslbnTranslate(-doorW*0.5, 0.14, doorThick+0.04)), doorW*0.94, 0.16, 0.08)
	b.steel.addBox(doorT.then(mslbnTranslate(-doorW*0.5, doorH*0.5, doorThick+0.04)), doorW*0.94, 0.14, 0.08)
	// Hazard warning band near bottom of blast door
	b.hazard.addBox(doorT.then(mslbnTranslate(-doorW*0.5, 0.34, doorThick+0.03)), doorW*0.86, 0.12, 0.06)

	// Central vault locking wheel & dog-bolt hub
	wheelT := doorT.then(mslbnTranslate(-doorW*0.64, doorH*0.52, doorThick+0.14)).then(mslbnRotX(math.Pi * 0.5))
	b.hydraulic.addCylinder(wheelT, 0.12, 0.12, 0.18, 10, true, true)
	b.hydraulic.addRing(wheelT.then(mslbnTranslate(0, 0.08, 0)), 0.24, 0.31, 0.07, 14)
	for i := 0; i < 4; i++ {
		ang := float64(i) * (math.Pi * 0.5)
		st := doorT.then(mslbnTranslate(-doorW*0.64, doorH*0.52, doorThick+0.20)).then(mslbnRotZ(ang))
		b.hydraulic.addBox(st, 0.56, 0.05, 0.05)
	}

	// Triple heavy knuckle pintle hinges along right jamb
	for _, hf := range []float64{0.18, 0.50, 0.82} {
		b.hydraulic.addCylinder(mslbnTranslate(hingeX+0.06, apronH+doorH*hf, hingeZ+0.06), 0.10, 0.10, 0.28, 10, true, true)
	}

	// Articulated hydraulic door actuator linking upper jamb to swinging blast door leaf
	pJamb := [3]float64{hingeX + 0.38, apronH + doorH - 0.24, hingeZ - 0.10}
	pLeaf := doorT.point3(-doorW*0.36, doorH-0.24, doorThick+0.08)
	pMid := [3]float64{(pJamb[0] + pLeaf[0]) * 0.5, (pJamb[1] + pLeaf[1]) * 0.5, (pJamb[2] + pLeaf[2]) * 0.5}
	b.hydraulic.addRod(pJamb, pMid, 0.085, 8)
	b.steel.addRod(pMid, pLeaf, 0.05, 8)

	// Exhaust flame-deflector & NBC blast-valve vent hoods on +X flank and rear -Z.
	ventW := math.Min(w*0.18, 2.3)
	ventH := math.Min(caseH*0.56, 1.7)
	ventD := 1.65
	mslbnAddExhaustVentHood(b, mslbnTranslate(caseW*0.48+0.45, apronH, caseZ).then(mslbnRotY(math.Pi*0.5)), ventW, ventH, ventD, 4)
	mslbnAddExhaustVentHood(b, mslbnTranslate(0, apronH, caseZ-caseD*0.48-0.45).then(mslbnRotY(math.Pi)), ventW*1.15, ventH, ventD, 4)

	// Steel perimeter safety bollards & warning strobe lights.
	bolX := w * 0.40
	bolZFront := d * 0.39
	bolZBack := -d * 0.39
	// Front entry warning strobes + roof flank warning strobes
	for _, sx := range []float64{-1, 1} {
		mslbnAddWarningStrobe(b, sx*(doorW*0.5+1.15), apronH, bolZFront-0.35, 1.25, opts.Lit)
		mslbnAddWarningStrobe(b, sx*(caseW*0.38), roofY+0.48, caseZ+caseD*0.32, 0.85, opts.Lit)
	}
	// Perimeter safety bollards around forecourt & flanks
	for _, sx := range []float64{-1, 1} {
		for _, fz := range []float64{-0.75, -0.25, 0.25, 0.75} {
			mslbnAddSafetyBollard(b, sx*bolX, apronH, fz*bolZFront, 0.90, 0.12)
		}
		mslbnAddSafetyBollard(b, sx*bolX*0.62, apronH, bolZFront, 0.90, 0.12)
		mslbnAddSafetyBollard(b, sx*bolX*0.55, apronH, bolZBack, 0.90, 0.12)
	}
}

// -----------------------------------------------------------------------------
// Style 3: orbital — Sci-Fi Planetary Orbital Defense Launch Silo
// -----------------------------------------------------------------------------

func mslbnBuildOrbital(b *mslbnBuckets, opts mslbnOptions, rng *mslbnRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	span := math.Min(w, d)
	apronR := span * 0.50
	apronH := math.Min(h*0.30, 1.65)
	if apronH < 0.85 {
		apronH = 0.85
	}

	// Octagonal sloped reinforced concrete & armored foundation apron (y = 0).
	b.concrete.addCylinder(mslbnTranslate(0, apronH*0.5, 0).then(mslbnRotY(math.Pi/8.0)), apronR, apronR*0.84, apronH, 8, true, true)

	// 8 radial reinforced concrete buttress ribs radiating from the octagonal deck.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (math.Pi * 0.25)
		rt := mslbnTranslate(0, apronH*0.48, 0).then(mslbnRotY(ang)).then(mslbnTranslate(apronR*0.78, 0, 0))
		b.steel.addSlopedFrustum(rt, apronR*0.28, 0.65, apronR*0.18, 0.45, apronH*0.96)
	}

	// Elevated octagonal launch collar deck.
	collarTop := apronH + 0.65
	collarR := apronR * 0.56
	b.concrete.addCylinder(mslbnTranslate(0, apronH+0.325, 0).then(mslbnRotY(math.Pi/8.0)), collarR*1.10, collarR, 0.65, 8, true, true)

	// Deep interior launch shaft collar & sleek orbital interceptor nosecone hint.
	shaftR := collarR * 0.64
	mslbnAddShaftCollarAndMissile(b, 0, 0.20, collarTop, 0, shaftR, opts.Lit, true)

	// Articulated bi-parting armored orbital blast doors sliding along -X and +X and pitching up as blast shields.
	leafW := shaftR * 1.18
	leafD := shaftR * 2.28
	leafH := math.Max(0.65, math.Min(h*0.18, 1.05))
	slideDist := opts.Open * (shaftR * 1.25)
	tiltRad := opts.Open * (18.0 * math.Pi / 180.0)
	doorBaseY := collarTop + 0.16

	for _, sx := range []float64{-1, 1} {
		// Pivot near outer track bogie so the inner edge tilts upward as it retracts
		pivotX := sx * (leafW*0.5 + slideDist)
		dt := mslbnTranslate(pivotX, doorBaseY+leafH*0.5, 0).then(mslbnRotZ(sx * tiltRad))
		// Main faceted armored blast door leaf
		b.door.addSlopedFrustum(dt, leafW, leafD, leafW*0.88, leafD*0.88, leafH)
		// Heavy structural armor ribs across the door leaf
		for _, fz := range []float64{-0.32, 0.0, 0.32} {
			b.steel.addBox(dt.then(mslbnTranslate(0, leafH*0.52, fz*leafD)), leafW*0.92, 0.16, 0.24)
		}
		// Interlocking chevron seam teeth along inner meeting edge
		for _, fz := range []float64{-0.26, 0.26} {
			b.hazard.addBox(dt.then(mslbnTranslate(-sx*(leafW*0.48), 0.04, fz*leafD)), 0.22, leafH*0.55, leafD*0.18)
		}
		// Bogie carriage under each door leaf
		for _, sz := range []float64{-1, 1} {
			b.hydraulic.addBox(mslbnTranslate(pivotX, collarTop+0.10, sz*leafD*0.36), 0.72, 0.28, 0.56)
		}

		// Twin armored linear hydraulic rails running along -X and +X flanks
		railInnerX := sx * (shaftR * 0.92)
		railOuterX := sx * (apronR * 0.80)
		railMidX := (railInnerX + railOuterX) * 0.5
		railLen := math.Abs(railOuterX - railInnerX)
		for _, sz := range []float64{-1, 1} {
			rz := sz * leafD * 0.36
			b.concrete.addBox(mslbnTranslate(railMidX, apronH+0.32, rz), railLen, 0.64, 0.68)
			b.steel.addBox(mslbnTranslate(railMidX, collarTop+0.05, rz), railLen, 0.14, 0.28)
			b.hazard.addBox(mslbnTranslate(railOuterX-sx*0.22, collarTop+0.28, rz), 0.38, 0.44, 0.52)
		}

		// Dual-stage horizontal hydraulic actuator driving each blast door leaf
		actAnchorX := sx * (apronR * 0.78)
		actY := doorBaseY + leafH*0.40
		b.concrete.addSlopedFrustum(mslbnTranslate(actAnchorX, apronH+0.72, 0), 1.15, 1.35, 0.85, 1.05, 1.44)
		pAnchor := [3]float64{actAnchorX, actY, 0}
		pDoorOuter := dt.point3(sx*(leafW*0.46), 0, 0)
		pMid := [3]float64{actAnchorX + (pDoorOuter[0]-actAnchorX)*0.55, actY + (pDoorOuter[1]-actY)*0.55, 0}
		b.hydraulic.addRod(pAnchor, pMid, 0.20, 10)
		b.steel.addRod(pMid, pDoorOuter, 0.11, 10)
	}

	// 4 diagonal exhaust flame-deflector vents built into the sloped octagonal apron (NE, NW, SE, SW).
	ventW := math.Min(span*0.15, 2.8)
	ventH := math.Min(h*0.36, 1.9)
	ventD := math.Min(span*0.13, 2.4)
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * (math.Pi * 0.5)
		vx := math.Cos(ang) * apronR * 0.68
		vz := math.Sin(ang) * apronR * 0.68
		// Orient +Z vent mouth radially outward
		vt := mslbnTranslate(vx, apronH, vz).then(mslbnRotY(math.Pi*0.5 - ang))
		mslbnAddExhaustVentHood(b, vt, ventW, ventH, ventD, 4)
	}

	// 4 tall corner sensor/warning strobe pylons & octagonal perimeter steel safety bollards.
	pylonH := math.Max(1.6, h-apronH-0.45)
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * (math.Pi * 0.5)
		px := math.Cos(ang) * apronR * 0.78
		pz := math.Sin(ang) * apronR * 0.78
		// Armored pylon plinth
		b.steel.addSlopedFrustum(mslbnTranslate(px, apronH+0.45, pz).then(mslbnRotY(-ang)), 0.85, 0.85, 0.55, 0.55, 0.90)
		mslbnAddWarningStrobe(b, px, apronH+0.90, pz, pylonH*0.55+rng.rangeF(-0.08, 0.08), opts.Lit)
	}
	for i := 0; i < 8; i++ {
		ang := float64(i)*(math.Pi*0.25) + math.Pi*0.125
		bx := math.Cos(ang) * apronR * 0.80
		bz := math.Sin(ang) * apronR * 0.80
		mslbnAddSafetyBollard(b, bx, apronH, bz, 1.0, 0.13)
	}
}

// -----------------------------------------------------------------------------
// Material presets & scene assembly
// -----------------------------------------------------------------------------

type mslbnPalette struct {
	concrete   [3]float32
	concreteR  float32
	concreteM  float32
	steel      [3]float32
	steelR     float32
	steelM     float32
	door       [3]float32
	doorR      float32
	doorM      float32
	hydraulic  [3]float32
	hydraulicR float32
	hydraulicM float32
	hazard     [3]float32
	missile    [3]float32
	strobeCol  [3]float32
	strobeEm   math3d.Vec3
	lightCol   [3]float32
	lightEm    math3d.Vec3
}

func mslbnMaterialPalette(preset, style string, lit bool) mslbnPalette {
	var p mslbnPalette
	switch preset {
	case mslbnMatWeathered:
		p = mslbnPalette{
			concrete:   [3]float32{0.34, 0.35, 0.32},
			concreteR:  0.94,
			concreteM:  0.02,
			steel:      [3]float32{0.26, 0.21, 0.19},
			steelR:     0.68,
			steelM:     0.64,
			door:       [3]float32{0.29, 0.30, 0.28},
			doorR:      0.78,
			doorM:      0.42,
			hydraulic:  [3]float32{0.46, 0.44, 0.40},
			hydraulicR: 0.38,
			hydraulicM: 0.76,
			hazard:     [3]float32{0.72, 0.50, 0.10},
			missile:    [3]float32{0.38, 0.41, 0.34},
		}
	case mslbnMatOlive:
		p = mslbnPalette{
			concrete:   [3]float32{0.33, 0.36, 0.29},
			concreteR:  0.88,
			concreteM:  0.04,
			steel:      [3]float32{0.21, 0.23, 0.20},
			steelR:     0.54,
			steelM:     0.72,
			door:       [3]float32{0.28, 0.33, 0.24},
			doorR:      0.62,
			doorM:      0.52,
			hydraulic:  [3]float32{0.48, 0.50, 0.48},
			hydraulicR: 0.30,
			hydraulicM: 0.85,
			hazard:     [3]float32{0.85, 0.58, 0.08},
			missile:    [3]float32{0.34, 0.39, 0.28},
		}
	case mslbnMatArctic:
		p = mslbnPalette{
			concrete:   [3]float32{0.72, 0.75, 0.78},
			concreteR:  0.86,
			concreteM:  0.03,
			steel:      [3]float32{0.38, 0.43, 0.48},
			steelR:     0.46,
			steelM:     0.74,
			door:       [3]float32{0.62, 0.66, 0.70},
			doorR:      0.56,
			doorM:      0.46,
			hydraulic:  [3]float32{0.70, 0.74, 0.78},
			hydraulicR: 0.24,
			hydraulicM: 0.90,
			hazard:     [3]float32{0.88, 0.28, 0.10},
			missile:    [3]float32{0.82, 0.84, 0.86},
		}
	case mslbnMatTitanium:
		p = mslbnPalette{
			concrete:   [3]float32{0.26, 0.29, 0.33},
			concreteR:  0.62,
			concreteM:  0.35,
			steel:      [3]float32{0.34, 0.38, 0.44},
			steelR:     0.36,
			steelM:     0.86,
			door:       [3]float32{0.42, 0.47, 0.54},
			doorR:      0.34,
			doorM:      0.84,
			hydraulic:  [3]float32{0.68, 0.72, 0.76},
			hydraulicR: 0.20,
			hydraulicM: 0.92,
			hazard:     [3]float32{0.92, 0.52, 0.08},
			missile:    [3]float32{0.86, 0.88, 0.90},
		}
	default: // concrete
		p = mslbnPalette{
			concrete:   [3]float32{0.48, 0.49, 0.48},
			concreteR:  0.90,
			concreteM:  0.03,
			steel:      [3]float32{0.24, 0.26, 0.28},
			steelR:     0.50,
			steelM:     0.76,
			door:       [3]float32{0.38, 0.40, 0.42},
			doorR:      0.66,
			doorM:      0.48,
			hydraulic:  [3]float32{0.62, 0.65, 0.68},
			hydraulicR: 0.26,
			hydraulicM: 0.88,
			hazard:     [3]float32{0.92, 0.66, 0.08},
			missile:    [3]float32{0.76, 0.77, 0.74},
		}
	}

	if lit {
		if style == mslbnStyleOrbital {
			p.strobeCol = [3]float32{1.0, 0.32, 0.08}
			p.strobeEm = math3d.Vec3{X: 3.4, Y: 0.9, Z: 0.15}
			p.lightCol = [3]float32{0.55, 0.88, 1.0}
			p.lightEm = math3d.Vec3{X: 1.0, Y: 2.2, Z: 3.0}
		} else {
			p.strobeCol = [3]float32{0.96, 0.18, 0.10}
			p.strobeEm = math3d.Vec3{X: 3.2, Y: 0.45, Z: 0.15}
			p.lightCol = [3]float32{1.0, 0.86, 0.56}
			p.lightEm = math3d.Vec3{X: 2.4, Y: 1.8, Z: 0.85}
		}
	} else {
		p.strobeCol = [3]float32{0.34, 0.10, 0.08}
		p.lightCol = [3]float32{0.36, 0.38, 0.40}
	}
	return p
}

func mslbnBuildScene(opts mslbnOptions) (*scenemodel.Built, mslbnReport, error) {
	if !mslbnValidStyle(opts.Style) {
		return nil, mslbnReport{}, fmt.Errorf("gen mesh silobunker: unsupported style %q", opts.Style)
	}
	if !mslbnValidMaterial(opts.Material) {
		return nil, mslbnReport{}, fmt.Errorf("gen mesh silobunker: unsupported material %q", opts.Material)
	}

	b := mslbnNewBuckets()
	rng := mslbnNewRNG(opts.Seed)

	switch opts.Style {
	case mslbnStyleICBM:
		mslbnBuildICBM(b, opts, rng)
	case mslbnStylePillbox:
		mslbnBuildPillbox(b, opts, rng)
	case mslbnStyleOrbital:
		mslbnBuildOrbital(b, opts, rng)
	}

	// Ground strictly at y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shiftY := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	pal := mslbnMaterialPalette(opts.Material, opts.Style, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mslbnSpecMat struct {
		mesh *mslbnSubmesh
		mat  scenemodel.Material
	}
	specs := []mslbnSpecMat{
		{b.concrete, makeMat("silo_reinforced_concrete", pal.concrete, pal.concreteR, pal.concreteM, math3d.Vec3{})},
		{b.steel, makeMat("silo_structural_steel", pal.steel, pal.steelR, pal.steelM, math3d.Vec3{})},
		{b.door, makeMat("silo_blast_door", pal.door, pal.doorR, pal.doorM, math3d.Vec3{})},
		{b.hydraulic, makeMat("silo_hydraulic_actuator", pal.hydraulic, pal.hydraulicR, pal.hydraulicM, math3d.Vec3{})},
		{b.hazard, makeMat("silo_hazard_trim", pal.hazard, 0.44, 0.16, math3d.Vec3{})},
		{b.missile, makeMat("silo_payload_nosecone", pal.missile, 0.36, 0.38, math3d.Vec3{})},
		{b.strobe, makeMat("silo_warning_strobe", pal.strobeCol, 0.18, 0.05, pal.strobeEm)},
		{b.interiorLight, makeMat("silo_shaft_lighting", pal.lightCol, 0.22, 0.04, pal.lightEm)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		matNames = append(matNames, s.mat.Name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("silo_bunker")
	if err := root.AddChild(node); err != nil {
		return nil, mslbnReport{}, fmt.Errorf("gen mesh silobunker: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"silo_bunker": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "silo_bunker",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mslbnReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Open:        opts.Open,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mslbnCleanVec3(bMin),
		BoundsMax:   mslbnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mslbnWriteGLB(outPath string, opts mslbnOptions) (mslbnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mslbnReport{}, errors.New("gen mesh silobunker: output path is required")
	}
	built, rep, err := mslbnBuildScene(opts)
	if err != nil {
		return mslbnReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mslbnReport{}, fmt.Errorf("gen mesh silobunker: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mslbnReport{}, fmt.Errorf("gen mesh silobunker: mkdir: %w", err)
	}
	if err := mslbnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mslbnReport{}, fmt.Errorf("gen mesh silobunker: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mslbnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsilobunker-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func mslbnCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
