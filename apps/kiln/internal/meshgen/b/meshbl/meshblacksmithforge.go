package meshbl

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mblsfStyleMedieval = "medieval"
	mblsfStyleDwarven  = "dwarven"
	mblsfStyleField    = "field"

	mblsfMatStone    = "stone"
	mblsfMatBrick    = "brick"
	mblsfMatBasalt   = "basalt"
	mblsfMatCastIron = "castiron"

	mblsfDefaultStyle   = mblsfStyleMedieval
	mblsfDefaultWidth   = 2.20
	mblsfDefaultDepth   = 1.45
	mblsfDefaultHeight  = 3.10
	mblsfDefaultLit     = true
	mblsfDefaultBellows = true
	mblsfDefaultTools   = true
	mblsfDefaultSeed    = int64(1)

	mblsfMinWidth  = 0.90
	mblsfMaxWidth  = 6.00
	mblsfMinDepth  = 0.70
	mblsfMaxDepth  = 4.00
	mblsfMinHeight = 1.20
	mblsfMaxHeight = 7.00
)

var MeshblacksmithforgeCommand = &clikit.Command{
	Name:    "meshblacksmithforge",
	Summary: "Generate procedural medieval, dwarven, and portable field blacksmith hearth forge GLBs, stone and smelter hearths, and smithy forge stations",
	Define:  mblsfDefine,
}

type mblsfOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Lit      bool
	Bellows  bool
	Tools    bool
	Seed     int64
}

type mblsfReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Bellows     bool       `json:"bellows"`
	Tools       bool       `json:"tools"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mblsfResult struct {
	clikit.Result
	mblsfReport
}

func mblsfValidStyle(s string) bool {
	switch s {
	case mblsfStyleMedieval, mblsfStyleDwarven, mblsfStyleField:
		return true
	default:
		return false
	}
}

func mblsfValidMaterial(s string) bool {
	switch s {
	case "", mblsfMatStone, mblsfMatBrick, mblsfMatBasalt, mblsfMatCastIron:
		return true
	default:
		return false
	}
}

func mblsfResolveMaterial(style, mat string) string {
	if mat != "" {
		return mat
	}
	switch style {
	case mblsfStyleDwarven:
		return mblsfMatBasalt
	case mblsfStyleField:
		return mblsfMatCastIron
	default:
		return mblsfMatStone
	}
}

func mblsfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		lit      bool
		bellows  bool
		tools    bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mblsfDefaultStyle, "blacksmith forge `style`: medieval, dwarven, field, one of "+strings.Join(mfghtStyleNames, ", ")+", the stone-arched hearth, dwarven vaulted smelter and riveted coal-pan forge with a quench barrel, or one of "+strings.Join(msmtStyleNames, ", ")+", the stone-hooded village forge, campaign armorer's station and subterranean master smithy with anvil, grindstone and weapon rack; kiln gen mesh smith makes the workshop building")
	fs.StringVar(&material, "material", "", "material `preset`: stone, brick, basalt, or castiron (empty uses style default)")
	fs.Float64Var(&width, "width", mblsfDefaultWidth, "hearth body `width` in meters (0.9..6.0; 0.6..6.0 and default 1.8 with "+strings.Join(mfghtStyleNames, ", ")+"; > 0 and default 3.2 with "+strings.Join(msmtStyleNames, ", ")+")")
	fs.Float64Var(&depth, "depth", mblsfDefaultDepth, "hearth body `depth` in meters (0.7..4.0; 0.5..4.5 and default 1.2 with "+strings.Join(mfghtStyleNames, ", ")+"; > 0 and default 2.2 with "+strings.Join(msmtStyleNames, ", ")+")")
	fs.Float64Var(&height, "height", mblsfDefaultHeight, "total chimney or hood `height` in meters (1.2..7.0; 1.0..8.0 and default 2.8 with "+strings.Join(mfghtStyleNames, ", ")+"; > 0 and default 2.6 with "+strings.Join(msmtStyleNames, ", ")+")")
	fs.BoolVar(&lit, "lit", mblsfDefaultLit, "enable glowing hot charcoal embers and incandescent heating sword billet")
	fs.BoolVar(&bellows, "bellows", mblsfDefaultBellows, "include side double-chamber pleated leather bellows or hand-crank blower")
	fs.BoolVar(&tools, "tools", mblsfDefaultTools, "include hanging tongs and hammer tool rack plus wooden quench bucket")
	fs.Int64Var(&seed, "seed", mblsfDefaultSeed, "deterministic PRNG `seed` for coal bed, firewood, and stone variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh blacksmithforge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh blacksmithforge needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mfghtStyleValues[styleNorm]; ok {
			return mfghtRun(a, set, mfghtArgs{style: styleNorm, width: width, depth: depth, height: height, lit: lit, bellows: bellows, seed: seed, out: outPath, asJSON: asJSON})
		}
		if _, ok := msmtStyleValues[styleNorm]; ok {
			return msmtSmithyRun(a, set, msmtSmithyArgs{style: styleNorm, width: width, depth: depth, height: height, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		if !mblsfValidStyle(styleNorm) {
			return clikit.Usagef("-style must be medieval, dwarven, field, %s or %s, got %q", strings.Join(mfghtStyleNames, ", "), strings.Join(msmtStyleNames, ", "), style)
		}
		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mblsfValidMaterial(matNorm) {
			return clikit.Usagef("-material must be stone, brick, basalt, or castiron, got %q", material)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mblsfMinWidth || width > mblsfMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.2f, %.2f], got %v", mblsfMinWidth, mblsfMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mblsfMinDepth || depth > mblsfMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.2f, %.2f], got %v", mblsfMinDepth, mblsfMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mblsfMinHeight || height > mblsfMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.2f, %.2f], got %v", mblsfMinHeight, mblsfMaxHeight, height)
		}

		opts := mblsfOptions{
			Style:    styleNorm,
			Material: mblsfResolveMaterial(styleNorm, matNorm),
			Width:    width,
			Depth:    depth,
			Height:   height,
			Lit:      lit,
			Bellows:  bellows,
			Tools:    tools,
			Seed:     seed,
		}

		rep, err := mblsfWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblsfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshblacksmithforge"},
			mblsfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mblsfRNG struct {
	state uint64
}

func mblsfNewRNG(seed int64) *mblsfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mblsfRNG{state: s}
}

func (r *mblsfRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mblsfRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mblsfRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mblsfTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mblsfIdentity() mblsfTransform {
	return mblsfTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mblsfTranslate(x, y, z float64) mblsfTransform {
	t := mblsfIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mblsfRotX(rad float64) mblsfTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mblsfTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mblsfRotY(rad float64) mblsfTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mblsfTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mblsfRotZ(rad float64) mblsfTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mblsfTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mblsfTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mblsfTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mblsfTransform) then(local mblsfTransform) mblsfTransform {
	return mblsfTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mblsfTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mblsfTransform) normal(x, y, z float64) math3d.Vec3 {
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

type mblsfSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mblsfBuckets struct {
	masonry *mblsfSubmesh
	brick   *mblsfSubmesh
	iron    *mblsfSubmesh
	accent  *mblsfSubmesh
	wood    *mblsfSubmesh
	leather *mblsfSubmesh
	coal    *mblsfSubmesh
	ember   *mblsfSubmesh
	billet  *mblsfSubmesh
	water   *mblsfSubmesh
}

func mblsfNewBuckets() *mblsfBuckets {
	return &mblsfBuckets{
		masonry: &mblsfSubmesh{},
		brick:   &mblsfSubmesh{},
		iron:    &mblsfSubmesh{},
		accent:  &mblsfSubmesh{},
		wood:    &mblsfSubmesh{},
		leather: &mblsfSubmesh{},
		coal:    &mblsfSubmesh{},
		ember:   &mblsfSubmesh{},
		billet:  &mblsfSubmesh{},
		water:   &mblsfSubmesh{},
	}
}

func (b *mblsfBuckets) all() []*mblsfSubmesh {
	return []*mblsfSubmesh{
		b.masonry, b.brick, b.iron, b.accent, b.wood,
		b.leather, b.coal, b.ember, b.billet, b.water,
	}
}

func (m *mblsfSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func mblsfFaceNormal(p0, p1, p2 math3d.Vec3) math3d.Vec3 {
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

func (m *mblsfSubmesh) addQuad(p0, p1, p2, p3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mblsfSubmesh) addQuadAuto(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mblsfFaceNormal(p0, p1, p2)
	m.addQuad(p0, p1, p2, p3, n, u0, v0, u1, v1)
}

func (m *mblsfSubmesh) addTriAuto(p0, p1, p2 math3d.Vec3, u0, v0, u1, v1, u2, v2 float32) {
	n := mblsfFaceNormal(p0, p1, p2)
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mblsfSubmesh) addBox(t mblsfTransform, sx, sy, sz float64) {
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

// addFrustumBox builds a tapered rectangular frustum centered on X/Z with bottom at y=0 and top at y=h.
// topOffsetZ shifts the top rectangle along Z (useful for back-aligned chimney hoods).
func (m *mblsfSubmesh) addFrustumBox(t mblsfTransform, bx, bz, tx, tz, h, topOffsetZ float64) {
	if h <= 1e-6 {
		return
	}
	hbx, hbz := bx*0.5, bz*0.5
	htx, htz := tx*0.5, tz*0.5

	b0 := t.point(-hbx, 0, hbz)
	b1 := t.point(hbx, 0, hbz)
	b2 := t.point(hbx, 0, -hbz)
	b3 := t.point(-hbx, 0, -hbz)

	t0 := t.point(-htx, h, htz+topOffsetZ)
	t1 := t.point(htx, h, htz+topOffsetZ)
	t2 := t.point(htx, h, -htz+topOffsetZ)
	t3 := t.point(-htx, h, -htz+topOffsetZ)

	uB := float32(bx)
	uH := float32(h)
	uD := float32(bz)

	m.addQuadAuto(b0, b1, t1, t0, 0, 0, uB, uH) // +Z front
	m.addQuadAuto(b1, b2, t2, t1, 0, 0, uD, uH) // +X right
	m.addQuadAuto(b2, b3, t3, t2, 0, 0, uB, uH) // -Z back
	m.addQuadAuto(b3, b0, t0, t3, 0, 0, uD, uH) // -X left
	m.addQuadAuto(t0, t1, t2, t3, 0, 0, float32(tx), float32(tz))
	m.addQuadAuto(b3, b2, b1, b0, 0, 0, uB, uD)
}

// addCylinder builds a capped cylinder/cone frustum along local Y from y=0 to y=h.
func (m *mblsfSubmesh) addCylinder(t mblsfTransform, rBot, rTop, h float64, segs int) {
	if h <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	if segs < 5 {
		segs = 5
	}
	slope := (rBot - rTop) / h
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := t.point(rBot*c0, 0, rBot*s0)
		p1 := t.point(rBot*c1, 0, rBot*s1)
		p2 := t.point(rTop*c1, h, rTop*s1)
		p3 := t.point(rTop*c0, h, rTop*s0)

		n0 := t.normal(c0, slope, s0)
		n1 := t.normal(c1, slope, s1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		vH := float32(h)

		i0 := m.addVertex(p0, n0, u0, 0)
		i1 := m.addVertex(p1, n1, u1, 0)
		i2 := m.addVertex(p2, n1, u1, vH)
		i3 := m.addVertex(p3, n0, u0, vH)
		// Outward winding for (cos a, 0, sin a) in right-handed Y-up:
		// As a increases, tangent moves from +X toward +Z (clockwise seen from +Y),
		// so p0 -> p3 -> p2 -> p1 faces radially outward.
		m.indices = append(m.indices, i0, i3, i2, i0, i2, i1)

		if rTop > 1e-6 {
			ct := t.point(0, h, 0)
			nt := t.normal(0, 1, 0)
			ic := m.addVertex(ct, nt, 0.5, 0.5)
			it0 := m.addVertex(p3, nt, float32(0.5+0.5*c0), float32(0.5+0.5*s0))
			it1 := m.addVertex(p2, nt, float32(0.5+0.5*c1), float32(0.5+0.5*s1))
			m.indices = append(m.indices, ic, it1, it0)
		}
		if rBot > 1e-6 {
			cb := t.point(0, 0, 0)
			nb := t.normal(0, -1, 0)
			ic := m.addVertex(cb, nb, 0.5, 0.5)
			ib0 := m.addVertex(p0, nb, float32(0.5+0.5*c0), float32(0.5+0.5*s0))
			ib1 := m.addVertex(p1, nb, float32(0.5+0.5*c1), float32(0.5+0.5*s1))
			m.indices = append(m.indices, ic, ib0, ib1)
		}
	}
}

// addBeam creates a rectangular strut connecting p0 to p1 with cross-section w x h.
func (m *mblsfSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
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
	mid := [3]float64{
		(p0[0] + p1[0]) * 0.5,
		(p0[1] + p1[1]) * 0.5,
		(p0[2] + p1[2]) * 0.5,
	}
	t := mblsfTransform{pos: mid, right: right, up: up, fwd: fwd}
	m.addBox(t, w, h, length)
}

// addLump creates a faceted irregular rock/coal/ember chunk centered at t.
func (m *mblsfSubmesh) addLump(t mblsfTransform, rx, ry, rz float64, rng *mblsfRNG) {
	const rings = 3
	const segs = 6
	pts := make([][]math3d.Vec3, rings)
	for r := 0; r < rings; r++ {
		phi := math.Pi * float64(r+1) / float64(rings+1)
		sp, cp := math.Sin(phi), math.Cos(phi)
		pts[r] = make([]math3d.Vec3, segs)
		for s := 0; s < segs; s++ {
			th := 2.0 * math.Pi * float64(s) / float64(segs)
			jitter := rng.rangeF(0.76, 1.18)
			x := rx * sp * math.Cos(th) * jitter
			y := ry * cp * jitter
			z := rz * sp * math.Sin(th) * jitter
			pts[r][s] = t.point(x, y, z)
		}
	}
	top := t.point(0, ry*rng.rangeF(0.85, 1.12), 0)
	bot := t.point(0, -ry*rng.rangeF(0.85, 1.12), 0)

	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		m.addTriAuto(top, pts[0][sn], pts[0][s], 0.5, 1, 1, 0.7, 0, 0.7)
		m.addTriAuto(bot, pts[rings-1][s], pts[rings-1][sn], 0.5, 0, 0, 0.3, 1, 0.3)
		for r := 0; r < rings-1; r++ {
			m.addQuadAuto(pts[r][s], pts[r][sn], pts[r+1][sn], pts[r+1][s], 0, 0, 1, 1)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Forge Components
// -----------------------------------------------------------------------------

// mblsfAddCoalBed populates a mounded charcoal bed, glowing embers, and a heating sword billet.
func mblsfAddCoalBed(b *mblsfBuckets, cx, yDeck, cz, bedW, bedD, moundH float64, style string, rng *mblsfRNG) {
	// Base mound dome of dark coal.
	b.coal.addCylinder(mblsfTranslate(cx, yDeck, cz), math.Min(bedW, bedD)*0.48, math.Min(bedW, bedD)*0.22, moundH*0.55, 12)

	// Scattered dark charcoal lumps around the perimeter.
	nCoal := 26
	for i := 0; i < nCoal; i++ {
		ang := rng.rangeF(0, 2.0*math.Pi)
		radFrac := math.Sqrt(rng.rangeF(0.18, 0.95))
		lx := cx + math.Cos(ang)*bedW*0.44*radFrac
		lz := cz + math.Sin(ang)*bedD*0.42*radFrac
		ly := yDeck + moundH*(1.0-0.68*radFrac) + rng.rangeF(-0.015, 0.025)
		sz := rng.rangeF(0.032, 0.068)
		tr := mblsfTranslate(lx, ly, lz).then(mblsfRotY(rng.rangeF(0, 2*math.Pi))).then(mblsfRotX(rng.rangeF(-0.4, 0.4)))
		b.coal.addLump(tr, sz, sz*0.72, sz*0.88, rng)
	}

	// Glowing hot charcoal embers nestled in the hot core.
	nEmber := 18
	for i := 0; i < nEmber; i++ {
		ang := rng.rangeF(0, 2.0*math.Pi)
		radFrac := math.Sqrt(rng.rangeF(0.0, 0.56))
		lx := cx + math.Cos(ang)*bedW*0.30*radFrac
		lz := cz + math.Sin(ang)*bedD*0.28*radFrac
		ly := yDeck + moundH*(0.96-0.42*radFrac) + rng.rangeF(0.0, 0.03)
		sz := rng.rangeF(0.028, 0.056)
		tr := mblsfTranslate(lx, ly, lz).then(mblsfRotY(rng.rangeF(0, 2*math.Pi))).then(mblsfRotZ(rng.rangeF(-0.35, 0.35)))
		b.ember.addLump(tr, sz, sz*0.65, sz*0.82, rng)
	}

	// Heating sword billet resting diagonally in the coal bed with handle/tang protruding toward +Z/+X.
	billetLen := math.Max(0.46, math.Min(0.82, bedW*0.78))
	billetW := 0.055
	billetT := 0.014
	if style == mblsfStyleDwarven {
		billetW = 0.075
		billetT = 0.018
	} else if style == mblsfStyleField {
		billetLen *= 0.80
		billetW = 0.044
	}

	yaw := rng.rangeF(0.28, 0.52)
	pitch := -0.14
	bt := mblsfTranslate(cx+bedW*0.10, yDeck+moundH*0.86, cz+bedD*0.14).
		then(mblsfRotY(yaw)).
		then(mblsfRotX(pitch))

	// Incandescent blade section buried toward the ember center (-Z in billet local space).
	hotLen := billetLen * 0.62
	b.billet.addBox(bt.then(mblsfTranslate(0, 0, -hotLen*0.38)), billetW, billetT, hotLen)
	// Tapered glowing blade point.
	b.billet.addFrustumBox(
		bt.then(mblsfTranslate(0, 0, -hotLen*0.88)).then(mblsfRotX(-math.Pi*0.5)),
		billetW, billetT, billetW*0.14, billetT*0.45, billetLen*0.18, 0,
	)
	// Cooler forged iron tang and tongs collar extending out the front (+Z).
	tangLen := billetLen * 0.36
	b.iron.addBox(bt.then(mblsfTranslate(0, 0, hotLen*0.12+tangLen*0.5)), billetW*0.42, billetT*0.9, tangLen)
	b.iron.addBox(bt.then(mblsfTranslate(0, 0, hotLen*0.12+tangLen*0.08)), billetW*1.35, billetT*1.3, 0.025)
}

// mblsfAddFirewoodAndCoalCubby fills a recessed hearth cubby with split firewood logs and spare coal.
func mblsfAddFirewoodAndCoalCubby(b *mblsfBuckets, cx, yFloor, cz, cubbyW, cubbyH, cubbyD float64, rng *mblsfRNG) {
	// Left half of cubby: stacked split oak firewood logs.
	logLen := cubbyD * 0.78
	logR := math.Min(0.055, cubbyW*0.075)
	rows := 3
	for row := 0; row < rows; row++ {
		cols := 4 - row
		for col := 0; col < cols; col++ {
			lx := cx - cubbyW*0.24 + (float64(col)-float64(cols-1)*0.5)*(logR*2.05) + rng.rangeF(-0.008, 0.008)
			ly := yFloor + logR + float64(row)*logR*1.78
			if ly+logR > yFloor+cubbyH*0.82 {
				continue
			}
			lz := cz - logLen*0.5 + rng.rangeF(-0.02, 0.02)
			lt := mblsfTranslate(lx, ly, lz).then(mblsfRotX(math.Pi * 0.5)).then(mblsfRotY(rng.rangeF(-0.06, 0.06)))
			b.wood.addCylinder(lt, logR*rng.rangeF(0.88, 1.08), logR*rng.rangeF(0.84, 1.04), logLen, 7)
		}
	}

	// Right half of cubby: spare coal heap.
	heapX := cx + cubbyW*0.22
	heapR := math.Min(cubbyW*0.24, cubbyD*0.36)
	b.coal.addCylinder(mblsfTranslate(heapX, yFloor, cz), heapR, heapR*0.35, math.Min(cubbyH*0.38, 0.24), 10)
	for i := 0; i < 12; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		rf := math.Sqrt(rng.float64()) * heapR * 0.85
		lx := heapX + math.Cos(ang)*rf
		lz := cz + math.Sin(ang)*rf
		ly := yFloor + 0.05 + (1.0-rf/heapR)*0.14
		sz := rng.rangeF(0.03, 0.058)
		b.coal.addLump(mblsfTranslate(lx, ly, lz), sz, sz*0.75, sz*0.85, rng)
	}
}

// mblsfAddDoubleBellows builds a side double-chamber pleated leather & oak bellows on the -X side,
// complete with oak trestle frame, iron tuyere nozzle feeding into the hearth, and iron lever handle.
func mblsfAddDoubleBellows(b *mblsfBuckets, hearthLeftX, yDeck, cz, bellowsScale float64, dwarven bool) {
	bLen := 0.92 * bellowsScale
	bWide := 0.56 * bellowsScale
	tuyereLen := 0.34 * bellowsScale
	yMid := yDeck - 0.04*bellowsScale

	// Tuyere iron nozzle entering the hearth left wall at x = hearthLeftX.
	nozzleX := hearthLeftX - tuyereLen
	b.iron.addCylinder(
		mblsfTranslate(nozzleX, yMid, cz).then(mblsfRotZ(-math.Pi*0.5)),
		0.052*bellowsScale, 0.036*bellowsScale, tuyereLen+0.12*bellowsScale, 10,
	)
	// Flange collar bolted to hearth wall.
	b.iron.addBox(mblsfTranslate(hearthLeftX-0.02, yMid, cz), 0.04, 0.17*bellowsScale, 0.17*bellowsScale)

	// Center of bellows body extending toward -X from nozzleX.
	tailX := nozzleX - bLen
	midX := (nozzleX + tailX) * 0.5

	// Timber trestle frame supporting the middle partition board down to y = 0.
	legX0 := nozzleX - bLen*0.20
	legX1 := tailX + bLen*0.18
	legSpanZ := bWide * 0.56
	postT := 0.065 * bellowsScale
	for _, lx := range []float64{legX0, legX1} {
		for _, sz := range []float64{-legSpanZ, legSpanZ} {
			b.wood.addBox(mblsfTranslate(lx, yMid*0.5, cz+sz), postT, yMid, postT)
		}
		b.wood.addBox(mblsfTranslate(lx, yMid*0.26, cz), postT*0.85, postT*0.85, legSpanZ*2.0)
		b.wood.addBox(mblsfTranslate(lx, yMid-postT*0.5, cz), postT*0.95, postT, legSpanZ*2.1)
	}
	b.wood.addBox(mblsfTranslate(midX, yMid*0.26, cz-legSpanZ), bLen*0.72, postT*0.8, postT*0.8)
	b.wood.addBox(mblsfTranslate(midX, yMid*0.26, cz+legSpanZ), bLen*0.72, postT*0.8, postT*0.8)

	// Three oak teardrop/tapered boards: middle fixed, top hinged upward, bottom hinged downward.
	boardT := 0.032 * bellowsScale
	addBoard := func(yBase, tiltZ float64, withStuds bool) {
		bt := mblsfTranslate(nozzleX, yBase, cz).then(mblsfRotZ(tiltZ))
		// Main tapered paddle built from frustum rotated so its height runs along -X.
		ft := bt.then(mblsfRotZ(math.Pi * 0.5))
		b.wood.addFrustumBox(ft, boardT, bWide*0.24, boardT, bWide, bLen*0.82, 0)
		// Rounded rear tail cap.
		b.wood.addCylinder(bt.then(mblsfTranslate(-bLen*0.82, -boardT*0.5, 0)), bWide*0.48, bWide*0.48, boardT, 12)
		if withStuds {
			for i := 0; i < 6; i++ {
				frac := 0.16 + 0.13*float64(i)
				sx := -bLen * frac
				sz := bWide * (0.12 + 0.36*frac)
				b.accent.addBox(bt.then(mblsfTranslate(sx, boardT*0.58, sz)), 0.018*bellowsScale, 0.012*bellowsScale, 0.018*bellowsScale)
				b.accent.addBox(bt.then(mblsfTranslate(sx, boardT*0.58, -sz)), 0.018*bellowsScale, 0.012*bellowsScale, 0.018*bellowsScale)
			}
		}
	}

	addBoard(yMid, 0, false)         // middle fixed partition
	addBoard(yMid+0.02, -0.22, true) // upper pressure chamber lid (tilted up at -X tail)
	addBoard(yMid-0.02, 0.24, false) // lower intake chamber paddle (tilted down at -X tail)

	// Double-chamber pleated leather accordion folds (upper + lower chambers).
	pleats := 4
	for chamber := -1; chamber <= 1; chamber += 2 {
		for p := 0; p < pleats; p++ {
			f0 := float64(p) / float64(pleats)
			f1 := float64(p+1) / float64(pleats)
			fMid := (f0 + f1) * 0.5
			tilt := float64(chamber) * 0.21 * fMid
			yOff := float64(chamber) * (0.018 + 0.17*bellowsScale*fMid)
			inInset := 0.90
			if p%2 == 1 {
				inInset = 0.78
			}
			pt := mblsfTranslate(nozzleX, yMid+yOff, cz).then(mblsfRotZ(-tilt)).then(mblsfRotZ(math.Pi * 0.5))
			pleatH := 0.044 * bellowsScale
			b.leather.addFrustumBox(pt, pleatH, bWide*0.22*inInset, pleatH, bWide*0.92*inInset, bLen*0.80, 0)
		}
	}

	// Counterweight stone/bronze block on top board tail.
	wt := mblsfTranslate(tailX+0.14*bellowsScale, yMid+0.22*bellowsScale, cz).then(mblsfRotZ(-0.22))
	if dwarven {
		b.accent.addBox(wt, 0.18*bellowsScale, 0.09*bellowsScale, 0.24*bellowsScale)
	} else {
		b.masonry.addBox(wt, 0.16*bellowsScale, 0.08*bellowsScale, 0.20*bellowsScale)
	}

	// Overhead fulcrum post + iron pump lever handle with oak grip and link rod to lower paddle.
	fulcX := midX
	fulcZ := cz + legSpanZ
	fulcY := yMid + 0.56*bellowsScale
	b.wood.addBox(mblsfTranslate(fulcX, (yMid+fulcY)*0.5, fulcZ), postT*0.9, fulcY-yMid, postT*0.9)
	b.iron.addBox(mblsfTranslate(fulcX, fulcY, fulcZ), 0.07*bellowsScale, 0.07*bellowsScale, 0.09*bellowsScale)

	// Lever arm extending from rear link point to front operator handle (+Z).
	pBack := [3]float64{tailX + 0.12*bellowsScale, fulcY + 0.08*bellowsScale, fulcZ}
	pFront := [3]float64{hearthLeftX - 0.06*bellowsScale, fulcY - 0.12*bellowsScale, fulcZ + 0.34*bellowsScale}
	b.iron.addBeam(pBack, pFront, 0.032*bellowsScale, 0.032*bellowsScale)
	// Turned oak lever grip at front end.
	b.wood.addBeam(
		[3]float64{pFront[0] - 0.04, pFront[1] + 0.01, pFront[2] - 0.08},
		[3]float64{pFront[0] + 0.05, pFront[1] - 0.02, pFront[2] + 0.16},
		0.044*bellowsScale, 0.044*bellowsScale,
	)
	// Vertical iron pull rod connecting rear of lever to lower bellows paddle.
	b.iron.addBeam(
		pBack,
		[3]float64{tailX + 0.12*bellowsScale, yMid - 0.20*bellowsScale, cz + bWide*0.18},
		0.018*bellowsScale, 0.018*bellowsScale,
	)
}

// mblsfAddToolRackAndBucket builds a hanging tongs/hammer/poker tool rack and a coopered wooden quench bucket.
func mblsfAddToolRackAndBucket(b *mblsfBuckets, rackX, yDeck, cz, depth float64, dwarven bool) {
	// Horizontal wrought-iron tool rack bar mounted on the +X side of the hearth.
	rackLen := math.Min(depth*0.72, 0.96)
	barY := yDeck - 0.08
	barX := rackX + 0.065

	b.iron.addBox(mblsfTranslate(barX, barY, cz), 0.024, 0.032, rackLen)
	// Two wall stand-off brackets.
	for _, sz := range []float64{-rackLen * 0.42, rackLen * 0.42} {
		b.iron.addBox(mblsfTranslate(rackX+0.035, barY, cz+sz), 0.07, 0.032, 0.026)
	}

	// Tool 1: Blacksmith tongs hanging at z = cz - rackLen*0.26.
	tZ := cz - rackLen*0.26
	tX := barX + 0.022
	b.iron.addBeam([3]float64{tX, barY + 0.08, tZ - 0.018}, [3]float64{tX, barY - 0.34, tZ + 0.032}, 0.014, 0.014)
	b.iron.addBeam([3]float64{tX, barY + 0.08, tZ + 0.018}, [3]float64{tX, barY - 0.34, tZ - 0.032}, 0.014, 0.014)
	b.accent.addCylinder(mblsfTranslate(tX-0.01, barY-0.02, tZ).then(mblsfRotZ(-math.Pi*0.5)), 0.014, 0.014, 0.028, 8)

	// Tool 2: Cross-peen / war hammer hanging at z = cz.
	hZ := cz
	hX := barX + 0.024
	headW := 0.13
	if dwarven {
		headW = 0.17
	}
	b.iron.addBox(mblsfTranslate(hX, barY+0.02, hZ), 0.048, 0.052, headW)
	if dwarven {
		b.accent.addBox(mblsfTranslate(hX, barY+0.02, hZ), 0.052, 0.022, headW*0.45)
	}
	b.wood.addCylinder(mblsfTranslate(hX, barY-0.36, hZ), 0.016, 0.019, 0.38, 8)

	// Tool 3: Fire poker / coal rake hanging at z = cz + rackLen*0.28.
	pZ := cz + rackLen*0.28
	pX := barX + 0.022
	b.iron.addCylinder(mblsfTranslate(pX, barY-0.42, pZ), 0.010, 0.010, 0.48, 8)
	b.iron.addBox(mblsfTranslate(pX, barY-0.42, pZ+0.038), 0.014, 0.014, 0.085)
	b.wood.addCylinder(mblsfTranslate(pX, barY+0.02, pZ), 0.018, 0.018, 0.12, 8)

	// Wooden quench bucket sitting on the floor beside the +X side of the hearth.
	bkX := rackX + 0.34
	bkZ := cz + depth*0.18
	bkH := 0.44
	bkRBot := 0.17
	bkRTop := 0.21
	staves := 14
	for i := 0; i < staves; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(staves)
		rMid := (bkRBot + bkRTop) * 0.5
		sx := bkX + math.Cos(ang)*rMid
		sz := bkZ + math.Sin(ang)*rMid
		st := mblsfTranslate(sx, bkH*0.5, sz).then(mblsfRotY(-ang)).then(mblsfRotZ(0.088))
		b.wood.addBox(st, 0.022, bkH, 2.0*math.Pi*rMid/float64(staves)*0.96)
	}
	// Bucket bottom disk.
	b.wood.addCylinder(mblsfTranslate(bkX, 0.0, bkZ), bkRBot*0.95, bkRBot*0.95, 0.03, 14)

	// Two iron (or bronze for dwarven) barrel hoops around the bucket.
	hoopBucket := b.iron
	if dwarven {
		hoopBucket = b.accent
	}
	for _, frac := range []float64{0.24, 0.78} {
		rH := bkRBot + (bkRTop-bkRBot)*frac + 0.012
		hoopBucket.addCylinder(mblsfTranslate(bkX, bkH*frac, bkZ), rH, rH+0.002, 0.028, 16)
	}

	// Quench water surface near top of bucket.
	b.water.addCylinder(mblsfTranslate(bkX, bkH*0.80, bkZ), bkRTop*0.87, bkRTop*0.87, 0.012, 16)
}

// -----------------------------------------------------------------------------
// Style 1: Medieval Stone & Brick Chimney Forge
// -----------------------------------------------------------------------------

func mblsfBuildMedieval(b *mblsfBuckets, opts mblsfOptions, rng *mblsfRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	deckH := math.Min(H*0.34, math.Max(0.76, 0.88))
	plinthH := 0.10

	// Stepped stone foundation plinth.
	b.masonry.addBox(mblsfTranslate(0, plinthH*0.5, 0), W+0.12, plinthH, D+0.12)

	// Hearth base walls forming a recessed front arched firewood/coal cubby.
	cubbyW := W * 0.56
	cubbyH := (deckH - plinthH) * 0.72
	cubbyD := D * 0.62
	pillarW := (W - cubbyW) * 0.5
	backWallT := D - cubbyD
	hearthBodyH := deckH - plinthH

	// Left and right stone piers flanking the cubby.
	b.masonry.addBox(mblsfTranslate(-(cubbyW*0.5+pillarW*0.5), plinthH+hearthBodyH*0.5, 0), pillarW, hearthBodyH, D)
	b.masonry.addBox(mblsfTranslate(cubbyW*0.5+pillarW*0.5, plinthH+hearthBodyH*0.5, 0), pillarW, hearthBodyH, D)
	// Rear hearth base backing wall behind the cubby.
	b.masonry.addBox(mblsfTranslate(0, plinthH+hearthBodyH*0.5, -D*0.5+backWallT*0.5), cubbyW, hearthBodyH, backWallT)
	// Upper lintel / spandrel above the cubby arch.
	spandrelH := hearthBodyH - cubbyH
	if spandrelH > 0.04 {
		b.masonry.addBox(mblsfTranslate(0, plinthH+cubbyH+spandrelH*0.5, D*0.5-cubbyD*0.5), cubbyW, spandrelH, cubbyD)
	}

	// Radiating firebrick arch voussoirs framing the front cubby opening.
	archR := cubbyW * 0.48
	archCenterY := plinthH + cubbyH - archR*0.42
	archSegs := 9
	for i := 0; i < archSegs; i++ {
		frac := float64(i) / float64(archSegs-1)
		ang := math.Pi*0.14 + frac*(math.Pi*0.72)
		vx := math.Cos(ang) * archR
		vy := archCenterY + math.Sin(ang)*archR*0.46
		vt := mblsfTranslate(vx, vy, D*0.5+0.015).then(mblsfRotZ(ang - math.Pi*0.5))
		if i == archSegs/2 {
			// Prominent stone keystone at arch apex.
			b.masonry.addBox(vt, 0.11, 0.15, 0.08)
		} else {
			b.brick.addBox(vt, 0.085, 0.12, 0.06)
		}
	}

	// Quoins / corner dressed stones along the front base piers.
	for row := 0; row < 4; row++ {
		qy := plinthH + 0.10 + float64(row)*(hearthBodyH-0.16)/3.5
		qw := 0.14
		if row%2 == 1 {
			qw = 0.20
		}
		for _, sx := range []float64{-1, 1} {
			b.brick.addBox(mblsfTranslate(sx*(W*0.5-qw*0.45), qy, D*0.5+0.012), qw, 0.11, 0.04)
		}
	}

	// Fill recessed cubby with firewood logs and spare coal.
	mblsfAddFirewoodAndCoalCubby(b, 0, plinthH, D*0.5-cubbyD*0.48, cubbyW*0.92, cubbyH*0.86, cubbyD*0.88, rng)

	// Firebrick hearth deck slab and raised perimeter curb rim.
	slabH := 0.08
	b.brick.addBox(mblsfTranslate(0, deckH+slabH*0.5, 0), W+0.06, slabH, D+0.06)
	curbH := 0.09
	curbT := 0.11
	yDeckTop := deckH + slabH
	b.brick.addBox(mblsfTranslate(0, yDeckTop+curbH*0.5, D*0.5-curbT*0.5), W, curbH, curbT)
	b.brick.addBox(mblsfTranslate(-W*0.5+curbT*0.5, yDeckTop+curbH*0.5, 0), curbT, curbH, D-curbT*2)
	b.brick.addBox(mblsfTranslate(W*0.5-curbT*0.5, yDeckTop+curbH*0.5, 0), curbT, curbH, D-curbT*2)

	// Cast-iron firepot rim embedded in the center of the hearth deck.
	b.iron.addBox(mblsfTranslate(0, yDeckTop+0.025, 0.04), W*0.44, 0.05, D*0.44)

	// Rear stone backwall & tapered side wind cheeks supporting the chimney hood.
	hoodBaseY := math.Min(H*0.56, yDeckTop+0.78)
	cheekH := hoodBaseY - yDeckTop
	backT := D * 0.22
	cheekT := W * 0.12
	b.masonry.addBox(mblsfTranslate(0, yDeckTop+cheekH*0.5, -D*0.5+backT*0.5), W, cheekH, backT)
	b.masonry.addBox(mblsfTranslate(-W*0.5+cheekT*0.5, yDeckTop+cheekH*0.5, -D*0.18), cheekT, cheekH, D*0.64)
	b.masonry.addBox(mblsfTranslate(W*0.5-cheekT*0.5, yDeckTop+cheekH*0.5, -D*0.18), cheekT, cheekH, D*0.64)

	// Heavy wrought-iron lintel beam and corner brackets across the hood mouth.
	b.iron.addBox(mblsfTranslate(0, hoodBaseY, D*0.42), W+0.06, 0.085, 0.09)
	for _, sx := range []float64{-1, 1} {
		b.iron.addBeam(
			[3]float64{sx * (W*0.5 - 0.04), yDeckTop + 0.14, D * 0.30},
			[3]float64{sx * (W*0.5 - 0.04), hoodBaseY, D * 0.42},
			0.045, 0.045,
		)
	}

	// Tapered stone & brick chimney flue hood rising from hoodBaseY to stackBaseY.
	stackBaseY := math.Min(H*0.80, hoodBaseY+(H-hoodBaseY)*0.56)
	hoodH := stackBaseY - hoodBaseY
	stackW := W * 0.42
	stackD := D * 0.40
	topOffZ := -D*0.5 + stackD*0.55
	b.masonry.addFrustumBox(mblsfTranslate(0, hoodBaseY, 0), W, D*0.92, stackW, stackD, hoodH, topOffZ)

	// Wrought-iron reinforcement straps hugging the tapered hood.
	for _, frac := range []float64{0.06, 0.52, 0.94} {
		wBand := W + (stackW-W)*frac + 0.03
		dBand := D*0.92 + (stackD-D*0.92)*frac + 0.03
		zBand := topOffZ * frac
		b.iron.addBox(mblsfTranslate(0, hoodBaseY+hoodH*frac, zBand), wBand, 0.045, dBand)
	}

	// Upper brick chimney stack and corbeled crown cap reaching H.
	stackH := H - stackBaseY
	if stackH > 0.08 {
		b.brick.addBox(mblsfTranslate(0, stackBaseY+stackH*0.5, topOffZ), stackW, stackH, stackD)
		// Corbeled chimney crown ledges.
		b.masonry.addBox(mblsfTranslate(0, H-0.09, topOffZ), stackW+0.12, 0.07, stackD+0.12)
		b.brick.addBox(mblsfTranslate(0, H-0.025, topOffZ), stackW+0.18, 0.05, stackD+0.18)
	}

	// Coal bed, glowing embers, and heating sword billet on the hearth deck.
	mblsfAddCoalBed(b, 0, yDeckTop+0.02, 0.04, W*0.56, D*0.50, 0.19, opts.Style, rng)

	// Optional side double-chamber pleated leather & oak bellows on -X.
	if opts.Bellows {
		mblsfAddDoubleBellows(b, -W*0.5, yDeckTop, 0.02, math.Min(1.15, math.Max(0.75, D/1.45)), false)
	}
	// Optional hanging tool rack & wooden quench bucket on +X.
	if opts.Tools {
		mblsfAddToolRackAndBucket(b, W*0.5, yDeckTop, 0.0, D, false)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Dwarven Ornate Runic Basalt & Bronze Great-Forge
// -----------------------------------------------------------------------------

func mblsfBuildDwarven(b *mblsfBuckets, opts mblsfOptions, rng *mblsfRNG) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	deckH := math.Min(H*0.35, math.Max(0.82, 0.94))
	plinthH := 0.14

	// Two-tier stepped monumental basalt plinth with bronze inlay trim.
	b.masonry.addBox(mblsfTranslate(0, plinthH*0.35, 0), W+0.24, plinthH*0.70, D+0.24)
	b.masonry.addBox(mblsfTranslate(0, plinthH*0.85, 0), W+0.12, plinthH*0.30, D+0.12)
	b.accent.addBox(mblsfTranslate(0, plinthH*0.70, 0), W+0.16, 0.025, D+0.16)

	// Angular dwarven hearth monolith with battered side buttresses & trapezoidal fuel vault.
	vaultW := W * 0.50
	vaultH := (deckH - plinthH) * 0.70
	vaultD := D * 0.62
	pierW := (W - vaultW) * 0.5
	bodyH := deckH - plinthH

	b.masonry.addBox(mblsfTranslate(-(vaultW*0.5+pierW*0.5), plinthH+bodyH*0.5, 0), pierW, bodyH, D)
	b.masonry.addBox(mblsfTranslate(vaultW*0.5+pierW*0.5, plinthH+bodyH*0.5, 0), pierW, bodyH, D)
	b.masonry.addBox(mblsfTranslate(0, plinthH+bodyH*0.5, -D*0.5+(D-vaultD)*0.5), vaultW, bodyH, D-vaultD)
	b.masonry.addBox(mblsfTranslate(0, plinthH+vaultH+(bodyH-vaultH)*0.5, D*0.5-vaultD*0.5), vaultW, bodyH-vaultH, vaultD)

	// Stepped angular dwarven arch + bronze geometric frame around the vault.
	b.accent.addBox(mblsfTranslate(0, plinthH+vaultH+0.02, D*0.5+0.02), vaultW+0.16, 0.055, 0.05)
	for _, sx := range []float64{-1, 1} {
		// Angled corner corbels inside the vault mouth.
		b.masonry.addBox(
			mblsfTranslate(sx*(vaultW*0.42), plinthH+vaultH-0.08, D*0.5-0.08).then(mblsfRotZ(sx*0.65)),
			0.18, 0.09, 0.22,
		)
		// Heavy battered basalt corner buttresses.
		b.masonry.addFrustumBox(
			mblsfTranslate(sx*(W*0.5+0.04), plinthH, D*0.32),
			0.18, 0.28, 0.10, 0.18, bodyH, 0,
		)
		// Carved bronze runic relief plaques on front piers.
		px := sx * (vaultW*0.5 + pierW*0.5)
		b.accent.addBox(mblsfTranslate(px, plinthH+bodyH*0.52, D*0.5+0.018), pierW*0.56, bodyH*0.62, 0.03)
		// Geometric diamond/chevron rune bars inside plaque.
		b.masonry.addBox(mblsfTranslate(px, plinthH+bodyH*0.52, D*0.5+0.028), pierW*0.34, bodyH*0.42, 0.02)
		b.accent.addBox(mblsfTranslate(px, plinthH+bodyH*0.52, D*0.5+0.036).then(mblsfRotZ(math.Pi*0.25)), pierW*0.22, pierW*0.22, 0.022)
	}

	// Fill recessed vault with firewood and spare coal.
	mblsfAddFirewoodAndCoalCubby(b, 0, plinthH, D*0.5-vaultD*0.48, vaultW*0.90, vaultH*0.84, vaultD*0.88, rng)

	// Heavy basalt hearth deck with bronze edge molding and octagonal crucible firepit.
	slabH := 0.10
	yDeckTop := deckH + slabH
	b.masonry.addBox(mblsfTranslate(0, deckH+slabH*0.5, 0), W+0.10, slabH, D+0.10)
	b.accent.addBox(mblsfTranslate(0, deckH+slabH*0.5, D*0.5+0.055), W+0.12, 0.042, 0.028)

	// Octagonal cast-iron & bronze crucible firepit collar.
	pitR := math.Min(W, D) * 0.34
	b.iron.addCylinder(mblsfTranslate(0, yDeckTop, 0.04), pitR, pitR*1.04, 0.09, 8)
	b.accent.addCylinder(mblsfTranslate(0, yDeckTop+0.085, 0.04), pitR*1.06, pitR*1.06, 0.028, 8)

	// Flanking carved basalt columns with bronze capitals supporting the great-forge hood.
	hoodBaseY := math.Min(H*0.55, yDeckTop+0.86)
	colH := hoodBaseY - yDeckTop
	backT := D * 0.24
	b.masonry.addBox(mblsfTranslate(0, yDeckTop+colH*0.5, -D*0.5+backT*0.5), W, colH, backT)
	// Bronze runic backplate behind the firebed.
	b.accent.addBox(mblsfTranslate(0, yDeckTop+colH*0.48, -D*0.5+backT+0.015), W*0.54, colH*0.64, 0.03)
	b.brick.addBox(mblsfTranslate(0, yDeckTop+colH*0.48, -D*0.5+backT+0.008), W*0.66, colH*0.76, 0.02)

	for _, sx := range []float64{-1, 1} {
		cx := sx * (W*0.5 - 0.14)
		cz := D*0.5 - 0.18
		b.masonry.addCylinder(mblsfTranslate(cx, yDeckTop, cz), 0.13, 0.11, colH, 8)
		b.accent.addBox(mblsfTranslate(cx, yDeckTop+0.05, cz), 0.28, 0.08, 0.28)
		b.accent.addBox(mblsfTranslate(cx, hoodBaseY-0.05, cz), 0.30, 0.09, 0.30)
		// Side wind-screen masonry connecting front column to rear wall.
		b.masonry.addBox(mblsfTranslate(cx, yDeckTop+colH*0.5, -D*0.08), 0.14, colH, D*0.56)
	}

	// Stepped ziggurat-tapered dwarven basalt & bronze hood.
	b.accent.addBox(mblsfTranslate(0, hoodBaseY+0.04, 0.02), W+0.14, 0.09, D+0.08)
	tier1H := (H - hoodBaseY) * 0.34
	tier2H := (H - hoodBaseY) * 0.32
	stackBaseY := hoodBaseY + tier1H + tier2H
	topOffZ := -D * 0.20

	b.masonry.addFrustumBox(mblsfTranslate(0, hoodBaseY+0.08, 0), W, D*0.96, W*0.72, D*0.70, tier1H, topOffZ*0.5)
	b.accent.addBox(mblsfTranslate(0, hoodBaseY+0.08+tier1H, topOffZ*0.5), W*0.76, 0.055, D*0.74)
	b.masonry.addFrustumBox(mblsfTranslate(0, hoodBaseY+0.08+tier1H, topOffZ*0.5), W*0.72, D*0.70, W*0.44, D*0.42, tier2H, topOffZ*0.5)

	// Vertical bronze ribs & horned corner fins on the hood.
	for _, sx := range []float64{-1, 1} {
		b.accent.addBeam(
			[3]float64{sx * W * 0.48, hoodBaseY + 0.08, D * 0.46},
			[3]float64{sx * W * 0.22, stackBaseY + 0.08, topOffZ + D*0.21},
			0.055, 0.055,
		)
		// Horned corner fin flares.
		b.accent.addBox(
			mblsfTranslate(sx*(W*0.52), hoodBaseY+0.14, D*0.44).then(mblsfRotZ(-sx*0.45)),
			0.18, 0.06, 0.08,
		)
	}

	// Crenellated dwarven chimney flue crown reaching H.
	stackH := H - stackBaseY
	if stackH > 0.08 {
		sw, sd := W*0.44, D*0.42
		b.masonry.addBox(mblsfTranslate(0, stackBaseY+stackH*0.5, topOffZ), sw, stackH, sd)
		b.accent.addBox(mblsfTranslate(0, H-0.12, topOffZ), sw+0.14, 0.06, sd+0.14)
		// Four corner merlons.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.masonry.addBox(mblsfTranslate(sx*(sw*0.42), H-0.045, topOffZ+sz*(sd*0.42)), 0.14, 0.11, 0.14)
			}
		}
	}

	// Intense glowing coal bed & dwarven rune-blade billet.
	mblsfAddCoalBed(b, 0, yDeckTop+0.04, 0.04, W*0.52, D*0.48, 0.22, opts.Style, rng)

	if opts.Bellows {
		mblsfAddDoubleBellows(b, -W*0.5, yDeckTop, 0.02, math.Min(1.20, math.Max(0.80, D/1.40)), true)
	}
	if opts.Tools {
		mblsfAddToolRackAndBucket(b, W*0.5, yDeckTop, 0.0, D, true)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Portable Farrier Cast-Iron Field Coal Forge with Hand-Crank Blower
// -----------------------------------------------------------------------------

func mblsfBuildField(b *mblsfBuckets, opts mblsfOptions, rng *mblsfRNG) {
	// Field forge is naturally compact; scale pan cleanly within requested W/D/H.
	W := math.Min(opts.Width, 2.20)
	D := math.Min(opts.Depth, 1.60)
	H := opts.Height
	panY := math.Min(H*0.52, math.Max(0.72, 0.82))
	panH := 0.13

	// Four splayed cast-iron tubular legs with foot pads and lower fuel/coal shelf tray.
	topHalfX := W * 0.36
	topHalfZ := D * 0.34
	botHalfX := W * 0.48
	botHalfZ := D * 0.46
	shelfY := panY * 0.34

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pTop := [3]float64{sx * topHalfX, panY, sz * topHalfZ}
			pBot := [3]float64{sx * botHalfX, 0.02, sz * botHalfZ}
			b.iron.addBeam(pBot, pTop, 0.042, 0.042)
			// Cast-iron flanged foot pad.
			b.iron.addCylinder(mblsfTranslate(pBot[0], 0, pBot[2]), 0.052, 0.040, 0.025, 8)
		}
	}

	// Cross-bracing rails & lower sheet-iron fuel tray holding kindling and spare coal.
	shelfW := (topHalfX + (botHalfX-topHalfX)*(1.0-shelfY/panY)) * 2.0
	shelfD := (topHalfZ + (botHalfZ-topHalfZ)*(1.0-shelfY/panY)) * 2.0
	b.iron.addBox(mblsfTranslate(0, shelfY, 0), shelfW, 0.028, shelfD)
	b.iron.addBox(mblsfTranslate(0, shelfY+0.026, shelfD*0.5-0.014), shelfW, 0.04, 0.024)
	b.iron.addBox(mblsfTranslate(0, shelfY+0.026, -shelfD*0.5+0.014), shelfW, 0.04, 0.024)
	mblsfAddFirewoodAndCoalCubby(b, 0, shelfY+0.015, 0, shelfW*0.84, panY-shelfY-0.12, shelfD*0.82, rng)

	// Cast-iron hearth pan with folded perimeter lip and central ash-dump firepot underneath.
	b.iron.addBox(mblsfTranslate(0, panY+panH*0.35, 0), W, panH*0.70, D)
	// Raised pan rim walls around all four sides.
	rimT := 0.045
	rimH := 0.095
	yPanDeck := panY + panH*0.70
	b.iron.addBox(mblsfTranslate(0, yPanDeck+rimH*0.5, D*0.5-rimT*0.5), W, rimH, rimT)
	b.iron.addBox(mblsfTranslate(0, yPanDeck+rimH*0.5, -D*0.5+rimT*0.5), W, rimH, rimT)
	b.iron.addBox(mblsfTranslate(-W*0.5+rimT*0.5, yPanDeck+rimH*0.5, 0), rimT, rimH, D-rimT*2)
	b.iron.addBox(mblsfTranslate(W*0.5-rimT*0.5, yPanDeck+rimH*0.5, 0), rimT, rimH, D-rimT*2)

	// Firebrick refractory lining inside the cast-iron pan.
	b.brick.addBox(mblsfTranslate(0, yPanDeck+0.018, 0), W-rimT*2.2, 0.036, D-rimT*2.2)

	// Underslung cast-iron firepot tuyere & ash-dump chute beneath the pan.
	b.iron.addFrustumBox(mblsfTranslate(0, panY-0.18, 0), 0.16, 0.16, 0.30, 0.30, 0.19, 0)
	b.iron.addCylinder(mblsfTranslate(0, panY-0.25, 0), 0.055, 0.068, 0.08, 10)

	// Sheet-iron rear wind-shield hood & cylindrical stovepipe flue reaching H.
	hoodTopY := math.Min(H*0.78, yPanDeck+0.68)
	hoodH := hoodTopY - yPanDeck
	if hoodH > 0.18 {
		// Rear & side curved-feel sheet-iron hood plates.
		b.iron.addBox(mblsfTranslate(0, yPanDeck+hoodH*0.42, -D*0.5+0.025), W*0.96, hoodH*0.84, 0.032)
		for _, sx := range []float64{-1, 1} {
			b.iron.addBox(mblsfTranslate(sx*(W*0.48), yPanDeck+hoodH*0.40, -D*0.18), 0.032, hoodH*0.80, D*0.64)
		}
		// Tapered sheet-iron hood canopy.
		b.iron.addFrustumBox(mblsfTranslate(0, yPanDeck+hoodH*0.52, -D*0.12), W*0.96, D*0.76, 0.24, 0.24, hoodH*0.48, -D*0.24)
	}
	flueZ := -D * 0.36
	flueH := H - hoodTopY
	if flueH > 0.08 {
		b.iron.addCylinder(mblsfTranslate(0, hoodTopY, flueZ), 0.10, 0.095, flueH-0.06, 12)
		// Conical rain cap atop the stovepipe flue.
		b.iron.addCylinder(mblsfTranslate(0, H-0.08, flueZ), 0.18, 0.02, 0.08, 12)
		for i := 0; i < 3; i++ {
			a := 2.0 * math.Pi * float64(i) / 3.0
			b.iron.addBeam(
				[3]float64{math.Cos(a) * 0.09, H - 0.14, flueZ + math.Sin(a)*0.09},
				[3]float64{math.Cos(a) * 0.13, H - 0.07, flueZ + math.Sin(a)*0.13},
				0.014, 0.014,
			)
		}
	}

	// Coal bed, glowing embers, and heating billet inside the pan.
	mblsfAddCoalBed(b, 0, yPanDeck+0.036, 0.02, W*0.58, D*0.54, 0.16, opts.Style, rng)

	// Optional side rotary hand-crank blower on -X (replaces bellows for field style).
	if opts.Bellows {
		mblsfAddHandCrankBlower(b, -W*0.5, panY, 0.0)
	}
	// Optional side tool bracket & wooden quench bucket on +X.
	if opts.Tools {
		mblsfAddToolRackAndBucket(b, W*0.5, yPanDeck, 0.0, D, false)
	}
}

// mblsfAddHandCrankBlower builds a cast-iron rotary hand-crank forge blower with volute fan housing,
// tripod leg stand, gearbox, spoked crank arm with turned oak handle, and blast pipe into the firepot.
func mblsfAddHandCrankBlower(b *mblsfBuckets, panLeftX, panY, cz float64) {
	fanX := panLeftX - 0.38
	fanY := panY - 0.02
	fanR := 0.18

	// Support leg post down to floor with tripod feet.
	b.iron.addCylinder(mblsfTranslate(fanX, 0.02, cz), 0.028, 0.024, fanY-fanR*0.6, 10)
	for i := 0; i < 3; i++ {
		ang := 2.0*math.Pi*float64(i)/3.0 + 0.4
		b.iron.addBeam(
			[3]float64{fanX, 0.16, cz},
			[3]float64{fanX + math.Cos(ang)*0.20, 0.015, cz + math.Sin(ang)*0.20},
			0.026, 0.026,
		)
	}

	// Volute snail-shell cast-iron fan drum (axis along Z).
	b.iron.addCylinder(mblsfTranslate(fanX, fanY, cz-0.055).then(mblsfRotX(math.Pi*0.5)), fanR, fanR, 0.11, 14)
	// Brass air-intake rosette on -Z side of fan housing.
	b.accent.addCylinder(mblsfTranslate(fanX, fanY, cz-0.068).then(mblsfRotX(math.Pi*0.5)), fanR*0.42, fanR*0.42, 0.024, 12)

	// Horizontal blast pipe connecting blower discharge into the underslung firepot tuyere.
	b.iron.addCylinder(
		mblsfTranslate(fanX+fanR*0.5, fanY-0.08, cz).then(mblsfRotZ(-math.Pi*0.5)),
		0.044, 0.040, panLeftX-fanX+0.26, 10,
	)

	// Gearbox casing mounted on +Z side of fan housing.
	gearZ := cz + 0.095
	b.iron.addCylinder(mblsfTranslate(fanX, fanY+0.02, gearZ-0.03).then(mblsfRotX(math.Pi*0.5)), 0.105, 0.105, 0.06, 12)
	b.accent.addCylinder(mblsfTranslate(fanX, fanY+0.02, gearZ+0.025).then(mblsfRotX(math.Pi*0.5)), 0.032, 0.032, 0.025, 10)

	// Crank arm & turned oak handle grip.
	crankEndX := fanX - 0.17
	crankEndY := fanY + 0.14
	b.iron.addBeam(
		[3]float64{fanX, fanY + 0.02, gearZ + 0.045},
		[3]float64{crankEndX, crankEndY, gearZ + 0.045},
		0.024, 0.024,
	)
	b.wood.addCylinder(
		mblsfTranslate(crankEndX, crankEndY, gearZ+0.05).then(mblsfRotX(math.Pi*0.5)),
		0.020, 0.018, 0.13, 10,
	)
	b.accent.addCylinder(
		mblsfTranslate(crankEndX, crankEndY, gearZ+0.18).then(mblsfRotX(math.Pi*0.5)),
		0.024, 0.016, 0.018, 10,
	)
}

// -----------------------------------------------------------------------------
// Material palettes & scene assembly
// -----------------------------------------------------------------------------

type mblsfPalette struct {
	masonry   [3]float32
	masonryR  float32
	masonryM  float32
	brick     [3]float32
	brickR    float32
	iron      [3]float32
	ironR     float32
	ironM     float32
	accent    [3]float32
	accentR   float32
	accentM   float32
	wood      [3]float32
	leather   [3]float32
	coal      [3]float32
	emberCol  [3]float32
	emberEm   math3d.Vec3
	billetCol [3]float32
	billetEm  math3d.Vec3
	billetM   float32
	water     [3]float32
}

func mblsfBuildPalette(matPreset string, lit bool) mblsfPalette {
	p := mblsfPalette{
		masonry:  [3]float32{0.42, 0.40, 0.37},
		masonryR: 0.90,
		masonryM: 0.04,
		brick:    [3]float32{0.52, 0.24, 0.17},
		brickR:   0.86,
		iron:     [3]float32{0.16, 0.16, 0.18},
		ironR:    0.54,
		ironM:    0.82,
		accent:   [3]float32{0.68, 0.49, 0.22},
		accentR:  0.34,
		accentM:  0.88,
		wood:     [3]float32{0.34, 0.22, 0.13},
		leather:  [3]float32{0.28, 0.16, 0.10},
		coal:     [3]float32{0.07, 0.07, 0.08},
		water:    [3]float32{0.06, 0.12, 0.15},
	}

	switch matPreset {
	case mblsfMatBrick:
		p.masonry = [3]float32{0.50, 0.25, 0.18}
		p.masonryR = 0.87
		p.brick = [3]float32{0.38, 0.19, 0.14}
	case mblsfMatBasalt:
		p.masonry = [3]float32{0.18, 0.19, 0.21}
		p.masonryR = 0.80
		p.masonryM = 0.10
		p.brick = [3]float32{0.26, 0.20, 0.18}
		p.accent = [3]float32{0.76, 0.54, 0.20}
		p.accentR = 0.28
		p.accentM = 0.92
	case mblsfMatCastIron:
		p.masonry = [3]float32{0.20, 0.20, 0.22}
		p.masonryR = 0.62
		p.masonryM = 0.72
		p.brick = [3]float32{0.46, 0.24, 0.18}
		p.accent = [3]float32{0.70, 0.52, 0.24}
	}

	if lit {
		p.emberCol = [3]float32{0.96, 0.28, 0.04}
		p.emberEm = math3d.Vec3{X: 2.60, Y: 0.58, Z: 0.06}
		p.billetCol = [3]float32{1.00, 0.66, 0.16}
		p.billetEm = math3d.Vec3{X: 3.10, Y: 1.35, Z: 0.20}
		p.billetM = 0.25
	} else {
		p.emberCol = [3]float32{0.12, 0.11, 0.11}
		p.emberEm = math3d.Vec3{}
		p.billetCol = [3]float32{0.26, 0.27, 0.30}
		p.billetEm = math3d.Vec3{}
		p.billetM = 0.85
	}
	return p
}

func mblsfBuildScene(opts mblsfOptions) (*scenemodel.Built, mblsfReport, error) {
	b := mblsfNewBuckets()
	rng := mblsfNewRNG(opts.Seed)

	switch opts.Style {
	case mblsfStyleMedieval:
		mblsfBuildMedieval(b, opts, rng)
	case mblsfStyleDwarven:
		mblsfBuildDwarven(b, opts, rng)
	case mblsfStyleField:
		mblsfBuildField(b, opts, rng)
	default:
		return nil, mblsfReport{}, fmt.Errorf("gen mesh blacksmithforge: unknown style %q", opts.Style)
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

	pal := mblsfBuildPalette(opts.Material, opts.Lit)
	makeMat := func(name string, rgb [3]float32, rough, metal float32, emissive math3d.Vec3) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
			Emissive:  emissive,
		}
	}

	type mblsfSpecMat struct {
		mesh *mblsfSubmesh
		mat  scenemodel.Material
	}
	specs := []mblsfSpecMat{
		{b.masonry, makeMat("forge_masonry", pal.masonry, pal.masonryR, pal.masonryM, math3d.Vec3{})},
		{b.brick, makeMat("forge_firebrick", pal.brick, pal.brickR, 0.03, math3d.Vec3{})},
		{b.iron, makeMat("forge_wrought_iron", pal.iron, pal.ironR, pal.ironM, math3d.Vec3{})},
		{b.accent, makeMat("forge_bronze_trim", pal.accent, pal.accentR, pal.accentM, math3d.Vec3{})},
		{b.wood, makeMat("forge_aged_oak", pal.wood, 0.78, 0.02, math3d.Vec3{})},
		{b.leather, makeMat("forge_bellows_leather", pal.leather, 0.68, 0.04, math3d.Vec3{})},
		{b.coal, makeMat("forge_charcoal", pal.coal, 0.94, 0.02, math3d.Vec3{})},
		{b.ember, makeMat("forge_glowing_embers", pal.emberCol, 0.72, 0.02, pal.emberEm)},
		{b.billet, makeMat("forge_heated_billet", pal.billetCol, 0.42, pal.billetM, pal.billetEm)},
		{b.water, makeMat("forge_quench_water", pal.water, 0.08, 0.06, math3d.Vec3{})},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		if s.mat.Emissive.X > 0 || s.mat.Emissive.Y > 0 || s.mat.Emissive.Z > 0 {
			hasEmissive = true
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("blacksmith_forge")
	if err := root.AddChild(node); err != nil {
		return nil, mblsfReport{}, fmt.Errorf("gen mesh blacksmithforge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"blacksmith_forge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "blacksmith_forge",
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

	rep := mblsfReport{
		Style:       opts.Style,
		Material:    opts.Material,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Lit:         opts.Lit,
		Bellows:     opts.Bellows,
		Tools:       opts.Tools,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mblsfCleanVec3(bMin),
		BoundsMax:   mblsfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mblsfWriteGLB(outPath string, opts mblsfOptions) (mblsfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mblsfReport{}, errors.New("gen mesh blacksmithforge: output path is required")
	}
	built, rep, err := mblsfBuildScene(opts)
	if err != nil {
		return mblsfReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mblsfReport{}, fmt.Errorf("gen mesh blacksmithforge: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mblsfReport{}, fmt.Errorf("gen mesh blacksmithforge: mkdir: %w", err)
	}
	if err := mblsfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mblsfReport{}, fmt.Errorf("gen mesh blacksmithforge: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mblsfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshblacksmithforge-*.tmp")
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

func mblsfCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
