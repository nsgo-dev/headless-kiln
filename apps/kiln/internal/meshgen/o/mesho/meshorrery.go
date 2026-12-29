package mesho

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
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
	morrDefaultPreset  = "clockwork"
	morrDefaultScale   = 1.0
	morrDefaultPlanets = 6
	morrMinPlanets     = 3
	morrMaxPlanets     = 8
	morrDefaultRings   = 3
	morrMinRings       = 2
	morrMaxRings       = 5
	morrDefaultGlow    = true
	morrDefaultSeed    = int64(1)
)

var MeshorreryCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshorrery",
	Summary: "Generate procedural clockwork brass orrery, armillary sphere, holographic star-map, and arcane celestial prop GLBs, with adjustable planet phase in the library and floating-arcane styles",
	Define:  morrDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"library-grand", "grand"}, {"library-armillary", "armillary"}, {"floating-arcane", "arcane"}},
	Command: mcorrCommand,
})

type morrOptions struct {
	Preset  string
	Scale   float64
	Planets int
	Rings   int
	Glow    bool
	Finish  string
	Seed    int64
}

type morrReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Planets   int        `json:"planets"`
	Rings     int        `json:"rings"`
	Glow      bool       `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type morrResult struct {
	clikit.Result
	morrReport
}

func morrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		planets int
		rings   int
		glow    bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", morrDefaultPreset, "orrery `style`: clockwork, armillary, holo, arcane, desk, or grand")
	fs.Float64Var(&scale, "scale", morrDefaultScale, "uniform prop `scale` multiplier (> 0)")
	fs.IntVar(&planets, "planets", morrDefaultPlanets, "number of orbiting `planets` (3..8)")
	fs.IntVar(&rings, "rings", morrDefaultRings, "number of concentric celestial `rings` (2..5)")
	fs.BoolVar(&glow, "lit", morrDefaultGlow, "enable emissive sun, astral crystal, or hologram core glow")
	fs.StringVar(&finish, "finish", "", "surface material `finish`: brass, bronze, gold, holo, or arcane (default: style-matched)")
	fs.Int64Var(&seed, "seed", morrDefaultSeed, "deterministic PRNG `seed` for orbital phases and inclinations")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh orrery takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh orrery needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "clockwork", "armillary", "holo", "arcane", "desk", "grand":
		default:
			return clikit.Usagef("-style must be clockwork, armillary, holo, arcane, desk, or grand, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if planets < morrMinPlanets || planets > morrMaxPlanets {
			return clikit.Usagef("-planets must be in [%d, %d], got %d", morrMinPlanets, morrMaxPlanets, planets)
		}
		if rings < morrMinRings || rings > morrMaxRings {
			return clikit.Usagef("-rings must be in [%d, %d], got %d", morrMinRings, morrMaxRings, rings)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish == "" {
			finish = morrDefaultFinishForPreset(preset)
		} else {
			switch finish {
			case "brass", "bronze", "gold", "holo", "arcane":
			default:
				return clikit.Usagef("-finish must be brass, bronze, gold, holo, or arcane, got %q", finish)
			}
		}

		opts := morrOptions{
			Preset:  preset,
			Scale:   scale,
			Planets: planets,
			Rings:   rings,
			Glow:    glow,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := morrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := morrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshorrery"},
			morrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, planets=%d, rings=%d, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Planets, rep.Rings, rep.Glow, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func morrDefaultFinishForPreset(preset string) string {
	switch preset {
	case "armillary":
		return "bronze"
	case "holo":
		return "holo"
	case "arcane":
		return "arcane"
	default:
		return "brass"
	}
}

// morrSlots groups the 6 PBR material buckets for an orrery prop.
type morrSlots struct {
	metal   morrBuilder // brass/bronze/gold/holo/arcane arms, rings, arches, frame
	base    morrBuilder // mahogany, marble, obsidian, alloy, or stone pedestal
	core    morrBuilder // central glowing sun, astral crystal, or holographic star core
	planets morrBuilder // orbiting planet spheres and moons
	zodiac  morrBuilder // engraved zodiac horizon ring, degree ticks, Saturn ring, runes
	steel   morrBuilder // toothed spur gears, shafts, pins, crank spindle, fasteners
}

func morrBuild(opts morrOptions) (*scenemodel.Built, morrReport, error) {
	if opts.Scale <= 0 || math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) {
		return nil, morrReport{}, errors.New("gen mesh orrery: scale must be finite and > 0")
	}
	if opts.Planets < morrMinPlanets || opts.Planets > morrMaxPlanets {
		return nil, morrReport{}, fmt.Errorf("gen mesh orrery: planets must be in [%d, %d]", morrMinPlanets, morrMaxPlanets)
	}
	if opts.Rings < morrMinRings || opts.Rings > morrMaxRings {
		return nil, morrReport{}, fmt.Errorf("gen mesh orrery: rings must be in [%d, %d]", morrMinRings, morrMaxRings)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var s morrSlots

	switch opts.Preset {
	case "clockwork":
		morrBuildClockwork(&s, opts, rng)
	case "armillary":
		morrBuildArmillary(&s, opts, rng)
	case "holo":
		morrBuildHolo(&s, opts, rng)
	case "arcane":
		morrBuildArcane(&s, opts, rng)
	case "desk":
		morrBuildDesk(&s, opts, rng)
	case "grand":
		morrBuildGrand(&s, opts, rng)
	default:
		return nil, morrReport{}, fmt.Errorf("gen mesh orrery: unknown style %q", opts.Preset)
	}

	builders := []*morrBuilder{&s.metal, &s.base, &s.core, &s.planets, &s.zodiac, &s.steel}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, morrReport{}, errors.New("gen mesh orrery: generated empty geometry")
	}

	// Ground cleanly on y = 0 and apply uniform scale.
	for _, b := range builders {
		b.translateY(-minY)
		if opts.Scale != 1.0 {
			b.scaleUniform(opts.Scale)
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	for _, b := range builders {
		totalTris += len(b.idx) / 3
		for _, p := range b.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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

	mats := morrMaterials(opts.Preset, opts.Finish, opts.Glow)
	parts := make([]scenemodel.Part, 0, len(builders))
	matNames := make([]string, 0, len(builders))
	meshID := uint32(1)
	for i, b := range builders {
		if len(b.pos) == 0 || len(b.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       b.toMesh(),
			MeshID:     meshID,
			MaterialID: meshID,
			Material:   mats[i],
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		matNames = append(matNames, mats[i].Name)
		meshID++
	}

	nodeName := "orrery_" + opts.Preset
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, morrReport{}, fmt.Errorf("gen mesh orrery: attach node: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := morrReport{
		Preset:    opts.Preset,
		Finish:    opts.Finish,
		Scale:     opts.Scale,
		Planets:   opts.Planets,
		Rings:     opts.Rings,
		Glow:      opts.Glow,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: morrCleanVec3(bMin),
		BoundsMax: morrCleanVec3(bMax),
	}
	return built, rep, nil
}

func morrWriteGLB(outPath string, opts morrOptions) (morrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return morrReport{}, errors.New("gen mesh orrery: output path is required")
	}

	built, rep, err := morrBuild(opts)
	if err != nil {
		return morrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return morrReport{}, fmt.Errorf("gen mesh orrery: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return morrReport{}, fmt.Errorf("gen mesh orrery: mkdir: %w", err)
	}
	if err := morrWriteFileAtomic(outPath, glbBytes); err != nil {
		return morrReport{}, fmt.Errorf("gen mesh orrery: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func morrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshorrery-*.tmp")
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

// morrMaterials returns the 6 PBR materials ordered as:
// [0] metal, [1] base, [2] core, [3] planets, [4] zodiac, [5] steel.
func morrMaterials(preset, finish string, glow bool) [6]scenemodel.Material {
	metalCol := math3d.Vec4{X: 0.80, Y: 0.62, Z: 0.25, W: 1}
	metalMet := float32(0.90)
	metalRough := float32(0.24)
	var metalEmissive math3d.Vec3

	baseCol := math3d.Vec4{X: 0.24, Y: 0.11, Z: 0.07, W: 1} // mahogany
	baseMet := float32(0.06)
	baseRough := float32(0.42)

	coreCol := math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.24, W: 1}
	coreMet := float32(0.25)
	coreRough := float32(0.18)
	coreEmissive := math3d.Vec3{X: 2.2, Y: 1.5, Z: 0.35}

	planetCol := math3d.Vec4{X: 0.28, Y: 0.54, Z: 0.76, W: 1}
	planetMet := float32(0.12)
	planetRough := float32(0.48)
	var planetEmissive math3d.Vec3

	zodiacCol := math3d.Vec4{X: 0.86, Y: 0.74, Z: 0.44, W: 1}
	zodiacMet := float32(0.75)
	zodiacRough := float32(0.32)
	var zodiacEmissive math3d.Vec3

	steelCol := math3d.Vec4{X: 0.56, Y: 0.59, Z: 0.63, W: 1}
	steelMet := float32(0.92)
	steelRough := float32(0.28)

	// Preset-specific base material defaults.
	switch preset {
	case "armillary":
		baseCol = math3d.Vec4{X: 0.82, Y: 0.79, Z: 0.73, W: 1} // veined marble
		baseRough = 0.34
	case "grand":
		baseCol = math3d.Vec4{X: 0.58, Y: 0.55, Z: 0.50, W: 1} // carved limestone plinth
		baseRough = 0.68
	case "holo":
		baseCol = math3d.Vec4{X: 0.14, Y: 0.17, Z: 0.22, W: 1} // dark starship alloy
		baseMet = 0.78
		baseRough = 0.32
	case "arcane":
		baseCol = math3d.Vec4{X: 0.13, Y: 0.12, Z: 0.18, W: 1} // carved obsidian
		baseMet = 0.18
		baseRough = 0.30
	}

	// Apply surface finish overrides.
	switch finish {
	case "bronze":
		metalCol = math3d.Vec4{X: 0.58, Y: 0.41, Z: 0.24, W: 1}
		metalRough = 0.34
		zodiacCol = math3d.Vec4{X: 0.66, Y: 0.52, Z: 0.33, W: 1}
	case "gold":
		metalCol = math3d.Vec4{X: 0.94, Y: 0.76, Z: 0.28, W: 1}
		metalMet = 0.96
		metalRough = 0.18
		zodiacCol = math3d.Vec4{X: 0.96, Y: 0.84, Z: 0.46, W: 1}
	case "holo":
		metalCol = math3d.Vec4{X: 0.18, Y: 0.78, Z: 0.96, W: 1}
		metalMet = 0.35
		metalRough = 0.16
		coreCol = math3d.Vec4{X: 0.35, Y: 0.92, Z: 1.00, W: 1}
		coreEmissive = math3d.Vec3{X: 0.55, Y: 2.1, Z: 2.6}
		planetCol = math3d.Vec4{X: 0.40, Y: 0.86, Z: 1.00, W: 1}
		zodiacCol = math3d.Vec4{X: 0.25, Y: 0.85, Z: 0.98, W: 1}
		zodiacMet = 0.25
		zodiacRough = 0.18
		if glow {
			metalEmissive = math3d.Vec3{X: 0.10, Y: 0.52, Z: 0.72}
			planetEmissive = math3d.Vec3{X: 0.16, Y: 0.60, Z: 0.80}
			zodiacEmissive = math3d.Vec3{X: 0.12, Y: 0.58, Z: 0.76}
		}
	case "arcane":
		metalCol = math3d.Vec4{X: 0.88, Y: 0.71, Z: 0.30, W: 1}
		metalMet = 0.92
		metalRough = 0.22
		coreCol = math3d.Vec4{X: 0.66, Y: 0.42, Z: 1.00, W: 1}
		coreEmissive = math3d.Vec3{X: 1.45, Y: 0.70, Z: 2.60}
		planetCol = math3d.Vec4{X: 0.46, Y: 0.64, Z: 0.94, W: 1}
		zodiacCol = math3d.Vec4{X: 0.78, Y: 0.54, Z: 0.98, W: 1}
		if glow {
			zodiacEmissive = math3d.Vec3{X: 0.52, Y: 0.24, Z: 0.95}
		}
	}

	if !glow {
		coreEmissive = math3d.Vec3{}
		metalEmissive = math3d.Vec3{}
		planetEmissive = math3d.Vec3{}
		zodiacEmissive = math3d.Vec3{}
	}

	return [6]scenemodel.Material{
		{
			Name:      "orrery_metal_" + finish,
			BaseColor: metalCol,
			Metallic:  metalMet,
			Roughness: metalRough,
			Emissive:  metalEmissive,
		},
		{
			Name:      "orrery_base",
			BaseColor: baseCol,
			Metallic:  baseMet,
			Roughness: baseRough,
		},
		{
			Name:      "orrery_core",
			BaseColor: coreCol,
			Metallic:  coreMet,
			Roughness: coreRough,
			Emissive:  coreEmissive,
		},
		{
			Name:      "orrery_planets",
			BaseColor: planetCol,
			Metallic:  planetMet,
			Roughness: planetRough,
			Emissive:  planetEmissive,
		},
		{
			Name:      "orrery_zodiac",
			BaseColor: zodiacCol,
			Metallic:  zodiacMet,
			Roughness: zodiacRough,
			Emissive:  zodiacEmissive,
		},
		{
			Name:      "orrery_steel",
			BaseColor: steelCol,
			Metallic:  steelMet,
			Roughness: steelRough,
		},
	}
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// morrBuildClockwork builds an 18th-century brass-and-mahogany mechanical solar-system orrery.
func morrBuildClockwork(s *morrSlots, opts morrOptions, rng *rand.Rand) {
	// Turned mahogany pedestal and gear drum.
	drumProfile := [][2]float64{
		{0.34, 0.00},
		{0.34, 0.03},
		{0.30, 0.05},
		{0.26, 0.09},
		{0.22, 0.14},
		{0.24, 0.18},
		{0.27, 0.20},
		{0.27, 0.34},
		{0.29, 0.36},
		{0.26, 0.38},
	}
	s.base.addLathe(drumProfile, 32, 0)

	// Brass decorative drum trim rings.
	s.metal.addTorus([3]float64{0, 0.03, 0}, 0.335, 0.012, 0, 0, 32, 10)
	s.metal.addTorus([3]float64{0, 0.20, 0}, 0.275, 0.011, 0, 0, 32, 10)
	s.metal.addTorus([3]float64{0, 0.37, 0}, 0.282, 0.014, 0, 0, 32, 10)

	// Central exposed clockwork gear stack on steel shaft.
	s.steel.addCylinder([3]float64{0, 0.36, 0}, [3]float64{0, 0.72, 0}, 0.022, 0.018, 16, true, true)
	s.steel.addGear([3]float64{0, 0.41, 0}, 0.135, 0.020, 20, 0.024)
	s.steel.addGear([3]float64{0, 0.45, 0}, 0.105, 0.018, 16, 0.024)
	s.steel.addGear([3]float64{0, 0.49, 0}, 0.078, 0.016, 14, 0.022)
	// Offset idler spur gear meshing with the lower drum gear.
	s.steel.addGear([3]float64{0.195, 0.41, 0}, 0.062, 0.018, 12, 0.012)
	s.steel.addCylinder([3]float64{0.195, 0.36, 0}, [3]float64{0.195, 0.44, 0}, 0.011, 0.011, 12, true, true)

	// Hand crank mounted on the side of the drum.
	s.steel.addCylinder([3]float64{0.26, 0.27, 0}, [3]float64{0.35, 0.27, 0}, 0.012, 0.012, 12, true, true)
	s.metal.addBox([3]float64{0.355, 0.22, 0}, [3]float64{0.016, 0.11, 0.022}, 0)
	s.base.addCylinder([3]float64{0.36, 0.175, 0}, [3]float64{0.425, 0.175, 0}, 0.015, 0.018, 12, true, true)

	// Outer engraved zodiac horizon ring supported by 4 curved brass brackets.
	horizonY := 0.56
	horizonR := 0.52
	s.zodiac.addBandRing([3]float64{0, horizonY, 0}, horizonR-0.045, horizonR+0.045, 0.020, 0, 0, 48)
	morrAddZodiacTicks(&s.zodiac, [3]float64{0, horizonY + 0.012, 0}, horizonR, 12, 0.026, 0.008)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		morrAddCurvedArm(&s.metal, 0.27, 0.35, horizonR, horizonY-0.01, ang, 0.016, 10)
	}

	// Central glowing gilded sun sphere on brass finial stem.
	sunY := 0.78
	s.metal.addCylinder([3]float64{0, 0.50, 0}, [3]float64{0, sunY - 0.06, 0}, 0.032, 0.020, 16, true, true)
	s.core.addSphere([3]float64{0, sunY, 0}, 0.088, 24, 16)
	s.metal.addTorus([3]float64{0, sunY, 0}, 0.106, 0.007, 0.15, 0, 28, 8)

	// Cantilevered stepped brass arms and orbiting planets.
	morrAddPlanets(s, opts.Planets, [3]float64{0, sunY, 0}, 0.17, 0.48, 0.52, 0.022, 0.046, true, rng)

	// Inclined celestial guide rings.
	for i := 0; i < opts.Rings; i++ {
		t := float64(i) / float64(opts.Rings)
		r := 0.44 + t*0.14
		tiltX := 0.28 + t*0.55 + (rng.Float64()-0.5)*0.12
		tiltZ := (float64(i%2)*2 - 1) * (0.24 + t*0.32)
		s.metal.addTorus([3]float64{0, sunY, 0}, r, 0.009, tiltX, tiltZ, 40, 10)
	}
}

// morrBuildArmillary builds a grand celestial armillary sphere on a turned marble pedestal.
func morrBuildArmillary(s *morrSlots, opts morrOptions, rng *rand.Rand) {
	// Turned marble baluster pedestal.
	pedProfile := [][2]float64{
		{0.34, 0.00},
		{0.34, 0.04},
		{0.28, 0.07},
		{0.20, 0.12},
		{0.12, 0.22},
		{0.09, 0.34},
		{0.15, 0.46},
		{0.10, 0.58},
		{0.14, 0.64},
		{0.20, 0.68},
	}
	s.base.addLathe(pedProfile, 32, 0)

	// Brass collar and miniature indexing gear at pedestal capital.
	s.metal.addTorus([3]float64{0, 0.68, 0}, 0.19, 0.015, 0, 0, 32, 10)
	s.steel.addGear([3]float64{0, 0.71, 0}, 0.11, 0.018, 18, 0.025)

	center := [3]float64{0, 1.24, 0}
	outerR := 0.46

	// 4 curved cradle arms from pedestal capital to horizontal zodiac horizon ring.
	s.zodiac.addBandRing(center, outerR-0.015, outerR+0.055, 0.024, 0, 0, 48)
	morrAddZodiacTicks(&s.zodiac, [3]float64{0, center[1] + 0.014, 0}, outerR+0.02, 12, 0.028, 0.008)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		morrAddCurvedArm(&s.metal, 0.15, 0.68, outerR+0.02, center[1]-0.012, ang, 0.020, 12)
	}

	// Primary outer meridian ring (vertical) and wide inclined ecliptic zodiac band.
	s.metal.addBandRing(center, outerR-0.030, outerR, 0.024, math.Pi/2, 0, 48)
	s.zodiac.addBandRing(center, outerR-0.055, outerR-0.032, 0.068, 0.41, 0.18, 48)

	// Nested celestial armillary rings (meridians, tropics, colures).
	for i := 0; i < opts.Rings; i++ {
		frac := float64(i) / float64(opts.Rings)
		r := outerR - 0.07 - frac*0.13
		tiltX := math.Pi/2 - frac*0.95 + (rng.Float64()-0.5)*0.15
		tiltZ := frac * math.Pi * 0.65
		s.metal.addBandRing(center, r-0.016, r, 0.018, tiltX, tiltZ, 44)
	}

	// Tilted polar axis steel rod with brass finials.
	tilt := 23.5 * math.Pi / 180.0
	axisDir := [3]float64{math.Sin(tilt), math.Cos(tilt), 0}
	p0 := morrVecAdd(center, morrVecScale(axisDir, -(outerR+0.09)))
	p1 := morrVecAdd(center, morrVecScale(axisDir, outerR+0.11))
	s.steel.addCylinder(p0, p1, 0.010, 0.010, 12, true, true)
	s.metal.addSphere(p1, 0.024, 14, 10)
	s.metal.addSphere(p0, 0.020, 14, 10)

	// Central glowing sun/earth core sphere.
	s.core.addSphere(center, 0.082, 24, 16)

	// Inner orbiting celestial planets.
	morrAddPlanets(s, opts.Planets, center, 0.14, outerR-0.11, center[1]-0.18, 0.016, 0.032, false, rng)
}

// morrBuildHolo builds a sci-fi starship bridge holographic galactic orrery projector.
func morrBuildHolo(s *morrSlots, opts morrOptions, rng *rand.Rand) {
	// Octagonal chamfered alloy console pedestal.
	consoleProfile := [][2]float64{
		{0.46, 0.00},
		{0.46, 0.06},
		{0.40, 0.12},
		{0.34, 0.24},
		{0.32, 0.62},
		{0.42, 0.72},
		{0.44, 0.80},
		{0.38, 0.84},
		{0.26, 0.80},
	}
	s.base.addLathe(consoleProfile, 8, 0)

	// Emitter collar, calibration gear ring, and 4 sensor brackets around projector aperture.
	s.steel.addGear([3]float64{0, 0.81, 0}, 0.28, 0.020, 24, 0.19)
	s.core.addBandRing([3]float64{0, 0.825, 0}, 0.16, 0.24, 0.014, 0, 0, 32)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := math.Cos(ang) * 0.36
		pz := math.Sin(ang) * 0.36
		s.steel.addBox([3]float64{px, 0.86, pz}, [3]float64{0.055, 0.075, 0.030}, ang)
	}

	// Hovering holographic galactic core and projection beam cone.
	coreY := 1.38
	center := [3]float64{0, coreY, 0}
	s.core.addSphere(center, 0.095, 24, 16)
	s.core.addBandRing(center, 0.115, 0.175, 0.008, 0.18, -0.10, 36)
	s.metal.addCylinder([3]float64{0, 0.83, 0}, [3]float64{0, coreY - 0.10, 0}, 0.14, 0.025, 16, false, false)

	// Translucent-style concentric holographic orbital rings and outer telemetry ring.
	s.zodiac.addBandRing(center, 0.56, 0.60, 0.012, 0.08, 0, 48)
	morrAddZodiacTicks(&s.zodiac, [3]float64{0, coreY + 0.01, 0}, 0.58, 16, 0.024, 0.007)
	for i := 0; i < opts.Rings; i++ {
		t := float64(i) / float64(opts.Rings)
		r := 0.24 + t*0.30
		tiltX := 0.16 + t*0.52 + (rng.Float64()-0.5)*0.10
		tiltZ := (float64(i%2)*2 - 1) * (0.14 + t*0.28)
		s.metal.addTorus(center, r, 0.008, tiltX, tiltZ, 44, 8)
	}

	// Floating planet nodes with slender vertical holographic scan-pin stems.
	morrAddPlanets(s, opts.Planets, center, 0.21, 0.54, 0.84, 0.020, 0.044, false, rng)
}

// morrBuildArcane builds a wizard tower floating crystal-and-gold celestial orrery.
func morrBuildArcane(s *morrSlots, opts morrOptions, rng *rand.Rand) {
	// Stepped obsidian altar plinth.
	altarProfile := [][2]float64{
		{0.44, 0.00},
		{0.44, 0.08},
		{0.37, 0.08},
		{0.37, 0.16},
		{0.28, 0.20},
		{0.23, 0.54},
		{0.30, 0.64},
		{0.27, 0.68},
	}
	s.base.addLathe(altarProfile, 8, 0)

	// 4 gold-clawed corner pillars cradling the arcane containment ring.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		r0, r1 := 0.30, 0.38
		p0 := [3]float64{math.Cos(ang) * r0, 0.62, math.Sin(ang) * r0}
		p1 := [3]float64{math.Cos(ang) * r1, 0.96, math.Sin(ang) * r1}
		s.metal.addCylinder(p0, p1, 0.022, 0.010, 8, true, true)
		s.core.addOctaCrystal([3]float64{p1[0], p1[1] + 0.04, p1[2]}, 0.022, 0.045, 6)
	}

	// Steel astrolabe focus gear embedded at top of altar.
	s.steel.addGear([3]float64{0, 0.70, 0}, 0.16, 0.018, 18, 0.04)

	// Floating faceted astral crystal core.
	center := [3]float64{0, 1.32, 0}
	s.core.addOctaCrystal(center, 0.095, 0.175, 8)
	s.zodiac.addBandRing(center, 0.16, 0.20, 0.014, 0.30, -0.22, 36)

	// Floating rune-inscribed golden celestial rings.
	for i := 0; i < opts.Rings; i++ {
		t := float64(i) / float64(opts.Rings)
		r := 0.30 + t*0.24
		tiltX := 0.35 + t*0.85
		tiltZ := -0.25 + float64(i%2)*0.75 + (rng.Float64()-0.5)*0.15
		s.metal.addBandRing(center, r-0.018, r, 0.020, tiltX, tiltZ, 44)
		s.zodiac.addTorus(center, r+0.012, 0.006, tiltX, tiltZ, 44, 8)
	}

	// Outer horizontal rune ring with 12 raised glyphs.
	s.zodiac.addBandRing([3]float64{0, 0.96, 0}, 0.42, 0.48, 0.018, 0, 0, 48)
	morrAddZodiacTicks(&s.zodiac, [3]float64{0, 0.972, 0}, 0.45, 12, 0.026, 0.009)

	// Floating arcane planet orbs linked by golden ley-arcs.
	morrAddPlanets(s, opts.Planets, center, 0.24, 0.52, 0.96, 0.020, 0.040, false, rng)
}

// morrBuildDesk builds a compact antique brass desktop Earth-Moon-Sun tellurion orrery.
func morrBuildDesk(s *morrSlots, opts morrOptions, rng *rand.Rand) {
	// Weighted mahogany desk disc base and brass gear cup.
	baseProfile := [][2]float64{
		{0.18, 0.00},
		{0.18, 0.018},
		{0.16, 0.032},
		{0.12, 0.046},
		{0.10, 0.060},
		{0.11, 0.105},
		{0.10, 0.115},
	}
	s.base.addLathe(baseProfile, 28, 0)
	s.metal.addTorus([3]float64{0, 0.018, 0}, 0.178, 0.007, 0, 0, 28, 8)
	s.zodiac.addBandRing([3]float64{0, 0.052, 0}, 0.125, 0.172, 0.008, 0, 0, 36)
	morrAddZodiacTicks(&s.zodiac, [3]float64{0, 0.058, 0}, 0.148, 12, 0.012, 0.004)

	// Compact steel spur gears and brass thumb crank.
	s.steel.addCylinder([3]float64{0, 0.11, 0}, [3]float64{0, 0.28, 0}, 0.012, 0.009, 14, true, true)
	s.steel.addGear([3]float64{0, 0.135, 0}, 0.068, 0.012, 16, 0.014)
	s.steel.addGear([3]float64{0, 0.160, 0}, 0.048, 0.010, 14, 0.012)
	s.steel.addCylinder([3]float64{0.105, 0.085, 0}, [3]float64{0.165, 0.085, 0}, 0.007, 0.007, 10, true, true)
	s.metal.addBox([3]float64{0.168, 0.062, 0}, [3]float64{0.010, 0.055, 0.012}, 0)
	s.base.addCylinder([3]float64{0.172, 0.040, 0}, [3]float64{0.205, 0.040, 0}, 0.009, 0.010, 10, true, true)

	// Central glowing sun sphere.
	sunY := 0.31
	center := [3]float64{0, sunY, 0}
	s.core.addSphere(center, 0.044, 20, 14)

	// Compact cantilevered arms and planets.
	morrAddPlanets(s, opts.Planets, center, 0.095, 0.24, 0.17, 0.012, 0.025, true, rng)

	// Compact inclined brass hoops.
	for i := 0; i < opts.Rings; i++ {
		t := float64(i) / float64(opts.Rings)
		r := 0.22 + t*0.06
		tiltX := 0.25 + t*0.60 + (rng.Float64()-0.5)*0.10
		tiltZ := (float64(i%2)*2 - 1) * (0.20 + t*0.30)
		s.metal.addTorus(center, r, 0.005, tiltX, tiltZ, 36, 8)
	}
}

// morrBuildGrand builds a monumental floor-standing observatory hall orrery.
func morrBuildGrand(s *morrSlots, opts morrOptions, rng *rand.Rand) {
	// Multi-tiered octagonal stepped stone plinth.
	plinthProfile := [][2]float64{
		{1.35, 0.00},
		{1.35, 0.18},
		{1.15, 0.18},
		{1.15, 0.36},
		{0.92, 0.36},
		{0.88, 0.56},
		{0.62, 0.64},
		{0.58, 1.02},
		{0.68, 1.10},
		{0.62, 1.16},
	}
	s.base.addLathe(plinthProfile, 8, 0)

	// Brass inlay trim rings around the stepped plinth.
	s.metal.addTorus([3]float64{0, 0.18, 0}, 1.34, 0.022, 0, 0, 32, 10)
	s.metal.addTorus([3]float64{0, 0.36, 0}, 1.14, 0.022, 0, 0, 32, 10)
	s.metal.addTorus([3]float64{0, 1.12, 0}, 0.67, 0.026, 0, 0, 32, 10)

	// Monumental exposed gear carousel in the lower chamber.
	s.steel.addCylinder([3]float64{0, 1.12, 0}, [3]float64{0, 2.05, 0}, 0.065, 0.050, 18, true, true)
	s.steel.addGear([3]float64{0, 1.24, 0}, 0.42, 0.050, 24, 0.07)
	s.steel.addGear([3]float64{0, 1.36, 0}, 0.32, 0.045, 20, 0.07)
	s.steel.addGear([3]float64{0, 1.48, 0}, 0.24, 0.040, 16, 0.06)
	s.steel.addGear([3]float64{0.58, 1.24, 0}, 0.18, 0.045, 14, 0.03)
	s.steel.addCylinder([3]float64{0.58, 1.10, 0}, [3]float64{0.58, 1.34, 0}, 0.028, 0.028, 12, true, true)

	// Massive gallery zodiac horizon ring supported by 4 stone-and-brass buttress piers.
	centerY := 2.08
	center := [3]float64{0, centerY, 0}
	archR := 1.28
	s.zodiac.addBandRing([3]float64{0, 1.62, 0}, archR-0.10, archR+0.10, 0.055, 0, 0, 56)
	morrAddZodiacTicks(&s.zodiac, [3]float64{0, 1.652, 0}, archR, 12, 0.068, 0.020)

	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		px := math.Cos(ang) * (archR - 0.02)
		pz := math.Sin(ang) * (archR - 0.02)
		s.base.addCylinder([3]float64{px * 0.85, 0.36, pz * 0.85}, [3]float64{px, 1.60, pz}, 0.10, 0.075, 10, true, true)
		s.metal.addTorus([3]float64{px, 1.58, pz}, 0.088, 0.018, 0, 0, 16, 8)
	}

	// Massive concentric arched brass meridian ribs soaring to a crowning zenith finial.
	for i := 0; i < opts.Rings; i++ {
		ang := float64(i) * math.Pi / float64(opts.Rings)
		r := archR - float64(i%2)*0.07
		morrAddArchRib(&s.metal, [3]float64{0, 1.62, 0}, r, 0.036, ang, 32, 10)
	}
	zenithY := 1.62 + archR
	s.metal.addTorus([3]float64{0, zenithY, 0}, 0.14, 0.022, 0, 0, 24, 8)
	s.metal.addCylinder([3]float64{0, zenithY, 0}, [3]float64{0, zenithY + 0.32, 0}, 0.045, 0.008, 14, true, true)
	s.core.addSphere([3]float64{0, zenithY + 0.34, 0}, 0.055, 16, 12)

	// Radiant central sun sphere.
	s.core.addSphere(center, 0.21, 28, 18)
	s.metal.addTorus(center, 0.26, 0.015, 0.22, -0.14, 32, 10)

	// Sweeping grand planetary arms, planets, moons, and Saturn ring.
	morrAddPlanets(s, opts.Planets, center, 0.42, 1.12, 1.54, 0.052, 0.115, true, rng)
}

// morrAddPlanets places N orbiting planets with cantilevered arms (or vertical stems),
// a moon on the terrestrial planet, and a tilted Saturn ring on an outer gas giant.
func morrAddPlanets(
	s *morrSlots,
	count int,
	sunCenter [3]float64,
	minOrbitR, maxOrbitR float64,
	armBaseY float64,
	minPlanetR, maxPlanetR float64,
	cantilevered bool,
	rng *rand.Rand,
) {
	if count < 1 {
		return
	}
	// Pick one outer planet to wear a prominent Saturn ring.
	saturnIdx := count - 2
	if saturnIdx < 1 {
		saturnIdx = count - 1
	}
	earthIdx := 1
	if count >= 4 {
		earthIdx = 2
	}

	// Normalized relative planet size profile (inner rocky -> gas giants -> ice giant).
	sizeCurve := [8]float64{0.38, 0.60, 0.64, 0.50, 1.00, 0.88, 0.72, 0.68}

	for i := 0; i < count; i++ {
		frac := 0.0
		if count > 1 {
			frac = float64(i) / float64(count-1)
		}
		orbitR := minOrbitR + frac*(maxOrbitR-minOrbitR)
		// Golden-angle spread plus deterministic seed jitter prevents clumping.
		angle := float64(i)*2.399963229728653 + rng.Float64()*0.45
		elev := (rng.Float64() - 0.5) * (maxOrbitR - minOrbitR) * 0.18
		py := sunCenter[1] + elev
		px := sunCenter[0] + math.Cos(angle)*orbitR
		pz := sunCenter[2] + math.Sin(angle)*orbitR

		pR := minPlanetR + sizeCurve[i%len(sizeCurve)]*(maxPlanetR-minPlanetR)
		s.planets.addSphere([3]float64{px, py, pz}, pR, 18, 12)

		// Support structure connecting planet to central shaft or projector base.
		if cantilevered {
			sleeveY := armBaseY + frac*(sunCenter[1]-armBaseY)*0.55
			armThick := math.Max(0.005, minPlanetR*0.42)
			morrAddCurvedArm(&s.metal, 0.015, sleeveY, orbitR, py-pR*1.45, angle, armThick, 8)
			// Slender steel support pin from arm tip to planet south pole.
			s.steel.addCylinder(
				[3]float64{px, py - pR*1.50, pz},
				[3]float64{px, py - pR*0.85, pz},
				armThick*0.48, armThick*0.42, 8, true, true,
			)
		} else {
			stemR := math.Max(0.004, minPlanetR*0.24)
			s.steel.addCylinder(
				[3]float64{px, armBaseY, pz},
				[3]float64{px, py - pR*0.90, pz},
				stemR, stemR*0.75, 8, true, true,
			)
		}

		// Add a tiny orbiting moon on the terrestrial planet.
		if i == earthIdx {
			mAng := angle + 1.15
			mDist := pR * 2.15
			mx := px + math.Cos(mAng)*mDist
			mz := pz + math.Sin(mAng)*mDist
			my := py + pR*0.35
			s.planets.addSphere([3]float64{mx, my, mz}, pR*0.32, 10, 8)
			s.steel.addCylinder([3]float64{px, py, pz}, [3]float64{mx, my, mz}, pR*0.09, pR*0.07, 6, true, true)
		}

		// Add a tilted Saturn ring on the ringed gas giant.
		if i == saturnIdx {
			s.zodiac.addBandRing(
				[3]float64{px, py, pz},
				pR*1.38,
				pR*2.15,
				math.Max(0.003, pR*0.10),
				0.42,
				-0.24,
				32,
			)
		}
	}
}

// morrAddZodiacTicks places raised degree/zodiac division bars around a horizontal ring.
func morrAddZodiacTicks(b *morrBuilder, center [3]float64, radius float64, count int, length, height float64) {
	for i := 0; i < count; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(count)
		px := center[0] + math.Cos(ang)*radius
		pz := center[2] + math.Sin(ang)*radius
		b.addBox([3]float64{px, center[1], pz}, [3]float64{length, height, height * 1.1}, ang)
	}
}

// morrAddCurvedArm sweeps a cantilevered S-curved brass rod from (rStart, yStart) out to (rEnd, yEnd) at yaw angle.
func morrAddCurvedArm(b *morrBuilder, rStart, yStart, rEnd, yEnd, angle, thickness float64, segs int) {
	if segs < 2 {
		segs = 2
	}
	ca, sa := math.Cos(angle), math.Sin(angle)
	prev := [3]float64{ca * rStart, yStart, sa * rStart}
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		// Smooth S-curve elevation transition.
		sCurve := t * t * (3.0 - 2.0*t)
		r := rStart + (rEnd-rStart)*t
		y := yStart + (yEnd-yStart)*sCurve
		curr := [3]float64{ca * r, y, sa * r}
		r0 := thickness * (1.0 - 0.25*float64(i-1)/float64(segs))
		r1 := thickness * (1.0 - 0.25*t)
		b.addCylinder(prev, curr, r0, r1, 8, i == 1, i == segs)
		prev = curr
	}
}

// morrAddArchRib sweeps a semicircular vertical meridian arch rib above center rotated by angleY around Y.
func morrAddArchRib(b *morrBuilder, center [3]float64, radius, tubeR, angleY float64, segs, tubeSegs int) {
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	ca, sa := math.Cos(angleY), math.Sin(angleY)
	grid := make([][]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * math.Pi // 0..pi arch from +dir over top to -dir
		ct, st := math.Cos(theta), math.Sin(theta)
		ringCenter := [3]float64{
			center[0] + ca*ct*radius,
			center[1] + st*radius,
			center[2] + sa*ct*radius,
		}
		radDir := [3]float64{ca * ct, st, sa * ct}
		sideDir := [3]float64{-sa, 0, ca}
		row := make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := morrVecAdd(morrVecScale(radDir, cp), morrVecScale(sideDir, sp))
			p := morrVecAdd(ringCenter, morrVecScale(n, tubeR))
			row[j] = b.addVert(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			v00 := grid[i][j]
			v10 := grid[i+1][j]
			v01 := grid[i][j+1]
			v11 := grid[i+1][j+1]
			b.addTri(v00, v10, v01)
			b.addTri(v10, v11, v01)
		}
	}
}

// -----------------------------------------------------------------------------
// Low-level procedural mesh builder
// -----------------------------------------------------------------------------

type morrBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *morrBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = morrVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *morrBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *morrBuilder) addQuad(a, c, d, e uint32) {
	b.addTri(a, c, d)
	b.addTri(a, d, e)
}

func (b *morrBuilder) translateY(dy float64) {
	dy32 := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += dy32
	}
}

func (b *morrBuilder) scaleUniform(s float64) {
	s32 := float32(s)
	for i := range b.pos {
		b.pos[i].X *= s32
		b.pos[i].Y *= s32
		b.pos[i].Z *= s32
	}
}

func (b *morrBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

func (b *morrBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := -u * 2.0 * math.Pi
			n := [3]float64{sp * math.Cos(theta), cp, sp * math.Sin(theta)}
			p := morrVecAdd(center, morrVecScale(n, radius))
			row[sl] = b.addVert(p, n, u, v)
		}
		grid[st] = row
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			v00 := grid[st][sl]
			v10 := grid[st][sl+1]
			v01 := grid[st+1][sl]
			v11 := grid[st+1][sl+1]
			if st > 0 {
				b.addTri(v00, v01, v10)
			}
			if st < stacks-1 {
				b.addTri(v10, v01, v11)
			}
		}
	}
}

func (b *morrBuilder) addOctaCrystal(center [3]float64, radius, halfHeight float64, sides int) {
	if sides < 4 {
		sides = 4
	}
	top := [3]float64{center[0], center[1] + halfHeight, center[2]}
	bot := [3]float64{center[0], center[1] - halfHeight, center[2]}
	for i := 0; i < sides; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(sides)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(sides)
		p0 := [3]float64{center[0] + math.Cos(a0)*radius, center[1], center[2] + math.Sin(a0)*radius}
		p1 := [3]float64{center[0] + math.Cos(a1)*radius, center[1], center[2] + math.Sin(a1)*radius}

		// Upper facet.
		nUp := morrVecNorm(morrVecCross(morrVecSub(p1, top), morrVecSub(p0, top)))
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		vTop := b.addVert(top, nUp, (u0+u1)*0.5, 0)
		v0 := b.addVert(p0, nUp, u0, 0.5)
		v1 := b.addVert(p1, nUp, u1, 0.5)
		b.addTri(vTop, v1, v0)

		// Lower facet.
		nDn := morrVecNorm(morrVecCross(morrVecSub(p0, bot), morrVecSub(p1, bot)))
		vBot := b.addVert(bot, nDn, (u0+u1)*0.5, 1)
		v2 := b.addVert(p0, nDn, u0, 0.5)
		v3 := b.addVert(p1, nDn, u1, 0.5)
		b.addTri(vBot, v2, v3)
	}
}

func (b *morrBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 4 {
		sides = 4
	}
	axis := morrVecSub(p1, p0)
	length := morrVecLen(axis)
	if length < 1e-8 {
		return
	}
	up := morrVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(morrVecDot(up, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	tX := morrVecNorm(morrVecCross(ref, up))
	tZ := morrVecCross(up, tX)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, sides+1)
	ring1 := make([]uint32, sides+1)
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := morrVecAdd(morrVecScale(tX, ca), morrVecScale(tZ, sa))
		n := morrVecNorm(morrVecAdd(rad, morrVecScale(up, slope)))
		ring0[i] = b.addVert(morrVecAdd(p0, morrVecScale(rad, r0)), n, u, 0)
		ring1[i] = b.addVert(morrVecAdd(p1, morrVecScale(rad, r1)), n, u, 1)
	}
	for i := 0; i < sides; i++ {
		b.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		nDown := morrVecScale(up, -1)
		cID := b.addVert(p0, nDown, 0.5, 0.5)
		capVerts := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := morrVecAdd(morrVecScale(tX, ca), morrVecScale(tZ, sa))
			capVerts[i] = b.addVert(morrVecAdd(p0, morrVecScale(rad, r0)), nDown, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cID := b.addVert(p1, up, 0.5, 0.5)
		capVerts := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := morrVecAdd(morrVecScale(tX, ca), morrVecScale(tZ, sa))
			capVerts[i] = b.addVert(morrVecAdd(p1, morrVecScale(rad, r1)), up, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, capVerts[i], capVerts[i+1])
		}
	}
}

func (b *morrBuilder) addLathe(profile [][2]float64, sides int, yOffset float64) {
	if len(profile) < 2 || sides < 4 {
		return
	}
	nPts := len(profile)
	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		r := profile[i][0]
		y := profile[i][1] + yOffset
		v := float64(i) / float64(nPts-1)

		// Compute smooth profile normal in (r, y) plane.
		var dr, dy float64
		if i == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if i == nPts-1 {
			dr = profile[nPts-1][0] - profile[nPts-2][0]
			dy = profile[nPts-1][1] - profile[nPts-2][1]
		} else {
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		nr, ny := dy, -dr
		if math.Hypot(nr, ny) < 1e-8 {
			nr, ny = 1, 0
		}

		row := make([]uint32, sides+1)
		for j := 0; j <= sides; j++ {
			u := float64(j) / float64(sides)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := [3]float64{ca * r, y, sa * r}
			n := [3]float64{ca * nr, ny, sa * nr}
			row[j] = b.addVert(p, n, u, v)
		}
		rings[i] = row
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < sides; j++ {
			b.addQuad(rings[i][j], rings[i+1][j], rings[i+1][j+1], rings[i][j+1])
		}
	}

	// Cap bottom and top if open.
	if rBot := profile[0][0]; rBot > 1e-6 {
		yBot := profile[0][1] + yOffset
		cID := b.addVert([3]float64{0, yBot, 0}, [3]float64{0, -1, 0}, 0.5, 0.5)
		capV := make([]uint32, sides+1)
		for j := 0; j <= sides; j++ {
			ang := float64(j) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			capV[j] = b.addVert([3]float64{ca * rBot, yBot, sa * rBot}, [3]float64{0, -1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < sides; j++ {
			b.addTri(cID, capV[j], capV[j+1])
		}
	}
	if rTop := profile[nPts-1][0]; rTop > 1e-6 {
		yTop := profile[nPts-1][1] + yOffset
		cID := b.addVert([3]float64{0, yTop, 0}, [3]float64{0, 1, 0}, 0.5, 0.5)
		capV := make([]uint32, sides+1)
		for j := 0; j <= sides; j++ {
			ang := float64(j) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			capV[j] = b.addVert([3]float64{ca * rTop, yTop, sa * rTop}, [3]float64{0, 1, 0}, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < sides; j++ {
			b.addTri(cID, capV[j+1], capV[j])
		}
	}
}

func (b *morrBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltZ float64, segs, tubeSegs int) {
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	grid := make([][]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			localP := [3]float64{
				(majorR + minorR*cp) * ct,
				minorR * sp,
				(majorR + minorR*cp) * st,
			}
			localN := [3]float64{cp * ct, sp, cp * st}
			p := morrVecAdd(center, morrRotateXZ(localP, tiltX, tiltZ))
			n := morrRotateXZ(localN, tiltX, tiltZ)
			row[j] = b.addVert(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			b.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

func (b *morrBuilder) addBandRing(center [3]float64, innerR, outerR, height, tiltX, tiltZ float64, segs int) {
	if segs < 8 || outerR <= innerR || height <= 0 {
		return
	}
	hh := height * 0.5
	// Build 4 strips: outer wall, inner wall, top face, bottom face.
	addStrip := func(rA, yA, rB, yB float64, localN [3]float64, radialN float64) {
		rowA := make([]uint32, segs+1)
		rowB := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nLoc := localN
			if radialN != 0 {
				nLoc = [3]float64{ca * radialN, 0, sa * radialN}
			}
			n := morrRotateXZ(nLoc, tiltX, tiltZ)
			pA := morrVecAdd(center, morrRotateXZ([3]float64{ca * rA, yA, sa * rA}, tiltX, tiltZ))
			pB := morrVecAdd(center, morrRotateXZ([3]float64{ca * rB, yB, sa * rB}, tiltX, tiltZ))
			rowA[i] = b.addVert(pA, n, u, 0)
			rowB[i] = b.addVert(pB, n, u, 1)
		}
		for i := 0; i < segs; i++ {
			b.addQuad(rowA[i], rowB[i], rowB[i+1], rowA[i+1])
		}
	}

	addStrip(outerR, -hh, outerR, hh, [3]float64{}, 1)          // outer
	addStrip(innerR, hh, innerR, -hh, [3]float64{}, -1)         // inner
	addStrip(outerR, hh, innerR, hh, [3]float64{0, 1, 0}, 0)    // top
	addStrip(innerR, -hh, outerR, -hh, [3]float64{0, -1, 0}, 0) // bottom
}

func (b *morrBuilder) addGear(center [3]float64, pitchR, thickness float64, teeth int, boreR float64) {
	if teeth < 6 {
		teeth = 6
	}
	if boreR >= pitchR*0.7 {
		boreR = pitchR * 0.4
	}
	rootR := pitchR * 0.88
	b.addBandRing(center, boreR, rootR, thickness, 0, 0, teeth*2)

	// Extruded gear teeth around the perimeter.
	toothLen := pitchR * 0.22
	toothW := (2.0 * math.Pi * pitchR / float64(teeth)) * 0.46
	for i := 0; i < teeth; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(teeth)
		rMid := rootR + toothLen*0.42
		px := center[0] + math.Cos(ang)*rMid
		pz := center[2] + math.Sin(ang)*rMid
		b.addBox([3]float64{px, center[1], pz}, [3]float64{toothLen, thickness * 0.96, toothW}, ang)
	}
}

func (b *morrBuilder) addBox(center, size [3]float64, rotY float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cy, sy := math.Cos(rotY), math.Sin(rotY)
	rot := func(v [3]float64) [3]float64 {
		return [3]float64{
			v[0]*cy - v[2]*sy,
			v[1],
			v[0]*sy + v[2]*cy,
		}
	}
	xf := func(v [3]float64) [3]float64 {
		return morrVecAdd(center, rot(v))
	}

	faces := [6]struct {
		n [3]float64
		v [4][3]float64
	}{
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}, {hx, -hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}, {-hx, -hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, -hz}, {-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, hz}, {-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}}},
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		n := rot(f.n)
		var ids [4]uint32
		for k := 0; k < 4; k++ {
			ids[k] = b.addVert(xf(f.v[k]), n, uvs[k][0], uvs[k][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

// -----------------------------------------------------------------------------
// Vector math helpers
// -----------------------------------------------------------------------------

func morrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func morrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func morrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func morrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func morrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func morrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func morrVecNorm(a [3]float64) [3]float64 {
	l := morrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func morrRotateXZ(v [3]float64, tiltX, tiltZ float64) [3]float64 {
	if tiltX != 0 {
		cx, sx := math.Cos(tiltX), math.Sin(tiltX)
		v = [3]float64{
			v[0],
			v[1]*cx - v[2]*sx,
			v[1]*sx + v[2]*cx,
		}
	}
	if tiltZ != 0 {
		cz, sz := math.Cos(tiltZ), math.Sin(tiltZ)
		v = [3]float64{
			v[0]*cz - v[1]*sz,
			v[0]*sz + v[1]*cz,
			v[2],
		}
	}
	return v
}

func morrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}
