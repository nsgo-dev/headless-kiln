package meshcl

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
	mclwmDefaultPreset   = "arcade"
	mclwmDefaultScale    = 1.0
	mclwmDefaultPrizes   = 10
	mclwmDefaultLit      = true
	mclwmDefaultClawDrop = 0.35
	mclwmDefaultSeed     = int64(1)

	mclwmMinPrizes = 4
	mclwmMaxPrizes = 18
)

var MeshclawmachineCommand = &clikit.Command{
	Name:    "meshclawmachine",
	Summary: "Generate procedural arcade claw crane and UFO catcher cabinet GLBs (arcade, ufo, pastel, retro, mini, cyber)",
	Define:  mclwmDefine,
}

type mclwmOptions struct {
	preset   string
	scale    float64
	prizes   int
	lit      bool
	clawDrop float64
	color    string
	seed     int64
}

type mclwmReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Prizes    int        `json:"prizes"`
	Lit       bool       `json:"lit"`
	ClawDrop  float64    `json:"clawDrop"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mclwmResult struct {
	clikit.Result
	mclwmReport
}

func mclwmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		prizes   int
		lit      bool
		clawDrop float64
		color    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mclwmDefaultPreset, "claw machine `style`: arcade, ufo, pastel, retro, mini, or cyber")
	fs.Float64Var(&scale, "scale", mclwmDefaultScale, "uniform scale `multiplier` (> 0)")
	fs.IntVar(&prizes, "prizes", mclwmDefaultPrizes, "number of plush toys and prize capsules piled inside (4..18)")
	fs.BoolVar(&lit, "lit", mclwmDefaultLit, "include backlit marquee and interior LED corner strips")
	fs.Float64Var(&clawDrop, "claw-drop", mclwmDefaultClawDrop, "claw cable drop `extension` (0.0..1.0)")
	fs.StringVar(&color, "color", "", "cabinet color `theme`: red, pink, blue, yellow, or cyber (empty = style default)")
	fs.Int64Var(&seed, "seed", mclwmDefaultSeed, "deterministic PRNG `seed` for prize layout and claw position")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh clawmachine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh clawmachine needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "arcade", "ufo", "pastel", "retro", "mini", "cyber":
		default:
			return clikit.Usagef("-style must be arcade, ufo, pastel, retro, mini, or cyber, got %q", preset)
		}

		if !mclwmIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if prizes < mclwmMinPrizes || prizes > mclwmMaxPrizes {
			return clikit.Usagef("-prizes must be in [%d, %d], got %d", mclwmMinPrizes, mclwmMaxPrizes, prizes)
		}
		if !mclwmIsFinite(clawDrop) || clawDrop < 0 || clawDrop > 1 {
			return clikit.Usagef("-claw-drop must be finite and in [0, 1], got %v", clawDrop)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "red", "pink", "blue", "yellow", "cyber":
			default:
				return clikit.Usagef("-color must be red, pink, blue, yellow, or cyber, got %q", color)
			}
		}

		opts := mclwmOptions{
			preset:   preset,
			scale:    scale,
			prizes:   prizes,
			lit:      lit,
			clawDrop: clawDrop,
			color:    color,
			seed:     seed,
		}

		rep, err := mclwmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mclwmResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshclawmachine"},
			mclwmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, prizes=%d, lit=%t, claw-drop=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Prizes, rep.Lit, rep.ClawDrop, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mclwmPresetSpec struct {
	width        float64
	depth        float64
	footH        float64
	baseH        float64
	glassH       float64
	headerH      float64
	deckDepth    float64
	pillarW      float64
	defaultColor string
	twinBay      bool
	prongs       int
	woodgrain    bool
	scalloped    bool
	retroBulbs   bool
	cyberBevel   bool
	miniScale    bool
}

func mclwmSpecForPreset(preset string) (mclwmPresetSpec, bool) {
	switch preset {
	case "arcade":
		return mclwmPresetSpec{
			width:        0.86,
			depth:        0.84,
			footH:        0.04,
			baseH:        0.82,
			glassH:       0.84,
			headerH:      0.26,
			deckDepth:    0.16,
			pillarW:      0.065,
			defaultColor: "red",
			prongs:       3,
		}, true
	case "ufo":
		return mclwmPresetSpec{
			width:        1.56,
			depth:        0.90,
			footH:        0.04,
			baseH:        0.80,
			glassH:       0.86,
			headerH:      0.24,
			deckDepth:    0.18,
			pillarW:      0.068,
			defaultColor: "pink",
			twinBay:      true,
			prongs:       2,
		}, true
	case "pastel":
		return mclwmPresetSpec{
			width:        0.88,
			depth:        0.84,
			footH:        0.04,
			baseH:        0.80,
			glassH:       0.82,
			headerH:      0.26,
			deckDepth:    0.16,
			pillarW:      0.064,
			defaultColor: "pink",
			prongs:       3,
			scalloped:    true,
		}, true
	case "retro":
		return mclwmPresetSpec{
			width:        0.88,
			depth:        0.84,
			footH:        0.045,
			baseH:        0.84,
			glassH:       0.82,
			headerH:      0.28,
			deckDepth:    0.15,
			pillarW:      0.066,
			defaultColor: "yellow",
			prongs:       3,
			woodgrain:    true,
			retroBulbs:   true,
		}, true
	case "mini":
		return mclwmPresetSpec{
			width:        0.38,
			depth:        0.34,
			footH:        0.015,
			baseH:        0.20,
			glassH:       0.26,
			headerH:      0.085,
			deckDepth:    0.065,
			pillarW:      0.026,
			defaultColor: "red",
			prongs:       3,
			miniScale:    true,
		}, true
	case "cyber":
		return mclwmPresetSpec{
			width:        0.94,
			depth:        0.88,
			footH:        0.05,
			baseH:        0.84,
			glassH:       0.86,
			headerH:      0.27,
			deckDepth:    0.17,
			pillarW:      0.074,
			defaultColor: "cyber",
			prongs:       3,
			cyberBevel:   true,
		}, true
	default:
		return mclwmPresetSpec{}, false
	}
}

type mclwmPalette struct {
	cabinet  [3]float64
	trim     [3]float64
	controls [3]float64
	prizeA   [3]float64
	prizeB   [3]float64
	marquee  [3]float64
}

func mclwmPaletteFor(preset, colorTheme string) mclwmPalette {
	var p mclwmPalette
	switch colorTheme {
	case "pink":
		p = mclwmPalette{
			cabinet:  mclwmHexLinear(0xf2, 0x8d, 0xb2),
			trim:     mclwmHexLinear(0x98, 0xe8, 0xd4),
			controls: mclwmHexLinear(0xff, 0x4d, 0x8d),
			prizeA:   mclwmHexLinear(0xff, 0xb3, 0xd1),
			prizeB:   mclwmHexLinear(0x88, 0xdc, 0xf2),
			marquee:  mclwmHexLinear(0xff, 0x6b, 0xbd),
		}
	case "blue":
		p = mclwmPalette{
			cabinet:  mclwmHexLinear(0x1f, 0x62, 0xc8),
			trim:     mclwmHexLinear(0xf5, 0xc8, 0x38),
			controls: mclwmHexLinear(0xee, 0x32, 0x32),
			prizeA:   mclwmHexLinear(0xff, 0x66, 0x85),
			prizeB:   mclwmHexLinear(0x52, 0xd1, 0x7a),
			marquee:  mclwmHexLinear(0x4a, 0xd4, 0xff),
		}
	case "yellow":
		p = mclwmPalette{
			cabinet:  mclwmHexLinear(0xe8, 0xb8, 0x24),
			trim:     mclwmHexLinear(0xd4, 0x2a, 0x2a),
			controls: mclwmHexLinear(0x28, 0x74, 0xe0),
			prizeA:   mclwmHexLinear(0xff, 0x78, 0x4c),
			prizeB:   mclwmHexLinear(0x66, 0x9c, 0xf2),
			marquee:  mclwmHexLinear(0xff, 0xe2, 0x70),
		}
	case "cyber":
		p = mclwmPalette{
			cabinet:  mclwmHexLinear(0x14, 0x18, 0x24),
			trim:     mclwmHexLinear(0x2b, 0x33, 0x48),
			controls: mclwmHexLinear(0xff, 0x22, 0x99),
			prizeA:   mclwmHexLinear(0x00, 0xe5, 0xff),
			prizeB:   mclwmHexLinear(0xd8, 0x30, 0xff),
			marquee:  mclwmHexLinear(0x00, 0xf0, 0xff),
		}
	default: // "red"
		p = mclwmPalette{
			cabinet:  mclwmHexLinear(0xd6, 0x24, 0x28),
			trim:     mclwmHexLinear(0xf6, 0xc4, 0x28),
			controls: mclwmHexLinear(0x24, 0x72, 0xe8),
			prizeA:   mclwmHexLinear(0xff, 0x86, 0xa8),
			prizeB:   mclwmHexLinear(0x4c, 0xc4, 0xf0),
			marquee:  mclwmHexLinear(0xff, 0xd8, 0x4d),
		}
	}

	// Preset-specific accents when using the preset's native palette.
	if preset == "retro" && colorTheme == "yellow" {
		p.cabinet = mclwmHexLinear(0x68, 0x39, 0x1e) // 1980s woodgrain walnut
		p.trim = mclwmHexLinear(0xe2, 0xb4, 0x32)    // carnival brass-yellow trim
		p.marquee = mclwmHexLinear(0xff, 0xdc, 0x66) // warm carnival bulbs
	}
	if preset == "ufo" && colorTheme == "pink" {
		p.cabinet = mclwmHexLinear(0xea, 0xec, 0xf4) // Akihabara white-pearl body
		p.trim = mclwmHexLinear(0xff, 0x48, 0x9e)    // vivid pink UFO trim
		p.marquee = mclwmHexLinear(0x30, 0xe8, 0xff) // bright cyan/pink LED glow
	}
	return p
}

type mclwmParts struct {
	cabinet  *mclwmSubmesh
	trim     *mclwmSubmesh
	dark     *mclwmSubmesh
	glass    *mclwmSubmesh
	chrome   *mclwmSubmesh
	controls *mclwmSubmesh
	prizeA   *mclwmSubmesh
	prizeB   *mclwmSubmesh
	marquee  *mclwmSubmesh
}

func mclwmBuild(opts mclwmOptions) (*scenemodel.Built, mclwmReport, error) {
	spec, ok := mclwmSpecForPreset(opts.preset)
	if !ok {
		return nil, mclwmReport{}, fmt.Errorf("gen mesh clawmachine: unsupported style %q", opts.preset)
	}

	colorTheme := opts.color
	if colorTheme == "" {
		colorTheme = spec.defaultColor
	}

	pal := mclwmPaletteFor(opts.preset, colorTheme)
	rng := mclwmNewRNG(opts.seed)

	mp := &mclwmParts{
		cabinet:  &mclwmSubmesh{},
		trim:     &mclwmSubmesh{},
		dark:     &mclwmSubmesh{},
		glass:    &mclwmSubmesh{},
		chrome:   &mclwmSubmesh{},
		controls: &mclwmSubmesh{},
		prizeA:   &mclwmSubmesh{},
		prizeB:   &mclwmSubmesh{},
		marquee:  &mclwmSubmesh{},
	}

	mclwmBuildCabinet(mp, spec, opts, rng)

	allSubmeshes := []*mclwmSubmesh{
		mp.cabinet, mp.trim, mp.dark, mp.glass,
		mp.chrome, mp.controls, mp.prizeA, mp.prizeB, mp.marquee,
	}

	// Ground strictly at Y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) {
		s := opts.scale
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].X = float32(float64(sm.positions[i].X) * s)
				sm.positions[i].Y = float32((float64(sm.positions[i].Y) - minY) * s)
				sm.positions[i].Z = float32(float64(sm.positions[i].Z) * s)
			}
		}
	}

	// Configure PBR materials.
	cabRough, cabMetal, cabCoat := float32(0.24), float32(0.08), float32(0.75)
	if spec.woodgrain {
		cabRough, cabMetal, cabCoat = 0.36, 0.04, 0.45
	} else if spec.cyberBevel {
		cabRough, cabMetal, cabCoat = 0.32, 0.55, 0.35
	}

	marqueeEmissive := math3d.Vec3{}
	marqueeRough := float32(0.32)
	if opts.lit {
		strength := float32(2.4)
		if spec.cyberBevel || spec.twinBay {
			strength = 3.0
		}
		marqueeEmissive = math3d.Vec3{
			X: float32(pal.marquee[0]) * strength,
			Y: float32(pal.marquee[1]) * strength,
			Z: float32(pal.marquee[2]) * strength,
		}
		marqueeRough = 0.14
	}

	cabinetMat := scenemodel.Material{
		Name:               "claw_cabinet",
		BaseColor:          mclwmVec4(pal.cabinet, 1.0),
		Roughness:          cabRough,
		Metallic:           cabMetal,
		Clearcoat:          cabCoat,
		ClearcoatRoughness: 0.10,
	}
	trimMat := scenemodel.Material{
		Name:               "claw_trim",
		BaseColor:          mclwmVec4(pal.trim, 1.0),
		Roughness:          0.26,
		Metallic:           0.18,
		Clearcoat:          0.55,
		ClearcoatRoughness: 0.12,
	}
	darkMat := scenemodel.Material{
		Name:      "claw_dark",
		BaseColor: math3d.Vec4{X: 0.035, Y: 0.038, Z: 0.045, W: 1.0},
		Roughness: 0.62,
		Metallic:  0.14,
	}
	glassMat := scenemodel.Material{
		Name:               "claw_glass",
		BaseColor:          math3d.Vec4{X: 0.80, Y: 0.90, Z: 0.96, W: 0.26},
		Roughness:          0.05,
		Metallic:           0.04,
		Clearcoat:          0.95,
		ClearcoatRoughness: 0.04,
		AlphaMode:          render3d.AlphaBlend,
	}
	chromeMat := scenemodel.Material{
		Name:      "claw_chrome",
		BaseColor: math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.91, W: 1.0},
		Roughness: 0.11,
		Metallic:  0.95,
	}
	controlsMat := scenemodel.Material{
		Name:               "claw_controls",
		BaseColor:          mclwmVec4(pal.controls, 1.0),
		Roughness:          0.18,
		Metallic:           0.05,
		Clearcoat:          0.80,
		ClearcoatRoughness: 0.08,
	}
	prizeAMat := scenemodel.Material{
		Name:      "claw_prize_a",
		BaseColor: mclwmVec4(pal.prizeA, 1.0),
		Roughness: 0.78,
		Metallic:  0.02,
	}
	prizeBMat := scenemodel.Material{
		Name:      "claw_prize_b",
		BaseColor: mclwmVec4(pal.prizeB, 1.0),
		Roughness: 0.42,
		Metallic:  0.08,
	}
	if spec.cyberBevel {
		prizeAMat.Emissive = math3d.Vec3{
			X: float32(pal.prizeA[0]) * 1.4,
			Y: float32(pal.prizeA[1]) * 1.4,
			Z: float32(pal.prizeA[2]) * 1.4,
		}
		prizeBMat.Emissive = math3d.Vec3{
			X: float32(pal.prizeB[0]) * 1.4,
			Y: float32(pal.prizeB[1]) * 1.4,
			Z: float32(pal.prizeB[2]) * 1.4,
		}
	}
	marqueeMat := scenemodel.Material{
		Name:               "claw_marquee",
		BaseColor:          mclwmVec4(pal.marquee, 1.0),
		Roughness:          marqueeRough,
		Metallic:           0.0,
		Clearcoat:          0.50,
		ClearcoatRoughness: 0.08,
		Emissive:           marqueeEmissive,
	}

	entries := []struct {
		sm  *mclwmSubmesh
		mat scenemodel.Material
	}{
		{mp.cabinet, cabinetMat},
		{mp.trim, trimMat},
		{mp.dark, darkMat},
		{mp.glass, glassMat},
		{mp.chrome, chromeMat},
		{mp.controls, controlsMat},
		{mp.prizeA, prizeAMat},
		{mp.prizeB, prizeBMat},
		{mp.marquee, marqueeMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   authorwinding.FaceOutward(e.sm.positions, e.sm.normals, e.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	nodeName := "clawmachine_" + opts.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mclwmReport{}, fmt.Errorf("gen mesh clawmachine: build scene graph: %w", err)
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

	rep := mclwmReport{
		Preset:    opts.preset,
		Scale:     opts.scale,
		Prizes:    opts.prizes,
		Lit:       opts.lit,
		ClawDrop:  opts.clawDrop,
		Color:     colorTheme,
		Seed:      opts.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mclwmCleanVec3(bMin),
		BoundsMax: mclwmCleanVec3(bMax),
	}
	return built, rep, nil
}

func mclwmWriteGLB(outPath string, opts mclwmOptions) (mclwmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mclwmReport{}, errors.New("gen mesh clawmachine: output path is required")
	}

	built, rep, err := mclwmBuild(opts)
	if err != nil {
		return mclwmReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mclwmReport{}, fmt.Errorf("gen mesh clawmachine: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mclwmReport{}, fmt.Errorf("gen mesh clawmachine: mkdir: %w", err)
	}
	if err := mclwmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mclwmReport{}, fmt.Errorf("gen mesh clawmachine: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Cabinet Assembly
// -----------------------------------------------------------------------------

func mclwmBuildCabinet(mp *mclwmParts, spec mclwmPresetSpec, opts mclwmOptions, rng *mclwmRNG) {
	W := spec.width
	D := spec.depth
	footH := spec.footH
	baseTopY := footH + spec.baseH
	glassTopY := baseTopY + spec.glassH
	headerTopY := glassTopY + spec.headerH
	pw := spec.pillarW

	// 1. Leveling feet / rubber pads at Y = [0, footH].
	footR := pw * 0.58
	fx := W*0.5 - pw*0.9
	fz := D*0.5 - pw*0.9
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mclwmAddCylinder(mp.dark, sx*fx, footH*0.5, sz*fz, footR, footR*0.85, footH, 10)
		}
	}
	if spec.twinBay {
		mclwmAddCylinder(mp.dark, 0, footH*0.5, fz, footR, footR*0.85, footH, 10)
		mclwmAddCylinder(mp.dark, 0, footH*0.5, -fz, footR, footR*0.85, footH, 10)
	}

	// 2. Lower cabinet body + plinth kickplate + trim molding.
	kickH := spec.baseH * 0.10
	mclwmAddBox(mp.dark, 0, footH+kickH*0.5, 0, W*0.94, kickH, D*0.94)
	bodyH := spec.baseH - kickH
	bodyCY := footH + kickH + bodyH*0.5
	mclwmAddBox(mp.cabinet, 0, bodyCY, 0, W, bodyH-2*mclwmCapped, D)

	// Side and front decorative accent bands on lower cabinet.
	bandH := spec.baseH * 0.06
	mclwmAddBox(mp.trim, 0, baseTopY-bandH*0.5, 0, W+0.012, bandH, D+0.012)
	mclwmAddBox(mp.trim, 0, footH+kickH+bandH*0.5, 0, W+0.008, bandH, D+0.008)

	// Cyber armored side vents and angled bumper skirts.
	if spec.cyberBevel {
		for _, sx := range []float64{-1, 1} {
			mclwmAddBox(mp.trim, sx*(W*0.5+0.012), bodyCY, 0, 0.024, bodyH*0.72, D*0.62)
			for i := 0; i < 3; i++ {
				vy := footH + kickH + bodyH*(0.28+float64(i)*0.18)
				mclwmAddBox(mp.dark, sx*(W*0.5+0.026), vy, 0, 0.012, bodyH*0.06, D*0.44)
			}
			if opts.lit {
				mclwmAddBox(mp.marquee, sx*(W*0.5+0.018), bodyCY, D*0.36, 0.012, bodyH*0.76, 0.016)
			}
		}
	}

	// 3. Control panel deck, joysticks, buttons, coin door, and prize chute.
	if spec.twinBay {
		mclwmBuildBayFront(mp, spec, -W*0.25, W*0.46, footH+kickH, baseTopY, D*0.5)
		mclwmBuildBayFront(mp, spec, W*0.25, W*0.46, footH+kickH, baseTopY, D*0.5)
	} else {
		mclwmBuildBayFront(mp, spec, 0, W, footH+kickH, baseTopY, D*0.5)
	}

	// 4. Showcase corner pillars, glass panels, back wall, and interior prize floor.
	// Interior floor deck.
	floorThick := math.Max(0.016, spec.baseH*0.04)
	mclwmAddBox(mp.trim, 0, baseTopY+floorThick*0.5, 0, W-pw*1.4, floorThick, D-pw*1.4)

	// Four corner vertical pillars.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (W*0.5 - pw*0.5)
			pz := sz * (D*0.5 - pw*0.5)
			mclwmAddBox(mp.cabinet, px, baseTopY+spec.glassH*0.5, pz, pw, spec.glassH, pw)
			// Outer metallic or trim corner edge strip.
			if spec.woodgrain {
				mclwmAddBox(mp.chrome, px+sx*pw*0.38, baseTopY+spec.glassH*0.5, pz+sz*pw*0.38, pw*0.28, spec.glassH, pw*0.28)
			} else if spec.cyberBevel {
				mclwmAddRotBox(mp.trim, px+sx*pw*0.28, baseTopY+spec.glassH*0.5, pz+sz*pw*0.28, pw*0.52, spec.glassH, pw*0.52, 0, math.Pi*0.25, 0)
			}
			// Interior vertical LED corner strips.
			if opts.lit {
				ledW := pw * 0.24
				ix := px - sx*(pw*0.52)
				iz := pz - sz*(pw*0.52)
				mclwmAddBox(mp.marquee, ix, baseTopY+spec.glassH*0.5, iz, ledW, spec.glassH*0.94, ledW)
			}
		}
	}

	// Twin-bay central divider pillar & glass partition.
	if spec.twinBay {
		mclwmAddBox(mp.chrome, 0, baseTopY+spec.glassH*0.5, D*0.5-pw*0.45, pw*0.55, spec.glassH, pw*0.55)
		mclwmAddBox(mp.glass, 0, baseTopY+spec.glassH*0.5, 0, 0.010, spec.glassH*0.96, D-pw*1.6)
		if opts.lit {
			mclwmAddBox(mp.marquee, 0, baseTopY+spec.glassH*0.5, D*0.5-pw*0.75, pw*0.22, spec.glassH*0.94, pw*0.22)
		}
	}

	// Back wall panel (solid cabinet backing + dark/reflective interior liner).
	backThick := pw * 0.55
	mclwmAddBox(mp.cabinet, 0, baseTopY+spec.glassH*0.5, -D*0.5+backThick*0.5, W-pw*1.2, spec.glassH, backThick)
	mclwmAddBox(mp.dark, 0, baseTopY+spec.glassH*0.5, -D*0.5+backThick+0.006, W-pw*2.0, spec.glassH*0.94, 0.012)

	// Three clear showcase glass panels (front, left, right).
	glassThick := math.Max(0.006, pw*0.14)
	frontGlassW := W - pw*2.0
	sideGlassD := D - pw*2.0
	mclwmAddBox(mp.glass, 0, baseTopY+spec.glassH*0.5, D*0.5-pw*0.45, frontGlassW, spec.glassH*0.96, glassThick)
	mclwmAddBox(mp.glass, -W*0.5+pw*0.45, baseTopY+spec.glassH*0.5, 0, glassThick, spec.glassH*0.96, sideGlassD)
	mclwmAddBox(mp.glass, W*0.5-pw*0.45, baseTopY+spec.glassH*0.5, 0, glassThick, spec.glassH*0.96, sideGlassD)

	// 5. Header marquee crown.
	mclwmBuildHeader(mp, spec, opts, glassTopY, headerTopY)

	// 6. Interior prize drop chute enclosure, X-Y gantry, claw, and prizes.
	floorY := baseTopY + floorThick
	if spec.twinBay {
		bayW := (W - pw*2.5) * 0.5
		leftCenterX := -W*0.25 + pw*0.1
		rightCenterX := W*0.25 - pw*0.1
		leftPrizes := opts.prizes / 2
		rightPrizes := opts.prizes - leftPrizes

		mclwmBuildShowcaseBay(mp, spec, opts, rng, leftCenterX, bayW, D-pw*2.2, floorY, glassTopY, leftPrizes)
		mclwmBuildShowcaseBay(mp, spec, opts, rng, rightCenterX, bayW, D-pw*2.2, floorY, glassTopY, rightPrizes)
	} else {
		innerW := W - pw*2.0
		innerD := D - pw*2.2
		mclwmBuildShowcaseBay(mp, spec, opts, rng, 0, innerW, innerD, floorY, glassTopY, opts.prizes)
	}
}

func mclwmBuildBayFront(mp *mclwmParts, spec mclwmPresetSpec, cx, bayW, bodyBotY, baseTopY, frontZ float64) {
	bodyH := baseTopY - bodyBotY
	deckD := spec.deckDepth
	deckH := math.Max(0.035, bodyH*0.14)
	deckY := baseTopY - deckH*0.55

	// Protruding control deck shelf.
	mclwmAddBox(mp.cabinet, cx, deckY, frontZ+deckD*0.5, bayW*0.92, deckH, deckD)
	// Angled top control plate.
	mclwmAddRotBox(mp.trim, cx, deckY+deckH*0.46, frontZ+deckD*0.52, bayW*0.86, deckH*0.18, deckD*0.88, 0.14, 0, 0)
	// Front bumper trim on deck.
	mclwmAddBox(mp.chrome, cx, deckY, frontZ+deckD+0.005, bayW*0.90, deckH*0.35, 0.010)

	controlTopY := deckY + deckH*0.56
	ctrlZ := frontZ + deckD*0.54

	if spec.twinBay {
		// Japanese UFO Catcher button-only control layout (2 move buttons + drop/stop accent).
		btnR := math.Max(0.014, bayW*0.036)
		btnH := btnR * 0.65
		for i, bx := range []float64{-bayW * 0.14, 0, bayW * 0.14} {
			mclwmAddCylinder(mp.chrome, cx+bx, controlTopY+btnH*0.2, ctrlZ, btnR*1.25, btnR*1.15, btnH*0.45, 12)
			mat := mp.controls
			if i == 1 {
				mat = mp.trim
			}
			mclwmAddCylinder(mat, cx+bx, controlTopY+btnH*0.65, ctrlZ, btnR, btnR*0.92, btnH*0.75, 12)
		}
	} else {
		// Classic joystick (left) + arcade drop buttons (right).
		joyX := cx - bayW*0.16
		shaftR := math.Max(0.004, bayW*0.009)
		shaftH := math.Max(0.024, deckH*0.55)
		ballR := shaftR * 2.5

		// Dust washer + chrome shaft + glossy ball-top.
		mclwmAddCylinder(mp.dark, joyX, controlTopY+0.004, ctrlZ, ballR*1.1, ballR*1.1, 0.008, 12)
		mclwmAddCylinder(mp.chrome, joyX, controlTopY+shaftH*0.5, ctrlZ, shaftR, shaftR, shaftH, 10)
		mclwmAddSphere(mp.controls, joyX, controlTopY+shaftH+ballR*0.75, ctrlZ, ballR, ballR, ballR, 8, 12)

		// Drop button(s).
		btnR := math.Max(0.011, bayW*0.032)
		btnH := btnR * 0.6
		btnX := cx + bayW*0.14
		mclwmAddCylinder(mp.chrome, btnX, controlTopY+btnH*0.2, ctrlZ, btnR*1.22, btnR*1.15, btnH*0.45, 12)
		mclwmAddCylinder(mp.controls, btnX, controlTopY+btnH*0.65, ctrlZ, btnR, btnR*0.92, btnH*0.7, 12)
		if !spec.miniScale {
			btn2X := cx + bayW*0.27
			mclwmAddCylinder(mp.chrome, btn2X, controlTopY+btnH*0.2, ctrlZ+deckD*0.06, btnR*1.05, btnR*0.98, btnH*0.45, 12)
			mclwmAddCylinder(mp.trim, btn2X, controlTopY+btnH*0.65, ctrlZ+deckD*0.06, btnR*0.86, btnR*0.80, btnH*0.7, 12)
		}
	}

	// Lower front: Prize drop chute door (left side) + Coin acceptor door (right side).
	chuteW := bayW * 0.34
	chuteH := bodyH * 0.42
	chuteX := cx - bayW*0.22
	chuteY := bodyBotY + bodyH*0.36
	// Outer chute bezel + recessed dark interior + hinged push flap.
	mclwmAddBox(mp.trim, chuteX, chuteY, frontZ+0.012, chuteW+0.028, chuteH+0.028, 0.024)
	mclwmAddBox(mp.dark, chuteX, chuteY, frontZ+0.018, chuteW, chuteH, 0.020)
	// Angled acrylic/chrome push flap inside chute opening.
	mclwmAddRotBox(mp.controls, chuteX, chuteY+chuteH*0.08, frontZ+0.024, chuteW*0.86, chuteH*0.72, 0.010, -0.14, 0, 0)
	mclwmAddBox(mp.chrome, chuteX, chuteY-chuteH*0.24, frontZ+0.032, chuteW*0.58, math.Max(0.008, chuteH*0.06), 0.012)

	// Coin acceptor door (right side).
	coinW := bayW * 0.24
	coinH := bodyH * 0.34
	coinX := cx + bayW*0.24
	coinY := bodyBotY + bodyH*0.44
	mclwmAddBox(mp.dark, coinX, coinY, frontZ+0.012, coinW, coinH, 0.024)
	mclwmAddBox(mp.chrome, coinX, coinY, frontZ+0.022, coinW*0.90, coinH*0.90, 0.008)
	mclwmAddBox(mp.dark, coinX, coinY, frontZ+0.026, coinW*0.78, coinH*0.78, 0.006)
	// Coin insertion slot & glowing coin return button.
	slotH := coinH * 0.18
	mclwmAddBox(mp.controls, coinX-coinW*0.14, coinY+coinH*0.16, frontZ+0.032, coinW*0.22, slotH, 0.012)
	mclwmAddBox(mp.chrome, coinX+coinW*0.16, coinY+coinH*0.16, frontZ+0.032, coinW*0.18, slotH, 0.012)
	mclwmAddBox(mp.dark, coinX, coinY-coinH*0.20, frontZ+0.030, coinW*0.34, coinH*0.18, 0.012)
}

// mclwmCapped is how far, in metres, the cabinet's boxes stop short of the top and bottom of the trim bands that cap them, so that the two do not z-fight.
const mclwmCapped = 0.003

func mclwmBuildHeader(mp *mclwmParts, spec mclwmPresetSpec, opts mclwmOptions, glassTopY, headerTopY float64) {
	W := spec.width
	D := spec.depth
	H := headerTopY - glassTopY
	cy := glassTopY + H*0.5

	// Main header housing box.
	mclwmAddBox(mp.cabinet, 0, cy, 0, W+0.016, H-2*mclwmCapped, D+0.016)
	// Top cap molding.
	capH := H * 0.12
	mclwmAddBox(mp.trim, 0, headerTopY-capH*0.5, 0, W+0.032, capH, D+0.032)
	// Bottom header soffit trim.
	mclwmAddBox(mp.trim, 0, glassTopY+capH*0.45, 0, W+0.026, capH*0.9, D+0.026)

	// Front backlit marquee panel (recessed slightly inside trim frame).
	marqW := W * 0.86
	marqH := H * 0.64
	marqZ := D*0.5 + 0.012
	mclwmAddBox(mp.trim, 0, cy, marqZ-0.004, marqW+0.028, marqH+0.024, 0.018)
	mclwmAddBox(mp.marquee, 0, cy, marqZ+0.005, marqW, marqH, 0.014)

	// Side marquee glow accents on arcade, ufo, and cyber.
	if !spec.miniScale {
		for _, sx := range []float64{-1, 1} {
			mclwmAddBox(mp.marquee, sx*(W*0.5+0.010), cy, 0, 0.012, marqH*0.72, D*0.62)
		}
	}

	// Preset-specific header crown flourishes.
	switch {
	case spec.scalloped:
		// Pastel kawaii scalloped trim bumps + cute top circular medallion crest.
		scallops := 7
		r := (W * 0.86) / float64(scallops*2)
		for i := 0; i < scallops; i++ {
			sx := -W*0.43 + r + float64(i)*r*2
			mclwmAddSphere(mp.trim, sx, glassTopY+capH*0.2, D*0.5+0.018, r*0.95, r*0.85, r*0.55, 6, 10)
		}
		crestR := H * 0.36
		mclwmAddCylinder(mp.trim, 0, headerTopY+crestR*0.45, D*0.5-0.02, crestR, crestR, 0.028, 16)
		mclwmAddSphere(mp.marquee, 0, headerTopY+crestR*0.45, D*0.5+0.004, crestR*0.72, crestR*0.72, 0.016, 8, 14)

	case spec.retroBulbs:
		// 1980s carnival chase bulbs across the front header crown.
		bulbs := 9
		bulbR := math.Max(0.012, H*0.085)
		for i := 0; i < bulbs; i++ {
			t := float64(i) / float64(bulbs-1)
			bx := -W*0.42 + t*(W*0.84)
			mclwmAddSphere(mp.marquee, bx, headerTopY-capH*0.5, D*0.5+0.022, bulbR, bulbR, bulbR, 6, 10)
			mclwmAddSphere(mp.marquee, bx, glassTopY+capH*0.45, D*0.5+0.020, bulbR*0.85, bulbR*0.85, bulbR*0.85, 6, 10)
		}

	case spec.twinBay:
		// Twin-arch Akihabara UFO Catcher top sign fins.
		for _, sx := range []float64{-1, 1} {
			mclwmAddBox(mp.trim, sx*W*0.26, headerTopY+H*0.18, D*0.5-0.02, W*0.36, H*0.36, 0.026)
			mclwmAddBox(mp.marquee, sx*W*0.26, headerTopY+H*0.18, D*0.5-0.002, W*0.30, H*0.24, 0.012)
		}

	case spec.cyberBevel:
		// Cantilevered angular cyber visor + dual top antenna fins.
		mclwmAddRotBox(mp.trim, 0, headerTopY+H*0.04, D*0.5+0.035, W*0.92, H*0.16, 0.12, 0.24, 0, 0)
		if opts.lit {
			mclwmAddBox(mp.marquee, 0, headerTopY+H*0.02, D*0.5+0.095, W*0.84, 0.016, 0.014)
		}
		for _, sx := range []float64{-1, 1} {
			mclwmAddBox(mp.chrome, sx*W*0.42, headerTopY+H*0.22, -D*0.22, 0.022, H*0.44, 0.08)
		}

	case spec.miniScale:
		// Rounded cute dome cap on top of mini tabletop claw machine.
		mclwmAddSphere(mp.trim, 0, headerTopY, 0, W*0.44, H*0.34, D*0.42, 8, 16)
	}
}

func mclwmBuildShowcaseBay(mp *mclwmParts, spec mclwmPresetSpec, opts mclwmOptions, rng *mclwmRNG, bayCX, innerW, innerD, floorY, glassTopY float64, prizeCount int) {
	// 1. Interior corner prize drop chute acrylic partition box (front-left corner of bay).
	chuteW := innerW * 0.28
	chuteD := innerD * 0.28
	chuteH := (glassTopY - floorY) * 0.22
	chuteMinX := bayCX - innerW*0.5
	chuteMaxX := chuteMinX + chuteW
	chuteMaxZ := innerD * 0.5
	chuteMinZ := chuteMaxZ - chuteD
	wallT := math.Max(0.006, innerW*0.014)

	// Dark square hole floor inside the chute.
	mclwmAddBox(mp.dark, (chuteMinX+chuteMaxX)*0.5, floorY+0.004, (chuteMinZ+chuteMaxZ)*0.5, chuteW*0.92, 0.008, chuteD*0.92)
	// Acrylic walls keeping prizes out of the drop chute.
	mclwmAddBox(mp.glass, chuteMaxX, floorY+chuteH*0.5, (chuteMinZ+chuteMaxZ)*0.5, wallT, chuteH, chuteD)
	mclwmAddBox(mp.glass, (chuteMinX+chuteMaxX)*0.5, floorY+chuteH*0.5, chuteMinZ, chuteW, chuteH, wallT)
	// Chrome top rim on chute partition.
	mclwmAddBox(mp.chrome, chuteMaxX, floorY+chuteH, (chuteMinZ+chuteMaxZ)*0.5, wallT*1.6, wallT*1.4, chuteD)
	mclwmAddBox(mp.chrome, (chuteMinX+chuteMaxX)*0.5, floorY+chuteH, chuteMinZ, chuteW, wallT*1.4, wallT*1.6)

	// 2. Overhead X-Y gantry rails, carriage trolley, cable, and claw assembly.
	railY := glassTopY - (glassTopY-floorY)*0.08
	railR := math.Max(0.005, innerW*0.014)

	// Fixed Z-axis side rails along left and right of bay.
	for _, sx := range []float64{-1, 1} {
		rx := bayCX + sx*(innerW*0.46)
		mclwmAddCylinderBetween(mp.chrome, rx, railY, -innerD*0.46, rx, railY, innerD*0.46, railR, railR, 8)
	}

	// Deterministic carriage (X, Z) position away from walls.
	trolleyX := bayCX + rng.rangeFloat(-innerW*0.24, innerW*0.26)
	trolleyZ := rng.rangeFloat(-innerD*0.24, innerD*0.20)

	// Sliding X-axis cross-bridge (twin parallel bars).
	mclwmAddCylinderBetween(mp.chrome, bayCX-innerW*0.46, railY-railR*1.4, trolleyZ-railR*1.5, bayCX+innerW*0.46, railY-railR*1.4, trolleyZ-railR*1.5, railR*0.85, railR*0.85, 8)
	mclwmAddCylinderBetween(mp.chrome, bayCX-innerW*0.46, railY-railR*1.4, trolleyZ+railR*1.5, bayCX+innerW*0.46, railY-railR*1.4, trolleyZ+railR*1.5, railR*0.85, railR*0.85, 8)

	// Motorized carriage trolley box.
	carW := math.Max(0.036, innerW*0.14)
	carH := math.Max(0.024, (glassTopY-floorY)*0.075)
	mclwmAddBox(mp.dark, trolleyX, railY-railR*1.2, trolleyZ, carW, carH, carW*0.85)
	mclwmAddBox(mp.chrome, trolleyX, railY-railR*1.2, trolleyZ, carW*1.08, carH*0.35, carW*0.92)

	// Claw drop cable & claw head.
	usableDrop := (railY - floorY) * 0.62
	dropDist := (glassTopY-floorY)*0.08 + opts.clawDrop*usableDrop
	cableTopY := railY - carH*0.5
	clawHubY := cableTopY - dropDist
	cableR := math.Max(0.0022, innerW*0.0055)
	mclwmAddCylinderBetween(mp.chrome, trolleyX, cableTopY, trolleyZ, trolleyX, clawHubY, trolleyZ, cableR, cableR, 8)

	mclwmBuildClaw(mp, spec, opts, trolleyX, clawHubY, trolleyZ, innerW)

	// 3. Pile of prizes (plush bears, capsule balls, boxed figurines, or cyber pods) on showcase floor.
	mclwmBuildPrizes(mp, spec, rng, bayCX, innerW, innerD, floorY, chuteMaxX, chuteMinZ, prizeCount)
}

func mclwmBuildClaw(mp *mclwmParts, spec mclwmPresetSpec, opts mclwmOptions, cx, hubY, cz, innerW float64) {
	hubR := math.Max(0.015, innerW*0.055)
	hubH := hubR * 1.4
	prongLen := hubR * 2.4
	prongR := math.Max(0.0025, hubR*0.16)

	if spec.twinBay {
		// Japanese UFO Catcher saucer hub + 2 wide pincer arms.
		mclwmAddCylinder(mp.trim, cx, hubY, cz, hubR*1.45, hubR*1.15, hubH*0.85, 14)
		mclwmAddCylinder(mp.chrome, cx, hubY-hubH*0.55, cz, hubR*0.55, hubR*0.45, hubH*0.4, 12)
		spread := 0.72 + (1.0-opts.clawDrop)*0.22
		for _, sx := range []float64{-1, 1} {
			elbowX := cx + sx*prongLen*0.82*spread
			elbowY := hubY - hubH*0.5 - prongLen*0.55
			tipX := cx + sx*prongLen*0.32*spread
			tipY := elbowY - prongLen*0.62
			mclwmAddCylinderBetween(mp.chrome, cx+sx*hubR*0.5, hubY-hubH*0.45, cz, elbowX, elbowY, cz, prongR, prongR*0.9, 8)
			mclwmAddCylinderBetween(mp.chrome, elbowX, elbowY, cz, tipX, tipY, cz, prongR*0.9, prongR*0.7, 8)
			// Rubber grip shovel pad at tip.
			mclwmAddBox(mp.controls, tipX, tipY, cz, prongR*2.2, prongR*3.2, prongR*2.6)
		}
		return
	}

	// Classic 3-prong arcade crane claw.
	mclwmAddCylinder(mp.chrome, cx, hubY, cz, hubR*0.85, hubR, hubH, 12)
	if spec.cyberBevel && opts.lit {
		mclwmAddCylinder(mp.marquee, cx, hubY, cz, hubR*1.06, hubR*1.06, hubH*0.24, 12)
	}
	spread := 0.68 + (1.0-opts.clawDrop)*0.26
	for i := 0; i < spec.prongs; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(spec.prongs))
		dx := math.Cos(ang)
		dz := math.Sin(ang)

		p0x := cx + dx*hubR*0.65
		p0y := hubY - hubH*0.45
		p0z := cz + dz*hubR*0.65

		p1x := cx + dx*prongLen*0.78*spread
		p1y := p0y - prongLen*0.56
		p1z := cz + dz*prongLen*0.78*spread

		p2x := cx + dx*prongLen*0.28*spread
		p2y := p1y - prongLen*0.58
		p2z := cz + dz*prongLen*0.28*spread

		mclwmAddCylinderBetween(mp.chrome, p0x, p0y, p0z, p1x, p1y, p1z, prongR, prongR*0.85, 7)
		mclwmAddCylinderBetween(mp.chrome, p1x, p1y, p1z, p2x, p2y, p2z, prongR*0.85, prongR*0.65, 7)
		mclwmAddSphere(mp.controls, p2x, p2y, p2z, prongR*1.3, prongR*1.3, prongR*1.3, 5, 8)
	}
}

func mclwmBuildPrizes(mp *mclwmParts, spec mclwmPresetSpec, rng *mclwmRNG, bayCX, innerW, innerD, floorY, chuteMaxX, chuteMinZ float64, count int) {
	prizeR := math.Max(0.022, innerW*0.092)
	margin := prizeR * 1.15
	minX := bayCX - innerW*0.5 + margin
	maxX := bayCX + innerW*0.5 - margin
	minZ := -innerD*0.5 + margin
	maxZ := innerD*0.5 - margin

	type placed struct {
		x, y, z, r float64
	}
	items := make([]placed, 0, count)

	for i := 0; i < count; i++ {
		r := prizeR * rng.rangeFloat(0.84, 1.14)
		px, pz := bayCX, 0.0
		// Sample a spot outside the corner drop chute.
		for attempt := 0; attempt < 24; attempt++ {
			candX := rng.rangeFloat(minX, maxX)
			candZ := rng.rangeFloat(minZ, maxZ)
			if candX < chuteMaxX+r*0.95 && candZ > chuteMinZ-r*0.95 {
				continue
			}
			px, pz = candX, candZ
			break
		}

		// Stack cleanly on top of any overlapping lower prizes.
		py := floorY + r
		for _, prev := range items {
			dx := px - prev.x
			dz := pz - prev.z
			dist := math.Sqrt(dx*dx + dz*dz)
			minDist := (r + prev.r) * 0.88
			if dist < minDist {
				lift := math.Sqrt(math.Max(0, minDist*minDist-dist*dist))
				candY := prev.y + lift*0.72
				if candY > py {
					py = candY
				}
			}
		}
		items = append(items, placed{x: px, y: py, z: pz, r: r})

		primary := mp.prizeA
		secondary := mp.prizeB
		if i%2 == 1 {
			primary, secondary = mp.prizeB, mp.prizeA
		}
		yaw := rng.rangeFloat(0, math.Pi*2)
		tilt := rng.rangeFloat(-0.22, 0.22)

		switch {
		case spec.twinBay && i%2 == 0:
			// Boxed figurine prize for Japanese UFO Catcher.
			bw := r * 1.55
			bh := r * 1.85
			bd := r * 1.15
			mclwmAddRotBox(primary, px, py, pz, bw, bh, bd, tilt, yaw, 0)
			mclwmAddRotBox(mp.glass, px, py+bh*0.04, pz, bw*0.78, bh*0.62, bd*1.02, tilt, yaw, 0)
		case spec.cyberBevel:
			// Glowing cyberpunk loot capsule pod.
			mclwmAddRotBox(mp.dark, px, py, pz, r*1.5, r*1.3, r*1.5, tilt, yaw, tilt*0.5)
			mclwmAddSphere(primary, px, py, pz, r*0.86, r*0.86, r*0.86, 6, 10)
			mclwmAddRotBox(secondary, px, py, pz, r*1.62, r*0.24, r*1.62, tilt, yaw, tilt*0.5)
		case i%3 == 0:
			// Two-tone gachapon / prize capsule ball.
			mclwmAddSphere(primary, px, py, pz, r*0.96, r*0.96, r*0.96, 8, 12)
			mclwmAddCylinder(mp.chrome, px, py, pz, r*0.99, r*0.99, r*0.16, 12)
		default:
			// Stylized plush bear / kawaii mascot toy (torso + head + ears + snout + paws).
			mclwmAddSphere(primary, px, py-r*0.22, pz, r*0.76, r*0.82, r*0.68, 7, 10)
			headY := py + r*0.52
			headR := r * 0.62
			mclwmAddSphere(primary, px, headY, pz, headR, headR*0.94, headR*0.92, 7, 10)
			// Two round bear ears.
			earR := headR * 0.36
			cxOff := math.Cos(yaw) * headR * 0.68
			czOff := math.Sin(yaw) * headR * 0.68
			mclwmAddSphere(secondary, px-cxOff, headY+headR*0.72, pz-czOff, earR, earR, earR*0.75, 5, 8)
			mclwmAddSphere(secondary, px+cxOff, headY+headR*0.72, pz+czOff, earR, earR, earR*0.75, 5, 8)
			// Cute contrasting belly patch.
			fxOff := -math.Sin(yaw) * r * 0.56
			fzOff := math.Cos(yaw) * r * 0.56
			mclwmAddSphere(secondary, px+fxOff, py-r*0.22, pz+fzOff, r*0.36, r*0.42, r*0.28, 5, 8)
		}
	}
}

// -----------------------------------------------------------------------------
// Low-Level Procedural Mesh Primitives
// -----------------------------------------------------------------------------

type mclwmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mclwmSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mclwmNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mclwmSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mclwmSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func mclwmAddBox(sm *mclwmSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := [6]struct {
		n [3]float64
		v [4][3]float64
	}{
		// +Z front
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z back
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		// +X right
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X left
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y top
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y bottom
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uv := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			ids[i] = sm.addVertex(
				cx+f.v[i][0], cy+f.v[i][1], cz+f.v[i][2],
				f.n[0], f.n[1], f.n[2],
				uv[i][0], uv[i][1],
			)
		}
		sm.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func mclwmAddRotBox(sm *mclwmSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	start := len(sm.positions)
	mclwmAddBox(sm, 0, 0, 0, sx, sy, sz)
	for i := start; i < len(sm.positions); i++ {
		p := sm.positions[i]
		n := sm.normals[i]
		px, py, pz := mclwmRotateXYZ(float64(p.X), float64(p.Y), float64(p.Z), rx, ry, rz)
		nx, ny, nz := mclwmRotateXYZ(float64(n.X), float64(n.Y), float64(n.Z), rx, ry, rz)
		nx, ny, nz = mclwmNormalize3(nx, ny, nz)
		sm.positions[i] = math3d.Vec3{X: float32(cx + px), Y: float32(cy + py), Z: float32(cz + pz)}
		sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

func mclwmAddCylinder(sm *mclwmSubmesh, cx, cy, cz, rBot, rTop, height float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	hy := height * 0.5
	slope := (rBot - rTop) / math.Max(1e-6, height)

	botRing := make([]uint32, segs+1)
	topRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mclwmNormalize3(ca, slope, sa)
		botRing[i] = sm.addVertex(cx+ca*rBot, cy-hy, cz+sa*rBot, nx, ny, nz, u, 0)
		topRing[i] = sm.addVertex(cx+ca*rTop, cy+hy, cz+sa*rTop, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		sm.addQuad(botRing[i], botRing[i+1], topRing[i+1], topRing[i])
	}

	// Top cap (+Y).
	topCenter := sm.addVertex(cx, cy+hy, cz, 0, 1, 0, 0.5, 0.5)
	topCap := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		topCap[i] = sm.addVertex(cx+ca*rTop, cy+hy, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sm.addTri(topCenter, topCap[next], topCap[i])
	}

	// Bottom cap (-Y).
	botCenter := sm.addVertex(cx, cy-hy, cz, 0, -1, 0, 0.5, 0.5)
	botCap := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		botCap[i] = sm.addVertex(cx+ca*rBot, cy-hy, cz+sa*rBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		sm.addTri(botCenter, botCap[i], botCap[next])
	}
}

func mclwmAddCylinderBetween(sm *mclwmSubmesh, ax, ay, az, bx, by, bz, rBot, rTop float64, segs int) {
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length

	// Build orthonormal basis (tx, ux, bx) around axis u.
	var rx, ry, rz float64
	if math.Abs(uy) < 0.95 {
		rx, ry, rz = 0, 1, 0
	} else {
		rx, ry, rz = 1, 0, 0
	}
	tx, ty, tz := mclwmCross(rx, ry, rz, ux, uy, uz)
	tx, ty, tz = mclwmNormalize3(tx, ty, tz)
	vx, vy, vz := mclwmCross(ux, uy, uz, tx, ty, tz)
	vx, vy, vz = mclwmNormalize3(vx, vy, vz)

	start := len(sm.positions)
	mclwmAddCylinder(sm, 0, 0, 0, rBot, rTop, length, segs)
	mx, my, mz := (ax+bx)*0.5, (ay+by)*0.5, (az+bz)*0.5
	for i := start; i < len(sm.positions); i++ {
		p := sm.positions[i]
		n := sm.normals[i]
		px := float64(p.X)*tx + float64(p.Y)*ux + float64(p.Z)*vx
		py := float64(p.X)*ty + float64(p.Y)*uy + float64(p.Z)*vy
		pz := float64(p.X)*tz + float64(p.Y)*uz + float64(p.Z)*vz
		nx := float64(n.X)*tx + float64(n.Y)*ux + float64(n.Z)*vx
		ny := float64(n.X)*ty + float64(n.Y)*uy + float64(n.Z)*vy
		nz := float64(n.X)*tz + float64(n.Y)*uz + float64(n.Z)*vz
		nx, ny, nz = mclwmNormalize3(nx, ny, nz)
		sm.positions[i] = math3d.Vec3{X: float32(mx + px), Y: float32(my + py), Z: float32(mz + pz)}
		sm.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

func mclwmAddSphere(sm *mclwmSubmesh, cx, cy, cz, rx, ry, rz float64, rings, slices int) {
	if rings < 3 {
		rings = 3
	}
	if slices < 4 {
		slices = 4
	}
	base := uint32(len(sm.positions))
	stride := uint32(slices + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= slices; s++ {
			u := float64(s) / float64(slices)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			sm.addVertex(px, py, pz, nx/math.Max(1e-6, rx), ny/math.Max(1e-6, ry), nz/math.Max(1e-6, rz), u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < slices; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			if r > 0 {
				sm.addTri(a, b, c)
			}
			if r < rings-1 {
				sm.addTri(b, d, c)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Math, Color, PRNG & Atomic IO Helpers
// -----------------------------------------------------------------------------

type mclwmRNG struct {
	state uint64
}

func mclwmNewRNG(seed int64) *mclwmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mclwmRNG{state: s}
}

func (r *mclwmRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mclwmRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mclwmRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mclwmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mclwmCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mclwmRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return x, y, z
}

func mclwmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mclwmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mclwmSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mclwmHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mclwmSRGBToLinear(float64(r) / 255.0),
		mclwmSRGBToLinear(float64(g) / 255.0),
		mclwmSRGBToLinear(float64(b) / 255.0),
	}
}

func mclwmVec4(rgb [3]float64, a float32) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(rgb[0]),
		Y: float32(rgb[1]),
		Z: float32(rgb[2]),
		W: a,
	}
}

func mclwmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshclawmachine-*.tmp")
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
