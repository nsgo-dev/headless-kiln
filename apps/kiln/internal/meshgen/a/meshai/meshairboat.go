package meshai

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
	marbtStyleSwamp  = "swamp"
	marbtStyleRescue = "rescue"
	marbtStyleTour   = "tour"

	marbtDefaultStyle   = marbtStyleSwamp
	marbtDefaultWidth   = 2.5
	marbtDefaultDepth   = 5.6
	marbtDefaultHeight  = 2.4
	marbtDefaultRudders = 0.0
	marbtDefaultSeed    = int64(1)

	marbtMinWidth   = 1.4
	marbtMaxWidth   = 6.0
	marbtMinDepth   = 3.2
	marbtMaxDepth   = 12.0
	marbtMinHeight  = 1.6
	marbtMaxHeight  = 4.5
	marbtMinRudders = -30.0
	marbtMaxRudders = 30.0
)

var MeshairboatCommand = &clikit.Command{
	Name:    "meshairboat",
	Summary: "Generate procedural Everglades swamp fan-propeller airboat, search-and-rescue patrol airboat, and bayou tour airboat GLBs",
	Define:  marbtDefine,
}

type marbtOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Rudders float64
	Lit     bool
	Seed    int64
}

type marbtReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Rudders     float64    `json:"rudders"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type marbtResult struct {
	clikit.Result
	marbtReport
}

func marbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		rudders float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", marbtDefaultStyle, "airboat `style`: swamp, rescue, or tour")
	fs.Float64Var(&width, "width", marbtDefaultWidth, "hull beam `width` in meters (1.4..6.0)")
	fs.Float64Var(&depth, "depth", marbtDefaultDepth, "overall hull `length` in meters (3.2..12.0)")
	fs.Float64Var(&height, "height", marbtDefaultHeight, "overall `height` to fan cage or canopy top in meters (1.6..4.5)")
	fs.Float64Var(&rudders, "rudders", marbtDefaultRudders, "twin air-rudder steering `angle` in degrees (-30..30)")
	fs.BoolVar(&lit, "lit", true, "enable glowing bow LED floodlights and roof strobe beacon")
	fs.Int64Var(&seed, "seed", marbtDefaultSeed, "deterministic PRNG `seed` for propeller phase and deck variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh airboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh airboat needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !marbtValidStyle(styleNorm) {
			return clikit.Usagef("-style must be swamp, rescue, or tour, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < marbtMinWidth || width > marbtMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", marbtMinWidth, marbtMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < marbtMinDepth || depth > marbtMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", marbtMinDepth, marbtMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < marbtMinHeight || height > marbtMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", marbtMinHeight, marbtMaxHeight, height)
		}
		if math.IsNaN(rudders) || math.IsInf(rudders, 0) || rudders < marbtMinRudders || rudders > marbtMaxRudders {
			return clikit.Usagef("-rudders must be in [%.1f, %.1f], got %v", marbtMinRudders, marbtMaxRudders, rudders)
		}

		opts := marbtOptions{
			Style:   styleNorm,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Rudders: rudders,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := marbtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := marbtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshairboat"},
			marbtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, rudders=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Rudders, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func marbtValidStyle(s string) bool {
	switch s {
	case marbtStyleSwamp, marbtStyleRescue, marbtStyleTour:
		return true
	default:
		return false
	}
}

func marbtNormalizeOptions(opts marbtOptions) (marbtOptions, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = marbtDefaultStyle
	}
	if !marbtValidStyle(style) {
		return marbtOptions{}, fmt.Errorf("gen mesh airboat: unsupported style %q", opts.Style)
	}
	w := opts.Width
	if w == 0 {
		w = marbtDefaultWidth
	}
	if math.IsNaN(w) || math.IsInf(w, 0) || w < marbtMinWidth || w > marbtMaxWidth {
		return marbtOptions{}, fmt.Errorf("gen mesh airboat: width must be in [%.1f, %.1f], got %v", marbtMinWidth, marbtMaxWidth, w)
	}
	d := opts.Depth
	if d == 0 {
		d = marbtDefaultDepth
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d < marbtMinDepth || d > marbtMaxDepth {
		return marbtOptions{}, fmt.Errorf("gen mesh airboat: depth must be in [%.1f, %.1f], got %v", marbtMinDepth, marbtMaxDepth, d)
	}
	h := opts.Height
	if h == 0 {
		h = marbtDefaultHeight
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < marbtMinHeight || h > marbtMaxHeight {
		return marbtOptions{}, fmt.Errorf("gen mesh airboat: height must be in [%.1f, %.1f], got %v", marbtMinHeight, marbtMaxHeight, h)
	}
	r := opts.Rudders
	if math.IsNaN(r) || math.IsInf(r, 0) || r < marbtMinRudders || r > marbtMaxRudders {
		return marbtOptions{}, fmt.Errorf("gen mesh airboat: rudders must be in [%.1f, %.1f], got %v", marbtMinRudders, marbtMaxRudders, r)
	}
	return marbtOptions{
		Style:   style,
		Width:   w,
		Depth:   d,
		Height:  h,
		Rudders: r,
		Lit:     opts.Lit,
		Seed:    opts.Seed,
	}, nil
}

type marbtBuilder struct {
	hullPaint   *marbtSubmesh
	aluminum    *marbtSubmesh
	cageSteel   *marbtSubmesh
	engineBlock *marbtSubmesh
	chrome      *marbtSubmesh
	carbonProp  *marbtSubmesh
	upholstery  *marbtSubmesh
	accentTrim  *marbtSubmesh
	floodLight  *marbtSubmesh
	amberBeacon *marbtSubmesh
	lensOff     *marbtSubmesh
	rng         *marbtRNG
}

func marbtNewBuilder(seed int64) *marbtBuilder {
	return &marbtBuilder{
		hullPaint:   &marbtSubmesh{},
		aluminum:    &marbtSubmesh{},
		cageSteel:   &marbtSubmesh{},
		engineBlock: &marbtSubmesh{},
		chrome:      &marbtSubmesh{},
		carbonProp:  &marbtSubmesh{},
		upholstery:  &marbtSubmesh{},
		accentTrim:  &marbtSubmesh{},
		floodLight:  &marbtSubmesh{},
		amberBeacon: &marbtSubmesh{},
		lensOff:     &marbtSubmesh{},
		rng:         marbtNewRNG(seed),
	}
}

type marbtLayout struct {
	W         float64
	D         float64
	H         float64
	HullH     float64
	DeckY     float64
	SternZ    float64
	BowZ      float64
	ChineZ    float64
	PropY     float64
	PropZ     float64
	CageR     float64
	CageDepth float64
	RudderZ   float64
	HelmY     float64
	HelmZ     float64
}

func marbtComputeLayout(cfg marbtOptions) marbtLayout {
	W := cfg.Width
	D := cfg.Depth
	H := cfg.Height
	hullH := math.Min(0.54, math.Max(0.38, H*0.21))
	deckY := 0.14
	sternZ := -D * 0.5
	bowZ := D * 0.5
	chineZ := D * 0.22

	cageR := math.Min(W*0.44, (H-hullH*0.55)*0.48)
	if cageR < 0.55 {
		cageR = 0.55
	}
	propY := hullH + cageR*0.92
	if propY+cageR > H-0.12 {
		propY = H - 0.12 - cageR
	}
	if propY-cageR < deckY+0.12 {
		propY = deckY + 0.12 + cageR
	}
	cageDepth := math.Max(0.32, D*0.07)
	propZ := sternZ + cageDepth*0.65 + 0.22
	rudderZ := sternZ + 0.12

	helmY := hullH + 0.42
	helmZ := propZ + cageDepth*0.5 + D*0.18
	if cfg.Style == marbtStyleTour {
		helmY = hullH + 0.62
		helmZ = propZ + cageDepth*0.5 + D*0.13
	}

	return marbtLayout{
		W:         W,
		D:         D,
		H:         H,
		HullH:     hullH,
		DeckY:     deckY,
		SternZ:    sternZ,
		BowZ:      bowZ,
		ChineZ:    chineZ,
		PropY:     propY,
		PropZ:     propZ,
		CageR:     cageR,
		CageDepth: cageDepth,
		RudderZ:   rudderZ,
		HelmY:     helmY,
		HelmZ:     helmZ,
	}
}

func marbtBuildScene(opts marbtOptions) (*scenemodel.Built, marbtReport, error) {
	cfg, err := marbtNormalizeOptions(opts)
	if err != nil {
		return nil, marbtReport{}, err
	}

	b := marbtNewBuilder(cfg.Seed)
	L := marbtComputeLayout(cfg)

	marbtBuildHull(cfg, L, b)
	marbtBuildEngine(cfg, L, b)
	marbtBuildFanCage(cfg, L, b)
	marbtBuildPropeller(cfg, L, b)
	marbtBuildRudders(cfg, L, b)
	marbtBuildHelm(cfg, L, b)

	switch cfg.Style {
	case marbtStyleSwamp:
		marbtBuildSwampExtras(cfg, L, b)
	case marbtStyleRescue:
		marbtBuildRescueExtras(cfg, L, b)
	case marbtStyleTour:
		marbtBuildTourExtras(cfg, L, b)
	}

	marbtBuildLights(cfg, L, b)

	allSubs := []*marbtSubmesh{
		b.hullPaint, b.aluminum, b.cageSteel, b.engineBlock,
		b.chrome, b.carbonProp, b.upholstery, b.accentTrim,
		b.floodLight, b.amberBeacon, b.lensOff,
	}
	marbtGroundSubmeshes(allSubs)

	hullColor := marbtLinearRGBA(0.18, 0.30, 0.19, 1.0)
	accentColor := marbtLinearRGBA(0.74, 0.58, 0.24, 1.0)
	upholsteryColor := marbtLinearRGBA(0.16, 0.17, 0.19, 1.0)
	accentRough := float32(0.46)
	accentMetal := float32(0.12)
	switch cfg.Style {
	case marbtStyleRescue:
		hullColor = marbtLinearRGBA(0.90, 0.28, 0.06, 1.0)
		accentColor = marbtLinearRGBA(0.94, 0.95, 0.96, 1.0)
		upholsteryColor = marbtLinearRGBA(0.14, 0.15, 0.18, 1.0)
		accentRough = 0.36
		accentMetal = 0.08
	case marbtStyleTour:
		hullColor = marbtLinearRGBA(0.14, 0.36, 0.44, 1.0)
		accentColor = marbtLinearRGBA(0.88, 0.84, 0.72, 1.0)
		upholsteryColor = marbtLinearRGBA(0.68, 0.62, 0.52, 1.0)
		accentRough = 0.78
		accentMetal = 0.02
	}

	matSpecs := []struct {
		sub      *marbtSubmesh
		emissive bool
		mat      scenemodel.Material
	}{
		{
			sub: b.hullPaint,
			mat: scenemodel.Material{
				Name:      "airboat_hull_paint",
				BaseColor: hullColor,
				Roughness: 0.42,
				Metallic:  0.34,
			},
		},
		{
			sub: b.aluminum,
			mat: scenemodel.Material{
				Name:      "airboat_marine_aluminum",
				BaseColor: marbtLinearRGBA(0.70, 0.74, 0.78, 1.0),
				Roughness: 0.32,
				Metallic:  0.86,
			},
		},
		{
			sub: b.cageSteel,
			mat: scenemodel.Material{
				Name:      "airboat_cage_steel",
				BaseColor: marbtLinearRGBA(0.16, 0.18, 0.20, 1.0),
				Roughness: 0.42,
				Metallic:  0.78,
			},
		},
		{
			sub: b.engineBlock,
			mat: scenemodel.Material{
				Name:      "airboat_v8_gunmetal",
				BaseColor: marbtLinearRGBA(0.11, 0.12, 0.14, 1.0),
				Roughness: 0.48,
				Metallic:  0.74,
			},
		},
		{
			sub: b.chrome,
			mat: scenemodel.Material{
				Name:      "airboat_chrome_exhaust",
				BaseColor: marbtLinearRGBA(0.85, 0.87, 0.90, 1.0),
				Roughness: 0.16,
				Metallic:  0.96,
			},
		},
		{
			sub: b.carbonProp,
			mat: scenemodel.Material{
				Name:      "airboat_carbon_propeller",
				BaseColor: marbtLinearRGBA(0.08, 0.09, 0.10, 1.0),
				Roughness: 0.28,
				Metallic:  0.35,
			},
		},
		{
			sub: b.upholstery,
			mat: scenemodel.Material{
				Name:      "airboat_marine_vinyl",
				BaseColor: upholsteryColor,
				Roughness: 0.68,
				Metallic:  0.02,
			},
		},
		{
			sub: b.accentTrim,
			mat: scenemodel.Material{
				Name:      "airboat_accent_trim",
				BaseColor: accentColor,
				Roughness: accentRough,
				Metallic:  accentMetal,
			},
		},
		{
			sub:      b.floodLight,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "airboat_bow_floodlight",
				BaseColor: marbtLinearRGBA(0.96, 0.98, 1.0, 1.0),
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 3.4, Y: 3.6, Z: 3.9},
			},
		},
		{
			sub:      b.amberBeacon,
			emissive: true,
			mat: scenemodel.Material{
				Name:      "airboat_amber_strobe",
				BaseColor: marbtLinearRGBA(1.0, 0.62, 0.10, 1.0),
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 3.2, Y: 1.45, Z: 0.16},
			},
		},
		{
			sub: b.lensOff,
			mat: scenemodel.Material{
				Name:      "airboat_unlit_lens",
				BaseColor: marbtLinearRGBA(0.24, 0.27, 0.30, 1.0),
				Roughness: 0.18,
				Metallic:  0.12,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matSpecs))
	hasEmissive := false
	for _, spec := range matSpecs {
		if len(spec.sub.positions) == 0 {
			continue
		}
		if spec.emissive {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: spec.sub.positions,
				Normals:   spec.sub.normals,
				UVs:       spec.sub.uvs,
				Indices:   authorwinding.FaceOutward(spec.sub.positions, spec.sub.normals, spec.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   spec.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("airboat")
	if err := root.AddChild(node); err != nil {
		return nil, marbtReport{}, fmt.Errorf("gen mesh airboat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"airboat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "airboat",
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

	rep := marbtReport{
		Style:       cfg.Style,
		Width:       cfg.Width,
		Depth:       cfg.Depth,
		Height:      cfg.Height,
		Rudders:     cfg.Rudders,
		Lit:         cfg.Lit,
		HasEmissive: hasEmissive,
		Seed:        cfg.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   marbtCleanVec3(bMin),
		BoundsMax:   marbtCleanVec3(bMax),
	}
	return built, rep, nil
}

func marbtWriteGLB(outPath string, opts marbtOptions) (marbtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return marbtReport{}, errors.New("gen mesh airboat: output path is required")
	}

	built, rep, err := marbtBuildScene(opts)
	if err != nil {
		return marbtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return marbtReport{}, fmt.Errorf("gen mesh airboat: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return marbtReport{}, fmt.Errorf("gen mesh airboat: mkdir: %w", err)
	}
	if err := marbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return marbtReport{}, fmt.Errorf("gen mesh airboat: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Hull: Flat-Bottom Aluminum Swamp Hull with Raked Bow, Gunwales & Deck Ribs
// -----------------------------------------------------------------------------

func marbtBuildHull(cfg marbtOptions, L marbtLayout, b *marbtBuilder) {
	halfW := L.W * 0.5
	botHalfW := halfW * 0.86
	bowHalfW := halfW * 0.72
	bowBotY := L.HullH * 0.66
	wallT := 0.08

	// Flat bottom main hull slab resting cleanly at y = 0.
	b.aluminum.addBox(-botHalfW, 0, L.SternZ, botHalfW, L.DeckY, L.ChineZ)

	// Raked bow wedge: lofted quadrilateral cross-sections from ChineZ to BowZ.
	const bowSegs = 6
	for i := 0; i < bowSegs; i++ {
		t0 := float64(i) / float64(bowSegs)
		t1 := float64(i+1) / float64(bowSegs)
		z0 := L.ChineZ + (L.BowZ-L.ChineZ)*t0
		z1 := L.ChineZ + (L.BowZ-L.ChineZ)*t1

		// Curved upward rake profile.
		rake0 := math.Pow(t0, 1.35)
		rake1 := math.Pow(t1, 1.35)
		yBot0 := bowBotY * rake0
		yBot1 := bowBotY * rake1
		yTop0 := L.HullH + 0.06*t0
		yTop1 := L.HullH + 0.06*t1

		wBot0 := botHalfW + (bowHalfW*0.86-botHalfW)*t0
		wBot1 := botHalfW + (bowHalfW*0.86-botHalfW)*t1
		wTop0 := halfW + (bowHalfW-halfW)*t0
		wTop1 := halfW + (bowHalfW-halfW)*t1

		// Bottom raked hull plate (aluminum).
		b.aluminum.addQuadVec(
			marbtVec3{-wBot0, yBot0, z0},
			marbtVec3{wBot0, yBot0, z0},
			marbtVec3{wBot1, yBot1, z1},
			marbtVec3{-wBot1, yBot1, z1},
		)
		// Forward bow deck top (aluminum).
		b.aluminum.addQuadVec(
			marbtVec3{-wTop0, yTop0, z0},
			marbtVec3{-wTop1, yTop1, z1},
			marbtVec3{wTop1, yTop1, z1},
			marbtVec3{wTop0, yTop0, z0},
		)
		// Starboard raked hull side (painted).
		b.hullPaint.addQuadVec(
			marbtVec3{wBot0, yBot0, z0},
			marbtVec3{wTop0, yTop0, z0},
			marbtVec3{wTop1, yTop1, z1},
			marbtVec3{wBot1, yBot1, z1},
		)
		// Port raked hull side (painted).
		b.hullPaint.addQuadVec(
			marbtVec3{-wBot0, yBot0, z0},
			marbtVec3{-wBot1, yBot1, z1},
			marbtVec3{-wTop1, yTop1, z1},
			marbtVec3{-wTop0, yTop0, z0},
		)
	}
	// Squared-off bow nose plate.
	b.hullPaint.addQuadVec(
		marbtVec3{-bowHalfW * 0.86, bowBotY, L.BowZ},
		marbtVec3{bowHalfW * 0.86, bowBotY, L.BowZ},
		marbtVec3{bowHalfW, L.HullH + 0.06, L.BowZ},
		marbtVec3{-bowHalfW, L.HullH + 0.06, L.BowZ},
	)

	// Port & starboard main flared gunwale walls from SternZ to ChineZ.
	for _, side := range []float64{-1, 1} {
		// Outer painted wall quad.
		xBot := side * botHalfW
		xTop := side * halfW
		if side > 0 {
			b.hullPaint.addQuadVec(
				marbtVec3{xBot, 0, L.SternZ},
				marbtVec3{xTop, L.HullH, L.SternZ},
				marbtVec3{xTop, L.HullH, L.ChineZ},
				marbtVec3{xBot, 0, L.ChineZ},
			)
		} else {
			b.hullPaint.addQuadVec(
				marbtVec3{xBot, 0, L.SternZ},
				marbtVec3{xBot, 0, L.ChineZ},
				marbtVec3{xTop, L.HullH, L.ChineZ},
				marbtVec3{xTop, L.HullH, L.SternZ},
			)
		}
		// Inner aluminum gunwale wall.
		xInBot := side * (botHalfW - wallT)
		xInTop := side * (halfW - wallT)
		if side > 0 {
			b.aluminum.addQuadVec(
				marbtVec3{xInBot, L.DeckY, L.SternZ},
				marbtVec3{xInBot, L.DeckY, L.ChineZ},
				marbtVec3{xInTop, L.HullH, L.ChineZ},
				marbtVec3{xInTop, L.HullH, L.SternZ},
			)
		} else {
			b.aluminum.addQuadVec(
				marbtVec3{xInBot, L.DeckY, L.SternZ},
				marbtVec3{xInTop, L.HullH, L.SternZ},
				marbtVec3{xInTop, L.HullH, L.ChineZ},
				marbtVec3{xInBot, L.DeckY, L.ChineZ},
			)
		}
		// Top gunwale cap rail (aluminum).
		x0 := math.Min(side*(halfW-wallT), side*halfW)
		x1 := math.Max(side*(halfW-wallT), side*halfW)
		b.aluminum.addBox(x0, L.HullH-0.02, L.SternZ, x1, L.HullH+0.03, L.ChineZ+0.04)

		// Exterior rubber rub-rail along gunwale.
		rx0 := side * (halfW - 0.01)
		rx1 := side * (halfW + 0.035)
		b.upholstery.addBox(math.Min(rx0, rx1), L.HullH-0.04, L.SternZ-0.02, math.Max(rx0, rx1), L.HullH+0.02, L.ChineZ)

		// Longitudinal exterior spray chine strake.
		sx0 := side * (botHalfW + (halfW-botHalfW)*0.42)
		sx1 := side * (botHalfW + (halfW-botHalfW)*0.42 + 0.025)
		b.aluminum.addBox(math.Min(sx0, sx1), L.HullH*0.38, L.SternZ+0.05, math.Max(sx0, sx1), L.HullH*0.43, L.ChineZ-0.05)

		// Side hull accent stripe.
		stX := side * (botHalfW + (halfW-botHalfW)*0.72 + 0.006)
		b.accentTrim.addBox(stX-0.008, L.HullH*0.66, L.SternZ+0.12, stX+0.008, L.HullH*0.76, L.ChineZ-0.08)
	}

	// Bow wrap-around rubber bumper.
	b.upholstery.addBox(-bowHalfW-0.03, L.HullH+0.01, L.BowZ-0.02, bowHalfW+0.03, L.HullH+0.08, L.BowZ+0.05)

	// Squared transom bulkhead at SternZ.
	b.hullPaint.addBox(-botHalfW, 0, L.SternZ-0.04, botHalfW, L.HullH, L.SternZ+0.06)
	b.aluminum.addBox(-halfW, L.HullH-0.04, L.SternZ-0.04, halfW, L.HullH+0.03, L.SternZ+0.06)

	// Forward deck bulkhead wall separating cockpit floor from raised bow deck.
	b.aluminum.addBox(-(botHalfW - wallT), L.DeckY, L.ChineZ-0.06, botHalfW-wallT, L.HullH, L.ChineZ+0.02)

	// Anti-slip longitudinal deck ribs along the cockpit floor.
	nRibs := 5
	innerW := (botHalfW - wallT - 0.14) * 2
	for i := 0; i < nRibs; i++ {
		frac := float64(i)/float64(nRibs-1) - 0.5
		rx := frac * innerW
		b.aluminum.addBox(rx-0.018, L.DeckY, L.SternZ+0.12, rx+0.018, L.DeckY+0.022, L.ChineZ-0.08)
	}

	// Bow anchor locker hatch and mooring cleats on raised bow deck.
	hatchW := bowHalfW * 0.62
	b.aluminum.addBox(-hatchW*0.5, L.HullH+0.025, L.ChineZ+0.25, hatchW*0.5, L.HullH+0.055, L.ChineZ+0.72)
	b.chrome.addBox(-0.06, L.HullH+0.055, L.ChineZ+0.44, 0.06, L.HullH+0.072, L.ChineZ+0.52)

	// Mooring cleats (port/starboard bow & stern).
	for _, side := range []float64{-1, 1} {
		cx := side * (bowHalfW - 0.14)
		cz := L.BowZ - 0.24
		b.chrome.addBox(cx-0.025, L.HullH+0.055, cz-0.07, cx+0.025, L.HullH+0.085, cz+0.07)
		b.chrome.addBox(cx-0.015, L.HullH+0.085, cz-0.11, cx+0.015, L.HullH+0.105, cz+0.11)

		sx := side * (halfW - 0.06)
		sz := L.SternZ + 0.16
		b.chrome.addBox(sx-0.022, L.HullH+0.03, sz-0.06, sx+0.022, L.HullH+0.06, sz+0.06)
		b.chrome.addBox(sx-0.014, L.HullH+0.06, sz-0.10, sx+0.014, L.HullH+0.08, sz+0.10)
	}

	// Slight hull bottom keels/runners (3 longitudinal sacrificial polymer/aluminum wear strips).
	for _, frac := range []float64{-0.65, 0.0, 0.65} {
		kx := frac * botHalfW
		b.cageSteel.addBox(kx-0.025, -0.018, L.SternZ+0.04, kx+0.025, 0.005, L.ChineZ-0.04)
	}
}

// -----------------------------------------------------------------------------
// Rear V8 Engine Stand, Engine Block, Reduction Drive & Chrome Exhaust Headers
// -----------------------------------------------------------------------------

func marbtBuildEngine(cfg marbtOptions, L marbtLayout, b *marbtBuilder) {
	engZ := L.PropZ + 0.34
	engBaseY := L.HullH + 0.22
	standHalfW := math.Min(0.48, L.W*0.21)

	// Tubular A-frame engine mounting stand bolted to rear deck and gunwale knees.
	legPosts := [][2]marbtVec3{
		{{x: -standHalfW * 1.18, y: L.DeckY, z: engZ - 0.34}, {x: -standHalfW * 0.78, y: engBaseY, z: engZ - 0.28}},
		{{x: standHalfW * 1.18, y: L.DeckY, z: engZ - 0.34}, {x: standHalfW * 0.78, y: engBaseY, z: engZ - 0.28}},
		{{x: -standHalfW * 1.18, y: L.DeckY, z: engZ + 0.34}, {x: -standHalfW * 0.78, y: engBaseY, z: engZ + 0.28}},
		{{x: standHalfW * 1.18, y: L.DeckY, z: engZ + 0.34}, {x: standHalfW * 0.78, y: engBaseY, z: engZ + 0.28}},
	}
	for _, p := range legPosts {
		b.cageSteel.addTube(p[0], p[1], 0.026, 8)
	}
	// Engine bed rails & crossbars.
	b.cageSteel.addBox(-standHalfW*0.84, engBaseY-0.03, engZ-0.36, standHalfW*0.84, engBaseY+0.03, engZ+0.36)
	b.cageSteel.addTube(
		marbtVec3{-standHalfW * 1.0, (L.DeckY + engBaseY) * 0.5, engZ - 0.31},
		marbtVec3{standHalfW * 1.0, (L.DeckY + engBaseY) * 0.5, engZ - 0.31},
		0.02, 8,
	)
	b.cageSteel.addTube(
		marbtVec3{-standHalfW * 1.0, (L.DeckY + engBaseY) * 0.5, engZ + 0.31},
		marbtVec3{standHalfW * 1.0, (L.DeckY + engBaseY) * 0.5, engZ + 0.31},
		0.02, 8,
	)

	// Under-engine rectangular aluminum marine fuel tank.
	tankW := standHalfW * 1.45
	b.aluminum.addBox(-tankW*0.5, L.DeckY+0.02, engZ-0.28, tankW*0.5, L.DeckY+0.26, engZ+0.26)
	b.chrome.addCylinderY(tankW*0.32, L.DeckY+0.26, engZ+0.12, 0.032, 0.04, 10)

	// V8 Engine crankcase block.
	blkW := 0.32
	blkH := 0.28
	blkL := 0.58
	b.engineBlock.addBox(-blkW*0.5, engBaseY+0.03, engZ-blkL*0.5, blkW*0.5, engBaseY+0.03+blkH, engZ+blkL*0.5)

	// Angled V8 cylinder banks + valve covers (left & right).
	for _, side := range []float64{-1, 1} {
		bx := side * 0.19
		by := engBaseY + 0.26
		b.engineBlock.addOrientedBox(
			marbtVec3{bx, by, engZ},
			marbtVec3{0.16, 0.20, blkL * 0.92},
			0, 0, side*-0.68,
		)
		// Chrome valve cover cap on top of each bank.
		b.chrome.addOrientedBox(
			marbtVec3{side * 0.25, by + 0.08, engZ},
			marbtVec3{0.13, 0.055, blkL * 0.86},
			0, 0, side*-0.68,
		)
		// 4 individual chrome exhaust header pipes sweeping aft into collector.
		collectorEnd := marbtVec3{side * 0.34, engBaseY + 0.14, engZ - 0.36}
		for c := 0; c < 4; c++ {
			cz := engZ - 0.18 + float64(c)*0.12
			start := marbtVec3{side * 0.26, by + 0.02, cz}
			mid := marbtVec3{side * 0.38, by - 0.04, cz - 0.05}
			b.chrome.addTube(start, mid, 0.018, 8)
			b.chrome.addTube(mid, collectorEnd, 0.018, 8)
		}
		// Rear chrome muffler canister.
		b.chrome.addTube(
			collectorEnd,
			marbtVec3{side * 0.36, engBaseY + 0.10, engZ - 0.60},
			0.042, 10,
		)
	}

	// Top intake manifold & round chrome air cleaner scoop.
	b.aluminum.addBox(-0.14, engBaseY+0.31, engZ-0.22, 0.14, engBaseY+0.40, engZ+0.22)
	b.chrome.addCylinderY(0, engBaseY+0.40, engZ+0.02, 0.13, 0.08, 16)
	b.engineBlock.addCylinderY(0, engBaseY+0.41, engZ+0.02, 0.122, 0.06, 16)

	// Vertical belt-drive reduction housing connecting crankshaft to elevated prop hub.
	crankY := engBaseY + 0.16
	beltZ := L.PropZ + 0.06
	b.engineBlock.addBox(-0.11, crankY-0.08, beltZ-0.04, 0.11, L.PropY+0.10, beltZ+0.04)
	b.chrome.addCylinderZ(0, crankY, beltZ-0.05, 0.09, 0.10, 14)
	b.chrome.addCylinderZ(0, L.PropY, beltZ-0.06, 0.12, 0.12, 16)

	// Forward radiator core mounted ahead of V8 block.
	b.aluminum.addBox(-0.26, engBaseY+0.04, engZ+blkL*0.5+0.04, 0.26, engBaseY+0.44, engZ+blkL*0.5+0.11)
	b.engineBlock.addBox(-0.22, engBaseY+0.08, engZ+blkL*0.5+0.03, 0.22, engBaseY+0.40, engZ+blkL*0.5+0.12)

	// Tour style gets signature twin vertical chrome exhaust stacks rising beside the cage.
	if cfg.Style == marbtStyleTour {
		for _, side := range []float64{-1, 1} {
			stackX := side * (standHalfW + 0.18)
			stackZ := engZ - 0.12
			topY := math.Min(L.H-0.12, L.PropY+L.CageR*0.65)
			b.chrome.addTube(
				marbtVec3{side * 0.34, engBaseY + 0.14, engZ - 0.34},
				marbtVec3{stackX, engBaseY + 0.18, stackZ},
				0.032, 10,
			)
			b.chrome.addTube(
				marbtVec3{stackX, engBaseY + 0.18, stackZ},
				marbtVec3{stackX, topY, stackZ},
				0.038, 12,
			)
			// Curved tip at stack top.
			b.chrome.addTube(
				marbtVec3{stackX, topY, stackZ},
				marbtVec3{stackX + side*0.08, topY + 0.09, stackZ - 0.04},
				0.035, 10,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Wire Fan Guard Cage & Concentric Safety Rings
// -----------------------------------------------------------------------------

func marbtBuildFanCage(cfg marbtOptions, L marbtLayout, b *marbtBuilder) {
	frontZ := L.PropZ + L.CageDepth*0.5
	rearZ := L.PropZ - L.CageDepth*0.5
	const ringSegs = 28

	// Outer heavy tubular steel hoops (front, mid, rear).
	b.cageSteel.addTorusZ(0, L.PropY, frontZ, L.CageR, 0.022, ringSegs, 8)
	b.cageSteel.addTorusZ(0, L.PropY, L.PropZ, L.CageR, 0.018, ringSegs, 8)
	b.cageSteel.addTorusZ(0, L.PropY, rearZ, L.CageR, 0.022, ringSegs, 8)

	// Concentric inner wire safety rings on front and rear faces.
	for _, rFrac := range []float64{0.34, 0.62, 0.84} {
		r := L.CageR * rFrac
		b.cageSteel.addTorusZ(0, L.PropY, frontZ, r, 0.010, ringSegs, 6)
		b.cageSteel.addTorusZ(0, L.PropY, rearZ, r, 0.010, ringSegs, 6)
	}

	// Radial wire spokes & perimeter longitudinal tie bars.
	const numSpokes = 12
	for i := 0; i < numSpokes; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(numSpokes)
		ca, sa := math.Cos(ang), math.Sin(ang)
		xOut := L.CageR * ca
		yOut := L.PropY + L.CageR*sa
		xIn := L.CageR * 0.22 * ca
		yIn := L.PropY + L.CageR*0.22*sa

		// Front and rear radial spokes.
		b.cageSteel.addTube(marbtVec3{xIn, yIn, frontZ}, marbtVec3{xOut, yOut, frontZ}, 0.009, 6)
		b.cageSteel.addTube(marbtVec3{xIn, yIn, rearZ}, marbtVec3{xOut, yOut, rearZ}, 0.009, 6)
		// Longitudinal perimeter tie rod linking front and rear hoops.
		b.cageSteel.addTube(marbtVec3{xOut, yOut, rearZ}, marbtVec3{xOut, yOut, frontZ}, 0.012, 6)
	}

	// Diagonal structural struts anchoring the fan cage down to the hull gunwales and transom.
	halfW := L.W * 0.5
	for _, side := range []float64{-1, 1} {
		// Lower side brace from cage lower-outer rim to gunwale cap.
		b.cageSteel.addTube(
			marbtVec3{side * L.CageR * 0.72, L.PropY - L.CageR*0.68, frontZ},
			marbtVec3{side * (halfW - 0.06), L.HullH + 0.02, frontZ + 0.28},
			0.022, 8,
		)
		// Upper diagonal side brace from cage mid-side to forward gunwale.
		b.cageSteel.addTube(
			marbtVec3{side * L.CageR * 0.96, L.PropY + L.CageR*0.22, frontZ},
			marbtVec3{side * (halfW - 0.06), L.HullH + 0.02, frontZ + 0.65},
			0.020, 8,
		)
		// Rear transom support strut.
		b.cageSteel.addTube(
			marbtVec3{side * L.CageR * 0.62, L.PropY - L.CageR*0.78, rearZ},
			marbtVec3{side * (halfW * 0.78), L.HullH + 0.02, L.SternZ + 0.06},
			0.022, 8,
		)
	}
}

// -----------------------------------------------------------------------------
// 3-Blade Carbon-Fiber Air Propeller
// -----------------------------------------------------------------------------

func marbtBuildPropeller(cfg marbtOptions, L marbtLayout, b *marbtBuilder) {
	// Machined aluminum hub & chrome spinner nose cone facing aft (-Z).
	b.aluminum.addCylinderZ(0, L.PropY, L.PropZ-0.04, 0.11, 0.09, 16)
	b.chrome.addConeZ(0, L.PropY, L.PropZ-0.04, L.PropZ-0.16, 0.095, 0.015, 16)

	// Deterministic blade rotation phase from seed.
	baseAngle := b.rng.rangeFloat(0, 2.0*math.Pi/3.0)
	bladeLen := L.CageR * 0.87

	const numBlades = 3
	const segs = 7
	for k := 0; k < numBlades; k++ {
		ang := baseAngle + 2.0*math.Pi*float64(k)/float64(numBlades)
		radDir := marbtVec3{math.Cos(ang), math.Sin(ang), 0}
		tanDir := marbtVec3{-math.Sin(ang), math.Cos(ang), 0}
		zAxis := marbtVec3{0, 0, 1}

		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			r0 := 0.09 + (bladeLen-0.09)*t0
			r1 := 0.09 + (bladeLen-0.09)*t1
			rMid := (r0 + r1) * 0.5
			dr := r1 - r0

			// Airfoil chord widest around mid-blade, tapered at root and tip.
			tMid := (t0 + t1) * 0.5
			chord := (0.09 + 0.11*math.Sin(tMid*math.Pi*0.85+0.25)) * (L.CageR / 0.88)
			thick := 0.018 * (1.0 - 0.55*tMid)
			// Pitch twist decreases from root (~30 deg) to tip (~16 deg).
			pitch := (0.52 - 0.24*tMid)
			cp, sp := math.Cos(pitch), math.Sin(pitch)

			center := marbtVec3{radDir.x * rMid, L.PropY + radDir.y*rMid, L.PropZ}
			uAxis := radDir
			vAxis := tanDir.mul(cp).add(zAxis.mul(sp)).norm()
			wAxis := uAxis.cross(vAxis).norm()

			sub := b.carbonProp
			if i == segs-1 {
				// High-visibility safety tip stripe.
				sub = b.accentTrim
			}
			sub.addBasisBox(center, uAxis, vAxis, wAxis, dr*1.04, chord, thick)
		}
	}
}

// -----------------------------------------------------------------------------
// Twin Vertical Air Rudders with Steering Angle Deflection
// -----------------------------------------------------------------------------

func marbtBuildRudders(cfg marbtOptions, L marbtLayout, b *marbtBuilder) {
	rudderH := L.CageR * 1.48
	rudderY0 := L.PropY - rudderH*0.5
	rudderY1 := L.PropY + rudderH*0.5
	rudderSep := L.CageR * 0.52
	chord := math.Max(0.28, L.CageR*0.42)
	thick := 0.036

	// Upper and lower steel mounting crossbars behind the cage.
	b.cageSteel.addTube(
		marbtVec3{-rudderSep * 1.15, rudderY1 + 0.03, L.RudderZ},
		marbtVec3{rudderSep * 1.15, rudderY1 + 0.03, L.RudderZ},
		0.018, 8,
	)
	b.cageSteel.addTube(
		marbtVec3{-rudderSep * 1.15, rudderY0 - 0.03, L.RudderZ},
		marbtVec3{rudderSep * 1.15, rudderY0 - 0.03, L.RudderZ},
		0.018, 8,
	)
	// Support brackets connecting crossbars to rear cage hoop.
	rearZ := L.PropZ - L.CageDepth*0.5
	for _, side := range []float64{-1, 1} {
		b.cageSteel.addTube(
			marbtVec3{side * rudderSep, rudderY1 + 0.03, L.RudderZ},
			marbtVec3{side * rudderSep, rudderY1 + 0.03, rearZ},
			0.016, 8,
		)
		b.cageSteel.addTube(
			marbtVec3{side * rudderSep, rudderY0 - 0.03, L.RudderZ},
			marbtVec3{side * rudderSep, rudderY0 - 0.03, rearZ},
			0.016, 8,
		)
	}

	yawRad := cfg.Rudders * math.Pi / 180.0
	cy, sy := math.Cos(yawRad), math.Sin(yawRad)
	// Local rudder basis: u = along thickness, v = vertical (+Y), w = along chord (-Z deflected by yaw).
	wDir := marbtVec3{sy, 0, -cy}
	uDir := marbtVec3{cy, 0, sy}
	vDir := marbtVec3{0, 1, 0}

	var hornPts [2]marbtVec3
	for idx, side := range []float64{-1, 1} {
		hingeX := side * rudderSep
		// Vertical steel rudder pivot shaft.
		b.chrome.addCylinderY(hingeX, rudderY0-0.05, L.RudderZ, 0.014, rudderH+0.10, 10)

		// Main tapered rudder blade (leading & trailing segments).
		leadCenter := marbtVec3{hingeX, L.PropY, L.RudderZ}.add(wDir.mul(chord * 0.22))
		trailCenter := marbtVec3{hingeX, L.PropY, L.RudderZ}.add(wDir.mul(chord * 0.68))
		b.hullPaint.addBasisBox(leadCenter, uDir, vDir, wDir, thick, rudderH*0.86, chord*0.52)
		b.hullPaint.addBasisBox(trailCenter, uDir, vDir, wDir, thick*0.62, rudderH*0.82, chord*0.44)

		// Accent top & bottom rudder cap stripes.
		capTop := marbtVec3{hingeX, rudderY1 - rudderH*0.06, L.RudderZ}.add(wDir.mul(chord * 0.40))
		capBot := marbtVec3{hingeX, rudderY0 + rudderH*0.06, L.RudderZ}.add(wDir.mul(chord * 0.40))
		b.accentTrim.addBasisBox(capTop, uDir, vDir, wDir, thick*1.04, rudderH*0.10, chord*0.86)
		b.accentTrim.addBasisBox(capBot, uDir, vDir, wDir, thick*1.04, rudderH*0.10, chord*0.86)

		// Steering horn arm at bottom of rudder.
		hornEnd := marbtVec3{hingeX, rudderY0 - 0.04, L.RudderZ}.add(wDir.mul(-0.12))
		b.chrome.addTube(marbtVec3{hingeX, rudderY0 - 0.04, L.RudderZ}, hornEnd, 0.011, 6)
		hornPts[idx] = hornEnd
	}

	// Tie-rod bar linking the two rudder steering horns.
	b.chrome.addTube(hornPts[0], hornPts[1], 0.010, 6)
}

// -----------------------------------------------------------------------------
// Elevated Captain's Helm Pedestal, Seat, Steering Stick & Tachometer Pod
// -----------------------------------------------------------------------------

func marbtBuildHelm(cfg marbtOptions, L marbtLayout, b *marbtBuilder) {
	hz := L.HelmZ
	hy := L.HelmY
	pedW := 0.56
	pedL := 0.52

	// 4 tubular steel pedestal legs rising from cockpit deck to seat frame.
	corners := [][2]float64{
		{-pedW * 0.5, -pedL * 0.5},
		{pedW * 0.5, -pedL * 0.5},
		{-pedW * 0.5, pedL * 0.5},
		{pedW * 0.5, pedL * 0.5},
	}
	for _, c := range corners {
		b.cageSteel.addTube(
			marbtVec3{c[0] * 1.12, L.DeckY, hz + c[1]*1.12},
			marbtVec3{c[0], hy, hz + c[1]},
			0.022, 8,
		)
	}
	// Pedestal top plate & footrest step.
	b.aluminum.addBox(-pedW*0.54, hy-0.025, hz-pedL*0.54, pedW*0.54, hy+0.02, hz+pedL*0.54)
	footY := L.DeckY + (hy-L.DeckY)*0.48
	b.aluminum.addBox(-pedW*0.56, footY-0.02, hz+pedL*0.35, pedW*0.56, footY+0.015, hz+pedL*0.86)

	// Padded marine captain's bucket seat (cushion, backrest, side bolsters).
	b.upholstery.addBox(-0.26, hy+0.02, hz-0.22, 0.26, hy+0.13, hz+0.24)
	b.upholstery.addOrientedBox(
		marbtVec3{0, hy + 0.38, hz - 0.20},
		marbtVec3{0.50, 0.50, 0.11},
		-0.16, 0, 0,
	)
	for _, side := range []float64{-1, 1} {
		b.upholstery.addBox(side*0.24-0.04, hy+0.10, hz-0.20, side*0.24+0.04, hy+0.28, hz+0.16)
	}

	// Left-hand vertical steering stick (tilted slightly with rudder deflection).
	stickX := -pedW*0.5 - 0.08
	stickZ := hz + 0.06
	stickTilt := (cfg.Rudders / 30.0) * 0.28
	stickBase := marbtVec3{stickX, hy - 0.05, stickZ}
	stickTop := marbtVec3{stickX, hy + 0.44, stickZ + math.Sin(stickTilt)*0.36}
	b.cageSteel.addTube(stickBase, stickTop, 0.016, 8)
	b.upholstery.addTube(
		stickTop.add(stickBase.sub(stickTop).norm().mul(0.14)),
		stickTop,
		0.024, 8,
	)
	// Right-hand throttle control lever.
	throtX := pedW*0.5 + 0.06
	b.cageSteel.addBox(throtX-0.03, hy-0.04, hz-0.06, throtX+0.03, hy+0.10, hz+0.12)
	b.chrome.addTube(
		marbtVec3{throtX, hy + 0.08, hz + 0.04},
		marbtVec3{throtX, hy + 0.26, hz + 0.12},
		0.011, 6,
	)
	b.accentTrim.addSphere(throtX, hy+0.27, hz+0.12, 0.026, 8, 6)

	// Forward gooseneck stalk & tachometer / instrument pod.
	podZ := hz + pedL*0.5 + 0.22
	podY := hy + 0.34
	b.cageSteel.addTube(marbtVec3{0, hy - 0.02, hz + pedL*0.48}, marbtVec3{0, podY - 0.08, podZ}, 0.020, 8)
	b.engineBlock.addOrientedBox(
		marbtVec3{0, podY, podZ},
		marbtVec3{0.34, 0.16, 0.14},
		0.32, 0, 0,
	)
	// Twin chrome tachometer & temp gauge bezels.
	for _, gx := range []float64{-0.08, 0.08} {
		b.chrome.addCylinderZ(gx, podY+0.01, podZ-0.075, 0.048, 0.02, 12)
		if cfg.Lit {
			b.amberBeacon.addCylinderZ(gx, podY+0.01, podZ-0.082, 0.036, 0.008, 12)
		} else {
			b.lensOff.addCylinderZ(gx, podY+0.01, podZ-0.082, 0.036, 0.008, 12)
		}
	}
}

// -----------------------------------------------------------------------------
// Style-Specific Deck Furniture & Equipment
// -----------------------------------------------------------------------------

func marbtBuildSwampExtras(cfg marbtOptions, L marbtLayout, b *marbtBuilder) {
	// Forward 2-person padded passenger bench ahead of the captain's helm.
	benchZ := (L.HelmZ + L.ChineZ) * 0.52
	benchW := math.Min(L.W*0.62, 1.55)
	benchY := L.DeckY + 0.30

	b.aluminum.addBox(-benchW*0.46, L.DeckY, benchZ-0.22, benchW*0.46, benchY, benchZ+0.22)
	b.upholstery.addBox(-benchW*0.50, benchY, benchZ-0.24, benchW*0.50, benchY+0.10, benchZ+0.24)
	b.upholstery.addOrientedBox(
		marbtVec3{0, benchY + 0.30, benchZ - 0.21},
		marbtVec3{benchW, 0.36, 0.09},
		-0.14, 0, 0,
	)

	// Tubular steel grab rail in front of passenger bench.
	railZ := benchZ + 0.34
	for _, side := range []float64{-1, 1} {
		rx := side * benchW * 0.44
		b.cageSteel.addTube(marbtVec3{rx, L.DeckY, railZ}, marbtVec3{rx, benchY + 0.34, railZ}, 0.016, 8)
	}
	b.cageSteel.addTube(
		marbtVec3{-benchW * 0.44, benchY + 0.34, railZ},
		marbtVec3{benchW * 0.44, benchY + 0.34, railZ},
		0.016, 8,
	)

	// Side swamp push-pole stowed along starboard gunwale.
	poleX := L.W*0.5 - 0.10
	b.aluminum.addTube(
		marbtVec3{poleX, L.HullH + 0.07, L.SternZ + 0.65},
		marbtVec3{poleX, L.HullH + 0.07, L.ChineZ + 0.55},
		0.018, 8,
	)
}

func marbtBuildRescueExtras(cfg marbtOptions, L marbtLayout, b *marbtBuilder) {
	// Heavy twin vertical bow push-knees with rubber fendering pads.
	bowHalfW := L.W * 0.5 * 0.72
	for _, side := range []float64{-1, 1} {
		kx := side * bowHalfW * 0.52
		b.aluminum.addBox(kx-0.08, L.HullH*0.56, L.BowZ-0.04, kx+0.08, L.HullH+0.36, L.BowZ+0.14)
		b.upholstery.addBox(kx-0.07, L.HullH*0.58, L.BowZ+0.14, kx+0.07, L.HullH+0.34, L.BowZ+0.20)
	}
	// Bow push-knee crossbar.
	b.aluminum.addBox(-bowHalfW*0.58, L.HullH+0.16, L.BowZ+0.02, bowHalfW*0.58, L.HullH+0.24, L.BowZ+0.12)

	// Side-mounted orange-and-white rescue life-rings on port and starboard gunwales.
	ringZ := (L.HelmZ + L.ChineZ) * 0.55
	for _, side := range []float64{-1, 1} {
		rx := side * (L.W*0.5 + 0.05)
		ry := L.HullH + 0.24
		b.accentTrim.addTorusX(rx, ry, ringZ, 0.22, 0.055, 18, 8)
		// 4 orange reflective bands around the life-ring.
		for k := 0; k < 4; k++ {
			a := float64(k) * math.Pi * 0.5
			by := ry + 0.22*math.Cos(a)
			bz := ringZ + 0.22*math.Sin(a)
			b.hullPaint.addBox(rx-0.062, by-0.032, bz-0.032, rx+0.062, by+0.032, bz+0.032)
		}
		// Mounting bracket post.
		b.cageSteel.addTube(
			marbtVec3{side * (L.W*0.5 - 0.05), L.HullH + 0.02, ringZ},
			marbtVec3{side * (L.W*0.5 + 0.02), ry + 0.18, ringZ},
			0.015, 6,
		)
	}

	// Forward rescue equipment dry-box / stretcher bench.
	boxZ := (L.HelmZ + L.ChineZ) * 0.48
	boxW := math.Min(L.W*0.56, 1.35)
	b.accentTrim.addBox(-boxW*0.5, L.DeckY, boxZ-0.28, boxW*0.5, L.DeckY+0.36, boxZ+0.28)
	b.hullPaint.addBox(-boxW*0.52, L.DeckY+0.34, boxZ-0.30, boxW*0.52, L.DeckY+0.40, boxZ+0.30)
	b.chrome.addBox(-0.18, L.DeckY+0.26, boxZ+0.28, -0.10, L.DeckY+0.34, boxZ+0.31)
	b.chrome.addBox(0.10, L.DeckY+0.26, boxZ+0.28, 0.18, L.DeckY+0.34, boxZ+0.31)

	// Overhead rescue patrol lightbar arch spanning gunwale-to-gunwale ahead of the helm.
	archZ := L.HelmZ + 0.62
	archTopY := math.Min(L.H-0.14, L.HelmY+1.05)
	archHalfW := L.W*0.5 - 0.08
	for _, side := range []float64{-1, 1} {
		b.cageSteel.addTube(
			marbtVec3{side * archHalfW, L.HullH + 0.02, archZ},
			marbtVec3{side * archHalfW * 0.82, archTopY, archZ - 0.12},
			0.026, 8,
		)
	}
	b.cageSteel.addTube(
		marbtVec3{-archHalfW * 0.82, archTopY, archZ - 0.12},
		marbtVec3{archHalfW * 0.82, archTopY, archZ - 0.12},
		0.026, 8,
	)
	// Patrol lightbar housing on arch.
	barW := archHalfW * 1.15
	b.engineBlock.addBox(-barW*0.5, archTopY+0.02, archZ-0.20, barW*0.5, archTopY+0.11, archZ-0.04)
	if cfg.Lit {
		b.amberBeacon.addBox(-barW*0.46, archTopY+0.03, archZ-0.21, -0.06, archTopY+0.10, archZ-0.03)
		b.floodLight.addBox(0.06, archTopY+0.03, archZ-0.21, barW*0.46, archTopY+0.10, archZ-0.03)
	} else {
		b.lensOff.addBox(-barW*0.46, archTopY+0.03, archZ-0.21, barW*0.46, archTopY+0.10, archZ-0.03)
	}
}

func marbtBuildTourExtras(cfg marbtOptions, L marbtLayout, b *marbtBuilder) {
	// 3 tiered stadium passenger benches ahead of the elevated rear captain's seat.
	benchW := L.W*0.80 - 0.16
	zStart := L.ChineZ - 0.25
	zEnd := L.HelmZ + 0.52
	if zEnd > zStart-0.9 {
		zEnd = zStart - 0.9
	}

	const rows = 3
	for r := 0; r < rows; r++ {
		frac := float64(r) / float64(rows-1)
		rz := zStart - frac*(zStart-zEnd)
		ry := L.DeckY + 0.26 + frac*0.14

		// Aluminum riser bench base.
		b.aluminum.addBox(-benchW*0.48, L.DeckY, rz-0.18, benchW*0.48, ry, rz+0.18)
		// Padded marine vinyl bench seat and backrest.
		b.upholstery.addBox(-benchW*0.50, ry, rz-0.20, benchW*0.50, ry+0.09, rz+0.20)
		b.upholstery.addOrientedBox(
			marbtVec3{0, ry + 0.26, rz - 0.18},
			marbtVec3{benchW, 0.30, 0.08},
			-0.14, 0, 0,
		)
	}

	// Side passenger safety handrails & sun canopy top frame.
	canopyTopY := math.Min(L.H-0.06, L.HullH+1.65)
	railHalfW := L.W*0.5 - 0.07
	postZs := []float64{zEnd - 0.10, (zStart + zEnd) * 0.5, zStart + 0.15}

	for _, side := range []float64{-1, 1} {
		// Side safety handrail.
		b.cageSteel.addTube(
			marbtVec3{side * railHalfW, L.HullH + 0.32, zEnd - 0.15},
			marbtVec3{side * railHalfW, L.HullH + 0.32, zStart + 0.20},
			0.018, 8,
		)
		// Vertical canopy support posts.
		for _, pz := range postZs {
			b.cageSteel.addTube(
				marbtVec3{side * railHalfW, L.HullH + 0.02, pz},
				marbtVec3{side * railHalfW * 0.92, canopyTopY, pz},
				0.020, 8,
			)
		}
		// Longitudinal canopy eaves rail.
		b.cageSteel.addTube(
			marbtVec3{side * railHalfW * 0.92, canopyTopY, postZs[0] - 0.08},
			marbtVec3{side * railHalfW * 0.92, canopyTopY, postZs[len(postZs)-1] + 0.10},
			0.018, 8,
		)
	}

	// Arched canvas sun canopy roof panel (accentTrim) with cross-bows.
	canopyW := railHalfW * 1.88
	const archSegs = 6
	z0 := postZs[0] - 0.10
	z1 := postZs[len(postZs)-1] + 0.12
	for i := 0; i < archSegs; i++ {
		u0 := -0.5 + float64(i)/float64(archSegs)
		u1 := -0.5 + float64(i+1)/float64(archSegs)
		x0 := u0 * canopyW
		x1 := u1 * canopyW
		y0 := canopyTopY + 0.10*(1.0-4.0*u0*u0)
		y1 := canopyTopY + 0.10*(1.0-4.0*u1*u1)
		// Top & bottom faces of canvas panel for clean solidity.
		b.accentTrim.addQuadVec(
			marbtVec3{x0, y0 + 0.02, z0},
			marbtVec3{x0, y0 + 0.02, z1},
			marbtVec3{x1, y1 + 0.02, z1},
			marbtVec3{x1, y1 + 0.02, z0},
		)
		b.accentTrim.addQuadVec(
			marbtVec3{x0, y0, z0},
			marbtVec3{x0, y0, z1},
			marbtVec3{x1, y1, z1},
			marbtVec3{x1, y1, z0},
		)
	}
	for _, pz := range postZs {
		b.cageSteel.addTube(
			marbtVec3{-railHalfW * 0.92, canopyTopY, pz},
			marbtVec3{railHalfW * 0.92, canopyTopY, pz},
			0.016, 6,
		)
	}
}

// -----------------------------------------------------------------------------
// Bow LED Floodlight Bar & Cage-Top Amber Strobe Beacon
// -----------------------------------------------------------------------------

func marbtBuildLights(cfg marbtOptions, L marbtLayout, b *marbtBuilder) {
	// Bow floodlight rack mounted near the raked bow deck.
	rackW := L.W * 0.42
	rackZ := L.BowZ - 0.20
	rackY := L.HullH + 0.24

	for _, side := range []float64{-1, 1} {
		b.cageSteel.addTube(
			marbtVec3{side * rackW * 0.45, L.HullH + 0.05, rackZ},
			marbtVec3{side * rackW * 0.45, rackY, rackZ},
			0.016, 8,
		)
	}
	b.cageSteel.addTube(
		marbtVec3{-rackW * 0.50, rackY, rackZ},
		marbtVec3{rackW * 0.50, rackY, rackZ},
		0.018, 8,
	)

	// 3 LED floodlight pods along the bow bar.
	numPods := 3
	if cfg.Style == marbtStyleRescue {
		numPods = 4
	}
	for i := 0; i < numPods; i++ {
		frac := float64(i)/float64(numPods-1) - 0.5
		px := frac * rackW * 0.82
		b.engineBlock.addBox(px-0.065, rackY-0.03, rackZ-0.05, px+0.065, rackY+0.07, rackZ+0.04)
		if cfg.Lit {
			b.floodLight.addBox(px-0.055, rackY-0.02, rackZ+0.04, px+0.055, rackY+0.06, rackZ+0.055)
		} else {
			b.lensOff.addBox(px-0.055, rackY-0.02, rackZ+0.04, px+0.055, rackY+0.06, rackZ+0.055)
		}
	}

	// Amber roof strobe beacon on top of the fan cage.
	beaconBaseY := L.PropY + L.CageR + 0.02
	b.cageSteel.addCylinderY(0, beaconBaseY, L.PropZ, 0.042, 0.04, 12)
	if cfg.Lit {
		b.amberBeacon.addCylinderY(0, beaconBaseY+0.04, L.PropZ, 0.036, 0.075, 12)
		b.amberBeacon.addSphere(0, beaconBaseY+0.115, L.PropZ, 0.035, 10, 6)
	} else {
		b.lensOff.addCylinderY(0, beaconBaseY+0.04, L.PropZ, 0.036, 0.075, 12)
		b.lensOff.addSphere(0, beaconBaseY+0.115, L.PropZ, 0.035, 10, 6)
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG, Vector Math & Procedural Submesh Primitives
// -----------------------------------------------------------------------------

type marbtRNG struct {
	state uint64
}

func marbtNewRNG(seed int64) *marbtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &marbtRNG{state: s}
}

func (r *marbtRNG) nextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *marbtRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *marbtRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func marbtLinearRGBA(r, g, b, a float32) math3d.Vec4 {
	return math3d.Vec4{X: r, Y: g, Z: b, W: a}
}

type marbtVec3 struct {
	x, y, z float64
}

func (v marbtVec3) add(o marbtVec3) marbtVec3 { return marbtVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v marbtVec3) sub(o marbtVec3) marbtVec3 { return marbtVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v marbtVec3) mul(s float64) marbtVec3   { return marbtVec3{v.x * s, v.y * s, v.z * s} }
func (v marbtVec3) dot(o marbtVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v marbtVec3) cross(o marbtVec3) marbtVec3 {
	return marbtVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v marbtVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v marbtVec3) norm() marbtVec3 {
	l := v.len()
	if l < 1e-9 {
		return marbtVec3{0, 1, 0}
	}
	return marbtVec3{v.x / l, v.y / l, v.z / l}
}

type marbtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *marbtSubmesh) addVertex(p, n marbtVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.norm()
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *marbtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *marbtSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *marbtSubmesh) addQuadVec(p0, p1, p2, p3 marbtVec3) {
	n := p1.sub(p0).cross(p2.sub(p0)).norm()
	uLen := p1.sub(p0).len()
	vLen := p3.sub(p0).len()
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, uLen, 0)
	i2 := m.addVertex(p2, n, uLen, vLen)
	i3 := m.addVertex(p3, n, 0, vLen)
	m.addQuad(i0, i1, i2, i3)
}

func (m *marbtSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	c := marbtVec3{(x0 + x1) * 0.5, (y0 + y1) * 0.5, (z0 + z1) * 0.5}
	m.addBasisBox(c, marbtVec3{1, 0, 0}, marbtVec3{0, 1, 0}, marbtVec3{0, 0, 1}, x1-x0, y1-y0, z1-z0)
}

func (m *marbtSubmesh) addOrientedBox(center, size marbtVec3, rx, ry, rz float64) {
	rot := func(v marbtVec3) marbtVec3 {
		// Rotate X, then Y, then Z.
		cx, sx := math.Cos(rx), math.Sin(rx)
		v = marbtVec3{v.x, v.y*cx - v.z*sx, v.y*sx + v.z*cx}
		cy, sy := math.Cos(ry), math.Sin(ry)
		v = marbtVec3{v.x*cy + v.z*sy, v.y, -v.x*sy + v.z*cy}
		cz, sz := math.Cos(rz), math.Sin(rz)
		return marbtVec3{v.x*cz - v.y*sz, v.x*sz + v.y*cz, v.z}
	}
	u := rot(marbtVec3{1, 0, 0}).norm()
	v := rot(marbtVec3{0, 1, 0}).norm()
	w := rot(marbtVec3{0, 0, 1}).norm()
	m.addBasisBox(center, u, v, w, size.x, size.y, size.z)
}

func (m *marbtSubmesh) addBasisBox(c, u, v, w marbtVec3, sx, sy, sz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hu := u.mul(sx * 0.5)
	hv := v.mul(sy * 0.5)
	hw := w.mul(sz * 0.5)

	p := [8]marbtVec3{
		c.sub(hu).sub(hv).sub(hw), // 0: ---
		c.add(hu).sub(hv).sub(hw), // 1: +--
		c.add(hu).add(hv).sub(hw), // 2: ++-
		c.sub(hu).add(hv).sub(hw), // 3: -+-
		c.sub(hu).sub(hv).add(hw), // 4: --+
		c.add(hu).sub(hv).add(hw), // 5: +-+
		c.add(hu).add(hv).add(hw), // 6: +++
		c.sub(hu).add(hv).add(hw), // 7: -++
	}

	faces := []struct {
		idx [4]int
		n   marbtVec3
		uw  float64
		vw  float64
	}{
		{[4]int{4, 5, 6, 7}, w, sx, sy},         // +w
		{[4]int{1, 0, 3, 2}, w.mul(-1), sx, sy}, // -w
		{[4]int{5, 1, 2, 6}, u, sz, sy},         // +u
		{[4]int{0, 4, 7, 3}, u.mul(-1), sz, sy}, // -u
		{[4]int{3, 7, 6, 2}, v, sx, sz},         // +v
		{[4]int{0, 1, 5, 4}, v.mul(-1), sx, sz}, // -v
	}
	for _, f := range faces {
		i0 := m.addVertex(p[f.idx[0]], f.n, 0, 0)
		i1 := m.addVertex(p[f.idx[1]], f.n, f.uw, 0)
		i2 := m.addVertex(p[f.idx[2]], f.n, f.uw, f.vw)
		i3 := m.addVertex(p[f.idx[3]], f.n, 0, f.vw)
		m.addQuad(i0, i1, i2, i3)
	}
}

func (m *marbtSubmesh) addTube(a, b marbtVec3, r float64, segs int) {
	axis := b.sub(a)
	length := axis.len()
	if length < 1e-6 || r <= 1e-6 || segs < 4 {
		return
	}
	dir := axis.mul(1.0 / length)
	ref := marbtVec3{0, 1, 0}
	if math.Abs(dir.dot(ref)) > 0.92 {
		ref = marbtVec3{1, 0, 0}
	}
	u := dir.cross(ref).norm()
	v := dir.cross(u).norm()

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := 2.0 * math.Pi * t0
		a1 := 2.0 * math.Pi * t1
		n0 := u.mul(math.Cos(a0)).add(v.mul(math.Sin(a0)))
		n1 := u.mul(math.Cos(a1)).add(v.mul(math.Sin(a1)))
		p00 := a.add(n0.mul(r))
		p01 := a.add(n1.mul(r))
		p10 := b.add(n0.mul(r))
		p11 := b.add(n1.mul(r))
		m.addQuad(
			m.addVertex(p00, n0, t0, 0),
			m.addVertex(p01, n1, t1, 0),
			m.addVertex(p11, n1, t1, length),
			m.addVertex(p10, n0, t0, length),
		)
	}
	// End caps.
	ca := m.addVertex(a, dir.mul(-1), 0.5, 0.5)
	cb := m.addVertex(b, dir, 0.5, 0.5)
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		n0 := u.mul(math.Cos(a0)).add(v.mul(math.Sin(a0)))
		n1 := u.mul(math.Cos(a1)).add(v.mul(math.Sin(a1)))
		ia0 := m.addVertex(a.add(n0.mul(r)), dir.mul(-1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		ia1 := m.addVertex(a.add(n1.mul(r)), dir.mul(-1), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.addTri(ca, ia1, ia0)
		ib0 := m.addVertex(b.add(n0.mul(r)), dir, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		ib1 := m.addVertex(b.add(n1.mul(r)), dir, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.addTri(cb, ib0, ib1)
	}
}

func (m *marbtSubmesh) addCylinderY(cx, y0, cz, r, h float64, segs int) {
	m.addTube(marbtVec3{cx, y0, cz}, marbtVec3{cx, y0 + h, cz}, r, segs)
}

func (m *marbtSubmesh) addCylinderZ(cx, cy, z0, r, d float64, segs int) {
	m.addTube(marbtVec3{cx, cy, z0}, marbtVec3{cx, cy, z0 + d}, r, segs)
}

func (m *marbtSubmesh) addConeZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if math.Abs(z1-z0) < 1e-6 || segs < 4 {
		return
	}
	dz := z1 - z0
	sign := 1.0
	if dz < 0 {
		sign = -1.0
	}
	slope := (r0 - r1) / math.Abs(dz)
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := 2.0 * math.Pi * t0
		a1 := 2.0 * math.Pi * t1
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p00 := marbtVec3{cx + r0*c0, cy + r0*s0, z0}
		p01 := marbtVec3{cx + r0*c1, cy + r0*s1, z0}
		p10 := marbtVec3{cx + r1*c0, cy + r1*s0, z1}
		p11 := marbtVec3{cx + r1*c1, cy + r1*s1, z1}
		n0 := marbtVec3{c0, s0, sign * slope}.norm()
		n1 := marbtVec3{c1, s1, sign * slope}.norm()
		if sign > 0 {
			m.addQuad(
				m.addVertex(p00, n0, t0, 0),
				m.addVertex(p01, n1, t1, 0),
				m.addVertex(p11, n1, t1, 1),
				m.addVertex(p10, n0, t0, 1),
			)
		} else {
			m.addQuad(
				m.addVertex(p00, n0, t0, 0),
				m.addVertex(p10, n0, t0, 1),
				m.addVertex(p11, n1, t1, 1),
				m.addVertex(p01, n1, t1, 0),
			)
		}
	}
	// End caps.
	if r0 > 1e-5 {
		nCap := marbtVec3{0, 0, -sign}
		cIdx := m.addVertex(marbtVec3{cx, cy, z0}, nCap, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			i0 := m.addVertex(marbtVec3{cx + r0*math.Cos(a0), cy + r0*math.Sin(a0), z0}, nCap, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			i1 := m.addVertex(marbtVec3{cx + r0*math.Cos(a1), cy + r0*math.Sin(a1), z0}, nCap, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			if sign > 0 {
				m.addTri(cIdx, i1, i0)
			} else {
				m.addTri(cIdx, i0, i1)
			}
		}
	}
	if r1 > 1e-5 {
		nCap := marbtVec3{0, 0, sign}
		cIdx := m.addVertex(marbtVec3{cx, cy, z1}, nCap, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			i0 := m.addVertex(marbtVec3{cx + r1*math.Cos(a0), cy + r1*math.Sin(a0), z1}, nCap, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			i1 := m.addVertex(marbtVec3{cx + r1*math.Cos(a1), cy + r1*math.Sin(a1), z1}, nCap, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			if sign > 0 {
				m.addTri(cIdx, i0, i1)
			} else {
				m.addTri(cIdx, i1, i0)
			}
		}
	}
}

func (m *marbtSubmesh) addTorusZ(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		th0 := 2.0 * math.Pi * u0
		th1 := 2.0 * math.Pi * u1
		ct0, st0 := math.Cos(th0), math.Sin(th0)
		ct1, st1 := math.Cos(th1), math.Sin(th1)

		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			ph0 := 2.0 * math.Pi * v0
			ph1 := 2.0 * math.Pi * v1
			cp0, sp0 := math.Cos(ph0), math.Sin(ph0)
			cp1, sp1 := math.Cos(ph1), math.Sin(ph1)

			pt := func(ct, st, cp, sp float64) (marbtVec3, marbtVec3) {
				r := majorR + minorR*cp
				pos := marbtVec3{cx + r*ct, cy + r*st, cz + minorR*sp}
				nrm := marbtVec3{cp * ct, cp * st, sp}.norm()
				return pos, nrm
			}
			p00, n00 := pt(ct0, st0, cp0, sp0)
			p10, n10 := pt(ct1, st1, cp0, sp0)
			p11, n11 := pt(ct1, st1, cp1, sp1)
			p01, n01 := pt(ct0, st0, cp1, sp1)
			m.addQuad(
				m.addVertex(p00, n00, u0, v0),
				m.addVertex(p10, n10, u1, v0),
				m.addVertex(p11, n11, u1, v1),
				m.addVertex(p01, n01, u0, v1),
			)
		}
	}
}

func (m *marbtSubmesh) addTorusX(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		th0 := 2.0 * math.Pi * u0
		th1 := 2.0 * math.Pi * u1
		ct0, st0 := math.Cos(th0), math.Sin(th0)
		ct1, st1 := math.Cos(th1), math.Sin(th1)

		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			ph0 := 2.0 * math.Pi * v0
			ph1 := 2.0 * math.Pi * v1
			cp0, sp0 := math.Cos(ph0), math.Sin(ph0)
			cp1, sp1 := math.Cos(ph1), math.Sin(ph1)

			pt := func(ct, st, cp, sp float64) (marbtVec3, marbtVec3) {
				r := majorR + minorR*cp
				pos := marbtVec3{cx + minorR*sp, cy + r*ct, cz + r*st}
				nrm := marbtVec3{sp, cp * ct, cp * st}.norm()
				return pos, nrm
			}
			p00, n00 := pt(ct0, st0, cp0, sp0)
			p10, n10 := pt(ct1, st1, cp0, sp0)
			p11, n11 := pt(ct1, st1, cp1, sp1)
			p01, n01 := pt(ct0, st0, cp1, sp1)
			m.addQuad(
				m.addVertex(p00, n00, u0, v0),
				m.addVertex(p10, n10, u1, v0),
				m.addVertex(p11, n11, u1, v1),
				m.addVertex(p01, n01, u0, v1),
			)
		}
	}
}

func (m *marbtSubmesh) addSphere(cx, cy, cz, r float64, lonSegs, latSegs int) {
	if r <= 1e-6 || lonSegs < 4 || latSegs < 3 {
		return
	}
	for iy := 0; iy < latSegs; iy++ {
		v0 := float64(iy) / float64(latSegs)
		v1 := float64(iy+1) / float64(latSegs)
		phi0 := math.Pi * v0
		phi1 := math.Pi * v1
		for ix := 0; ix < lonSegs; ix++ {
			u0 := float64(ix) / float64(lonSegs)
			u1 := float64(ix+1) / float64(lonSegs)
			th0 := 2.0 * math.Pi * u0
			th1 := 2.0 * math.Pi * u1

			pt := func(phi, th float64) (marbtVec3, marbtVec3) {
				n := marbtVec3{math.Sin(phi) * math.Cos(th), math.Cos(phi), math.Sin(phi) * math.Sin(th)}
				return marbtVec3{cx + r*n.x, cy + r*n.y, cz + r*n.z}, n.norm()
			}
			p00, n00 := pt(phi0, th0)
			p10, n10 := pt(phi0, th1)
			p11, n11 := pt(phi1, th1)
			p01, n01 := pt(phi1, th0)
			m.addQuad(
				m.addVertex(p00, n00, u0, v0),
				m.addVertex(p10, n10, u1, v0),
				m.addVertex(p11, n11, u1, v1),
				m.addVertex(p01, n01, u0, v1),
			)
		}
	}
}

func marbtGroundSubmeshes(subs []*marbtSubmesh) {
	minY := math.Inf(1)
	for _, s := range subs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

func marbtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

func marbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-airboat-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
