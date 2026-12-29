package meshsn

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mswbDefaultPreset   = "freestyle"
	mswbDefaultScale    = 1.0
	mswbDefaultBindings = true
	mswbDefaultBoards   = 4
	mswbDefaultStance   = "duck"
	mswbDefaultTheme    = "alpine"
	mswbDefaultSeed     = int64(1)

	mswbMinScale  = 0.1
	mswbMaxScale  = 10.0
	mswbMinBoards = 2
	mswbMaxBoards = 6
)

var MeshsnowboardCommand = &clikit.Command{
	Name:    "meshsnowboard",
	Summary: "Generate procedural alpine snowboard, bindings, lodge rack, grind rail, and winter boots GLBs (freestyle, powder, alpine, rack, rail, boots)",
	Define:  mswbDefine,
}

type mswbOptions struct {
	Preset   string
	Scale    float64
	Bindings bool
	Boards   int
	Stance   string
	Theme    string
	Seed     int64
}

type mswbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Bindings  bool       `json:"bindings"`
	Boards    int        `json:"boards"`
	Stance    string     `json:"stance"`
	Theme     string     `json:"theme"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mswbResult struct {
	clikit.Result
	mswbReport
}

func mswbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		bindings bool
		boards   int
		stance   string
		theme    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mswbDefaultPreset, "snowboard `style`: freestyle, powder, alpine, rack, rail, or boots")
	fs.Float64Var(&scale, "scale", mswbDefaultScale, "uniform `scale` multiplier in [0.1, 10.0]")
	fs.BoolVar(&bindings, "bindings", mswbDefaultBindings, "include highback strap bindings (or plate bindings for alpine)")
	fs.IntVar(&boards, "boards", mswbDefaultBoards, "number of upright `boards` for the rack style (2..6)")
	fs.StringVar(&stance, "stance", mswbDefaultStance, "binding `stance`: regular, goofy, or duck")
	fs.StringVar(&theme, "theme", mswbDefaultTheme, "colorway `theme`: alpine, neon, wood, stealth, or retro")
	fs.Int64Var(&seed, "seed", mswbDefaultSeed, "deterministic PRNG `seed` for rack colorway and prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh snowboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh snowboard needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "freestyle", "powder", "alpine", "rack", "rail", "boots":
		default:
			return clikit.Usagef("-style must be freestyle, powder, alpine, rack, rail, or boots, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mswbMinScale || scale > mswbMaxScale {
			return clikit.Usagef("-scale must be finite and in [0.1, 10.0], got %v", scale)
		}

		if boards < mswbMinBoards || boards > mswbMaxBoards {
			return clikit.Usagef("-boards must be in [2, 6], got %d", boards)
		}

		stance = strings.ToLower(strings.TrimSpace(stance))
		switch stance {
		case "regular", "goofy", "duck":
		default:
			return clikit.Usagef("-stance must be regular, goofy, or duck, got %q", stance)
		}

		theme = strings.ToLower(strings.TrimSpace(theme))
		switch theme {
		case "alpine", "neon", "wood", "stealth", "retro":
		default:
			return clikit.Usagef("-theme must be alpine, neon, wood, stealth, or retro, got %q", theme)
		}

		opts := mswbOptions{
			Preset:   preset,
			Scale:    scale,
			Bindings: bindings,
			Boards:   boards,
			Stance:   stance,
			Theme:    theme,
			Seed:     seed,
		}

		rep, err := mswbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mswbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsnowboard"},
			mswbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, theme=%s, stance=%s, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Theme, rep.Stance, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Theme palettes & materials
// -----------------------------------------------------------------------------

type mswbPalette struct {
	topsheet    [3]float32
	topsheetAlt [3]float32
	accent      [3]float32
	base        [3]float32
	steel       [3]float32
	binding     [3]float32
	wood        [3]float32
	rail        [3]float32
	rubber      [3]float32
	snow        [3]float32
	topRough    float32
}

func mswbThemePalette(theme string) mswbPalette {
	steel := [3]float32{0.82, 0.85, 0.89}
	wood := [3]float32{0.46, 0.30, 0.17}
	rubber := [3]float32{0.11, 0.12, 0.13}
	snow := [3]float32{0.90, 0.94, 0.98}

	switch theme {
	case "neon":
		return mswbPalette{
			topsheet:    [3]float32{0.07, 0.76, 0.73},
			topsheetAlt: [3]float32{0.58, 0.14, 0.86},
			accent:      [3]float32{0.98, 0.18, 0.54},
			base:        [3]float32{0.08, 0.09, 0.11},
			steel:       steel,
			binding:     [3]float32{0.13, 0.14, 0.19},
			wood:        wood,
			rail:        [3]float32{0.66, 0.90, 0.12},
			rubber:      rubber,
			snow:        snow,
			topRough:    0.16,
		}
	case "wood":
		return mswbPalette{
			topsheet:    [3]float32{0.65, 0.43, 0.25},
			topsheetAlt: [3]float32{0.45, 0.29, 0.16},
			accent:      [3]float32{0.18, 0.42, 0.31},
			base:        [3]float32{0.11, 0.10, 0.09},
			steel:       steel,
			binding:     [3]float32{0.21, 0.16, 0.13},
			wood:        [3]float32{0.52, 0.35, 0.20},
			rail:        [3]float32{0.19, 0.44, 0.32},
			rubber:      rubber,
			snow:        snow,
			topRough:    0.34,
		}
	case "stealth":
		return mswbPalette{
			topsheet:    [3]float32{0.14, 0.15, 0.17},
			topsheetAlt: [3]float32{0.24, 0.26, 0.30},
			accent:      [3]float32{0.38, 0.42, 0.48},
			base:        [3]float32{0.07, 0.07, 0.09},
			steel:       [3]float32{0.62, 0.65, 0.70},
			binding:     [3]float32{0.10, 0.11, 0.13},
			wood:        [3]float32{0.34, 0.24, 0.16},
			rail:        [3]float32{0.23, 0.26, 0.31},
			rubber:      rubber,
			snow:        snow,
			topRough:    0.26,
		}
	case "retro":
		return mswbPalette{
			topsheet:    [3]float32{0.92, 0.89, 0.81},
			topsheetAlt: [3]float32{0.16, 0.56, 0.60},
			accent:      [3]float32{0.85, 0.31, 0.23},
			base:        [3]float32{0.11, 0.14, 0.21},
			steel:       steel,
			binding:     [3]float32{0.20, 0.24, 0.33},
			wood:        wood,
			rail:        [3]float32{0.86, 0.61, 0.15},
			rubber:      rubber,
			snow:        snow,
			topRough:    0.22,
		}
	default: // alpine
		return mswbPalette{
			topsheet:    [3]float32{0.12, 0.44, 0.70},
			topsheetAlt: [3]float32{0.82, 0.24, 0.18},
			accent:      [3]float32{0.90, 0.30, 0.18},
			base:        [3]float32{0.11, 0.12, 0.14},
			steel:       steel,
			binding:     [3]float32{0.15, 0.17, 0.21},
			wood:        wood,
			rail:        [3]float32{0.88, 0.35, 0.17},
			rubber:      rubber,
			snow:        snow,
			topRough:    0.18,
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & rigid 3D transforms
// -----------------------------------------------------------------------------

type mswbRNG struct {
	state uint64
}

func mswbNewRNG(seed int64) *mswbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mswbRNG{state: s}
}

func (r *mswbRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mswbRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mswbRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mswbTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mswbIdentity() mswbTransform {
	return mswbTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mswbTranslate(x, y, z float64) mswbTransform {
	t := mswbIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mswbRotX(rad float64) mswbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mswbTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, c, s},
		fwd:   [3]float64{0, -s, c},
	}
}

func mswbRotY(rad float64) mswbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mswbTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mswbRotZ(rad float64) mswbTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mswbTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mswbTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mswbTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mswbTransform) then(local mswbTransform) mswbTransform {
	return mswbTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

func (t mswbTransform) point(x, y, z float64) math3d.Vec3 {
	p := t.point3(x, y, z)
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (t mswbTransform) normal(x, y, z float64) math3d.Vec3 {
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

type mswbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mswbBuckets struct {
	topsheet    *mswbSubmesh
	topsheetAlt *mswbSubmesh
	accent      *mswbSubmesh
	base        *mswbSubmesh
	steel       *mswbSubmesh
	binding     *mswbSubmesh
	wood        *mswbSubmesh
	rail        *mswbSubmesh
	rubber      *mswbSubmesh
	snow        *mswbSubmesh
}

func mswbNewBuckets() *mswbBuckets {
	return &mswbBuckets{
		topsheet:    &mswbSubmesh{},
		topsheetAlt: &mswbSubmesh{},
		accent:      &mswbSubmesh{},
		base:        &mswbSubmesh{},
		steel:       &mswbSubmesh{},
		binding:     &mswbSubmesh{},
		wood:        &mswbSubmesh{},
		rail:        &mswbSubmesh{},
		rubber:      &mswbSubmesh{},
		snow:        &mswbSubmesh{},
	}
}

func (b *mswbBuckets) all() []*mswbSubmesh {
	return []*mswbSubmesh{
		b.topsheet, b.topsheetAlt, b.accent, b.base, b.steel,
		b.binding, b.wood, b.rail, b.rubber, b.snow,
	}
}

func (m *mswbSubmesh) addVertex(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, n)
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mswbSubmesh) addTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
	nx := float64(e1.Y*e2.Z - e1.Z*e2.Y)
	ny := float64(e1.Z*e2.X - e1.X*e2.Z)
	nz := float64(e1.X*e2.Y - e1.Y*e2.X)
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-10 {
		return
	}
	inv := 1.0 / l
	n := math3d.Vec3{X: float32(nx * inv), Y: float32(ny * inv), Z: float32(nz * inv)}
	i0 := m.addVertex(p0, n, uv0.X, uv0.Y)
	i1 := m.addVertex(p1, n, uv1.X, uv1.Y)
	i2 := m.addVertex(p2, n, uv2.X, uv2.Y)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mswbSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
	nx := float64(e1.Y*e2.Z - e1.Z*e2.Y)
	ny := float64(e1.Z*e2.X - e1.X*e2.Z)
	nz := float64(e1.X*e2.Y - e1.Y*e2.X)
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-10 {
		return
	}
	inv := 1.0 / l
	n := math3d.Vec3{X: float32(nx * inv), Y: float32(ny * inv), Z: float32(nz * inv)}
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func mswbAddBox(m *mswbSubmesh, xf mswbTransform, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p := func(dx, dy, dz float64) math3d.Vec3 {
		return xf.point(cx+dx, cy+dy, cz+dz)
	}
	// +Y top
	m.addQuad(p(-hx, hy, hz), p(hx, hy, hz), p(hx, hy, -hz), p(-hx, hy, -hz), 0, 0, 1, 1)
	// -Y bottom
	m.addQuad(p(-hx, -hy, -hz), p(hx, -hy, -hz), p(hx, -hy, hz), p(-hx, -hy, hz), 0, 0, 1, 1)
	// +Z front
	m.addQuad(p(-hx, -hy, hz), p(hx, -hy, hz), p(hx, hy, hz), p(-hx, hy, hz), 0, 0, 1, 1)
	// -Z back
	m.addQuad(p(hx, -hy, -hz), p(-hx, -hy, -hz), p(-hx, hy, -hz), p(hx, hy, -hz), 0, 0, 1, 1)
	// +X right
	m.addQuad(p(hx, -hy, hz), p(hx, -hy, -hz), p(hx, hy, -hz), p(hx, hy, hz), 0, 0, 1, 1)
	// -X left
	m.addQuad(p(-hx, -hy, -hz), p(-hx, -hy, hz), p(-hx, hy, hz), p(-hx, hy, -hz), 0, 0, 1, 1)
}

func mswbAddCylinderY(m *mswbSubmesh, xf mswbTransform, cx, y0, y1, cz, rBottom, rTop float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		b0 := xf.point(cx+rBottom*c0, y0, cz+rBottom*s0)
		b1 := xf.point(cx+rBottom*c1, y0, cz+rBottom*s1)
		t0 := xf.point(cx+rTop*c0, y1, cz+rTop*s0)
		t1 := xf.point(cx+rTop*c1, y1, cz+rTop*s1)
		m.addQuad(b1, b0, t0, t1, u1, 0, u0, 1)

		// Top cap
		if rTop > 1e-6 {
			tc := xf.point(cx, y1, cz)
			m.addTri(tc, t1, t0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		}
		// Bottom cap
		if rBottom > 1e-6 {
			bc := xf.point(cx, y0, cz)
			m.addTri(bc, b1, b0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0})
		}
	}
}

func mswbAddBeamBetween(m *mswbSubmesh, xf mswbTransform, a, b [3]float64, width, depth float64) {
	dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	fy := [3]float64{dx / length, dy / length, dz / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(fy[1]) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	rx := [3]float64{
		ref[1]*fy[2] - ref[2]*fy[1],
		ref[2]*fy[0] - ref[0]*fy[2],
		ref[0]*fy[1] - ref[1]*fy[0],
	}
	rl := math.Sqrt(rx[0]*rx[0] + rx[1]*rx[1] + rx[2]*rx[2])
	rx[0] /= rl
	rx[1] /= rl
	rx[2] /= rl
	fz := [3]float64{
		fy[1]*rx[2] - fy[2]*rx[1],
		fy[2]*rx[0] - fy[0]*rx[2],
		fy[0]*rx[1] - fy[1]*rx[0],
	}
	local := mswbTransform{
		pos:   [3]float64{(a[0] + b[0]) * 0.5, (a[1] + b[1]) * 0.5, (a[2] + b[2]) * 0.5},
		right: rx,
		up:    fy,
		fwd:   fz,
	}
	mswbAddBox(m, xf.then(local), 0, 0, 0, width, length, depth)
}

// -----------------------------------------------------------------------------
// Snowboard deck profile & builder
// -----------------------------------------------------------------------------

type mswbBoardKind string

const (
	mswbKindFreestyle mswbBoardKind = "freestyle"
	mswbKindPowder    mswbBoardKind = "powder"
	mswbKindAlpine    mswbBoardKind = "alpine"
)

type mswbBoardSpec struct {
	kind          mswbBoardKind
	length        float64
	waistWidth    float64
	noseWidth     float64
	tailWidth     float64
	camber        float64
	noseKick      float64
	tailKick      float64
	coreThickness float64
	setback       float64
	swallowtail   bool
}

func mswbSpecForKind(kind mswbBoardKind) mswbBoardSpec {
	switch kind {
	case mswbKindPowder:
		return mswbBoardSpec{
			kind:          mswbKindPowder,
			length:        1.62,
			waistWidth:    0.265,
			noseWidth:     0.320,
			tailWidth:     0.285,
			camber:        0.012,
			noseKick:      0.088,
			tailKick:      0.045,
			coreThickness: 0.012,
			setback:       -0.055,
			swallowtail:   true,
		}
	case mswbKindAlpine:
		return mswbBoardSpec{
			kind:          mswbKindAlpine,
			length:        1.68,
			waistWidth:    0.205,
			noseWidth:     0.248,
			tailWidth:     0.236,
			camber:        0.018,
			noseKick:      0.068,
			tailKick:      0.022,
			coreThickness: 0.013,
			setback:       -0.030,
			swallowtail:   false,
		}
	default: // freestyle
		return mswbBoardSpec{
			kind:          mswbKindFreestyle,
			length:        1.56,
			waistWidth:    0.252,
			noseWidth:     0.296,
			tailWidth:     0.296,
			camber:        0.014,
			noseKick:      0.064,
			tailKick:      0.064,
			coreThickness: 0.011,
			setback:       0.0,
			swallowtail:   false,
		}
	}
}

// mswbDeckHalfWidth returns the outer half-width at normalized u in [-1, 1] (+1 is nose, -1 is tail).
func mswbDeckHalfWidth(spec mswbBoardSpec, u float64) float64 {
	au := math.Abs(u)
	tipW := spec.noseWidth
	if u < 0 {
		tipW = spec.tailWidth
	}
	// Contact point around |u| = 0.76
	const contact = 0.76
	if au <= contact {
		// Smooth parabolic sidecut waist
		s := au / contact
		w := spec.waistWidth + (tipW-spec.waistWidth)*s*s
		return w * 0.5
	}
	// Tip rounding beyond contact point
	t := (au - contact) / (1.0 - contact)
	if t > 1.0 {
		t = 1.0
	}
	if spec.kind == mswbKindAlpine && u < 0 {
		// Squared-off carving tail
		r := math.Sqrt(math.Max(0, 1.0-math.Pow(t, 4.0)))
		return tipW * 0.5 * (0.28 + 0.72*r)
	}
	r := math.Sqrt(math.Max(0, 1.0-t*t))
	return tipW * 0.5 * math.Max(0.06, r)
}

// mswbDeckElevation returns the base Y height at normalized u in [-1, 1].
func mswbDeckElevation(spec mswbBoardSpec, u float64) float64 {
	const contact = 0.72
	au := math.Abs(u)
	if au <= contact {
		// Traditional camber arch: touches 0 at |u|=contact, peaks at u=0
		s := au / contact
		return spec.camber * (1.0 - s*s)
	}
	t := (au - contact) / (1.0 - contact)
	kick := spec.noseKick
	if u < 0 {
		kick = spec.tailKick
	}
	return kick * t * t
}

func mswbDeckThickness(spec mswbBoardSpec, u float64) float64 {
	au := math.Abs(u)
	return spec.coreThickness*(1.0-0.45*au*au) + 0.004*au*au
}

// mswbDeckSwallowNotch returns the half-width of the swallowtail V-cutout at u in [-1, 1].
func mswbDeckSwallowNotch(spec mswbBoardSpec, u float64) float64 {
	if !spec.swallowtail || u > -0.74 {
		return 0
	}
	t := (-0.74 - u) / 0.26
	if t < 0 {
		return 0
	}
	if t > 1 {
		t = 1
	}
	outer := mswbDeckHalfWidth(spec, u)
	notch := outer * 0.68 * t
	if notch > outer-0.016 {
		notch = math.Max(0, outer-0.016)
	}
	return notch
}

// mswbAddBoard builds a complete multi-material snowboard (topsheet, accent stripe, sintered base, steel edges, stomp pad, optional bindings).
func mswbAddBoard(b *mswbBuckets, xf mswbTransform, spec mswbBoardSpec, topsheetMesh *mswbSubmesh, withBindings bool, stance string, rng *mswbRNG) {
	const stations = 34
	const edgeW = 0.008

	type station struct {
		u     float64
		z     float64
		yBot  float64
		yTop  float64
		hw    float64
		notch float64
	}
	st := make([]station, stations+1)
	for i := 0; i <= stations; i++ {
		u := -1.0 + 2.0*float64(i)/float64(stations)
		z := u * spec.length * 0.5
		yb := mswbDeckElevation(spec, u)
		th := mswbDeckThickness(spec, u)
		st[i] = station{
			u:     u,
			z:     z,
			yBot:  yb,
			yTop:  yb + th,
			hw:    mswbDeckHalfWidth(spec, u),
			notch: mswbDeckSwallowNotch(spec, u),
		}
	}

	// Build deck strips station-by-station.
	for i := 0; i < stations; i++ {
		s0, s1 := st[i], st[i+1]
		v0 := float32(i) / float32(stations)
		v1 := float32(i+1) / float32(stations)

		if s0.notch > 0 || s1.notch > 0 {
			// Split swallowtail left and right fins.
			for _, side := range []float64{-1, 1} {
				in0, out0 := s0.notch, s0.hw
				in1, out1 := s1.notch, s1.hw
				if out0 <= in0+0.002 || out1 <= in1+0.002 {
					continue
				}
				var xL0, xR0, xL1, xR1 float64
				if side > 0 {
					xL0, xR0 = in0, out0
					xL1, xR1 = in1, out1
				} else {
					xL0, xR0 = -out0, -in0
					xL1, xR1 = -out1, -in1
				}
				// Topsheet fin
				topsheetMesh.addQuad(
					xf.point(xR0, s0.yTop, s0.z),
					xf.point(xL0, s0.yTop, s0.z),
					xf.point(xL1, s1.yTop, s1.z),
					xf.point(xR1, s1.yTop, s1.z),
					1, v0, 0, v1,
				)
				// Base fin
				b.base.addQuad(
					xf.point(xL0, s0.yBot, s0.z),
					xf.point(xR0, s0.yBot, s0.z),
					xf.point(xR1, s1.yBot, s1.z),
					xf.point(xL1, s1.yBot, s1.z),
					1, v0, 0, v1,
				)
				// Outer steel edge wall
				if side > 0 {
					b.steel.addQuad(
						xf.point(xR1, s1.yBot, s1.z),
						xf.point(xR0, s0.yBot, s0.z),
						xf.point(xR0, s0.yTop, s0.z),
						xf.point(xR1, s1.yTop, s1.z),
						1, v0, 0, v1,
					)
					// Inner notch wall
					b.steel.addQuad(
						xf.point(xL0, s0.yBot, s0.z),
						xf.point(xL1, s1.yBot, s1.z),
						xf.point(xL1, s1.yTop, s1.z),
						xf.point(xL0, s0.yTop, s0.z),
						1, v0, 0, v1,
					)
				} else {
					b.steel.addQuad(
						xf.point(xL0, s0.yBot, s0.z),
						xf.point(xL1, s1.yBot, s1.z),
						xf.point(xL1, s1.yTop, s1.z),
						xf.point(xL0, s0.yTop, s0.z),
						1, v0, 0, v1,
					)
					// Inner notch wall
					b.steel.addQuad(
						xf.point(xR1, s1.yBot, s1.z),
						xf.point(xR0, s0.yBot, s0.z),
						xf.point(xR0, s0.yTop, s0.z),
						xf.point(xR1, s1.yTop, s1.z),
						1, v0, 0, v1,
					)
				}
			}
			continue
		}

		// Continuous deck segment: left edge bevel, topsheet, center accent stripe, right edge bevel.
		w0, w1 := s0.hw, s1.hw
		in0 := math.Max(w0*0.5, w0-edgeW)
		in1 := math.Max(w1*0.5, w1-edgeW)

		// Top deck surface
		topsheetMesh.addQuad(
			xf.point(in0, s0.yTop, s0.z),
			xf.point(-in0, s0.yTop, s0.z),
			xf.point(-in1, s1.yTop, s1.z),
			xf.point(in1, s1.yTop, s1.z),
			1, v0, 0, v1,
		)
		// Top steel edge rim (left & right)
		b.steel.addQuad(
			xf.point(-in0, s0.yTop, s0.z),
			xf.point(-w0, s0.yTop-0.001, s0.z),
			xf.point(-w1, s1.yTop-0.001, s1.z),
			xf.point(-in1, s1.yTop, s1.z),
			1, v0, 0, v1,
		)
		b.steel.addQuad(
			xf.point(w0, s0.yTop-0.001, s0.z),
			xf.point(in0, s0.yTop, s0.z),
			xf.point(in1, s1.yTop, s1.z),
			xf.point(w1, s1.yTop-0.001, s1.z),
			1, v0, 0, v1,
		)

		// Sintered P-Tex base
		b.base.addQuad(
			xf.point(-w0, s0.yBot, s0.z),
			xf.point(w0, s0.yBot, s0.z),
			xf.point(w1, s1.yBot, s1.z),
			xf.point(-w1, s1.yBot, s1.z),
			1, v0, 0, v1,
		)

		// Sidewall steel edges (+X and -X)
		b.steel.addQuad(
			xf.point(w1, s1.yBot, s1.z),
			xf.point(w0, s0.yBot, s0.z),
			xf.point(w0, s0.yTop-0.001, s0.z),
			xf.point(w1, s1.yTop-0.001, s1.z),
			1, v0, 0, v1,
		)
		b.steel.addQuad(
			xf.point(-w0, s0.yBot, s0.z),
			xf.point(-w1, s1.yBot, s1.z),
			xf.point(-w1, s1.yTop-0.001, s1.z),
			xf.point(-w0, s0.yTop-0.001, s0.z),
			1, v0, 0, v1,
		)

		// Raised topsheet graphic accent stripe along the nose & tail sections
		if (s0.u > 0.36 && s1.u < 0.86) || (s0.u > -0.82 && s1.u < -0.42 && !spec.swallowtail) {
			aw0 := in0 * 0.42
			aw1 := in1 * 0.42
			lift := 0.0012
			b.accent.addQuad(
				xf.point(aw0, s0.yTop+lift, s0.z),
				xf.point(-aw0, s0.yTop+lift, s0.z),
				xf.point(-aw1, s1.yTop+lift, s1.z),
				xf.point(aw1, s1.yTop+lift, s1.z),
				1, v0, 0, v1,
			)
		}
	}

	// Cap nose end (station = stations)
	sn := st[stations]
	b.steel.addQuad(
		xf.point(-sn.hw, sn.yBot, sn.z),
		xf.point(sn.hw, sn.yBot, sn.z),
		xf.point(sn.hw, sn.yTop, sn.z),
		xf.point(-sn.hw, sn.yTop, sn.z),
		0, 0, 1, 1,
	)

	// Cap tail end (station = 0)
	s0 := st[0]
	if s0.notch > 0 {
		for _, side := range []float64{-1, 1} {
			var xL, xR float64
			if side > 0 {
				xL, xR = s0.notch, s0.hw
			} else {
				xL, xR = -s0.hw, -s0.notch
			}
			b.steel.addQuad(
				xf.point(xR, s0.yBot, s0.z),
				xf.point(xL, s0.yBot, s0.z),
				xf.point(xL, s0.yTop, s0.z),
				xf.point(xR, s0.yTop, s0.z),
				0, 0, 1, 1,
			)
		}
	} else {
		b.steel.addQuad(
			xf.point(s0.hw, s0.yBot, s0.z),
			xf.point(-s0.hw, s0.yBot, s0.z),
			xf.point(-s0.hw, s0.yTop, s0.z),
			xf.point(s0.hw, s0.yTop, s0.z),
			0, 0, 1, 1,
		)
	}

	// Stomp pad between center and rear binding (small grippy rubber nubs)
	stompZ := spec.setback - 0.11
	stompU := stompZ / (spec.length * 0.5)
	stompY := mswbDeckElevation(spec, stompU) + mswbDeckThickness(spec, stompU)
	mswbAddBox(b.rubber, xf, 0, stompY+0.0025, stompZ, 0.10, 0.005, 0.085)
	for ix := -1; ix <= 1; ix++ {
		for iz := -1; iz <= 1; iz++ {
			mswbAddBox(b.accent, xf, float64(ix)*0.028, stompY+0.0065, stompZ+float64(iz)*0.024, 0.012, 0.004, 0.012)
		}
	}

	if !withBindings {
		return
	}

	// Compute binding placement & stance angles.
	halfStance := 0.265
	if spec.kind == mswbKindAlpine {
		halfStance = 0.245
	}
	frontZ := spec.setback + halfStance
	rearZ := spec.setback - halfStance

	var frontDeg, rearDeg float64
	if spec.kind == mswbKindAlpine {
		switch stance {
		case "goofy":
			frontDeg, rearDeg = -48, -42
		case "regular":
			frontDeg, rearDeg = 48, 42
		default: // duck
			frontDeg, rearDeg = 45, 39
		}
	} else {
		switch stance {
		case "regular":
			frontDeg, rearDeg = 18, 3
		case "goofy":
			frontDeg, rearDeg = -18, -3
		default: // duck
			frontDeg, rearDeg = 15, -15
		}
	}

	// Small deterministic micro-jitter if rng is provided (<= 0.5 deg) so seeds remain stable.
	_ = rng

	for idx, bz := range []float64{frontZ, rearZ} {
		angDeg := frontDeg
		if idx == 1 {
			angDeg = rearDeg
		}
		bu := bz / (spec.length * 0.5)
		by := mswbDeckElevation(spec, bu) + mswbDeckThickness(spec, bu)
		// Local slope pitch along Z
		du := 0.02
		yPrev := mswbDeckElevation(spec, bu-du)
		yNext := mswbDeckElevation(spec, bu+du)
		slope := math.Atan2(yNext-yPrev, 2.0*du*spec.length*0.5)

		bxf := xf.then(mswbTranslate(0, by, bz)).then(mswbRotX(-slope)).then(mswbRotY(angDeg * math.Pi / 180.0))
		if spec.kind == mswbKindAlpine {
			mswbAddPlateBinding(b, bxf)
		} else {
			mswbAddStrapBinding(b, bxf)
		}
	}
}

// mswbAddStrapBinding builds a modern molded highback strap binding aligned with toe along +X and heel along -X.
func mswbAddStrapBinding(b *mswbBuckets, xf mswbTransform) {
	// Baseplate tray
	mswbAddBox(b.binding, xf, 0, 0.010, 0, 0.235, 0.018, 0.125)
	// Circular mounting disc + 4 stainless screws
	mswbAddCylinderY(b.steel, xf, 0, 0.018, 0.024, 0, 0.044, 0.044, 12)
	for _, sx := range []float64{-0.020, 0.020} {
		for _, sz := range []float64{-0.020, 0.020} {
			mswbAddCylinderY(b.binding, xf, sx, 0.024, 0.027, sz, 0.005, 0.005, 6)
		}
	}

	// Side chassis rails (left/right along Z)
	for _, side := range []float64{-1, 1} {
		mswbAddBox(b.binding, xf, -0.01, 0.042, side*0.062, 0.21, 0.052, 0.014)
	}

	// Curved heelcup wrapping behind -X
	mswbAddBox(b.binding, xf, -0.115, 0.048, 0, 0.018, 0.056, 0.132)

	// Contoured forward-leaning highback (3 stacked angled panels for sculpted silhouette)
	hb1 := xf.then(mswbTranslate(-0.112, 0.095, 0)).then(mswbRotZ(-0.16))
	mswbAddBox(b.binding, hb1, 0, 0, 0, 0.016, 0.085, 0.124)
	hb2 := xf.then(mswbTranslate(-0.098, 0.170, 0)).then(mswbRotZ(-0.22))
	mswbAddBox(b.binding, hb2, 0, 0, 0, 0.014, 0.085, 0.112)
	// Highback accent padding & forward-lean adjuster block
	mswbAddBox(b.accent, hb2, 0.008, 0.005, 0, 0.006, 0.065, 0.086)
	mswbAddBox(b.steel, hb1, -0.010, -0.015, 0, 0.008, 0.028, 0.026)

	// Arched ankle strap bridging across Z at mid-foot
	const strapSegs = 6
	for i := 0; i < strapSegs; i++ {
		t0 := -1.0 + 2.0*float64(i)/float64(strapSegs)
		t1 := -1.0 + 2.0*float64(i+1)/float64(strapSegs)
		z0, z1 := t0*0.064, t1*0.064
		y0 := 0.055 + 0.068*(1.0-t0*t0)
		y1 := 0.055 + 0.068*(1.0-t1*t1)
		mswbAddBeamBetween(b.binding, xf, [3]float64{-0.015, y0, z0}, [3]float64{-0.015, y1, z1}, 0.048, 0.014)
	}
	// Ankle strap aluminum ratchet buckle
	mswbAddBox(b.steel, xf, -0.015, 0.098, 0.052, 0.036, 0.016, 0.026)

	// Toe cap strap bridging across Z near +X toe
	for i := 0; i < 4; i++ {
		t0 := -1.0 + 2.0*float64(i)/4.0
		t1 := -1.0 + 2.0*float64(i+1)/4.0
		z0, z1 := t0*0.060, t1*0.060
		y0 := 0.036 + 0.040*(1.0-t0*t0)
		y1 := 0.036 + 0.040*(1.0-t1*t1)
		mswbAddBeamBetween(b.binding, xf, [3]float64{0.085, y0, z0}, [3]float64{0.085, y1, z1}, 0.030, 0.011)
	}
	// Toe ratchet buckle
	mswbAddBox(b.steel, xf, 0.085, 0.060, 0.050, 0.028, 0.012, 0.022)
}

// mswbAddPlateBinding builds a step-in alpine carving plate binding.
func mswbAddPlateBinding(b *mswbBuckets, xf mswbTransform) {
	// Canting riser block
	mswbAddBox(b.binding, xf, 0, 0.012, 0, 0.22, 0.022, 0.105)
	// Machined aluminum chassis plate
	mswbAddBox(b.steel, xf, 0, 0.028, 0, 0.235, 0.012, 0.098)
	// Center disc & bolts
	mswbAddCylinderY(b.binding, xf, 0, 0.034, 0.040, 0, 0.040, 0.040, 12)
	// Rear step-in heel block
	mswbAddBox(b.binding, xf, -0.095, 0.050, 0, 0.048, 0.038, 0.090)
	mswbAddBox(b.steel, xf, -0.105, 0.068, 0, 0.022, 0.026, 0.076)
	// Front toe block & steel bail clip lever
	mswbAddBox(b.binding, xf, 0.095, 0.048, 0, 0.046, 0.032, 0.090)
	mswbAddBeamBetween(b.steel, xf, [3]float64{0.092, 0.058, -0.044}, [3]float64{0.118, 0.092, -0.034}, 0.008, 0.008)
	mswbAddBeamBetween(b.steel, xf, [3]float64{0.092, 0.058, 0.044}, [3]float64{0.118, 0.092, 0.034}, 0.008, 0.008)
	mswbAddBeamBetween(b.steel, xf, [3]float64{0.118, 0.092, -0.034}, [3]float64{0.118, 0.092, 0.034}, 0.009, 0.009)
	mswbAddBox(b.accent, xf, 0.122, 0.096, 0, 0.016, 0.022, 0.048)
}

// -----------------------------------------------------------------------------
// Preset builders: rack, rail, boots
// -----------------------------------------------------------------------------

func mswbBuildRack(b *mswbBuckets, opts mswbOptions, rng *mswbRNG) {
	n := opts.Boards
	slotSpacing := 0.36
	rackWidth := float64(n)*slotSpacing + 0.36
	halfW := rackWidth * 0.5
	rackH := 1.18
	skidDepth := 0.72
	beamThick := 0.085

	id := mswbIdentity()

	// Left and right timber A-frame end trestles
	for _, side := range []float64{-1, 1} {
		x := side * (halfW - beamThick*0.6)
		// Base skid grounded at y=0
		mswbAddBox(b.wood, id, x, beamThick*0.5, 0, beamThick, beamThick, skidDepth)
		// Rubber snow feet pads under skids
		for _, fz := range []float64{-skidDepth * 0.40, skidDepth * 0.40} {
			mswbAddBox(b.rubber, id, x, 0.012, fz, beamThick*1.08, 0.024, 0.10)
		}
		// Front and rear angled A-frame posts meeting at the top cap
		mswbAddBeamBetween(b.wood, id, [3]float64{x, beamThick, -skidDepth * 0.36}, [3]float64{x, rackH, -0.06}, beamThick*0.85, beamThick*0.85)
		mswbAddBeamBetween(b.wood, id, [3]float64{x, beamThick, skidDepth * 0.36}, [3]float64{x, rackH, -0.06}, beamThick*0.85, beamThick*0.85)
		// Mid horizontal brace
		mswbAddBox(b.wood, id, x, rackH*0.46, 0.0, beamThick*0.75, beamThick*0.72, skidDepth*0.52)
		// Steel gusset bolts
		mswbAddBox(b.steel, id, x, rackH-0.05, -0.06, beamThick*1.12, 0.05, 0.09)
	}

	// Lower horizontal board heel-rest rail & rubberized tray
	mswbAddBox(b.wood, id, 0, 0.09, 0.14, rackWidth, 0.075, 0.16)
	mswbAddBox(b.rubber, id, 0, 0.132, 0.14, rackWidth-0.14, 0.014, 0.12)

	// Upper horizontal lean rail with notched dividers
	mswbAddBox(b.wood, id, 0, rackH-0.06, -0.06, rackWidth, 0.085, 0.095)
	mswbAddBox(b.rubber, id, 0, rackH-0.06, -0.008, rackWidth-0.14, 0.065, 0.016)

	// Divider pegs between each board slot
	for i := 0; i <= n; i++ {
		px := -float64(n)*slotSpacing*0.5 + float64(i)*slotSpacing
		mswbAddCylinderY(b.rubber, id.then(mswbTranslate(px, rackH-0.06, 0.04)).then(mswbRotX(math.Pi*0.5)), 0, -0.05, 0.06, 0, 0.014, 0.012, 8)
	}

	// Place upright snowboards in each slot, varying silhouettes and colorways
	kinds := []mswbBoardKind{mswbKindFreestyle, mswbKindPowder, mswbKindAlpine}
	topMeshes := []*mswbSubmesh{b.topsheet, b.topsheetAlt, b.accent}
	for i := 0; i < n; i++ {
		sx := -float64(n-1)*slotSpacing*0.5 + float64(i)*slotSpacing
		kind := kinds[(i+int(opts.Seed&0x7))%len(kinds)]
		spec := mswbSpecForKind(kind)
		topMesh := topMeshes[i%len(topMeshes)]

		leanDeg := 12.5 + rng.rangeFloat(-1.8, 1.8)
		yawDeg := rng.rangeFloat(-4.0, 4.0)
		// Stand board upright: local +Z (nose) points upward (+Y), base faces -Z (toward rail), topsheet faces +Z (front).
		// Start by rotating -90 deg around X so +Z becomes +Y and +Y becomes -Z, then rotate 180 deg around Y so topsheet faces +Z.
		boardXF := mswbTranslate(sx, spec.length*0.5+0.135, 0.11).
			then(mswbRotY(yawDeg * math.Pi / 180.0)).
			then(mswbRotX(-leanDeg * math.Pi / 180.0)).
			then(mswbRotX(-math.Pi * 0.5)).
			then(mswbRotY(math.Pi))

		mswbAddBoard(b, boardXF, spec, topMesh, opts.Bindings, opts.Stance, rng)
	}
}

func mswbBuildRail(b *mswbBuckets, opts mswbOptions, rng *mswbRNG) {
	id := mswbIdentity()
	span := 3.4
	railH := 0.58
	archRise := 0.24
	barW := 0.11
	barH := 0.055

	// Packed snow mound base beneath the grind rail
	const snowSegs = 18
	for i := 0; i < snowSegs; i++ {
		u0 := -1.0 + 2.0*float64(i)/float64(snowSegs)
		u1 := -1.0 + 2.0*float64(i+1)/float64(snowSegs)
		z0, z1 := u0*(span*0.58), u1*(span*0.58)
		h0 := 0.10 + 0.08*math.Cos(u0*math.Pi*0.5)
		h1 := 0.10 + 0.08*math.Cos(u1*math.Pi*0.5)
		w0 := 0.72 + 0.16*math.Cos(u0*math.Pi*0.5)
		w1 := 0.72 + 0.16*math.Cos(u1*math.Pi*0.5)
		// Top ridge of snow mound
		b.snow.addQuad(
			id.point(w0*0.45, h0, z0),
			id.point(-w0*0.45, h0, z0),
			id.point(-w1*0.45, h1, z1),
			id.point(w1*0.45, h1, z1),
			1, 0, 0, 1,
		)
		// Sloped side skirts down to y=0
		b.snow.addQuad(
			id.point(w0, 0, z0),
			id.point(w0*0.45, h0, z0),
			id.point(w1*0.45, h1, z1),
			id.point(w1, 0, z1),
			1, 0, 0, 1,
		)
		b.snow.addQuad(
			id.point(-w0*0.45, h0, z0),
			id.point(-w0, 0, z0),
			id.point(-w1, 0, z1),
			id.point(-w1*0.45, h1, z1),
			1, 0, 0, 1,
		)
		// Bottom cap
		b.snow.addQuad(
			id.point(-w0, 0, z0),
			id.point(w0, 0, z0),
			id.point(w1, 0, z1),
			id.point(-w1, 0, z1),
			0, 0, 1, 1,
		)
		// Snow faces at the two ends
		if i == 0 {
			b.snow.addQuad(id.point(w0, 0, z0), id.point(-w0, 0, z0), id.point(-w0*0.45, h0, z0), id.point(w0*0.45, h0, z0), 0, 0, 1, 1)
		} else if i == snowSegs-1 {
			b.snow.addQuad(id.point(-w1, 0, z1), id.point(w1, 0, z1), id.point(w1*0.45, h1, z1), id.point(-w1*0.45, h1, z1), 0, 0, 1, 1)
		}
	}

	// Arched rainbow flat-bar grind rail beam
	const railSegs = 20
	railYAt := func(u float64) float64 {
		return railH + archRise*math.Cos(u*math.Pi*0.5)
	}
	for i := 0; i < railSegs; i++ {
		u0 := -1.0 + 2.0*float64(i)/float64(railSegs)
		u1 := -1.0 + 2.0*float64(i+1)/float64(railSegs)
		z0, z1 := u0*span*0.5, u1*span*0.5
		y0, y1 := railYAt(u0), railYAt(u1)
		mswbAddBeamBetween(b.rail, id, [3]float64{0, y0, z0}, [3]float64{0, y1, z1}, barW, barH)
		// Polished steel top grind strip (scratched bare steel from board edges)
		mswbAddBeamBetween(b.steel, id, [3]float64{0, y0 + barH*0.52, z0}, [3]float64{0, y1 + barH*0.52, z1}, barW*0.86, 0.008)
	}

	// 3 welded steel support legs with wide T-foot base plates & gussets
	for _, lu := range []float64{-0.82, 0.0, 0.82} {
		lz := lu * span * 0.5
		ly := railYAt(lu)
		// Vertical steel post, on its foot
		mswbAddBox(b.rail, id, 0, ly*0.5+0.002, lz, 0.065, ly-0.004, 0.065)
		// Wide steel T-foot plate, just clear of the underside of the snow it is buried in
		mswbAddBox(b.steel, id, 0, 0.016, lz, 0.56, 0.028, 0.14)
		// Diagonal stability gussets
		mswbAddBeamBetween(b.rail, id, [3]float64{-0.22, 0.03, lz}, [3]float64{0, ly * 0.45, lz}, 0.04, 0.04)
		mswbAddBeamBetween(b.rail, id, [3]float64{0.22, 0.03, lz}, [3]float64{0, ly * 0.45, lz}, 0.04, 0.04)
	}

	// Leaning freestyle snowboard propped against the side of the rail
	spec := mswbSpecForKind(mswbKindFreestyle)
	leanYaw := (14.0 + rng.rangeFloat(-4.0, 4.0)) * math.Pi / 180.0
	leanTilt := (24.0 + rng.rangeFloat(-2.0, 2.0)) * math.Pi / 180.0
	boardXF := mswbTranslate(0.46, spec.length*0.46, 0.18).
		then(mswbRotY(leanYaw)).
		then(mswbRotZ(leanTilt)).
		then(mswbRotX(-math.Pi * 0.5)).
		then(mswbRotY(math.Pi * 0.5))
	mswbAddBoard(b, boardXF, spec, b.topsheet, opts.Bindings, opts.Stance, rng)
}

func mswbBuildBoots(b *mswbBuckets, opts mswbOptions, rng *mswbRNG) {
	id := mswbIdentity()
	// Grounded freestyle snowboard
	spec := mswbSpecForKind(mswbKindFreestyle)
	mswbAddBoard(b, id, spec, b.topsheet, opts.Bindings, opts.Stance, rng)

	// Pair of winter snowboard boots standing next to the deck
	leftBootXF := mswbTranslate(0.36, 0, 0.15).then(mswbRotY(-0.18 + rng.rangeFloat(-0.05, 0.05)))
	rightBootXF := mswbTranslate(0.38, 0, -0.16).then(mswbRotY(0.14 + rng.rangeFloat(-0.05, 0.05)))
	mswbAddBoot(b, leftBootXF)
	mswbAddBoot(b, rightBootXF)

	// Ski goggles resting on the snowboard deck center
	deckY := mswbDeckElevation(spec, 0) + mswbDeckThickness(spec, 0)
	goggleXF := mswbTranslate(0, deckY+0.042, 0.04).then(mswbRotY(0.28 + rng.rangeFloat(-0.1, 0.1)))
	mswbAddGoggles(b, goggleXF)
}

// mswbAddBoot builds a lace-up winter snowboard boot grounded at y=0, facing +X.
func mswbAddBoot(b *mswbBuckets, xf mswbTransform) {
	// Lugged rubber outsole
	mswbAddBox(b.rubber, xf, 0.01, 0.018, 0, 0.29, 0.032, 0.112)
	// Tread lugs along bottom
	for i := -3; i <= 3; i++ {
		mswbAddBox(b.rubber, xf, 0.01+float64(i)*0.038, 0.004, 0, 0.020, 0.008, 0.108)
	}
	// Heel counter & lower vamp
	mswbAddBox(b.binding, xf, -0.02, 0.068, 0, 0.24, 0.074, 0.106)
	// Rounded toe box & rubber bumper cap
	mswbAddBox(b.binding, xf, 0.10, 0.058, 0, 0.085, 0.056, 0.098)
	mswbAddBox(b.rubber, xf, 0.135, 0.044, 0, 0.036, 0.036, 0.096)
	// Upper ankle cuff (slightly leaned forward)
	cuffXF := xf.then(mswbTranslate(-0.045, 0.185, 0)).then(mswbRotZ(-0.10))
	mswbAddBox(b.binding, cuffXF, 0, 0, 0, 0.135, 0.195, 0.104)
	// Padded collar trim at top of boot
	mswbAddBox(b.accent, cuffXF, -0.004, 0.095, 0, 0.142, 0.032, 0.110)
	// Cushioned tongue protruding slightly in front of cuff
	mswbAddBox(b.binding, cuffXF, 0.062, 0.008, 0, 0.032, 0.185, 0.072)
	// Speed-lace eyelets and criss-cross lace bars up the front
	for i := 0; i < 4; i++ {
		ly := 0.095 + float64(i)*0.042
		lx := 0.052 - float64(i)*0.008
		for _, side := range []float64{-1, 1} {
			mswbAddCylinderY(b.steel, xf, lx, ly-0.006, ly+0.006, side*0.042, 0.006, 0.006, 6)
		}
		mswbAddBeamBetween(b.accent, xf, [3]float64{lx + 0.010, ly, -0.040}, [3]float64{lx + 0.010, ly + 0.014, 0.040}, 0.006, 0.006)
		mswbAddBeamBetween(b.accent, xf, [3]float64{lx + 0.010, ly + 0.014, -0.040}, [3]float64{lx + 0.010, ly, 0.040}, 0.006, 0.006)
	}
}

// mswbAddGoggles builds curved panoramic ski goggles with mirrored lens and elastic strap.
func mswbAddGoggles(b *mswbBuckets, xf mswbTransform) {
	// Curved visor frame and mirrored lens built from 5 angled arc segments
	const segs = 5
	radius := 0.095
	for i := 0; i < segs; i++ {
		a0 := (-0.75 + 1.50*float64(i)/float64(segs))
		a1 := (-0.75 + 1.50*float64(i+1)/float64(segs))
		x0, z0 := radius*math.Sin(a0), radius*math.Cos(a0)-radius
		x1, z1 := radius*math.Sin(a1), radius*math.Cos(a1)-radius
		// Outer frame
		mswbAddBeamBetween(b.binding, xf, [3]float64{x0, 0, z0}, [3]float64{x1, 0, z1}, 0.074, 0.022)
		// Mirrored panoramic lens slightly proud of frame
		mswbAddBeamBetween(b.accent, xf, [3]float64{x0, 0, z0 + 0.008}, [3]float64{x1, 0, z1 + 0.008}, 0.060, 0.010)
	}
	// Elastic wrap-around head strap looping behind the goggles
	const strapSegs = 8
	for i := 0; i < strapSegs; i++ {
		t0 := float64(i) / float64(strapSegs)
		t1 := float64(i+1) / float64(strapSegs)
		a0 := 0.75 + (2.0*math.Pi-1.50)*t0
		a1 := 0.75 + (2.0*math.Pi-1.50)*t1
		x0, z0 := radius*math.Sin(a0), radius*math.Cos(a0)-radius
		x1, z1 := radius*math.Sin(a1), radius*math.Cos(a1)-radius
		mswbAddBeamBetween(b.rubber, xf, [3]float64{x0, 0, z0}, [3]float64{x1, 0, z1}, 0.032, 0.006)
	}
}

// -----------------------------------------------------------------------------
// Scene assembly, grounding, scaling, and GLB export
// -----------------------------------------------------------------------------

func mswbBuildScene(opts mswbOptions) (*scenemodel.Built, mswbReport, error) {
	rng := mswbNewRNG(opts.Seed)
	b := mswbNewBuckets()

	switch opts.Preset {
	case "freestyle":
		mswbAddBoard(b, mswbIdentity(), mswbSpecForKind(mswbKindFreestyle), b.topsheet, opts.Bindings, opts.Stance, rng)
	case "powder":
		mswbAddBoard(b, mswbIdentity(), mswbSpecForKind(mswbKindPowder), b.topsheet, opts.Bindings, opts.Stance, rng)
	case "alpine":
		mswbAddBoard(b, mswbIdentity(), mswbSpecForKind(mswbKindAlpine), b.topsheet, opts.Bindings, opts.Stance, rng)
	case "rack":
		mswbBuildRack(b, opts, rng)
	case "rail":
		mswbBuildRail(b, opts, rng)
	case "boots":
		mswbBuildBoots(b, opts, rng)
	default:
		return nil, mswbReport{}, fmt.Errorf("gen mesh snowboard: unknown style %q", opts.Preset)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range b.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		scale := float32(opts.Scale)
		shiftY := float32(minY)
		for _, sub := range b.all() {
			for i := range sub.positions {
				p := sub.positions[i]
				sub.positions[i] = math3d.Vec3{
					X: p.X * scale,
					Y: (p.Y - shiftY) * scale,
					Z: p.Z * scale,
				}
			}
		}
	}

	pal := mswbThemePalette(opts.Theme)
	makeMat := func(name string, rgb [3]float32, rough, metal float32) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	type mswbSpecMat struct {
		mesh *mswbSubmesh
		mat  scenemodel.Material
	}
	specs := []mswbSpecMat{
		{b.topsheet, makeMat("snowboard_topsheet", pal.topsheet, pal.topRough, 0.08)},
		{b.topsheetAlt, makeMat("snowboard_topsheet_alt", pal.topsheetAlt, pal.topRough, 0.08)},
		{b.accent, makeMat("snowboard_accent", pal.accent, 0.22, 0.25)},
		{b.base, makeMat("snowboard_base", pal.base, 0.28, 0.05)},
		{b.steel, makeMat("snowboard_steel", pal.steel, 0.20, 0.92)},
		{b.binding, makeMat("snowboard_binding", pal.binding, 0.52, 0.06)},
		{b.wood, makeMat("snowboard_wood", pal.wood, 0.78, 0.0)},
		{b.rail, makeMat("snowboard_rail", pal.rail, 0.34, 0.72)},
		{b.rubber, makeMat("snowboard_rubber", pal.rubber, 0.88, 0.0)},
		{b.snow, makeMat("snowboard_snow", pal.snow, 0.86, 0.0)},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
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
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("snowboard")
	if err := root.AddChild(node); err != nil {
		return nil, mswbReport{}, fmt.Errorf("gen mesh snowboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"snowboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "snowboard",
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

	rep := mswbReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Bindings:  opts.Bindings,
		Boards:    opts.Boards,
		Stance:    opts.Stance,
		Theme:     opts.Theme,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mswbCleanVec3(bMin),
		BoundsMax: mswbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mswbWriteGLB(outPath string, opts mswbOptions) (mswbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mswbReport{}, errors.New("gen mesh snowboard: output path is required")
	}
	built, rep, err := mswbBuildScene(opts)
	if err != nil {
		return mswbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mswbReport{}, fmt.Errorf("gen mesh snowboard: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mswbReport{}, fmt.Errorf("gen mesh snowboard: mkdir: %w", err)
	}
	if err := mswbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mswbReport{}, fmt.Errorf("gen mesh snowboard: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mswbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsnowboard-*.tmp")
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

func mswbCleanVec3(v [3]float64) [3]float64 {
	clean := func(x float64) float64 {
		r := math.Round(x*1e6) / 1e6
		if r == 0 {
			return 0
		}
		return r
	}
	return [3]float64{clean(v[0]), clean(v[1]), clean(v[2])}
}
