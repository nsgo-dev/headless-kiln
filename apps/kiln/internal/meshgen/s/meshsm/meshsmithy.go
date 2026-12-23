package meshsm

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

const (
	msmtDefaultStyle  = "village"
	msmtDefaultWidth  = 3.2
	msmtDefaultDepth  = 2.2
	msmtDefaultHeight = 2.6
	msmtDefaultLit    = true
	msmtDefaultSeed   = int64(1)
)

var MeshsmithyCommand = &clikit.Command{
	Name:    "meshsmithy",
	Summary: "Generate procedural medieval blacksmith forge, field armorer anvil station, and dwarven great forge GLBs (village, field, dwarven)",
	Define:  msmtSmithyDefine,
}

type msmtSmithyOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	lit    bool
	seed   int64
}

type msmtSmithyResult struct {
	clikit.Result
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   int        `json:"materials"`
	Submeshes   int        `json:"submeshes"`
	Bytes       int        `json:"bytes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

func msmtSmithyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", msmtDefaultStyle, "smithy `style`: village, field, or dwarven")
	fs.Float64Var(&width, "width", msmtDefaultWidth, "overall station width in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", msmtDefaultDepth, "overall station depth in `metres` (> 0)")
	fs.Float64Var(&height, "height", msmtDefaultHeight, "overall station height in `metres` (> 0)")
	fs.BoolVar(&lit, "lit", msmtDefaultLit, "enable emissive glow on hot forge coals and molten crucible")
	fs.Int64Var(&seed, "seed", msmtDefaultSeed, "deterministic PRNG `seed` for coal, stone, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh smithy takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh smithy needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "village", "field", "dwarven":
		default:
			return clikit.Usagef("-style must be village, field, or dwarven, got %q", style)
		}

		if !msmtIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !msmtIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !msmtIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := msmtSmithyOptions{
			style:  style,
			width:  width,
			depth:  depth,
			height: height,
			lit:    lit,
			seed:   seed,
		}

		built, stats, err := msmtSmithyBuild(opts)
		if err != nil {
			return err
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("gen mesh smithy: export glb: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("gen mesh smithy: mkdir: %w", err)
		}
		if err := msmtWriteFileAtomic(outPath, glbBytes); err != nil {
			return fmt.Errorf("gen mesh smithy: write glb: %w", err)
		}

		doc := msmtSmithyResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsmithy"},
			Output:      outPath,
			Style:       opts.style,
			Width:       opts.width,
			Depth:       opts.depth,
			Height:      opts.height,
			Lit:         opts.lit,
			HasEmissive: opts.lit,
			Seed:        opts.seed,
			Vertices:    stats.vertices,
			Triangles:   stats.triangles,
			Materials:   stats.materials,
			Submeshes:   stats.submeshes,
			Bytes:       len(glbBytes),
			BoundsMin:   stats.boundsMin,
			BoundsMax:   stats.boundsMax,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, mats=%d, verts=%d, tris=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Lit, doc.Materials, doc.Vertices, doc.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Materials & Style Palettes
// ---------------------------------------------------------------------------

type msmtMatSpec struct {
	color     [3]float64 // linear RGB
	emissive  [3]float64 // linear RGB emissive
	roughness float32
	metallic  float32
}

type msmtPalette struct {
	stone   msmtMatSpec
	iron    msmtMatSpec
	timber  msmtMatSpec
	leather msmtMatSpec
	bronze  msmtMatSpec
	coals   msmtMatSpec
}

func msmtStylePalette(style string, lit bool) msmtPalette {
	var pal msmtPalette
	switch style {
	case "field":
		pal = msmtPalette{
			stone:   msmtMatSpec{color: msmtHexLinear(0x7c786e), roughness: 0.88, metallic: 0.0},
			iron:    msmtMatSpec{color: msmtHexLinear(0x323539), roughness: 0.44, metallic: 0.86},
			timber:  msmtMatSpec{color: msmtHexLinear(0x6e4f32), roughness: 0.82, metallic: 0.0},
			leather: msmtMatSpec{color: msmtHexLinear(0x5b3620), roughness: 0.72, metallic: 0.0},
			bronze:  msmtMatSpec{color: msmtHexLinear(0x9e7438), roughness: 0.34, metallic: 0.88},
		}
	case "dwarven":
		pal = msmtPalette{
			stone:   msmtMatSpec{color: msmtHexLinear(0x454952), roughness: 0.80, metallic: 0.06},
			iron:    msmtMatSpec{color: msmtHexLinear(0x282c32), roughness: 0.38, metallic: 0.90},
			timber:  msmtMatSpec{color: msmtHexLinear(0x4a3322), roughness: 0.78, metallic: 0.0},
			leather: msmtMatSpec{color: msmtHexLinear(0x4f2c1c), roughness: 0.68, metallic: 0.0},
			bronze:  msmtMatSpec{color: msmtHexLinear(0xc28d3e), roughness: 0.28, metallic: 0.94},
		}
	default: // village
		pal = msmtPalette{
			stone:   msmtMatSpec{color: msmtHexLinear(0x777066), roughness: 0.88, metallic: 0.0},
			iron:    msmtMatSpec{color: msmtHexLinear(0x2c2e32), roughness: 0.42, metallic: 0.88},
			timber:  msmtMatSpec{color: msmtHexLinear(0x67472c), roughness: 0.80, metallic: 0.0},
			leather: msmtMatSpec{color: msmtHexLinear(0x5e3822), roughness: 0.70, metallic: 0.0},
			bronze:  msmtMatSpec{color: msmtHexLinear(0xa87a3a), roughness: 0.32, metallic: 0.90},
		}
	}

	if lit {
		if style == "dwarven" {
			pal.coals = msmtMatSpec{
				color:     msmtHexLinear(0xff6b1a),
				emissive:  [3]float64{3.2, 1.05, 0.16},
				roughness: 0.50,
				metallic:  0.0,
			}
		} else {
			pal.coals = msmtMatSpec{
				color:     msmtHexLinear(0xf25c14),
				emissive:  [3]float64{2.6, 0.78, 0.10},
				roughness: 0.56,
				metallic:  0.0,
			}
		}
	} else {
		pal.coals = msmtMatSpec{
			color:     msmtHexLinear(0x242220),
			emissive:  [3]float64{0, 0, 0},
			roughness: 0.95,
			metallic:  0.0,
		}
	}

	return pal
}

// ---------------------------------------------------------------------------
// Mesh Builder State
// ---------------------------------------------------------------------------

type msmtStats struct {
	vertices  int
	triangles int
	materials int
	submeshes int
	boundsMin [3]float64
	boundsMax [3]float64
}

type msmtVec3 struct {
	x, y, z float64
}

type msmtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msmtSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msmtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type msmtMats struct {
	stone   *msmtSubmesh
	iron    *msmtSubmesh
	timber  *msmtSubmesh
	leather *msmtSubmesh
	bronze  *msmtSubmesh
	coals   *msmtSubmesh
}

func msmtSmithyBuild(opts msmtSmithyOptions) (*scenemodel.Built, msmtStats, error) {
	mats := &msmtMats{
		stone:   &msmtSubmesh{},
		iron:    &msmtSubmesh{},
		timber:  &msmtSubmesh{},
		leather: &msmtSubmesh{},
		bronze:  &msmtSubmesh{},
		coals:   &msmtSubmesh{},
	}
	rng := msmtNewRNG(opts.seed)

	switch opts.style {
	case "village":
		msmtBuildVillage(rng, mats)
	case "field":
		msmtBuildField(rng, mats)
	case "dwarven":
		msmtBuildDwarven(rng, mats)
	default:
		return nil, msmtStats{}, fmt.Errorf("gen mesh smithy: unsupported style %q", opts.style)
	}

	// Ground cleanly at y=0, center X/Z, and scale to requested width/height/depth
	// while transforming normals by inverse-transpose so all normals remain unit length.
	allSubs := []*msmtSubmesh{mats.stone, mats.iron, mats.timber, mats.leather, mats.bronze, mats.coals}
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, s := range allSubs {
		for _, p := range s.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minY, 1) {
		minX, minY, minZ = 0, 0, 0
		maxX, maxY, maxZ = 1, 1, 1
	}

	curW := math.Max(maxX-minX, 1e-6)
	curH := math.Max(maxY-minY, 1e-6)
	curD := math.Max(maxZ-minZ, 1e-6)
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	sx := opts.width / curW
	sy := opts.height / curH
	sz := opts.depth / curD

	for _, s := range allSubs {
		for i := range s.positions {
			p := s.positions[i]
			s.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := s.normals[i]
			nx := float64(n.X) / sx
			ny := float64(n.Y) / sy
			nz := float64(n.Z) / sz
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l > 1e-12 {
				nx /= l
				ny /= l
				nz /= l
			} else {
				nx, ny, nz = 0, 1, 0
			}
			s.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	pal := msmtStylePalette(opts.style, opts.lit)
	defs := []struct {
		name string
		sub  *msmtSubmesh
		spec msmtMatSpec
	}{
		{"smithy_stone", mats.stone, pal.stone},
		{"smithy_iron", mats.iron, pal.iron},
		{"smithy_timber", mats.timber, pal.timber},
		{"smithy_leather", mats.leather, pal.leather},
		{"smithy_bronze", mats.bronze, pal.bronze},
		{"smithy_coals", mats.coals, pal.coals},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   d.sub.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:      d.name,
				BaseColor: math3d.Vec4{X: float32(d.spec.color[0]), Y: float32(d.spec.color[1]), Z: float32(d.spec.color[2]), W: 1.0},
				Emissive:  math3d.Vec3{X: float32(d.spec.emissive[0]), Y: float32(d.spec.emissive[1]), Z: float32(d.spec.emissive[2])},
				Roughness: d.spec.roughness,
				Metallic:  d.spec.metallic,
			},
		})
	}

	root := scene3d.NewNode("main")
	nodeName := "smithy_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, msmtStats{}, fmt.Errorf("gen mesh smithy: scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	var stats msmtStats
	stats.materials = len(parts)
	stats.submeshes = len(parts)
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		stats.vertices += len(p.Mesh.Positions)
		stats.triangles += len(p.Mesh.Indices) / 3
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
	stats.boundsMin = msmtCleanVec3(bMin)
	stats.boundsMax = msmtCleanVec3(bMax)

	return built, stats, nil
}

// ---------------------------------------------------------------------------
// Style 1: Village (Classic Medieval Stone-Hooded Blacksmith Forge)
// ---------------------------------------------------------------------------

func msmtBuildVillage(rng *msmtRNG, mats *msmtMats) {
	// Stone foundation hearth apron along the back half (z in [-0.95, 0.15]).
	// Left & right piers framing a recessed under-hearth fuel alcove.
	msmtAddBox(mats.stone, -0.82, 0.0, -0.88, -0.36, 0.78, 0.08)
	msmtAddBox(mats.stone, 0.36, 0.0, -0.88, 0.82, 0.78, 0.08)
	// Rear stone wall behind alcove and rising up into the chimney breast.
	msmtAddBox(mats.stone, -0.84, 0.0, -0.96, 0.84, 1.88, -0.68)
	// Arched lintel slab bridging the alcove.
	msmtAddBox(mats.stone, -0.40, 0.56, -0.88, 0.40, 0.78, 0.08)
	// Stepping corbel stones under the alcove arch.
	msmtAddBox(mats.stone, -0.38, 0.46, -0.84, -0.24, 0.58, 0.05)
	msmtAddBox(mats.stone, 0.24, 0.46, -0.84, 0.38, 0.58, 0.05)

	// Coursed stone block relief around the hearth base for silhouette & masonry depth.
	msmtAddStoneCourses(mats.stone, rng, -0.84, 0.02, 0.08, 0.48, 0.76, 4, 0.025)
	msmtAddStoneCourses(mats.stone, rng, 0.36, 0.02, 0.08, 0.48, 0.76, 4, 0.025)

	// Stacked firewood logs stored inside the under-hearth alcove.
	for i := 0; i < 5; i++ {
		lx := -0.24 + float64(i)*0.12 + rng.rangeF(-0.01, 0.01)
		ly := 0.065 + float64(i%2)*0.02
		msmtAddCylinder(mats.timber, msmtVec3{lx, ly, -0.62}, msmtVec3{lx, ly, -0.02}, 0.055, 0.052, 8, true)
	}
	for i := 0; i < 3; i++ {
		lx := -0.14 + float64(i)*0.14
		msmtAddCylinder(mats.timber, msmtVec3{lx, 0.16, -0.60}, msmtVec3{lx, 0.16, -0.04}, 0.05, 0.048, 8, true)
	}

	// Hearthstone tabletop slab with recessed central firepot.
	// Perimeter stone ledge around the firepot (x in [-0.42, 0.42], z in [-0.62, -0.06]).
	msmtAddBox(mats.stone, -0.90, 0.78, -0.94, 0.90, 0.88, -0.62)  // back ledge
	msmtAddBox(mats.stone, -0.90, 0.78, -0.06, 0.90, 0.88, 0.16)   // front hearth lip
	msmtAddBox(mats.stone, -0.90, 0.78, -0.62, -0.42, 0.88, -0.06) // left ledge
	msmtAddBox(mats.stone, 0.42, 0.78, -0.62, 0.90, 0.88, -0.06)   // right ledge
	// Raised stone fireback kerb.
	msmtAddBox(mats.stone, -0.58, 0.88, -0.70, 0.58, 1.04, -0.58)

	// Iron firepot basin & grate bars.
	msmtAddBox(mats.iron, -0.44, 0.76, -0.64, 0.44, 0.80, -0.04)
	for i := -3; i <= 3; i++ {
		gx := float64(i) * 0.11
		msmtAddBox(mats.iron, gx-0.014, 0.80, -0.60, gx+0.014, 0.83, -0.08)
	}
	// Glowing coal bed mound inside the firepot.
	msmtAddCoalBed(mats.coals, rng, 0.0, 0.82, -0.34, 0.36, 0.24, 0.14, 24)
	// Forging iron bar heating in the coals.
	msmtAddBox(mats.iron, 0.06, 0.87, -0.38, 0.10, 0.90, 0.26)
	msmtAddBox(mats.coals, 0.058, 0.868, -0.39, 0.102, 0.902, -0.22)

	// Iron chimney hood supported by two front forged iron corner posts.
	msmtAddCylinder(mats.iron, msmtVec3{-0.78, 0.88, 0.08}, msmtVec3{-0.78, 1.56, 0.08}, 0.032, 0.030, 10, true)
	msmtAddCylinder(mats.iron, msmtVec3{0.78, 0.88, 0.08}, msmtVec3{0.78, 1.56, 0.08}, 0.032, 0.030, 10, true)
	// Decorative bronze collars on posts.
	msmtAddCylinder(mats.bronze, msmtVec3{-0.78, 1.50, 0.08}, msmtVec3{-0.78, 1.57, 0.08}, 0.044, 0.044, 10, true)
	msmtAddCylinder(mats.bronze, msmtVec3{0.78, 1.50, 0.08}, msmtVec3{0.78, 1.57, 0.08}, 0.044, 0.044, 10, true)
	// Iron hood rim flange.
	msmtAddBox(mats.iron, -0.84, 1.54, -0.72, 0.84, 1.62, 0.14)
	// Sloped pyramidal iron hood tapering into the upper stone chimney.
	msmtAddFrustum(mats.iron, 0.0, 1.62, -0.29, 0.82, 0.42, 0.0, 2.24, -0.66, 0.34, 0.26)
	// Stone chimney stack rising above the hood with stepped stone crown & iron flue band.
	msmtAddBox(mats.stone, -0.40, 1.88, -0.96, 0.40, 2.52, -0.38)
	msmtAddBox(mats.stone, -0.45, 2.48, -1.00, 0.45, 2.60, -0.34)
	msmtAddBox(mats.iron, -0.42, 2.28, -0.98, 0.42, 2.34, -0.36)

	// Side-mounted oak-and-leather pump bellows on the left side (x in [-1.52, -0.82]).
	msmtAddBellows(mats, -1.24, 0.78, -0.34, 1.0, false)

	// Forged iron anvil on strapped oak tree stump in front-right working area.
	msmtAddAnvilOnStump(mats, 0.72, 0.0, 0.66, 1.0, 0.0)
	// Cross-peen hammer resting on the anvil heel.
	msmtAddHammer(mats, 0.56, 0.89, 0.66, 0.34, 0.12)

	// Coopered wooden water quenching barrel in front-left area.
	msmtAddQuenchBarrel(mats, -0.78, 0.0, 0.68, 0.30, 0.74)

	// Timber & iron tool rack on the right flank (x around 1.28, z around -0.20).
	msmtAddToolRack(mats, 1.26, 0.0, -0.22)

	// Stacked raw iron ingots on the right hearth ledge.
	for i := 0; i < 3; i++ {
		ix := 0.54 + float64(i)*0.11
		msmtAddFrustum(mats.iron, ix, 0.88, -0.32, 0.045, 0.11, ix, 0.93, -0.32, 0.032, 0.095)
	}
	msmtAddFrustum(mats.iron, 0.60, 0.93, -0.32, 0.045, 0.11, 0.60, 0.98, -0.32, 0.032, 0.095)
}

// ---------------------------------------------------------------------------
// Style 2: Field (Military Campaign Traveling Armorer's Smithing Station)
// ---------------------------------------------------------------------------

func msmtBuildField(rng *msmtRNG, mats *msmtMats) {
	// Portable riveted iron brazier forge on 4 splayed legs (center-back: x=-0.15, z=-0.38).
	bx, bz := -0.18, -0.38
	panY := 0.74
	// 4 splayed forged iron legs.
	legOffsets := [][2]float64{{-0.36, -0.32}, {0.36, -0.32}, {-0.36, 0.32}, {0.36, 0.32}}
	for _, lo := range legOffsets {
		p0 := msmtVec3{bx + lo[0]*1.18, 0.0, bz + lo[1]*1.18}
		p1 := msmtVec3{bx + lo[0]*0.82, panY, bz + lo[1]*0.82}
		msmtAddCylinder(mats.iron, p0, p1, 0.028, 0.024, 8, true)
	}
	// Cross-bracing shelf halfway up the brazier legs.
	msmtAddBox(mats.iron, bx-0.38, 0.28, bz-0.34, bx+0.38, 0.31, bz+0.34)
	// Spare coal sack (leather) resting on the lower shelf.
	msmtAddFrustum(mats.leather, bx-0.14, 0.31, bz, 0.16, 0.14, bx-0.14, 0.54, bz, 0.09, 0.08)
	msmtAddCylinder(mats.bronze, msmtVec3{bx - 0.14, 0.50, bz}, msmtVec3{bx - 0.14, 0.53, bz}, 0.095, 0.095, 10, true)

	// Wide flanged octagonal-style iron firepan.
	msmtAddCylinder(mats.iron, msmtVec3{bx, panY - 0.08, bz}, msmtVec3{bx, panY + 0.02, bz}, 0.36, 0.46, 12, true)
	msmtAddCylinder(mats.iron, msmtVec3{bx, panY + 0.02, bz}, msmtVec3{bx, panY + 0.10, bz}, 0.46, 0.49, 12, true)
	// Riveted bronze rim collar.
	msmtAddCylinder(mats.bronze, msmtVec3{bx, panY + 0.07, bz}, msmtVec3{bx, panY + 0.11, bz}, 0.495, 0.495, 12, false)

	// Curved half-height iron wind shield at the back of the brazier.
	msmtAddBox(mats.iron, bx-0.44, panY+0.10, bz-0.44, bx+0.44, panY+0.78, bz-0.38)
	msmtAddBox(mats.iron, bx-0.44, panY+0.10, bz-0.42, bx-0.38, panY+0.64, bz-0.10)
	msmtAddBox(mats.iron, bx+0.38, panY+0.10, bz-0.42, bx+0.44, panY+0.64, bz-0.10)
	// Angled smoke deflector lip on top of the wind shield.
	msmtAddFrustum(mats.iron, bx, panY+0.78, bz-0.41, 0.44, 0.04, bx, panY+0.96, bz-0.28, 0.44, 0.04)

	// Glowing coal mound in the portable brazier.
	msmtAddCoalBed(mats.coals, rng, bx, panY+0.09, bz, 0.34, 0.30, 0.13, 22)

	// Compact field bellows mounted on the left of the brazier.
	msmtAddBellows(mats, bx-0.78, panY-0.02, bz, 0.78, false)

	// Field anvil on a squared strapped timber block (front-center-right).
	ax, az := 0.56, 0.46
	msmtAddBox(mats.timber, ax-0.24, 0.0, az-0.22, ax+0.24, 0.62, az+0.22)
	// Iron corner straps & carrying handles on the timber block.
	msmtAddBox(mats.iron, ax-0.255, 0.12, az-0.235, ax+0.255, 0.17, az+0.235)
	msmtAddBox(mats.iron, ax-0.255, 0.48, az-0.235, ax+0.255, 0.53, az+0.235)
	msmtAddAnvilHead(mats, ax, 0.62, az, 0.92, 0.0)
	msmtAddHammer(mats, ax-0.10, 0.87, az, 0.30, 0.25)

	// Foot-treadle wooden-frame grinding wheel (front-left: x=-0.88, z=0.46).
	msmtAddGrindingWheel(mats, -0.88, 0.0, 0.46)

	// Military weapon repair rack (right-back: x=1.02, z=-0.32) with swords & shield.
	msmtAddWeaponRack(mats, 1.02, 0.0, -0.32)

	// Compact water quench bucket beside the anvil.
	msmtAddQuenchBarrel(mats, -0.18, 0.0, 0.62, 0.20, 0.44)

	// Open-air canvas-style timber frame posts (campaign awning uprights with cross-beam).
	for _, px := range []float64{-1.42, 1.42} {
		msmtAddCylinder(mats.timber, msmtVec3{px, 0.0, -0.86}, msmtVec3{px, 2.38, -0.86}, 0.055, 0.048, 8, true)
		msmtAddCylinder(mats.iron, msmtVec3{px, 0.0, -0.86}, msmtVec3{px, 0.16, -0.86}, 0.064, 0.064, 8, true)
	}
	msmtAddCylinder(mats.timber, msmtVec3{-1.48, 2.32, -0.86}, msmtVec3{1.48, 2.32, -0.86}, 0.045, 0.045, 8, true)
	// Leather banner / tool-roll flaps draped across the ridge pole.
	msmtAddBox(mats.leather, -1.30, 2.26, -0.94, 1.30, 2.36, -0.78)
}

// ---------------------------------------------------------------------------
// Style 3: Dwarven (Grand Subterranean Stone-and-Bronze Master Smithy)
// ---------------------------------------------------------------------------

func msmtBuildDwarven(rng *msmtRNG, mats *msmtMats) {
	// Monumental stepped basalt plinth platform.
	msmtAddBox(mats.stone, -1.56, 0.0, -1.04, 1.56, 0.14, 1.04)
	msmtAddBox(mats.bronze, -1.58, 0.12, -1.06, 1.58, 0.16, 1.06)
	msmtAddBox(mats.stone, -1.38, 0.14, -0.96, 1.38, 0.26, 0.36)

	// Heavy geometric forge hearth body with chamfered corner buttresses.
	msmtAddBox(mats.stone, -0.88, 0.26, -0.92, 0.88, 0.96, 0.04)
	// Bronze rune-trim bands wrapping the hearth.
	msmtAddBox(mats.bronze, -0.92, 0.42, -0.94, 0.92, 0.48, 0.06)
	msmtAddBox(mats.bronze, -0.92, 0.88, -0.94, 0.92, 0.95, 0.06)

	// Angular dwarven flanking pillars rising beside the furnace mouth.
	for _, side := range []float64{-1.0, 1.0} {
		px := side * 0.78
		msmtAddBox(mats.stone, px-0.18, 0.26, -0.14, px+0.18, 1.96, 0.14)
		msmtAddBox(mats.bronze, px-0.21, 0.94, -0.17, px+0.21, 1.04, 0.17)
		msmtAddBox(mats.bronze, px-0.21, 1.72, -0.17, px+0.21, 1.82, 0.17)
		// Carved geometric rune chevrons on pillar fronts.
		for r := 0; r < 3; r++ {
			ry := 1.14 + float64(r)*0.18
			msmtAddBox(mats.bronze, px-0.09, ry, 0.14, px+0.09, ry+0.04, 0.175)
		}
	}

	// Sculpted geometric tiered stone-and-bronze chimney flue.
	msmtAddBox(mats.stone, -0.96, 1.76, -0.94, 0.96, 1.98, 0.16)
	msmtAddBox(mats.bronze, -1.00, 1.84, -0.98, 1.00, 1.92, 0.20)
	msmtAddFrustum(mats.stone, 0.0, 1.98, -0.40, 0.92, 0.54, 0.0, 2.48, -0.52, 0.56, 0.36)
	msmtAddBox(mats.bronze, -0.62, 2.42, -0.90, 0.62, 2.50, -0.14)
	msmtAddBox(mats.stone, -0.52, 2.50, -0.84, 0.52, 2.74, -0.20)
	msmtAddBox(mats.bronze, -0.56, 2.66, -0.88, 0.56, 2.74, -0.16)
	// Front vent louvers on the geometric flue.
	for i := 0; i < 4; i++ {
		ly := 2.06 + float64(i)*0.09
		msmtAddBox(mats.iron, -0.44, ly, -0.02-float64(i)*0.04, 0.44, ly+0.035, 0.04-float64(i)*0.04)
	}

	// Sunken firepit coal bed + iron grate.
	msmtAddBox(mats.iron, -0.56, 0.94, -0.78, 0.56, 0.98, -0.08)
	msmtAddCoalBed(mats.coals, rng, 0.0, 0.98, -0.44, 0.48, 0.30, 0.15, 28)

	// Heavy bronze-banded molten crucible suspended on iron trunnions over the hearth.
	msmtAddCylinder(mats.iron, msmtVec3{0.0, 1.10, -0.44}, msmtVec3{0.0, 1.44, -0.44}, 0.20, 0.26, 14, true)
	msmtAddCylinder(mats.bronze, msmtVec3{0.0, 1.18, -0.44}, msmtVec3{0.0, 1.24, -0.44}, 0.23, 0.24, 14, false)
	msmtAddCylinder(mats.bronze, msmtVec3{0.0, 1.38, -0.44}, msmtVec3{0.0, 1.44, -0.44}, 0.268, 0.272, 14, false)
	// Glowing molten metal pool brimming at the top of the crucible.
	msmtAddCylinder(mats.coals, msmtVec3{0.0, 1.41, -0.44}, msmtVec3{0.0, 1.46, -0.44}, 0.22, 0.21, 14, true)
	// Iron trunnion axle & pouring yoke.
	msmtAddCylinder(mats.iron, msmtVec3{-0.58, 1.32, -0.44}, msmtVec3{0.58, 1.32, -0.44}, 0.028, 0.028, 8, true)

	// Twin symmetrical mechanical bellows on left and right flanks.
	msmtAddBellows(mats, -1.24, 0.72, -0.44, 0.92, false)
	msmtAddBellows(mats, 1.24, 0.72, -0.44, 0.92, true)

	// Massive rune-trimmed dwarven master anvil on octagonal stone-and-bronze pedestal (front-center).
	msmtAddCylinder(mats.stone, msmtVec3{0.0, 0.14, 0.62}, msmtVec3{0.0, 0.70, 0.62}, 0.34, 0.29, 8, true)
	msmtAddCylinder(mats.bronze, msmtVec3{0.0, 0.14, 0.62}, msmtVec3{0.0, 0.22, 0.62}, 0.36, 0.35, 8, true)
	msmtAddCylinder(mats.bronze, msmtVec3{0.0, 0.64, 0.62}, msmtVec3{0.0, 0.71, 0.62}, 0.31, 0.31, 8, true)
	msmtAddAnvilHead(mats, 0.0, 0.71, 0.62, 1.25, 0.0)
	// Rune-trimmed bronze collar around the anvil waist.
	msmtAddBox(mats.bronze, -0.14, 0.84, 0.50, 0.14, 0.90, 0.74)

	// Heavy dwarven forging maul leaning against the pedestal.
	msmtAddCylinder(mats.timber, msmtVec3{0.34, 0.14, 0.74}, msmtVec3{0.46, 0.84, 0.56}, 0.026, 0.024, 8, true)
	msmtAddBox(mats.iron, 0.38, 0.78, 0.48, 0.54, 0.92, 0.64)
	msmtAddBox(mats.bronze, 0.43, 0.77, 0.47, 0.49, 0.93, 0.65)

	// Twin bronze-banded quench troughs & ingot stacks on front-left and front-right.
	msmtAddQuenchBarrel(mats, -1.04, 0.14, 0.62, 0.28, 0.66)
	msmtAddToolRack(mats, 1.08, 0.14, 0.58)
}

// ---------------------------------------------------------------------------
// Shared Blacksmith Sub-Assemblies
// ---------------------------------------------------------------------------

func msmtAddStoneCourses(m *msmtSubmesh, rng *msmtRNG, x0, y0, zFront, width, height float64, rows int, depth float64) {
	rowH := height / float64(rows)
	for r := 0; r < rows; r++ {
		cols := 2 + (r % 2)
		colW := width / float64(cols)
		for c := 0; c < cols; c++ {
			bx0 := x0 + float64(c)*colW + 0.012
			bx1 := x0 + float64(c+1)*colW - 0.012
			by0 := y0 + float64(r)*rowH + 0.012
			by1 := y0 + float64(r+1)*rowH - 0.012
			d := depth + rng.rangeF(-0.006, 0.008)
			msmtAddBox(m, bx0, by0, zFront-0.01, bx1, by1, zFront+d)
		}
	}
}

func msmtAddCoalBed(m *msmtSubmesh, rng *msmtRNG, cx, cy, cz, rx, rz, maxH float64, count int) {
	// Glowing ember mound base.
	msmtAddFrustum(m, cx, cy, cz, rx*0.95, rz*0.95, cx, cy+maxH*0.65, cz, rx*0.55, rz*0.55)
	// Individual faceted coal lumps scattered deterministically over the mound.
	for i := 0; i < count; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		dist := math.Sqrt(rng.nextF())
		px := cx + math.Cos(ang)*rx*0.86*dist
		pz := cz + math.Sin(ang)*rz*0.86*dist
		hFalloff := 1.0 - 0.65*dist*dist
		py := cy + maxH*0.55*hFalloff + rng.rangeF(-0.01, 0.02)
		sr := rng.rangeF(0.032, 0.068)
		msmtAddOctahedron(m, px, py, pz, sr, sr*rng.rangeF(0.65, 1.1), sr*rng.rangeF(0.75, 1.2))
	}
}

func msmtAddAnvilOnStump(mats *msmtMats, cx, y0, cz, scale, yaw float64) {
	stumpH := 0.56 * scale
	stumpR := 0.25 * scale
	// Tapered oak tree stump.
	msmtAddCylinder(mats.timber, msmtVec3{cx, y0, cz}, msmtVec3{cx, y0 + stumpH, cz}, stumpR*1.08, stumpR*0.96, 14, true)
	// Two forged iron binding hoops around the stump.
	msmtAddCylinder(mats.iron, msmtVec3{cx, y0 + 0.14*scale, cz}, msmtVec3{cx, y0 + 0.19*scale, cz}, stumpR*1.06, stumpR*1.05, 14, false)
	msmtAddCylinder(mats.iron, msmtVec3{cx, y0 + 0.42*scale, cz}, msmtVec3{cx, y0 + 0.47*scale, cz}, stumpR*1.00, stumpR*0.99, 14, false)
	// Anvil head on top of the stump.
	msmtAddAnvilHead(mats, cx, y0+stumpH, cz, scale, yaw)
}

func msmtAddAnvilHead(mats *msmtMats, cx, y0, cz, scale, _ float64) {
	s := scale
	// Wide stepped base foot.
	msmtAddBox(mats.iron, cx-0.20*s, y0, cz-0.13*s, cx+0.20*s, y0+0.06*s, cz+0.13*s)
	msmtAddFrustum(mats.iron, cx, y0+0.06*s, cz, 0.18*s, 0.11*s, cx, y0+0.12*s, cz, 0.12*s, 0.075*s)
	// Narrowed waist.
	msmtAddBox(mats.iron, cx-0.11*s, y0+0.12*s, cz-0.068*s, cx+0.11*s, y0+0.21*s, cz+0.068*s)
	// Heavy flat working face (table) + heel extending to -X.
	msmtAddBox(mats.iron, cx-0.27*s, y0+0.21*s, cz-0.095*s, cx+0.16*s, y0+0.31*s, cz+0.095*s)
	// Step transition into the conical bick/horn pointing toward +X.
	msmtAddBox(mats.iron, cx+0.15*s, y0+0.22*s, cz-0.075*s, cx+0.22*s, y0+0.295*s, cz+0.075*s)
	msmtAddCylinder(mats.iron,
		msmtVec3{cx + 0.21*s, y0 + 0.26*s, cz},
		msmtVec3{cx + 0.46*s, y0 + 0.27*s, cz},
		0.072*s, 0.012*s, 12, true)
	// Hardy hole rim collar on the heel.
	msmtAddBox(mats.iron, cx-0.22*s, y0+0.31*s, cz-0.025*s, cx-0.17*s, y0+0.322*s, cz+0.025*s)
}

func msmtAddBellows(mats *msmtMats, cx, y0, cz, scale float64, mirrorX bool) {
	dir := 1.0
	if mirrorX {
		dir = -1.0
	}
	s := scale

	// Timber trestle stand supporting the bellows.
	for _, dz := range []float64{-0.18 * s, 0.18 * s} {
		msmtAddCylinder(mats.timber,
			msmtVec3{cx - dir*0.18*s, 0.0, cz + dz},
			msmtVec3{cx - dir*0.08*s, y0, cz + dz*0.8},
			0.032*s, 0.028*s, 8, true)
		msmtAddCylinder(mats.timber,
			msmtVec3{cx + dir*0.18*s, 0.0, cz + dz},
			msmtVec3{cx + dir*0.08*s, y0, cz + dz*0.8},
			0.032*s, 0.028*s, 8, true)
	}
	msmtAddBox(mats.timber, cx-0.22*s, y0-0.04*s, cz-0.20*s, cx+0.22*s, y0, cz+0.20*s)

	// Bottom and top angled oak bellows paddles.
	msmtAddBox(mats.timber, cx-0.28*s, y0, cz-0.22*s, cx+0.24*s, y0+0.04*s, cz+0.22*s)
	msmtAddFrustum(mats.timber,
		cx-dir*0.02*s, y0+0.24*s, cz, 0.25*s, 0.21*s,
		cx-dir*0.04*s, y0+0.28*s, cz, 0.24*s, 0.20*s)

	// Pleated weathered leather accordion folds between the paddles.
	folds := 5
	for i := 0; i < folds; i++ {
		fy0 := y0 + 0.04*s + float64(i)*(0.20*s/float64(folds))
		fy1 := fy0 + (0.20 * s / float64(folds))
		inset := 0.035 * s
		if i%2 == 1 {
			inset = 0.01 * s
		}
		msmtAddFrustum(mats.leather,
			cx-dir*0.02*s, fy0, cz, 0.23*s-inset, 0.19*s-inset,
			cx-dir*0.02*s, fy1, cz, 0.23*s-(0.045*s-inset), 0.19*s-(0.045*s-inset))
	}

	// Tapered bronze tuyere nozzle feeding into the hearth.
	nozzleStart := msmtVec3{cx + dir*0.20*s, y0 + 0.12*s, cz}
	nozzleEnd := msmtVec3{cx + dir*0.48*s, y0 + 0.10*s, cz}
	msmtAddCylinder(mats.bronze, nozzleStart, nozzleEnd, 0.068*s, 0.028*s, 10, true)

	// Overhead rocking pump lever pole & pivot post.
	pivotX := cx - dir*0.18*s
	msmtAddCylinder(mats.timber, msmtVec3{pivotX, y0, cz - 0.22*s}, msmtVec3{pivotX, y0 + 0.62*s, cz - 0.22*s}, 0.028*s, 0.025*s, 8, true)
	msmtAddCylinder(mats.timber,
		msmtVec3{cx - dir*0.36*s, y0 + 0.44*s, cz - 0.18*s},
		msmtVec3{cx + dir*0.16*s, y0 + 0.68*s, cz - 0.18*s},
		0.022*s, 0.020*s, 8, true)
	// Iron linkage rod connecting lever to top paddle.
	msmtAddCylinder(mats.iron,
		msmtVec3{cx - dir*0.06*s, y0 + 0.28*s, cz - 0.10*s},
		msmtVec3{cx - dir*0.06*s, y0 + 0.56*s, cz - 0.18*s},
		0.012*s, 0.012*s, 6, true)
}

func msmtAddQuenchBarrel(mats *msmtMats, cx, y0, cz, radius, height float64) {
	// Slightly bulged coopered oak barrel built from 2 stacked frustum segments.
	midY := y0 + height*0.50
	msmtAddCylinder(mats.timber, msmtVec3{cx, y0, cz}, msmtVec3{cx, midY, cz}, radius*0.88, radius*1.02, 14, true)
	msmtAddCylinder(mats.timber, msmtVec3{cx, midY, cz}, msmtVec3{cx, y0 + height, cz}, radius*1.02, radius*0.92, 14, true)
	// Recessed dark water surface disk near the rim.
	msmtAddCylinder(mats.iron, msmtVec3{cx, y0 + height - 0.05, cz}, msmtVec3{cx, y0 + height - 0.03, cz}, radius*0.84, radius*0.84, 14, true)
	// 3 forged iron barrel hoops.
	for _, frac := range []float64{0.18, 0.50, 0.84} {
		hy := y0 + height*frac
		hr := radius * (1.03 - 0.28*(frac-0.5)*(frac-0.5))
		msmtAddCylinder(mats.iron, msmtVec3{cx, hy - 0.02, cz}, msmtVec3{cx, hy + 0.02, cz}, hr, hr, 14, false)
	}
	// Quenching iron tongs leaning out of the water barrel.
	msmtAddCylinder(mats.iron,
		msmtVec3{cx - radius*0.2, y0 + height*0.45, cz},
		msmtVec3{cx + radius*0.55, y0 + height + 0.26, cz + 0.06},
		0.012, 0.010, 6, true)
}

func msmtAddHammer(mats *msmtMats, cx, y0, cz, length, _ float64) {
	// Oak handle.
	msmtAddCylinder(mats.timber,
		msmtVec3{cx - length*0.45, y0 + 0.02, cz},
		msmtVec3{cx + length*0.55, y0 + 0.02, cz},
		0.016, 0.014, 8, true)
	// Forged iron cross-peen hammer head.
	msmtAddBox(mats.iron, cx+length*0.36, y0-0.01, cz-0.065, cx+length*0.46, y0+0.055, cz+0.065)
}

func msmtAddToolRack(mats *msmtMats, cx, y0, cz float64) {
	// Timber A-frame tool rack with crossbar.
	for _, dz := range []float64{-0.26, 0.26} {
		msmtAddCylinder(mats.timber, msmtVec3{cx - 0.16, y0, cz + dz}, msmtVec3{cx, y0 + 1.18, cz + dz}, 0.030, 0.026, 8, true)
		msmtAddCylinder(mats.timber, msmtVec3{cx + 0.16, y0, cz + dz}, msmtVec3{cx, y0 + 1.18, cz + dz}, 0.030, 0.026, 8, true)
	}
	msmtAddBox(mats.timber, cx-0.04, y0+1.10, cz-0.32, cx+0.04, y0+1.18, cz+0.32)
	msmtAddBox(mats.timber, cx-0.12, y0+0.32, cz-0.30, cx+0.12, y0+0.37, cz+0.30)

	// Hanging sledgehammer.
	msmtAddCylinder(mats.timber, msmtVec3{cx - 0.05, y0 + 0.44, cz - 0.14}, msmtVec3{cx - 0.05, y0 + 1.12, cz - 0.14}, 0.018, 0.016, 8, true)
	msmtAddBox(mats.iron, cx-0.12, y0+0.38, cz-0.21, cx+0.02, y0+0.48, cz-0.07)

	// Pair of blacksmith tongs hanging beside the hammer.
	msmtAddCylinder(mats.iron, msmtVec3{cx - 0.05, y0 + 0.46, cz + 0.02}, msmtVec3{cx - 0.05, y0 + 1.08, cz + 0.05}, 0.010, 0.009, 6, true)
	msmtAddCylinder(mats.iron, msmtVec3{cx - 0.05, y0 + 0.46, cz + 0.08}, msmtVec3{cx - 0.05, y0 + 1.08, cz + 0.05}, 0.010, 0.009, 6, true)
	msmtAddCylinder(mats.bronze, msmtVec3{cx - 0.07, y0 + 0.94, cz + 0.05}, msmtVec3{cx - 0.03, y0 + 0.94, cz + 0.05}, 0.016, 0.016, 8, true)

	// Forged poker & shovel hook.
	msmtAddCylinder(mats.iron, msmtVec3{cx - 0.05, y0 + 0.38, cz + 0.18}, msmtVec3{cx - 0.05, y0 + 1.10, cz + 0.18}, 0.010, 0.010, 6, true)
	msmtAddBox(mats.iron, cx-0.08, y0+0.35, cz+0.15, cx-0.02, y0+0.41, cz+0.24)
}

func msmtAddGrindingWheel(mats *msmtMats, cx, y0, cz float64) {
	// Timber trestle frame.
	for _, dz := range []float64{-0.18, 0.18} {
		msmtAddCylinder(mats.timber, msmtVec3{cx - 0.24, y0, cz + dz}, msmtVec3{cx - 0.14, y0 + 0.64, cz + dz}, 0.030, 0.026, 8, true)
		msmtAddCylinder(mats.timber, msmtVec3{cx + 0.24, y0, cz + dz}, msmtVec3{cx + 0.14, y0 + 0.64, cz + dz}, 0.030, 0.026, 8, true)
		msmtAddBox(mats.timber, cx-0.22, y0+0.58, cz+dz-0.025, cx+0.22, y0+0.64, cz+dz+0.025)
	}
	// Water drip trough underneath the wheel.
	msmtAddBox(mats.timber, cx-0.20, y0+0.28, cz-0.15, cx+0.20, y0+0.38, cz+0.15)
	// Circular grindstone disk rotating around the Z axle.
	msmtAddCylinder(mats.stone, msmtVec3{cx, y0 + 0.64, cz - 0.075}, msmtVec3{cx, y0 + 0.64, cz + 0.075}, 0.26, 0.26, 18, true)
	// Iron axle and hand crank.
	msmtAddCylinder(mats.iron, msmtVec3{cx, y0 + 0.64, cz - 0.24}, msmtVec3{cx, y0 + 0.64, cz + 0.26}, 0.022, 0.022, 8, true)
	msmtAddBox(mats.iron, cx-0.015, y0+0.64, cz+0.24, cx+0.015, y0+0.78, cz+0.27)
	msmtAddCylinder(mats.timber, msmtVec3{cx, y0 + 0.77, cz + 0.26}, msmtVec3{cx, y0 + 0.77, cz + 0.36}, 0.018, 0.016, 8, true)
}

func msmtAddWeaponRack(mats *msmtMats, cx, y0, cz float64) {
	// Timber cross-frame weapon repair rack.
	for _, dx := range []float64{-0.28, 0.28} {
		msmtAddBox(mats.timber, cx+dx-0.03, y0, cz-0.18, cx+dx+0.03, y0+0.06, cz+0.18)
		msmtAddBox(mats.timber, cx+dx-0.028, y0+0.06, cz-0.03, cx+dx+0.028, y0+1.16, cz+0.03)
	}
	msmtAddBox(mats.timber, cx-0.34, y0+0.38, cz-0.04, cx+0.34, y0+0.44, cz+0.04)
	msmtAddBox(mats.timber, cx-0.34, y0+0.92, cz-0.04, cx+0.34, y0+0.98, cz+0.04)

	// Two forged arming swords resting horizontally across the rack pegs.
	for i, sy := range []float64{y0 + 0.54, y0 + 1.04} {
		zOff := 0.06
		// Blade.
		msmtAddBox(mats.iron, cx-0.38, sy, cz+zOff-0.012, cx+0.26, sy+0.045, cz+zOff+0.012)
		// Crossguard (bronze).
		msmtAddBox(mats.bronze, cx+0.25, sy-0.05, cz+zOff-0.018, cx+0.28, sy+0.095, cz+zOff+0.018)
		// Leather-wrapped grip.
		msmtAddCylinder(mats.leather, msmtVec3{cx + 0.28, sy + 0.022, cz + zOff}, msmtVec3{cx + 0.42, sy + 0.022, cz + zOff}, 0.016, 0.015, 8, true)
		// Pommel.
		msmtAddCylinder(mats.bronze, msmtVec3{cx + 0.42, sy + 0.022, cz + zOff}, msmtVec3{cx + 0.46, sy + 0.022, cz + zOff}, 0.024-float64(i)*0.002, 0.020, 8, true)
	}
}

// ---------------------------------------------------------------------------
// Geometry Primitives (Right-Handed Outward Normals & Clean UVs)
// ---------------------------------------------------------------------------

func msmtAddBox(m *msmtSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-7 || y1-y0 < 1e-7 || z1-z0 < 1e-7 {
		return
	}

	addQuad := func(p0, p1, p2, p3 msmtVec3, nx, ny, nz float64) {
		i0 := m.addVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		i1 := m.addVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
		i2 := m.addVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
		i3 := m.addVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}

	// +Z front
	addQuad(msmtVec3{x0, y0, z1}, msmtVec3{x1, y0, z1}, msmtVec3{x1, y1, z1}, msmtVec3{x0, y1, z1}, 0, 0, 1)
	// -Z back
	addQuad(msmtVec3{x1, y0, z0}, msmtVec3{x0, y0, z0}, msmtVec3{x0, y1, z0}, msmtVec3{x1, y1, z0}, 0, 0, -1)
	// +Y top
	addQuad(msmtVec3{x0, y1, z1}, msmtVec3{x1, y1, z1}, msmtVec3{x1, y1, z0}, msmtVec3{x0, y1, z0}, 0, 1, 0)
	// -Y bottom
	addQuad(msmtVec3{x0, y0, z0}, msmtVec3{x1, y0, z0}, msmtVec3{x1, y0, z1}, msmtVec3{x0, y0, z1}, 0, -1, 0)
	// +X right
	addQuad(msmtVec3{x1, y0, z1}, msmtVec3{x1, y0, z0}, msmtVec3{x1, y1, z0}, msmtVec3{x1, y1, z1}, 1, 0, 0)
	// -X left
	addQuad(msmtVec3{x0, y0, z0}, msmtVec3{x0, y0, z1}, msmtVec3{x0, y1, z1}, msmtVec3{x0, y1, z0}, -1, 0, 0)
}

func msmtAddFrustum(m *msmtSubmesh, x0, y0, z0, hx0, hz0, x1, y1, z1, hx1, hz1 float64) {
	if y1 <= y0+1e-7 {
		return
	}
	b := [4]msmtVec3{
		{x0 - hx0, y0, z0 + hz0}, // front-left
		{x0 + hx0, y0, z0 + hz0}, // front-right
		{x0 + hx0, y0, z0 - hz0}, // back-right
		{x0 - hx0, y0, z0 - hz0}, // back-left
	}
	t := [4]msmtVec3{
		{x1 - hx1, y1, z1 + hz1},
		{x1 + hx1, y1, z1 + hz1},
		{x1 + hx1, y1, z1 - hz1},
		{x1 - hx1, y1, z1 - hz1},
	}

	addQuad := func(p0, p1, p2, p3 msmtVec3) {
		e1 := msmtSub3(p1, p0)
		e2 := msmtSub3(p3, p0)
		n := msmtNorm3(msmtCross3(e1, e2))
		i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
		i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
		i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
		i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}

	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		addQuad(b[i], b[ni], t[ni], t[i])
	}
	// Top (+Y) & bottom (-Y) caps.
	addQuad(t[0], t[1], t[2], t[3])
	addQuad(b[3], b[2], b[1], b[0])
}

func msmtAddOctahedron(m *msmtSubmesh, cx, cy, cz, rx, ry, rz float64) {
	top := msmtVec3{cx, cy + ry, cz}
	bot := msmtVec3{cx, cy - ry, cz}
	ring := [4]msmtVec3{
		{cx, cy, cz + rz},
		{cx + rx, cy, cz},
		{cx, cy, cz - rz},
		{cx - rx, cy, cz},
	}

	addFace := func(a, b, c msmtVec3) {
		n := msmtNorm3(msmtCross3(msmtSub3(b, a), msmtSub3(c, a)))
		ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0.5, 1.0)
		ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, 0.0, 0.0)
		ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1.0, 0.0)
		m.addTri(ia, ib, ic)
	}

	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		addFace(ring[i], ring[ni], top)
		addFace(ring[ni], ring[i], bot)
	}
}

func msmtAddCylinder(m *msmtSubmesh, p0, p1 msmtVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	axis := msmtSub3(p1, p0)
	length := msmtLen3(axis)
	if length <= 1e-7 {
		return
	}
	dir := msmtScale3(axis, 1.0/length)
	up := msmtVec3{0, 1, 0}
	if math.Abs(msmtDot3(dir, up)) > 0.92 {
		up = msmtVec3{1, 0, 0}
	}
	uAxis := msmtNorm3(msmtCross3(up, dir))
	vAxis := msmtCross3(dir, uAxis)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length

	for j := 0; j <= segs; j++ {
		ang := 2.0 * math.Pi * float64(j) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := msmtAdd3(msmtScale3(uAxis, ca), msmtScale3(vAxis, sa))
		n := msmtNorm3(msmtAdd3(rad, msmtScale3(dir, slope)))
		u := float64(j) / float64(segs)

		q0 := msmtAdd3(p0, msmtScale3(rad, r0))
		q1 := msmtAdd3(p1, msmtScale3(rad, r1))
		ring0[j] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, u, 0)
		ring1[j] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, u, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(ring0[j], ring0[j+1], ring1[j+1])
		m.addTri(ring0[j], ring1[j+1], ring1[j])
	}

	if capEnds {
		addCap := func(center, normal msmtVec3, r float64, flip bool) {
			if r <= 1e-6 {
				return
			}
			ci := m.addVertex(center.x, center.y, center.z, normal.x, normal.y, normal.z, 0.5, 0.5)
			pts := make([]uint32, segs)
			for j := 0; j < segs; j++ {
				ang := 2.0 * math.Pi * float64(j) / float64(segs)
				ca, sa := math.Cos(ang), math.Sin(ang)
				rad := msmtAdd3(msmtScale3(uAxis, ca), msmtScale3(vAxis, sa))
				q := msmtAdd3(center, msmtScale3(rad, r))
				pts[j] = m.addVertex(q.x, q.y, q.z, normal.x, normal.y, normal.z, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for j := 0; j < segs; j++ {
				jn := (j + 1) % segs
				if flip {
					m.addTri(ci, pts[jn], pts[j])
				} else {
					m.addTri(ci, pts[j], pts[jn])
				}
			}
		}
		addCap(p0, msmtScale3(dir, -1), r0, true)
		addCap(p1, dir, r1, false)
	}
}

// ---------------------------------------------------------------------------
// Vector Math, Deterministic PRNG, Color & File Utilities
// ---------------------------------------------------------------------------

func msmtAdd3(a, b msmtVec3) msmtVec3 { return msmtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func msmtSub3(a, b msmtVec3) msmtVec3 { return msmtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func msmtScale3(a msmtVec3, s float64) msmtVec3 {
	return msmtVec3{a.x * s, a.y * s, a.z * s}
}
func msmtDot3(a, b msmtVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }
func msmtCross3(a, b msmtVec3) msmtVec3 {
	return msmtVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func msmtLen3(a msmtVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func msmtNorm3(a msmtVec3) msmtVec3 {
	l := msmtLen3(a)
	if l <= 1e-12 {
		return msmtVec3{0, 1, 0}
	}
	return msmtScale3(a, 1.0/l)
}

type msmtRNG struct{ state uint64 }

func msmtNewRNG(seed int64) *msmtRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &msmtRNG{state: s}
}

func (r *msmtRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *msmtRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *msmtRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

func msmtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msmtSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func msmtHexLinear(hex uint32) [3]float64 {
	r := msmtSRGBToLinear(float64((hex>>16)&0xff) / 255.0)
	g := msmtSRGBToLinear(float64((hex>>8)&0xff) / 255.0)
	b := msmtSRGBToLinear(float64(hex&0xff) / 255.0)
	return [3]float64{r, g, b}
}

func msmtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func msmtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshsmithy-*.tmp")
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
