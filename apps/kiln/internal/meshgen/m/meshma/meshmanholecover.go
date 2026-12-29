package meshma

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
	mmnhcStyleSewer = "sewer"
	mmnhcStyleGrate = "grate"
	mmnhcStyleScifi = "scifi"

	mmnhcMatCastIron   = "castiron"
	mmnhcMatRusted     = "rusted"
	mmnhcMatGalvanized = "galvanized"
	mmnhcMatBronze     = "bronze"
	mmnhcMatTitanium   = "titanium"

	mmnhcCollarConcrete = "concrete"
	mmnhcCollarAsphalt  = "asphalt"
	mmnhcCollarIron     = "iron"
	mmnhcCollarSteel    = "steel"

	mmnhcDefaultStyle     = mmnhcStyleSewer
	mmnhcDefaultDiameter  = 0.76
	mmnhcDefaultWidth     = 0.76
	mmnhcDefaultThickness = 0.06
	mmnhcDefaultOpen      = 0.0
	mmnhcDefaultMaterial  = mmnhcMatCastIron
	mmnhcDefaultCollar    = mmnhcCollarConcrete
	mmnhcDefaultSeed      = int64(1)

	mmnhcMinSpan      = 0.30
	mmnhcMaxSpan      = 2.50
	mmnhcMinThickness = 0.02
	mmnhcMaxThickness = 0.30
)

var MeshmanholecoverCommand = &clikit.Command{
	Name:    "meshmanholecover",
	Summary: "Generate procedural urban cast-iron sewer manhole cover, hinged storm-drain grate, and sci-fi sub-deck hatch GLBs (sewer, grate, scifi)",
	Define:  mmnhcDefine,
}

type mmnhcOptions struct {
	Style     string
	Diameter  float64
	Width     float64
	Thickness float64
	Open      float64
	Material  string
	Collar    string
	Seed      int64
}

type mmnhcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Diameter    float64    `json:"diameter"`
	Width       float64    `json:"width"`
	Thickness   float64    `json:"thickness"`
	Open        float64    `json:"open"`
	Material    string     `json:"material"`
	Collar      string     `json:"collar"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mmnhcResult struct {
	clikit.Result
	mmnhcReport
}

func mmnhcValidStyle(s string) bool {
	switch s {
	case mmnhcStyleSewer, mmnhcStyleGrate, mmnhcStyleScifi:
		return true
	default:
		return false
	}
}

func mmnhcValidMaterial(m string) bool {
	switch m {
	case mmnhcMatCastIron, mmnhcMatRusted, mmnhcMatGalvanized, mmnhcMatBronze, mmnhcMatTitanium:
		return true
	default:
		return false
	}
}

func mmnhcValidCollar(c string) bool {
	switch c {
	case mmnhcCollarConcrete, mmnhcCollarAsphalt, mmnhcCollarIron, mmnhcCollarSteel:
		return true
	default:
		return false
	}
}

func mmnhcValidSpan(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	return v == 0 || (v >= mmnhcMinSpan && v <= mmnhcMaxSpan)
}

func mmnhcValidThickness(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	return v == 0 || (v >= mmnhcMinThickness && v <= mmnhcMaxThickness)
}

func mmnhcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		style     string
		diameter  float64
		width     float64
		thickness float64
		open      float64
		material  string
		collar    string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmnhcDefaultStyle, "manhole cover `style`: sewer, grate, or scifi")
	fs.Float64Var(&diameter, "diameter", 0, "cover `diameter` in meters for circular styles (0 = style default; 0.30..2.50)")
	fs.Float64Var(&width, "width", 0, "outer frame `width` in meters for square grate style (0 = style default; 0.30..2.50)")
	fs.Float64Var(&thickness, "thickness", 0, "cover and collar `thickness` in meters (0 = style default; 0.02..0.30)")
	fs.Float64Var(&open, "open", mmnhcDefaultOpen, "lid opening `fraction` in [0.0, 1.0] (0 = seated flush, 1 = ajar/open revealing shaft rim and ladder rung)")
	fs.StringVar(&material, "material", mmnhcDefaultMaterial, "cover metal `preset`: castiron, rusted, galvanized, bronze, or titanium")
	fs.StringVar(&collar, "collar", mmnhcDefaultCollar, "outer collar ring `preset`: concrete, asphalt, iron, or steel")
	fs.Int64Var(&seed, "seed", mmnhcDefaultSeed, "deterministic PRNG `seed` for lug wear, bolt angle, and lid offset variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh manholecover takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh manholecover needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mmnhcValidStyle(styleNorm) {
			return clikit.Usagef("-style must be sewer, grate, or scifi, got %q", style)
		}
		if !mmnhcValidSpan(diameter) {
			return clikit.Usagef("-diameter must be 0 or in [%.2f, %.2f], got %v", mmnhcMinSpan, mmnhcMaxSpan, diameter)
		}
		if !mmnhcValidSpan(width) {
			return clikit.Usagef("-width must be 0 or in [%.2f, %.2f], got %v", mmnhcMinSpan, mmnhcMaxSpan, width)
		}
		if !mmnhcValidThickness(thickness) {
			return clikit.Usagef("-thickness must be 0 or in [%.2f, %.2f], got %v", mmnhcMinThickness, mmnhcMaxThickness, thickness)
		}
		if math.IsNaN(open) || math.IsInf(open, 0) || open < 0.0 || open > 1.0 {
			return clikit.Usagef("-open must be finite and in [0.0, 1.0], got %v", open)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mmnhcValidMaterial(matNorm) {
			return clikit.Usagef("-material must be castiron, rusted, galvanized, bronze, or titanium, got %q", material)
		}
		collarNorm := strings.ToLower(strings.TrimSpace(collar))
		if !mmnhcValidCollar(collarNorm) {
			return clikit.Usagef("-collar must be concrete, asphalt, iron, or steel, got %q", collar)
		}

		opts := mmnhcResolveOptions(mmnhcOptions{
			Style:     styleNorm,
			Diameter:  diameter,
			Width:     width,
			Thickness: thickness,
			Open:      open,
			Material:  matNorm,
			Collar:    collarNorm,
			Seed:      seed,
		})

		rep, err := mmnhcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmnhcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshmanholecover"},
			mmnhcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, diameter=%.2f, width=%.2f, thickness=%.3f, open=%.2f, material=%s, collar=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Diameter, rep.Width, rep.Thickness, rep.Open, rep.Material, rep.Collar, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmnhcResolveOptions(opts mmnhcOptions) mmnhcOptions {
	if opts.Style == "" {
		opts.Style = mmnhcDefaultStyle
	}
	if opts.Material == "" {
		opts.Material = mmnhcDefaultMaterial
	}
	if opts.Collar == "" {
		opts.Collar = mmnhcDefaultCollar
	}
	switch opts.Style {
	case mmnhcStyleGrate:
		if opts.Width == 0 {
			if opts.Diameter > 0 {
				opts.Width = opts.Diameter
			} else {
				opts.Width = mmnhcDefaultWidth
			}
		}
		if opts.Diameter == 0 {
			opts.Diameter = opts.Width
		}
		if opts.Thickness == 0 {
			opts.Thickness = mmnhcDefaultThickness
		}
	case mmnhcStyleScifi:
		if opts.Diameter == 0 {
			if opts.Width > 0 {
				opts.Diameter = opts.Width
			} else {
				opts.Diameter = 0.92
			}
		}
		if opts.Width == 0 {
			opts.Width = opts.Diameter
		}
		if opts.Thickness == 0 {
			opts.Thickness = 0.08
		}
	default:
		if opts.Diameter == 0 {
			if opts.Width > 0 {
				opts.Diameter = opts.Width
			} else {
				opts.Diameter = mmnhcDefaultDiameter
			}
		}
		if opts.Width == 0 {
			opts.Width = opts.Diameter
		}
		if opts.Thickness == 0 {
			opts.Thickness = mmnhcDefaultThickness
		}
	}
	return opts
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mmnhcRNG struct {
	state uint64
}

func mmnhcNewRNG(seed int64) *mmnhcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmnhcRNG{state: s}
}

func (r *mmnhcRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mmnhcRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mmnhcRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mmnhcTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mmnhcIdentity() mmnhcTransform {
	return mmnhcTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mmnhcTranslate(x, y, z float64) mmnhcTransform {
	t := mmnhcIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mmnhcRotX(rad float64) mmnhcTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mmnhcTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mmnhcRotY(rad float64) mmnhcTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mmnhcTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mmnhcRotZ(rad float64) mmnhcTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mmnhcTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mmnhcTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mmnhcTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mmnhcTransform) then(local mmnhcTransform) mmnhcTransform {
	return mmnhcTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mmnhcTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mmnhcTransform) normal(x, y, z float64) math3d.Vec3 {
	v := t.vec(x, y, z)
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if n < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := 1.0 / n
	return math3d.Vec3{X: float32(v[0] * inv), Y: float32(v[1] * inv), Z: float32(v[2] * inv)}
}

// -----------------------------------------------------------------------------
// Submesh accumulator & geometric primitives
// -----------------------------------------------------------------------------

type mmnhcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mmnhcBuckets struct {
	cover    *mmnhcSubmesh
	frame    *mmnhcSubmesh
	collar   *mmnhcSubmesh
	bolts    *mmnhcSubmesh
	shaft    *mmnhcSubmesh
	accent   *mmnhcSubmesh
	emissive *mmnhcSubmesh
}

func mmnhcNewBuckets() *mmnhcBuckets {
	return &mmnhcBuckets{
		cover:    &mmnhcSubmesh{},
		frame:    &mmnhcSubmesh{},
		collar:   &mmnhcSubmesh{},
		bolts:    &mmnhcSubmesh{},
		shaft:    &mmnhcSubmesh{},
		accent:   &mmnhcSubmesh{},
		emissive: &mmnhcSubmesh{},
	}
}

func (b *mmnhcBuckets) all() []*mmnhcSubmesh {
	return []*mmnhcSubmesh{
		b.cover, b.frame, b.collar, b.bolts, b.shaft, b.accent, b.emissive,
	}
}

func (m *mmnhcSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mmnhcSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mmnhcSubmesh) addBox(t mmnhcTransform, sx, sy, sz float64) {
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

func (m *mmnhcSubmesh) addCylinder(t mmnhcTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

// addRing builds a hollow frustum / annular collar with outer bevel, inner wall, and top/bottom annular caps.
func (m *mmnhcSubmesh) addRing(t mmnhcTransform, rInBot, rOutBot, rInTop, rOutTop, height float64, segs int, capBot, capTop bool) {
	if height <= 1e-6 || rOutBot <= rInBot+1e-6 || rOutTop <= rInTop+1e-6 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5

	// Outer wall
	outSlope := (rOutBot - rOutTop) / height
	outLen := math.Sqrt(1.0 + outSlope*outSlope)
	outNy := outSlope / outLen
	outNr := 1.0 / outLen
	outBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := t.normal(ca*outNr, outNy, sa*outNr)
		m.addVertex(t.point(ca*rOutBot, -hy, sa*rOutBot), n, float32(u), 0)
		m.addVertex(t.point(ca*rOutTop, hy, sa*rOutTop), n, float32(u), float32(height))
	}
	for i := 0; i < segs; i++ {
		i0 := outBase + uint32(i*2)
		m.indices = append(m.indices, i0, i0+1, i0+3, i0, i0+3, i0+2)
	}

	// Inner wall (inward-facing normals)
	inSlope := (rInTop - rInBot) / height
	inLen := math.Sqrt(1.0 + inSlope*inSlope)
	inNy := inSlope / inLen
	inNr := -1.0 / inLen
	inBase := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := t.normal(ca*inNr, inNy, sa*inNr)
		m.addVertex(t.point(ca*rInBot, -hy, sa*rInBot), n, float32(u), 0)
		m.addVertex(t.point(ca*rInTop, hy, sa*rInTop), n, float32(u), float32(height))
	}
	for i := 0; i < segs; i++ {
		i0 := inBase + uint32(i*2)
		m.indices = append(m.indices, i0, i0+2, i0+3, i0, i0+3, i0+1)
	}

	// Top annular cap
	if capTop {
		nTop := t.normal(0, 1, 0)
		topBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(t.point(ca*rInTop, hy, sa*rInTop), nTop, float32(u), 0)
			m.addVertex(t.point(ca*rOutTop, hy, sa*rOutTop), nTop, float32(u), 1)
		}
		for i := 0; i < segs; i++ {
			i0 := topBase + uint32(i*2)
			m.indices = append(m.indices, i0, i0+2, i0+3, i0, i0+3, i0+1)
		}
	}

	// Bottom annular cap
	if capBot {
		nBot := t.normal(0, -1, 0)
		botBase := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(t.point(ca*rInBot, -hy, sa*rInBot), nBot, float32(u), 0)
			m.addVertex(t.point(ca*rOutBot, -hy, sa*rOutBot), nBot, float32(u), 1)
		}
		for i := 0; i < segs; i++ {
			i0 := botBase + uint32(i*2)
			m.indices = append(m.indices, i0, i0+1, i0+3, i0, i0+3, i0+2)
		}
	}
}

// addSquareFrame builds a hollow square frame (4 joined mitered/butt bars) centered at t.
func (m *mmnhcSubmesh) addSquareFrame(t mmnhcTransform, outerW, innerW, height float64) {
	wall := (outerW - innerW) * 0.5
	if wall <= 1e-6 || height <= 1e-6 {
		return
	}
	offset := innerW*0.5 + wall*0.5
	// +Z and -Z full-width bars
	m.addBox(t.then(mmnhcTranslate(0, 0, offset)), outerW, height, wall)
	m.addBox(t.then(mmnhcTranslate(0, 0, -offset)), outerW, height, wall)
	// +X and -X inner-span bars
	m.addBox(t.then(mmnhcTranslate(offset, 0, 0)), wall, height, innerW)
	m.addBox(t.then(mmnhcTranslate(-offset, 0, 0)), wall, height, innerW)
}

// addHexBolt places a washer and hex head bolt centered on its base at t (protruding along +Y).
func mmnhcAddHexBolt(bolts *mmnhcSubmesh, t mmnhcTransform, radius, height, yaw float64) {
	washerH := height * 0.28
	headH := height - washerH
	bolts.addCylinder(t.then(mmnhcTranslate(0, washerH*0.5, 0)), radius*1.32, radius*1.28, washerH, 12, true, true)
	bolts.addCylinder(t.then(mmnhcTranslate(0, washerH+headH*0.5, 0)).then(mmnhcRotY(yaw)), radius, radius*0.96, headH, 6, true, true)
}

// mmnhcAddLadderRung places a U-shaped utility shaft ladder rung anchored at zWall along -Z (protruding toward +Z).
func mmnhcAddLadderRung(bolts, frame *mmnhcSubmesh, yCenter, zWall, rungW, protrude, barR float64) {
	// Anchor plates flush against the interior wall
	plateW := barR * 3.8
	plateH := barR * 4.4
	plateD := barR * 1.2
	halfW := rungW * 0.5
	frame.addBox(mmnhcTranslate(-halfW, yCenter, zWall+plateD*0.5), plateW, plateH, plateD)
	frame.addBox(mmnhcTranslate(halfW, yCenter, zWall+plateD*0.5), plateW, plateH, plateD)

	// Side arms extending inward from the wall
	armLen := protrude
	bolts.addCylinder(mmnhcTranslate(-halfW, yCenter, zWall+armLen*0.5).then(mmnhcRotX(math.Pi*0.5)), barR, barR, armLen, 10, true, true)
	bolts.addCylinder(mmnhcTranslate(halfW, yCenter, zWall+armLen*0.5).then(mmnhcRotX(math.Pi*0.5)), barR, barR, armLen, 10, true, true)

	// Main horizontal tread bar
	bolts.addCylinder(mmnhcTranslate(0, yCenter, zWall+armLen).then(mmnhcRotZ(math.Pi*0.5)), barR*1.08, barR*1.08, rungW+barR*2.0, 12, true, true)

	// Anti-slip rib sleeves along the horizontal rung
	for i := -2; i <= 2; i++ {
		rx := float64(i) * (rungW * 0.16)
		bolts.addCylinder(mmnhcTranslate(rx, yCenter, zWall+armLen).then(mmnhcRotZ(math.Pi*0.5)), barR*1.24, barR*1.24, barR*1.1, 10, true, true)
	}
}

// mmnhcAddPrySlot places a recessed pry-bar pick hole with reinforced cast rim on a lid top surface.
func mmnhcAddPrySlot(cover, shaft *mmnhcSubmesh, t mmnhcTransform, slotW, slotL, rimH float64) {
	// Raised reinforced collar surround around the pick slot
	wall := math.Max(slotW*0.35, 0.008)
	cover.addBox(t.then(mmnhcTranslate(0, rimH*0.5, (slotL+wall)*0.5)), slotW+wall*2, rimH, wall)
	cover.addBox(t.then(mmnhcTranslate(0, rimH*0.5, -(slotL+wall)*0.5)), slotW+wall*2, rimH, wall)
	cover.addBox(t.then(mmnhcTranslate((slotW+wall)*0.5, rimH*0.5, 0)), wall, rimH, slotL)
	cover.addBox(t.then(mmnhcTranslate(-(slotW+wall)*0.5, rimH*0.5, 0)), wall, rimH, slotL)
	// Dark recessed slot interior plate
	shaft.addBox(t.then(mmnhcTranslate(0, rimH*0.25, 0)), slotW*0.92, rimH*0.5, slotL*0.92)
}

// -----------------------------------------------------------------------------
// Style 1: Classic Cast-Iron Concentric Waffle-Tread City Sewer Manhole
// -----------------------------------------------------------------------------

func mmnhcBuildSewer(b *mmnhcBuckets, opts mmnhcOptions, rng *mmnhcRNG) {
	lidR := opts.Diameter * 0.5
	thick := opts.Thickness
	shaftH := math.Max(thick*3.4, 0.24)
	rShaftIn := lidR * 0.84
	rShaftOut := lidR * 0.96
	rFrameOut := lidR * 1.07
	rCollarOut := lidR * 1.26

	// 1. Recessed dark circular shaft throat & bottom pit (grounded at y = 0)
	b.shaft.addCylinder(mmnhcTranslate(0, 0.01, 0), rShaftOut, rShaftOut, 0.02, 36, true, true)
	b.shaft.addRing(mmnhcTranslate(0, shaftH*0.5, 0), rShaftIn, rShaftOut, rShaftIn, rShaftOut, shaftH, 36, true, true)

	// Top ladder rungs anchored inside the -Z shaft wall
	rungW := math.Min(rShaftIn*0.72, 0.34)
	barR := math.Max(lidR*0.024, 0.009)
	zWall := -rShaftIn + 0.004
	mmnhcAddLadderRung(b.bolts, b.frame, shaftH-thick*1.15, zWall, rungW, barR*5.5, barR)
	mmnhcAddLadderRung(b.bolts, b.frame, shaftH-thick*2.45, zWall, rungW, barR*5.5, barR)

	// 2. Heavy cast-iron inner seating frame with stepped rabbet ledge
	rabbetH := thick * 0.62
	seatBaseY := shaftH - thick*0.45
	// Lower seating flange ring
	b.frame.addRing(mmnhcTranslate(0, seatBaseY+(thick*0.45)*0.5, 0), rShaftIn, rFrameOut, rShaftIn, rFrameOut, thick*0.45, 36, true, true)
	// Upper outer lip around the lid rabbet
	b.frame.addRing(mmnhcTranslate(0, shaftH+rabbetH*0.5, 0), lidR+0.005, rFrameOut, lidR+0.007, rFrameOut*0.99, rabbetH, 36, true, true)

	// 3. Bolted outer concrete/iron street curb collar ring
	collarH := thick * 1.35
	// The collar ends just under the top of the frame it holds.
	collarBotY := shaftH + rabbetH - collarH - 0.001
	if collarBotY < 0.02 {
		collarBotY = 0.02
	}
	b.collar.addRing(
		mmnhcTranslate(0, collarBotY+collarH*0.5, 0),
		rFrameOut*0.99, rCollarOut,
		rFrameOut*0.99, rCollarOut*0.96,
		collarH, 36, true, true,
	)
	// 8 radial anchor bolts recessed around the curb collar flange
	boltRingR := (rFrameOut + rCollarOut*0.96) * 0.5
	boltR := math.Max(lidR*0.032, 0.011)
	boltH := math.Max(thick*0.24, 0.014)
	collarTopY := collarBotY + collarH
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi*0.25 + math.Pi*0.125
		bx, bz := math.Cos(ang)*boltRingR, math.Sin(ang)*boltRingR
		yaw := rng.rangeF(0, math.Pi/3.0)
		mmnhcAddHexBolt(b.bolts, mmnhcTranslate(bx, collarTopY, bz), boltR, boltH, yaw)
	}

	// 4. Cast-iron concentric waffle-tread lid (transformed by -open)
	lidH := rabbetH * 0.94
	lidYaw := rng.rangeF(-0.18, 0.18)
	lidT := mmnhcTranslate(0, shaftH, 0).then(mmnhcRotY(lidYaw))
	if opts.Open > 0 {
		// Slide the heavy cast-iron lid onto the curb collar rim, with a subtle lift/tilt when partially ajar
		slideDist := opts.Open * (lidR * 1.25)
		liftY := rabbetH + 0.006
		tilt := 0.0
		if opts.Open < 0.35 {
			frac := opts.Open / 0.35
			liftY = rabbetH * (0.35 + 0.65*frac)
			tilt = math.Sin(frac*math.Pi) * 0.14
		}
		slideAng := 0.22 + rng.rangeF(-0.08, 0.08)
		lidT = mmnhcTranslate(math.Cos(slideAng)*slideDist, shaftH+liftY, math.Sin(slideAng)*slideDist).
			then(mmnhcRotY(lidYaw + opts.Open*0.42)).
			then(mmnhcRotZ(-tilt))
	}

	// Main circular cast-iron plate with slight top chamfer
	b.cover.addCylinder(lidT.then(mmnhcTranslate(0, lidH*0.5, 0)), lidR, lidR*0.985, lidH, 36, true, true)

	// Underside cruciform stiffening ribs (visible when ajar)
	ribH := lidH * 0.42
	ribW := math.Max(lidR*0.07, 0.022)
	b.frame.addBox(lidT.then(mmnhcTranslate(0, -ribH*0.5, 0)), rShaftIn*1.82, ribH, ribW)
	b.frame.addBox(lidT.then(mmnhcTranslate(0, -ribH*0.5, 0)), ribW, ribH, rShaftIn*1.82)
	b.frame.addRing(lidT.then(mmnhcTranslate(0, -ribH*0.5, 0)), rShaftIn*0.55, rShaftIn*0.64, rShaftIn*0.55, rShaftIn*0.64, ribH, 24, true, true)

	// Raised outer rim lip & concentric waffle rings on lid top
	lugH := math.Max(thick*0.14, 0.007)
	ringThick := math.Max(lidR*0.036, 0.012)
	ringRadii := []float64{lidR * 0.32, lidR * 0.60, lidR * 0.88}
	for _, rr := range ringRadii {
		b.cover.addRing(
			lidT.then(mmnhcTranslate(0, lidH+lugH*0.5, 0)),
			rr-ringThick*0.5, rr+ringThick*0.5,
			rr-ringThick*0.42, rr+ringThick*0.42,
			lugH, 36, false, true,
		)
	}

	// 12 radial waffle spokes connecting the concentric rings
	spokeW := ringThick * 0.85
	spokeStart := lidR * 0.32
	spokeEnd := lidR * 0.88
	spokeLen := spokeEnd - spokeStart
	spokeMid := (spokeStart + spokeEnd) * 0.5
	for i := 0; i < 12; i++ {
		ang := float64(i) * (2.0 * math.Pi / 12.0)
		spT := lidT.then(mmnhcRotY(ang)).then(mmnhcTranslate(spokeMid, lidH+lugH*0.5, 0))
		b.cover.addBox(spT, spokeLen, lugH, spokeW)
	}

	// Raised anti-slip diamond lugs in two concentric bands between waffle ribs
	lugSize := math.Max(lidR*0.068, 0.022)
	lugBands := []struct {
		r     float64
		count int
		off   float64
	}{
		{lidR * 0.46, 12, math.Pi / 12.0},
		{lidR * 0.74, 24, math.Pi / 24.0},
	}
	for _, band := range lugBands {
		for i := 0; i < band.count; i++ {
			ang := float64(i)*(2.0*math.Pi/float64(band.count)) + band.off
			// Skip positions overlapping the two opposing pry-bar pick slots near 0 and Pi
			if band.count == 24 && (math.Abs(math.Sin(ang)) < 0.16) {
				continue
			}
			wearScale := rng.rangeF(0.88, 1.08)
			lT := lidT.then(mmnhcRotY(ang)).then(mmnhcTranslate(band.r, lidH+lugH*0.5*wearScale, 0)).then(mmnhcRotY(math.Pi * 0.25))
			b.cover.addBox(lT, lugSize, lugH*wearScale, lugSize)
		}
	}

	// Central municipal medallion boss with raised burnished emblem ring
	b.accent.addCylinder(lidT.then(mmnhcTranslate(0, lidH+lugH*0.45, 0)), lidR*0.24, lidR*0.22, lugH*0.9, 24, false, true)
	b.cover.addRing(lidT.then(mmnhcTranslate(0, lidH+lugH*0.95, 0)), lidR*0.14, lidR*0.19, lidR*0.145, lidR*0.185, lugH*0.55, 24, false, true)
	b.accent.addBox(lidT.then(mmnhcTranslate(0, lidH+lugH*0.95, 0)), lidR*0.20, lugH*0.45, lidR*0.045)

	// Opposing pry-bar pick holes near the outer rim
	slotW := math.Max(lidR*0.07, 0.024)
	slotL := math.Max(lidR*0.14, 0.048)
	for _, sign := range []float64{-1.0, 1.0} {
		pT := lidT.then(mmnhcTranslate(sign*lidR*0.76, lidH, 0))
		mmnhcAddPrySlot(b.accent, b.shaft, pT, slotW, slotL, lugH*1.15)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Square Heavy-Duty Storm-Drain Grate with Hinged Frame
// -----------------------------------------------------------------------------

func mmnhcBuildGrate(b *mmnhcBuckets, opts mmnhcOptions, rng *mmnhcRNG) {
	w := opts.Width
	thick := opts.Thickness
	shaftH := math.Max(thick*3.6, 0.26)
	innerW := w * 0.78
	basinOutW := w * 0.94
	collarOutW := w * 1.24

	// 1. Recessed square catch-basin shaft & floor (grounded at y = 0)
	b.shaft.addBox(mmnhcTranslate(0, 0.01, 0), basinOutW, 0.02, basinOutW)
	b.shaft.addSquareFrame(mmnhcTranslate(0, shaftH*0.5, 0), basinOutW, innerW, shaftH)
	// Interior storm drain outlet pipe stub on the +Z basin wall
	pipeR := math.Min(innerW*0.18, shaftH*0.28)
	b.shaft.addCylinder(mmnhcTranslate(0, pipeR+0.02, innerW*0.5-0.02).then(mmnhcRotX(math.Pi*0.5)), pipeR, pipeR, 0.08, 16, true, true)

	// Top ladder rung on the interior -Z catch-basin wall
	rungW := math.Min(innerW*0.58, 0.34)
	barR := math.Max(w*0.014, 0.009)
	mmnhcAddLadderRung(b.bolts, b.frame, shaftH-thick*1.2, -innerW*0.5+0.004, rungW, barR*5.0, barR)

	// 2. Heavy cast-iron square seating frame with rabbet ledge
	rabbetH := thick * 0.65
	b.frame.addSquareFrame(mmnhcTranslate(0, shaftH-thick*0.22, 0), w, innerW, thick*0.44)
	b.frame.addSquareFrame(mmnhcTranslate(0, shaftH+rabbetH*0.5, 0), w, innerW+0.045, rabbetH)

	// 3. Bolted outer concrete/iron curb collar apron
	collarH := thick * 1.35
	// The collar ends just under the top of the frame it holds.
	collarBotY := shaftH + rabbetH - collarH - 0.001
	if collarBotY < 0.02 {
		collarBotY = 0.02
	}
	b.collar.addSquareFrame(mmnhcTranslate(0, collarBotY+collarH*0.5, 0), collarOutW, w*0.99, collarH)
	collarTopY := collarBotY + collarH

	// 8 perimeter hex anchor bolts (4 corners + 4 mid-edges)
	boltOff := (w + collarOutW) * 0.25
	boltR := math.Max(w*0.018, 0.011)
	boltH := math.Max(thick*0.24, 0.014)
	boltCoords := [][2]float64{
		{-boltOff, -boltOff}, {0, -boltOff}, {boltOff, -boltOff},
		{boltOff, 0}, {boltOff, boltOff}, {0, boltOff},
		{-boltOff, boltOff}, {-boltOff, 0},
	}
	for _, c := range boltCoords {
		mmnhcAddHexBolt(b.bolts, mmnhcTranslate(c[0], collarTopY, c[1]), boltR, boltH, rng.rangeF(0, math.Pi/3.0))
	}

	// Rear hinge knuckles & hinge pin along the -Z edge of the frame
	hingeZ := -(innerW*0.5 + 0.022)
	hingeY := shaftH + rabbetH*0.72
	knuckleR := math.Max(thick*0.32, 0.018)
	knuckleLen := w * 0.11
	for _, sx := range []float64{-w * 0.26, w * 0.26} {
		b.frame.addCylinder(mmnhcTranslate(sx, hingeY, hingeZ).then(mmnhcRotZ(math.Pi*0.5)), knuckleR, knuckleR, knuckleLen, 14, true, true)
		b.frame.addBox(mmnhcTranslate(sx, hingeY-knuckleR*0.65, hingeZ-knuckleR*0.45), knuckleLen, knuckleR*1.3, knuckleR*1.2)
	}
	// Continuous steel hinge pin
	b.bolts.addCylinder(mmnhcTranslate(0, hingeY, hingeZ).then(mmnhcRotZ(math.Pi*0.5)), knuckleR*0.48, knuckleR*0.48, w*0.74, 12, true, true)

	// Front (+Z) recessed locking latch pocket on the frame
	b.accent.addBox(mmnhcTranslate(0, shaftH+rabbetH*0.5, innerW*0.5+0.042), w*0.18, rabbetH*0.95, 0.04)

	// 4. Hinged heavy-duty storm-drain grate lid (pivots around -Z hinge axis when -open > 0)
	grateW := innerW + 0.036
	grateH := rabbetH * 0.90
	openAngle := opts.Open * (math.Pi * 0.58)
	// Pivot around (0, hingeY, hingeZ)
	pivotT := mmnhcTranslate(0, hingeY, hingeZ).then(mmnhcRotX(-openAngle)).then(mmnhcTranslate(0, shaftH-hingeY, -hingeZ))

	// Grate outer perimeter frame
	borderW := math.Max(grateW*0.075, 0.038)
	innerSlotSpan := grateW - borderW*2.0
	b.cover.addSquareFrame(pivotT.then(mmnhcTranslate(0, grateH*0.5, 0)), grateW, innerSlotSpan, grateH)

	// Matching lid hinge ears wrapping the hinge pin
	for _, sx := range []float64{-w * 0.13, w * 0.13} {
		b.cover.addCylinder(pivotT.then(mmnhcTranslate(sx, hingeY-shaftH, hingeZ)).then(mmnhcRotZ(math.Pi*0.5)), knuckleR*0.96, knuckleR*0.96, knuckleLen*0.9, 14, true, true)
	}

	// Parallel heavy-duty load-bearing drainage bars with true open slots between them
	numBars := 9
	barPitch := innerSlotSpan / float64(numBars+1)
	barW := barPitch * 0.44
	for i := 1; i <= numBars; i++ {
		bx := -innerSlotSpan*0.5 + float64(i)*barPitch
		b.cover.addBox(pivotT.then(mmnhcTranslate(bx, grateH*0.5, 0)), barW, grateH*0.96, innerSlotSpan)
	}

	// 3 transverse cross-tie stiffening ribs locking the grate bars together
	for _, tz := range []float64{-innerSlotSpan * 0.30, 0, innerSlotSpan * 0.30} {
		b.cover.addBox(pivotT.then(mmnhcTranslate(0, grateH*0.42, tz)), innerSlotSpan, grateH*0.72, barW*0.9)
	}

	// Raised anti-slip diamond lugs along the grate perimeter frame & alternating bars
	lugH := math.Max(thick*0.13, 0.006)
	lugS := math.Max(borderW*0.36, 0.014)
	perimOff := grateW*0.5 - borderW*0.5
	for i := -3; i <= 3; i++ {
		off := float64(i) * (grateW * 0.125)
		// Left & right border lugs
		b.cover.addBox(pivotT.then(mmnhcTranslate(-perimOff, grateH+lugH*0.5, off)).then(mmnhcRotY(math.Pi*0.25)), lugS, lugH, lugS)
		b.cover.addBox(pivotT.then(mmnhcTranslate(perimOff, grateH+lugH*0.5, off)).then(mmnhcRotY(math.Pi*0.25)), lugS, lugH, lugS)
		// Back border lugs
		b.cover.addBox(pivotT.then(mmnhcTranslate(off, grateH+lugH*0.5, -perimOff)).then(mmnhcRotY(math.Pi*0.25)), lugS, lugH, lugS)
	}
	// Anti-slip traction bumps on alternating load bars
	for i := 1; i <= numBars; i += 2 {
		bx := -innerSlotSpan*0.5 + float64(i)*barPitch
		for _, tz := range []float64{-innerSlotSpan * 0.30, 0, innerSlotSpan * 0.30} {
			b.accent.addBox(pivotT.then(mmnhcTranslate(bx, grateH+lugH*0.45, tz)).then(mmnhcRotY(math.Pi*0.25)), barW*0.65, lugH*0.9, barW*0.65)
		}
	}

	// Two pry-bar pick slots on the front (+Z) grate border + center latch tongue
	slotW := math.Max(borderW*0.55, 0.022)
	slotL := math.Max(borderW*0.85, 0.036)
	for _, sx := range []float64{-grateW * 0.24, grateW * 0.24} {
		mmnhcAddPrySlot(b.accent, b.shaft, pivotT.then(mmnhcTranslate(sx, grateH, perimOff)), slotW, slotL, lugH*1.1)
	}
	b.bolts.addBox(pivotT.then(mmnhcTranslate(0, grateH*0.65, grateW*0.5+0.008)), w*0.08, grateH*0.55, 0.024)
}

// -----------------------------------------------------------------------------
// Style 3: Sci-Fi Industrial Sub-Deck Maintenance Hatch with Bolted Rim & Steam Vents
// -----------------------------------------------------------------------------

func mmnhcBuildScifi(b *mmnhcBuckets, opts mmnhcOptions, rng *mmnhcRNG) {
	lidR := opts.Diameter * 0.5
	thick := opts.Thickness
	shaftH := math.Max(thick*3.5, 0.28)
	rShaftIn := lidR * 0.84
	rShaftOut := lidR * 0.96
	rFrameOut := lidR * 1.12
	rCollarOut := lidR * 1.32

	// 1. Ribbed cylindrical sub-deck access shaft & dark floor (grounded at y = 0)
	b.shaft.addCylinder(mmnhcTranslate(0, 0.01, 0), rShaftOut, rShaftOut, 0.02, 32, true, true)
	b.shaft.addRing(mmnhcTranslate(0, shaftH*0.5, 0), rShaftIn, rShaftOut, rShaftIn, rShaftOut, shaftH, 32, true, true)
	// Interior structural stiffener ring halfway down the shaft
	b.frame.addRing(mmnhcTranslate(0, shaftH*0.52, 0), rShaftIn-0.016, rShaftIn+0.002, rShaftIn-0.016, rShaftIn+0.002, 0.018, 24, true, true)

	// Two industrial ladder rungs with side rails inside the -Z shaft wall
	rungW := math.Min(rShaftIn*0.70, 0.36)
	barR := math.Max(lidR*0.022, 0.010)
	zWall := -rShaftIn + 0.006
	mmnhcAddLadderRung(b.bolts, b.frame, shaftH-thick*1.1, zWall, rungW, barR*5.2, barR)
	mmnhcAddLadderRung(b.bolts, b.frame, shaftH-thick*2.35, zWall, rungW, barR*5.2, barR)

	// 2. Bolted octagonal armored outer collar & inner seating ring
	rabbetH := thick * 0.65
	collarH := thick * 1.40
	// The collar ends just under the top of the frame it holds.
	collarBotY := shaftH + rabbetH - collarH - 0.001
	if collarBotY < 0.02 {
		collarBotY = 0.02
	}
	collarTopY := collarBotY + collarH

	// Octagonal beveled industrial deck collar (8 segments rotated by Pi/8)
	b.collar.addRing(
		mmnhcTranslate(0, collarBotY+collarH*0.5, 0).then(mmnhcRotY(math.Pi/8.0)),
		rFrameOut*0.97, rCollarOut,
		rFrameOut*0.97, rCollarOut*0.94,
		collarH, 8, true, true,
	)
	// Inner machined steel hatch coaming ring
	b.frame.addRing(mmnhcTranslate(0, shaftH-thick*0.2, 0), rShaftIn, rFrameOut, rShaftIn, rFrameOut, thick*0.40, 32, true, true)
	b.frame.addRing(mmnhcTranslate(0, shaftH+rabbetH*0.5, 0), lidR+0.006, rFrameOut, lidR+0.008, rFrameOut*0.985, rabbetH, 32, true, true)

	// 12 heavy hex bolts around the bolted rim collar
	boltRingR := (rFrameOut + rCollarOut*0.92) * 0.5
	boltR := math.Max(lidR*0.030, 0.012)
	boltH := math.Max(thick*0.24, 0.016)
	for i := 0; i < 12; i++ {
		ang := float64(i) * (2.0 * math.Pi / 12.0)
		bx, bz := math.Cos(ang)*boltRingR, math.Sin(ang)*boltRingR
		mmnhcAddHexBolt(b.bolts, mmnhcTranslate(bx, collarTopY, bz), boltR, boltH, rng.rangeF(0, math.Pi/3.0))
	}

	// 4 radial armored steam vents with stacked louver slats mounted on the outer collar
	ventR := rCollarOut * 0.90
	ventW := lidR * 0.34
	ventH := thick * 0.56
	ventD := lidR * 0.22
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		vT := mmnhcRotY(ang).then(mmnhcTranslate(0, collarTopY+ventH*0.45, ventR))
		// Armored exhaust shroud housing
		b.frame.addBox(vT, ventW, ventH, ventD)
		// Dark recessed exhaust cavity on the outer face
		b.shaft.addBox(vT.then(mmnhcTranslate(0, 0, ventD*0.44)), ventW*0.80, ventH*0.66, ventD*0.18)
		// 3 slanted steam louver slats
		for s := -1; s <= 1; s++ {
			slatY := float64(s) * (ventH * 0.20)
			b.bolts.addBox(vT.then(mmnhcTranslate(0, slatY, ventD*0.50)).then(mmnhcRotX(0.32)), ventW*0.82, ventH*0.11, ventD*0.18)
		}
	}

	// Hazard caution accent trim strips on +X and -X collar shoulders
	stripW := lidR * 0.075
	stripL := lidR * 0.54
	stripH := math.Max(thick*0.08, 0.005)
	for _, sign := range []float64{-1.0, 1.0} {
		b.accent.addBox(mmnhcTranslate(sign*(rFrameOut+stripW*0.8), collarTopY+stripH*0.5, 0), stripW, stripH, stripL)
	}

	// Glowing status indicator control pod on the +Z collar front
	podZ := rFrameOut + (rCollarOut-rFrameOut)*0.45
	b.frame.addBox(mmnhcTranslate(0, collarTopY+thick*0.18, podZ), lidR*0.28, thick*0.36, lidR*0.14)
	b.emissive.addBox(mmnhcTranslate(0, collarTopY+thick*0.37, podZ), lidR*0.20, thick*0.07, lidR*0.055)
	b.emissive.addBox(mmnhcTranslate(0, collarTopY+thick*0.20, podZ+lidR*0.072), lidR*0.18, thick*0.10, 0.008)

	// Heavy mechanical cantilever hinge housing on the -Z collar rim
	hingeZ := -(lidR + 0.035)
	hingeY := collarTopY + thick*0.28
	b.frame.addBox(mmnhcTranslate(-lidR*0.16, collarTopY+thick*0.24, hingeZ-0.025), lidR*0.10, thick*0.48, lidR*0.18)
	b.frame.addBox(mmnhcTranslate(lidR*0.16, collarTopY+thick*0.24, hingeZ-0.025), lidR*0.10, thick*0.48, lidR*0.18)
	b.bolts.addCylinder(mmnhcTranslate(0, hingeY, hingeZ).then(mmnhcRotZ(math.Pi*0.5)), thick*0.22, thick*0.22, lidR*0.46, 14, true, true)

	// 3. Sci-Fi Maintenance Hatch Lid (pivots open around -Z cantilever hinge when -open > 0)
	lidH := rabbetH * 0.94
	openAngle := opts.Open * 1.45
	lidT := mmnhcTranslate(0, hingeY, hingeZ).then(mmnhcRotX(-openAngle)).then(mmnhcTranslate(0, shaftH-hingeY, -hingeZ))

	// Cantilever hinge arms attached to lid
	for _, sx := range []float64{-lidR * 0.10, lidR * 0.10} {
		b.frame.addBox(lidT.then(mmnhcTranslate(sx, lidH+thick*0.14, -lidR*0.86)), lidR*0.07, thick*0.24, lidR*0.34)
	}

	// Main multi-tiered armored hatch plate
	b.cover.addCylinder(lidT.then(mmnhcTranslate(0, lidH*0.5, 0)), lidR, lidR*0.97, lidH, 32, true, true)
	b.cover.addCylinder(lidT.then(mmnhcTranslate(0, lidH+thick*0.11, 0)), lidR*0.82, lidR*0.78, thick*0.22, 16, false, true)

	// 6 radial structural stiffening ribs + perimeter locking dog lugs
	ribH := thick * 0.24
	ribW := math.Max(lidR*0.065, 0.024)
	for i := 0; i < 6; i++ {
		ang := float64(i) * (math.Pi / 3.0)
		rT := lidT.then(mmnhcRotY(ang))
		b.frame.addBox(rT.then(mmnhcTranslate(lidR*0.55, lidH+ribH*0.5, 0)), lidR*0.58, ribH, ribW)
		// Perimeter locking dog lug
		b.bolts.addBox(rT.then(mmnhcTranslate(lidR*0.94, lidH+ribH*0.35, 0)), lidR*0.11, ribH*0.72, ribW*1.15)
	}

	// Anti-slip diamond tread lugs in the 6 recessed hatch sectors
	lugH := math.Max(thick*0.09, 0.006)
	lugS := math.Max(lidR*0.065, 0.022)
	for i := 0; i < 6; i++ {
		ang := float64(i)*(math.Pi/3.0) + math.Pi/6.0
		for _, rr := range []float64{lidR * 0.48, lidR * 0.66} {
			lT := lidT.then(mmnhcRotY(ang)).then(mmnhcTranslate(rr, lidH+thick*0.22+lugH*0.5, 0)).then(mmnhcRotY(math.Pi * 0.25))
			b.cover.addBox(lT, lugS, lugH, lugS)
		}
	}

	// Central rotary handwheel / locking dog valve mechanism
	wheelY := lidH + thick*0.22
	hubH := thick * 0.52
	hubR := lidR * 0.11
	b.bolts.addCylinder(lidT.then(mmnhcTranslate(0, wheelY+hubH*0.5, 0)), hubR, hubR*0.86, hubH, 16, true, true)
	wheelTopY := wheelY + hubH*0.85
	wheelR := lidR * 0.34
	wheelTube := math.Max(lidR*0.042, 0.016)
	wheelYaw := rng.rangeF(0, math.Pi*0.5) + opts.Open*1.2
	wT := lidT.then(mmnhcTranslate(0, wheelTopY, 0)).then(mmnhcRotY(wheelYaw))
	b.accent.addRing(wT, wheelR-wheelTube, wheelR, wheelR-wheelTube, wheelR, wheelTube*0.95, 24, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		b.bolts.addBox(wT.then(mmnhcRotY(ang)).then(mmnhcTranslate(wheelR*0.48, 0, 0)), wheelR*0.92, wheelTube*0.72, wheelTube*0.72)
	}

	// 2 recessed manual-override pry-bar pick slots on opposing sides of the hatch rim
	slotW := math.Max(lidR*0.06, 0.022)
	slotL := math.Max(lidR*0.13, 0.048)
	for _, sign := range []float64{-1.0, 1.0} {
		mmnhcAddPrySlot(b.accent, b.shaft, lidT.then(mmnhcTranslate(sign*lidR*0.86, lidH, 0)), slotW, slotL, lugH*1.2)
	}
}

// -----------------------------------------------------------------------------
// Material palettes & scene assembly
// -----------------------------------------------------------------------------

type mmnhcPalette struct {
	coverCol   [3]float32
	coverR     float32
	coverM     float32
	frameCol   [3]float32
	frameR     float32
	frameM     float32
	collarCol  [3]float32
	collarR    float32
	collarM    float32
	boltsCol   [3]float32
	boltsR     float32
	boltsM     float32
	shaftCol   [3]float32
	accentCol  [3]float32
	accentR    float32
	accentM    float32
	emissiveC  [3]float32
	emissiveEm math3d.Vec3
}

func mmnhcBuildPalette(opts mmnhcOptions) mmnhcPalette {
	p := mmnhcPalette{
		coverCol:  [3]float32{0.18, 0.19, 0.20},
		coverR:    0.62,
		coverM:    0.82,
		frameCol:  [3]float32{0.14, 0.15, 0.16},
		frameR:    0.66,
		frameM:    0.80,
		collarCol: [3]float32{0.50, 0.50, 0.48},
		collarR:   0.88,
		collarM:   0.04,
		boltsCol:  [3]float32{0.56, 0.58, 0.60},
		boltsR:    0.34,
		boltsM:    0.90,
		shaftCol:  [3]float32{0.05, 0.055, 0.06},
		accentCol: [3]float32{0.28, 0.29, 0.30},
		accentR:   0.46,
		accentM:   0.86,
	}

	switch opts.Material {
	case mmnhcMatRusted:
		p.coverCol = [3]float32{0.34, 0.20, 0.13}
		p.coverR = 0.78
		p.coverM = 0.56
		p.frameCol = [3]float32{0.26, 0.16, 0.11}
		p.frameR = 0.80
		p.frameM = 0.52
		p.boltsCol = [3]float32{0.44, 0.28, 0.18}
		p.boltsR = 0.58
		p.boltsM = 0.70
	case mmnhcMatGalvanized:
		p.coverCol = [3]float32{0.56, 0.59, 0.61}
		p.coverR = 0.38
		p.coverM = 0.88
		p.frameCol = [3]float32{0.44, 0.47, 0.49}
		p.frameR = 0.44
		p.frameM = 0.86
		p.boltsCol = [3]float32{0.72, 0.74, 0.76}
		p.boltsR = 0.26
		p.boltsM = 0.94
	case mmnhcMatBronze:
		p.coverCol = [3]float32{0.46, 0.35, 0.20}
		p.coverR = 0.40
		p.coverM = 0.90
		p.frameCol = [3]float32{0.34, 0.26, 0.16}
		p.frameR = 0.46
		p.frameM = 0.86
		p.boltsCol = [3]float32{0.72, 0.58, 0.30}
		p.boltsR = 0.28
		p.boltsM = 0.94
	case mmnhcMatTitanium:
		p.coverCol = [3]float32{0.42, 0.45, 0.49}
		p.coverR = 0.32
		p.coverM = 0.92
		p.frameCol = [3]float32{0.26, 0.29, 0.33}
		p.frameR = 0.36
		p.frameM = 0.90
		p.boltsCol = [3]float32{0.74, 0.77, 0.80}
		p.boltsR = 0.24
		p.boltsM = 0.95
	}

	switch opts.Collar {
	case mmnhcCollarAsphalt:
		p.collarCol = [3]float32{0.16, 0.165, 0.175}
		p.collarR = 0.92
		p.collarM = 0.03
	case mmnhcCollarIron:
		p.collarCol = [3]float32{0.21, 0.22, 0.23}
		p.collarR = 0.58
		p.collarM = 0.82
	case mmnhcCollarSteel:
		p.collarCol = [3]float32{0.46, 0.49, 0.52}
		p.collarR = 0.38
		p.collarM = 0.90
	}

	if opts.Style == mmnhcStyleScifi {
		p.accentCol = [3]float32{0.86, 0.62, 0.10}
		p.accentR = 0.42
		p.accentM = 0.22
		if opts.Open > 0.05 {
			p.emissiveC = [3]float32{1.0, 0.52, 0.12}
			p.emissiveEm = math3d.Vec3{X: 2.20, Y: 0.92, Z: 0.18}
		} else {
			p.emissiveC = [3]float32{0.14, 0.88, 0.96}
			p.emissiveEm = math3d.Vec3{X: 0.22, Y: 1.65, Z: 1.95}
		}
	}

	return p
}

func mmnhcBuildScene(opts mmnhcOptions) (*scenemodel.Built, mmnhcReport, error) {
	opts = mmnhcResolveOptions(opts)
	b := mmnhcNewBuckets()
	rng := mmnhcNewRNG(opts.Seed)

	switch opts.Style {
	case mmnhcStyleSewer:
		mmnhcBuildSewer(b, opts, rng)
	case mmnhcStyleGrate:
		mmnhcBuildGrate(b, opts, rng)
	case mmnhcStyleScifi:
		mmnhcBuildScifi(b, opts, rng)
	default:
		return nil, mmnhcReport{}, fmt.Errorf("gen mesh manholecover: unknown style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shiftY
			}
		}
	}

	pal := mmnhcBuildPalette(opts)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mmnhcSpecMat struct {
		mesh *mmnhcSubmesh
		mat  scenemodel.Material
	}
	specs := []mmnhcSpecMat{
		{b.cover, makeMat("manhole_cover_metal", pal.coverCol, pal.coverR, pal.coverM, math3d.Vec3{})},
		{b.frame, makeMat("manhole_seating_frame", pal.frameCol, pal.frameR, pal.frameM, math3d.Vec3{})},
		{b.collar, makeMat("manhole_curb_collar", pal.collarCol, pal.collarR, pal.collarM, math3d.Vec3{})},
		{b.bolts, makeMat("manhole_hardware_bolts", pal.boltsCol, pal.boltsR, pal.boltsM, math3d.Vec3{})},
		{b.shaft, makeMat("manhole_shaft_interior", pal.shaftCol, 0.94, 0.08, math3d.Vec3{})},
		{b.accent, makeMat("manhole_trim_accent", pal.accentCol, pal.accentR, pal.accentM, math3d.Vec3{})},
		{b.emissive, makeMat("manhole_status_emissive", pal.emissiveC, 0.20, 0.05, pal.emissiveEm)},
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
	node := scene3d.NewNode("manhole_cover")
	if err := root.AddChild(node); err != nil {
		return nil, mmnhcReport{}, fmt.Errorf("gen mesh manholecover: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"manhole_cover": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "manhole_cover",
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

	rep := mmnhcReport{
		Style:       opts.Style,
		Diameter:    opts.Diameter,
		Width:       opts.Width,
		Thickness:   opts.Thickness,
		Open:        opts.Open,
		Material:    opts.Material,
		Collar:      opts.Collar,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mmnhcCleanVec3(bMin),
		BoundsMax:   mmnhcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmnhcWriteGLB(outPath string, opts mmnhcOptions) (mmnhcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmnhcReport{}, errors.New("gen mesh manholecover: output path is required")
	}
	built, rep, err := mmnhcBuildScene(opts)
	if err != nil {
		return mmnhcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmnhcReport{}, fmt.Errorf("gen mesh manholecover: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmnhcReport{}, fmt.Errorf("gen mesh manholecover: mkdir: %w", err)
	}
	if err := mmnhcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmnhcReport{}, fmt.Errorf("gen mesh manholecover: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mmnhcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmanholecover-*.tmp")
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

func mmnhcCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
