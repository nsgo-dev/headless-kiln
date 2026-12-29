package meshgu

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

const (
	mgnyDefaultPreset  = "er"
	mgnyDefaultScale   = 1.0
	mgnyDefaultRails   = true
	mgnyDefaultIV      = true
	mgnyDefaultIncline = 15.0
	mgnyDefaultSeed    = int64(1)
)

var MeshgurneyCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshgurney",
	Summary: "Generate procedural hospital gurney, ambulance cot, ICU bed, morgue table, abandoned gurney, and sci-fi medbay biobed GLBs, and beds sized in meters: a diagnostic medbay bed, a hospital ward bed and a field cot",
	Define:  mgnyDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"biobed", "biobed"}, {"ward", "icu"}, {"field-cot", "field"}},
	Command: mmdbbCommand,
})

type mgnyOptions struct {
	Preset  string
	Scale   float64
	Rails   bool
	IV      bool
	Incline float64
	Finish  string
	Seed    int64
}

type mgnyResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Rails     bool       `json:"rails"`
	IV        bool       `json:"iv"`
	Incline   float64    `json:"incline"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

func mgnyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		rails   bool
		iv      bool
		incline float64
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgnyDefaultPreset, "gurney `style`: er, ambulance, icu, morgue, abandoned, or scifi")
	fs.Float64Var(&scale, "scale", mgnyDefaultScale, "uniform overall `scale` multiplier (> 0)")
	fs.BoolVar(&rails, "rails", mgnyDefaultRails, "raise chrome or molded side safety guardrails")
	fs.BoolVar(&iv, "iv", mgnyDefaultIV, "include attached corner IV drip pole and hanging saline bag")
	fs.Float64Var(&incline, "incline", mgnyDefaultIncline, "backrest tilt `angle` in degrees (0..60)")
	fs.StringVar(&finish, "finish", "", "material `finish`: hospital, chrome, orange, rusted, or scifi (empty uses style default)")
	fs.Int64Var(&seed, "seed", mgnyDefaultSeed, "deterministic PRNG `seed` for caster swivel and cloth/wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gurney takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gurney needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "er", "ambulance", "icu", "morgue", "abandoned", "scifi":
		default:
			return clikit.Usagef("-style must be er, ambulance, icu, morgue, abandoned, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(incline) || math.IsInf(incline, 0) || incline < 0 || incline > 60 {
			return clikit.Usagef("-incline must be finite and in [0, 60], got %v", incline)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "hospital", "chrome", "orange", "rusted", "scifi":
			default:
				return clikit.Usagef("-finish must be hospital, chrome, orange, rusted, or scifi, got %q", finish)
			}
		}

		opts := mgnyOptions{
			Preset:  preset,
			Scale:   scale,
			Rails:   rails,
			IV:      iv,
			Incline: incline,
			Finish:  finish,
			Seed:    seed,
		}

		doc, err := mgnyWriteGLB(outPath, opts)
		if err != nil {
			return err
		}
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshgurney"}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, rails=%t, iv=%t, incline=%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Preset, doc.Finish, doc.Scale, doc.Rails, doc.IV, doc.Incline, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgnyResolveFinish(preset, finish string) string {
	if finish != "" {
		return finish
	}
	switch preset {
	case "ambulance":
		return "orange"
	case "morgue":
		return "chrome"
	case "abandoned":
		return "rusted"
	case "scifi":
		return "scifi"
	default:
		return "hospital"
	}
}

type mgnyPalette struct {
	frameColor    [3]float32
	frameMetal    float32
	frameRough    float32
	chromeColor   [3]float32
	chromeMetal   float32
	chromeRough   float32
	mattressColor [3]float32
	mattressMetal float32
	mattressRough float32
	wheelColor    [3]float32
	wheelMetal    float32
	wheelRough    float32
	accentColor   [3]float32
	accentMetal   float32
	accentRough   float32
	glassColor    [4]float32
	glassEmissive [3]float32
	glassRough    float32
}

func mgnySelectPalette(preset, finish string) mgnyPalette {
	// Start from finish-driven base materials.
	p := mgnyPalette{
		frameColor:    [3]float32{0.86, 0.89, 0.92},
		frameMetal:    0.18,
		frameRough:    0.34,
		chromeColor:   [3]float32{0.84, 0.87, 0.90},
		chromeMetal:   0.92,
		chromeRough:   0.16,
		mattressColor: [3]float32{0.18, 0.42, 0.62},
		mattressMetal: 0.02,
		mattressRough: 0.62,
		wheelColor:    [3]float32{0.08, 0.09, 0.10},
		wheelMetal:    0.05,
		wheelRough:    0.78,
		accentColor:   [3]float32{0.92, 0.94, 0.96},
		accentMetal:   0.04,
		accentRough:   0.72,
		glassColor:    [4]float32{0.78, 0.92, 0.98, 0.52},
		glassEmissive: [3]float32{0.04, 0.08, 0.10},
		glassRough:    0.14,
	}

	switch finish {
	case "chrome":
		p.frameColor = [3]float32{0.76, 0.80, 0.84}
		p.frameMetal = 0.88
		p.frameRough = 0.22
		p.mattressColor = [3]float32{0.68, 0.72, 0.76}
		p.mattressMetal = 0.82
		p.mattressRough = 0.28
		p.accentColor = [3]float32{0.44, 0.48, 0.52}
		p.accentMetal = 0.75
		p.accentRough = 0.34
	case "orange":
		p.frameColor = [3]float32{0.82, 0.84, 0.87}
		p.frameMetal = 0.78
		p.frameRough = 0.26
		p.mattressColor = [3]float32{0.88, 0.32, 0.06}
		p.mattressMetal = 0.02
		p.mattressRough = 0.56
		p.accentColor = [3]float32{0.96, 0.42, 0.05}
		p.accentMetal = 0.04
		p.accentRough = 0.50
	case "rusted":
		p.frameColor = [3]float32{0.42, 0.26, 0.18}
		p.frameMetal = 0.45
		p.frameRough = 0.86
		p.chromeColor = [3]float32{0.52, 0.44, 0.38}
		p.chromeMetal = 0.62
		p.chromeRough = 0.68
		p.mattressColor = [3]float32{0.46, 0.44, 0.38}
		p.mattressMetal = 0.0
		p.mattressRough = 0.92
		p.accentColor = [3]float32{0.62, 0.58, 0.48}
		p.accentMetal = 0.0
		p.accentRough = 0.90
		p.glassColor = [4]float32{0.72, 0.74, 0.58, 0.48}
		p.glassEmissive = [3]float32{0.0, 0.0, 0.0}
	case "scifi":
		p.frameColor = [3]float32{0.90, 0.93, 0.96}
		p.frameMetal = 0.32
		p.frameRough = 0.20
		p.chromeColor = [3]float32{0.72, 0.80, 0.88}
		p.chromeMetal = 0.88
		p.chromeRough = 0.14
		p.mattressColor = [3]float32{0.14, 0.18, 0.24}
		p.mattressMetal = 0.08
		p.mattressRough = 0.44
		p.wheelColor = [3]float32{0.12, 0.15, 0.20}
		p.wheelMetal = 0.55
		p.wheelRough = 0.32
		p.accentColor = [3]float32{0.10, 0.78, 0.92}
		p.accentMetal = 0.30
		p.accentRough = 0.24
		p.glassColor = [4]float32{0.16, 0.86, 1.0, 0.44}
		p.glassEmissive = [3]float32{0.14, 0.95, 1.15}
		p.glassRough = 0.10
	}

	// Preset-specific secondary adjustments that preserve explicit finish intent.
	switch preset {
	case "er":
		if finish == "hospital" {
			p.accentColor = [3]float32{0.16, 0.56, 0.34} // medical oxygen cylinder green + clean trim
		}
	case "icu":
		if finish == "hospital" {
			p.frameColor = [3]float32{0.84, 0.88, 0.90}
			p.mattressColor = [3]float32{0.22, 0.48, 0.64}
			p.accentColor = [3]float32{0.24, 0.32, 0.40}
		}
	case "morgue":
		if finish == "chrome" {
			p.mattressColor = [3]float32{0.72, 0.76, 0.80}
			p.mattressMetal = 0.90
			p.mattressRough = 0.22
		}
	}

	return p
}

// mgnyMaterialSet holds the six distinct material submeshes for the gurney.
type mgnyMaterialSet struct {
	frame    *mgnySubmesh
	chrome   *mgnySubmesh
	mattress *mgnySubmesh
	wheels   *mgnySubmesh
	accent   *mgnySubmesh
	glass    *mgnySubmesh
}

func mgnyNewMaterialSet() *mgnyMaterialSet {
	return &mgnyMaterialSet{
		frame:    &mgnySubmesh{},
		chrome:   &mgnySubmesh{},
		mattress: &mgnySubmesh{},
		wheels:   &mgnySubmesh{},
		accent:   &mgnySubmesh{},
		glass:    &mgnySubmesh{},
	}
}

func (ms *mgnyMaterialSet) all() []*mgnySubmesh {
	return []*mgnySubmesh{ms.frame, ms.chrome, ms.mattress, ms.wheels, ms.accent, ms.glass}
}

// mgnyBuildScene generates the procedural multi-material gurney scene and summary metrics.
func mgnyBuildScene(opts mgnyOptions) (*scenemodel.Built, mgnyResult, error) {
	finish := mgnyResolveFinish(opts.Preset, opts.Finish)
	rng := mgnyNewRNG(opts.Seed)
	mats := mgnyNewMaterialSet()

	switch opts.Preset {
	case "er":
		mgnyBuildER(mats, opts, rng)
	case "ambulance":
		mgnyBuildAmbulance(mats, opts, rng)
	case "icu":
		mgnyBuildICU(mats, opts, rng)
	case "morgue":
		mgnyBuildMorgue(mats, opts, rng)
	case "abandoned":
		mgnyBuildAbandoned(mats, opts, rng)
	case "scifi":
		mgnyBuildSciFi(mats, opts, rng)
	default:
		return nil, mgnyResult{}, fmt.Errorf("gen mesh gurney: unsupported style %q", opts.Preset)
	}

	// Ground cleanly to y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, sm := range mats.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	scale := opts.Scale
	for _, sm := range mats.all() {
		for i, v := range sm.positions {
			sm.positions[i] = math3d.Vec3{
				X: float32(float64(v.X) * scale),
				Y: float32((float64(v.Y) - minY) * scale),
				Z: float32(float64(v.Z) * scale),
			}
		}
	}

	pal := mgnySelectPalette(opts.Preset, finish)
	type matDef struct {
		sub *mgnySubmesh
		mat scenemodel.Material
	}
	defs := []matDef{
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      "gurney_frame",
				BaseColor: math3d.Vec4{X: pal.frameColor[0], Y: pal.frameColor[1], Z: pal.frameColor[2], W: 1.0},
				Metallic:  pal.frameMetal,
				Roughness: pal.frameRough,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "gurney_chrome",
				BaseColor: math3d.Vec4{X: pal.chromeColor[0], Y: pal.chromeColor[1], Z: pal.chromeColor[2], W: 1.0},
				Metallic:  pal.chromeMetal,
				Roughness: pal.chromeRough,
			},
		},
		{
			sub: mats.mattress,
			mat: scenemodel.Material{
				Name:      "gurney_mattress",
				BaseColor: math3d.Vec4{X: pal.mattressColor[0], Y: pal.mattressColor[1], Z: pal.mattressColor[2], W: 1.0},
				Metallic:  pal.mattressMetal,
				Roughness: pal.mattressRough,
			},
		},
		{
			sub: mats.wheels,
			mat: scenemodel.Material{
				Name:      "gurney_wheels",
				BaseColor: math3d.Vec4{X: pal.wheelColor[0], Y: pal.wheelColor[1], Z: pal.wheelColor[2], W: 1.0},
				Metallic:  pal.wheelMetal,
				Roughness: pal.wheelRough,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "gurney_accent",
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1.0},
				Metallic:  pal.accentMetal,
				Roughness: pal.accentRough,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:        "gurney_glass_holo",
				BaseColor:   math3d.Vec4{X: pal.glassColor[0], Y: pal.glassColor[1], Z: pal.glassColor[2], W: pal.glassColor[3]},
				Emissive:    math3d.Vec3{X: pal.glassEmissive[0], Y: pal.glassEmissive[1], Z: pal.glassEmissive[2]},
				Metallic:    0.05,
				Roughness:   pal.glassRough,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   authorwinding.FaceOutward(d.sub.positions, d.sub.normals, d.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gurney")
	if err := root.AddChild(node); err != nil {
		return nil, mgnyResult{}, fmt.Errorf("gen mesh gurney: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gurney": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gurney",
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

	res := mgnyResult{
		Preset:    opts.Preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Rails:     opts.Rails,
		IV:        opts.IV,
		Incline:   opts.Incline,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mgnyCleanVec3(bMin),
		BoundsMax: mgnyCleanVec3(bMax),
	}
	return built, res, nil
}

func mgnyWriteGLB(outPath string, opts mgnyOptions) (mgnyResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgnyResult{}, errors.New("gen mesh gurney: output path is required")
	}

	built, res, err := mgnyBuildScene(opts)
	if err != nil {
		return mgnyResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgnyResult{}, fmt.Errorf("gen mesh gurney: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgnyResult{}, fmt.Errorf("gen mesh gurney: mkdir: %w", err)
	}
	if err := mgnyWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgnyResult{}, fmt.Errorf("gen mesh gurney: write %s: %w", outPath, err)
	}

	res.Output = outPath
	return res, nil
}

// ============================================================================
// Preset Builders
// ============================================================================

// mgnyBuildER builds a classic hospital emergency-room wheeled gurney with
// hydraulic pedestal base, 4 locking casters, oxygen-tank tray, folding chrome
// side rails, inclined foam mattress with pillow, and corner IV drip pole.
func mgnyBuildER(m *mgnyMaterialSet, opts mgnyOptions, rng *mgnyRNG) {
	const (
		deckW    = 0.76
		deckL    = 2.02
		deckY    = 0.80
		baseY    = 0.21
		wheelRad = 0.085
	)

	// 4 locking swivel casters grounded at y = 0.
	casterPositions := [4][2]float64{
		{-0.31, -0.78},
		{0.31, -0.78},
		{-0.31, 0.78},
		{0.31, 0.78},
	}
	for _, pos := range casterPositions {
		swivel := (rng.float64() - 0.5) * 0.45
		mgnyAddCasterWheel(m.chrome, m.wheels, pos[0], pos[1], wheelRad, 0.036, swivel)
	}

	// Lower H-frame wheeled base chassis.
	m.frame.addBox(-0.31, baseY, 0, 0.055, 0.055, 1.62)
	m.frame.addBox(0.31, baseY, 0, 0.055, 0.055, 1.62)
	m.frame.addBox(0, baseY, -0.76, 0.68, 0.055, 0.06)
	m.frame.addBox(0, baseY, 0.76, 0.68, 0.055, 0.06)
	m.frame.addBox(0, baseY+0.015, 0, 0.64, 0.07, 0.42) // central pedestal cradle

	// Lower utility / oxygen-tank tray.
	m.frame.addBox(0, baseY+0.05, 0.34, 0.56, 0.025, 0.66)
	m.frame.addBox(-0.27, baseY+0.08, 0.34, 0.02, 0.05, 0.66)
	m.frame.addBox(0.27, baseY+0.08, 0.34, 0.02, 0.05, 0.66)
	m.frame.addBox(0, baseY+0.08, 0.66, 0.56, 0.05, 0.02)

	// Horizontal oxygen cylinder resting on lower tray with chrome regulator valve.
	oxyY := baseY + 0.135
	m.accent.addCylinder(mgnyVec3{-0.18, oxyY, 0.08}, mgnyVec3{-0.18, oxyY, 0.56}, 0.055, 0.055, 14, true, true)
	m.accent.addCylinder(mgnyVec3{-0.18, oxyY, 0.08}, mgnyVec3{-0.18, oxyY, 0.02}, 0.055, 0.022, 14, false, true)
	m.chrome.addCylinder(mgnyVec3{-0.18, oxyY, 0.02}, mgnyVec3{-0.18, oxyY, -0.04}, 0.016, 0.016, 10, true, true)
	m.chrome.addBox(-0.18, oxyY+0.02, -0.02, 0.05, 0.02, 0.02)

	// Hydraulic dual-column pedestal (outer painted housing + inner chrome piston).
	for _, zOff := range []float64{-0.22, 0.22} {
		m.frame.addCylinder(mgnyVec3{0, baseY + 0.04, zOff}, mgnyVec3{0, baseY + 0.34, zOff}, 0.072, 0.068, 16, true, true)
		m.chrome.addCylinder(mgnyVec3{0, baseY + 0.34, zOff}, mgnyVec3{0, deckY - 0.03, zOff}, 0.042, 0.042, 14, true, true)
	}
	// Hydraulic foot pump pedals on both sides.
	for _, side := range []float64{-1, 1} {
		m.chrome.addCylinder(mgnyVec3{side * 0.24, baseY + 0.02, -0.06}, mgnyVec3{side * 0.38, baseY + 0.02, -0.06}, 0.012, 0.012, 8, true, true)
		m.wheels.addBox(side*0.40, baseY+0.02, -0.06, 0.055, 0.018, 0.09)
		m.chrome.addCylinder(mgnyVec3{side * 0.24, baseY + 0.02, 0.08}, mgnyVec3{side * 0.38, baseY + 0.02, 0.08}, 0.012, 0.012, 8, true, true)
		m.wheels.addBox(side*0.40, baseY+0.02, 0.08, 0.055, 0.018, 0.09)
	}

	// Main tubular steel litter deck frame + corner bumper rollers.
	m.frame.addBox(0, deckY-0.025, 0, deckW, 0.05, deckL)
	for _, cx := range []float64{-deckW/2 - 0.015, deckW/2 + 0.015} {
		for _, cz := range []float64{-deckL/2 - 0.015, deckL/2 + 0.015} {
			m.wheels.addCylinder(mgnyVec3{cx, deckY - 0.045, cz}, mgnyVec3{cx, deckY - 0.005, cz}, 0.042, 0.042, 12, true, true)
		}
	}

	// Chrome push handles at head and foot ends.
	for _, zEnd := range []float64{-deckL / 2, deckL / 2} {
		dir := 1.0
		if zEnd < 0 {
			dir = -1.0
		}
		for _, xSide := range []float64{-0.26, 0.26} {
			m.chrome.addCylinder(mgnyVec3{xSide, deckY, zEnd}, mgnyVec3{xSide, deckY + 0.14, zEnd + dir*0.06}, 0.014, 0.014, 10, true, true)
		}
		m.chrome.addCylinder(mgnyVec3{-0.26, deckY + 0.14, zEnd + dir*0.06}, mgnyVec3{0.26, deckY + 0.14, zEnd + dir*0.06}, 0.015, 0.015, 10, true, true)
	}

	// Articulated foam mattress (lower flat section + inclined backrest) + pillow.
	mgnyAddArticulatedMattress(m.mattress, m.accent, deckW-0.05, deckL-0.08, 0.11, deckY, opts.Incline, true)

	// Folding chrome side safety guardrails.
	mgnyAddSideRails(m.chrome, m.frame, deckW/2+0.02, deckY, 1.32, opts.Rails)

	// Corner IV drip pole and hanging translucent saline bag.
	if opts.IV {
		mgnyAddIVStand(m.chrome, m.glass, m.accent, -deckW/2-0.02, -deckL/2+0.08, deckY-0.02, 1.15, 0, 0)
	}
}

// mgnyBuildAmbulance builds a collapsible X-frame paramedic ambulance cot with
// orange mattress, safety restraint straps, and telescoping lift handles.
func mgnyBuildAmbulance(m *mgnyMaterialSet, opts mgnyOptions, rng *mgnyRNG) {
	const (
		deckW    = 0.62
		deckL    = 1.96
		deckY    = 0.78
		baseY    = 0.17
		wheelRad = 0.075
	)

	// 4 caster wheels + 2 front loading guide wheels near head end.
	for _, pos := range [4][2]float64{{-0.24, -0.68}, {0.24, -0.68}, {-0.24, 0.68}, {0.24, 0.68}} {
		swivel := (rng.float64() - 0.5) * 0.35
		mgnyAddCasterWheel(m.chrome, m.wheels, pos[0], pos[1], wheelRad, 0.032, swivel)
	}

	// Lower aluminum wheelbase rails.
	for _, x := range []float64{-0.24, 0.24} {
		m.frame.addCylinder(mgnyVec3{x, baseY, -0.72}, mgnyVec3{x, baseY, 0.72}, 0.018, 0.018, 10, true, true)
	}
	m.frame.addCylinder(mgnyVec3{-0.24, baseY, -0.68}, mgnyVec3{0.24, baseY, -0.68}, 0.016, 0.016, 10, true, true)
	m.frame.addCylinder(mgnyVec3{-0.24, baseY, 0.68}, mgnyVec3{0.24, baseY, 0.68}, 0.016, 0.016, 10, true, true)

	// Collapsible X-frame scissor legs on left and right sides.
	for _, x := range []float64{-0.24, 0.24} {
		// Diagonal strut A (front-bottom to rear-top)
		m.frame.addCylinder(mgnyVec3{x, baseY, -0.62}, mgnyVec3{x, deckY - 0.04, 0.58}, 0.020, 0.020, 10, true, true)
		// Diagonal strut B (rear-bottom to front-top)
		m.frame.addCylinder(mgnyVec3{x, baseY, 0.62}, mgnyVec3{x, deckY - 0.04, -0.58}, 0.020, 0.020, 10, true, true)
	}
	// Central scissor pivot axle + pneumatic assist cylinder.
	midY := (baseY + deckY - 0.04) * 0.5
	m.chrome.addCylinder(mgnyVec3{-0.27, midY, 0}, mgnyVec3{0.27, midY, 0}, 0.016, 0.016, 10, true, true)
	m.accent.addCylinder(mgnyVec3{0, baseY + 0.02, 0.35}, mgnyVec3{0, midY + 0.08, -0.05}, 0.026, 0.022, 10, true, true)

	// Head-end ambulance loading wheels (under head frame).
	for _, x := range []float64{-0.20, 0.20} {
		m.wheels.addCylinder(mgnyVec3{x - 0.016, deckY - 0.12, -deckL/2 + 0.08}, mgnyVec3{x + 0.016, deckY - 0.12, -deckL/2 + 0.08}, 0.055, 0.055, 12, true, true)
		m.chrome.addCylinder(mgnyVec3{x, deckY - 0.04, -deckL/2 + 0.08}, mgnyVec3{x, deckY - 0.12, -deckL/2 + 0.08}, 0.012, 0.012, 8, true, true)
	}

	// Tubular aluminum upper cot perimeter frame + telescoping pull handles.
	for _, x := range []float64{-deckW / 2, deckW / 2} {
		m.frame.addCylinder(mgnyVec3{x, deckY - 0.02, -deckL / 2}, mgnyVec3{x, deckY - 0.02, deckL / 2}, 0.020, 0.020, 10, true, true)
	}
	for _, z := range []float64{-deckL / 2, -0.35, 0.25, deckL / 2} {
		m.frame.addCylinder(mgnyVec3{-deckW / 2, deckY - 0.02, z}, mgnyVec3{deckW / 2, deckY - 0.02, z}, 0.018, 0.018, 10, true, true)
	}
	m.frame.addBox(0, deckY-0.02, 0, deckW-0.04, 0.024, deckL-0.08)

	// Foot-end lift handles with orange grip sleeves.
	for _, x := range []float64{-0.22, 0.22} {
		m.chrome.addCylinder(mgnyVec3{x, deckY - 0.02, deckL / 2}, mgnyVec3{x, deckY - 0.02, deckL/2 + 0.16}, 0.014, 0.014, 10, true, true)
		m.accent.addCylinder(mgnyVec3{x, deckY - 0.02, deckL/2 + 0.06}, mgnyVec3{x, deckY - 0.02, deckL/2 + 0.17}, 0.018, 0.018, 10, true, true)
	}

	// Articulated paramedic mattress pad.
	mgnyAddArticulatedMattress(m.mattress, m.accent, deckW-0.04, deckL-0.08, 0.09, deckY, opts.Incline, false)

	// Three patient safety restraint straps with chrome center buckles.
	strapZs := []float64{0.05, 0.38, 0.68}
	for _, sz := range strapZs {
		m.accent.addBox(0, deckY+0.096, sz, deckW-0.01, 0.012, 0.052)
		m.accent.addBox(-deckW/2+0.005, deckY+0.04, sz, 0.014, 0.11, 0.052)
		m.accent.addBox(deckW/2-0.005, deckY+0.04, sz, 0.014, 0.11, 0.052)
		m.chrome.addBox(0, deckY+0.104, sz, 0.065, 0.014, 0.058)
	}

	// Folding compact ambulance side rails.
	mgnyAddSideRails(m.chrome, m.frame, deckW/2+0.018, deckY, 1.05, opts.Rails)

	// Optional clip-on IV pole.
	if opts.IV {
		mgnyAddIVStand(m.chrome, m.glass, m.accent, deckW/2+0.018, -deckL/2+0.12, deckY-0.02, 1.08, 0, 0)
	}
}

// mgnyBuildICU builds a modern electric hospital ward bed with molded headboard
// and footboard, split guardrails, twin lift columns, and vitals monitor arm.
func mgnyBuildICU(m *mgnyMaterialSet, opts mgnyOptions, rng *mgnyRNG) {
	const (
		deckW    = 0.94
		deckL    = 2.16
		deckY    = 0.72
		baseY    = 0.19
		wheelRad = 0.075
	)

	// 4 twin-wheel medical casters.
	for _, pos := range [4][2]float64{{-0.38, -0.84}, {0.38, -0.84}, {-0.38, 0.84}, {0.38, 0.84}} {
		swivel := (rng.float64() - 0.5) * 0.30
		mgnyAddCasterWheel(m.chrome, m.wheels, pos[0], pos[1], wheelRad, 0.044, swivel)
	}

	// Shrouded electric base frame + central brake bar.
	m.frame.addRoundedSlab(0, baseY+0.04, 0, 0.84, 0.09, 1.76, 0.02)
	m.accent.addCylinder(mgnyVec3{-0.42, baseY + 0.01, 0.88}, mgnyVec3{0.42, baseY + 0.01, 0.88}, 0.014, 0.014, 8, true, true)

	// Twin motorized telescoping lift columns.
	for _, z := range []float64{-0.42, 0.42} {
		m.frame.addBox(0, baseY+0.20, z, 0.24, 0.26, 0.20)
		m.chrome.addBox(0, baseY+0.40, z, 0.18, 0.22, 0.15)
	}

	// Main electric bed deck.
	m.frame.addRoundedSlab(0, deckY-0.03, 0, deckW, 0.065, deckL, 0.015)

	// Molded headboard (at -Z) and footboard (at +Z) with dark accent trim panels.
	m.frame.addRoundedSlab(0, deckY+0.24, -deckL/2+0.03, deckW+0.02, 0.52, 0.055, 0.016)
	m.accent.addBox(0, deckY+0.28, -deckL/2+0.005, deckW-0.14, 0.24, 0.02)
	m.frame.addRoundedSlab(0, deckY+0.19, deckL/2-0.03, deckW+0.02, 0.42, 0.055, 0.016)
	m.accent.addBox(0, deckY+0.22, deckL/2-0.005, deckW-0.16, 0.18, 0.02)

	// Thick articulated ICU mattress + pillow.
	mgnyAddArticulatedMattress(m.mattress, m.accent, deckW-0.08, deckL-0.16, 0.15, deckY, opts.Incline, true)

	// Segmented split side guardrails (head pair + foot pair).
	for _, side := range []float64{-1, 1} {
		xRail := side * (deckW/2 + 0.022)
		for _, segZ := range []float64{-0.48, 0.34} {
			if opts.Rails {
				m.frame.addRoundedSlab(xRail, deckY+0.22, segZ, 0.032, 0.26, 0.66, 0.008)
				m.chrome.addCylinder(mgnyVec3{xRail, deckY + 0.36, segZ - 0.30}, mgnyVec3{xRail, deckY + 0.36, segZ + 0.30}, 0.013, 0.013, 8, true, true)
				m.chrome.addCylinder(mgnyVec3{xRail, deckY + 0.01, segZ - 0.22}, mgnyVec3{xRail, deckY + 0.11, segZ - 0.22}, 0.012, 0.012, 8, true, true)
				m.chrome.addCylinder(mgnyVec3{xRail, deckY + 0.01, segZ + 0.22}, mgnyVec3{xRail, deckY + 0.11, segZ + 0.22}, 0.012, 0.012, 8, true, true)
			} else {
				// Folded down flush with the lower deck edge.
				m.frame.addRoundedSlab(xRail, deckY-0.14, segZ, 0.030, 0.20, 0.66, 0.008)
			}
		}
	}

	// Articulated vitals monitor arm mounted near head-right corner.
	armBase := mgnyVec3{deckW/2 + 0.02, deckY + 0.04, -deckL/2 + 0.26}
	armElbow := mgnyVec3{deckW/2 + 0.18, deckY + 0.42, -deckL/2 + 0.26}
	armHead := mgnyVec3{deckW/2 + 0.24, deckY + 0.56, -deckL/2 + 0.16}
	m.chrome.addCylinder(armBase, armElbow, 0.018, 0.016, 10, true, true)
	m.chrome.addCylinder(armElbow, armHead, 0.015, 0.014, 10, true, true)
	// Monitor housing + glowing vitals display face.
	m.accent.addOrientedBox(
		mgnyVec3{armHead.x + 0.02, armHead.y + 0.08, armHead.z},
		mgnyVec3{0.85, 0, 0.52},
		mgnyVec3{0, 1, 0},
		mgnyVec3{-0.52, 0, 0.85},
		0.055, 0.24, 0.30,
	)
	m.glass.addOrientedBox(
		mgnyVec3{armHead.x - 0.01, armHead.y + 0.08, armHead.z + 0.01},
		mgnyVec3{0.85, 0, 0.52},
		mgnyVec3{0, 1, 0},
		mgnyVec3{-0.52, 0, 0.85},
		0.012, 0.19, 0.25,
	)

	// Optional corner IV drip pole.
	if opts.IV {
		mgnyAddIVStand(m.chrome, m.glass, m.accent, -deckW/2-0.02, -deckL/2+0.12, deckY-0.02, 1.24, 0, 0)
	}
}

// mgnyBuildMorgue builds a stainless-steel forensic autopsy/morgue rolling
// table with raised drain rim, recessed perforated tray slats, and drain outlet.
func mgnyBuildMorgue(m *mgnyMaterialSet, opts mgnyOptions, rng *mgnyRNG) {
	const (
		deckW    = 0.80
		deckL    = 2.10
		deckY    = 0.86
		wheelRad = 0.075
	)

	// 4 heavy industrial locking casters.
	legCoords := [4][2]float64{
		{-0.33, -0.84},
		{0.33, -0.84},
		{-0.33, 0.84},
		{0.33, 0.84},
	}
	for _, pos := range legCoords {
		swivel := (rng.float64() - 0.5) * 0.25
		mgnyAddCasterWheel(m.chrome, m.wheels, pos[0], pos[1], wheelRad, 0.038, swivel)
		// Tubular stainless leg column.
		m.frame.addCylinder(mgnyVec3{pos[0], wheelRad*2 + 0.02, pos[1]}, mgnyVec3{pos[0], deckY - 0.04, pos[1]}, 0.024, 0.024, 12, true, true)
	}

	// Lower H-brace stretcher frame.
	braceY := 0.28
	m.frame.addCylinder(mgnyVec3{-0.33, braceY, -0.84}, mgnyVec3{-0.33, braceY, 0.84}, 0.018, 0.018, 10, true, true)
	m.frame.addCylinder(mgnyVec3{0.33, braceY, -0.84}, mgnyVec3{0.33, braceY, 0.84}, 0.018, 0.018, 10, true, true)
	m.frame.addCylinder(mgnyVec3{-0.33, braceY, 0}, mgnyVec3{0.33, braceY, 0}, 0.018, 0.018, 10, true, true)

	// Main stainless steel table basin + raised perimeter drain rim walls.
	m.frame.addBox(0, deckY-0.02, 0, deckW, 0.04, deckL)
	rimH := 0.055
	rimT := 0.036
	m.chrome.addBox(-deckW/2+rimT/2, deckY+rimH/2, 0, rimT, rimH, deckL)
	m.chrome.addBox(deckW/2-rimT/2, deckY+rimH/2, 0, rimT, rimH, deckL)
	m.chrome.addBox(0, deckY+rimH/2, -deckL/2+rimT/2, deckW, rimH, rimT)
	m.chrome.addBox(0, deckY+rimH/2, deckL/2-rimT/2, deckW, rimH, rimT)

	// Recessed perforated drainage tray panels (slatted stainless ribs over drain basin).
	const numSlats = 9
	slatSpan := deckL - 0.36
	for i := 0; i < numSlats; i++ {
		t := float64(i) / float64(numSlats-1)
		z := -deckL/2 + 0.16 + t*slatSpan
		m.mattress.addBox(0, deckY+0.016, z, deckW-0.12, 0.016, 0.12)
	}

	// Foot-end circular drain funnel & underside collection pipe/pail.
	drainZ := deckL/2 - 0.14
	m.accent.addCylinder(mgnyVec3{0, deckY - 0.04, drainZ}, mgnyVec3{0, deckY + 0.008, drainZ}, 0.055, 0.065, 14, true, true)
	m.chrome.addCylinder(mgnyVec3{0, deckY - 0.28, drainZ}, mgnyVec3{0, deckY - 0.04, drainZ}, 0.022, 0.026, 10, true, true)
	m.accent.addCylinder(mgnyVec3{0, braceY + 0.02, drainZ}, mgnyVec3{0, braceY + 0.24, drainZ}, 0.11, 0.13, 14, true, true)

	// Optional contoured forensic headrest block (tilts slightly with -incline).
	headRad := opts.Incline * math.Pi / 180.0
	headTilt := math.Sin(headRad) * 0.08
	m.accent.addOrientedBox(
		mgnyVec3{0, deckY + 0.065 + headTilt*0.5, -deckL/2 + 0.22},
		mgnyVec3{1, 0, 0},
		mgnyVec3{0, math.Cos(headRad * 0.4), math.Sin(headRad * 0.4)},
		mgnyVec3{0, -math.Sin(headRad * 0.4), math.Cos(headRad * 0.4)},
		0.24, 0.08, 0.18,
	)

	// Optional low stainless retainer rails.
	if opts.Rails {
		mgnyAddSideRails(m.chrome, m.frame, deckW/2+0.015, deckY+0.02, 1.38, true)
	}

	// Optional stainless instrument/IV pole.
	if opts.IV {
		mgnyAddIVStand(m.chrome, m.glass, m.accent, -deckW/2-0.018, -deckL/2+0.10, deckY, 1.12, 0, 0)
	}
}

// mgnyBuildAbandoned builds a weathered horror-hospital gurney with rusty
// frame, rumpled draped sheet, slightly bent rails, and tilted IV stand.
func mgnyBuildAbandoned(m *mgnyMaterialSet, opts mgnyOptions, rng *mgnyRNG) {
	const (
		deckW    = 0.74
		deckL    = 1.98
		deckY    = 0.78
		baseY    = 0.22
		wheelRad = 0.08
	)

	// 4 worn casters with erratic seeded swivel angles.
	for _, pos := range [4][2]float64{{-0.30, -0.76}, {0.30, -0.76}, {-0.30, 0.76}, {0.30, 0.76}} {
		swivel := rng.float64() * math.Pi * 2
		mgnyAddCasterWheel(m.chrome, m.wheels, pos[0], pos[1], wheelRad, 0.034, swivel)
	}

	// Rusty tubular 4-leg frame and lower slat tray.
	for _, pos := range [4][2]float64{{-0.30, -0.76}, {0.30, -0.76}, {-0.30, 0.76}, {0.30, 0.76}} {
		m.frame.addCylinder(mgnyVec3{pos[0], wheelRad*2 + 0.02, pos[1]}, mgnyVec3{pos[0], deckY - 0.02, pos[1]}, 0.020, 0.020, 10, true, true)
	}
	m.frame.addBox(0, baseY+0.05, 0, 0.62, 0.028, 1.54)
	m.frame.addBox(0, deckY-0.025, 0, deckW, 0.045, deckL)

	// Tipped canister on lower shelf.
	m.chrome.addCylinder(mgnyVec3{-0.12, baseY + 0.11, 0.22}, mgnyVec3{0.18, baseY + 0.11, 0.34}, 0.045, 0.045, 10, true, true)

	// Worn articulated mattress.
	mgnyAddArticulatedMattress(m.mattress, m.accent, deckW-0.06, deckL-0.08, 0.10, deckY, opts.Incline, false)

	// Procedurally rumpled & draped stained cloth sheet over the mattress.
	mgnyAddRumpledSheet(m.accent, deckW+0.12, deckL-0.28, deckY+0.115, rng)

	// Asymmetric weathered side rails (one slightly sagging).
	if opts.Rails {
		mgnyAddSideRails(m.chrome, m.frame, deckW/2+0.02, deckY, 1.24, true)
	} else {
		mgnyAddSideRails(m.chrome, m.frame, deckW/2+0.02, deckY, 1.24, false)
	}

	// Noticeably tilted corner IV stand with drooping bag.
	if opts.IV {
		tiltX := 0.11 + (rng.float64()-0.5)*0.04
		tiltZ := -0.09 + (rng.float64()-0.5)*0.04
		mgnyAddIVStand(m.chrome, m.glass, m.accent, -deckW/2-0.02, -deckL/2+0.12, deckY-0.02, 1.12, tiltX, tiltZ)
	}
}

// mgnyBuildSciFi builds a futuristic sleek white-and-cyan med-bay biobed with
// cantilevered plinth, contoured cushion, and hovering holographic scanner arch.
func mgnyBuildSciFi(m *mgnyMaterialSet, opts mgnyOptions, _ *mgnyRNG) {
	const (
		deckW = 0.92
		deckL = 2.18
		deckY = 0.78
	)

	// Grounded stabilized plinth base with glowing cyan trim strips.
	m.wheels.addRoundedSlab(0, 0.045, 0.05, 0.78, 0.09, 1.56, 0.025)
	m.glass.addBox(0, 0.095, 0.05, 0.72, 0.016, 1.48)

	// Swept cantilevered pedestal column.
	m.frame.addOrientedBox(
		mgnyVec3{0, 0.40, 0.16},
		mgnyVec3{1, 0, 0},
		mgnyVec3{0, 0.96, -0.28},
		mgnyVec3{0, 0.28, 0.96},
		0.46, 0.66, 0.56,
	)
	// Accent side fins on pedestal.
	for _, side := range []float64{-1, 1} {
		m.accent.addBox(side*0.25, 0.40, 0.16, 0.03, 0.54, 0.36)
	}

	// Sleek contoured pearl-white biobed chassis + chamfered side sensor pods.
	m.frame.addRoundedSlab(0, deckY-0.04, 0, deckW, 0.11, deckL, 0.035)
	for _, side := range []float64{-1, 1} {
		m.chrome.addRoundedSlab(side*(deckW/2+0.03), deckY-0.03, 0, 0.07, 0.06, deckL-0.42, 0.015)
		m.glass.addBox(side*(deckW/2+0.068), deckY-0.03, 0, 0.010, 0.018, deckL-0.56)
	}

	// Ergonomic dark biobed cushion + cranial cradle.
	mgnyAddArticulatedMattress(m.mattress, m.accent, deckW-0.14, deckL-0.20, 0.095, deckY+0.01, opts.Incline, true)

	// Sleek composite/energy side containment rails.
	if opts.Rails {
		for _, side := range []float64{-1, 1} {
			rx := side * (deckW/2 + 0.01)
			m.chrome.addCylinder(mgnyVec3{rx, deckY + 0.22, -0.64}, mgnyVec3{rx, deckY + 0.22, 0.64}, 0.014, 0.014, 10, true, true)
			m.glass.addBox(rx, deckY+0.12, 0, 0.010, 0.16, 1.18)
			for _, sz := range []float64{-0.60, 0.0, 0.60} {
				m.frame.addBox(rx, deckY+0.11, sz, 0.032, 0.22, 0.05)
			}
		}
	}

	// Hovering holographic diagnostic scanner arch spanning over the torso.
	archCenter := mgnyVec3{0, deckY + 0.04, -0.18}
	archRadius := deckW/2 + 0.14
	m.frame.addArchTube(archCenter, archRadius, 0.08*math.Pi, 0.92*math.Pi, 0.036, 18, 10)
	m.chrome.addArchTube(mgnyVec3{0, deckY + 0.04, -0.13}, archRadius-0.025, 0.10*math.Pi, 0.90*math.Pi, 0.016, 16, 8)
	// Translucent glowing holographic scan fan inside the arch.
	mgnyAddHoloScanFan(m.glass, archCenter, archRadius-0.045, 0.14*math.Pi, 0.86*math.Pi, 14)

	// Side diagnostic console wing.
	m.frame.addOrientedBox(
		mgnyVec3{deckW/2 + 0.18, deckY + 0.22, -0.68},
		mgnyVec3{0.82, 0, 0.57},
		mgnyVec3{0, 1, 0},
		mgnyVec3{-0.57, 0, 0.82},
		0.035, 0.20, 0.28,
	)
	m.glass.addOrientedBox(
		mgnyVec3{deckW/2 + 0.16, deckY + 0.22, -0.67},
		mgnyVec3{0.82, 0, 0.57},
		mgnyVec3{0, 1, 0},
		mgnyVec3{-0.57, 0, 0.82},
		0.012, 0.16, 0.24,
	)

	// Optional sci-fi nano-infusion IV pylon.
	if opts.IV {
		mgnyAddIVStand(m.chrome, m.glass, m.accent, -deckW/2-0.04, -deckL/2+0.18, deckY-0.02, 1.18, 0, 0)
	}
}

// ============================================================================
// Shared Component Builders
// ============================================================================

// mgnyAddCasterWheel builds a swivel caster grounded at y = 0 with fork yoke,
// rubber wheel, axle, and locking brake pedal.
func mgnyAddCasterWheel(chrome, wheel *mgnySubmesh, x, z, radius, width, swivel float64) {
	ca, sa := math.Cos(swivel), math.Sin(swivel)
	trail := radius * 0.32
	wx := x + sa*trail
	wz := z + ca*trail
	wy := radius

	// Wheel cylinder axis is perpendicular to rolling direction (ca, 0, -sa).
	ax := ca * (width * 0.5)
	az := -sa * (width * 0.5)
	p0 := mgnyVec3{wx - ax, wy, wz - az}
	p1 := mgnyVec3{wx + ax, wy, wz + az}
	wheel.addCylinder(p0, p1, radius, radius, 14, true, true)

	// Hub cap & axle bolt.
	chrome.addCylinder(
		mgnyVec3{wx - ax*1.25, wy, wz - az*1.25},
		mgnyVec3{wx + ax*1.25, wy, wz + az*1.25},
		radius*0.36, radius*0.36, 10, true, true,
	)

	// Mounting plate & swivel stem.
	topY := radius*2 + 0.035
	chrome.addCylinder(mgnyVec3{x, topY - 0.025, z}, mgnyVec3{x, topY, z}, 0.034, 0.034, 10, true, true)

	// Fork yoke arms connecting stem to axle ends.
	for _, side := range []float64{-1, 1} {
		fx := x + side*ca*(width*0.62)
		fz := z - side*sa*(width*0.62)
		axEnd := mgnyVec3{wx + side*ax*1.2, wy, wz + side*az*1.2}
		chrome.addCylinder(mgnyVec3{fx, topY - 0.02, fz}, axEnd, 0.008, 0.008, 6, true, true)
	}

	// Locking foot brake tab extending opposite the swivel trail.
	bx := x - sa*(radius*0.95)
	bz := z - ca*(radius*0.95)
	wheel.addBox(bx, topY-0.03, bz, 0.032, 0.012, 0.048)
}

// mgnyAddArticulatedMattress adds a lower flat mattress segment and an upper
// backrest segment hinged at z = -length*0.12 and tilted by inclineDeg.
func mgnyAddArticulatedMattress(mattress, pillowMat *mgnySubmesh, w, l, thick, deckY, inclineDeg float64, withPillow bool) {
	hingeZ := -l * 0.12
	lowerLen := l/2 - hingeZ
	upperLen := l/2 + hingeZ

	// Lower flat leg section.
	lowerCenterZ := hingeZ + lowerLen*0.5
	mattress.addRoundedSlab(0, deckY+thick*0.5, lowerCenterZ, w, thick, lowerLen-0.015, 0.022)

	// Upper backrest section tilted around hinge line (X-axis at z=hingeZ, y=deckY).
	rad := inclineDeg * math.Pi / 180.0
	c, s := math.Cos(rad), math.Sin(rad)
	// Local axes for backrest:
	// uz points toward head (-Z rotated upward toward +Y), uy points normal to backrest (+Y tilted toward +Z).
	ux := mgnyVec3{1, 0, 0}
	uy := mgnyVec3{0, c, s}
	uz := mgnyVec3{0, s, -c}

	backCenter := mgnyVec3{
		x: 0,
		y: deckY + uz.y*(upperLen*0.5) + uy.y*(thick*0.5),
		z: hingeZ + uz.z*(upperLen*0.5) + uy.z*(thick*0.5),
	}
	mattress.addOrientedBox(backCenter, ux, uy, uz, w, thick, upperLen-0.015)

	// Optional contoured hospital pillow resting on top of the backrest.
	if withPillow {
		pDist := upperLen - 0.20
		pCenter := mgnyVec3{
			x: 0,
			y: deckY + uz.y*pDist + uy.y*(thick+0.042),
			z: hingeZ + uz.z*pDist + uy.z*(thick+0.042),
		}
		pillowMat.addOrientedBox(pCenter, ux, uy, uz, w*0.66, 0.075, 0.28)
	}
}

// mgnyAddSideRails adds left and right folding chrome side guardrails.
func mgnyAddSideRails(chrome, frame *mgnySubmesh, halfW, deckY, railLen float64, raised bool) {
	for _, side := range []float64{-1, 1} {
		rx := side * halfW
		if raised {
			topY := deckY + 0.34
			midY := deckY + 0.20
			chrome.addCylinder(mgnyVec3{rx, topY, -railLen / 2}, mgnyVec3{rx, topY, railLen / 2}, 0.014, 0.014, 10, true, true)
			chrome.addCylinder(mgnyVec3{rx, midY, -railLen / 2}, mgnyVec3{rx, midY, railLen / 2}, 0.011, 0.011, 8, true, true)
			const posts = 4
			for i := 0; i < posts; i++ {
				t := float64(i) / float64(posts-1)
				pz := -railLen/2 + t*railLen
				chrome.addCylinder(mgnyVec3{rx, deckY - 0.01, pz}, mgnyVec3{rx, topY, pz}, 0.011, 0.011, 8, true, true)
				frame.addBox(rx-side*0.012, deckY-0.02, pz, 0.028, 0.032, 0.032)
			}
		} else {
			// Folded down neatly beside the deck frame.
			botY := deckY - 0.16
			chrome.addCylinder(mgnyVec3{rx, botY, -railLen / 2}, mgnyVec3{rx, botY, railLen / 2}, 0.013, 0.013, 8, true, true)
			chrome.addCylinder(mgnyVec3{rx, deckY - 0.05, -railLen / 2}, mgnyVec3{rx, deckY - 0.05, railLen / 2}, 0.011, 0.011, 8, true, true)
			for _, pz := range []float64{-railLen / 2, 0, railLen / 2} {
				chrome.addCylinder(mgnyVec3{rx, botY, pz}, mgnyVec3{rx, deckY - 0.02, pz}, 0.010, 0.010, 8, true, true)
			}
		}
	}
}

// mgnyAddIVStand adds a corner stainless IV drip pole with top hooks, translucent
// hanging saline bag, drip chamber, and flexible IV tubing.
func mgnyAddIVStand(chrome, glass, accent *mgnySubmesh, baseX, baseZ, baseY, height, tiltX, tiltZ float64) {
	// Mounting socket clamp.
	chrome.addCylinder(mgnyVec3{baseX, baseY - 0.04, baseZ}, mgnyVec3{baseX, baseY + 0.04, baseZ}, 0.022, 0.022, 10, true, true)

	// Telescoping pole (lower thicker sleeve + upper stainless rod).
	mid := mgnyVec3{
		x: baseX + tiltX*height*0.45,
		y: baseY + height*0.45,
		z: baseZ + tiltZ*height*0.45,
	}
	top := mgnyVec3{
		x: baseX + tiltX*height,
		y: baseY + height,
		z: baseZ + tiltZ*height,
	}
	chrome.addCylinder(mgnyVec3{baseX, baseY, baseZ}, mid, 0.014, 0.014, 10, true, true)
	chrome.addCylinder(mid, top, 0.010, 0.010, 10, true, true)

	// Top dual T-bar hooks.
	hookLeft := mgnyVec3{top.x - 0.11, top.y - 0.01, top.z}
	hookRight := mgnyVec3{top.x + 0.11, top.y - 0.01, top.z}
	chrome.addCylinder(hookLeft, hookRight, 0.007, 0.007, 8, true, true)
	chrome.addCylinder(hookLeft, mgnyVec3{hookLeft.x, hookLeft.y + 0.04, hookLeft.z}, 0.006, 0.006, 6, true, true)
	chrome.addCylinder(hookRight, mgnyVec3{hookRight.x, hookRight.y + 0.04, hookRight.z}, 0.006, 0.006, 6, true, true)

	// Hanging translucent saline bag on the inward hook.
	bagX := top.x + 0.09
	if baseX > 0 {
		bagX = top.x - 0.09
	}
	bagTopY := top.y - 0.04
	glass.addRoundedSlab(bagX, bagTopY-0.11, top.z, 0.105, 0.18, 0.044, 0.014)
	// Bag neck port & drip chamber.
	accent.addCylinder(mgnyVec3{bagX, bagTopY - 0.24, top.z}, mgnyVec3{bagX, bagTopY - 0.20, top.z}, 0.010, 0.012, 8, true, true)
	glass.addCylinder(mgnyVec3{bagX, bagTopY - 0.30, top.z}, mgnyVec3{bagX, bagTopY - 0.24, top.z}, 0.012, 0.012, 8, true, true)

	// Hanging flexible IV line curving down toward deck.
	p0 := mgnyVec3{bagX, bagTopY - 0.30, top.z}
	p1 := mgnyVec3{bagX * 0.85, baseY + 0.46, top.z + 0.08}
	p2 := mgnyVec3{bagX * 0.65, baseY + 0.22, top.z + 0.20}
	glass.addCylinder(p0, p1, 0.004, 0.004, 6, true, true)
	glass.addCylinder(p1, p2, 0.004, 0.004, 6, true, true)
}

// mgnyAddRumpledSheet builds a double-sided wrinkled cloth grid draped over the
// abandoned gurney mattress.
func mgnyAddRumpledSheet(m *mgnySubmesh, w, l, topY float64, rng *mgnyRNG) {
	const (
		nx = 14
		nz = 20
	)
	phaseA := rng.float64() * math.Pi * 2
	phaseB := rng.float64() * math.Pi * 2

	grid := make([][]mgnyVec3, nz+1)
	for iz := 0; iz <= nz; iz++ {
		grid[iz] = make([]mgnyVec3, nx+1)
		vz := float64(iz)/float64(nz) - 0.5
		z := vz * l
		for ix := 0; ix <= nx; ix++ {
			vx := float64(ix)/float64(nx) - 0.5
			x := vx * w
			// Drape edges downward past mattress sides.
			edge := math.Abs(vx) * 2.0
			drop := 0.0
			if edge > 0.72 {
				d := (edge - 0.72) / 0.28
				drop = d * d * 0.22
			}
			ripple := 0.016*math.Sin(x*13.0+z*5.5+phaseA) + 0.011*math.Cos(z*9.0-x*7.0+phaseB)
			y := topY + ripple - drop
			grid[iz][ix] = mgnyVec3{x, y, z}
		}
	}

	for iz := 0; iz < nz; iz++ {
		for ix := 0; ix < nx; ix++ {
			p00 := grid[iz][ix]
			p10 := grid[iz][ix+1]
			p11 := grid[iz+1][ix+1]
			p01 := grid[iz+1][ix]
			e1 := mgnySub(p10, p00)
			e2 := mgnySub(p01, p00)
			n := mgnyUnit(mgnyCross(e2, e1))
			u0 := float64(ix) / float64(nx)
			u1 := float64(ix+1) / float64(nx)
			v0 := float64(iz) / float64(nz)
			v1 := float64(iz+1) / float64(nz)
			// Top face
			m.addQuad(p00, p01, p11, p10, n, u0, v0, u1, v1)
			// Underside face so draped overhang is solid from below
			nInv := mgnyScale(n, -1)
			m.addQuad(p00, p10, p11, p01, nInv, u0, v0, u1, v1)
		}
	}
}

// mgnyAddHoloScanFan adds a translucent holographic diagnostic light sheet inside
// the sci-fi scanner arch.
func mgnyAddHoloScanFan(m *mgnySubmesh, center mgnyVec3, radius, startAng, endAng float64, segs int) {
	innerR := radius * 0.52
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAng + (endAng-startAng)*t0
		a1 := startAng + (endAng-startAng)*t1

		o0 := mgnyVec3{center.x + math.Cos(a0)*radius, center.y + math.Sin(a0)*radius, center.z}
		o1 := mgnyVec3{center.x + math.Cos(a1)*radius, center.y + math.Sin(a1)*radius, center.z}
		i0 := mgnyVec3{center.x + math.Cos(a0)*innerR, center.y + math.Sin(a0)*innerR, center.z}
		i1 := mgnyVec3{center.x + math.Cos(a1)*innerR, center.y + math.Sin(a1)*innerR, center.z}

		m.addQuad(i0, o0, o1, i1, mgnyVec3{0, 0, 1}, t0, 0, t1, 1)
	}
}

// ============================================================================
// Procedural Mesh & Math Primitives (mgny*)
// ============================================================================

type mgnyVec3 struct {
	x, y, z float64
}

func mgnyAdd(a, b mgnyVec3) mgnyVec3           { return mgnyVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mgnySub(a, b mgnyVec3) mgnyVec3           { return mgnyVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mgnyScale(a mgnyVec3, s float64) mgnyVec3 { return mgnyVec3{a.x * s, a.y * s, a.z * s} }

func mgnyCross(a, b mgnyVec3) mgnyVec3 {
	return mgnyVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mgnyNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgnyUnit(a mgnyVec3) mgnyVec3 {
	nx, ny, nz := mgnyNormalize3(a.x, a.y, a.z)
	return mgnyVec3{nx, ny, nz}
}

func mgnyOrthoBasis(axis mgnyVec3) (mgnyVec3, mgnyVec3, mgnyVec3) {
	w := mgnyUnit(axis)
	ref := mgnyVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mgnyVec3{1, 0, 0}
	}
	u := mgnyUnit(mgnyCross(ref, w))
	v := mgnyUnit(mgnyCross(w, u))
	return u, v, w
}

type mgnySubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgnySubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgnyNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgnySubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgnySubmesh) addQuad(a, b, c, d, n mgnyVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mgnySubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(mgnyVec3{cx, cy, cz}, mgnyVec3{1, 0, 0}, mgnyVec3{0, 1, 0}, mgnyVec3{0, 0, 1}, sx, sy, sz)
}

func (m *mgnySubmesh) addOrientedBox(center, ux, uy, uz mgnyVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	ux = mgnyUnit(ux)
	uy = mgnyUnit(uy)
	uz = mgnyUnit(uz)
	hx := mgnyScale(ux, sx*0.5)
	hy := mgnyScale(uy, sy*0.5)
	hz := mgnyScale(uz, sz*0.5)

	pt := func(ax, ay, az float64) mgnyVec3 {
		return mgnyAdd(center, mgnyAdd(mgnyScale(hx, ax), mgnyAdd(mgnyScale(hy, ay), mgnyScale(hz, az))))
	}

	// +Z face
	m.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz, 0, 0, 1, 1)
	// -Z face
	m.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mgnyScale(uz, -1), 0, 0, 1, 1)
	// +X face
	m.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux, 0, 0, 1, 1)
	// -X face
	m.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mgnyScale(ux, -1), 0, 0, 1, 1)
	// +Y face
	m.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy, 0, 0, 1, 1)
	// -Y face
	m.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mgnyScale(uy, -1), 0, 0, 1, 1)
}

// addRoundedSlab creates a chamfered slab with beveled top and bottom edges.
func (m *mgnySubmesh) addRoundedSlab(cx, cy, cz, sx, sy, sz, bevel float64) {
	if bevel <= 0 || bevel*2.4 >= sx || bevel*2.4 >= sy || bevel*2.4 >= sz {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	// Core body + slightly inset top and bottom caps for crisp chamfer silhouette.
	m.addBox(cx, cy, cz, sx, sy-bevel*2, sz)
	m.addBox(cx, cy, cz, sx-bevel*2, sy, sz-bevel*2)
	m.addBox(cx, cy, cz, sx-bevel, sy-bevel, sz-bevel)
}

func (m *mgnySubmesh) addCylinder(p0, p1 mgnyVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mgnySub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 {
		return
	}
	u, v, w := mgnyOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mgnyAdd(mgnyScale(u, ca), mgnyScale(v, sa))
		n := mgnyUnit(mgnyAdd(radial, mgnyScale(w, slope)))

		v0 := mgnyAdd(p0, mgnyScale(radial, r0))
		v1 := mgnyAdd(p1, mgnyScale(radial, r1))
		ring0[i] = m.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mgnyScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mgnyAdd(p0, mgnyAdd(mgnyScale(u, ca*r0), mgnyScale(v, sa*r0)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mgnyAdd(p1, mgnyAdd(mgnyScale(u, ca*r1), mgnyScale(v, sa*r1)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

// addArchTube sweeps a tubular arc in the XY plane centered at center.
func (m *mgnySubmesh) addArchTube(center mgnyVec3, radius, startAng, endAng, tubeRadius float64, arcSegs, radialSegs int) {
	if arcSegs < 2 {
		arcSegs = 2
	}
	for i := 0; i < arcSegs; i++ {
		t0 := float64(i) / float64(arcSegs)
		t1 := float64(i+1) / float64(arcSegs)
		a0 := startAng + (endAng-startAng)*t0
		a1 := startAng + (endAng-startAng)*t1
		p0 := mgnyVec3{center.x + math.Cos(a0)*radius, center.y + math.Sin(a0)*radius, center.z}
		p1 := mgnyVec3{center.x + math.Cos(a1)*radius, center.y + math.Sin(a1)*radius, center.z}
		m.addCylinder(p0, p1, tubeRadius, tubeRadius, radialSegs, i == 0, i == arcSegs-1)
	}
}

// mgnyRNG is a deterministic xorshift64* generator for reproducible prop variation.
type mgnyRNG struct {
	state uint64
}

func mgnyNewRNG(seed int64) *mgnyRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mgnyRNG{state: s}
}

func (r *mgnyRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mgnyRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func mgnyCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mgnyWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgurney-*.tmp")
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
