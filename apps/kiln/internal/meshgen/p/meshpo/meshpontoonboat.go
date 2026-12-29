package meshpo

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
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
	mpntbDefaultStyle  = "leisure"
	mpntbDefaultWidth  = 2.6
	mpntbDefaultDepth  = 6.8
	mpntbDefaultHeight = 2.4
	mpntbDefaultCanopy = true
	mpntbDefaultLit    = false
	mpntbDefaultSeed   = int64(1)
)

var MeshpontoonboatCommand = &clikit.Command{
	Name:    "meshpontoonboat",
	Summary: "Generate a procedural twin-pontoon boat GLB (leisure lake cruiser, utility river work barge, or fishing pontoon deck boat)",
	Define:  mpntbDefine,
}

type mpntbOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Canopy bool
	Lit    bool
	Seed   int64
}

type mpntbReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Canopy      bool       `json:"canopy"`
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

type mpntbResult struct {
	clikit.Result
	mpntbReport
}

func mpntbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		canopy  bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mpntbDefaultStyle, "pontoon boat `style`: leisure, utility, or fishing")
	fs.Float64Var(&width, "width", mpntbDefaultWidth, "overall beam width in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", mpntbDefaultDepth, "overall hull length in `metres` (> 0)")
	fs.Float64Var(&height, "height", mpntbDefaultHeight, "overall height in `metres` (> 0)")
	fs.BoolVar(&canopy, "canopy", mpntbDefaultCanopy, "include folding bimini top canopy")
	fs.BoolVar(&lit, "lit", mpntbDefaultLit, "illuminate navigation, docking, helm, and deck courtesy lights")
	fs.Int64Var(&seed, "seed", mpntbDefaultSeed, "deterministic detail and prop layout `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pontoonboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pontoonboat needs -o <output.glb>")
		}
		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "leisure", "utility", "fishing":
		default:
			return clikit.Usagef("-style must be leisure, utility, or fishing, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mpntbOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Canopy: canopy,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mpntbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpntbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpontoonboat"},
			mpntbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s pontoon boat, %.3gm x %.3gm x %.3gm, canopy=%t, lit=%t, %d mats, %d verts, %d tris)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Canopy, rep.Lit,
				rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mpntbMatID int

const (
	mpntbMatAluminum mpntbMatID = iota
	mpntbMatHullAccent
	mpntbMatDeck
	mpntbMatVinyl
	mpntbMatTrim
	mpntbMatCanopy
	mpntbMatGlass
	mpntbMatAccent
	mpntbMatLightPort
	mpntbMatLightStbd
	mpntbMatLightDeck
	mpntbMatCount
)

type mpntbMatSpec struct {
	name      string
	color     math3d.Vec4
	roughness float64
	metallic  float64
	emissive  math3d.Vec3
}

func mpntbMaterials(opts mpntbOptions) [mpntbMatCount]mpntbMatSpec {
	mats := [mpntbMatCount]mpntbMatSpec{
		mpntbMatAluminum: {
			name:      "brushed_aluminum",
			color:     math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.78, W: 1},
			roughness: 0.34,
			metallic:  0.86,
		},
		mpntbMatHullAccent: {
			name:      "hull_panel_navy",
			color:     math3d.Vec4{X: 0.12, Y: 0.24, Z: 0.42, W: 1},
			roughness: 0.38,
			metallic:  0.42,
		},
		mpntbMatDeck: {
			name:      "marine_teak_deck",
			color:     math3d.Vec4{X: 0.56, Y: 0.42, Z: 0.28, W: 1},
			roughness: 0.78,
			metallic:  0.02,
		},
		mpntbMatVinyl: {
			name:      "marine_vinyl_cream",
			color:     math3d.Vec4{X: 0.86, Y: 0.83, Z: 0.76, W: 1},
			roughness: 0.62,
			metallic:  0.0,
		},
		mpntbMatTrim: {
			name:      "dark_marine_trim",
			color:     math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1},
			roughness: 0.48,
			metallic:  0.18,
		},
		mpntbMatCanopy: {
			name:      "bimini_canvas",
			color:     math3d.Vec4{X: 0.14, Y: 0.23, Z: 0.38, W: 1},
			roughness: 0.88,
			metallic:  0.0,
		},
		mpntbMatGlass: {
			name:      "tinted_windscreen",
			color:     math3d.Vec4{X: 0.14, Y: 0.22, Z: 0.28, W: 1},
			roughness: 0.12,
			metallic:  0.15,
		},
		mpntbMatAccent: {
			name:      "varnished_teak_trim",
			color:     math3d.Vec4{X: 0.44, Y: 0.26, Z: 0.13, W: 1},
			roughness: 0.42,
			metallic:  0.02,
		},
		mpntbMatLightPort: {
			name:      "nav_light_port",
			color:     math3d.Vec4{X: 0.62, Y: 0.10, Z: 0.10, W: 1},
			roughness: 0.22,
			metallic:  0.05,
		},
		mpntbMatLightStbd: {
			name:      "nav_light_starboard",
			color:     math3d.Vec4{X: 0.10, Y: 0.58, Z: 0.22, W: 1},
			roughness: 0.22,
			metallic:  0.05,
		},
		mpntbMatLightDeck: {
			name:      "deck_stern_light",
			color:     math3d.Vec4{X: 0.84, Y: 0.82, Z: 0.74, W: 1},
			roughness: 0.20,
			metallic:  0.05,
		},
	}

	switch opts.Style {
	case "utility":
		mats[mpntbMatAluminum] = mpntbMatSpec{
			name:      "galvanized_barge_steel",
			color:     math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.61, W: 1},
			roughness: 0.48,
			metallic:  0.82,
		}
		mats[mpntbMatHullAccent] = mpntbMatSpec{
			name:      "workboat_safety_yellow",
			color:     math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.12, W: 1},
			roughness: 0.52,
			metallic:  0.24,
		}
		mats[mpntbMatDeck] = mpntbMatSpec{
			name:      "steel_treadplate_deck",
			color:     math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.28, W: 1},
			roughness: 0.64,
			metallic:  0.65,
		}
		mats[mpntbMatVinyl] = mpntbMatSpec{
			name:      "heavy_duty_seat_vinyl",
			color:     math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1},
			roughness: 0.72,
			metallic:  0.0,
		}
		mats[mpntbMatCanopy] = mpntbMatSpec{
			name:      "industrial_tarp_canopy",
			color:     math3d.Vec4{X: 0.34, Y: 0.37, Z: 0.39, W: 1},
			roughness: 0.90,
			metallic:  0.0,
		}
		mats[mpntbMatAccent] = mpntbMatSpec{
			name:      "cargo_crate_timber",
			color:     math3d.Vec4{X: 0.54, Y: 0.40, Z: 0.23, W: 1},
			roughness: 0.84,
			metallic:  0.0,
		}
	case "fishing":
		mats[mpntbMatHullAccent] = mpntbMatSpec{
			name:      "angler_forest_hull",
			color:     math3d.Vec4{X: 0.15, Y: 0.31, Z: 0.24, W: 1},
			roughness: 0.42,
			metallic:  0.35,
		}
		mats[mpntbMatDeck] = mpntbMatSpec{
			name:      "marine_carpet_slate",
			color:     math3d.Vec4{X: 0.32, Y: 0.36, Z: 0.38, W: 1},
			roughness: 0.92,
			metallic:  0.0,
		}
		mats[mpntbMatVinyl] = mpntbMatSpec{
			name:      "angler_khaki_vinyl",
			color:     math3d.Vec4{X: 0.66, Y: 0.62, Z: 0.52, W: 1},
			roughness: 0.66,
			metallic:  0.0,
		}
		mats[mpntbMatCanopy] = mpntbMatSpec{
			name:      "angler_sage_canvas",
			color:     math3d.Vec4{X: 0.24, Y: 0.32, Z: 0.27, W: 1},
			roughness: 0.88,
			metallic:  0.0,
		}
		mats[mpntbMatAccent] = mpntbMatSpec{
			name:      "tackle_rod_graphite",
			color:     math3d.Vec4{X: 0.68, Y: 0.46, Z: 0.18, W: 1},
			roughness: 0.36,
			metallic:  0.55,
		}
	}

	if opts.Lit {
		mats[mpntbMatLightPort].color = math3d.Vec4{X: 1.0, Y: 0.24, Z: 0.20, W: 1}
		mats[mpntbMatLightPort].emissive = math3d.Vec3{X: 3.4, Y: 0.35, Z: 0.22}

		mats[mpntbMatLightStbd].color = math3d.Vec4{X: 0.20, Y: 1.0, Z: 0.36, W: 1}
		mats[mpntbMatLightStbd].emissive = math3d.Vec3{X: 0.25, Y: 3.2, Z: 0.55}

		mats[mpntbMatLightDeck].color = math3d.Vec4{X: 1.0, Y: 0.94, Z: 0.78, W: 1}
		mats[mpntbMatLightDeck].emissive = math3d.Vec3{X: 2.8, Y: 2.4, Z: 1.65}
	}

	return mats
}

type mpntbVec3 struct {
	X, Y, Z float64
}

func mpntbV(x, y, z float64) mpntbVec3 { return mpntbVec3{X: x, Y: y, Z: z} }

func mpntbAdd(a, b mpntbVec3) mpntbVec3 { return mpntbVec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func mpntbSub(a, b mpntbVec3) mpntbVec3 { return mpntbVec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func mpntbMul(a mpntbVec3, s float64) mpntbVec3 {
	return mpntbVec3{a.X * s, a.Y * s, a.Z * s}
}
func mpntbDot(a, b mpntbVec3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func mpntbCross(a, b mpntbVec3) mpntbVec3 {
	return mpntbVec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}
func mpntbLen(a mpntbVec3) float64 { return math.Sqrt(mpntbDot(a, a)) }
func mpntbNorm(a mpntbVec3) mpntbVec3 {
	l := mpntbLen(a)
	if l < 1e-9 {
		return mpntbVec3{0, 1, 0}
	}
	return mpntbMul(a, 1.0/l)
}

func mpntbBasisFromAxis(axis mpntbVec3) (mpntbVec3, mpntbVec3, mpntbVec3) {
	y := mpntbNorm(axis)
	ref := mpntbV(0, 1, 0)
	if math.Abs(mpntbDot(y, ref)) > 0.92 {
		ref = mpntbV(1, 0, 0)
	}
	x := mpntbNorm(mpntbCross(ref, y))
	z := mpntbNorm(mpntbCross(y, x))
	return x, y, z
}

type mpntbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mpntbBuilder struct {
	sub [mpntbMatCount]mpntbSubmesh
	rng *rand.Rand
}

func mpntbNewBuilder(seed int64) *mpntbBuilder {
	return &mpntbBuilder{
		rng: rand.New(rand.NewSource(seed*7919 + 31)),
	}
}

func (b *mpntbBuilder) addVertex(mat mpntbMatID, pos, norm mpntbVec3, u, v float64) uint32 {
	tn := mpntbNorm(norm)
	sm := &b.sub[mat]
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{X: float32(pos.X), Y: float32(pos.Y), Z: float32(pos.Z)})
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(tn.X), Y: float32(tn.Y), Z: float32(tn.Z)})
	sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mpntbBuilder) addTri(mat mpntbMatID, i0, i1, i2 uint32) {
	sm := &b.sub[mat]
	sm.indices = append(sm.indices, i0, i1, i2)
}

func (b *mpntbBuilder) addQuad(mat mpntbMatID, p0, p1, p2, p3 mpntbVec3, uScale, vScale float64) {
	e1 := mpntbSub(p1, p0)
	e2 := mpntbSub(p2, p0)
	n := mpntbNorm(mpntbCross(e1, e2))
	i0 := b.addVertex(mat, p0, n, 0, 0)
	i1 := b.addVertex(mat, p1, n, uScale, 0)
	i2 := b.addVertex(mat, p2, n, uScale, vScale)
	i3 := b.addVertex(mat, p3, n, 0, vScale)
	b.addTri(mat, i0, i1, i2)
	b.addTri(mat, i0, i2, i3)
}

func (b *mpntbBuilder) addBox(mat mpntbMatID, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	b.addQuad(mat, mpntbV(x0, y0, z1), mpntbV(x1, y0, z1), mpntbV(x1, y1, z1), mpntbV(x0, y1, z1), sx, sy)
	b.addQuad(mat, mpntbV(x1, y0, z0), mpntbV(x0, y0, z0), mpntbV(x0, y1, z0), mpntbV(x1, y1, z0), sx, sy)
	b.addQuad(mat, mpntbV(x1, y0, z1), mpntbV(x1, y0, z0), mpntbV(x1, y1, z0), mpntbV(x1, y1, z1), sz, sy)
	b.addQuad(mat, mpntbV(x0, y0, z0), mpntbV(x0, y0, z1), mpntbV(x0, y1, z1), mpntbV(x0, y1, z0), sz, sy)
	b.addQuad(mat, mpntbV(x0, y1, z1), mpntbV(x1, y1, z1), mpntbV(x1, y1, z0), mpntbV(x0, y1, z0), sx, sz)
	b.addQuad(mat, mpntbV(x0, y0, z0), mpntbV(x1, y0, z0), mpntbV(x1, y0, z1), mpntbV(x0, y0, z1), sx, sz)
}

func (b *mpntbBuilder) addOrientedBox(mat mpntbMatID, center, ax, ay, az mpntbVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ux := mpntbMul(mpntbNorm(ax), sx*0.5)
	uy := mpntbMul(mpntbNorm(ay), sy*0.5)
	uz := mpntbMul(mpntbNorm(az), sz*0.5)

	pt := func(ix, iy, iz float64) mpntbVec3 {
		return mpntbAdd(center, mpntbAdd(mpntbMul(ux, ix), mpntbAdd(mpntbMul(uy, iy), mpntbMul(uz, iz))))
	}
	b.addQuad(mat, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), sx, sy)
	b.addQuad(mat, pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), sx, sy)
	b.addQuad(mat, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), sz, sy)
	b.addQuad(mat, pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), sz, sy)
	b.addQuad(mat, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), sx, sz)
	b.addQuad(mat, pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), sx, sz)
}

func (b *mpntbBuilder) addCylinder(mat mpntbMatID, p0, p1 mpntbVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dir := mpntbSub(p1, p0)
	h := mpntbLen(dir)
	if h < 1e-6 {
		return
	}
	ux, uy, uz := mpntbBasisFromAxis(dir)
	dr := r0 - r1
	slopeLen := math.Sqrt(h*h + dr*dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mpntbAdd(mpntbMul(ux, ca), mpntbMul(uz, sa))
		n := mpntbNorm(mpntbAdd(mpntbMul(radial, nr), mpntbMul(uy, ny)))
		v0 := mpntbAdd(p0, mpntbMul(radial, r0))
		v1 := mpntbAdd(p1, mpntbMul(radial, r1))
		ring0[i] = b.addVertex(mat, v0, n, u, 0)
		ring1[i] = b.addVertex(mat, v1, n, u, h)
	}
	for i := 0; i < segs; i++ {
		b.addTri(mat, ring0[i], ring0[i+1], ring1[i+1])
		b.addTri(mat, ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mpntbMul(uy, -1)
		cIdx := b.addVertex(mat, p0, n0, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mpntbAdd(mpntbMul(ux, ca), mpntbMul(uz, sa))
			pts[i] = b.addVertex(mat, mpntbAdd(p0, mpntbMul(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(mat, cIdx, pts[i+1], pts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := uy
		cIdx := b.addVertex(mat, p1, n1, 0.5, 0.5)
		pts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mpntbAdd(mpntbMul(ux, ca), mpntbMul(uz, sa))
			pts[i] = b.addVertex(mat, mpntbAdd(p1, mpntbMul(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.addTri(mat, cIdx, pts[i], pts[i+1])
		}
	}
}

func (b *mpntbBuilder) addTube(mat mpntbMatID, p0, p1 mpntbVec3, r float64, segs int) {
	b.addCylinder(mat, p0, p1, r, r, segs, true, true)
}

func (b *mpntbBuilder) addTorusRing(mat mpntbMatID, center, axis mpntbVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ux, uy, uz := mpntbBasisFromAxis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mpntbAdd(mpntbMul(ux, ct), mpntbMul(uz, st))
		ringCenter := mpntbAdd(center, mpntbMul(radDir, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := mpntbNorm(mpntbAdd(mpntbMul(radDir, cp), mpntbMul(uy, sp)))
			pos := mpntbAdd(ringCenter, mpntbMul(n, minorR))
			grid[i][j] = b.addVertex(mat, pos, n, u*4.0, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			b.addTri(mat, grid[i][j], grid[i+1][j], grid[i+1][j+1])
			b.addTri(mat, grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mpntbLayout holds derived dimensions shared across all hull, deck, railing, and prop builders.
type mpntbLayout struct {
	w, d, h     float64
	halfW       float64
	halfD       float64
	tubeR       float64
	tubeX       float64
	deckY       float64
	deckThick   float64
	deckZMin    float64
	deckZMax    float64
	railTopY    float64
	railZMin    float64
	railZMax    float64
	canopyTopY  float64
	consoleX    float64
	consoleZ    float64
	motorMountZ float64
}

func mpntbComputeLayout(opts mpntbOptions) mpntbLayout {
	w, d, h := opts.Width, opts.Depth, opts.Height
	tubeR := math.Min(w*0.145, h*0.155)
	if tubeR < 0.08 {
		tubeR = 0.08
	}
	tubeX := w*0.5 - tubeR - w*0.03
	if tubeX < tubeR*1.15 {
		tubeX = tubeR * 1.15
	}
	subBeamH := math.Max(0.06, h*0.032)
	riserH := math.Max(0.05, tubeR*0.24)
	deckThick := math.Max(0.04, h*0.022)
	deckY := tubeR*2.0 + riserH + subBeamH + deckThick

	railH := math.Min(h*0.30, math.Max(0.42, h-deckY-0.45))
	if railH < 0.22 {
		railH = 0.22
	}
	railTopY := deckY + railH

	deckZMin := -d*0.5 + d*0.06
	deckZMax := d*0.5 - d*0.08
	railZMin := deckZMin + d*0.06
	railZMax := deckZMax - d*0.09
	if opts.Style == "utility" {
		railZMax = deckZMax - d*0.04
	} else if opts.Style == "fishing" {
		railZMin = deckZMin + d*0.05
		railZMax = deckZMax - d*0.12
	}

	consoleX := w * 0.26
	consoleZ := -d * 0.08
	if opts.Style == "utility" {
		consoleX = w * 0.28
		consoleZ = -d * 0.20
	} else if opts.Style == "fishing" {
		consoleX = w * 0.27
		consoleZ = -d * 0.05
	}

	return mpntbLayout{
		w:           w,
		d:           d,
		h:           h,
		halfW:       w * 0.5,
		halfD:       d * 0.5,
		tubeR:       tubeR,
		tubeX:       tubeX,
		deckY:       deckY,
		deckThick:   deckThick,
		deckZMin:    deckZMin,
		deckZMax:    deckZMax,
		railTopY:    railTopY,
		railZMin:    railZMin,
		railZMax:    railZMax,
		canopyTopY:  h,
		consoleX:    consoleX,
		consoleZ:    consoleZ,
		motorMountZ: deckZMin - d*0.015,
	}
}

func (b *mpntbBuilder) buildPontoons(lay mpntbLayout, opts mpntbOptions) {
	tubeR := lay.tubeR
	tubeY := tubeR
	sternZ := -lay.halfD + lay.d*0.04
	noseLen := math.Min(lay.d*0.17, tubeR*3.4)
	cylEndZ := lay.halfD - noseLen

	for _, side := range []float64{-1, 1} {
		cx := side * lay.tubeX

		// Main cylindrical aluminum pontoon log.
		b.addCylinder(mpntbMatAluminum, mpntbV(cx, tubeY, sternZ), mpntbV(cx, tubeY, cylEndZ), tubeR, tubeR, 20, true, false)

		// Stern reinforced flange ring and lifting eye.
		b.addCylinder(mpntbMatAluminum, mpntbV(cx, tubeY, sternZ-0.025), mpntbV(cx, tubeY, sternZ+0.02), tubeR*1.03, tubeR*1.03, 20, true, false)
		b.addBox(mpntbMatTrim, cx, tubeY+tubeR*0.62, sternZ-0.03, tubeR*0.26, tubeR*0.22, 0.05)

		// Circumferential weld seam bands along the log.
		nSeams := 4
		for s := 1; s < nSeams; s++ {
			t := float64(s) / float64(nSeams)
			sz := sternZ + (cylEndZ-sternZ)*t
			b.addCylinder(mpntbMatAluminum, mpntbV(cx, tubeY, sz-0.014), mpntbV(cx, tubeY, sz+0.014), tubeR*1.018, tubeR*1.018, 20, false, false)
		}

		// Multi-section tapered conical nosecone with slight upturned prow.
		nSteps := 4
		prevZ := cylEndZ
		prevY := tubeY
		prevR := tubeR
		for step := 1; step <= nSteps; step++ {
			ft := float64(step) / float64(nSteps)
			nextZ := cylEndZ + noseLen*ft
			nextY := tubeY + tubeR*0.30*ft*ft
			nextR := tubeR * (1.0 - 0.90*math.Pow(ft, 1.15))
			capTip := step == nSteps
			b.addCylinder(mpntbMatAluminum, mpntbV(cx, prevY, prevZ), mpntbV(cx, nextY, nextZ), prevR, nextR, 20, false, capTip)
			prevZ, prevY, prevR = nextZ, nextY, nextR
		}

		// Bow keel splash fin under the nosecone.
		finZ := cylEndZ + noseLen*0.48
		finY := tubeY - tubeR*0.35
		b.addBox(mpntbMatAluminum, cx, finY, finZ, math.Max(0.024, tubeR*0.08), tubeR*0.42, noseLen*0.68)

		// Lifting strake fins along both inner and outer lower flanks of the pontoon.
		strakeLen := (cylEndZ - sternZ) * 0.88
		strakeMidZ := sternZ + (cylEndZ-sternZ)*0.50
		for _, flank := range []float64{-1, 1} {
			sx := cx + flank*(tubeR*0.92)
			sy := tubeY - tubeR*0.36
			ax := mpntbV(flank, 0.25, 0)
			ay := mpntbV(-0.25*flank, 1, 0)
			az := mpntbV(0, 0, 1)
			b.addOrientedBox(mpntbMatAluminum, mpntbV(sx, sy, strakeMidZ), ax, ay, az, tubeR*0.26, tubeR*0.10, strakeLen)
		}

		// Top M-bracket risers connecting the pontoon tube to the subdeck cross-beams.
		riserBaseY := tubeY + tubeR*0.92
		riserTopY := lay.deckY - lay.deckThick - math.Max(0.06, lay.h*0.032)
		riserH := math.Max(0.04, riserTopY-riserBaseY)
		riserMidY := riserBaseY + riserH*0.5
		nRisers := 8
		for r := 0; r < nRisers; r++ {
			ft := float64(r) / float64(nRisers-1)
			rz := lay.deckZMin + 0.14 + (lay.deckZMax-lay.deckZMin-0.28)*ft
			b.addBox(mpntbMatAluminum, cx-tubeR*0.36, riserMidY, rz, 0.035, riserH, 0.10)
			b.addBox(mpntbMatAluminum, cx+tubeR*0.36, riserMidY, rz, 0.035, riserH, 0.10)
			b.addBox(mpntbMatAluminum, cx, riserTopY-0.015, rz, tubeR*0.86, 0.03, 0.11)
		}

		// Utility work barge adds heavy rubber side fender strips on outer pontoons.
		if opts.Style == "utility" {
			b.addBox(mpntbMatTrim, cx+side*(tubeR*1.02), tubeY+tubeR*0.18, strakeMidZ, 0.055, tubeR*0.22, strakeLen*0.92)
		}
	}
}

func (b *mpntbBuilder) buildSubdeckAndDeck(lay mpntbLayout, opts mpntbOptions) {
	subBeamH := math.Max(0.06, lay.h*0.032)
	subBeamY := lay.deckY - lay.deckThick - subBeamH*0.5
	deckLen := lay.deckZMax - lay.deckZMin
	deckMidZ := (lay.deckZMin + lay.deckZMax) * 0.5

	// Transverse aluminum cross-beams spanning between the twin pontoons.
	nBeams := 10
	for i := 0; i < nBeams; i++ {
		ft := float64(i) / float64(nBeams-1)
		bz := lay.deckZMin + 0.08 + (deckLen-0.16)*ft
		b.addBox(mpntbMatAluminum, 0, subBeamY, bz, lay.w*0.97, subBeamH, 0.065)
	}

	// Longitudinal outer skirt channels and dark rub rails.
	for _, side := range []float64{-1, 1} {
		edgeX := side * (lay.halfW - 0.025)
		b.addBox(mpntbMatAluminum, edgeX, lay.deckY-lay.deckThick*0.65, deckMidZ, 0.05, lay.deckThick*1.6, deckLen)
		b.addBox(mpntbMatTrim, side*(lay.halfW+0.008), lay.deckY-lay.deckThick*0.4, deckMidZ, 0.036, lay.deckThick*1.1, deckLen*0.99)
	}
	// Bow and stern rub-rail trim & corner castings.
	b.addBox(mpntbMatAluminum, 0, lay.deckY-lay.deckThick*0.65, lay.deckZMax, lay.w, lay.deckThick*1.6, 0.055)
	b.addBox(mpntbMatTrim, 0, lay.deckY-lay.deckThick*0.4, lay.deckZMax+0.02, lay.w*0.98, lay.deckThick*1.05, 0.036)
	b.addBox(mpntbMatAluminum, 0, lay.deckY-lay.deckThick*0.65, lay.deckZMin, lay.w, lay.deckThick*1.6, 0.055)
	b.addBox(mpntbMatTrim, 0, lay.deckY-lay.deckThick*0.4, lay.deckZMin-0.02, lay.w*0.98, lay.deckThick*1.05, 0.036)

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{lay.deckZMin, lay.deckZMax} {
			b.addBox(mpntbMatAluminum, sx*(lay.halfW-0.04), lay.deckY-lay.deckThick*0.2, sz, 0.14, lay.deckThick*1.75, 0.14)
		}
	}

	// Center transom motor pod suspended between the pontoons at the stern.
	podW := math.Min(lay.tubeX*1.15, lay.w*0.36)
	podL := math.Min(lay.d*0.14, 0.95)
	podH := math.Max(0.24, lay.tubeR*1.15)
	podZ := lay.deckZMin + podL*0.42
	podY := lay.deckY - lay.deckThick - subBeamH - podH*0.45
	b.addBox(mpntbMatAluminum, 0, podY, podZ, podW, podH, podL)
	// Reinforced transom mounting board.
	b.addBox(mpntbMatTrim, 0, podY+podH*0.22, lay.motorMountZ, podW*0.76, podH*0.78, 0.07)

	// Main deck surface slab.
	b.addBox(mpntbMatDeck, 0, lay.deckY-lay.deckThick*0.5, deckMidZ, lay.w-0.06, lay.deckThick, deckLen-0.04)

	// Style-specific deck surface detailing.
	switch opts.Style {
	case "leisure":
		// Planked marine teak seams along deck length.
		nPlanks := 9
		plankSpan := (lay.w - 0.18) / float64(nPlanks)
		for p := 1; p < nPlanks; p++ {
			px := -lay.halfW + 0.09 + float64(p)*plankSpan
			b.addBox(mpntbMatAccent, px, lay.deckY+0.004, deckMidZ, 0.012, 0.008, deckLen-0.14)
		}
	case "utility":
		// Heavy steel longitudinal cargo skids / tie-down tracks on the work deck.
		for _, frac := range []float64{-0.30, -0.10, 0.10, 0.30} {
			b.addBox(mpntbMatAluminum, lay.w*frac, lay.deckY+0.012, deckMidZ+lay.d*0.04, 0.045, 0.024, deckLen*0.72)
		}
	case "fishing":
		// Raised non-slip fore & aft casting deck borders.
		b.addBox(mpntbMatTrim, 0, lay.deckY+0.006, lay.deckZMax-lay.d*0.11, lay.w*0.88, 0.012, 0.03)
		b.addBox(mpntbMatTrim, 0, lay.deckY+0.006, lay.deckZMin+lay.d*0.09, lay.w*0.88, 0.012, 0.03)
	}
}

func (b *mpntbBuilder) buildRailingsAndGates(lay mpntbLayout, opts mpntbOptions) {
	railH := lay.railTopY - lay.deckY
	tubeR := 0.018
	panelBaseY := lay.deckY + 0.04
	panelH := railH - 0.075
	panelMidY := panelBaseY + panelH*0.5
	railX := lay.halfW - 0.045

	addFenceSegment := func(x0, z0, x1, z1 float64, withPanel bool) {
		p0Top := mpntbV(x0, lay.railTopY, z0)
		p1Top := mpntbV(x1, lay.railTopY, z1)
		p0Bot := mpntbV(x0, panelBaseY, z0)
		p1Bot := mpntbV(x1, panelBaseY, z1)
		b.addTube(mpntbMatAluminum, p0Top, p1Top, tubeR, 10)
		b.addTube(mpntbMatAluminum, p0Bot, p1Bot, tubeR*0.85, 10)
		b.addTube(mpntbMatAluminum, mpntbV(x0, lay.deckY, z0), p0Top, tubeR, 10)
		b.addTube(mpntbMatAluminum, mpntbV(x1, lay.deckY, z1), p1Top, tubeR, 10)

		dx, dz := x1-x0, z1-z0
		segLen := math.Hypot(dx, dz)
		if segLen < 0.08 {
			return
		}
		// Mid stanchion for long spans.
		if segLen > 1.25 {
			mx, mz := (x0+x1)*0.5, (z0+z1)*0.5
			b.addTube(mpntbMatAluminum, mpntbV(mx, lay.deckY, mz), mpntbV(mx, lay.railTopY, mz), tubeR*0.9, 10)
		}
		if withPanel {
			dir := mpntbNorm(mpntbV(dx, 0, dz))
			up := mpntbV(0, 1, 0)
			out := mpntbNorm(mpntbCross(up, dir))
			center := mpntbV((x0+x1)*0.5, panelMidY, (z0+z1)*0.5)
			b.addOrientedBox(mpntbMatHullAccent, center, dir, up, out, segLen-0.04, panelH, 0.022)
			// Accent stripe near upper third of exterior fence panel.
			stripeCenter := mpntbV(center.X, panelBaseY+panelH*0.74, center.Z)
			b.addOrientedBox(mpntbMatAluminum, stripeCenter, dir, up, out, segLen-0.05, panelH*0.09, 0.028)
		}
	}

	// Starboard full railing along +X (continuous).
	addFenceSegment(railX, lay.railZMin, railX, lay.railZMax, true)

	// Port railing along -X with a midship side boarding gate.
	sideGateZ0 := lay.railZMin + (lay.railZMax-lay.railZMin)*0.40
	sideGateZ1 := sideGateZ0 + math.Min(0.74, (lay.railZMax-lay.railZMin)*0.16)
	addFenceSegment(-railX, lay.railZMin, -railX, sideGateZ0, true)
	addFenceSegment(-railX, sideGateZ1, -railX, lay.railZMax, true)
	// Hinged side gate leaf (slightly recessed with latch post).
	addFenceSegment(-railX+0.015, sideGateZ0+0.03, -railX+0.015, sideGateZ1-0.03, true)
	b.addBox(mpntbMatTrim, -railX, lay.railTopY-0.04, sideGateZ1-0.015, 0.045, 0.06, 0.045)

	// Bow railing along +Z.
	if opts.Style == "utility" {
		// Utility work barge leaves a wide open bow for the hinged loading ramp, with short corner bulwarks.
		rampHalfW := lay.w * 0.34
		addFenceSegment(-railX, lay.railZMax, -rampHalfW, lay.railZMax, true)
		addFenceSegment(rampHalfW, lay.railZMax, railX, lay.railZMax, true)
	} else {
		bowGateHalfW := math.Min(0.42, lay.w*0.18)
		addFenceSegment(-railX, lay.railZMax, -bowGateHalfW, lay.railZMax, true)
		addFenceSegment(bowGateHalfW, lay.railZMax, railX, lay.railZMax, true)
		// Bow gate leaf with latch handle.
		addFenceSegment(-bowGateHalfW+0.03, lay.railZMax-0.015, bowGateHalfW-0.03, lay.railZMax-0.015, true)
		b.addBox(mpntbMatTrim, bowGateHalfW-0.02, lay.railTopY-0.04, lay.railZMax, 0.045, 0.06, 0.045)
	}

	// Stern railing along -Z with rear boarding gate to swim/motor area.
	sternGateX0 := -lay.w * 0.14
	sternGateX1 := lay.w * 0.16
	addFenceSegment(-railX, lay.railZMin, sternGateX0, lay.railZMin, true)
	addFenceSegment(sternGateX1, lay.railZMin, railX, lay.railZMin, true)
	addFenceSegment(sternGateX0+0.03, lay.railZMin+0.015, sternGateX1-0.03, lay.railZMin+0.015, true)
}

func (b *mpntbBuilder) buildHelmAndCaptainsChair(lay mpntbLayout, opts mpntbOptions) {
	cx := lay.consoleX
	cz := lay.consoleZ
	baseY := lay.deckY
	conW := math.Min(lay.w*0.30, 0.78)
	conD := math.Min(lay.d*0.11, 0.74)
	conH := math.Min(lay.h*0.36, 0.90)

	// Console pedestal body (fiberglass/hull accent) & recessed toe-kick.
	b.addBox(mpntbMatTrim, cx, baseY+0.05, cz, conW*0.92, 0.10, conD*0.90)
	b.addBox(mpntbMatVinyl, cx, baseY+0.10+(conH-0.10)*0.5, cz, conW, conH-0.10, conD)
	// Side accent trim panel on console.
	b.addBox(mpntbMatHullAccent, cx-conW*0.505, baseY+conH*0.52, cz, 0.02, conH*0.64, conD*0.80)

	// Angled dashboard brow & instrument panel facing aft (-Z).
	dashY := baseY + conH
	b.addBox(mpntbMatTrim, cx, dashY+0.03, cz+conD*0.06, conW*1.04, 0.08, conD*0.92)
	b.addOrientedBox(mpntbMatTrim, mpntbV(cx, dashY+0.08, cz-conD*0.12), mpntbV(1, 0, 0), mpntbV(0, 0.85, 0.52), mpntbV(0, -0.52, 0.85), conW*0.94, 0.20, 0.06)

	// Twin circular gauges (tachometer & speedometer) + illuminated dial faces.
	for _, gx := range []float64{-conW * 0.22, conW * 0.04} {
		gPos := mpntbV(cx+gx, dashY+0.09, cz-conD*0.17)
		gDir := mpntbV(0, 0.35, -0.94)
		b.addCylinder(mpntbMatAluminum, gPos, mpntbAdd(gPos, mpntbMul(gDir, 0.025)), 0.058, 0.055, 14, true, true)
		b.addCylinder(mpntbMatLightDeck, mpntbAdd(gPos, mpntbMul(gDir, 0.022)), mpntbAdd(gPos, mpntbMul(gDir, 0.028)), 0.046, 0.046, 14, false, true)
	}
	// Navigation chartplotter / sonar display on starboard side of dash.
	b.addOrientedBox(mpntbMatTrim, mpntbV(cx+conW*0.26, dashY+0.10, cz-conD*0.16), mpntbV(1, 0, 0), mpntbV(0, 0.85, 0.52), mpntbV(0, -0.52, 0.85), conW*0.28, 0.14, 0.03)
	b.addOrientedBox(mpntbMatLightDeck, mpntbV(cx+conW*0.26, dashY+0.10, cz-conD*0.178), mpntbV(1, 0, 0), mpntbV(0, 0.85, 0.52), mpntbV(0, -0.52, 0.85), conW*0.23, 0.10, 0.01)

	// Steering column, hub, 3 spokes, and circular rim.
	wheelBase := mpntbV(cx-conW*0.10, dashY-0.06, cz-conD*0.42)
	wheelAxis := mpntbNorm(mpntbV(0, 0.36, -0.93))
	wheelCenter := mpntbAdd(wheelBase, mpntbMul(wheelAxis, 0.16))
	b.addCylinder(mpntbMatTrim, wheelBase, wheelCenter, 0.042, 0.034, 12, true, true)
	wheelR := math.Min(0.18, conW*0.26)
	b.addTorusRing(mpntbMatTrim, wheelCenter, wheelAxis, wheelR, 0.016, 18, 8)
	b.addCylinder(mpntbMatAluminum, wheelCenter, mpntbAdd(wheelCenter, mpntbMul(wheelAxis, 0.025)), 0.042, 0.038, 12, true, true)
	ux, _, uz := mpntbBasisFromAxis(wheelAxis)
	for s := 0; s < 3; s++ {
		ang := float64(s)*2.0*math.Pi/3.0 + math.Pi*0.5
		spokeDir := mpntbAdd(mpntbMul(ux, math.Cos(ang)), mpntbMul(uz, math.Sin(ang)))
		b.addTube(mpntbMatAluminum, wheelCenter, mpntbAdd(wheelCenter, mpntbMul(spokeDir, wheelR)), 0.010, 8)
	}

	// Side-mount throttle control box and lever.
	thX := cx + conW*0.52
	thY := dashY - 0.10
	thZ := cz - conD*0.12
	b.addBox(mpntbMatTrim, thX, thY, thZ, 0.06, 0.16, 0.18)
	b.addTube(mpntbMatAluminum, mpntbV(thX+0.03, thY, thZ), mpntbV(thX+0.03, thY+0.18, thZ+0.09), 0.011, 8)
	b.addBox(mpntbMatTrim, thX+0.03, thY+0.19, thZ+0.10, 0.07, 0.035, 0.04)

	// Swept tinted acrylic windscreen atop the helm console.
	wsH := math.Min(0.38, lay.h*0.16)
	wsCenter := mpntbV(cx, dashY+0.07+wsH*0.46, cz+conD*0.16)
	b.addOrientedBox(mpntbMatGlass, wsCenter, mpntbV(1, 0, 0), mpntbV(0, 0.84, -0.54), mpntbV(0, 0.54, 0.84), conW*0.92, wsH, 0.018)
	// Side wing panes of windscreen.
	for _, side := range []float64{-1, 1} {
		wingCenter := mpntbV(cx+side*conW*0.48, dashY+0.07+wsH*0.42, cz+conD*0.02)
		b.addOrientedBox(mpntbMatGlass, wingCenter, mpntbV(0, 0, 1), mpntbV(0, 0.90, -0.44), mpntbV(side, 0, 0), conD*0.36, wsH*0.86, 0.016)
	}
	// Windscreen top trim bar.
	b.addBox(mpntbMatTrim, cx, dashY+0.07+wsH*0.86, cz+conD*0.05, conW*0.96, 0.022, 0.024)

	// Captain's swivel chair behind the helm.
	chairZ := cz - conD*0.5 - 0.44
	b.addSwivelSeat(mpntbV(cx-conW*0.05, baseY, chairZ), 0.54, 0.50, 0.44, 0.52, 0, true)

	// Extra grab rail around helm for utility workboats.
	if opts.Style == "utility" {
		b.addTube(mpntbMatAluminum, mpntbV(cx-conW*0.52, dashY, cz+conD*0.35), mpntbV(cx-conW*0.52, dashY+wsH+0.06, cz+conD*0.15), 0.014, 8)
		b.addTube(mpntbMatAluminum, mpntbV(cx+conW*0.52, dashY, cz+conD*0.35), mpntbV(cx+conW*0.52, dashY+wsH+0.06, cz+conD*0.15), 0.014, 8)
		b.addTube(mpntbMatAluminum, mpntbV(cx-conW*0.52, dashY+wsH+0.06, cz+conD*0.15), mpntbV(cx+conW*0.52, dashY+wsH+0.06, cz+conD*0.15), 0.014, 8)
	}
}

func (b *mpntbBuilder) addSwivelSeat(basePos mpntbVec3, seatW, seatD, pedH, backH, yaw float64, withArms bool) {
	// Circular floor flange + aluminum pedestal post + swivel spider.
	b.addCylinder(mpntbMatAluminum, basePos, mpntbAdd(basePos, mpntbV(0, 0.025, 0)), 0.12, 0.10, 14, true, true)
	b.addCylinder(mpntbMatAluminum, mpntbAdd(basePos, mpntbV(0, 0.025, 0)), mpntbAdd(basePos, mpntbV(0, pedH, 0)), 0.042, 0.042, 12, false, true)
	b.addBox(mpntbMatTrim, basePos.X, basePos.Y+pedH+0.02, basePos.Z, 0.22, 0.04, 0.22)

	c, s := math.Cos(yaw), math.Sin(yaw)
	ax := mpntbV(c, 0, -s)
	ay := mpntbV(0, 1, 0)
	az := mpntbV(s, 0, c)
	local := func(lx, ly, lz float64) mpntbVec3 {
		return mpntbAdd(basePos, mpntbAdd(mpntbMul(ax, lx), mpntbAdd(mpntbMul(ay, ly), mpntbMul(az, lz))))
	}

	seatRelY := pedH + 0.09
	// Seat cushion & underside shell.
	b.addOrientedBox(mpntbMatTrim, local(0, pedH+0.045, 0), ax, ay, az, seatW*0.92, 0.035, seatD*0.92)
	b.addOrientedBox(mpntbMatVinyl, local(0, pedH+0.10, 0), ax, ay, az, seatW, 0.095, seatD)

	// Reclined backrest with slight side bolsters.
	backTiltY := mpntbNorm(mpntbAdd(mpntbMul(ay, 0.94), mpntbMul(az, -0.34)))
	backTiltZ := mpntbNorm(mpntbCross(ax, backTiltY))
	b.addOrientedBox(mpntbMatVinyl, local(0, pedH+0.12+backH*0.5, -seatD*0.44), ax, backTiltY, backTiltZ, seatW*0.96, backH, 0.09)
	b.addOrientedBox(mpntbMatHullAccent, local(0, pedH+0.12+backH*0.5, -seatD*0.50), ax, backTiltY, backTiltZ, seatW*0.86, backH*0.82, 0.025)

	if withArms {
		for _, side := range []float64{-1, 1} {
			b.addOrientedBox(mpntbMatTrim, local(side*(seatW*0.52), seatRelY+0.10, -seatD*0.05), ax, ay, az, 0.05, 0.045, seatD*0.72)
			b.addOrientedBox(mpntbMatVinyl, local(side*(seatW*0.52), seatRelY+0.13, -seatD*0.05), ax, ay, az, 0.06, 0.035, seatD*0.66)
		}
	}
}

func (b *mpntbBuilder) buildOutboardMotor(lay mpntbLayout) {
	mz := lay.motorMountZ
	mountY := lay.deckY - lay.deckThick - 0.10

	// Transom mounting clamp bracket and twin hydraulic trim cylinders.
	b.addBox(mpntbMatAluminum, 0, mountY, mz-0.06, 0.28, 0.24, 0.14)
	for _, side := range []float64{-1, 1} {
		b.addCylinder(mpntbMatAluminum, mpntbV(side*0.09, mountY-0.12, mz-0.05), mpntbV(side*0.09, mountY-0.02, mz-0.22), 0.022, 0.022, 10, true, true)
	}

	// Sculpted aerodynamic upper cowling.
	cowlZ := mz - 0.30
	cowlBaseY := mountY + 0.08
	cowlH := math.Min(0.50, lay.h*0.21)
	b.addBox(mpntbMatTrim, 0, cowlBaseY+cowlH*0.34, cowlZ, 0.36, cowlH*0.68, 0.56)
	b.addBox(mpntbMatTrim, 0, cowlBaseY+cowlH*0.78, cowlZ+0.03, 0.31, cowlH*0.32, 0.46)
	// Accent stripe around cowling.
	b.addBox(mpntbMatHullAccent, 0, cowlBaseY+cowlH*0.48, cowlZ, 0.372, cowlH*0.14, 0.52)
	b.addBox(mpntbMatAluminum, 0, cowlBaseY+cowlH*0.68, cowlZ-0.25, 0.22, 0.06, 0.03)

	// Midsection drive shaft housing descending from cowling to gearcase.
	gearY := math.Max(0.24, lay.tubeR*0.65)
	legTopY := cowlBaseY
	legH := math.Max(0.25, legTopY-gearY)
	b.addBox(mpntbMatTrim, 0, gearY+legH*0.5, cowlZ+0.02, 0.14, legH, 0.24)

	// Anti-ventilation cavitation plate above propeller.
	cavY := gearY + 0.12
	b.addBox(mpntbMatTrim, 0, cavY, cowlZ-0.04, 0.28, 0.022, 0.38)

	// Lower unit gearcase torpedo bullet.
	propZ := cowlZ - 0.19
	b.addCylinder(mpntbMatTrim, mpntbV(0, gearY, cowlZ+0.14), mpntbV(0, gearY, propZ), 0.062, 0.056, 14, true, true)
	b.addCylinder(mpntbMatTrim, mpntbV(0, gearY, cowlZ+0.14), mpntbV(0, gearY, cowlZ+0.25), 0.062, 0.008, 14, false, true)

	// Swept lower skeg fin (kept strictly above y = 0.04 so pontoons define ground plane y = 0).
	skegBottomY := math.Max(0.05, gearY-0.19)
	skegH := math.Max(0.06, gearY-0.04-skegBottomY)
	b.addBox(mpntbMatTrim, 0, skegBottomY+skegH*0.5, cowlZ-0.01, 0.024, skegH, 0.18)

	// 3-blade aluminum propeller.
	hubZ0 := propZ
	hubZ1 := propZ - 0.09
	b.addCylinder(mpntbMatAluminum, mpntbV(0, gearY, hubZ0), mpntbV(0, gearY, hubZ1), 0.048, 0.032, 14, true, true)
	bladeR := math.Min(0.16, gearY-0.04)
	if bladeR < 0.08 {
		bladeR = 0.08
	}
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mpntbV(ca, sa, 0)
		tanDir := mpntbV(-sa, ca, 0)
		// Pitched blade normal (35 deg pitch).
		pitchW := mpntbNorm(mpntbAdd(mpntbMul(tanDir, 0.82), mpntbV(0, 0, 0.57)))
		pitchN := mpntbNorm(mpntbCross(radDir, pitchW))
		bCenter := mpntbAdd(mpntbV(0, gearY, hubZ0-0.045), mpntbMul(radDir, bladeR*0.58))
		b.addOrientedBox(mpntbMatAluminum, bCenter, radDir, pitchW, pitchN, bladeR*0.88, 0.075, 0.012)
	}
}

func (b *mpntbBuilder) buildBiminiCanopy(lay mpntbLayout) {
	canopyZ0 := lay.railZMin + (lay.railZMax-lay.railZMin)*0.08
	canopyZ1 := lay.railZMin + (lay.railZMax-lay.railZMin)*0.66
	canopyMidZ := (canopyZ0 + canopyZ1) * 0.5
	canopyLen := canopyZ1 - canopyZ0
	topY := lay.canopyTopY
	eaveY := topY - math.Min(0.14, lay.h*0.06)
	railX := lay.halfW - 0.045
	frameR := 0.015

	// 4 pairs of tubular aluminum bimini support bows & diagonal tension struts.
	pivotZ := canopyZ0 + canopyLen*0.36
	for _, side := range []float64{-1, 1} {
		rx := side * railX
		// Main center bow rising from rail pivot to canopy mid-bow.
		b.addTube(mpntbMatAluminum, mpntbV(rx, lay.railTopY, pivotZ), mpntbV(rx, eaveY, canopyMidZ), frameR, 10)
		// Forward bow angled forward from pivot.
		b.addTube(mpntbMatAluminum, mpntbV(rx, lay.railTopY+0.12, pivotZ+0.05), mpntbV(rx, eaveY, canopyZ1-0.05), frameR, 10)
		// Rear bow angled aft from pivot.
		b.addTube(mpntbMatAluminum, mpntbV(rx, lay.railTopY+0.12, pivotZ-0.05), mpntbV(rx, eaveY, canopyZ0+0.05), frameR, 10)
		// Rigid aft support strut from stern rail up to rear bow.
		b.addTube(mpntbMatAluminum, mpntbV(rx, lay.railTopY, lay.railZMin+0.06), mpntbV(rx, eaveY-0.02, canopyZ0+0.08), frameR*0.92, 10)
		// Mounting bracket on rail.
		b.addBox(mpntbMatTrim, rx, lay.railTopY+0.01, pivotZ, 0.045, 0.045, 0.08)
	}

	// Transverse aluminum canopy ribs & crowned fabric roof panels.
	nAcross := 6
	for _, rz := range []float64{canopyZ0 + 0.05, canopyMidZ, canopyZ1 - 0.05} {
		for s := 0; s < nAcross; s++ {
			t0 := -1.0 + 2.0*float64(s)/float64(nAcross)
			t1 := -1.0 + 2.0*float64(s+1)/float64(nAcross)
			y0 := eaveY + (topY-eaveY)*(1.0-t0*t0)
			y1 := eaveY + (topY-eaveY)*(1.0-t1*t1)
			b.addTube(mpntbMatAluminum, mpntbV(t0*railX, y0-0.018, rz), mpntbV(t1*railX, y1-0.018, rz), frameR*0.85, 8)
		}
	}

	// Crowned taut canvas roof (segmented arch across X with thickness).
	thick := 0.022
	for s := 0; s < nAcross; s++ {
		t0 := -1.0 + 2.0*float64(s)/float64(nAcross)
		t1 := -1.0 + 2.0*float64(s+1)/float64(nAcross)
		x0, x1 := t0*(railX+0.03), t1*(railX+0.03)
		y0 := eaveY + (topY-eaveY)*(1.0-t0*t0)
		y1 := eaveY + (topY-eaveY)*(1.0-t1*t1)
		mid := mpntbV((x0+x1)*0.5, (y0+y1)*0.5, canopyMidZ)
		ax := mpntbNorm(mpntbV(x1-x0, y1-y0, 0))
		az := mpntbV(0, 0, 1)
		ay := mpntbNorm(mpntbCross(az, ax))
		segW := math.Hypot(x1-x0, y1-y0) + 0.01
		b.addOrientedBox(mpntbMatCanopy, mid, ax, ay, az, segW, thick, canopyLen)
	}

	// Side canvas valances & trailing rolled boot bar.
	for _, side := range []float64{-1, 1} {
		b.addBox(mpntbMatCanopy, side*(railX+0.03), eaveY-0.055, canopyMidZ, 0.018, 0.11, canopyLen)
	}
	b.addCylinder(mpntbMatCanopy, mpntbV(-railX, eaveY+0.02, canopyZ0-0.02), mpntbV(railX, eaveY+0.02, canopyZ0-0.02), 0.045, 0.045, 10, true, true)
}

func (b *mpntbBuilder) buildNavAndDeckLights(lay mpntbLayout, opts mpntbOptions) {
	// Port (red, -X) and starboard (green, +X) bow navigation light pods + docking spotlights.
	for _, side := range []float64{-1, 1} {
		hx := side * (lay.halfW - 0.13)
		hy := lay.deckY + 0.045
		hz := lay.deckZMax - 0.07
		b.addBox(mpntbMatTrim, hx, hy, hz, 0.14, 0.07, 0.20)
		navMat := mpntbMatLightStbd
		if side < 0 {
			navMat = mpntbMatLightPort
		}
		// Side-facing colored nav lens.
		b.addBox(navMat, hx+side*0.072, hy+0.004, hz+0.02, 0.018, 0.036, 0.09)
		// Forward-facing white docking lamp.
		b.addBox(mpntbMatLightDeck, hx, hy+0.004, hz+0.102, 0.08, 0.036, 0.016)
	}

	// All-round white stern anchor light (mounted atop bimini rear bow or dedicated stern pole).
	poleX := lay.halfW - 0.08
	poleZ := lay.railZMin + 0.08
	var bulbY float64
	if opts.Canopy {
		canopyZ0 := lay.railZMin + (lay.railZMax-lay.railZMin)*0.08
		poleX = 0
		poleZ = canopyZ0 + 0.05
		bulbY = lay.canopyTopY + 0.12
		b.addCylinder(mpntbMatAluminum, mpntbV(poleX, lay.canopyTopY-0.02, poleZ), mpntbV(poleX, bulbY-0.03, poleZ), 0.012, 0.012, 8, true, true)
	} else {
		bulbY = math.Min(lay.h, lay.railTopY+0.62)
		b.addCylinder(mpntbMatAluminum, mpntbV(poleX, lay.railTopY, poleZ), mpntbV(poleX, bulbY-0.03, poleZ), 0.014, 0.012, 8, true, true)
	}
	b.addCylinder(mpntbMatTrim, mpntbV(poleX, bulbY-0.04, poleZ), mpntbV(poleX, bulbY-0.01, poleZ), 0.026, 0.026, 12, true, true)
	b.addCylinder(mpntbMatLightDeck, mpntbV(poleX, bulbY-0.01, poleZ), mpntbV(poleX, bulbY+0.055, poleZ), 0.024, 0.024, 12, false, true)
	b.addCylinder(mpntbMatTrim, mpntbV(poleX, bulbY+0.055, poleZ), mpntbV(poleX, bulbY+0.072, poleZ), 0.028, 0.022, 12, false, true)

	// Under-rail deck courtesy LED accent strips along port & starboard interior.
	for _, side := range []float64{-1, 1} {
		for _, frac := range []float64{0.25, 0.72} {
			lz := lay.railZMin + (lay.railZMax-lay.railZMin)*frac
			b.addBox(mpntbMatLightDeck, side*(lay.halfW-0.09), lay.deckY+0.07, lz, 0.016, 0.024, 0.24)
		}
	}
}

func (b *mpntbBuilder) addCleat(x, y, z float64, alongZ bool) {
	b.addBox(mpntbMatAluminum, x, y+0.012, z, 0.05, 0.024, 0.05)
	if alongZ {
		b.addBox(mpntbMatAluminum, x, y+0.038, z, 0.028, 0.022, 0.16)
	} else {
		b.addBox(mpntbMatAluminum, x, y+0.038, z, 0.16, 0.022, 0.028)
	}
}

func (b *mpntbBuilder) buildLeisureDetails(lay mpntbLayout) {
	railInnerX := lay.halfW - 0.10
	seatH := 0.40
	seatD := math.Min(0.62, lay.w*0.24)
	backH := 0.36

	// Twin wraparound plush vinyl bow lounge benches (port and starboard).
	bowZ1 := lay.railZMax - 0.08
	bowZ0 := lay.consoleZ + 0.56
	if bowZ1-bowZ0 < 0.70 {
		bowZ0 = bowZ1 - 0.70
	}
	bowLen := bowZ1 - bowZ0
	bowMidZ := (bowZ0 + bowZ1) * 0.5

	for _, side := range []float64{-1, 1} {
		bx := side * (railInnerX - seatD*0.5)
		// Molded under-seat storage base.
		b.addBox(mpntbMatVinyl, bx, lay.deckY+seatH*0.42, bowMidZ, seatD*0.92, seatH*0.84, bowLen*0.96)
		// Plush seat cushion.
		b.addBox(mpntbMatVinyl, bx-side*0.02, lay.deckY+seatH+0.05, bowMidZ, seatD*1.02, 0.11, bowLen)
		// Outer backrest cushion & accent bolster stripe.
		b.addBox(mpntbMatVinyl, side*(railInnerX-0.08), lay.deckY+seatH+0.08+backH*0.5, bowMidZ, 0.14, backH, bowLen)
		b.addBox(mpntbMatHullAccent, side*(railInnerX-0.155), lay.deckY+seatH+0.12+backH*0.45, bowMidZ, 0.02, backH*0.22, bowLen*0.94)
		// Forward-facing angled chaise backrest at the bow end of each bench.
		b.addOrientedBox(mpntbMatVinyl, mpntbV(bx, lay.deckY+seatH+0.18, bowZ1-0.12), mpntbV(1, 0, 0), mpntbV(0, 0.88, -0.47), mpntbV(0, 0.47, 0.88), seatD*0.92, backH*0.95, 0.12)
	}

	// Aft port L-shaped lounge bench.
	aftZ0 := lay.railZMin + 0.08
	aftZ1 := lay.consoleZ + 0.12
	if aftZ1-aftZ0 < 0.80 {
		aftZ1 = aftZ0 + 0.80
	}
	aftLen := aftZ1 - aftZ0
	aftMidZ := (aftZ0 + aftZ1) * 0.5
	portBenchX := -(railInnerX - seatD*0.5)
	b.addBox(mpntbMatVinyl, portBenchX, lay.deckY+seatH*0.42, aftMidZ, seatD*0.92, seatH*0.84, aftLen)
	b.addBox(mpntbMatVinyl, portBenchX+0.02, lay.deckY+seatH+0.05, aftMidZ, seatD*1.02, 0.11, aftLen)
	b.addBox(mpntbMatVinyl, -(railInnerX - 0.08), lay.deckY+seatH+0.08+backH*0.5, aftMidZ, 0.14, backH, aftLen)
	// Return leg along stern rail on port side.
	retW := math.Min(0.76, lay.w*0.30)
	retX := -railInnerX + seatD + retW*0.5 - 0.04
	b.addBox(mpntbMatVinyl, retX, lay.deckY+seatH*0.42, aftZ0+seatD*0.46, retW, seatH*0.84, seatD*0.92)
	b.addBox(mpntbMatVinyl, retX, lay.deckY+seatH+0.05, aftZ0+seatD*0.48, retW, 0.11, seatD)
	b.addBox(mpntbMatVinyl, retX, lay.deckY+seatH+0.08+backH*0.5, aftZ0+0.08, retW, backH, 0.14)

	// Removable varnished teak cocktail table with cupholder recesses.
	tblX := -lay.w * 0.08
	tblZ := aftMidZ + 0.12
	tblH := 0.68
	b.addCylinder(mpntbMatAluminum, mpntbV(tblX, lay.deckY, tblZ), mpntbV(tblX, lay.deckY+0.025, tblZ), 0.10, 0.08, 12, true, true)
	b.addCylinder(mpntbMatAluminum, mpntbV(tblX, lay.deckY+0.025, tblZ), mpntbV(tblX, lay.deckY+tblH, tblZ), 0.032, 0.032, 12, false, true)
	tblW := math.Min(0.56, lay.w*0.22)
	tblD := math.Min(0.84, lay.d*0.13)
	b.addBox(mpntbMatAccent, tblX, lay.deckY+tblH+0.02, tblZ, tblW, 0.04, tblD)
	b.addBox(mpntbMatTrim, tblX, lay.deckY+tblH+0.015, tblZ, tblW+0.015, 0.028, tblD+0.015)
	for _, cxOff := range []float64{-tblW * 0.30, tblW * 0.30} {
		for _, czOff := range []float64{-tblD * 0.32, tblD * 0.32} {
			b.addCylinder(mpntbMatAluminum, mpntbV(tblX+cxOff, lay.deckY+tblH+0.038, tblZ+czOff), mpntbV(tblX+cxOff, lay.deckY+tblH+0.046, tblZ+czOff), 0.044, 0.044, 10, false, true)
		}
	}

	// Deterministic throw pillows on the bow lounge.
	pillowJitter := (b.rng.Float64() - 0.5) * 0.18
	for _, side := range []float64{-1, 1} {
		px := side * (railInnerX - 0.24)
		pz := bowMidZ + side*pillowJitter
		b.addOrientedBox(mpntbMatHullAccent, mpntbV(px, lay.deckY+seatH+0.20, pz), mpntbV(0, 0, 1), mpntbV(-side*0.30, 0.95, 0), mpntbV(side*0.95, 0.30, 0), 0.30, 0.26, 0.09)
	}

	// Rear folding aluminum swim ladder on starboard stern platform.
	ladX := lay.w * 0.28
	ladZ := lay.deckZMin - 0.04
	ladW := 0.36
	ladBottomY := math.Max(0.16, lay.tubeR*0.48)
	ladTopY := lay.deckY + 0.42
	for _, sx := range []float64{-ladW * 0.5, ladW * 0.5} {
		// Vertical ladder rails descending toward water.
		b.addTube(mpntbMatAluminum, mpntbV(ladX+sx, ladBottomY, ladZ-0.06), mpntbV(ladX+sx, lay.deckY+0.02, ladZ-0.02), 0.014, 8)
		// Curved boarding grab handles rising above stern deck.
		b.addTube(mpntbMatAluminum, mpntbV(ladX+sx, lay.deckY, ladZ+0.02), mpntbV(ladX+sx, ladTopY, ladZ+0.02), 0.015, 8)
		b.addTube(mpntbMatAluminum, mpntbV(ladX+sx, ladTopY, ladZ+0.02), mpntbV(ladX+sx, ladTopY, ladZ+0.26), 0.015, 8)
		b.addTube(mpntbMatAluminum, mpntbV(ladX+sx, ladTopY, ladZ+0.26), mpntbV(ladX+sx, lay.deckY, ladZ+0.26), 0.015, 8)
	}
	for r := 0; r < 4; r++ {
		ry := ladBottomY + 0.08 + float64(r)*(lay.deckY-ladBottomY-0.14)/3.0
		b.addBox(mpntbMatTrim, ladX, ry, ladZ-0.04, ladW, 0.025, 0.06)
	}

	// Four corner mooring cleats.
	for _, sx := range []float64{-1, 1} {
		b.addCleat(sx*(lay.halfW-0.12), lay.deckY, lay.deckZMax-0.18, true)
		b.addCleat(sx*(lay.halfW-0.12), lay.deckY, lay.deckZMin+0.14, true)
	}
}

func (b *mpntbBuilder) buildUtilityDetails(lay mpntbLayout) {
	// Hinged bow loading ramp at the front deck edge.
	rampW := lay.w * 0.66
	rampLen := math.Min(1.15, lay.d*0.18)
	hingeZ := lay.deckZMax
	hingeY := lay.deckY
	// Ramp angled upward at ~58 deg (stowed travel angle) with heavy steel tread slats & side gussets.
	rampAng := 0.96
	ca, sa := math.Cos(rampAng), math.Sin(rampAng)
	rampDir := mpntbV(0, sa, ca)
	rampNorm := mpntbV(0, ca, -sa)
	rampCenter := mpntbAdd(mpntbV(0, hingeY, hingeZ), mpntbMul(rampDir, rampLen*0.5))
	b.addOrientedBox(mpntbMatDeck, rampCenter, mpntbV(1, 0, 0), rampDir, rampNorm, rampW, rampLen, 0.055)
	// Side steel flange rails on the ramp.
	for _, side := range []float64{-1, 1} {
		railPos := mpntbAdd(rampCenter, mpntbV(side*(rampW*0.5-0.025), 0, 0))
		b.addOrientedBox(mpntbMatHullAccent, railPos, mpntbV(1, 0, 0), rampDir, rampNorm, 0.05, rampLen+0.02, 0.11)
	}
	// Raised cross-tread cleats on the ramp.
	for s := 1; s <= 5; s++ {
		t := float64(s) / 6.0
		barPos := mpntbAdd(mpntbV(0, hingeY, hingeZ), mpntbAdd(mpntbMul(rampDir, rampLen*t), mpntbMul(rampNorm, 0.036)))
		b.addOrientedBox(mpntbMatAluminum, barPos, mpntbV(1, 0, 0), rampDir, rampNorm, rampW*0.92, 0.035, 0.022)
	}
	// Hinge barrel and twin bow winch stanchions + lift cables.
	b.addCylinder(mpntbMatAluminum, mpntbV(-rampW*0.48, hingeY+0.02, hingeZ), mpntbV(rampW*0.48, hingeY+0.02, hingeZ), 0.028, 0.028, 10, true, true)
	rampTip := mpntbAdd(mpntbV(0, hingeY, hingeZ), mpntbMul(rampDir, rampLen*0.86))
	for _, side := range []float64{-1, 1} {
		px := side * (rampW*0.5 + 0.08)
		postTop := mpntbV(px, lay.railTopY+0.26, lay.railZMax-0.12)
		b.addBox(mpntbMatHullAccent, px, lay.deckY+(postTop.Y-lay.deckY)*0.5, postTop.Z, 0.075, postTop.Y-lay.deckY, 0.075)
		b.addTube(mpntbMatTrim, postTop, mpntbV(side*(rampW*0.48), rampTip.Y, rampTip.Z), 0.009, 6)
	}

	// Deterministic cargo crates and utility drum secured on the forward & mid work deck.
	crateJitterX := (b.rng.Float64() - 0.5) * 0.14
	crateJitterZ := (b.rng.Float64() - 0.5) * 0.24

	addCargoCrate := func(cx, cz, sx, sy, sz float64) {
		cy := lay.deckY + sy*0.5 + 0.024
		b.addBox(mpntbMatAccent, cx, cy, cz, sx, sy, sz)
		// Corner & top/bottom wood bracing battens.
		for _, dy := range []float64{-sy*0.5 + 0.04, sy*0.5 - 0.04} {
			b.addBox(mpntbMatTrim, cx, cy+dy, cz, sx+0.025, 0.055, sz+0.025)
		}
		for _, dx := range []float64{-sx*0.5 + 0.04, sx*0.5 - 0.04} {
			for _, dz := range []float64{-sz*0.5 + 0.04, sz*0.5 - 0.04} {
				b.addBox(mpntbMatTrim, cx+dx, cy, cz+dz, 0.06, sy+0.01, 0.06)
			}
		}
	}

	addCargoCrate(-lay.w*0.20+crateJitterX, lay.d*0.14+crateJitterZ, 0.72, 0.58, 0.78)
	addCargoCrate(lay.w*0.18-crateJitterX*0.5, lay.d*0.18-crateJitterZ*0.5, 0.58, 0.44, 0.62)
	addCargoCrate(-lay.w*0.22, -lay.d*0.08, 0.60, 0.46, 0.66)

	// Cylindrical steel utility/fuel drum strapped on port-aft deck.
	drumX := -lay.w * 0.24
	drumZ := -lay.d * 0.24
	drumH := 0.78
	drumR := 0.23
	b.addCylinder(mpntbMatHullAccent, mpntbV(drumX, lay.deckY+0.02, drumZ), mpntbV(drumX, lay.deckY+0.02+drumH, drumZ), drumR, drumR, 16, true, true)
	for _, frac := range []float64{0.30, 0.70} {
		ry := lay.deckY + 0.02 + drumH*frac
		b.addCylinder(mpntbMatTrim, mpntbV(drumX, ry-0.018, drumZ), mpntbV(drumX, ry+0.018, drumZ), drumR*1.04, drumR*1.04, 16, false, false)
	}

	// Six heavy-duty horned safety cleats along port & starboard gunwales.
	for _, sx := range []float64{-1, 1} {
		for _, frac := range []float64{0.10, 0.50, 0.88} {
			cz := lay.deckZMin + (lay.deckZMax-lay.deckZMin)*frac
			b.addCleat(sx*(lay.halfW-0.11), lay.deckY, cz, true)
		}
	}
}

func (b *mpntbBuilder) buildFishingDetails(lay mpntbLayout) {
	// Twin swivel casting chairs on bow foredeck (port & starboard corners).
	bowChairZ := lay.railZMax - 0.56
	bowChairX := lay.w * 0.28
	b.addSwivelSeat(mpntbV(-bowChairX, lay.deckY, bowChairZ), 0.46, 0.44, 0.48, 0.36, -0.35, false)
	b.addSwivelSeat(mpntbV(bowChairX, lay.deckY, bowChairZ), 0.46, 0.44, 0.48, 0.36, 0.35, false)

	// Stern port swivel casting chair.
	sternChairZ := lay.railZMin + 0.52
	b.addSwivelSeat(mpntbV(-lay.w*0.26, lay.deckY, sternChairZ), 0.46, 0.44, 0.48, 0.36, math.Pi*0.85, false)

	// Aerated livewell box along port midship with hinged lid, latch, and aeration hose fitting.
	lwW := math.Min(0.54, lay.w*0.21)
	lwH := 0.52
	lwD := math.Min(1.05, lay.d*0.16)
	lwX := -lay.halfW + 0.14 + lwW*0.5
	lwZ := lay.consoleZ + 0.20
	b.addBox(mpntbMatVinyl, lwX, lay.deckY+lwH*0.5, lwZ, lwW, lwH, lwD)
	b.addBox(mpntbMatHullAccent, lwX, lay.deckY+lwH+0.025, lwZ, lwW+0.03, 0.05, lwD+0.03)
	// Livewell lid latch & stainless grab handle.
	b.addBox(mpntbMatTrim, lwX+lwW*0.51, lay.deckY+lwH-0.02, lwZ, 0.03, 0.08, 0.08)
	b.addTube(mpntbMatAluminum, mpntbV(lwX, lay.deckY+lwH+0.06, lwZ-0.14), mpntbV(lwX, lay.deckY+lwH+0.06, lwZ+0.14), 0.011, 8)
	// Companion tackle box beside livewell.
	b.addBox(mpntbMatAccent, lwX, lay.deckY+0.16, lwZ-lwD*0.5-0.28, 0.38, 0.30, 0.42)
	b.addBox(mpntbMatTrim, lwX, lay.deckY+0.32, lwZ-lwD*0.5-0.28, 0.40, 0.035, 0.44)

	// Vertical rod rack with 5 tapered fishing rods and reels mounted on console side & port aft rail.
	rackX := lay.consoleX - lay.w*0.19
	rackZ := lay.consoleZ + 0.16
	b.addBox(mpntbMatTrim, rackX, lay.deckY+0.36, rackZ, 0.08, 0.46, 0.52)
	rodJitter := (b.rng.Float64() - 0.5) * 0.06
	for i := 0; i < 5; i++ {
		rz := rackZ - 0.20 + float64(i)*0.10
		// Rod holder tube.
		b.addCylinder(mpntbMatAluminum, mpntbV(rackX, lay.deckY+0.20, rz), mpntbV(rackX, lay.deckY+0.52, rz), 0.024, 0.024, 10, true, true)
		// Tapered fishing rod blank angling slightly upward & outward.
		rodLen := 1.45 + float64(i%2)*0.18 + rodJitter
		p0 := mpntbV(rackX, lay.deckY+0.36, rz)
		p1 := mpntbV(rackX-0.08, lay.deckY+0.36+rodLen, rz-0.10)
		b.addCylinder(mpntbMatAccent, p0, p1, 0.011, 0.003, 8, false, true)
		// Spinning reel housing near handle.
		b.addBox(mpntbMatTrim, rackX-0.03, lay.deckY+0.58, rz-0.01, 0.055, 0.065, 0.045)
	}

	// Bow electric trolling motor mount & stowed shaft at the front apron.
	tmX := -lay.w * 0.22
	tmZ := lay.deckZMax - 0.12
	b.addBox(mpntbMatTrim, tmX, lay.deckY+0.05, tmZ, 0.20, 0.08, 0.36)
	b.addCylinder(mpntbMatAluminum, mpntbV(tmX, lay.deckY+0.12, tmZ-0.14), mpntbV(tmX+0.14, lay.deckY+0.14, tmZ+0.36), 0.016, 0.016, 10, true, true)
	b.addCylinder(mpntbMatTrim, mpntbV(tmX+0.14, lay.deckY+0.14, tmZ+0.36), mpntbV(tmX+0.16, lay.deckY+0.14, tmZ+0.50), 0.055, 0.045, 12, true, true)

	// Four corner mooring cleats.
	for _, sx := range []float64{-1, 1} {
		b.addCleat(sx*(lay.halfW-0.12), lay.deckY, lay.deckZMax-0.16, true)
		b.addCleat(sx*(lay.halfW-0.12), lay.deckY, lay.deckZMin+0.14, true)
	}
}

func mpntbBuild(opts mpntbOptions) (*scenemodel.Built, mpntbReport, error) {
	b := mpntbNewBuilder(opts.Seed)
	lay := mpntbComputeLayout(opts)

	b.buildPontoons(lay, opts)
	b.buildSubdeckAndDeck(lay, opts)
	b.buildRailingsAndGates(lay, opts)
	b.buildHelmAndCaptainsChair(lay, opts)
	b.buildOutboardMotor(lay)
	if opts.Canopy {
		b.buildBiminiCanopy(lay)
	}
	b.buildNavAndDeckLights(lay, opts)

	switch opts.Style {
	case "leisure":
		b.buildLeisureDetails(lay)
	case "utility":
		b.buildUtilityDetails(lay)
	case "fishing":
		b.buildFishingDetails(lay)
	default:
		return nil, mpntbReport{}, fmt.Errorf("gen mesh pontoonboat: unknown style %q", opts.Style)
	}

	// Ground mesh cleanly at y = 0 and compute bounds.
	minY := math.Inf(1)
	for i := range b.sub {
		for _, p := range b.sub[i].positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mpntbReport{}, fmt.Errorf("gen mesh pontoonboat: generated empty geometry")
	}
	shiftY := float32(-minY)
	if math.Abs(minY) > 1e-7 {
		for i := range b.sub {
			for j := range b.sub[i].positions {
				b.sub[i].positions[j].Y += shiftY
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	matSpecs := mpntbMaterials(opts)

	var parts []scenemodel.Part
	var matNames []string
	totalVerts := 0
	totalTris := 0
	hasEmissive := false

	for id := mpntbMatID(0); id < mpntbMatCount; id++ {
		sm := &b.sub[id]
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, p := range sm.positions {
			coords := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			for axis := range 3 {
				if coords[axis] < bMin[axis] {
					bMin[axis] = coords[axis]
				}
				if coords[axis] > bMax[axis] {
					bMax[axis] = coords[axis]
				}
			}
		}
		spec := matSpecs[id]
		if spec.emissive.X > 0 || spec.emissive.Y > 0 || spec.emissive.Z > 0 {
			hasEmissive = true
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sm.positions,
			Normals:   sm.normals,
			UVs:       sm.uvs,
			Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
		})
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:      spec.name,
				BaseColor: spec.color,
				Roughness: float32(spec.roughness),
				Metallic:  float32(spec.metallic),
				Emissive:  spec.emissive,
			},
		})
		matNames = append(matNames, spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mpntbCleanZero(bMin[axis])
		bMax[axis] = mpntbCleanZero(bMax[axis])
	}

	nodeName := "pontoonboat_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mpntbReport{}, err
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

	rep := mpntbReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Canopy:      opts.Canopy,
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

func mpntbWriteGLB(outPath string, opts mpntbOptions) (mpntbReport, error) {
	built, rep, err := mpntbBuild(opts)
	if err != nil {
		return mpntbReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpntbReport{}, fmt.Errorf("gen mesh pontoonboat: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpntbReport{}, err
	}
	if err := mpntbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpntbReport{}, err
	}
	rep.Output = outPath
	return rep, nil
}

func mpntbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpontoonboat-*.tmp")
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

func mpntbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}
