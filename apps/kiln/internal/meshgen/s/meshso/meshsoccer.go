package meshso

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

var MeshsoccerCommand = &clikit.Command{
	Name:    "meshsoccer",
	Summary: "Generate procedural soccer goal, net, corner flags, dugout shelter, and ball prop GLBs (regulation, futsal, street, training, dugout, beach)",
	Define:  mscrSoccerDefine,
}

const (
	mscrDefaultPreset = "regulation"
	mscrDefaultBalls  = 1
	mscrDefaultSeed   = int64(1)
	mscrMinBalls      = 0
	mscrMaxBalls      = 12
	mscrBaseThickness = 0.025
)

type mscrOptions struct {
	Preset     string
	Width      float64
	GoalHeight float64
	Depth      float64
	Net        bool
	Balls      int
	Flags      bool
	Cones      bool
	Seed       int64
}

type mscrReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Width      float64    `json:"width"`
	GoalHeight float64    `json:"goalHeight"`
	Depth      float64    `json:"depth"`
	Net        bool       `json:"net"`
	Balls      int        `json:"balls"`
	Flags      bool       `json:"flags"`
	Cones      bool       `json:"cones"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mscrSoccerResult struct {
	clikit.Result
	mscrReport
}

type mscrPresetSpec struct {
	width      float64
	goalHeight float64
	depth      float64
	postRadius float64
	defaultFlg bool
	defaultCon bool
}

func mscrSpecForPreset(preset string) (mscrPresetSpec, bool) {
	switch preset {
	case "regulation":
		return mscrPresetSpec{width: 7.32, goalHeight: 2.44, depth: 2.00, postRadius: 0.06, defaultFlg: false, defaultCon: false}, true
	case "futsal":
		return mscrPresetSpec{width: 3.00, goalHeight: 2.00, depth: 1.00, postRadius: 0.045, defaultFlg: false, defaultCon: false}, true
	case "street":
		return mscrPresetSpec{width: 3.60, goalHeight: 2.10, depth: 1.20, postRadius: 0.05, defaultFlg: false, defaultCon: false}, true
	case "training":
		return mscrPresetSpec{width: 4.20, goalHeight: 1.80, depth: 1.30, postRadius: 0.04, defaultFlg: false, defaultCon: true}, true
	case "dugout":
		return mscrPresetSpec{width: 7.32, goalHeight: 2.44, depth: 2.00, postRadius: 0.06, defaultFlg: true, defaultCon: false}, true
	case "beach":
		return mscrPresetSpec{width: 5.50, goalHeight: 2.20, depth: 1.60, postRadius: 0.065, defaultFlg: false, defaultCon: false}, true
	default:
		return mscrPresetSpec{}, false
	}
}

func mscrSoccerDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		preset     string
		width      float64
		goalHeight float64
		depth      float64
		includeNet bool
		balls      int
		flags      bool
		cones      bool
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mscrDefaultPreset, "soccer prop `style`: regulation, futsal, street, training, dugout, or beach; kiln gen mesh dugout is the full version of dugout")
	fs.Float64Var(&width, "width", 0, "goal mouth `width` in meters (0 uses style default)")
	fs.Float64Var(&goalHeight, "goal-height", 0, "goal crossbar `height` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "rear stanchion and net `depth` in meters (0 uses style default)")
	fs.BoolVar(&includeNet, "net", true, "include braided net or cage mesh geometry")
	fs.IntVar(&balls, "balls", mscrDefaultBalls, "number of paneled soccer `balls` placed around the goal (0..12)")
	fs.BoolVar(&flags, "flags", false, "include corner flags (enabled by default for dugout style)")
	fs.BoolVar(&cones, "cones", false, "include agility training cones (enabled by default for training style)")
	fs.Int64Var(&seed, "seed", mscrDefaultSeed, "deterministic PRNG `seed` for ball, cone, and net variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh soccer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh soccer needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		spec, ok := mscrSpecForPreset(preset)
		if !ok {
			return clikit.Usagef("-style must be regulation, futsal, street, training, dugout, or beach, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(goalHeight) || math.IsInf(goalHeight, 0) || goalHeight < 0 {
			return clikit.Usagef("-goal-height must be finite and >= 0, got %v", goalHeight)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if balls < mscrMinBalls || balls > mscrMaxBalls {
			return clikit.Usagef("-balls must be in [%d, %d], got %d", mscrMinBalls, mscrMaxBalls, balls)
		}

		flagsSet := false
		conesSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "flags":
				flagsSet = true
			case "cones":
				conesSet = true
			}
		})

		effWidth := width
		if effWidth == 0 {
			effWidth = spec.width
		}
		effHeight := goalHeight
		if effHeight == 0 {
			effHeight = spec.goalHeight
		}
		effDepth := depth
		if effDepth == 0 {
			effDepth = spec.depth
		}
		effFlags := flags
		if !flagsSet {
			effFlags = spec.defaultFlg
		}
		effCones := cones
		if !conesSet {
			effCones = spec.defaultCon
		}

		opts := mscrOptions{
			Preset:     preset,
			Width:      effWidth,
			GoalHeight: effHeight,
			Depth:      effDepth,
			Net:        includeNet,
			Balls:      balls,
			Flags:      effFlags,
			Cones:      effCones,
			Seed:       seed,
		}

		rep, err := mscrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mscrSoccerResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshsoccer"},
			mscrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2f, height=%.2f, depth=%.2f, net=%t, balls=%d, flags=%t, cones=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.GoalHeight, rep.Depth, rep.Net, rep.Balls, rep.Flags, rep.Cones, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mscrConfig struct {
	preset     string
	width      float64
	goalHeight float64
	depth      float64
	postRadius float64
	net        bool
	balls      int
	flags      bool
	cones      bool
	seed       int64
}

func mscrNormalizeOptions(opts mscrOptions) (mscrConfig, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mscrDefaultPreset
	}
	spec, ok := mscrSpecForPreset(preset)
	if !ok {
		return mscrConfig{}, fmt.Errorf("gen mesh soccer: unknown style %q", opts.Preset)
	}
	w := opts.Width
	if w == 0 {
		w = spec.width
	}
	h := opts.GoalHeight
	if h == 0 {
		h = spec.goalHeight
	}
	d := opts.Depth
	if d == 0 {
		d = spec.depth
	}
	if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
		return mscrConfig{}, fmt.Errorf("gen mesh soccer: width must be > 0, got %v", w)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h <= 0 {
		return mscrConfig{}, fmt.Errorf("gen mesh soccer: goal-height must be > 0, got %v", h)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d <= 0 {
		return mscrConfig{}, fmt.Errorf("gen mesh soccer: depth must be > 0, got %v", d)
	}
	if opts.Balls < mscrMinBalls || opts.Balls > mscrMaxBalls {
		return mscrConfig{}, fmt.Errorf("gen mesh soccer: balls must be in [%d, %d], got %d", mscrMinBalls, mscrMaxBalls, opts.Balls)
	}
	return mscrConfig{
		preset:     preset,
		width:      w,
		goalHeight: h,
		depth:      d,
		postRadius: spec.postRadius,
		net:        opts.Net,
		balls:      opts.Balls,
		flags:      opts.Flags,
		cones:      opts.Cones,
		seed:       opts.Seed,
	}, nil
}

type mscrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mscrMaterials struct {
	goalpost  *mscrSubmesh
	stanchion *mscrSubmesh
	net       *mscrSubmesh
	ground    *mscrSubmesh
	ballWhite *mscrSubmesh
	ballDark  *mscrSubmesh
	accent    *mscrSubmesh
	canopy    *mscrSubmesh
}

type mscrPalette struct {
	postColor      [3]float32
	postRough      float32
	postMetal      float32
	stanchionColor [3]float32
	stanchionRough float32
	stanchionMetal float32
	netColor       [3]float32
	netRough       float32
	netMetal       float32
	groundColor    [3]float32
	groundRough    float32
	groundMetal    float32
	accentColor    [3]float32
	accentRough    float32
	accentMetal    float32
}

func mscrPaletteForPreset(preset string) mscrPalette {
	switch preset {
	case "futsal":
		return mscrPalette{
			postColor:      [3]float32{0.96, 0.96, 0.97},
			postRough:      0.26,
			postMetal:      0.25,
			stanchionColor: [3]float32{0.24, 0.27, 0.30},
			stanchionRough: 0.40,
			stanchionMetal: 0.80,
			netColor:       [3]float32{0.91, 0.92, 0.94},
			netRough:       0.80,
			netMetal:       0.02,
			groundColor:    [3]float32{0.17, 0.36, 0.49},
			groundRough:    0.42,
			groundMetal:    0.04,
			accentColor:    [3]float32{0.85, 0.14, 0.14},
			accentRough:    0.34,
			accentMetal:    0.10,
		}
	case "street":
		return mscrPalette{
			postColor:      [3]float32{0.44, 0.46, 0.49},
			postRough:      0.58,
			postMetal:      0.78,
			stanchionColor: [3]float32{0.33, 0.29, 0.27},
			stanchionRough: 0.68,
			stanchionMetal: 0.72,
			netColor:       [3]float32{0.49, 0.52, 0.56},
			netRough:       0.46,
			netMetal:       0.84,
			groundColor:    [3]float32{0.26, 0.27, 0.30},
			groundRough:    0.88,
			groundMetal:    0.02,
			accentColor:    [3]float32{0.88, 0.60, 0.12},
			accentRough:    0.48,
			accentMetal:    0.12,
		}
	case "training":
		return mscrPalette{
			postColor:      [3]float32{0.94, 0.95, 0.96},
			postRough:      0.30,
			postMetal:      0.35,
			stanchionColor: [3]float32{0.16, 0.18, 0.20},
			stanchionRough: 0.46,
			stanchionMetal: 0.65,
			netColor:       [3]float32{0.82, 0.84, 0.87},
			netRough:       0.78,
			netMetal:       0.04,
			groundColor:    [3]float32{0.20, 0.45, 0.22},
			groundRough:    0.90,
			groundMetal:    0.00,
			accentColor:    [3]float32{0.95, 0.36, 0.12},
			accentRough:    0.40,
			accentMetal:    0.04,
		}
	case "beach":
		return mscrPalette{
			postColor:      [3]float32{0.71, 0.55, 0.36},
			postRough:      0.78,
			postMetal:      0.02,
			stanchionColor: [3]float32{0.37, 0.27, 0.19},
			stanchionRough: 0.74,
			stanchionMetal: 0.15,
			netColor:       [3]float32{0.90, 0.88, 0.82},
			netRough:       0.86,
			netMetal:       0.00,
			groundColor:    [3]float32{0.85, 0.75, 0.53},
			groundRough:    0.94,
			groundMetal:    0.00,
			accentColor:    [3]float32{0.92, 0.26, 0.18},
			accentRough:    0.46,
			accentMetal:    0.02,
		}
	default: // regulation, dugout
		return mscrPalette{
			postColor:      [3]float32{0.95, 0.96, 0.97},
			postRough:      0.28,
			postMetal:      0.35,
			stanchionColor: [3]float32{0.27, 0.31, 0.34},
			stanchionRough: 0.42,
			stanchionMetal: 0.82,
			netColor:       [3]float32{0.90, 0.91, 0.93},
			netRough:       0.82,
			netMetal:       0.02,
			groundColor:    [3]float32{0.18, 0.44, 0.20},
			groundRough:    0.90,
			groundMetal:    0.00,
			accentColor:    [3]float32{0.93, 0.29, 0.17},
			accentRough:    0.42,
			accentMetal:    0.05,
		}
	}
}

func mscrBuild(opts mscrOptions) (*scenemodel.Built, mscrReport, error) {
	cfg, err := mscrNormalizeOptions(opts)
	if err != nil {
		return nil, mscrReport{}, err
	}

	mats := &mscrMaterials{
		goalpost:  &mscrSubmesh{},
		stanchion: &mscrSubmesh{},
		net:       &mscrSubmesh{},
		ground:    &mscrSubmesh{},
		ballWhite: &mscrSubmesh{},
		ballDark:  &mscrSubmesh{},
		accent:    &mscrSubmesh{},
		canopy:    &mscrSubmesh{},
	}
	rng := mscrNewRNG(cfg.seed)

	// Build ground strip and pitch markings first (grounded on y=0).
	baseMinX, baseMaxX, baseMinZ, baseMaxZ := mscrBuildGroundStrip(cfg, mats)

	// Build goal frame, rear stanchions, and style-specific structures.
	switch cfg.preset {
	case "regulation":
		mscrBuildRegulationGoal(cfg, mats)
	case "futsal":
		mscrBuildFutsalGoal(cfg, mats)
	case "street":
		mscrBuildStreetGoal(cfg, mats)
	case "training":
		mscrBuildTrainingGoal(cfg, mats)
	case "dugout":
		mscrBuildRegulationGoal(cfg, mats)
		mscrBuildDugoutShelter(cfg, mats)
	case "beach":
		mscrBuildBeachGoal(cfg, mats)
	}

	// Build net geometry when enabled.
	if cfg.net {
		if cfg.preset == "street" {
			mscrBuildStreetCageMesh(cfg, mats)
		} else {
			sag := 0.06
			if cfg.preset == "beach" {
				sag = 0.12
			}
			mscrBuildBraidedNet(cfg, rng, mats, sag)
		}
	}

	// Optional props: corner flags, agility cones, and soccer balls.
	if cfg.flags {
		mscrBuildCornerFlags(cfg, baseMinX, baseMaxX, baseMaxZ, mats)
	}
	if cfg.cones {
		mscrBuildTrainingCones(cfg, rng, mats)
	}
	if cfg.balls > 0 {
		mscrBuildSoccerBalls(cfg, rng, baseMinX, baseMaxX, baseMinZ, baseMaxZ, mats)
	}

	pal := mscrPaletteForPreset(cfg.preset)
	matDefs := []struct {
		sub *mscrSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.goalpost,
			mat: scenemodel.Material{
				Name:      "soccer_goalpost",
				BaseColor: math3d.Vec4{X: pal.postColor[0], Y: pal.postColor[1], Z: pal.postColor[2], W: 1},
				Roughness: pal.postRough,
				Metallic:  pal.postMetal,
			},
		},
		{
			sub: mats.stanchion,
			mat: scenemodel.Material{
				Name:      "soccer_stanchion",
				BaseColor: math3d.Vec4{X: pal.stanchionColor[0], Y: pal.stanchionColor[1], Z: pal.stanchionColor[2], W: 1},
				Roughness: pal.stanchionRough,
				Metallic:  pal.stanchionMetal,
			},
		},
		{
			sub: mats.net,
			mat: scenemodel.Material{
				Name:      "soccer_net",
				BaseColor: math3d.Vec4{X: pal.netColor[0], Y: pal.netColor[1], Z: pal.netColor[2], W: 1},
				Roughness: pal.netRough,
				Metallic:  pal.netMetal,
			},
		},
		{
			sub: mats.ground,
			mat: scenemodel.Material{
				Name:      "soccer_ground",
				BaseColor: math3d.Vec4{X: pal.groundColor[0], Y: pal.groundColor[1], Z: pal.groundColor[2], W: 1},
				Roughness: pal.groundRough,
				Metallic:  pal.groundMetal,
			},
		},
		{
			sub: mats.ballWhite,
			mat: scenemodel.Material{
				Name:      "soccer_ball_white",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.96, Z: 0.97, W: 1},
				Roughness: 0.46,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.ballDark,
			mat: scenemodel.Material{
				Name:      "soccer_ball_dark",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1},
				Roughness: 0.52,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "soccer_accent",
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
		{
			sub: mats.canopy,
			mat: scenemodel.Material{
				Name:      "soccer_canopy",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.83, Z: 0.90, W: 1},
				Roughness: 0.16,
				Metallic:  0.14,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("soccer")
	if err := root.AddChild(node); err != nil {
		return nil, mscrReport{}, fmt.Errorf("gen mesh soccer: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"soccer": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "soccer",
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

	rep := mscrReport{
		Preset:     cfg.preset,
		Width:      cfg.width,
		GoalHeight: cfg.goalHeight,
		Depth:      cfg.depth,
		Net:        cfg.net,
		Balls:      cfg.balls,
		Flags:      cfg.flags,
		Cones:      cfg.cones,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mscrCleanVec3(bMin),
		BoundsMax:  mscrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mscrWriteGLB(outPath string, opts mscrOptions) (mscrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mscrReport{}, errors.New("gen mesh soccer: output path is required")
	}
	built, rep, err := mscrBuild(opts)
	if err != nil {
		return mscrReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mscrReport{}, fmt.Errorf("gen mesh soccer: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mscrReport{}, fmt.Errorf("gen mesh soccer: mkdir: %w", err)
	}
	if err := mscrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mscrReport{}, fmt.Errorf("gen mesh soccer: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mscrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsoccer-*.tmp")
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

// --- Preset Builders ---

func mscrBuildGroundStrip(cfg mscrConfig, mats *mscrMaterials) (minX, maxX, minZ, maxZ float64) {
	halfW := cfg.width * 0.5
	padX := math.Max(1.8, cfg.width*0.32)
	extraRight := 0.0
	if cfg.preset == "dugout" {
		extraRight = 4.4
	}
	minX = -halfW - padX
	maxX = halfW + padX + extraRight
	minZ = -cfg.depth - 1.1
	maxZ = math.Max(2.6, cfg.width*0.42)

	// Ground slab resting at y=0..mscrBaseThickness.
	mscrAddBox(mats.ground, minX, 0, minZ, maxX, mscrBaseThickness, maxZ)

	// Painted chalk lines or beach boundary tape on top of ground slab.
	lineSub := mats.ballWhite
	if cfg.preset == "beach" {
		lineSub = mats.accent
	}
	lineY0 := mscrBaseThickness
	lineY1 := mscrBaseThickness + 0.004
	lineW := 0.10
	if cfg.preset == "futsal" {
		lineW = 0.08
	}

	// Goal line along z=0.
	mscrAddBox(lineSub, minX+0.2, lineY0, -lineW*0.5, maxX-0.2-extraRight*0.5, lineY1, lineW*0.5)

	// Goal area / penalty strip box extending toward +Z.
	boxHalfW := halfW + math.Min(padX*0.65, 1.8)
	boxFrontZ := math.Min(maxZ-0.35, 2.2)
	mscrAddBox(lineSub, -boxHalfW, lineY0, 0, -boxHalfW+lineW, lineY1, boxFrontZ)
	mscrAddBox(lineSub, boxHalfW-lineW, lineY0, 0, boxHalfW, lineY1, boxFrontZ)
	mscrAddBox(lineSub, -boxHalfW, lineY0, boxFrontZ-lineW, boxHalfW, lineY1, boxFrontZ)

	// Penalty spot disc in front of goal.
	spotZ := math.Min(maxZ-0.5, boxFrontZ*0.65)
	mscrAddCylinder(lineSub,
		[3]float64{0, lineY0, spotZ},
		[3]float64{0, lineY1 + 0.002, spotZ},
		0.11, 0.11, 14, true,
	)

	// Street preset curb along the back edge.
	if cfg.preset == "street" {
		mscrAddBox(mats.stanchion, minX, 0, minZ-0.14, maxX, 0.16, minZ)
	}
	return minX, maxX, minZ, maxZ
}

func mscrBuildRegulationGoal(cfg mscrConfig, mats *mscrMaterials) {
	halfW := cfg.width * 0.5
	h := cfg.goalHeight
	d := cfg.depth
	r := cfg.postRadius
	y0 := mscrBaseThickness
	segs := 14

	// Left and right uprights.
	mscrAddCylinder(mats.goalpost, [3]float64{-halfW, y0, 0}, [3]float64{-halfW, y0 + h, 0}, r, r, segs, true)
	mscrAddCylinder(mats.goalpost, [3]float64{halfW, y0, 0}, [3]float64{halfW, y0 + h, 0}, r, r, segs, true)
	// Crossbar spanning full outer width.
	mscrAddCylinder(mats.goalpost, [3]float64{-halfW - r*0.8, y0 + h, 0}, [3]float64{halfW + r*0.8, y0 + h, 0}, r, r, segs, true)

	// Ground base collars on uprights.
	mscrAddCylinder(mats.stanchion, [3]float64{-halfW, y0, 0}, [3]float64{-halfW, y0 + 0.08, 0}, r*1.35, r*1.25, segs, true)
	mscrAddCylinder(mats.stanchion, [3]float64{halfW, y0, 0}, [3]float64{halfW, y0 + 0.08, 0}, r*1.35, r*1.25, segs, true)

	// Rear ground frame (left rail, right rail, rear bar).
	sr := r * 0.55
	mscrAddCylinder(mats.stanchion, [3]float64{-halfW, y0 + sr, 0}, [3]float64{-halfW, y0 + sr, -d}, sr, sr, 10, true)
	mscrAddCylinder(mats.stanchion, [3]float64{halfW, y0 + sr, 0}, [3]float64{halfW, y0 + sr, -d}, sr, sr, 10, true)
	mscrAddCylinder(mats.stanchion, [3]float64{-halfW, y0 + sr, -d}, [3]float64{halfW, y0 + sr, -d}, sr, sr, 10, true)

	// Curved rear stanchions (European D-bracket silhouette) on both sides.
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		pts := mscrCurvedStanchionPoints(x, y0+sr, y0+h, d)
		mscrAddPolylineTube(mats.stanchion, pts, sr*0.95, 10)
		// Diagonal tension strut.
		mscrAddCylinder(mats.stanchion,
			[3]float64{x, y0 + h*0.58, -d * 0.62},
			[3]float64{x, y0 + sr, -d * 0.25},
			sr*0.7, sr*0.7, 8, true,
		)
	}

	// Upper rear net support bar connecting the top bends.
	topBackZ := -d * 0.42
	mscrAddCylinder(mats.stanchion, [3]float64{-halfW, y0 + h, topBackZ}, [3]float64{halfW, y0 + h, topBackZ}, sr*0.8, sr*0.8, 10, true)
}

func mscrCurvedStanchionPoints(x, yBot, yTop, d float64) [][3]float64 {
	// Start at top front post, extend back to topBackZ, curve smoothly down to rear ground corner.
	topBackZ := -d * 0.42
	pts := [][3]float64{
		{x, yTop, 0},
		{x, yTop, topBackZ},
	}
	steps := 8
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// Smooth cubic ease from (topBackZ, yTop) to (-d, yBot).
		ang := t * math.Pi * 0.5
		z := topBackZ - (d+topBackZ)*math.Sin(ang)
		y := yBot + (yTop-yBot)*math.Cos(ang)
		pts = append(pts, [3]float64{x, y, z})
	}
	return pts
}

func mscrBuildFutsalGoal(cfg mscrConfig, mats *mscrMaterials) {
	halfW := cfg.width * 0.5
	h := cfg.goalHeight
	d := cfg.depth
	s := cfg.postRadius // half-width of square post section
	y0 := mscrBaseThickness

	// Alternating red and white painted stripes on uprights.
	stripeCount := 8
	segH := h / float64(stripeCount)
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		for i := 0; i < stripeCount; i++ {
			sub := mats.goalpost
			if i%2 == 1 {
				sub = mats.accent
			}
			mscrAddBox(sub, x-s, y0+float64(i)*segH, -s, x+s, y0+float64(i+1)*segH, s)
		}
	}

	// Alternating red and white painted stripes on crossbar.
	barStripes := 10
	totalBarW := cfg.width + 2*s
	segW := totalBarW / float64(barStripes)
	for i := 0; i < barStripes; i++ {
		sub := mats.accent
		if i%2 == 1 {
			sub = mats.goalpost
		}
		x0 := -halfW - s + float64(i)*segW
		mscrAddBox(sub, x0, y0+h, -s, x0+segW, y0+h+2*s, s)
	}

	// Compact folding steel rear frame.
	sr := s * 0.55
	topD := d * 0.65
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		// Top rear arm.
		mscrAddCylinder(mats.stanchion, [3]float64{x, y0 + h + s, 0}, [3]float64{x, y0 + h + s, -topD}, sr, sr, 10, true)
		// Slanted rear leg.
		mscrAddCylinder(mats.stanchion, [3]float64{x, y0 + h + s, -topD}, [3]float64{x, y0 + sr, -d}, sr, sr, 10, true)
		// Bottom side rail.
		mscrAddCylinder(mats.stanchion, [3]float64{x, y0 + sr, 0}, [3]float64{x, y0 + sr, -d}, sr, sr, 10, true)
	}
	// Rear bottom weighted bar & top rear tie bar.
	mscrAddCylinder(mats.stanchion, [3]float64{-halfW, y0 + sr, -d}, [3]float64{halfW, y0 + sr, -d}, sr*1.1, sr*1.1, 10, true)
	mscrAddCylinder(mats.stanchion, [3]float64{-halfW, y0 + h + s, -topD}, [3]float64{halfW, y0 + h + s, -topD}, sr*0.9, sr*0.9, 10, true)
}

func mscrBuildStreetGoal(cfg mscrConfig, mats *mscrMaterials) {
	halfW := cfg.width * 0.5
	h := cfg.goalHeight
	d := cfg.depth
	r := cfg.postRadius
	y0 := mscrBaseThickness
	segs := 12

	// Heavy steel front uprights and crossbar.
	mscrAddCylinder(mats.goalpost, [3]float64{-halfW, y0, 0}, [3]float64{-halfW, y0 + h, 0}, r, r, segs, true)
	mscrAddCylinder(mats.goalpost, [3]float64{halfW, y0, 0}, [3]float64{halfW, y0 + h, 0}, r, r, segs, true)
	mscrAddCylinder(mats.goalpost, [3]float64{-halfW - r, y0 + h, 0}, [3]float64{halfW + r, y0 + h, 0}, r, r, segs, true)

	// Welded corner gusset plates and base anchor plates.
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		mscrAddBox(mats.stanchion, x-0.14, y0, -0.14, x+0.14, y0+0.025, 0.14)
		mscrAddBox(mats.stanchion, x-0.12, y0, -d-0.12, x+0.12, y0+0.025, -d+0.12)
		// Rear vertical corner post.
		mscrAddCylinder(mats.goalpost, [3]float64{x, y0, -d}, [3]float64{x, y0 + h*0.92, -d}, r*0.85, r*0.85, segs, true)
		// Top side beam sloping slightly to rear.
		mscrAddCylinder(mats.goalpost, [3]float64{x, y0 + h, 0}, [3]float64{x, y0 + h*0.92, -d}, r*0.85, r*0.85, segs, true)
		// Bottom side rail.
		mscrAddCylinder(mats.stanchion, [3]float64{x, y0 + r, 0}, [3]float64{x, y0 + r, -d}, r*0.75, r*0.75, 10, true)
		// Welded diagonal brace on side wall.
		mscrAddCylinder(mats.stanchion, [3]float64{x, y0 + r, 0}, [3]float64{x, y0 + h*0.92, -d}, r*0.55, r*0.55, 8, true)
	}
	// Rear upper & lower horizontal beams + hazard stripe bar on crossbar top.
	mscrAddCylinder(mats.goalpost, [3]float64{-halfW, y0 + h*0.92, -d}, [3]float64{halfW, y0 + h*0.92, -d}, r*0.85, r*0.85, segs, true)
	mscrAddCylinder(mats.stanchion, [3]float64{-halfW, y0 + r, -d}, [3]float64{halfW, y0 + r, -d}, r*0.80, r*0.80, 10, true)
	mscrAddBox(mats.accent, -halfW*0.35, y0+h+r*0.8, -0.02, halfW*0.35, y0+h+r*1.5, 0.02)
}

func mscrBuildStreetCageMesh(cfg mscrConfig, mats *mscrMaterials) {
	halfW := cfg.width * 0.5
	h := cfg.goalHeight
	d := cfg.depth
	y0 := mscrBaseThickness
	r := 0.011
	backTopY := y0 + h*0.92

	// Rear welded steel bars (vertical & horizontal).
	vBars := int(math.Max(8, math.Round(cfg.width/0.22)))
	for i := 1; i < vBars; i++ {
		t := float64(i) / float64(vBars)
		x := -halfW + t*cfg.width
		mscrAddCylinder(mats.net, [3]float64{x, y0 + 0.05, -d}, [3]float64{x, backTopY, -d}, r, r, 6, false)
	}
	hBars := int(math.Max(5, math.Round(h/0.30)))
	for j := 1; j < hBars; j++ {
		t := float64(j) / float64(hBars)
		y := y0 + 0.05 + t*(backTopY-(y0+0.05))
		mscrAddCylinder(mats.net, [3]float64{-halfW, y, -d}, [3]float64{halfW, y, -d}, r, r, 6, false)
	}

	// Side cage bars.
	sideCols := int(math.Max(4, math.Round(d/0.25)))
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		for i := 1; i < sideCols; i++ {
			t := float64(i) / float64(sideCols)
			z := -t * d
			topY := y0 + h*(1.0-0.08*t)
			mscrAddCylinder(mats.net, [3]float64{x, y0 + 0.05, z}, [3]float64{x, topY, z}, r, r, 6, false)
		}
		for j := 1; j < hBars; j++ {
			t := float64(j) / float64(hBars)
			yF := y0 + 0.05 + t*(h-0.05)
			yB := y0 + 0.05 + t*(h*0.92-0.05)
			mscrAddCylinder(mats.net, [3]float64{x, yF, 0}, [3]float64{x, yB, -d}, r, r, 6, false)
		}
	}

	// Roof cage bars.
	for i := 1; i < vBars; i++ {
		t := float64(i) / float64(vBars)
		x := -halfW + t*cfg.width
		mscrAddCylinder(mats.net, [3]float64{x, y0 + h, 0}, [3]float64{x, backTopY, -d}, r, r, 6, false)
	}
}

func mscrBuildTrainingGoal(cfg mscrConfig, mats *mscrMaterials) {
	halfW := cfg.width * 0.5
	h := cfg.goalHeight
	d := cfg.depth
	r := cfg.postRadius
	y0 := mscrBaseThickness
	segs := 12

	// Lightweight tubular front frame.
	mscrAddCylinder(mats.goalpost, [3]float64{-halfW, y0, 0}, [3]float64{-halfW, y0 + h, 0}, r, r, segs, true)
	mscrAddCylinder(mats.goalpost, [3]float64{halfW, y0, 0}, [3]float64{halfW, y0 + h, 0}, r, r, segs, true)
	mscrAddCylinder(mats.goalpost, [3]float64{-halfW - r*0.8, y0 + h, 0}, [3]float64{halfW + r*0.8, y0 + h, 0}, r, r, segs, true)

	// Foldable rear frame with wheeled base.
	sr := r * 0.72
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		mscrAddCylinder(mats.stanchion, [3]float64{x, y0 + sr, 0}, [3]float64{x, y0 + sr, -d}, sr, sr, 10, true)
		mscrAddCylinder(mats.stanchion, [3]float64{x, y0 + h, 0}, [3]float64{x, y0 + h*0.82, -d * 0.45}, sr, sr, 10, true)
		mscrAddCylinder(mats.stanchion, [3]float64{x, y0 + h*0.82, -d * 0.45}, [3]float64{x, y0 + sr, -d}, sr, sr, 10, true)

		// Transport wheel mounted on outer rear corner.
		wheelR := 0.13
		wheelW := 0.055
		wx := x + side*(sr+wheelW*0.6)
		wy := y0 + wheelR
		wz := -d + 0.12
		// Tire (dark rubber).
		mscrAddCylinder(mats.ballDark,
			[3]float64{wx - wheelW*0.5, wy, wz},
			[3]float64{wx + wheelW*0.5, wy, wz},
			wheelR, wheelR, 14, true,
		)
		// Hubcap (accent).
		mscrAddCylinder(mats.accent,
			[3]float64{wx - wheelW*0.56, wy, wz},
			[3]float64{wx + wheelW*0.56, wy, wz},
			wheelR*0.48, wheelR*0.48, 10, true,
		)
		// Axle bracket.
		mscrAddCylinder(mats.stanchion, [3]float64{x, wy, wz}, [3]float64{wx, wy, wz}, 0.018, 0.018, 8, true)
	}
	mscrAddCylinder(mats.stanchion, [3]float64{-halfW, y0 + sr, -d}, [3]float64{halfW, y0 + sr, -d}, sr, sr, 10, true)

	// Corner shooting target rings suspended in the upper-left and upper-right goal mouth corners.
	targetR := math.Min(0.32, math.Min(cfg.width*0.10, h*0.20))
	for _, side := range []float64{-1, 1} {
		cx := side * (halfW - targetR - r*1.8)
		cy := y0 + h - targetR - r*1.8
		mscrAddTargetRing(mats.accent, cx, cy, -0.02, targetR, 0.025, 16)
		// Mounting straps to post and crossbar.
		mscrAddCylinder(mats.stanchion, [3]float64{cx, cy + targetR, -0.02}, [3]float64{cx, y0 + h, 0}, 0.012, 0.012, 6, true)
		mscrAddCylinder(mats.stanchion, [3]float64{cx + side*targetR, cy, -0.02}, [3]float64{side * halfW, cy, 0}, 0.012, 0.012, 6, true)
	}
}

func mscrAddTargetRing(sub *mscrSubmesh, cx, cy, cz, radius, tubeR float64, segs int) {
	pts := make([][3]float64, 0, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		pts = append(pts, [3]float64{
			cx + radius*math.Cos(ang),
			cy + radius*math.Sin(ang),
			cz,
		})
	}
	mscrAddPolylineTube(sub, pts, tubeR, 8)
}

func mscrBuildDugoutShelter(cfg mscrConfig, mats *mscrMaterials) {
	// Team bench shelter positioned beside the goal on the +X side.
	y0 := mscrBaseThickness
	shelterW := 3.4
	shelterH := 2.15
	shelterD := 1.45
	x0 := cfg.width*0.5 + 1.1
	x1 := x0 + shelterW
	zFront := 0.25
	zBack := zFront - shelterD

	// Concrete/steel base plinth.
	mscrAddBox(mats.stanchion, x0-0.1, y0, zBack-0.1, x1+0.1, y0+0.05, zFront+0.1)

	// Curved structural steel ribs (4 bays).
	ribCount := 4
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		rx := x0 + t*shelterW
		ribPts := [][3]float64{
			{rx, y0 + 0.05, zBack},
			{rx, y0 + shelterH*0.72, zBack},
			{rx, y0 + shelterH*0.95, zBack + shelterD*0.28},
			{rx, y0 + shelterH, zFront - shelterD*0.20},
			{rx, y0 + shelterH*0.96, zFront},
		}
		mscrAddPolylineTube(mats.stanchion, ribPts, 0.032, 8)
	}

	// Horizontal purlins along rear and roof.
	mscrAddCylinder(mats.stanchion, [3]float64{x0, y0 + shelterH*0.72, zBack}, [3]float64{x1, y0 + shelterH*0.72, zBack}, 0.025, 0.025, 8, true)
	mscrAddCylinder(mats.stanchion, [3]float64{x0, y0 + shelterH*0.96, zFront}, [3]float64{x1, y0 + shelterH*0.96, zFront}, 0.028, 0.028, 8, true)
	mscrAddCylinder(mats.accent, [3]float64{x0 - 0.04, y0 + shelterH*0.96, zFront + 0.04}, [3]float64{x1 + 0.04, y0 + shelterH*0.96, zFront + 0.04}, 0.035, 0.035, 8, true)

	// Polycarbonate back wall, roof canopy, and side windscreens.
	mscrAddBox(mats.canopy, x0, y0+0.12, zBack-0.02, x1, y0+shelterH*0.74, zBack+0.02)
	mscrAddBox(mats.canopy, x0, y0+shelterH*0.94, zBack+0.12, x1, y0+shelterH*0.99, zFront)
	mscrAddBox(mats.canopy, x0-0.02, y0+0.12, zBack, x0+0.02, y0+shelterH*0.88, zFront-0.18)
	mscrAddBox(mats.canopy, x1-0.02, y0+0.12, zBack, x1+0.02, y0+shelterH*0.88, zFront-0.18)

	// Team bench (4 seat legs, padded dark seat bench, backrest).
	seatY := y0 + 0.46
	seatZ0 := zBack + 0.16
	seatZ1 := seatZ0 + 0.48
	for i := 0; i < 4; i++ {
		t := float64(i) / 3.0
		lx := x0 + 0.25 + t*(shelterW-0.50)
		mscrAddBox(mats.stanchion, lx-0.03, y0+0.05, seatZ0+0.04, lx+0.03, seatY, seatZ1-0.04)
	}
	// Bench seat & backrest cushions.
	mscrAddBox(mats.ballDark, x0+0.14, seatY, seatZ0, x1-0.14, seatY+0.07, seatZ1)
	mscrAddBox(mats.ballDark, x0+0.14, seatY+0.12, seatZ0-0.02, x1-0.14, seatY+0.48, seatZ0+0.05)
	// Accent trim along front lip of bench.
	mscrAddBox(mats.accent, x0+0.14, seatY+0.01, seatZ1, x1-0.14, seatY+0.06, seatZ1+0.02)
}

func mscrBuildBeachGoal(cfg mscrConfig, mats *mscrMaterials) {
	halfW := cfg.width * 0.5
	h := cfg.goalHeight
	d := cfg.depth
	r := cfg.postRadius
	y0 := mscrBaseThickness

	// Thick octagonal timber posts & wooden crossbar.
	mscrAddCylinder(mats.goalpost, [3]float64{-halfW, y0, 0}, [3]float64{-halfW, y0 + h, 0}, r*1.08, r, 8, true)
	mscrAddCylinder(mats.goalpost, [3]float64{halfW, y0, 0}, [3]float64{halfW, y0 + h, 0}, r*1.08, r, 8, true)
	mscrAddCylinder(mats.goalpost, [3]float64{-halfW - r*1.2, y0 + h, 0}, [3]float64{halfW + r*1.2, y0 + h, 0}, r, r, 8, true)

	// Bolted iron corner brackets and rear wooden braces.
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		mscrAddBox(mats.stanchion, x-r*1.2, y0+h-r*1.5, -r*1.15, x+r*1.2, y0+h+r*1.15, r*1.15)
		// Angled rear timber strut.
		mscrAddCylinder(mats.stanchion, [3]float64{x, y0 + h*0.92, -r}, [3]float64{x, y0 + 0.04, -d}, r*0.62, r*0.72, 8, true)
		// Ground anchor rail.
		mscrAddCylinder(mats.stanchion, [3]float64{x, y0 + 0.04, 0}, [3]float64{x, y0 + 0.04, -d}, r*0.58, r*0.58, 8, true)
	}
	mscrAddCylinder(mats.stanchion, [3]float64{-halfW, y0 + 0.04, -d}, [3]float64{halfW, y0 + 0.04, -d}, r*0.58, r*0.58, 8, true)
}

func mscrBuildBraidedNet(cfg mscrConfig, rng *mscrRNG, mats *mscrMaterials, sag float64) {
	halfW := cfg.width * 0.5
	h := cfg.goalHeight
	d := cfg.depth
	y0 := mscrBaseThickness
	topBackZ := -d * 0.42
	if cfg.preset == "futsal" {
		topBackZ = -d * 0.65
	} else if cfg.preset == "beach" {
		topBackZ = -d * 0.25
	}
	cordR := 0.009

	// Compute grid counts proportional to goal size so net stays game-ready (clean poly budget).
	cols := int(math.Max(10, math.Min(26, math.Round(cfg.width/0.30))))
	rows := int(math.Max(6, math.Min(12, math.Round(h/0.32))))
	sideCols := int(math.Max(4, math.Min(10, math.Round(d/0.30))))

	// Roof net cords (front crossbar z=0 to topBackZ).
	for i := 1; i < cols; i++ {
		u := float64(i) / float64(cols)
		x := -halfW + u*cfg.width
		edgeFade := math.Sin(u * math.Pi)
		midY := y0 + h - sag*edgeFade*(0.85+0.15*rng.Float64())
		pts := [][3]float64{
			{x, y0 + h, 0},
			{x, midY, topBackZ * 0.5},
			{x, y0 + h - sag*0.35*edgeFade, topBackZ},
		}
		mscrAddPolylineTube(mats.net, pts, cordR, 5)
	}
	roofRows := 3
	for j := 1; j <= roofRows; j++ {
		v := float64(j) / float64(roofRows+1)
		z := topBackZ * v
		pts := make([][3]float64, 0, cols+1)
		for i := 0; i <= cols; i++ {
			u := float64(i) / float64(cols)
			x := -halfW + u*cfg.width
			drop := sag * math.Sin(u*math.Pi) * math.Sin(v*math.Pi)
			pts = append(pts, [3]float64{x, y0 + h - drop, z})
		}
		mscrAddPolylineTube(mats.net, pts, cordR, 5)
	}

	// Rear slanted net wall from (y0+h, topBackZ) down to (y0+0.04, -d).
	for i := 1; i < cols; i++ {
		u := float64(i) / float64(cols)
		x := -halfW + u*cfg.width
		edgeFade := math.Sin(u * math.Pi)
		pts := make([][3]float64, 0, 5)
		for k := 0; k <= 4; k++ {
			v := float64(k) / 4.0
			y := (y0 + h) - v*(h-0.04)
			z := topBackZ + v*(-d-topBackZ) + sag*0.9*edgeFade*math.Sin(v*math.Pi)
			pts = append(pts, [3]float64{x, y, z})
		}
		mscrAddPolylineTube(mats.net, pts, cordR, 5)
	}
	for j := 1; j < rows; j++ {
		v := float64(j) / float64(rows)
		y := (y0 + h) - v*(h-0.04)
		zBase := topBackZ + v*(-d-topBackZ)
		pts := make([][3]float64, 0, cols+1)
		for i := 0; i <= cols; i++ {
			u := float64(i) / float64(cols)
			x := -halfW + u*cfg.width
			z := zBase + sag*0.9*math.Sin(u*math.Pi)*math.Sin(v*math.Pi)
			pts = append(pts, [3]float64{x, y, z})
		}
		mscrAddPolylineTube(mats.net, pts, cordR, 5)
	}

	// Left and right side net walls.
	for _, side := range []float64{-1, 1} {
		x := side * halfW
		for j := 1; j < rows; j++ {
			v := float64(j) / float64(rows)
			y := (y0 + h) - v*(h-0.04)
			zRear := topBackZ + v*(-d-topBackZ)
			mscrAddCylinder(mats.net, [3]float64{x, y, 0}, [3]float64{x, y, zRear}, cordR, cordR, 5, false)
		}
		for i := 1; i < sideCols; i++ {
			u := float64(i) / float64(sideCols)
			zBot := -u * d
			// Find top height on the side profile at z=zBot.
			topY := y0 + h
			if zBot < topBackZ {
				// Interpolate along rear slope.
				tSlope := (zBot - topBackZ) / (-d - topBackZ)
				topY = (y0 + h) - tSlope*(h-0.04)
			}
			if topY > y0+0.12 {
				mscrAddCylinder(mats.net, [3]float64{x, y0 + 0.04, zBot}, [3]float64{x, topY, zBot}, cordR, cordR, 5, false)
			}
		}
	}
}

func mscrBuildCornerFlags(cfg mscrConfig, minX, maxX, maxZ float64, mats *mscrMaterials) {
	y0 := mscrBaseThickness
	poleH := 1.55
	poleR := 0.016
	xs := []float64{minX + 0.35, maxX - 0.35}
	if cfg.preset == "dugout" {
		xs[1] = cfg.width*0.5 + 0.85
	}
	fz := maxZ - 0.35
	for _, fx := range xs {
		// Base socket collar.
		mscrAddCylinder(mats.stanchion, [3]float64{fx, y0, fz}, [3]float64{fx, y0 + 0.06, fz}, poleR*2.1, poleR*1.6, 10, true)
		// Flexible white pole.
		mscrAddCylinder(mats.ballWhite, [3]float64{fx, y0, fz}, [3]float64{fx, y0 + poleH, fz}, poleR, poleR*0.85, 10, true)
		// Top finial sphere-like cap.
		mscrAddCylinder(mats.accent, [3]float64{fx, y0 + poleH, fz}, [3]float64{fx, y0 + poleH + 0.04, fz}, poleR*1.4, poleR*0.5, 10, true)
		// Wavy pennant flag extending toward +X.
		mscrAddFlagPennant(mats.accent, fx+poleR, y0+poleH-0.36, y0+poleH-0.03, fz, 0.44, 6)
	}
}

func mscrBuildTrainingCones(cfg mscrConfig, rng *mscrRNG, mats *mscrMaterials) {
	y0 := mscrBaseThickness
	coneCount := 5
	span := math.Min(cfg.width*0.82, 4.6)
	zBase := 1.35
	for i := 0; i < coneCount; i++ {
		t := 0.0
		if coneCount > 1 {
			t = float64(i)/float64(coneCount-1) - 0.5
		}
		cx := t * span
		cz := zBase + 0.38*math.Sin(float64(i)*1.3) + (rng.Float64()-0.5)*0.12
		// Square weighted base.
		mscrAddBox(mats.accent, cx-0.11, y0, cz-0.11, cx+0.11, y0+0.022, cz+0.11)
		// Tapered cone body.
		mscrAddCylinder(mats.accent, [3]float64{cx, y0 + 0.022, cz}, [3]float64{cx, y0 + 0.28, cz}, 0.085, 0.022, 12, true)
		// White reflective collar stripe.
		mscrAddCylinder(mats.ballWhite, [3]float64{cx, y0 + 0.14, cz}, [3]float64{cx, y0 + 0.19, cz}, 0.058, 0.046, 12, false)
	}
}

func mscrBuildSoccerBalls(cfg mscrConfig, rng *mscrRNG, minX, maxX, minZ, maxZ float64, mats *mscrMaterials) {
	ballR := 0.11
	yCenter := mscrBaseThickness + ballR
	placed := make([][2]float64, 0, cfg.balls)

	// First ball sits cleanly near the penalty spot for an immediate iconic composition.
	firstZ := math.Min(maxZ-0.65, 1.45)
	placed = append(placed, [2]float64{0, firstZ})

	for len(placed) < cfg.balls {
		var bx, bz float64
		found := false
		for attempt := 0; attempt < 40; attempt++ {
			if attempt%3 == 0 {
				// Inside the goal mouth / net.
				bx = (rng.Float64() - 0.5) * (cfg.width - 0.6)
				bz = -0.25 - rng.Float64()*(cfg.depth-0.45)
			} else {
				// In front of goal on the turf strip.
				bx = (minX + 0.6) + rng.Float64()*math.Max(0.5, (maxX-minX)-1.2)
				if cfg.preset == "dugout" && bx > cfg.width*0.5+0.4 {
					bx = (rng.Float64() - 0.5) * cfg.width
				}
				bz = 0.25 + rng.Float64()*math.Max(0.4, maxZ-0.6)
			}
			ok := true
			for _, p := range placed {
				dx := bx - p[0]
				dz := bz - p[1]
				if dx*dx+dz*dz < (ballR*3.2)*(ballR*3.2) {
					ok = false
					break
				}
			}
			if ok {
				found = true
				break
			}
		}
		if !found {
			idx := float64(len(placed))
			bx = -cfg.width*0.3 + idx*0.35
			bz = 0.6
		}
		placed = append(placed, [2]float64{bx, bz})
	}

	for _, p := range placed {
		yaw := rng.Float64() * 2 * math.Pi
		pitch := rng.Float64() * math.Pi
		mscrAddSoccerBall(mats.ballWhite, mats.ballDark, p[0], yCenter, p[1], ballR, yaw, pitch)
	}
}

// --- Geometry Primitives ---

func (m *mscrSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mscrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mscrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mscrSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mscrAddBox(sub *mscrSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{x1, y0, z0}, {x0, y0, z0}, {x0, y1, z0}, {x1, y1, z0}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{x1, y0, z1}, {x1, y0, z0}, {x1, y1, z0}, {x1, y1, z1}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{x0, y0, z0}, {x0, y0, z1}, {x0, y1, z1}, {x0, y1, z0}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{x0, y1, z1}, {x1, y1, z1}, {x1, y1, z0}, {x0, y1, z0}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		i0 := sub.addVertex(f.v[0][0], f.v[0][1], f.v[0][2], f.n[0], f.n[1], f.n[2], uvs[0][0], uvs[0][1])
		i1 := sub.addVertex(f.v[1][0], f.v[1][1], f.v[1][2], f.n[0], f.n[1], f.n[2], uvs[1][0], uvs[1][1])
		i2 := sub.addVertex(f.v[2][0], f.v[2][1], f.v[2][2], f.n[0], f.n[1], f.n[2], uvs[2][0], uvs[2][1])
		i3 := sub.addVertex(f.v[3][0], f.v[3][1], f.v[3][2], f.n[0], f.n[1], f.n[2], uvs[3][0], uvs[3][1])
		sub.addQuad(i0, i1, i2, i3)
	}
}

func mscrAddCylinder(sub *mscrSubmesh, p0, p1 [3]float64, r0, r1 float64, segs int, capped bool) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	uAxis, vAxis := mscrOrthoBasis(ax, ay, az)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := uAxis[0]*ca + vAxis[0]*sa
		ry := uAxis[1]*ca + vAxis[1]*sa
		rz := uAxis[2]*ca + vAxis[2]*sa
		nx, ny, nz := mscrNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		ring0[i] = sub.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, nx, ny, nz, u, 0)
		ring1[i] = sub.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if capped && r0 > 1e-6 {
		c0 := sub.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := uAxis[0]*ca + vAxis[0]*sa
			ry := uAxis[1]*ca + vAxis[1]*sa
			rz := uAxis[2]*ca + vAxis[2]*sa
			capRing[i] = sub.addVertex(p0[0]+rx*r0, p0[1]+ry*r0, p0[2]+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(c0, capRing[i+1], capRing[i])
		}
	}
	if capped && r1 > 1e-6 {
		c1 := sub.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := uAxis[0]*ca + vAxis[0]*sa
			ry := uAxis[1]*ca + vAxis[1]*sa
			rz := uAxis[2]*ca + vAxis[2]*sa
			capRing[i] = sub.addVertex(p1[0]+rx*r1, p1[1]+ry*r1, p1[2]+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(c1, capRing[i], capRing[i+1])
		}
	}
}

func mscrAddPolylineTube(sub *mscrSubmesh, pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mscrAddCylinder(sub, pts[i], pts[i+1], radius, radius, segs, i == 0 || i == len(pts)-2)
	}
}

func mscrAddFlagPennant(sub *mscrSubmesh, xStart, yBot, yTop, z0, length float64, cols int) {
	if cols < 2 {
		cols = 2
	}
	yMid := 0.5 * (yBot + yTop)
	halfH := 0.5 * (yTop - yBot)

	// Build front (+Z) and back (-Z) faces of a waving triangular pennant.
	for _, sign := range []float64{1, -1} {
		for i := 0; i < cols; i++ {
			u0 := float64(i) / float64(cols)
			u1 := float64(i+1) / float64(cols)
			x0 := xStart + u0*length
			x1 := xStart + u1*length
			h0 := halfH * (1.0 - u0)
			h1 := halfH * (1.0 - u1)
			w0 := 0.045 * math.Sin(u0*math.Pi*2.0) * u0
			w1 := 0.045 * math.Sin(u1*math.Pi*2.0) * u1

			if i < cols-1 {
				a := sub.addVertex(x0, yMid-h0, z0+w0, 0, 0, sign, u0, 0)
				b := sub.addVertex(x1, yMid-h1, z0+w1, 0, 0, sign, u1, 0)
				c := sub.addVertex(x1, yMid+h1, z0+w1, 0, 0, sign, u1, 1)
				d := sub.addVertex(x0, yMid+h0, z0+w0, 0, 0, sign, u0, 1)
				if sign > 0 {
					sub.addQuad(a, b, c, d)
				} else {
					sub.addQuad(a, d, c, b)
				}
			} else {
				// Final triangular tip.
				a := sub.addVertex(x0, yMid-h0, z0+w0, 0, 0, sign, u0, 0)
				b := sub.addVertex(x1, yMid, z0+w1, 0, 0, sign, u1, 0.5)
				d := sub.addVertex(x0, yMid+h0, z0+w0, 0, 0, sign, u0, 1)
				if sign > 0 {
					sub.addTri(a, b, d)
				} else {
					sub.addTri(a, d, b)
				}
			}
		}
	}
}

// mscrAddSoccerBall builds a 2-level subdivided icosahedron with classic black-and-white panels.
func mscrAddSoccerBall(whiteSub, darkSub *mscrSubmesh, cx, cy, cz, radius, yaw, pitch float64) {
	phi := (1.0 + math.Sqrt(5.0)) * 0.5
	icoVerts := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	for i := range icoVerts {
		nx, ny, nz := mscrNormalize3(icoVerts[i][0], icoVerts[i][1], icoVerts[i][2])
		icoVerts[i] = [3]float64{nx, ny, nz}
	}
	icoFaces := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}

	type tri struct{ a, b, c [3]float64 }
	tris := make([]tri, 0, len(icoFaces))
	for _, f := range icoFaces {
		tris = append(tris, tri{icoVerts[f[0]], icoVerts[f[1]], icoVerts[f[2]]})
	}
	// Subdivide twice -> 320 triangles.
	for lvl := 0; lvl < 2; lvl++ {
		next := make([]tri, 0, len(tris)*4)
		for _, t := range tris {
			ab := mscrMidUnit(t.a, t.b)
			bc := mscrMidUnit(t.b, t.c)
			ca := mscrMidUnit(t.c, t.a)
			next = append(next,
				tri{t.a, ab, ca},
				tri{t.b, bc, ab},
				tri{t.c, ca, bc},
				tri{ab, bc, ca},
			)
		}
		tris = next
	}

	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	cpitch, spitch := math.Cos(pitch), math.Sin(pitch)
	rot := func(v [3]float64) [3]float64 {
		// Pitch around X, then yaw around Y.
		y1 := v[1]*cpitch - v[2]*spitch
		z1 := v[1]*spitch + v[2]*cpitch
		x2 := v[0]*cyaw + z1*syaw
		z2 := -v[0]*syaw + z1*cyaw
		return [3]float64{x2, y1, z2}
	}

	// Faces closest to the 12 original icosahedron vertices form the dark pentagon panels.
	const pentagonCosThreshold = 0.87
	for _, t := range tris {
		mid := mscrMidUnit(t.a, mscrMidUnit(t.b, t.c))
		isDark := false
		for _, iv := range icoVerts {
			dot := mid[0]*iv[0] + mid[1]*iv[1] + mid[2]*iv[2]
			if dot >= pentagonCosThreshold {
				isDark = true
				break
			}
		}
		sub := whiteSub
		if isDark {
			sub = darkSub
		}
		ra, rb, rc := rot(t.a), rot(t.b), rot(t.c)
		ia := sub.addVertex(cx+ra[0]*radius, cy+ra[1]*radius, cz+ra[2]*radius, ra[0], ra[1], ra[2], 0.5+0.5*ra[0], 0.5+0.5*ra[1])
		ib := sub.addVertex(cx+rb[0]*radius, cy+rb[1]*radius, cz+rb[2]*radius, rb[0], rb[1], rb[2], 0.5+0.5*rb[0], 0.5+0.5*rb[1])
		ic := sub.addVertex(cx+rc[0]*radius, cy+rc[1]*radius, cz+rc[2]*radius, rc[0], rc[1], rc[2], 0.5+0.5*rc[0], 0.5+0.5*rc[1])
		sub.addTri(ia, ib, ic)
	}
}

func mscrMidUnit(a, b [3]float64) [3]float64 {
	nx, ny, nz := mscrNormalize3(a[0]+b[0], a[1]+b[1], a[2]+b[2])
	return [3]float64{nx, ny, nz}
}

func mscrOrthoBasis(ax, ay, az float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mscrNormalize3(
		up[1]*az-up[2]*ay,
		up[2]*ax-up[0]*az,
		up[0]*ay-up[1]*ax,
	)
	vx, vy, vz := mscrNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

func mscrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mscrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
		v[i] = math.Round(v[i]*1e6) / 1e6
	}
	return v
}

// mscrRNG is a deterministic xorshift64* generator.
type mscrRNG struct {
	state uint64
}

func mscrNewRNG(seed int64) *mscrRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mscrRNG{state: s}
}

func (r *mscrRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mscrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}
