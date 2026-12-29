package meshi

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

var MeshivstandCommand = &clikit.Command{
	Name:    "meshivstand",
	Summary: "Generate procedural hospital IV drip stand, ICU infusion tower, blood-transfusion pole, field tripod, vintage, and sci-fi bio-infusion GLBs",
	Define:  mivsDefine,
}

const (
	mivsPresetHospital = "hospital"
	mivsPresetICU      = "icu"
	mivsPresetBlood    = "blood"
	mivsPresetField    = "field"
	mivsPresetVintage  = "vintage"
	mivsPresetSciFi    = "scifi"

	mivsFinishChrome   = "chrome"
	mivsFinishClinical = "clinical"
	mivsFinishOlive    = "olive"
	mivsFinishRusted   = "rusted"
	mivsFinishSciFi    = "scifi"

	mivsMinScale = 0.1
	mivsMaxScale = 10.0
	mivsMinBags  = 1
	mivsMaxBags  = 4
	mivsMinPumps = 0
	mivsMaxPumps = 3
)

type mivsOptions struct {
	Preset string
	Scale  float64
	Bags   int
	Pumps  int
	Lit    bool
	Finish string
	Seed   int64
}

type mivsReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Bags      int        `json:"bags"`
	Pumps     int        `json:"pumps"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mivsResult struct {
	clikit.Result
	mivsReport
}

type mivsPresetSpec struct {
	defaultBags    int
	defaultPumps   int
	defaultFinish  string
	poleHeight     float64
	baseRadius     float64
	hookCount      int
	fluidRGB       [3]float64
	fluidAlpha     float32
	fluidEmissive  float32
	bagRGB         [3]float64
	bagAlpha       float32
	screenRGB      [3]float64
	screenEmissive float32
}

func mivsSpecForPreset(preset string) mivsPresetSpec {
	switch preset {
	case mivsPresetICU:
		return mivsPresetSpec{
			defaultBags:    4,
			defaultPumps:   3,
			defaultFinish:  mivsFinishClinical,
			poleHeight:     2.08,
			baseRadius:     0.32,
			hookCount:      4,
			fluidRGB:       [3]float64{0.62, 0.88, 0.96},
			fluidAlpha:     0.72,
			fluidEmissive:  0.0,
			bagRGB:         [3]float64{0.86, 0.93, 0.96},
			bagAlpha:       0.46,
			screenRGB:      [3]float64{0.18, 0.88, 0.62},
			screenEmissive: 1.55,
		}
	case mivsPresetBlood:
		return mivsPresetSpec{
			defaultBags:    2,
			defaultPumps:   1,
			defaultFinish:  mivsFinishChrome,
			poleHeight:     1.98,
			baseRadius:     0.29,
			hookCount:      4,
			fluidRGB:       [3]float64{0.46, 0.025, 0.035},
			fluidAlpha:     0.92,
			fluidEmissive:  0.0,
			bagRGB:         [3]float64{0.88, 0.78, 0.78},
			bagAlpha:       0.48,
			screenRGB:      [3]float64{0.92, 0.36, 0.16},
			screenEmissive: 1.4,
		}
	case mivsPresetField:
		return mivsPresetSpec{
			defaultBags:    1,
			defaultPumps:   0,
			defaultFinish:  mivsFinishOlive,
			poleHeight:     1.86,
			baseRadius:     0.34,
			hookCount:      2,
			fluidRGB:       [3]float64{0.84, 0.62, 0.24},
			fluidAlpha:     0.80,
			fluidEmissive:  0.0,
			bagRGB:         [3]float64{0.80, 0.82, 0.74},
			bagAlpha:       0.44,
			screenRGB:      [3]float64{0.58, 0.85, 0.24},
			screenEmissive: 1.2,
		}
	case mivsPresetVintage:
		return mivsPresetSpec{
			defaultBags:    2,
			defaultPumps:   0,
			defaultFinish:  mivsFinishClinical,
			poleHeight:     1.92,
			baseRadius:     0.28,
			hookCount:      2,
			fluidRGB:       [3]float64{0.76, 0.88, 0.82},
			fluidAlpha:     0.68,
			fluidEmissive:  0.0,
			bagRGB:         [3]float64{0.78, 0.89, 0.84},
			bagAlpha:       0.42,
			screenRGB:      [3]float64{0.88, 0.68, 0.26},
			screenEmissive: 1.1,
		}
	case mivsPresetSciFi:
		return mivsPresetSpec{
			defaultBags:    2,
			defaultPumps:   1,
			defaultFinish:  mivsFinishSciFi,
			poleHeight:     2.06,
			baseRadius:     0.31,
			hookCount:      4,
			fluidRGB:       [3]float64{0.10, 0.78, 0.98},
			fluidAlpha:     0.86,
			fluidEmissive:  1.65,
			bagRGB:         [3]float64{0.72, 0.92, 0.98},
			bagAlpha:       0.38,
			screenRGB:      [3]float64{0.12, 0.86, 0.98},
			screenEmissive: 1.85,
		}
	default: // mivsPresetHospital
		return mivsPresetSpec{
			defaultBags:    2,
			defaultPumps:   1,
			defaultFinish:  mivsFinishChrome,
			poleHeight:     1.98,
			baseRadius:     0.29,
			hookCount:      4,
			fluidRGB:       [3]float64{0.72, 0.86, 0.92},
			fluidAlpha:     0.66,
			fluidEmissive:  0.0,
			bagRGB:         [3]float64{0.88, 0.93, 0.95},
			bagAlpha:       0.44,
			screenRGB:      [3]float64{0.16, 0.86, 0.56},
			screenEmissive: 1.45,
		}
	}
}

type mivsFinishPalette struct {
	metalRGB     [3]float64
	metalRough   float32
	metalMetal   float32
	housingRGB   [3]float64
	housingRough float32
	housingMetal float32
	rubberRGB    [3]float64
	rubberRough  float32
	accentRGB    [3]float64
	accentRough  float32
	accentMetal  float32
}

func mivsPaletteForFinish(finish string) mivsFinishPalette {
	switch finish {
	case mivsFinishClinical:
		return mivsFinishPalette{
			metalRGB:     [3]float64{0.76, 0.79, 0.81},
			metalRough:   0.26,
			metalMetal:   0.86,
			housingRGB:   [3]float64{0.89, 0.91, 0.92},
			housingRough: 0.34,
			housingMetal: 0.04,
			rubberRGB:    [3]float64{0.08, 0.09, 0.10},
			rubberRough:  0.82,
			accentRGB:    [3]float64{0.18, 0.38, 0.52},
			accentRough:  0.42,
			accentMetal:  0.12,
		}
	case mivsFinishOlive:
		return mivsFinishPalette{
			metalRGB:     [3]float64{0.22, 0.25, 0.17},
			metalRough:   0.56,
			metalMetal:   0.52,
			housingRGB:   [3]float64{0.28, 0.31, 0.21},
			housingRough: 0.64,
			housingMetal: 0.12,
			rubberRGB:    [3]float64{0.07, 0.07, 0.06},
			rubberRough:  0.88,
			accentRGB:    [3]float64{0.46, 0.40, 0.22},
			accentRough:  0.48,
			accentMetal:  0.55,
		}
	case mivsFinishRusted:
		return mivsFinishPalette{
			metalRGB:     [3]float64{0.34, 0.22, 0.16},
			metalRough:   0.78,
			metalMetal:   0.46,
			housingRGB:   [3]float64{0.58, 0.54, 0.46},
			housingRough: 0.74,
			housingMetal: 0.08,
			rubberRGB:    [3]float64{0.10, 0.09, 0.08},
			rubberRough:  0.90,
			accentRGB:    [3]float64{0.26, 0.14, 0.09},
			accentRough:  0.84,
			accentMetal:  0.34,
		}
	case mivsFinishSciFi:
		return mivsFinishPalette{
			metalRGB:     [3]float64{0.68, 0.74, 0.80},
			metalRough:   0.22,
			metalMetal:   0.88,
			housingRGB:   [3]float64{0.90, 0.94, 0.97},
			housingRough: 0.20,
			housingMetal: 0.14,
			rubberRGB:    [3]float64{0.09, 0.11, 0.14},
			rubberRough:  0.72,
			accentRGB:    [3]float64{0.14, 0.20, 0.28},
			accentRough:  0.32,
			accentMetal:  0.65,
		}
	default: // mivsFinishChrome
		return mivsFinishPalette{
			metalRGB:     [3]float64{0.84, 0.86, 0.88},
			metalRough:   0.14,
			metalMetal:   0.96,
			housingRGB:   [3]float64{0.91, 0.92, 0.93},
			housingRough: 0.36,
			housingMetal: 0.02,
			rubberRGB:    [3]float64{0.06, 0.06, 0.07},
			rubberRough:  0.84,
			accentRGB:    [3]float64{0.16, 0.22, 0.28},
			accentRough:  0.40,
			accentMetal:  0.22,
		}
	}
}

func mivsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		bags    int
		pumps   int
		lit     bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mivsPresetHospital, "IV stand `style`: hospital, icu, blood, field, vintage, or scifi")
	fs.Float64Var(&scale, "scale", 1.0, "uniform `scale` multiplier (0.1..10.0)")
	fs.IntVar(&bags, "bags", 2, "hanging IV drip bags or bottles `count` (1..4; defaults to style count if omitted)")
	fs.IntVar(&pumps, "pumps", 1, "pole-mounted digital infusion pumps `count` (0..3; defaults to style count if omitted)")
	fs.BoolVar(&lit, "lit", true, "include emissive pump LCD screens and glowing scifi vials")
	fs.StringVar(&finish, "finish", "", "surface `finish`: chrome, clinical, olive, rusted, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for subtle bag and tubing variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ivstand takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ivstand needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		switch presetNorm {
		case mivsPresetHospital, mivsPresetICU, mivsPresetBlood, mivsPresetField, mivsPresetVintage, mivsPresetSciFi:
		default:
			return clikit.Usagef("-style must be hospital, icu, blood, field, vintage, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mivsMinScale || scale > mivsMaxScale {
			return clikit.Usagef("-scale must be finite in [%.1f, %.1f], got %v", mivsMinScale, mivsMaxScale, scale)
		}

		setFlags := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		spec := mivsSpecForPreset(presetNorm)
		resolvedBags := spec.defaultBags
		if setFlags["bags"] {
			if bags < mivsMinBags || bags > mivsMaxBags {
				return clikit.Usagef("-bags must be in [%d, %d], got %d", mivsMinBags, mivsMaxBags, bags)
			}
			resolvedBags = bags
		}

		resolvedPumps := spec.defaultPumps
		if setFlags["pumps"] {
			if pumps < mivsMinPumps || pumps > mivsMaxPumps {
				return clikit.Usagef("-pumps must be in [%d, %d], got %d", mivsMinPumps, mivsMaxPumps, pumps)
			}
			resolvedPumps = pumps
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm == "" {
			finishNorm = spec.defaultFinish
		} else {
			switch finishNorm {
			case mivsFinishChrome, mivsFinishClinical, mivsFinishOlive, mivsFinishRusted, mivsFinishSciFi:
			default:
				return clikit.Usagef("-finish must be chrome, clinical, olive, rusted, or scifi, got %q", finish)
			}
		}

		opts := mivsOptions{
			Preset: presetNorm,
			Scale:  scale,
			Bags:   resolvedBags,
			Pumps:  resolvedPumps,
			Lit:    lit,
			Finish: finishNorm,
			Seed:   seed,
		}

		rep, err := mivsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mivsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshivstand"},
			mivsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, bags=%d, pumps=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Bags, rep.Pumps, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mivsBuckets struct {
	metal   *mivsSubmesh
	rubber  *mivsSubmesh
	housing *mivsSubmesh
	bag     *mivsSubmesh
	fluid   *mivsSubmesh
	screen  *mivsSubmesh
	accent  *mivsSubmesh
}

func mivsBuild(opts mivsOptions) (*scenemodel.Built, mivsReport, error) {
	spec := mivsSpecForPreset(opts.Preset)
	pal := mivsPaletteForFinish(opts.Finish)

	b := &mivsBuckets{
		metal:   &mivsSubmesh{},
		rubber:  &mivsSubmesh{},
		housing: &mivsSubmesh{},
		bag:     &mivsSubmesh{},
		fluid:   &mivsSubmesh{},
		screen:  &mivsSubmesh{},
		accent:  &mivsSubmesh{},
	}
	rng := mivsNewRNG(opts.Seed)

	// 1. Base assembly (casters / tripod / vintage cast-iron / scifi pedestal).
	var poleBaseY float64
	switch opts.Preset {
	case mivsPresetField:
		poleBaseY = mivsBuildFieldTripodBase(b, spec, rng)
	case mivsPresetVintage:
		poleBaseY = mivsBuildVintageTripodBase(b, spec)
	case mivsPresetSciFi:
		poleBaseY = mivsBuildSciFiPedestalBase(b, spec, opts.Lit)
	default:
		poleBaseY = mivsBuildFiveStarCasterBase(b, spec, opts.Preset == mivsPresetICU, rng)
	}

	// 2. Telescopic vertical pole, collar, grab handle, and optional utility basket.
	topY := spec.poleHeight
	if opts.Preset == mivsPresetSciFi {
		mivsBuildSciFiSpine(b, poleBaseY, topY, opts.Lit)
	} else {
		mivsBuildTelescopicPole(b, opts.Preset, poleBaseY, topY)
	}

	// 3. Top crown hub and curved ram's-horn hooks / magnetic docking arms.
	hookTips := mivsBuildTopHooks(b, opts.Preset, topY, spec.hookCount, opts.Bags, opts.Lit)

	// 4. Pole-mounted infusion pumps, ICU vitals monitor, blood warming box, or scifi hologram.
	pumpAnchors := mivsBuildPumpsAndElectronics(b, opts.Preset, opts.Pumps, opts.Lit, topY)

	// 5. Hanging IV bags / inverted glass bottles / scifi nanite cartridges, drip chambers, and tubing.
	mivsBuildBagsAndTubing(b, opts.Preset, opts.Bags, hookTips, pumpAnchors, rng)

	// 6. Apply uniform scale and ground cleanly onto Y = 0.
	allSubs := []*mivsSubmesh{b.metal, b.rubber, b.housing, b.bag, b.fluid, b.screen, b.accent}
	scale32 := float32(opts.Scale)
	minY := math.Inf(1)
	for _, sm := range allSubs {
		for i := range sm.positions {
			sm.positions[i].X *= scale32
			sm.positions[i].Y *= scale32
			sm.positions[i].Z *= scale32
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	// 7. Assemble multi-material PBR slots.
	type mivsSlot struct {
		name        string
		sub         *mivsSubmesh
		color       [3]float64
		alpha       float32
		alphaMode   render3d.AlphaMode
		doubleSided bool
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
	}

	fluidEm := math3d.Vec3{}
	if opts.Lit && spec.fluidEmissive > 0 {
		fluidEm = math3d.Vec3{
			X: float32(spec.fluidRGB[0]) * spec.fluidEmissive,
			Y: float32(spec.fluidRGB[1]) * spec.fluidEmissive,
			Z: float32(spec.fluidRGB[2]) * spec.fluidEmissive,
		}
	}

	screenColor := [3]float64{0.05, 0.07, 0.09}
	screenEm := math3d.Vec3{}
	if opts.Lit {
		screenColor = spec.screenRGB
		screenEm = math3d.Vec3{
			X: float32(spec.screenRGB[0]) * spec.screenEmissive,
			Y: float32(spec.screenRGB[1]) * spec.screenEmissive,
			Z: float32(spec.screenRGB[2]) * spec.screenEmissive,
		}
	}

	slots := []mivsSlot{
		{
			name:      "ivstand_metal",
			sub:       b.metal,
			color:     pal.metalRGB,
			alpha:     1.0,
			roughness: pal.metalRough,
			metallic:  pal.metalMetal,
		},
		{
			name:      "ivstand_rubber",
			sub:       b.rubber,
			color:     pal.rubberRGB,
			alpha:     1.0,
			roughness: pal.rubberRough,
			metallic:  0.02,
		},
		{
			name:      "ivstand_housing",
			sub:       b.housing,
			color:     pal.housingRGB,
			alpha:     1.0,
			roughness: pal.housingRough,
			metallic:  pal.housingMetal,
		},
		{
			name:        "ivstand_bag",
			sub:         b.bag,
			color:       spec.bagRGB,
			alpha:       spec.bagAlpha,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
			roughness:   0.14,
			metallic:    0.0,
		},
		{
			name:        "ivstand_fluid",
			sub:         b.fluid,
			color:       spec.fluidRGB,
			alpha:       spec.fluidAlpha,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: false,
			roughness:   0.12,
			metallic:    0.0,
			emissive:    fluidEm,
		},
		{
			name:      "ivstand_screen",
			sub:       b.screen,
			color:     screenColor,
			alpha:     1.0,
			roughness: 0.16,
			metallic:  0.04,
			emissive:  screenEm,
		},
		{
			name:      "ivstand_accent",
			sub:       b.accent,
			color:     pal.accentRGB,
			alpha:     1.0,
			roughness: pal.accentRough,
			metallic:  pal.accentMetal,
		},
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
				W: sl.alpha,
			},
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
			AlphaMode:   sl.alphaMode,
			DoubleSided: sl.doubleSided || sl.name == "ivstand_housing",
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
	node := scene3d.NewNode("ivstand")
	if err := root.AddChild(node); err != nil {
		return nil, mivsReport{}, fmt.Errorf("gen mesh ivstand: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ivstand": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ivstand",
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

	rep := mivsReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Bags:      opts.Bags,
		Pumps:     opts.Pumps,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mivsCleanVec3(bMin),
		BoundsMax: mivsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mivsWriteGLB(outPath string, opts mivsOptions) (mivsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mivsReport{}, errors.New("gen mesh ivstand: output path is required")
	}
	built, rep, err := mivsBuild(opts)
	if err != nil {
		return mivsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mivsReport{}, fmt.Errorf("gen mesh ivstand: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mivsReport{}, fmt.Errorf("gen mesh ivstand: mkdir: %w", err)
	}
	if err := mivsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mivsReport{}, fmt.Errorf("gen mesh ivstand: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Base builders ---

// mivsBuildFiveStarCasterBase builds a classic 5-spoke hospital/ICU/blood rolling base with swivel casters.
func mivsBuildFiveStarCasterBase(b *mivsBuckets, spec mivsPresetSpec, heavyICU bool, rng *mivsRNG) float64 {
	wheelR := 0.026
	if heavyICU {
		wheelR = 0.032
	}
	casterTopY := wheelR*2.0 + 0.024
	hubBottomY := casterTopY + 0.015
	hubTopY := hubBottomY + 0.068
	if heavyICU {
		hubTopY += 0.028
	}

	// Central cast hub with flanged base and top pole socket.
	hubProfile := [][2]float64{
		{0.001, hubBottomY},
		{0.052, hubBottomY},
		{0.058, hubBottomY + 0.014},
		{0.048, hubTopY - 0.018},
		{0.032, hubTopY},
		{0.024, hubTopY + 0.022},
		{0.001, hubTopY + 0.022},
	}
	if heavyICU {
		hubProfile = [][2]float64{
			{0.001, hubBottomY},
			{0.078, hubBottomY},
			{0.088, hubBottomY + 0.020},
			{0.072, hubTopY - 0.016},
			{0.044, hubTopY},
			{0.030, hubTopY + 0.028},
			{0.001, hubTopY + 0.028},
		}
	}
	mivsAddLathe(b.metal, hubProfile, 16)

	// 5 radiating arched spokes with twin-wheel swivel casters.
	const spokes = 5
	for i := 0; i < spokes; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(spokes))
		ca, sa := math.Cos(ang), math.Sin(ang)
		tipR := spec.baseRadius
		spokePts := []mivsVec3{
			{ca * 0.036, hubBottomY + 0.032, sa * 0.036},
			{ca * (tipR * 0.36), hubBottomY + 0.030, sa * (tipR * 0.36)},
			{ca * (tipR * 0.72), casterTopY + 0.020, sa * (tipR * 0.72)},
			{ca * tipR, casterTopY + 0.008, sa * tipR},
		}
		spokeR := 0.014
		if heavyICU {
			spokeR = 0.018
		}
		mivsAddTube(b.metal, spokePts, spokeR, 10, true)

		// Caster socket cap at spoke tip.
		mivsAddCylinder(b.metal,
			mivsVec3{ca * tipR, casterTopY - 0.008, sa * tipR},
			mivsVec3{ca * tipR, casterTopY + 0.022, sa * tipR},
			0.017, 0.016, 10, true, true)
		// Rubber wall bumper ring on caster tip.
		mivsAddCylinder(b.rubber,
			mivsVec3{ca * tipR, casterTopY + 0.002, sa * tipR},
			mivsVec3{ca * tipR, casterTopY + 0.014, sa * tipR},
			0.022, 0.022, 10, true, true)

		// Swivel caster fork & twin rubber wheels with slight deterministic swivel angle.
		swivel := ang + (rng.float64()-0.5)*0.55
		mivsAddSwivelCaster(b, mivsVec3{ca * tipR, 0, sa * tipR}, wheelR, casterTopY, swivel)
	}

	// ICU heavy-duty base adds a protective perimeter bumper ring and lower battery/UPS module.
	if heavyICU {
		ringPts := make([]mivsVec3, 0, 21)
		ringR := spec.baseRadius * 0.84
		ringY := casterTopY + 0.024
		for i := 0; i <= 20; i++ {
			a := float64(i) * (2.0 * math.Pi / 20.0)
			ringPts = append(ringPts, mivsVec3{math.Cos(a) * ringR, ringY, math.Sin(a) * ringR})
		}
		mivsAddTube(b.rubber, ringPts, 0.011, 8, false)
		// Lower counterweight / battery pack cylinder.
		mivsAddCylinder(b.housing,
			mivsVec3{0, hubTopY + 0.02, 0},
			mivsVec3{0, hubTopY + 0.14, 0},
			0.072, 0.064, 16, true, true)
		mivsAddCylinder(b.accent,
			mivsVec3{0, hubTopY + 0.14, 0},
			mivsVec3{0, hubTopY + 0.156, 0},
			0.065, 0.042, 16, true, true)
		return hubTopY + 0.15
	}

	return hubTopY + 0.015
}

func mivsAddSwivelCaster(b *mivsBuckets, groundPos mivsVec3, wheelR, topY, swivelAng float64) {
	// Vertical swivel stem.
	mivsAddCylinder(b.metal,
		mivsVec3{groundPos.x, wheelR + 0.012, groundPos.z},
		mivsVec3{groundPos.x, topY, groundPos.z},
		0.006, 0.006, 8, true, true)

	// Trail offset behind the swivel axis.
	trail := wheelR * 0.42
	fx, fz := math.Cos(swivelAng), math.Sin(swivelAng)
	rx, rz := -fz, fx
	cx := groundPos.x - fx*trail
	cz := groundPos.z - fz*trail

	// Fork hood connecting stem to axle.
	mivsAddBoxRotY(b.metal,
		mivsVec3{(groundPos.x + cx) * 0.5, wheelR + 0.014, (groundPos.z + cz) * 0.5},
		trail*1.6+0.016, 0.014, 0.028, swivelAng)

	// Twin rubber caster wheels straddling the fork.
	wheelHalfW := 0.007
	for _, side := range []float64{-1, 1} {
		off := side * 0.013
		p0 := mivsVec3{cx + rx*(off-wheelHalfW), wheelR, cz + rz*(off-wheelHalfW)}
		p1 := mivsVec3{cx + rx*(off+wheelHalfW), wheelR, cz + rz*(off+wheelHalfW)}
		mivsAddCylinder(b.rubber, p0, p1, wheelR, wheelR, 14, true, true)
		// Hub cap.
		h0 := mivsVec3{cx + rx*(off-wheelHalfW*1.12), wheelR, cz + rz*(off-wheelHalfW*1.12)}
		h1 := mivsVec3{cx + rx*(off+wheelHalfW*1.12), wheelR, cz + rz*(off+wheelHalfW*1.12)}
		mivsAddCylinder(b.accent, h0, h1, wheelR*0.46, wheelR*0.46, 10, true, true)
	}

	// Steel axle pin.
	mivsAddCylinder(b.metal,
		mivsVec3{cx - rx*0.022, wheelR, cz - rz*0.022},
		mivsVec3{cx + rx*0.022, wheelR, cz + rz*0.022},
		0.004, 0.004, 8, true, true)
}

// mivsBuildFieldTripodBase builds a collapsible military field-medic tripod with folding spreader struts.
func mivsBuildFieldTripodBase(b *mivsBuckets, spec mivsPresetSpec, _ *mivsRNG) float64 {
	upperCollarY := 0.54
	lowerCollarY := 0.24

	// Central upper & lower tripod collars.
	mivsAddCylinder(b.accent, mivsVec3{0, upperCollarY - 0.028, 0}, mivsVec3{0, upperCollarY + 0.028, 0}, 0.026, 0.026, 12, true, true)
	mivsAddCylinder(b.accent, mivsVec3{0, lowerCollarY - 0.022, 0}, mivsVec3{0, lowerCollarY + 0.022, 0}, 0.024, 0.024, 12, true, true)
	// Wing-nut lock knob on upper tripod collar.
	mivsAddCylinder(b.rubber, mivsVec3{0.024, upperCollarY, 0}, mivsVec3{0.052, upperCollarY, 0}, 0.009, 0.012, 8, true, true)

	// 3 splayed tubular aluminum legs + rubber foot pads + folding spreader bars.
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2.0 * math.Pi / 3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		footX, footZ := ca*spec.baseRadius, sa*spec.baseRadius
		topX, topZ := ca*0.024, sa*0.024

		// Main leg tube.
		mivsAddCylinder(b.metal,
			mivsVec3{footX, 0.016, footZ},
			mivsVec3{topX, upperCollarY, topZ},
			0.011, 0.012, 10, true, true)

		// Non-slip rubber foot pad grounded on y = 0.
		mivsAddCylinder(b.rubber,
			mivsVec3{footX, 0.0, footZ},
			mivsVec3{footX, 0.026, footZ},
			0.020, 0.015, 10, true, true)

		// Diagonal folding spreader strut from lower collar to leg midpoint.
		midX := footX*0.56 + topX*0.44
		midY := 0.016*0.56 + upperCollarY*0.44
		midZ := footZ*0.56 + topZ*0.44
		mivsAddCylinder(b.metal,
			mivsVec3{ca * 0.022, lowerCollarY, sa * 0.022},
			mivsVec3{midX, midY, midZ},
			0.007, 0.007, 8, true, true)
		// Pivot hinge bracket on leg.
		mivsAddSphere(b.accent, mivsVec3{midX, midY, midZ}, 0.014, 0.014, 0.014, 8, 6)
	}

	// Center tube extending down to the lower collar with rubber end cap.
	mivsAddCylinder(b.metal, mivsVec3{0, lowerCollarY - 0.04, 0}, mivsVec3{0, upperCollarY + 0.02, 0}, 0.015, 0.015, 12, true, true)
	mivsAddCylinder(b.rubber, mivsVec3{0, lowerCollarY - 0.055, 0}, mivsVec3{0, lowerCollarY - 0.038, 0}, 0.017, 0.016, 10, true, true)

	return upperCollarY + 0.015
}

// mivsBuildVintageTripodBase builds a retro 1940s white-enameled cast-iron tripod hospital base.
func mivsBuildVintageTripodBase(b *mivsBuckets, spec mivsPresetSpec) float64 {
	// Ornate tiered cast-iron central bell pedestal.
	pedProfile := [][2]float64{
		{0.001, 0.065},
		{0.072, 0.065},
		{0.076, 0.088},
		{0.058, 0.135},
		{0.042, 0.195},
		{0.048, 0.215},
		{0.034, 0.255},
		{0.026, 0.285},
		{0.001, 0.285},
	}
	mivsAddLathe(b.housing, pedProfile, 18)

	// Brass decorative collar ring at top of cast-iron bell.
	mivsAddCylinder(b.accent, mivsVec3{0, 0.280, 0}, mivsVec3{0, 0.304, 0}, 0.028, 0.024, 14, true, true)

	// 3 gracefully curved S-profile cast-iron legs with flared paw feet and rubber pads.
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2.0 * math.Pi / 3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		r := spec.baseRadius
		legPts := []mivsVec3{
			{ca * 0.048, 0.145, sa * 0.048},
			{ca * (r * 0.34), 0.132, sa * (r * 0.34)},
			{ca * (r * 0.68), 0.078, sa * (r * 0.68)},
			{ca * (r * 0.90), 0.032, sa * (r * 0.90)},
			{ca * r, 0.020, sa * r},
		}
		mivsAddTube(b.housing, legPts, 0.017, 10, true)

		// Flared cast-iron paw foot & black rubber floor glide grounded at y = 0.
		mivsAddCylinder(b.housing,
			mivsVec3{ca * r, 0.010, sa * r},
			mivsVec3{ca * r, 0.030, sa * r},
			0.028, 0.020, 12, true, true)
		mivsAddCylinder(b.rubber,
			mivsVec3{ca * r, 0.0, sa * r},
			mivsVec3{ca * r, 0.012, sa * r},
			0.026, 0.026, 12, true, true)
	}

	return 0.295
}

// mivsBuildSciFiPedestalBase builds a sleek white-and-cyan futuristic medbay bio-infusion pedestal.
func mivsBuildSciFiPedestalBase(b *mivsBuckets, spec mivsPresetSpec, lit bool) float64 {
	r := spec.baseRadius
	// 3 recessed omni-caster pods grounded cleanly on y = 0.
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2.0 * math.Pi / 3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		px, pz := ca*(r*0.76), sa*(r*0.76)
		mivsAddSphere(b.rubber, mivsVec3{px, 0.018, pz}, 0.022, 0.018, 0.022, 12, 8)
		mivsAddCylinder(b.accent, mivsVec3{px, 0.018, pz}, mivsVec3{px, 0.044, pz}, 0.032, 0.028, 10, true, true)
	}

	// Sculpted beveled white armor disc pedestal.
	pedProfile := [][2]float64{
		{0.001, 0.032},
		{r * 0.92, 0.032},
		{r, 0.052},
		{r * 0.96, 0.088},
		{r * 0.62, 0.138},
		{r * 0.42, 0.168},
		{0.001, 0.168},
	}
	mivsAddLathe(b.housing, pedProfile, 18)

	// Dark titanium inner collar ring.
	mivsAddCylinder(b.accent, mivsVec3{0, 0.164, 0}, mivsVec3{0, 0.205, 0}, 0.105, 0.082, 12, true, true)

	// Glowing cyan floor-ring accent strip around the beveled pedestal edge.
	ringBucket := b.accent
	if lit {
		ringBucket = b.screen
	}
	ringPts := make([]mivsVec3, 0, 25)
	for i := 0; i <= 24; i++ {
		a := float64(i) * (2.0 * math.Pi / 24.0)
		ringPts = append(ringPts, mivsVec3{math.Cos(a) * (r * 0.985), 0.068, math.Sin(a) * (r * 0.985)})
	}
	mivsAddTube(ringBucket, ringPts, 0.006, 6, false)

	return 0.195
}

// --- Pole & spine builders ---

func mivsBuildTelescopicPole(b *mivsBuckets, preset string, baseY, topY float64) {
	collarY := baseY + (topY-baseY)*0.54
	outerR := 0.0155
	innerR := 0.0108
	if preset == mivsPresetICU {
		outerR = 0.020
		innerR = 0.014
	} else if preset == mivsPresetField {
		outerR = 0.013
		innerR = 0.0095
	}

	// Lower outer stainless tube.
	lowerBucket := b.metal
	if preset == mivsPresetVintage {
		lowerBucket = b.housing
	}
	mivsAddCylinder(lowerBucket, mivsVec3{0, baseY, 0}, mivsVec3{0, collarY, 0}, outerR, outerR, 14, true, true)

	// Telescopic height-adjustment collar with ribbed sleeve & thumb-screw locking knob.
	mivsAddCylinder(b.accent, mivsVec3{0, collarY - 0.024, 0}, mivsVec3{0, collarY + 0.032, 0}, outerR+0.007, outerR+0.005, 14, true, true)
	mivsAddCylinder(b.metal, mivsVec3{0, collarY + 0.032, 0}, mivsVec3{0, collarY + 0.044, 0}, outerR+0.003, innerR+0.003, 12, true, true)
	// Locking thumb-screw shaft and knurled knob.
	mivsAddCylinder(b.metal, mivsVec3{outerR + 0.004, collarY + 0.004, 0}, mivsVec3{outerR + 0.032, collarY + 0.004, 0}, 0.0045, 0.0045, 8, true, true)
	mivsAddCylinder(b.rubber, mivsVec3{outerR + 0.026, collarY + 0.004, 0}, mivsVec3{outerR + 0.044, collarY + 0.004, 0}, 0.012, 0.013, 10, true, true)

	// Upper inner stainless tube.
	mivsAddCylinder(b.metal, mivsVec3{0, collarY + 0.038, 0}, mivsVec3{0, topY, 0}, innerR, innerR, 14, true, true)

	// Ergonomic rolling push-handle on hospital, ICU, and blood stands.
	if preset == mivsPresetHospital || preset == mivsPresetICU || preset == mivsPresetBlood {
		handleY := 0.94
		mivsAddCylinder(b.accent, mivsVec3{0, handleY - 0.022, 0}, mivsVec3{0, handleY + 0.022, 0}, outerR+0.009, outerR+0.009, 12, true, true)
		handlePts := []mivsVec3{
			{0, handleY, outerR + 0.006},
			{0, handleY, outerR + 0.055},
			{-0.068, handleY, outerR + 0.095},
			{-0.072, handleY, outerR + 0.125},
		}
		mivsAddTube(b.metal, handlePts, 0.0085, 8, true)
		handlePtsR := []mivsVec3{
			{0, handleY, outerR + 0.006},
			{0, handleY, outerR + 0.055},
			{0.068, handleY, outerR + 0.095},
			{0.072, handleY, outerR + 0.125},
		}
		mivsAddTube(b.metal, handlePtsR, 0.0085, 8, true)
		// Rubber grip crossbar.
		mivsAddCylinder(b.rubber,
			mivsVec3{-0.076, handleY, outerR + 0.125},
			mivsVec3{0.076, handleY, outerR + 0.125},
			0.013, 0.013, 10, true, true)
	}

	// Utility tubing/supply basket on ICU stands.
	if preset == mivsPresetICU {
		basketY := 0.72
		mivsAddBox(b.accent, mivsVec3{0, basketY, -0.095}, 0.18, 0.010, 0.13)
		// Basket rim & corner posts.
		for _, sx := range []float64{-0.085, 0.085} {
			for _, sz := range []float64{-0.155, -0.035} {
				mivsAddCylinder(b.metal, mivsVec3{sx, basketY, sz}, mivsVec3{sx, basketY + 0.11, sz}, 0.004, 0.004, 6, true, true)
			}
		}
		rimPts := []mivsVec3{
			{-0.085, basketY + 0.11, -0.155},
			{0.085, basketY + 0.11, -0.155},
			{0.085, basketY + 0.11, -0.035},
			{-0.085, basketY + 0.11, -0.035},
			{-0.085, basketY + 0.11, -0.155},
		}
		mivsAddTube(b.metal, rimPts, 0.0045, 6, false)
	}
}

func mivsBuildSciFiSpine(b *mivsBuckets, baseY, topY float64, lit bool) {
	// Twin canted structural spine columns flanking a glowing cyan fluid conduit.
	for _, side := range []float64{-1, 1} {
		x0 := side * 0.042
		x1 := side * 0.028
		mivsAddCylinder(b.metal, mivsVec3{x0, baseY, 0}, mivsVec3{x1, topY - 0.06, 0}, 0.014, 0.011, 10, true, true)
		// Segmented white armor plates along the spine.
		for seg := 0; seg < 4; seg++ {
			t := 0.14 + float64(seg)*0.22
			y := baseY + (topY-baseY)*t
			x := x0*(1-t) + x1*t + side*0.010
			mivsAddBox(b.housing, mivsVec3{x, y, 0}, 0.018, 0.18, 0.042)
		}
	}

	// Central glowing cyan nanite conduit column.
	conduitBucket := b.accent
	if lit {
		conduitBucket = b.screen
	}
	mivsAddCylinder(conduitBucket, mivsVec3{0, baseY + 0.01, 0}, mivsVec3{0, topY - 0.04, 0}, 0.009, 0.008, 10, true, true)
	// Outer translucent containment sleeve around central conduit.
	mivsAddCylinder(b.bag, mivsVec3{0, baseY + 0.02, 0}, mivsVec3{0, topY - 0.06, 0}, 0.016, 0.014, 12, false, false)

	// Cross-braces connecting the twin columns.
	for _, frac := range []float64{0.25, 0.52, 0.78} {
		y := baseY + (topY-baseY)*frac
		mivsAddBox(b.accent, mivsVec3{0, y, 0}, 0.088, 0.024, 0.036)
	}
}

// --- Top crown & ram's-horn hooks ---

type mivsHookAnchor struct {
	pos   mivsVec3
	angle float64
}

func mivsBuildTopHooks(b *mivsBuckets, preset string, topY float64, hookCount, bags int, lit bool) []mivsHookAnchor {
	if bags > hookCount {
		hookCount = bags
	}

	// Top machined finial hub.
	if preset == mivsPresetSciFi {
		mivsAddCylinder(b.housing, mivsVec3{0, topY - 0.065, 0}, mivsVec3{0, topY + 0.018, 0}, 0.056, 0.044, 12, true, true)
		capBucket := b.accent
		if lit {
			capBucket = b.screen
		}
		mivsAddCylinder(capBucket, mivsVec3{0, topY + 0.018, 0}, mivsVec3{0, topY + 0.028, 0}, 0.036, 0.024, 12, true, true)
	} else {
		mivsAddCylinder(b.metal, mivsVec3{0, topY - 0.032, 0}, mivsVec3{0, topY + 0.016, 0}, 0.020, 0.018, 12, true, true)
		mivsAddSphere(b.metal, mivsVec3{0, topY + 0.024, 0}, 0.018, 0.016, 0.018, 10, 8)
	}

	anchors := make([]mivsHookAnchor, 0, hookCount)
	startAng := math.Pi * 0.25
	if hookCount == 2 {
		startAng = 0
	}

	for i := 0; i < hookCount; i++ {
		ang := startAng + float64(i)*(2.0*math.Pi/float64(hookCount))
		ca, sa := math.Cos(ang), math.Sin(ang)

		if preset == mivsPresetSciFi {
			// Cantilevered magnetic docking arm with glowing status pod.
			armR := 0.165
			mivsAddBoxRotY(b.housing, mivsVec3{ca * (armR * 0.52), topY - 0.012, sa * (armR * 0.52)}, armR, 0.024, 0.028, ang)
			mivsAddCylinder(b.accent,
				mivsVec3{ca * armR, topY - 0.044, sa * armR},
				mivsVec3{ca * armR, topY - 0.002, sa * armR},
				0.022, 0.026, 10, true, true)
			ledBucket := b.accent
			if lit {
				ledBucket = b.screen
			}
			mivsAddCylinder(ledBucket,
				mivsVec3{ca * armR, topY + 0.001, sa * armR},
				mivsVec3{ca * armR, topY + 0.010, sa * armR},
				0.014, 0.012, 8, true, true)
			anchors = append(anchors, mivsHookAnchor{
				pos:   mivsVec3{ca * armR, topY - 0.044, sa * armR},
				angle: ang,
			})
			continue
		}

		// Classic curved ram's-horn hook: arches up from hub, sweeps out, dips into bag cradle, curls up at tip.
		reach := 0.145
		if preset == mivsPresetICU {
			reach = 0.165
		}
		pts := []mivsVec3{
			{ca * 0.014, topY - 0.008, sa * 0.014},
			{ca * (reach * 0.36), topY + 0.036, sa * (reach * 0.36)},
			{ca * (reach * 0.72), topY + 0.024, sa * (reach * 0.72)},
			{ca * (reach * 0.96), topY - 0.016, sa * (reach * 0.96)},
			{ca * (reach * 1.10), topY - 0.026, sa * (reach * 1.10)},
			{ca * (reach * 1.18), topY - 0.004, sa * (reach * 1.18)},
			{ca * (reach * 1.12), topY + 0.020, sa * (reach * 1.12)},
		}
		mivsAddTube(b.metal, pts, 0.0052, 8, true)
		// Protective ball finial at hook tip.
		tip := pts[len(pts)-1]
		mivsAddSphere(b.rubber, tip, 0.009, 0.009, 0.009, 8, 6)

		// Cradle point where the bag eyelet hangs.
		cradle := pts[4]
		anchors = append(anchors, mivsHookAnchor{
			pos:   cradle,
			angle: ang,
		})
	}
	return anchors
}

// --- Infusion pumps, ICU monitor, blood warming box, and scifi hologram ---

func mivsBuildPumpsAndElectronics(b *mivsBuckets, preset string, pumps int, lit bool, topY float64) []mivsVec3 {
	anchors := make([]mivsVec3, 0, pumps)

	if preset == mivsPresetSciFi {
		// Holographic dosage readout projector mounted at eye/chest height.
		holoY := 1.38
		mivsAddBox(b.accent, mivsVec3{0, holoY, 0.048}, 0.14, 0.042, 0.068)
		mivsAddBox(b.housing, mivsVec3{0, holoY + 0.012, 0.056}, 0.12, 0.018, 0.052)
		if lit {
			// Angled glowing holographic dosage readout pane.
			mivsAddBoxRotX(b.screen, mivsVec3{0, holoY + 0.115, 0.118}, 0.22, 0.135, 0.005, -0.26)
			// Emitter frame rails.
			mivsAddCylinder(b.accent, mivsVec3{-0.105, holoY + 0.018, 0.075}, mivsVec3{-0.105, holoY + 0.055, 0.095}, 0.005, 0.005, 6, true, true)
			mivsAddCylinder(b.accent, mivsVec3{0.105, holoY + 0.018, 0.075}, mivsVec3{0.105, holoY + 0.055, 0.095}, 0.005, 0.005, 6, true, true)
		}
	}

	// Pole-mounted digital infusion pumps stacked cleanly from y = 1.06 upward.
	basePumpY := 1.08
	pumpStepY := 0.165
	if pumps == 3 {
		basePumpY = 1.02
		pumpStepY = 0.158
	}

	for i := 0; i < pumps; i++ {
		py := basePumpY + float64(i)*pumpStepY
		// Rear C-clamp & thumb-screw securing pump to pole.
		mivsAddCylinder(b.accent, mivsVec3{0, py - 0.025, 0}, mivsVec3{0, py + 0.025, 0}, 0.025, 0.025, 10, true, true)
		mivsAddBox(b.accent, mivsVec3{0, py, 0.034}, 0.044, 0.048, 0.048)

		if preset == mivsPresetBlood && i == 0 {
			// Blood warming coil box with heat-sink fins and visible crimson warming coil.
			mivsAddBox(b.housing, mivsVec3{0, py, 0.095}, 0.21, 0.145, 0.11)
			mivsAddBox(b.accent, mivsVec3{0, py, 0.148}, 0.185, 0.120, 0.012)
			// Temperature LCD readout on left side of warming box.
			mivsAddBox(b.screen, mivsVec3{-0.048, py + 0.018, 0.155}, 0.068, 0.042, 0.006)
			// Translucent warming window on right with helical crimson fluid coil inside.
			mivsAddBox(b.bag, mivsVec3{0.042, py, 0.155}, 0.076, 0.095, 0.006)
			coilPts := make([]mivsVec3, 0, 17)
			for k := 0; k <= 16; k++ {
				t := float64(k) / 16.0
				ang := t * 4.0 * math.Pi
				coilPts = append(coilPts, mivsVec3{
					0.042 + math.Cos(ang)*0.022,
					py - 0.036 + t*0.072,
					0.146 + math.Sin(ang)*0.006,
				})
			}
			mivsAddTube(b.fluid, coilPts, 0.0042, 6, true)
			// Top heat-sink fins.
			for f := -3; f <= 3; f++ {
				mivsAddBox(b.metal, mivsVec3{float64(f) * 0.024, py + 0.078, 0.095}, 0.006, 0.014, 0.088)
			}
			anchors = append(anchors, mivsVec3{0.105, py, 0.115})
			continue
		}

		// Standard clinical digital infusion / peristaltic pump box.
		pumpW, pumpH, pumpD := 0.205, 0.128, 0.112
		mivsAddBox(b.housing, mivsVec3{0, py, 0.092}, pumpW, pumpH, pumpD)
		// Recessed front dark bezel.
		mivsAddBox(b.accent, mivsVec3{-0.012, py, 0.147}, pumpW*0.78, pumpH*0.80, 0.008)
		// Glowing LCD readout screen.
		mivsAddBox(b.screen, mivsVec3{-0.034, py + 0.012, 0.152}, 0.096, 0.056, 0.005)
		// Status LED bar above screen.
		mivsAddBox(b.screen, mivsVec3{-0.034, py + 0.046, 0.152}, 0.042, 0.008, 0.005)
		// Keypad button array on right of LCD.
		for r := 0; r < 3; r++ {
			for c := 0; c < 2; c++ {
				bx := 0.036 + float64(c)*0.018
				by := py - 0.018 + float64(r)*0.018
				mivsAddBox(b.rubber, mivsVec3{bx, by, 0.153}, 0.012, 0.011, 0.006)
			}
		}
		// Side peristaltic tubing channel door latch.
		mivsAddBox(b.metal, mivsVec3{pumpW*0.5 + 0.006, py, 0.105}, 0.012, 0.088, 0.036)
		anchors = append(anchors, mivsVec3{pumpW*0.5 + 0.012, py, 0.112})
	}

	// ICU preset includes a top-mounted patient vitals monitor above the stacked pumps.
	if preset == mivsPresetICU {
		monY := topY - 0.44
		if len(anchors) > 0 {
			topPumpY := basePumpY + float64(pumps-1)*pumpStepY
			if monY < topPumpY+0.19 {
				monY = topPumpY + 0.19
			}
		}
		// Rear swivel mount arm.
		mivsAddCylinder(b.accent, mivsVec3{0, monY - 0.025, 0}, mivsVec3{0, monY + 0.025, 0}, 0.026, 0.026, 10, true, true)
		mivsAddBox(b.accent, mivsVec3{0, monY, 0.042}, 0.048, 0.048, 0.068)
		// Tilted vitals monitor body.
		mivsAddBoxRotX(b.housing, mivsVec3{0, monY + 0.01, 0.105}, 0.27, 0.185, 0.082, -0.14)
		mivsAddBoxRotX(b.accent, mivsVec3{0, monY + 0.012, 0.144}, 0.245, 0.158, 0.010, -0.14)
		// Wide glowing ECG / vitals LCD screen.
		mivsAddBoxRotX(b.screen, mivsVec3{-0.012, monY + 0.018, 0.149}, 0.205, 0.125, 0.005, -0.14)
		// Top alarm light beacon bar.
		mivsAddBox(b.screen, mivsVec3{0, monY + 0.112, 0.095}, 0.095, 0.016, 0.022)
	}

	return anchors
}

// --- Hanging IV bags / glass bottles / nanite cartridges & coiled tubing ---

func mivsBuildBagsAndTubing(b *mivsBuckets, preset string, bags int, hookTips []mivsHookAnchor, pumpAnchors []mivsVec3, rng *mivsRNG) {
	if len(hookTips) == 0 || bags <= 0 {
		return
	}

	// Pick evenly spaced hook indices for the requested bag count.
	indices := make([]int, 0, bags)
	if bags == len(hookTips) {
		for i := 0; i < bags; i++ {
			indices = append(indices, i)
		}
	} else {
		for i := 0; i < bags; i++ {
			idx := (i * len(hookTips)) / bags
			indices = append(indices, idx)
		}
	}

	for bi, hi := range indices {
		anchor := hookTips[hi]
		fillFrac := 0.62 + rng.float64()*0.26
		swayX := (rng.float64() - 0.5) * 0.008
		swayZ := (rng.float64() - 0.5) * 0.008

		var dripBottom mivsVec3
		switch preset {
		case mivsPresetVintage, mivsPresetField:
			dripBottom = mivsAddInvertedGlassBottle(b, anchor.pos, anchor.angle, fillFrac, preset == mivsPresetField)
		case mivsPresetSciFi:
			dripBottom = mivsAddSciFiNaniteCartridge(b, anchor.pos, fillFrac)
		default:
			dripBottom = mivsAddFlexibleIVBag(b, anchor.pos, anchor.angle, fillFrac, swayX, swayZ, preset == mivsPresetBlood)
		}

		// Route dangling / coiled IV tubing from the drip chamber down to a pump or coiled near the pole.
		mivsAddIVTubing(b, dripBottom, anchor.angle, bi, pumpAnchors, preset == mivsPresetSciFi, rng)
	}
}

// mivsAddFlexibleIVBag builds a modern translucent pillowed saline/plasma/blood pouch with drip chamber.
func mivsAddFlexibleIVBag(b *mivsBuckets, hookPos mivsVec3, angle, fillFrac, swayX, swayZ float64, isBlood bool) mivsVec3 {
	// Top hanging eyelet tab hooked over the ram's-horn cradle.
	tabTopY := hookPos.y + 0.006
	bagTopY := hookPos.y - 0.028
	bagH := 0.215
	bagW := 0.056
	bagD := 0.026
	if isBlood {
		bagH = 0.195
		bagW = 0.062
		bagD = 0.029
	}
	bagBotY := bagTopY - bagH

	// Heat-sealed top hanging tab.
	mivsAddBoxRotY(b.bag, mivsVec3{hookPos.x, (tabTopY + bagTopY) * 0.5, hookPos.z}, 0.036, tabTopY-bagTopY, 0.004, angle)

	// Pillowed outer translucent pouch (lofted oval cross-section rings).
	mivsAddPillowedPouch(b.bag, mivsVec3{hookPos.x + swayX, bagBotY, hookPos.z + swayZ}, bagW, bagD, bagH, angle, 12, 8)

	// Inner fluid volume filling the lower fillFrac of the pouch.
	fluidH := bagH * fillFrac
	mivsAddPillowedPouch(b.fluid, mivsVec3{hookPos.x + swayX, bagBotY + 0.008, hookPos.z + swayZ}, bagW*0.84, bagD*0.78, fluidH-0.012, angle, 10, 6)

	// Printed clinical label patch on the front of the bag.
	ca, sa := math.Cos(angle), math.Sin(angle)
	labelY := bagBotY + bagH*0.56
	mivsAddBoxRotY(b.housing,
		mivsVec3{hookPos.x + swayX + ca*(bagD*0.92), labelY, hookPos.z + swayZ + sa*(bagD*0.92)},
		0.003, bagH*0.36, bagW*1.15, angle)

	// Bottom heat-seal flange & spike port manifold.
	portX, portZ := hookPos.x+swayX, hookPos.z+swayZ
	mivsAddCylinder(b.housing,
		mivsVec3{portX, bagBotY - 0.024, portZ},
		mivsVec3{portX, bagBotY + 0.004, portZ},
		0.0065, 0.008, 8, true, true)
	if isBlood {
		// Secondary transfusion port on blood bags.
		rx, rz := -sa*0.022, ca*0.022
		mivsAddCylinder(b.rubber,
			mivsVec3{portX + rx, bagBotY - 0.018, portZ + rz},
			mivsVec3{portX + rx, bagBotY + 0.002, portZ + rz},
			0.0055, 0.006, 8, true, true)
	}

	// Translucent cylindrical drip chamber below the spike port.
	chamberTop := bagBotY - 0.024
	chamberBot := chamberTop - 0.068
	mivsAddCylinder(b.bag,
		mivsVec3{portX, chamberBot, portZ},
		mivsVec3{portX, chamberTop, portZ},
		0.0095, 0.0105, 10, true, true)
	// Small fluid meniscus pool at the bottom of the drip chamber.
	mivsAddCylinder(b.fluid,
		mivsVec3{portX, chamberBot + 0.004, portZ},
		mivsVec3{portX, chamberBot + 0.024, portZ},
		0.0078, 0.0078, 8, true, true)

	return mivsVec3{portX, chamberBot, portZ}
}

// mivsAddInvertedGlassBottle builds a vintage/field inverted glass saline or plasma bottle in a wire bail.
func mivsAddInvertedGlassBottle(b *mivsBuckets, hookPos mivsVec3, angle, fillFrac float64, isField bool) mivsVec3 {
	bailTopY := hookPos.y + 0.004
	bottleTopY := hookPos.y - 0.036
	bottleH := 0.205
	bottleR := 0.038
	if isField {
		bottleH = 0.185
		bottleR = 0.036
	}
	bottleBotY := bottleTopY - bottleH

	// Wire/metal hanger bail cradling the inverted bottle base.
	ca, sa := math.Cos(angle), math.Sin(angle)
	rx, rz := -sa, ca
	bailPts := []mivsVec3{
		{hookPos.x - rx*bottleR*1.08, bottleTopY - 0.055, hookPos.z - rz*bottleR*1.08},
		{hookPos.x - rx*bottleR*1.08, bottleTopY + 0.008, hookPos.z - rz*bottleR*1.08},
		{hookPos.x, bailTopY, hookPos.z},
		{hookPos.x + rx*bottleR*1.08, bottleTopY + 0.008, hookPos.z + rz*bottleR*1.08},
		{hookPos.x + rx*bottleR*1.08, bottleTopY - 0.055, hookPos.z + rz*bottleR*1.08},
	}
	mivsAddTube(b.metal, bailPts, 0.0028, 6, true)

	// Retaining metal band around bottle belly.
	bandPts := make([]mivsVec3, 0, 15)
	for i := 0; i <= 14; i++ {
		a := float64(i) * (2.0 * math.Pi / 14.0)
		bandPts = append(bandPts, mivsVec3{
			hookPos.x + math.Cos(a)*(bottleR*1.04),
			bottleTopY - 0.055,
			hookPos.z + math.Sin(a)*(bottleR*1.04),
		})
	}
	mivsAddTube(b.metal, bandPts, 0.003, 6, false)

	// Inverted glass bottle outer shell (lathe offset to hookPos).
	neckY := bottleBotY + 0.034
	glassProf := [][2]float64{
		{0.001, bottleBotY},
		{0.014, bottleBotY},
		{0.015, neckY},
		{bottleR * 0.92, neckY + 0.032},
		{bottleR, neckY + 0.052},
		{bottleR, bottleTopY - 0.012},
		{bottleR * 0.86, bottleTopY},
		{0.001, bottleTopY},
	}
	mivsAddLatheAt(b.bag, hookPos.x, hookPos.z, glassProf, 14)

	// Internal liquid filling the lower portion of the inverted bottle.
	fluidTopY := neckY + (bottleTopY-neckY)*fillFrac
	fluidProf := [][2]float64{
		{0.001, neckY + 0.006},
		{0.012, neckY + 0.006},
		{bottleR * 0.84, neckY + 0.034},
		{bottleR * 0.88, fluidTopY},
		{0.001, fluidTopY},
	}
	mivsAddLatheAt(b.fluid, hookPos.x, hookPos.z, fluidProf, 12)

	// Stenciled label band around bottle.
	mivsAddCylinder(b.housing,
		mivsVec3{hookPos.x, bottleTopY - 0.11, hookPos.z},
		mivsVec3{hookPos.x, bottleTopY - 0.06, hookPos.z},
		bottleR*1.02, bottleR*1.02, 14, false, false)

	// Rubber stopper & drip chamber at inverted neck.
	mivsAddCylinder(b.rubber,
		mivsVec3{hookPos.x, bottleBotY - 0.016, hookPos.z},
		mivsVec3{hookPos.x, bottleBotY + 0.006, hookPos.z},
		0.015, 0.016, 10, true, true)
	chamberBot := bottleBotY - 0.078
	mivsAddCylinder(b.bag,
		mivsVec3{hookPos.x, chamberBot, hookPos.z},
		mivsVec3{hookPos.x, bottleBotY - 0.016, hookPos.z},
		0.009, 0.010, 10, true, true)
	mivsAddCylinder(b.fluid,
		mivsVec3{hookPos.x, chamberBot + 0.004, hookPos.z},
		mivsVec3{hookPos.x, chamberBot + 0.022, hookPos.z},
		0.007, 0.007, 8, true, true)

	return mivsVec3{hookPos.x, chamberBot, hookPos.z}
}

// mivsAddSciFiNaniteCartridge builds a glowing cyan futuristic bio-infusion canister pod.
func mivsAddSciFiNaniteCartridge(b *mivsBuckets, dockPos mivsVec3, fillFrac float64) mivsVec3 {
	podH := 0.215
	podR := 0.034
	topY := dockPos.y
	botY := topY - podH

	// Top & bottom armored end-caps.
	mivsAddCylinder(b.accent, mivsVec3{dockPos.x, topY - 0.026, dockPos.z}, mivsVec3{dockPos.x, topY, dockPos.z}, podR*1.04, podR*0.92, 12, true, true)
	mivsAddCylinder(b.accent, mivsVec3{dockPos.x, botY, dockPos.z}, mivsVec3{dockPos.x, botY + 0.028, dockPos.z}, podR*0.86, podR*1.04, 12, true, true)

	// Outer transparent containment cylinder.
	mivsAddCylinder(b.bag, mivsVec3{dockPos.x, botY + 0.026, dockPos.z}, mivsVec3{dockPos.x, topY - 0.024, dockPos.z}, podR, podR, 14, false, false)

	// Glowing cyan nanite fluid core.
	coreTop := botY + 0.030 + (podH-0.060)*fillFrac
	mivsAddCylinder(b.fluid, mivsVec3{dockPos.x, botY + 0.030, dockPos.z}, mivsVec3{dockPos.x, coreTop, dockPos.z}, podR*0.76, podR*0.76, 12, true, true)

	// 3 external protective titanium ribs around canister.
	for i := 0; i < 3; i++ {
		a := float64(i) * (2.0 * math.Pi / 3.0)
		rx, rz := math.Cos(a)*(podR*1.06), math.Sin(a)*(podR*1.06)
		mivsAddCylinder(b.metal,
			mivsVec3{dockPos.x + rx, botY + 0.022, dockPos.z + rz},
			mivsVec3{dockPos.x + rx, topY - 0.022, dockPos.z + rz},
			0.0038, 0.0038, 6, true, true)
	}

	// Bottom magnetic transfer nozzle.
	nozzleBot := botY - 0.034
	mivsAddCylinder(b.metal, mivsVec3{dockPos.x, nozzleBot, dockPos.z}, mivsVec3{dockPos.x, botY, dockPos.z}, 0.009, 0.015, 10, true, true)
	return mivsVec3{dockPos.x, nozzleBot, dockPos.z}
}

func mivsAddIVTubing(b *mivsBuckets, start mivsVec3, angle float64, bagIdx int, pumpAnchors []mivsVec3, isSciFi bool, rng *mivsRNG) {
	tubeBucket := b.bag
	if isSciFi {
		tubeBucket = b.fluid
	}

	// Roller clamp positioned just below the drip chamber.
	clampY := start.y - 0.09
	if !isSciFi {
		mivsAddBoxRotY(b.rubber, mivsVec3{start.x, clampY, start.z}, 0.014, 0.034, 0.018, angle)
	}

	if len(pumpAnchors) > 0 {
		target := pumpAnchors[bagIdx%len(pumpAnchors)]
		// Smooth S-curve tubing from drip chamber into the pump channel.
		pts := make([]mivsVec3, 0, 12)
		for i := 0; i <= 11; i++ {
			t := float64(i) / 11.0
			// Cubic ease-in-out interpolation with outward bow.
			s := t * t * (3.0 - 2.0*t)
			bow := math.Sin(t*math.Pi) * 0.045
			x := start.x*(1-s) + target.x*s + math.Cos(angle)*bow
			y := start.y*(1-t) + target.y*t - math.Sin(t*math.Pi)*0.03
			z := start.z*(1-s) + target.z*s + math.Sin(angle)*bow
			pts = append(pts, mivsVec3{x, y, z})
		}
		mivsAddTube(tubeBucket, pts, 0.0032, 6, true)

		// Lower patient-side coiled tubing loop hanging below the pump.
		coilPts := make([]mivsVec3, 0, 15)
		coilStart := target
		phase := rng.float64() * 0.8
		for i := 0; i <= 14; i++ {
			t := float64(i) / 14.0
			ang := phase + t*2.6*math.Pi
			r := 0.042 + 0.016*math.Sin(t*math.Pi)
			coilPts = append(coilPts, mivsVec3{
				coilStart.x + (math.Cos(ang)-math.Cos(phase))*r*0.65,
				coilStart.y - t*0.38,
				coilStart.z + math.Sin(ang)*r*0.55,
			})
		}
		mivsAddTube(tubeBucket, coilPts, 0.0030, 6, true)
		return
	}

	// No pumps: graceful hanging catenary & loose coil descending along the pole.
	pts := make([]mivsVec3, 0, 17)
	phase := angle + rng.float64()*0.5
	for i := 0; i <= 16; i++ {
		t := float64(i) / 16.0
		drop := t * 0.62
		swirl := phase + t*2.4*math.Pi
		rad := 0.028 + (1-t)*0.055
		pts = append(pts, mivsVec3{
			start.x*(1-t*0.55) + math.Cos(swirl)*rad*0.45,
			start.y - drop,
			start.z*(1-t*0.55) + math.Sin(swirl)*rad*0.45,
		})
	}
	mivsAddTube(tubeBucket, pts, 0.0032, 6, true)
}

// --- Geometry primitives (all mivs-prefixed) ---

type mivsVec3 struct {
	x, y, z float64
}

type mivsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mivsSubmesh) addVertex(p, n mivsVec3, u, v float64) uint32 {
	nx, ny, nz := mivsNormalize3(n.x, n.y, n.z)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mivsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mivsSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func mivsAddBox(s *mivsSubmesh, center mivsVec3, w, h, d float64) {
	mivsAddBoxTransformed(s, center, w, h, d, 0, 0)
}

func mivsAddBoxRotY(s *mivsSubmesh, center mivsVec3, w, h, d, rotY float64) {
	mivsAddBoxTransformed(s, center, w, h, d, 0, rotY)
}

func mivsAddBoxRotX(s *mivsSubmesh, center mivsVec3, w, h, d, rotX float64) {
	mivsAddBoxTransformed(s, center, w, h, d, rotX, 0)
}

func mivsAddBoxTransformed(s *mivsSubmesh, center mivsVec3, w, h, d, rotX, rotY float64) {
	hx, hy, hz := w*0.5, h*0.5, d*0.5
	cx, sx := math.Cos(rotX), math.Sin(rotX)
	cy, sy := math.Cos(rotY), math.Sin(rotY)

	xform := func(lx, ly, lz float64) mivsVec3 {
		// Rotate around X, then Y.
		y1 := ly*cx - lz*sx
		z1 := ly*sx + lz*cx
		x2 := lx*cy + z1*sy
		z2 := -lx*sy + z1*cy
		return mivsVec3{center.x + x2, center.y + y1, center.z + z2}
	}
	xformN := func(lx, ly, lz float64) mivsVec3 {
		y1 := ly*cx - lz*sx
		z1 := ly*sx + lz*cx
		x2 := lx*cy + z1*sy
		z2 := -lx*sy + z1*cy
		return mivsVec3{x2, y1, z2}
	}

	faces := []struct {
		n     [3]float64
		verts [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	for _, f := range faces {
		n := xformN(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			v := f.verts[i]
			idx[i] = s.addVertex(xform(v[0], v[1], v[2]), n, uvs[i][0], uvs[i][1])
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mivsAddCylinder(s *mivsSubmesh, p0, p1 mivsVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1.x-p0.x, p1.y-p0.y, p1.z-p0.z
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	u, v := mivsBasis(mivsVec3{ax, ay, az})

	// Side surface.
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / length
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := u.x*ca + v.x*sa
		ry := u.y*ca + v.y*sa
		rz := u.z*ca + v.z*sa
		n := mivsVec3{rx + ax*slope, ry + ay*slope, rz + az*slope}
		ring0[i] = s.addVertex(mivsVec3{p0.x + rx*r0, p0.y + ry*r0, p0.z + rz*r0}, n, t, 0)
		ring1[i] = s.addVertex(mivsVec3{p1.x + rx*r1, p1.y + ry*r1, p1.z + rz*r1}, n, t, 1)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	// Bottom cap.
	if cap0 && r0 > 1e-7 {
		n0 := mivsVec3{-ax, -ay, -az}
		cIdx := s.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * (2.0 * math.Pi / float64(segs))
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u.x*ca + v.x*sa
			ry := u.y*ca + v.y*sa
			rz := u.z*ca + v.z*sa
			capRing[i] = s.addVertex(mivsVec3{p0.x + rx*r0, p0.y + ry*r0, p0.z + rz*r0}, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}

	// Top cap.
	if cap1 && r1 > 1e-7 {
		n1 := mivsVec3{ax, ay, az}
		cIdx := s.addVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * (2.0 * math.Pi / float64(segs))
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u.x*ca + v.x*sa
			ry := u.y*ca + v.y*sa
			rz := u.z*ca + v.z*sa
			capRing[i] = s.addVertex(mivsVec3{p1.x + rx*r1, p1.y + ry*r1, p1.z + rz*r1}, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func mivsAddSphere(s *mivsSubmesh, center mivsVec3, rx, ry, rz float64, segs, rings int) {
	if segs < 4 {
		segs = 4
	}
	if rings < 3 {
		rings = 3
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for c := 0; c <= segs; c++ {
			u := float64(c) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mivsVec3{center.x + nx*rx, center.y + ny*ry, center.z + nz*rz}
			n := mivsVec3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)}
			row[c] = s.addVertex(p, n, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for c := 0; c < segs; c++ {
			s.addQuad(grid[r][c], grid[r][c+1], grid[r+1][c+1], grid[r+1][c])
		}
	}
}

func mivsAddLathe(s *mivsSubmesh, profile [][2]float64, segs int) {
	mivsAddLatheAt(s, 0, 0, profile, segs)
}

func mivsAddLatheAt(s *mivsSubmesh, cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nProf := len(profile)
	rings := make([][]uint32, nProf)
	for i := 0; i < nProf; i++ {
		r, y := profile[i][0], profile[i][1]
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == nProf-1 {
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal in (r, y) plane for upward-ordered profile.
		nr, ny := dy, -dr
		v := float64(i) / float64(nProf-1)
		row := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mivsVec3{cx + ca*r, y, cz + sa*r}
			n := mivsVec3{ca * nr, ny, sa * nr}
			row[j] = s.addVertex(p, n, u, v)
		}
		rings[i] = row
	}
	for i := 0; i < nProf-1; i++ {
		for j := 0; j < segs; j++ {
			s.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}
}

func mivsAddTube(s *mivsSubmesh, pts []mivsVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	nPts := len(pts)
	tangents := make([]mivsVec3, nPts)
	for i := 0; i < nPts; i++ {
		var dx, dy, dz float64
		if i == 0 {
			dx, dy, dz = pts[1].x-pts[0].x, pts[1].y-pts[0].y, pts[1].z-pts[0].z
		} else if i == nPts-1 {
			dx, dy, dz = pts[i].x-pts[i-1].x, pts[i].y-pts[i-1].y, pts[i].z-pts[i-1].z
		} else {
			dx, dy, dz = pts[i+1].x-pts[i-1].x, pts[i+1].y-pts[i-1].y, pts[i+1].z-pts[i-1].z
		}
		tx, ty, tz := mivsNormalize3(dx, dy, dz)
		tangents[i] = mivsVec3{tx, ty, tz}
	}

	u, v := mivsBasis(tangents[0])
	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		if i > 0 {
			// Parallel transport frame to avoid twisting.
			t := tangents[i]
			dot := u.x*t.x + u.y*t.y + u.z*t.z
			ux, uy, uz := mivsNormalize3(u.x-t.x*dot, u.y-t.y*dot, u.z-t.z*dot)
			u = mivsVec3{ux, uy, uz}
			v = mivsCross(t, u)
		}
		tv := float64(i) / float64(nPts-1)
		row := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			tu := float64(j) / float64(segs)
			ang := tu * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx := u.x*ca + v.x*sa
			ny := u.y*ca + v.y*sa
			nz := u.z*ca + v.z*sa
			p := mivsVec3{pts[i].x + nx*radius, pts[i].y + ny*radius, pts[i].z + nz*radius}
			row[j] = s.addVertex(p, mivsVec3{nx, ny, nz}, tu, tv)
		}
		rings[i] = row
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			s.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capEnds {
		// Start cap.
		t0 := tangents[0]
		n0 := mivsVec3{-t0.x, -t0.y, -t0.z}
		c0 := s.addVertex(pts[0], n0, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			s.addTri(c0, rings[0][j+1], rings[0][j])
		}
		// End cap.
		t1 := tangents[nPts-1]
		c1 := s.addVertex(pts[nPts-1], t1, 0.5, 0.5)
		last := rings[nPts-1]
		for j := 0; j < segs; j++ {
			s.addTri(c1, last[j], last[j+1])
		}
	}
}

// mivsAddPillowedPouch builds a pillowed IV bag lofted from pinched top/bottom seams to a rounded belly.
func mivsAddPillowedPouch(s *mivsSubmesh, botCenter mivsVec3, halfW, halfD, height, rotY float64, segs, rings int) {
	if height <= 1e-5 {
		return
	}
	cy, sy := math.Cos(rotY), math.Sin(rotY)
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		y := botCenter.y + v*height
		// Fuller belly in the lower-mid region, pinched flat at top/bottom heat seals.
		bulge := math.Sin(v * math.Pi)
		widthScale := 0.86 + 0.14*math.Pow(bulge, 0.5)
		depthScale := 0.12 + 0.88*math.Pow(bulge, 0.65)*(1.0+0.15*(1.0-v))
		rx := halfD * depthScale
		rz := halfW * widthScale

		row := make([]uint32, segs+1)
		for c := 0; c <= segs; c++ {
			u := float64(c) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			lx := ca * rx
			lz := sa * rz
			wx := botCenter.x + lx*cy + lz*sy
			wz := botCenter.z - lx*sy + lz*cy
			nlx := ca / math.Max(rx, 1e-4)
			nlz := sa / math.Max(rz, 1e-4)
			wnx := nlx*cy + nlz*sy
			wnz := -nlx*sy + nlz*cy
			row[c] = s.addVertex(mivsVec3{wx, y, wz}, mivsVec3{wnx, 0, wnz}, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for c := 0; c < segs; c++ {
			s.addQuad(grid[r][c], grid[r][c+1], grid[r+1][c+1], grid[r+1][c])
		}
	}
	// Close top and bottom seams.
	bCenter := s.addVertex(botCenter, mivsVec3{0, -1, 0}, 0.5, 0.5)
	for c := 0; c < segs; c++ {
		s.addTri(bCenter, grid[0][c], grid[0][c+1])
	}
	tCenter := s.addVertex(mivsVec3{botCenter.x, botCenter.y + height, botCenter.z}, mivsVec3{0, 1, 0}, 0.5, 0.5)
	for c := 0; c < segs; c++ {
		s.addTri(tCenter, grid[rings][c], grid[rings][c+1])
	}
}

// --- Math, RNG, and file helpers ---

type mivsRNG struct {
	state uint64
}

func mivsNewRNG(seed int64) *mivsRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mivsRNG{state: s}
}

func (r *mivsRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mivsRNG) float64() float64 {
	return float64(r.next()>>11) * (1.0 / (1 << 53))
}

func mivsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mivsCross(a, b mivsVec3) mivsVec3 {
	return mivsVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mivsBasis(axis mivsVec3) (mivsVec3, mivsVec3) {
	ref := mivsVec3{0, 1, 0}
	if math.Abs(axis.y) > 0.92 {
		ref = mivsVec3{1, 0, 0}
	}
	u := mivsCross(ref, axis)
	ux, uy, uz := mivsNormalize3(u.x, u.y, u.z)
	u = mivsVec3{ux, uy, uz}
	v := mivsCross(axis, u)
	vx, vy, vz := mivsNormalize3(v.x, v.y, v.z)
	return u, mivsVec3{vx, vy, vz}
}

func mivsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mivsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-ivstand-*.tmp")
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
