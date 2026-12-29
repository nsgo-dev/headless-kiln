package meshfi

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mhrtDefaultStyle = "tavern"
	mhrtDefaultSeed  = int64(1)
	mhrtMinWidth     = 0.8
	mhrtMaxWidth     = 8.0
	mhrtMinDepth     = 0.5
	mhrtMaxDepth     = 4.0
	mhrtMinHeight    = 1.2
	mhrtMaxHeight    = 8.0
)

// mhrtCommand builds the tavern, greathall and bakery styles of kiln gen mesh fireplace, the models kiln gen mesh hearth made before it was merged into fireplace.
var mhrtCommand = &clikit.Command{
	Name:   "meshfireplace",
	Define: mhrtDefine,
}

type mhrtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Lit    bool
	Seed   int64
}

type mhrtReport struct {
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

type mhrtResult struct {
	clikit.Result
	mhrtReport
}

func mhrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", mhrtDefaultStyle, "hearth `style`: tavern, bakery, or greathall")
	fs.Float64Var(&width, "width", 0, "overall hearth `width` in meters (0 = style default, or 0.8..8.0)")
	fs.Float64Var(&depth, "depth", 0, "overall hearth `depth` in meters (0 = style default, or 0.5..4.0)")
	fs.Float64Var(&height, "height", 0, "overall hearth `height` in meters (0 = style default, or 1.2..8.0)")
	fs.BoolVar(&lit, "lit", true, "include glowing coals, embers, and stylized flames")
	fs.Int64Var(&seed, "seed", mhrtDefaultSeed, "deterministic PRNG `seed` for masonry, fire, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fireplace takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fireplace needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mhrtValidStyle(styleNorm) {
			return clikit.Usagef("-style must be tavern, bakery, or greathall, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mhrtMinWidth || width > mhrtMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%v, %v], got %v", mhrtMinWidth, mhrtMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < mhrtMinDepth || depth > mhrtMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%v, %v], got %v", mhrtMinDepth, mhrtMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < mhrtMinHeight || height > mhrtMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%v, %v], got %v", mhrtMinHeight, mhrtMaxHeight, height)
		}

		opts := mhrtOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mhrtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhrtResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshfireplace"},
			mhrtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhrtValidStyle(style string) bool {
	switch style {
	case "tavern", "bakery", "greathall":
		return true
	default:
		return false
	}
}

func mhrtDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "bakery":
		return 2.20, 1.35, 2.60
	case "greathall":
		return 3.60, 1.35, 4.20
	default: // tavern
		return 2.60, 1.15, 2.85
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG (SplitMix64)
// -----------------------------------------------------------------------------

type mhrtRNG struct {
	state uint64
}

func mhrtNewRNG(seed int64) *mhrtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhrtRNG{state: s}
}

func (r *mhrtRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhrtRNG) float01() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mhrtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

// -----------------------------------------------------------------------------
// Material Palette & Slots
// -----------------------------------------------------------------------------

type mhrtMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

type mhrtSlot struct {
	spec mhrtMatSpec
	mesh *mhrtMesh
}

type mhrtParts struct {
	stone     *mhrtMesh
	limestone *mhrtMesh
	brick     *mhrtMesh
	soot      *mhrtMesh
	oak       *mhrtMesh
	iron      *mhrtMesh
	pewter    *mhrtMesh
	brass     *mhrtMesh
	bread     *mhrtMesh
	wax       *mhrtMesh
	embers    *mhrtMesh
	flames    *mhrtMesh
}

func mhrtNewParts() *mhrtParts {
	return &mhrtParts{
		stone:     &mhrtMesh{},
		limestone: &mhrtMesh{},
		brick:     &mhrtMesh{},
		soot:      &mhrtMesh{},
		oak:       &mhrtMesh{},
		iron:      &mhrtMesh{},
		pewter:    &mhrtMesh{},
		brass:     &mhrtMesh{},
		bread:     &mhrtMesh{},
		wax:       &mhrtMesh{},
		embers:    &mhrtMesh{},
		flames:    &mhrtMesh{},
	}
}

func (p *mhrtParts) slots() []mhrtSlot {
	return []mhrtSlot{
		{
			spec: mhrtMatSpec{
				name:      "hearth_stone",
				color:     math3d.Vec4{X: 0.44, Y: 0.42, Z: 0.39, W: 1},
				roughness: 0.88,
				metallic:  0.02,
			},
			mesh: p.stone,
		},
		{
			spec: mhrtMatSpec{
				name:      "carved_limestone",
				color:     math3d.Vec4{X: 0.67, Y: 0.64, Z: 0.57, W: 1},
				roughness: 0.80,
				metallic:  0.02,
			},
			mesh: p.limestone,
		},
		{
			spec: mhrtMatSpec{
				name:      "red_brick",
				color:     math3d.Vec4{X: 0.56, Y: 0.24, Z: 0.16, W: 1},
				roughness: 0.86,
				metallic:  0.02,
			},
			mesh: p.brick,
		},
		{
			spec: mhrtMatSpec{
				name:      "soot_masonry",
				color:     math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.12, W: 1},
				roughness: 0.94,
				metallic:  0.02,
			},
			mesh: p.soot,
		},
		{
			spec: mhrtMatSpec{
				name:      "rough_oak",
				color:     math3d.Vec4{X: 0.36, Y: 0.23, Z: 0.13, W: 1},
				roughness: 0.76,
				metallic:  0.0,
			},
			mesh: p.oak,
		},
		{
			spec: mhrtMatSpec{
				name:      "forged_iron",
				color:     math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.16, W: 1},
				roughness: 0.44,
				metallic:  0.88,
			},
			mesh: p.iron,
		},
		{
			spec: mhrtMatSpec{
				name:      "aged_pewter",
				color:     math3d.Vec4{X: 0.54, Y: 0.56, Z: 0.58, W: 1},
				roughness: 0.36,
				metallic:  0.86,
			},
			mesh: p.pewter,
		},
		{
			spec: mhrtMatSpec{
				name:      "burnished_brass",
				color:     math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.24, W: 1},
				roughness: 0.26,
				metallic:  0.92,
			},
			mesh: p.brass,
		},
		{
			spec: mhrtMatSpec{
				name:      "bread_crust",
				color:     math3d.Vec4{X: 0.68, Y: 0.43, Z: 0.19, W: 1},
				roughness: 0.72,
				metallic:  0.0,
			},
			mesh: p.bread,
		},
		{
			spec: mhrtMatSpec{
				name:      "beeswax",
				color:     math3d.Vec4{X: 0.90, Y: 0.85, Z: 0.72, W: 1},
				roughness: 0.50,
				metallic:  0.0,
			},
			mesh: p.wax,
		},
		{
			spec: mhrtMatSpec{
				name:      "glowing_embers",
				color:     math3d.Vec4{X: 0.92, Y: 0.28, Z: 0.06, W: 1},
				roughness: 0.62,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.35, Y: 0.68, Z: 0.12},
			},
			mesh: p.embers,
		},
		{
			spec: mhrtMatSpec{
				name:      "hearth_flames",
				color:     math3d.Vec4{X: 1.00, Y: 0.64, Z: 0.16, W: 1},
				roughness: 0.22,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 3.20, Y: 1.48, Z: 0.24},
			},
			mesh: p.flames,
		},
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Builder Primitives
// -----------------------------------------------------------------------------

type mhrtMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhrtMesh) addVert(p, n math3d.Vec3, u, v float32) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, p)
	m.normals = append(m.normals, mhrtNormalize(n))
	m.uvs = append(m.uvs, math3d.Vec2{X: u, Y: v})
	return idx
}

func (m *mhrtMesh) addTri(a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	n := mhrtNormalize(mhrtCross(mhrtSub(b, a), mhrtSub(c, a)))
	i0 := m.addVert(a, n, ua.X, ua.Y)
	i1 := m.addVert(b, n, ub.X, ub.Y)
	i2 := m.addVert(c, n, uc.X, uc.Y)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mhrtMesh) addQuad(a, b, c, d math3d.Vec3, uScale, vScale float32) {
	n := mhrtNormalize(mhrtCross(mhrtSub(b, a), mhrtSub(c, a)))
	i0 := m.addVert(a, n, 0, 0)
	i1 := m.addVert(b, n, uScale, 0)
	i2 := m.addVert(c, n, uScale, vScale)
	i3 := m.addVert(d, n, 0, vScale)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

// addBox adds an axis-aligned box with bounds [x0,x1] x [y0,y1] x [z0,z1].
func (m *mhrtMesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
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
func (m *mhrtMesh) addTaperedBox(bx0, bz0, bx1, bz1, y0, tx0, tz0, tx1, tz1, y1 float64) {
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

// addCylinder adds a capped tapered cylinder between p0 and p1 with radii r0 and r1.
func (m *mhrtMesh) addCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	axis := mhrtSub(p1, p0)
	length := mhrtLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mhrtNormalize(axis)
	u, v := mhrtBasis(dir)

	slope := float32((r0 - r1) / length)
	ring0 := make([]math3d.Vec3, segs)
	ring1 := make([]math3d.Vec3, segs)
	radDir := make([]math3d.Vec3, segs)

	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		rd := mhrtAdd(mhrtScale(u, ca), mhrtScale(v, sa))
		radDir[i] = rd
		ring0[i] = mhrtAdd(p0, mhrtScale(rd, float32(r0)))
		ring1[i] = mhrtAdd(p1, mhrtScale(rd, float32(r1)))
	}

	vLen := float32(length)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		n0 := mhrtNormalize(mhrtAdd(radDir[i], mhrtScale(dir, slope)))
		n1 := mhrtNormalize(mhrtAdd(radDir[j], mhrtScale(dir, slope)))

		i0 := m.addVert(ring0[i], n0, u0, 0)
		i1 := m.addVert(ring0[j], n1, u1, 0)
		i2 := m.addVert(ring1[j], n1, u1, vLen)
		i3 := m.addVert(ring1[i], n0, u0, vLen)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
	}

	// Bottom cap (-dir)
	if r0 > 1e-5 {
		negDir := mhrtScale(dir, -1)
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

	// Top cap (+dir)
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
func (m *mhrtMesh) addLathe(cx, cy, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	verts := make([][]math3d.Vec3, rings)
	norms := make([][]math3d.Vec3, rings)

	for r := 0; r < rings; r++ {
		verts[r] = make([]math3d.Vec3, segs)
		norms[r] = make([]math3d.Vec3, segs)

		// Compute 2D profile tangent (dr, dy) -> outward normal is (dy, -dr)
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
			norms[r][s] = mhrtNormalize(math3d.Vec3{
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
			sn := (s + 1) % segs
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)

			i0 := m.addVert(verts[r][s], norms[r][s], u0, v0)
			i1 := m.addVert(verts[r][sn], norms[r][sn], u1, v0)
			i2 := m.addVert(verts[r+1][sn], norms[r+1][sn], u1, v1)
			i3 := m.addVert(verts[r+1][s], norms[r+1][s], u0, v1)
			// Winding matches outward normal for +Y upward profile with +X->+Z CCW angle
			m.indices = append(m.indices, i0, i2, i1, i0, i3, i2)
		}
	}

	if capBottom && profile[0][0] > 1e-5 {
		nDown := math3d.Vec3{Y: -1}
		cIdx := m.addVert(math3d.Vec3{X: float32(cx), Y: float32(cy + profile[0][1]), Z: float32(cz)}, nDown, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			v0 := m.addVert(verts[0][s], nDown, 0, 0)
			v1 := m.addVert(verts[0][sn], nDown, 1, 0)
			m.indices = append(m.indices, cIdx, v0, v1)
		}
	}
	if capTop && profile[rings-1][0] > 1e-5 {
		nUp := math3d.Vec3{Y: 1}
		cIdx := m.addVert(math3d.Vec3{X: float32(cx), Y: float32(cy + profile[rings-1][1]), Z: float32(cz)}, nUp, 0.5, 0.5)
		last := rings - 1
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			v0 := m.addVert(verts[last][s], nUp, 0, 0)
			v1 := m.addVert(verts[last][sn], nUp, 1, 0)
			m.indices = append(m.indices, cIdx, v1, v0)
		}
	}
}

// addTube sweeps a circular cross section of radius r along a 3D polyline.
func (m *mhrtMesh) addTube(pts []math3d.Vec3, r float64, segs int) {
	if len(pts) < 2 || r <= 1e-6 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		m.addCylinder(pts[i], pts[i+1], r, r, segs)
	}
}

// addArchBlock adds a single wedge-shaped voussoir block in the XY plane extruded along [z0, z1].
func (m *mhrtMesh) addArchBlock(cx, cy, rIn, rOut, a0, a1, z0, z1 float64) {
	c0, s0 := math.Cos(a0), math.Sin(a0)
	c1, s1 := math.Cos(a1), math.Sin(a1)

	in0F := math3d.Vec3{X: float32(cx + rIn*c0), Y: float32(cy + rIn*s0), Z: float32(z1)}
	in1F := math3d.Vec3{X: float32(cx + rIn*c1), Y: float32(cy + rIn*s1), Z: float32(z1)}
	out0F := math3d.Vec3{X: float32(cx + rOut*c0), Y: float32(cy + rOut*s0), Z: float32(z1)}
	out1F := math3d.Vec3{X: float32(cx + rOut*c1), Y: float32(cy + rOut*s1), Z: float32(z1)}

	in0B := math3d.Vec3{X: in0F.X, Y: in0F.Y, Z: float32(z0)}
	in1B := math3d.Vec3{X: in1F.X, Y: in1F.Y, Z: float32(z0)}
	out0B := math3d.Vec3{X: out0F.X, Y: out0F.Y, Z: float32(z0)}
	out1B := math3d.Vec3{X: out1F.X, Y: out1F.Y, Z: float32(z0)}

	// Assume a1 > a0 (counter-clockwise in XY)
	m.addQuad(in0F, out0F, out1F, in1F, 1, 1)   // +Z front
	m.addQuad(out0B, in0B, in1B, out1B, 1, 1)   // -Z back
	m.addQuad(out0F, out0B, out1B, out1F, 1, 1) // outer rim
	m.addQuad(in1F, in1B, in0B, in0F, 1, 1)     // inner soffit
	m.addQuad(in0B, out0B, out0F, in0F, 1, 1)   // start face
	m.addQuad(out1B, in1B, in1F, out1F, 1, 1)   // end face
}

// addFlameTongue builds a stylized organic twisting flame tongue rooted at (cx, cy, cz).
func (m *mhrtMesh) addFlameTongue(cx, cy, cz, radius, height, leanX, leanZ, twist float64) {
	rings := 6
	segs := 7
	grid := make([][]math3d.Vec3, rings)
	for r := 0; r < rings; r++ {
		t := float64(r) / float64(rings-1)
		// Teardrop profile: widest around t=0.22, tapers to tip at t=1
		rad := radius * math.Sin(math.Pow(t, 0.55)*math.Pi)
		if r == 0 {
			rad = radius * 0.45
		}
		if r == rings-1 {
			rad = 0.004
		}
		waveX := leanX*t*t + math.Sin(t*math.Pi*1.5+twist)*radius*0.32*t
		waveZ := leanZ*t*t + math.Cos(t*math.Pi*1.3+twist)*radius*0.24*t
		y := cy + height*t

		grid[r] = make([]math3d.Vec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0*math.Pi*float64(s)/float64(segs) + twist*t
			// Flatten slightly for flame-sheet look
			rx := rad * (0.85 + 0.25*math.Cos(2*ang))
			rz := rad * 0.72
			grid[r][s] = math3d.Vec3{
				X: float32(cx + waveX + rx*math.Cos(ang)),
				Y: float32(y),
				Z: float32(cz + waveZ + rz*math.Sin(ang)),
			}
		}
	}

	for r := 0; r < rings-1; r++ {
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			m.addQuad(grid[r][s], grid[r][sn], grid[r+1][sn], grid[r+1][s], 1, 1)
		}
	}
	// Close tip
	tip := math3d.Vec3{
		X: float32(cx + leanX),
		Y: float32(cy + height*1.04),
		Z: float32(cz + leanZ),
	}
	last := rings - 1
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		m.addTri(grid[last][s], grid[last][sn], tip,
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	}
}

// addEmberBed builds a bumpy glowing coal mound centered at (cx, cy, cz).
func (m *mhrtMesh) addEmberBed(cx, cy, cz, rx, ry, rz float64, rng *mhrtRNG) {
	// Main dome mound
	rings := 5
	segs := 12
	grid := make([][]math3d.Vec3, rings)
	for r := 0; r < rings; r++ {
		t := float64(r) / float64(rings-1)
		phi := t * (math.Pi * 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[r] = make([]math3d.Vec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			jitter := 1.0
			if r > 0 && r < rings-1 {
				jitter = rng.rangeF(0.84, 1.16)
			}
			grid[r][s] = math3d.Vec3{
				X: float32(cx + rx*cp*jitter*math.Cos(ang)),
				Y: float32(cy + ry*sp*jitter),
				Z: float32(cz + rz*cp*jitter*math.Sin(ang)),
			}
		}
	}
	for r := 0; r < rings-1; r++ {
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			m.addQuad(grid[r][s], grid[r+1][s], grid[r+1][sn], grid[r][sn], 1, 1)
		}
	}

	// Scattered glowing coal chunks around the mound
	for i := 0; i < 10; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		dist := rng.rangeF(0.25, 0.92)
		px := cx + math.Cos(ang)*rx*dist
		pz := cz + math.Sin(ang)*rz*dist
		sz := rng.rangeF(0.032, 0.068)
		py := cy + ry*(1.0-dist*dist)*0.65
		m.addBox(px-sz, py, pz-sz*0.85, px+sz, py+sz*0.72, pz+sz*0.85)
	}
}

// addFirewoodPyre adds a criss-crossed stack of split firewood logs in the firebox.
func (m *mhrtMesh) addFirewoodPyre(cx, cy, cz, spanX, spanZ, logR float64, rng *mhrtRNG) {
	// Bottom base logs (left-right)
	for i := -1; i <= 1; i++ {
		zOff := float64(i) * spanZ * 0.30
		x0 := cx - spanX*0.48 + rng.rangeF(-0.03, 0.03)
		x1 := cx + spanX*0.48 + rng.rangeF(-0.03, 0.03)
		r := logR * rng.rangeF(0.88, 1.12)
		y := cy + r
		m.addCylinder(
			math3d.Vec3{X: float32(x0), Y: float32(y), Z: float32(cz + zOff)},
			math3d.Vec3{X: float32(x1), Y: float32(y + rng.rangeF(-0.01, 0.015)), Z: float32(cz + zOff + rng.rangeF(-0.02, 0.02))},
			r, r*0.92, 8,
		)
	}
	// Angled teepee / crossed upper logs
	leanAngles := []float64{-0.55, 0.25, 0.85, -1.15}
	for idx, ang := range leanAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := math3d.Vec3{
			X: float32(cx + ca*spanX*0.44),
			Y: float32(cy + logR*1.15),
			Z: float32(cz + sa*spanZ*0.42),
		}
		p1 := math3d.Vec3{
			X: float32(cx - ca*spanX*0.24 + rng.rangeF(-0.04, 0.04)),
			Y: float32(cy + logR*3.4 + float64(idx%2)*logR*0.65),
			Z: float32(cz - sa*spanZ*0.20 + rng.rangeF(-0.03, 0.03)),
		}
		r := logR * rng.rangeF(0.76, 0.96)
		m.addCylinder(p0, p1, r, r*0.84, 8)
	}
}

// -----------------------------------------------------------------------------
// Style 1: Tavern — Medieval Inn Stone Ingle-Nook Cooking Hearth
// -----------------------------------------------------------------------------

func mhrtBuildTavern(p *mhrtParts, lit bool, rng *mhrtRNG) {
	const (
		w      = 2.60
		d      = 1.15
		h      = 2.85
		halfW  = w * 0.5
		backZ  = -d * 0.5
		frontZ = d * 0.5
	)

	// 1. Flagstone hearth apron slab (Y = 0..0.10) with individual stone joints
	apronH := 0.10
	p.stone.addBox(-halfW, 0, backZ, halfW, apronH*0.72, frontZ-0.02)
	cols := 6
	rows := 3
	tileW := w / float64(cols)
	tileD := d / float64(rows)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			gap := 0.012
			x0 := -halfW + float64(c)*tileW + gap
			x1 := -halfW + float64(c+1)*tileW - gap
			z0 := backZ + float64(r)*tileD + gap
			z1 := backZ + float64(r+1)*tileD - gap
			topY := apronH + rng.rangeF(-0.004, 0.005)
			p.stone.addBox(x0, apronH*0.65, z0, x1, topY, z1)
		}
	}

	// 2. Massive stone masonry cheek piers & back wall up to lintel (Y = 0.10..1.48)
	pierW := 0.48
	lintelY := 1.48
	bodyFrontZ := frontZ - 0.24 // leave 0.24m projecting hearth apron in front
	bodyBackZ := backZ

	// Left & right piers
	p.stone.addBox(-halfW+0.02, apronH, bodyBackZ, -halfW+pierW, lintelY, bodyFrontZ)
	p.stone.addBox(halfW-pierW, apronH, bodyBackZ, halfW-0.02, lintelY, bodyFrontZ)

	// Decorative rusticated corner quoins on both piers
	quoinCourses := 7
	courseH := (lintelY - apronH) / float64(quoinCourses)
	for i := 0; i < quoinCourses; i++ {
		y0 := apronH + float64(i)*courseH + 0.008
		y1 := y0 + courseH - 0.016
		protrude := 0.022 + rng.rangeF(0, 0.012)
		longSpan := pierW * 0.68
		if i%2 == 1 {
			longSpan = pierW * 0.52
		}
		// Left outer quoin
		p.stone.addBox(-halfW-protrude*0.5, y0, bodyFrontZ-0.28, -halfW+longSpan, y1, bodyFrontZ+protrude)
		// Right outer quoin
		p.stone.addBox(halfW-longSpan, y0, bodyFrontZ-0.28, halfW+protrude*0.5, y1, bodyFrontZ+protrude)
	}

	// Stone corbels supporting the oak lintel beam
	p.stone.addTaperedBox(-halfW+pierW-0.04, bodyFrontZ-0.22, -halfW+pierW+0.12, bodyFrontZ+0.04, lintelY-0.22,
		-halfW+pierW-0.04, bodyFrontZ-0.22, -halfW+pierW+0.20, bodyFrontZ+0.10, lintelY)
	p.stone.addTaperedBox(halfW-pierW-0.12, bodyFrontZ-0.22, halfW-pierW+0.04, bodyFrontZ+0.04, lintelY-0.22,
		halfW-pierW-0.20, bodyFrontZ-0.22, halfW-pierW+0.04, bodyFrontZ+0.10, lintelY)

	// 3. Recessed soot-darkened fireback & angled interior firebox cheeks
	fireboxBackZ := bodyBackZ + 0.18
	p.stone.addBox(-halfW+pierW, apronH, bodyBackZ, halfW-pierW, lintelY+0.18, fireboxBackZ)
	// Soot-blackened fireback lining and sloped side cheeks
	p.soot.addBox(-halfW+pierW, apronH, fireboxBackZ, halfW-pierW, lintelY, fireboxBackZ+0.05)
	p.soot.addTaperedBox(
		-halfW+pierW, fireboxBackZ, -halfW+pierW+0.16, bodyFrontZ-0.12, apronH,
		-halfW+pierW, fireboxBackZ, -halfW+pierW+0.10, bodyFrontZ-0.18, lintelY,
	)
	p.soot.addTaperedBox(
		halfW-pierW-0.16, fireboxBackZ, halfW-pierW, bodyFrontZ-0.12, apronH,
		halfW-pierW-0.10, fireboxBackZ, halfW-pierW, bodyFrontZ-0.18, lintelY,
	)
	// Ash bed pad inside firebox
	p.soot.addBox(-halfW+pierW+0.08, apronH, fireboxBackZ+0.04, halfW-pierW-0.08, apronH+0.025, bodyFrontZ-0.06)

	// 4. Rough-hewn oak lintel / mantel beam (Y = 1.48..1.72)
	mantelTopY := 1.72
	p.oak.addBox(-halfW-0.06, lintelY, bodyFrontZ-0.24, halfW+0.06, mantelTopY-0.02, bodyFrontZ+0.14)
	// Slightly overhanging top mantel shelf plank
	p.oak.addBox(-halfW-0.10, mantelTopY-0.035, bodyFrontZ-0.26, halfW+0.10, mantelTopY, bodyFrontZ+0.17)
	// Iron strapping brackets pinning the oak beam
	for _, bx := range []float64{-halfW + 0.24, halfW - 0.24} {
		p.iron.addBox(bx-0.03, lintelY-0.01, bodyFrontZ+0.135, bx+0.03, mantelTopY-0.03, bodyFrontZ+0.155)
	}

	// 5. Tapered stone chimney breast / hood (Y = 1.72..2.85)
	hoodTopY := h - 0.12
	p.stone.addTaperedBox(
		-halfW+0.08, bodyBackZ, halfW-0.08, bodyFrontZ-0.02, mantelTopY,
		-0.78, bodyBackZ, 0.78, bodyBackZ+0.64, hoodTopY,
	)
	// Chimney crown cornice
	p.stone.addBox(-0.84, hoodTopY, bodyBackZ, 0.84, h, bodyBackZ+0.70)

	// 6. Swinging wrought-iron crane arm & suspended stew cauldron
	cranePivotX := -halfW + pierW + 0.14
	cranePivotZ := fireboxBackZ + 0.14
	craneBaseY := apronH + 0.42
	craneTopY := lintelY - 0.22
	// Vertical pivot post & wall pintles
	p.iron.addCylinder(
		math3d.Vec3{X: float32(cranePivotX), Y: float32(craneBaseY), Z: float32(cranePivotZ)},
		math3d.Vec3{X: float32(cranePivotX), Y: float32(craneTopY), Z: float32(cranePivotZ)},
		0.016, 0.016, 8,
	)
	for _, py := range []float64{craneBaseY + 0.08, craneTopY - 0.08} {
		p.iron.addBox(cranePivotX-0.16, py-0.018, cranePivotZ-0.018, cranePivotX+0.02, py+0.018, cranePivotZ+0.018)
	}
	// Horizontal swinging arm extending over the fire center
	cauldronX := -0.06
	cauldronZ := (fireboxBackZ+bodyFrontZ)*0.5 + 0.02
	armEnd := math3d.Vec3{X: float32(cauldronX + 0.16), Y: float32(craneTopY - 0.04), Z: float32(cauldronZ)}
	armStart := math3d.Vec3{X: float32(cranePivotX), Y: float32(craneTopY - 0.04), Z: float32(cranePivotZ)}
	p.iron.addCylinder(armStart, armEnd, 0.015, 0.013, 8)
	// Diagonal support brace
	p.iron.addCylinder(
		math3d.Vec3{X: float32(cranePivotX), Y: float32(craneBaseY + 0.24), Z: float32(cranePivotZ)},
		math3d.Vec3{X: float32((cranePivotX + cauldronX) * 0.5), Y: float32(craneTopY - 0.05), Z: float32((cranePivotZ + cauldronZ) * 0.5)},
		0.012, 0.012, 8,
	)
	// Chain links descending from crane arm to cauldron bail
	cauldronRimY := apronH + 0.72
	for k := 0; k < 5; k++ {
		y0 := craneTopY - 0.04 - float64(k)*0.085
		y1 := y0 - 0.075
		if y1 < cauldronRimY+0.14 {
			y1 = cauldronRimY + 0.14
		}
		p.iron.addCylinder(
			math3d.Vec3{X: float32(cauldronX), Y: float32(y0), Z: float32(cauldronZ)},
			math3d.Vec3{X: float32(cauldronX), Y: float32(y1), Z: float32(cauldronZ)},
			0.011, 0.011, 6,
		)
	}

	// Blackened forged-iron stew cauldron (lathed profile)
	cauldronBaseY := apronH + 0.36
	cauldronProfile := [][2]float64{
		{0.00, 0.00},
		{0.11, 0.01},
		{0.20, 0.06},
		{0.25, 0.15},
		{0.24, 0.25},
		{0.19, 0.32},
		{0.22, 0.355},
		{0.21, 0.365},
		{0.17, 0.33},
		{0.17, 0.26},
		{0.00, 0.26},
	}
	p.iron.addLathe(cauldronX, cauldronBaseY, cauldronZ, cauldronProfile, 16, true, false)
	// Three stubby cauldron feet
	for f := 0; f < 3; f++ {
		ang := float64(f)*2.0*math.Pi/3.0 + 0.4
		fx := cauldronX + math.Cos(ang)*0.14
		fz := cauldronZ + math.Sin(ang)*0.14
		p.iron.addCylinder(
			math3d.Vec3{X: float32(fx), Y: float32(cauldronBaseY + 0.03), Z: float32(fz)},
			math3d.Vec3{X: float32(fx + math.Cos(ang)*0.02), Y: float32(cauldronBaseY - 0.04), Z: float32(fz + math.Sin(ang)*0.02)},
			0.018, 0.011, 6,
		)
	}
	// Arched cauldron bail handle
	bailPts := make([]math3d.Vec3, 9)
	for i := 0; i < 9; i++ {
		a := math.Pi * float64(i) / 8.0
		bailPts[i] = math3d.Vec3{
			X: float32(cauldronX + math.Cos(a)*0.21),
			Y: float32(cauldronRimY + math.Sin(a)*0.17),
			Z: float32(cauldronZ),
		}
	}
	p.iron.addTube(bailPts, 0.010, 6)

	// 7. Firebox iron dogs, firewood pyre, and optional glowing embers + flames
	for _, side := range []float64{-0.46, 0.42} {
		// Low wrought-iron firebars
		p.iron.addBox(side-0.025, apronH+0.02, fireboxBackZ+0.12, side+0.025, apronH+0.07, bodyFrontZ-0.14)
		p.iron.addCylinder(
			math3d.Vec3{X: float32(side), Y: float32(apronH + 0.02), Z: float32(bodyFrontZ - 0.14)},
			math3d.Vec3{X: float32(side), Y: float32(apronH + 0.34), Z: float32(bodyFrontZ - 0.14)},
			0.020, 0.014, 8,
		)
		p.iron.addLathe(side, apronH+0.34, bodyFrontZ-0.14, [][2]float64{
			{0.014, 0.0}, {0.032, 0.03}, {0.024, 0.06}, {0.004, 0.085},
		}, 8, false, false)
	}
	p.oak.addFirewoodPyre(0, apronH+0.03, cauldronZ-0.02, 0.86, 0.42, 0.048, rng)
	if lit {
		p.embers.addEmberBed(0, apronH+0.02, cauldronZ-0.02, 0.44, 0.09, 0.24, rng)
		for i := 0; i < 7; i++ {
			fx := rng.rangeF(-0.34, 0.34)
			fz := cauldronZ - 0.02 + rng.rangeF(-0.14, 0.14)
			fh := rng.rangeF(0.24, 0.48)
			fr := rng.rangeF(0.055, 0.095)
			p.flames.addFlameTongue(fx, apronH+0.07, fz, fr, fh, rng.rangeF(-0.05, 0.05), rng.rangeF(-0.04, 0.04), rng.rangeF(0, 6.28))
		}
	}

	// 8. Flanking wrought-iron fire-tools stand on right hearth apron
	toolX := halfW - 0.24
	toolZ := frontZ - 0.14
	p.iron.addLathe(toolX, apronH, toolZ, [][2]float64{
		{0.11, 0.0}, {0.10, 0.02}, {0.03, 0.04}, {0.014, 0.08},
	}, 10, true, false)
	p.iron.addCylinder(
		math3d.Vec3{X: float32(toolX), Y: float32(apronH + 0.04), Z: float32(toolZ)},
		math3d.Vec3{X: float32(toolX), Y: float32(apronH + 0.78), Z: float32(toolZ)},
		0.013, 0.011, 8,
	)
	p.iron.addBox(toolX-0.09, apronH+0.70, toolZ-0.015, toolX+0.09, apronH+0.73, toolZ+0.015)
	// Poker, shovel, and tongs hanging beside stand
	for idx, dx := range []float64{-0.06, 0.0, 0.06} {
		tx := toolX + dx
		tz := toolZ + 0.025
		p.iron.addCylinder(
			math3d.Vec3{X: float32(tx), Y: float32(apronH + 0.12), Z: float32(tz)},
			math3d.Vec3{X: float32(tx), Y: float32(apronH + 0.72), Z: float32(tz)},
			0.008, 0.008, 6,
		)
		if idx == 1 {
			// Ash shovel blade
			p.iron.addBox(tx-0.045, apronH+0.06, tz-0.008, tx+0.045, apronH+0.17, tz+0.010)
		}
	}

	// 9. Stacked firewood logs on left hearth apron
	logRackX := -halfW + 0.26
	logRackZ := frontZ - 0.15
	p.iron.addBox(logRackX-0.18, apronH, logRackZ-0.09, logRackX-0.15, apronH+0.32, logRackZ+0.09)
	p.iron.addBox(logRackX+0.15, apronH, logRackZ-0.09, logRackX+0.18, apronH+0.32, logRackZ+0.09)
	for row := 0; row < 3; row++ {
		count := 3 - row%2
		for c := 0; c < count; c++ {
			lx := logRackX + (float64(c)-float64(count-1)*0.5)*0.095
			ly := apronH + 0.055 + float64(row)*0.082
			r := 0.042 + rng.rangeF(-0.005, 0.005)
			p.oak.addCylinder(
				math3d.Vec3{X: float32(lx), Y: float32(ly), Z: float32(logRackZ - 0.13)},
				math3d.Vec3{X: float32(lx), Y: float32(ly), Z: float32(logRackZ + 0.13)},
				r, r*0.95, 8,
			)
		}
	}

	// 10. Mantel props: pewter tankards & spice box on the oak mantel shelf
	tankardPositions := []float64{-halfW + 0.34, -halfW + 0.56, halfW - 0.38}
	for _, tx := range tankardPositions {
		tz := bodyFrontZ + 0.04 + rng.rangeF(-0.02, 0.02)
		mhrtAddTankard(p.pewter, tx, mantelTopY, tz, 0.055, 0.145)
	}
	// Wooden herb/salt box on mantel
	p.oak.addBox(0.32, mantelTopY, bodyFrontZ-0.05, 0.62, mantelTopY+0.13, bodyFrontZ+0.11)
	p.iron.addBox(0.45, mantelTopY+0.05, bodyFrontZ+0.105, 0.49, mantelTopY+0.09, bodyFrontZ+0.12)
}

func mhrtAddTankard(m *mhrtMesh, cx, cy, cz, r, h float64) {
	prof := [][2]float64{
		{r * 1.05, 0.00},
		{r * 1.05, h * 0.10},
		{r * 0.94, h * 0.14},
		{r * 0.86, h * 0.88},
		{r * 0.92, h * 0.95},
		{r * 0.88, h},
		{r * 0.78, h},
		{r * 0.78, h * 0.85},
		{0.00, h * 0.85},
	}
	m.addLathe(cx, cy, cz, prof, 12, true, false)
	// Curved D-handle on +X side
	pts := []math3d.Vec3{
		{X: float32(cx + r*0.86), Y: float32(cy + h*0.82), Z: float32(cz)},
		{X: float32(cx + r*1.45), Y: float32(cy + h*0.76), Z: float32(cz)},
		{X: float32(cx + r*1.48), Y: float32(cy + h*0.34), Z: float32(cz)},
		{X: float32(cx + r*0.92), Y: float32(cy + h*0.22), Z: float32(cz)},
	}
	m.addTube(pts, r*0.14, 6)
}

// -----------------------------------------------------------------------------
// Style 2: Bakery — Rustic Cottage Arched Red-Brick Bread-Oven Hearth
// -----------------------------------------------------------------------------

func mhrtBuildBakery(p *mhrtParts, lit bool, rng *mhrtRNG) {
	const (
		w      = 2.20
		d      = 1.35
		h      = 2.60
		halfW  = w * 0.5
		backZ  = -d * 0.5
		frontZ = d * 0.5
	)

	// 1. Stone plinth base & arched firewood storage alcove (Y = 0..0.84)
	plinthH := 0.08
	sillY := 0.84
	sillTopY := 0.96
	bodyFrontZ := frontZ - 0.18

	p.stone.addBox(-halfW, 0, backZ, halfW, plinthH, frontZ)
	// Left, right, and rear walls of lower brick base around firewood alcove
	basePierW := 0.44
	p.brick.addBox(-halfW+0.04, plinthH, backZ+0.02, -halfW+basePierW, sillY, bodyFrontZ)
	p.brick.addBox(halfW-basePierW, plinthH, backZ+0.02, halfW-0.04, sillY, bodyFrontZ)
	p.brick.addBox(-halfW+basePierW, plinthH, backZ+0.02, halfW-basePierW, sillY, backZ+0.20)
	// Brick lintel header above firewood alcove
	p.brick.addBox(-halfW+basePierW, sillY-0.14, backZ+0.20, halfW-basePierW, sillY, bodyFrontZ)

	// Stacked firewood filling the under-oven alcove
	alcoveW := w - 2*basePierW - 0.10
	for row := 0; row < 5; row++ {
		ly := plinthH + 0.055 + float64(row)*0.105
		cols := 8 - row%2
		step := alcoveW / float64(cols)
		for c := 0; c < cols; c++ {
			lx := -alcoveW*0.5 + (float64(c)+0.5)*step + rng.rangeF(-0.01, 0.01)
			r := 0.046 + rng.rangeF(-0.006, 0.006)
			p.oak.addCylinder(
				math3d.Vec3{X: float32(lx), Y: float32(ly), Z: float32(backZ + 0.28)},
				math3d.Vec3{X: float32(lx), Y: float32(ly), Z: float32(bodyFrontZ - 0.06 + rng.rangeF(-0.03, 0.03))},
				r, r*0.94, 8,
			)
		}
	}

	// 2. Thick projecting stone working hearth sill (Y = 0.84..0.96)
	p.stone.addBox(-halfW-0.04, sillY, backZ, halfW+0.04, sillTopY, frontZ)

	// 3. Upper arched red-brick oven surround & domed baking cavity (Y = 0.96..1.88)
	ovenTopY := 1.88
	archCenterY := sillTopY + 0.12
	archInnerR := 0.44
	archOuterR := 0.62
	ovenFrontZ := bodyFrontZ - 0.08

	// Left and right brick piers flanking the arch opening
	p.brick.addBox(-halfW+0.06, sillTopY, backZ+0.02, -archInnerR, ovenTopY, ovenFrontZ)
	p.brick.addBox(archInnerR, sillTopY, backZ+0.02, halfW-0.06, ovenTopY, ovenFrontZ)
	// Rear brick wall behind dome
	p.brick.addBox(-archInnerR, sillTopY, backZ+0.02, archInnerR, ovenTopY, backZ+0.20)
	// Spandrel brick infill above the semicircular arch
	p.brick.addBox(-archOuterR, archCenterY+archInnerR, backZ+0.02, archOuterR, ovenTopY, ovenFrontZ)
	// Radial red-brick voussoirs forming the crisp semicircular oven mouth
	voussoirs := 11
	for i := 0; i < voussoirs; i++ {
		a0 := math.Pi * float64(i) / float64(voussoirs)
		a1 := math.Pi * float64(i+1) / float64(voussoirs)
		// Slight alternating projection for authentic hand-laid brickwork
		proj := 0.015 + float64(i%2)*0.014
		p.brick.addArchBlock(0, archCenterY, archInnerR, archOuterR, a0+0.008, a1-0.008, ovenFrontZ-0.22, ovenFrontZ+proj)
	}

	// Recessed dark refractory oven floor & interior domed vault
	ovenFloorY := sillTopY + 0.02
	p.soot.addBox(-archInnerR, sillTopY, backZ+0.20, archInnerR, ovenFloorY, ovenFrontZ+0.02)
	// Interior brick barrel/dome lining
	domeSegs := 10
	for i := 0; i < domeSegs; i++ {
		a0 := math.Pi * float64(i) / float64(domeSegs)
		a1 := math.Pi * float64(i+1) / float64(domeSegs)
		p.soot.addArchBlock(0, archCenterY, archInnerR-0.02, archInnerR+0.04, a0, a1, backZ+0.20, ovenFrontZ-0.02)
	}

	// Propped-open wrought-iron oven door on right hinge
	doorX := archInnerR + 0.06
	p.iron.addBox(doorX, sillTopY+0.02, ovenFrontZ+0.01, doorX+0.34, sillTopY+0.46, ovenFrontZ+0.045)
	p.iron.addBox(doorX+0.28, sillTopY+0.20, ovenFrontZ+0.045, doorX+0.31, sillTopY+0.30, ovenFrontZ+0.085)

	// 4. Timber shelf ledge & tapered red-brick chimney flue (Y = 1.88..2.60)
	shelfTopY := ovenTopY + 0.08
	p.oak.addBox(-halfW+0.02, ovenTopY, ovenFrontZ-0.14, halfW-0.02, shelfTopY, ovenFrontZ+0.14)
	p.brick.addTaperedBox(
		-halfW+0.14, backZ+0.04, halfW-0.14, ovenFrontZ-0.04, shelfTopY,
		-0.46, backZ+0.04, 0.46, backZ+0.58, h-0.10,
	)
	// Corbeled brick chimney cap
	p.brick.addBox(-0.52, h-0.10, backZ+0.02, 0.52, h, backZ+0.62)

	// 5. Glowing ember floor & low oven flames when lit
	emberZ := (backZ + 0.24 + ovenFrontZ - 0.12) * 0.5
	if lit {
		p.embers.addEmberBed(0, ovenFloorY, emberZ-0.08, 0.34, 0.065, 0.28, rng)
		for i := 0; i < 5; i++ {
			fx := rng.rangeF(-0.24, 0.24)
			fz := emberZ - 0.12 + rng.rangeF(-0.12, 0.10)
			p.flames.addFlameTongue(fx, ovenFloorY+0.05, fz, rng.rangeF(0.045, 0.075), rng.rangeF(0.18, 0.32), rng.rangeF(-0.03, 0.03), 0.03, rng.rangeF(0, 6.28))
		}
	} else {
		// Unlit charcoal mound
		p.soot.addEmberBed(0, ovenFloorY, emberZ-0.08, 0.30, 0.055, 0.24, rng)
	}

	// 6. Wooden baker's peel paddle leaning against left pier
	peelBase := math3d.Vec3{X: float32(-halfW + 0.22), Y: float32(plinthH + 0.02), Z: float32(frontZ - 0.06)}
	peelTop := math3d.Vec3{X: float32(-halfW + 0.38), Y: float32(sillTopY + 0.82), Z: float32(ovenFrontZ + 0.06)}
	p.oak.addCylinder(peelBase, peelTop, 0.017, 0.015, 8)
	// Flat wooden peel paddle blade near top
	p.oak.addBox(float64(peelTop.X)-0.13, float64(peelTop.Y)-0.08, float64(peelTop.Z)-0.012,
		float64(peelTop.X)+0.13, float64(peelTop.Y)+0.22, float64(peelTop.Z)+0.012)

	// 7. Stacked round bread loaves on wooden cooling board on hearth sill & upper shelf
	boardX := -halfW + 0.38
	boardZ := frontZ - 0.12
	p.oak.addBox(boardX-0.28, sillTopY, boardZ-0.14, boardX+0.28, sillTopY+0.025, boardZ+0.14)
	mhrtAddBreadLoaf(p.bread, boardX-0.12, sillTopY+0.025, boardZ, 0.115, 0.095)
	mhrtAddBreadLoaf(p.bread, boardX+0.12, sillTopY+0.025, boardZ+0.01, 0.110, 0.092)
	mhrtAddBreadLoaf(p.bread, boardX, sillTopY+0.105, boardZ-0.01, 0.105, 0.088)

	// Extra round loaves cooling on upper timber shelf
	mhrtAddBreadLoaf(p.bread, -0.58, shelfTopY, ovenFrontZ+0.02, 0.11, 0.09)
	mhrtAddBreadLoaf(p.bread, 0.54, shelfTopY, ovenFrontZ+0.02, 0.115, 0.092)
	// Pewter water pitcher on upper shelf
	mhrtAddTankard(p.pewter, 0.12, shelfTopY, ovenFrontZ+0.03, 0.06, 0.16)
}

func mhrtAddBreadLoaf(m *mhrtMesh, cx, cy, cz, rx, h float64) {
	prof := [][2]float64{
		{rx * 0.82, 0.00},
		{rx * 0.98, h * 0.22},
		{rx * 1.00, h * 0.48},
		{rx * 0.86, h * 0.76},
		{rx * 0.52, h * 0.94},
		{0.00, h},
	}
	m.addLathe(cx, cy, cz, prof, 14, true, false)
}

// -----------------------------------------------------------------------------
// Style 3: GreatHall — Monumental Gothic Castle Carved Limestone Fireplace
// -----------------------------------------------------------------------------

func mhrtBuildGreatHall(p *mhrtParts, lit bool, rng *mhrtRNG) {
	const (
		w      = 3.60
		d      = 1.35
		h      = 4.20
		halfW  = w * 0.5
		backZ  = -d * 0.5
		frontZ = d * 0.5
	)

	// 1. Stepped flagstone hearth dais / apron (Y = 0..0.14)
	step1H := 0.07
	apronH := 0.14
	p.stone.addBox(-halfW, 0, backZ, halfW, step1H, frontZ)
	p.limestone.addBox(-halfW+0.08, step1H, backZ, halfW-0.08, apronH, frontZ-0.08)

	// 2. Massive carved limestone jambs & clustered Gothic pilasters (Y = 0.14..1.98)
	bodyFrontZ := frontZ - 0.30
	jambW := 0.62
	mantelBaseY := 1.98
	mantelTopY := 2.26

	p.limestone.addBox(-halfW+0.10, apronH, backZ, -halfW+0.10+jambW, mantelBaseY, bodyFrontZ)
	p.limestone.addBox(halfW-0.10-jambW, apronH, backZ, halfW-0.10, mantelBaseY, bodyFrontZ)
	// Clustered Gothic colonnettes on the front faces of both jambs
	for _, side := range []float64{-1, 1} {
		cx := side * (halfW - 0.10 - jambW*0.48)
		cz := bodyFrontZ + 0.04
		// Plinth base
		p.limestone.addBox(cx-0.18, apronH, cz-0.14, cx+0.18, apronH+0.18, cz+0.14)
		// Central shaft + flanking slim shafts
		p.limestone.addCylinder(
			math3d.Vec3{X: float32(cx), Y: float32(apronH + 0.18), Z: float32(cz)},
			math3d.Vec3{X: float32(cx), Y: float32(mantelBaseY - 0.16), Z: float32(cz)},
			0.085, 0.080, 12,
		)
		for _, off := range []float64{-0.11, 0.11} {
			p.limestone.addCylinder(
				math3d.Vec3{X: float32(cx + off), Y: float32(apronH + 0.18), Z: float32(cz - 0.03)},
				math3d.Vec3{X: float32(cx + off), Y: float32(mantelBaseY - 0.16), Z: float32(cz - 0.03)},
				0.042, 0.040, 10,
			)
		}
		// Carved Gothic capital
		p.limestone.addTaperedBox(cx-0.15, cz-0.12, cx+0.15, cz+0.12, mantelBaseY-0.16,
			cx-0.22, cz-0.16, cx+0.22, cz+0.18, mantelBaseY)
	}

	// 3. Pointed Gothic Tudor stone arch spanning firebox opening
	openHalfW := halfW - 0.10 - jambW
	springY := 1.28
	// Left and right pointed arch curves meeting at apex (0, mantelBaseY - 0.10)
	archSegs := 7
	rArch := openHalfW * 1.45
	leftCenterX := openHalfW - rArch
	rightCenterX := -openHalfW + rArch
	maxAng := math.Acos((rArch - openHalfW) / rArch)
	for i := 0; i < archSegs; i++ {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		// Right arc (centered at leftCenterX, sweeping from 0 to maxAng)
		p.limestone.addArchBlock(leftCenterX, springY, rArch-0.16, rArch, t0*maxAng, t1*maxAng, bodyFrontZ-0.28, bodyFrontZ+0.04)
		// Left arc (centered at rightCenterX, sweeping from pi-maxAng to pi)
		p.limestone.addArchBlock(rightCenterX, springY, rArch-0.16, rArch, math.Pi-t1*maxAng, math.Pi-t0*maxAng, bodyFrontZ-0.28, bodyFrontZ+0.04)
	}
	// Spandrel stone wall above the arch up to mantel cornice
	p.limestone.addBox(-openHalfW, springY+0.44, backZ, openHalfW, mantelBaseY, bodyFrontZ-0.02)

	// Recessed soot-darkened firebox & cast-iron heraldic fireback plate
	fireboxBackZ := backZ + 0.22
	p.limestone.addBox(-openHalfW, apronH, backZ, openHalfW, mantelBaseY, fireboxBackZ)
	p.soot.addBox(-openHalfW, apronH, fireboxBackZ, openHalfW, mantelBaseY-0.12, fireboxBackZ+0.06)
	p.soot.addBox(-openHalfW, apronH, fireboxBackZ+0.04, openHalfW, apronH+0.03, bodyFrontZ-0.08)
	// Cast-iron fireback plate with raised frame border
	p.iron.addBox(-0.68, apronH+0.03, fireboxBackZ+0.06, 0.68, apronH+1.18, fireboxBackZ+0.11)
	p.iron.addBox(-0.62, apronH+0.09, fireboxBackZ+0.11, 0.62, apronH+0.15, fireboxBackZ+0.135)
	p.iron.addBox(-0.62, apronH+1.06, fireboxBackZ+0.11, 0.62, apronH+1.12, fireboxBackZ+0.135)

	// 4. Deeply molded carved limestone mantel cornice with dentils (Y = 1.98..2.26)
	p.limestone.addBox(-halfW+0.04, mantelBaseY, backZ, halfW-0.04, mantelBaseY+0.14, bodyFrontZ+0.14)
	// Dentil blocks under top shelf
	dentils := 15
	for i := 0; i < dentils; i++ {
		dx := -halfW + 0.16 + float64(i)*(w-0.32)/float64(dentils-1)
		p.limestone.addBox(dx-0.045, mantelBaseY+0.10, bodyFrontZ+0.14, dx+0.045, mantelBaseY+0.18, bodyFrontZ+0.20)
	}
	// Projecting carved mantel shelf
	p.limestone.addBox(-halfW-0.04, mantelBaseY+0.18, backZ, halfW+0.04, mantelTopY, bodyFrontZ+0.24)

	// 5. Tall tapered overmantel chimney breast & sculpted heraldic crest (Y = 2.26..4.20)
	crestTopY := h - 0.24
	p.limestone.addTaperedBox(
		-halfW+0.22, backZ, halfW-0.22, bodyFrontZ+0.02, mantelTopY,
		-1.18, backZ, 1.18, backZ+0.82, crestTopY,
	)
	// Sculpted Gothic recessed crest frame on the front face of the overmantel
	frameZ := bodyFrontZ - 0.04
	p.limestone.addBox(-0.76, mantelTopY+0.16, frameZ-0.06, 0.76, mantelTopY+0.28, frameZ+0.08)
	p.limestone.addBox(-0.76, mantelTopY+1.36, frameZ-0.06, 0.76, mantelTopY+1.48, frameZ+0.08)
	p.limestone.addBox(-0.76, mantelTopY+0.28, frameZ-0.06, -0.64, mantelTopY+1.36, frameZ+0.08)
	p.limestone.addBox(0.64, mantelTopY+0.28, frameZ-0.06, 0.76, mantelTopY+1.36, frameZ+0.08)

	// Heraldic heater shield in relief inside the crest frame
	shieldCY := mantelTopY + 0.84
	p.limestone.addTaperedBox(-0.34, frameZ-0.02, 0.34, frameZ+0.07, shieldCY-0.06,
		-0.38, frameZ-0.02, 0.38, frameZ+0.07, shieldCY+0.34)
	p.limestone.addTaperedBox(-0.04, frameZ-0.02, 0.04, frameZ+0.07, shieldCY-0.44,
		-0.34, frameZ-0.02, 0.34, frameZ+0.07, shieldCY-0.06)
	// Burnished brass heraldic cross & crown accent on shield
	p.brass.addBox(-0.045, shieldCY-0.34, frameZ+0.065, 0.045, shieldCY+0.28, frameZ+0.105)
	p.brass.addBox(-0.26, shieldCY+0.02, frameZ+0.065, 0.26, shieldCY+0.11, frameZ+0.105)

	// Crenellated Gothic castle cornice crowning the chimney breast
	p.limestone.addBox(-1.24, crestTopY, backZ, 1.24, crestTopY+0.12, backZ+0.88)
	for i := 0; i < 6; i++ {
		mx := -1.10 + float64(i)*0.44
		p.limestone.addBox(mx-0.13, crestTopY+0.12, backZ+0.70, mx+0.13, h, backZ+0.88)
	}

	// 6. Massive forged-iron andirons (firedogs) & blazing log pyre
	fireZ := (fireboxBackZ + bodyFrontZ) * 0.5
	for _, side := range []float64{-0.64, 0.64} {
		// Horizontal iron billet bar
		p.iron.addBox(side-0.035, apronH+0.12, fireboxBackZ+0.14, side+0.035, apronH+0.18, bodyFrontZ-0.06)
		// Rear support leg
		p.iron.addBox(side-0.03, apronH, fireboxBackZ+0.18, side+0.03, apronH+0.14, fireboxBackZ+0.24)
		// Arched splayed front legs
		frontLegZ := bodyFrontZ - 0.08
		p.iron.addCylinder(
			math3d.Vec3{X: float32(side - 0.14), Y: float32(apronH), Z: float32(frontLegZ + 0.04)},
			math3d.Vec3{X: float32(side), Y: float32(apronH + 0.18), Z: float32(frontLegZ)},
			0.024, 0.026, 8,
		)
		p.iron.addCylinder(
			math3d.Vec3{X: float32(side + 0.14), Y: float32(apronH), Z: float32(frontLegZ + 0.04)},
			math3d.Vec3{X: float32(side), Y: float32(apronH + 0.18), Z: float32(frontLegZ)},
			0.024, 0.026, 8,
		)
		// Tall upright shaft with lathed knop & spear finial
		p.iron.addCylinder(
			math3d.Vec3{X: float32(side), Y: float32(apronH + 0.16), Z: float32(frontLegZ)},
			math3d.Vec3{X: float32(side), Y: float32(apronH + 0.78), Z: float32(frontLegZ)},
			0.032, 0.022, 10,
		)
		p.iron.addLathe(side, apronH+0.76, frontLegZ, [][2]float64{
			{0.022, 0.0}, {0.065, 0.05}, {0.045, 0.11}, {0.070, 0.16}, {0.028, 0.24}, {0.005, 0.30},
		}, 10, false, false)
	}

	// Massive log pyre
	p.oak.addFirewoodPyre(0, apronH+0.14, fireZ, 1.32, 0.56, 0.068, rng)
	if lit {
		p.embers.addEmberBed(0, apronH+0.03, fireZ, 0.68, 0.14, 0.34, rng)
		for i := 0; i < 11; i++ {
			fx := rng.rangeF(-0.56, 0.56)
			fz := fireZ + rng.rangeF(-0.18, 0.18)
			fh := rng.rangeF(0.38, 0.86)
			fr := rng.rangeF(0.075, 0.135)
			p.flames.addFlameTongue(fx, apronH+0.16, fz, fr, fh, rng.rangeF(-0.07, 0.07), rng.rangeF(-0.05, 0.05), rng.rangeF(0, 6.28))
		}
	}

	// 7. Twin ornate brass candelabra on the carved limestone mantel ledge
	for _, side := range []float64{-1, 1} {
		cx := side * (halfW - 0.42)
		cz := bodyFrontZ + 0.08
		mhrtAddCandelabra(p, cx, mantelTopY, cz, lit)
	}
}

func mhrtAddCandelabra(p *mhrtParts, cx, cy, cz float64, lit bool) {
	// Turned brass base and baluster stem
	stemProf := [][2]float64{
		{0.11, 0.00},
		{0.10, 0.025},
		{0.055, 0.055},
		{0.025, 0.09},
		{0.038, 0.18},
		{0.020, 0.28},
		{0.032, 0.38},
		{0.018, 0.46},
		{0.048, 0.49},
		{0.036, 0.51},
	}
	p.brass.addLathe(cx, cy, cz, stemProf, 12, true, true)

	// Two curved scrolling side arms + central candle socket
	candleCoords := [][3]float64{{cx, cy + 0.51, cz}}
	for _, dir := range []float64{-1, 1} {
		pts := []math3d.Vec3{
			{X: float32(cx), Y: float32(cy + 0.34), Z: float32(cz)},
			{X: float32(cx + dir*0.10), Y: float32(cy + 0.31), Z: float32(cz)},
			{X: float32(cx + dir*0.18), Y: float32(cy + 0.38), Z: float32(cz)},
			{X: float32(cx + dir*0.20), Y: float32(cy + 0.46), Z: float32(cz)},
		}
		p.brass.addTube(pts, 0.011, 6)
		// Drip pan saucer
		p.brass.addLathe(cx+dir*0.20, cy+0.45, cz, [][2]float64{
			{0.014, 0.0}, {0.044, 0.018}, {0.036, 0.028},
		}, 10, true, true)
		candleCoords = append(candleCoords, [3]float64{cx + dir*0.20, cy + 0.475, cz})
	}

	// Beeswax candles & optional emissive candle flames
	for idx, c := range candleCoords {
		ch := 0.16
		if idx == 0 {
			ch = 0.20
		}
		p.wax.addCylinder(
			math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
			math3d.Vec3{X: float32(c[0]), Y: float32(c[1] + ch), Z: float32(c[2])},
			0.017, 0.015, 8,
		)
		if lit {
			p.flames.addFlameTongue(c[0], c[1]+ch, c[2], 0.016, 0.055, 0, 0, float64(idx)*1.7)
		}
	}
}

// -----------------------------------------------------------------------------
// Assembly, Scaling, Bounds & GLB Export
// -----------------------------------------------------------------------------

func mhrtBuild(opts mhrtOptions) (*scenemodel.Built, mhrtReport, error) {
	defW, defD, defH := mhrtDefaultDims(opts.Style)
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

	rng := mhrtNewRNG(opts.Seed)
	p := mhrtNewParts()

	switch opts.Style {
	case "bakery":
		mhrtBuildBakery(p, opts.Lit, rng)
	case "greathall":
		mhrtBuildGreatHall(p, opts.Lit, rng)
	default:
		mhrtBuildTavern(p, opts.Lit, rng)
	}

	// Compute current canonical bounds to scale cleanly to (targetW, targetD, targetH)
	slots := p.slots()
	sx := float32(targetW / defW)
	sy := float32(targetH / defH)
	sz := float32(targetD / defD)

	invSX := float32(1.0 / float64(sx))
	invSY := float32(1.0 / float64(sy))
	invSZ := float32(1.0 / float64(sz))

	// First pass: scale and find minimum Y to guarantee exact grounding at Y=0.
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
			sl.mesh.normals[i] = mhrtNormalize(math3d.Vec3{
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
			Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
		})
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:        sl.spec.name,
				DoubleSided: sl.spec.name == "hearth_flames", // seen from both sides
				BaseColor:   sl.spec.color,
				Roughness:   sl.spec.roughness,
				Metallic:    sl.spec.metallic,
				Emissive:    sl.spec.emissive,
			},
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mhrtCleanZero(bMin[axis])
		bMax[axis] = mhrtCleanZero(bMax[axis])
	}

	nodeName := "hearth_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mhrtReport{}, err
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

	rep := mhrtReport{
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

func mhrtWriteGLB(outPath string, opts mhrtOptions) (mhrtReport, error) {
	built, rep, err := mhrtBuild(opts)
	if err != nil {
		return mhrtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhrtReport{}, fmt.Errorf("gen mesh fireplace: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhrtReport{}, err
	}
	if err := mhrtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhrtReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mhrtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfireplace-*.tmp")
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

func mhrtCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mhrtAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mhrtSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mhrtScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func mhrtCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mhrtLen(a math3d.Vec3) float64 {
	return math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
}

func mhrtNormalize(a math3d.Vec3) math3d.Vec3 {
	l := mhrtLen(a)
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}

func mhrtBasis(dir math3d.Vec3) (u, v math3d.Vec3) {
	ref := math3d.Vec3{Y: 1}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1}
	}
	u = mhrtNormalize(mhrtCross(ref, dir))
	v = mhrtNormalize(mhrtCross(dir, u))
	return u, v
}
