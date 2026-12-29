package meshwa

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
	mwrhbStylePallet     = "pallet"
	mwrhbStyleCantilever = "cantilever"
	mwrhbStyleMezzanine  = "mezzanine"

	mwrhbMatIndustrial = "industrial"
	mwrhbMatGalvanized = "galvanized"
	mwrhbMatWeathered  = "weathered"
	mwrhbMatLogistics  = "logistics"

	mwrhbDefaultStyle    = mwrhbStylePallet
	mwrhbDefaultMaterial = mwrhbMatIndustrial
	mwrhbDefaultLevels   = 3
	mwrhbDefaultFill     = 0.75
	mwrhbDefaultLit      = true
	mwrhbDefaultSeed     = int64(1)

	mwrhbMinWidth  = 1.2
	mwrhbMaxWidth  = 16.0
	mwrhbMinDepth  = 0.6
	mwrhbMaxDepth  = 12.0
	mwrhbMinHeight = 2.0
	mwrhbMaxHeight = 14.0
	mwrhbMinLevels = 2
	mwrhbMaxLevels = 5
)

var MeshwarehousebayCommand = &clikit.Command{
	Name:    "meshwarehousebay",
	Summary: "Generate modular industrial warehouse pallet-racking, cantilever rack, and steel mezzanine bay GLBs (pallet, cantilever, mezzanine)",
	Define:  mwrhbDefine,
}

type mwrhbOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Levels   int
	Fill     float64
	Lit      bool
	Seed     int64
}

type mwrhbReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Levels      int        `json:"levels"`
	Fill        float64    `json:"fill"`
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

type mwrhbResult struct {
	clikit.Result
	mwrhbReport
}

func mwrhbValidStyle(s string) bool {
	switch s {
	case mwrhbStylePallet, mwrhbStyleCantilever, mwrhbStyleMezzanine:
		return true
	default:
		return false
	}
}

func mwrhbValidMaterial(s string) bool {
	switch s {
	case mwrhbMatIndustrial, mwrhbMatGalvanized, mwrhbMatWeathered, mwrhbMatLogistics:
		return true
	default:
		return false
	}
}

func mwrhbDefaultDims(style string) (w, d, h float64) {
	switch style {
	case mwrhbStyleCantilever:
		return 3.6, 1.5, 4.2
	case mwrhbStyleMezzanine:
		return 4.8, 3.6, 4.4
	default:
		return 3.0, 1.2, 4.6
	}
}

func mwrhbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		levels   int
		fill     float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mwrhbDefaultStyle, "warehouse bay `style`: pallet, cantilever, or mezzanine")
	fs.StringVar(&material, "material", mwrhbDefaultMaterial, "material `preset`: industrial, galvanized, weathered, or logistics")
	fs.Float64Var(&width, "width", 0, "overall bay `width` in meters (0 uses style default; range 1.2..16.0)")
	fs.Float64Var(&depth, "depth", 0, "overall bay `depth` in meters (0 uses style default; range 0.6..12.0)")
	fs.Float64Var(&height, "height", 0, "overall bay `height` in meters (0 uses style default; range 2.0..14.0)")
	fs.IntVar(&levels, "levels", mwrhbDefaultLevels, "number of shelf or arm `levels` (2..5)")
	fs.Float64Var(&fill, "fill", mwrhbDefaultFill, "cargo `fill` fraction in [0.0, 1.0] (0 = empty rack, 1 = fully loaded)")
	fs.BoolVar(&lit, "lit", mwrhbDefaultLit, "enable overhead LED high-bay strip lighting and illuminated aisle signage")
	fs.Int64Var(&seed, "seed", mwrhbDefaultSeed, "deterministic PRNG `seed` for pallet, carton, and pipe bundle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh warehousebay takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh warehousebay needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mwrhbValidStyle(styleNorm) {
			return clikit.Usagef("-style must be pallet, cantilever, or mezzanine, got %q", style)
		}
		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mwrhbValidMaterial(matNorm) {
			return clikit.Usagef("-material must be industrial, galvanized, weathered, or logistics, got %q", material)
		}

		defW, defD, defH := mwrhbDefaultDims(styleNorm)
		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mwrhbMinWidth || width > mwrhbMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mwrhbMinWidth, mwrhbMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < mwrhbMinDepth || depth > mwrhbMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mwrhbMinDepth, mwrhbMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < mwrhbMinHeight || height > mwrhbMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mwrhbMinHeight, mwrhbMaxHeight, height)
		}
		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}

		if levels < mwrhbMinLevels || levels > mwrhbMaxLevels {
			return clikit.Usagef("-levels must be in [%d, %d], got %d", mwrhbMinLevels, mwrhbMaxLevels, levels)
		}
		if math.IsNaN(fill) || math.IsInf(fill, 0) || fill < 0.0 || fill > 1.0 {
			return clikit.Usagef("-fill must be finite and in [0.0, 1.0], got %v", fill)
		}

		opts := mwrhbOptions{
			Style:    styleNorm,
			Material: matNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Levels:   levels,
			Fill:     fill,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mwrhbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwrhbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshwarehousebay"},
			mwrhbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, levels=%d, fill=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Levels, rep.Fill, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mwrhbRNG struct {
	state uint64
}

func mwrhbNewRNG(seed int64) *mwrhbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwrhbRNG{state: s}
}

func (r *mwrhbRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mwrhbRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mwrhbRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *mwrhbRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

type mwrhbTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mwrhbIdentity() mwrhbTransform {
	return mwrhbTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mwrhbTranslate(x, y, z float64) mwrhbTransform {
	t := mwrhbIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mwrhbRotX(rad float64) mwrhbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwrhbTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mwrhbRotY(rad float64) mwrhbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwrhbTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mwrhbRotZ(rad float64) mwrhbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mwrhbTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mwrhbTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mwrhbTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mwrhbTransform) then(local mwrhbTransform) mwrhbTransform {
	return mwrhbTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mwrhbTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mwrhbTransform) normal(x, y, z float64) math3d.Vec3 {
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

type mwrhbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwrhbBuckets struct {
	upright   *mwrhbSubmesh
	beam      *mwrhbSubmesh
	deck      *mwrhbSubmesh
	safety    *mwrhbSubmesh
	wood      *mwrhbSubmesh
	cardboard *mwrhbSubmesh
	wrap      *mwrhbSubmesh
	pipe      *mwrhbSubmesh
	sign      *mwrhbSubmesh
	led       *mwrhbSubmesh
}

func mwrhbNewBuckets() *mwrhbBuckets {
	return &mwrhbBuckets{
		upright:   &mwrhbSubmesh{},
		beam:      &mwrhbSubmesh{},
		deck:      &mwrhbSubmesh{},
		safety:    &mwrhbSubmesh{},
		wood:      &mwrhbSubmesh{},
		cardboard: &mwrhbSubmesh{},
		wrap:      &mwrhbSubmesh{},
		pipe:      &mwrhbSubmesh{},
		sign:      &mwrhbSubmesh{},
		led:       &mwrhbSubmesh{},
	}
}

func (b *mwrhbBuckets) all() []*mwrhbSubmesh {
	return []*mwrhbSubmesh{
		b.upright, b.beam, b.deck, b.safety, b.wood,
		b.cardboard, b.wrap, b.pipe, b.sign, b.led,
	}
}

func (m *mwrhbSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mwrhbSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mwrhbSubmesh) addBox(t mwrhbTransform, sx, sy, sz float64) {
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

func (m *mwrhbSubmesh) addBoxCenter(cx, cy, cz, sx, sy, sz float64) {
	m.addBox(mwrhbTranslate(cx, cy, cz), sx, sy, sz)
}

func (m *mwrhbSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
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
	t := mwrhbTransform{pos: mid, right: right, up: up, fwd: fwd}
	m.addBox(t, w, h, length)
}

func (m *mwrhbSubmesh) addCylinder(t mwrhbTransform, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	if segs < 4 {
		segs = 4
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

// -----------------------------------------------------------------------------
// Shared warehouse components (footplates, column guards, pallets, cargo, LEDs)
// -----------------------------------------------------------------------------

func mwrhbAddFloorFootplate(b *mwrhbBuckets, cx, cz, plateW, plateD float64) {
	plateH := 0.018
	b.deck.addBoxCenter(cx, plateH*0.5, cz, plateW, plateH, plateD)
	// Four hex anchor bolts near the plate corners.
	offX := plateW*0.5 - 0.028
	offZ := plateD*0.5 - 0.028
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bt := mwrhbTranslate(cx+sx*offX, plateH+0.012, cz+sz*offZ)
			b.pipe.addCylinder(bt, 0.011, 0.011, 0.024, 6, true, true)
		}
	}
}

func mwrhbAddColumnProtector(b *mwrhbBuckets, cx, cz, postW, postD float64, facingZ float64) {
	guardH := 0.42
	wallT := 0.014
	clear := 0.022
	spanX := postW + 2*(clear+wallT)
	armZ := postD + clear + wallT

	// Base anchor flange resting on y = 0.
	baseH := 0.016
	b.safety.addBoxCenter(cx, baseH*0.5, cz+facingZ*0.02, spanX+0.06, baseH, armZ+0.06)

	// Front impact shield plate.
	frontZ := cz + facingZ*(postD*0.5+clear+wallT*0.5)
	b.safety.addBoxCenter(cx, baseH+guardH*0.5, frontZ, spanX, guardH, wallT)

	// Side wrap cheeks.
	sideCenterZ := cz + facingZ*(clear*0.5)
	for _, sx := range []float64{-1, 1} {
		b.safety.addBoxCenter(cx+sx*(spanX*0.5-wallT*0.5), baseH+guardH*0.5, sideCenterZ, wallT, guardH, armZ)
	}

	// Top reinforcement lip.
	b.safety.addBoxCenter(cx, baseH+guardH+0.01, frontZ, spanX+0.008, 0.02, wallT+0.016)
}

func mwrhbAddTeardropUpright(b *mwrhbBuckets, cx, cz, postW, postD, height float64) {
	mwrhbAddFloorFootplate(b, cx, cz, postW+0.09, postD+0.09)
	// Main upright C-channel column body.
	b.upright.addBoxCenter(cx, height*0.5+0.018, cz, postW, height-0.018, postD)

	// Embossed teardrop punch flange strips along the front/inner vertical edges.
	flangeW := postW * 0.24
	flangeD := 0.012
	slotStep := 0.22
	for y := 0.24; y < height-0.14; y += slotStep {
		b.deck.addBoxCenter(cx, y, cz+postD*0.5+flangeD*0.4, flangeW, 0.042, flangeD)
		b.deck.addBoxCenter(cx, y, cz-postD*0.5-flangeD*0.4, flangeW, 0.042, flangeD)
	}

	// Top plastic/steel end cap.
	b.safety.addBoxCenter(cx, height+0.008, cz, postW+0.01, 0.016, postD+0.01)
}

func mwrhbAddUprightFrame(b *mwrhbBuckets, x, depth, height, postW, postD float64) {
	halfD := depth*0.5 - postD*0.5
	zFront := halfD
	zBack := -halfD

	mwrhbAddTeardropUpright(b, x, zFront, postW, postD, height)
	mwrhbAddTeardropUpright(b, x, zBack, postW, postD, height)

	// Horizontal and diagonal K-bracing struts connecting front and rear posts.
	braceCount := int(math.Max(3, math.Round(height/0.85)))
	yBot := 0.26
	yTop := height - 0.16
	stepY := (yTop - yBot) / float64(braceCount)

	// Bottom and top horizontal struts.
	b.upright.addBeam([3]float64{x, yBot, zBack}, [3]float64{x, yBot, zFront}, 0.036, 0.036)
	b.upright.addBeam([3]float64{x, yTop, zBack}, [3]float64{x, yTop, zFront}, 0.036, 0.036)

	for i := 0; i < braceCount; i++ {
		y0 := yBot + float64(i)*stepY
		y1 := y0 + stepY
		if i%2 == 0 {
			b.upright.addBeam([3]float64{x, y0, zBack}, [3]float64{x, y1, zFront}, 0.032, 0.032)
		} else {
			b.upright.addBeam([3]float64{x, y0, zFront}, [3]float64{x, y1, zBack}, 0.032, 0.032)
		}
		if i > 0 {
			b.upright.addBeam([3]float64{x, y0, zBack}, [3]float64{x, y0, zFront}, 0.030, 0.030)
		}
	}

	// Safety yellow impact guard on the aisle-facing (+Z) front upright.
	mwrhbAddColumnProtector(b, x, zFront, postW, postD, 1.0)
}

func mwrhbAddWireMeshDeck(b *mwrhbBuckets, cx, topY, cz, spanW, spanD float64) {
	// Support U-channels spanning front-to-back.
	chanCount := int(math.Max(3, math.Round(spanW/0.75)))
	chanH := 0.032
	chanW := 0.042
	for i := 0; i < chanCount; i++ {
		t := 0.5
		if chanCount > 1 {
			t = float64(i) / float64(chanCount-1)
		}
		x := cx - spanW*0.44 + t*spanW*0.88
		b.deck.addBoxCenter(x, topY-chanH*0.5, cz, chanW, chanH, spanD-0.02)
	}

	// Longitudinal and transverse welded wire-mesh grid bars on top.
	wireT := 0.008
	wireY := topY + wireT*0.5
	longCount := int(math.Max(6, math.Min(18, math.Round(spanW/0.18))))
	for i := 0; i < longCount; i++ {
		t := float64(i) / float64(longCount-1)
		x := cx - spanW*0.48 + t*spanW*0.96
		b.deck.addBoxCenter(x, wireY, cz, wireT, wireT, spanD-0.04)
	}
	crossCount := int(math.Max(4, math.Min(10, math.Round(spanD/0.16))))
	for i := 0; i < crossCount; i++ {
		t := float64(i) / float64(crossCount-1)
		z := cz - spanD*0.46 + t*spanD*0.92
		b.deck.addBoxCenter(cx, wireY+wireT*0.6, z, spanW-0.04, wireT, wireT)
	}
}

func mwrhbAddWoodenPallet(b *mwrhbBuckets, cx, baseY, cz, pw, pd float64) float64 {
	botH := 0.022
	runnerH := 0.095
	topH := 0.022
	totalH := botH + runnerH + topH

	// 3 bottom deck boards.
	for _, fz := range []float64{-0.42, 0.0, 0.42} {
		b.wood.addBoxCenter(cx, baseY+botH*0.5, cz+fz*pd, pw, botH, pd*0.14)
	}
	// 3 longitudinal stringer runners.
	for _, fx := range []float64{-0.44, 0.0, 0.44} {
		b.wood.addBoxCenter(cx+fx*pw, baseY+botH+runnerH*0.5, cz, pw*0.08, runnerH, pd*0.98)
	}
	// 5 top deck slats.
	for i := 0; i < 5; i++ {
		fz := -0.42 + float64(i)*0.21
		b.wood.addBoxCenter(cx, baseY+botH+runnerH+topH*0.5, cz+fz*pd, pw, topH, pd*0.15)
	}
	return totalH
}

func mwrhbAddLoadedPallet(b *mwrhbBuckets, rng *mwrhbRNG, cx, baseY, cz, slotW, slotD, maxCargoH float64) {
	pw := math.Min(slotW*0.90, 1.20)
	pd := math.Min(slotD*0.92, 1.05)
	if pw < 0.45 || pd < 0.45 || maxCargoH < 0.35 {
		return
	}

	palletH := mwrhbAddWoodenPallet(b, cx, baseY, cz, pw, pd)
	cargoBaseY := baseY + palletH
	availH := math.Min(maxCargoH-palletH-0.06, 1.15)
	if availH < 0.22 {
		return
	}

	// Slight deterministic pallet yaw for natural warehouse look.
	yaw := rng.rangeF(-0.04, 0.04)
	pt := mwrhbTranslate(cx, cargoBaseY, cz).then(mwrhbRotY(yaw))

	variant := rng.intN(3)
	switch variant {
	case 0:
		// Shrink-wrapped multi-layer cardboard carton stack.
		layers := 2
		if availH < 0.55 {
			layers = 1
		}
		colsX, colsZ := 2, 2
		boxW := (pw * 0.90) / float64(colsX)
		boxD := (pd * 0.88) / float64(colsZ)
		layerH := (availH * rng.rangeF(0.76, 0.94)) / float64(layers)
		curY := 0.0
		for l := 0; l < layers; l++ {
			for ix := 0; ix < colsX; ix++ {
				for iz := 0; iz < colsZ; iz++ {
					bx := (float64(ix) - float64(colsX-1)*0.5) * (boxW + 0.012)
					bz := (float64(iz) - float64(colsZ-1)*0.5) * (boxD + 0.012)
					hJit := layerH * rng.rangeF(0.92, 1.0)
					bt := pt.then(mwrhbTranslate(bx, curY+hJit*0.5, bz))
					b.cardboard.addBox(bt, boxW-0.016, hJit, boxD-0.016)
				}
			}
			curY += layerH
		}
		// Translucent-style shrink-wrap collar bands around the carton stack.
		wrapW := pw * 0.94
		wrapD := pd * 0.92
		for _, frac := range []float64{0.28, 0.72} {
			wy := curY * frac
			bandH := math.Min(0.14, curY*0.26)
			// Four thin wrap strips hugging the perimeter.
			b.wrap.addBox(pt.then(mwrhbTranslate(0, wy, wrapD*0.5)), wrapW, bandH, 0.010)
			b.wrap.addBox(pt.then(mwrhbTranslate(0, wy, -wrapD*0.5)), wrapW, bandH, 0.010)
			b.wrap.addBox(pt.then(mwrhbTranslate(wrapW*0.5, wy, 0)), 0.010, bandH, wrapD)
			b.wrap.addBox(pt.then(mwrhbTranslate(-wrapW*0.5, wy, 0)), 0.010, bandH, wrapD)
		}

	case 1:
		// Single large bulk shipping crate with corner straps.
		cw := pw * rng.rangeF(0.84, 0.94)
		cd := pd * rng.rangeF(0.82, 0.92)
		ch := availH * rng.rangeF(0.68, 0.92)
		b.cardboard.addBox(pt.then(mwrhbTranslate(0, ch*0.5, 0)), cw, ch, cd)
		// Dual industrial strapping bands over the crate.
		for _, sx := range []float64{-0.28, 0.28} {
			b.wrap.addBox(pt.then(mwrhbTranslate(sx*cw, ch*0.5, 0)), 0.028, ch+0.012, cd+0.014)
		}
		// Shipping label plaque on the aisle face.
		b.sign.addBox(pt.then(mwrhbTranslate(cw*0.18, ch*0.68, cd*0.5+0.005)), cw*0.28, math.Min(0.16, ch*0.28), 0.008)

	default:
		// Mixed industrial plastic tote bins + top cardboard cartons.
		toteH := math.Min(0.32, availH*0.48)
		toteW := pw * 0.44
		toteD := pd * 0.86
		for _, sx := range []float64{-0.24, 0.24} {
			b.wrap.addBox(pt.then(mwrhbTranslate(sx*pw, toteH*0.5, 0)), toteW, toteH, toteD)
			// Tote lid rim.
			b.safety.addBox(pt.then(mwrhbTranslate(sx*pw, toteH+0.012, 0)), toteW+0.02, 0.024, toteD+0.02)
		}
		remH := availH - toteH - 0.04
		if remH >= 0.20 {
			ch := remH * rng.rangeF(0.65, 0.92)
			b.cardboard.addBox(pt.then(mwrhbTranslate(-pw*0.12, toteH+0.024+ch*0.5, 0)), pw*0.58, ch, pd*0.74)
		}
	}
}

func mwrhbAddOverheadLEDStrip(b *mwrhbBuckets, cx, y, z, length float64) {
	fixtureLen := math.Max(0.8, length)
	housingW := 0.14
	housingH := 0.055
	// Aluminum extrusion housing.
	b.deck.addBoxCenter(cx, y+housingH*0.5, z, fixtureLen, housingH, housingW)
	// End caps.
	for _, sx := range []float64{-1, 1} {
		b.upright.addBoxCenter(cx+sx*(fixtureLen*0.5+0.012), y+housingH*0.5, z, 0.024, housingH+0.01, housingW+0.01)
	}
	// Linear LED diffuser lens (emissive when -lit=true).
	b.led.addBoxCenter(cx, y-0.012, z, fixtureLen-0.06, 0.024, housingW*0.76)
}

func mwrhbAddAisleSignage(b *mwrhbBuckets, cx, cy, cz, signW, signH float64) {
	// Main backing placard.
	b.sign.addBoxCenter(cx, cy, cz, signW, signH, 0.016)
	// Top and bottom high-visibility yellow hazard trim strips.
	trimH := signH * 0.16
	b.safety.addBoxCenter(cx, cy+signH*0.5-trimH*0.5, cz+0.005, signW+0.008, trimH, 0.012)
	b.safety.addBoxCenter(cx, cy-signH*0.5+trimH*0.5, cz+0.005, signW+0.008, trimH, 0.012)
	// Center bay-ID illuminated indicator bar.
	b.led.addBoxCenter(cx, cy, cz+0.009, signW*0.64, signH*0.24, 0.008)
}

// -----------------------------------------------------------------------------
// Style 1: Selective Pallet Racking Bay
// -----------------------------------------------------------------------------

func mwrhbBuildPalletBay(b *mwrhbBuckets, opts mwrhbOptions, rng *mwrhbRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	postW := 0.09
	postD := 0.09
	leftX := -W*0.5 + postW*0.5
	rightX := W*0.5 - postW*0.5
	innerW := W - 2*postW

	// Left and right braced upright teardrop frames.
	mwrhbAddUprightFrame(b, leftX, D, H, postW, postD)
	mwrhbAddUprightFrame(b, rightX, D, H, postW, postD)

	// Shelf beam levels distributed between y = 1.25 (or scaled) and H - 0.65.
	beamH := 0.115
	beamD := 0.058
	halfD := D*0.5 - postD*0.5
	levelYs := make([]float64, opts.Levels)
	topBeamY := H - 0.58
	firstBeamY := math.Min(1.30, topBeamY/float64(opts.Levels))
	if opts.Levels == 1 {
		levelYs[0] = topBeamY
	} else {
		for i := 0; i < opts.Levels; i++ {
			t := float64(i) / float64(opts.Levels-1)
			levelYs[i] = firstBeamY + t*(topBeamY-firstBeamY)
		}
	}

	for _, y := range levelYs {
		// Front and rear orange horizontal stepped load beams.
		b.beam.addBoxCenter(0, y, halfD, innerW, beamH, beamD)
		b.beam.addBoxCenter(0, y, -halfD, innerW, beamH, beamD)

		// Riveted 3-pin end-connector brackets clamping each beam end to the uprights.
		for _, sx := range []float64{leftX + postW*0.5 + 0.015, rightX - postW*0.5 - 0.015} {
			for _, sz := range []float64{halfD, -halfD} {
				b.beam.addBoxCenter(sx, y, sz, 0.032, beamH+0.07, beamD+0.022)
			}
		}

		// Galvanized wire mesh decking sitting on the stepped beam ledge.
		mwrhbAddWireMeshDeck(b, 0, y+beamH*0.5-0.012, 0, innerW-0.04, D-postD-0.02)
	}

	// Determine pallet slots per tier.
	slotsPerTier := int(math.Max(1, math.Floor((innerW-0.08)/1.18)))
	if slotsPerTier > 6 {
		slotsPerTier = 6
	}
	slotW := (innerW - 0.12) / float64(slotsPerTier)

	// Collect all tiers: floor tier (y = 0) + every beam tier.
	type mwrhbTier struct {
		baseY     float64
		clearance float64
	}
	tiers := make([]mwrhbTier, 0, opts.Levels+1)
	tiers = append(tiers, mwrhbTier{baseY: 0.0, clearance: levelYs[0] - beamH*0.5})
	for i, y := range levelYs {
		var clear float64
		if i+1 < len(levelYs) {
			clear = (levelYs[i+1] - beamH*0.5) - (y + beamH*0.5)
		} else {
			clear = math.Max(0.85, H-y-0.15)
		}
		tiers = append(tiers, mwrhbTier{baseY: y + beamH*0.5 + 0.008, clearance: clear})
	}

	// Populate pallets deterministically based on -fill.
	for _, tier := range tiers {
		for s := 0; s < slotsPerTier; s++ {
			if opts.Fill <= 0 {
				continue
			}
			if opts.Fill < 1.0 && rng.float64() > opts.Fill {
				continue
			}
			sx := -innerW*0.5 + 0.06 + (float64(s)+0.5)*slotW
			mwrhbAddLoadedPallet(b, rng, sx, tier.baseY, 0, slotW, D-0.08, tier.clearance)
		}
	}

	// Overhead LED high-bay strip cantilevered out over the picking aisle (+Z).
	canopyZ := halfD + 0.28
	for _, x := range []float64{leftX, rightX} {
		b.upright.addBeam([3]float64{x, H - 0.06, halfD}, [3]float64{x, H - 0.06, canopyZ}, 0.042, 0.042)
		b.upright.addBeam([3]float64{x, H - 0.34, halfD}, [3]float64{x, H - 0.06, canopyZ - 0.04}, 0.028, 0.028)
	}
	mwrhbAddOverheadLEDStrip(b, 0, H-0.09, canopyZ, innerW*0.78)

	// Aisle bay signage on top front header and left front upright.
	mwrhbAddAisleSignage(b, 0, H-0.06, halfD+0.055, math.Min(0.85, innerW*0.36), 0.22)
	mwrhbAddAisleSignage(b, leftX, math.Min(1.75, H*0.42), halfD+postD*0.5+0.015, 0.24, 0.32)
}

// -----------------------------------------------------------------------------
// Style 2: Cantilever Lumber/Pipe Storage Rack Bay
// -----------------------------------------------------------------------------

func mwrhbAddPipeBundle(b *mwrhbBuckets, rng *mwrhbRNG, cx, baseY, cz, length, depth float64) {
	pipeR := rng.rangeF(0.036, 0.052)
	cols := int(math.Max(3, math.Min(6, math.Floor((depth*0.72)/(pipeR*2.1)))))
	rows := 2
	if rng.float64() < 0.45 {
		rows = 3
	}
	for r := 0; r < rows; r++ {
		rowCols := cols - r
		if rowCols < 1 {
			break
		}
		py := baseY + pipeR + float64(r)*(pipeR*1.76)
		for c := 0; c < rowCols; c++ {
			pz := cz + (float64(c)-float64(rowCols-1)*0.5)*(pipeR*2.04)
			pt := mwrhbTranslate(cx, py, pz).then(mwrhbRotZ(math.Pi * 0.5))
			b.pipe.addCylinder(pt, pipeR, pipeR, length, 10, true, true)
		}
	}
	// Strapping collars binding the pipe bundle.
	bundleH := pipeR*2 + float64(rows-1)*pipeR*1.76
	bundleD := float64(cols)*pipeR*2.04 + 0.02
	for _, fx := range []float64{-0.32, 0.32} {
		b.wrap.addBoxCenter(cx+fx*length, baseY+bundleH*0.5, cz, 0.032, bundleH+0.015, bundleD)
	}
}

func mwrhbAddLumberStack(b *mwrhbBuckets, rng *mwrhbRNG, cx, baseY, cz, length, depth float64) {
	plankH := 0.052
	plankD := 0.14
	cols := int(math.Max(2, math.Min(5, math.Floor((depth*0.78)/(plankD+0.01)))))
	rows := 3
	if rng.float64() < 0.5 {
		rows = 4
	}
	// Dunnage stickers under stack.
	for _, fx := range []float64{-0.36, 0.0, 0.36} {
		b.wood.addBoxCenter(cx+fx*length, baseY+0.014, cz, 0.045, 0.028, float64(cols)*plankD)
	}
	curY := baseY + 0.028
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			pz := cz + (float64(c)-float64(cols-1)*0.5)*(plankD+0.008)
			lenJit := length * rng.rangeF(0.95, 1.0)
			b.wood.addBoxCenter(cx, curY+plankH*0.5, pz, lenJit, plankH-0.004, plankD)
		}
		curY += plankH
	}
	// Binding straps around the lumber bundle.
	stackH := curY - baseY
	stackD := float64(cols)*(plankD+0.008) + 0.016
	for _, fx := range []float64{-0.30, 0.30} {
		b.wrap.addBoxCenter(cx+fx*length, baseY+stackH*0.5, cz, 0.028, stackH+0.012, stackD)
	}
}

func mwrhbBuildCantileverBay(b *mwrhbBuckets, opts mwrhbOptions, rng *mwrhbRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	colCount := int(math.Max(2, math.Min(4, math.Round(W/1.55))))
	colSpan := W * 0.78
	colXs := make([]float64, colCount)
	for i := 0; i < colCount; i++ {
		t := float64(i) / float64(colCount-1)
		colXs[i] = -colSpan*0.5 + t*colSpan
	}

	mastZ := -D*0.5 + 0.28
	armLen := D - 0.42
	armCenterZ := mastZ + 0.12 + armLen*0.5
	mastW := 0.14
	mastD := 0.22

	// Heavy I-beam vertical masts + base feet + floor anchor plates.
	for _, x := range colXs {
		// Floor anchor baseplate.
		mwrhbAddFloorFootplate(b, x, mastZ+armLen*0.35, mastW+0.14, D-0.06)

		// Wide-flange I-beam mast: web + front/rear flanges.
		b.upright.addBoxCenter(x, H*0.5+0.018, mastZ, 0.028, H-0.018, mastD-0.04)
		b.upright.addBoxCenter(x, H*0.5+0.018, mastZ+mastD*0.5-0.015, mastW, H-0.018, 0.03)
		b.upright.addBoxCenter(x, H*0.5+0.018, mastZ-mastD*0.5+0.015, mastW, H-0.018, 0.03)

		// Base structural foot extending forward (+Z) and short counterweight heel (-Z).
		baseH := 0.16
		b.upright.addBoxCenter(x, 0.018+baseH*0.5, mastZ+armLen*0.42, mastW*0.92, baseH, armLen+0.34)
		// Gusset rib reinforcing mast-to-base junction.
		b.upright.addBeam([3]float64{x, 0.16, mastZ + 0.36}, [3]float64{x, 0.56, mastZ + 0.08}, 0.035, 0.07)

		// Yellow safety impact bumper at front toe of base foot.
		toeZ := mastZ + armLen + 0.08
		mwrhbAddColumnProtector(b, x, toeZ, mastW, 0.12, 1.0)
	}

	// Rear X-bracing & horizontal spacer bars between adjacent masts.
	for i := 0; i < colCount-1; i++ {
		x0, x1 := colXs[i], colXs[i+1]
		for _, y := range []float64{0.35, H * 0.52, H - 0.18} {
			b.upright.addBeam([3]float64{x0, y, mastZ}, [3]float64{x1, y, mastZ}, 0.045, 0.045)
		}
		// Lower and upper X-braces.
		yMid := H * 0.52
		b.upright.addBeam([3]float64{x0, 0.35, mastZ - 0.04}, [3]float64{x1, yMid, mastZ - 0.04}, 0.028, 0.028)
		b.upright.addBeam([3]float64{x1, 0.35, mastZ - 0.04}, [3]float64{x0, yMid, mastZ - 0.04}, 0.028, 0.028)
		b.upright.addBeam([3]float64{x0, yMid, mastZ - 0.04}, [3]float64{x1, H - 0.18, mastZ - 0.04}, 0.028, 0.028)
		b.upright.addBeam([3]float64{x1, yMid, mastZ - 0.04}, [3]float64{x0, H - 0.18, mastZ - 0.04}, 0.028, 0.028)
	}

	// Adjustable orange cantilever arms on each level.
	topArmY := H - 0.65
	firstArmY := math.Min(1.05, topArmY/float64(opts.Levels))
	armYs := make([]float64, opts.Levels)
	for i := 0; i < opts.Levels; i++ {
		t := float64(i) / float64(opts.Levels-1)
		armYs[i] = firstArmY + t*(topArmY-firstArmY)
	}

	tiltRad := 0.035 // slight upward cant (~2 degrees)
	for _, y := range armYs {
		for _, x := range colXs {
			// Bolted saddle connector collar around mast.
			b.beam.addBoxCenter(x, y, mastZ+0.02, mastW+0.04, 0.24, mastD+0.04)
			// Cantilever arm beam projecting forward (+Z).
			at := mwrhbTranslate(x, y+0.02, armCenterZ).then(mwrhbRotX(-tiltRad))
			b.beam.addBox(at, 0.085, 0.11, armLen)
			// Upturned safety end-stop lip at arm tip.
			tipZ := mastZ + 0.12 + armLen
			tipY := y + 0.02 + math.Sin(tiltRad)*(armLen*0.5) + 0.085
			b.safety.addBoxCenter(x, tipY, tipZ-0.015, 0.095, 0.14, 0.032)
		}
	}

	// Load pipe bundles and lumber stacks across base feet and arm levels.
	bundleLen := W * 0.94
	// Base level cargo.
	if opts.Fill > 0 && (opts.Fill >= 1.0 || rng.float64() <= opts.Fill) {
		if rng.intN(2) == 0 {
			mwrhbAddPipeBundle(b, rng, 0, 0.178, armCenterZ, bundleLen, armLen*0.82)
		} else {
			mwrhbAddLumberStack(b, rng, 0, 0.178, armCenterZ, bundleLen, armLen*0.82)
		}
	}
	// Arm level cargo.
	for i, y := range armYs {
		if opts.Fill <= 0 {
			continue
		}
		if opts.Fill < 1.0 && rng.float64() > opts.Fill {
			continue
		}
		cargoY := y + 0.085
		if (i+rng.intN(2))%2 == 0 {
			mwrhbAddPipeBundle(b, rng, 0, cargoY, armCenterZ-0.04, bundleLen, armLen*0.76)
		} else {
			mwrhbAddLumberStack(b, rng, 0, cargoY, armCenterZ-0.04, bundleLen, armLen*0.76)
		}
	}

	// Overhead canopy brackets and linear LED high-bay strip.
	canopyZ := mastZ + armLen*0.72
	for _, x := range colXs {
		b.upright.addBeam([3]float64{x, H - 0.06, mastZ}, [3]float64{x, H - 0.06, canopyZ}, 0.048, 0.058)
		b.upright.addBeam([3]float64{x, H - 0.40, mastZ + 0.08}, [3]float64{x, H - 0.06, canopyZ - 0.10}, 0.032, 0.032)
	}
	mwrhbAddOverheadLEDStrip(b, 0, H-0.10, canopyZ, colSpan*0.88)

	// Aisle load-rating sign on the leftmost mast.
	mwrhbAddAisleSignage(b, colXs[0], math.Min(1.75, H*0.44), mastZ+mastD*0.5+0.02, 0.28, 0.34)
}

// -----------------------------------------------------------------------------
// Style 3: Steel Mezzanine Deck Storage Bay with Stairs & Safety Rail
// -----------------------------------------------------------------------------

func mwrhbAddSafetyRailingRun(b *mwrhbBuckets, p0, p1 [3]float64, railH float64) {
	dx, dz := p1[0]-p0[0], p1[2]-p0[2]
	span := math.Sqrt(dx*dx + dz*dz)
	if span < 0.15 {
		return
	}
	yBase := p0[1]
	// Top rail and mid rail.
	b.safety.addBeam([3]float64{p0[0], yBase + railH, p0[2]}, [3]float64{p1[0], yBase + railH, p1[2]}, 0.038, 0.038)
	b.safety.addBeam([3]float64{p0[0], yBase + railH*0.54, p0[2]}, [3]float64{p1[0], yBase + railH*0.54, p1[2]}, 0.032, 0.032)
	// Bottom steel toe-board / kick-plate.
	b.safety.addBeam([3]float64{p0[0], yBase + 0.065, p0[2]}, [3]float64{p1[0], yBase + 0.065, p1[2]}, 0.018, 0.12)

	// Vertical stanchion posts.
	postCount := int(math.Max(2, math.Ceil(span/1.15)+1))
	for i := 0; i < postCount; i++ {
		t := float64(i) / float64(postCount-1)
		px := p0[0] + dx*t
		pz := p0[2] + dz*t
		b.safety.addBoxCenter(px, yBase+railH*0.5, pz, 0.042, railH, 0.042)
	}
}

func mwrhbAddMezzanineStairs(b *mwrhbBuckets, xCenter, zBot, zTop, yTop, stairW float64) {
	// Dual inclined orange channel stringers from (zBot, 0) up to (zTop, yTop).
	for _, sx := range []float64{-1, 1} {
		px := xCenter + sx*(stairW*0.5)
		b.beam.addBeam([3]float64{px, 0.04, zBot}, [3]float64{px, yTop - 0.04, zTop}, 0.045, 0.18)
		// Handrail posts and inclined safety handrail.
		b.safety.addBoxCenter(px, 0.50, zBot, 0.038, 1.00, 0.038)
		b.safety.addBoxCenter(px, yTop+0.50, zTop, 0.038, 1.00, 0.038)
		midZ := (zBot + zTop) * 0.5
		midY := yTop * 0.5
		b.safety.addBoxCenter(px, midY+0.50, midZ, 0.038, 1.00, 0.038)
		b.safety.addBeam([3]float64{px, 1.00, zBot}, [3]float64{px, yTop + 1.00, zTop}, 0.036, 0.036)
		b.safety.addBeam([3]float64{px, 0.54, zBot}, [3]float64{px, yTop + 0.54, zTop}, 0.026, 0.026)
	}

	// Steel grating stair treads.
	steps := int(math.Max(7, math.Min(16, math.Round(yTop/0.21))))
	treadD := math.Abs(zTop-zBot)/float64(steps) + 0.03
	for i := 1; i <= steps; i++ {
		f := float64(i) / float64(steps+1)
		sy := yTop * f
		sz := zBot + (zTop-zBot)*f
		b.deck.addBoxCenter(xCenter, sy, sz, stairW-0.04, 0.034, treadD)
	}
}

func mwrhbBuildMezzanineBay(b *mwrhbBuckets, opts mwrhbOptions, rng *mwrhbRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	deckY := math.Max(2.15, math.Min(H-1.55, H*0.56))
	if deckY >= H-0.9 {
		deckY = H * 0.52
	}

	// Reserve right-side strip for integrated steel staircase if width allows.
	stairW := math.Min(0.95, W*0.24)
	deckW := W - stairW - 0.06
	deckCenterX := -stairW*0.5 - 0.03
	deckLeftX := deckCenterX - deckW*0.5
	deckRightX := deckCenterX + deckW*0.5
	halfD := D * 0.5

	// Heavy HSS structural support columns on bolted baseplates.
	colW := 0.14
	colXs := []float64{deckLeftX + 0.14, deckRightX - 0.14}
	if deckW >= 4.2 {
		colXs = []float64{deckLeftX + 0.14, deckCenterX, deckRightX - 0.14}
	}
	colZs := []float64{-halfD + 0.14, halfD - 0.14}

	girderH := 0.22
	deckThick := 0.07
	for _, cx := range colXs {
		for _, cz := range colZs {
			mwrhbAddFloorFootplate(b, cx, cz, colW+0.14, colW+0.14)
			b.upright.addBoxCenter(cx, (deckY-girderH)*0.5+0.018, cz, colW, deckY-girderH-0.018, colW)
			// Yellow column impact guard around each mezzanine column.
			faceZ := 1.0
			if cz < 0 {
				faceZ = -1.0
			}
			mwrhbAddColumnProtector(b, cx, cz, colW, colW, faceZ)
		}
	}

	// Main perimeter steel I-beam girders (blue steel) supporting the deck.
	girderY := deckY - deckThick - girderH*0.5
	for _, cz := range colZs {
		b.upright.addBoxCenter(deckCenterX, girderY, cz, deckW, girderH, 0.12)
	}
	for _, cx := range colXs {
		b.upright.addBoxCenter(cx, girderY, 0, 0.12, girderH, D-0.12)
	}

	// Diagonal knee braces at outer columns.
	for _, cx := range []float64{colXs[0], colXs[len(colXs)-1]} {
		dirX := 1.0
		if cx > deckCenterX {
			dirX = -1.0
		}
		for _, cz := range colZs {
			b.upright.addBeam([3]float64{cx, deckY - girderH - 0.55, cz}, [3]float64{cx + dirX*0.55, deckY - girderH, cz}, 0.05, 0.05)
		}
	}

	// Secondary orange C-purlin floor joists spanning across deck width.
	joistCount := int(math.Max(4, math.Round(D/0.65)))
	for i := 0; i < joistCount; i++ {
		t := float64(i) / float64(joistCount-1)
		jz := (-halfD + 0.26) + t*(D-0.52)
		b.beam.addBoxCenter(deckCenterX, girderY+0.02, jz, deckW-0.16, girderH*0.68, 0.055)
	}

	// Steel checkered/corrugated mezzanine floor deck + orange perimeter fascia.
	b.deck.addBoxCenter(deckCenterX, deckY-deckThick*0.5, 0, deckW, deckThick, D)
	b.beam.addBoxCenter(deckCenterX, deckY-deckThick*0.5, halfD+0.015, deckW+0.04, deckThick+0.08, 0.032)
	b.beam.addBoxCenter(deckCenterX, deckY-deckThick*0.5, -halfD-0.015, deckW+0.04, deckThick+0.08, 0.032)

	// Steel staircase along right side leading to rear-right upper landing.
	stairCenterX := deckRightX + 0.06 + stairW*0.5
	landingD := math.Min(0.95, D*0.30)
	landingZ := -halfD + landingD*0.5
	// Upper stair landing platform + rear support legs.
	b.deck.addBoxCenter(stairCenterX, deckY-deckThick*0.5, landingZ, stairW+0.08, deckThick, landingD)
	b.upright.addBoxCenter(stairCenterX+stairW*0.42, (deckY-deckThick)*0.5+0.018, -halfD+0.08, 0.08, deckY-deckThick-0.018, 0.08)
	b.upright.addBoxCenter(stairCenterX+stairW*0.42, (deckY-deckThick)*0.5+0.018, -halfD+landingD-0.06, 0.08, deckY-deckThick-0.018, 0.08)
	mwrhbAddFloorFootplate(b, stairCenterX+stairW*0.42, -halfD+0.08, 0.16, 0.16)
	mwrhbAddFloorFootplate(b, stairCenterX+stairW*0.42, -halfD+landingD-0.06, 0.16, 0.16)

	mwrhbAddMezzanineStairs(b, stairCenterX, halfD-0.12, -halfD+landingD, deckY, stairW)

	// Upper deck perimeter safety guardrails (1.08m tall) with front pallet drop gate.
	railH := 1.08
	// Rear rail (full width including stair landing).
	mwrhbAddSafetyRailingRun(b, [3]float64{deckLeftX + 0.04, deckY, -halfD + 0.04}, [3]float64{stairCenterX + stairW*0.46, deckY, -halfD + 0.04}, railH)
	// Left rail.
	mwrhbAddSafetyRailingRun(b, [3]float64{deckLeftX + 0.04, deckY, -halfD + 0.04}, [3]float64{deckLeftX + 0.04, deckY, halfD - 0.04}, railH)
	// Right rail along mezzanine edge (leaving opening at rear stair landing).
	mwrhbAddSafetyRailingRun(b, [3]float64{deckRightX - 0.04, deckY, -halfD + landingD + 0.04}, [3]float64{deckRightX - 0.04, deckY, halfD - 0.04}, railH)
	// Outer right rail on stair landing.
	mwrhbAddSafetyRailingRun(b, [3]float64{stairCenterX + stairW*0.46, deckY, -halfD + 0.04}, [3]float64{stairCenterX + stairW*0.46, deckY, -halfD + landingD}, railH)

	// Front rail split around a central pallet-loading drop gate.
	gateW := math.Min(1.35, deckW*0.38)
	gateL := deckCenterX - gateW*0.5
	gateR := deckCenterX + gateW*0.5
	mwrhbAddSafetyRailingRun(b, [3]float64{deckLeftX + 0.04, deckY, halfD - 0.04}, [3]float64{gateL, deckY, halfD - 0.04}, railH)
	mwrhbAddSafetyRailingRun(b, [3]float64{gateR, deckY, halfD - 0.04}, [3]float64{deckRightX - 0.04, deckY, halfD - 0.04}, railH)
	// Swing gate bar & overhead gate frame posts.
	b.beam.addBoxCenter(deckCenterX, deckY+railH*0.85, halfD-0.04, gateW-0.06, 0.055, 0.036)
	b.beam.addBoxCenter(deckCenterX, deckY+railH*0.42, halfD-0.04, gateW-0.06, 0.042, 0.032)

	// Under-mezzanine compact racking / floor pallet bays.
	underClear := deckY - girderH - 0.08
	underRackD := math.Min(1.05, D*0.36)
	underRackZ := -halfD + underRackD*0.5 + 0.22
	underSpan := deckW - 0.56
	if underSpan > 0.9 && underClear > 1.2 {
		// Rear under-deck shelf beams (min(levels, 2) tiers).
		subLevels := opts.Levels
		if subLevels > 2 {
			subLevels = 2
		}
		for _, sx := range []float64{deckLeftX + 0.26, deckRightX - 0.26} {
			b.upright.addBoxCenter(sx, underClear*0.5, underRackZ-underRackD*0.45, 0.06, underClear, 0.06)
			b.upright.addBoxCenter(sx, underClear*0.5, underRackZ+underRackD*0.45, 0.06, underClear, 0.06)
		}
		for lv := 0; lv < subLevels; lv++ {
			by := 0.85 + float64(lv)*((underClear-1.05)/math.Max(1, float64(subLevels)))
			if by < underClear-0.35 {
				b.beam.addBoxCenter(deckCenterX, by, underRackZ+underRackD*0.45, underSpan, 0.08, 0.045)
				b.beam.addBoxCenter(deckCenterX, by, underRackZ-underRackD*0.45, underSpan, 0.08, 0.045)
				mwrhbAddWireMeshDeck(b, deckCenterX, by+0.035, underRackZ, underSpan-0.04, underRackD-0.08)
				if opts.Fill > 0 && (opts.Fill >= 1.0 || rng.float64() <= opts.Fill) {
					mwrhbAddLoadedPallet(b, rng, deckCenterX-underSpan*0.24, by+0.045, underRackZ, underSpan*0.44, underRackD-0.08, underClear-by-0.08)
				}
				if opts.Fill > 0 && (opts.Fill >= 1.0 || rng.float64() <= opts.Fill) {
					mwrhbAddLoadedPallet(b, rng, deckCenterX+underSpan*0.24, by+0.045, underRackZ, underSpan*0.44, underRackD-0.08, underClear-by-0.08)
				}
			}
		}
		// Ground-level pallets under the mezzanine.
		for _, fx := range []float64{-0.26, 0.26} {
			if opts.Fill > 0 && (opts.Fill >= 1.0 || rng.float64() <= opts.Fill) {
				mwrhbAddLoadedPallet(b, rng, deckCenterX+fx*underSpan, 0.0, underRackZ+underRackD+0.35, underSpan*0.42, 0.95, underClear*0.68)
			}
		}
	}

	// Upper mezzanine deck storage: rear modular shelf rack (using opts.Levels) + staged pallets.
	upperHead := H - deckY
	upperRackH := math.Max(1.25, math.Min(upperHead-0.15, 2.2))
	upperRackD := math.Min(0.90, D*0.30)
	upperRackZ := -halfD + upperRackD*0.5 + 0.18
	upperSpan := deckW - 0.60
	if upperSpan > 0.9 {
		leftRX := deckCenterX - upperSpan*0.5
		rightRX := deckCenterX + upperSpan*0.5
		for _, rx := range []float64{leftRX, rightRX} {
			b.upright.addBoxCenter(rx, deckY+upperRackH*0.5, upperRackZ-upperRackD*0.45, 0.06, upperRackH, 0.06)
			b.upright.addBoxCenter(rx, deckY+upperRackH*0.5, upperRackZ+upperRackD*0.45, 0.06, upperRackH, 0.06)
		}
		for lv := 0; lv < opts.Levels; lv++ {
			t := float64(lv+1) / float64(opts.Levels+1)
			by := deckY + t*upperRackH
			b.beam.addBoxCenter(deckCenterX, by, upperRackZ+upperRackD*0.45, upperSpan, 0.075, 0.045)
			b.beam.addBoxCenter(deckCenterX, by, upperRackZ-upperRackD*0.45, upperSpan, 0.075, 0.045)
			mwrhbAddWireMeshDeck(b, deckCenterX, by+0.032, upperRackZ, upperSpan-0.04, upperRackD-0.08)
			// Place cartons/totes on upper shelves.
			slotN := 3
			sw := (upperSpan - 0.12) / float64(slotN)
			stepH := upperRackH / float64(opts.Levels+1)
			for s := 0; s < slotN; s++ {
				if opts.Fill <= 0 || (opts.Fill < 1.0 && rng.float64() > opts.Fill) {
					continue
				}
				sx := leftRX + 0.06 + (float64(s)+0.5)*sw
				ch := math.Max(0.16, stepH*rng.rangeF(0.45, 0.72))
				if rng.intN(3) == 0 {
					b.wrap.addBoxCenter(sx, by+0.04+ch*0.5, upperRackZ, sw*0.78, ch, upperRackD*0.72)
				} else {
					b.cardboard.addBoxCenter(sx, by+0.04+ch*0.5, upperRackZ, sw*0.80, ch, upperRackD*0.74)
				}
			}
		}
	}

	// Staged pallet near the upper drop gate.
	if opts.Fill > 0 && (opts.Fill >= 1.0 || rng.float64() <= opts.Fill) {
		mwrhbAddLoadedPallet(b, rng, deckCenterX, deckY, halfD-0.78, math.Min(1.25, deckW*0.36), math.Min(1.05, D*0.32), math.Max(0.7, upperHead*0.65))
	}

	// Under-deck soffit LED strip + upper overhead high-bay LED strip on mast posts.
	mwrhbAddOverheadLEDStrip(b, deckCenterX, deckY-girderH-0.04, 0.25, deckW*0.68)
	lightMastH := upperHead
	for _, rx := range []float64{deckLeftX + 0.14, deckRightX - 0.14} {
		b.upright.addBoxCenter(rx, deckY+lightMastH*0.5, halfD-0.14, 0.055, lightMastH, 0.055)
	}
	b.upright.addBeam([3]float64{deckLeftX + 0.14, H - 0.05, halfD - 0.14}, [3]float64{deckRightX - 0.14, H - 0.05, halfD - 0.14}, 0.048, 0.048)
	mwrhbAddOverheadLEDStrip(b, deckCenterX, H-0.09, halfD-0.14, deckW*0.72)

	// Load-capacity mezzanine signage mounted on front deck fascia.
	mwrhbAddAisleSignage(b, deckCenterX-deckW*0.28, deckY-deckThick*0.5, halfD+0.045, 0.72, 0.22)
}

// -----------------------------------------------------------------------------
// Materials & GLB assembly
// -----------------------------------------------------------------------------

func mwrhbMaterials(opts mwrhbOptions) []scenemodel.Material {
	var upright, beam, deck, safety, wood, cardboard, wrap, pipe, sign, led scenemodel.Material

	switch opts.Material {
	case mwrhbMatGalvanized:
		upright = scenemodel.Material{
			Name:      "warehouse_upright_steel",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.66, Z: 0.70, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.86,
		}
		beam = scenemodel.Material{
			Name:      "warehouse_load_beam",
			BaseColor: math3d.Vec4{X: 0.26, Y: 0.30, Z: 0.35, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.65,
		}
		safety = scenemodel.Material{
			Name:      "warehouse_safety_yellow",
			BaseColor: math3d.Vec4{X: 0.90, Y: 0.68, Z: 0.10, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.18,
		}
		wood = scenemodel.Material{
			Name:      "warehouse_pallet_wood",
			BaseColor: math3d.Vec4{X: 0.68, Y: 0.56, Z: 0.40, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.0,
		}
	case mwrhbMatWeathered:
		upright = scenemodel.Material{
			Name:      "warehouse_upright_steel",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.22, Z: 0.34, W: 1.0},
			Roughness: 0.62,
			Metallic:  0.48,
		}
		beam = scenemodel.Material{
			Name:      "warehouse_load_beam",
			BaseColor: math3d.Vec4{X: 0.66, Y: 0.26, Z: 0.08, W: 1.0},
			Roughness: 0.58,
			Metallic:  0.34,
		}
		safety = scenemodel.Material{
			Name:      "warehouse_safety_yellow",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.12, W: 1.0},
			Roughness: 0.56,
			Metallic:  0.14,
		}
		wood = scenemodel.Material{
			Name:      "warehouse_pallet_wood",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.31, Z: 0.20, W: 1.0},
			Roughness: 0.90,
			Metallic:  0.0,
		}
	case mwrhbMatLogistics:
		upright = scenemodel.Material{
			Name:      "warehouse_upright_steel",
			BaseColor: math3d.Vec4{X: 0.10, Y: 0.15, Z: 0.24, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.58,
		}
		beam = scenemodel.Material{
			Name:      "warehouse_load_beam",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.42, Z: 0.05, W: 1.0},
			Roughness: 0.32,
			Metallic:  0.22,
		}
		safety = scenemodel.Material{
			Name:      "warehouse_safety_yellow",
			BaseColor: math3d.Vec4{X: 0.98, Y: 0.80, Z: 0.06, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.12,
		}
		wood = scenemodel.Material{
			Name:      "warehouse_pallet_wood",
			BaseColor: math3d.Vec4{X: 0.64, Y: 0.48, Z: 0.30, W: 1.0},
			Roughness: 0.80,
			Metallic:  0.0,
		}
	default: // industrial (classic heavy blue upright + safety orange beam)
		upright = scenemodel.Material{
			Name:      "warehouse_upright_steel",
			BaseColor: math3d.Vec4{X: 0.09, Y: 0.24, Z: 0.48, W: 1.0},
			Roughness: 0.40,
			Metallic:  0.55,
		}
		beam = scenemodel.Material{
			Name:      "warehouse_load_beam",
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.34, Z: 0.06, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.28,
		}
		safety = scenemodel.Material{
			Name:      "warehouse_safety_yellow",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.76, Z: 0.08, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.16,
		}
		wood = scenemodel.Material{
			Name:      "warehouse_pallet_wood",
			BaseColor: math3d.Vec4{X: 0.58, Y: 0.43, Z: 0.26, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.0,
		}
	}

	deck = scenemodel.Material{
		Name:      "warehouse_wire_deck",
		BaseColor: math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.62, W: 1.0},
		Roughness: 0.44,
		Metallic:  0.84,
	}
	cardboard = scenemodel.Material{
		Name:      "warehouse_cardboard_box",
		BaseColor: math3d.Vec4{X: 0.62, Y: 0.46, Z: 0.28, W: 1.0},
		Roughness: 0.88,
		Metallic:  0.0,
	}
	wrap = scenemodel.Material{
		Name:      "warehouse_shrink_wrap",
		BaseColor: math3d.Vec4{X: 0.22, Y: 0.38, Z: 0.56, W: 1.0},
		Roughness: 0.24,
		Metallic:  0.06,
	}
	pipe = scenemodel.Material{
		Name:      "warehouse_steel_pipe",
		BaseColor: math3d.Vec4{X: 0.52, Y: 0.55, Z: 0.58, W: 1.0},
		Roughness: 0.32,
		Metallic:  0.90,
	}
	sign = scenemodel.Material{
		Name:      "warehouse_aisle_sign",
		BaseColor: math3d.Vec4{X: 0.92, Y: 0.92, Z: 0.90, W: 1.0},
		Roughness: 0.38,
		Metallic:  0.08,
	}
	if opts.Lit {
		led = scenemodel.Material{
			Name:      "warehouse_led_strip",
			BaseColor: math3d.Vec4{X: 0.96, Y: 0.98, Z: 1.0, W: 1.0},
			Emissive:  math3d.Vec3{X: 2.8, Y: 3.0, Z: 3.2},
			Roughness: 0.14,
			Metallic:  0.05,
		}
	} else {
		led = scenemodel.Material{
			Name:      "warehouse_led_strip",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.79, Z: 0.82, W: 1.0},
			Roughness: 0.30,
			Metallic:  0.08,
		}
	}

	return []scenemodel.Material{
		upright, beam, deck, safety, wood,
		cardboard, wrap, pipe, sign, led,
	}
}

func mwrhbCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func mwrhbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwrhbCleanFloat(v[0]), mwrhbCleanFloat(v[1]), mwrhbCleanFloat(v[2])}
}

func mwrhbBuildScene(opts mwrhbOptions) (*scenemodel.Built, mwrhbReport, error) {
	if !mwrhbValidStyle(opts.Style) {
		return nil, mwrhbReport{}, fmt.Errorf("gen mesh warehousebay: unknown style %q", opts.Style)
	}
	if !mwrhbValidMaterial(opts.Material) {
		return nil, mwrhbReport{}, fmt.Errorf("gen mesh warehousebay: unknown material %q", opts.Material)
	}

	b := mwrhbNewBuckets()
	rng := mwrhbNewRNG(opts.Seed)

	switch opts.Style {
	case mwrhbStyleCantilever:
		mwrhbBuildCantileverBay(b, opts, rng)
	case mwrhbStyleMezzanine:
		mwrhbBuildMezzanineBay(b, opts, rng)
	default:
		mwrhbBuildPalletBay(b, opts, rng)
	}

	subs := b.all()
	// Ground flush onto y = 0.
	minY := math.Inf(1)
	for _, sub := range subs {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-7 {
		shiftY := float32(-minY)
		for _, sub := range subs {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	mats := mwrhbMaterials(opts)
	parts := make([]scenemodel.Part, 0, len(subs))
	matNames := make([]string, 0, len(subs))
	hasEmissive := false

	for i, sub := range subs {
		if len(sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := mats[i]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("warehouse_bay")
	if err := root.AddChild(node); err != nil {
		return nil, mwrhbReport{}, fmt.Errorf("gen mesh warehousebay: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"warehouse_bay": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "warehouse_bay",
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

	rep := mwrhbReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       mwrhbCleanFloat(bMax[0] - bMin[0]),
		Depth:       mwrhbCleanFloat(bMax[2] - bMin[2]),
		Height:      mwrhbCleanFloat(bMax[1] - bMin[1]),
		Levels:      opts.Levels,
		Fill:        mwrhbCleanFloat(opts.Fill),
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mwrhbCleanVec3(bMin),
		BoundsMax:   mwrhbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mwrhbWriteGLB(outPath string, opts mwrhbOptions) (mwrhbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mwrhbReport{}, errors.New("gen mesh warehousebay: output path is required")
	}
	built, rep, err := mwrhbBuildScene(opts)
	if err != nil {
		return mwrhbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mwrhbReport{}, fmt.Errorf("gen mesh warehousebay: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mwrhbReport{}, fmt.Errorf("gen mesh warehousebay: mkdir: %w", err)
	}
	if err := mwrhbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mwrhbReport{}, fmt.Errorf("gen mesh warehousebay: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mwrhbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshwarehousebay-*.tmp")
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
