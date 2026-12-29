package authormeshshrinkwrap

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mrltDefaultPreset      = "casino"
	mrltDefaultLength      = 2.45
	mrltDefaultWidth       = 1.25
	mrltDefaultHeight      = 0.90
	mrltDefaultWheelRadius = 0.42
	mrltDefaultPockets     = 37
	mrltDefaultSpinAngle   = 0.0
	mrltDefaultChips       = 12
	mrltDefaultSegments    = 32
	mrltDefaultSeed        = int64(1)
	mrltDefaultWoodColor   = "#5a2414"
	mrltDefaultFeltColor   = "#0f6b3a"
	mrltDefaultBrassColor  = "#d4a842"
	mrltDefaultRedColor    = "#b81d24"
	mrltDefaultBlackColor  = "#181a1e"
	mrltDefaultGreenColor  = "#148844"

	mrltMinPockets  = 12
	mrltMaxPockets  = 48
	mrltMinChips    = 0
	mrltMaxChips    = 48
	mrltMinSegments = 8
	mrltMaxSegments = 64
)

// MeshRouletteOptions configures BuildMeshRoulette and WriteMeshRouletteGLB.
type MeshRouletteOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	WheelRadius float64
	Pockets     int
	SpinAngle   float64
	Chips       int
	Segments    int
	Seed        int64
	WoodColor   string
	FeltColor   string
	BrassColor  string
	RedColor    string
	BlackColor  string
	GreenColor  string
}

// DefaultMeshRouletteOptions returns the default procedural casino roulette generator options.
func DefaultMeshRouletteOptions() MeshRouletteOptions {
	return MeshRouletteOptions{
		Preset:      mrltDefaultPreset,
		Length:      mrltDefaultLength,
		Width:       mrltDefaultWidth,
		Height:      mrltDefaultHeight,
		WheelRadius: mrltDefaultWheelRadius,
		Pockets:     mrltDefaultPockets,
		SpinAngle:   mrltDefaultSpinAngle,
		Chips:       mrltDefaultChips,
		Segments:    mrltDefaultSegments,
		Seed:        mrltDefaultSeed,
		WoodColor:   mrltDefaultWoodColor,
		FeltColor:   mrltDefaultFeltColor,
		BrassColor:  mrltDefaultBrassColor,
		RedColor:    mrltDefaultRedColor,
		BlackColor:  mrltDefaultBlackColor,
		GreenColor:  mrltDefaultGreenColor,
	}
}

// MeshRouletteReport summarizes a BuildMeshRoulette or WriteMeshRouletteGLB run.
type MeshRouletteReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	WheelRadius float64    `json:"wheelRadius"`
	Pockets     int        `json:"pockets"`
	SpinAngle   float64    `json:"spinAngle"`
	Chips       int        `json:"chips"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mrltNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	wheelRadius float64
	pockets     int
	spinAngle   float64
	chips       int
	segments    int
	seed        int64
	woodColor   [3]float64
	feltColor   [3]float64
	brassColor  [3]float64
	redColor    [3]float64
	blackColor  [3]float64
	greenColor  [3]float64
}

func mrltNormalizeOptions(opts MeshRouletteOptions) (mrltNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mrltDefaultPreset
	}
	switch preset {
	case "casino", "wheel", "saloon", "modern", "scifi":
	default:
		return mrltNormalizedOpts{}, fmt.Errorf("gen mesh roulette: unsupported preset %q (want casino, wheel, saloon, modern, or scifi)", opts.Preset)
	}

	if !mrltIsFinite(opts.Length) || opts.Length <= 0 {
		return mrltNormalizedOpts{}, fmt.Errorf("gen mesh roulette: length must be finite and > 0, got %v", opts.Length)
	}
	if !mrltIsFinite(opts.Width) || opts.Width <= 0 {
		return mrltNormalizedOpts{}, fmt.Errorf("gen mesh roulette: width must be finite and > 0, got %v", opts.Width)
	}
	if !mrltIsFinite(opts.Height) || opts.Height <= 0 {
		return mrltNormalizedOpts{}, fmt.Errorf("gen mesh roulette: height must be finite and > 0, got %v", opts.Height)
	}
	if !mrltIsFinite(opts.WheelRadius) || opts.WheelRadius <= 0 {
		return mrltNormalizedOpts{}, fmt.Errorf("gen mesh roulette: wheel-radius must be finite and > 0, got %v", opts.WheelRadius)
	}
	if opts.Pockets < mrltMinPockets || opts.Pockets > mrltMaxPockets {
		return mrltNormalizedOpts{}, fmt.Errorf("gen mesh roulette: pockets must be in [%d, %d], got %d", mrltMinPockets, mrltMaxPockets, opts.Pockets)
	}
	if !mrltIsFinite(opts.SpinAngle) {
		return mrltNormalizedOpts{}, fmt.Errorf("gen mesh roulette: spin-angle must be finite, got %v", opts.SpinAngle)
	}
	if opts.Chips < mrltMinChips || opts.Chips > mrltMaxChips {
		return mrltNormalizedOpts{}, fmt.Errorf("gen mesh roulette: chips must be in [%d, %d], got %d", mrltMinChips, mrltMaxChips, opts.Chips)
	}
	if opts.Segments < mrltMinSegments || opts.Segments > mrltMaxSegments {
		return mrltNormalizedOpts{}, fmt.Errorf("gen mesh roulette: segments must be in [%d, %d], got %d", mrltMinSegments, mrltMaxSegments, opts.Segments)
	}

	parseColor := func(name, raw, def string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mrltParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	woodColor, err := parseColor("wood-color", opts.WoodColor, mrltDefaultWoodColor)
	if err != nil {
		return mrltNormalizedOpts{}, err
	}
	feltColor, err := parseColor("felt-color", opts.FeltColor, mrltDefaultFeltColor)
	if err != nil {
		return mrltNormalizedOpts{}, err
	}
	brassColor, err := parseColor("brass-color", opts.BrassColor, mrltDefaultBrassColor)
	if err != nil {
		return mrltNormalizedOpts{}, err
	}
	redColor, err := parseColor("red-color", opts.RedColor, mrltDefaultRedColor)
	if err != nil {
		return mrltNormalizedOpts{}, err
	}
	blackColor, err := parseColor("black-color", opts.BlackColor, mrltDefaultBlackColor)
	if err != nil {
		return mrltNormalizedOpts{}, err
	}
	greenColor, err := parseColor("green-color", opts.GreenColor, mrltDefaultGreenColor)
	if err != nil {
		return mrltNormalizedOpts{}, err
	}

	return mrltNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		wheelRadius: opts.WheelRadius,
		pockets:     opts.Pockets,
		spinAngle:   opts.SpinAngle,
		chips:       opts.Chips,
		segments:    opts.Segments,
		seed:        opts.Seed,
		woodColor:   woodColor,
		feltColor:   feltColor,
		brassColor:  brassColor,
		redColor:    redColor,
		blackColor:  blackColor,
		greenColor:  greenColor,
	}, nil
}

type mrltMaterials struct {
	wood  *mrltSubmesh
	felt  *mrltSubmesh
	brass *mrltSubmesh
	red   *mrltSubmesh
	black *mrltSubmesh
	green *mrltSubmesh
	ivory *mrltSubmesh
	glow  *mrltSubmesh
}

// BuildMeshRoulette constructs a deterministic procedural roulette table or wheel prop model.
func BuildMeshRoulette(opts MeshRouletteOptions) (*scenemodel.Built, MeshRouletteReport, error) {
	cfg, err := mrltNormalizeOptions(opts)
	if err != nil {
		return nil, MeshRouletteReport{}, err
	}

	mats := &mrltMaterials{
		wood:  &mrltSubmesh{},
		felt:  &mrltSubmesh{},
		brass: &mrltSubmesh{},
		red:   &mrltSubmesh{},
		black: &mrltSubmesh{},
		green: &mrltSubmesh{},
		ivory: &mrltSubmesh{},
		glow:  &mrltSubmesh{},
	}
	rng := mrltNewRNG(cfg.seed)

	switch cfg.preset {
	case "casino":
		mrltBuildCasino(cfg, rng, mats)
	case "wheel":
		mrltBuildWheelStandalone(cfg, rng, mats)
	case "saloon":
		mrltBuildSaloon(cfg, rng, mats)
	case "modern":
		mrltBuildModern(cfg, rng, mats)
	case "scifi":
		mrltBuildScifi(cfg, rng, mats)
	}

	// Preset-tuned PBR parameters.
	woodColor := cfg.woodColor
	woodRough, woodMetal := float32(0.24), float32(0.06)
	feltColor := cfg.feltColor
	feltRough, feltMetal := float32(0.88), float32(0.0)
	brassColor := cfg.brassColor
	brassRough, brassMetal := float32(0.20), float32(0.92)
	redRough, redMetal := float32(0.22), float32(0.08)
	blackRough, blackMetal := float32(0.32), float32(0.10)
	greenRough, greenMetal := float32(0.22), float32(0.08)
	ivoryColor := [3]float64{0.88, 0.85, 0.76}
	ivoryRough, ivoryMetal := float32(0.18), float32(0.04)
	glowColor := [3]float64{0.20, 0.85, 1.0}
	glowEmissive := math3d.Vec3{}
	redEmissive := math3d.Vec3{}
	greenEmissive := math3d.Vec3{}

	switch cfg.preset {
	case "saloon":
		// Weathered riverboat oak and aged brass.
		woodColor = mrltTintColor(cfg.woodColor, 1.15, 1.05, 0.85)
		woodRough, woodMetal = 0.56, 0.04
		brassRough, brassMetal = 0.34, 0.86
		feltRough = 0.92
	case "modern":
		// Sleek black-lacquer table with chrome trim and warm LED billboard.
		woodColor = mrltLerpColor(cfg.woodColor, [3]float64{0.02, 0.022, 0.028}, 0.82)
		woodRough, woodMetal = 0.16, 0.18
		brassColor = mrltLerpColor(cfg.brassColor, [3]float64{0.82, 0.84, 0.88}, 0.75)
		brassRough, brassMetal = 0.14, 0.96
		glowColor = [3]float64{1.0, 0.88, 0.45}
		glowEmissive = math3d.Vec3{X: 1.4, Y: 1.05, Z: 0.35}
	case "scifi":
		// Dark metallic alloy pod with glowing cyan/gold holographic pockets and spinner ring.
		woodColor = mrltLerpColor(cfg.woodColor, [3]float64{0.05, 0.06, 0.09}, 0.85)
		woodRough, woodMetal = 0.28, 0.78
		feltColor = mrltLerpColor(cfg.feltColor, [3]float64{0.03, 0.09, 0.14}, 0.70)
		feltRough, feltMetal = 0.35, 0.25
		brassRough, brassMetal = 0.18, 0.94
		glowColor = [3]float64{0.10, 0.92, 1.0}
		glowEmissive = math3d.Vec3{X: 0.20, Y: 1.55, Z: 1.85}
		redEmissive = math3d.Vec3{X: float32(cfg.redColor[0] * 0.55), Y: float32(cfg.redColor[1] * 0.25), Z: float32(cfg.redColor[2] * 0.25)}
		greenEmissive = math3d.Vec3{X: float32(cfg.greenColor[0] * 0.25), Y: float32(cfg.greenColor[1] * 0.65), Z: float32(cfg.greenColor[2] * 0.75)}
	}

	type matSpec struct {
		name     string
		mesh     *mrltSubmesh
		color    [3]float64
		rough    float32
		metal    float32
		emissive math3d.Vec3
	}

	specs := []matSpec{
		{name: "roulette_wood", mesh: mats.wood, color: woodColor, rough: woodRough, metal: woodMetal},
		{name: "roulette_felt", mesh: mats.felt, color: feltColor, rough: feltRough, metal: feltMetal},
		{name: "roulette_brass", mesh: mats.brass, color: brassColor, rough: brassRough, metal: brassMetal},
		{name: "roulette_red", mesh: mats.red, color: cfg.redColor, rough: redRough, metal: redMetal, emissive: redEmissive},
		{name: "roulette_black", mesh: mats.black, color: cfg.blackColor, rough: blackRough, metal: blackMetal},
		{name: "roulette_green", mesh: mats.green, color: cfg.greenColor, rough: greenRough, metal: greenMetal, emissive: greenEmissive},
		{name: "roulette_ivory", mesh: mats.ivory, color: ivoryColor, rough: ivoryRough, metal: ivoryMetal},
		{name: "roulette_glow", mesh: mats.glow, color: glowColor, rough: 0.15, metal: 0.10, emissive: glowEmissive},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        s.name,
			DoubleSided: s.name == "roulette_wood", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(s.color[0]),
				Y: float32(s.color[1]),
				Z: float32(s.color[2]),
				W: 1.0,
			},
			Roughness: s.rough,
			Metallic:  s.metal,
			Emissive:  s.emissive,
		}
		if s.emissive.X > 0 || s.emissive.Y > 0 || s.emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("roulette")
	if err := root.AddChild(node); err != nil {
		return nil, MeshRouletteReport{}, fmt.Errorf("gen mesh roulette: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"roulette": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "roulette",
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

	rep := MeshRouletteReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		WheelRadius: cfg.wheelRadius,
		Pockets:     cfg.pockets,
		SpinAngle:   cfg.spinAngle,
		Chips:       cfg.chips,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mrltCleanVec3(bMin),
		BoundsMax:   mrltCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshRouletteGLB generates a procedural roulette model and writes it atomically to outPath.
func WriteMeshRouletteGLB(outPath string, opts MeshRouletteOptions) (MeshRouletteReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshRouletteReport{}, errors.New("gen mesh roulette: output path is required")
	}

	built, rep, err := BuildMeshRoulette(opts)
	if err != nil {
		return MeshRouletteReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRouletteReport{}, fmt.Errorf("gen mesh roulette: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRouletteReport{}, fmt.Errorf("gen mesh roulette: mkdir: %w", err)
	}
	if err := mrltWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRouletteReport{}, fmt.Errorf("gen mesh roulette: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mrltBuildCasino constructs a full Monte-Carlo mahogany roulette table on sculpted pedestal legs
// with padded leather bumper rail, recessed emerald-green felt betting layout with gold grid lines,
// stacked colorful poker chips & croupier rake, and a recessed spinning mahogany-and-brass roulette wheel.
func mrltBuildCasino(cfg mrltNormalizedOpts, rng *mrltRNG, m *mrltMaterials) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	wheelR := mrltClampWheelRadius(cfg.wheelRadius, L, W)

	railTopY := H
	railH := math.Min(0.065, H*0.08)
	feltY := railTopY - railH*0.48
	apronH := math.Min(0.13, H*0.16)
	apronBotY := feltY - apronH
	if apronBotY < H*0.55 {
		apronBotY = H * 0.55
	}

	// Wheel center at -X end of table.
	wheelX := -L*0.5 + wheelR + 0.14
	if wheelX > -L*0.18 {
		wheelX = -L * 0.25
	}

	// Twin sculpted Monte-Carlo pedestal legs grounded at Y=0.
	legX1 := wheelX + wheelR*0.10
	legX2 := L*0.5 - L*0.24
	pedSegs := mrltClampInt(cfg.segments/2, 10, 24)
	for _, lx := range []float64{legX1, legX2} {
		// Flared oval-like twin-foot pedestal base.
		mrltAddBox(m.wood, lx, 0.025, 0, W*0.24, 0.050, W*0.64, 0)
		mrltAddBox(m.wood, lx, 0.062, 0, W*0.19, 0.028, W*0.52, 0)
		// Brass foot trim plates.
		mrltAddBox(m.brass, lx, 0.012, W*0.31, W*0.18, 0.024, 0.032, 0)
		mrltAddBox(m.brass, lx, 0.012, -W*0.31, W*0.18, 0.024, 0.032, 0)
		// Sculpted central column + twin side balusters per pedestal.
		colProfile := []mrltProfilePt{
			{y: 0.075, r: W * 0.105},
			{y: 0.14, r: W * 0.088},
			{y: 0.24, r: W * 0.068},
			{y: apronBotY * 0.55, r: W * 0.078},
			{y: apronBotY * 0.78, r: W * 0.062},
			{y: apronBotY * 0.92, r: W * 0.092},
			{y: apronBotY + 0.01, r: W * 0.105},
		}
		mrltAddLatheAt(m.wood, lx, 0, colProfile, pedSegs, true, true)
		// Brass collar rings on pedestal column.
		mrltAddTorusAt(m.brass, mrltVec3{lx, 0.14, 0}, mrltVec3{0, 1, 0}, W*0.090, 0.008, pedSegs, 8)
		mrltAddTorusAt(m.brass, mrltVec3{lx, apronBotY * 0.90, 0}, mrltVec3{0, 1, 0}, W*0.092, 0.008, pedSegs, 8)
		// Supporting side scrolls/columns.
		for _, sz := range []float64{-W * 0.21, W * 0.21} {
			mrltAddCylinderOriented(m.wood,
				mrltVec3{lx, 0.075, sz},
				mrltVec3{lx, apronBotY + 0.005, sz * 0.85},
				W*0.036, W*0.032, 12, 0, false, true, true)
			mrltAddTorusAt(m.brass, mrltVec3{lx, 0.10, sz}, mrltVec3{0, 1, 0}, W*0.039, 0.006, 12, 6)
		}
	}
	// Longitudinal turned stretcher bar connecting the two pedestals.
	stretcherY := apronBotY * 0.34
	mrltAddCylinderOriented(m.wood,
		mrltVec3{legX1, stretcherY, 0},
		mrltVec3{legX2, stretcherY, 0},
		0.036, 0.036, 12, 0, false, true, true)
	mrltAddSphere(m.brass, 0.5*(legX1+legX2), stretcherY, 0, 0.046, 8, 12)

	// Main mahogany table apron cabinet.
	feltStartX := wheelX + wheelR + 0.07
	feltEndX := L*0.5 - 0.10
	feltLen := feltEndX - feltStartX
	if feltLen < 0.35 {
		feltLen = 0.35
		feltEndX = feltStartX + feltLen
	}
	feltCX := 0.5 * (feltStartX + feltEndX)
	feltW := W - 0.20

	// Solid under-table apron spanning full length.
	mrltAddBox(m.wood, 0, apronBotY+apronH*0.5, 0, L-0.08, apronH, W-0.08, 0)
	// Lower brass trim band around apron.
	mrltAddBox(m.brass, 0, apronBotY+0.018, 0, L-0.068, 0.014, W-0.068, 0)
	// Mahogany wheel-well deck surrounding the circular bowl.
	wheelDeckLen := feltStartX - (-L * 0.5)
	wheelDeckCX := -L*0.5 + wheelDeckLen*0.5
	mrltAddBox(m.wood, wheelDeckCX, feltY-0.015, 0, wheelDeckLen-0.02, 0.055, W-0.06, 0)

	// Recessed emerald-green baize felt bed.
	mrltAddBox(m.felt, feltCX, feltY-0.008, 0, feltLen, 0.018, feltW, 0)
	// Gold/brass betting grid lines on top of the felt.
	mrltAddBettingGrid(m.brass, feltStartX+0.05, feltEndX-0.05, -feltW*0.42, feltW*0.42, feltY+0.0025)

	// Padded leather bumper rail (black) + outer mahogany trim rail (wood).
	mrltAddTableRail(m.wood, m.black, L, W, feltY, railTopY, 0.085, true)

	// Dealer side brass drop-box slot and chip rack tray (-Z side).
	mrltAddBox(m.wood, feltCX-feltLen*0.18, feltY+0.012, -W*0.5+0.045, feltLen*0.36, 0.028, 0.075, 0)
	mrltAddBox(m.brass, feltCX-feltLen*0.18, feltY+0.027, -W*0.5+0.045, feltLen*0.32, 0.006, 0.055, 0)

	// Croupier rake resting diagonally near the far end of the felt.
	mrltAddCroupierRake(m.wood, m.brass, feltEndX-0.22, feltY+0.008, -feltW*0.26, 0.52, -0.35)

	// Detailed recessed mahogany-and-brass roulette wheel.
	bowlH := math.Min(0.16, wheelR*0.38)
	bowlBaseY := feltY - bowlH*0.52
	mrltAddRouletteWheel(cfg, rng, wheelX, 0, bowlBaseY, wheelR, bowlH, m, false)

	// Stacked colorful casino chips across the betting layout.
	mrltAddChipStacks(cfg, rng, feltStartX+0.10, feltEndX-0.12, -feltW*0.36, feltW*0.36, feltY+0.001, m, false)
}

// mrltBuildWheelStandalone constructs a standalone tabletop precision mahogany-and-brass roulette wheel bowl.
func mrltBuildWheelStandalone(cfg mrltNormalizedOpts, rng *mrltRNG, m *mrltMaterials) {
	wheelR := cfg.wheelRadius
	// Proportion bowl height to wheelRadius while respecting cfg.height cap.
	bowlH := math.Min(cfg.height*0.64, wheelR*0.44)
	if bowlH < 0.06 {
		bowlH = 0.06
	}
	footH := bowlH * 0.14

	// 4 small turned brass leveling feet grounded at Y = 0.
	footRingR := wheelR * 0.72
	for i := 0; i < 4; i++ {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		fx := footRingR * math.Cos(a)
		fz := footRingR * math.Sin(a)
		mrltAddCylinderOriented(m.brass,
			mrltVec3{fx, 0, fz},
			mrltVec3{fx, footH + 0.008, fz},
			wheelR*0.075, wheelR*0.058, 12, 0, false, true, true)
	}

	// Stepped mahogany base plinth sitting on the brass feet.
	plinthProfile := []mrltProfilePt{
		{y: footH, r: wheelR * 0.84},
		{y: footH + bowlH*0.10, r: wheelR * 0.86},
		{y: footH + bowlH*0.16, r: wheelR * 0.82},
	}
	mrltAddLatheAt(m.wood, 0, 0, plinthProfile, cfg.segments, true, true)
	mrltAddTorusAt(m.brass, mrltVec3{0, footH + bowlH*0.08, 0}, mrltVec3{0, 1, 0}, wheelR*0.86, bowlH*0.032, cfg.segments, 8)

	// Full precision roulette wheel assembly.
	mrltAddRouletteWheel(cfg, rng, 0, 0, footH+bowlH*0.12, wheelR, bowlH, m, false)
}

// mrltBuildSaloon constructs a weathered Wild West riverboat oak roulette table with
// turned wooden legs, cross-stretchers, brass corner plates, and vintage clay chip stacks.
func mrltBuildSaloon(cfg mrltNormalizedOpts, rng *mrltRNG, m *mrltMaterials) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	wheelR := mrltClampWheelRadius(cfg.wheelRadius, L, W)

	railTopY := H
	railH := math.Min(0.058, H*0.075)
	feltY := railTopY - railH*0.52
	apronH := math.Min(0.14, H*0.17)
	apronBotY := feltY - apronH
	if apronBotY < H*0.54 {
		apronBotY = H * 0.54
	}

	wheelX := -L*0.5 + wheelR + 0.13
	if wheelX > -L*0.18 {
		wheelX = -L * 0.25
	}

	// 4 sturdy turned saloon oak legs with brass foot ferrules grounded at Y = 0.
	legOffX := L*0.5 - 0.14
	legOffZ := W*0.5 - 0.13
	legSegs := mrltClampInt(cfg.segments/2, 10, 20)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * legOffX
			lz := sz * legOffZ
			// Brass floor ferrule.
			mrltAddCylinderOriented(m.brass, mrltVec3{lx, 0, lz}, mrltVec3{lx, 0.055, lz}, 0.044, 0.040, legSegs, 0, false, true, true)
			// Turned oak baluster leg.
			legProfile := []mrltProfilePt{
				{y: 0.052, r: 0.038},
				{y: 0.16, r: 0.052},
				{y: 0.28, r: 0.040},
				{y: apronBotY * 0.55, r: 0.056},
				{y: apronBotY * 0.78, r: 0.042},
				{y: apronBotY + 0.01, r: 0.055},
			}
			mrltAddLatheAt(m.wood, lx, lz, legProfile, legSegs, true, true)
		}
	}
	// Heavy oak H-stretchers tying the legs together.
	stY := apronBotY * 0.26
	mrltAddBox(m.wood, -legOffX, stY, 0, 0.052, 0.052, legOffZ*2.0, 0)
	mrltAddBox(m.wood, legOffX, stY, 0, 0.052, 0.052, legOffZ*2.0, 0)
	mrltAddBox(m.wood, 0, stY, 0, legOffX*2.0, 0.052, 0.060, 0)

	// Thick planked oak apron with brass corner L-plates and rivets.
	mrltAddBox(m.wood, 0, apronBotY+apronH*0.5, 0, L-0.08, apronH, W-0.08, 0)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (L*0.5 - 0.045)
			cz := sz * (W*0.5 - 0.045)
			mrltAddBox(m.brass, cx, apronBotY+apronH*0.5, cz, 0.09, apronH+0.008, 0.09, 0)
			// Corner stud rivets.
			for _, dy := range []float64{-apronH * 0.28, apronH * 0.28} {
				mrltAddSphere(m.brass, cx+sx*0.046, apronBotY+apronH*0.5+dy, cz, 0.011, 6, 8)
				mrltAddSphere(m.brass, cx, apronBotY+apronH*0.5+dy, cz+sz*0.046, 0.011, 6, 8)
			}
		}
	}

	feltStartX := wheelX + wheelR + 0.07
	feltEndX := L*0.5 - 0.10
	feltLen := feltEndX - feltStartX
	if feltLen < 0.35 {
		feltLen = 0.35
		feltEndX = feltStartX + feltLen
	}
	feltCX := 0.5 * (feltStartX + feltEndX)
	feltW := W - 0.18

	// Wheel deck & green baize betting felt.
	wheelDeckLen := feltStartX - (-L * 0.5)
	mrltAddBox(m.wood, -L*0.5+wheelDeckLen*0.5, feltY-0.014, 0, wheelDeckLen-0.02, 0.050, W-0.06, 0)
	mrltAddBox(m.felt, feltCX, feltY-0.008, 0, feltLen, 0.018, feltW, 0)
	mrltAddBettingGrid(m.brass, feltStartX+0.05, feltEndX-0.05, -feltW*0.42, feltW*0.42, feltY+0.0025)

	// Rugged solid oak rail (no modern leather pad).
	mrltAddTableRail(m.wood, m.wood, L, W, feltY, railTopY, 0.080, false)

	// Wooden dealer paddle.
	mrltAddCroupierRake(m.wood, m.brass, feltEndX-0.20, feltY+0.008, -feltW*0.24, 0.46, -0.25)

	// Oak-and-brass roulette wheel.
	bowlH := math.Min(0.155, wheelR*0.37)
	mrltAddRouletteWheel(cfg, rng, wheelX, 0, feltY-bowlH*0.50, wheelR, bowlH, m, false)

	// Vintage clay chip stacks.
	mrltAddChipStacks(cfg, rng, feltStartX+0.10, feltEndX-0.12, -feltW*0.36, feltW*0.36, feltY+0.001, m, false)
}

// mrltBuildModern constructs a sleek black-lacquer high-roller casino table with
// canted pedestal base, chrome trim, and an illuminated LED number-history billboard pylon.
func mrltBuildModern(cfg mrltNormalizedOpts, rng *mrltRNG, m *mrltMaterials) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	wheelR := mrltClampWheelRadius(cfg.wheelRadius, L, W)

	railTopY := H
	railH := math.Min(0.060, H*0.075)
	feltY := railTopY - railH*0.45
	apronH := math.Min(0.115, H*0.14)
	apronBotY := feltY - apronH
	if apronBotY < H*0.58 {
		apronBotY = H * 0.58
	}

	wheelX := -L*0.5 + wheelR + 0.14
	if wheelX > -L*0.18 {
		wheelX = -L * 0.25
	}

	// Architectural twin slab pedestals with chrome floor plinths grounded at Y = 0.
	for _, px := range []float64{wheelX + wheelR*0.08, L*0.5 - L*0.24} {
		// Chrome base plinth.
		mrltAddBox(m.brass, px, 0.022, 0, W*0.22, 0.044, W*0.66, 0)
		// Sleek tapered lacquer pedestal slab.
		mrltAddBox(m.wood, px, apronBotY*0.5+0.02, 0, W*0.14, apronBotY-0.02, W*0.48, 0)
		// Vertical chrome accent strips on front/back of pedestal.
		mrltAddBox(m.brass, px, apronBotY*0.5+0.02, W*0.245, W*0.045, apronBotY-0.06, 0.016, 0)
		mrltAddBox(m.brass, px, apronBotY*0.5+0.02, -W*0.245, W*0.045, apronBotY-0.06, 0.016, 0)
	}
	// Recessed under-table LED accent beam connecting pedestals.
	mrltAddBox(m.wood, 0, apronBotY-0.025, 0, L*0.58, 0.05, W*0.14, 0)
	mrltAddBox(m.glow, 0, apronBotY-0.052, 0, L*0.52, 0.012, W*0.06, 0)

	// Sleek black-lacquer table apron + chrome perimeter trim.
	mrltAddBox(m.wood, 0, apronBotY+apronH*0.5, 0, L-0.06, apronH, W-0.06, 0)
	mrltAddBox(m.brass, 0, apronBotY+0.016, 0, L-0.048, 0.014, W-0.048, 0)

	feltStartX := wheelX + wheelR + 0.07
	feltEndX := L*0.5 - 0.10
	feltLen := feltEndX - feltStartX
	if feltLen < 0.35 {
		feltLen = 0.35
		feltEndX = feltStartX + feltLen
	}
	feltCX := 0.5 * (feltStartX + feltEndX)
	feltW := W - 0.19

	wheelDeckLen := feltStartX - (-L * 0.5)
	mrltAddBox(m.wood, -L*0.5+wheelDeckLen*0.5, feltY-0.014, 0, wheelDeckLen-0.02, 0.050, W-0.05, 0)
	mrltAddBox(m.felt, feltCX, feltY-0.008, 0, feltLen, 0.018, feltW, 0)
	mrltAddBettingGrid(m.brass, feltStartX+0.05, feltEndX-0.05, -feltW*0.42, feltW*0.42, feltY+0.0025)

	// Padded dark bumper rail + lacquer outer rim.
	mrltAddTableRail(m.wood, m.black, L, W, feltY, railTopY, 0.082, true)

	// Chrome-trimmed roulette wheel.
	bowlH := math.Min(0.155, wheelR*0.37)
	mrltAddRouletteWheel(cfg, rng, wheelX, 0, feltY-bowlH*0.50, wheelR, bowlH, m, false)

	// LED number-history billboard pylon mounted at the wheel end (-X, -Z corner).
	billX := -L*0.5 + 0.10
	billZ := -W*0.5 + 0.12
	poleTopY := railTopY + 0.24
	boardH := 0.56
	boardW := 0.24
	boardD := 0.042
	boardCY := poleTopY + boardH*0.5

	// Chrome pylon stanchion + collar.
	mrltAddCylinderOriented(m.brass, mrltVec3{billX, railTopY - 0.02, billZ}, mrltVec3{billX, poleTopY + 0.02, billZ}, 0.022, 0.018, 12, 0, false, true, true)
	mrltAddCylinderOriented(m.brass, mrltVec3{billX, railTopY - 0.005, billZ}, mrltVec3{billX, railTopY + 0.02, billZ}, 0.042, 0.036, 12, 0, false, true, true)
	// Sleek angled billboard housing facing players (+X / +Z).
	billYaw := 0.38
	mrltAddBox(m.wood, billX, boardCY, billZ, boardD, boardH, boardW, billYaw)
	mrltAddBox(m.brass, billX, boardCY+boardH*0.5+0.008, billZ, boardD+0.01, 0.018, boardW+0.012, billYaw)
	mrltAddBox(m.brass, billX, boardCY-boardH*0.5-0.008, billZ, boardD+0.01, 0.018, boardW+0.012, billYaw)
	// Glowing LED header bar + winning-number history cells on the front face.
	nx := math.Cos(billYaw)
	nz := -math.Sin(billYaw)
	tx := math.Sin(billYaw)
	tz := math.Cos(billYaw)
	faceOff := boardD*0.5 + 0.004
	mrltAddBox(m.glow, billX+nx*faceOff, boardCY+boardH*0.36, billZ+nz*faceOff, 0.008, 0.055, boardW*0.80, billYaw)
	rows := 6
	for r := 0; r < rows; r++ {
		ry := boardCY + boardH*0.20 - float64(r)*0.072
		colPick := r % 3
		// Left & right LED history cells.
		for c := 0; c < 2; c++ {
			lat := (float64(c) - 0.5) * (boardW * 0.42)
			cx := billX + nx*faceOff + tx*lat
			cz := billZ + nz*faceOff + tz*lat
			target := m.red
			if (colPick+c)%3 == 1 {
				target = m.black
			} else if r == 0 && c == 0 {
				target = m.green
			}
			mrltAddBox(target, cx, ry, cz, 0.008, 0.044, boardW*0.34, billYaw)
			// Glowing status pip next to cell.
			mrltAddBox(m.glow, cx+nx*0.004, ry, cz+nz*0.004, 0.004, 0.016, 0.016, billYaw)
		}
	}

	// Chip stacks on the betting layout.
	mrltAddChipStacks(cfg, rng, feltStartX+0.10, feltEndX-0.12, -feltW*0.36, feltW*0.36, feltY+0.001, m, false)
}

// mrltBuildScifi constructs a futuristic circular dark-alloy holographic roulette pod
// with glowing cyan/gold light pockets, levitating holographic spinner ring, and floating chips.
func mrltBuildScifi(cfg mrltNormalizedOpts, rng *mrltRNG, m *mrltMaterials) {
	H := cfg.height
	podR := math.Max(cfg.wheelRadius*1.75, math.Min(cfg.length, cfg.width)*0.52)
	wheelR := math.Min(cfg.wheelRadius, podR*0.62)
	segs := cfg.segments

	deckY := H - 0.05
	if deckY < 0.45 {
		deckY = H * 0.85
	}

	// Sculpted circular dark-alloy pedestal base grounded at Y = 0.
	baseProfile := []mrltProfilePt{
		{y: 0.00, r: podR * 0.72},
		{y: 0.05, r: podR * 0.70},
		{y: 0.09, r: podR * 0.58},
		{y: deckY * 0.35, r: podR * 0.34},
		{y: deckY * 0.68, r: podR * 0.38},
		{y: deckY * 0.86, r: podR * 0.86},
		{y: deckY - 0.01, r: podR * 1.00},
		{y: H, r: podR * 0.98},
		{y: H, r: podR * 0.90},
		{y: deckY, r: podR * 0.88},
		{y: deckY, r: wheelR * 1.04},
	}
	mrltAddLatheAt(m.wood, 0, 0, baseProfile, segs, true, false)

	// Glowing cyan energy ring around pedestal base & under console overhang.
	mrltAddTorusAt(m.glow, mrltVec3{0, 0.065, 0}, mrltVec3{0, 1, 0}, podR*0.68, 0.016, segs, 8)
	mrltAddTorusAt(m.glow, mrltVec3{0, deckY * 0.86, 0}, mrltVec3{0, 1, 0}, podR*0.87, 0.014, segs, 8)
	mrltAddTorusAt(m.brass, mrltVec3{0, H, 0}, mrltVec3{0, 1, 0}, podR*0.94, 0.015, segs, 8)

	// 6 radial armored support ribs around the pedestal.
	for i := 0; i < 6; i++ {
		a := float64(i) * math.Pi / 3.0
		p0 := mrltVec3{podR * 0.56 * math.Cos(a), 0.08, podR * 0.56 * math.Sin(a)}
		p1 := mrltVec3{podR * 0.84 * math.Cos(a), deckY * 0.86, podR * 0.84 * math.Sin(a)}
		mrltAddCylinderOriented(m.black, p0, p1, 0.036, 0.028, 6, a, true, true, true)
	}

	// Annular tactical betting deck surface (felt) around the central holographic wheel.
	mrltAddAnnulus(m.felt, 0, 0, deckY+0.002, wheelR*1.04, podR*0.89, segs)
	// Radial glowing holographic sector dividers on the annular console.
	divCount := 12
	for i := 0; i < divCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(divCount)
		rMid := 0.5 * (wheelR*1.08 + podR*0.86)
		rLen := podR*0.86 - wheelR*1.08
		mrltAddBox(m.glow, rMid*math.Cos(a), deckY+0.005, rMid*math.Sin(a), rLen, 0.005, 0.008, -a)
	}
	// Concentric brass ring on console deck.
	mrltAddTorusAt(m.brass, mrltVec3{0, deckY + 0.005, 0}, mrltVec3{0, 1, 0}, 0.5*(wheelR*1.08+podR*0.86), 0.005, segs, 6)

	// Central glowing roulette wheel.
	bowlH := math.Min(0.16, wheelR*0.40)
	mrltAddRouletteWheel(cfg, rng, 0, 0, deckY-bowlH*0.52, wheelR, bowlH, m, true)

	// Levitating holographic spinner ring hovering above the wheel bowl.
	spinRad := cfg.spinAngle * math.Pi / 180.0
	hoverY := deckY + bowlH*0.88 + 0.14
	mrltAddTorusAt(m.glow, mrltVec3{0, hoverY, 0}, mrltVec3{0, 1, 0}, wheelR*0.92, 0.014, segs, 8)
	mrltAddTorusAt(m.brass, mrltVec3{0, hoverY + 0.032, 0}, mrltVec3{0, 1, 0}, wheelR*0.72, 0.008, segs, 6)
	// 4 floating orbital projector chevrons rotated by spinAngle.
	for i := 0; i < 4; i++ {
		a := spinRad + float64(i)*math.Pi*0.5
		px := wheelR * 0.92 * math.Cos(a)
		pz := wheelR * 0.92 * math.Sin(a)
		mrltAddBox(m.brass, px, hoverY, pz, 0.048, 0.028, 0.032, -a)
		mrltAddSphere(m.glow, px*0.86, hoverY+0.025, pz*0.86, 0.015, 6, 8)
	}

	// Sci-fi hexagonal energy-chip stacks arranged around the annular console deck.
	if cfg.chips > 0 {
		rInner := wheelR*1.16 + 0.03
		rOuter := podR*0.84 - 0.03
		if rOuter <= rInner {
			rOuter = rInner + 0.05
		}
		for i := 0; i < cfg.chips; i++ {
			a := (2.0*math.Pi*float64(i))/float64(cfg.chips) + (rng.Float64()-0.5)*0.12
			r := rInner + (rOuter-rInner)*(0.25+0.55*rng.Float64())
			cx := r * math.Cos(a)
			cz := r * math.Sin(a)
			count := 3 + int(rng.Float64()*5.0)
			target := mrltPickChipSubmesh(i, m)
			mrltAddChipStack(target, m.glow, cx, deckY+0.004, cz, 0.021, 0.0045, count, 6, rng)
		}
	}
}

// mrltAddRouletteWheel builds a complete recessed circular roulette bowl with sloped ball track,
// 8 brass ball-deflector diamonds, spinning alternating red/black/green pocket rotor,
// radial brass frets, central brass spire turret with 4 cross-handles, and ivory ball.
func mrltAddRouletteWheel(cfg mrltNormalizedOpts, rng *mrltRNG, cx, cz, baseY, outerR, bowlH float64, m *mrltMaterials, isScifi bool) {
	segs := cfg.segments
	spinRad := cfg.spinAngle * math.Pi / 180.0

	rimY := baseY + bowlH
	trackY := baseY + bowlH*0.72
	apronInnerY := baseY + bowlH*0.44
	wellFloorY := baseY + bowlH*0.24

	// Outer mahogany/lacquer/alloy wheel bowl lathe profile.
	bowlProfile := []mrltProfilePt{
		{y: baseY, r: outerR * 0.88},
		{y: baseY + bowlH*0.20, r: outerR * 0.96},
		{y: baseY + bowlH*0.58, r: outerR * 1.00},
		{y: rimY - bowlH*0.08, r: outerR * 1.00},
		{y: rimY, r: outerR * 0.95},
		{y: rimY, r: outerR * 0.87},
		// Concave ball track recess.
		{y: trackY + bowlH*0.08, r: outerR * 0.84},
		{y: trackY, r: outerR * 0.80},
		// Sloped inner deflector apron descending toward pocket ring.
		{y: apronInnerY, r: outerR * 0.64},
		// Recessed inner rotor well wall & floor.
		{y: wellFloorY, r: outerR * 0.62},
		{y: wellFloorY, r: outerR * 0.04},
	}
	mrltAddLatheAt(m.wood, cx, cz, bowlProfile, segs, true, false)

	// Outer decorative brass rim ring around the wheel housing.
	mrltAddTorusAt(m.brass, mrltVec3{cx, rimY - bowlH*0.04, cz}, mrltVec3{0, 1, 0}, outerR*0.91, bowlH*0.042, segs, 8)
	if isScifi {
		mrltAddTorusAt(m.glow, mrltVec3{cx, trackY + bowlH*0.04, cz}, mrltVec3{0, 1, 0}, outerR*0.83, bowlH*0.032, segs, 8)
	}

	// 8 brass ball-deflector diamonds mounted around the sloped inner apron.
	deflectorR := outerR * 0.72
	deflectorY := 0.5*(trackY+apronInnerY) + bowlH*0.03
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi * 0.25
		dx := cx + deflectorR*math.Cos(a)
		dz := cz + deflectorR*math.Sin(a)
		// Alternate horizontal and vertical diamond orientation.
		sx, sz := outerR*0.055, outerR*0.026
		if i%2 == 1 {
			sx, sz = outerR*0.026, outerR*0.055
		}
		mrltAddBox(m.brass, dx, deflectorY, dz, sx, bowlH*0.055, sz, -a+math.Pi*0.25)
	}

	// Spinning rotor assembly: inner wooden cone + alternating 3D pockets + brass separator frets.
	rPocketOuter := outerR * 0.615
	rNumberInner := outerR * 0.515
	rPocketInner := outerR * 0.365
	yPocketOuter := wellFloorY + bowlH*0.22
	yPocketInner := wellFloorY + bowlH*0.14
	pocketThick := bowlH * 0.12

	// Central wooden rotor cone rising from pocket inner edge to turret base.
	coneProfile := []mrltProfilePt{
		{y: yPocketInner, r: rPocketInner},
		{y: yPocketInner + bowlH*0.22, r: outerR * 0.22},
		{y: yPocketInner + bowlH*0.32, r: outerR * 0.13},
	}
	mrltAddLatheAt(m.wood, cx, cz, coneProfile, segs, false, true)

	// Concentric brass framing rings around the pocket track.
	mrltAddTorusAt(m.brass, mrltVec3{cx, yPocketOuter + pocketThick*0.5, cz}, mrltVec3{0, 1, 0}, rPocketOuter, bowlH*0.028, segs, 6)
	mrltAddTorusAt(m.brass, mrltVec3{cx, 0.5*(yPocketOuter+yPocketInner) + pocketThick*0.5, cz}, mrltVec3{0, 1, 0}, rNumberInner, bowlH*0.022, segs, 6)
	mrltAddTorusAt(m.brass, mrltVec3{cx, yPocketInner + pocketThick*0.5, cz}, mrltVec3{0, 1, 0}, rPocketInner, bowlH*0.026, segs, 6)

	// Alternating red/black/green 3D pockets and radial brass frets.
	pockets := cfg.pockets
	stepA := 2.0 * math.Pi / float64(pockets)
	hasDoubleZero := pockets == 38
	for i := 0; i < pockets; i++ {
		a0 := spinRad + float64(i)*stepA
		a1 := a0 + stepA

		// Choose pocket material: 0 (and opposite 00 when 38 pockets) is green; others alternate red/black.
		var pocketMesh *mrltSubmesh
		if i == 0 || (hasDoubleZero && i == pockets/2) {
			pocketMesh = m.green
		} else if i%2 == 1 {
			pocketMesh = m.red
		} else {
			pocketMesh = m.black
		}

		// Slight inset so brass frets sit cleanly between pockets.
		pad := stepA * 0.04
		mrltAddWedgePocket(pocketMesh, cx, cz, yPocketInner, yPocketOuter, rPocketInner, rPocketOuter, a0+pad, a1-pad, pocketThick)

		// Radial brass fret divider along a0.
		rMid := 0.5 * (rPocketInner + rPocketOuter)
		fretLen := rPocketOuter - rPocketInner
		fretY := 0.5*(yPocketInner+yPocketOuter) + pocketThick*0.65
		mrltAddBox(m.brass,
			cx+rMid*math.Cos(a0),
			fretY,
			cz+rMid*math.Sin(a0),
			fretLen,
			bowlH*0.075,
			math.Max(0.0035, outerR*0.011),
			-a0)
	}

	// Polished brass central spire turret with 4 cross-handles.
	turretBaseY := yPocketInner + bowlH*0.28
	turretH := bowlH * 0.92
	turretTopY := turretBaseY + turretH
	turretSegs := mrltClampInt(segs/2, 12, 24)
	turretProfile := []mrltProfilePt{
		{y: turretBaseY, r: outerR * 0.145},
		{y: turretBaseY + turretH*0.14, r: outerR * 0.130},
		{y: turretBaseY + turretH*0.26, r: outerR * 0.072},
		{y: turretBaseY + turretH*0.48, r: outerR * 0.095},
		{y: turretBaseY + turretH*0.68, r: outerR * 0.056},
		{y: turretBaseY + turretH*0.86, r: outerR * 0.042},
		{y: turretTopY - outerR*0.03, r: outerR * 0.025},
	}
	mrltAddLatheAt(m.brass, cx, cz, turretProfile, turretSegs, true, true)
	// Crowning finial sphere on turret apex.
	if isScifi {
		mrltAddSphere(m.glow, cx, turretTopY, cz, outerR*0.058, 8, 12)
	} else {
		mrltAddSphere(m.brass, cx, turretTopY, cz, outerR*0.052, 8, 12)
	}

	// 4 radial cross-handles with spherical end knobs.
	handleY := turretBaseY + turretH*0.52
	handleLen := outerR * 0.27
	for i := 0; i < 4; i++ {
		a := spinRad + float64(i)*math.Pi*0.5
		dx, dz := math.Cos(a), math.Sin(a)
		p0 := mrltVec3{cx + dx*outerR*0.05, handleY, cz + dz*outerR*0.05}
		p1 := mrltVec3{cx + dx*handleLen, handleY, cz + dz*handleLen}
		mrltAddCylinderOriented(m.brass, p0, p1, outerR*0.020, outerR*0.016, 10, 0, false, false, true)
		mrltAddSphere(m.brass, p1.x, p1.y, p1.z, outerR*0.030, 6, 10)
	}

	// Ivory roulette ball resting deterministically in a pocket (or on the ball track).
	ballPocket := int(math.Floor(rng.Float64() * float64(pockets)))
	ballA := spinRad + (float64(ballPocket)+0.5)*stepA
	ballR := math.Max(0.008, outerR*0.034)
	ballRingR := 0.5 * (rPocketInner + rNumberInner)
	ballY := 0.5*(yPocketInner+yPocketOuter) + pocketThick + ballR*0.68
	mrltAddSphere(m.ivory, cx+ballRingR*math.Cos(ballA), ballY, cz+ballRingR*math.Sin(ballA), ballR, 8, 12)
}

// mrltAddTableRail builds the perimeter table rail (outer mahogany/oak rim + optional padded leather bumper).
func mrltAddTableRail(wood, pad *mrltSubmesh, L, W, feltY, railTopY, railW float64, padded bool) {
	railH := railTopY - feltY + 0.02
	railCY := railTopY - railH*0.5
	halfL := L * 0.5
	halfW := W * 0.5

	// Outer wooden trim rim (4 sides).
	outerT := railW * 0.45
	mrltAddBox(wood, 0, railCY, halfW-outerT*0.5, L, railH, outerT, 0)
	mrltAddBox(wood, 0, railCY, -halfW+outerT*0.5, L, railH, outerT, 0)
	mrltAddBox(wood, halfL-outerT*0.5, railCY, 0, outerT, railH, W-outerT*2.0, 0)
	mrltAddBox(wood, -halfL+outerT*0.5, railCY, 0, outerT, railH, W-outerT*2.0, 0)

	// Inner padded bumper rail (slightly raised and rounded).
	padT := railW * 0.58
	padH := railH * 0.92
	padY := railTopY - padH*0.46
	if padded {
		padY += 0.006
	}
	inL := L - outerT*2.0
	inW := W - outerT*2.0
	mrltAddBox(pad, 0, padY, inW*0.5-padT*0.5, inL, padH, padT, 0)
	mrltAddBox(pad, 0, padY, -inW*0.5+padT*0.5, inL, padH, padT, 0)
	mrltAddBox(pad, inL*0.5-padT*0.5, padY, 0, padT, padH, inW-padT*2.0, 0)
	mrltAddBox(pad, -inL*0.5+padT*0.5, padY, 0, padT, padH, inW-padT*2.0, 0)
}

// mrltAddBettingGrid adds raised brass/gold betting layout grid lines across the felt rectangle.
func mrltAddBettingGrid(brass *mrltSubmesh, x0, x1, z0, z1, y float64) {
	lenX := x1 - x0
	lenZ := z1 - z0
	if lenX <= 0.1 || lenZ <= 0.1 {
		return
	}
	lineW := 0.007
	lineH := 0.003
	cx := 0.5 * (x0 + x1)
	cz := 0.5 * (z0 + z1)

	// Outer border frame.
	mrltAddBox(brass, cx, y, z0, lenX, lineH, lineW, 0)
	mrltAddBox(brass, cx, y, z1, lenX, lineH, lineW, 0)
	mrltAddBox(brass, x0, y, cz, lineW, lineH, lenZ, 0)
	mrltAddBox(brass, x1, y, cz, lineW, lineH, lenZ, 0)

	// Main 3-row inside-bet horizontal dividers + outside-bet row.
	gridZ0 := z0 + lenZ*0.24
	for r := 0; r <= 3; r++ {
		rz := gridZ0 + (z1-gridZ0)*float64(r)/3.0
		mrltAddBox(brass, cx, y, rz, lenX, lineH, lineW*0.85, 0)
	}
	// 12 vertical column dividers (plus zero box on left).
	zeroX := x0 + lenX*0.10
	cols := 12
	for c := 0; c <= cols; c++ {
		vx := zeroX + (x1-zeroX)*float64(c)/float64(cols)
		mrltAddBox(brass, vx, y, 0.5*(gridZ0+z1), lineW*0.85, lineH, z1-gridZ0, 0)
	}
	// Outside-bet 3 dozen dividers.
	for d := 1; d < 3; d++ {
		vx := zeroX + (x1-zeroX)*float64(d)/3.0
		mrltAddBox(brass, vx, y, 0.5*(z0+gridZ0), lineW*0.85, lineH, gridZ0-z0, 0)
	}
}

// mrltAddCroupierRake builds a mahogany-and-brass croupier chip rake resting on the felt.
func mrltAddCroupierRake(wood, brass *mrltSubmesh, x, y, z, length, yaw float64) {
	dx, dz := math.Cos(yaw), math.Sin(yaw)
	p0 := mrltVec3{x, y + 0.008, z}
	p1 := mrltVec3{x + dx*length, y + 0.008, z + dz*length}
	mrltAddCylinderOriented(wood, p0, p1, 0.008, 0.007, 8, 0, false, true, true)
	mrltAddBox(brass, p1.x, y+0.011, p1.z, 0.014, 0.022, 0.13, -yaw)
}

// mrltAddChipStacks places deterministic casino chip stacks across the betting felt rectangle.
func mrltAddChipStacks(cfg mrltNormalizedOpts, rng *mrltRNG, x0, x1, z0, z1, y float64, m *mrltMaterials, hexChips bool) {
	if cfg.chips <= 0 {
		return
	}
	sides := 12
	if hexChips {
		sides = 6
	}
	chipR := 0.0195
	chipH := 0.0038
	for i := 0; i < cfg.chips; i++ {
		// Distribute across grid with deterministic jitter so stacks don't pile on one point.
		cols := 4
		rows := (cfg.chips + cols - 1) / cols
		if rows < 1 {
			rows = 1
		}
		col := i % cols
		row := i / cols
		u := (float64(col) + 0.25 + 0.50*rng.Float64()) / float64(cols)
		v := (float64(row) + 0.25 + 0.50*rng.Float64()) / float64(rows)
		cx := x0 + u*(x1-x0)
		cz := z0 + v*(z1-z0)
		count := 3 + int(rng.Float64()*7.0)
		target := mrltPickChipSubmesh(i, m)
		mrltAddChipStack(target, m.ivory, cx, y, cz, chipR, chipH, count, sides, rng)
	}
}

func mrltPickChipSubmesh(idx int, m *mrltMaterials) *mrltSubmesh {
	switch idx % 5 {
	case 0:
		return m.red
	case 1:
		return m.black
	case 2:
		return m.green
	case 3:
		return m.ivory
	default:
		return m.brass
	}
}

func mrltAddChipStack(chipMesh, accentMesh *mrltSubmesh, cx, baseY, cz, r, h float64, count, sides int, rng *mrltRNG) {
	for i := 0; i < count; i++ {
		jx := (rng.Float64() - 0.5) * r * 0.16
		jz := (rng.Float64() - 0.5) * r * 0.16
		y0 := baseY + float64(i)*h
		y1 := y0 + h*0.92
		target := chipMesh
		if i == count-1 && count >= 5 && chipMesh != accentMesh {
			// Top accent chip on tall stacks for visual contrast.
			target = accentMesh
		}
		mrltAddCylinderOriented(target,
			mrltVec3{cx + jx, y0, cz + jz},
			mrltVec3{cx + jx, y1, cz + jz},
			r, r, sides, rng.Float64()*0.5, sides <= 6, i == 0, true)
	}
}

func mrltClampWheelRadius(wheelR, L, W float64) float64 {
	maxR := math.Min(W*0.42, L*0.28)
	if maxR < 0.12 {
		maxR = 0.12
	}
	if wheelR > maxR {
		return maxR
	}
	return wheelR
}

func mrltClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// mrltSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mrltSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrltSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mrltNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrltSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mrltSubmesh) AddFlatQuad(p0, p1, p2, p3 mrltVec3) {
	nx, ny, nz := mrltTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	ia := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
	ib := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
	ic := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
	id := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mrltVec3 struct {
	x, y, z float64
}

func mrltAdd(a, b mrltVec3) mrltVec3 { return mrltVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mrltSub(a, b mrltVec3) mrltVec3 { return mrltVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mrltScale(a mrltVec3, s float64) mrltVec3 { return mrltVec3{a.x * s, a.y * s, a.z * s} }

func mrltCross(a, b mrltVec3) mrltVec3 {
	return mrltVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mrltUnit(a mrltVec3) mrltVec3 {
	nx, ny, nz := mrltNormalize3(a.x, a.y, a.z)
	return mrltVec3{nx, ny, nz}
}

func mrltOrthoBasis(axis mrltVec3) (mrltVec3, mrltVec3, mrltVec3) {
	w := mrltUnit(axis)
	ref := mrltVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mrltVec3{1, 0, 0}
	}
	u := mrltUnit(mrltCross(ref, w))
	v := mrltUnit(mrltCross(w, u))
	return u, v, w
}

type mrltProfilePt struct {
	y float64
	r float64
}

// mrltAddBox appends an oriented 3D box centered at (cx, cy, cz) rotated around Y by yaw.
func mrltAddBox(m *mrltSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) mrltVec3 {
		return mrltVec3{
			x: cx + lx*c + lz*s,
			y: cy + ly,
			z: cz - lx*s + lz*c,
		}
	}

	// 8 corners.
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	// 6 faces with outward CCW winding.
	m.AddFlatQuad(p001, p101, p111, p011) // +Z
	m.AddFlatQuad(p100, p000, p010, p110) // -Z
	m.AddFlatQuad(p101, p100, p110, p111) // +X
	m.AddFlatQuad(p000, p001, p011, p010) // -X
	m.AddFlatQuad(p011, p111, p110, p010) // +Y
	m.AddFlatQuad(p000, p100, p101, p001) // -Y
}

// mrltAddWedgePocket appends a 3D annular sector wedge between angles [a0, a1] and radii [rIn, rOut].
func mrltAddWedgePocket(m *mrltSubmesh, cx, cz, yIn, yOut, rIn, rOut, a0, a1, thick float64) {
	if a1 <= a0+1e-6 || rOut <= rIn+1e-6 || thick <= 1e-6 {
		return
	}
	c0, s0 := math.Cos(a0), math.Sin(a0)
	c1, s1 := math.Cos(a1), math.Sin(a1)

	// Bottom and top 4 corners of the wedge.
	bi0 := mrltVec3{cx + rIn*c0, yIn, cz + rIn*s0}
	bo0 := mrltVec3{cx + rOut*c0, yOut, cz + rOut*s0}
	bo1 := mrltVec3{cx + rOut*c1, yOut, cz + rOut*s1}
	bi1 := mrltVec3{cx + rIn*c1, yIn, cz + rIn*s1}

	ti0 := mrltVec3{bi0.x, bi0.y + thick, bi0.z}
	to0 := mrltVec3{bo0.x, bo0.y + thick, bo0.z}
	to1 := mrltVec3{bo1.x, bo1.y + thick, bo1.z}
	ti1 := mrltVec3{bi1.x, bi1.y + thick, bi1.z}

	// Top face (+Y outward).
	m.AddFlatQuad(ti0, ti1, to1, to0)
	// Bottom face (-Y outward).
	m.AddFlatQuad(bi0, bo0, bo1, bi1)
	// Outer curved chord face.
	m.AddFlatQuad(bo0, to0, to1, bo1)
	// Inner curved chord face.
	m.AddFlatQuad(bi1, ti1, ti0, bi0)
	// Side a0.
	m.AddFlatQuad(bi0, ti0, to0, bo0)
	// Side a1.
	m.AddFlatQuad(bo1, to1, ti1, bi1)
}

// mrltAddAnnulus adds a flat horizontal annular ring at height y facing +Y.
func mrltAddAnnulus(m *mrltSubmesh, cx, cz, y, rIn, rOut float64, segs int) {
	if segs < 6 || rOut <= rIn+1e-6 {
		return
	}
	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		va := m.AddVertex(cx+rIn*c0, y, cz+rIn*s0, 0, 1, 0, u0, 0)
		vb := m.AddVertex(cx+rIn*c1, y, cz+rIn*s1, 0, 1, 0, u1, 0)
		vc := m.AddVertex(cx+rOut*c1, y, cz+rOut*s1, 0, 1, 0, u1, 1)
		vd := m.AddVertex(cx+rOut*c0, y, cz+rOut*s0, 0, 1, 0, u0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}
}

// mrltAddLatheAt revolves a vertical profile around the vertical axis through (cx, cz).
func mrltAddLatheAt(m *mrltSubmesh, cx, cz float64, pts []mrltProfilePt, segments int, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}

	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		totalArc += math.Hypot(pts[i].y-pts[i-1].y, pts[i].r-pts[i-1].r)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dy := p1.y - p0.y
		dr := p1.r - p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < segments; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segments)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			va := m.AddVertex(cx+p0.r*c0, p0.y, cz+p0.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i])
			vb := m.AddVertex(cx+p0.r*c1, p0.y, cz+p0.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i])
			vc := m.AddVertex(cx+p1.r*c1, p1.y, cz+p1.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i+1])
			vd := m.AddVertex(cx+p1.r*c0, p1.y, cz+p1.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i+1])

			if p0.r > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if p1.r > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		r0 := pts[0].r
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r0*c, y0, cz+r0*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		r1 := last.r
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r1*c, y1, cz+r1*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mrltAddCylinderOriented adds a frustum or prism along p0 -> p1 with outward normals and UVs.
func mrltAddCylinderOriented(m *mrltSubmesh, p0, p1 mrltVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mrltSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mrltOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mrltVec3, rad, angle float64) mrltVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mrltAdd(base, mrltAdd(mrltScale(uAxis, rad*c), mrltScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mrltVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mrltAdd(mrltScale(uAxis, c), mrltScale(vAxis, s))
		return mrltUnit(mrltAdd(mrltScale(radDir, nr), mrltScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mrltScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mrltAddTorusAt builds a closed torus ring centered at center with normal along axis.
func mrltAddTorusAt(m *mrltSubmesh, center, axis mrltVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mrltOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mrltVec3, mrltVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mrltAdd(mrltScale(uAxis, ca), mrltScale(vAxis, sa))
		n := mrltUnit(mrltAdd(mrltScale(radDir, cb), mrltScale(wAxis, sb)))
		p := mrltAdd(center, mrltAdd(mrltScale(radDir, majorR+minorR*cb), mrltScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// mrltAddSphere appends a UV sphere with outward normals centered at (cx, cy, cz).
func mrltAddSphere(m *mrltSubmesh, cx, cy, cz, r float64, stacks, slices int) {
	if r <= 1e-8 || stacks < 4 || slices < 6 {
		return
	}
	base := uint32(len(m.positions))
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := math.Pi * v
		sinPhi, cosPhi := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := 2.0 * math.Pi * u
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			m.AddVertex(cx+r*nx, cy+r*ny, cz+r*nz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(slices + 1)
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			if i != 0 {
				m.AddTri(a, d, b)
			}
			if i != stacks-1 {
				m.AddTri(d, c, b)
			}
		}
	}
}

func mrltTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mrltNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mrltNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mrltLerpColor(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mrltTintColor(c [3]float64, sr, sg, sb float64) [3]float64 {
	clamp := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	return [3]float64{clamp(c[0] * sr), clamp(c[1] * sg), clamp(c[2] * sb)}
}

type mrltRNG struct {
	state uint64
}

func mrltNewRNG(seed int64) *mrltRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrltRNG{state: s}
}

func (r *mrltRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrltRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mrltCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrltCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrltCleanZero(v[0]), mrltCleanZero(v[1]), mrltCleanZero(v[2])}
}

func mrltIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrltParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mrltSRGBToLinear(float64(r) / 255.0),
		mrltSRGBToLinear(float64(g) / 255.0),
		mrltSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mrltSRGBToLinear(c float64) float64 {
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

func mrltWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshroulette-*.tmp")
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
