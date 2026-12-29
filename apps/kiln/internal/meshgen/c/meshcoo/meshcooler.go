package meshcoo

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
	mclrDefaultPreset = "classic"
	mclrDefaultScale  = 1.0
	mclrDefaultDrinks = 4
	mclrDefaultSeed   = int64(1)

	mclrMinDrinks = 0
	mclrMaxDrinks = 10
)

var MeshcoolerCommand = &clikit.Command{
	Name:    "meshcooler",
	Summary: "Generate procedural insulated ice-chest cooler prop GLBs (classic, rotomolded, vintage, jug, wheeled, cryo)",
	Define:  mclrDefine,
}

type mclrOptions struct {
	Preset string
	Scale  float64
	Open   bool
	Drinks int
	Color  string
	Seed   int64
}

type mclrReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Open      bool       `json:"open"`
	Drinks    int        `json:"drinks"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mclrResult struct {
	clikit.Result
	mclrReport
}

func mclrDefaultOptions() mclrOptions {
	return mclrOptions{
		Preset: mclrDefaultPreset,
		Scale:  mclrDefaultScale,
		Open:   false,
		Drinks: mclrDefaultDrinks,
		Color:  "",
		Seed:   mclrDefaultSeed,
	}
}

func mclrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mclrDefaultOptions()
	var (
		outPath string
		preset  string
		scale   float64
		openLid bool
		drinks  int
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "cooler `style`: classic, rotomolded, vintage, jug, wheeled, or cryo")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform `scale` multiplier (> 0)")
	clikit.OpenSwitchVar(fs, &openLid, "open", defaults.Open, "open `fraction`, 0 or 1: open lid to reveal interior ice bed and drinks")
	fs.IntVar(&drinks, "drinks", defaults.Drinks, "number of beverage cans or bottles nestled in ice (0..10)")
	fs.StringVar(&color, "color", defaults.Color, "shell `color` override: red, blue, tan, orange, mint, or white (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for ice and drink placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cooler takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cooler needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "classic", "rotomolded", "vintage", "jug", "wheeled", "cryo":
		default:
			return clikit.Usagef("-style must be classic, rotomolded, vintage, jug, wheeled, or cryo, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if drinks < mclrMinDrinks || drinks > mclrMaxDrinks {
			return clikit.Usagef("-drinks must be in [%d, %d], got %d", mclrMinDrinks, mclrMaxDrinks, drinks)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "red", "blue", "tan", "orange", "mint", "white":
			default:
				return clikit.Usagef("-color must be red, blue, tan, orange, mint, or white, got %q", color)
			}
		}

		opts := mclrOptions{
			Preset: preset,
			Scale:  scale,
			Open:   openLid,
			Drinks: drinks,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mclrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mclrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcooler"},
			mclrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, open=%t, drinks=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Open, rep.Drinks, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mclrPalette struct {
	defaultColor string
	shellRGB     [3]float64
	lidRGB       [3]float64
	metalRGB     [3]float64
	rubberRGB    [3]float64
	iceRGB       [3]float64
	drinkRGB     [3]float64
	accentRGB    [3]float64
	shellRough   float32
	shellMetal   float32
	lidRough     float32
	lidMetal     float32
	metalRough   float32
	metalMetal   float32
	accentEmit   float32
}

func mclrColorLinear(name string) ([3]float64, bool) {
	switch name {
	case "red":
		return mclrSRGBLinear(0.78, 0.11, 0.12), true
	case "blue":
		return mclrSRGBLinear(0.10, 0.34, 0.72), true
	case "tan":
		return mclrSRGBLinear(0.71, 0.64, 0.51), true
	case "orange":
		return mclrSRGBLinear(0.92, 0.39, 0.07), true
	case "mint":
		return mclrSRGBLinear(0.46, 0.76, 0.67), true
	case "white":
		return mclrSRGBLinear(0.92, 0.94, 0.96), true
	default:
		return [3]float64{}, false
	}
}

func mclrPaletteForPreset(preset, colorOverride string) (mclrPalette, string) {
	var pal mclrPalette
	switch preset {
	case "rotomolded":
		pal = mclrPalette{
			defaultColor: "tan",
			lidRGB:       mclrSRGBLinear(0.75, 0.69, 0.57),
			metalRGB:     mclrSRGBLinear(0.68, 0.71, 0.74),
			rubberRGB:    mclrSRGBLinear(0.11, 0.12, 0.13),
			iceRGB:       mclrSRGBLinear(0.76, 0.90, 0.98),
			drinkRGB:     mclrSRGBLinear(0.84, 0.18, 0.16),
			accentRGB:    mclrSRGBLinear(0.24, 0.27, 0.25),
			shellRough:   0.62,
			shellMetal:   0.04,
			lidRough:     0.60,
			lidMetal:     0.04,
			metalRough:   0.32,
			metalMetal:   0.85,
		}
	case "vintage":
		pal = mclrPalette{
			defaultColor: "mint",
			lidRGB:       mclrSRGBLinear(0.93, 0.94, 0.92),
			metalRGB:     mclrSRGBLinear(0.86, 0.88, 0.90),
			rubberRGB:    mclrSRGBLinear(0.15, 0.16, 0.17),
			iceRGB:       mclrSRGBLinear(0.78, 0.92, 0.99),
			drinkRGB:     mclrSRGBLinear(0.16, 0.52, 0.28),
			accentRGB:    mclrSRGBLinear(0.82, 0.15, 0.16),
			shellRough:   0.22,
			shellMetal:   0.68,
			lidRough:     0.26,
			lidMetal:     0.25,
			metalRough:   0.14,
			metalMetal:   0.95,
		}
	case "jug":
		pal = mclrPalette{
			defaultColor: "orange",
			lidRGB:       mclrSRGBLinear(0.94, 0.95, 0.96),
			metalRGB:     mclrSRGBLinear(0.78, 0.80, 0.82),
			rubberRGB:    mclrSRGBLinear(0.14, 0.15, 0.16),
			iceRGB:       mclrSRGBLinear(0.77, 0.91, 0.98),
			drinkRGB:     mclrSRGBLinear(0.14, 0.45, 0.82),
			accentRGB:    mclrSRGBLinear(0.84, 0.16, 0.14),
			shellRough:   0.36,
			shellMetal:   0.04,
			lidRough:     0.38,
			lidMetal:     0.02,
			metalRough:   0.26,
			metalMetal:   0.88,
		}
	case "wheeled":
		pal = mclrPalette{
			defaultColor: "blue",
			lidRGB:       mclrSRGBLinear(0.94, 0.95, 0.96),
			metalRGB:     mclrSRGBLinear(0.76, 0.79, 0.82),
			rubberRGB:    mclrSRGBLinear(0.12, 0.13, 0.14),
			iceRGB:       mclrSRGBLinear(0.76, 0.90, 0.98),
			drinkRGB:     mclrSRGBLinear(0.88, 0.22, 0.18),
			accentRGB:    mclrSRGBLinear(0.16, 0.44, 0.82),
			shellRough:   0.34,
			shellMetal:   0.05,
			lidRough:     0.32,
			lidMetal:     0.04,
			metalRough:   0.24,
			metalMetal:   0.90,
		}
	case "cryo":
		pal = mclrPalette{
			defaultColor: "white",
			lidRGB:       mclrSRGBLinear(0.12, 0.36, 0.74),
			metalRGB:     mclrSRGBLinear(0.74, 0.78, 0.82),
			rubberRGB:    mclrSRGBLinear(0.12, 0.14, 0.17),
			iceRGB:       mclrSRGBLinear(0.72, 0.92, 1.00),
			drinkRGB:     mclrSRGBLinear(0.16, 0.64, 0.86),
			accentRGB:    mclrSRGBLinear(0.14, 0.92, 0.78),
			shellRough:   0.30,
			shellMetal:   0.08,
			lidRough:     0.36,
			lidMetal:     0.08,
			metalRough:   0.22,
			metalMetal:   0.90,
			accentEmit:   1.65,
		}
	default: // classic
		pal = mclrPalette{
			defaultColor: "red",
			lidRGB:       mclrSRGBLinear(0.95, 0.96, 0.97),
			metalRGB:     mclrSRGBLinear(0.80, 0.82, 0.85),
			rubberRGB:    mclrSRGBLinear(0.14, 0.15, 0.16),
			iceRGB:       mclrSRGBLinear(0.77, 0.91, 0.99),
			drinkRGB:     mclrSRGBLinear(0.15, 0.42, 0.82),
			accentRGB:    mclrSRGBLinear(0.92, 0.93, 0.95),
			shellRough:   0.28,
			shellMetal:   0.04,
			lidRough:     0.30,
			lidMetal:     0.03,
			metalRough:   0.22,
			metalMetal:   0.90,
		}
	}

	resolvedColor := colorOverride
	if resolvedColor == "" {
		resolvedColor = pal.defaultColor
	}
	rgb, ok := mclrColorLinear(resolvedColor)
	if !ok {
		rgb, _ = mclrColorLinear(pal.defaultColor)
		resolvedColor = pal.defaultColor
	}
	pal.shellRGB = rgb
	if preset == "rotomolded" && colorOverride != "" {
		// Rotomolded coolers have a matching-color molded lid.
		pal.lidRGB = [3]float64{
			math.Min(1, rgb[0]*1.06+0.02),
			math.Min(1, rgb[1]*1.06+0.02),
			math.Min(1, rgb[2]*1.06+0.02),
		}
	}
	if preset == "vintage" && colorOverride != "" {
		// Vintage steel-belted lids match the painted shell color.
		pal.lidRGB = rgb
	}
	return pal, resolvedColor
}

type mclrBuckets struct {
	shell  *mclrSubmesh
	lid    *mclrSubmesh
	metal  *mclrSubmesh
	rubber *mclrSubmesh
	ice    *mclrSubmesh
	drinks *mclrSubmesh
	accent *mclrSubmesh
}

func mclrBuild(opts mclrOptions) (*scenemodel.Built, mclrReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mclrDefaultPreset
	}
	switch preset {
	case "classic", "rotomolded", "vintage", "jug", "wheeled", "cryo":
	default:
		return nil, mclrReport{}, fmt.Errorf("gen mesh cooler: unsupported style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mclrReport{}, fmt.Errorf("gen mesh cooler: scale must be finite and > 0, got %v", opts.Scale)
	}
	if opts.Drinks < mclrMinDrinks || opts.Drinks > mclrMaxDrinks {
		return nil, mclrReport{}, fmt.Errorf("gen mesh cooler: drinks must be in [%d, %d], got %d", mclrMinDrinks, mclrMaxDrinks, opts.Drinks)
	}
	color := strings.ToLower(strings.TrimSpace(opts.Color))
	if color != "" {
		if _, ok := mclrColorLinear(color); !ok {
			return nil, mclrReport{}, fmt.Errorf("gen mesh cooler: unsupported color %q", opts.Color)
		}
	}

	pal, resolvedColor := mclrPaletteForPreset(preset, color)
	mb := &mclrBuckets{
		shell:  &mclrSubmesh{},
		lid:    &mclrSubmesh{},
		metal:  &mclrSubmesh{},
		rubber: &mclrSubmesh{},
		ice:    &mclrSubmesh{},
		drinks: &mclrSubmesh{},
		accent: &mclrSubmesh{},
	}
	rng := mclrNewRNG(opts.Seed)

	switch preset {
	case "classic":
		mclrBuildClassic(mb, rng, opts.Open, opts.Drinks)
	case "rotomolded":
		mclrBuildRotomolded(mb, rng, opts.Open, opts.Drinks)
	case "vintage":
		mclrBuildVintage(mb, rng, opts.Open, opts.Drinks)
	case "jug":
		mclrBuildJug(mb, rng, opts.Open, opts.Drinks)
	case "wheeled":
		mclrBuildWheeled(mb, rng, opts.Open, opts.Drinks)
	case "cryo":
		mclrBuildCryo(mb, rng, opts.Open, opts.Drinks)
	}

	allBuckets := []*mclrSubmesh{mb.shell, mb.lid, mb.metal, mb.rubber, mb.ice, mb.drinks, mb.accent}

	// Apply uniform scale.
	if math.Abs(opts.Scale-1.0) > 1e-9 {
		sc := float32(opts.Scale)
		for _, b := range allBuckets {
			for i := range b.positions {
				b.positions[i].X *= sc
				b.positions[i].Y *= sc
				b.positions[i].Z *= sc
			}
		}
	}

	// Ground so lowest vertex sits at Y = 0.
	minY := math.Inf(1)
	for _, b := range allBuckets {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, b := range allBuckets {
			for i := range b.positions {
				b.positions[i].Y += shift
			}
		}
	}

	type matSpec struct {
		name      string
		sub       *mclrSubmesh
		color     [3]float64
		alpha     float32
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	specs := []matSpec{
		{
			name:      "cooler_shell",
			sub:       mb.shell,
			color:     pal.shellRGB,
			alpha:     1.0,
			roughness: pal.shellRough,
			metallic:  pal.shellMetal,
		},
		{
			name:      "cooler_lid",
			sub:       mb.lid,
			color:     pal.lidRGB,
			alpha:     1.0,
			roughness: pal.lidRough,
			metallic:  pal.lidMetal,
		},
		{
			name:      "cooler_metal",
			sub:       mb.metal,
			color:     pal.metalRGB,
			alpha:     1.0,
			roughness: pal.metalRough,
			metallic:  pal.metalMetal,
		},
		{
			name:      "cooler_rubber",
			sub:       mb.rubber,
			color:     pal.rubberRGB,
			alpha:     1.0,
			roughness: 0.82,
			metallic:  0.02,
		},
		{
			name:      "cooler_ice",
			sub:       mb.ice,
			color:     pal.iceRGB,
			alpha:     0.86,
			roughness: 0.14,
			metallic:  0.02,
		},
		{
			name:      "cooler_drinks",
			sub:       mb.drinks,
			color:     pal.drinkRGB,
			alpha:     1.0,
			roughness: 0.24,
			metallic:  0.65,
		},
		{
			name:      "cooler_accent",
			sub:       mb.accent,
			color:     pal.accentRGB,
			alpha:     1.0,
			roughness: 0.20,
			metallic:  0.10,
			emissive: math3d.Vec3{
				X: float32(pal.accentRGB[0]) * pal.accentEmit,
				Y: float32(pal.accentRGB[1]) * pal.accentEmit,
				Z: float32(pal.accentRGB[2]) * pal.accentEmit,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sp.name,
			BaseColor: math3d.Vec4{
				X: float32(sp.color[0]),
				Y: float32(sp.color[1]),
				Z: float32(sp.color[2]),
				W: sp.alpha,
			},
			Roughness: sp.roughness,
			Metallic:  sp.metallic,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sp.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cooler")
	if err := root.AddChild(node); err != nil {
		return nil, mclrReport{}, fmt.Errorf("gen mesh cooler: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cooler": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cooler",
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

	rep := mclrReport{
		Preset:    preset,
		Scale:     opts.Scale,
		Open:      opts.Open,
		Drinks:    opts.Drinks,
		Color:     resolvedColor,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mclrCleanVec3(bMin),
		BoundsMax: mclrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mclrWriteGLB(outPath string, opts mclrOptions) (mclrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mclrReport{}, errors.New("gen mesh cooler: output path is required")
	}
	built, rep, err := mclrBuild(opts)
	if err != nil {
		return mclrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mclrReport{}, fmt.Errorf("gen mesh cooler: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mclrReport{}, fmt.Errorf("gen mesh cooler: mkdir: %w", err)
	}
	if err := mclrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mclrReport{}, fmt.Errorf("gen mesh cooler: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Preset Builders ---

// mclrBuildClassic builds an iconic molded red/blue & white tailgate ice chest.
func mclrBuildClassic(mb *mclrBuckets, rng *mclrRNG, open bool, drinks int) {
	const (
		wBot  = 0.58
		wTop  = 0.64
		dBot  = 0.34
		dTop  = 0.38
		footH = 0.014
		bodyH = 0.33
		wall  = 0.036
		lidH  = 0.068
	)
	y0 := footH
	yTop := y0 + bodyH

	// Molded base corner feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mb.rubber.addBox(mclrVec3{sx * (wBot*0.5 - 0.05), footH * 0.5, sz * (dBot*0.5 - 0.04)}, mclrVec3{0.07, footH, 0.055})
		}
	}

	// Main tapered outer body shell.
	if open {
		mclrAddHollowTaperedTub(mb.shell, mb.lid, y0, yTop, wBot, dBot, wTop, dTop, wall)
	} else {
		mb.shell.addTaperedBox(0, y0, yTop, 0, wBot, dBot, wTop, dTop)
		// White upper collar rim.
		mb.lid.addBox(mclrVec3{0, yTop - 0.012, 0}, mclrVec3{wTop + 0.012, 0.024, dTop + 0.012})
	}

	// Horizontal molded structural ribs on front and back.
	for _, frac := range []float64{0.28, 0.52, 0.74} {
		ry := y0 + bodyH*frac
		rw := mclrLerp(wBot, wTop, frac)
		rd := mclrLerp(dBot, dTop, frac)
		for _, sz := range []float64{-1, 1} {
			mb.shell.addBox(mclrVec3{0, ry, sz * (rd*0.5 + 0.005)}, mclrVec3{rw * 0.84, 0.016, 0.010})
		}
	}

	// Embossed front badge plate.
	mb.accent.addBox(mclrVec3{0, y0 + bodyH*0.56, dTop*0.5 + 0.007}, mclrVec3{0.18, 0.055, 0.008})

	// Front center snap latch.
	mb.lid.addBox(mclrVec3{0, yTop - 0.01, dTop*0.5 + 0.012}, mclrVec3{0.064, 0.052, 0.018})
	mb.metal.addBox(mclrVec3{0, yTop - 0.008, dTop*0.5 + 0.022}, mclrVec3{0.036, 0.022, 0.008})

	// Dual swing carry handles on left and right ends.
	for _, sx := range []float64{-1, 1} {
		hx := sx * (wTop*0.5 + 0.008)
		hy := yTop - 0.07
		// Mounting boss plate.
		mb.lid.addBox(mclrVec3{hx, hy, 0}, mclrVec3{0.018, 0.044, 0.14})
		// Hinged U-bail hanging slightly outward.
		bailX := hx + sx*0.022
		mb.lid.addCylinder(mclrVec3{bailX, hy - 0.005, -0.058}, mclrVec3{bailX + sx*0.012, hy - 0.095, -0.058}, 0.008, 0.008, 10, true, true)
		mb.lid.addCylinder(mclrVec3{bailX, hy - 0.005, 0.058}, mclrVec3{bailX + sx*0.012, hy - 0.095, 0.058}, 0.008, 0.008, 10, true, true)
		mb.lid.addCylinder(mclrVec3{bailX + sx*0.012, hy - 0.095, -0.062}, mclrVec3{bailX + sx*0.012, hy - 0.095, 0.062}, 0.011, 0.011, 10, true, true)
	}

	// Lower-right recessed drain plug.
	drainX := wBot*0.5 + 0.006
	drainY := y0 + 0.048
	drainZ := dBot * 0.25
	mb.rubber.addCylinder(mclrVec3{drainX - 0.01, drainY, drainZ}, mclrVec3{drainX + 0.018, drainY, drainZ}, 0.018, 0.016, 12, true, true)
	mb.metal.addCylinder(mclrVec3{drainX + 0.016, drainY, drainZ}, mclrVec3{drainX + 0.026, drainY, drainZ}, 0.012, 0.012, 12, true, true)

	// Rear hinge knuckles.
	hingeY := yTop + 0.004
	hingeZ := -dTop*0.5 - 0.008
	for _, hx := range []float64{-0.18, 0.18} {
		mb.metal.addCylinder(mclrVec3{hx - 0.032, hingeY, hingeZ}, mclrVec3{hx + 0.032, hingeY, hingeZ}, 0.010, 0.010, 10, true, true)
	}

	// Hinged beveled white lid with 4 molded cup-holder recesses.
	lidAngle := 0.0
	if open {
		lidAngle = -1.78 // ~102 deg backward around rear hinge
	}
	pivot := mclrVec3{0, hingeY, hingeZ}
	xf := mclrRotateXAround(pivot, lidAngle)

	// Lid outer bevel crown + insulation plug underside.
	mclrAddTaperedBoxXF(mb.lid, 0, yTop, yTop+lidH, 0, wTop+0.020, dTop+0.020, wTop-0.024, dTop-0.024, xf)
	mclrAddBoxXF(mb.lid, mclrVec3{0, yTop - 0.010, 0}, mclrVec3{wTop - wall*2.1, 0.020, dTop - wall*2.1}, xf)

	// 4 molded cup-holder rings on top of lid.
	cupY := yTop + lidH
	for _, cx := range []float64{-0.19, 0.19} {
		for _, cz := range []float64{-0.085, 0.085} {
			mclrAddRingXF(mb.lid, mclrVec3{cx, cupY, cz}, 0.044, 0.036, 0.010, 14, xf)
			mclrAddCylinderXF(mb.rubber, mclrVec3{cx, cupY - 0.002, cz}, mclrVec3{cx, cupY + 0.002, cz}, 0.035, 0.035, 14, true, true, xf)
		}
	}

	// Interior ice bed and beverage cans/bottles when open.
	if open {
		mclrPopulateIceAndDrinks(mb, rng, y0+wall, yTop-0.02, wTop-wall*2.3, dTop-wall*2.3, drinks, false, false)
	}
}

// mclrBuildRotomolded builds a rugged bear-proof Yeti-style expedition cooler.
func mclrBuildRotomolded(mb *mclrBuckets, rng *mclrRNG, open bool, drinks int) {
	const (
		wBot  = 0.64
		wTop  = 0.70
		dBot  = 0.38
		dTop  = 0.42
		footH = 0.024
		bodyH = 0.35
		wall  = 0.052
		lidH  = 0.078
	)
	y0 := footH
	yTop := y0 + bodyH

	// Thick non-slip black rubber feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mb.rubber.addCylinder(
				mclrVec3{sx * (wBot*0.5 - 0.065), 0, sz * (dBot*0.5 - 0.055)},
				mclrVec3{sx * (wBot*0.5 - 0.065), footH, sz * (dBot*0.5 - 0.055)},
				0.032, 0.036, 12, true, true,
			)
		}
	}

	// Heavy rotomolded thick-walled body.
	if open {
		mclrAddHollowTaperedTub(mb.shell, mb.lid, y0, yTop, wBot, dBot, wTop, dTop, wall)
	} else {
		mb.shell.addTaperedBox(0, y0, yTop, 0, wBot, dBot, wTop, dTop)
	}

	// Chunky vertical structural buttress ribs along front & back.
	for _, rx := range []float64{-0.26, -0.10, 0.10, 0.26} {
		for _, sz := range []float64{-1, 1} {
			mb.shell.addBox(mclrVec3{rx, y0 + bodyH*0.48, sz * (dTop*0.5 + 0.008)}, mclrVec3{0.036, bodyH * 0.86, 0.018})
		}
	}

	// Tie-down slots & steel tie-down anchor bars under the upper lip.
	for _, sx := range []float64{-1, 1} {
		mb.shell.addBox(mclrVec3{sx * (wTop*0.5 + 0.014), yTop - 0.032, 0}, mclrVec3{0.032, 0.044, dTop * 0.72})
		mb.metal.addCylinder(
			mclrVec3{sx * (wTop*0.5 + 0.022), yTop - 0.038, -0.08},
			mclrVec3{sx * (wTop*0.5 + 0.022), yTop - 0.038, 0.08},
			0.007, 0.007, 10, true, true,
		)
	}

	// Dual rope carry handles with textured black rubber grip sleeves.
	for _, sx := range []float64{-1, 1} {
		ax := sx * (wTop*0.5 + 0.012)
		ay := yTop - 0.055
		// Rope legs angling down to grip.
		gripX := ax + sx*0.032
		gripY := ay - 0.105
		mb.metal.addCylinder(mclrVec3{ax, ay, -0.072}, mclrVec3{gripX, gripY, -0.055}, 0.007, 0.007, 8, true, true)
		mb.metal.addCylinder(mclrVec3{ax, ay, 0.072}, mclrVec3{gripX, gripY, 0.055}, 0.007, 0.007, 8, true, true)
		// Textured rubber grip bar.
		mb.rubber.addCylinder(mclrVec3{gripX, gripY, -0.062}, mclrVec3{gripX, gripY, 0.062}, 0.016, 0.016, 12, true, true)
	}

	// Twin front black rubber T-latches.
	for _, lx := range []float64{-0.20, 0.20} {
		lz := dTop*0.5 + 0.016
		// Catch pocket on body.
		mb.rubber.addBox(mclrVec3{lx, yTop - 0.068, lz}, mclrVec3{0.042, 0.028, 0.022})
		// Vertical rubber strap.
		mb.rubber.addBox(mclrVec3{lx, yTop - 0.018, lz + 0.006}, mclrVec3{0.024, 0.086, 0.014})
		// Horizontal T-bar pull handle.
		mb.rubber.addCylinder(mclrVec3{lx - 0.032, yTop - 0.058, lz + 0.014}, mclrVec3{lx + 0.032, yTop - 0.058, lz + 0.014}, 0.010, 0.010, 10, true, true)
		// Steel keeper pin at top.
		mb.metal.addCylinder(mclrVec3{lx - 0.018, yTop + 0.018, lz + 0.006}, mclrVec3{lx + 0.018, yTop + 0.018, lz + 0.006}, 0.005, 0.005, 8, true, true)
	}

	// Vortex drain plug on lower right side.
	mb.rubber.addCylinder(
		mclrVec3{wBot*0.5 - 0.005, y0 + 0.055, dBot * 0.28},
		mclrVec3{wBot*0.5 + 0.024, y0 + 0.055, dBot * 0.28},
		0.022, 0.020, 12, true, true,
	)

	// Full-length rear hinge rod.
	hingeY := yTop + 0.006
	hingeZ := -dTop*0.5 - 0.010
	mb.metal.addCylinder(mclrVec3{-wTop * 0.44, hingeY, hingeZ}, mclrVec3{wTop * 0.44, hingeY, hingeZ}, 0.011, 0.011, 10, true, true)

	// Heavy insulated lid with rubber freezer gasket & anti-slip top tread ribs.
	lidAngle := 0.0
	if open {
		lidAngle = -1.72
	}
	pivot := mclrVec3{0, hingeY, hingeZ}
	xf := mclrRotateXAround(pivot, lidAngle)

	mclrAddTaperedBoxXF(mb.lid, 0, yTop, yTop+lidH, 0, wTop+0.032, dTop+0.032, wTop+0.008, dTop+0.008, xf)
	// Black rubber freezer gasket along lid underside perimeter.
	mclrAddBoxXF(mb.rubber, mclrVec3{0, yTop - 0.006, 0}, mclrVec3{wTop - wall*1.5, 0.012, dTop - wall*1.5}, xf)
	// Anti-slip top tread ribs.
	for i := -3; i <= 3; i++ {
		mclrAddBoxXF(mb.lid, mclrVec3{float64(i) * 0.075, yTop + lidH + 0.004, 0}, mclrVec3{0.028, 0.008, dTop * 0.72}, xf)
	}

	if open {
		mclrPopulateIceAndDrinks(mb, rng, y0+wall, yTop-0.022, wTop-wall*2.2, dTop-wall*2.2, drinks, false, false)
	}
}

// mclrBuildVintage builds a retro 1950s glossy steel-belted picnic ice chest.
func mclrBuildVintage(mb *mclrBuckets, rng *mclrRNG, open bool, drinks int) {
	const (
		w     = 0.56
		d     = 0.34
		skidH = 0.016
		bodyH = 0.31
		wall  = 0.032
		lidH  = 0.074
	)
	y0 := skidH
	yTop := y0 + bodyH

	// Chrome base skids.
	for _, sx := range []float64{-1, 1} {
		mb.metal.addBox(mclrVec3{sx * (w*0.5 - 0.055), skidH * 0.5, 0}, mclrVec3{0.036, skidH, d * 0.88})
	}

	// Boxy retro painted steel body.
	if open {
		mclrAddHollowTaperedTub(mb.shell, mb.accent, y0, yTop, w, d, w, d, wall)
	} else {
		mb.shell.addBox(mclrVec3{0, y0 + bodyH*0.5, 0}, mclrVec3{w, bodyH, d})
	}

	// Horizontal fluted chrome steel belt bands wrapping the chest.
	for _, frac := range []float64{0.22, 0.30, 0.72, 0.80} {
		by := y0 + bodyH*frac
		mb.metal.addBox(mclrVec3{0, by, d*0.5 + 0.005}, mclrVec3{w + 0.014, 0.014, 0.010})
		mb.metal.addBox(mclrVec3{0, by, -d*0.5 - 0.005}, mclrVec3{w + 0.014, 0.014, 0.010})
		mb.metal.addBox(mclrVec3{w*0.5 + 0.005, by, 0}, mclrVec3{0.010, 0.014, d + 0.014})
		mb.metal.addBox(mclrVec3{-w*0.5 - 0.005, by, 0}, mclrVec3{0.010, 0.014, d + 0.014})
	}

	// Chrome corner guards.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mb.metal.addBox(mclrVec3{sx * (w*0.5 + 0.003), y0 + bodyH*0.5, sz * (d*0.5 + 0.003)}, mclrVec3{0.022, bodyH + 0.006, 0.022})
		}
	}

	// Front chrome cam-action toggle latch.
	mb.metal.addBox(mclrVec3{0, yTop - 0.018, d*0.5 + 0.014}, mclrVec3{0.056, 0.074, 0.020})
	mb.metal.addCylinder(mclrVec3{-0.022, yTop - 0.044, d*0.5 + 0.026}, mclrVec3{0.022, yTop - 0.044, d*0.5 + 0.026}, 0.009, 0.009, 10, true, true)

	// Mounted chrome bottle opener on front-right corner face.
	opX := w*0.5 - 0.075
	opY := y0 + bodyH*0.50
	opZ := d*0.5 + 0.010
	mb.metal.addBox(mclrVec3{opX, opY, opZ}, mclrVec3{0.042, 0.068, 0.010})
	mb.metal.addBox(mclrVec3{opX, opY - 0.012, opZ + 0.014}, mclrVec3{0.030, 0.018, 0.022})

	// Retro chrome embossed logo bar on front center.
	mb.metal.addBox(mclrVec3{0, y0 + bodyH*0.52, d*0.5 + 0.009}, mclrVec3{0.19, 0.040, 0.008})

	// Tubular chrome side carry handles with black rubber grips.
	for _, sx := range []float64{-1, 1} {
		hx := sx * (w*0.5 + 0.010)
		hy := y0 + bodyH*0.64
		mb.metal.addBox(mclrVec3{hx, hy, -0.07}, mclrVec3{0.018, 0.032, 0.024})
		mb.metal.addBox(mclrVec3{hx, hy, 0.07}, mclrVec3{0.018, 0.032, 0.024})
		gripX := hx + sx*0.034
		gripY := hy - 0.052
		mb.metal.addCylinder(mclrVec3{hx, hy, -0.07}, mclrVec3{gripX, gripY, -0.07}, 0.007, 0.007, 10, true, true)
		mb.metal.addCylinder(mclrVec3{hx, hy, 0.07}, mclrVec3{gripX, gripY, 0.07}, 0.007, 0.007, 10, true, true)
		mb.rubber.addCylinder(mclrVec3{gripX, gripY, -0.074}, mclrVec3{gripX, gripY, 0.074}, 0.013, 0.013, 12, true, true)
	}

	// Rear chrome hinges.
	hingeY := yTop + 0.004
	hingeZ := -d*0.5 - 0.008
	for _, hx := range []float64{-0.16, 0.16} {
		mb.metal.addCylinder(mclrVec3{hx - 0.028, hingeY, hingeZ}, mclrVec3{hx + 0.028, hingeY, hingeZ}, 0.009, 0.009, 10, true, true)
	}

	// Domed retro painted steel lid with chrome perimeter trim bead.
	lidAngle := 0.0
	if open {
		lidAngle = -1.75
	}
	pivot := mclrVec3{0, hingeY, hingeZ}
	xf := mclrRotateXAround(pivot, lidAngle)

	mclrAddBoxXF(mb.metal, mclrVec3{0, yTop + 0.008, 0}, mclrVec3{w + 0.020, 0.016, d + 0.020}, xf)
	mclrAddTaperedBoxXF(mb.lid, 0, yTop+0.014, yTop+lidH, 0, w+0.012, d+0.012, w-0.068, d-0.068, xf)
	// Decorative chrome center ridge strip on lid.
	mclrAddBoxXF(mb.metal, mclrVec3{0, yTop + lidH + 0.004, 0}, mclrVec3{w - 0.09, 0.008, 0.024}, xf)

	if open {
		mclrPopulateIceAndDrinks(mb, rng, y0+wall, yTop-0.02, w-wall*2.2, d-wall*2.2, drinks, true, false)
	}
}

// mclrBuildJug builds a 5-gallon cylindrical sports-sideline team water cooler jug.
func mclrBuildJug(mb *mclrBuckets, rng *mclrRNG, open bool, drinks int) {
	const (
		rBot  = 0.175
		rTop  = 0.185
		baseH = 0.028
		bodyH = 0.41
		wall  = 0.028
		lidH  = 0.072
		segs  = 24
	)
	y0 := baseH
	yTop := y0 + bodyH

	// Molded base chime ring.
	mb.rubber.addCylinder(mclrVec3{0, 0, 0}, mclrVec3{0, baseH, 0}, rBot-0.006, rBot+0.004, segs, true, true)

	// Cylindrical insulated body.
	if open {
		mclrAddHollowCylinder(mb.shell, mb.lid, y0, yTop, rBot, rTop, wall, segs)
	} else {
		mb.shell.addCylinder(mclrVec3{0, y0, 0}, mclrVec3{0, yTop, 0}, rBot, rTop, segs, true, true)
	}

	// Molded vertical grip ribs around upper shoulder.
	for i := 0; i < 12; i++ {
		ang := float64(i) * (2.0 * math.Pi / 12.0)
		rx := math.Cos(ang) * (rTop + 0.003)
		rz := math.Sin(ang) * (rTop + 0.003)
		mb.shell.addCylinder(
			mclrVec3{rx * 0.98, yTop - 0.11, rz * 0.98},
			mclrVec3{rx, yTop - 0.015, rz},
			0.008, 0.008, 8, true, true,
		)
	}

	// Front lower recessed spigot assembly.
	spigotY := y0 + 0.085
	spigotZ := rBot + 0.004
	// Mounting collar.
	mb.lid.addCylinder(mclrVec3{0, spigotY, spigotZ - 0.015}, mclrVec3{0, spigotY, spigotZ + 0.022}, 0.028, 0.024, 14, true, true)
	// Spigot valve barrel.
	mb.lid.addCylinder(mclrVec3{0, spigotY, spigotZ + 0.018}, mclrVec3{0, spigotY, spigotZ + 0.068}, 0.014, 0.013, 12, true, true)
	// Downward spout nozzle.
	mb.lid.addCylinder(mclrVec3{0, spigotY, spigotZ + 0.062}, mclrVec3{0, spigotY - 0.042, spigotZ + 0.062}, 0.010, 0.008, 12, true, true)
	// Top push-button valve actuator.
	mb.accent.addCylinder(mclrVec3{0, spigotY + 0.010, spigotZ + 0.056}, mclrVec3{0, spigotY + 0.034, spigotZ + 0.056}, 0.015, 0.017, 12, true, true)

	// Twin molded side carry handles.
	for _, sx := range []float64{-1, 1} {
		hx := sx * (rTop + 0.004)
		hy := yTop - 0.068
		mb.lid.addBox(mclrVec3{hx, hy, 0}, mclrVec3{0.022, 0.036, 0.11})
		mb.lid.addCylinder(
			mclrVec3{hx + sx*0.024, hy - 0.006, -0.054},
			mclrVec3{hx + sx*0.024, hy - 0.062, -0.054},
			0.009, 0.009, 10, true, true,
		)
		mb.lid.addCylinder(
			mclrVec3{hx + sx*0.024, hy - 0.006, 0.054},
			mclrVec3{hx + sx*0.024, hy - 0.062, 0.054},
			0.009, 0.009, 10, true, true,
		)
		mb.lid.addCylinder(
			mclrVec3{hx + sx*0.024, hy - 0.062, -0.058},
			mclrVec3{hx + sx*0.024, hy - 0.062, 0.058},
			0.012, 0.012, 10, true, true,
		)
	}

	// Thick white screw-on insulated lid with knurled grip lugs & top handle.
	var lidXF func(mclrVec3) mclrVec3
	if open {
		// Tilt and rest the screw lid off the back rim.
		pivot := mclrVec3{0, yTop + 0.02, -rTop}
		rot := mclrRotateXAround(pivot, -1.35)
		lidXF = func(p mclrVec3) mclrVec3 {
			q := rot(p)
			q.Y += 0.015
			return q
		}
	} else {
		lidXF = func(p mclrVec3) mclrVec3 { return p }
	}

	mclrAddCylinderXF(mb.lid, mclrVec3{0, yTop - 0.006, 0}, mclrVec3{0, yTop + lidH, 0}, rTop+0.014, rTop+0.006, segs, true, true, lidXF)
	// Knurled screw-lid grip lugs around perimeter.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2.0 * math.Pi / 8.0)
		lx := math.Cos(ang) * (rTop + 0.014)
		lz := math.Sin(ang) * (rTop + 0.014)
		mclrAddCylinderXF(mb.lid, mclrVec3{lx, yTop + 0.005, lz}, mclrVec3{lx, yTop + lidH - 0.006, lz}, 0.011, 0.010, 8, true, true, lidXF)
	}
	// Recessed top carry bar on lid.
	mclrAddCylinderXF(mb.rubber, mclrVec3{-0.065, yTop + lidH + 0.018, 0}, mclrVec3{0.065, yTop + lidH + 0.018, 0}, 0.012, 0.012, 10, true, true, lidXF)
	mclrAddBoxXF(mb.lid, mclrVec3{-0.065, yTop + lidH + 0.008, 0}, mclrVec3{0.020, 0.022, 0.024}, lidXF)
	mclrAddBoxXF(mb.lid, mclrVec3{0.065, yTop + lidH + 0.008, 0}, mclrVec3{0.020, 0.022, 0.024}, lidXF)

	if open {
		mclrPopulateCylindricalIceAndDrinks(mb, rng, y0+wall, yTop-0.022, rTop-wall*1.25, drinks)
	}
}

// mclrBuildWheeled builds a rolling beach/tailgate cooler with telescoping handle and twin rear wheels.
func mclrBuildWheeled(mb *mclrBuckets, rng *mclrRNG, open bool, drinks int) {
	const (
		wBot   = 0.56
		wTop   = 0.62
		dBot   = 0.36
		dTop   = 0.40
		wheelR = 0.072
		y0     = 0.056
		bodyH  = 0.38
		wall   = 0.038
		lidH   = 0.066
	)
	yTop := y0 + bodyH

	// Main wheeled chest body.
	if open {
		mclrAddHollowTaperedTub(mb.shell, mb.lid, y0, yTop, wBot, dBot, wTop, dTop, wall)
	} else {
		mb.shell.addTaperedBox(0, y0, yTop, 0, wBot, dBot, wTop, dTop)
		mb.lid.addBox(mclrVec3{0, yTop - 0.012, 0}, mclrVec3{wTop + 0.012, 0.024, dTop + 0.012})
	}

	// Front stabilizer feet resting level with rear wheels at Y = 0.
	for _, sz := range []float64{-1, 1} {
		mb.rubber.addBox(mclrVec3{-wBot*0.5 + 0.055, y0 * 0.5, sz * (dBot*0.5 - 0.055)}, mclrVec3{0.058, y0, 0.058})
	}

	// Twin chunky rear wheels on a steel axle (right end +X).
	axleX := wBot*0.5 - 0.035
	axleY := wheelR
	mb.metal.addCylinder(mclrVec3{axleX, axleY, -dBot*0.5 - 0.035}, mclrVec3{axleX, axleY, dBot*0.5 + 0.035}, 0.011, 0.011, 12, true, true)
	for _, sz := range []float64{-1, 1} {
		wz0 := sz * (dBot*0.5 - 0.008)
		wz1 := sz * (dBot*0.5 + 0.044)
		// Rubber tire.
		mb.rubber.addCylinder(mclrVec3{axleX, axleY, wz0}, mclrVec3{axleX, axleY, wz1}, wheelR, wheelR, 18, true, true)
		// Metallic hubcap.
		mb.metal.addCylinder(mclrVec3{axleX, axleY, wz1 - sz*0.004}, mclrVec3{axleX, axleY, wz1 + sz*0.008}, wheelR*0.48, wheelR*0.42, 14, true, true)
	}

	// Telescoping dual-rail pull handle rising from the left end (-X).
	railX := -wTop*0.5 - 0.016
	railTopY := yTop + 0.34
	// Mounting bracket on side wall.
	mb.rubber.addBox(mclrVec3{railX + 0.010, y0 + bodyH*0.52, 0}, mclrVec3{0.026, bodyH * 0.72, 0.16})
	// Twin steel telescoping rails.
	for _, sz := range []float64{-0.058, 0.058} {
		mb.metal.addCylinder(mclrVec3{railX, y0 + 0.06, sz}, mclrVec3{railX - 0.012, railTopY, sz}, 0.010, 0.009, 10, true, true)
	}
	// Contoured black rubber cross-grip handle bar.
	mb.rubber.addCylinder(mclrVec3{railX - 0.012, railTopY, -0.072}, mclrVec3{railX - 0.012, railTopY, 0.072}, 0.016, 0.016, 12, true, true)

	// Molded side lift grips and front latch.
	mb.lid.addBox(mclrVec3{0, yTop - 0.012, dTop*0.5 + 0.012}, mclrVec3{0.068, 0.048, 0.018})
	mb.rubber.addCylinder(mclrVec3{wBot*0.5 + 0.002, y0 + 0.052, 0}, mclrVec3{wBot*0.5 + 0.024, y0 + 0.052, 0}, 0.016, 0.015, 10, true, true)

	// Hinged white lid with cup holders.
	hingeY := yTop + 0.004
	hingeZ := -dTop*0.5 - 0.008
	for _, hx := range []float64{-0.18, 0.18} {
		mb.metal.addCylinder(mclrVec3{hx - 0.03, hingeY, hingeZ}, mclrVec3{hx + 0.03, hingeY, hingeZ}, 0.010, 0.010, 10, true, true)
	}

	lidAngle := 0.0
	if open {
		lidAngle = -1.75
	}
	xf := mclrRotateXAround(mclrVec3{0, hingeY, hingeZ}, lidAngle)
	mclrAddTaperedBoxXF(mb.lid, 0, yTop, yTop+lidH, 0, wTop+0.020, dTop+0.020, wTop-0.020, dTop-0.020, xf)
	for _, cx := range []float64{-0.18, 0.18} {
		for _, cz := range []float64{-0.08, 0.08} {
			mclrAddRingXF(mb.lid, mclrVec3{cx, yTop + lidH, cz}, 0.042, 0.034, 0.009, 14, xf)
		}
	}

	if open {
		mclrPopulateIceAndDrinks(mb, rng, y0+wall, yTop-0.02, wTop-wall*2.3, dTop-wall*2.3, drinks, false, false)
	}
}

// mclrBuildCryo builds a tactical/medical cold-chain vaccine/organ cryo-transport hardcase.
func mclrBuildCryo(mb *mclrBuckets, rng *mclrRNG, open bool, drinks int) {
	const (
		w     = 0.54
		d     = 0.36
		footH = 0.018
		bodyH = 0.28
		wall  = 0.042
		lidH  = 0.082
	)
	y0 := footH
	yTop := y0 + bodyH

	// Protective rubber feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mb.rubber.addBox(mclrVec3{sx * (w*0.5 - 0.05), footH * 0.5, sz * (d*0.5 - 0.045)}, mclrVec3{0.068, footH, 0.060})
		}
	}

	// Medical hardcase shell.
	if open {
		mclrAddHollowTaperedTub(mb.shell, mb.lid, y0, yTop, w, d, w, d, wall)
	} else {
		mb.shell.addBox(mclrVec3{0, y0 + bodyH*0.5, 0}, mclrVec3{w, bodyH, d})
	}

	// Reinforced blue corner armor bumpers.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mb.lid.addBox(mclrVec3{sx * (w*0.5 + 0.004), y0 + bodyH*0.5, sz * (d*0.5 + 0.004)}, mclrVec3{0.044, bodyH + 0.008, 0.044})
		}
	}

	// Protective external structural ribs.
	for _, rx := range []float64{-0.16, 0.16} {
		mb.shell.addBox(mclrVec3{rx, y0 + bodyH*0.5, -d*0.5 - 0.008}, mclrVec3{0.026, bodyH * 0.88, 0.016})
	}

	// Front digital temperature display module (dark bezel + emissive readout screen).
	dispX := -0.095
	dispY := y0 + bodyH*0.56
	dispZ := d*0.5 + 0.008
	mb.rubber.addBox(mclrVec3{dispX, dispY, dispZ}, mclrVec3{0.145, 0.082, 0.016})
	mb.accent.addBox(mclrVec3{dispX - 0.014, dispY + 0.004, dispZ + 0.009}, mclrVec3{0.092, 0.046, 0.006})
	// Status indicator LED dots beside the screen.
	mb.accent.addCylinder(mclrVec3{dispX + 0.052, dispY + 0.016, dispZ + 0.006}, mclrVec3{dispX + 0.052, dispY + 0.016, dispZ + 0.013}, 0.007, 0.007, 10, true, true)
	mb.accent.addCylinder(mclrVec3{dispX + 0.052, dispY - 0.012, dispZ + 0.006}, mclrVec3{dispX + 0.052, dispY - 0.012, dispZ + 0.013}, 0.007, 0.007, 10, true, true)

	// Raised medical cross emblem on front-right panel.
	crossX := 0.115
	crossY := y0 + bodyH*0.56
	crossZ := d*0.5 + 0.008
	mb.lid.addBox(mclrVec3{crossX, crossY, crossZ}, mclrVec3{0.072, 0.024, 0.012})
	mb.lid.addBox(mclrVec3{crossX, crossY, crossZ}, mclrVec3{0.024, 0.072, 0.012})

	// Twin front tactical clamping latches.
	for _, lx := range []float64{-0.18, 0.18} {
		mb.rubber.addBox(mclrVec3{lx, yTop - 0.006, d*0.5 + 0.016}, mclrVec3{0.046, 0.074, 0.022})
		mb.metal.addBox(mclrVec3{lx, yTop + 0.006, d*0.5 + 0.028}, mclrVec3{0.032, 0.026, 0.008})
	}

	// Side pressure-equalization purge valve & carry handles.
	mb.metal.addCylinder(mclrVec3{w * 0.5, y0 + bodyH*0.42, 0}, mclrVec3{w*0.5 + 0.024, y0 + bodyH*0.42, 0}, 0.022, 0.018, 14, true, true)
	for _, sx := range []float64{-1, 1} {
		hx := sx * (w*0.5 + 0.014)
		hy := yTop - 0.055
		mb.rubber.addBox(mclrVec3{hx, hy, 0}, mclrVec3{0.020, 0.028, 0.12})
		mb.rubber.addCylinder(mclrVec3{hx + sx*0.022, hy - 0.038, -0.052}, mclrVec3{hx + sx*0.022, hy - 0.038, 0.052}, 0.013, 0.013, 10, true, true)
	}

	// Rear hinges.
	hingeY := yTop + 0.005
	hingeZ := -d*0.5 - 0.009
	for _, hx := range []float64{-0.16, 0.16} {
		mb.metal.addCylinder(mclrVec3{hx - 0.032, hingeY, hingeZ}, mclrVec3{hx + 0.032, hingeY, hingeZ}, 0.011, 0.011, 10, true, true)
	}

	// Pressure-sealed tactical lid with top handle and medical cross.
	lidAngle := 0.0
	if open {
		lidAngle = -1.72
	}
	xf := mclrRotateXAround(mclrVec3{0, hingeY, hingeZ}, lidAngle)

	// Rubber seal collar.
	mclrAddBoxXF(mb.rubber, mclrVec3{0, yTop + 0.006, 0}, mclrVec3{w + 0.016, 0.014, d + 0.016}, xf)
	// Blue beveled lid shell.
	mclrAddTaperedBoxXF(mb.lid, 0, yTop+0.012, yTop+lidH, 0, w+0.014, d+0.014, w-0.026, d-0.026, xf)
	// Top recessed cross badge on lid.
	mclrAddBoxXF(mb.shell, mclrVec3{0, yTop + lidH + 0.004, 0}, mclrVec3{0.095, 0.008, 0.030}, xf)
	mclrAddBoxXF(mb.shell, mclrVec3{0, yTop + lidH + 0.004, 0}, mclrVec3{0.030, 0.008, 0.095}, xf)
	// Top tactical carry handle.
	mclrAddCylinderXF(mb.rubber, mclrVec3{-0.085, yTop + lidH + 0.028, -0.095}, mclrVec3{0.085, yTop + lidH + 0.028, -0.095}, 0.014, 0.014, 10, true, true, xf)
	mclrAddBoxXF(mb.metal, mclrVec3{-0.085, yTop + lidH + 0.014, -0.095}, mclrVec3{0.018, 0.028, 0.022}, xf)
	mclrAddBoxXF(mb.metal, mclrVec3{0.085, yTop + lidH + 0.014, -0.095}, mclrVec3{0.018, 0.028, 0.022}, xf)

	if open {
		mclrPopulateIceAndDrinks(mb, rng, y0+wall, yTop-0.02, w-wall*2.2, d-wall*2.2, drinks, false, true)
	}
}

// --- Interior Ice Bed & Drinks Builders ---

func mclrPopulateIceAndDrinks(mb *mclrBuckets, rng *mclrRNG, yFloor, yIceTop, innerW, innerD float64, drinks int, bottles, cryoVials bool) {
	// Main chilled ice bed block filling lower ~68% of cavity.
	bedH := (yIceTop - yFloor) * 0.72
	if bedH < 0.04 {
		bedH = 0.04
	}
	iceSurfaceY := yFloor + bedH
	mb.ice.addBox(mclrVec3{0, yFloor + bedH*0.5, 0}, mclrVec3{innerW * 0.96, bedH, innerD * 0.96})

	// Scattered faceted ice cubes along top of ice bed.
	cubeCount := 18
	for i := 0; i < cubeCount; i++ {
		cx := (rng.float64()*2.0 - 1.0) * (innerW * 0.42)
		cz := (rng.float64()*2.0 - 1.0) * (innerD * 0.40)
		sz := 0.024 + rng.float64()*0.020
		sy := sz * (0.7 + rng.float64()*0.5)
		rotY := rng.float64() * math.Pi * 2.0
		rotX := (rng.float64()*2.0 - 1.0) * 0.35
		xf := mclrComposeXF(
			mclrRotateYAround(mclrVec3{cx, iceSurfaceY, cz}, rotY),
			mclrRotateXAround(mclrVec3{cx, iceSurfaceY, cz}, rotX),
		)
		mclrAddBoxXF(mb.ice, mclrVec3{cx, iceSurfaceY + sy*0.35, cz}, mclrVec3{sz, sy, sz * 0.9}, xf)
	}

	if drinks <= 0 {
		return
	}

	// Arrange beverage cans, bottles, or cryo vials in a neat 2-row grid with deterministic jitter.
	cols := (drinks + 1) / 2
	if cols < 1 {
		cols = 1
	}
	rows := 2
	if drinks == 1 {
		rows = 1
	}
	for i := 0; i < drinks; i++ {
		row := i % rows
		col := i / rows
		u := 0.0
		if cols > 1 {
			u = float64(col)/float64(cols-1)*2.0 - 1.0
		}
		v := 0.0
		if rows > 1 {
			v = float64(row)*2.0 - 1.0
		}
		px := u*(innerW*0.34) + (rng.float64()*2.0-1.0)*0.012
		pz := v*(innerD*0.24) + (rng.float64()*2.0-1.0)*0.010
		py := iceSurfaceY - 0.032 + rng.float64()*0.014
		tiltX := (rng.float64()*2.0 - 1.0) * 0.14
		tiltZ := (rng.float64()*2.0 - 1.0) * 0.14
		xf := mclrComposeXF(
			mclrRotateXAround(mclrVec3{px, py, pz}, tiltX),
			mclrRotateZAround(mclrVec3{px, py, pz}, tiltZ),
		)
		if cryoVials {
			mclrAddCryoVialXF(mb, mclrVec3{px, py, pz}, xf)
		} else if bottles && i%2 == 0 {
			mclrAddBottleXF(mb, mclrVec3{px, py, pz}, xf)
		} else {
			mclrAddCanXF(mb, mclrVec3{px, py, pz}, xf)
		}
	}
}

func mclrPopulateCylindricalIceAndDrinks(mb *mclrBuckets, rng *mclrRNG, yFloor, yIceTop, innerR float64, drinks int) {
	bedH := (yIceTop - yFloor) * 0.72
	if bedH < 0.05 {
		bedH = 0.05
	}
	iceSurfaceY := yFloor + bedH
	mb.ice.addCylinder(mclrVec3{0, yFloor, 0}, mclrVec3{0, iceSurfaceY, 0}, innerR*0.95, innerR*0.95, 18, true, true)

	// Ice chunks on top.
	for i := 0; i < 12; i++ {
		ang := rng.float64() * math.Pi * 2.0
		rad := math.Sqrt(rng.float64()) * innerR * 0.78
		cx := math.Cos(ang) * rad
		cz := math.Sin(ang) * rad
		sz := 0.022 + rng.float64()*0.016
		xf := mclrRotateYAround(mclrVec3{cx, iceSurfaceY, cz}, rng.float64()*math.Pi)
		mclrAddBoxXF(mb.ice, mclrVec3{cx, iceSurfaceY + sz*0.3, cz}, mclrVec3{sz, sz * 0.8, sz}, xf)
	}

	if drinks <= 0 {
		return
	}
	for i := 0; i < drinks; i++ {
		var px, pz float64
		if i == 0 && drinks%2 == 1 {
			px, pz = 0, 0
		} else {
			ringCount := drinks
			if drinks%2 == 1 {
				ringCount = drinks - 1
			}
			idx := i
			if drinks%2 == 1 {
				idx = i - 1
			}
			ang := float64(idx)*2.0*math.Pi/float64(ringCount) + rng.float64()*0.15
			rad := innerR * 0.52
			px = math.Cos(ang) * rad
			pz = math.Sin(ang) * rad
		}
		py := iceSurfaceY - 0.036 + rng.float64()*0.012
		xf := mclrRotateXAround(mclrVec3{px, py, pz}, (rng.float64()*2.0-1.0)*0.12)
		mclrAddCanXF(mb, mclrVec3{px, py, pz}, xf)
	}
}

func mclrAddCanXF(mb *mclrBuckets, base mclrVec3, xf func(mclrVec3) mclrVec3) {
	const (
		r    = 0.032
		h    = 0.115
		segs = 12
	)
	mclrAddCylinderXF(mb.drinks, base, mclrVec3{base.X, base.Y + h*0.88, base.Z}, r, r, segs, true, true, xf)
	mclrAddCylinderXF(mb.metal, mclrVec3{base.X, base.Y + h*0.88, base.Z}, mclrVec3{base.X, base.Y + h, base.Z}, r, r*0.84, segs, true, true, xf)
	// Pull-tab detail on top of can.
	mclrAddBoxXF(mb.metal, mclrVec3{base.X + 0.005, base.Y + h + 0.002, base.Z}, mclrVec3{0.016, 0.003, 0.010}, xf)
}

func mclrAddBottleXF(mb *mclrBuckets, base mclrVec3, xf func(mclrVec3) mclrVec3) {
	const (
		r    = 0.030
		h    = 0.155
		segs = 12
	)
	mclrAddCylinderXF(mb.drinks, base, mclrVec3{base.X, base.Y + h*0.56, base.Z}, r, r, segs, true, true, xf)
	mclrAddCylinderXF(mb.drinks, mclrVec3{base.X, base.Y + h*0.56, base.Z}, mclrVec3{base.X, base.Y + h*0.76, base.Z}, r, r*0.42, segs, false, false, xf)
	mclrAddCylinderXF(mb.drinks, mclrVec3{base.X, base.Y + h*0.76, base.Z}, mclrVec3{base.X, base.Y + h*0.95, base.Z}, r*0.42, r*0.40, segs, false, true, xf)
	// Metallic crown cap.
	mclrAddCylinderXF(mb.metal, mclrVec3{base.X, base.Y + h*0.95, base.Z}, mclrVec3{base.X, base.Y + h, base.Z}, r*0.46, r*0.44, segs, true, true, xf)
}

func mclrAddCryoVialXF(mb *mclrBuckets, base mclrVec3, xf func(mclrVec3) mclrVec3) {
	const (
		r    = 0.024
		h    = 0.105
		segs = 12
	)
	mclrAddCylinderXF(mb.drinks, base, mclrVec3{base.X, base.Y + h*0.78, base.Z}, r, r, segs, true, true, xf)
	mclrAddCylinderXF(mb.metal, mclrVec3{base.X, base.Y + h*0.78, base.Z}, mclrVec3{base.X, base.Y + h, base.Z}, r*0.92, r*0.92, segs, true, true, xf)
	mclrAddCylinderXF(mb.accent, mclrVec3{base.X, base.Y + h*0.38, base.Z}, mclrVec3{base.X, base.Y + h*0.52, base.Z}, r+0.001, r+0.001, segs, false, false, xf)
}

// --- Hollow Tub Helpers ---

func mclrAddHollowTaperedTub(outer, liner *mclrSubmesh, y0, y1, w0, d0, w1, d1, wall float64) {
	// Outer walls (4 sides + bottom).
	hx0, hz0 := w0*0.5, d0*0.5
	hx1, hz1 := w1*0.5, d1*0.5
	b00 := mclrVec3{-hx0, y0, -hz0}
	b10 := mclrVec3{hx0, y0, -hz0}
	b11 := mclrVec3{hx0, y0, hz0}
	b01 := mclrVec3{-hx0, y0, hz0}
	t00 := mclrVec3{-hx1, y1, -hz1}
	t10 := mclrVec3{hx1, y1, -hz1}
	t11 := mclrVec3{hx1, y1, hz1}
	t01 := mclrVec3{-hx1, y1, hz1}

	outer.addQuad(b01, b11, t11, t01) // front (+Z)
	outer.addQuad(b10, b00, t00, t10) // back (-Z)
	outer.addQuad(b11, b10, t10, t11) // right (+X)
	outer.addQuad(b00, b01, t01, t00) // left (-X)
	outer.addQuad(b00, b10, b11, b01) // bottom (-Y)

	// Inner cavity liner (4 inner walls + floor + top rim).
	ihx0, ihz0 := math.Max(0.02, hx0-wall), math.Max(0.02, hz0-wall)
	ihx1, ihz1 := math.Max(0.02, hx1-wall), math.Max(0.02, hz1-wall)
	iy0 := y0 + wall
	ib00 := mclrVec3{-ihx0, iy0, -ihz0}
	ib10 := mclrVec3{ihx0, iy0, -ihz0}
	ib11 := mclrVec3{ihx0, iy0, ihz0}
	ib01 := mclrVec3{-ihx0, iy0, ihz0}
	it00 := mclrVec3{-ihx1, y1, -ihz1}
	it10 := mclrVec3{ihx1, y1, -ihz1}
	it11 := mclrVec3{ihx1, y1, ihz1}
	it01 := mclrVec3{-ihx1, y1, ihz1}

	// Inner walls face inward.
	liner.addQuad(ib11, ib01, it01, it11) // inner front (-Z)
	liner.addQuad(ib00, ib10, it10, it00) // inner back (+Z)
	liner.addQuad(ib10, ib11, it11, it10) // inner right (-X)
	liner.addQuad(ib01, ib00, it00, it01) // inner left (+X)
	liner.addQuad(ib01, ib11, ib10, ib00) // inner floor (+Y)

	// Top rim connecting outer top to inner top (+Y).
	liner.addQuad(t01, t11, it11, it01) // front rim
	liner.addQuad(t10, t00, it00, it10) // back rim
	liner.addQuad(t11, t10, it10, it11) // right rim
	liner.addQuad(t00, t01, it01, it00) // left rim
}

func mclrAddHollowCylinder(outer, liner *mclrSubmesh, y0, y1, r0, r1, wall float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	ir0 := math.Max(0.02, r0-wall)
	ir1 := math.Max(0.02, r1-wall)
	iy0 := y0 + wall

	// Outer shell (bottom cap + sides).
	outer.addCylinder(mclrVec3{0, y0, 0}, mclrVec3{0, y1, 0}, r0, r1, segs, true, false)

	// Inner floor disk facing +Y.
	center := mclrVec3{0, iy0, 0}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Inner floor (+Y).
		p0 := mclrVec3{c0 * ir0, iy0, s0 * ir0}
		p1 := mclrVec3{c1 * ir0, iy0, s1 * ir0}
		liner.addTri(center, p1, p0, [2]float32{0.5, 0.5}, [2]float32{1, 0}, [2]float32{0, 0})

		// Inner cylindrical wall facing inward.
		q0 := mclrVec3{c0 * ir1, y1, s0 * ir1}
		q1 := mclrVec3{c1 * ir1, y1, s1 * ir1}
		liner.addQuad(p0, p1, q1, q0)

		// Top rim ring facing +Y.
		o0 := mclrVec3{c0 * r1, y1, s0 * r1}
		o1 := mclrVec3{c1 * r1, y1, s1 * r1}
		liner.addQuad(o1, o0, q0, q1)
	}
}

// --- Core Vector, Transform & Submesh Primitives ---

type mclrVec3 struct {
	X, Y, Z float64
}

func (v mclrVec3) add(o mclrVec3) mclrVec3 { return mclrVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }
func (v mclrVec3) sub(o mclrVec3) mclrVec3 { return mclrVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }
func (v mclrVec3) scale(s float64) mclrVec3 {
	return mclrVec3{v.X * s, v.Y * s, v.Z * s}
}
func (v mclrVec3) cross(o mclrVec3) mclrVec3 {
	return mclrVec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}
func (v mclrVec3) len() float64 {
	return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
}
func (v mclrVec3) norm() mclrVec3 {
	l := v.len()
	if l <= 1e-12 {
		return mclrVec3{0, 1, 0}
	}
	return mclrVec3{v.X / l, v.Y / l, v.Z / l}
}

func mclrRotateXAround(pivot mclrVec3, rad float64) func(mclrVec3) mclrVec3 {
	if math.Abs(rad) < 1e-12 {
		return func(p mclrVec3) mclrVec3 { return p }
	}
	c, s := math.Cos(rad), math.Sin(rad)
	return func(p mclrVec3) mclrVec3 {
		dy := p.Y - pivot.Y
		dz := p.Z - pivot.Z
		return mclrVec3{
			X: p.X,
			Y: pivot.Y + dy*c - dz*s,
			Z: pivot.Z + dy*s + dz*c,
		}
	}
}

func mclrRotateYAround(pivot mclrVec3, rad float64) func(mclrVec3) mclrVec3 {
	if math.Abs(rad) < 1e-12 {
		return func(p mclrVec3) mclrVec3 { return p }
	}
	c, s := math.Cos(rad), math.Sin(rad)
	return func(p mclrVec3) mclrVec3 {
		dx := p.X - pivot.X
		dz := p.Z - pivot.Z
		return mclrVec3{
			X: pivot.X + dx*c + dz*s,
			Y: p.Y,
			Z: pivot.Z - dx*s + dz*c,
		}
	}
}

func mclrRotateZAround(pivot mclrVec3, rad float64) func(mclrVec3) mclrVec3 {
	if math.Abs(rad) < 1e-12 {
		return func(p mclrVec3) mclrVec3 { return p }
	}
	c, s := math.Cos(rad), math.Sin(rad)
	return func(p mclrVec3) mclrVec3 {
		dx := p.X - pivot.X
		dy := p.Y - pivot.Y
		return mclrVec3{
			X: pivot.X + dx*c - dy*s,
			Y: pivot.Y + dx*s + dy*c,
			Z: p.Z,
		}
	}
}

func mclrComposeXF(a, b func(mclrVec3) mclrVec3) func(mclrVec3) mclrVec3 {
	return func(p mclrVec3) mclrVec3 {
		return b(a(p))
	}
}

type mclrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mclrSubmesh) addTri(a, b, c mclrVec3, uvA, uvB, uvC [2]float32) {
	n := b.sub(a).cross(c.sub(a))
	if n.len() <= 1e-12 {
		return
	}
	n = n.norm()
	base := uint32(len(s.positions))
	nf := math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a.X), Y: float32(a.Y), Z: float32(a.Z)},
		math3d.Vec3{X: float32(b.X), Y: float32(b.Y), Z: float32(b.Z)},
		math3d.Vec3{X: float32(c.X), Y: float32(c.Y), Z: float32(c.Z)},
	)
	s.normals = append(s.normals, nf, nf, nf)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: uvA[0], Y: uvA[1]},
		math3d.Vec2{X: uvB[0], Y: uvB[1]},
		math3d.Vec2{X: uvC[0], Y: uvC[1]},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mclrSubmesh) addQuad(a, b, c, d mclrVec3) {
	s.addTri(a, b, c, [2]float32{0, 0}, [2]float32{1, 0}, [2]float32{1, 1})
	s.addTri(a, c, d, [2]float32{0, 0}, [2]float32{1, 1}, [2]float32{0, 1})
}

func (s *mclrSubmesh) addBox(center, size mclrVec3) {
	mclrAddBoxXF(s, center, size, nil)
}

func mclrAddBoxXF(s *mclrSubmesh, center, size mclrVec3, xf func(mclrVec3) mclrVec3) {
	hx, hy, hz := size.X*0.5, size.Y*0.5, size.Z*0.5
	x0, x1 := center.X-hx, center.X+hx
	y0, y1 := center.Y-hy, center.Y+hy
	z0, z1 := center.Z-hz, center.Z+hz
	pts := [8]mclrVec3{
		{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1},
		{x0, y1, z0}, {x1, y1, z0}, {x1, y1, z1}, {x0, y1, z1},
	}
	if xf != nil {
		for i := range pts {
			pts[i] = xf(pts[i])
		}
	}
	s.addQuad(pts[3], pts[2], pts[6], pts[7]) // +Z
	s.addQuad(pts[1], pts[0], pts[4], pts[5]) // -Z
	s.addQuad(pts[2], pts[1], pts[5], pts[6]) // +X
	s.addQuad(pts[0], pts[3], pts[7], pts[4]) // -X
	s.addQuad(pts[7], pts[6], pts[5], pts[4]) // +Y
	s.addQuad(pts[0], pts[1], pts[2], pts[3]) // -Y
}

func (s *mclrSubmesh) addTaperedBox(cx, y0, y1, cz, w0, d0, w1, d1 float64) {
	mclrAddTaperedBoxXF(s, cx, y0, y1, cz, w0, d0, w1, d1, nil)
}

func mclrAddTaperedBoxXF(s *mclrSubmesh, cx, y0, y1, cz, w0, d0, w1, d1 float64, xf func(mclrVec3) mclrVec3) {
	hx0, hz0 := w0*0.5, d0*0.5
	hx1, hz1 := w1*0.5, d1*0.5
	pts := [8]mclrVec3{
		{cx - hx0, y0, cz - hz0}, {cx + hx0, y0, cz - hz0}, {cx + hx0, y0, cz + hz0}, {cx - hx0, y0, cz + hz0},
		{cx - hx1, y1, cz - hz1}, {cx + hx1, y1, cz - hz1}, {cx + hx1, y1, cz + hz1}, {cx - hx1, y1, cz + hz1},
	}
	if xf != nil {
		for i := range pts {
			pts[i] = xf(pts[i])
		}
	}
	s.addQuad(pts[3], pts[2], pts[6], pts[7]) // +Z
	s.addQuad(pts[1], pts[0], pts[4], pts[5]) // -Z
	s.addQuad(pts[2], pts[1], pts[5], pts[6]) // +X
	s.addQuad(pts[0], pts[3], pts[7], pts[4]) // -X
	s.addQuad(pts[7], pts[6], pts[5], pts[4]) // +Y
	s.addQuad(pts[0], pts[1], pts[2], pts[3]) // -Y
}

func (s *mclrSubmesh) addCylinder(p0, p1 mclrVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	mclrAddCylinderXF(s, p0, p1, r0, r1, segs, cap0, cap1, nil)
}

func mclrAddCylinderXF(s *mclrSubmesh, p0, p1 mclrVec3, r0, r1 float64, segs int, cap0, cap1 bool, xf func(mclrVec3) mclrVec3) {
	axis := p1.sub(p0)
	if axis.len() <= 1e-12 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	w := axis.norm()
	ref := mclrVec3{0, 1, 0}
	if math.Abs(w.Y) > 0.9 {
		ref = mclrVec3{1, 0, 0}
	}
	u := ref.cross(w).norm()
	v := w.cross(u).norm()

	apply := func(p mclrVec3) mclrVec3 {
		if xf != nil {
			return xf(p)
		}
		return p
	}
	cp0 := apply(p0)
	cp1 := apply(p1)

	ring0 := make([]mclrVec3, segs)
	ring1 := make([]mclrVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := u.scale(ca).add(v.scale(sa))
		ring0[i] = apply(p0.add(dir.scale(r0)))
		ring1[i] = apply(p1.add(dir.scale(r1)))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		// Outward winding around axis p0 -> p1.
		s.addQuad(ring0[j], ring0[i], ring1[i], ring1[j])
		if cap0 && r0 > 1e-9 {
			s.addTri(cp0, ring0[i], ring0[j], [2]float32{0.5, 0.5}, [2]float32{1, 0}, [2]float32{0, 0})
		}
		if cap1 && r1 > 1e-9 {
			s.addTri(cp1, ring1[j], ring1[i], [2]float32{0.5, 0.5}, [2]float32{1, 0}, [2]float32{0, 0})
		}
	}
}

func mclrAddRingXF(s *mclrSubmesh, baseCenter mclrVec3, rOut, rIn, h float64, segs int, xf func(mclrVec3) mclrVec3) {
	if segs < 8 {
		segs = 8
	}
	apply := func(p mclrVec3) mclrVec3 {
		if xf != nil {
			return xf(p)
		}
		return p
	}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ob0 := apply(mclrVec3{baseCenter.X + c0*rOut, baseCenter.Y, baseCenter.Z + s0*rOut})
		ob1 := apply(mclrVec3{baseCenter.X + c1*rOut, baseCenter.Y, baseCenter.Z + s1*rOut})
		ot0 := apply(mclrVec3{baseCenter.X + c0*rOut, baseCenter.Y + h, baseCenter.Z + s0*rOut})
		ot1 := apply(mclrVec3{baseCenter.X + c1*rOut, baseCenter.Y + h, baseCenter.Z + s1*rOut})

		ib0 := apply(mclrVec3{baseCenter.X + c0*rIn, baseCenter.Y, baseCenter.Z + s0*rIn})
		ib1 := apply(mclrVec3{baseCenter.X + c1*rIn, baseCenter.Y, baseCenter.Z + s1*rIn})
		it0 := apply(mclrVec3{baseCenter.X + c0*rIn, baseCenter.Y + h, baseCenter.Z + s0*rIn})
		it1 := apply(mclrVec3{baseCenter.X + c1*rIn, baseCenter.Y + h, baseCenter.Z + s1*rIn})

		// Outer wall.
		s.addQuad(ob1, ob0, ot0, ot1)
		// Inner wall.
		s.addQuad(ib0, ib1, it1, it0)
		// Top ring.
		s.addQuad(ot1, ot0, it0, it1)
	}
}

// --- Math, Color, RNG & Atomic File Helpers ---

func mclrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mclrSRGBLinear(r, g, b float64) [3]float64 {
	return [3]float64{mclrSRGBToLinear(r), mclrSRGBToLinear(g), mclrSRGBToLinear(b)}
}

func mclrSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mclrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mclrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mclrCleanZero(v[0]), mclrCleanZero(v[1]), mclrCleanZero(v[2])}
}

type mclrRNG struct {
	state uint64
}

func mclrNewRNG(seed int64) *mclrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mclrRNG{state: s}
}

func (r *mclrRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mclrRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mclrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcooler-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
