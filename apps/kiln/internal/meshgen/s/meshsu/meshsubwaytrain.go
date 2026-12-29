package meshsu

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
	msbwtDefaultStyle  = "metro"
	msbwtDefaultWidth  = 2.95
	msbwtDefaultDepth  = 18.0
	msbwtDefaultHeight = 3.65
	msbwtDefaultSeed   = int64(1)

	msbwtMinWidth  = 2.0
	msbwtMaxWidth  = 4.5
	msbwtMinDepth  = 8.0
	msbwtMaxDepth  = 28.0
	msbwtMinHeight = 2.8
	msbwtMaxHeight = 5.2
)

var MeshsubwaytrainCommand = &clikit.Command{
	Name:    "meshsubwaytrain",
	Summary: "Generate procedural stainless-steel urban subway metro car, commuter railcar, and retro elevated train car GLBs",
	Define:  msbwtDefine,
}

type msbwtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   bool
	Lit    bool
	Seed   int64
}

type msbwtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      bool       `json:"open"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msbwtResult struct {
	clikit.Result
	msbwtReport
}

func msbwtDefaultOptions() msbwtOptions {
	return msbwtOptions{
		Style:  msbwtDefaultStyle,
		Width:  msbwtDefaultWidth,
		Depth:  msbwtDefaultDepth,
		Height: msbwtDefaultHeight,
		Open:   false,
		Lit:    false,
		Seed:   msbwtDefaultSeed,
	}
}

func msbwtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := msbwtDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		open    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "subway car `style`: metro, commuter, or retro")
	fs.Float64Var(&width, "width", defaults.Width, "carbody `width` in meters (2.0..4.5)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "carbody `length` along Z in meters (8.0..28.0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall car `height` from rail tread to roof top in meters (2.8..5.2)")
	clikit.OpenSwitchVar(fs, &open, "open", defaults.Open, "open `fraction`, 0 or 1: slide passenger doors open to reveal interior seats and grab poles")
	fs.BoolVar(&lit, "lit", defaults.Lit, "enable glowing headlights, red tail markers, amber LED headsign, and warm cabin strip")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for underbody and rooftop detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh subwaytrain takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh subwaytrain needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !msbwtValidStyle(styleNorm) {
			return clikit.Usagef("-style must be metro, commuter, or retro, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < msbwtMinWidth || width > msbwtMaxWidth {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", msbwtMinWidth, msbwtMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < msbwtMinDepth || depth > msbwtMaxDepth {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", msbwtMinDepth, msbwtMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < msbwtMinHeight || height > msbwtMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", msbwtMinHeight, msbwtMaxHeight, height)
		}

		opts := msbwtOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := msbwtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msbwtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsubwaytrain"},
			msbwtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, open=%v, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func msbwtValidStyle(s string) bool {
	switch s {
	case "metro", "commuter", "retro":
		return true
	default:
		return false
	}
}

// =============================================================================
// Materials & Builder State
// =============================================================================

type msbwtSlot int

const (
	msbwtSlotBody msbwtSlot = iota
	msbwtSlotLivery
	msbwtSlotTrim
	msbwtSlotBogie
	msbwtSlotSteel
	msbwtSlotGlass
	msbwtSlotRoofPod
	msbwtSlotInterior
	msbwtSlotHeadlight
	msbwtSlotTaillight
	msbwtSlotLED
	msbwtSlotCabinGlow
	msbwtSlotCount
)

type msbwtMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  [3]float32
}

func msbwtPaletteForStyle(style string, lit bool) [msbwtSlotCount]msbwtMatSpec {
	var pal [msbwtSlotCount]msbwtMatSpec

	switch style {
	case "commuter":
		pal = [msbwtSlotCount]msbwtMatSpec{
			msbwtSlotBody:      {name: "subway_commuter_stainless", color: msbwtHexLinear(0xd6, 0xdc, 0xe2), roughness: 0.25, metallic: 0.84},
			msbwtSlotLivery:    {name: "subway_commuter_livery", color: msbwtHexLinear(0x22, 0x9c, 0x48), roughness: 0.34, metallic: 0.14},
			msbwtSlotTrim:      {name: "subway_commuter_trim", color: msbwtHexLinear(0x1b, 0x20, 0x28), roughness: 0.48, metallic: 0.22},
			msbwtSlotBogie:     {name: "subway_bogie_gunmetal", color: msbwtHexLinear(0x2a, 0x2f, 0x36), roughness: 0.44, metallic: 0.78},
			msbwtSlotSteel:     {name: "subway_machined_steel", color: msbwtHexLinear(0xb4, 0xbc, 0xc4), roughness: 0.22, metallic: 0.90},
			msbwtSlotGlass:     {name: "subway_tinted_glass", color: msbwtHexLinear(0x16, 0x26, 0x34), roughness: 0.08, metallic: 0.14},
			msbwtSlotRoofPod:   {name: "subway_roof_hvac", color: msbwtHexLinear(0xce, 0xd4, 0xdc), roughness: 0.42, metallic: 0.30},
			msbwtSlotInterior:  {name: "subway_commuter_seats", color: msbwtHexLinear(0x2b, 0x5c, 0x4a), roughness: 0.78, metallic: 0.04},
			msbwtSlotHeadlight: {name: "subway_headlight_lens", color: msbwtHexLinear(0xe8, 0xec, 0xf2), roughness: 0.12, metallic: 0.10},
			msbwtSlotTaillight: {name: "subway_taillight_lens", color: msbwtHexLinear(0x7c, 0x12, 0x16), roughness: 0.16, metallic: 0.08},
			msbwtSlotLED:       {name: "subway_led_headsign", color: msbwtHexLinear(0x3a, 0x28, 0x12), roughness: 0.26, metallic: 0.06},
			msbwtSlotCabinGlow: {name: "subway_cabin_strip", color: msbwtHexLinear(0xe0, 0xe2, 0xdc), roughness: 0.36, metallic: 0.02},
		}
	case "retro":
		pal = [msbwtSlotCount]msbwtMatSpec{
			msbwtSlotBody:      {name: "subway_retro_fluted_steel", color: msbwtHexLinear(0xbe, 0xc4, 0xca), roughness: 0.34, metallic: 0.82},
			msbwtSlotLivery:    {name: "subway_retro_stripe", color: msbwtHexLinear(0x1c, 0x4b, 0x94), roughness: 0.44, metallic: 0.10},
			msbwtSlotTrim:      {name: "subway_retro_rubber_trim", color: msbwtHexLinear(0x1f, 0x20, 0x22), roughness: 0.62, metallic: 0.12},
			msbwtSlotBogie:     {name: "subway_bogie_gunmetal", color: msbwtHexLinear(0x26, 0x29, 0x2e), roughness: 0.50, metallic: 0.76},
			msbwtSlotSteel:     {name: "subway_machined_steel", color: msbwtHexLinear(0xaa, 0xb2, 0xba), roughness: 0.26, metallic: 0.88},
			msbwtSlotGlass:     {name: "subway_tinted_glass", color: msbwtHexLinear(0x1c, 0x28, 0x2e), roughness: 0.10, metallic: 0.12},
			msbwtSlotRoofPod:   {name: "subway_retro_roof_vent", color: msbwtHexLinear(0x88, 0x8e, 0x96), roughness: 0.52, metallic: 0.52},
			msbwtSlotInterior:  {name: "subway_retro_orange_bench", color: msbwtHexLinear(0xd4, 0x6a, 0x1e), roughness: 0.54, metallic: 0.04},
			msbwtSlotHeadlight: {name: "subway_headlight_lens", color: msbwtHexLinear(0xe4, 0xe0, 0xd2), roughness: 0.14, metallic: 0.12},
			msbwtSlotTaillight: {name: "subway_taillight_lens", color: msbwtHexLinear(0x82, 0x14, 0x14), roughness: 0.18, metallic: 0.08},
			msbwtSlotLED:       {name: "subway_retro_rollsign", color: msbwtHexLinear(0x46, 0x2b, 0x12), roughness: 0.30, metallic: 0.04},
			msbwtSlotCabinGlow: {name: "subway_cabin_strip", color: msbwtHexLinear(0xe2, 0xdc, 0xca), roughness: 0.38, metallic: 0.02},
		}
	default: // metro
		pal = [msbwtSlotCount]msbwtMatSpec{
			msbwtSlotBody:      {name: "subway_metro_stainless", color: msbwtHexLinear(0xce, 0xd5, 0xdc), roughness: 0.28, metallic: 0.86},
			msbwtSlotLivery:    {name: "subway_metro_livery", color: msbwtHexLinear(0x16, 0x5c, 0xba), roughness: 0.32, metallic: 0.16},
			msbwtSlotTrim:      {name: "subway_metro_black_mask", color: msbwtHexLinear(0x16, 0x19, 0x1f), roughness: 0.42, metallic: 0.24},
			msbwtSlotBogie:     {name: "subway_bogie_gunmetal", color: msbwtHexLinear(0x28, 0x2d, 0x35), roughness: 0.46, metallic: 0.78},
			msbwtSlotSteel:     {name: "subway_machined_steel", color: msbwtHexLinear(0xb8, 0xc0, 0xc8), roughness: 0.22, metallic: 0.90},
			msbwtSlotGlass:     {name: "subway_tinted_glass", color: msbwtHexLinear(0x14, 0x22, 0x30), roughness: 0.08, metallic: 0.15},
			msbwtSlotRoofPod:   {name: "subway_roof_hvac", color: msbwtHexLinear(0xd2, 0xd8, 0xdf), roughness: 0.40, metallic: 0.32},
			msbwtSlotInterior:  {name: "subway_metro_seats", color: msbwtHexLinear(0x2e, 0x4a, 0x72), roughness: 0.76, metallic: 0.04},
			msbwtSlotHeadlight: {name: "subway_headlight_lens", color: msbwtHexLinear(0xea, 0xee, 0xf4), roughness: 0.12, metallic: 0.10},
			msbwtSlotTaillight: {name: "subway_taillight_lens", color: msbwtHexLinear(0x7e, 0x12, 0x16), roughness: 0.16, metallic: 0.08},
			msbwtSlotLED:       {name: "subway_led_headsign", color: msbwtHexLinear(0x3c, 0x26, 0x10), roughness: 0.24, metallic: 0.06},
			msbwtSlotCabinGlow: {name: "subway_cabin_strip", color: msbwtHexLinear(0xe2, 0xe4, 0xde), roughness: 0.36, metallic: 0.02},
		}
	}

	if lit {
		pal[msbwtSlotHeadlight].color = msbwtHexLinear(0xff, 0xf8, 0xe6)
		pal[msbwtSlotHeadlight].emissive = [3]float32{2.80, 2.60, 2.15}
		pal[msbwtSlotTaillight].color = msbwtHexLinear(0xe8, 0x1c, 0x18)
		pal[msbwtSlotTaillight].emissive = [3]float32{2.65, 0.22, 0.16}
		pal[msbwtSlotLED].color = msbwtHexLinear(0xff, 0xa8, 0x1e)
		pal[msbwtSlotLED].emissive = [3]float32{2.40, 1.35, 0.18}
		pal[msbwtSlotCabinGlow].color = msbwtHexLinear(0xff, 0xf2, 0xd4)
		pal[msbwtSlotCabinGlow].emissive = [3]float32{1.85, 1.62, 1.18}
	}

	return pal
}

type msbwtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msbwtBuilder struct {
	subs [msbwtSlotCount]msbwtSubmesh
	rng  *msbwtRNG
}

func msbwtNewBuilder(seed int64) *msbwtBuilder {
	return &msbwtBuilder{
		rng: msbwtNewRNG(seed),
	}
}

func (b *msbwtBuilder) sub(slot msbwtSlot) *msbwtSubmesh {
	return &b.subs[slot]
}

// =============================================================================
// Top-Level Build & Export
// =============================================================================

func msbwtBuild(opts msbwtOptions) (*scenemodel.Built, msbwtReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if !msbwtValidStyle(style) {
		return nil, msbwtReport{}, fmt.Errorf("gen mesh subwaytrain: unsupported style %q", opts.Style)
	}
	if opts.Width <= 0 || opts.Depth <= 0 || opts.Height <= 0 {
		return nil, msbwtReport{}, fmt.Errorf("gen mesh subwaytrain: dimensions must be > 0")
	}

	b := msbwtNewBuilder(opts.Seed)
	msbwtBuildTrain(b, style, opts)

	// Ground the entire assembly cleanly so minY == 0.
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

	palette := msbwtPaletteForStyle(style, opts.Lit)
	var parts []scenemodel.Part
	var matNames []string
	for i := msbwtSlot(0); i < msbwtSlotCount; i++ {
		sub := &b.subs[i]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		spec := palette[i]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:      spec.name,
			BaseColor: math3d.Vec4{X: float32(spec.color[0]), Y: float32(spec.color[1]), Z: float32(spec.color[2]), W: 1},
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
			Emissive:  math3d.Vec3{X: spec.emissive[0], Y: spec.emissive[1], Z: spec.emissive[2]},
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("subwaytrain")
	if err := root.AddChild(node); err != nil {
		return nil, msbwtReport{}, fmt.Errorf("gen mesh subwaytrain: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"subwaytrain": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "subwaytrain",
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

	rep := msbwtReport{
		Style:     style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: msbwtCleanVec3(bMin),
		BoundsMax: msbwtCleanVec3(bMax),
	}
	return built, rep, nil
}

func msbwtWriteGLB(outPath string, opts msbwtOptions) (msbwtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return msbwtReport{}, errors.New("gen mesh subwaytrain: output path is required")
	}
	built, rep, err := msbwtBuild(opts)
	if err != nil {
		return msbwtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return msbwtReport{}, fmt.Errorf("gen mesh subwaytrain: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return msbwtReport{}, fmt.Errorf("gen mesh subwaytrain: mkdir: %w", err)
	}
	if err := msbwtWriteFileAtomic(outPath, glbBytes); err != nil {
		return msbwtReport{}, fmt.Errorf("gen mesh subwaytrain: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Core Subway Train Architecture
// =============================================================================

type msbwtLayout struct {
	W          float64
	D          float64
	H          float64
	wheelR     float64
	trackGauge float64
	floorY     float64
	sillY      float64
	winBotY    float64
	winTopY    float64
	eavesY     float64
	roofCrownY float64
	roofEquipH float64
	wallT      float64
	cabLen     float64
	rearZ      float64
	frontBodyZ float64
	frontNoseZ float64
	doorCount  int
	doorW      float64
	doorH      float64
	doorZs     []float64
}

func msbwtComputeLayout(style string, opts msbwtOptions) msbwtLayout {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	wheelR := msbwtClamp(H*0.112, 0.34, 0.48)
	trackGauge := msbwtClamp(W*0.50, 1.05, 1.65)
	floorY := wheelR*2.0 + msbwtClamp(H*0.065, 0.18, 0.30)

	roofEquipH := msbwtClamp(H*0.085, 0.24, 0.42)
	if style == "commuter" {
		// Reserve extra headroom for the folded roof diamond pantograph.
		roofEquipH = msbwtClamp(H*0.13, 0.36, 0.56)
	}
	roofCrownY := H - roofEquipH
	eavesY := roofCrownY - msbwtClamp(H*0.06, 0.16, 0.28)

	cabinH := eavesY - floorY
	sillY := floorY + 0.08
	winBotY := floorY + cabinH*0.36
	winTopY := floorY + cabinH*0.84
	doorH := cabinH * 0.88
	wallT := msbwtClamp(W*0.045, 0.10, 0.18)

	cabLen := msbwtClamp(D*0.085, 1.15, 2.0)
	if style == "commuter" {
		cabLen = msbwtClamp(D*0.10, 1.35, 2.3)
	} else if style == "retro" {
		cabLen = msbwtClamp(D*0.06, 0.90, 1.5)
	}

	rearZ := -D * 0.5
	frontNoseZ := D * 0.5
	frontBodyZ := frontNoseZ - cabLen*0.38
	if style == "retro" {
		frontBodyZ = frontNoseZ - 0.10
	}

	doorCount := 3
	if style == "commuter" {
		doorCount = 4
	}
	if D < 11.5 && doorCount > 2 {
		doorCount = 2
	}

	// Distribute passenger door centers along the passenger saloon zone.
	saloonStart := rearZ + msbwtClamp(D*0.08, 0.9, 1.8)
	saloonEnd := frontBodyZ - cabLen*0.75
	saloonSpan := saloonEnd - saloonStart
	step := saloonSpan / float64(doorCount)
	doorW := msbwtClamp(step*0.36, 1.05, 1.48)
	if style == "retro" {
		doorW = msbwtClamp(step*0.32, 0.96, 1.32)
	}

	doorZs := make([]float64, doorCount)
	for i := 0; i < doorCount; i++ {
		doorZs[i] = saloonStart + step*(float64(i)+0.5)
	}

	return msbwtLayout{
		W:          W,
		D:          D,
		H:          H,
		wheelR:     wheelR,
		trackGauge: trackGauge,
		floorY:     floorY,
		sillY:      sillY,
		winBotY:    winBotY,
		winTopY:    winTopY,
		eavesY:     eavesY,
		roofCrownY: roofCrownY,
		roofEquipH: roofEquipH,
		wallT:      wallT,
		cabLen:     cabLen,
		rearZ:      rearZ,
		frontBodyZ: frontBodyZ,
		frontNoseZ: frontNoseZ,
		doorCount:  doorCount,
		doorW:      doorW,
		doorH:      doorH,
		doorZs:     doorZs,
	}
}

func msbwtBuildTrain(b *msbwtBuilder, style string, opts msbwtOptions) {
	L := msbwtComputeLayout(style, opts)

	// 1. Undercarriage: dual 2-axle bogie trucks, underbody equipment, couplers & anti-climbers.
	msbwtBuildUndercarriage(b, style, L)

	// 2. Main carbody shell: floor, segmented side walls with real door openings, windows, livery stripes & corrugations.
	msbwtBuildCarbodyShell(b, style, L)

	// 3. Sliding double passenger doors (closed or slid open into pockets).
	msbwtBuildPassengerDoors(b, style, L, opts.Open)

	// 4. Interior cabin: benches, cab bulkhead, vertical grab poles, overhead handrails, straps & cabin ceiling light strip.
	msbwtBuildInterior(b, style, L)

	// 5. Rear inter-car gangway diaphragm, end door & tail markers.
	msbwtBuildRearEnd(b, style, L)

	// 6. Style-specific front driver cab nose, windshield, headlights, LED route sign & skirt.
	switch style {
	case "commuter":
		msbwtBuildCommuterCab(b, L)
	case "retro":
		msbwtBuildRetroCab(b, L)
	default:
		msbwtBuildMetroCab(b, L)
	}

	// 7. Curved roof crown & style-specific rooftop HVAC pods, vents, or diamond pantograph.
	msbwtBuildRoof(b, style, L)
}

// =============================================================================
// 1. Undercarriage, Dual Bogie Trucks & Couplers
// =============================================================================

func msbwtBuildUndercarriage(b *msbwtBuilder, style string, L msbwtLayout) {
	bogie := b.sub(msbwtSlotBogie)
	steel := b.sub(msbwtSlotSteel)

	// Central underframe chassis sill beams running full length.
	chassisH := 0.18
	chassisY := L.floorY - chassisH*0.5
	msbwtAddBox(bogie, 0, chassisY, (L.rearZ+L.frontBodyZ)*0.5, L.W*0.76, chassisH, (L.frontBodyZ-L.rearZ)-0.16)

	// Two 2-axle rail bogie trucks.
	bogieOffsetZ := L.D * 0.30
	wheelbase := msbwtClamp(L.D*0.125, 1.75, 2.45)
	for _, bz := range []float64{-bogieOffsetZ, bogieOffsetZ} {
		msbwtBuildBogieTruck(b, style, L, bz, wheelbase)
	}

	// Underbody equipment cabinets between the two bogies.
	equipMinZ := -bogieOffsetZ + wheelbase*0.5 + L.wheelR + 0.35
	equipMaxZ := bogieOffsetZ - wheelbase*0.5 - L.wheelR - 0.35
	if equipMaxZ-equipMinZ > 1.0 {
		equipSpan := equipMaxZ - equipMinZ
		equipTopY := L.floorY - chassisH
		boxH := msbwtClamp((equipTopY-0.28)*0.68, 0.32, 0.56)
		boxY := equipTopY - boxH*0.5

		// Main traction inverter cabinet (left side) + battery/chopper box (right side).
		invLen := equipSpan * (0.34 + 0.06*b.rng.Float())
		invZ := equipMinZ + invLen*0.5 + 0.15
		msbwtAddBox(bogie, -L.W*0.26, boxY, invZ, L.W*0.38, boxH, invLen)
		// Cooling fins on inverter face.
		finCount := 6 + b.rng.Intn(4)
		for i := 0; i < finCount; i++ {
			fz := invZ - invLen*0.42 + invLen*0.84*float64(i)/float64(finCount-1)
			msbwtAddBox(steel, -L.W*0.455, boxY, fz, 0.025, boxH*0.72, 0.03)
		}

		// Right-side auxiliary electrical cabinet.
		auxLen := equipSpan * (0.30 + 0.06*b.rng.Float())
		auxZ := equipMaxZ - auxLen*0.5 - 0.15
		msbwtAddBox(bogie, L.W*0.26, boxY, auxZ, L.W*0.36, boxH*0.92, auxLen)

		// Dual compressed-air brake reservoir tanks (horizontal cylinders).
		tankR := msbwtClamp(boxH*0.32, 0.12, 0.19)
		tankLen := msbwtClamp(equipSpan*0.28, 0.9, 1.8)
		tankZ := (equipMinZ + equipMaxZ) * 0.5
		msbwtAddCylinderZ(bogie, L.W*0.22, boxY-0.02, tankZ-equipSpan*0.22, tankR, tankLen, 12, true, true)
		msbwtAddCylinderZ(bogie, -L.W*0.18, boxY-0.02, tankZ+equipSpan*0.22, tankR, tankLen, 12, true, true)

		// Underbody conduit pipes.
		msbwtAddCylinderZ(steel, 0, equipTopY-0.06, tankZ, 0.035, equipSpan, 8, true, true)
		msbwtAddCylinderZ(steel, -0.14, equipTopY-0.06, tankZ, 0.028, equipSpan, 8, true, true)
	}

	// Front and rear automatic Scharfenberg couplers & ribbed anti-climbers.
	couplerY := L.floorY - 0.24
	for _, dir := range []float64{-1, 1} {
		endZ := L.rearZ
		if dir > 0 {
			endZ = L.frontNoseZ
		}
		// Anti-climber crash bumper with horizontal teeth.
		acZ := endZ + dir*0.06
		msbwtAddBox(bogie, 0, L.floorY-0.05, acZ, L.W*0.54, 0.16, 0.12)
		for r := -1; r <= 1; r++ {
			msbwtAddBox(steel, 0, L.floorY-0.05+float64(r)*0.048, acZ+dir*0.065, L.W*0.50, 0.022, 0.028)
		}

		// Coupler drawbar shaft.
		shaftLen := 0.52
		shaftZ := endZ + dir*(shaftLen*0.32)
		msbwtAddCylinderZ(bogie, 0, couplerY, shaftZ, 0.065, shaftLen, 10, true, true)

		// Coupler knuckle head & electrical contact drum.
		headZ := endZ + dir*0.44
		msbwtAddBox(bogie, 0, couplerY, headZ, 0.30, 0.24, 0.22)
		msbwtAddBox(steel, 0, couplerY-0.15, headZ+dir*0.02, 0.22, 0.09, 0.16)
		msbwtAddCylinderZ(steel, 0.09, couplerY+0.02, headZ+dir*0.12, 0.045, 0.06, 10, true, true)
	}
}

func msbwtBuildBogieTruck(b *msbwtBuilder, style string, L msbwtLayout, centerZ, wheelbase float64) {
	bogie := b.sub(msbwtSlotBogie)
	steel := b.sub(msbwtSlotSteel)

	R := L.wheelR
	halfG := L.trackGauge * 0.5
	axleY := R
	halfWB := wheelbase * 0.5

	// Two wheelsets per bogie.
	for _, dz := range []float64{-halfWB, halfWB} {
		az := centerZ + dz
		// Solid steel axle.
		msbwtAddCylinderX(bogie, 0, axleY, az, R*0.18, L.trackGauge+0.36, 12, true, true)

		// Left & right flanged steel rail wheels resting at y = 0.
		for _, side := range []float64{-1, 1} {
			wx := side * halfG
			// Main wheel tread (radius R, touches y=0).
			msbwtAddCylinderX(steel, wx, axleY, az, R, 0.13, 20, true, true)
			// Inner wheel flange (slightly larger radius on inside of rail; keep radius <= R so tread defines y=0 cleanly).
			msbwtAddCylinderX(steel, wx-side*0.068, axleY, az, R*0.995, 0.026, 20, true, true)
			// Recessed dark wheel web / brake disc.
			msbwtAddCylinderX(bogie, wx+side*0.02, axleY, az, R*0.72, 0.145, 16, true, true)
			// Outer axlebox journal housing.
			msbwtAddBox(bogie, wx+side*0.15, axleY, az, 0.18, 0.22, 0.24)
			// Primary coil suspension spring above axlebox.
			msbwtAddCylinderY(steel, wx+side*0.15, axleY+0.19, az, 0.065, 0.065, 0.16, 10, true, true)
			// Brake caliper shoe gripping wheel tread.
			msbwtAddBox(bogie, wx, axleY+0.04, az-msbwtSign(dz)*(R+0.03), 0.10, 0.16, 0.08)
		}
	}

	// Heavy H-frame bogie sideframes.
	frameX := halfG + 0.15
	frameY := axleY + 0.24
	for _, side := range []float64{-1, 1} {
		msbwtAddBox(bogie, side*frameX, frameY, centerZ, 0.14, 0.18, wheelbase+0.54)
		// Drop-center arch near bolster.
		msbwtAddBox(bogie, side*frameX, frameY-0.10, centerZ, 0.16, 0.12, wheelbase*0.42)
		// Secondary air-spring bellows supporting the carbody bolster.
		springH := math.Max(0.16, (L.floorY-0.18)-(frameY+0.09))
		msbwtAddCylinderY(b.sub(msbwtSlotTrim), side*(halfG+0.04), frameY+0.09+springH*0.5, centerZ, 0.20, 0.22, springH, 14, true, true)
		// Third-rail current collector shoe beam on metro & retro styles.
		if style != "commuter" {
			msbwtAddBox(bogie, side*(frameX+0.12), axleY-0.06, centerZ, 0.12, 0.06, wheelbase*0.72)
			msbwtAddBox(steel, side*(frameX+0.20), axleY-0.09, centerZ, 0.09, 0.035, 0.34)
		}
	}

	// Central cross-bolster & traction motor housings.
	msbwtAddBox(bogie, 0, frameY, centerZ, L.trackGauge+0.22, 0.16, 0.42)
	msbwtAddCylinderX(bogie, 0, axleY+0.04, centerZ-halfWB*0.45, 0.16, L.trackGauge*0.64, 12, true, true)
	msbwtAddCylinderX(bogie, 0, axleY+0.04, centerZ+halfWB*0.45, 0.16, L.trackGauge*0.64, 12, true, true)
}

// =============================================================================
// 2. Carbody Shell, Segmented Side Walls, Windows, Livery & Corrugation
// =============================================================================

func msbwtBuildCarbodyShell(b *msbwtBuilder, style string, L msbwtLayout) {
	body := b.sub(msbwtSlotBody)
	livery := b.sub(msbwtSlotLivery)
	trim := b.sub(msbwtSlotTrim)
	glass := b.sub(msbwtSlotGlass)
	steel := b.sub(msbwtSlotSteel)

	halfW := L.W * 0.5
	bodyLen := L.frontBodyZ - L.rearZ
	bodyMidZ := (L.rearZ + L.frontBodyZ) * 0.5

	// Main interior floor slab.
	msbwtAddBox(body, 0, L.floorY+0.04, bodyMidZ, L.W-0.04, 0.08, bodyLen)

	// Build sorted solid wall intervals along Z between passenger door openings.
	type zSeg struct {
		z0, z1 float64
		hasWin bool
	}
	var segs []zSeg
	cursor := L.rearZ
	for _, dz := range L.doorZs {
		d0 := dz - L.doorW*0.5
		d1 := dz + L.doorW*0.5
		if d0 > cursor+0.05 {
			segs = append(segs, zSeg{z0: cursor, z1: d0, hasWin: (d0 - cursor) > 0.75})
		}
		cursor = d1
	}
	if L.frontBodyZ > cursor+0.05 {
		segs = append(segs, zSeg{z0: cursor, z1: L.frontBodyZ, hasWin: (L.frontBodyZ - cursor) > 0.75})
	}

	// Build left and right side walls with true door cutouts.
	lowerH := L.winBotY - L.floorY
	upperH := L.eavesY - L.winTopY
	winH := L.winTopY - L.winBotY
	doorTopY := L.floorY + L.doorH
	doorHeaderH := L.eavesY - doorTopY

	for _, side := range []float64{-1, 1} {
		wallX := side * (halfW - L.wallT*0.5)
		outerX := side * halfW

		// Continuous lower rocker skirt under the floor sill.
		msbwtAddBox(body, side*(halfW-0.04), L.floorY-0.07, bodyMidZ, 0.08, 0.14, bodyLen)

		// Solid wall segments between doors.
		for idx, seg := range segs {
			segLen := seg.z1 - seg.z0
			segMid := (seg.z0 + seg.z1) * 0.5

			// Lower body panel below windows.
			msbwtAddBox(body, wallX, L.floorY+lowerH*0.5, segMid, L.wallT, lowerH, segLen)
			// Upper letterboard panel above windows.
			msbwtAddBox(body, wallX, L.winTopY+upperH*0.5, segMid, L.wallT, upperH, segLen)

			if seg.hasWin {
				pillarW := msbwtClamp(segLen*0.11, 0.14, 0.28)
				// Left & right window pillars.
				msbwtAddBox(body, wallX, L.winBotY+winH*0.5, seg.z0+pillarW*0.5, L.wallT, winH, pillarW)
				msbwtAddBox(body, wallX, L.winBotY+winH*0.5, seg.z1-pillarW*0.5, L.wallT, winH, pillarW)

				winLen := segLen - 2*pillarW
				// Recessed dark rubber/aluminum window frame.
				frameT := 0.045
				msbwtAddBox(trim, outerX-side*0.02, L.winBotY+frameT*0.5, segMid, 0.05, frameT, winLen+0.04)
				msbwtAddBox(trim, outerX-side*0.02, L.winTopY-frameT*0.5, segMid, 0.05, frameT, winLen+0.04)
				msbwtAddBox(trim, outerX-side*0.02, L.winBotY+winH*0.5, seg.z0+pillarW+frameT*0.5, 0.05, winH, frameT)
				msbwtAddBox(trim, outerX-side*0.02, L.winBotY+winH*0.5, seg.z1-pillarW-frameT*0.5, 0.05, winH, frameT)

				// Tinted recessed side window pane.
				msbwtAddBox(glass, outerX-side*0.045, L.winBotY+winH*0.5, segMid, 0.024, winH-frameT*1.6, winLen-frameT*1.6)

				// Window mullion dividers (retro has twin-pane sash; commuter/metro have subtle center split on wide windows).
				if style == "retro" {
					msbwtAddBox(steel, outerX-side*0.032, L.winBotY+winH*0.58, segMid, 0.028, 0.032, winLen-frameT)
					if winLen > 1.3 {
						msbwtAddBox(trim, outerX-side*0.03, L.winBotY+winH*0.5, segMid, 0.035, winH-frameT, 0.055)
					}
				} else if winLen > 1.6 {
					msbwtAddBox(trim, outerX-side*0.03, L.winBotY+winH*0.5, segMid, 0.032, winH-frameT, 0.045)
				}

				// Side destination LED indicator on commuter & metro center bays.
				if style != "retro" && idx == len(segs)/2 {
					ledW := msbwtClamp(winLen*0.36, 0.45, 0.72)
					ledY := L.winTopY + upperH*0.42
					msbwtAddBox(trim, outerX+side*0.008, ledY, segMid, 0.022, 0.16, ledW+0.06)
					msbwtAddBox(b.sub(msbwtSlotLED), outerX+side*0.016, ledY, segMid, 0.014, 0.11, ledW)
				}
			} else {
				// Narrow solid end pillar without window.
				msbwtAddBox(body, wallX, L.winBotY+winH*0.5, segMid, L.wallT, winH, segLen)
			}

			// Livery stripe along lower waist & upper eaves.
			waistY := L.floorY + lowerH*0.64
			waistH := 0.22
			if style == "commuter" {
				waistH = 0.28
				// Upper green eave stripe on commuter car.
				msbwtAddBox(livery, outerX+side*0.008, L.eavesY-0.09, segMid, 0.018, 0.11, segLen-0.01)
			} else if style == "retro" {
				waistH = 0.16
			} else {
				// Thin accent stripe above windows on modern metro.
				msbwtAddBox(livery, outerX+side*0.008, L.eavesY-0.07, segMid, 0.018, 0.07, segLen-0.01)
			}
			msbwtAddBox(livery, outerX+side*0.008, waistY, segMid, 0.018, waistH, segLen-0.01)

			// Stainless-steel horizontal corrugation flutes.
			fluteCount := 3
			if style == "retro" {
				fluteCount = 6
			}
			for f := 0; f < fluteCount; f++ {
				fy := L.floorY + 0.08 + (lowerH*0.46)*float64(f)/float64(msbwtMaxInt(1, fluteCount-1))
				msbwtAddBox(steel, outerX+side*0.010, fy, segMid, 0.018, 0.024, segLen-0.02)
			}
			if style == "retro" {
				// Vintage upper letterboard flutes.
				for f := 0; f < 3; f++ {
					fy := L.winTopY + 0.07 + (upperH*0.65)*float64(f)/2.0
					msbwtAddBox(steel, outerX+side*0.010, fy, segMid, 0.018, 0.022, segLen-0.02)
				}
			}
		}

		// Door bay headers, threshold sills, and vertical door jamb trim.
		for _, dz := range L.doorZs {
			if doorHeaderH > 0.04 {
				msbwtAddBox(body, wallX, doorTopY+doorHeaderH*0.5, dz, L.wallT, doorHeaderH, L.doorW)
				if style != "retro" {
					msbwtAddBox(livery, outerX+side*0.008, L.eavesY-0.08, dz, 0.018, 0.08, L.doorW)
				}
			}
			// Metallic threshold tread plate at doorway floor.
			msbwtAddBox(steel, wallX, L.floorY+0.02, dz, L.wallT+0.02, 0.03, L.doorW)
			// Doorway jamb frames.
			msbwtAddBox(trim, outerX-side*0.015, L.floorY+L.doorH*0.5, dz-L.doorW*0.5, 0.04, L.doorH, 0.04)
			msbwtAddBox(trim, outerX-side*0.015, L.floorY+L.doorH*0.5, dz+L.doorW*0.5, 0.04, L.doorH, 0.04)
		}
	}
}

// =============================================================================
// 3. Sliding Double Passenger Doors
// =============================================================================

func msbwtBuildPassengerDoors(b *msbwtBuilder, style string, L msbwtLayout, open bool) {
	body := b.sub(msbwtSlotBody)
	trim := b.sub(msbwtSlotTrim)
	glass := b.sub(msbwtSlotGlass)
	livery := b.sub(msbwtSlotLivery)

	halfW := L.W * 0.5
	leafW := L.doorW * 0.5
	leafT := 0.048
	doorBotY := L.floorY + 0.035
	doorH := L.doorH - 0.05

	slideOffset := 0.0
	if open {
		// Slide each leaf outward into the side wall pocket.
		slideOffset = leafW * 0.88
	}

	for _, side := range []float64{-1, 1} {
		// When open, tuck leaves slightly inward/outward into pocket rail.
		doorX := side * (halfW - 0.032)
		if open {
			doorX = side * (halfW - L.wallT*0.52)
		}

		for _, dz := range L.doorZs {
			for _, leafDir := range []float64{-1, 1} {
				lz := dz + leafDir*(leafW*0.5+slideOffset)
				winW := leafW * 0.56
				winH := doorH * 0.44
				winMidY := doorBotY + doorH*0.64

				// Lower door leaf panel.
				lowH := (winMidY - winH*0.5) - doorBotY
				msbwtAddBox(body, doorX, doorBotY+lowH*0.5, lz, leafT, lowH, leafW-0.02)
				// Upper door leaf header.
				topY := winMidY + winH*0.5
				hiH := (doorBotY + doorH) - topY
				msbwtAddBox(body, doorX, topY+hiH*0.5, lz, leafT, hiH, leafW-0.02)
				// Left & right door stiles around door glass.
				stileW := (leafW - 0.02 - winW) * 0.5
				msbwtAddBox(body, doorX, winMidY, lz-winW*0.5-stileW*0.5, leafT, winH, stileW)
				msbwtAddBox(body, doorX, winMidY, lz+winW*0.5+stileW*0.5, leafT, winH, stileW)

				// Door glass window & gasket.
				msbwtAddBox(glass, doorX, winMidY, lz, leafT*0.45, winH-0.04, winW-0.04)
				// Center rubber edge seal.
				msbwtAddBox(trim, doorX, doorBotY+doorH*0.5, lz-leafDir*(leafW*0.5-0.012), leafT+0.008, doorH, 0.026)

				// Subtle livery continuation band across closed/open doors on commuter style.
				if style == "commuter" {
					msbwtAddBox(livery, doorX+side*(leafT*0.5+0.005), L.floorY+(L.winBotY-L.floorY)*0.64, lz, 0.010, 0.22, leafW-0.04)
				}
			}
		}
	}
}

// =============================================================================
// 4. Interior Cabin: Bench Seats, Grab Poles, Handrails & Cabin Light Strip
// =============================================================================

func msbwtBuildInterior(b *msbwtBuilder, style string, L msbwtLayout) {
	interior := b.sub(msbwtSlotInterior)
	steel := b.sub(msbwtSlotSteel)
	trim := b.sub(msbwtSlotTrim)
	glow := b.sub(msbwtSlotCabinGlow)

	halfW := L.W * 0.5
	innerHalfW := halfW - L.wallT
	seatDepth := msbwtClamp(L.W*0.16, 0.36, 0.52)
	seatY := L.floorY + 0.46
	backH := 0.46
	ceilY := L.eavesY - 0.05

	// Interior floor runner mat along center aisle.
	msbwtAddBox(trim, 0, L.floorY+0.085, (L.rearZ+L.frontBodyZ)*0.5, innerHalfW*1.1, 0.015, (L.frontBodyZ-L.rearZ)-0.4)

	// Longitudinal bench seats between every pair of doors.
	cursor := L.rearZ + 0.35
	for _, dz := range L.doorZs {
		s0 := cursor
		s1 := dz - L.doorW*0.5 - 0.14
		if s1-s0 > 0.55 {
			msbwtBuildBenchPair(b, L, s0, s1, innerHalfW, seatDepth, seatY, backH)
		}
		cursor = dz + L.doorW*0.5 + 0.14
	}
	cabPartitionZ := L.frontBodyZ - L.cabLen*0.52
	if cabPartitionZ-cursor > 0.55 {
		msbwtBuildBenchPair(b, L, cursor, cabPartitionZ-0.12, innerHalfW, seatDepth, seatY, backH)
	}

	// Front driver cab bulkhead partition with interior window & control console.
	bulkH := ceilY - L.floorY - 0.08
	msbwtAddBox(trim, -innerHalfW*0.48, L.floorY+0.08+bulkH*0.5, cabPartitionZ, innerHalfW*0.92, bulkH, 0.08)
	msbwtAddBox(trim, innerHalfW*0.48, L.floorY+0.08+bulkH*0.5, cabPartitionZ, innerHalfW*0.92, bulkH, 0.08)
	// Driver control desk inside the front cab.
	deskZ := cabPartitionZ + (L.frontBodyZ-cabPartitionZ)*0.55
	msbwtAddBox(trim, 0, L.floorY+0.84, deskZ, innerHalfW*1.5, 0.34, 0.48)
	msbwtAddBox(interior, -innerHalfW*0.32, L.floorY+0.54, cabPartitionZ+0.34, 0.44, 0.46, 0.42)

	// Vertical stainless-steel grab poles near door vestibules & along center aisle.
	poleH := ceilY - L.floorY - 0.08
	poleMidY := L.floorY + 0.08 + poleH*0.5
	for _, dz := range L.doorZs {
		// Stanchion poles flanking each doorway.
		for _, side := range []float64{-1, 1} {
			px := side * (innerHalfW - seatDepth - 0.06)
			msbwtAddCylinderY(steel, px, poleMidY, dz-L.doorW*0.5-0.08, 0.018, 0.018, poleH, 8, false, false)
			msbwtAddCylinderY(steel, px, poleMidY, dz+L.doorW*0.5+0.08, 0.018, 0.018, poleH, 8, false, false)
		}
		// Center vestibule pole on metro & retro cars.
		if style != "commuter" {
			msbwtAddCylinderY(steel, 0, poleMidY, dz, 0.020, 0.020, poleH, 8, false, false)
		}
	}

	// Twin overhead horizontal commuter grab rails with hanging hand-straps.
	railY := ceilY - 0.24
	railStartZ := L.rearZ + 0.6
	railEndZ := cabPartitionZ - 0.3
	railLen := railEndZ - railStartZ
	railMidZ := (railStartZ + railEndZ) * 0.5
	if railLen > 1.0 {
		strapCount := int(railLen / 0.85)
		if strapCount < 4 {
			strapCount = 4
		}
		for _, side := range []float64{-1, 1} {
			rx := side * (innerHalfW - seatDepth*0.95)
			msbwtAddCylinderZ(steel, rx, railY, railMidZ, 0.016, railLen, 8, true, true)
			for i := 0; i < strapCount; i++ {
				sz := railStartZ + railLen*(float64(i)+0.5)/float64(strapCount)
				// Vertical strap + grip ring.
				msbwtAddBox(trim, rx, railY-0.10, sz, 0.018, 0.16, 0.022)
				msbwtAddBox(interior, rx, railY-0.20, sz, 0.022, 0.08, 0.09)
			}
		}
	}

	// Overhead glowing cabin interior light strip running full saloon length.
	stripLen := math.Max(1.0, cabPartitionZ-L.rearZ-0.8)
	stripMidZ := (L.rearZ + 0.4 + cabPartitionZ - 0.4) * 0.5
	msbwtAddBox(glow, 0, ceilY-0.02, stripMidZ, 0.28, 0.04, stripLen)
}

func msbwtBuildBenchPair(b *msbwtBuilder, L msbwtLayout, z0, z1, innerHalfW, seatDepth, seatY, backH float64) {
	interior := b.sub(msbwtSlotInterior)
	steel := b.sub(msbwtSlotSteel)
	trim := b.sub(msbwtSlotTrim)

	segLen := z1 - z0
	midZ := (z0 + z1) * 0.5
	for _, side := range []float64{-1, 1} {
		sx := side * (innerHalfW - seatDepth*0.5)
		// Under-seat heater base box.
		baseH := seatY - L.floorY - 0.10
		msbwtAddBox(trim, side*(innerHalfW-seatDepth*0.42), L.floorY+0.08+baseH*0.5, midZ, seatDepth*0.76, baseH, segLen-0.04)
		// Seat cushion.
		msbwtAddBox(interior, sx, seatY, midZ, seatDepth, 0.09, segLen)
		// Seat backrest.
		msbwtAddBox(interior, side*(innerHalfW-0.055), seatY+backH*0.52, midZ, 0.08, backH, segLen)
		// Stainless end divider armrest.
		msbwtAddBox(steel, sx, seatY+0.18, z0+0.02, seatDepth*0.85, 0.34, 0.03)
		msbwtAddBox(steel, sx, seatY+0.18, z1-0.02, seatDepth*0.85, 0.34, 0.03)
	}
}

// =============================================================================
// 5. Rear Inter-Car Gangway End
// =============================================================================

func msbwtBuildRearEnd(b *msbwtBuilder, style string, L msbwtLayout) {
	body := b.sub(msbwtSlotBody)
	trim := b.sub(msbwtSlotTrim)
	glass := b.sub(msbwtSlotGlass)
	tail := b.sub(msbwtSlotTaillight)
	steel := b.sub(msbwtSlotSteel)

	halfW := L.W * 0.5
	endH := L.eavesY - L.floorY
	endMidY := L.floorY + endH*0.5

	// Rear end bulkhead wall.
	msbwtAddBox(body, 0, endMidY, L.rearZ+0.06, L.W-0.04, endH, 0.12)

	// Accordion inter-car gangway bellows diaphragm.
	gangW := msbwtClamp(L.W*0.46, 1.1, 1.55)
	gangH := endH * 0.84
	gangMidY := L.floorY + gangH*0.5 + 0.08
	for r := 0; r < 3; r++ {
		rz := L.rearZ - 0.05 - float64(r)*0.075
		msbwtAddBox(trim, 0, gangMidY, rz, gangW, gangH, 0.05)
	}
	// Recessed end gangway door & glass.
	msbwtAddBox(body, 0, gangMidY, L.rearZ-0.23, gangW*0.72, gangH*0.88, 0.04)
	msbwtAddBox(glass, 0, gangMidY+gangH*0.16, L.rearZ-0.255, gangW*0.42, gangH*0.34, 0.02)

	// Rear red tail marker lights.
	markerY := L.eavesY - 0.24
	for _, side := range []float64{-1, 1} {
		mx := side * (halfW - 0.28)
		msbwtAddBox(trim, mx, markerY, L.rearZ-0.015, 0.16, 0.10, 0.03)
		msbwtAddBox(tail, mx, markerY, L.rearZ-0.032, 0.11, 0.06, 0.02)
		// Vertical rear grab rail.
		msbwtAddCylinderY(steel, side*(halfW-0.12), L.floorY+0.85, L.rearZ-0.06, 0.016, 0.016, 0.90, 8, true, true)
	}
	_ = style
}

// =============================================================================
// 6A. Metro Front Cab (Modern Sleek Black Mask + Panoramic Glass + LED Bar)
// =============================================================================

func msbwtBuildMetroCab(b *msbwtBuilder, L msbwtLayout) {
	body := b.sub(msbwtSlotBody)
	livery := b.sub(msbwtSlotLivery)
	trim := b.sub(msbwtSlotTrim)
	glass := b.sub(msbwtSlotGlass)
	head := b.sub(msbwtSlotHeadlight)
	tail := b.sub(msbwtSlotTaillight)
	led := b.sub(msbwtSlotLED)
	bogie := b.sub(msbwtSlotBogie)

	halfW := L.W * 0.5
	noseLen := L.frontNoseZ - L.frontBodyZ
	noseMidZ := (L.frontBodyZ + L.frontNoseZ) * 0.5
	endH := L.eavesY - L.floorY

	// Main stainless front cab shell extending to frontNoseZ with subtle rake.
	msbwtAddBox(body, 0, L.floorY+endH*0.5, noseMidZ, L.W-0.04, endH, noseLen)

	// Sleek slightly raked black front mask frame.
	rakeDeg := 7.0
	rad := rakeDeg * math.Pi / 180.0
	fwd := math3d.Vec3{X: 0, Y: float32(math.Sin(rad)), Z: float32(math.Cos(rad))}
	up := math3d.Vec3{X: 0, Y: float32(math.Cos(rad)), Z: float32(-math.Sin(rad))}
	right := math3d.Vec3{X: 1, Y: 0, Z: 0}

	maskCenter := math3d.Vec3{X: 0, Y: float32(L.floorY + endH*0.54), Z: float32(L.frontNoseZ + 0.02)}
	msbwtAddOrientedBox(trim, maskCenter, right, up, fwd, L.W*0.92, endH*0.86, 0.08)

	// Panoramic tinted front cab windshield.
	winCenter := math3d.Vec3{X: 0, Y: float32(L.winBotY + (L.winTopY-L.winBotY)*0.52), Z: float32(L.frontNoseZ + 0.055)}
	msbwtAddOrientedBox(glass, winCenter, right, up, fwd, L.W*0.82, (L.winTopY-L.winBotY)*0.96, 0.04)

	// Subtle front emergency escape door seam frame & windshield wiper.
	msbwtAddOrientedBox(trim, math3d.Vec3{X: float32(L.W * 0.16), Y: winCenter.Y, Z: winCenter.Z + 0.025}, right, up, fwd, 0.035, (L.winTopY-L.winBotY)*0.98, 0.025)
	msbwtAddOrientedBox(trim, math3d.Vec3{X: -float32(L.W * 0.16), Y: float32(L.winBotY + 0.18), Z: float32(L.frontNoseZ + 0.08)}, right, up, fwd, 0.44, 0.025, 0.025)

	// Wide amber LED destination headsign bar above windshield.
	ledY := L.winTopY + (L.eavesY-L.winTopY)*0.44
	msbwtAddOrientedBox(trim, math3d.Vec3{X: 0, Y: float32(ledY), Z: float32(L.frontNoseZ + 0.05)}, right, up, fwd, L.W*0.64, 0.20, 0.05)
	msbwtAddOrientedBox(led, math3d.Vec3{X: 0, Y: float32(ledY), Z: float32(L.frontNoseZ + 0.072)}, right, up, fwd, L.W*0.56, 0.13, 0.025)

	// Bold transit-blue lower bumper livery accent across front face.
	msbwtAddBox(livery, 0, L.floorY+0.24, L.frontNoseZ+0.03, L.W*0.94, 0.24, 0.06)

	// Dual angular headlight pods + slim red tail marker bars.
	hlY := L.floorY + 0.52
	for _, side := range []float64{-1, 1} {
		hx := side * (halfW - 0.36)
		msbwtAddBox(trim, hx, hlY, L.frontNoseZ+0.04, 0.34, 0.15, 0.06)
		msbwtAddBox(head, hx-side*0.04, hlY, L.frontNoseZ+0.072, 0.18, 0.09, 0.025)
		msbwtAddBox(tail, hx+side*0.10, hlY, L.frontNoseZ+0.072, 0.09, 0.09, 0.025)
	}

	// Under-cab aerodynamic obstacle deflector skirt.
	skirtH := L.floorY - 0.30
	if skirtH > 0.15 {
		msbwtAddBox(bogie, 0, 0.30+skirtH*0.5, L.frontNoseZ-0.18, L.W*0.82, skirtH, 0.14)
	}
}

// =============================================================================
// 6B. Commuter Front Cab (Sloped Aerodynamic Nose + Bold Green Livery Wrap)
// =============================================================================

func msbwtBuildCommuterCab(b *msbwtBuilder, L msbwtLayout) {
	body := b.sub(msbwtSlotBody)
	livery := b.sub(msbwtSlotLivery)
	trim := b.sub(msbwtSlotTrim)
	glass := b.sub(msbwtSlotGlass)
	head := b.sub(msbwtSlotHeadlight)
	tail := b.sub(msbwtSlotTaillight)
	led := b.sub(msbwtSlotLED)
	bogie := b.sub(msbwtSlotBogie)

	halfW := L.W * 0.5
	noseLen := L.frontNoseZ - L.frontBodyZ
	endH := L.eavesY - L.floorY

	// Aerodynamic stepped/sloped cab nose using oriented sloped upper face & full lower nose block.
	lowerNoseH := endH * 0.40
	msbwtAddBox(body, 0, L.floorY+lowerNoseH*0.5, L.frontBodyZ+noseLen*0.5, L.W-0.06, lowerNoseH, noseLen)

	// Sloped upper cab wedge connecting eaves to nose tip.
	slopeAngle := 18.0 * math.Pi / 180.0
	fwd := math3d.Vec3{X: 0, Y: float32(math.Sin(slopeAngle)), Z: float32(math.Cos(slopeAngle))}
	up := math3d.Vec3{X: 0, Y: float32(math.Cos(slopeAngle)), Z: float32(-math.Sin(slopeAngle))}
	right := math3d.Vec3{X: 1, Y: 0, Z: 0}

	upperMidY := L.floorY + lowerNoseH + (endH-lowerNoseH)*0.50
	upperMidZ := L.frontBodyZ + noseLen*0.42
	msbwtAddOrientedBox(body, math3d.Vec3{X: 0, Y: float32(upperMidY), Z: float32(upperMidZ)}, right, up, fwd, L.W-0.08, (endH-lowerNoseH)*1.04, noseLen*0.72)

	// Sleek black visor surround & wrap-around angled panoramic windshield.
	visorZ := upperMidZ + noseLen*0.36
	msbwtAddOrientedBox(trim, math3d.Vec3{X: 0, Y: float32(upperMidY + 0.04), Z: float32(visorZ)}, right, up, fwd, L.W*0.90, (endH-lowerNoseH)*0.86, 0.06)
	msbwtAddOrientedBox(glass, math3d.Vec3{X: 0, Y: float32(upperMidY - 0.02), Z: float32(visorZ + 0.032)}, right, up, fwd, L.W*0.82, (endH-lowerNoseH)*0.56, 0.03)

	// Amber LED destination matrix above windshield.
	ledY := L.eavesY - 0.24
	ledZ := visorZ - 0.10
	msbwtAddOrientedBox(led, math3d.Vec3{X: 0, Y: float32(ledY), Z: float32(ledZ + 0.04)}, right, up, fwd, L.W*0.52, 0.14, 0.025)

	// Bold emerald-green commuter livery front apron & side nose wrap.
	msbwtAddBox(livery, 0, L.floorY+lowerNoseH*0.55, L.frontNoseZ+0.015, L.W*0.95, lowerNoseH*0.62, 0.05)
	for _, side := range []float64{-1, 1} {
		msbwtAddBox(livery, side*(halfW-0.02), L.floorY+lowerNoseH*0.55, L.frontBodyZ+noseLen*0.5, 0.04, lowerNoseH*0.62, noseLen)
	}

	// Sleek twin upper/lower commuter headlights & red tail markers.
	hlY := L.floorY + lowerNoseH*0.52
	for _, side := range []float64{-1, 1} {
		hx := side * (halfW - 0.34)
		msbwtAddBox(trim, hx, hlY, L.frontNoseZ+0.035, 0.36, 0.14, 0.05)
		msbwtAddBox(head, hx-side*0.05, hlY, L.frontNoseZ+0.062, 0.20, 0.085, 0.024)
		msbwtAddBox(tail, hx+side*0.11, hlY, L.frontNoseZ+0.062, 0.08, 0.085, 0.024)
	}

	// Sloped front snowplow / cowcatcher skirt under coupler.
	skirtH := L.floorY - 0.24
	if skirtH > 0.15 {
		msbwtAddBox(bogie, -L.W*0.26, 0.24+skirtH*0.5, L.frontNoseZ-0.12, L.W*0.36, skirtH, 0.12)
		msbwtAddBox(bogie, L.W*0.26, 0.24+skirtH*0.5, L.frontNoseZ-0.12, L.W*0.36, skirtH, 0.12)
	}
}

// =============================================================================
// 6C. Retro 1970s NYC Subway Front Cab (Flat Storm Door + Round Headlights + Route Bullet)
// =============================================================================

func msbwtBuildRetroCab(b *msbwtBuilder, L msbwtLayout) {
	body := b.sub(msbwtSlotBody)
	livery := b.sub(msbwtSlotLivery)
	trim := b.sub(msbwtSlotTrim)
	glass := b.sub(msbwtSlotGlass)
	steel := b.sub(msbwtSlotSteel)
	head := b.sub(msbwtSlotHeadlight)
	tail := b.sub(msbwtSlotTaillight)
	led := b.sub(msbwtSlotLED)

	halfW := L.W * 0.5
	endH := L.eavesY - L.floorY
	endMidY := L.floorY + endH*0.5

	// Flat vertical stainless front bulkhead.
	msbwtAddBox(body, 0, endMidY, L.frontNoseZ-0.06, L.W-0.02, endH, 0.14)

	// Iconic central storm door with recessed window & vertical grab handles.
	stormW := L.W * 0.28
	stormH := endH * 0.88
	msbwtAddBox(trim, 0, L.floorY+stormH*0.5+0.06, L.frontNoseZ+0.015, stormW+0.06, stormH+0.04, 0.04)
	msbwtAddBox(body, 0, L.floorY+stormH*0.5+0.06, L.frontNoseZ+0.025, stormW, stormH, 0.04)
	msbwtAddBox(glass, 0, L.winBotY+(L.winTopY-L.winBotY)*0.52, L.frontNoseZ+0.048, stormW*0.66, (L.winTopY-L.winBotY)*0.78, 0.02)

	// Twin side cab windows flanking the storm door.
	sideWinW := (L.W - stormW - 0.56) * 0.5
	winH := (L.winTopY - L.winBotY) * 0.82
	winMidY := L.winBotY + (L.winTopY-L.winBotY)*0.50
	for _, side := range []float64{-1, 1} {
		wx := side * (stormW*0.5 + 0.14 + sideWinW*0.5)
		msbwtAddBox(trim, wx, winMidY, L.frontNoseZ+0.018, sideWinW+0.06, winH+0.06, 0.03)
		msbwtAddBox(glass, wx, winMidY, L.frontNoseZ+0.032, sideWinW, winH, 0.022)
		// Vertical chrome corner grab irons.
		msbwtAddCylinderY(steel, side*(halfW-0.09), L.floorY+0.95, L.frontNoseZ+0.06, 0.016, 0.016, 1.10, 8, true, true)
	}

	// Horizontal waist livery stripe across lower cab face.
	msbwtAddBox(livery, 0, L.floorY+(L.winBotY-L.floorY)*0.64, L.frontNoseZ+0.02, L.W-0.02, 0.16, 0.03)

	// Twin round chrome-bezel sealed-beam headlights mounted low.
	hlY := L.floorY + 0.44
	for _, side := range []float64{-1, 1} {
		hx := side * (halfW - 0.42)
		msbwtAddCylinderZ(steel, hx, hlY, L.frontNoseZ+0.03, 0.115, 0.06, 16, true, true)
		msbwtAddCylinderZ(head, hx, hlY, L.frontNoseZ+0.055, 0.088, 0.03, 16, true, true)
		// Upper corner round red marker lamps.
		msbwtAddCylinderZ(steel, side*(halfW-0.24), L.eavesY-0.18, L.frontNoseZ+0.025, 0.065, 0.05, 14, true, true)
		msbwtAddCylinderZ(tail, side*(halfW-0.24), L.eavesY-0.18, L.frontNoseZ+0.048, 0.048, 0.025, 14, true, true)
	}

	// Circular NYC route bullet sign + rectangular destination rollsign in upper cab brow.
	browY := L.eavesY - 0.16
	msbwtAddCylinderZ(trim, -L.W*0.20, browY, L.frontNoseZ+0.03, 0.13, 0.05, 18, true, true)
	msbwtAddCylinderZ(led, -L.W*0.20, browY, L.frontNoseZ+0.052, 0.105, 0.025, 18, true, true)
	msbwtAddBox(trim, L.W*0.10, browY, L.frontNoseZ+0.03, L.W*0.34, 0.19, 0.05)
	msbwtAddBox(led, L.W*0.10, browY, L.frontNoseZ+0.052, L.W*0.30, 0.13, 0.025)
}

// =============================================================================
// 7. Curved Roof Crown, HVAC Pods, Retro Roof Vents & Commuter Pantograph
// =============================================================================

func msbwtBuildRoof(b *msbwtBuilder, style string, L msbwtLayout) {
	body := b.sub(msbwtSlotBody)
	roofPod := b.sub(msbwtSlotRoofPod)
	trim := b.sub(msbwtSlotTrim)
	steel := b.sub(msbwtSlotSteel)

	halfW := L.W * 0.5
	roofStartZ := L.rearZ + 0.02
	roofEndZ := L.frontNoseZ - 0.02
	if style == "commuter" {
		roofEndZ = L.frontBodyZ + (L.frontNoseZ-L.frontBodyZ)*0.32
	}

	// Curved arched roof crown built as an extruded closed 2D profile along Z.
	const arcSteps = 10
	profile := make([][2]float64, 0, arcSteps+1)
	archH := L.roofCrownY - L.eavesY
	for i := 0; i <= arcSteps; i++ {
		t := float64(i) / float64(arcSteps)
		ang := math.Pi * (1.0 - t) // pi -> 0 (left to right)
		px := math.Cos(ang) * halfW
		py := L.eavesY + math.Sin(ang)*archH
		profile = append(profile, [2]float64{px, py})
	}
	msbwtAddPrismZ(body, roofStartZ, roofEndZ, profile)

	// Rain gutter drip rails along both roof eaves.
	roofLen := roofEndZ - roofStartZ
	roofMidZ := (roofStartZ + roofEndZ) * 0.5
	for _, side := range []float64{-1, 1} {
		msbwtAddBox(steel, side*(halfW+0.015), L.eavesY+0.015, roofMidZ, 0.035, 0.03, roofLen)
	}

	switch style {
	case "commuter":
		// Central streamlined rooftop HVAC pod.
		podH := msbwtClamp(L.roofEquipH*0.52, 0.22, 0.30)
		podW := L.W * 0.54
		podLen := msbwtClamp(L.D*0.24, 2.4, 4.4)
		podZ := roofMidZ + L.D*0.08
		msbwtAddBox(roofPod, 0, L.roofCrownY+podH*0.42, podZ, podW, podH, podLen)
		// Intake louver grilles on HVAC sides.
		for _, side := range []float64{-1, 1} {
			msbwtAddBox(trim, side*(podW*0.5+0.008), L.roofCrownY+podH*0.44, podZ, 0.018, podH*0.55, podLen*0.76)
		}
		// Folding Diamond / Scissor Roof Pantograph mounted over rear third of roof.
		pantoZ := L.rearZ + L.D*0.24
		msbwtBuildPantograph(b, L, pantoZ)

	case "retro":
		// Vintage longitudinal roof ribs + rows of louvered exhaust vents + two compact boxy AC humps.
		for _, rx := range []float64{-halfW * 0.45, 0, halfW * 0.45} {
			ry := L.eavesY + math.Sqrt(math.Max(0, 1.0-(rx/halfW)*(rx/halfW)))*archH
			msbwtAddBox(steel, rx, ry+0.015, roofMidZ, 0.035, 0.03, roofLen-0.2)
		}
		podH := msbwtClamp(L.roofEquipH*0.82, 0.20, 0.34)
		podW := L.W * 0.58
		podLen := msbwtClamp(L.D*0.16, 1.6, 3.0)
		for _, pz := range []float64{roofMidZ - L.D*0.22, roofMidZ + L.D*0.22} {
			msbwtAddBox(roofPod, 0, L.roofCrownY+podH*0.42, pz, podW, podH, podLen)
			msbwtAddBox(trim, 0, L.roofCrownY+podH*0.84, pz, podW*0.74, 0.03, podLen*0.72)
		}
		// Vintage mushroom roof exhaust vents along center line.
		ventCount := 4 + b.rng.Intn(3)
		for i := 0; i < ventCount; i++ {
			vz := roofStartZ + 0.8 + (roofLen-1.6)*float64(i)/float64(msbwtMaxInt(1, ventCount-1))
			if math.Abs(vz-(roofMidZ-L.D*0.22)) < podLen*0.55 || math.Abs(vz-(roofMidZ+L.D*0.22)) < podLen*0.55 {
				continue
			}
			msbwtAddCylinderY(roofPod, 0, L.roofCrownY+0.07, vz, 0.14, 0.18, 0.12, 12, true, true)
		}

	default: // metro
		// Two large low-profile streamlined rooftop HVAC pods with side intake louvers & roof skirts.
		podH := msbwtClamp(L.roofEquipH*0.88, 0.22, 0.36)
		podW := L.W * 0.62
		podLen := msbwtClamp(L.D*0.24, 2.2, 4.4)
		for _, pz := range []float64{roofMidZ - L.D*0.20, roofMidZ + L.D*0.18} {
			msbwtAddBox(roofPod, 0, L.roofCrownY+podH*0.42, pz, podW, podH, podLen)
			// Top exhaust fan grilles.
			for _, fz := range []float64{-podLen * 0.26, podLen * 0.26} {
				msbwtAddCylinderY(trim, 0, L.roofCrownY+podH*0.85, pz+fz, podW*0.24, podW*0.24, 0.03, 14, true, true)
			}
			for _, side := range []float64{-1, 1} {
				msbwtAddBox(trim, side*(podW*0.5+0.008), L.roofCrownY+podH*0.42, pz, 0.018, podH*0.52, podLen*0.80)
			}
		}
		// Rooftop radio/CBTC antenna fin near front cab.
		msbwtAddBox(trim, 0, L.roofCrownY+0.11, roofEndZ-0.65, 0.04, 0.20, 0.28)
	}
}

func msbwtBuildPantograph(b *msbwtBuilder, L msbwtLayout, centerZ float64) {
	bogie := b.sub(msbwtSlotBogie)
	steel := b.sub(msbwtSlotSteel)
	roofPod := b.sub(msbwtSlotRoofPod)
	trim := b.sub(msbwtSlotTrim)

	baseY := L.roofCrownY + 0.04
	pantoH := msbwtClamp(L.roofEquipH*0.92, 0.34, 0.52)
	frameW := msbwtClamp(L.W*0.44, 1.0, 1.45)
	frameL := 1.40

	// 4 ceramic roof insulators supporting the pantograph base frame.
	for _, sx := range []float64{-0.46, 0.46} {
		for _, sz := range []float64{-0.42, 0.42} {
			msbwtAddCylinderY(roofPod, sx*frameW, baseY+0.05, centerZ+sz*frameL, 0.065, 0.055, 0.10, 10, true, true)
		}
	}

	// Steel mounting base frame.
	baseFrameY := baseY + 0.11
	msbwtAddBox(bogie, 0, baseFrameY, centerZ-frameL*0.42, frameW, 0.045, 0.06)
	msbwtAddBox(bogie, 0, baseFrameY, centerZ+frameL*0.42, frameW, 0.045, 0.06)
	msbwtAddBox(bogie, -frameW*0.46, baseFrameY, centerZ, 0.06, 0.045, frameL*0.88)
	msbwtAddBox(bogie, frameW*0.46, baseFrameY, centerZ, 0.06, 0.045, frameL*0.88)

	// Articulated diamond / scissor arms rising to collector pan.
	kneeY := baseFrameY + (pantoH-0.14)*0.52
	topY := baseY + pantoH - 0.04
	kneeZ := centerZ - 0.52
	msbwtAddRod(steel, math3d.Vec3{X: -float32(frameW * 0.28), Y: float32(baseFrameY), Z: float32(centerZ + 0.34)},
		math3d.Vec3{X: -float32(frameW * 0.22), Y: float32(kneeY), Z: float32(kneeZ)}, 0.022)
	msbwtAddRod(steel, math3d.Vec3{X: float32(frameW * 0.28), Y: float32(baseFrameY), Z: float32(centerZ + 0.34)},
		math3d.Vec3{X: float32(frameW * 0.22), Y: float32(kneeY), Z: float32(kneeZ)}, 0.022)

	// Upper scissor arms from knee forward to overhead collector pan.
	msbwtAddRod(steel, math3d.Vec3{X: -float32(frameW * 0.22), Y: float32(kneeY), Z: float32(kneeZ)},
		math3d.Vec3{X: -float32(frameW * 0.26), Y: float32(topY), Z: float32(centerZ + 0.06)}, 0.018)
	msbwtAddRod(steel, math3d.Vec3{X: float32(frameW * 0.22), Y: float32(kneeY), Z: float32(kneeZ)},
		math3d.Vec3{X: float32(frameW * 0.26), Y: float32(topY), Z: float32(centerZ + 0.06)}, 0.018)

	// Cross-tie bar at the knee joint.
	msbwtAddCylinderX(steel, 0, kneeY, kneeZ, 0.020, frameW*0.48, 8, true, true)

	// Twin carbon contact collector strips with downturned end horns.
	panW := frameW * 1.08
	for _, dz := range []float64{-0.08, 0.08} {
		msbwtAddBox(trim, 0, topY+0.02, centerZ+0.06+dz, panW, 0.032, 0.042)
		for _, side := range []float64{-1, 1} {
			msbwtAddRod(steel,
				math3d.Vec3{X: float32(side * panW * 0.5), Y: float32(topY + 0.02), Z: float32(centerZ + 0.06 + dz)},
				math3d.Vec3{X: float32(side * (panW*0.5 + 0.14)), Y: float32(topY - 0.05), Z: float32(centerZ + 0.06 + dz)},
				0.014)
		}
	}
}

// =============================================================================
// Geometry Primitives (Clean CCW Winding, Unit Normals, Valid UVs)
// =============================================================================

func msbwtAddQuad(sub *msbwtSubmesh, p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
	n := msbwtNormalize(msbwtCross(e1, e2))

	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions, p0, p1, p2, p3)
	sub.normals = append(sub.normals, n, n, n, n)
	sub.uvs = append(sub.uvs,
		math3d.Vec2{X: u0, Y: v0},
		math3d.Vec2{X: u1, Y: v0},
		math3d.Vec2{X: u1, Y: v1},
		math3d.Vec2{X: u0, Y: v1},
	)
	sub.indices = append(sub.indices, base, base+1, base+2, base, base+2, base+3)
}

func msbwtAddBox(sub *msbwtSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	x0, x1 := float32(cx)-hx, float32(cx)+hx
	y0, y1 := float32(cy)-hy, float32(cy)+hy
	z0, z1 := float32(cz)-hz, float32(cz)+hz

	// +Z front
	msbwtAddQuad(sub, math3d.Vec3{X: x0, Y: y0, Z: z1}, math3d.Vec3{X: x1, Y: y0, Z: z1}, math3d.Vec3{X: x1, Y: y1, Z: z1}, math3d.Vec3{X: x0, Y: y1, Z: z1}, 0, 0, 1, 1)
	// -Z back
	msbwtAddQuad(sub, math3d.Vec3{X: x1, Y: y0, Z: z0}, math3d.Vec3{X: x0, Y: y0, Z: z0}, math3d.Vec3{X: x0, Y: y1, Z: z0}, math3d.Vec3{X: x1, Y: y1, Z: z0}, 0, 0, 1, 1)
	// +X right
	msbwtAddQuad(sub, math3d.Vec3{X: x1, Y: y0, Z: z1}, math3d.Vec3{X: x1, Y: y0, Z: z0}, math3d.Vec3{X: x1, Y: y1, Z: z0}, math3d.Vec3{X: x1, Y: y1, Z: z1}, 0, 0, 1, 1)
	// -X left
	msbwtAddQuad(sub, math3d.Vec3{X: x0, Y: y0, Z: z0}, math3d.Vec3{X: x0, Y: y0, Z: z1}, math3d.Vec3{X: x0, Y: y1, Z: z1}, math3d.Vec3{X: x0, Y: y1, Z: z0}, 0, 0, 1, 1)
	// +Y top
	msbwtAddQuad(sub, math3d.Vec3{X: x0, Y: y1, Z: z1}, math3d.Vec3{X: x1, Y: y1, Z: z1}, math3d.Vec3{X: x1, Y: y1, Z: z0}, math3d.Vec3{X: x0, Y: y1, Z: z0}, 0, 0, 1, 1)
	// -Y bottom
	msbwtAddQuad(sub, math3d.Vec3{X: x0, Y: y0, Z: z0}, math3d.Vec3{X: x1, Y: y0, Z: z0}, math3d.Vec3{X: x1, Y: y0, Z: z1}, math3d.Vec3{X: x0, Y: y0, Z: z1}, 0, 0, 1, 1)
}

func msbwtAddOrientedBox(sub *msbwtSubmesh, center, right, up, fwd math3d.Vec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	rx := msbwtScale(msbwtNormalize(right), float32(sx*0.5))
	ry := msbwtScale(msbwtNormalize(up), float32(sy*0.5))
	rz := msbwtScale(msbwtNormalize(fwd), float32(sz*0.5))

	corner := func(dx, dy, dz float32) math3d.Vec3 {
		return math3d.Vec3{
			X: center.X + rx.X*dx + ry.X*dy + rz.X*dz,
			Y: center.Y + rx.Y*dx + ry.Y*dy + rz.Y*dz,
			Z: center.Z + rx.Z*dx + ry.Z*dy + rz.Z*dz,
		}
	}

	c000 := corner(-1, -1, -1)
	c100 := corner(1, -1, -1)
	c110 := corner(1, 1, -1)
	c010 := corner(-1, 1, -1)
	c001 := corner(-1, -1, 1)
	c101 := corner(1, -1, 1)
	c111 := corner(1, 1, 1)
	c011 := corner(-1, 1, 1)

	msbwtAddQuad(sub, c001, c101, c111, c011, 0, 0, 1, 1)
	msbwtAddQuad(sub, c100, c000, c010, c110, 0, 0, 1, 1)
	msbwtAddQuad(sub, c101, c100, c110, c111, 0, 0, 1, 1)
	msbwtAddQuad(sub, c000, c001, c011, c010, 0, 0, 1, 1)
	msbwtAddQuad(sub, c011, c111, c110, c010, 0, 0, 1, 1)
	msbwtAddQuad(sub, c000, c100, c101, c001, 0, 0, 1, 1)
}

func msbwtAddRod(sub *msbwtSubmesh, a, b math3d.Vec3, radius float64) {
	diff := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	length := math.Sqrt(float64(diff.X*diff.X + diff.Y*diff.Y + diff.Z*diff.Z))
	if length < 1e-5 {
		return
	}
	fwd := msbwtNormalize(diff)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(fwd.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	right := msbwtNormalize(msbwtCross(ref, fwd))
	up := msbwtNormalize(msbwtCross(fwd, right))
	mid := math3d.Vec3{X: (a.X + b.X) * 0.5, Y: (a.Y + b.Y) * 0.5, Z: (a.Z + b.Z) * 0.5}
	msbwtAddOrientedBox(sub, mid, right, up, fwd, radius*2.0, radius*2.0, length)
}

func msbwtAddCylinderY(sub *msbwtSubmesh, cx, cy, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 6 || h <= 1e-6 {
		return
	}
	y0 := cy - h*0.5
	y1 := cy + h*0.5

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := math3d.Vec3{X: float32(cx + rBot*c0), Y: float32(y0), Z: float32(cz + rBot*s0)}
		p10 := math3d.Vec3{X: float32(cx + rBot*c1), Y: float32(y0), Z: float32(cz + rBot*s1)}
		p11 := math3d.Vec3{X: float32(cx + rTop*c1), Y: float32(y1), Z: float32(cz + rTop*s1)}
		p01 := math3d.Vec3{X: float32(cx + rTop*c0), Y: float32(y1), Z: float32(cz + rTop*s0)}

		// Outward winding when sweeping +angle in XZ (cos, sin) means p00 -> p01 -> p11 -> p10.
		msbwtAddQuad(sub, p00, p01, p11, p10, float32(i)/float32(segs), 0, float32(i+1)/float32(segs), 1)
	}

	if capTop && rTop > 1e-6 {
		center := uint32(len(sub.positions))
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + rTop*c), Y: float32(y1), Z: float32(cz + rTop*s)})
			sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sub.indices = append(sub.indices, center, center+1+uint32(next), center+1+uint32(i))
		}
	}

	if capBot && rBot > 1e-6 {
		center := uint32(len(sub.positions))
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + rBot*c), Y: float32(y0), Z: float32(cz + rBot*s)})
			sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sub.indices = append(sub.indices, center, center+1+uint32(i), center+1+uint32(next))
		}
	}
}

func msbwtAddCylinderX(sub *msbwtSubmesh, cx, cy, cz, r, length float64, segs int, capL, capR bool) {
	if segs < 6 || length <= 1e-6 || r <= 1e-6 {
		return
	}
	x0 := cx - length*0.5
	x1 := cx + length*0.5

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := math3d.Vec3{X: float32(x0), Y: float32(cy + r*c0), Z: float32(cz + r*s0)}
		p01 := math3d.Vec3{X: float32(x0), Y: float32(cy + r*c1), Z: float32(cz + r*s1)}
		p11 := math3d.Vec3{X: float32(x1), Y: float32(cy + r*c1), Z: float32(cz + r*s1)}
		p10 := math3d.Vec3{X: float32(x1), Y: float32(cy + r*c0), Z: float32(cz + r*s0)}

		msbwtAddQuad(sub, p00, p10, p11, p01, float32(i)/float32(segs), 0, float32(i+1)/float32(segs), 1)
	}

	if capR {
		center := uint32(len(sub.positions))
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 1, Y: 0, Z: 0})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(x1), Y: float32(cy + r*c), Z: float32(cz + r*s)})
			sub.normals = append(sub.normals, math3d.Vec3{X: 1, Y: 0, Z: 0})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sub.indices = append(sub.indices, center, center+1+uint32(i), center+1+uint32(next))
		}
	}

	if capL {
		center := uint32(len(sub.positions))
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)})
		sub.normals = append(sub.normals, math3d.Vec3{X: -1, Y: 0, Z: 0})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(x0), Y: float32(cy + r*c), Z: float32(cz + r*s)})
			sub.normals = append(sub.normals, math3d.Vec3{X: -1, Y: 0, Z: 0})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sub.indices = append(sub.indices, center, center+1+uint32(next), center+1+uint32(i))
		}
	}
}

func msbwtAddCylinderZ(sub *msbwtSubmesh, cx, cy, cz, r, length float64, segs int, capBack, capFront bool) {
	if segs < 6 || length <= 1e-6 || r <= 1e-6 {
		return
	}
	z0 := cz - length*0.5
	z1 := cz + length*0.5

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := math3d.Vec3{X: float32(cx + r*c0), Y: float32(cy + r*s0), Z: float32(z0)}
		p01 := math3d.Vec3{X: float32(cx + r*c1), Y: float32(cy + r*s1), Z: float32(z0)}
		p11 := math3d.Vec3{X: float32(cx + r*c1), Y: float32(cy + r*s1), Z: float32(z1)}
		p10 := math3d.Vec3{X: float32(cx + r*c0), Y: float32(cy + r*s0), Z: float32(z1)}

		msbwtAddQuad(sub, p00, p01, p11, p10, float32(i)/float32(segs), 0, float32(i+1)/float32(segs), 1)
	}

	if capFront {
		center := uint32(len(sub.positions))
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + r*c), Y: float32(cy + r*s), Z: float32(z1)})
			sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sub.indices = append(sub.indices, center, center+1+uint32(i), center+1+uint32(next))
		}
	}

	if capBack {
		center := uint32(len(sub.positions))
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 0, Z: -1})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx + r*c), Y: float32(cy + r*s), Z: float32(z0)})
			sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 0, Z: -1})
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sub.indices = append(sub.indices, center, center+1+uint32(next), center+1+uint32(i))
		}
	}
}

func msbwtAddPrismZ(sub *msbwtSubmesh, z0, z1 float64, arch [][2]float64) {
	if len(arch) < 3 || z1 <= z0+1e-6 {
		return
	}
	// Extrude curved arch top + flat underside connecting arch[len-1] back to arch[0].
	for i := 0; i < len(arch)-1; i++ {
		p0 := math3d.Vec3{X: float32(arch[i][0]), Y: float32(arch[i][1]), Z: float32(z0)}
		p1 := math3d.Vec3{X: float32(arch[i+1][0]), Y: float32(arch[i+1][1]), Z: float32(z0)}
		p2 := math3d.Vec3{X: float32(arch[i+1][0]), Y: float32(arch[i+1][1]), Z: float32(z1)}
		p3 := math3d.Vec3{X: float32(arch[i][0]), Y: float32(arch[i][1]), Z: float32(z1)}
		// Arch sweeps left (-X) to right (+X), so outward +Y normal needs p0 -> p3 -> p2 -> p1.
		msbwtAddQuad(sub, p0, p3, p2, p1, 0, 0, 1, 1)
	}

	// Flat underside closing the roof ceiling.
	last := arch[len(arch)-1]
	first := arch[0]
	msbwtAddQuad(sub,
		math3d.Vec3{X: float32(first[0]), Y: float32(first[1]), Z: float32(z0)},
		math3d.Vec3{X: float32(last[0]), Y: float32(last[1]), Z: float32(z0)},
		math3d.Vec3{X: float32(last[0]), Y: float32(last[1]), Z: float32(z1)},
		math3d.Vec3{X: float32(first[0]), Y: float32(first[1]), Z: float32(z1)},
		0, 0, 1, 1,
	)

	// Front (+Z) and rear (-Z) arch caps using triangle fan from base midpoint.
	midX := (first[0] + last[0]) * 0.5
	midY := (first[1] + last[1]) * 0.5

	// Front cap (+Z)
	fCenter := uint32(len(sub.positions))
	sub.positions = append(sub.positions, math3d.Vec3{X: float32(midX), Y: float32(midY), Z: float32(z1)})
	sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
	sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0})
	for i, pt := range arch {
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(pt[0]), Y: float32(pt[1]), Z: float32(z1)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(i) / float32(len(arch)-1), Y: 1})
	}
	for i := 0; i < len(arch)-1; i++ {
		sub.indices = append(sub.indices, fCenter, fCenter+1+uint32(i+1), fCenter+1+uint32(i))
	}

	// Rear cap (-Z)
	rCenter := uint32(len(sub.positions))
	sub.positions = append(sub.positions, math3d.Vec3{X: float32(midX), Y: float32(midY), Z: float32(z0)})
	sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 0, Z: -1})
	sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0})
	for i, pt := range arch {
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(pt[0]), Y: float32(pt[1]), Z: float32(z0)})
		sub.normals = append(sub.normals, math3d.Vec3{X: 0, Y: 0, Z: -1})
		sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(i) / float32(len(arch)-1), Y: 1})
	}
	for i := 0; i < len(arch)-1; i++ {
		sub.indices = append(sub.indices, rCenter, rCenter+1+uint32(i), rCenter+1+uint32(i+1))
	}
}

// =============================================================================
// Utilities & Deterministic PRNG
// =============================================================================

type msbwtRNG struct {
	state uint64
}

func msbwtNewRNG(seed int64) *msbwtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msbwtRNG{state: s}
}

func (r *msbwtRNG) Next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *msbwtRNG) Float() float64 {
	return float64(r.Next()>>11) / float64(uint64(1)<<53)
}

func (r *msbwtRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.Next() % uint64(n))
}

func msbwtCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func msbwtNormalize(v math3d.Vec3) math3d.Vec3 {
	mag := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if mag < 1e-9 || math.IsNaN(mag) || math.IsInf(mag, 0) {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / mag)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func msbwtScale(v math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: v.X * s, Y: v.Y * s, Z: v.Z * s}
}

func msbwtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func msbwtSign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func msbwtMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func msbwtSRGBToLinear(c uint8) float64 {
	s := float64(c) / 255.0
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

func msbwtHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		msbwtSRGBToLinear(r),
		msbwtSRGBToLinear(g),
		msbwtSRGBToLinear(b),
	}
}

func msbwtCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func msbwtCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{
		msbwtCleanFloat(v[0]),
		msbwtCleanFloat(v[1]),
		msbwtCleanFloat(v[2]),
	}
}

func msbwtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsubwaytrain-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
