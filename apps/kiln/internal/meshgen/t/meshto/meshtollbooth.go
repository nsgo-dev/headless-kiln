package meshto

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/w/meshwa"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtlbtStyleHighway   = "highway"
	mtlbtStyleAutomated = "automated"
	mtlbtStyleCustoms   = "customs"

	mtlbtMatStandard   = "standard"
	mtlbtMatWeathered  = "weathered"
	mtlbtMatStainless  = "stainless"
	mtlbtMatIndustrial = "industrial"

	mtlbtDefaultStyle    = mtlbtStyleHighway
	mtlbtDefaultMaterial = mtlbtMatStandard
	mtlbtDefaultOpen     = 0.25
	mtlbtDefaultLit      = true
	mtlbtDefaultSeed     = int64(1)

	mtlbtMinLength = 4.0
	mtlbtMaxLength = 24.0
	mtlbtMinWidth  = 3.0
	mtlbtMaxWidth  = 14.0
	mtlbtMinHeight = 3.2
	mtlbtMaxHeight = 10.0
)

var MeshtollboothCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshtollbooth",
	Summary: "Generate procedural highway toll plaza booth, automated ETC/coin-basket lane, and customs inspection booth GLBs, and a medieval tollgate house with a boom",
	Define:  mtlbtDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"tollgate", "tollgate"}},
	Command: meshwa.WatchpostCommand,
})

type mtlbtOptions struct {
	Style    string
	Length   float64
	Width    float64
	Height   float64
	Open     float64
	Lit      bool
	Material string
	Seed     int64
}

type mtlbtReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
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

type mtlbtResult struct {
	clikit.Result
	mtlbtReport
}

func mtlbtValidStyle(s string) bool {
	switch s {
	case mtlbtStyleHighway, mtlbtStyleAutomated, mtlbtStyleCustoms:
		return true
	default:
		return false
	}
}

func mtlbtValidMaterial(s string) bool {
	switch s {
	case mtlbtMatStandard, mtlbtMatWeathered, mtlbtMatStainless, mtlbtMatIndustrial:
		return true
	default:
		return false
	}
}

func mtlbtDefaultDims(style string) (length, width, height float64) {
	switch style {
	case mtlbtStyleAutomated:
		return 10.0, 5.8, 5.2
	case mtlbtStyleCustoms:
		return 12.0, 6.8, 6.0
	default:
		return 10.5, 6.2, 5.4
	}
}

func mtlbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		width    float64
		height   float64
		open     float64
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mtlbtDefaultStyle, "toll booth `style`: highway, automated, or customs")
	fs.Float64Var(&length, "length", 0, "overall longitudinal island/lane `length` along Z in meters (0 uses style default; range 4.0..24.0)")
	fs.Float64Var(&width, "width", 0, "overall canopy and lane `width` along X in meters (0 uses style default; range 3.0..14.0)")
	fs.Float64Var(&height, "height", 0, "overall canopy roof `height` along Y in meters (0 uses style default; range 3.2..10.0)")
	fs.Float64Var(&open, "open", mtlbtDefaultOpen, "lane barrier boom-arm opening `fraction` in [0.0, 1.0] (0 = closed, 1 = raised)")
	fs.BoolVar(&lit, "lit", mtlbtDefaultLit, "enable glowing green arrow / red X lane signal, fare LED readout, and canopy lights")
	fs.StringVar(&material, "material", mtlbtDefaultMaterial, "surface `material` preset: standard, weathered, stainless, or industrial")
	fs.Int64Var(&seed, "seed", mtlbtDefaultSeed, "deterministic PRNG `seed` for fare readout and fixture variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tollbooth takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tollbooth needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mtlbtValidStyle(styleNorm) {
			return clikit.Usagef("-style must be highway, automated, or customs, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mtlbtValidMaterial(matNorm) {
			return clikit.Usagef("-material must be standard, weathered, stainless, or industrial, got %q", material)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < mtlbtMinLength || length > mtlbtMaxLength)) {
			return clikit.Usagef("-length must be 0 or finite in [%.1f, %.1f], got %v", mtlbtMinLength, mtlbtMaxLength, length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mtlbtMinWidth || width > mtlbtMaxWidth)) {
			return clikit.Usagef("-width must be 0 or finite in [%.1f, %.1f], got %v", mtlbtMinWidth, mtlbtMaxWidth, width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < mtlbtMinHeight || height > mtlbtMaxHeight)) {
			return clikit.Usagef("-height must be 0 or finite in [%.1f, %.1f], got %v", mtlbtMinHeight, mtlbtMaxHeight, height)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0.0 || open > 1.0 {
			return clikit.Usagef("-open must be finite and in [0.0, 1.0], got %v", open)
		}

		opts := mtlbtOptions{
			Style:    styleNorm,
			Length:   length,
			Width:    width,
			Height:   height,
			Open:     open,
			Lit:      lit,
			Material: matNorm,
			Seed:     seed,
		}

		rep, err := mtlbtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtlbtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtollbooth"},
			mtlbtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Height, rep.Length, rep.Open, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mtlbtRNG struct {
	state uint64
}

func mtlbtNewRNG(seed int64) *mtlbtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtlbtRNG{state: s}
}

func (r *mtlbtRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mtlbtRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mtlbtRNG) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

func (r *mtlbtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mtlbtTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mtlbtIdentity() mtlbtTransform {
	return mtlbtTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mtlbtTranslate(x, y, z float64) mtlbtTransform {
	t := mtlbtIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mtlbtRotX(rad float64) mtlbtTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtlbtTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mtlbtRotY(rad float64) mtlbtTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtlbtTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mtlbtRotZ(rad float64) mtlbtTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtlbtTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mtlbtTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mtlbtTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mtlbtTransform) then(local mtlbtTransform) mtlbtTransform {
	return mtlbtTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mtlbtTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mtlbtTransform) normal(x, y, z float64) math3d.Vec3 {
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

type mtlbtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtlbtBuckets struct {
	concrete     *mtlbtSubmesh
	asphalt      *mtlbtSubmesh
	steel        *mtlbtSubmesh
	cladding     *mtlbtSubmesh
	stainless    *mtlbtSubmesh
	glass        *mtlbtSubmesh
	hazardYellow *mtlbtSubmesh
	hazardBlack  *mtlbtSubmesh
	barrierRed   *mtlbtSubmesh
	barrierWhite *mtlbtSubmesh
	signalGreen  *mtlbtSubmesh
	signalRed    *mtlbtSubmesh
	ledAmber     *mtlbtSubmesh
	lampWarm     *mtlbtSubmesh
}

func mtlbtNewBuckets() *mtlbtBuckets {
	return &mtlbtBuckets{
		concrete:     &mtlbtSubmesh{},
		asphalt:      &mtlbtSubmesh{},
		steel:        &mtlbtSubmesh{},
		cladding:     &mtlbtSubmesh{},
		stainless:    &mtlbtSubmesh{},
		glass:        &mtlbtSubmesh{},
		hazardYellow: &mtlbtSubmesh{},
		hazardBlack:  &mtlbtSubmesh{},
		barrierRed:   &mtlbtSubmesh{},
		barrierWhite: &mtlbtSubmesh{},
		signalGreen:  &mtlbtSubmesh{},
		signalRed:    &mtlbtSubmesh{},
		ledAmber:     &mtlbtSubmesh{},
		lampWarm:     &mtlbtSubmesh{},
	}
}

func (b *mtlbtBuckets) all() []*mtlbtSubmesh {
	return []*mtlbtSubmesh{
		b.concrete, b.asphalt, b.steel, b.cladding,
		b.stainless, b.glass, b.hazardYellow, b.hazardBlack,
		b.barrierRed, b.barrierWhite, b.signalGreen, b.signalRed,
		b.ledAmber, b.lampWarm,
	}
}

func (m *mtlbtSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func mtlbtFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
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

func (m *mtlbtSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mtlbtSubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mtlbtFaceNormal(p0, p1, p2)
	m.addQuad(p0, p1, p2, p3, n, u0, v0, u1, v1)
}

func (m *mtlbtSubmesh) addTriAuto(p0, p1, p2 math3d.Vec3, u0, v0, u1, v1, u2, v2 float32) {
	n := mtlbtFaceNormal(p0, p1, p2)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mtlbtSubmesh) addBox(t mtlbtTransform, sx, sy, sz float64) {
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

func (m *mtlbtSubmesh) addBoxCenter(cx, cy, cz, sx, sy, sz float64) {
	m.addBox(mtlbtTranslate(cx, cy, cz), sx, sy, sz)
}

func (m *mtlbtSubmesh) addCylinderY(t mtlbtTransform, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h <= 1e-6 || segs < 3 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	hy := h * 0.5
	slopeY := (rBot - rTop) / h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := t.point(rBot*c0, -hy, rBot*s0)
		p1 := t.point(rBot*c1, -hy, rBot*s1)
		p2 := t.point(rTop*c1, hy, rTop*s1)
		p3 := t.point(rTop*c0, hy, rTop*s0)

		n0 := t.normal(c0, slopeY, s0)
		n1 := t.normal(c1, slopeY, s1)

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		vTop := float32(h)

		i0 := m.addVertex(p0, n0, u0, 0)
		i1 := m.addVertex(p1, n1, u1, 0)
		i2 := m.addVertex(p2, n1, u1, vTop)
		i3 := m.addVertex(p3, n0, u0, vTop)
		m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)

		if capTop && rTop > 1e-6 {
			nt := t.normal(0, 1, 0)
			ic := m.addVertex(t.point(0, hy, 0), nt, 0.5, 0.5)
			it0 := m.addVertex(p3, nt, float32(0.5+0.5*c0), float32(0.5+0.5*s0))
			it1 := m.addVertex(p2, nt, float32(0.5+0.5*c1), float32(0.5+0.5*s1))
			m.indices = append(m.indices, ic, it1, it0)
		}
		if capBot && rBot > 1e-6 {
			nb := t.normal(0, -1, 0)
			ic := m.addVertex(t.point(0, -hy, 0), nb, 0.5, 0.5)
			ib0 := m.addVertex(p0, nb, float32(0.5+0.5*c0), float32(0.5+0.5*s0))
			ib1 := m.addVertex(p1, nb, float32(0.5+0.5*c1), float32(0.5+0.5*s1))
			m.indices = append(m.indices, ic, ib0, ib1)
		}
	}
}

func (m *mtlbtSubmesh) addHalfCylinderY(t mtlbtTransform, rBot, rTop, h float64, startAng, endAng float64, segs int) {
	if h <= 1e-6 || segs < 2 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	hy := h * 0.5
	slopeY := (rBot - rTop) / h
	nt := t.normal(0, 1, 0)
	nb := t.normal(0, -1, 0)
	topCenter := t.point(0, hy, 0)
	botCenter := t.point(0, -hy, 0)

	for i := 0; i < segs; i++ {
		f0 := float64(i) / float64(segs)
		f1 := float64(i+1) / float64(segs)
		a0 := startAng + (endAng-startAng)*f0
		a1 := startAng + (endAng-startAng)*f1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := t.point(rBot*c0, -hy, rBot*s0)
		p1 := t.point(rBot*c1, -hy, rBot*s1)
		p2 := t.point(rTop*c1, hy, rTop*s1)
		p3 := t.point(rTop*c0, hy, rTop*s0)

		n0 := t.normal(c0, slopeY, s0)
		n1 := t.normal(c1, slopeY, s1)

		i0 := m.addVertex(p0, n0, float32(f0), 0)
		i1 := m.addVertex(p1, n1, float32(f1), 0)
		i2 := m.addVertex(p2, n1, float32(f1), float32(h))
		i3 := m.addVertex(p3, n0, float32(f0), float32(h))
		m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)

		icTop := m.addVertex(topCenter, nt, 0.5, 0.5)
		it0 := m.addVertex(p3, nt, float32(0.5+0.5*c0), float32(0.5+0.5*s0))
		it1 := m.addVertex(p2, nt, float32(0.5+0.5*c1), float32(0.5+0.5*s1))
		m.indices = append(m.indices, icTop, it1, it0)

		icBot := m.addVertex(botCenter, nb, 0.5, 0.5)
		ib0 := m.addVertex(p0, nb, float32(0.5+0.5*c0), float32(0.5+0.5*s0))
		ib1 := m.addVertex(p1, nb, float32(0.5+0.5*c1), float32(0.5+0.5*s1))
		m.indices = append(m.indices, icBot, ib0, ib1)
	}
}

func (m *mtlbtSubmesh) addPrism4(t mtlbtTransform, bx0, bx1, bz0, bz1, tx0, tx1, tz0, tz1, h float64) {
	if h <= 1e-6 {
		return
	}
	hy := h * 0.5
	b00 := t.point(bx0, -hy, bz0)
	b10 := t.point(bx1, -hy, bz0)
	b11 := t.point(bx1, -hy, bz1)
	b01 := t.point(bx0, -hy, bz1)

	t00 := t.point(tx0, hy, tz0)
	t10 := t.point(tx1, hy, tz0)
	t11 := t.point(tx1, hy, tz1)
	t01 := t.point(tx0, hy, tz1)

	// +Z face
	m.addQuadAuto(b01, b11, t11, t01, 0, 0, 1, 1)
	// -Z face
	m.addQuadAuto(b10, b00, t00, t10, 0, 0, 1, 1)
	// +X face
	m.addQuadAuto(b11, b10, t10, t11, 0, 0, 1, 1)
	// -X face
	m.addQuadAuto(b00, b01, t01, t00, 0, 0, 1, 1)
	// +Y face
	m.addQuadAuto(t01, t11, t10, t00, 0, 0, 1, 1)
	// -Y face
	m.addQuadAuto(b00, b10, b11, b01, 0, 0, 1, 1)
}

// -----------------------------------------------------------------------------
// Layout metrics
// -----------------------------------------------------------------------------

type mtlbtLayout struct {
	length     float64
	width      float64
	height     float64
	islandW    float64
	islandL    float64
	islandH    float64
	islandX    float64
	laneW      float64
	laneX      float64
	rightCurbX float64
	rightCurbW float64
	canopyBotY float64
	canopyTopY float64
	canopyL    float64
}

func mtlbtComputeLayout(opts mtlbtOptions) mtlbtLayout {
	defL, defW, defH := mtlbtDefaultDims(opts.Style)
	L := opts.Length
	if L == 0 {
		L = defL
	}
	W := opts.Width
	if W == 0 {
		W = defW
	}
	H := opts.Height
	if H == 0 {
		H = defH
	}

	islandFrac := 0.34
	if opts.Style == mtlbtStyleCustoms {
		islandFrac = 0.38
	} else if opts.Style == mtlbtStyleAutomated {
		islandFrac = 0.30
	}
	islandW := mtlbtClamp(W*islandFrac, 1.35, 3.2)
	rightCurbW := mtlbtClamp(W*0.11, 0.45, 0.95)
	laneW := W - islandW - rightCurbW
	if laneW < 1.8 {
		laneW = 1.8
		islandW = (W - laneW) * 0.74
		rightCurbW = W - laneW - islandW
	}

	islandX := -W*0.5 + islandW*0.5
	laneX := -W*0.5 + islandW + laneW*0.5
	rightCurbX := W*0.5 - rightCurbW*0.5

	islandH := 0.24
	islandL := L * 0.84
	canopyFasciaH := mtlbtClamp(H*0.14, 0.48, 0.95)
	canopyTopY := H
	canopyBotY := H - canopyFasciaH
	canopyL := L * 0.72

	return mtlbtLayout{
		length:     L,
		width:      W,
		height:     H,
		islandW:    islandW,
		islandL:    islandL,
		islandH:    islandH,
		islandX:    islandX,
		laneW:      laneW,
		laneX:      laneX,
		rightCurbX: rightCurbX,
		rightCurbW: rightCurbW,
		canopyBotY: canopyBotY,
		canopyTopY: canopyTopY,
		canopyL:    canopyL,
	}
}

func mtlbtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// -----------------------------------------------------------------------------
// Concrete Island, Bullnose Crash-Attenuator & Hazard Chevrons
// -----------------------------------------------------------------------------

func mtlbtAddIsland(b *mtlbtBuckets, ly mtlbtLayout, style string) {
	r := ly.islandW * 0.5
	straightL := math.Max(ly.islandL-ly.islandW, ly.islandL*0.45)
	halfStraight := straightL * 0.5

	// Main raised concrete island deck
	b.concrete.addBoxCenter(ly.islandX, ly.islandH*0.5, 0, ly.islandW, ly.islandH, straightL)

	// Semi-circular bullnose ends (+Z exit and -Z approach)
	// Front (-Z) bullnose
	frontT := mtlbtTranslate(ly.islandX, ly.islandH*0.5, -halfStraight)
	b.concrete.addHalfCylinderY(frontT, r, r*0.97, ly.islandH, math.Pi, 2*math.Pi, 14)

	// Rear (+Z) bullnose
	rearT := mtlbtTranslate(ly.islandX, ly.islandH*0.5, halfStraight)
	b.concrete.addHalfCylinderY(rearT, r, r*0.97, ly.islandH, 0, math.Pi, 14)

	// Side rubber tire-rub bumper strips along the lane-facing (+X) curb edge
	b.hazardBlack.addBoxCenter(ly.islandX+r+0.02, ly.islandH*0.55, 0, 0.04, 0.11, straightL*0.92)

	// Approach (-Z) bullnose concrete crash-attenuator block & hazard chevron shield
	attZ := -halfStraight - r*0.42
	attH := 0.92
	attW := ly.islandW * 0.82
	attD := r * 0.95
	b.concrete.addPrism4(
		mtlbtTranslate(ly.islandX, ly.islandH+attH*0.5, attZ),
		-attW*0.5, attW*0.5, -attD*0.5, attD*0.5,
		-attW*0.36, attW*0.36, -attD*0.26, attD*0.46,
		attH,
	)

	// Stacked yellow-and-black hazard chevron plates on the sloped approach nose
	chevronCount := 5
	bandH := (attH - 0.10) / float64(chevronCount)
	for i := 0; i < chevronCount; i++ {
		frac := (float64(i) + 0.5) / float64(chevronCount)
		cy := ly.islandH + 0.05 + frac*(attH-0.10)
		// Interpolate Z along sloped front face of crash attenuator
		cz := attZ - attD*0.5 + frac*(attD*0.24) - 0.025
		cw := attW * (0.88 - 0.24*frac)
		target := b.hazardYellow
		if i%2 == 1 {
			target = b.hazardBlack
		}
		// Left and right chevron wings forming a downward V-chevron
		tilt := 0.22
		wingW := cw * 0.48
		leftT := mtlbtTranslate(ly.islandX-wingW*0.46, cy, cz).then(mtlbtRotZ(-tilt))
		rightT := mtlbtTranslate(ly.islandX+wingW*0.46, cy, cz).then(mtlbtRotZ(tilt))
		target.addBox(leftT, wingW, bandH*0.78, 0.035)
		target.addBox(rightT, wingW, bandH*0.78, 0.035)
	}

	// Alternating yellow/black hazard curb blocks around the approach bullnose perimeter
	curbSegs := 7
	for i := 0; i < curbSegs; i++ {
		ang := math.Pi + (float64(i)+0.5)/float64(curbSegs)*math.Pi
		cx := ly.islandX + math.Cos(ang)*(r+0.015)
		cz := -halfStraight + math.Sin(ang)*(r+0.015)
		target := b.hazardYellow
		if i%2 == 1 {
			target = b.hazardBlack
		}
		t := mtlbtTranslate(cx, ly.islandH*0.52, cz).then(mtlbtRotY(-ang - math.Pi*0.5))
		target.addBox(t, (math.Pi*r/float64(curbSegs))*0.86, ly.islandH*0.86, 0.04)
	}

	// Protective yellow steel crash bollards at the approach nose
	bollardH := 1.05
	bollardR := 0.075
	bollardPositions := [][2]float64{
		{ly.islandX, -halfStraight - r*0.82},
		{ly.islandX - r*0.58, -halfStraight - r*0.32},
		{ly.islandX + r*0.58, -halfStraight - r*0.32},
	}
	if style == mtlbtStyleCustoms {
		// Extra heavy ram bollards at rear exit as well
		bollardH = 1.18
		bollardR = 0.09
		bollardPositions = append(bollardPositions,
			[2]float64{ly.islandX - r*0.55, halfStraight + r*0.35},
			[2]float64{ly.islandX + r*0.55, halfStraight + r*0.35},
		)
	}
	for _, bp := range bollardPositions {
		bt := mtlbtTranslate(bp[0], ly.islandH+bollardH*0.5, bp[1])
		b.hazardYellow.addCylinderY(bt, bollardR, bollardR, bollardH, 12, true, true)
		// Black reflective collar band near top
		collarT := mtlbtTranslate(bp[0], ly.islandH+bollardH*0.80, bp[1])
		b.hazardBlack.addCylinderY(collarT, bollardR*1.06, bollardR*1.06, 0.12, 12, false, false)
		// Steel anchor flange
		baseT := mtlbtTranslate(bp[0], ly.islandH+0.025, bp[1])
		b.steel.addCylinderY(baseT, bollardR*1.45, bollardR*1.45, 0.05, 12, true, true)
	}

	// Far-right concrete curb pier supporting the opposite canopy column & barrier rest post
	curbL := ly.canopyL * 0.75
	b.concrete.addBoxCenter(ly.rightCurbX, ly.islandH*0.5, 0, ly.rightCurbW, ly.islandH, curbL)
	b.hazardYellow.addBoxCenter(ly.rightCurbX-ly.rightCurbW*0.5-0.015, ly.islandH*0.5, 0, 0.03, ly.islandH*0.82, curbL*0.88)

	// Flush roadway lane apron & embedded inductive vehicle-detection loop strips (y=0..0.016)
	b.asphalt.addBoxCenter(ly.laneX, 0.008, 0, ly.laneW*0.96, 0.016, ly.length*0.92)
	// Inductive loop outline frame in dark sealant
	loopW := ly.laneW * 0.56
	loopL := 2.2
	loopZ := -0.4
	b.hazardBlack.addBoxCenter(ly.laneX, 0.018, loopZ-loopL*0.5, loopW, 0.008, 0.05)
	b.hazardBlack.addBoxCenter(ly.laneX, 0.018, loopZ+loopL*0.5, loopW, 0.008, 0.05)
	b.hazardBlack.addBoxCenter(ly.laneX-loopW*0.5, 0.018, loopZ, 0.05, 0.008, loopL)
	b.hazardBlack.addBoxCenter(ly.laneX+loopW*0.5, 0.018, loopZ, 0.05, 0.008, loopL)
}

// -----------------------------------------------------------------------------
// Style 1: Classic Highway Attendant Toll Booth
// -----------------------------------------------------------------------------

func mtlbtAddHighwayBooth(b *mtlbtBuckets, ly mtlbtLayout, rng *mtlbtRNG) {
	cabinW := mtlbtClamp(ly.islandW*0.76, 1.15, 2.05)
	cabinL := mtlbtClamp(ly.islandL*0.36, 2.2, 3.8)
	cabinH := mtlbtClamp(ly.canopyBotY-ly.islandH-0.95, 2.35, 2.85)
	baseY := ly.islandH
	cx := ly.islandX
	cz := -0.25

	skirtH := cabinH * 0.38
	glassH := cabinH * 0.48
	headerH := cabinH - skirtH - glassH

	// Recessed stainless kickplate base
	b.stainless.addBoxCenter(cx, baseY+0.06, cz, cabinW*0.96, 0.12, cabinL*0.96)

	// Lower stainless/clad cabin bulkhead walls
	b.cladding.addBoxCenter(cx, baseY+0.12+(skirtH-0.12)*0.5, cz, cabinW, skirtH-0.12, cabinL)
	// Horizontal brushed stainless belt-rail at counter height
	b.stainless.addBoxCenter(cx, baseY+skirtH, cz, cabinW+0.05, 0.07, cabinL+0.05)

	// Corner stainless structural mullions
	mullionW := 0.08
	glassMidY := baseY + skirtH + glassH*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.stainless.addBoxCenter(
				cx+sx*(cabinW*0.5-mullionW*0.5),
				glassMidY,
				cz+sz*(cabinL*0.5-mullionW*0.5),
				mullionW, glassH, mullionW,
			)
		}
	}

	// Glazed windows on all 4 sides
	glassThick := 0.025
	// Front (-Z) windshield
	b.glass.addBoxCenter(cx, glassMidY, cz-cabinL*0.5+0.03, cabinW-mullionW*2, glassH-0.06, glassThick)
	// Rear (+Z) door glazing
	b.glass.addBoxCenter(cx, glassMidY, cz+cabinL*0.5-0.03, cabinW-mullionW*2, glassH-0.06, glassThick)
	// Back (-X) side glazing
	b.glass.addBoxCenter(cx-cabinW*0.5+0.03, glassMidY, cz, glassThick, glassH-0.06, cabinL-mullionW*2)

	// Lane-facing (+X) sliding attendant service window with mullions & sliding cash drawer
	winX := cx + cabinW*0.5 - 0.03
	// Side fixed glass panels flanking the sliding window opening
	sidePaneL := (cabinL - mullionW*2) * 0.28
	b.glass.addBoxCenter(winX, glassMidY, cz-cabinL*0.5+mullionW+sidePaneL*0.5, glassThick, glassH-0.06, sidePaneL)
	b.glass.addBoxCenter(winX, glassMidY, cz+cabinL*0.5-mullionW-sidePaneL*0.5, glassThick, glassH-0.06, sidePaneL)
	// Vertical frame posts for service window
	openHalfL := cabinL*0.5 - mullionW - sidePaneL
	b.stainless.addBoxCenter(winX, glassMidY, cz-openHalfL, 0.06, glassH, 0.05)
	b.stainless.addBoxCenter(winX, glassMidY, cz+openHalfL, 0.06, glassH, 0.05)
	// Sliding glass sash partially open
	b.glass.addBoxCenter(winX-0.02, glassMidY, cz+openHalfL*0.35, glassThick, glassH-0.10, openHalfL*0.95)
	// Stainless service counter ledge & protruding sliding cash/ticket drawer
	drawerExt := 0.24 + rng.rangeF(0.0, 0.06)
	drawerY := baseY + skirtH + 0.03
	b.stainless.addBoxCenter(cx+cabinW*0.5+drawerExt*0.5, drawerY, cz-0.08, drawerExt, 0.08, 0.56)
	// Recessed dark coin/cash tray inside drawer
	b.hazardBlack.addBoxCenter(cx+cabinW*0.5+drawerExt*0.55, drawerY+0.045, cz-0.08, drawerExt*0.72, 0.02, 0.42)
	// Drawer pull handle
	b.stainless.addBoxCenter(cx+cabinW*0.5+drawerExt+0.03, drawerY, cz-0.08, 0.03, 0.025, 0.22)

	// Upper header fascia & sloped insulated cabin roof cap
	headerY := baseY + skirtH + glassH + headerH*0.5
	b.cladding.addBoxCenter(cx, headerY, cz, cabinW+0.08, headerH, cabinL+0.08)
	b.stainless.addBoxCenter(cx, baseY+cabinH+0.04, cz, cabinW+0.14, 0.08, cabinL+0.14)

	// Rooftop HVAC unit on cabin roof
	hvacY := baseY + cabinH + 0.08
	b.steel.addBoxCenter(cx, hvacY+0.16, cz+0.25, cabinW*0.52, 0.32, 0.65)
	b.hazardBlack.addBoxCenter(cx, hvacY+0.18, cz+0.58, cabinW*0.38, 0.20, 0.03)

	// Rear (+Z) service door outline & stainless handle
	doorZ := cz + cabinL*0.5 + 0.015
	b.stainless.addBoxCenter(cx+cabinW*0.28, baseY+skirtH*0.85, doorZ, 0.04, 0.16, 0.05)

	// Interior attendant desk, POS monitor & warm ceiling light strip
	deskY := baseY + skirtH - 0.08
	b.steel.addBoxCenter(cx+cabinW*0.18, deskY, cz, cabinW*0.42, 0.05, cabinL*0.76)
	// POS monitor angled toward attendant
	monT := mtlbtTranslate(cx+cabinW*0.12, deskY+0.22, cz-0.36).then(mtlbtRotY(0.4))
	b.hazardBlack.addBox(monT, 0.06, 0.26, 0.34)
	b.steel.addBoxCenter(cx+cabinW*0.12, deskY+0.08, cz-0.36, 0.10, 0.14, 0.10)
	// Cabin interior ceiling light fixture
	b.lampWarm.addBoxCenter(cx, baseY+skirtH+glassH-0.04, cz, cabinW*0.45, 0.04, cabinL*0.52)
}

// -----------------------------------------------------------------------------
// Style 2: Automated Coin-Basket & RFID Toll Lane Station
// -----------------------------------------------------------------------------

func mtlbtAddAutomatedStation(b *mtlbtBuckets, ly mtlbtLayout, rng *mtlbtRNG) {
	baseY := ly.islandH
	cx := ly.islandX
	r := ly.islandW * 0.5

	// 1. Armored coin-vault cabinet & protruding flared stainless coin-basket hopper funnel
	vaultW := mtlbtClamp(ly.islandW*0.62, 0.80, 1.35)
	vaultH := 1.08
	vaultL := 0.92
	vaultZ := -0.35
	b.steel.addBoxCenter(cx, baseY+vaultH*0.5, vaultZ, vaultW, vaultH, vaultL)
	// Bolted vault service door on rear (-X) face
	b.stainless.addBoxCenter(cx-vaultW*0.5-0.02, baseY+vaultH*0.48, vaultZ, 0.04, vaultH*0.72, vaultL*0.70)

	// Flared stainless coin-basket funnel mouth protruding toward lane (+X)
	basketX := cx + vaultW*0.5 + 0.28
	basketY := baseY + vaultH + 0.14
	// Tapered funnel chute (wide mouth toward +X, narrow neck into vault)
	funnelT := mtlbtTranslate(basketX, basketY, vaultZ).then(mtlbtRotZ(-math.Pi * 0.38))
	b.stainless.addCylinderY(funnelT, 0.13, 0.38, 0.52, 8, false, false)
	// Dark interior catch grate inside coin basket
	innerT := mtlbtTranslate(basketX+0.06, basketY+0.04, vaultZ).then(mtlbtRotZ(-math.Pi * 0.38))
	b.hazardBlack.addCylinderY(innerT, 0.10, 0.31, 0.24, 8, true, false)
	// Yellow safety bumper collar around basket rim
	rimT := mtlbtTranslate(basketX+0.20, basketY+0.12, vaultZ).then(mtlbtRotZ(-math.Pi * 0.38))
	b.hazardYellow.addCylinderY(rimT, 0.39, 0.41, 0.07, 8, false, false)
	// Support strut beneath basket
	b.steel.addBoxCenter(cx+vaultW*0.5+0.16, baseY+vaultH*0.78, vaultZ, 0.32, 0.08, 0.12)

	// 2. Adjacent Tap-to-Pay / RFID & Ticket Dispenser Kiosk pedestal (approach side)
	kioskZ := vaultZ - 1.25
	kioskW := vaultW * 0.85
	kioskH := 1.52
	kioskL := 0.58
	b.cladding.addBoxCenter(cx, baseY+kioskH*0.5, kioskZ, kioskW, kioskH, kioskL)
	b.stainless.addBoxCenter(cx+kioskW*0.5+0.02, baseY+kioskH*0.64, kioskZ, 0.04, 0.72, kioskL*0.82)
	// Dark touch-screen bezel & amber backlit status strip
	b.hazardBlack.addBoxCenter(cx+kioskW*0.5+0.045, baseY+kioskH*0.70, kioskZ, 0.03, 0.32, 0.30)
	b.ledAmber.addBoxCenter(cx+kioskW*0.5+0.062, baseY+kioskH*0.72, kioskZ, 0.015, 0.12, 0.24)
	// Rain hood over kiosk face
	hoodT := mtlbtTranslate(cx+kioskW*0.5+0.14, baseY+kioskH*0.92, kioskZ).then(mtlbtRotZ(-0.22))
	b.steel.addBox(hoodT, 0.32, 0.04, kioskL*0.90)

	// 3. Weatherproof electronics & PLC control cabinet behind coin vault
	ctrlZ := vaultZ + 1.25
	ctrlW := vaultW * 0.92
	ctrlH := 1.65
	ctrlL := 0.95
	b.cladding.addBoxCenter(cx, baseY+ctrlH*0.5, ctrlZ, ctrlW, ctrlH, ctrlL)
	b.stainless.addBoxCenter(cx, baseY+ctrlH+0.04, ctrlZ, ctrlW+0.08, 0.08, ctrlL+0.08)
	// Conduit riser pipes up to canopy
	conduitH := ly.canopyBotY - (baseY + ctrlH)
	if conduitH > 0.2 {
		b.stainless.addCylinderY(mtlbtTranslate(cx-0.12, baseY+ctrlH+conduitH*0.5, ctrlZ), 0.035, 0.035, conduitH, 8, false, false)
		b.stainless.addCylinderY(mtlbtTranslate(cx+0.12, baseY+ctrlH+conduitH*0.5, ctrlZ), 0.035, 0.035, conduitH, 8, false, false)
	}
	// Amber status beacon on top of electronics cabinet
	b.ledAmber.addCylinderY(mtlbtTranslate(cx, baseY+ctrlH+0.16, ctrlZ-0.25), 0.065, 0.055, 0.14, 10, true, true)

	// 4. Optical axle-counter & light-curtain scanner posts flanking the lane
	sensorH := 1.65 + rng.rangeF(0.0, 0.12)
	for _, sx := range []float64{cx + r - 0.10, ly.rightCurbX - ly.rightCurbW*0.5 + 0.10} {
		b.steel.addBoxCenter(sx, baseY+sensorH*0.5, -1.65, 0.11, sensorH, 0.14)
		b.hazardBlack.addBoxCenter(sx, baseY+sensorH*0.52, -1.65, 0.125, sensorH*0.76, 0.05)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Border-Crossing Customs Inspection Booth
// -----------------------------------------------------------------------------

func mtlbtAddCustomsBooth(b *mtlbtBuckets, ly mtlbtLayout, rng *mtlbtRNG) {
	cabinW := mtlbtClamp(ly.islandW*0.80, 1.35, 2.35)
	cabinL := mtlbtClamp(ly.islandL*0.44, 2.8, 4.6)
	cabinH := mtlbtClamp(ly.canopyBotY-ly.islandH-0.75, 2.75, 3.35)
	baseY := ly.islandH
	cx := ly.islandX
	cz := -0.15

	skirtH := cabinH * 0.30
	lowerGlassH := cabinH * 0.28
	midBandH := 0.16
	upperGlassH := cabinH * 0.24
	headerH := cabinH - skirtH - lowerGlassH - midBandH - upperGlassH
	if headerH < 0.20 {
		headerH = 0.20
	}

	// Reinforced armored base skirt with angled steel bumper plates
	b.steel.addBoxCenter(cx, baseY+skirtH*0.5, cz, cabinW+0.04, skirtH, cabinL+0.04)
	b.stainless.addBoxCenter(cx, baseY+skirtH, cz, cabinW+0.08, 0.07, cabinL+0.08)

	// Corner armored steel posts
	postW := 0.11
	glazeSpanH := lowerGlassH + midBandH + upperGlassH
	glazeMidY := baseY + skirtH + glazeSpanH*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.steel.addBoxCenter(
				cx+sx*(cabinW*0.5-postW*0.5),
				glazeMidY,
				cz+sz*(cabinL*0.5-postW*0.5),
				postW, glazeSpanH, postW,
			)
		}
	}

	// Intermediate horizontal stainless transom band separating car-level and truck-level inspection windows
	midBandY := baseY + skirtH + lowerGlassH + midBandH*0.5
	b.cladding.addBoxCenter(cx, midBandY, cz, cabinW+0.04, midBandH, cabinL+0.04)

	// Dual-level tinted security glazing
	lowY := baseY + skirtH + lowerGlassH*0.5
	highY := baseY + skirtH + lowerGlassH + midBandH + upperGlassH*0.5
	for _, gy := range []struct {
		y float64
		h float64
	}{
		{lowY, lowerGlassH - 0.04},
		{highY, upperGlassH - 0.04},
	} {
		b.glass.addBoxCenter(cx, gy.y, cz-cabinL*0.5+0.03, cabinW-postW*2, gy.h, 0.03)
		b.glass.addBoxCenter(cx, gy.y, cz+cabinL*0.5-0.03, cabinW-postW*2, gy.h, 0.03)
		b.glass.addBoxCenter(cx-cabinW*0.5+0.03, gy.y, cz, 0.03, gy.h, cabinL-postW*2)
		b.glass.addBoxCenter(cx+cabinW*0.5-0.03, gy.y, cz, 0.03, gy.h, cabinL-postW*2)
	}

	// Two-tier sliding passport/document & cash drawers on lane-facing (+X) side
	drawerExt := 0.26 + rng.rangeF(0.0, 0.05)
	// Lower car-height drawer
	b.stainless.addBoxCenter(cx+cabinW*0.5+drawerExt*0.5, baseY+skirtH+0.04, cz-0.35, drawerExt, 0.09, 0.62)
	b.hazardBlack.addBoxCenter(cx+cabinW*0.5+drawerExt*0.55, baseY+skirtH+0.09, cz-0.35, drawerExt*0.72, 0.02, 0.48)
	// Upper truck-cab height drawer
	b.stainless.addBoxCenter(cx+cabinW*0.5+drawerExt*0.45, midBandY+0.02, cz+0.35, drawerExt*0.90, 0.09, 0.56)

	// Armored upper header & roof cap
	headerY := baseY + skirtH + glazeSpanH + headerH*0.5
	b.cladding.addBoxCenter(cx, headerY, cz, cabinW+0.12, headerH, cabinL+0.12)
	roofTopY := baseY + skirtH + glazeSpanH + headerH
	b.steel.addBoxCenter(cx, roofTopY+0.05, cz, cabinW+0.18, 0.10, cabinL+0.18)

	// Interior dual-monitor inspection console & warm ceiling light
	deskY := baseY + skirtH - 0.05
	b.steel.addBoxCenter(cx+cabinW*0.16, deskY, cz, cabinW*0.45, 0.06, cabinL*0.80)
	b.hazardBlack.addBoxCenter(cx+cabinW*0.10, deskY+0.22, cz-0.50, 0.06, 0.28, 0.36)
	b.hazardBlack.addBoxCenter(cx+cabinW*0.10, deskY+0.22, cz+0.25, 0.06, 0.28, 0.36)
	b.lampWarm.addBoxCenter(cx, roofTopY-headerH-0.04, cz, cabinW*0.50, 0.04, cabinL*0.60)

	// Rooftop security package: surveillance PTZ camera mast, amber strobe beacon & whip antenna
	camZ := cz - cabinL*0.36
	b.steel.addCylinderY(mtlbtTranslate(cx+cabinW*0.32, roofTopY+0.30, camZ), 0.03, 0.03, 0.42, 8, true, true)
	b.hazardBlack.addBoxCenter(cx+cabinW*0.32, roofTopY+0.52, camZ-0.06, 0.14, 0.12, 0.26)
	// Rooftop warning beacon
	b.steel.addBoxCenter(cx, roofTopY+0.14, cz, 0.55, 0.08, 0.22)
	b.ledAmber.addBoxCenter(cx, roofTopY+0.24, cz, 0.46, 0.12, 0.16)
	// Whip antenna
	b.stainless.addCylinderY(mtlbtTranslate(cx-cabinW*0.35, roofTopY+0.48, cz+cabinL*0.32), 0.015, 0.008, 0.78, 6, true, true)

	// Lane-side License Plate Reader (LPR) camera stanchion on approach side of far curb
	lprX := ly.rightCurbX - ly.rightCurbW*0.15
	lprZ := -ly.canopyL*0.32 - 0.35
	b.steel.addCylinderY(mtlbtTranslate(lprX, baseY+0.68, lprZ), 0.045, 0.045, 1.36, 10, true, true)
	lprHeadT := mtlbtTranslate(lprX-0.08, baseY+1.38, lprZ).then(mtlbtRotY(-0.55))
	b.hazardBlack.addBox(lprHeadT, 0.18, 0.14, 0.28)
	b.ledAmber.addBox(lprHeadT.then(mtlbtTranslate(0, 0, -0.145)), 0.10, 0.05, 0.015)
}

// -----------------------------------------------------------------------------
// Lane Barrier Boom Gate (Articulated with -open 0..1)
// -----------------------------------------------------------------------------

func mtlbtAddBoomGate(b *mtlbtBuckets, ly mtlbtLayout, opts mtlbtOptions) {
	baseY := ly.islandH
	cabW := 0.38
	cabH := 1.06
	cabD := 0.40
	cabX := ly.islandX + ly.islandW*0.5 - cabW*0.5 - 0.08
	cabZ := ly.islandL*0.5 - ly.islandW*0.5 - 0.35
	if cabZ < 1.2 {
		cabZ = 1.2
	}

	// Barrier motor cabinet on concrete island
	b.cladding.addBoxCenter(cabX, baseY+cabH*0.5, cabZ, cabW, cabH, cabD)
	// Beveled dark top cap
	b.hazardBlack.addBoxCenter(cabX, baseY+cabH+0.035, cabZ, cabW+0.04, 0.07, cabD+0.04)
	// Stainless base collar
	b.stainless.addBoxCenter(cabX, baseY+0.04, cabZ, cabW+0.06, 0.08, cabD+0.06)
	// Status indicator bar on approach (-Z) face of cabinet
	if opts.Open >= 0.5 {
		b.signalGreen.addBoxCenter(cabX, baseY+cabH-0.14, cabZ-cabD*0.5-0.015, cabW*0.65, 0.06, 0.02)
	} else {
		b.signalRed.addBoxCenter(cabX, baseY+cabH-0.14, cabZ-cabD*0.5-0.015, cabW*0.65, 0.06, 0.02)
	}

	// Pivot hub on the lane-facing (+X) side of cabinet
	pivotX := cabX + cabW*0.5 + 0.06
	pivotY := baseY + cabH*0.78
	pivotZ := cabZ
	hubT := mtlbtTranslate(pivotX, pivotY, pivotZ).then(mtlbtRotX(math.Pi * 0.5))
	b.steel.addCylinderY(hubT, 0.11, 0.11, 0.16, 12, true, true)

	// Boom arm rotates around Z axis: 0 = horizontal across lane (+X), 1 = raised 82 degrees (+Y)
	maxAngle := 82.0 * math.Pi / 180.0
	angle := opts.Open * maxAngle
	armT := mtlbtTranslate(pivotX, pivotY, pivotZ).then(mtlbtRotZ(angle))

	// Span from pivot to far-side rest post on right curb
	restX := ly.rightCurbX - ly.rightCurbW*0.18
	armLen := math.Max(restX-pivotX+0.12, ly.laneW*0.86)
	armH := 0.095
	armThick := 0.055

	// Clamp bracket & counterweight tail on -X side of pivot
	b.steel.addBox(armT.then(mtlbtTranslate(-0.18, 0, 0)), 0.42, armH*1.35, armThick*1.5)
	b.hazardBlack.addBox(armT.then(mtlbtTranslate(-0.34, 0, 0)), 0.16, armH*1.6, armThick*1.8)

	// Alternating red and white reflective segments along the boom arm
	stripeCount := int(math.Round(armLen / 0.36))
	if stripeCount < 6 {
		stripeCount = 6
	}
	segLen := armLen / float64(stripeCount)
	for i := 0; i < stripeCount; i++ {
		sx := (float64(i) + 0.5) * segLen
		target := b.barrierRed
		if i%2 == 1 {
			target = b.barrierWhite
		}
		target.addBox(armT.then(mtlbtTranslate(sx, 0, 0)), segLen*0.99, armH, armThick)
	}
	// Rubber bottom cushion strip along the underside of the boom arm
	b.hazardBlack.addBox(armT.then(mtlbtTranslate(armLen*0.5, -armH*0.58, 0)), armLen*0.98, 0.025, armThick*0.75)

	// Forked rest-post cradle on far-right curb catching the closed boom tip
	restH := pivotY - baseY - armH*0.55
	if restH > 0.25 {
		b.steel.addCylinderY(mtlbtTranslate(restX, baseY+restH*0.5, cabZ), 0.04, 0.04, restH, 10, true, true)
		b.steel.addBoxCenter(restX, baseY+restH, cabZ, 0.12, 0.04, 0.18)
		// Fork tines
		b.hazardBlack.addBoxCenter(restX, baseY+restH+0.08, cabZ-0.07, 0.08, 0.14, 0.03)
		b.hazardBlack.addBoxCenter(restX, baseY+restH+0.08, cabZ+0.07, 0.08, 0.14, 0.03)
	}
}

// -----------------------------------------------------------------------------
// Overhead Steel Canopy, Lane Signal (Green Arrow / Red X) & Fare LED Readout
// -----------------------------------------------------------------------------

func mtlbtAddCanopy(b *mtlbtBuckets, ly mtlbtLayout, opts mtlbtOptions, rng *mtlbtRNG) {
	baseY := ly.islandH
	colH := ly.canopyBotY - baseY
	fasciaH := ly.canopyTopY - ly.canopyBotY
	fasciaMidY := ly.canopyBotY + fasciaH*0.5

	// Support columns: two pairs along Z (front and rear of canopy) on both island and right curb
	colSpanZ := ly.canopyL * 0.34
	colW := mtlbtClamp(ly.width*0.048, 0.22, 0.38)
	colXLeft := ly.islandX - ly.islandW*0.26
	if opts.Style == mtlbtStyleAutomated {
		colXLeft = ly.islandX
	}
	colXRight := ly.rightCurbX

	for _, cx := range []float64{colXLeft, colXRight} {
		for _, cz := range []float64{-colSpanZ, colSpanZ} {
			// Bolted steel baseplate
			b.steel.addBoxCenter(cx, baseY+0.03, cz, colW*1.65, 0.06, colW*1.65)
			// Column shaft
			b.steel.addBoxCenter(cx, baseY+colH*0.5, cz, colW, colH, colW)
			// Top capital gusset plate
			b.steel.addBoxCenter(cx, ly.canopyBotY-0.08, cz, colW*1.5, 0.16, colW*1.5)
		}
	}

	// Main overhead canopy structural roof deck & fascia
	deckH := fasciaH * 0.36
	b.steel.addBoxCenter(0, ly.canopyBotY+deckH*0.5, 0, ly.width*0.96, deckH, ly.canopyL*0.96)

	// Perimeter fascia cladding panels with architectural horizontal trim ribs
	fasciaThick := 0.14
	// Front (-Z) and rear (+Z) fascia beams
	b.cladding.addBoxCenter(0, fasciaMidY, -ly.canopyL*0.5+fasciaThick*0.5, ly.width, fasciaH, fasciaThick)
	b.cladding.addBoxCenter(0, fasciaMidY, ly.canopyL*0.5-fasciaThick*0.5, ly.width, fasciaH, fasciaThick)
	// Left (-X) and right (+X) fascia beams
	b.cladding.addBoxCenter(-ly.width*0.5+fasciaThick*0.5, fasciaMidY, 0, fasciaThick, fasciaH, ly.canopyL)
	b.cladding.addBoxCenter(ly.width*0.5-fasciaThick*0.5, fasciaMidY, 0, fasciaThick, fasciaH, ly.canopyL)

	// Accent horizontal fascia reveal stripe & top coping rim
	b.stainless.addBoxCenter(0, ly.canopyTopY+0.03, 0, ly.width+0.08, 0.06, ly.canopyL+0.08)
	b.hazardYellow.addBoxCenter(0, ly.canopyBotY+0.06, -ly.canopyL*0.5-0.015, ly.width+0.02, 0.09, 0.03)
	b.hazardYellow.addBoxCenter(0, ly.canopyBotY+0.06, ly.canopyL*0.5+0.015, ly.width+0.02, 0.09, 0.03)

	// Underside steel purlin cross-beams
	beamCount := 4
	for i := 0; i < beamCount; i++ {
		bz := -ly.canopyL*0.38 + float64(i)*(ly.canopyL*0.76/float64(beamCount-1))
		b.steel.addBoxCenter(0, ly.canopyBotY-0.05, bz, ly.width-0.30, 0.10, 0.14)
	}

	// Recessed overhead canopy downlights illuminating the vehicle lane
	for _, lz := range []float64{-ly.canopyL * 0.24, 0.0, ly.canopyL * 0.24} {
		b.steel.addBoxCenter(ly.laneX, ly.canopyBotY-0.02, lz, 0.52, 0.04, 0.52)
		b.lampWarm.addBoxCenter(ly.laneX, ly.canopyBotY-0.045, lz, 0.42, 0.02, 0.42)
	}

	// Overhead Lane Status Signal Box (Green Arrow / Red X) centered over lane on approach (-Z) fascia
	sigW := mtlbtClamp(ly.laneW*0.30, 0.72, 1.10)
	sigH := mtlbtClamp(fasciaH*0.82, 0.46, 0.76)
	sigZ := -ly.canopyL*0.5 - 0.10
	mtlbtAddLaneSignal(b, ly.laneX, fasciaMidY, sigZ, sigW, sigH)

	// Fare LED Readout Sign mounted on the approach side of the canopy over the island/lane edge
	fareW := mtlbtClamp(ly.width*0.24, 0.95, 1.55)
	fareH := mtlbtClamp(fasciaH*0.64, 0.36, 0.56)
	fareX := ly.islandX + ly.islandW*0.32
	fareY := ly.canopyBotY - fareH*0.5 - 0.14
	fareZ := -ly.canopyL*0.5 + 0.12
	mtlbtAddFareSign(b, fareX, fareY, fareZ, fareW, fareH, opts.Style, rng)

	// Style-specific overhead canopy attachments
	switch opts.Style {
	case mtlbtStyleAutomated:
		// Overhead ETC / RFID antenna transceiver array hanging over the lane centerline
		for _, az := range []float64{-ly.canopyL * 0.28, ly.canopyL * 0.18} {
			b.steel.addBoxCenter(ly.laneX, ly.canopyBotY-0.22, az, 0.10, 0.40, 0.10)
			antT := mtlbtTranslate(ly.laneX, ly.canopyBotY-0.44, az).then(mtlbtRotX(0.32))
			b.barrierWhite.addBox(antT, 0.72, 0.08, 0.42)
			b.steel.addBox(antT.then(mtlbtTranslate(0, 0.05, 0)), 0.76, 0.03, 0.46)
		}
	case mtlbtStyleCustoms:
		// Overhead customs lane number placard & twin inspection cameras
		b.barrierWhite.addBoxCenter(ly.islandX, fasciaMidY, -ly.canopyL*0.5-0.06, 0.85, fasciaH*0.65, 0.06)
		b.hazardBlack.addBoxCenter(ly.islandX, fasciaMidY, -ly.canopyL*0.5-0.095, 0.72, fasciaH*0.50, 0.02)
		// Twin overhead LPR cameras angled toward approaching lane
		for _, dx := range []float64{-ly.laneW * 0.28, ly.laneW * 0.28} {
			camT := mtlbtTranslate(ly.laneX+dx, ly.canopyBotY-0.18, -ly.canopyL*0.42).then(mtlbtRotX(0.38))
			b.hazardBlack.addBox(camT, 0.14, 0.12, 0.28)
			b.steel.addBoxCenter(ly.laneX+dx, ly.canopyBotY-0.09, -ly.canopyL*0.42, 0.06, 0.16, 0.06)
		}
	}
}

// mtlbtAddLaneSignal builds the overhead lane status signal box with both a green downward arrow
// and a red X indicator on the approach (-Z) face.
func mtlbtAddLaneSignal(b *mtlbtBuckets, cx, cy, cz, w, h float64) {
	// Dark signal housing box & sun-hood visor
	b.hazardBlack.addBoxCenter(cx, cy, cz, w, h, 0.18)
	// Sun visor hood extending toward -Z
	b.steel.addBoxCenter(cx, cy+h*0.5-0.02, cz-0.16, w+0.04, 0.04, 0.22)
	b.steel.addBoxCenter(cx-w*0.5-0.02, cy, cz-0.12, 0.04, h, 0.16)
	b.steel.addBoxCenter(cx+w*0.5+0.02, cy, cz-0.12, 0.04, h, 0.16)

	faceZ := cz - 0.10

	// Left half: Green Downward Arrow
	arrowX := cx - w*0.23
	arrowH := h * 0.68
	barT := math.Max(h*0.09, 0.035)
	// Arrow vertical shaft
	b.signalGreen.addBoxCenter(arrowX, cy+arrowH*0.12, faceZ, barT, arrowH*0.64, 0.025)
	// Arrowhead V-chevrons pointing down (-Y)
	headLen := arrowH * 0.44
	leftWing := mtlbtTranslate(arrowX-headLen*0.28, cy-arrowH*0.16, faceZ).then(mtlbtRotZ(math.Pi * 0.25))
	rightWing := mtlbtTranslate(arrowX+headLen*0.28, cy-arrowH*0.16, faceZ).then(mtlbtRotZ(-math.Pi * 0.25))
	b.signalGreen.addBox(leftWing, barT, headLen, 0.025)
	b.signalGreen.addBox(rightWing, barT, headLen, 0.025)

	// Right half: Red X
	crossX := cx + w*0.23
	crossLen := h * 0.68
	diag1 := mtlbtTranslate(crossX, cy, faceZ).then(mtlbtRotZ(math.Pi * 0.25))
	diag2 := mtlbtTranslate(crossX, cy, faceZ).then(mtlbtRotZ(-math.Pi * 0.25))
	b.signalRed.addBox(diag1, barT, crossLen, 0.025)
	b.signalRed.addBox(diag2, barT, crossLen, 0.025)
}

// mtlbtAddFareSign builds the lane-side LED fare readout sign with 7-segment digits.
func mtlbtAddFareSign(b *mtlbtBuckets, cx, cy, cz, w, h float64, style string, rng *mtlbtRNG) {
	// Mounting brackets hanging from canopy soffit
	b.steel.addBoxCenter(cx-w*0.36, cy+h*0.5+0.08, cz, 0.06, 0.18, 0.06)
	b.steel.addBoxCenter(cx+w*0.36, cy+h*0.5+0.08, cz, 0.06, 0.18, 0.06)

	// Weatherproof aluminum housing & sun visor
	b.hazardBlack.addBoxCenter(cx, cy, cz, w, h, 0.16)
	b.steel.addBoxCenter(cx, cy+h*0.5-0.015, cz-0.12, w+0.04, 0.03, 0.14)

	// 4-digit 7-segment LED fare readout (e.g. "2.50", "4.00", "3.75", "0.00")
	// Bitmask order: a(top), b(top-right), c(bot-right), d(bot), e(bot-left), f(top-left), g(mid)
	digitMasks := [10]uint8{
		0b0111111, // 0
		0b0000110, // 1
		0b1011011, // 2
		0b1001111, // 3
		0b1100110, // 4
		0b1101101, // 5
		0b1111101, // 6
		0b0000111, // 7
		0b1111111, // 8
		0b1101111, // 9
	}

	var digits [4]int
	switch style {
	case mtlbtStyleCustoms:
		// Customs lane code / inspection readout
		digits = [4]int{0, 1 + rng.intn(8), 0, 0}
	case mtlbtStyleAutomated:
		fares := [][4]int{{1, 5, 0, 0}, {2, 2, 5, 0}, {3, 5, 0, 0}, {4, 7, 5, 0}}
		digits = fares[rng.intn(len(fares))]
	default:
		fares := [][4]int{{2, 5, 0, 0}, {3, 0, 0, 0}, {4, 5, 0, 0}, {5, 2, 5, 0}}
		digits = fares[rng.intn(len(fares))]
	}

	faceZ := cz - 0.092
	digitW := w * 0.16
	digitH := h * 0.62
	segT := math.Max(h*0.075, 0.022)
	spacing := w * 0.21
	startX := cx - spacing*1.5

	for idx, d := range digits {
		dx := startX + float64(idx)*spacing
		mask := digitMasks[d%10]
		hw := digitW * 0.44
		hh := digitH * 0.46
		// a: top
		if mask&(1<<0) != 0 {
			b.ledAmber.addBoxCenter(dx, cy+hh, faceZ, digitW*0.82, segT, 0.018)
		}
		// b: top-right
		if mask&(1<<1) != 0 {
			b.ledAmber.addBoxCenter(dx+hw, cy+hh*0.5, faceZ, segT, hh*0.86, 0.018)
		}
		// c: bot-right
		if mask&(1<<2) != 0 {
			b.ledAmber.addBoxCenter(dx+hw, cy-hh*0.5, faceZ, segT, hh*0.86, 0.018)
		}
		// d: bottom
		if mask&(1<<3) != 0 {
			b.ledAmber.addBoxCenter(dx, cy-hh, faceZ, digitW*0.82, segT, 0.018)
		}
		// e: bot-left
		if mask&(1<<4) != 0 {
			b.ledAmber.addBoxCenter(dx-hw, cy-hh*0.5, faceZ, segT, hh*0.86, 0.018)
		}
		// f: top-left
		if mask&(1<<5) != 0 {
			b.ledAmber.addBoxCenter(dx-hw, cy+hh*0.5, faceZ, segT, hh*0.86, 0.018)
		}
		// g: middle
		if mask&(1<<6) != 0 {
			b.ledAmber.addBoxCenter(dx, cy, faceZ, digitW*0.82, segT, 0.018)
		}
	}
	// Decimal point between digit 0 and digit 1
	b.ledAmber.addBoxCenter(startX+spacing*0.5, cy-digitH*0.42, faceZ, segT*1.1, segT*1.1, 0.018)
}

// -----------------------------------------------------------------------------
// Material presets & scene construction
// -----------------------------------------------------------------------------

type mtlbtMaterials struct {
	concrete     scenemodel.Material
	asphalt      scenemodel.Material
	steel        scenemodel.Material
	cladding     scenemodel.Material
	stainless    scenemodel.Material
	glass        scenemodel.Material
	hazardYellow scenemodel.Material
	hazardBlack  scenemodel.Material
	barrierRed   scenemodel.Material
	barrierWhite scenemodel.Material
	signalGreen  scenemodel.Material
	signalRed    scenemodel.Material
	ledAmber     scenemodel.Material
	lampWarm     scenemodel.Material
}

func mtlbtBuildMaterials(opts mtlbtOptions) mtlbtMaterials {
	m := mtlbtMaterials{
		concrete: scenemodel.Material{
			Name:      "tollbooth_concrete",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.61, Z: 0.59, W: 1.0},
			Roughness: 0.88,
			Metallic:  0.02,
		},
		asphalt: scenemodel.Material{
			Name:      "tollbooth_asphalt",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.18, W: 1.0},
			Roughness: 0.92,
			Metallic:  0.02,
		},
		steel: scenemodel.Material{
			Name:      "tollbooth_structural_steel",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.37, Z: 0.41, W: 1.0},
			Roughness: 0.46,
			Metallic:  0.76,
		},
		cladding: scenemodel.Material{
			Name:      "tollbooth_canopy_cladding",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.34, Z: 0.52, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.28,
		},
		stainless: scenemodel.Material{
			Name:      "tollbooth_stainless_steel",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.88,
		},
		glass: scenemodel.Material{
			Name:        "tollbooth_tinted_glass",
			BaseColor:   math3d.Vec4{X: 0.44, Y: 0.62, Z: 0.74, W: 0.36},
			Roughness:   0.08,
			Metallic:    0.08,
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		},
		hazardYellow: scenemodel.Material{
			Name:      "tollbooth_hazard_yellow",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.72, Z: 0.08, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.08,
		},
		hazardBlack: scenemodel.Material{
			Name:      "tollbooth_hazard_black",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
			Roughness: 0.68,
			Metallic:  0.12,
		},
		barrierRed: scenemodel.Material{
			Name:      "tollbooth_barrier_red",
			BaseColor: math3d.Vec4{X: 0.84, Y: 0.13, Z: 0.12, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.10,
		},
		barrierWhite: scenemodel.Material{
			Name:      "tollbooth_barrier_white",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.94, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.08,
		},
		signalGreen: scenemodel.Material{
			Name:      "tollbooth_signal_green",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.42, Z: 0.18, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.05,
		},
		signalRed: scenemodel.Material{
			Name:      "tollbooth_signal_red",
			BaseColor: math3d.Vec4{X: 0.45, Y: 0.10, Z: 0.10, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.05,
		},
		ledAmber: scenemodel.Material{
			Name:      "tollbooth_fare_led_amber",
			BaseColor: math3d.Vec4{X: 0.48, Y: 0.30, Z: 0.08, W: 1.0},
			Roughness: 0.24,
			Metallic:  0.05,
		},
		lampWarm: scenemodel.Material{
			Name:      "tollbooth_canopy_downlight",
			BaseColor: math3d.Vec4{X: 0.80, Y: 0.80, Z: 0.78, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.05,
		},
	}

	// Style-specific cladding accent defaults
	switch opts.Style {
	case mtlbtStyleAutomated:
		m.cladding.BaseColor = math3d.Vec4{X: 0.12, Y: 0.46, Z: 0.36, W: 1.0} // highway ETC teal-green
	case mtlbtStyleCustoms:
		m.cladding.BaseColor = math3d.Vec4{X: 0.20, Y: 0.25, Z: 0.34, W: 1.0} // federal border navy-slate
	}

	// Apply material preset overrides
	switch opts.Material {
	case mtlbtMatWeathered:
		m.concrete.BaseColor = math3d.Vec4{X: 0.50, Y: 0.48, Z: 0.44, W: 1.0}
		m.concrete.Roughness = 0.94
		m.steel.BaseColor = math3d.Vec4{X: 0.34, Y: 0.32, Z: 0.30, W: 1.0}
		m.steel.Roughness = 0.68
		m.steel.Metallic = 0.54
		m.cladding.BaseColor = math3d.Vec4{
			X: m.cladding.BaseColor.X*0.78 + 0.08,
			Y: m.cladding.BaseColor.Y*0.78 + 0.07,
			Z: m.cladding.BaseColor.Z*0.78 + 0.05,
			W: 1.0,
		}
		m.cladding.Roughness = 0.68
		m.stainless.Roughness = 0.46
		m.hazardYellow.BaseColor = math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.14, W: 1.0}
		m.hazardYellow.Roughness = 0.64
	case mtlbtMatStainless:
		m.cladding.Name = "tollbooth_brushed_stainless_cladding"
		m.cladding.BaseColor = math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.84, W: 1.0}
		m.cladding.Roughness = 0.26
		m.cladding.Metallic = 0.88
		m.steel.BaseColor = math3d.Vec4{X: 0.64, Y: 0.68, Z: 0.72, W: 1.0}
		m.steel.Roughness = 0.32
		m.steel.Metallic = 0.86
	case mtlbtMatIndustrial:
		m.cladding.Name = "tollbooth_industrial_gunmetal"
		m.cladding.BaseColor = math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.24, W: 1.0}
		m.cladding.Roughness = 0.52
		m.cladding.Metallic = 0.66
		m.steel.BaseColor = math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0}
		m.steel.Roughness = 0.56
		m.steel.Metallic = 0.78
	}

	// Emissive illumination when -lit=true
	if opts.Lit {
		if opts.Open >= 0.5 {
			m.signalGreen.BaseColor = math3d.Vec4{X: 0.20, Y: 1.0, Z: 0.36, W: 1.0}
			m.signalGreen.Emissive = math3d.Vec3{X: 0.35, Y: 3.4, Z: 0.65}
			m.signalGreen.Roughness = 0.12
		} else {
			m.signalRed.BaseColor = math3d.Vec4{X: 1.0, Y: 0.18, Z: 0.14, W: 1.0}
			m.signalRed.Emissive = math3d.Vec3{X: 3.5, Y: 0.35, Z: 0.22}
			m.signalRed.Roughness = 0.12
		}

		m.ledAmber.BaseColor = math3d.Vec4{X: 1.0, Y: 0.72, Z: 0.16, W: 1.0}
		m.ledAmber.Emissive = math3d.Vec3{X: 3.2, Y: 1.9, Z: 0.25}
		m.ledAmber.Roughness = 0.14

		m.lampWarm.BaseColor = math3d.Vec4{X: 1.0, Y: 0.96, Z: 0.86, W: 1.0}
		m.lampWarm.Emissive = math3d.Vec3{X: 2.6, Y: 2.3, Z: 1.8}
		m.lampWarm.Roughness = 0.12
	}

	return m
}

func mtlbtCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}

func mtlbtCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtlbtCleanFloat(v[0]), mtlbtCleanFloat(v[1]), mtlbtCleanFloat(v[2])}
}

func mtlbtBuildScene(opts mtlbtOptions) (*scenemodel.Built, mtlbtReport, error) {
	if !mtlbtValidStyle(opts.Style) {
		return nil, mtlbtReport{}, fmt.Errorf("gen mesh tollbooth: invalid style %q", opts.Style)
	}
	if !mtlbtValidMaterial(opts.Material) {
		return nil, mtlbtReport{}, fmt.Errorf("gen mesh tollbooth: invalid material %q", opts.Material)
	}

	ly := mtlbtComputeLayout(opts)
	rng := mtlbtNewRNG(opts.Seed)
	b := mtlbtNewBuckets()

	// 1. Concrete island, bullnose crash-attenuator with hazard chevrons, curb pier & lane apron
	mtlbtAddIsland(b, ly, opts.Style)

	// 2. Style-specific booth / automated station / customs cabin
	switch opts.Style {
	case mtlbtStyleAutomated:
		mtlbtAddAutomatedStation(b, ly, rng)
	case mtlbtStyleCustoms:
		mtlbtAddCustomsBooth(b, ly, rng)
	default:
		mtlbtAddHighwayBooth(b, ly, rng)
	}

	// 3. Articulated boom barrier gate
	mtlbtAddBoomGate(b, ly, opts)

	// 4. Overhead steel canopy, green arrow / red X lane signal & fare LED readout
	mtlbtAddCanopy(b, ly, opts, rng)

	// Ensure exact grounding on y = 0
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shift
			}
		}
	}

	mats := mtlbtBuildMaterials(opts)
	type mtlbtEntry struct {
		sub *mtlbtSubmesh
		mat scenemodel.Material
	}
	entries := []mtlbtEntry{
		{sub: b.concrete, mat: mats.concrete},
		{sub: b.asphalt, mat: mats.asphalt},
		{sub: b.steel, mat: mats.steel},
		{sub: b.cladding, mat: mats.cladding},
		{sub: b.stainless, mat: mats.stainless},
		{sub: b.glass, mat: mats.glass},
		{sub: b.hazardYellow, mat: mats.hazardYellow},
		{sub: b.hazardBlack, mat: mats.hazardBlack},
		{sub: b.barrierRed, mat: mats.barrierRed},
		{sub: b.barrierWhite, mat: mats.barrierWhite},
		{sub: b.signalGreen, mat: mats.signalGreen},
		{sub: b.signalRed, mat: mats.signalRed},
		{sub: b.ledAmber, mat: mats.ledAmber},
		{sub: b.lampWarm, mat: mats.lampWarm},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	hasEmissive := false
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		if e.mat.Emissive.X > 0 || e.mat.Emissive.Y > 0 || e.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("tollbooth")
	if err := root.AddChild(node); err != nil {
		return nil, mtlbtReport{}, fmt.Errorf("gen mesh tollbooth: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tollbooth": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "tollbooth",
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

	rep := mtlbtReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Length:      mtlbtCleanFloat(bMax[2] - bMin[2]),
		Width:       mtlbtCleanFloat(bMax[0] - bMin[0]),
		Height:      mtlbtCleanFloat(bMax[1] - bMin[1]),
		Open:        mtlbtCleanFloat(opts.Open),
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mtlbtCleanVec3(bMin),
		BoundsMax:   mtlbtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtlbtWriteGLB(outPath string, opts mtlbtOptions) (mtlbtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtlbtReport{}, errors.New("gen mesh tollbooth: output path is required")
	}
	built, rep, err := mtlbtBuildScene(opts)
	if err != nil {
		return mtlbtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtlbtReport{}, fmt.Errorf("gen mesh tollbooth: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtlbtReport{}, fmt.Errorf("gen mesh tollbooth: mkdir: %w", err)
	}
	if err := mtlbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtlbtReport{}, fmt.Errorf("gen mesh tollbooth: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mtlbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtollbooth-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
