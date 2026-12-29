package meshsh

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
	mshcPresetClassic  = "classic"
	mshcPresetNested   = "nested"
	mshcPresetFlatbed  = "flatbed"
	mshcPresetSurvivor = "survivor"
	mshcPresetBasket   = "basket"
	mshcPresetFull     = "full"

	mshcColorRed    = "red"
	mshcColorBlue   = "blue"
	mshcColorGreen  = "green"
	mshcColorYellow = "yellow"
	mshcColorRusted = "rusted"

	mshcDefaultPreset = mshcPresetClassic
	mshcDefaultScale  = 1.0
	mshcDefaultCount  = 4
	mshcDefaultColor  = mshcColorRed
	mshcDefaultSeed   = int64(1)

	mshcMinScale = 0.1
	mshcMaxScale = 10.0
	mshcMinCount = 2
	mshcMaxCount = 5
)

var MeshshoppingcartCommand = &clikit.Command{
	Name:    "meshshoppingcart",
	Summary: "Generate procedural shopping cart, nested corral, warehouse flatbed, survivor loot cart, grocery basket, wire grocery cart, platform push cart, and double-basket trolley GLBs (classic, nested, flatbed, survivor, basket, full, grocery, platform, double)",
	Define:  mshcDefine,
}

type mshcOptions struct {
	Preset string
	Scale  float64
	Items  bool
	Count  int
	Color  string
	Seed   int64
}

type mshcReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Items     bool       `json:"items"`
	Count     int        `json:"count"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mshcResult struct {
	clikit.Result
	mshcReport
}

func mshcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		items   bool
		count   int
		color   string
		seed    int64
		asJSON  bool
		cart    mshpcFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mshcDefaultPreset, "shopping cart `style`: classic, nested, flatbed, survivor, basket, or full, or grocery, platform or double for the chrome wire-mesh grocery cart, heavy-duty warehouse platform push cart and compact double-basket trolley, which take -material, -length, -width, -height and -seat and default to their own size, -material chrome, -seat and -seed 1")
	fs.Float64Var(&scale, "scale", mshcDefaultScale, "uniform world `scale` multiplier (0.1..10.0)")
	fs.BoolVar(&items, "items", false, "populate cart or basket with grocery or scavenged items")
	fs.IntVar(&count, "count", mshcDefaultCount, "number of interlocked carts for nested style or stacked baskets (2..5)")
	fs.StringVar(&color, "color", mshcDefaultColor, "plastic accent and finish `color`: red, blue, green, yellow, or rusted")
	fs.Int64Var(&seed, "seed", mshcDefaultSeed, "deterministic PRNG `seed` for caster angles and item placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	cart.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh shoppingcart takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh shoppingcart needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mshpcPresets[preset]; ok {
			return mshpcRun(a, set, preset, seed, outPath, asJSON, cart)
		}
		switch preset {
		case mshcPresetClassic, mshcPresetNested, mshcPresetFlatbed, mshcPresetSurvivor, mshcPresetBasket, mshcPresetFull:
		default:
			return clikit.Usagef("-style must be classic, nested, flatbed, survivor, basket, full, grocery, platform, or double, got %q", preset)
		}
		for _, name := range mshpcOnly {
			if set[name] {
				return clikit.Usagef("-%s does not apply to -style %s", name, preset)
			}
		}

		if !mshcIsFinite(scale) || scale < mshcMinScale || scale > mshcMaxScale {
			return clikit.Usagef("-scale must be finite in [%.1f, %.1f], got %v", mshcMinScale, mshcMaxScale, scale)
		}

		if count < mshcMinCount || count > mshcMaxCount {
			return clikit.Usagef("-count must be in [%d, %d], got %d", mshcMinCount, mshcMaxCount, count)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case mshcColorRed, mshcColorBlue, mshcColorGreen, mshcColorYellow, mshcColorRusted:
		default:
			return clikit.Usagef("-color must be red, blue, green, yellow, or rusted, got %q", color)
		}

		opts := mshcOptions{
			Preset: preset,
			Scale:  scale,
			Items:  items,
			Count:  count,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mshcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mshcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshshoppingcart"},
			mshcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, items=%t, count=%d, color=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Items, rep.Count, rep.Color, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mshcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mshcBuckets struct {
	metal     *mshcSubmesh
	plastic   *mshcSubmesh
	rubber    *mshcSubmesh
	cardboard *mshcSubmesh
	accent    *mshcSubmesh
	produce   *mshcSubmesh
	rust      *mshcSubmesh
}

func mshcNewBuckets() *mshcBuckets {
	return &mshcBuckets{
		metal:     &mshcSubmesh{},
		plastic:   &mshcSubmesh{},
		rubber:    &mshcSubmesh{},
		cardboard: &mshcSubmesh{},
		accent:    &mshcSubmesh{},
		produce:   &mshcSubmesh{},
		rust:      &mshcSubmesh{},
	}
}

func (b *mshcBuckets) all() []*mshcSubmesh {
	return []*mshcSubmesh{b.metal, b.plastic, b.rubber, b.cardboard, b.accent, b.produce, b.rust}
}

type mshcPalette struct {
	metalColor     [3]float64
	metalRoughness float32
	metalMetallic  float32

	plasticColor     [3]float64
	plasticRoughness float32
	plasticMetallic  float32

	rubberColor    [3]float64
	cardboardColor [3]float64
	accentColor    [3]float64
	produceColor   [3]float64
	rustColor      [3]float64
}

func mshcBuildPalette(preset, colorName string) mshcPalette {
	p := mshcPalette{
		metalColor:       mshcHexLinear(0xd8, 0xdc, 0xe2),
		metalRoughness:   0.22,
		metalMetallic:    0.90,
		plasticRoughness: 0.34,
		plasticMetallic:  0.02,
		rubberColor:      mshcHexLinear(0x1e, 0x20, 0x24),
		cardboardColor:   mshcHexLinear(0xb6, 0x87, 0x54),
		accentColor:      mshcHexLinear(0x2d, 0x6f, 0xb8),
		produceColor:     mshcHexLinear(0x4c, 0x99, 0x44),
		rustColor:        mshcHexLinear(0x6e, 0x3b, 0x22),
	}

	switch colorName {
	case mshcColorBlue:
		p.plasticColor = mshcHexLinear(0x1c, 0x5d, 0xb5)
		p.accentColor = mshcHexLinear(0xd9, 0x4b, 0x38)
	case mshcColorGreen:
		p.plasticColor = mshcHexLinear(0x1f, 0x82, 0x45)
		p.accentColor = mshcHexLinear(0xd9, 0x6b, 0x27)
	case mshcColorYellow:
		p.plasticColor = mshcHexLinear(0xe0, 0xad, 0x1e)
		p.accentColor = mshcHexLinear(0x2b, 0x6a, 0xb0)
	case mshcColorRusted:
		p.plasticColor = mshcHexLinear(0x7a, 0x3b, 0x24)
		p.plasticRoughness = 0.72
		p.metalColor = mshcHexLinear(0x78, 0x62, 0x52)
		p.metalRoughness = 0.68
		p.metalMetallic = 0.52
	default: // red
		p.plasticColor = mshcHexLinear(0xc8, 0x23, 0x2c)
	}

	if preset == mshcPresetSurvivor {
		p.metalColor = mshcHexLinear(0x75, 0x5d, 0x4b)
		p.metalRoughness = 0.66
		p.metalMetallic = 0.50
		p.plasticRoughness = 0.68
		p.accentColor = mshcHexLinear(0x49, 0x5e, 0x44)  // weathered olive tarp
		p.produceColor = mshcHexLinear(0x2c, 0x76, 0xa8) // plastic water jug
		p.cardboardColor = mshcHexLinear(0x8e, 0x6b, 0x46)
	} else if preset == mshcPresetFlatbed && colorName == mshcColorRed {
		// Home-improvement flatbed uses industrial safety orange-red accent by default.
		p.plasticColor = mshcHexLinear(0xdc, 0x53, 0x1a)
	}

	return p
}

func mshcBuild(opts mshcOptions) (*scenemodel.Built, mshcReport, error) {
	if !mshcIsFinite(opts.Scale) || opts.Scale < mshcMinScale || opts.Scale > mshcMaxScale {
		return nil, mshcReport{}, fmt.Errorf("gen mesh shoppingcart: scale must be in [%.1f, %.1f], got %v", mshcMinScale, mshcMaxScale, opts.Scale)
	}
	if opts.Count < mshcMinCount || opts.Count > mshcMaxCount {
		return nil, mshcReport{}, fmt.Errorf("gen mesh shoppingcart: count must be in [%d, %d], got %d", mshcMinCount, mshcMaxCount, opts.Count)
	}

	b := mshcNewBuckets()
	rng := mshcNewRNG(opts.Seed)
	hasItems := opts.Items

	switch opts.Preset {
	case mshcPresetClassic:
		mshcBuildClassicCart(b, rng, 0, 0, false, opts.Color == mshcColorRusted)
		if opts.Items {
			mshcAddGroceryItems(b, rng, 0, 0)
		}
	case mshcPresetFull:
		hasItems = true
		mshcBuildClassicCart(b, rng, 0, 0, false, opts.Color == mshcColorRusted)
		mshcAddGroceryItems(b, rng, 0, 0)
	case mshcPresetNested:
		mshcBuildNestedCorral(b, rng, opts.Count, opts.Items, opts.Color == mshcColorRusted)
	case mshcPresetFlatbed:
		mshcBuildFlatbedCart(b, rng, opts.Items, opts.Color == mshcColorRusted)
	case mshcPresetSurvivor:
		hasItems = true
		mshcBuildSurvivorCart(b, rng)
	case mshcPresetBasket:
		mshcBuildBasketStack(b, rng, opts.Count, opts.Items)
	default:
		return nil, mshcReport{}, fmt.Errorf("gen mesh shoppingcart: unknown style %q", opts.Preset)
	}

	// Apply uniform scale.
	if opts.Scale != 1.0 {
		s := float32(opts.Scale)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].X *= s
				sm.positions[i].Y *= s
				sm.positions[i].Z *= s
			}
		}
	}

	// Ground cleanly on Y = 0.
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := mshcBuildPalette(opts.Preset, opts.Color)
	type mshcSlot struct {
		name      string
		sub       *mshcSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
	}
	slots := []mshcSlot{
		{
			name:      "cart_metal",
			sub:       b.metal,
			color:     pal.metalColor,
			roughness: pal.metalRoughness,
			metallic:  pal.metalMetallic,
		},
		{
			name:      "cart_plastic",
			sub:       b.plastic,
			color:     pal.plasticColor,
			roughness: pal.plasticRoughness,
			metallic:  pal.plasticMetallic,
		},
		{
			name:      "cart_rubber",
			sub:       b.rubber,
			color:     pal.rubberColor,
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:      "cart_cargo_cardboard",
			sub:       b.cardboard,
			color:     pal.cardboardColor,
			roughness: 0.86,
			metallic:  0.0,
		},
		{
			name:      "cart_cargo_accent",
			sub:       b.accent,
			color:     pal.accentColor,
			roughness: 0.48,
			metallic:  0.04,
		},
		{
			name:      "cart_cargo_produce",
			sub:       b.produce,
			color:     pal.produceColor,
			roughness: 0.50,
			metallic:  0.02,
		},
		{
			name:      "cart_rust_patina",
			sub:       b.rust,
			color:     pal.rustColor,
			roughness: 0.78,
			metallic:  0.34,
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
				W: 1.0,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("shoppingcart")
	if err := root.AddChild(node); err != nil {
		return nil, mshcReport{}, fmt.Errorf("gen mesh shoppingcart: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"shoppingcart": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "shoppingcart",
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

	rep := mshcReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Items:     hasItems,
		Count:     opts.Count,
		Color:     opts.Color,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mshcCleanVec3(bMin),
		BoundsMax: mshcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mshcWriteGLB(outPath string, opts mshcOptions) (mshcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mshcReport{}, errors.New("gen mesh shoppingcart: output path is required")
	}
	built, rep, err := mshcBuild(opts)
	if err != nil {
		return mshcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mshcReport{}, fmt.Errorf("gen mesh shoppingcart: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mshcReport{}, fmt.Errorf("gen mesh shoppingcart: mkdir: %w", err)
	}
	if err := mshcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mshcReport{}, fmt.Errorf("gen mesh shoppingcart: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Preset builders ---

// mshcBuildClassicCart builds one supermarket wire-mesh shopping cart centered at (ox, 0, oz).
// If gateOpen is true, the rear nesting flap is tilted inward as when interlocked in a nested row.
func mshcBuildClassicCart(b *mshcBuckets, rng *mshcRNG, ox, oz float64, gateOpen, rusted bool) {
	frameBucket := b.metal
	// 4 swivel casters: front narrower than rear for nesting clearance.
	wheelR := 0.055
	wheelW := 0.028
	casterCoords := [][2]float64{
		{-0.23, -0.34},
		{0.23, -0.34},
		{-0.18, 0.34},
		{0.18, 0.34},
	}
	for i, cc := range casterCoords {
		yaw := (rng.float64() - 0.5) * 0.45
		if i < 2 {
			yaw *= 0.35 // rear casters track straighter
		}
		mshcAddCaster(b, ox+cc[0], oz+cc[1], wheelR, wheelW, yaw)
	}

	// Lower tubular steel U-frame chassis (y = 0.15).
	const (
		chassisY = 0.15
		tubeR    = 0.012
		wireR    = 0.0042
	)
	rearL := [3]float64{ox - 0.24, chassisY, oz - 0.38}
	rearR := [3]float64{ox + 0.24, chassisY, oz - 0.38}
	frontL := [3]float64{ox - 0.18, chassisY, oz + 0.41}
	frontR := [3]float64{ox + 0.18, chassisY, oz + 0.41}

	mshcAddTube(frameBucket, rearL, frontL, tubeR, 8, true)
	mshcAddTube(frameBucket, rearR, frontR, tubeR, 8, true)
	mshcAddTube(frameBucket, frontL, frontR, tubeR, 8, true)
	mshcAddTube(frameBucket, rearL, rearR, tubeR*0.85, 8, true)

	// Lower bottle rack wire tray.
	const rackY = 0.162
	for i := 0; i < 6; i++ {
		t := float64(i) / 5.0
		xRear := mshcLerp(ox-0.21, ox+0.21, t)
		xFront := mshcLerp(ox-0.16, ox+0.16, t)
		mshcAddTube(frameBucket, [3]float64{xRear, rackY, oz - 0.33}, [3]float64{xFront, rackY, oz + 0.37}, wireR, 6, false)
	}
	for i := 0; i < 5; i++ {
		t := float64(i) / 4.0
		z := mshcLerp(oz-0.31, oz+0.35, t)
		hw := mshcLerp(0.22, 0.17, t)
		mshcAddTube(frameBucket, [3]float64{ox - hw, rackY, z}, [3]float64{ox + hw, rackY, z}, wireR, 6, false)
	}

	// Rear angled upright tubes rising from chassis to push handle.
	handleY := 0.98
	handleZ := oz - 0.46
	upTopL := [3]float64{ox - 0.27, handleY, handleZ}
	upTopR := [3]float64{ox + 0.27, handleY, handleZ}
	mshcAddTube(frameBucket, rearL, upTopL, tubeR, 8, true)
	mshcAddTube(frameBucket, rearR, upTopR, tubeR, 8, true)

	// Diagonal chassis-to-basket support struts.
	midBaseL := [3]float64{ox - 0.21, chassisY, oz + 0.04}
	midBaseR := [3]float64{ox + 0.21, chassisY, oz + 0.04}
	midUpL := [3]float64{ox - 0.25, 0.48, oz - 0.32}
	midUpR := [3]float64{ox + 0.25, 0.48, oz - 0.32}
	mshcAddTube(frameBucket, midBaseL, midUpL, tubeR*0.85, 8, true)
	mshcAddTube(frameBucket, midBaseR, midUpR, tubeR*0.85, 8, true)

	// Basket corner coordinates (tapered narrower toward front +Z and bottom).
	bRearBotL := [3]float64{ox - 0.25, 0.48, oz - 0.36}
	bRearBotR := [3]float64{ox + 0.25, 0.48, oz - 0.36}
	bFrontBotL := [3]float64{ox - 0.19, 0.50, oz + 0.38}
	bFrontBotR := [3]float64{ox + 0.19, 0.50, oz + 0.38}

	bRearTopL := [3]float64{ox - 0.28, 0.89, oz - 0.41}
	bRearTopR := [3]float64{ox + 0.28, 0.89, oz - 0.41}
	bFrontTopL := [3]float64{ox - 0.22, 0.82, oz + 0.46}
	bFrontTopR := [3]float64{ox + 0.22, 0.82, oz + 0.46}

	// Perimeter rim tubes (top and bottom).
	rimR := 0.0085
	mshcAddTube(frameBucket, bRearTopL, bFrontTopL, rimR, 8, true)
	mshcAddTube(frameBucket, bRearTopR, bFrontTopR, rimR, 8, true)
	mshcAddTube(frameBucket, bFrontTopL, bFrontTopR, rimR, 8, true)
	mshcAddTube(frameBucket, bRearTopL, bRearTopR, rimR, 8, true)

	mshcAddTube(frameBucket, bRearBotL, bFrontBotL, rimR*0.85, 8, true)
	mshcAddTube(frameBucket, bRearBotR, bFrontBotR, rimR*0.85, 8, true)
	mshcAddTube(frameBucket, bFrontBotL, bFrontBotR, rimR*0.85, 8, true)
	mshcAddTube(frameBucket, bRearBotL, bRearBotR, rimR*0.85, 8, true)

	// Vertical corner edges of basket.
	mshcAddTube(frameBucket, bRearBotL, bRearTopL, rimR*0.85, 8, true)
	mshcAddTube(frameBucket, bRearBotR, bRearTopR, rimR*0.85, 8, true)
	mshcAddTube(frameBucket, bFrontBotL, bFrontTopL, rimR*0.85, 8, true)
	mshcAddTube(frameBucket, bFrontBotR, bFrontTopR, rimR*0.85, 8, true)

	// Wire-mesh grids on left, right, front, and bottom panels.
	mshcAddWirePanel(frameBucket, bRearBotL, bFrontBotL, bFrontTopL, bRearTopL, 7, 4, wireR)
	mshcAddWirePanel(frameBucket, bRearBotR, bFrontBotR, bFrontTopR, bRearTopR, 7, 4, wireR)
	mshcAddWirePanel(frameBucket, bFrontBotL, bFrontBotR, bFrontTopR, bFrontTopL, 5, 4, wireR)
	mshcAddWirePanel(frameBucket, bRearBotL, bRearBotR, bFrontBotR, bFrontBotL, 5, 6, wireR)

	// Rear hinged nesting gate.
	gateBotL := bRearBotL
	gateBotR := bRearBotR
	if gateOpen {
		// Swung inward/upward for interlocked nested carts.
		gateBotL = [3]float64{ox - 0.24, 0.72, oz - 0.14}
		gateBotR = [3]float64{ox + 0.24, 0.72, oz - 0.14}
	}
	mshcAddWirePanel(frameBucket, gateBotL, gateBotR, bRearTopR, bRearTopL, 5, 3, wireR)

	// Folding child seat inside rear section of basket.
	if !gateOpen {
		seatBackY := 0.73
		seatFrontZ := oz - 0.17
		mshcAddBox(b.plastic, ox, 0.65, oz-0.27, 0.44, 0.018, 0.20)
		mshcAddBox(b.plastic, ox, seatBackY, seatFrontZ, 0.44, 0.15, 0.018)
		// Child seat wire support rod.
		mshcAddTube(frameBucket, [3]float64{ox - 0.24, 0.65, oz - 0.17}, [3]float64{ox + 0.24, 0.65, oz - 0.17}, wireR*1.2, 6, true)
	}

	// Ergonomic molded plastic push handle and end sockets.
	mshcAddTube(b.plastic, [3]float64{ox - 0.25, handleY, handleZ}, [3]float64{ox + 0.25, handleY, handleZ}, 0.018, 10, true)
	mshcAddBox(b.plastic, ox-0.27, handleY, handleZ, 0.045, 0.045, 0.045)
	mshcAddBox(b.plastic, ox+0.27, handleY, handleZ, 0.045, 0.045, 0.045)
	// Handle-to-basket connector struts.
	mshcAddTube(frameBucket, bRearTopL, upTopL, tubeR*0.85, 8, true)
	mshcAddTube(frameBucket, bRearTopR, upTopR, tubeR*0.85, 8, true)

	// Molded plastic corner bumpers on front basket nose and lower frame nose.
	mshcAddBox(b.plastic, bFrontTopL[0], bFrontTopL[1], bFrontTopL[2]+0.01, 0.048, 0.055, 0.048)
	mshcAddBox(b.plastic, bFrontTopR[0], bFrontTopR[1], bFrontTopR[2]+0.01, 0.048, 0.055, 0.048)
	mshcAddBox(b.plastic, frontL[0], frontL[1], frontL[2]+0.015, 0.045, 0.036, 0.055)
	mshcAddBox(b.plastic, frontR[0], frontR[1], frontR[2]+0.015, 0.045, 0.036, 0.055)

	if rusted {
		// Add corroded rust patches along lower chassis and corner welds.
		mshcAddBox(b.rust, ox-0.21, chassisY+0.008, oz-0.08, 0.032, 0.022, 0.14)
		mshcAddBox(b.rust, ox+0.21, chassisY+0.008, oz+0.12, 0.032, 0.022, 0.12)
		mshcAddBox(b.rust, ox, 0.50, oz+0.38, 0.16, 0.025, 0.025)
	}
}

func mshcBuildNestedCorral(b *mshcBuckets, rng *mshcRNG, count int, withItems, rusted bool) {
	spacing := 0.30
	totalSpan := float64(count-1) * spacing
	startZ := -totalSpan * 0.5

	for i := 0; i < count; i++ {
		z := startZ + float64(i)*spacing
		// Every cart except the rearmost has its rear gate pushed open by the cart behind it.
		gateOpen := i > 0
		mshcBuildClassicCart(b, rng, 0, z, gateOpen, rusted)
	}

	if withItems {
		// Stray grocery bag and box left in the rearmost cart.
		rearZ := startZ
		mshcAddBox(b.cardboard, -0.06, 0.62, rearZ+0.08, 0.18, 0.24, 0.14)
		mshcAddBox(b.accent, 0.09, 0.59, rearZ+0.16, 0.12, 0.18, 0.10)
	}

	// Steel parking-lot cart corral rails enclosing the nested row.
	corralHalfW := 0.44
	corralMinZ := startZ - 0.62
	corralMaxZ := startZ + totalSpan + 0.64
	railR := 0.022
	postCount := 3
	if count >= 4 {
		postCount = 4
	}
	railBucket := b.rust
	if !rusted {
		railBucket = b.metal
	}

	for _, side := range []float64{-1, 1} {
		x := side * corralHalfW
		// Two horizontal corral guard rails.
		mshcAddTube(railBucket, [3]float64{x, 0.42, corralMinZ}, [3]float64{x, 0.42, corralMaxZ}, railR, 8, true)
		mshcAddTube(railBucket, [3]float64{x, 0.88, corralMinZ}, [3]float64{x, 0.88, corralMaxZ}, railR, 8, true)

		// Vertical stanchion posts with bolted base plates.
		for p := 0; p < postCount; p++ {
			t := float64(p) / float64(postCount-1)
			pz := mshcLerp(corralMinZ, corralMaxZ, t)
			postTop := 0.94
			if p == postCount-1 {
				postTop = 1.48 // taller front sign stanchions
			}
			mshcAddTube(railBucket, [3]float64{x, 0.02, pz}, [3]float64{x, postTop, pz}, railR*1.05, 8, true)
			mshcAddBox(b.rubber, x, 0.012, pz, 0.10, 0.024, 0.10)
		}
	}

	// Front backstop crossbar and overhead cart-return header sign.
	mshcAddTube(railBucket, [3]float64{-corralHalfW, 0.42, corralMaxZ}, [3]float64{corralHalfW, 0.42, corralMaxZ}, railR, 8, true)
	mshcAddTube(railBucket, [3]float64{-corralHalfW, 1.46, corralMaxZ}, [3]float64{corralHalfW, 1.46, corralMaxZ}, railR, 8, true)
	mshcAddBox(b.plastic, 0, 1.36, corralMaxZ, corralHalfW*1.85, 0.24, 0.03)
}

func mshcBuildFlatbedCart(b *mshcBuckets, rng *mshcRNG, extraItems, rusted bool) {
	const (
		deckW = 0.66
		deckL = 1.24
		deckY = 0.20
		tubeR = 0.018
	)

	// 4 heavy-duty industrial casters.
	wheelR := 0.075
	wheelW := 0.040
	casters := [][2]float64{
		{-0.26, -0.48},
		{0.26, -0.48},
		{-0.26, 0.48},
		{0.26, 0.48},
	}
	for i, cc := range casters {
		yaw := 0.0
		if i < 2 {
			yaw = (rng.float64() - 0.5) * 0.40
		}
		mshcAddCaster(b, cc[0], cc[1], wheelR, wheelW, yaw)
	}

	// Tubular steel under-deck frame + non-slip rubber deck platform.
	mshcAddBox(b.plastic, 0, deckY, 0, deckW, 0.045, deckL)
	mshcAddBox(b.rubber, 0, deckY+0.026, 0, deckW-0.06, 0.012, deckL-0.06)

	// Corner rubber bumper guards.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mshcAddBox(b.rubber, sx*(deckW*0.5), deckY, sz*(deckL*0.5), 0.05, 0.055, 0.05)
		}
	}

	// Tall rear push frame (at z = -deckL/2 + 0.04).
	rearZ := -deckL*0.5 + 0.04
	topY := 1.08
	mshcAddTube(b.plastic, [3]float64{-0.29, deckY, rearZ}, [3]float64{-0.29, topY, rearZ}, tubeR, 10, true)
	mshcAddTube(b.plastic, [3]float64{0.29, deckY, rearZ}, [3]float64{0.29, topY, rearZ}, tubeR, 10, true)
	mshcAddTube(b.plastic, [3]float64{-0.29, topY, rearZ}, [3]float64{0.29, topY, rearZ}, tubeR*1.15, 10, true)
	mshcAddTube(b.metal, [3]float64{-0.29, 0.62, rearZ}, [3]float64{0.29, 0.62, rearZ}, tubeR*0.8, 8, true)

	// Vertical cargo backstop bars on rear push frame.
	for i := 1; i <= 4; i++ {
		x := mshcLerp(-0.29, 0.29, float64(i)/5.0)
		mshcAddTube(b.metal, [3]float64{x, deckY + 0.02, rearZ}, [3]float64{x, topY - 0.02, rearZ}, 0.008, 6, false)
	}

	// Diagonal reinforcement gussets from rear push frame to deck.
	mshcAddTube(b.plastic, [3]float64{-0.29, 0.56, rearZ}, [3]float64{-0.29, deckY + 0.02, rearZ + 0.28}, tubeR*0.8, 8, true)
	mshcAddTube(b.plastic, [3]float64{0.29, 0.56, rearZ}, [3]float64{0.29, deckY + 0.02, rearZ + 0.28}, tubeR*0.8, 8, true)

	// Warehouse cargo boxes stacked on flatbed.
	baseTop := deckY + 0.032
	mshcAddBox(b.cardboard, -0.02, baseTop+0.19, -0.14, 0.52, 0.38, 0.48)
	mshcAddBox(b.cardboard, 0.03, baseTop+0.15, 0.32, 0.46, 0.30, 0.36)
	mshcAddBox(b.accent, -0.04, baseTop+0.38+0.12, -0.12, 0.40, 0.24, 0.38)

	if extraItems {
		// Extra stacked crate and lumber/pipe bundle.
		mshcAddBox(b.produce, 0.02, baseTop+0.30+0.11, 0.30, 0.36, 0.22, 0.28)
		mshcAddTube(b.metal, [3]float64{-0.22, baseTop + 0.65, -0.45}, [3]float64{-0.22, baseTop + 0.65, 0.58}, 0.024, 8, true)
		mshcAddTube(b.metal, [3]float64{-0.16, baseTop + 0.65, -0.45}, [3]float64{-0.16, baseTop + 0.65, 0.58}, 0.024, 8, true)
	}

	if rusted {
		mshcAddBox(b.rust, -0.20, deckY+0.032, 0.05, 0.14, 0.015, 0.24)
		mshcAddBox(b.rust, 0.18, deckY+0.032, -0.30, 0.12, 0.015, 0.18)
	}
}

func mshcBuildSurvivorCart(b *mshcBuckets, rng *mshcRNG) {
	// Weathered, rusted base cart.
	mshcBuildClassicCart(b, rng, 0, 0, false, true)

	// Overflowing scavenged cardboard boxes & supply crates inside basket.
	mshcAddBox(b.cardboard, -0.05, 0.65, 0.06, 0.32, 0.30, 0.36)
	mshcAddBox(b.cardboard, 0.07, 0.88, -0.04, 0.28, 0.22, 0.26)
	mshcAddBox(b.cardboard, -0.04, 0.66, 0.30, 0.26, 0.24, 0.18)

	// Folded / draped weathered tarp slung over top-left rim.
	mshcAddBox(b.accent, -0.14, 0.96, 0.14, 0.24, 0.12, 0.44)
	mshcAddBox(b.accent, -0.25, 0.78, 0.14, 0.05, 0.34, 0.36)

	// Blue plastic 5-gallon water jug with handle & cap.
	mshcAddBox(b.produce, 0.10, 0.74, 0.24, 0.18, 0.30, 0.18)
	mshcAddTube(b.produce, [3]float64{0.10, 0.89, 0.24}, [3]float64{0.10, 0.94, 0.24}, 0.028, 8, true)

	// Scavenged fuel canister & rusted ration cans.
	mshcAddBox(b.rust, 0.12, 0.62, -0.18, 0.14, 0.24, 0.10)
	mshcAddTube(b.rust, [3]float64{-0.08, 0.82, 0.30}, [3]float64{-0.08, 0.95, 0.30}, 0.042, 8, true)

	// Bedroll & supply pack strapped to lower bottle rack.
	mshcAddTube(b.accent, [3]float64{-0.16, 0.24, 0.04}, [3]float64{0.16, 0.24, 0.04}, 0.072, 10, true)
	mshcAddBox(b.cardboard, 0.0, 0.24, 0.24, 0.26, 0.14, 0.18)
}

func mshcBuildBasketStack(b *mshcBuckets, rng *mshcRNG, count int, withItems bool) {
	const (
		stepY = 0.068
		h     = 0.23
	)
	for i := 0; i < count; i++ {
		baseY := float64(i) * stepY
		yaw := (rng.float64() - 0.5) * 0.04
		isTop := i == count-1
		mshcAddHandheldBasket(b, baseY, h, yaw, isTop)
	}

	if withItems {
		topFloorY := float64(count-1)*stepY + 0.02
		mshcAddBox(b.cardboard, -0.09, topFloorY+0.11, 0.0, 0.14, 0.22, 0.11)
		mshcAddBox(b.accent, 0.08, topFloorY+0.09, -0.02, 0.12, 0.18, 0.10)
		mshcAddTube(b.produce, [3]float64{0.02, topFloorY, 0.07}, [3]float64{0.02, topFloorY + 0.16, 0.07}, 0.036, 8, true)
	}
}

func mshcAddHandheldBasket(b *mshcBuckets, baseY, h, yaw float64, raiseHandles bool) {
	// Tapered basket dimensions.
	botHW, botHD := 0.18, 0.125
	topHW, topHD := 0.22, 0.155
	topY := baseY + h
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)

	rot := func(x, y, z float64) [3]float64 {
		return [3]float64{
			x*cosY - z*sinY,
			y,
			x*sinY + z*cosY,
		}
	}

	// Solid perforated base tray.
	mshcAddOrientedBox(b.plastic, rot(-botHW, baseY+0.01, 0), rot(botHW, baseY+0.01, 0), botHD*2.0, 0.02)

	// Upper reinforced lip frame (4 sides).
	lipT := 0.018
	lipH := 0.024
	mshcAddOrientedBox(b.plastic, rot(-topHW, topY-lipH*0.5, -topHD), rot(topHW, topY-lipH*0.5, -topHD), lipT, lipH)
	mshcAddOrientedBox(b.plastic, rot(-topHW, topY-lipH*0.5, topHD), rot(topHW, topY-lipH*0.5, topHD), lipT, lipH)
	mshcAddOrientedBox(b.plastic, rot(-topHW, topY-lipH*0.5, -topHD), rot(-topHW, topY-lipH*0.5, topHD), lipT, lipH)
	mshcAddOrientedBox(b.plastic, rot(topHW, topY-lipH*0.5, -topHD), rot(topHW, topY-lipH*0.5, topHD), lipT, lipH)

	// Mid horizontal stiffener band.
	midY := baseY + h*0.50
	midHW := (botHW + topHW) * 0.5
	midHD := (botHD + topHD) * 0.5
	mshcAddOrientedBox(b.plastic, rot(-midHW, midY, -midHD), rot(midHW, midY, -midHD), 0.010, 0.016)
	mshcAddOrientedBox(b.plastic, rot(-midHW, midY, midHD), rot(midHW, midY, midHD), 0.010, 0.016)
	mshcAddOrientedBox(b.plastic, rot(-midHW, midY, -midHD), rot(-midHW, midY, midHD), 0.010, 0.016)
	mshcAddOrientedBox(b.plastic, rot(midHW, midY, -midHD), rot(midHW, midY, midHD), 0.010, 0.016)

	// Vertical slatted ribs along front/back and left/right walls (perforated look).
	for i := 0; i <= 6; i++ {
		t := float64(i) / 6.0
		bx := mshcLerp(-botHW, botHW, t)
		tx := mshcLerp(-topHW, topHW, t)
		mshcAddOrientedBox(b.plastic, rot(bx, baseY+0.01, -botHD), rot(tx, topY-0.01, -topHD), 0.014, 0.010)
		mshcAddOrientedBox(b.plastic, rot(bx, baseY+0.01, botHD), rot(tx, topY-0.01, topHD), 0.014, 0.010)
	}
	for i := 1; i <= 3; i++ {
		t := float64(i) / 4.0
		bz := mshcLerp(-botHD, botHD, t)
		tz := mshcLerp(-topHD, topHD, t)
		mshcAddOrientedBox(b.plastic, rot(-botHW, baseY+0.01, bz), rot(-topHW, topY-0.01, tz), 0.010, 0.014)
		mshcAddOrientedBox(b.plastic, rot(botHW, baseY+0.01, bz), rot(topHW, topY-0.01, tz), 0.010, 0.014)
	}

	// Twin chrome folding bail handles.
	handleLift := 0.015
	handleOut := 0.09
	if raiseHandles {
		handleLift = 0.14
		handleOut = 0.025
	}
	for _, side := range []float64{-1, 1} {
		hingeL := rot(-0.14, topY, side*topHD*0.92)
		hingeR := rot(0.14, topY, side*topHD*0.92)
		gripL := rot(-0.12, topY+handleLift, side*(topHD*0.92-handleOut))
		gripR := rot(0.12, topY+handleLift, side*(topHD*0.92-handleOut))
		mshcAddTube(b.metal, hingeL, gripL, 0.0045, 6, true)
		mshcAddTube(b.metal, hingeR, gripR, 0.0045, 6, true)
		mshcAddTube(b.metal, gripL, gripR, 0.0045, 6, true)
		// Comfort grip sleeve at handle center.
		sleeveL := rot(-0.055, topY+handleLift, side*(topHD*0.92-handleOut))
		sleeveR := rot(0.055, topY+handleLift, side*(topHD*0.92-handleOut))
		mshcAddTube(b.rubber, sleeveL, sleeveR, 0.0085, 8, true)
	}
}

func mshcAddGroceryItems(b *mshcBuckets, rng *mshcRNG, ox, oz float64) {
	// Upright kraft paper grocery bags.
	mshcAddBox(b.cardboard, ox-0.10, 0.66, oz-0.06, 0.16, 0.30, 0.14)
	mshcAddBox(b.cardboard, ox+0.09, 0.65, oz-0.04, 0.15, 0.28, 0.14)

	// Colorful cereal / snack boxes.
	mshcAddBox(b.accent, ox-0.06, 0.64, oz+0.14, 0.18, 0.26, 0.08)
	mshcAddBox(b.plastic, ox+0.11, 0.61, oz+0.18, 0.12, 0.20, 0.10)

	// Milk jug / beverage bottle with neck.
	jx, jz := ox-0.02, oz+0.28
	mshcAddBox(b.produce, jx, 0.60, jz, 0.11, 0.18, 0.11)
	mshcAddTube(b.produce, [3]float64{jx, 0.69, jz}, [3]float64{jx, 0.73, jz}, 0.022, 8, true)

	// Produce & cans near front of basket.
	for i := 0; i < 3; i++ {
		cx := ox + 0.09 + (rng.float64()-0.5)*0.05
		cz := oz + 0.28 + float64(i)*0.055 - 0.05
		mshcAddTube(b.produce, [3]float64{cx, 0.51, cz}, [3]float64{cx, 0.61, cz}, 0.032, 8, true)
	}

	// Heavy carton / beverage pack on lower bottle rack.
	mshcAddBox(b.cardboard, ox, 0.24, oz+0.04, 0.26, 0.15, 0.32)
}

func mshcAddCaster(b *mshcBuckets, cx, cz, wheelR, wheelW, yaw float64) {
	// Wheel center at y = wheelR, slightly trailed behind swivel stem.
	trail := wheelR * 0.35
	wx := cx - math.Sin(yaw)*trail
	wz := cz - math.Cos(yaw)*trail

	mshcAddWheel(b.rubber, wx, wheelR, wz, wheelR, wheelW, yaw, 12)
	// Chrome axle hub & swivel fork.
	mshcAddWheel(b.metal, wx, wheelR, wz, wheelR*0.42, wheelW*1.12, yaw, 8)
	topY := wheelR*2.0 + 0.035
	mshcAddTube(b.metal, [3]float64{wx, wheelR, wz}, [3]float64{cx, topY, cz}, 0.011, 6, true)
	mshcAddBox(b.metal, cx, topY, cz, 0.055, 0.012, 0.055)
}

func mshcAddWirePanel(sm *mshcSubmesh, p00, p10, p11, p01 [3]float64, cols, rows int, wireR float64) {
	for i := 1; i < cols; i++ {
		u := float64(i) / float64(cols)
		a := mshcLerp3(p00, p10, u)
		c := mshcLerp3(p01, p11, u)
		mshcAddTube(sm, a, c, wireR, 5, false)
	}
	for j := 1; j < rows; j++ {
		v := float64(j) / float64(rows)
		a := mshcLerp3(p00, p01, v)
		c := mshcLerp3(p10, p11, v)
		mshcAddTube(sm, a, c, wireR, 5, false)
	}
}

// --- Geometry primitives ---

func mshcAddBox(sm *mshcSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		// +X
		{[3]float64{1, 0, 0}, [4][3]float64{
			{cx + hx, cy - hy, cz + hz}, {cx + hx, cy - hy, cz - hz},
			{cx + hx, cy + hy, cz - hz}, {cx + hx, cy + hy, cz + hz},
		}},
		// -X
		{[3]float64{-1, 0, 0}, [4][3]float64{
			{cx - hx, cy - hy, cz - hz}, {cx - hx, cy - hy, cz + hz},
			{cx - hx, cy + hy, cz + hz}, {cx - hx, cy + hy, cz - hz},
		}},
		// +Y
		{[3]float64{0, 1, 0}, [4][3]float64{
			{cx - hx, cy + hy, cz + hz}, {cx + hx, cy + hy, cz + hz},
			{cx + hx, cy + hy, cz - hz}, {cx - hx, cy + hy, cz - hz},
		}},
		// -Y
		{[3]float64{0, -1, 0}, [4][3]float64{
			{cx - hx, cy - hy, cz - hz}, {cx + hx, cy - hy, cz - hz},
			{cx + hx, cy - hy, cz + hz}, {cx - hx, cy - hy, cz + hz},
		}},
		// +Z
		{[3]float64{0, 0, 1}, [4][3]float64{
			{cx - hx, cy - hy, cz + hz}, {cx + hx, cy - hy, cz + hz},
			{cx + hx, cy + hy, cz + hz}, {cx - hx, cy + hy, cz + hz},
		}},
		// -Z
		{[3]float64{0, 0, -1}, [4][3]float64{
			{cx + hx, cy - hy, cz - hz}, {cx - hx, cy - hy, cz - hz},
			{cx - hx, cy + hy, cz - hz}, {cx + hx, cy + hy, cz - hz},
		}},
	}
	uvs := [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		base := uint32(len(sm.positions))
		n := math3d.Vec3{X: float32(f.n[0]), Y: float32(f.n[1]), Z: float32(f.n[2])}
		for k := 0; k < 4; k++ {
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(f.v[k][0]), Y: float32(f.v[k][1]), Z: float32(f.v[k][2]),
			})
			sm.normals = append(sm.normals, n)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: uvs[k][0], Y: uvs[k][1]})
		}
		sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
	}
}

func mshcAddOrientedBox(sm *mshcSubmesh, p0, p1 [3]float64, w, h float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	// Choose reference up vector not parallel to axis u.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	// s = normalize(cross(u, ref)), t = cross(s, u)
	sx, sy, sz := mshcNormalize3(uy*refZ-uz*refY, uz*refX-ux*refZ, ux*refY-uy*refX)
	tx, ty, tz := sy*uz-sz*uy, sz*ux-sx*uz, sx*uy-sy*ux

	hw, hh := w*0.5, h*0.5
	pt := func(p [3]float64, a, b float64) [3]float64 {
		return [3]float64{
			p[0] + sx*a + tx*b,
			p[1] + sy*a + ty*b,
			p[2] + sz*a + tz*b,
		}
	}

	c000 := pt(p0, -hw, -hh)
	c010 := pt(p0, hw, -hh)
	c011 := pt(p0, hw, hh)
	c001 := pt(p0, -hw, hh)

	c100 := pt(p1, -hw, -hh)
	c110 := pt(p1, hw, -hh)
	c111 := pt(p1, hw, hh)
	c101 := pt(p1, -hw, hh)

	mshcAddQuad(sm, c010, c110, c111, c011, [3]float64{sx, sy, sz})
	mshcAddQuad(sm, c100, c000, c001, c101, [3]float64{-sx, -sy, -sz})
	mshcAddQuad(sm, c001, c011, c111, c101, [3]float64{tx, ty, tz})
	mshcAddQuad(sm, c100, c110, c010, c000, [3]float64{-tx, -ty, -tz})
	mshcAddQuad(sm, c000, c010, c011, c001, [3]float64{-ux, -uy, -uz})
	mshcAddQuad(sm, c110, c100, c101, c111, [3]float64{ux, uy, uz})
}

func mshcAddQuad(sm *mshcSubmesh, a, b, c, d, n [3]float64) {
	base := uint32(len(sm.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	verts := [4][3]float64{a, b, c, d}
	uvs := [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for i := 0; i < 4; i++ {
		sm.positions = append(sm.positions, math3d.Vec3{
			X: float32(verts[i][0]), Y: float32(verts[i][1]), Z: float32(verts[i][2]),
		})
		sm.normals = append(sm.normals, nv)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: uvs[i][0], Y: uvs[i][1]})
	}
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mshcAddTube(sm *mshcSubmesh, p0, p1 [3]float64, radius float64, segs int, capped bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius <= 0 || segs < 3 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	sx, sy, sz := mshcNormalize3(uy*refZ-uz*refY, uz*refX-ux*refZ, ux*refY-uy*refX)
	tx, ty, tz := sy*uz-sz*uy, sz*ux-sx*uz, sx*uy-sy*ux

	base := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := sx*ca + tx*sa
		ny := sy*ca + ty*sa
		nz := sz*ca + tz*sa
		nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

		sm.positions = append(sm.positions, math3d.Vec3{
			X: float32(p0[0] + nx*radius),
			Y: float32(p0[1] + ny*radius),
			Z: float32(p0[2] + nz*radius),
		})
		sm.normals = append(sm.normals, nv)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: 0})

		sm.positions = append(sm.positions, math3d.Vec3{
			X: float32(p1[0] + nx*radius),
			Y: float32(p1[1] + ny*radius),
			Z: float32(p1[2] + nz*radius),
		})
		sm.normals = append(sm.normals, nv)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.indices = append(sm.indices, i0, i3, i2, i0, i1, i3)
	}

	if capped {
		// Start cap (-u)
		c0 := uint32(len(sm.positions))
		n0 := math3d.Vec3{X: float32(-ux), Y: float32(-uy), Z: float32(-uz)}
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])})
		sm.normals = append(sm.normals, n0)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := sx*ca + tx*sa
			ry := sy*ca + ty*sa
			rz := sz*ca + tz*sa
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(p0[0] + rx*radius),
				Y: float32(p0[1] + ry*radius),
				Z: float32(p0[2] + rz*radius),
			})
			sm.normals = append(sm.normals, n0)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, c0, c0+1+uint32(i), c0+1+uint32(i+1))
		}

		// End cap (+u)
		c1 := uint32(len(sm.positions))
		n1 := math3d.Vec3{X: float32(ux), Y: float32(uy), Z: float32(uz)}
		sm.positions = append(sm.positions, math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])})
		sm.normals = append(sm.normals, n1)
		sm.uvs = append(sm.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := sx*ca + tx*sa
			ry := sy*ca + ty*sa
			rz := sz*ca + tz*sa
			sm.positions = append(sm.positions, math3d.Vec3{
				X: float32(p1[0] + rx*radius),
				Y: float32(p1[1] + ry*radius),
				Z: float32(p1[2] + rz*radius),
			})
			sm.normals = append(sm.normals, n1)
			sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			sm.indices = append(sm.indices, c1, c1+1+uint32(i+1), c1+1+uint32(i))
		}
	}
}

func mshcAddWheel(sm *mshcSubmesh, cx, cy, cz, radius, width, yaw float64, segs int) {
	ax, az := math.Cos(yaw), math.Sin(yaw)
	hw := width * 0.5
	p0 := [3]float64{cx - ax*hw, cy, cz - az*hw}
	p1 := [3]float64{cx + ax*hw, cy, cz + az*hw}
	mshcAddTube(sm, p0, p1, radius, segs, true)
}

// --- Math, RNG, Color, and IO helpers ---

type mshcRNG struct {
	state uint64
}

func mshcNewRNG(seed int64) *mshcRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mshcRNG{state: s}
}

func (r *mshcRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mshcRNG) float64() float64 {
	return float64(r.next()>>11) * (1.0 / (1 << 53))
}

func mshcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mshcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func mshcLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mshcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mshcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mshcSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mshcHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mshcSRGBToLinear(float64(r) / 255.0),
		mshcSRGBToLinear(float64(g) / 255.0),
		mshcSRGBToLinear(float64(b) / 255.0),
	}
}

func mshcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-shoppingcart-*.tmp")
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
