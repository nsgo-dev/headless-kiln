package meshme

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

var MeshmetaldetectorCommand = &clikit.Command{
	Name:    "meshmetaldetector",
	Summary: "Generate procedural security metal detector arch, body scanner, handheld wand, mine-sweeper, and sci-fi checkpoint GLBs",
	Define:  mmtdDefine,
}

const (
	mmtdDefaultPreset = "arch"
	mmtdDefaultScale  = 1.0
	mmtdDefaultAlarm  = false
	mmtdDefaultTray   = true
	mmtdDefaultLit    = true
	mmtdDefaultSeed   = int64(1)
)

type mmtdOptions struct {
	Preset string
	Scale  float64
	Alarm  bool
	Tray   bool
	Lit    bool
	Finish string
	Seed   int64
}

type mmtdReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Alarm     bool       `json:"alarm"`
	Tray      bool       `json:"tray"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmtdResult struct {
	clikit.Result
	mmtdReport
}

func mmtdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		alarm   bool
		tray    bool
		lit     bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mmtdDefaultPreset, "detector `style`: arch, bodyscanner, handheld, minesweeper, checkpoint, or scifi")
	fs.Float64Var(&scale, "scale", mmtdDefaultScale, "uniform `scale` factor (> 0)")
	fs.BoolVar(&alarm, "alarm", mmtdDefaultAlarm, "show red alert LEDs instead of green clear status")
	fs.BoolVar(&tray, "tray", mmtdDefaultTray, "include adjacent security bin tray table or field gear tray")
	fs.BoolVar(&lit, "lit", mmtdDefaultLit, "include emissive status bars, scan curtains, and LCD screen")
	fs.StringVar(&finish, "finish", "", "housing `finish` palette: gray, black, white, olive, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mmtdDefaultSeed, "deterministic PRNG `seed` for prop placement and sensor angle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh metaldetector takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh metaldetector needs -o <output.glb>")
		}

		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if !mmtdValidPreset(presetNorm) {
			return clikit.Usagef("-style must be arch, bodyscanner, handheld, minesweeper, checkpoint, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		finishNorm := strings.ToLower(strings.TrimSpace(finish))
		if finishNorm != "" && !mmtdValidFinish(finishNorm) {
			return clikit.Usagef("-finish must be gray, black, white, olive, or scifi, got %q", finish)
		}

		opts := mmtdOptions{
			Preset: presetNorm,
			Scale:  scale,
			Alarm:  alarm,
			Tray:   tray,
			Lit:    lit,
			Finish: finishNorm,
			Seed:   seed,
		}

		rep, err := mmtdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmtdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmetaldetector"},
			mmtdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, alarm=%t, tray=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Alarm, rep.Tray, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmtdValidPreset(preset string) bool {
	switch preset {
	case "arch", "bodyscanner", "handheld", "minesweeper", "checkpoint", "scifi":
		return true
	default:
		return false
	}
}

func mmtdValidFinish(finish string) bool {
	switch finish {
	case "gray", "black", "white", "olive", "scifi":
		return true
	default:
		return false
	}
}

func mmtdDefaultFinishForPreset(preset string) string {
	switch preset {
	case "bodyscanner":
		return "white"
	case "handheld":
		return "black"
	case "minesweeper":
		return "olive"
	case "scifi":
		return "scifi"
	default:
		return "gray"
	}
}

// ---------------------------------------------------------------------------
// Palette & Material definitions
// ---------------------------------------------------------------------------

type mmtdPalette struct {
	housing      [3]float64
	housingRough float32
	housingMetal float32

	darkTrim      [3]float64
	darkTrimRough float32
	darkTrimMetal float32

	metal      [3]float64
	metalRough float32
	metalMetal float32

	bin      [3]float64
	binRough float32
	binMetal float32

	accent      [3]float64
	accentRough float32
	accentMetal float32

	glass      [4]float64
	glassRough float32
	glassMetal float32
	glassGlow  float32
}

func mmtdPaletteFor(preset, finish string, alarm bool) mmtdPalette {
	p := mmtdPalette{
		housing:       [3]float64{0.58, 0.60, 0.63},
		housingRough:  0.52,
		housingMetal:  0.08,
		darkTrim:      [3]float64{0.12, 0.13, 0.15},
		darkTrimRough: 0.76,
		darkTrimMetal: 0.04,
		metal:         [3]float64{0.76, 0.79, 0.82},
		metalRough:    0.24,
		metalMetal:    0.88,
		bin:           [3]float64{0.25, 0.34, 0.44},
		binRough:      0.44,
		binMetal:      0.02,
		accent:        [3]float64{0.56, 0.10, 0.14},
		accentRough:   0.68,
		accentMetal:   0.02,
		glass:         [4]float64{0.34, 0.68, 0.94, 0.36},
		glassRough:    0.10,
		glassMetal:    0.05,
		glassGlow:     0.0,
	}

	switch finish {
	case "gray":
		p.housing = [3]float64{0.58, 0.60, 0.63}
		p.housingRough = 0.52
		p.housingMetal = 0.08
	case "black":
		p.housing = [3]float64{0.16, 0.17, 0.19}
		p.housingRough = 0.46
		p.housingMetal = 0.14
		p.metal = [3]float64{0.68, 0.71, 0.75}
	case "white":
		p.housing = [3]float64{0.86, 0.88, 0.90}
		p.housingRough = 0.36
		p.housingMetal = 0.06
		p.accent = [3]float64{0.92, 0.76, 0.14}
	case "olive":
		p.housing = [3]float64{0.31, 0.35, 0.24}
		p.housingRough = 0.66
		p.housingMetal = 0.10
		p.bin = [3]float64{0.26, 0.29, 0.21}
		p.metal = [3]float64{0.38, 0.40, 0.34}
		p.metalRough = 0.42
		p.metalMetal = 0.72
		p.accent = [3]float64{0.68, 0.58, 0.32}
	case "scifi":
		p.housing = [3]float64{0.20, 0.24, 0.30}
		p.housingRough = 0.28
		p.housingMetal = 0.62
		p.darkTrim = [3]float64{0.08, 0.10, 0.13}
		p.metal = [3]float64{0.72, 0.78, 0.86}
		p.metalRough = 0.18
		p.metalMetal = 0.92
		p.bin = [3]float64{0.18, 0.25, 0.34}
		p.accent = [3]float64{0.12, 0.78, 0.92}
	}

	if preset == "bodyscanner" {
		p.accent = [3]float64{0.94, 0.78, 0.16}
		p.glass = [4]float64{0.28, 0.64, 0.92, 0.34}
	} else if preset == "scifi" {
		if alarm {
			p.glass = [4]float64{0.96, 0.22, 0.16, 0.32}
		} else {
			p.glass = [4]float64{0.12, 0.88, 0.98, 0.30}
		}
		p.glassGlow = 1.45
	} else if preset == "handheld" {
		p.accent = [3]float64{0.84, 0.52, 0.12}
	}

	return p
}

// ---------------------------------------------------------------------------
// Scene & GLB Builder
// ---------------------------------------------------------------------------

type mmtdRig struct {
	housing  *mmtdSubmesh
	darkTrim *mmtdSubmesh
	metal    *mmtdSubmesh
	bin      *mmtdSubmesh
	accent   *mmtdSubmesh
	glass    *mmtdSubmesh
	led      *mmtdSubmesh
	screen   *mmtdSubmesh
}

func mmtdNewRig() *mmtdRig {
	return &mmtdRig{
		housing:  &mmtdSubmesh{},
		darkTrim: &mmtdSubmesh{},
		metal:    &mmtdSubmesh{},
		bin:      &mmtdSubmesh{},
		accent:   &mmtdSubmesh{},
		glass:    &mmtdSubmesh{},
		led:      &mmtdSubmesh{},
		screen:   &mmtdSubmesh{},
	}
}

func mmtdBuild(opts mmtdOptions) (*scenemodel.Built, mmtdReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmtdDefaultPreset
	}
	if !mmtdValidPreset(preset) {
		return nil, mmtdReport{}, fmt.Errorf("gen mesh metaldetector: unsupported style %q", preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mmtdReport{}, fmt.Errorf("gen mesh metaldetector: scale must be finite and > 0, got %v", opts.Scale)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mmtdDefaultFinishForPreset(preset)
	}
	if !mmtdValidFinish(finish) {
		return nil, mmtdReport{}, fmt.Errorf("gen mesh metaldetector: unsupported finish %q", finish)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	rig := mmtdNewRig()

	switch preset {
	case "arch":
		mmtdBuildArch(rig, opts, rng, 0, 0)
		if opts.Tray {
			mmtdBuildTrayTable(rig, 0.96, 0.0, rng, true)
		}
	case "bodyscanner":
		mmtdBuildBodyScanner(rig, opts, rng)
		if opts.Tray {
			mmtdBuildTrayTable(rig, 1.24, -0.05, rng, true)
		}
	case "handheld":
		mmtdBuildHandheld(rig, opts, rng)
		if opts.Tray {
			mmtdBuildFieldTray(rig, 0.44, 0.05, rng, false)
		}
	case "minesweeper":
		mmtdBuildMinesweeper(rig, opts, rng)
		if opts.Tray {
			mmtdBuildFieldTray(rig, 0.48, 0.08, rng, true)
		}
	case "checkpoint":
		mmtdBuildCheckpoint(rig, opts, rng)
	case "scifi":
		mmtdBuildSciFi(rig, opts, rng)
		if opts.Tray {
			mmtdBuildSciFiTrayTable(rig, 1.12, 0.0, rng)
		}
	}

	allMeshes := []*mmtdSubmesh{
		rig.housing, rig.darkTrim, rig.metal, rig.bin,
		rig.accent, rig.glass, rig.led, rig.screen,
	}

	// Apply uniform scale and ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for i := range sm.positions {
			sm.positions[i].X = float32(float64(sm.positions[i].X) * opts.Scale)
			sm.positions[i].Y = float32(float64(sm.positions[i].Y) * opts.Scale)
			sm.positions[i].Z = float32(float64(sm.positions[i].Z) * opts.Scale)
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range allMeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := mmtdPaletteFor(preset, finish, opts.Alarm)

	ledColor := [3]float64{0.10, 0.88, 0.30}
	if opts.Alarm {
		ledColor = [3]float64{0.96, 0.14, 0.10}
	}
	if !opts.Lit {
		ledColor = [3]float64{ledColor[0] * 0.25, ledColor[1] * 0.25, ledColor[2] * 0.25}
	}
	ledEmissive := math3d.Vec3{}
	if opts.Lit {
		ledEmissive = math3d.Vec3{
			X: float32(ledColor[0] * 1.9),
			Y: float32(ledColor[1] * 1.9),
			Z: float32(ledColor[2] * 1.9),
		}
	}

	screenColor := [3]float64{0.12, 0.44, 0.62}
	if preset == "minesweeper" {
		screenColor = [3]float64{0.34, 0.56, 0.24}
	} else if preset == "scifi" {
		if opts.Alarm {
			screenColor = [3]float64{0.78, 0.18, 0.14}
		} else {
			screenColor = [3]float64{0.10, 0.72, 0.88}
		}
	}
	if !opts.Lit {
		screenColor = [3]float64{0.08, 0.10, 0.12}
	}
	screenEmissive := math3d.Vec3{}
	if opts.Lit {
		screenEmissive = math3d.Vec3{
			X: float32(screenColor[0] * 1.15),
			Y: float32(screenColor[1] * 1.15),
			Z: float32(screenColor[2] * 1.15),
		}
	}

	glassEmissive := math3d.Vec3{}
	if opts.Lit && pal.glassGlow > 0 {
		glassEmissive = math3d.Vec3{
			X: float32(pal.glass[0]) * pal.glassGlow,
			Y: float32(pal.glass[1]) * pal.glassGlow,
			Z: float32(pal.glass[2]) * pal.glassGlow,
		}
	}

	type mmtdMatDef struct {
		name        string
		mesh        *mmtdSubmesh
		baseColor   math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		alphaMode   render3d.AlphaMode
		doubleSided bool
	}

	matDefs := []mmtdMatDef{
		{
			name:      "metaldetector_housing",
			mesh:      rig.housing,
			baseColor: math3d.Vec4{X: float32(pal.housing[0]), Y: float32(pal.housing[1]), Z: float32(pal.housing[2]), W: 1},
			roughness: pal.housingRough,
			metallic:  pal.housingMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "metaldetector_dark_trim",
			mesh:      rig.darkTrim,
			baseColor: math3d.Vec4{X: float32(pal.darkTrim[0]), Y: float32(pal.darkTrim[1]), Z: float32(pal.darkTrim[2]), W: 1},
			roughness: pal.darkTrimRough,
			metallic:  pal.darkTrimMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "metaldetector_metal",
			mesh:      rig.metal,
			baseColor: math3d.Vec4{X: float32(pal.metal[0]), Y: float32(pal.metal[1]), Z: float32(pal.metal[2]), W: 1},
			roughness: pal.metalRough,
			metallic:  pal.metalMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "metaldetector_plastic_bin",
			mesh:      rig.bin,
			baseColor: math3d.Vec4{X: float32(pal.bin[0]), Y: float32(pal.bin[1]), Z: float32(pal.bin[2]), W: 1},
			roughness: pal.binRough,
			metallic:  pal.binMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "metaldetector_accent",
			mesh:      rig.accent,
			baseColor: math3d.Vec4{X: float32(pal.accent[0]), Y: float32(pal.accent[1]), Z: float32(pal.accent[2]), W: 1},
			roughness: pal.accentRough,
			metallic:  pal.accentMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:        "metaldetector_glass",
			mesh:        rig.glass,
			baseColor:   math3d.Vec4{X: float32(pal.glass[0]), Y: float32(pal.glass[1]), Z: float32(pal.glass[2]), W: float32(pal.glass[3])},
			roughness:   pal.glassRough,
			metallic:    pal.glassMetal,
			emissive:    glassEmissive,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
		{
			name:      "metaldetector_led_status",
			mesh:      rig.led,
			baseColor: math3d.Vec4{X: float32(ledColor[0]), Y: float32(ledColor[1]), Z: float32(ledColor[2]), W: 1},
			roughness: 0.18,
			metallic:  0.04,
			emissive:  ledEmissive,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "metaldetector_screen",
			mesh:      rig.screen,
			baseColor: math3d.Vec4{X: float32(screenColor[0]), Y: float32(screenColor[1]), Z: float32(screenColor[2]), W: 1},
			roughness: 0.14,
			metallic:  0.06,
			emissive:  screenEmissive,
			alphaMode: render3d.AlphaOpaque,
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.mesh.positions,
				Normals:   md.mesh.normals,
				UVs:       md.mesh.uvs,
				Indices:   authorwinding.FaceOutward(md.mesh.positions, md.mesh.normals, md.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:        md.name,
				BaseColor:   md.baseColor,
				Roughness:   md.roughness,
				Metallic:    md.metallic,
				Emissive:    md.emissive,
				AlphaMode:   md.alphaMode,
				DoubleSided: md.doubleSided,
			},
		})
		matNames = append(matNames, md.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("metaldetector")
	if err := root.AddChild(node); err != nil {
		return nil, mmtdReport{}, fmt.Errorf("gen mesh metaldetector: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"metaldetector": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "metaldetector",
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

	rep := mmtdReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Alarm:     opts.Alarm,
		Tray:      opts.Tray,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmtdCleanVec3(bMin),
		BoundsMax: mmtdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmtdWriteGLB(outPath string, opts mmtdOptions) (mmtdReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmtdReport{}, errors.New("gen mesh metaldetector: output path is required")
	}

	built, rep, err := mmtdBuild(opts)
	if err != nil {
		return mmtdReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmtdReport{}, fmt.Errorf("gen mesh metaldetector: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmtdReport{}, fmt.Errorf("gen mesh metaldetector: mkdir: %w", err)
	}
	if err := mmtdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmtdReport{}, fmt.Errorf("gen mesh metaldetector: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

// mmtdBuildArch builds a walk-through security metal detector arch centered at (ox, 0, oz).
func mmtdBuildArch(rig *mmtdRig, opts mmtdOptions, rng *rand.Rand, ox, oz float64) {
	// Dark rubber anti-slip floor mat with traction ribs.
	mmtdAddBox(rig.darkTrim, ox, 0.008, oz, 1.12, 0.016, 0.96)
	for i := -4; i <= 4; i++ {
		rz := oz + float64(i)*0.095
		mmtdAddBox(rig.darkTrim, ox, 0.018, rz, 0.72, 0.005, 0.022)
	}

	// Side portal walls (left and right).
	panelX := 0.43
	panelW := 0.13
	panelD := 0.62
	panelH := 2.00

	for _, side := range []float64{-1, 1} {
		px := ox + side*panelX
		// Rubber base boot and metal anchor flanges.
		mmtdAddBox(rig.darkTrim, px, 0.036, oz, panelW+0.024, 0.056, panelD+0.03)
		mmtdAddBox(rig.metal, px+side*0.075, 0.022, oz-0.22, 0.04, 0.012, 0.08)
		mmtdAddBox(rig.metal, px+side*0.075, 0.022, oz+0.22, 0.04, 0.012, 0.08)

		// Main molded side wall panel.
		mmtdAddBox(rig.housing, px, 0.064+panelH*0.5, oz, panelW, panelH, panelD)

		// Front and rear protective edge bumper trims.
		mmtdAddBox(rig.darkTrim, px, 0.064+panelH*0.5, oz+panelD*0.5+0.008, panelW+0.008, panelH-0.04, 0.018)
		mmtdAddBox(rig.darkTrim, px, 0.064+panelH*0.5, oz-panelD*0.5-0.008, panelW+0.008, panelH-0.04, 0.018)

		// Side LED zone-indicator channel on front face (8 vertical zone bars).
		ledX := px - side*(panelW*0.20)
		ledZ := oz + panelD*0.5 + 0.019
		mmtdAddBox(rig.darkTrim, ledX, 1.06, ledZ-0.004, 0.042, 1.72, 0.008)
		for zIdx := 0; zIdx < 8; zIdx++ {
			zy := 0.28 + float64(zIdx)*0.22
			mmtdAddBox(rig.led, ledX, zy, ledZ+0.002, 0.026, 0.14, 0.010)
		}

		// Inner IR photocell sensor dots at waist and knee height.
		innerX := px - side*(panelW*0.5+0.006)
		mmtdAddCylinder(rig.darkTrim,
			mmtdVec3{innerX, 0.55, oz + 0.18},
			mmtdVec3{innerX - side*0.01, 0.55, oz + 0.18},
			0.018, 0.016, 10, true, true)
		mmtdAddCylinder(rig.darkTrim,
			mmtdVec3{innerX, 1.15, oz + 0.18},
			mmtdVec3{innerX - side*0.01, 1.15, oz + 0.18},
			0.018, 0.016, 10, true, true)
	}

	// Overhead control header bridge.
	headerY := 2.06 + 0.11
	headerW := panelX*2 + panelW + 0.04
	headerH := 0.22
	headerD := panelD + 0.06
	mmtdAddBox(rig.housing, ox, headerY, oz, headerW, headerH, headerD)

	// Recessed front and rear control bezels.
	for _, dir := range []float64{-1, 1} {
		bz := oz + dir*(headerD*0.5+0.004)
		mmtdAddBox(rig.darkTrim, ox, headerY, bz, 0.64, 0.14, 0.016)
	}

	// Front digital LCD readout and keypad.
	frontZ := oz + headerD*0.5 + 0.014
	mmtdAddBox(rig.screen, ox-0.12, headerY+0.005, frontZ, 0.24, 0.085, 0.008)
	// Keypad buttons.
	for r := 0; r < 2; r++ {
		for c := 0; c < 4; c++ {
			bx := ox + 0.08 + float64(c)*0.036
			by := headerY - 0.02 + float64(r)*0.036
			mmtdAddBox(rig.metal, bx, by, frontZ+0.002, 0.022, 0.022, 0.008)
		}
	}

	// Status bar across front header + top beacon alarm lamp.
	mmtdAddBox(rig.led, ox, headerY+headerH*0.5-0.025, frontZ+0.003, 0.56, 0.018, 0.010)
	// Rear entry green/red traffic indicator.
	mmtdAddBox(rig.led, ox, headerY, oz-headerD*0.5-0.014, 0.34, 0.045, 0.010)

	// Top alarm beacon lamp housing + glowing dome.
	beaconX := ox + (rng.Float64()-0.5)*0.02
	mmtdAddCylinder(rig.darkTrim,
		mmtdVec3{beaconX, headerY + headerH*0.5, oz},
		mmtdVec3{beaconX, headerY + headerH*0.5 + 0.024, oz},
		0.052, 0.048, 16, true, true)
	mmtdAddCylinder(rig.led,
		mmtdVec3{beaconX, headerY + headerH*0.5 + 0.024, oz},
		mmtdVec3{beaconX, headerY + headerH*0.5 + 0.095, oz},
		0.044, 0.034, 16, true, true)
}

// mmtdBuildBodyScanner builds a cylindrical translucent-blue millimeter-wave airport body scanner.
func mmtdBuildBodyScanner(rig *mmtdRig, opts mmtdOptions, rng *rand.Rand) {
	baseR := 0.74
	baseH := 0.08

	// Circular stepped platform base.
	mmtdAddCylinder(rig.housing, mmtdVec3{0, 0, 0}, mmtdVec3{0, baseH, 0}, baseR, baseR-0.02, 32, true, true)
	// Entry & exit low ramps.
	mmtdAddBox(rig.darkTrim, 0, 0.025, baseR+0.07, 0.68, 0.05, 0.16)
	mmtdAddBox(rig.darkTrim, 0, 0.025, -(baseR + 0.07), 0.68, 0.05, 0.16)

	// Dark rubber standing disc in center.
	mmtdAddCylinder(rig.darkTrim, mmtdVec3{0, baseH, 0}, mmtdVec3{0, baseH + 0.012, 0}, 0.52, 0.52, 28, true, true)

	// Painted footprint floor markers (left and right feet).
	for _, side := range []float64{-1, 1} {
		fx := side * 0.17
		// Main sole pad + heel pad.
		mmtdAddBox(rig.accent, fx, baseH+0.015, 0.04, 0.10, 0.005, 0.18)
		mmtdAddBox(rig.accent, fx, baseH+0.015, -0.09, 0.075, 0.005, 0.08)
	}

	// Twin curved translucent-blue millimeter-wave booth panels (left and right arcs).
	// Entry is at +Z (90 deg), exit is at -Z (270 deg); walls cover -52..+52 deg and 128..232 deg.
	wallY0 := baseH
	wallY1 := 2.14
	rInner := 0.64
	rOuter := 0.685
	aSpan := 54.0 * math.Pi / 180.0

	// Right curved panel around angle 0 (+X).
	mmtdAddArcWall(rig.glass, 0, 0, wallY0+0.06, wallY1-0.06, rInner+0.006, rOuter-0.006, -aSpan, aSpan, 18)
	mmtdAddArcWall(rig.housing, 0, 0, wallY0, wallY0+0.06, rInner-0.01, rOuter+0.015, -aSpan-0.04, aSpan+0.04, 18)
	mmtdAddArcWall(rig.housing, 0, 0, wallY1-0.06, wallY1, rInner-0.01, rOuter+0.015, -aSpan-0.04, aSpan+0.04, 18)

	// Left curved panel around angle Pi (-X).
	mmtdAddArcWall(rig.glass, 0, 0, wallY0+0.06, wallY1-0.06, rInner+0.006, rOuter-0.006, math.Pi-aSpan, math.Pi+aSpan, 18)
	mmtdAddArcWall(rig.housing, 0, 0, wallY0, wallY0+0.06, rInner-0.01, rOuter+0.015, math.Pi-aSpan-0.04, math.Pi+aSpan+0.04, 18)
	mmtdAddArcWall(rig.housing, 0, 0, wallY1-0.06, wallY1, rInner-0.01, rOuter+0.015, math.Pi-aSpan-0.04, math.Pi+aSpan+0.04, 18)

	// Four vertical frame stanchions at arc edges.
	edgeAngles := []float64{-aSpan, aSpan, math.Pi - aSpan, math.Pi + aSpan}
	for _, ang := range edgeAngles {
		px := math.Cos(ang) * (rInner + rOuter) * 0.5
		pz := math.Sin(ang) * (rInner + rOuter) * 0.5
		mmtdAddCylinder(rig.metal, mmtdVec3{px, wallY0, pz}, mmtdVec3{px, wallY1, pz}, 0.034, 0.034, 12, true, true)
		// Vertical LED indicator strip on front entry stanchions.
		if pz > 0 {
			lx := px * 1.06
			lz := pz * 1.06
			mmtdAddBox(rig.led, lx, 1.32, lz, 0.022, 0.95, 0.022)
		}
	}

	// Overhead circular canopy drum.
	canopyY0 := wallY1
	canopyY1 := 2.38
	mmtdAddCylinder(rig.housing, mmtdVec3{0, canopyY0, 0}, mmtdVec3{0, canopyY1, 0}, 0.76, 0.74, 32, true, true)
	mmtdAddCylinder(rig.darkTrim, mmtdVec3{0, canopyY1, 0}, mmtdVec3{0, canopyY1 + 0.035, 0}, 0.56, 0.52, 24, true, true)

	// Status LED ring around upper canopy.
	mmtdAddTorus(rig.led, mmtdVec3{0, canopyY0 + 0.12, 0}, mmtdVec3{0, 1, 0}, 0.755, 0.014, 32, 8)

	// Front and rear canopy display screens.
	mmtdAddBox(rig.darkTrim, 0, canopyY0+0.12, 0.755, 0.34, 0.12, 0.03)
	mmtdAddBox(rig.screen, 0, canopyY0+0.12, 0.772, 0.28, 0.08, 0.008)
	mmtdAddBox(rig.darkTrim, 0, canopyY0+0.12, -0.755, 0.34, 0.12, 0.03)
	mmtdAddBox(rig.screen, 0, canopyY0+0.12, -0.772, 0.28, 0.08, 0.008)

	// Rotating internal millimeter-wave wand arm (seed-driven angle).
	armAngle := (rng.Float64()*0.8 - 0.4) * math.Pi
	armR := 0.55
	ax := math.Cos(armAngle) * armR
	az := math.Sin(armAngle) * armR
	// Upper radial drive arm from center hub to vertical wand mast.
	mmtdAddCylinder(rig.metal, mmtdVec3{0, canopyY0 - 0.02, 0}, mmtdVec3{ax, canopyY0 - 0.02, az}, 0.028, 0.022, 10, true, true)
	// Vertical sweeping transceiver mast.
	mmtdAddCylinder(rig.metal, mmtdVec3{ax, baseH + 0.08, az}, mmtdVec3{ax, canopyY0 - 0.02, az}, 0.024, 0.024, 12, true, true)
	// Emitter array housing facing inward.
	inX := -math.Cos(armAngle)
	inZ := -math.Sin(armAngle)
	mmtdAddBox(rig.darkTrim, ax+inX*0.028, 1.12, az+inZ*0.028, 0.055, 1.65, 0.055)
	mmtdAddBox(rig.led, ax+inX*0.056, 1.12, az+inZ*0.056, 0.016, 1.48, 0.016)

	// Side operator control console podium.
	kx, kz := -0.92, 0.42
	mmtdAddBox(rig.housing, kx, 0.52, kz, 0.34, 1.04, 0.32)
	mmtdAddBox(rig.darkTrim, kx, 0.03, kz, 0.38, 0.06, 0.36)
	// Angled operator monitor.
	mmtdAddOrientedBox(rig.darkTrim,
		mmtdVec3{kx, 1.14, kz},
		mmtdVec3{1, 0, 0},
		mmtdVec3{0, 0.82, -0.57},
		mmtdVec3{0, 0.57, 0.82},
		0.36, 0.26, 0.04)
	mmtdAddOrientedBox(rig.screen,
		mmtdVec3{kx, 1.15, kz + 0.022},
		mmtdVec3{1, 0, 0},
		mmtdVec3{0, 0.82, -0.57},
		mmtdVec3{0, 0.57, 0.82},
		0.30, 0.20, 0.012)
}

// mmtdBuildHandheld builds a beachcomber / treasure-hunter telescoping metal detector on a stand.
func mmtdBuildHandheld(rig *mmtdRig, opts mmtdOptions, rng *rand.Rand) {
	// Grounded A-frame tubular display stand.
	standFootZ1 := -0.22
	standFootZ2 := 0.24
	mmtdAddCylinder(rig.metal, mmtdVec3{-0.18, 0.018, standFootZ1}, mmtdVec3{-0.18, 0.018, standFootZ2}, 0.014, 0.014, 10, true, true)
	mmtdAddCylinder(rig.metal, mmtdVec3{0.18, 0.018, standFootZ1}, mmtdVec3{0.18, 0.018, standFootZ2}, 0.014, 0.014, 10, true, true)
	mmtdAddCylinder(rig.metal, mmtdVec3{-0.18, 0.018, standFootZ1}, mmtdVec3{0.18, 0.018, standFootZ1}, 0.014, 0.014, 10, true, true)
	// Rubber end caps grounded on y=0.
	for _, sx := range []float64{-0.18, 0.18} {
		for _, sz := range []float64{standFootZ1, standFootZ2} {
			mmtdAddCylinder(rig.darkTrim, mmtdVec3{sx, 0, sz}, mmtdVec3{sx, 0.036, sz}, 0.022, 0.020, 10, true, true)
		}
	}
	// Upright stand cradle legs supporting the shaft.
	mmtdAddCylinder(rig.metal, mmtdVec3{-0.18, 0.02, -0.06}, mmtdVec3{-0.03, 0.56, -0.04}, 0.012, 0.012, 10, true, true)
	mmtdAddCylinder(rig.metal, mmtdVec3{0.18, 0.02, -0.06}, mmtdVec3{0.03, 0.56, -0.04}, 0.012, 0.012, 10, true, true)
	mmtdAddBox(rig.darkTrim, 0, 0.56, -0.04, 0.09, 0.035, 0.05)

	// Main telescoping shaft from lower coil pivot to upper grip & armrest.
	coilTilt := (rng.Float64() - 0.5) * 0.08
	pCoil := mmtdVec3{0, 0.055, 0.38}
	pMid := mmtdVec3{0, 0.56, -0.03}
	pGripBase := mmtdVec3{0, 0.86, -0.24}
	pCuffEnd := mmtdVec3{0, 1.04, -0.44}

	// Lower fiberglass stem + cam lock collar + upper anodized shaft.
	mmtdAddCylinder(rig.darkTrim, pCoil, pMid, 0.012, 0.013, 12, true, true)
	mmtdAddCylinder(rig.housing,
		mmtdLerp(pCoil, pMid, 0.72),
		mmtdLerp(pCoil, pMid, 0.82),
		0.020, 0.020, 12, true, true)
	mmtdAddCylinder(rig.metal, pMid, pGripBase, 0.015, 0.015, 12, true, true)
	// S-bend upper section toward armrest.
	mmtdAddCylinder(rig.metal, pGripBase, pCuffEnd, 0.015, 0.014, 12, true, true)

	// Circular spoked search coil at bottom (parallel to ground, slight seed tilt).
	coilNormal := mmtdNormalizeVec3(mmtdVec3{coilTilt, 1.0, 0.04})
	coilCenter := mmtdVec3{0, 0.028, 0.40}
	mmtdAddTorus(rig.darkTrim, coilCenter, coilNormal, 0.145, 0.018, 28, 10)
	mmtdAddTorus(rig.housing, mmtdVec3{0, 0.034, 0.40}, coilNormal, 0.115, 0.008, 24, 8)
	// Inner hub + 4 radial spokes + mounting yoke.
	mmtdAddCylinder(rig.darkTrim, mmtdVec3{0, 0.014, 0.40}, mmtdVec3{0, 0.042, 0.40}, 0.036, 0.034, 14, true, true)
	for k := 0; k < 4; k++ {
		ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
		sx := math.Cos(ang) * 0.14
		sz := math.Sin(ang) * 0.14
		mmtdAddCylinder(rig.darkTrim,
			mmtdVec3{0, 0.028, 0.40},
			mmtdVec3{sx, 0.028, 0.40 + sz},
			0.009, 0.009, 8, true, true)
	}
	// Coil yoke ears & thumb bolt.
	mmtdAddBox(rig.darkTrim, -0.022, 0.052, 0.385, 0.012, 0.042, 0.032)
	mmtdAddBox(rig.darkTrim, 0.022, 0.052, 0.385, 0.012, 0.042, 0.032)
	mmtdAddCylinder(rig.metal, mmtdVec3{-0.038, 0.058, 0.385}, mmtdVec3{0.038, 0.058, 0.385}, 0.006, 0.006, 8, true, true)

	// Coiled detector cable wrapping around the lower shaft.
	cableSteps := 28
	prevC := mmtdVec3{}
	for i := 0; i <= cableSteps; i++ {
		t := float64(i) / float64(cableSteps)
		baseP := mmtdLerp(pCoil, pGripBase, 0.08+t*0.84)
		ang := t * 7.5 * 2 * math.Pi
		r := 0.021
		cur := mmtdVec3{
			x: baseP.x + math.Cos(ang)*r,
			y: baseP.y + math.Sin(ang)*r*0.5,
			z: baseP.z + math.Sin(ang)*r*0.85,
		}
		if i > 0 {
			mmtdAddCylinder(rig.darkTrim, prevC, cur, 0.0045, 0.0045, 6, false, false)
		}
		prevC = cur
	}

	// Ergonomic foam handle grip extending upward from pGripBase.
	pGripTop := mmtdVec3{0, 0.99, -0.18}
	mmtdAddCylinder(rig.darkTrim, pGripBase, pGripTop, 0.020, 0.022, 12, true, true)

	// Digital LCD control box mounted atop the grip.
	ctrlCenter := mmtdVec3{0, 1.07, -0.15}
	ux := mmtdVec3{1, 0, 0}
	uy := mmtdNormalizeVec3(mmtdVec3{0, 0.85, 0.52})
	uz := mmtdNormalizeVec3(mmtdCross(ux, uy))
	mmtdAddOrientedBox(rig.housing, ctrlCenter, ux, uy, uz, 0.14, 0.11, 0.048)
	// LCD screen & target-ID bar facing the operator (-Z/+Y).
	screenPos := mmtdAdd(ctrlCenter, mmtdScale(uz, -0.026))
	mmtdAddOrientedBox(rig.screen, screenPos, ux, uy, uz, 0.105, 0.068, 0.008)
	ledPos := mmtdAdd(mmtdAdd(ctrlCenter, mmtdScale(uz, -0.027)), mmtdScale(uy, 0.042))
	mmtdAddOrientedBox(rig.led, ledPos, ux, uy, uz, 0.065, 0.012, 0.008)
	// Tactile control buttons below screen.
	for b := -1; b <= 1; b++ {
		btnPos := mmtdAdd(mmtdAdd(mmtdAdd(ctrlCenter, mmtdScale(uz, -0.027)), mmtdScale(uy, -0.042)), mmtdScale(ux, float64(b)*0.032))
		mmtdAddOrientedBox(rig.accent, btnPos, ux, uy, uz, 0.018, 0.014, 0.008)
	}

	// Armrest U-cuff & velcro strap at rear end.
	cuffCenter := pCuffEnd
	mmtdAddBox(rig.bin, cuffCenter.x, cuffCenter.y+0.035, cuffCenter.z, 0.11, 0.018, 0.10)
	mmtdAddBox(rig.bin, cuffCenter.x-0.052, cuffCenter.y+0.085, cuffCenter.z, 0.016, 0.095, 0.095)
	mmtdAddBox(rig.bin, cuffCenter.x+0.052, cuffCenter.y+0.085, cuffCenter.z, 0.016, 0.095, 0.095)
	mmtdAddBox(rig.accent, cuffCenter.x, cuffCenter.y+0.128, cuffCenter.z, 0.112, 0.014, 0.036)
}

// mmtdBuildMinesweeper builds an olive-drab military tactical EOD landmine detector with folding loop coil and battery pack.
func mmtdBuildMinesweeper(rig *mmtdRig, opts mmtdOptions, rng *rand.Rand) {
	// Ruggedized tactical field cradle / case base grounded on y=0.
	mmtdAddBox(rig.darkTrim, 0, 0.045, -0.10, 0.34, 0.09, 0.44)
	mmtdAddBox(rig.housing, 0, 0.058, -0.10, 0.30, 0.07, 0.40)
	// Cradle riser posts holding the tactical boom.
	mmtdAddCylinder(rig.metal, mmtdVec3{-0.11, 0.09, -0.04}, mmtdVec3{-0.03, 0.52, -0.04}, 0.014, 0.014, 10, true, true)
	mmtdAddCylinder(rig.metal, mmtdVec3{0.11, 0.09, -0.04}, mmtdVec3{0.03, 0.52, -0.04}, 0.014, 0.014, 10, true, true)
	mmtdAddBox(rig.darkTrim, 0, 0.52, -0.04, 0.095, 0.04, 0.055)

	// Main heavy-duty telescoping tactical boom.
	pHead := mmtdVec3{0, 0.08, 0.48}
	pMid := mmtdVec3{0, 0.52, -0.02}
	pHandle := mmtdVec3{0, 0.82, -0.32}
	pRear := mmtdVec3{0, 0.94, -0.58}

	mmtdAddCylinder(rig.metal, pHead, pMid, 0.018, 0.020, 12, true, true)
	mmtdAddCylinder(rig.metal, pMid, pHandle, 0.022, 0.022, 12, true, true)
	mmtdAddCylinder(rig.metal, pHandle, pRear, 0.022, 0.020, 12, true, true)

	// Tactical locking clamps along the boom.
	for _, t := range []float64{0.35, 0.78} {
		c0 := mmtdLerp(pHead, pMid, t-0.04)
		c1 := mmtdLerp(pHead, pMid, t+0.04)
		mmtdAddCylinder(rig.housing, c0, c1, 0.028, 0.028, 10, true, true)
	}

	// Folding rectangular-oval EOD loop search coil head.
	yaw := (rng.Float64() - 0.5) * 0.10
	ux := mmtdVec3{math.Cos(yaw), 0, math.Sin(yaw)}
	uy := mmtdVec3{0, 1, 0}
	uz := mmtdVec3{-math.Sin(yaw), 0, math.Cos(yaw)}
	hc := mmtdVec3{0, 0.032, 0.54}

	// Outer loop rails (front, back, left, right) + rubberized bumper.
	mmtdAddOrientedBox(rig.housing, mmtdAdd(hc, mmtdScale(uz, 0.14)), ux, uy, uz, 0.30, 0.034, 0.040)
	mmtdAddOrientedBox(rig.housing, mmtdAdd(hc, mmtdScale(uz, -0.14)), ux, uy, uz, 0.30, 0.034, 0.040)
	mmtdAddOrientedBox(rig.housing, mmtdAdd(hc, mmtdScale(ux, -0.13)), ux, uy, uz, 0.040, 0.034, 0.28)
	mmtdAddOrientedBox(rig.housing, mmtdAdd(hc, mmtdScale(ux, 0.13)), ux, uy, uz, 0.040, 0.034, 0.28)
	// Center cross-brace & skid pads grounded cleanly.
	mmtdAddOrientedBox(rig.darkTrim, hc, ux, uy, uz, 0.24, 0.024, 0.045)
	mmtdAddOrientedBox(rig.darkTrim, mmtdAdd(hc, mmtdVec3{0, -0.020, 0}), ux, uy, uz, 0.28, 0.012, 0.032)

	// Dual-knuckle folding hinge joint.
	mmtdAddBox(rig.metal, 0, 0.075, 0.48, 0.068, 0.055, 0.052)
	mmtdAddCylinder(rig.darkTrim, mmtdVec3{-0.048, 0.078, 0.48}, mmtdVec3{0.048, 0.078, 0.48}, 0.014, 0.014, 10, true, true)

	// Tactical pistol grip & trigger guard.
	mmtdAddCylinder(rig.darkTrim, mmtdVec3{0, 0.80, -0.30}, mmtdVec3{0, 0.67, -0.26}, 0.021, 0.023, 10, true, true)
	mmtdAddBox(rig.metal, 0, 0.74, -0.24, 0.018, 0.055, 0.04)

	// Heavy-duty EOD visual/audio indicator pod atop the boom.
	podPos := mmtdVec3{0, 0.89, -0.24}
	mmtdAddBox(rig.housing, podPos.x, podPos.y, podPos.z, 0.11, 0.075, 0.16)
	mmtdAddBox(rig.screen, podPos.x, podPos.y+0.040, podPos.z-0.01, 0.072, 0.008, 0.068)
	// Segmented tactical LED bar-graph array (5 segments).
	for i := -2; i <= 2; i++ {
		mmtdAddBox(rig.led, podPos.x+float64(i)*0.016, podPos.y+0.041, podPos.z+0.048, 0.010, 0.010, 0.024)
	}

	// Rugged forearm cuff & canvas strap.
	mmtdAddBox(rig.housing, 0, 0.96, -0.46, 0.12, 0.022, 0.12)
	mmtdAddBox(rig.housing, -0.056, 1.01, -0.46, 0.018, 0.10, 0.11)
	mmtdAddBox(rig.housing, 0.056, 1.01, -0.46, 0.018, 0.10, 0.11)
	mmtdAddBox(rig.accent, 0, 1.055, -0.46, 0.125, 0.016, 0.042)

	// Rear counterweight military battery pack with metal latches & status LED.
	bp := mmtdVec3{0, 0.87, -0.64}
	mmtdAddBox(rig.bin, bp.x, bp.y, bp.z, 0.14, 0.16, 0.11)
	mmtdAddBox(rig.darkTrim, bp.x, bp.y+0.082, bp.z, 0.146, 0.018, 0.116)
	mmtdAddBox(rig.metal, bp.x-0.073, bp.y+0.02, bp.z, 0.012, 0.055, 0.032)
	mmtdAddBox(rig.metal, bp.x+0.073, bp.y+0.02, bp.z, 0.012, 0.055, 0.032)
	mmtdAddBox(rig.led, bp.x, bp.y+0.055, bp.z-0.058, 0.032, 0.014, 0.008)
}

// mmtdBuildCheckpoint builds paired dual security arches with velvet queue stanchions and wand tray.
func mmtdBuildCheckpoint(rig *mmtdRig, opts mmtdOptions, rng *rand.Rand) {
	// Continuous wide rubber checkpoint floor mat connecting both lanes.
	mmtdAddBox(rig.darkTrim, 0, 0.007, 0.0, 2.75, 0.014, 1.15)

	// Paired dual walk-through security detector arches.
	mmtdBuildArch(rig, opts, rng, -0.76, 0.0)
	mmtdBuildArch(rig, opts, rng, 0.76, 0.0)

	// Center security wand tray stand between the two arches.
	mmtdAddCylinder(rig.darkTrim, mmtdVec3{0, 0, 0.10}, mmtdVec3{0, 0.03, 0.10}, 0.14, 0.12, 16, true, true)
	mmtdAddCylinder(rig.metal, mmtdVec3{0, 0.03, 0.10}, mmtdVec3{0, 0.88, 0.10}, 0.024, 0.024, 12, true, true)
	mmtdAddBox(rig.metal, 0, 0.90, 0.10, 0.28, 0.024, 0.36)
	mmtdAddBin(rig.bin, 0, 0.912, 0.10, 0.24, 0.055, 0.30, 0.012, 0.0)
	// Handheld security wand resting inside the center tray.
	mmtdBuildSecurityWand(rig, 0.0, 0.942, 0.10, 0.25+rng.Float64()*0.3)

	// Queue velvet stanchions forming entry lanes in front of the checkpoint (+Z).
	stanchions := [][2]float64{
		{-1.35, 0.82},
		{-1.35, 1.82},
		{0.0, 1.12},
		{0.0, 1.82},
		{1.35, 0.82},
		{1.35, 1.82},
	}
	for _, st := range stanchions {
		sx, sz := st[0], st[1]
		// Weighted circular base + chrome pole + ball finial.
		mmtdAddCylinder(rig.darkTrim, mmtdVec3{sx, 0, sz}, mmtdVec3{sx, 0.035, sz}, 0.15, 0.13, 18, true, true)
		mmtdAddCylinder(rig.metal, mmtdVec3{sx, 0.035, sz}, mmtdVec3{sx, 0.92, sz}, 0.022, 0.022, 12, true, true)
		mmtdAddCylinder(rig.metal, mmtdVec3{sx, 0.92, sz}, mmtdVec3{sx, 0.96, sz}, 0.032, 0.026, 12, true, true)
	}

	// Draped velvet ropes connecting stanchions.
	ropeSag := 0.16 + rng.Float64()*0.04
	ropePairs := [][2]int{{0, 1}, {2, 3}, {4, 5}}
	for _, pair := range ropePairs {
		a := stanchions[pair[0]]
		b := stanchions[pair[1]]
		mmtdAddCatenaryTube(rig.accent,
			mmtdVec3{a[0], 0.88, a[1]},
			mmtdVec3{b[0], 0.88, b[1]},
			ropeSag, 0.016, 14, 8)
	}

	// Optional adjacent stainless security bin tray table on the right side.
	if opts.Tray {
		mmtdBuildTrayTable(rig, 1.78, 0.0, rng, true)
	}
}

// mmtdBuildSciFi builds a futuristic biometric laser-grid security scanner archway with glowing cyan scan curtains.
func mmtdBuildSciFi(rig *mmtdRig, opts mmtdOptions, rng *rand.Rand) {
	// Sleek chamfered metallic-composite floor pad.
	mmtdAddBox(rig.darkTrim, 0, 0.018, 0, 1.38, 0.036, 1.02)
	mmtdAddBox(rig.housing, 0, 0.042, 0, 1.24, 0.020, 0.88)
	// Recessed glowing perimeter strips on the floor deck.
	mmtdAddBox(rig.led, 0, 0.054, 0.38, 0.92, 0.008, 0.022)
	mmtdAddBox(rig.led, 0, 0.054, -0.38, 0.92, 0.008, 0.022)

	// Twin canted futuristic armored pylons leaning slightly inward.
	for _, side := range []float64{-1, 1} {
		// Lower armored plinth.
		mmtdAddBox(rig.housing, side*0.54, 0.24, 0, 0.24, 0.40, 0.66)
		mmtdAddBox(rig.darkTrim, side*0.54, 0.24, 0, 0.26, 0.10, 0.54)

		// Canted upper column rising from y=0.42 to y=2.12.
		uy := mmtdNormalizeVec3(mmtdVec3{-side * 0.08, 1.0, 0})
		uz := mmtdVec3{0, 0, 1}
		ux := mmtdNormalizeVec3(mmtdCross(uy, uz))
		colCenter := mmtdVec3{side * 0.48, 1.28, 0}
		mmtdAddOrientedBox(rig.housing, colCenter, ux, uy, uz, 0.18, 1.76, 0.56)

		// Brushed alloy inner emitter rail.
		railCenter := mmtdVec3{side * 0.39, 1.28, 0}
		mmtdAddOrientedBox(rig.metal, railCenter, ux, uy, uz, 0.045, 1.72, 0.24)

		// Vertical biometric LED status strip on outer front bevel.
		stripCenter := mmtdVec3{side * 0.52, 1.28, 0.29}
		mmtdAddOrientedBox(rig.led, stripCenter, ux, uy, uz, 0.028, 1.56, 0.018)

		// 6 laser emitter nozzles along inner face.
		for k := 0; k < 6; k++ {
			ly := 0.36 + float64(k)*0.31
			lx := side * (0.42 - float64(k)*0.014)
			mmtdAddCylinder(rig.metal,
				mmtdVec3{lx, ly, 0},
				mmtdVec3{lx - side*0.035, ly, 0},
				0.020, 0.014, 10, true, true)
			mmtdAddBox(rig.led, lx-side*0.038, ly, 0, 0.010, 0.014, 0.08)
		}
	}

	// Sculpted trapezoidal biometric overhead crown.
	mmtdAddBox(rig.housing, 0, 2.24, 0, 1.18, 0.22, 0.64)
	mmtdAddBox(rig.darkTrim, 0, 2.38, 0, 0.94, 0.08, 0.52)
	mmtdAddBox(rig.accent, 0, 2.24, 0.33, 0.86, 0.024, 0.016)
	mmtdAddBox(rig.screen, 0, 2.24, 0.335, 0.46, 0.10, 0.012)
	mmtdAddBox(rig.screen, 0, 2.24, -0.335, 0.46, 0.10, 0.012)
	mmtdAddBox(rig.led, 0, 2.43, 0, 0.68, 0.024, 0.12)

	// Glowing cyan (or red alarm) translucent laser-grid scan curtains inside archway.
	curtainOffset := (rng.Float64() - 0.5) * 0.04
	mmtdAddBox(rig.glass, 0, 1.12, curtainOffset-0.06, 0.78, 2.02, 0.008)
	mmtdAddBox(rig.glass, 0, 1.12, curtainOffset+0.06, 0.78, 2.02, 0.008)

	// Horizontal laser scan beam bars across the archway.
	for k := 0; k < 5; k++ {
		by := 0.42 + float64(k)*0.36
		mmtdAddBox(rig.led, 0, by, curtainOffset, 0.76, 0.009, 0.009)
	}

	// Cantilevered biometric palm/retina scanner pedestal at right entry pillar.
	px, pz := 0.66, 0.48
	mmtdAddBox(rig.housing, px, 0.52, pz, 0.14, 1.04, 0.16)
	mmtdAddOrientedBox(rig.darkTrim,
		mmtdVec3{px, 1.08, pz + 0.03},
		mmtdVec3{1, 0, 0},
		mmtdVec3{0, 0.78, -0.62},
		mmtdVec3{0, 0.62, 0.78},
		0.20, 0.24, 0.035)
	mmtdAddOrientedBox(rig.screen,
		mmtdVec3{px, 1.09, pz + 0.05},
		mmtdVec3{1, 0, 0},
		mmtdVec3{0, 0.78, -0.62},
		mmtdVec3{0, 0.62, 0.78},
		0.15, 0.18, 0.010)
}

// ---------------------------------------------------------------------------
// Shared Sub-assemblies (Tray Tables, Plastic Bins, Security Wand)
// ---------------------------------------------------------------------------

// mmtdBuildTrayTable adds an adjacent stainless steel roller tray table with hollow plastic security bins.
func mmtdBuildTrayTable(rig *mmtdRig, cx, cz float64, rng *rand.Rand, includeWand bool) {
	tableW := 0.56
	tableD := 1.18
	tableH := 0.84

	// Four tubular stainless steel legs with rubber feet grounded at y=0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := cx + sx*(tableW*0.5-0.04)
			lz := cz + sz*(tableD*0.5-0.06)
			mmtdAddCylinder(rig.darkTrim, mmtdVec3{lx, 0, lz}, mmtdVec3{lx, 0.03, lz}, 0.022, 0.020, 10, true, true)
			mmtdAddCylinder(rig.metal, mmtdVec3{lx, 0.03, lz}, mmtdVec3{lx, tableH - 0.03, lz}, 0.018, 0.018, 10, true, true)
		}
	}

	// Lower stainless storage shelf for stacked bins.
	mmtdAddBox(rig.metal, cx, 0.22, cz, tableW-0.04, 0.022, tableD-0.08)

	// Upper stainless side rails + roller conveyor bars.
	mmtdAddBox(rig.metal, cx-tableW*0.5+0.02, tableH-0.02, cz, 0.036, 0.055, tableD)
	mmtdAddBox(rig.metal, cx+tableW*0.5-0.02, tableH-0.02, cz, 0.036, 0.055, tableD)
	mmtdAddBox(rig.metal, cx, tableH-0.02, cz-tableD*0.5+0.02, tableW, 0.055, 0.036)
	mmtdAddBox(rig.metal, cx, tableH-0.02, cz+tableD*0.5-0.02, tableW, 0.055, 0.036)
	for i := -5; i <= 5; i++ {
		rz := cz + float64(i)*0.098
		mmtdAddCylinder(rig.metal,
			mmtdVec3{cx - tableW*0.5 + 0.035, tableH - 0.015, rz},
			mmtdVec3{cx + tableW*0.5 - 0.035, tableH - 0.015, rz},
			0.014, 0.014, 10, true, true)
	}

	// Two molded plastic security bins on top with subtle seed variation.
	yaw1 := (rng.Float64() - 0.5) * 0.10
	yaw2 := (rng.Float64() - 0.5) * 0.10
	mmtdAddBin(rig.bin, cx, tableH, cz-0.28, 0.42, 0.11, 0.34, 0.014, yaw1)
	mmtdAddBin(rig.bin, cx, tableH, cz+0.24, 0.42, 0.11, 0.34, 0.014, yaw2)

	// Spare nested bin on lower shelf.
	mmtdAddBin(rig.bin, cx, 0.232, cz, 0.42, 0.10, 0.34, 0.014, 0.02)

	// Handheld security wand resting near front edge of table.
	if includeWand {
		mmtdBuildSecurityWand(rig, cx-0.02, tableH+0.016, cz+0.50, 1.48+rng.Float64()*0.15)
	}
}

// mmtdBuildSciFiTrayTable builds a cantilevered futuristic security tray table with composite bins.
func mmtdBuildSciFiTrayTable(rig *mmtdRig, cx, cz float64, rng *rand.Rand) {
	// Sleek pedestal column & base.
	mmtdAddBox(rig.darkTrim, cx, 0.02, cz, 0.42, 0.04, 0.64)
	mmtdAddBox(rig.housing, cx, 0.42, cz, 0.22, 0.78, 0.48)
	mmtdAddBox(rig.led, cx+0.115, 0.42, cz, 0.012, 0.62, 0.024)
	// Sleek metallic tabletop.
	mmtdAddBox(rig.metal, cx, 0.83, cz, 0.54, 0.045, 1.12)
	yaw := (rng.Float64() - 0.5) * 0.08
	mmtdAddBin(rig.bin, cx, 0.852, cz-0.24, 0.40, 0.095, 0.32, 0.014, yaw)
	mmtdAddBin(rig.bin, cx, 0.852, cz+0.24, 0.40, 0.095, 0.32, 0.014, -yaw)
}

// mmtdBuildFieldTray adds a compact finds/gear tray beside handheld or minesweeper detectors.
func mmtdBuildFieldTray(rig *mmtdRig, cx, cz float64, rng *rand.Rand, tactical bool) {
	yaw := (rng.Float64() - 0.5) * 0.14
	mmtdAddBin(rig.bin, cx, 0.0, cz, 0.32, 0.08, 0.24, 0.014, yaw)
	if tactical {
		// Compact EOD marker stakes inside the tray.
		mmtdAddCylinder(rig.accent, mmtdVec3{cx - 0.08, 0.024, cz - 0.03}, mmtdVec3{cx + 0.08, 0.024, cz - 0.03}, 0.012, 0.008, 8, true, true)
		mmtdAddCylinder(rig.accent, mmtdVec3{cx - 0.08, 0.024, cz + 0.04}, mmtdVec3{cx + 0.08, 0.024, cz + 0.04}, 0.012, 0.008, 8, true, true)
	} else {
		// Beachcomber sand scoop / digging trowel inside the tray.
		mmtdAddCylinder(rig.darkTrim, mmtdVec3{cx - 0.09, 0.028, cz}, mmtdVec3{cx - 0.01, 0.028, cz}, 0.014, 0.014, 8, true, true)
		mmtdAddBox(rig.metal, cx+0.05, 0.026, cz, 0.11, 0.012, 0.055)
	}
}

// mmtdBuildSecurityWand builds a compact handheld security paddle wand lying horizontally at (cx, y, cz).
func mmtdBuildSecurityWand(rig *mmtdRig, cx, y, cz, yaw float64) {
	ux := mmtdVec3{math.Cos(yaw), 0, math.Sin(yaw)}
	uy := mmtdVec3{0, 1, 0}
	uz := mmtdVec3{-math.Sin(yaw), 0, math.Cos(yaw)}
	c := mmtdVec3{cx, y, cz}
	// Handle grip.
	mmtdAddOrientedBox(rig.darkTrim, mmtdAdd(c, mmtdScale(uz, -0.10)), ux, uy, uz, 0.034, 0.026, 0.13)
	// Flared detection paddle blade.
	mmtdAddOrientedBox(rig.housing, mmtdAdd(c, mmtdScale(uz, 0.07)), ux, uy, uz, 0.068, 0.016, 0.21)
	// Status indicator LED on handle.
	mmtdAddOrientedBox(rig.led, mmtdAdd(mmtdAdd(c, mmtdScale(uz, -0.04)), mmtdScale(uy, 0.015)), ux, uy, uz, 0.014, 0.006, 0.018)
}

// mmtdAddBin builds an open-top hollow molded plastic security tray bin grounded at y0.
func mmtdAddBin(m *mmtdSubmesh, cx, y0, cz, sx, sy, sz, wallT, yaw float64) {
	ux := mmtdVec3{math.Cos(yaw), 0, math.Sin(yaw)}
	uy := mmtdVec3{0, 1, 0}
	uz := mmtdVec3{-math.Sin(yaw), 0, math.Cos(yaw)}
	base := mmtdVec3{cx, y0, cz}

	// Bottom floor.
	mmtdAddOrientedBox(m, mmtdAdd(base, mmtdScale(uy, wallT*0.5)), ux, uy, uz, sx, wallT, sz)
	// Four side walls.
	wallH := sy - wallT
	wallY := wallT + wallH*0.5
	mmtdAddOrientedBox(m, mmtdAdd(mmtdAdd(base, mmtdScale(uy, wallY)), mmtdScale(uz, sz*0.5-wallT*0.5)), ux, uy, uz, sx, wallH, wallT)
	mmtdAddOrientedBox(m, mmtdAdd(mmtdAdd(base, mmtdScale(uy, wallY)), mmtdScale(uz, -(sz*0.5-wallT*0.5))), ux, uy, uz, sx, wallH, wallT)
	mmtdAddOrientedBox(m, mmtdAdd(mmtdAdd(base, mmtdScale(uy, wallY)), mmtdScale(ux, sx*0.5-wallT*0.5)), ux, uy, uz, wallT, wallH, sz-wallT*2)
	mmtdAddOrientedBox(m, mmtdAdd(mmtdAdd(base, mmtdScale(uy, wallY)), mmtdScale(ux, -(sx*0.5-wallT*0.5))), ux, uy, uz, wallT, wallH, sz-wallT*2)
	// Slight flared top rim lip.
	rimY := sy - wallT*0.4
	mmtdAddOrientedBox(m, mmtdAdd(mmtdAdd(base, mmtdScale(uy, rimY)), mmtdScale(uz, sz*0.5)), ux, uy, uz, sx+wallT, wallT*0.8, wallT*1.4)
	mmtdAddOrientedBox(m, mmtdAdd(mmtdAdd(base, mmtdScale(uy, rimY)), mmtdScale(uz, -sz*0.5)), ux, uy, uz, sx+wallT, wallT*0.8, wallT*1.4)
}

// ---------------------------------------------------------------------------
// Geometry Primitives & Math Helpers (all prefixed with mmtd)
// ---------------------------------------------------------------------------

type mmtdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmtdSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mmtdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmtdSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmtdSubmesh) addQuad(p0, p1, p2, p3, n mmtdVec3) {
	v0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	v1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
	v2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
	v3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
	m.addTri(v0, v1, v2)
	m.addTri(v0, v2, v3)
}

type mmtdVec3 struct {
	x, y, z float64
}

func mmtdAdd(a, b mmtdVec3) mmtdVec3           { return mmtdVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mmtdSub(a, b mmtdVec3) mmtdVec3           { return mmtdVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mmtdScale(a mmtdVec3, s float64) mmtdVec3 { return mmtdVec3{a.x * s, a.y * s, a.z * s} }
func mmtdLerp(a, b mmtdVec3, t float64) mmtdVec3 {
	return mmtdVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mmtdCross(a, b mmtdVec3) mmtdVec3 {
	return mmtdVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mmtdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mmtdNormalizeVec3(v mmtdVec3) mmtdVec3 {
	nx, ny, nz := mmtdNormalize3(v.x, v.y, v.z)
	return mmtdVec3{nx, ny, nz}
}

func mmtdOrthoBasis(axis mmtdVec3) (mmtdVec3, mmtdVec3) {
	ref := mmtdVec3{0, 1, 0}
	if math.Abs(axis.y) > 0.92 {
		ref = mmtdVec3{1, 0, 0}
	}
	u := mmtdNormalizeVec3(mmtdCross(ref, axis))
	v := mmtdNormalizeVec3(mmtdCross(axis, u))
	return u, v
}

func mmtdAddBox(m *mmtdSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mmtdAddOrientedBox(m, mmtdVec3{cx, cy, cz}, mmtdVec3{1, 0, 0}, mmtdVec3{0, 1, 0}, mmtdVec3{0, 0, 1}, sx, sy, sz)
}

func mmtdAddOrientedBox(m *mmtdSubmesh, center, ux, uy, uz mmtdVec3, sx, sy, sz float64) {
	hx := mmtdScale(ux, sx*0.5)
	hy := mmtdScale(uy, sy*0.5)
	hz := mmtdScale(uz, sz*0.5)

	c000 := mmtdSub(mmtdSub(mmtdSub(center, hx), hy), hz)
	c100 := mmtdSub(mmtdSub(mmtdAdd(center, hx), hy), hz)
	c110 := mmtdSub(mmtdAdd(mmtdAdd(center, hx), hy), hz)
	c010 := mmtdSub(mmtdAdd(mmtdSub(center, hx), hy), hz)
	c001 := mmtdAdd(mmtdSub(mmtdSub(center, hx), hy), hz)
	c101 := mmtdAdd(mmtdSub(mmtdAdd(center, hx), hy), hz)
	c111 := mmtdAdd(mmtdAdd(mmtdAdd(center, hx), hy), hz)
	c011 := mmtdAdd(mmtdAdd(mmtdSub(center, hx), hy), hz)

	m.addQuad(c001, c101, c111, c011, uz)
	m.addQuad(c100, c000, c010, c110, mmtdScale(uz, -1))
	m.addQuad(c101, c100, c110, c111, ux)
	m.addQuad(c000, c001, c011, c010, mmtdScale(ux, -1))
	m.addQuad(c011, c111, c110, c010, uy)
	m.addQuad(c000, c100, c101, c001, mmtdScale(uy, -1))
}

func mmtdAddCylinder(m *mmtdSubmesh, p0, p1 mmtdVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	delta := mmtdSub(p1, p0)
	length := math.Sqrt(delta.x*delta.x + delta.y*delta.y + delta.z*delta.z)
	if length < 1e-8 {
		return
	}
	axis := mmtdScale(delta, 1.0/length)
	u, v := mmtdOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mmtdAdd(mmtdScale(u, ca), mmtdScale(v, sa))
		n := mmtdNormalizeVec3(mmtdAdd(rad, mmtdScale(axis, slope)))

		q0 := mmtdAdd(p0, mmtdScale(rad, r0))
		q1 := mmtdAdd(p1, mmtdScale(rad, r1))
		ring0[i] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, frac, 0)
		ring1[i] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, frac, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-8 {
		n0 := mmtdScale(axis, -1)
		centerIdx := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mmtdAdd(mmtdScale(u, ca), mmtdScale(v, sa))
			q := mmtdAdd(p0, mmtdScale(rad, r0))
			capVerts[i] = m.addVertex(q.x, q.y, q.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(centerIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-8 {
		centerIdx := m.addVertex(p1.x, p1.y, p1.z, axis.x, axis.y, axis.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mmtdAdd(mmtdScale(u, ca), mmtdScale(v, sa))
			q := mmtdAdd(p1, mmtdScale(rad, r1))
			capVerts[i] = m.addVertex(q.x, q.y, q.z, axis.x, axis.y, axis.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(centerIdx, capVerts[i], capVerts[i+1])
		}
	}
}

func mmtdAddTorus(m *mmtdSubmesh, center, normal mmtdVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	nAxis := mmtdNormalizeVec3(normal)
	u, v := mmtdOrthoBasis(nAxis)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		uf := float64(i) / float64(majorSegs)
		theta := uf * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mmtdAdd(mmtdScale(u, ct), mmtdScale(v, st))
		ringCenter := mmtdAdd(center, mmtdScale(radDir, majorR))

		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			vf := float64(j) / float64(minorSegs)
			phi := vf * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			outN := mmtdNormalizeVec3(mmtdAdd(mmtdScale(radDir, cp), mmtdScale(nAxis, sp)))
			pos := mmtdAdd(ringCenter, mmtdScale(outN, minorR))
			grid[i][j] = m.addVertex(pos.x, pos.y, pos.z, outN.x, outN.y, outN.z, uf, vf)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			m.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mmtdAddArcWall builds a vertical curved cylindrical wall shell between angle0 and angle1.
func mmtdAddArcWall(m *mmtdSubmesh, cx, cz, y0, y1, rInner, rOuter, angle0, angle1 float64, segs int) {
	if segs < 2 {
		segs = 2
	}
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := angle0 + (angle1-angle0)*t0
		a1 := angle0 + (angle1-angle0)*t1

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos((a0+a1)*0.5), math.Sin((a0+a1)*0.5)

		out0Bot := mmtdVec3{cx + c0*rOuter, y0, cz + s0*rOuter}
		out1Bot := mmtdVec3{cx + c1*rOuter, y0, cz + s1*rOuter}
		out1Top := mmtdVec3{cx + c1*rOuter, y1, cz + s1*rOuter}
		out0Top := mmtdVec3{cx + c0*rOuter, y1, cz + s0*rOuter}

		in0Bot := mmtdVec3{cx + c0*rInner, y0, cz + s0*rInner}
		in1Bot := mmtdVec3{cx + c1*rInner, y0, cz + s1*rInner}
		in1Top := mmtdVec3{cx + c1*rInner, y1, cz + s1*rInner}
		in0Top := mmtdVec3{cx + c0*rInner, y1, cz + s0*rInner}

		// Outer face.
		m.addQuad(out0Bot, out1Bot, out1Top, out0Top, mmtdVec3{cm, 0, sm})
		// Inner face.
		m.addQuad(in1Bot, in0Bot, in0Top, in1Top, mmtdVec3{-cm, 0, -sm})
		// Top & bottom caps.
		m.addQuad(in0Top, in1Top, out1Top, out0Top, mmtdVec3{0, 1, 0})
		m.addQuad(out0Bot, out1Bot, in1Bot, in0Bot, mmtdVec3{0, -1, 0})

		// End caps at i == 0 and i == segs-1.
		if i == 0 {
			m.addQuad(in0Bot, in0Top, out0Top, out0Bot, mmtdVec3{s0, 0, -c0})
		}
		if i == segs-1 {
			m.addQuad(out1Bot, out1Top, in1Top, in1Bot, mmtdVec3{-s1, 0, c1})
		}
	}
}

// mmtdAddCatenaryTube builds a sagging rope tube between p0 and p1.
func mmtdAddCatenaryTube(m *mmtdSubmesh, p0, p1 mmtdVec3, sag, radius float64, steps, radialSegs int) {
	if steps < 4 {
		steps = 4
	}
	pts := make([]mmtdVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		p := mmtdLerp(p0, p1, t)
		// Parabolic catenary approximation: 4*t*(1-t) peaks at 1.0 when t=0.5.
		p.y -= sag * 4.0 * t * (1.0 - t)
		pts[i] = p
	}
	for i := 0; i < steps; i++ {
		mmtdAddCylinder(m, pts[i], pts[i+1], radius, radius, radialSegs, i == 0, i == steps-1)
	}
}

func mmtdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mmtdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmetaldetector-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
