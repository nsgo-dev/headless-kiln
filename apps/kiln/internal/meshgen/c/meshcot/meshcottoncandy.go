package meshcot

import (
	"errors"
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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshcottoncandyCommand = &clikit.Command{
	Name:    "meshcottoncandy",
	Summary: "Generate procedural carnival cotton-candy cart, fairground candy-floss stall, and tabletop spun-sugar machine GLBs",
	Define:  mccdDefine,
}

const (
	mccdStyleCart     = "cart"
	mccdStyleStall    = "stall"
	mccdStyleTabletop = "tabletop"

	mccdDefaultStyle  = mccdStyleCart
	mccdDefaultCanopy = true
	mccdDefaultCones  = 6
	mccdDefaultLit    = true
	mccdDefaultSeed   = int64(1)

	mccdMinCones = 0
	mccdMaxCones = 12
)

type mccdOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Canopy bool
	Cones  int
	Lit    bool
	Seed   int64
}

type mccdReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Canopy    bool       `json:"canopy"`
	Cones     int        `json:"cones"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mccdResult struct {
	clikit.Result
	mccdReport
}

func mccdDefaultOptions() mccdOptions {
	return mccdOptions{
		Style:  mccdDefaultStyle,
		Canopy: mccdDefaultCanopy,
		Cones:  mccdDefaultCones,
		Lit:    mccdDefaultLit,
		Seed:   mccdDefaultSeed,
	}
}

func mccdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mccdDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		canopy  bool
		cones   int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "cotton-candy `style`: cart, stall, or tabletop")
	fs.Float64Var(&width, "width", 0, "target overall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "target overall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "target overall `height` in meters (0 uses style default)")
	fs.BoolVar(&canopy, "canopy", defaults.Canopy, "include pastel-striped canopy awning or marquee roof overhang")
	fs.IntVar(&cones, "cones", defaults.Cones, "number of display cotton-candy `cones` or hanging bags (0..12)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "enable warm emissive marquee bulbs and power indicator lights")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for spun-sugar fluff variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cottoncandy takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cottoncandy needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mccdStyleCart, mccdStyleStall, mccdStyleTabletop:
		default:
			return clikit.Usagef("-style must be cart, stall, or tabletop, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 || width > 50) {
			return clikit.Usagef("-width must be finite and in (0, 50], got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 || depth > 50) {
			return clikit.Usagef("-depth must be finite and in (0, 50], got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 || height > 50) {
			return clikit.Usagef("-height must be finite and in (0, 50], got %v", height)
		}
		if cones < mccdMinCones || cones > mccdMaxCones {
			return clikit.Usagef("-cones must be in [%d, %d], got %d", mccdMinCones, mccdMaxCones, cones)
		}

		opts := mccdOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Canopy: canopy,
			Cones:  cones,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mccdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mccdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcottoncandy"},
			mccdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, cones=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Cones, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mccdWriteGLB(outPath string, opts mccdOptions) (mccdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mccdReport{}, errors.New("gen mesh cottoncandy: output path is required")
	}
	built, rep, err := mccdBuildScene(opts)
	if err != nil {
		return mccdReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mccdReport{}, fmt.Errorf("gen mesh cottoncandy: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mccdReport{}, fmt.Errorf("gen mesh cottoncandy: mkdir: %w", err)
	}
	if err := mccdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mccdReport{}, fmt.Errorf("gen mesh cottoncandy: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mccdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mccd-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}

// --- Geometry container and material slots ---

type mccdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mccdSlot struct {
	name        string
	color       [4]float64
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
	sub         *mccdSubmesh
}

type mccdBuilder struct {
	pinkEnamel  *mccdSubmesh
	whiteEnamel *mccdSubmesh
	steel       *mccdSubmesh
	acrylic     *mccdSubmesh
	cottonPink  *mccdSubmesh
	cottonBlue  *mccdSubmesh
	paperCone   *mccdSubmesh
	canopyPink  *mccdSubmesh
	rubber      *mccdSubmesh
	wood        *mccdSubmesh
	chalkboard  *mccdSubmesh
	bulb        *mccdSubmesh
	rng         *rand.Rand
}

func mccdNewBuilder(seed int64) *mccdBuilder {
	return &mccdBuilder{
		pinkEnamel:  &mccdSubmesh{},
		whiteEnamel: &mccdSubmesh{},
		steel:       &mccdSubmesh{},
		acrylic:     &mccdSubmesh{},
		cottonPink:  &mccdSubmesh{},
		cottonBlue:  &mccdSubmesh{},
		paperCone:   &mccdSubmesh{},
		canopyPink:  &mccdSubmesh{},
		rubber:      &mccdSubmesh{},
		wood:        &mccdSubmesh{},
		chalkboard:  &mccdSubmesh{},
		bulb:        &mccdSubmesh{},
		rng:         rand.New(rand.NewSource(seed*7919 + 104729)),
	}
}

func mccdBuildScene(opts mccdOptions) (*scenemodel.Built, mccdReport, error) {
	b := mccdNewBuilder(opts.Seed)

	switch opts.Style {
	case mccdStyleCart:
		mccdBuildCart(b, opts)
	case mccdStyleStall:
		mccdBuildStall(b, opts)
	case mccdStyleTabletop:
		mccdBuildTabletop(b, opts)
	default:
		return nil, mccdReport{}, fmt.Errorf("gen mesh cottoncandy: unsupported style %q", opts.Style)
	}

	bulbColor := [4]float64{0.86, 0.82, 0.74, 1.0}
	bulbEmissive := math3d.Vec3{}
	if opts.Lit {
		bulbColor = [4]float64{1.0, 0.94, 0.74, 1.0}
		bulbEmissive = math3d.Vec3{X: 1.15, Y: 0.92, Z: 0.52}
	}

	slots := []mccdSlot{
		{
			name:      "pastel_pink_enamel",
			color:     [4]float64{0.95, 0.56, 0.72, 1.0},
			roughness: 0.22,
			metallic:  0.10,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.pinkEnamel,
		},
		{
			name:      "white_enamel",
			color:     [4]float64{0.96, 0.95, 0.93, 1.0},
			roughness: 0.24,
			metallic:  0.06,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.whiteEnamel,
		},
		{
			name:      "brushed_steel",
			color:     [4]float64{0.80, 0.83, 0.87, 1.0},
			roughness: 0.24,
			metallic:  0.90,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.steel,
		},
		{
			name:        "acrylic_dome",
			color:       [4]float64{0.88, 0.96, 1.0, 0.28},
			roughness:   0.08,
			metallic:    0.04,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
			sub:         b.acrylic,
		},
		{
			name:      "cotton_pink",
			color:     [4]float64{0.98, 0.68, 0.82, 1.0},
			roughness: 0.94,
			metallic:  0.0,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.cottonPink,
		},
		{
			name:      "cotton_blue",
			color:     [4]float64{0.64, 0.84, 0.98, 1.0},
			roughness: 0.94,
			metallic:  0.0,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.cottonBlue,
		},
		{
			name:      "paper_cone",
			color:     [4]float64{0.93, 0.89, 0.81, 1.0},
			roughness: 0.88,
			metallic:  0.0,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.paperCone,
		},
		{
			name:      "canopy_pink",
			color:     [4]float64{0.92, 0.45, 0.64, 1.0},
			roughness: 0.78,
			metallic:  0.0,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.canopyPink,
		},
		{
			name:      "rubber_tire",
			color:     [4]float64{0.11, 0.12, 0.14, 1.0},
			roughness: 0.86,
			metallic:  0.02,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.rubber,
		},
		{
			name:      "wood_frame",
			color:     [4]float64{0.58, 0.40, 0.24, 1.0},
			roughness: 0.68,
			metallic:  0.02,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.wood,
		},
		{
			name:      "chalkboard",
			color:     [4]float64{0.13, 0.16, 0.15, 1.0},
			roughness: 0.90,
			metallic:  0.02,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.chalkboard,
		},
		{
			name:      "marquee_bulb",
			color:     bulbColor,
			roughness: 0.16,
			metallic:  0.05,
			emissive:  bulbEmissive,
			alphaMode: render3d.AlphaOpaque,
			sub:       b.bulb,
		},
	}

	// Compute raw bounds to apply optional width/depth/height overrides and ground on Y=0.
	rawMin, rawMax := mccdComputeBounds(slots)
	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}

	cx := 0.5 * (rawMin[0] + rawMax[0])
	cz := 0.5 * (rawMin[2] + rawMax[2])
	minY := math.Inf(1)

	for _, sl := range slots {
		for i := range sl.sub.positions {
			p := sl.sub.positions[i]
			x := (float64(p.X) - cx) * sx
			y := float64(p.Y) * sy
			z := (float64(p.Z) - cz) * sz
			sl.sub.positions[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
			if y < minY {
				minY = y
			}
			if sx != 1.0 || sy != 1.0 || sz != 1.0 {
				n := sl.sub.normals[i]
				nx := float64(n.X) / sx
				ny := float64(n.Y) / sy
				nz := float64(n.Z) / sz
				sl.sub.normals[i] = mccdNorm3(nx, ny, nz)
			}
		}
	}

	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.sub.positions {
				sl.sub.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: float32(sl.color[3]),
			},
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
			AlphaMode:   sl.alphaMode,
			DoubleSided: sl.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cotton_candy_" + opts.Style)
	if err := root.AddChild(node); err != nil {
		return nil, mccdReport{}, fmt.Errorf("gen mesh cottoncandy: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cotton_candy_" + opts.Style: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cotton_candy_" + opts.Style,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := mccdComputeBounds(slots)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mccdReport{
		Style:     opts.Style,
		Width:     bMax[0] - bMin[0],
		Depth:     bMax[2] - bMin[2],
		Height:    bMax[1] - bMin[1],
		Canopy:    opts.Canopy,
		Cones:     opts.Cones,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mccdComputeBounds(slots []mccdSlot) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, sl := range slots {
		for _, v := range sl.sub.positions {
			found = true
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
	if !found {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

// --- Style 1: Retro 2-wheeled carnival pastel cotton-candy pushcart ---

func mccdBuildCart(b *mccdBuilder, opts mccdOptions) {
	// Cart chassis & body dimensions.
	bodyW := 1.06
	bodyD := 0.64
	bodyBottom := 0.34
	deckY := 0.90
	bodyH := deckY - bodyBottom

	// Main pastel-pink cabinet body.
	mccdAddBox(b.pinkEnamel, 0, bodyBottom+bodyH*0.5, 0, bodyW, bodyH, bodyD)

	// Crisp white countertop deck with slight overhang and rolled lip.
	mccdAddBox(b.whiteEnamel, 0, deckY+0.025, 0, bodyW+0.08, 0.05, bodyD+0.08)
	// Bottom white baseboard molding.
	mccdAddBox(b.whiteEnamel, 0, bodyBottom+0.025, 0, bodyW+0.04, 0.05, bodyD+0.04)

	// Corner vertical white trim pilasters.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mccdAddBox(b.whiteEnamel, sx*(bodyW*0.5+0.005), bodyBottom+bodyH*0.5, sz*(bodyD*0.5+0.005), 0.045, bodyH, 0.045)
		}
	}

	// Decorative white wainscot panels on front (+Z) and back (-Z).
	for _, sz := range []float64{-1, 1} {
		zPos := sz * (bodyD*0.5 + 0.008)
		mccdAddBox(b.whiteEnamel, -0.25, bodyBottom+bodyH*0.52, zPos, 0.38, bodyH*0.66, 0.016)
		mccdAddBox(b.whiteEnamel, 0.25, bodyBottom+bodyH*0.52, zPos, 0.38, bodyH*0.66, 0.016)
		// Inner pastel pink medallions inside the white wainscot panels.
		mccdAddBox(b.pinkEnamel, -0.25, bodyBottom+bodyH*0.52, zPos+sz*0.008, 0.30, bodyH*0.50, 0.012)
		mccdAddBox(b.pinkEnamel, 0.25, bodyBottom+bodyH*0.52, zPos+sz*0.008, 0.30, bodyH*0.50, 0.012)
	}

	// Rear storage drawer with chrome handle on the -Z face.
	mccdAddBox(b.whiteEnamel, 0, bodyBottom+bodyH*0.74, -bodyD*0.5-0.016, 0.44, 0.14, 0.024)
	mccdAddTube(b.steel, math3d.Vec3{X: -0.07, Y: float32(bodyBottom + bodyH*0.74), Z: float32(-bodyD*0.5 - 0.045)},
		math3d.Vec3{X: 0.07, Y: float32(bodyBottom + bodyH*0.74), Z: float32(-bodyD*0.5 - 0.045)}, 0.008, 10)
	for _, hx := range []float64{-0.06, 0.06} {
		mccdAddTube(b.steel, math3d.Vec3{X: float32(hx), Y: float32(bodyBottom + bodyH*0.74), Z: float32(-bodyD*0.5 - 0.02)},
			math3d.Vec3{X: float32(hx), Y: float32(bodyBottom + bodyH*0.74), Z: float32(-bodyD*0.5 - 0.045)}, 0.007, 8)
	}

	// Undercarriage axle frame & two large spoked bicycle wheels on the left side (x = -0.26).
	wheelR := 0.32
	axleY := wheelR
	wheelX := -0.24
	// Steel undercarriage chassis rails.
	mccdAddBox(b.steel, 0, bodyBottom-0.02, 0, bodyW*0.86, 0.035, bodyD*0.72)
	// Transverse axle shaft.
	mccdAddTube(b.steel, math3d.Vec3{X: float32(wheelX), Y: float32(axleY), Z: float32(-bodyD*0.5 - 0.07)},
		math3d.Vec3{X: float32(wheelX), Y: float32(axleY), Z: float32(bodyD*0.5 + 0.07)}, 0.016, 12)
	// Axle brackets.
	for _, sz := range []float64{-1, 1} {
		mccdAddBox(b.steel, wheelX, (axleY+bodyBottom)*0.5, sz*(bodyD*0.36), 0.05, math.Abs(bodyBottom-axleY)+0.06, 0.04)
		mccdAddSpokedWheel(b, wheelX, axleY, sz*(bodyD*0.5+0.055), wheelR, 12)
	}

	// Front-right stabilizing legs with rubber feet reaching Y=0.
	legX := 0.38
	for _, sz := range []float64{-1, 1} {
		legZ := sz * (bodyD*0.5 - 0.08)
		mccdAddCylinder(b.steel, legX, 0.025, legZ, 0.020, bodyBottom-0.025, 12)
		mccdAddCylinder(b.rubber, legX, 0.0, legZ, 0.030, 0.032, 12)
	}
	// Cross-brace between stabilizing legs.
	mccdAddTube(b.steel, math3d.Vec3{X: float32(legX), Y: 0.14, Z: float32(-(bodyD*0.5 - 0.08))},
		math3d.Vec3{X: float32(legX), Y: 0.14, Z: float32(bodyD*0.5 - 0.08)}, 0.012, 10)

	// Curved tubular push handle on the left (-X) end of the cart.
	handleX0 := -bodyW*0.5 - 0.01
	handleX1 := -bodyW*0.5 - 0.24
	handleY0 := deckY - 0.04
	handleY1 := deckY + 0.12
	for _, sz := range []float64{-1, 1} {
		hz := sz * (bodyD*0.5 - 0.10)
		mccdAddTube(b.steel,
			math3d.Vec3{X: float32(handleX0), Y: float32(handleY0), Z: float32(hz)},
			math3d.Vec3{X: float32(handleX1), Y: float32(handleY1), Z: float32(hz)},
			0.014, 10)
		// Lower support strut.
		mccdAddTube(b.steel,
			math3d.Vec3{X: float32(handleX0), Y: float32(handleY0 - 0.14), Z: float32(hz)},
			math3d.Vec3{X: float32(handleX0 - 0.14), Y: float32(handleY0 + 0.05), Z: float32(hz)},
			0.010, 8)
	}
	// Push crossbar with rubber grip.
	mccdAddTube(b.steel,
		math3d.Vec3{X: float32(handleX1), Y: float32(handleY1), Z: float32(-(bodyD*0.5 - 0.08))},
		math3d.Vec3{X: float32(handleX1), Y: float32(handleY1), Z: float32(bodyD*0.5 - 0.08)},
		0.015, 12)
	mccdAddTube(b.rubber,
		math3d.Vec3{X: float32(handleX1), Y: float32(handleY1), Z: float32(-(bodyD*0.5 - 0.15))},
		math3d.Vec3{X: float32(handleX1), Y: float32(handleY1), Z: float32(bodyD*0.5 - 0.15)},
		0.022, 12)

	// Stainless-steel spinning sugar bowl + chrome spinner head + acrylic bubble dome on deck.
	bowlX := -0.06
	bowlZ := 0.0
	bowlBaseY := deckY + 0.05
	mccdAddSpinningUnit(b, bowlX, bowlBaseY, bowlZ, 0.27, 0.16, true, true)

	// Control bezel on the front-left of the cart deck below the bowl.
	mccdAddControlPanel(b, bowlX, deckY-0.06, bodyD*0.5+0.015, 0.24, 0.10, opts.Lit)

	// Sugar crystal jar & stainless sugar scoop on the right deck prep space.
	jarX := 0.34
	jarZ := -0.14
	mccdAddCylinder(b.cottonPink, jarX, bowlBaseY+0.012, jarZ, 0.052, 0.11, 16)
	mccdAddCylinder(b.acrylic, jarX, bowlBaseY, jarZ, 0.060, 0.15, 18)
	mccdAddCylinder(b.steel, jarX, bowlBaseY+0.15, jarZ, 0.063, 0.022, 18)
	mccdAddSphere(b.steel, jarX, bowlBaseY+0.18, jarZ, 0.016, 10, 8)
	// Sugar scoop resting next to the jar.
	mccdAddScoop(b, 0.35, bowlBaseY+0.012, 0.12)

	// Side cone-display rack mounted to the right (+X) side of the cart holding fluffy pink & blue cones.
	rackX := bodyW*0.5 + 0.13
	rackY := deckY - 0.02
	mccdAddBox(b.whiteEnamel, rackX, rackY, 0, 0.22, 0.028, bodyD*0.86)
	// Chrome brackets supporting the side rack.
	for _, sz := range []float64{-1, 1} {
		bz := sz * (bodyD * 0.32)
		mccdAddTube(b.steel,
			math3d.Vec3{X: float32(bodyW * 0.5), Y: float32(rackY - 0.16), Z: float32(bz)},
			math3d.Vec3{X: float32(rackX + 0.08), Y: float32(rackY - 0.01), Z: float32(bz)},
			0.010, 8)
	}
	// Chrome guard rail around side rack.
	mccdAddTube(b.steel,
		math3d.Vec3{X: float32(rackX + 0.10), Y: float32(rackY + 0.06), Z: float32(-bodyD * 0.40)},
		math3d.Vec3{X: float32(rackX + 0.10), Y: float32(rackY + 0.06), Z: float32(bodyD * 0.40)},
		0.007, 8)

	// Place cotton-candy cones on the side rack (up to 6 on side rack, remainder along rear deck rail).
	for i := 0; i < opts.Cones; i++ {
		isPink := i%2 == 0
		if i < 6 {
			row := i % 3
			col := i / 3
			cz := -0.18 + float64(row)*0.18
			cx := rackX - 0.04 + float64(col)*0.09
			mccdAddCottonCandyCone(b, cx, rackY+0.015, cz, 0.22, 0.095, isPink)
		} else {
			idx := i - 6
			cx := -0.36 + float64(idx)*0.145
			cz := -bodyD*0.5 + 0.07
			mccdAddCottonCandyCone(b, cx, bowlBaseY, cz, 0.21, 0.088, isPink)
		}
	}

	// Striped carnival canopy awning on 4 corner poles.
	if opts.Canopy {
		poleH := 1.02
		eaveY := deckY + 0.05 + poleH
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				px := sx * (bodyW*0.5 - 0.02)
				pz := sz * (bodyD*0.5 - 0.02)
				mccdAddCylinder(b.whiteEnamel, px, deckY+0.05, pz, 0.018, poleH, 12)
				mccdAddCylinder(b.steel, px, deckY+0.05, pz, 0.024, 0.04, 12)
			}
		}
		mccdAddStripedCanopy(b, 0.05, eaveY, 0, bodyW+0.34, bodyD+0.26, 0.28, 9, opts.Lit)
	}
}

// --- Style 2: Fairground wooden candy-floss concession stall ---

func mccdBuildStall(b *mccdBuilder, opts mccdOptions) {
	stallW := 2.30
	stallD := 1.24
	counterH := 0.94
	postH := 2.12

	// Wooden platform floor base.
	mccdAddBox(b.wood, 0, 0.03, 0, stallW+0.08, 0.06, stallD+0.08)

	// Counter walls (front, left, right, lower back) with pastel-pink & white beadboard look.
	wallT := 0.08
	// Front counter wall.
	mccdAddBox(b.pinkEnamel, 0, 0.06+(counterH-0.06)*0.5, stallD*0.5-wallT*0.5, stallW-0.04, counterH-0.06, wallT)
	// Vertical white beadboard stripes along the front wall.
	stripeCount := 9
	for i := 0; i < stripeCount; i++ {
		if i%2 == 1 {
			continue
		}
		fx := -stallW*0.44 + (stallW*0.88)*float64(i)/float64(stripeCount-1)
		mccdAddBox(b.whiteEnamel, fx, 0.06+(counterH-0.06)*0.5, stallD*0.5+0.004, 0.11, counterH-0.14, 0.016)
	}
	// Left and right side counter walls.
	for _, sx := range []float64{-1, 1} {
		mccdAddBox(b.pinkEnamel, sx*(stallW*0.5-wallT*0.5), 0.06+(counterH-0.06)*0.5, 0, wallT, counterH-0.06, stallD-0.04)
		mccdAddBox(b.whiteEnamel, sx*(stallW*0.5+0.004), 0.06+(counterH-0.06)*0.5, 0, 0.016, counterH-0.18, stallD*0.66)
	}
	// Back counter wall (full height wooden backdrop).
	mccdAddBox(b.wood, 0, postH*0.5, -stallD*0.5+wallT*0.5, stallW-0.04, postH, wallT)
	mccdAddBox(b.whiteEnamel, 0, counterH+0.55, -stallD*0.5+wallT+0.01, stallW-0.28, 0.90, 0.02)

	// Countertop serving surface & front customer ledge.
	mccdAddBox(b.whiteEnamel, 0, counterH+0.03, 0.06, stallW+0.16, 0.06, stallD*0.64)
	mccdAddBox(b.wood, 0, counterH+0.03, -stallD*0.26, stallW-0.08, 0.05, stallD*0.42)

	// Four sturdy corner wooden posts rising to the marquee header.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (stallW*0.5 - 0.06)
			pz := sz * (stallD*0.5 - 0.06)
			mccdAddBox(b.wood, px, postH*0.5+0.03, pz, 0.09, postH, 0.09)
		}
	}

	// Glowing marquee header fascia across the top front.
	marqueeY := postH + 0.16
	marqueeH := 0.34
	mccdAddBox(b.pinkEnamel, 0, marqueeY, stallD*0.5-0.04, stallW+0.12, marqueeH, 0.10)
	mccdAddBox(b.whiteEnamel, 0, marqueeY, stallD*0.5+0.015, stallW-0.06, marqueeH-0.08, 0.025)
	// Raised decorative pink center crest on the marquee.
	mccdAddBox(b.pinkEnamel, 0, marqueeY, stallD*0.5+0.032, 0.86, marqueeH-0.15, 0.018)
	// Perimeter marquee bulbs along top and bottom of the header sign.
	bulbCount := 13
	for i := 0; i < bulbCount; i++ {
		bx := -stallW*0.48 + stallW*0.96*float64(i)/float64(bulbCount-1)
		mccdAddSphere(b.bulb, bx, marqueeY+marqueeH*0.40, stallD*0.5+0.042, 0.020, 10, 8)
		mccdAddSphere(b.bulb, bx, marqueeY-marqueeH*0.40, stallD*0.5+0.042, 0.020, 10, 8)
	}
	// Side marquee bulbs.
	for _, sx := range []float64{-1, 1} {
		mccdAddSphere(b.bulb, sx*(stallW*0.48), marqueeY, stallD*0.5+0.042, 0.020, 10, 8)
	}

	// Striped canopy roof overhang when canopy is enabled.
	if opts.Canopy {
		mccdAddStripedCanopy(b, 0, postH+0.32, 0.04, stallW+0.36, stallD+0.42, 0.32, 13, false)
	} else {
		// Flat weather cap roof when canopy is disabled.
		mccdAddBox(b.wood, 0, postH+0.34, 0, stallW+0.12, 0.05, stallD+0.12)
	}

	// Twin spinning bowls on the main serving counter (left pink, right baby-blue).
	counterTopY := counterH + 0.06
	mccdAddSpinningUnit(b, -0.44, counterTopY, 0.12, 0.25, 0.15, true, true)
	mccdAddSpinningUnit(b, 0.44, counterTopY, 0.12, 0.25, 0.15, false, true)

	// Control panels for each twin unit.
	mccdAddControlPanel(b, -0.44, counterTopY-0.12, stallD*0.5+0.015, 0.22, 0.09, opts.Lit)
	mccdAddControlPanel(b, 0.44, counterTopY-0.12, stallD*0.5+0.015, 0.22, 0.09, opts.Lit)

	// Paper cone stacks & sugar scoop on the center counter between the two bowls.
	for i := 0; i < 4; i++ {
		mccdAddCone(b.paperCone, 0.0, counterTopY+float64(i)*0.016, 0.18, 0.022, 0.004, 0.16, 12)
	}
	mccdAddScoop(b, 0.0, counterTopY+0.012, -0.06)

	// Overhead chrome display rail with hanging bagged cotton-candy clouds.
	railY := postH - 0.10
	railZ := stallD*0.5 - 0.18
	mccdAddTube(b.steel,
		math3d.Vec3{X: float32(-stallW*0.5 + 0.10), Y: float32(railY), Z: float32(railZ)},
		math3d.Vec3{X: float32(stallW*0.5 - 0.10), Y: float32(railY), Z: float32(railZ)},
		0.012, 10)

	if opts.Cones > 0 {
		hangCount := opts.Cones
		if hangCount > 8 {
			hangCount = 8
		}
		for i := 0; i < hangCount; i++ {
			t := 0.5
			if hangCount > 1 {
				t = float64(i) / float64(hangCount-1)
			}
			hx := -stallW*0.38 + stallW*0.76*t
			isPink := i%2 == 0
			mccdAddHangingBag(b, hx, railY, railZ, isPink)
		}
		// Any extra cones beyond 8 stand on the back shelf.
		for i := hangCount; i < opts.Cones; i++ {
			idx := i - hangCount
			cx := -0.45 + float64(idx)*0.26
			mccdAddCottonCandyCone(b, cx, counterTopY, -0.34, 0.22, 0.095, i%2 == 0)
		}
	}

	// Chalkboard menu mounted on the right front post.
	cbX := stallW*0.5 - 0.02
	cbY := counterH + 0.54
	cbZ := stallD*0.5 - 0.04
	mccdAddBox(b.wood, cbX+0.06, cbY, cbZ, 0.036, 0.52, 0.38)
	mccdAddBox(b.chalkboard, cbX+0.072, cbY, cbZ, 0.020, 0.44, 0.30)
	// Chalk ledge at bottom of board.
	mccdAddBox(b.wood, cbX+0.088, cbY-0.24, cbZ, 0.045, 0.022, 0.34)
	// Tiny white chalk stick on the ledge.
	mccdAddTube(b.whiteEnamel,
		math3d.Vec3{X: float32(cbX + 0.092), Y: float32(cbY - 0.22), Z: float32(cbZ - 0.04)},
		math3d.Vec3{X: float32(cbX + 0.092), Y: float32(cbY - 0.22), Z: float32(cbZ + 0.04)},
		0.006, 8)
}

// --- Style 3: Compact countertop pink-enamel commercial spinner machine ---

func mccdBuildTabletop(b *mccdBuilder, opts mccdOptions) {
	baseW := 0.34
	baseD := 0.34
	baseH := 0.22
	footH := 0.028

	// Four rubber anti-vibration feet at Y=0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mccdAddCylinder(b.rubber, sx*(baseW*0.38), 0, sz*(baseD*0.38), 0.024, footH, 12)
		}
	}

	// Compact pink-enamel commercial motor housing.
	mccdAddBox(b.pinkEnamel, 0, footH+baseH*0.5, 0, baseW, baseH, baseD)
	// White top collar plate & bottom trim rim.
	mccdAddBox(b.whiteEnamel, 0, footH+baseH+0.012, 0, baseW+0.02, 0.024, baseD+0.02)
	mccdAddBox(b.whiteEnamel, 0, footH+0.012, 0, baseW+0.02, 0.024, baseD+0.02)

	// Side ventilation louvers and chrome side carry handles.
	for _, sx := range []float64{-1, 1} {
		for row := 0; row < 4; row++ {
			ly := footH + 0.055 + float64(row)*0.028
			mccdAddBox(b.steel, sx*(baseW*0.5+0.004), ly, 0, 0.010, 0.010, baseD*0.55)
		}
		// Chrome U-handle on each side.
		hx := sx * (baseW*0.5 + 0.032)
		hy := footH + baseH*0.72
		mccdAddTube(b.steel, math3d.Vec3{X: float32(hx), Y: float32(hy), Z: -0.055}, math3d.Vec3{X: float32(hx), Y: float32(hy), Z: 0.055}, 0.007, 10)
		for _, sz := range []float64{-0.055, 0.055} {
			mccdAddTube(b.steel, math3d.Vec3{X: float32(sx * baseW * 0.5), Y: float32(hy), Z: float32(sz)}, math3d.Vec3{X: float32(hx), Y: float32(hy), Z: float32(sz)}, 0.006, 8)
		}
	}

	// Front control bezel with toggle switches, rotary knob, volt meter, and pilot light.
	mccdAddControlPanel(b, 0, footH+baseH*0.50, baseD*0.5+0.008, baseW*0.78, baseH*0.56, opts.Lit)

	// Large stainless-steel pan, central spinner head, and acrylic bubble dome on top.
	panBaseY := footH + baseH + 0.024
	mccdAddSpinningUnit(b, 0, panBaseY, 0, 0.26, 0.145, true, true)

	// Side countertop accessories: nested paper cone stack, stainless sugar scoop, and mini cone stand.
	trayX := 0.34
	mccdAddBox(b.whiteEnamel, trayX, 0.010, 0.0, 0.16, 0.020, 0.34)
	// Nested paper cone stack lying slightly angled on the front of the tray.
	for i := 0; i < 5; i++ {
		mccdAddCone(b.paperCone, trayX, 0.022+float64(i)*0.014, 0.10, 0.020, 0.004, 0.14, 12)
	}
	// Stainless scoop beside the cone stack.
	mccdAddScoop(b, trayX, 0.026, -0.02)

	// Standing finished cones on a mini countertop stand (up to 4 cones on tabletop).
	standCones := opts.Cones
	if standCones > 4 {
		standCones = 4
	}
	if standCones > 0 {
		for i := 0; i < standCones; i++ {
			col := i % 2
			row := i / 2
			cx := -0.34 - float64(col)*0.09
			cz := -0.07 + float64(row)*0.14
			// Small weighted stand foot.
			mccdAddCylinder(b.steel, cx, 0, cz, 0.032, 0.014, 12)
			mccdAddCottonCandyCone(b, cx, 0.014, cz, 0.20, 0.082, i%2 == 0)
		}
	}
}

// --- Shared carnival cotton-candy sub-assemblies ---

func mccdAddSpinningUnit(b *mccdBuilder, cx, baseY, cz, bowlR, bowlH float64, pinkFloss, withDome bool) {
	// Rubber shock mounts between deck and stainless bowl.
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		mccdAddCylinder(b.rubber, cx+math.Cos(a)*bowlR*0.42, baseY, cz+math.Sin(a)*bowlR*0.42, 0.018, 0.016, 10)
	}

	// Lathe-revolved curved stainless-steel spinning sugar bowl with rolled top lip.
	bowlProfile := [][2]float64{
		{0.0, 0.012},
		{bowlR * 0.56, 0.012},
		{bowlR * 0.78, bowlH * 0.20},
		{bowlR * 0.94, bowlH * 0.56},
		{bowlR * 1.00, bowlH * 0.88},
		{bowlR * 1.04, bowlH * 0.98},
		{bowlR * 1.00, bowlH * 1.03},
		{bowlR * 0.93, bowlH * 0.96},
		{bowlR * 0.88, bowlH * 0.58},
		{bowlR * 0.72, bowlH * 0.24},
		{bowlR * 0.52, 0.026},
		{0.0, 0.026},
	}
	mccdAddLathe(b.steel, cx, baseY, cz, bowlProfile, 32)

	// Central chrome spinner head with motor shaft, ribbed heating drum, and sugar chute cap.
	headR := bowlR * 0.24
	headY := baseY + 0.026
	mccdAddCylinder(b.steel, cx, headY, cz, headR*0.45, 0.035, 16)
	mccdAddCylinder(b.steel, cx, headY+0.032, cz, headR, 0.068, 22)
	// Ribbed heat-band collar around spinner head.
	mccdAddTorus(b.pinkEnamel, cx, headY+0.066, cz, headR+0.004, 0.008, 22, 10)
	// Top funnel cap with central sugar inlet.
	mccdAddCone(b.steel, cx, headY+0.100, cz, headR*0.95, headR*0.52, 0.024, 20)
	mccdAddCylinder(b.rubber, cx, headY+0.122, cz, headR*0.36, 0.008, 16)

	// Swirling freshly spun floss cloud inside the bowl.
	flossSub := b.cottonPink
	if !pinkFloss {
		flossSub = b.cottonBlue
	}
	mccdAddTorus(flossSub, cx, baseY+bowlH*0.56, cz, bowlR*0.54, bowlR*0.18, 22, 12)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + b.rng.Float64()*0.35
		r := bowlR * (0.48 + b.rng.Float64()*0.14)
		pr := bowlR * (0.14 + b.rng.Float64()*0.05)
		mccdAddSphere(flossSub, cx+math.Cos(ang)*r, baseY+bowlH*0.62+b.rng.Float64()*0.02, cz+math.Sin(ang)*r, pr, 10, 8)
	}

	// Clear acrylic bubble dome guard with a front serving cutout (+Z).
	if withDome {
		domeR := bowlR * 0.99
		domeBaseY := baseY + bowlH*0.96
		mccdAddBubbleDome(b.acrylic, cx, domeBaseY, cz, domeR, 28, 14)
		// White/chrome snap-on clips securing the dome to the bowl rim.
		for _, ang := range []float64{-math.Pi * 0.85, -math.Pi * 0.5, -math.Pi * 0.15, math.Pi * 0.15, math.Pi * 0.85} {
			mccdAddBox(b.whiteEnamel, cx+math.Cos(ang)*domeR, domeBaseY, cz+math.Sin(ang)*domeR, 0.024, 0.026, 0.024)
		}
	}
}

func mccdAddControlPanel(b *mccdBuilder, cx, cy, cz, w, h float64, lit bool) {
	// Recessed white enamel faceplate.
	mccdAddBox(b.whiteEnamel, cx, cy, cz, w, h, 0.016)
	// Two metallic toggle switches on the left.
	for i := 0; i < 2; i++ {
		sx := cx - w*0.30 + float64(i)*w*0.14
		mccdAddCylinder(b.steel, sx, cy-0.008, cz+0.010, 0.009, 0.012, 10)
		mccdAddTube(b.steel,
			math3d.Vec3{X: float32(sx), Y: float32(cy), Z: float32(cz + 0.012)},
			math3d.Vec3{X: float32(sx), Y: float32(cy + 0.018), Z: float32(cz + 0.028)},
			0.004, 8)
	}
	// Analog voltage dial bezel in the center.
	mccdAddCylinder(b.steel, cx+w*0.04, cy, cz+0.008, h*0.28, 0.012, 16)
	// Rotary temperature control knob on the right.
	mccdAddCylinder(b.rubber, cx+w*0.26, cy, cz+0.012, h*0.20, 0.020, 14)
	// Glowing power indicator lamp.
	bulbSub := b.bulb
	if !lit {
		bulbSub = b.pinkEnamel
	}
	mccdAddSphere(bulbSub, cx+w*0.38, cy+h*0.18, cz+0.014, 0.009, 10, 8)
}

func mccdAddSpokedWheel(b *mccdBuilder, cx, cy, cz, radius float64, spokes int) {
	// Tire and rim lie in the XY plane (wheel axle along Z).
	mccdAddTorusZ(b.rubber, cx, cy, cz, radius-0.022, 0.022, 28, 12)
	mccdAddTorusZ(b.steel, cx, cy, cz, radius-0.044, 0.011, 28, 10)
	// Central hub along Z.
	mccdAddTube(b.steel,
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz - 0.028)},
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz + 0.028)},
		0.030, 14)
	mccdAddTube(b.pinkEnamel,
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz - 0.032)},
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz + 0.032)},
		0.018, 12)
	// Radial spokes.
	rimInner := radius - 0.046
	for i := 0; i < spokes; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		x1 := cx + math.Cos(ang)*rimInner
		y1 := cy + math.Sin(ang)*rimInner
		mccdAddTube(b.steel,
			math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)},
			math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(cz)},
			0.0045, 6)
	}
}

func mccdAddCottonCandyCone(b *mccdBuilder, cx, baseY, cz, coneH, puffR float64, isPink bool) {
	// Paper cone pointing down (narrow bottom, slightly wider top).
	mccdAddCone(b.paperCone, cx, baseY, cz, 0.007, 0.022, coneH, 12)

	// Multi-lobe fluffy matte cotton-candy cloud perched on top of the paper cone.
	flossSub := b.cottonPink
	if !isPink {
		flossSub = b.cottonBlue
	}
	puffY := baseY + coneH + puffR*0.62
	// Core elongated puff.
	mccdAddEllipsoid(flossSub, cx, puffY, cz, puffR*0.92, puffR*1.12, puffR*0.92, 12, 10)
	// Surrounding irregular spun-sugar lobes.
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + b.rng.Float64()*0.4
		dx := math.Cos(ang) * puffR * (0.42 + b.rng.Float64()*0.18)
		dz := math.Sin(ang) * puffR * (0.42 + b.rng.Float64()*0.18)
		dy := (b.rng.Float64() - 0.35) * puffR * 0.65
		r := puffR * (0.48 + b.rng.Float64()*0.18)
		mccdAddSphere(flossSub, cx+dx, puffY+dy, cz+dz, r, 10, 8)
	}
	// Top crown puff.
	mccdAddSphere(flossSub, cx, puffY+puffR*0.78, cz, puffR*0.58, 10, 8)
}

func mccdAddHangingBag(b *mccdBuilder, cx, railY, cz float64, isPink bool) {
	// Wire hook from overhead rail.
	mccdAddTube(b.steel,
		math3d.Vec3{X: float32(cx), Y: float32(railY), Z: float32(cz)},
		math3d.Vec3{X: float32(cx), Y: float32(railY - 0.06), Z: float32(cz)},
		0.004, 6)
	// Twist tie neck.
	mccdAddCylinder(b.whiteEnamel, cx, railY-0.085, cz, 0.016, 0.024, 10)
	// Fluffy cotton-candy cloud inside the clear bag.
	flossSub := b.cottonPink
	if !isPink {
		flossSub = b.cottonBlue
	}
	cloudY := railY - 0.21
	mccdAddEllipsoid(flossSub, cx, cloudY, cz, 0.072, 0.095, 0.068, 12, 10)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + b.rng.Float64()*0.3
		mccdAddSphere(flossSub, cx+math.Cos(ang)*0.036, cloudY+(b.rng.Float64()-0.5)*0.05, cz+math.Sin(ang)*0.036, 0.046, 8, 6)
	}
	// Clear translucent plastic bag envelope around the cloud.
	mccdAddEllipsoid(b.acrylic, cx, cloudY+0.005, cz, 0.084, 0.115, 0.080, 14, 10)
}

func mccdAddScoop(b *mccdBuilder, cx, y, cz float64) {
	// Stainless steel cylindrical handle + rounded scoop cup.
	mccdAddTube(b.steel,
		math3d.Vec3{X: float32(cx - 0.06), Y: float32(y + 0.008), Z: float32(cz)},
		math3d.Vec3{X: float32(cx + 0.01), Y: float32(y + 0.008), Z: float32(cz)},
		0.006, 8)
	mccdAddEllipsoid(b.steel, cx+0.042, y+0.012, cz, 0.036, 0.014, 0.022, 12, 8)
}

func mccdAddStripedCanopy(b *mccdBuilder, cx, eaveY, cz, width, depth, peakH float64, stripes int, withBulbs bool) {
	if stripes < 3 {
		stripes = 3
	}
	stripeW := width / float64(stripes)
	halfD := depth * 0.5
	valanceH := 0.11

	for i := 0; i < stripes; i++ {
		sx := cx - width*0.5 + (float64(i)+0.5)*stripeW
		sub := b.canopyPink
		if i%2 == 1 {
			sub = b.whiteEnamel
		}
		// Front sloped roof panel (+Z slope from ridge to front eave).
		mccdAddSlopedPanel(sub, sx, eaveY+peakH, cz, sx, eaveY, cz+halfD, stripeW+0.002, 0.022)
		// Rear sloped roof panel (-Z slope from ridge to rear eave).
		mccdAddSlopedPanel(sub, sx, eaveY+peakH, cz, sx, eaveY, cz-halfD, stripeW+0.002, 0.022)
		// Front and rear scalloped valance tabs.
		mccdAddBox(sub, sx, eaveY-valanceH*0.42, cz+halfD, stripeW*0.96, valanceH*0.85, 0.016)
		mccdAddCylinder(sub, sx, eaveY-valanceH*0.84, cz+halfD, stripeW*0.42, 0.016, 10)
		mccdAddBox(sub, sx, eaveY-valanceH*0.42, cz-halfD, stripeW*0.96, valanceH*0.85, 0.016)
	}

	// Left and right gable end fascia triangles/bars and side valances.
	for _, side := range []float64{-1, 1} {
		gx := cx + side*width*0.5
		mccdAddBox(b.whiteEnamel, gx, eaveY-valanceH*0.42, cz, 0.018, valanceH*0.85, depth)
		mccdAddBox(b.whiteEnamel, gx, eaveY+peakH*0.40, cz, 0.022, peakH*0.72, depth*0.55)
	}
	// Ridge cap bar.
	mccdAddBox(b.whiteEnamel, cx, eaveY+peakH+0.012, cz, width+0.03, 0.028, 0.045)

	// Warm carnival string bulbs along the front eave.
	if withBulbs {
		bulbCount := stripes
		for i := 0; i < bulbCount; i++ {
			bx := cx - width*0.45 + width*0.90*float64(i)/float64(bulbCount-1)
			mccdAddSphere(b.bulb, bx, eaveY-valanceH*0.25, cz+halfD+0.020, 0.016, 10, 8)
		}
	}
}

// --- Low-level procedural mesh primitives ---

func mccdNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func mccdPushQuad(s *mccdSubmesh, p0, p1, p2, p3 math3d.Vec3, n math3d.Vec3, u0, v0, u1, v1 float32) {
	base := uint32(len(s.positions))
	s.positions = append(s.positions, p0, p1, p2, p3)
	s.normals = append(s.normals, n, n, n, n)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: u0, Y: v0},
		math3d.Vec2{X: u1, Y: v0},
		math3d.Vec2{X: u1, Y: v1},
		math3d.Vec2{X: u0, Y: v1},
	)
	s.indices = append(s.indices, base, base+1, base+2, base, base+2, base+3)
}

func mccdAddBox(s *mccdSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := float32(cx-hx), float32(cx+hx)
	y0, y1 := float32(cy-hy), float32(cy+hy)
	z0, z1 := float32(cz-hz), float32(cz+hz)

	// +Z front
	mccdPushQuad(s,
		math3d.Vec3{X: x0, Y: y0, Z: z1}, math3d.Vec3{X: x1, Y: y0, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z1}, math3d.Vec3{X: x0, Y: y1, Z: z1},
		math3d.Vec3{Z: 1}, 0, 0, 1, 1)
	// -Z back
	mccdPushQuad(s,
		math3d.Vec3{X: x1, Y: y0, Z: z0}, math3d.Vec3{X: x0, Y: y0, Z: z0},
		math3d.Vec3{X: x0, Y: y1, Z: z0}, math3d.Vec3{X: x1, Y: y1, Z: z0},
		math3d.Vec3{Z: -1}, 0, 0, 1, 1)
	// +X right
	mccdPushQuad(s,
		math3d.Vec3{X: x1, Y: y0, Z: z1}, math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y1, Z: z0}, math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: 1}, 0, 0, 1, 1)
	// -X left
	mccdPushQuad(s,
		math3d.Vec3{X: x0, Y: y0, Z: z0}, math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{X: x0, Y: y1, Z: z1}, math3d.Vec3{X: x0, Y: y1, Z: z0},
		math3d.Vec3{X: -1}, 0, 0, 1, 1)
	// +Y top
	mccdPushQuad(s,
		math3d.Vec3{X: x0, Y: y1, Z: z1}, math3d.Vec3{X: x1, Y: y1, Z: z1},
		math3d.Vec3{X: x1, Y: y1, Z: z0}, math3d.Vec3{X: x0, Y: y1, Z: z0},
		math3d.Vec3{Y: 1}, 0, 0, 1, 1)
	// -Y bottom
	mccdPushQuad(s,
		math3d.Vec3{X: x0, Y: y0, Z: z0}, math3d.Vec3{X: x1, Y: y0, Z: z0},
		math3d.Vec3{X: x1, Y: y0, Z: z1}, math3d.Vec3{X: x0, Y: y0, Z: z1},
		math3d.Vec3{Y: -1}, 0, 0, 1, 1)
}

func mccdAddSlopedPanel(s *mccdSubmesh, x0, y0, z0, x1, y1, z1, width, thickness float64) {
	// Builds an inclined rectangular slab connecting (x0,y0,z0) ridge to (x1,y1,z1) eave along Z, spanning width along X.
	dy := y1 - y0
	dz := z1 - z0
	slopeLen := math.Sqrt(dy*dy + dz*dz)
	if slopeLen < 1e-6 {
		return
	}
	// Upward surface normal perpendicular to (0, dy, dz) in YZ plane.
	ny := math.Abs(dz) / slopeLen
	nz := -dy / slopeLen
	if dz < 0 {
		nz = -nz
	}
	nUp := mccdNorm3(0, ny, nz)
	nDown := math3d.Vec3{X: -nUp.X, Y: -nUp.Y, Z: -nUp.Z}
	ht := thickness * 0.5
	hw := width * 0.5
	cx := 0.5 * (x0 + x1)

	offY := float64(nUp.Y) * ht
	offZ := float64(nUp.Z) * ht

	// Top face corners.
	tl := math3d.Vec3{X: float32(cx - hw), Y: float32(y0 + offY), Z: float32(z0 + offZ)}
	tr := math3d.Vec3{X: float32(cx + hw), Y: float32(y0 + offY), Z: float32(z0 + offZ)}
	br := math3d.Vec3{X: float32(cx + hw), Y: float32(y1 + offY), Z: float32(z1 + offZ)}
	bl := math3d.Vec3{X: float32(cx - hw), Y: float32(y1 + offY), Z: float32(z1 + offZ)}

	// Bottom face corners.
	btl := math3d.Vec3{X: float32(cx - hw), Y: float32(y0 - offY), Z: float32(z0 - offZ)}
	btr := math3d.Vec3{X: float32(cx + hw), Y: float32(y0 - offY), Z: float32(z0 - offZ)}
	bbr := math3d.Vec3{X: float32(cx + hw), Y: float32(y1 - offY), Z: float32(z1 - offZ)}
	bbl := math3d.Vec3{X: float32(cx - hw), Y: float32(y1 - offY), Z: float32(z1 - offZ)}

	if dz >= 0 {
		mccdPushQuad(s, bl, br, tr, tl, nUp, 0, 0, 1, 1)
		mccdPushQuad(s, btl, btr, bbr, bbl, nDown, 0, 0, 1, 1)
	} else {
		mccdPushQuad(s, tl, tr, br, bl, nUp, 0, 0, 1, 1)
		mccdPushQuad(s, bbl, bbr, btr, btl, nDown, 0, 0, 1, 1)
	}
	// Side and eave caps.
	eaveN := mccdNorm3(0, dy, dz)
	mccdPushQuad(s, bbl, bbr, br, bl, eaveN, 0, 0, 1, 1)
	mccdPushQuad(s, btr, btl, tl, tr, math3d.Vec3{X: -eaveN.X, Y: -eaveN.Y, Z: -eaveN.Z}, 0, 0, 1, 1)
	mccdPushQuad(s, bbr, btr, tr, br, math3d.Vec3{X: 1}, 0, 0, 1, 1)
	mccdPushQuad(s, btl, bbl, bl, tl, math3d.Vec3{X: -1}, 0, 0, 1, 1)
}

func mccdAddCylinder(s *mccdSubmesh, cx, baseY, cz, radius, height float64, segs int) {
	mccdAddCone(s, cx, baseY, cz, radius, radius, height, segs)
}

func mccdAddCone(s *mccdSubmesh, cx, baseY, cz, rBot, rTop, height float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	y0 := baseY
	y1 := baseY + height
	slopeY := (rBot - rTop) / math.Max(height, 1e-6)

	// Side wall.
	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mccdNorm3(ca, slopeY, sa)
		s.positions = append(s.positions,
			math3d.Vec3{X: float32(cx + ca*rBot), Y: float32(y0), Z: float32(cz + sa*rBot)},
			math3d.Vec3{X: float32(cx + ca*rTop), Y: float32(y1), Z: float32(cz + sa*rTop)},
		)
		s.normals = append(s.normals, n, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: 0}, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}

	// Bottom cap (-Y).
	if rBot > 1e-6 {
		cIdx := uint32(len(s.positions))
		s.positions = append(s.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		s.normals = append(s.normals, math3d.Vec3{Y: -1})
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, math3d.Vec3{X: float32(cx + ca*rBot), Y: float32(y0), Z: float32(cz + sa*rBot)})
			s.normals = append(s.normals, math3d.Vec3{Y: -1})
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+1+uint32(i), cIdx+2+uint32(i))
		}
	}

	// Top cap (+Y).
	if rTop > 1e-6 {
		cIdx := uint32(len(s.positions))
		s.positions = append(s.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		s.normals = append(s.normals, math3d.Vec3{Y: 1})
		s.uvs = append(s.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, math3d.Vec3{X: float32(cx + ca*rTop), Y: float32(y1), Z: float32(cz + sa*rTop)})
			s.normals = append(s.normals, math3d.Vec3{Y: 1})
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, cIdx+2+uint32(i), cIdx+1+uint32(i))
		}
	}
}

func mccdAddSphere(s *mccdSubmesh, cx, cy, cz, r float64, segs, rings int) {
	mccdAddEllipsoid(s, cx, cy, cz, r, r, r, segs, rings)
}

func mccdAddEllipsoid(s *mccdSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	base := uint32(len(s.positions))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			x := sp * ct
			y := cp
			z := sp * st
			s.positions = append(s.positions, math3d.Vec3{
				X: float32(cx + x*rx),
				Y: float32(cy + y*ry),
				Z: float32(cz + z*rz),
			})
			s.normals = append(s.normals, mccdNorm3(x/rx, y/ry, z/rz))
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + stride
			c := b + 1
			d := a + 1
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
}

func mccdAddTorus(s *mccdSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	base := uint32(len(s.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			s.positions = append(s.positions, math3d.Vec3{
				X: float32(cx + r*ct),
				Y: float32(cy + minorR*sp),
				Z: float32(cz + r*st),
			})
			s.normals = append(s.normals, mccdNorm3(cp*ct, sp, cp*st))
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			s.indices = append(s.indices, a, c, b, a, d, c)
		}
	}
}

func mccdAddTorusZ(s *mccdSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	// Torus whose axis is along Z (wheel lies in XY plane).
	base := uint32(len(s.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			s.positions = append(s.positions, math3d.Vec3{
				X: float32(cx + r*ct),
				Y: float32(cy + r*st),
				Z: float32(cz + minorR*sp),
			})
			s.normals = append(s.normals, mccdNorm3(cp*ct, cp*st, sp))
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			s.indices = append(s.indices, a, b, c, a, c, d)
		}
	}
}

func mccdAddLathe(s *mccdSubmesh, cx, baseY, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	// Precompute 2D profile normals.
	pNorms := make([][2]float64, len(profile))
	for k := range profile {
		var dr, dy float64
		if k == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if k == len(profile)-1 {
			dr = profile[k][0] - profile[k-1][0]
			dy = profile[k][1] - profile[k-1][1]
		} else {
			dr = profile[k+1][0] - profile[k-1][0]
			dy = profile[k+1][1] - profile[k-1][1]
		}
		// Outward normal for CCW profile going upward on the outside.
		nr := dy
		ny := -dr
		l := math.Sqrt(nr*nr + ny*ny)
		if l < 1e-12 {
			pNorms[k] = [2]float64{0, 1}
		} else {
			pNorms[k] = [2]float64{nr / l, ny / l}
		}
	}

	base := uint32(len(s.positions))
	for k, pt := range profile {
		v := float64(k) / float64(len(profile)-1)
		r := pt[0]
		y := baseY + pt[1]
		nr, ny := pNorms[k][0], pNorms[k][1]
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.positions = append(s.positions, math3d.Vec3{
				X: float32(cx + r*ca),
				Y: float32(y),
				Z: float32(cz + r*sa),
			})
			s.normals = append(s.normals, mccdNorm3(nr*ca, ny, nr*sa))
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for k := 0; k < len(profile)-1; k++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(k)*stride + uint32(i)
			b := a + stride
			c := b + 1
			d := a + 1
			s.indices = append(s.indices, a, c, d, a, b, c)
		}
	}
}

func mccdAddBubbleDome(s *mccdSubmesh, cx, baseY, cz, r float64, segs, rings int) {
	// Hemispherical acrylic dome with an open front serving window facing +Z.
	// Azimuth angle theta=pi/2 is +Z; skip triangles inside the front serving opening.
	base := uint32(len(s.positions))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		// Elevation from 0 (equator) to pi/2 (crown).
		elev := v * math.Pi * 0.5
		ce, se := math.Cos(elev), math.Sin(elev)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := ce * ct
			ny := se
			nz := ce * st
			s.positions = append(s.positions, math3d.Vec3{
				X: float32(cx + r*nx),
				Y: float32(baseY + r*ny),
				Z: float32(cz + r*nz),
			})
			s.normals = append(s.normals, mccdNorm3(nx, ny, nz))
			s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		vMid := (float64(j) + 0.5) / float64(rings)
		elevMid := vMid * math.Pi * 0.5
		for i := 0; i < segs; i++ {
			uMid := (float64(i) + 0.5) / float64(segs)
			thetaMid := uMid * 2.0 * math.Pi
			// Front serving window centered at +Z (theta = pi/2), spanning +-48 deg and lower 62% of dome height.
			angDiff := math.Abs(math.Atan2(math.Sin(thetaMid-math.Pi*0.5), math.Cos(thetaMid-math.Pi*0.5)))
			if angDiff < 0.82 && elevMid < math.Pi*0.32 {
				continue
			}
			a := base + uint32(j)*stride + uint32(i)
			b := a + stride
			c := b + 1
			d := a + 1
			s.indices = append(s.indices, a, d, c, a, c, b)
		}
	}
}

func mccdAddTube(s *mccdSubmesh, p0, p1 math3d.Vec3, radius float64, segs int) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal basis (u, v) perpendicular to axis a.
	var ux, uy, uz float64
	if math.Abs(ay) < 0.9 {
		// cross(a, (0,1,0)) = (-az, 0, ax)
		ux, uy, uz = -az, 0, ax
	} else {
		// cross(a, (1,0,0)) = (0, az, -ay)
		ux, uy, uz = 0, az, -ay
	}
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	base := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ux*ca + vx*sa
		ny := uy*ca + vy*sa
		nz := uz*ca + vz*sa
		n := mccdNorm3(nx, ny, nz)
		s.positions = append(s.positions,
			math3d.Vec3{
				X: float32(float64(p0.X) + nx*radius),
				Y: float32(float64(p0.Y) + ny*radius),
				Z: float32(float64(p0.Z) + nz*radius),
			},
			math3d.Vec3{
				X: float32(float64(p1.X) + nx*radius),
				Y: float32(float64(p1.Y) + ny*radius),
				Z: float32(float64(p1.Z) + nz*radius),
			},
		)
		s.normals = append(s.normals, n, n)
		s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: 0}, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}
}
