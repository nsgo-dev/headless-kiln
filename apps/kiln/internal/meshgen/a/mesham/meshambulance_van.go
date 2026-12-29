package mesham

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
	mambvDefaultStyle  = "modular"
	mambvDefaultWidth  = 2.35
	mambvDefaultDepth  = 6.40
	mambvDefaultHeight = 2.85
	mambvDefaultSeed   = int64(1)
)

type mambvOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Open   bool
	Lit    bool
	Seed   int64
}

type mambvReport struct {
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

type mambvResult struct {
	clikit.Result
	mambvReport
}

func mambvDefaultOptions() mambvOptions {
	return mambvOptions{
		Style:  mambvDefaultStyle,
		Width:  mambvDefaultWidth,
		Depth:  mambvDefaultDepth,
		Height: mambvDefaultHeight,
		Open:   false,
		Lit:    false,
		Seed:   mambvDefaultSeed,
	}
}

// mambvStyles are the -style values of gen mesh ambulance that build the modular box EMS ambulance, European high-roof paramedic van and 4x4 military field ambulance kiln gen mesh ambulancevan made before it was merged into ambulance.
var mambvStyles = []string{"modular", "euro", "field"}

// mambvOnly are the flags that only those presets read.
var mambvOnly = []string{"open", "lit"}

// mambvFlags are those presets' own flags.
type mambvFlags struct {
	open bool
	lit  bool
}

func (f *mambvFlags) define(fs *flag.FlagSet) {
	clikit.OpenSwitchVar(fs, &f.open, "open", false, "open `fraction`, 0 or 1: with -style modular, euro or field, open the rear twin medical bay doors to expose the interior stretcher cot")
	fs.BoolVar(&f.lit, "lit", false, "with -style modular, euro or field, light the headlights, emergency roof lightbar and perimeter scene flashers")
}

// mambvArgs are the ambulance flags those presets read besides their own.
type mambvArgs struct {
	style                 string
	width, length, height float64
	seed                  int64
	out                   string
	asJSON                bool
	flags                 mambvFlags
}

func mambvPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mambvRun builds -style modular, euro or field with those builds' own defaults for every flag left unset: 2.35 m wide, 6.40 m long, 2.85 m high and seed 1.
func mambvRun(a *clikit.IO, set map[string]bool, v mambvArgs) error {
	for _, name := range []string{"door-open", "wheel-radius", "segments", "paint-color", "stripe-color", "cross-color", "tire-color", "light-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	d := mambvDefaultOptions()
	width := mambvPick(set, "width", v.width, d.Width)
	depth := mambvPick(set, "length", v.length, d.Depth)
	height := mambvPick(set, "height", v.height, d.Height)
	seed := mambvPick(set, "seed", v.seed, d.Seed)

	if math.IsNaN(width) || math.IsInf(width, 0) || width < 1.6 || width > 3.6 {
		return clikit.Usagef("-width must be in [1.6, 3.6] with -style %s, got %v", v.style, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 4.2 || depth > 9.5 {
		return clikit.Usagef("-length must be in [4.2, 9.5] with -style %s, got %v", v.style, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 2.0 || height > 4.2 {
		return clikit.Usagef("-height must be in [2.0, 4.2] with -style %s, got %v", v.style, height)
	}

	opts := mambvOptions{
		Style:  v.style,
		Width:  width,
		Depth:  depth,
		Height: height,
		Open:   v.flags.open,
		Lit:    v.flags.lit,
		Seed:   seed,
	}

	rep, err := mambvWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mambvResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshambulance"},
		mambvReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2fm, length=%.2fm, height=%.2fm, open=%v, lit=%v, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mambvValidStyle(s string) bool {
	switch s {
	case "modular", "euro", "field":
		return true
	default:
		return false
	}
}

// =============================================================================
// Materials & Builder State
// =============================================================================

type mambvSlot int

const (
	mambvSlotBody mambvSlot = iota
	mambvSlotStripePrimary
	mambvSlotStripeAccent
	mambvSlotChrome
	mambvSlotDarkTrim
	mambvSlotTire
	mambvSlotGlass
	mambvSlotInteriorWall
	mambvSlotMattress
	mambvSlotLightRed
	mambvSlotLightBlue
	mambvSlotLightWhite
	mambvSlotLightAmber
	mambvSlotCount
)

type mambvMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  [3]float64
}

func mambvPaletteForStyle(style string, lit bool) [mambvSlotCount]mambvMatSpec {
	var redEm, blueEm, whiteEm, amberEm [3]float64
	if lit {
		redEm = [3]float64{3.2, 0.20, 0.14}
		blueEm = [3]float64{0.18, 0.72, 3.4}
		whiteEm = [3]float64{2.8, 2.75, 2.45}
		amberEm = [3]float64{2.6, 1.45, 0.12}
	}

	switch style {
	case "euro":
		return [mambvSlotCount]mambvMatSpec{
			mambvSlotBody:          {name: "ambulance_euro_yellow_body", color: mambvHexLinear(0xe6, 0xdc, 0x24), roughness: 0.24, metallic: 0.06},
			mambvSlotStripePrimary: {name: "ambulance_battenburg_green", color: mambvHexLinear(0x16, 0x8a, 0x4b), roughness: 0.28, metallic: 0.05},
			mambvSlotStripeAccent:  {name: "ambulance_euro_white_roof", color: mambvHexLinear(0xf0, 0xf3, 0xf6), roughness: 0.24, metallic: 0.05},
			mambvSlotChrome:        {name: "ambulance_brushed_aluminum", color: mambvHexLinear(0xc4, 0xcc, 0xd4), roughness: 0.28, metallic: 0.88},
			mambvSlotDarkTrim:      {name: "ambulance_charcoal_trim", color: mambvHexLinear(0x22, 0x26, 0x2c), roughness: 0.72, metallic: 0.08},
			mambvSlotTire:          {name: "ambulance_rubber_tire", color: mambvHexLinear(0x18, 0x1a, 0x1e), roughness: 0.90, metallic: 0.02},
			mambvSlotGlass:         {name: "ambulance_tinted_glass", color: mambvHexLinear(0x18, 0x26, 0x34), roughness: 0.08, metallic: 0.22},
			mambvSlotInteriorWall:  {name: "ambulance_clinical_interior", color: mambvHexLinear(0xd8, 0xe0, 0xe6), roughness: 0.46, metallic: 0.08},
			mambvSlotMattress:      {name: "ambulance_paramedic_teal_pad", color: mambvHexLinear(0x1c, 0x72, 0x84), roughness: 0.58, metallic: 0.02},
			mambvSlotLightRed:      {name: "ambulance_led_red", color: mambvHexLinear(0xd8, 0x1e, 0x28), roughness: 0.14, metallic: 0.06, emissive: redEm},
			mambvSlotLightBlue:     {name: "ambulance_led_blue", color: mambvHexLinear(0x18, 0x62, 0xea), roughness: 0.14, metallic: 0.06, emissive: blueEm},
			mambvSlotLightWhite:    {name: "ambulance_led_white", color: mambvHexLinear(0xf4, 0xf7, 0xfc), roughness: 0.12, metallic: 0.05, emissive: whiteEm},
			mambvSlotLightAmber:    {name: "ambulance_led_amber", color: mambvHexLinear(0xf0, 0x9c, 0x14), roughness: 0.16, metallic: 0.06, emissive: amberEm},
		}
	case "field":
		return [mambvSlotCount]mambvMatSpec{
			mambvSlotBody:          {name: "ambulance_olive_drab_armor", color: mambvHexLinear(0x4b, 0x56, 0x38), roughness: 0.78, metallic: 0.06},
			mambvSlotStripePrimary: {name: "ambulance_emblem_white_panel", color: mambvHexLinear(0xe8, 0xe5, 0xd8), roughness: 0.68, metallic: 0.02},
			mambvSlotStripeAccent:  {name: "ambulance_red_cross_crimson", color: mambvHexLinear(0xba, 0x20, 0x22), roughness: 0.52, metallic: 0.03},
			mambvSlotChrome:        {name: "ambulance_gunmetal_steel", color: mambvHexLinear(0x52, 0x56, 0x54), roughness: 0.46, metallic: 0.80},
			mambvSlotDarkTrim:      {name: "ambulance_blackened_iron", color: mambvHexLinear(0x23, 0x25, 0x22), roughness: 0.80, metallic: 0.18},
			mambvSlotTire:          {name: "ambulance_offroad_rubber", color: mambvHexLinear(0x16, 0x18, 0x18), roughness: 0.92, metallic: 0.02},
			mambvSlotGlass:         {name: "ambulance_armored_glass", color: mambvHexLinear(0x1c, 0x28, 0x2c), roughness: 0.10, metallic: 0.18},
			mambvSlotInteriorWall:  {name: "ambulance_field_bay_lining", color: mambvHexLinear(0xc2, 0xc6, 0xbc), roughness: 0.62, metallic: 0.10},
			mambvSlotMattress:      {name: "ambulance_canvas_cot_pad", color: mambvHexLinear(0x6c, 0x64, 0x48), roughness: 0.82, metallic: 0.02},
			mambvSlotLightRed:      {name: "ambulance_beacon_red", color: mambvHexLinear(0xc8, 0x20, 0x24), roughness: 0.18, metallic: 0.06, emissive: redEm},
			mambvSlotLightBlue:     {name: "ambulance_beacon_blue", color: mambvHexLinear(0x20, 0x58, 0xc8), roughness: 0.18, metallic: 0.06, emissive: blueEm},
			mambvSlotLightWhite:    {name: "ambulance_headlight_warm", color: mambvHexLinear(0xf2, 0xec, 0xd8), roughness: 0.14, metallic: 0.05, emissive: whiteEm},
			mambvSlotLightAmber:    {name: "ambulance_beacon_amber", color: mambvHexLinear(0xe8, 0x92, 0x14), roughness: 0.18, metallic: 0.06, emissive: amberEm},
		}
	default: // modular
		return [mambvSlotCount]mambvMatSpec{
			mambvSlotBody:          {name: "ambulance_ems_gloss_white", color: mambvHexLinear(0xf2, 0xf4, 0xf8), roughness: 0.22, metallic: 0.06},
			mambvSlotStripePrimary: {name: "ambulance_ems_crimson_stripe", color: mambvHexLinear(0xc8, 0x1c, 0x24), roughness: 0.26, metallic: 0.05},
			mambvSlotStripeAccent:  {name: "ambulance_reflective_amber_stripe", color: mambvHexLinear(0xf2, 0x8c, 0x16), roughness: 0.24, metallic: 0.12},
			mambvSlotChrome:        {name: "ambulance_diamond_plate_chrome", color: mambvHexLinear(0xd0, 0xd6, 0xde), roughness: 0.20, metallic: 0.92},
			mambvSlotDarkTrim:      {name: "ambulance_matte_rubber_trim", color: mambvHexLinear(0x20, 0x23, 0x28), roughness: 0.74, metallic: 0.08},
			mambvSlotTire:          {name: "ambulance_rubber_tire", color: mambvHexLinear(0x18, 0x1a, 0x1d), roughness: 0.90, metallic: 0.02},
			mambvSlotGlass:         {name: "ambulance_tinted_windshield", color: mambvHexLinear(0x1a, 0x28, 0x36), roughness: 0.08, metallic: 0.22},
			mambvSlotInteriorWall:  {name: "ambulance_stainless_cabin", color: mambvHexLinear(0xdc, 0xe2, 0xe8), roughness: 0.44, metallic: 0.10},
			mambvSlotMattress:      {name: "ambulance_gurney_vinyl_orange", color: mambvHexLinear(0xc8, 0x48, 0x26), roughness: 0.58, metallic: 0.02},
			mambvSlotLightRed:      {name: "ambulance_lightbar_red", color: mambvHexLinear(0xdc, 0x1c, 0x26), roughness: 0.12, metallic: 0.06, emissive: redEm},
			mambvSlotLightBlue:     {name: "ambulance_lightbar_blue", color: mambvHexLinear(0x1a, 0x62, 0xee), roughness: 0.12, metallic: 0.06, emissive: blueEm},
			mambvSlotLightWhite:    {name: "ambulance_lightbar_white", color: mambvHexLinear(0xf6, 0xf8, 0xfc), roughness: 0.10, metallic: 0.05, emissive: whiteEm},
			mambvSlotLightAmber:    {name: "ambulance_flasher_amber", color: mambvHexLinear(0xf2, 0x9c, 0x16), roughness: 0.14, metallic: 0.06, emissive: amberEm},
		}
	}
}

type mambvSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mambvBuilder struct {
	subs [mambvSlotCount]mambvSubmesh
	rng  *mambvRNG
}

func mambvNewBuilder(seed int64) *mambvBuilder {
	return &mambvBuilder{
		rng: mambvNewRNG(seed),
	}
}

func (b *mambvBuilder) sub(slot mambvSlot) *mambvSubmesh {
	return &b.subs[slot]
}

// =============================================================================
// Top-Level Build & Export
// =============================================================================

func mambvBuild(opts mambvOptions) (*scenemodel.Built, mambvReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if !mambvValidStyle(style) {
		return nil, mambvReport{}, fmt.Errorf("gen mesh ambulance: unsupported style %q", opts.Style)
	}
	if opts.Width <= 0 || opts.Depth <= 0 || opts.Height <= 0 {
		return nil, mambvReport{}, fmt.Errorf("gen mesh ambulance: dimensions must be > 0")
	}

	b := mambvNewBuilder(opts.Seed)
	switch style {
	case "modular":
		mambvBuildModular(b, opts)
	case "euro":
		mambvBuildEuro(b, opts)
	case "field":
		mambvBuildField(b, opts)
	}

	// Ground the entire assembly cleanly so tires rest at minY == 0.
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

	palette := mambvPaletteForStyle(style, opts.Lit)
	var parts []scenemodel.Part
	var matNames []string
	for i := mambvSlot(0); i < mambvSlotCount; i++ {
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
				Indices:   authorwinding.FaceOutward(sub.positions, sub.normals, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, spec.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ambulance_van")
	if err := root.AddChild(node); err != nil {
		return nil, mambvReport{}, fmt.Errorf("gen mesh ambulance: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ambulance_van": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ambulance_van",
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

	rep := mambvReport{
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
		BoundsMin: mambvCleanVec3(bMin),
		BoundsMax: mambvCleanVec3(bMax),
	}
	return built, rep, nil
}

func mambvWriteGLB(outPath string, opts mambvOptions) (mambvReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mambvReport{}, errors.New("gen mesh ambulance: output path is required")
	}
	built, rep, err := mambvBuild(opts)
	if err != nil {
		return mambvReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mambvReport{}, fmt.Errorf("gen mesh ambulance: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mambvReport{}, fmt.Errorf("gen mesh ambulance: mkdir: %w", err)
	}
	if err := mambvWriteFileAtomic(outPath, glbBytes); err != nil {
		return mambvReport{}, fmt.Errorf("gen mesh ambulance: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Style 1: Modular — North American Type-I/III Box EMS Ambulance
// =============================================================================

func mambvBuildModular(b *mambvBuilder, opts mambvOptions) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	body := b.sub(mambvSlotBody)
	stripe := b.sub(mambvSlotStripePrimary)
	accent := b.sub(mambvSlotStripeAccent)
	chrome := b.sub(mambvSlotChrome)
	trim := b.sub(mambvSlotDarkTrim)
	glass := b.sub(mambvSlotGlass)
	lightRed := b.sub(mambvSlotLightRed)
	lightBlue := b.sub(mambvSlotLightBlue)
	lightWhite := b.sub(mambvSlotLightWhite)
	lightAmber := b.sub(mambvSlotLightAmber)

	wheelR := math.Min(H*0.148, D*0.068)
	wheelW := W * 0.115
	chassisY := wheelR * 0.92
	frontAxleZ := D * 0.30
	rearAxleZ := -D * 0.24

	// Heavy commercial frame rails, axles, and exhaust.
	mambvAddChassis(b, W*0.72, D*0.86, chassisY, wheelR, frontAxleZ, rearAxleZ)

	// Four wheels (rear axle wider dually stance).
	wheelPhase := b.rng.float64() * math.Pi * 2.0
	for _, side := range []float64{-1, 1} {
		mambvAddWheel(b, side*(W*0.44), wheelR, frontAxleZ, wheelR, wheelW, false, wheelPhase)
		mambvAddWheel(b, side*(W*0.43), wheelR, rearAxleZ, wheelR, wheelW*1.32, false, wheelPhase+0.4)
	}

	// ---- Modular Rear Patient Box (open-backed hollow shell) ----
	boxW := W
	boxZBack := -D * 0.47
	boxZFront := D * 0.14
	boxLen := boxZFront - boxZBack
	boxYBot := chassisY + 0.08
	boxYTop := H * 0.93
	boxH := boxYTop - boxYBot
	wallT := math.Max(0.075, W*0.036)

	mambvAddPatientBoxShell(b, boxW, boxYBot, boxYTop, boxZBack, boxZFront, wallT)

	// Cab-overhang brow above the cab roof with 5 forward warning flashers.
	browZFront := boxZFront + D*0.045
	browYBot := boxYBot + boxH*0.70
	body.addBox(0, (browYBot+boxYTop)*0.5, (boxZFront+browZFront)*0.5, boxW*0.98, boxYTop-browYBot, browZFront-boxZFront)
	for i := -2; i <= 2; i++ {
		fx := float64(i) * boxW * 0.18
		fy := browYBot + (boxYTop-browYBot)*0.52
		fz := browZFront + 0.015
		trim.addBox(fx, fy, fz-0.008, boxW*0.11, 0.10, 0.025)
		if i == 0 {
			lightWhite.addBox(fx, fy, fz+0.006, boxW*0.095, 0.075, 0.02)
		} else if i == -1 || i == 1 {
			lightBlue.addBox(fx, fy, fz+0.006, boxW*0.095, 0.075, 0.02)
		} else {
			lightRed.addBox(fx, fy, fz+0.006, boxW*0.095, 0.075, 0.02)
		}
	}

	// ---- High-Visibility EMS Livery Stripes & Side Lockers ----
	stripeY := boxYBot + boxH*0.44
	stripeH := boxH * 0.14
	for _, side := range []float64{-1, 1} {
		sx := side * (boxW*0.5 + 0.007)
		// Main crimson stripe + top/bottom reflective orange pinstripes.
		stripe.addBox(sx, stripeY, (boxZBack+boxZFront)*0.5, 0.014, stripeH, boxLen*0.98)
		accent.addBox(sx, stripeY+stripeH*0.5+0.028, (boxZBack+boxZFront)*0.5, 0.014, 0.036, boxLen*0.98)
		accent.addBox(sx, stripeY-stripeH*0.5-0.028, (boxZBack+boxZFront)*0.5, 0.014, 0.036, boxLen*0.98)

		// Lower chrome rub rail along patient box skirt.
		chrome.addBox(side*(boxW*0.5+0.018), boxYBot+0.09, (boxZBack+boxZFront)*0.5, 0.032, 0.06, boxLen*0.94)

		// Rear wheel arch flare + mudflap.
		trim.addBox(side*(boxW*0.5+0.022), wheelR*1.92, rearAxleZ, 0.045, 0.065, wheelR*2.35)
		trim.addBox(side*(boxW*0.45), wheelR*0.52, rearAxleZ-wheelR*1.12, wheelW*1.3, wheelR*0.65, 0.022)

		// Side equipment & oxygen compartment outlines with chrome latches.
		lockerZs := []float64{
			boxZFront - boxLen*0.16,
			boxZBack + boxLen*0.18,
		}
		for _, lz := range lockerZs {
			lW := boxLen * 0.22
			lH := boxH * 0.42
			ly := boxYBot + lH*0.5 + 0.13
			trim.addBox(side*(boxW*0.5+0.006), ly+lH*0.5, lz, 0.012, 0.016, lW)
			trim.addBox(side*(boxW*0.5+0.006), ly-lH*0.5, lz, 0.012, 0.016, lW)
			trim.addBox(side*(boxW*0.5+0.006), ly, lz-lW*0.5, 0.012, lH, 0.016)
			trim.addBox(side*(boxW*0.5+0.006), ly, lz+lW*0.5, 0.012, lH, 0.016)
			chrome.addBox(side*(boxW*0.5+0.018), ly-lH*0.12, lz, 0.024, 0.075, 0.11)
		}

		// Upper side scene floodlights (white) + corner red perimeter flashers.
		upperY := boxYTop - 0.15
		for _, fz := range []float64{boxZFront - 0.24, boxZBack + 0.24} {
			trim.addBox(side*(boxW*0.5+0.010), upperY, fz, 0.020, 0.10, 0.19)
			lightRed.addBox(side*(boxW*0.5+0.020), upperY, fz, 0.014, 0.075, 0.16)
		}
		for _, sz := range []float64{boxZFront - boxLen*0.33, boxZBack + boxLen*0.33} {
			trim.addBox(side*(boxW*0.5+0.010), upperY, sz, 0.020, 0.095, 0.18)
			lightWhite.addBox(side*(boxW*0.5+0.020), upperY, sz, 0.014, 0.070, 0.15)
		}
		// Side privacy window on patient box.
		winZ := (boxZBack + boxZFront) * 0.5
		winY := boxYBot + boxH*0.66
		trim.addBox(side*(boxW*0.5+0.009), winY, winZ, 0.018, boxH*0.24, boxLen*0.22)
		glass.addBox(side*(boxW*0.5+0.016), winY, winZ, 0.012, boxH*0.20, boxLen*0.19)
	}

	// ---- Front Commercial Cab ----
	cabW := W * 0.86
	cabZBack := boxZFront - 0.04
	cabZWindshieldBase := D * 0.34
	cabZFront := D * 0.48
	cabYBot := chassisY + 0.06
	hoodYTop := cabYBot + H*0.28
	cabYTop := boxYBot + boxH*0.72

	// Lower cab body (doors + cowl).
	body.addBox(0, (cabYBot+hoodYTop)*0.5, (cabZBack+cabZFront)*0.5, cabW, hoodYTop-cabYBot, cabZFront-cabZBack)
	// Slight sloped hood nose.
	body.addWedge(
		-cabW*0.49, cabW*0.49,
		hoodYTop-0.02, hoodYTop+0.09,
		cabZWindshieldBase, cabZFront, cabZFront-0.14,
	)
	// Upper cab greenhouse with raked windshield.
	body.addWedge(
		-cabW*0.48, cabW*0.48,
		hoodYTop, cabYTop,
		cabZBack, cabZWindshieldBase+0.04, cabZWindshieldBase-0.28,
	)

	// Raked tinted windshield panel + wipers.
	wsDx := cabZWindshieldBase + 0.055 - (cabZWindshieldBase - 0.265)
	wsDy := cabYTop - 0.06 - (hoodYTop + 0.06)
	wsLen := math.Hypot(wsDx, wsDy)
	wsPitch := math.Atan2(wsDx, wsDy)
	wsZMid := (cabZWindshieldBase + 0.055 + cabZWindshieldBase - 0.265) * 0.5
	wsYMid := (cabYTop - 0.06 + hoodYTop + 0.06) * 0.5
	glass.addBoxRotX(0, wsYMid, wsZMid+0.012, cabW*0.86, wsLen*0.92, 0.025, wsPitch)
	// Wiper arms.
	trim.addBox(-cabW*0.18, hoodYTop+0.12, cabZWindshieldBase+0.03, cabW*0.28, 0.024, 0.024)
	trim.addBox(cabW*0.18, hoodYTop+0.12, cabZWindshieldBase+0.03, cabW*0.28, 0.024, 0.024)

	// Cab side windows, crimson stripe continuation, handles, and towing mirrors.
	for _, side := range []float64{-1, 1} {
		cx := side * (cabW*0.5 + 0.010)
		glass.addBox(cx, (hoodYTop+cabYTop)*0.52, (cabZBack+cabZWindshieldBase)*0.48, 0.018, (cabYTop-hoodYTop)*0.68, (cabZWindshieldBase-cabZBack)*0.68)
		stripe.addBox(cx, stripeY-0.06, (cabZBack+cabZFront)*0.5, 0.014, stripeH*0.75, (cabZFront-cabZBack)*0.92)
		chrome.addBox(side*(cabW*0.5+0.02), hoodYTop-0.14, cabZBack+0.25, 0.028, 0.045, 0.13)

		// Front wheel arch flare.
		trim.addBox(side*(cabW*0.5+0.024), wheelR*1.90, frontAxleZ, 0.048, 0.06, wheelR*2.25)

		// Twin-arm towing mirror.
		mX := side * (cabW*0.5 + 0.16)
		mY := hoodYTop + 0.24
		mZ := cabZWindshieldBase - 0.14
		trim.addBox(side*(cabW*0.5+0.08), mY+0.09, mZ, 0.16, 0.024, 0.024)
		trim.addBox(side*(cabW*0.5+0.08), mY-0.09, mZ, 0.16, 0.024, 0.024)
		trim.addBox(mX, mY, mZ, 0.045, 0.26, 0.14)
	}

	// ---- Front Chrome Grille, Bumper, Headlights & Grille Strobes ----
	grilleY := cabYBot + (hoodYTop-cabYBot)*0.54
	grilleH := (hoodYTop - cabYBot) * 0.48
	grilleW := cabW * 0.56
	trim.addBox(0, grilleY, cabZFront+0.012, grilleW+0.04, grilleH+0.04, 0.03)
	chrome.addBox(0, grilleY+grilleH*0.5+0.018, cabZFront+0.024, grilleW+0.06, 0.032, 0.035)
	chrome.addBox(0, grilleY-grilleH*0.5-0.018, cabZFront+0.024, grilleW+0.06, 0.032, 0.035)
	for i := -4; i <= 4; i++ {
		chrome.addBox(float64(i)*grilleW*0.105, grilleY, cabZFront+0.026, 0.024, grilleH, 0.028)
	}
	// Recessed red/blue grille strobes.
	lightRed.addBox(-grilleW*0.28, grilleY, cabZFront+0.036, 0.13, 0.065, 0.022)
	lightBlue.addBox(grilleW*0.28, grilleY, cabZFront+0.036, 0.13, 0.065, 0.022)

	// Headlights & amber turn signals.
	for _, side := range []float64{-1, 1} {
		hx := side * cabW * 0.39
		trim.addBox(hx, grilleY+0.02, cabZFront+0.010, cabW*0.18, grilleH*0.62, 0.025)
		lightWhite.addBox(hx, grilleY+0.03, cabZFront+0.024, cabW*0.15, grilleH*0.42, 0.022)
		lightAmber.addBox(hx, grilleY-grilleH*0.30, cabZFront+0.024, cabW*0.15, grilleH*0.18, 0.022)
	}

	// Heavy chrome front bumper + tow hooks.
	bumpY := cabYBot + 0.08
	chrome.addBox(0, bumpY, cabZFront+0.09, cabW*1.04, 0.22, 0.18)
	trim.addBox(0, bumpY+0.11, cabZFront+0.09, cabW*1.02, 0.03, 0.16)
	trim.addBox(-cabW*0.26, bumpY-0.06, cabZFront+0.18, 0.055, 0.06, 0.08)
	trim.addBox(cabW*0.26, bumpY-0.06, cabZFront+0.18, 0.055, 0.06, 0.08)

	// ---- Roof Emergency Lightbars, HVAC Pods & Antenna ----
	mambvAddRoofLightbar(b, 0, cabYTop+0.085, cabZWindshieldBase-0.32, cabW*0.84, 0.12, 0.24)
	mambvAddRoofLightbar(b, 0, boxYTop+0.075, boxZBack+0.26, boxW*0.76, 0.10, 0.20)
	// Roof HVAC & vent pods.
	body.addBox(0, boxYTop+0.075, (boxZBack+boxZFront)*0.5+0.25, boxW*0.46, 0.15, boxLen*0.24)
	trim.addBox(0, boxYTop+0.155, (boxZBack+boxZFront)*0.5+0.25, boxW*0.38, 0.025, boxLen*0.18)
	// Whip antenna with deterministic slight lean from seed.
	antTilt := (b.rng.float64() - 0.5) * 0.16
	trim.addBoxRotX(boxW*0.34, boxYTop+0.26, boxZFront-0.35, 0.016, 0.52, 0.016, antTilt)

	// ---- Rear Diamond-Plate Step Bumper, Rear Lights & Twin Medical Doors ----
	stepZ := boxZBack - 0.15
	chrome.addBox(0, boxYBot-0.02, stepZ, boxW*1.02, 0.11, 0.28)
	for i := -5; i <= 5; i++ {
		trim.addBox(float64(i)*boxW*0.085, boxYBot+0.04, stepZ, 0.05, 0.016, 0.22)
	}
	// Rear pillar taillights & amber/red warning clusters.
	for _, side := range []float64{-1, 1} {
		px := side * (boxW*0.5 - wallT*0.5)
		lightRed.addBox(px, boxYBot+0.34, boxZBack-0.018, wallT*0.76, 0.24, 0.028)
		lightAmber.addBox(px, boxYBot+0.62, boxZBack-0.018, wallT*0.76, 0.14, 0.028)
		lightRed.addBox(px, boxYTop-0.18, boxZBack-0.018, wallT*0.76, 0.16, 0.028)
		// Reflective rear chevron accents.
		accent.addBox(px, boxYBot+0.12, boxZBack-0.014, wallT*0.80, 0.14, 0.018)
	}

	// Interior medical bay + wheeled stretcher cot + twin rear doors.
	mambvAddMedicalInterior(b, boxW-wallT*2.0, boxYBot+wallT, boxYTop-wallT, boxZBack+wallT, boxZFront-wallT, opts.Open)
	mambvAddRearTwinDoors(b, boxW-wallT*2.0, boxYBot+wallT*0.5, boxYTop-wallT*0.7, boxZBack, opts.Open, "modular")
}

// =============================================================================
// Style 2: Euro — European High-Roof Battenburg Paramedic Response Van
// =============================================================================

func mambvBuildEuro(b *mambvBuilder, opts mambvOptions) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	body := b.sub(mambvSlotBody)
	green := b.sub(mambvSlotStripePrimary)
	whiteRoof := b.sub(mambvSlotStripeAccent)
	chrome := b.sub(mambvSlotChrome)
	trim := b.sub(mambvSlotDarkTrim)
	glass := b.sub(mambvSlotGlass)
	lightRed := b.sub(mambvSlotLightRed)
	lightBlue := b.sub(mambvSlotLightBlue)
	lightWhite := b.sub(mambvSlotLightWhite)
	lightAmber := b.sub(mambvSlotLightAmber)

	wheelR := math.Min(H*0.142, D*0.065)
	wheelW := W * 0.11
	chassisY := wheelR * 0.86
	frontAxleZ := D * 0.30
	rearAxleZ := -D * 0.25

	mambvAddChassis(b, W*0.70, D*0.86, chassisY, wheelR, frontAxleZ, rearAxleZ)

	wheelPhase := b.rng.float64() * math.Pi * 2.0
	for _, side := range []float64{-1, 1} {
		mambvAddWheel(b, side*(W*0.44), wheelR, frontAxleZ, wheelR, wheelW, false, wheelPhase)
		mambvAddWheel(b, side*(W*0.44), wheelR, rearAxleZ, wheelR, wheelW, false, wheelPhase+0.6)
	}

	// ---- Integrated Unibody High-Roof Cargo/Patient Shell ----
	bodyZBack := -D * 0.47
	cabSplitZ := D * 0.18
	noseZ := D * 0.48
	bodyYBot := chassisY + 0.05
	beltY := bodyYBot + H*0.40
	roofLineY := H * 0.84
	highRoofY := H * 0.96
	wallT := math.Max(0.07, W*0.034)

	// Open-backed patient compartment shell up to roofLineY.
	mambvAddPatientBoxShell(b, W, bodyYBot, roofLineY, bodyZBack, cabSplitZ, wallT)

	// Clean white Euro high-roof cap tapered slightly inward.
	whiteRoof.addBox(0, (roofLineY+highRoofY)*0.5, (bodyZBack+cabSplitZ)*0.5, W*0.92, highRoofY-roofLineY, cabSplitZ-bodyZBack)
	// Aerodynamic sloped front high-roof fairing above windshield.
	whiteRoof.addWedge(
		-W*0.46, W*0.46,
		roofLineY-0.02, highRoofY,
		cabSplitZ, cabSplitZ+D*0.12, cabSplitZ+0.02,
	)

	// Integrated flush blue-and-white LED strobe fairing on front roof brow.
	browZ := cabSplitZ + D*0.10
	browY := roofLineY + (highRoofY-roofLineY)*0.45
	trim.addBox(0, browY, browZ, W*0.76, 0.12, 0.10)
	lightBlue.addBox(-W*0.24, browY, browZ+0.045, W*0.22, 0.085, 0.04)
	lightWhite.addBox(0, browY, browZ+0.045, W*0.18, 0.085, 0.04)
	lightBlue.addBox(W*0.24, browY, browZ+0.045, W*0.22, 0.085, 0.04)

	// Rear roof spoiler strobe bar (blue/amber/blue).
	trim.addBox(0, highRoofY-0.06, bodyZBack-0.02, W*0.74, 0.10, 0.07)
	lightBlue.addBox(-W*0.24, highRoofY-0.06, bodyZBack-0.055, W*0.20, 0.07, 0.025)
	lightAmber.addBox(0, highRoofY-0.06, bodyZBack-0.055, W*0.20, 0.07, 0.025)
	lightBlue.addBox(W*0.24, highRoofY-0.06, bodyZBack-0.055, W*0.20, 0.07, 0.025)

	// ---- Integrated Aerodynamic Front Cab ----
	cabLowerH := beltY - bodyYBot
	body.addBox(0, (bodyYBot+beltY)*0.5, (cabSplitZ+noseZ-0.14)*0.5, W*0.97, cabLowerH, (noseZ-0.14)-cabSplitZ)
	// Short sloped Euro Sprinter nose.
	body.addWedge(
		-W*0.485, W*0.485,
		bodyYBot+0.06, beltY,
		noseZ-0.16, noseZ, noseZ-0.22,
	)
	// Steep raked cab greenhouse.
	body.addWedge(
		-W*0.47, W*0.47,
		beltY-0.02, roofLineY,
		cabSplitZ-0.02, noseZ-0.20, cabSplitZ+D*0.10,
	)

	// Raked tinted windshield.
	wsZBot := noseZ - 0.19
	wsZTop := cabSplitZ + D*0.11
	wsDz := wsZBot - wsZTop
	wsDy := roofLineY - 0.06 - (beltY + 0.04)
	wsLen := math.Hypot(wsDz, wsDy)
	wsPitch := math.Atan2(wsDz, wsDy)
	glass.addBoxRotX(0, (beltY+0.04+roofLineY-0.06)*0.5, (wsZBot+wsZTop)*0.5+0.015, W*0.86, wsLen*0.92, 0.025, wsPitch)

	// ---- High-Visibility Battenburg Checkerboard Flanks ----
	checkCols := 8
	checkZ0 := bodyZBack + 0.24
	checkZ1 := noseZ - 0.36
	cellL := (checkZ1 - checkZ0) / float64(checkCols)
	rowH := H * 0.105
	rowY0 := bodyYBot + H*0.16
	for _, side := range []float64{-1, 1} {
		sx := side * (W*0.5 + 0.008)
		for c := 0; c < checkCols; c++ {
			cz := checkZ0 + (float64(c)+0.5)*cellL
			for r := 0; r < 2; r++ {
				if (c+r)%2 == 0 {
					green.addBox(sx, rowY0+(float64(r)+0.5)*rowH, cz, 0.014, rowH*0.92, cellL*0.92)
				}
			}
		}
		// Side cab window + rear side frosted window.
		glass.addBox(side*(W*0.485+0.01), (beltY+roofLineY)*0.5, (cabSplitZ+wsZBot)*0.48, 0.018, (roofLineY-beltY)*0.66, (wsZBot-cabSplitZ)*0.62)
		trim.addBox(side*(W*0.5+0.008), beltY+H*0.15, (bodyZBack+cabSplitZ)*0.5+0.25, 0.016, H*0.20, (cabSplitZ-bodyZBack)*0.26)
		glass.addBox(side*(W*0.5+0.015), beltY+H*0.15, (bodyZBack+cabSplitZ)*0.5+0.25, 0.012, H*0.17, (cabSplitZ-bodyZBack)*0.23)

		// Lower dark rub strip & wheel arches.
		trim.addBox(side*(W*0.5+0.012), bodyYBot+0.08, (bodyZBack+noseZ-0.25)*0.5, 0.024, 0.14, (noseZ-0.25)-bodyZBack)
		trim.addBox(side*(W*0.5+0.020), wheelR*1.88, frontAxleZ, 0.042, 0.055, wheelR*2.25)
		trim.addBox(side*(W*0.5+0.020), wheelR*1.88, rearAxleZ, 0.042, 0.055, wheelR*2.25)

		// Sleek side mirrors with amber repeater.
		mX := side * (W*0.5 + 0.14)
		mY := beltY + 0.18
		mZ := cabSplitZ + 0.24
		trim.addBox(side*(W*0.5+0.07), mY, mZ, 0.14, 0.04, 0.04)
		trim.addBox(mX, mY+0.04, mZ, 0.05, 0.24, 0.13)
		lightAmber.addBox(mX, mY+0.04, mZ+0.066, 0.04, 0.035, 0.015)

		// Sliding door handle on right / locker handle on left.
		chrome.addBox(side*(W*0.5+0.018), beltY-0.08, cabSplitZ-0.32, 0.024, 0.042, 0.14)
	}

	// ---- Front Grille, Bumper, Headlights & Blue Grille Strobes ----
	grilleY := bodyYBot + cabLowerH*0.44
	trim.addBox(0, grilleY, noseZ-0.01, W*0.52, cabLowerH*0.36, 0.06)
	chrome.addBox(0, grilleY+0.04, noseZ+0.02, W*0.46, 0.028, 0.024)
	chrome.addBox(0, grilleY-0.04, noseZ+0.02, W*0.46, 0.028, 0.024)
	lightBlue.addBox(-W*0.14, grilleY, noseZ+0.028, 0.12, 0.055, 0.022)
	lightBlue.addBox(W*0.14, grilleY, noseZ+0.028, 0.12, 0.055, 0.022)

	for _, side := range []float64{-1, 1} {
		hx := side * W * 0.36
		lightWhite.addBox(hx, grilleY+0.05, noseZ-0.01, W*0.17, 0.13, 0.045)
		lightAmber.addBox(hx, grilleY-0.04, noseZ-0.01, W*0.17, 0.045, 0.045)
	}
	// Front dark molded bumper.
	trim.addBox(0, bodyYBot+0.09, noseZ+0.02, W*0.99, 0.22, 0.16)

	// ---- Rear Low Step, Tail Columns, Interior Bay & Barn Doors ----
	trim.addBox(0, bodyYBot+0.02, bodyZBack-0.11, W*0.98, 0.12, 0.22)
	chrome.addBox(0, bodyYBot+0.085, bodyZBack-0.11, W*0.84, 0.018, 0.18)

	for _, side := range []float64{-1, 1} {
		px := side * (W*0.5 - wallT*0.5)
		lightRed.addBox(px, bodyYBot+0.55, bodyZBack-0.016, wallT*0.76, 0.42, 0.026)
		lightAmber.addBox(px, bodyYBot+0.84, bodyZBack-0.016, wallT*0.76, 0.14, 0.026)
		lightWhite.addBox(px, bodyYBot+0.26, bodyZBack-0.016, wallT*0.76, 0.10, 0.026)
	}

	// Roof low-profile AC pod + antenna.
	whiteRoof.addBox(0, highRoofY+0.05, (bodyZBack+cabSplitZ)*0.5, W*0.44, 0.10, (cabSplitZ-bodyZBack)*0.22)
	antTilt := (b.rng.float64() - 0.5) * 0.14
	trim.addBoxRotX(-W*0.26, highRoofY+0.22, cabSplitZ-0.25, 0.014, 0.44, 0.014, antTilt)

	mambvAddMedicalInterior(b, W-wallT*2.0, bodyYBot+wallT, roofLineY-wallT, bodyZBack+wallT, cabSplitZ-wallT, opts.Open)
	mambvAddRearTwinDoors(b, W-wallT*2.0, bodyYBot+wallT*0.5, roofLineY-wallT*0.5, bodyZBack, opts.Open, "euro")
}

// =============================================================================
// Style 3: Field — 4x4 Military / Expedition Off-Road Field Ambulance
// =============================================================================

func mambvBuildField(b *mambvBuilder, opts mambvOptions) {
	W := opts.Width
	D := opts.Depth
	H := opts.Height

	body := b.sub(mambvSlotBody)
	whitePanel := b.sub(mambvSlotStripePrimary)
	redCross := b.sub(mambvSlotStripeAccent)
	steel := b.sub(mambvSlotChrome)
	trim := b.sub(mambvSlotDarkTrim)
	glass := b.sub(mambvSlotGlass)
	lightRed := b.sub(mambvSlotLightRed)
	lightWhite := b.sub(mambvSlotLightWhite)
	lightAmber := b.sub(mambvSlotLightAmber)

	// Lifted 4x4 suspension & oversized knobby off-road tires.
	wheelR := math.Min(H*0.185, D*0.082)
	wheelW := W * 0.145
	chassisY := wheelR * 1.18
	frontAxleZ := D * 0.30
	rearAxleZ := -D * 0.25

	mambvAddChassis(b, W*0.70, D*0.86, chassisY, wheelR, frontAxleZ, rearAxleZ)

	wheelPhase := b.rng.float64() * math.Pi * 2.0
	for _, side := range []float64{-1, 1} {
		mambvAddWheel(b, side*(W*0.44), wheelR, frontAxleZ, wheelR, wheelW, true, wheelPhase)
		mambvAddWheel(b, side*(W*0.44), wheelR, rearAxleZ, wheelR, wheelW, true, wheelPhase+0.5)
	}

	// ---- Rear Military Steel Medical Shelter Box ----
	boxW := W * 0.98
	boxZBack := -D * 0.46
	boxZFront := D * 0.11
	boxLen := boxZFront - boxZBack
	boxYBot := chassisY + 0.08
	boxYTop := H * 0.88
	boxH := boxYTop - boxYBot
	wallT := math.Max(0.08, W*0.038)

	mambvAddPatientBoxShell(b, boxW, boxYBot, boxYTop, boxZBack, boxZFront, wallT)

	// Bolted steel corner reinforcements + Red Cross emblem panels on both sides.
	emblemSize := math.Min(boxH*0.52, boxLen*0.30)
	emblemY := boxYBot + boxH*0.56
	emblemZ := (boxZBack + boxZFront) * 0.5
	for _, side := range []float64{-1, 1} {
		sx := side * (boxW*0.5 + 0.010)
		// Corner angle iron strips.
		trim.addBox(side*(boxW*0.5+0.008), (boxYBot+boxYTop)*0.5, boxZBack+0.03, 0.025, boxH, 0.06)
		trim.addBox(side*(boxW*0.5+0.008), (boxYBot+boxYTop)*0.5, boxZFront-0.03, 0.025, boxH, 0.06)
		trim.addBox(side*(boxW*0.5+0.008), boxYTop-0.03, (boxZBack+boxZFront)*0.5, 0.025, 0.06, boxLen)

		// White emblem square + bold crimson Red Cross.
		whitePanel.addBox(sx, emblemY, emblemZ, 0.014, emblemSize, emblemSize)
		redCross.addBox(sx+side*0.008, emblemY, emblemZ, 0.012, emblemSize*0.72, emblemSize*0.24)
		redCross.addBox(sx+side*0.008, emblemY, emblemZ, 0.012, emblemSize*0.24, emblemSize*0.72)

		// Underbody stowage / jerry-can rack ahead of rear wheel.
		trim.addBox(side*(boxW*0.44), chassisY-0.06, boxZFront-0.42, 0.24, 0.34, 0.56)
		steel.addBox(side*(boxW*0.46), chassisY-0.06, boxZFront-0.42, 0.22, 0.28, 0.20)
	}

	// ---- Rugged Angular 4x4 Cab ----
	cabW := W * 0.88
	cabZBack := boxZFront - 0.02
	cabZWind := D * 0.31
	cabZFront := D * 0.47
	cabYBot := chassisY + 0.06
	hoodYTop := cabYBot + H*0.25
	cabYTop := boxYBot + boxH*0.80

	// Cab lower tub + angular flat hood.
	body.addBox(0, (cabYBot+hoodYTop)*0.5, (cabZBack+cabZFront)*0.5, cabW, hoodYTop-cabYBot, cabZFront-cabZBack)
	body.addBox(0, (hoodYTop+cabYTop)*0.5, (cabZBack+cabZWind)*0.5, cabW*0.96, cabYTop-hoodYTop, cabZWind-cabZBack)

	// Hood engine louvers.
	for i := 0; i < 4; i++ {
		lz := cabZWind + 0.16 + float64(i)*0.14
		if lz < cabZFront-0.12 {
			trim.addBox(0, hoodYTop+0.012, lz, cabW*0.58, 0.02, 0.06)
		}
	}

	// Split two-piece military windshield + brow sun visor.
	wsZ := cabZWind + 0.012
	wsY := (hoodYTop + cabYTop) * 0.52
	wsH := (cabYTop - hoodYTop) * 0.68
	glass.addBox(-cabW*0.23, wsY, wsZ, cabW*0.38, wsH, 0.024)
	glass.addBox(cabW*0.23, wsY, wsZ, cabW*0.38, wsH, 0.024)
	trim.addBox(0, wsY, wsZ+0.008, 0.055, wsH+0.04, 0.03)
	// Sun visor over windshield.
	body.addBoxRotX(0, cabYTop-0.03, cabZWind+0.12, cabW*0.94, 0.035, 0.24, 0.25)

	// Cab side windows, fender flares, mirrors, and right-side snorkel intake.
	for _, side := range []float64{-1, 1} {
		glass.addBox(side*(cabW*0.48+0.01), wsY, (cabZBack+cabZWind)*0.5, 0.018, wsH, (cabZWind-cabZBack)*0.64)
		trim.addBox(side*(cabW*0.5+0.06), wheelR*2.05, frontAxleZ, 0.14, 0.055, wheelR*2.35)
		// Rugged mirror.
		trim.addBox(side*(cabW*0.5+0.09), wsY, cabZWind-0.08, 0.18, 0.028, 0.028)
		trim.addBox(side*(cabW*0.5+0.16), wsY, cabZWind-0.08, 0.045, 0.24, 0.12)
	}
	// Right-side A-pillar air intake snorkel.
	trim.addCylinderY(cabW*0.5+0.05, (hoodYTop+cabYTop)*0.5+0.06, cabZWind-0.05, 0.045, cabYTop-hoodYTop+0.18, 10)
	trim.addBox(cabW*0.5+0.05, cabYTop+0.14, cabZWind-0.02, 0.10, 0.09, 0.14)

	// ---- Front Steel Bull-Bar, Armored Grille & Round Headlights ----
	grilleY := cabYBot + (hoodYTop-cabYBot)*0.56
	trim.addBox(0, grilleY, cabZFront+0.015, cabW*0.54, (hoodYTop-cabYBot)*0.44, 0.035)
	for i := -3; i <= 3; i++ {
		steel.addBox(float64(i)*cabW*0.075, grilleY, cabZFront+0.032, 0.022, (hoodYTop-cabYBot)*0.42, 0.025)
	}
	// Round armored headlights + amber indicators.
	for _, side := range []float64{-1, 1} {
		hx := side * cabW * 0.36
		trim.addCylinderZ(hx, grilleY+0.02, cabZFront+0.018, 0.095, 0.04, 14)
		lightWhite.addCylinderZ(hx, grilleY+0.02, cabZFront+0.032, 0.078, 0.025, 14)
		lightAmber.addBox(side*cabW*0.44, grilleY-0.09, cabZFront+0.022, 0.07, 0.045, 0.025)
	}
	// Heavy front steel bumper + brush guard bull-bar + winch drum.
	bumpY := cabYBot + 0.06
	steel.addBox(0, bumpY, cabZFront+0.11, cabW*1.06, 0.20, 0.22)
	trim.addCylinderX(0, bumpY+0.06, cabZFront+0.16, 0.065, 0.28, 12)
	// Vertical bull-bar uprights & upper crossbar.
	for _, side := range []float64{-1, 1} {
		trim.addBox(side*cabW*0.26, bumpY+0.26, cabZFront+0.18, 0.045, 0.42, 0.045)
	}
	trim.addBox(0, bumpY+0.44, cabZFront+0.18, cabW*0.92, 0.045, 0.045)
	trim.addBox(0, bumpY+0.26, cabZFront+0.18, cabW*0.92, 0.035, 0.035)

	// ---- Roof Expedition Rack, Spare Tire, Stowage Crate & Emergency Beacons ----
	rackY := boxYTop + 0.11
	rackW := boxW * 0.90
	rackL := boxLen * 0.86
	rackZ := (boxZBack + boxZFront) * 0.5
	// Rack perimeter frame + stanchions.
	trim.addBox(-rackW*0.5, rackY, rackZ, 0.04, 0.04, rackL)
	trim.addBox(rackW*0.5, rackY, rackZ, 0.04, 0.04, rackL)
	trim.addBox(0, rackY, rackZ-rackL*0.5, rackW, 0.04, 0.04)
	trim.addBox(0, rackY, rackZ+rackL*0.5, rackW, 0.04, 0.04)
	for _, side := range []float64{-1, 1} {
		for _, sz := range []float64{rackZ - rackL*0.42, rackZ, rackZ + rackL*0.42} {
			trim.addBox(side*rackW*0.48, boxYTop+0.055, sz, 0.04, 0.11, 0.04)
		}
	}
	// Mounted roof spare tire (lying flat in rack).
	spareR := wheelR * 0.82
	spareX := -rackW * 0.14
	spareZ := rackZ - rackL*0.18
	b.sub(mambvSlotTire).addCylinderY(spareX, boxYTop+0.14, spareZ, spareR, wheelW*0.88, 18)
	steel.addCylinderY(spareX, boxYTop+0.15, spareZ, spareR*0.52, wheelW*0.90, 12)
	// Roof medical supply crate.
	crateX := rackW * 0.22
	crateZ := rackZ + rackL*0.20
	body.addBox(crateX, boxYTop+0.16, crateZ, rackW*0.36, 0.24, rackL*0.30)
	trim.addBox(crateX, boxYTop+0.28, crateZ, rackW*0.38, 0.03, rackL*0.32)

	// Twin cab roof rotating emergency beacons (amber & red).
	for _, side := range []float64{-1, 1} {
		bx := side * cabW * 0.30
		bz := cabZWind - 0.18
		trim.addCylinderY(bx, cabYTop+0.03, bz, 0.075, 0.06, 12)
		if side < 0 {
			lightRed.addCylinderY(bx, cabYTop+0.11, bz, 0.068, 0.11, 12)
		} else {
			lightAmber.addCylinderY(bx, cabYTop+0.11, bz, 0.068, 0.11, 12)
		}
	}
	// Whip comms antenna.
	antTilt := (b.rng.float64() - 0.5) * 0.18
	trim.addBoxRotX(boxW*0.44, boxYTop+0.36, boxZBack+0.22, 0.016, 0.72, 0.016, antTilt)

	// ---- Rear Heavy Steel Step, Taillights, Interior & Twin Field Doors ----
	steel.addBox(0, boxYBot-0.06, boxZBack-0.14, boxW*0.96, 0.12, 0.26)
	for _, side := range []float64{-1, 1} {
		px := side * (boxW*0.5 - wallT*0.5)
		trim.addBox(side*boxW*0.34, boxYBot-0.12, boxZBack-0.26, 0.06, 0.06, 0.08)
		lightRed.addBox(px, boxYBot+0.30, boxZBack-0.018, wallT*0.76, 0.16, 0.028)
		lightAmber.addBox(px, boxYBot+0.50, boxZBack-0.018, wallT*0.76, 0.12, 0.028)
	}

	mambvAddMedicalInterior(b, boxW-wallT*2.0, boxYBot+wallT, boxYTop-wallT, boxZBack+wallT, boxZFront-wallT, opts.Open)
	mambvAddRearTwinDoors(b, boxW-wallT*2.0, boxYBot+wallT*0.5, boxYTop-wallT*0.6, boxZBack, opts.Open, "field")
}

// =============================================================================
// Shared Vehicle Sub-Assemblies (Chassis, Wheels, Patient Box, Interior, Doors)
// =============================================================================

func mambvAddChassis(b *mambvBuilder, frameW, frameL, chassisY, wheelR, frontAxleZ, rearAxleZ float64) {
	trim := b.sub(mambvSlotDarkTrim)
	chrome := b.sub(mambvSlotChrome)

	// Longitudinal ladder frame rails.
	railH := 0.14
	railW := 0.10
	for _, side := range []float64{-1, 1} {
		trim.addBox(side*frameW*0.38, chassisY, 0, railW, railH, frameL)
	}
	// Crossmembers & central underbody floor pan.
	trim.addBox(0, chassisY+0.02, 0, frameW*0.80, 0.06, frameL*0.88)
	// Front & rear solid axles + differential pumpkin.
	trim.addCylinderX(0, wheelR, frontAxleZ, 0.055, frameW*1.12, 10)
	trim.addCylinderX(0, wheelR, rearAxleZ, 0.062, frameW*1.12, 10)
	trim.addBox(0, wheelR, rearAxleZ, 0.22, 0.20, 0.22)
	// Exhaust tailpipe exiting behind rear axle.
	chrome.addCylinderZ(frameW*0.32, chassisY-0.06, rearAxleZ-0.65, 0.035, 0.85, 10)
}

func mambvAddWheel(b *mambvBuilder, cx, cy, cz, radius, width float64, knobby bool, phase float64) {
	tire := b.sub(mambvSlotTire)
	rim := b.sub(mambvSlotChrome)
	trim := b.sub(mambvSlotDarkTrim)

	// Main rubber tire barrel.
	tire.addCylinderX(cx, cy, cz, radius, width, 24)
	// Sidewall bevel shoulders.
	tire.addCylinderX(cx, cy, cz, radius*0.92, width*1.04, 24)

	// Optional knobby off-road tread blocks.
	if knobby {
		lugCount := 16
		for i := 0; i < lugCount; i++ {
			ang := phase + float64(i)*2.0*math.Pi/float64(lugCount)
			ly := cy + math.Sin(ang)*(radius-0.01)
			lz := cz + math.Cos(ang)*(radius-0.01)
			tire.addBoxRotX(cx, ly, lz, width*0.88, 0.045, 0.075, -ang)
		}
	}

	// Metallic wheel rim & center hub cap.
	rimR := radius * 0.56
	rim.addCylinderX(cx, cy, cz, rimR, width*1.06, 18)
	trim.addCylinderX(cx, cy, cz, rimR*0.82, width*1.08, 18)
	rim.addCylinderX(cx, cy, cz, rimR*0.36, width*1.12, 14)

	// 6 lug nuts on the outer face.
	outSign := 1.0
	if cx < 0 {
		outSign = -1.0
	}
	lugX := cx + outSign*(width*0.55)
	for i := 0; i < 6; i++ {
		ang := phase + float64(i)*math.Pi/3.0
		ly := cy + math.Sin(ang)*rimR*0.58
		lz := cz + math.Cos(ang)*rimR*0.58
		rim.addCylinderX(lugX, ly, lz, radius*0.045, 0.03, 6)
	}
}

func mambvAddPatientBoxShell(b *mambvBuilder, boxW, yBot, yTop, zBack, zFront, wallT float64) {
	body := b.sub(mambvSlotBody)
	boxLen := zFront - zBack
	boxH := yTop - yBot
	yMid := (yBot + yTop) * 0.5
	zMid := (zBack + zFront) * 0.5

	// Floor slab.
	body.addBox(0, yBot+wallT*0.5, zMid, boxW, wallT, boxLen)
	// Roof slab.
	body.addBox(0, yTop-wallT*0.5, zMid, boxW, wallT, boxLen)
	// Left & right side walls.
	body.addBox(-boxW*0.5+wallT*0.5, yMid, zMid, wallT, boxH-wallT*2.0, boxLen)
	body.addBox(boxW*0.5-wallT*0.5, yMid, zMid, wallT, boxH-wallT*2.0, boxLen)
	// Front bulkhead separating patient bay from cab.
	body.addBox(0, yMid, zFront-wallT*0.5, boxW-wallT*2.0, boxH-wallT*2.0, wallT)
}

func mambvAddRoofLightbar(b *mambvBuilder, cx, cy, cz, barW, barH, barD float64) {
	trim := b.sub(mambvSlotDarkTrim)
	lightRed := b.sub(mambvSlotLightRed)
	lightWhite := b.sub(mambvSlotLightWhite)
	lightBlue := b.sub(mambvSlotLightBlue)

	// Mounting feet & dark aluminum base extrusion.
	trim.addBox(cx-barW*0.36, cy-barH*0.52, cz, 0.08, barH*0.45, barD*0.82)
	trim.addBox(cx+barW*0.36, cy-barH*0.52, cz, 0.08, barH*0.45, barD*0.82)
	trim.addBox(cx, cy-barH*0.30, cz, barW, barH*0.24, barD*0.92)
	trim.addBox(cx, cy+barH*0.36, cz, barW*0.98, barH*0.18, barD*0.88)

	// 5 LED lens segments: Red | White | Blue/White | White | Blue (classic EMS split).
	segW := barW / 5.0
	lensH := barH * 0.62
	lightRed.addBox(cx-segW*2.0, cy+barH*0.04, cz, segW*0.94, lensH, barD)
	lightRed.addBox(cx-segW*1.0, cy+barH*0.04, cz, segW*0.94, lensH, barD)
	lightWhite.addBox(cx, cy+barH*0.04, cz, segW*0.94, lensH, barD)
	lightBlue.addBox(cx+segW*1.0, cy+barH*0.04, cz, segW*0.94, lensH, barD)
	lightBlue.addBox(cx+segW*2.0, cy+barH*0.04, cz, segW*0.94, lensH, barD)
}

func mambvAddMedicalInterior(b *mambvBuilder, innerW, floorY, ceilY, zBack, zFront float64, open bool) {
	wall := b.sub(mambvSlotInteriorWall)
	chrome := b.sub(mambvSlotChrome)
	trim := b.sub(mambvSlotDarkTrim)
	pad := b.sub(mambvSlotMattress)
	lightWhite := b.sub(mambvSlotLightWhite)
	lightRed := b.sub(mambvSlotLightRed)

	bayLen := zFront - zBack
	bayH := ceilY - floorY
	zMid := (zBack + zFront) * 0.5

	// Clinical interior floor & overhead LED dome light strip.
	wall.addBox(0, floorY+0.015, zMid, innerW, 0.03, bayLen)
	lightWhite.addBox(0, ceilY-0.025, zMid, innerW*0.26, 0.03, bayLen*0.64)
	// Overhead stainless ceiling grab rail.
	chrome.addCylinderZ(0, ceilY-0.12, zMid, 0.018, bayLen*0.72, 10)
	chrome.addCylinderY(0, ceilY-0.06, zBack+bayLen*0.20, 0.015, 0.12, 8)
	chrome.addCylinderY(0, ceilY-0.06, zFront-bayLen*0.20, 0.015, 0.12, 8)

	// Left-side (-X) medical action-area cabinets & supply drawers.
	cabD := innerW * 0.22
	cabX := -innerW*0.5 + cabD*0.5
	wall.addBox(cabX, floorY+bayH*0.44, zMid, cabD, bayH*0.84, bayLen*0.86)
	for i := 0; i < 3; i++ {
		dz := zBack + bayLen*(0.24+float64(i)*0.26)
		trim.addBox(cabX+cabD*0.5+0.008, floorY+bayH*0.24, dz, 0.016, bayH*0.18, bayLen*0.22)
		chrome.addBox(cabX+cabD*0.5+0.022, floorY+bayH*0.24, dz, 0.018, 0.025, 0.10)
	}
	// Front-corner compressed oxygen cylinder (emerald/steel tank).
	chrome.addCylinderY(-innerW*0.32, floorY+0.42, zFront-0.22, 0.095, 0.78, 12)
	lightRed.addCylinderY(-innerW*0.32, floorY+0.84, zFront-0.22, 0.045, 0.10, 10)

	// Right-side (+X) paramedic squad bench with padded cushion.
	benchW := innerW * 0.24
	benchX := innerW*0.5 - benchW*0.5
	benchH := 0.42
	wall.addBox(benchX, floorY+benchH*0.5, zMid, benchW, benchH, bayLen*0.78)
	pad.addBox(benchX, floorY+benchH+0.04, zMid, benchW*0.96, 0.08, bayLen*0.76)
	pad.addBox(innerW*0.5-0.04, floorY+benchH+0.26, zMid, 0.07, 0.34, bayLen*0.74)

	// ---- Stainless Wheeled Stretcher / Gurney Cot ----
	cotW := math.Min(0.62, innerW*0.38)
	cotL := math.Min(1.95, bayLen*0.74)
	cotX := -innerW * 0.04
	cotZ := zMid - bayLen*0.04
	if open {
		// Roll cot slightly toward the open rear doorway for clear visibility.
		cotZ = zBack + cotL*0.48 - 0.10
	}
	cotFrameY := floorY + 0.56

	// Tubular stainless mattress deck frame.
	chrome.addBox(cotX, cotFrameY, cotZ, cotW, 0.045, cotL)
	// Padded rescue mattress + slightly raised headrest pillow.
	pad.addBox(cotX, cotFrameY+0.075, cotZ, cotW*0.94, 0.11, cotL*0.96)
	pad.addBoxRotX(cotX, cotFrameY+0.16, cotZ+cotL*0.34, cotW*0.90, 0.09, cotL*0.26, -0.32)

	// Hinged chrome side safety rails.
	for _, side := range []float64{-1, 1} {
		rx := cotX + side*(cotW*0.5+0.015)
		chrome.addCylinderZ(rx, cotFrameY+0.22, cotZ, 0.014, cotL*0.58, 8)
		chrome.addCylinderY(rx, cotFrameY+0.11, cotZ-cotL*0.24, 0.012, 0.22, 8)
		chrome.addCylinderY(rx, cotFrameY+0.11, cotZ+cotL*0.24, 0.012, 0.22, 8)
	}

	// X-scissor undercarriage legs + 4 caster wheels resting on bay floor.
	legSpanZ := cotL * 0.34
	legH := cotFrameY - (floorY + 0.09)
	for _, side := range []float64{-1, 1} {
		lx := cotX + side*cotW*0.38
		chrome.addBoxRotX(lx, floorY+0.09+legH*0.5, cotZ, 0.028, math.Hypot(legH, legSpanZ*1.6), 0.028, 0.68)
		chrome.addBoxRotX(lx, floorY+0.09+legH*0.5, cotZ, 0.028, math.Hypot(legH, legSpanZ*1.6), 0.028, -0.68)
		for _, ez := range []float64{-legSpanZ, legSpanZ} {
			trim.addCylinderX(lx, floorY+0.075, cotZ+ez, 0.06, 0.032, 10)
		}
	}
}

func mambvAddRearTwinDoors(b *mambvBuilder, openingW, yBot, yTop, zBack float64, open bool, style string) {
	body := b.sub(mambvSlotBody)
	stripe := b.sub(mambvSlotStripePrimary)
	accent := b.sub(mambvSlotStripeAccent)
	chrome := b.sub(mambvSlotChrome)
	trim := b.sub(mambvSlotDarkTrim)
	glass := b.sub(mambvSlotGlass)

	doorW := openingW*0.5 - 0.012
	doorH := yTop - yBot
	doorT := 0.065
	yMid := (yBot + yTop) * 0.5

	// Left door hinges at x = -openingW/2, right door hinges at x = +openingW/2.
	for _, side := range []float64{-1, 1} {
		hingeX := side * openingW * 0.5
		hingeZ := zBack

		// Closed door sits along X toward center (u in [0, doorW] inward from hinge).
		// When open, swing outward ~112 degrees around hinge toward -Z.
		yaw := 0.0
		if open {
			if side < 0 {
				yaw = 1.95 // ~ +112 deg outward toward -Z
			} else {
				yaw = -1.95 // ~ -112 deg outward toward -Z
			}
		}

		// Local-to-world transform for a point (lx, ly, lz) where:
		// lx = distance from hinge toward center of vehicle (positive = toward center when closed),
		// lz = outward from rear face (negative = toward -Z).
		cosY := math.Cos(yaw)
		sinY := math.Sin(yaw)
		placeBox := func(sub *mambvSubmesh, lx, ly, lz, sx, sy, sz float64) {
			// When closed (yaw=0):
			// for left door (side=-1): wx = hingeX + lx, wz = hingeZ + lz
			// for right door (side=+1): wx = hingeX - lx, wz = hingeZ + lz
			rx := -side * lx
			rz := lz
			wx := hingeX + rx*cosY + rz*sinY
			wz := hingeZ - rx*sinY + rz*cosY
			sub.addBoxRotY(wx, ly, wz, sx, sy, sz, yaw)
		}

		// Main door slab.
		placeBox(body, doorW*0.5, yMid, -doorT*0.5, doorW, doorH, doorT)
		// Dark rubber seal perimeter.
		placeBox(trim, doorW*0.5, yMid, -doorT*0.5, doorW+0.012, doorH+0.012, doorT*0.55)

		// Rear upper privacy window on each door.
		winY := yBot + doorH*0.72
		winW := doorW * 0.66
		winH := doorH * 0.30
		placeBox(trim, doorW*0.5, winY, -doorT-0.004, winW+0.04, winH+0.04, 0.022)
		placeBox(glass, doorW*0.5, winY, -doorT-0.012, winW, winH, 0.014)

		// Exterior chrome grab handle near center meeting seam.
		placeBox(chrome, doorW*0.86, yBot+doorH*0.44, -doorT-0.022, 0.045, 0.16, 0.036)

		// Style-specific rear door markings.
		switch style {
		case "modular":
			placeBox(stripe, doorW*0.5, yBot+doorH*0.34, -doorT-0.006, doorW*0.92, doorH*0.14, 0.014)
			placeBox(accent, doorW*0.5, yBot+doorH*0.18, -doorT-0.006, doorW*0.92, doorH*0.09, 0.014)
		case "euro":
			placeBox(stripe, doorW*0.5, yBot+doorH*0.26, -doorT-0.006, doorW*0.90, doorH*0.18, 0.014)
			placeBox(accent, doorW*0.5, yBot+doorH*0.44, -doorT-0.006, doorW*0.90, doorH*0.06, 0.014)
		case "field":
			// White medical square + red cross on each rear door lower half.
			emb := math.Min(doorW*0.64, doorH*0.30)
			ey := yBot + doorH*0.32
			placeBox(stripe, doorW*0.5, ey, -doorT-0.006, emb, emb, 0.014)
			placeBox(accent, doorW*0.5, ey, -doorT-0.014, emb*0.26, emb*0.74, 0.012)
			placeBox(accent, doorW*0.5, ey, -doorT-0.014, emb*0.74, emb*0.26, 0.012)
		}
	}
}

// =============================================================================
// Watertight Geometry Primitives (CCW Outward Winding, Unit Normals, Valid UVs)
// =============================================================================

func (s *mambvSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mambvNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mambvSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mambvSubmesh) addQuad(p0, p1, p2, p3 [3]float64, uvScaleU, uvScaleV float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mambvCross3(e1x, e1y, e1z, e2x, e2y, e2z)
	nx, ny, nz = mambvNormalize3(nx, ny, nz)
	v0 := s.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	v1 := s.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uvScaleU, 0)
	v2 := s.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uvScaleU, uvScaleV)
	v3 := s.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, uvScaleV)
	s.addTri(v0, v1, v2)
	s.addTri(v0, v2, v3)
}

func (s *mambvSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	s.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, sx, sy)
	// -Z back
	s.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, sx, sy)
	// +X right
	s.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, sz, sy)
	// -X left
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, sz, sy)
	// +Y top
	s.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, sx, sz)
	// -Y bottom
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, sx, sz)
}

func (s *mambvSubmesh) addBoxRotY(cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, sn := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*c + lz*sn,
			cy + ly,
			cz - lx*sn + lz*c,
		}
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	s.addQuad(p001, p101, p111, p011, sx, sy) // +Z
	s.addQuad(p100, p000, p010, p110, sx, sy) // -Z
	s.addQuad(p101, p100, p110, p111, sz, sy) // +X
	s.addQuad(p000, p001, p011, p010, sz, sy) // -X
	s.addQuad(p011, p111, p110, p010, sx, sz) // +Y
	s.addQuad(p000, p100, p101, p001, sx, sz) // -Y
}

func (s *mambvSubmesh) addBoxRotX(cx, cy, cz, sx, sy, sz, pitch float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, sn := math.Cos(pitch), math.Sin(pitch)
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx,
			cy + ly*c - lz*sn,
			cz + ly*sn + lz*c,
		}
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	s.addQuad(p001, p101, p111, p011, sx, sy) // +Z
	s.addQuad(p100, p000, p010, p110, sx, sy) // -Z
	s.addQuad(p101, p100, p110, p111, sz, sy) // +X
	s.addQuad(p000, p001, p011, p010, sz, sy) // -X
	s.addQuad(p011, p111, p110, p010, sx, sz) // +Y
	s.addQuad(p000, p100, p101, p001, sx, sz) // -Y
}

// addWedge adds a 6-face prism spanning [x0,x1] x [y0,y1] with vertical back at zBack
// and sloped front face from zFrontBottom (at y0) to zFrontTop (at y1).
func (s *mambvSubmesh) addWedge(x0, x1, y0, y1, zBack, zFrontBottom, zFrontTop float64) {
	if x1 <= x0 || y1 <= y0 {
		return
	}
	sx := x1 - x0
	sy := y1 - y0
	sz := math.Max(math.Abs(zFrontBottom-zBack), math.Abs(zFrontTop-zBack))

	b00 := [3]float64{x0, y0, zBack}
	b10 := [3]float64{x1, y0, zBack}
	b11 := [3]float64{x1, y1, zBack}
	b01 := [3]float64{x0, y1, zBack}

	f00 := [3]float64{x0, y0, zFrontBottom}
	f10 := [3]float64{x1, y0, zFrontBottom}
	f11 := [3]float64{x1, y1, zFrontTop}
	f01 := [3]float64{x0, y1, zFrontTop}

	s.addQuad(f00, f10, f11, f01, sx, sy) // +Z sloped front
	s.addQuad(b10, b00, b01, b11, sx, sy) // -Z back
	s.addQuad(f10, b10, b11, f11, sz, sy) // +X right
	s.addQuad(b00, f00, f01, b01, sz, sy) // -X left
	s.addQuad(f01, f11, b11, b01, sx, sz) // +Y top
	s.addQuad(b00, b10, f10, f00, sx, sz) // -Y bottom
}

func (s *mambvSubmesh) addCylinderX(cx, cy, cz, radius, length float64, segs int) {
	if radius <= 0 || length <= 0 || segs < 3 {
		return
	}
	hx := length * 0.5
	x0, x1 := cx-hx, cx+hx

	// Side barrel.
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ny, nz := math.Cos(ang), math.Sin(ang)
		py, pz := cy+ny*radius, cz+nz*radius
		ring0[i] = s.addVertex(x0, py, pz, 0, ny, nz, u, 0)
		ring1[i] = s.addVertex(x1, py, pz, 0, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// +X cap.
	c1 := s.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
	cap1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cyOff, czOff := math.Cos(ang), math.Sin(ang)
		cap1[i] = s.addVertex(x1, cy+cyOff*radius, cz+czOff*radius, 1, 0, 0, 0.5+0.5*cyOff, 0.5+0.5*czOff)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c1, cap1[i], cap1[i+1])
	}

	// -X cap.
	c0 := s.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
	cap0 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cyOff, czOff := math.Cos(ang), math.Sin(ang)
		cap0[i] = s.addVertex(x0, cy+cyOff*radius, cz+czOff*radius, -1, 0, 0, 0.5+0.5*cyOff, 0.5+0.5*czOff)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c0, cap0[i+1], cap0[i])
	}
}

func (s *mambvSubmesh) addCylinderY(cx, cy, cz, radius, height float64, segs int) {
	if radius <= 0 || height <= 0 || segs < 3 {
		return
	}
	hy := height * 0.5
	y0, y1 := cy-hy, cy+hy

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		nx, nz := math.Cos(ang), math.Sin(ang)
		px, pz := cx+nx*radius, cz+nz*radius
		ring0[i] = s.addVertex(px, y0, pz, nx, 0, nz, u, 0)
		ring1[i] = s.addVertex(px, y1, pz, nx, 0, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring1[i+1], ring0[i+1])
		s.addTri(ring0[i], ring1[i], ring1[i+1])
	}

	// +Y cap.
	c1 := s.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	cap1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cxOff, czOff := math.Cos(ang), math.Sin(ang)
		cap1[i] = s.addVertex(cx+cxOff*radius, y1, cz+czOff*radius, 0, 1, 0, 0.5+0.5*cxOff, 0.5+0.5*czOff)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c1, cap1[i+1], cap1[i])
	}

	// -Y cap.
	c0 := s.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	cap0 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cxOff, czOff := math.Cos(ang), math.Sin(ang)
		cap0[i] = s.addVertex(cx+cxOff*radius, y0, cz+czOff*radius, 0, -1, 0, 0.5+0.5*cxOff, 0.5+0.5*czOff)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c0, cap0[i], cap0[i+1])
	}
}

func (s *mambvSubmesh) addCylinderZ(cx, cy, cz, radius, length float64, segs int) {
	if radius <= 0 || length <= 0 || segs < 3 {
		return
	}
	hz := length * 0.5
	z0, z1 := cz-hz, cz+hz

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		nx, ny := math.Cos(ang), math.Sin(ang)
		px, py := cx+nx*radius, cy+ny*radius
		ring0[i] = s.addVertex(px, py, z0, nx, ny, 0, u, 0)
		ring1[i] = s.addVertex(px, py, z1, nx, ny, 0, u, 1)
	}
	for i := 0; i < segs; i++ {
		s.addTri(ring0[i], ring0[i+1], ring1[i+1])
		s.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	// +Z cap.
	c1 := s.addVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
	cap1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cxOff, cyOff := math.Cos(ang), math.Sin(ang)
		cap1[i] = s.addVertex(cx+cxOff*radius, cy+cyOff*radius, z1, 0, 0, 1, 0.5+0.5*cxOff, 0.5+0.5*cyOff)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c1, cap1[i], cap1[i+1])
	}

	// -Z cap.
	c0 := s.addVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
	cap0 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cxOff, cyOff := math.Cos(ang), math.Sin(ang)
		cap0[i] = s.addVertex(cx+cxOff*radius, cy+cyOff*radius, z0, 0, 0, -1, 0.5+0.5*cxOff, 0.5+0.5*cyOff)
	}
	for i := 0; i < segs; i++ {
		s.addTri(c0, cap0[i+1], cap0[i])
	}
}

// =============================================================================
// Math, Color, PRNG & Atomic IO Utilities
// =============================================================================

func mambvCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mambvNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mambvSRGBToLinear(c float64) float64 {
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

func mambvHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mambvSRGBToLinear(float64(r) / 255.0),
		mambvSRGBToLinear(float64(g) / 255.0),
		mambvSRGBToLinear(float64(b) / 255.0),
	}
}

func mambvCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mambvCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mambvCleanZero(v[0]), mambvCleanZero(v[1]), mambvCleanZero(v[2])}
}

type mambvRNG struct {
	state uint64
}

func mambvNewRNG(seed int64) *mambvRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mambvRNG{state: s}
}

func (r *mambvRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mambvRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mambvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshambulancevan-*.tmp")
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
