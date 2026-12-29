package meshfi

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"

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
	mfengDefaultWidth  = 2.60
	mfengDefaultDepth  = 10.20
	mfengDefaultHeight = 3.65
	mfengDefaultElev   = 25.0
	mfengDefaultLit    = true
	mfengDefaultSeed   = int64(1)
)

type mfengOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Elev   float64
	Lit    bool
	Seed   int64
}

type mfengReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Elev      float64    `json:"elev"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials int        `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfengResult struct {
	clikit.Result
	mfengReport
}

func mfengStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "pumper":
		return 2.55, 8.40, 3.35
	case "crash":
		return 3.00, 10.60, 3.85
	default: // ladder
		return mfengDefaultWidth, mfengDefaultDepth, mfengDefaultHeight
	}
}

// mfengStyles maps the -style values of gen mesh firetruck that build the municipal aerial turntable ladder engine, engine-company pumper with a deck gun and 6x6 airport foam crash tender kiln gen mesh fireengine made, before it was merged into firetruck, to that builder's own style names.
var mfengStyles = map[string]string{"turntable": "ladder", "deck-gun": "pumper", "crash": "crash"}

// mfengOnly are the flags that only those presets read.
var mfengOnly = []string{"lit"}

// mfengFlags are those presets' own flags.
type mfengFlags struct {
	lit bool
}

func (f *mfengFlags) define(fs *flag.FlagSet) {
	fs.BoolVar(&f.lit, "lit", mfengDefaultLit, "with -style turntable, deck-gun or crash, light the headlights, taillights and red/white emergency lightbar")
}

// mfengArgs are the firetruck flags those presets read besides their own.
type mfengArgs struct {
	preset                      string
	width, length, height, elev float64
	seed                        int64
	out                         string
	asJSON                      bool
	flags                       mfengFlags
}

func mfengPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mfengRun builds -style turntable, deck-gun or crash with those builds' own defaults for every flag left unset: each build's own size, a ladder or monitor raised 25 degrees and seed 1.
func mfengRun(a *clikit.IO, set map[string]bool, v mfengArgs) error {
	for _, name := range []string{"ladder-extend", "ladder-yaw", "segments", "paint-color", "stripe-color", "chrome-color", "tire-color", "light-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	style := mfengStyles[v.preset]
	defW, defD, defH := mfengStyleDefaults(style)
	width := mfengPick(set, "width", v.width, defW)
	depth := mfengPick(set, "length", v.length, defD)
	height := mfengPick(set, "height", v.height, defH)
	elev := mfengPick(set, "ladder-angle", v.elev, mfengDefaultElev)
	seed := mfengPick(set, "seed", v.seed, mfengDefaultSeed)

	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return clikit.Usagef("-width must be finite and > 0 with -style %s, got %v", v.preset, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return clikit.Usagef("-length must be finite and > 0 with -style %s, got %v", v.preset, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return clikit.Usagef("-height must be finite and > 0 with -style %s, got %v", v.preset, height)
	}
	if math.IsNaN(elev) || math.IsInf(elev, 0) || elev < 0 || elev > 70 {
		return clikit.Usagef("-ladder-angle must be finite and between 0 and 70 degrees with -style %s, got %v", v.preset, elev)
	}

	opts := mfengOptions{
		Style:  style,
		Width:  width,
		Depth:  depth,
		Height: height,
		Elev:   elev,
		Lit:    v.flags.lit,
		Seed:   seed,
	}

	rep, err := mfengWriteGLB(v.out, opts)
	if err != nil {
		return err
	}
	rep.Style = v.preset

	doc := mfengResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshfiretruck"},
		mfengReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2fm, length=%.2fm, height=%.2fm, ladder-angle=%.1fdeg, lit=%t, verts=%d, tris=%d, mats=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Elev, rep.Lit, rep.Vertices, rep.Triangles, rep.Materials)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

// -----------------------------------------------------------------------------
// Palette, PBR materials, and top-level builder
// -----------------------------------------------------------------------------

type mfengMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  [3]float64
}

type mfengBuckets struct {
	body       *mfengSubmesh
	cabTop     *mfengSubmesh
	stripe     *mfengSubmesh
	aluminum   *mfengSubmesh
	chrome     *mfengSubmesh
	darkSteel  *mfengSubmesh
	rubber     *mfengSubmesh
	glass      *mfengSubmesh
	lightRed   *mfengSubmesh
	lightWhite *mfengSubmesh
	lightAmber *mfengSubmesh
}

func mfengNewBuckets() *mfengBuckets {
	return &mfengBuckets{
		body:       &mfengSubmesh{},
		cabTop:     &mfengSubmesh{},
		stripe:     &mfengSubmesh{},
		aluminum:   &mfengSubmesh{},
		chrome:     &mfengSubmesh{},
		darkSteel:  &mfengSubmesh{},
		rubber:     &mfengSubmesh{},
		glass:      &mfengSubmesh{},
		lightRed:   &mfengSubmesh{},
		lightWhite: &mfengSubmesh{},
		lightAmber: &mfengSubmesh{},
	}
}

func mfengMaterialsForStyle(style string, lit bool) []mfengMatSpec {
	redLens := mfengSRGBHex(0xe8, 0x1e, 0x1e)
	whiteLens := mfengSRGBHex(0xf8, 0xf6, 0xe8)
	amberLens := mfengSRGBHex(0xf6, 0xa8, 0x18)

	var redEm, whiteEm, amberEm [3]float64
	if lit {
		redEm = [3]float64{redLens[0] * 3.0, redLens[1] * 3.0, redLens[2] * 3.0}
		whiteEm = [3]float64{whiteLens[0] * 2.8, whiteLens[1] * 2.8, whiteLens[2] * 2.8}
		amberEm = [3]float64{amberLens[0] * 2.4, amberLens[1] * 2.4, amberLens[2] * 2.4}
	} else {
		redLens = mfengSRGBHex(0x6e, 0x16, 0x16)
		whiteLens = mfengSRGBHex(0x9a, 0xa4, 0xae)
		amberLens = mfengSRGBHex(0x88, 0x58, 0x14)
	}

	bodySpec := mfengMatSpec{
		name:      "fireengine_crimson_paint",
		color:     mfengSRGBHex(0xc4, 0x16, 0x1c),
		roughness: 0.24,
		metallic:  0.14,
	}
	cabTopSpec := mfengMatSpec{
		name:      "fireengine_white_cab",
		color:     mfengSRGBHex(0xf0, 0xf2, 0xf4),
		roughness: 0.26,
		metallic:  0.10,
	}
	stripeSpec := mfengMatSpec{
		name:      "fireengine_safety_stripe",
		color:     mfengSRGBHex(0xf2, 0xc8, 0x24),
		roughness: 0.30,
		metallic:  0.22,
	}

	if style == "crash" {
		bodySpec = mfengMatSpec{
			name:      "arff_lime_yellow_paint",
			color:     mfengSRGBHex(0xc8, 0xe0, 0x14),
			roughness: 0.26,
			metallic:  0.12,
		}
		cabTopSpec = mfengMatSpec{
			name:      "arff_crimson_accent",
			color:     mfengSRGBHex(0xc4, 0x16, 0x1c),
			roughness: 0.24,
			metallic:  0.14,
		}
		stripeSpec = mfengMatSpec{
			name:      "arff_reflective_silver",
			color:     mfengSRGBHex(0xee, 0xf2, 0xf5),
			roughness: 0.24,
			metallic:  0.34,
		}
	}

	return []mfengMatSpec{
		bodySpec,
		cabTopSpec,
		stripeSpec,
		{
			name:      "fireengine_diamond_aluminum",
			color:     mfengSRGBHex(0xbc, 0xc4, 0xcc),
			roughness: 0.36,
			metallic:  0.82,
		},
		{
			name:      "fireengine_mirror_chrome",
			color:     mfengSRGBHex(0xdc, 0xe2, 0xe8),
			roughness: 0.12,
			metallic:  0.96,
		},
		{
			name:      "fireengine_dark_steel",
			color:     mfengSRGBHex(0x2c, 0x31, 0x38),
			roughness: 0.48,
			metallic:  0.72,
		},
		{
			name:      "fireengine_tire_rubber",
			color:     mfengSRGBHex(0x18, 0x1a, 0x1d),
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "fireengine_cab_glass",
			color:     mfengSRGBHex(0x1e, 0x2d, 0x3b),
			roughness: 0.08,
			metallic:  0.18,
		},
		{
			name:      "fireengine_light_red",
			color:     redLens,
			roughness: 0.14,
			metallic:  0.06,
			emissive:  redEm,
		},
		{
			name:      "fireengine_light_white",
			color:     whiteLens,
			roughness: 0.12,
			metallic:  0.08,
			emissive:  whiteEm,
		},
		{
			name:      "fireengine_light_amber",
			color:     amberLens,
			roughness: 0.16,
			metallic:  0.06,
			emissive:  amberEm,
		},
	}
}

func mfengBuild(opts mfengOptions) (*scenemodel.Built, mfengReport, error) {
	b := mfengNewBuckets()
	rng := mfengNewRNG(opts.Seed)

	switch opts.Style {
	case "ladder":
		mfengBuildLadder(opts, rng, b)
	case "pumper":
		mfengBuildPumper(opts, rng, b)
	case "crash":
		mfengBuildCrash(opts, rng, b)
	default:
		return nil, mfengReport{}, fmt.Errorf("gen mesh firetruck: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mfengStyleDefaults(opts.Style)
	sx := opts.Width / defW
	sy := opts.Height / defH
	sz := opts.Depth / defD

	allBuckets := []*mfengSubmesh{
		b.body, b.cabTop, b.stripe, b.aluminum, b.chrome,
		b.darkSteel, b.rubber, b.glass, b.lightRed, b.lightWhite, b.lightAmber,
	}
	mfengScaleAndGround(allBuckets, sx, sy, sz)

	matSpecs := mfengMaterialsForStyle(opts.Style, opts.Lit)
	parts := make([]scenemodel.Part, 0, len(allBuckets))
	for i, m := range allBuckets {
		if len(m.positions) == 0 || len(m.indices) == 0 {
			continue
		}
		spec := matSpecs[i]
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: spec.name,
			BaseColor: math3d.Vec4{
				X: float32(spec.color[0]),
				Y: float32(spec.color[1]),
				Z: float32(spec.color[2]),
				W: 1.0,
			},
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
				Positions: m.positions,
				Normals:   m.normals,
				UVs:       m.uvs,
				Indices:   m.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fire_engine")
	if err := root.AddChild(node); err != nil {
		return nil, mfengReport{}, fmt.Errorf("gen mesh firetruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fire_engine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fire_engine",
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

	rep := mfengReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Elev:      opts.Elev,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: len(parts),
		BoundsMin: mfengCleanVec3(bMin),
		BoundsMax: mfengCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfengWriteGLB(outPath string, opts mfengOptions) (mfengReport, error) {
	built, rep, err := mfengBuild(opts)
	if err != nil {
		return mfengReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfengReport{}, fmt.Errorf("gen mesh firetruck: export glb: %w", err)
	}
	if err := mfengWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfengReport{}, fmt.Errorf("gen mesh firetruck: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Municipal Aerial Turntable Ladder Fire Engine
// Canonical bounds: ~2.60m W x 10.20m L (Z: -5.10..+5.10) x 3.65m H (stowed)
// -----------------------------------------------------------------------------

func mfengBuildLadder(opts mfengOptions, rng *mfengRNG, b *mfengBuckets) {
	elevRad := opts.Elev * math.Pi / 180.0
	yawRad := 0.0
	if opts.Elev > 3.0 {
		yawRad = (rng.float64()*2.0 - 1.0) * 6.0 * math.Pi / 180.0
	}
	slatCount := 8 + int(rng.float64()*3.0)
	flyExt := 0.25 + rng.float64()*0.35 // subtle deterministic extension offset

	wheelR := 0.56
	halfW := 1.24

	// 1. Heavy twin-rail chassis frame & axles.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.darkSteel, sx*0.52, 0.72, -0.05, 0.14, 0.26, 9.65)
	}
	// Crossmembers & undercarriage sump.
	for _, cz := range []float64{-4.4, -2.95, -1.2, 0.8, 2.6, 4.35} {
		mfengAddBox(b.darkSteel, 0, 0.70, cz, 1.16, 0.16, 0.18)
	}
	mfengAddBox(b.darkSteel, 0, 0.56, 3.0, 0.78, 0.28, 1.35) // engine sump

	// 3 axles: front steer + rear tandem duals.
	mfengAddAxleWheels(b, 3.35, wheelR, 0.34, halfW-0.14, false, false)
	mfengAddAxleWheels(b, -2.20, wheelR, 0.26, halfW-0.22, true, false)
	mfengAddAxleWheels(b, -3.60, wheelR, 0.26, halfW-0.22, true, false)

	// 2. Extended municipal crew cab (Z: +2.05 .. +4.78).
	mfengAddMunicipalCab(b, 2.05, 4.78, halfW, 0.84, 2.86, opts.Lit)

	// 3. Rear equipment body (Z: -4.90 .. +1.95).
	bodyZ0, bodyZ1 := -4.90, 1.95
	bodyLen := bodyZ1 - bodyZ0
	bodyMidZ := 0.5 * (bodyZ0 + bodyZ1)

	// Main crimson body core (upper & lower sections leaving wheel cutout clearance).
	mfengAddBox(b.body, 0, 1.72, bodyMidZ, halfW*2.0, 1.00, bodyLen)
	mfengAddBox(b.body, 0, 1.04, 0.25, halfW*2.0, 0.42, 3.35)                  // ahead of rear tandem
	mfengAddBox(b.body, 0, 1.04, -4.58, halfW*2.0, 0.42, 0.64)                 // behind rear tandem
	mfengAddBox(b.darkSteel, 0, 1.05, -2.90, 1.48, 0.50, 2.75)                 // inner wheel well box
	mfengAddBox(b.aluminum, 0, 2.25, bodyMidZ, halfW*1.96, 0.08, bodyLen-0.06) // diamond-plate top deck

	// Continuous reflective safety stripe along body sides.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.stripe, sx*(halfW+0.008), 1.48, 0.25, 0.02, 0.14, 3.36)
		mfengAddBox(b.stripe, sx*(halfW+0.008), 1.48, -4.58, 0.02, 0.14, 0.64)
		mfengAddBox(b.stripe, sx*(halfW+0.008), 1.96, -2.90, 0.02, 0.11, 2.85)
		// Chrome rub rails along lower skirt.
		mfengAddBox(b.chrome, sx*(halfW+0.02), 0.85, 0.25, 0.04, 0.07, 3.30)
		mfengAddBox(b.chrome, sx*(halfW+0.02), 0.85, -4.58, 0.04, 0.07, 0.60)
		// Wheel arch flares over tandem wheels.
		mfengAddBox(b.chrome, sx*(halfW+0.025), 1.32, -2.90, 0.05, 0.07, 2.70)
		// Roof side safety guard rails.
		mfengAddCylinderAxis(b.chrome, [3]float64{sx * (halfW - 0.10), 2.48, -4.75}, [3]float64{sx * (halfW - 0.10), 2.48, 1.80}, 0.022, 0.022, 8, true, true)
		for _, pz := range []float64{-4.65, -2.90, -1.10, 0.55, 1.70} {
			mfengAddCylinderAxis(b.chrome, [3]float64{sx * (halfW - 0.10), 2.26, pz}, [3]float64{sx * (halfW - 0.10), 2.49, pz}, 0.020, 0.020, 8, true, true)
		}
	}

	// Side brushed-aluminum roll-up equipment lockers (4 bays per side).
	for _, sx := range []float64{-1, 1} {
		mfengAddRollupLocker(b, sx*halfW, sx, 0.96, 2.10, 0.65, 1.75, slatCount)
		mfengAddRollupLocker(b, sx*halfW, sx, 0.96, 2.10, -0.80, 0.45, slatCount)
		mfengAddRollupLocker(b, sx*halfW, sx, 1.44, 2.12, -3.95, -1.80, slatCount-2)
		mfengAddRollupLocker(b, sx*halfW, sx, 0.96, 2.10, -4.82, -4.28, slatCount)
	}

	// Rear chevron face, step bumper, rear access ladder, and taillights.
	mfengAddRearDetails(b, -4.90, halfW, 0.84, 2.24, true)

	// 4. Four hydraulic outrigger stabilizer jacks (grounded cleanly at y=0).
	deploy := 0.0
	if opts.Elev > 5.0 {
		deploy = 0.26
	}
	for _, oz := range []float64{-1.15, -4.35} {
		for _, sx := range []float64{-1, 1} {
			// Outrigger housing box under body.
			mfengAddBox(b.darkSteel, sx*(halfW-0.12), 0.78, oz, 0.36, 0.24, 0.30)
			// Telescoping beam extending outward.
			footX := sx * (halfW + 0.06 + deploy)
			mfengAddBox(b.darkSteel, sx*(halfW+0.5*deploy), 0.78, oz, 0.22+deploy, 0.18, 0.22)
			// Vertical hydraulic jack cylinder.
			mfengAddCylinderAxis(b.darkSteel, [3]float64{footX, 0.88, oz}, [3]float64{footX, 0.12, oz}, 0.075, 0.075, 12, true, true)
			mfengAddCylinderAxis(b.chrome, [3]float64{footX, 0.44, oz}, [3]float64{footX, 0.06, oz}, 0.052, 0.052, 12, true, true)
			// Ground stabilizer pad resting at y = 0.
			mfengAddBox(b.stripe, footX, 0.035, oz, 0.28, 0.07, 0.28)
		}
	}

	// 5. Rear turntable pedestal (Z = -2.95, Y = 2.28 .. 2.86).
	pivotZ := -2.95
	pivotY := 2.86
	mfengAddCylinderAxis(b.darkSteel, [3]float64{0, 2.26, pivotZ}, [3]float64{0, 2.66, pivotZ}, 0.76, 0.68, 24, true, true)
	mfengAddCylinderAxis(b.chrome, [3]float64{0, 2.66, pivotZ}, [3]float64{0, 2.74, pivotZ}, 0.70, 0.70, 24, true, true)
	// Turntable side cheek plates holding ladder hinge pin.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.body, sx*0.42, 2.84, pivotZ, 0.10, 0.42, 0.78)
	}
	mfengAddCylinderAxis(b.chrome, [3]float64{-0.52, pivotY, pivotZ}, [3]float64{0.52, pivotY, pivotZ}, 0.055, 0.055, 12, true, true)
	// Operator control pedestal on left of turntable.
	mfengAddBox(b.aluminum, -0.78, 2.78, pivotZ-0.18, 0.34, 0.52, 0.38)
	mfengAddBox(b.darkSteel, -0.78, 3.06, pivotZ-0.18, 0.30, 0.08, 0.34)
	for _, lx := range []float64{-0.86, -0.78, -0.70} {
		mfengAddCylinderAxis(b.chrome, [3]float64{lx, 3.10, pivotZ - 0.16}, [3]float64{lx, 3.28, pivotZ - 0.10}, 0.014, 0.014, 6, true, true)
	}

	// Forward ladder support cradle behind cab.
	mfengAddBox(b.darkSteel, -0.44, 2.54, 1.72, 0.10, 0.56, 0.22)
	mfengAddBox(b.darkSteel, 0.44, 2.54, 1.72, 0.10, 0.56, 0.22)
	mfengAddBox(b.chrome, 0, 2.78, 1.72, 0.98, 0.08, 0.24)

	// 6. Multi-section telescoping aerial truss ladder (built in local +Z space, then pitched & yawed).
	ladAlum := &mfengSubmesh{}
	ladChrome := &mfengSubmesh{}
	ladRed := &mfengSubmesh{}
	ladSteel := &mfengSubmesh{}
	ladWhite := &mfengSubmesh{}

	// 3 nested telescoping sections: base, mid, fly.
	type mfengLadSec struct {
		z0, z1 float64
		halfW  float64
		railH  float64
		yOff   float64
	}
	sections := []mfengLadSec{
		{z0: -0.30, z1: 4.90, halfW: 0.40, railH: 0.46, yOff: 0.00},
		{z0: 0.40 + flyExt, z1: 6.10 + flyExt, halfW: 0.33, railH: 0.38, yOff: 0.04},
		{z0: 1.20 + flyExt*1.8, z1: 7.35 + flyExt*1.8, halfW: 0.26, railH: 0.30, yOff: 0.08},
	}

	for _, sec := range sections {
		secLen := sec.z1 - sec.z0
		midZ := 0.5 * (sec.z0 + sec.z1)
		yBot := sec.yOff
		yTop := sec.yOff + sec.railH

		// Lower main rails & upper truss handrails.
		for _, sx := range []float64{-1, 1} {
			x := sx * sec.halfW
			mfengAddBox(ladAlum, x, yBot, midZ, 0.065, 0.085, secLen)
			mfengAddBox(ladAlum, x, yTop, midZ, 0.048, 0.055, secLen)

			// Vertical posts and diagonal truss struts along side frames.
			nBays := int(math.Round(secLen / 0.62))
			if nBays < 4 {
				nBays = 4
			}
			for i := 0; i <= nBays; i++ {
				zPos := sec.z0 + float64(i)/float64(nBays)*secLen
				mfengAddCylinderAxis(ladAlum, [3]float64{x, yBot, zPos}, [3]float64{x, yTop, zPos}, 0.018, 0.018, 6, true, true)
				if i < nBays {
					zNext := sec.z0 + float64(i+1)/float64(nBays)*secLen
					if i%2 == 0 {
						mfengAddCylinderAxis(ladAlum, [3]float64{x, yBot, zPos}, [3]float64{x, yTop, zNext}, 0.015, 0.015, 6, true, true)
					} else {
						mfengAddCylinderAxis(ladAlum, [3]float64{x, yTop, zPos}, [3]float64{x, yBot, zNext}, 0.015, 0.015, 6, true, true)
					}
				}
			}
		}

		// Cylindrical rungs spanning between rails.
		nRungs := int(math.Round(secLen / 0.34))
		for i := 0; i <= nRungs; i++ {
			zPos := sec.z0 + float64(i)/float64(nRungs)*secLen
			mfengAddCylinderAxis(ladAlum, [3]float64{-sec.halfW, yBot + 0.02, zPos}, [3]float64{sec.halfW, yBot + 0.02, zPos}, 0.016, 0.016, 8, true, true)
		}
	}

	// Aerial tip rescue waterway pipe, monitor nozzle & twin scene floodlights.
	tipZ := sections[2].z1
	mfengAddCylinderAxis(ladChrome, [3]float64{0, -0.06, 0.10}, [3]float64{0, -0.06, tipZ - 0.15}, 0.045, 0.042, 10, true, true)
	mfengAddBox(ladSteel, 0, 0.14, tipZ+0.04, 0.56, 0.10, 0.16)
	mfengAddCylinderAxis(ladRed, [3]float64{0, -0.04, tipZ - 0.12}, [3]float64{0, 0.18, tipZ + 0.12}, 0.048, 0.044, 10, true, true)
	mfengAddCylinderAxis(ladChrome, [3]float64{0, 0.18, tipZ + 0.12}, [3]float64{0, 0.24, tipZ + 0.46}, 0.042, 0.030, 10, true, true)
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(ladSteel, sx*0.26, 0.24, tipZ-0.02, 0.12, 0.10, 0.08)
		mfengAddBox(ladWhite, sx*0.26, 0.24, tipZ+0.03, 0.10, 0.08, 0.03)
	}

	mfengAppendTransformed(b.aluminum, ladAlum, 0, pivotY, pivotZ, elevRad, yawRad)
	mfengAppendTransformed(b.chrome, ladChrome, 0, pivotY, pivotZ, elevRad, yawRad)
	mfengAppendTransformed(b.body, ladRed, 0, pivotY, pivotZ, elevRad, yawRad)
	mfengAppendTransformed(b.darkSteel, ladSteel, 0, pivotY, pivotZ, elevRad, yawRad)
	mfengAppendTransformed(b.lightWhite, ladWhite, 0, pivotY, pivotZ, elevRad, yawRad)

	// Twin hydraulic lift cylinders connecting turntable pedestal to elevated base rails.
	attachLocal := [3]float64{0, 0.02, 1.95}
	attY := attachLocal[1]*math.Cos(elevRad) + attachLocal[2]*math.Sin(elevRad)
	attZ := -attachLocal[1]*math.Sin(elevRad) + attachLocal[2]*math.Cos(elevRad)
	for _, sx := range []float64{-1, 1} {
		lx := sx * 0.38
		ax := lx*math.Cos(yawRad) + attZ*math.Sin(yawRad)
		az := -lx*math.Sin(yawRad) + attZ*math.Cos(yawRad)
		p0 := [3]float64{sx * 0.42, 2.52, pivotZ + 0.45}
		p1 := [3]float64{ax, pivotY + attY, pivotZ + az}
		mid := [3]float64{
			p0[0] + (p1[0]-p0[0])*0.58,
			p0[1] + (p1[1]-p0[1])*0.58,
			p0[2] + (p1[2]-p0[2])*0.58,
		}
		mfengAddCylinderAxis(b.darkSteel, p0, mid, 0.062, 0.062, 10, true, true)
		mfengAddCylinderAxis(b.chrome, mid, p1, 0.042, 0.042, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Classic Engine-Company Fire Pumper Truck
// Canonical bounds: ~2.55m W x 8.40m L (Z: -4.20..+4.20) x 3.35m H
// -----------------------------------------------------------------------------

func mfengBuildPumper(opts mfengOptions, rng *mfengRNG, b *mfengBuckets) {
	elevRad := opts.Elev * math.Pi / 180.0
	yawRad := (rng.float64()*2.0 - 1.0) * 14.0 * math.Pi / 180.0
	slatCount := 7 + int(rng.float64()*3.0)
	hoseLayers := 4 + int(rng.float64()*2.0)

	wheelR := 0.54
	halfW := 1.22

	// 1. Chassis frame & 2 heavy axles.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.darkSteel, sx*0.50, 0.68, -0.05, 0.13, 0.24, 7.90)
	}
	for _, cz := range []float64{-3.6, -2.05, -0.4, 1.2, 2.65, 3.6} {
		mfengAddBox(b.darkSteel, 0, 0.66, cz, 1.12, 0.15, 0.16)
	}
	mfengAddAxleWheels(b, 2.65, wheelR, 0.34, halfW-0.14, false, false)
	mfengAddAxleWheels(b, -2.05, wheelR, 0.26, halfW-0.22, true, false)

	// 2. Crew Cab (Z: +1.35 .. +3.90).
	mfengAddMunicipalCab(b, 1.35, 3.90, halfW, 0.80, 2.82, opts.Lit)

	// 3. Midship Pump-Control Module (Z: +0.15 .. +1.30).
	pumpZ0, pumpZ1 := 0.15, 1.30
	pumpMidZ := 0.5 * (pumpZ0 + pumpZ1)
	mfengAddBox(b.aluminum, 0, 1.62, pumpMidZ, halfW*1.94, 1.56, pumpZ1-pumpZ0)
	mfengAddBox(b.darkSteel, 0, 1.62, pumpMidZ, halfW*1.98, 1.44, 0.96)
	// Crosslay pre-connect hose trays above pump panel.
	for _, cz := range []float64{0.42, 0.98} {
		mfengAddBox(b.cabTop, 0, 2.24, cz, halfW*1.86, 0.18, 0.24)
		mfengAddBox(b.stripe, 0, 2.35, cz, halfW*1.82, 0.08, 0.20)
	}
	mfengAddBox(b.aluminum, 0, 2.46, pumpMidZ, halfW*1.96, 0.08, pumpZ1-pumpZ0)

	// Left & right pump-control panels: steamer intake, discharge valves, pressure gauges & pull levers.
	for _, sx := range []float64{-1, 1} {
		px := sx * (halfW - 0.02)
		mfengAddBox(b.aluminum, px, 1.54, pumpMidZ, 0.06, 1.24, 0.96)
		// Large chrome steamer suction intake port with cap.
		mfengAddCylinderAxis(b.chrome, [3]float64{px, 1.24, pumpMidZ}, [3]float64{px + sx*0.14, 1.24, pumpMidZ}, 0.13, 0.13, 16, true, true)
		mfengAddCylinderAxis(b.darkSteel, [3]float64{px + sx*0.14, 1.24, pumpMidZ}, [3]float64{px + sx*0.18, 1.24, pumpMidZ}, 0.10, 0.09, 12, true, true)
		// Two flanking discharge outlets.
		for _, dz := range []float64{-0.30, 0.30} {
			mfengAddCylinderAxis(b.chrome, [3]float64{px, 1.28, pumpMidZ + dz}, [3]float64{px + sx*0.12, 1.28, pumpMidZ + dz}, 0.065, 0.065, 12, true, true)
		}
		// Row of 4 pressure gauges (chrome bezels + white faces).
		for i := 0; i < 4; i++ {
			gz := pumpZ0 + 0.22 + float64(i)*0.24
			mfengAddCylinderAxis(b.chrome, [3]float64{px, 1.88, gz}, [3]float64{px + sx*0.045, 1.88, gz}, 0.055, 0.055, 12, true, true)
			mfengAddCylinderAxis(b.cabTop, [3]float64{px + sx*0.045, 1.88, gz}, [3]float64{px + sx*0.055, 1.88, gz}, 0.042, 0.042, 12, true, true)
		}
		// Row of color-coded T-handle valve levers.
		for i := 0; i < 4; i++ {
			vz := pumpZ0 + 0.22 + float64(i)*0.24
			mfengAddCylinderAxis(b.chrome, [3]float64{px, 1.62, vz}, [3]float64{px + sx*0.10, 1.62, vz}, 0.016, 0.016, 8, true, true)
			handleBucket := b.body
			if i%2 == 1 {
				handleBucket = b.stripe
			}
			mfengAddBox(handleBucket, px+sx*0.11, 1.62, vz, 0.035, 0.035, 0.11)
		}
		// Chrome pump running board step.
		mfengAddBox(b.aluminum, sx*(halfW+0.08), 0.72, pumpMidZ, 0.22, 0.06, 1.08)
	}

	// 4. Deck Water Monitor Cannon (deluge gun) atop pump module, pitched by opts.Elev.
	monPivotY := 2.74
	monPivotZ := pumpMidZ
	mfengAddCylinderAxis(b.darkSteel, [3]float64{0, 2.48, monPivotZ}, [3]float64{0, monPivotY, monPivotZ}, 0.11, 0.09, 14, true, true)
	mfengAddCylinderAxis(b.chrome, [3]float64{0, 2.66, monPivotZ}, [3]float64{0, 2.74, monPivotZ}, 0.12, 0.12, 14, true, true)

	monBody := &mfengSubmesh{}
	monChrome := &mfengSubmesh{}
	monSteel := &mfengSubmesh{}
	mfengAddCylinderAxis(monBody, [3]float64{0, 0, -0.14}, [3]float64{0, 0.04, 0.34}, 0.075, 0.068, 12, true, true)
	mfengAddCylinderAxis(monChrome, [3]float64{0, 0.04, 0.34}, [3]float64{0, 0.06, 0.88}, 0.064, 0.046, 12, true, true)
	mfengAddCylinderAxis(monChrome, [3]float64{0, 0.06, 0.88}, [3]float64{0, 0.06, 0.98}, 0.058, 0.052, 12, true, true)
	// Side handwheel for elevation control.
	mfengAddCylinderAxis(monSteel, [3]float64{0.08, 0.02, 0.04}, [3]float64{0.20, 0.02, 0.04}, 0.018, 0.018, 8, true, true)
	mfengAddCylinderAxis(monChrome, [3]float64{0.19, 0.02, 0.04}, [3]float64{0.22, 0.02, 0.04}, 0.11, 0.11, 14, true, true)

	mfengAppendTransformed(b.body, monBody, 0, monPivotY, monPivotZ, elevRad, yawRad)
	mfengAppendTransformed(b.chrome, monChrome, 0, monPivotY, monPivotZ, elevRad, yawRad)
	mfengAppendTransformed(b.darkSteel, monSteel, 0, monPivotY, monPivotZ, elevRad, yawRad)

	// 5. Rear Equipment Body & Open Upper Hose Bed (Z: -4.02 .. +0.15).
	bodyZ0, bodyZ1 := -4.02, 0.15
	bodyLen := bodyZ1 - bodyZ0
	bodyMidZ := 0.5 * (bodyZ0 + bodyZ1)

	// Left & right high side walls forming the open top hose bed trough.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.body, sx*(halfW-0.30), 1.80, bodyMidZ, 0.60, 1.24, bodyLen)
		mfengAddBox(b.body, sx*(halfW-0.30), 1.02, -0.58, 0.60, 0.44, 1.46) // ahead of rear axle
		mfengAddBox(b.body, sx*(halfW-0.30), 1.02, -3.42, 0.60, 0.44, 1.20) // behind rear axle
		mfengAddBox(b.aluminum, sx*(halfW-0.30), 2.44, bodyMidZ, 0.58, 0.06, bodyLen-0.04)
		// Reflective safety stripe.
		mfengAddBox(b.stripe, sx*(halfW+0.008), 1.44, -0.58, 0.02, 0.14, 1.46)
		mfengAddBox(b.stripe, sx*(halfW+0.008), 1.44, -3.42, 0.02, 0.14, 1.20)
		mfengAddBox(b.stripe, sx*(halfW+0.008), 1.98, -2.05, 0.02, 0.11, 1.56)
		// Chrome rub rails & wheel arch flare.
		mfengAddBox(b.chrome, sx*(halfW+0.02), 0.82, -0.58, 0.04, 0.06, 1.40)
		mfengAddBox(b.chrome, sx*(halfW+0.02), 0.82, -3.42, 0.04, 0.06, 1.14)
		mfengAddBox(b.chrome, sx*(halfW+0.025), 1.30, -2.05, 0.05, 0.07, 1.48)

		// 3 roll-up equipment lockers per side.
		mfengAddRollupLocker(b, sx*halfW, sx, 0.92, 2.26, -1.20, 0.02, slatCount)
		mfengAddRollupLocker(b, sx*halfW, sx, 1.44, 2.26, -2.72, -1.36, slatCount-2)
		mfengAddRollupLocker(b, sx*halfW, sx, 0.92, 2.26, -3.92, -2.86, slatCount)
	}
	// Center water tank floor under hose bed.
	mfengAddBox(b.darkSteel, 0, 1.44, bodyMidZ, 1.32, 1.14, bodyLen-0.12)
	mfengAddBox(b.aluminum, 0, 2.04, bodyMidZ, 1.28, 0.06, bodyLen-0.12)

	// Accordion-folded & rolled hose packs inside the open hose bed.
	for i := 0; i < hoseLayers; i++ {
		hx := -0.46 + float64(i)*(0.92/math.Max(float64(hoseLayers-1), 1.0))
		hoseBucket := b.cabTop
		if i%2 == 1 {
			hoseBucket = b.stripe
		}
		mfengAddBox(hoseBucket, hx, 2.28, bodyMidZ+0.04, 0.16, 0.36, bodyLen-0.28)
		// Rolled hose end loop visible at rear of hose bed.
		mfengAddCylinderAxis(hoseBucket, [3]float64{hx - 0.07, 2.28, bodyZ0 + 0.16}, [3]float64{hx + 0.07, 2.28, bodyZ0 + 0.16}, 0.14, 0.14, 10, true, true)
		mfengAddCylinderAxis(b.chrome, [3]float64{hx - 0.075, 2.28, bodyZ0 + 0.16}, [3]float64{hx + 0.075, 2.28, bodyZ0 + 0.16}, 0.055, 0.055, 8, true, true)
		if i < hoseLayers-1 {
			// Aluminum hose bed divider plate.
			mfengAddBox(b.aluminum, hx+0.11, 2.28, bodyMidZ, 0.025, 0.42, bodyLen-0.18)
		}
	}

	// Right-side exterior ground-ladder rack & hard suction hose tubes.
	rackX := halfW + 0.11
	for _, rz := range []float64{-3.50, -0.45} {
		mfengAddBox(b.darkSteel, halfW+0.06, 2.18, rz, 0.14, 0.08, 0.08)
		mfengAddBox(b.darkSteel, halfW+0.06, 1.76, rz, 0.14, 0.08, 0.08)
	}
	// Stowed 2-rail aluminum extension ladder on right side.
	mfengAddBox(b.aluminum, rackX, 2.22, -1.95, 0.06, 0.07, 3.70)
	mfengAddBox(b.aluminum, rackX, 1.82, -1.95, 0.06, 0.07, 3.70)
	for i := 0; i <= 11; i++ {
		rz := -3.65 + float64(i)*0.31
		mfengAddCylinderAxis(b.aluminum, [3]float64{rackX, 1.84, rz}, [3]float64{rackX, 2.20, rz}, 0.015, 0.015, 6, true, true)
	}
	// Left-side stowed hard suction hose tube with chrome couplings.
	mfengAddCylinderAxis(b.rubber, [3]float64{-(halfW + 0.09), 2.38, -3.75}, [3]float64{-(halfW + 0.09), 2.38, -0.15}, 0.075, 0.075, 10, true, true)
	mfengAddCylinderAxis(b.chrome, [3]float64{-(halfW + 0.09), 2.38, -3.82}, [3]float64{-(halfW + 0.09), 2.38, -3.68}, 0.088, 0.088, 10, true, true)
	mfengAddCylinderAxis(b.chrome, [3]float64{-(halfW + 0.09), 2.38, -0.22}, [3]float64{-(halfW + 0.09), 2.38, -0.08}, 0.088, 0.088, 10, true, true)

	// Rear chevron face, diamond-plate tailboard, rear grab rails & warning lights.
	mfengAddRearDetails(b, -4.02, halfW, 0.80, 2.42, true)
}

// -----------------------------------------------------------------------------
// Style 3: 6x6 Airport ARFF Foam Crash Tender
// Canonical bounds: ~3.00m W x 10.60m L (Z: -5.30..+5.30) x 3.85m H
// -----------------------------------------------------------------------------

func mfengBuildCrash(opts mfengOptions, rng *mfengRNG, b *mfengBuckets) {
	elevRad := opts.Elev * math.Pi / 180.0
	yawRad := (rng.float64()*2.0 - 1.0) * 10.0 * math.Pi / 180.0
	slatCount := 8 + int(rng.float64()*3.0)

	wheelR := 0.72
	halfW := 1.46

	// 1. Heavy 6x6 off-road chassis & oversized tires.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.darkSteel, sx*0.58, 0.90, -0.05, 0.18, 0.30, 9.90)
	}
	for _, cz := range []float64{-4.6, -3.55, -1.75, 0.4, 2.0, 3.10, 4.4} {
		mfengAddBox(b.darkSteel, 0, 0.86, cz, 1.32, 0.18, 0.22)
	}
	mfengAddAxleWheels(b, 3.10, wheelR, 0.50, halfW-0.26, false, true)
	mfengAddAxleWheels(b, -1.75, wheelR, 0.50, halfW-0.26, false, true)
	mfengAddAxleWheels(b, -3.55, wheelR, 0.50, halfW-0.26, false, true)

	// 2. Angular panoramic ARFF cockpit cab (Z: +2.00 .. +5.10).
	// Lower cab hull & sloped nose.
	mfengAddBox(b.body, 0, 1.72, 3.35, halfW*1.94, 0.92, 2.65)
	// Angled front lower nose fascia.
	mfengAddRotatedBox(b.body, 0, 1.56, 4.80, halfW*1.86, 0.84, 0.54, 0.22, 0, 0)
	// Bold crimson-red horizontal livery band wrapping cab & nose.
	mfengAddBox(b.cabTop, 0, 1.76, 3.40, halfW*1.96, 0.24, 2.75)
	mfengAddBox(b.stripe, 0, 1.56, 3.40, halfW*1.96, 0.10, 2.75)

	// Sloped panoramic cockpit cabin & wraparound windshield.
	mfengAddBox(b.body, 0, 2.62, 2.78, halfW*1.86, 0.96, 1.55)
	mfengAddBox(b.body, 0, 3.16, 3.05, halfW*1.76, 0.18, 2.10) // cab roof cap
	// Forward-raked panoramic windshield glass + dark mullions.
	mfengAddRotatedBox(b.glass, 0, 2.58, 4.18, halfW*1.72, 1.02, 0.08, -0.44, 0, 0)
	for _, mx := range []float64{-0.84, 0.0, 0.84} {
		mfengAddRotatedBox(b.darkSteel, mx, 2.58, 4.21, 0.07, 1.04, 0.09, -0.44, 0, 0)
	}
	// Side panoramic cockpit windows & doors.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.glass, sx*(halfW-0.06), 2.58, 3.18, 0.06, 0.78, 1.52)
		mfengAddBox(b.darkSteel, sx*(halfW-0.04), 2.58, 2.96, 0.07, 0.82, 0.08)
		// Heavy angular mirrors.
		mfengAddCylinderAxis(b.darkSteel, [3]float64{sx * (halfW - 0.05), 2.86, 3.92}, [3]float64{sx * (halfW + 0.24), 2.86, 4.02}, 0.025, 0.025, 8, true, true)
		mfengAddCylinderAxis(b.darkSteel, [3]float64{sx * (halfW - 0.05), 2.18, 3.92}, [3]float64{sx * (halfW + 0.24), 2.18, 4.02}, 0.025, 0.025, 8, true, true)
		mfengAddBox(b.darkSteel, sx*(halfW+0.25), 2.52, 4.02, 0.08, 0.56, 0.18)
		mfengAddBox(b.chrome, sx*(halfW+0.21), 2.52, 3.94, 0.02, 0.50, 0.14)
	}

	// Heavy sloped front steel skid bumper, quad headlights, & bumper foam turret.
	mfengAddBox(b.darkSteel, 0, 0.94, 5.02, halfW*1.96, 0.42, 0.48)
	mfengAddBox(b.chrome, 0, 0.94, 5.26, halfW*1.86, 0.24, 0.08)
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.lightWhite, sx*1.04, 1.38, 4.98, 0.34, 0.16, 0.08)
		mfengAddBox(b.lightAmber, sx*1.30, 1.38, 4.96, 0.14, 0.14, 0.08)
		mfengAddBox(b.lightRed, sx*0.64, 1.38, 5.00, 0.22, 0.12, 0.08)
		// Front tow shackles.
		mfengAddBox(b.chrome, sx*0.62, 0.88, 5.30, 0.10, 0.12, 0.12)
	}

	// Bumper low-attack foam turret nozzle (pitches gently with elev * 0.45).
	bumpElev := elevRad * 0.45
	mfengAddCylinderAxis(b.darkSteel, [3]float64{0, 1.14, 5.08}, [3]float64{0, 1.34, 5.08}, 0.12, 0.10, 12, true, true)
	btBody := &mfengSubmesh{}
	btChrome := &mfengSubmesh{}
	mfengAddCylinderAxis(btBody, [3]float64{0, 0, -0.06}, [3]float64{0, 0.04, 0.32}, 0.08, 0.07, 10, true, true)
	mfengAddCylinderAxis(btChrome, [3]float64{0, 0.04, 0.32}, [3]float64{0, 0.06, 0.68}, 0.065, 0.048, 10, true, true)
	mfengAppendTransformed(b.cabTop, btBody, 0, 1.36, 5.08, bumpElev, yawRad*0.5)
	mfengAppendTransformed(b.chrome, btChrome, 0, 1.36, 5.08, bumpElev, yawRad*0.5)

	// 3. Massive chamfered tank & engine superstructure (Z: -5.12 .. +2.02).
	tankZ0, tankZ1 := -5.12, 2.02
	tankLen := tankZ1 - tankZ0
	tankMidZ := 0.5 * (tankZ0 + tankZ1)

	// Main lower & mid body.
	mfengAddBox(b.body, 0, 2.08, tankMidZ, halfW*1.96, 1.48, tankLen)
	// Chamfered upper tank crown.
	mfengAddBox(b.body, 0, 3.00, tankMidZ, halfW*1.68, 0.44, tankLen-0.16)
	mfengAddBox(b.aluminum, 0, 3.24, tankMidZ, halfW*1.58, 0.08, tankLen-0.24) // roof diamond-plate catwalk

	// Bold crimson & silver side livery + angular wheel arches + roll-up lockers + engine louvers.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.cabTop, sx*(halfW-0.01), 1.76, tankMidZ, 0.04, 0.24, tankLen+0.02)
		mfengAddBox(b.stripe, sx*(halfW-0.01), 1.56, tankMidZ, 0.04, 0.10, tankLen+0.02)
		// Angular dark-steel wheel fender flares over all 3 axles.
		for _, wz := range []float64{3.10, -1.75, -3.55} {
			mfengAddBox(b.darkSteel, sx*(halfW+0.02), 1.58, wz, 0.10, 0.12, 1.58)
		}
		// Side equipment roll-up lockers in mid-body bay (between front & rear axles).
		mfengAddRollupLocker(b, sx*(halfW-0.02), sx, 1.12, 2.66, 0.45, 1.78, slatCount)
		mfengAddRollupLocker(b, sx*(halfW-0.02), sx, 1.12, 2.66, -0.82, 0.30, slatCount)

		// Rear engine radiator intake louver grilles.
		for j := 0; j < 6; j++ {
			ly := 1.96 + float64(j)*0.14
			mfengAddBox(b.darkSteel, sx*(halfW-0.01), ly, -3.95, 0.06, 0.07, 1.78)
		}
		// Roof safety handrails along catwalk.
		mfengAddCylinderAxis(b.chrome, [3]float64{sx * (halfW - 0.32), 3.50, -4.90}, [3]float64{sx * (halfW - 0.32), 3.50, 1.80}, 0.024, 0.024, 8, true, true)
		for _, pz := range []float64{-4.80, -3.10, -1.40, 0.30, 1.70} {
			mfengAddCylinderAxis(b.chrome, [3]float64{sx * (halfW - 0.32), 3.26, pz}, [3]float64{sx * (halfW - 0.32), 3.51, pz}, 0.020, 0.020, 8, true, true)
		}
		// Twin vertical chrome exhaust stacks behind mid-body.
		mfengAddCylinderAxis(b.chrome, [3]float64{sx * (halfW - 0.44), 3.24, -4.45}, [3]float64{sx * (halfW - 0.44), 3.84, -4.45}, 0.075, 0.072, 12, true, true)
		mfengAddCylinderAxis(b.darkSteel, [3]float64{sx * (halfW - 0.44), 3.80, -4.45}, [3]float64{sx * (halfW - 0.44), 3.92, -4.52}, 0.070, 0.068, 10, true, true)
	}

	// 4. Primary Roof Foam Turret Monitor (pitched by opts.Elev, 0..70 deg).
	turretZ := 2.48
	turretY := 3.44
	mfengAddCylinderAxis(b.darkSteel, [3]float64{0, 3.22, turretZ}, [3]float64{0, turretY, turretZ}, 0.28, 0.22, 16, true, true)
	mfengAddCylinderAxis(b.chrome, [3]float64{0, turretY - 0.06, turretZ}, [3]float64{0, turretY + 0.04, turretZ}, 0.24, 0.24, 16, true, true)

	rtRed := &mfengSubmesh{}
	rtChrome := &mfengSubmesh{}
	rtSteel := &mfengSubmesh{}
	rtWhite := &mfengSubmesh{}

	// Articulated turret yoke + dual foam & dry-chemical cannon barrels.
	mfengAddBox(rtSteel, 0, 0.08, 0.0, 0.44, 0.22, 0.42)
	mfengAddCylinderAxis(rtRed, [3]float64{-0.12, 0.14, -0.18}, [3]float64{-0.12, 0.16, 0.56}, 0.095, 0.085, 12, true, true)
	mfengAddCylinderAxis(rtRed, [3]float64{0.12, 0.14, -0.18}, [3]float64{0.12, 0.16, 0.56}, 0.095, 0.085, 12, true, true)
	mfengAddCylinderAxis(rtChrome, [3]float64{-0.12, 0.16, 0.56}, [3]float64{-0.12, 0.18, 1.65}, 0.082, 0.058, 12, true, true)
	mfengAddCylinderAxis(rtChrome, [3]float64{0.12, 0.16, 0.56}, [3]float64{0.12, 0.18, 1.48}, 0.072, 0.052, 12, true, true)
	// Flared foam aspirator nozzle shrouds.
	mfengAddCylinderAxis(rtRed, [3]float64{-0.12, 0.18, 1.52}, [3]float64{-0.12, 0.18, 1.78}, 0.085, 0.105, 12, true, true)
	mfengAddCylinderAxis(rtRed, [3]float64{0.12, 0.18, 1.38}, [3]float64{0.12, 0.18, 1.60}, 0.075, 0.090, 12, true, true)
	// Turret-mounted forward spotlight.
	mfengAddBox(rtSteel, 0, 0.30, 0.22, 0.18, 0.12, 0.12)
	mfengAddBox(rtWhite, 0, 0.30, 0.29, 0.15, 0.09, 0.03)

	mfengAppendTransformed(b.cabTop, rtRed, 0, turretY, turretZ, elevRad, yawRad)
	mfengAppendTransformed(b.chrome, rtChrome, 0, turretY, turretZ, elevRad, yawRad)
	mfengAppendTransformed(b.darkSteel, rtSteel, 0, turretY, turretZ, elevRad, yawRad)
	mfengAppendTransformed(b.lightWhite, rtWhite, 0, turretY, turretZ, elevRad, yawRad)

	// 5. ARFF roof emergency lightbars & warning beacons.
	mfengAddLightbar(b, 3.74, 3.30, halfW*1.38)
	// Rear deck warning beacons & rear chevron bumper/taillights.
	for _, sx := range []float64{-1, 1} {
		mfengAddCylinderAxis(b.darkSteel, [3]float64{sx * 0.92, 3.26, -4.92}, [3]float64{sx * 0.92, 3.36, -4.92}, 0.09, 0.09, 12, true, true)
		mfengAddCylinderAxis(b.lightRed, [3]float64{sx * 0.92, 3.36, -4.92}, [3]float64{sx * 0.92, 3.54, -4.92}, 0.085, 0.078, 12, true, true)
	}
	mfengAddRearDetails(b, -5.12, halfW, 1.06, 2.86, false)
}

// -----------------------------------------------------------------------------
// Shared Fire Engine Sub-Assemblies
// -----------------------------------------------------------------------------

func mfengAddMunicipalCab(b *mfengBuckets, z0, z1, halfW, yBot, yTop float64, _ bool) {
	cabLen := z1 - z0
	cabMidZ := 0.5 * (z0 + z1)
	splitY := yBot + (yTop-yBot)*0.62

	// Lower crimson cab + upper glossy white two-tone cab roof.
	mfengAddBox(b.body, 0, 0.5*(yBot+splitY), cabMidZ, halfW*2.0, splitY-yBot, cabLen)
	mfengAddBox(b.cabTop, 0, 0.5*(splitY+yTop), cabMidZ-0.02, halfW*1.96, yTop-splitY, cabLen-0.04)

	// Continuous safety stripe wrapping cab doors.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.stripe, sx*(halfW+0.008), yBot+0.64, cabMidZ, 0.02, 0.14, cabLen-0.04)
		// Front & rear crew side windows.
		mfengAddBox(b.glass, sx*(halfW-0.01), splitY+0.26, z1-0.66, 0.04, 0.52, 0.92)
		mfengAddBox(b.glass, sx*(halfW-0.01), splitY+0.26, z0+0.64, 0.04, 0.52, 0.86)
		// Chrome door handles & vertical grab rails.
		mfengAddBox(b.chrome, sx*(halfW+0.02), splitY-0.14, z1-0.96, 0.04, 0.05, 0.16)
		mfengAddBox(b.chrome, sx*(halfW+0.02), splitY-0.14, z0+0.34, 0.04, 0.05, 0.16)
		mfengAddCylinderAxis(b.chrome, [3]float64{sx * (halfW + 0.03), yBot + 0.42, z0 + 0.16}, [3]float64{sx * (halfW + 0.03), splitY + 0.12, z0 + 0.16}, 0.018, 0.018, 8, true, true)
		// Side mirrors on tubular chrome brackets.
		mfengAddCylinderAxis(b.chrome, [3]float64{sx * halfW, splitY + 0.44, z1 - 0.18}, [3]float64{sx * (halfW + 0.22), splitY + 0.44, z1 - 0.06}, 0.018, 0.018, 8, true, true)
		mfengAddCylinderAxis(b.chrome, [3]float64{sx * halfW, splitY - 0.04, z1 - 0.18}, [3]float64{sx * (halfW + 0.22), splitY - 0.04, z1 - 0.06}, 0.018, 0.018, 8, true, true)
		mfengAddBox(b.chrome, sx*(halfW+0.23), splitY+0.20, z1-0.06, 0.06, 0.48, 0.14)
	}

	// Split panoramic windshield with center dark mullion.
	mfengAddBox(b.glass, -0.56, splitY+0.28, z1-0.01, 0.98, 0.58, 0.05)
	mfengAddBox(b.glass, 0.56, splitY+0.28, z1-0.01, 0.98, 0.58, 0.05)
	mfengAddBox(b.darkSteel, 0, splitY+0.28, z1+0.01, 0.09, 0.62, 0.06)
	// Windshield wipers.
	for _, wx := range []float64{-0.52, 0.52} {
		mfengAddBox(b.darkSteel, wx, splitY+0.04, z1+0.04, 0.42, 0.025, 0.03)
	}

	// Extended front diamond-plate & chrome bumper.
	mfengAddBox(b.chrome, 0, yBot+0.02, z1+0.18, halfW*2.06, 0.28, 0.34)
	mfengAddBox(b.aluminum, 0, yBot+0.17, z1+0.16, halfW*2.00, 0.04, 0.30)
	mfengAddBox(b.rubber, 0, yBot+0.02, z1+0.36, halfW*1.90, 0.08, 0.04)
	// Front Q-siren chrome housing on bumper.
	mfengAddCylinderAxis(b.chrome, [3]float64{-0.46, yBot + 0.24, z1 + 0.10}, [3]float64{-0.46, yBot + 0.24, z1 + 0.32}, 0.11, 0.11, 14, true, true)
	mfengAddCylinderAxis(b.darkSteel, [3]float64{-0.46, yBot + 0.24, z1 + 0.31}, [3]float64{-0.46, yBot + 0.24, z1 + 0.34}, 0.08, 0.08, 12, true, true)

	// Chrome radiator grille with horizontal louver slats.
	mfengAddBox(b.darkSteel, 0, yBot+0.68, z1+0.01, 1.18, 0.64, 0.05)
	mfengAddBox(b.chrome, 0, yBot+0.68, z1+0.02, 1.24, 0.70, 0.03)
	for i := 0; i < 6; i++ {
		gy := yBot + 0.44 + float64(i)*0.095
		mfengAddBox(b.chrome, 0, gy, z1+0.04, 1.14, 0.032, 0.04)
	}

	// Quad headlights, amber turn signals & red grill emergency flashers.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.chrome, sx*0.92, yBot+0.56, z1+0.02, 0.42, 0.22, 0.04)
		mfengAddBox(b.lightWhite, sx*0.84, yBot+0.56, z1+0.045, 0.16, 0.15, 0.03)
		mfengAddBox(b.lightWhite, sx*1.02, yBot+0.56, z1+0.045, 0.14, 0.15, 0.03)
		mfengAddBox(b.lightAmber, sx*0.92, yBot+0.38, z1+0.04, 0.34, 0.08, 0.03)
		mfengAddBox(b.lightRed, sx*0.92, yBot+0.82, z1+0.04, 0.26, 0.12, 0.03)
	}

	// 5 roof cab clearance marker lights.
	for i := -2; i <= 2; i++ {
		mx := float64(i) * 0.36
		mfengAddBox(b.lightAmber, mx, yTop-0.06, z1-0.01, 0.08, 0.04, 0.04)
	}

	// Dual chrome air horns & classic chrome siren bell on cab roof.
	for _, sx := range []float64{-1, 1} {
		mfengAddCylinderAxis(b.chrome, [3]float64{sx * 0.72, yTop + 0.06, z1 - 0.78}, [3]float64{sx * 0.72, yTop + 0.06, z1 - 0.32}, 0.024, 0.068, 10, true, true)
	}
	mfengAddCylinderAxis(b.chrome, [3]float64{0, yTop + 0.02, z1 - 0.70}, [3]float64{0, yTop + 0.18, z1 - 0.70}, 0.095, 0.045, 14, true, true)

	// Full-width red/white emergency roof lightbar.
	mfengAddLightbar(b, z1-0.38, yTop+0.12, halfW*1.68)
}

func mfengAddLightbar(b *mfengBuckets, zCenter, yCenter, barWidth float64) {
	// Mounting feet & dark-steel base rail.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.darkSteel, sx*(barWidth*0.36), yCenter-0.09, zCenter, 0.10, 0.08, 0.18)
	}
	mfengAddBox(b.darkSteel, 0, yCenter-0.05, zCenter, barWidth*0.96, 0.05, 0.24)
	// Red outer pods, white center strobe pod, chrome dividers.
	segW := barWidth / 5.0
	mfengAddBox(b.lightRed, -segW*1.9, yCenter+0.03, zCenter, segW*1.1, 0.13, 0.24)
	mfengAddBox(b.lightRed, -segW*0.9, yCenter+0.03, zCenter, segW*0.82, 0.13, 0.24)
	mfengAddBox(b.lightWhite, 0, yCenter+0.03, zCenter, segW*0.92, 0.13, 0.24)
	mfengAddBox(b.lightRed, segW*0.9, yCenter+0.03, zCenter, segW*0.82, 0.13, 0.24)
	mfengAddBox(b.lightRed, segW*1.9, yCenter+0.03, zCenter, segW*1.1, 0.13, 0.24)
	for _, dx := range []float64{-segW * 1.35, -segW * 0.48, segW * 0.48, segW * 1.35} {
		mfengAddBox(b.chrome, dx, yCenter+0.03, zCenter, 0.04, 0.14, 0.25)
	}
}

func mfengAddRollupLocker(b *mfengBuckets, xFace, signX, y0, y1, z0, z1 float64, slats int) {
	h := y1 - y0
	l := z1 - z0
	midY := 0.5 * (y0 + y1)
	midZ := 0.5 * (z0 + z1)

	// Recessed brushed aluminum locker backing & dark border trim.
	mfengAddBox(b.darkSteel, xFace+signX*0.006, midY, midZ, 0.02, h+0.04, l+0.04)
	mfengAddBox(b.aluminum, xFace+signX*0.014, midY, midZ, 0.02, h-0.04, l-0.04)

	// Horizontal slatted ribs simulating interlocking roll-up shutter panels.
	if slats < 3 {
		slats = 3
	}
	for i := 0; i < slats; i++ {
		t := (float64(i) + 0.5) / float64(slats)
		sy := y0 + 0.04 + t*(h-0.08)
		mfengAddBox(b.aluminum, xFace+signX*0.026, sy, midZ, 0.016, (h-0.12)/float64(slats)*0.68, l-0.08)
	}
	// Lower chrome pull-bar handle.
	mfengAddBox(b.chrome, xFace+signX*0.036, y0+0.12, midZ, 0.025, 0.04, l*0.64)
}

func mfengAddRearDetails(b *mfengBuckets, zRear, halfW, yBot, yTop float64, withRearLadder bool) {
	// Reflective safety-yellow rear chevron bands.
	for i := 0; i < 4; i++ {
		cy := yBot + 0.28 + float64(i)*0.24
		if cy < yTop-0.25 {
			mfengAddBox(b.stripe, 0, cy, zRear-0.01, halfW*1.82, 0.10, 0.03)
		}
	}
	// Diamond-plate rear step tailboard bumper.
	mfengAddBox(b.aluminum, 0, yBot-0.06, zRear-0.16, halfW*2.02, 0.12, 0.34)
	mfengAddBox(b.chrome, 0, yBot-0.06, zRear-0.34, halfW*1.98, 0.10, 0.04)

	// Taillights, amber turn signals & upper rear red warning beacons.
	for _, sx := range []float64{-1, 1} {
		mfengAddBox(b.chrome, sx*(halfW-0.24), yBot+0.34, zRear-0.02, 0.22, 0.44, 0.04)
		mfengAddBox(b.lightRed, sx*(halfW-0.24), yBot+0.44, zRear-0.04, 0.16, 0.14, 0.03)
		mfengAddBox(b.lightAmber, sx*(halfW-0.24), yBot+0.26, zRear-0.04, 0.16, 0.12, 0.03)
		// Upper rear corner warning lights.
		mfengAddBox(b.lightRed, sx*(halfW-0.24), yTop-0.16, zRear-0.03, 0.26, 0.14, 0.04)
		// Vertical chrome rear grab rails.
		mfengAddCylinderAxis(b.chrome, [3]float64{sx * (halfW - 0.06), yBot + 0.18, zRear - 0.08}, [3]float64{sx * (halfW - 0.06), yTop - 0.12, zRear - 0.08}, 0.020, 0.020, 8, true, true)
	}
	// Rear amber directional traffic advisor bar.
	mfengAddBox(b.darkSteel, 0, yTop-0.16, zRear-0.03, halfW*1.12, 0.12, 0.05)
	for i := -2; i <= 2; i++ {
		mfengAddBox(b.lightAmber, float64(i)*0.22, yTop-0.16, zRear-0.055, 0.14, 0.08, 0.03)
	}

	// Optional rear diamond-plate access ladder on right side.
	if withRearLadder {
		lx0, lx1 := 0.22, 0.62
		mfengAddCylinderAxis(b.chrome, [3]float64{lx0, yBot + 0.02, zRear - 0.09}, [3]float64{lx0, yTop + 0.18, zRear - 0.09}, 0.018, 0.018, 8, true, true)
		mfengAddCylinderAxis(b.chrome, [3]float64{lx1, yBot + 0.02, zRear - 0.09}, [3]float64{lx1, yTop + 0.18, zRear - 0.09}, 0.018, 0.018, 8, true, true)
		steps := 5
		for i := 0; i < steps; i++ {
			ry := yBot + 0.20 + float64(i)*(yTop-yBot-0.26)/float64(steps-1)
			mfengAddCylinderAxis(b.aluminum, [3]float64{lx0, ry, zRear - 0.09}, [3]float64{lx1, ry, zRear - 0.09}, 0.016, 0.016, 8, true, true)
		}
	}
}

func mfengAddAxleWheels(b *mfengBuckets, zCenter, radius, tireW, trackX float64, dual, offroad bool) {
	// Heavy dark-steel axle shaft & differential pumpkin.
	mfengAddCylinderAxis(b.darkSteel, [3]float64{-trackX, radius, zCenter}, [3]float64{trackX, radius, zCenter}, 0.085, 0.085, 10, true, true)
	mfengAddBox(b.darkSteel, 0, radius, zCenter, 0.34, 0.30, 0.32)

	for _, sx := range []float64{-1, 1} {
		if dual {
			mfengAddSingleWheel(b, sx*(trackX+0.15), radius, zCenter, radius, tireW, sx, offroad, true)
			mfengAddSingleWheel(b, sx*(trackX-0.16), radius, zCenter, radius, tireW, sx, offroad, false)
		} else {
			mfengAddSingleWheel(b, sx*trackX, radius, zCenter, radius, tireW, sx, offroad, true)
		}
		// Rear rubber mud flap behind wheel.
		mfengAddBox(b.rubber, sx*trackX, radius*0.62, zCenter-radius-0.06, tireW*1.15, radius*0.84, 0.03)
	}
}

func mfengAddSingleWheel(b *mfengBuckets, cx, cy, cz, radius, width, sideSign float64, offroad, withHubcap bool) {
	hw := width * 0.5
	segs := 24
	if offroad {
		segs = 20
	}
	// Main rubber tire tread cylinder (bottom sits at cy - radius = 0).
	mfengAddCylinderAxis(b.rubber, [3]float64{cx - hw, cy, cz}, [3]float64{cx + hw, cy, cz}, radius, radius, segs, true, true)
	// Slightly beveled outer sidewalls.
	mfengAddCylinderAxis(b.rubber, [3]float64{cx - hw - 0.02, cy, cz}, [3]float64{cx - hw, cy, cz}, radius*0.92, radius, segs, true, false)
	mfengAddCylinderAxis(b.rubber, [3]float64{cx + hw, cy, cz}, [3]float64{cx + hw + 0.02, cy, cz}, radius, radius*0.92, segs, false, true)

	// Dark steel rim dish.
	rimR := radius * 0.58
	mfengAddCylinderAxis(b.darkSteel, [3]float64{cx - hw - 0.025, cy, cz}, [3]float64{cx + hw + 0.025, cy, cz}, rimR, rimR, 18, true, true)

	if withHubcap {
		outerX := cx + sideSign*(hw+0.026)
		// Chrome hubcap & center axle cap.
		mfengAddCylinderAxis(b.chrome, [3]float64{outerX, cy, cz}, [3]float64{outerX + sideSign*0.03, cy, cz}, rimR*0.86, rimR*0.78, 18, true, true)
		mfengAddCylinderAxis(b.chrome, [3]float64{outerX + sideSign*0.03, cy, cz}, [3]float64{outerX + sideSign*0.075, cy, cz}, rimR*0.34, rimR*0.26, 12, true, true)
		// 8 lug nuts arranged around the hub.
		lugRing := rimR * 0.56
		for i := 0; i < 8; i++ {
			a := float64(i) * math.Pi * 2.0 / 8.0
			ly := cy + math.Cos(a)*lugRing
			lz := cz + math.Sin(a)*lugRing
			mfengAddCylinderAxis(b.chrome, [3]float64{outerX + sideSign*0.02, ly, lz}, [3]float64{outerX + sideSign*0.055, ly, lz}, 0.022, 0.018, 6, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Low-level mesh builder & geometry primitives
// -----------------------------------------------------------------------------

type mfengSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfengSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mfengNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfengSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func mfengAppendTransformed(dst, src *mfengSubmesh, ox, oy, oz, pitchElev, yawY float64) {
	cp, sp := math.Cos(pitchElev), math.Sin(pitchElev)
	cy, sy := math.Cos(yawY), math.Sin(yawY)
	baseIdx := uint32(len(dst.positions))

	for i := range src.positions {
		p := src.positions[i]
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		// Pitch +Z upward toward +Y by pitchElev.
		py1 := py*cp + pz*sp
		pz1 := -py*sp + pz*cp
		// Yaw around +Y by yawY.
		px2 := px*cy + pz1*sy
		pz2 := -px*sy + pz1*cy

		n := src.normals[i]
		nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
		ny1 := ny*cp + nz*sp
		nz1 := -ny*sp + nz*cp
		nx2 := nx*cy + nz1*sy
		nz2 := -nx*sy + nz1*cy
		nx2, ny1, nz2 = mfengNormalize3(nx2, ny1, nz2)

		dst.positions = append(dst.positions, math3d.Vec3{
			X: float32(px2 + ox),
			Y: float32(py1 + oy),
			Z: float32(pz2 + oz),
		})
		dst.normals = append(dst.normals, math3d.Vec3{
			X: float32(nx2),
			Y: float32(ny1),
			Z: float32(nz2),
		})
		dst.uvs = append(dst.uvs, src.uvs[i])
	}
	for _, idx := range src.indices {
		dst.indices = append(dst.indices, baseIdx+idx)
	}
}

func mfengScaleAndGround(buckets []*mfengSubmesh, sx, sy, sz float64) {
	minY := math.Inf(1)
	for _, m := range buckets {
		for i := range m.positions {
			p := m.positions[i]
			p.X = float32(float64(p.X) * sx)
			p.Y = float32(float64(p.Y) * sy)
			p.Z = float32(float64(p.Z) * sz)
			m.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
			n := m.normals[i]
			nx, ny, nz := mfengNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	for _, m := range buckets {
		for i := range m.positions {
			m.positions[i].Y = float32(float64(m.positions[i].Y) - minY)
		}
	}
}

func mfengAddBox(m *mfengSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		{ // +Z
			n: [3]float64{0, 0, 1},
			v: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}},
		},
		{ // -Z
			n: [3]float64{0, 0, -1},
			v: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}},
		},
		{ // +X
			n: [3]float64{1, 0, 0},
			v: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}},
		},
		{ // -X
			n: [3]float64{-1, 0, 0},
			v: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}},
		},
		{ // +Y
			n: [3]float64{0, 1, 0},
			v: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}},
		},
		{ // -Y
			n: [3]float64{0, -1, 0},
			v: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}},
		},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = m.addVertex(cx+f.v[i][0], cy+f.v[i][1], cz+f.v[i][2], f.n[0], f.n[1], f.n[2], uvs[i][0], uvs[i][1])
		}
		m.addTri(idx[0], idx[1], idx[2])
		m.addTri(idx[0], idx[2], idx[3])
	}
}

func mfengAddRotatedBox(m *mfengSubmesh, cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64) {
	tmp := &mfengSubmesh{}
	mfengAddBox(tmp, 0, 0, 0, sx, sy, sz)

	cxr, sxr := math.Cos(rotX), math.Sin(rotX)
	cyr, syr := math.Cos(rotY), math.Sin(rotY)
	czr, szr := math.Cos(rotZ), math.Sin(rotZ)

	rotVec := func(x, y, z float64) (float64, float64, float64) {
		// X rotation
		y1 := y*cxr - z*sxr
		z1 := y*sxr + z*cxr
		// Y rotation
		x2 := x*cyr + z1*syr
		z2 := -x*syr + z1*cyr
		// Z rotation
		x3 := x2*czr - y1*szr
		y3 := x2*szr + y1*czr
		return x3, y3, z2
	}

	baseIdx := uint32(len(m.positions))
	for i := range tmp.positions {
		p := tmp.positions[i]
		px, py, pz := rotVec(float64(p.X), float64(p.Y), float64(p.Z))
		n := tmp.normals[i]
		nx, ny, nz := rotVec(float64(n.X), float64(n.Y), float64(n.Z))
		nx, ny, nz = mfengNormalize3(nx, ny, nz)

		m.positions = append(m.positions, math3d.Vec3{X: float32(px + cx), Y: float32(py + cy), Z: float32(pz + cz)})
		m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
		m.uvs = append(m.uvs, tmp.uvs[i])
	}
	for _, idx := range tmp.indices {
		m.indices = append(m.indices, baseIdx+idx)
	}
}

func mfengAddCylinderAxis(m *mfengSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	axisLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if axisLen <= 1e-9 {
		return
	}
	ax, ay, az := dx/axisLen, dy/axisLen, dz/axisLen
	u, v := mfengOrthoBasis([3]float64{ax, ay, az})

	// Side surface rings.
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	slope := (r0 - r1) / axisLen
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := uf * math.Pi * 2.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := u[0]*ca + v[0]*sa
		ry := u[1]*ca + v[1]*sa
		rz := u[2]*ca + v[2]*sa
		nx, ny, nz := mfengNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		ring0[i] = m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, nx, ny, nz, uf, 0)
		ring1[i] = m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, nx, ny, nz, uf, 1)
	}
	for i := 0; i < segs; i++ {
		a, b := ring0[i], ring0[i+1]
		c, d := ring1[i+1], ring1[i]
		m.addTri(a, b, c)
		m.addTri(a, c, d)
	}

	// Bottom cap at p0 (normal -axis).
	if cap0 && r0 > 1e-6 {
		cIdx := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * math.Pi * 2.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa
			capRing[i] = m.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}

	// Top cap at p1 (normal +axis).
	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * math.Pi * 2.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa
			capRing[i] = m.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

func mfengCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mfengNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mfengOrthoBasis(dir [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mfengCross3(ref[0], ref[1], ref[2], dir[0], dir[1], dir[2])
	ux, uy, uz = mfengNormalize3(ux, uy, uz)
	vx, vy, vz := mfengCross3(dir[0], dir[1], dir[2], ux, uy, uz)
	vx, vy, vz = mfengNormalize3(vx, vy, vz)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

type mfengRNG struct {
	state uint64
}

func mfengNewRNG(seed int64) *mfengRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfengRNG{state: s}
}

func (r *mfengRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfengRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mfengSRGBHex(r, g, b uint8) [3]float64 {
	return [3]float64{
		mfengSRGBToLinear(float64(r) / 255.0),
		mfengSRGBToLinear(float64(g) / 255.0),
		mfengSRGBToLinear(float64(b) / 255.0),
	}
}

func mfengSRGBToLinear(c float64) float64 {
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

func mfengCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfengCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfengCleanZero(v[0]), mfengCleanZero(v[1]), mfengCleanZero(v[2])}
}

func mfengWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshfireengine-*.tmp")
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
