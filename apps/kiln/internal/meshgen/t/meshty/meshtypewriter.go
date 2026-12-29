package meshty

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mtypDefaultPreset   = "classic"
	mtypDefaultScale    = 1.0
	mtypDefaultPaper    = true
	mtypDefaultCarriage = 0.0
	mtypDefaultRibbon   = false
	mtypDefaultSeed     = int64(1)
)

var MeshtypewriterCommand = &clikit.Command{
	Name:    "meshtypewriter",
	Summary: "Generate procedural vintage mechanical and electric typewriter prop GLBs (classic, portable, noir, electric, brass, weathered)",
	Define:  mtypDefine,
}

type mtypOptions struct {
	Preset   string
	Scale    float64
	Paper    bool
	Carriage float64
	Ribbon   bool
	Color    string
	Seed     int64
}

type mtypResult struct {
	clikit.Result
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Color     string     `json:"color"`
	Scale     float64    `json:"scale"`
	Paper     bool       `json:"paper"`
	Carriage  float64    `json:"carriage"`
	Ribbon    bool       `json:"ribbon"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

func mtypDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		paper    bool
		carriage float64
		ribbon   bool
		color    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mtypDefaultPreset, "typewriter `style`: classic, portable, noir, electric, brass, or weathered")
	fs.Float64Var(&scale, "scale", mtypDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&paper, "paper", mtypDefaultPaper, "include fed paper sheet curling out of the platen roller")
	fs.Float64Var(&carriage, "carriage", mtypDefaultCarriage, "horizontal carriage slide `offset` (-1.0..1.0)")
	fs.BoolVar(&ribbon, "ribbon", mtypDefaultRibbon, "include adjacent spare ink-ribbon tin")
	fs.StringVar(&color, "color", "", "body finish `color`: black, mint, red, cream, brass, or weathered (empty uses style default)")
	fs.Int64Var(&seed, "seed", mtypDefaultSeed, "deterministic PRNG `seed` for subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh typewriter takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh typewriter needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "classic", "portable", "noir", "electric", "brass", "weathered":
		default:
			return clikit.Usagef("-style must be classic, portable, noir, electric, brass, or weathered, got %q", preset)
		}

		if !mtypIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if !mtypIsFinite(carriage) || carriage < -1.0 || carriage > 1.0 {
			return clikit.Usagef("-carriage must be finite and in [-1.0, 1.0], got %v", carriage)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "black", "mint", "red", "cream", "brass", "weathered":
			default:
				return clikit.Usagef("-color must be black, mint, red, cream, brass, or weathered, got %q", color)
			}
		}

		opts := mtypOptions{
			Preset:   preset,
			Scale:    scale,
			Paper:    paper,
			Carriage: carriage,
			Ribbon:   ribbon,
			Color:    color,
			Seed:     seed,
		}

		doc, err := mtypWriteGLB(outPath, opts)
		if err != nil {
			return err
		}
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshtypewriter"}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, paper=%t, carriage=%.2f, ribbon=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Color, doc.Scale, doc.Paper, doc.Carriage, doc.Ribbon, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mtypPalette struct {
	bodyHex     string
	bodyRough   float32
	bodyMetal   float32
	chromeHex   string
	chromeRough float32
	chromeMetal float32
	keycapHex   string
	keycapRough float32
	rubberHex   string
	ribbonHex   string
	paperHex    string
	accentHex   string
	accentRough float32
	accentMetal float32
}

func mtypDefaultColorForPreset(preset string) string {
	switch preset {
	case "portable":
		return "mint"
	case "electric":
		return "cream"
	case "brass":
		return "brass"
	case "weathered":
		return "weathered"
	default:
		return "black"
	}
}

func mtypResolvePalette(preset, color string) mtypPalette {
	pal := mtypPalette{
		bodyHex:     "#16171a",
		bodyRough:   0.22,
		bodyMetal:   0.16,
		chromeHex:   "#d4d8de",
		chromeRough: 0.16,
		chromeMetal: 0.94,
		keycapHex:   "#ebe4d0",
		keycapRough: 0.24,
		rubberHex:   "#1b1c1f",
		ribbonHex:   "#9c1d22",
		paperHex:    "#f3efe4",
		accentHex:   "#27292e",
		accentRough: 0.55,
		accentMetal: 0.20,
	}

	switch preset {
	case "portable":
		pal.keycapHex = "#f0ede4"
		pal.accentHex = "#3a3532"
		pal.accentRough = 0.72
		pal.accentMetal = 0.04
	case "noir":
		pal.keycapHex = "#dfd4b8"
		pal.paperHex = "#ece2c8"
		pal.accentHex = "#b88c3a"
		pal.accentRough = 0.28
		pal.accentMetal = 0.85
	case "electric":
		pal.keycapHex = "#242830"
		pal.keycapRough = 0.36
		pal.chromeHex = "#c4c9d0"
		pal.chromeRough = 0.24
		pal.accentHex = "#355c82"
		pal.accentRough = 0.34
		pal.accentMetal = 0.08
	case "brass":
		pal.chromeHex = "#d69448"
		pal.chromeRough = 0.22
		pal.chromeMetal = 0.90
		pal.keycapHex = "#f1e6cc"
		pal.paperHex = "#e8dac0"
		pal.accentHex = "#4f2214"
		pal.accentRough = 0.36
		pal.accentMetal = 0.04
	case "weathered":
		pal.chromeHex = "#8c8778"
		pal.chromeRough = 0.48
		pal.chromeMetal = 0.72
		pal.keycapHex = "#c7ba97"
		pal.keycapRough = 0.52
		pal.paperHex = "#d8c79e"
		pal.ribbonHex = "#5e2524"
		pal.accentHex = "#38352f"
		pal.accentRough = 0.78
		pal.accentMetal = 0.15
	}

	switch color {
	case "black":
		pal.bodyHex = "#16171a"
		pal.bodyRough = 0.22
		pal.bodyMetal = 0.16
	case "mint":
		pal.bodyHex = "#7bc2b2"
		pal.bodyRough = 0.20
		pal.bodyMetal = 0.08
	case "red":
		pal.bodyHex = "#a62426"
		pal.bodyRough = 0.20
		pal.bodyMetal = 0.10
	case "cream":
		pal.bodyHex = "#dfd8c6"
		pal.bodyRough = 0.34
		pal.bodyMetal = 0.04
	case "brass":
		pal.bodyHex = "#c79a44"
		pal.bodyRough = 0.22
		pal.bodyMetal = 0.88
	case "weathered":
		pal.bodyHex = "#2c2b28"
		pal.bodyRough = 0.64
		pal.bodyMetal = 0.24
	}
	return pal
}

type mtypSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtypMeshSet struct {
	body   *mtypSubmesh
	chrome *mtypSubmesh
	keycap *mtypSubmesh
	rubber *mtypSubmesh
	ribbon *mtypSubmesh
	paper  *mtypSubmesh
	accent *mtypSubmesh
}

func mtypNewMeshSet() *mtypMeshSet {
	return &mtypMeshSet{
		body:   &mtypSubmesh{},
		chrome: &mtypSubmesh{},
		keycap: &mtypSubmesh{},
		rubber: &mtypSubmesh{},
		ribbon: &mtypSubmesh{},
		paper:  &mtypSubmesh{},
		accent: &mtypSubmesh{},
	}
}

func (ms *mtypMeshSet) all() []*mtypSubmesh {
	return []*mtypSubmesh{
		ms.body, ms.chrome, ms.keycap, ms.rubber, ms.ribbon, ms.paper, ms.accent,
	}
}

func mtypBuildModel(opts mtypOptions) (*scenemodel.Built, mtypResult, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtypDefaultPreset
	}
	switch preset {
	case "classic", "portable", "noir", "electric", "brass", "weathered":
	default:
		return nil, mtypResult{}, fmt.Errorf("gen mesh typewriter: unsupported style %q", opts.Preset)
	}
	if !mtypIsFinite(opts.Scale) || opts.Scale <= 0 {
		return nil, mtypResult{}, fmt.Errorf("gen mesh typewriter: scale must be finite and > 0, got %v", opts.Scale)
	}
	if !mtypIsFinite(opts.Carriage) || opts.Carriage < -1.0 || opts.Carriage > 1.0 {
		return nil, mtypResult{}, fmt.Errorf("gen mesh typewriter: carriage must be in [-1.0, 1.0], got %v", opts.Carriage)
	}

	color := strings.ToLower(strings.TrimSpace(opts.Color))
	if color == "" {
		color = mtypDefaultColorForPreset(preset)
	}
	switch color {
	case "black", "mint", "red", "cream", "brass", "weathered":
	default:
		return nil, mtypResult{}, fmt.Errorf("gen mesh typewriter: unsupported color %q", opts.Color)
	}

	ms := mtypNewMeshSet()
	rng := mtypNewRNG(opts.Seed)

	switch preset {
	case "classic":
		mtypBuildDesktopMechanical(ms, rng, opts.Paper, opts.Carriage, false, false)
	case "portable":
		mtypBuildPortable(ms, rng, opts.Paper, opts.Carriage)
	case "noir":
		mtypBuildDesktopMechanical(ms, rng, opts.Paper, opts.Carriage, false, false)
		mtypBuildNoirVignette(ms, rng)
	case "electric":
		mtypBuildElectric(ms, rng, opts.Paper, opts.Carriage)
	case "brass":
		mtypBuildDesktopMechanical(ms, rng, opts.Paper, opts.Carriage, true, false)
		mtypBuildBrassGearsAndPlinth(ms)
	case "weathered":
		mtypBuildDesktopMechanical(ms, rng, opts.Paper, opts.Carriage, false, true)
	}

	// Add optional spare ink-ribbon tin beside the typewriter (noir already includes one).
	if opts.Ribbon && preset != "noir" {
		mtypAddRibbonTin(ms, 0.255, 0.0, 0.06, rng)
	}

	// Ground cleanly to y=0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range ms.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	sc := float32(opts.Scale)
	yOff := float32(minY)
	for _, sm := range ms.all() {
		for i := range sm.positions {
			p := sm.positions[i]
			sm.positions[i] = math3d.Vec3{
				X: p.X * sc,
				Y: (p.Y - yOff) * sc,
				Z: p.Z * sc,
			}
		}
	}

	pal := mtypResolvePalette(preset, color)
	makeMat := func(name, hex string, rough, metal float32) scenemodel.Material {
		rgb := mtypMustHexLinear(hex)
		return scenemodel.Material{
			Name:        name,
			DoubleSided: name == "typewriter_paper", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(rgb[0]),
				Y: float32(rgb[1]),
				Z: float32(rgb[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	entries := []struct {
		mesh *mtypSubmesh
		mat  scenemodel.Material
	}{
		{ms.body, makeMat("typewriter_body", pal.bodyHex, pal.bodyRough, pal.bodyMetal)},
		{ms.chrome, makeMat("typewriter_chrome", pal.chromeHex, pal.chromeRough, pal.chromeMetal)},
		{ms.keycap, makeMat("typewriter_keycap", pal.keycapHex, pal.keycapRough, 0.02)},
		{ms.rubber, makeMat("typewriter_rubber", pal.rubberHex, 0.82, 0.02)},
		{ms.ribbon, makeMat("typewriter_ribbon", pal.ribbonHex, 0.55, 0.12)},
		{ms.paper, makeMat("typewriter_paper", pal.paperHex, 0.86, 0.0)},
		{ms.accent, makeMat("typewriter_accent", pal.accentHex, pal.accentRough, pal.accentMetal)},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   authorwinding.FaceOutward(e.mesh.positions, e.mesh.normals, e.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("typewriter")
	if err := root.AddChild(node); err != nil {
		return nil, mtypResult{}, fmt.Errorf("gen mesh typewriter: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"typewriter": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "typewriter",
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

	rep := mtypResult{
		Preset:    preset,
		Color:     color,
		Scale:     opts.Scale,
		Paper:     opts.Paper,
		Carriage:  opts.Carriage,
		Ribbon:    opts.Ribbon || preset == "noir",
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mtypCleanVec3(bMin),
		BoundsMax: mtypCleanVec3(bMax),
	}
	return built, rep, nil
}

func mtypWriteGLB(outPath string, opts mtypOptions) (mtypResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mtypResult{}, errors.New("gen mesh typewriter: output path is required")
	}

	built, rep, err := mtypBuildModel(opts)
	if err != nil {
		return mtypResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mtypResult{}, fmt.Errorf("gen mesh typewriter: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mtypResult{}, fmt.Errorf("gen mesh typewriter: mkdir: %w", err)
	}
	if err := mtypWriteFileAtomic(outPath, glbBytes); err != nil {
		return mtypResult{}, fmt.Errorf("gen mesh typewriter: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mtypBuildDesktopMechanical builds the iconic 1930s Underwood-style desktop mechanical typewriter.
func mtypBuildDesktopMechanical(ms *mtypMeshSet, rng *mtypRNG, withPaper bool, carriage float64, ornate, weathered bool) {
	baseY := 0.012
	if ornate {
		// Brass preset rests on a mahogany plinth.
		baseY = 0.032
	}

	// Four vulcanized rubber feet (grounded at y=0 for standard presets).
	if !ornate {
		footPos := [][2]float64{{-0.145, -0.115}, {0.145, -0.115}, {-0.145, 0.125}, {0.145, 0.125}}
		for _, fp := range footPos {
			mtypAddCylinderY(ms.rubber, fp[0], 0.0, baseY, fp[1], 0.015, 0.013, 12)
		}
	}

	// Lower cast-iron chassis frame and recessed keyboard skirt.
	mtypAddBox(ms.body, 0, baseY+0.014, 0.010, 0.340, 0.028, 0.300)
	// Recessed dark inner floor under keys and typebar well.
	mtypAddBox(ms.accent, 0, baseY+0.030, 0.015, 0.296, 0.008, 0.260)

	// Left and right sculpted side cheeks rising from keyboard apron to rear carriage bridge.
	for _, side := range []float64{-1, 1} {
		cx := side * 0.156
		// Rear tall side wall.
		mtypAddTaperedBox(ms.body, cx, baseY+0.028, baseY+0.132, -0.055, 0.028, 0.165, 0.024, 0.135, -0.010)
		// Front sloped cheek flanking the keyboard.
		mtypAddTaperedBox(ms.body, cx, baseY+0.028, baseY+0.072, 0.088, 0.026, 0.135, 0.022, 0.095, -0.020)
		// Chrome decorative pinstripe trim along side cheek.
		mtypAddBox(ms.chrome, side*0.169, baseY+0.052, -0.045, 0.003, 0.005, 0.155)
		// Side ribbon-spool turret housing.
		mtypAddCylinderY(ms.body, side*0.115, baseY+0.072, baseY+0.122, -0.025, 0.044, 0.042, 18)
	}

	// Rear backplate and top bridge deck behind the typebar basket.
	mtypAddTaperedBox(ms.body, 0, baseY+0.028, baseY+0.134, -0.122, 0.336, 0.036, 0.326, 0.030, 0.0)
	// Front nameplate bridge bar (classic Underwood chrome/enamel front rail over typebar basket).
	mtypAddBox(ms.body, 0, baseY+0.118, 0.024, 0.318, 0.024, 0.020)
	mtypAddBox(ms.chrome, 0, baseY+0.120, 0.035, 0.140, 0.012, 0.003)

	// Front lower chin guard below the spacebar.
	mtypAddBox(ms.body, 0, baseY+0.022, 0.158, 0.336, 0.024, 0.012)

	// 4 stepped rows of round chrome-rimmed mechanical keys (41 keys + 2 shift keys).
	rowCounts := []int{11, 11, 10, 9}
	rowZ := []float64{0.052, 0.078, 0.104, 0.130}
	rowY := []float64{baseY + 0.086, baseY + 0.073, baseY + 0.060, baseY + 0.047}
	keyPitch := 0.0245
	keyRadius := 0.0092

	for r, count := range rowCounts {
		zBase := rowZ[r]
		yBase := rowY[r]
		xStart := -0.5 * float64(count-1) * keyPitch
		if r == 2 {
			xStart += 0.004
		}
		if r == 3 {
			xStart += 0.006
		}
		for k := 0; k < count; k++ {
			kx := xStart + float64(k)*keyPitch
			ky := yBase
			kz := zBase
			if weathered {
				// Subtle dusty/stuck key height variation.
				ky += (rng.float64() - 0.5) * 0.004
				if rng.float64() < 0.09 {
					ky -= 0.007
				}
			}
			mtypAddRoundKey(ms, kx, ky, kz, baseY+0.030, keyRadius)
		}
	}

	// Left and right Shift keys.
	mtypAddRoundKey(ms, -0.134, baseY+0.048, 0.130, baseY+0.030, 0.0108)
	mtypAddRoundKey(ms, 0.134, baseY+0.048, 0.130, baseY+0.030, 0.0108)

	// Wide front spacebar on dual chrome lever arms.
	sbY := baseY + 0.038
	sbZ := 0.152
	mtypAddBox(ms.rubber, 0, sbY, sbZ, 0.175, 0.011, 0.018)
	mtypAddBox(ms.chrome, -0.062, sbY-0.006, sbZ-0.016, 0.006, 0.005, 0.034)
	mtypAddBox(ms.chrome, 0.062, sbY-0.006, sbZ-0.016, 0.006, 0.005, 0.034)

	// Open semicircular typebar basket with fanned steel type hammers.
	mtypAddTypebarBasket(ms, rng, baseY+0.088, -0.020, weathered)

	// Twin exposed ink-ribbon spools (left & right) and stretched ribbon band.
	for _, side := range []float64{-1, 1} {
		sx := side * 0.115
		sy := baseY + 0.123
		sz := -0.025
		// Bottom and top chrome spool flanges.
		mtypAddCylinderY(ms.chrome, sx, sy, sy+0.0025, sz, 0.035, 0.035, 18)
		mtypAddCylinderY(ms.chrome, sx, sy+0.0155, sy+0.0180, sz, 0.035, 0.035, 18)
		// Wound ink ribbon coil.
		mtypAddCylinderY(ms.ribbon, sx, sy+0.0025, sy+0.0155, sz, 0.030, 0.030, 18)
		// Center hub spindle nut.
		mtypAddCylinderY(ms.chrome, sx, sy+0.018, sy+0.024, sz, 0.0065, 0.0055, 10)
	}
	// Ribbon tape stretched from left spool through central type guide to right spool.
	mtypAddBox(ms.ribbon, -0.058, baseY+0.132, -0.050, 0.116, 0.011, 0.002)
	mtypAddBox(ms.ribbon, 0.058, baseY+0.132, -0.050, 0.116, 0.011, 0.002)
	// Central chrome type guide V-fork.
	mtypAddBox(ms.chrome, -0.008, baseY+0.138, -0.054, 0.004, 0.024, 0.005)
	mtypAddBox(ms.chrome, 0.008, baseY+0.138, -0.054, 0.004, 0.024, 0.005)

	// Sliding carriage assembly (horizontal offset controlled by -carriage in [-1, 1]).
	carrX := carriage * 0.068
	mtypAddCarriageAssembly(ms, rng, carrX, baseY+0.146, -0.082, 0.340, 0.023, withPaper, weathered, ornate)
}

func mtypAddRoundKey(ms *mtypMeshSet, x, y, z, stemFloor, r float64) {
	// Vertical chrome stem down into keyboard well.
	mtypAddCylinderY(ms.chrome, x, stemFloor, y-0.003, z, 0.0018, 0.0018, 6)
	// Chrome outer bezel rim.
	mtypAddRingY(ms.chrome, x, y-0.003, y+0.0032, z, r*0.84, r, 12)
	// Recessed ivory/glass keycap top.
	mtypAddCylinderY(ms.keycap, x, y-0.002, y+0.0024, z, r*0.85, r*0.85, 12)
}

func mtypAddTypebarBasket(ms *mtypMeshSet, rng *mtypRNG, yBase, zCenter float64, weathered bool) {
	// Semicircular padded rest cushion arc inside the basket.
	arcSegs := 18
	arcR := 0.088
	for i := 0; i < arcSegs; i++ {
		a0 := math.Pi*0.12 + (math.Pi*0.76)*float64(i)/float64(arcSegs)
		a1 := math.Pi*0.12 + (math.Pi*0.76)*float64(i+1)/float64(arcSegs)
		am := 0.5 * (a0 + a1)
		px := math.Cos(am) * arcR
		pz := zCenter + math.Sin(am)*arcR*0.62
		segLen := arcR * (a1 - a0) * 1.15
		mtypAddRotatedBox(ms.rubber, px, yBase-0.004, pz, segLen, 0.007, 0.008, 0, -am+math.Pi*0.5, 0)
	}

	// 21 fanned steel typebars radiating from the central pivot slot.
	numBars := 21
	for i := 0; i < numBars; i++ {
		t := float64(i) / float64(numBars-1)
		ang := math.Pi*0.14 + (math.Pi*0.72)*t
		rEnd := 0.084
		px := math.Cos(ang) * rEnd
		pz := zCenter + math.Sin(ang)*rEnd*0.58
		py := yBase + 0.008

		// In weathered style, jam 2 typebars partially raised toward the platen.
		if weathered && (i == 8 || i == 13) {
			lift := 0.032 + rng.float64()*0.018
			pts := []math3d.Vec3{
				{X: float32(math.Cos(ang) * 0.016), Y: float32(yBase - 0.005), Z: float32(zCenter - 0.020)},
				{X: float32(px * 0.45), Y: float32(yBase + lift), Z: float32(zCenter - 0.036)},
			}
			mtypAddTube(ms.chrome, pts, 0.0018, 6)
			mtypAddBox(ms.chrome, px*0.45, yBase+lift+0.004, zCenter-0.038, 0.005, 0.009, 0.004)
			continue
		}

		pts := []math3d.Vec3{
			{X: float32(math.Cos(ang) * 0.018), Y: float32(yBase - 0.008), Z: float32(zCenter - 0.022)},
			{X: float32(px), Y: float32(py), Z: float32(pz)},
		}
		mtypAddTube(ms.chrome, pts, 0.0016, 6)
		// Type slug hammer head resting on the cushion arc.
		mtypAddRotatedBox(ms.chrome, px, py+0.003, pz, 0.0045, 0.007, 0.005, 0.25, -ang+math.Pi*0.5, 0)
	}
}

func mtypAddCarriageAssembly(ms *mtypMeshSet, rng *mtypRNG, carrX, platenY, platenZ, platenLen, platenR float64, withPaper, weathered, ornate bool) {
	halfLen := platenLen * 0.5

	// Stationary carriage guide rail spanning chassis width.
	mtypAddCylinderX(ms.chrome, -0.162, 0.162, platenY-0.028, platenZ-0.010, 0.0055, 0.0055, 10)
	mtypAddCylinderX(ms.chrome, -0.162, 0.162, platenY-0.028, platenZ+0.016, 0.0045, 0.0045, 10)

	// Carriage end-frames (left and right cast brackets).
	for _, side := range []float64{-1, 1} {
		ex := carrX + side*(halfLen+0.012)
		mtypAddBox(ms.body, ex, platenY-0.004, platenZ, 0.016, 0.056, 0.068)
		// Chrome shaft stub extending outward.
		mtypAddCylinderX(ms.chrome, ex, ex+side*0.024, platenY, platenZ, 0.006, 0.006, 10)
		// Knurled rubber platen knob.
		knobX0 := ex + side*0.022
		knobX1 := ex + side*0.048
		if knobX0 > knobX1 {
			knobX0, knobX1 = knobX1, knobX0
		}
		mtypAddCylinderX(ms.rubber, knobX0, knobX1, platenY, platenZ, 0.017, 0.016, 16)
		// Chrome end cap on knob.
		capX := ex + side*0.049
		mtypAddCylinderX(ms.chrome, capX-0.002, capX+0.002, platenY, platenZ, 0.009, 0.009, 12)
	}

	// Main cylindrical matte-black rubber platen roller.
	mtypAddCylinderX(ms.rubber, carrX-halfLen, carrX+halfLen, platenY, platenZ, platenR, platenR, 24)

	// Rear angled enameled paper table behind the platen.
	mtypAddRotatedBox(ms.body, carrX, platenY+0.036, platenZ-0.034, platenLen-0.010, 0.068, 0.006, -0.34, 0, 0)
	// Chrome top lip on paper table.
	mtypAddRotatedBox(ms.chrome, carrX, platenY+0.068, platenZ-0.045, platenLen-0.012, 0.006, 0.008, -0.34, 0, 0)

	// Chrome paper bail bar in front of platen with two small rubber pinch rollers.
	bailY := platenY + platenR + 0.008
	bailZ := platenZ + 0.008
	mtypAddCylinderX(ms.chrome, carrX-halfLen-0.004, carrX+halfLen+0.004, bailY, bailZ, 0.0025, 0.0025, 8)
	for _, rx := range []float64{-0.075, 0.075} {
		mtypAddCylinderX(ms.rubber, carrX+rx-0.009, carrX+rx+0.009, bailY, bailZ, 0.0055, 0.0055, 10)
	}

	// Margin bell on rear right of carriage rail.
	mtypAddSphere(ms.chrome, 0.118, platenY-0.018, platenZ-0.034, 0.014, 12, 8)

	// Curved chrome carriage return lever sweeping forward-left from the left carriage bracket.
	lx := carrX - halfLen - 0.012
	leverPts := []math3d.Vec3{
		{X: float32(lx), Y: float32(platenY + 0.022), Z: float32(platenZ - 0.004)},
		{X: float32(lx - 0.012), Y: float32(platenY + 0.036), Z: float32(platenZ + 0.022)},
		{X: float32(lx - 0.016), Y: float32(platenY + 0.038), Z: float32(platenZ + 0.068)},
		{X: float32(lx + 0.004), Y: float32(platenY + 0.034), Z: float32(platenZ + 0.098)},
	}
	mtypAddTube(ms.chrome, leverPts, 0.0042, 8)
	// Flared thumb paddle at the front tip of the carriage return arm.
	paddleW := 0.022
	if ornate {
		paddleW = 0.028
	}
	mtypAddRotatedBox(ms.chrome, lx+0.008, platenY+0.034, platenZ+0.105, 0.005, 0.018, paddleW, 0, -0.35, 0)

	// Optional fed paper sheet curling up and gently backward out of the platen roller.
	if withPaper {
		mtypAddFedPaperSheet(ms, rng, carrX, platenY+platenR*0.65, platenZ-0.006, 0.210, 0.165, weathered)
	}
}

func mtypAddFedPaperSheet(ms *mtypMeshSet, rng *mtypRNG, cx, yStart, zStart, width, height float64, weathered bool) {
	cols := 10
	rows := 14
	thickness := 0.0014
	droop := 0.048
	if weathered {
		droop = 0.075
	}
	curlBias := (rng.float64() - 0.5) * 0.008

	// Compute parametric surface grid (front and back offset by thickness along normal).
	grid := make([][]math3d.Vec3, rows+1)
	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows)
		// Sheet emerges steeply from platen, then curves gently backward.
		y := yStart + height*math.Sin(v*math.Pi*0.46) - droop*v*v*v*0.45
		z := zStart - height*(1.0-math.Cos(v*math.Pi*0.46))*0.52 - droop*v*v*0.55
		grid[r] = make([]math3d.Vec3, cols+1)
		for c := 0; c <= cols; c++ {
			u := float64(c)/float64(cols) - 0.5
			x := cx + u*width
			// Gentle natural edge curl along top corners.
			cornerCurl := (u * u * 4.0) * v * v * (0.012 + math.Abs(curlBias))
			if weathered {
				cornerCurl *= 1.8
				cornerCurl += math.Sin(u*7.0+v*5.0) * 0.0025 * v
			}
			grid[r][c] = math3d.Vec3{
				X: float32(x),
				Y: float32(y - cornerCurl*0.35),
				Z: float32(z + cornerCurl),
			}
		}
	}

	// Emit front and back faces for each quad cell (clean double-sided thin sheet).
	for r := 0; r < rows; r++ {
		v0 := float32(r) / float32(rows)
		v1 := float32(r+1) / float32(rows)
		for c := 0; c < cols; c++ {
			u0 := float32(c) / float32(cols)
			u1 := float32(c+1) / float32(cols)
			p00 := grid[r][c]
			p10 := grid[r][c+1]
			p11 := grid[r+1][c+1]
			p01 := grid[r+1][c]

			// Front face (+Z facing user).
			mtypAddQuad(ms.paper, p00, p10, p11, p01, u0, v0, u1, v1)

			// Back face slightly offset along -Z.
			off := math3d.Vec3{Z: -float32(thickness)}
			b00 := mtypVecAdd(p00, off)
			b10 := mtypVecAdd(p10, off)
			b11 := mtypVecAdd(p11, off)
			b01 := mtypVecAdd(p01, off)
			mtypAddQuad(ms.paper, b10, b00, b01, b11, u1, v0, u0, v1)
		}
	}
}

// mtypBuildPortable builds a sleek 1950s mid-century streamlined portable typewriter in its carry-case base.
func mtypBuildPortable(ms *mtypMeshSet, rng *mtypRNG, withPaper bool, carriage float64) {
	// Hinged carry case base tray grounded at y=0.
	mtypAddBox(ms.accent, 0, 0.010, 0.005, 0.348, 0.020, 0.312)
	// Raised perimeter rim of case base.
	mtypAddBox(ms.accent, 0, 0.024, -0.146, 0.348, 0.012, 0.010)
	mtypAddBox(ms.accent, 0, 0.024, 0.156, 0.348, 0.012, 0.010)
	mtypAddBox(ms.accent, -0.169, 0.024, 0.005, 0.010, 0.012, 0.292)
	mtypAddBox(ms.accent, 0.169, 0.024, 0.005, 0.010, 0.012, 0.292)
	// Front chrome case clasp and rear hinge barrels.
	mtypAddBox(ms.chrome, 0, 0.014, 0.163, 0.036, 0.014, 0.006)
	mtypAddCylinderX(ms.chrome, -0.110, -0.075, 0.018, -0.153, 0.005, 0.005, 10)
	mtypAddCylinderX(ms.chrome, 0.075, 0.110, 0.018, -0.153, 0.005, 0.005, 10)

	baseY := 0.020
	// Low-profile streamlined mid-century body shell.
	mtypAddTaperedBox(ms.body, 0, baseY, baseY+0.056, 0.005, 0.312, 0.278, 0.294, 0.242, -0.010)
	// Rounded closed top ribbon hood covering the twin spools.
	mtypAddTaperedBox(ms.body, 0, baseY+0.056, baseY+0.094, -0.028, 0.290, 0.145, 0.268, 0.108, -0.008)
	// Chrome mid-century racing trim band across the front hood.
	mtypAddBox(ms.chrome, 0, baseY+0.078, 0.036, 0.276, 0.007, 0.006)

	// Compact recessed keyboard well and 4 rows of round pastel-era keys.
	mtypAddBox(ms.accent, 0, baseY+0.036, 0.088, 0.272, 0.006, 0.112)
	rowCounts := []int{11, 10, 10, 9}
	rowZ := []float64{0.052, 0.074, 0.096, 0.118}
	rowY := []float64{baseY + 0.068, baseY + 0.058, baseY + 0.049, baseY + 0.040}
	keyPitch := 0.0225
	for r, count := range rowCounts {
		xStart := -0.5 * float64(count-1) * keyPitch
		for k := 0; k < count; k++ {
			kx := xStart + float64(k)*keyPitch
			mtypAddRoundKey(ms, kx, rowY[r], rowZ[r], baseY+0.032, 0.0084)
		}
	}
	// Spacebar.
	mtypAddBox(ms.keycap, 0, baseY+0.036, 0.138, 0.155, 0.009, 0.016)

	// Slim visible typebar slot and central guide fork.
	mtypAddBox(ms.chrome, -0.007, baseY+0.098, -0.064, 0.003, 0.016, 0.004)
	mtypAddBox(ms.chrome, 0.007, baseY+0.098, -0.064, 0.003, 0.016, 0.004)
	mtypAddBox(ms.ribbon, 0, baseY+0.095, -0.062, 0.044, 0.009, 0.002)

	// Compact sliding carriage assembly.
	carrX := carriage * 0.055
	mtypAddCarriageAssembly(ms, rng, carrX, baseY+0.104, -0.088, 0.292, 0.019, withPaper, false, false)
}

// mtypBuildElectric builds a retro 1970s IBM Selectric boxy electric typewriter with spherical golf-ball typing element.
func mtypBuildElectric(ms *mtypMeshSet, rng *mtypRNG, withPaper bool, carriage float64) {
	baseY := 0.010
	// Low rubber bumper feet.
	for _, fp := range [][2]float64{{-0.170, -0.125}, {0.170, -0.125}, {-0.170, 0.115}, {0.170, 0.115}} {
		mtypAddCylinderY(ms.rubber, fp[0], 0.0, baseY, fp[1], 0.014, 0.014, 10)
	}

	// Angular cantilevered boxy lower hull.
	mtypAddTaperedBox(ms.body, 0, baseY, baseY+0.056, 0.005, 0.390, 0.290, 0.404, 0.320, 0.006)
	// Sculpted boxy upper hood with front typing recess.
	mtypAddTaperedBox(ms.body, 0, baseY+0.056, baseY+0.132, -0.055, 0.402, 0.195, 0.388, 0.168, -0.006)
	// Accent fascia strip across front of hood (classic two-tone Selectric panel).
	mtypAddBox(ms.accent, 0, baseY+0.098, 0.036, 0.384, 0.024, 0.008)
	// Side power rocker switch (red/ribbon accent).
	mtypAddBox(ms.ribbon, 0.178, baseY+0.072, 0.062, 0.014, 0.012, 0.020)

	// Recessed keyboard tray.
	mtypAddBox(ms.accent, 0, baseY+0.044, 0.096, 0.348, 0.010, 0.122)

	// 4 rows of sculpted square/trapezoidal stepped electric keycaps.
	rowCounts := []int{12, 12, 11, 10}
	rowZ := []float64{0.056, 0.080, 0.104, 0.128}
	rowY := []float64{baseY + 0.070, baseY + 0.063, baseY + 0.056, baseY + 0.049}
	pitch := 0.024
	for r, count := range rowCounts {
		xStart := -0.5 * float64(count-1) * pitch
		for k := 0; k < count; k++ {
			kx := xStart + float64(k)*pitch
			mtypAddTaperedBox(ms.keycap, kx, rowY[r]-0.006, rowY[r]+0.007, rowZ[r], 0.0185, 0.0185, 0.0145, 0.0145, -0.001)
		}
	}
	// Wide Return and Shift keys + sculpted spacebar.
	mtypAddTaperedBox(ms.keycap, -0.152, baseY+0.043, baseY+0.056, 0.128, 0.034, 0.018, 0.028, 0.014, 0)
	mtypAddTaperedBox(ms.keycap, 0.152, baseY+0.043, baseY+0.056, 0.128, 0.034, 0.018, 0.028, 0.014, 0)
	mtypAddTaperedBox(ms.keycap, 0, baseY+0.040, baseY+0.052, 0.150, 0.185, 0.020, 0.175, 0.016, 0)

	// Open central typing window inside the top hood with horizontal carrier rail and Selectric golf-ball element.
	platenY := baseY + 0.128
	platenZ := -0.072
	// Stationary full-width rubber platen roller and side knobs.
	mtypAddCylinderX(ms.rubber, -0.176, 0.176, platenY, platenZ, 0.021, 0.021, 24)
	for _, side := range []float64{-1, 1} {
		mtypAddCylinderX(ms.chrome, side*0.176, side*0.212, platenY, platenZ, 0.005, 0.005, 10)
		kx0, kx1 := side*0.210, side*0.236
		if kx0 > kx1 {
			kx0, kx1 = kx1, kx0
		}
		mtypAddCylinderX(ms.rubber, kx0, kx1, platenY, platenZ, 0.016, 0.015, 14)
	}
	// Chrome paper bail bar.
	mtypAddCylinderX(ms.chrome, -0.176, 0.176, platenY+0.028, platenZ+0.008, 0.0025, 0.0025, 8)
	// Rear paper support ledge.
	mtypAddRotatedBox(ms.accent, 0, platenY+0.032, platenZ-0.034, 0.345, 0.056, 0.006, -0.32, 0, 0)

	// Carrier rail and spherical "golf-ball" typing element (moves along X with -carriage).
	ballX := carriage * 0.115
	mtypAddCylinderX(ms.chrome, -0.165, 0.165, platenY-0.016, platenZ+0.036, 0.0045, 0.0045, 10)
	// Carrier sled + ribbon cartridge.
	mtypAddBox(ms.accent, ballX, platenY-0.008, platenZ+0.036, 0.044, 0.016, 0.028)
	mtypAddBox(ms.ribbon, ballX, platenY+0.004, platenZ+0.026, 0.038, 0.009, 0.006)
	// Golf-ball element sphere + chrome tilt spindle.
	mtypAddCylinderY(ms.chrome, ballX, platenY-0.004, platenY+0.016, platenZ+0.032, 0.004, 0.004, 8)
	mtypAddSphere(ms.chrome, ballX, platenY+0.016, platenZ+0.030, 0.015, 14, 10)

	// Rear power cord stub.
	cordPts := []math3d.Vec3{
		{X: 0.12, Y: float32(baseY + 0.022), Z: -0.145},
		{X: 0.13, Y: float32(baseY + 0.014), Z: -0.178},
		{X: 0.15, Y: float32(baseY + 0.006), Z: -0.210},
	}
	mtypAddTube(ms.rubber, cordPts, 0.0045, 8)

	if withPaper {
		mtypAddFedPaperSheet(ms, rng, 0.0, platenY+0.015, platenZ-0.005, 0.215, 0.165, false)
	}
}

// mtypBuildBrassGearsAndPlinth adds a mahogany plinth, turned brass feet, and side toothed copper/brass gears.
func mtypBuildBrassGearsAndPlinth(ms *mtypMeshSet) {
	// Turned brass bun feet grounded at y=0.
	for _, fp := range [][2]float64{{-0.162, -0.132}, {0.162, -0.132}, {-0.162, 0.142}, {0.162, 0.142}} {
		mtypAddCylinderY(ms.chrome, fp[0], 0.0, 0.012, fp[1], 0.014, 0.018, 12)
	}
	// Mahogany plinth base under the brass chassis.
	mtypAddTaperedBox(ms.accent, 0, 0.012, 0.032, 0.008, 0.376, 0.332, 0.358, 0.314, 0)
	// Brass corner brackets on plinth.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mtypAddBox(ms.chrome, sx*0.178, 0.022, 0.008+sz*0.156, 0.020, 0.022, 0.020)
		}
	}
	// Interlocking external toothed copper/brass gears along both side cheeks.
	for _, side := range []float64{-1, 1} {
		gx := side * 0.175
		mtypAddGearX(ms.chrome, gx, 0.105, -0.055, 0.009, 0.024, 0.031, 14)
		mtypAddGearX(ms.chrome, gx+side*0.003, 0.072, -0.012, 0.008, 0.016, 0.021, 10)
		mtypAddGearX(ms.chrome, gx, 0.138, -0.095, 0.008, 0.014, 0.019, 10)
	}
}

// mtypBuildNoirVignette adds detective desk props: brass ink-ribbon tin, manuscript page stack, and crumpled paper balls.
func mtypBuildNoirVignette(ms *mtypMeshSet, rng *mtypRNG) {
	// Adjacent round brass ink-ribbon tin with ajar lid on the right.
	mtypAddRibbonTin(ms, 0.255, 0.0, 0.065, rng)

	// Stack of typed manuscript pages on the left, slightly fanned with deterministic seed.
	stackX := -0.295
	stackZ := 0.045
	sheetH := 0.0018
	for i := 0; i < 10; i++ {
		rotY := 0.12 + (rng.float64()-0.5)*0.14
		ox := (rng.float64() - 0.5) * 0.008
		oz := (rng.float64() - 0.5) * 0.008
		y := float64(i)*sheetH + sheetH*0.5
		mtypAddRotatedBox(ms.paper, stackX+ox, y, stackZ+oz, 0.155, sheetH, 0.210, 0, rotY, 0)
	}

	// Faceted crumpled paper balls resting on the desk (y=0).
	ballCoords := [][3]float64{
		{0.235, 0.0, -0.075},
		{-0.220, 0.0, 0.175},
		{0.285, 0.0, 0.155},
	}
	for _, bc := range ballCoords {
		r := 0.020 + rng.float64()*0.008
		mtypAddCrumpledBall(ms.paper, bc[0], r*0.88, bc[2], r, rng)
	}
}

// mtypAddRibbonTin adds a round metal ink-ribbon tin with wound ribbon coil and ajar lid resting on y=0.
func mtypAddRibbonTin(ms *mtypMeshSet, cx, y0, cz float64, rng *mtypRNG) {
	tinR := 0.038
	tinH := 0.022
	// Tin base floor & outer rim.
	mtypAddCylinderY(ms.accent, cx, y0, y0+0.003, cz, tinR, tinR, 18)
	mtypAddRingY(ms.accent, cx, y0+0.003, y0+tinH, cz, tinR-0.003, tinR, 18)
	// Spare coiled ink ribbon inside the tin.
	mtypAddCylinderY(ms.ribbon, cx, y0+0.003, y0+tinH-0.004, cz, tinR*0.76, tinR*0.76, 16)
	mtypAddCylinderY(ms.chrome, cx, y0+0.003, y0+tinH-0.002, cz, 0.008, 0.008, 10)
	// Slightly ajar round lid propped beside the tin.
	lidShift := 0.032 + rng.float64()*0.010
	mtypAddRotatedBox(ms.accent, cx+lidShift, y0+0.013, cz+0.024, tinR*1.85, 0.005, tinR*1.85, 0.28, 0.35, -0.22)
	// Chrome medallion badge on lid.
	mtypAddRotatedBox(ms.chrome, cx+lidShift, y0+0.016, cz+0.024, tinR*0.95, 0.002, tinR*0.95, 0.28, 0.35, -0.22)
}

func mtypAddCrumpledBall(m *mtypSubmesh, cx, cy, cz, radius float64, rng *mtypRNG) {
	segsU := 8
	segsV := 6
	// Precompute deterministic radial perturbations per ring/column (wrap seams cleanly).
	pert := make([][]float64, segsV+1)
	for v := 0; v <= segsV; v++ {
		pert[v] = make([]float64, segsU)
		for u := 0; u < segsU; u++ {
			pert[v][u] = radius * (0.76 + rng.float64()*0.44)
		}
	}
	pointAt := func(v, u int) math3d.Vec3 {
		uu := u % segsU
		theta := math.Pi * float64(v) / float64(segsV)
		phi := 2.0 * math.Pi * float64(uu) / float64(segsU)
		r := pert[v][uu]
		if v == 0 {
			r = pert[0][0]
		} else if v == segsV {
			r = pert[segsV][0]
		}
		x := cx + r*math.Sin(theta)*math.Cos(phi)
		y := cy + r*math.Cos(theta)*0.86
		z := cz + r*math.Sin(theta)*math.Sin(phi)
		if y < 0 {
			y = 0
		}
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}
	for v := 0; v < segsV; v++ {
		for u := 0; u < segsU; u++ {
			p00 := pointAt(v, u)
			p10 := pointAt(v, u+1)
			p11 := pointAt(v+1, u+1)
			p01 := pointAt(v+1, u)
			if v == 0 {
				mtypAddTri(m, p00, p01, p11, math3d.Vec2{X: 0.5, Y: 0}, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 1})
			} else if v == segsV-1 {
				mtypAddTri(m, p00, p01, p10, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 0})
			} else {
				mtypAddQuad(m, p00, p01, p11, p10, 0, 0, 1, 1)
			}
		}
	}
}

// --- Low-level procedural geometry helpers ---

func mtypVecSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mtypVecAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mtypVecCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mtypVecNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mtypAddTri(m *mtypSubmesh, p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	n := mtypVecNormalize(mtypVecCross(mtypVecSub(p1, p0), mtypVecSub(p2, p0)))
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func mtypAddQuad(m *mtypSubmesh, p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mtypVecNormalize(mtypVecCross(mtypVecSub(p1, p0), mtypVecSub(p2, p0)))
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: u0, Y: v0},
		math3d.Vec2{X: u1, Y: v0},
		math3d.Vec2{X: u1, Y: v1},
		math3d.Vec2{X: u0, Y: v1},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func mtypAddBox(m *mtypSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mtypAddRotatedBox(m, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mtypRotateEuler(p math3d.Vec3, rx, ry, rz float64) math3d.Vec3 {
	x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mtypAddRotatedBox(m *mtypSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	corners := [8]math3d.Vec3{
		{X: -hx, Y: -hy, Z: -hz},
		{X: hx, Y: -hy, Z: -hz},
		{X: hx, Y: hy, Z: -hz},
		{X: -hx, Y: hy, Z: -hz},
		{X: -hx, Y: -hy, Z: hz},
		{X: hx, Y: -hy, Z: hz},
		{X: hx, Y: hy, Z: hz},
		{X: -hx, Y: hy, Z: hz},
	}
	center := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}
	for i := range corners {
		corners[i] = mtypVecAdd(mtypRotateEuler(corners[i], rx, ry, rz), center)
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		mtypAddQuad(m, corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

func mtypAddTaperedBox(m *mtypSubmesh, cx, y0, y1, cz, sx0, sz0, sx1, sz1, zShiftTop float64) {
	hx0, hz0 := float32(sx0*0.5), float32(sz0*0.5)
	hx1, hz1 := float32(sx1*0.5), float32(sz1*0.5)
	fcx, fcz, fy0, fy1, fzs := float32(cx), float32(cz), float32(y0), float32(y1), float32(zShiftTop)
	corners := [8]math3d.Vec3{
		{X: fcx - hx0, Y: fy0, Z: fcz - hz0},
		{X: fcx + hx0, Y: fy0, Z: fcz - hz0},
		{X: fcx + hx1, Y: fy1, Z: fcz + fzs - hz1},
		{X: fcx - hx1, Y: fy1, Z: fcz + fzs - hz1},
		{X: fcx - hx0, Y: fy0, Z: fcz + hz0},
		{X: fcx + hx0, Y: fy0, Z: fcz + hz0},
		{X: fcx + hx1, Y: fy1, Z: fcz + fzs + hz1},
		{X: fcx - hx1, Y: fy1, Z: fcz + fzs + hz1},
	}
	faces := [6][4]int{
		{4, 5, 6, 7},
		{1, 0, 3, 2},
		{5, 1, 2, 6},
		{0, 4, 7, 3},
		{7, 6, 2, 3},
		{0, 1, 5, 4},
	}
	for _, f := range faces {
		mtypAddQuad(m, corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

func mtypAddCylinderY(m *mtypSubmesh, cx, y0, y1, cz, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	botCenter := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	topCenter := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		b0 := math3d.Vec3{X: float32(cx + r0*c0), Y: float32(y0), Z: float32(cz + r0*s0)}
		b1 := math3d.Vec3{X: float32(cx + r0*c1), Y: float32(y0), Z: float32(cz + r0*s1)}
		t0 := math3d.Vec3{X: float32(cx + r1*c0), Y: float32(y1), Z: float32(cz + r1*s0)}
		t1 := math3d.Vec3{X: float32(cx + r1*c1), Y: float32(y1), Z: float32(cz + r1*s1)}
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		// Side quad (CCW from outside).
		mtypAddQuad(m, b1, b0, t0, t1, u1, 0, u0, 1)
		// Top cap (+Y).
		mtypAddTri(m, topCenter, t1, t0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		// Bottom cap (-Y).
		mtypAddTri(m, botCenter, b0, b1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0})
	}
}

func mtypAddCylinderX(m *mtypSubmesh, x0, x1, cy, cz, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	if x0 > x1 {
		x0, x1 = x1, x0
		r0, r1 = r1, r0
	}
	leftCenter := math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)}
	rightCenter := math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		l0 := math3d.Vec3{X: float32(x0), Y: float32(cy + r0*c0), Z: float32(cz + r0*s0)}
		l1 := math3d.Vec3{X: float32(x0), Y: float32(cy + r0*c1), Z: float32(cz + r0*s1)}
		p0 := math3d.Vec3{X: float32(x1), Y: float32(cy + r1*c0), Z: float32(cz + r1*s0)}
		p1 := math3d.Vec3{X: float32(x1), Y: float32(cy + r1*c1), Z: float32(cz + r1*s1)}
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		mtypAddQuad(m, p0, l0, l1, p1, u1, 0, u0, 1)
		mtypAddTri(m, rightCenter, p0, p1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
		mtypAddTri(m, leftCenter, l1, l0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u0, Y: 0})
	}
}

func mtypAddRingY(m *mtypSubmesh, cx, y0, y1, cz, rIn, rOut float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		ob0 := math3d.Vec3{X: float32(cx + rOut*c0), Y: float32(y0), Z: float32(cz + rOut*s0)}
		ob1 := math3d.Vec3{X: float32(cx + rOut*c1), Y: float32(y0), Z: float32(cz + rOut*s1)}
		ot0 := math3d.Vec3{X: float32(cx + rOut*c0), Y: float32(y1), Z: float32(cz + rOut*s0)}
		ot1 := math3d.Vec3{X: float32(cx + rOut*c1), Y: float32(y1), Z: float32(cz + rOut*s1)}
		ib0 := math3d.Vec3{X: float32(cx + rIn*c0), Y: float32(y0), Z: float32(cz + rIn*s0)}
		ib1 := math3d.Vec3{X: float32(cx + rIn*c1), Y: float32(y0), Z: float32(cz + rIn*s1)}
		it0 := math3d.Vec3{X: float32(cx + rIn*c0), Y: float32(y1), Z: float32(cz + rIn*s0)}
		it1 := math3d.Vec3{X: float32(cx + rIn*c1), Y: float32(y1), Z: float32(cz + rIn*s1)}
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		mtypAddQuad(m, ob1, ob0, ot0, ot1, u1, 0, u0, 1) // Outer
		mtypAddQuad(m, ib0, ib1, it1, it0, u0, 0, u1, 1) // Inner
		mtypAddQuad(m, it0, it1, ot1, ot0, u0, 0, u1, 1) // Top
		mtypAddQuad(m, ob0, ob1, ib1, ib0, u0, 0, u1, 1) // Bottom
	}
}

func mtypAddGearX(m *mtypSubmesh, cx, cy, cz, thickness, rRoot, rTip float64, teeth int) {
	halfT := thickness * 0.5
	// Core disc and hub.
	mtypAddCylinderX(m, cx-halfT, cx+halfT, cy, cz, rRoot, rRoot, teeth*2)
	mtypAddCylinderX(m, cx-halfT*1.6, cx+halfT*1.6, cy, cz, rRoot*0.32, rRoot*0.32, 10)
	// Radial gear teeth around circumference.
	toothDepth := rTip - rRoot
	toothW := 2.0 * math.Pi * rRoot / float64(teeth) * 0.44
	for i := 0; i < teeth; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(teeth)
		rm := rRoot + toothDepth*0.45
		ty := cy + math.Cos(ang)*rm
		tz := cz + math.Sin(ang)*rm
		mtypAddRotatedBox(m, cx, ty, tz, thickness*0.92, toothDepth*1.15, toothW, ang, 0, 0)
	}
}

func mtypAddSphere(m *mtypSubmesh, cx, cy, cz, radius float64, segsU, segsV int) {
	pointAt := func(v, u int) math3d.Vec3 {
		theta := math.Pi * float64(v) / float64(segsV)
		phi := 2.0 * math.Pi * float64(u) / float64(segsU)
		return math3d.Vec3{
			X: float32(cx + radius*math.Sin(theta)*math.Cos(phi)),
			Y: float32(cy + radius*math.Cos(theta)),
			Z: float32(cz + radius*math.Sin(theta)*math.Sin(phi)),
		}
	}
	for v := 0; v < segsV; v++ {
		for u := 0; u < segsU; u++ {
			p00 := pointAt(v, u)
			p10 := pointAt(v, u+1)
			p11 := pointAt(v+1, u+1)
			p01 := pointAt(v+1, u)
			if v == 0 {
				mtypAddTri(m, p00, p01, p11, math3d.Vec2{X: 0.5, Y: 0}, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 1})
			} else if v == segsV-1 {
				mtypAddTri(m, p00, p01, p10, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 0})
			} else {
				mtypAddQuad(m, p00, p01, p11, p10, 0, 0, 1, 1)
			}
		}
	}
}

func mtypAddTube(m *mtypSubmesh, pts []math3d.Vec3, radius float64, segs int) {
	if len(pts) < 2 || segs < 3 {
		return
	}
	rings := make([][]math3d.Vec3, len(pts))
	for i, p := range pts {
		var dir math3d.Vec3
		if i == 0 {
			dir = mtypVecNormalize(mtypVecSub(pts[1], pts[0]))
		} else if i == len(pts)-1 {
			dir = mtypVecNormalize(mtypVecSub(pts[i], pts[i-1]))
		} else {
			dir = mtypVecNormalize(mtypVecSub(pts[i+1], pts[i-1]))
		}
		up := math3d.Vec3{Y: 1}
		if math.Abs(float64(dir.Y)) > 0.92 {
			up = math3d.Vec3{X: 1}
		}
		uAxis := mtypVecNormalize(mtypVecCross(up, dir))
		vAxis := mtypVecNormalize(mtypVecCross(dir, uAxis))

		ring := make([]math3d.Vec3, segs)
		for s := 0; s < segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			ca, sa := float32(math.Cos(a)*radius), float32(math.Sin(a)*radius)
			ring[s] = math3d.Vec3{
				X: p.X + uAxis.X*ca + vAxis.X*sa,
				Y: p.Y + uAxis.Y*ca + vAxis.Y*sa,
				Z: p.Z + uAxis.Z*ca + vAxis.Z*sa,
			}
		}
		rings[i] = ring
	}

	for i := 0; i < len(rings)-1; i++ {
		r0, r1 := rings[i], rings[i+1]
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			mtypAddQuad(m, r0[s], r0[sn], r1[sn], r1[s], 0, 0, 1, 1)
		}
	}
	// End caps.
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		mtypAddTri(m, pts[0], rings[0][sn], rings[0][s], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
		last := len(rings) - 1
		mtypAddTri(m, pts[last], rings[last][s], rings[last][sn], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 1}, math3d.Vec2{X: 1, Y: 1})
	}
}

// --- Deterministic PRNG, color, and I/O helpers ---

type mtypRNG struct {
	state uint64
}

func mtypNewRNG(seed int64) *mtypRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mtypRNG{state: s}
}

func (r *mtypRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtypRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mtypIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtypCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtypCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtypCleanZero(v[0]), mtypCleanZero(v[1]), mtypCleanZero(v[2])}
}

func mtypMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mtypSRGBToLinear(float64(r) / 255.0),
		mtypSRGBToLinear(float64(g) / 255.0),
		mtypSRGBToLinear(float64(b) / 255.0),
	}
}

func mtypSRGBToLinear(c float64) float64 {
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

func mtypWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtypewriter-*.tmp")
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
