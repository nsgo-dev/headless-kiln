package meshe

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshespressoCommand = &clikit.Command{
	Name:    "meshespresso",
	Summary: "Generate procedural espresso machine and cafe coffee station GLB props (commercial, vintage, barista, home, diner, scifi)",
	Define:  mespDefine,
}

const (
	mespDefaultPreset  = "commercial"
	mespDefaultScale   = 1.0
	mespDefaultGroups  = 2
	mespDefaultCups    = 4
	mespDefaultGrinder = false
	mespDefaultColor   = ""
	mespDefaultSeed    = int64(1)

	mespMinGroups = 1
	mespMaxGroups = 3
	mespMinCups   = 0
	mespMaxCups   = 8
)

const (
	mespMatChassis = iota
	mespMatChrome
	mespMatDripTray
	mespMatHandle
	mespMatGlass
	mespMatCoffee
	mespMatPorcelain
	mespMatGauge
	mespMatCount
)

type mespOptions struct {
	Preset    string
	Scale     float64
	Groups    int
	GroupsSet bool
	Cups      int
	Grinder   bool
	Color     string
	Seed      int64
}

type mespReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Groups    int        `json:"groups"`
	Cups      int        `json:"cups"`
	Grinder   bool       `json:"grinder"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mespResult struct {
	clikit.Result
	mespReport
}

func mespDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		groups  int
		cups    int
		grinder bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mespDefaultPreset, "espresso prop `style`: commercial, vintage, barista, home, diner, or scifi")
	fs.Float64Var(&scale, "scale", mespDefaultScale, "uniform prop `scale` multiplier (> 0)")
	fs.IntVar(&groups, "groups", mespDefaultGroups, "number of brew `groups` or warming stations (1..3)")
	fs.IntVar(&cups, "cups", mespDefaultCups, "number of stacked porcelain `cups` on warmer or counter (0..8)")
	fs.BoolVar(&grinder, "grinder", mespDefaultGrinder, "include adjacent bean-hopper burr grinder")
	fs.StringVar(&color, "color", mespDefaultColor, "chassis finish `color`: chrome, red, black, brass, or teal (empty uses style default)")
	fs.Int64Var(&seed, "seed", mespDefaultSeed, "deterministic PRNG `seed` for cup placement and bean pile variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh espresso takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh espresso needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "commercial", "vintage", "barista", "home", "diner", "scifi":
		default:
			return clikit.Usagef("-style must be commercial, vintage, barista, home, diner, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if groups < mespMinGroups || groups > mespMaxGroups {
			return clikit.Usagef("-groups must be in [%d, %d], got %d", mespMinGroups, mespMaxGroups, groups)
		}
		if cups < mespMinCups || cups > mespMaxCups {
			return clikit.Usagef("-cups must be in [%d, %d], got %d", mespMinCups, mespMaxCups, cups)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "chrome", "red", "black", "brass", "teal":
		default:
			return clikit.Usagef("-color must be chrome, red, black, brass, or teal, got %q", color)
		}

		groupsSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "groups" {
				groupsSet = true
			}
		})

		opts := mespOptions{
			Preset:    preset,
			Scale:     scale,
			Groups:    groups,
			GroupsSet: groupsSet,
			Cups:      cups,
			Grinder:   grinder,
			Color:     color,
			Seed:      seed,
		}

		rep, err := mespWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mespResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshespresso"},
			mespReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, groups=%d, cups=%d, grinder=%t, scale=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Groups, rep.Cups, rep.Grinder, rep.Scale, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mespResolvedConfig struct {
	preset  string
	scale   float64
	groups  int
	cups    int
	grinder bool
	color   string
	seed    int64
}

func mespResolveConfig(opts mespOptions) (mespResolvedConfig, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mespDefaultPreset
	}
	switch preset {
	case "commercial", "vintage", "barista", "home", "diner", "scifi":
	default:
		return mespResolvedConfig{}, fmt.Errorf("gen mesh espresso: invalid style %q", preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mespDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return mespResolvedConfig{}, fmt.Errorf("gen mesh espresso: scale must be finite and > 0, got %v", scale)
	}

	groups := opts.Groups
	if !opts.GroupsSet && preset == "home" {
		groups = 1
	}
	if groups < mespMinGroups || groups > mespMaxGroups {
		return mespResolvedConfig{}, fmt.Errorf("gen mesh espresso: groups must be in [%d, %d], got %d", mespMinGroups, mespMaxGroups, groups)
	}

	cups := opts.Cups
	if cups < mespMinCups || cups > mespMaxCups {
		return mespResolvedConfig{}, fmt.Errorf("gen mesh espresso: cups must be in [%d, %d], got %d", mespMinCups, mespMaxCups, cups)
	}

	color := strings.ToLower(strings.TrimSpace(opts.Color))
	if color == "" {
		switch preset {
		case "commercial":
			color = "red"
		case "vintage":
			color = "brass"
		case "barista":
			color = "red"
		case "home":
			color = "chrome"
		case "diner":
			color = "chrome"
		case "scifi":
			color = "black"
		}
	}
	switch color {
	case "chrome", "red", "black", "brass", "teal":
	default:
		return mespResolvedConfig{}, fmt.Errorf("gen mesh espresso: invalid color %q", color)
	}

	includeGrinder := opts.Grinder || preset == "barista"

	return mespResolvedConfig{
		preset:  preset,
		scale:   scale,
		groups:  groups,
		cups:    cups,
		grinder: includeGrinder,
		color:   color,
		seed:    opts.Seed,
	}, nil
}

type mespMatSlot struct {
	name      string
	color     [4]float32
	roughness float32
	metallic  float32
	emissive  [3]float32
	sub       mespSubmesh
}

func mespChassisFinish(color string) ([4]float32, float32, float32) {
	switch color {
	case "red":
		return [4]float32{0.58, 0.045, 0.045, 1.0}, 0.22, 0.18
	case "black":
		return [4]float32{0.032, 0.034, 0.038, 1.0}, 0.42, 0.25
	case "brass":
		return [4]float32{0.76, 0.54, 0.19, 1.0}, 0.24, 0.88
	case "teal":
		return [4]float32{0.035, 0.34, 0.36, 1.0}, 0.24, 0.16
	default: // chrome
		return [4]float32{0.78, 0.80, 0.82, 1.0}, 0.18, 0.90
	}
}

func mespBuildMaterials(cfg mespResolvedConfig) [mespMatCount]mespMatSlot {
	chassisCol, chassisRough, chassisMetal := mespChassisFinish(cfg.color)

	chromeCol := [4]float32{0.84, 0.86, 0.88, 1.0}
	chromeRough := float32(0.14)
	chromeMetal := float32(0.94)
	if cfg.preset == "vintage" {
		chromeCol = [4]float32{0.80, 0.56, 0.22, 1.0}
		chromeRough = 0.22
		chromeMetal = 0.90
	} else if cfg.preset == "scifi" {
		chromeCol = [4]float32{0.32, 0.34, 0.38, 1.0}
		chromeRough = 0.20
		chromeMetal = 0.92
	}

	dripCol := [4]float32{0.56, 0.58, 0.60, 1.0}
	if cfg.preset == "scifi" {
		dripCol = [4]float32{0.14, 0.15, 0.17, 1.0}
	}

	handleCol := [4]float32{0.13, 0.065, 0.035, 1.0}
	if cfg.preset == "diner" || cfg.preset == "scifi" {
		handleCol = [4]float32{0.04, 0.04, 0.045, 1.0}
	}

	gaugeCol := [4]float32{0.92, 0.90, 0.84, 1.0}
	gaugeEmissive := [3]float32{0, 0, 0}
	if cfg.preset == "scifi" {
		gaugeCol = [4]float32{0.98, 0.54, 0.08, 1.0}
		gaugeEmissive = [3]float32{1.8, 0.82, 0.12}
	} else if cfg.preset == "diner" {
		gaugeCol = [4]float32{0.96, 0.44, 0.08, 1.0}
		gaugeEmissive = [3]float32{1.1, 0.42, 0.08}
	}

	return [mespMatCount]mespMatSlot{
		mespMatChassis: {
			name:      "chassis_" + cfg.color,
			color:     chassisCol,
			roughness: chassisRough,
			metallic:  chassisMetal,
		},
		mespMatChrome: {
			name:      "polished_chrome",
			color:     chromeCol,
			roughness: chromeRough,
			metallic:  chromeMetal,
		},
		mespMatDripTray: {
			name:      "drip_tray_steel",
			color:     dripCol,
			roughness: 0.30,
			metallic:  0.84,
		},
		mespMatHandle: {
			name:      "handle_walnut",
			color:     handleCol,
			roughness: 0.46,
			metallic:  0.02,
		},
		mespMatGlass: {
			name:      "glass_hopper",
			color:     [4]float32{0.72, 0.78, 0.80, 1.0},
			roughness: 0.08,
			metallic:  0.05,
		},
		mespMatCoffee: {
			name:      "coffee_beans",
			color:     [4]float32{0.075, 0.042, 0.024, 1.0},
			roughness: 0.62,
			metallic:  0.0,
		},
		mespMatPorcelain: {
			name:      "porcelain_cup",
			color:     [4]float32{0.94, 0.93, 0.90, 1.0},
			roughness: 0.14,
			metallic:  0.0,
		},
		mespMatGauge: {
			name:      "gauge_dial",
			color:     gaugeCol,
			roughness: 0.24,
			metallic:  0.05,
			emissive:  gaugeEmissive,
		},
	}
}

func mespBuild(opts mespOptions) (*scenemodel.Built, mespReport, error) {
	cfg, err := mespResolveConfig(opts)
	if err != nil {
		return nil, mespReport{}, err
	}

	rng := mespNewRNG(cfg.seed)
	slots := mespBuildMaterials(cfg)

	var grinderX float64
	switch cfg.preset {
	case "commercial":
		w := mespBuildCommercialMachine(&slots, cfg, rng, 0)
		grinderX = w*0.5 + 0.17
	case "vintage":
		r := mespBuildVintageTower(&slots, cfg, rng, 0)
		grinderX = r + 0.20
	case "barista":
		w := mespBuildCommercialMachine(&slots, cfg, rng, -0.14)
		grinderX = -0.14 + w*0.5 + 0.17
		mespBuildBaristaAccessories(&slots, rng, -0.14-w*0.5-0.16, grinderX+0.18)
	case "home":
		w := mespBuildHomeMachine(&slots, cfg, rng, 0)
		grinderX = w*0.5 + 0.14
	case "diner":
		w := mespBuildDinerBrewer(&slots, cfg, rng, 0)
		grinderX = w*0.5 + 0.16
	case "scifi":
		w := mespBuildScifiDispenser(&slots, cfg, rng, 0)
		grinderX = w*0.5 + 0.17
	}

	if cfg.grinder {
		mespBuildBurrGrinder(&slots, rng, grinderX, 0.02)
	}

	// Ground all geometry cleanly on y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for i := range slots {
		for _, v := range slots[i].sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	for i := range slots {
		pos := slots[i].sub.positions
		for j := range pos {
			pos[j].X = float32(float64(pos[j].X) * cfg.scale)
			pos[j].Y = float32((float64(pos[j].Y) - minY) * cfg.scale)
			pos[j].Z = float32(float64(pos[j].Z) * cfg.scale)
		}
	}

	var parts []scenemodel.Part
	var matNames []string
	for i := range slots {
		sl := &slots[i]
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:        sl.name,
				DoubleSided: sl.name == "porcelain_cup", // seen from both sides
				BaseColor:   math3d.Vec4{X: sl.color[0], Y: sl.color[1], Z: sl.color[2], W: sl.color[3]},
				Roughness:   sl.roughness,
				Metallic:    sl.metallic,
				Emissive:    math3d.Vec3{X: sl.emissive[0], Y: sl.emissive[1], Z: sl.emissive[2]},
			},
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "espresso_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mespReport{}, fmt.Errorf("gen mesh espresso: build scene graph: %w", err)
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

	rep := mespReport{
		Preset:    cfg.preset,
		Scale:     cfg.scale,
		Groups:    cfg.groups,
		Cups:      cfg.cups,
		Grinder:   cfg.grinder,
		Color:     cfg.color,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mespCleanVec3(bMin),
		BoundsMax: mespCleanVec3(bMax),
	}
	return built, rep, nil
}

func mespWriteGLB(outPath string, opts mespOptions) (mespReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mespReport{}, errors.New("gen mesh espresso: output path is required")
	}

	built, rep, err := mespBuild(opts)
	if err != nil {
		return mespReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mespReport{}, fmt.Errorf("gen mesh espresso: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mespReport{}, fmt.Errorf("gen mesh espresso: mkdir: %w", err)
	}
	if err := mespWriteFileAtomic(outPath, glbBytes); err != nil {
		return mespReport{}, fmt.Errorf("gen mesh espresso: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mespBuildCommercialMachine builds a classic Italian 1..3 group commercial cafe
// espresso machine centered at X=cx, grounded at Y=0. Returns total chassis width.
func mespBuildCommercialMachine(slots *[mespMatCount]mespMatSlot, cfg mespResolvedConfig, rng *mespRNG, cx float64) float64 {
	width := 0.36 + 0.19*float64(cfg.groups)
	depth := 0.52
	footH := 0.035
	baseH := 0.085
	bodyH := 0.44
	topY := footH + bodyH

	// Four leveling feet (rubber pad + chrome stem).
	footOffsets := [][2]float64{
		{-width * 0.44, -depth * 0.40},
		{width * 0.44, -depth * 0.40},
		{-width * 0.44, depth * 0.36},
		{width * 0.44, depth * 0.36},
	}
	for _, fo := range footOffsets {
		slots[mespMatHandle].sub.addCylinder(cx+fo[0], 0, fo[1], 0.022, 0.020, 0.012, 12, true, true)
		slots[mespMatChrome].sub.addCylinder(cx+fo[0], 0.012, fo[1], 0.014, 0.016, footH-0.012, 12, true, true)
	}

	// Lower structural plinth.
	slots[mespMatDripTray].sub.addBox(cx, footH+baseH*0.5, -0.02, width*0.96, baseH, depth*0.92)

	// Main rear boiler cabinet and colored sculpted side panels.
	rearDepth := depth * 0.62
	rearZ := -depth*0.5 + rearDepth*0.5
	slots[mespMatChrome].sub.addBox(cx, footH+bodyH*0.5, rearZ, width*0.92, bodyH, rearDepth)

	// Left and right painted/colored side wings with beveled profile.
	wingW := 0.042
	for _, side := range []float64{-1, 1} {
		wx := cx + side*(width*0.5-wingW*0.5)
		slots[mespMatChassis].sub.addBevelBox(wx, footH+bodyH*0.5, -0.01, wingW, bodyH, depth*0.96, 0.008)
		// Rear painted badge panel strip.
		slots[mespMatChassis].sub.addBox(cx, footH+bodyH*0.56, -depth*0.5-0.004, width*0.94, bodyH*0.76, 0.012)
	}

	// Recessed stainless backsplash behind brew area.
	backZ := rearZ + rearDepth*0.5
	slots[mespMatChrome].sub.addBox(cx, footH+baseH+0.13, backZ+0.005, width*0.88, 0.25, 0.012)

	// Front stepped drip tray basin + perforated stainless grate slats.
	trayDepth := 0.17
	trayZ := backZ + trayDepth*0.5
	trayY := footH + baseH
	slots[mespMatChrome].sub.addBox(cx, footH+baseH*0.5, trayZ, width*0.90, baseH, trayDepth)
	slots[mespMatDripTray].sub.addBox(cx, trayY+0.006, trayZ, width*0.86, 0.010, trayDepth-0.018)

	// Individual grate bars across the drip tray for silhouette detail.
	slatCount := 10 + cfg.groups*4
	slatSpan := width * 0.82
	for i := 0; i < slatCount; i++ {
		t := float64(i) / float64(slatCount-1)
		sx := cx - slatSpan*0.5 + t*slatSpan
		slots[mespMatChrome].sub.addBox(sx, trayY+0.013, trayZ, 0.006, 0.004, trayDepth-0.026)
	}

	// Upper front overhanging fascia & slanted control brow.
	browZ := backZ + 0.085
	browY := topY - 0.068
	slots[mespMatChassis].sub.addBevelBox(cx, browY, browZ-0.015, width*0.92, 0.13, 0.17, 0.010)
	slots[mespMatChrome].sub.addRotatedBox(
		mespVec3{cx, browY + 0.012, browZ + 0.072},
		mespVec3{width * 0.86, 0.105, 0.014},
		-0.22, 0, 0,
	)

	// Dual boiler / pump pressure gauges on front fascia.
	gaugeOffsets := []float64{-width * 0.30, width * 0.30}
	if cfg.groups == 1 {
		gaugeOffsets = []float64{width * 0.24}
	}
	for _, gx := range gaugeOffsets {
		mespAddPressureGauge(slots, cx+gx, browY+0.018, browZ+0.080, 0.028, rng)
	}

	// Brew group heads + locked portafilters + control button clusters.
	groupSpan := float64(cfg.groups-1) * 0.19
	for g := 0; g < cfg.groups; g++ {
		gx := cx - groupSpan*0.5 + float64(g)*0.19
		groupY := browY - 0.072
		groupZ := browZ + 0.028

		// Group head collar and bell housing.
		slots[mespMatChrome].sub.addCylinder(gx, groupY-0.032, groupZ, 0.040, 0.044, 0.042, 16, true, true)
		slots[mespMatChrome].sub.addCylinder(gx, groupY-0.048, groupZ, 0.035, 0.038, 0.018, 16, true, true)

		// Locked portafilter (basket + dual spouts + ergonomic walnut handle).
		mespAddPortafilter(slots, gx, groupY-0.052, groupZ, (rng.float64()-0.5)*0.12)

		// 5-button volumetric shot pad on brow above each group.
		for b := -2; b <= 2; b++ {
			bx := gx + float64(b)*0.016
			slots[mespMatGauge].sub.addBox(bx, browY+0.030, browZ+0.082, 0.010, 0.010, 0.008)
		}
	}

	// Twin articulated stainless steel steam wands + rotary steam knobs.
	for _, side := range []float64{-1, 1} {
		wx := cx + side*(width*0.39)
		knobY := topY - 0.036
		knobZ := browZ + 0.068

		// Rotary steam valve knob.
		slots[mespMatChrome].sub.addCylinder(wx, knobY-0.012, knobZ, 0.012, 0.012, 0.018, 12, true, true)
		slots[mespMatHandle].sub.addRotatedBox(
			mespVec3{wx, knobY + 0.002, knobZ + 0.020},
			mespVec3{0.034, 0.030, 0.028},
			-0.25, 0, 0,
		)

		// Articulated curved steam wand sweeping down toward drip tray.
		wandPts := []mespVec3{
			{wx, browY - 0.055, browZ + 0.022},
			{wx + side*0.024, browY - 0.095, browZ + 0.052},
			{wx + side*0.030, browY - 0.165, browZ + 0.062},
			{wx + side*0.018, browY - 0.220, browZ + 0.048},
		}
		wandRadii := []float64{0.006, 0.0055, 0.005, 0.007}
		slots[mespMatChrome].sub.addTube(wandPts, wandRadii, 10, true, true)
		// Heat-resistant rubber grip sleeve mid-wand.
		slots[mespMatHandle].sub.addTube(
			[]mespVec3{wandPts[1], mespLerp3(wandPts[1], wandPts[2], 0.55)},
			[]float64{0.009, 0.009}, 10, true, true,
		)
	}

	// Top cup-warmer perforated deck + 3-sided chrome guard rail.
	slots[mespMatDripTray].sub.addBox(cx, topY+0.004, -0.02, width*0.86, 0.008, depth*0.82)
	mespAddCupWarmerRail(slots, cx, topY+0.008, -0.02, width*0.86, depth*0.80, 0.052)

	// Stacked porcelain espresso cups on the top warmer deck.
	if cfg.cups > 0 {
		mespPlaceWarmingCups(slots, cx, topY+0.008, -0.04, width*0.72, depth*0.56, cfg.cups, rng)
	}

	return width
}

// mespBuildVintageTower builds a 1950s ornate vertical hammered-brass & copper
// Italian lever espresso dome tower topped with a finial sphere/crest and pull levers.
func mespBuildVintageTower(slots *[mespMatCount]mespMatSlot, cfg mespResolvedConfig, rng *mespRNG, cx float64) float64 {
	baseR := 0.21 + 0.02*float64(cfg.groups)
	boilerR := 0.145
	baseH := 0.075
	colH := 0.34
	domeY := baseH + colH

	// Stepped circular brass pedestal base grounded at Y=0.
	pedestalProfile := [][2]float64{
		{baseR, 0.0},
		{baseR, 0.018},
		{baseR * 0.92, 0.026},
		{baseR * 0.88, 0.056},
		{boilerR * 1.12, baseH},
	}
	slots[mespMatChassis].sub.addLathe(cx, 0, 0, pedestalProfile, 24)

	// Wrap-around front curved drip tray & perforated grate.
	slots[mespMatChrome].sub.addCylinder(cx, 0.004, 0.085, baseR*0.74, baseR*0.76, 0.044, 20, true, true)
	slots[mespMatDripTray].sub.addCylinder(cx, 0.048, 0.085, baseR*0.70, baseR*0.70, 0.008, 20, true, true)

	// Vertical hammered-brass cylindrical boiler column with turned decorative bands.
	slots[mespMatChassis].sub.addCylinder(cx, baseH, 0, boilerR, boilerR*0.97, colH, 24, true, true)
	for _, bandFrac := range []float64{0.06, 0.48, 0.92} {
		slots[mespMatChrome].sub.addTorus(cx, baseH+colH*bandFrac, 0, boilerR*1.01, 0.009, 24, 10, 1)
	}

	// Ornate stepped cupola dome crown.
	domeProfile := [][2]float64{
		{boilerR * 1.06, 0.0},
		{boilerR * 1.08, 0.016},
		{boilerR * 0.96, 0.026},
		{boilerR * 0.86, 0.065},
		{boilerR * 0.64, 0.115},
		{boilerR * 0.34, 0.148},
		{0.024, 0.165},
		{0.032, 0.182},
		{0.014, 0.205},
		{0.001, 0.215},
	}
	slots[mespMatChassis].sub.addLathe(cx, domeY, 0, domeProfile, 24)

	// Finial sphere and stylized winged eagle crest atop the dome.
	finialY := domeY + 0.232
	slots[mespMatChrome].sub.addSphere(cx, finialY, 0, 0.028, 0.028, 0.028, 16, 12)
	// Stylized swept wings flanking the finial.
	for _, side := range []float64{-1, 1} {
		slots[mespMatChrome].sub.addRotatedBox(
			mespVec3{cx + side*0.042, finialY + 0.012, 0},
			mespVec3{0.064, 0.016, 0.010},
			0, 0, side*0.36,
		)
		slots[mespMatChrome].sub.addRotatedBox(
			mespVec3{cx + side*0.072, finialY + 0.026, 0},
			mespVec3{0.038, 0.012, 0.008},
			0, 0, side*0.58,
		)
	}
	slots[mespMatChrome].sub.addCylinder(cx, finialY+0.024, 0, 0.012, 0.003, 0.045, 12, true, true)

	// Radial front group heads, portafilters, and tall curved spring-lever arms.
	for g := 0; g < cfg.groups; g++ {
		angle := 0.0
		if cfg.groups == 2 {
			angle = (float64(g)*2.0 - 1.0) * 0.42
		} else if cfg.groups == 3 {
			angle = float64(g-1) * 0.54
		}
		dirX := math.Sin(angle)
		dirZ := math.Cos(angle)
		gx := cx + dirX*(boilerR+0.055)
		gz := dirZ * (boilerR + 0.055)
		gy := baseH + 0.165

		// Horizontal brass group neck + cylindrical brew chamber.
		slots[mespMatChrome].sub.addTube(
			[]mespVec3{{cx + dirX*(boilerR*0.85), gy + 0.02, dirZ * (boilerR * 0.85)}, {gx, gy + 0.02, gz}},
			[]float64{0.028, 0.030}, 12, true, true,
		)
		slots[mespMatChrome].sub.addCylinder(gx, gy-0.025, gz, 0.036, 0.040, 0.090, 16, true, true)

		// Locked portafilter oriented radially outward.
		mespAddPortafilterOriented(slots, gx, gy-0.030, gz, angle)

		// Tall arched pull lever rising from top of the group piston with turned walnut ball grip.
		leverPts := []mespVec3{
			{gx, gy + 0.062, gz},
			{gx + dirX*0.025, gy + 0.155, gz + dirZ*0.025},
			{gx + dirX*0.085, gy + 0.255, gz + dirZ*0.085},
			{gx + dirX*0.140, gy + 0.315, gz + dirZ*0.140},
		}
		slots[mespMatChrome].sub.addTube(leverPts, []float64{0.009, 0.008, 0.007, 0.007}, 10, true, true)
		end := leverPts[len(leverPts)-1]
		slots[mespMatHandle].sub.addSphere(end.x, end.y, end.z, 0.020, 0.024, 0.020, 12, 10)
	}

	// Side brass steam wand + decorative spoked steam valve wheel.
	wandStart := mespVec3{cx + boilerR + 0.01, baseH + colH*0.72, 0.02}
	slots[mespMatChrome].sub.addTube(
		[]mespVec3{
			wandStart,
			{wandStart.x + 0.05, wandStart.y - 0.06, 0.04},
			{wandStart.x + 0.06, wandStart.y - 0.16, 0.05},
			{wandStart.x + 0.04, wandStart.y - 0.22, 0.04},
		},
		[]float64{0.006, 0.0055, 0.005, 0.007}, 10, true, true,
	)
	slots[mespMatHandle].sub.addTorus(wandStart.x+0.015, wandStart.y+0.025, 0.02, 0.024, 0.005, 14, 8, 0)

	// Classic side-mounted brass boiler pressure gauge.
	mespAddPressureGauge(slots, cx-boilerR-0.032, baseH+colH*0.66, 0.06, 0.032, rng)

	// Optional porcelain espresso cups arranged neatly beside the pedestal.
	for i := 0; i < cfg.cups; i++ {
		ang := -math.Pi*0.72 - float64(i%4)*0.34
		rCup := baseR + 0.085
		cupX := cx + math.Cos(ang)*rCup
		cupZ := math.Sin(ang) * rCup
		stackLevel := i / 4
		mespAddEspressoCup(slots, cupX, float64(stackLevel)*0.056, cupZ, 1.0, rng.float64()*math.Pi*2, stackLevel == 0)
	}

	return baseR
}

// mespBuildBaristaAccessories adds a knock box, milk frothing pitcher, tamper,
// and serving cup to complete the barista cafe station.
func mespBuildBaristaAccessories(slots *[mespMatCount]mespMatSlot, rng *mespRNG, leftX, rightX float64) {
	// Stainless & walnut knock box with dark rubber knock bar on the left.
	kbW, kbH, kbD := 0.15, 0.11, 0.16
	slots[mespMatHandle].sub.addBevelBox(leftX, kbH*0.5, 0.08, kbW, kbH, kbD, 0.006)
	slots[mespMatDripTray].sub.addBox(leftX, kbH*0.56, 0.08, kbW-0.018, kbH*0.82, kbD-0.018)
	// Espresso puck grounds inside knock box.
	slots[mespMatCoffee].sub.addCylinder(leftX, 0.015, 0.08, 0.048, 0.036, 0.030, 12, true, true)
	// Rubber knock bar across top opening.
	slots[mespMatHandle].sub.addTube(
		[]mespVec3{{leftX - kbW*0.44, kbH - 0.016, 0.08}, {leftX + kbW*0.44, kbH - 0.016, 0.08}},
		[]float64{0.010, 0.010}, 10, true, true,
	)

	// Stainless steel milk frothing pitcher next to the knock box.
	pitcherX := leftX
	pitcherZ := -0.09
	pitcherProfile := [][2]float64{
		{0.044, 0.0},
		{0.046, 0.015},
		{0.042, 0.065},
		{0.036, 0.115},
		{0.039, 0.125},
		{0.034, 0.125},
		{0.036, 0.020},
		{0.0, 0.018},
	}
	slots[mespMatChrome].sub.addLathe(pitcherX, 0, pitcherZ, pitcherProfile, 18)
	// Pitcher pouring spout & C-handle.
	slots[mespMatChrome].sub.addTube(
		[]mespVec3{
			{pitcherX + 0.036, 0.112, pitcherZ},
			{pitcherX + 0.064, 0.095, pitcherZ},
			{pitcherX + 0.062, 0.045, pitcherZ},
			{pitcherX + 0.043, 0.030, pitcherZ},
		},
		[]float64{0.005, 0.005, 0.005, 0.005}, 8, true, true,
	)

	// Espresso tamper resting beside the grinder on the right.
	tamperX := rightX
	tamperZ := 0.14
	slots[mespMatChrome].sub.addCylinder(tamperX, 0, tamperZ, 0.029, 0.029, 0.014, 16, true, true)
	slots[mespMatHandle].sub.addLathe(tamperX, 0.014, tamperZ, [][2]float64{
		{0.012, 0.0},
		{0.011, 0.025},
		{0.019, 0.058},
		{0.016, 0.074},
		{0.0, 0.078},
	}, 14)

	// Extra serving espresso cup on saucer in front of tamper.
	mespAddEspressoCup(slots, rightX-0.02, 0, -0.02, 1.0, rng.float64()*math.Pi*2, true)
}

// mespBuildHomeMachine builds a compact countertop brushed-steel espresso maker.
func mespBuildHomeMachine(slots *[mespMatCount]mespMatSlot, cfg mespResolvedConfig, rng *mespRNG, cx float64) float64 {
	width := 0.14 + 0.14*float64(cfg.groups)
	depth := 0.30
	height := 0.33

	// Compact rubber feet.
	for _, sx := range []float64{-width * 0.40, width * 0.40} {
		for _, sz := range []float64{-depth * 0.38, depth * 0.36} {
			slots[mespMatHandle].sub.addCylinder(cx+sx, 0, sz, 0.014, 0.014, 0.012, 10, true, true)
		}
	}

	// Main brushed-steel/colored body + rear tinted water reservoir.
	slots[mespMatChassis].sub.addBevelBox(cx, 0.012+height*0.5, -0.03, width, height, depth*0.64, 0.010)
	slots[mespMatGlass].sub.addBevelBox(cx, 0.03+height*0.44, -depth*0.38, width*0.86, height*0.82, 0.075, 0.006)
	slots[mespMatChassis].sub.addBox(cx, 0.012+height-0.012, -depth*0.38, width*0.90, 0.016, 0.084)

	// Front drip tray & stainless grate.
	trayZ := depth*0.5 - 0.055
	slots[mespMatChassis].sub.addBox(cx, 0.012+0.024, trayZ, width*0.94, 0.048, 0.12)
	slots[mespMatDripTray].sub.addBox(cx, 0.012+0.050, trayZ, width*0.86, 0.008, 0.105)

	// Overhanging front brew head canopy.
	canopyY := 0.012 + height - 0.055
	canopyZ := trayZ - 0.01
	slots[mespMatChassis].sub.addBevelBox(cx, canopyY, canopyZ-0.02, width*0.94, 0.105, 0.12, 0.008)

	// Centered pressure gauge.
	mespAddPressureGauge(slots, cx, canopyY+0.004, canopyZ+0.044, 0.024, rng)

	// Brew group(s) + locked portafilter(s).
	span := float64(cfg.groups-1) * 0.13
	for g := 0; g < cfg.groups; g++ {
		gx := cx - span*0.5 + float64(g)*0.13
		slots[mespMatChrome].sub.addCylinder(gx, canopyY-0.076, canopyZ, 0.032, 0.036, 0.030, 14, true, true)
		mespAddPortafilter(slots, gx, canopyY-0.078, canopyZ, (rng.float64()-0.5)*0.10)
	}

	// Compact side steam wand and rotary dial on the right.
	wx := cx + width*0.40
	slots[mespMatChrome].sub.addTube(
		[]mespVec3{
			{wx, canopyY - 0.048, canopyZ},
			{wx + 0.022, canopyY - 0.095, canopyZ + 0.020},
			{wx + 0.016, canopyY - 0.165, canopyZ + 0.015},
		},
		[]float64{0.005, 0.0045, 0.006}, 10, true, true,
	)
	slots[mespMatChrome].sub.addCylinder(cx+width*0.52, canopyY, -0.02, 0.018, 0.018, 0.022, 12, true, true)

	// Ceramic mug sitting on the drip tray grate.
	mespAddEspressoCup(slots, cx, 0.012+0.054, trayZ+0.01, 1.25, rng.float64()*math.Pi*2, false)

	// Optional warming cups on top deck.
	if cfg.cups > 0 {
		mespPlaceWarmingCups(slots, cx, 0.012+height, -0.04, width*0.76, depth*0.48, cfg.cups, rng)
	}

	return width
}

// mespBuildDinerBrewer builds a retro American diner multi-carafe glass drip
// coffee brewer station with warming plates.
func mespBuildDinerBrewer(slots *[mespMatCount]mespMatSlot, cfg mespResolvedConfig, rng *mespRNG, cx float64) float64 {
	stationW := 0.21
	width := float64(cfg.groups) * stationW
	if width < 0.24 {
		width = 0.24
	}
	depth := 0.38
	baseH := 0.065
	towerH := 0.42

	// Brushed stainless base deck with rubber feet.
	for _, sx := range []float64{-width * 0.44, width * 0.44} {
		for _, sz := range []float64{-depth * 0.42, depth * 0.42} {
			slots[mespMatHandle].sub.addCylinder(cx+sx, 0, sz, 0.015, 0.015, 0.012, 10, true, true)
		}
	}
	slots[mespMatChassis].sub.addBevelBox(cx, 0.012+baseH*0.5, 0, width, baseH, depth, 0.006)

	// Rear stainless water boiler tower + top overhang hood.
	towerW := 0.22
	towerZ := -depth*0.5 + 0.09
	slots[mespMatChassis].sub.addBevelBox(cx, 0.012+baseH+towerH*0.5, towerZ, towerW, towerH, 0.17, 0.008)
	hoodY := 0.012 + baseH + towerH - 0.045
	slots[mespMatChassis].sub.addBevelBox(cx, hoodY, 0.02, towerW*1.02, 0.090, depth*0.92, 0.008)

	// Black plastic brew basket funnel under the hood.
	slots[mespMatHandle].sub.addCylinder(cx, hoodY-0.115, 0.075, 0.036, 0.068, 0.072, 16, true, true)
	slots[mespMatHandle].sub.addBox(cx, hoodY-0.078, 0.155, 0.026, 0.022, 0.050)

	// Illuminated amber power rocker switches on front fascia.
	for i := 0; i < cfg.groups+1; i++ {
		sx := cx - 0.06 + float64(i)*0.038
		slots[mespMatGauge].sub.addBox(sx, hoodY+0.005, depth*0.48+0.004, 0.018, 0.024, 0.008)
	}

	// Lower warming plates + glass coffee carafes (1..3 based on groups).
	span := float64(cfg.groups-1) * stationW
	for g := 0; g < cfg.groups; g++ {
		px := cx - span*0.5 + float64(g)*stationW
		pz := 0.075
		// Circular burner warming plate.
		slots[mespMatHandle].sub.addCylinder(px, 0.012+baseH, pz, 0.074, 0.072, 0.010, 18, true, true)
		slots[mespMatChrome].sub.addTorus(px, 0.012+baseH+0.006, pz, 0.074, 0.004, 18, 8, 1)
		// Glass coffee carafe filled with dark coffee.
		mespAddGlassCarafe(slots, px, 0.012+baseH+0.010, pz, 0.65+rng.float64()*0.25)
	}

	// Top secondary warming plate with extra carafe.
	topPlateY := hoodY + 0.045
	slots[mespMatHandle].sub.addCylinder(cx, topPlateY, 0.04, 0.072, 0.070, 0.010, 18, true, true)
	mespAddGlassCarafe(slots, cx, topPlateY+0.010, 0.04, 0.45+rng.float64()*0.30)

	// Optional diner mugs arranged alongside the base.
	for i := 0; i < cfg.cups; i++ {
		col := i % 2
		row := (i / 2) % 2
		stack := i / 4
		mx := cx - width*0.5 - 0.075 - float64(col)*0.090
		mz := -0.05 + float64(row)*0.11
		mespAddEspressoCup(slots, mx, float64(stack)*0.064, mz, 1.15, rng.float64()*math.Pi*2, false)
	}

	return width
}

// mespBuildScifiDispenser builds a sleek matte-black & glowing-amber minimalist
// automated pod/synthesizer cafe dispenser.
func mespBuildScifiDispenser(slots *[mespMatCount]mespMatSlot, cfg mespResolvedConfig, rng *mespRNG, cx float64) float64 {
	width := 0.28 + 0.14*float64(cfg.groups)
	depth := 0.40
	height := 0.48

	// Floating chamfered base plinth with recessed glowing amber trim ring.
	slots[mespMatDripTray].sub.addBevelBox(cx, 0.016, 0, width*0.92, 0.032, depth*0.92, 0.006)
	slots[mespMatGauge].sub.addBox(cx, 0.035, 0.01, width*0.94, 0.006, depth*0.94)

	// Monolithic matte-black rear chassis tower.
	rearD := depth * 0.56
	rearZ := -depth*0.5 + rearD*0.5
	slots[mespMatChassis].sub.addBevelBox(cx, 0.038+height*0.5, rearZ, width, height, rearD, 0.014)

	// Sculpted side fins framing the illuminated dispensing alcove.
	for _, side := range []float64{-1, 1} {
		fx := cx + side*(width*0.5-0.022)
		slots[mespMatChassis].sub.addBevelBox(fx, 0.038+height*0.5, 0.02, 0.044, height, depth*0.94, 0.010)
		// Vertical glowing amber alcove light strips.
		slots[mespMatGauge].sub.addBox(cx+side*(width*0.5-0.046), 0.22, 0.04, 0.006, 0.26, 0.012)
	}

	// Floating cantilevered upper canopy & slanted glass touch console.
	canopyY := 0.038 + height - 0.058
	slots[mespMatChassis].sub.addBevelBox(cx, canopyY, 0.03, width*0.98, 0.115, depth*0.94, 0.012)
	slots[mespMatGlass].sub.addRotatedBox(
		mespVec3{cx, canopyY + 0.010, depth*0.48 + 0.008},
		mespVec3{width * 0.80, 0.072, 0.010},
		-0.28, 0, 0,
	)
	// Glowing amber holographic status bars & circular synthesizer emitter ring.
	slots[mespMatGauge].sub.addRotatedBox(
		mespVec3{cx, canopyY + 0.014, depth*0.48 + 0.015},
		mespVec3{width * 0.56, 0.010, 0.004},
		-0.28, 0, 0,
	)
	slots[mespMatGauge].sub.addTorus(cx, canopyY-0.056, 0.08, 0.032, 0.004, 20, 8, 1)

	// Flush slotted titanium drip grate in the alcove floor.
	slots[mespMatDripTray].sub.addBox(cx, 0.048, 0.08, width*0.84, 0.016, 0.18)
	for i := 0; i < 8+cfg.groups*3; i++ {
		t := float64(i) / float64(7+cfg.groups*3)
		sx := cx - width*0.38 + t*width*0.76
		slots[mespMatChrome].sub.addBox(sx, 0.058, 0.08, 0.005, 0.004, 0.16)
	}

	// Retractable precision chrome dispensing nozzles (1..3).
	span := float64(cfg.groups-1) * 0.14
	for g := 0; g < cfg.groups; g++ {
		nx := cx - span*0.5 + float64(g)*0.14
		slots[mespMatChrome].sub.addCylinder(nx, canopyY-0.095, 0.08, 0.022, 0.028, 0.042, 16, true, true)
		slots[mespMatChrome].sub.addCylinder(nx-0.009, canopyY-0.125, 0.08, 0.004, 0.005, 0.032, 10, true, true)
		slots[mespMatChrome].sub.addCylinder(nx+0.009, canopyY-0.125, 0.08, 0.004, 0.005, 0.032, 10, true, true)
		// Minimalist cup positioned under the dispensing nozzle.
		mespAddMinimalCup(slots, nx, 0.060, 0.08)
	}

	// Optional additional minimalist cups arranged on the top warming deck.
	if cfg.cups > 0 {
		mespPlaceWarmingCups(slots, cx, 0.038+height, -0.02, width*0.74, depth*0.50, cfg.cups, rng)
	}

	return width
}

// -----------------------------------------------------------------------------
// Shared component builders
// -----------------------------------------------------------------------------

// mespBuildBurrGrinder builds a commercial conical burr coffee grinder with
// cast housing, doser chute, clear tinted glass hopper, and dark roasted beans.
func mespBuildBurrGrinder(slots *[mespMatCount]mespMatSlot, rng *mespRNG, cx, cz float64) {
	// Rubber feet + cast base plinth.
	slots[mespMatHandle].sub.addBevelBox(cx, 0.014, cz, 0.17, 0.028, 0.24, 0.005)
	slots[mespMatChassis].sub.addBevelBox(cx, 0.042, cz, 0.16, 0.036, 0.22, 0.006)

	// Cylindrical motor column.
	slots[mespMatChassis].sub.addCylinder(cx, 0.060, cz-0.02, 0.068, 0.064, 0.22, 18, true, true)

	// Front grounds doser chute & portafilter support fork.
	slots[mespMatChrome].sub.addCylinder(cx, 0.135, cz+0.065, 0.042, 0.046, 0.11, 16, true, true)
	slots[mespMatHandle].sub.addCylinder(cx, 0.245, cz+0.065, 0.048, 0.046, 0.012, 16, true, true)
	slots[mespMatChrome].sub.addBox(cx-0.022, 0.105, cz+0.088, 0.008, 0.008, 0.055)
	slots[mespMatChrome].sub.addBox(cx+0.022, 0.105, cz+0.088, 0.008, 0.008, 0.055)

	// Micro-adjustment burr collar ring.
	slots[mespMatChrome].sub.addCylinder(cx, 0.280, cz-0.02, 0.062, 0.058, 0.026, 18, true, true)
	slots[mespMatHandle].sub.addTorus(cx, 0.293, cz-0.02, 0.060, 0.007, 18, 8, 1)

	// Flared clear glass bean hopper (lathe profile).
	hopperY := 0.306
	hopperProfile := [][2]float64{
		{0.036, 0.0},
		{0.044, 0.035},
		{0.082, 0.125},
		{0.094, 0.205},
		{0.090, 0.208},
		{0.078, 0.128},
		{0.034, 0.020},
	}
	slots[mespMatGlass].sub.addLathe(cx, hopperY, cz-0.02, hopperProfile, 20)

	// Dark roasted coffee beans mound inside the glass hopper.
	beanH := 0.135 + (rng.float64()-0.5)*0.018
	slots[mespMatCoffee].sub.addCylinder(cx, hopperY+0.015, cz-0.02, 0.036, 0.078, beanH, 16, true, true)
	// Subtle individual coffee bean cluster bumps on top of the mound.
	for i := 0; i < 12; i++ {
		ang := float64(i)*0.5236 + rng.float64()*0.3
		rad := 0.015 + rng.float64()*0.052
		bx := cx + math.Cos(ang)*rad
		bz := cz - 0.02 + math.Sin(ang)*rad
		slots[mespMatCoffee].sub.addSphere(bx, hopperY+0.015+beanH, bz, 0.012, 0.007, 0.009, 8, 6)
	}

	// Dark hopper lid with center grip knob.
	slots[mespMatHandle].sub.addCylinder(cx, hopperY+0.206, cz-0.02, 0.096, 0.092, 0.014, 20, true, true)
	slots[mespMatHandle].sub.addCylinder(cx, hopperY+0.220, cz-0.02, 0.018, 0.022, 0.016, 12, true, true)
}

func mespAddPortafilter(slots *[mespMatCount]mespMatSlot, cx, y, cz, yaw float64) {
	mespAddPortafilterOriented(slots, cx, y, cz, yaw)
}

func mespAddPortafilterOriented(slots *[mespMatCount]mespMatSlot, cx, y, cz, yaw float64) {
	// Chrome filter basket + bottom spout manifold.
	slots[mespMatChrome].sub.addCylinder(cx, y-0.034, cz, 0.032, 0.036, 0.034, 16, true, true)
	slots[mespMatChrome].sub.addCylinder(cx, y-0.048, cz, 0.010, 0.014, 0.016, 10, true, true)

	// Dual curved espresso spouts.
	dirX := math.Sin(yaw)
	dirZ := math.Cos(yaw)
	rightX := dirZ
	rightZ := -dirX
	for _, s := range []float64{-1, 1} {
		slots[mespMatChrome].sub.addTube(
			[]mespVec3{
				{cx, y - 0.044, cz},
				{cx + rightX*s*0.016, y - 0.050, cz + rightZ*s*0.016},
				{cx + rightX*s*0.020, y - 0.062, cz + rightZ*s*0.020},
			},
			[]float64{0.005, 0.0045, 0.004}, 8, true, true,
		)
	}

	// Chrome neck + ergonomic tapered walnut/bakelite handle projecting forward.
	neckStart := mespVec3{cx + dirX*0.034, y - 0.016, cz + dirZ*0.034}
	neckEnd := mespVec3{cx + dirX*0.066, y - 0.020, cz + dirZ*0.066}
	handleMid := mespVec3{cx + dirX*0.125, y - 0.030, cz + dirZ*0.125}
	handleEnd := mespVec3{cx + dirX*0.175, y - 0.038, cz + dirZ*0.175}

	slots[mespMatChrome].sub.addTube([]mespVec3{neckStart, neckEnd}, []float64{0.009, 0.010}, 10, true, true)
	slots[mespMatHandle].sub.addTube([]mespVec3{neckEnd, handleMid, handleEnd}, []float64{0.012, 0.016, 0.018}, 12, true, true)
	slots[mespMatChrome].sub.addSphere(handleEnd.x, handleEnd.y, handleEnd.z, 0.016, 0.016, 0.016, 10, 8)
}

func mespAddPressureGauge(slots *[mespMatCount]mespMatSlot, cx, cy, cz, r float64, rng *mespRNG) {
	// Chrome bezel ring oriented facing +Z.
	slots[mespMatChrome].sub.addTorus(cx, cy, cz, r, r*0.14, 18, 8, 2)
	// Ivory dial face disk.
	slots[mespMatGauge].sub.addRotatedBox(mespVec3{cx, cy, cz - 0.002}, mespVec3{r * 1.78, r * 1.78, 0.006}, 0, 0, math.Pi*0.25)
	// Needle pointer angled deterministically by seed.
	needleAngle := -0.4 + rng.float64()*1.2
	slots[mespMatHandle].sub.addRotatedBox(
		mespVec3{cx + math.Cos(needleAngle)*r*0.28, cy + math.Sin(needleAngle)*r*0.28, cz + 0.003},
		mespVec3{r * 0.65, r * 0.09, 0.003},
		0, 0, needleAngle,
	)
}

func mespAddCupWarmerRail(slots *[mespMatCount]mespMatSlot, cx, y0, cz, w, d, h float64) {
	x0, x1 := cx-w*0.5, cx+w*0.5
	z0, z1 := cz-d*0.5, cz+d*0.5
	railY := y0 + h

	// Four corner stanchions (open at front for easy cup access).
	posts := [][2]float64{{x0, z1}, {x0, z0}, {x1, z0}, {x1, z1}}
	for _, p := range posts {
		slots[mespMatChrome].sub.addCylinder(p[0], y0, p[1], 0.005, 0.005, h, 8, true, true)
	}
	// Continuous 3-sided tubular top rail.
	slots[mespMatChrome].sub.addTube(
		[]mespVec3{
			{x0, railY, z1},
			{x0, railY, z0},
			{x1, railY, z0},
			{x1, railY, z1},
		},
		[]float64{0.005, 0.005, 0.005, 0.005}, 8, true, true,
	)
}

func mespPlaceWarmingCups(slots *[mespMatCount]mespMatSlot, cx, y0, cz, areaW, areaD float64, count int, rng *mespRNG) {
	if count <= 0 {
		return
	}
	cols := 4
	if areaW < 0.34 {
		cols = 2
	} else if areaW < 0.50 {
		cols = 3
	}
	baseSlots := cols * 2
	for i := 0; i < count; i++ {
		slot := i % baseSlots
		stack := i / baseSlots
		col := slot % cols
		row := slot / cols

		fx := 0.0
		if cols > 1 {
			fx = (float64(col)/float64(cols-1) - 0.5) * (areaW - 0.08)
		}
		fz := (float64(row) - 0.5) * (areaD * 0.55)
		jitterX := (rng.float64() - 0.5) * 0.010
		jitterZ := (rng.float64() - 0.5) * 0.010
		yaw := rng.float64() * math.Pi * 2

		mespAddEspressoCup(slots, cx+fx+jitterX, y0+float64(stack)*0.056, cz+fz+jitterZ, 1.0, yaw, stack == 0)
	}
}

func mespAddEspressoCup(slots *[mespMatCount]mespMatSlot, cx, y0, cz, scale, yaw float64, withSaucer bool) {
	cupBaseY := y0
	if withSaucer {
		saucerProfile := [][2]float64{
			{0.026 * scale, 0.0},
			{0.050 * scale, 0.008 * scale},
			{0.052 * scale, 0.012 * scale},
			{0.028 * scale, 0.005 * scale},
			{0.0, 0.005 * scale},
		}
		slots[mespMatPorcelain].sub.addLathe(cx, y0, cz, saucerProfile, 16)
		cupBaseY += 0.006 * scale
	}

	// Porcelain cup lathe profile.
	cupProfile := [][2]float64{
		{0.021 * scale, 0.0},
		{0.026 * scale, 0.014 * scale},
		{0.032 * scale, 0.044 * scale},
		{0.034 * scale, 0.056 * scale},
		{0.029 * scale, 0.056 * scale},
		{0.026 * scale, 0.014 * scale},
		{0.0, 0.010 * scale},
	}
	slots[mespMatPorcelain].sub.addLathe(cx, cupBaseY, cz, cupProfile, 16)

	// Curved porcelain ear handle oriented by yaw.
	dx := math.Cos(yaw)
	dz := math.Sin(yaw)
	slots[mespMatPorcelain].sub.addTube(
		[]mespVec3{
			{cx + dx*0.031*scale, cupBaseY + 0.046*scale, cz + dz*0.031*scale},
			{cx + dx*0.048*scale, cupBaseY + 0.040*scale, cz + dz*0.048*scale},
			{cx + dx*0.045*scale, cupBaseY + 0.022*scale, cz + dz*0.045*scale},
			{cx + dx*0.027*scale, cupBaseY + 0.018*scale, cz + dz*0.027*scale},
		},
		[]float64{0.004 * scale, 0.004 * scale, 0.004 * scale, 0.004 * scale}, 8, true, true,
	)
}

func mespAddMinimalCup(slots *[mespMatCount]mespMatSlot, cx, y0, cz float64) {
	profile := [][2]float64{
		{0.026, 0.0},
		{0.032, 0.020},
		{0.032, 0.068},
		{0.028, 0.068},
		{0.027, 0.014},
		{0.0, 0.012},
	}
	slots[mespMatPorcelain].sub.addLathe(cx, y0, cz, profile, 16)
	slots[mespMatCoffee].sub.addCylinder(cx, y0+0.014, cz, 0.026, 0.026, 0.034, 14, true, true)
}

func mespAddGlassCarafe(slots *[mespMatCount]mespMatSlot, cx, y0, cz, fillFrac float64) {
	// Bulbous diner glass carafe lathe profile.
	carafeProfile := [][2]float64{
		{0.058, 0.0},
		{0.072, 0.030},
		{0.076, 0.068},
		{0.064, 0.105},
		{0.046, 0.132},
		{0.048, 0.155},
		{0.054, 0.165},
		{0.046, 0.165},
		{0.042, 0.132},
	}
	slots[mespMatGlass].sub.addLathe(cx, y0, cz, carafeProfile, 18)

	// Dark brewed coffee liquid inside the carafe.
	liquidH := 0.03 + fillFrac*0.065
	slots[mespMatCoffee].sub.addCylinder(cx, y0+0.006, cz, 0.056, 0.066, liquidH, 16, true, true)

	// Stainless collar band + black lid + curved diner handle.
	slots[mespMatChrome].sub.addCylinder(cx, y0+0.132, cz, 0.048, 0.050, 0.018, 18, true, true)
	slots[mespMatHandle].sub.addCylinder(cx, y0+0.162, cz, 0.052, 0.046, 0.012, 16, true, true)
	slots[mespMatHandle].sub.addTube(
		[]mespVec3{
			{cx, y0 + 0.145, cz + 0.048},
			{cx, y0 + 0.135, cz + 0.098},
			{cx, y0 + 0.075, cz + 0.105},
			{cx, y0 + 0.042, cz + 0.074},
		},
		[]float64{0.009, 0.009, 0.009, 0.009}, 8, true, true,
	)
}

// -----------------------------------------------------------------------------
// Math, geometry, PRNG, and I/O helpers
// -----------------------------------------------------------------------------

type mespVec3 struct {
	x, y, z float64
}

func (v mespVec3) add(o mespVec3) mespVec3  { return mespVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mespVec3) sub(o mespVec3) mespVec3  { return mespVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mespVec3) scale(s float64) mespVec3 { return mespVec3{v.x * s, v.y * s, v.z * s} }
func (v mespVec3) dot(o mespVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mespVec3) cross(o mespVec3) mespVec3 {
	return mespVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mespVec3) length() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mespVec3) normalized() mespVec3 {
	l := v.length()
	if l < 1e-12 {
		return mespVec3{0, 1, 0}
	}
	return mespVec3{v.x / l, v.y / l, v.z / l}
}

func mespLerp3(a, b mespVec3, t float64) mespVec3 {
	return mespVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

func mespRotateXYZ(v mespVec3, rx, ry, rz float64) mespVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mespVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mespVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mespVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

type mespSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mespSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := mespVec3{nx, ny, nz}.normalized()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mespSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mespSubmesh) addFlatQuad(a, b, c, d mespVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a)).normalized()
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mespSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotatedBox(mespVec3{cx, cy, cz}, mespVec3{sx, sy, sz}, 0, 0, 0)
}

func (m *mespSubmesh) addRotatedBox(center, size mespVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]mespVec3{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = mespRotateXYZ(corners[i], rx, ry, rz).add(center)
	}
	// Outward CCW faces.
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		m.addFlatQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

func (m *mespSubmesh) addBevelBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	b := math.Min(bevel, math.Min(sx, math.Min(sy, sz))*0.22)
	if b <= 1e-5 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	// 3-piece beveled prism approximation: core + inner-inset top/bottom caps.
	m.addBox(cx, cy, cz, sx, sy-2*b, sz-2*b)
	m.addBox(cx, cy, cz, sx-2*b, sy, sz-2*b)
	m.addBox(cx, cy, cz, sx-2*b, sy-2*b, sz)
}

func (m *mespSubmesh) addCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height <= 0 {
		return
	}
	y1 := y0 + height
	slope := (rBot - rTop) / height
	ringBot := make([]uint32, segs+1)
	ringTop := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * math.Pi * 2
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := ca, slope, sa
		ringBot[i] = m.addVertex(cx+ca*rBot, y0, cz+sa*rBot, nx, ny, nz, u, 0)
		ringTop[i] = m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ringBot[i], ringTop[i], ringTop[i+1])
		m.addTri(ringBot[i], ringTop[i+1], ringBot[i+1])
	}
	if capTop && rTop > 1e-6 {
		cIdx := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * math.Pi * 2
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = m.addVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+ca*0.5, 0.5+sa*0.5)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[(i+1)%segs], capRing[i])
		}
	}
	if capBot && rBot > 1e-6 {
		cIdx := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * math.Pi * 2
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = m.addVertex(cx+ca*rBot, y0, cz+sa*rBot, 0, -1, 0, 0.5+ca*0.5, 0.5+sa*0.5)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[(i+1)%segs])
		}
	}
}

func (m *mespSubmesh) addLathe(cx, cy, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rows := len(profile)
	grid := make([][]uint32, rows)

	for r := 0; r < rows; r++ {
		rad := profile[r][0]
		py := cy + profile[r][1]
		var dr, dy float64
		if r == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if r == rows-1 {
			dr = profile[r][0] - profile[r-1][0]
			dy = profile[r][1] - profile[r-1][1]
		} else {
			dr = profile[r+1][0] - profile[r-1][0]
			dy = profile[r+1][1] - profile[r-1][1]
		}
		// Outward normal in (r, y) plane for upward profile.
		nr, ny := dy, -dr
		if math.Abs(nr)+math.Abs(ny) < 1e-9 {
			nr, ny = 1, 0
		}
		vCoord := float64(r) / float64(rows-1)
		grid[r] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * math.Pi * 2
			ca, sa := math.Cos(ang), math.Sin(ang)
			grid[r][i] = m.addVertex(cx+ca*rad, py, cz+sa*rad, ca*nr, ny, sa*nr, u, vCoord)
		}
	}

	for r := 0; r < rows-1; r++ {
		for i := 0; i < segs; i++ {
			a, b := grid[r][i], grid[r][i+1]
			c, d := grid[r+1][i+1], grid[r+1][i]
			m.addTri(a, d, c)
			m.addTri(a, c, b)
		}
	}
}

func (m *mespSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	if segsU < 3 || segsV < 2 {
		return
	}
	grid := make([][]uint32, segsV+1)
	for iv := 0; iv <= segsV; iv++ {
		v := float64(iv) / float64(segsV)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[iv] = make([]uint32, segsU+1)
		for iu := 0; iu <= segsU; iu++ {
			u := float64(iu) / float64(segsU)
			theta := u * math.Pi * 2
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			grid[iv][iu] = m.addVertex(cx+nx*rx, cy+ny*ry, cz+nz*rz, nx/rx, ny/ry, nz/rz, u, v)
		}
	}
	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			a, b := grid[iv][iu], grid[iv][iu+1]
			c, d := grid[iv+1][iu+1], grid[iv+1][iu]
			if iv > 0 {
				m.addTri(a, b, c)
			}
			if iv < segsV-1 {
				m.addTri(a, c, d)
			}
		}
	}
}

// addTorus adds a torus centered at (cx,cy,cz). axis: 0=X, 1=Y, 2=Z.
func (m *mespSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, segsU, segsV, axis int) {
	if segsU < 3 || segsV < 3 {
		return
	}
	grid := make([][]uint32, segsU+1)
	for iu := 0; iu <= segsU; iu++ {
		u := float64(iu) / float64(segsU)
		theta := u * math.Pi * 2
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[iu] = make([]uint32, segsV+1)
		for iv := 0; iv <= segsV; iv++ {
			v := float64(iv) / float64(segsV)
			phi := v * math.Pi * 2
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lx, ly, lz := r*ct, minorR*sp, r*st
			nx, ny, nz := cp*ct, sp, cp*st

			var px, py, pz, rnx, rny, rnz float64
			switch axis {
			case 0: // ring normal along X
				px, py, pz = cx+ly, cy+lx, cz+lz
				rnx, rny, rnz = ny, nx, nz
			case 2: // ring normal along Z
				px, py, pz = cx+lx, cy+lz, cz+ly
				rnx, rny, rnz = nx, nz, ny
			default: // ring normal along Y
				px, py, pz = cx+lx, cy+ly, cz+lz
				rnx, rny, rnz = nx, ny, nz
			}
			grid[iu][iv] = m.addVertex(px, py, pz, rnx, rny, rnz, u, v)
		}
	}
	for iu := 0; iu < segsU; iu++ {
		for iv := 0; iv < segsV; iv++ {
			a, b := grid[iu][iv], grid[iu+1][iv]
			c, d := grid[iu+1][iv+1], grid[iu][iv+1]
			m.addTri(a, b, c)
			m.addTri(a, c, d)
		}
	}
}

func (m *mespSubmesh) addTube(pts []mespVec3, radii []float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || len(radii) != len(pts) || segs < 3 {
		return
	}
	nPts := len(pts)
	rings := make([][]uint32, nPts)
	tangents := make([]mespVec3, nPts)
	for i := 0; i < nPts; i++ {
		if i == 0 {
			tangents[i] = pts[1].sub(pts[0]).normalized()
		} else if i == nPts-1 {
			tangents[i] = pts[i].sub(pts[i-1]).normalized()
		} else {
			tangents[i] = pts[i+1].sub(pts[i-1]).normalized()
		}
	}

	ref := mespVec3{0, 1, 0}
	if math.Abs(tangents[0].dot(ref)) > 0.92 {
		ref = mespVec3{1, 0, 0}
	}
	uAxis := tangents[0].cross(ref).normalized()
	vAxis := tangents[0].cross(uAxis).normalized()

	for i := 0; i < nPts; i++ {
		if i > 0 {
			// Parallel transport frame.
			t := tangents[i]
			uAxis = uAxis.sub(t.scale(uAxis.dot(t))).normalized()
			vAxis = t.cross(uAxis).normalized()
		}
		vCoord := float64(i) / float64(nPts-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * math.Pi * 2
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := uAxis.scale(ca).add(vAxis.scale(sa))
			p := pts[i].add(dir.scale(radii[i]))
			rings[i][s] = m.addVertex(p.x, p.y, p.z, dir.x, dir.y, dir.z, u, vCoord)
		}
	}

	for i := 0; i < nPts-1; i++ {
		for s := 0; s < segs; s++ {
			a, b := rings[i][s], rings[i][s+1]
			c, d := rings[i+1][s+1], rings[i+1][s]
			m.addTri(a, c, d)
			m.addTri(a, b, c)
		}
	}

	if capStart && radii[0] > 1e-6 {
		n := tangents[0].scale(-1)
		cIdx := m.addVertex(pts[0].x, pts[0].y, pts[0].z, n.x, n.y, n.z, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			p0 := m.positions[rings[0][s]]
			p1 := m.positions[rings[0][s+1]]
			i0 := m.addVertex(float64(p0.X), float64(p0.Y), float64(p0.Z), n.x, n.y, n.z, 0, 0)
			i1 := m.addVertex(float64(p1.X), float64(p1.Y), float64(p1.Z), n.x, n.y, n.z, 1, 0)
			m.addTri(cIdx, i1, i0)
		}
	}
	if capEnd && radii[nPts-1] > 1e-6 {
		n := tangents[nPts-1]
		last := pts[nPts-1]
		cIdx := m.addVertex(last.x, last.y, last.z, n.x, n.y, n.z, 0.5, 0.5)
		for s := 0; s < segs; s++ {
			p0 := m.positions[rings[nPts-1][s]]
			p1 := m.positions[rings[nPts-1][s+1]]
			i0 := m.addVertex(float64(p0.X), float64(p0.Y), float64(p0.Z), n.x, n.y, n.z, 0, 0)
			i1 := m.addVertex(float64(p1.X), float64(p1.Y), float64(p1.Z), n.x, n.y, n.z, 1, 0)
			m.addTri(cIdx, i0, i1)
		}
	}
}

// mespRNG implements a deterministic SplitMix64 generator.
type mespRNG struct {
	state uint64
}

func mespNewRNG(seed int64) *mespRNG {
	return &mespRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mespRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mespRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mespCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mespCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mespCleanZero(v[0]), mespCleanZero(v[1]), mespCleanZero(v[2])}
}

func mespWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshespresso-*.tmp")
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
