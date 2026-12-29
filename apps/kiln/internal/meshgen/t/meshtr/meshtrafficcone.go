package meshtr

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
	mtrfcDefaultStyle     = "cone"
	mtrfcDefaultHeight    = 0.75
	mtrfcDefaultBaseWidth = 0.38
	mtrfcDefaultStack     = 1
	mtrfcMinStack         = 1
	mtrfcMaxStack         = 5
	mtrfcDefaultSeed      = int64(1)
)

var MeshtrafficconeCommand = &clikit.Command{
	Name:    "meshtrafficcone",
	Summary: "Generate procedural highway traffic cone, roadwork bollard drum, and airport runway safety cone GLBs",
	Define:  mtrfcDefine,
}

type mtrfcOptions struct {
	Style     string
	Height    float64
	BaseWidth float64
	BaseShape string
	Stack     int
	Material  string
	Lit       bool
	Seed      int64
}

type mtrfcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	BaseWidth float64    `json:"base_width"`
	BaseShape string     `json:"base_shape"`
	Stack     int        `json:"stack"`
	Material  string     `json:"material"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mtrfcResult struct {
	clikit.Result
	mtrfcReport
}

func mtrfcDefaultOptions() mtrfcOptions {
	return mtrfcOptions{
		Style:     mtrfcDefaultStyle,
		Height:    mtrfcDefaultHeight,
		BaseWidth: mtrfcDefaultBaseWidth,
		BaseShape: "",
		Stack:     mtrfcDefaultStack,
		Material:  "",
		Lit:       false,
		Seed:      mtrfcDefaultSeed,
	}
}

func mtrfcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mtrfcDefaultOptions()
	var (
		outPath   string
		style     string
		height    float64
		baseWidth float64
		baseShape string
		stack     int
		material  string
		lit       bool
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "traffic cone `style`: cone, drum, or runway")
	fs.Float64Var(&height, "height", defaults.Height, "overall cone or drum `height` in meters (0.35..1.50)")
	fs.Float64Var(&baseWidth, "base-width", defaults.BaseWidth, "weighted base footprint `width` in meters (0.24..0.85)")
	fs.StringVar(&baseShape, "base", defaults.BaseShape, "weighted base `shape`: square or octagonal (default: style default)")
	fs.IntVar(&stack, "stack", defaults.Stack, "number of nested cones for cone style (1..5)")
	fs.StringVar(&material, "material", defaults.Material, "material `preset`: orange, lime, blue, weathered, or aviation (default: style default)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "enable emissive flashing amber LED topper or runway strobe beacon")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for micro-alignment variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh trafficcone takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh trafficcone needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mtrfcValidStyle(styleNorm) {
			return clikit.Usagef("-style must be cone, drum, or runway, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.35 || height > 1.50 {
			return clikit.Usagef("-height must be in [0.35, 1.50], got %v", height)
		}
		if math.IsNaN(baseWidth) || math.IsInf(baseWidth, 0) || baseWidth < 0.24 || baseWidth > 0.85 {
			return clikit.Usagef("-base-width must be in [0.24, 0.85], got %v", baseWidth)
		}

		baseNorm := strings.ToLower(strings.TrimSpace(baseShape))
		if baseNorm != "" && !mtrfcValidBaseShape(baseNorm) {
			return clikit.Usagef("-base must be square or octagonal, got %q", baseShape)
		}

		if stack < mtrfcMinStack || stack > mtrfcMaxStack {
			return clikit.Usagef("-stack must be in [%d, %d], got %d", mtrfcMinStack, mtrfcMaxStack, stack)
		}
		if stack > 1 && styleNorm != "cone" {
			return clikit.Usagef("-stack > 1 is only supported for style cone, got %d for %q", stack, styleNorm)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm != "" && !mtrfcValidMaterial(matNorm) {
			return clikit.Usagef("-material must be orange, lime, blue, weathered, or aviation, got %q", material)
		}

		opts := mtrfcOptions{
			Style:     styleNorm,
			Height:    height,
			BaseWidth: baseWidth,
			BaseShape: baseNorm,
			Stack:     stack,
			Material:  matNorm,
			Lit:       lit,
			Seed:      seed,
		}

		rep, err := mtrfcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrfcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtrafficcone"},
			mtrfcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, base=%s, height=%.2fm, baseWidth=%.2fm, stack=%d, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.BaseShape, rep.Height, rep.BaseWidth, rep.Stack, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mtrfcValidStyle(s string) bool {
	switch s {
	case "cone", "drum", "runway":
		return true
	default:
		return false
	}
}

func mtrfcValidBaseShape(s string) bool {
	switch s {
	case "square", "octagonal":
		return true
	default:
		return false
	}
}

func mtrfcValidMaterial(s string) bool {
	switch s {
	case "orange", "lime", "blue", "weathered", "aviation":
		return true
	default:
		return false
	}
}

func mtrfcResolveBaseShape(style, requested string) string {
	if requested != "" {
		return requested
	}
	if style == "cone" {
		return "square"
	}
	return "octagonal"
}

func mtrfcResolveMaterial(style, requested string) string {
	if requested != "" {
		return requested
	}
	if style == "runway" {
		return "aviation"
	}
	return "orange"
}

// =============================================================================
// Materials & Builder State
// =============================================================================

type mtrfcSlot int

const (
	mtrfcSlotBody mtrfcSlot = iota
	mtrfcSlotReflective
	mtrfcSlotBaseRubber
	mtrfcSlotTrimDark
	mtrfcSlotMetal
	mtrfcSlotAmberLens
	mtrfcSlotBeaconCore
	mtrfcSlotCount
)

type mtrfcMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  [3]float64
}

func mtrfcPaletteForMaterial(preset string, lit bool) [mtrfcSlotCount]mtrfcMatSpec {
	var lensEm, coreEm [3]float64
	if lit {
		lensEm = [3]float64{2.60, 1.35, 0.12}
		coreEm = [3]float64{3.60, 2.20, 0.28}
	}

	var body mtrfcMatSpec
	var reflective mtrfcMatSpec
	var rubber mtrfcMatSpec

	switch preset {
	case "lime":
		body = mtrfcMatSpec{name: "trafficcone_pvc_lime", color: mtrfcHexLinear(0xc4, 0xee, 0x1e), roughness: 0.36, metallic: 0.02}
		reflective = mtrfcMatSpec{name: "trafficcone_reflective_silver", color: mtrfcHexLinear(0xee, 0xf2, 0xf6), roughness: 0.18, metallic: 0.24}
		rubber = mtrfcMatSpec{name: "trafficcone_rubber_base", color: mtrfcHexLinear(0x19, 0x1b, 0x1e), roughness: 0.92, metallic: 0.02}
	case "blue":
		body = mtrfcMatSpec{name: "trafficcone_pvc_blue", color: mtrfcHexLinear(0x16, 0x62, 0xd4), roughness: 0.36, metallic: 0.02}
		reflective = mtrfcMatSpec{name: "trafficcone_reflective_silver", color: mtrfcHexLinear(0xee, 0xf2, 0xf6), roughness: 0.18, metallic: 0.24}
		rubber = mtrfcMatSpec{name: "trafficcone_rubber_base", color: mtrfcHexLinear(0x19, 0x1b, 0x1e), roughness: 0.92, metallic: 0.02}
	case "weathered":
		body = mtrfcMatSpec{name: "trafficcone_pvc_weathered_orange", color: mtrfcHexLinear(0xc9, 0x54, 0x22), roughness: 0.64, metallic: 0.02}
		reflective = mtrfcMatSpec{name: "trafficcone_reflective_scuffed", color: mtrfcHexLinear(0xc8, 0xcc, 0xd0), roughness: 0.42, metallic: 0.16}
		rubber = mtrfcMatSpec{name: "trafficcone_rubber_dusty", color: mtrfcHexLinear(0x2b, 0x2c, 0x2d), roughness: 0.95, metallic: 0.01}
	case "aviation":
		body = mtrfcMatSpec{name: "trafficcone_aviation_orange", color: mtrfcHexLinear(0xf2, 0x3b, 0x0c), roughness: 0.30, metallic: 0.03}
		reflective = mtrfcMatSpec{name: "trafficcone_reflective_aviation_white", color: mtrfcHexLinear(0xf5, 0xf7, 0xfa), roughness: 0.15, metallic: 0.28}
		rubber = mtrfcMatSpec{name: "trafficcone_ballast_rubber", color: mtrfcHexLinear(0x16, 0x18, 0x1b), roughness: 0.90, metallic: 0.03}
	default: // "orange"
		body = mtrfcMatSpec{name: "trafficcone_pvc_orange", color: mtrfcHexLinear(0xf7, 0x52, 0x0e), roughness: 0.34, metallic: 0.02}
		reflective = mtrfcMatSpec{name: "trafficcone_reflective_silver", color: mtrfcHexLinear(0xee, 0xf2, 0xf6), roughness: 0.18, metallic: 0.24}
		rubber = mtrfcMatSpec{name: "trafficcone_rubber_base", color: mtrfcHexLinear(0x18, 0x1a, 0x1d), roughness: 0.92, metallic: 0.02}
	}

	return [mtrfcSlotCount]mtrfcMatSpec{
		mtrfcSlotBody:       body,
		mtrfcSlotReflective: reflective,
		mtrfcSlotBaseRubber: rubber,
		mtrfcSlotTrimDark:   {name: "trafficcone_polymer_trim", color: mtrfcHexLinear(0x23, 0x26, 0x2b), roughness: 0.62, metallic: 0.06},
		mtrfcSlotMetal:      {name: "trafficcone_galvanized_steel", color: mtrfcHexLinear(0xb6, 0xbe, 0xc6), roughness: 0.32, metallic: 0.86},
		mtrfcSlotAmberLens:  {name: "trafficcone_amber_led_lens", color: mtrfcHexLinear(0xf4, 0x9b, 0x12), roughness: 0.14, metallic: 0.05, emissive: lensEm},
		mtrfcSlotBeaconCore: {name: "trafficcone_amber_led_core", color: mtrfcHexLinear(0xff, 0xd4, 0x48), roughness: 0.12, metallic: 0.40, emissive: coreEm},
	}
}

type mtrfcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtrfcBuilder struct {
	subs [mtrfcSlotCount]mtrfcSubmesh
	rng  *mtrfcRNG
}

func mtrfcNewBuilder(seed int64) *mtrfcBuilder {
	return &mtrfcBuilder{
		rng: mtrfcNewRNG(seed),
	}
}

func (b *mtrfcBuilder) sub(slot mtrfcSlot) *mtrfcSubmesh {
	return &b.subs[slot]
}

// =============================================================================
// Top-Level Build & Export
// =============================================================================

func mtrfcBuild(opts mtrfcOptions) (*scenemodel.Built, mtrfcReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if !mtrfcValidStyle(style) {
		return nil, mtrfcReport{}, fmt.Errorf("gen mesh trafficcone: unsupported style %q", opts.Style)
	}
	if opts.Height <= 0 || opts.BaseWidth <= 0 {
		return nil, mtrfcReport{}, fmt.Errorf("gen mesh trafficcone: dimensions must be > 0")
	}
	stack := opts.Stack
	if stack < mtrfcMinStack {
		stack = mtrfcMinStack
	}
	if stack > mtrfcMaxStack {
		return nil, mtrfcReport{}, fmt.Errorf("gen mesh trafficcone: stack must be in [%d, %d], got %d", mtrfcMinStack, mtrfcMaxStack, stack)
	}
	if stack > 1 && style != "cone" {
		return nil, mtrfcReport{}, fmt.Errorf("gen mesh trafficcone: stack > 1 is only supported for style cone")
	}

	baseShape := mtrfcResolveBaseShape(style, strings.ToLower(strings.TrimSpace(opts.BaseShape)))
	if !mtrfcValidBaseShape(baseShape) {
		return nil, mtrfcReport{}, fmt.Errorf("gen mesh trafficcone: unsupported base shape %q", opts.BaseShape)
	}
	matPreset := mtrfcResolveMaterial(style, strings.ToLower(strings.TrimSpace(opts.Material)))
	if !mtrfcValidMaterial(matPreset) {
		return nil, mtrfcReport{}, fmt.Errorf("gen mesh trafficcone: unsupported material preset %q", opts.Material)
	}

	resolved := opts
	resolved.Style = style
	resolved.BaseShape = baseShape
	resolved.Material = matPreset
	resolved.Stack = stack

	b := mtrfcNewBuilder(resolved.Seed)
	switch style {
	case "cone":
		mtrfcBuildConeStyle(b, resolved)
	case "drum":
		mtrfcBuildDrumStyle(b, resolved)
	case "runway":
		mtrfcBuildRunwayStyle(b, resolved)
	}

	// Ground the entire assembly cleanly so bottom cleats rest at minY == 0.
	minY := math.Inf(1)
	for i := range b.subs {
		for _, p := range b.subs[i].positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for i := range b.subs {
			for j := range b.subs[i].positions {
				b.subs[i].positions[j].Y += shift
			}
		}
	}

	palette := mtrfcPaletteForMaterial(matPreset, resolved.Lit)
	var parts []scenemodel.Part
	var matNames []string
	for i := mtrfcSlot(0); i < mtrfcSlotCount; i++ {
		sub := &b.subs[i]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		spec := palette[i]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        spec.name,
			DoubleSided: spec.name == "trafficcone_reflective_aviation_white", // seen from both sides
			BaseColor:   math3d.Vec4{X: float32(spec.color[0]), Y: float32(spec.color[1]), Z: float32(spec.color[2]), W: 1},
			Roughness:   spec.roughness,
			Metallic:    spec.metallic,
			Emissive: math3d.Vec3{
				X: float32(spec.emissive[0]),
				Y: float32(spec.emissive[1]),
				Z: float32(spec.emissive[2]),
			},
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.WithArea(sub.positions, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("traffic_cone")
	if err := root.AddChild(node); err != nil {
		return nil, mtrfcReport{}, fmt.Errorf("gen mesh trafficcone: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"traffic_cone": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "traffic_cone",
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

	rep := mtrfcReport{
		Style:     style,
		Height:    resolved.Height,
		BaseWidth: resolved.BaseWidth,
		BaseShape: baseShape,
		Stack:     stack,
		Material:  matPreset,
		Lit:       resolved.Lit,
		Seed:      resolved.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtrfcCleanVec3(bMin),
		BoundsMax: mtrfcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtrfcWriteGLB(outPath string, opts mtrfcOptions) (mtrfcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrfcReport{}, errors.New("gen mesh trafficcone: output path is required")
	}
	built, rep, err := mtrfcBuild(opts)
	if err != nil {
		return mtrfcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrfcReport{}, fmt.Errorf("gen mesh trafficcone: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrfcReport{}, fmt.Errorf("gen mesh trafficcone: mkdir: %w", err)
	}
	if err := mtrfcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrfcReport{}, fmt.Errorf("gen mesh trafficcone: write glb: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Style 1: Classic Weighted-Base Orange Highway Cone
// =============================================================================

func mtrfcBuildConeStyle(b *mtrfcBuilder, opts mtrfcOptions) {
	h := opts.Height
	stackStep := h * 0.135

	for k := 0; k < opts.Stack; k++ {
		yOff := float64(k) * stackStep
		yaw := 0.0
		if k > 0 {
			// Subtle deterministic micro-twist for nested cones.
			yaw = (b.rng.float64()*2.0 - 1.0) * 0.07
		}
		isTop := k == opts.Stack-1
		mtrfcBuildSingleCone(b, opts, yOff, yaw, isTop)
	}
}

func mtrfcBuildSingleCone(b *mtrfcBuilder, opts mtrfcOptions, yOff, yaw float64, isTop bool) {
	h := opts.Height
	bw := opts.BaseWidth
	cleatH := math.Max(0.008, h*0.014)
	baseSlabH := math.Max(0.032, h*0.068)
	yBaseTop := yOff + cleatH + baseSlabH

	// 1. Weighted black rubber base + anti-skid cleats.
	mtrfcAddWeightedBase(b, opts.BaseShape, bw, yOff, cleatH, baseSlabH, yaw, false)

	// 2. Molded base-to-cone locking collar flange.
	coneBaseR := math.Min(bw*0.36, h*0.21)
	coneTopR := math.Max(0.022, coneBaseR*0.26)
	collarH := math.Max(0.016, h*0.030)

	b.sub(mtrfcSlotTrimDark).addFrustumY(0, 0, yBaseTop-0.002, yBaseTop+collarH, coneBaseR*1.12, coneBaseR*1.02, 28, false, true)
	// Four anti-jam stacking lugs around the lower collar.
	for i := 0; i < 4; i++ {
		ang := yaw + float64(i)*math.Pi*0.5 + math.Pi*0.25
		rLug := coneBaseR * 1.05
		b.sub(mtrfcSlotTrimDark).addBoxRotY(
			math.Cos(ang)*rLug,
			yBaseTop+collarH*0.55,
			math.Sin(ang)*rLug,
			coneBaseR*0.14, collarH*1.15, coneBaseR*0.08,
			-ang,
		)
	}

	// 3. Tapered cone shell split into body & dual high-visibility reflective collars.
	yConeBot := yBaseTop + collarH*0.65
	yConeTop := yOff + h
	coneSpan := yConeTop - yConeBot
	radiusAt := func(t float64) float64 {
		return coneBaseR*(1.0-t) + coneTopR*t
	}

	// Collar elevation ratios matching MUTCD-style dual reflective bands.
	tC1Bot, tC1Top := 0.44, 0.56
	tC2Bot, tC2Top := 0.64, 0.84
	collarOutset := 0.0022
	wallT := math.Max(0.0045, coneTopR*0.18)

	// Lower PVC section.
	b.sub(mtrfcSlotBody).addFrustumY(0, 0, yConeBot, yConeBot+coneSpan*tC1Bot, radiusAt(0), radiusAt(tC1Bot), 32, false, false)

	// Lower reflective collar band.
	y1a, y1b := yConeBot+coneSpan*tC1Bot, yConeBot+coneSpan*tC1Top
	r1a, r1b := radiusAt(tC1Bot)+collarOutset, radiusAt(tC1Top)+collarOutset
	b.sub(mtrfcSlotReflective).addFrustumY(0, 0, y1a, y1b, r1a, r1b, 32, false, false)
	// Crisp collar lip bevels.
	b.sub(mtrfcSlotReflective).addFrustumY(0, 0, y1a-0.0015, y1a, radiusAt(tC1Bot), r1a, 32, false, false)
	b.sub(mtrfcSlotReflective).addFrustumY(0, 0, y1b, y1b+0.0015, r1b, radiusAt(tC1Top), 32, false, false)

	// Middle PVC band between collars.
	b.sub(mtrfcSlotBody).addFrustumY(0, 0, y1b, yConeBot+coneSpan*tC2Bot, radiusAt(tC1Top), radiusAt(tC2Bot), 32, false, false)

	// Upper reflective collar band.
	y2a, y2b := yConeBot+coneSpan*tC2Bot, yConeBot+coneSpan*tC2Top
	r2a, r2b := radiusAt(tC2Bot)+collarOutset, radiusAt(tC2Top)+collarOutset
	b.sub(mtrfcSlotReflective).addFrustumY(0, 0, y2a, y2b, r2a, r2b, 32, false, false)
	b.sub(mtrfcSlotReflective).addFrustumY(0, 0, y2a-0.0015, y2a, radiusAt(tC2Bot), r2a, 32, false, false)
	b.sub(mtrfcSlotReflective).addFrustumY(0, 0, y2b, y2b+0.0015, r2b, radiusAt(tC2Top), 32, false, false)

	// Upper PVC crown with hollow opening and rolled top lip.
	b.sub(mtrfcSlotBody).addHollowFrustumY(0, 0, y2b, yConeTop, radiusAt(tC2Top), coneTopR, math.Max(0.008, radiusAt(tC2Top)-wallT), math.Max(0.008, coneTopR-wallT), 32)
	b.sub(mtrfcSlotBody).addTorusRingY(0, yConeTop-wallT*0.45, 0, coneTopR-wallT*0.45, wallT*0.58, 28, 10)

	// 4. Top grab handle or flashing amber LED topper on the topmost cone.
	if isTop {
		if opts.Lit {
			mtrfcAddLEDTopper(b, yConeTop, coneTopR, h, yaw)
		} else {
			mtrfcAddConeTopGrabHandle(b, yConeTop, coneTopR, yaw)
		}
	}
}

func mtrfcAddConeTopGrabHandle(b *mtrfcBuilder, yTop, topR, yaw float64) {
	// Molded dark grip collar + compact top grab loop for rapid crew deployment.
	collarH := math.Max(0.012, topR*0.42)
	b.sub(mtrfcSlotTrimDark).addFrustumY(0, 0, yTop-collarH*0.3, yTop+collarH*0.45, topR*0.92, topR*0.86, 20, false, true)
	span := topR * 1.45
	archH := math.Max(0.032, topR*1.15)
	tubeR := math.Max(0.0045, topR*0.17)
	b.sub(mtrfcSlotTrimDark).addArchHandleRotY(0, yTop+collarH*0.35, 0, span, archH, tubeR, 14, 10, yaw)
	// Pair of small galvanized rivets securing the handle collar.
	for _, sgn := range []float64{-1, 1} {
		rx := math.Cos(yaw) * sgn * topR * 0.90
		rz := math.Sin(yaw) * sgn * topR * 0.90
		b.sub(mtrfcSlotMetal).addCylinderY(rx, yTop+collarH*0.12, rz, tubeR*0.55, collarH*0.5, 10)
	}
}

func mtrfcAddLEDTopper(b *mtrfcBuilder, yTop, topR, h, yaw float64) {
	// Snap-in flashing amber LED cone topper with battery sleeve, steel clamp ring, and Fresnel dome.
	sleeveR := math.Max(topR*1.12, 0.032)
	sleeveH := math.Max(0.036, h*0.055)
	ySleeveBot := yTop - sleeveH*0.25
	ySleeveTop := ySleeveBot + sleeveH

	b.sub(mtrfcSlotTrimDark).addFrustumY(0, 0, ySleeveBot, ySleeveTop, sleeveR*0.96, sleeveR*1.04, 24, true, true)
	// Galvanized steel retaining clamp band + 4 hex fasteners.
	b.sub(mtrfcSlotMetal).addFrustumY(0, 0, ySleeveBot+sleeveH*0.18, ySleeveBot+sleeveH*0.42, sleeveR*1.02, sleeveR*1.03, 24, false, false)
	for i := 0; i < 4; i++ {
		ang := yaw + float64(i)*math.Pi*0.5
		b.sub(mtrfcSlotMetal).addCylinderY(math.Cos(ang)*sleeveR*1.04, ySleeveBot+sleeveH*0.30, math.Sin(ang)*sleeveR*1.04, 0.0032, 0.008, 8)
	}

	// Translucent-look amber lens barrel + ribbed Fresnel rings + dome top.
	lensR := sleeveR * 0.88
	lensCylH := math.Max(0.042, h*0.068)
	yLensBot := ySleeveTop
	yLensMid := yLensBot + lensCylH
	b.sub(mtrfcSlotAmberLens).addFrustumY(0, 0, yLensBot, yLensMid, lensR, lensR*0.94, 24, false, false)
	for r := 1; r <= 3; r++ {
		ry := yLensBot + lensCylH*float64(r)/4.0
		b.sub(mtrfcSlotAmberLens).addTorusRingY(0, ry, 0, lensR*0.97, 0.0030, 24, 8)
	}
	b.sub(mtrfcSlotAmberLens).addDomeY(0, yLensMid, 0, lensR*0.94, lensR*0.65, 24, 8)

	// Inner bright LED emitter core + top cap disk.
	b.sub(mtrfcSlotBeaconCore).addCylinderY(0, yLensBot+lensCylH*0.48, 0, lensR*0.42, lensCylH*0.72, 16)
	b.sub(mtrfcSlotTrimDark).addCylinderY(0, yLensMid+lensR*0.64, 0, lensR*0.36, 0.007, 16)
}

// =============================================================================
// Style 2: Cylindrical Flexible Roadwork Bollard Drum
// =============================================================================

func mtrfcBuildDrumStyle(b *mtrfcBuilder, opts mtrfcOptions) {
	h := opts.Height
	bw := opts.BaseWidth
	yaw := (b.rng.float64()*2.0 - 1.0) * 0.04

	cleatH := math.Max(0.010, h*0.015)
	baseSlabH := math.Max(0.042, h*0.075)
	yBaseTop := cleatH + baseSlabH

	// 1. Heavy tire-ring octagonal (or square) weighted rubber ballast base.
	mtrfcAddWeightedBase(b, opts.BaseShape, bw*1.12, 0, cleatH, baseSlabH, yaw, true)

	// 2. Stepped cylindrical channelizer drum body (5 tiers with reflective bands).
	yDrumBot := yBaseTop
	drumH := h - yBaseTop
	if drumH < 0.25 {
		drumH = 0.25
	}
	baseDrumR := math.Min(bw*0.44, drumH*0.28)
	// Subtle stepped tiers typical of stackable highway channelizer drums.
	tiers := []struct {
		t0, t1     float64
		r0, r1     float64
		reflective bool
	}{
		{0.00, 0.20, baseDrumR * 1.00, baseDrumR * 0.98, false},
		{0.20, 0.38, baseDrumR * 0.97, baseDrumR * 0.96, true},
		{0.38, 0.56, baseDrumR * 0.94, baseDrumR * 0.93, false},
		{0.56, 0.74, baseDrumR * 0.92, baseDrumR * 0.91, true},
		{0.74, 0.92, baseDrumR * 0.89, baseDrumR * 0.87, false},
		{0.92, 1.00, baseDrumR * 0.87, baseDrumR * 0.80, false},
	}

	for idx, tr := range tiers {
		y0 := yDrumBot + drumH*tr.t0
		y1 := yDrumBot + drumH*tr.t1
		slot := mtrfcSlotBody
		r0, r1 := tr.r0, tr.r1
		if tr.reflective {
			slot = mtrfcSlotReflective
			r0 += 0.0025
			r1 += 0.0025
		}
		capTop := idx == len(tiers)-1
		b.sub(slot).addFrustumY(0, 0, y0, y1, r0, r1, 32, false, capTop)

		// Molded horizontal anti-roll bumper rib between tiers.
		if idx > 0 && idx < len(tiers)-1 {
			b.sub(mtrfcSlotBody).addTorusRingY(0, y0, 0, tr.r0*1.01, math.Max(0.0045, baseDrumR*0.032), 32, 8)
		}
	}

	// Lower locking skirt ring where drum body seats into the rubber ballast tire.
	b.sub(mtrfcSlotTrimDark).addTorusRingY(0, yDrumBot+0.008, 0, baseDrumR*1.02, 0.010, 32, 10)

	// 3. Top molded carry handle & barricade light bracket.
	yCrown := yDrumBot + drumH
	crownR := baseDrumR * 0.80
	handleSpan := crownR * 1.10
	handleH := math.Max(0.055, drumH*0.09)
	b.sub(mtrfcSlotBody).addArchHandleRotY(0, yCrown-0.004, 0, handleSpan, handleH, math.Max(0.009, crownR*0.07), 16, 10, yaw)
	// Dark textured rubber grip sleeve at top center of handle.
	b.sub(mtrfcSlotTrimDark).addBoxRotY(0, yCrown+handleH-0.004, 0, handleSpan*0.36, 0.022, 0.024, yaw)

	// Galvanized steel mounting bracket & bolts on the drum crown.
	b.sub(mtrfcSlotMetal).addBoxRotY(0, yCrown+0.006, 0, crownR*0.55, 0.010, crownR*0.28, yaw)
	for _, sgn := range []float64{-1, 1} {
		bx := math.Cos(yaw) * sgn * crownR * 0.20
		bz := math.Sin(yaw) * sgn * crownR * 0.20
		b.sub(mtrfcSlotMetal).addCylinderY(bx, yCrown+0.013, bz, 0.0055, 0.012, 10)
	}

	// 4. Optional flashing amber barricade warning lamp mounted on top.
	if opts.Lit {
		mtrfcAddDrumBarricadeLamp(b, yCrown+handleH+0.006, crownR, h, yaw)
	}
}

func mtrfcAddDrumBarricadeLamp(b *mtrfcBuilder, yBase, crownR, h, yaw float64) {
	// Rectangular dark battery box + circular dual-face amber barricade lens.
	boxW := math.Max(0.085, crownR*0.72)
	boxH := math.Max(0.055, h*0.075)
	boxD := math.Max(0.055, crownR*0.44)
	b.sub(mtrfcSlotTrimDark).addBoxRotY(0, yBase+boxH*0.5, 0, boxW, boxH, boxD, yaw)
	// Steel mounting yoke straps.
	b.sub(mtrfcSlotMetal).addBoxRotY(0, yBase-0.004, 0, boxW*0.45, 0.014, boxD*0.55, yaw)

	// Circular amber lens housing perched atop the battery box.
	lensR := math.Max(0.048, boxW*0.52)
	lensDepth := math.Max(0.036, boxD*0.72)
	yLensC := yBase + boxH + lensR*0.88
	b.sub(mtrfcSlotTrimDark).addCylinderZRotY(0, yLensC, 0, lensR*1.12, lensDepth*0.78, 24, yaw)
	b.sub(mtrfcSlotAmberLens).addCylinderZRotY(0, yLensC, 0, lensR*0.95, lensDepth*1.02, 24, yaw)
	b.sub(mtrfcSlotBeaconCore).addCylinderZRotY(0, yLensC, 0, lensR*0.48, lensDepth*1.08, 16, yaw)
}

// =============================================================================
// Style 3: Weighted Airport Runway Safety Cone with Top Strobe
// =============================================================================

func mtrfcBuildRunwayStyle(b *mtrfcBuilder, opts mtrfcOptions) {
	h := opts.Height
	bw := opts.BaseWidth
	yaw := (b.rng.float64()*2.0 - 1.0) * 0.03

	cleatH := math.Max(0.012, h*0.018)
	baseSlabH := math.Max(0.048, h*0.085)
	yBaseTop := cleatH + baseSlabH

	// 1. Extra-wide jet-blast-resistant heavy ballast base + perimeter tie-down bolts.
	mtrfcAddWeightedBase(b, opts.BaseShape, bw*1.18, 0, cleatH, baseSlabH, yaw, true)

	// High-visibility perimeter warning collar ring on top of the ballast base.
	coneBaseR := math.Min(bw*0.44, h*0.28)
	coneTopR := math.Max(0.044, coneBaseR*0.36)
	b.sub(mtrfcSlotBody).addFrustumY(0, 0, yBaseTop-0.002, yBaseTop+0.022, coneBaseR*1.18, coneBaseR*1.04, 32, false, true)

	// 2. Broad-stance aviation safety cone body with dual high-vis reflective collars.
	strobeH := math.Max(0.11, h*0.17)
	yConeBot := yBaseTop + 0.016
	yConeTop := math.Max(yConeBot+0.20, h-strobeH)
	coneSpan := yConeTop - yConeBot
	radiusAt := func(t float64) float64 {
		return coneBaseR*(1.0-t) + coneTopR*t
	}

	tC1Bot, tC1Top := 0.28, 0.44
	tC2Bot, tC2Top := 0.56, 0.78
	outset := 0.0028

	b.sub(mtrfcSlotBody).addFrustumY(0, 0, yConeBot, yConeBot+coneSpan*tC1Bot, radiusAt(0), radiusAt(tC1Bot), 32, false, false)

	// Lower aviation reflective collar.
	y1a, y1b := yConeBot+coneSpan*tC1Bot, yConeBot+coneSpan*tC1Top
	b.sub(mtrfcSlotReflective).addFrustumY(0, 0, y1a, y1b, radiusAt(tC1Bot)+outset, radiusAt(tC1Top)+outset, 32, false, false)

	// Mid aviation body.
	b.sub(mtrfcSlotBody).addFrustumY(0, 0, y1b, yConeBot+coneSpan*tC2Bot, radiusAt(tC1Top), radiusAt(tC2Bot), 32, false, false)

	// Upper aviation reflective collar.
	y2a, y2b := yConeBot+coneSpan*tC2Bot, yConeBot+coneSpan*tC2Top
	b.sub(mtrfcSlotReflective).addFrustumY(0, 0, y2a, y2b, radiusAt(tC2Bot)+outset, radiusAt(tC2Top)+outset, 32, false, false)

	// Upper body up to beacon mount deck.
	b.sub(mtrfcSlotBody).addFrustumY(0, 0, y2b, yConeTop, radiusAt(tC2Top), coneTopR, 32, false, true)

	// Twin side grab handles for ground crew handling of heavy ballast cones.
	yHandle := yConeBot + coneSpan*0.86
	rHandle := radiusAt(0.86)
	for _, sgn := range []float64{-1, 1} {
		ang := yaw + (1-sgn)*math.Pi*0.5
		hx := math.Cos(ang) * (rHandle + 0.018)
		hz := math.Sin(ang) * (rHandle + 0.018)
		b.sub(mtrfcSlotTrimDark).addBoxRotY(hx, yHandle, hz, 0.022, 0.056, 0.014, -ang)
		b.sub(mtrfcSlotMetal).addCylinderY(math.Cos(ang)*rHandle*1.02, yHandle+0.020, math.Sin(ang)*rHandle*1.02, 0.004, 0.010, 8)
		b.sub(mtrfcSlotMetal).addCylinderY(math.Cos(ang)*rHandle*1.02, yHandle-0.020, math.Sin(ang)*rHandle*1.02, 0.004, 0.010, 8)
	}

	// 3. Integrated top airport runway strobe beacon with protective steel guard cage.
	mtrfcAddRunwayStrobe(b, yConeTop, coneTopR, strobeH, yaw)
}

func mtrfcAddRunwayStrobe(b *mtrfcBuilder, yDeck, topR, strobeH, yaw float64) {
	// Heavy polymer mounting turret + galvanized clamp ring.
	turretH := strobeH * 0.34
	turretR := topR * 1.06
	b.sub(mtrfcSlotTrimDark).addFrustumY(0, 0, yDeck-0.004, yDeck+turretH, turretR, turretR*0.95, 28, false, true)
	b.sub(mtrfcSlotMetal).addFrustumY(0, 0, yDeck+turretH*0.25, yDeck+turretH*0.58, turretR*1.01, turretR*1.00, 28, false, false)

	// 4 perimeter mounting bolts on the turret flange.
	for i := 0; i < 4; i++ {
		ang := yaw + float64(i)*math.Pi*0.5 + math.Pi*0.25
		b.sub(mtrfcSlotMetal).addCylinderY(math.Cos(ang)*turretR*0.96, yDeck+turretH+0.004, math.Sin(ang)*turretR*0.96, 0.0045, 0.010, 8)
	}

	// Ribbed amber polycarbonate strobe dome + inner LED emitter core.
	yLensBot := yDeck + turretH
	lensH := strobeH * 0.42
	lensR := turretR * 0.78
	b.sub(mtrfcSlotAmberLens).addFrustumY(0, 0, yLensBot, yLensBot+lensH, lensR, lensR*0.92, 28, false, false)
	for r := 1; r <= 3; r++ {
		ry := yLensBot + lensH*float64(r)/4.0
		b.sub(mtrfcSlotAmberLens).addTorusRingY(0, ry, 0, lensR*0.96, 0.0032, 28, 8)
	}
	b.sub(mtrfcSlotAmberLens).addDomeY(0, yLensBot+lensH, 0, lensR*0.92, strobeH*0.24, 28, 8)
	b.sub(mtrfcSlotBeaconCore).addCylinderY(0, yLensBot+lensH*0.52, 0, lensR*0.44, lensH*0.78, 16)

	// Protective galvanized steel strobe guard ring + 4 vertical guard struts.
	guardR := turretR * 0.94
	yGuardTop := yLensBot + lensH + strobeH*0.14
	b.sub(mtrfcSlotMetal).addTorusRingY(0, yGuardTop, 0, guardR, 0.0042, 28, 8)
	for i := 0; i < 4; i++ {
		ang := yaw + float64(i)*math.Pi*0.5
		gx := math.Cos(ang) * guardR
		gz := math.Sin(ang) * guardR
		strutH := yGuardTop - yLensBot
		b.sub(mtrfcSlotMetal).addCylinderY(gx, yLensBot+strutH*0.5, gz, 0.0038, strutH, 8)
	}
}

// =============================================================================
// Shared Weighted Rubber Base with Anti-Skid Cleats
// =============================================================================

func mtrfcAddWeightedBase(b *mtrfcBuilder, shape string, width, yOff, cleatH, slabH, yaw float64, heavyBallast bool) {
	halfW := width * 0.5
	ySlabBot := yOff + cleatH
	ySlabTop := ySlabBot + slabH

	if shape == "square" {
		// Rounded-corner square weighted rubber base with tapered outer wall.
		cornerR := width * 0.12
		b.sub(mtrfcSlotBaseRubber).addRoundedSquareFrustumY(0, 0, ySlabBot, ySlabBot+slabH*0.55, halfW, halfW*0.97, cornerR, 4, yaw)
		b.sub(mtrfcSlotBaseRubber).addRoundedSquareFrustumY(0, 0, ySlabBot+slabH*0.55, ySlabTop, halfW*0.97, halfW*0.86, cornerR*0.9, 4, yaw)

		// 8 bottom anti-skid rubber cleats around the perimeter (4 corners + 4 mid-edges).
		cleatSpan := width * 0.14
		cleatThick := width * 0.08
		positions := [][3]float64{
			{-halfW * 0.72, -halfW * 0.72, math.Pi * 0.25},
			{halfW * 0.72, -halfW * 0.72, -math.Pi * 0.25},
			{halfW * 0.72, halfW * 0.72, math.Pi * 0.25},
			{-halfW * 0.72, halfW * 0.72, -math.Pi * 0.25},
			{0, -halfW * 0.80, 0},
			{0, halfW * 0.80, 0},
			{-halfW * 0.80, 0, math.Pi * 0.5},
			{halfW * 0.80, 0, math.Pi * 0.5},
		}
		for _, pos := range positions {
			rx, rz := mtrfcRot2D(pos[0], pos[1], yaw)
			b.sub(mtrfcSlotBaseRubber).addBoxRotY(rx, yOff+cleatH*0.5, rz, cleatSpan, cleatH, cleatThick, yaw+pos[2])
		}

		// 4 molded corner reinforcement ridges on top deck.
		for i := 0; i < 4; i++ {
			ang := yaw + float64(i)*math.Pi*0.5 + math.Pi*0.25
			rr := halfW * 0.88
			b.sub(mtrfcSlotBaseRubber).addBoxRotY(math.Cos(ang)*rr, ySlabTop+0.003, math.Sin(ang)*rr, width*0.12, 0.007, width*0.045, -ang)
		}

		if heavyBallast {
			// Corner galvanized tie-down bolts for heavy square ballast option.
			for i := 0; i < 4; i++ {
				ang := yaw + float64(i)*math.Pi*0.5 + math.Pi*0.25
				rr := halfW * 0.94
				b.sub(mtrfcSlotMetal).addCylinderY(math.Cos(ang)*rr, ySlabTop+0.006, math.Sin(ang)*rr, 0.0065, 0.012, 10)
			}
		}
		return
	}

	// Octagonal weighted rubber base.
	outerR := halfW * 1.06
	b.sub(mtrfcSlotBaseRubber).addPolygonFrustumY(0, 0, ySlabBot, ySlabBot+slabH*0.52, outerR, outerR*0.97, 8, yaw+math.Pi/8.0, true, false)
	b.sub(mtrfcSlotBaseRubber).addPolygonFrustumY(0, 0, ySlabBot+slabH*0.52, ySlabTop, outerR*0.97, outerR*0.86, 8, yaw+math.Pi/8.0, false, true)

	// 8 radial anti-skid rubber cleats under the octagonal rim.
	for i := 0; i < 8; i++ {
		ang := yaw + float64(i)*math.Pi*0.25
		rr := outerR * 0.78
		b.sub(mtrfcSlotBaseRubber).addBoxRotY(
			math.Cos(ang)*rr,
			yOff+cleatH*0.5,
			math.Sin(ang)*rr,
			width*0.13, cleatH, width*0.065,
			-ang,
		)
	}

	// 8 top ballast traction ribs + optional galvanized tie-down bolts.
	for i := 0; i < 8; i++ {
		ang := yaw + float64(i)*math.Pi*0.25 + math.Pi/8.0
		rr := outerR * 0.80
		b.sub(mtrfcSlotBaseRubber).addBoxRotY(
			math.Cos(ang)*rr,
			ySlabTop+0.0035,
			math.Sin(ang)*rr,
			width*0.10, 0.007, width*0.036,
			-ang,
		)
		if heavyBallast && i%2 == 0 {
			b.sub(mtrfcSlotMetal).addCylinderY(math.Cos(ang)*outerR*0.86, ySlabTop+0.007, math.Sin(ang)*outerR*0.86, 0.0065, 0.012, 10)
		}
	}
}

// =============================================================================
// Procedural Mesh Primitives
// =============================================================================

func (s *mtrfcSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtrfcNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mtrfcSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mtrfcSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mtrfcSubmesh) addBoxRotY(cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)

	xformP := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cosY + lz*sinY, cy + ly, cz - lx*sinY + lz*cosY
	}
	xformN := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*cosY + nz*sinY, ny, -nx*sinY + nz*cosY
	}

	addFace := func(p0, p1, p2, p3 [3]float64, n [3]float64) {
		nx, ny, nz := xformN(n[0], n[1], n[2])
		a0x, a0y, a0z := xformP(p0[0], p0[1], p0[2])
		a1x, a1y, a1z := xformP(p1[0], p1[1], p1[2])
		a2x, a2y, a2z := xformP(p2[0], p2[1], p2[2])
		a3x, a3y, a3z := xformP(p3[0], p3[1], p3[2])
		i0 := s.addVertex(a0x, a0y, a0z, nx, ny, nz, 0, 0)
		i1 := s.addVertex(a1x, a1y, a1z, nx, ny, nz, 1, 0)
		i2 := s.addVertex(a2x, a2y, a2z, nx, ny, nz, 1, 1)
		i3 := s.addVertex(a3x, a3y, a3z, nx, ny, nz, 0, 1)
		s.addQuad(i0, i1, i2, i3)
	}

	// +Z
	addFace([3]float64{-hx, -hy, hz}, [3]float64{hx, -hy, hz}, [3]float64{hx, hy, hz}, [3]float64{-hx, hy, hz}, [3]float64{0, 0, 1})
	// -Z
	addFace([3]float64{hx, -hy, -hz}, [3]float64{-hx, -hy, -hz}, [3]float64{-hx, hy, -hz}, [3]float64{hx, hy, -hz}, [3]float64{0, 0, -1})
	// +X
	addFace([3]float64{hx, -hy, hz}, [3]float64{hx, -hy, -hz}, [3]float64{hx, hy, -hz}, [3]float64{hx, hy, hz}, [3]float64{1, 0, 0})
	// -X
	addFace([3]float64{-hx, -hy, -hz}, [3]float64{-hx, -hy, hz}, [3]float64{-hx, hy, hz}, [3]float64{-hx, hy, -hz}, [3]float64{-1, 0, 0})
	// +Y
	addFace([3]float64{-hx, hy, hz}, [3]float64{hx, hy, hz}, [3]float64{hx, hy, -hz}, [3]float64{-hx, hy, -hz}, [3]float64{0, 1, 0})
	// -Y
	addFace([3]float64{-hx, -hy, -hz}, [3]float64{hx, -hy, -hz}, [3]float64{hx, -hy, hz}, [3]float64{-hx, -hy, hz}, [3]float64{0, -1, 0})
}

func (s *mtrfcSubmesh) addFrustumY(cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if y1 <= y0 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	nr := dy / slopeLen
	ny := dr / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, nz := ca*nr, sa*nr
		ring0[i] = s.addVertex(cx+ca*r0, y0, cz+sa*r0, nx, ny, nz, u, 0)
		ring1[i] = s.addVertex(cx+ca*r1, y1, cz+sa*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring1[i+1], ring0[i+1])
		s.addTri(ring0[i], ring1[i], ring1[i+1])
	}

	if capTop && r1 > 0 {
		c1 := s.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		cap1 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			cap1[i] = s.addVertex(cx+ca*r1, y1, cz+sa*r1, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(c1, cap1[i+1], cap1[i])
		}
	}

	if capBottom && r0 > 0 {
		c0 := s.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		cap0 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			cap0[i] = s.addVertex(cx+ca*r0, y0, cz+sa*r0, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTri(c0, cap0[i], cap0[i+1])
		}
	}
}

func (s *mtrfcSubmesh) addHollowFrustumY(cx, cz, y0, y1, rOut0, rOut1, rIn0, rIn1 float64, segs int) {
	if y1 <= y0 || segs < 3 || rOut0 <= 0 || rOut1 <= 0 {
		return
	}
	// Outer wall.
	s.addFrustumY(cx, cz, y0, y1, rOut0, rOut1, segs, false, false)

	// Inner wall (inward-facing normals & reversed winding).
	dy := y1 - y0
	dr := rIn0 - rIn1
	slopeLen := math.Hypot(dy, dr)
	nr := -dy / slopeLen
	ny := -dr / slopeLen

	in0 := make([]uint32, segs+1)
	in1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		in0[i] = s.addVertex(cx+ca*rIn0, y0, cz+sa*rIn0, ca*nr, ny, sa*nr, u, 0)
		in1[i] = s.addVertex(cx+ca*rIn1, y1, cz+sa*rIn1, ca*nr, ny, sa*nr, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(in0[i], in0[i+1], in1[i+1])
		s.addTri(in0[i], in1[i+1], in1[i])
	}

	// Top annular rim.
	topOut := make([]uint32, segs+1)
	topIn := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		topOut[i] = s.addVertex(cx+ca*rOut1, y1, cz+sa*rOut1, 0, 1, 0, u, 1)
		topIn[i] = s.addVertex(cx+ca*rIn1, y1, cz+sa*rIn1, 0, 1, 0, u, 0)
	}
	for i := 0; i < segs; i++ {
		s.addTri(topOut[i], topIn[i+1], topOut[i+1])
		s.addTri(topOut[i], topIn[i], topIn[i+1])
	}
}

func (s *mtrfcSubmesh) addPolygonFrustumY(cx, cz, y0, y1, r0, r1 float64, sides int, rotOffset float64, capBottom, capTop bool) {
	if y1 <= y0 || sides < 3 || r0 <= 0 || r1 <= 0 {
		return
	}
	// Flat-shaded polygon side faces for crisp octagonal edges.
	for i := 0; i < sides; i++ {
		a0 := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
		a1 := rotOffset + float64(i+1)/float64(sides)*2.0*math.Pi
		x00, z00 := cx+math.Cos(a0)*r0, cz+math.Sin(a0)*r0
		x10, z10 := cx+math.Cos(a1)*r0, cz+math.Sin(a1)*r0
		x01, z01 := cx+math.Cos(a0)*r1, cz+math.Sin(a0)*r1
		x11, z11 := cx+math.Cos(a1)*r1, cz+math.Sin(a1)*r1

		nx, ny, nz := mtrfcCross3(x01-x00, y1-y0, z01-z00, x10-x00, 0, z10-z00)
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		v0 := s.addVertex(x00, y0, z00, nx, ny, nz, u0, 0)
		v1 := s.addVertex(x10, y0, z10, nx, ny, nz, u1, 0)
		v2 := s.addVertex(x11, y1, z11, nx, ny, nz, u1, 1)
		v3 := s.addVertex(x01, y1, z01, nx, ny, nz, u0, 1)
		s.addQuad(v0, v3, v2, v1)
	}

	if capTop {
		c1 := s.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			a := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = s.addVertex(cx+ca*r1, y1, cz+sa*r1, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			s.addTri(c1, ring[i+1], ring[i])
		}
	}

	if capBottom {
		c0 := s.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			a := rotOffset + float64(i)/float64(sides)*2.0*math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = s.addVertex(cx+ca*r0, y0, cz+sa*r0, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			s.addTri(c0, ring[i], ring[i+1])
		}
	}
}

func (s *mtrfcSubmesh) addRoundedSquareFrustumY(cx, cz, y0, y1, halfW0, halfW1, cornerR float64, cornerSegs int, yaw float64) {
	if y1 <= y0 || halfW0 <= 0 || halfW1 <= 0 || cornerSegs < 1 {
		return
	}
	sampleRing := func(hw, cr float64) [][2]float64 {
		if cr > hw*0.45 {
			cr = hw * 0.45
		}
		inner := hw - cr
		corners := [4][3]float64{
			{inner, inner, 0},
			{-inner, inner, math.Pi * 0.5},
			{-inner, -inner, math.Pi},
			{inner, -inner, math.Pi * 1.5},
		}
		pts := make([][2]float64, 0, 4*(cornerSegs+1))
		for _, c := range corners {
			for j := 0; j <= cornerSegs; j++ {
				ang := c[2] + float64(j)/float64(cornerSegs)*math.Pi*0.5
				lx := c[0] + math.Cos(ang)*cr
				lz := c[1] + math.Sin(ang)*cr
				rx, rz := mtrfcRot2D(lx, lz, yaw)
				pts = append(pts, [2]float64{cx + rx, cz + rz})
			}
		}
		return pts
	}

	p0 := sampleRing(halfW0, cornerR)
	p1 := sampleRing(halfW1, cornerR*(halfW1/halfW0))
	n := len(p0)

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		x00, z00 := p0[i][0], p0[i][1]
		x10, z10 := p0[j][0], p0[j][1]
		x01, z01 := p1[i][0], p1[i][1]
		x11, z11 := p1[j][0], p1[j][1]

		if math.Hypot(x10-x00, z10-z00) < 1e-7 {
			continue
		}
		nx, ny, nz := mtrfcCross3(x01-x00, y1-y0, z01-z00, x10-x00, 0, z10-z00)
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)
		v0 := s.addVertex(x00, y0, z00, nx, ny, nz, u0, 0)
		v1 := s.addVertex(x10, y0, z10, nx, ny, nz, u1, 0)
		v2 := s.addVertex(x11, y1, z11, nx, ny, nz, u1, 1)
		v3 := s.addVertex(x01, y1, z01, nx, ny, nz, u0, 1)
		s.addQuad(v0, v3, v2, v1)
	}

	// Top cap.
	cTop := s.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	topIdx := make([]uint32, n)
	for i := 0; i < n; i++ {
		topIdx[i] = s.addVertex(p1[i][0], y1, p1[i][1], 0, 1, 0, 0.5+(p1[i][0]-cx)/(2*halfW1), 0.5+(p1[i][1]-cz)/(2*halfW1))
	}
	for i := 0; i < n; i++ {
		s.addTri(cTop, topIdx[(i+1)%n], topIdx[i])
	}

	// Bottom cap.
	cBot := s.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	botIdx := make([]uint32, n)
	for i := 0; i < n; i++ {
		botIdx[i] = s.addVertex(p0[i][0], y0, p0[i][1], 0, -1, 0, 0.5+(p0[i][0]-cx)/(2*halfW0), 0.5+(p0[i][1]-cz)/(2*halfW0))
	}
	for i := 0; i < n; i++ {
		s.addTri(cBot, botIdx[i], botIdx[(i+1)%n])
	}
}

func (s *mtrfcSubmesh) addCylinderY(cx, cy, cz, radius, height float64, segs int) {
	if radius <= 0 || height <= 0 || segs < 3 {
		return
	}
	hy := height * 0.5
	s.addFrustumY(cx, cz, cy-hy, cy+hy, radius, radius, segs, true, true)
}

func (s *mtrfcSubmesh) addCylinderZRotY(cx, cy, cz, radius, length float64, segs int, yaw float64) {
	if radius <= 0 || length <= 0 || segs < 3 {
		return
	}
	hz := length * 0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	xformP := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cosY + lz*sinY, cy + ly, cz - lx*sinY + lz*cosY
	}
	xformN := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*cosY + nz*sinY, ny, -nx*sinY + nz*cosY
	}

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := xformN(ca, sa, 0)
		p0x, p0y, p0z := xformP(ca*radius, sa*radius, -hz)
		p1x, p1y, p1z := xformP(ca*radius, sa*radius, hz)
		ring0[i] = s.addVertex(p0x, p0y, p0z, nx, ny, nz, u, 0)
		ring1[i] = s.addVertex(p1x, p1y, p1z, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// +Z cap.
	nx1, ny1, nz1 := xformN(0, 0, 1)
	c1x, c1y, c1z := xformP(0, 0, hz)
	c1 := s.addVertex(c1x, c1y, c1z, nx1, ny1, nz1, 0.5, 0.5)
	cap1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		px, py, pz := xformP(ca*radius, sa*radius, hz)
		cap1[i] = s.addVertex(px, py, pz, nx1, ny1, nz1, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c1, cap1[i], cap1[i+1])
	}

	// -Z cap.
	nx0, ny0, nz0 := xformN(0, 0, -1)
	c0x, c0y, c0z := xformP(0, 0, -hz)
	c0 := s.addVertex(c0x, c0y, c0z, nx0, ny0, nz0, 0.5, 0.5)
	cap0 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		px, py, pz := xformP(ca*radius, sa*radius, -hz)
		cap0[i] = s.addVertex(px, py, pz, nx0, ny0, nz0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c0, cap0[i+1], cap0[i])
	}
}

func (s *mtrfcSubmesh) addTorusRingY(cx, cy, cz, majorR, minorR float64, segs, tubeSegs int) {
	if majorR <= 0 || minorR <= 0 || segs < 3 || tubeSegs < 3 {
		return
	}
	grid := make([][]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + ct*r
			py := cy + minorR*sp
			pz := cz + st*r
			nx, ny, nz := ct*cp, sp, st*cp
			grid[i][j] = s.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			s.addTri(grid[i][j], grid[i][j+1], grid[i+1][j+1])
			s.addTri(grid[i][j], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

func (s *mtrfcSubmesh) addDomeY(cx, yBase, cz, radius, height float64, segs, rings int) {
	if radius <= 0 || height <= 0 || segs < 3 || rings < 2 {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi * 0.5
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := radius * cp
		py := yBase + height*sp
		grid[r] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := ct * cp / radius
			ny := sp / height
			nz := st * cp / radius
			grid[r][i] = s.addVertex(cx+ct*rad, py, cz+st*rad, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for i := 0; i < segs; i++ {
			s.addTri(grid[r][i], grid[r+1][i+1], grid[r][i+1])
			s.addTri(grid[r][i], grid[r+1][i], grid[r+1][i+1])
		}
	}
}

func (s *mtrfcSubmesh) addArchHandleRotY(cx, yBase, cz, span, height, tubeR float64, archSegs, tubeSegs int, yaw float64) {
	if span <= 0 || height <= 0 || tubeR <= 0 || archSegs < 4 || tubeSegs < 4 {
		return
	}
	rx := span * 0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	xformP := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cosY + lz*sinY, yBase + ly, cz - lx*sinY + lz*cosY
	}
	xformN := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*cosY + nz*sinY, ny, -nx*sinY + nz*cosY
	}

	grid := make([][]uint32, archSegs+1)
	for i := 0; i <= archSegs; i++ {
		u := float64(i) / float64(archSegs)
		theta := math.Pi * (1.0 - u)
		px := math.Cos(theta) * rx
		py := math.Sin(theta) * height
		// Tangent in XY plane.
		tx := math.Sin(theta) * rx
		ty := -math.Cos(theta) * height
		tLen := math.Hypot(tx, ty)
		if tLen < 1e-9 {
			tLen = 1
		}
		tx, ty = tx/tLen, ty/tLen
		// Radial normal in XY plane.
		nx0, ny0 := -ty, tx

		grid[i] = make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			lnx := nx0 * cp
			lny := ny0 * cp
			lnz := sp
			wx, wy, wz := xformP(px+lnx*tubeR, py+lny*tubeR, lnz*tubeR)
			wnx, wny, wnz := xformN(lnx, lny, lnz)
			grid[i][j] = s.addVertex(wx, wy, wz, wnx, wny, wnz, u, v)
		}
	}
	for i := 0; i < archSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			s.addTri(grid[i][j], grid[i][j+1], grid[i+1][j+1])
			s.addTri(grid[i][j], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

// =============================================================================
// Math, Color, PRNG & Atomic IO Utilities
// =============================================================================

func mtrfcRot2D(x, z, yaw float64) (float64, float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	return x*c + z*s, -x*s + z*c
}

func mtrfcCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mtrfcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtrfcSRGBToLinear(c float64) float64 {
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

func mtrfcHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mtrfcSRGBToLinear(float64(r) / 255.0),
		mtrfcSRGBToLinear(float64(g) / 255.0),
		mtrfcSRGBToLinear(float64(b) / 255.0),
	}
}

func mtrfcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtrfcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtrfcCleanZero(v[0]), mtrfcCleanZero(v[1]), mtrfcCleanZero(v[2])}
}

type mtrfcRNG struct {
	state uint64
}

func mtrfcNewRNG(seed int64) *mtrfcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrfcRNG{state: s}
}

func (r *mtrfcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrfcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mtrfcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtrafficcone-*.tmp")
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
