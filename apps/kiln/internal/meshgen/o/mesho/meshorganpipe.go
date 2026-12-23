package mesho

import (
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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	morgpDefaultStyle = "cathedral"
	morgpDefaultSeed  = int64(1)
	morgpMinWidth     = 1.5
	morgpMaxWidth     = 12.0
	morgpMinDepth     = 0.8
	morgpMaxDepth     = 6.0
	morgpMinHeight    = 2.2
	morgpMaxHeight    = 14.0
)

var MeshorganpipeCommand = &clikit.Command{
	Name:    "meshorganpipe",
	Summary: "Generate procedural cathedral, gothic, and steam-calliope pipe organ GLBs",
	Define:  morgpDefine,
}

type morgpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Bench  bool
	Lit    bool
	Seed   int64
}

type morgpReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Bench       bool       `json:"bench"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type morgpResult struct {
	clikit.Result
	morgpReport
}

func morgpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		bench   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", morgpDefaultStyle, "organ `style`: cathedral, gothic, or calliope")
	fs.Float64Var(&width, "width", 0, "overall organ `width` in meters (0 = style default, or 1.5..12.0)")
	fs.Float64Var(&depth, "depth", 0, "overall organ `depth` in meters (0 = style default, or 0.8..6.0)")
	fs.Float64Var(&height, "height", 0, "overall organ `height` in meters (0 = style default, or 2.2..14.0)")
	fs.BoolVar(&bench, "bench", true, "include organist bench and radiating wooden pedalboard in front of console")
	fs.BoolVar(&lit, "lit", true, "include glowing music-desk candelabra, brass lamps, or steam-gauge lights")
	fs.Int64Var(&seed, "seed", morgpDefaultSeed, "deterministic PRNG `seed` for stop pulls, candle heights, and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh organpipe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh organpipe needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !morgpValidStyle(styleNorm) {
			return clikit.Usagef("-style must be cathedral, gothic, or calliope, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < morgpMinWidth || width > morgpMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%v, %v], got %v", morgpMinWidth, morgpMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < morgpMinDepth || depth > morgpMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%v, %v], got %v", morgpMinDepth, morgpMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < morgpMinHeight || height > morgpMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%v, %v], got %v", morgpMinHeight, morgpMaxHeight, height)
		}

		opts := morgpOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Bench:  bench,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := morgpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := morgpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshorganpipe"},
			morgpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, bench=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Bench, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func morgpValidStyle(style string) bool {
	switch style {
	case "cathedral", "gothic", "calliope":
		return true
	default:
		return false
	}
}

func morgpDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "gothic":
		return 4.10, 1.80, 6.80
	case "calliope":
		return 3.80, 1.90, 5.10
	default: // cathedral
		return 4.40, 1.85, 6.40
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type morgpRNG struct {
	state uint64
}

func morgpNewRNG(seed int64) *morgpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &morgpRNG{state: s}
}

func (r *morgpRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *morgpRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *morgpRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette & Slots
// -----------------------------------------------------------------------------

type morgpMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

type morgpSlot struct {
	spec morgpMatSpec
	mesh *morgpMesh
}

type morgpParts struct {
	oak       *morgpMesh
	ebony     *morgpMesh
	crimson   *morgpMesh
	gold      *morgpMesh
	pewter    *morgpMesh
	bronze    *morgpMesh
	brass     *morgpMesh
	copper    *morgpMesh
	iron      *morgpMesh
	ivory     *morgpMesh
	parchment *morgpMesh
	velvet    *morgpMesh
	wax       *morgpMesh
	glow      *morgpMesh
}

func morgpNewParts() *morgpParts {
	return &morgpParts{
		oak:       &morgpMesh{},
		ebony:     &morgpMesh{},
		crimson:   &morgpMesh{},
		gold:      &morgpMesh{},
		pewter:    &morgpMesh{},
		bronze:    &morgpMesh{},
		brass:     &morgpMesh{},
		copper:    &morgpMesh{},
		iron:      &morgpMesh{},
		ivory:     &morgpMesh{},
		parchment: &morgpMesh{},
		velvet:    &morgpMesh{},
		wax:       &morgpMesh{},
		glow:      &morgpMesh{},
	}
}

func (p *morgpParts) slots() []morgpSlot {
	return []morgpSlot{
		{
			spec: morgpMatSpec{
				name:      "carved_oak",
				color:     math3d.Vec4{X: 0.42, Y: 0.25, Z: 0.13, W: 1},
				roughness: 0.64,
				metallic:  0.0,
			},
			mesh: p.oak,
		},
		{
			spec: morgpMatSpec{
				name:      "dark_ebony",
				color:     math3d.Vec4{X: 0.12, Y: 0.10, Z: 0.11, W: 1},
				roughness: 0.56,
				metallic:  0.02,
			},
			mesh: p.ebony,
		},
		{
			spec: morgpMatSpec{
				name:      "crimson_lacquer",
				color:     math3d.Vec4{X: 0.54, Y: 0.10, Z: 0.09, W: 1},
				roughness: 0.40,
				metallic:  0.18,
			},
			mesh: p.crimson,
		},
		{
			spec: morgpMatSpec{
				name:      "gilded_gold",
				color:     math3d.Vec4{X: 0.85, Y: 0.67, Z: 0.24, W: 1},
				roughness: 0.24,
				metallic:  0.93,
			},
			mesh: p.gold,
		},
		{
			spec: morgpMatSpec{
				name:      "polished_pewter",
				color:     math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.80, W: 1},
				roughness: 0.22,
				metallic:  0.91,
			},
			mesh: p.pewter,
		},
		{
			spec: morgpMatSpec{
				name:      "tarnished_bronze",
				color:     math3d.Vec4{X: 0.36, Y: 0.29, Z: 0.21, W: 1},
				roughness: 0.44,
				metallic:  0.85,
			},
			mesh: p.bronze,
		},
		{
			spec: morgpMatSpec{
				name:      "burnished_brass",
				color:     math3d.Vec4{X: 0.81, Y: 0.63, Z: 0.22, W: 1},
				roughness: 0.24,
				metallic:  0.93,
			},
			mesh: p.brass,
		},
		{
			spec: morgpMatSpec{
				name:      "hammered_copper",
				color:     math3d.Vec4{X: 0.69, Y: 0.34, Z: 0.19, W: 1},
				roughness: 0.34,
				metallic:  0.88,
			},
			mesh: p.copper,
		},
		{
			spec: morgpMatSpec{
				name:      "wrought_iron",
				color:     math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1},
				roughness: 0.48,
				metallic:  0.86,
			},
			mesh: p.iron,
		},
		{
			spec: morgpMatSpec{
				name:      "ivory_keys",
				color:     math3d.Vec4{X: 0.93, Y: 0.90, Z: 0.82, W: 1},
				roughness: 0.34,
				metallic:  0.0,
			},
			mesh: p.ivory,
		},
		{
			spec: morgpMatSpec{
				name:      "sheet_parchment",
				color:     math3d.Vec4{X: 0.90, Y: 0.84, Z: 0.69, W: 1},
				roughness: 0.82,
				metallic:  0.0,
			},
			mesh: p.parchment,
		},
		{
			spec: morgpMatSpec{
				name:      "velvet_cushion",
				color:     math3d.Vec4{X: 0.44, Y: 0.08, Z: 0.12, W: 1},
				roughness: 0.86,
				metallic:  0.0,
			},
			mesh: p.velvet,
		},
		{
			spec: morgpMatSpec{
				name:      "beeswax_candle",
				color:     math3d.Vec4{X: 0.91, Y: 0.86, Z: 0.72, W: 1},
				roughness: 0.50,
				metallic:  0.0,
			},
			mesh: p.wax,
		},
		{
			spec: morgpMatSpec{
				name:      "warm_lamp_glow",
				color:     math3d.Vec4{X: 1.00, Y: 0.76, Z: 0.30, W: 1},
				roughness: 0.20,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.85, Y: 1.65, Z: 0.42},
			},
			mesh: p.glow,
		},
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder Primitives
// -----------------------------------------------------------------------------

type morgpMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *morgpMesh) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, morgpNormalize(n))
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *morgpMesh) addTri(a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	n := morgpNormalize(morgpCross(morgpSub(b, a), morgpSub(c, a)))
	i0 := m.addVert(a, n, ua.X, ua.Y)
	i1 := m.addVert(b, n, ub.X, ub.Y)
	i2 := m.addVert(c, n, uc.X, uc.Y)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *morgpMesh) addQuad(a, b, c, d math3d.Vec3, uScale, vScale float32) {
	n := morgpNormalize(morgpCross(morgpSub(b, a), morgpSub(c, a)))
	i0 := m.addVert(a, n, 0, 0)
	i1 := m.addVert(b, n, uScale, 0)
	i2 := m.addVert(c, n, uScale, vScale)
	i3 := m.addVert(d, n, 0, vScale)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *morgpMesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	fx0, fy0, fz0 := float32(x0), float32(y0), float32(z0)
	fx1, fy1, fz1 := float32(x1), float32(y1), float32(z1)
	w, h, d := float32(x1-x0), float32(y1-y0), float32(z1-z0)

	// +Z front
	m.addQuad(
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		w, h,
	)
	// -Z back
	m.addQuad(
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		w, h,
	)
	// +X right
	m.addQuad(
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		d, h,
	)
	// -X left
	m.addQuad(
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		d, h,
	)
	// +Y top
	m.addQuad(
		math3d.Vec3{X: fx0, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz1},
		math3d.Vec3{X: fx1, Y: fy1, Z: fz0},
		math3d.Vec3{X: fx0, Y: fy1, Z: fz0},
		w, d,
	)
	// -Y bottom
	m.addQuad(
		math3d.Vec3{X: fx0, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz0},
		math3d.Vec3{X: fx1, Y: fy0, Z: fz1},
		math3d.Vec3{X: fx0, Y: fy0, Z: fz1},
		w, d,
	)
}

func (m *morgpMesh) addTaperedBox(bx0, bz0, bx1, bz1, y0, tx0, tz0, tx1, tz1, y1 float64) {
	if y1 <= y0 {
		return
	}
	b00 := math3d.Vec3{X: float32(bx0), Y: float32(y0), Z: float32(bz0)}
	b10 := math3d.Vec3{X: float32(bx1), Y: float32(y0), Z: float32(bz0)}
	b11 := math3d.Vec3{X: float32(bx1), Y: float32(y0), Z: float32(bz1)}
	b01 := math3d.Vec3{X: float32(bx0), Y: float32(y0), Z: float32(bz1)}

	t00 := math3d.Vec3{X: float32(tx0), Y: float32(y1), Z: float32(tz0)}
	t10 := math3d.Vec3{X: float32(tx1), Y: float32(y1), Z: float32(tz0)}
	t11 := math3d.Vec3{X: float32(tx1), Y: float32(y1), Z: float32(tz1)}
	t01 := math3d.Vec3{X: float32(tx0), Y: float32(y1), Z: float32(tz1)}

	w := float32((bx1 - bx0 + tx1 - tx0) * 0.5)
	d := float32((bz1 - bz0 + tz1 - tz0) * 0.5)
	h := float32(y1 - y0)

	m.addQuad(b01, b11, t11, t01, w, h)
	m.addQuad(b10, b00, t00, t10, w, h)
	m.addQuad(b11, b10, t10, t11, d, h)
	m.addQuad(b00, b01, t01, t00, d, h)
	m.addQuad(t01, t11, t10, t00, w, d)
	m.addQuad(b00, b10, b11, b01, w, d)
}

// addRotatedBox adds a box centered at (cx, cy, cz) with size (sx, sy, sz) tilted around X by rx (radians).
func (m *morgpMesh) addRotatedBoxX(cx, cy, cz, sx, sy, sz, rx float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ca, sa := math.Cos(rx), math.Sin(rx)
	xf := func(x, y, z float64) math3d.Vec3 {
		ry := y*ca - z*sa
		rz := y*sa + z*ca
		return math3d.Vec3{X: float32(cx + x), Y: float32(cy + ry), Z: float32(cz + rz)}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	w, h, d := float32(sx), float32(sy), float32(sz)
	m.addQuad(p001, p101, p111, p011, w, h)
	m.addQuad(p100, p000, p010, p110, w, h)
	m.addQuad(p101, p100, p110, p111, d, h)
	m.addQuad(p000, p001, p011, p010, d, h)
	m.addQuad(p011, p111, p110, p010, w, d)
	m.addQuad(p000, p100, p101, p001, w, d)
}

func (m *morgpMesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	axis := morgpSub(p1, p0)
	length := morgpLen(axis)
	if length < 1e-6 {
		return
	}
	dir := morgpNormalize(axis)
	u, v := morgpBasis(dir)

	slope := float32((r0 - r1) / length)
	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	radDir := make([]math3d.Vec3, segs)

	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		rd := morgpAdd(morgpScale(u, ca), morgpScale(v, sa))
		radDir[i] = rd
		ring0[i] = morgpAdd(p0, morgpScale(rd, float32(r0)))
		ring1[i] = morgpAdd(p1, morgpScale(rd, float32(r1)))
	}

	vLen := float32(length)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		n0 := morgpNormalize(morgpAdd(radDir[i], morgpScale(dir, slope)))
		n1 := morgpNormalize(morgpAdd(radDir[j], morgpScale(dir, slope)))

		i0 := m.addVert(ring0[i], n0, u0, 0)
		i1 := m.addVert(ring0[j], n1, u1, 0)
		i2 := m.addVert(ring1[j], n1, u1, vLen)
		i3 := m.addVert(ring1[i], n0, u0, vLen)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
	}

	if r0 > 1e-5 {
		negDir := morgpScale(dir, -1)
		cIdx := m.addVert(p0, negDir, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(j) / float64(segs)
			v0 := m.addVert(ring0[i], negDir, 0.5+0.5*float32(math.Cos(a0)), 0.5+0.5*float32(math.Sin(a0)))
			v1 := m.addVert(ring0[j], negDir, 0.5+0.5*float32(math.Cos(a1)), 0.5+0.5*float32(math.Sin(a1)))
			m.indices = append(m.indices, cIdx, v1, v0)
		}
	}

	if r1 > 1e-5 {
		cIdx := m.addVert(p1, dir, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(j) / float64(segs)
			v0 := m.addVert(ring1[i], dir, 0.5+0.5*float32(math.Cos(a0)), 0.5+0.5*float32(math.Sin(a0)))
			v1 := m.addVert(ring1[j], dir, 0.5+0.5*float32(math.Cos(a1)), 0.5+0.5*float32(math.Sin(a1)))
			m.indices = append(m.indices, cIdx, v0, v1)
		}
	}
}

func (m *morgpMesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			nx := sp * ct
			ny := cp
			nz := sp * st
			pos := math3d.Vec3{
				X: float32(cx + rx*nx),
				Y: float32(cy + ry*ny),
				Z: float32(cz + rz*nz),
			}
			norm := morgpNormalize(math3d.Vec3{
				X: float32(nx / math.Max(rx, 1e-5)),
				Y: float32(ny / math.Max(ry, 1e-5)),
				Z: float32(nz / math.Max(rz, 1e-5)),
			})
			grid[i][j] = m.addVert(pos, norm, float32(u), float32(v))
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i != 0 {
				m.indices = append(m.indices, a, b, d)
			}
			if i != latSegs-1 {
				m.indices = append(m.indices, b, c, d)
			}
		}
	}
}

func (m *morgpMesh) addLathe(cx, cy, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	verts := make([][]math3d.Vec3, rings)
	norms := make([][]math3d.Vec3, rings)

	for r := 0; r < rings; r++ {
		verts[r] = make([]math3d.Vec3, segs)
		norms[r] = make([]math3d.Vec3, segs)

		var dr, dy float64
		if r == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if r == rings-1 {
			dr = profile[r][0] - profile[r-1][0]
			dy = profile[r][1] - profile[r-1][1]
		} else {
			dr = profile[r+1][0] - profile[r-1][0]
			dy = profile[r+1][1] - profile[r-1][1]
		}
		nr, ny := dy, -dr
		nLen := math.Hypot(nr, ny)
		if nLen < 1e-8 {
			nr, ny = 1, 0
		} else {
			nr /= nLen
			ny /= nLen
		}

		rad := profile[r][0]
		y := cy + profile[r][1]
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			verts[r][s] = math3d.Vec3{
				X: float32(cx + rad*ca),
				Y: float32(y),
				Z: float32(cz + rad*sa),
			}
			norms[r][s] = morgpNormalize(math3d.Vec3{
				X: float32(nr * ca),
				Y: float32(ny),
				Z: float32(nr * sa),
			})
		}
	}

	for r := 0; r < rings-1; r++ {
		v0 := float32(r) / float32(rings-1)
		v1 := float32(r+1) / float32(rings-1)
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)
			i0 := m.addVert(verts[r][s], norms[r][s], u0, v0)
			i1 := m.addVert(verts[r][ns], norms[r][ns], u1, v0)
			i2 := m.addVert(verts[r+1][ns], norms[r+1][ns], u1, v1)
			i3 := m.addVert(verts[r+1][s], norms[r+1][s], u0, v1)
			m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
		}
	}

	if capBottom && profile[0][0] > 1e-5 {
		negY := math3d.Vec3{Y: -1}
		cIdx := m.addVert(math3d.Vec3{X: float32(cx), Y: float32(cy + profile[0][1]), Z: float32(cz)}, negY, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			v0 := m.addVert(verts[0][s], negY, 0, 0)
			v1 := m.addVert(verts[0][ns], negY, 1, 0)
			m.indices = append(m.indices, cIdx, v0, v1)
		}
	}
	if capTop && profile[rings-1][0] > 1e-5 {
		posY := math3d.Vec3{Y: 1}
		cIdx := m.addVert(math3d.Vec3{X: float32(cx), Y: float32(cy + profile[rings-1][1]), Z: float32(cz)}, posY, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			v0 := m.addVert(verts[rings-1][s], posY, 0, 0)
			v1 := m.addVert(verts[rings-1][ns], posY, 1, 0)
			m.indices = append(m.indices, cIdx, v1, v0)
		}
	}
}

// addGablePrism adds an extruded triangular/pointed gable prism centered at x=cx, base y=y0, peak y=y1, depth [z0, z1].
func (m *morgpMesh) addGablePrism(cx, halfW, y0, y1, z0, z1 float64) {
	if halfW <= 0 || y1 <= y0 || z1 <= z0 {
		return
	}
	fl := math3d.Vec3{X: float32(cx - halfW), Y: float32(y0), Z: float32(z1)}
	fr := math3d.Vec3{X: float32(cx + halfW), Y: float32(y0), Z: float32(z1)}
	ft := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(z1)}

	bl := math3d.Vec3{X: float32(cx - halfW), Y: float32(y0), Z: float32(z0)}
	br := math3d.Vec3{X: float32(cx + halfW), Y: float32(y0), Z: float32(z0)}
	bt := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(z0)}

	// Front and back triangles
	m.addTri(fl, fr, ft, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	m.addTri(br, bl, bt, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})

	// Sloped roofs and bottom
	slopeLen := float32(math.Hypot(halfW, y1-y0))
	depth := float32(z1 - z0)
	m.addQuad(fr, br, bt, ft, depth, slopeLen)
	m.addQuad(bl, fl, ft, bt, depth, slopeLen)
	m.addQuad(bl, br, fr, fl, float32(2*halfW), depth)
}

// -----------------------------------------------------------------------------
// Shared Organ Sub-Assemblies
// -----------------------------------------------------------------------------

type morgpTheme struct {
	caseWood   *morgpMesh
	accentTrim *morgpMesh
	pipeMain   *morgpMesh
	pipeAccent *morgpMesh
	pipeMouth  *morgpMesh
	metalWork  *morgpMesh
	benchWood  *morgpMesh
	manuals    int
	isGothic   bool
	isCalliope bool
}

// morgpAddOrganPipe builds one authentic organ pipe at (cx, baseY, cz) with conical foot,
// mitered mouth lip facing +Z, cylindrical speaking body, and top tuning collar.
func morgpAddOrganPipe(
	bodyMesh, lipMesh, mouthDark *morgpMesh,
	cx, baseY, cz, radius, footH, bodyH float64,
	calliopeWhistle bool,
) {
	if radius < 0.012 || bodyH < 0.10 {
		return
	}
	toeR := radius * 0.24
	mouthY := baseY + footH
	topY := mouthY + bodyH

	// Conical pipe foot
	bodyMesh.addCylinder(
		math3d.Vec3{X: float32(cx), Y: float32(baseY), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(mouthY), Z: float32(cz)},
		toeR, radius, 12,
	)

	// Speaking cylindrical pipe body
	bodyMesh.addCylinder(
		math3d.Vec3{X: float32(cx), Y: float32(mouthY), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(topY), Z: float32(cz)},
		radius, radius, 12,
	)

	// Mitered mouth opening & upper/lower lip facing +Z
	mouthW := radius * 1.12
	mouthH := math.Min(radius*0.72, bodyH*0.18)
	lipZ := cz + radius*0.86

	// Dark recessed mouth cut-up
	mouthDark.addBox(
		cx-mouthW*0.44, mouthY+0.004, lipZ,
		cx+mouthW*0.44, mouthY+mouthH, lipZ+radius*0.26,
	)
	// Lower lip bevel plate
	lipMesh.addBox(
		cx-mouthW*0.52, mouthY-radius*0.22, lipZ+radius*0.04,
		cx+mouthW*0.52, mouthY+0.008, lipZ+radius*0.30,
	)
	// Upper lip mitered shield
	lipMesh.addTaperedBox(
		cx-mouthW*0.52, lipZ+radius*0.04, cx+mouthW*0.52, lipZ+radius*0.30, mouthY+mouthH,
		cx-mouthW*0.30, lipZ+radius*0.02, cx+mouthW*0.30, lipZ+radius*0.20, mouthY+mouthH+radius*0.62,
	)

	// Top tuning collar or steam whistle cap
	if calliopeWhistle {
		// Brass steam whistle flared bell & acorn finial cap
		lipMesh.addCylinder(
			math3d.Vec3{X: float32(cx), Y: float32(topY - radius*0.25), Z: float32(cz)},
			math3d.Vec3{X: float32(cx), Y: float32(topY + radius*0.35), Z: float32(cz)},
			radius*1.08, radius*1.28, 12,
		)
		lipMesh.addSphere(cx, topY+radius*0.46, cz, radius*0.52, radius*0.55, radius*0.52, 6, 10)
	} else {
		// Classic tuning collar ring at pipe crown
		lipMesh.addCylinder(
			math3d.Vec3{X: float32(cx), Y: float32(topY - radius*0.28), Z: float32(cz)},
			math3d.Vec3{X: float32(cx), Y: float32(topY + radius*0.10), Z: float32(cz)},
			radius*1.08, radius*1.08, 12,
		)
	}
}

// morgpBuildWindchestBase builds the lower carved timber windchest cabinet, stepped plinth,
// side panels, rear bellows enclosure, and cantilevered impost cornice.
func morgpBuildWindchestBase(p *morgpParts, th morgpTheme, caseW, caseD, impostY float64) {
	halfW := caseW * 0.5
	zBack := -caseD * 0.5
	zFront := caseD * 0.20

	// 1. Stepped floor plinth grounded at y = 0
	p.ebony.addBox(-halfW-0.12, 0.0, zBack-0.06, halfW+0.12, 0.10, zFront+0.10)
	th.caseWood.addBox(-halfW-0.06, 0.10, zBack-0.03, halfW+0.06, 0.24, zFront+0.06)
	th.accentTrim.addBox(-halfW-0.08, 0.22, zBack-0.04, halfW+0.08, 0.27, zFront+0.08)

	// 2. Main lower windchest body
	bodyTop := impostY - 0.18
	th.caseWood.addBox(-halfW, 0.27, zBack, halfW, bodyTop, zFront)

	// 3. Recessed decorative wainscot panels on front flanks (outside the console bay)
	consoleHalfW := 0.88
	for _, side := range []float64{-1, 1} {
		xInner := side * (consoleHalfW + 0.08)
		xOuter := side * (halfW - 0.10)
		x0, x1 := math.Min(xInner, xOuter), math.Max(xInner, xOuter)
		if x1-x0 > 0.24 {
			// Outer carved panel frame
			th.accentTrim.addBox(x0, 0.40, zFront, x1, bodyTop-0.16, zFront+0.04)
			// Inner recessed panel
			p.ebony.addBox(x0+0.07, 0.48, zFront+0.02, x1-0.07, bodyTop-0.24, zFront+0.05)
			// Center diamond / boss medallion
			midX := (x0 + x1) * 0.5
			midY := (0.48 + bodyTop - 0.24) * 0.5
			th.accentTrim.addBox(midX-0.08, midY-0.12, zFront+0.04, midX+0.08, midY+0.12, zFront+0.07)
		}
	}

	// 4. Side wainscot panels (+X and -X faces)
	for _, side := range []float64{-1, 1} {
		sx := side * halfW
		x0, x1 := sx, sx+side*0.04
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		th.accentTrim.addBox(x0, 0.42, zBack+0.12, x1, bodyTop-0.18, zFront-0.12)
	}

	// 5. Rear wind-trunk & bellows housing
	th.caseWood.addBox(-halfW*0.72, 0.24, zBack-0.18, halfW*0.72, bodyTop-0.25, zBack)
	for _, bx := range []float64{-halfW * 0.46, 0, halfW * 0.46} {
		th.metalWork.addBox(bx-0.06, 0.30, zBack-0.22, bx+0.06, bodyTop-0.30, zBack-0.16)
	}

	// 6. Cantilevered impost cornice supporting the pipe facade above
	impostHalfW := halfW + 0.22
	impostFront := zFront + 0.24
	th.caseWood.addTaperedBox(
		-halfW-0.02, zBack-0.02, halfW+0.02, zFront+0.02, bodyTop,
		-impostHalfW, zBack-0.04, impostHalfW, impostFront, impostY-0.05,
	)
	th.accentTrim.addBox(-impostHalfW-0.04, impostY-0.06, zBack-0.06, impostHalfW+0.04, impostY+0.04, impostFront+0.04)
	th.caseWood.addBox(-impostHalfW, impostY+0.04, zBack-0.04, impostHalfW, impostY+0.10, impostFront)

	// Carved support corbels under the cantilevered impost
	corbelXs := []float64{-halfW + 0.14, -consoleHalfW - 0.12, consoleHalfW + 0.12, halfW - 0.14}
	for _, cx := range corbelXs {
		th.accentTrim.addTaperedBox(
			cx-0.06, zFront-0.02, cx+0.06, zFront+0.06, bodyTop-0.36,
			cx-0.08, zFront-0.02, cx+0.08, impostFront-0.04, bodyTop+0.02,
		)
	}
}

// morgpBuildConsole builds the projecting 2-or-3-manual keyboard console, ivory & ebony keys,
// flanking draw-stop jambs, expression shoes, and tilted sheet-music desk.
func morgpBuildConsole(p *morgpParts, th morgpTheme, caseD float64, rng *morgpRNG) (consoleFrontZ, cheekTopY float64) {
	zFront := caseD * 0.20
	consoleHalfW := 0.84
	consoleDepth := 0.58
	consoleFrontZ = zFront + consoleDepth

	// Console side cheeks (rising from floor plinth up to keydesk hood)
	cheekTopY = 1.48
	for _, side := range []float64{-1, 1} {
		cx0 := side*consoleHalfW - 0.06
		cx1 := side*consoleHalfW + 0.06
		th.caseWood.addBox(cx0, 0.0, zFront-0.02, cx1, cheekTopY, consoleFrontZ)
		// Molded cap on side cheek
		th.accentTrim.addBox(cx0-0.02, cheekTopY, zFront-0.02, cx1+0.02, cheekTopY+0.05, consoleFrontZ+0.03)
		// Front decorative cheek pilaster
		th.accentTrim.addBox(cx0-0.01, 0.12, consoleFrontZ-0.02, cx1+0.01, cheekTopY-0.02, consoleFrontZ+0.03)
	}

	// Keydesk under-bed & recessed knee panel
	th.caseWood.addBox(-consoleHalfW+0.06, 0.72, zFront-0.02, consoleHalfW-0.06, 0.80, consoleFrontZ-0.02)
	p.ebony.addBox(-consoleHalfW+0.06, 0.18, zFront+0.02, consoleHalfW-0.06, 0.72, zFront+0.10)

	// Expression / swell shoe pedals in knee recess
	for _, sx := range []float64{-0.14, 0.04, 0.22} {
		th.metalWork.addRotatedBoxX(sx, 0.34, zFront+0.14, 0.11, 0.03, 0.24, 0.42)
	}

	// Keydesk hood / upper console fascia
	th.caseWood.addBox(-consoleHalfW+0.05, 1.18, zFront-0.02, consoleHalfW-0.05, cheekTopY, zFront+0.26)
	th.accentTrim.addBox(-consoleHalfW+0.04, cheekTopY-0.03, zFront+0.24, consoleHalfW-0.04, cheekTopY+0.03, zFront+0.30)

	// Tiered Keyboard Manuals (2 for calliope, 3 for cathedral/gothic)
	manualW := 1.04
	numNaturals := 30 // ~4.3 octaves stylized for readable game-asset key silhouettes
	keyPitch := manualW / float64(numNaturals)
	keyGap := keyPitch * 0.12

	for m := 0; m < th.manuals; m++ {
		ky := 0.81 + float64(m)*0.075
		kzFront := consoleFrontZ - 0.04 - float64(m)*0.115
		kzBack := kzFront - 0.155

		// Wooden keybed ledge & cheek blocks
		th.caseWood.addBox(-manualW*0.5-0.05, ky-0.022, kzBack-0.02, manualW*0.5+0.05, ky, kzFront+0.015)
		th.caseWood.addBox(-manualW*0.5-0.05, ky, kzBack, -manualW*0.5-0.005, ky+0.035, kzFront+0.01)
		th.caseWood.addBox(manualW*0.5+0.005, ky, kzBack, manualW*0.5+0.05, ky+0.035, kzFront+0.01)

		// Ivory natural keys
		for k := 0; k < numNaturals; k++ {
			kx0 := -manualW*0.5 + float64(k)*keyPitch + keyGap*0.5
			kx1 := kx0 + keyPitch - keyGap
			p.ivory.addBox(kx0, ky, kzBack, kx1, ky+0.020, kzFront)

			// Ebony sharp/flat keys in authentic 2+3 octave pattern (skip after E and B)
			noteInOctave := k % 7
			if k < numNaturals-1 && noteInOctave != 2 && noteInOctave != 6 {
				sxMid := -manualW*0.5 + float64(k+1)*keyPitch
				p.ebony.addBox(
					sxMid-keyPitch*0.28, ky+0.018, kzBack,
					sxMid+keyPitch*0.28, ky+0.036, kzFront-0.058,
				)
			}
		}
	}

	// Flanking Draw-Stop Jambs (left & right of the manuals)
	for _, side := range []float64{-1, 1} {
		jambX0 := side * (manualW*0.5 + 0.06)
		jambX1 := side * (consoleHalfW - 0.06)
		if jambX0 > jambX1 {
			jambX0, jambX1 = jambX1, jambX0
		}
		jambY0 := 0.84
		jambY1 := 1.24
		jambZ := zFront + 0.25
		th.caseWood.addBox(jambX0, jambY0, zFront, jambX1, jambY1, jambZ)

		// 2 columns x 4 rows of draw-stop knobs per side
		cols := 2
		rows := 4
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				tx := (float64(c) + 0.5) / float64(cols)
				ty := (float64(r) + 0.5) / float64(rows)
				kx := jambX0 + (jambX1-jambX0)*tx
				ky := jambY0 + (jambY1-jambY0)*ty
				// Deterministic stop pull distance
				pull := 0.022 + rng.rangeF(0.0, 0.036)
				p.ebony.addCylinder(
					math3d.Vec3{X: float32(kx), Y: float32(ky), Z: float32(jambZ)},
					math3d.Vec3{X: float32(kx), Y: float32(ky), Z: float32(jambZ + pull)},
					0.008, 0.014, 8,
				)
				// Ivory stop face disk
				p.ivory.addCylinder(
					math3d.Vec3{X: float32(kx), Y: float32(ky), Z: float32(jambZ + pull)},
					math3d.Vec3{X: float32(kx), Y: float32(ky), Z: float32(jambZ + pull + 0.008)},
					0.015, 0.015, 8,
				)
			}
		}
	}

	// Tilted Sheet-Music Desk above the top manual
	deskBaseY := 1.14 + float64(th.manuals-2)*0.075
	deskZ := zFront + 0.28
	// Bottom shelf lip
	th.caseWood.addBox(-0.36, deskBaseY, deskZ, 0.36, deskBaseY+0.025, deskZ+0.07)
	// Tilted music rest board
	th.caseWood.addRotatedBoxX(0, deskBaseY+0.16, deskZ-0.01, 0.68, 0.30, 0.022, -0.34)
	// Decorative trim border along music desk top
	th.accentTrim.addRotatedBoxX(0, deskBaseY+0.30, deskZ-0.06, 0.72, 0.03, 0.028, -0.34)
	// Open double-page parchment sheet music
	p.parchment.addRotatedBoxX(-0.145, deskBaseY+0.155, deskZ+0.012, 0.26, 0.25, 0.008, -0.34)
	p.parchment.addRotatedBoxX(0.145, deskBaseY+0.155, deskZ+0.012, 0.26, 0.25, 0.008, -0.34)
	// Spine crease of music book
	p.ebony.addRotatedBoxX(0, deskBaseY+0.155, deskZ+0.014, 0.014, 0.25, 0.009, -0.34)

	return consoleFrontZ, cheekTopY
}

// morgpBuildBenchAndPedalboard builds the radiating wooden foot pedalboard and
// matching organist bench with velvet cushion in front of the console.
func morgpBuildBenchAndPedalboard(p *morgpParts, th morgpTheme, caseD, consoleFrontZ float64) {
	zFront := caseD * 0.20

	// 1. Radiating Wooden Foot Pedalboard resting on y = 0
	pedHalfW := 0.64
	pedZ0 := zFront + 0.04
	pedZ1 := consoleFrontZ + 0.36

	// Outer wooden pedalboard frame
	th.benchWood.addBox(-pedHalfW, 0.0, pedZ0, -pedHalfW+0.06, 0.08, pedZ1)
	th.benchWood.addBox(pedHalfW-0.06, 0.0, pedZ0, pedHalfW, 0.08, pedZ1)
	th.benchWood.addBox(-pedHalfW, 0.0, pedZ0, pedHalfW, 0.07, pedZ0+0.08)
	th.benchWood.addBox(-pedHalfW, 0.0, pedZ1-0.06, pedHalfW, 0.06, pedZ1)

	// 19 natural wooden foot pedals + raised ebony sharp toe-blocks
	numPedals := 19
	innerW := (pedHalfW - 0.08) * 2.0
	pedPitch := innerW / float64(numPedals)
	for i := 0; i < numPedals; i++ {
		px0 := -innerW*0.5 + float64(i)*pedPitch + 0.008
		px1 := px0 + pedPitch - 0.016
		// Slight concave arc height toward outer pedals
		normX := (float64(i)/float64(numPedals-1))*2.0 - 1.0
		arcLift := 0.025 * normX * normX
		p.oak.addBox(px0, 0.02+arcLift, pedZ0+0.06, px1, 0.052+arcLift, pedZ1-0.05)

		noteInOct := i % 7
		if i < numPedals-1 && noteInOct != 2 && noteInOct != 6 {
			sx := -innerW*0.5 + float64(i+1)*pedPitch
			p.ebony.addBox(sx-0.016, 0.052+arcLift, pedZ0+0.08, sx+0.016, 0.115+arcLift, pedZ0+0.28)
		}
	}

	// 2. Organist Bench spanning over the pedalboard
	benchHalfW := 0.72
	benchZCenter := consoleFrontZ + 0.42
	benchDepth := 0.36
	benchZ0 := benchZCenter - benchDepth*0.5
	benchZ1 := benchZCenter + benchDepth*0.5
	seatY := 0.62

	// Trestle side legs grounded at y = 0
	for _, side := range []float64{-1, 1} {
		lx := side * (benchHalfW - 0.07)
		// Foot runner
		th.benchWood.addBox(lx-0.05, 0.0, benchZ0-0.04, lx+0.05, 0.06, benchZ1+0.04)
		// Twin vertical leg stiles forming a classic trestle silhouette
		th.benchWood.addBox(lx-0.035, 0.06, benchZ0+0.02, lx+0.035, seatY-0.04, benchZ0+0.11)
		th.benchWood.addBox(lx-0.035, 0.06, benchZ1-0.11, lx+0.035, seatY-0.04, benchZ1-0.02)
		// Upper leg tie beam
		th.benchWood.addBox(lx-0.04, seatY-0.12, benchZ0+0.01, lx+0.04, seatY-0.03, benchZ1-0.01)
		// Carved accent trim on outer leg
		th.accentTrim.addBox(lx-0.045, seatY-0.09, benchZ0+0.04, lx+0.045, seatY-0.06, benchZ1-0.04)
	}

	// Lower stretcher rail behind the pedalboard
	th.benchWood.addBox(-benchHalfW+0.08, 0.18, benchZ1-0.08, benchHalfW-0.08, 0.25, benchZ1-0.02)

	// Beveled seat slab & upholstered velvet cushion
	th.benchWood.addBox(-benchHalfW, seatY-0.04, benchZ0-0.02, benchHalfW, seatY, benchZ1+0.02)
	p.velvet.addTaperedBox(
		-benchHalfW+0.04, benchZ0+0.01, benchHalfW-0.04, benchZ1-0.01, seatY,
		-benchHalfW+0.07, benchZ0+0.03, benchHalfW-0.07, benchZ1-0.03, seatY+0.048,
	)
}

// morgpBuildPipeFacade builds the soaring 5-bay architectural pipe facade:
// 3 semicircular/polygonal pipe towers (left, center, right) + 2 stepped intervening flats,
// structural pilasters, toeboards, upper cornices, and carved pipe shades.
func morgpBuildPipeFacade(
	p *morgpParts,
	th morgpTheme,
	caseW, caseD, impostY, facadeTopY float64,
	rng *morgpRNG,
) (centerTowerTopY, sideTowerTopY float64) {
	halfW := caseW * 0.5
	zBack := -caseD * 0.5
	zFront := caseD * 0.20
	pipeBaseY := impostY + 0.10

	// Upper case backing enclosure behind the pipes
	backTopY := facadeTopY - 0.55
	th.caseWood.addBox(-halfW-0.06, pipeBaseY, zBack, halfW+0.06, backTopY, zFront-0.16)

	// Bay layout across X:
	// Left Tower | Left Flat | Center Tower | Right Flat | Right Tower
	towerHalfW := caseW * 0.115
	centerTowerHalfW := caseW * 0.145
	sideTowerX := halfW - towerHalfW + 0.04

	centerTowerTopY = facadeTopY
	sideTowerTopY = facadeTopY - 0.52
	flatTopY := facadeTopY - 1.18

	// Helper to build a projecting pipe tower with curved rank of pipes
	buildTower := func(cx, twHalfW, topY float64, numPipes int, isCenter bool) {
		towerDepth := 0.34
		if isCenter {
			towerDepth = 0.42
		}
		towerFrontZ := zFront + towerDepth

		// Projecting tower toeboard pedestal
		th.caseWood.addTaperedBox(
			cx-twHalfW*0.88, zFront-0.04, cx+twHalfW*0.88, zFront+0.12, impostY-0.16,
			cx-twHalfW*1.08, zFront-0.04, cx+twHalfW*1.08, towerFrontZ+0.04, pipeBaseY,
		)
		th.accentTrim.addBox(cx-twHalfW*1.12, pipeBaseY-0.05, zFront-0.02, cx+twHalfW*1.12, pipeBaseY+0.02, towerFrontZ+0.06)

		// Framing vertical pilasters on left and right of tower
		for _, s := range []float64{-1, 1} {
			px := cx + s*(twHalfW+0.05)
			th.caseWood.addBox(px-0.06, pipeBaseY, zFront-0.14, px+0.06, topY, zFront+0.14)
			th.accentTrim.addBox(px-0.075, pipeBaseY+0.04, zFront+0.12, px+0.075, pipeBaseY+0.16, zFront+0.17)
			th.accentTrim.addBox(px-0.075, topY-0.18, zFront+0.12, px+0.075, topY-0.04, zFront+0.17)
		}

		// Curved pipe rank inside the tower (tallest pipe at center)
		usableH := topY - pipeBaseY - 0.24
		spanW := twHalfW * 1.78
		for i := 0; i < numPipes; i++ {
			t := 0.0
			if numPipes > 1 {
				t = float64(i)/float64(numPipes-1)*2.0 - 1.0 // -1..1
			}
			px := cx + t*spanW*0.5
			// Bow forward in a semicircular arc
			arcZ := zFront + 0.06 + (1.0-t*t)*towerDepth*0.72
			// Symmetric cathedral height curve (tallest in center)
			heightFrac := 1.0 - 0.16*math.Abs(t) + rng.rangeF(-0.012, 0.012)
			totalPipeH := usableH * heightFrac
			footH := math.Min(0.46, totalPipeH*0.20)
			bodyH := totalPipeH - footH
			rad := (spanW / float64(numPipes)) * 0.44
			if isCenter {
				rad *= 1.06
			}

			pipeMat := th.pipeMain
			if isCenter && (i == numPipes/2 || th.isCalliope) {
				pipeMat = th.pipeAccent
			}
			morgpAddOrganPipe(pipeMat, th.accentTrim, p.ebony, px, pipeBaseY, arcZ, rad, footH, bodyH, th.isCalliope)
		}

		// Carved pipe shade curtain hanging from top cornice down over pipe tops
		shadeH := 0.34
		th.accentTrim.addBox(cx-twHalfW, topY-shadeH, zFront+0.04, cx+twHalfW, topY-0.16, towerFrontZ-0.04)
		// Pierced fretwork pendant drops along the pipe shade
		drops := 5
		for d := 0; d < drops; d++ {
			dt := float64(d)/float64(drops-1)*2.0 - 1.0
			dx := cx + dt*(twHalfW*0.78)
			dropLen := 0.12 + 0.10*(1.0-math.Abs(dt))
			th.accentTrim.addTaperedBox(
				dx-0.010, towerFrontZ-0.05, dx+0.010, towerFrontZ-0.01, topY-shadeH-dropLen,
				dx-0.035, towerFrontZ-0.06, dx+0.035, towerFrontZ, topY-shadeH,
			)
		}

		// Projecting upper tower entablature & crown cornice
		th.caseWood.addBox(cx-twHalfW*1.12, topY-0.16, zFront-0.16, cx+twHalfW*1.12, topY, towerFrontZ+0.06)
		th.accentTrim.addTaperedBox(
			cx-twHalfW*1.14, zFront-0.16, cx+twHalfW*1.14, towerFrontZ+0.06, topY,
			cx-twHalfW*1.26, zFront-0.18, cx+twHalfW*1.26, towerFrontZ+0.14, topY+0.14,
		)
	}

	// Build the three architectural pipe towers
	buildTower(0.0, centerTowerHalfW, centerTowerTopY, 7, true)
	buildTower(-sideTowerX, towerHalfW, sideTowerTopY, 5, false)
	buildTower(sideTowerX, towerHalfW, sideTowerTopY, 5, false)

	// Build the two intervening pipe flats (left and right)
	flatInnerX := centerTowerHalfW + 0.11
	flatOuterX := sideTowerX - towerHalfW - 0.11
	flatW := flatOuterX - flatInnerX
	if flatW > 0.25 {
		for _, side := range []float64{-1, 1} {
			x0 := side * flatInnerX
			x1 := side * flatOuterX
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			midX := (x0 + x1) * 0.5

			// Upper flat cornice & carved pipe shade
			th.caseWood.addBox(x0-0.04, flatTopY-0.14, zFront-0.16, x1+0.04, flatTopY, zFront+0.14)
			th.accentTrim.addBox(x0-0.05, flatTopY, zFront-0.16, x1+0.05, flatTopY+0.09, zFront+0.19)
			th.accentTrim.addBox(x0+0.02, flatTopY-0.30, zFront+0.04, x1-0.02, flatTopY-0.14, zFront+0.11)

			// Lower secondary flat divider rail (classic two-story Baroque/Gothic flat)
			midRailY := pipeBaseY + (flatTopY-pipeBaseY)*0.46
			th.caseWood.addBox(x0-0.02, midRailY-0.04, zFront-0.12, x1+0.02, midRailY+0.04, zFront+0.12)
			th.accentTrim.addBox(x0-0.02, midRailY-0.05, zFront+0.10, x1+0.02, midRailY+0.05, zFront+0.14)

			// Lower story pipes in flat
			flatPipes := 7
			for i := 0; i < flatPipes; i++ {
				ft := float64(i) / float64(flatPipes-1)
				px := x0 + 0.06 + ft*(flatW-0.12)
				// V-curve sloping up toward outer & center towers
				vCurve := math.Abs(ft*2.0 - 1.0)
				lowH := (midRailY - pipeBaseY - 0.08) * (0.76 + 0.20*vCurve + rng.rangeF(-0.01, 0.01))
				rad := (flatW / float64(flatPipes)) * 0.36
				morgpAddOrganPipe(th.pipeMain, th.accentTrim, p.ebony, px, pipeBaseY, zFront+0.02, rad, lowH*0.22, lowH*0.78, th.isCalliope)

				// Upper story pipes in flat
				upBase := midRailY + 0.04
				upH := (flatTopY - upBase - 0.22) * (0.74 + 0.22*vCurve + rng.rangeF(-0.01, 0.01))
				morgpAddOrganPipe(th.pipeMain, th.accentTrim, p.ebony, px, upBase, zFront+0.02, rad*0.92, upH*0.22, upH*0.78, th.isCalliope)
			}

			// Decorative medallion on flat cornice
			th.accentTrim.addSphere(midX, flatTopY+0.05, zFront+0.19, 0.06, 0.06, 0.04, 6, 8)
		}
	}

	return centerTowerTopY, sideTowerTopY
}

// -----------------------------------------------------------------------------
// Style-Specific Crown & Lighting Builders
// -----------------------------------------------------------------------------

// morgpBuildCathedral builds the grand Baroque cathedral pipe organ.
func morgpBuildCathedral(p *morgpParts, bench, lit bool, rng *morgpRNG) {
	caseW, caseD, _ := morgpDefaultDims("cathedral")
	impostY := 2.15
	facadeTopY := 5.45

	th := morgpTheme{
		caseWood:   p.oak,
		accentTrim: p.gold,
		pipeMain:   p.pewter,
		pipeAccent: p.gold,
		pipeMouth:  p.gold,
		metalWork:  p.brass,
		benchWood:  p.oak,
		manuals:    3,
	}

	morgpBuildWindchestBase(p, th, caseW, caseD, impostY)
	consoleFrontZ, cheekTopY := morgpBuildConsole(p, th, caseD, rng)
	if bench {
		morgpBuildBenchAndPedalboard(p, th, caseD, consoleFrontZ)
	}
	centerTopY, sideTopY := morgpBuildPipeFacade(p, th, caseW, caseD, impostY, facadeTopY, rng)

	zFront := caseD * 0.20
	halfW := caseW * 0.5
	sideTowerX := halfW - caseW*0.115 + 0.04

	// Baroque broken-pediment crown crest atop the central pipe tower
	pedBaseY := centerTopY + 0.14
	for _, s := range []float64{-1, 1} {
		// Sweeping scroll wings of broken pediment
		bx0, bx1 := math.Min(s*0.18, s*0.76), math.Max(s*0.18, s*0.76)
		tx0, tx1 := math.Min(s*0.08, s*0.50), math.Max(s*0.08, s*0.50)
		p.oak.addTaperedBox(
			bx0, zFront-0.06, bx1, zFront+0.44, pedBaseY,
			tx0, zFront-0.02, tx1, zFront+0.36, pedBaseY+0.48,
		)
		p.gold.addSphere(s*0.14, pedBaseY+0.50, zFront+0.20, 0.09, 0.09, 0.09, 6, 10)
	}
	// Central gilded Baroque cartouche & crown urn finial
	p.gold.addLathe(0, pedBaseY, zFront+0.20, [][2]float64{
		{0.18, 0.00},
		{0.11, 0.14},
		{0.20, 0.34},
		{0.18, 0.54},
		{0.09, 0.68},
		{0.13, 0.78},
		{0.02, 0.94},
	}, 12, true, true)

	// Gilded Baroque urn finials atop the two outer pipe towers
	for _, sx := range []float64{-sideTowerX, sideTowerX} {
		p.gold.addLathe(sx, sideTopY+0.14, zFront+0.16, [][2]float64{
			{0.14, 0.00},
			{0.08, 0.12},
			{0.16, 0.28},
			{0.12, 0.44},
			{0.05, 0.56},
			{0.02, 0.72},
		}, 10, true, true)
	}

	// Flanking gilded carved wing-ears on the outer silhouette of the organ case
	for _, s := range []float64{-1, 1} {
		wx := s * (halfW + 0.12)
		mid0, mid1 := math.Min(wx+s*0.24, wx+s*0.30), math.Max(wx+s*0.24, wx+s*0.30)
		p.gold.addTaperedBox(
			wx-0.04, zFront-0.08, wx+0.04, zFront+0.08, impostY+0.40,
			mid0, zFront-0.04, mid1, zFront+0.04, impostY+1.65,
		)
		p.gold.addTaperedBox(
			mid0, zFront-0.04, mid1, zFront+0.04, impostY+1.65,
			wx-0.04, zFront-0.06, wx+0.04, zFront+0.06, sideTopY-0.30,
		)
	}

	// Twin brass music-desk banker/sconce lamps on console cheeks
	for _, s := range []float64{-1, 1} {
		lx := s * 0.78
		lz := consoleFrontZ - 0.16
		ly := cheekTopY + 0.05
		p.brass.addCylinder(
			math3d.Vec3{X: float32(lx), Y: float32(ly), Z: float32(lz)},
			math3d.Vec3{X: float32(lx), Y: float32(ly + 0.24), Z: float32(lz)},
			0.045, 0.014, 10,
		)
		// Curved arm inward toward music desk
		p.brass.addCylinder(
			math3d.Vec3{X: float32(lx), Y: float32(ly + 0.24), Z: float32(lz)},
			math3d.Vec3{X: float32(lx - s*0.14), Y: float32(ly + 0.29), Z: float32(lz - 0.04)},
			0.012, 0.012, 8,
		)
		// Lamp shade hood
		p.brass.addCylinder(
			math3d.Vec3{X: float32(lx - s*0.14), Y: float32(ly + 0.30), Z: float32(lz - 0.04)},
			math3d.Vec3{X: float32(lx - s*0.14), Y: float32(ly + 0.23), Z: float32(lz - 0.04)},
			0.035, 0.075, 10,
		)
		if lit {
			p.glow.addSphere(lx-s*0.14, ly+0.22, lz-0.04, 0.042, 0.048, 0.042, 6, 8)
		}
	}
}

// morgpBuildGothic builds the haunted Gothic mansion / boss-room organ.
func morgpBuildGothic(p *morgpParts, bench, lit bool, rng *morgpRNG) {
	caseW, caseD, _ := morgpDefaultDims("gothic")
	impostY := 2.15
	facadeTopY := 5.45

	th := morgpTheme{
		caseWood:   p.ebony,
		accentTrim: p.iron,
		pipeMain:   p.bronze,
		pipeAccent: p.bronze,
		pipeMouth:  p.iron,
		metalWork:  p.iron,
		benchWood:  p.ebony,
		manuals:    3,
		isGothic:   true,
	}

	morgpBuildWindchestBase(p, th, caseW, caseD, impostY)
	consoleFrontZ, cheekTopY := morgpBuildConsole(p, th, caseD, rng)
	if bench {
		morgpBuildBenchAndPedalboard(p, th, caseD, consoleFrontZ)
	}
	centerTopY, sideTopY := morgpBuildPipeFacade(p, th, caseW, caseD, impostY, facadeTopY, rng)

	zFront := caseD * 0.20
	halfW := caseW * 0.5
	centerTowerHalfW := caseW * 0.145
	sideTowerHalfW := caseW * 0.115
	sideTowerX := halfW - sideTowerHalfW + 0.04

	// Helper to crown a Gothic tower with pointed gable, trefoil tracery, and spire finial
	addGothicSpire := func(cx, twHalfW, baseY, gableH, spireH, depthZ float64) {
		// Pointed Gothic gable pediment
		p.ebony.addGablePrism(cx, twHalfW*1.16, baseY, baseY+gableH, zFront-0.14, depthZ+0.06)
		// Iron bargeboard trim along gable slopes
		p.iron.addBox(cx-twHalfW*1.16, baseY-0.02, depthZ+0.05, cx+twHalfW*1.16, baseY+0.04, depthZ+0.09)

		// Trefoil tracery cluster recessed in gable face
		trY := baseY + gableH*0.36
		p.bronze.addSphere(cx, trY+0.09, depthZ+0.07, 0.08, 0.08, 0.03, 6, 8)
		p.bronze.addSphere(cx-0.08, trY-0.02, depthZ+0.07, 0.07, 0.07, 0.03, 6, 8)
		p.bronze.addSphere(cx+0.08, trY-0.02, depthZ+0.07, 0.07, 0.07, 0.03, 6, 8)

		// Soaring tapering Gothic pinnacle spire
		spireBaseY := baseY + gableH - 0.05
		p.ebony.addCylinder(
			math3d.Vec3{X: float32(cx), Y: float32(spireBaseY), Z: float32(depthZ - 0.10)},
			math3d.Vec3{X: float32(cx), Y: float32(spireBaseY + spireH), Z: float32(depthZ - 0.10)},
			twHalfW*0.30, 0.02, 6,
		)
		// Crocket buds ascending the spire
		for c := 1; c <= 3; c++ {
			cf := float64(c) / 4.0
			cy := spireBaseY + spireH*cf
			cr := twHalfW * 0.30 * (1.0 - cf*0.85)
			for _, s := range []float64{-1, 1} {
				p.iron.addSphere(cx+s*(cr+0.03), cy, depthZ-0.10, 0.035, 0.045, 0.035, 5, 6)
			}
		}
		// Wrought-iron cross finial at spire tip
		tipY := spireBaseY + spireH
		p.iron.addBox(cx-0.015, tipY, depthZ-0.115, cx+0.015, tipY+0.26, depthZ-0.085)
		p.iron.addBox(cx-0.09, tipY+0.14, depthZ-0.115, cx+0.09, tipY+0.17, depthZ-0.085)
	}

	// Crown all three towers with Gothic spires
	addGothicSpire(0.0, centerTowerHalfW, centerTopY+0.14, 0.56, 0.85, zFront+0.42)
	addGothicSpire(-sideTowerX, sideTowerHalfW, sideTopY+0.14, 0.44, 0.68, zFront+0.34)
	addGothicSpire(sideTowerX, sideTowerHalfW, sideTopY+0.14, 0.44, 0.68, zFront+0.34)

	// Flanking buttress pinnacles on the outer edges of the case
	for _, s := range []float64{-1, 1} {
		bx := s * (halfW + 0.18)
		p.ebony.addBox(bx-0.08, 0.0, zFront-0.16, bx+0.08, sideTopY+0.10, zFront+0.16)
		p.iron.addCylinder(
			math3d.Vec3{X: float32(bx), Y: float32(sideTopY + 0.10), Z: float32(zFront)},
			math3d.Vec3{X: float32(bx), Y: float32(sideTopY + 0.72), Z: float32(zFront)},
			0.09, 0.015, 6,
		)
	}

	// Branched wrought-iron candelabra with melting beeswax candles on console cheeks
	for _, s := range []float64{-1, 1} {
		cx := s * 0.78
		cz := consoleFrontZ - 0.14
		baseY := cheekTopY + 0.05

		// Central candelabrum stem & base
		p.iron.addLathe(cx, baseY, cz, [][2]float64{
			{0.075, 0.00},
			{0.032, 0.04},
			{0.018, 0.24},
			{0.045, 0.27},
		}, 8, true, true)

		// 3 candle branches (center + left/right arms)
		branchOffsets := [][2]float64{
			{0.0, 0.27},
			{-0.11, 0.21},
			{0.11, 0.21},
		}
		for idx, off := range branchOffsets {
			bx := cx + off[0]
			by := baseY + off[1]
			if idx > 0 {
				p.iron.addCylinder(
					math3d.Vec3{X: float32(cx), Y: float32(baseY + 0.16), Z: float32(cz)},
					math3d.Vec3{X: float32(bx), Y: float32(by), Z: float32(cz)},
					0.010, 0.010, 6,
				)
			}
			// Drip cup
			p.bronze.addCylinder(
				math3d.Vec3{X: float32(bx), Y: float32(by - 0.01), Z: float32(cz)},
				math3d.Vec3{X: float32(bx), Y: float32(by + 0.015), Z: float32(cz)},
				0.022, 0.034, 8,
			)
			// Melting beeswax candle with deterministic height variation
			cHeight := 0.13 + rng.rangeF(0.0, 0.08)
			p.wax.addCylinder(
				math3d.Vec3{X: float32(bx), Y: float32(by + 0.015), Z: float32(cz)},
				math3d.Vec3{X: float32(bx), Y: float32(by + 0.015 + cHeight), Z: float32(cz)},
				0.018, 0.016, 8,
			)
			// Wax drip bead on side
			p.wax.addSphere(bx+0.015, by+0.015+cHeight*0.65, cz+0.010, 0.007, 0.018, 0.007, 5, 6)

			if lit {
				// Sculpted teardrop candle flame
				flameBase := by + 0.015 + cHeight
				p.glow.addLathe(bx, flameBase, cz, [][2]float64{
					{0.004, 0.00},
					{0.016, 0.020},
					{0.012, 0.048},
					{0.002, 0.082},
				}, 8, true, true)
			}
		}
	}
}

// morgpBuildCalliope builds the riveted crimson-and-brass steampunk steam-calliope organ.
func morgpBuildCalliope(p *morgpParts, bench, lit bool, rng *morgpRNG) {
	caseW, caseD, _ := morgpDefaultDims("calliope")
	impostY := 1.98
	facadeTopY := 4.45

	th := morgpTheme{
		caseWood:   p.crimson,
		accentTrim: p.brass,
		pipeMain:   p.brass,
		pipeAccent: p.copper,
		pipeMouth:  p.brass,
		metalWork:  p.iron,
		benchWood:  p.crimson,
		manuals:    2,
		isCalliope: true,
	}

	morgpBuildWindchestBase(p, th, caseW, caseD, impostY)
	consoleFrontZ, cheekTopY := morgpBuildConsole(p, th, caseD, rng)
	if bench {
		morgpBuildBenchAndPedalboard(p, th, caseD, consoleFrontZ)
	}
	centerTopY, sideTopY := morgpBuildPipeFacade(p, th, caseW, caseD, impostY, facadeTopY, rng)

	zFront := caseD * 0.20
	zBack := -caseD * 0.5
	halfW := caseW * 0.5
	sideTowerX := halfW - caseW*0.115 + 0.04

	// 1. Horizontal Riveted Copper Boiler Tank mounted behind the upper windchest
	boilerY := impostY + 0.58
	boilerZ := zBack - 0.14
	boilerR := 0.44
	boilerHalfLen := halfW * 0.76
	p.copper.addCylinder(
		math3d.Vec3{X: float32(-boilerHalfLen), Y: float32(boilerY), Z: float32(boilerZ)},
		math3d.Vec3{X: float32(boilerHalfLen), Y: float32(boilerY), Z: float32(boilerZ)},
		boilerR, boilerR, 14,
	)
	// Domed copper boiler end-caps
	p.copper.addSphere(-boilerHalfLen, boilerY, boilerZ, 0.18, boilerR*0.98, boilerR*0.98, 8, 12)
	p.copper.addSphere(boilerHalfLen, boilerY, boilerZ, 0.18, boilerR*0.98, boilerR*0.98, 8, 12)

	// Iron saddle bands & brass rivets wrapping the copper boiler
	for _, bx := range []float64{-boilerHalfLen * 0.68, 0.0, boilerHalfLen * 0.68} {
		p.iron.addCylinder(
			math3d.Vec3{X: float32(bx - 0.04), Y: float32(boilerY), Z: float32(boilerZ)},
			math3d.Vec3{X: float32(bx + 0.04), Y: float32(boilerY), Z: float32(boilerZ)},
			boilerR+0.025, boilerR+0.025, 14,
		)
	}

	// Vertical brass-crowned exhaust smokestack rising from boiler center
	stackTopY := centerTopY + 0.68
	p.iron.addCylinder(
		math3d.Vec3{X: 0, Y: float32(boilerY + boilerR*0.8), Z: float32(boilerZ)},
		math3d.Vec3{X: 0, Y: float32(stackTopY), Z: float32(boilerZ)},
		0.15, 0.13, 12,
	)
	// Flared brass smokestack crown ring
	p.brass.addCylinder(
		math3d.Vec3{X: 0, Y: float32(stackTopY - 0.06), Z: float32(boilerZ)},
		math3d.Vec3{X: 0, Y: float32(stackTopY + 0.14), Z: float32(boilerZ)},
		0.14, 0.22, 12,
	)

	// 2. Horizontal Brass Steam Manifold Pipe running across the impost base of all whistles
	p.copper.addCylinder(
		math3d.Vec3{X: float32(-halfW - 0.10), Y: float32(impostY + 0.14), Z: float32(zFront + 0.26)},
		math3d.Vec3{X: float32(halfW + 0.10), Y: float32(impostY + 0.14), Z: float32(zFront + 0.26)},
		0.055, 0.055, 10,
	)
	// Brass hand-wheel pressure valves on left & right ends of the steam manifold
	for _, s := range []float64{-1, 1} {
		vx := s * (halfW + 0.16)
		vy := impostY + 0.14
		vz := zFront + 0.26
		p.brass.addCylinder(
			math3d.Vec3{X: float32(vx - s*0.06), Y: float32(vy), Z: float32(vz)},
			math3d.Vec3{X: float32(vx + s*0.04), Y: float32(vy), Z: float32(vz)},
			0.022, 0.022, 8,
		)
		// Valve wheel rim
		p.crimson.addCylinder(
			math3d.Vec3{X: float32(vx + s*0.03), Y: float32(vy), Z: float32(vz)},
			math3d.Vec3{X: float32(vx + s*0.06), Y: float32(vy), Z: float32(vz)},
			0.11, 0.11, 12,
		)
	}

	// 3. Riveted Brass Arch Crest & Carnival Sunburst Finials atop the pipe towers
	p.brass.addLathe(0, centerTopY+0.14, zFront+0.18, [][2]float64{
		{0.20, 0.00},
		{0.14, 0.14},
		{0.22, 0.30},
		{0.06, 0.46},
		{0.02, 0.62},
	}, 10, true, true)
	for _, sx := range []float64{-sideTowerX, sideTowerX} {
		p.brass.addSphere(sx, sideTopY+0.26, zFront+0.14, 0.13, 0.15, 0.13, 8, 10)
		p.brass.addCylinder(
			math3d.Vec3{X: float32(sx), Y: float32(sideTopY + 0.38), Z: float32(zFront + 0.14)},
			math3d.Vec3{X: float32(sx), Y: float32(sideTopY + 0.62), Z: float32(zFront + 0.14)},
			0.035, 0.008, 8,
		)
	}

	// 4. Rivet Stud Rows along lower crimson cabinet front edges
	for _, s := range []float64{-1, 1} {
		rx := s * (halfW - 0.04)
		for i := 0; i < 6; i++ {
			ry := 0.36 + float64(i)*0.24
			p.brass.addSphere(rx, ry, zFront+0.02, 0.022, 0.022, 0.018, 5, 6)
		}
	}

	// 5. Console Brass Pressure Gauges & Caged Steam-Gauge Lamps
	for _, s := range []float64{-1, 1} {
		gx := s * 0.66
		gy := cheekTopY + 0.14
		gz := zFront + 0.30

		// Brass gauge bezel
		p.brass.addCylinder(
			math3d.Vec3{X: float32(gx), Y: float32(gy), Z: float32(gz - 0.04)},
			math3d.Vec3{X: float32(gx), Y: float32(gy), Z: float32(gz + 0.03)},
			0.095, 0.095, 12,
		)
		// Ivory dial face (or glowing dial when lit)
		dialMesh := p.ivory
		if lit {
			dialMesh = p.glow
		}
		dialMesh.addCylinder(
			math3d.Vec3{X: float32(gx), Y: float32(gy), Z: float32(gz + 0.028)},
			math3d.Vec3{X: float32(gx), Y: float32(gy), Z: float32(gz + 0.036)},
			0.078, 0.078, 12,
		)
		// Gauge needle
		p.iron.addBox(gx-0.008, gy-0.008, gz+0.036, gx+0.052, gy+0.012, gz+0.046)

		// Caged steampunk bulb lamp on outer cheek corner
		lx := s * 0.80
		lz := consoleFrontZ - 0.12
		ly := cheekTopY + 0.05
		p.brass.addCylinder(
			math3d.Vec3{X: float32(lx), Y: float32(ly), Z: float32(lz)},
			math3d.Vec3{X: float32(lx), Y: float32(ly + 0.18), Z: float32(lz)},
			0.048, 0.038, 10,
		)
		// Top lamp cap
		p.brass.addCylinder(
			math3d.Vec3{X: float32(lx), Y: float32(ly + 0.28), Z: float32(lz)},
			math3d.Vec3{X: float32(lx), Y: float32(ly + 0.33), Z: float32(lz)},
			0.055, 0.025, 10,
		)
		if lit {
			p.glow.addSphere(lx, ly+0.23, lz, 0.048, 0.055, 0.048, 6, 8)
		} else {
			p.ivory.addSphere(lx, ly+0.23, lz, 0.046, 0.052, 0.046, 6, 8)
		}
	}
}

// -----------------------------------------------------------------------------
// Build, Scale, Ground & Export
// -----------------------------------------------------------------------------

func morgpBuild(opts morgpOptions) (*scenemodel.Built, morgpReport, error) {
	defW, defD, defH := morgpDefaultDims(opts.Style)
	targetW, targetD, targetH := defW, defD, defH
	if opts.Width > 0 {
		targetW = opts.Width
	}
	if opts.Depth > 0 {
		targetD = opts.Depth
	}
	if opts.Height > 0 {
		targetH = opts.Height
	}

	rng := morgpNewRNG(opts.Seed)
	p := morgpNewParts()

	switch opts.Style {
	case "gothic":
		morgpBuildGothic(p, opts.Bench, opts.Lit, rng)
	case "calliope":
		morgpBuildCalliope(p, opts.Bench, opts.Lit, rng)
	default:
		morgpBuildCathedral(p, opts.Bench, opts.Lit, rng)
	}

	slots := p.slots()
	sx := float32(targetW / defW)
	sy := float32(targetH / defH)
	sz := float32(targetD / defD)

	invSX := float32(1.0 / float64(sx))
	invSY := float32(1.0 / float64(sy))
	invSZ := float32(1.0 / float64(sz))

	// First pass: scale positions & inverse-transpose normals, find minY for exact y = 0 grounding.
	minY := math.Inf(1)
	for _, sl := range slots {
		for i := range sl.mesh.positions {
			pos := sl.mesh.positions[i]
			pos.X *= sx
			pos.Y *= sy
			pos.Z *= sz
			sl.mesh.positions[i] = pos
			if float64(pos.Y) < minY {
				minY = float64(pos.Y)
			}

			n := sl.mesh.normals[i]
			sl.mesh.normals[i] = morgpNormalize(math3d.Vec3{
				X: n.X * invSX,
				Y: n.Y * invSY,
				Z: n.Z * invSZ,
			})
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	yShift := float32(-minY)

	var (
		parts       []scenemodel.Part
		matNames    []string
		totalVerts  int
		totalTris   int
		hasEmissive bool
		bMin        = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		bMax        = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	)

	for _, sl := range slots {
		if len(sl.mesh.indices) == 0 {
			continue
		}
		for i := range sl.mesh.positions {
			sl.mesh.positions[i].Y += yShift
			pos := sl.mesh.positions[i]
			px, py, pz := float64(pos.X), float64(pos.Y), float64(pos.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}

		if sl.spec.emissive.X > 0 || sl.spec.emissive.Y > 0 || sl.spec.emissive.Z > 0 {
			hasEmissive = true
		}

		mesh := render3d.Mesh{
			Positions: sl.mesh.positions,
			Normals:   sl.mesh.normals,
			UVs:       sl.mesh.uvs,
			Indices:   sl.mesh.indices,
		}
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:      sl.spec.name,
				BaseColor: sl.spec.color,
				Roughness: sl.spec.roughness,
				Metallic:  sl.spec.metallic,
				Emissive:  sl.spec.emissive,
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = morgpCleanZero(bMin[axis])
		bMax[axis] = morgpCleanZero(bMax[axis])
	}

	nodeName := "organpipe_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, morgpReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := morgpReport{
		Style:       opts.Style,
		Width:       targetW,
		Depth:       targetD,
		Height:      targetH,
		Bench:       opts.Bench,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func morgpWriteGLB(outPath string, opts morgpOptions) (morgpReport, error) {
	built, rep, err := morgpBuild(opts)
	if err != nil {
		return morgpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return morgpReport{}, fmt.Errorf("gen mesh organpipe: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return morgpReport{}, err
	}
	if err := morgpWriteFileAtomic(outPath, glbBytes); err != nil {
		return morgpReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func morgpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshorganpipe-*.tmp")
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

// -----------------------------------------------------------------------------
// Vector Math Helpers
// -----------------------------------------------------------------------------

func morgpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func morgpAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func morgpSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func morgpScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func morgpCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func morgpLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func morgpNormalize(a math3d.Vec3) math3d.Vec3 {
	l := morgpLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func morgpBasis(dir math3d.Vec3) (u, v math3d.Vec3) {
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	u = morgpNormalize(morgpCross(ref, dir))
	v = morgpNormalize(morgpCross(dir, u))
	return u, v
}
