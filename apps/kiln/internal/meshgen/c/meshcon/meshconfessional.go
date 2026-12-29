package meshcon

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcnfsDefaultStyle = "gothic"
	mcnfsDefaultOpen  = 0.25
	mcnfsDefaultLit   = true
	mcnfsDefaultSeed  = int64(1)
)

var MeshconfessionalCommand = &clikit.Command{
	Name:    "meshconfessional",
	Summary: "Generate procedural cathedral confessional booth GLBs (gothic, baroque, abbey)",
	Define:  mcnfsDefine,
}

type mcnfsOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Seed   int64
}

type mcnfsResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

func mcnfsDefaultDimensions(style string) (w, d, h float64) {
	switch style {
	case "baroque":
		return 2.75, 1.20, 3.05
	case "abbey":
		return 2.65, 1.25, 2.90
	default:
		return 2.60, 1.15, 3.25
	}
}

func mcnfsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		openAmt float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcnfsDefaultStyle, "confessional booth `style`: gothic, baroque, or abbey")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses style default)")
	fs.Float64Var(&openAmt, "open", mcnfsDefaultOpen, "central priest-bay door opening `fraction` (0.0..1.0)")
	fs.BoolVar(&lit, "lit", mcnfsDefaultLit, "illuminate the sanctuary status lamp above the center bay")
	fs.Int64Var(&seed, "seed", mcnfsDefaultSeed, "deterministic PRNG `seed` for drapery folds and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh confessional takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh confessional needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "gothic", "baroque", "abbey":
		default:
			return clikit.Usagef("-style must be gothic, baroque, or abbey, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(openAmt) || math.IsInf(openAmt, 0) || openAmt < 0 || openAmt > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", openAmt)
		}

		opts := mcnfsOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   openAmt,
			Lit:    lit,
			Seed:   seed,
		}

		doc, err := mcnfsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshconfessional"}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Open, doc.Lit, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mcnfsPalette struct {
	primaryName    string
	primaryColor   [3]float32
	primaryMetal   float32
	primaryRough   float32
	secondaryName  string
	secondaryColor [3]float32
	secondaryMetal float32
	secondaryRough float32
	trimName       string
	trimColor      [3]float32
	trimMetal      float32
	trimRough      float32
	fabricName     string
	fabricColor    [3]float32
	fabricRough    float32
	metalName      string
	metalColor     [3]float32
	metalMetal     float32
	metalRough     float32
	cushionName    string
	cushionColor   [3]float32
	cushionRough   float32
	lampName       string
	lampColor      [3]float32
	lampEmit       [3]float32
	lampRough      float32
	glassName      string
	glassColor     [4]float32
	glassEmit      [3]float32
	glassRough     float32
}

func mcnfsSelectPalette(style string, lit bool) mcnfsPalette {
	var pal mcnfsPalette
	switch style {
	case "baroque":
		pal = mcnfsPalette{
			primaryName:    "baroque_polished_oak",
			primaryColor:   [3]float32{0.34, 0.19, 0.10},
			primaryMetal:   0.02,
			primaryRough:   0.36,
			secondaryName:  "baroque_walnut_inlay",
			secondaryColor: [3]float32{0.22, 0.12, 0.07},
			secondaryMetal: 0.02,
			secondaryRough: 0.42,
			trimName:       "baroque_gilded_scrollwork",
			trimColor:      [3]float32{0.84, 0.66, 0.24},
			trimMetal:      0.92,
			trimRough:      0.22,
			fabricName:     "baroque_burgundy_velvet",
			fabricColor:    [3]float32{0.44, 0.06, 0.09},
			fabricRough:    0.88,
			metalName:      "baroque_burnished_brass",
			metalColor:     [3]float32{0.78, 0.60, 0.24},
			metalMetal:     0.90,
			metalRough:     0.26,
			cushionName:    "baroque_crimson_damask",
			cushionColor:   [3]float32{0.38, 0.07, 0.10},
			cushionRough:   0.82,
			lampName:       "baroque_sanctuary_lamp",
			lampColor:      [3]float32{0.92, 0.34, 0.14},
			lampEmit:       [3]float32{1.45, 0.46, 0.14},
			lampRough:      0.18,
			glassName:      "baroque_amber_lantern_glass",
			glassColor:     [4]float32{0.96, 0.78, 0.56, 0.36},
			glassEmit:      [3]float32{0.22, 0.08, 0.02},
			glassRough:     0.10,
		}
	case "abbey":
		pal = mcnfsPalette{
			primaryName:    "abbey_chiseled_limestone",
			primaryColor:   [3]float32{0.56, 0.54, 0.49},
			primaryMetal:   0.0,
			primaryRough:   0.84,
			secondaryName:  "abbey_aged_oak",
			secondaryColor: [3]float32{0.25, 0.17, 0.11},
			secondaryMetal: 0.0,
			secondaryRough: 0.64,
			trimName:       "abbey_weathered_ashlar",
			trimColor:      [3]float32{0.46, 0.44, 0.40},
			trimMetal:      0.0,
			trimRough:      0.88,
			fabricName:     "abbey_monastic_wool",
			fabricColor:    [3]float32{0.24, 0.16, 0.14},
			fabricRough:    0.94,
			metalName:      "abbey_weathered_iron",
			metalColor:     [3]float32{0.18, 0.18, 0.19},
			metalMetal:     0.82,
			metalRough:     0.58,
			cushionName:    "abbey_worn_leather",
			cushionColor:   [3]float32{0.22, 0.13, 0.08},
			cushionRough:   0.74,
			lampName:       "abbey_sanctuary_flame",
			lampColor:      [3]float32{0.95, 0.54, 0.18},
			lampEmit:       [3]float32{1.25, 0.56, 0.16},
			lampRough:      0.22,
			glassName:      "abbey_frosted_glass",
			glassColor:     [4]float32{0.84, 0.82, 0.74, 0.38},
			glassEmit:      [3]float32{0.14, 0.07, 0.02},
			glassRough:     0.24,
		}
	default: // gothic
		pal = mcnfsPalette{
			primaryName:    "gothic_dark_walnut",
			primaryColor:   [3]float32{0.18, 0.11, 0.07},
			primaryMetal:   0.02,
			primaryRough:   0.52,
			secondaryName:  "gothic_carved_oak",
			secondaryColor: [3]float32{0.13, 0.08, 0.05},
			secondaryMetal: 0.02,
			secondaryRough: 0.58,
			trimName:       "gothic_aged_bronze_trim",
			trimColor:      [3]float32{0.38, 0.29, 0.16},
			trimMetal:      0.72,
			trimRough:      0.40,
			fabricName:     "gothic_oxblood_velvet",
			fabricColor:    [3]float32{0.28, 0.05, 0.07},
			fabricRough:    0.90,
			metalName:      "gothic_wrought_iron",
			metalColor:     [3]float32{0.12, 0.12, 0.13},
			metalMetal:     0.86,
			metalRough:     0.46,
			cushionName:    "gothic_dark_leather",
			cushionColor:   [3]float32{0.16, 0.07, 0.06},
			cushionRough:   0.68,
			lampName:       "gothic_sanctuary_lamp",
			lampColor:      [3]float32{0.94, 0.24, 0.12},
			lampEmit:       [3]float32{1.35, 0.32, 0.10},
			lampRough:      0.18,
			glassName:      "gothic_leaded_glass",
			glassColor:     [4]float32{0.78, 0.72, 0.64, 0.38},
			glassEmit:      [3]float32{0.16, 0.05, 0.02},
			glassRough:     0.18,
		}
	}

	if !lit {
		pal.lampColor = [3]float32{0.28, 0.14, 0.12}
		pal.lampEmit = [3]float32{0, 0, 0}
		pal.lampRough = 0.42
		pal.glassEmit = [3]float32{0, 0, 0}
	}
	return pal
}

type mcnfsMaterialSet struct {
	primary   *mcnfsSubmesh
	secondary *mcnfsSubmesh
	trim      *mcnfsSubmesh
	fabric    *mcnfsSubmesh
	metal     *mcnfsSubmesh
	cushion   *mcnfsSubmesh
	lamp      *mcnfsSubmesh
	glass     *mcnfsSubmesh
}

func mcnfsNewMaterialSet() *mcnfsMaterialSet {
	return &mcnfsMaterialSet{
		primary:   &mcnfsSubmesh{},
		secondary: &mcnfsSubmesh{},
		trim:      &mcnfsSubmesh{},
		fabric:    &mcnfsSubmesh{},
		metal:     &mcnfsSubmesh{},
		cushion:   &mcnfsSubmesh{},
		lamp:      &mcnfsSubmesh{},
		glass:     &mcnfsSubmesh{},
	}
}

func (ms *mcnfsMaterialSet) all() []*mcnfsSubmesh {
	return []*mcnfsSubmesh{
		ms.primary, ms.secondary, ms.trim, ms.fabric,
		ms.metal, ms.cushion, ms.lamp, ms.glass,
	}
}

func mcnfsBuildScene(opts mcnfsOptions) (*scenemodel.Built, mcnfsResult, error) {
	rng := mcnfsNewRNG(opts.Seed)
	mats := mcnfsNewMaterialSet()

	switch opts.Style {
	case "gothic", "baroque", "abbey":
		mcnfsBuildConfessional(mats, opts, rng)
	default:
		return nil, mcnfsResult{}, fmt.Errorf("gen mesh confessional: unsupported style %q", opts.Style)
	}

	// Ground cleanly at y = 0 and optionally scale to match requested dimensions.
	rawMin, rawMax := mcnfsComputeBounds(mats.all())
	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]
	if rawW < 1e-6 {
		rawW = 1
	}
	if rawH < 1e-6 {
		rawH = 1
	}
	if rawD < 1e-6 {
		rawD = 1
	}

	cx := (rawMin[0] + rawMax[0]) * 0.5
	cz := (rawMin[2] + rawMax[2]) * 0.5

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 {
		sz = opts.Depth / rawD
	}

	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, sm := range mats.all() {
		for i, v := range sm.positions {
			sm.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - cx) * sx),
				Y: float32((float64(v.Y) - rawMin[1]) * sy),
				Z: float32((float64(v.Z) - cz) * sz),
			}
			n := sm.normals[i]
			nx, ny, nz := mcnfsNormalize3(float64(n.X)*invX, float64(n.Y)*invY, float64(n.Z)*invZ)
			sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}

	pal := mcnfsSelectPalette(opts.Style, opts.Lit)
	type mcnfsMatDef struct {
		sub *mcnfsSubmesh
		mat scenemodel.Material
	}
	defs := []mcnfsMatDef{
		{
			sub: mats.primary,
			mat: scenemodel.Material{
				Name:      pal.primaryName,
				BaseColor: math3d.Vec4{X: pal.primaryColor[0], Y: pal.primaryColor[1], Z: pal.primaryColor[2], W: 1.0},
				Metallic:  pal.primaryMetal,
				Roughness: pal.primaryRough,
			},
		},
		{
			sub: mats.secondary,
			mat: scenemodel.Material{
				Name:      pal.secondaryName,
				BaseColor: math3d.Vec4{X: pal.secondaryColor[0], Y: pal.secondaryColor[1], Z: pal.secondaryColor[2], W: 1.0},
				Metallic:  pal.secondaryMetal,
				Roughness: pal.secondaryRough,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      pal.trimName,
				BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1.0},
				Metallic:  pal.trimMetal,
				Roughness: pal.trimRough,
			},
		},
		{
			sub: mats.fabric,
			mat: scenemodel.Material{
				Name:        pal.fabricName,
				BaseColor:   math3d.Vec4{X: pal.fabricColor[0], Y: pal.fabricColor[1], Z: pal.fabricColor[2], W: 1.0},
				Metallic:    0.0,
				Roughness:   pal.fabricRough,
				DoubleSided: true,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      pal.metalName,
				BaseColor: math3d.Vec4{X: pal.metalColor[0], Y: pal.metalColor[1], Z: pal.metalColor[2], W: 1.0},
				Metallic:  pal.metalMetal,
				Roughness: pal.metalRough,
			},
		},
		{
			sub: mats.cushion,
			mat: scenemodel.Material{
				Name:      pal.cushionName,
				BaseColor: math3d.Vec4{X: pal.cushionColor[0], Y: pal.cushionColor[1], Z: pal.cushionColor[2], W: 1.0},
				Metallic:  0.0,
				Roughness: pal.cushionRough,
			},
		},
		{
			sub: mats.lamp,
			mat: scenemodel.Material{
				Name:      pal.lampName,
				BaseColor: math3d.Vec4{X: pal.lampColor[0], Y: pal.lampColor[1], Z: pal.lampColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.lampEmit[0], Y: pal.lampEmit[1], Z: pal.lampEmit[2]},
				Metallic:  0.02,
				Roughness: pal.lampRough,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:        pal.glassName,
				BaseColor:   math3d.Vec4{X: pal.glassColor[0], Y: pal.glassColor[1], Z: pal.glassColor[2], W: pal.glassColor[3]},
				Emissive:    math3d.Vec3{X: pal.glassEmit[0], Y: pal.glassEmit[1], Z: pal.glassEmit[2]},
				Metallic:    0.04,
				Roughness:   pal.glassRough,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   authorwinding.WithArea(d.sub.positions, d.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("confessional_booth")
	if err := root.AddChild(node); err != nil {
		return nil, mcnfsResult{}, fmt.Errorf("gen mesh confessional: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"confessional_booth": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "confessional_booth",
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
	bMin, bMax := mcnfsComputeBounds(mats.all())
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	res := mcnfsResult{
		Style:     opts.Style,
		Width:     mcnfsRound4(bMax[0] - bMin[0]),
		Depth:     mcnfsRound4(bMax[2] - bMin[2]),
		Height:    mcnfsRound4(bMax[1] - bMin[1]),
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mcnfsCleanVec3(bMin),
		BoundsMax: mcnfsCleanVec3(bMax),
	}
	return built, res, nil
}

func mcnfsWriteGLB(outPath string, opts mcnfsOptions) (mcnfsResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcnfsResult{}, errors.New("gen mesh confessional: output path is required")
	}

	built, res, err := mcnfsBuildScene(opts)
	if err != nil {
		return mcnfsResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcnfsResult{}, fmt.Errorf("gen mesh confessional: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcnfsResult{}, fmt.Errorf("gen mesh confessional: mkdir: %w", err)
	}
	if err := mcnfsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcnfsResult{}, fmt.Errorf("gen mesh confessional: write %s: %w", outPath, err)
	}

	res.Output = outPath
	return res, nil
}

// ============================================================================
// Three-Bay Confessional Booth Architecture
// ============================================================================

type mcnfsLayout struct {
	W, D, H   float64
	plinthH   float64
	bodyTopY  float64
	wallT     float64
	partT     float64
	centerW   float64
	sideW     float64
	divX      float64 // inner divider X coordinate (+divX and -divX)
	frontZ    float64
	backZ     float64
	doorTopY  float64
	sideOpenY float64
	style     string
}

func mcnfsBuildConfessional(mats *mcnfsMaterialSet, opts mcnfsOptions, rng *mcnfsRNG) {
	defW, defD, defH := mcnfsDefaultDimensions(opts.Style)
	lay := mcnfsLayout{
		W:       defW,
		D:       defD,
		H:       defH,
		plinthH: 0.10,
		wallT:   0.09,
		partT:   0.065,
		style:   opts.Style,
	}
	if opts.Style == "abbey" {
		lay.plinthH = 0.12
		lay.wallT = 0.13
		lay.partT = 0.08
	}
	lay.frontZ = lay.D * 0.5
	lay.backZ = -lay.D * 0.5
	lay.centerW = lay.W * 0.36
	lay.sideW = (lay.W - lay.centerW - lay.wallT*2 - lay.partT*2) * 0.5
	lay.divX = lay.centerW*0.5 + lay.partT*0.5

	switch opts.Style {
	case "gothic":
		lay.bodyTopY = 2.38
		lay.doorTopY = 2.04
		lay.sideOpenY = 1.98
	case "baroque":
		lay.bodyTopY = 2.34
		lay.doorTopY = 2.02
		lay.sideOpenY = 1.96
	default: // abbey
		lay.bodyTopY = 2.24
		lay.doorTopY = 1.94
		lay.sideOpenY = 1.90
	}

	// 1. Stepped plinth & floor deck.
	mcnfsBuildPlinth(mats, lay)

	// 2. Back wall, outer side walls, and ceiling deck.
	mcnfsBuildShell(mats, lay, rng)

	// 3. Interior partition walls with framed lattice divider grilles.
	for _, sign := range []float64{-1, 1} {
		mcnfsBuildPartitionWithGrille(mats, lay, sign)
	}

	// 4. Front facade columns/pilasters, lintels, and arches.
	mcnfsBuildFrontFacade(mats, lay)

	// 5. Central priest chamber interior (bench, cushion, interior wall cross).
	mcnfsBuildPriestChamber(mats, lay)

	// 6. Central hinged priest-bay door opened by -open.
	mcnfsBuildPriestDoor(mats, lay, opts.Open)

	// 7. Left & right penitent bays: padded kneelers + pleated velvet curtains.
	for _, sign := range []float64{-1, 1} {
		bayCenterX := sign * (lay.divX + lay.partT*0.5 + lay.sideW*0.5)
		mcnfsBuildKneeler(mats, lay, bayCenterX, sign)
		mcnfsBuildCurtain(mats, lay, bayCenterX, sign, rng)
	}

	// 8. Sanctuary status lamp above center bay.
	mcnfsBuildSanctuaryLamp(mats, lay, opts.Lit)

	// 9. Style-specific cornice crown, pediment/gable, spires & cross finial.
	switch opts.Style {
	case "gothic":
		mcnfsBuildGothicCrown(mats, lay)
	case "baroque":
		mcnfsBuildBaroqueCrown(mats, lay)
	case "abbey":
		mcnfsBuildAbbeyCrown(mats, lay)
	}
}

func mcnfsBuildPlinth(mats *mcnfsMaterialSet, lay mcnfsLayout) {
	// Lower stone/oak base step grounded at y = 0.
	baseH := lay.plinthH * 0.48
	mats.primary.addBox(0, baseH*0.5, 0, lay.W+0.08, baseH, lay.D+0.08)
	// Upper floor deck step.
	deckH := lay.plinthH - baseH
	mats.secondary.addBox(0, baseH+deckH*0.5, 0, lay.W+0.02, deckH, lay.D+0.02)
	// Molded base trim skirt along front and sides.
	trimH := 0.035
	mats.trim.addBox(0, lay.plinthH-trimH*0.5, lay.frontZ+0.025, lay.W+0.06, trimH, 0.03)
	for _, sign := range []float64{-1, 1} {
		mats.trim.addBox(sign*(lay.W*0.5+0.025), lay.plinthH-trimH*0.5, 0, 0.03, trimH, lay.D+0.06)
	}
}

func mcnfsBuildShell(mats *mcnfsMaterialSet, lay mcnfsLayout, rng *mcnfsRNG) {
	wallH := lay.bodyTopY - lay.plinthH
	wallCY := lay.plinthH + wallH*0.5

	// Back wall.
	mats.primary.addBox(0, wallCY, lay.backZ+lay.wallT*0.5, lay.W, wallH, lay.wallT)
	// Back wall interior wainscoting panels (3 bays).
	bayCenters := []float64{
		-(lay.divX + lay.partT*0.5 + lay.sideW*0.5),
		0,
		lay.divX + lay.partT*0.5 + lay.sideW*0.5,
	}
	bayWidths := []float64{lay.sideW - 0.12, lay.centerW - 0.14, lay.sideW - 0.12}
	for i, bx := range bayCenters {
		bw := bayWidths[i]
		// Lower recessed wainscot panel.
		mats.secondary.addBox(bx, lay.plinthH+0.46, lay.backZ+lay.wallT+0.015, bw, 0.78, 0.025)
		// Upper recessed panel.
		mats.secondary.addBox(bx, lay.plinthH+1.45, lay.backZ+lay.wallT+0.015, bw, 0.96, 0.025)
		// Chair rail divider.
		mats.trim.addBox(bx, lay.plinthH+0.90, lay.backZ+lay.wallT+0.024, bw+0.04, 0.045, 0.03)
	}

	// Outer side walls (left & right).
	for _, sign := range []float64{-1, 1} {
		wx := sign * (lay.W*0.5 - lay.wallT*0.5)
		mats.primary.addBox(wx, wallCY, 0, lay.wallT, wallH, lay.D)

		// Exterior side recessed paneling or abbey stone courses.
		outX := sign * (lay.W*0.5 + 0.012)
		if lay.style == "abbey" {
			// Chiseled limestone ashlar quoins along outer corners.
			courses := 8
			courseH := wallH / float64(courses)
			for c := 0; c < courses; c++ {
				cy := lay.plinthH + (float64(c)+0.5)*courseH
				quoinD := 0.22
				if c%2 == 1 {
					quoinD = 0.15
				}
				jitter := (rng.float64() - 0.5) * 0.004
				mats.trim.addBox(sign*(lay.W*0.5+0.014+jitter), cy, lay.frontZ-quoinD*0.5, 0.028, courseH-0.018, quoinD)
				mats.trim.addBox(sign*(lay.W*0.5+0.014-jitter), cy, lay.backZ+quoinD*0.5, 0.028, courseH-0.018, quoinD)
			}
		} else {
			// Exterior decorative wood panels.
			mats.secondary.addBox(outX, lay.plinthH+0.52, 0, 0.022, 0.80, lay.D-0.28)
			mats.secondary.addBox(outX, lay.plinthH+1.52, 0, 0.022, 0.94, lay.D-0.28)
			mats.trim.addBox(sign*(lay.W*0.5+0.02), lay.plinthH+0.96, 0, 0.025, 0.05, lay.D-0.12)
		}
	}

	// Ceiling / roof deck slab.
	ceilT := 0.09
	mats.primary.addBox(0, lay.bodyTopY+ceilT*0.5, 0, lay.W+0.06, ceilT, lay.D+0.06)
}

func mcnfsBuildPartitionWithGrille(mats *mcnfsMaterialSet, lay mcnfsLayout, sign float64) {
	px := sign * lay.divX
	innerD := lay.D - lay.wallT - 0.06
	innerCZ := lay.backZ + lay.wallT + innerD*0.5

	// Grille opening bounds in Y and Z.
	grilleMinY := lay.plinthH + 0.86
	grilleMaxY := lay.plinthH + 1.46
	grilleMinZ := innerCZ - 0.24
	grilleMaxZ := innerCZ + 0.24

	// Lower solid partition below grille.
	lowH := grilleMinY - lay.plinthH
	mats.secondary.addBox(px, lay.plinthH+lowH*0.5, innerCZ, lay.partT, lowH, innerD)

	// Upper solid partition above grille.
	highH := lay.bodyTopY - grilleMaxY
	mats.secondary.addBox(px, grilleMaxY+highH*0.5, innerCZ, lay.partT, highH, innerD)

	// Back vertical pillar beside grille.
	backPillarD := grilleMinZ - (lay.backZ + lay.wallT)
	if backPillarD > 0.01 {
		mats.secondary.addBox(px, (grilleMinY+grilleMaxY)*0.5, lay.backZ+lay.wallT+backPillarD*0.5, lay.partT, grilleMaxY-grilleMinY, backPillarD)
	}
	// Front vertical pillar beside grille.
	frontEndZ := lay.backZ + lay.wallT + innerD
	frontPillarD := frontEndZ - grilleMaxZ
	if frontPillarD > 0.01 {
		mats.secondary.addBox(px, (grilleMinY+grilleMaxY)*0.5, grilleMaxZ+frontPillarD*0.5, lay.partT, grilleMaxY-grilleMinY, frontPillarD)
	}

	// Framed confession lattice grille inside the opening.
	grilleH := grilleMaxY - grilleMinY
	grilleD := grilleMaxZ - grilleMinZ
	grilleCY := (grilleMinY + grilleMaxY) * 0.5
	grilleCZ := (grilleMinZ + grilleMaxZ) * 0.5
	frameT := 0.032

	// Perimeter frame rails.
	mats.trim.addBox(px, grilleMinY+frameT*0.5, grilleCZ, lay.partT+0.025, frameT, grilleD+0.02)
	mats.trim.addBox(px, grilleMaxY-frameT*0.5, grilleCZ, lay.partT+0.025, frameT, grilleD+0.02)
	mats.trim.addBox(px, grilleCY, grilleMinZ+frameT*0.5, lay.partT+0.025, grilleH, frameT)
	mats.trim.addBox(px, grilleCY, grilleMaxZ-frameT*0.5, lay.partT+0.025, grilleH, frameT)

	// Diagonal criss-cross lattice bars.
	bars := 5
	barR := 0.0085
	usableH := grilleH - frameT*2
	usableD := grilleD - frameT*2
	for i := 0; i <= bars; i++ {
		t := float64(i) / float64(bars)
		// Forward-leaning diagonal (+Z, +Y) clipped to rectangle.
		z0 := grilleMinZ + frameT + t*usableD
		y0 := grilleMinY + frameT
		z1 := grilleMinZ + frameT
		y1 := grilleMinY + frameT + t*usableH
		if i > 0 {
			mats.metal.addCylinder(mcnfsVec3{px, y0, z0}, mcnfsVec3{px, y1, z1}, barR, barR, 6, true, true)
		}
		// Upper half of forward diagonals.
		if i < bars {
			za0 := grilleMaxZ - frameT
			ya0 := grilleMinY + frameT + t*usableH
			za1 := grilleMinZ + frameT + t*usableD
			ya1 := grilleMaxY - frameT
			mats.metal.addCylinder(mcnfsVec3{px, ya0, za0}, mcnfsVec3{px, ya1, za1}, barR, barR, 6, true, true)
		}
		// Backward-leaning diagonal.
		zb0 := grilleMinZ + frameT + t*usableD
		yb0 := grilleMaxY - frameT
		zb1 := grilleMinZ + frameT
		yb1 := grilleMaxY - frameT - t*usableH
		if i > 0 {
			mats.metal.addCylinder(mcnfsVec3{px, yb0, zb0}, mcnfsVec3{px, yb1, zb1}, barR, barR, 6, true, true)
		}
		if i < bars {
			zc0 := grilleMaxZ - frameT
			yc0 := grilleMaxY - frameT - t*usableH
			zc1 := grilleMinZ + frameT + t*usableD
			yc1 := grilleMinY + frameT
			mats.metal.addCylinder(mcnfsVec3{px, yc0, zc0}, mcnfsVec3{px, yc1, zc1}, barR, barR, 6, true, true)
		}
	}

	// Small speaking ledge on both sides of the partition below the grille.
	mats.primary.addBox(px, grilleMinY-0.02, grilleCZ, lay.partT+0.09, 0.032, grilleD+0.08)
}

func mcnfsBuildFrontFacade(mats *mcnfsMaterialSet, lay mcnfsLayout) {
	wallH := lay.bodyTopY - lay.plinthH
	wallCY := lay.plinthH + wallH*0.5

	// Four main front vertical pilasters/posts.
	postXs := []float64{
		-lay.W*0.5 + lay.wallT*0.5,
		-lay.divX,
		lay.divX,
		lay.W*0.5 - lay.wallT*0.5,
	}
	postW := 0.11
	if lay.style == "abbey" {
		postW = 0.14
	}
	for _, px := range postXs {
		// Main structural pilaster.
		mats.primary.addBox(px, wallCY, lay.frontZ-0.055, postW, wallH, 0.11)
		// Base plinth block.
		mats.trim.addBox(px, lay.plinthH+0.075, lay.frontZ-0.035, postW+0.04, 0.15, 0.13)
		// Capital block.
		mats.trim.addBox(px, lay.bodyTopY-0.065, lay.frontZ-0.035, postW+0.045, 0.13, 0.14)

		// Style-specific pilaster detail.
		switch lay.style {
		case "gothic":
			// Fluted vertical colonnette shaft on front face.
			mats.trim.addCylinder(
				mcnfsVec3{px, lay.plinthH + 0.15, lay.frontZ + 0.015},
				mcnfsVec3{px, lay.bodyTopY - 0.13, lay.frontZ + 0.015},
				0.022, 0.022, 10, true, true,
			)
		case "baroque":
			// Double gilded vertical flutes + ornate capital rings.
			for _, ox := range []float64{-0.022, 0.022} {
				mats.trim.addBox(px+ox, wallCY, lay.frontZ+0.008, 0.014, wallH-0.34, 0.018)
			}
			mats.trim.addBox(px, lay.bodyTopY-0.14, lay.frontZ+0.01, postW+0.06, 0.035, 0.05)
		case "abbey":
			// Chamfered stone corbel cap.
			mats.trim.addBox(px, lay.bodyTopY-0.14, lay.frontZ-0.01, postW+0.05, 0.06, 0.14)
		}
	}

	// Front header spandrels above each bay opening.
	// Center bay header.
	centerHeaderH := lay.bodyTopY - lay.doorTopY
	mats.primary.addBox(0, lay.doorTopY+centerHeaderH*0.5, lay.frontZ-0.055, lay.centerW, centerHeaderH, 0.10)
	// Center bay transom glass strip (gothic/baroque) or carved stone lintel (abbey).
	if lay.style == "gothic" {
		mats.glass.addBox(0, lay.doorTopY+centerHeaderH*0.48, lay.frontZ-0.055, lay.centerW*0.62, centerHeaderH*0.52, 0.016)
		mcnfsAddPointedArch(mats.trim, 0, lay.doorTopY-0.14, lay.frontZ+0.008, lay.centerW*0.46, 0.24, 0.036, 0.036, 10)
	} else if lay.style == "baroque" {
		mats.glass.addBox(0, lay.doorTopY+centerHeaderH*0.48, lay.frontZ-0.055, lay.centerW*0.56, centerHeaderH*0.44, 0.016)
		mcnfsAddRoundArch(mats.trim, 0, lay.doorTopY-0.12, lay.frontZ+0.008, lay.centerW*0.44, 0.18, 0.038, 0.038, 14)
	} else {
		// Abbey stone voussoir arch over center bay.
		mcnfsAddRoundArch(mats.trim, 0, lay.doorTopY-0.10, lay.frontZ+0.005, lay.centerW*0.45, 0.18, 0.055, 0.055, 11)
	}

	// Left & right penitent bay headers & archways.
	for _, sign := range []float64{-1, 1} {
		bx := sign * (lay.divX + lay.partT*0.5 + lay.sideW*0.5)
		sideHeaderH := lay.bodyTopY - lay.sideOpenY
		mats.primary.addBox(bx, lay.sideOpenY+sideHeaderH*0.5, lay.frontZ-0.055, lay.sideW+0.02, sideHeaderH, 0.10)
		switch lay.style {
		case "gothic":
			mcnfsAddPointedArch(mats.trim, bx, lay.sideOpenY-0.12, lay.frontZ+0.008, lay.sideW*0.44, 0.22, 0.032, 0.032, 10)
		case "baroque":
			// Ornate gilded valance molding over velvet curtains.
			mcnfsAddRoundArch(mats.trim, bx, lay.sideOpenY-0.10, lay.frontZ+0.008, lay.sideW*0.43, 0.16, 0.036, 0.036, 12)
			mats.fabric.addBox(bx, lay.sideOpenY-0.03, lay.frontZ+0.02, lay.sideW*0.92, 0.11, 0.035)
			mats.trim.addBox(bx, lay.sideOpenY-0.088, lay.frontZ+0.032, lay.sideW*0.92, 0.018, 0.02)
		case "abbey":
			mcnfsAddRoundArch(mats.trim, bx, lay.sideOpenY-0.09, lay.frontZ+0.005, lay.sideW*0.43, 0.16, 0.05, 0.05, 10)
		}
	}
}

func mcnfsBuildPriestChamber(mats *mcnfsMaterialSet, lay mcnfsLayout) {
	seatW := lay.centerW - 0.10
	seatD := 0.42
	seatY := lay.plinthH + 0.44
	seatCZ := lay.backZ + lay.wallT + seatD*0.5 + 0.03

	// Bench seat plank & front apron.
	mats.secondary.addBox(0, seatY, seatCZ, seatW, 0.045, seatD)
	mats.primary.addBox(0, lay.plinthH+0.21, seatCZ+seatD*0.5-0.03, seatW-0.04, 0.40, 0.04)
	// Bench side leg supports.
	for _, sign := range []float64{-1, 1} {
		mats.primary.addBox(sign*(seatW*0.5-0.03), lay.plinthH+0.21, seatCZ, 0.045, 0.42, seatD-0.04)
		// Armrests.
		mats.primary.addBox(sign*(seatW*0.5-0.035), seatY+0.20, seatCZ+0.02, 0.05, 0.04, seatD-0.06)
		mats.primary.addBox(sign*(seatW*0.5-0.035), seatY+0.10, seatCZ+seatD*0.5-0.06, 0.04, 0.18, 0.04)
	}
	// Upholstered seat cushion.
	mats.cushion.addBeveledBox(0, seatY+0.048, seatCZ, seatW-0.08, 0.055, seatD-0.06, 0.012)
	// Backrest cushion pad.
	mats.cushion.addBeveledBox(0, seatY+0.34, lay.backZ+lay.wallT+0.055, seatW-0.14, 0.44, 0.045, 0.01)

	// Small wall crucifix mounted inside the priest chamber above the seat.
	mcnfsAddCross(mats.metal, 0, seatY+0.96, lay.backZ+lay.wallT+0.035, 0.16, 0.24, 0.018, 0.018)
}

func mcnfsBuildPriestDoor(mats *mcnfsMaterialSet, lay mcnfsLayout, openAmt float64) {
	doorW := lay.centerW - 0.10
	doorH := lay.doorTopY - lay.plinthH - 0.03
	doorT := 0.048
	hingeX := -doorW * 0.5
	hingeZ := lay.frontZ - 0.035
	baseY := lay.plinthH + 0.015

	// Door opens outward (+Z, swinging toward -X) up to ~104 degrees.
	angle := openAmt * (math.Pi * 0.58)

	// Helper to place an oriented box in local door space (x in [0, doorW], y in [0, doorH], z centered at 0).
	ux := mcnfsVec3{math.Cos(angle), 0, math.Sin(angle)}
	uy := mcnfsVec3{0, 1, 0}
	uz := mcnfsVec3{-math.Sin(angle), 0, math.Cos(angle)}
	toWorld := func(lx, ly, lz float64) mcnfsVec3 {
		return mcnfsVec3{
			x: hingeX + ux.x*lx + uz.x*lz,
			y: baseY + ly,
			z: hingeZ + ux.z*lx + uz.z*lz,
		}
	}
	addDoorBox := func(sm *mcnfsSubmesh, lx, ly, lz, sx, sy, sz float64) {
		sm.addOrientedBox(toWorld(lx, ly, lz), ux, uy, uz, sx, sy, sz)
	}

	stileW := 0.095
	railH := 0.105
	midRailY := doorH * 0.46

	// Outer vertical stiles.
	addDoorBox(mats.secondary, stileW*0.5, doorH*0.5, 0, stileW, doorH, doorT)
	addDoorBox(mats.secondary, doorW-stileW*0.5, doorH*0.5, 0, stileW, doorH, doorT)
	// Bottom, middle, and top horizontal rails.
	innerW := doorW - stileW*2
	addDoorBox(mats.secondary, doorW*0.5, railH*0.5, 0, innerW, railH, doorT)
	addDoorBox(mats.secondary, doorW*0.5, midRailY, 0, innerW, railH*0.9, doorT)
	addDoorBox(mats.secondary, doorW*0.5, doorH-railH*0.5, 0, innerW, railH, doorT)

	// Lower raised recessed door panel.
	lowPanelH := midRailY - railH*0.45 - railH
	lowPanelCY := railH + lowPanelH*0.5
	addDoorBox(mats.primary, doorW*0.5, lowPanelCY, 0, innerW, lowPanelH, doorT*0.45)
	addDoorBox(mats.trim, doorW*0.5, lowPanelCY, 0, innerW-0.06, lowPanelH-0.06, doorT*0.72)

	// Upper bay of door: angled louvered slats for ventilation & Gothic/Baroque styling.
	upMinY := midRailY + railH*0.45
	upMaxY := doorH - railH
	upH := upMaxY - upMinY
	addDoorBox(mats.primary, doorW*0.5, (upMinY+upMaxY)*0.5, -doorT*0.18, innerW, upH, doorT*0.20)
	slatCount := 9
	if lay.style == "abbey" {
		// Heavy vertical oak planks with iron cross-brace for abbey door.
		planks := 4
		pw := innerW / float64(planks)
		for i := 0; i < planks; i++ {
			px := stileW + (float64(i)+0.5)*pw
			addDoorBox(mats.secondary, px, (upMinY+upMaxY)*0.5, 0, pw-0.008, upH, doorT*0.62)
		}
		// Small iron-barred peep window in upper abbey door.
		winCY := upMinY + upH*0.62
		addDoorBox(mats.metal, doorW*0.5, winCY, doorT*0.36, 0.22, 0.26, 0.02)
		for _, ox := range []float64{-0.055, 0, 0.055} {
			addDoorBox(mats.metal, doorW*0.5+ox, winCY, doorT*0.44, 0.012, 0.24, 0.016)
		}
	} else {
		// Louvered wooden slats.
		slatStep := upH / float64(slatCount+1)
		slatTilt := 0.35
		ct, st := math.Cos(slatTilt), math.Sin(slatTilt)
		suy := mcnfsAdd(mcnfsScale(uy, ct), mcnfsScale(uz, st))
		suz := mcnfsAdd(mcnfsScale(uy, -st), mcnfsScale(uz, ct))
		for i := 1; i <= slatCount; i++ {
			sy := upMinY + float64(i)*slatStep
			mats.secondary.addOrientedBox(toWorld(doorW*0.5, sy, 0.004), ux, suy, suz, innerW-0.02, 0.016, doorT*0.82)
		}
	}

	// Ornate strap hinges along the hinge edge (top, middle, bottom).
	hingeYs := []float64{doorH * 0.16, doorH * 0.50, doorH * 0.84}
	strapLen := doorW * 0.38
	for _, hy := range hingeYs {
		// Hinge barrel cylinder.
		mats.metal.addCylinder(toWorld(0, hy-0.04, doorT*0.5), toWorld(0, hy+0.04, doorT*0.5), 0.014, 0.014, 8, true, true)
		// Horizontal forged strap.
		addDoorBox(mats.metal, strapLen*0.5, hy, doorT*0.52, strapLen, 0.032, 0.012)
		// Fleur-de-lis / diamond spear tip at end of strap.
		addDoorBox(mats.metal, strapLen+0.016, hy, doorT*0.52, 0.038, 0.052, 0.014)
	}

	// Door handle / escutcheon plate and ring pull on the latch side.
	handleX := doorW - stileW*0.55
	handleY := doorH * 0.48
	addDoorBox(mats.metal, handleX, handleY, doorT*0.52, 0.048, 0.16, 0.012)
	addDoorBox(mats.metal, handleX, handleY, -doorT*0.52, 0.048, 0.16, 0.012)
	// Front ring pull.
	mats.metal.addTorusRing(toWorld(handleX, handleY-0.035, doorT*0.5+0.028), uz, 0.036, 0.008, 14, 6)
	// Back handle knob.
	mats.metal.addCylinder(toWorld(handleX, handleY, -doorT*0.5), toWorld(handleX, handleY, -doorT*0.5-0.04), 0.014, 0.018, 10, true, true)
}

func mcnfsBuildKneeler(mats *mcnfsMaterialSet, lay mcnfsLayout, bayCenterX, sign float64) {
	// Kneeler sits inside the penitent bay facing inward toward the partition grille (-sign in X).
	knW := lay.sideW * 0.62
	knD := lay.D * 0.54
	// Shift slightly toward the interior partition wall.
	kx := bayCenterX - sign*(lay.sideW*0.14)
	kz := -0.02

	// Kneeling platform wood base.
	baseY := lay.plinthH + 0.075
	mats.secondary.addBox(kx, baseY, kz, knW, 0.15, knD)
	// Padded kneeling cushion.
	mats.cushion.addBeveledBox(kx, lay.plinthH+0.18, kz, knW-0.04, 0.068, knD-0.04, 0.015)

	// Vertical side standards supporting the elbow prayer rail against the partition wall.
	railX := bayCenterX - sign*(lay.sideW*0.5-0.11)
	railH := 0.72
	for _, dz := range []float64{-knD*0.5 + 0.04, knD*0.5 - 0.04} {
		mats.secondary.addBox(railX, lay.plinthH+railH*0.5, kz+dz, 0.16, railH, 0.045)
	}
	// Modesty panel under the armrest.
	mats.primary.addBox(railX-sign*0.04, lay.plinthH+0.44, kz, 0.03, 0.52, knD-0.08)

	// Sloped wooden elbow shelf + padded strip.
	armY := lay.plinthH + railH + 0.02
	mats.secondary.addBox(railX, armY, kz, 0.21, 0.035, knD+0.04)
	mats.cushion.addBeveledBox(railX, armY+0.032, kz, 0.16, 0.034, knD-0.02, 0.008)
}

func mcnfsBuildCurtain(mats *mcnfsMaterialSet, lay mcnfsLayout, bayCenterX, sign float64, rng *mcnfsRNG) {
	rodY := lay.sideOpenY - 0.055
	rodZ := lay.frontZ - 0.085
	rodHalfW := lay.sideW * 0.48

	// Horizontal curtain rod & end finials.
	p0 := mcnfsVec3{bayCenterX - rodHalfW, rodY, rodZ}
	p1 := mcnfsVec3{bayCenterX + rodHalfW, rodY, rodZ}
	mats.metal.addCylinder(p0, p1, 0.013, 0.013, 10, true, true)
	// Support brackets.
	for _, bx := range []float64{bayCenterX - rodHalfW + 0.02, bayCenterX + rodHalfW - 0.02} {
		mats.metal.addBox(bx, rodY, rodZ-0.03, 0.022, 0.04, 0.06)
	}

	// Curtain rings along rod.
	ringCount := 7
	for i := 0; i < ringCount; i++ {
		t := 0.08 + 0.84*float64(i)/float64(ringCount-1)
		rx := (bayCenterX - rodHalfW) + t*(rodHalfW*2)
		mats.metal.addTorusRing(mcnfsVec3{rx, rodY, rodZ}, mcnfsVec3{1, 0, 0}, 0.021, 0.0045, 10, 6)
	}

	// Pleated privacy curtain drape hanging from the rod down to just above the plinth.
	// Leave a slight parted gap on the outer edge for visual depth and entry readability.
	topY := rodY - 0.02
	botY := lay.plinthH + 0.03
	curtainH := topY - botY
	cols := 22
	rows := 14
	phase := rng.float64() * math.Pi * 2
	pleatFreq := 6.0 * math.Pi
	pleatAmp := 0.032
	if lay.style == "baroque" {
		pleatAmp = 0.042
	}

	// Curtain spans ~86% of bay width, anchored toward the inner partition side.
	xStart := bayCenterX - rodHalfW*0.92
	xEnd := bayCenterX + rodHalfW*0.92
	if sign < 0 {
		xStart = bayCenterX - rodHalfW*0.72
	} else {
		xEnd = bayCenterX + rodHalfW*0.72
	}

	grid := make([][]uint32, rows+1)
	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows) // 0 at top, 1 at bottom
		y := topY - v*curtainH
		// Subtle gather pinch at mid-height on baroque style (tieback effect).
		gather := 1.0
		if lay.style == "baroque" {
			pinch := math.Exp(-math.Pow((v-0.58)/0.18, 2))
			gather = 1.0 - 0.22*pinch
		}
		grid[r] = make([]uint32, cols+1)
		for c := 0; c <= cols; c++ {
			u := float64(c) / float64(cols)
			// Anchor toward inner edge when gathered.
			anchorX := xEnd
			if sign > 0 {
				anchorX = xStart
			}
			rawX := xStart + u*(xEnd-xStart)
			x := anchorX + (rawX-anchorX)*gather

			fold := math.Sin(u*pleatFreq+phase) * pleatAmp * (0.55 + 0.45*v)
			sway := math.Sin(v*math.Pi) * 0.016
			z := rodZ + fold + sway

			// Compute analytic normal from partial derivatives along u and v.
			dxdu := (xEnd - xStart) * gather
			dzdu := math.Cos(u*pleatFreq+phase) * pleatFreq * pleatAmp * (0.55 + 0.45*v)
			// Tangent along u is (dxdu, 0, dzdu), tangent along -y is (0, -1, 0).
			nx, ny, nz := mcnfsNormalize3(-dzdu, 0, dxdu)
			grid[r][c] = mats.fabric.addVertex(x, y, z, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			a := grid[r][c]
			b := grid[r][c+1]
			cc := grid[r+1][c+1]
			d := grid[r+1][c]
			mats.fabric.addTri(a, d, cc)
			mats.fabric.addTri(a, cc, b)
		}
	}

	// Baroque gilded tieback cord around gathered waist.
	if lay.style == "baroque" {
		tieY := topY - 0.58*curtainH
		tieX := bayCenterX + sign*rodHalfW*0.18
		mats.trim.addTorusRing(mcnfsVec3{tieX, tieY, rodZ + 0.01}, mcnfsVec3{0, 1, 0}, 0.065, 0.012, 12, 6)
	}
}

func mcnfsBuildSanctuaryLamp(mats *mcnfsMaterialSet, lay mcnfsLayout, lit bool) {
	// Mounted centered above the priest doorway on the front header.
	lampY := lay.doorTopY + (lay.bodyTopY-lay.doorTopY)*0.56
	wallZ := lay.frontZ + 0.005
	lampZ := wallZ + 0.14

	// Wall backplate & curved/angled wrought bracket arm.
	mats.metal.addBox(0, lampY+0.02, wallZ+0.01, 0.075, 0.15, 0.02)
	mats.metal.addCylinder(mcnfsVec3{0, lampY + 0.06, wallZ + 0.015}, mcnfsVec3{0, lampY + 0.06, lampZ}, 0.012, 0.012, 8, true, true)
	mats.metal.addCylinder(mcnfsVec3{0, lampY - 0.03, wallZ + 0.015}, mcnfsVec3{0, lampY + 0.05, wallZ + 0.09}, 0.009, 0.009, 8, true, true)

	// Hanging chain/stem down to lantern cap.
	capY := lampY + 0.02
	mats.metal.addCylinder(mcnfsVec3{0, lampY + 0.06, lampZ}, mcnfsVec3{0, capY, lampZ}, 0.008, 0.008, 8, true, true)

	// Lantern cap & base bezel.
	mats.metal.addCylinder(mcnfsVec3{0, capY, lampZ}, mcnfsVec3{0, capY - 0.035, lampZ}, 0.018, 0.058, 12, true, true)
	baseY := capY - 0.155
	mats.metal.addCylinder(mcnfsVec3{0, baseY, lampZ}, mcnfsVec3{0, baseY - 0.028, lampZ}, 0.052, 0.014, 12, true, true)

	// Four vertical cage ribs around glass lantern.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		rx := math.Cos(ang) * 0.054
		rz := math.Sin(ang) * 0.054
		mats.metal.addCylinder(mcnfsVec3{rx, baseY, lampZ + rz}, mcnfsVec3{rx, capY - 0.035, lampZ + rz}, 0.005, 0.005, 6, true, true)
	}

	// Outer lantern glass cylinder.
	mats.glass.addCylinder(mcnfsVec3{0, baseY, lampZ}, mcnfsVec3{0, capY - 0.035, lampZ}, 0.048, 0.050, 12, false, false)

	// Inner sanctuary bulb/globe.
	globeY := (baseY + capY - 0.035) * 0.5
	mats.lamp.addSphere(mcnfsVec3{0, globeY, lampZ}, 0.030, 10, 8)
	if lit {
		// Inner radiant candle flame core when illuminated.
		mats.lamp.addCylinder(mcnfsVec3{0, globeY - 0.022, lampZ}, mcnfsVec3{0, globeY + 0.032, lampZ}, 0.016, 0.004, 8, true, true)
	}
}

func mcnfsBuildGothicCrown(mats *mcnfsMaterialSet, lay mcnfsLayout) {
	y := lay.bodyTopY + 0.09
	// Stepped gothic cornice molding.
	mats.primary.addBox(0, y+0.04, 0, lay.W+0.14, 0.08, lay.D+0.14)
	mats.trim.addBox(0, y+0.10, 0, lay.W+0.20, 0.05, lay.D+0.20)

	// Blind-arcade gothic crenellation frieze across front.
	friezeY := y + 0.165
	mats.secondary.addBox(0, friezeY, lay.frontZ+0.02, lay.W+0.06, 0.09, 0.06)
	dentils := 15
	for i := 0; i < dentils; i++ {
		t := (float64(i) + 0.5) / float64(dentils)
		dx := -lay.W*0.5 + t*lay.W
		mats.trim.addBox(dx, friezeY+0.01, lay.frontZ+0.055, 0.055, 0.075, 0.035)
	}

	// Triple Gothic lancet gable spires (center tallest, flanked by left & right).
	spireSpecs := []struct {
		x, w, h float64
	}{
		{x: -(lay.divX + lay.partT*0.5 + lay.sideW*0.5), w: lay.sideW * 0.84, h: 0.44},
		{x: 0, w: lay.centerW * 0.96, h: 0.64},
		{x: lay.divX + lay.partT*0.5 + lay.sideW*0.5, w: lay.sideW * 0.84, h: 0.44},
	}
	baseSpireY := y + 0.125
	for idx, sp := range spireSpecs {
		mcnfsAddTriangularGable(mats.primary, sp.x, baseSpireY, lay.frontZ-0.04, sp.w, sp.h, 0.12)
		mcnfsAddTriangularGable(mats.trim, sp.x, baseSpireY+0.02, lay.frontZ+0.028, sp.w+0.05, sp.h+0.03, 0.03)
		// Finial pinnacle post at gable apex.
		apexY := baseSpireY + sp.h
		if idx == 1 {
			// Central Gothic cross finial.
			mcnfsAddCross(mats.trim, sp.x, apexY+0.15, lay.frontZ-0.02, 0.22, 0.34, 0.032, 0.032)
		} else {
			mats.trim.addCylinder(mcnfsVec3{sp.x, apexY - 0.02, lay.frontZ - 0.02}, mcnfsVec3{sp.x, apexY + 0.16, lay.frontZ - 0.02}, 0.026, 0.005, 8, true, true)
		}
	}

	// Four corner crocketed pinnacle turrets above the front pilasters.
	postXs := []float64{-lay.W*0.5 + lay.wallT*0.5, -lay.divX, lay.divX, lay.W*0.5 - lay.wallT*0.5}
	for _, px := range postXs {
		mats.primary.addBox(px, baseSpireY+0.14, lay.frontZ-0.04, 0.09, 0.28, 0.09)
		mats.trim.addCylinder(mcnfsVec3{px, baseSpireY + 0.28, lay.frontZ - 0.04}, mcnfsVec3{px, baseSpireY + 0.50, lay.frontZ - 0.04}, 0.042, 0.006, 8, true, true)
	}
}

func mcnfsBuildBaroqueCrown(mats *mcnfsMaterialSet, lay mcnfsLayout) {
	y := lay.bodyTopY + 0.09
	// Deep multi-tiered Baroque entablature cornice.
	mats.primary.addBox(0, y+0.045, 0, lay.W+0.16, 0.09, lay.D+0.16)
	mats.trim.addBox(0, y+0.105, 0, lay.W+0.24, 0.042, lay.D+0.24)
	mats.secondary.addBox(0, y+0.14, 0, lay.W+0.10, 0.04, lay.D+0.10)

	// Scalloped curved pediment over center bay.
	pedY := y + 0.16
	mcnfsAddRoundArch(mats.primary, 0, pedY, lay.frontZ-0.04, lay.centerW*0.64, 0.34, 0.085, 0.14, 16)
	mcnfsAddRoundArch(mats.trim, 0, pedY+0.02, lay.frontZ+0.035, lay.centerW*0.67, 0.36, 0.035, 0.04, 16)
	// Pediment tympanum backing & gilded medallion cartouche.
	mats.secondary.addBox(0, pedY+0.13, lay.frontZ-0.06, lay.centerW*0.86, 0.24, 0.08)
	mats.trim.addCylinder(mcnfsVec3{0, pedY + 0.16, lay.frontZ - 0.02}, mcnfsVec3{0, pedY + 0.16, lay.frontZ + 0.035}, 0.10, 0.085, 16, true, true)

	// Gilded volute scrolls flanking the pediment over the side bays.
	for _, sign := range []float64{-1, 1} {
		sx := sign * (lay.centerW*0.58 + 0.16)
		mats.trim.addTorusRing(mcnfsVec3{sx, pedY + 0.09, lay.frontZ - 0.01}, mcnfsVec3{0, 0, 1}, 0.085, 0.026, 14, 8)
		// Outer corner baroque urn finials.
		ux := sign * (lay.W*0.5 - 0.08)
		mats.trim.addCylinder(mcnfsVec3{ux, pedY, lay.frontZ - 0.03}, mcnfsVec3{ux, pedY + 0.08, lay.frontZ - 0.03}, 0.045, 0.028, 12, true, true)
		mats.trim.addSphere(mcnfsVec3{ux, pedY + 0.14, lay.frontZ - 0.03}, 0.055, 12, 8)
		mats.trim.addCylinder(mcnfsVec3{ux, pedY + 0.19, lay.frontZ - 0.03}, mcnfsVec3{ux, pedY + 0.26, lay.frontZ - 0.03}, 0.024, 0.005, 10, true, true)
	}

	// Polished brass Latin cross crowning the pediment apex.
	mcnfsAddCross(mats.metal, 0, pedY+0.50, lay.frontZ-0.02, 0.22, 0.34, 0.030, 0.030)
}

func mcnfsBuildAbbeyCrown(mats *mcnfsMaterialSet, lay mcnfsLayout) {
	y := lay.bodyTopY + 0.09
	// Heavy corbelled limestone cornice.
	mats.trim.addBox(0, y+0.045, 0, lay.W+0.14, 0.09, lay.D+0.14)
	// Stone corbel brackets along front underside of cornice.
	corbels := 11
	for i := 0; i < corbels; i++ {
		t := (float64(i) + 0.5) / float64(corbels)
		cx := -lay.W*0.48 + t*(lay.W*0.96)
		mats.trim.addBox(cx, y-0.03, lay.frontZ+0.03, 0.065, 0.075, 0.07)
	}

	// Heavy pitched stone gable hood spanning the booth.
	gableBaseY := y + 0.09
	gableH := 0.42
	mcnfsAddTriangularGable(mats.primary, 0, gableBaseY, 0, lay.W+0.06, gableH, lay.D+0.06)

	// Sloped stone coping slabs on left & right roof pitches.
	halfSpan := (lay.W + 0.18) * 0.5
	slopeLen := math.Sqrt(halfSpan*halfSpan + gableH*gableH)
	slopeAng := math.Atan2(gableH, halfSpan)
	for _, sign := range []float64{-1, 1} {
		ang := -sign * slopeAng
		ux := mcnfsVec3{math.Cos(ang), math.Sin(ang), 0}
		uy := mcnfsVec3{-math.Sin(ang), math.Cos(ang), 0}
		uz := mcnfsVec3{0, 0, 1}
		center := mcnfsVec3{sign * halfSpan * 0.5, gableBaseY + gableH*0.5 + 0.035, 0}
		mats.trim.addOrientedBox(center, ux, uy, uz, slopeLen+0.08, 0.065, lay.D+0.18)
	}

	// Carved monastic wheel-cross at gable apex.
	crossY := gableBaseY + gableH + 0.16
	mcnfsAddCross(mats.trim, 0, crossY, lay.frontZ-0.08, 0.24, 0.34, 0.042, 0.045)
	mats.trim.addTorusRing(mcnfsVec3{0, crossY + 0.03, lay.frontZ - 0.08}, mcnfsVec3{0, 0, 1}, 0.082, 0.018, 14, 6)
}

// ============================================================================
// Architectural Primitives
// ============================================================================

func mcnfsAddCross(sm *mcnfsSubmesh, cx, cy, cz, armW, totalH, thickness, depth float64) {
	sm.addBox(cx, cy, cz, thickness, totalH, depth)
	sm.addBox(cx, cy+totalH*0.14, cz, armW, thickness, depth)
}

func mcnfsAddTriangularGable(sm *mcnfsSubmesh, cx, baseY, cz, width, height, depth float64) {
	hw := width * 0.5
	hd := depth * 0.5
	// Front face (+Z)
	v0 := sm.addVertex(cx-hw, baseY, cz+hd, 0, 0, 1, 0, 0)
	v1 := sm.addVertex(cx+hw, baseY, cz+hd, 0, 0, 1, 1, 0)
	v2 := sm.addVertex(cx, baseY+height, cz+hd, 0, 0, 1, 0.5, 1)
	sm.addTri(v0, v1, v2)

	// Back face (-Z)
	b0 := sm.addVertex(cx+hw, baseY, cz-hd, 0, 0, -1, 0, 0)
	b1 := sm.addVertex(cx-hw, baseY, cz-hd, 0, 0, -1, 1, 0)
	b2 := sm.addVertex(cx, baseY+height, cz-hd, 0, 0, -1, 0.5, 1)
	sm.addTri(b0, b1, b2)

	// Left slope face
	lnx, lny, lnz := mcnfsNormalize3(-height, hw, 0)
	sm.addQuad(
		mcnfsVec3{cx - hw, baseY, cz - hd},
		mcnfsVec3{cx - hw, baseY, cz + hd},
		mcnfsVec3{cx, baseY + height, cz + hd},
		mcnfsVec3{cx, baseY + height, cz - hd},
		mcnfsVec3{lnx, lny, lnz}, 0, 0, 1, 1,
	)

	// Right slope face
	rnx, rny, rnz := mcnfsNormalize3(height, hw, 0)
	sm.addQuad(
		mcnfsVec3{cx + hw, baseY, cz + hd},
		mcnfsVec3{cx + hw, baseY, cz - hd},
		mcnfsVec3{cx, baseY + height, cz - hd},
		mcnfsVec3{cx, baseY + height, cz + hd},
		mcnfsVec3{rnx, rny, rnz}, 0, 0, 1, 1,
	)

	// Bottom face
	sm.addQuad(
		mcnfsVec3{cx - hw, baseY, cz - hd},
		mcnfsVec3{cx + hw, baseY, cz - hd},
		mcnfsVec3{cx + hw, baseY, cz + hd},
		mcnfsVec3{cx - hw, baseY, cz + hd},
		mcnfsVec3{0, -1, 0}, 0, 0, 1, 1,
	)
}

func mcnfsAddRoundArch(sm *mcnfsSubmesh, cx, baseY, cz, rx, ry, thickness, depth float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		p0 := mcnfsVec3{cx - rx*math.Cos(a0), baseY + ry*math.Sin(a0), cz}
		p1 := mcnfsVec3{cx - rx*math.Cos(a1), baseY + ry*math.Sin(a1), cz}
		dir := mcnfsSub(p1, p0)
		segLen := math.Sqrt(dir.x*dir.x + dir.y*dir.y + dir.z*dir.z)
		if segLen < 1e-6 {
			continue
		}
		ux := mcnfsUnit(dir)
		uz := mcnfsVec3{0, 0, 1}
		uy := mcnfsUnit(mcnfsCross(uz, ux))
		mid := mcnfsScale(mcnfsAdd(p0, p1), 0.5)
		sm.addOrientedBox(mid, ux, uy, uz, segLen+thickness*0.35, thickness, depth)
	}
}

func mcnfsAddPointedArch(sm *mcnfsSubmesh, cx, baseY, cz, halfSpan, rise, thickness, depth float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	// Two symmetric pointed-arch curves meeting at (cx, baseY + rise).
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			pt := func(t float64) mcnfsVec3 {
				// Quadratic Bezier from springer (cx + sign*halfSpan, baseY) via high shoulder to apex (cx, baseY + rise).
				x0, y0 := cx+sign*halfSpan, baseY
				x1, y1 := cx+sign*halfSpan*0.62, baseY+rise*0.78
				x2, y2 := cx, baseY+rise
				mt := 1 - t
				return mcnfsVec3{
					x: mt*mt*x0 + 2*mt*t*x1 + t*t*x2,
					y: mt*mt*y0 + 2*mt*t*y1 + t*t*y2,
					z: cz,
				}
			}
			p0, p1 := pt(t0), pt(t1)
			dir := mcnfsSub(p1, p0)
			segLen := math.Sqrt(dir.x*dir.x + dir.y*dir.y + dir.z*dir.z)
			if segLen < 1e-6 {
				continue
			}
			ux := mcnfsUnit(dir)
			uz := mcnfsVec3{0, 0, 1}
			uy := mcnfsUnit(mcnfsCross(uz, ux))
			mid := mcnfsScale(mcnfsAdd(p0, p1), 0.5)
			sm.addOrientedBox(mid, ux, uy, uz, segLen+thickness*0.35, thickness, depth)
		}
	}
}

// ============================================================================
// Low-Level Mesh Builder & Math Helpers (all prefixed with mcnfs)
// ============================================================================

type mcnfsVec3 struct {
	x, y, z float64
}

func mcnfsAdd(a, b mcnfsVec3) mcnfsVec3           { return mcnfsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mcnfsSub(a, b mcnfsVec3) mcnfsVec3           { return mcnfsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mcnfsScale(a mcnfsVec3, s float64) mcnfsVec3 { return mcnfsVec3{a.x * s, a.y * s, a.z * s} }

func mcnfsCross(a, b mcnfsVec3) mcnfsVec3 {
	return mcnfsVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcnfsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcnfsUnit(v mcnfsVec3) mcnfsVec3 {
	x, y, z := mcnfsNormalize3(v.x, v.y, v.z)
	return mcnfsVec3{x, y, z}
}

func mcnfsOrthoBasis(axis mcnfsVec3) (u, v, w mcnfsVec3) {
	w = mcnfsUnit(axis)
	ref := mcnfsVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcnfsVec3{1, 0, 0}
	}
	u = mcnfsUnit(mcnfsCross(ref, w))
	v = mcnfsUnit(mcnfsCross(w, u))
	return u, v, w
}

type mcnfsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcnfsSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcnfsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcnfsSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcnfsSubmesh) addQuad(p0, p1, p2, p3, n mcnfsVec3, u0, v0, u1, v1 float64) {
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u1, v1)
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mcnfsSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	m.addQuad(mcnfsVec3{x0, y0, z1}, mcnfsVec3{x1, y0, z1}, mcnfsVec3{x1, y1, z1}, mcnfsVec3{x0, y1, z1}, mcnfsVec3{0, 0, 1}, 0, 0, sx, sy)
	m.addQuad(mcnfsVec3{x1, y0, z0}, mcnfsVec3{x0, y0, z0}, mcnfsVec3{x0, y1, z0}, mcnfsVec3{x1, y1, z0}, mcnfsVec3{0, 0, -1}, 0, 0, sx, sy)
	m.addQuad(mcnfsVec3{x1, y0, z1}, mcnfsVec3{x1, y0, z0}, mcnfsVec3{x1, y1, z0}, mcnfsVec3{x1, y1, z1}, mcnfsVec3{1, 0, 0}, 0, 0, sz, sy)
	m.addQuad(mcnfsVec3{x0, y0, z0}, mcnfsVec3{x0, y0, z1}, mcnfsVec3{x0, y1, z1}, mcnfsVec3{x0, y1, z0}, mcnfsVec3{-1, 0, 0}, 0, 0, sz, sy)
	m.addQuad(mcnfsVec3{x0, y1, z1}, mcnfsVec3{x1, y1, z1}, mcnfsVec3{x1, y1, z0}, mcnfsVec3{x0, y1, z0}, mcnfsVec3{0, 1, 0}, 0, 0, sx, sz)
	m.addQuad(mcnfsVec3{x0, y0, z0}, mcnfsVec3{x1, y0, z0}, mcnfsVec3{x1, y0, z1}, mcnfsVec3{x0, y0, z1}, mcnfsVec3{0, -1, 0}, 0, 0, sx, sz)
}

func (m *mcnfsSubmesh) addOrientedBox(center, ux, uy, uz mcnfsVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	ux = mcnfsUnit(ux)
	uy = mcnfsUnit(uy)
	uz = mcnfsUnit(uz)
	hx := mcnfsScale(ux, sx*0.5)
	hy := mcnfsScale(uy, sy*0.5)
	hz := mcnfsScale(uz, sz*0.5)

	pt := func(ax, ay, az float64) mcnfsVec3 {
		return mcnfsAdd(center, mcnfsAdd(mcnfsScale(hx, ax), mcnfsAdd(mcnfsScale(hy, ay), mcnfsScale(hz, az))))
	}

	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz, 0, 0, 1, 1)
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mcnfsScale(uz, -1), 0, 0, 1, 1)
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux, 0, 0, 1, 1)
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mcnfsScale(ux, -1), 0, 0, 1, 1)
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy, 0, 0, 1, 1)
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mcnfsScale(uy, -1), 0, 0, 1, 1)
}

func (m *mcnfsSubmesh) addBeveledBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	if bevel <= 0 || bevel*2.4 >= sx || bevel*2.4 >= sy || bevel*2.4 >= sz {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	m.addBox(cx, cy, cz, sx, sy-bevel*2, sz)
	m.addBox(cx, cy, cz, sx-bevel*2, sy, sz-bevel*2)
	m.addBox(cx, cy, cz, sx-bevel, sy-bevel, sz-bevel)
}

func (m *mcnfsSubmesh) addCylinder(p0, p1 mcnfsVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mcnfsSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 {
		return
	}
	u, v, w := mcnfsOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcnfsAdd(mcnfsScale(u, ca), mcnfsScale(v, sa))
		n := mcnfsUnit(mcnfsAdd(radial, mcnfsScale(w, slope)))

		v0 := mcnfsAdd(p0, mcnfsScale(radial, r0))
		v1 := mcnfsAdd(p1, mcnfsScale(radial, r1))
		ring0[i] = m.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mcnfsScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mcnfsAdd(p0, mcnfsAdd(mcnfsScale(u, ca*r0), mcnfsScale(v, sa*r0)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mcnfsAdd(p1, mcnfsAdd(mcnfsScale(u, ca*r1), mcnfsScale(v, sa*r1)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func (m *mcnfsSubmesh) addSphere(center mcnfsVec3, radius float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := cp*ct, sp, cp*st
			if r == 0 {
				nx, ny, nz = 0, -1, 0
			} else if r == rings {
				nx, ny, nz = 0, 1, 0
			}
			grid[r][s] = m.addVertex(center.x+radius*cp*ct, center.y+radius*sp, center.z+radius*cp*st, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r][s+1]
			c := grid[r+1][s+1]
			d := grid[r+1][s]
			m.addTri(a, c, b)
			m.addTri(a, d, c)
		}
	}
}

func (m *mcnfsSubmesh) addTorusRing(center, axis mcnfsVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	uAxis, vAxis, wAxis := mcnfsOrthoBasis(axis)
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		a := u * 2 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		radial := mcnfsAdd(mcnfsScale(uAxis, ca), mcnfsScale(vAxis, sa))
		ringCenter := mcnfsAdd(center, mcnfsScale(radial, majorR))
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			b := v * 2 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			n := mcnfsAdd(mcnfsScale(radial, cb), mcnfsScale(wAxis, sb))
			pt := mcnfsAdd(ringCenter, mcnfsScale(n, minorR))
			grid[i][j] = m.addVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func mcnfsComputeBounds(subs []*mcnfsSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	any := false
	for _, sm := range subs {
		for _, v := range sm.positions {
			any = true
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
	if !any {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

type mcnfsRNG struct {
	state uint64
}

func mcnfsNewRNG(seed int64) *mcnfsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcnfsRNG{state: s}
}

func (r *mcnfsRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mcnfsRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func mcnfsRound4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func mcnfsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mcnfsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshconfessional-*.tmp")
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
