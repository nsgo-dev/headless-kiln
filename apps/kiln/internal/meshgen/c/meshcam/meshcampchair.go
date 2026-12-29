package meshcam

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
	mcpchDefaultStyle = "folding"
	mcpchDefaultSeed  = int64(1)
)

var MeshcampchairCommand = &clikit.Command{
	Name:    "meshcampchair",
	Summary: "Generate procedural folding canvas camp chair, wooden director's chair, and Adirondack firepit chair GLBs",
	Define:  mcpchDefine,
}

type mcpchOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Folded bool
	Mug    bool
	Seed   int64
}

type mcpchReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Folded    bool       `json:"folded"`
	Mug       bool       `json:"mug"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcpchResult struct {
	clikit.Result
	mcpchReport
}

func mcpchDefaultOptions() mcpchOptions {
	return mcpchOptions{
		Style:  mcpchDefaultStyle,
		Width:  0,
		Depth:  0,
		Height: 0,
		Folded: false,
		Mug:    true,
		Seed:   mcpchDefaultSeed,
	}
}

func mcpchDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mcpchDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		folded  bool
		mug     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "camp chair `style`: folding, director, or adirondack")
	fs.Float64Var(&width, "width", defaults.Width, "target overall `width` in meters (0 uses style default; 0.15..3.0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "target overall `depth` in meters (0 uses style default; 0.15..3.0)")
	fs.Float64Var(&height, "height", defaults.Height, "target overall `height` in meters (0 uses style default; 0.4..3.0)")
	fs.BoolVar(&folded, "folded", defaults.Folded, "generate collapsed stowed transport state instead of deployed")
	fs.BoolVar(&mug, "mug", defaults.Mug, "include enamel camp mug in cupholder or on armrest")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for fabric and enamel color variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh campchair takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh campchair needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "folding", "director", "adirondack":
		default:
			return clikit.Usagef("-style must be folding, director, or adirondack, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 0.15 || width > 3.0)) {
			return clikit.Usagef("-width must be 0 or in [0.15, 3.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < 0.15 || depth > 3.0)) {
			return clikit.Usagef("-depth must be 0 or in [0.15, 3.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 0.4 || height > 3.0)) {
			return clikit.Usagef("-height must be 0 or in [0.4, 3.0], got %v", height)
		}

		opts := mcpchOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Folded: folded,
			Mug:    mug,
			Seed:   seed,
		}

		rep, err := mcpchWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcpchResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcampchair"},
			mcpchReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, folded=%t, mug=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Folded, rep.Mug, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material buckets & scene assembly ---

type mcpchMaterials struct {
	fabric     *mcpchSubmesh
	fabricTrim *mcpchSubmesh
	meshNet    *mcpchSubmesh
	steel      *mcpchSubmesh
	plastic    *mcpchSubmesh
	wood       *mcpchSubmesh
	woodDark   *mcpchSubmesh
	brass      *mcpchSubmesh
	enamel     *mcpchSubmesh
	enamelRim  *mcpchSubmesh
	coffee     *mcpchSubmesh
}

func mcpchNewMaterials() *mcpchMaterials {
	return &mcpchMaterials{
		fabric:     &mcpchSubmesh{},
		fabricTrim: &mcpchSubmesh{},
		meshNet:    &mcpchSubmesh{},
		steel:      &mcpchSubmesh{},
		plastic:    &mcpchSubmesh{},
		wood:       &mcpchSubmesh{},
		woodDark:   &mcpchSubmesh{},
		brass:      &mcpchSubmesh{},
		enamel:     &mcpchSubmesh{},
		enamelRim:  &mcpchSubmesh{},
		coffee:     &mcpchSubmesh{},
	}
}

func (m *mcpchMaterials) allSubmeshes() []*mcpchSubmesh {
	return []*mcpchSubmesh{
		m.fabric,
		m.fabricTrim,
		m.meshNet,
		m.steel,
		m.plastic,
		m.wood,
		m.woodDark,
		m.brass,
		m.enamel,
		m.enamelRim,
		m.coffee,
	}
}

func mcpchBuild(opts mcpchOptions) (*scenemodel.Built, mcpchReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	switch style {
	case "folding", "director", "adirondack":
	default:
		return nil, mcpchReport{}, fmt.Errorf("gen mesh campchair: unknown style %q", opts.Style)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return nil, mcpchReport{}, errors.New("gen mesh campchair: width must be finite and >= 0")
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 {
		return nil, mcpchReport{}, errors.New("gen mesh campchair: depth must be finite and >= 0")
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return nil, mcpchReport{}, errors.New("gen mesh campchair: height must be finite and >= 0")
	}

	rng := mcpchNewRNG(opts.Seed)
	mats := mcpchNewMaterials()

	switch style {
	case "folding":
		mcpchBuildFolding(mats, opts, rng)
	case "director":
		mcpchBuildDirector(mats, opts, rng)
	case "adirondack":
		mcpchBuildAdirondack(mats, opts, rng)
	}

	allSubs := mats.allSubmeshes()

	// Apply optional non-uniform target scaling.
	rawMin, rawMax := mcpchComputeBounds(allSubs)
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
	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		for _, sub := range allSubs {
			sub.scaleNonUniform(sx, sy, sz)
		}
	}

	// Ground cleanly onto Y=0.
	curMin, _ := mcpchComputeBounds(allSubs)
	if !math.IsInf(curMin[1], 0) && curMin[1] != 0 {
		shift := float32(-curMin[1])
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	fabricColor, fabricRough := mcpchPickFabricMaterial(style, rng)
	woodColor, woodRough, woodDarkColor := mcpchPickWoodMaterial(style, rng)
	enamelColor := mcpchPickEnamelColor(rng)

	type matEntry struct {
		sub *mcpchSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: mats.fabric,
			mat: scenemodel.Material{
				Name:        "campchair_fabric",
				DoubleSided: true,
				BaseColor:   fabricColor,
				Roughness:   fabricRough,
				Metallic:    0.02,
			},
		},
		{
			sub: mats.fabricTrim,
			mat: scenemodel.Material{
				Name:      "campchair_fabric_trim",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.03,
			},
		},
		{
			sub: mats.meshNet,
			mat: scenemodel.Material{
				Name:      "campchair_mesh_net",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.10, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "campchair_steel",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.78,
			},
		},
		{
			sub: mats.plastic,
			mat: scenemodel.Material{
				Name:      "campchair_plastic",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.10, W: 1.0},
				Roughness: 0.58,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.wood,
			mat: scenemodel.Material{
				Name:      "campchair_wood",
				BaseColor: woodColor,
				Roughness: woodRough,
				Metallic:  0.03,
			},
		},
		{
			sub: mats.woodDark,
			mat: scenemodel.Material{
				Name:      "campchair_wood_dark",
				BaseColor: woodDarkColor,
				Roughness: woodRough + 0.06,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.brass,
			mat: scenemodel.Material{
				Name:      "campchair_brass",
				BaseColor: math3d.Vec4{X: 0.74, Y: 0.58, Z: 0.24, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.90,
			},
		},
		{
			sub: mats.enamel,
			mat: scenemodel.Material{
				Name:      "campchair_enamel",
				BaseColor: enamelColor,
				Roughness: 0.22,
				Metallic:  0.12,
			},
		},
		{
			sub: mats.enamelRim,
			mat: scenemodel.Material{
				Name:      "campchair_enamel_rim",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.77, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.88,
			},
		},
		{
			sub: mats.coffee,
			mat: scenemodel.Material{
				Name:      "campchair_coffee",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.06, Z: 0.03, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "campchair_" + style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcpchReport{}, fmt.Errorf("gen mesh campchair: build scene graph: %w", err)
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

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := mcpchComputeBounds(allSubs)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}
	bMin = mcpchCleanVec3(bMin)
	bMax = mcpchCleanVec3(bMax)

	rep := mcpchReport{
		Style:     style,
		Width:     mcpchRound4(bMax[0] - bMin[0]),
		Depth:     mcpchRound4(bMax[2] - bMin[2]),
		Height:    mcpchRound4(bMax[1] - bMin[1]),
		Folded:    opts.Folded,
		Mug:       opts.Mug,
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

func mcpchPickFabricMaterial(style string, rng *mcpchRNG) (math3d.Vec4, float32) {
	switch style {
	case "director":
		palettes := []math3d.Vec4{
			{X: 0.68, Y: 0.61, Z: 0.45, W: 1.0}, // warm safari khaki
			{X: 0.34, Y: 0.37, Z: 0.24, W: 1.0}, // field olive canvas
			{X: 0.78, Y: 0.74, Z: 0.64, W: 1.0}, // natural sailcloth
			{X: 0.16, Y: 0.21, Z: 0.30, W: 1.0}, // marine navy canvas
		}
		return palettes[rng.nextInt(len(palettes))], 0.88
	case "adirondack":
		palettes := []math3d.Vec4{
			{X: 0.52, Y: 0.20, Z: 0.13, W: 1.0}, // cabin rust cushion
			{X: 0.18, Y: 0.30, Z: 0.22, W: 1.0}, // pine tartan cushion
			{X: 0.22, Y: 0.29, Z: 0.38, W: 1.0}, // lake slate cushion
		}
		return palettes[rng.nextInt(len(palettes))], 0.86
	default:
		palettes := []math3d.Vec4{
			{X: 0.21, Y: 0.28, Z: 0.17, W: 1.0}, // rugged olive ripstop
			{X: 0.14, Y: 0.21, Z: 0.34, W: 1.0}, // camp navy ripstop
			{X: 0.64, Y: 0.26, Z: 0.10, W: 1.0}, // burnt camp orange
			{X: 0.15, Y: 0.26, Z: 0.21, W: 1.0}, // pine forest green
		}
		return palettes[rng.nextInt(len(palettes))], 0.84
	}
}

func mcpchPickWoodMaterial(style string, rng *mcpchRNG) (math3d.Vec4, float32, math3d.Vec4) {
	if style == "director" {
		// Varnished hardwood (teak / warm beech / walnut)
		shift := rng.rangeF(-0.03, 0.03)
		main := math3d.Vec4{
			X: float32(0.45 + shift),
			Y: float32(0.27 + shift*0.6),
			Z: float32(0.14 + shift*0.3),
			W: 1.0,
		}
		dark := math3d.Vec4{
			X: float32(0.30 + shift*0.5),
			Y: float32(0.17 + shift*0.3),
			Z: float32(0.09 + shift*0.2),
			W: 1.0,
		}
		return main, 0.42, dark
	}
	// Weathered lakeside cedar for Adirondack
	shift := rng.rangeF(-0.04, 0.04)
	main := math3d.Vec4{
		X: float32(0.54 + shift),
		Y: float32(0.35 + shift*0.7),
		Z: float32(0.21 + shift*0.5),
		W: 1.0,
	}
	dark := math3d.Vec4{
		X: float32(0.37 + shift*0.5),
		Y: float32(0.23 + shift*0.4),
		Z: float32(0.13 + shift*0.3),
		W: 1.0,
	}
	return main, 0.68, dark
}

func mcpchPickEnamelColor(rng *mcpchRNG) math3d.Vec4 {
	palettes := []math3d.Vec4{
		{X: 0.12, Y: 0.28, Z: 0.56, W: 1.0}, // speckled cobalt camp mug
		{X: 0.66, Y: 0.14, Z: 0.12, W: 1.0}, // trail crimson enamel
		{X: 0.14, Y: 0.38, Z: 0.24, W: 1.0}, // alpine green enamel
		{X: 0.84, Y: 0.80, Z: 0.72, W: 1.0}, // vintage cream enamel
	}
	return palettes[rng.nextInt(len(palettes))]
}

func mcpchWriteGLB(outPath string, opts mcpchOptions) (mcpchReport, error) {
	built, rep, err := mcpchBuild(opts)
	if err != nil {
		return mcpchReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcpchReport{}, fmt.Errorf("gen mesh campchair: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcpchReport{}, fmt.Errorf("gen mesh campchair: mkdir: %w", err)
	}
	if err := mcpchWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcpchReport{}, fmt.Errorf("gen mesh campchair: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcpchWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcampchair-*.tmp")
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

// --- Style 1: Quad-Folding Canvas Camp Chair ---

func mcpchBuildFolding(mats *mcpchMaterials, opts mcpchOptions, rng *mcpchRNG) {
	if opts.Folded {
		mcpchBuildFoldingStowed(mats, opts, rng)
		return
	}

	const (
		halfW    = 0.275 // seat frame half-width (total chair ~0.80m with arms)
		frontZ   = 0.24
		rearZ    = -0.23
		seatY    = 0.44
		armY     = 0.64
		backTopY = 0.94
		backTopZ = -0.35
		tubeR    = 0.0095
	)

	// 4 grounded corner foot hubs at y = 0.
	feet := [4]mcpchVec3{
		{-halfW, 0.02, frontZ}, // front-left
		{halfW, 0.02, frontZ},  // front-right
		{-halfW, 0.02, rearZ},  // rear-left
		{halfW, 0.02, rearZ},   // rear-right
	}
	for _, f := range feet {
		// Wide circular plastic foot pad resting on y = 0.
		mcpchAddCylinderBetween(mats.plastic, mcpchVec3{f.x, 0, f.z}, mcpchVec3{f.x, 0.014, f.z}, 0.028, 0.024, 14, true)
		// Molded socket hub housing.
		mcpchAddCylinderBetween(mats.plastic, mcpchVec3{f.x, 0.014, f.z}, mcpchVec3{f.x, 0.046, f.z}, 0.019, 0.017, 12, true)
	}

	// 4 upper seat corner hubs at y = seatY.
	uppers := [4]mcpchVec3{
		{-halfW, seatY, frontZ},
		{halfW, seatY, frontZ},
		{-halfW, seatY, rearZ},
		{halfW, seatY, rearZ},
	}
	for _, u := range uppers {
		mcpchAddCylinderBetween(mats.plastic, mcpchVec3{u.x, u.y - 0.024, u.z}, mcpchVec3{u.x, u.y + 0.022, u.z}, 0.018, 0.018, 12, true)
	}

	// Quad scissor X-frames on front, rear, left, and right faces.
	xPairs := [][4]mcpchVec3{
		{feet[0], uppers[1], feet[1], uppers[0]}, // front X
		{feet[2], uppers[3], feet[3], uppers[2]}, // rear X
		{feet[0], uppers[2], feet[2], uppers[0]}, // left X
		{feet[1], uppers[3], feet[3], uppers[1]}, // right X
	}
	for idx, xp := range xPairs {
		// Offset crossing tubes slightly so they pass cleanly without z-fighting.
		off := mcpchVec3{0, 0, 0.008}
		if idx >= 2 {
			off = mcpchVec3{0.008, 0, 0}
		}
		a0, a1 := mcpchAdd(xp[0], off), mcpchAdd(xp[1], off)
		b0, b1 := mcpchSub(xp[2], off), mcpchSub(xp[3], off)
		mcpchAddCylinderBetween(mats.steel, a0, a1, tubeR, tubeR, 10, false)
		mcpchAddCylinderBetween(mats.steel, b0, b1, tubeR, tubeR, 10, false)

		// Center scissor pivot rivet + washer.
		mid := mcpchScale(mcpchAdd(mcpchAdd(xp[0], xp[1]), mcpchAdd(xp[2], xp[3])), 0.25)
		pinDir := mcpchUnit(off)
		mcpchAddCylinderBetween(mats.plastic, mcpchSub(mid, mcpchScale(pinDir, 0.016)), mcpchAdd(mid, mcpchScale(pinDir, 0.016)), 0.013, 0.013, 10, true)
		mcpchAddCylinderBetween(mats.brass, mcpchSub(mid, mcpchScale(pinDir, 0.020)), mcpchAdd(mid, mcpchScale(pinDir, 0.020)), 0.006, 0.006, 8, true)
	}

	// Front armrest support posts rising from front hubs to armY, flared slightly outward.
	frontArmTopL := mcpchVec3{-halfW - 0.055, armY, frontZ + 0.02}
	frontArmTopR := mcpchVec3{halfW + 0.055, armY, frontZ + 0.02}
	mcpchAddCylinderBetween(mats.steel, uppers[0], frontArmTopL, tubeR, tubeR, 10, false)
	mcpchAddCylinderBetween(mats.steel, uppers[1], frontArmTopR, tubeR, tubeR, 10, false)
	// Molded armrest post caps.
	mcpchAddCylinderBetween(mats.plastic, mcpchSub(frontArmTopL, mcpchVec3{0, 0.018, 0}), mcpchAdd(frontArmTopL, mcpchVec3{0, 0.012, 0}), 0.015, 0.013, 12, true)
	mcpchAddCylinderBetween(mats.plastic, mcpchSub(frontArmTopR, mcpchVec3{0, 0.018, 0}), mcpchAdd(frontArmTopR, mcpchVec3{0, 0.012, 0}), 0.015, 0.013, 12, true)

	// Rear backrest poles rising from rear hubs to backTopY with ergonomic recline.
	rearTopL := mcpchVec3{-halfW - 0.025, backTopY, backTopZ}
	rearTopR := mcpchVec3{halfW + 0.025, backTopY, backTopZ}
	mcpchAddCylinderBetween(mats.steel, uppers[2], rearTopL, tubeR*1.05, tubeR*1.05, 10, false)
	mcpchAddCylinderBetween(mats.steel, uppers[3], rearTopR, tubeR*1.05, tubeR*1.05, 10, false)
	mcpchAddCylinderBetween(mats.plastic, mcpchSub(rearTopL, mcpchVec3{0, 0.015, 0}), mcpchAdd(rearTopL, mcpchVec3{0, 0.014, 0}), 0.015, 0.012, 12, true)
	mcpchAddCylinderBetween(mats.plastic, mcpchSub(rearTopR, mcpchVec3{0, 0.015, 0}), mcpchAdd(rearTopR, mcpchVec3{0, 0.014, 0}), 0.015, 0.012, 12, true)

	// Taut contoured sling seat canvas with gentle ergonomic hammock sag.
	const (
		seatSegU = 10
		seatSegV = 8
	)
	seatGrid := make([][]mcpchVec3, seatSegV+1)
	for iv := 0; iv <= seatSegV; iv++ {
		v := float64(iv) / float64(seatSegV) // 0=rear, 1=front
		z := rearZ + (frontZ-rearZ)*v
		seatGrid[iv] = make([]mcpchVec3, seatSegU+1)
		for iu := 0; iu <= seatSegU; iu++ {
			u := float64(iu) / float64(seatSegU) // 0=left, 1=right
			x := -halfW + (2*halfW)*u
			// Subtle center dip + front thigh roll.
			sagU := math.Sin(math.Pi * u)
			sagV := math.Sin(math.Pi * v)
			y := seatY + 0.008 - 0.036*sagU*sagV
			if v > 0.85 {
				t := (v - 0.85) / 0.15
				y -= 0.014 * t * t
			}
			seatGrid[iv][iu] = mcpchVec3{x, y, z}
		}
	}
	mcpchAddThickPatch(mats.fabric, seatGrid, 0.012)

	// Front & side webbing trim along seat edges.
	mcpchAddBox(mats.fabricTrim, mcpchVec3{0, seatY - 0.002, frontZ + 0.004}, mcpchVec3{halfW*2 + 0.01, 0.018, 0.014})

	// Contoured reclined backrest canvas sling.
	const (
		backSegU = 10
		backSegV = 10
	)
	backGrid := make([][]mcpchVec3, backSegV+1)
	for iv := 0; iv <= backSegV; iv++ {
		v := float64(iv) / float64(backSegV) // 0=bottom, 1=top
		leftPt := mcpchLerp(uppers[2], rearTopL, 0.04+0.93*v)
		rightPt := mcpchLerp(uppers[3], rearTopR, 0.04+0.93*v)
		backGrid[iv] = make([]mcpchVec3, backSegU+1)
		for iu := 0; iu <= backSegU; iu++ {
			u := float64(iu) / float64(backSegU)
			p := mcpchLerp(leftPt, rightPt, u)
			// Ergonomic horizontal cup curve into the backrest.
			cup := math.Sin(math.Pi*u) * math.Sin(math.Pi*v)
			p.z -= 0.042 * cup
			backGrid[iv][iu] = p
		}
	}
	mcpchAddThickPatch(mats.fabric, backGrid, 0.014)

	// Padded headrest bolster & webbing binding along top of backrest.
	topL := mcpchLerp(uppers[2], rearTopL, 0.94)
	topR := mcpchLerp(uppers[3], rearTopR, 0.94)
	mcpchAddCylinderBetween(mats.fabric, topL, topR, 0.022, 0.022, 10, true)
	mcpchAddCylinderBetween(mats.fabricTrim, mcpchAdd(topL, mcpchVec3{0, 0.018, 0}), mcpchAdd(topR, mcpchVec3{0, 0.018, 0}), 0.008, 0.008, 8, true)

	// Side canvas pole sleeves along rear uprights.
	mcpchAddCylinderBetween(mats.fabricTrim, mcpchLerp(uppers[2], rearTopL, 0.06), mcpchLerp(uppers[2], rearTopL, 0.95), 0.015, 0.015, 10, true)
	mcpchAddCylinderBetween(mats.fabricTrim, mcpchLerp(uppers[3], rearTopR, 0.06), mcpchLerp(uppers[3], rearTopR, 0.95), 0.015, 0.015, 10, true)

	// Soft fabric armrests spanning rear poles to front armrest posts.
	rearArmL := mcpchLerp(uppers[2], rearTopL, 0.40)
	rearArmR := mcpchLerp(uppers[3], rearTopR, 0.40)
	mcpchBuildFabricArmrest(mats, rearArmL, frontArmTopL, -1)
	mcpchBuildFabricArmrest(mats, rearArmR, frontArmTopR, 1)

	// Integrated mesh cupholder at the front of the right armrest.
	cupCenter := mcpchVec3{frontArmTopR.x + 0.022, armY - 0.004, frontArmTopR.z + 0.055}
	mcpchAddHollowCylinder(mats.fabricTrim, mcpchVec3{cupCenter.x, cupCenter.y - 0.016, cupCenter.z}, 0.052, 0.044, 0.020, 18)
	mcpchAddHollowCylinder(mats.meshNet, mcpchVec3{cupCenter.x, cupCenter.y - 0.112, cupCenter.z}, 0.046, 0.041, 0.098, 16)
	mcpchAddCylinderBetween(mats.fabricTrim, mcpchVec3{cupCenter.x, cupCenter.y - 0.116, cupCenter.z}, mcpchVec3{cupCenter.x, cupCenter.y - 0.110, cupCenter.z}, 0.044, 0.044, 16, true)

	// Hanging mesh side organizer pouch on the outer left armrest.
	pouchCenter := mcpchVec3{frontArmTopL.x - 0.032, armY - 0.105, (rearArmL.z + frontArmTopL.z) * 0.5}
	mcpchAddBox(mats.fabric, pouchCenter, mcpchVec3{0.018, 0.15, 0.21})
	mcpchAddBox(mats.meshNet, mcpchAdd(pouchCenter, mcpchVec3{-0.011, -0.015, 0}), mcpchVec3{0.008, 0.11, 0.19})
	mcpchAddBox(mats.fabricTrim, mcpchAdd(pouchCenter, mcpchVec3{-0.006, 0.075, 0}), mcpchVec3{0.022, 0.014, 0.215})

	// Optional camp enamel mug seated inside the right cupholder.
	if opts.Mug {
		mugBase := mcpchVec3{cupCenter.x, cupCenter.y - 0.108, cupCenter.z}
		yaw := rng.rangeF(-0.55, 0.55)
		mcpchAddCampMug(mats, mugBase, yaw)
	}
}

func mcpchBuildFabricArmrest(mats *mcpchMaterials, rearPt, frontPt mcpchVec3, side float64) {
	// Collar around rear pole.
	mcpchAddCylinderBetween(mats.plastic, mcpchSub(rearPt, mcpchVec3{0, 0.014, 0}), mcpchAdd(rearPt, mcpchVec3{0, 0.014, 0}), 0.018, 0.018, 10, true)

	const segs = 8
	const halfArmW = 0.046
	grid := make([][]mcpchVec3, segs+1)
	for iv := 0; iv <= segs; iv++ {
		v := float64(iv) / float64(segs)
		c := mcpchLerp(rearPt, frontPt, v)
		// Slight gentle downward drape in the middle of the fabric strap.
		c.y -= 0.014 * math.Sin(math.Pi*v)
		// Expand width toward front cupholder pad.
		w := halfArmW * (0.85 + 0.30*v)
		grid[iv] = []mcpchVec3{
			{c.x - w + side*0.010, c.y, c.z},
			{c.x + side*0.010, c.y - 0.004, c.z},
			{c.x + w + side*0.010, c.y, c.z},
		}
	}
	mcpchAddThickPatch(mats.fabric, grid, 0.012)

	// Edge webbing piping along outer edge.
	p0 := mcpchAdd(rearPt, mcpchVec3{side * (halfArmW*0.85 + 0.01), 0.004, 0})
	p1 := mcpchAdd(frontPt, mcpchVec3{side * (halfArmW*1.15 + 0.01), 0.004, 0})
	mcpchAddCylinderBetween(mats.fabricTrim, p0, p1, 0.006, 0.006, 8, true)
}

func mcpchBuildFoldingStowed(mats *mcpchMaterials, opts mcpchOptions, rng *mcpchRNG) {
	const (
		rCluster = 0.058
		topY     = 0.94
		tubeR    = 0.009
	)
	// 4 bunched plastic foot hubs resting on y = 0.
	angles := [4]float64{math.Pi * 0.25, math.Pi * 0.75, math.Pi * 1.25, math.Pi * 1.75}
	var bottoms, tops [4]mcpchVec3
	for i, a := range angles {
		bx := math.Cos(a) * rCluster
		bz := math.Sin(a) * rCluster
		bottoms[i] = mcpchVec3{bx, 0.02, bz}
		tx := math.Cos(a) * (rCluster * 0.85)
		tz := math.Sin(a) * (rCluster * 0.85)
		h := topY
		if i < 2 {
			h = 0.72 // shorter front armrest poles
		}
		tops[i] = mcpchVec3{tx, h, tz}

		mcpchAddCylinderBetween(mats.plastic, mcpchVec3{bx, 0, bz}, mcpchVec3{bx, 0.015, bz}, 0.025, 0.022, 12, true)
		mcpchAddCylinderBetween(mats.plastic, mcpchVec3{bx, 0.015, bz}, mcpchVec3{bx, 0.044, bz}, 0.017, 0.015, 10, true)
		mcpchAddCylinderBetween(mats.steel, bottoms[i], tops[i], tubeR, tubeR, 10, false)
		mcpchAddCylinderBetween(mats.plastic, mcpchSub(tops[i], mcpchVec3{0, 0.014, 0}), mcpchAdd(tops[i], mcpchVec3{0, 0.012, 0}), 0.014, 0.012, 10, true)
	}

	// Folded scissor tubes tucked steeply between lower and mid hubs.
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		midI := mcpchVec3{bottoms[i].x * 0.85, 0.46, bottoms[i].z * 0.85}
		midJ := mcpchVec3{bottoms[j].x * 0.85, 0.46, bottoms[j].z * 0.85}
		mcpchAddCylinderBetween(mats.steel, bottoms[i], midJ, tubeR*0.85, tubeR*0.85, 8, false)
		mcpchAddCylinderBetween(mats.steel, bottoms[j], midI, tubeR*0.85, tubeR*0.85, 8, false)
		mcpchAddCylinderBetween(mats.plastic, mcpchSub(midI, mcpchVec3{0, 0.016, 0}), mcpchAdd(midI, mcpchVec3{0, 0.016, 0}), 0.016, 0.016, 10, true)
	}

	// Pleated folded canvas bundle wrapped around the upper cluster.
	const (
		segs = 18
		rows = 12
	)
	for r := 0; r < rows; r++ {
		v0 := float64(r) / float64(rows)
		v1 := float64(r+1) / float64(rows)
		y0 := 0.24 + 0.66*v0
		y1 := 0.24 + 0.66*v1
		// Slight hourglass pinch at the cinch strap (y ~ 0.54).
		pinch0 := 1.0 - 0.14*math.Exp(-math.Pow((y0-0.54)/0.08, 2))
		pinch1 := 1.0 - 0.14*math.Exp(-math.Pow((y1-0.54)/0.08, 2))
		r0 := 0.084 * pinch0 * (0.94 + 0.06*math.Sin(v0*math.Pi))
		r1 := 0.084 * pinch1 * (0.94 + 0.06*math.Sin(v1*math.Pi))
		mcpchAddPleatedRing(mats.fabric, y0, y1, r0, r1, segs, 0.009)
	}

	// Cinch compression strap & buckle around the middle.
	mcpchAddHollowCylinder(mats.fabricTrim, mcpchVec3{0, 0.515, 0}, 0.078, 0.071, 0.034, 18)
	mcpchAddBox(mats.plastic, mcpchVec3{0.078, 0.532, 0}, mcpchVec3{0.016, 0.038, 0.046})

	// Shoulder carry strap running vertically along the side.
	strapPts := []mcpchVec3{
		{-0.072, 0.28, 0},
		{-0.105, 0.42, 0},
		{-0.112, 0.58, 0},
		{-0.102, 0.74, 0},
		{-0.072, 0.86, 0},
	}
	mcpchAddTube(mats.fabricTrim, strapPts, 0.008, 8, false)

	// Optional camp mug clipped to the cinch strap via a brass carabiner.
	if opts.Mug {
		mcpchAddCylinderBetween(mats.brass, mcpchVec3{0.078, 0.520, 0.015}, mcpchVec3{0.105, 0.495, 0.015}, 0.004, 0.004, 8, true)
		mugBase := mcpchVec3{0.125, 0.39, 0.0}
		mcpchAddCampMug(mats, mugBase, rng.rangeF(-0.3, 0.3))
	}
}

// --- Style 2: Hardwood X-Leg Folding Director's / Safari Chair ---

func mcpchBuildDirector(mats *mcpchMaterials, opts mcpchOptions, rng *mcpchRNG) {
	if opts.Folded {
		mcpchBuildDirectorStowed(mats, opts, rng)
		return
	}

	const (
		halfW    = 0.265
		frontZ   = 0.22
		rearZ    = -0.22
		seatY    = 0.46
		armY     = 0.65
		backTopY = 0.87
		legThick = 0.026
		legWidth = 0.038
	)

	// Left and right hardwood X-leg assemblies.
	for _, side := range []float64{-1, 1} {
		x := side * halfW

		// Grounded horizontal floor skid rail at y = 0.016 (with rubber glides on y = 0).
		mcpchAddBox(mats.wood, mcpchVec3{x, 0.022, 0}, mcpchVec3{legThick, 0.028, frontZ*2 + 0.04})
		mcpchAddBox(mats.plastic, mcpchVec3{x, 0.004, frontZ - 0.01}, mcpchVec3{legThick + 0.004, 0.008, 0.045})
		mcpchAddBox(mats.plastic, mcpchVec3{x, 0.004, rearZ + 0.01}, mcpchVec3{legThick + 0.004, 0.008, 0.045})

		// Diagonal X-legs crossing at y = 0.24.
		xIn := x - side*0.014
		xOut := x + side*0.014
		mcpchAddWoodStrut(mats.wood, mcpchVec3{xIn, 0.032, frontZ - 0.02}, mcpchVec3{xIn, seatY, rearZ + 0.02}, legThick*0.85, legWidth)
		mcpchAddWoodStrut(mats.wood, mcpchVec3{xOut, 0.032, rearZ + 0.02}, mcpchVec3{xOut, seatY, frontZ - 0.02}, legThick*0.85, legWidth)

		// Brass center X-pivot bolt and washer.
		mcpchAddCylinderBetween(mats.brass, mcpchVec3{x - 0.030, 0.246, 0}, mcpchVec3{x + 0.030, 0.246, 0}, 0.008, 0.008, 12, true)
		mcpchAddCylinderBetween(mats.brass, mcpchVec3{x + side*0.028, 0.246, 0}, mcpchVec3{x + side*0.033, 0.246, 0}, 0.014, 0.014, 12, true)

		// Horizontal seat side rail holding the canvas sling.
		mcpchAddBox(mats.woodDark, mcpchVec3{x, seatY, 0}, mcpchVec3{legThick * 1.15, 0.032, frontZ*2 + 0.03})

		// Rear vertical backrest post rising from seat rail to backTopY.
		mcpchAddBox(mats.wood, mcpchVec3{x, (seatY + backTopY) * 0.5, rearZ}, mcpchVec3{legThick * 1.1, backTopY - seatY, legWidth})
		// Rounded wooden finial cap on top of backrest post.
		mcpchAddCylinderBetween(mats.wood, mcpchVec3{x, backTopY, rearZ}, mcpchVec3{x, backTopY + 0.014, rearZ}, 0.015, 0.010, 12, true)

		// Front vertical armrest support post from seat rail to armY.
		mcpchAddBox(mats.wood, mcpchVec3{x, (seatY + armY) * 0.5, frontZ - 0.01}, mcpchVec3{legThick, armY - seatY, 0.032})

		// Wide wooden paddle armrest.
		mcpchAddBox(mats.wood, mcpchVec3{x + side*0.006, armY, 0.015}, mcpchVec3{0.058, 0.022, frontZ*2 + 0.06})
		// Brass corner brackets reinforcing armrest joints.
		mcpchAddBox(mats.brass, mcpchVec3{x, armY - 0.016, frontZ - 0.01}, mcpchVec3{0.034, 0.018, 0.038})
		mcpchAddBox(mats.brass, mcpchVec3{x, armY - 0.016, rearZ}, mcpchVec3{0.034, 0.018, 0.044})
	}

	// Folding under-seat steel cross-brace with brass central hinge.
	mcpchAddCylinderBetween(mats.steel, mcpchVec3{-halfW + 0.02, 0.28, 0.08}, mcpchVec3{0, 0.24, 0.08}, 0.007, 0.007, 8, false)
	mcpchAddCylinderBetween(mats.steel, mcpchVec3{halfW - 0.02, 0.28, 0.08}, mcpchVec3{0, 0.24, 0.08}, 0.007, 0.007, 8, false)
	mcpchAddCylinderBetween(mats.steel, mcpchVec3{-halfW + 0.02, 0.28, -0.08}, mcpchVec3{0, 0.24, -0.08}, 0.007, 0.007, 8, false)
	mcpchAddCylinderBetween(mats.steel, mcpchVec3{halfW - 0.02, 0.28, -0.08}, mcpchVec3{0, 0.24, -0.08}, 0.007, 0.007, 8, false)
	mcpchAddBox(mats.brass, mcpchVec3{0, 0.24, 0}, mcpchVec3{0.032, 0.020, 0.19})

	// Taut khaki canvas seat slung between the two seat side rails.
	const (
		sU = 8
		sV = 6
	)
	seatGrid := make([][]mcpchVec3, sV+1)
	for iv := 0; iv <= sV; iv++ {
		v := float64(iv) / float64(sV)
		z := (rearZ + 0.02) + ((frontZ-0.02)-(rearZ+0.02))*v
		seatGrid[iv] = make([]mcpchVec3, sU+1)
		for iu := 0; iu <= sU; iu++ {
			u := float64(iu) / float64(sU)
			x := -(halfW - 0.005) + 2*(halfW-0.005)*u
			y := seatY + 0.015 - 0.016*math.Sin(math.Pi*u)
			seatGrid[iv][iu] = mcpchVec3{x, y, z}
		}
	}
	mcpchAddThickPatch(mats.fabric, seatGrid, 0.010)
	// Front & rear stitched hem bands.
	mcpchAddBox(mats.fabricTrim, mcpchVec3{0, seatY + 0.010, frontZ - 0.015}, mcpchVec3{halfW*2 - 0.02, 0.014, 0.014})
	mcpchAddBox(mats.fabricTrim, mcpchVec3{0, seatY + 0.010, rearZ + 0.015}, mcpchVec3{halfW*2 - 0.02, 0.014, 0.014})

	// Horizontal canvas backrest sling wrapped around rear posts.
	const (
		bU = 10
		bV = 5
	)
	backGrid := make([][]mcpchVec3, bV+1)
	for iv := 0; iv <= bV; iv++ {
		v := float64(iv) / float64(bV)
		y := 0.64 + (0.85-0.64)*v
		backGrid[iv] = make([]mcpchVec3, bU+1)
		for iu := 0; iu <= bU; iu++ {
			u := float64(iu) / float64(bU)
			x := -halfW + 2*halfW*u
			z := rearZ + 0.018 - 0.024*math.Sin(math.Pi*u)
			backGrid[iv][iu] = mcpchVec3{x, y, z}
		}
	}
	mcpchAddThickPatch(mats.fabric, backGrid, 0.011)
	// Stitched side sleeves wrapping rear posts.
	for _, side := range []float64{-1, 1} {
		mcpchAddBox(mats.fabricTrim, mcpchVec3{side * halfW, 0.745, rearZ}, mcpchVec3{legThick + 0.012, 0.215, legWidth + 0.012})
	}

	// Fold-out hardwood side tray mounted to the right armrest.
	trayX := halfW + 0.135
	trayY := armY - 0.008
	trayZ := 0.02
	mcpchAddBox(mats.wood, mcpchVec3{trayX, trayY, trayZ}, mcpchVec3{0.20, 0.016, 0.26})
	// Raised perimeter tray lip.
	mcpchAddBox(mats.woodDark, mcpchVec3{trayX + 0.094, trayY + 0.012, trayZ}, mcpchVec3{0.012, 0.016, 0.26})
	mcpchAddBox(mats.woodDark, mcpchVec3{trayX, trayY + 0.012, trayZ + 0.124}, mcpchVec3{0.20, 0.016, 0.012})
	mcpchAddBox(mats.woodDark, mcpchVec3{trayX, trayY + 0.012, trayZ - 0.124}, mcpchVec3{0.20, 0.016, 0.012})
	// Brass hinges & angled support stay under tray.
	mcpchAddBox(mats.brass, mcpchVec3{halfW + 0.036, trayY, trayZ + 0.07}, mcpchVec3{0.028, 0.012, 0.032})
	mcpchAddBox(mats.brass, mcpchVec3{halfW + 0.036, trayY, trayZ - 0.07}, mcpchVec3{0.028, 0.012, 0.032})
	mcpchAddCylinderBetween(mats.brass, mcpchVec3{halfW + 0.015, seatY + 0.04, trayZ}, mcpchVec3{trayX + 0.04, trayY - 0.008, trayZ}, 0.006, 0.006, 8, true)

	// Optional camp enamel mug resting on the side tray.
	if opts.Mug {
		mugBase := mcpchVec3{trayX + 0.01, trayY + 0.008, trayZ + 0.025}
		mcpchAddCampMug(mats, mugBase, rng.rangeF(-0.6, 0.6))
	}
}

func mcpchBuildDirectorStowed(mats *mcpchMaterials, opts mcpchOptions, rng *mcpchRNG) {
	const (
		halfW    = 0.068 // collapsed narrow accordion width
		frontZ   = 0.22
		rearZ    = -0.22
		seatY    = 0.46
		armY     = 0.65
		backTopY = 0.87
		legThick = 0.026
		legWidth = 0.038
	)

	for _, side := range []float64{-1, 1} {
		x := side * halfW
		mcpchAddBox(mats.wood, mcpchVec3{x, 0.022, 0}, mcpchVec3{legThick, 0.028, frontZ*2 + 0.04})
		mcpchAddBox(mats.plastic, mcpchVec3{x, 0.004, frontZ - 0.01}, mcpchVec3{legThick + 0.004, 0.008, 0.045})
		mcpchAddBox(mats.plastic, mcpchVec3{x, 0.004, rearZ + 0.01}, mcpchVec3{legThick + 0.004, 0.008, 0.045})

		xIn := x - side*0.012
		xOut := x + side*0.012
		mcpchAddWoodStrut(mats.wood, mcpchVec3{xIn, 0.032, frontZ - 0.02}, mcpchVec3{xIn, seatY, rearZ + 0.02}, legThick*0.8, legWidth)
		mcpchAddWoodStrut(mats.wood, mcpchVec3{xOut, 0.032, rearZ + 0.02}, mcpchVec3{xOut, seatY, frontZ - 0.02}, legThick*0.8, legWidth)
		mcpchAddCylinderBetween(mats.brass, mcpchVec3{x - 0.026, 0.246, 0}, mcpchVec3{x + 0.026, 0.246, 0}, 0.008, 0.008, 10, true)

		mcpchAddBox(mats.woodDark, mcpchVec3{x, seatY, 0}, mcpchVec3{legThick, 0.032, frontZ*2 + 0.03})
		mcpchAddBox(mats.wood, mcpchVec3{x, (seatY + backTopY) * 0.5, rearZ}, mcpchVec3{legThick, backTopY - seatY, legWidth})
		mcpchAddBox(mats.wood, mcpchVec3{x, (seatY + armY) * 0.5, frontZ - 0.01}, mcpchVec3{legThick, armY - seatY, 0.032})
		mcpchAddBox(mats.wood, mcpchVec3{x, armY, 0.015}, mcpchVec3{0.048, 0.022, frontZ*2 + 0.06})
	}

	// V-folded canvas seat tucked vertically between the collapsed seat rails.
	mcpchAddWoodStrut(mats.fabric, mcpchVec3{-halfW + 0.01, seatY, 0}, mcpchVec3{0, seatY - 0.22, 0}, 0.010, frontZ*2-0.06)
	mcpchAddWoodStrut(mats.fabric, mcpchVec3{halfW - 0.01, seatY, 0}, mcpchVec3{0, seatY - 0.22, 0}, 0.010, frontZ*2-0.06)
	// Slack folded backrest canvas tucked behind rear posts.
	mcpchAddBox(mats.fabric, mcpchVec3{0, 0.745, rearZ - 0.032}, mcpchVec3{halfW*2 - 0.01, 0.21, 0.028})
	mcpchAddBox(mats.fabricTrim, mcpchVec3{0, 0.745, rearZ - 0.048}, mcpchVec3{halfW*2 - 0.02, 0.21, 0.008})

	// Folded side tray hanging vertically flush against the right frame.
	mcpchAddBox(mats.wood, mcpchVec3{halfW + 0.032, armY - 0.11, 0.02}, mcpchVec3{0.018, 0.20, 0.25})
	mcpchAddBox(mats.brass, mcpchVec3{halfW + 0.024, armY - 0.01, 0.08}, mcpchVec3{0.018, 0.024, 0.026})
	mcpchAddBox(mats.brass, mcpchVec3{halfW + 0.024, armY - 0.01, -0.04}, mcpchVec3{0.018, 0.024, 0.026})

	if opts.Mug {
		mcpchAddCylinderBetween(mats.brass, mcpchVec3{halfW + 0.024, armY, frontZ}, mcpchVec3{halfW + 0.055, armY - 0.025, frontZ}, 0.004, 0.004, 8, true)
		mcpchAddCampMug(mats, mcpchVec3{halfW + 0.075, armY - 0.125, frontZ}, rng.rangeF(-0.3, 0.3))
	}
}

// --- Style 3: Classic Lakeside Firepit Wooden Adirondack Chair ---

func mcpchBuildAdirondack(mats *mcpchMaterials, opts mcpchOptions, rng *mcpchRNG) {
	if opts.Folded {
		mcpchBuildAdirondackStowed(mats, opts, rng)
		return
	}

	const (
		seatHalfW = 0.27
		frontLegZ = 0.30
		rearEndZ  = -0.44
		armY      = 0.56
		slatThick = 0.020
	)

	// Side sloped seat stringers (also act as the iconic rear legs resting on y = 0).
	for _, side := range []float64{-1, 1} {
		x := side * seatHalfW
		// Sloped side stringer from front knee (y=0.35, z=0.33) down to rear ground foot (y=0.018, z=-0.44).
		mcpchAddWoodStrut(mats.wood, mcpchVec3{x, 0.35, 0.33}, mcpchVec3{x, 0.022, rearEndZ}, 0.032, 0.095)
		// Rear foot flat bevel pad resting at y = 0.
		mcpchAddBox(mats.woodDark, mcpchVec3{x, 0.012, rearEndZ + 0.025}, mcpchVec3{0.034, 0.024, 0.095})

		// Vertical front leg from y = 0 up to underside of paddle arm.
		mcpchAddBox(mats.wood, mcpchVec3{x + side*0.022, armY * 0.5, frontLegZ}, mcpchVec3{0.036, armY - 0.012, 0.088})
		// Triangular wooden corbel bracket under paddle arm.
		mcpchAddWoodStrut(mats.woodDark, mcpchVec3{x + side*0.035, 0.38, frontLegZ + 0.01}, mcpchVec3{x + side*0.075, armY - 0.014, frontLegZ + 0.01}, 0.026, 0.044)

		// Rear arm support cleat connecting side stringer to back of paddle arm.
		mcpchAddWoodStrut(mats.woodDark, mcpchVec3{x + side*0.020, 0.14, -0.22}, mcpchVec3{x + side*0.025, armY - 0.01, -0.20}, 0.030, 0.056)

		// Wide angled paddle armrest (iconic broad drink-ready front).
		armCenterX := x + side*0.052
		mcpchAddBox(mats.wood, mcpchVec3{armCenterX, armY, 0.07}, mcpchVec3{0.145, 0.024, 0.62})
		// Rounded front overhang lip of paddle arm.
		mcpchAddBox(mats.wood, mcpchVec3{armCenterX + side*0.008, armY, 0.39}, mcpchVec3{0.155, 0.024, 0.06})

		// Brass carriage bolts on front leg & rear leg junction.
		mcpchAddCylinderBetween(mats.brass, mcpchVec3{x - 0.005, 0.34, frontLegZ}, mcpchVec3{x + side*0.048, 0.34, frontLegZ}, 0.007, 0.007, 10, true)
		mcpchAddCylinderBetween(mats.brass, mcpchVec3{x - 0.005, 0.28, frontLegZ}, mcpchVec3{x + side*0.048, 0.28, frontLegZ}, 0.007, 0.007, 10, true)
	}

	// Front apron cross-rail & rear under-seat stretcher.
	mcpchAddBox(mats.woodDark, mcpchVec3{0, 0.27, frontLegZ + 0.02}, mcpchVec3{seatHalfW*2 + 0.04, 0.075, 0.026})
	mcpchAddBox(mats.woodDark, mcpchVec3{0, 0.13, -0.22}, mcpchVec3{seatHalfW*2 + 0.03, 0.055, 0.026})

	// 8 contoured horizontal cedar seat slats following the sloped side runners.
	const seatSlats = 8
	for i := 0; i < seatSlats; i++ {
		t := float64(i) / float64(seatSlats-1) // 0=front knee, 1=back of seat
		z := 0.35 - t*0.54
		y := 0.385 - t*0.215
		// Gentle knee curve on the foremost two slats.
		pitch := 0.38
		if i == 0 {
			y -= 0.018
			pitch = -0.18
		} else if i == 1 {
			pitch = 0.12
		}
		u := mcpchVec3{1, 0, 0}
		v := mcpchVec3{0, math.Cos(pitch), -math.Sin(pitch)}
		w := mcpchVec3{0, math.Sin(pitch), math.Cos(pitch)}
		mcpchAddOrientedBox(mats.wood, mcpchVec3{0, y, z}, u, v, w, mcpchVec3{seatHalfW + 0.018, slatThick * 0.5, 0.027})
	}

	// Classic 7-slat fanned vertical backrest reclining at ~24 degrees.
	const (
		backSlats = 7
		recline   = 0.42 // ~24 deg backward recline
	)
	backBase := mcpchVec3{0, 0.18, -0.18}
	backUp := mcpchVec3{0, math.Cos(recline), -math.Sin(recline)}
	backNorm := mcpchVec3{0, math.Sin(recline), math.Cos(recline)}

	for i := 0; i < backSlats; i++ {
		f := (float64(i)/float64(backSlats-1))*2.0 - 1.0 // -1..+1
		fanAng := f * 0.18                               // fan spread in radians
		// Arch height profile: tallest in center, stepping down smoothly to sides.
		slatLen := 0.80 - 0.14*f*f
		slatW := 0.068 - 0.008*math.Abs(f)

		dirUp := mcpchUnit(mcpchAdd(mcpchScale(backUp, math.Cos(fanAng)), mcpchScale(mcpchVec3{1, 0, 0}, math.Sin(fanAng))))
		dirRight := mcpchUnit(mcpchCross(dirUp, backNorm))
		// Base X spread along lower lumbar rail.
		basePt := mcpchVec3{f * 0.215, backBase.y, backBase.z}
		center := mcpchAdd(basePt, mcpchScale(dirUp, slatLen*0.5))

		mcpchAddOrientedBox(mats.wood, center, dirRight, dirUp, backNorm, mcpchVec3{slatW * 0.5, slatLen * 0.5, slatThick * 0.5})

		// Brass screw head on upper & lower cross-rails.
		for _, dist := range []float64{0.18, 0.56} {
			sp := mcpchAdd(mcpchAdd(basePt, mcpchScale(dirUp, dist)), mcpchScale(backNorm, slatThick*0.52))
			mcpchAddCylinderBetween(mats.brass, mcpchSub(sp, mcpchScale(backNorm, 0.004)), mcpchAdd(sp, mcpchScale(backNorm, 0.003)), 0.005, 0.005, 8, true)
		}
	}

	// Two rear horizontal cedar cross-rails holding the fanned slats together.
	for _, rail := range []struct {
		dist  float64
		width float64
	}{
		{0.18, 0.50},
		{0.56, 0.60},
	} {
		rc := mcpchAdd(mcpchAdd(backBase, mcpchScale(backUp, rail.dist)), mcpchScale(backNorm, -slatThick*1.15))
		mcpchAddOrientedBox(mats.woodDark, rc, mcpchVec3{1, 0, 0}, backUp, backNorm, mcpchVec3{rail.width * 0.5, 0.032, 0.015})
	}

	// Optional throw lumber pillow resting at base of backrest for cozy campsite accent.
	pillowCenter := mcpchVec3{0, 0.30, -0.10}
	mcpchAddOrientedBox(mats.fabric, pillowCenter, mcpchVec3{1, 0, 0}, backUp, backNorm, mcpchVec3{0.21, 0.105, 0.042})

	// Companion slatted cedar footstool positioned cleanly in front of the chair.
	stoolZ := 0.72
	stoolHalfW := 0.225
	for _, side := range []float64{-1, 1} {
		sx := side * stoolHalfW
		// Front & rear footstool legs grounded at y = 0.
		mcpchAddWoodStrut(mats.woodDark, mcpchVec3{sx, 0.01, stoolZ - 0.16}, mcpchVec3{sx, 0.31, stoolZ - 0.14}, 0.028, 0.055)
		mcpchAddWoodStrut(mats.woodDark, mcpchVec3{sx, 0.01, stoolZ + 0.16}, mcpchVec3{sx, 0.25, stoolZ + 0.14}, 0.028, 0.055)
		// Side top rail sloping gently away from chair.
		mcpchAddWoodStrut(mats.wood, mcpchVec3{sx, 0.31, stoolZ - 0.18}, mcpchVec3{sx, 0.25, stoolZ + 0.18}, 0.028, 0.052)
	}
	// 5 top cedar slats on footstool.
	for i := 0; i < 5; i++ {
		t := float64(i) / 4.0
		z := (stoolZ - 0.16) + t*0.32
		y := 0.335 - t*0.055
		mcpchAddOrientedBox(mats.wood, mcpchVec3{0, y, z}, mcpchVec3{1, 0, 0}, mcpchVec3{0, 0.985, 0.17}, mcpchVec3{0, -0.17, 0.985}, mcpchVec3{stoolHalfW + 0.025, 0.010, 0.028})
	}

	// Optional camp enamel mug resting on the wide right paddle armrest.
	if opts.Mug {
		mugBase := mcpchVec3{seatHalfW + 0.055, armY + 0.012, 0.27}
		mcpchAddCampMug(mats, mugBase, rng.rangeF(-0.5, 0.5))
	}
}

func mcpchBuildAdirondackStowed(mats *mcpchMaterials, opts mcpchOptions, rng *mcpchRNG) {
	// Flat-pack folded Adirondack camp chair standing upright on y = 0 (~0.76m x 0.22m x 0.98m).
	const (
		halfW     = 0.27
		slatThick = 0.020
	)
	// Folded vertical side rails & tucked legs.
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		mcpchAddBox(mats.wood, mcpchVec3{x, 0.42, -0.02}, mcpchVec3{0.032, 0.84, 0.075})
		mcpchAddBox(mats.woodDark, mcpchVec3{x + side*0.026, 0.30, 0.04}, mcpchVec3{0.030, 0.58, 0.068})
		// Folded paddle arm flat against outer side.
		mcpchAddBox(mats.wood, mcpchVec3{x + side*0.062, 0.48, 0.01}, mcpchVec3{0.024, 0.62, 0.135})
		// Brass folding pivot bolts.
		mcpchAddCylinderBetween(mats.brass, mcpchVec3{x - 0.01, 0.22, 0.01}, mcpchVec3{x + side*0.078, 0.22, 0.01}, 0.008, 0.008, 10, true)
		mcpchAddCylinderBetween(mats.brass, mcpchVec3{x - 0.01, 0.66, 0.01}, mcpchVec3{x + side*0.078, 0.66, 0.01}, 0.008, 0.008, 10, true)
	}

	// Folded seat slats stacked vertically on the front face.
	for i := 0; i < 7; i++ {
		y := 0.10 + float64(i)*0.072
		mcpchAddBox(mats.wood, mcpchVec3{0, y, 0.075}, mcpchVec3{halfW*2 + 0.02, 0.052, slatThick})
	}

	// Fanned vertical backrest slats standing nearly upright on the rear face.
	for i := 0; i < 7; i++ {
		f := (float64(i)/6.0)*2.0 - 1.0
		fanAng := f * 0.14
		slatLen := 0.82 - 0.12*f*f
		dirUp := mcpchVec3{math.Sin(fanAng), math.Cos(fanAng), 0}
		dirRight := mcpchVec3{math.Cos(fanAng), -math.Sin(fanAng), 0}
		basePt := mcpchVec3{f * 0.20, 0.16, -0.065}
		center := mcpchAdd(basePt, mcpchScale(dirUp, slatLen*0.5))
		mcpchAddOrientedBox(mats.wood, center, dirRight, dirUp, mcpchVec3{0, 0, 1}, mcpchVec3{0.032, slatLen * 0.5, slatThick * 0.5})
	}
	mcpchAddBox(mats.woodDark, mcpchVec3{0, 0.34, -0.088}, mcpchVec3{0.52, 0.055, 0.024})
	mcpchAddBox(mats.woodDark, mcpchVec3{0, 0.72, -0.088}, mcpchVec3{0.58, 0.055, 0.024})

	// Folded pillow tucked into center slot.
	mcpchAddBox(mats.fabric, mcpchVec3{0, 0.28, 0.0}, mcpchVec3{0.38, 0.18, 0.055})

	if opts.Mug {
		mcpchAddCampMug(mats, mcpchVec3{halfW + 0.062, 0.79, 0.01}, rng.rangeF(-0.4, 0.4))
	}
}

// --- Shared Camp Enamel Mug Prop ---

func mcpchAddCampMug(mats *mcpchMaterials, base mcpchVec3, yaw float64) {
	const (
		outerR = 0.039
		innerR = 0.034
		h      = 0.086
	)
	// Outer & inner enamel mug wall.
	mcpchAddHollowCylinder(mats.enamel, base, outerR, innerR, h-0.005, 18)
	// Solid enamel bottom.
	mcpchAddCylinderBetween(mats.enamel, base, mcpchAdd(base, mcpchVec3{0, 0.008, 0}), outerR, outerR, 18, true)
	// Rolled stainless metallic lip rim.
	mcpchAddHollowCylinder(mats.enamelRim, mcpchAdd(base, mcpchVec3{0, h - 0.006, 0}), outerR+0.002, innerR-0.001, 0.007, 18)
	// Dark roasted coffee surface inside mug.
	mcpchAddCylinderBetween(mats.coffee, mcpchAdd(base, mcpchVec3{0, h - 0.018, 0}), mcpchAdd(base, mcpchVec3{0, h - 0.014, 0}), innerR-0.0005, innerR-0.0005, 16, true)

	// Curved D-shaped enamel handle rotated by yaw around vertical axis.
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	rot := func(r, yOff float64) mcpchVec3 {
		return mcpchVec3{
			x: base.x + r*cy,
			y: base.y + yOff,
			z: base.z + r*sy,
		}
	}
	handlePts := []mcpchVec3{
		rot(outerR-0.002, h*0.78),
		rot(outerR+0.022, h*0.76),
		rot(outerR+0.028, h*0.50),
		rot(outerR+0.022, h*0.24),
		rot(outerR-0.002, h*0.22),
	}
	mcpchAddTube(mats.enamel, handlePts, 0.0055, 8, false)
}

// --- Geometry primitives & vector math ---

type mcpchVec3 struct {
	x, y, z float64
}

func mcpchAdd(a, b mcpchVec3) mcpchVec3 {
	return mcpchVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mcpchSub(a, b mcpchVec3) mcpchVec3 {
	return mcpchVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mcpchScale(v mcpchVec3, s float64) mcpchVec3 {
	return mcpchVec3{v.x * s, v.y * s, v.z * s}
}

func mcpchLerp(a, b mcpchVec3, t float64) mcpchVec3 {
	return mcpchVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mcpchDot(a, b mcpchVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mcpchCross(a, b mcpchVec3) mcpchVec3 {
	return mcpchVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mcpchLen(v mcpchVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mcpchUnit(v mcpchVec3) mcpchVec3 {
	l := mcpchLen(v)
	if l < 1e-12 {
		return mcpchVec3{0, 1, 0}
	}
	return mcpchVec3{v.x / l, v.y / l, v.z / l}
}

func mcpchOrthoBasis(n mcpchVec3) (mcpchVec3, mcpchVec3) {
	n = mcpchUnit(n)
	ref := mcpchVec3{0, 1, 0}
	if math.Abs(n.y) > 0.9 {
		ref = mcpchVec3{1, 0, 0}
	}
	u := mcpchUnit(mcpchCross(ref, n))
	v := mcpchUnit(mcpchCross(n, u))
	return u, v
}

type mcpchSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcpchSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := mcpchUnit(mcpchVec3{nx, ny, nz})
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mcpchSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mcpchSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mcpchSubmesh) scaleNonUniform(sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range s.positions {
		s.positions[i].X = float32(float64(s.positions[i].X) * sx)
		s.positions[i].Y = float32(float64(s.positions[i].Y) * sy)
		s.positions[i].Z = float32(float64(s.positions[i].Z) * sz)

		n := mcpchUnit(mcpchVec3{
			float64(s.normals[i].X) * invX,
			float64(s.normals[i].Y) * invY,
			float64(s.normals[i].Z) * invZ,
		})
		s.normals[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	}
}

func mcpchAddBox(sub *mcpchSubmesh, center, size mcpchVec3) {
	mcpchAddOrientedBox(
		sub,
		center,
		mcpchVec3{1, 0, 0},
		mcpchVec3{0, 1, 0},
		mcpchVec3{0, 0, 1},
		mcpchScale(size, 0.5),
	)
}

func mcpchAddOrientedBox(sub *mcpchSubmesh, center, u, v, w, halfExt mcpchVec3) {
	u = mcpchUnit(u)
	v = mcpchUnit(v)
	w = mcpchUnit(w)
	if mcpchDot(mcpchCross(u, v), w) < 0 {
		w = mcpchScale(w, -1)
	}
	pt := func(sx, sy, sz float64) mcpchVec3 {
		return mcpchAdd(center, mcpchAdd(
			mcpchScale(u, sx*halfExt.x),
			mcpchAdd(mcpchScale(v, sy*halfExt.y), mcpchScale(w, sz*halfExt.z)),
		))
	}
	face := func(p0, p1, p2, p3, n mcpchVec3) {
		i0 := sub.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
		i1 := sub.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
		i2 := sub.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
		i3 := sub.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
		sub.addQuad(i0, i1, i2, i3)
	}
	// +W front
	face(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w)
	// -W back
	face(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mcpchScale(w, -1))
	// +U right
	face(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u)
	// -U left
	face(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mcpchScale(u, -1))
	// +V top
	face(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), v)
	// -V bottom
	face(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mcpchScale(v, -1))
}

func mcpchAddWoodStrut(sub *mcpchSubmesh, a, b mcpchVec3, widthX, depthZ float64) {
	diff := mcpchSub(b, a)
	length := mcpchLen(diff)
	if length < 1e-6 {
		return
	}
	axis := mcpchScale(diff, 1.0/length)
	side := mcpchVec3{1, 0, 0}
	if math.Abs(mcpchDot(axis, side)) > 0.92 {
		side = mcpchVec3{0, 0, 1}
	}
	w := mcpchUnit(mcpchCross(side, axis))
	u := mcpchUnit(mcpchCross(axis, w))
	center := mcpchLerp(a, b, 0.5)
	mcpchAddOrientedBox(sub, center, u, axis, w, mcpchVec3{widthX * 0.5, length * 0.5, depthZ * 0.5})
}

func mcpchAddCylinderBetween(sub *mcpchSubmesh, a, b mcpchVec3, rA, rB float64, segs int, capped bool) {
	diff := mcpchSub(b, a)
	length := mcpchLen(diff)
	if length < 1e-6 || segs < 4 {
		return
	}
	axis := mcpchScale(diff, 1.0/length)
	u, v := mcpchOrthoBasis(axis)

	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	slope := (rA - rB) / length
	for s := 0; s <= segs; s++ {
		uCoord := float64(s) / float64(segs)
		ang := 2 * math.Pi * uCoord
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mcpchAdd(mcpchScale(u, ca), mcpchScale(v, sa))
		n := mcpchUnit(mcpchAdd(rad, mcpchScale(axis, slope)))
		pa := mcpchAdd(a, mcpchScale(rad, rA))
		pb := mcpchAdd(b, mcpchScale(rad, rB))
		ringA[s] = sub.addVertex(pa.x, pa.y, pa.z, n.x, n.y, n.z, uCoord, 0)
		ringB[s] = sub.addVertex(pb.x, pb.y, pb.z, n.x, n.y, n.z, uCoord, 1)
	}
	for s := 0; s < segs; s++ {
		sub.addQuad(ringA[s], ringA[s+1], ringB[s+1], ringB[s])
	}

	if capped {
		negAxis := mcpchScale(axis, -1)
		cA := sub.addVertex(a.x, a.y, a.z, negAxis.x, negAxis.y, negAxis.z, 0.5, 0.5)
		capA := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mcpchAdd(mcpchScale(u, ca), mcpchScale(v, sa))
			p := mcpchAdd(a, mcpchScale(rad, rA))
			capA[s] = sub.addVertex(p.x, p.y, p.z, negAxis.x, negAxis.y, negAxis.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			sub.addTri(cA, capA[s+1], capA[s])
		}

		cB := sub.addVertex(b.x, b.y, b.z, axis.x, axis.y, axis.z, 0.5, 0.5)
		capB := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mcpchAdd(mcpchScale(u, ca), mcpchScale(v, sa))
			p := mcpchAdd(b, mcpchScale(rad, rB))
			capB[s] = sub.addVertex(p.x, p.y, p.z, axis.x, axis.y, axis.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			sub.addTri(cB, capB[s], capB[s+1])
		}
	}
}

func mcpchAddHollowCylinder(sub *mcpchSubmesh, base mcpchVec3, outerR, innerR, height float64, segs int) {
	if segs < 6 || height <= 0 || outerR <= innerR || innerR <= 0 {
		return
	}
	y0 := base.y
	y1 := base.y + height

	outBot := make([]uint32, segs+1)
	outTop := make([]uint32, segs+1)
	inBot := make([]uint32, segs+1)
	inTop := make([]uint32, segs+1)
	rimOutTop := make([]uint32, segs+1)
	rimInTop := make([]uint32, segs+1)
	rimOutBot := make([]uint32, segs+1)
	rimInBot := make([]uint32, segs+1)

	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := 2 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		ox, oz := base.x+outerR*ca, base.z+outerR*sa
		ix, iz := base.x+innerR*ca, base.z+innerR*sa

		outBot[s] = sub.addVertex(ox, y0, oz, ca, 0, sa, u, 0)
		outTop[s] = sub.addVertex(ox, y1, oz, ca, 0, sa, u, 1)
		inBot[s] = sub.addVertex(ix, y0, iz, -ca, 0, -sa, u, 0)
		inTop[s] = sub.addVertex(ix, y1, iz, -ca, 0, -sa, u, 1)

		rimOutTop[s] = sub.addVertex(ox, y1, oz, 0, 1, 0, u, 1)
		rimInTop[s] = sub.addVertex(ix, y1, iz, 0, 1, 0, u, 0)
		rimOutBot[s] = sub.addVertex(ox, y0, oz, 0, -1, 0, u, 1)
		rimInBot[s] = sub.addVertex(ix, y0, iz, 0, -1, 0, u, 0)
	}

	for s := 0; s < segs; s++ {
		// Outer wall (CCW viewed from outside)
		sub.addQuad(outBot[s], outTop[s], outTop[s+1], outBot[s+1])
		// Inner wall (CCW viewed from inside)
		sub.addQuad(inBot[s], inBot[s+1], inTop[s+1], inTop[s])
		// Top rim (+Y)
		sub.addQuad(rimOutTop[s], rimInTop[s], rimInTop[s+1], rimOutTop[s+1])
		// Bottom rim (-Y)
		sub.addQuad(rimOutBot[s], rimOutBot[s+1], rimInBot[s+1], rimInBot[s])
	}
}

func mcpchAddPleatedRing(sub *mcpchSubmesh, y0, y1, r0, r1 float64, segs int, amp float64) {
	bot := make([]uint32, segs+1)
	top := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := 2 * math.Pi * u
		pleat := amp * math.Sin(6*ang)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rb := r0 + pleat
		rt := r1 + pleat
		bot[s] = sub.addVertex(rb*ca, y0, rb*sa, ca, 0, sa, u, 0)
		top[s] = sub.addVertex(rt*ca, y1, rt*sa, ca, 0, sa, u, 1)
	}
	for s := 0; s < segs; s++ {
		sub.addQuad(bot[s], top[s], top[s+1], bot[s+1])
	}
}

func mcpchAddThickPatch(sub *mcpchSubmesh, grid [][]mcpchVec3, thickness float64) {
	rows := len(grid)
	if rows < 2 || len(grid[0]) < 2 {
		return
	}
	cols := len(grid[0])
	halfT := thickness * 0.5

	// Compute smooth per-grid-point normal.
	norms := make([][]mcpchVec3, rows)
	for r := 0; r < rows; r++ {
		norms[r] = make([]mcpchVec3, cols)
		for c := 0; c < cols; c++ {
			cPrev, cNext := max(0, c-1), min(cols-1, c+1)
			rPrev, rNext := max(0, r-1), min(rows-1, r+1)
			du := mcpchSub(grid[r][cNext], grid[r][cPrev])
			dv := mcpchSub(grid[rNext][c], grid[rPrev][c])
			norms[r][c] = mcpchUnit(mcpchCross(dv, du))
		}
	}

	topIdx := make([][]uint32, rows)
	botIdx := make([][]uint32, rows)
	for r := 0; r < rows; r++ {
		v := float64(r) / float64(rows-1)
		topIdx[r] = make([]uint32, cols)
		botIdx[r] = make([]uint32, cols)
		for c := 0; c < cols; c++ {
			u := float64(c) / float64(cols-1)
			p := grid[r][c]
			n := norms[r][c]
			pt := mcpchAdd(p, mcpchScale(n, halfT))
			pb := mcpchSub(p, mcpchScale(n, halfT))
			topIdx[r][c] = sub.addVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, u, v)
			botIdx[r][c] = sub.addVertex(pb.x, pb.y, pb.z, -n.x, -n.y, -n.z, u, v)
		}
	}

	for r := 0; r < rows-1; r++ {
		for c := 0; c < cols-1; c++ {
			sub.addQuad(topIdx[r][c], topIdx[r+1][c], topIdx[r+1][c+1], topIdx[r][c+1])
			sub.addQuad(botIdx[r][c], botIdx[r][c+1], botIdx[r+1][c+1], botIdx[r+1][c])
		}
	}

	// Stitch the 4 perimeter edges so the fabric patch is watertight.
	stitchEdge := func(ptsA, ptsB []mcpchVec3, outDir func(i int) mcpchVec3) {
		for i := 0; i < len(ptsA)-1; i++ {
			n := mcpchUnit(outDir(i))
			p0, p1 := ptsA[i], ptsA[i+1]
			p2, p3 := ptsB[i+1], ptsB[i]
			i0 := sub.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
			i1 := sub.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
			i2 := sub.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
			i3 := sub.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
			sub.addQuad(i0, i1, i2, i3)
		}
	}

	// Row 0 & Row rows-1
	topR0, botR0 := make([]mcpchVec3, cols), make([]mcpchVec3, cols)
	topRN, botRN := make([]mcpchVec3, cols), make([]mcpchVec3, cols)
	for c := 0; c < cols; c++ {
		topR0[c] = mcpchAdd(grid[0][c], mcpchScale(norms[0][c], halfT))
		botR0[c] = mcpchSub(grid[0][c], mcpchScale(norms[0][c], halfT))
		topRN[c] = mcpchAdd(grid[rows-1][c], mcpchScale(norms[rows-1][c], halfT))
		botRN[c] = mcpchSub(grid[rows-1][c], mcpchScale(norms[rows-1][c], halfT))
	}
	stitchEdge(topR0, botR0, func(i int) mcpchVec3 { return mcpchSub(grid[0][i], grid[1][i]) })
	stitchEdge(botRN, topRN, func(i int) mcpchVec3 { return mcpchSub(grid[rows-1][i], grid[rows-2][i]) })

	// Col 0 & Col cols-1
	topC0, botC0 := make([]mcpchVec3, rows), make([]mcpchVec3, rows)
	topCN, botCN := make([]mcpchVec3, rows), make([]mcpchVec3, rows)
	for r := 0; r < rows; r++ {
		topC0[r] = mcpchAdd(grid[r][0], mcpchScale(norms[r][0], halfT))
		botC0[r] = mcpchSub(grid[r][0], mcpchScale(norms[r][0], halfT))
		topCN[r] = mcpchAdd(grid[r][cols-1], mcpchScale(norms[r][cols-1], halfT))
		botCN[r] = mcpchSub(grid[r][cols-1], mcpchScale(norms[r][cols-1], halfT))
	}
	stitchEdge(botC0, topC0, func(i int) mcpchVec3 { return mcpchSub(grid[i][0], grid[i][1]) })
	stitchEdge(topCN, botCN, func(i int) mcpchVec3 { return mcpchSub(grid[i][cols-1], grid[i][cols-2]) })
}

func mcpchAddTube(sub *mcpchSubmesh, points []mcpchVec3, radius float64, segs int, closed bool) {
	n := len(points)
	if n < 2 || segs < 4 || radius <= 0 {
		return
	}
	ringCount := n
	if closed {
		ringCount = n + 1
	}

	tangents := make([]mcpchVec3, ringCount)
	for i := 0; i < ringCount; i++ {
		idx := i % n
		var prev, next mcpchVec3
		if closed {
			prev = points[(idx-1+n)%n]
			next = points[(idx+1)%n]
		} else if idx == 0 {
			prev, next = points[0], points[1]
		} else if idx == n-1 {
			prev, next = points[n-2], points[n-1]
		} else {
			prev, next = points[idx-1], points[idx+1]
		}
		tangents[i] = mcpchUnit(mcpchSub(next, prev))
	}

	us := make([]mcpchVec3, ringCount)
	vs := make([]mcpchVec3, ringCount)
	us[0], vs[0] = mcpchOrthoBasis(tangents[0])
	for i := 1; i < ringCount; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		uProj := mcpchSub(us[i-1], mcpchScale(tCur, mcpchDot(us[i-1], tCur)))
		if mcpchLen(uProj) < 1e-6 {
			us[i], vs[i] = mcpchOrthoBasis(tCur)
		} else {
			us[i] = mcpchUnit(uProj)
			vs[i] = mcpchUnit(mcpchCross(tCur, us[i]))
			if mcpchDot(mcpchCross(us[i], vs[i]), tPrev) < -0.99 {
				vs[i] = mcpchScale(vs[i], -1)
			}
		}
	}

	rings := make([][]uint32, ringCount)
	for i := 0; i < ringCount; i++ {
		p := points[i%n]
		vCoord := float64(i) / float64(ringCount-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := 2 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mcpchAdd(mcpchScale(us[i], ca), mcpchScale(vs[i], sa))
			q := mcpchAdd(p, mcpchScale(rad, radius))
			rings[i][s] = sub.addVertex(q.x, q.y, q.z, rad.x, rad.y, rad.z, uCoord, vCoord)
		}
	}

	for i := 0; i < ringCount-1; i++ {
		for s := 0; s < segs; s++ {
			sub.addTri(rings[i][s], rings[i][s+1], rings[i+1][s+1])
			sub.addTri(rings[i][s], rings[i+1][s+1], rings[i+1][s])
		}
	}
}

func mcpchComputeBounds(subs []*mcpchSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, v := range sub.positions {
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
	return bMin, bMax
}

// --- Deterministic PRNG & rounding helpers ---

type mcpchRNG struct {
	state uint64
}

func mcpchNewRNG(seed int64) *mcpchRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcpchRNG{state: s}
}

func (r *mcpchRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mcpchRNG) nextF64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func (r *mcpchRNG) nextInt(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

func (r *mcpchRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF64()
}

func mcpchCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}

func mcpchRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}
