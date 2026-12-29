package meshsp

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
	msprhStylePendent    = "pendent"
	msprhStyleIndustrial = "industrial"
	msprhStyleLawn       = "lawn"

	msprhMatBrass   = "brass"
	msprhMatChrome  = "chrome"
	msprhMatBronze  = "bronze"
	msprhMatPainted = "painted"
	msprhMatTurf    = "turf"

	msprhDefaultStyle = msprhStylePendent
	msprhDefaultSeed  = int64(1)

	msprhMinDim = 0.04
	msprhMaxDim = 4.0
)

var MeshsprinklerheadCommand = &clikit.Command{
	Name:    "meshsprinklerhead",
	Summary: "Generate procedural ceiling fire-suppression and lawn irrigation sprinkler head GLBs (pendent, industrial, lawn)",
	Define:  msprhDefine,
}

type msprhOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Cage     bool
	Pipe     bool
	Material string
	Seed     int64
}

type msprhReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Cage      bool       `json:"cage"`
	Pipe      bool       `json:"pipe"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msprhResult struct {
	clikit.Result
	msprhReport
}

func msprhValidStyle(s string) bool {
	switch s {
	case msprhStylePendent, msprhStyleIndustrial, msprhStyleLawn:
		return true
	default:
		return false
	}
}

func msprhValidMaterial(m string) bool {
	switch m {
	case msprhMatBrass, msprhMatChrome, msprhMatBronze, msprhMatPainted, msprhMatTurf:
		return true
	default:
		return false
	}
}

func msprhDefaultDimsForStyle(style string) (w, d, h float64) {
	switch style {
	case msprhStyleIndustrial:
		return 0.28, 0.28, 0.26
	case msprhStyleLawn:
		return 0.42, 0.24, 0.22
	default:
		return 0.24, 0.24, 0.22
	}
}

func msprhDefaultCageForStyle(style string) bool {
	return style == msprhStyleIndustrial
}

func msprhDefaultPipeForStyle(style string) bool {
	return style != msprhStyleLawn
}

func msprhDefaultMaterialForStyle(style string) string {
	switch style {
	case msprhStyleIndustrial:
		return msprhMatBronze
	case msprhStyleLawn:
		return msprhMatTurf
	default:
		return msprhMatBrass
	}
}

func msprhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		cage     bool
		pipe     bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", msprhDefaultStyle, "sprinkler `style`: pendent, industrial, or lawn")
	fs.Float64Var(&width, "width", 0, "overall assembly `width` in meters (0.04..4.0; 0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall assembly `depth` in meters (0.04..4.0; 0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall assembly `height` in meters (0.04..4.0; 0 uses style default)")
	fs.BoolVar(&cage, "cage", false, "include protective wire impact guard cage (default true for industrial)")
	fs.BoolVar(&pipe, "pipe", true, "include red-painted overhead steel fire-pipe tee fitting (default false for lawn)")
	fs.StringVar(&material, "material", "", "material `preset`: brass, chrome, bronze, painted, or turf (empty uses style default)")
	fs.Int64Var(&seed, "seed", msprhDefaultSeed, "deterministic PRNG `seed` for detail and orientation variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sprinklerhead takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sprinklerhead needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !msprhValidStyle(styleNorm) {
			return clikit.Usagef("-style must be pendent, industrial, or lawn, got %q", style)
		}

		explicit := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			explicit[f.Name] = true
		})

		defW, defD, defH := msprhDefaultDimsForStyle(styleNorm)
		if !explicit["width"] && width == 0 {
			width = defW
		}
		if !explicit["depth"] && depth == 0 {
			depth = defD
		}
		if !explicit["height"] && height == 0 {
			height = defH
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < msprhMinDim || width > msprhMaxDim {
			return clikit.Usagef("-width must be finite and in [%.2f, %.2f], got %v", msprhMinDim, msprhMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < msprhMinDim || depth > msprhMaxDim {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.2f], got %v", msprhMinDim, msprhMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < msprhMinDim || height > msprhMaxDim {
			return clikit.Usagef("-height must be finite and in [%.2f, %.2f], got %v", msprhMinDim, msprhMaxDim, height)
		}

		if !explicit["cage"] {
			cage = msprhDefaultCageForStyle(styleNorm)
		}
		if !explicit["pipe"] {
			pipe = msprhDefaultPipeForStyle(styleNorm)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm == "" {
			matNorm = msprhDefaultMaterialForStyle(styleNorm)
		}
		if !msprhValidMaterial(matNorm) {
			return clikit.Usagef("-material must be brass, chrome, bronze, painted, or turf, got %q", material)
		}

		opts := msprhOptions{
			Style:    styleNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Cage:     cage,
			Pipe:     pipe,
			Material: matNorm,
			Seed:     seed,
		}

		rep, err := msprhWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msprhResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsprinklerhead"},
			msprhReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.3f, depth=%.3f, height=%.3f, cage=%t, pipe=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Cage, rep.Pipe, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type msprhRNG struct {
	state uint64
}

func msprhNewRNG(seed int64) *msprhRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msprhRNG{state: s}
}

func (r *msprhRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *msprhRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msprhRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *msprhRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type msprhTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func msprhIdentity() msprhTransform {
	return msprhTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func msprhTranslate(x, y, z float64) msprhTransform {
	t := msprhIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func msprhRotX(rad float64) msprhTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return msprhTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func msprhRotY(rad float64) msprhTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return msprhTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func msprhRotZ(rad float64) msprhTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return msprhTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t msprhTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t msprhTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t msprhTransform) then(local msprhTransform) msprhTransform {
	return msprhTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t msprhTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t msprhTransform) normal(x, y, z float64) math3d.Vec3 {
	v := t.vec(x, y, z)
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / n
	return math3d.Vec3{X: float32(v[0] * inv), Y: float32(v[1] * inv), Z: float32(v[2] * inv)}
}

func msprhSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func msprhCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func msprhDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func msprhNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

// -----------------------------------------------------------------------------
// Submesh accumulator & primitive builders
// -----------------------------------------------------------------------------

type msprhSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msprhBuckets struct {
	body       *msprhSubmesh
	accent     *msprhSubmesh
	escutcheon *msprhSubmesh
	pipe       *msprhSubmesh
	cage       *msprhSubmesh
	glass      *msprhSubmesh
	bulbFluid  *msprhSubmesh
	darkMetal  *msprhSubmesh
	plastic    *msprhSubmesh
}

func msprhNewBuckets() *msprhBuckets {
	return &msprhBuckets{
		body:       &msprhSubmesh{},
		accent:     &msprhSubmesh{},
		escutcheon: &msprhSubmesh{},
		pipe:       &msprhSubmesh{},
		cage:       &msprhSubmesh{},
		glass:      &msprhSubmesh{},
		bulbFluid:  &msprhSubmesh{},
		darkMetal:  &msprhSubmesh{},
		plastic:    &msprhSubmesh{},
	}
}

func (b *msprhBuckets) all() []*msprhSubmesh {
	return []*msprhSubmesh{
		b.body,
		b.accent,
		b.escutcheon,
		b.pipe,
		b.cage,
		b.glass,
		b.bulbFluid,
		b.darkMetal,
		b.plastic,
	}
}

func (m *msprhSubmesh) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, uv)
	return idx
}

func (m *msprhSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msprhSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *msprhSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := msprhSub3(p1, p0)
	e2 := msprhSub3(p2, p0)
	n := msprhNorm3(msprhCross3(e1, e2))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	w := math.Sqrt(msprhDot3(e1, e1)) * uvScale
	hVec := msprhSub3(p3, p0)
	h := math.Sqrt(msprhDot3(hVec, hVec)) * uvScale
	v0 := m.addVertex(math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])}, nv, math3d.Vec2{X: 0, Y: 0})
	v1 := m.addVertex(math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])}, nv, math3d.Vec2{X: float32(w), Y: 0})
	v2 := m.addVertex(math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])}, nv, math3d.Vec2{X: float32(w), Y: float32(h)})
	v3 := m.addVertex(math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])}, nv, math3d.Vec2{X: 0, Y: float32(h)})
	m.addQuad(v0, v1, v2, v3)
}

func (m *msprhSubmesh) addBox(t msprhTransform, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n    [3]float64
		pts  [4][3]float64
		u, v float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, sx, sy},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, sx, sy},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, sz, sy},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, sz, sy},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, sx, sz},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, sx, sz},
	}
	for _, f := range faces {
		nv := t.normal(f.n[0], f.n[1], f.n[2])
		v0 := m.addVertex(t.point(f.pts[0][0], f.pts[0][1], f.pts[0][2]), nv, math3d.Vec2{X: 0, Y: 0})
		v1 := m.addVertex(t.point(f.pts[1][0], f.pts[1][1], f.pts[1][2]), nv, math3d.Vec2{X: float32(f.u), Y: 0})
		v2 := m.addVertex(t.point(f.pts[2][0], f.pts[2][1], f.pts[2][2]), nv, math3d.Vec2{X: float32(f.u), Y: float32(f.v)})
		v3 := m.addVertex(t.point(f.pts[3][0], f.pts[3][1], f.pts[3][2]), nv, math3d.Vec2{X: 0, Y: float32(f.v)})
		m.addQuad(v0, v1, v2, v3)
	}
}

func (m *msprhSubmesh) addCylinder(t msprhTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	nySlope := 0.0
	nrSlope := 1.0
	if slopeLen > 1e-12 {
		nySlope = dr / slopeLen
		nrSlope = height / slopeLen
	}

	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nv := t.normal(ca*nrSlope, nySlope, sa*nrSlope)
		m.addVertex(t.point(ca*rBot, -hy, sa*rBot), nv, math3d.Vec2{X: float32(u), Y: 0})
		m.addVertex(t.point(ca*rTop, hy, sa*rTop), nv, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.addQuad(i0, i1, i3, i2)
	}

	if capBot && rBot > 1e-9 {
		nBot := t.normal(0, -1, 0)
		center := m.addVertex(t.point(0, -hy, 0), nBot, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(t.point(ca*rBot, -hy, sa*rBot), nBot, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring+uint32(i), ring+uint32(i+1))
		}
	}

	if capTop && rTop > 1e-9 {
		nTop := t.normal(0, 1, 0)
		center := m.addVertex(t.point(0, hy, 0), nTop, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(t.point(ca*rTop, hy, sa*rTop), nTop, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 - 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, ring+uint32(i+1), ring+uint32(i))
		}
	}
}

// addHexPrism creates a crisp 6-sided wrenching hex body with flat-shaded faces and top/bottom caps.
func (m *msprhSubmesh) addHexPrism(t msprhTransform, radius, height float64) {
	hy := height * 0.5
	const sides = 6
	for i := 0; i < sides; i++ {
		a0 := float64(i) * (2.0 * math.Pi / sides)
		a1 := float64(i+1) * (2.0 * math.Pi / sides)
		p0 := t.point3(math.Cos(a0)*radius, -hy, math.Sin(a0)*radius)
		p1 := t.point3(math.Cos(a0)*radius, hy, math.Sin(a0)*radius)
		p2 := t.point3(math.Cos(a1)*radius, hy, math.Sin(a1)*radius)
		p3 := t.point3(math.Cos(a1)*radius, -hy, math.Sin(a1)*radius)
		m.addFlatQuad(p0, p1, p2, p3, 8.0)
	}
	nTop := t.normal(0, 1, 0)
	cTop := m.addVertex(t.point(0, hy, 0), nTop, math3d.Vec2{X: 0.5, Y: 0.5})
	ringTop := uint32(len(m.positions))
	for i := 0; i <= sides; i++ {
		a := float64(i) * (2.0 * math.Pi / sides)
		ca, sa := math.Cos(a), math.Sin(a)
		m.addVertex(t.point(ca*radius, hy, sa*radius), nTop, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 - 0.5*sa)})
	}
	for i := 0; i < sides; i++ {
		m.addTri(cTop, ringTop+uint32(i+1), ringTop+uint32(i))
	}

	nBot := t.normal(0, -1, 0)
	cBot := m.addVertex(t.point(0, -hy, 0), nBot, math3d.Vec2{X: 0.5, Y: 0.5})
	ringBot := uint32(len(m.positions))
	for i := 0; i <= sides; i++ {
		a := float64(i) * (2.0 * math.Pi / sides)
		ca, sa := math.Cos(a), math.Sin(a)
		m.addVertex(t.point(ca*radius, -hy, sa*radius), nBot, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := 0; i < sides; i++ {
		m.addTri(cBot, ringBot+uint32(i), ringBot+uint32(i+1))
	}
}

// addThreadedCylinder creates machined annular V-threads along local Y.
func (m *msprhSubmesh) addThreadedCylinder(t msprhTransform, rOuter, rRoot, height float64, turns, segs int) {
	if turns < 1 {
		turns = 1
	}
	pitch := height / float64(turns)
	yStart := -height * 0.5
	for i := 0; i < turns; i++ {
		y0 := yStart + float64(i)*pitch
		yMid := y0 + pitch*0.5
		m.addCylinder(t.then(msprhTranslate(0, (y0+yMid)*0.5, 0)), rRoot, rOuter, pitch*0.5, segs, i == 0, false)
		m.addCylinder(t.then(msprhTranslate(0, (yMid+y0+pitch)*0.5, 0)), rOuter, rRoot, pitch*0.5, segs, false, i == turns-1)
	}
}

func (m *msprhSubmesh) addSphere(t msprhTransform, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	base := uint32(len(m.positions))
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			// Exact ellipsoid normal scales inversely with radii.
			gnx, gny, gnz := nx/rx, ny/ry, nz/rz
			m.addVertex(t.point(nx*rx, ny*ry, nz*rz), t.normal(gnx, gny, gnz), math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(lonSegs + 1)
	for lat := 0; lat < latSegs; lat++ {
		for lon := 0; lon < lonSegs; lon++ {
			i0 := base + uint32(lat)*stride + uint32(lon)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if lat > 0 {
				m.addTri(i0, i1, i2)
			}
			if lat < latSegs-1 {
				m.addTri(i1, i3, i2)
			}
		}
	}
}

func (m *msprhSubmesh) addTorus(t msprhTransform, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px, py, pz := r*ct, minorR*sp, r*st
			nx, ny, nz := cp*ct, sp, cp*st
			m.addVertex(t.point(px, py, pz), t.normal(nx, ny, nz), math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.addQuad(i0, i1, i3, i2)
		}
	}
}

// addTubePath sweeps a circular cross-section along a 3D polyline using parallel-transport frames.
func (m *msprhSubmesh) addTubePath(t msprhTransform, pts [][3]float64, radii []float64, segs int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || len(radii) != n {
		return
	}
	if segs < 5 {
		segs = 5
	}

	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		var d [3]float64
		switch i {
		case 0:
			d = msprhSub3(pts[1], pts[0])
		case n - 1:
			d = msprhSub3(pts[n-1], pts[n-2])
		default:
			d = msprhSub3(pts[i+1], pts[i-1])
		}
		tangents[i] = msprhNorm3(d)
	}

	ref := [3]float64{0, 0, 1}
	if math.Abs(msprhDot3(tangents[0], ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	norm0 := msprhNorm3(msprhCross3(tangents[0], ref))
	binorm0 := msprhNorm3(msprhCross3(tangents[0], norm0))

	normals := make([][3]float64, n)
	binormals := make([][3]float64, n)
	normals[0] = norm0
	binormals[0] = binorm0

	for i := 1; i < n; i++ {
		prevN := normals[i-1]
		tan := tangents[i]
		dot := msprhDot3(prevN, tan)
		proj := [3]float64{
			prevN[0] - dot*tan[0],
			prevN[1] - dot*tan[1],
			prevN[2] - dot*tan[2],
		}
		if msprhDot3(proj, proj) < 1e-10 {
			alt := [3]float64{0, 1, 0}
			if math.Abs(msprhDot3(tan, alt)) > 0.9 {
				alt = [3]float64{1, 0, 0}
			}
			proj = msprhCross3(tan, alt)
		}
		normals[i] = msprhNorm3(proj)
		binormals[i] = msprhNorm3(msprhCross3(tan, normals[i]))
	}

	base := uint32(len(m.positions))
	for i := 0; i < n; i++ {
		vCoord := float64(i) / float64(n-1)
		p := pts[i]
		r := radii[i]
		nVec := normals[i]
		bVec := binormals[i]
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := [3]float64{
				ca*nVec[0] + sa*bVec[0],
				ca*nVec[1] + sa*bVec[1],
				ca*nVec[2] + sa*bVec[2],
			}
			px := p[0] + dir[0]*r
			py := p[1] + dir[1]*r
			pz := p[2] + dir[2]*r
			m.addVertex(t.point(px, py, pz), t.normal(dir[0], dir[1], dir[2]), math3d.Vec2{X: float32(uCoord), Y: float32(vCoord)})
		}
	}

	stride := uint32(segs + 1)
	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			m.addQuad(i0, i1, i3, i2)
		}
	}

	if capStart && radii[0] > 1e-9 {
		tn := tangents[0]
		nStart := t.normal(-tn[0], -tn[1], -tn[2])
		center := m.addVertex(t.point(pts[0][0], pts[0][1], pts[0][2]), nStart, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := uint32(len(m.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := pts[0][0] + (ca*normals[0][0]+sa*binormals[0][0])*radii[0]
			py := pts[0][1] + (ca*normals[0][1]+sa*binormals[0][1])*radii[0]
			pz := pts[0][2] + (ca*normals[0][2]+sa*binormals[0][2])*radii[0]
			m.addVertex(t.point(px, py, pz), nStart, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for j := 0; j < segs; j++ {
			m.addTri(center, ring+uint32(j+1), ring+uint32(j))
		}
	}

	if capEnd && radii[n-1] > 1e-9 {
		tn := tangents[n-1]
		nEnd := t.normal(tn[0], tn[1], tn[2])
		center := m.addVertex(t.point(pts[n-1][0], pts[n-1][1], pts[n-1][2]), nEnd, math3d.Vec2{X: 0.5, Y: 0.5})
		ring := uint32(len(m.positions))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			px := pts[n-1][0] + (ca*normals[n-1][0]+sa*binormals[n-1][0])*radii[n-1]
			py := pts[n-1][1] + (ca*normals[n-1][1]+sa*binormals[n-1][1])*radii[n-1]
			pz := pts[n-1][2] + (ca*normals[n-1][2]+sa*binormals[n-1][2])*radii[n-1]
			m.addVertex(t.point(px, py, pz), nEnd, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for j := 0; j < segs; j++ {
			m.addTri(center, ring+uint32(j), ring+uint32(j+1))
		}
	}
}

// addStarDeflector builds a serrated radial star deflector plate with conical dish drop.
func (m *msprhSubmesh) addStarDeflector(t msprhTransform, hubR, innerR, outerR, thickness, dishDrop float64, teeth int) {
	if teeth < 6 {
		teeth = 6
	}
	// Central hub plate.
	m.addCylinder(t, hubR, hubR*0.92, thickness*1.35, 16, true, true)

	// Serrated star tines radiating outward with slight umbrella/cup dish.
	toothArc := (2.0 * math.Pi) / float64(teeth)
	for i := 0; i < teeth; i++ {
		ang := float64(i) * toothArc
		halfRoot := toothArc * 0.36
		halfTip := toothArc * 0.16

		r0 := innerR
		r1 := outerR
		yTop0 := thickness * 0.5
		yBot0 := -thickness * 0.5
		yTop1 := yTop0 + dishDrop
		yBot1 := yBot0 + dishDrop

		aL0, aR0 := ang-halfRoot, ang+halfRoot
		aL1, aR1 := ang-halfTip, ang+halfTip

		tl0 := t.point3(math.Cos(aL0)*r0, yTop0, math.Sin(aL0)*r0)
		tr0 := t.point3(math.Cos(aR0)*r0, yTop0, math.Sin(aR0)*r0)
		tr1 := t.point3(math.Cos(aR1)*r1, yTop1, math.Sin(aR1)*r1)
		tl1 := t.point3(math.Cos(aL1)*r1, yTop1, math.Sin(aL1)*r1)

		bl0 := t.point3(math.Cos(aL0)*r0, yBot0, math.Sin(aL0)*r0)
		br0 := t.point3(math.Cos(aR0)*r0, yBot0, math.Sin(aR0)*r0)
		br1 := t.point3(math.Cos(aR1)*r1, yBot1, math.Sin(aR1)*r1)
		bl1 := t.point3(math.Cos(aL1)*r1, yBot1, math.Sin(aL1)*r1)

		// Top face, bottom face, tip cap, and left/right serrated edges.
		m.addFlatQuad(tl0, tr0, tr1, tl1, 10.0)
		m.addFlatQuad(br0, bl0, bl1, br1, 10.0)
		m.addFlatQuad(tl1, tr1, br1, bl1, 10.0)
		m.addFlatQuad(bl0, tl0, tl1, bl1, 10.0)
		m.addFlatQuad(tr0, br0, br1, tr1, 10.0)
	}
}

// -----------------------------------------------------------------------------
// Shared sub-assemblies (fire-pipe tee, wire impact guard cage, thermal bulb)
// -----------------------------------------------------------------------------

// msprhBuildFirePipeTee adds a red-painted overhead steel fire-pipe tee fitting along X.
// dropDir is -1 for downward pendent drop, +1 for upward industrial riser.
func msprhBuildFirePipeTee(b *msprhBuckets, centerY, spanX, pipeR, dropDir, dropLen float64, withHangers bool) {
	if spanX < pipeR*6 {
		spanX = pipeR * 6
	}
	// Horizontal steel main pipe along X.
	horiz := msprhTranslate(0, centerY, 0).then(msprhRotZ(math.Pi * 0.5))
	b.pipe.addCylinder(horiz, pipeR, pipeR, spanX, 20, true, true)

	// Grooved Victaulic coupling collars & bolt lugs near both pipe ends.
	for _, side := range []float64{-1, 1} {
		cx := side * (spanX*0.5 - pipeR*1.15)
		ct := msprhTranslate(cx, centerY, 0).then(msprhRotZ(math.Pi * 0.5))
		b.pipe.addCylinder(ct, pipeR*1.26, pipeR*1.26, pipeR*1.15, 20, true, true)
		b.darkMetal.addTorus(msprhTranslate(cx-side*pipeR*0.58, centerY, 0).then(msprhRotZ(math.Pi*0.5)), pipeR*1.04, pipeR*0.10, 18, 8)
		// Coupling bolt ears.
		for _, bz := range []float64{-1, 1} {
			b.darkMetal.addBox(msprhTranslate(cx, centerY, bz*pipeR*1.32), pipeR*0.65, pipeR*0.42, pipeR*0.45)
			b.accent.addHexPrism(msprhTranslate(cx, centerY+pipeR*0.26, bz*pipeR*1.32), pipeR*0.18, pipeR*0.18)
		}
	}

	// Central cast tee junction bulge with rolled shoulder collars.
	b.pipe.addCylinder(horiz, pipeR*1.34, pipeR*1.34, pipeR*3.0, 20, true, true)
	for _, side := range []float64{-1, 1} {
		b.pipe.addTorus(msprhTranslate(side*pipeR*1.48, centerY, 0).then(msprhRotZ(math.Pi*0.5)), pipeR*1.28, pipeR*0.16, 18, 8)
	}

	// Vertical branch hub + reducer shoulder + drop/riser nipple.
	branchHubY := centerY + dropDir*(pipeR*1.05)
	b.pipe.addCylinder(msprhTranslate(0, branchHubY, 0), pipeR*1.20, pipeR*1.20, pipeR*1.35, 20, true, true)
	b.pipe.addTorus(msprhTranslate(0, centerY+dropDir*pipeR*1.65, 0), pipeR*1.12, pipeR*0.14, 18, 8)

	nippleMidY := centerY + dropDir*(pipeR*1.55+dropLen*0.5)
	b.pipe.addCylinder(msprhTranslate(0, nippleMidY, 0), pipeR*0.72, pipeR*0.72, dropLen, 18, true, true)
	b.darkMetal.addHexPrism(msprhTranslate(0, centerY+dropDir*(pipeR*1.55+dropLen*0.28), 0), pipeR*0.92, pipeR*0.48)

	// Optional ceiling clevis hangers flanking the tee.
	if withHangers && spanX > pipeR*8 {
		for _, side := range []float64{-1, 1} {
			hx := side * spanX * 0.31
			b.darkMetal.addTorus(msprhTranslate(hx, centerY, 0).then(msprhRotZ(math.Pi*0.5)), pipeR*1.12, pipeR*0.12, 18, 8)
			b.darkMetal.addBox(msprhTranslate(hx, centerY+pipeR*1.38, 0), pipeR*0.45, pipeR*0.55, pipeR*0.55)
			b.accent.addThreadedCylinder(msprhTranslate(hx, centerY+pipeR*2.05, 0), pipeR*0.20, pipeR*0.16, pipeR*1.1, 5, 10)
		}
	}
}

// msprhBuildThermalBulb builds the clear borosilicate glass thermal capsule and inner red alcohol fluid column.
func msprhBuildThermalBulb(b *msprhBuckets, centerY, bulbLen, bulbR float64) {
	bodyH := bulbLen * 0.62
	// Clear glass outer capsule.
	b.glass.addCylinder(msprhTranslate(0, centerY, 0), bulbR, bulbR, bodyH, 16, false, false)
	b.glass.addSphere(msprhTranslate(0, centerY+bodyH*0.5, 0), bulbR, bulbR*1.15, bulbR, 8, 14)
	b.glass.addSphere(msprhTranslate(0, centerY-bodyH*0.5, 0), bulbR, bulbR*1.15, bulbR, 8, 14)
	// Tiny heat-sealed glass tip nipple at top end.
	b.glass.addCylinder(msprhTranslate(0, centerY+bodyH*0.5+bulbR*1.25, 0), bulbR*0.35, bulbR*0.12, bulbR*0.65, 10, true, true)

	// Inner red liquid thermal alcohol column (leaving a tiny air-bubble expansion gap near the top).
	fluidR := bulbR * 0.68
	fluidH := bodyH * 0.86
	fluidY := centerY - bodyH*0.08
	b.bulbFluid.addCylinder(msprhTranslate(0, fluidY, 0), fluidR, fluidR, fluidH, 14, true, true)
	b.bulbFluid.addSphere(msprhTranslate(0, fluidY-fluidH*0.5, 0), fluidR, fluidR*0.95, fluidR, 6, 12)
}

// msprhBuildWireCage builds a protective galvanized steel wire impact guard cage around the sprinkler head.
// dir = -1 for pendent (opens downward from clampY), dir = +1 for upright (opens upward from clampY).
func msprhBuildWireCage(b *msprhBuckets, clampY, cageLen, clampR, maxR, wireR, dir float64, ribCount int) {
	if ribCount < 4 {
		ribCount = 4
	}
	// Split steel mounting clamp collar + twin clamping bolt ears.
	b.cage.addCylinder(msprhTranslate(0, clampY, 0), clampR*1.12, clampR*1.12, wireR*4.2, 20, true, true)
	for _, side := range []float64{-1, 1} {
		b.darkMetal.addBox(msprhTranslate(side*(clampR*1.28), clampY, 0), wireR*3.5, wireR*3.6, wireR*2.4)
		b.accent.addHexPrism(msprhTranslate(side*(clampR*1.28), clampY, wireR*1.55).then(msprhRotX(math.Pi*0.5)), wireR*1.15, wireR*1.1)
	}

	// Curved vertical wire guard ribs arcing outward and converging to the outer halo ring.
	endY := clampY + dir*cageLen
	endR := maxR * 0.54
	for i := 0; i < ribCount; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(ribCount))
		ca, sa := math.Cos(ang), math.Sin(ang)
		const steps = 10
		pts := make([][3]float64, steps+1)
		rads := make([]float64, steps+1)
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			y := clampY + dir*(cageLen*t)
			// Smooth bell profile that bows outward around the yoke & deflector, then tucks in.
			bulge := math.Sin(t * math.Pi)
			r := clampR*(1-t) + endR*t + (maxR-0.5*(clampR+endR))*math.Pow(bulge, 0.72)
			pts[s] = [3]float64{ca * r, y, sa * r}
			rads[s] = wireR
		}
		b.cage.addTubePath(msprhIdentity(), pts, rads, 8, true, true)
	}

	// Horizontal welded guard rings along the cage height.
	ringFracs := []float64{0.34, 0.68, 1.0}
	for _, frac := range ringFracs {
		y := clampY + dir*(cageLen*frac)
		bulge := math.Sin(frac * math.Pi)
		r := clampR*(1-frac) + endR*frac + (maxR-0.5*(clampR+endR))*math.Pow(bulge, 0.72)
		b.cage.addTorus(msprhTranslate(0, y, 0), r, wireR*0.95, 24, 8)
	}

	// Protective crossed end-guard wires spanning the outer halo ring.
	for i := 0; i < 2; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := [][3]float64{
			{-ca * endR, endY, -sa * endR},
			{0, endY + dir*wireR*2.2, 0},
			{ca * endR, endY, sa * endR},
		}
		b.cage.addTubePath(msprhIdentity(), pts, []float64{wireR * 0.9, wireR * 0.9, wireR * 0.9}, 8, true, true)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Commercial Brass Pendent Fire Sprinkler Head
// -----------------------------------------------------------------------------

func msprhBuildPendent(b *msprhBuckets, opts msprhOptions, rng *msprhRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	ref := math.Min(math.Min(w, d), h)
	headR := ref * 0.165
	if headR < 0.012 {
		headR = 0.012
	}

	yaw := rng.rangeF(-0.35, 0.35)
	headRot := msprhRotY(yaw)

	// Vertical layout from top (pipe) down to bottom (star deflector).
	pipeR := ref * 0.115
	escutcheonY := h * 0.56
	if opts.Pipe {
		pipeCenterY := h - pipeR*1.6
		dropLen := pipeCenterY - pipeR*1.55 - escutcheonY
		if dropLen < pipeR*0.8 {
			dropLen = pipeR * 0.8
			escutcheonY = pipeCenterY - pipeR*1.55 - dropLen
		}
		msprhBuildFirePipeTee(b, pipeCenterY, w, pipeR, -1.0, dropLen, true)
	} else {
		escutcheonY = h * 0.86
	}

	// Ceiling recessed escutcheon trim ring plate.
	escOuterR := math.Min(d*0.42, headR*2.85)
	escH := headR * 0.58
	b.escutcheon.addCylinder(msprhTranslate(0, escutcheonY, 0), escOuterR*0.88, escOuterR, escH, 28, true, true)
	b.escutcheon.addTorus(msprhTranslate(0, escutcheonY+escH*0.42, 0), escOuterR*0.97, escH*0.24, 28, 10)
	b.escutcheon.addCylinder(msprhTranslate(0, escutcheonY-escH*0.55, 0), headR*1.38, escOuterR*0.62, escH*0.68, 24, true, true)

	// Threaded brass NPT inlet stem + hex wrenching body + nozzle orifice cap.
	threadH := headR * 0.95
	threadY := escutcheonY - escH*0.70 - threadH*0.45
	b.accent.addThreadedCylinder(headRot.then(msprhTranslate(0, threadY, 0)), headR*0.72, headR*0.60, threadH, 6, 18)

	hexH := headR * 0.64
	hexY := threadY - threadH*0.5 - hexH*0.45
	b.body.addHexPrism(headRot.then(msprhTranslate(0, hexY, 0)), headR*0.96, hexH)
	b.accent.addCylinder(headRot.then(msprhTranslate(0, hexY-hexH*0.52, 0)), headR*0.68, headR*0.82, headR*0.24, 18, true, true)
	// Orifice sealing pip cap + black rubber gasket ring.
	b.darkMetal.addTorus(headRot.then(msprhTranslate(0, hexY-hexH*0.66, 0)), headR*0.42, headR*0.09, 16, 8)
	b.accent.addCylinder(headRot.then(msprhTranslate(0, hexY-hexH*0.78, 0)), headR*0.36, headR*0.44, headR*0.20, 14, true, true)

	// Curved twin yoke frame arms sweeping down to the central deflector boss.
	yokeTopY := hexY - hexH*0.20
	yokeLen := math.Max(headR*2.65, escutcheonY*0.62)
	bossY := yokeTopY - yokeLen
	armSpan := headR * 1.38
	armRad := headR * 0.165

	for _, side := range []float64{-1, 1} {
		const steps = 12
		pts := make([][3]float64, steps+1)
		rads := make([]float64, steps+1)
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			y := yokeTopY - yokeLen*t
			// S-curve bow outward around the thermal bulb, then converge into the bottom boss.
			x := side * (headR*0.72*(1-t) + headR*0.24*t + (armSpan-headR*0.50)*math.Sin(t*math.Pi)*math.Pow(1-0.25*t, 0.6))
			pts[s] = [3]float64{x, y, 0}
			rads[s] = armRad * (1.12 - 0.30*t)
		}
		b.body.addTubePath(headRot, pts, rads, 10, true, true)

		// Cast outer reinforcement spine rib along each yoke arm.
		spinePts := make([][3]float64, steps+1)
		spineRads := make([]float64, steps+1)
		for s := 0; s <= steps; s++ {
			spinePts[s] = [3]float64{pts[s][0] * 1.07, pts[s][1], 0}
			spineRads[s] = rads[s] * 0.45
		}
		b.accent.addTubePath(headRot, spinePts, spineRads, 6, true, true)
	}

	// Lower yoke boss hub + knurled brass compression screw.
	b.body.addCylinder(headRot.then(msprhTranslate(0, bossY, 0)), headR*0.40, headR*0.54, headR*0.62, 16, true, true)
	b.accent.addHexPrism(headRot.then(msprhTranslate(0, bossY+headR*0.36, 0)), headR*0.28, headR*0.24)

	// Red liquid thermal glass bulb seated axially between orifice cap and compression screw.
	bulbTop := hexY - hexH*0.86
	bulbBot := bossY + headR*0.44
	bulbLen := bulbTop - bulbBot
	if bulbLen > headR*0.6 {
		msprhBuildThermalBulb(b, (bulbTop+bulbBot)*0.5, bulbLen, headR*0.23)
	}

	// Serrated star deflector plate mounted beneath the bottom boss.
	deflectorY := bossY - headR*0.48
	teeth := 12 + rng.intN(3)*2
	b.accent.addStarDeflector(
		headRot.then(msprhTranslate(0, deflectorY, 0)),
		headR*0.54,
		headR*0.50,
		headR*1.48,
		headR*0.13,
		-headR*0.18,
		teeth,
	)
	// Central dispersion cone on the deflector face.
	b.body.addCylinder(headRot.then(msprhTranslate(0, deflectorY+headR*0.18, 0)), headR*0.30, headR*0.08, headR*0.32, 14, true, true)

	// Optional protective wire impact guard cage.
	if opts.Cage {
		cageTopY := hexY + hexH*0.10
		cageLen := (cageTopY - deflectorY) + headR*0.72
		msprhBuildWireCage(b, cageTopY, cageLen, headR*1.12, headR*2.08, headR*0.075, -1.0, 6)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Industrial Caged Upright Warehouse Fire Sprinkler Assembly
// -----------------------------------------------------------------------------

func msprhBuildIndustrial(b *msprhBuckets, opts msprhOptions, rng *msprhRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	ref := math.Min(math.Min(w, d), h)
	headR := ref * 0.165
	if headR < 0.014 {
		headR = 0.014
	}

	yaw := rng.rangeF(-0.30, 0.30)
	headRot := msprhRotY(yaw)

	pipeR := ref * 0.125
	var baseY float64
	if opts.Pipe {
		pipeCenterY := pipeR * 1.45
		dropLen := pipeR * 1.15
		msprhBuildFirePipeTee(b, pipeCenterY, w, pipeR, +1.0, dropLen, false)
		// Heavy bolted floor/beam mounting saddle clamp beneath the pipe tee.
		for _, side := range []float64{-1, 1} {
			sx := side * w * 0.28
			b.darkMetal.addTorus(msprhTranslate(sx, pipeCenterY, 0).then(msprhRotZ(math.Pi*0.5)), pipeR*1.14, pipeR*0.13, 18, 8)
			b.darkMetal.addBox(msprhTranslate(sx, pipeCenterY-pipeR*1.18, 0), pipeR*0.52, pipeR*0.42, pipeR*0.85)
		}
		baseY = pipeCenterY + pipeR*1.55 + dropLen
	} else {
		// Compact heavy industrial flanged hex base when -pipe=false.
		baseY = headR * 0.70
		b.escutcheon.addCylinder(msprhTranslate(0, headR*0.30, 0), headR*1.90, headR*1.65, headR*0.55, 20, true, true)
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
			b.darkMetal.addHexPrism(msprhTranslate(math.Cos(ang)*headR*1.42, headR*0.62, math.Sin(ang)*headR*1.42), headR*0.20, headR*0.18)
		}
	}

	// Threaded NPT inlet + chunky industrial hex wrench body.
	threadH := headR * 0.85
	threadY := baseY + threadH*0.42
	b.accent.addThreadedCylinder(headRot.then(msprhTranslate(0, threadY, 0)), headR*0.80, headR*0.66, threadH, 6, 18)

	hexH := headR * 0.74
	hexY := threadY + threadH*0.48 + hexH*0.45
	b.body.addHexPrism(headRot.then(msprhTranslate(0, hexY, 0)), headR*1.10, hexH)
	b.accent.addCylinder(headRot.then(msprhTranslate(0, hexY+hexH*0.55, 0)), headR*0.88, headR*0.72, headR*0.26, 18, true, true)
	b.darkMetal.addTorus(headRot.then(msprhTranslate(0, hexY+hexH*0.70, 0)), headR*0.48, headR*0.10, 16, 8)

	// Reinforced upright twin yoke arms arching upward to the top deflector boss.
	yokeBotY := hexY + hexH*0.25
	availH := h - yokeBotY - headR*1.25
	yokeLen := math.Max(headR*2.75, availH*0.78)
	bossY := yokeBotY + yokeLen
	armSpan := headR * 1.48
	armRad := headR * 0.19

	for _, side := range []float64{-1, 1} {
		const steps = 12
		pts := make([][3]float64, steps+1)
		rads := make([]float64, steps+1)
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			y := yokeBotY + yokeLen*t
			x := side * (headR*0.82*(1-t) + headR*0.26*t + (armSpan-headR*0.54)*math.Sin(t*math.Pi))
			pts[s] = [3]float64{x, y, 0}
			rads[s] = armRad * (1.15 - 0.28*t)
		}
		b.body.addTubePath(headRot, pts, rads, 10, true, true)

		// Heavy warehouse gusset rib on the outer spine.
		ribPts := make([][3]float64, steps+1)
		ribRads := make([]float64, steps+1)
		for s := 0; s <= steps; s++ {
			ribPts[s] = [3]float64{pts[s][0] * 1.09, pts[s][1], 0}
			ribRads[s] = rads[s] * 0.48
		}
		b.accent.addTubePath(headRot, ribPts, ribRads, 6, true, true)
	}

	// Upper yoke boss + brass load screw.
	b.body.addCylinder(headRot.then(msprhTranslate(0, bossY, 0)), headR*0.58, headR*0.44, headR*0.64, 16, true, true)
	b.accent.addHexPrism(headRot.then(msprhTranslate(0, bossY-headR*0.36, 0)), headR*0.30, headR*0.24)

	// Red liquid thermal glass bulb seated upright inside the yoke.
	bulbBot := hexY + hexH*0.82
	bulbTop := bossY - headR*0.46
	bulbLen := bulbTop - bulbBot
	if bulbLen > headR*0.6 {
		msprhBuildThermalBulb(b, (bulbBot+bulbTop)*0.5, bulbLen, headR*0.25)
	}

	// Umbrella-dished upright serrated star deflector plate (characteristic downward-angled tines).
	deflectorY := bossY + headR*0.48
	teeth := 14 + rng.intN(2)*2
	b.accent.addStarDeflector(
		headRot.then(msprhTranslate(0, deflectorY, 0)),
		headR*0.62,
		headR*0.56,
		headR*1.68,
		headR*0.14,
		-headR*0.34,
		teeth,
	)
	// Top retaining hex locknut on the deflector crown.
	b.body.addHexPrism(headRot.then(msprhTranslate(0, deflectorY+headR*0.24, 0)), headR*0.34, headR*0.26)

	// Heavy-duty wire impact guard cage (enabled by default for industrial).
	if opts.Cage {
		cageBaseY := hexY - hexH*0.08
		cageLen := (deflectorY - cageBaseY) + headR*0.95
		msprhBuildWireCage(b, cageBaseY, cageLen, headR*1.26, headR*2.32, headR*0.088, +1.0, 8)
		// Stamped warehouse inspection tag attached to the cage collar.
		b.accent.addBox(headRot.then(msprhTranslate(headR*1.58, cageBaseY-headR*0.42, headR*0.25)).then(msprhRotZ(0.18)), headR*0.46, headR*0.72, headR*0.06)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Pop-Up Oscillating / Impact Turf Lawn Sprinkler
// -----------------------------------------------------------------------------

func msprhBuildLawn(b *msprhBuckets, opts msprhOptions, rng *msprhRNG) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	ref := math.Min(math.Min(w, d), h)
	baseR := math.Min(d*0.28, ref*0.32)
	if baseR < 0.018 {
		baseR = 0.018
	}

	// Optional underground/surface supply pipe tee manifold beneath the sled base.
	sledBaseY := 0.0
	if opts.Pipe {
		pipeR := ref * 0.095
		pipeCenterY := pipeR * 1.35
		dropLen := pipeR * 0.90
		msprhBuildFirePipeTee(b, pipeCenterY, w*0.92, pipeR, +1.0, dropLen, false)
		sledBaseY = pipeCenterY + pipeR*1.45 + dropLen
	}

	// Dual curved turf sled runners along X with upturned ski tips.
	runnerZ := d * 0.36
	runnerR := ref * 0.036
	halfRunX := w * 0.44
	for _, zSide := range []float64{-1, 1} {
		z := zSide * runnerZ
		pts := [][3]float64{
			{-halfRunX, sledBaseY + runnerR*3.4, z},
			{-halfRunX * 0.84, sledBaseY + runnerR*1.2, z},
			{-halfRunX * 0.45, sledBaseY + runnerR, z},
			{0, sledBaseY + runnerR, z},
			{halfRunX * 0.45, sledBaseY + runnerR, z},
			{halfRunX * 0.84, sledBaseY + runnerR*1.2, z},
			{halfRunX, sledBaseY + runnerR*3.4, z},
		}
		rads := []float64{runnerR, runnerR, runnerR, runnerR, runnerR, runnerR, runnerR}
		b.darkMetal.addTubePath(msprhIdentity(), pts, rads, 10, true, true)
	}

	// Cross-brace sled rails connecting the front and rear runners.
	for _, xFrac := range []float64{-0.58, 0.58} {
		cx := halfRunX * xFrac
		b.body.addBox(msprhTranslate(cx, sledBaseY+runnerR*1.45, 0), runnerR*2.1, runnerR*1.25, runnerZ*2.02)
	}
	// Central heavy turf base deck plate + pop-up canister body + lawn-green flange collar.
	deckY := sledBaseY + runnerR*2.0
	b.body.addBox(msprhTranslate(0, deckY, 0), w*0.48, runnerR*1.6, runnerZ*1.65)
	canH := h * 0.26
	canY := deckY + runnerR*0.6 + canH*0.5
	b.body.addCylinder(msprhTranslate(0, canY, 0), baseR*1.12, baseR*1.04, canH, 24, true, true)
	b.escutcheon.addCylinder(msprhTranslate(0, canY+canH*0.46, 0), baseR*1.28, baseR*1.24, canH*0.24, 24, true, true)
	b.darkMetal.addTorus(msprhTranslate(0, canY+canH*0.56, 0), baseR*0.74, baseR*0.09, 20, 8)

	// Side garden-hose quick-connect threaded brass swivel inlet on -X side of base.
	hoseY := canY - canH*0.10
	hoseX := -baseR*1.12 - baseR*0.48
	hoseT := msprhTranslate(hoseX, hoseY, 0).then(msprhRotZ(math.Pi * 0.5))
	b.accent.addHexPrism(hoseT, baseR*0.46, baseR*0.42)
	b.accent.addThreadedCylinder(msprhTranslate(hoseX-baseR*0.48, hoseY, 0).then(msprhRotZ(math.Pi*0.5)), baseR*0.36, baseR*0.30, baseR*0.55, 5, 16)
	b.darkMetal.addTorus(msprhTranslate(hoseX-baseR*0.74, hoseY, 0).then(msprhRotZ(math.Pi*0.5)), baseR*0.32, baseR*0.06, 16, 8)

	// Pop-up telescoping riser stem + threaded brass hex collar.
	riserH := h * 0.24
	riserY := canY + canH*0.55 + riserH*0.5
	b.plastic.addCylinder(msprhTranslate(0, riserY, 0), baseR*0.56, baseR*0.52, riserH, 20, true, true)
	hexY := riserY + riserH*0.44
	b.accent.addThreadedCylinder(msprhTranslate(0, hexY-baseR*0.20, 0), baseR*0.48, baseR*0.40, baseR*0.38, 4, 16)
	b.accent.addHexPrism(msprhTranslate(0, hexY+baseR*0.10, 0), baseR*0.62, baseR*0.32)

	// Gear-drive oscillation motor housing + range-adjustment red stop tabs + pressure dome lens.
	hubY := hexY + baseR*0.62
	b.body.addBox(msprhTranslate(0, hubY, 0), baseR*1.55, baseR*0.86, baseR*1.18)
	b.glass.addSphere(msprhTranslate(0, hubY+baseR*0.44, 0), baseR*0.34, baseR*0.24, baseR*0.34, 8, 14)
	for _, side := range []float64{-1, 1} {
		tabT := msprhTranslate(side*baseR*0.52, hubY+baseR*0.10, baseR*0.62).then(msprhRotZ(side * 0.28))
		b.bulbFluid.addBox(tabT, baseR*0.24, baseR*0.44, baseR*0.18)
	}

	// Curved oscillating aluminum/brass spray tube spanning across X with micro-nozzle jets.
	barHalfX := w * 0.42
	barRise := h * 0.14
	barBaseY := hubY + baseR*0.30
	barR := baseR * 0.16
	tilt := rng.rangeF(-0.22, 0.22)
	barRot := msprhTranslate(0, barBaseY, 0).then(msprhRotX(tilt))

	const barSteps = 16
	barPts := make([][3]float64, barSteps+1)
	barRads := make([]float64, barSteps+1)
	for s := 0; s <= barSteps; s++ {
		u := float64(s)/float64(barSteps)*2.0 - 1.0 // -1..1
		x := u * barHalfX
		y := barRise * (1.0 - u*u)
		barPts[s] = [3]float64{x, y, 0}
		barRads[s] = barR
	}
	b.accent.addTubePath(barRot, barPts, barRads, 12, true, true)

	// Side pivot support yokes holding the oscillating spray bar to the sled/hub.
	for _, side := range []float64{-1, 1} {
		endX := side * barHalfX
		yokePts := [][3]float64{
			{side * baseR * 0.72, hubY - baseR*0.10, 0},
			{side * barHalfX * 0.82, hubY + baseR*0.12, 0},
			{endX, barBaseY, 0},
		}
		b.body.addTubePath(msprhIdentity(), yokePts, []float64{barR * 0.95, barR * 0.85, barR * 0.95}, 8, true, true)
		b.darkMetal.addCylinder(barRot.then(msprhTranslate(endX, 0, 0)).then(msprhRotZ(math.Pi*0.5)), barR*1.45, barR*1.45, barR*1.6, 14, true, true)
	}
	// High-vis orange/red end-cap cleaning needle plug on +X tip.
	b.bulbFluid.addCylinder(barRot.then(msprhTranslate(barHalfX+barR*1.1, 0, 0)).then(msprhRotZ(math.Pi*0.5)), barR*1.15, barR*0.72, barR*1.3, 12, true, true)

	// Precision brass micro-nozzle jets protruding along the curved spray bar.
	nozzleCount := 9 + rng.intN(3)*2
	for i := 0; i < nozzleCount; i++ {
		u := -0.82 + 1.64*float64(i)/float64(nozzleCount-1)
		x := u * barHalfX
		y := barRise * (1.0 - u*u)
		// Outward fan tilt angle so outer nozzles spray wider.
		fanAng := -u * 0.42
		nt := barRot.then(msprhTranslate(x, y, 0)).then(msprhRotZ(fanAng)).then(msprhTranslate(0, barR*1.55, 0))
		b.bulbFluid.addCylinder(nt, barR*0.44, barR*0.26, barR*1.35, 10, true, true)
	}

	// Central impact diffuser spoon & serrated dispersion star crown above the oscillating bar.
	crownY := barBaseY + barRise + barR*2.2
	b.accent.addStarDeflector(
		barRot.then(msprhTranslate(0, barRise+barR*1.85, 0)),
		barR*1.35,
		barR*1.25,
		barR*2.65,
		barR*0.42,
		-barR*0.30,
		10,
	)

	// Optional low-profile protective turf wire guard dome (sports-field / park anti-vandal guard).
	if opts.Cage {
		cageBaseY := canY + canH*0.42
		cageLen := (crownY - cageBaseY) + baseR*0.95
		msprhBuildWireCage(b, cageBaseY, cageLen, baseR*1.32, math.Max(barHalfX*0.78, baseR*2.1), baseR*0.095, +1.0, 6)
	}
}

// -----------------------------------------------------------------------------
// Material palette & scene assembly
// -----------------------------------------------------------------------------

type msprhPalette struct {
	body       scenemodel.Material
	accent     scenemodel.Material
	escutcheon scenemodel.Material
	pipe       scenemodel.Material
	cage       scenemodel.Material
	glass      scenemodel.Material
	bulbFluid  scenemodel.Material
	darkMetal  scenemodel.Material
	plastic    scenemodel.Material
}

func msprhMakeMat(name string, r, g, b, a, metallic, roughness float32, emissive [3]float32) scenemodel.Material {
	return scenemodel.Material{
		Name:      name,
		BaseColor: math3d.Vec4{X: r, Y: g, Z: b, W: a},
		Metallic:  metallic,
		Roughness: roughness,
		Emissive:  math3d.Vec3{X: emissive[0], Y: emissive[1], Z: emissive[2]},
	}
}

func msprhPaletteForMaterial(preset string) msprhPalette {
	glass := msprhMakeMat("sprinkler_glass_bulb", 0.84, 0.92, 0.96, 0.55, 0.05, 0.08, [3]float32{})
	fluid := msprhMakeMat("sprinkler_thermal_fluid", 0.86, 0.08, 0.09, 1.0, 0.0, 0.16, [3]float32{0.12, 0.01, 0.01})
	darkMetal := msprhMakeMat("sprinkler_dark_hardware", 0.14, 0.15, 0.17, 1.0, 0.50, 0.58, [3]float32{})
	plastic := msprhMakeMat("sprinkler_polymer", 0.20, 0.21, 0.23, 1.0, 0.05, 0.54, [3]float32{})
	firePipe := msprhMakeMat("sprinkler_fire_pipe_red", 0.68, 0.11, 0.10, 1.0, 0.35, 0.38, [3]float32{})
	galvCage := msprhMakeMat("sprinkler_wire_cage", 0.66, 0.68, 0.71, 1.0, 0.86, 0.34, [3]float32{})

	switch preset {
	case msprhMatChrome:
		return msprhPalette{
			body:       msprhMakeMat("sprinkler_body_chrome", 0.84, 0.86, 0.89, 1.0, 0.95, 0.14, [3]float32{}),
			accent:     msprhMakeMat("sprinkler_accent_stainless", 0.75, 0.77, 0.80, 1.0, 0.90, 0.24, [3]float32{}),
			escutcheon: msprhMakeMat("sprinkler_escutcheon_chrome", 0.86, 0.88, 0.90, 1.0, 0.95, 0.14, [3]float32{}),
			pipe:       firePipe,
			cage:       msprhMakeMat("sprinkler_cage_stainless", 0.76, 0.78, 0.81, 1.0, 0.92, 0.22, [3]float32{}),
			glass:      glass,
			bulbFluid:  fluid,
			darkMetal:  darkMetal,
			plastic:    plastic,
		}
	case msprhMatBronze:
		return msprhPalette{
			body:       msprhMakeMat("sprinkler_body_bronze", 0.52, 0.37, 0.22, 1.0, 0.84, 0.38, [3]float32{}),
			accent:     msprhMakeMat("sprinkler_accent_brass", 0.70, 0.54, 0.26, 1.0, 0.86, 0.32, [3]float32{}),
			escutcheon: msprhMakeMat("sprinkler_flange_gunmetal", 0.26, 0.28, 0.30, 1.0, 0.78, 0.46, [3]float32{}),
			pipe:       msprhMakeMat("sprinkler_fire_pipe_industrial", 0.62, 0.10, 0.09, 1.0, 0.38, 0.42, [3]float32{}),
			cage:       msprhMakeMat("sprinkler_cage_galvanized", 0.58, 0.60, 0.63, 1.0, 0.84, 0.38, [3]float32{}),
			glass:      glass,
			bulbFluid:  fluid,
			darkMetal:  darkMetal,
			plastic:    plastic,
		}
	case msprhMatPainted:
		return msprhPalette{
			body:       msprhMakeMat("sprinkler_body_enamel_white", 0.89, 0.88, 0.85, 1.0, 0.10, 0.34, [3]float32{}),
			accent:     msprhMakeMat("sprinkler_accent_nickel", 0.74, 0.76, 0.78, 1.0, 0.85, 0.26, [3]float32{}),
			escutcheon: msprhMakeMat("sprinkler_escutcheon_white", 0.92, 0.92, 0.90, 1.0, 0.05, 0.44, [3]float32{}),
			pipe:       msprhMakeMat("sprinkler_fire_pipe_safety", 0.72, 0.12, 0.10, 1.0, 0.30, 0.38, [3]float32{}),
			cage:       msprhMakeMat("sprinkler_cage_white", 0.86, 0.86, 0.85, 1.0, 0.14, 0.36, [3]float32{}),
			glass:      glass,
			bulbFluid:  fluid,
			darkMetal:  darkMetal,
			plastic:    plastic,
		}
	case msprhMatTurf:
		return msprhPalette{
			body:       msprhMakeMat("sprinkler_turf_housing", 0.15, 0.16, 0.18, 1.0, 0.06, 0.58, [3]float32{}),
			accent:     msprhMakeMat("sprinkler_turf_brass_bar", 0.78, 0.62, 0.27, 1.0, 0.88, 0.26, [3]float32{}),
			escutcheon: msprhMakeMat("sprinkler_turf_collar_green", 0.19, 0.45, 0.21, 1.0, 0.04, 0.52, [3]float32{}),
			pipe:       firePipe,
			cage:       galvCage,
			glass:      glass,
			bulbFluid:  msprhMakeMat("sprinkler_turf_nozzle_orange", 0.88, 0.26, 0.08, 1.0, 0.05, 0.38, [3]float32{}),
			darkMetal:  msprhMakeMat("sprinkler_turf_sled_steel", 0.12, 0.13, 0.14, 1.0, 0.32, 0.66, [3]float32{}),
			plastic:    msprhMakeMat("sprinkler_turf_riser", 0.24, 0.26, 0.28, 1.0, 0.05, 0.48, [3]float32{}),
		}
	default: // brass
		return msprhPalette{
			body:       msprhMakeMat("sprinkler_body_brass", 0.76, 0.58, 0.24, 1.0, 0.88, 0.28, [3]float32{}),
			accent:     msprhMakeMat("sprinkler_accent_bright_brass", 0.84, 0.67, 0.30, 1.0, 0.92, 0.22, [3]float32{}),
			escutcheon: msprhMakeMat("sprinkler_escutcheon_satin_chrome", 0.80, 0.82, 0.84, 1.0, 0.90, 0.20, [3]float32{}),
			pipe:       firePipe,
			cage:       galvCage,
			glass:      glass,
			bulbFluid:  fluid,
			darkMetal:  darkMetal,
			plastic:    plastic,
		}
	}
}

func msprhGroundAndCenter(b *msprhBuckets) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxZ := math.Inf(-1), math.Inf(-1)
	anyVert := false
	for _, m := range b.all() {
		for _, v := range m.positions {
			anyVert = true
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if !anyVert {
		return
	}
	cx := float32((minX + maxX) * 0.5)
	cz := float32((minZ + maxZ) * 0.5)
	dy := float32(-minY)
	for _, m := range b.all() {
		for i := range m.positions {
			m.positions[i].X -= cx
			m.positions[i].Y += dy
			m.positions[i].Z -= cz
		}
	}
}

func msprhBuildScene(opts msprhOptions) (*scenemodel.Built, msprhReport, error) {
	rng := msprhNewRNG(opts.Seed)
	b := msprhNewBuckets()

	switch opts.Style {
	case msprhStylePendent:
		msprhBuildPendent(b, opts, rng)
	case msprhStyleIndustrial:
		msprhBuildIndustrial(b, opts, rng)
	case msprhStyleLawn:
		msprhBuildLawn(b, opts, rng)
	default:
		return nil, msprhReport{}, fmt.Errorf("gen mesh sprinklerhead: unsupported style %q", opts.Style)
	}

	msprhGroundAndCenter(b)

	pal := msprhPaletteForMaterial(opts.Material)
	specs := []struct {
		mesh *msprhSubmesh
		mat  scenemodel.Material
	}{
		{b.body, pal.body},
		{b.accent, pal.accent},
		{b.escutcheon, pal.escutcheon},
		{b.pipe, pal.pipe},
		{b.cage, pal.cage},
		{b.glass, pal.glass},
		{b.bulbFluid, pal.bulbFluid},
		{b.darkMetal, pal.darkMetal},
		{b.plastic, pal.plastic},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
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
		matNames = append(matNames, s.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sprinkler_head")
	if err := root.AddChild(node); err != nil {
		return nil, msprhReport{}, fmt.Errorf("gen mesh sprinklerhead: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sprinkler_head": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sprinkler_head",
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

	rep := msprhReport{
		Style:     opts.Style,
		Material:  opts.Material,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Cage:      opts.Cage,
		Pipe:      opts.Pipe,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msprhCleanVec3(bMin),
		BoundsMax: msprhCleanVec3(bMax),
	}
	return built, rep, nil
}

func msprhWriteGLB(outPath string, opts msprhOptions) (msprhReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msprhReport{}, errors.New("gen mesh sprinklerhead: output path is required")
	}
	built, rep, err := msprhBuildScene(opts)
	if err != nil {
		return msprhReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msprhReport{}, fmt.Errorf("gen mesh sprinklerhead: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msprhReport{}, fmt.Errorf("gen mesh sprinklerhead: mkdir: %w", err)
	}
	if err := msprhWriteFileAtomic(outPath, glbBytes); err != nil {
		return msprhReport{}, fmt.Errorf("gen mesh sprinklerhead: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func msprhWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsprinklerhead-*.tmp")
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

func msprhCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
