package meshpo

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mptwDefaultPreset = "studio"
	mptwDefaultScale  = 1.0
	mptwDefaultVessel = "vase"
	mptwDefaultStool  = true
	mptwDefaultFinish = "studio"
	mptwDefaultSeed   = int64(1)
)

var MeshpotterywheelCommand = &clikit.Command{
	Name:    "meshpotterywheel",
	Summary: "Generate procedural pottery wheel and ceramicist workshop GLBs (studio, kickwheel, japanese, workshop, tabletop, ancient)",
	Define:  mptwDefine,
}

type mptwOptions struct {
	Preset string
	Scale  float64
	Vessel string
	Stool  bool
	Finish string
	Seed   int64
}

type mptwReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Vessel    string     `json:"vessel"`
	Stool     bool       `json:"stool"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mptwResult struct {
	clikit.Result
	mptwReport
}

func mptwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		vessel  string
		stool   bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mptwDefaultPreset, "pottery wheel `style`: studio, kickwheel, japanese, workshop, tabletop, or ancient")
	fs.Float64Var(&scale, "scale", mptwDefaultScale, "uniform model `scale` multiplier (> 0)")
	fs.StringVar(&vessel, "vessel", mptwDefaultVessel, "wet clay `vessel` on the wheelhead: vase, bowl, amphora, teapot, or none")
	fs.BoolVar(&stool, "stool", mptwDefaultStool, "include potter's stool and water bucket accessories")
	fs.StringVar(&finish, "finish", mptwDefaultFinish, "wheel frame material `finish`: studio, oak, cedar, stone, or weathered")
	fs.Int64Var(&seed, "seed", mptwDefaultSeed, "deterministic PRNG `seed` for ceramic and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh potterywheel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh potterywheel needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "studio", "kickwheel", "japanese", "workshop", "tabletop", "ancient":
		default:
			return clikit.Usagef("-style must be studio, kickwheel, japanese, workshop, tabletop, or ancient, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		vessel = strings.ToLower(strings.TrimSpace(vessel))
		switch vessel {
		case "vase", "bowl", "amphora", "teapot", "none":
		default:
			return clikit.Usagef("-vessel must be vase, bowl, amphora, teapot, or none, got %q", vessel)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		switch finish {
		case "studio", "oak", "cedar", "stone", "weathered":
		default:
			return clikit.Usagef("-finish must be studio, oak, cedar, stone, or weathered, got %q", finish)
		}

		opts := mptwOptions{
			Preset: preset,
			Scale:  scale,
			Vessel: vessel,
			Stool:  stool,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mptwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mptwResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpotterywheel"},
			mptwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, vessel=%s, finish=%s, stool=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Vessel, rep.Finish, rep.Stool, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mptwMesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mptwMaterialSpec struct {
	id    string
	color [3]float64
	rough float32
	metal float32
	mesh  *mptwMesh
}

type mptwBuckets struct {
	frame     *mptwMesh
	metal     *mptwMesh
	clay      *mptwMesh
	pan       *mptwMesh
	accent    *mptwMesh
	greenware *mptwMesh
	wood      *mptwMesh
}

func mptwNewBuckets() *mptwBuckets {
	return &mptwBuckets{
		frame:     &mptwMesh{},
		metal:     &mptwMesh{},
		clay:      &mptwMesh{},
		pan:       &mptwMesh{},
		accent:    &mptwMesh{},
		greenware: &mptwMesh{},
		wood:      &mptwMesh{},
	}
}

func mptwAllMeshes(b *mptwBuckets) []*mptwMesh {
	return []*mptwMesh{b.frame, b.metal, b.clay, b.pan, b.accent, b.greenware, b.wood}
}

func mptwFrameMaterial(preset, finish string) ([3]float64, float32, float32) {
	// Resolve preset-appropriate default palette when finish is explicitly selected or matched.
	switch finish {
	case "oak":
		return mptwSRGB(0.49, 0.34, 0.20), 0.72, 0.0
	case "cedar":
		return mptwSRGB(0.58, 0.33, 0.21), 0.74, 0.0
	case "stone":
		return mptwSRGB(0.66, 0.63, 0.57), 0.86, 0.0
	case "weathered":
		return mptwSRGB(0.44, 0.41, 0.36), 0.84, 0.04
	default: // "studio"
		switch preset {
		case "kickwheel":
			return mptwSRGB(0.46, 0.32, 0.19), 0.75, 0.0
		case "japanese":
			return mptwSRGB(0.60, 0.36, 0.22), 0.72, 0.0
		case "ancient":
			return mptwSRGB(0.71, 0.65, 0.54), 0.88, 0.0
		default:
			// Enameled blue-gray powder-coated steel frame.
			return mptwSRGB(0.32, 0.44, 0.54), 0.38, 0.35
		}
	}
}

func mptwBuild(opts mptwOptions) (*scenemodel.Built, mptwReport, error) {
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mptwReport{}, fmt.Errorf("gen mesh potterywheel: invalid scale %v", opts.Scale)
	}

	rng := mptwNewRNG(opts.Seed)
	b := mptwNewBuckets()

	switch opts.Preset {
	case "studio":
		mptwBuildStudio(opts, rng, b)
	case "kickwheel":
		mptwBuildKickwheel(opts, rng, b)
	case "japanese":
		mptwBuildJapanese(opts, rng, b)
	case "workshop":
		mptwBuildWorkshop(opts, rng, b)
	case "tabletop":
		mptwBuildTabletop(opts, rng, b)
	case "ancient":
		mptwBuildAncient(opts, rng, b)
	default:
		return nil, mptwReport{}, fmt.Errorf("gen mesh potterywheel: unsupported style %q", opts.Preset)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	mptwGroundAndScale(mptwAllMeshes(b), opts.Scale)

	frameColor, frameRough, frameMetal := mptwFrameMaterial(opts.Preset, opts.Finish)
	metalColor := mptwSRGB(0.76, 0.79, 0.82)
	metalRough := float32(0.24)
	if opts.Preset == "kickwheel" || opts.Preset == "ancient" {
		metalColor = mptwSRGB(0.34, 0.33, 0.31)
		metalRough = 0.48
	}

	specs := []mptwMaterialSpec{
		{id: "wheel_frame", color: frameColor, rough: frameRough, metal: frameMetal, mesh: b.frame},
		{id: "wheelhead_metal", color: metalColor, rough: metalRough, metal: 0.88, mesh: b.metal},
		{id: "wet_clay", color: mptwSRGB(0.65, 0.32, 0.20), rough: 0.30, metal: 0.0, mesh: b.clay},
		{id: "splash_pan", color: mptwSRGB(0.84, 0.86, 0.88), rough: 0.45, metal: 0.0, mesh: b.pan},
		{id: "sponge_accent", color: mptwSRGB(0.80, 0.62, 0.27), rough: 0.80, metal: 0.0, mesh: b.accent},
		{id: "greenware_clay", color: mptwSRGB(0.73, 0.63, 0.54), rough: 0.88, metal: 0.0, mesh: b.greenware},
		{id: "workshop_wood", color: mptwSRGB(0.55, 0.39, 0.24), rough: 0.72, metal: 0.0, mesh: b.wood},
	}

	var parts []scenemodel.Part
	var matNames []string
	for _, s := range specs {
		if len(s.mesh.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name: s.id,
			BaseColor: math3d.Vec4{
				X: float32(s.color[0]),
				Y: float32(s.color[1]),
				Z: float32(s.color[2]),
				W: 1.0,
			},
			Roughness: s.rough,
			Metallic:  s.metal,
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
		matNames = append(matNames, s.id)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("potterywheel")
	if err := root.AddChild(node); err != nil {
		return nil, mptwReport{}, fmt.Errorf("gen mesh potterywheel: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"potterywheel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "potterywheel",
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

	rep := mptwReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Vessel:    opts.Vessel,
		Stool:     opts.Stool,
		Finish:    opts.Finish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mptwCleanVec3(bMin),
		BoundsMax: mptwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mptwWriteGLB(outPath string, opts mptwOptions) (mptwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mptwReport{}, errors.New("gen mesh potterywheel: output path is required")
	}

	built, rep, err := mptwBuild(opts)
	if err != nil {
		return mptwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mptwReport{}, fmt.Errorf("gen mesh potterywheel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mptwReport{}, fmt.Errorf("gen mesh potterywheel: mkdir: %w", err)
	}
	if err := mptwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mptwReport{}, fmt.Errorf("gen mesh potterywheel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mptwBuildElectricWheel builds a modern 3-legged electric studio pottery wheel centered at (ox, 0, oz).
// Returns the wheelhead top Y coordinate.
func mptwBuildElectricWheel(ox, oz float64, opts mptwOptions, rng *mptwRNG, b *mptwBuckets) float64 {
	deckY := 0.52
	deckThick := 0.065

	// Main rounded wheel deck (rear work-shelf extension + circular wheel basin housing).
	b.frame.addCylinder(ox, deckY-deckThick, oz, 0.25, 0.26, deckThick, 24, true, true)
	b.frame.addBox(ox, deckY-deckThick*0.5, oz-0.23, 0.46, deckThick, 0.28)
	// Raised tool-tray lip around rear deck shelf.
	b.frame.addBox(ox, deckY+0.012, oz-0.365, 0.46, 0.024, 0.016)
	b.frame.addBox(ox-0.222, deckY+0.012, oz-0.23, 0.016, 0.024, 0.26)
	b.frame.addBox(ox+0.222, deckY+0.012, oz-0.23, 0.016, 0.024, 0.26)

	// Underslung electric drive motor belly + pulley housing + cooling fins.
	b.frame.addBox(ox, deckY-deckThick-0.065, oz-0.10, 0.28, 0.13, 0.34)
	b.metal.addCylinder(ox, deckY-deckThick-0.14, oz-0.22, 0.065, 0.065, 0.09, 16, true, true)
	for i := 0; i < 4; i++ {
		zFin := oz - 0.14 - float64(i)*0.032
		b.metal.addBox(ox, deckY-deckThick-0.065, zFin, 0.295, 0.08, 0.008)
	}

	// Three splayed tubular steel legs with rubber leveling feet.
	legs := [][4]float64{
		{ox - 0.20, oz + 0.16, ox - 0.28, oz + 0.24}, // front-left
		{ox + 0.20, oz + 0.16, ox + 0.28, oz + 0.24}, // front-right
		{ox, oz - 0.31, ox, oz - 0.40},               // rear-center
	}
	for _, lg := range legs {
		mptwAddStrut(b.frame, lg[0], deckY-deckThick, lg[1], lg[2], 0.025, lg[3], 0.022, 12)
		b.accent.addCylinder(lg[2], 0.0, lg[3], 0.030, 0.024, 0.028, 12, true, true)
	}
	// Triangular lower brace struts connecting legs for stability.
	mptwAddStrut(b.frame, ox-0.255, 0.18, oz+0.215, ox+0.255, 0.18, oz+0.215, 0.011, 8)
	mptwAddStrut(b.frame, ox-0.255, 0.18, oz+0.215, ox, 0.18, oz-0.37, 0.011, 8)
	mptwAddStrut(b.frame, ox+0.255, 0.18, oz+0.215, ox, 0.18, oz-0.37, 0.011, 8)

	// Removable circular 2-piece molded splash pan.
	panProfile := [][2]float64{
		{0.04, 0.0},
		{0.23, 0.0},
		{0.255, 0.03},
		{0.265, 0.115},
		{0.255, 0.125},
		{0.242, 0.115},
		{0.235, 0.028},
		{0.05, 0.018},
	}
	b.pan.addLathe(ox, deckY, oz, panProfile, 28)
	// Splash pan split-seam tabs on left and right.
	b.pan.addBox(ox-0.265, deckY+0.06, oz, 0.018, 0.09, 0.022)
	b.pan.addBox(ox+0.265, deckY+0.06, oz, 0.018, 0.09, 0.022)

	// Central steel drive spindle and machined aluminum wheelhead.
	b.metal.addCylinder(ox, deckY, oz, 0.022, 0.022, 0.075, 14, false, true)
	headY := deckY + 0.075
	headProfile := [][2]float64{
		{0.0, 0.0},
		{0.155, 0.0},
		{0.165, 0.008},
		{0.165, 0.024},
		{0.160, 0.028},
		{0.0, 0.028},
	}
	b.metal.addLathe(ox, headY, oz, headProfile, 28)
	wheelTopY := headY + 0.028
	// Concentric bat pins and groove rim on wheelhead.
	b.metal.addCylinder(ox-0.11, wheelTopY, oz, 0.004, 0.004, 0.008, 8, false, true)
	b.metal.addCylinder(ox+0.11, wheelTopY, oz, 0.004, 0.004, 0.008, 8, false, true)
	b.metal.addTorus(ox, wheelTopY+0.001, oz, 0.12, 0.0025, 24, 6)

	// Cast-aluminum foot speed-control pedal on the right side.
	px, pz := ox+0.36, oz+0.12
	b.metal.addBox(px, 0.018, pz, 0.12, 0.036, 0.25)
	// Tilted foot treadle plate.
	mptwAddTiltedBox(b.metal, px, 0.072, pz, 0.105, 0.016, 0.23, -0.22, 0, 0)
	mptwAddTiltedBox(b.accent, px, 0.081, pz, 0.090, 0.006, 0.19, -0.22, 0, 0)
	// Pedal power/control cable linking pedal to motor housing.
	mptwAddStrut(b.accent, px-0.05, 0.022, pz-0.10, ox+0.12, 0.022, oz-0.14, 0.006, 6)
	mptwAddStrut(b.accent, ox+0.12, 0.022, oz-0.14, ox+0.11, deckY-deckThick-0.08, oz-0.14, 0.006, 6)

	// Rear shelf tools: wooden kidney rib and damp natural sponge.
	b.wood.addBox(ox-0.11, deckY+0.007, oz-0.25, 0.085, 0.010, 0.048)
	b.accent.addSphere(ox+0.12, deckY+0.028, oz-0.24, 0.042, 0.028, 0.036, 12, 8)

	// Wet clay vessel in progress on the wheelhead.
	mptwAddVessel(b.clay, ox, wheelTopY, oz, opts.Vessel, 1.0, rng)

	return wheelTopY
}

// mptwBuildStudio builds a modern 3-legged electric studio pottery wheel with optional stool & water bucket.
func mptwBuildStudio(opts mptwOptions, rng *mptwRNG, b *mptwBuckets) {
	mptwBuildElectricWheel(0, 0, opts, rng, b)
	if opts.Stool {
		mptwAddPotterStool(b.wood, b.accent, 0.0, 0.56, 0.45)
		mptwAddWaterBucket(b.pan, b.accent, b.wood, -0.44, 0.14, 1.0)
	}
}

// mptwBuildKickwheel builds a traditional medieval/rustic timber-framed potter's kick-wheel
// with heavy lower stone momentum flywheel, forged iron shaft, and integrated bench seat.
func mptwBuildKickwheel(opts mptwOptions, rng *mptwRNG, b *mptwBuckets) {
	tableY := 0.78

	// Four stout vertical timber posts + rear bench posts.
	postCoords := [][2]float64{
		{-0.34, -0.32},
		{0.34, -0.32},
		{-0.34, 0.30},
		{0.34, 0.30},
	}
	for _, p := range postCoords {
		b.frame.addBox(p[0], tableY*0.5, p[1], 0.075, tableY, 0.075)
	}
	// Rear integrated bench support posts.
	b.frame.addBox(-0.28, 0.28, 0.76, 0.07, 0.56, 0.07)
	b.frame.addBox(0.28, 0.28, 0.76, 0.07, 0.56, 0.07)

	// Lower floor sill rails and thrust-bearing crossbeam.
	b.frame.addBox(0, 0.04, -0.32, 0.76, 0.08, 0.075)
	b.frame.addBox(0, 0.04, 0.30, 0.76, 0.08, 0.075)
	b.frame.addBox(-0.34, 0.04, 0.22, 0.075, 0.08, 1.15)
	b.frame.addBox(0.34, 0.04, 0.22, 0.075, 0.08, 1.15)
	b.frame.addBox(0, 0.045, 0.0, 0.68, 0.09, 0.12) // center thrust beam

	// Upper horizontal apron rails + diagonal knee braces.
	b.frame.addBox(0, tableY-0.06, -0.32, 0.74, 0.09, 0.06)
	b.frame.addBox(-0.34, tableY-0.06, -0.01, 0.06, 0.09, 0.68)
	b.frame.addBox(0.34, tableY-0.06, -0.01, 0.06, 0.09, 0.68)
	mptwAddStrut(b.frame, -0.34, 0.45, -0.32, -0.14, tableY-0.06, -0.32, 0.025, 6)
	mptwAddStrut(b.frame, 0.34, 0.45, -0.32, 0.14, tableY-0.06, -0.32, 0.025, 6)

	// Wrap-around wooden work table tray with raised rim.
	b.wood.addBox(0, tableY+0.018, -0.18, 0.80, 0.036, 0.42)
	b.wood.addBox(-0.32, tableY+0.018, 0.16, 0.16, 0.036, 0.34)
	b.wood.addBox(0.32, tableY+0.018, 0.16, 0.16, 0.036, 0.34)
	// Raised tray lip along back and sides.
	b.wood.addBox(0, tableY+0.055, -0.38, 0.80, 0.05, 0.022)
	b.wood.addBox(-0.39, tableY+0.055, -0.04, 0.022, 0.05, 0.70)
	b.wood.addBox(0.39, tableY+0.055, -0.04, 0.022, 0.05, 0.70)

	// Massive lower stone/concrete momentum flywheel with iron hoop band.
	flyY := 0.16
	flyH := 0.11
	b.greenware.addCylinder(0, flyY, 0, 0.37, 0.365, flyH, 32, true, true)
	b.metal.addTorus(0, flyY+flyH*0.5, 0, 0.372, 0.014, 32, 8)
	b.metal.addCylinder(0, flyY+flyH, 0, 0.065, 0.055, 0.035, 16, false, true)

	// Forged iron central vertical shaft + thrust bearing + top bearing collar.
	b.metal.addCylinder(0, 0.08, 0, 0.055, 0.055, 0.04, 14, true, true)
	b.metal.addCylinder(0, 0.09, 0, 0.024, 0.024, tableY-0.06, 16, false, true)
	b.metal.addCylinder(0, tableY-0.02, 0, 0.058, 0.052, 0.045, 16, true, true)

	// Heavy cast-iron/wooden wheelhead disc.
	wheelY := tableY + 0.04
	b.metal.addCylinder(0, wheelY, 0, 0.165, 0.17, 0.032, 28, true, true)
	wheelTopY := wheelY + 0.032

	// Integrated angled wooden bench seat + footrest rail.
	b.frame.addBox(0, 0.42, 0.56, 0.62, 0.05, 0.05)
	b.wood.addBox(0, 0.57, 0.72, 0.54, 0.042, 0.26)
	// Footrest bar for non-kicking foot.
	b.wood.addBox(-0.22, 0.22, 0.46, 0.24, 0.035, 0.05)

	// Wet clay vessel on wheelhead + spare clay lump and wooden rib on work tray.
	mptwAddVessel(b.clay, 0, wheelTopY, 0, opts.Vessel, 1.05, rng)
	b.clay.addSphere(-0.26, tableY+0.068, -0.24, 0.055, 0.048, 0.052, 12, 8)
	b.wood.addBox(0.24, tableY+0.042, -0.24, 0.09, 0.010, 0.045)

	if opts.Stool {
		mptwAddWaterBucket(b.pan, b.accent, b.wood, 0.54, 0.10, 1.0)
	}
}

// mptwBuildJapanese builds a traditional low floor-level cedar rokuro hand-spun pottery wheel
// with wooden throwing stick and drying board of tea bowls.
func mptwBuildJapanese(opts mptwOptions, rng *mptwRNG, b *mptwBuckets) {
	// Low square cedar base plinth with pegged corner feet.
	b.frame.addBox(0, 0.035, 0, 0.56, 0.07, 0.56)
	for _, sx := range []float64{-0.23, 0.23} {
		for _, sz := range []float64{-0.23, 0.23} {
			b.wood.addBox(sx, 0.015, sz, 0.09, 0.03, 0.09)
		}
	}

	// Central iron pivot pin and bearing sleeve.
	b.metal.addCylinder(0, 0.07, 0, 0.045, 0.038, 0.055, 16, true, true)
	b.metal.addCylinder(0, 0.07, 0, 0.018, 0.018, 0.14, 14, false, true)

	// Thick hand-turned cedar rokuro flywheel / throwing disc.
	wheelY := 0.125
	wheelProfile := [][2]float64{
		{0.02, 0.0},
		{0.22, 0.0},
		{0.255, 0.025},
		{0.26, 0.085},
		{0.245, 0.105},
		{0.0, 0.105},
	}
	b.frame.addLathe(0, wheelY, 0, wheelProfile, 32)
	wheelTopY := wheelY + 0.105
	// Concentric turning rings and throwing-stick notch holes on outer rim.
	b.wood.addTorus(0, wheelTopY+0.001, 0, 0.19, 0.003, 28, 6)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		nx := math.Cos(ang) * 0.215
		nz := math.Sin(ang) * 0.215
		b.metal.addCylinder(nx, wheelTopY-0.01, nz, 0.012, 0.012, 0.014, 10, false, true)
	}

	// Wooden throwing stick (rokuro-bo) resting diagonally beside the wheel.
	mptwAddStrut(b.wood, -0.34, 0.015, 0.18, -0.18, 0.19, -0.26, 0.012, 10)

	// Wet clay vessel on the rokuro wheelhead.
	mptwAddVessel(b.clay, 0, wheelTopY, 0, opts.Vessel, 0.90, rng)

	// Long wooden ware-drying board (ita) on two cleats stocked with drying greenware chawan tea bowls.
	boardX := 0.58
	b.wood.addBox(boardX, 0.018, -0.28, 0.22, 0.036, 0.04)
	b.wood.addBox(boardX, 0.018, 0.28, 0.22, 0.036, 0.04)
	b.wood.addBox(boardX, 0.046, 0.0, 0.24, 0.020, 0.78)
	for i := 0; i < 4; i++ {
		bz := -0.27 + float64(i)*0.18
		bx := boardX + (rng.float64()-0.5)*0.025
		bScale := 0.56 + rng.float64()*0.10
		mptwAddVessel(b.greenware, bx, 0.056, bz, "bowl", bScale, rng)
	}

	if opts.Stool {
		// Low cedar kneeling bench and wooden water bowl with sponge.
		b.wood.addBox(0.0, 0.11, 0.48, 0.42, 0.032, 0.20)
		b.wood.addBox(-0.16, 0.055, 0.48, 0.035, 0.11, 0.18)
		b.wood.addBox(0.16, 0.055, 0.48, 0.035, 0.11, 0.18)
		mptwAddWaterBucket(b.pan, b.accent, b.wood, -0.44, 0.05, 0.72)
	}
}

// mptwBuildWorkshop builds a studio pottery wheel paired with a 3-tier wooden ware-drying rack
// stocked with greenware bowls, amphorae, and vases.
func mptwBuildWorkshop(opts mptwOptions, rng *mptwRNG, b *mptwBuckets) {
	// Electric studio wheel on the left.
	mptwBuildElectricWheel(-0.46, 0.0, opts, rng, b)

	// 3-tier wooden ware-drying rack on the right.
	rx, rz := 0.56, -0.10
	rackW := 0.78
	rackD := 0.36
	rackH := 1.42
	postW := 0.042

	// Four vertical rack uprights.
	for _, sx := range []float64{-rackW * 0.5, rackW * 0.5} {
		for _, sz := range []float64{-rackD * 0.5, rackD * 0.5} {
			b.wood.addBox(rx+sx, rackH*0.5, rz+sz, postW, rackH, postW)
		}
	}
	// Back diagonal cross-braces for rigidity.
	mptwAddStrut(b.wood, rx-rackW*0.5, 0.14, rz-rackD*0.5, rx+rackW*0.5, rackH-0.12, rz-rackD*0.5, 0.012, 6)
	mptwAddStrut(b.wood, rx+rackW*0.5, 0.14, rz-rackD*0.5, rx-rackW*0.5, rackH-0.12, rz-rackD*0.5, 0.012, 6)

	// Three slatted ware shelves + stocked greenware pottery.
	shelfHeights := []float64{0.34, 0.80, 1.24}
	shelfVessels := [][]string{
		{"bowl", "bowl", "bowl"},
		{"amphora", "vase", "amphora"},
		{"vase", "teapot", "vase"},
	}
	for sIdx, sy := range shelfHeights {
		// Front & rear shelf ledger rails.
		b.wood.addBox(rx, sy-0.016, rz-rackD*0.5, rackW, 0.032, 0.024)
		b.wood.addBox(rx, sy-0.016, rz+rackD*0.5, rackW, 0.032, 0.024)
		// 4 wooden slats across depth.
		for k := 0; k < 4; k++ {
			slatZ := rz - rackD*0.36 + float64(k)*(rackD*0.72/3.0)
			b.wood.addBox(rx, sy+0.009, slatZ, rackW-0.02, 0.018, 0.068)
		}
		// Place 3 drying greenware vessels per shelf.
		for pIdx, vKind := range shelfVessels[sIdx] {
			px := rx - 0.24 + float64(pIdx)*0.24 + (rng.float64()-0.5)*0.025
			pz := rz + (rng.float64()-0.5)*0.03
			vScale := 0.68 + rng.float64()*0.14
			mptwAddVessel(b.greenware, px, sy+0.018, pz, vKind, vScale, rng)
		}
	}

	if opts.Stool {
		mptwAddPotterStool(b.wood, b.accent, -0.46, 0.56, 0.45)
		mptwAddWaterBucket(b.pan, b.accent, b.wood, -0.90, 0.16, 1.0)
	}
}

// mptwBuildTabletop builds a compact portable electric mini pottery wheel on a wooden workbench tray.
func mptwBuildTabletop(opts mptwOptions, rng *mptwRNG, b *mptwBuckets) {
	trayW := 0.62
	trayD := 0.46
	trayH := 0.024

	// Wooden workbench tray base + perimeter rim + metal side handles.
	b.wood.addBox(0, trayH*0.5, 0, trayW, trayH, trayD)
	b.wood.addBox(0, trayH+0.014, -trayD*0.5+0.01, trayW, 0.028, 0.02)
	b.wood.addBox(0, trayH+0.014, trayD*0.5-0.01, trayW, 0.028, 0.02)
	b.wood.addBox(-trayW*0.5+0.01, trayH+0.014, 0, 0.02, 0.028, trayD)
	b.wood.addBox(trayW*0.5-0.01, trayH+0.014, 0, 0.02, 0.028, trayD)
	b.metal.addBox(-trayW*0.5-0.012, trayH+0.014, 0, 0.016, 0.012, 0.10)
	b.metal.addBox(trayW*0.5+0.012, trayH+0.014, 0, 0.016, 0.012, 0.10)

	// Compact portable electric wheel chassis on rubber feet.
	wx, wz := -0.08, 0.0
	baseY := trayH + 0.012
	for _, fx := range []float64{-0.10, 0.10} {
		for _, fz := range []float64{-0.10, 0.10} {
			b.accent.addCylinder(wx+fx, trayH, wz+fz, 0.014, 0.012, 0.012, 10, true, true)
		}
	}
	b.frame.addBox(wx, baseY+0.055, wz, 0.28, 0.11, 0.28)
	// Front angled control panel with rotary speed knob and rocker switch.
	b.metal.addCylinder(wx+0.06, baseY+0.055, wz+0.145, 0.018, 0.015, 0.016, 14, true, true)
	b.accent.addBox(wx-0.06, baseY+0.055, wz+0.145, 0.026, 0.016, 0.014)

	// Mini circular splash pan & aluminum wheelhead.
	panY := baseY + 0.11
	miniPan := [][2]float64{
		{0.025, 0.0},
		{0.118, 0.0},
		{0.132, 0.018},
		{0.135, 0.058},
		{0.125, 0.062},
		{0.120, 0.018},
		{0.030, 0.010},
	}
	b.pan.addLathe(wx, panY, wz, miniPan, 24)
	b.metal.addCylinder(wx, panY, wz, 0.012, 0.012, 0.036, 12, false, true)
	headY := panY + 0.036
	b.metal.addCylinder(wx, headY, wz, 0.095, 0.098, 0.016, 24, true, true)
	wheelTopY := headY + 0.016

	// Miniature clay vessel on the tabletop wheelhead.
	mptwAddVessel(b.clay, wx, wheelTopY, wz, opts.Vessel, 0.62, rng)

	// Small water cup, sponge, and wooden rib tools on right side of tray.
	mptwAddWaterBucket(b.pan, b.accent, b.wood, 0.19, -0.08, 0.44)
	b.wood.addBox(0.19, trayH+0.005, 0.12, 0.075, 0.008, 0.036)
	b.accent.addSphere(0.18, trayH+0.018, 0.04, 0.030, 0.020, 0.026, 10, 8)

	if opts.Stool {
		// Secondary wedging clay block and extra drying pot beside the tray.
		b.greenware.addBox(0.42, 0.045, 0.05, 0.11, 0.09, 0.11)
		mptwAddVessel(b.greenware, 0.42, 0.0, -0.14, "bowl", 0.55, rng)
	}
}

// mptwBuildAncient builds an archaeological Mediterranean carved stone turntable potter's wheel
// on a stepped masonry plinth with clay amphorae and stone water basin.
func mptwBuildAncient(opts mptwOptions, rng *mptwRNG, b *mptwBuckets) {
	// Stepped carved stone masonry plinth.
	b.frame.addCylinder(0, 0.0, 0, 0.42, 0.40, 0.10, 8, true, true)
	b.frame.addCylinder(0, 0.10, 0, 0.34, 0.31, 0.36, 8, true, true)
	b.frame.addCylinder(0, 0.46, 0, 0.36, 0.35, 0.06, 8, true, true)

	// Bronze/iron central pivot pin rising from stone socket.
	b.metal.addCylinder(0, 0.52, 0, 0.036, 0.030, 0.06, 14, true, true)

	// Heavy carved stone turntable wheelhead disc with relief groove.
	wheelY := 0.55
	stoneWheel := [][2]float64{
		{0.03, 0.0},
		{0.25, 0.0},
		{0.28, 0.022},
		{0.285, 0.072},
		{0.270, 0.090},
		{0.0, 0.090},
	}
	b.frame.addLathe(0, wheelY, 0, stoneWheel, 28)
	wheelTopY := wheelY + 0.090

	// Wet clay vessel on stone turntable (amphora or user-selected vessel).
	mptwAddVessel(b.clay, 0, wheelTopY, 0, opts.Vessel, 1.05, rng)

	// Carved stone water basin with natural sea sponge on the left.
	basinProfile := [][2]float64{
		{0.0, 0.0},
		{0.12, 0.0},
		{0.15, 0.09},
		{0.145, 0.13},
		{0.122, 0.13},
		{0.115, 0.035},
		{0.0, 0.032},
	}
	b.frame.addLathe(-0.54, 0.0, 0.14, basinProfile, 18)
	b.accent.addSphere(-0.52, 0.135, 0.16, 0.042, 0.030, 0.036, 12, 8)

	// Pair of drying Mediterranean terracotta amphorae beside the plinth.
	mptwAddVessel(b.greenware, 0.52, 0.0, -0.18, "amphora", 0.92+rng.float64()*0.10, rng)
	mptwAddVessel(b.greenware, 0.58, 0.0, 0.18, "vase", 0.78+rng.float64()*0.10, rng)

	if opts.Stool {
		// Carved stone potter's block seat in front of the wheel.
		b.frame.addBox(0.0, 0.19, 0.62, 0.36, 0.38, 0.28)
		b.wood.addBox(0.0, 0.39, 0.62, 0.34, 0.022, 0.26)
	}
}

// mptwAddVessel generates a lathe-turned ceramic vessel on (cx, y0, cz).
func mptwAddVessel(m *mptwMesh, cx, y0, cz float64, kind string, scale float64, rng *mptwRNG) {
	if kind == "none" || scale <= 0 {
		return
	}
	// Subtle deterministic organic throwing variation.
	wobble := 1.0 + (rng.float64()-0.5)*0.06
	sR := scale * wobble
	sH := scale

	switch kind {
	case "vase":
		prof := [][2]float64{
			{0.0, 0.0},
			{0.052 * sR, 0.0},
			{0.056 * sR, 0.015 * sH},
			{0.092 * sR, 0.095 * sH},
			{0.088 * sR, 0.165 * sH},
			{0.048 * sR, 0.220 * sH},
			{0.062 * sR, 0.260 * sH},
			{0.065 * sR, 0.272 * sH},
			{0.053 * sR, 0.272 * sH},
			{0.040 * sR, 0.215 * sH},
			{0.068 * sR, 0.130 * sH},
			{0.0, 0.025 * sH},
		}
		m.addLathe(cx, y0, cz, prof, 24)

	case "bowl":
		prof := [][2]float64{
			{0.0, 0.0},
			{0.055 * sR, 0.0},
			{0.060 * sR, 0.016 * sH},
			{0.105 * sR, 0.052 * sH},
			{0.125 * sR, 0.105 * sH},
			{0.128 * sR, 0.118 * sH},
			{0.116 * sR, 0.118 * sH},
			{0.095 * sR, 0.058 * sH},
			{0.045 * sR, 0.022 * sH},
			{0.0, 0.018 * sH},
		}
		m.addLathe(cx, y0, cz, prof, 24)

	case "amphora":
		prof := [][2]float64{
			{0.0, 0.0},
			{0.036 * sR, 0.0},
			{0.045 * sR, 0.030 * sH},
			{0.098 * sR, 0.145 * sH},
			{0.102 * sR, 0.205 * sH},
			{0.044 * sR, 0.255 * sH},
			{0.042 * sR, 0.305 * sH},
			{0.058 * sR, 0.320 * sH},
			{0.054 * sR, 0.328 * sH},
			{0.034 * sR, 0.312 * sH},
			{0.034 * sR, 0.245 * sH},
			{0.0, 0.035 * sH},
		}
		m.addLathe(cx, y0, cz, prof, 24)
		// Twin arched amphora loop handles on -X and +X.
		for _, side := range []float64{-1, 1} {
			mptwAddCurvedHandle(m, cx, y0, cz, side, 0.092*sR, 0.195*sH, 0.0365*sR, 0.295*sH, 0.125*sR, 0.265*sH, 0.010*sR)
		}

	case "teapot":
		prof := [][2]float64{
			{0.0, 0.0},
			{0.055 * sR, 0.0},
			{0.098 * sR, 0.055 * sH},
			{0.102 * sR, 0.105 * sH},
			{0.072 * sR, 0.148 * sH},
			{0.052 * sR, 0.155 * sH},
			{0.050 * sR, 0.168 * sH},
			{0.020 * sR, 0.180 * sH},
			{0.015 * sR, 0.195 * sH},
			{0.0, 0.198 * sH},
		}
		m.addLathe(cx, y0, cz, prof, 24)
		// Pouring spout on +X side.
		mptwAddStrut(m, cx+0.088*sR, y0+0.085*sH, cz, cx+0.155*sR, y0+0.152*sH, cz, 0.015*sR, 10)
		// Loop handle on -X side.
		mptwAddCurvedHandle(m, cx, y0, cz, -1, 0.092*sR, 0.065*sH, 0.066*sR, 0.128*sH, 0.148*sR, 0.112*sH, 0.011*sR)
	}
}

// mptwAddCurvedHandle builds a curved ceramic handle along a quadratic Bezier curve.
func mptwAddCurvedHandle(m *mptwMesh, cx, y0, cz, side, r0, h0, r1, h1, rMid, hMid, tubeR float64) {
	const steps = 6
	pts := make([]propkit.Vec, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1.0 - t
		px := cx + side*(u*u*r0+2*u*t*rMid+t*t*r1)
		py := y0 + (u*u*h0 + 2*u*t*hMid + t*t*h1)
		pts = append(pts, propkit.Vec{px, py, cz})
	}
	propkit.Handle(pts, 2, 8, tubeR, tubeR, 0.4).AppendTo(&m.positions, &m.normals, &m.uvs, &m.indices)
}

// mptwAddPotterStool builds a classic 3-legged round wooden potter's stool at (cx, 0, cz).
func mptwAddPotterStool(wood, accent *mptwMesh, cx, cz, seatH float64) {
	// Round seat top.
	wood.addCylinder(cx, seatH-0.032, cz, 0.165, 0.170, 0.032, 22, true, true)
	// Three splayed wooden legs + triangular footrest rungs.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		tx := cx + math.Cos(ang)*0.11
		tz := cz + math.Sin(ang)*0.11
		bx := cx + math.Cos(ang)*0.175
		bz := cz + math.Sin(ang)*0.175
		mptwAddStrut(wood, tx, seatH-0.032, tz, bx, 0.014, bz, 0.018, 10)
		accent.addCylinder(bx, 0.0, bz, 0.020, 0.018, 0.016, 10, true, true)

		// Connecting rung to next leg.
		ang2 := float64((i+1)%3)*2.0*math.Pi/3.0 + math.Pi/6.0
		r1x := cx + math.Cos(ang)*0.150
		r1z := cz + math.Sin(ang)*0.150
		r2x := cx + math.Cos(ang2)*0.150
		r2z := cz + math.Sin(ang2)*0.150
		mptwAddStrut(wood, r1x, seatH*0.36, r1z, r2x, seatH*0.36, r2z, 0.011, 8)
	}
}

// mptwAddWaterBucket builds a potter's water bucket with hollow interior, rim, sponge, and wooden rib.
func mptwAddWaterBucket(pan, accent, wood *mptwMesh, cx, cz, scale float64) {
	s := scale
	bucketProf := [][2]float64{
		{0.0, 0.0},
		{0.105 * s, 0.0},
		{0.132 * s, 0.245 * s},
		{0.140 * s, 0.255 * s},
		{0.125 * s, 0.258 * s},
		{0.120 * s, 0.245 * s},
		{0.098 * s, 0.020 * s},
		{0.0, 0.018 * s},
	}
	pan.addLathe(cx, 0.0, cz, bucketProf, 20)
	// Sponge perched on the bucket rim + wooden rib resting across the edge.
	accent.addSphere(cx+0.115*s, 0.265*s, cz, 0.044*s, 0.028*s, 0.036*s, 12, 8)
	mptwAddStrut(wood, cx-0.11*s, 0.265*s, cz-0.04*s, cx+0.02*s, 0.265*s, cz+0.10*s, 0.008*s, 6)
}

func mptwGroundAndScale(meshes []*mptwMesh, scale float64) {
	minY := math.Inf(1)
	for _, m := range meshes {
		for _, v := range m.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	s := float32(scale)
	offY := float32(minY)
	for _, m := range meshes {
		for i := range m.positions {
			m.positions[i].X *= s
			m.positions[i].Y = (m.positions[i].Y - offY) * s
			m.positions[i].Z *= s
		}
	}
}

func (m *mptwMesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mptwMesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mptwMesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

// addBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (m *mptwMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z face
	m.addQuad(
		m.addVertex(x0, y0, z1, 0, 0, 1, 0, 0),
		m.addVertex(x1, y0, z1, 0, 0, 1, sx, 0),
		m.addVertex(x1, y1, z1, 0, 0, 1, sx, sy),
		m.addVertex(x0, y1, z1, 0, 0, 1, 0, sy),
	)
	// -Z face
	m.addQuad(
		m.addVertex(x1, y0, z0, 0, 0, -1, 0, 0),
		m.addVertex(x0, y0, z0, 0, 0, -1, sx, 0),
		m.addVertex(x0, y1, z0, 0, 0, -1, sx, sy),
		m.addVertex(x1, y1, z0, 0, 0, -1, 0, sy),
	)
	// +X face
	m.addQuad(
		m.addVertex(x1, y0, z1, 1, 0, 0, 0, 0),
		m.addVertex(x1, y0, z0, 1, 0, 0, sz, 0),
		m.addVertex(x1, y1, z0, 1, 0, 0, sz, sy),
		m.addVertex(x1, y1, z1, 1, 0, 0, 0, sy),
	)
	// -X face
	m.addQuad(
		m.addVertex(x0, y0, z0, -1, 0, 0, 0, 0),
		m.addVertex(x0, y0, z1, -1, 0, 0, sz, 0),
		m.addVertex(x0, y1, z1, -1, 0, 0, sz, sy),
		m.addVertex(x0, y1, z0, -1, 0, 0, 0, sy),
	)
	// +Y face
	m.addQuad(
		m.addVertex(x0, y1, z1, 0, 1, 0, 0, 0),
		m.addVertex(x1, y1, z1, 0, 1, 0, sx, 0),
		m.addVertex(x1, y1, z0, 0, 1, 0, sx, sz),
		m.addVertex(x0, y1, z0, 0, 1, 0, 0, sz),
	)
	// -Y face
	m.addQuad(
		m.addVertex(x0, y0, z0, 0, -1, 0, 0, 0),
		m.addVertex(x1, y0, z0, 0, -1, 0, sx, 0),
		m.addVertex(x1, y0, z1, 0, -1, 0, sx, sz),
		m.addVertex(x0, y0, z1, 0, -1, 0, 0, sz),
	)
}

// mptwAddTiltedBox appends a box rotated by Euler angles (rx, ry, rz) in radians.
func mptwAddTiltedBox(m *mptwMesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	baseVert := len(m.positions)
	m.addBox(0, 0, 0, sx, sy, sz)
	cX, sX := math.Cos(rx), math.Sin(rx)
	cY, sY := math.Cos(ry), math.Sin(ry)
	cZ, sZ := math.Cos(rz), math.Sin(rz)

	rot := func(x, y, z float64) (float64, float64, float64) {
		// Rx
		y1 := y*cX - z*sX
		z1 := y*sX + z*cX
		// Ry
		x2 := x*cY + z1*sY
		z2 := -x*sY + z1*cY
		// Rz
		x3 := x2*cZ - y1*sZ
		y3 := x2*sZ + y1*cZ
		return x3, y3, z2
	}

	for i := baseVert; i < len(m.positions); i++ {
		p := m.positions[i]
		px, py, pz := rot(float64(p.X), float64(p.Y), float64(p.Z))
		m.positions[i] = math3d.Vec3{X: float32(px + cx), Y: float32(py + cy), Z: float32(pz + cz)}
		n := m.normals[i]
		nx, ny, nz := rot(float64(n.X), float64(n.Y), float64(n.Z))
		nx, ny, nz = mptwNormalize3(nx, ny, nz)
		m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

// addCylinder appends a vertical cylinder/frustum from y0 to y0+height.
func (m *mptwMesh) addCylinder(cx, y0, cz, rBottom, rTop, height float64, segs int, capBottom, capTop bool) {
	if segs < 3 || height <= 0 {
		return
	}
	y1 := y0 + height
	slopeY := (rBottom - rTop) / height
	nLen := math.Hypot(1.0, slopeY)
	nr := 1.0 / nLen
	ny := slopeY / nLen

	ringStart := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.addVertex(cx+ca*rBottom, y0, cz+sa*rBottom, ca*nr, ny, sa*nr, u, 0)
		m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, ca*nr, ny, sa*nr, u, 1)
	}
	for i := 0; i < segs; i++ {
		b0 := ringStart + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.addQuad(b0, t0, t1, b1)
	}

	if capTop && rTop > 1e-6 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		capStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, capStart+uint32(i+1), capStart+uint32(i))
		}
	}

	if capBottom && rBottom > 1e-6 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		capStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			m.addVertex(cx+ca*rBottom, y0, cz+sa*rBottom, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(center, capStart+uint32(i), capStart+uint32(i+1))
		}
	}
}

// mptwAddStrut appends a cylindrical strut between two 3D points.
func mptwAddStrut(m *mptwMesh, x0, y0, z0, x1, y1, z1, radius float64, segs int) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius <= 0 || segs < 3 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length

	// Choose an orthogonal basis (rx, ry, rz) and (bx, by, bz).
	ax, ay, az := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.95 {
		ax, ay, az = 1.0, 0.0, 0.0
	}
	rx, ry, rz := mptwNormalize3(ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux)
	bx, by, bz := mptwNormalize3(uy*rz-uz*ry, uz*rx-ux*rz, ux*ry-uy*rx)

	ringStart := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := rx*ca + bx*sa
		ny := ry*ca + by*sa
		nz := rz*ca + bz*sa
		m.addVertex(x0+nx*radius, y0+ny*radius, z0+nz*radius, nx, ny, nz, u, 0)
		m.addVertex(x1+nx*radius, y1+ny*radius, z1+nz*radius, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		b0 := ringStart + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.addQuad(b0, b1, t1, t0)
	}
}

// addLathe revolves a 2D (radius, y) profile around the vertical axis at (cx, y0, cz).
func (m *mptwMesh) addLathe(cx, y0, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	nPts := len(profile)
	profN := make([][2]float64, nPts)
	for i := 0; i < nPts; i++ {
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == nPts-1 {
			dr = profile[i][0] - profile[i-1][0]
			dy = profile[i][1] - profile[i-1][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal for CCW profile going up on right side is (dy, -dr).
		l := math.Hypot(dy, -dr)
		if l < 1e-9 {
			profN[i] = [2]float64{1, 0}
		} else {
			profN[i] = [2]float64{dy / l, -dr / l}
		}
	}

	baseIdx := uint32(len(m.positions))
	stride := uint32(segs + 1)
	for pIdx, pt := range profile {
		r := pt[0]
		py := y0 + pt[1]
		v := float64(pIdx) / float64(nPts-1)
		nr, ny := profN[pIdx][0], profN[pIdx][1]
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, nny, nz := mptwNormalize3(ca*nr, ny, sa*nr)
			m.addVertex(cx+ca*r, py, cz+sa*r, nx, nny, nz, u, v)
		}
	}
	for pIdx := 0; pIdx < nPts-1; pIdx++ {
		row0 := baseIdx + uint32(pIdx)*stride
		row1 := row0 + stride
		r0 := profile[pIdx][0]
		r1 := profile[pIdx+1][0]
		if r0 < 1e-6 && r1 < 1e-6 {
			continue
		}
		for s := 0; s < segs; s++ {
			i00 := row0 + uint32(s)
			i01 := row0 + uint32(s+1)
			i10 := row1 + uint32(s)
			i11 := row1 + uint32(s+1)
			if r0 < 1e-6 {
				m.addTri(i00, i10, i11)
			} else if r1 < 1e-6 {
				m.addTri(i00, i10, i01)
			} else {
				m.addQuad(i00, i10, i11, i01)
			}
		}
	}
}

// addTorus appends a horizontal torus centered at (cx, cy, cz).
func (m *mptwMesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 3 || minorSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	baseIdx := uint32(len(m.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + minorR*sp
			pz := cz + r*st
			nx, ny, nz := mptwNormalize3(cp*ct, sp, cp*st)
			m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		row0 := baseIdx + uint32(i)*stride
		row1 := row0 + stride
		for j := 0; j < minorSegs; j++ {
			m.addQuad(row0+uint32(j), row0+uint32(j+1), row1+uint32(j+1), row1+uint32(j))
		}
	}
}

// addSphere appends an ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (m *mptwMesh) addSphere(cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 || vSegs < 3 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	baseIdx := uint32(len(m.positions))
	stride := uint32(uSegs + 1)
	for j := 0; j <= vSegs; j++ {
		v := float64(j) / float64(vSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= uSegs; i++ {
			u := float64(i) / float64(uSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			dx := sp * ct
			dy := cp
			dz := sp * st
			nx, ny, nz := mptwNormalize3(dx/rx, dy/ry, dz/rz)
			m.addVertex(cx+dx*rx, cy+dy*ry, cz+dz*rz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < vSegs; j++ {
		row0 := baseIdx + uint32(j)*stride
		row1 := row0 + stride
		for i := 0; i < uSegs; i++ {
			i00 := row0 + uint32(i)
			i01 := row0 + uint32(i+1)
			i10 := row1 + uint32(i)
			i11 := row1 + uint32(i+1)
			if j == 0 {
				m.addTri(i00, i11, i10)
			} else if j == vSegs-1 {
				m.addTri(i00, i01, i10)
			} else {
				m.addQuad(i00, i01, i11, i10)
			}
		}
	}
}

func mptwNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mptwSRGB(r, g, b float64) [3]float64 {
	return [3]float64{mptwSRGBToLinear(r), mptwSRGBToLinear(g), mptwSRGBToLinear(b)}
}

func mptwSRGBToLinear(c float64) float64 {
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

func mptwCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mptwCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mptwCleanZero(v[0]), mptwCleanZero(v[1]), mptwCleanZero(v[2])}
}

type mptwRNG struct {
	state uint64
}

func mptwNewRNG(seed int64) *mptwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mptwRNG{state: s}
}

func (r *mptwRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mptwRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mptwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpotterywheel-*.tmp")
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
