package meshgr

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

var MeshgrindstoneCommand = &clikit.Command{
	Name:    "meshgrindstone",
	Summary: "Generate procedural blacksmith grindstone and sharpening wheel GLBs (medieval, handcrank, seated, electric, dwarven, millstone)",
	Define:  mgrsDefine,
}

const (
	mgrsDefaultPreset  = "medieval"
	mgrsDefaultScale   = 1.0
	mgrsDefaultSeed    = int64(1)
	mgrsDefaultTrough  = true
	mgrsDefaultWeapon  = true
	mgrsDefaultTreadle = true
)

type mgrsOptions struct {
	Preset  string
	Scale   float64
	Trough  bool
	Weapon  bool
	Treadle bool
	Finish  string
	Seed    int64
}

type mgrsReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Trough    bool       `json:"trough"`
	Weapon    bool       `json:"weapon"`
	Treadle   bool       `json:"treadle"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgrsResult struct {
	clikit.Result
	mgrsReport
}

func mgrsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		trough  bool
		weapon  bool
		treadle bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgrsDefaultPreset, "grindstone `style`: medieval, handcrank, seated, electric, dwarven, or millstone; millstone is a hopper-fed grain mill, and kiln gen mesh grainmill makes other grain mills")
	fs.Float64Var(&scale, "scale", mgrsDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&trough, "trough", mgrsDefaultTrough, "include water-cooling wooden/iron trough or quenching basin")
	fs.BoolVar(&weapon, "weapon", mgrsDefaultWeapon, "include leaning sword, axe, or dagger awaiting sharpening")
	fs.BoolVar(&treadle, "treadle", mgrsDefaultTreadle, "include foot-treadle pedal and crank linkage")
	fs.StringVar(&finish, "finish", "", "material `finish`: oak, weathered, iron, dwarven, or industrial (empty uses style default)")
	fs.Int64Var(&seed, "seed", mgrsDefaultSeed, "deterministic PRNG `seed` for surface wear and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh grindstone takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh grindstone needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "medieval", "handcrank", "seated", "electric", "dwarven", "millstone":
		default:
			return clikit.Usagef("-style must be medieval, handcrank, seated, electric, dwarven, or millstone, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "oak", "weathered", "iron", "dwarven", "industrial":
			default:
				return clikit.Usagef("-finish must be oak, weathered, iron, dwarven, or industrial, got %q", finish)
			}
		}

		opts := mgrsOptions{
			Preset:  preset,
			Scale:   scale,
			Trough:  trough,
			Weapon:  weapon,
			Treadle: treadle,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mgrsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgrindstone"},
			mgrsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mgrsNormalizedOpts struct {
	preset  string
	finish  string
	scale   float64
	trough  bool
	weapon  bool
	treadle bool
	seed    int64
}

func mgrsNormalizeOptions(opts mgrsOptions) (mgrsNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mgrsDefaultPreset
	}
	switch preset {
	case "medieval", "handcrank", "seated", "electric", "dwarven", "millstone":
	default:
		return mgrsNormalizedOpts{}, fmt.Errorf("gen mesh grindstone: unsupported style %q", opts.Preset)
	}

	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return mgrsNormalizedOpts{}, fmt.Errorf("gen mesh grindstone: scale must be finite and > 0, got %v", opts.Scale)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		switch preset {
		case "medieval", "millstone":
			finish = "weathered"
		case "handcrank", "seated":
			finish = "oak"
		case "electric":
			finish = "industrial"
		case "dwarven":
			finish = "dwarven"
		}
	} else {
		switch finish {
		case "oak", "weathered", "iron", "dwarven", "industrial":
		default:
			return mgrsNormalizedOpts{}, fmt.Errorf("gen mesh grindstone: unsupported finish %q", opts.Finish)
		}
	}

	return mgrsNormalizedOpts{
		preset:  preset,
		finish:  finish,
		scale:   opts.Scale,
		trough:  opts.Trough,
		weapon:  opts.Weapon,
		treadle: opts.Treadle,
		seed:    opts.Seed,
	}, nil
}

type mgrsMaterials struct {
	stone  *mgrsSubmesh
	wood   *mgrsSubmesh
	iron   *mgrsSubmesh
	water  *mgrsSubmesh
	steel  *mgrsSubmesh
	brass  *mgrsSubmesh
	accent *mgrsSubmesh
}

func mgrsBuild(opts mgrsOptions) (*scenemodel.Built, mgrsReport, error) {
	cfg, err := mgrsNormalizeOptions(opts)
	if err != nil {
		return nil, mgrsReport{}, err
	}

	mats := &mgrsMaterials{
		stone:  &mgrsSubmesh{},
		wood:   &mgrsSubmesh{},
		iron:   &mgrsSubmesh{},
		water:  &mgrsSubmesh{},
		steel:  &mgrsSubmesh{},
		brass:  &mgrsSubmesh{},
		accent: &mgrsSubmesh{},
	}
	rng := mgrsNewRNG(cfg.seed)

	switch cfg.preset {
	case "medieval":
		mgrsBuildMedieval(cfg, rng, mats)
	case "handcrank":
		mgrsBuildHandcrank(cfg, rng, mats)
	case "seated":
		mgrsBuildSeated(cfg, rng, mats)
	case "electric":
		mgrsBuildElectric(cfg, rng, mats)
	case "dwarven":
		mgrsBuildDwarven(cfg, rng, mats)
	case "millstone":
		mgrsBuildMillstone(cfg, rng, mats)
	}

	allSubs := []*mgrsSubmesh{mats.stone, mats.wood, mats.iron, mats.water, mats.steel, mats.brass, mats.accent}

	// Apply uniform scale and ground cleanly onto Y = 0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for i := range sub.positions {
			sub.positions[i].X *= float32(cfg.scale)
			sub.positions[i].Y *= float32(cfg.scale)
			sub.positions[i].Z *= float32(cfg.scale)
			if float64(sub.positions[i].Y) < minY {
				minY = float64(sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	// Select PBR material palette based on preset and finish.
	stoneColor := [3]float64{0.46, 0.39, 0.28} // warm dressed sandstone
	stoneRough, stoneMetal := float32(0.88), float32(0.02)
	woodColor := [3]float64{0.18, 0.11, 0.06} // oak timber
	woodRough, woodMetal := float32(0.76), float32(0.02)
	ironColor := [3]float64{0.08, 0.085, 0.092} // forged dark iron
	ironRough, ironMetal := float32(0.42), float32(0.88)
	waterColor := [3]float64{0.04, 0.14, 0.19} // cool reflective trough water
	waterRough, waterMetal := float32(0.07), float32(0.06)
	steelColor := [3]float64{0.58, 0.61, 0.65} // forged steel blade
	steelRough, steelMetal := float32(0.22), float32(0.94)
	brassColor := [3]float64{0.58, 0.44, 0.16} // weathered tin/brass drip can & trim
	brassRough, brassMetal := float32(0.30), float32(0.86)
	accentColor := [3]float64{0.16, 0.08, 0.04} // leather grip / wood pad
	accentRough, accentMetal := float32(0.68), float32(0.04)
	accentEmissive := math3d.Vec3{}

	switch cfg.preset {
	case "electric":
		stoneColor = [3]float64{0.22, 0.23, 0.25} // silicon-carbide abrasive wheel
		stoneRough = 0.82
		accentColor = [3]float64{0.62, 0.78, 0.84} // clear polycarbonate spark shield
		accentRough, accentMetal = 0.08, 0.05
	case "dwarven":
		stoneColor = [3]float64{0.11, 0.11, 0.13} // dark carved basalt
		stoneRough = 0.78
		accentColor = [3]float64{0.95, 0.56, 0.14} // glowing forge runes
		accentRough, accentMetal = 0.25, 0.15
		accentEmissive = math3d.Vec3{X: 1.25, Y: 0.58, Z: 0.12}
	case "millstone":
		stoneColor = [3]float64{0.38, 0.37, 0.35} // pale carved granite
		stoneRough = 0.90
	}

	switch cfg.finish {
	case "oak":
		woodColor = [3]float64{0.23, 0.13, 0.065}
		woodRough, woodMetal = 0.68, 0.02
	case "weathered":
		woodColor = [3]float64{0.14, 0.11, 0.085}
		woodRough, woodMetal = 0.86, 0.02
		ironColor = [3]float64{0.11, 0.095, 0.085}
		ironRough = 0.54
	case "iron":
		woodColor = [3]float64{0.12, 0.125, 0.135}
		woodRough, woodMetal = 0.46, 0.84
		ironColor = [3]float64{0.06, 0.065, 0.072}
		ironRough, ironMetal = 0.36, 0.90
	case "dwarven":
		woodColor = [3]float64{0.15, 0.14, 0.15}
		woodRough, woodMetal = 0.52, 0.35
		brassColor = [3]float64{0.66, 0.46, 0.15}
		brassRough, brassMetal = 0.24, 0.92
	case "industrial":
		woodColor = [3]float64{0.44, 0.07, 0.055} // workshop red enamel housing
		woodRough, woodMetal = 0.32, 0.38
		ironColor = [3]float64{0.14, 0.15, 0.17} // cast gray iron pedestal
		ironRough, ironMetal = 0.44, 0.82
		brassColor = [3]float64{0.72, 0.64, 0.24}
	}

	type matSpec struct {
		name     string
		mesh     *mgrsSubmesh
		color    [3]float64
		rough    float32
		metal    float32
		emissive math3d.Vec3
	}

	specs := []matSpec{
		{name: "grindstone_stone", mesh: mats.stone, color: stoneColor, rough: stoneRough, metal: stoneMetal},
		{name: "grindstone_wood", mesh: mats.wood, color: woodColor, rough: woodRough, metal: woodMetal},
		{name: "grindstone_iron", mesh: mats.iron, color: ironColor, rough: ironRough, metal: ironMetal},
		{name: "grindstone_water", mesh: mats.water, color: waterColor, rough: waterRough, metal: waterMetal},
		{name: "grindstone_steel", mesh: mats.steel, color: steelColor, rough: steelRough, metal: steelMetal},
		{name: "grindstone_brass", mesh: mats.brass, color: brassColor, rough: brassRough, metal: brassMetal},
		{name: "grindstone_accent", mesh: mats.accent, color: accentColor, rough: accentRough, metal: accentMetal, emissive: accentEmissive},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name: s.name,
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
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("grindstone")
	if err := root.AddChild(node); err != nil {
		return nil, mgrsReport{}, fmt.Errorf("gen mesh grindstone: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grindstone": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "grindstone",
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

	rep := mgrsReport{
		Preset:    cfg.preset,
		Finish:    cfg.finish,
		Scale:     cfg.scale,
		Trough:    cfg.trough,
		Weapon:    cfg.weapon,
		Treadle:   cfg.treadle,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mgrsCleanVec3(bMin),
		BoundsMax: mgrsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrsWriteGLB(outPath string, opts mgrsOptions) (mgrsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrsReport{}, errors.New("gen mesh grindstone: output path is required")
	}

	built, rep, err := mgrsBuild(opts)
	if err != nil {
		return mgrsReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrsReport{}, fmt.Errorf("gen mesh grindstone: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrsReport{}, fmt.Errorf("gen mesh grindstone: mkdir: %w", err)
	}
	if err := mgrsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrsReport{}, fmt.Errorf("gen mesh grindstone: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset Builders ---

func mgrsBuildMedieval(cfg mgrsNormalizedOpts, rng *mgrsRNG, m *mgrsMaterials) {
	// Heavy mortised weathered-oak A-frame trestle holding a thick sandstone wheel,
	// lower wooden water trough, foot-treadle crank linkage, suspended tin water-drip can,
	// and leaning forged sword or axe.
	wheelY := 0.78
	wheelR := 0.36
	wheelW := 0.16
	frameHalfX := 0.44
	frameHalfZ := 0.24
	topRailY := 0.72
	botRailY := 0.22

	// Four splayed A-frame legs (two pairs along X, wider at base).
	splayX := 0.14
	splayZ := 0.10
	legW := 0.085
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			foot := [3]float64{sx * (frameHalfX + splayX), 0.0, sz * (frameHalfZ + splayZ)}
			head := [3]float64{sx * frameHalfX, topRailY + 0.04, sz * frameHalfZ}
			m.wood.addBeam(foot, head, legW, legW)
			// Iron foot shoe band near bottom of leg.
			shoeTop := mgrsLerp3(foot, head, 0.10)
			m.iron.addBeam(foot, shoeTop, legW+0.010, legW+0.010)
		}
		// End cross-tie at top and bottom of each A-frame end.
		m.wood.addBeam(
			[3]float64{sx * frameHalfX, topRailY - 0.02, -(frameHalfZ + 0.04)},
			[3]float64{sx * frameHalfX, topRailY - 0.02, frameHalfZ + 0.04},
			0.075, 0.08,
		)
		m.wood.addBeam(
			[3]float64{sx * (frameHalfX + splayX*0.70), botRailY, -(frameHalfZ + splayZ*0.70)},
			[3]float64{sx * (frameHalfX + splayX*0.70), botRailY, frameHalfZ + splayZ*0.70},
			0.07, 0.075,
		)
	}

	// Longitudinal top rails (front and back) with mortised protruding tenons.
	for _, sz := range []float64{-1, 1} {
		m.wood.addBox([3]float64{0, topRailY, sz * frameHalfZ}, [3]float64{frameHalfX*2 + 0.20, 0.09, 0.085})
		// Iron corner reinforcement straps and bolts.
		for _, sx := range []float64{-1, 1} {
			m.iron.addBox([3]float64{sx * frameHalfX, topRailY, sz * frameHalfZ}, [3]float64{0.10, 0.098, 0.095})
		}
	}
	// Longitudinal lower stretcher rails.
	for _, sz := range []float64{-1, 1} {
		m.wood.addBox([3]float64{0, botRailY, sz * (frameHalfZ + splayZ*0.65)}, [3]float64{frameHalfX*2 + 0.16, 0.065, 0.065})
	}

	// Thick circular sandstone grinding wheel on forged iron axle along Z.
	mgrsAddGrindWheel(m.stone, [3]float64{0, wheelY, 0}, [3]float64{0, 0, 1}, wheelR, wheelW, 0.016, 32, 5, rng)

	// Forged iron axle shaft, side clamping flanges, and pillow-block bearings.
	axleHalfZ := frameHalfZ + 0.14
	m.iron.addCylinder([3]float64{0, wheelY, -axleHalfZ}, [3]float64{0, wheelY, axleHalfZ}, 0.024, 0.024, 14, true, true)
	for _, sz := range []float64{-1, 1} {
		// Wheel clamping flange plate.
		m.iron.addCylinder(
			[3]float64{0, wheelY, sz * (wheelW * 0.5)},
			[3]float64{0, wheelY, sz * (wheelW*0.5 + 0.022)},
			0.095, 0.085, 16, true, true,
		)
		// Pillow-block bearing on top rail.
		m.iron.addBox([3]float64{0, topRailY + 0.065, sz * frameHalfZ}, [3]float64{0.11, 0.065, 0.075})
		m.iron.addCylinder(
			[3]float64{0, wheelY, sz * (frameHalfZ - 0.035)},
			[3]float64{0, wheelY, sz * (frameHalfZ + 0.035)},
			0.042, 0.042, 14, true, true,
		)
	}
	// Polished steel axle journals.
	for _, sz := range []float64{-1, 1} {
		m.steel.addCylinder(
			[3]float64{0, wheelY, sz * (wheelW*0.5 + 0.022)},
			[3]float64{0, wheelY, sz * (frameHalfZ - 0.035)},
			0.026, 0.026, 12, false, false,
		)
	}

	// Wooden water-cooling trough suspended beneath the wheel.
	if cfg.trough {
		mgrsAddWaterTrough(m.wood, m.iron, m.water, 0, 0.34, 0, 0.74, 0.24, 0.34, 0.028, true)
	}

	// Foot-treadle pedal and crank linkage.
	if cfg.treadle {
		crankAngle := 0.45 + rng.float64()*0.8
		mgrsAddTreadleLinkage(
			m.wood, m.iron,
			[3]float64{-0.36, 0.09, frameHalfZ + 0.08},
			[3]float64{0.34, 0.14, frameHalfZ + 0.08},
			[3]float64{0, wheelY, axleHalfZ - 0.02},
			0.11, crankAngle,
		)
	}

	// Cantilevered post + suspended tin/brass water-drip can above wheel.
	postX := -frameHalfX + 0.04
	postZ := -frameHalfZ
	m.wood.addBeam([3]float64{postX, topRailY, postZ}, [3]float64{postX, wheelY + wheelR + 0.34, postZ}, 0.055, 0.055)
	m.iron.addBeam(
		[3]float64{postX, wheelY + wheelR + 0.31, postZ},
		[3]float64{0.02, wheelY + wheelR + 0.31, 0.0},
		0.022, 0.026,
	)
	mgrsAddDripCan(m.brass, m.iron, m.water, [3]float64{0.0, wheelY + wheelR + 0.18, 0.0}, [3]float64{0.0, wheelY + wheelR + 0.31, 0.0})

	// Leaning forged steel weapon awaiting sharpening.
	if cfg.weapon {
		kind := "sword"
		if rng.float64() > 0.55 {
			kind = "axe"
		}
		mgrsAddLeaningWeapon(
			m.steel, m.iron, m.wood, m.brass, m.accent,
			[3]float64{frameHalfX + 0.24, 0.0, frameHalfZ + 0.18},
			[3]float64{frameHalfX - 0.02, topRailY + 0.04, frameHalfZ - 0.02},
			kind,
		)
	}
}

func mgrsBuildHandcrank(cfg mgrsNormalizedOpts, rng *mgrsRNG, m *mgrsMaterials) {
	// Compact rustic iron-mounted hand-crank camp sharpening whetstone on timber stand.
	benchY := 0.64
	benchW := 0.72
	benchD := 0.42
	wheelR := 0.24
	wheelW := 0.09
	wheelY := benchY + 0.28

	// Plank tabletop.
	for i := -1; i <= 1; i++ {
		z := float64(i) * (benchD / 3.0)
		m.wood.addBox([3]float64{0, benchY, z}, [3]float64{benchW, 0.055, benchD/3.0 - 0.008})
	}

	// Four slightly splayed timber legs + lower shelf rails.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			foot := [3]float64{sx * (benchW*0.44 + 0.06), 0.0, sz * (benchD*0.40 + 0.05)}
			head := [3]float64{sx * (benchW * 0.42), benchY - 0.02, sz * (benchD * 0.38)}
			m.wood.addBeam(foot, head, 0.06, 0.06)
		}
		m.wood.addBeam(
			[3]float64{sx * (benchW*0.43 + 0.04), 0.22, -(benchD*0.39 + 0.03)},
			[3]float64{sx * (benchW*0.43 + 0.04), 0.22, benchD*0.39 + 0.03},
			0.045, 0.05,
		)
	}
	// Lower shelf planks.
	m.wood.addBox([3]float64{0, 0.23, 0}, [3]float64{benchW * 0.84, 0.03, benchD * 0.72})

	// Cast-iron U-yoke mounting brackets bolted to bench top.
	yokeHalfZ := 0.12
	m.iron.addBox([3]float64{0, benchY + 0.038, 0}, [3]float64{0.24, 0.022, yokeHalfZ*2 + 0.08})
	for _, sz := range []float64{-1, 1} {
		m.iron.addBeam(
			[3]float64{-0.08, benchY + 0.04, sz * yokeHalfZ},
			[3]float64{0, wheelY, sz * yokeHalfZ},
			0.032, 0.026,
		)
		m.iron.addBeam(
			[3]float64{0.08, benchY + 0.04, sz * yokeHalfZ},
			[3]float64{0, wheelY, sz * yokeHalfZ},
			0.032, 0.026,
		)
		m.iron.addCylinder(
			[3]float64{0, wheelY, sz * (yokeHalfZ - 0.022)},
			[3]float64{0, wheelY, sz * (yokeHalfZ + 0.022)},
			0.034, 0.034, 14, true, true,
		)
	}

	// Sandstone wheel.
	mgrsAddGrindWheel(m.stone, [3]float64{0, wheelY, 0}, [3]float64{0, 0, 1}, wheelR, wheelW, 0.012, 28, 4, rng)

	// Forged iron axle and S-curved hand crank with wooden handle.
	axleBack := -(yokeHalfZ + 0.06)
	axleFront := yokeHalfZ + 0.10
	m.iron.addCylinder([3]float64{0, wheelY, axleBack}, [3]float64{0, wheelY, axleFront}, 0.018, 0.018, 12, true, true)
	for _, sz := range []float64{-1, 1} {
		m.iron.addCylinder(
			[3]float64{0, wheelY, sz * (wheelW * 0.5)},
			[3]float64{0, wheelY, sz * (wheelW*0.5 + 0.016)},
			0.068, 0.060, 14, true, true,
		)
	}
	// Hand crank arm + wooden grip.
	crankAng := 0.65 + rng.float64()*0.9
	crankR := 0.15
	gripBase := [3]float64{math.Cos(crankAng) * crankR, wheelY + math.Sin(crankAng)*crankR, axleFront}
	m.iron.addBeam([3]float64{0, wheelY, axleFront}, gripBase, 0.022, 0.018)
	m.wood.addCylinder(gripBase, [3]float64{gripBase[0], gripBase[1], gripBase[2] + 0.11}, 0.016, 0.019, 12, true, true)
	m.brass.addCylinder(
		[3]float64{gripBase[0], gripBase[1], gripBase[2] + 0.105},
		[3]float64{gripBase[0], gripBase[1], gripBase[2] + 0.122},
		0.012, 0.012, 10, true, true,
	)

	// Compact iron water trough under the wheel on the bench top.
	if cfg.trough {
		mgrsAddWaterTrough(m.iron, m.brass, m.water, 0, benchY+0.05, 0, 0.44, 0.12, 0.17, 0.016, true)
	}

	// Optional auxiliary foot stirrup linkage.
	if cfg.treadle {
		mgrsAddTreadleLinkage(
			m.wood, m.iron,
			[3]float64{-0.22, 0.07, -(benchD*0.42 + 0.06)},
			[3]float64{0.22, 0.11, -(benchD*0.42 + 0.06)},
			[3]float64{0, wheelY, axleBack},
			0.08, 1.1,
		)
	}

	// Leaning camp dagger or hatchet.
	if cfg.weapon {
		kind := "axe"
		if rng.float64() > 0.5 {
			kind = "dagger"
		}
		mgrsAddLeaningWeapon(
			m.steel, m.iron, m.wood, m.brass, m.accent,
			[3]float64{benchW*0.5 + 0.16, 0.0, benchD*0.5 + 0.08},
			[3]float64{benchW * 0.36, benchY, benchD * 0.32},
			kind,
		)
	}
}

func mgrsBuildSeated(cfg mgrsNormalizedOpts, rng *mgrsRNG, m *mgrsMaterials) {
	// Traditional European straddle-seat dual-treadle knife-grinder bench.
	railY := 0.62
	wheelX := 0.36
	wheelY := 0.72
	wheelR := 0.34
	wheelW := 0.11
	frameHalfZ := 0.21

	// Long straddle bench rails running from seat (-0.68) to wheel front (+0.78).
	for _, sz := range []float64{-1, 1} {
		m.wood.addBox([3]float64{0.05, railY, sz * frameHalfZ}, [3]float64{1.48, 0.08, 0.075})
	}
	// Cross ties.
	for _, x := range []float64{-0.60, -0.10, 0.72} {
		m.wood.addBox([3]float64{x, railY, 0}, [3]float64{0.075, 0.075, frameHalfZ*2 + 0.08})
	}

	// Four splayed bench legs + stretchers.
	for _, sx := range []float64{-0.58, 0.68} {
		outX := sx + 0.08
		if sx < 0 {
			outX = sx - 0.08
		}
		for _, sz := range []float64{-1, 1} {
			foot := [3]float64{outX, 0.0, sz * (frameHalfZ + 0.11)}
			head := [3]float64{sx, railY, sz * frameHalfZ}
			m.wood.addBeam(foot, head, 0.075, 0.075)
		}
		m.wood.addBeam(
			[3]float64{outX*0.7 + sx*0.3, 0.20, -(frameHalfZ + 0.08)},
			[3]float64{outX*0.7 + sx*0.3, 0.20, frameHalfZ + 0.08},
			0.06, 0.06,
		)
	}

	// Contoured wooden straddle saddle seat at the rear (-X end).
	seatX := -0.44
	m.wood.addBox([3]float64{seatX, railY + 0.065, 0}, [3]float64{0.44, 0.055, 0.32})
	m.wood.addBox([3]float64{seatX - 0.18, railY + 0.115, 0}, [3]float64{0.08, 0.08, 0.30})
	// Leather seat pad.
	m.accent.addBox([3]float64{seatX + 0.02, railY + 0.10, 0}, [3]float64{0.34, 0.025, 0.26})

	// Sharpening wheel at +X end.
	mgrsAddGrindWheel(m.stone, [3]float64{wheelX, wheelY, 0}, [3]float64{0, 0, 1}, wheelR, wheelW, 0.012, 32, 6, rng)

	// Forged iron axle, bearings, and tool-rest bar.
	axleHalfZ := frameHalfZ + 0.14
	m.iron.addCylinder([3]float64{wheelX, wheelY, -axleHalfZ}, [3]float64{wheelX, wheelY, axleHalfZ}, 0.022, 0.022, 14, true, true)
	for _, sz := range []float64{-1, 1} {
		m.iron.addBox([3]float64{wheelX, railY + 0.075, sz * frameHalfZ}, [3]float64{0.10, 0.07, 0.07})
		m.iron.addCylinder(
			[3]float64{wheelX, wheelY, sz * (wheelW * 0.5)},
			[3]float64{wheelX, wheelY, sz * (wheelW*0.5 + 0.02)},
			0.082, 0.074, 14, true, true,
		)
	}

	// Curved wooden/iron splash guard hood protecting the seated smith.
	guardR := wheelR + 0.045
	guardSegs := 10
	for i := 0; i < guardSegs; i++ {
		a0 := math.Pi*0.62 + float64(i)/float64(guardSegs)*math.Pi*0.46
		a1 := math.Pi*0.62 + float64(i+1)/float64(guardSegs)*math.Pi*0.46
		p0 := [3]float64{wheelX + math.Cos(a0)*guardR, wheelY + math.Sin(a0)*guardR, 0}
		p1 := [3]float64{wheelX + math.Cos(a1)*guardR, wheelY + math.Sin(a1)*guardR, 0}
		m.wood.addBeam(p0, p1, 0.024, wheelW+0.07)
	}
	// Iron splash guard brackets.
	for _, sz := range []float64{-1, 1} {
		m.iron.addBeam(
			[3]float64{wheelX - 0.34, railY + 0.04, sz * (wheelW*0.5 + 0.04)},
			[3]float64{wheelX - guardR*0.85, wheelY + guardR*0.45, sz * (wheelW*0.5 + 0.04)},
			0.02, 0.02,
		)
	}

	// Water trough below wheel.
	if cfg.trough {
		mgrsAddWaterTrough(m.wood, m.iron, m.water, wheelX, 0.30, 0, 0.66, 0.22, 0.28, 0.024, true)
	}

	// Dual opposing foot-treadles (left and right sides) for seated pedaling.
	if cfg.treadle {
		baseAng := 0.35 + rng.float64()*0.6
		mgrsAddTreadleLinkage(
			m.wood, m.iron,
			[3]float64{-0.18, 0.12, frameHalfZ + 0.10},
			[3]float64{0.26, 0.15, frameHalfZ + 0.10},
			[3]float64{wheelX, wheelY, axleHalfZ - 0.02},
			0.10, baseAng,
		)
		mgrsAddTreadleLinkage(
			m.wood, m.iron,
			[3]float64{-0.18, 0.12, -(frameHalfZ + 0.10)},
			[3]float64{0.26, 0.15, -(frameHalfZ + 0.10)},
			[3]float64{wheelX, wheelY, -(axleHalfZ - 0.02)},
			0.10, baseAng+math.Pi,
		)
	}

	// Leaning sword awaiting sharpening.
	if cfg.weapon {
		mgrsAddLeaningWeapon(
			m.steel, m.iron, m.wood, m.brass, m.accent,
			[3]float64{0.82, 0.0, frameHalfZ + 0.16},
			[3]float64{0.68, railY + 0.02, frameHalfZ},
			"sword",
		)
	}
}

func mgrsBuildElectric(cfg mgrsNormalizedOpts, rng *mgrsRNG, m *mgrsMaterials) {
	// Modern red/gray industrial twin-wheel electric pedestal bench grinder with
	// spark eye-shields, tool rests, and quenching water cup.
	colH := 0.88
	motorY := colH + 0.18
	wheelR := 0.145
	wheelW := 0.036

	// Heavy cast-iron pedestal floor base with mounting flange & bolts.
	m.iron.addCylinder([3]float64{0, 0.0, 0}, [3]float64{0, 0.04, 0}, 0.27, 0.25, 24, true, true)
	m.iron.addCylinder([3]float64{0, 0.04, 0}, [3]float64{0, 0.11, 0}, 0.22, 0.11, 20, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx, bz := math.Cos(ang)*0.21, math.Sin(ang)*0.21
		m.steel.addCylinder([3]float64{bx, 0.035, bz}, [3]float64{bx, 0.055, bz}, 0.014, 0.014, 6, true, true)
	}
	// Pedestal column and top mounting plate.
	m.iron.addCylinder([3]float64{0, 0.10, 0}, [3]float64{0, colH, 0}, 0.068, 0.058, 20, true, true)
	m.iron.addBox([3]float64{0, colH + 0.018, 0}, [3]float64{0.40, 0.032, 0.28})

	// Motor pedestal base & cylindrical red/enamel motor housing (axis along X).
	m.wood.addBox([3]float64{0, colH + 0.06, 0}, [3]float64{0.26, 0.065, 0.20})
	m.wood.addCylinder([3]float64{-0.15, motorY, 0}, [3]float64{0.15, motorY, 0}, 0.115, 0.115, 24, true, true)
	// Cooling fins around motor body.
	for i := -3; i <= 3; i++ {
		fx := float64(i) * 0.034
		m.wood.addCylinder([3]float64{fx - 0.008, motorY, 0}, [3]float64{fx + 0.008, motorY, 0}, 0.126, 0.126, 24, true, true)
	}
	// Front switch plate & red/brass rocker switch.
	m.iron.addBox([3]float64{0, colH + 0.065, 0.105}, [3]float64{0.09, 0.052, 0.018})
	m.brass.addBox([3]float64{0, colH + 0.068, 0.118}, [3]float64{0.028, 0.022, 0.016})

	// Steel motor spindle extending both left (-X) and right (+X).
	m.steel.addCylinder([3]float64{-0.30, motorY, 0}, [3]float64{0.30, motorY, 0}, 0.016, 0.016, 14, true, true)

	// Twin abrasive wheels, wheel guards, tool rests, and clear spark eye-shields.
	for _, sx := range []float64{-1, 1} {
		wx := sx * 0.23
		mgrsAddGrindWheel(m.stone, [3]float64{wx, motorY, 0}, [3]float64{1, 0, 0}, wheelR, wheelW, 0.006, 28, 3, rng)
		// Steel flange washers.
		m.steel.addCylinder([3]float64{wx - 0.025, motorY, 0}, [3]float64{wx + 0.025, motorY, 0}, 0.044, 0.044, 14, true, true)

		// Enclosing wheel guard shroud covering rear/top/bottom arc.
		guardR := wheelR + 0.024
		guardSegs := 12
		for i := 0; i < guardSegs; i++ {
			a0 := math.Pi*0.25 + float64(i)/float64(guardSegs)*math.Pi*1.45
			a1 := math.Pi*0.25 + float64(i+1)/float64(guardSegs)*math.Pi*1.45
			p0 := [3]float64{wx, motorY + math.Sin(a0)*guardR, math.Cos(a0) * guardR}
			p1 := [3]float64{wx, motorY + math.Sin(a1)*guardR, math.Cos(a1) * guardR}
			m.wood.addBeam(p0, p1, wheelW+0.026, 0.016)
		}
		// Inner guard side plate.
		m.wood.addCylinder(
			[3]float64{wx - sx*0.028, motorY, 0},
			[3]float64{wx - sx*0.036, motorY, 0},
			guardR, guardR, 20, true, true,
		)

		// Adjustable steel tool rest in front of wheel (+Z).
		m.iron.addBox([3]float64{wx, motorY - 0.045, wheelR + 0.032}, [3]float64{0.075, 0.014, 0.065})
		m.iron.addBeam(
			[3]float64{wx, colH + 0.04, 0.09},
			[3]float64{wx, motorY - 0.048, wheelR + 0.02},
			0.022, 0.018,
		)

		// Articulated arm & clear polycarbonate spark eye-shield (`accent`).
		armTop := [3]float64{wx, motorY + guardR + 0.05, 0.05}
		m.iron.addBeam([3]float64{wx, motorY + guardR, 0.0}, armTop, 0.012, 0.012)
		m.accent.addOrientedBox(
			[3]float64{wx, motorY + guardR + 0.03, 0.12},
			[3]float64{1, 0, 0},
			mgrsNorm3([3]float64{0, 0.72, 0.69}),
			mgrsNorm3([3]float64{0, -0.69, 0.72}),
			[3]float64{0.11, 0.008, 0.11},
		)
	}

	// Front-mounted quenching water cup on the pedestal column.
	if cfg.trough {
		mgrsAddWaterTrough(m.iron, m.brass, m.water, 0, colH-0.14, 0.17, 0.18, 0.11, 0.14, 0.014, true)
	}

	// Optional industrial foot-switch pedal on the base.
	if cfg.treadle {
		m.iron.addBox([3]float64{0.22, 0.025, 0.24}, [3]float64{0.14, 0.03, 0.20})
		m.wood.addOrientedBox(
			[3]float64{0.22, 0.055, 0.24},
			[3]float64{1, 0, 0},
			mgrsNorm3([3]float64{0, 0.94, 0.34}),
			mgrsNorm3([3]float64{0, -0.34, 0.94}),
			[3]float64{0.10, 0.02, 0.16},
		)
		m.iron.addBeam([3]float64{0.15, 0.02, 0.16}, [3]float64{0.04, 0.05, 0.04}, 0.014, 0.014)
	}

	// Leaning forged steel blade awaiting sharpening.
	if cfg.weapon {
		mgrsAddLeaningWeapon(
			m.steel, m.iron, m.wood, m.brass, m.accent,
			[3]float64{-0.32, 0.0, 0.24},
			[3]float64{-0.18, colH + 0.02, 0.08},
			"sword",
		)
	}
}

func mgrsBuildDwarven(cfg mgrsNormalizedOpts, rng *mgrsRNG, m *mgrsMaterials) {
	// Massive bronze-and-basalt rune-trimmed dwarven forge sharpening wheel with chain drive.
	wheelY := 0.86
	wheelR := 0.44
	wheelW := 0.22
	pierHalfZ := 0.27

	// Stepped monumental base plinth.
	m.wood.addBox([3]float64{0, 0.06, 0}, [3]float64{1.26, 0.12, 0.84})
	m.wood.addBox([3]float64{0, 0.15, 0}, [3]float64{1.12, 0.08, 0.72})
	// Bronze corner bevel plates on plinth.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.brass.addBox([3]float64{sx * 0.59, 0.07, sz * 0.38}, [3]float64{0.10, 0.13, 0.10})
		}
	}

	// Twin massive buttressed stone-and-bronze piers supporting the axle.
	for _, sz := range []float64{-1, 1} {
		m.wood.addBox([3]float64{0, 0.54, sz * pierHalfZ}, [3]float64{0.46, 0.72, 0.16})
		// Stepped chamfer buttresses on +X/-X sides of each pier.
		for _, sx := range []float64{-1, 1} {
			m.wood.addBeam(
				[3]float64{sx * 0.42, 0.16, sz * pierHalfZ},
				[3]float64{sx * 0.20, 0.82, sz * pierHalfZ},
				0.14, 0.14,
			)
		}
		// Bronze cap and rune trim plates.
		m.brass.addBox([3]float64{0, 0.862, sz * pierHalfZ}, [3]float64{0.50, 0.08, 0.19})
		m.accent.addBox([3]float64{0, 0.56, sz * (pierHalfZ + 0.085)}, [3]float64{0.28, 0.06, 0.015})
		m.accent.addBox([3]float64{0, 0.42, sz * (pierHalfZ + 0.085)}, [3]float64{0.20, 0.04, 0.015})
	}

	// Heavy dark-basalt grinding wheel with bronze hub rings.
	mgrsAddGrindWheel(m.stone, [3]float64{0, wheelY, 0}, [3]float64{0, 0, 1}, wheelR, wheelW, 0.022, 36, 7, rng)
	for _, sz := range []float64{-1, 1} {
		m.brass.addTorus([3]float64{0, wheelY, sz * (wheelW*0.5 + 0.008)}, [3]float64{0, 0, 1}, 0.18, 0.018, 24, 8)
		m.brass.addCylinder(
			[3]float64{0, wheelY, sz * (wheelW * 0.5)},
			[3]float64{0, wheelY, sz * (wheelW*0.5 + 0.032)},
			0.12, 0.10, 18, true, true,
		)
	}

	// Heavy forged iron axle.
	axleHalfZ := pierHalfZ + 0.16
	m.iron.addCylinder([3]float64{0, wheelY, -axleHalfZ}, [3]float64{0, wheelY, axleHalfZ}, 0.036, 0.036, 16, true, true)

	// Side chain-drive assembly (+Z side): upper driven sprocket, lower drive pinion, and chain loop.
	chainZ := pierHalfZ + 0.13
	pinionX, pinionY := -0.40, 0.34
	m.brass.addCylinder([3]float64{0, wheelY, chainZ - 0.018}, [3]float64{0, wheelY, chainZ + 0.018}, 0.16, 0.16, 20, true, true)
	m.brass.addCylinder([3]float64{pinionX, pinionY, chainZ - 0.018}, [3]float64{pinionX, pinionY, chainZ + 0.018}, 0.09, 0.09, 16, true, true)
	m.iron.addCylinder([3]float64{pinionX, pinionY, pierHalfZ - 0.06}, [3]float64{pinionX, pinionY, chainZ + 0.04}, 0.028, 0.028, 12, true, true)
	// Chain spans (upper & lower tension runs).
	m.iron.addBeam([3]float64{0, wheelY + 0.15, chainZ}, [3]float64{pinionX, pinionY + 0.085, chainZ}, 0.024, 0.028)
	m.iron.addBeam([3]float64{0, wheelY - 0.15, chainZ}, [3]float64{pinionX, pinionY - 0.085, chainZ}, 0.024, 0.028)
	// Sprocket teeth studs.
	for i := 0; i < 12; i++ {
		ang := float64(i) * (2 * math.Pi / 12)
		tx, ty := math.Cos(ang)*0.175, wheelY+math.Sin(ang)*0.175
		m.iron.addBox([3]float64{tx, ty, chainZ}, [3]float64{0.025, 0.025, 0.026})
	}

	// Dwarven stone-and-bronze quenching basin.
	if cfg.trough {
		mgrsAddWaterTrough(m.wood, m.brass, m.water, 0, 0.19, 0, 0.86, 0.24, 0.34, 0.036, true)
	}

	// Heavy iron foot-lever drive on -Z side.
	if cfg.treadle {
		mgrsAddTreadleLinkage(
			m.iron, m.brass,
			[3]float64{-0.46, 0.19, -(pierHalfZ + 0.14)},
			[3]float64{0.34, 0.24, -(pierHalfZ + 0.14)},
			[3]float64{0, wheelY, -(axleHalfZ - 0.02)},
			0.14, 0.6,
		)
	}

	// Leaning dwarven battleaxe or greatsword.
	if cfg.weapon {
		kind := "axe"
		if rng.float64() > 0.6 {
			kind = "sword"
		}
		mgrsAddLeaningWeapon(
			m.steel, m.iron, m.wood, m.brass, m.accent,
			[3]float64{0.66, 0.0, pierHalfZ + 0.16},
			[3]float64{0.28, 0.80, pierHalfZ},
			kind,
		)
	}
}

func mgrsBuildMillstone(cfg mgrsNormalizedOpts, rng *mgrsRNG, m *mgrsMaterials) {
	// Paired rustic carved granite grain-grinding quern/millstone assembly on timber hopper frame.
	deckY := 0.62
	stoneR := 0.42
	bedH := 0.14
	runH := 0.15
	frameHalf := 0.46

	// Square heavy timber table frame with four corner posts and knee braces.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.wood.addBox([3]float64{sx * frameHalf, deckY * 0.5, sz * frameHalf}, [3]float64{0.10, deckY, 0.10})
		}
	}
	// Perimeter rails & deck platform.
	for _, s := range []float64{-1, 1} {
		m.wood.addBox([3]float64{0, deckY - 0.04, s * frameHalf}, [3]float64{frameHalf*2 + 0.12, 0.09, 0.09})
		m.wood.addBox([3]float64{s * frameHalf, deckY - 0.04, 0}, [3]float64{0.09, 0.09, frameHalf*2 + 0.12})
		m.wood.addBox([3]float64{0, 0.20, s * frameHalf}, [3]float64{frameHalf * 2, 0.065, 0.065})
		m.wood.addBox([3]float64{s * frameHalf, 0.20, 0}, [3]float64{0.065, 0.065, frameHalf * 2})
	}
	m.wood.addBox([3]float64{0, deckY + 0.02, 0}, [3]float64{frameHalf*2 + 0.06, 0.05, frameHalf*2 + 0.06})

	// Lower stationary bedstone & upper runner millstone (horizontal cylinders along Y).
	bedCenterY := deckY + 0.045 + bedH*0.5
	runCenterY := deckY + 0.045 + bedH + 0.012 + runH*0.5
	mgrsAddGrindWheel(m.stone, [3]float64{0, bedCenterY, 0}, [3]float64{0, 1, 0}, stoneR, bedH, 0.016, 36, 4, rng)
	mgrsAddGrindWheel(m.stone, [3]float64{0, runCenterY, 0}, [3]float64{0, 1, 0}, stoneR-0.015, runH, 0.018, 36, 5, rng)

	// Iron hoop bands around both millstones & central vertical iron spindle.
	m.iron.addTorus([3]float64{0, bedCenterY, 0}, [3]float64{0, 1, 0}, stoneR+0.004, 0.012, 32, 8)
	m.iron.addTorus([3]float64{0, runCenterY, 0}, [3]float64{0, 1, 0}, stoneR-0.010, 0.012, 32, 8)
	m.iron.addCylinder([3]float64{0, 0.18, 0}, [3]float64{0, runCenterY + runH*0.5 + 0.26, 0}, 0.032, 0.032, 14, true, true)
	// Iron cross-rynd on top of runner stone.
	m.iron.addBox([3]float64{0, runCenterY + runH*0.5 + 0.012, 0}, [3]float64{0.26, 0.022, 0.045})

	// Overhead timber hopper frame and inverted-pyramid wooden grain hopper.
	hopperTopY := runCenterY + runH*0.5 + 0.56
	hopperBotY := runCenterY + runH*0.5 + 0.16
	for _, sx := range []float64{-1, 1} {
		m.wood.addBox([3]float64{sx * (frameHalf - 0.02), (deckY + hopperTopY) * 0.5, -frameHalf + 0.04}, [3]float64{0.065, hopperTopY - deckY, 0.065})
		m.wood.addBox([3]float64{sx * (frameHalf - 0.02), (deckY + hopperTopY) * 0.5, frameHalf - 0.04}, [3]float64{0.065, hopperTopY - deckY, 0.065})
		m.wood.addBox([3]float64{sx * (frameHalf - 0.02), hopperTopY - 0.14, 0}, [3]float64{0.06, 0.06, frameHalf*2 - 0.04})
	}
	// Funnel hopper walls (4 slanted boards).
	topR, botR := 0.24, 0.08
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		dx, dz := math.Cos(ang), math.Sin(ang)
		pBot := [3]float64{dx * botR, hopperBotY, dz * botR}
		pTop := [3]float64{dx * topR, hopperTopY, dz * topR}
		m.wood.addBeam(pBot, pTop, 0.024, (topR+botR)*1.05)
	}
	// Wooden grain shoe & meal spout on +Z side.
	m.wood.addBeam([3]float64{0, hopperBotY - 0.02, 0}, [3]float64{0, hopperBotY - 0.08, 0.14}, 0.09, 0.04)
	m.wood.addBeam([3]float64{0, deckY + 0.06, stoneR - 0.02}, [3]float64{0, deckY - 0.04, frameHalf + 0.16}, 0.14, 0.05)

	// Wooden catch trough beneath the meal spout.
	if cfg.trough {
		mgrsAddWaterTrough(m.wood, m.iron, m.water, 0, 0.02, frameHalf+0.18, 0.46, 0.22, 0.26, 0.024, false)
	}

	// Optional wooden drive lever / foot-treadle bar.
	if cfg.treadle {
		m.wood.addCylinder(
			[3]float64{stoneR * 0.72, runCenterY + runH*0.5, 0},
			[3]float64{stoneR * 0.72, runCenterY + runH*0.5 + 0.34, 0},
			0.022, 0.018, 10, true, true,
		)
		m.iron.addBox([3]float64{stoneR * 0.72, runCenterY + runH*0.5 + 0.02, 0}, [3]float64{0.06, 0.04, 0.06})
	}

	// Leaning blade resting against the millstone frame.
	if cfg.weapon {
		mgrsAddLeaningWeapon(
			m.steel, m.iron, m.wood, m.brass, m.accent,
			[3]float64{frameHalf + 0.22, 0.0, frameHalf + 0.08},
			[3]float64{frameHalf + 0.02, deckY + 0.02, frameHalf - 0.10},
			"sword",
		)
	}
}

// --- Shared Component Builders ---

func mgrsAddGrindWheel(sub *mgrsSubmesh, center, axis [3]float64, radius, width, bevel float64, segs, grooves int, rng *mgrsRNG) {
	if segs < 8 {
		segs = 8
	}
	ax := mgrsNorm3(axis)
	u, v := mgrsOrthoBasis(ax)

	halfW := width * 0.5
	if bevel > halfW*0.45 {
		bevel = halfW * 0.45
	}
	if bevel > radius*0.2 {
		bevel = radius * 0.2
	}

	// Build lathe profile along the axis: (offsetAlongAxis, radialRadius).
	type profPt struct {
		h float64
		r float64
	}
	pts := make([]profPt, 0, 12+grooves*2)
	pts = append(pts,
		profPt{h: -halfW, r: 0.0},
		profPt{h: -halfW, r: radius * 0.28},
		profPt{h: -halfW + bevel*0.35, r: radius * 0.32},
		profPt{h: -halfW, r: radius - bevel},
		profPt{h: -halfW + bevel, r: radius},
	)
	if grooves > 0 {
		span := width - 2*bevel
		for i := 1; i <= grooves; i++ {
			t := float64(i) / float64(grooves+1)
			h := -halfW + bevel + t*span
			depth := radius * (0.010 + rng.float64()*0.008)
			pts = append(pts,
				profPt{h: h - span*0.03, r: radius},
				profPt{h: h, r: radius - depth},
				profPt{h: h + span*0.03, r: radius},
			)
		}
	}
	pts = append(pts,
		profPt{h: halfW - bevel, r: radius},
		profPt{h: halfW, r: radius - bevel},
		profPt{h: halfW - bevel*0.35, r: radius * 0.32},
		profPt{h: halfW, r: radius * 0.28},
		profPt{h: halfW, r: 0.0},
	)

	// Slight deterministic stone out-of-roundness for organic hand-dressed feel.
	radialJitter := make([]float64, segs)
	for s := 0; s < segs; s++ {
		radialJitter[s] = 1.0 + (rng.float64()-0.5)*0.012
	}

	ringPos := func(h, r float64, s int) [3]float64 {
		ang := float64(s%segs) * (2 * math.Pi / float64(segs))
		rr := r
		if r > radius*0.5 {
			rr *= radialJitter[s%segs]
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			center[0] + ax[0]*h + (u[0]*ca+v[0]*sa)*rr,
			center[1] + ax[1]*h + (u[1]*ca+v[1]*sa)*rr,
			center[2] + ax[2]*h + (u[2]*ca+v[2]*sa)*rr,
		}
	}

	for p := 0; p < len(pts)-1; p++ {
		p0, p1 := pts[p], pts[p+1]
		if math.Abs(p0.h-p1.h) < 1e-9 && math.Abs(p0.r-p1.r) < 1e-9 {
			continue
		}
		v0 := float64(p) / float64(len(pts)-1)
		v1 := float64(p+1) / float64(len(pts)-1)
		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			a := ringPos(p0.h, p0.r, s)
			b := ringPos(p0.h, p0.r, s+1)
			c := ringPos(p1.h, p1.r, s+1)
			d := ringPos(p1.h, p1.r, s)
			if p0.r == 0 {
				sub.addTri(a, c, d, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if p1.r == 0 {
				sub.addTri(a, b, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u0, v1})
			} else {
				sub.addQuad(a, b, c, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func mgrsAddWaterTrough(bodyMat, bandMat, waterMat *mgrsSubmesh, cx, baseY, cz, lenX, heightY, widthZ, wall float64, hasWater bool) {
	// Bottom slab.
	bodyMat.addBox([3]float64{cx, baseY + wall*0.5, cz}, [3]float64{lenX, wall, widthZ})
	// Side walls (+Z / -Z).
	wallH := heightY - wall
	wallCY := baseY + wall + wallH*0.5
	for _, sz := range []float64{-1, 1} {
		bodyMat.addBox([3]float64{cx, wallCY, cz + sz*(widthZ*0.5-wall*0.5)}, [3]float64{lenX, wallH, wall})
	}
	// End walls (+X / -X).
	for _, sx := range []float64{-1, 1} {
		bodyMat.addBox([3]float64{cx + sx*(lenX*0.5-wall*0.5), wallCY, cz}, [3]float64{wall, wallH, widthZ - wall*2})
		// Iron binding straps around the ends.
		bandMat.addBox([3]float64{cx + sx*(lenX*0.5-wall*0.8), wallCY, cz}, [3]float64{0.022, wallH + 0.012, widthZ + 0.014})
	}
	// Reflective water surface inside trough.
	if hasWater {
		waterY := baseY + heightY*0.76
		waterMat.addBox([3]float64{cx, waterY, cz}, [3]float64{lenX - wall*2.1, 0.014, widthZ - wall*2.1})
	}
}

func mgrsAddTreadleLinkage(pedalMat, metalMat *mgrsSubmesh, pivotPos, pedalEnd, crankCenter [3]float64, crankR, crankAngle float64) {
	// Hinged foot pedal plank.
	pedalMat.addBeam(pivotPos, pedalEnd, 0.09, 0.026)
	// Pivot hinge pin & bracket.
	metalMat.addBox(pivotPos, [3]float64{0.06, 0.045, 0.11})
	// Crank arm from axle center to crank pin.
	pinPos := [3]float64{
		crankCenter[0] + math.Cos(crankAngle)*crankR,
		crankCenter[1] + math.Sin(crankAngle)*crankR,
		crankCenter[2],
	}
	metalMat.addBeam(crankCenter, pinPos, 0.024, 0.022)
	metalMat.addCylinder(
		[3]float64{pinPos[0], pinPos[1], pinPos[2] - 0.025},
		[3]float64{pinPos[0], pinPos[1], pinPos[2] + 0.025},
		0.014, 0.014, 10, true, true,
	)
	// Connecting pitman rod from pedal midpoint to crank pin.
	attach := mgrsLerp3(pivotPos, pedalEnd, 0.72)
	attach[2] = crankCenter[2]
	metalMat.addCylinder(attach, pinPos, 0.011, 0.011, 10, true, true)
}

func mgrsAddDripCan(canMat, ironMat, waterMat *mgrsSubmesh, canCenter, hookPos [3]float64) {
	// Cylindrical tin/brass water-drip can.
	canH := 0.14
	canR := 0.062
	bot := [3]float64{canCenter[0], canCenter[1] - canH*0.5, canCenter[2]}
	top := [3]float64{canCenter[0], canCenter[1] + canH*0.5, canCenter[2]}
	canMat.addCylinder(bot, top, canR*0.92, canR, 18, true, true)
	// Rolled rim band.
	canMat.addTorus(top, [3]float64{0, 1, 0}, canR, 0.008, 18, 6)
	// Bottom conical drip spout.
	spoutTip := [3]float64{bot[0], bot[1] - 0.032, bot[2]}
	canMat.addCylinder(bot, spoutTip, 0.014, 0.004, 10, true, true)
	// Small hanging water droplet bead.
	waterMat.addCylinder(
		[3]float64{spoutTip[0], spoutTip[1] - 0.018, spoutTip[2]},
		[3]float64{spoutTip[0], spoutTip[1] - 0.003, spoutTip[2]},
		0.005, 0.002, 8, true, true,
	)
	// Iron suspension bail & hook chain.
	ironMat.addBeam([3]float64{top[0] - canR, top[1], top[2]}, hookPos, 0.008, 0.008)
	ironMat.addBeam([3]float64{top[0] + canR, top[1], top[2]}, hookPos, 0.008, 0.008)
}

func mgrsAddLeaningWeapon(steelMat, ironMat, woodMat, brassMat, gripMat *mgrsSubmesh, basePos, restPos [3]float64, kind string) {
	dir := mgrsNorm3(mgrsSub3(restPos, basePos))
	right, fwd := mgrsOrthoBasis(dir)

	pt := func(d float64) [3]float64 {
		return [3]float64{
			basePos[0] + dir[0]*d,
			basePos[1] + dir[1]*d,
			basePos[2] + dir[2]*d,
		}
	}

	switch kind {
	case "axe":
		// Long wooden haft.
		woodMat.addCylinder(pt(0.02), pt(0.92), 0.017, 0.019, 10, true, true)
		brassMat.addCylinder(pt(0.0), pt(0.04), 0.019, 0.018, 10, true, true)
		// Forged iron socket eye near top.
		ironMat.addOrientedBox(pt(0.84), right, dir, fwd, [3]float64{0.055, 0.095, 0.048})
		// Flared steel bearded axe blade.
		bladeCenter := mgrsAdd3(pt(0.83), mgrsScale3(right, 0.085))
		steelMat.addOrientedBox(bladeCenter, right, dir, fwd, [3]float64{0.13, 0.16, 0.016})
		// Honed steel bevel edge.
		edgeCenter := mgrsAdd3(pt(0.83), mgrsScale3(right, 0.155))
		steelMat.addOrientedBox(edgeCenter, right, dir, fwd, [3]float64{0.022, 0.18, 0.006})
	case "dagger":
		// Compact dirk resting upright on tip.
		steelMat.addOrientedBox(pt(0.20), right, dir, fwd, [3]float64{0.040, 0.34, 0.010})
		ironMat.addOrientedBox(pt(0.38), right, dir, fwd, [3]float64{0.12, 0.022, 0.026})
		gripMat.addCylinder(pt(0.39), pt(0.52), 0.015, 0.014, 10, true, true)
		brassMat.addCylinder(pt(0.52), pt(0.555), 0.020, 0.016, 10, true, true)
	default:
		// Medieval broadsword resting point-down against the frame.
		// Tapered blade (lower tip + main blade + fuller ridge).
		steelMat.addOrientedBox(pt(0.11), right, dir, fwd, [3]float64{0.030, 0.22, 0.008})
		steelMat.addOrientedBox(pt(0.46), right, dir, fwd, [3]float64{0.052, 0.52, 0.012})
		// Forged iron crossguard.
		ironMat.addOrientedBox(pt(0.73), right, dir, fwd, [3]float64{0.22, 0.024, 0.030})
		// Wrapped leather grip.
		gripMat.addCylinder(pt(0.74), pt(0.92), 0.016, 0.015, 10, true, true)
		// Brass wheel pommel.
		brassMat.addCylinder(pt(0.92), pt(0.965), 0.028, 0.024, 12, true, true)
	}
}

// --- Submesh Geometry Helpers ---

type mgrsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mgrsSubmesh) addTri(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	ab := mgrsSub3(b, a)
	ac := mgrsSub3(c, a)
	n := mgrsCross3(ab, ac)
	l := mgrsLen3(n)
	if l < 1e-12 {
		return
	}
	n = [3]float64{n[0] / l, n[1] / l, n[2] / l}
	nf := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	s.normals = append(s.normals, nf, nf, nf)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mgrsSubmesh) addQuad(a, b, c, d [3]float64, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *mgrsSubmesh) addBox(center, size [3]float64) {
	s.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, size)
}

func (s *mgrsSubmesh) addOrientedBox(center, right, up, fwd, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	r := mgrsNorm3(right)
	u := mgrsNorm3(up)
	f := mgrsNorm3(fwd)

	corner := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + r[0]*hx*sx + u[0]*hy*sy + f[0]*hz*sz,
			center[1] + r[1]*hx*sx + u[1]*hy*sy + f[1]*hz*sz,
			center[2] + r[2]*hx*sx + u[2]*hy*sy + f[2]*hz*sz,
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

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// +Z face
	s.addQuad(c001, c101, c111, c011, uv00, uv10, uv11, uv01)
	// -Z face
	s.addQuad(c100, c000, c010, c110, uv00, uv10, uv11, uv01)
	// +X face
	s.addQuad(c101, c100, c110, c111, uv00, uv10, uv11, uv01)
	// -X face
	s.addQuad(c000, c001, c011, c010, uv00, uv10, uv11, uv01)
	// +Y face
	s.addQuad(c011, c111, c110, c010, uv00, uv10, uv11, uv01)
	// -Y face
	s.addQuad(c000, c100, c101, c001, uv00, uv10, uv11, uv01)
}

func (s *mgrsSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	diff := mgrsSub3(p1, p0)
	length := mgrsLen3(diff)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mgrsOrthoBasis(dir)
	mid := mgrsLerp3(p0, p1, 0.5)
	s.addOrientedBox(mid, u, dir, v, [3]float64{w, length, h})
}

func (s *mgrsSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	diff := mgrsSub3(p1, p0)
	length := mgrsLen3(diff)
	if length < 1e-9 {
		return
	}
	ax := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mgrsOrthoBasis(ax)

	ringPt := func(base [3]float64, r float64, idx int) [3]float64 {
		ang := float64(idx%segs) * (2 * math.Pi / float64(segs))
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			base[0] + (u[0]*ca+v[0]*sa)*r,
			base[1] + (u[1]*ca+v[1]*sa)*r,
			base[2] + (u[2]*ca+v[2]*sa)*r,
		}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a := ringPt(p0, r0, i)
		b := ringPt(p0, r0, i+1)
		c := ringPt(p1, r1, i+1)
		d := ringPt(p1, r1, i)
		s.addQuad(a, b, c, d, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		if cap0 && r0 > 1e-9 {
			s.addTri(p0, b, a, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		}
		if cap1 && r1 > 1e-9 {
			s.addTri(p1, d, c, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
		}
	}
}

func (s *mgrsSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mgrsNorm3(axis)
	u, v := mgrsOrthoBasis(ax)

	pt := func(i, j int) [3]float64 {
		theta := float64(i%majorSegs) * (2 * math.Pi / float64(majorSegs))
		phi := float64(j%minorSegs) * (2 * math.Pi / float64(minorSegs))
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := [3]float64{u[0]*ct + v[0]*st, u[1]*ct + v[1]*st, u[2]*ct + v[2]*st}
		r := majorR + minorR*cp
		return [3]float64{
			center[0] + rad[0]*r + ax[0]*(minorR*sp),
			center[1] + rad[1]*r + ax[1]*(minorR*sp),
			center[2] + rad[2]*r + ax[2]*(minorR*sp),
		}
	}

	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			s.addQuad(
				pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1),
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}
}

// --- Math, PRNG, and IO Utilities ---

func mgrsAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mgrsSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mgrsScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mgrsLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mgrsCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgrsLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mgrsNorm3(a [3]float64) [3]float64 {
	l := mgrsLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mgrsOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mgrsNorm3(mgrsCross3(ref, axis))
	v := mgrsNorm3(mgrsCross3(axis, u))
	return u, v
}

type mgrsRNG struct {
	state uint64
}

func mgrsNewRNG(seed int64) *mgrsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgrsRNG{state: s}
}

func (r *mgrsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgrsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mgrsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgrsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgrsCleanZero(v[0]), mgrsCleanZero(v[1]), mgrsCleanZero(v[2])}
}

func mgrsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgrindstone-*.tmp")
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
