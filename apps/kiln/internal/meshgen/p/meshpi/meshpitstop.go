package meshpi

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
	mpstDefaultPreset = "gantry"
	mpstDefaultScale  = 1.0
	mpstDefaultTires  = 4
	mpstDefaultLit    = true
	mpstDefaultTeam   = "red"
	mpstDefaultSeed   = int64(1)

	mpstMinTires = 2
	mpstMaxTires = 8
)

var MeshpitstopCommand = &clikit.Command{
	Name:    "meshpitstop",
	Summary: "Generate procedural motorsport pit-stop gantry, pit-wall stand, paddock garage, fuel rig, start/finish arch, and tire barrier GLBs",
	Define:  mpstPitDefine,
}

type mpstOptions struct {
	Preset string
	Scale  float64
	Tires  int
	Lit    bool
	Team   string
	Seed   int64
}

type mpstReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Tires     int        `json:"tires"`
	Lit       bool       `json:"lit"`
	Team      string     `json:"team"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpstPitResult struct {
	clikit.Result
	mpstReport
}

func mpstPitDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		tires   int
		lit     bool
		team    string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mpstDefaultPreset, "pit-stop `style`: gantry, pitwall, garage, fuelrig, startarch, or tires")
	fs.Float64Var(&scale, "scale", mpstDefaultScale, "uniform world `scale` factor (> 0)")
	fs.IntVar(&tires, "tires", mpstDefaultTires, "number of stacked slick racing `tires` (2..8)")
	fs.BoolVar(&lit, "lit", mpstDefaultLit, "include emissive pit-release LED lights and telemetry screens")
	fs.StringVar(&team, "team", mpstDefaultTeam, "team livery `color`: red, blue, silver, yellow, or green")
	fs.Int64Var(&seed, "seed", mpstDefaultSeed, "deterministic PRNG `seed` for prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pitstop takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pitstop needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mpstValidPreset(presetNorm) {
			return clikit.Usagef("-style must be gantry, pitwall, garage, fuelrig, startarch, or tires, got %q", preset)
		}
		if !mpstIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if tires < mpstMinTires || tires > mpstMaxTires {
			return clikit.Usagef("-tires must be in [%d, %d], got %d", mpstMinTires, mpstMaxTires, tires)
		}
		teamNorm := strings.ToLower(strings.TrimSpace(team))
		if !mpstValidTeam(teamNorm) {
			return clikit.Usagef("-team must be red, blue, silver, yellow, or green, got %q", team)
		}

		opts := mpstOptions{
			Preset: presetNorm,
			Scale:  scale,
			Tires:  tires,
			Lit:    lit,
			Team:   teamNorm,
			Seed:   seed,
		}

		rep, err := mpstWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpstPitResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpitstop"},
			mpstReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, team=%s, tires=%d, lit=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Team, rep.Tires, rep.Lit, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mpstValidPreset(p string) bool {
	switch p {
	case "gantry", "pitwall", "garage", "fuelrig", "startarch", "tires":
		return true
	default:
		return false
	}
}

func mpstValidTeam(t string) bool {
	switch t {
	case "red", "blue", "silver", "yellow", "green":
		return true
	default:
		return false
	}
}

func mpstTeamColors(team string) (primary [3]float64, sidewall [3]float64) {
	switch team {
	case "blue":
		return mpstHexLinear(0x16, 0x4b, 0x9c), mpstHexLinear(0x28, 0xa8, 0xf0)
	case "silver":
		return mpstHexLinear(0xa8, 0xb2, 0xbc), mpstHexLinear(0xe6, 0x39, 0x2e)
	case "yellow":
		return mpstHexLinear(0xe8, 0xb8, 0x16), mpstHexLinear(0xf2, 0xf4, 0xf6)
	case "green":
		return mpstHexLinear(0x10, 0x6b, 0x48), mpstHexLinear(0xe8, 0xc8, 0x1c)
	default: // red
		return mpstHexLinear(0xc8, 0x1e, 0x1e), mpstHexLinear(0xf0, 0xc4, 0x18)
	}
}

type mpstMatSet struct {
	carbon        *mpstSubmesh
	steel         *mpstSubmesh
	team          *mpstSubmesh
	rubber        *mpstSubmesh
	sidewall      *mpstSubmesh
	hose          *mpstSubmesh
	asphalt       *mpstSubmesh
	white         *mpstSubmesh
	emissiveRed   *mpstSubmesh
	emissiveGreen *mpstSubmesh
}

func mpstNewMatSet() *mpstMatSet {
	return &mpstMatSet{
		carbon:        &mpstSubmesh{},
		steel:         &mpstSubmesh{},
		team:          &mpstSubmesh{},
		rubber:        &mpstSubmesh{},
		sidewall:      &mpstSubmesh{},
		hose:          &mpstSubmesh{},
		asphalt:       &mpstSubmesh{},
		white:         &mpstSubmesh{},
		emissiveRed:   &mpstSubmesh{},
		emissiveGreen: &mpstSubmesh{},
	}
}

func (m *mpstMatSet) all() []*mpstSubmesh {
	return []*mpstSubmesh{
		m.carbon,
		m.steel,
		m.team,
		m.rubber,
		m.sidewall,
		m.hose,
		m.asphalt,
		m.white,
		m.emissiveRed,
		m.emissiveGreen,
	}
}

func mpstBuild(opts mpstOptions) (*scenemodel.Built, mpstReport, error) {
	if !mpstValidPreset(opts.Preset) {
		return nil, mpstReport{}, fmt.Errorf("gen mesh pitstop: invalid style %q", opts.Preset)
	}
	if !mpstIsFinite(opts.Scale) || opts.Scale <= 0 {
		return nil, mpstReport{}, fmt.Errorf("gen mesh pitstop: invalid scale %v", opts.Scale)
	}
	if opts.Tires < mpstMinTires || opts.Tires > mpstMaxTires {
		return nil, mpstReport{}, fmt.Errorf("gen mesh pitstop: tires %d out of range [%d, %d]", opts.Tires, mpstMinTires, mpstMaxTires)
	}
	if !mpstValidTeam(opts.Team) {
		return nil, mpstReport{}, fmt.Errorf("gen mesh pitstop: invalid team %q", opts.Team)
	}

	mats := mpstNewMatSet()
	rng := mpstNewRNG(opts.Seed)

	switch opts.Preset {
	case "gantry":
		mpstBuildGantry(mats, opts, rng)
	case "pitwall":
		mpstBuildPitWall(mats, opts, rng)
	case "garage":
		mpstBuildGarage(mats, opts, rng)
	case "fuelrig":
		mpstBuildFuelRig(mats, opts, rng)
	case "startarch":
		mpstBuildStartArch(mats, opts, rng)
	case "tires":
		mpstBuildTiresBarrier(mats, opts, rng)
	}

	// Ground cleanly on y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		for _, sub := range mats.all() {
			for i := range sub.positions {
				p := sub.positions[i]
				sub.positions[i] = math3d.Vec3{
					X: float32(float64(p.X) * opts.Scale),
					Y: float32((float64(p.Y) - minY) * opts.Scale),
					Z: float32(float64(p.Z) * opts.Scale),
				}
			}
		}
	}

	teamRGB, sidewallRGB := mpstTeamColors(opts.Team)
	carbonRGB := mpstHexLinear(0x1f, 0x22, 0x28)
	steelRGB := mpstHexLinear(0xb6, 0xbe, 0xc6)
	rubberRGB := mpstHexLinear(0x18, 0x19, 0x1c)
	hoseRGB := mpstHexLinear(0x22, 0x3b, 0x5c)
	asphaltRGB := mpstHexLinear(0x2c, 0x2f, 0x34)
	whiteRGB := mpstHexLinear(0xec, 0xee, 0xf0)

	redBase := mpstHexLinear(0x3a, 0x10, 0x10)
	redEmissive := math3d.Vec3{}
	greenBase := mpstHexLinear(0x10, 0x24, 0x1e)
	greenEmissive := math3d.Vec3{}
	if opts.Lit {
		redBase = mpstHexLinear(0xff, 0x2a, 0x1f)
		redEmissive = math3d.Vec3{X: 2.8, Y: 0.22, Z: 0.14}
		greenBase = mpstHexLinear(0x22, 0xe8, 0x84)
		greenEmissive = math3d.Vec3{X: 0.20, Y: 2.2, Z: 0.85}
	}

	type mpstMatDef struct {
		sub *mpstSubmesh
		mat scenemodel.Material
	}
	matDefs := []mpstMatDef{
		{
			sub: mats.carbon,
			mat: scenemodel.Material{
				Name:      "pitstop_carbon",
				BaseColor: mpstVec4(carbonRGB),
				Roughness: 0.42,
				Metallic:  0.16,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "pitstop_steel",
				BaseColor: mpstVec4(steelRGB),
				Roughness: 0.28,
				Metallic:  0.86,
			},
		},
		{
			sub: mats.team,
			mat: scenemodel.Material{
				Name:      "pitstop_team_" + opts.Team,
				BaseColor: mpstVec4(teamRGB),
				Roughness: 0.28,
				Metallic:  0.34,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "pitstop_rubber",
				BaseColor: mpstVec4(rubberRGB),
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.sidewall,
			mat: scenemodel.Material{
				Name:      "pitstop_sidewall",
				BaseColor: mpstVec4(sidewallRGB),
				Roughness: 0.54,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.hose,
			mat: scenemodel.Material{
				Name:      "pitstop_hose",
				BaseColor: mpstVec4(hoseRGB),
				Roughness: 0.48,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.asphalt,
			mat: scenemodel.Material{
				Name:      "pitstop_asphalt",
				BaseColor: mpstVec4(asphaltRGB),
				Roughness: 0.90,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.white,
			mat: scenemodel.Material{
				Name:      "pitstop_white",
				BaseColor: mpstVec4(whiteRGB),
				Roughness: 0.50,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.emissiveRed,
			mat: scenemodel.Material{
				Name:      "pitstop_light_red",
				BaseColor: mpstVec4(redBase),
				Emissive:  redEmissive,
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.emissiveGreen,
			mat: scenemodel.Material{
				Name:      "pitstop_light_green",
				BaseColor: mpstVec4(greenBase),
				Emissive:  greenEmissive,
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pitstop_" + opts.Preset)
	if err := root.AddChild(node); err != nil {
		return nil, mpstReport{}, fmt.Errorf("gen mesh pitstop: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pitstop_" + opts.Preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pitstop_" + opts.Preset,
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

	rep := mpstReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Tires:     opts.Tires,
		Lit:       opts.Lit,
		Team:      opts.Team,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mpstCleanVec3(bMin),
		BoundsMax: mpstCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpstWriteGLB(outPath string, opts mpstOptions) (mpstReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpstReport{}, errors.New("gen mesh pitstop: output path is required")
	}

	built, rep, err := mpstBuild(opts)
	if err != nil {
		return mpstReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpstReport{}, fmt.Errorf("gen mesh pitstop: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpstReport{}, fmt.Errorf("gen mesh pitstop: mkdir: %w", err)
	}
	if err := mpstWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpstReport{}, fmt.Errorf("gen mesh pitstop: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// mpstBuildGantry builds a modern Formula-1 overhead cantilevered carbon-and-steel
// pit-stop gantry boom with suspended pneumatic air hoses, glowing red/green
// traffic release light bar, stacked slick racing tires, front quick-lift jack,
// and painted pit-box floor markings.
func mpstBuildGantry(m *mpstMatSet, opts mpstOptions, rng *mpstRNG) {
	// Pit-box asphalt apron grounded at y=0.
	m.asphalt.addBox(0, 0.02, 0.1, 6.2, 0.04, 4.2)

	// Painted pit-box boundary lines and front tire stop markers.
	m.white.addBox(0, 0.043, 2.02, 5.6, 0.006, 0.10)
	m.white.addBox(0, 0.043, -1.72, 5.6, 0.006, 0.10)
	m.white.addBox(-2.75, 0.043, 0.15, 0.10, 0.006, 3.84)
	m.white.addBox(2.75, 0.043, 0.15, 0.10, 0.006, 3.84)
	// Front wheel stop T-bars in high-vis sidewall paint.
	m.sidewall.addBox(-1.25, 0.044, 1.35, 0.72, 0.008, 0.09)
	m.sidewall.addBox(1.25, 0.044, 1.35, 0.72, 0.008, 0.09)
	m.team.addBox(0, 0.044, 1.65, 1.80, 0.008, 0.12)

	// Rear gantry anchor baseplate and twin vertical carbon-steel columns.
	m.steel.addBox(0, 0.08, -1.85, 2.4, 0.08, 0.72)
	for _, x := range []float64{-0.85, 0.85} {
		m.carbon.addBox(x, 1.75, -1.85, 0.28, 3.30, 0.34)
		m.team.addBox(x, 1.75, -1.66, 0.22, 2.85, 0.06)
		// Diagonal gusset strut into cantilevered boom.
		m.steel.addTube([3]float64{x, 2.35, -1.68}, [3]float64{x, 3.25, -0.45}, 0.045, 10)
	}
	// Rear cross-brace and pneumatic air manifold tank.
	m.steel.addBox(0, 1.60, -1.85, 1.50, 0.14, 0.16)
	m.steel.addCylinderX(-0.68, 0.68, 2.15, -1.85, 0.14, 0.14, 14)
	m.team.addBox(0, 2.85, -1.82, 1.96, 0.42, 0.26)

	// Overhead cantilevered twin carbon gantry boom extending over the pit box.
	m.carbon.addBox(0, 3.38, -0.15, 2.15, 0.24, 3.75)
	m.team.addBox(-1.09, 3.38, -0.15, 0.06, 0.20, 3.55)
	m.team.addBox(1.09, 3.38, -0.15, 0.06, 0.20, 3.55)
	// Transverse steel cross-bars for air hose reels.
	for _, z := range []float64{-0.95, 0.75} {
		m.steel.addBox(0, 3.24, z, 3.60, 0.10, 0.14)
		m.carbon.addBox(-1.82, 3.24, z, 0.14, 0.16, 0.22)
		m.carbon.addBox(1.82, 3.24, z, 0.14, 0.16, 0.22)
	}

	// Overhead pit-release traffic light bar at the front tip of the boom.
	m.carbon.addBox(0, 3.12, 1.62, 1.32, 0.28, 0.22)
	m.carbon.addBox(0, 3.26, 1.72, 1.34, 0.04, 0.18) // visor hood
	for i := 0; i < 4; i++ {
		lx := -0.45 + float64(i)*0.30
		m.emissiveRed.addCylinderZ(lx, 3.16, 1.72, 1.76, 0.055, 0.055, 12)
	}
	for i := 0; i < 2; i++ {
		lx := -0.18 + float64(i)*0.36
		m.emissiveGreen.addCylinderZ(lx, 3.04, 1.72, 1.76, 0.045, 0.045, 12)
	}

	// 4 suspended coiled pneumatic air hoses + wheel guns at each corner.
	hoseCorners := [][2]float64{
		{-1.55, -0.95},
		{1.55, -0.95},
		{-1.55, 0.75},
		{1.55, 0.75},
	}
	for _, c := range hoseCorners {
		swayX := (rng.float64() - 0.5) * 0.08
		swayZ := (rng.float64() - 0.5) * 0.08
		top := [3]float64{c[0], 3.19, c[1]}
		bot := [3]float64{c[0] + swayX, 1.48, c[1] + swayZ}
		m.steel.addCylinderY(c[0], 3.16, 3.22, c[1], 0.09, 0.09, 12) // overhead swivel reel
		mpstAddCoiledHose(m.hose, top, bot, 9, 0.075, 0.018)
		// Pneumatic wheel-gun body + socket + grip.
		m.steel.addCylinderZ(bot[0], bot[1]-0.05, bot[2]-0.13, bot[2]+0.11, 0.042, 0.036, 10)
		m.steel.addCylinderZ(bot[0], bot[1]-0.05, bot[2]+0.11, bot[2]+0.18, 0.022, 0.022, 10)
		m.team.addBox(bot[0], bot[1]-0.14, bot[2]-0.02, 0.045, 0.13, 0.055)
	}

	// Stacked slick racing tires split left/right along the rear pit box.
	leftCount := opts.Tires / 2
	rightCount := opts.Tires - leftCount
	mpstAddTireStack(m, -2.15, 0.04, -1.25, leftCount, 0.34, 0.28, rng)
	mpstAddTireStack(m, 2.15, 0.04, -1.25, rightCount, 0.34, 0.28, rng)

	// Front quick-lift racing jack positioned near the front stop line.
	mpstAddQuickLiftJack(m, 0.0, 0.04, 1.55)
}

// mpstBuildPitWall builds a trackside race-engineer pit-wall command stand
// with cantilevered sun canopy, 4 racing bucket seats, and triple telemetry monitors.
func mpstBuildPitWall(m *mpstMatSet, opts mpstOptions, rng *mpstRNG) {
	// Concrete/asphalt base slab.
	m.asphalt.addBox(0, 0.03, 0, 5.8, 0.06, 2.5)

	// Trackside concrete pit barrier wall (front face toward track at +Z).
	m.asphalt.addBox(0, 0.56, 0.85, 5.6, 1.00, 0.36)
	m.white.addBox(0, 0.86, 1.04, 5.58, 0.22, 0.03)
	m.team.addBox(0, 0.52, 1.04, 5.58, 0.34, 0.03)

	// Raised engineer platform deck behind the pit wall.
	m.steel.addBox(0, 0.22, -0.22, 5.4, 0.32, 1.75)
	m.carbon.addBox(0, 0.39, -0.22, 5.36, 0.04, 1.72)

	// Front command desk console.
	m.carbon.addBox(0, 1.08, 0.42, 4.95, 0.10, 0.56)
	m.team.addBox(0, 0.78, 0.65, 4.95, 0.54, 0.08)

	// 4 contoured racing bucket seats along the command stand.
	for i := 0; i < 4; i++ {
		sx := -1.80 + float64(i)*1.20
		mpstAddBucketSeat(m, sx, 0.41, -0.35)
	}

	// Triple glowing telemetry monitors angled toward the engineers.
	monitorXs := []float64{-1.45, 0.0, 1.45}
	for i, mx := range monitorXs {
		yaw := (float64(i) - 1.0) * -0.14
		// Monitor pedestal arm.
		m.steel.addCylinderY(mx, 1.13, 1.44, 0.48, 0.035, 0.035, 10)
		// Carbon bezel housing.
		m.carbon.addOrientedBox(mx, 1.56, 0.48, 0.96, 0.52, 0.06, -0.10, yaw, 0)
		// Glowing telemetry screen face (facing -Z toward seats).
		m.emissiveGreen.addOrientedBox(mx, 1.56, 0.445, 0.88, 0.44, 0.015, -0.10, yaw, 0)
		// Red live-timing alert strip across top of screen.
		m.emissiveRed.addOrientedBox(mx, 1.73, 0.44, 0.82, 0.045, 0.018, -0.10, yaw, 0)
	}

	// Cantilevered overhead sun canopy supported by 3 swept carbon stanchions.
	for _, px := range []float64{-2.35, 0.0, 2.35} {
		m.carbon.addBox(px, 1.55, -0.96, 0.16, 2.32, 0.22)
		m.steel.addTube([3]float64{px, 2.15, -0.88}, [3]float64{px, 2.68, 0.25}, 0.038, 10)
	}
	m.carbon.addOrientedBox(0, 2.74, -0.05, 5.55, 0.12, 2.35, -0.06, 0, 0)
	m.team.addBox(0, 2.74, 1.12, 5.58, 0.16, 0.08)
	// Overhead LED worklight strip & timing antenna mast.
	m.emissiveGreen.addBox(0, 2.66, 0.20, 4.20, 0.03, 0.06)
	m.steel.addCylinderY(2.20, 2.80, 3.65, -0.75, 0.024, 0.012, 10)
	m.emissiveRed.addCylinderY(2.20, 3.65, 3.74, -0.75, 0.032, 0.032, 10)

	// Side stack of spare slick tires at the right end of the stand.
	mpstAddTireStack(m, 2.48, 0.06, 0.05, opts.Tires, 0.30, 0.24, rng)
}

// mpstBuildGarage builds an open motorsport paddock garage bay with rolling red/team
// tool cabinet, tire warmer rack, and spare Formula-1 nosecone front wing.
func mpstBuildGarage(m *mpstMatSet, opts mpstOptions, rng *mpstRNG) {
	// Garage floor slab with painted bay markings.
	m.asphalt.addBox(0, 0.025, 0, 6.2, 0.05, 4.8)
	m.white.addBox(0, 0.053, 2.28, 5.8, 0.006, 0.10)
	m.team.addBox(0, 0.053, 2.12, 5.8, 0.006, 0.08)

	// Open-front structural garage bay shell (back wall + partial side walls + roof beam).
	m.carbon.addBox(0, 1.75, -2.30, 6.0, 3.40, 0.18)
	m.white.addBox(0, 1.95, -2.19, 5.6, 2.50, 0.03)
	m.team.addBox(0, 1.05, -2.18, 5.6, 0.42, 0.04)

	for _, sx := range []float64{-2.92, 2.92} {
		m.carbon.addBox(sx, 1.75, -0.35, 0.16, 3.40, 3.90)
		m.steel.addBox(sx, 1.75, 1.95, 0.18, 3.40, 0.18)
		m.team.addBox(sx*0.96, 1.05, -0.35, 0.04, 0.42, 3.70)
	}

	// Overhead steel roof portal and ceiling LED light fixtures.
	m.steel.addBox(0, 3.40, 1.95, 6.0, 0.22, 0.22)
	m.carbon.addBox(0, 3.48, -0.18, 6.1, 0.14, 4.50)
	for _, lz := range []float64{-0.95, 0.65} {
		m.carbon.addBox(0, 3.36, lz, 3.80, 0.06, 0.22)
		m.emissiveGreen.addBox(0, 3.32, lz, 3.55, 0.025, 0.14)
	}
	// Garage bay status light above entrance.
	m.carbon.addBox(0, 3.18, 2.08, 0.85, 0.20, 0.14)
	m.emissiveRed.addBox(-0.20, 3.18, 2.16, 0.28, 0.10, 0.03)
	m.emissiveGreen.addBox(0.20, 3.18, 2.16, 0.28, 0.10, 0.03)

	// Rolling team tool cabinet on left side.
	mpstAddToolCabinet(m, -1.95, 0.05, -1.25)

	// Multi-tier steel tire warmer rack on right side holding opts.Tires upright tires.
	mpstAddTireWarmerRack(m, 1.85, 0.05, -0.95, opts.Tires, rng)

	// Spare Formula-1 nosecone and multi-element front wing on a steel stand at rear center.
	mpstAddSpareNosecone(m, 0.0, 0.05, -1.15)
}

// mpstBuildFuelRig builds an endurance/NASCAR pit-lane overhead refueling rig with
// fuel tower drum, swiveling hose boom, and red/white concrete pit wall.
func mpstBuildFuelRig(m *mpstMatSet, opts mpstOptions, rng *mpstRNG) {
	// Pit-lane asphalt apron.
	m.asphalt.addBox(0, 0.02, 0.15, 5.4, 0.04, 3.8)

	// Red/team & white concrete pit wall blocks along z = -0.55.
	blockW := 0.82
	for i := 0; i < 6; i++ {
		bx := -2.05 + float64(i)*blockW
		m.asphalt.addBox(bx, 0.52, -0.55, blockW-0.02, 0.96, 0.42)
		if i%2 == 0 {
			m.team.addBox(bx, 0.72, -0.33, blockW-0.04, 0.48, 0.03)
		} else {
			m.white.addBox(bx, 0.72, -0.33, blockW-0.04, 0.48, 0.03)
		}
	}

	// Quad-post braced steel fuel tower behind pit wall (at z = -1.25).
	tx, tz := -0.45, -1.25
	for _, dx := range []float64{-0.48, 0.48} {
		for _, dz := range []float64{-0.48, 0.48} {
			m.steel.addCylinderY(tx+dx, 0.04, 3.25, tz+dz, 0.045, 0.045, 10)
		}
	}
	// Cross-bracing and elevated platform for fuel drum.
	m.steel.addTube([3]float64{tx - 0.48, 0.4, tz + 0.48}, [3]float64{tx + 0.48, 1.8, tz + 0.48}, 0.025, 8)
	m.steel.addTube([3]float64{tx + 0.48, 0.4, tz + 0.48}, [3]float64{tx - 0.48, 1.8, tz + 0.48}, 0.025, 8)
	m.steel.addBox(tx, 2.05, tz, 1.15, 0.10, 1.15)

	// Large cylindrical stainless steel overhead fuel drum tank + team livery band.
	m.steel.addCylinderY(tx, 2.10, 3.45, tz, 0.46, 0.46, 20)
	m.team.addCylinderY(tx, 2.55, 3.05, tz, 0.472, 0.472, 20)
	m.carbon.addCylinderY(tx, 3.45, 3.62, tz, 0.22, 0.16, 14) // pressure vent cap

	// Overhead swiveling steel hose boom extending out over the pit box (+Z).
	boomY := 3.52
	m.steel.addCylinderY(tx, 3.25, 3.85, tz, 0.065, 0.065, 12)
	m.steel.addCylinderZ(tx, boomY, tz, 1.25, 0.048, 0.042, 12)
	m.steel.addTube([3]float64{tx, 3.82, tz}, [3]float64{tx, boomY, 1.05}, 0.022, 8) // tension stay

	// Suspended heavy-duty refueling hose + dry-break nozzle.
	sway := (rng.float64() - 0.5) * 0.12
	mpstAddCoiledHose(m.hose, [3]float64{tx, boomY - 0.05, 1.12}, [3]float64{tx + sway, 1.18, 1.18}, 6, 0.095, 0.034)
	m.steel.addCylinderZ(tx+sway, 1.12, 1.02, 1.38, 0.048, 0.036, 12)
	m.team.addBox(tx+sway, 1.02, 1.12, 0.07, 0.14, 0.18)

	// Fuel-flow status and pressure telemetry panel on the pit wall.
	m.carbon.addBox(0.95, 1.32, -0.55, 0.72, 0.52, 0.22)
	m.emissiveGreen.addBox(0.80, 1.36, -0.43, 0.26, 0.26, 0.025)
	m.emissiveRed.addBox(1.12, 1.36, -0.43, 0.20, 0.26, 0.025)

	// Trackside staged stack of slick tires ready for the stop.
	mpstAddTireStack(m, 1.65, 0.04, 0.35, opts.Tires, 0.34, 0.28, rng)
}

// mpstBuildStartArch builds a grand racing circuit start/finish steel truss bridge
// gantry with overhead 5-light launch signal pods and checkered sponsor fascia.
func mpstBuildStartArch(m *mpstMatSet, opts mpstOptions, rng *mpstRNG) {
	spanHalf := 4.40
	bridgeY := 5.10
	bridgeH := 1.25
	bridgeD := 1.15

	// Twin vertical steel lattice truss towers on concrete footings.
	for _, side := range []float64{-1.0, 1.0} {
		cx := side * spanHalf
		m.asphalt.addBox(cx, 0.18, 0, 1.20, 0.36, 1.50)

		// 4 vertical steel corner chords per tower.
		for _, dx := range []float64{-0.38, 0.38} {
			for _, dz := range []float64{-0.46, 0.46} {
				m.steel.addCylinderY(cx+dx, 0.36, bridgeY+bridgeH, dz, 0.055, 0.055, 10)
			}
		}
		// Horizontal rings and diagonal X-bracing up the tower.
		bays := 5
		bayH := (bridgeY - 0.36) / float64(bays)
		for b := 0; b < bays; b++ {
			y0 := 0.36 + float64(b)*bayH
			y1 := y0 + bayH
			m.steel.addBox(cx, y1, 0, 0.84, 0.06, 0.98)
			m.steel.addTube([3]float64{cx - 0.38, y0, 0.46}, [3]float64{cx + 0.38, y1, 0.46}, 0.028, 8)
			m.steel.addTube([3]float64{cx + 0.38, y0, 0.46}, [3]float64{cx - 0.38, y1, 0.46}, 0.028, 8)
			m.steel.addTube([3]float64{cx - 0.38, y0, -0.46}, [3]float64{cx + 0.38, y1, -0.46}, 0.028, 8)
			m.steel.addTube([3]float64{cx + 0.38, y0, -0.46}, [3]float64{cx - 0.38, y1, -0.46}, 0.028, 8)
		}
	}

	// Main horizontal overhead truss bridge deck & top chords.
	bridgeLen := spanHalf*2.0 + 0.90
	m.steel.addBox(0, bridgeY, 0, bridgeLen, 0.12, bridgeD)
	m.steel.addBox(0, bridgeY+bridgeH, 0, bridgeLen, 0.12, bridgeD)
	// Team livery top and bottom fascia trim rails.
	for _, fz := range []float64{-bridgeD/2 - 0.03, bridgeD/2 + 0.03} {
		m.team.addBox(0, bridgeY+bridgeH+0.09, fz, bridgeLen, 0.14, 0.08)
		m.team.addBox(0, bridgeY-0.06, fz, bridgeLen, 0.12, 0.08)
	}

	// Checkered sponsor fascia tiles across front and rear faces.
	cols := 14
	rows := 2
	tileW := (bridgeLen - 0.40) / float64(cols)
	tileH := (bridgeH - 0.18) / float64(rows)
	for _, fz := range []float64{-bridgeD/2 - 0.015, bridgeD/2 + 0.015} {
		for r := 0; r < rows; r++ {
			ty := bridgeY + 0.09 + (float64(r)+0.5)*tileH
			for c := 0; c < cols; c++ {
				tx := -(bridgeLen-0.40)/2 + (float64(c)+0.5)*tileW
				if (r+c)%2 == 0 {
					m.white.addBox(tx, ty, fz, tileW-0.01, tileH-0.01, 0.04)
				} else {
					m.carbon.addBox(tx, ty, fz, tileW-0.01, tileH-0.01, 0.04)
				}
			}
		}
	}

	// 5 overhead FIA-style start launch signal light pods suspended below the bridge.
	for i := 0; i < 5; i++ {
		px := -2.20 + float64(i)*1.10
		m.steel.addCylinderY(px, bridgeY-0.55, bridgeY, 0, 0.035, 0.035, 10)
		m.carbon.addBox(px, bridgeY-0.88, 0, 0.56, 0.68, 0.34)
		// Visor hoods + twin red launch lamps + lower green go lamp on front face (+Z).
		m.carbon.addBox(px, bridgeY-0.56, 0.22, 0.56, 0.04, 0.18)
		m.emissiveRed.addCylinderZ(px-0.13, bridgeY-0.76, 0.16, 0.21, 0.085, 0.085, 12)
		m.emissiveRed.addCylinderZ(px+0.13, bridgeY-0.76, 0.16, 0.21, 0.085, 0.085, 12)
		m.emissiveGreen.addCylinderZ(px, bridgeY-1.02, 0.16, 0.21, 0.075, 0.075, 12)
	}

	// Flanking trackside stacked tire barriers protecting the steel tower bases.
	leftTires := opts.Tires / 2
	rightTires := opts.Tires - leftTires
	mpstAddTireStack(m, -spanHalf+0.98, 0.0, 0.55, leftTires, 0.34, 0.28, rng)
	mpstAddTireStack(m, spanHalf-0.98, 0.0, 0.55, rightTires, 0.34, 0.28, rng)
}

// mpstBuildTiresBarrier builds a trackside stacked racing slick tire barrier wall
// with colored sidewall stripes, retaining straps, and impact foam pads.
func mpstBuildTiresBarrier(m *mpstMatSet, opts mpstOptions, rng *mpstRNG) {
	cols := opts.Tires // 2..8 tire columns
	tireR := 0.34
	tireH := 0.28
	spacing := tireR * 2.04
	wallW := float64(cols)*spacing + 0.50

	// Asphalt verge pad grounded at y=0.
	m.asphalt.addBox(0, 0.02, 0, wallW+0.60, 0.04, 1.60)

	// Multi-column stacked slick tire barrier (3 tires high per column).
	stackHeight := 3
	startX := -0.5 * float64(cols-1) * spacing
	for c := 0; c < cols; c++ {
		cx := startX + float64(c)*spacing
		jitterZ := (rng.float64() - 0.5) * 0.03
		mpstAddTireStack(m, cx, 0.04, jitterZ, stackHeight, tireR, tireH, rng)
	}

	// Horizontal steel retaining straps binding the tire columns together.
	for _, sy := range []float64{0.32, 0.62} {
		m.steel.addBox(0, sy, tireR+0.02, float64(cols-1)*spacing+0.45, 0.045, 0.03)
		m.steel.addBox(0, sy, -tireR-0.02, float64(cols-1)*spacing+0.45, 0.045, 0.03)
	}

	// High-density impact foam buffer pads strapped across the front face (+Z).
	padCount := (cols + 1) / 2
	if padCount < 1 {
		padCount = 1
	}
	padW := (float64(cols) * spacing) / float64(padCount)
	for i := 0; i < padCount; i++ {
		px := -0.5*float64(cols)*spacing + (float64(i)+0.5)*padW
		if i%2 == 0 {
			m.team.addBox(px, 0.46, tireR+0.09, padW-0.08, 0.72, 0.12)
		} else {
			m.white.addBox(px, 0.46, tireR+0.09, padW-0.08, 0.72, 0.12)
		}
		m.sidewall.addBox(px, 0.72, tireR+0.155, padW-0.14, 0.10, 0.02)
	}

	// Marshalling LED warning flag beacon post at the right end of the barrier.
	postX := wallW*0.5 + 0.06
	m.steel.addCylinderY(postX, 0.04, 1.55, 0, 0.038, 0.038, 10)
	m.carbon.addBox(postX, 1.65, 0, 0.24, 0.36, 0.16)
	m.emissiveRed.addBox(postX, 1.73, 0.085, 0.16, 0.11, 0.02)
	m.emissiveGreen.addBox(postX, 1.57, 0.085, 0.16, 0.11, 0.02)
}

// ---------------------------------------------------------------------------
// Reusable motorsport prop sub-builders
// ---------------------------------------------------------------------------

func mpstAddTireStack(m *mpstMatSet, cx, yBase, cz float64, count int, outerR, height float64, rng *mpstRNG) {
	for i := 0; i < count; i++ {
		jx := (rng.float64() - 0.5) * 0.015
		jz := (rng.float64() - 0.5) * 0.015
		mpstAddFlatRacingTire(m, cx+jx, yBase+float64(i)*height, cz+jz, outerR, height)
	}
}

func mpstAddFlatRacingTire(m *mpstMatSet, cx, y0, cz, outerR, height float64) {
	y1 := y0 + height
	rimR := outerR * 0.58
	// Main slick tire tread cylinder + shoulder bevel rings.
	m.rubber.addCylinderY(cx, y0+height*0.10, y1-height*0.10, cz, outerR, outerR, 20)
	m.rubber.addCylinderY(cx, y0, y0+height*0.10, cz, outerR*0.92, outerR, 20)
	m.rubber.addCylinderY(cx, y1-height*0.10, y1, cz, outerR, outerR*0.92, 20)
	// Recessed metallic wheel rim & center-lock nut.
	m.steel.addCylinderY(cx, y0+height*0.12, y1-height*0.12, cz, rimR, rimR, 16)
	m.carbon.addCylinderY(cx, y0+height*0.20, y1-height*0.18, cz, rimR*0.55, rimR*0.55, 14)
	m.steel.addCylinderY(cx, y0+height*0.08, y1-height*0.06, cz, rimR*0.22, rimR*0.22, 10)
	// Colored compound sidewall ring on top & bottom faces.
	m.sidewall.addTorusY(cx, y1-0.012, cz, outerR*0.76, 0.018, 20, 8)
	m.sidewall.addTorusY(cx, y0+0.012, cz, outerR*0.76, 0.018, 20, 8)
}

func mpstAddUprightRacingTire(m *mpstMatSet, cx, yBottom, cz, outerR, width float64) {
	cy := yBottom + outerR
	rimR := outerR * 0.58
	m.rubber.addCylinderX(cx-width*0.42, cx+width*0.42, cy, cz, outerR, outerR, 20)
	m.rubber.addCylinderX(cx-width*0.50, cx-width*0.42, cy, cz, outerR*0.92, outerR, 20)
	m.rubber.addCylinderX(cx+width*0.42, cx+width*0.50, cy, cz, outerR, outerR*0.92, 20)
	m.steel.addCylinderX(cx-width*0.44, cx+width*0.44, cy, cz, rimR, rimR, 16)
	m.sidewall.addCylinderX(cx-width*0.48, cx-width*0.45, cy, cz, outerR*0.80, outerR*0.80, 18)
	m.sidewall.addCylinderX(cx+width*0.45, cx+width*0.48, cy, cz, outerR*0.80, outerR*0.80, 18)
}

func mpstAddQuickLiftJack(m *mpstMatSet, cx, yBase, cz float64) {
	// Low front lifting scoop plate + twin roller wheels.
	m.steel.addBox(cx, yBase+0.03, cz-0.24, 0.42, 0.025, 0.24)
	m.rubber.addCylinderX(cx-0.23, cx-0.17, yBase+0.055, cz-0.06, 0.055, 0.055, 12)
	m.rubber.addCylinderX(cx+0.17, cx+0.23, yBase+0.055, cz-0.06, 0.055, 0.055, 12)
	m.steel.addCylinderX(cx-0.24, cx+0.24, yBase+0.055, cz-0.06, 0.020, 0.020, 10)
	// Angled tubular lifting lever & T-bar grip.
	m.steel.addTube([3]float64{cx - 0.14, yBase + 0.06, cz - 0.06}, [3]float64{cx, yBase + 0.58, cz + 0.36}, 0.022, 8)
	m.steel.addTube([3]float64{cx + 0.14, yBase + 0.06, cz - 0.06}, [3]float64{cx, yBase + 0.58, cz + 0.36}, 0.022, 8)
	m.steel.addTube([3]float64{cx, yBase + 0.58, cz + 0.36}, [3]float64{cx, yBase + 1.08, cz + 0.76}, 0.024, 10)
	m.team.addCylinderX(cx-0.22, cx+0.22, yBase+1.08, cz+0.76, 0.026, 0.026, 10)
}

func mpstAddBucketSeat(m *mpstMatSet, cx, yBase, cz float64) {
	// Pedestal mount.
	m.steel.addCylinderY(cx, yBase, yBase+0.36, cz, 0.05, 0.06, 10)
	m.steel.addBox(cx, yBase+0.02, cz, 0.36, 0.04, 0.36)
	// Seat cushion & side bolsters.
	m.carbon.addBox(cx, yBase+0.40, cz+0.04, 0.48, 0.10, 0.48)
	m.team.addBox(cx-0.22, yBase+0.48, cz+0.04, 0.07, 0.12, 0.46)
	m.team.addBox(cx+0.22, yBase+0.48, cz+0.04, 0.07, 0.12, 0.46)
	// Angled backrest shell & headrest.
	m.carbon.addOrientedBox(cx, yBase+0.82, cz-0.20, 0.46, 0.78, 0.10, -0.18, 0, 0)
	m.team.addOrientedBox(cx, yBase+0.84, cz-0.145, 0.32, 0.62, 0.04, -0.18, 0, 0)
	m.carbon.addOrientedBox(cx, yBase+1.26, cz-0.28, 0.28, 0.20, 0.11, -0.12, 0, 0)
}

func mpstAddToolCabinet(m *mpstMatSet, cx, yBase, cz float64) {
	// 4 rubber caster wheels.
	for _, dx := range []float64{-0.52, 0.52} {
		for _, dz := range []float64{-0.26, 0.26} {
			m.rubber.addCylinderX(cx+dx-0.025, cx+dx+0.025, yBase+0.05, cz+dz, 0.05, 0.05, 10)
		}
	}
	// Main painted steel cabinet body & brushed stainless worktop.
	m.team.addBox(cx, yBase+0.56, cz, 1.24, 0.92, 0.68)
	m.steel.addBox(cx, yBase+1.04, cz, 1.28, 0.05, 0.72)
	// 5 drawer fronts with brushed steel handles.
	for i := 0; i < 5; i++ {
		dy := yBase + 0.20 + float64(i)*0.165
		m.carbon.addBox(cx, dy, cz+0.345, 1.12, 0.13, 0.02)
		m.steel.addBox(cx, dy+0.03, cz+0.365, 0.92, 0.025, 0.025)
	}
	// Side push handle.
	m.steel.addTube([3]float64{cx + 0.62, yBase + 0.92, cz - 0.22}, [3]float64{cx + 0.74, yBase + 0.92, cz - 0.22}, 0.018, 8)
	m.steel.addTube([3]float64{cx + 0.62, yBase + 0.92, cz + 0.22}, [3]float64{cx + 0.74, yBase + 0.92, cz + 0.22}, 0.018, 8)
	m.steel.addTube([3]float64{cx + 0.74, yBase + 0.92, cz - 0.22}, [3]float64{cx + 0.74, yBase + 0.92, cz + 0.22}, 0.018, 8)
}

func mpstAddTireWarmerRack(m *mpstMatSet, cx, yBase, cz float64, tireCount int, rng *mpstRNG) {
	rackW := 1.65
	rackD := 0.76
	rackH := 1.85
	// 4 vertical steel posts + 2 horizontal tire cradle tiers.
	for _, dx := range []float64{-rackW / 2, rackW / 2} {
		for _, dz := range []float64{-rackD / 2, rackD / 2} {
			m.steel.addCylinderY(cx+dx, yBase, yBase+rackH, cz+dz, 0.032, 0.032, 10)
		}
	}
	for _, ty := range []float64{yBase + 0.26, yBase + 1.06} {
		m.steel.addCylinderX(cx-rackW/2, cx+rackW/2, ty, cz-0.22, 0.028, 0.028, 10)
		m.steel.addCylinderX(cx-rackW/2, cx+rackW/2, ty, cz+0.22, 0.028, 0.028, 10)
	}
	// Heater controller box with status LEDs.
	m.carbon.addBox(cx+rackW/2+0.10, yBase+1.35, cz, 0.16, 0.34, 0.28)
	m.emissiveRed.addBox(cx+rackW/2+0.185, yBase+1.42, cz-0.06, 0.02, 0.08, 0.08)
	m.emissiveGreen.addBox(cx+rackW/2+0.185, yBase+1.42, cz+0.06, 0.02, 0.08, 0.08)

	// Place upright slick tires across bottom and top tiers.
	bottomTier := (tireCount + 1) / 2
	topTier := tireCount - bottomTier
	for i := 0; i < bottomTier; i++ {
		tx := cx - rackW*0.36 + (float64(i)+0.5)*(rackW*0.72)/float64(bottomTier)
		jz := (rng.float64() - 0.5) * 0.02
		mpstAddUprightRacingTire(m, tx, yBase+0.24, cz+jz, 0.31, 0.24)
	}
	for i := 0; i < topTier; i++ {
		tx := cx - rackW*0.36 + (float64(i)+0.5)*(rackW*0.72)/float64(topTier)
		jz := (rng.float64() - 0.5) * 0.02
		mpstAddUprightRacingTire(m, tx, yBase+1.04, cz+jz, 0.31, 0.24)
	}
}

func mpstAddSpareNosecone(m *mpstMatSet, cx, yBase, cz float64) {
	// Steel A-frame wing stand.
	m.steel.addBox(cx, yBase+0.025, cz, 1.35, 0.05, 0.72)
	m.steel.addCylinderY(cx-0.45, yBase+0.05, yBase+0.68, cz, 0.026, 0.026, 10)
	m.steel.addCylinderY(cx+0.45, yBase+0.05, yBase+0.68, cz, 0.026, 0.026, 10)
	m.steel.addBox(cx, yBase+0.68, cz, 1.05, 0.04, 0.14)

	// Tapered Formula-1 nosecone body in team livery.
	m.team.addOrientedBox(cx, yBase+0.78, cz-0.12, 0.32, 0.22, 0.88, 0.12, 0, 0)
	m.team.addOrientedBox(cx, yBase+0.72, cz+0.42, 0.20, 0.14, 0.38, 0.18, 0, 0)
	// Multi-element carbon front wing planes + vertical aerodynamic endplates.
	m.carbon.addOrientedBox(cx, yBase+0.64, cz+0.48, 1.85, 0.04, 0.34, 0.08, 0, 0)
	m.team.addOrientedBox(cx, yBase+0.72, cz+0.36, 1.76, 0.035, 0.18, 0.22, 0, 0)
	m.carbon.addBox(cx-0.92, yBase+0.74, cz+0.44, 0.04, 0.28, 0.44)
	m.carbon.addBox(cx+0.92, yBase+0.74, cz+0.44, 0.04, 0.28, 0.44)
}

func mpstAddCoiledHose(sub *mpstSubmesh, start, end [3]float64, coils int, coilR, tubeR float64) {
	steps := coils * 8
	if steps < 12 {
		steps = 12
	}
	prev := start
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// Taper coil radius at ends so hose meets swivel and wheel-gun cleanly.
		env := math.Sin(t * math.Pi)
		r := coilR * math.Min(1.0, env*2.4)
		angle := t * float64(coils) * 2.0 * math.Pi
		cur := [3]float64{
			start[0] + (end[0]-start[0])*t + r*math.Cos(angle),
			start[1] + (end[1]-start[1])*t,
			start[2] + (end[2]-start[2])*t + r*math.Sin(angle),
		}
		sub.addTube(prev, cur, tubeR, 6)
		prev = cur
	}
}

// ---------------------------------------------------------------------------
// Geometry primitives & mesh builder
// ---------------------------------------------------------------------------

type mpstSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpstSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpstNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpstSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mpstSubmesh) addQuad(p0, p1, p2, p3 [3]float64, n [3]float64) {
	v0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	v1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	v2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	v3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addTri(v0, v1, v2)
	m.addTri(v0, v2, v3)
}

func (m *mpstSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (m *mpstSubmesh) addOrientedBox(cx, cy, cz, sx, sy, sz, rotX, rotY, rotZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xform := func(x, y, z float64) [3]float64 {
		rx, ry, rz := mpstRotateXYZ(x, y, z, rotX, rotY, rotZ)
		return [3]float64{cx + rx, cy + ry, cz + rz}
	}
	xnorm := func(nx, ny, nz float64) [3]float64 {
		rx, ry, rz := mpstRotateXYZ(nx, ny, nz, rotX, rotY, rotZ)
		return [3]float64{rx, ry, rz}
	}

	// +Z front
	m.addQuad(xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz), xnorm(0, 0, 1))
	// -Z back
	m.addQuad(xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz), xnorm(0, 0, -1))
	// +X right
	m.addQuad(xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz), xnorm(1, 0, 0))
	// -X left
	m.addQuad(xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz), xnorm(-1, 0, 0))
	// +Y top
	m.addQuad(xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz), xnorm(0, 1, 0))
	// -Y bottom
	m.addQuad(xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz), xnorm(0, -1, 0))
}

func (m *mpstSubmesh) addCylinderY(cx, y0, y1, cz, rBottom, rTop float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	if y1 < y0 {
		y0, y1 = y1, y0
		rBottom, rTop = rTop, rBottom
	}
	h := y1 - y0
	slope := (rBottom - rTop) / math.Max(h, 1e-6)

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := m.addVertex(cx+rBottom*c0, y0, cz+rBottom*s0, c0, slope, s0, u0, 0)
		v1 := m.addVertex(cx+rBottom*c1, y0, cz+rBottom*s1, c1, slope, s1, u1, 0)
		v2 := m.addVertex(cx+rTop*c1, y1, cz+rTop*s1, c1, slope, s1, u1, 1)
		v3 := m.addVertex(cx+rTop*c0, y1, cz+rTop*s0, c0, slope, s0, u0, 1)
		m.addTri(v0, v2, v1)
		m.addTri(v0, v3, v2)
	}
	// Caps.
	if rTop > 1e-6 {
		tc := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := m.addVertex(cx+rTop*math.Cos(a0), y1, cz+rTop*math.Sin(a0), 0, 1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.addVertex(cx+rTop*math.Cos(a1), y1, cz+rTop*math.Sin(a1), 0, 1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.addTri(tc, v1, v0)
		}
	}
	if rBottom > 1e-6 {
		bc := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := m.addVertex(cx+rBottom*math.Cos(a0), y0, cz+rBottom*math.Sin(a0), 0, -1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := m.addVertex(cx+rBottom*math.Cos(a1), y0, cz+rBottom*math.Sin(a1), 0, -1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			m.addTri(bc, v0, v1)
		}
	}
}

func (m *mpstSubmesh) addCylinderX(x0, x1, cy, cz, r0, r1 float64, segs int) {
	m.addTubeTapered([3]float64{x0, cy, cz}, [3]float64{x1, cy, cz}, r0, r1, segs)
}

func (m *mpstSubmesh) addCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	m.addTubeTapered([3]float64{cx, cy, z0}, [3]float64{cx, cy, z1}, r0, r1, segs)
}

func (m *mpstSubmesh) addTube(p0, p1 [3]float64, r float64, segs int) {
	m.addTubeTapered(p0, p1, r, r, segs)
}

func (m *mpstSubmesh) addTubeTapered(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	// Build orthonormal frame (u, v, axis).
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mpstCross3(refX, refY, refZ, ax, ay, az)
	ux, uy, uz = mpstNormalize3(ux, uy, uz)
	vx, vy, vz := mpstCross3(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mpstNormalize3(vx, vy, vz)

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0x, n0y, n0z := ux*c0+vx*s0, uy*c0+vy*s0, uz*c0+vz*s0
		n1x, n1y, n1z := ux*c1+vx*s1, uy*c1+vy*s1, uz*c1+vz*s1

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := m.addVertex(p0[0]+n0x*r0, p0[1]+n0y*r0, p0[2]+n0z*r0, n0x, n0y, n0z, u0, 0)
		i1 := m.addVertex(p0[0]+n1x*r0, p0[1]+n1y*r0, p0[2]+n1z*r0, n1x, n1y, n1z, u1, 0)
		i2 := m.addVertex(p1[0]+n1x*r1, p1[1]+n1y*r1, p1[2]+n1z*r1, n1x, n1y, n1z, u1, 1)
		i3 := m.addVertex(p1[0]+n0x*r1, p1[1]+n0y*r1, p1[2]+n0z*r1, n0x, n0y, n0z, u0, 1)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}
	// End caps.
	if r0 > 1e-6 {
		cIdx := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := m.addVertex(p0[0]+(ux*c0+vx*s0)*r0, p0[1]+(uy*c0+vy*s0)*r0, p0[2]+(uz*c0+vz*s0)*r0, -ax, -ay, -az, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.addVertex(p0[0]+(ux*c1+vx*s1)*r0, p0[1]+(uy*c1+vy*s1)*r0, p0[2]+(uz*c1+vz*s1)*r0, -ax, -ay, -az, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(cIdx, v1, v0)
		}
	}
	if r1 > 1e-6 {
		cIdx := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := m.addVertex(p1[0]+(ux*c0+vx*s0)*r1, p1[1]+(uy*c0+vy*s0)*r1, p1[2]+(uz*c0+vz*s0)*r1, ax, ay, az, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.addVertex(p1[0]+(ux*c1+vx*s1)*r1, p1[1]+(uy*c1+vy*s1)*r1, p1[2]+(uz*c1+vz*s1)*r1, ax, ay, az, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(cIdx, v0, v1)
		}
	}
}

func (m *mpstSubmesh) addTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	base := uint32(len(m.positions))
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
			nx := cp * ct
			ny := sp
			nz := cp * st
			m.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := base + uint32(i+1)*stride + uint32(j)
			i2 := base + uint32(i+1)*stride + uint32(j+1)
			i3 := base + uint32(i)*stride + uint32(j+1)
			m.addTri(i0, i2, i1)
			m.addTri(i0, i3, i2)
		}
	}
}

// ---------------------------------------------------------------------------
// Math, color, PRNG, and file helpers
// ---------------------------------------------------------------------------

type mpstRNG struct {
	state uint64
}

func mpstNewRNG(seed int64) *mpstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpstRNG{state: s}
}

func (r *mpstRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpstRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mpstNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mpstCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mpstRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return x, y, z
}

func mpstSRGBToLinear(c float64) float64 {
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

func mpstHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mpstSRGBToLinear(float64(r) / 255.0),
		mpstSRGBToLinear(float64(g) / 255.0),
		mpstSRGBToLinear(float64(b) / 255.0),
	}
}

func mpstVec4(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(rgb[0]),
		Y: float32(rgb[1]),
		Z: float32(rgb[2]),
		W: 1.0,
	}
}

func mpstIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpstCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpstCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpstCleanZero(v[0]), mpstCleanZero(v[1]), mpstCleanZero(v[2])}
}

func mpstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpitstop-*.tmp")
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
