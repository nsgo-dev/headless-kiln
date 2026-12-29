package meshbo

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mbxtkDefaultStyle  = "moving"
	mbxtkDefaultWidth  = 2.5
	mbxtkDefaultDepth  = 8.2
	mbxtkDefaultHeight = 3.45
	mbxtkDefaultSeed   = int64(1)
)

var MeshboxtruckCommand = &clikit.Command{
	Name:    "meshboxtruck",
	Summary: "Generate procedural commercial moving box truck, refrigerated reefer truck, and armored cash-transport truck GLBs",
	Define:  mbxtkDefine,
}

type mbxtkOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   bool
	Lit    bool
	Seed   int64
}

type mbxtkReport struct {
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

type mbxtkResult struct {
	clikit.Result
	mbxtkReport
}

func mbxtkDefaultOptions() mbxtkOptions {
	return mbxtkOptions{
		Style:  mbxtkDefaultStyle,
		Width:  mbxtkDefaultWidth,
		Depth:  mbxtkDefaultDepth,
		Height: mbxtkDefaultHeight,
		Open:   false,
		Lit:    false,
		Seed:   mbxtkDefaultSeed,
	}
}

func mbxtkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mbxtkDefaultOptions()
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
	fs.StringVar(&style, "style", defaults.Style, "box truck `style`: moving, reefer, or armored")
	fs.Float64Var(&width, "width", defaults.Width, "overall truck body `width` in meters (1.8..3.6)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall truck `length` along Z in meters (4.8..12.0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall truck `height` in meters (2.4..4.6)")
	clikit.OpenSwitchVar(fs, &open, "open", defaults.Open, "open `fraction`, 0 or 1: open rear cargo doors, deploy hydraulic liftgate/ramp, and populate interior cargo")
	fs.BoolVar(&lit, "lit", defaults.Lit, "enable emissive headlights, taillights, and roof clearance markers")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for cargo arrangement and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh boxtruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh boxtruck needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mbxtkValidStyle(styleNorm) {
			return clikit.Usagef("-style must be moving, reefer, or armored, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 1.8 || width > 3.6 {
			return clikit.Usagef("-width must be in [1.8, 3.6], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 4.8 || depth > 12.0 {
			return clikit.Usagef("-depth must be in [4.8, 12.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 2.4 || height > 4.6 {
			return clikit.Usagef("-height must be in [2.4, 4.6], got %v", height)
		}

		opts := mbxtkOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mbxtkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbxtkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshboxtruck"},
			mbxtkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2fm, depth=%.2fm, height=%.2fm, open=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mbxtkValidStyle(s string) bool {
	switch s {
	case "moving", "reefer", "armored":
		return true
	default:
		return false
	}
}

// =============================================================================
// Materials & Builder State
// =============================================================================

type mbxtkSlot int

const (
	mbxtkSlotCabPaint mbxtkSlot = iota
	mbxtkSlotBoxBody
	mbxtkSlotLivery
	mbxtkSlotChassis
	mbxtkSlotMetal
	mbxtkSlotRubber
	mbxtkSlotGlass
	mbxtkSlotCargoWood
	mbxtkSlotCargoBox
	mbxtkSlotHeadlight
	mbxtkSlotAmberLight
	mbxtkSlotTailLight
	mbxtkSlotCount
)

type mbxtkMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  [3]float64
}

func mbxtkPaletteForStyle(style string, lit bool) [mbxtkSlotCount]mbxtkMatSpec {
	headCol := mbxtkHexLinear(0xf2, 0xf0, 0xe4)
	amberCol := mbxtkHexLinear(0xe8, 0x8a, 0x16)
	tailCol := mbxtkHexLinear(0xc8, 0x1c, 0x1c)

	var headEm, amberEm, tailEm [3]float64
	if lit {
		headEm = [3]float64{headCol[0] * 2.8, headCol[1] * 2.7, headCol[2] * 2.4}
		amberEm = [3]float64{amberCol[0] * 2.4, amberCol[1] * 1.9, amberCol[2] * 0.5}
		tailEm = [3]float64{tailCol[0] * 2.6, tailCol[1] * 0.35, tailCol[2] * 0.25}
	}

	switch style {
	case "reefer":
		return [mbxtkSlotCount]mbxtkMatSpec{
			mbxtkSlotCabPaint:   {name: "boxtruck_reefer_cab_white", color: mbxtkHexLinear(0xf0, 0xf4, 0xf8), roughness: 0.24, metallic: 0.12},
			mbxtkSlotBoxBody:    {name: "boxtruck_reefer_insulated_frp", color: mbxtkHexLinear(0xe8, 0xee, 0xf4), roughness: 0.30, metallic: 0.06},
			mbxtkSlotLivery:     {name: "boxtruck_reefer_cold_cyan", color: mbxtkHexLinear(0x16, 0x7a, 0xc4), roughness: 0.32, metallic: 0.14},
			mbxtkSlotChassis:    {name: "boxtruck_chassis_steel", color: mbxtkHexLinear(0x1f, 0x24, 0x2a), roughness: 0.54, metallic: 0.68},
			mbxtkSlotMetal:      {name: "boxtruck_stainless_steel", color: mbxtkHexLinear(0xb8, 0xc0, 0xc8), roughness: 0.28, metallic: 0.88},
			mbxtkSlotRubber:     {name: "boxtruck_tire_rubber", color: mbxtkHexLinear(0x18, 0x1a, 0x1d), roughness: 0.88, metallic: 0.02},
			mbxtkSlotGlass:      {name: "boxtruck_tinted_glass", color: mbxtkHexLinear(0x1a, 0x2b, 0x3a), roughness: 0.08, metallic: 0.18},
			mbxtkSlotCargoWood:  {name: "boxtruck_pallet_wood", color: mbxtkHexLinear(0x9a, 0x74, 0x48), roughness: 0.82, metallic: 0.02},
			mbxtkSlotCargoBox:   {name: "boxtruck_insulated_tote", color: mbxtkHexLinear(0x3a, 0x74, 0xa8), roughness: 0.44, metallic: 0.04},
			mbxtkSlotHeadlight:  {name: "boxtruck_headlight_lens", color: headCol, roughness: 0.14, metallic: 0.10, emissive: headEm},
			mbxtkSlotAmberLight: {name: "boxtruck_amber_marker", color: amberCol, roughness: 0.20, metallic: 0.06, emissive: amberEm},
			mbxtkSlotTailLight:  {name: "boxtruck_taillight_lens", color: tailCol, roughness: 0.18, metallic: 0.06, emissive: tailEm},
		}
	case "armored":
		return [mbxtkSlotCount]mbxtkMatSpec{
			mbxtkSlotCabPaint:   {name: "boxtruck_armored_navy_plate", color: mbxtkHexLinear(0x23, 0x30, 0x42), roughness: 0.42, metallic: 0.46},
			mbxtkSlotBoxBody:    {name: "boxtruck_armored_vault_slate", color: mbxtkHexLinear(0x2d, 0x39, 0x49), roughness: 0.46, metallic: 0.56},
			mbxtkSlotLivery:     {name: "boxtruck_armored_bank_gold", color: mbxtkHexLinear(0xc4, 0x94, 0x2c), roughness: 0.34, metallic: 0.72},
			mbxtkSlotChassis:    {name: "boxtruck_armored_heavy_steel", color: mbxtkHexLinear(0x18, 0x1b, 0x20), roughness: 0.56, metallic: 0.76},
			mbxtkSlotMetal:      {name: "boxtruck_armored_rivet_steel", color: mbxtkHexLinear(0x92, 0x9a, 0xa4), roughness: 0.34, metallic: 0.88},
			mbxtkSlotRubber:     {name: "boxtruck_heavy_tire_rubber", color: mbxtkHexLinear(0x16, 0x17, 0x1a), roughness: 0.90, metallic: 0.02},
			mbxtkSlotGlass:      {name: "boxtruck_ballistic_glass", color: mbxtkHexLinear(0x14, 0x22, 0x2e), roughness: 0.06, metallic: 0.24},
			mbxtkSlotCargoWood:  {name: "boxtruck_vault_pallet_wood", color: mbxtkHexLinear(0x6e, 0x52, 0x36), roughness: 0.82, metallic: 0.02},
			mbxtkSlotCargoBox:   {name: "boxtruck_cash_lockbox", color: mbxtkHexLinear(0x4b, 0x54, 0x60), roughness: 0.38, metallic: 0.74},
			mbxtkSlotHeadlight:  {name: "boxtruck_headlight_lens", color: headCol, roughness: 0.14, metallic: 0.10, emissive: headEm},
			mbxtkSlotAmberLight: {name: "boxtruck_amber_strobe", color: amberCol, roughness: 0.18, metallic: 0.08, emissive: amberEm},
			mbxtkSlotTailLight:  {name: "boxtruck_taillight_lens", color: tailCol, roughness: 0.18, metallic: 0.06, emissive: tailEm},
		}
	default: // moving
		return [mbxtkSlotCount]mbxtkMatSpec{
			mbxtkSlotCabPaint:   {name: "boxtruck_moving_cab_white", color: mbxtkHexLinear(0xec, 0xef, 0xf2), roughness: 0.26, metallic: 0.14},
			mbxtkSlotBoxBody:    {name: "boxtruck_ribbed_aluminum", color: mbxtkHexLinear(0xd0, 0xd5, 0xdc), roughness: 0.36, metallic: 0.62},
			mbxtkSlotLivery:     {name: "boxtruck_moving_livery_orange", color: mbxtkHexLinear(0xd8, 0x52, 0x1c), roughness: 0.34, metallic: 0.10},
			mbxtkSlotChassis:    {name: "boxtruck_chassis_steel", color: mbxtkHexLinear(0x1e, 0x22, 0x28), roughness: 0.54, metallic: 0.68},
			mbxtkSlotMetal:      {name: "boxtruck_brushed_steel", color: mbxtkHexLinear(0xae, 0xb6, 0xbe), roughness: 0.30, metallic: 0.86},
			mbxtkSlotRubber:     {name: "boxtruck_tire_rubber", color: mbxtkHexLinear(0x18, 0x19, 0x1c), roughness: 0.88, metallic: 0.02},
			mbxtkSlotGlass:      {name: "boxtruck_tinted_windshield", color: mbxtkHexLinear(0x1c, 0x2c, 0x3b), roughness: 0.08, metallic: 0.18},
			mbxtkSlotCargoWood:  {name: "boxtruck_cargo_pallet_wood", color: mbxtkHexLinear(0x9c, 0x72, 0x46), roughness: 0.82, metallic: 0.02},
			mbxtkSlotCargoBox:   {name: "boxtruck_cardboard_carton", color: mbxtkHexLinear(0xb6, 0x8b, 0x5c), roughness: 0.88, metallic: 0.02},
			mbxtkSlotHeadlight:  {name: "boxtruck_headlight_lens", color: headCol, roughness: 0.14, metallic: 0.10, emissive: headEm},
			mbxtkSlotAmberLight: {name: "boxtruck_amber_marker", color: amberCol, roughness: 0.20, metallic: 0.06, emissive: amberEm},
			mbxtkSlotTailLight:  {name: "boxtruck_taillight_lens", color: tailCol, roughness: 0.18, metallic: 0.06, emissive: tailEm},
		}
	}
}

type mbxtkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mbxtkBuilder struct {
	subs [mbxtkSlotCount]mbxtkSubmesh
	rng  *mbxtkRNG
}

func mbxtkNewBuilder(seed int64) *mbxtkBuilder {
	return &mbxtkBuilder{
		rng: mbxtkNewRNG(seed),
	}
}

func (b *mbxtkBuilder) sub(slot mbxtkSlot) *mbxtkSubmesh {
	return &b.subs[slot]
}

// =============================================================================
// Shared Truck Layout Parameters
// =============================================================================

type mbxtkLayout struct {
	w          float64 // overall cargo box width
	d          float64 // overall truck length along Z
	h          float64 // overall truck height
	zFront     float64 // +D/2 (cab nose)
	zRear      float64 // -D/2 (cargo box rear)
	wheelR     float64 // tire outer radius
	wheelW     float64 // single tire width
	zFrontAxle float64 // front axle Z
	zRearAxle  float64 // rear dually axle Z
	railY      float64 // chassis frame rail top Y
	deckY      float64 // cargo box floor bottom Y
	cabW       float64 // cab width
	cabL       float64 // cab length
	cabBackZ   float64 // cab rear wall Z
	cabRoofY   float64 // cab roof top Y
	boxFrontZ  float64 // cargo box front bulkhead Z
	boxRearZ   float64 // cargo box rear frame Z
	boxTopY    float64 // cargo box roof top Y
	wallT      float64 // cargo wall thickness
	floorT     float64 // cargo floor thickness
}

func mbxtkComputeLayout(opts mbxtkOptions) mbxtkLayout {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	zFront := D * 0.5
	zRear := -D * 0.5

	wheelR := mbxtkClamp(H*0.142, 0.36, 0.52)
	wheelW := mbxtkClamp(W*0.105, 0.22, 0.34)

	cabL := mbxtkClamp(D*0.23, 1.55, 2.35)
	if opts.Style == "armored" {
		cabL = mbxtkClamp(D*0.26, 1.70, 2.55)
	}
	cabW := W * 0.92
	if opts.Style == "armored" {
		cabW = W * 0.95
	}

	cabBackZ := zFront - cabL
	boxGap := 0.10
	if opts.Style == "armored" {
		boxGap = 0.04
	}
	boxFrontZ := cabBackZ - boxGap
	boxRearZ := zRear

	zFrontAxle := zFront - cabL*0.44
	boxLen := boxFrontZ - boxRearZ
	zRearAxle := boxRearZ + boxLen*0.30

	railY := wheelR*1.48 + 0.14
	deckY := railY + 0.12
	if deckY < wheelR*2.0+0.12 {
		deckY = wheelR*2.0 + 0.12
	}

	cabRoofY := mbxtkClamp(H*0.76, deckY+1.25, H-0.45)
	if opts.Style == "armored" {
		cabRoofY = mbxtkClamp(H*0.84, deckY+1.35, H-0.24)
	}

	wallT := 0.08
	if opts.Style == "reefer" {
		wallT = 0.11
	} else if opts.Style == "armored" {
		wallT = 0.12
	}

	return mbxtkLayout{
		w:          W,
		d:          D,
		h:          H,
		zFront:     zFront,
		zRear:      zRear,
		wheelR:     wheelR,
		wheelW:     wheelW,
		zFrontAxle: zFrontAxle,
		zRearAxle:  zRearAxle,
		railY:      railY,
		deckY:      deckY,
		cabW:       cabW,
		cabL:       cabL,
		cabBackZ:   cabBackZ,
		cabRoofY:   cabRoofY,
		boxFrontZ:  boxFrontZ,
		boxRearZ:   boxRearZ,
		boxTopY:    H,
		wallT:      wallT,
		floorT:     0.10,
	}
}

// =============================================================================
// Top-Level Build & Export
// =============================================================================

func mbxtkBuild(opts mbxtkOptions) (*scenemodel.Built, mbxtkReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if !mbxtkValidStyle(style) {
		return nil, mbxtkReport{}, fmt.Errorf("gen mesh boxtruck: unsupported style %q", opts.Style)
	}
	if opts.Width <= 0 || opts.Depth <= 0 || opts.Height <= 0 {
		return nil, mbxtkReport{}, fmt.Errorf("gen mesh boxtruck: dimensions must be > 0")
	}

	opts.Style = style
	b := mbxtkNewBuilder(opts.Seed)
	lay := mbxtkComputeLayout(opts)

	// 1. Shared chassis, axles, wheels, fuel tank, exhaust, under-ride bumper.
	mbxtkBuildChassis(b, lay, opts)

	// 2. Cab-over-engine front cab (with style-specific nose/visor/bumper).
	mbxtkBuildCab(b, lay, opts)

	// 3. Cargo box shell & style-specific exterior trim, condenser, armor, doors, liftgate.
	mbxtkBuildCargoBox(b, lay, opts)

	switch style {
	case "reefer":
		mbxtkBuildReeferDetails(b, lay, opts)
	case "armored":
		mbxtkBuildArmoredDetails(b, lay, opts)
	default: // moving
		mbxtkBuildMovingDetails(b, lay, opts)
	}

	// 4. Populate interior cargo bay when open.
	if opts.Open {
		mbxtkBuildInteriorCargo(b, lay, opts)
	}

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

	palette := mbxtkPaletteForStyle(style, opts.Lit)
	var parts []scenemodel.Part
	var matNames []string
	for i := mbxtkSlot(0); i < mbxtkSlotCount; i++ {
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
			Emissive:  math3d.Vec3{X: float32(spec.emissive[0]), Y: float32(spec.emissive[1]), Z: float32(spec.emissive[2])},
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("boxtruck")
	if err := root.AddChild(node); err != nil {
		return nil, mbxtkReport{}, fmt.Errorf("gen mesh boxtruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"boxtruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "boxtruck",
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

	rep := mbxtkReport{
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
		BoundsMin: mbxtkCleanVec3(bMin),
		BoundsMax: mbxtkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mbxtkWriteGLB(outPath string, opts mbxtkOptions) (mbxtkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mbxtkReport{}, errors.New("gen mesh boxtruck: output path is required")
	}
	built, rep, err := mbxtkBuild(opts)
	if err != nil {
		return mbxtkReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mbxtkReport{}, fmt.Errorf("gen mesh boxtruck: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mbxtkReport{}, fmt.Errorf("gen mesh boxtruck: mkdir: %w", err)
	}
	if err := mbxtkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mbxtkReport{}, fmt.Errorf("gen mesh boxtruck: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// 1. Chassis, Running Gear, Wheels, Fuel Tank, Exhaust & Under-Ride Guard
// =============================================================================

func mbxtkBuildChassis(b *mbxtkBuilder, lay mbxtkLayout, opts mbxtkOptions) {
	chassis := b.sub(mbxtkSlotChassis)
	metal := b.sub(mbxtkSlotMetal)
	rubber := b.sub(mbxtkSlotRubber)

	railSpacing := lay.w * 0.34
	railH := 0.20
	railW := 0.10
	railCenterY := lay.railY - railH*0.5
	railZ0 := lay.zRear + 0.16
	railZ1 := lay.zFront - 0.18
	railLen := railZ1 - railZ0
	railMidZ := (railZ0 + railZ1) * 0.5

	// Twin longitudinal C-channel steel frame rails.
	for _, side := range []float64{-1, 1} {
		mbxtkAddBox(chassis, side*railSpacing, railCenterY, railMidZ, railW, railH, railLen)
	}

	// Crossmembers along the frame.
	nCross := 6
	for i := 0; i < nCross; i++ {
		t := float64(i) / float64(nCross-1)
		cz := railZ0 + 0.25 + t*(railLen-0.50)
		mbxtkAddBox(chassis, 0, railCenterY, cz, railSpacing*2-railW, railH*0.65, 0.12)
	}

	// Deck support I-beam outriggers under cargo box.
	boxLen := lay.boxFrontZ - lay.boxRearZ
	nOutriggers := 7
	for i := 0; i < nOutriggers; i++ {
		t := float64(i) / float64(nOutriggers-1)
		cz := lay.boxRearZ + 0.22 + t*(boxLen-0.44)
		mbxtkAddBox(chassis, 0, lay.deckY-0.06, cz, lay.w*0.92, 0.10, 0.09)
	}

	// Front and rear axles + differential housing.
	frontTrackHalf := lay.cabW*0.5 - lay.wheelW*0.48
	rearOuterHalf := lay.w*0.5 - lay.wheelW*0.52

	// Front axle beam.
	mbxtkAddCylinderAxis(chassis,
		mbxtkV(-frontTrackHalf, lay.wheelR, lay.zFrontAxle),
		mbxtkV(frontTrackHalf, lay.wheelR, lay.zFrontAxle),
		0.065, 0.065, 12, true, true)

	// Rear axle tube + central differential pumpkin.
	mbxtkAddCylinderAxis(chassis,
		mbxtkV(-rearOuterHalf, lay.wheelR, lay.zRearAxle),
		mbxtkV(rearOuterHalf, lay.wheelR, lay.zRearAxle),
		0.08, 0.08, 12, true, true)
	mbxtkAddBox(chassis, 0, lay.wheelR, lay.zRearAxle, 0.34, 0.30, 0.32)

	// Driveshaft from cab engine bay to rear differential.
	mbxtkAddCylinderAxis(chassis,
		mbxtkV(0, lay.wheelR+0.12, lay.zFrontAxle-0.25),
		mbxtkV(0, lay.wheelR+0.02, lay.zRearAxle+0.16),
		0.048, 0.048, 10, true, true)

	// Leaf spring packs at rear axle.
	for _, side := range []float64{-1, 1} {
		sx := side * railSpacing
		mbxtkAddBox(chassis, sx, lay.wheelR+0.12, lay.zRearAxle, 0.09, 0.10, lay.wheelR*2.2)
		mbxtkAddBox(chassis, sx, lay.wheelR+0.10, lay.zFrontAxle, 0.08, 0.08, lay.wheelR*1.6)
	}

	// Front wheels (single commercial tires).
	for _, side := range []float64{-1, 1} {
		mbxtkAddWheel(rubber, metal, chassis, side*frontTrackHalf, lay.wheelR, lay.zFrontAxle, lay.wheelR, lay.wheelW, side > 0)
	}

	// Rear wheels (dually pairs on each side).
	dualGap := lay.wheelW * 1.06
	for _, side := range []float64{-1, 1} {
		outerX := side * rearOuterHalf
		innerX := side * (rearOuterHalf - dualGap)
		mbxtkAddWheel(rubber, metal, chassis, outerX, lay.wheelR, lay.zRearAxle, lay.wheelR, lay.wheelW*0.92, side > 0)
		mbxtkAddWheel(rubber, metal, chassis, innerX, lay.wheelR, lay.zRearAxle, lay.wheelR, lay.wheelW*0.92, side > 0)

		// Rear dual mudflaps behind rear tires.
		flapX := (outerX + innerX) * 0.5
		flapZ := lay.zRearAxle - lay.wheelR - 0.16
		flapH := lay.wheelR * 1.15
		flapW := lay.wheelW*2.05 + 0.04
		mbxtkAddBox(rubber, flapX, lay.wheelR*0.72, flapZ, flapW, flapH, 0.028)
		mbxtkAddBox(chassis, flapX, lay.wheelR*0.72+flapH*0.5, flapZ, flapW+0.04, 0.045, 0.05)

		// Front mudflap behind front tire.
		fFlapZ := lay.zFrontAxle - lay.wheelR - 0.10
		mbxtkAddBox(rubber, side*frontTrackHalf, lay.wheelR*0.64, fFlapZ, lay.wheelW*1.08, lay.wheelR*0.95, 0.024)
	}

	// Side-mounted cylindrical aluminum fuel tank (left side) between axles.
	midAxleZ := (lay.zFrontAxle + lay.zRearAxle) * 0.52
	tankLen := mbxtkClamp((lay.zFrontAxle-lay.zRearAxle)*0.34, 0.75, 1.45)
	tankR := mbxtkClamp(lay.wheelR*0.44, 0.18, 0.25)
	tankX := -(railSpacing + tankR + 0.06)
	tankY := lay.railY - tankR - 0.04
	mbxtkAddCylinderAxis(metal,
		mbxtkV(tankX, tankY, midAxleZ-tankLen*0.5),
		mbxtkV(tankX, tankY, midAxleZ+tankLen*0.5),
		tankR, tankR, 14, true, true)
	// Fuel tank mounting straps.
	for _, dz := range []float64{-tankLen * 0.30, tankLen * 0.30} {
		mbxtkAddCylinderAxis(chassis,
			mbxtkV(tankX, tankY, midAxleZ+dz-0.03),
			mbxtkV(tankX, tankY, midAxleZ+dz+0.03),
			tankR+0.015, tankR+0.015, 14, false, false)
	}
	// Filler neck cap.
	mbxtkAddCylinderAxis(chassis,
		mbxtkV(tankX, tankY+tankR*0.8, midAxleZ+tankLen*0.25),
		mbxtkV(tankX, tankY+tankR+0.07, midAxleZ+tankLen*0.25),
		0.045, 0.045, 10, true, true)

	// Right-side battery box / DEF tank & exhaust muffler assembly.
	battX := railSpacing + 0.24
	mbxtkAddBox(chassis, battX, lay.railY-0.22, midAxleZ+0.25, 0.38, 0.32, 0.62)
	mbxtkAddBox(metal, battX+0.02, lay.railY-0.22, midAxleZ-0.42, 0.30, 0.26, 0.54)
	// Exhaust tailpipe exiting under chassis.
	mbxtkAddCylinderAxis(metal,
		mbxtkV(battX, lay.railY-0.26, midAxleZ-0.68),
		mbxtkV(battX+0.12, lay.railY-0.28, lay.zRearAxle+lay.wheelR+0.22),
		0.045, 0.045, 10, true, true)

	// Rear DOT under-ride bumper guard (ICC bar).
	if opts.Style != "armored" {
		guardZ := lay.boxRearZ + 0.06
		guardY := lay.wheelR * 0.82
		guardW := lay.w * 0.88
		mbxtkAddBox(chassis, 0, guardY, guardZ, guardW, 0.11, 0.09)
		for _, side := range []float64{-1, 1} {
			mbxtkAddBox(chassis, side*railSpacing, (guardY+lay.deckY)*0.5, guardZ+0.06, 0.08, lay.deckY-guardY, 0.08)
		}
	}
}

// =============================================================================
// 2. Cab-Over-Engine (COE) Front Cab
// =============================================================================

func mbxtkBuildCab(b *mbxtkBuilder, lay mbxtkLayout, opts mbxtkOptions) {
	cabPaint := b.sub(mbxtkSlotCabPaint)
	chassis := b.sub(mbxtkSlotChassis)
	metal := b.sub(mbxtkSlotMetal)
	rubber := b.sub(mbxtkSlotRubber)
	glass := b.sub(mbxtkSlotGlass)
	livery := b.sub(mbxtkSlotLivery)
	headlight := b.sub(mbxtkSlotHeadlight)
	amber := b.sub(mbxtkSlotAmberLight)

	cabFloorY := lay.wheelR*1.22 + 0.14
	cabTopY := lay.cabRoofY
	cabH := cabTopY - cabFloorY
	cabMidZ := (lay.cabBackZ + lay.zFront) * 0.5
	halfCabW := lay.cabW * 0.5

	// Main cab-over profile in YZ plane (sloped aerodynamic front forehead).
	noseSlopeY := cabFloorY + cabH*0.50
	foreheadBack := 0.22
	if opts.Style == "armored" {
		foreheadBack = 0.16
	}
	profileYZ := [][2]float64{
		{cabFloorY, lay.cabBackZ},
		{cabFloorY, lay.zFront - 0.04},
		{noseSlopeY, lay.zFront},
		{cabTopY - 0.08, lay.zFront - foreheadBack},
		{cabTopY, lay.zFront - foreheadBack - 0.14},
		{cabTopY, lay.cabBackZ},
	}
	mbxtkAddPrismX(cabPaint, -halfCabW, halfCabW, profileYZ)

	// Cab lower skirt / wheel arch trim around front tires.
	for _, side := range []float64{-1, 1} {
		archX := side * (halfCabW + 0.015)
		// Front & rear fender lips framing the front wheel well.
		mbxtkAddBox(chassis, archX, lay.wheelR*1.05, lay.zFrontAxle+lay.wheelR+0.12, 0.06, lay.wheelR*0.85, 0.16)
		mbxtkAddBox(chassis, archX, lay.wheelR*1.05, lay.zFrontAxle-lay.wheelR-0.12, 0.06, lay.wheelR*0.85, 0.16)
		mbxtkAddBox(chassis, archX, lay.wheelR*2.04, lay.zFrontAxle, 0.07, 0.08, lay.wheelR*2.15)
		// Entry step recess behind front wheel.
		mbxtkAddBox(metal, side*(halfCabW-0.02), cabFloorY-0.14, lay.zFrontAxle-lay.wheelR-0.24, 0.18, 0.05, 0.40)
	}

	// Front bumper assembly.
	bumperY := cabFloorY - 0.08
	bumperH := 0.28
	bumperZ := lay.zFront + 0.06
	if opts.Style == "armored" {
		// Heavy angled ballistic ram-bumper with push-bar uprights & tow shackles.
		mbxtkAddBox(chassis, 0, bumperY+0.03, bumperZ+0.06, lay.cabW+0.12, bumperH+0.08, 0.24)
		// Push-bar bullbar grille guard.
		for _, side := range []float64{-1, 1} {
			mbxtkAddBox(chassis, side*lay.cabW*0.24, bumperY+0.34, bumperZ+0.16, 0.08, 0.64, 0.12)
			// Tow shackle loops.
			mbxtkAddBox(metal, side*lay.cabW*0.28, bumperY-0.02, bumperZ+0.19, 0.07, 0.09, 0.07)
		}
		mbxtkAddBox(chassis, 0, bumperY+0.54, bumperZ+0.16, lay.cabW*0.56, 0.07, 0.08)
		mbxtkAddBox(chassis, 0, bumperY+0.30, bumperZ+0.16, lay.cabW*0.56, 0.07, 0.08)
	} else {
		mbxtkAddBox(chassis, 0, bumperY, bumperZ, lay.cabW+0.06, bumperH, 0.18)
		// Rubber bumper corner pads.
		for _, side := range []float64{-1, 1} {
			mbxtkAddBox(rubber, side*(halfCabW+0.02), bumperY, bumperZ+0.02, 0.08, bumperH*0.86, 0.16)
		}
		// License plate.
		mbxtkAddBox(metal, 0, bumperY-0.02, bumperZ+0.095, 0.34, 0.17, 0.018)
	}

	// Front radiator grille with horizontal slats.
	grilleY := cabFloorY + cabH*0.26
	grilleH := cabH * 0.26
	grilleW := lay.cabW * 0.62
	mbxtkAddBox(chassis, 0, grilleY, lay.zFront-0.01, grilleW, grilleH, 0.06)
	nSlats := 4
	for i := 0; i < nSlats; i++ {
		sy := grilleY - grilleH*0.36 + float64(i)*(grilleH*0.72/float64(nSlats-1))
		mbxtkAddBox(metal, 0, sy, lay.zFront+0.02, grilleW*0.92, 0.025, 0.025)
	}
	// Front badge emblem bar.
	mbxtkAddBox(livery, 0, grilleY+grilleH*0.62, lay.zFront+0.015, grilleW*0.42, 0.055, 0.025)

	// Headlights & amber turn signals on front nose.
	hlY := cabFloorY + cabH*0.18
	hlX := halfCabW * 0.74
	hlW := lay.cabW * 0.16
	hlH := 0.16
	for _, side := range []float64{-1, 1} {
		// Headlight housing + lens.
		mbxtkAddBox(chassis, side*hlX, hlY, lay.zFront-0.01, hlW+0.04, hlH+0.04, 0.05)
		mbxtkAddBox(headlight, side*hlX, hlY, lay.zFront+0.018, hlW, hlH, 0.024)
		// Corner amber turn signal beside headlight.
		mbxtkAddBox(amber, side*(halfCabW-0.06), hlY+0.01, lay.zFront-0.01, 0.10, hlH*0.85, 0.05)
		// Armored headlight brush-guard bars.
		if opts.Style == "armored" {
			mbxtkAddBox(chassis, side*hlX, hlY+hlH*0.25, lay.zFront+0.045, hlW+0.06, 0.022, 0.022)
			mbxtkAddBox(chassis, side*hlX, hlY-hlH*0.25, lay.zFront+0.045, hlW+0.06, 0.022, 0.022)
		}
	}

	// Sloped windshield panel matching cab forehead slope.
	wsBotY := noseSlopeY + 0.04
	wsTopY := cabTopY - 0.16
	wsBotZ := lay.zFront - 0.01
	wsTopZ := lay.zFront - foreheadBack + 0.01
	wsMidY := (wsBotY + wsTopY) * 0.5
	wsMidZ := (wsBotZ + wsTopZ) * 0.5
	wsSlopeVec := mbxtkSub(mbxtkV(0, wsTopY, wsTopZ), mbxtkV(0, wsBotY, wsBotZ))
	wsH := mbxtkLen(wsSlopeVec)
	wsUp := mbxtkNorm(wsSlopeVec)
	wsRight := mbxtkV(1, 0, 0)
	wsFwd := mbxtkNorm(mbxtkCross(wsUp, wsRight))
	if wsFwd.Z < 0 {
		wsFwd = mbxtkScale(wsFwd, -1)
	}

	if opts.Style == "armored" {
		// Split ballistic dual windshield with thick central armor mullion & sloped visor brow.
		paneW := lay.cabW * 0.36
		paneH := wsH * 0.72
		for _, side := range []float64{-1, 1} {
			cx := side * (paneW*0.5 + 0.06)
			mbxtkAddOrientedBox(chassis, mbxtkV(cx, wsMidY, wsMidZ+0.01), wsRight, wsUp, wsFwd, paneW+0.07, paneH+0.07, 0.05)
			mbxtkAddOrientedBox(glass, mbxtkV(cx, wsMidY, wsMidZ+0.025), wsRight, wsUp, wsFwd, paneW, paneH, 0.03)
		}
		// Central steel mullion.
		mbxtkAddOrientedBox(chassis, mbxtkV(0, wsMidY, wsMidZ+0.02), wsRight, wsUp, wsFwd, 0.11, paneH+0.12, 0.07)
		// Aggressive sloped armored sun-visor brow over windshield.
		browPos := mbxtkV(0, wsTopY+0.03, wsTopZ+0.12)
		mbxtkAddOrientedBox(cabPaint, browPos, wsRight, mbxtkNorm(mbxtkV(0, 0.45, 0.89)), mbxtkNorm(mbxtkV(0, -0.89, 0.45)), lay.cabW+0.06, 0.24, 0.055)
	} else {
		// Wide panoramic commercial cab-over windshield.
		wsW := lay.cabW * 0.86
		mbxtkAddOrientedBox(rubber, mbxtkV(0, wsMidY, wsMidZ+0.008), wsRight, wsUp, wsFwd, wsW+0.06, wsH*0.92+0.06, 0.04)
		mbxtkAddOrientedBox(glass, mbxtkV(0, wsMidY, wsMidZ+0.02), wsRight, wsUp, wsFwd, wsW, wsH*0.92, 0.025)
		// Twin windshield wipers.
		for _, side := range []float64{-1, 1} {
			mbxtkAddOrientedBox(chassis, mbxtkV(side*wsW*0.22, wsBotY+0.06, wsBotZ+0.035), wsRight, wsUp, wsFwd, wsW*0.34, 0.025, 0.022)
		}
	}

	// Side cab windows, door seams, door handles & dual side-view mirrors.
	winY := (noseSlopeY + cabTopY) * 0.50
	winH := (cabTopY - noseSlopeY) * 0.68
	winL := lay.cabL * 0.56
	winZ := cabMidZ + lay.cabL*0.04
	if opts.Style == "armored" {
		winH *= 0.52
		winL *= 0.62
		winY += 0.06
	}
	for _, side := range []float64{-1, 1} {
		sx := side * halfCabW
		// Window trim + tinted glass.
		mbxtkAddBox(rubber, sx+side*0.008, winY, winZ, 0.03, winH+0.05, winL+0.05)
		mbxtkAddBox(glass, sx+side*0.016, winY, winZ, 0.02, winH, winL)
		// Door handle.
		mbxtkAddBox(chassis, sx+side*0.022, noseSlopeY-0.14, lay.cabBackZ+0.26, 0.04, 0.14, 0.04)
		// Livery stripe along cab doors.
		mbxtkAddBox(livery, sx+side*0.012, cabFloorY+cabH*0.30, cabMidZ, 0.02, 0.12, lay.cabL*0.86)

		// West-coast style commercial side-view mirror on bent tubular steel arms.
		armZ := lay.zFront - foreheadBack*0.6 - 0.14
		mirrorX := side * (halfCabW + 0.22)
		mirrorY := winY
		// Upper & lower support arms.
		mbxtkAddCylinderAxis(chassis,
			mbxtkV(sx, winY+winH*0.36, armZ),
			mbxtkV(mirrorX, mirrorY+0.18, armZ+0.04),
			0.014, 0.014, 8, true, true)
		mbxtkAddCylinderAxis(chassis,
			mbxtkV(sx, winY-winH*0.36, armZ),
			mbxtkV(mirrorX, mirrorY-0.18, armZ+0.04),
			0.014, 0.014, 8, true, true)
		// Rectangular mirror housing + reflective face.
		mbxtkAddBox(chassis, mirrorX, mirrorY, armZ+0.05, 0.06, 0.40, 0.16)
		mbxtkAddBox(metal, mirrorX, mirrorY, armZ+0.015, 0.045, 0.36, 0.02)
	}

	// Cab roof clearance amber markers (5-lamp DOT cluster across cab forehead).
	markerY := cabTopY + 0.035
	markerZ := lay.zFront - foreheadBack - 0.16
	for _, frac := range []float64{-0.42, -0.14, 0.0, 0.14, 0.42} {
		mbxtkAddBox(amber, frac*lay.cabW, markerY, markerZ, 0.075, 0.045, 0.075)
	}
}

// =============================================================================
// 3. Hollow Cargo Box Shell (Exterior & Interior Walls + Lights)
// =============================================================================

func mbxtkBuildCargoBox(b *mbxtkBuilder, lay mbxtkLayout, opts mbxtkOptions) {
	boxBody := b.sub(mbxtkSlotBoxBody)
	livery := b.sub(mbxtkSlotLivery)
	metal := b.sub(mbxtkSlotMetal)
	wood := b.sub(mbxtkSlotCargoWood)
	chassis := b.sub(mbxtkSlotChassis)
	amber := b.sub(mbxtkSlotAmberLight)
	tail := b.sub(mbxtkSlotTailLight)

	boxLen := lay.boxFrontZ - lay.boxRearZ
	boxMidZ := (lay.boxFrontZ + lay.boxRearZ) * 0.5
	boxH := lay.boxTopY - lay.deckY
	boxMidY := (lay.deckY + lay.boxTopY) * 0.5
	halfW := lay.w * 0.5

	// Floor slab: dark steel under-deck + hardwood plank top surface inside cargo bay.
	mbxtkAddBox(chassis, 0, lay.deckY+lay.floorT*0.25, boxMidZ, lay.w, lay.floorT*0.5, boxLen)
	mbxtkAddBox(wood, 0, lay.deckY+lay.floorT*0.75, boxMidZ, lay.w-lay.wallT*1.6, lay.floorT*0.5, boxLen-lay.wallT)

	// Roof slab.
	roofT := lay.wallT
	mbxtkAddBox(boxBody, 0, lay.boxTopY-roofT*0.5, boxMidZ, lay.w, roofT, boxLen)

	// Left and right side walls (leaving interior hollow).
	wallH := boxH - lay.floorT - roofT
	wallMidY := lay.deckY + lay.floorT + wallH*0.5
	for _, side := range []float64{-1, 1} {
		mbxtkAddBox(boxBody, side*(halfW-lay.wallT*0.5), wallMidY, boxMidZ, lay.wallT, wallH, boxLen)
	}

	// Front bulkhead wall.
	mbxtkAddBox(boxBody, 0, wallMidY, lay.boxFrontZ-lay.wallT*0.5, lay.w-lay.wallT*2, wallH, lay.wallT)

	// Top & bottom aluminum extrusion rub-rails along both flanks & front/rear caps.
	railThick := 0.045
	for _, side := range []float64{-1, 1} {
		rx := side * (halfW + 0.012)
		mbxtkAddBox(metal, rx, lay.boxTopY-0.055, boxMidZ, railThick, 0.11, boxLen+0.03)
		mbxtkAddBox(metal, rx, lay.deckY+0.055, boxMidZ, railThick, 0.11, boxLen+0.03)
		// Corner vertical posts (front & rear).
		mbxtkAddBox(metal, side*(halfW+0.008), boxMidY, lay.boxFrontZ-0.05, 0.06, boxH, 0.10)
		mbxtkAddBox(metal, side*(halfW+0.008), boxMidY, lay.boxRearZ+0.05, 0.06, boxH, 0.10)
	}
	// Front & rear top header extrusion bars.
	mbxtkAddBox(metal, 0, lay.boxTopY-0.055, lay.boxFrontZ+0.01, lay.w+0.04, 0.11, 0.05)
	mbxtkAddBox(metal, 0, lay.boxTopY-0.055, lay.boxRearZ-0.01, lay.w+0.04, 0.11, 0.05)

	// Side livery stripe running along both flanks.
	stripeY := lay.deckY + boxH*0.42
	stripeH := boxH * 0.14
	if opts.Style == "armored" {
		stripeH = boxH * 0.09
	}
	for _, side := range []float64{-1, 1} {
		mbxtkAddBox(livery, side*(halfW+0.014), stripeY, boxMidZ, 0.022, stripeH, boxLen*0.92)
	}

	// Upper clearance lights on cargo box forehead (amber) and rear header (red).
	for _, side := range []float64{-1, 1} {
		mbxtkAddBox(amber, side*(halfW-0.16), lay.boxTopY-0.07, lay.boxFrontZ+0.03, 0.09, 0.05, 0.04)
		mbxtkAddBox(tail, side*(halfW-0.16), lay.boxTopY-0.07, lay.boxRearZ-0.03, 0.09, 0.05, 0.04)
	}
	// Rear 3-lamp center DOT ID bar on top header.
	for _, dx := range []float64{-0.18, 0.0, 0.18} {
		mbxtkAddBox(tail, dx, lay.boxTopY-0.07, lay.boxRearZ-0.03, 0.06, 0.045, 0.04)
	}

	// Lower rear brake/taillight + reverse/turn signal clusters under rear deck.
	tailBarY := lay.deckY - 0.06
	for _, side := range []float64{-1, 1} {
		tx := side * (halfW - 0.34)
		mbxtkAddBox(chassis, tx, tailBarY, lay.boxRearZ+0.03, 0.44, 0.14, 0.08)
		mbxtkAddBox(tail, tx-side*0.07, tailBarY, lay.boxRearZ-0.015, 0.18, 0.09, 0.03)
		mbxtkAddBox(amber, tx+side*0.12, tailBarY, lay.boxRearZ-0.015, 0.12, 0.09, 0.03)
	}

	// Interior side e-track tie-down rails visible when open.
	if opts.Open {
		for _, side := range []float64{-1, 1} {
			ix := side * (halfW - lay.wallT - 0.015)
			mbxtkAddBox(metal, ix, lay.deckY+lay.floorT+0.55, boxMidZ, 0.024, 0.10, boxLen-0.30)
			mbxtkAddBox(metal, ix, lay.deckY+lay.floorT+1.25, boxMidZ, 0.024, 0.10, boxLen-0.30)
		}
	}
}

// =============================================================================
// 4a. Moving Box Truck Details: Aerodynamic Fairing, Ribbed Sides, Roll-Up Door & Hydraulic Liftgate
// =============================================================================

func mbxtkBuildMovingDetails(b *mbxtkBuilder, lay mbxtkLayout, opts mbxtkOptions) {
	cabPaint := b.sub(mbxtkSlotCabPaint)
	boxBody := b.sub(mbxtkSlotBoxBody)
	metal := b.sub(mbxtkSlotMetal)
	chassis := b.sub(mbxtkSlotChassis)
	rubber := b.sub(mbxtkSlotRubber)
	livery := b.sub(mbxtkSlotLivery)

	boxLen := lay.boxFrontZ - lay.boxRearZ
	boxH := lay.boxTopY - lay.deckY
	halfW := lay.w * 0.5

	// Aerodynamic sculpted cab-roof wind deflector sweeping up to meet the cargo box top.
	fairingW := lay.cabW * 0.90
	fairingBaseY := lay.cabRoofY - 0.02
	fairingTopY := lay.boxTopY - 0.06
	fairingZFront := lay.zFront - 0.34
	fairingZBack := lay.boxFrontZ + 0.02
	if fairingTopY > fairingBaseY+0.12 {
		fairingYZ := [][2]float64{
			{fairingBaseY, fairingZBack},
			{fairingBaseY, fairingZFront},
			{fairingBaseY + (fairingTopY-fairingBaseY)*0.58, (fairingZFront + fairingZBack) * 0.52},
			{fairingTopY, fairingZBack + 0.18},
			{fairingTopY, fairingZBack},
		}
		mbxtkAddPrismX(cabPaint, -fairingW*0.5, fairingW*0.5, fairingYZ)
		// Side fairing trim accent.
		for _, side := range []float64{-1, 1} {
			mbxtkAddBox(livery, side*(fairingW*0.5+0.01), (fairingBaseY+fairingTopY)*0.48, (fairingZFront+fairingZBack)*0.46, 0.02, 0.08, (fairingZFront-fairingZBack)*0.55)
		}
	}

	// Corrugated vertical aluminum ribs along both sides of the cargo box.
	nRibs := int(math.Round(boxLen / 0.38))
	if nRibs < 8 {
		nRibs = 8
	}
	ribH := boxH - 0.24
	ribY := lay.deckY + boxH*0.5
	for i := 1; i < nRibs; i++ {
		rz := lay.boxRearZ + float64(i)*(boxLen/float64(nRibs))
		for _, side := range []float64{-1, 1} {
			mbxtkAddBox(boxBody, side*(halfW+0.014), ribY, rz, 0.028, ribH, 0.048)
		}
	}

	// Rear roll-up slatted shutter door.
	doorW := lay.w - lay.wallT*2.2
	doorBotY := lay.deckY + lay.floorT
	doorTopY := lay.boxTopY - lay.wallT - 0.04
	doorOpenH := doorTopY - doorBotY
	doorZ := lay.boxRearZ + 0.04

	// Vertical door track channels inside rear frame.
	for _, side := range []float64{-1, 1} {
		mbxtkAddBox(chassis, side*(doorW*0.5+0.03), (doorBotY+doorTopY)*0.5, doorZ+0.03, 0.05, doorOpenH, 0.06)
	}

	if !opts.Open {
		// Closed roll-up shutter with horizontal articulated slats.
		nSlats := 10
		slatH := doorOpenH / float64(nSlats)
		for i := 0; i < nSlats; i++ {
			sy := doorBotY + (float64(i)+0.5)*slatH
			mbxtkAddBox(boxBody, 0, sy, doorZ, doorW, slatH-0.014, 0.045)
			mbxtkAddBox(metal, 0, sy-slatH*0.48, doorZ-0.015, doorW*0.98, 0.014, 0.022)
		}
		// Bottom pull-down handle & center latch lock.
		mbxtkAddBox(metal, 0, doorBotY+0.12, doorZ-0.045, 0.34, 0.045, 0.05)
		mbxtkAddBox(chassis, 0, doorBotY+0.04, doorZ-0.035, 0.14, 0.08, 0.04)
	} else {
		// Rolled-up shutter tucked under the rear top header (showing bottom 2 slats).
		for i := 0; i < 2; i++ {
			sy := doorTopY - 0.06 - float64(i)*0.11
			mbxtkAddBox(boxBody, 0, sy, doorZ, doorW, 0.095, 0.045)
		}
		// Pull strap hanging down from raised door.
		mbxtkAddBox(rubber, 0.18, doorTopY-0.34, doorZ-0.02, 0.04, 0.32, 0.018)
	}

	// Rear rubber dock bumpers on lower corners.
	for _, side := range []float64{-1, 1} {
		mbxtkAddBox(rubber, side*(halfW-0.12), lay.deckY+0.04, lay.boxRearZ-0.04, 0.12, 0.22, 0.09)
	}

	// Hydraulic tail liftgate platform & lifting scissor arms.
	gateW := lay.w * 0.88
	gateLen := 1.28
	gateThick := 0.065
	if !opts.Open {
		// Stowed vertically flush against rear of truck.
		gateCenterY := lay.deckY + gateLen*0.5 - 0.08
		gateZ := lay.boxRearZ - 0.085
		mbxtkAddBox(metal, 0, gateCenterY, gateZ, gateW, gateLen, gateThick)
		// Raised safety tread ribs & yellow/orange warning edge strip.
		mbxtkAddBox(livery, 0, gateCenterY+gateLen*0.44, gateZ-0.036, gateW*0.94, 0.08, 0.016)
		for _, side := range []float64{-1, 1} {
			mbxtkAddBox(chassis, side*(gateW*0.36), lay.deckY-0.14, lay.boxRearZ+0.12, 0.09, 0.32, 0.28)
		}
	} else {
		// Deployed hydraulic tail liftgate sloped gently down to ground as a loading ramp.
		pTop := mbxtkV(0, lay.deckY+lay.floorT*0.5, lay.boxRearZ-0.04)
		pBot := mbxtkV(0, 0.04, lay.boxRearZ-gateLen*1.28)
		rampVec := mbxtkSub(pBot, pTop)
		rampLen := mbxtkLen(rampVec)
		rampFwd := mbxtkNorm(rampVec)
		rampRight := mbxtkV(1, 0, 0)
		rampUp := mbxtkNorm(mbxtkCross(rampFwd, rampRight))
		if rampUp.Y < 0 {
			rampUp = mbxtkScale(rampUp, -1)
		}
		rampMid := mbxtkScale(mbxtkAdd(pTop, pBot), 0.5)

		mbxtkAddOrientedBox(metal, rampMid, rampRight, rampUp, rampFwd, gateW, gateThick, rampLen)
		// Side safety curb rails along the deployed ramp.
		for _, side := range []float64{-1, 1} {
			curbPos := mbxtkAdd(rampMid, mbxtkAdd(mbxtkScale(rampRight, side*(gateW*0.5-0.035)), mbxtkScale(rampUp, 0.05)))
			mbxtkAddOrientedBox(livery, curbPos, rampRight, rampUp, rampFwd, 0.06, 0.06, rampLen)
		}
		// Hydraulic piston cylinders supporting the liftgate from the rear frame rails.
		for _, side := range []float64{-1, 1} {
			sx := side * (gateW * 0.34)
			mbxtkAddCylinderAxis(chassis,
				mbxtkV(sx, lay.deckY-0.30, lay.boxRearZ+0.34),
				mbxtkV(sx, rampMid.Y-0.04, rampMid.Z+0.25),
				0.042, 0.042, 10, true, true)
			mbxtkAddCylinderAxis(metal,
				mbxtkV(sx, rampMid.Y-0.04, rampMid.Z+0.25),
				mbxtkV(sx, pBot.Y+0.12, pBot.Z+0.32),
				0.028, 0.028, 10, true, true)
		}
	}
}

// =============================================================================
// 4b. Reefer Truck Details: Nose-Mounted HVAC Condenser Unit, Twin Rear Latched Barn Doors & Steps
// =============================================================================

func mbxtkBuildReeferDetails(b *mbxtkBuilder, lay mbxtkLayout, opts mbxtkOptions) {
	cabPaint := b.sub(mbxtkSlotCabPaint)
	boxBody := b.sub(mbxtkSlotBoxBody)
	livery := b.sub(mbxtkSlotLivery)
	metal := b.sub(mbxtkSlotMetal)
	chassis := b.sub(mbxtkSlotChassis)
	rubber := b.sub(mbxtkSlotRubber)
	amber := b.sub(mbxtkSlotAmberLight)

	halfW := lay.w * 0.5

	// Prominent front nose-mounted Thermo refrigeration condenser unit overhanging cab roof.
	unitW := lay.w * 0.72
	unitH := mbxtkClamp((lay.boxTopY-lay.cabRoofY)*1.18, 0.68, 1.12)
	unitD := mbxtkClamp(lay.cabL*0.42, 0.60, 0.88)
	unitBotY := lay.boxTopY - unitH - 0.14
	if unitBotY < lay.cabRoofY+0.08 {
		unitBotY = lay.cabRoofY + 0.08
		unitH = lay.boxTopY - unitBotY - 0.06
	}
	unitTopY := unitBotY + unitH
	unitZBack := lay.boxFrontZ + 0.01
	unitZFront := unitZBack + unitD

	// Contoured white aerodynamic condenser shroud (prism in YZ extruded along X).
	unitYZ := [][2]float64{
		{unitBotY, unitZBack},
		{unitBotY + 0.08, unitZFront - 0.08},
		{unitBotY + unitH*0.42, unitZFront},
		{unitTopY - 0.10, unitZFront - 0.14},
		{unitTopY, unitZBack + unitD*0.35},
		{unitTopY, unitZBack},
	}
	mbxtkAddPrismX(cabPaint, -unitW*0.5, unitW*0.5, unitYZ)

	// Recessed dark radiator intake grille & dual circular condenser fan shrouds on unit nose.
	grilleY := unitBotY + unitH*0.48
	grilleW := unitW * 0.74
	grilleH := unitH * 0.44
	mbxtkAddBox(chassis, 0, grilleY, unitZFront-0.02, grilleW, grilleH, 0.08)
	for _, side := range []float64{-1, 1} {
		fx := side * (grilleW * 0.25)
		fanR := math.Min(grilleH*0.38, grilleW*0.20)
		mbxtkAddCylinderAxis(metal,
			mbxtkV(fx, grilleY, unitZFront+0.01),
			mbxtkV(fx, grilleY, unitZFront+0.045),
			fanR, fanR, 14, true, true)
		mbxtkAddCylinderAxis(chassis,
			mbxtkV(fx, grilleY, unitZFront+0.042),
			mbxtkV(fx, grilleY, unitZFront+0.06),
			fanR*0.36, fanR*0.36, 10, true, true)
	}
	// Blue cold-chain accent band & status LED on condenser housing.
	mbxtkAddBox(livery, 0, unitTopY-0.12, unitZFront-0.12, unitW*0.86, 0.07, 0.06)
	mbxtkAddBox(amber, -unitW*0.36, unitBotY+0.14, unitZFront-0.03, 0.06, 0.05, 0.04)
	// Side exhaust louvers on condenser unit.
	for _, side := range []float64{-1, 1} {
		mbxtkAddBox(chassis, side*(unitW*0.5+0.01), grilleY, unitZBack+unitD*0.45, 0.03, grilleH*0.75, unitD*0.42)
	}

	// Side cold-chain chevron stripes & side access step under cargo box.
	boxMidZ := (lay.boxFrontZ + lay.boxRearZ) * 0.5
	for _, side := range []float64{-1, 1} {
		mbxtkAddBox(livery, side*(halfW+0.016), lay.deckY+(lay.boxTopY-lay.deckY)*0.56, boxMidZ, 0.02, 0.06, (lay.boxFrontZ-lay.boxRearZ)*0.84)
	}
	// Passenger-side fold-down access step behind cab.
	mbxtkAddBox(metal, halfW-0.06, lay.deckY-0.38, lay.boxFrontZ-0.55, 0.24, 0.05, 0.52)
	mbxtkAddBox(chassis, halfW-0.12, lay.deckY-0.19, lay.boxFrontZ-0.76, 0.05, 0.38, 0.05)
	mbxtkAddBox(chassis, halfW-0.12, lay.deckY-0.19, lay.boxFrontZ-0.34, 0.05, 0.38, 0.05)

	// Twin insulated rear latched barn doors with vertical stainless cam-lock rods.
	mbxtkBuildRearDoubleDoors(b, lay, opts, boxBody, metal, chassis, rubber, 125.0*math.Pi/180.0, true)

	// Rear pull-out boarding step under center of deck.
	mbxtkAddBox(metal, 0, lay.deckY-0.28, lay.boxRearZ-0.08, 0.72, 0.05, 0.24)
}

// =============================================================================
// 4c. Armored Cash-Transport Truck Details: Riveted Armor Plates, Gun-Ports, Roof Strobe & Vault Doors
// =============================================================================

func mbxtkBuildArmoredDetails(b *mbxtkBuilder, lay mbxtkLayout, opts mbxtkOptions) {
	boxBody := b.sub(mbxtkSlotBoxBody)
	metal := b.sub(mbxtkSlotMetal)
	chassis := b.sub(mbxtkSlotChassis)
	rubber := b.sub(mbxtkSlotRubber)
	glass := b.sub(mbxtkSlotGlass)
	amber := b.sub(mbxtkSlotAmberLight)
	tail := b.sub(mbxtkSlotTailLight)

	boxLen := lay.boxFrontZ - lay.boxRearZ
	boxMidZ := (lay.boxFrontZ + lay.boxRearZ) * 0.5
	boxH := lay.boxTopY - lay.deckY
	halfW := lay.w * 0.5

	// Heavy riveted steel armor plate seam straps & rivets along both sides of the vault box.
	nPanels := 4
	panelLen := boxLen / float64(nPanels)
	for i := 1; i < nPanels; i++ {
		pz := lay.boxRearZ + float64(i)*panelLen
		for _, side := range []float64{-1, 1} {
			// Vertical raised armor seam batten.
			mbxtkAddBox(chassis, side*(halfW+0.018), lay.deckY+boxH*0.5, pz, 0.036, boxH-0.16, 0.08)
			// Metallic rivets flanking each vertical seam.
			for r := 0; r < 6; r++ {
				ry := lay.deckY + 0.24 + float64(r)*((boxH-0.48)/5.0)
				mbxtkAddBox(metal, side*(halfW+0.038), ry, pz-0.022, 0.018, 0.024, 0.024)
				mbxtkAddBox(metal, side*(halfW+0.038), ry, pz+0.022, 0.018, 0.024, 0.024)
			}
		}
	}

	// Horizontal mid-belt armor rub-bar & lower armored side skirts shielding fuel/chassis.
	for _, side := range []float64{-1, 1} {
		mbxtkAddBox(chassis, side*(halfW+0.024), lay.deckY+boxH*0.24, boxMidZ, 0.048, 0.12, boxLen-0.12)
		// Armored side skirt between front & rear axles.
		skirtZ0 := lay.zRearAxle + lay.wheelR + 0.14
		skirtZ1 := lay.zFrontAxle - lay.wheelR - 0.14
		if skirtZ1 > skirtZ0+0.30 {
			mbxtkAddBox(boxBody, side*(halfW-0.05), lay.deckY-0.28, (skirtZ0+skirtZ1)*0.5, 0.07, 0.48, skirtZ1-skirtZ0)
		}
	}

	// Recessed armored viewport slits & circular gun-ports on both flanks of the vault.
	portY := lay.deckY + boxH*0.66
	for _, side := range []float64{-1, 1} {
		for _, frac := range []float64{0.25, 0.72} {
			pz := lay.boxRearZ + boxLen*frac
			// Thick beveled steel viewport frame + recessed dark ballistic glass slit.
			mbxtkAddBox(chassis, side*(halfW+0.022), portY, pz, 0.05, 0.22, 0.44)
			mbxtkAddBox(glass, side*(halfW+0.034), portY, pz, 0.025, 0.12, 0.34)
			// Circular armored gun-port cover directly beneath viewport.
			mbxtkAddCylinderAxis(metal,
				mbxtkV(side*(halfW+0.005), portY-0.24, pz),
				mbxtkV(side*(halfW+0.045), portY-0.24, pz),
				0.068, 0.062, 12, true, true)
			mbxtkAddCylinderAxis(chassis,
				mbxtkV(side*(halfW+0.040), portY-0.24, pz),
				mbxtkV(side*(halfW+0.054), portY-0.24, pz),
				0.032, 0.032, 10, true, true)
		}
	}

	// Cab roof armored strobe lightbar + roof armored escape/ventilation hatch.
	strobeZ := lay.zFront - lay.cabL*0.42
	strobeY := lay.cabRoofY + 0.075
	mbxtkAddBox(chassis, 0, strobeY-0.025, strobeZ, lay.cabW*0.58, 0.05, 0.22)
	mbxtkAddBox(amber, -lay.cabW*0.18, strobeY+0.035, strobeZ, lay.cabW*0.18, 0.09, 0.18)
	mbxtkAddBox(tail, lay.cabW*0.18, strobeY+0.035, strobeZ, lay.cabW*0.18, 0.09, 0.18)
	mbxtkAddBox(metal, 0, strobeY+0.035, strobeZ, lay.cabW*0.14, 0.09, 0.18)

	// Roof armored ventilation/escape hatch on top of cargo vault.
	mbxtkAddBox(chassis, 0, lay.boxTopY+0.045, boxMidZ+boxLen*0.12, 0.78, 0.09, 0.78)
	mbxtkAddBox(metal, 0, lay.boxTopY+0.095, boxMidZ+boxLen*0.12, 0.66, 0.025, 0.66)

	// Dual heavy rear armored vault doors with reinforced steel locking bars.
	mbxtkBuildRearDoubleDoors(b, lay, opts, boxBody, metal, chassis, rubber, 115.0*math.Pi/180.0, false)

	// Heavy armored rear step bumper with diamond-plate top.
	mbxtkAddBox(chassis, 0, lay.deckY-0.18, lay.boxRearZ-0.16, lay.w+0.06, 0.22, 0.34)
	mbxtkAddBox(metal, 0, lay.deckY-0.065, lay.boxRearZ-0.16, lay.w-0.08, 0.025, 0.28)
}

// Shared twin rear hinged doors (used by reefer barn doors and armored vault doors).
func mbxtkBuildRearDoubleDoors(
	b *mbxtkBuilder,
	lay mbxtkLayout,
	opts mbxtkOptions,
	doorSub, metal, chassis, rubber *mbxtkSubmesh,
	openAngleRad float64,
	hasDualCamRods bool,
) {
	doorOpenW := lay.w - lay.wallT*2.0
	leafW := doorOpenW*0.5 - 0.015
	doorBotY := lay.deckY + lay.floorT
	doorTopY := lay.boxTopY - lay.wallT
	doorH := doorTopY - doorBotY
	doorMidY := (doorBotY + doorTopY) * 0.5
	leafT := lay.wallT * 0.95

	for _, side := range []float64{-1, 1} {
		hingeX := side * (doorOpenW * 0.5)
		hingeZ := lay.boxRearZ

		angle := 0.0
		if opts.Open {
			// Swing outward to the sides: left door (-1) rotates CW around Y, right door (+1) CCW.
			angle = side * openAngleRad
		}

		// Local door basis: right points from hinge toward door center (inward when closed).
		// When closed (angle=0), inward direction is (-side, 0, 0), outward normal is (0, 0, -1).
		c := math.Cos(angle)
		s := math.Sin(angle)
		// Rotate (-side, 0, 0) around Y by angle:
		dirIn := mbxtkV(-side*c, 0, side*s)
		// Outward normal (0, 0, -1) rotated around Y by angle:
		dirOut := mbxtkV(-s, 0, -c)
		dirUp := mbxtkV(0, 1, 0)

		leafCenter := mbxtkAdd(
			mbxtkV(hingeX, doorMidY, hingeZ),
			mbxtkAdd(mbxtkScale(dirIn, leafW*0.5), mbxtkScale(dirOut, leafT*0.5)),
		)

		// Main insulated / armored door leaf.
		mbxtkAddOrientedBox(doorSub, leafCenter, dirIn, dirUp, dirOut, leafW, doorH, leafT)
		// Perimeter rubber seal frame.
		sealCenter := mbxtkAdd(leafCenter, mbxtkScale(dirOut, -leafT*0.42))
		mbxtkAddOrientedBox(rubber, sealCenter, dirIn, dirUp, dirOut, leafW+0.02, doorH+0.02, 0.025)

		// Heavy strap hinges (3 per door).
		for _, hyFrac := range []float64{0.16, 0.50, 0.84} {
			hy := doorBotY + doorH*hyFrac
			hPos := mbxtkAdd(mbxtkV(hingeX, hy, hingeZ), mbxtkAdd(mbxtkScale(dirIn, 0.14), mbxtkScale(dirOut, leafT+0.02)))
			mbxtkAddOrientedBox(metal, hPos, dirIn, dirUp, dirOut, 0.28, 0.07, 0.04)
		}

		// Vertical stainless cam-lock rod(s) & latch handle.
		rodFracs := []float64{0.78}
		if hasDualCamRods {
			rodFracs = []float64{0.58, 0.84}
		}
		for _, rf := range rodFracs {
			rBase := mbxtkAdd(mbxtkV(hingeX, doorBotY+0.08, hingeZ), mbxtkAdd(mbxtkScale(dirIn, leafW*rf), mbxtkScale(dirOut, leafT+0.045)))
			rTop := mbxtkAdd(mbxtkV(hingeX, doorTopY-0.08, hingeZ), mbxtkAdd(mbxtkScale(dirIn, leafW*rf), mbxtkScale(dirOut, leafT+0.045)))
			mbxtkAddCylinderAxis(metal, rBase, rTop, 0.020, 0.020, 8, true, true)
			// Latch handle lever.
			handlePos := mbxtkAdd(mbxtkV(hingeX, doorBotY+doorH*0.36, hingeZ), mbxtkAdd(mbxtkScale(dirIn, leafW*rf-0.08), mbxtkScale(dirOut, leafT+0.075)))
			mbxtkAddOrientedBox(chassis, handlePos, dirIn, dirUp, dirOut, 0.20, 0.045, 0.035)
		}
	}
}

// =============================================================================
// 5. Interior Cargo Bay (Wooden Pallets, Stacked Moving Cartons / Totes / Lockboxes)
// =============================================================================

func mbxtkBuildInteriorCargo(b *mbxtkBuilder, lay mbxtkLayout, opts mbxtkOptions) {
	wood := b.sub(mbxtkSlotCargoWood)
	cargo := b.sub(mbxtkSlotCargoBox)
	metal := b.sub(mbxtkSlotMetal)

	floorTopY := lay.deckY + lay.floorT
	innerW := lay.w - lay.wallT*2.2
	innerZ0 := lay.boxRearZ + 0.36
	innerZ1 := lay.boxFrontZ - lay.wallT - 0.25
	innerLen := innerZ1 - innerZ0
	if innerLen < 1.2 || innerW < 1.0 {
		return
	}

	// Build 2 rows of wooden pallets along Z, 2 columns across X (left & right).
	palletW := mbxtkClamp(innerW*0.42, 0.65, 1.05)
	palletD := mbxtkClamp(innerLen*0.32, 0.85, 1.25)
	palletH := 0.13

	cols := []float64{-innerW * 0.24, innerW * 0.24}
	rows := []float64{innerZ0 + palletD*0.58, innerZ0 + palletD*1.75}
	if innerLen > palletD*2.85 {
		rows = append(rows, innerZ0+palletD*2.85)
	}

	maxStackH := (lay.boxTopY - lay.wallT - floorTopY - palletH) * 0.78

	for ri, rz := range rows {
		if rz+palletD*0.5 > innerZ1 {
			continue
		}
		for ci, cx := range cols {
			// Subtle deterministic offset per pallet.
			ox := cx + (b.rng.float64()-0.5)*0.06
			oz := rz + (b.rng.float64()-0.5)*0.08
			mbxtkAddPallet(wood, ox, floorTopY, oz, palletW, palletH, palletD)

			// Stack 2-3 tiers of cartons/totes/lockboxes on each pallet.
			tiers := 2
			if (ri+ci+int(opts.Seed))%2 == 0 {
				tiers = 3
			}
			curY := floorTopY + palletH
			for tier := 0; tier < tiers; tier++ {
				boxH := mbxtkClamp(0.36+b.rng.float64()*0.18, 0.30, 0.56)
				if curY+boxH > floorTopY+palletH+maxStackH {
					break
				}
				// Place 2 side-by-side boxes per tier.
				subW := palletW * 0.45
				subD := palletD * (0.76 + b.rng.float64()*0.14)
				for _, sx := range []float64{-palletW * 0.24, palletW * 0.24} {
					bx := ox + sx + (b.rng.float64()-0.5)*0.03
					bz := oz + (b.rng.float64()-0.5)*0.05
					mbxtkAddBox(cargo, bx, curY+boxH*0.5, bz, subW, boxH, subD)
					if opts.Style == "armored" {
						// Metallic clasp bands on cash lockboxes.
						mbxtkAddBox(metal, bx, curY+boxH*0.5, bz-subD*0.5-0.008, subW*0.72, 0.04, 0.02)
					}
				}
				curY += boxH + 0.01
			}
		}
	}
}

func mbxtkAddPallet(sub *mbxtkSubmesh, cx, baseY, cz, w, h, d float64) {
	// 3 bottom stringer runners.
	runnerH := h * 0.72
	for _, rx := range []float64{-w * 0.42, 0, w * 0.42} {
		mbxtkAddBox(sub, cx+rx, baseY+runnerH*0.5, cz, w*0.10, runnerH, d)
	}
	// 5 top deck slats.
	slatH := h * 0.28
	nSlats := 5
	slatD := d / float64(nSlats) * 0.74
	for i := 0; i < nSlats; i++ {
		sz := cz - d*0.5 + (float64(i)+0.5)*(d/float64(nSlats))
		mbxtkAddBox(sub, cx, baseY+runnerH+slatH*0.5, sz, w, slatH, slatD)
	}
}

// =============================================================================
// Commercial Truck Wheel Builder (Grounded at cy - radius == 0)
// =============================================================================

func mbxtkAddWheel(rubber, metal, chassis *mbxtkSubmesh, cx, cy, cz, radius, width float64, isRight bool) {
	segs := 20
	halfW := width * 0.5
	bevelW := width * 0.12
	rimR := radius * 0.56
	hubR := radius * 0.24

	// Main tire tread cylinder.
	mbxtkAddCylinderAxis(rubber,
		mbxtkV(cx-halfW+bevelW, cy, cz),
		mbxtkV(cx+halfW-bevelW, cy, cz),
		radius, radius, segs, false, false)

	// Left & right tapered tire sidewalls.
	mbxtkAddCylinderAxis(rubber,
		mbxtkV(cx-halfW, cy, cz),
		mbxtkV(cx-halfW+bevelW, cy, cz),
		radius*0.88, radius, segs, false, false)
	mbxtkAddCylinderAxis(rubber,
		mbxtkV(cx+halfW-bevelW, cy, cz),
		mbxtkV(cx+halfW, cy, cz),
		radius, radius*0.88, segs, false, false)

	// Sidewall inner caps down to rim.
	mbxtkAddAnnulusX(rubber, cx-halfW, cy, cz, rimR, radius*0.88, segs, false)
	mbxtkAddAnnulusX(rubber, cx+halfW, cy, cz, rimR, radius*0.88, segs, true)

	// Steel wheel rim barrel & hubcap dish.
	mbxtkAddCylinderAxis(metal,
		mbxtkV(cx-halfW*0.82, cy, cz),
		mbxtkV(cx+halfW*0.82, cy, cz),
		rimR, rimR, segs, true, true)

	// Outer hubcap & lug nut ring on the outward-facing side.
	outDir := -1.0
	if isRight {
		outDir = 1.0
	}
	hubX0 := cx + outDir*(halfW*0.76)
	hubX1 := cx + outDir*(halfW*0.96)
	mbxtkAddCylinderAxis(chassis,
		mbxtkV(hubX0, cy, cz),
		mbxtkV(hubX1, cy, cz),
		hubR, hubR*0.84, 12, true, true)

	// 6 lug nuts around the hub.
	lugR := rimR * 0.62
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2.0 * math.Pi / 6.0)
		ly := cy + math.Cos(ang)*lugR
		lz := cz + math.Sin(ang)*lugR
		mbxtkAddCylinderAxis(metal,
			mbxtkV(cx+outDir*(halfW*0.78), ly, lz),
			mbxtkV(cx+outDir*(halfW*0.90), ly, lz),
			radius*0.045, radius*0.045, 6, true, true)
	}
}

// =============================================================================
// Core Geometry Primitives
// =============================================================================

type mbxtkVec struct {
	X, Y, Z float64
}

func mbxtkV(x, y, z float64) mbxtkVec { return mbxtkVec{X: x, Y: y, Z: z} }

func mbxtkAdd(a, b mbxtkVec) mbxtkVec { return mbxtkVec{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z} }
func mbxtkSub(a, b mbxtkVec) mbxtkVec { return mbxtkVec{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z} }
func mbxtkScale(a mbxtkVec, s float64) mbxtkVec {
	return mbxtkVec{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}
func mbxtkDot(a, b mbxtkVec) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func mbxtkCross(a, b mbxtkVec) mbxtkVec {
	return mbxtkVec{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}
func mbxtkLen(a mbxtkVec) float64 { return math.Sqrt(a.X*a.X + a.Y*a.Y + a.Z*a.Z) }
func mbxtkNorm(a mbxtkVec) mbxtkVec {
	l := mbxtkLen(a)
	if l < 1e-12 {
		return mbxtkVec{Y: 1}
	}
	return mbxtkScale(a, 1.0/l)
}

func mbxtkAddTri(sub *mbxtkSubmesh, p0, p1, p2 mbxtkVec, uv0, uv1, uv2 [2]float64) {
	n := mbxtkCross(mbxtkSub(p1, p0), mbxtkSub(p2, p0))
	if mbxtkLen(n) < 1e-12 {
		return
	}
	n = mbxtkNorm(n)
	nv := math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)}
	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions,
		math3d.Vec3{X: float32(p0.X), Y: float32(p0.Y), Z: float32(p0.Z)},
		math3d.Vec3{X: float32(p1.X), Y: float32(p1.Y), Z: float32(p1.Z)},
		math3d.Vec3{X: float32(p2.X), Y: float32(p2.Y), Z: float32(p2.Z)},
	)
	sub.normals = append(sub.normals, nv, nv, nv)
	sub.uvs = append(sub.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	sub.indices = append(sub.indices, base, base+1, base+2)
}

func mbxtkAddQuad(sub *mbxtkSubmesh, p0, p1, p2, p3 mbxtkVec, u0, v0, u1, v1 float64) {
	n := mbxtkCross(mbxtkSub(p1, p0), mbxtkSub(p2, p0))
	if mbxtkLen(n) < 1e-12 {
		n = mbxtkCross(mbxtkSub(p2, p0), mbxtkSub(p3, p0))
		if mbxtkLen(n) < 1e-12 {
			return
		}
	}
	n = mbxtkNorm(n)
	nv := math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)}
	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions,
		math3d.Vec3{X: float32(p0.X), Y: float32(p0.Y), Z: float32(p0.Z)},
		math3d.Vec3{X: float32(p1.X), Y: float32(p1.Y), Z: float32(p1.Z)},
		math3d.Vec3{X: float32(p2.X), Y: float32(p2.Y), Z: float32(p2.Z)},
		math3d.Vec3{X: float32(p3.X), Y: float32(p3.Y), Z: float32(p3.Z)},
	)
	sub.normals = append(sub.normals, nv, nv, nv, nv)
	sub.uvs = append(sub.uvs,
		math3d.Vec2{X: float32(u0), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v1)},
		math3d.Vec2{X: float32(u0), Y: float32(v1)},
	)
	sub.indices = append(sub.indices, base, base+1, base+2, base, base+2, base+3)
}

func mbxtkAddBox(sub *mbxtkSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z face
	mbxtkAddQuad(sub, mbxtkV(x0, y0, z1), mbxtkV(x1, y0, z1), mbxtkV(x1, y1, z1), mbxtkV(x0, y1, z1), 0, 0, sx, sy)
	// -Z face
	mbxtkAddQuad(sub, mbxtkV(x1, y0, z0), mbxtkV(x0, y0, z0), mbxtkV(x0, y1, z0), mbxtkV(x1, y1, z0), 0, 0, sx, sy)
	// +X face
	mbxtkAddQuad(sub, mbxtkV(x1, y0, z1), mbxtkV(x1, y0, z0), mbxtkV(x1, y1, z0), mbxtkV(x1, y1, z1), 0, 0, sz, sy)
	// -X face
	mbxtkAddQuad(sub, mbxtkV(x0, y0, z0), mbxtkV(x0, y0, z1), mbxtkV(x0, y1, z1), mbxtkV(x0, y1, z0), 0, 0, sz, sy)
	// +Y face
	mbxtkAddQuad(sub, mbxtkV(x0, y1, z1), mbxtkV(x1, y1, z1), mbxtkV(x1, y1, z0), mbxtkV(x0, y1, z0), 0, 0, sx, sz)
	// -Y face
	mbxtkAddQuad(sub, mbxtkV(x0, y0, z0), mbxtkV(x1, y0, z0), mbxtkV(x1, y0, z1), mbxtkV(x0, y0, z1), 0, 0, sx, sz)
}

func mbxtkAddOrientedBox(sub *mbxtkSubmesh, center, right, up, fwd mbxtkVec, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	r := mbxtkNorm(right)
	u := mbxtkNorm(up)
	f := mbxtkNorm(fwd)
	// Ensure right-handed basis so face winding is consistently outward.
	if mbxtkDot(mbxtkCross(r, u), f) < 0 {
		f = mbxtkScale(f, -1)
	}

	hr := mbxtkScale(r, sx*0.5)
	hu := mbxtkScale(u, sy*0.5)
	hf := mbxtkScale(f, sz*0.5)

	pt := func(sr, su, sf float64) mbxtkVec {
		p := center
		p = mbxtkAdd(p, mbxtkScale(hr, sr))
		p = mbxtkAdd(p, mbxtkScale(hu, su))
		p = mbxtkAdd(p, mbxtkScale(hf, sf))
		return p
	}

	// +f face
	mbxtkAddQuad(sub, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, sx, sy)
	// -f face
	mbxtkAddQuad(sub, pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, sx, sy)
	// +r face
	mbxtkAddQuad(sub, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, sz, sy)
	// -r face
	mbxtkAddQuad(sub, pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, sz, sy)
	// +u face
	mbxtkAddQuad(sub, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, sx, sz)
	// -u face
	mbxtkAddQuad(sub, pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, sx, sz)
}

// mbxtkAddPrismX extrudes a convex 2D polygon in the YZ plane ({Y, Z} pairs) along X from x0 to x1.
func mbxtkAddPrismX(sub *mbxtkSubmesh, x0, x1 float64, ptsYZ [][2]float64) {
	n := len(ptsYZ)
	if n < 3 || x1 <= x0+1e-6 {
		return
	}
	// Ensure CCW order in (Z, Y) plane so outward normals point cleanly.
	area2 := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		// In (y, z) coordinates: signed area = sum(y_i*z_j - y_j*z_i)
		area2 += ptsYZ[i][0]*ptsYZ[j][1] - ptsYZ[j][0]*ptsYZ[i][1]
	}
	pts := make([][2]float64, n)
	copy(pts, ptsYZ)
	if area2 < 0 {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}

	// Centroid for end-cap fan triangulation.
	cy, cz := 0.0, 0.0
	for _, p := range pts {
		cy += p[0]
		cz += p[1]
	}
	cy /= float64(n)
	cz /= float64(n)

	// Side quads around perimeter.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := mbxtkV(x0, pts[i][0], pts[i][1])
		p1 := mbxtkV(x1, pts[i][0], pts[i][1])
		p2 := mbxtkV(x1, pts[j][0], pts[j][1])
		p3 := mbxtkV(x0, pts[j][0], pts[j][1])
		// Check outward normal against centroid; flip if pointing inward.
		mid := mbxtkScale(mbxtkAdd(mbxtkAdd(p0, p1), mbxtkAdd(p2, p3)), 0.25)
		outDir := mbxtkV(0, mid.Y-cy, mid.Z-cz)
		nrm := mbxtkCross(mbxtkSub(p1, p0), mbxtkSub(p2, p0))
		if mbxtkDot(nrm, outDir) < 0 {
			mbxtkAddQuad(sub, p0, p3, p2, p1, 0, 0, x1-x0, mbxtkLen(mbxtkSub(p3, p0)))
		} else {
			mbxtkAddQuad(sub, p0, p1, p2, p3, 0, 0, x1-x0, mbxtkLen(mbxtkSub(p3, p0)))
		}
	}

	// End caps at x0 (-X normal) and x1 (+X normal).
	c0 := mbxtkV(x0, cy, cz)
	c1 := mbxtkV(x1, cy, cz)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		a0 := mbxtkV(x0, pts[i][0], pts[i][1])
		b0 := mbxtkV(x0, pts[j][0], pts[j][1])
		if mbxtkCross(mbxtkSub(a0, c0), mbxtkSub(b0, c0)).X > 0 {
			a0, b0 = b0, a0
		}
		mbxtkAddTri(sub, c0, a0, b0, [2]float64{0.5, 0.5}, [2]float64{pts[i][1], pts[i][0]}, [2]float64{pts[j][1], pts[j][0]})

		a1 := mbxtkV(x1, pts[i][0], pts[i][1])
		b1 := mbxtkV(x1, pts[j][0], pts[j][1])
		if mbxtkCross(mbxtkSub(a1, c1), mbxtkSub(b1, c1)).X < 0 {
			a1, b1 = b1, a1
		}
		mbxtkAddTri(sub, c1, a1, b1, [2]float64{0.5, 0.5}, [2]float64{pts[i][1], pts[i][0]}, [2]float64{pts[j][1], pts[j][0]})
	}
}

func mbxtkAddCylinderAxis(sub *mbxtkSubmesh, c0, c1 mbxtkVec, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mbxtkSub(c1, c0)
	length := mbxtkLen(axis)
	if length < 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := mbxtkScale(axis, 1.0/length)
	ref := mbxtkV(0, 1, 0)
	if math.Abs(mbxtkDot(dir, ref)) > 0.92 {
		ref = mbxtkV(1, 0, 0)
	}
	u := mbxtkNorm(mbxtkCross(ref, dir))
	v := mbxtkNorm(mbxtkCross(dir, u))

	ring0 := make([]mbxtkVec, segs)
	ring1 := make([]mbxtkVec, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(segs))
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mbxtkAdd(mbxtkScale(u, ca), mbxtkScale(v, sa))
		ring0[i] = mbxtkAdd(c0, mbxtkScale(radial, r0))
		ring1[i] = mbxtkAdd(c1, mbxtkScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		mbxtkAddQuad(sub, ring0[i], ring0[j], ring1[j], ring1[i], u0, 0, u1, length)
	}

	if cap0 && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			mbxtkAddTri(sub, c0, ring0[j], ring0[i], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			mbxtkAddTri(sub, c1, ring1[i], ring1[j], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

func mbxtkAddAnnulusX(sub *mbxtkSubmesh, x, cy, cz, rInner, rOuter float64, segs int, facePosX bool) {
	if rOuter <= rInner+1e-6 || segs < 3 {
		return
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		a0 := float64(i) * (2.0 * math.Pi / float64(segs))
		a1 := float64(j) * (2.0 * math.Pi / float64(segs))
		in0 := mbxtkV(x, cy+math.Cos(a0)*rInner, cz+math.Sin(a0)*rInner)
		in1 := mbxtkV(x, cy+math.Cos(a1)*rInner, cz+math.Sin(a1)*rInner)
		out0 := mbxtkV(x, cy+math.Cos(a0)*rOuter, cz+math.Sin(a0)*rOuter)
		out1 := mbxtkV(x, cy+math.Cos(a1)*rOuter, cz+math.Sin(a1)*rOuter)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		nrm := mbxtkCross(mbxtkSub(out0, in0), mbxtkSub(out1, in0))
		if (facePosX && nrm.X < 0) || (!facePosX && nrm.X > 0) {
			mbxtkAddQuad(sub, in0, in1, out1, out0, u0, 0, u1, 1)
		} else {
			mbxtkAddQuad(sub, in0, out0, out1, in1, u0, 0, u1, 1)
		}
	}
}

// =============================================================================
// Utilities: Deterministic RNG, sRGB-to-Linear Color, Clamping, Atomic File Write
// =============================================================================

type mbxtkRNG struct {
	state uint64
}

func mbxtkNewRNG(seed int64) *mbxtkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbxtkRNG{state: s}
}

func (r *mbxtkRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbxtkRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func mbxtkClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mbxtkSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbxtkHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mbxtkSRGBToLinear(float64(r) / 255.0),
		mbxtkSRGBToLinear(float64(g) / 255.0),
		mbxtkSRGBToLinear(float64(b) / 255.0),
	}
}

func mbxtkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbxtkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".mbxtk-*.tmp")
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
