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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtrcfDefaultStyle  = "modern"
	mtrcfDefaultWidth  = 2.55
	mtrcfDefaultDepth  = 4.60
	mtrcfDefaultHeight = 3.10
	mtrcfDefaultSteer  = 0.0
	mtrcfDefaultLit    = false
	mtrcfDefaultSeed   = int64(1)
	mtrcfMinSteer      = -30.0
	mtrcfMaxSteer      = 30.0
)

type mtrcfOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Steer  float64
	Lit    bool
	Seed   int64
}

type mtrcfReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Steer     float64    `json:"steer"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtrcfResult struct {
	clikit.Result
	mtrcfReport
}

// mtrcfStyles maps the -style values of gen mesh tractor that build the modern glazed-cab row-crop tractor, 1950s open-station tractor and articulated dual-wheel prairie tractor kiln gen mesh tractorfarm made, before it was merged into tractor, to that builder's own style names.
var mtrcfStyles = map[string]string{"modern": "modern", "open-station": "vintage", "prairie": "articulated"}

// mtrcfOnly are the flags that only those presets read.
var mtrcfOnly = []string{"steer", "lit"}

// mtrcfFlags are those styles' own flags.
type mtrcfFlags struct {
	steer float64
	lit   bool
}

func (f *mtrcfFlags) define(fs *flag.FlagSet) {
	fs.Float64Var(&f.steer, "steer", mtrcfDefaultSteer, "with -style modern, open-station or prairie, front wheel or articulated pivot steering `angle` in degrees (-30 to 30)")
	fs.BoolVar(&f.lit, "lit", mtrcfDefaultLit, "with -style modern, open-station or prairie, light the headlights, cab roof floodlights and amber warning beacon")
}

// mtrcfArgs are the tractor flags those presets read besides their own.
type mtrcfArgs struct {
	preset                string
	width, length, height float64
	seed                  int64
	out                   string
	asJSON                bool
	flags                 mtrcfFlags
}

func mtrcfPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mtrcfRun builds -style modern, open-station or prairie with those builds' own defaults for every flag left unset: 2.55 m wide, 4.60 m long, 3.10 m high and seed 1.
func mtrcfRun(a *clikit.IO, set map[string]bool, v mtrcfArgs) error {
	for _, name := range []string{"rear-wheel-radius", "front-wheel-radius", "cab", "loader-lift", "segments", "paint-color", "rim-color", "tire-color", "glass-color", "light-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.preset)
		}
	}
	width := mtrcfPick(set, "width", v.width, mtrcfDefaultWidth)
	depth := mtrcfPick(set, "length", v.length, mtrcfDefaultDepth)
	height := mtrcfPick(set, "height", v.height, mtrcfDefaultHeight)
	steer := v.flags.steer
	seed := mtrcfPick(set, "seed", v.seed, mtrcfDefaultSeed)

	if !mtrcfIsFinite(width) || width <= 0 {
		return clikit.Usagef("-width must be finite and > 0 with -style %s, got %v", v.preset, width)
	}
	if !mtrcfIsFinite(depth) || depth <= 0 {
		return clikit.Usagef("-length must be finite and > 0 with -style %s, got %v", v.preset, depth)
	}
	if !mtrcfIsFinite(height) || height <= 0 {
		return clikit.Usagef("-height must be finite and > 0 with -style %s, got %v", v.preset, height)
	}
	if !mtrcfIsFinite(steer) || steer < mtrcfMinSteer || steer > mtrcfMaxSteer {
		return clikit.Usagef("-steer must be finite and in [%v, %v], got %v", mtrcfMinSteer, mtrcfMaxSteer, steer)
	}

	opts := mtrcfOptions{
		Style:  mtrcfStyles[v.preset],
		Width:  width,
		Depth:  depth,
		Height: height,
		Steer:  steer,
		Lit:    v.flags.lit,
		Seed:   seed,
	}

	rep, err := mtrcfWriteGLB(v.out, opts)
	if err != nil {
		return err
	}
	rep.Style = v.preset

	doc := mtrcfResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshtractor"},
		mtrcfReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2fm, steer=%.1fdeg, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Steer, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mtrcfNormalizeOptions(opts mtrcfOptions) (mtrcfOptions, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = mtrcfDefaultStyle
	}
	switch opts.Style {
	case "modern", "vintage", "articulated":
	default:
		return mtrcfOptions{}, fmt.Errorf("gen mesh tractor: unsupported style %q", opts.Style)
	}
	if opts.Width == 0 {
		opts.Width = mtrcfDefaultWidth
	}
	if opts.Depth == 0 {
		opts.Depth = mtrcfDefaultDepth
	}
	if opts.Height == 0 {
		opts.Height = mtrcfDefaultHeight
	}
	if !mtrcfIsFinite(opts.Width) || opts.Width <= 0 {
		return mtrcfOptions{}, fmt.Errorf("gen mesh tractor: width must be finite and > 0, got %v", opts.Width)
	}
	if !mtrcfIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mtrcfOptions{}, fmt.Errorf("gen mesh tractor: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mtrcfIsFinite(opts.Height) || opts.Height <= 0 {
		return mtrcfOptions{}, fmt.Errorf("gen mesh tractor: height must be finite and > 0, got %v", opts.Height)
	}
	if !mtrcfIsFinite(opts.Steer) || opts.Steer < mtrcfMinSteer || opts.Steer > mtrcfMaxSteer {
		return mtrcfOptions{}, fmt.Errorf("gen mesh tractor: steer must be finite and in [%v, %v], got %v", mtrcfMinSteer, mtrcfMaxSteer, opts.Steer)
	}
	return opts, nil
}

type mtrcfVec3 struct {
	x, y, z float64
}

type mtrcfSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mtrcfNewSubmesh(mat scenemodel.Material) *mtrcfSubmesh {
	return &mtrcfSubmesh{material: mat}
}

type mtrcfMaterials struct {
	paint     *mtrcfSubmesh
	iron      *mtrcfSubmesh
	rim       *mtrcfSubmesh
	tire      *mtrcfSubmesh
	glass     *mtrcfSubmesh
	headlight *mtrcfSubmesh
	beacon    *mtrcfSubmesh
}

func (m mtrcfMaterials) list() []*mtrcfSubmesh {
	return []*mtrcfSubmesh{m.paint, m.iron, m.rim, m.tire, m.glass, m.headlight, m.beacon}
}

func mtrcfNewMaterials(style string, lit bool, rng *mtrcfRNG) mtrcfMaterials {
	// Subtle deterministic paint shade variation per seed.
	shade := 0.94 + rng.Float64()*0.12

	ironRGB := mtrcfHexLinear(0x2B, 0x2F, 0x35)
	tireRGB := mtrcfHexLinear(0x18, 0x1A, 0x1D)

	headRGB := mtrcfHexLinear(0xD8, 0xE2, 0xEA)
	var headEmissive math3d.Vec3
	if lit {
		headRGB = mtrcfHexLinear(0xFF, 0xF5, 0xD2)
		headEmissive = math3d.Vec3{
			X: float32(headRGB[0]) * 3.2,
			Y: float32(headRGB[1]) * 3.2,
			Z: float32(headRGB[2]) * 3.2,
		}
	}

	beaconRGB := mtrcfHexLinear(0xD8, 0x76, 0x12)
	var beaconEmissive math3d.Vec3
	if lit {
		beaconRGB = mtrcfHexLinear(0xFF, 0x9A, 0x18)
		beaconEmissive = math3d.Vec3{
			X: float32(beaconRGB[0]) * 3.0,
			Y: float32(beaconRGB[1]) * 3.0,
			Z: float32(beaconRGB[2]) * 3.0,
		}
	}

	switch style {
	case "vintage":
		paintRGB := mtrcfTintRGB(mtrcfHexLinear(0xB8, 0x24, 0x1C), shade)
		rimRGB := mtrcfHexLinear(0xD6, 0xD2, 0xC4)
		chromeRGB := mtrcfHexLinear(0xD4, 0xDA, 0xE2)
		return mtrcfMaterials{
			paint: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_vintage_red_paint",
				BaseColor: mtrcfVec4Color(paintRGB),
				Roughness: 0.30,
				Metallic:  0.16,
			}),
			iron: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_cast_iron",
				BaseColor: mtrcfVec4Color(ironRGB),
				Roughness: 0.50,
				Metallic:  0.76,
			}),
			rim: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_silver_rim",
				BaseColor: mtrcfVec4Color(rimRGB),
				Roughness: 0.36,
				Metallic:  0.54,
			}),
			tire: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_lug_rubber",
				BaseColor: mtrcfVec4Color(tireRGB),
				Roughness: 0.88,
				Metallic:  0.02,
			}),
			glass: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_chrome_trim",
				BaseColor: mtrcfVec4Color(chromeRGB),
				Roughness: 0.16,
				Metallic:  0.92,
			}),
			headlight: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_headlight_lamp",
				BaseColor: mtrcfVec4Color(headRGB),
				Roughness: 0.14,
				Metallic:  0.08,
				Emissive:  headEmissive,
			}),
			beacon: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_warning_lamp",
				BaseColor: mtrcfVec4Color(beaconRGB),
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  beaconEmissive,
			}),
		}

	case "articulated":
		paintRGB := mtrcfTintRGB(mtrcfHexLinear(0x1E, 0x56, 0x98), shade)
		rimRGB := mtrcfHexLinear(0xE4, 0xB4, 0x16)
		glassRGB := mtrcfHexLinear(0x19, 0x2C, 0x3A)
		return mtrcfMaterials{
			paint: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_prairie_blue_paint",
				BaseColor: mtrcfVec4Color(paintRGB),
				Roughness: 0.28,
				Metallic:  0.20,
			}),
			iron: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_cast_iron",
				BaseColor: mtrcfVec4Color(ironRGB),
				Roughness: 0.48,
				Metallic:  0.78,
			}),
			rim: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_yellow_rim",
				BaseColor: mtrcfVec4Color(rimRGB),
				Roughness: 0.34,
				Metallic:  0.28,
			}),
			tire: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_lug_rubber",
				BaseColor: mtrcfVec4Color(tireRGB),
				Roughness: 0.88,
				Metallic:  0.02,
			}),
			glass: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_cab_glass",
				BaseColor: mtrcfVec4Color(glassRGB),
				Roughness: 0.08,
				Metallic:  0.22,
			}),
			headlight: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_work_floodlight",
				BaseColor: mtrcfVec4Color(headRGB),
				Roughness: 0.14,
				Metallic:  0.08,
				Emissive:  headEmissive,
			}),
			beacon: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_amber_beacon",
				BaseColor: mtrcfVec4Color(beaconRGB),
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  beaconEmissive,
			}),
		}

	default: // modern
		paintRGB := mtrcfTintRGB(mtrcfHexLinear(0x2A, 0x6E, 0x2E), shade)
		rimRGB := mtrcfHexLinear(0xEA, 0xBC, 0x18)
		glassRGB := mtrcfHexLinear(0x1B, 0x30, 0x3E)
		return mtrcfMaterials{
			paint: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_agri_green_paint",
				BaseColor: mtrcfVec4Color(paintRGB),
				Roughness: 0.26,
				Metallic:  0.18,
			}),
			iron: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_cast_iron",
				BaseColor: mtrcfVec4Color(ironRGB),
				Roughness: 0.48,
				Metallic:  0.78,
			}),
			rim: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_yellow_rim",
				BaseColor: mtrcfVec4Color(rimRGB),
				Roughness: 0.34,
				Metallic:  0.26,
			}),
			tire: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_lug_rubber",
				BaseColor: mtrcfVec4Color(tireRGB),
				Roughness: 0.88,
				Metallic:  0.02,
			}),
			glass: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_cab_glass",
				BaseColor: mtrcfVec4Color(glassRGB),
				Roughness: 0.08,
				Metallic:  0.22,
			}),
			headlight: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_work_floodlight",
				BaseColor: mtrcfVec4Color(headRGB),
				Roughness: 0.14,
				Metallic:  0.08,
				Emissive:  headEmissive,
			}),
			beacon: mtrcfNewSubmesh(scenemodel.Material{
				Name:      "tractor_amber_beacon",
				BaseColor: mtrcfVec4Color(beaconRGB),
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  beaconEmissive,
			}),
		}
	}
}

func mtrcfBuild(opts mtrcfOptions) (*scenemodel.Built, mtrcfReport, error) {
	cfg, err := mtrcfNormalizeOptions(opts)
	if err != nil {
		return nil, mtrcfReport{}, err
	}

	rng := mtrcfNewRNG(cfg.Seed)
	mats := mtrcfNewMaterials(cfg.Style, cfg.Lit, rng)

	switch cfg.Style {
	case "modern":
		mtrcfBuildModern(cfg, rng, mats)
	case "vintage":
		mtrcfBuildVintage(cfg, rng, mats)
	case "articulated":
		mtrcfBuildArticulated(cfg, rng, mats)
	}

	submeshes := mats.list()

	// Ground cleanly onto Y=0.
	minY := math.Inf(1)
	for _, sm := range submeshes {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sm := range submeshes {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, v := range sm.positions {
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

		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   sm.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sm.indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, mtrcfReport{}, fmt.Errorf("gen mesh tractor: style %q produced no geometry", cfg.Style)
	}

	nodeName := "tractorfarm_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mtrcfReport{}, fmt.Errorf("gen mesh tractor: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mtrcfReport{
		Style:     cfg.Style,
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Steer:     cfg.Steer,
		Lit:       cfg.Lit,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtrcfCleanVec3(bMin),
		BoundsMax: mtrcfCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtrcfWriteGLB(outPath string, opts mtrcfOptions) (mtrcfReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrcfReport{}, errors.New("gen mesh tractor: output path is required")
	}

	built, rep, err := mtrcfBuild(opts)
	if err != nil {
		return mtrcfReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrcfReport{}, fmt.Errorf("gen mesh tractor: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrcfReport{}, fmt.Errorf("gen mesh tractor: create output directory: %w", err)
	}
	if err := mtrcfWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrcfReport{}, fmt.Errorf("gen mesh tractor: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Modern Glazed-Cab Row-Crop Farm Tractor
// ---------------------------------------------------------------------------

func mtrcfBuildModern(cfg mtrcfOptions, rng *mtrcfRNG, m mtrcfMaterials) {
	W, D, H := cfg.Width, cfg.Depth, cfg.Height
	steerRad := cfg.Steer * math.Pi / 180.0

	// Wheel sizing: oversized rear drive tires and smaller front steering tires.
	rearR := math.Min(H*0.31, D*0.21)
	rearW := math.Min(W*0.25, rearR*0.72)
	frontR := rearR * 0.68
	frontW := rearW * 0.72

	rearZ := -D * 0.25
	frontZ := D * 0.28
	rearTrackHalf := W*0.5 - rearW*0.5
	frontTrackHalf := W*0.46 - frontW*0.5

	// Rear oversized chevron-lugged tires (fixed straight).
	for _, side := range []float64{-1, 1} {
		mtrcfAddTractorWheel(m, mtrcfVec3{side * rearTrackHalf, rearR, rearZ}, side, 0, rearR, rearW, 18, 0.56)
	}
	// Front steering chevron-lugged tires (pivoted by steerRad).
	for _, side := range []float64{-1, 1} {
		mtrcfAddTractorWheel(m, mtrcfVec3{side * frontTrackHalf, frontR, frontZ}, side, steerRad, frontR, frontW, 14, 0.56)
	}

	// Rear & front cast-iron axles + central chassis spine.
	mtrcfAddCylinder(m.iron,
		mtrcfVec3{-rearTrackHalf, rearR, rearZ},
		mtrcfVec3{rearTrackHalf, rearR, rearZ},
		rearR*0.18, rearR*0.18, 12, true, true,
	)
	mtrcfAddBox(m.iron, mtrcfVec3{0, rearR, rearZ}, mtrcfVec3{W * 0.28, rearR * 0.42, rearR * 0.46})

	// Front steered axle beam + tie rod + steering hubs.
	mtrcfAddBox(m.iron, mtrcfVec3{0, frontR, frontZ}, mtrcfVec3{frontTrackHalf * 1.84, frontR * 0.20, frontR * 0.22})
	mtrcfAddCylinder(m.iron,
		mtrcfVec3{-frontTrackHalf * 0.88, frontR * 0.84, frontZ - frontR*0.18},
		mtrcfVec3{frontTrackHalf * 0.88, frontR * 0.84, frontZ - frontR*0.18},
		frontR*0.045, frontR*0.045, 8, true, true,
	)
	for _, side := range []float64{-1, 1} {
		mtrcfAddCylinder(m.iron,
			mtrcfVec3{side * frontTrackHalf * 0.86, frontR * 0.72, frontZ},
			mtrcfVec3{side * frontTrackHalf * 0.86, frontR * 1.24, frontZ},
			frontR*0.11, frontR*0.11, 10, true, true,
		)
	}

	// Lower cast-iron engine block, oil pan, and transmission housing.
	chassisY := frontR * 1.05
	chassisH := H * 0.16
	chassisW := W * 0.30
	mtrcfAddBox(m.iron, mtrcfVec3{0, chassisY + chassisH*0.5, D * 0.04}, mtrcfVec3{chassisW, chassisH, D * 0.62})

	// Side saddle fuel tank & hydraulic reservoir on left and right.
	mtrcfAddBox(m.iron, mtrcfVec3{-W * 0.24, chassisY + chassisH*0.35, -D * 0.01}, mtrcfVec3{W * 0.14, chassisH * 0.85, D * 0.20})
	mtrcfAddBox(m.iron, mtrcfVec3{W * 0.24, chassisY + chassisH*0.35, -D * 0.01}, mtrcfVec3{W * 0.14, chassisH * 0.85, D * 0.20})

	// Sloped modern agricultural hood.
	hoodRearZ := D * 0.04
	hoodFrontZ := D * 0.42
	hoodBaseY := chassisY + chassisH
	hoodRearTopY := H * 0.64
	hoodFrontTopY := H * 0.54
	hoodRearW := W * 0.36
	hoodFrontW := W * 0.28
	mtrcfAddSlopedHood(m.paint, hoodRearZ, hoodFrontZ, hoodBaseY, hoodRearTopY, hoodFrontTopY, hoodRearW, hoodFrontW)

	// Dark radiator grille inset and horizontal intake louvers on front nose.
	grilleH := (hoodFrontTopY - hoodBaseY) * 0.76
	grilleY := hoodBaseY + grilleH*0.5 + (hoodFrontTopY-hoodBaseY)*0.10
	mtrcfAddBox(m.iron, mtrcfVec3{0, grilleY, hoodFrontZ + 0.01}, mtrcfVec3{hoodFrontW * 0.78, grilleH, 0.04})
	for i := 0; i < 5; i++ {
		ly := grilleY - grilleH*0.38 + float64(i)*grilleH*0.19
		mtrcfAddBox(m.paint, mtrcfVec3{0, ly, hoodFrontZ + 0.032}, mtrcfVec3{hoodFrontW * 0.74, grilleH * 0.055, 0.02})
	}
	// Side engine cooling vent panels.
	for _, side := range []float64{-1, 1} {
		vx := side * (hoodRearW*0.46 + 0.01)
		mtrcfAddBox(m.iron, mtrcfVec3{vx, (hoodBaseY + hoodRearTopY) * 0.5, D * 0.24}, mtrcfVec3{0.03, (hoodFrontTopY - hoodBaseY) * 0.55, D * 0.22})
	}

	// Twin front nose headlights.
	hlY := hoodFrontTopY - (hoodFrontTopY-hoodBaseY)*0.20
	for _, side := range []float64{-1, 1} {
		mtrcfAddBox(m.iron, mtrcfVec3{side * hoodFrontW * 0.36, hlY, hoodFrontZ + 0.015}, mtrcfVec3{hoodFrontW * 0.24, 0.11, 0.04})
		mtrcfAddBox(m.headlight, mtrcfVec3{side * hoodFrontW * 0.36, hlY, hoodFrontZ + 0.038}, mtrcfVec3{hoodFrontW * 0.20, 0.085, 0.025})
	}

	// Front suitcase counterweights rack.
	numWeights := 6 + int(rng.Uint64()%3)*2 // 6, 8, or 10 weights
	mtrcfAddFrontWeights(m.iron, mtrcfVec3{0, frontR * 1.15, hoodFrontZ + D*0.045}, mtrcfVec3{1, 0, 0}, mtrcfVec3{0, 1, 0}, mtrcfVec3{0, 0, 1}, W*0.34, H*0.16, D*0.09, numWeights)

	// Tall panoramic glazed cab.
	cabFloorY := rearR*1.12 + H*0.04
	cabTopY := H * 0.94
	cabW := W * 0.48
	cabRearZ := rearZ - rearR*0.32
	cabFrontZ := hoodRearZ + D*0.02
	mtrcfAddPanoramicCab(m, cabFloorY, cabTopY, cabW, cabRearZ, cabFrontZ, W, H, true)

	// Cab roof amber rotating warning beacon.
	beaconX := -cabW * 0.34
	beaconZ := (cabRearZ + cabFrontZ) * 0.5
	mtrcfAddWarningBeacon(m, mtrcfVec3{beaconX, cabTopY + H*0.045, beaconZ}, H*0.055)

	// Wide curved rear mudguard fenders hugging rear tires.
	for _, side := range []float64{-1, 1} {
		mtrcfAddCurvedFender(m.paint, side*rearTrackHalf, rearR, rearZ, rearR*1.09, rearW*1.06, -0.35, 1.30, 10)
		// Rear amber/red warning light pods mounted on fender backs.
		mtrcfAddBox(m.iron, mtrcfVec3{side * rearTrackHalf, rearR * 1.68, rearZ - rearR*0.86}, mtrcfVec3{rearW * 0.36, 0.11, 0.08})
		mtrcfAddBox(m.beacon, mtrcfVec3{side * rearTrackHalf, rearR * 1.68, rearZ - rearR*0.91}, mtrcfVec3{rearW * 0.30, 0.075, 0.03})
	}

	// Cab entry ladder steps and grab handrails on left side (-X).
	stepX := -cabW*0.5 - W*0.055
	stepZ := (cabFrontZ + rearZ) * 0.45
	mtrcfAddCabLadder(m.iron, stepX, frontR*0.48, cabFloorY, stepZ, W*0.11, D*0.12, 3)

	// Vertical exhaust stack with perforated heat shield on right A-pillar side (+X).
	exX := cabW*0.5 + W*0.05
	exZ := cabFrontZ + D*0.04
	mtrcfAddExhaustStack(m.iron, mtrcfVec3{exX, hoodBaseY + 0.08, exZ}, H*0.97-hoodBaseY-0.08, W*0.036)

	// 3-point rear hitch and PTO.
	mtrcfAddRearHitch(m.iron, rearR, rearZ-rearR*0.30, W*0.34, D*0.18, H*0.24)
}

// ---------------------------------------------------------------------------
// Style 2: Vintage 1950s Open-Station Red Farm Tractor
// ---------------------------------------------------------------------------

func mtrcfBuildVintage(cfg mtrcfOptions, rng *mtrcfRNG, m mtrcfMaterials) {
	W, D, H := cfg.Width, cfg.Depth, cfg.Height
	steerRad := cfg.Steer * math.Pi / 180.0

	// Classic 1950s narrow row-crop proportions: tall narrow rear tires, small front tires.
	rearR := math.Min(H*0.35, D*0.22)
	rearW := math.Min(W*0.20, rearR*0.46)
	frontR := rearR * 0.54
	frontW := rearW * 0.58

	rearZ := -D * 0.24
	frontZ := D * 0.31
	rearTrackHalf := W*0.46 - rearW*0.5
	frontTrackHalf := W*0.38 - frontW*0.5

	// Oversized rear chevron-lugged tires.
	for _, side := range []float64{-1, 1} {
		mtrcfAddTractorWheel(m, mtrcfVec3{side * rearTrackHalf, rearR, rearZ}, side, 0, rearR, rearW, 18, 0.58)
	}
	// Front narrow steered tires.
	for _, side := range []float64{-1, 1} {
		mtrcfAddTractorWheel(m, mtrcfVec3{side * frontTrackHalf, frontR, frontZ}, side, steerRad, frontR, frontW, 12, 0.54)
	}

	// Exposed cast-iron rear axle trumpets & differential housing.
	mtrcfAddCylinder(m.iron,
		mtrcfVec3{-rearTrackHalf, rearR, rearZ},
		mtrcfVec3{rearTrackHalf, rearR, rearZ},
		rearR*0.14, rearR*0.14, 12, true, true,
	)
	mtrcfAddBox(m.iron, mtrcfVec3{0, rearR, rearZ}, mtrcfVec3{W * 0.22, rearR * 0.38, rearR * 0.42})

	// Tubular front axle beam & wishbone radius rods.
	mtrcfAddCylinder(m.iron,
		mtrcfVec3{-frontTrackHalf * 0.90, frontR, frontZ},
		mtrcfVec3{frontTrackHalf * 0.90, frontR, frontZ},
		frontR*0.12, frontR*0.12, 10, true, true,
	)
	for _, side := range []float64{-1, 1} {
		mtrcfAddCylinder(m.iron,
			mtrcfVec3{side * frontTrackHalf * 0.85, frontR * 0.72, frontZ},
			mtrcfVec3{side * frontTrackHalf * 0.85, frontR * 1.26, frontZ},
			frontR*0.11, frontR*0.11, 10, true, true,
		)
		// Radius rod back to bellhousing.
		mtrcfAddCylinder(m.iron,
			mtrcfVec3{side * frontTrackHalf * 0.52, frontR * 1.02, frontZ},
			mtrcfVec3{side * W * 0.08, rearR * 0.96, D * 0.02},
			frontR*0.055, frontR*0.055, 8, true, true,
		)
	}

	// Exposed narrow cast-iron engine block & clutch bellhousing.
	engY := frontR * 1.25
	engH := H * 0.20
	engW := W * 0.20
	mtrcfAddBox(m.iron, mtrcfVec3{0, engY + engH*0.5, D * 0.08}, mtrcfVec3{engW, engH, D * 0.54})
	// Side valve cover & air cleaner canister.
	mtrcfAddCylinder(m.iron,
		mtrcfVec3{engW * 0.62, engY + engH*0.35, D * 0.14},
		mtrcfVec3{engW * 0.62, engY + engH*0.95, D * 0.14},
		engW*0.18, engW*0.18, 10, true, true,
	)

	// Rounded narrow crimson-red 1950s hood with arched top crown.
	hoodRearZ := -D * 0.02
	hoodFrontZ := D * 0.39
	hoodBaseY := engY + engH*0.72
	hoodTopY := H * 0.70
	hoodW := W * 0.25
	mtrcfAddRoundedVintageHood(m.paint, hoodRearZ, hoodFrontZ, hoodBaseY, hoodTopY, hoodW)

	// Classic vertical chrome radiator grille shell & bars (`m.glass` is chrome trim in vintage style).
	grilleH := (hoodTopY - hoodBaseY) * 0.84
	grilleY := hoodBaseY + grilleH*0.48
	mtrcfAddBox(m.glass, mtrcfVec3{0, grilleY, hoodFrontZ + 0.015}, mtrcfVec3{hoodW * 0.82, grilleH, 0.035})
	mtrcfAddBox(m.iron, mtrcfVec3{0, grilleY, hoodFrontZ + 0.028}, mtrcfVec3{hoodW * 0.70, grilleH * 0.86, 0.025})
	numBars := 5 + int(rng.Uint64()%2)*2 // 5 or 7 chrome bars
	for i := 0; i < numBars; i++ {
		t := float64(i)/float64(numBars-1) - 0.5
		bx := t * hoodW * 0.60
		mtrcfAddBox(m.glass, mtrcfVec3{bx, grilleY, hoodFrontZ + 0.045}, mtrcfVec3{hoodW * 0.045, grilleH * 0.84, 0.022})
	}
	// Chrome radiator cap & nose ornament.
	mtrcfAddCylinder(m.glass,
		mtrcfVec3{0, hoodTopY, hoodFrontZ - D*0.03},
		mtrcfVec3{0, hoodTopY + H*0.03, hoodFrontZ - D*0.03},
		hoodW*0.11, hoodW*0.11, 10, true, true,
	)

	// Twin pedestal-mounted round vintage headlights on side stalks.
	hlY := hoodBaseY + grilleH*0.45
	hlZ := hoodFrontZ - D*0.03
	for _, side := range []float64{-1, 1} {
		stalkX := side * (hoodW*0.5 + W*0.07)
		mtrcfAddCylinder(m.iron,
			mtrcfVec3{side * hoodW * 0.45, hlY, hlZ},
			mtrcfVec3{stalkX, hlY, hlZ},
			0.022, 0.022, 8, true, true,
		)
		// Bullet housing + chrome bezel + glowing lens.
		mtrcfAddCylinder(m.paint,
			mtrcfVec3{stalkX, hlY, hlZ - 0.08},
			mtrcfVec3{stalkX, hlY, hlZ + 0.04},
			0.075, 0.095, 12, true, true,
		)
		mtrcfAddCylinder(m.glass,
			mtrcfVec3{stalkX, hlY, hlZ + 0.035},
			mtrcfVec3{stalkX, hlY, hlZ + 0.055},
			0.098, 0.098, 12, false, false,
		)
		mtrcfAddCylinder(m.headlight,
			mtrcfVec3{stalkX, hlY, hlZ + 0.045},
			mtrcfVec3{stalkX, hlY, hlZ + 0.062},
			0.084, 0.080, 12, true, true,
		)
	}

	// Front cast-iron bumper bar and compact weight block.
	mtrcfAddFrontWeights(m.iron, mtrcfVec3{0, frontR * 1.05, hoodFrontZ + D*0.04}, mtrcfVec3{1, 0, 0}, mtrcfVec3{0, 1, 0}, mtrcfVec3{0, 0, 1}, W*0.26, H*0.11, D*0.07, 4)

	// Tall slender vertical muffler & exhaust pipe rising straight from the hood.
	mtrcfAddExhaustStack(m.iron, mtrcfVec3{hoodW * 0.28, hoodTopY - 0.04, D * 0.22}, H*0.99-(hoodTopY-0.04), W*0.028)

	// Open-station operator platform: footboards, dash console, angled steering column & spoked wheel.
	platY := rearR * 0.96
	for _, side := range []float64{-1, 1} {
		mtrcfAddBox(m.iron, mtrcfVec3{side * W * 0.20, platY, rearZ + D*0.12}, mtrcfVec3{W * 0.16, 0.035, D * 0.22})
	}
	// Instrument dash housing & chrome gauge rings.
	dashZ := hoodRearZ - D*0.03
	mtrcfAddBox(m.paint, mtrcfVec3{0, hoodBaseY + (hoodTopY-hoodBaseY)*0.55, dashZ}, mtrcfVec3{hoodW * 0.88, (hoodTopY - hoodBaseY) * 0.65, D * 0.06})
	for _, gx := range []float64{-hoodW * 0.22, 0, hoodW * 0.22} {
		mtrcfAddCylinder(m.glass,
			mtrcfVec3{gx, hoodBaseY + (hoodTopY-hoodBaseY)*0.68, dashZ - D*0.035},
			mtrcfVec3{gx, hoodBaseY + (hoodTopY-hoodBaseY)*0.68, dashZ - D*0.025},
			hoodW*0.09, hoodW*0.09, 10, true, true,
		)
	}

	// Exposed steering column and spoked steering wheel.
	colStart := mtrcfVec3{0, hoodBaseY + (hoodTopY-hoodBaseY)*0.60, dashZ - D*0.02}
	colEnd := mtrcfVec3{0, H * 0.77, rearZ + D*0.09}
	mtrcfAddCylinder(m.iron, colStart, colEnd, 0.024, 0.024, 10, true, true)
	wheelAxis := mtrcfNormalizeVec(mtrcfSub(colEnd, colStart))
	wheelR := W * 0.115
	mtrcfAddTorus(m.iron, colEnd, wheelAxis, wheelR, 0.018, 16, 8)
	wu, wv := mtrcfOrthonormalBasis(wheelAxis)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		spokeTip := mtrcfAdd(colEnd, mtrcfAdd(mtrcfScale(wu, math.Cos(ang)*wheelR), mtrcfScale(wv, math.Sin(ang)*wheelR)))
		mtrcfAddCylinder(m.iron, colEnd, spokeTip, 0.011, 0.011, 6, true, true)
	}
	// Gear shift levers.
	mtrcfAddCylinder(m.iron,
		mtrcfVec3{W * 0.04, platY + 0.14, rearZ + D*0.16},
		mtrcfVec3{W * 0.06, platY + 0.56, rearZ + D*0.13},
		0.012, 0.012, 6, true, true,
	)

	// Spring-mounted stamped-steel pan bucket seat.
	seatY := H * 0.62
	seatZ := rearZ - D*0.03
	mtrcfAddCylinder(m.iron,
		mtrcfVec3{0, rearR + rearR*0.18, rearZ + D*0.04},
		mtrcfVec3{0, seatY - 0.04, seatZ},
		0.032, 0.024, 8, true, true,
	)
	// Seat pan base & curved backrest.
	mtrcfAddBox(m.paint, mtrcfVec3{0, seatY, seatZ}, mtrcfVec3{W * 0.22, 0.045, D * 0.10})
	mtrcfAddBox(m.paint, mtrcfVec3{0, seatY + 0.12, seatZ - D*0.05}, mtrcfVec3{W * 0.21, 0.22, 0.035})

	// Curved clamshell rear fenders over rear tires + rear warning lamp.
	for _, side := range []float64{-1, 1} {
		mtrcfAddCurvedFender(m.paint, side*rearTrackHalf, rearR, rearZ, rearR*1.08, rearW*1.12, -0.45, 1.35, 12)
		// Fender mounting bracket to axle.
		mtrcfAddBox(m.iron, mtrcfVec3{side * (rearTrackHalf - rearW*0.35), rearR * 1.48, rearZ}, mtrcfVec3{0.05, rearR * 0.86, 0.12})
	}
	// Rear fender warning beacon lamp on left fender.
	mtrcfAddWarningBeacon(m, mtrcfVec3{-rearTrackHalf, rearR*2.09 + 0.04, rearZ - rearR*0.28}, H*0.045)

	// 3-point rear hitch and drawbar.
	mtrcfAddRearHitch(m.iron, rearR, rearZ-rearR*0.28, W*0.30, D*0.17, H*0.22)
}

// ---------------------------------------------------------------------------
// Style 3: Heavy Articulated Dual-Wheel Prairie Tractor
// ---------------------------------------------------------------------------

func mtrcfBuildArticulated(cfg mtrcfOptions, rng *mtrcfRNG, m mtrcfMaterials) {
	W, D, H := cfg.Width, cfg.Depth, cfg.Height
	steerRad := cfg.Steer * math.Pi / 180.0

	// Colossal 4WD articulated tractor: 8 equal-sized dual-mounted oversized chevron-lugged tires.
	wheelR := math.Min(H*0.30, D*0.19)
	tireW := math.Min(W*0.145, wheelR*0.48)
	dualGap := tireW * 0.24
	outerTrackHalf := W*0.5 - tireW*0.5
	innerTrackHalf := outerTrackHalf - tireW - dualGap

	pivotZ := D * 0.03
	rearZ := -D * 0.26
	frontRelZ := D * 0.27 // distance forward from pivot joint

	// Rear dual-mounted wheels (4 tires: inner & outer on both sides).
	for _, side := range []float64{-1, 1} {
		mtrcfAddTractorWheel(m, mtrcfVec3{side * innerTrackHalf, wheelR, rearZ}, side, 0, wheelR, tireW, 18, 0.56)
		mtrcfAddTractorWheel(m, mtrcfVec3{side * outerTrackHalf, wheelR, rearZ}, side, 0, wheelR, tireW, 18, 0.56)
		// Heavy dual-wheel hub spacer drum.
		mtrcfAddCylinder(m.rim,
			mtrcfVec3{side * innerTrackHalf, wheelR, rearZ},
			mtrcfVec3{side * outerTrackHalf, wheelR, rearZ},
			wheelR*0.32, wheelR*0.32, 12, true, true,
		)
	}

	// Rear heavy axle & chassis frame.
	mtrcfAddCylinder(m.iron,
		mtrcfVec3{-innerTrackHalf, wheelR, rearZ},
		mtrcfVec3{innerTrackHalf, wheelR, rearZ},
		wheelR*0.20, wheelR*0.20, 12, true, true,
	)
	rearFrameW := innerTrackHalf * 1.48
	frameBaseY := wheelR * 1.04
	frameH := H * 0.14
	mtrcfAddBox(m.iron, mtrcfVec3{0, frameBaseY + frameH*0.5, (rearZ + pivotZ) * 0.5}, mtrcfVec3{rearFrameW, frameH, pivotZ - rearZ + wheelR*0.55})

	// Center articulated pivot joint: upper/lower clevis plates, kingpin, and twin hydraulic steering rams.
	mtrcfAddCylinder(m.iron,
		mtrcfVec3{0, frameBaseY - 0.04, pivotZ},
		mtrcfVec3{0, frameBaseY + frameH + 0.10, pivotZ},
		W*0.045, W*0.045, 12, true, true,
	)
	mtrcfAddBox(m.iron, mtrcfVec3{0, frameBaseY + frameH*0.22, pivotZ}, mtrcfVec3{W * 0.20, frameH * 0.24, D * 0.09})
	mtrcfAddBox(m.iron, mtrcfVec3{0, frameBaseY + frameH*0.82, pivotZ}, mtrcfVec3{W * 0.20, frameH * 0.24, D * 0.09})

	// Articulated front frame basis rotated by steerRad around Y at (0, 0, pivotZ).
	fRight := mtrcfVec3{math.Cos(steerRad), 0, -math.Sin(steerRad)}
	fUp := mtrcfVec3{0, 1, 0}
	fFwd := mtrcfVec3{math.Sin(steerRad), 0, math.Cos(steerRad)}
	pivotOrigin := mtrcfVec3{0, 0, pivotZ}

	toFront := func(lx, ly, lz float64) mtrcfVec3 {
		return mtrcfAdd(pivotOrigin, mtrcfAdd(
			mtrcfScale(fRight, lx),
			mtrcfAdd(mtrcfScale(fUp, ly), mtrcfScale(fFwd, lz)),
		))
	}

	// Hydraulic steering rams connecting rear frame to articulated front frame.
	for _, side := range []float64{-1, 1} {
		ramRear := mtrcfVec3{side * rearFrameW * 0.44, frameBaseY + frameH*0.52, pivotZ - D*0.09}
		ramFront := toFront(side*rearFrameW*0.44, frameBaseY+frameH*0.52, D*0.09)
		mtrcfAddCylinder(m.iron, ramRear, ramFront, 0.042, 0.036, 8, true, true)
	}

	// Front articulated dual-mounted wheels (4 tires pivoted with the front half).
	for _, side := range []float64{-1, 1} {
		pInner := toFront(side*innerTrackHalf, wheelR, frontRelZ)
		pOuter := toFront(side*outerTrackHalf, wheelR, frontRelZ)
		mtrcfAddTractorWheel(m, pInner, side, steerRad, wheelR, tireW, 18, 0.56)
		mtrcfAddTractorWheel(m, pOuter, side, steerRad, wheelR, tireW, 18, 0.56)
		mtrcfAddCylinder(m.rim, pInner, pOuter, wheelR*0.32, wheelR*0.32, 12, true, true)
	}

	// Front articulated axle & chassis frame.
	mtrcfAddCylinder(m.iron,
		toFront(-innerTrackHalf, wheelR, frontRelZ),
		toFront(innerTrackHalf, wheelR, frontRelZ),
		wheelR*0.20, wheelR*0.20, 12, true, true,
	)
	frontFrameLen := frontRelZ + wheelR*0.80
	mtrcfAddFrameBox(m.iron,
		toFront(0, frameBaseY+frameH*0.5, frontFrameLen*0.5),
		fRight, fUp, fFwd,
		rearFrameW*0.92, frameH, frontFrameLen,
	)

	// Massive wide articulated hood on the front half.
	hoodBaseY := frameBaseY + frameH
	hoodH := H * 0.28
	hoodW := rearFrameW * 0.96
	hoodLen := frontRelZ + wheelR*0.72
	mtrcfAddFrameBox(m.paint,
		toFront(0, hoodBaseY+hoodH*0.48, hoodLen*0.52),
		fRight, fUp, fFwd,
		hoodW, hoodH*0.94, hoodLen,
	)
	// Tapered upper hood crown.
	mtrcfAddFrameBox(m.paint,
		toFront(0, hoodBaseY+hoodH*0.96, hoodLen*0.48),
		fRight, fUp, fFwd,
		hoodW*0.84, hoodH*0.14, hoodLen*0.90,
	)
	// Front grille & quad headlights on articulated nose.
	noseZ := hoodLen + 0.02
	mtrcfAddFrameBox(m.iron,
		toFront(0, hoodBaseY+hoodH*0.48, noseZ),
		fRight, fUp, fFwd,
		hoodW*0.82, hoodH*0.72, 0.05,
	)
	for _, side := range []float64{-1, 1} {
		for _, off := range []float64{0.24, 0.38} {
			mtrcfAddFrameBox(m.headlight,
				toFront(side*hoodW*off, hoodBaseY+hoodH*0.74, noseZ+0.03),
				fRight, fUp, fFwd,
				hoodW*0.11, 0.09, 0.03,
			)
		}
	}

	// Front suitcase counterweights on articulated front bumper.
	numWeights := 8 + int(rng.Uint64()%2)*2 // 8 or 10 weights
	mtrcfAddFrontWeights(m.iron,
		toFront(0, frameBaseY+frameH*0.42, hoodLen+D*0.055),
		fRight, fUp, fFwd,
		hoodW*0.86, H*0.15, D*0.09, numWeights,
	)

	// High-mounted wide panoramic cab perched over the rear/center chassis.
	cabFloorY := frameBaseY + frameH + H*0.08
	cabTopY := H * 0.94
	cabW := rearFrameW * 1.18
	cabRearZ := rearZ - wheelR*0.24
	cabFrontZ := pivotZ + D*0.01
	mtrcfAddPanoramicCab(m, cabFloorY, cabTopY, cabW, cabRearZ, cabFrontZ, W, H, false)

	// Twin amber warning beacons on left and right roof corners.
	for _, side := range []float64{-1, 1} {
		mtrcfAddWarningBeacon(m, mtrcfVec3{side * cabW * 0.42, cabTopY + H*0.045, (cabRearZ + cabFrontZ) * 0.5}, H*0.052)
	}

	// Rear flat-top fender deck shields over inner rear wheels + rear warning lamps.
	for _, side := range []float64{-1, 1} {
		mtrcfAddBox(m.paint, mtrcfVec3{side * innerTrackHalf, wheelR*2.06 + 0.04, rearZ}, mtrcfVec3{tireW * 1.15, 0.06, wheelR * 1.65})
		mtrcfAddBox(m.beacon, mtrcfVec3{side * innerTrackHalf, wheelR*2.06 + 0.08, rearZ - wheelR*0.84}, mtrcfVec3{tireW * 0.55, 0.08, 0.04})
	}

	// Side entry ladder & catwalk on left side (-X).
	mtrcfAddCabLadder(m.iron, -cabW*0.5-W*0.04, wheelR*0.52, cabFloorY, pivotZ-D*0.08, W*0.09, D*0.10, 4)

	// Heavy vertical exhaust stack mounted beside right front cab pillar.
	mtrcfAddExhaustStack(m.iron, mtrcfVec3{cabW*0.5 + W*0.045, frameBaseY + frameH, cabFrontZ - D*0.04}, H*0.98-(frameBaseY+frameH), W*0.038)

	// Heavy-duty 3-point rear hitch & drawbar.
	mtrcfAddRearHitch(m.iron, wheelR, rearZ-wheelR*0.34, rearFrameW*0.72, D*0.19, H*0.24)
}

// ---------------------------------------------------------------------------
// Shared Agricultural Tractor Components
// ---------------------------------------------------------------------------

// mtrcfAddTractorWheel builds a grounded agricultural tire with deep alternating
// chevron treads, recessed heavy steel wheel rim, hub, and lug bolts.
// side is -1 for left wheel, +1 for right wheel; steerRad is yaw around +Y.
func mtrcfAddTractorWheel(m mtrcfMaterials, center mtrcfVec3, side, steerRad, radius, width float64, lugPairs int, rimRatio float64) {
	// Local frame: right points outward along +X (rotated by steerRad), up = +Y, fwd = +Z (rotated by steerRad).
	axRight := mtrcfVec3{math.Cos(steerRad), 0, -math.Sin(steerRad)}
	axUp := mtrcfVec3{0, 1, 0}
	axFwd := mtrcfVec3{math.Sin(steerRad), 0, math.Cos(steerRad)}

	// Outer carcass radius slightly inset so chevron lugs reach exact `radius` at bottom (y=0).
	lugH := math.Max(0.025, radius*0.065)
	carcassR := radius - lugH
	rimR := carcassR * rimRatio

	pL := mtrcfAdd(center, mtrcfScale(axRight, -width*0.5))
	pR := mtrcfAdd(center, mtrcfScale(axRight, width*0.5))
	pLIn := mtrcfAdd(center, mtrcfScale(axRight, -width*0.36))
	pRIn := mtrcfAdd(center, mtrcfScale(axRight, width*0.36))

	const segs = 24
	// Tire carcass: beveled shoulders + main tread barrel.
	mtrcfAddCylinder(m.tire, pL, pLIn, carcassR*0.86, carcassR, segs, true, false)
	mtrcfAddCylinder(m.tire, pLIn, pRIn, carcassR, carcassR, segs, false, false)
	mtrcfAddCylinder(m.tire, pRIn, pR, carcassR, carcassR*0.86, segs, false, true)

	// Deep alternating V-shaped chevron treads around the full circumference.
	lugLen := width * 0.48
	lugThick := math.Max(0.025, 2.0*math.Pi*carcassR/float64(lugPairs)*0.24)
	chevronAngle := 0.56 // ~32 degrees V-angle
	for i := 0; i < lugPairs; i++ {
		for _, half := range []float64{-1, 1} {
			// Stagger left and right lugs by half a pitch for authentic agricultural chevron pattern.
			phase := float64(i)
			if half > 0 {
				phase += 0.5
			}
			theta := phase * 2.0 * math.Pi / float64(lugPairs)
			ct, st := math.Cos(theta), math.Sin(theta)

			// Radial outward and circumferential tangent directions in wheel plane.
			radDir := mtrcfAdd(mtrcfScale(axUp, ct), mtrcfScale(axFwd, st))
			tanDir := mtrcfAdd(mtrcfScale(axUp, -st), mtrcfScale(axFwd, ct))

			// Rotate lug bar in the (axRight, tanDir) surface tangent plane to form a V-chevron.
			ang := half * chevronAngle
			ca, sa := math.Cos(ang), math.Sin(ang)
			lugAxisX := mtrcfNormalizeVec(mtrcfAdd(mtrcfScale(axRight, ca), mtrcfScale(tanDir, sa)))
			lugAxisZ := mtrcfNormalizeVec(mtrcfAdd(mtrcfScale(axRight, -sa), mtrcfScale(tanDir, ca)))

			lugCenter := mtrcfAdd(center, mtrcfAdd(
				mtrcfScale(axRight, half*width*0.21),
				mtrcfScale(radDir, carcassR+lugH*0.42),
			))
			mtrcfAddFrameBox(m.tire, lugCenter, lugAxisX, radDir, lugAxisZ, lugLen, lugH*1.12, lugThick)
		}
	}

	// Heavy steel wheel rim: outer dish, inner dish, and central axle hub.
	rimOut := mtrcfAdd(center, mtrcfScale(axRight, side*width*0.44))
	rimMid := mtrcfAdd(center, mtrcfScale(axRight, side*width*0.24))
	rimIn := mtrcfAdd(center, mtrcfScale(axRight, -side*width*0.40))
	mtrcfAddCylinder(m.rim, rimIn, rimMid, rimR*0.92, rimR*0.92, 16, true, true)
	mtrcfAddCylinder(m.rim, rimMid, rimOut, rimR*0.86, rimR*1.02, 16, false, true)

	// Central iron axle hub & 8 wheel lug bolts on the outward face.
	hubOut := mtrcfAdd(center, mtrcfScale(axRight, side*(width*0.48)))
	mtrcfAddCylinder(m.iron, rimMid, hubOut, rimR*0.34, rimR*0.28, 12, false, true)
	boltRingR := rimR * 0.56
	boltR := math.Max(0.014, rimR*0.055)
	for i := 0; i < 8; i++ {
		ba := float64(i) * 2.0 * math.Pi / 8.0
		bOff := mtrcfAdd(mtrcfScale(axUp, math.Cos(ba)*boltRingR), mtrcfScale(axFwd, math.Sin(ba)*boltRingR))
		b0 := mtrcfAdd(rimMid, bOff)
		b1 := mtrcfAdd(mtrcfAdd(center, mtrcfScale(axRight, side*(width*0.40))), bOff)
		mtrcfAddCylinder(m.iron, b0, b1, boltR, boltR, 6, false, true)
	}
}

func mtrcfAddSlopedHood(sm *mtrcfSubmesh, zRear, zFront, yBase, yRearTop, yFrontTop, wRear, wFront float64) {
	// 8 corners of tapered trapezoidal hood prism.
	rbl := mtrcfVec3{-wRear * 0.5, yBase, zRear}
	rbr := mtrcfVec3{wRear * 0.5, yBase, zRear}
	rtl := mtrcfVec3{-wRear * 0.44, yRearTop, zRear}
	rtr := mtrcfVec3{wRear * 0.44, yRearTop, zRear}

	fbl := mtrcfVec3{-wFront * 0.5, yBase, zFront}
	fbr := mtrcfVec3{wFront * 0.5, yBase, zFront}
	ftl := mtrcfVec3{-wFront * 0.44, yFrontTop, zFront}
	ftr := mtrcfVec3{wFront * 0.44, yFrontTop, zFront}

	// Outward-facing quads (CCW from outside).
	mtrcfAddQuad(sm, rtl, ftl, ftr, rtr) // top sloped panel
	mtrcfAddQuad(sm, rbl, rbr, fbr, fbl) // bottom
	mtrcfAddQuad(sm, fbl, fbr, ftr, ftl) // front nose
	mtrcfAddQuad(sm, rbr, rbl, rtl, rtr) // rear bulkhead
	mtrcfAddQuad(sm, rbl, fbl, ftl, rtl) // left side (-X)
	mtrcfAddQuad(sm, fbr, rbr, rtr, ftr) // right side (+X)
}

func mtrcfAddRoundedVintageHood(sm *mtrcfSubmesh, zRear, zFront, yBase, yTop, width float64) {
	// Extrude a rounded arch cross-section along Z from zRear to zFront.
	halfW := width * 0.5
	crownR := halfW * 0.85
	sideH := math.Max(0.05, (yTop-yBase)-crownR)
	const arcSegs = 8

	profile := make([]mtrcfVec3, 0, arcSegs+3)
	profile = append(profile, mtrcfVec3{-halfW, yBase, 0})
	for i := 0; i <= arcSegs; i++ {
		ang := math.Pi - float64(i)*math.Pi/float64(arcSegs)
		px := math.Cos(ang) * halfW
		py := yBase + sideH + math.Sin(ang)*crownR
		profile = append(profile, mtrcfVec3{px, py, 0})
	}
	profile = append(profile, mtrcfVec3{halfW, yBase, 0})

	// Side skin quads.
	for i := 0; i < len(profile)-1; i++ {
		a0 := mtrcfVec3{profile[i].x, profile[i].y, zRear}
		a1 := mtrcfVec3{profile[i+1].x, profile[i+1].y, zRear}
		b0 := mtrcfVec3{profile[i].x, profile[i].y, zFront}
		b1 := mtrcfVec3{profile[i+1].x, profile[i+1].y, zFront}
		mtrcfAddQuad(sm, a0, b0, b1, a1)
	}
	// Bottom panel.
	mtrcfAddQuad(sm,
		mtrcfVec3{-halfW, yBase, zRear},
		mtrcfVec3{halfW, yBase, zRear},
		mtrcfVec3{halfW, yBase, zFront},
		mtrcfVec3{-halfW, yBase, zFront},
	)
	// Front and rear fan caps.
	centerF := mtrcfVec3{0, yBase + sideH*0.5, zFront}
	centerR := mtrcfVec3{0, yBase + sideH*0.5, zRear}
	for i := 0; i < len(profile)-1; i++ {
		f0 := mtrcfVec3{profile[i].x, profile[i].y, zFront}
		f1 := mtrcfVec3{profile[i+1].x, profile[i+1].y, zFront}
		mtrcfAddTri(sm, centerF, f1, f0)

		r0 := mtrcfVec3{profile[i].x, profile[i].y, zRear}
		r1 := mtrcfVec3{profile[i+1].x, profile[i+1].y, zRear}
		mtrcfAddTri(sm, centerR, r0, r1)
	}
}

func mtrcfAddPanoramicCab(m mtrcfMaterials, floorY, topY, cabW, rearZ, frontZ, totalW, totalH float64, withMirrors bool) {
	cabH := topY - floorY
	cabD := frontZ - rearZ
	midZ := (rearZ + frontZ) * 0.5

	// Cab floor platform and lower waist sill (`iron`).
	mtrcfAddBox(m.iron, mtrcfVec3{0, floorY, midZ}, mtrcfVec3{cabW, 0.08, cabD})
	sillH := cabH * 0.22
	mtrcfAddBox(m.iron, mtrcfVec3{0, floorY + sillH*0.5, midZ}, mtrcfVec3{cabW * 0.96, sillH, cabD * 0.96})

	// Four structural ROPS corner pillars (`iron`).
	pThick := math.Max(0.055, cabW*0.06)
	pillarH := cabH - sillH
	pillarY := floorY + sillH + pillarH*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (cabW*0.5 - pThick*0.5)
			pz := midZ + sz*(cabD*0.5-pThick*0.5)
			mtrcfAddBox(m.iron, mtrcfVec3{px, pillarY, pz}, mtrcfVec3{pThick, pillarH, pThick})
		}
	}

	// Wrap-around tinted cab glass panes (front, rear, left, right).
	glassH := pillarH * 0.94
	glassY := pillarY
	mtrcfAddBox(m.glass, mtrcfVec3{0, glassY, frontZ - pThick*0.4}, mtrcfVec3{cabW - pThick*1.8, glassH, 0.03})
	mtrcfAddBox(m.glass, mtrcfVec3{0, glassY, rearZ + pThick*0.4}, mtrcfVec3{cabW - pThick*1.8, glassH, 0.03})
	for _, sx := range []float64{-1, 1} {
		mtrcfAddBox(m.glass, mtrcfVec3{sx * (cabW*0.5 - pThick*0.4), glassY, midZ}, mtrcfVec3{0.03, glassH, cabD - pThick*1.8})
	}

	// Simple interior seat & steering wheel silhouette visible through glass.
	mtrcfAddBox(m.iron, mtrcfVec3{0, floorY + sillH + 0.16, midZ - cabD*0.14}, mtrcfVec3{cabW * 0.36, 0.28, cabD * 0.26})
	mtrcfAddBox(m.iron, mtrcfVec3{0, floorY + sillH + 0.42, midZ - cabD*0.26}, mtrcfVec3{cabW * 0.34, 0.42, 0.08})
	mtrcfAddCylinder(m.iron,
		mtrcfVec3{0, floorY + sillH, frontZ - cabD*0.24},
		mtrcfVec3{0, floorY + sillH + 0.34, frontZ - cabD*0.32},
		0.035, 0.035, 8, true, true,
	)

	// Contoured overhanging painted cab roof (`paint`).
	roofH := math.Max(0.10, totalH*0.048)
	mtrcfAddBox(m.paint, mtrcfVec3{0, topY + roofH*0.45, midZ + cabD*0.02}, mtrcfVec3{cabW * 1.09, roofH, cabD * 1.12})
	mtrcfAddBox(m.paint, mtrcfVec3{0, topY + roofH*0.95, midZ}, mtrcfVec3{cabW * 0.96, roofH * 0.42, cabD * 0.96})

	// Cab roof front and rear work floodlights (`headlight`).
	lightY := topY + roofH*0.42
	for _, sx := range []float64{-0.36, -0.18, 0.18, 0.36} {
		// Front roof floodlights.
		mtrcfAddBox(m.headlight, mtrcfVec3{sx * cabW, lightY, frontZ + cabD*0.09}, mtrcfVec3{cabW * 0.12, roofH * 0.48, 0.04})
	}
	for _, sx := range []float64{-0.32, 0.32} {
		// Rear roof floodlights.
		mtrcfAddBox(m.headlight, mtrcfVec3{sx * cabW, lightY, rearZ - cabD*0.06}, mtrcfVec3{cabW * 0.14, roofH * 0.48, 0.04})
	}

	// Telescoping side mirrors on both sides.
	if withMirrors {
		mirrorY := floorY + cabH*0.72
		mirrorZ := frontZ - cabD*0.08
		for _, sx := range []float64{-1, 1} {
			armEnd := sx * (cabW*0.5 + totalW*0.10)
			mtrcfAddCylinder(m.iron,
				mtrcfVec3{sx * cabW * 0.5, mirrorY, mirrorZ},
				mtrcfVec3{armEnd, mirrorY, mirrorZ},
				0.015, 0.015, 6, true, true,
			)
			mtrcfAddBox(m.iron, mtrcfVec3{armEnd, mirrorY - 0.04, mirrorZ}, mtrcfVec3{0.04, 0.24, 0.12})
		}
	}
}

func mtrcfAddWarningBeacon(m mtrcfMaterials, base mtrcfVec3, height float64) {
	r := height * 0.36
	mtrcfAddCylinder(m.iron, base, mtrcfVec3{base.x, base.y + height*0.32, base.z}, r*1.12, r*1.02, 10, true, true)
	mtrcfAddCylinder(m.beacon,
		mtrcfVec3{base.x, base.y + height*0.32, base.z},
		mtrcfVec3{base.x, base.y + height, base.z},
		r, r*0.86, 12, true, true,
	)
}

func mtrcfAddCurvedFender(sm *mtrcfSubmesh, centerX, centerY, centerZ, radius, width, startAng, endAng float64, segs int) {
	thick := math.Max(0.03, radius*0.035)
	halfW := width * 0.5
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAng + (endAng-startAng)*t0
		a1 := startAng + (endAng-startAng)*t1

		// Angle measured from top (+Y) toward rear (-Z) and front (+Z).
		y0In := centerY + math.Cos(a0)*radius
		z0In := centerZ - math.Sin(a0)*radius
		y1In := centerY + math.Cos(a1)*radius
		z1In := centerZ - math.Sin(a1)*radius

		y0Out := centerY + math.Cos(a0)*(radius+thick)
		z0Out := centerZ - math.Sin(a0)*(radius+thick)
		y1Out := centerY + math.Cos(a1)*(radius+thick)
		z1Out := centerZ - math.Sin(a1)*(radius+thick)

		xL := centerX - halfW
		xR := centerX + halfW

		// Outer arc surface.
		mtrcfAddQuad(sm,
			mtrcfVec3{xL, y0Out, z0Out},
			mtrcfVec3{xR, y0Out, z0Out},
			mtrcfVec3{xR, y1Out, z1Out},
			mtrcfVec3{xL, y1Out, z1Out},
		)
		// Inner arc surface.
		mtrcfAddQuad(sm,
			mtrcfVec3{xL, y1In, z1In},
			mtrcfVec3{xR, y1In, z1In},
			mtrcfVec3{xR, y0In, z0In},
			mtrcfVec3{xL, y0In, z0In},
		)
		// Left and right side rims.
		mtrcfAddQuad(sm,
			mtrcfVec3{xL, y0In, z0In},
			mtrcfVec3{xL, y0Out, z0Out},
			mtrcfVec3{xL, y1Out, z1Out},
			mtrcfVec3{xL, y1In, z1In},
		)
		mtrcfAddQuad(sm,
			mtrcfVec3{xR, y1In, z1In},
			mtrcfVec3{xR, y1Out, z1Out},
			mtrcfVec3{xR, y0Out, z0Out},
			mtrcfVec3{xR, y0In, z0In},
		)
		if i == 0 {
			mtrcfAddQuad(sm,
				mtrcfVec3{xL, y0In, z0In},
				mtrcfVec3{xR, y0In, z0In},
				mtrcfVec3{xR, y0Out, z0Out},
				mtrcfVec3{xL, y0Out, z0Out},
			)
		}
		if i == segs-1 {
			mtrcfAddQuad(sm,
				mtrcfVec3{xL, y1Out, z1Out},
				mtrcfVec3{xR, y1Out, z1Out},
				mtrcfVec3{xR, y1In, z1In},
				mtrcfVec3{xL, y1In, z1In},
			)
		}
	}
}

func mtrcfAddFrontWeights(sm *mtrcfSubmesh, center, right, up, fwd mtrcfVec3, totalW, height, depth float64, count int) {
	if count < 2 {
		count = 2
	}
	// Heavy mounting bracket bar.
	mtrcfAddFrameBox(sm, mtrcfAdd(center, mtrcfScale(fwd, -depth*0.42)), right, up, fwd, totalW*1.04, height*0.42, depth*0.38)
	// Individual suitcase counterweight slabs with small gaps.
	pitch := totalW / float64(count)
	slabW := pitch * 0.78
	for i := 0; i < count; i++ {
		off := (float64(i) - float64(count-1)*0.5) * pitch
		p := mtrcfAdd(center, mtrcfScale(right, off))
		mtrcfAddFrameBox(sm, p, right, up, fwd, slabW, height, depth)
	}
	// Through-bolt retaining rod.
	p0 := mtrcfAdd(center, mtrcfAdd(mtrcfScale(right, -totalW*0.54), mtrcfScale(fwd, depth*0.20)))
	p1 := mtrcfAdd(center, mtrcfAdd(mtrcfScale(right, totalW*0.54), mtrcfScale(fwd, depth*0.20)))
	mtrcfAddCylinder(sm, p0, p1, 0.018, 0.018, 8, true, true)
}

func mtrcfAddExhaustStack(sm *mtrcfSubmesh, base mtrcfVec3, totalH, pipeR float64) {
	if totalH < 0.4 {
		totalH = 0.4
	}
	// Lower riser pipe.
	mufStart := mtrcfVec3{base.x, base.y + totalH*0.18, base.z}
	mufEnd := mtrcfVec3{base.x, base.y + totalH*0.64, base.z}
	tipBase := mtrcfVec3{base.x, base.y + totalH*0.92, base.z}
	tipEnd := mtrcfVec3{base.x + pipeR*2.2, base.y + totalH, base.z - pipeR*0.6}

	mtrcfAddCylinder(sm, base, mufStart, pipeR, pipeR, 10, true, false)
	// Perforated heat-shield muffler drum.
	mtrcfAddCylinder(sm, mufStart, mufEnd, pipeR*1.85, pipeR*1.85, 12, true, true)
	// Upper stack pipe.
	mtrcfAddCylinder(sm, mufEnd, tipBase, pipeR*0.96, pipeR*0.96, 10, false, true)
	// Curved rain-cap tip.
	mtrcfAddCylinder(sm, tipBase, tipEnd, pipeR*0.94, pipeR*0.88, 10, false, true)
}

func mtrcfAddCabLadder(sm *mtrcfSubmesh, x, yBot, yTop, z, width, depth float64, steps int) {
	if steps < 2 {
		steps = 2
	}
	for _, dz := range []float64{-depth * 0.45, depth * 0.45} {
		mtrcfAddBox(sm, mtrcfVec3{x, (yBot + yTop) * 0.5, z + dz}, mtrcfVec3{0.028, yTop - yBot, 0.028})
	}
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps-1)
		sy := yBot + (yTop-yBot)*0.86*t
		mtrcfAddBox(sm, mtrcfVec3{x, sy, z}, mtrcfVec3{width, 0.028, depth})
	}
}

func mtrcfAddRearHitch(sm *mtrcfSubmesh, axleY, rearFaceZ, spanW, reachD, hitchH float64) {
	// Rear PTO stub shaft & guard hood.
	ptoY := axleY * 0.88
	mtrcfAddCylinder(sm,
		mtrcfVec3{0, ptoY, rearFaceZ},
		mtrcfVec3{0, ptoY, rearFaceZ - reachD*0.32},
		0.032, 0.032, 8, true, true,
	)
	mtrcfAddBox(sm, mtrcfVec3{0, ptoY + 0.06, rearFaceZ - reachD*0.14}, mtrcfVec3{0.18, 0.03, reachD * 0.30})

	// Central swinging drawbar & hitch clevis.
	mtrcfAddBox(sm, mtrcfVec3{0, axleY * 0.62, rearFaceZ - reachD*0.42}, mtrcfVec3{0.08, 0.045, reachD * 0.85})

	// Upper hydraulic rockshaft & top link turnbuckle.
	rockY := axleY + hitchH*0.58
	mtrcfAddCylinder(sm,
		mtrcfVec3{-spanW * 0.42, rockY, rearFaceZ},
		mtrcfVec3{spanW * 0.42, rockY, rearFaceZ},
		0.045, 0.045, 10, true, true,
	)
	mtrcfAddCylinder(sm,
		mtrcfVec3{0, rockY, rearFaceZ},
		mtrcfVec3{0, rockY - hitchH*0.08, rearFaceZ - reachD*0.92},
		0.028, 0.028, 8, true, true,
	)

	// Two lower draft link arms + vertical lift rods.
	for _, side := range []float64{-1, 1} {
		armStart := mtrcfVec3{side * spanW * 0.28, axleY * 0.68, rearFaceZ}
		armEnd := mtrcfVec3{side * spanW * 0.48, axleY * 0.56, rearFaceZ - reachD}
		mtrcfAddCylinder(sm, armStart, armEnd, 0.034, 0.032, 8, true, true)

		rockArmEnd := mtrcfVec3{side * spanW * 0.38, rockY, rearFaceZ - reachD*0.46}
		mtrcfAddCylinder(sm,
			mtrcfVec3{side * spanW * 0.38, rockY, rearFaceZ},
			rockArmEnd,
			0.034, 0.030, 8, true, true,
		)
		liftAttach := mtrcfLerp(armStart, armEnd, 0.52)
		mtrcfAddCylinder(sm, rockArmEnd, liftAttach, 0.022, 0.022, 8, true, true)
	}
}

// ---------------------------------------------------------------------------
// Low-Level Geometry Primitives
// ---------------------------------------------------------------------------

func mtrcfAddBox(sm *mtrcfSubmesh, center, size mtrcfVec3) {
	mtrcfAddFrameBox(sm, center, mtrcfVec3{1, 0, 0}, mtrcfVec3{0, 1, 0}, mtrcfVec3{0, 0, 1}, size.x, size.y, size.z)
}

func mtrcfAddFrameBox(sm *mtrcfSubmesh, center, right, up, fwd mtrcfVec3, sx, sy, sz float64) {
	hx := mtrcfScale(right, sx*0.5)
	hy := mtrcfScale(up, sy*0.5)
	hz := mtrcfScale(fwd, sz*0.5)

	p := func(dx, dy, dz float64) mtrcfVec3 {
		return mtrcfAdd(center, mtrcfAdd(
			mtrcfScale(hx, dx),
			mtrcfAdd(mtrcfScale(hy, dy), mtrcfScale(hz, dz)),
		))
	}

	c000 := p(-1, -1, -1)
	c100 := p(1, -1, -1)
	c110 := p(1, 1, -1)
	c010 := p(-1, 1, -1)
	c001 := p(-1, -1, 1)
	c101 := p(1, -1, 1)
	c111 := p(1, 1, 1)
	c011 := p(-1, 1, 1)

	mtrcfAddQuad(sm, c001, c101, c111, c011) // +fwd
	mtrcfAddQuad(sm, c100, c000, c010, c110) // -fwd
	mtrcfAddQuad(sm, c101, c100, c110, c111) // +right
	mtrcfAddQuad(sm, c000, c001, c011, c010) // -right
	mtrcfAddQuad(sm, c011, c111, c110, c010) // +up
	mtrcfAddQuad(sm, c000, c100, c101, c001) // -up
}

func mtrcfAddCylinder(sm *mtrcfSubmesh, p0, p1 mtrcfVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mtrcfSub(p1, p0)
	if mtrcfLen(axis) < 1e-9 {
		return
	}
	dir := mtrcfNormalizeVec(axis)
	u, v := mtrcfOrthonormalBasis(dir)

	ring0 := make([]mtrcfVec3, segs)
	ring1 := make([]mtrcfVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mtrcfAdd(mtrcfScale(u, ca), mtrcfScale(v, sa))
		ring0[i] = mtrcfAdd(p0, mtrcfScale(radial, r0))
		ring1[i] = mtrcfAdd(p1, mtrcfScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mtrcfAddQuad(sm, ring0[i], ring0[j], ring1[j], ring1[i])
	}
	if cap0 && r0 > 1e-9 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			mtrcfAddTri(sm, p0, ring0[j], ring0[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			mtrcfAddTri(sm, p1, ring1[i], ring1[j])
		}
	}
}

func mtrcfAddTorus(sm *mtrcfSubmesh, center, axis mtrcfVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	dir := mtrcfNormalizeVec(axis)
	u, v := mtrcfOrthonormalBasis(dir)

	pt := func(i, j int) mtrcfVec3 {
		a := float64(i) * 2.0 * math.Pi / float64(majorSegs)
		b := float64(j) * 2.0 * math.Pi / float64(minorSegs)
		rad := mtrcfAdd(mtrcfScale(u, math.Cos(a)), mtrcfScale(v, math.Sin(a)))
		ringCenter := mtrcfAdd(center, mtrcfScale(rad, majorR))
		off := mtrcfAdd(mtrcfScale(rad, math.Cos(b)*minorR), mtrcfScale(dir, math.Sin(b)*minorR))
		return mtrcfAdd(ringCenter, off)
	}

	for i := 0; i < majorSegs; i++ {
		ni := (i + 1) % majorSegs
		for j := 0; j < minorSegs; j++ {
			nj := (j + 1) % minorSegs
			mtrcfAddQuad(sm, pt(i, j), pt(ni, j), pt(ni, nj), pt(i, nj))
		}
	}
}

func mtrcfAddQuad(sm *mtrcfSubmesh, a, b, c, d mtrcfVec3) {
	nx, ny, nz := mtrcfTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
		math3d.Vec3{X: float32(d.x), Y: float32(d.y), Z: float32(d.z)},
	)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mtrcfAddTri(sm *mtrcfSubmesh, a, b, c mtrcfVec3) {
	nx, ny, nz := mtrcfTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

// ---------------------------------------------------------------------------
// Math, Color, PRNG, and Atomic IO Helpers
// ---------------------------------------------------------------------------

func mtrcfAdd(a, b mtrcfVec3) mtrcfVec3           { return mtrcfVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mtrcfSub(a, b mtrcfVec3) mtrcfVec3           { return mtrcfVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mtrcfScale(a mtrcfVec3, s float64) mtrcfVec3 { return mtrcfVec3{a.x * s, a.y * s, a.z * s} }
func mtrcfLen(a mtrcfVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mtrcfLerp(a, b mtrcfVec3, t float64) mtrcfVec3 {
	return mtrcfVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mtrcfCross(a, b mtrcfVec3) mtrcfVec3 {
	return mtrcfVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mtrcfOrthonormalBasis(dir mtrcfVec3) (mtrcfVec3, mtrcfVec3) {
	ref := mtrcfVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.92 {
		ref = mtrcfVec3{1, 0, 0}
	}
	u := mtrcfNormalizeVec(mtrcfCross(ref, dir))
	v := mtrcfNormalizeVec(mtrcfCross(dir, u))
	return u, v
}

func mtrcfNormalizeVec(v mtrcfVec3) mtrcfVec3 {
	nx, ny, nz := mtrcfNormalize3(v.x, v.y, v.z)
	return mtrcfVec3{nx, ny, nz}
}

func mtrcfNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtrcfTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mtrcfNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mtrcfHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mtrcfSRGBToLinear(float64(r) / 255.0),
		mtrcfSRGBToLinear(float64(g) / 255.0),
		mtrcfSRGBToLinear(float64(b) / 255.0),
	}
}

func mtrcfSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtrcfTintRGB(rgb [3]float64, scale float64) [3]float64 {
	var out [3]float64
	for i := range rgb {
		v := rgb[i] * scale
		if v > 1.0 {
			v = 1.0
		}
		if v < 0.0 {
			v = 0.0
		}
		out[i] = v
	}
	return out
}

func mtrcfVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mtrcfIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrcfCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// mtrcfRNG is a deterministic xorshift64* PRNG.
type mtrcfRNG struct {
	state uint64
}

func mtrcfNewRNG(seed int64) *mtrcfRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &mtrcfRNG{state: s}
}

func (r *mtrcfRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mtrcfRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func mtrcfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtractorfarm-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
