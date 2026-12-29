package meshst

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

// mstsvCommand builds the biopod, cloning and hazmat styles of kiln gen mesh stasis, the models kiln gen mesh stasisvat made before it was merged into stasis.
var mstsvCommand = &clikit.Command{
	Name:   "meshstasis",
	Define: mstsvDefine,
}

const (
	mstsvDefaultStyle    = "cloning"
	mstsvDefaultMaterial = "clinical"
	mstsvDefaultWidth    = 1.4
	mstsvDefaultDepth    = 1.4
	mstsvDefaultHeight   = 2.6
	mstsvDefaultLit      = true
	mstsvDefaultSeed     = int64(1)
)

type mstsvOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Lit      bool
	Seed     int64
}

type mstsvReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mstsvResult struct {
	clikit.Result
	mstsvReport
}

func mstsvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstsvDefaultStyle, "stasis vat `style`: biopod, cloning, or hazmat")
	fs.StringVar(&material, "material", mstsvDefaultMaterial, "surface `material` preset: clinical, biohazard, xenotech, or weathered")
	fs.Float64Var(&width, "width", mstsvDefaultWidth, "overall footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mstsvDefaultDepth, "overall footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mstsvDefaultHeight, "overall chamber `height` in meters (> 0)")
	fs.BoolVar(&lit, "lit", mstsvDefaultLit, "include emissive glowing bio-status monitor, fluid backlight, and status LEDs")
	fs.Int64Var(&seed, "seed", mstsvDefaultSeed, "deterministic PRNG `seed` for internal bubbles and specimen silhouette variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh stasis takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh stasis needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "biopod", "cloning", "hazmat":
		default:
			return clikit.Usagef("-style must be biopod, cloning, or hazmat, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case "clinical", "biohazard", "xenotech", "weathered":
		default:
			return clikit.Usagef("-material must be clinical, biohazard, xenotech, or weathered, got %q", material)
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

		opts := mstsvOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mstsvWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstsvResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshstasis"},
			mstsvReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mstsvNormalizedOpts struct {
	style    string
	material string
	width    float64
	depth    float64
	height   float64
	lit      bool
	seed     int64
}

func mstsvNormalizeOptions(opts mstsvOptions) (mstsvNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mstsvDefaultStyle
	}
	switch style {
	case "biopod", "cloning", "hazmat":
	default:
		return mstsvNormalizedOpts{}, fmt.Errorf("gen mesh stasis: unsupported style %q", opts.Style)
	}

	material := strings.ToLower(strings.TrimSpace(opts.Material))
	if material == "" {
		material = mstsvDefaultMaterial
	}
	switch material {
	case "clinical", "biohazard", "xenotech", "weathered":
	default:
		return mstsvNormalizedOpts{}, fmt.Errorf("gen mesh stasis: unsupported material %q", opts.Material)
	}

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 {
		return mstsvNormalizedOpts{}, fmt.Errorf("gen mesh stasis: width must be finite and > 0, got %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 {
		return mstsvNormalizedOpts{}, fmt.Errorf("gen mesh stasis: depth must be finite and > 0, got %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return mstsvNormalizedOpts{}, fmt.Errorf("gen mesh stasis: height must be finite and > 0, got %v", opts.Height)
	}

	return mstsvNormalizedOpts{
		style:    style,
		material: material,
		width:    opts.Width,
		depth:    opts.Depth,
		height:   opts.Height,
		lit:      opts.Lit,
		seed:     opts.Seed,
	}, nil
}

type mstsvMaterials struct {
	chassis  *mstsvSubmesh
	collar   *mstsvSubmesh
	steel    *mstsvSubmesh
	glass    *mstsvSubmesh
	fluid    *mstsvSubmesh
	specimen *mstsvSubmesh
	hose     *mstsvSubmesh
	canister *mstsvSubmesh
	screen   *mstsvSubmesh
	led      *mstsvSubmesh
}

type mstsvPalette struct {
	chassisColor  [3]float64
	chassisRough  float32
	chassisMetal  float32
	collarColor   [3]float64
	collarRough   float32
	collarMetal   float32
	steelColor    [3]float64
	steelRough    float32
	steelMetal    float32
	glassColor    [4]float64
	fluidColor    [4]float64
	fluidEmissive [3]float64
	specimenColor [3]float64
	hoseColor     [3]float64
	canisterColor [3]float64
	screenColor   [3]float64
	screenEmis    [3]float64
	ledColor      [3]float64
	ledEmis       [3]float64
}

func mstsvSelectPalette(material string) mstsvPalette {
	switch material {
	case "biohazard":
		return mstsvPalette{
			chassisColor:  [3]float64{0.78, 0.58, 0.09},
			chassisRough:  0.42,
			chassisMetal:  0.32,
			collarColor:   [3]float64{0.16, 0.17, 0.19},
			collarRough:   0.38,
			collarMetal:   0.82,
			steelColor:    [3]float64{0.68, 0.70, 0.72},
			steelRough:    0.26,
			steelMetal:    0.92,
			glassColor:    [4]float64{0.78, 0.92, 0.80, 0.28},
			fluidColor:    [4]float64{0.34, 0.86, 0.26, 0.44},
			fluidEmissive: [3]float64{0.14, 0.48, 0.10},
			specimenColor: [3]float64{0.24, 0.34, 0.20},
			hoseColor:     [3]float64{0.09, 0.09, 0.10},
			canisterColor: [3]float64{0.74, 0.26, 0.08},
			screenColor:   [3]float64{0.42, 0.94, 0.28},
			screenEmis:    [3]float64{0.36, 1.55, 0.24},
			ledColor:      [3]float64{0.96, 0.28, 0.12},
			ledEmis:       [3]float64{1.85, 0.32, 0.10},
		}
	case "xenotech":
		return mstsvPalette{
			chassisColor:  [3]float64{0.15, 0.16, 0.24},
			chassisRough:  0.30,
			chassisMetal:  0.76,
			collarColor:   [3]float64{0.34, 0.28, 0.22},
			collarRough:   0.32,
			collarMetal:   0.88,
			steelColor:    [3]float64{0.58, 0.62, 0.72},
			steelRough:    0.22,
			steelMetal:    0.94,
			glassColor:    [4]float64{0.70, 0.84, 0.96, 0.26},
			fluidColor:    [4]float64{0.24, 0.74, 0.88, 0.42},
			fluidEmissive: [3]float64{0.16, 0.46, 0.68},
			specimenColor: [3]float64{0.32, 0.22, 0.40},
			hoseColor:     [3]float64{0.11, 0.10, 0.15},
			canisterColor: [3]float64{0.16, 0.44, 0.52},
			screenColor:   [3]float64{0.58, 0.32, 0.98},
			screenEmis:    [3]float64{0.85, 0.34, 1.85},
			ledColor:      [3]float64{0.18, 0.92, 0.96},
			ledEmis:       [3]float64{0.24, 1.65, 1.80},
		}
	case "weathered":
		return mstsvPalette{
			chassisColor:  [3]float64{0.36, 0.38, 0.31},
			chassisRough:  0.66,
			chassisMetal:  0.48,
			collarColor:   [3]float64{0.26, 0.22, 0.19},
			collarRough:   0.62,
			collarMetal:   0.70,
			steelColor:    [3]float64{0.56, 0.54, 0.50},
			steelRough:    0.44,
			steelMetal:    0.84,
			glassColor:    [4]float64{0.76, 0.82, 0.72, 0.34},
			fluidColor:    [4]float64{0.46, 0.64, 0.30, 0.46},
			fluidEmissive: [3]float64{0.16, 0.28, 0.10},
			specimenColor: [3]float64{0.30, 0.32, 0.24},
			hoseColor:     [3]float64{0.13, 0.12, 0.11},
			canisterColor: [3]float64{0.54, 0.36, 0.18},
			screenColor:   [3]float64{0.52, 0.84, 0.46},
			screenEmis:    [3]float64{0.38, 1.05, 0.34},
			ledColor:      [3]float64{0.94, 0.62, 0.18},
			ledEmis:       [3]float64{1.45, 0.82, 0.18},
		}
	default: // clinical
		return mstsvPalette{
			chassisColor:  [3]float64{0.84, 0.87, 0.90},
			chassisRough:  0.32,
			chassisMetal:  0.22,
			collarColor:   [3]float64{0.20, 0.23, 0.28},
			collarRough:   0.34,
			collarMetal:   0.84,
			steelColor:    [3]float64{0.76, 0.80, 0.84},
			steelRough:    0.22,
			steelMetal:    0.94,
			glassColor:    [4]float64{0.72, 0.90, 0.98, 0.26},
			fluidColor:    [4]float64{0.18, 0.78, 0.76, 0.40},
			fluidEmissive: [3]float64{0.08, 0.42, 0.44},
			specimenColor: [3]float64{0.42, 0.48, 0.46},
			hoseColor:     [3]float64{0.10, 0.11, 0.13},
			canisterColor: [3]float64{0.28, 0.46, 0.62},
			screenColor:   [3]float64{0.22, 0.86, 0.98},
			screenEmis:    [3]float64{0.26, 1.38, 1.95},
			ledColor:      [3]float64{0.18, 0.94, 0.52},
			ledEmis:       [3]float64{0.22, 1.62, 0.78},
		}
	}
}

func mstsvBuild(opts mstsvOptions) (*scenemodel.Built, mstsvReport, error) {
	cfg, err := mstsvNormalizeOptions(opts)
	if err != nil {
		return nil, mstsvReport{}, err
	}

	mats := &mstsvMaterials{
		chassis:  &mstsvSubmesh{},
		collar:   &mstsvSubmesh{},
		steel:    &mstsvSubmesh{},
		glass:    &mstsvSubmesh{},
		fluid:    &mstsvSubmesh{},
		specimen: &mstsvSubmesh{},
		hose:     &mstsvSubmesh{},
		canister: &mstsvSubmesh{},
		screen:   &mstsvSubmesh{},
		led:      &mstsvSubmesh{},
	}
	rng := mstsvNewRNG(cfg.seed)

	switch cfg.style {
	case "biopod":
		mstsvBuildBioPod(cfg, rng, mats)
	case "cloning":
		mstsvBuildCloningVat(cfg, rng, mats)
	case "hazmat":
		mstsvBuildHazmatChamber(cfg, rng, mats)
	}

	allSubs := []*mstsvSubmesh{
		mats.chassis,
		mats.collar,
		mats.steel,
		mats.glass,
		mats.fluid,
		mats.specimen,
		mats.hose,
		mats.canister,
		mats.screen,
		mats.led,
	}

	// Ground cleanly onto y = 0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mstsvSelectPalette(cfg.material)

	var fluidEmis, screenEmis, ledEmis math3d.Vec3
	screenColor := pal.screenColor
	ledColor := pal.ledColor
	if cfg.lit {
		fluidEmis = math3d.Vec3{X: float32(pal.fluidEmissive[0]), Y: float32(pal.fluidEmissive[1]), Z: float32(pal.fluidEmissive[2])}
		screenEmis = math3d.Vec3{X: float32(pal.screenEmis[0]), Y: float32(pal.screenEmis[1]), Z: float32(pal.screenEmis[2])}
		ledEmis = math3d.Vec3{X: float32(pal.ledEmis[0]), Y: float32(pal.ledEmis[1]), Z: float32(pal.ledEmis[2])}
	} else {
		screenColor = [3]float64{0.07, 0.10, 0.12}
		ledColor = [3]float64{0.18, 0.22, 0.22}
	}

	type mstsvMatEntry struct {
		sub *mstsvSubmesh
		mat scenemodel.Material
	}

	entries := []mstsvMatEntry{
		{
			sub: mats.chassis,
			mat: scenemodel.Material{
				Name:      "stasisvat_chassis",
				BaseColor: math3d.Vec4{X: float32(pal.chassisColor[0]), Y: float32(pal.chassisColor[1]), Z: float32(pal.chassisColor[2]), W: 1.0},
				Roughness: pal.chassisRough,
				Metallic:  pal.chassisMetal,
			},
		},
		{
			sub: mats.collar,
			mat: scenemodel.Material{
				Name:      "stasisvat_collar",
				BaseColor: math3d.Vec4{X: float32(pal.collarColor[0]), Y: float32(pal.collarColor[1]), Z: float32(pal.collarColor[2]), W: 1.0},
				Roughness: pal.collarRough,
				Metallic:  pal.collarMetal,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "stasisvat_steel",
				BaseColor: math3d.Vec4{X: float32(pal.steelColor[0]), Y: float32(pal.steelColor[1]), Z: float32(pal.steelColor[2]), W: 1.0},
				Roughness: pal.steelRough,
				Metallic:  pal.steelMetal,
			},
		},
		{
			sub: mats.specimen,
			mat: scenemodel.Material{
				Name:      "stasisvat_specimen",
				BaseColor: math3d.Vec4{X: float32(pal.specimenColor[0]), Y: float32(pal.specimenColor[1]), Z: float32(pal.specimenColor[2]), W: 1.0},
				Roughness: 0.58,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.hose,
			mat: scenemodel.Material{
				Name:      "stasisvat_hose",
				BaseColor: math3d.Vec4{X: float32(pal.hoseColor[0]), Y: float32(pal.hoseColor[1]), Z: float32(pal.hoseColor[2]), W: 1.0},
				Roughness: 0.80,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.canister,
			mat: scenemodel.Material{
				Name:      "stasisvat_canister",
				BaseColor: math3d.Vec4{X: float32(pal.canisterColor[0]), Y: float32(pal.canisterColor[1]), Z: float32(pal.canisterColor[2]), W: 1.0},
				Roughness: 0.34,
				Metallic:  0.62,
			},
		},
		{
			sub: mats.screen,
			mat: scenemodel.Material{
				Name:      "stasisvat_screen",
				BaseColor: math3d.Vec4{X: float32(screenColor[0]), Y: float32(screenColor[1]), Z: float32(screenColor[2]), W: 1.0},
				Emissive:  screenEmis,
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.led,
			mat: scenemodel.Material{
				Name:      "stasisvat_led",
				BaseColor: math3d.Vec4{X: float32(ledColor[0]), Y: float32(ledColor[1]), Z: float32(ledColor[2]), W: 1.0},
				Emissive:  ledEmis,
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.fluid,
			mat: scenemodel.Material{
				Name:        "stasisvat_fluid",
				BaseColor:   math3d.Vec4{X: float32(pal.fluidColor[0]), Y: float32(pal.fluidColor[1]), Z: float32(pal.fluidColor[2]), W: float32(pal.fluidColor[3])},
				Emissive:    fluidEmis,
				Roughness:   0.18,
				Metallic:    0.02,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:        "stasisvat_glass",
				BaseColor:   math3d.Vec4{X: float32(pal.glassColor[0]), Y: float32(pal.glassColor[1]), Z: float32(pal.glassColor[2]), W: float32(pal.glassColor[3])},
				Roughness:   0.08,
				Metallic:    0.04,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	hasEmissive := false

	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		if e.mat.Emissive.X > 0 || e.mat.Emissive.Y > 0 || e.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		matID := uint32(len(parts))
		matNames = append(matNames, e.mat.Name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.WithArea(e.sub.positions, e.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("stasisvat")
	if err := root.AddChild(node); err != nil {
		return nil, mstsvReport{}, fmt.Errorf("gen mesh stasis: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"stasisvat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "stasisvat",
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

	rep := mstsvReport{
		Style:       cfg.style,
		Material:    cfg.material,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Lit:         cfg.lit,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mstsvCleanVec3(bMin),
		BoundsMax:   mstsvCleanVec3(bMax),
	}
	return built, rep, nil
}

func mstsvWriteGLB(outPath string, opts mstsvOptions) (mstsvReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mstsvReport{}, errors.New("gen mesh stasis: output path is required")
	}

	built, rep, err := mstsvBuild(opts)
	if err != nil {
		return mstsvReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstsvReport{}, fmt.Errorf("gen mesh stasis: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mstsvReport{}, fmt.Errorf("gen mesh stasis: mkdir: %w", err)
	}
	if err := mstsvWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstsvReport{}, fmt.Errorf("gen mesh stasis: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Shared Anatomical Components ---

// mstsvAddBoltedCollar builds a heavy flanged collar ring with perimeter hex bolts and gasket seal.
func mstsvAddBoltedCollar(m *mstsvMaterials, y0, y1, innerR, outerR float64, boltCount int, segs int) {
	h := y1 - y0
	m.collar.addHollowCylinder(0, y0, y1, outerR, innerR, segs)
	// Stepped outer flange lip.
	lipH := h * 0.34
	m.collar.addHollowCylinder(0, y0+(h-lipH)*0.5, y0+(h+lipH)*0.5, outerR*1.07, outerR*0.97, segs)
	// Rubber gasket ring along inner glass seat.
	m.hose.addTubeRing(0, y0+h*0.5, 0, innerR*1.01, h*0.18, segs, 8)

	// Perimeter hex bolts on top and bottom faces of the collar.
	boltR := (outerR - innerR) * 0.22
	if boltR < 0.012 {
		boltR = 0.012
	}
	boltH := h * 0.20
	boltRingR := (innerR + outerR) * 0.52
	for i := 0; i < boltCount; i++ {
		ang := float64(i) * (2 * math.Pi / float64(boltCount))
		bx := math.Cos(ang) * boltRingR
		bz := math.Sin(ang) * boltRingR
		m.steel.addCylinder([3]float64{bx, y1, bz}, [3]float64{bx, y1 + boltH, bz}, boltR, boltR, 6, true, true)
		m.steel.addCylinder([3]float64{bx, y0 - boltH, bz}, [3]float64{bx, y0, bz}, boltR, boltR, 6, true, true)
	}
}

// mstsvAddFluidAndBubbles builds the translucent cylindrical glass shell, inner nutrient fluid column,
// backlight emitter ring, and deterministic suspended bubble streams.
func mstsvAddFluidAndBubbles(m *mstsvMaterials, rng *mstsvRNG, y0, y1, glassR float64, bubbleCount int) {
	fluidR := glassR * 0.90
	fluidTop := y0 + (y1-y0)*0.94

	// Outer cylindrical containment glass (uncapped open tube seated inside collars).
	m.glass.addCylinder([3]float64{0, y0, 0}, [3]float64{0, y1, 0}, glassR, glassR, 32, false, false)

	// Inner suspension fluid column with capped meniscus top.
	m.fluid.addCylinder([3]float64{0, y0 + 0.01, 0}, [3]float64{0, fluidTop, 0}, fluidR, fluidR, 28, true, true)

	// Internal floor and ceiling glow diffuser rings.
	m.screen.addTubeRing(0, y0+0.02, 0, fluidR*0.72, glassR*0.045, 24, 8)
	m.screen.addTubeRing(0, y1-0.02, 0, fluidR*0.72, glassR*0.035, 24, 8)

	// Rising suspended bubbles arranged in organic helical streams.
	h := fluidTop - y0
	for i := 0; i < bubbleCount; i++ {
		t := rng.rangeF(0.06, 0.94)
		ang := rng.rangeF(0, 2*math.Pi)
		rad := fluidR * rng.rangeF(0.32, 0.84)
		by := y0 + t*h
		bx := math.Cos(ang) * rad
		bz := math.Sin(ang) * rad
		br := glassR * rng.rangeF(0.022, 0.062)
		m.fluid.addSphere(bx, by, bz, br, br*rng.rangeF(0.88, 1.12), br, 6, 8)
	}
}

// mstsvAddMonitorConsole builds a glowing bio-status monitor console with angled bezel,
// recessed emissive display, keypad buttons, and tri-LED indicator bar.
func mstsvAddMonitorConsole(m *mstsvMaterials, cx, cy, cz, yaw, w, h, d float64, standBaseY float64) {
	// Pedestal support column down to standBaseY.
	if cy-h*0.45 > standBaseY+0.01 {
		postR := math.Min(w, d) * 0.18
		if postR < 0.025 {
			postR = 0.025
		}
		m.collar.addCylinder([3]float64{cx, standBaseY, cz}, [3]float64{cx, cy - h*0.35, cz}, postR*1.2, postR, 12, true, true)
		m.chassis.addCylinder([3]float64{cx, standBaseY, cz}, [3]float64{cx, standBaseY + 0.04, cz}, postR*2.2, postR*1.8, 12, true, true)
	}

	pitch := -0.34 // tilted slightly upward toward viewer
	// Outer housing bezel.
	m.collar.addAngledPanel(cx, cy, cz, w, h, d, pitch, yaw)
	// Glowing bio-status screen face proud of front bezel.
	fwdX := math.Sin(yaw) * math.Cos(pitch)
	fwdY := -math.Sin(pitch)
	fwdZ := math.Cos(yaw) * math.Cos(pitch)
	upX := math.Sin(yaw) * math.Sin(pitch)
	upY := math.Cos(pitch)
	upZ := math.Cos(yaw) * math.Sin(pitch)

	scrOff := d*0.5 + 0.004
	scrUp := h * 0.08
	m.screen.addAngledPanel(
		cx+fwdX*scrOff+upX*scrUp,
		cy+fwdY*scrOff+upY*scrUp,
		cz+fwdZ*scrOff+upZ*scrUp,
		w*0.82, h*0.56, 0.012,
		pitch, yaw,
	)

	// Three status LEDs along the lower bezel strip.
	rightX := math.Cos(yaw)
	rightZ := -math.Sin(yaw)
	ledDown := -h * 0.32
	ledOff := d*0.5 + 0.008
	for i := -1; i <= 1; i++ {
		lat := float64(i) * w * 0.22
		lx := cx + fwdX*ledOff + upX*ledDown + rightX*lat
		ly := cy + fwdY*ledOff + upY*ledDown
		lz := cz + fwdZ*ledOff + upZ*ledDown + rightZ*lat
		m.led.addSphere(lx, ly, lz, w*0.045, w*0.045, w*0.045, 6, 8)
	}
}

// mstsvAddPressureCanister builds a pressurized nutrient/gas cylinder with hemispherical endcaps,
// mounting straps, top valve assembly, and a curved nutrient feed hose to targetPt.
func mstsvAddPressureCanister(m *mstsvMaterials, bx, by, bz, radius, bodyH float64, hoseTarget [3]float64, hoseMid [3]float64, hoseR float64) {
	// Main canister cylinder and rounded domes.
	m.canister.addCylinder([3]float64{bx, by + radius, bz}, [3]float64{bx, by + radius + bodyH, bz}, radius, radius, 16, false, false)
	m.canister.addSphere(bx, by+radius, bz, radius, radius*0.75, radius, 8, 14)
	m.canister.addSphere(bx, by+radius+bodyH, bz, radius, radius*0.75, radius, 8, 14)

	// Two steel clamping bands around the canister.
	for _, frac := range []float64{0.26, 0.74} {
		sy := by + radius + bodyH*frac
		m.steel.addTubeRing(bx, sy, bz, radius*1.03, radius*0.11, 16, 6)
	}

	// Valve neck and handwheel collar at the top.
	valveBase := by + radius*1.72 + bodyH
	valveTop := valveBase + radius*0.75
	m.steel.addCylinder([3]float64{bx, valveBase, bz}, [3]float64{bx, valveTop, bz}, radius*0.30, radius*0.24, 10, true, true)
	m.collar.addTubeRing(bx, valveTop, bz, radius*0.42, radius*0.10, 12, 6)

	// Curved flexible nutrient feed hose from canister valve to vat manifold.
	p0 := [3]float64{bx, valveTop, bz}
	p1 := [3]float64{bx, valveTop + radius*0.9, bz}
	pts := mstsvSampleCubicBezier(p0, p1, hoseMid, hoseTarget, 12)
	m.hose.addCurveTube(pts, hoseR, 8)

	// Brass/steel fitting collars at both hose ends.
	m.steel.addSphere(p0[0], p0[1], p0[2], hoseR*1.45, hoseR*1.45, hoseR*1.45, 6, 8)
	m.steel.addSphere(hoseTarget[0], hoseTarget[1], hoseTarget[2], hoseR*1.45, hoseR*1.45, hoseR*1.45, 6, 8)
}

// --- Style 1: Alien Specimen Bio-Pod ---

func mstsvBuildBioPod(cfg mstsvNormalizedOpts, rng *mstsvRNG, m *mstsvMaterials) {
	span := math.Min(cfg.width, cfg.depth)
	h := cfg.height
	glassR := span * 0.28
	baseTop := h * 0.22
	tankBot := baseTop + h*0.05
	tankTop := h * 0.80
	domeTop := h * 0.94

	// Sculpted hexagonal lower plinth with tiered chamfered base.
	m.chassis.addCylinder([3]float64{0, 0, 0}, [3]float64{0, baseTop * 0.42, 0}, span*0.44, span*0.38, 6, true, true)
	m.collar.addCylinder([3]float64{0, baseTop * 0.42, 0}, [3]float64{0, baseTop, 0}, span*0.37, glassR*1.18, 12, true, true)

	// Three sweeping tripod stabilizer legs anchored to the floor.
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3.0) + math.Pi/6.0
		footR := span * 0.48
		hipR := glassR * 1.12
		foot := [3]float64{math.Cos(ang) * footR, 0.03, math.Sin(ang) * footR}
		knee := [3]float64{math.Cos(ang) * (footR * 0.86), baseTop * 0.55, math.Sin(ang) * (footR * 0.86)}
		hip := [3]float64{math.Cos(ang) * hipR, baseTop * 1.04, math.Sin(ang) * hipR}
		m.collar.addOrientedBox(foot, knee, span*0.075, span*0.065)
		m.collar.addOrientedBox(knee, hip, span*0.068, span*0.058)
		m.steel.addCylinder([3]float64{foot[0], 0, foot[2]}, [3]float64{foot[0], 0.045, foot[2]}, span*0.075, span*0.065, 8, true, true)
		// Hydraulic piston rod.
		m.steel.addCylinder(
			[3]float64{math.Cos(ang) * (footR * 0.72), baseTop * 0.14, math.Sin(ang) * (footR * 0.72)},
			[3]float64{math.Cos(ang) * (hipR * 1.02), baseTop * 0.88, math.Sin(ang) * (hipR * 1.02)},
			span*0.018, span*0.018, 8, true, true,
		)
	}

	// Heavy bolted lower & upper collar rings.
	mstsvAddBoltedCollar(m, baseTop, tankBot, glassR*0.96, glassR*1.20, 12, 24)
	mstsvAddBoltedCollar(m, tankTop, tankTop+h*0.055, glassR*0.96, glassR*1.20, 12, 24)

	// Translucent cylindrical fluid tank + suspended bubbles.
	mstsvAddFluidAndBubbles(m, rng, tankBot, tankTop, glassR, 28)

	// Domed alien bio-pod upper cap with extraction spire and top status ring.
	capBase := tankTop + h*0.055
	m.chassis.addSphere(0, capBase, 0, glassR*1.12, domeTop-capBase, glassR*1.12, 10, 20)
	m.steel.addCylinder([3]float64{0, domeTop - 0.03, 0}, [3]float64{0, h, 0}, glassR*0.18, glassR*0.09, 12, true, true)
	m.led.addTubeRing(0, capBase+0.02, 0, glassR*1.08, glassR*0.032, 20, 8)

	// Three vertical curved reinforcement ribs cradling the pod.
	ribR := glassR * 1.17
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3.0) + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := [][3]float64{
			{ca * ribR, tankBot - 0.02, sa * ribR},
			{ca * (ribR * 1.08), tankBot + (tankTop-tankBot)*0.33, sa * (ribR * 1.08)},
			{ca * (ribR * 1.08), tankBot + (tankTop-tankBot)*0.67, sa * (ribR * 1.08)},
			{ca * ribR, tankTop + 0.02, sa * ribR},
		}
		m.collar.addCurveTube(pts, glassR*0.055, 8)
		// Mid-span clamp collar & status LED.
		midY := (tankBot + tankTop) * 0.5
		m.steel.addSphere(ca*(ribR*1.08), midY, sa*(ribR*1.08), glassR*0.08, glassR*0.09, glassR*0.08, 6, 8)
		m.led.addSphere(ca*(ribR*1.16), midY, sa*(ribR*1.16), glassR*0.03, glassR*0.03, glassR*0.03, 6, 8)
	}

	// Suspended alien specimen silhouette inside the fluid.
	mstsvAddAlienSpecimen(m, rng, tankBot, tankTop, glassR)

	// Twin side-mounted nutrient pressure canisters with sweeping feed hoses.
	canR := span * 0.078
	canH := h * 0.24
	for _, side := range []float64{-1, 1} {
		cx := side * (glassR + canR*1.65)
		cz := -glassR * 0.42
		target := [3]float64{side * glassR * 1.06, tankTop + h*0.02, -glassR * 0.22}
		mid := [3]float64{cx * 1.18, (tankBot + tankTop) * 0.62, cz * 1.15}
		mstsvAddPressureCanister(m, cx, baseTop*0.38, cz, canR, canH, target, mid, span*0.020)
		// Support bracket linking canister to lower plinth.
		m.collar.addOrientedBox(
			[3]float64{side * glassR * 0.95, baseTop * 0.72, cz * 0.65},
			[3]float64{cx, baseTop*0.38 + canR + canH*0.5, cz},
			canR*0.7, canR*0.6,
		)
	}

	// Front glowing bio-status monitor console.
	monZ := glassR*1.32 + span*0.08
	mstsvAddMonitorConsole(m, 0, baseTop+h*0.16, monZ, 0, span*0.32, h*0.11, span*0.075, 0)
}

func mstsvAddAlienSpecimen(m *mstsvMaterials, rng *mstsvRNG, tankBot, tankTop, glassR float64) {
	midY := (tankBot + tankTop) * 0.52
	spanH := tankTop - tankBot
	yaw := rng.rangeF(-0.35, 0.35)
	ca, sa := math.Cos(yaw), math.Sin(yaw)

	// Elongated swept alien cranium dome.
	headY := midY + spanH*0.18
	m.specimen.addSphere(0, headY, 0, glassR*0.24, spanH*0.13, glassR*0.32, 10, 14)
	// Swept occipital crest.
	crest := [3]float64{-sa * glassR * 0.20, headY + spanH*0.07, -ca * glassR * 0.20}
	m.specimen.addSphere(crest[0], crest[1], crest[2], glassR*0.16, spanH*0.08, glassR*0.24, 8, 12)

	// Segmented ribbed thorax and curled abdomen.
	m.specimen.addSphere(0, midY-spanH*0.01, 0, glassR*0.22, spanH*0.16, glassR*0.20, 10, 14)
	m.specimen.addSphere(sa*glassR*0.05, midY-spanH*0.17, ca*glassR*0.05, glassR*0.15, spanH*0.10, glassR*0.16, 8, 12)

	// Four sweeping curved alien tendrils hanging into the lower fluid.
	for i := 0; i < 4; i++ {
		ang := yaw + float64(i)*(math.Pi*0.5) + math.Pi*0.25
		rad := glassR * 0.24
		p0 := [3]float64{math.Cos(ang) * rad * 0.55, midY - spanH*0.14, math.Sin(ang) * rad * 0.55}
		p1 := [3]float64{math.Cos(ang) * rad * 1.15, midY - spanH*0.24, math.Sin(ang) * rad * 1.15}
		p2 := [3]float64{math.Cos(ang+0.35) * rad * 0.90, midY - spanH*0.34, math.Sin(ang+0.35) * rad * 0.90}
		p3 := [3]float64{math.Cos(ang+0.55) * rad * 0.45, tankBot + spanH*0.08, math.Sin(ang+0.55) * rad * 0.45}
		pts := mstsvSampleCubicBezier(p0, p1, p2, p3, 10)
		m.specimen.addCurveTube(pts, glassR*0.036, 7)
	}

	// Dorsal nutrient/sensor tether cables anchoring specimen to top collar.
	for _, s := range []float64{-1, 1} {
		p0 := [3]float64{s * glassR * 0.14, tankTop - 0.01, -glassR * 0.12}
		p1 := [3]float64{s * glassR * 0.18, headY + spanH*0.10, -glassR * 0.14}
		p2 := [3]float64{s * glassR * 0.10, headY - spanH*0.02, -glassR * 0.06}
		p3 := [3]float64{s * glassR * 0.08, midY + spanH*0.04, 0}
		m.hose.addCurveTube(mstsvSampleCubicBezier(p0, p1, p2, p3, 8), glassR*0.015, 6)
	}
}

// --- Style 2: Sci-Fi Cloning Vat Tank ---

func mstsvBuildCloningVat(cfg mstsvNormalizedOpts, rng *mstsvRNG, m *mstsvMaterials) {
	span := math.Min(cfg.width, cfg.depth)
	h := cfg.height
	glassR := span * 0.30
	baseTop := h * 0.16
	tankBot := baseTop + h*0.055
	tankTop := h * 0.80
	crownBot := tankTop + h*0.055
	crownTop := h * 0.94

	// Tiered octagonal laboratory plinth with recessed steel trim ring.
	m.chassis.addCylinder([3]float64{0, 0, 0}, [3]float64{0, baseTop * 0.45, 0}, span*0.49, span*0.46, 8, true, true)
	m.collar.addCylinder([3]float64{0, baseTop * 0.45, 0}, [3]float64{0, baseTop, 0}, span*0.42, glassR*1.20, 16, true, true)
	m.steel.addTubeRing(0, baseTop*0.46, 0, span*0.44, h*0.012, 24, 6)

	// Heavy bolted bottom and top collar rings (16 perimeter bolts each).
	mstsvAddBoltedCollar(m, baseTop, tankBot, glassR*0.96, glassR*1.22, 16, 28)
	mstsvAddBoltedCollar(m, tankTop, crownBot, glassR*0.96, glassR*1.22, 16, 28)

	// Translucent cylindrical fluid tank + rising micro-bubbles.
	mstsvAddFluidAndBubbles(m, rng, tankBot, tankTop, glassR, 34)

	// Overhead cloning manifold crown, breather cap, and status halo.
	m.chassis.addCylinder([3]float64{0, crownBot, 0}, [3]float64{0, crownTop, 0}, glassR*1.16, glassR*0.96, 16, true, true)
	m.collar.addCylinder([3]float64{0, crownTop, 0}, [3]float64{0, h, 0}, glassR*0.46, glassR*0.34, 14, true, true)
	m.led.addTubeRing(0, crownBot+(crownTop-crownBot)*0.55, 0, glassR*1.08, h*0.011, 24, 8)

	// Four vertical reinforcement ribs around the cylinder with mid-height clamp rings.
	ribR := glassR * 1.18
	for i := 0; i < 4; i++ {
		ang := float64(i)*(math.Pi*0.5) + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx, rz := ca*ribR, sa*ribR
		m.collar.addCylinder([3]float64{rx, baseTop * 0.65, rz}, [3]float64{rx, crownTop * 0.98, rz}, glassR*0.055, glassR*0.055, 10, true, true)
		// Vertical steel guide rail beside each rib.
		m.steel.addCylinder([3]float64{ca * (ribR * 1.07), tankBot, sa * (ribR * 1.07)}, [3]float64{ca * (ribR * 1.07), tankTop, sa * (ribR * 1.07)}, glassR*0.020, glassR*0.020, 8, true, true)
		// Clamp brackets at 1/3 and 2/3 tank height.
		for _, frac := range []float64{0.33, 0.67} {
			cy := tankBot + (tankTop-tankBot)*frac
			m.steel.addSphere(rx, cy, rz, glassR*0.085, glassR*0.070, glassR*0.085, 6, 8)
		}
	}
	// Mid-height horizontal reinforcement ring.
	m.collar.addTubeRing(0, (tankBot+tankTop)*0.5, 0, ribR*1.01, glassR*0.032, 28, 8)

	// Suspended humanoid clone silhouette inside the vat.
	mstsvAddHumanoidClone(m, rng, tankBot, tankTop, glassR)

	// Twin rear-flank vertical nutrient canisters in steel cradles with hoses to top & bottom collars.
	canR := span * 0.075
	canH := h * 0.34
	for _, side := range []float64{-1, 1} {
		cx := side * (glassR + canR*1.55)
		cz := -glassR * 0.68
		target := [3]float64{side * glassR * 1.06, crownBot + (crownTop-crownBot)*0.45, -glassR * 0.38}
		mid := [3]float64{cx * 1.12, tankTop * 0.86, cz * 1.08}
		mstsvAddPressureCanister(m, cx, baseTop*0.42, cz, canR, canH, target, mid, span*0.019)

		// Lower return feed hose from canister base into lower collar manifold.
		lowPts := mstsvSampleCubicBezier(
			[3]float64{cx, baseTop*0.42 + canR, cz},
			[3]float64{cx, baseTop * 0.45, cz * 0.55},
			[3]float64{side * glassR * 1.24, baseTop * 0.85, -glassR * 0.35},
			[3]float64{side * glassR * 1.08, baseTop + (tankBot-baseTop)*0.5, -glassR * 0.30},
			8,
		)
		m.hose.addCurveTube(lowPts, span*0.016, 7)
	}

	// Front freestanding glowing bio-status monitor console.
	monZ := glassR*1.36 + span*0.08
	mstsvAddMonitorConsole(m, 0, baseTop+h*0.24, monZ, 0, span*0.34, h*0.12, span*0.075, 0)
}

func mstsvAddHumanoidClone(m *mstsvMaterials, rng *mstsvRNG, tankBot, tankTop, glassR float64) {
	spanH := tankTop - tankBot
	centerY := tankBot + spanH*0.52
	driftYaw := rng.rangeF(-0.22, 0.22)
	ca, sa := math.Cos(driftYaw), math.Sin(driftYaw)
	rot := func(x, y, z float64) [3]float64 {
		return [3]float64{x*ca - z*sa, y, x*sa + z*ca}
	}

	// Head and neck.
	headP := rot(0, centerY+spanH*0.25, 0.02*glassR)
	m.specimen.addSphere(headP[0], headP[1], headP[2], glassR*0.16, spanH*0.075, glassR*0.17, 10, 12)
	m.specimen.addCylinder(rot(0, centerY+spanH*0.16, 0), rot(0, centerY+spanH*0.20, 0), glassR*0.075, glassR*0.070, 8, true, true)

	// Torso (chest + waist + pelvis).
	chestP := rot(0, centerY+spanH*0.08, 0)
	m.specimen.addSphere(chestP[0], chestP[1], chestP[2], glassR*0.22, spanH*0.12, glassR*0.15, 10, 14)
	pelvisP := rot(0, centerY-spanH*0.06, 0)
	m.specimen.addSphere(pelvisP[0], pelvisP[1], pelvisP[2], glassR*0.18, spanH*0.08, glassR*0.14, 8, 12)

	// Floating arms (slightly bent forward in zero-g suspension).
	for _, s := range []float64{-1, 1} {
		sh := rot(s*glassR*0.24, centerY+spanH*0.13, 0)
		el := rot(s*glassR*0.30, centerY+spanH*0.02, glassR*0.08)
		wr := rot(s*glassR*0.22, centerY-spanH*0.06, glassR*0.16)
		m.specimen.addCylinder(sh, el, glassR*0.065, glassR*0.055, 8, true, true)
		m.specimen.addCylinder(el, wr, glassR*0.055, glassR*0.044, 8, true, true)
		m.specimen.addSphere(el[0], el[1], el[2], glassR*0.058, glassR*0.058, glassR*0.058, 6, 8)
	}

	// Floating legs (relaxed bent knees).
	for _, s := range []float64{-1, 1} {
		hip := rot(s*glassR*0.11, centerY-spanH*0.09, 0)
		knee := rot(s*glassR*0.13, centerY-spanH*0.22, glassR*0.09)
		ankle := rot(s*glassR*0.11, centerY-spanH*0.35, -glassR*0.02)
		m.specimen.addCylinder(hip, knee, glassR*0.082, glassR*0.066, 8, true, true)
		m.specimen.addCylinder(knee, ankle, glassR*0.066, glassR*0.048, 8, true, true)
		m.specimen.addSphere(knee[0], knee[1], knee[2], glassR*0.068, glassR*0.068, glassR*0.068, 6, 8)
	}

	// Breathing mask & twin overhead umbilical hoses.
	maskP := rot(0, centerY+spanH*0.23, glassR*0.15)
	m.collar.addSphere(maskP[0], maskP[1], maskP[2], glassR*0.08, glassR*0.07, glassR*0.07, 6, 8)
	hosePts := mstsvSampleCubicBezier(
		maskP,
		rot(0, centerY+spanH*0.30, glassR*0.28),
		rot(0, tankTop-spanH*0.10, glassR*0.22),
		rot(0, tankTop-0.01, glassR*0.10),
		10,
	)
	m.hose.addCurveTube(hosePts, glassR*0.018, 7)

	// Lower umbilical tether to tank floor.
	lowPts := mstsvSampleCubicBezier(
		rot(0, centerY-spanH*0.04, -glassR*0.12),
		rot(0, centerY-spanH*0.18, -glassR*0.22),
		rot(0, tankBot+spanH*0.14, -glassR*0.18),
		rot(0, tankBot+0.01, -glassR*0.08),
		8,
	)
	m.hose.addCurveTube(lowPts, glassR*0.016, 6)
}

// --- Style 3: Industrial Hazmat Specimen Containment Chamber ---

func mstsvBuildHazmatChamber(cfg mstsvNormalizedOpts, rng *mstsvRNG, m *mstsvMaterials) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height
	span := math.Min(w, d)
	glassR := span * 0.27
	skidH := h * 0.14
	tankBot := skidH + h*0.065
	tankTop := h * 0.78
	capBot := tankTop + h*0.065
	capTop := h * 0.92

	// Heavy industrial rectangular skid base with forklift pockets and corner bumper pads.
	m.chassis.addBox(0, skidH*0.62, 0, w*0.92, skidH*0.56, d*0.92)
	// Two heavy longitudinal skid rails creating forklift channels underneath.
	for _, sx := range []float64{-1, 1} {
		m.collar.addBox(sx*w*0.36, skidH*0.18, 0, w*0.18, skidH*0.36, d*0.96)
	}
	// Four corner steel anchor plates & protective corner bumpers.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.steel.addBox(sx*w*0.46, skidH*0.58, sz*d*0.46, w*0.09, skidH*0.64, d*0.09)
		}
	}

	// Heavy industrial bolted bottom and top pressure-vessel collar rings.
	mstsvAddBoltedCollar(m, skidH, tankBot, glassR*0.95, glassR*1.26, 16, 24)
	mstsvAddBoltedCollar(m, tankTop, capBot, glassR*0.95, glassR*1.26, 16, 24)

	// Translucent cylindrical containment tank + dense bubble plumes.
	mstsvAddFluidAndBubbles(m, rng, tankBot, tankTop, glassR, 38)

	// Armored top bulkhead cap with pressure-relief stack, isolation handwheel, and twin beacons.
	m.chassis.addCylinder([3]float64{0, capBot, 0}, [3]float64{0, capTop, 0}, glassR*1.22, glassR*1.12, 16, true, true)
	// Central relief valve column + circular handwheel.
	m.steel.addCylinder([3]float64{0, capTop, 0}, [3]float64{0, h * 0.98, 0}, glassR*0.16, glassR*0.14, 12, true, true)
	m.canister.addTubeRing(0, h*0.97, 0, glassR*0.42, glassR*0.055, 16, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		m.steel.addOrientedBox(
			[3]float64{0, h * 0.97, 0},
			[3]float64{math.Cos(ang) * glassR * 0.42, h * 0.97, math.Sin(ang) * glassR * 0.42},
			glassR*0.04, glassR*0.04,
		)
	}
	// Twin top warning beacons.
	for _, sx := range []float64{-1, 1} {
		bx := sx * glassR * 0.72
		m.collar.addCylinder([3]float64{bx, capTop, 0}, [3]float64{bx, capTop + h*0.025, 0}, glassR*0.13, glassR*0.12, 10, true, true)
		m.led.addSphere(bx, capTop+h*0.045, 0, glassR*0.10, h*0.032, glassR*0.10, 8, 12)
	}

	// Six-rib industrial roll-cage frame with two horizontal armored guard bands.
	cageR := glassR * 1.24
	for i := 0; i < 6; i++ {
		ang := float64(i)*(2*math.Pi/6.0) + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx, rz := ca*cageR, sa*cageR
		m.collar.addCylinder([3]float64{rx, skidH * 0.85, rz}, [3]float64{rx, capTop * 0.98, rz}, glassR*0.062, glassR*0.062, 8, true, true)
	}
	for _, frac := range []float64{0.34, 0.66} {
		gy := tankBot + (tankTop-tankBot)*frac
		m.collar.addTubeRing(0, gy, 0, cageR, glassR*0.042, 24, 8)
	}

	// Suspended hazmat bio-specimen silhouette (armored organic chrysalis with probe tethers).
	mstsvAddHazmatSpecimen(m, rng, tankBot, tankTop, glassR)

	// Four industrial pressure canisters (2 per side) in bolted racks with braided hoses.
	canR := span * 0.068
	canH := h * 0.30
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (w*0.36 + canR*0.15)
			cz := sz * d * 0.24
			target := [3]float64{sx * glassR * 1.12, capBot + (capTop-capBot)*0.4, sz * glassR * 0.45}
			mid := [3]float64{cx * 1.06, tankTop * 0.85, cz * 0.95}
			mstsvAddPressureCanister(m, cx, skidH*0.90, cz, canR, canH, target, mid, span*0.017)
		}
		// Side canister rack rail connecting front & rear canisters.
		m.collar.addOrientedBox(
			[3]float64{sx * w * 0.36, skidH*0.90 + canR + canH*0.5, -d * 0.28},
			[3]float64{sx * w * 0.36, skidH*0.90 + canR + canH*0.5, d * 0.28},
			canR*0.45, canR*0.45,
		)
	}

	// Front ruggedized armored bio-status monitor box.
	monZ := d*0.42 + span*0.04
	mstsvAddMonitorConsole(m, 0, skidH+h*0.24, monZ, 0, span*0.34, h*0.13, span*0.09, skidH*0.85)
}

func mstsvAddHazmatSpecimen(m *mstsvMaterials, rng *mstsvRNG, tankBot, tankTop, glassR float64) {
	spanH := tankTop - tankBot
	midY := tankBot + spanH*0.50

	// Central mutated organic chrysalis core.
	m.specimen.addSphere(0, midY, 0, glassR*0.28, spanH*0.22, glassR*0.26, 10, 14)

	// Seeded organic bio-nodules clustered around the core.
	for i := 0; i < 6; i++ {
		ang := rng.rangeF(0, 2*math.Pi)
		dy := rng.rangeF(-0.15, 0.15) * spanH
		rad := glassR * rng.rangeF(0.16, 0.26)
		nr := glassR * rng.rangeF(0.08, 0.14)
		m.specimen.addSphere(math.Cos(ang)*rad, midY+dy, math.Sin(ang)*rad, nr, nr*1.15, nr, 8, 10)
	}

	// Steel containment sample probes anchoring specimen from upper & lower bulkheads.
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2 * math.Pi / 3.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.steel.addCylinder(
			[3]float64{ca * glassR * 0.22, tankTop - 0.01, sa * glassR * 0.22},
			[3]float64{ca * glassR * 0.12, midY + spanH*0.16, sa * glassR * 0.12},
			glassR*0.018, glassR*0.014, 6, true, true,
		)
		m.steel.addCylinder(
			[3]float64{ca * glassR * 0.22, tankBot + 0.01, sa * glassR * 0.22},
			[3]float64{ca * glassR * 0.12, midY - spanH*0.16, sa * glassR * 0.12},
			glassR*0.018, glassR*0.014, 6, true, true,
		)
	}
}

// --- Deterministic PRNG & Math Helpers ---

type mstsvRNG struct {
	state uint64
}

func mstsvNewRNG(seed int64) *mstsvRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mstsvRNG{state: s}
}

func (r *mstsvRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mstsvRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mstsvRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func mstsvSampleCubicBezier(p0, p1, p2, p3 [3]float64, steps int) [][3]float64 {
	if steps < 2 {
		steps = 2
	}
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1 - t
		b0 := u * u * u
		b1 := 3 * u * u * t
		b2 := 3 * u * t * t
		b3 := t * t * t
		pts[i] = [3]float64{
			b0*p0[0] + b1*p1[0] + b2*p2[0] + b3*p3[0],
			b0*p0[1] + b1*p1[1] + b2*p2[1] + b3*p3[1],
			b0*p0[2] + b1*p1[2] + b2*p2[2] + b3*p3[2],
		}
	}
	return pts
}

func mstsvCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mstsvNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mstsvCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mstsvDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mstsvOrthoBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(mstsvDot3(dir, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := mstsvNormalize3(mstsvCross3(up, dir))
	v := mstsvNormalize3(mstsvCross3(dir, u))
	return u, v
}

// --- Submesh Builder & Primitives ---

type mstsvSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mstsvSubmesh) addVertex(p, n [3]float64, u, v float64) uint32 {
	nn := mstsvNormalize3(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mstsvSubmesh) addQuad(p0, p1, p2, p3, n [3]float64) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func (s *mstsvSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	s.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	s.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	s.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	s.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

func (s *mstsvSubmesh) addOrientedBox(p0, p1 [3]float64, w, h float64) {
	d := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if l < 1e-8 {
		return
	}
	dir := [3]float64{d[0] / l, d[1] / l, d[2] / l}
	u, v := mstsvOrthoBasis(dir)
	hw, hh := w*0.5, h*0.5

	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			base[0] + u[0]*su + v[0]*sv,
			base[1] + u[1]*su + v[1]*sv,
			base[2] + u[2]*su + v[2]*sv,
		}
	}

	a0 := pt(p0, -hw, -hh)
	a1 := pt(p0, hw, -hh)
	a2 := pt(p0, hw, hh)
	a3 := pt(p0, -hw, hh)
	b0 := pt(p1, -hw, -hh)
	b1 := pt(p1, hw, -hh)
	b2 := pt(p1, hw, hh)
	b3 := pt(p1, -hw, hh)

	s.addQuad(a0, a1, b1, b0, [3]float64{-v[0], -v[1], -v[2]})
	s.addQuad(a1, a2, b2, b1, u)
	s.addQuad(a2, a3, b3, b2, v)
	s.addQuad(a3, a0, b0, b3, [3]float64{-u[0], -u[1], -u[2]})
	s.addQuad(a3, a2, a1, a0, [3]float64{-dir[0], -dir[1], -dir[2]})
	s.addQuad(b0, b1, b2, b3, dir)
}

func (s *mstsvSubmesh) addAngledPanel(cx, cy, cz, w, h, d, pitch, yaw float64) {
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cyw, syw := math.Cos(yaw), math.Sin(yaw)

	right := [3]float64{cyw, 0, -syw}
	up := [3]float64{syw * sp, cp, cyw * sp}
	fwd := [3]float64{syw * cp, -sp, cyw * cp}

	hw, hh, hd := w*0.5, h*0.5, d*0.5
	pt := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			cx + right[0]*sx + up[0]*sy + fwd[0]*sz,
			cy + right[1]*sx + up[1]*sy + fwd[1]*sz,
			cz + right[2]*sx + up[2]*sy + fwd[2]*sz,
		}
	}

	f00, f10, f11, f01 := pt(-hw, -hh, hd), pt(hw, -hh, hd), pt(hw, hh, hd), pt(-hw, hh, hd)
	b00, b10, b11, b01 := pt(-hw, -hh, -hd), pt(hw, -hh, -hd), pt(hw, hh, -hd), pt(-hw, hh, -hd)

	s.addQuad(f00, f10, f11, f01, fwd)
	s.addQuad(b10, b00, b01, b11, [3]float64{-fwd[0], -fwd[1], -fwd[2]})
	s.addQuad(f10, b10, b11, f11, right)
	s.addQuad(b00, f00, f01, b01, [3]float64{-right[0], -right[1], -right[2]})
	s.addQuad(f01, f11, b11, b01, up)
	s.addQuad(b00, b10, f10, f00, [3]float64{-up[0], -up[1], -up[2]})
}

func (s *mstsvSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	d := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if l < 1e-8 {
		return
	}
	dir := [3]float64{d[0] / l, d[1] / l, d[2] / l}
	u, v := mstsvOrthoBasis(dir)
	slope := (r0 - r1) / l

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		n := mstsvNormalize3([3]float64{
			radDir[0] + dir[0]*slope,
			radDir[1] + dir[1]*slope,
			radDir[2] + dir[2]*slope,
		})
		q0 := [3]float64{p0[0] + radDir[0]*r0, p0[1] + radDir[1]*r0, p0[2] + radDir[2]*r0}
		q1 := [3]float64{p1[0] + radDir[0]*r1, p1[1] + radDir[1]*r1, p1[2] + radDir[2]*r1}
		s.addVertex(q0, n, frac, 0)
		s.addVertex(q1, n, frac, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.indices = append(s.indices, i0, i2, i3, i0, i3, i1)
	}

	if capBot && r0 > 1e-8 {
		nBot := [3]float64{-dir[0], -dir[1], -dir[2]}
		cIdx := s.addVertex(p0, nBot, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * (2 * math.Pi / float64(segs))
			ca, sa := math.Cos(ang), math.Sin(ang)
			q := [3]float64{
				p0[0] + (u[0]*ca+v[0]*sa)*r0,
				p0[1] + (u[1]*ca+v[1]*sa)*r0,
				p0[2] + (u[2]*ca+v[2]*sa)*r0,
			}
			s.addVertex(q, nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if capTop && r1 > 1e-8 {
		cIdx := s.addVertex(p1, dir, 0.5, 0.5)
		ringStart := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * (2 * math.Pi / float64(segs))
			ca, sa := math.Cos(ang), math.Sin(ang)
			q := [3]float64{
				p1[0] + (u[0]*ca+v[0]*sa)*r1,
				p1[1] + (u[1]*ca+v[1]*sa)*r1,
				p1[2] + (u[2]*ca+v[2]*sa)*r1,
			}
			s.addVertex(q, dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.indices = append(s.indices, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (s *mstsvSubmesh) addHollowCylinder(cx, y0, y1, outerR, innerR float64, segs int) {
	if segs < 6 || outerR <= innerR {
		return
	}
	// Outer wall.
	s.addCylinder([3]float64{cx, y0, 0}, [3]float64{cx, y1, 0}, outerR, outerR, segs, false, false)

	// Inner wall (inward normals).
	inStart := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := [3]float64{-ca, 0, -sa}
		s.addVertex([3]float64{cx + ca*innerR, y0, sa * innerR}, n, frac, 0)
		s.addVertex([3]float64{cx + ca*innerR, y1, sa * innerR}, n, frac, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := inStart + uint32(i*2)
		s.indices = append(s.indices, i0, i0+3, i0+1, i0, i0+2, i0+3)
	}

	// Top and bottom annular caps.
	for _, capInfo := range []struct {
		y  float64
		ny float64
	}{{y1, 1}, {y0, -1}} {
		start := uint32(len(s.positions))
		n := [3]float64{0, capInfo.ny, 0}
		for i := 0; i <= segs; i++ {
			frac := float64(i) / float64(segs)
			ang := frac * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			s.addVertex([3]float64{cx + ca*innerR, capInfo.y, sa * innerR}, n, frac, 0)
			s.addVertex([3]float64{cx + ca*outerR, capInfo.y, sa * outerR}, n, frac, 1)
		}
		for i := 0; i < segs; i++ {
			i0 := start + uint32(i*2)
			if capInfo.ny > 0 {
				s.indices = append(s.indices, i0, i0+3, i0+1, i0, i0+2, i0+3)
			} else {
				s.indices = append(s.indices, i0, i0+1, i0+3, i0, i0+3, i0+2)
			}
		}
	}
}

func (s *mstsvSubmesh) addTubeRing(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			p := [3]float64{cx + ct*r, cy + sp*minorR, cz + st*r}
			n := [3]float64{ct * cp, sp, st * cp}
			s.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			s.indices = append(s.indices, a, b+1, b, a, a+1, b+1)
		}
	}
}

func (s *mstsvSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(lonSegs + 1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{cx + nx*rx, cy + ny*ry, cz + nz*rz}
			n := [3]float64{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)}
			s.addVertex(p, n, u, v)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			s.indices = append(s.indices, a, b+1, b, a, a+1, b+1)
		}
	}
}

func (s *mstsvSubmesh) addCurveTube(pts [][3]float64, radius float64, radialSegs int) {
	if len(pts) < 2 || radialSegs < 4 || radius <= 0 {
		return
	}
	nPts := len(pts)
	tangents := make([][3]float64, nPts)
	for i := 0; i < nPts; i++ {
		var d [3]float64
		if i == 0 {
			d = [3]float64{pts[1][0] - pts[0][0], pts[1][1] - pts[0][1], pts[1][2] - pts[0][2]}
		} else if i == nPts-1 {
			d = [3]float64{pts[i][0] - pts[i-1][0], pts[i][1] - pts[i-1][1], pts[i][2] - pts[i-1][2]}
		} else {
			d = [3]float64{pts[i+1][0] - pts[i-1][0], pts[i+1][1] - pts[i-1][1], pts[i+1][2] - pts[i-1][2]}
		}
		tangents[i] = mstsvNormalize3(d)
	}

	uVec, vVec := mstsvOrthoBasis(tangents[0])
	baseIdx := uint32(len(s.positions))
	stride := uint32(radialSegs + 1)

	for i := 0; i < nPts; i++ {
		if i > 0 {
			// Parallel-transport frame to prevent twisting along curved hoses.
			t := tangents[i]
			dot := mstsvDot3(uVec, t)
			uNext := [3]float64{uVec[0] - dot*t[0], uVec[1] - dot*t[1], uVec[2] - dot*t[2]}
			if math.Sqrt(uNext[0]*uNext[0]+uNext[1]*uNext[1]+uNext[2]*uNext[2]) < 1e-6 {
				uVec, vVec = mstsvOrthoBasis(t)
			} else {
				uVec = mstsvNormalize3(uNext)
				vVec = mstsvNormalize3(mstsvCross3(t, uVec))
			}
		}
		vCoord := float64(i) / float64(nPts-1)
		for j := 0; j <= radialSegs; j++ {
			uCoord := float64(j) / float64(radialSegs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := [3]float64{uVec[0]*ca + vVec[0]*sa, uVec[1]*ca + vVec[1]*sa, uVec[2]*ca + vVec[2]*sa}
			p := [3]float64{pts[i][0] + n[0]*radius, pts[i][1] + n[1]*radius, pts[i][2] + n[2]*radius}
			s.addVertex(p, n, uCoord, vCoord)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			s.indices = append(s.indices, a, b+1, b, a, a+1, b+1)
		}
	}
}

func mstsvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-stasisvat-*.tmp")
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
