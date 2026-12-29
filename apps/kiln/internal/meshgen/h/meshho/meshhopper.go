package meshho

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
	mhprDefaultPreset = "ore"
	mhprDefaultScale  = 1.0
	mhprDefaultGrate  = true
	mhprDefaultFill   = true
	mhprDefaultLadder = true
	mhprDefaultSeed   = int64(1)
)

var MeshhopperCommand = &clikit.Command{
	Name:    "meshhopper",
	Summary: "Generate procedural industrial bulk-material hopper and chute GLBs (ore, forklift, grain, concrete, rail, scifi)",
	Define:  mhprDefine,
}

type mhprOptions struct {
	Preset string
	Scale  float64
	Grate  bool
	Fill   bool
	Ladder bool
	Color  string
	Seed   int64
}

type mhprReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Grate     bool       `json:"grate"`
	Fill      bool       `json:"fill"`
	Ladder    bool       `json:"ladder"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhprResult struct {
	clikit.Result
	mhprReport
}

func mhprDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		grate   bool
		fill    bool
		ladder  bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mhprDefaultPreset, "hopper `style`: ore, forklift, grain, concrete, rail, or scifi")
	fs.Float64Var(&scale, "scale", mhprDefaultScale, "uniform `scale` factor (> 0)")
	fs.BoolVar(&grate, "grate", mhprDefaultGrate, "include top steel grizzly screening grate")
	fs.BoolVar(&fill, "fill", mhprDefaultFill, "include bulk ore, gravel, or grain fill mound inside hopper")
	fs.BoolVar(&ladder, "ladder", mhprDefaultLadder, "include maintenance access ladder and handrails")
	fs.StringVar(&color, "color", "", "primary hopper finish `color`: yellow, blue, rusted, galvanized, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mhprDefaultSeed, "deterministic PRNG `seed` for ore chunks, fill mound, and surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hopper takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hopper needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "ore", "forklift", "grain", "concrete", "rail", "scifi":
		default:
			return clikit.Usagef("-style must be ore, forklift, grain, concrete, rail, or scifi, got %q", preset)
		}

		if !mhprIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "yellow", "blue", "rusted", "galvanized", "scifi":
		default:
			return clikit.Usagef("-color must be yellow, blue, rusted, galvanized, or scifi, got %q", color)
		}

		opts := mhprOptions{
			Preset: preset,
			Scale:  scale,
			Grate:  grate,
			Fill:   fill,
			Ladder: ladder,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mhprWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhprResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhopper"},
			mhprReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, grate=%t, fill=%t, ladder=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Grate, rep.Fill, rep.Ladder, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mhprDefaultColorForPreset(preset string) string {
	switch preset {
	case "forklift":
		return "blue"
	case "grain":
		return "galvanized"
	case "concrete":
		return "yellow"
	case "scifi":
		return "scifi"
	case "rail":
		return "rusted"
	default: // ore
		return "rusted"
	}
}

func mhprNormalizeOptions(opts mhprOptions) (mhprOptions, error) {
	opts.Preset = strings.ToLower(strings.TrimSpace(opts.Preset))
	if opts.Preset == "" {
		opts.Preset = mhprDefaultPreset
	}
	switch opts.Preset {
	case "ore", "forklift", "grain", "concrete", "rail", "scifi":
	default:
		return mhprOptions{}, fmt.Errorf("gen mesh hopper: unsupported style %q", opts.Preset)
	}
	if !mhprIsFinite(opts.Scale) || opts.Scale <= 0 {
		return mhprOptions{}, fmt.Errorf("gen mesh hopper: scale must be finite and > 0, got %v", opts.Scale)
	}
	opts.Color = strings.ToLower(strings.TrimSpace(opts.Color))
	if opts.Color == "" {
		opts.Color = mhprDefaultColorForPreset(opts.Preset)
	}
	switch opts.Color {
	case "yellow", "blue", "rusted", "galvanized", "scifi":
	default:
		return mhprOptions{}, fmt.Errorf("gen mesh hopper: unsupported color %q", opts.Color)
	}
	return opts, nil
}

type mhprVec3 struct {
	x, y, z float64
}

type mhprSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mhprNewSubmesh(mat scenemodel.Material) *mhprSubmesh {
	return &mhprSubmesh{material: mat}
}

type mhprMaterials struct {
	steel    *mhprSubmesh
	grate    *mhprSubmesh
	chute    *mhprSubmesh
	fill     *mhprSubmesh
	safety   *mhprSubmesh
	emissive *mhprSubmesh
}

func (m mhprMaterials) list() []*mhprSubmesh {
	return []*mhprSubmesh{m.steel, m.grate, m.chute, m.fill, m.safety, m.emissive}
}

func mhprNewMaterials(opts mhprOptions) mhprMaterials {
	var steelRGB [3]float64
	var steelRough, steelMetal float32

	switch opts.Color {
	case "yellow":
		steelRGB = mhprHexLinear(0xD8, 0x9B, 0x1E)
		steelRough, steelMetal = 0.48, 0.35
	case "blue":
		steelRGB = mhprHexLinear(0x28, 0x5B, 0x8C)
		steelRough, steelMetal = 0.44, 0.40
	case "galvanized":
		steelRGB = mhprHexLinear(0xA6, 0xAE, 0xB4)
		steelRough, steelMetal = 0.34, 0.84
	case "scifi":
		steelRGB = mhprHexLinear(0x3D, 0x48, 0x56)
		steelRough, steelMetal = 0.32, 0.78
	default: // rusted
		steelRGB = mhprHexLinear(0x7C, 0x45, 0x2B)
		steelRough, steelMetal = 0.78, 0.48
	}

	grateRGB := mhprHexLinear(0x2B, 0x2F, 0x34)
	grateRough, grateMetal := float32(0.46), float32(0.84)

	chuteRGB := mhprHexLinear(0x42, 0x47, 0x4E)
	chuteRough, chuteMetal := float32(0.38), float32(0.82)

	var fillRGB [3]float64
	var fillRough, fillMetal float32
	switch opts.Preset {
	case "grain":
		fillRGB = mhprHexLinear(0xD4, 0xA8, 0x4B)
		fillRough, fillMetal = 0.88, 0.0
	case "concrete":
		fillRGB = mhprHexLinear(0x7D, 0x80, 0x7E)
		fillRough, fillMetal = 0.72, 0.0
	case "forklift":
		fillRGB = mhprHexLinear(0x52, 0x54, 0x58)
		fillRough, fillMetal = 0.56, 0.65
	case "scifi":
		fillRGB = mhprHexLinear(0x2F, 0x7A, 0x92)
		fillRough, fillMetal = 0.35, 0.25
	default: // ore, rail
		fillRGB = mhprHexLinear(0x54, 0x4B, 0x44)
		fillRough, fillMetal = 0.90, 0.12
	}

	safetyRGB := mhprHexLinear(0xE8, 0xB4, 0x1A)
	safetyRough, safetyMetal := float32(0.42), float32(0.28)
	if opts.Preset == "scifi" {
		safetyRGB = mhprHexLinear(0xE6, 0x7E, 0x22)
		safetyRough, safetyMetal = 0.36, 0.45
	}

	emissiveRGB := mhprHexLinear(0x22, 0xD8, 0xF0)

	return mhprMaterials{
		steel: mhprNewSubmesh(scenemodel.Material{
			Name:      "hopper_steel",
			BaseColor: mhprVec4Color(steelRGB),
			Roughness: steelRough,
			Metallic:  steelMetal,
		}),
		grate: mhprNewSubmesh(scenemodel.Material{
			Name:      "hopper_grate",
			BaseColor: mhprVec4Color(grateRGB),
			Roughness: grateRough,
			Metallic:  grateMetal,
		}),
		chute: mhprNewSubmesh(scenemodel.Material{
			Name:      "hopper_chute",
			BaseColor: mhprVec4Color(chuteRGB),
			Roughness: chuteRough,
			Metallic:  chuteMetal,
		}),
		fill: mhprNewSubmesh(scenemodel.Material{
			Name:      "hopper_fill",
			BaseColor: mhprVec4Color(fillRGB),
			Roughness: fillRough,
			Metallic:  fillMetal,
		}),
		safety: mhprNewSubmesh(scenemodel.Material{
			Name:      "hopper_safety",
			BaseColor: mhprVec4Color(safetyRGB),
			Roughness: safetyRough,
			Metallic:  safetyMetal,
		}),
		emissive: mhprNewSubmesh(scenemodel.Material{
			Name:      "hopper_emissive",
			BaseColor: mhprVec4Color(emissiveRGB),
			Roughness: 0.18,
			Metallic:  0.0,
			Emissive: math3d.Vec3{
				X: float32(emissiveRGB[0]) * 2.6,
				Y: float32(emissiveRGB[1]) * 2.6,
				Z: float32(emissiveRGB[2]) * 2.6,
			},
		}),
	}
}

func mhprBuild(opts mhprOptions) (*scenemodel.Built, mhprReport, error) {
	cfg, err := mhprNormalizeOptions(opts)
	if err != nil {
		return nil, mhprReport{}, err
	}

	rng := mhprNewRNG(cfg.Seed)
	mats := mhprNewMaterials(cfg)

	switch cfg.Preset {
	case "ore":
		mhprBuildOre(cfg, rng, mats)
	case "forklift":
		mhprBuildForklift(cfg, rng, mats)
	case "grain":
		mhprBuildGrain(cfg, rng, mats)
	case "concrete":
		mhprBuildConcrete(cfg, rng, mats)
	case "rail":
		mhprBuildRail(cfg, rng, mats)
	case "scifi":
		mhprBuildSciFi(cfg, rng, mats)
	}

	submeshes := mats.list()

	// Apply uniform scale and ground cleanly onto Y=0.
	minY := math.Inf(1)
	for _, sm := range submeshes {
		for i := range sm.positions {
			sm.positions[i].X *= float32(cfg.Scale)
			sm.positions[i].Y *= float32(cfg.Scale)
			sm.positions[i].Z *= float32(cfg.Scale)
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sm := range submeshes {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, v := range sm.positions {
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

		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, mhprReport{}, fmt.Errorf("gen mesh hopper: style %q produced no geometry", cfg.Preset)
	}

	nodeName := "hopper_" + cfg.Preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mhprReport{}, fmt.Errorf("gen mesh hopper: build scene graph: %w", err)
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

	rep := mhprReport{
		Preset:    cfg.Preset,
		Scale:     cfg.Scale,
		Grate:     cfg.Grate,
		Fill:      cfg.Fill,
		Ladder:    cfg.Ladder,
		Color:     cfg.Color,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhprCleanVec3(bMin),
		BoundsMax: mhprCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhprWriteGLB(outPath string, opts mhprOptions) (mhprReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhprReport{}, errors.New("gen mesh hopper: output path is required")
	}

	built, rep, err := mhprBuild(opts)
	if err != nil {
		return mhprReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhprReport{}, fmt.Errorf("gen mesh hopper: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhprReport{}, fmt.Errorf("gen mesh hopper: mkdir: %w", err)
	}
	if err := mhprWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhprReport{}, fmt.Errorf("gen mesh hopper: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// mhprBuildOre builds a tall elevated inverted-pyramid steel mining ore-loading hopper.
func mhprBuildOre(cfg mhprOptions, rng *mhprRNG, m mhprMaterials) {
	colSpan := 1.22
	colTopY := 3.35
	hopperBottomY := 1.55
	hopperMidY := 3.35
	hopperTopY := 3.88

	// 4 H-beam columns with bolted base plates.
	corners := [4][2]float64{
		{-colSpan, -colSpan},
		{colSpan, -colSpan},
		{colSpan, colSpan},
		{-colSpan, colSpan},
	}
	for _, c := range corners {
		mhprAddBox(m.grate, c[0], 0.03, c[1], 0.34, 0.06, 0.34)
		mhprAddHBeamVertical(m.steel, c[0], 0.06, c[1], colTopY-0.06, 0.18, 0.18, 0.028)
		// Corner bolts on base plate.
		for _, bx := range []float64{-0.12, 0.12} {
			for _, bz := range []float64{-0.12, 0.12} {
				mhprAddBox(m.chute, c[0]+bx, 0.075, c[1]+bz, 0.03, 0.03, 0.03)
			}
		}
	}

	// Horizontal perimeter tie beams at mid and upper levels.
	for _, y := range []float64{2.15, 3.28} {
		mhprAddBox(m.steel, 0, y, -colSpan, colSpan*2+0.16, 0.14, 0.12)
		mhprAddBox(m.steel, 0, y, colSpan, colSpan*2+0.16, 0.14, 0.12)
		mhprAddBox(m.steel, -colSpan, y, 0, 0.12, 0.14, colSpan*2+0.16)
		mhprAddBox(m.steel, colSpan, y, 0, 0.12, 0.14, colSpan*2+0.16)
	}

	// Cross-bracing on back (-Z) and left/right (-X, +X) sides; leave front (+Z) open for loading.
	mhprAddStrut(m.grate, mhprVec3{-colSpan, 0.25, -colSpan}, mhprVec3{colSpan, 2.10, -colSpan}, 0.055)
	mhprAddStrut(m.grate, mhprVec3{colSpan, 0.25, -colSpan}, mhprVec3{-colSpan, 2.10, -colSpan}, 0.055)
	for _, sx := range []float64{-colSpan, colSpan} {
		mhprAddStrut(m.grate, mhprVec3{sx, 0.25, -colSpan}, mhprVec3{sx, 2.10, colSpan}, 0.055)
		mhprAddStrut(m.grate, mhprVec3{sx, 0.25, colSpan}, mhprVec3{sx, 2.10, -colSpan}, 0.055)
	}

	// Inverted truncated-pyramid hopper walls (hollow with wall thickness).
	mhprAddHollowFrustumBox(m.steel, 0, hopperBottomY, hopperMidY, 0, 0.86, 0.86, 2.52, 2.52, 0.07)
	// Vertical upper hopper collar.
	mhprAddHollowRectWall(m.steel, 0, hopperMidY, hopperTopY, 0, 2.52, 2.52, 0.07)
	// Rolled top flange rim.
	mhprAddRectFrame(m.grate, 0, hopperTopY+0.03, 0, 2.66, 2.66, 0.12, 0.06)

	// Exterior vertical stiffener ribs on all 4 sides of the upper collar & sloped sides.
	for _, s := range []float64{-0.7, 0.0, 0.7} {
		mhprAddBox(m.steel, s, (hopperMidY+hopperTopY)*0.5, 1.29, 0.06, hopperTopY-hopperMidY, 0.08)
		mhprAddBox(m.steel, s, (hopperMidY+hopperTopY)*0.5, -1.29, 0.06, hopperTopY-hopperMidY, 0.08)
		mhprAddBox(m.steel, 1.29, (hopperMidY+hopperTopY)*0.5, s, 0.08, hopperTopY-hopperMidY, 0.06)
		mhprAddBox(m.steel, -1.29, (hopperMidY+hopperTopY)*0.5, s, 0.08, hopperTopY-hopperMidY, 0.06)
	}

	// Bottom discharge chute and slide gate.
	mhprAddHollowRectWall(m.chute, 0, 1.05, hopperBottomY, 0, 0.78, 0.78, 0.05)
	// Flanged collar at throat.
	mhprAddBox(m.grate, 0, hopperBottomY, 0, 0.96, 0.08, 0.96)
	// Angled discharge lip towards +Z.
	mhprAddSlopedChuteLip(m.chute, 0, 1.05, 0.25, 0.76, 0.52, 0.22)
	// Slide-gate plate & guide rails.
	mhprAddBox(m.grate, 0.22, 1.32, 0, 1.08, 0.04, 0.84)
	mhprAddBox(m.chute, 0.78, 1.32, 0, 0.18, 0.08, 0.18)
	// Manual slide-gate lever & handwheel.
	mhprAddStrut(m.safety, mhprVec3{0.82, 1.32, 0}, mhprVec3{1.22, 1.62, 0.12}, 0.032)
	mhprAddCylinder(m.safety, 1.22, 1.62, 0.12, 0.05, 0.14, 10, 0)

	// Optional grizzly screening grate on top.
	if cfg.Grate {
		mhprAddGrizzlyGrate(m.grate, 0, hopperTopY+0.08, 0, 2.48, 2.48, 9, 0.045, 0.09)
	}

	// Optional bulk ore fill inside hopper + spilled ore mound on ground.
	if cfg.Fill {
		mhprAddBulkMound(m.fill, rng, 0, hopperMidY+0.12, 0, 1.12, 1.12, 0.42, 16)
		mhprAddOreRocks(m.fill, rng, 0, hopperMidY+0.34, 0, 0.92, 0.92, 14, 0.11, 0.22)
		// Spilled ore mound underneath the chute grounded at Y=0.
		mhprAddBulkMound(m.fill, rng, 0, 0.0, 0.18, 0.78, 0.72, 0.34, 14)
		mhprAddOreRocks(m.fill, rng, 0, 0.06, 0.22, 0.65, 0.58, 9, 0.06, 0.13)
	}

	// Optional side maintenance access ladder + top inspection rail.
	if cfg.Ladder {
		mhprAddLadder(m.safety, 1.38, 0.0, 0.0, hopperTopY+0.10, 0.46, 12, true)
		// Safety handrail along +X top edge.
		mhprAddHandrailSegment(m.safety, 1.32, hopperTopY+0.06, -1.28, 1.32, hopperTopY+0.06, 1.28, 0.95)
	}
}

// mhprBuildForklift builds a self-dumping angled steel forklift scrap hopper bin.
func mhprBuildForklift(cfg mhprOptions, rng *mhprRNG, m mhprMaterials) {
	// Channel-iron base frame resting at Y=0.
	baseW := 1.28
	baseL := 1.62
	mhprAddBox(m.grate, -baseW*0.44, 0.05, 0, 0.14, 0.10, baseL)
	mhprAddBox(m.grate, baseW*0.44, 0.05, 0, 0.14, 0.10, baseL)
	mhprAddBox(m.grate, 0, 0.05, -baseL*0.45, baseW, 0.10, 0.14)
	mhprAddBox(m.grate, 0, 0.05, baseL*0.45, baseW, 0.10, 0.14)

	// Twin forklift tine pockets.
	for _, px := range []float64{-0.32, 0.32} {
		mhprAddBox(m.grate, px, 0.13, 0, 0.24, 0.03, baseL-0.08)
		mhprAddBox(m.grate, px-0.11, 0.075, 0, 0.03, 0.11, baseL-0.08)
		mhprAddBox(m.grate, px+0.11, 0.075, 0, 0.03, 0.11, baseL-0.08)
	}

	// Curved rocker tracks on left and right.
	for _, rx := range []float64{-0.48, 0.48} {
		mhprAddStrut(m.chute, mhprVec3{rx, 0.14, -0.58}, mhprVec3{rx, 0.26, -0.15}, 0.05)
		mhprAddStrut(m.chute, mhprVec3{rx, 0.26, -0.15}, mhprVec3{rx, 0.28, 0.30}, 0.05)
		mhprAddStrut(m.chute, mhprVec3{rx, 0.28, 0.30}, mhprVec3{rx, 0.42, 0.68}, 0.05)
	}

	// Self-dumping angled bin body:
	// Rear vertical wall at z = -0.68, y = 0.26..1.28; front sloped chute from (z=0.18, y=0.26) to (z=0.92, y=1.18).
	wHalf := 0.64
	wallT := 0.045
	// Bottom floor plate.
	mhprAddBox(m.steel, 0, 0.28, -0.25, wHalf*2, wallT, 0.88)
	// Rear vertical wall.
	mhprAddBox(m.steel, 0, 0.78, -0.68, wHalf*2, 1.04, wallT)
	// Front sloped dumping plate.
	mhprAddSlopedPlate(m.steel,
		mhprVec3{-wHalf, 0.28, 0.18},
		mhprVec3{wHalf, 0.28, 0.18},
		mhprVec3{wHalf, 1.18, 0.92},
		mhprVec3{-wHalf, 1.18, 0.92},
		wallT)
	// Left & right trapezoidal side walls.
	for _, sx := range []float64{-wHalf, wHalf} {
		mhprAddTrapezoidSideWall(m.steel, sx, 0.28, 1.28, -0.68, 0.18, 0.92, 1.18, wallT)
		// Exterior diagonal reinforcement rib.
		sign := 1.0
		if sx < 0 {
			sign = -1.0
		}
		mhprAddStrut(m.grate, mhprVec3{sx + sign*0.03, 0.36, -0.60}, mhprVec3{sx + sign*0.03, 1.12, 0.72}, 0.035)
	}
	// Reinforced top lip around bin perimeter.
	mhprAddBox(m.grate, 0, 1.29, -0.68, wHalf*2+0.08, 0.05, 0.08)
	mhprAddStrut(m.grate, mhprVec3{-wHalf, 1.28, -0.68}, mhprVec3{-wHalf, 1.19, 0.92}, 0.045)
	mhprAddStrut(m.grate, mhprVec3{wHalf, 1.28, -0.68}, mhprVec3{wHalf, 1.19, 0.92}, 0.045)

	// Rear latch release handle & safety pull bar.
	mhprAddBox(m.chute, 0, 0.42, -0.74, 0.28, 0.22, 0.08)
	mhprAddStrut(m.safety, mhprVec3{0.0, 0.48, -0.76}, mhprVec3{0.0, 1.18, -0.82}, 0.025)
	mhprAddBox(m.safety, 0, 1.20, -0.82, 0.26, 0.04, 0.04)

	// Optional top screening grate.
	if cfg.Grate {
		mhprAddGrizzlyGrate(m.grate, 0, 1.24, 0.05, 1.22, 1.38, 7, 0.026, 0.045)
	}

	// Optional scrap/aggregate fill mound.
	if cfg.Fill {
		mhprAddBulkMound(m.fill, rng, 0, 0.88, -0.02, 0.56, 0.62, 0.28, 12)
		mhprAddOreRocks(m.fill, rng, 0, 0.98, 0.0, 0.46, 0.50, 12, 0.06, 0.14)
	}

	// Optional side inspection rungs & rear grab handle.
	if cfg.Ladder {
		mhprAddLadder(m.safety, -wHalf-0.08, 0.08, -0.22, 1.26, 0.34, 4, false)
	}
}

// mhprBuildGrain builds a galvanized agricultural gravity-flow seed/grain funnel hopper on wheels with auger spout.
func mhprBuildGrain(cfg mhprOptions, rng *mhprRNG, m mhprMaterials) {
	// Wheeled undercarriage frame.
	wheelR := 0.36
	wheelW := 0.14
	axleY := wheelR
	axleX := 0.98
	axleZ := 0.92

	// 4 wheels resting at Y=0.
	wheelPos := [4][2]float64{
		{-axleX, -axleZ},
		{axleX, -axleZ},
		{-axleX, axleZ},
		{axleX, axleZ},
	}
	for _, wp := range wheelPos {
		mhprAddCylinderX(m.grate, wp[0], axleY, wp[1], wheelR, wheelW, 14)
		mhprAddCylinderX(m.chute, wp[0], axleY, wp[1], wheelR*0.42, wheelW+0.03, 10)
	}
	// Front and rear axles.
	mhprAddCylinderX(m.chute, 0, axleY, -axleZ, 0.05, axleX*2+0.12, 10)
	mhprAddCylinderX(m.chute, 0, axleY, axleZ, 0.05, axleX*2+0.12, 10)

	// Chassis longitudinal rails & crossmembers.
	chassisY := 0.58
	mhprAddBox(m.grate, -0.78, chassisY, 0, 0.10, 0.12, 2.24)
	mhprAddBox(m.grate, 0.78, chassisY, 0, 0.10, 0.12, 2.24)
	mhprAddBox(m.grate, 0, chassisY, -0.96, 1.66, 0.12, 0.10)
	mhprAddBox(m.grate, 0, chassisY, 0.96, 1.66, 0.12, 0.10)
	// Axle risers.
	for _, wp := range wheelPos {
		sx := 0.78
		if wp[0] < 0 {
			sx = -0.78
		}
		mhprAddBox(m.grate, sx, (axleY+chassisY)*0.5, wp[1], 0.09, chassisY-axleY, 0.10)
	}
	// Front tow tongue hitch bar.
	mhprAddStrut(m.grate, mhprVec3{-0.45, chassisY, 1.05}, mhprVec3{0, 0.42, 1.85}, 0.05)
	mhprAddStrut(m.grate, mhprVec3{0.45, chassisY, 1.05}, mhprVec3{0, 0.42, 1.85}, 0.05)
	mhprAddBox(m.safety, 0, 0.42, 1.90, 0.14, 0.05, 0.14)

	// Gravity-flow galvanized funnel bin: lower pyramid + upper vertical wagon walls.
	mhprAddHollowFrustumBox(m.steel, 0, 0.70, 1.68, 0, 0.54, 0.54, 1.92, 2.38, 0.05)
	mhprAddHollowRectWall(m.steel, 0, 1.68, 2.38, 0, 1.92, 2.38, 0.05)
	mhprAddRectFrame(m.grate, 0, 2.41, 0, 2.02, 2.48, 0.09, 0.05)

	// Vertical corrugation ribs on the galvanized sides.
	for _, rz := range []float64{-0.85, -0.42, 0.0, 0.42, 0.85} {
		mhprAddBox(m.steel, 0.99, 2.03, rz, 0.04, 0.68, 0.04)
		mhprAddBox(m.steel, -0.99, 2.03, rz, 0.04, 0.68, 0.04)
	}
	// Corner support struts from chassis to upper rim.
	for _, cx := range []float64{-0.82, 0.82} {
		for _, cz := range []float64{-0.98, 0.98} {
			mhprAddStrut(m.grate, mhprVec3{cx, chassisY, cz}, mhprVec3{cx * 1.15, 1.72, cz * 1.15}, 0.045)
		}
	}

	// Bottom grain sump & angled discharge auger spout.
	mhprAddBox(m.chute, 0, 0.64, 0, 0.62, 0.18, 0.62)
	mhprAddStrut(m.chute, mhprVec3{0.25, 0.64, 0.0}, mhprVec3{1.75, 2.05, 0.0}, 0.11)
	// Auger drive motor & curved discharge spout.
	mhprAddBox(m.grate, 0.35, 0.54, 0.24, 0.28, 0.24, 0.22)
	mhprAddCylinder(m.chute, 1.82, 1.82, 0.0, 0.10, 0.38, 12, 0)
	mhprAddCylinder(m.safety, 1.82, 1.60, 0.0, 0.11, 0.08, 12, 0)

	// Optional top scalping screen grate.
	if cfg.Grate {
		mhprAddGrizzlyGrate(m.grate, 0, 2.43, 0, 1.88, 2.32, 10, 0.025, 0.04)
	}

	// Optional golden grain mound.
	if cfg.Fill {
		mhprAddBulkMound(m.fill, rng, 0, 2.02, 0, 0.90, 1.12, 0.38, 18)
	}

	// Optional rear access ladder.
	if cfg.Ladder {
		mhprAddLadder(m.safety, 0.0, 0.56, -1.26, 2.46, 0.42, 6, false)
	}
}

// mhprBuildConcrete builds a hanging crane concrete pouring bucket hopper with lever gate and lifting bail.
func mhprBuildConcrete(cfg mhprOptions, rng *mhprRNG, m mhprMaterials) {
	seg := 16
	// Circular protective ground stand ring at Y=0.
	mhprAddHollowCylinder(m.grate, 0, 0.0, 0.10, 0, 0.84, 0.76, seg)
	// 4 vertical stand legs connecting ring to main bucket body.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		lx := math.Cos(ang) * 0.78
		lz := math.Sin(ang) * 0.78
		mhprAddStrut(m.steel, mhprVec3{lx, 0.08, lz}, mhprVec3{lx * 1.06, 1.52, lz * 1.06}, 0.048)
	}

	// Conical concrete hopper bottom + cylindrical upper drum.
	mhprAddHollowFrustumCyl(m.steel, 0, 0.52, 1.52, 0, 0.24, 0.86, 0.05, seg)
	mhprAddHollowCylinder(m.steel, 0, 1.52, 2.42, 0, 0.86, 0.81, seg)
	// Reinforced top and mid rings.
	mhprAddHollowCylinder(m.grate, 0, 1.48, 1.56, 0, 0.91, 0.84, seg)
	mhprAddHollowCylinder(m.grate, 0, 2.38, 2.46, 0, 0.92, 0.81, seg)

	// Bottom discharge sleeve & clamshell lever gate.
	mhprAddHollowCylinder(m.chute, 0, 0.26, 0.56, 0, 0.26, 0.21, 14)
	mhprAddBox(m.grate, 0, 0.38, 0, 0.58, 0.14, 0.36)
	// Curved lever gate arm extending outward.
	mhprAddStrut(m.safety, mhprVec3{0.28, 0.38, 0}, mhprVec3{0.98, 0.74, 0}, 0.035)
	mhprAddStrut(m.safety, mhprVec3{0.98, 0.74, 0}, mhprVec3{1.10, 1.38, 0}, 0.032)
	mhprAddCylinder(m.safety, 1.10, 1.42, 0, 0.045, 0.16, 10, 0)

	// Overhead crane lifting bail yoke + top shackle eye.
	for _, sx := range []float64{-0.88, 0.88} {
		// Side trunnion pivot bosses.
		mhprAddBox(m.grate, sx, 2.18, 0, 0.14, 0.24, 0.20)
		mhprAddStrut(m.grate, mhprVec3{sx, 2.24, 0}, mhprVec3{sx * 0.72, 3.06, 0}, 0.052)
		mhprAddStrut(m.grate, mhprVec3{sx * 0.72, 3.06, 0}, mhprVec3{0, 3.36, 0}, 0.052)
	}
	// Shackle loop at top apex.
	mhprAddBox(m.safety, 0, 3.38, 0, 0.22, 0.14, 0.12)
	mhprAddCylinderZ(m.chute, 0, 3.48, 0, 0.10, 0.08, 12)

	// Optional rebar screening grate across top drum.
	if cfg.Grate {
		mhprAddCircularGrate(m.grate, 0, 2.42, 0, 0.82, 5, 0.03)
	}

	// Optional wet concrete mound inside drum.
	if cfg.Fill {
		mhprAddBulkMound(m.fill, rng, 0, 2.08, 0, 0.78, 0.78, 0.24, 16)
	}

	// Optional side climb rungs.
	if cfg.Ladder {
		mhprAddLadder(m.safety, 0.0, 0.12, 0.94, 2.40, 0.36, 7, false)
	}
}

// mhprBuildRail builds a drive-through quarry truck-loading overhead twin-chute hopper gantry.
func mhprBuildRail(cfg mhprOptions, rng *mhprRNG, m mhprMaterials) {
	spanX := 2.45 // 4.9m total gantry width
	depthZ := 1.48
	deckY := 3.45
	bunkerMidY := 4.75
	bunkerTopY := 5.45

	// 6 H-beam gantry columns (3 on left, 3 on right) on plinth pads at Y=0.
	for _, sx := range []float64{-spanX, spanX} {
		for _, sz := range []float64{-depthZ, 0, depthZ} {
			mhprAddBox(m.grate, sx, 0.08, sz, 0.48, 0.16, 0.48)
			mhprAddHBeamVertical(m.steel, sx, 0.16, sz, deckY-0.16, 0.22, 0.22, 0.034)
		}
		// Longitudinal side beams & diagonal knee braces.
		mhprAddBox(m.steel, sx, deckY, 0, 0.24, 0.24, depthZ*2+0.44)
		mhprAddStrut(m.grate, mhprVec3{sx, 0.35, -depthZ}, mhprVec3{sx, deckY - 0.15, 0}, 0.065)
		mhprAddStrut(m.grate, mhprVec3{sx, 0.35, depthZ}, mhprVec3{sx, deckY - 0.15, 0}, 0.065)
	}

	// Overhead transverse bridge girders spanning the drive-through bay.
	for _, sz := range []float64{-depthZ, depthZ} {
		mhprAddBox(m.steel, 0, deckY, sz, spanX*2+0.36, 0.28, 0.24)
		// Corner knee braces into drive-through clearance.
		mhprAddStrut(m.grate, mhprVec3{-spanX, deckY - 0.95, sz}, mhprVec3{-spanX + 0.85, deckY, sz}, 0.07)
		mhprAddStrut(m.grate, mhprVec3{spanX, deckY - 0.95, sz}, mhprVec3{spanX - 0.85, deckY, sz}, 0.07)
	}

	// Twin overhead inverted-pyramid funnels (at x = -1.15 and x = +1.15) feeding from one long bunker.
	bayCenters := [2]float64{-1.15, 1.15}
	for _, bx := range bayCenters {
		mhprAddHollowFrustumBox(m.steel, bx, 2.75, bunkerMidY, 0, 0.72, 0.72, 2.22, 2.68, 0.07)
		// Bottom chute & pneumatic gate.
		mhprAddHollowRectWall(m.chute, bx, 2.28, 2.75, 0, 0.68, 0.68, 0.05)
		mhprAddBox(m.grate, bx, 2.74, 0, 0.86, 0.08, 0.86)
		mhprAddBox(m.chute, bx, 2.48, 0.44, 0.56, 0.14, 0.24)
		mhprAddCylinder(m.safety, bx+0.38, 2.52, 0.44, 0.05, 0.32, 10, 0)
	}

	// Shared upper rectangular bunker walls.
	mhprAddHollowRectWall(m.steel, 0, bunkerMidY, bunkerTopY, 0, 4.56, 2.68, 0.08)
	mhprAddRectFrame(m.grate, 0, bunkerTopY+0.04, 0, 4.72, 2.84, 0.14, 0.07)
	// Exterior vertical stiffener ribs.
	for _, rx := range []float64{-1.8, -0.9, 0.0, 0.9, 1.8} {
		mhprAddBox(m.steel, rx, (bunkerMidY+bunkerTopY)*0.5, 1.38, 0.07, bunkerTopY-bunkerMidY, 0.09)
		mhprAddBox(m.steel, rx, (bunkerMidY+bunkerTopY)*0.5, -1.38, 0.07, bunkerTopY-bunkerMidY, 0.09)
	}

	// Optional full-length grizzly rock grate.
	if cfg.Grate {
		mhprAddGrizzlyGrate(m.grate, 0, bunkerTopY+0.09, 0, 4.50, 2.62, 15, 0.045, 0.09)
	}

	// Optional dual bulk ore mounds + curb spill piles.
	if cfg.Fill {
		for _, bx := range bayCenters {
			mhprAddBulkMound(m.fill, rng, bx, bunkerMidY+0.25, 0, 1.05, 1.18, 0.45, 14)
			mhprAddOreRocks(m.fill, rng, bx, bunkerMidY+0.48, 0, 0.82, 0.92, 9, 0.10, 0.20)
		}
		mhprAddBulkMound(m.fill, rng, -spanX+0.48, 0.0, 0.25, 0.42, 0.68, 0.22, 10)
		mhprAddBulkMound(m.fill, rng, spanX-0.48, 0.0, -0.25, 0.42, 0.68, 0.22, 10)
	}

	// Optional end-column caged ladder + upper operator catwalk.
	if cfg.Ladder {
		mhprAddLadder(m.safety, spanX+0.22, 0.0, 0.0, bunkerTopY+0.12, 0.46, 17, true)
		// Operator catwalk platform along +Z side at deckY.
		mhprAddBox(m.grate, 0, deckY+0.16, depthZ+0.48, spanX*2+0.30, 0.06, 0.68)
		mhprAddHandrailSegment(m.safety, -spanX, deckY+0.19, depthZ+0.80, spanX, deckY+0.19, depthZ+0.80, 1.0)
	}
}

// mhprBuildSciFi builds an armored automated resource-intake funnel hopper with laser grate and glowing fill gauge.
func mhprBuildSciFi(cfg mhprOptions, rng *mhprRNG, m mhprMaterials) {
	// 4 splayed armored stabilizer legs with hydraulic pistons and wide footpads at Y=0.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cx, cz := math.Cos(ang), math.Sin(ang)
		footX, footZ := cx*1.48, cz*1.48
		hipX, hipZ := cx*0.92, cz*0.92

		// Armored footpad.
		mhprAddCylinder(m.grate, footX, 0.0, footZ, 0.26, 0.10, 8, 0)
		// Main angled armored leg strut.
		mhprAddStrut(m.steel, mhprVec3{footX, 0.08, footZ}, mhprVec3{hipX, 1.68, hipZ}, 0.13)
		// Secondary hydraulic damper rod.
		mhprAddStrut(m.chute, mhprVec3{footX * 0.86, 0.14, footZ * 0.86}, mhprVec3{hipX * 0.82, 1.42, hipZ * 0.82}, 0.048)
		// Accent knee collar.
		mhprAddBox(m.safety, (footX+hipX)*0.5, 0.90, (footZ+hipZ)*0.5, 0.22, 0.14, 0.22)
	}

	// Armored octagonal lower hopper funnel + upper intake collar.
	mhprAddHollowFrustumCyl(m.steel, 0, 1.25, 2.72, 0, 0.56, 1.34, 0.09, 8)
	mhprAddHollowCylinder(m.steel, 0, 2.72, 3.38, 0, 1.38, 1.24, 8)
	// Heavy chamfered upper armor bezel.
	mhprAddHollowCylinder(m.grate, 0, 3.32, 3.48, 0, 1.48, 1.22, 8)

	// Exterior vertical bulkhead armor ribs at 4 cardinal directions.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		rx := math.Cos(ang) * 1.40
		rz := math.Sin(ang) * 1.40
		mhprAddBox(m.grate, rx, 2.95, rz, 0.22, 0.82, 0.22)
	}

	// Automated magnetic/pneumatic bottom transfer chute.
	mhprAddHollowCylinder(m.chute, 0, 0.62, 1.28, 0, 0.48, 0.40, 8)
	mhprAddHollowCylinder(m.grate, 0, 0.78, 0.90, 0, 0.56, 0.46, 8)
	mhprAddHollowCylinder(m.grate, 0, 1.04, 1.16, 0, 0.56, 0.46, 8)

	// Front glowing segmented fill-level gauge panel (+Z face).
	mhprAddBox(m.grate, 0, 2.98, 1.44, 0.34, 0.68, 0.10)
	for i := 0; i < 5; i++ {
		gy := 2.72 + float64(i)*0.12
		if cfg.Fill || i == 0 {
			mhprAddBox(m.emissive, 0, gy, 1.50, 0.22, 0.065, 0.03)
		} else {
			mhprAddBox(m.chute, 0, gy, 1.50, 0.22, 0.065, 0.03)
		}
	}
	// Side status beacon strips.
	for _, sx := range []float64{-1.45, 1.45} {
		mhprAddBox(m.emissive, sx, 3.24, 0, 0.04, 0.12, 0.38)
	}

	// Optional laser sorting grate across the intake aperture.
	if cfg.Grate {
		mhprAddCircularGrate(m.grate, 0, 3.44, 0, 1.24, 3, 0.04)
		// Glowing laser emitter beams crossing the aperture.
		for _, off := range []float64{-0.58, 0.0, 0.58} {
			halfLen := math.Sqrt(math.Max(0.04, 1.20*1.20-off*off))
			mhprAddStrut(m.emissive, mhprVec3{-halfLen, 3.46, off}, mhprVec3{halfLen, 3.46, off}, 0.018)
		}
	}

	// Optional crystalline mineral fill mound.
	if cfg.Fill {
		mhprAddBulkMound(m.fill, rng, 0, 2.86, 0, 1.12, 1.12, 0.36, 12)
		mhprAddOreRocks(m.fill, rng, 0, 3.06, 0, 0.88, 0.88, 10, 0.10, 0.22)
	}

	// Optional armored maintenance rungs.
	if cfg.Ladder {
		mhprAddLadder(m.safety, 0.0, 0.12, -1.48, 3.42, 0.44, 10, false)
	}
}

// ---------------------------------------------------------------------------
// Composite structural helpers
// ---------------------------------------------------------------------------

func mhprAddHBeamVertical(sm *mhprSubmesh, cx, baseY, cz, height, width, depth, thick float64) {
	midY := baseY + height*0.5
	// Front & back flanges.
	mhprAddBox(sm, cx, midY, cz-depth*0.5+thick*0.5, width, height, thick)
	mhprAddBox(sm, cx, midY, cz+depth*0.5-thick*0.5, width, height, thick)
	// Center web.
	mhprAddBox(sm, cx, midY, cz, thick, height, depth-thick*2)
}

func mhprAddRectFrame(sm *mhprSubmesh, cx, cy, cz, outerW, outerD, rimW, height float64) {
	mhprAddBox(sm, cx, cy, cz-outerD*0.5+rimW*0.5, outerW, height, rimW)
	mhprAddBox(sm, cx, cy, cz+outerD*0.5-rimW*0.5, outerW, height, rimW)
	innerD := math.Max(0.02, outerD-rimW*2)
	mhprAddBox(sm, cx-outerW*0.5+rimW*0.5, cy, cz, rimW, height, innerD)
	mhprAddBox(sm, cx+outerW*0.5-rimW*0.5, cy, cz, rimW, height, innerD)
}

func mhprAddHollowRectWall(sm *mhprSubmesh, cx, y0, y1, cz, outerW, outerD, thick float64) {
	h := y1 - y0
	cy := (y0 + y1) * 0.5
	mhprAddBox(sm, cx, cy, cz-outerD*0.5+thick*0.5, outerW, h, thick)
	mhprAddBox(sm, cx, cy, cz+outerD*0.5-thick*0.5, outerW, h, thick)
	innerD := math.Max(0.02, outerD-thick*2)
	mhprAddBox(sm, cx-outerW*0.5+thick*0.5, cy, cz, thick, h, innerD)
	mhprAddBox(sm, cx+outerW*0.5-thick*0.5, cy, cz, thick, h, innerD)
}

func mhprAddHollowFrustumBox(sm *mhprSubmesh, cx, y0, y1, cz, botW, botD, topW, topD, thick float64) {
	bw, bd := botW*0.5, botD*0.5
	tw, td := topW*0.5, topD*0.5
	ibw, ibd := math.Max(0.04, bw-thick), math.Max(0.04, bd-thick)
	itw, itd := math.Max(0.04, tw-thick), math.Max(0.04, td-thick)

	outerBot := [4]mhprVec3{
		{cx - bw, y0, cz - bd},
		{cx + bw, y0, cz - bd},
		{cx + bw, y0, cz + bd},
		{cx - bw, y0, cz + bd},
	}
	outerTop := [4]mhprVec3{
		{cx - tw, y1, cz - td},
		{cx + tw, y1, cz - td},
		{cx + tw, y1, cz + td},
		{cx - tw, y1, cz + td},
	}
	innerBot := [4]mhprVec3{
		{cx - ibw, y0, cz - ibd},
		{cx + ibw, y0, cz - ibd},
		{cx + ibw, y0, cz + ibd},
		{cx - ibw, y0, cz + ibd},
	}
	innerTop := [4]mhprVec3{
		{cx - itw, y1, cz - itd},
		{cx + itw, y1, cz - itd},
		{cx + itw, y1, cz + itd},
		{cx - itw, y1, cz + itd},
	}

	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		// Outer sloped face (outward normal).
		mhprAddQuad(sm, outerBot[j], outerBot[i], outerTop[i], outerTop[j])
		// Inner sloped face (inward normal).
		mhprAddQuad(sm, innerBot[i], innerBot[j], innerTop[j], innerTop[i])
		// Top rim cap.
		mhprAddQuad(sm, outerTop[j], outerTop[i], innerTop[i], innerTop[j])
		// Bottom rim cap.
		mhprAddQuad(sm, innerBot[j], innerBot[i], outerBot[i], outerBot[j])
	}
}

func mhprAddSlopedChuteLip(sm *mhprSubmesh, cx, y, cz, width, length, drop float64) {
	hw := width * 0.5
	mhprAddSlopedPlate(sm,
		mhprVec3{cx - hw, y, cz - length*0.3},
		mhprVec3{cx + hw, y, cz - length*0.3},
		mhprVec3{cx + hw, y - drop, cz + length*0.7},
		mhprVec3{cx - hw, y - drop, cz + length*0.7},
		0.04)
	// Side guide walls on chute lip.
	for _, sx := range []float64{cx - hw, cx + hw} {
		mhprAddStrut(sm, mhprVec3{sx, y + 0.08, cz - length*0.3}, mhprVec3{sx, y - drop + 0.08, cz + length*0.7}, 0.04)
	}
}

func mhprAddTrapezoidSideWall(sm *mhprSubmesh, x, yBot, yTopRear, zRear, zFrontBot, zFrontTop, yTopFront, thick float64) {
	ht := thick * 0.5
	p0 := mhprVec3{x - ht, yBot, zRear}
	p1 := mhprVec3{x - ht, yBot, zFrontBot}
	p2 := mhprVec3{x - ht, yTopFront, zFrontTop}
	p3 := mhprVec3{x - ht, yTopRear, zRear}

	q0 := mhprVec3{x + ht, yBot, zRear}
	q1 := mhprVec3{x + ht, yBot, zFrontBot}
	q2 := mhprVec3{x + ht, yTopFront, zFrontTop}
	q3 := mhprVec3{x + ht, yTopRear, zRear}

	// -X face
	mhprAddQuad(sm, p0, p3, p2, p1)
	// +X face
	mhprAddQuad(sm, q0, q1, q2, q3)
	// Perimeter edges
	mhprAddQuad(sm, p0, p1, q1, q0)
	mhprAddQuad(sm, p1, p2, q2, q1)
	mhprAddQuad(sm, p2, p3, q3, q2)
	mhprAddQuad(sm, p3, p0, q0, q3)
}

func mhprAddGrizzlyGrate(sm *mhprSubmesh, cx, y, cz, width, depth float64, barCount int, barW, barH float64) {
	if barCount < 2 {
		barCount = 2
	}
	// Outer frame.
	mhprAddRectFrame(sm, cx, y, cz, width, depth, barW*1.4, barH)
	// Parallel screening bars along Z.
	for i := 0; i < barCount; i++ {
		t := float64(i+1) / float64(barCount+1)
		bx := cx - width*0.5 + t*width
		mhprAddBox(sm, bx, y, cz, barW, barH, depth-barW*1.6)
	}
	// Transverse tie bars along X.
	for _, zf := range []float64{-0.28, 0.28} {
		mhprAddBox(sm, cx, y, cz+depth*zf, width-barW*1.6, barH*0.55, barW*0.8)
	}
}

func mhprAddCircularGrate(sm *mhprSubmesh, cx, y, cz, radius float64, bars int, thick float64) {
	mhprAddHollowCylinder(sm, cx, y-thick*0.5, y+thick*0.5, cz, radius, radius-thick*1.4, 16)
	for i := -bars / 2; i <= bars/2; i++ {
		off := float64(i) * (radius * 1.55 / float64(bars+1))
		halfLen := math.Sqrt(math.Max(0.02, radius*radius-off*off)) - thick
		if halfLen <= 0.05 {
			continue
		}
		mhprAddBox(sm, cx, y, cz+off, halfLen*2, thick, thick*0.9)
		mhprAddBox(sm, cx+off, y, cz, thick*0.9, thick, halfLen*2)
	}
}

func mhprAddLadder(sm *mhprSubmesh, cx, y0, cz, y1, width float64, rungs int, withCage bool) {
	h := y1 - y0
	cy := (y0 + y1) * 0.5
	hw := width * 0.5
	// Side rails.
	mhprAddBox(sm, cx, cy, cz-hw, 0.04, h, 0.04)
	mhprAddBox(sm, cx, cy, cz+hw, 0.04, h, 0.04)
	// Rungs.
	for i := 0; i < rungs; i++ {
		ry := y0 + (float64(i)+0.5)*h/float64(rungs)
		mhprAddBox(sm, cx, ry, cz, 0.03, 0.03, width)
	}
	// Optional safety cage hoops on upper half.
	if withCage && h > 2.2 {
		cageStart := y0 + h*0.48
		hoops := 3
		for i := 0; i < hoops; i++ {
			hy := cageStart + float64(i)*(y1-cageStart)/float64(hoops)
			mhprAddBox(sm, cx+0.34, hy, cz, 0.03, 0.04, width+0.26)
			mhprAddBox(sm, cx+0.17, hy, cz-hw-0.13, 0.34, 0.04, 0.03)
			mhprAddBox(sm, cx+0.17, hy, cz+hw+0.13, 0.34, 0.04, 0.03)
		}
		// Vertical cage strap at back.
		mhprAddBox(sm, cx+0.34, (cageStart+y1)*0.5, cz, 0.03, y1-cageStart, 0.04)
	}
}

func mhprAddHandrailSegment(sm *mhprSubmesh, x0, y0, z0, x1, y1, z1, height float64) {
	// Posts.
	mhprAddStrut(sm, mhprVec3{x0, y0, z0}, mhprVec3{x0, y0 + height, z0}, 0.032)
	mhprAddStrut(sm, mhprVec3{x1, y1, z1}, mhprVec3{x1, y1 + height, z1}, 0.032)
	mx, my, mz := (x0+x1)*0.5, (y0+y1)*0.5, (z0+z1)*0.5
	mhprAddStrut(sm, mhprVec3{mx, my, mz}, mhprVec3{mx, my + height, mz}, 0.032)
	// Top and mid rails.
	mhprAddStrut(sm, mhprVec3{x0, y0 + height, z0}, mhprVec3{x1, y1 + height, z1}, 0.032)
	mhprAddStrut(sm, mhprVec3{x0, y0 + height*0.5, z0}, mhprVec3{x1, y1 + height*0.5, z1}, 0.025)
}

func mhprAddBulkMound(sm *mhprSubmesh, rng *mhprRNG, cx, baseY, cz, radX, radZ, peakH float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	rings := 4
	ringPts := make([][]mhprVec3, rings+1)
	for r := 0; r <= rings; r++ {
		rf := float64(r) / float64(rings)
		ringPts[r] = make([]mhprVec3, segs)
		for s := 0; s < segs; s++ {
			ang := float64(s) * 2.0 * math.Pi / float64(segs)
			jitter := 0.92 + 0.16*rng.Float64()
			if r == 0 || r == rings {
				jitter = 1.0
			}
			x := cx + math.Cos(ang)*radX*rf*jitter
			z := cz + math.Sin(ang)*radZ*rf*jitter
			hProfile := math.Cos(rf * math.Pi * 0.5)
			hJitter := 1.0
			if r > 0 && r < rings {
				hJitter = 0.88 + 0.24*rng.Float64()
			}
			y := baseY + peakH*hProfile*hJitter
			ringPts[r][s] = mhprVec3{x, y, z}
		}
	}

	apex := mhprVec3{cx, baseY + peakH, cz}
	for s := 0; s < segs; s++ {
		ns := (s + 1) % segs
		mhprAddTri(sm, apex, ringPts[1][ns], ringPts[1][s])
	}
	for r := 1; r < rings; r++ {
		for s := 0; s < segs; s++ {
			ns := (s + 1) % segs
			mhprAddQuad(sm, ringPts[r][s], ringPts[r][ns], ringPts[r+1][ns], ringPts[r+1][s])
		}
	}
	// Flat bottom cap so mound is closed.
	centerBot := mhprVec3{cx, baseY, cz}
	for s := 0; s < segs; s++ {
		ns := (s + 1) % segs
		mhprAddTri(sm, centerBot, ringPts[rings][s], ringPts[rings][ns])
	}
}

func mhprAddOreRocks(sm *mhprSubmesh, rng *mhprRNG, cx, baseY, cz, spreadX, spreadZ float64, count int, minR, maxR float64) {
	for i := 0; i < count; i++ {
		ox := cx + (rng.Float64()*2-1)*spreadX
		oz := cz + (rng.Float64()*2-1)*spreadZ
		r := minR + rng.Float64()*(maxR-minR)
		oy := baseY + r*0.55
		mhprAddRockChunk(sm, rng, ox, oy, oz, r)
	}
}

func mhprAddRockChunk(sm *mhprSubmesh, rng *mhprRNG, cx, cy, cz, r float64) {
	// Deformed octahedron for crisp game-ready low-poly ore chunks.
	sx := r * (0.8 + 0.4*rng.Float64())
	sy := r * (0.6 + 0.4*rng.Float64())
	sz := r * (0.8 + 0.4*rng.Float64())
	top := mhprVec3{cx, cy + sy, cz}
	bot := mhprVec3{cx, cy - sy, cz}
	eq := [4]mhprVec3{
		{cx + sx, cy + (rng.Float64()-0.5)*sy*0.3, cz},
		{cx, cy + (rng.Float64()-0.5)*sy*0.3, cz + sz},
		{cx - sx, cy + (rng.Float64()-0.5)*sy*0.3, cz},
		{cx, cy + (rng.Float64()-0.5)*sy*0.3, cz - sz},
	}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		mhprAddTri(sm, top, eq[j], eq[i])
		mhprAddTri(sm, bot, eq[i], eq[j])
	}
}

// ---------------------------------------------------------------------------
// Low-level mesh primitives
// ---------------------------------------------------------------------------

func mhprAddBox(sm *mhprSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	p000 := mhprVec3{x0, y0, z0}
	p100 := mhprVec3{x1, y0, z0}
	p110 := mhprVec3{x1, y1, z0}
	p010 := mhprVec3{x0, y1, z0}
	p001 := mhprVec3{x0, y0, z1}
	p101 := mhprVec3{x1, y0, z1}
	p111 := mhprVec3{x1, y1, z1}
	p011 := mhprVec3{x0, y1, z1}

	mhprAddQuad(sm, p001, p101, p111, p011) // +Z
	mhprAddQuad(sm, p100, p000, p010, p110) // -Z
	mhprAddQuad(sm, p101, p100, p110, p111) // +X
	mhprAddQuad(sm, p000, p001, p011, p010) // -X
	mhprAddQuad(sm, p011, p111, p110, p010) // +Y
	mhprAddQuad(sm, p000, p100, p101, p001) // -Y
}

func mhprAddSlopedPlate(sm *mhprSubmesh, p0, p1, p2, p3 mhprVec3, thick float64) {
	u := mhprSub(p1, p0)
	v := mhprSub(p3, p0)
	n := mhprNormalizeVec(mhprCross(u, v))
	off := mhprScale(n, thick*0.5)

	a0, a1, a2, a3 := mhprAdd(p0, off), mhprAdd(p1, off), mhprAdd(p2, off), mhprAdd(p3, off)
	b0, b1, b2, b3 := mhprSub(p0, off), mhprSub(p1, off), mhprSub(p2, off), mhprSub(p3, off)

	mhprAddQuad(sm, a0, a1, a2, a3)
	mhprAddQuad(sm, b3, b2, b1, b0)
	mhprAddQuad(sm, b0, b1, a1, a0)
	mhprAddQuad(sm, b1, b2, a2, a1)
	mhprAddQuad(sm, b2, b3, a3, a2)
	mhprAddQuad(sm, b3, b0, a0, a3)
}

func mhprAddStrut(sm *mhprSubmesh, a, b mhprVec3, radius float64) {
	dir := mhprSub(b, a)
	length := mhprLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := mhprScale(dir, 1.0/length)
	up := mhprVec3{0, 1, 0}
	if math.Abs(fwd.y) > 0.92 {
		up = mhprVec3{1, 0, 0}
	}
	right := mhprNormalizeVec(mhprCross(up, fwd))
	ortho := mhprNormalizeVec(mhprCross(fwd, right))

	r := radius
	ringA := [4]mhprVec3{
		mhprAdd(a, mhprAdd(mhprScale(right, -r), mhprScale(ortho, -r))),
		mhprAdd(a, mhprAdd(mhprScale(right, r), mhprScale(ortho, -r))),
		mhprAdd(a, mhprAdd(mhprScale(right, r), mhprScale(ortho, r))),
		mhprAdd(a, mhprAdd(mhprScale(right, -r), mhprScale(ortho, r))),
	}
	ringB := [4]mhprVec3{
		mhprAdd(b, mhprAdd(mhprScale(right, -r), mhprScale(ortho, -r))),
		mhprAdd(b, mhprAdd(mhprScale(right, r), mhprScale(ortho, -r))),
		mhprAdd(b, mhprAdd(mhprScale(right, r), mhprScale(ortho, r))),
		mhprAdd(b, mhprAdd(mhprScale(right, -r), mhprScale(ortho, r))),
	}

	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		mhprAddQuad(sm, ringA[i], ringA[j], ringB[j], ringB[i])
	}
	mhprAddQuad(sm, ringA[3], ringA[2], ringA[1], ringA[0])
	mhprAddQuad(sm, ringB[0], ringB[1], ringB[2], ringB[3])
}

func mhprAddCylinder(sm *mhprSubmesh, cx, y0, cz, radius, height float64, segs int, rotOffset float64) {
	if segs < 6 {
		segs = 6
	}
	y1 := y0 + height
	bot := make([]mhprVec3, segs)
	top := make([]mhprVec3, segs)
	for i := 0; i < segs; i++ {
		ang := rotOffset + float64(i)*2.0*math.Pi/float64(segs)
		px := cx + math.Cos(ang)*radius
		pz := cz + math.Sin(ang)*radius
		bot[i] = mhprVec3{px, y0, pz}
		top[i] = mhprVec3{px, y1, pz}
	}
	botCenter := mhprVec3{cx, y0, cz}
	topCenter := mhprVec3{cx, y1, cz}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mhprAddQuad(sm, bot[j], bot[i], top[i], top[j])
		mhprAddTri(sm, topCenter, top[j], top[i])
		mhprAddTri(sm, botCenter, bot[i], bot[j])
	}
}

func mhprAddCylinderX(sm *mhprSubmesh, cx, cy, cz, radius, length float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	x0, x1 := cx-length*0.5, cx+length*0.5
	left := make([]mhprVec3, segs)
	right := make([]mhprVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		py := cy + math.Cos(ang)*radius
		pz := cz + math.Sin(ang)*radius
		left[i] = mhprVec3{x0, py, pz}
		right[i] = mhprVec3{x1, py, pz}
	}
	cL := mhprVec3{x0, cy, cz}
	cR := mhprVec3{x1, cy, cz}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mhprAddQuad(sm, left[i], left[j], right[j], right[i])
		mhprAddTri(sm, cR, right[i], right[j])
		mhprAddTri(sm, cL, left[j], left[i])
	}
}

func mhprAddCylinderZ(sm *mhprSubmesh, cx, cy, cz, radius, length float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	z0, z1 := cz-length*0.5, cz+length*0.5
	back := make([]mhprVec3, segs)
	front := make([]mhprVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		px := cx + math.Cos(ang)*radius
		py := cy + math.Sin(ang)*radius
		back[i] = mhprVec3{px, py, z0}
		front[i] = mhprVec3{px, py, z1}
	}
	cB := mhprVec3{cx, cy, z0}
	cF := mhprVec3{cx, cy, z1}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mhprAddQuad(sm, back[j], front[j], front[i], back[i])
		mhprAddTri(sm, cF, front[i], front[j])
		mhprAddTri(sm, cB, back[j], back[i])
	}
}

func mhprAddHollowCylinder(sm *mhprSubmesh, cx, y0, y1, cz, outerR, innerR float64, segs int) {
	mhprAddHollowFrustumCyl(sm, cx, y0, y1, cz, outerR, outerR, outerR-innerR, segs)
}

func mhprAddHollowFrustumCyl(sm *mhprSubmesh, cx, y0, y1, cz, botR, topR, thick float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	ibR := math.Max(0.03, botR-thick)
	itR := math.Max(0.03, topR-thick)
	ob := make([]mhprVec3, segs)
	ot := make([]mhprVec3, segs)
	ib := make([]mhprVec3, segs)
	it := make([]mhprVec3, segs)

	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ob[i] = mhprVec3{cx + ca*botR, y0, cz + sa*botR}
		ot[i] = mhprVec3{cx + ca*topR, y1, cz + sa*topR}
		ib[i] = mhprVec3{cx + ca*ibR, y0, cz + sa*ibR}
		it[i] = mhprVec3{cx + ca*itR, y1, cz + sa*itR}
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mhprAddQuad(sm, ob[j], ob[i], ot[i], ot[j])
		mhprAddQuad(sm, ib[i], ib[j], it[j], it[i])
		mhprAddQuad(sm, ot[j], ot[i], it[i], it[j])
		mhprAddQuad(sm, ib[j], ib[i], ob[i], ob[j])
	}
}

func mhprAddQuad(sm *mhprSubmesh, a, b, c, d mhprVec3) {
	nx, ny, nz := mhprTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
		math3d.Vec3{X: float32(d.x), Y: float32(d.y), Z: float32(d.z)},
	)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mhprAddTri(sm *mhprSubmesh, a, b, c mhprVec3) {
	nx, ny, nz := mhprTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

// ---------------------------------------------------------------------------
// Math, color, PRNG, and IO helpers
// ---------------------------------------------------------------------------

func mhprAdd(a, b mhprVec3) mhprVec3           { return mhprVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mhprSub(a, b mhprVec3) mhprVec3           { return mhprVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mhprScale(a mhprVec3, s float64) mhprVec3 { return mhprVec3{a.x * s, a.y * s, a.z * s} }
func mhprLen(a mhprVec3) float64               { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mhprCross(a, b mhprVec3) mhprVec3 {
	return mhprVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mhprNormalizeVec(v mhprVec3) mhprVec3 {
	nx, ny, nz := mhprNormalize3(v.x, v.y, v.z)
	return mhprVec3{nx, ny, nz}
}

func mhprNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mhprTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mhprNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mhprHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mhprSRGBToLinear(float64(r) / 255.0),
		mhprSRGBToLinear(float64(g) / 255.0),
		mhprSRGBToLinear(float64(b) / 255.0),
	}
}

func mhprSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mhprVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mhprIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhprCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// mhprRNG is a deterministic xorshift64* PRNG.
type mhprRNG struct {
	state uint64
}

func mhprNewRNG(seed int64) *mhprRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &mhprRNG{state: s}
}

func (r *mhprRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mhprRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func mhprWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhopper-*.tmp")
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
