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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/s/meshsm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshgrillCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshgrill",
	Summary: "Generate procedural backyard barbecue grill prop GLBs (kettle, gas, smoker, park, hibachi, brick), and an offset barrel smoker with a firebox and a log rack",
	Define:  mgrlDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"offset-smoker", "barrel"}},
	Command: meshsm.BarrelSmokerCommand,
})

const (
	mgrlPresetKettle  = "kettle"
	mgrlPresetGas     = "gas"
	mgrlPresetSmoker  = "smoker"
	mgrlPresetPark    = "park"
	mgrlPresetHibachi = "hibachi"
	mgrlPresetBrick   = "brick"
)

type mgrlOptions struct {
	Preset string
	Scale  float64
	Open   bool
	Lit    bool
	Tools  bool
	Color  string
	Seed   int64
}

type mgrlReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Open      bool       `json:"open"`
	Lit       bool       `json:"lit"`
	Tools     bool       `json:"tools"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mgrlResult struct {
	clikit.Result
	mgrlReport
}

func mgrlDefaultOptions() mgrlOptions {
	return mgrlOptions{
		Preset: mgrlPresetKettle,
		Scale:  1.0,
		Open:   false,
		Lit:    true,
		Tools:  true,
		Color:  "",
		Seed:   1,
	}
}

func mgrlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mgrlDefaultOptions()
	var (
		outPath string
		preset  string
		scale   float64
		openLid bool
		lit     bool
		tools   bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "grill `style`: kettle, gas, smoker, park, hibachi, or brick")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform `scale` factor (> 0)")
	clikit.OpenSwitchVar(fs, &openLid, "open", defaults.Open, "open `fraction`, 0 or 1: open the grill lid or swing the grate to reveal coals")
	fs.BoolVar(&lit, "lit", defaults.Lit, "include emissive glowing charcoal embers")
	fs.BoolVar(&tools, "tools", defaults.Tools, "include hanging spatula/tongs and propane tank where applicable")
	fs.StringVar(&color, "color", defaults.Color, "body finish `color`: black, red, steel, green, or rusted (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for coal, food, and brick variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh grill takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh grill needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case mgrlPresetKettle, mgrlPresetGas, mgrlPresetSmoker, mgrlPresetPark, mgrlPresetHibachi, mgrlPresetBrick:
		default:
			return clikit.Usagef("-style must be kettle, gas, smoker, park, hibachi, or brick, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		switch color {
		case "", "black", "red", "steel", "green", "rusted":
		default:
			return clikit.Usagef("-color must be black, red, steel, green, or rusted, got %q", color)
		}

		opts := mgrlOptions{
			Preset: preset,
			Scale:  scale,
			Open:   openLid,
			Lit:    lit,
			Tools:  tools,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mgrlWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrlResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgrill"},
			mgrlReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, open=%t, lit=%t, tools=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Open, rep.Lit, rep.Tools, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// -----------------------------------------------------------------------------
// Scene assembly & GLB export
// -----------------------------------------------------------------------------

type mgrlMaterialSpec struct {
	name      string
	baseColor [3]float64
	metallic  float32
	roughness float32
	emissive  [3]float64
}

type mgrlRig struct {
	body      *mgrlMesh
	chrome    *mgrlMesh
	darkMetal *mgrlMesh
	wood      *mgrlMesh
	rubber    *mgrlMesh
	coal      *mgrlMesh
	ember     *mgrlMesh
	food      *mgrlMesh
	stone     *mgrlMesh
}

func mgrlNewRig() *mgrlRig {
	return &mgrlRig{
		body:      &mgrlMesh{},
		chrome:    &mgrlMesh{},
		darkMetal: &mgrlMesh{},
		wood:      &mgrlMesh{},
		rubber:    &mgrlMesh{},
		coal:      &mgrlMesh{},
		ember:     &mgrlMesh{},
		food:      &mgrlMesh{},
		stone:     &mgrlMesh{},
	}
}

func mgrlResolveColor(preset, color string) (string, mgrlMaterialSpec) {
	if color == "" {
		switch preset {
		case mgrlPresetGas:
			color = "steel"
		case mgrlPresetBrick:
			color = "red"
		default:
			color = "black"
		}
	}

	if preset == mgrlPresetBrick && color == "red" {
		return color, mgrlMaterialSpec{
			name:      "brick_hearth",
			baseColor: mgrlRGB(0x8f, 0x3e, 0x2d),
			metallic:  0.0,
			roughness: 0.86,
		}
	}

	switch color {
	case "red":
		return color, mgrlMaterialSpec{
			name:      "enamel_red",
			baseColor: mgrlRGB(0xb4, 0x1f, 0x1e),
			metallic:  0.25,
			roughness: 0.22,
		}
	case "steel":
		return color, mgrlMaterialSpec{
			name:      "brushed_steel",
			baseColor: mgrlRGB(0xc6, 0xcc, 0xd2),
			metallic:  0.88,
			roughness: 0.28,
		}
	case "green":
		return color, mgrlMaterialSpec{
			name:      "enamel_green",
			baseColor: mgrlRGB(0x1e, 0x4d, 0x33),
			metallic:  0.25,
			roughness: 0.25,
		}
	case "rusted":
		return color, mgrlMaterialSpec{
			name:      "rusted_iron",
			baseColor: mgrlRGB(0x7a, 0x3e, 0x24),
			metallic:  0.30,
			roughness: 0.82,
		}
	default:
		// Matte cast iron for smoker/park/hibachi, glossy enamel for kettle/gas.
		if preset == mgrlPresetSmoker || preset == mgrlPresetPark || preset == mgrlPresetHibachi {
			return "black", mgrlMaterialSpec{
				name:      "cast_iron_black",
				baseColor: mgrlRGB(0x1f, 0x21, 0x24),
				metallic:  0.42,
				roughness: 0.62,
			}
		}
		return "black", mgrlMaterialSpec{
			name:      "enamel_black",
			baseColor: mgrlRGB(0x18, 0x1a, 0x1e),
			metallic:  0.35,
			roughness: 0.24,
		}
	}
}

func mgrlBuild(opts mgrlOptions) (*scenemodel.Built, mgrlReport, error) {
	resolvedColor, bodySpec := mgrlResolveColor(opts.Preset, opts.Color)
	rig := mgrlNewRig()
	rng := mgrlNewRNG(opts.Seed)

	switch opts.Preset {
	case mgrlPresetKettle:
		mgrlBuildKettle(rig, rng, opts)
	case mgrlPresetGas:
		mgrlBuildGas(rig, rng, opts)
	case mgrlPresetSmoker:
		mgrlBuildSmoker(rig, rng, opts)
	case mgrlPresetPark:
		mgrlBuildPark(rig, rng, opts)
	case mgrlPresetHibachi:
		mgrlBuildHibachi(rig, rng, opts)
	case mgrlPresetBrick:
		mgrlBuildBrick(rig, rng, opts)
	default:
		return nil, mgrlReport{}, fmt.Errorf("gen mesh grill: unknown style %q", opts.Preset)
	}

	slots := []struct {
		mesh *mgrlMesh
		spec mgrlMaterialSpec
	}{
		{rig.body, bodySpec},
		{rig.chrome, mgrlMaterialSpec{
			name:      "chrome_grate",
			baseColor: mgrlRGB(0xd8, 0xdc, 0xe0),
			metallic:  0.94,
			roughness: 0.18,
		}},
		{rig.darkMetal, mgrlMaterialSpec{
			name:      "dark_steel",
			baseColor: mgrlRGB(0x28, 0x2b, 0x30),
			metallic:  0.55,
			roughness: 0.52,
		}},
		{rig.wood, mgrlMaterialSpec{
			name:      "wood_handle",
			baseColor: mgrlRGB(0x7c, 0x4b, 0x29),
			metallic:  0.0,
			roughness: 0.68,
		}},
		{rig.rubber, mgrlMaterialSpec{
			name:      "black_rubber",
			baseColor: mgrlRGB(0x14, 0x15, 0x17),
			metallic:  0.0,
			roughness: 0.88,
		}},
		{rig.coal, mgrlMaterialSpec{
			name:      "charred_coal",
			baseColor: mgrlRGB(0x12, 0x12, 0x13),
			metallic:  0.05,
			roughness: 0.94,
		}},
		{rig.ember, mgrlMaterialSpec{
			name:      "glowing_ember",
			baseColor: mgrlRGB(0xff, 0x54, 0x14),
			metallic:  0.0,
			roughness: 0.55,
			emissive:  [3]float64{2.6, 0.72, 0.12},
		}},
		{rig.food, mgrlMaterialSpec{
			name:      "grilled_food",
			baseColor: mgrlRGB(0x6e, 0x32, 0x1b),
			metallic:  0.0,
			roughness: 0.58,
		}},
		{rig.stone, mgrlMaterialSpec{
			name:      "stone_counter",
			baseColor: mgrlRGB(0xb5, 0xb0, 0xa6),
			metallic:  0.0,
			roughness: 0.78,
		}},
	}

	// Compute overall bounds to ground cleanly on y = 0 and apply uniform scale.
	hasVerts := false
	minY := math.Inf(1)
	for _, s := range slots {
		for _, p := range s.mesh.pos {
			hasVerts = true
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !hasVerts {
		return nil, mgrlReport{}, errors.New("gen mesh grill: generated empty mesh")
	}

	shiftY := -minY
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var parts []scenemodel.Part
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)

	for _, s := range slots {
		if len(s.mesh.pos) == 0 || len(s.mesh.idx) == 0 {
			continue
		}
		s.mesh.groundAndScale(shiftY, opts.Scale)
		for _, p := range s.mesh.pos {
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

		mat := scenemodel.Material{
			BaseColor: math3d.Vec4{
				X: float32(s.spec.baseColor[0]),
				Y: float32(s.spec.baseColor[1]),
				Z: float32(s.spec.baseColor[2]),
				W: 1,
			},
			Metallic:  s.spec.metallic,
			Roughness: s.spec.roughness,
			Emissive: math3d.Vec3{
				X: float32(s.spec.emissive[0]),
				Y: float32(s.spec.emissive[1]),
				Z: float32(s.spec.emissive[2]),
			},
		}

		parts = append(parts, scenemodel.Part{
			Mesh:       s.mesh.toMesh(),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(s.mesh.idx) / 3
		nextID++
	}

	nodeName := "grill_" + opts.Preset
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mgrlReport{}, fmt.Errorf("gen mesh grill: attach node: %w", err)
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

	rep := mgrlReport{
		Preset:    opts.Preset,
		Color:     resolvedColor,
		Scale:     opts.Scale,
		Open:      opts.Open,
		Lit:       opts.Lit,
		Tools:     opts.Tools,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mgrlCleanVec3(bMin),
		BoundsMax: mgrlCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgrlWriteGLB(outPath string, opts mgrlOptions) (mgrlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgrlReport{}, errors.New("gen mesh grill: output path is required")
	}

	built, rep, err := mgrlBuild(opts)
	if err != nil {
		return mgrlReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgrlReport{}, fmt.Errorf("gen mesh grill: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgrlReport{}, fmt.Errorf("gen mesh grill: mkdir: %w", err)
	}
	if err := mgrlWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgrlReport{}, fmt.Errorf("gen mesh grill: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// mgrlBuildKettle builds a classic spherical charcoal kettle grill (~0.95 m tall).
func mgrlBuildKettle(rig *mgrlRig, rng *mgrlRNG, opts mgrlOptions) {
	const (
		rimY   = 0.74
		bowlR  = 0.29
		wheelR = 0.085
	)

	// Lower spherical bowl (open hemisphere with rolled rim lip).
	bowlProf := make([][2]float64, 0, 12)
	for i := 0; i <= 8; i++ {
		t := float64(i) / 8.0
		ang := -math.Pi/2 + t*(math.Pi/2)
		r := math.Cos(ang) * bowlR
		y := rimY + math.Sin(ang)*0.24
		bowlProf = append(bowlProf, [2]float64{r, y})
	}
	// Rolled rim lip.
	bowlProf = append(bowlProf,
		[2]float64{bowlR + 0.014, rimY + 0.004},
		[2]float64{bowlR + 0.010, rimY + 0.012},
		[2]float64{bowlR - 0.010, rimY + 0.006},
	)
	rig.body.addLathe(0, 0, 0, bowlProf, 24, 0, [3]float64{})

	// Inner dark bowl liner floor.
	rig.darkMetal.addCylinder([3]float64{0, rimY - 0.16, 0}, [3]float64{0, rimY - 0.145, 0}, 0.21, 0.22, 18, true, true)

	// Tripod aluminum legs: two rear wheeled legs and one front leg.
	// Rear-left and rear-right legs terminate at wheel axle height.
	legTopY := rimY - 0.19
	rig.chrome.addCylinder([3]float64{-0.11, legTopY, -0.09}, [3]float64{-0.24, wheelR, -0.22}, 0.014, 0.013, 10, true, true)
	rig.chrome.addCylinder([3]float64{0.11, legTopY, -0.09}, [3]float64{0.24, wheelR, -0.22}, 0.014, 0.013, 10, true, true)
	// Front leg reaches y=0.015 with a rubber foot cap down to y=0.
	rig.chrome.addCylinder([3]float64{0.0, legTopY, 0.13}, [3]float64{0.0, 0.02, 0.26}, 0.014, 0.013, 10, true, true)
	rig.rubber.addCylinder([3]float64{0.0, 0.0, 0.26}, [3]float64{0.0, 0.032, 0.26}, 0.019, 0.017, 10, true, true)

	// Rear axle and twin rubber wheels.
	rig.chrome.addCylinder([3]float64{-0.275, wheelR, -0.22}, [3]float64{0.275, wheelR, -0.22}, 0.008, 0.008, 10, true, true)
	mgrlAddWheel(rig.rubber, rig.chrome, [3]float64{-0.26, wheelR, -0.22}, [3]float64{1, 0, 0}, wheelR, 0.032, 18)
	mgrlAddWheel(rig.rubber, rig.chrome, [3]float64{0.26, wheelR, -0.22}, [3]float64{1, 0, 0}, wheelR, 0.032, 18)

	// Lower wire triangle braces and aluminum ash catcher pan.
	rig.chrome.addCylinder([3]float64{-0.20, 0.22, -0.18}, [3]float64{0.20, 0.22, -0.18}, 0.006, 0.006, 8, true, true)
	rig.chrome.addCylinder([3]float64{-0.20, 0.22, -0.18}, [3]float64{0.0, 0.22, 0.20}, 0.006, 0.006, 8, true, true)
	rig.chrome.addCylinder([3]float64{0.20, 0.22, -0.18}, [3]float64{0.0, 0.22, 0.20}, 0.006, 0.006, 8, true, true)
	ashProf := [][2]float64{
		{0.001, 0.215},
		{0.15, 0.215},
		{0.19, 0.245},
		{0.185, 0.252},
		{0.145, 0.223},
		{0.001, 0.223},
	}
	rig.chrome.addLathe(0, 0, 0, ashProf, 18, 0, [3]float64{})

	// Charcoal bed and glowing embers.
	mgrlAddCoalBedRound(rng, rig.coal, rig.ember, 0, rimY-0.135, 0, 0.19, 28, opts.Lit)

	// Chrome cooking grate and grilling food.
	mgrlAddGrateRound(rig.chrome, 0, rimY-0.015, 0, bowlR-0.025, 0.0045, 0.036)
	mgrlAddGrillFood(rng, rig.food, rig.wood, 0, rimY-0.006, 0, 0.18, 0.18, true, false)

	// Side bowl handles.
	for _, side := range []float64{-1, 1} {
		rig.chrome.addCylinder([3]float64{side * (bowlR - 0.01), rimY - 0.03, -0.05}, [3]float64{side * (bowlR + 0.065), rimY - 0.03, -0.05}, 0.006, 0.006, 8, true, true)
		rig.chrome.addCylinder([3]float64{side * (bowlR - 0.01), rimY - 0.03, 0.05}, [3]float64{side * (bowlR + 0.065), rimY - 0.03, 0.05}, 0.006, 0.006, 8, true, true)
		rig.wood.addCylinder([3]float64{side * (bowlR + 0.065), rimY - 0.03, -0.06}, [3]float64{side * (bowlR + 0.065), rimY - 0.03, 0.06}, 0.013, 0.013, 10, true, true)
	}

	// Hinged dome lid (tilts back around rear rim when open).
	lidAngle := 0.0
	if opts.Open {
		lidAngle = -1.18 // ~68 degrees tilted back
	}
	pivot := [3]float64{0, rimY + 0.01, -bowlR}
	lidProf := make([][2]float64, 0, 12)
	lidProf = append(lidProf, [2]float64{bowlR + 0.012, rimY + 0.008})
	for i := 0; i <= 8; i++ {
		t := float64(i) / 8.0
		ang := t * (math.Pi / 2)
		r := math.Cos(ang) * (bowlR + 0.008)
		if i == 8 {
			r = 0.002
		}
		y := rimY + 0.012 + math.Sin(ang)*0.21
		lidProf = append(lidProf, [2]float64{r, y})
	}
	rig.body.addLathe(0, 0, 0, lidProf, 24, lidAngle, pivot)

	// Top lid handle and chrome damper vent, transformed by the same hinge rotation.
	lidHandleP0 := mgrlRotAroundX([3]float64{-0.06, rimY + 0.21, 0}, pivot, lidAngle)
	lidHandleP1 := mgrlRotAroundX([3]float64{-0.06, rimY + 0.265, 0}, pivot, lidAngle)
	lidHandleP2 := mgrlRotAroundX([3]float64{0.06, rimY + 0.21, 0}, pivot, lidAngle)
	lidHandleP3 := mgrlRotAroundX([3]float64{0.06, rimY + 0.265, 0}, pivot, lidAngle)
	rig.chrome.addCylinder(lidHandleP0, lidHandleP1, 0.006, 0.006, 8, true, true)
	rig.chrome.addCylinder(lidHandleP2, lidHandleP3, 0.006, 0.006, 8, true, true)
	rig.wood.addCylinder(
		mgrlRotAroundX([3]float64{-0.075, rimY + 0.265, 0}, pivot, lidAngle),
		mgrlRotAroundX([3]float64{0.075, rimY + 0.265, 0}, pivot, lidAngle),
		0.014, 0.014, 10, true, true,
	)

	// Chrome vent damper disc on lid shoulder.
	ventBase := mgrlRotAroundX([3]float64{0.09, rimY + 0.195, 0.08}, pivot, lidAngle)
	ventTop := mgrlRotAroundX([3]float64{0.102, rimY + 0.212, 0.09}, pivot, lidAngle)
	rig.chrome.addCylinder(ventBase, ventTop, 0.036, 0.034, 14, true, true)

	// Rear hinge bracket.
	rig.darkMetal.addBox(0, rimY+0.01, -bowlR-0.015, 0.07, 0.035, 0.025)

	// Hanging spatula & tongs on right handle.
	if opts.Tools {
		mgrlAddTools(rig.chrome, rig.wood, bowlR+0.075, rimY-0.04, 0.0, 1.0)
	}
}

// mgrlBuildGas builds a stainless-steel 4-burner propane patio BBQ station (~1.42 m wide, ~1.18 m tall).
func mgrlBuildGas(rig *mgrlRig, rng *mgrlRNG, opts mgrlOptions) {
	const (
		cabW    = 0.78
		cabD    = 0.50
		cabBotY = 0.09
		cabTopY = 0.74
		boxTopY = 0.88
	)

	// Lower cabinet base & panels.
	rig.darkMetal.addBox(0, cabBotY+0.018, 0, cabW, 0.036, cabD)
	rig.body.addBox(-cabW/2+0.016, (cabBotY+cabTopY)/2, 0, 0.032, cabTopY-cabBotY, cabD-0.02)
	rig.body.addBox(cabW/2-0.016, (cabBotY+cabTopY)/2, 0, 0.032, cabTopY-cabBotY, cabD-0.02)
	rig.body.addBox(0, (cabBotY+cabTopY)/2, -cabD/2+0.016, cabW-0.04, cabTopY-cabBotY, 0.032)

	// Twin front cabinet doors with vertical chrome handles (slightly inset so propane tank peeks or sits inside).
	doorH := cabTopY - cabBotY - 0.06
	doorW := cabW/2 - 0.035
	doorY := (cabBotY + cabTopY) / 2
	rig.body.addBox(-cabW/4, doorY, cabD/2-0.012, doorW, doorH, 0.022)
	rig.body.addBox(cabW/4, doorY, cabD/2-0.012, doorW, doorH, 0.022)
	for _, x := range []float64{-0.055, 0.055} {
		rig.chrome.addCylinder([3]float64{x, doorY - 0.11, cabD/2 + 0.022}, [3]float64{x, doorY + 0.11, cabD/2 + 0.022}, 0.008, 0.008, 8, true, true)
		rig.chrome.addCylinder([3]float64{x, doorY - 0.09, cabD / 2}, [3]float64{x, doorY - 0.09, cabD/2 + 0.022}, 0.006, 0.006, 8, true, true)
		rig.chrome.addCylinder([3]float64{x, doorY + 0.09, cabD / 2}, [3]float64{x, doorY + 0.09, cabD/2 + 0.022}, 0.006, 0.006, 8, true, true)
	}

	// Four cart caster wheels at corners.
	wheelR := 0.045
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			wx := sx * (cabW/2 - 0.07)
			wz := sz * (cabD/2 - 0.07)
			rig.darkMetal.addBox(wx, cabBotY-0.018, wz, 0.04, 0.036, 0.04)
			mgrlAddWheel(rig.rubber, rig.chrome, [3]float64{wx, wheelR, wz}, [3]float64{1, 0, 0}, wheelR, 0.026, 14)
		}
	}

	// Firebox and control fascia panel.
	rig.darkMetal.addBox(0, (cabTopY+boxTopY)/2, 0, cabW, boxTopY-cabTopY, cabD)
	rig.chrome.addBox(0, (cabTopY+boxTopY)/2, cabD/2+0.012, cabW-0.02, boxTopY-cabTopY-0.015, 0.024)

	// Four burner control knobs + igniter button.
	for i := 0; i < 4; i++ {
		kx := -0.24 + float64(i)*0.16
		ky := (cabTopY + boxTopY) / 2
		rig.darkMetal.addCylinder([3]float64{kx, ky, cabD/2 + 0.024}, [3]float64{kx, ky, cabD/2 + 0.048}, 0.024, 0.020, 14, true, true)
		rig.chrome.addBox(kx, ky, cabD/2+0.050, 0.008, 0.034, 0.012)
	}
	// Red/dark igniter button on the far right.
	rig.rubber.addCylinder([3]float64{0.33, (cabTopY + boxTopY) / 2, cabD/2 + 0.024}, [3]float64{0.33, (cabTopY + boxTopY) / 2, cabD/2 + 0.042}, 0.011, 0.010, 10, true, true)

	// Cooking grate, glowing burner/lava embers, and food.
	mgrlAddCoalBedRect(rng, rig.coal, rig.ember, 0, boxTopY-0.055, 0, cabW-0.10, cabD-0.12, 26, opts.Lit)
	mgrlAddGrateRect(rig.chrome, 0, boxTopY-0.01, 0, cabW-0.06, cabD-0.08, 0.005, 14)
	mgrlAddGrillFood(rng, rig.food, rig.wood, 0, boxTopY+0.002, 0, cabW*0.36, cabD*0.30, false, false)

	// Hinged curved hood.
	hoodAngle := 0.0
	if opts.Open {
		hoodAngle = -1.22
	}
	pivot := [3]float64{0, boxTopY, -cabD / 2}
	mgrlAddCurvedHood(rig.body, 0, boxTopY, 0, cabW, cabD/2, 16, hoodAngle, pivot)

	// Full-width chrome hood handle.
	hL0 := mgrlRotAroundX([3]float64{-cabW/2 + 0.08, boxTopY + 0.06, cabD/2 + 0.005}, pivot, hoodAngle)
	hL1 := mgrlRotAroundX([3]float64{-cabW/2 + 0.08, boxTopY + 0.06, cabD/2 + 0.075}, pivot, hoodAngle)
	hR0 := mgrlRotAroundX([3]float64{cabW/2 - 0.08, boxTopY + 0.06, cabD/2 + 0.005}, pivot, hoodAngle)
	hR1 := mgrlRotAroundX([3]float64{cabW/2 - 0.08, boxTopY + 0.06, cabD/2 + 0.075}, pivot, hoodAngle)
	rig.chrome.addCylinder(hL0, hL1, 0.008, 0.008, 8, true, true)
	rig.chrome.addCylinder(hR0, hR1, 0.008, 0.008, 8, true, true)
	rig.chrome.addCylinder(
		mgrlRotAroundX([3]float64{-cabW/2 + 0.06, boxTopY + 0.06, cabD/2 + 0.075}, pivot, hoodAngle),
		mgrlRotAroundX([3]float64{cabW/2 - 0.06, boxTopY + 0.06, cabD/2 + 0.075}, pivot, hoodAngle),
		0.013, 0.013, 12, true, true,
	)

	// Front thermometer dial on hood.
	t0 := mgrlRotAroundX([3]float64{0, boxTopY + 0.16, cabD/2 - 0.045}, pivot, hoodAngle)
	t1 := mgrlRotAroundX([3]float64{0, boxTopY + 0.175, cabD/2 - 0.025}, pivot, hoodAngle)
	rig.chrome.addCylinder(t0, t1, 0.032, 0.030, 14, true, true)
	rig.stone.addCylinder(t1, mgrlRotAroundX([3]float64{0, boxTopY + 0.178, cabD/2 - 0.021}, pivot, hoodAngle), 0.024, 0.024, 14, true, true)

	// Twin side prep shelves with towel/tool bars.
	shelfW := 0.32
	for _, sx := range []float64{-1, 1} {
		cx := sx * (cabW/2 + shelfW/2)
		rig.chrome.addBox(cx, boxTopY-0.02, 0, shelfW, 0.035, cabD-0.04)
		// Diagonal support strut.
		rig.darkMetal.addCylinder(
			[3]float64{sx * (cabW / 2), cabTopY - 0.16, 0},
			[3]float64{sx * (cabW/2 + shelfW - 0.04), boxTopY - 0.035, 0},
			0.009, 0.009, 8, true, true,
		)
		// Outer side rail.
		barX := sx * (cabW/2 + shelfW + 0.03)
		rig.chrome.addCylinder([3]float64{barX, boxTopY - 0.02, -cabD/2 + 0.06}, [3]float64{barX, boxTopY - 0.02, cabD/2 - 0.06}, 0.007, 0.007, 8, true, true)
	}

	// Propane tank beside/inside right bay and hanging tools on right shelf.
	if opts.Tools {
		mgrlAddPropaneTank(rig.stone, rig.chrome, cabW/2+0.19, 0.0, -0.02, 1.0)
		mgrlAddTools(rig.chrome, rig.wood, cabW/2+shelfW+0.035, boxTopY-0.03, 0.08, 1.0)
	}
}

// mgrlBuildSmoker builds a heavy matte-black Texas offset barrel smoker (~1.55 m wide, ~1.52 m tall).
func mgrlBuildSmoker(rig *mgrlRig, rng *mgrlRNG, opts mgrlOptions) {
	const (
		barrelLen = 0.90
		barrelR   = 0.25
		barrelY   = 0.86
		barrelX   = -0.10
		wheelR    = 0.15
	)

	// Lower half of main horizontal smoking barrel.
	mgrlAddBarrelHalf(rig.body, barrelX, barrelY, 0, barrelLen, barrelR, false, 18, 0, [3]float64{})

	// Hinged upper half of main barrel.
	lidAngle := 0.0
	if opts.Open {
		lidAngle = -1.15
	}
	pivot := [3]float64{barrelX, barrelY, -barrelR}
	mgrlAddBarrelHalf(rig.body, barrelX, barrelY, 0, barrelLen, barrelR, true, 18, lidAngle, pivot)

	// Wooden handle on main barrel lid + thermometer dial.
	rig.chrome.addCylinder(
		mgrlRotAroundX([3]float64{barrelX - 0.12, barrelY + 0.06, barrelR}, pivot, lidAngle),
		mgrlRotAroundX([3]float64{barrelX - 0.12, barrelY + 0.06, barrelR + 0.07}, pivot, lidAngle),
		0.008, 0.008, 8, true, true,
	)
	rig.chrome.addCylinder(
		mgrlRotAroundX([3]float64{barrelX + 0.12, barrelY + 0.06, barrelR}, pivot, lidAngle),
		mgrlRotAroundX([3]float64{barrelX + 0.12, barrelY + 0.06, barrelR + 0.07}, pivot, lidAngle),
		0.008, 0.008, 8, true, true,
	)
	rig.wood.addCylinder(
		mgrlRotAroundX([3]float64{barrelX - 0.15, barrelY + 0.06, barrelR + 0.07}, pivot, lidAngle),
		mgrlRotAroundX([3]float64{barrelX + 0.15, barrelY + 0.06, barrelR + 0.07}, pivot, lidAngle),
		0.018, 0.018, 12, true, true,
	)
	rig.chrome.addCylinder(
		mgrlRotAroundX([3]float64{barrelX, barrelY + 0.18, barrelR - 0.065}, pivot, lidAngle),
		mgrlRotAroundX([3]float64{barrelX, barrelY + 0.195, barrelR - 0.045}, pivot, lidAngle),
		0.032, 0.030, 14, true, true,
	)

	// Cooking grate and smoked meats inside main barrel.
	mgrlAddGrateRect(rig.chrome, barrelX, barrelY-0.01, 0, barrelLen-0.08, barrelR*1.75, 0.005, 14)
	mgrlAddGrillFood(rng, rig.food, rig.wood, barrelX, barrelY+0.005, 0, barrelLen*0.38, barrelR*0.55, false, false)

	// Side offset firebox barrel on the right (+X).
	fbX := barrelX + barrelLen/2 + 0.19
	fbY := barrelY - 0.16
	fbLen := 0.42
	fbR := 0.19
	rig.body.addCylinder([3]float64{fbX - fbLen/2, fbY, 0}, [3]float64{fbX + fbLen/2, fbY, 0}, fbR, fbR, 18, true, true)
	// Firebox side intake vent damper & wooden handle.
	rig.chrome.addCylinder([3]float64{fbX + fbLen/2, fbY - 0.02, 0}, [3]float64{fbX + fbLen/2 + 0.018, fbY - 0.02, 0}, 0.065, 0.065, 12, true, true)
	rig.wood.addCylinder([3]float64{fbX - 0.08, fbY + fbR + 0.04, 0.05}, [3]float64{fbX + 0.08, fbY + fbR + 0.04, 0.05}, 0.014, 0.014, 10, true, true)
	rig.chrome.addCylinder([3]float64{fbX - 0.06, fbY + fbR - 0.01, 0.05}, [3]float64{fbX - 0.06, fbY + fbR + 0.04, 0.05}, 0.006, 0.006, 8, true, true)
	rig.chrome.addCylinder([3]float64{fbX + 0.06, fbY + fbR - 0.01, 0.05}, [3]float64{fbX + 0.06, fbY + fbR + 0.04, 0.05}, 0.006, 0.006, 8, true, true)

	// Coals & glowing embers visible inside main chamber bottom and firebox vent glow.
	mgrlAddCoalBedRect(rng, rig.coal, rig.ember, barrelX+0.12, barrelY-0.14, 0, barrelLen*0.55, barrelR*0.9, 20, opts.Lit)
	if opts.Lit {
		rig.ember.addCylinder([3]float64{fbX + fbLen/2 + 0.012, fbY - 0.02, 0}, [3]float64{fbX + fbLen/2 + 0.022, fbY - 0.02, 0}, 0.032, 0.032, 10, true, true)
	}

	// Tall exhaust smokestack on the left end (-X).
	stackX := barrelX - barrelLen/2 - 0.02
	rig.body.addCylinder([3]float64{stackX, barrelY + 0.06, 0}, [3]float64{stackX, 1.50, 0}, 0.048, 0.048, 14, true, true)
	// Damper flap cap at top of smokestack.
	rig.darkMetal.addRotBox([3]float64{stackX, 1.52, 0}, [3]float64{0.12, 0.012, 0.11}, [3]float64{0, 0, 0.25})

	// Four tubular legs, lower log shelf, and twin large steel wheels on left side.
	legXL := barrelX - barrelLen/2 + 0.12
	legXR := barrelX + barrelLen/2 - 0.08
	for _, sz := range []float64{-1, 1} {
		z := sz * 0.20
		rig.darkMetal.addCylinder([3]float64{legXL, wheelR, z}, [3]float64{legXL, barrelY - 0.14, z}, 0.020, 0.020, 10, true, true)
		rig.darkMetal.addCylinder([3]float64{legXR, 0.0, z}, [3]float64{legXR, barrelY - 0.14, z}, 0.020, 0.020, 10, true, true)
		rig.rubber.addCylinder([3]float64{legXR, 0.0, z}, [3]float64{legXR, 0.025, z}, 0.024, 0.024, 10, true, true)
	}
	// Axle and steel wheels on left side.
	rig.chrome.addCylinder([3]float64{legXL, wheelR, -0.27}, [3]float64{legXL, wheelR, 0.27}, 0.012, 0.012, 10, true, true)
	mgrlAddWheel(rig.darkMetal, rig.chrome, [3]float64{legXL, wheelR, -0.24}, [3]float64{0, 0, 1}, wheelR, 0.036, 18)
	mgrlAddWheel(rig.darkMetal, rig.chrome, [3]float64{legXL, wheelR, 0.24}, [3]float64{0, 0, 1}, wheelR, 0.036, 18)

	// Lower log rack slats + stacked firewood logs.
	for i := 0; i < 4; i++ {
		z := -0.15 + float64(i)*0.10
		rig.darkMetal.addBox((legXL+legXR)/2, 0.24, z, legXR-legXL+0.04, 0.016, 0.03)
	}
	for i := 0; i < 3; i++ {
		lx := (legXL+legXR)/2 - 0.16 + float64(i)*0.16
		rig.wood.addCylinder([3]float64{lx, 0.29, -0.16}, [3]float64{lx, 0.29, 0.16}, 0.042, 0.038, 10, true, true)
	}

	// Front wooden prep shelf.
	rig.wood.addBox(barrelX, barrelY-0.14, barrelR+0.13, barrelLen-0.18, 0.026, 0.20)
	for _, sx := range []float64{-0.26, 0.26} {
		rig.darkMetal.addCylinder([3]float64{barrelX + sx, barrelY - 0.24, barrelR - 0.02}, [3]float64{barrelX + sx, barrelY - 0.15, barrelR + 0.18}, 0.008, 0.008, 8, true, true)
	}

	if opts.Tools {
		mgrlAddTools(rig.chrome, rig.wood, barrelX+0.30, barrelY-0.15, barrelR+0.23, 1.0)
	}
}

// mgrlBuildPark builds a public campground concrete-mounted pedestal swivel charcoal grill (~0.94 m tall).
func mgrlBuildPark(rig *mgrlRig, rng *mgrlRNG, opts mgrlOptions) {
	const (
		postTopY = 0.72
		boxW     = 0.52
		boxD     = 0.40
		boxH     = 0.20
	)

	// Concrete footing pad at y=0 and bolted steel flange.
	rig.stone.addCylinder([3]float64{0, 0.0, 0}, [3]float64{0, 0.055, 0}, 0.24, 0.22, 16, true, true)
	rig.darkMetal.addCylinder([3]float64{0, 0.055, 0}, [3]float64{0, 0.08, 0}, 0.11, 0.10, 12, true, true)

	// Sturdy vertical steel pedestal post with swivel collar.
	rig.darkMetal.addCylinder([3]float64{0, 0.08, 0}, [3]float64{0, postTopY, 0}, 0.042, 0.042, 14, true, true)
	rig.chrome.addCylinder([3]float64{0, postTopY - 0.06, 0}, [3]float64{0, postTopY - 0.02, 0}, 0.052, 0.052, 14, true, true)

	// Heavy open-top black steel firebox (bottom + 4 walls).
	wallT := 0.018
	rig.body.addBox(0, postTopY+wallT/2, 0, boxW, wallT, boxD)
	rig.body.addBox(-boxW/2+wallT/2, postTopY+boxH/2, 0, wallT, boxH, boxD)
	rig.body.addBox(boxW/2-wallT/2, postTopY+boxH/2, 0, wallT, boxH, boxD)
	rig.body.addBox(0, postTopY+boxH/2, -boxD/2+wallT/2, boxW, boxH, wallT)
	// Front wall is slightly lower for draft & ash rake-out.
	rig.body.addBox(0, postTopY+boxH*0.35, boxD/2-wallT/2, boxW, boxH*0.70, wallT)

	// Rear vertical ratchet posts for adjustable grate height.
	for _, sx := range []float64{-1, 1} {
		px := sx * (boxW/2 - 0.05)
		rig.darkMetal.addBox(px, postTopY+boxH+0.05, -boxD/2+0.02, 0.025, 0.14, 0.025)
	}

	// Charcoal bed and glowing embers.
	mgrlAddCoalBedRect(rng, rig.coal, rig.ember, 0, postTopY+0.03, 0, boxW-0.10, boxD-0.10, 26, opts.Lit)

	// Adjustable chrome cooking grate with coiled side handles; tilts up when open.
	grateY := postTopY + boxH - 0.02
	if opts.Open {
		// Swung upward ~55 degrees on rear pivot.
		pivot := [3]float64{0, grateY, -boxD/2 + 0.03}
		ang := -0.95
		mgrlAddGrateRectRotated(rig.chrome, 0, grateY, 0, boxW-0.05, boxD-0.06, 0.0055, 11, ang, pivot)
		for _, sx := range []float64{-1, 1} {
			p0 := mgrlRotAroundX([3]float64{sx * (boxW/2 + 0.01), grateY, 0.04}, pivot, ang)
			p1 := mgrlRotAroundX([3]float64{sx * (boxW/2 + 0.09), grateY, 0.04}, pivot, ang)
			rig.chrome.addCylinder(p0, p1, 0.012, 0.012, 10, true, true)
		}
	} else {
		mgrlAddGrateRect(rig.chrome, 0, grateY, 0, boxW-0.05, boxD-0.06, 0.0055, 11)
		for _, sx := range []float64{-1, 1} {
			rig.chrome.addCylinder([3]float64{sx * (boxW/2 - 0.01), grateY, 0.04}, [3]float64{sx * (boxW/2 + 0.09), grateY, 0.04}, 0.012, 0.012, 10, true, true)
		}
		mgrlAddGrillFood(rng, rig.food, rig.wood, 0, grateY+0.01, 0, boxW*0.32, boxD*0.28, false, false)
	}

	if opts.Tools {
		// Side utility hook & hanging tools.
		rig.darkMetal.addBox(boxW/2+0.06, postTopY+boxH-0.04, 0, 0.12, 0.016, 0.16)
		mgrlAddTools(rig.chrome, rig.wood, boxW/2+0.125, postTopY+boxH-0.05, 0.0, 1.0)
	}
}

// mgrlBuildHibachi builds a compact cast-iron Japanese yakitori charcoal brazier grill (~0.48 m wide, ~0.26 m tall).
func mgrlBuildHibachi(rig *mgrlRig, rng *mgrlRNG, opts mgrlOptions) {
	const (
		w     = 0.46
		d     = 0.24
		baseY = 0.055
		topY  = 0.23
	)

	// Wooden tabletop heat-shield base board + four short cast-iron feet.
	rig.wood.addBox(0, 0.014, 0, w+0.06, 0.028, d+0.06)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			rig.darkMetal.addCylinder(
				[3]float64{sx * (w/2 - 0.04), 0.028, sz * (d/2 - 0.03)},
				[3]float64{sx * (w/2 - 0.05), baseY + 0.01, sz * (d/2 - 0.035)},
				0.018, 0.015, 10, true, true,
			)
		}
	}

	// Cast-iron rectangular brazier body (open top).
	wallT := 0.022
	h := topY - baseY
	rig.body.addBox(0, baseY+wallT/2, 0, w, wallT, d)
	rig.body.addBox(-w/2+wallT/2, baseY+h/2, 0, wallT, h, d)
	rig.body.addBox(w/2-wallT/2, baseY+h/2, 0, wallT, h, d)
	rig.body.addBox(0, baseY+h/2, -d/2+wallT/2, w, h, wallT)
	rig.body.addBox(0, baseY+h/2, d/2-wallT/2, w, h, wallT)

	// Decorative chrome corner bands and sliding draft vent doors on front.
	rig.chrome.addBox(0, baseY+0.045, d/2+0.005, 0.14, 0.042, 0.010)
	rig.darkMetal.addBox(-0.03, baseY+0.045, d/2+0.012, 0.012, 0.024, 0.012)
	rig.darkMetal.addBox(0.03, baseY+0.045, d/2+0.012, 0.012, 0.024, 0.012)

	// Wooden side carrying handles.
	for _, sx := range []float64{-1, 1} {
		rig.chrome.addCylinder([3]float64{sx * (w / 2), baseY + h*0.65, -0.05}, [3]float64{sx * (w/2 + 0.045), baseY + h*0.65, -0.05}, 0.005, 0.005, 8, true, true)
		rig.chrome.addCylinder([3]float64{sx * (w / 2), baseY + h*0.65, 0.05}, [3]float64{sx * (w/2 + 0.045), baseY + h*0.65, 0.05}, 0.005, 0.005, 8, true, true)
		rig.wood.addCylinder([3]float64{sx * (w/2 + 0.045), baseY + h*0.65, -0.065}, [3]float64{sx * (w/2 + 0.045), baseY + h*0.65, 0.065}, 0.012, 0.012, 10, true, true)
	}

	// Binchotan charcoal bed and bright emissive embers.
	mgrlAddCoalBedRect(rng, rig.coal, rig.ember, 0, baseY+0.045, 0, w-0.08, d-0.07, 24, opts.Lit)

	// Chrome yakitori grate bars (raised/angled open if -open=true).
	if opts.Open {
		pivot := [3]float64{0, topY + 0.005, -d / 2}
		mgrlAddGrateRectRotated(rig.chrome, 0, topY+0.005, 0, w-0.03, d-0.03, 0.004, 10, -0.85, pivot)
	} else {
		mgrlAddGrateRect(rig.chrome, 0, topY+0.005, 0, w-0.03, d-0.03, 0.004, 10)
		mgrlAddGrillFood(rng, rig.food, rig.wood, 0, topY+0.018, 0, w*0.38, d*0.38, false, true)
	}

	// Compact tongs & spatula resting on wooden tray beside brazier.
	if opts.Tools {
		rig.chrome.addBox(0, 0.032, d/2+0.045, 0.22, 0.006, 0.014)
		rig.wood.addBox(0.11, 0.034, d/2+0.045, 0.08, 0.012, 0.018)
	}
}

// mgrlBuildBrick builds a built-in rustic backyard red-brick outdoor barbecue hearth with stone counter and chimney (~1.35 m wide, ~1.88 m tall).
func mgrlBuildBrick(rig *mgrlRig, rng *mgrlRNG, opts mgrlOptions) {
	const (
		totalW   = 1.34
		depth    = 0.68
		counterY = 0.82
		fireW    = 0.62
		fireH    = 0.26
	)

	// Left and right brick piers supporting the stone counter.
	pierW := (totalW - fireW) / 2
	rig.body.addBox(-totalW/2+pierW/2, counterY/2, 0, pierW, counterY, depth)
	rig.body.addBox(totalW/2-pierW/2, counterY/2, 0, pierW, counterY, depth)
	// Rear brick wall across full width.
	rig.body.addBox(0, counterY/2, -depth/2+0.08, totalW, counterY, 0.16)
	// Base hearth slab at y=0.
	rig.stone.addBox(0, 0.04, 0, totalW+0.06, 0.08, depth+0.06)

	// Firewood logs stacked inside the central lower alcove.
	for row := 0; row < 2; row++ {
		count := 4 - row
		for i := 0; i < count; i++ {
			x := -float64(count-1)*0.065 + float64(i)*0.13
			y := 0.125 + float64(row)*0.085
			rig.wood.addCylinder([3]float64{x, y, -0.18}, [3]float64{x, y, 0.22}, 0.045, 0.042, 10, true, true)
		}
	}

	// Subtle brick relief courses along the front piers (seeded).
	for _, side := range []float64{-1, 1} {
		cx := side * (totalW/2 - pierW/2)
		for row := 1; row <= 7; row++ {
			by := float64(row) * 0.10
			jitter := (rng.float64() - 0.5) * 0.008
			rig.body.addBox(cx+jitter, by, depth/2+0.006, pierW-0.02, 0.072, 0.012)
		}
	}

	// Stone prep countertop slabs flanking the central firebox and bridging above the log alcove.
	rig.stone.addBox(0, counterY+0.03, 0, totalW+0.06, 0.06, depth+0.06)

	// Raised brick firebox side walls and rear wall.
	fbBaseY := counterY + 0.06
	rig.body.addBox(-fireW/2-0.055, fbBaseY+fireH/2, -0.02, 0.11, fireH, depth-0.06)
	rig.body.addBox(fireW/2+0.055, fbBaseY+fireH/2, -0.02, 0.11, fireH, depth-0.06)
	rig.body.addBox(0, fbBaseY+fireH/2, -depth/2+0.08, fireW+0.22, fireH, 0.16)

	// Charcoal bed, glowing embers, chrome grate, and grilling food.
	mgrlAddCoalBedRect(rng, rig.coal, rig.ember, 0, fbBaseY+0.035, 0.02, fireW-0.08, depth-0.24, 30, opts.Lit)
	mgrlAddGrateRect(rig.chrome, 0, fbBaseY+fireH-0.04, 0.03, fireW-0.02, depth-0.20, 0.006, 12)
	mgrlAddGrillFood(rng, rig.food, rig.wood, 0, fbBaseY+fireH-0.025, 0.03, fireW*0.36, depth*0.22, false, false)

	// Hinged iron hood/cover over firebox.
	lidAngle := 0.0
	if opts.Open {
		lidAngle = -1.10
	}
	pivot := [3]float64{0, fbBaseY + fireH, -depth/2 + 0.16}
	rig.darkMetal.addRotBox(
		mgrlRotAroundX([3]float64{0, fbBaseY + fireH + 0.015, 0.04}, pivot, lidAngle),
		[3]float64{fireW + 0.04, 0.022, depth - 0.18},
		[3]float64{lidAngle, 0, 0},
	)
	rig.wood.addCylinder(
		mgrlRotAroundX([3]float64{-0.12, fbBaseY + fireH + 0.05, depth/2 - 0.04}, pivot, lidAngle),
		mgrlRotAroundX([3]float64{0.12, fbBaseY + fireH + 0.05, depth/2 - 0.04}, pivot, lidAngle),
		0.014, 0.014, 10, true, true,
	)

	// Tapered brick chimney hood rising behind the firebox to y=1.88.
	chimBaseY := fbBaseY + fireH
	rig.body.addBox(0, chimBaseY+0.14, -depth/2+0.14, fireW+0.22, 0.28, 0.28)
	rig.body.addBox(0, chimBaseY+0.38, -depth/2+0.13, fireW+0.02, 0.22, 0.24)
	rig.body.addBox(0, chimBaseY+0.62, -depth/2+0.12, fireW-0.16, 0.28, 0.22)
	// Stone chimney crown cap.
	rig.stone.addBox(0, chimBaseY+0.78, -depth/2+0.12, fireW-0.08, 0.05, 0.28)

	if opts.Tools {
		mgrlAddTools(rig.chrome, rig.wood, totalW/2+0.045, counterY+0.02, 0.08, 1.0)
	}
}

// -----------------------------------------------------------------------------
// Reusable prop components
// -----------------------------------------------------------------------------

func mgrlAddWheel(rubber, chrome *mgrlMesh, center, axis [3]float64, radius, width float64, segs int) {
	ax := mgrlNorm(axis)
	half := mgrlScale(ax, width/2)
	p0 := mgrlSub(center, half)
	p1 := mgrlAdd(center, half)
	rubber.addCylinder(p0, p1, radius, radius, segs, true, true)
	hubHalf := mgrlScale(ax, width/2+0.004)
	chrome.addCylinder(mgrlSub(center, hubHalf), mgrlAdd(center, hubHalf), radius*0.52, radius*0.52, segs, true, true)
}

func mgrlAddGrateRound(m *mgrlMesh, cx, cy, cz, radius, barRadius, spacing float64) {
	// Outer ring built from cylinder segments.
	segs := 24
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2 * math.Pi
		p0 := [3]float64{cx + math.Cos(a0)*radius, cy, cz + math.Sin(a0)*radius}
		p1 := [3]float64{cx + math.Cos(a1)*radius, cy, cz + math.Sin(a1)*radius}
		m.addCylinder(p0, p1, barRadius*1.2, barRadius*1.2, 6, false, false)
	}
	// Parallel cooking bars spanning the chord.
	for z := -radius + spacing; z < radius-spacing*0.5; z += spacing {
		halfX := math.Sqrt(math.Max(0, radius*radius-z*z))
		if halfX < 0.02 {
			continue
		}
		m.addCylinder(
			[3]float64{cx - halfX, cy, cz + z},
			[3]float64{cx + halfX, cy, cz + z},
			barRadius, barRadius, 6, true, true,
		)
	}
	// Cross support bar.
	m.addCylinder([3]float64{cx, cy - barRadius, cz - radius}, [3]float64{cx, cy - barRadius, cz + radius}, barRadius, barRadius, 6, true, true)
}

func mgrlAddGrateRect(m *mgrlMesh, cx, cy, cz, width, depth, barRadius float64, bars int) {
	mgrlAddGrateRectRotated(m, cx, cy, cz, width, depth, barRadius, bars, 0, [3]float64{})
}

func mgrlAddGrateRectRotated(m *mgrlMesh, cx, cy, cz, width, depth, barRadius float64, bars int, rotX float64, pivot [3]float64) {
	xform := func(p [3]float64) [3]float64 {
		if rotX == 0 {
			return p
		}
		return mgrlRotAroundX(p, pivot, rotX)
	}
	hw, hd := width/2, depth/2
	// Frame perimeter.
	m.addCylinder(xform([3]float64{cx - hw, cy, cz - hd}), xform([3]float64{cx + hw, cy, cz - hd}), barRadius*1.25, barRadius*1.25, 6, true, true)
	m.addCylinder(xform([3]float64{cx - hw, cy, cz + hd}), xform([3]float64{cx + hw, cy, cz + hd}), barRadius*1.25, barRadius*1.25, 6, true, true)
	m.addCylinder(xform([3]float64{cx - hw, cy, cz - hd}), xform([3]float64{cx - hw, cy, cz + hd}), barRadius*1.25, barRadius*1.25, 6, true, true)
	m.addCylinder(xform([3]float64{cx + hw, cy, cz - hd}), xform([3]float64{cx + hw, cy, cz + hd}), barRadius*1.25, barRadius*1.25, 6, true, true)

	if bars < 2 {
		bars = 2
	}
	for i := 1; i < bars; i++ {
		t := float64(i) / float64(bars)
		x := cx - hw + t*width
		m.addCylinder(xform([3]float64{x, cy, cz - hd}), xform([3]float64{x, cy, cz + hd}), barRadius, barRadius, 6, true, true)
	}
}

func mgrlAddCoalBedRound(rng *mgrlRNG, coal, ember *mgrlMesh, cx, cy, cz, radius float64, count int, lit bool) {
	for i := 0; i < count; i++ {
		ang := rng.float64() * 2 * math.Pi
		r := math.Sqrt(rng.float64()) * radius
		x := cx + math.Cos(ang)*r
		z := cz + math.Sin(ang)*r
		s := 0.022 + rng.float64()*0.020
		target := coal
		if lit && (r < radius*0.65 && rng.float64() < 0.55) {
			target = ember
		}
		target.addRotBox(
			[3]float64{x, cy + s*0.35, z},
			[3]float64{s * 1.2, s * 0.72, s},
			[3]float64{rng.float64() * 0.5, rng.float64() * math.Pi, rng.float64() * 0.5},
		)
	}
}

func mgrlAddCoalBedRect(rng *mgrlRNG, coal, ember *mgrlMesh, cx, cy, cz, width, depth float64, count int, lit bool) {
	for i := 0; i < count; i++ {
		rx := (rng.float64() - 0.5) * width
		rz := (rng.float64() - 0.5) * depth
		s := 0.024 + rng.float64()*0.022
		target := coal
		if lit && math.Abs(rx) < width*0.38 && math.Abs(rz) < depth*0.38 && rng.float64() < 0.55 {
			target = ember
		}
		target.addRotBox(
			[3]float64{cx + rx, cy + s*0.35, cz + rz},
			[3]float64{s * 1.25, s * 0.7, s},
			[3]float64{rng.float64() * 0.5, rng.float64() * math.Pi, rng.float64() * 0.5},
		)
	}
}

func mgrlAddGrillFood(rng *mgrlRNG, food, wood *mgrlMesh, cx, cy, cz, rx, rz float64, round, yakitori bool) {
	if yakitori {
		// Row of 5 yakitori skewers.
		for i := 0; i < 5; i++ {
			sx := cx - rx*0.85 + float64(i)*(rx*1.7/4.0)
			wood.addCylinder([3]float64{sx, cy, cz - rz*1.25}, [3]float64{sx, cy, cz + rz*1.25}, 0.003, 0.003, 6, true, true)
			for j := 0; j < 4; j++ {
				sz := cz - rz*0.65 + float64(j)*(rz*1.3/3.0) + (rng.float64()-0.5)*0.008
				food.addRotBox([3]float64{sx, cy + 0.004, sz}, [3]float64{0.024, 0.018, 0.026}, [3]float64{0, rng.float64() * 0.6, 0})
			}
		}
		return
	}

	// Burgers and sausages.
	pattyOffsets := [][2]float64{
		{-0.45, -0.35},
		{0.15, -0.40},
		{-0.35, 0.32},
	}
	for _, off := range pattyOffsets {
		px := cx + off[0]*rx + (rng.float64()-0.5)*0.015
		pz := cz + off[1]*rz + (rng.float64()-0.5)*0.015
		if round && math.Hypot(px-cx, pz-cz) > rx*0.85 {
			continue
		}
		food.addCylinder([3]float64{px, cy, pz}, [3]float64{px, cy + 0.020, pz}, 0.044, 0.042, 12, true, true)
	}
	// Two grilled sausages.
	for i := 0; i < 2; i++ {
		sx := cx + (0.35+float64(i)*0.22)*rx
		sz := cz + (0.18-float64(i)*0.12)*rz
		food.addCylinder([3]float64{sx - 0.05, cy + 0.014, sz - 0.02}, [3]float64{sx + 0.05, cy + 0.014, sz + 0.02}, 0.014, 0.014, 10, true, true)
	}
}

func mgrlAddTools(chrome, wood *mgrlMesh, x, y, z, facingZ float64) {
	// Spatula hanging down at z - 0.04.
	sz := z - 0.04*facingZ
	wood.addCylinder([3]float64{x, y - 0.02, sz}, [3]float64{x, y - 0.13, sz}, 0.010, 0.011, 8, true, true)
	chrome.addCylinder([3]float64{x, y - 0.13, sz}, [3]float64{x, y - 0.28, sz}, 0.004, 0.004, 6, true, true)
	chrome.addBox(x, y-0.33, sz, 0.005, 0.10, 0.065)

	// Tongs hanging down at z + 0.04.
	tz := z + 0.04*facingZ
	chrome.addCylinder([3]float64{x, y - 0.02, tz - 0.006}, [3]float64{x, y - 0.30, tz - 0.022}, 0.0045, 0.0045, 6, true, true)
	chrome.addCylinder([3]float64{x, y - 0.02, tz + 0.006}, [3]float64{x, y - 0.30, tz + 0.022}, 0.0045, 0.0045, 6, true, true)
	chrome.addBox(x, y-0.31, tz-0.024, 0.005, 0.032, 0.018)
	chrome.addBox(x, y-0.31, tz+0.024, 0.005, 0.032, 0.018)
}

func mgrlAddPropaneTank(body, chrome *mgrlMesh, cx, y0, cz, scale float64) {
	s := scale
	// Foot ring, rounded cylinder, and top collar guard.
	prof := [][2]float64{
		{0.105 * s, y0},
		{0.105 * s, y0 + 0.03*s},
		{0.145 * s, y0 + 0.07*s},
		{0.150 * s, y0 + 0.12*s},
		{0.150 * s, y0 + 0.32*s},
		{0.138 * s, y0 + 0.37*s},
		{0.080 * s, y0 + 0.40*s},
		{0.080 * s, y0 + 0.46*s},
		{0.070 * s, y0 + 0.46*s},
		{0.070 * s, y0 + 0.405*s},
	}
	body.addLathe(cx, 0, cz, prof, 18, 0, [3]float64{})
	// Valve stem and handwheel.
	chrome.addCylinder([3]float64{cx, y0 + 0.40*s, cz}, [3]float64{cx, y0 + 0.455*s, cz}, 0.014*s, 0.014*s, 10, true, true)
	chrome.addCylinder([3]float64{cx, y0 + 0.445*s, cz}, [3]float64{cx, y0 + 0.460*s, cz}, 0.036*s, 0.036*s, 12, true, true)
}

func mgrlAddCurvedHood(m *mgrlMesh, cx, cy, cz, width, radius float64, segs int, rotX float64, pivot [3]float64) {
	mgrlAddBarrelHalf(m, cx, cy, cz, width, radius, true, segs, rotX, pivot)
}

func mgrlAddBarrelHalf(m *mgrlMesh, cx, cy, cz, length, radius float64, upper bool, segs int, rotX float64, pivot [3]float64) {
	xform := func(p [3]float64) [3]float64 {
		if rotX == 0 {
			return p
		}
		return mgrlRotAroundX(p, pivot, rotX)
	}
	xformN := func(n [3]float64) [3]float64 {
		if rotX == 0 {
			return n
		}
		return mgrlRotX(n, rotX)
	}

	x0 := cx - length/2
	x1 := cx + length/2
	startA := 0.0
	endA := math.Pi
	if !upper {
		startA = math.Pi
		endA = 2 * math.Pi
	}

	// Curved outer shell.
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startA + t0*(endA-startA)
		a1 := startA + t1*(endA-startA)
		n0 := [3]float64{0, math.Sin(a0), math.Cos(a0)}
		n1 := [3]float64{0, math.Sin(a1), math.Cos(a1)}

		p00 := xform([3]float64{x0, cy + n0[1]*radius, cz + n0[2]*radius})
		p10 := xform([3]float64{x1, cy + n0[1]*radius, cz + n0[2]*radius})
		p11 := xform([3]float64{x1, cy + n1[1]*radius, cz + n1[2]*radius})
		p01 := xform([3]float64{x0, cy + n1[1]*radius, cz + n1[2]*radius})

		rn0 := xformN(n0)
		rn1 := xformN(n1)
		v0 := m.addVert(p00, rn0, 0, t0)
		v1 := m.addVert(p10, rn0, 1, t0)
		v2 := m.addVert(p11, rn1, 1, t1)
		v3 := m.addVert(p01, rn1, 0, t1)
		m.addQuad(v0, v1, v2, v3)
	}

	// Semicircular end caps at x0 and x1.
	for _, end := range []struct {
		x  float64
		nx float64
	}{{x0, -1}, {x1, 1}} {
		cPos := xform([3]float64{end.x, cy, cz})
		capN := xformN([3]float64{end.nx, 0, 0})
		cID := m.addVert(cPos, capN, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			a := startA + t*(endA-startA)
			p := xform([3]float64{end.x, cy + math.Sin(a)*radius, cz + math.Cos(a)*radius})
			ring[i] = m.addVert(p, capN, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for i := 0; i < segs; i++ {
			m.addTri(cID, ring[i], ring[i+1])
		}
	}
}

// -----------------------------------------------------------------------------
// Low-level mesh builder & math helpers
// -----------------------------------------------------------------------------

type mgrlMesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mgrlMesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.nrm,
		UVs:       m.uv,
		Indices:   m.idx,
	})
}

func (m *mgrlMesh) groundAndScale(shiftY, scale float64) {
	for i, p := range m.pos {
		m.pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * scale),
			Y: float32((float64(p.Y) + shiftY) * scale),
			Z: float32(float64(p.Z) * scale),
		}
	}
}

func (m *mgrlMesh) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mgrlNorm(n)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mgrlMesh) addTri(i0, i1, i2 uint32) {
	p0 := [3]float64{float64(m.pos[i0].X), float64(m.pos[i0].Y), float64(m.pos[i0].Z)}
	p1 := [3]float64{float64(m.pos[i1].X), float64(m.pos[i1].Y), float64(m.pos[i1].Z)}
	p2 := [3]float64{float64(m.pos[i2].X), float64(m.pos[i2].Y), float64(m.pos[i2].Z)}
	face := mgrlCross(mgrlSub(p1, p0), mgrlSub(p2, p0))
	if mgrlLen(face) < 1e-12 {
		return
	}
	avgN := [3]float64{
		float64(m.nrm[i0].X + m.nrm[i1].X + m.nrm[i2].X),
		float64(m.nrm[i0].Y + m.nrm[i1].Y + m.nrm[i2].Y),
		float64(m.nrm[i0].Z + m.nrm[i1].Z + m.nrm[i2].Z),
	}
	if mgrlDot(face, avgN) < 0 {
		m.idx = append(m.idx, i0, i2, i1)
	} else {
		m.idx = append(m.idx, i0, i1, i2)
	}
}

func (m *mgrlMesh) addQuad(i0, i1, i2, i3 uint32) {
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mgrlMesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addRotBox([3]float64{cx, cy, cz}, [3]float64{sx, sy, sz}, [3]float64{})
}

func (m *mgrlMesh) addRotBox(center, size, rotXYZ [3]float64) {
	hx, hy, hz := size[0]/2, size[1]/2, size[2]/2
	faces := []struct {
		n    [3]float64
		quad [4][3]float64
	}{
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mgrlRotEuler(f.n, rotXYZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mgrlAdd(center, mgrlRotEuler(f.quad[i], rotXYZ))
			ids[i] = m.addVert(rp, rn, uvs[i][0], uvs[i][1])
		}
		m.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (m *mgrlMesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mgrlSub(p1, p0)
	length := mgrlLen(axis)
	if length < 1e-8 || segs < 3 {
		return
	}
	dir := mgrlScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mgrlDot(dir, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mgrlNorm(mgrlCross(ref, dir))
	vAxis := mgrlCross(dir, uAxis)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mgrlAdd(mgrlScale(uAxis, ca), mgrlScale(vAxis, sa))
		q0 := mgrlAdd(p0, mgrlScale(radial, r0))
		q1 := mgrlAdd(p1, mgrlScale(radial, r1))
		ring0[i] = m.addVert(q0, radial, t, 0)
		ring1[i] = m.addVert(q1, radial, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n := mgrlScale(dir, -1)
		c := m.addVert(p0, n, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			radial := mgrlAdd(mgrlScale(uAxis, math.Cos(ang)), mgrlScale(vAxis, math.Sin(ang)))
			q := mgrlAdd(p0, mgrlScale(radial, r0))
			cRing[i] = m.addVert(q, n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.addTri(c, cRing[i+1], cRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n := dir
		c := m.addVert(p1, n, 0.5, 0.5)
		cRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			radial := mgrlAdd(mgrlScale(uAxis, math.Cos(ang)), mgrlScale(vAxis, math.Sin(ang)))
			q := mgrlAdd(p1, mgrlScale(radial, r1))
			cRing[i] = m.addVert(q, n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.addTri(c, cRing[i], cRing[i+1])
		}
	}
}

func (m *mgrlMesh) addLathe(cx, cy, cz float64, profile [][2]float64, segs int, rotX float64, pivot [3]float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	xform := func(p [3]float64) [3]float64 {
		if rotX == 0 {
			return p
		}
		return mgrlRotAroundX(p, pivot, rotX)
	}
	xformN := func(n [3]float64) [3]float64 {
		if rotX == 0 {
			return n
		}
		return mgrlRotX(n, rotX)
	}

	rows := make([][]uint32, len(profile))
	for j, pt := range profile {
		r, y := pt[0], pt[1]
		// Estimate 2D profile normal (dr, dy) rotated 90 degrees outward.
		var dr, dy float64
		if j == 0 {
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		} else if j == len(profile)-1 {
			dr = r - profile[j-1][0]
			dy = y - profile[j-1][1]
		} else {
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		if nl < 1e-8 {
			nr, ny = 1, 0
		} else {
			nr /= nl
			ny /= nl
		}

		vCoord := float64(j) / float64(len(profile)-1)
		row := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			uCoord := float64(i) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := xform([3]float64{cx + ca*r, cy + y, cz + sa*r})
			n := xformN([3]float64{ca * nr, ny, sa * nr})
			row[i] = m.addVert(p, n, uCoord, vCoord)
		}
		rows[j] = row
	}
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < segs; i++ {
			m.addQuad(rows[j][i], rows[j][i+1], rows[j+1][i+1], rows[j+1][i])
		}
	}
}

type mgrlRNG struct {
	state uint64
}

func mgrlNewRNG(seed int64) *mgrlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mgrlRNG{state: s}
}

func (r *mgrlRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mgrlRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func mgrlRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mgrlSRGBToLinear(float64(r) / 255.0),
		mgrlSRGBToLinear(float64(g) / 255.0),
		mgrlSRGBToLinear(float64(b) / 255.0),
	}
}

func mgrlSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mgrlCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mgrlAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mgrlSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mgrlScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mgrlDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mgrlCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgrlLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mgrlNorm(a [3]float64) [3]float64 {
	l := mgrlLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mgrlRotX(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0], v[1]*c - v[2]*s, v[1]*s + v[2]*c}
}

func mgrlRotY(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0]*c + v[2]*s, v[1], -v[0]*s + v[2]*c}
}

func mgrlRotZ(v [3]float64, a float64) [3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0]*c - v[1]*s, v[0]*s + v[1]*c, v[2]}
}

func mgrlRotEuler(v, rotXYZ [3]float64) [3]float64 {
	out := v
	if rotXYZ[0] != 0 {
		out = mgrlRotX(out, rotXYZ[0])
	}
	if rotXYZ[1] != 0 {
		out = mgrlRotY(out, rotXYZ[1])
	}
	if rotXYZ[2] != 0 {
		out = mgrlRotZ(out, rotXYZ[2])
	}
	return out
}

func mgrlRotAroundX(p, pivot [3]float64, a float64) [3]float64 {
	return mgrlAdd(pivot, mgrlRotX(mgrlSub(p, pivot), a))
}

func mgrlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgrill-*.tmp")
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
