package meshpu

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/o/mesho"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshpumpCommand = &clikit.Command{
	Name:    "meshpump",
	Summary: "Generate procedural industrial, oilfield, gas-station, village hand-pump, dewatering, and sci-fi pump GLBs (gas, pumpjack, centrifugal, handpump, dewatering, scifi)",
	Define:  mpmpDefine,
}

const (
	mpmpDefaultPreset = "gas"
	mpmpDefaultScale  = 1.0
	mpmpDefaultHose   = true
	mpmpDefaultGauges = true
	mpmpDefaultSeed   = int64(1)
	mpmpMinScale      = 0.05
	mpmpMaxScale      = 50.0
)

type mpmpOptions struct {
	Preset string
	Scale  float64
	Hose   bool
	Gauges bool
	Color  string
	Seed   int64
}

type mpmpReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Hose      bool       `json:"hose"`
	Gauges    bool       `json:"gauges"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpmpResult struct {
	clikit.Result
	mpmpReport
}

func mpmpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		hose    bool
		gauges  bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mpmpDefaultPreset, "pump `style`: gas, pumpjack, centrifugal, handpump, dewatering, or scifi (pumpjack builds the classic pumpjack of kiln gen mesh oilpumpjack, which takes only -seed here); kiln gen mesh fuelpump is the full version of gas")
	fs.Float64Var(&scale, "scale", mpmpDefaultScale, "uniform mesh `scale` factor (0.05..50)")
	fs.BoolVar(&hose, "hose", mpmpDefaultHose, "include fuel, suction, or transfer hose and nozzle")
	fs.BoolVar(&gauges, "gauges", mpmpDefaultGauges, "include pressure or flow dials and readouts")
	fs.StringVar(&color, "color", "", "housing `color` scheme: red, yellow, blue, rusted, green, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mpmpDefaultSeed, "deterministic PRNG `seed` for mechanical and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pump takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pump needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "gas", "pumpjack", "centrifugal", "handpump", "dewatering", "scifi":
		default:
			return clikit.Usagef("-style must be gas, pumpjack, centrifugal, handpump, dewatering, or scifi, got %q", preset)
		}
		if preset == "pumpjack" {
			return mpmpRunPumpjack(a, fs, outPath, seed, asJSON)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mpmpMinScale || scale > mpmpMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.2f, %.1f], got %v", mpmpMinScale, mpmpMaxScale, scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "red", "yellow", "blue", "rusted", "green", "scifi":
			default:
				return clikit.Usagef("-color must be red, yellow, blue, rusted, green, or scifi, got %q", color)
			}
		}

		opts := mpmpOptions{
			Preset: preset,
			Scale:  scale,
			Hose:   hose,
			Gauges: gauges,
			Color:  color,
			Seed:   seed,
		}

		rep, err := mpmpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpmpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpump"},
			mpmpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, hose=%t, gauges=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Hose, rep.Gauges, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mpmpNormalizedOpts struct {
	preset string
	scale  float64
	hose   bool
	gauges bool
	color  string
	seed   int64
}

func mpmpPresetDefaultColor(preset string) string {
	switch preset {
	case "gas":
		return "red"
	case "pumpjack":
		return "rusted"
	case "centrifugal":
		return "blue"
	case "handpump":
		return "green"
	case "dewatering":
		return "yellow"
	case "scifi":
		return "scifi"
	default:
		return "red"
	}
}

func mpmpNormalizeOptions(opts mpmpOptions) (mpmpNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mpmpDefaultPreset
	}
	switch preset {
	case "gas", "pumpjack", "centrifugal", "handpump", "dewatering", "scifi":
	default:
		return mpmpNormalizedOpts{}, fmt.Errorf("gen mesh pump: unsupported style %q", preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mpmpDefaultScale
	}
	if !mpmpIsFinite(scale) || scale < mpmpMinScale || scale > mpmpMaxScale {
		return mpmpNormalizedOpts{}, fmt.Errorf("gen mesh pump: scale must be in [%.2f, %.1f], got %v", mpmpMinScale, mpmpMaxScale, scale)
	}

	color := strings.ToLower(strings.TrimSpace(opts.Color))
	if color == "" {
		color = mpmpPresetDefaultColor(preset)
	}
	switch color {
	case "red", "yellow", "blue", "rusted", "green", "scifi":
	default:
		return mpmpNormalizedOpts{}, fmt.Errorf("gen mesh pump: unsupported color %q", color)
	}

	return mpmpNormalizedOpts{
		preset: preset,
		scale:  scale,
		hose:   opts.Hose,
		gauges: opts.Gauges,
		color:  color,
		seed:   opts.Seed,
	}, nil
}

type mpmpMaterialStyle struct {
	housing      math3d.Vec4
	housingRough float32
	housingMetal float32
	chrome       math3d.Vec4
	rubber       math3d.Vec4
	base         math3d.Vec4
	baseRough    float32
	baseMetal    float32
	display      math3d.Vec4
	displayEmit  math3d.Vec3
	accent       math3d.Vec4
	accentRough  float32
	accentMetal  float32
}

func mpmpResolveMaterials(cfg mpmpNormalizedOpts) mpmpMaterialStyle {
	style := mpmpMaterialStyle{
		chrome:      math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0},
		rubber:      math3d.Vec4{X: 0.035, Y: 0.037, Z: 0.040, W: 1.0},
		base:        math3d.Vec4{X: 0.34, Y: 0.33, Z: 0.31, W: 1.0},
		baseRough:   0.88,
		baseMetal:   0.04,
		display:     math3d.Vec4{X: 0.94, Y: 0.86, Z: 0.64, W: 1.0},
		displayEmit: math3d.Vec3{X: 1.35, Y: 1.15, Z: 0.72},
		accent:      math3d.Vec4{X: 0.24, Y: 0.14, Z: 0.09, W: 1.0},
		accentRough: 0.76,
		accentMetal: 0.55,
	}

	// Preset base and emissive tuning.
	switch cfg.preset {
	case "gas":
		style.base = math3d.Vec4{X: 0.42, Y: 0.41, Z: 0.38, W: 1.0} // concrete curb
		style.display = math3d.Vec4{X: 0.98, Y: 0.92, Z: 0.76, W: 1.0}
		style.displayEmit = math3d.Vec3{X: 1.55, Y: 1.38, Z: 0.96}
		style.accent = math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.16, W: 1.0}
		style.accentRough = 0.52
		style.accentMetal = 0.65
	case "pumpjack":
		style.base = math3d.Vec4{X: 0.36, Y: 0.35, Z: 0.32, W: 1.0} // poured concrete pad
		style.display = math3d.Vec4{X: 0.95, Y: 0.74, Z: 0.28, W: 1.0}
		style.displayEmit = math3d.Vec3{X: 1.10, Y: 0.80, Z: 0.24}
		style.accent = math3d.Vec4{X: 0.28, Y: 0.13, Z: 0.07, W: 1.0} // weathered oxide iron
		style.accentRough = 0.80
		style.accentMetal = 0.52
	case "centrifugal":
		style.base = math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1.0} // dark painted steel skid
		style.baseRough = 0.56
		style.baseMetal = 0.78
		style.display = math3d.Vec4{X: 0.88, Y: 0.94, Z: 0.84, W: 1.0}
		style.displayEmit = math3d.Vec3{X: 0.95, Y: 1.12, Z: 0.85}
		style.accent = math3d.Vec4{X: 0.18, Y: 0.16, Z: 0.15, W: 1.0} // cast-iron fins
		style.accentRough = 0.64
		style.accentMetal = 0.72
	case "handpump":
		style.base = math3d.Vec4{X: 0.30, Y: 0.29, Z: 0.26, W: 1.0} // carved stone trough
		style.baseRough = 0.92
		style.baseMetal = 0.02
		style.display = math3d.Vec4{X: 0.90, Y: 0.84, Z: 0.62, W: 1.0}
		style.displayEmit = math3d.Vec3{X: 0.75, Y: 0.68, Z: 0.45}
		style.accent = math3d.Vec4{X: 0.20, Y: 0.12, Z: 0.08, W: 1.0} // aged cast iron
		style.accentRough = 0.78
		style.accentMetal = 0.58
	case "dewatering":
		style.base = math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0} // tubular steel frame
		style.baseRough = 0.54
		style.baseMetal = 0.76
		style.display = math3d.Vec4{X: 0.96, Y: 0.82, Z: 0.40, W: 1.0}
		style.displayEmit = math3d.Vec3{X: 1.20, Y: 0.95, Z: 0.38}
		style.accent = math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0} // black powder-coated cage
		style.accentRough = 0.50
		style.accentMetal = 0.74
	case "scifi":
		style.base = math3d.Vec4{X: 0.10, Y: 0.12, Z: 0.15, W: 1.0} // alloy deck plinth
		style.baseRough = 0.42
		style.baseMetal = 0.82
		style.display = math3d.Vec4{X: 0.18, Y: 0.86, Z: 0.98, W: 1.0}
		style.displayEmit = math3d.Vec3{X: 0.35, Y: 1.85, Z: 2.30}
		style.accent = math3d.Vec4{X: 0.16, Y: 0.20, Z: 0.26, W: 1.0}
		style.accentRough = 0.36
		style.accentMetal = 0.86
	}

	// Housing color scheme.
	switch cfg.color {
	case "red":
		style.housing = math3d.Vec4{X: 0.58, Y: 0.055, Z: 0.050, W: 1.0}
		style.housingRough = 0.34
		style.housingMetal = 0.42
	case "yellow":
		style.housing = math3d.Vec4{X: 0.74, Y: 0.48, Z: 0.035, W: 1.0}
		style.housingRough = 0.38
		style.housingMetal = 0.36
	case "blue":
		style.housing = math3d.Vec4{X: 0.065, Y: 0.20, Z: 0.44, W: 1.0}
		style.housingRough = 0.42
		style.housingMetal = 0.52
	case "rusted":
		style.housing = math3d.Vec4{X: 0.28, Y: 0.12, Z: 0.065, W: 1.0}
		style.housingRough = 0.82
		style.housingMetal = 0.48
	case "green":
		style.housing = math3d.Vec4{X: 0.065, Y: 0.22, Z: 0.11, W: 1.0}
		style.housingRough = 0.56
		style.housingMetal = 0.44
	case "scifi":
		style.housing = math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.34, W: 1.0}
		style.housingRough = 0.30
		style.housingMetal = 0.84
		style.display = math3d.Vec4{X: 0.16, Y: 0.88, Z: 1.0, W: 1.0}
		style.displayEmit = math3d.Vec3{X: 0.32, Y: 1.90, Z: 2.35}
	}

	return style
}

type mpmpMeshSet struct {
	housing *mpmpSubmesh
	chrome  *mpmpSubmesh
	rubber  *mpmpSubmesh
	base    *mpmpSubmesh
	display *mpmpSubmesh
	accent  *mpmpSubmesh
}

func mpmpBuild(opts mpmpOptions) (*scenemodel.Built, mpmpReport, error) {
	cfg, err := mpmpNormalizeOptions(opts)
	if err != nil {
		return nil, mpmpReport{}, err
	}

	ms := &mpmpMeshSet{
		housing: &mpmpSubmesh{},
		chrome:  &mpmpSubmesh{},
		rubber:  &mpmpSubmesh{},
		base:    &mpmpSubmesh{},
		display: &mpmpSubmesh{},
		accent:  &mpmpSubmesh{},
	}
	rng := mpmpNewRNG(cfg.seed)

	switch cfg.preset {
	case "gas":
		mpmpBuildGas(cfg, rng, ms)
	case "pumpjack":
		mpmpBuildPumpjack(cfg, rng, ms)
	case "centrifugal":
		mpmpBuildCentrifugal(cfg, rng, ms)
	case "handpump":
		mpmpBuildHandpump(cfg, rng, ms)
	case "dewatering":
		mpmpBuildDewatering(cfg, rng, ms)
	case "scifi":
		mpmpBuildScifi(cfg, rng, ms)
	}

	allSubmeshes := []*mpmpSubmesh{ms.housing, ms.chrome, ms.rubber, ms.base, ms.display, ms.accent}

	// Apply uniform scale and ground cleanly onto y = 0.
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for i := range sm.positions {
			sm.positions[i].X *= float32(cfg.scale)
			sm.positions[i].Y *= float32(cfg.scale)
			sm.positions[i].Z *= float32(cfg.scale)
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
		}
	}

	matStyle := mpmpResolveMaterials(cfg)
	matDefs := []struct {
		mesh *mpmpSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: ms.housing,
			mat: scenemodel.Material{
				Name:      "pump_housing",
				BaseColor: matStyle.housing,
				Roughness: matStyle.housingRough,
				Metallic:  matStyle.housingMetal,
			},
		},
		{
			mesh: ms.chrome,
			mat: scenemodel.Material{
				Name:      "pump_chrome",
				BaseColor: matStyle.chrome,
				Roughness: 0.18,
				Metallic:  0.92,
			},
		},
		{
			mesh: ms.rubber,
			mat: scenemodel.Material{
				Name:      "pump_rubber",
				BaseColor: matStyle.rubber,
				Roughness: 0.84,
				Metallic:  0.04,
			},
		},
		{
			mesh: ms.base,
			mat: scenemodel.Material{
				Name:      "pump_base",
				BaseColor: matStyle.base,
				Roughness: matStyle.baseRough,
				Metallic:  matStyle.baseMetal,
			},
		},
		{
			mesh: ms.display,
			mat: scenemodel.Material{
				Name:      "pump_display",
				BaseColor: matStyle.display,
				Emissive:  matStyle.displayEmit,
				Roughness: 0.22,
				Metallic:  0.05,
			},
		},
		{
			mesh: ms.accent,
			mat: scenemodel.Material{
				Name:      "pump_accent",
				BaseColor: matStyle.accent,
				Roughness: matStyle.accentRough,
				Metallic:  matStyle.accentMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.mesh.positions,
				Normals:   def.mesh.normals,
				UVs:       def.mesh.uvs,
				Indices:   authorwinding.FaceOutward(def.mesh.positions, def.mesh.normals, def.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pump_" + cfg.preset)
	if err := root.AddChild(node); err != nil {
		return nil, mpmpReport{}, fmt.Errorf("gen mesh pump: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{node.Name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: node.Name,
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

	rep := mpmpReport{
		Preset:    cfg.preset,
		Scale:     cfg.scale,
		Hose:      cfg.hose,
		Gauges:    cfg.gauges,
		Color:     cfg.color,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mpmpCleanVec3(bMin),
		BoundsMax: mpmpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpmpWriteGLB(outPath string, opts mpmpOptions) (mpmpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpmpReport{}, errors.New("gen mesh pump: output path is required")
	}
	built, rep, err := mpmpBuild(opts)
	if err != nil {
		return mpmpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpmpReport{}, fmt.Errorf("gen mesh pump: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpmpReport{}, fmt.Errorf("gen mesh pump: mkdir: %w", err)
	}
	if err := mpmpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpmpReport{}, fmt.Errorf("gen mesh pump: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// --- Preset builders ---

// mpmpBuildGas builds a classic roadside petrol station fuel dispenser island pump.
func mpmpBuildGas(cfg mpmpNormalizedOpts, rng *mpmpRNG, ms *mpmpMeshSet) {
	// Concrete island curb base with beveled upper apron.
	ms.base.addBox(0, 0.08, 0, 1.36, 0.16, 0.92)
	ms.base.addBox(0, 0.18, 0, 1.24, 0.04, 0.80)
	// Four corner curb guard bollards.
	for _, sx := range []float64{-0.56, 0.56} {
		for _, sz := range []float64{-0.34, 0.34} {
			ms.accent.addCylinder(sx, 0.16, sz, sx, 0.42, sz, 0.045, 0.04, 10, true, true)
			ms.chrome.addSphere(sx, 0.42, sz, 0.042, 0.03, 0.042, 6, 10)
		}
	}

	// Main steel dispenser cabinet body.
	ms.accent.addBox(0, 0.25, 0, 0.78, 0.10, 0.54)  // plinth skirt
	ms.housing.addBox(0, 0.98, 0, 0.72, 1.36, 0.48) // main cabinet
	ms.housing.addBox(0, 1.72, 0, 0.76, 0.12, 0.52) // stepped canopy shoulder
	ms.chrome.addBox(0, 1.66, 0, 0.77, 0.025, 0.53) // chrome belt trim
	ms.chrome.addBox(0, 0.92, 0, 0.74, 0.025, 0.50) // mid chrome belt trim

	// Corner vertical chrome trim strips.
	for _, sx := range []float64{-0.36, 0.36} {
		for _, sz := range []float64{-0.24, 0.24} {
			ms.chrome.addCylinder(sx, 0.30, sz, sx, 1.66, sz, 0.018, 0.018, 8, true, true)
		}
	}

	// Front and back recessed price readout bezels and illuminated panels.
	for _, sz := range []float64{0.24, -0.24} {
		dir := 1.0
		if sz < 0 {
			dir = -1.0
		}
		ms.chrome.addBox(0, 1.32, sz+dir*0.02, 0.56, 0.38, 0.04)
		ms.display.addBox(0, 1.32, sz+dir*0.038, 0.48, 0.30, 0.015)
		// Mechanical grade selector buttons below readout.
		for i := -1; i <= 1; i++ {
			bx := float64(i) * 0.14
			ms.accent.addBox(bx, 1.04, sz+dir*0.018, 0.10, 0.07, 0.025)
			ms.display.addBox(bx, 1.04, sz+dir*0.032, 0.07, 0.04, 0.008)
		}
		// Lower maintenance access door outline.
		ms.accent.addBox(0, 0.58, sz+dir*0.008, 0.54, 0.46, 0.016)
		ms.chrome.addBox(0.20, 0.58, sz+dir*0.022, 0.03, 0.08, 0.015)
	}

	// Illuminated retro circular glass globe on top collar.
	ms.chrome.addCylinder(0, 1.78, 0, 0, 1.88, 0, 0.12, 0.095, 16, true, true)
	ms.chrome.addTorus(0, 2.08, 0, 0.22, 0.028, 20, 10, "z")
	ms.display.addSphere(0, 2.08, 0, 0.21, 0.21, 0.085, 10, 18)

	// Side chrome nozzle holster & trigger nozzle on +X side.
	ms.accent.addBox(0.38, 1.18, 0, 0.06, 0.34, 0.18)
	ms.chrome.addBox(0.42, 1.05, 0, 0.08, 0.03, 0.12) // holster cradle
	// Trigger nozzle handle & spout seated in holster.
	ms.chrome.addCylinder(0.43, 1.18, 0.02, 0.43, 1.38, -0.02, 0.022, 0.016, 10, true, true)
	ms.chrome.addBox(0.43, 1.12, 0.04, 0.045, 0.14, 0.06)
	ms.rubber.addBox(0.43, 1.08, 0.06, 0.05, 0.09, 0.035) // rubber grip sleeve

	if cfg.hose {
		// Swivel hose elbow near upper +X side.
		ms.chrome.addCylinder(0.36, 1.54, -0.06, 0.46, 1.54, -0.06, 0.030, 0.026, 10, true, true)
		sag := 0.44 + (rng.float64()-0.5)*0.08
		pts := [][3]float64{
			{0.45, 1.54, -0.06},
			{0.56, 1.34, -0.10},
			{0.62, 0.96, -0.10},
			{0.58, sag, -0.04},
			{0.50, sag - 0.04, 0.04},
			{0.46, 0.78, 0.07},
			{0.44, 1.04, 0.06},
		}
		radii := []float64{0.022, 0.021, 0.021, 0.021, 0.021, 0.021, 0.020}
		ms.rubber.addTube(pts, radii, 10, true)
	}

	if cfg.gauges {
		// Twin circular flow/pressure dial gauges on front fascia & sight-glass spinner.
		mpmpAddGauge(ms, -0.18, 1.56, 0.255, 0, 0, 1, 0.062, 0.026, rng.float64()*math.Pi*1.4)
		mpmpAddGauge(ms, 0.18, 1.56, 0.255, 0, 0, 1, 0.062, 0.026, rng.float64()*math.Pi*1.4)
		// Side sight-glass flow meter on -X side.
		ms.chrome.addCylinder(-0.36, 1.38, 0, -0.44, 1.38, 0, 0.045, 0.045, 12, true, true)
		ms.display.addSphere(-0.44, 1.38, 0, 0.036, 0.036, 0.036, 8, 12)
	}
}

// mpmpBuildPumpjack builds an iconic oilfield nodding-donkey beam pumpjack.
func mpmpBuildPumpjack(cfg mpmpNormalizedOpts, rng *mpmpRNG, ms *mpmpMeshSet) {
	// Poured concrete foundation pad + twin steel base skids.
	ms.base.addBox(0, 0.10, 0, 4.40, 0.20, 1.70)
	ms.accent.addBox(0, 0.24, -0.42, 4.10, 0.10, 0.14)
	ms.accent.addBox(0, 0.24, 0.42, 4.10, 0.10, 0.14)
	// Anchor bolts on pad corners.
	for _, bx := range []float64{-2.0, 0.0, 2.0} {
		for _, bz := range []float64{-0.68, 0.68} {
			ms.chrome.addCylinder(bx, 0.20, bz, bx, 0.27, bz, 0.03, 0.03, 6, false, true)
		}
	}

	// Wellhead stuffing box at front (+X = 1.65).
	wx := 1.65
	ms.accent.addCylinder(wx, 0.20, 0, wx, 0.72, 0, 0.14, 0.12, 12, true, true)
	ms.chrome.addCylinder(wx, 0.72, 0, wx, 0.92, 0, 0.09, 0.09, 12, true, true)
	ms.chrome.addTorus(wx, 0.74, 0, 0.14, 0.025, 14, 8, "y")

	// A-frame Samson post centered around X = 0.20, rising to Y = 2.50.
	sx := 0.20
	topY := 2.50
	for _, zSide := range []float64{-0.42, 0.42} {
		ms.housing.addOrientedBox([3]float64{sx - 0.62, 0.28, zSide}, [3]float64{sx, topY, zSide * 0.45}, 0.12, 0.12)
		ms.housing.addOrientedBox([3]float64{sx + 0.62, 0.28, zSide}, [3]float64{sx, topY, zSide * 0.45}, 0.12, 0.12)
		// Horizontal mid brace.
		ms.accent.addOrientedBox([3]float64{sx - 0.34, 1.35, zSide * 0.75}, [3]float64{sx + 0.34, 1.35, zSide * 0.75}, 0.08, 0.08)
	}
	// Cross-bracing between left and right A-frame sides.
	ms.accent.addOrientedBox([3]float64{sx - 0.34, 1.35, -0.32}, [3]float64{sx + 0.34, 1.35, 0.32}, 0.07, 0.07)
	ms.accent.addOrientedBox([3]float64{sx - 0.34, 1.35, 0.32}, [3]float64{sx + 0.34, 1.35, -0.32}, 0.07, 0.07)

	// Saddle bearing at top of Samson post.
	ms.chrome.addCylinder(sx, topY, -0.30, sx, topY, 0.30, 0.10, 0.10, 12, true, true)
	ms.accent.addBox(sx, topY-0.06, 0, 0.36, 0.14, 0.48)

	// Walking beam angled slightly by deterministic seed.
	tilt := 0.14 + (rng.float64()-0.5)*0.16
	cosT, sinT := math.Cos(tilt), math.Sin(tilt)
	frontLen := 1.45
	rearLen := 1.55
	frontTip := [3]float64{sx + frontLen*cosT, topY + frontLen*sinT, 0}
	rearTip := [3]float64{sx - rearLen*cosT, topY - rearLen*sinT, 0}
	ms.housing.addOrientedBox(rearTip, frontTip, 0.22, 0.28)
	// Equalizer crossbar at rear tip.
	ms.chrome.addCylinder(rearTip[0], rearTip[1], -0.44, rearTip[0], rearTip[1], 0.44, 0.055, 0.055, 10, true, true)

	// Iconic curved horsehead at front end of walking beam.
	hhPts := make([][3]float64, 0, 9)
	hhRadii := make([]float64, 0, 9)
	for i := 0; i <= 8; i++ {
		u := float64(i) / 8.0
		ang := -0.75 + u*1.50
		px := frontTip[0] + 0.28*math.Cos(ang)
		py := frontTip[1] - 0.20 + 0.56*math.Sin(ang)
		hhPts = append(hhPts, [3]float64{px, py, 0})
		hhRadii = append(hhRadii, 0.11)
	}
	ms.housing.addTube(hhPts, hhRadii, 10, true)
	// Horsehead side cheek plates.
	ms.accent.addOrientedBox([3]float64{frontTip[0] - 0.10, frontTip[1], -0.10}, [3]float64{frontTip[0] + 0.22, frontTip[1] + 0.28, -0.10}, 0.04, 0.18)
	ms.accent.addOrientedBox([3]float64{frontTip[0] - 0.10, frontTip[1], 0.10}, [3]float64{frontTip[0] + 0.22, frontTip[1] + 0.28, 0.10}, 0.04, 0.18)

	// Wire bridle & polished rod descending from horsehead into wellhead.
	ms.chrome.addCylinder(wx, 0.90, 0, wx, frontTip[1]+0.24, 0, 0.026, 0.026, 8, true, true)
	ms.chrome.addCylinder(wx, frontTip[1]+0.24, -0.09, wx, frontTip[1]+0.24, 0.09, 0.024, 0.024, 8, true, true)

	// Gearbox housing and dual counterweight crank arms at X = -1.10.
	gx := -1.10
	gy := 0.96
	ms.housing.addBox(gx, 0.64, 0, 0.72, 0.72, 0.56)
	ms.chrome.addCylinder(gx, gy, -0.58, gx, gy, 0.58, 0.08, 0.08, 12, true, true)

	crankAng := -0.45 + tilt*1.8
	pinX := gx + 0.48*math.Cos(crankAng)
	pinY := gy + 0.48*math.Sin(crankAng)
	cwX := gx - 0.62*math.Cos(crankAng)
	cwY := gy - 0.62*math.Sin(crankAng)
	for _, zSide := range []float64{-0.44, 0.44} {
		// Crank arm bar.
		ms.accent.addOrientedBox([3]float64{cwX, cwY, zSide}, [3]float64{pinX, pinY, zSide}, 0.16, 0.10)
		// Heavy cast-iron counterweight mass.
		ms.housing.addBox(cwX, cwY, zSide, 0.42, 0.34, 0.16)
		ms.accent.addBox(cwX, cwY, zSide, 0.44, 0.10, 0.18)
		// Pitman connecting rod from crank wrist pin up to rear walking beam equalizer.
		ms.chrome.addCylinder(pinX, pinY, zSide, rearTip[0], rearTip[1], zSide, 0.036, 0.036, 8, true, true)
	}

	// Rear electric drive motor with cooling fins and V-belt guard at X = -1.78.
	mx := -1.78
	ms.housing.addCylinder(mx, 0.56, -0.26, mx, 0.56, 0.26, 0.24, 0.24, 14, true, true)
	for i := -3; i <= 3; i++ {
		fz := float64(i) * 0.065
		ms.accent.addTorus(mx, 0.56, fz, 0.245, 0.018, 14, 6, "z")
	}
	ms.rubber.addOrientedBox([3]float64{mx, 0.56, 0.32}, [3]float64{gx, gy, 0.32}, 0.10, 0.20)

	if cfg.hose {
		// High-pressure flowline pipe & flexible rubber jumper exiting wellhead.
		ms.chrome.addCylinder(wx, 0.52, 0.12, wx, 0.52, 0.48, 0.045, 0.045, 10, true, true)
		pts := [][3]float64{
			{wx, 0.52, 0.48},
			{wx + 0.18, 0.44, 0.72},
			{wx + 0.38, 0.24, 0.80},
			{wx + 0.58, 0.10, 0.70},
			{wx + 0.72, 0.08, 0.48},
		}
		radii := []float64{0.038, 0.036, 0.036, 0.036, 0.038}
		ms.rubber.addTube(pts, radii, 10, true)
		ms.chrome.addCylinder(wx+0.72, 0.08, 0.48, wx+0.78, 0.08, 0.38, 0.046, 0.046, 10, true, true)
	}

	if cfg.gauges {
		// Wellhead pressure gauge & motor control indicator lamp.
		ms.chrome.addCylinder(wx, 0.62, -0.10, wx, 0.62, -0.28, 0.025, 0.025, 8, true, true)
		mpmpAddGauge(ms, wx, 0.72, -0.28, 0, 0, -1, 0.075, 0.03, rng.float64()*math.Pi*1.5)
		ms.accent.addBox(mx-0.24, 0.94, 0, 0.22, 0.32, 0.24)
		ms.display.addBox(mx-0.355, 0.98, 0, 0.02, 0.14, 0.14)
	}
}

// mpmpBuildCentrifugal builds a heavy industrial cast-iron centrifugal pump coupled to a finned motor on a steel skid.
func mpmpBuildCentrifugal(cfg mpmpNormalizedOpts, rng *mpmpRNG, ms *mpmpMeshSet) {
	// Heavy I-beam steel skid base.
	ms.base.addBox(0, 0.06, -0.36, 2.00, 0.12, 0.14)
	ms.base.addBox(0, 0.06, 0.36, 2.00, 0.12, 0.14)
	ms.base.addBox(0, 0.13, 0, 1.96, 0.05, 0.84)
	// Four corner lifting lugs.
	for _, sx := range []float64{-0.92, 0.92} {
		for _, sz := range []float64{-0.36, 0.36} {
			ms.accent.addBox(sx, 0.18, sz, 0.10, 0.08, 0.06)
			ms.chrome.addCylinder(sx, 0.15, sz, sx, 0.23, sz, 0.02, 0.02, 6, false, true)
		}
	}

	// Finned electric induction motor on -X side.
	motorY := 0.54
	ms.base.addBox(-0.46, 0.24, 0, 0.72, 0.18, 0.56) // motor mounting feet
	ms.housing.addCylinder(-0.86, motorY, 0, -0.08, motorY, 0, 0.28, 0.28, 18, true, true)
	// Radial cooling fins along motor barrel.
	for i := 0; i < 10; i++ {
		fx := -0.78 + float64(i)*0.072
		ms.accent.addTorus(fx, motorY, 0, 0.295, 0.018, 18, 6, "x")
	}
	// Rear fan cowl & top terminal junction box.
	ms.accent.addCylinder(-0.96, motorY, 0, -0.84, motorY, 0, 0.26, 0.285, 16, true, true)
	ms.housing.addBox(-0.44, motorY+0.34, 0, 0.24, 0.16, 0.22)
	ms.chrome.addBox(-0.44, motorY+0.43, 0, 0.26, 0.02, 0.24)

	// Coupling shaft & perforated-style chrome coupling guard.
	ms.chrome.addCylinder(-0.08, motorY, 0, 0.34, motorY, 0, 0.065, 0.065, 12, true, true)
	ms.accent.addCylinder(0.02, motorY, 0, 0.24, motorY, 0, 0.115, 0.115, 14, true, true)

	// Bearing pedestal & spiral volute casing on +X side.
	vx := 0.58
	ms.base.addBox(0.42, 0.28, 0, 0.36, 0.26, 0.36)
	ms.housing.addCylinder(0.32, motorY, 0, 0.48, motorY, 0, 0.14, 0.16, 14, true, true)
	// Main circular volute drum + outer torus ring.
	ms.housing.addCylinder(0.46, motorY, 0, 0.70, motorY, 0, 0.34, 0.34, 20, true, true)
	ms.housing.addTorus(vx, motorY, 0, 0.31, 0.11, 20, 10, "x")
	// Ring of chrome hex casing bolts around front cover plate.
	for i := 0; i < 10; i++ {
		a := float64(i) * (2 * math.Pi / 10.0)
		by := motorY + 0.27*math.Cos(a)
		bz := 0.27 * math.Sin(a)
		ms.chrome.addCylinder(0.69, by, bz, 0.74, by, bz, 0.020, 0.020, 6, false, true)
	}

	// Horizontal axial suction inlet nozzle (+X) with bolted circular flange.
	ms.housing.addCylinder(0.70, motorY, 0, 0.96, motorY, 0, 0.13, 0.13, 16, true, true)
	ms.chrome.addCylinder(0.92, motorY, 0, 0.98, motorY, 0, 0.20, 0.20, 16, true, true)
	ms.rubber.addCylinder(0.98, motorY, 0, 1.00, motorY, 0, 0.19, 0.19, 16, true, true)

	// Vertical tangential discharge nozzle (+Y) with top bolted flange.
	ms.housing.addCylinder(vx, motorY+0.26, 0.16, vx, motorY+0.68, 0.16, 0.11, 0.11, 16, true, true)
	ms.chrome.addCylinder(vx, motorY+0.64, 0.16, vx, motorY+0.70, 0.16, 0.18, 0.18, 16, true, true)
	ms.rubber.addCylinder(vx, motorY+0.70, 0.16, vx, motorY+0.72, 0.16, 0.17, 0.17, 16, true, true)

	if cfg.hose {
		// Suction rubber hose curving from axial inlet down toward floor.
		sPts := [][3]float64{
			{0.99, motorY, 0},
			{1.22, motorY - 0.04, 0.04},
			{1.38, motorY - 0.22, 0.14},
			{1.46, 0.14, 0.26},
			{1.52, 0.10, 0.44},
		}
		sRad := []float64{0.10, 0.095, 0.095, 0.095, 0.10}
		ms.rubber.addTube(sPts, sRad, 12, true)
		ms.chrome.addCylinder(1.52, 0.10, 0.44, 1.54, 0.10, 0.54, 0.115, 0.115, 12, true, true)

		// Discharge elbow hose sweeping backward from top flange.
		dPts := [][3]float64{
			{vx, motorY + 0.71, 0.16},
			{vx, motorY + 0.94, 0.18},
			{vx - 0.16, motorY + 1.02, 0.34},
			{vx - 0.38, motorY + 0.92, 0.52},
		}
		dRad := []float64{0.085, 0.082, 0.082, 0.085}
		ms.rubber.addTube(dPts, dRad, 12, true)
		ms.chrome.addTorus(vx, motorY+0.86, 0.17, 0.09, 0.015, 12, 6, "y")
	}

	if cfg.gauges {
		// Discharge & suction pressure gauges on chrome siphon stems.
		ms.chrome.addCylinder(vx, motorY+0.54, 0.26, vx, motorY+0.54, 0.36, 0.018, 0.018, 8, true, true)
		mpmpAddGauge(ms, vx, motorY+0.62, 0.36, 0, 0, 1, 0.068, 0.028, rng.float64()*math.Pi*1.4)
		ms.chrome.addCylinder(0.84, motorY+0.12, 0, 0.84, motorY+0.26, 0, 0.018, 0.018, 8, true, true)
		mpmpAddGauge(ms, 0.84, motorY+0.32, 0, 0, 0, 1, 0.058, 0.024, rng.float64()*math.Pi*1.4)
		// Motor status panel on terminal box.
		ms.display.addBox(-0.44, motorY+0.34, 0.118, 0.14, 0.08, 0.012)
	}
}

// mpmpBuildHandpump builds a rustic cast-iron village/farmyard pitcher water hand-pump with stone trough.
func mpmpBuildHandpump(cfg mpmpNormalizedOpts, rng *mpmpRNG, ms *mpmpMeshSet) {
	// Flagstone plinth beneath the pump + carved stone trough in front (+X).
	ms.base.addBox(-0.18, 0.06, 0, 0.72, 0.12, 0.72)
	// Stone trough floor and 4 walls forming a hollowed basin at +X = 0.58.
	tx := 0.58
	ms.base.addBox(tx, 0.07, 0, 0.84, 0.14, 0.66)
	ms.base.addBox(tx, 0.28, -0.27, 0.84, 0.30, 0.12)
	ms.base.addBox(tx, 0.28, 0.27, 0.84, 0.30, 0.12)
	ms.base.addBox(tx-0.36, 0.28, 0, 0.12, 0.30, 0.42)
	ms.base.addBox(tx+0.36, 0.28, 0, 0.12, 0.30, 0.42)
	// Standing water surface inside trough (subtle reflective/tinted accent or display).
	ms.chrome.addBox(tx, 0.34, 0, 0.60, 0.02, 0.42)

	// Cast-iron bolted base pedestal at X = -0.18.
	px := -0.18
	ms.accent.addCylinder(px, 0.12, 0, px, 0.20, 0, 0.22, 0.18, 16, true, true)
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi/2 + math.Pi/4
		ms.chrome.addCylinder(px+0.17*math.Cos(a), 0.18, 0.17*math.Sin(a), px+0.17*math.Cos(a), 0.23, 0.17*math.Sin(a), 0.018, 0.018, 6, false, true)
	}

	// Tapered cast-iron stand column and upper cylinder barrel.
	ms.housing.addCylinder(px, 0.20, 0, px, 0.76, 0, 0.11, 0.095, 16, true, true)
	ms.accent.addTorus(px, 0.76, 0, 0.115, 0.024, 16, 8, "y")
	ms.housing.addCylinder(px, 0.76, 0, px, 1.24, 0, 0.13, 0.135, 18, true, true)
	ms.accent.addTorus(px, 1.24, 0, 0.145, 0.022, 16, 8, "y")
	// Domed cap & chrome plunger rod.
	ms.housing.addSphere(px, 1.26, 0, 0.135, 0.09, 0.135, 8, 16)
	ms.chrome.addCylinder(px, 1.32, 0, px, 1.54, 0, 0.022, 0.022, 10, true, true)

	// Curved downward-arching pitcher spout projecting over stone trough (+X).
	spoutPts := [][3]float64{
		{px + 0.10, 1.02, 0},
		{px + 0.28, 1.04, 0},
		{px + 0.44, 0.98, 0},
		{px + 0.56, 0.86, 0},
	}
	spoutRad := []float64{0.056, 0.048, 0.042, 0.036}
	ms.housing.addTube(spoutPts, spoutRad, 12, true)
	// Bucket bail hook on underside of spout.
	ms.chrome.addCylinder(px+0.42, 0.94, 0, px+0.44, 0.84, 0, 0.012, 0.012, 8, true, true)
	ms.chrome.addCylinder(px+0.44, 0.84, 0, px+0.49, 0.86, 0, 0.012, 0.012, 8, true, true)

	// Rear fulcrum bracket and sweeping S-curved pivot lever handle (-X).
	handleLift := (rng.float64() - 0.5) * 0.14
	ms.accent.addOrientedBox([3]float64{px - 0.10, 1.22, 0}, [3]float64{px - 0.24, 1.38, 0}, 0.05, 0.07)
	ms.chrome.addCylinder(px-0.24, 1.38, -0.05, px-0.24, 1.38, 0.05, 0.02, 0.02, 8, true, true)
	// Upper link from plunger rod to fulcrum.
	ms.accent.addOrientedBox([3]float64{px, 1.50, 0}, [3]float64{px - 0.24, 1.38, 0}, 0.035, 0.045)
	// Sweeping handle lever arm.
	hPts := [][3]float64{
		{px - 0.24, 1.38, 0},
		{px - 0.48, 1.24 + handleLift*0.4, 0},
		{px - 0.70, 0.96 + handleLift*0.8, 0},
		{px - 0.84, 0.72 + handleLift, 0},
	}
	hRad := []float64{0.026, 0.024, 0.024, 0.030}
	ms.accent.addTube(hPts, hRad, 10, true)
	// Rubberized / wrapped handle grip bulb at tip.
	ms.rubber.addSphere(px-0.86, 0.69+handleLift, 0, 0.038, 0.052, 0.038, 8, 10)

	if cfg.hose {
		// Coiled rubber transfer hose beside the stone trough with brass/chrome nozzle.
		coilX, coilZ := tx-0.06, 0.56
		ms.rubber.addTorus(coilX, 0.045, coilZ, 0.20, 0.028, 20, 8, "y")
		ms.rubber.addTorus(coilX+0.02, 0.095, coilZ-0.02, 0.18, 0.026, 20, 8, "y")
		ms.chrome.addCylinder(coilX+0.18, 0.095, coilZ-0.02, coilX+0.30, 0.14, coilZ-0.08, 0.022, 0.014, 8, true, true)
	}

	if cfg.gauges {
		// Vintage pressure/water-table dial mounted on side tap collar.
		ms.chrome.addCylinder(px, 0.98, 0.12, px, 0.98, 0.22, 0.018, 0.018, 8, true, true)
		mpmpAddGauge(ms, px, 0.98, 0.24, 0, 0, 1, 0.062, 0.026, rng.float64()*math.Pi*1.5)
	}
}

// mpmpBuildDewatering builds a wheeled yellow construction-site diesel trash/dewatering pump with roll cage.
func mpmpBuildDewatering(cfg mpmpNormalizedOpts, rng *mpmpRNG, ms *mpmpMeshSet) {
	// Pneumatic wheels on rear axle (-X = -0.34, wheel radius 0.20 so axle at y=0.20).
	wheelR := 0.20
	for _, zSide := range []float64{-0.42, 0.42} {
		ms.rubber.addTorus(-0.34, wheelR, zSide, 0.145, 0.055, 18, 10, "z")
		ms.chrome.addCylinder(-0.34, wheelR, zSide-0.04, -0.34, wheelR, zSide+0.04, 0.095, 0.095, 14, true, true)
	}
	ms.chrome.addCylinder(-0.34, wheelR, -0.44, -0.34, wheelR, 0.44, 0.024, 0.024, 10, true, true)

	// Front rubber-footed stabilizer legs (+X = 0.44).
	for _, zSide := range []float64{-0.32, 0.32} {
		ms.base.addCylinder(0.44, 0.04, zSide, 0.44, 0.22, zSide, 0.026, 0.026, 8, true, true)
		ms.rubber.addCylinder(0.44, 0.0, zSide, 0.44, 0.05, zSide, 0.042, 0.036, 10, true, true)
	}

	// Tubular steel chassis deck at y = 0.22.
	ms.base.addBox(0.04, 0.24, 0, 1.02, 0.06, 0.72)

	// Full wrap-around tubular protective roll cage.
	cX0, cX1 := -0.46, 0.54
	cZ0, cZ1 := -0.35, 0.35
	cY0, cY1 := 0.26, 0.96
	for _, x := range []float64{cX0, cX1} {
		for _, z := range []float64{cZ0, cZ1} {
			ms.accent.addCylinder(x, cY0, z, x, cY1, z, 0.022, 0.022, 8, true, true)
		}
		ms.accent.addCylinder(x, cY1, cZ0, x, cY1, cZ1, 0.022, 0.022, 8, true, true)
	}
	for _, z := range []float64{cZ0, cZ1} {
		ms.accent.addCylinder(cX0, cY1, z, cX1, cY1, z, 0.022, 0.022, 8, true, true)
		// Rear push-bar handles extending toward -X.
		ms.accent.addCylinder(cX0, cY1-0.06, z, cX0-0.28, cY1+0.02, z, 0.020, 0.020, 8, true, true)
		ms.rubber.addCylinder(cX0-0.28, cY1+0.02, z, cX0-0.42, cY1+0.05, z, 0.026, 0.026, 8, true, true)
	}
	// Top center lifting bail bar.
	ms.chrome.addCylinder(0.04, cY1, cZ0, 0.04, cY1, cZ1, 0.024, 0.024, 8, true, true)

	// Diesel engine block on -X side + top cylindrical fuel tank + chrome muffler.
	ms.housing.addBox(-0.14, 0.50, 0, 0.44, 0.44, 0.42)
	ms.housing.addCylinder(-0.14, 0.78, -0.18, -0.14, 0.78, 0.18, 0.11, 0.11, 14, true, true) // fuel tank
	ms.chrome.addCylinder(-0.14, 0.89, 0.08, -0.14, 0.93, 0.08, 0.035, 0.035, 10, true, true) // fuel cap
	ms.chrome.addBox(-0.32, 0.66, -0.24, 0.16, 0.18, 0.12)                                    // exhaust muffler
	ms.accent.addCylinder(-0.14, 0.48, 0.21, -0.14, 0.48, 0.27, 0.13, 0.12, 14, true, true)   // recoil pull starter

	// Cast-aluminum trash-pump volute chamber on +X side with large camlock ports.
	px := 0.30
	py := 0.48
	ms.chrome.addCylinder(0.18, py, 0, 0.42, py, 0, 0.22, 0.22, 18, true, true)
	ms.housing.addTorus(px, py, 0, 0.19, 0.075, 18, 8, "x")
	// Large horizontal suction inlet (+X) and vertical discharge outlet (+Y).
	ms.chrome.addCylinder(0.42, py, 0, 0.58, py, 0, 0.085, 0.085, 14, true, true)
	ms.chrome.addCylinder(px, py+0.18, 0.06, px, py+0.42, 0.06, 0.075, 0.075, 14, true, true)

	if cfg.hose {
		// Heavy-duty ribbed corrugated suction hose with chrome strainer basket.
		pts := [][3]float64{
			{0.58, py, 0},
			{0.82, py - 0.04, 0.08},
			{1.02, 0.26, 0.24},
			{1.16, 0.10, 0.44},
			{1.28, 0.09, 0.66},
		}
		rad := []float64{0.072, 0.070, 0.070, 0.070, 0.072}
		ms.rubber.addTube(pts, rad, 12, true)
		// Corrugation ribs along suction hose.
		for i := 1; i < len(pts); i++ {
			mid := [3]float64{
				0.5 * (pts[i-1][0] + pts[i][0]),
				0.5 * (pts[i-1][1] + pts[i][1]),
				0.5 * (pts[i-1][2] + pts[i][2]),
			}
			ms.accent.addSphere(mid[0], mid[1], mid[2], 0.082, 0.082, 0.082, 6, 10)
		}
		// Perforated-style strainer basket at suction end.
		ms.chrome.addCylinder(1.28, 0.09, 0.66, 1.38, 0.09, 0.84, 0.092, 0.086, 12, true, true)
	}

	if cfg.gauges {
		// Control plate with pressure gauge and glowing hour-meter status readout.
		ms.accent.addBox(0.08, 0.72, 0.31, 0.30, 0.18, 0.04)
		mpmpAddGauge(ms, 0.01, 0.72, 0.34, 0, 0, 1, 0.056, 0.024, rng.float64()*math.Pi*1.4)
		ms.display.addBox(0.14, 0.72, 0.335, 0.10, 0.06, 0.012)
	}
}

// mpmpBuildScifi builds a futuristic glowing coolant/plasma transfer pump station.
func mpmpBuildScifi(cfg mpmpNormalizedOpts, rng *mpmpRNG, ms *mpmpMeshSet) {
	// Octagonal alloy deck plinth with recessed glowing perimeter strips.
	ms.base.addCylinder(0, 0.0, 0, 0, 0.14, 0, 0.98, 0.90, 8, true, true)
	ms.accent.addCylinder(0, 0.14, 0, 0, 0.22, 0, 0.84, 0.80, 8, true, true)
	ms.display.addTorus(0, 0.15, 0, 0.86, 0.018, 8, 6, "y")

	// Central pressurized glowing plasma/coolant containment core column.
	ms.display.addCylinder(0, 0.26, 0, 0, 1.72, 0, 0.24, 0.24, 20, true, true)
	// Magnetic containment chrome rings along the glowing column.
	for i := 0; i < 5; i++ {
		ry := 0.42 + float64(i)*0.29
		ms.chrome.addTorus(0, ry, 0, 0.275, 0.028, 20, 8, "y")
	}

	// Twin armored vertical containment pylons on -X and +X.
	for _, sx := range []float64{-0.52, 0.52} {
		ms.housing.addBox(sx, 1.02, 0, 0.26, 1.56, 0.42)
		ms.accent.addBox(sx, 1.02, 0, 0.30, 0.34, 0.46)
		// External cylindrical coolant accumulator tanks on outer flanks.
		tx := sx * 1.48
		ms.housing.addCylinder(tx, 0.44, 0, tx, 1.46, 0, 0.15, 0.15, 14, true, true)
		ms.chrome.addSphere(tx, 1.46, 0, 0.15, 0.10, 0.15, 6, 14)
		ms.chrome.addSphere(tx, 0.44, 0, 0.15, 0.09, 0.15, 6, 14)
		// Glowing level strip along each tank.
		ms.display.addBox(tx, 0.95, 0.155, 0.04, 0.72, 0.018)
	}

	// Upper pressure manifold crown with radiator heat-sink fins.
	ms.housing.addCylinder(0, 1.72, 0, 0, 1.98, 0, 0.58, 0.46, 8, true, true)
	ms.chrome.addCylinder(0, 1.98, 0, 0, 2.12, 0, 0.28, 0.22, 12, true, true)
	ms.display.addSphere(0, 2.14, 0, 0.14, 0.08, 0.14, 6, 14)
	for i := -2; i <= 2; i++ {
		fz := float64(i) * 0.12
		ms.accent.addBox(0, 1.88, fz, 1.18, 0.06, 0.03)
	}

	// Angled front holographic control console pedestal (+Z).
	ms.housing.addBox(0, 0.54, 0.56, 0.52, 0.66, 0.24)
	ms.accent.addOrientedBox([3]float64{0, 0.86, 0.54}, [3]float64{0, 1.02, 0.68}, 0.50, 0.06)
	ms.display.addOrientedBox([3]float64{0, 0.89, 0.57}, [3]float64{0, 1.02, 0.69}, 0.42, 0.02)

	if cfg.hose {
		// Armored umbilical plasma transfer conduit curving from right pylon to quick-disconnect coupler.
		pts := [][3]float64{
			{0.66, 1.24, 0.16},
			{0.92, 1.12, 0.34},
			{1.06, 0.78, 0.42},
			{1.02, 0.36, 0.44},
			{0.88, 0.22, 0.56},
		}
		rad := []float64{0.052, 0.048, 0.048, 0.048, 0.052}
		ms.rubber.addTube(pts, rad, 12, true)
		for i := 1; i < len(pts); i++ {
			mid := [3]float64{
				0.5 * (pts[i-1][0] + pts[i][0]),
				0.5 * (pts[i-1][1] + pts[i][1]),
				0.5 * (pts[i-1][2] + pts[i][2]),
			}
			ms.chrome.addSphere(mid[0], mid[1], mid[2], 0.062, 0.062, 0.062, 6, 10)
		}
		// Quick-disconnect plasma nozzle coupler.
		ms.chrome.addCylinder(0.88, 0.22, 0.56, 0.78, 0.20, 0.68, 0.062, 0.045, 12, true, true)
		ms.display.addTorus(0.83, 0.21, 0.62, 0.058, 0.012, 12, 6, "z")
	}

	if cfg.gauges {
		// Twin holographic pressure/flow dials + triple vertical status bar readouts.
		mpmpAddGauge(ms, -0.52, 1.38, 0.22, 0, 0, 1, 0.078, 0.03, rng.float64()*math.Pi*1.5)
		mpmpAddGauge(ms, 0.52, 1.38, 0.22, 0, 0, 1, 0.078, 0.03, rng.float64()*math.Pi*1.5)
		for i := -1; i <= 1; i++ {
			bx := float64(i) * 0.10
			barH := 0.14 + float64(i+2)*0.05 + rng.float64()*0.04
			ms.accent.addBox(bx, 0.58, 0.69, 0.06, 0.30, 0.02)
			ms.display.addBox(bx, 0.44+barH*0.5, 0.705, 0.04, barH, 0.012)
		}
	}
}

// mpmpAddGauge adds a circular chrome bezel pressure/flow dial with illuminated face and needle.
func mpmpAddGauge(ms *mpmpMeshSet, cx, cy, cz, nx, ny, nz, radius, depth, needleAngle float64) {
	nx, ny, nz = mpmpNormalize3(nx, ny, nz)
	x0, y0, z0 := cx-nx*depth*0.5, cy-ny*depth*0.5, cz-nz*depth*0.5
	x1, y1, z1 := cx+nx*depth*0.5, cy+ny*depth*0.5, cz+nz*depth*0.5
	ms.chrome.addCylinder(x0, y0, z0, x1, y1, z1, radius, radius, 16, true, true)
	fx0, fy0, fz0 := cx+nx*depth*0.42, cy+ny*depth*0.42, cz+nz*depth*0.42
	fx1, fy1, fz1 := cx+nx*depth*0.56, cy+ny*depth*0.56, cz+nz*depth*0.56
	ms.display.addCylinder(fx0, fy0, fz0, fx1, fy1, fz1, radius*0.80, radius*0.80, 16, false, true)

	// Build orthonormal basis in dial plane for needle.
	ux, uy, uz, vx, vy, vz := mpmpOrthoBasis(nx, ny, nz)
	ca, sa := math.Cos(needleAngle), math.Sin(needleAngle)
	dx := ux*ca + vx*sa
	dy := uy*ca + vy*sa
	dz := uz*ca + vz*sa
	ncx := cx + nx*(depth*0.60)
	ncy := cy + ny*(depth*0.60)
	ncz := cz + nz*(depth*0.60)
	nLen := radius * 0.68
	ms.accent.addCylinder(ncx, ncy, ncz, ncx+dx*nLen, ncy+dy*nLen, ncz+dz*nLen, radius*0.07, radius*0.03, 6, true, true)
}

// --- Submesh primitive builders ---

type mpmpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpmpSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpmpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpmpSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mpmpSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mpmpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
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
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = m.addVertex(cx+f.v[i][0], cy+f.v[i][1], cz+f.v[i][2], f.n[0], f.n[1], f.n[2], uvs[i][0], uvs[i][1])
		}
		m.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (m *mpmpSubmesh) addOrientedBox(p0, p1 [3]float64, width, height float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	ux, uy, uz, vx, vy, vz := mpmpOrthoBasis(ax, ay, az)
	hw, hh := width*0.5, height*0.5

	corner := func(t, sU, sV float64) [3]float64 {
		return [3]float64{
			p0[0] + dx*t + ux*sU*hw + vx*sV*hh,
			p0[1] + dy*t + uy*sU*hw + vy*sV*hh,
			p0[2] + dz*t + uz*sU*hw + vz*sV*hh,
		}
	}
	addFace := func(c0, c1, c2, c3 [3]float64, nx, ny, nz float64) {
		i0 := m.addVertex(c0[0], c0[1], c0[2], nx, ny, nz, 0, 0)
		i1 := m.addVertex(c1[0], c1[1], c1[2], nx, ny, nz, 1, 0)
		i2 := m.addVertex(c2[0], c2[1], c2[2], nx, ny, nz, 1, 1)
		i3 := m.addVertex(c3[0], c3[1], c3[2], nx, ny, nz, 0, 1)
		m.addQuad(i0, i1, i2, i3)
	}
	c000 := corner(0, -1, -1)
	c010 := corner(0, 1, -1)
	c011 := corner(0, 1, 1)
	c001 := corner(0, -1, 1)
	c100 := corner(1, -1, -1)
	c110 := corner(1, 1, -1)
	c111 := corner(1, 1, 1)
	c101 := corner(1, -1, 1)

	addFace(c000, c001, c011, c010, -ax, -ay, -az)
	addFace(c100, c110, c111, c101, ax, ay, az)
	addFace(c010, c011, c111, c110, ux, uy, uz)
	addFace(c001, c000, c100, c101, -ux, -uy, -uz)
	addFace(c001, c101, c111, c011, vx, vy, vz)
	addFace(c000, c010, c110, c100, -vx, -vy, -vz)
}

func (m *mpmpSubmesh) addCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	ux, uy, uz, vx, vy, vz := mpmpOrthoBasis(ax, ay, az)

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		nx, ny, nz := mpmpNormalize3(rx+ax*slope, ry+ay*slope, rz+az*slope)
		ring0[i] = m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, nx, ny, nz, u, 0)
		ring1[i] = m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		cIdx := m.addVertex(x0, y0, z0, -ax, -ay, -az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			capRing[i] = m.addVertex(x0+rx*r0, y0+ry*r0, z0+rz*r0, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := m.addVertex(x1, y1, z1, ax, ay, az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := ux*ca + vx*sa
			ry := uy*ca + vy*sa
			rz := uz*ca + vz*sa
			capRing[i] = m.addVertex(x1+rx*r1, y1+ry*r1, z1+rz*r1, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func (m *mpmpSubmesh) addTube(pts [][3]float64, radii []float64, segs int, capEnds bool) {
	if len(pts) < 2 || len(radii) != len(pts) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	n := len(pts)
	rings := make([][]uint32, n)

	var prevU [3]float64
	for i := 0; i < n; i++ {
		var tx, ty, tz float64
		if i == 0 {
			tx, ty, tz = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2]
		} else if i == n-1 {
			tx, ty, tz = pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1], pts[n-1][2]-pts[n-2][2]
		} else {
			tx, ty, tz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		tx, ty, tz = mpmpNormalize3(tx, ty, tz)

		var ux, uy, uz, vx, vy, vz float64
		if i == 0 {
			ux, uy, uz, vx, vy, vz = mpmpOrthoBasis(tx, ty, tz)
		} else {
			// Parallel transport previous normal frame to avoid twists.
			dot := prevU[0]*tx + prevU[1]*ty + prevU[2]*tz
			ux, uy, uz = prevU[0]-dot*tx, prevU[1]-dot*ty, prevU[2]-dot*tz
			if ux*ux+uy*uy+uz*uz <= 1e-8 {
				ux, uy, uz, vx, vy, vz = mpmpOrthoBasis(tx, ty, tz)
			} else {
				ux, uy, uz = mpmpNormalize3(ux, uy, uz)
				vx, vy, vz = mpmpCross(tx, ty, tz, ux, uy, uz)
				vx, vy, vz = mpmpNormalize3(vx, vy, vz)
			}
		}
		prevU = [3]float64{ux, uy, uz}

		vCoord := float64(i) / float64(n-1)
		r := radii[i]
		ring := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := uCoord * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx := ux*ca + vx*sa
			ny := uy*ca + vy*sa
			nz := uz*ca + vz*sa
			ring[j] = m.addVertex(pts[i][0]+nx*r, pts[i][1]+ny*r, pts[i][2]+nz*r, nx, ny, nz, uCoord, vCoord)
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		for j := 0; j < segs; j++ {
			m.addQuad(rings[i][j], rings[i][j+1], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capEnds {
		// Start cap.
		t0x, t0y, t0z := mpmpNormalize3(pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2])
		c0 := m.addVertex(pts[0][0], pts[0][1], pts[0][2], -t0x, -t0y, -t0z, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.addTri(c0, rings[0][j+1], rings[0][j])
		}
		// End cap.
		t1x, t1y, t1z := mpmpNormalize3(pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1], pts[n-1][2]-pts[n-2][2])
		c1 := m.addVertex(pts[n-1][0], pts[n-1][1], pts[n-1][2], t1x, t1y, t1z, 0.5, 0.5)
		for j := 0; j < segs; j++ {
			m.addTri(c1, rings[n-1][j], rings[n-1][j+1])
		}
	}
}

func (m *mpmpSubmesh) addTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis string) {
	if majorSegs < 3 {
		majorSegs = 3
	}
	if minorSegs < 3 {
		minorSegs = 3
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			// Local torus around Y axis.
			lx, ly, lz := r*ct, minorR*sp, r*st
			lnx, lny, lnz := cp*ct, sp, cp*st

			var px, py, pz, nx, ny, nz float64
			switch axis {
			case "x":
				px, py, pz = ly, lx, lz
				nx, ny, nz = lny, lnx, lnz
			case "z":
				px, py, pz = lx, lz, ly
				nx, ny, nz = lnx, lnz, lny
			default: // "y"
				px, py, pz = lx, ly, lz
				nx, ny, nz = lnx, lny, lnz
			}
			row[j] = m.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (m *mpmpSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 3 {
		latSegs = 3
	}
	if lonSegs < 4 {
		lonSegs = 4
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			row[j] = m.addVertex(cx+nx*rx, cy+ny*ry, cz+nz*rz, nx/math.Max(rx, 1e-6), ny/math.Max(ry, 1e-6), nz/math.Max(rz, 1e-6), u, v)
		}
		grid[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			m.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

// --- Math, PRNG, and file helpers ---

func mpmpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mpmpCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mpmpOrthoBasis(ax, ay, az float64) (ux, uy, uz, vx, vy, vz float64) {
	rx, ry, rz := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		rx, ry, rz = 1.0, 0.0, 0.0
	}
	ux, uy, uz = mpmpCross(rx, ry, rz, ax, ay, az)
	ux, uy, uz = mpmpNormalize3(ux, uy, uz)
	vx, vy, vz = mpmpCross(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mpmpNormalize3(vx, vy, vz)
	return
}

type mpmpRNG struct {
	state uint64
}

func mpmpNewRNG(seed int64) *mpmpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpmpRNG{state: s}
}

func (r *mpmpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpmpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mpmpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpmpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpmpCleanZero(v[0]), mpmpCleanZero(v[1]), mpmpCleanZero(v[2])}
}

func mpmpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpmpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpump-*.tmp")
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

// mpmpRunPumpjack forwards -style pumpjack to the classic pumpjack of kiln gen mesh oilpumpjack, which has the fuller nodding-donkey model, passing -seed and that command's own defaults for every other flag.
func mpmpRunPumpjack(a *clikit.IO, fs *flag.FlagSet, outPath string, seed int64, asJSON bool) error {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	for _, name := range []string{"scale", "hose", "gauges", "color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style pumpjack, which builds kiln gen mesh oilpumpjack -style classic; run that command for its size and other flags", name)
		}
	}
	return mesho.RunClassicPumpjack(a, "meshpump", outPath, 0, 0, seed, asJSON)
}
