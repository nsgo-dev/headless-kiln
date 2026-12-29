package meshla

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshlawnmowerCommand = &clikit.Command{
	Name:    "meshlawnmower",
	Summary: "Generate procedural lawnmower prop GLBs (push, riding, zeroturn, reel, robot, electric)",
	Define:  mlwmDefine,
}

const (
	mlwmPresetPush     = "push"
	mlwmPresetRiding   = "riding"
	mlwmPresetZeroTurn = "zeroturn"
	mlwmPresetReel     = "reel"
	mlwmPresetRobot    = "robot"
	mlwmPresetElectric = "electric"
)

type mlwmOptions struct {
	Preset string
	Scale  float64
	Bag    bool
	Color  string
	Seed   int64
}

type mlwmReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Bag       bool       `json:"bag"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mlwmResult struct {
	clikit.Result
	mlwmReport
}

func mlwmDefaultOptions() mlwmOptions {
	return mlwmOptions{
		Preset: mlwmPresetPush,
		Scale:  1.0,
		Bag:    true,
		Color:  "",
		Seed:   1,
	}
}

func mlwmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mlwmDefaultOptions()
	var (
		outPath string
		preset  string
		scale   float64
		bag     bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "lawnmower `style`: push, riding, zeroturn, reel, robot, or electric")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&bag, "bag", defaults.Bag, "include rear grass-catcher bag attachment")
	fs.StringVar(&color, "color", defaults.Color, "body paint `color`: red, green, yellow, orange, or blue (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for tire tread and fabric variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lawnmower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lawnmower needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case mlwmPresetPush, mlwmPresetRiding, mlwmPresetZeroTurn, mlwmPresetReel, mlwmPresetRobot, mlwmPresetElectric:
		default:
			return clikit.Usagef("-style must be push, riding, zeroturn, reel, robot, or electric, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > 100 {
			return clikit.Usagef("-scale must be finite and in (0, 100], got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "red", "green", "yellow", "orange", "blue":
		default:
			return clikit.Usagef("-color must be red, green, yellow, orange, or blue, got %q", color)
		}

		opts := mlwmOptions{
			Preset: preset,
			Scale:  scale,
			Bag:    bag,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mlwmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlwmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshlawnmower"},
			mlwmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, bag=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Bag, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlwmWriteGLB(outPath string, opts mlwmOptions) (mlwmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mlwmReport{}, errors.New("gen mesh lawnmower: output path is required")
	}
	built, rep, err := mlwmBuildScene(opts)
	if err != nil {
		return mlwmReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mlwmReport{}, fmt.Errorf("gen mesh lawnmower: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mlwmReport{}, fmt.Errorf("gen mesh lawnmower: mkdir: %w", err)
	}
	if err := mlwmWriteFileAtomic(outPath, glbBytes); err != nil {
		return mlwmReport{}, fmt.Errorf("gen mesh lawnmower: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mlwmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mlwm-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}

// --- Material palette and scene assembly ---

type mlwmSlot struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
	sub       *mlwmSubmesh
}

type mlwmBuilder struct {
	body   *mlwmSubmesh
	black  *mlwmSubmesh
	tire   *mlwmSubmesh
	chrome *mlwmSubmesh
	bag    *mlwmSubmesh
	accent *mlwmSubmesh
	light  *mlwmSubmesh
	rng    *rand.Rand
}

func mlwmNewBuilder(seed int64) *mlwmBuilder {
	return &mlwmBuilder{
		body:   &mlwmSubmesh{},
		black:  &mlwmSubmesh{},
		tire:   &mlwmSubmesh{},
		chrome: &mlwmSubmesh{},
		bag:    &mlwmSubmesh{},
		accent: &mlwmSubmesh{},
		light:  &mlwmSubmesh{},
		rng:    rand.New(rand.NewSource(seed*7919 + 104729)),
	}
}

func mlwmResolveColorName(preset, requested string) string {
	if requested != "" {
		return requested
	}
	switch preset {
	case mlwmPresetPush:
		return "red"
	case mlwmPresetRiding:
		return "green"
	case mlwmPresetZeroTurn:
		return "orange"
	case mlwmPresetReel:
		return "red"
	case mlwmPresetRobot:
		return "blue"
	case mlwmPresetElectric:
		return "green"
	default:
		return "red"
	}
}

func mlwmNamedRGB(name string) [3]float64 {
	switch name {
	case "red":
		return [3]float64{0.76, 0.13, 0.12}
	case "green":
		return [3]float64{0.11, 0.44, 0.18}
	case "yellow":
		return [3]float64{0.88, 0.68, 0.10}
	case "orange":
		return [3]float64{0.90, 0.36, 0.06}
	case "blue":
		return [3]float64{0.14, 0.36, 0.68}
	default:
		return [3]float64{0.76, 0.13, 0.12}
	}
}

func mlwmBuildScene(opts mlwmOptions) (*scenemodel.Built, mlwmReport, error) {
	b := mlwmNewBuilder(opts.Seed)
	colorName := mlwmResolveColorName(opts.Preset, opts.Color)
	bodyRGB := mlwmNamedRGB(colorName)

	// Preset-specific accent and emissive styling.
	accentRGB := [3]float64{0.85, 0.72, 0.16}
	accentRough := float32(0.45)
	accentMetal := float32(0.15)
	lightRGB := [3]float64{0.98, 0.94, 0.78}
	lightEmissive := math3d.Vec3{X: 0.9, Y: 0.85, Z: 0.6}

	switch opts.Preset {
	case mlwmPresetPush:
		accentRGB = [3]float64{0.85, 0.86, 0.88}
		accentRough = 0.42
		accentMetal = 0.30
		mlwmBuildPush(b, opts)
	case mlwmPresetRiding:
		accentRGB = [3]float64{0.92, 0.76, 0.10}
		accentRough = 0.36
		accentMetal = 0.25
		mlwmBuildRiding(b, opts)
	case mlwmPresetZeroTurn:
		accentRGB = [3]float64{0.94, 0.78, 0.12}
		accentRough = 0.38
		accentMetal = 0.25
		mlwmBuildZeroTurn(b, opts)
	case mlwmPresetReel:
		// Warm varnished wood for the rear roller and T-handle grip.
		accentRGB = [3]float64{0.62, 0.42, 0.23}
		accentRough = 0.62
		accentMetal = 0.02
		mlwmBuildReel(b, opts)
	case mlwmPresetRobot:
		accentRGB = [3]float64{0.34, 0.39, 0.44}
		accentRough = 0.32
		accentMetal = 0.45
		lightRGB = [3]float64{0.20, 0.95, 0.68}
		lightEmissive = math3d.Vec3{X: 0.18, Y: 0.95, Z: 0.65}
		mlwmBuildRobot(b, opts)
	case mlwmPresetElectric:
		// Translucent-look bright teal/green battery bay accent.
		accentRGB = [3]float64{0.14, 0.76, 0.56}
		accentRough = 0.22
		accentMetal = 0.08
		lightRGB = [3]float64{0.24, 0.96, 0.55}
		lightEmissive = math3d.Vec3{X: 0.20, Y: 0.92, Z: 0.48}
		mlwmBuildElectric(b, opts)
	default:
		return nil, mlwmReport{}, fmt.Errorf("gen mesh lawnmower: unsupported style %q", opts.Preset)
	}

	slots := []mlwmSlot{
		{name: "painted_body", color: bodyRGB, roughness: 0.34, metallic: 0.36, sub: b.body},
		{name: "matte_black", color: [3]float64{0.12, 0.13, 0.15}, roughness: 0.72, metallic: 0.14, sub: b.black},
		{name: "rubber_tire", color: [3]float64{0.08, 0.09, 0.10}, roughness: 0.88, metallic: 0.02, sub: b.tire},
		{name: "chrome_metal", color: [3]float64{0.82, 0.85, 0.89}, roughness: 0.20, metallic: 0.88, sub: b.chrome},
		{name: "fabric_bag", color: [3]float64{0.14, 0.15, 0.16}, roughness: 0.92, metallic: 0.0, sub: b.bag},
		{name: "accent_trim", color: accentRGB, roughness: accentRough, metallic: accentMetal, sub: b.accent},
		{name: "emissive_light", color: lightRGB, roughness: 0.18, metallic: 0.05, emissive: lightEmissive, sub: b.light},
	}

	// Apply uniform scale and ground cleanly on Y=0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for i := range sl.sub.positions {
			sl.sub.positions[i].X *= float32(opts.Scale)
			sl.sub.positions[i].Y *= float32(opts.Scale)
			sl.sub.positions[i].Z *= float32(opts.Scale)
			if float64(sl.sub.positions[i].Y) < minY {
				minY = float64(sl.sub.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.sub.positions {
				sl.sub.positions[i].Y += shift
			}
		}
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
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.WithArea(sl.sub.positions, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lawnmower")
	if err := root.AddChild(node); err != nil {
		return nil, mlwmReport{}, fmt.Errorf("gen mesh lawnmower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lawnmower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lawnmower",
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

	rep := mlwmReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Bag:       opts.Bag,
		Color:     colorName,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mlwmCleanVec3(bMin),
		BoundsMax: mlwmCleanVec3(bMax),
	}
	return built, rep, nil
}

// --- Preset 1: Classic gas push rotary mower ---

func mlwmBuildPush(b *mlwmBuilder, opts mlwmOptions) {
	frontR, rearR := 0.095, 0.125
	wheelW := 0.048
	trackHalf := 0.285
	frontZ, rearZ := 0.25, -0.22
	phase := b.rng.Float64() * 2 * math.Pi

	// 4 treaded wheels with hubcaps and axles.
	for _, sx := range []float64{-1, 1} {
		mlwmAddWheel(b.tire, b.accent, sx*trackHalf, frontR, frontZ, frontR, wheelW, 16, 12, phase)
		mlwmAddWheel(b.tire, b.accent, sx*trackHalf, rearR, rearZ, rearR, wheelW, 16, 14, phase+0.4)
		// Height adjuster levers.
		mlwmAddCylinder(b.chrome, mlwmV(sx*(trackHalf-0.03), frontR, frontZ), mlwmV(sx*(trackHalf-0.03), frontR+0.075, frontZ-0.03), 0.006, 0.006, 8, true, true)
		mlwmAddCylinder(b.chrome, mlwmV(sx*(trackHalf-0.03), rearR, rearZ), mlwmV(sx*(trackHalf-0.03), rearR+0.085, rearZ-0.03), 0.006, 0.006, 8, true, true)
	}
	mlwmAddCylinder(b.chrome, mlwmV(-trackHalf, frontR, frontZ), mlwmV(trackHalf, frontR, frontZ), 0.010, 0.010, 10, true, true)
	mlwmAddCylinder(b.chrome, mlwmV(-trackHalf, rearR, rearZ), mlwmV(trackHalf, rearR, rearZ), 0.011, 0.011, 10, true, true)

	// Stamped steel rotary deck (round main pan + flared front bumper + rear tunnel).
	deckY := 0.105
	mlwmAddCylinder(b.body, mlwmV(0, deckY, 0.02), mlwmV(0, deckY+0.115, 0.02), 0.265, 0.250, 24, true, true)
	mlwmAddBox(b.body, 0, deckY+0.055, 0.23, 0.40, 0.095, 0.14)
	mlwmAddBox(b.body, 0, deckY+0.065, -0.18, 0.36, 0.11, 0.18)
	// Black deck skirt lip and rear safety flap.
	mlwmAddBox(b.black, 0, deckY-0.015, -0.265, 0.35, 0.085, 0.012)

	// Side discharge chute on right (+X).
	chuteDir := mlwmUnit(mlwmV(0.85, -0.35, 0.10))
	mlwmAddOrientedBox(b.black, mlwmV(0.285, deckY+0.055, 0.04), chuteDir, mlwmV(0, 1, 0), 0.16, 0.075, 0.15)

	// Top OHV engine block, shroud dome, fuel tank, air filter, muffler, and recoil pull-start.
	engY := deckY + 0.115
	mlwmAddCylinder(b.black, mlwmV(0, engY, 0.02), mlwmV(0, engY+0.11, 0.02), 0.145, 0.135, 18, true, true)
	mlwmAddDome(b.body, 0, engY+0.105, 0.02, 0.142, 0.075, 0.142, 18, 8)
	// Recoil starter cap + chrome T-pull handle.
	mlwmAddCylinder(b.black, mlwmV(0, engY+0.165, 0.02), mlwmV(0, engY+0.195, 0.02), 0.068, 0.058, 14, true, true)
	mlwmAddCylinder(b.chrome, mlwmV(-0.045, engY+0.205, -0.05), mlwmV(0.045, engY+0.205, -0.05), 0.010, 0.010, 10, true, true)
	// Air filter box on left (-X) and chrome exhaust muffler on front-right (+X, +Z).
	mlwmAddBox(b.black, -0.135, engY+0.075, -0.01, 0.085, 0.075, 0.11)
	mlwmAddBox(b.chrome, 0.135, engY+0.070, 0.07, 0.075, 0.065, 0.095)
	// Fuel cap.
	mlwmAddCylinder(b.black, mlwmV(0.06, engY+0.15, 0.12), mlwmV(0.06, engY+0.18, 0.12), 0.022, 0.022, 10, true, true)

	// Angled tubular steel handlebar + bail lever + padded foam grip.
	mlwmAddPushHandle(b, 0.21, deckY+0.09, -0.23, 0.21, 0.96, -0.84)

	// Detachable rear woven fabric grass-catcher bag.
	if opts.Bag {
		mlwmAddGrassBag(b.bag, b.chrome, 0, deckY+0.22, -0.52, 0.34, 0.28, 0.46, 0.03, opts.Seed)
	}
}

func mlwmAddPushHandle(b *mlwmBuilder, halfW, y0, z0, topHalfW, y1, z1 float64) {
	// Lower bracket stubs + main side tubes.
	for _, sx := range []float64{-1, 1} {
		p0 := mlwmV(sx*halfW, y0, z0)
		pMid := mlwmV(sx*(halfW+0.01), (y0+y1)*0.52, (z0+z1)*0.48)
		p1 := mlwmV(sx*topHalfW, y1, z1)
		mlwmAddCylinder(b.black, p0, pMid, 0.013, 0.013, 10, true, true)
		mlwmAddCylinder(b.black, pMid, p1, 0.012, 0.012, 10, true, true)
		// Folding wing-knob joint at mid-height.
		mlwmAddCylinder(b.chrome, mlwmAdd(pMid, mlwmV(-sx*0.022, 0, 0)), mlwmAdd(pMid, mlwmV(sx*0.022, 0, 0)), 0.016, 0.016, 10, true, true)
	}
	// Crossbar grip (rubber foam).
	mlwmAddCylinder(b.tire, mlwmV(-topHalfW, y1, z1), mlwmV(topHalfW, y1, z1), 0.016, 0.016, 12, true, true)
	// Operator presence bail lever (chrome) slightly forward/above grip.
	bailY := y1 + 0.055
	bailZ := z1 + 0.045
	mlwmAddCylinder(b.chrome, mlwmV(-topHalfW+0.015, y1-0.06, z1+0.05), mlwmV(-topHalfW+0.02, bailY, bailZ), 0.006, 0.006, 8, true, true)
	mlwmAddCylinder(b.chrome, mlwmV(topHalfW-0.015, y1-0.06, z1+0.05), mlwmV(topHalfW-0.02, bailY, bailZ), 0.006, 0.006, 8, true, true)
	mlwmAddCylinder(b.chrome, mlwmV(-topHalfW+0.02, bailY, bailZ), mlwmV(topHalfW-0.02, bailY, bailZ), 0.006, 0.006, 8, true, true)
}

// --- Preset 2: Riding garden lawn tractor ---

func mlwmBuildRiding(b *mlwmBuilder, opts mlwmOptions) {
	frontR, rearR := 0.18, 0.27
	frontW, rearW := 0.11, 0.19
	frontTrack, rearTrack := 0.44, 0.46
	frontZ, rearZ := 0.54, -0.44
	phase := b.rng.Float64() * 2 * math.Pi

	// Oversized rear turf tires and front steering tires with painted yellow/accent rims.
	for _, sx := range []float64{-1, 1} {
		mlwmAddWheel(b.tire, b.accent, sx*frontTrack, frontR, frontZ, frontR, frontW, 18, 14, phase)
		mlwmAddWheel(b.tire, b.accent, sx*rearTrack, rearR, rearZ, rearR, rearW, 20, 18, phase+0.3)
	}
	mlwmAddCylinder(b.black, mlwmV(-frontTrack, frontR, frontZ), mlwmV(frontTrack, frontR, frontZ), 0.022, 0.022, 10, true, true)
	mlwmAddCylinder(b.black, mlwmV(-rearTrack, rearR, rearZ), mlwmV(rearTrack, rearR, rearZ), 0.028, 0.028, 10, true, true)

	// Main steel chassis rails and floorboard footrests.
	mlwmAddBox(b.black, 0, 0.30, 0.06, 0.44, 0.10, 1.18)
	mlwmAddBox(b.black, 0, 0.33, -0.02, 0.68, 0.04, 0.42)

	// Under-belly rotary mower deck slung between axles + right discharge chute.
	mlwmAddBox(b.body, 0, 0.16, 0.06, 0.96, 0.11, 0.56)
	mlwmAddCylinder(b.black, mlwmV(-0.24, 0.22, 0.06), mlwmV(-0.24, 0.26, 0.06), 0.12, 0.12, 14, true, true)
	mlwmAddCylinder(b.black, mlwmV(0.24, 0.22, 0.06), mlwmV(0.24, 0.26, 0.06), 0.12, 0.12, 14, true, true)
	mlwmAddOrientedBox(b.black, mlwmV(0.56, 0.14, 0.06), mlwmUnit(mlwmV(0.9, -0.35, 0)), mlwmV(0, 1, 0), 0.22, 0.09, 0.26)

	// Tractor engine hood, front grille, chrome bumper, and twin headlights.
	mlwmAddBox(b.body, 0, 0.58, 0.42, 0.48, 0.34, 0.64)
	mlwmAddDome(b.body, 0, 0.74, 0.42, 0.235, 0.065, 0.31, 16, 6)
	// Front grille slats.
	mlwmAddBox(b.black, 0, 0.57, 0.745, 0.42, 0.26, 0.025)
	for i := 0; i < 5; i++ {
		gy := 0.48 + float64(i)*0.045
		mlwmAddBox(b.accent, 0, gy, 0.76, 0.38, 0.014, 0.012)
	}
	// Headlights.
	for _, sx := range []float64{-1, 1} {
		mlwmAddCylinder(b.light, mlwmV(sx*0.14, 0.66, 0.74), mlwmV(sx*0.14, 0.66, 0.77), 0.042, 0.038, 12, true, true)
	}
	// Front bumper bar.
	mlwmAddBox(b.black, 0, 0.34, 0.76, 0.54, 0.06, 0.05)

	// Rear fenders over large rear tires.
	mlwmAddBox(b.body, 0, 0.56, -0.44, 0.84, 0.06, 0.48)
	mlwmAddBox(b.body, -0.36, 0.44, -0.22, 0.14, 0.24, 0.08)
	mlwmAddBox(b.body, 0.36, 0.44, -0.22, 0.14, 0.24, 0.08)

	// Dashboard, steering column, and spoked steering wheel.
	mlwmAddBox(b.black, 0, 0.66, 0.12, 0.44, 0.20, 0.14)
	steerBase := mlwmV(0, 0.68, 0.12)
	steerTop := mlwmV(0, 0.90, -0.05)
	mlwmAddCylinder(b.chrome, steerBase, steerTop, 0.018, 0.016, 10, true, true)
	mlwmAddSteeringWheel(b.tire, b.black, steerTop, mlwmUnit(mlwmSub(steerTop, steerBase)), 0.165, 18)

	// Cushioned high-back seat on springs.
	mlwmAddBox(b.black, 0, 0.65, -0.40, 0.42, 0.10, 0.40)
	mlwmAddOrientedBox(b.black, mlwmV(0, 0.86, -0.57), mlwmV(1, 0, 0), mlwmUnit(mlwmV(0, 0.96, -0.28)), 0.42, 0.38, 0.09)
	mlwmAddBox(b.accent, 0, 0.66, -0.40, 0.36, 0.09, 0.34)

	// Optional rear twin-bin grass bagger attachment.
	if opts.Bag {
		mlwmAddCylinder(b.black, mlwmV(0.45, 0.20, 0.06), mlwmV(0.28, 0.66, -0.78), 0.065, 0.065, 12, true, true)
		mlwmAddGrassBag(b.bag, b.black, -0.18, 0.58, -0.92, 0.32, 0.36, 0.44, 0.025, opts.Seed)
		mlwmAddGrassBag(b.bag, b.black, 0.18, 0.58, -0.92, 0.32, 0.36, 0.44, 0.025, opts.Seed+17)
		mlwmAddBox(b.black, 0, 0.78, -0.92, 0.72, 0.06, 0.48)
	}
}

// --- Preset 3: Commercial zero-turn mower ---

func mlwmBuildZeroTurn(b *mlwmBuilder, opts mlwmOptions) {
	frontR, rearR := 0.14, 0.29
	frontW, rearW := 0.09, 0.22
	frontTrack, rearTrack := 0.46, 0.54
	frontZ, rearZ := 0.74, -0.34
	phase := b.rng.Float64() * 2 * math.Pi

	// Front swivel caster wheels + yoke forks.
	for _, sx := range []float64{-1, 1} {
		mlwmAddWheel(b.tire, b.chrome, sx*frontTrack, frontR, frontZ, frontR, frontW, 16, 10, phase)
		mlwmAddBox(b.black, sx*frontTrack, frontR+0.13, frontZ, 0.08, 0.10, 0.08)
		mlwmAddCylinder(b.chrome, mlwmV(sx*frontTrack, frontR+0.18, frontZ), mlwmV(sx*frontTrack, frontR+0.26, frontZ), 0.022, 0.022, 10, true, true)
		// Oversized rear commercial drive wheels.
		mlwmAddWheel(b.tire, b.accent, sx*rearTrack, rearR, rearZ, rearR, rearW, 20, 20, phase+0.5)
	}

	// Tubular frame + footpan.
	mlwmAddBox(b.body, 0, 0.36, 0.18, 0.56, 0.09, 1.18)
	mlwmAddBox(b.black, 0, 0.40, 0.56, 0.48, 0.04, 0.38)

	// Wide commercial front-slung heavy steel mower deck.
	mlwmAddBox(b.body, 0, 0.17, 0.26, 1.24, 0.12, 0.58)
	for _, sx := range []float64{-0.38, 0, 0.38} {
		mlwmAddCylinder(b.black, mlwmV(sx, 0.23, 0.26), mlwmV(sx, 0.27, 0.26), 0.12, 0.12, 14, true, true)
	}
	// Side rubber discharge flap on +X.
	mlwmAddOrientedBox(b.black, mlwmV(0.70, 0.15, 0.26), mlwmUnit(mlwmV(0.88, -0.38, 0)), mlwmV(0, 1, 0), 0.24, 0.09, 0.30)

	// Rear V-twin commercial engine bay + twin chrome exhaust mufflers.
	mlwmAddBox(b.body, 0, 0.54, -0.58, 0.62, 0.30, 0.44)
	mlwmAddBox(b.black, 0, 0.72, -0.58, 0.46, 0.14, 0.34)
	mlwmAddCylinder(b.chrome, mlwmV(-0.24, 0.68, -0.78), mlwmV(-0.24, 0.54, -0.84), 0.036, 0.036, 12, true, true)
	mlwmAddCylinder(b.chrome, mlwmV(0.24, 0.68, -0.78), mlwmV(0.24, 0.54, -0.84), 0.036, 0.036, 12, true, true)

	// High-back suspension seat with armrests.
	mlwmAddBox(b.black, 0, 0.60, -0.14, 0.46, 0.12, 0.44)
	mlwmAddOrientedBox(b.black, mlwmV(0, 0.85, -0.32), mlwmV(1, 0, 0), mlwmUnit(mlwmV(0, 0.96, -0.26)), 0.44, 0.44, 0.10)
	for _, sx := range []float64{-1, 1} {
		mlwmAddBox(b.black, sx*0.26, 0.72, -0.14, 0.06, 0.05, 0.30)
	}

	// Dual lap control levers (signature zero-turn twin sticks).
	for _, sx := range []float64{-1, 1} {
		base := mlwmV(sx*0.32, 0.46, 0.06)
		mid := mlwmV(sx*0.30, 0.78, 0.08)
		tip := mlwmV(sx*0.07, 0.80, 0.08)
		mlwmAddCylinder(b.chrome, base, mid, 0.012, 0.012, 10, true, true)
		mlwmAddCylinder(b.tire, mid, tip, 0.016, 0.016, 10, true, true)
	}

	// Tall roll-over protection system (ROPS) bar behind the seat.
	ropsX := 0.34
	ropsZ := -0.42
	mlwmAddBox(b.black, -ropsX, 0.94, ropsZ, 0.048, 0.96, 0.048)
	mlwmAddBox(b.black, ropsX, 0.94, ropsZ, 0.048, 0.96, 0.048)
	mlwmAddBox(b.black, 0, 1.42, ropsZ, ropsX*2+0.048, 0.052, 0.052)

	// Optional rear commercial grass-catcher bin.
	if opts.Bag {
		mlwmAddGrassBag(b.bag, b.chrome, 0, 0.56, -1.04, 0.54, 0.42, 0.46, 0.03, opts.Seed)
	}
}

// --- Preset 4: Vintage manual push reel mower ---

func mlwmBuildReel(b *mlwmBuilder, opts mlwmOptions) {
	wheelR := 0.125
	wheelW := 0.044
	trackHalf := 0.255
	phase := b.rng.Float64() * 2 * math.Pi

	// Two treaded cast-iron/rubber side wheels.
	for _, sx := range []float64{-1, 1} {
		mlwmAddWheel(b.tire, b.body, sx*trackHalf, wheelR, 0, wheelR, wheelW, 18, 16, phase)
		// Cast side plates supporting reel axle and rear roller.
		mlwmAddBox(b.body, sx*(trackHalf-0.035), wheelR-0.01, -0.05, 0.020, 0.13, 0.26)
	}

	// Central reel shaft + 3 spider hubs + 5 helical spiral cutting blades.
	reelHalfW := trackHalf - 0.052
	mlwmAddCylinder(b.chrome, mlwmV(-reelHalfW, wheelR, 0), mlwmV(reelHalfW, wheelR, 0), 0.014, 0.014, 12, true, true)
	for _, sx := range []float64{-0.16, 0, 0.16} {
		mlwmAddCylinder(b.body, mlwmV(sx-0.008, wheelR, 0), mlwmV(sx+0.008, wheelR, 0), 0.072, 0.072, 12, true, true)
	}
	for i := 0; i < 5; i++ {
		ang0 := float64(i) * (2 * math.Pi / 5.0)
		mlwmAddHelicalBlade(b.chrome, 0, wheelR, 0, 0.076, reelHalfW*2, math.Pi*0.65, 0.018, ang0, 14)
	}
	// Stationary bottom bedknife bar.
	mlwmAddBox(b.black, 0, 0.038, -0.025, reelHalfW*2, 0.012, 0.045)

	// Rear wooden roller bar.
	rollerY := 0.042
	rollerZ := -0.155
	mlwmAddCylinder(b.accent, mlwmV(-reelHalfW, rollerY, rollerZ), mlwmV(reelHalfW, rollerY, rollerZ), 0.034, 0.034, 14, true, true)
	mlwmAddCylinder(b.chrome, mlwmV(-trackHalf+0.02, rollerY, rollerZ), mlwmV(trackHalf-0.02, rollerY, rollerZ), 0.009, 0.009, 10, true, true)

	// Vintage Y-yoke steel arms joining a long wooden T-handle shaft.
	join := mlwmV(0, 0.38, -0.34)
	for _, sx := range []float64{-1, 1} {
		mlwmAddCylinder(b.black, mlwmV(sx*(trackHalf-0.04), wheelR+0.02, -0.03), join, 0.011, 0.011, 10, true, true)
	}
	top := mlwmV(0, 1.02, -0.96)
	mlwmAddCylinder(b.accent, join, top, 0.016, 0.015, 12, true, true)
	// Wooden T-handle crossbar.
	mlwmAddCylinder(b.accent, mlwmV(-0.18, top.y, top.z), mlwmV(0.18, top.y, top.z), 0.017, 0.017, 12, true, true)
	// Metal T-collar ferrule.
	mlwmAddCylinder(b.chrome, mlwmV(0, top.y-0.045, top.z+0.045), top, 0.020, 0.020, 10, true, true)

	// Optional trailing canvas grass catcher basket.
	if opts.Bag {
		mlwmAddGrassBag(b.bag, b.chrome, 0, 0.14, -0.38, 0.38, 0.18, 0.34, 0.02, opts.Seed)
	}
}

// --- Preset 5: Autonomous robotic lawnmower + charging dock ---

func mlwmBuildRobot(b *mlwmBuilder, opts mlwmOptions) {
	// Ground charging dock base plate & upright charging tower at +Z.
	mlwmAddBox(b.black, 0, 0.016, 0.08, 0.56, 0.032, 0.78)
	// Sloped front entry ramp of dock.
	mlwmAddOrientedBox(b.black, mlwmV(0, 0.012, -0.34), mlwmV(1, 0, 0), mlwmUnit(mlwmV(0, 0.98, 0.18)), 0.54, 0.022, 0.10)
	// Upright charging tower with overhang roof and chrome contact prongs.
	mlwmAddBox(b.black, 0, 0.14, 0.42, 0.34, 0.24, 0.12)
	mlwmAddBox(b.accent, 0, 0.255, 0.34, 0.36, 0.028, 0.26)
	// Green LED charging indicator bar on dock tower.
	mlwmAddBox(b.light, 0, 0.21, 0.358, 0.16, 0.016, 0.016)
	for _, sx := range []float64{-0.06, 0.06} {
		mlwmAddCylinder(b.chrome, mlwmV(sx, 0.11, 0.36), mlwmV(sx, 0.11, 0.29), 0.008, 0.007, 8, true, true)
	}

	// Robotic mower body resting on dock plate (y base = 0.032).
	baseY := 0.032
	rearR := 0.092
	frontR := 0.042
	phase := b.rng.Float64() * 2 * math.Pi

	// Rear treaded drive wheels + front dual casters.
	for _, sx := range []float64{-1, 1} {
		mlwmAddWheel(b.tire, b.accent, sx*0.21, baseY+rearR, -0.10, rearR, 0.048, 16, 14, phase)
		mlwmAddWheel(b.tire, b.chrome, sx*0.14, baseY+frontR, 0.17, frontR, 0.028, 12, 8, phase)
	}

	// Lower chassis pan & protective rubber bumper strip.
	mlwmAddBox(b.black, 0, baseY+0.075, 0.02, 0.38, 0.075, 0.50)
	mlwmAddBox(b.tire, 0, baseY+0.075, 0.275, 0.34, 0.052, 0.028)

	// Sleek aerodynamic low-profile outer shell dome.
	mlwmAddDome(b.body, 0, baseY+0.095, 0.02, 0.215, 0.135, 0.285, 22, 10)
	// Accent side trim & top keypad / emergency stop panel.
	mlwmAddBox(b.accent, 0, baseY+0.222, -0.02, 0.16, 0.022, 0.14)
	// Emissive LED status strip along nose and top.
	mlwmAddBox(b.light, 0, baseY+0.155, 0.235, 0.18, 0.016, 0.022)
	mlwmAddBox(b.light, 0, baseY+0.235, 0.04, 0.10, 0.010, 0.018)
	// Red/chrome stop button disc on top.
	mlwmAddCylinder(b.chrome, mlwmV(0, baseY+0.232, -0.05), mlwmV(0, baseY+0.244, -0.05), 0.028, 0.026, 12, true, true)
}

// --- Preset 6: Modern cordless electric battery push mower ---

func mlwmBuildElectric(b *mlwmBuilder, opts mlwmOptions) {
	frontR, rearR := 0.095, 0.120
	wheelW := 0.046
	trackHalf := 0.265
	frontZ, rearZ := 0.24, -0.21
	phase := b.rng.Float64() * 2 * math.Pi

	for _, sx := range []float64{-1, 1} {
		mlwmAddWheel(b.tire, b.accent, sx*trackHalf, frontR, frontZ, frontR, wheelW, 16, 12, phase)
		mlwmAddWheel(b.tire, b.accent, sx*trackHalf, rearR, rearZ, rearR, wheelW, 16, 14, phase+0.3)
	}
	mlwmAddCylinder(b.chrome, mlwmV(-trackHalf, frontR, frontZ), mlwmV(trackHalf, frontR, frontZ), 0.009, 0.009, 10, true, true)
	mlwmAddCylinder(b.chrome, mlwmV(-trackHalf, rearR, rearZ), mlwmV(trackHalf, rearR, rearZ), 0.010, 0.010, 10, true, true)

	// Sculpted polymer deck with modern angular front bumper & LED headlights.
	deckY := 0.10
	mlwmAddBox(b.body, 0, deckY+0.06, 0.02, 0.45, 0.11, 0.50)
	mlwmAddDome(b.body, 0, deckY+0.11, 0.02, 0.22, 0.06, 0.24, 18, 6)
	mlwmAddBox(b.black, 0, deckY+0.04, 0.28, 0.40, 0.07, 0.05)
	// Front LED headlight bar.
	mlwmAddBox(b.light, 0, deckY+0.075, 0.305, 0.24, 0.020, 0.014)

	// Top translucent green/teal battery bay lid + internal dark battery pack silhouette.
	mlwmAddBox(b.black, 0, deckY+0.18, 0.02, 0.24, 0.08, 0.28)
	mlwmAddDome(b.accent, 0, deckY+0.215, 0.02, 0.135, 0.065, 0.165, 16, 6)
	// Charge level LED indicator on battery bay.
	mlwmAddBox(b.light, 0, deckY+0.24, -0.11, 0.07, 0.014, 0.016)
	// Top carry handle arch.
	mlwmAddBox(b.black, 0, deckY+0.285, 0.02, 0.04, 0.025, 0.22)

	// Ergonomic telescoping folding handle with central control pod.
	mlwmAddPushHandle(b, 0.20, deckY+0.09, -0.22, 0.21, 0.98, -0.82)
	// Electric start button pod on crossbar.
	mlwmAddBox(b.black, 0, 0.98, -0.81, 0.11, 0.055, 0.065)
	mlwmAddBox(b.accent, 0, 1.01, -0.81, 0.05, 0.016, 0.03)

	// Detachable rear fabric grass-catcher bag.
	if opts.Bag {
		mlwmAddGrassBag(b.bag, b.black, 0, deckY+0.22, -0.50, 0.34, 0.27, 0.44, 0.022, opts.Seed)
	}
}

// --- Geometry primitives ---

type mlwmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mlwmSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mlwmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mlwmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mlwmSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mlwmVec3 struct {
	x, y, z float64
}

func mlwmV(x, y, z float64) mlwmVec3           { return mlwmVec3{x, y, z} }
func mlwmAdd(a, b mlwmVec3) mlwmVec3           { return mlwmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mlwmSub(a, b mlwmVec3) mlwmVec3           { return mlwmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mlwmScale(a mlwmVec3, s float64) mlwmVec3 { return mlwmVec3{a.x * s, a.y * s, a.z * s} }
func mlwmDot(a, b mlwmVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mlwmCross(a, b mlwmVec3) mlwmVec3 {
	return mlwmVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mlwmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mlwmUnit(a mlwmVec3) mlwmVec3 {
	nx, ny, nz := mlwmNormalize3(a.x, a.y, a.z)
	return mlwmVec3{nx, ny, nz}
}

func mlwmOrthoBasis(axis mlwmVec3) (mlwmVec3, mlwmVec3) {
	w := mlwmUnit(axis)
	ref := mlwmV(0, 1, 0)
	if math.Abs(mlwmDot(w, ref)) > 0.92 {
		ref = mlwmV(1, 0, 0)
	}
	u := mlwmUnit(mlwmCross(ref, w))
	v := mlwmUnit(mlwmCross(w, u))
	return u, v
}

func mlwmAddBox(sub *mlwmSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mlwmAddOrientedBox(sub, mlwmV(cx, cy, cz), mlwmV(1, 0, 0), mlwmV(0, 1, 0), sx, sy, sz)
}

func mlwmAddOrientedBox(sub *mlwmSubmesh, center, axisX, axisY mlwmVec3, sx, sy, sz float64) {
	ux := mlwmUnit(axisX)
	uz := mlwmUnit(mlwmCross(ux, axisY))
	uy := mlwmUnit(mlwmCross(uz, ux))
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	corner := func(dx, dy, dz float64) mlwmVec3 {
		return mlwmAdd(center, mlwmAdd(mlwmScale(ux, dx*hx), mlwmAdd(mlwmScale(uy, dy*hy), mlwmScale(uz, dz*hz))))
	}

	faces := []struct {
		n  mlwmVec3
		p0 mlwmVec3
		p1 mlwmVec3
		p2 mlwmVec3
		p3 mlwmVec3
	}{
		{ux, corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1)},
		{mlwmScale(ux, -1), corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1)},
		{uy, corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1)},
		{mlwmScale(uy, -1), corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1)},
		{uz, corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1)},
		{mlwmScale(uz, -1), corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1)},
	}
	for _, f := range faces {
		i0 := sub.addVertex(f.p0.x, f.p0.y, f.p0.z, f.n.x, f.n.y, f.n.z, 0, 0)
		i1 := sub.addVertex(f.p1.x, f.p1.y, f.p1.z, f.n.x, f.n.y, f.n.z, 1, 0)
		i2 := sub.addVertex(f.p2.x, f.p2.y, f.p2.z, f.n.x, f.n.y, f.n.z, 1, 1)
		i3 := sub.addVertex(f.p3.x, f.p3.y, f.p3.z, f.n.x, f.n.y, f.n.z, 0, 1)
		sub.addQuad(i0, i1, i2, i3)
	}
}

func mlwmAddCylinder(sub *mlwmSubmesh, p0, p1 mlwmVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	diff := mlwmSub(p1, p0)
	length := math.Sqrt(mlwmDot(diff, diff))
	if length < 1e-9 {
		return
	}
	w := mlwmScale(diff, 1.0/length)
	u, v := mlwmOrthoBasis(w)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mlwmAdd(mlwmScale(u, ca), mlwmScale(v, sa))
		n := mlwmUnit(mlwmAdd(radial, mlwmScale(w, slope)))
		v0 := mlwmAdd(p0, mlwmScale(radial, r0))
		v1 := mlwmAdd(p1, mlwmScale(radial, r1))
		ring0[i] = sub.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = sub.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := mlwmScale(w, -1)
		centerIdx := sub.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mlwmAdd(mlwmScale(u, ca), mlwmScale(v, sa))
			pt := mlwmAdd(p0, mlwmScale(radial, r0))
			capRing[i] = sub.addVertex(pt.x, pt.y, pt.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(centerIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := w
		centerIdx := sub.addVertex(p1.x, p1.y, p1.z, n1.x, n1.y, n1.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mlwmAdd(mlwmScale(u, ca), mlwmScale(v, sa))
			pt := mlwmAdd(p1, mlwmScale(radial, r1))
			capRing[i] = sub.addVertex(pt.x, pt.y, pt.z, n1.x, n1.y, n1.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(centerIdx, capRing[i], capRing[i+1])
		}
	}
}

func mlwmAddWheel(tireSub, rimSub *mlwmSubmesh, cx, cy, cz, radius, width float64, segs, lugCount int, lugPhase float64) {
	halfW := width * 0.5
	// Main tire body along X axis.
	mlwmAddCylinder(tireSub, mlwmV(cx-halfW, cy, cz), mlwmV(cx+halfW, cy, cz), radius, radius, segs, true, true)
	// Raised wheel rim / hubcap slightly proud of tire sidewalls.
	rimR := radius * 0.58
	mlwmAddCylinder(rimSub, mlwmV(cx-halfW-0.004, cy, cz), mlwmV(cx+halfW+0.004, cy, cz), rimR, rimR, segs, true, true)

	// Tread lugs around tire circumference.
	if lugCount > 0 {
		lugH := math.Min(radius*0.08, 0.012)
		lugArc := (2 * math.Pi * radius / float64(lugCount)) * 0.36
		for i := 0; i < lugCount; i++ {
			ang := lugPhase + float64(i)*2*math.Pi/float64(lugCount)
			ca, sa := math.Cos(ang), math.Sin(ang)
			ly := cy + ca*(radius+lugH*0.35)
			lz := cz + sa*(radius+lugH*0.35)
			radDir := mlwmV(0, ca, sa)
			mlwmAddOrientedBox(tireSub, mlwmV(cx, ly, lz), mlwmV(1, 0, 0), radDir, width*0.88, lugH, lugArc)
		}
	}
}

func mlwmAddDome(sub *mlwmSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 8 {
		segs = 8
	}
	if rings < 3 {
		rings = 3
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * (math.Pi * 0.5)
		cp, sp := math.Cos(phi), math.Sin(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*cp*ct
			py := cy + ry*sp
			pz := cz + rz*cp*st
			nx := (cp * ct) / math.Max(rx, 1e-6)
			ny := sp / math.Max(ry, 1e-6)
			nz := (cp * st) / math.Max(rz, 1e-6)
			grid[r][s] = sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sub.addQuad(grid[r][s], grid[r+1][s], grid[r+1][s+1], grid[r][s+1])
		}
	}
	// Bottom cap.
	centerIdx := sub.addVertex(cx, cy, cz, 0, -1, 0, 0.5, 0.5)
	capRing := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		theta := float64(s) / float64(segs) * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		capRing[s] = sub.addVertex(cx+rx*ct, cy, cz+rz*st, 0, -1, 0, 0.5+0.5*ct, 0.5+0.5*st)
	}
	for s := 0; s < segs; s++ {
		sub.addTri(centerIdx, capRing[s], capRing[s+1])
	}
}

func mlwmAddSteeringWheel(rimSub, spokeSub *mlwmSubmesh, center, axis mlwmVec3, radius float64, segs int) {
	u, v := mlwmOrthoBasis(axis)
	tubeR := radius * 0.11
	// Segmented ring built from short cylinders around circumference.
	pts := make([]mlwmVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2 * math.Pi / float64(segs)
		pts[i] = mlwmAdd(center, mlwmAdd(mlwmScale(u, math.Cos(ang)*radius), mlwmScale(v, math.Sin(ang)*radius)))
	}
	for i := 0; i < segs; i++ {
		mlwmAddCylinder(rimSub, pts[i], pts[(i+1)%segs], tubeR, tubeR, 8, true, true)
	}
	// Center hub + 3 spokes.
	hub0 := mlwmSub(center, mlwmScale(axis, 0.02))
	hub1 := mlwmAdd(center, mlwmScale(axis, 0.02))
	mlwmAddCylinder(spokeSub, hub0, hub1, radius*0.24, radius*0.20, 12, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2 * math.Pi / 3.0
		p := mlwmAdd(center, mlwmAdd(mlwmScale(u, math.Cos(ang)*radius), mlwmScale(v, math.Sin(ang)*radius)))
		mlwmAddCylinder(spokeSub, center, p, 0.011, 0.009, 8, true, true)
	}
}

func mlwmAddGrassBag(bagSub, frameSub *mlwmSubmesh, cx, cy, cz, width, height, length, sag float64, seed int64) {
	rng := rand.New(rand.NewSource(seed*3571 + 4219))
	// Tubular wire mouth frame at front (+Z end of bag).
	frontZ := cz + length*0.5
	hw, hh := width*0.5, height*0.5
	mlwmAddCylinder(frameSub, mlwmV(cx-hw, cy+hh, frontZ), mlwmV(cx+hw, cy+hh, frontZ), 0.007, 0.007, 8, true, true)
	mlwmAddCylinder(frameSub, mlwmV(cx-hw, cy-hh, frontZ), mlwmV(cx+hw, cy-hh, frontZ), 0.007, 0.007, 8, true, true)
	mlwmAddCylinder(frameSub, mlwmV(cx-hw, cy-hh, frontZ), mlwmV(cx-hw, cy+hh, frontZ), 0.007, 0.007, 8, true, true)
	mlwmAddCylinder(frameSub, mlwmV(cx+hw, cy-hh, frontZ), mlwmV(cx+hw, cy+hh, frontZ), 0.007, 0.007, 8, true, true)

	// Lofted organic fabric bag with slight taper, belly sag, and seeded cloth ripple.
	rings := 6
	segs := 14
	ringPts := make([][]mlwmVec3, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings) // 0 at mouth (+Z), 1 at tail (-Z)
		z := frontZ - t*length
		// Taper smoothly at the rear end.
		taper := 1.0 - 0.28*t*t
		if r == rings {
			taper = 0.62
		}
		sagY := -sag * math.Sin(t*math.Pi)
		ringPts[r] = make([]mlwmVec3, segs+1)
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Superellipse cross-section (squarish fabric bag).
			sx := math.Copysign(math.Pow(math.Abs(ca), 0.72), ca) * hw * taper
			sy := math.Copysign(math.Pow(math.Abs(sa), 0.72), sa) * hh * taper
			ripple := 0.0
			if r > 0 && r < rings {
				ripple = (rng.Float64() - 0.5) * 0.008
			}
			ringPts[r][s] = mlwmV(cx+sx*(1+ripple), cy+sy*(1+ripple)+sagY, z)
		}
	}

	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		grid[r] = make([]uint32, segs+1)
		t := float64(r) / float64(rings)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			p := ringPts[r][s]
			n := mlwmUnit(mlwmV(p.x-cx, p.y-cy, 0))
			grid[r][s] = bagSub.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, u, t)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			bagSub.addQuad(grid[r][s], grid[r+1][s], grid[r+1][s+1], grid[r][s+1])
		}
	}

	// Front and rear end caps.
	frontCenter := bagSub.addVertex(cx, cy, frontZ, 0, 0, 1, 0.5, 0.5)
	for s := 0; s < segs; s++ {
		p0, p1 := ringPts[0][s], ringPts[0][s+1]
		i0 := bagSub.addVertex(p0.x, p0.y, p0.z, 0, 0, 1, 0, 0)
		i1 := bagSub.addVertex(p1.x, p1.y, p1.z, 0, 0, 1, 1, 0)
		bagSub.addTri(frontCenter, i0, i1)
	}
	rearZ := frontZ - length
	rearCenter := bagSub.addVertex(cx, cy-sag*0.15, rearZ, 0, 0, -1, 0.5, 0.5)
	for s := 0; s < segs; s++ {
		p0, p1 := ringPts[rings][s], ringPts[rings][s+1]
		i0 := bagSub.addVertex(p0.x, p0.y, p0.z, 0, 0, -1, 0, 0)
		i1 := bagSub.addVertex(p1.x, p1.y, p1.z, 0, 0, -1, 1, 0)
		bagSub.addTri(rearCenter, i1, i0)
	}
}

func mlwmAddHelicalBlade(sub *mlwmSubmesh, cx, cy, cz, radius, width, twistRad, bladeWidth, ang0 float64, steps int) {
	if steps < 4 {
		steps = 4
	}
	rIn := radius - bladeWidth
	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		x0 := cx - width*0.5 + t0*width
		x1 := cx - width*0.5 + t1*width
		a0 := ang0 + t0*twistRad
		a1 := ang0 + t1*twistRad

		p0Out := mlwmV(x0, cy+math.Cos(a0)*radius, cz+math.Sin(a0)*radius)
		p0In := mlwmV(x0, cy+math.Cos(a0)*rIn, cz+math.Sin(a0)*rIn)
		p1Out := mlwmV(x1, cy+math.Cos(a1)*radius, cz+math.Sin(a1)*radius)
		p1In := mlwmV(x1, cy+math.Cos(a1)*rIn, cz+math.Sin(a1)*rIn)

		// Front and back faces of thin steel blade ribbon.
		n := mlwmUnit(mlwmCross(mlwmSub(p1Out, p0Out), mlwmSub(p0In, p0Out)))
		i0 := sub.addVertex(p0Out.x, p0Out.y, p0Out.z, n.x, n.y, n.z, t0, 1)
		i1 := sub.addVertex(p1Out.x, p1Out.y, p1Out.z, n.x, n.y, n.z, t1, 1)
		i2 := sub.addVertex(p1In.x, p1In.y, p1In.z, n.x, n.y, n.z, t1, 0)
		i3 := sub.addVertex(p0In.x, p0In.y, p0In.z, n.x, n.y, n.z, t0, 0)
		sub.addQuad(i0, i1, i2, i3)

		nb := mlwmScale(n, -1)
		j0 := sub.addVertex(p0Out.x, p0Out.y, p0Out.z, nb.x, nb.y, nb.z, t0, 1)
		j1 := sub.addVertex(p1Out.x, p1Out.y, p1Out.z, nb.x, nb.y, nb.z, t1, 1)
		j2 := sub.addVertex(p1In.x, p1In.y, p1In.z, nb.x, nb.y, nb.z, t1, 0)
		j3 := sub.addVertex(p0In.x, p0In.y, p0In.z, nb.x, nb.y, nb.z, t0, 0)
		sub.addQuad(j0, j3, j2, j1)
	}
}

func mlwmCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}
