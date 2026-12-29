package meshfo

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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

const (
	mfsbDefaultPreset = "tournament"
	mfsbDefaultScale  = 1.0
	mfsbDefaultSeed   = int64(1)
	mfsbMaxScore      = 10
)

var MeshfoosballCommand = &clikit.Command{
	Name:    "meshfoosball",
	Summary: "Generate procedural foosball table GLBs (tournament, pub, modern, retro, outdoor, mini)",
	Define:  mfsbDefine,
}

type mfsbOptions struct {
	Preset   string
	Scale    float64
	Rods     int
	Glass    bool
	GlassSet bool
	ScoreA   int
	ScoreB   int
	Finish   string
	Seed     int64
}

type mfsbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Rods      int        `json:"rods"`
	Players   int        `json:"players"`
	Glass     bool       `json:"glass"`
	ScoreA    int        `json:"scoreA"`
	ScoreB    int        `json:"scoreB"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfsbResult struct {
	clikit.Result
	mfsbReport
}

func mfsbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		rods    int
		glass   bool
		scoreA  int
		scoreB  int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mfsbDefaultPreset, "foosball table `style`: tournament, pub, modern, retro, outdoor, or mini")
	fs.Float64Var(&scale, "scale", mfsbDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&rods, "rods", 0, "number of steel player `rods`: 4, 6, or 8 (0 uses style default: 4 for mini, 8 otherwise)")
	fs.BoolVar(&glass, "glass", false, "include tempered glass top cover (enabled by default for pub unless -glass=false)")
	fs.IntVar(&scoreA, "score-a", 0, "Team A abacus `score` beads on scored side (0..10)")
	fs.IntVar(&scoreB, "score-b", 0, "Team B abacus `score` beads on scored side (0..10)")
	fs.StringVar(&finish, "finish", "", "cabinet `finish`: wood, black, chrome, or arcade (empty uses style default)")
	fs.Int64Var(&seed, "seed", mfsbDefaultSeed, "deterministic PRNG `seed` for rod poses and ball placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh foosball takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh foosball needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "tournament", "pub", "modern", "retro", "outdoor", "mini":
		default:
			return clikit.Usagef("-style must be tournament, pub, modern, retro, outdoor, or mini, got %q", preset)
		}

		if !mfsbIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		if rods != 0 && rods != 4 && rods != 6 && rods != 8 {
			return clikit.Usagef("-rods must be 4, 6, or 8 (or 0 for style default), got %d", rods)
		}

		if scoreA < 0 || scoreA > mfsbMaxScore {
			return clikit.Usagef("-score-a must be in [0, %d], got %d", mfsbMaxScore, scoreA)
		}
		if scoreB < 0 || scoreB > mfsbMaxScore {
			return clikit.Usagef("-score-b must be in [0, %d], got %d", mfsbMaxScore, scoreB)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "wood", "black", "chrome", "arcade":
			default:
				return clikit.Usagef("-finish must be wood, black, chrome, or arcade, got %q", finish)
			}
		}

		glassSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "glass" {
				glassSet = true
			}
		})

		opts := mfsbOptions{
			Preset:   preset,
			Scale:    scale,
			Rods:     rods,
			Glass:    glass,
			GlassSet: glassSet,
			ScoreA:   scoreA,
			ScoreB:   scoreB,
			Finish:   finish,
			Seed:     seed,
		}

		rep, err := mfsbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfsbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshfoosball"},
			mfsbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, rods=%d, players=%d, glass=%t, score=%d-%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Rods, rep.Players, rep.Glass, rep.ScoreA, rep.ScoreB, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mfsbConfig struct {
	preset string
	scale  float64
	rods   int
	glass  bool
	scoreA int
	scoreB int
	finish string
	seed   int64

	// Table dimensions in meters (pre-scale).
	outerLen   float64
	outerWid   float64
	innerLen   float64
	innerWid   float64
	wallThick  float64
	endThick   float64
	totalH     float64
	cabBotY    float64
	pitchY     float64
	rodY       float64
	goalW      float64
	goalH      float64
	goalDepth  float64
	rodRadius  float64
	figHeight  float64
	ballRadius float64
	hasLegs    bool
}

func mfsbNormalizeConfig(opts mfsbOptions) (mfsbConfig, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mfsbDefaultPreset
	}
	switch preset {
	case "tournament", "pub", "modern", "retro", "outdoor", "mini":
	default:
		return mfsbConfig{}, fmt.Errorf("gen mesh foosball: unsupported style %q", preset)
	}

	if !mfsbIsFinite(opts.Scale) || opts.Scale <= 0 {
		return mfsbConfig{}, fmt.Errorf("gen mesh foosball: scale must be finite and > 0, got %v", opts.Scale)
	}

	rods := opts.Rods
	if rods == 0 {
		if preset == "mini" {
			rods = 4
		} else {
			rods = 8
		}
	}
	if rods != 4 && rods != 6 && rods != 8 {
		return mfsbConfig{}, fmt.Errorf("gen mesh foosball: rods must be 4, 6, or 8, got %d", rods)
	}

	if opts.ScoreA < 0 || opts.ScoreA > mfsbMaxScore {
		return mfsbConfig{}, fmt.Errorf("gen mesh foosball: score-a must be in [0, %d], got %d", mfsbMaxScore, opts.ScoreA)
	}
	if opts.ScoreB < 0 || opts.ScoreB > mfsbMaxScore {
		return mfsbConfig{}, fmt.Errorf("gen mesh foosball: score-b must be in [0, %d], got %d", mfsbMaxScore, opts.ScoreB)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		switch preset {
		case "tournament", "retro", "mini":
			finish = "wood"
		case "pub":
			finish = "black"
		case "modern", "outdoor":
			finish = "chrome"
		}
	}
	switch finish {
	case "wood", "black", "chrome", "arcade":
	default:
		return mfsbConfig{}, fmt.Errorf("gen mesh foosball: unsupported finish %q", finish)
	}

	glass := opts.Glass
	if !opts.GlassSet && preset == "pub" {
		glass = true
	}

	cfg := mfsbConfig{
		preset: preset,
		scale:  opts.Scale,
		rods:   rods,
		glass:  glass,
		scoreA: opts.ScoreA,
		scoreB: opts.ScoreB,
		finish: finish,
		seed:   opts.Seed,
	}

	if preset == "mini" {
		cfg.outerLen = 0.72
		cfg.outerWid = 0.42
		cfg.wallThick = 0.024
		cfg.endThick = 0.055
		cfg.innerLen = cfg.outerLen - 2*cfg.endThick
		cfg.innerWid = cfg.outerWid - 2*cfg.wallThick
		cfg.cabBotY = 0.012
		cfg.pitchY = 0.068
		cfg.rodY = 0.118
		cfg.totalH = 0.165
		cfg.goalW = 0.135
		cfg.goalH = 0.055
		cfg.goalDepth = 0.042
		cfg.rodRadius = 0.0055
		cfg.figHeight = 0.068
		cfg.ballRadius = 0.014
		cfg.hasLegs = false
	} else {
		cfg.outerLen = 1.42
		cfg.outerWid = 0.76
		cfg.wallThick = 0.040
		cfg.endThick = 0.110
		cfg.innerLen = cfg.outerLen - 2*cfg.endThick
		cfg.innerWid = cfg.outerWid - 2*cfg.wallThick
		cfg.cabBotY = 0.56
		cfg.pitchY = 0.72
		cfg.rodY = 0.805
		cfg.totalH = 0.88
		cfg.goalW = 0.205
		cfg.goalH = 0.082
		cfg.goalDepth = 0.085
		cfg.rodRadius = 0.008
		cfg.figHeight = 0.112
		cfg.ballRadius = 0.018
		cfg.hasLegs = true
		if preset == "outdoor" {
			cfg.wallThick = 0.048
			cfg.innerWid = cfg.outerWid - 2*cfg.wallThick
		}
	}

	return cfg, nil
}

type mfsbPalette struct {
	cabinetHex   string
	cabinetRough float32
	cabinetMetal float32
	pitchHex     string
	pitchRough   float32
	linesHex     string
	chromeHex    string
	rubberHex    string
	teamAHex     string
	teamBHex     string
	ballHex      string
	goalHex      string
	goalRough    float32
	goalMetal    float32
	glassHex     string
}

func mfsbResolvePalette(cfg mfsbConfig) mfsbPalette {
	pal := mfsbPalette{
		pitchHex:   "#1d6b38",
		pitchRough: 0.56,
		linesHex:   "#f2f4ef",
		chromeHex:  "#d8dee4",
		rubberHex:  "#1a1c1f",
		teamAHex:   "#c82626",
		teamBHex:   "#1f56b8",
		ballHex:    "#f5f4ee",
		goalHex:    "#aeb6bf",
		goalRough:  0.30,
		goalMetal:  0.84,
		glassHex:   "#c6e2ea",
	}

	switch cfg.finish {
	case "wood":
		if cfg.preset == "retro" {
			pal.cabinetHex = "#8c542b"
			pal.cabinetRough = 0.44
			pal.cabinetMetal = 0.02
		} else {
			pal.cabinetHex = "#6c4224"
			pal.cabinetRough = 0.40
			pal.cabinetMetal = 0.02
		}
	case "black":
		pal.cabinetHex = "#202328"
		pal.cabinetRough = 0.36
		pal.cabinetMetal = 0.08
	case "chrome":
		if cfg.preset == "outdoor" {
			pal.cabinetHex = "#8d969e"
			pal.cabinetRough = 0.46
			pal.cabinetMetal = 0.68
		} else {
			pal.cabinetHex = "#bfc7cf"
			pal.cabinetRough = 0.26
			pal.cabinetMetal = 0.84
		}
	case "arcade":
		pal.cabinetHex = "#214585"
		pal.cabinetRough = 0.34
		pal.cabinetMetal = 0.06
	}

	switch cfg.preset {
	case "modern":
		pal.pitchHex = "#1f5a3e"
		pal.teamAHex = "#e2a81e"
		pal.teamBHex = "#23272e"
	case "outdoor":
		pal.pitchHex = "#296944"
		pal.pitchRough = 0.68
		pal.teamAHex = "#dfa41d"
		pal.teamBHex = "#24282e"
		pal.goalHex = "#8b9298"
		pal.goalRough = 0.48
		pal.goalMetal = 0.72
	case "retro":
		pal.pitchHex = "#23733c"
		pal.teamAHex = "#d23028"
		pal.teamBHex = "#2659a8"
	}

	return pal
}

type mfsbBuilder struct {
	cabinet *mfsbSubmesh
	pitch   *mfsbSubmesh
	lines   *mfsbSubmesh
	chrome  *mfsbSubmesh
	rubber  *mfsbSubmesh
	teamA   *mfsbSubmesh
	teamB   *mfsbSubmesh
	ball    *mfsbSubmesh
	goal    *mfsbSubmesh
	glass   *mfsbSubmesh
}

type mfsbRodSpec struct {
	teamA   bool
	players int
}

func mfsbRodLayout(rodCount int) []mfsbRodSpec {
	switch rodCount {
	case 4:
		return []mfsbRodSpec{
			{teamA: true, players: 3},
			{teamA: false, players: 3},
			{teamA: true, players: 3},
			{teamA: false, players: 3},
		}
	case 6:
		return []mfsbRodSpec{
			{teamA: true, players: 1},
			{teamA: true, players: 2},
			{teamA: false, players: 3},
			{teamA: true, players: 3},
			{teamA: false, players: 2},
			{teamA: false, players: 1},
		}
	default: // 8 rods (regulation 22 players)
		return []mfsbRodSpec{
			{teamA: true, players: 1},
			{teamA: true, players: 2},
			{teamA: false, players: 3},
			{teamA: true, players: 5},
			{teamA: false, players: 5},
			{teamA: true, players: 3},
			{teamA: false, players: 2},
			{teamA: false, players: 1},
		}
	}
}

func mfsbBuild(opts mfsbOptions) (*scenemodel.Built, mfsbReport, error) {
	cfg, err := mfsbNormalizeConfig(opts)
	if err != nil {
		return nil, mfsbReport{}, err
	}

	b := &mfsbBuilder{
		cabinet: &mfsbSubmesh{},
		pitch:   &mfsbSubmesh{},
		lines:   &mfsbSubmesh{},
		chrome:  &mfsbSubmesh{},
		rubber:  &mfsbSubmesh{},
		teamA:   &mfsbSubmesh{},
		teamB:   &mfsbSubmesh{},
		ball:    &mfsbSubmesh{},
		goal:    &mfsbSubmesh{},
		glass:   &mfsbSubmesh{},
	}
	rng := mfsbNewRNG(cfg.seed)

	mfsbBuildCabinet(cfg, b)
	mfsbBuildPitchAndMarkings(cfg, b)
	mfsbBuildGoalsAndReturns(cfg, b)
	playerCount := mfsbBuildRodsAndPlayers(cfg, rng, b)
	mfsbBuildScorebars(cfg, b)
	mfsbBuildBall(cfg, rng, b)
	mfsbBuildLegs(cfg, b)
	mfsbBuildPresetExtras(cfg, b)

	// Scale uniformly and ground cleanly on Y = 0.
	allMeshes := []*mfsbSubmesh{
		b.cabinet, b.pitch, b.lines, b.chrome, b.rubber,
		b.teamA, b.teamB, b.ball, b.goal, b.glass,
	}
	if cfg.scale != 1.0 {
		s := float32(cfg.scale)
		for _, m := range allMeshes {
			for i := range m.positions {
				m.positions[i].X *= s
				m.positions[i].Y *= s
				m.positions[i].Z *= s
			}
		}
	}
	minY := math.Inf(1)
	for _, m := range allMeshes {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, m := range allMeshes {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	pal := mfsbResolvePalette(cfg)
	mkColor := func(hex string, alpha float32) math3d.Vec4 {
		c := mfsbMustHexLinear(hex)
		return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: alpha}
	}

	type mfsbSlot struct {
		mesh *mfsbSubmesh
		mat  scenemodel.Material
	}
	slots := []mfsbSlot{
		{
			mesh: b.cabinet,
			mat: scenemodel.Material{
				Name:      "foosball_cabinet",
				BaseColor: mkColor(pal.cabinetHex, 1),
				Roughness: pal.cabinetRough,
				Metallic:  pal.cabinetMetal,
			},
		},
		{
			mesh: b.pitch,
			mat: scenemodel.Material{
				Name:      "foosball_pitch",
				BaseColor: mkColor(pal.pitchHex, 1),
				Roughness: pal.pitchRough,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.lines,
			mat: scenemodel.Material{
				Name:      "foosball_lines",
				BaseColor: mkColor(pal.linesHex, 1),
				Roughness: 0.48,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.chrome,
			mat: scenemodel.Material{
				Name:      "foosball_chrome",
				BaseColor: mkColor(pal.chromeHex, 1),
				Roughness: 0.16,
				Metallic:  0.94,
			},
		},
		{
			mesh: b.rubber,
			mat: scenemodel.Material{
				Name:      "foosball_rubber",
				BaseColor: mkColor(pal.rubberHex, 1),
				Roughness: 0.84,
				Metallic:  0.02,
			},
		},
		{
			mesh: b.teamA,
			mat: scenemodel.Material{
				Name:      "foosball_team_a",
				BaseColor: mkColor(pal.teamAHex, 1),
				Roughness: 0.32,
				Metallic:  0.04,
			},
		},
		{
			mesh: b.teamB,
			mat: scenemodel.Material{
				Name:      "foosball_team_b",
				BaseColor: mkColor(pal.teamBHex, 1),
				Roughness: 0.32,
				Metallic:  0.04,
			},
		},
		{
			mesh: b.ball,
			mat: scenemodel.Material{
				Name:      "foosball_ball",
				BaseColor: mkColor(pal.ballHex, 1),
				Roughness: 0.28,
				Metallic:  0.0,
			},
		},
		{
			mesh: b.goal,
			mat: scenemodel.Material{
				Name:      "foosball_goal_metal",
				BaseColor: mkColor(pal.goalHex, 1),
				Roughness: pal.goalRough,
				Metallic:  pal.goalMetal,
			},
		},
		{
			mesh: b.glass,
			mat: scenemodel.Material{
				Name:        "foosball_glass",
				BaseColor:   mkColor(pal.glassHex, 0.28),
				Roughness:   0.06,
				Metallic:    0.05,
				IOR:         1.52,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, s := range slots {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("foosball_table")
	if err := root.AddChild(node); err != nil {
		return nil, mfsbReport{}, fmt.Errorf("gen mesh foosball: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"foosball_table": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "foosball_table",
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

	rep := mfsbReport{
		Preset:    cfg.preset,
		Scale:     cfg.scale,
		Rods:      cfg.rods,
		Players:   playerCount,
		Glass:     cfg.glass,
		ScoreA:    cfg.scoreA,
		ScoreB:    cfg.scoreB,
		Finish:    cfg.finish,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mfsbCleanVec3(bMin),
		BoundsMax: mfsbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mfsbWriteGLB(outPath string, opts mfsbOptions) (mfsbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mfsbReport{}, errors.New("gen mesh foosball: output path is required")
	}

	built, rep, err := mfsbBuild(opts)
	if err != nil {
		return mfsbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mfsbReport{}, fmt.Errorf("gen mesh foosball: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mfsbReport{}, fmt.Errorf("gen mesh foosball: mkdir: %w", err)
	}
	if err := mfsbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mfsbReport{}, fmt.Errorf("gen mesh foosball: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Structural builders ---

func mfsbBuildCabinet(cfg mfsbConfig, b *mfsbBuilder) {
	hx := cfg.outerLen * 0.5
	hz := cfg.outerWid * 0.5
	ihx := cfg.innerLen * 0.5
	ihz := cfg.innerWid * 0.5
	goalHalf := cfg.goalW * 0.5

	// Under-cabinet base box beneath the pitch.
	mfsbAddBox(b.cabinet, -hx, cfg.cabBotY, -hz, hx, cfg.pitchY-0.012, hz)

	// Side walls (-Z and +Z).
	mfsbAddBox(b.cabinet, -hx, cfg.pitchY-0.012, -hz, hx, cfg.totalH, -ihz)
	mfsbAddBox(b.cabinet, -hx, cfg.pitchY-0.012, ihz, hx, cfg.totalH, hz)

	// Top rail edge trim along side walls.
	trimH := 0.010
	if cfg.preset == "mini" {
		trimH = 0.005
	}
	trimOver := 0.003
	trimTarget := b.goal
	if cfg.preset == "retro" || cfg.preset == "modern" {
		trimTarget = b.chrome
	}
	mfsbAddBox(trimTarget, -hx-trimOver, cfg.totalH, -hz-trimOver, hx+trimOver, cfg.totalH+trimH, -ihz+0.002)
	mfsbAddBox(trimTarget, -hx-trimOver, cfg.totalH, ihz-0.002, hx+trimOver, cfg.totalH+trimH, hz+trimOver)

	// End aprons (-X and +X) built around the recessed goal mouth openings.
	for _, sign := range []float64{-1, 1} {
		var x0, x1 float64
		if sign < 0 {
			x0, x1 = -hx, -ihx
		} else {
			x0, x1 = ihx, hx
		}
		// Left & right cheek blocks flanking the goal opening.
		mfsbAddBox(b.cabinet, x0, cfg.pitchY-0.012, -ihz, x1, cfg.totalH, -goalHalf)
		mfsbAddBox(b.cabinet, x0, cfg.pitchY-0.012, goalHalf, x1, cfg.totalH, ihz)
		// Top lintel above the goal mouth.
		lintelY := cfg.pitchY + cfg.goalH
		if lintelY < cfg.totalH {
			mfsbAddBox(b.cabinet, x0, lintelY, -goalHalf, x1, cfg.totalH, goalHalf)
		}
		// Outer backing panel behind the recessed goal chamber.
		backThick := math.Max(cfg.endThick-cfg.goalDepth, 0.014)
		if sign < 0 {
			mfsbAddBox(b.cabinet, -hx, cfg.pitchY-0.012, -goalHalf, -hx+backThick, lintelY, goalHalf)
		} else {
			mfsbAddBox(b.cabinet, hx-backThick, cfg.pitchY-0.012, -goalHalf, hx, lintelY, goalHalf)
		}
		// End top rail trim.
		mfsbAddBox(trimTarget, x0-trimOver*math.Max(-sign, 0), cfg.totalH, -hz-trimOver, x1+trimOver*math.Max(sign, 0), cfg.totalH+trimH, hz+trimOver)
	}

	// Protective metal corner caps.
	capW := 0.045
	if cfg.preset == "mini" {
		capW = 0.022
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx0 := sx*hx - capW*0.5
			cz0 := sz*hz - capW*0.5
			mfsbAddBox(b.goal, cx0-0.004, cfg.cabBotY-0.002, cz0-0.004, cx0+capW+0.004, cfg.totalH+trimH+0.002, cz0+capW+0.004)
		}
	}
}

func mfsbBuildPitchAndMarkings(cfg mfsbConfig, b *mfsbBuilder) {
	ihx := cfg.innerLen * 0.5
	ihz := cfg.innerWid * 0.5

	// Green playfield slab.
	mfsbAddBox(b.pitch, -ihx, cfg.pitchY-0.012, -ihz, ihx, cfg.pitchY, ihz)

	// Angled corner banks (4 wedges that prevent dead balls in corners).
	bankL := cfg.innerLen * 0.09
	bankW := cfg.innerWid * 0.14
	bankH := 0.014
	if cfg.preset == "mini" {
		bankH = 0.008
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cX, cZ := sx*ihx, sz*ihz
			pA := mfsbVec3{cX, cfg.pitchY + bankH, cZ}
			pB := mfsbVec3{cX - sx*bankL, cfg.pitchY, cZ}
			pC := mfsbVec3{cX, cfg.pitchY, cZ - sz*bankW}
			if sx*sz > 0 {
				mfsbAddFlatTri(b.pitch, pA, pC, pB)
			} else {
				mfsbAddFlatTri(b.pitch, pA, pB, pC)
			}
		}
	}

	// White field markings raised cleanly above pitchY to prevent z-fighting.
	lineY := cfg.pitchY + 0.0012
	lw := 0.008
	if cfg.preset == "mini" {
		lw = 0.005
	}
	padX := ihx - 0.025
	padZ := ihz - 0.025
	if cfg.preset == "mini" {
		padX = ihx - 0.014
		padZ = ihz - 0.014
	}

	// Perimeter touchlines & goal lines.
	mfsbAddLineStripXZ(b.lines, -padX, -padZ, padX, -padZ, lineY, lw)
	mfsbAddLineStripXZ(b.lines, -padX, padZ, padX, padZ, lineY, lw)
	mfsbAddLineStripXZ(b.lines, -padX, -padZ, -padX, padZ, lineY, lw)
	mfsbAddLineStripXZ(b.lines, padX, -padZ, padX, padZ, lineY, lw)

	// Halfway line.
	mfsbAddLineStripXZ(b.lines, 0, -padZ, 0, padZ, lineY, lw)

	// Center circle & center spot.
	circleR := cfg.innerWid * 0.15
	mfsbAddFlatRingXZ(b.lines, 0, 0, lineY, circleR-lw*0.5, circleR+lw*0.5, 28)
	mfsbAddFlatRingXZ(b.lines, 0, 0, lineY, 0, lw*1.1, 14)

	// Penalty boxes & goal areas on both ends.
	penLen := cfg.innerLen * 0.16
	penHalfW := cfg.innerWid * 0.30
	goalBoxLen := cfg.innerLen * 0.065
	goalBoxHalfW := cfg.goalW * 0.62
	for _, sx := range []float64{-1, 1} {
		gx := sx * padX
		px := gx - sx*penLen
		mfsbAddLineStripXZ(b.lines, gx, -penHalfW, px, -penHalfW, lineY, lw)
		mfsbAddLineStripXZ(b.lines, gx, penHalfW, px, penHalfW, lineY, lw)
		mfsbAddLineStripXZ(b.lines, px, -penHalfW, px, penHalfW, lineY, lw)

		bx := gx - sx*goalBoxLen
		mfsbAddLineStripXZ(b.lines, gx, -goalBoxHalfW, bx, -goalBoxHalfW, lineY, lw)
		mfsbAddLineStripXZ(b.lines, gx, goalBoxHalfW, bx, goalBoxHalfW, lineY, lw)
		mfsbAddLineStripXZ(b.lines, bx, -goalBoxHalfW, bx, goalBoxHalfW, lineY, lw)
	}
}

func mfsbBuildGoalsAndReturns(cfg mfsbConfig, b *mfsbBuilder) {
	ihx := cfg.innerLen * 0.5
	hz := cfg.outerWid * 0.5
	goalHalf := cfg.goalW * 0.5
	frameT := 0.008
	if cfg.preset == "mini" {
		frameT = 0.004
	}

	for _, sign := range []float64{-1, 1} {
		mouthX := sign * ihx
		backX := sign * (ihx + cfg.goalDepth)
		xMin, xMax := math.Min(mouthX, backX), math.Max(mouthX, backX)

		// Recessed brushed-aluminum goal box liner (floor, side walls, backplate, roof).
		mfsbAddBox(b.goal, xMin, cfg.pitchY-0.010, -goalHalf, xMax, cfg.pitchY-0.001, goalHalf)
		mfsbAddBox(b.goal, xMin, cfg.pitchY, -goalHalf, xMax, cfg.pitchY+cfg.goalH, -goalHalf+frameT)
		mfsbAddBox(b.goal, xMin, cfg.pitchY, goalHalf-frameT, xMax, cfg.pitchY+cfg.goalH, goalHalf)
		mfsbAddBox(b.goal, xMin, cfg.pitchY+cfg.goalH-frameT, -goalHalf, xMax, cfg.pitchY+cfg.goalH, goalHalf)
		if sign < 0 {
			mfsbAddBox(b.goal, xMin, cfg.pitchY, -goalHalf, xMin+frameT, cfg.pitchY+cfg.goalH, goalHalf)
		} else {
			mfsbAddBox(b.goal, xMax-frameT, cfg.pitchY, -goalHalf, xMax, cfg.pitchY+cfg.goalH, goalHalf)
		}

		// Chrome goal mouth lip bezel.
		mfsbAddBox(b.chrome, mouthX-frameT*0.5, cfg.pitchY+cfg.goalH-frameT, -goalHalf-frameT, mouthX+frameT*0.5, cfg.pitchY+cfg.goalH+frameT*0.5, goalHalf+frameT)
		mfsbAddBox(b.chrome, mouthX-frameT*0.5, cfg.pitchY, -goalHalf-frameT, mouthX+frameT*0.5, cfg.pitchY+cfg.goalH, -goalHalf)
		mfsbAddBox(b.chrome, mouthX-frameT*0.5, cfg.pitchY, goalHalf, mouthX+frameT*0.5, cfg.pitchY+cfg.goalH, goalHalf+frameT)
	}

	// Ball return chutes & catch pockets on full-size tables.
	if cfg.hasLegs {
		pocketW := 0.14
		pocketH := 0.08
		pocketD := 0.045
		pocketY0 := cfg.cabBotY + 0.025
		for _, sz := range []float64{-1, 1} {
			// Ball return pocket mounted on side apron near each team's midfield-left.
			px := -sz * 0.24
			var z0, z1 float64
			if sz > 0 {
				z0, z1 = hz, hz+pocketD
			} else {
				z0, z1 = -hz-pocketD, -hz
			}
			// Bottom & side walls of catch tray.
			mfsbAddBox(b.goal, px-pocketW*0.5, pocketY0, z0, px+pocketW*0.5, pocketY0+0.012, z1)
			mfsbAddBox(b.goal, px-pocketW*0.5, pocketY0, z0, px-pocketW*0.5+0.010, pocketY0+pocketH, z1)
			mfsbAddBox(b.goal, px+pocketW*0.5-0.010, pocketY0, z0, px+pocketW*0.5, pocketY0+pocketH, z1)
			// Front lip & dark rubber interior backing.
			if sz > 0 {
				mfsbAddBox(b.goal, px-pocketW*0.5, pocketY0, z1-0.008, px+pocketW*0.5, pocketY0+pocketH*0.55, z1)
				mfsbAddBox(b.rubber, px-pocketW*0.44, pocketY0+0.012, z0-0.002, px+pocketW*0.44, pocketY0+pocketH*0.85, z0+0.008)
			} else {
				mfsbAddBox(b.goal, px-pocketW*0.5, pocketY0, z0, px+pocketW*0.5, pocketY0+pocketH*0.55, z0+0.008)
				mfsbAddBox(b.rubber, px-pocketW*0.44, pocketY0+0.012, z1-0.008, px+pocketW*0.44, pocketY0+pocketH*0.85, z1+0.002)
			}

			// Angled internal-to-external chute rail under cabinet.
			mfsbAddBox(b.goal, -ihx*0.85, cfg.cabBotY-0.022, sz*(hz-0.11)-0.022, ihx*0.85, cfg.cabBotY, sz*(hz-0.11)+0.022)

			// Midfield ball serve cup on outer side wall.
			serveZ := sz * (hz + 0.018)
			mfsbAddCylinderY(b.chrome, 0, cfg.rodY-0.04, serveZ, 0.024, 0.032, 0.024, 14)
			mfsbAddCylinderY(b.rubber, 0, cfg.rodY-0.02, serveZ, 0.016, 0.016, 0.016, 12)
		}
	}
}

func mfsbBuildRodsAndPlayers(cfg mfsbConfig, rng *mfsbRNG, b *mfsbBuilder) int {
	layout := mfsbRodLayout(cfg.rods)
	ihx := cfg.innerLen * 0.5
	ihz := cfg.innerWid * 0.5
	hz := cfg.outerWid * 0.5

	// Distribute rods evenly along the inner playfield X axis.
	marginX := cfg.innerLen * 0.08
	spanX := cfg.innerLen - 2*marginX
	handleLen := 0.125
	handleExt := 0.24
	stubExt := 0.11
	if cfg.preset == "mini" {
		handleLen = 0.068
		handleExt = 0.125
		stubExt = 0.055
	}

	totalPlayers := 0
	for i, spec := range layout {
		t := 0.5
		if len(layout) > 1 {
			t = float64(i) / float64(len(layout)-1)
		}
		rx := -ihx + marginX + t*spanX

		// Team A handle on +Z side, Team B handle on -Z side.
		handleSide := 1.0
		if !spec.teamA {
			handleSide = -1.0
		}

		// Subtle deterministic lateral shift and kick angle from seed.
		lateralShift := (rng.float64() - 0.5) * cfg.innerWid * 0.05
		kickAngle := (rng.float64() - 0.5) * 0.55 // radians around Z axis

		var zNeg, zPos float64
		if handleSide > 0 {
			zNeg = -hz - stubExt + lateralShift
			zPos = hz + handleExt + lateralShift
		} else {
			zNeg = -hz - handleExt + lateralShift
			zPos = hz + stubExt + lateralShift
		}

		// Chrome steel rod spanning from zNeg to zPos.
		mfsbAddCylinderZ(b.chrome, rx, cfg.rodY, zNeg, zPos, cfg.rodRadius, 12)

		// Chrome bearing bushings on both outer side walls.
		bushingR := cfg.rodRadius * 2.3
		bushingT := 0.012
		if cfg.preset == "mini" {
			bushingT = 0.006
		}
		mfsbAddCylinderZ(b.chrome, rx, cfg.rodY, -hz-bushingT, -hz+0.002, bushingR, 14)
		mfsbAddCylinderZ(b.chrome, rx, cfg.rodY, hz-0.002, hz+bushingT, bushingR, 14)

		// Rubber wall-stop bumpers inside the cabinet walls.
		bumperLen := 0.024
		bumperR := cfg.rodRadius * 2.0
		if cfg.preset == "mini" {
			bumperLen = 0.012
		}
		mfsbAddCylinderZ(b.rubber, rx, cfg.rodY, -ihz+0.002, -ihz+0.002+bumperLen, bumperR, 12)
		mfsbAddCylinderZ(b.rubber, rx, cfg.rodY, ihz-0.002-bumperLen, ihz-0.002, bumperR, 12)

		// Ergonomic ribbed black rubber handle grip on operator side.
		gripR := cfg.rodRadius * 2.15
		if handleSide > 0 {
			g0 := zPos - handleLen
			g1 := zPos
			mfsbAddGripZ(b.rubber, rx, cfg.rodY, g0, g1, gripR)
			// Safety end cap on opposite stub end.
			mfsbAddCylinderZ(b.rubber, rx, cfg.rodY, zNeg-0.008, zNeg+0.012, cfg.rodRadius*1.45, 10)
		} else {
			g0 := zNeg
			g1 := zNeg + handleLen
			mfsbAddGripZ(b.rubber, rx, cfg.rodY, g0, g1, gripR)
			// Safety end cap on opposite stub end.
			mfsbAddCylinderZ(b.rubber, rx, cfg.rodY, zPos-0.012, zPos+0.008, cfg.rodRadius*1.45, 10)
		}

		// Sculpted counterbalanced player figurines along the rod.
		teamMesh := b.teamA
		if !spec.teamA {
			teamMesh = b.teamB
		}
		usableZ := cfg.innerWid - 2*(bumperLen+0.035)
		if cfg.preset == "mini" {
			usableZ = cfg.innerWid - 2*(bumperLen+0.018)
		}
		for p := 0; p < spec.players; p++ {
			var pz float64
			if spec.players == 1 {
				pz = lateralShift
			} else {
				u := float64(p) / float64(spec.players-1)
				pz = (-0.5+u)*usableZ + lateralShift*0.4
			}
			// Clamp safely inside bumpers.
			maxZ := ihz - bumperLen - 0.02
			if pz < -maxZ {
				pz = -maxZ
			}
			if pz > maxZ {
				pz = maxZ
			}
			mfsbAddPlayerFigure(teamMesh, b.chrome, rx, cfg.rodY, pz, cfg.figHeight, cfg.rodRadius, kickAngle)
			totalPlayers++
		}
	}

	return totalPlayers
}

func mfsbAddGripZ(m *mfsbSubmesh, x, y, z0, z1, radius float64) {
	// Flared inner collar + 4 ergonomic ribbed segments + outer cap.
	length := z1 - z0
	segs := 5
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		sz0 := z0 + t0*length
		sz1 := z0 + t1*length
		r := radius
		if i == 0 || i == segs-1 {
			r = radius * 1.12
		} else if i%2 == 1 {
			r = radius * 0.94
		}
		mfsbAddCylinderZ(m, x, y, sz0, sz1, r, 12)
	}
}

func mfsbAddPlayerFigure(body *mfsbSubmesh, pin *mfsbSubmesh, rx, ry, pz, figH, rodR, kickAngle float64) {
	// Player figurine centered on the rod at (rx, ry, pz), rotated by kickAngle in the XY plane.
	ca, sa := math.Cos(kickAngle), math.Sin(kickAngle)
	addLocalBox := func(target *mfsbSubmesh, x0, y0, z0, x1, y1, z1 float64) {
		corners := [8]mfsbVec3{
			{x0, y0, z0}, {x1, y0, z0}, {x1, y1, z0}, {x0, y1, z0},
			{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1},
		}
		for i, c := range corners {
			wx := rx + c.x*ca - c.y*sa
			wy := ry + c.x*sa + c.y*ca
			wz := pz + c.z
			corners[i] = mfsbVec3{wx, wy, wz}
		}
		mfsbAddHexahedron(target, corners)
	}

	s := figH / 0.112
	// Rod-clamp torso hub.
	addLocalBox(body, -0.013*s, -0.015*s, -0.013*s, 0.013*s, 0.015*s, 0.013*s)
	// Broad athletic shoulders & upper chest.
	addLocalBox(body, -0.011*s, 0.010*s, -0.018*s, 0.011*s, 0.028*s, 0.018*s)
	// Neck & sculpted head (counterbalanced top).
	addLocalBox(body, -0.007*s, 0.028*s, -0.007*s, 0.007*s, 0.033*s, 0.007*s)
	addLocalBox(body, -0.010*s, 0.033*s, -0.010*s, 0.010*s, 0.049*s, 0.010*s)
	// Tapered lower leg shaft.
	addLocalBox(body, -0.010*s, -0.044*s, -0.010*s, 0.010*s, -0.015*s, 0.010*s)
	// Chiseled striker boot / toe wedge just clear of the pitch.
	addLocalBox(body, -0.012*s, -0.068*s, -0.011*s, 0.012*s, -0.044*s, 0.011*s)
	// Chrome mounting roll-pin through chest.
	addLocalBox(pin, -0.014*s, -rodR*0.35, -rodR*0.35, 0.014*s, rodR*0.35, rodR*0.35)
}

func mfsbBuildScorebars(cfg mfsbConfig, b *mfsbBuilder) {
	hx := cfg.outerLen * 0.5
	ihx := cfg.innerLen * 0.5
	barXOff := (hx + ihx) * 0.5
	barLen := cfg.goalW * 1.15
	postH := 0.036
	barR := 0.0045
	beadW := barLen / 16.0
	beadR := 0.012
	if cfg.preset == "mini" {
		postH = 0.022
		barR = 0.003
		beadR = 0.0075
	}
	baseY := cfg.totalH + 0.008
	if cfg.preset == "mini" {
		baseY = cfg.totalH + 0.004
	}
	barY := baseY + postH*0.65

	sides := []struct {
		sign  float64
		score int
		mesh  *mfsbSubmesh
	}{
		{sign: -1, score: cfg.scoreA, mesh: b.teamA},
		{sign: 1, score: cfg.scoreB, mesh: b.teamB},
	}

	for _, s := range sides {
		x := s.sign * barXOff
		z0 := -barLen * 0.5
		z1 := barLen * 0.5
		// End mounting posts & horizontal chrome bar.
		mfsbAddBox(b.chrome, x-0.007, baseY, z0-0.010, x+0.007, baseY+postH, z0)
		mfsbAddBox(b.chrome, x-0.007, baseY, z1, x+0.007, baseY+postH, z1+0.010)
		mfsbAddCylinderZ(b.chrome, x, barY, z0, z1, barR, 10)

		// 10 abacus score beads: scored beads grouped on +Z end, remaining on -Z end.
		step := beadW * 1.05
		for k := 0; k < mfsbMaxScore; k++ {
			var bz float64
			if k < s.score {
				// Scored side (+Z).
				bz = z1 - beadW*0.8 - float64(k)*step
			} else {
				// Unscored side (-Z).
				idx := k - s.score
				bz = z0 + beadW*0.8 + float64(idx)*step
			}
			mfsbAddCylinderZ(s.mesh, x, barY, bz-beadW*0.42, bz+beadW*0.42, beadR, 8)
		}
	}
}

func mfsbBuildBall(cfg mfsbConfig, rng *mfsbRNG, b *mfsbBuilder) {
	// Place ball near center circle with slight deterministic offset.
	bx := (rng.float64() - 0.5) * cfg.innerLen * 0.14
	bz := (rng.float64() - 0.5) * cfg.innerWid * 0.18
	by := cfg.pitchY + cfg.ballRadius
	mfsbAddSphere(b.ball, bx, by, bz, cfg.ballRadius, 12, 8)
}

func mfsbBuildLegs(cfg mfsbConfig, b *mfsbBuilder) {
	hx := cfg.outerLen * 0.5
	hz := cfg.outerWid * 0.5

	if !cfg.hasLegs {
		// Mini tabletop: 4 low-profile rubber feet resting on Y=0.
		footR := 0.022
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fx := sx * (hx - 0.055)
				fz := sz * (hz - 0.045)
				mfsbAddCylinderY(b.rubber, fx, 0, fz, footR, footR*0.9, cfg.cabBotY+0.002, 12)
			}
		}
		return
	}

	topY := cfg.cabBotY + 0.015
	footH := 0.022

	switch cfg.preset {
	case "modern":
		// Sleek cantilevered A-frame brushed-aluminum legs at each end + low chrome tension bar.
		for _, sx := range []float64{-1, 1} {
			topX := sx * (hx - 0.18)
			botX := sx * (hx - 0.06)
			for _, sz := range []float64{-1, 1} {
				topZ := sz * (hz - 0.07)
				botZ := sz * (hz - 0.03)
				mfsbAddStrut(b.goal, mfsbVec3{topX, topY, topZ}, mfsbVec3{botX, footH, botZ}, 0.042)
				mfsbAddCylinderY(b.rubber, botX, 0, botZ, 0.032, 0.032, footH, 12)
			}
			// End A-frame crossbeam.
			mfsbAddStrut(b.chrome, mfsbVec3{botX*0.88 + topX*0.12, footH + 0.12, -(hz - 0.04)}, mfsbVec3{botX*0.88 + topX*0.12, footH + 0.12, hz - 0.04}, 0.024)
		}
		// Longitudinal tension tie-rod.
		mfsbAddCylinderX(b.chrome, -(hx - 0.10), hx-0.10, footH+0.12, 0, 0.014, 12)

	case "retro":
		// Tapered mid-century splayed wooden legs with chrome ferrule tips.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				topP := mfsbVec3{sx * (hx - 0.14), topY, sz * (hz - 0.09)}
				ferruleP := mfsbVec3{sx * (hx - 0.04), footH + 0.06, sz * (hz - 0.02)}
				botP := mfsbVec3{sx * (hx - 0.03), footH, sz * (hz - 0.015)}
				mfsbAddTaperedStrut(b.cabinet, topP, ferruleP, 0.042, 0.024, 10)
				mfsbAddTaperedStrut(b.chrome, ferruleP, botP, 0.024, 0.020, 10)
				mfsbAddCylinderY(b.rubber, botP.x, 0, botP.z, 0.022, 0.022, footH, 10)
			}
		}

	case "outdoor":
		// Monolithic weatherproof steel/concrete trapezoid pedestal legs bolted to ground anchor plates.
		for _, sx := range []float64{-1, 1} {
			cx := sx * (hx - 0.22)
			// Base anchor plate resting on Y=0.
			mfsbAddBox(b.goal, cx-0.12, 0, -(hz - 0.02), cx+0.12, 0.020, hz-0.02)
			// Heavy tapered pedestal wall.
			mfsbAddBox(b.cabinet, cx-0.075, 0.020, -(hz - 0.06), cx+0.075, topY, hz-0.06)
			// Anchor bolts.
			for _, bx := range []float64{-0.09, 0.09} {
				for _, bz := range []float64{-(hz - 0.05), hz - 0.05} {
					mfsbAddCylinderY(b.chrome, cx+bx, 0.020, bz, 0.012, 0.012, 0.016, 8)
				}
			}
		}
		// Central heavy-gauge cross beam.
		mfsbAddBox(b.goal, -(hx - 0.22), 0.18, -0.045, hx-0.22, 0.26, 0.045)

	case "pub":
		// Heavy bar-grade boxed legs with horizontal steel stretchers & oversized chrome levelers.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				topP := mfsbVec3{sx * (hx - 0.12), topY, sz * (hz - 0.08)}
				botP := mfsbVec3{sx * (hx - 0.06), footH + 0.02, sz * (hz - 0.04)}
				mfsbAddStrut(b.cabinet, topP, botP, 0.082)
				mfsbAddCylinderY(b.chrome, botP.x, footH, botP.z, 0.042, 0.036, 0.025, 14)
				mfsbAddCylinderY(b.rubber, botP.x, 0, botP.z, 0.044, 0.044, footH, 14)
			}
			// End stretcher bar.
			bx := sx * (hx - 0.08)
			mfsbAddBox(b.goal, bx-0.022, 0.16, -(hz - 0.06), bx+0.022, 0.21, hz-0.06)
		}

	default: // tournament
		// Heavy-duty splayed square-tube legs with chrome cross-stretchers & wide leveling feet.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				topP := mfsbVec3{sx * (hx - 0.13), topY, sz * (hz - 0.08)}
				botP := mfsbVec3{sx * (hx - 0.05), footH + 0.02, sz * (hz - 0.02)}
				mfsbAddStrut(b.goal, topP, botP, 0.068)
				mfsbAddCylinderY(b.chrome, botP.x, footH, botP.z, 0.042, 0.034, 0.024, 14)
				mfsbAddCylinderY(b.rubber, botP.x, 0, botP.z, 0.045, 0.045, footH, 14)
			}
			// End steel stretcher bar.
			bx := sx * (hx - 0.085)
			mfsbAddCylinderZ(b.chrome, bx, 0.18, -(hz - 0.045), hz-0.045, 0.018, 12)
		}
		// Longitudinal stretcher bar connecting left and right leg pairs.
		mfsbAddCylinderX(b.chrome, -(hx - 0.085), hx-0.085, 0.18, 0, 0.016, 12)
	}
}

func mfsbBuildPresetExtras(cfg mfsbConfig, b *mfsbBuilder) {
	hx := cfg.outerLen * 0.5
	hz := cfg.outerWid * 0.5

	// Pub coin mechanism & 4 corner cup holders.
	if cfg.preset == "pub" {
		// Coin-op push chute & bezel on +Z side apron.
		cx := 0.22
		cy := cfg.cabBotY + 0.12
		mfsbAddBox(b.goal, cx-0.075, cy-0.06, hz, cx+0.075, cy+0.06, hz+0.022)
		mfsbAddBox(b.chrome, cx-0.055, cy-0.018, hz+0.022, cx+0.055, cy+0.018, hz+0.052)
		mfsbAddBox(b.rubber, cx-0.022, cy-0.05, hz+0.022, cx+0.022, cy-0.024, hz+0.034)

		// 4 corner cup holders mounted outside the end aprons.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cupX := sx * (hx + 0.048)
				cupZ := sz * (hz - 0.085)
				cupY := cfg.totalH - 0.075
				// Mounting bracket.
				mfsbAddBox(b.goal, math.Min(sx*hx, cupX), cupY+0.045, cupZ-0.018, math.Max(sx*hx, cupX), cupY+0.060, cupZ+0.018)
				// Cup cylinder & dark interior.
				mfsbAddCylinderY(b.goal, cupX, cupY, cupZ, 0.038, 0.042, 0.068, 14)
				mfsbAddCylinderY(b.rubber, cupX, cupY+0.064, cupZ, 0.033, 0.033, 0.006, 14)
			}
		}
	}

	// Modern designer glass side inlay panels.
	if cfg.preset == "modern" {
		panelY0 := cfg.cabBotY + 0.035
		panelY1 := cfg.pitchY - 0.025
		for _, sz := range []float64{-1, 1} {
			z0 := sz * (hz + 0.002)
			z1 := sz * (hz + 0.008)
			mfsbAddBox(b.glass, -(hx - 0.14), panelY0, math.Min(z0, z1), hx-0.14, panelY1, math.Max(z0, z1))
		}
	}

	// Tempered glass top cover (pub default or explicit -glass).
	if cfg.glass {
		glassY := cfg.totalH + 0.016
		glassT := 0.008
		if cfg.preset == "mini" {
			glassY = cfg.totalH + 0.009
			glassT = 0.004
		}
		frameW := 0.016
		if cfg.preset == "mini" {
			frameW = 0.009
		}
		// Tempered glass sheet covering the playfield opening.
		mfsbAddBox(b.glass, -(hx - frameW), glassY, -(hz - frameW), hx-frameW, glassY+glassT, hz-frameW)
		// Brushed aluminum perimeter bezel frame around the glass cover.
		mfsbAddBox(b.goal, -hx, glassY-0.002, -hz, hx, glassY+glassT+0.002, -hz+frameW)
		mfsbAddBox(b.goal, -hx, glassY-0.002, hz-frameW, hx, glassY+glassT+0.002, hz)
		mfsbAddBox(b.goal, -hx, glassY-0.002, -hz+frameW, -hx+frameW, glassY+glassT+0.002, hz-frameW)
		mfsbAddBox(b.goal, hx-frameW, glassY-0.002, -hz+frameW, hx, glassY+glassT+0.002, hz-frameW)
	}
}

// --- Geometry primitives ---

type mfsbVec3 struct {
	x, y, z float64
}

type mfsbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfsbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mfsbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfsbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func mfsbAddFlatTri(m *mfsbSubmesh, a, b, c mfsbVec3) {
	nx, ny, nz := mfsbTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, 1, 0)
	ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, 0.5, 1)
	m.addTri(ia, ib, ic)
}

func mfsbAddFlatQuad(m *mfsbSubmesh, a, b, c, d mfsbVec3) {
	nx, ny, nz := mfsbTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.addVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	ib := m.addVertex(b.x, b.y, b.z, nx, ny, nz, 1, 0)
	ic := m.addVertex(c.x, c.y, c.z, nx, ny, nz, 1, 1)
	id := m.addVertex(d.x, d.y, d.z, nx, ny, nz, 0, 1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func mfsbAddBox(m *mfsbSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-7 || y1-y0 < 1e-7 || z1-z0 < 1e-7 {
		return
	}
	corners := [8]mfsbVec3{
		{x0, y0, z0}, {x1, y0, z0}, {x1, y1, z0}, {x0, y1, z0},
		{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1},
	}
	mfsbAddHexahedron(m, corners)
}

func mfsbAddHexahedron(m *mfsbSubmesh, c [8]mfsbVec3) {
	// c[0..3]: z0 face (bottom-left, bottom-right, top-right, top-left)
	// c[4..7]: z1 face (bottom-left, bottom-right, top-right, top-left)
	mfsbAddFlatQuad(m, c[4], c[5], c[6], c[7]) // +Z
	mfsbAddFlatQuad(m, c[1], c[0], c[3], c[2]) // -Z
	mfsbAddFlatQuad(m, c[5], c[1], c[2], c[6]) // +X
	mfsbAddFlatQuad(m, c[0], c[4], c[7], c[3]) // -X
	mfsbAddFlatQuad(m, c[7], c[6], c[2], c[3]) // +Y
	mfsbAddFlatQuad(m, c[0], c[1], c[5], c[4]) // -Y
}

func mfsbAddLineStripXZ(m *mfsbSubmesh, x0, z0, x1, z1, y, width float64) {
	dx, dz := x1-x0, z1-z0
	l := math.Hypot(dx, dz)
	if l < 1e-7 {
		return
	}
	px := -dz / l * (width * 0.5)
	pz := dx / l * (width * 0.5)
	a := mfsbVec3{x0 - px, y, z0 - pz}
	b := mfsbVec3{x1 - px, y, z1 - pz}
	c := mfsbVec3{x1 + px, y, z1 + pz}
	d := mfsbVec3{x0 + px, y, z0 + pz}
	mfsbAddFlatQuad(m, d, c, b, a)
}

func mfsbAddFlatRingXZ(m *mfsbSubmesh, cx, cz, y, rIn, rOut float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		if rIn <= 1e-6 {
			pCenter := mfsbVec3{cx, y, cz}
			p0 := mfsbVec3{cx + rOut*c0, y, cz + rOut*s0}
			p1 := mfsbVec3{cx + rOut*c1, y, cz + rOut*s1}
			mfsbAddFlatTri(m, pCenter, p1, p0)
		} else {
			p0i := mfsbVec3{cx + rIn*c0, y, cz + rIn*s0}
			p0o := mfsbVec3{cx + rOut*c0, y, cz + rOut*s0}
			p1o := mfsbVec3{cx + rOut*c1, y, cz + rOut*s1}
			p1i := mfsbVec3{cx + rIn*c1, y, cz + rIn*s1}
			mfsbAddFlatQuad(m, p0i, p1i, p1o, p0o)
		}
	}
}

func mfsbAddCylinderY(m *mfsbSubmesh, cx, y0, cz, rBot, rTop, height float64, segs int) {
	if height <= 1e-7 || segs < 4 {
		return
	}
	y1 := y0 + height
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		b0 := mfsbVec3{cx + rBot*c0, y0, cz + rBot*s0}
		b1 := mfsbVec3{cx + rBot*c1, y0, cz + rBot*s1}
		t1 := mfsbVec3{cx + rTop*c1, y1, cz + rTop*s1}
		t0 := mfsbVec3{cx + rTop*c0, y1, cz + rTop*s0}
		mfsbAddFlatQuad(m, b1, b0, t0, t1)

		// Top and bottom caps.
		mfsbAddFlatTri(m, mfsbVec3{cx, y1, cz}, t1, t0)
		mfsbAddFlatTri(m, mfsbVec3{cx, y0, cz}, b0, b1)
	}
}

func mfsbAddCylinderZ(m *mfsbSubmesh, cx, cy, z0, z1, radius float64, segs int) {
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if z1-z0 <= 1e-7 || radius <= 1e-7 || segs < 4 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mfsbVec3{cx + radius*c0, cy + radius*s0, z0}
		p10 := mfsbVec3{cx + radius*c1, cy + radius*s1, z0}
		p11 := mfsbVec3{cx + radius*c1, cy + radius*s1, z1}
		p01 := mfsbVec3{cx + radius*c0, cy + radius*s0, z1}
		mfsbAddFlatQuad(m, p00, p10, p11, p01)

		// End caps.
		mfsbAddFlatTri(m, mfsbVec3{cx, cy, z1}, p01, p11)
		mfsbAddFlatTri(m, mfsbVec3{cx, cy, z0}, p10, p00)
	}
}

func mfsbAddCylinderX(m *mfsbSubmesh, x0, x1, cy, cz, radius float64, segs int) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if x1-x0 <= 1e-7 || radius <= 1e-7 || segs < 4 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mfsbVec3{x0, cy + radius*c0, cz + radius*s0}
		p10 := mfsbVec3{x0, cy + radius*c1, cz + radius*s1}
		p11 := mfsbVec3{x1, cy + radius*c1, cz + radius*s1}
		p01 := mfsbVec3{x1, cy + radius*c0, cz + radius*s0}
		mfsbAddFlatQuad(m, p00, p10, p11, p01)

		mfsbAddFlatTri(m, mfsbVec3{x1, cy, cz}, p01, p11)
		mfsbAddFlatTri(m, mfsbVec3{x0, cy, cz}, p10, p00)
	}
}

func mfsbAddStrut(m *mfsbSubmesh, a, b mfsbVec3, width float64) {
	mfsbAddTaperedStrut(m, a, b, width*0.5*math.Sqrt2, width*0.5*math.Sqrt2, 4)
}

func mfsbAddTaperedStrut(m *mfsbSubmesh, a, b mfsbVec3, rA, rB float64, segs int) {
	dx, dy, dz := b.x-a.x, b.y-a.y, b.z-a.z
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if l <= 1e-7 || segs < 3 {
		return
	}
	ux, uy, uz := dx/l, dy/l, dz/l
	// Construct orthonormal basis (vx, vy, vz), (wx, wy, wz) perpendicular to u.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	vx, vy, vz := mfsbNormalize3(uy*refZ-uz*refY, uz*refX-ux*refZ, ux*refY-uy*refX)
	wx, wy, wz := mfsbNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)

	phase := 0.0
	if segs == 4 {
		phase = math.Pi * 0.25
	}
	for i := 0; i < segs; i++ {
		ang0 := phase + 2*math.Pi*float64(i)/float64(segs)
		ang1 := phase + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(ang0), math.Sin(ang0)
		c1, s1 := math.Cos(ang1), math.Sin(ang1)

		pA0 := mfsbVec3{a.x + rA*(c0*vx+s0*wx), a.y + rA*(c0*vy+s0*wy), a.z + rA*(c0*vz+s0*wz)}
		pA1 := mfsbVec3{a.x + rA*(c1*vx+s1*wx), a.y + rA*(c1*vy+s1*wy), a.z + rA*(c1*vz+s1*wz)}
		pB1 := mfsbVec3{b.x + rB*(c1*vx+s1*wx), b.y + rB*(c1*vy+s1*wy), b.z + rB*(c1*vz+s1*wz)}
		pB0 := mfsbVec3{b.x + rB*(c0*vx+s0*wx), b.y + rB*(c0*vy+s0*wy), b.z + rB*(c0*vz+s0*wz)}
		mfsbAddFlatQuad(m, pA0, pA1, pB1, pB0)
		mfsbAddFlatTri(m, b, pB0, pB1)
		mfsbAddFlatTri(m, a, pA1, pA0)
	}
}

func mfsbAddSphere(m *mfsbSubmesh, cx, cy, cz, r float64, slices, stacks int) {
	if r <= 1e-7 || slices < 4 || stacks < 3 {
		return
	}
	baseIdx := uint32(len(m.positions))
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			m.addVertex(cx+r*nx, cy+r*ny, cz+r*nz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(slices + 1)
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := baseIdx + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride
			d := c + 1
			if j > 0 {
				m.addTri(a, b, c)
			}
			if j < stacks-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

// --- Math, PRNG, color, and atomic file helpers ---

func mfsbTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mfsbNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mfsbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mfsbRNG struct {
	state uint64
}

func mfsbNewRNG(seed int64) *mfsbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfsbRNG{state: s}
}

func (r *mfsbRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfsbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mfsbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfsbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfsbCleanZero(v[0]), mfsbCleanZero(v[1]), mfsbCleanZero(v[2])}
}

func mfsbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfsbMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mfsbSRGBToLinear(float64(r) / 255.0),
		mfsbSRGBToLinear(float64(g) / 255.0),
		mfsbSRGBToLinear(float64(b) / 255.0),
	}
}

func mfsbSRGBToLinear(c float64) float64 {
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

func mfsbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshfoosball-*.tmp")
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
