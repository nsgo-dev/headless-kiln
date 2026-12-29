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

var MeshtrafficlightCommand = &clikit.Command{
	Name:    "meshtrafficlight",
	Summary: "Generate procedural urban traffic signal mast-arm, pedestrian crosswalk, European post, railroad crossing, racing gantry, and cyberpunk pylon GLBs",
	Define:  mtrlDefine,
}

const (
	mtrlDefaultPreset = "mastarm"
	mtrlDefaultScale  = 1.0
	mtrlDefaultState  = "green"
	mtrlDefaultArmLen = 5.5
	mtrlDefaultPed    = true
	mtrlDefaultSeed   = int64(1)

	mtrlMinScale  = 0.05
	mtrlMaxScale  = 20.0
	mtrlMinArmLen = 1.0
	mtrlMaxArmLen = 15.0
)

type mtrlOptions struct {
	Preset string
	Scale  float64
	State  string
	ArmLen float64
	Ped    bool
	Color  string
	Seed   int64
}

type mtrlReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	State     string     `json:"state"`
	ArmLen    float64    `json:"armLen"`
	Ped       bool       `json:"ped"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtrlResult struct {
	clikit.Result
	mtrlReport
}

func mtrlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		state   string
		armLen  float64
		ped     bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtrlDefaultPreset, "signal `style`: mastarm, pedestrian, european, railroad, racing, or cyber; kiln gen mesh levelcrossing is the full version of railroad, with an arm that lifts")
	fs.Float64Var(&scale, "scale", mtrlDefaultScale, "uniform output `scale` multiplier (0.05..20.0)")
	fs.StringVar(&state, "state", mtrlDefaultState, "active lamp `state`: red, yellow, green, or off")
	fs.Float64Var(&armLen, "arm-len", mtrlDefaultArmLen, "cantilever mast-arm, gate, or gantry span `length` in meters (1.0..15.0)")
	fs.BoolVar(&ped, "ped", mtrlDefaultPed, "include lower pedestrian crosswalk signal box and push-button where applicable")
	fs.StringVar(&color, "color", "", "housing/finish `color` scheme: yellow, black, galvanized, green, or cyber (empty uses style default)")
	fs.Int64Var(&seed, "seed", mtrlDefaultSeed, "deterministic PRNG `seed` for hardware and detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh trafficlight takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh trafficlight needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "mastarm", "pedestrian", "european", "railroad", "racing", "cyber":
		default:
			return clikit.Usagef("-style must be mastarm, pedestrian, european, railroad, racing, or cyber, got %q", preset)
		}

		if !mtrlIsFinite(scale) || scale < mtrlMinScale || scale > mtrlMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.2f, %.1f], got %v", mtrlMinScale, mtrlMaxScale, scale)
		}

		state = strings.ToLower(strings.TrimSpace(state))
		switch state {
		case "red", "yellow", "green", "off":
		default:
			return clikit.Usagef("-state must be red, yellow, green, or off, got %q", state)
		}

		if !mtrlIsFinite(armLen) || armLen < mtrlMinArmLen || armLen > mtrlMaxArmLen {
			return clikit.Usagef("-arm-len must be finite and in [%.1f, %.1f], got %v", mtrlMinArmLen, mtrlMaxArmLen, armLen)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "yellow", "black", "galvanized", "green", "cyber":
		default:
			return clikit.Usagef("-color must be yellow, black, galvanized, green, or cyber, got %q", color)
		}

		opts := mtrlOptions{
			Preset: preset,
			Scale:  scale,
			State:  state,
			ArmLen: armLen,
			Ped:    ped,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mtrlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrlResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshtrafficlight"},
			mtrlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, state=%s, color=%s, scale=%.2f, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.State, rep.Color, rep.Scale, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mtrlNormalizedOpts struct {
	preset string
	scale  float64
	state  string
	armLen float64
	ped    bool
	color  string
	seed   int64
}

func mtrlDefaultColorForPreset(preset string) string {
	switch preset {
	case "european", "racing":
		return "black"
	case "railroad":
		return "galvanized"
	case "cyber":
		return "cyber"
	default:
		return "yellow"
	}
}

func mtrlNormalizeOptions(opts mtrlOptions) (mtrlNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtrlDefaultPreset
	}
	switch preset {
	case "mastarm", "pedestrian", "european", "railroad", "racing", "cyber":
	default:
		return mtrlNormalizedOpts{}, fmt.Errorf("gen mesh trafficlight: unsupported style %q", opts.Preset)
	}

	if !mtrlIsFinite(opts.Scale) || opts.Scale < mtrlMinScale || opts.Scale > mtrlMaxScale {
		return mtrlNormalizedOpts{}, fmt.Errorf("gen mesh trafficlight: scale must be finite and in [%.2f, %.1f], got %v", mtrlMinScale, mtrlMaxScale, opts.Scale)
	}

	state := strings.ToLower(strings.TrimSpace(opts.State))
	if state == "" {
		state = mtrlDefaultState
	}
	switch state {
	case "red", "yellow", "green", "off":
	default:
		return mtrlNormalizedOpts{}, fmt.Errorf("gen mesh trafficlight: unsupported state %q", opts.State)
	}

	if !mtrlIsFinite(opts.ArmLen) || opts.ArmLen < mtrlMinArmLen || opts.ArmLen > mtrlMaxArmLen {
		return mtrlNormalizedOpts{}, fmt.Errorf("gen mesh trafficlight: arm-len must be finite and in [%.1f, %.1f], got %v", mtrlMinArmLen, mtrlMaxArmLen, opts.ArmLen)
	}

	color := strings.ToLower(strings.TrimSpace(opts.Color))
	if color == "" {
		color = mtrlDefaultColorForPreset(preset)
	}
	switch color {
	case "yellow", "black", "galvanized", "green", "cyber":
	default:
		return mtrlNormalizedOpts{}, fmt.Errorf("gen mesh trafficlight: unsupported color %q", opts.Color)
	}

	return mtrlNormalizedOpts{
		preset: preset,
		scale:  opts.Scale,
		state:  state,
		armLen: opts.ArmLen,
		ped:    opts.Ped,
		color:  color,
		seed:   opts.Seed,
	}, nil
}

type mtrlSlot int

const (
	mtrlSlotPole mtrlSlot = iota
	mtrlSlotHousing
	mtrlSlotBase
	mtrlSlotSign
	mtrlSlotRed
	mtrlSlotYellow
	mtrlSlotGreen
	mtrlSlotAccent
	mtrlSlotCount
)

type mtrlMats struct {
	slots [mtrlSlotCount]*mtrlSubmesh
}

func mtrlNewMats() *mtrlMats {
	m := &mtrlMats{}
	for i := range m.slots {
		m.slots[i] = &mtrlSubmesh{}
	}
	return m
}

func mtrlBuild(opts mtrlOptions) (*scenemodel.Built, mtrlReport, error) {
	cfg, err := mtrlNormalizeOptions(opts)
	if err != nil {
		return nil, mtrlReport{}, err
	}

	mats := mtrlNewMats()
	rng := mtrlNewRNG(cfg.seed)

	switch cfg.preset {
	case "mastarm":
		mtrlBuildMastArm(cfg, rng, mats)
	case "pedestrian":
		mtrlBuildPedestrian(cfg, rng, mats)
	case "european":
		mtrlBuildEuropean(cfg, rng, mats)
	case "railroad":
		mtrlBuildRailroad(cfg, rng, mats)
	case "racing":
		mtrlBuildRacing(cfg, rng, mats)
	case "cyber":
		mtrlBuildCyber(cfg, rng, mats)
	}

	allSubmeshes := mats.slots[:]
	bMin, bMax := mtrlCombinedBounds(allSubmeshes)
	if bMax[1]-bMin[1] <= 1e-9 {
		return nil, mtrlReport{}, fmt.Errorf("gen mesh trafficlight: style %q produced degenerate geometry", cfg.preset)
	}
	shiftY := -bMin[1]
	for _, sm := range allSubmeshes {
		sm.groundAndScale(shiftY, cfg.scale)
	}

	pbrMats := mtrlBuildMaterials(cfg)
	parts := make([]scenemodel.Part, 0, mtrlSlotCount)
	matNames := make([]string, 0, mtrlSlotCount)
	for i, sm := range allSubmeshes {
		if len(sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   pbrMats[i],
		})
		matNames = append(matNames, pbrMats[i].Name)
	}
	if len(parts) == 0 {
		return nil, mtrlReport{}, fmt.Errorf("gen mesh trafficlight: style %q produced no geometry", cfg.preset)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("trafficlight")
	if err := root.AddChild(node); err != nil {
		return nil, mtrlReport{}, fmt.Errorf("gen mesh trafficlight: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"trafficlight": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "trafficlight",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax = mtrlCombinedBounds(allSubmeshes)

	rep := mtrlReport{
		Preset:    cfg.preset,
		Scale:     cfg.scale,
		State:     cfg.state,
		ArmLen:    cfg.armLen,
		Ped:       cfg.ped,
		Color:     cfg.color,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mtrlCleanVec3(bMin),
		BoundsMax: mtrlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtrlWriteGLB(outPath string, opts mtrlOptions) (mtrlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtrlReport{}, errors.New("gen mesh trafficlight: output path is required")
	}

	built, rep, err := mtrlBuild(opts)
	if err != nil {
		return mtrlReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtrlReport{}, fmt.Errorf("gen mesh trafficlight: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtrlReport{}, fmt.Errorf("gen mesh trafficlight: mkdir: %w", err)
	}
	if err := mtrlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtrlReport{}, fmt.Errorf("gen mesh trafficlight: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mtrlBuildMaterials(cfg mtrlNormalizedOpts) [mtrlSlotCount]scenemodel.Material {
	// Pole finish
	poleColor := mtrlSRGB(0.68, 0.71, 0.74)
	poleRough, poleMetal := float32(0.36), float32(0.84)

	// Signal housing finish
	housingColor := mtrlSRGB(0.89, 0.67, 0.08)
	housingRough, housingMetal := float32(0.42), float32(0.12)

	// Base pedestal / flange
	baseColor := mtrlSRGB(0.46, 0.47, 0.49)
	baseRough, baseMetal := float32(0.86), float32(0.08)

	// Street sign / crossbuck blade
	signColor := mtrlSRGB(0.10, 0.42, 0.22)
	signRough, signMetal := float32(0.38), float32(0.15)
	if cfg.preset == "railroad" || cfg.preset == "racing" {
		signColor = mtrlSRGB(0.92, 0.93, 0.94)
		signRough = 0.30
		signMetal = 0.08
	} else if cfg.preset == "cyber" {
		signColor = mtrlSRGB(0.07, 0.14, 0.22)
		signRough = 0.22
		signMetal = 0.45
	}

	switch cfg.color {
	case "black":
		poleColor = mtrlSRGB(0.16, 0.17, 0.19)
		poleRough, poleMetal = 0.44, 0.62
		housingColor = mtrlSRGB(0.11, 0.12, 0.14)
		housingRough, housingMetal = 0.46, 0.18
	case "galvanized":
		poleColor = mtrlSRGB(0.74, 0.77, 0.80)
		poleRough, poleMetal = 0.32, 0.88
		housingColor = mtrlSRGB(0.20, 0.22, 0.24)
		housingRough, housingMetal = 0.45, 0.25
	case "green":
		poleColor = mtrlSRGB(0.17, 0.31, 0.24)
		poleRough, poleMetal = 0.42, 0.55
		housingColor = mtrlSRGB(0.13, 0.32, 0.20)
		housingRough, housingMetal = 0.40, 0.16
	case "cyber":
		poleColor = mtrlSRGB(0.12, 0.14, 0.20)
		poleRough, poleMetal = 0.28, 0.78
		housingColor = mtrlSRGB(0.09, 0.11, 0.17)
		housingRough, housingMetal = 0.26, 0.52
		baseColor = mtrlSRGB(0.16, 0.18, 0.24)
		baseRough, baseMetal = 0.48, 0.42
	}

	// Lamp emissive states
	redActive := cfg.state == "red"
	yellowActive := cfg.state == "yellow"
	greenActive := cfg.state == "green"
	if cfg.preset == "railroad" && cfg.state != "off" {
		redActive = true
	}

	redMat := mtrlLampMaterial("trafficlight_red_lamp", [3]float64{0.96, 0.12, 0.08}, [3]float64{0.20, 0.03, 0.03}, redActive, 3.2)
	yellowMat := mtrlLampMaterial("trafficlight_yellow_lamp", [3]float64{0.98, 0.68, 0.06}, [3]float64{0.22, 0.15, 0.02}, yellowActive, 3.0)
	greenMat := mtrlLampMaterial("trafficlight_green_lamp", [3]float64{0.08, 0.92, 0.38}, [3]float64{0.03, 0.18, 0.08}, greenActive, 3.0)

	// Accent material: cyber neon, railroad red stripe, or pedestrian glow/tactile button
	var accentMat scenemodel.Material
	switch cfg.preset {
	case "cyber":
		neon := mtrlSRGB(0.06, 0.88, 0.98)
		emScale := float32(2.6)
		if cfg.state == "red" {
			neon = mtrlSRGB(0.98, 0.18, 0.42)
		} else if cfg.state == "yellow" {
			neon = mtrlSRGB(0.98, 0.72, 0.12)
		} else if cfg.state == "off" {
			emScale = 0.15
		}
		accentMat = scenemodel.Material{
			Name:      "trafficlight_accent",
			BaseColor: math3d.Vec4{X: neon[0], Y: neon[1], Z: neon[2], W: 1},
			Emissive:  math3d.Vec3{X: neon[0] * emScale, Y: neon[1] * emScale, Z: neon[2] * emScale},
			Roughness: 0.20,
			Metallic:  0.10,
		}
	case "railroad":
		stripe := mtrlSRGB(0.82, 0.12, 0.10)
		accentMat = scenemodel.Material{
			Name:      "trafficlight_accent",
			BaseColor: math3d.Vec4{X: stripe[0], Y: stripe[1], Z: stripe[2], W: 1},
			Roughness: 0.35,
			Metallic:  0.08,
		}
	default:
		// Pedestrian walk/don't-walk icon or tactile plate
		var col [3]float32
		var em float32
		switch cfg.state {
		case "red":
			col = mtrlSRGB(0.96, 0.34, 0.08)
			em = 2.2
		case "yellow":
			col = mtrlSRGB(0.96, 0.62, 0.12)
			em = 1.6
		case "green":
			col = mtrlSRGB(0.92, 0.96, 0.98)
			em = 2.0
		default:
			col = mtrlSRGB(0.24, 0.25, 0.27)
			em = 0
		}
		accentMat = scenemodel.Material{
			Name:      "trafficlight_accent",
			BaseColor: math3d.Vec4{X: col[0], Y: col[1], Z: col[2], W: 1},
			Emissive:  math3d.Vec3{X: col[0] * em, Y: col[1] * em, Z: col[2] * em},
			Roughness: 0.28,
			Metallic:  0.10,
		}
	}

	return [mtrlSlotCount]scenemodel.Material{
		mtrlSlotPole: {
			Name:      "trafficlight_pole",
			BaseColor: math3d.Vec4{X: poleColor[0], Y: poleColor[1], Z: poleColor[2], W: 1},
			Roughness: poleRough,
			Metallic:  poleMetal,
		},
		mtrlSlotHousing: {
			Name:      "trafficlight_housing",
			BaseColor: math3d.Vec4{X: housingColor[0], Y: housingColor[1], Z: housingColor[2], W: 1},
			Roughness: housingRough,
			Metallic:  housingMetal,
		},
		mtrlSlotBase: {
			Name:      "trafficlight_base",
			BaseColor: math3d.Vec4{X: baseColor[0], Y: baseColor[1], Z: baseColor[2], W: 1},
			Roughness: baseRough,
			Metallic:  baseMetal,
		},
		mtrlSlotSign: {
			Name:      "trafficlight_sign",
			BaseColor: math3d.Vec4{X: signColor[0], Y: signColor[1], Z: signColor[2], W: 1},
			Roughness: signRough,
			Metallic:  signMetal,
		},
		mtrlSlotRed:    redMat,
		mtrlSlotYellow: yellowMat,
		mtrlSlotGreen:  greenMat,
		mtrlSlotAccent: accentMat,
	}
}

func mtrlLampMaterial(name string, activeSRGB, dimSRGB [3]float64, active bool, strength float32) scenemodel.Material {
	if active {
		c := mtrlSRGB(activeSRGB[0], activeSRGB[1], activeSRGB[2])
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1},
			Emissive:  math3d.Vec3{X: c[0] * strength, Y: c[1] * strength, Z: c[2] * strength},
			Roughness: 0.14,
			Metallic:  0.04,
		}
	}
	c := mtrlSRGB(dimSRGB[0], dimSRGB[1], dimSRGB[2])
	return scenemodel.Material{
		Name:      name,
		BaseColor: math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 1},
		Roughness: 0.22,
		Metallic:  0.08,
	}
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// mtrlBuildMastArm builds a classic North American cantilevered steel intersection pole.
func mtrlBuildMastArm(cfg mtrlNormalizedOpts, rng *mtrlRNG, mats *mtrlMats) {
	pole := mats.slots[mtrlSlotPole]
	housing := mats.slots[mtrlSlotHousing]
	base := mats.slots[mtrlSlotBase]
	sign := mats.slots[mtrlSlotSign]

	// Concrete pedestal + steel base flange + 8 anchor bolts.
	base.addFrustum(0, 0, 0, 0.38, 0.28, 0.34, 8)
	pole.addFrustum(0, 0.28, 0, 0.31, 0.33, 0.31, 16)
	mtrlAddBoltRing(base, 0, 0.33, 0, 0.24, 8, 0.022, 0.032, rng.float64()*math.Pi*0.25)

	// Main tapered steel pole.
	poleH := 6.2
	pole.addFrustum(0, 0.33, 0, 0.155, poleH, 0.095, 16)
	// Decorative finial cap.
	pole.addFrustum(0, poleH, 0, 0.115, poleH+0.07, 0.095, 16)
	pole.addFrustum(0, poleH+0.07, 0, 0.075, poleH+0.14, 0.02, 12)
	// Inspection handhole cover near base.
	pole.addBox(0, 0.92, -0.148, 0.12, 0.24, 0.025)

	// Gusseted mast-arm collar at y=5.55m.
	armBaseY := 5.55
	pole.addFrustum(0, armBaseY-0.16, 0, 0.135, armBaseY+0.16, 0.130, 16)
	pole.addBox(0.18, armBaseY-0.06, 0, 0.22, 0.26, 0.06)

	// Curved cantilevered mast arm along +X.
	armLen := cfg.armLen
	armSegs := 12
	pts := make([][3]float64, armSegs+1)
	radii := make([]float64, armSegs+1)
	for i := 0; i <= armSegs; i++ {
		t := float64(i) / float64(armSegs)
		x := 0.12 + t*(armLen-0.12)
		// Gentle upward curve flattening toward the tip.
		y := armBaseY + 0.52*math.Sin(t*math.Pi*0.52)
		pts[i] = [3]float64{x, y, 0}
		radii[i] = 0.095*(1-t) + 0.050*t
	}
	pole.addTubePath(pts, radii, 12)

	// Suspend 2 or 3 vertical 3-aspect hooded signal heads along the mast arm.
	headFracs := []float64{0.46, 0.88}
	if armLen >= 4.4 {
		headFracs = []float64{0.34, 0.64, 0.92}
	}
	for _, f := range headFracs {
		ax, ay := mtrlSampleMastArm(pts, f)
		// Hanger clamp + vertical drop tube.
		pole.addBox(ax, ay, 0, 0.12, 0.16, 0.14)
		pole.addAxisCylinder([3]float64{ax, ay - 0.05, 0}, [3]float64{ax, ay - 0.24, 0}, 0.024, 0.024, 8)
		mtrlAddSignalHead3(mats, ax, ay-0.76, 0.05, 1.0, true, 1.0)
	}

	// Side-mounted auxiliary 3-aspect signal head on the vertical pole.
	sideY := 3.45
	pole.addAxisCylinder([3]float64{0, sideY + 0.36, 0}, [3]float64{0, sideY + 0.36, 0.26}, 0.025, 0.025, 8)
	pole.addAxisCylinder([3]float64{0, sideY - 0.36, 0}, [3]float64{0, sideY - 0.36, 0.26}, 0.025, 0.025, 8)
	mtrlAddSignalHead3(mats, 0, sideY, 0.30, 0.92, true, 1.0)

	// Street-name sign blade mounted on the mast arm near the pole.
	signX, signY := mtrlSampleMastArm(pts, 0.18)
	signW := math.Min(1.35, armLen*0.26)
	pole.addBox(signX-signW*0.32, signY+0.02, 0.08, 0.05, 0.26, 0.05)
	pole.addBox(signX+signW*0.32, signY+0.02, 0.08, 0.05, 0.26, 0.05)
	housing.addBox(signX, signY+0.04, 0.11, signW+0.05, 0.32, 0.03)
	sign.addBox(signX, signY+0.04, 0.122, signW, 0.27, 0.02)

	// Optional lower pedestrian crosswalk signal box and tactile push-button.
	if cfg.ped {
		mtrlAddPedBox(mats, -0.28, 2.55, 0.02, -1.0)
		mtrlAddPushButton(mats, 0, 1.15, 0.16, 1.0)
	}
}

// mtrlBuildPedestrian builds a compact sidewalk pedestrian crosswalk signal pole.
func mtrlBuildPedestrian(cfg mtrlNormalizedOpts, rng *mtrlRNG, mats *mtrlMats) {
	pole := mats.slots[mtrlSlotPole]
	base := mats.slots[mtrlSlotBase]
	sign := mats.slots[mtrlSlotSign]

	// Compact square pedestal + bolted steel collar.
	base.addBox(0, 0.10, 0, 0.34, 0.20, 0.34)
	pole.addFrustum(0, 0.20, 0, 0.145, 0.25, 0.145, 14)
	mtrlAddBoltRing(base, 0, 0.25, 0, 0.11, 4, 0.015, 0.024, math.Pi*0.25+rng.float64()*0.1)

	// Slender vertical post.
	postH := 2.95
	pole.addFrustum(0, 0.25, 0, 0.068, postH, 0.060, 14)
	pole.addFrustum(0, postH, 0, 0.075, postH+0.05, 0.045, 12)

	// Dual-pane glowing walk/don't-walk box mounted near top.
	mtrlAddPedBox(mats, 0, 2.52, 0.18, 1.0)

	// Small crosswalk instruction plaque & tactile push-button.
	sign.addBox(0, 1.48, 0.08, 0.18, 0.24, 0.018)
	mtrlAddPushButton(mats, 0, 1.12, 0.095, 1.0)
}

// mtrlBuildEuropean builds a slender urban European post traffic signal with dual side-mounted 3-aspect heads.
func mtrlBuildEuropean(cfg mtrlNormalizedOpts, rng *mtrlRNG, mats *mtrlMats) {
	pole := mats.slots[mtrlSlotPole]
	base := mats.slots[mtrlSlotBase]
	sign := mats.slots[mtrlSlotSign]

	// Stepped urban cast-iron/concrete plinth.
	base.addFrustum(0, 0, 0, 0.22, 0.16, 0.19, 12)
	pole.addFrustum(0, 0.16, 0, 0.14, 0.24, 0.11, 14)
	mtrlAddBoltRing(base, 0, 0.16, 0, 0.155, 6, 0.013, 0.020, rng.float64()*0.2)

	// Slender vertical post with white/reflective urban visibility band.
	postH := 3.65
	pole.addFrustum(0, 0.24, 0, 0.064, postH, 0.055, 14)
	sign.addFrustum(0, 1.55, 0, 0.065, 1.85, 0.064, 14)
	pole.addFrustum(0, postH, 0, 0.070, postH+0.06, 0.030, 12)

	// Upper primary 3-aspect head on short right-side bracket (+X).
	pole.addAxisCylinder([3]float64{0, 3.16, 0}, [3]float64{0.26, 3.16, 0}, 0.022, 0.022, 8)
	pole.addAxisCylinder([3]float64{0, 2.56, 0}, [3]float64{0.26, 2.56, 0}, 0.022, 0.022, 8)
	mtrlAddSignalHead3(mats, 0.28, 2.86, 0.04, 0.88, true, 1.0)

	// Secondary side-mounted repeater 3-aspect head on opposite side (-X, slightly lower).
	pole.addAxisCylinder([3]float64{0, 2.52, 0}, [3]float64{-0.26, 2.52, 0}, 0.020, 0.020, 8)
	pole.addAxisCylinder([3]float64{0, 2.02, 0}, [3]float64{-0.26, 2.02, 0}, 0.020, 0.020, 8)
	mtrlAddSignalHead3(mats, -0.28, 2.27, 0.04, 0.72, false, 1.0)

	if cfg.ped {
		mtrlAddPedBox(mats, 0, 2.05, 0.16, 1.0)
		mtrlAddPushButton(mats, 0, 1.08, 0.088, 1.0)
	}
}

// mtrlBuildRailroad builds a railroad level-crossing flashing twin-red crossbuck mast with striped barrier gate arm and bell.
func mtrlBuildRailroad(cfg mtrlNormalizedOpts, rng *mtrlRNG, mats *mtrlMats) {
	pole := mats.slots[mtrlSlotPole]
	housing := mats.slots[mtrlSlotHousing]
	base := mats.slots[mtrlSlotBase]
	sign := mats.slots[mtrlSlotSign]
	red := mats.slots[mtrlSlotRed]
	yellow := mats.slots[mtrlSlotYellow]
	accent := mats.slots[mtrlSlotAccent]

	// Heavy concrete pad and bolted pedestal.
	base.addBox(0, 0.12, 0, 0.62, 0.24, 0.62)
	pole.addFrustum(0, 0.24, 0, 0.22, 0.34, 0.19, 14)
	mtrlAddBoltRing(base, 0, 0.24, 0, 0.24, 6, 0.018, 0.028, rng.float64()*0.3)

	// Vertical galvanized steel mast.
	mastH := 4.35
	pole.addFrustum(0, 0.34, 0, 0.090, mastH, 0.078, 14)

	// Top warning bell assembly.
	pole.addFrustum(0, mastH, 0, 0.09, mastH+0.08, 0.09, 12)
	pole.addFrustum(0, mastH+0.08, 0, 0.17, mastH+0.24, 0.09, 16)
	pole.addFrustum(0, mastH+0.24, 0, 0.09, mastH+0.29, 0.02, 12)

	// X-shaped crossbuck blades at y=3.48m.
	cbY := 3.48
	mtrlAddOrientedBox(sign, [3]float64{0, cbY, 0.11}, [3]float64{1.22, 0.20, 0.025}, math.Pi*0.25)
	mtrlAddOrientedBox(sign, [3]float64{0, cbY, 0.138}, [3]float64{1.22, 0.20, 0.025}, -math.Pi*0.25)
	// Sub-sign plaque ("2 TRACKS" style).
	sign.addBox(0, cbY-0.54, 0.105, 0.44, 0.22, 0.022)

	// Horizontal cross-arm holding twin flashing red lamps at y=2.48m.
	barY := 2.48
	pole.addAxisCylinder([3]float64{-0.56, barY, 0}, [3]float64{0.56, barY, 0}, 0.036, 0.036, 10)
	for _, lx := range []float64{-0.46, 0.46} {
		// Circular black backplate.
		housing.addAxisCylinder([3]float64{lx, barY, 0.02}, [3]float64{lx, barY, 0.06}, 0.28, 0.28, 18)
		// Lamp housing pod.
		housing.addAxisCylinder([3]float64{lx, barY, -0.06}, [3]float64{lx, barY, 0.12}, 0.15, 0.145, 16)
		// Sun visor.
		mtrlAddVisor(housing, lx, barY, 0.12, 0.145, 0.22, 1.0)
		// Lens (red normally, amber if state=="yellow").
		if cfg.state == "yellow" {
			yellow.addAxisCylinder([3]float64{lx, barY, 0.11}, [3]float64{lx, barY, 0.145}, 0.125, 0.105, 16)
		} else {
			red.addAxisCylinder([3]float64{lx, barY, 0.11}, [3]float64{lx, barY, 0.145}, 0.125, 0.105, 16)
		}
	}

	// Motorized barrier gate cabinet and counterweight on the side.
	gateY := 1.12
	pole.addBox(0.24, gateY, 0, 0.34, 0.46, 0.30)
	housing.addBox(0.24, gateY, 0.16, 0.28, 0.38, 0.04)
	// Counterweight arm extending to -X.
	pole.addBox(-0.42, gateY+0.02, 0.18, 0.85, 0.08, 0.05)
	base.addBox(-0.78, gateY+0.02, 0.18, 0.22, 0.24, 0.14)

	// Striped barrier gate arm extending along +X.
	gateLen := math.Max(2.2, math.Min(cfg.armLen, 8.0))
	numStripes := int(math.Round(gateLen / 0.42))
	if numStripes < 4 {
		numStripes = 4
	}
	segLen := gateLen / float64(numStripes)
	for i := 0; i < numStripes; i++ {
		sx := 0.24 + (float64(i)+0.5)*segLen
		target := sign
		if i%2 == 1 {
			target = accent
		}
		target.addBox(sx, gateY+0.02, 0.18, segLen*0.995, 0.11, 0.036)
	}

	// 3 top-mounted gate marker lamps along the barrier arm.
	for _, frac := range []float64{0.35, 0.65, 0.92} {
		mx := 0.24 + gateLen*frac
		pole.addBox(mx, gateY+0.11, 0.18, 0.04, 0.07, 0.04)
		red.addFrustum(mx, gateY+0.145, 0.18, 0.038, gateY+0.215, 0.030, 10)
	}
}

// mtrlBuildRacing builds a motorsport starting-grid overhead 5-light gantry bridge with red launch pods.
func mtrlBuildRacing(cfg mtrlNormalizedOpts, rng *mtrlRNG, mats *mtrlMats) {
	pole := mats.slots[mtrlSlotPole]
	housing := mats.slots[mtrlSlotHousing]
	base := mats.slots[mtrlSlotBase]
	sign := mats.slots[mtrlSlotSign]
	red := mats.slots[mtrlSlotRed]
	yellow := mats.slots[mtrlSlotYellow]
	green := mats.slots[mtrlSlotGreen]

	span := math.Max(4.2, cfg.armLen)
	halfSpan := span * 0.5
	bridgeY := 4.85
	trussH := 0.72

	// Left and right twin-post truss towers grounded at y=0.
	for _, side := range []float64{-1, 1} {
		tx := side * halfSpan
		base.addBox(tx, 0.16, 0, 0.72, 0.32, 0.92)
		mtrlAddBoltRing(base, tx, 0.32, 0, 0.28, 4, 0.018, 0.028, math.Pi*0.25+rng.float64()*0.05)

		// Front and rear vertical tower legs.
		for _, dz := range []float64{-0.26, 0.26} {
			pole.addAxisCylinder([3]float64{tx, 0.32, dz}, [3]float64{tx, bridgeY + trussH, dz}, 0.085, 0.078, 12)
		}
		// Horizontal & diagonal tower cross-braces.
		steps := 5
		stepH := (bridgeY - 0.32) / float64(steps)
		for i := 0; i < steps; i++ {
			y0 := 0.32 + float64(i)*stepH
			y1 := y0 + stepH
			pole.addAxisCylinder([3]float64{tx, y1, -0.26}, [3]float64{tx, y1, 0.26}, 0.035, 0.035, 8)
			if i%2 == 0 {
				pole.addAxisCylinder([3]float64{tx, y0, -0.26}, [3]float64{tx, y1, 0.26}, 0.028, 0.028, 8)
			} else {
				pole.addAxisCylinder([3]float64{tx, y0, 0.26}, [3]float64{tx, y1, -0.26}, 0.028, 0.028, 8)
			}
		}
	}

	// Overhead truss chords.
	for _, dy := range []float64{bridgeY, bridgeY + trussH} {
		for _, dz := range []float64{-0.26, 0.26} {
			pole.addAxisCylinder([3]float64{-halfSpan, dy, dz}, [3]float64{halfSpan, dy, dz}, 0.062, 0.062, 10)
		}
	}
	// Overhead truss web bays.
	bays := int(math.Max(6, math.Round(span/0.75)))
	bayW := span / float64(bays)
	for i := 0; i <= bays; i++ {
		bx := -halfSpan + float64(i)*bayW
		for _, dz := range []float64{-0.26, 0.26} {
			pole.addAxisCylinder([3]float64{bx, bridgeY, dz}, [3]float64{bx, bridgeY + trussH, dz}, 0.032, 0.032, 8)
		}
		pole.addAxisCylinder([3]float64{bx, bridgeY, -0.26}, [3]float64{bx, bridgeY, 0.26}, 0.028, 0.028, 8)
		pole.addAxisCylinder([3]float64{bx, bridgeY + trussH, -0.26}, [3]float64{bx, bridgeY + trussH, 0.26}, 0.028, 0.028, 8)
		if i < bays {
			nx := bx + bayW
			for _, dz := range []float64{-0.26, 0.26} {
				if i%2 == 0 {
					pole.addAxisCylinder([3]float64{bx, bridgeY, dz}, [3]float64{nx, bridgeY + trussH, dz}, 0.026, 0.026, 8)
				} else {
					pole.addAxisCylinder([3]float64{bx, bridgeY + trussH, dz}, [3]float64{nx, bridgeY, dz}, 0.026, 0.026, 8)
				}
			}
		}
	}

	// Top sponsor/timing fascia board.
	sign.addBox(0, bridgeY+trussH+0.34, 0.26, span*0.86, 0.56, 0.045)
	housing.addBox(0, bridgeY+trussH+0.34, 0.22, span*0.88, 0.62, 0.04)

	// 5 suspended motorsport starting-light pods across the center of the bridge.
	podSpan := math.Min(span*0.64, 3.6)
	podY := bridgeY - 0.52
	for i := 0; i < 5; i++ {
		t := float64(i)/4.0 - 0.5
		px := t * podSpan
		// Vertical hanger strut.
		pole.addAxisCylinder([3]float64{px, bridgeY, 0.04}, [3]float64{px, podY + 0.34, 0.04}, 0.026, 0.026, 8)
		// Sleek matte pod housing + anti-glare hood.
		housing.addBox(px, podY, 0.04, 0.34, 0.68, 0.22)
		housing.addBox(px, podY+0.35, 0.21, 0.36, 0.03, 0.16)
		housing.addBox(px-0.17, podY, 0.21, 0.03, 0.68, 0.16)
		housing.addBox(px+0.17, podY, 0.21, 0.03, 0.68, 0.16)

		// Top indicator lens (green/yellow abort/go) + dual stacked red launch lenses.
		green.addAxisCylinder([3]float64{px - 0.065, podY + 0.21, 0.14}, [3]float64{px - 0.065, podY + 0.21, 0.175}, 0.048, 0.040, 12)
		yellow.addAxisCylinder([3]float64{px + 0.065, podY + 0.21, 0.14}, [3]float64{px + 0.065, podY + 0.21, 0.175}, 0.048, 0.040, 12)
		red.addAxisCylinder([3]float64{px, podY + 0.01, 0.14}, [3]float64{px, podY + 0.01, 0.185}, 0.092, 0.078, 14)
		red.addAxisCylinder([3]float64{px, podY - 0.20, 0.14}, [3]float64{px, podY - 0.20, 0.185}, 0.092, 0.078, 14)
	}
}

// mtrlBuildCyber builds a futuristic glowing holographic neon-trimmed urban sky-lane traffic signal pylon.
func mtrlBuildCyber(cfg mtrlNormalizedOpts, rng *mtrlRNG, mats *mtrlMats) {
	pole := mats.slots[mtrlSlotPole]
	housing := mats.slots[mtrlSlotHousing]
	base := mats.slots[mtrlSlotBase]
	sign := mats.slots[mtrlSlotSign]
	red := mats.slots[mtrlSlotRed]
	yellow := mats.slots[mtrlSlotYellow]
	green := mats.slots[mtrlSlotGreen]
	accent := mats.slots[mtrlSlotAccent]

	// Armored octagonal base plinth with glowing neon collar.
	base.addFrustum(0, 0, 0, 0.46, 0.24, 0.38, 8)
	accent.addFrustum(0, 0.24, 0, 0.39, 0.29, 0.38, 8)
	pole.addFrustum(0, 0.29, 0, 0.34, 0.56, 0.24, 8)

	// Swept composite spine pylon.
	spinePts := [][3]float64{
		{0, 0.52, 0},
		{-0.06, 2.0, 0},
		{-0.10, 3.8, 0},
		{0.05, 5.15, 0},
		{0.28, 5.65, 0},
	}
	spineRadii := []float64{0.18, 0.15, 0.135, 0.125, 0.10}
	pole.addTubePath(spinePts, spineRadii, 8)

	// Twin vertical neon accent rails along the spine.
	for _, dz := range []float64{-0.14, 0.14} {
		railPts := make([][3]float64, len(spinePts))
		railR := make([]float64, len(spinePts))
		for i, p := range spinePts {
			railPts[i] = [3]float64{p[0] + 0.04, p[1], p[2] + dz}
			railR[i] = 0.018
		}
		accent.addTubePath(railPts, railR, 6)
	}

	// Cantilevered cyber emitter wing extending along +X.
	wingLen := math.Max(2.6, math.Min(cfg.armLen, 8.0))
	wingY := 5.45
	pole.addBox(wingLen*0.5, wingY, 0, wingLen, 0.18, 0.26)
	housing.addBox(wingLen*0.5+0.15, wingY+0.12, 0, wingLen*0.86, 0.08, 0.18)
	accent.addBox(wingLen*0.5, wingY-0.10, 0.135, wingLen*0.92, 0.03, 0.03)
	accent.addBox(wingLen*0.5, wingY-0.10, -0.135, wingLen*0.92, 0.03, 0.03)

	// Modular futuristic horizontal light bar suspended below the wing.
	barX := wingLen * 0.62
	barY := wingY - 0.56
	pole.addBox(barX-0.55, wingY-0.24, 0, 0.06, 0.42, 0.08)
	pole.addBox(barX+0.55, wingY-0.24, 0, 0.06, 0.42, 0.08)
	housing.addBox(barX, barY, 0, 1.56, 0.44, 0.24)
	// Angled sci-fi upper shroud.
	housing.addBox(barX, barY+0.25, 0.16, 1.62, 0.05, 0.22)
	accent.addBox(barX, barY+0.28, 0.26, 1.60, 0.025, 0.025)
	accent.addBox(barX, barY-0.23, 0.13, 1.58, 0.025, 0.025)

	// Three segmented hexagonal energy lenses (red, yellow, green).
	red.addAxisCylinder([3]float64{barX - 0.46, barY, 0.11}, [3]float64{barX - 0.46, barY, 0.165}, 0.14, 0.12, 6)
	yellow.addAxisCylinder([3]float64{barX, barY, 0.11}, [3]float64{barX, barY, 0.165}, 0.14, 0.12, 6)
	green.addAxisCylinder([3]float64{barX + 0.46, barY, 0.11}, [3]float64{barX + 0.46, barY, 0.165}, 0.14, 0.12, 6)

	// Holographic lane-status display panel near the inner wing.
	holoX := wingLen * 0.22
	holoY := wingY - 0.52
	sign.addBox(holoX, holoY, 0.04, 0.88, 0.52, 0.025)
	accent.addBox(holoX, holoY+0.27, 0.04, 0.92, 0.03, 0.04)
	accent.addBox(holoX, holoY-0.27, 0.04, 0.92, 0.03, 0.04)

	// Subtle procedural antenna / sensor fins on top of pylon.
	finOffset := (rng.float64() - 0.5) * 0.06
	pole.addAxisCylinder([3]float64{0.28 + finOffset, 5.65, 0}, [3]float64{0.28 + finOffset, 6.25, 0}, 0.022, 0.008, 8)
	accent.addFrustum(0.28+finOffset, 6.22, 0, 0.024, 6.30, 0.012, 8)

	if cfg.ped {
		// Futuristic sidewalk haptic crosswalk terminal.
		housing.addBox(0.24, 1.38, 0.16, 0.24, 0.42, 0.14)
		accent.addBox(0.24, 1.46, 0.235, 0.16, 0.16, 0.02)
		sign.addBox(0.24, 1.24, 0.232, 0.16, 0.10, 0.015)
	}
}

// ---------------------------------------------------------------------------
// Reusable signal sub-assemblies
// ---------------------------------------------------------------------------

// mtrlAddSignalHead3 adds a vertical 3-aspect (red/yellow/green) hooded signal head facing +Z (or -Z).
func mtrlAddSignalHead3(mats *mtrlMats, cx, cy, cz, scale float64, withBackplate bool, faceZ float64) {
	housing := mats.slots[mtrlSlotHousing]
	base := mats.slots[mtrlSlotBase]
	red := mats.slots[mtrlSlotRed]
	yellow := mats.slots[mtrlSlotYellow]
	green := mats.slots[mtrlSlotGreen]

	w := 0.36 * scale
	h := 1.06 * scale
	d := 0.28 * scale
	rLens := 0.125 * scale

	// Optional black/dark backplate behind the housing.
	if withBackplate {
		base.addBox(cx, cy, cz-faceZ*(d*0.5+0.015*scale), w+0.18*scale, h+0.18*scale, 0.025*scale)
	}

	// Main polycarbonate signal housing.
	housing.addBox(cx, cy, cz, w, h, d)

	// 3 vertical lamp lenses + curved sun visors.
	offsets := [3]float64{0.31 * scale, 0.0, -0.31 * scale}
	lenses := [3]*mtrlSubmesh{red, yellow, green}
	frontZ := cz + faceZ*d*0.5

	for i := 0; i < 3; i++ {
		ly := cy + offsets[i]
		// Slight lens bezel ring.
		housing.addAxisCylinder(
			[3]float64{cx, ly, frontZ - faceZ*0.01*scale},
			[3]float64{cx, ly, frontZ + faceZ*0.025*scale},
			rLens*1.12, rLens*1.08, 16,
		)
		// Emissive or dim convex LED lens.
		lenses[i].addAxisCylinder(
			[3]float64{cx, ly, frontZ},
			[3]float64{cx, ly, frontZ + faceZ*0.045*scale},
			rLens, rLens*0.84, 16,
		)
		// Curved sun visor/hood.
		mtrlAddVisor(housing, cx, ly, frontZ, rLens*1.12, 0.21*scale, faceZ)
	}
}

// mtrlAddPedBox adds a pedestrian crosswalk walk/don't-walk signal box with deep sun hood.
func mtrlAddPedBox(mats *mtrlMats, cx, cy, cz, faceZ float64) {
	pole := mats.slots[mtrlSlotPole]
	housing := mats.slots[mtrlSlotHousing]
	accent := mats.slots[mtrlSlotAccent]
	red := mats.slots[mtrlSlotRed]

	// Mounting bracket back to pole.
	pole.addBox(cx*0.5, cy, cz*0.5, math.Max(math.Abs(cx), 0.08), 0.07, math.Max(math.Abs(cz), 0.08))

	// Rectangular housing.
	w, h, d := 0.36, 0.38, 0.22
	housing.addBox(cx, cy, cz, w, h, d)

	// Deep wrap-around sun hood (top + left + right walls).
	hoodD := 0.18
	hoodZ := cz + faceZ*(d*0.5+hoodD*0.5)
	housing.addBox(cx, cy+h*0.5-0.015, hoodZ, w, 0.028, hoodD)
	housing.addBox(cx-w*0.5+0.015, cy, hoodZ, 0.028, h, hoodD)
	housing.addBox(cx+w*0.5-0.015, cy, hoodZ, 0.028, h, hoodD)

	// Dual display panes (don't-walk hand on top/left, walk figure on bottom/right).
	paneZ := cz + faceZ*(d*0.5+0.012)
	red.addBox(cx, cy+0.08, paneZ, 0.24, 0.12, 0.02)
	accent.addBox(cx, cy-0.08, paneZ, 0.24, 0.12, 0.02)
}

// mtrlAddPushButton adds a sidewalk crosswalk tactile push-button box.
func mtrlAddPushButton(mats *mtrlMats, cx, cy, cz, faceZ float64) {
	housing := mats.slots[mtrlSlotHousing]
	pole := mats.slots[mtrlSlotPole]
	accent := mats.slots[mtrlSlotAccent]

	housing.addBox(cx, cy, cz, 0.11, 0.18, 0.07)
	pole.addAxisCylinder(
		[3]float64{cx, cy - 0.02, cz + faceZ*0.035},
		[3]float64{cx, cy - 0.02, cz + faceZ*0.062},
		0.026, 0.022, 12,
	)
	accent.addBox(cx, cy+0.045, cz+faceZ*0.038, 0.075, 0.055, 0.012)
}

// mtrlAddBoltRing places n hexagonal anchor bolts in a horizontal ring.
func mtrlAddBoltRing(sm *mtrlSubmesh, cx, y, cz, radius float64, n int, boltR, boltH, phase float64) {
	for i := 0; i < n; i++ {
		ang := phase + 2*math.Pi*float64(i)/float64(n)
		bx := cx + radius*math.Cos(ang)
		bz := cz + radius*math.Sin(ang)
		sm.addFrustum(bx, y, bz, boltR, y+boltH, boltR*0.92, 6)
	}
}

// mtrlAddVisor adds a curved cylindrical-arc sun hood protruding along faceZ (+1 or -1).
func mtrlAddVisor(sm *mtrlSubmesh, cx, cy, cz, radius, length, faceZ float64) {
	segs := 10
	thick := radius * 0.14
	rIn := radius
	rOut := radius + thick
	startAng := -0.18 * math.Pi
	endAng := 1.18 * math.Pi

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAng + t0*(endAng-startAng)
		a1 := startAng + t1*(endAng-startAng)

		// Cutaway profile: longest at top (sin(a)=1), shorter at lower sides.
		len0 := length * (0.45 + 0.55*math.Max(0, math.Sin(a0)))
		len1 := length * (0.45 + 0.55*math.Max(0, math.Sin(a1)))

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Back ring (at cz) and front ring (at cz + faceZ*len).
		oB0 := [3]float64{cx + rOut*c0, cy + rOut*s0, cz}
		oB1 := [3]float64{cx + rOut*c1, cy + rOut*s1, cz}
		oF0 := [3]float64{cx + rOut*c0, cy + rOut*s0, cz + faceZ*len0}
		oF1 := [3]float64{cx + rOut*c1, cy + rOut*s1, cz + faceZ*len1}

		iB0 := [3]float64{cx + rIn*c0, cy + rIn*s0, cz}
		iB1 := [3]float64{cx + rIn*c1, cy + rIn*s1, cz}
		iF0 := [3]float64{cx + rIn*c0, cy + rIn*s0, cz + faceZ*len0}
		iF1 := [3]float64{cx + rIn*c1, cy + rIn*s1, cz + faceZ*len1}

		if faceZ >= 0 {
			// Outer surface
			sm.addQuad(oB0, oB1, oF1, oF0, [2]float64{t0, 0}, [2]float64{t1, 0}, [2]float64{t1, 1}, [2]float64{t0, 1})
			// Inner surface
			sm.addQuad(iB0, iF0, iF1, iB1, [2]float64{t0, 0}, [2]float64{t0, 1}, [2]float64{t1, 1}, [2]float64{t1, 0})
			// Front rim
			sm.addQuad(iF0, oF0, oF1, iF1, [2]float64{t0, 0}, [2]float64{t0, 1}, [2]float64{t1, 1}, [2]float64{t1, 0})
		} else {
			sm.addQuad(oB0, oB1, oF1, oF0, [2]float64{t0, 0}, [2]float64{t1, 0}, [2]float64{t1, 1}, [2]float64{t0, 1})
			sm.addQuad(iB0, iF0, iF1, iB1, [2]float64{t0, 0}, [2]float64{t0, 1}, [2]float64{t1, 1}, [2]float64{t1, 0})
			sm.addQuad(iF0, oF0, oF1, iF1, [2]float64{t0, 0}, [2]float64{t0, 1}, [2]float64{t1, 1}, [2]float64{t1, 0})
		}
	}
}

// mtrlAddOrientedBox adds a box rotated around the Z axis by angleZ radians.
func mtrlAddOrientedBox(sm *mtrlSubmesh, center, size [3]float64, angleZ float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	ca, sa := math.Cos(angleZ), math.Sin(angleZ)
	xform := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			center[0] + lx*ca - ly*sa,
			center[1] + lx*sa + ly*ca,
			center[2] + lz,
		}
	}
	v000 := xform(-hx, -hy, -hz)
	v100 := xform(+hx, -hy, -hz)
	v110 := xform(+hx, +hy, -hz)
	v010 := xform(-hx, +hy, -hz)
	v001 := xform(-hx, -hy, +hz)
	v101 := xform(+hx, -hy, +hz)
	v111 := xform(+hx, +hy, +hz)
	v011 := xform(-hx, +hy, +hz)

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	sm.addQuad(v001, v101, v111, v011, uv00, uv10, uv11, uv01) // +Z
	sm.addQuad(v100, v000, v010, v110, uv00, uv10, uv11, uv01) // -Z
	sm.addQuad(v101, v100, v110, v111, uv00, uv10, uv11, uv01) // +X
	sm.addQuad(v000, v001, v011, v010, uv00, uv10, uv11, uv01) // -X
	sm.addQuad(v011, v111, v110, v010, uv00, uv10, uv11, uv01) // +Y
	sm.addQuad(v000, v100, v101, v001, uv00, uv10, uv11, uv01) // -Y
}

func mtrlSampleMastArm(pts [][3]float64, frac float64) (float64, float64) {
	if len(pts) == 0 {
		return 0, 0
	}
	if frac <= 0 {
		return pts[0][0], pts[0][1]
	}
	if frac >= 1 {
		last := pts[len(pts)-1]
		return last[0], last[1]
	}
	f := frac * float64(len(pts)-1)
	i := int(math.Floor(f))
	t := f - float64(i)
	if i >= len(pts)-1 {
		last := pts[len(pts)-1]
		return last[0], last[1]
	}
	x := pts[i][0]*(1-t) + pts[i+1][0]*t
	y := pts[i][1]*(1-t) + pts[i+1][1]*t
	return x, y
}

// ---------------------------------------------------------------------------
// Submesh and geometry primitives
// ---------------------------------------------------------------------------

type mtrlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mtrlSubmesh) addTri(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	nx, ny, nz := mtrlTriNormal(a[0], a[1], a[2], b[0], b[1], b[2], c[0], c[1], c[2])
	base := uint32(len(s.positions))
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	s.normals = append(s.normals, n, n, n)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mtrlSubmesh) addQuad(a, b, c, d [3]float64, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *mtrlSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	// +Z
	s.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, uv00, uv10, uv11, uv01)
	// -Z
	s.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, uv00, uv10, uv11, uv01)
	// +X
	s.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, uv00, uv10, uv11, uv01)
	// -X
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// +Y
	s.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, uv00, uv10, uv11, uv01)
	// -Y
	s.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, uv00, uv10, uv11, uv01)
}

func (s *mtrlSubmesh) addFrustum(cx, y0, cz, r0, y1, r1 float64, segs int) {
	if segs < 3 || y1 <= y0 {
		return
	}
	cBot := [3]float64{cx, y0, cz}
	cTop := [3]float64{cx, y1, cz}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := 2 * math.Pi * u0
		a1 := 2 * math.Pi * u1
		cos0, sin0 := math.Cos(a0), math.Sin(a0)
		cos1, sin1 := math.Cos(a1), math.Sin(a1)

		b0 := [3]float64{cx + r0*cos0, y0, cz - r0*sin0}
		b1 := [3]float64{cx + r0*cos1, y0, cz - r0*sin1}
		t0 := [3]float64{cx + r1*cos0, y1, cz - r1*sin0}
		t1 := [3]float64{cx + r1*cos1, y1, cz - r1*sin1}

		s.addQuad(b0, b1, t1, t0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		if r1 > 1e-6 {
			s.addTri(cTop, t0, t1, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*cos0, 0.5 - 0.5*sin0}, [2]float64{0.5 + 0.5*cos1, 0.5 - 0.5*sin1})
		}
		if r0 > 1e-6 {
			s.addTri(cBot, b1, b0, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*cos1, 0.5 - 0.5*sin1}, [2]float64{0.5 + 0.5*cos0, 0.5 - 0.5*sin0})
		}
	}
}

func (s *mtrlSubmesh) addAxisCylinder(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 3 {
		return
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-9 {
		return
	}
	dir := [3]float64{dx / length, dy / length, dz / length}
	u, v := mtrlBasisFromDir(dir)

	ringPt := func(c [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			c[0] + r*(ca*u[0]+sa*v[0]),
			c[1] + r*(ca*u[1]+sa*v[1]),
			c[2] + r*(ca*u[2]+sa*v[2]),
		}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := 2 * math.Pi * u0
		a1 := 2 * math.Pi * u1

		b0 := ringPt(p0, r0, a0)
		b1 := ringPt(p0, r0, a1)
		t0 := ringPt(p1, r1, a0)
		t1 := ringPt(p1, r1, a1)

		s.addQuad(b0, b1, t1, t0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		if r1 > 1e-6 {
			s.addTri(p1, t0, t1, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
		}
		if r0 > 1e-6 {
			s.addTri(p0, b1, b0, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		}
	}
}

func (s *mtrlSubmesh) addTubePath(pts [][3]float64, radii []float64, segs int) {
	if len(pts) < 2 || len(pts) != len(radii) || segs < 3 {
		return
	}
	rings := make([][][3]float64, len(pts))
	for i := range pts {
		var dir [3]float64
		if i == 0 {
			dir = mtrlSub3(pts[1], pts[0])
		} else if i == len(pts)-1 {
			dir = mtrlSub3(pts[i], pts[i-1])
		} else {
			dir = mtrlSub3(pts[i+1], pts[i-1])
		}
		nx, ny, nz := mtrlNormalize3(dir[0], dir[1], dir[2])
		u, v := mtrlBasisFromDir([3]float64{nx, ny, nz})
		ring := make([][3]float64, segs)
		r := radii[i]
		for j := 0; j < segs; j++ {
			a := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[j] = [3]float64{
				pts[i][0] + r*(ca*u[0]+sa*v[0]),
				pts[i][1] + r*(ca*u[1]+sa*v[1]),
				pts[i][2] + r*(ca*u[2]+sa*v[2]),
			}
		}
		rings[i] = ring
	}

	for i := 0; i < len(pts)-1; i++ {
		v0 := float64(i) / float64(len(pts)-1)
		v1 := float64(i+1) / float64(len(pts)-1)
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			s.addQuad(rings[i][j], rings[i][jn], rings[i+1][jn], rings[i+1][j],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
	// End caps
	last := len(pts) - 1
	for j := 0; j < segs; j++ {
		jn := (j + 1) % segs
		s.addTri(pts[0], rings[0][jn], rings[0][j], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		s.addTri(pts[last], rings[last][j], rings[last][jn], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
	}
}

func (s *mtrlSubmesh) groundAndScale(shiftY, scale float64) {
	sc := float32(scale)
	sy := float32(shiftY)
	for i := range s.positions {
		p := s.positions[i]
		s.positions[i] = math3d.Vec3{
			X: p.X * sc,
			Y: (p.Y + sy) * sc,
			Z: p.Z * sc,
		}
	}
}

// ---------------------------------------------------------------------------
// Math, color, RNG, and file helpers
// ---------------------------------------------------------------------------

func mtrlCombinedBounds(submeshes []*mtrlSubmesh) ([3]float64, [3]float64) {
	anyVert := false
	var bMin, bMax [3]float64
	for _, sm := range submeshes {
		for _, p := range sm.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if !anyVert {
				bMin = [3]float64{x, y, z}
				bMax = [3]float64{x, y, z}
				anyVert = true
				continue
			}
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
	if !anyVert {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mtrlSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mtrlBasisFromDir(dir [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 0, 1}
	if math.Abs(dir[2]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mtrlCross3(ref[0], ref[1], ref[2], dir[0], dir[1], dir[2])
	ux, uy, uz = mtrlNormalize3(ux, uy, uz)
	vx, vy, vz := mtrlCross3(dir[0], dir[1], dir[2], ux, uy, uz)
	vx, vy, vz = mtrlNormalize3(vx, vy, vz)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

func mtrlCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mtrlTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mtrlNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mtrlNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtrlSRGB(r, g, b float64) [3]float32 {
	return [3]float32{
		float32(mtrlSRGBToLinear(r)),
		float32(mtrlSRGBToLinear(g)),
		float32(mtrlSRGBToLinear(b)),
	}
}

func mtrlSRGBToLinear(c float64) float64 {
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

type mtrlRNG struct {
	state uint64
}

func mtrlNewRNG(seed int64) *mtrlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrlRNG{state: s}
}

func (r *mtrlRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrlRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mtrlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtrlCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtrlCleanZero(v[0]), mtrlCleanZero(v[1]), mtrlCleanZero(v[2])}
}

func mtrlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtrafficlight-*.tmp")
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
