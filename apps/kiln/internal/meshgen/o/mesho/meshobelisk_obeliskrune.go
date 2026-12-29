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
	mobkrDefaultStyle = "egyptian"
	mobkrDefaultSeed  = int64(1)
	mobkrMinWidth     = 0.8
	mobkrMaxWidth     = 10.0
	mobkrMinDepth     = 0.8
	mobkrMaxDepth     = 10.0
	mobkrMinHeight    = 2.0
	mobkrMaxHeight    = 20.0
)

// mobkrCommand builds the torchlit-egyptian, arcane and cursed styles of kiln gen mesh obelisk, the models kiln gen mesh obeliskrune made before it was merged into obelisk.
var mobkrCommand = &clikit.Command{
	Name:   "meshobelisk",
	Define: mobkrDefine,
}

type mobkrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mobkrReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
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

type mobkrResult struct {
	clikit.Result
	mobkrReport
}

func mobkrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mobkrDefaultStyle, "obelisk `style`: egyptian, arcane, or cursed")
	fs.Float64Var(&width, "width", 0, "overall obelisk `width` in meters (0 = style default, or 0.8..10.0)")
	fs.Float64Var(&depth, "depth", 0, "overall obelisk `depth` in meters (0 = style default, or 0.8..10.0)")
	fs.Float64Var(&height, "height", 0, "overall obelisk `height` in meters (0 = style default, or 2.0..20.0)")
	fs.BoolVar(&lit, "lit", true, "include glowing carved rune inscriptions, braziers, and levitating energy core")
	fs.Int64Var(&seed, "seed", mobkrDefaultSeed, "deterministic PRNG `seed` for rune glyphs, fractures, and ornament variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh obelisk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh obelisk needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mobkrValidStyle(styleNorm) {
			return clikit.Usagef("-style must be egyptian, arcane, or cursed, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mobkrMinWidth || width > mobkrMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%v, %v], got %v", mobkrMinWidth, mobkrMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < mobkrMinDepth || depth > mobkrMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%v, %v], got %v", mobkrMinDepth, mobkrMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < mobkrMinHeight || height > mobkrMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%v, %v], got %v", mobkrMinHeight, mobkrMaxHeight, height)
		}

		opts := mobkrOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mobkrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mobkrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshobelisk"},
			mobkrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mobkrValidStyle(style string) bool {
	switch style {
	case "egyptian", "arcane", "cursed":
		return true
	default:
		return false
	}
}

func mobkrDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "arcane":
		return 2.60, 2.60, 6.40
	case "cursed":
		return 2.80, 2.80, 7.20
	default: // egyptian
		return 2.40, 2.40, 6.80
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mobkrRNG struct {
	state uint64
}

func mobkrNewRNG(seed int64) *mobkrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mobkrRNG{state: s}
}

func (r *mobkrRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mobkrRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mobkrRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

func (r *mobkrRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// -----------------------------------------------------------------------------
// Material Palette & Slots
// -----------------------------------------------------------------------------

type mobkrMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

type mobkrSlot struct {
	spec mobkrMatSpec
	mesh *mobkrMesh
}

type mobkrParts struct {
	roseGranite *mobkrMesh
	sandstone   *mobkrMesh
	gildedGold  *mobkrMesh
	agedBronze  *mobkrMesh
	runicBasalt *mobkrMesh
	carvedSlate *mobkrMesh
	arcaneBrass *mobkrMesh
	obsidian    *mobkrMesh
	ashenBasalt *mobkrMesh
	forgedIron  *mobkrMesh
	solarFlame  *mobkrMesh
	arcaneCyan  *mobkrMesh
	cursedRift  *mobkrMesh
}

func mobkrNewParts() *mobkrParts {
	return &mobkrParts{
		roseGranite: &mobkrMesh{},
		sandstone:   &mobkrMesh{},
		gildedGold:  &mobkrMesh{},
		agedBronze:  &mobkrMesh{},
		runicBasalt: &mobkrMesh{},
		carvedSlate: &mobkrMesh{},
		arcaneBrass: &mobkrMesh{},
		obsidian:    &mobkrMesh{},
		ashenBasalt: &mobkrMesh{},
		forgedIron:  &mobkrMesh{},
		solarFlame:  &mobkrMesh{},
		arcaneCyan:  &mobkrMesh{},
		cursedRift:  &mobkrMesh{},
	}
}

func (p *mobkrParts) slots() []mobkrSlot {
	return []mobkrSlot{
		{
			spec: mobkrMatSpec{
				name:      "rose_granite",
				color:     math3d.Vec4{X: 0.64, Y: 0.47, Z: 0.41, W: 1},
				roughness: 0.78,
				metallic:  0.03,
			},
			mesh: p.roseGranite,
		},
		{
			spec: mobkrMatSpec{
				name:      "weathered_sandstone",
				color:     math3d.Vec4{X: 0.74, Y: 0.64, Z: 0.48, W: 1},
				roughness: 0.86,
				metallic:  0.02,
			},
			mesh: p.sandstone,
		},
		{
			spec: mobkrMatSpec{
				name:      "gilded_gold",
				color:     math3d.Vec4{X: 0.94, Y: 0.76, Z: 0.26, W: 1},
				roughness: 0.20,
				metallic:  0.95,
			},
			mesh: p.gildedGold,
		},
		{
			spec: mobkrMatSpec{
				name:      "aged_bronze",
				color:     math3d.Vec4{X: 0.50, Y: 0.37, Z: 0.22, W: 1},
				roughness: 0.38,
				metallic:  0.86,
			},
			mesh: p.agedBronze,
		},
		{
			spec: mobkrMatSpec{
				name:      "runic_basalt",
				color:     math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.22, W: 1},
				roughness: 0.74,
				metallic:  0.06,
			},
			mesh: p.runicBasalt,
		},
		{
			spec: mobkrMatSpec{
				name:      "carved_slate",
				color:     math3d.Vec4{X: 0.28, Y: 0.32, Z: 0.38, W: 1},
				roughness: 0.80,
				metallic:  0.04,
			},
			mesh: p.carvedSlate,
		},
		{
			spec: mobkrMatSpec{
				name:      "arcane_brass",
				color:     math3d.Vec4{X: 0.80, Y: 0.63, Z: 0.28, W: 1},
				roughness: 0.25,
				metallic:  0.92,
			},
			mesh: p.arcaneBrass,
		},
		{
			spec: mobkrMatSpec{
				name:      "cracked_obsidian",
				color:     math3d.Vec4{X: 0.09, Y: 0.08, Z: 0.12, W: 1},
				roughness: 0.28,
				metallic:  0.14,
			},
			mesh: p.obsidian,
		},
		{
			spec: mobkrMatSpec{
				name:      "ashen_basalt",
				color:     math3d.Vec4{X: 0.21, Y: 0.20, Z: 0.22, W: 1},
				roughness: 0.88,
				metallic:  0.03,
			},
			mesh: p.ashenBasalt,
		},
		{
			spec: mobkrMatSpec{
				name:      "forged_iron",
				color:     math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1},
				roughness: 0.42,
				metallic:  0.88,
			},
			mesh: p.forgedIron,
		},
		{
			spec: mobkrMatSpec{
				name:      "solar_flame",
				color:     math3d.Vec4{X: 1.00, Y: 0.72, Z: 0.18, W: 1},
				roughness: 0.22,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.85, Y: 1.55, Z: 0.28},
			},
			mesh: p.solarFlame,
		},
		{
			spec: mobkrMatSpec{
				name:      "arcane_cyan",
				color:     math3d.Vec4{X: 0.18, Y: 0.86, Z: 1.00, W: 1},
				roughness: 0.16,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 0.42, Y: 2.45, Z: 3.20},
			},
			mesh: p.arcaneCyan,
		},
		{
			spec: mobkrMatSpec{
				name:      "cursed_rift",
				color:     math3d.Vec4{X: 0.90, Y: 0.16, Z: 0.54, W: 1},
				roughness: 0.18,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.95, Y: 0.30, Z: 1.85},
			},
			mesh: p.cursedRift,
		},
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder Primitives
// -----------------------------------------------------------------------------

type mobkrMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mobkrMesh) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, mobkrNormalize(n))
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mobkrMesh) addTri(a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	n := mobkrNormalize(mobkrCross(mobkrSub(b, a), mobkrSub(c, a)))
	i0 := m.addVert(a, n, ua.X, ua.Y)
	i1 := m.addVert(b, n, ub.X, ub.Y)
	i2 := m.addVert(c, n, uc.X, uc.Y)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mobkrMesh) addQuad(a, b, c, d math3d.Vec3, uScale, vScale float32) {
	n := mobkrNormalize(mobkrCross(mobkrSub(b, a), mobkrSub(c, a)))
	i0 := m.addVert(a, n, 0, 0)
	i1 := m.addVert(b, n, uScale, 0)
	i2 := m.addVert(c, n, uScale, vScale)
	i3 := m.addVert(d, n, 0, vScale)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

// addBox adds an axis-aligned box with bounds [x0,x1] x [y0,y1] x [z0,z1].
func (m *mobkrMesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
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

// addTaperedBox adds a box whose bottom rectangle [bx0,bx1]x[bz0,bz1] at y0 tapers
// linearly to top rectangle [tx0,tx1]x[tz0,tz1] at y1.
func (m *mobkrMesh) addTaperedBox(bx0, bz0, bx1, bz1, y0, tx0, tz0, tx1, tz1, y1 float64) {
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

	m.addQuad(b01, b11, t11, t01, w, h) // +Z front
	m.addQuad(b10, b00, t00, t10, w, h) // -Z back
	m.addQuad(b11, b10, t10, t11, d, h) // +X right
	m.addQuad(b00, b01, t01, t00, d, h) // -X left
	m.addQuad(t01, t11, t10, t00, w, d) // +Y top
	m.addQuad(b00, b10, b11, b01, w, d) // -Y bottom
}

// addRotatedTaperedPrism adds a tapered 4-sided prism centered at (cx, cy, cz) rotated
// by Euler angles (yaw, pitch, roll in radians).
func (m *mobkrMesh) addRotatedTaperedPrism(cx, cy, cz, botHalfW, botHalfD, topHalfW, topHalfD, height, yaw, pitch, roll float64) {
	if height <= 0 {
		return
	}
	hh := height * 0.5
	xform := func(lx, ly, lz float64) math3d.Vec3 {
		v := mobkrRotateEuler(math3d.Vec3{X: float32(lx), Y: float32(ly), Z: float32(lz)}, yaw, pitch, roll)
		return math3d.Vec3{X: v.X + float32(cx), Y: v.Y + float32(cy), Z: v.Z + float32(cz)}
	}

	b00 := xform(-botHalfW, -hh, -botHalfD)
	b10 := xform(botHalfW, -hh, -botHalfD)
	b11 := xform(botHalfW, -hh, botHalfD)
	b01 := xform(-botHalfW, -hh, botHalfD)

	t00 := xform(-topHalfW, hh, -topHalfD)
	t10 := xform(topHalfW, hh, -topHalfD)
	t11 := xform(topHalfW, hh, topHalfD)
	t01 := xform(-topHalfW, hh, topHalfD)

	w := float32(botHalfW + topHalfW)
	d := float32(botHalfD + topHalfD)
	h := float32(height)

	m.addQuad(b01, b11, t11, t01, w, h)
	m.addQuad(b10, b00, t00, t10, w, h)
	m.addQuad(b11, b10, t10, t11, d, h)
	m.addQuad(b00, b01, t01, t00, d, h)
	m.addQuad(t01, t11, t10, t00, w, d)
	m.addQuad(b00, b10, b11, b01, w, d)
}

// addRotatedBox adds a rotated box centered at (cx, cy, cz) with half-extents (hx, hy, hz).
func (m *mobkrMesh) addRotatedBox(cx, cy, cz, hx, hy, hz, yaw, pitch, roll float64) {
	m.addRotatedTaperedPrism(cx, cy, cz, hx, hz, hx, hz, hy*2, yaw, pitch, roll)
}

// addPyramidion adds a pointed 4-sided pyramidion centered at (cx, cz) from y0 to yApex.
func (m *mobkrMesh) addPyramidion(cx, cz, y0, halfW, halfD, yApex, yaw, pitch, roll float64) {
	if yApex <= y0 || halfW <= 0 || halfD <= 0 {
		return
	}
	cy := (y0 + yApex) * 0.5
	botY := y0 - cy
	topY := yApex - cy
	xform := func(lx, ly, lz float64) math3d.Vec3 {
		v := mobkrRotateEuler(math3d.Vec3{X: float32(lx), Y: float32(ly), Z: float32(lz)}, yaw, pitch, roll)
		return math3d.Vec3{X: v.X + float32(cx), Y: v.Y + float32(cy), Z: v.Z + float32(cz)}
	}

	b00 := xform(-halfW, botY, -halfD)
	b10 := xform(halfW, botY, -halfD)
	b11 := xform(halfW, botY, halfD)
	b01 := xform(-halfW, botY, halfD)
	apex := xform(0, topY, 0)

	u0 := math3d.Vec2{X: 0, Y: 0}
	u1 := math3d.Vec2{X: 1, Y: 0}
	uTop := math3d.Vec2{X: 0.5, Y: 1}

	m.addTri(b01, b11, apex, u0, u1, uTop) // +Z
	m.addTri(b10, b00, apex, u0, u1, uTop) // -Z
	m.addTri(b11, b10, apex, u0, u1, uTop) // +X
	m.addTri(b00, b01, apex, u0, u1, uTop) // -X
	m.addQuad(b00, b10, b11, b01, float32(halfW*2), float32(halfD*2))
}

// addOctahedron adds a faceted diamond/crystal octahedron centered at (cx, cy, cz).
func (m *mobkrMesh) addOctahedron(cx, cy, cz, rx, ry, rz, yaw, pitch, roll float64) {
	if rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	xform := func(lx, ly, lz float64) math3d.Vec3 {
		v := mobkrRotateEuler(math3d.Vec3{X: float32(lx), Y: float32(ly), Z: float32(lz)}, yaw, pitch, roll)
		return math3d.Vec3{X: v.X + float32(cx), Y: v.Y + float32(cy), Z: v.Z + float32(cz)}
	}

	top := xform(0, ry, 0)
	bot := xform(0, -ry, 0)
	ring := [4]math3d.Vec3{
		xform(rx, 0, 0),
		xform(0, 0, -rz),
		xform(-rx, 0, 0),
		xform(0, 0, rz),
	}
	u0 := math3d.Vec2{X: 0, Y: 0}
	u1 := math3d.Vec2{X: 1, Y: 0}
	uTip := math3d.Vec2{X: 0.5, Y: 1}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		m.addTri(ring[i], ring[j], top, u0, u1, uTip)
		m.addTri(ring[j], ring[i], bot, u0, u1, uTip)
	}
}

// addCylinder adds a capped tapered cylinder between p0 and p1 with radii r0 and r1.
func (m *mobkrMesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	axis := mobkrSub(p1, p0)
	length := mobkrLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mobkrNormalize(axis)
	u, v := mobkrBasis(dir)

	slope := float32((r0 - r1) / length)
	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	radDir := make([]math3d.Vec3, segs)

	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		rd := mobkrAdd(mobkrScale(u, ca), mobkrScale(v, sa))
		radDir[i] = rd
		ring0[i] = mobkrAdd(p0, mobkrScale(rd, float32(r0)))
		ring1[i] = mobkrAdd(p1, mobkrScale(rd, float32(r1)))
	}

	vLen := float32(length)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		n0 := mobkrNormalize(mobkrAdd(radDir[i], mobkrScale(dir, slope)))
		n1 := mobkrNormalize(mobkrAdd(radDir[j], mobkrScale(dir, slope)))

		i0 := m.addVert(ring0[i], n0, u0, 0)
		i1 := m.addVert(ring0[j], n1, u1, 0)
		i2 := m.addVert(ring1[j], n1, u1, vLen)
		i3 := m.addVert(ring1[i], n0, u0, vLen)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
	}

	if r0 > 1e-5 {
		negDir := mobkrScale(dir, -1)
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

// addLathe revolves a profile of (radius, yOffset) pairs around vertical axis at (cx, cy, cz).
func (m *mobkrMesh) addLathe(cx, cy, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)
	rings := make([][]math3d.Vec3, nProf)
	for pIdx, pt := range profile {
		r, y := pt[0], cy+pt[1]
		ring := make([]math3d.Vec3, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ring[i] = math3d.Vec3{
				X: float32(cx + r*math.Cos(ang)),
				Y: float32(y),
				Z: float32(cz + r*math.Sin(ang)),
			}
		}
		rings[pIdx] = ring
	}

	for pIdx := 0; pIdx < nProf-1; pIdx++ {
		dr := profile[pIdx+1][0] - profile[pIdx][0]
		dy := profile[pIdx+1][1] - profile[pIdx][1]
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-6 {
			continue
		}
		nr := float32(dy / segLen)
		ny := float32(-dr / segLen)
		v0 := float32(pIdx) / float32(nProf-1)
		v1 := float32(pIdx+1) / float32(nProf-1)

		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(j) / float64(segs)
			n0 := mobkrNormalize(math3d.Vec3{X: nr * float32(math.Cos(a0)), Y: ny, Z: nr * float32(math.Sin(a0))})
			n1 := mobkrNormalize(math3d.Vec3{X: nr * float32(math.Cos(a1)), Y: ny, Z: nr * float32(math.Sin(a1))})
			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)

			i0 := m.addVert(rings[pIdx][i], n0, u0, v0)
			i1 := m.addVert(rings[pIdx][j], n1, u1, v0)
			i2 := m.addVert(rings[pIdx+1][j], n1, u1, v1)
			i3 := m.addVert(rings[pIdx+1][i], n0, u0, v1)
			m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
		}
	}

	if capBottom && profile[0][0] > 1e-5 {
		down := math3d.Vec3{Y: -1}
		cIdx := m.addVert(math3d.Vec3{X: float32(cx), Y: float32(cy + profile[0][1]), Z: float32(cz)}, down, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			v0 := m.addVert(rings[0][i], down, 0, 0)
			v1 := m.addVert(rings[0][j], down, 1, 0)
			m.indices = append(m.indices, cIdx, v0, v1)
		}
	}
	if capTop && profile[nProf-1][0] > 1e-5 {
		up := math3d.Vec3{Y: 1}
		cIdx := m.addVert(math3d.Vec3{X: float32(cx), Y: float32(cy + profile[nProf-1][1]), Z: float32(cz)}, up, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			v0 := m.addVert(rings[nProf-1][i], up, 0, 0)
			v1 := m.addVert(rings[nProf-1][j], up, 1, 0)
			m.indices = append(m.indices, cIdx, v1, v0)
		}
	}
}

// addTorus adds a torus centered at center whose hole axis is axis.
func (m *mobkrMesh) addTorus(center, axis math3d.Vec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	ax := mobkrNormalize(axis)
	u, v := mobkrBasis(ax)

	grid := make([][]uint32, majorSegs)
	for i := 0; i < majorSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := float32(math.Cos(theta)), float32(math.Sin(theta))
		radDir := mobkrAdd(mobkrScale(u, ct), mobkrScale(v, st))
		ringCenter := mobkrAdd(center, mobkrScale(radDir, float32(majorR)))

		row := make([]uint32, minorSegs)
		for j := 0; j < minorSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := float32(math.Cos(phi)), float32(math.Sin(phi))
			norm := mobkrNormalize(mobkrAdd(mobkrScale(radDir, cp), mobkrScale(ax, sp)))
			pos := mobkrAdd(ringCenter, mobkrScale(norm, float32(minorR)))
			row[j] = m.addVert(pos, norm, float32(i)/float32(majorSegs), float32(j)/float32(minorSegs))
		}
		grid[i] = row
	}

	for i := 0; i < majorSegs; i++ {
		in := (i + 1) % majorSegs
		for j := 0; j < minorSegs; j++ {
			jn := (j + 1) % minorSegs
			v00 := grid[i][j]
			v10 := grid[in][j]
			v11 := grid[in][jn]
			v01 := grid[i][jn]
			m.indices = append(m.indices, v00, v10, v11, v00, v11, v01)
		}
	}
}

// addChain adds interlocking forged chain links from p0 to p1 with gentle catenary sag.
func (m *mobkrMesh) addChain(p0, p1 math3d.Vec3, linkR, wireR, sag float64, links int) {
	if links < 2 {
		links = 2
	}
	span := mobkrSub(p1, p0)
	dir := mobkrNormalize(span)
	u, v := mobkrBasis(dir)

	for i := 0; i < links; i++ {
		t := (float64(i) + 0.5) / float64(links)
		pos := mobkrAdd(p0, mobkrScale(span, float32(t)))
		// Catenary-like downward sag strongest at midpoint.
		pos.Y -= float32(4.0 * sag * t * (1.0 - t))
		axis := u
		if i%2 == 1 {
			axis = v
		}
		m.addTorus(pos, axis, linkR, wireR, 10, 6)
	}
}

// -----------------------------------------------------------------------------
// Shared Architectural Sub-Components
// -----------------------------------------------------------------------------

// mobkrAddBrazierFlame builds a stylized multi-tongue emissive flame cluster.
func mobkrAddBrazierFlame(flame *mobkrMesh, cx, cy, cz, scale float64, rng *mobkrRNG) {
	// Central glowing core
	flame.addOctahedron(cx, cy+0.09*scale, cz, 0.11*scale, 0.18*scale, 0.11*scale, rng.rangeF(0, math.Pi), 0, 0)
	// Outer flickering tongues
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + rng.rangeF(-0.25, 0.25)
		r := 0.055 * scale
		tx := cx + math.Cos(ang)*r
		tz := cz + math.Sin(ang)*r
		h := rng.rangeF(0.14, 0.23) * scale
		flame.addOctahedron(tx, cy+h*0.55, tz, 0.055*scale, h*0.65, 0.055*scale, ang, rng.rangeF(-0.18, 0.18), 0)
	}
}

// mobkrAddFaceRuneBand adds procedural carved geometric glyphs along one vertical face of
// a tapered 4-sided shaft. faceIdx: 0=+Z, 1=-Z, 2=+X, 3=-X.
func mobkrAddFaceRuneBand(
	trimMesh, glowMesh *mobkrMesh,
	faceIdx int,
	yStart, yEnd float64,
	botHalf, topHalf float64,
	lit bool,
	rng *mobkrRNG,
) {
	glyphCount := 7
	stepY := (yEnd - yStart) / float64(glyphCount)

	for g := 0; g < glyphCount; g++ {
		yg := yStart + (float64(g)+0.5)*stepY
		t := (yg - yStart) / (yEnd - yStart)
		halfAtY := botHalf + (topHalf-botHalf)*t
		glyphW := halfAtY * 0.42
		glyphH := stepY * 0.62
		protrude := 0.022

		place := func(mesh *mobkrMesh, uOff, vOff, w, h, depth float64) {
			switch faceIdx {
			case 0: // +Z
				mesh.addBox(uOff-w*0.5, yg+vOff-h*0.5, halfAtY, uOff+w*0.5, yg+vOff+h*0.5, halfAtY+depth)
			case 1: // -Z
				mesh.addBox(uOff-w*0.5, yg+vOff-h*0.5, -halfAtY-depth, uOff+w*0.5, yg+vOff+h*0.5, -halfAtY)
			case 2: // +X
				mesh.addBox(halfAtY, yg+vOff-h*0.5, uOff-w*0.5, halfAtY+depth, yg+vOff+h*0.5, uOff+w*0.5)
			case 3: // -X
				mesh.addBox(-halfAtY-depth, yg+vOff-h*0.5, uOff-w*0.5, -halfAtY, yg+vOff+h*0.5, uOff+w*0.5)
			}
		}

		pattern := rng.intN(4)
		target := trimMesh
		if lit && glowMesh != nil {
			target = glowMesh
		}

		switch pattern {
		case 0: // Ankh / solar cross glyph
			place(target, 0, 0, glyphW*0.24, glyphH*0.92, protrude)
			place(target, 0, glyphH*0.18, glyphW*0.92, glyphH*0.20, protrude)
			place(trimMesh, 0, -glyphH*0.30, glyphW*0.64, glyphH*0.14, protrude*0.8)
		case 1: // Twin vertical rune bars + central diamond node
			place(target, -glyphW*0.34, 0, glyphW*0.18, glyphH*0.88, protrude)
			place(target, glyphW*0.34, 0, glyphW*0.18, glyphH*0.88, protrude)
			place(trimMesh, 0, 0, glyphW*0.42, glyphH*0.22, protrude*1.1)
		case 2: // Stepped pyramid / chevron bars
			place(target, 0, glyphH*0.26, glyphW*0.88, glyphH*0.18, protrude)
			place(target, 0, 0, glyphW*0.60, glyphH*0.18, protrude)
			place(target, 0, -glyphH*0.26, glyphW*0.34, glyphH*0.18, protrude)
		case 3: // Framed eye / cartouche tablet
			place(trimMesh, 0, glyphH*0.34, glyphW*0.86, glyphH*0.14, protrude*0.85)
			place(trimMesh, 0, -glyphH*0.34, glyphW*0.86, glyphH*0.14, protrude*0.85)
			place(target, 0, 0, glyphW*0.48, glyphH*0.34, protrude*1.05)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 1: Egyptian Gilded Pyramidion Obelisk
// -----------------------------------------------------------------------------

func mobkrBuildEgyptian(p *mobkrParts, lit bool, rng *mobkrRNG) {
	// 1. Stepped sandstone & rose-granite pedestal plinth (y = 0 .. 1.08)
	// Tier 1: wide weathered sandstone foundation slab
	p.sandstone.addBox(-1.20, 0.00, -1.20, 1.20, 0.24, 1.20)
	p.sandstone.addTaperedBox(-1.20, -1.20, 1.20, 1.20, 0.24, -1.10, -1.10, 1.10, 1.10, 0.30)

	// Tier 2: carved rose-granite podium with recessed sandstone side tablets
	p.roseGranite.addBox(-0.96, 0.30, -0.96, 0.96, 0.64, 0.96)
	for _, sign := range []float64{-1, 1} {
		// Recessed sandstone decorative slabs on +Z/-Z and +X/-X
		p.sandstone.addBox(-0.62, 0.36, sign*0.95, 0.62, 0.58, sign*0.985)
		p.sandstone.addBox(sign*0.95, 0.36, -0.62, sign*0.985, 0.58, 0.62)
		// Aged bronze frame bars along the podium
		p.agedBronze.addBox(-0.66, 0.58, sign*0.96, 0.66, 0.62, sign*1.00)
		p.agedBronze.addBox(sign*0.96, 0.58, -0.66, sign*1.00, 0.62, 0.66)
	}

	// Tier 3: tapered plinth neck + projecting aged-bronze cavetto cornice
	p.roseGranite.addTaperedBox(-0.76, -0.76, 0.76, 0.76, 0.64, -0.60, -0.60, 0.60, 0.60, 0.90)
	// Cavetto cornice flares outward in bronze then steps inward to seat the shaft
	p.agedBronze.addTaperedBox(-0.62, -0.62, 0.62, 0.62, 0.90, -0.74, -0.74, 0.74, 0.74, 1.02)
	p.agedBronze.addBox(-0.75, 1.02, -0.75, 0.75, 1.07, 0.75)
	p.gildedGold.addBox(-0.58, 1.07, -0.58, 0.58, 1.11, 0.58)

	// 2. Four corner bronze offering bowl braziers on Tier 1
	brazierProfile := [][2]float64{
		{0.16, 0.00},
		{0.14, 0.05},
		{0.08, 0.14},
		{0.07, 0.24},
		{0.12, 0.30},
		{0.21, 0.40},
		{0.23, 0.44},
		{0.19, 0.44},
		{0.16, 0.38},
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx, bz := sx*0.98, sz*0.98
			// Carved sandstone corner plinth block
			p.sandstone.addBox(bx-0.19, 0.24, bz-0.19, bx+0.19, 0.38, bz+0.19)
			// Lathed aged-bronze offering bowl
			p.agedBronze.addLathe(bx, 0.38, bz, brazierProfile, 14, true, true)
			// Gilded rim collar
			p.gildedGold.addTorus(math3d.Vec3{X: float32(bx), Y: 0.80, Z: float32(bz)}, math3d.Vec3{Y: 1}, 0.21, 0.018, 16, 6)
			if lit {
				mobkrAddBrazierFlame(p.solarFlame, bx, 0.80, bz, 0.95, rng)
			}
		}
	}

	// 3. Tall tapered 4-sided rose-granite obelisk shaft (y = 1.11 .. 5.75)
	shaftY0, shaftY1 := 1.11, 5.75
	botHalf, topHalf := 0.49, 0.31
	p.roseGranite.addTaperedBox(-botHalf, -botHalf, botHalf, botHalf, shaftY0, -topHalf, -topHalf, topHalf, topHalf, shaftY1)

	// Horizontal carved sandstone/bronze collar bands dividing the shaft into ceremonial tiers
	bandYs := []float64{2.05, 3.25, 4.45, 5.45}
	for _, by := range bandYs {
		t := (by - shaftY0) / (shaftY1 - shaftY0)
		hAtY := botHalf + (topHalf-botHalf)*t
		p.agedBronze.addBox(-hAtY-0.025, by-0.035, -hAtY-0.025, hAtY+0.025, by+0.035, hAtY+0.025)
		p.gildedGold.addBox(-hAtY-0.032, by-0.012, -hAtY-0.032, hAtY+0.032, by+0.012, hAtY+0.032)
	}

	// Vertical cartouche frame ribs and procedural hieroglyphic bands on all 4 faces
	for face := 0; face < 4; face++ {
		// Vertical bronze border pilasters framing each face's cartouche column
		for _, side := range []float64{-1, 1} {
			uBot := side * botHalf * 0.56
			uTop := side * topHalf * 0.56
			var p0, p1 math3d.Vec3
			switch face {
			case 0: // +Z
				p0 = math3d.Vec3{X: float32(uBot), Y: float32(shaftY0 + 0.15), Z: float32(botHalf + 0.012)}
				p1 = math3d.Vec3{X: float32(uTop), Y: float32(shaftY1 - 0.15), Z: float32(topHalf + 0.012)}
			case 1: // -Z
				p0 = math3d.Vec3{X: float32(uBot), Y: float32(shaftY0 + 0.15), Z: float32(-botHalf - 0.012)}
				p1 = math3d.Vec3{X: float32(uTop), Y: float32(shaftY1 - 0.15), Z: float32(-topHalf - 0.012)}
			case 2: // +X
				p0 = math3d.Vec3{X: float32(botHalf + 0.012), Y: float32(shaftY0 + 0.15), Z: float32(uBot)}
				p1 = math3d.Vec3{X: float32(topHalf + 0.012), Y: float32(shaftY1 - 0.15), Z: float32(uTop)}
			case 3: // -X
				p0 = math3d.Vec3{X: float32(-botHalf - 0.012), Y: float32(shaftY0 + 0.15), Z: float32(uBot)}
				p1 = math3d.Vec3{X: float32(-topHalf - 0.012), Y: float32(shaftY1 - 0.15), Z: float32(uTop)}
			}
			p.agedBronze.addCylinder(p0, p1, 0.018, 0.014, 6)
		}

		// Carved cartouche hieroglyphs
		mobkrAddFaceRuneBand(p.gildedGold, p.solarFlame, face, shaftY0+0.35, shaftY1-0.40, botHalf, topHalf, lit, rng)
	}

	// Front dedication winged-sun lintel plaque (+Z face)
	p.agedBronze.addBox(-0.34, 1.24, botHalf-0.01, 0.34, 1.50, botHalf+0.045)
	p.gildedGold.addTorus(math3d.Vec3{X: 0, Y: 1.37, Z: float32(botHalf + 0.045)}, math3d.Vec3{Z: 1}, 0.075, 0.018, 12, 6)

	// 4. Gleaming gilded gold pyramidion apex cap (y = 5.75 .. 6.80)
	p.agedBronze.addBox(-topHalf-0.04, 5.75, -topHalf-0.04, topHalf+0.04, 5.84, topHalf+0.04)
	p.gildedGold.addPyramidion(0, 0, 5.84, topHalf+0.01, topHalf+0.01, 6.72, 0, 0, 0)

	// Raised gold corner edge ribs along the pyramidion
	apexPt := math3d.Vec3{X: 0, Y: 6.74, Z: 0}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			basePt := math3d.Vec3{X: float32(sx * (topHalf + 0.02)), Y: 5.84, Z: float32(sz * (topHalf + 0.02))}
			p.agedBronze.addCylinder(basePt, apexPt, 0.020, 0.010, 6)
		}
	}
	// Solar finial orb at the apex
	p.gildedGold.addOctahedron(0, 6.74, 0, 0.055, 0.06, 0.055, 0, 0, 0)
	if lit {
		p.solarFlame.addTorus(math3d.Vec3{Y: 5.84}, math3d.Vec3{Y: 1}, topHalf+0.05, 0.014, 16, 6)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Arcane Waypoint Runestone Obelisk
// -----------------------------------------------------------------------------

func mobkrBuildArcane(p *mobkrParts, lit bool, rng *mobkrRNG) {
	// 1. Stepped dark basalt & carved slate waypoint dais (y = 0 .. 1.02)
	p.runicBasalt.addBox(-1.30, 0.00, -1.30, 1.30, 0.22, 1.30)
	p.carvedSlate.addTaperedBox(-1.24, -1.24, 1.24, 1.24, 0.22, -1.14, -1.14, 1.14, 1.14, 0.30)

	// Tier 2: carved slate dais with arcane brass ley-line floor conduits
	p.carvedSlate.addBox(-0.98, 0.30, -0.98, 0.98, 0.58, 0.98)
	// Diagonal brass ley-lines connecting shaft to the 4 corner conduits
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := math3d.Vec3{X: float32(sx * 0.45), Y: 0.59, Z: float32(sz * 0.45)}
			p1 := math3d.Vec3{X: float32(sx * 1.02), Y: 0.34, Z: float32(sz * 1.02)}
			p.arcaneBrass.addCylinder(p0, p1, 0.032, 0.032, 6)
			if lit {
				p0g := math3d.Vec3{X: p0.X, Y: p0.Y + 0.025, Z: p0.Z}
				p1g := math3d.Vec3{X: p1.X, Y: p1.Y + 0.025, Z: p1.Z}
				p.arcaneCyan.addCylinder(p0g, p1g, 0.014, 0.014, 6)
			}
		}
	}

	// Tier 3: tapered basalt socket with 4 arcane brass buttress fins
	p.runicBasalt.addTaperedBox(-0.76, -0.76, 0.76, 0.76, 0.58, -0.56, -0.56, 0.56, 0.56, 0.96)
	p.arcaneBrass.addBox(-0.62, 0.96, -0.62, 0.62, 1.02, 0.62)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		cx, cz := math.Cos(ang)*0.68, math.Sin(ang)*0.68
		p.arcaneBrass.addRotatedBox(cx, 0.80, cz, 0.16, 0.24, 0.055, ang, 0, -0.35)
	}

	// 2. Four corner arcane mana conduit braziers
	chaliceProfile := [][2]float64{
		{0.15, 0.00},
		{0.10, 0.12},
		{0.07, 0.30},
		{0.16, 0.42},
		{0.19, 0.48},
		{0.14, 0.48},
		{0.11, 0.41},
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx, bz := sx*1.04, sz*1.04
			p.runicBasalt.addBox(bx-0.18, 0.22, bz-0.18, bx+0.18, 0.42, bz+0.18)
			p.arcaneBrass.addLathe(bx, 0.42, bz, chaliceProfile, 12, true, true)
			// 3 upward brass focusing prongs around each chalice
			for k := 0; k < 3; k++ {
				ka := float64(k)*2.0*math.Pi/3.0 + rng.rangeF(-0.1, 0.1)
				p0 := math3d.Vec3{X: float32(bx + math.Cos(ka)*0.16), Y: 0.88, Z: float32(bz + math.Sin(ka)*0.16)}
				p1 := math3d.Vec3{X: float32(bx + math.Cos(ka)*0.11), Y: 1.12, Z: float32(bz + math.Sin(ka)*0.11)}
				p.arcaneBrass.addCylinder(p0, p1, 0.016, 0.008, 6)
			}
			if lit {
				p.arcaneCyan.addOctahedron(bx, 1.02, bz, 0.085, 0.15, 0.085, rng.rangeF(0, math.Pi), 0, 0)
			}
		}
	}

	// 3. Tall tapered dark runic basalt shaft (y = 1.02 .. 5.10)
	shaftY0, shaftY1 := 1.02, 5.10
	botHalf, topHalf := 0.48, 0.30
	p.runicBasalt.addTaperedBox(-botHalf, -botHalf, botHalf, botHalf, shaftY0, -topHalf, -topHalf, topHalf, topHalf, shaftY1)

	// Chamfered corner carved-slate rib pilasters
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := math3d.Vec3{X: float32(sx * (botHalf + 0.02)), Y: float32(shaftY0), Z: float32(sz * (botHalf + 0.02))}
			p1 := math3d.Vec3{X: float32(sx * (topHalf + 0.02)), Y: float32(shaftY1), Z: float32(sz * (topHalf + 0.02))}
			p.carvedSlate.addCylinder(p0, p1, 0.062, 0.044, 6)
		}
	}

	// Horizontal arcane brass collar rings
	for _, by := range []float64{1.95, 3.05, 4.15, 4.95} {
		t := (by - shaftY0) / (shaftY1 - shaftY0)
		hAtY := botHalf + (topHalf-botHalf)*t
		p.arcaneBrass.addBox(-hAtY-0.04, by-0.04, -hAtY-0.04, hAtY+0.04, by+0.04, hAtY+0.04)
	}

	// Recessed vertical rune channels & glowing cyan-blue vertical rune inlays on all 4 faces
	for face := 0; face < 4; face++ {
		// Central glowing vertical conduit channel
		if lit {
			var c0, c1 math3d.Vec3
			switch face {
			case 0:
				c0 = math3d.Vec3{X: 0, Y: float32(shaftY0 + 0.12), Z: float32(botHalf + 0.015)}
				c1 = math3d.Vec3{X: 0, Y: float32(shaftY1 - 0.10), Z: float32(topHalf + 0.015)}
			case 1:
				c0 = math3d.Vec3{X: 0, Y: float32(shaftY0 + 0.12), Z: float32(-botHalf - 0.015)}
				c1 = math3d.Vec3{X: 0, Y: float32(shaftY1 - 0.10), Z: float32(-topHalf - 0.015)}
			case 2:
				c0 = math3d.Vec3{X: float32(botHalf + 0.015), Y: float32(shaftY0 + 0.12), Z: 0}
				c1 = math3d.Vec3{X: float32(topHalf + 0.015), Y: float32(shaftY1 - 0.10), Z: 0}
			case 3:
				c0 = math3d.Vec3{X: float32(-botHalf - 0.015), Y: float32(shaftY0 + 0.12), Z: 0}
				c1 = math3d.Vec3{X: float32(-topHalf - 0.015), Y: float32(shaftY1 - 0.10), Z: 0}
			}
			p.arcaneCyan.addCylinder(c0, c1, 0.022, 0.016, 6)
		}
		mobkrAddFaceRuneBand(p.arcaneBrass, p.arcaneCyan, face, shaftY0+0.25, shaftY1-0.25, botHalf, topHalf, lit, rng)
	}

	// 4. Orbiting brass-and-mana astrolabe halo ring around upper shaft (y ~ 4.15)
	haloCenter := math3d.Vec3{X: 0, Y: 4.15, Z: 0}
	tiltX := float32(rng.rangeF(-0.28, 0.28))
	tiltZ := float32(rng.rangeF(0.18, 0.34))
	haloAxis := mobkrNormalize(math3d.Vec3{X: tiltX, Y: 1.0, Z: tiltZ})
	p.arcaneBrass.addTorus(haloCenter, haloAxis, 1.04, 0.042, 28, 8)
	p.arcaneBrass.addTorus(haloCenter, haloAxis, 0.86, 0.024, 24, 6)

	// Orbiting cardinal astrolabe nodes & inner cyan mana ring
	uHalo, vHalo := mobkrBasis(haloAxis)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dir := mobkrAdd(mobkrScale(uHalo, float32(math.Cos(ang))), mobkrScale(vHalo, float32(math.Sin(ang))))
		pInner := mobkrAdd(haloCenter, mobkrScale(dir, 0.86))
		pOuter := mobkrAdd(haloCenter, mobkrScale(dir, 1.16))
		p.arcaneBrass.addCylinder(pInner, pOuter, 0.022, 0.008, 6)
		if lit {
			nodePos := mobkrAdd(haloCenter, mobkrScale(dir, 0.95))
			p.arcaneCyan.addOctahedron(float64(nodePos.X), float64(nodePos.Y), float64(nodePos.Z), 0.055, 0.095, 0.055, ang, 0, 0)
		}
	}
	if lit {
		p.arcaneCyan.addTorus(haloCenter, haloAxis, 0.95, 0.018, 28, 6)
	}

	// 5. Crowned basalt apex prongs & levitating apex crystal (y = 5.10 .. 6.40)
	p.carvedSlate.addTaperedBox(-topHalf-0.02, -topHalf-0.02, topHalf+0.02, topHalf+0.02, 5.10, -0.22, -0.22, 0.22, 0.22, 5.36)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bPt := math3d.Vec3{X: float32(sx * 0.26), Y: 5.18, Z: float32(sz * 0.26)}
			mPt := math3d.Vec3{X: float32(sx * 0.36), Y: 5.58, Z: float32(sz * 0.36)}
			tPt := math3d.Vec3{X: float32(sx * 0.20), Y: 5.98, Z: float32(sz * 0.20)}
			p.arcaneBrass.addCylinder(bPt, mPt, 0.036, 0.028, 6)
			p.arcaneBrass.addCylinder(mPt, tPt, 0.028, 0.010, 6)
		}
	}

	// Floating apex crystal (glows cyan when lit, dormant carved slate when unlit)
	if lit {
		p.arcaneCyan.addOctahedron(0, 5.95, 0, 0.19, 0.45, 0.19, math.Pi*0.25, 0, 0)
		// Subtle orbiting mana splinters around apex crystal
		for i := 0; i < 4; i++ {
			ang := float64(i)*math.Pi*0.5 + rng.rangeF(-0.2, 0.2)
			sx := math.Cos(ang) * 0.36
			sz := math.Sin(ang) * 0.36
			sy := 5.88 + rng.rangeF(-0.14, 0.18)
			p.arcaneCyan.addOctahedron(sx, sy, sz, 0.035, 0.085, 0.035, ang, 0.2, 0)
		}
	} else {
		p.carvedSlate.addOctahedron(0, 5.95, 0, 0.19, 0.45, 0.19, math.Pi*0.25, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Shattered Floating Cursed Soul-Pillar Obelisk
// -----------------------------------------------------------------------------

func mobkrBuildCursed(p *mobkrParts, lit bool, rng *mobkrRNG) {
	// 1. Jagged ashen-basalt & obsidian sacrificial plinth (y = 0 .. 1.06)
	p.ashenBasalt.addBox(-1.38, 0.00, -1.38, 1.38, 0.26, 1.38)
	p.ashenBasalt.addTaperedBox(-1.32, -1.32, 1.32, 1.32, 0.26, -1.16, -1.16, 1.16, 1.16, 0.34)

	// Tier 2: dark basalt sacrificial dais bound with spiked forged-iron straps
	p.ashenBasalt.addBox(-1.02, 0.34, -1.02, 1.02, 0.66, 1.02)
	p.forgedIron.addBox(-1.05, 0.46, -1.05, 1.05, 0.54, 1.05)

	// Tier 3: fractured obsidian base socket with iron collar clamps
	p.obsidian.addTaperedBox(-0.78, -0.78, 0.78, 0.78, 0.66, -0.58, -0.58, 0.58, 0.58, 1.04)
	p.forgedIron.addBox(-0.62, 0.96, -0.62, 0.62, 1.06, 0.62)

	// 2. Four corner iron anchor bollards & spiked soul-fire braziers
	var anchorTops [4]math3d.Vec3
	brazierIdx := 0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx, bz := sx*1.08, sz*1.08
			// Iron anchor bollard & tripod brazier
			p.ashenBasalt.addBox(bx-0.20, 0.26, bz-0.20, bx+0.20, 0.46, bz+0.20)
			p.forgedIron.addCylinder(
				math3d.Vec3{X: float32(bx), Y: 0.46, Z: float32(bz)},
				math3d.Vec3{X: float32(bx), Y: 0.82, Z: float32(bz)},
				0.10, 0.18, 8,
			)
			// Spiked iron brazier rim
			p.forgedIron.addTorus(math3d.Vec3{X: float32(bx), Y: 0.82, Z: float32(bz)}, math3d.Vec3{Y: 1}, 0.19, 0.025, 12, 6)
			for k := 0; k < 4; k++ {
				ka := float64(k)*math.Pi*0.5 + math.Pi*0.25
				sp0 := math3d.Vec3{X: float32(bx + math.Cos(ka)*0.19), Y: 0.82, Z: float32(bz + math.Sin(ka)*0.19)}
				sp1 := math3d.Vec3{X: float32(bx + math.Cos(ka)*0.24), Y: 1.04, Z: float32(bz + math.Sin(ka)*0.24)}
				p.forgedIron.addCylinder(sp0, sp1, 0.020, 0.004, 5)
			}
			// Chain anchor ring bolted to inner corner of dais
			ax, az := sx*0.92, sz*0.92
			anchorTops[brazierIdx] = math3d.Vec3{X: float32(ax), Y: 0.68, Z: float32(az)}
			p.forgedIron.addTorus(anchorTops[brazierIdx], math3d.Vec3{X: float32(sx), Y: 0.5, Z: float32(sz)}, 0.07, 0.018, 10, 6)
			brazierIdx++

			if lit {
				mobkrAddBrazierFlame(p.cursedRift, bx, 0.83, bz, 1.05, rng)
			}
		}
	}

	// 3. Shattered 3-segment levitating obsidian soul-pillar shaft (y = 1.06 .. 5.95)
	// Segment A (lower rooted base, y = 1.06 .. 2.46)
	p.obsidian.addTaperedBox(-0.50, -0.50, 0.50, 0.50, 1.06, -0.44, -0.44, 0.44, 0.44, 2.46)
	for face := 0; face < 4; face++ {
		mobkrAddFaceRuneBand(p.forgedIron, p.cursedRift, face, 1.22, 2.34, 0.50, 0.44, lit, rng)
	}
	// Jagged obsidian fracture teeth on top of Segment A
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		p.obsidian.addRotatedBox(
			math.Cos(ang)*0.28, 2.48+rng.rangeF(0.0, 0.06), math.Sin(ang)*0.28,
			0.11, 0.09, 0.11, ang, rng.rangeF(-0.3, 0.3), rng.rangeF(-0.3, 0.3),
		)
	}

	// Segment B (middle levitating fractured monolith block, y = 2.74 .. 4.24)
	midYaw := rng.rangeF(-0.14, 0.14)
	midPitch := rng.rangeF(-0.06, 0.06)
	midRoll := rng.rangeF(-0.06, 0.06)
	p.obsidian.addRotatedTaperedPrism(0, 3.49, 0, 0.43, 0.43, 0.37, 0.37, 1.50, midYaw, midPitch, midRoll)
	// Forged iron binding collar around Segment B
	p.forgedIron.addRotatedBox(0, 3.49, 0, 0.435, 0.065, 0.435, midYaw, midPitch, midRoll)
	// Glowing rift veins embedded on Segment B faces when lit
	if lit {
		for face := 0; face < 4; face++ {
			mobkrAddFaceRuneBand(p.forgedIron, p.cursedRift, face, 2.88, 4.10, 0.43, 0.37, true, rng)
		}
	}

	// Segment C (upper levitating fractured monolith block, y = 4.54 .. 5.86)
	upYaw := rng.rangeF(-0.18, 0.18)
	upPitch := rng.rangeF(-0.07, 0.07)
	upRoll := rng.rangeF(-0.07, 0.07)
	p.obsidian.addRotatedTaperedPrism(0, 5.20, 0, 0.36, 0.36, 0.29, 0.29, 1.32, upYaw, upPitch, upRoll)
	// Forged iron spiked crown collar on Segment C
	p.forgedIron.addRotatedBox(0, 5.66, 0, 0.33, 0.06, 0.33, upYaw, upPitch, upRoll)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := math3d.Vec3{X: float32(sx * 0.32), Y: 5.68, Z: float32(sz * 0.32)}
			p1 := math3d.Vec3{X: float32(sx * 0.46), Y: 6.18, Z: float32(sz * 0.46)}
			p.forgedIron.addCylinder(p0, p1, 0.032, 0.008, 6)
		}
	}

	// 4. Binding forged-iron chains anchoring the floating segments to the 4 corner bollards
	chainIdx := 0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			targetY := float32(3.49)
			targetR := float32(0.45)
			if chainIdx%2 == 1 {
				targetY = 5.10
				targetR = 0.36
			}
			attachPt := math3d.Vec3{X: float32(sx) * targetR, Y: targetY, Z: float32(sz) * targetR}
			p.forgedIron.addTorus(attachPt, math3d.Vec3{X: float32(sx), Y: 0.2, Z: float32(sz)}, 0.065, 0.018, 10, 6)
			p.forgedIron.addChain(anchorTops[chainIdx], attachPt, 0.048, 0.014, 0.16, 14)
			chainIdx++
		}
	}

	// 5. Floating fractured obsidian debris shards orbiting the rift gaps
	gapYs := []float64{2.60, 4.38, 6.02}
	for _, gy := range gapYs {
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + rng.rangeF(-0.35, 0.35)
			dist := rng.rangeF(0.56, 0.84)
			sx := math.Cos(ang) * dist
			sz := math.Sin(ang) * dist
			sy := gy + rng.rangeF(-0.14, 0.14)
			p.obsidian.addRotatedBox(
				sx, sy, sz,
				rng.rangeF(0.05, 0.10), rng.rangeF(0.07, 0.15), rng.rangeF(0.04, 0.09),
				rng.rangeF(0, math.Pi), rng.rangeF(-0.6, 0.6), rng.rangeF(-0.6, 0.6),
			)
		}
	}

	// 6. Pulsing crimson-violet rift energy cores between the fracture gaps (lit)
	if lit {
		// Lower rift gap core (y ~ 2.60)
		p.cursedRift.addOctahedron(0, 2.60, 0, 0.34, 0.19, 0.34, math.Pi*0.25, 0, 0)
		p.cursedRift.addTorus(math3d.Vec3{Y: 2.60}, math3d.Vec3{Y: 1}, 0.44, 0.022, 18, 6)

		// Upper rift gap core (y ~ 4.39)
		p.cursedRift.addOctahedron(0, 4.39, 0, 0.29, 0.18, 0.29, math.Pi*0.12, 0, 0)
		p.cursedRift.addTorus(math3d.Vec3{Y: 4.39}, math3d.Vec3{Y: 1}, 0.38, 0.020, 18, 6)

		// Apex fissure core beneath the floating pyramidion (y ~ 6.00)
		p.cursedRift.addOctahedron(0, 6.00, 0, 0.22, 0.18, 0.22, 0, 0, 0)

		// Vertical rift energy tether through the shattered core
		p.cursedRift.addCylinder(math3d.Vec3{Y: 2.35}, math3d.Vec3{Y: 6.12}, 0.075, 0.045, 8)
	}

	// 7. Levitating fractured obsidian pyramidion apex (y = 6.14 .. 7.20)
	apexYaw := rng.rangeF(-0.15, 0.15)
	p.obsidian.addPyramidion(0, 0, 6.14, 0.29, 0.29, 7.20, apexYaw, 0, 0)
}

// -----------------------------------------------------------------------------
// Build, Grounding, Scaling & GLB Export
// -----------------------------------------------------------------------------

func mobkrBuild(opts mobkrOptions) (*scenemodel.Built, mobkrReport, error) {
	if !mobkrValidStyle(opts.Style) {
		return nil, mobkrReport{}, fmt.Errorf("gen mesh obelisk: unsupported style %q", opts.Style)
	}

	baseW, baseD, baseH := mobkrDefaultDims(opts.Style)
	targetW := opts.Width
	if targetW == 0 {
		targetW = baseW
	}
	targetD := opts.Depth
	if targetD == 0 {
		targetD = baseD
	}
	targetH := opts.Height
	if targetH == 0 {
		targetH = baseH
	}

	sx := float32(targetW / baseW)
	sy := float32(targetH / baseH)
	sz := float32(targetD / baseD)
	invSX := float32(1.0 / float64(sx))
	invSY := float32(1.0 / float64(sy))
	invSZ := float32(1.0 / float64(sz))

	rng := mobkrNewRNG(opts.Seed)
	p := mobkrNewParts()

	switch opts.Style {
	case "arcane":
		mobkrBuildArcane(p, opts.Lit, rng)
	case "cursed":
		mobkrBuildCursed(p, opts.Lit, rng)
	default:
		mobkrBuildEgyptian(p, opts.Lit, rng)
	}

	slots := p.slots()

	// Scale positions, inverse-transpose scale normals, and find exact minY for grounding.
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
			sl.mesh.normals[i] = mobkrNormalize(math3d.Vec3{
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

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.mesh.positions,
			Normals:   sl.mesh.normals,
			UVs:       sl.mesh.uvs,
			Indices:   sl.mesh.indices,
		})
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
		bMin[axis] = mobkrCleanZero(bMin[axis])
		bMax[axis] = mobkrCleanZero(bMax[axis])
	}

	nodeName := "obeliskrune_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mobkrReport{}, err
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

	rep := mobkrReport{
		Style:       opts.Style,
		Width:       targetW,
		Depth:       targetD,
		Height:      targetH,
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

func mobkrWriteGLB(outPath string, opts mobkrOptions) (mobkrReport, error) {
	built, rep, err := mobkrBuild(opts)
	if err != nil {
		return mobkrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mobkrReport{}, fmt.Errorf("gen mesh obelisk: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mobkrReport{}, err
	}
	if err := mobkrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mobkrReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mobkrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshobelisk-*.tmp")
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

func mobkrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mobkrAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mobkrSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mobkrScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mobkrCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mobkrLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mobkrNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mobkrLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func mobkrBasis(dir math3d.Vec3) (u, v math3d.Vec3) {
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	u = mobkrNormalize(mobkrCross(ref, dir))
	v = mobkrNormalize(mobkrCross(dir, u))
	return u, v
}

func mobkrRotateEuler(v math3d.Vec3, yaw, pitch, roll float64) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	if roll != 0 {
		cr, sr := math.Cos(roll), math.Sin(roll)
		x, y = x*cr-y*sr, x*sr+y*cr
	}
	if pitch != 0 {
		cp, sp := math.Cos(pitch), math.Sin(pitch)
		y, z = y*cp-z*sp, y*sp+z*cp
	}
	if yaw != 0 {
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		x, z = x*cy+z*sy, -x*sy+z*cy
	}
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}
