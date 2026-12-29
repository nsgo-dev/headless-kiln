package meshat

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

const (
	matmPresetBank    = "bank"
	matmPresetStore   = "store"
	matmPresetWalkup  = "walkup"
	matmPresetCyber   = "cyber"
	matmPresetHeist   = "heist"
	matmPresetDriveup = "driveup"

	matmColorNavy   = "navy"
	matmColorSilver = "silver"
	matmColorBlack  = "black"
	matmColorGreen  = "green"
	matmColorCyber  = "cyber"

	matmDefaultPreset = matmPresetBank
	matmDefaultScale  = 1.0
	matmDefaultLit    = true
	matmDefaultSeed   = int64(1)
)

var MeshatmCommand = &clikit.Command{
	Name:    "meshatm",
	Summary: "Generate procedural urban bank ATM, store kiosk, walk-up bay, drive-up pedestal, heist-damaged ATM, cyberpunk credit terminal, bank lobby kiosk, wall-mount cash dispenser, and neon crypto terminal GLBs",
	Define:  matmDefine,
}

type matmOptions struct {
	Preset string
	Scale  float64
	Lit    bool
	Canopy bool
	Color  string
	Seed   int64
}

type matmReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Lit       bool       `json:"lit"`
	Canopy    bool       `json:"canopy"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type matmResult struct {
	clikit.Result
	matmReport
}

func matmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		lit     bool
		canopy  bool
		color   string
		seed    int64
		asJSON  bool

		material string
		width    float64
		depth    float64
		height   float64
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", matmDefaultPreset, "ATM `style`: bank, store, walkup, cyber, heist, driveup, or one of "+strings.Join(matmkPresetNames, ", ")+", the freestanding bank lobby kiosk with privacy hood, recessed wall-mount street cash dispenser and cyberpunk neon crypto terminal sized by -width, -depth and -height")
	fs.Float64Var(&scale, "scale", matmDefaultScale, "uniform `scale` multiplier (> 0); "+strings.Join(matmkPresetNames, ", ")+" take -width, -depth and -height")
	fs.BoolVar(&lit, "lit", matmDefaultLit, "include emissive glowing screen, header marquee, and card-slot LED")
	fs.BoolVar(&canopy, "canopy", false, "include protective top rain hood/canopy (defaults true for walkup and driveup unless explicitly set)")
	fs.StringVar(&color, "color", "", "cabinet `color` scheme: navy, silver, black, green, or cyber (empty uses style default)")
	fs.StringVar(&material, "material", "", "material `style` with "+strings.Join(matmkPresetNames, ", ")+": bank-blue, brushed-steel, obsidian, or neon-slate (empty uses style default); the other styles take -color")
	fs.Float64Var(&width, "width", 0, "overall `width` along X in meters with "+strings.Join(matmkPresetNames, ", ")+" (0 = style default; 0.40..4.00)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` along Z in meters with "+strings.Join(matmkPresetNames, ", ")+" (0 = style default; 0.30..3.00)")
	fs.Float64Var(&height, "height", 0, "overall `height` along Y in meters with "+strings.Join(matmkPresetNames, ", ")+" (0 = style default; 1.00..3.50)")
	fs.Int64Var(&seed, "seed", matmDefaultSeed, "deterministic PRNG `seed` for heist debris, wires, and subtle detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh atm takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh atm needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if preset == "" {
			preset = matmDefaultPreset
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			set[f.Name] = true
		})
		if matmkPresets[preset] != "" {
			return matmkRun(a, set, matmkArgs{preset: preset, material: material, width: width, depth: depth, height: height, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		if !matmValidPreset(preset) {
			return clikit.Usagef("-style must be bank, store, walkup, cyber, heist, driveup, or %s, got %q", strings.Join(matmkPresetNames, ", "), preset)
		}
		for _, name := range []string{"material", "width", "depth", "height"} {
			if set[name] {
				return clikit.Usagef("-%s applies only to -style %s", name, strings.Join(matmkPresetNames, ", "))
			}
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > 100 {
			return clikit.Usagef("-scale must be finite in (0, 100], got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color == "" {
			color = matmDefaultColorForPreset(preset)
		} else if !matmValidColor(color) {
			return clikit.Usagef("-color must be navy, silver, black, green, or cyber, got %q", color)
		}

		canopyExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "canopy" {
				canopyExplicit = true
			}
		})
		resolvedCanopy := canopy
		if !canopyExplicit {
			resolvedCanopy = preset == matmPresetWalkup || preset == matmPresetDriveup
		}

		opts := matmOptions{
			Preset: preset,
			Scale:  scale,
			Lit:    lit,
			Canopy: resolvedCanopy,
			Color:  color,
			Seed:   seed,
		}

		rep, err := matmWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := matmResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshatm"},
			matmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, color=%s, scale=%.2f, lit=%t, canopy=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Color, rep.Scale, rep.Lit, rep.Canopy, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func matmValidPreset(p string) bool {
	switch p {
	case matmPresetBank, matmPresetStore, matmPresetWalkup, matmPresetCyber, matmPresetHeist, matmPresetDriveup:
		return true
	default:
		return false
	}
}

func matmValidColor(c string) bool {
	switch c {
	case matmColorNavy, matmColorSilver, matmColorBlack, matmColorGreen, matmColorCyber:
		return true
	default:
		return false
	}
}

func matmDefaultColorForPreset(preset string) string {
	switch preset {
	case matmPresetStore:
		return matmColorBlack
	case matmPresetWalkup:
		return matmColorSilver
	case matmPresetCyber:
		return matmColorCyber
	default:
		return matmColorNavy
	}
}

type matmSubmeshSet struct {
	cabinet *matmSubmesh
	metal   *matmSubmesh
	dark    *matmSubmesh
	screen  *matmSubmesh
	marquee *matmSubmesh
	accent  *matmSubmesh
	masonry *matmSubmesh
	cash    *matmSubmesh
}

func matmNewSubmeshSet() *matmSubmeshSet {
	return &matmSubmeshSet{
		cabinet: &matmSubmesh{},
		metal:   &matmSubmesh{},
		dark:    &matmSubmesh{},
		screen:  &matmSubmesh{},
		marquee: &matmSubmesh{},
		accent:  &matmSubmesh{},
		masonry: &matmSubmesh{},
		cash:    &matmSubmesh{},
	}
}

func (s *matmSubmeshSet) all() []*matmSubmesh {
	return []*matmSubmesh{
		s.cabinet, s.metal, s.dark, s.screen, s.marquee, s.accent, s.masonry, s.cash,
	}
}

func matmBuildScene(opts matmOptions) (*scenemodel.Built, matmReport, error) {
	if !matmValidPreset(opts.Preset) {
		return nil, matmReport{}, fmt.Errorf("gen mesh atm: invalid style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, matmReport{}, fmt.Errorf("gen mesh atm: invalid scale %v", opts.Scale)
	}
	if opts.Color == "" {
		opts.Color = matmDefaultColorForPreset(opts.Preset)
	}
	if !matmValidColor(opts.Color) {
		return nil, matmReport{}, fmt.Errorf("gen mesh atm: invalid color %q", opts.Color)
	}

	subs := matmNewSubmeshSet()
	rng := matmNewRNG(opts.Seed)

	switch opts.Preset {
	case matmPresetBank:
		matmBuildBank(subs, opts.Canopy, rng)
	case matmPresetStore:
		matmBuildStore(subs, opts.Canopy, rng)
	case matmPresetWalkup:
		matmBuildWalkup(subs, opts.Canopy, rng)
	case matmPresetCyber:
		matmBuildCyber(subs, opts.Canopy, rng)
	case matmPresetHeist:
		matmBuildHeist(subs, opts.Canopy, rng)
	case matmPresetDriveup:
		matmBuildDriveup(subs, opts.Canopy, rng)
	}

	// Apply uniform scale and ground cleanly on y=0.
	if opts.Scale != 1.0 {
		for _, sub := range subs.all() {
			sub.scaleUniform(opts.Scale)
		}
	}
	minY := math.Inf(1)
	for _, sub := range subs.all() {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		for _, sub := range subs.all() {
			sub.translateY(-minY)
		}
	}

	mats := matmBuildMaterials(opts)

	type matmEntry struct {
		sub *matmSubmesh
		mat scenemodel.Material
	}
	entries := []matmEntry{
		{subs.cabinet, mats.cabinet},
		{subs.metal, mats.metal},
		{subs.dark, mats.dark},
		{subs.screen, mats.screen},
		{subs.marquee, mats.marquee},
		{subs.accent, mats.accent},
		{subs.masonry, mats.masonry},
		{subs.cash, mats.cash},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("atm_" + opts.Preset)
	if err := root.AddChild(node); err != nil {
		return nil, matmReport{}, fmt.Errorf("gen mesh atm: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"atm_" + opts.Preset: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "atm_" + opts.Preset,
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

	rep := matmReport{
		Preset:    opts.Preset,
		Scale:     opts.Scale,
		Lit:       opts.Lit,
		Canopy:    opts.Canopy,
		Color:     opts.Color,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: matmCleanVec3(bMin),
		BoundsMax: matmCleanVec3(bMax),
	}
	return built, rep, nil
}

func matmWriteGLB(outPath string, opts matmOptions) (matmReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return matmReport{}, errors.New("gen mesh atm: output path is required")
	}

	built, rep, err := matmBuildScene(opts)
	if err != nil {
		return matmReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return matmReport{}, fmt.Errorf("gen mesh atm: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return matmReport{}, fmt.Errorf("gen mesh atm: mkdir: %w", err)
	}
	if err := matmWriteFileAtomic(outPath, glbBytes); err != nil {
		return matmReport{}, fmt.Errorf("gen mesh atm: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type matmMaterialSet struct {
	cabinet scenemodel.Material
	metal   scenemodel.Material
	dark    scenemodel.Material
	screen  scenemodel.Material
	marquee scenemodel.Material
	accent  scenemodel.Material
	masonry scenemodel.Material
	cash    scenemodel.Material
}

func matmBuildMaterials(opts matmOptions) matmMaterialSet {
	cabRGB, cabRough, cabMetal := matmCabinetStyle(opts.Color)
	if opts.Preset == matmPresetHeist {
		cabRough = matmMinFloat32(cabRough+0.18, 0.85)
	}

	cabinet := scenemodel.Material{
		Name:      "atm_cabinet",
		BaseColor: math3d.Vec4{X: cabRGB[0], Y: cabRGB[1], Z: cabRGB[2], W: 1.0},
		Roughness: cabRough,
		Metallic:  cabMetal,
	}

	metalRough, metalMetallic := float32(0.28), float32(0.84)
	metalBase := math3d.Vec4{X: 0.62, Y: 0.65, Z: 0.68, W: 1.0}
	if opts.Preset == matmPresetCyber {
		metalBase = math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.29, W: 1.0}
		metalRough, metalMetallic = 0.24, 0.88
	}
	metal := scenemodel.Material{
		Name:      "atm_metal",
		BaseColor: metalBase,
		Roughness: metalRough,
		Metallic:  metalMetallic,
	}

	dark := scenemodel.Material{
		Name:      "atm_dark",
		BaseColor: math3d.Vec4{X: 0.045, Y: 0.048, Z: 0.055, W: 1.0},
		Roughness: 0.66,
		Metallic:  0.18,
	}

	// LCD touchscreen material.
	screenColor := [3]float32{0.08, 0.48, 0.88}
	screenEmissiveScale := float32(1.9)
	switch opts.Preset {
	case matmPresetCyber:
		screenColor = [3]float32{0.06, 0.86, 0.96}
		screenEmissiveScale = 2.6
	case matmPresetHeist:
		screenColor = [3]float32{0.22, 0.34, 0.42}
		screenEmissiveScale = 0.75
	}
	screen := scenemodel.Material{
		Name:      "atm_screen",
		BaseColor: math3d.Vec4{X: 0.02, Y: 0.03, Z: 0.04, W: 1.0},
		Roughness: 0.14,
		Metallic:  0.08,
	}
	if opts.Lit {
		screen.BaseColor = math3d.Vec4{X: screenColor[0], Y: screenColor[1], Z: screenColor[2], W: 1.0}
		screen.Emissive = math3d.Vec3{
			X: screenColor[0] * screenEmissiveScale,
			Y: screenColor[1] * screenEmissiveScale,
			Z: screenColor[2] * screenEmissiveScale,
		}
	}

	// Backlit top marquee header sign.
	marqueeColor := [3]float32{0.18, 0.52, 0.95}
	marqueeEmissiveScale := float32(2.2)
	switch opts.Preset {
	case matmPresetStore:
		marqueeColor = [3]float32{0.92, 0.14, 0.16}
		marqueeEmissiveScale = 2.4
	case matmPresetCyber:
		marqueeColor = [3]float32{0.94, 0.10, 0.68}
		marqueeEmissiveScale = 2.8
	case matmPresetHeist:
		marqueeColor = [3]float32{0.30, 0.42, 0.56}
		marqueeEmissiveScale = 0.6
	default:
		if opts.Color == matmColorGreen {
			marqueeColor = [3]float32{0.12, 0.76, 0.34}
		}
	}
	marquee := scenemodel.Material{
		Name:      "atm_marquee",
		BaseColor: math3d.Vec4{X: marqueeColor[0] * 0.25, Y: marqueeColor[1] * 0.25, Z: marqueeColor[2] * 0.25, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.05,
	}
	if opts.Lit {
		marquee.BaseColor = math3d.Vec4{X: marqueeColor[0], Y: marqueeColor[1], Z: marqueeColor[2], W: 1.0}
		marquee.Emissive = math3d.Vec3{
			X: marqueeColor[0] * marqueeEmissiveScale,
			Y: marqueeColor[1] * marqueeEmissiveScale,
			Z: marqueeColor[2] * marqueeEmissiveScale,
		}
	}

	// Card-slot LED bezel / neon trim / heist wires.
	accentColor := [3]float32{0.10, 0.86, 0.30}
	accentEmissiveScale := float32(2.4)
	switch opts.Preset {
	case matmPresetStore:
		accentColor = [3]float32{0.10, 0.56, 0.96}
	case matmPresetCyber:
		accentColor = [3]float32{0.08, 0.95, 0.88}
		accentEmissiveScale = 2.8
	case matmPresetHeist:
		accentColor = [3]float32{0.78, 0.22, 0.12}
		accentEmissiveScale = 0.0
	}
	accent := scenemodel.Material{
		Name:      "atm_accent",
		BaseColor: math3d.Vec4{X: accentColor[0] * 0.35, Y: accentColor[1] * 0.35, Z: accentColor[2] * 0.35, W: 1.0},
		Roughness: 0.24,
		Metallic:  0.20,
	}
	if opts.Lit && accentEmissiveScale > 0 {
		accent.BaseColor = math3d.Vec4{X: accentColor[0], Y: accentColor[1], Z: accentColor[2], W: 1.0}
		accent.Emissive = math3d.Vec3{
			X: accentColor[0] * accentEmissiveScale,
			Y: accentColor[1] * accentEmissiveScale,
			Z: accentColor[2] * accentEmissiveScale,
		}
	}

	// Architectural masonry / concrete island curb.
	masonry := scenemodel.Material{
		Name:      "atm_masonry",
		BaseColor: math3d.Vec4{X: 0.44, Y: 0.42, Z: 0.39, W: 1.0},
		Roughness: 0.86,
		Metallic:  0.02,
	}

	// Scattered paper banknotes (heist preset).
	cash := scenemodel.Material{
		Name:      "atm_cash",
		BaseColor: math3d.Vec4{X: 0.24, Y: 0.46, Z: 0.22, W: 1.0},
		Roughness: 0.82,
		Metallic:  0.0,
	}

	return matmMaterialSet{
		cabinet: cabinet,
		metal:   metal,
		dark:    dark,
		screen:  screen,
		marquee: marquee,
		accent:  accent,
		masonry: masonry,
		cash:    cash,
	}
}

func matmCabinetStyle(color string) ([3]float32, float32, float32) {
	switch color {
	case matmColorSilver:
		return [3]float32{0.56, 0.59, 0.62}, 0.32, 0.72
	case matmColorBlack:
		return [3]float32{0.055, 0.058, 0.064}, 0.36, 0.30
	case matmColorGreen:
		return [3]float32{0.045, 0.24, 0.12}, 0.34, 0.26
	case matmColorCyber:
		return [3]float32{0.042, 0.046, 0.068}, 0.26, 0.58
	default: // navy
		return [3]float32{0.045, 0.11, 0.26}, 0.34, 0.30
	}
}

func matmMinFloat32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

// --- Preset Builders ---

// matmBuildBank constructs a modern brushed-steel and navy-blue freestanding bank ATM cabinet.
func matmBuildBank(s *matmSubmeshSet, canopy bool, rng *matmRNG) {
	const (
		W = 0.82
		D = 0.76
		H = 1.78
	)
	hw := W * 0.5
	hd := D * 0.5

	// 1. Recessed plinth base.
	s.dark.addBox(-hw*0.92, 0.0, -hd*0.92, hw*0.92, 0.08, hd*0.88)

	// 2. Lower armored safe vault cabinet.
	s.cabinet.addBox(-hw, 0.08, -hd, hw, 0.82, hd*0.92)
	// Front vault door panel with stainless perimeter trim and lock escutcheon.
	s.cabinet.addBox(-hw*0.88, 0.13, hd*0.92, hw*0.88, 0.62, hd*0.955)
	matmAddRecessedFrame(s.dark, -hw*0.89, 0.12, hw*0.89, 0.63, hd*0.915, hd*0.94, 0.014)
	s.metal.addBox(hw*0.62, 0.34, hd*0.955, hw*0.74, 0.44, hd*0.985)
	s.dark.addCylinder(hw*0.68, 0.37, 0.41, hd*0.985, 0.014, 0.014, 10)
	// Heavy external hinges on left edge of safe door.
	for _, hy := range []float64{0.20, 0.52} {
		s.metal.addCylinder(-hw*0.88, hy, hy+0.06, hd*0.945, 0.016, 0.016, 10)
	}

	// 3. Upper cabinet housing & recessed alcove.
	s.cabinet.addBox(-hw, 0.82, -hd, hw, 1.50, hd*0.42)
	// Side cheeks framing the recessed user alcove.
	s.cabinet.addSlopedBox(-hw, -hw*0.84, 0.82, 1.50, hd*0.42, hd*0.92, hd*0.42, hd*0.74)
	s.cabinet.addSlopedBox(hw*0.84, hw, 0.82, 1.50, hd*0.42, hd*0.92, hd*0.42, hd*0.74)
	// Brushed stainless fascia backplate.
	s.metal.addSlopedBox(-hw*0.84, hw*0.84, 1.04, 1.48, hd*0.42, hd*0.58, hd*0.42, hd*0.52)

	// 4. Backlit top bank-header marquee.
	s.cabinet.addBox(-hw, 1.50, -hd, hw, H, hd*0.82)
	matmAddRecessedFrame(s.metal, -hw*0.94, 1.53, hw*0.94, H-0.03, hd*0.78, hd*0.86, 0.024)
	s.marquee.addBox(-hw*0.88, 1.56, hd*0.81, hw*0.88, H-0.06, hd*0.85)
	// Side glowing accent strips on marquee box.
	s.marquee.addBox(-hw-0.008, 1.58, hd*0.10, -hw, H-0.08, hd*0.72)
	s.marquee.addBox(hw, 1.58, hd*0.10, hw+0.008, H-0.08, hd*0.72)

	// 5. Recessed glowing LCD touchscreen + flanking function buttons.
	matmAddScreenAndButtons(s, -0.22, 1.12, 0.14, 1.39, hd*0.56, 4)

	// 6. Stainless PIN keypad deck under privacy hood.
	matmAddKeypadConsole(s, -0.26, 0.16, 0.82, 1.04, hd*0.54, hd*0.92, true)

	// 7. Glowing green card-reader bezel + receipt printer slot on right fascia.
	matmAddCardAndReceipt(s, 0.24, 1.15, hd*0.56, true)

	// 8. Recessed cash dispenser shutter.
	matmAddCashDispenser(s, -0.26, 0.65, 0.18, 0.78, hd*0.90, hd*0.96)

	// 9. Side & rear ventilation louvers.
	for i := 0; i < 4; i++ {
		vy := 0.94 + float64(i)*0.075
		s.dark.addBox(-hw-0.006, vy, -hd*0.55, -hw, vy+0.022, hd*0.05)
		s.dark.addBox(hw, vy, -hd*0.55, hw+0.006, vy+0.022, hd*0.05)
	}
	// Subtle camera dome above screen.
	camX := (rng.float64() - 0.5) * 0.04
	s.dark.addCylinder(camX, 1.43, 1.47, hd*0.56, 0.022, 0.018, 12)

	if canopy {
		matmAddRainCanopy(s, -hw*1.08, hw*1.08, H-0.02, H+0.12, -hd*0.30, hd*1.48)
	}
}

// matmBuildStore constructs a compact black convenience-store / gas-station freestanding ATM kiosk.
func matmBuildStore(s *matmSubmeshSet, canopy bool, rng *matmRNG) {
	const (
		W = 0.58
		D = 0.56
		H = 1.62
	)
	hw := W * 0.5
	hd := D * 0.5

	// 1. Slim floor base plate.
	s.dark.addBox(-hw*0.96, 0.0, -hd*0.96, hw*0.96, 0.06, hd*0.96)

	// 2. Tall narrow cabinet body.
	s.cabinet.addBox(-hw, 0.06, -hd, hw, 1.34, hd*0.86)
	// Vertical metallic corner trim strips.
	s.metal.addBox(-hw-0.01, 0.08, hd*0.74, -hw+0.02, 1.34, hd*0.88)
	s.metal.addBox(hw-0.02, 0.08, hd*0.74, hw+0.01, 1.34, hd*0.88)

	// 3. Illuminated topper / red-blue header marquee.
	s.cabinet.addBox(-hw*0.94, 1.34, -hd*0.72, hw*0.94, H, hd*0.78)
	matmAddRecessedFrame(s.dark, -hw*0.90, 1.36, hw*0.90, H-0.02, hd*0.75, hd*0.82, 0.02)
	// Upper glowing red marquee panel + lower glowing blue accent band.
	s.marquee.addBox(-hw*0.82, 1.45, hd*0.77, hw*0.82, H-0.05, hd*0.81)
	s.accent.addBox(-hw*0.82, 1.38, hd*0.77, hw*0.82, 1.44, hd*0.81)

	// 4. Compact recessed touchscreen + 3+3 buttons.
	s.metal.addBox(-hw*0.86, 0.98, hd*0.85, hw*0.86, 1.31, hd*0.885)
	matmAddScreenAndButtons(s, -0.17, 1.03, 0.11, 1.26, hd*0.885, 3)

	// 5. Protruding slanted keypad shelf.
	matmAddKeypadConsole(s, -0.20, 0.14, 0.80, 0.97, hd*0.84, hd*1.12, true)

	// 6. Card reader & receipt slot on right side.
	matmAddCardAndReceipt(s, 0.19, 1.07, hd*0.89, true)

	// 7. Compact cash dispenser slot.
	matmAddCashDispenser(s, -0.18, 0.65, 0.16, 0.75, hd*0.85, hd*0.91)

	// Lower service door seam & keyhole.
	matmAddRecessedFrame(s.dark, -hw*0.82, 0.11, hw*0.82, 0.58, hd*0.85, hd*0.875, 0.012)
	s.metal.addCylinder(hw*0.60+(rng.float64()-0.5)*0.02, 0.34, 0.37, hd*0.88, 0.012, 0.012, 10)

	if canopy {
		matmAddRainCanopy(s, -hw*1.12, hw*1.12, H-0.02, H+0.10, -hd*0.20, hd*1.45)
	}
}

// matmBuildWalkup constructs an exterior sidewalk masonry-framed bank-wall walk-up ATM bay with canopy and bollards.
func matmBuildWalkup(s *matmSubmeshSet, canopy bool, rng *matmRNG) {
	const (
		wallW = 1.68
		wallH = 2.24
		wallD = 0.56
	)
	hw := wallW * 0.5

	// 1. Exterior masonry bank-wall surround with recessed ATM alcove.
	// Left & right masonry piers.
	s.masonry.addBox(-hw, 0.0, -wallD, -0.46, wallH, 0.06)
	s.masonry.addBox(0.46, 0.0, -wallD, hw, wallH, 0.06)
	// Masonry spandrel below and lintel above ATM opening.
	s.masonry.addBox(-0.46, 0.0, -wallD, 0.46, 0.60, 0.02)
	s.masonry.addBox(-0.46, 1.88, -wallD, 0.46, wallH, 0.06)
	// Rear wall backing behind the recessed ATM.
	s.masonry.addBox(-0.46, 0.60, -wallD, 0.46, 1.88, -0.26)
	// Stone base plinth & top cornice cap.
	s.masonry.addBox(-hw-0.04, 0.0, -wallD-0.02, hw+0.04, 0.14, 0.10)
	s.masonry.addBox(-hw-0.05, wallH-0.10, -wallD-0.03, hw+0.05, wallH, 0.12)

	// 2. Through-the-wall stainless steel ATM fascia bay.
	s.cabinet.addBox(-0.45, 0.60, -0.26, 0.45, 1.88, -0.06)
	matmAddRecessedFrame(s.metal, -0.46, 0.60, 0.46, 1.88, -0.08, 0.04, 0.035)
	s.metal.addBox(-0.42, 0.64, -0.08, 0.42, 1.58, -0.02)

	// Backlit bank marquee bar above screen.
	matmAddRecessedFrame(s.dark, -0.42, 1.60, 0.42, 1.84, -0.06, 0.03, 0.02)
	s.marquee.addBox(-0.38, 1.63, -0.03, 0.38, 1.81, 0.02)

	// Screen, buttons, keypad with hood, card reader, receipt, cash shutter.
	matmAddScreenAndButtons(s, -0.24, 1.16, 0.12, 1.46, -0.01, 4)
	matmAddKeypadConsole(s, -0.26, 0.14, 0.86, 1.08, -0.04, 0.24, true)
	matmAddCardAndReceipt(s, 0.24, 1.22, -0.01, true)
	matmAddCashDispenser(s, -0.26, 0.68, 0.18, 0.80, -0.04, 0.03)

	// 3. Protective stainless rain canopy overhanging the bay.
	if canopy {
		matmAddRainCanopy(s, -0.76, 0.76, 1.92, 2.10, -0.04, 0.74)
		// Under-canopy downlight strip.
		s.marquee.addBox(-0.32, 1.91, 0.22, 0.32, 1.93, 0.32)
	}

	// 4. Two stainless-steel sidewalk security bollards flanking front approach.
	bollardZ := 0.56 + (rng.float64()-0.5)*0.04
	for _, bx := range []float64{-0.64, 0.64} {
		s.dark.addCylinder(bx, 0.0, 0.04, bollardZ, 0.095, 0.095, 14)
		s.metal.addCylinder(bx, 0.04, 0.82, bollardZ, 0.068, 0.068, 14)
		s.accent.addCylinder(bx, 0.74, 0.78, bollardZ, 0.071, 0.071, 14)
		s.metal.addCylinder(bx, 0.82, 0.86, bollardZ, 0.068, 0.042, 14)
	}
}

// matmBuildCyber constructs a sleek angular dark-carbon cyberpunk credit/crypto street terminal.
func matmBuildCyber(s *matmSubmeshSet, canopy bool, rng *matmRNG) {
	const (
		W = 0.88
		D = 0.72
		H = 2.05
	)
	hw := W * 0.5
	hd := D * 0.5

	// 1. Heavy armored pedestal foot with chamfered skirt.
	s.dark.addSlopedBox(-hw*1.04, hw*1.04, 0.0, 0.12, -hd*0.95, hd*0.95, -hd*0.86, hd*0.82)
	// Glowing under-chassis floor accent strip.
	s.accent.addBox(-hw*0.82, 0.02, hd*0.84, hw*0.82, 0.055, hd*0.90)

	// 2. Tapered angular dark-carbon monolith body.
	s.cabinet.addSlopedBox(-hw*0.92, hw*0.92, 0.12, 0.92, -hd*0.84, hd*0.74, -hd*0.78, hd*0.62)
	s.cabinet.addSlopedBox(-hw*0.88, hw*0.88, 0.92, 1.68, -hd*0.78, hd*0.52, -hd*0.68, hd*0.36)

	// Angular side armor fins & glowing vertical neon light pipes.
	for _, side := range []float64{-1, 1} {
		x0 := side * hw * 0.90
		x1 := side * (hw*0.90 + 0.065)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		s.metal.addSlopedBox(x0, x1, 0.18, 1.72, -hd*0.48, hd*0.46, -hd*0.42, hd*0.24)
		// Neon magenta edge strip along front bevel of side armor.
		nx0 := side * hw * 0.88
		nx1 := side * (hw*0.88 + 0.022)
		if nx0 > nx1 {
			nx0, nx1 = nx1, nx0
		}
		s.marquee.addSlopedBox(nx0, nx1, 0.24, 1.66, hd*0.45, hd*0.50, hd*0.23, hd*0.28)
	}

	// 3. Tall angled holographic header fin.
	s.cabinet.addSlopedBox(-hw*0.82, hw*0.82, 1.68, H, -hd*0.64, hd*0.36, -hd*0.48, hd*0.54)
	s.marquee.addSlopedBox(-hw*0.72, hw*0.72, 1.74, H-0.06, hd*0.37, hd*0.42, hd*0.51, hd*0.56)
	s.accent.addBox(-hw*0.78, H-0.03, hd*0.46, hw*0.78, H+0.015, hd*0.55)

	// 4. Large canted holographic display screen + floating frame rails.
	s.dark.addSlopedBox(-0.32, 0.32, 1.06, 1.56, hd*0.46, hd*0.54, hd*0.34, hd*0.42)
	s.screen.addSlopedBox(-0.28, 0.28, 1.10, 1.52, hd*0.52, hd*0.56, hd*0.40, hd*0.44)
	// Floating holographic bracket rails flanking screen.
	s.accent.addSlopedBox(-0.34, -0.31, 1.12, 1.50, hd*0.55, hd*0.60, hd*0.43, hd*0.48)
	s.accent.addSlopedBox(0.31, 0.34, 1.12, 1.50, hd*0.55, hd*0.60, hd*0.43, hd*0.48)

	// 5. Angled console deck with low-profile cyber keypad (left) + biometric palm scanner (right).
	s.metal.addSlopedBox(-0.36, 0.36, 0.84, 1.02, hd*0.58, hd*0.92, hd*0.48, hd*0.66)
	// Low-profile keypad grid on left side of deck.
	for r := 0; r < 3; r++ {
		for c := 0; c < 4; c++ {
			kx := -0.28 + float64(c)*0.055
			ky := 0.89 + float64(r)*0.032
			kz := hd*0.84 - float64(r)*0.058
			s.dark.addBox(kx, ky, kz, kx+0.040, ky+0.016, kz+0.030)
		}
	}
	// Glowing biometric palm scanner pad on right side of deck.
	s.dark.addSlopedBox(0.06, 0.30, 0.88, 1.00, hd*0.68, hd*0.89, hd*0.58, hd*0.68)
	s.accent.addSlopedBox(0.09, 0.27, 0.90, 0.99, hd*0.72, hd*0.90, hd*0.60, hd*0.69)

	// 6. Armored cred-chip dispenser bay with under-lip glow.
	matmAddCashDispenser(s, -0.26, 0.56, 0.26, 0.72, hd*0.66, hd*0.76)
	s.accent.addBox(-0.22, 0.57, hd*0.72, 0.22, 0.59, hd*0.77)

	// 7. Rear heat-sink cooling fins.
	finCount := 4 + int(rng.next()%2)
	for i := 0; i < finCount; i++ {
		fx := -hw*0.60 + float64(i)*(hw*1.20/float64(finCount-1))
		s.metal.addBox(fx-0.018, 0.28, -hd*0.84-0.06, fx+0.018, 1.48, -hd*0.74)
	}

	if canopy {
		matmAddRainCanopy(s, -hw*1.10, hw*1.10, H-0.04, H+0.09, -hd*0.42, hd*1.25)
	}
}

// matmBuildHeist constructs a damaged pried-open heist-scene ATM with ajar vault door, dangling wires, cracked screen, and scattered banknotes.
func matmBuildHeist(s *matmSubmeshSet, canopy bool, rng *matmRNG) {
	const (
		W = 0.82
		D = 0.76
		H = 1.76
	)
	hw := W * 0.5
	hd := D * 0.5

	// 1. Plinth base.
	s.dark.addBox(-hw*0.92, 0.0, -hd*0.92, hw*0.92, 0.08, hd*0.88)

	// 2. Hollow pried-open lower armored vault housing (open front cavity).
	// Back, left, right, bottom, top walls of the safe box.
	s.cabinet.addBox(-hw, 0.08, -hd, hw, 0.82, -hd*0.55)
	s.cabinet.addBox(-hw, 0.08, -hd*0.55, -hw*0.82, 0.82, hd*0.90)
	s.cabinet.addBox(hw*0.82, 0.08, -hd*0.55, hw, 0.82, hd*0.90)
	s.cabinet.addBox(-hw*0.82, 0.08, -hd*0.55, hw*0.82, 0.16, hd*0.90)
	s.cabinet.addBox(-hw*0.82, 0.72, -hd*0.55, hw*0.82, 0.82, hd*0.90)
	// Dark interior cavity lining & knocked-askew cash cassette.
	s.dark.addBox(-hw*0.80, 0.16, -hd*0.54, hw*0.80, 0.72, -hd*0.48)
	s.metal.addRotatedBox(0.05, 0.25, 0.04, 0.34, 0.16, 0.42, 0.06, 0.28, -0.08)
	s.metal.addRotatedBox(-0.10, 0.44, -0.02, 0.32, 0.15, 0.40, -0.04, -0.18, 0.12)

	// Ajar pried-open steel vault door swung out ~52 degrees on left hinge.
	hingeX := -hw * 0.86
	hingeZ := hd * 0.90
	doorW := W * 0.82
	doorAngle := -0.92 // swung open to the left-front
	doorCX := hingeX + math.Cos(doorAngle)*(doorW*0.5)
	doorCZ := hingeZ - math.Sin(doorAngle)*(doorW*0.5)
	s.cabinet.addRotatedBox(doorCX, 0.42, doorCZ, doorW, 0.56, 0.055, 0.04, doorAngle, -0.05)
	s.metal.addRotatedBox(doorCX, 0.42, doorCZ, doorW*0.86, 0.44, 0.068, 0.04, doorAngle, -0.05)
	// Bent crowbar pry marks / steel latch bolts sticking out of door edge.
	boltX := hingeX + math.Cos(doorAngle)*(doorW*0.98)
	boltZ := hingeZ - math.Sin(doorAngle)*(doorW*0.98)
	s.metal.addRotatedBox(boltX, 0.32, boltZ, 0.07, 0.03, 0.03, 0, doorAngle, 0)
	s.metal.addRotatedBox(boltX, 0.52, boltZ, 0.07, 0.03, 0.03, 0, doorAngle, 0)

	// 3. Upper cabinet & tilted damaged fascia.
	s.cabinet.addBox(-hw, 0.82, -hd, hw, 1.48, hd*0.44)
	s.cabinet.addSlopedBox(-hw, -hw*0.84, 0.82, 1.48, hd*0.44, hd*0.90, hd*0.44, hd*0.72)
	s.cabinet.addSlopedBox(hw*0.84, hw, 0.82, 1.48, hd*0.44, hd*0.90, hd*0.44, hd*0.72)
	s.metal.addSlopedBox(-hw*0.84, hw*0.84, 1.02, 1.46, hd*0.44, hd*0.58, hd*0.44, hd*0.52)

	// Crooked/partially detached top marquee header.
	s.cabinet.addRotatedBox(0.02, 1.62, 0.02, W*0.98, 0.26, D*0.86, 0.06, -0.05, -0.09)
	s.marquee.addRotatedBox(0.02, 1.62, hd*0.80, W*0.84, 0.18, 0.04, 0.06, -0.05, -0.09)

	// Cracked flickering screen with diagonal fracture bars across glass.
	s.dark.addRotatedBox(-0.04, 1.24, hd*0.58, 0.38, 0.28, 0.04, -0.04, 0.06, -0.05)
	s.screen.addRotatedBox(-0.04, 1.24, hd*0.60, 0.33, 0.23, 0.02, -0.04, 0.06, -0.05)
	s.dark.addRotatedBox(-0.06, 1.25, hd*0.62, 0.28, 0.012, 0.012, 0, 0.06, 0.58)
	s.dark.addRotatedBox(0.02, 1.21, hd*0.62, 0.20, 0.010, 0.012, 0, 0.06, -0.72)

	// Partially pried keypad deck.
	matmAddKeypadConsole(s, -0.24, 0.14, 0.82, 1.00, hd*0.56, hd*0.90, false)

	// 4. Dangling ripped wires hanging from fascia and open vault bay.
	wireAnchors := [][3]float64{
		{0.20, 1.14, hd * 0.60},
		{0.26, 1.08, hd * 0.62},
		{-0.18, 0.70, hd * 0.78},
		{0.12, 0.68, hd * 0.80},
		{0.02, 0.66, hd * 0.74},
	}
	for i, a := range wireAnchors {
		sub := s.accent
		if i%2 == 1 {
			sub = s.dark
		}
		x0, y0, z0 := a[0], a[1], a[2]
		dx1 := (rng.float64() - 0.5) * 0.10
		dy1 := -(0.12 + rng.float64()*0.10)
		dz1 := 0.05 + rng.float64()*0.08
		x1, y1, z1 := x0+dx1, y0+dy1, z0+dz1
		sub.addCylinderAlong(x0, y0, z0, x1, y1, z1, 0.008, 8)
		x2 := x1 + (rng.float64()-0.5)*0.09
		y2 := math.Max(0.06, y1-(0.12+rng.float64()*0.12))
		z2 := z1 + (rng.float64()-0.3)*0.07
		sub.addCylinderAlong(x1, y1, z1, x2, y2, z2, 0.007, 8)
	}

	// 5. Scattered green banknotes strewn on the ground and spilling out of the safe.
	noteCount := 14
	for i := 0; i < noteCount; i++ {
		nx := (rng.float64() - 0.45) * 0.82
		nz := hd*0.86 + rng.float64()*0.58
		ny := 0.004 + float64(i%3)*0.003
		yaw := rng.float64() * math.Pi * 2
		tilt := (rng.float64() - 0.5) * 0.12
		s.cash.addRotatedBox(nx, ny, nz, 0.155, 0.003, 0.066, tilt, yaw, 0)
	}
	// Small stack of bills half-hanging out of the open safe lip.
	s.cash.addRotatedBox(0.04, 0.18, hd*0.86, 0.16, 0.025, 0.075, 0.14, 0.22, -0.05)

	if canopy {
		matmAddRainCanopy(s, -hw*1.06, hw*1.06, H-0.02, H+0.10, -hd*0.26, hd*1.38)
	}
}

// matmBuildDriveup constructs an outdoor drive-through ATM kiosk pedestal under a cantilevered canopy with security bollards.
func matmBuildDriveup(s *matmSubmeshSet, canopy bool, rng *matmRNG) {
	// 1. Concrete drive-through island curb / plinth.
	s.masonry.addBox(-0.80, 0.0, -0.72, 0.80, 0.16, 0.72)

	// 2. Weatherproof ATM pedestal mounted on the island.
	const (
		W = 0.78
		D = 0.68
	)
	hw := W * 0.5
	hd := D * 0.5
	baseY := 0.16

	// Lower pedestal body.
	s.cabinet.addBox(-hw, baseY, -hd, hw, baseY+0.68, hd*0.92)
	// Upper fascia & marquee positioned at driver-window height.
	s.cabinet.addBox(-hw, baseY+0.68, -hd, hw, baseY+1.32, hd*0.42)
	s.cabinet.addSlopedBox(-hw, -hw*0.84, baseY+0.68, baseY+1.32, hd*0.42, hd*0.92, hd*0.42, hd*0.74)
	s.cabinet.addSlopedBox(hw*0.84, hw, baseY+0.68, baseY+1.32, hd*0.42, hd*0.92, hd*0.42, hd*0.74)
	s.metal.addSlopedBox(-hw*0.84, hw*0.84, baseY+0.88, baseY+1.30, hd*0.42, hd*0.58, hd*0.42, hd*0.52)

	// Backlit marquee header.
	s.cabinet.addBox(-hw, baseY+1.32, -hd, hw, baseY+1.58, hd*0.82)
	matmAddRecessedFrame(s.metal, -hw*0.94, baseY+1.34, hw*0.94, baseY+1.56, hd*0.78, hd*0.86, 0.022)
	s.marquee.addBox(-hw*0.88, baseY+1.37, hd*0.81, hw*0.88, baseY+1.53, hd*0.85)

	// Screen, buttons, keypad with hood, card reader, receipt, cash dispenser.
	matmAddScreenAndButtons(s, -0.22, baseY+0.96, 0.14, baseY+1.22, hd*0.56, 4)
	matmAddKeypadConsole(s, -0.24, 0.14, baseY+0.68, baseY+0.88, hd*0.54, hd*0.92, true)
	matmAddCardAndReceipt(s, 0.22, baseY+1.00, hd*0.56, true)
	matmAddCashDispenser(s, -0.24, baseY+0.50, 0.16, baseY+0.63, hd*0.88, hd*0.95)

	// 3. Cantilevered overhead weather canopy supported by a heavy rear steel column.
	if canopy {
		// Heavy rear support column anchored to concrete island.
		s.metal.addBox(-0.14, baseY, -0.62, 0.14, 2.30, -0.40)
		s.dark.addBox(-0.20, baseY, -0.66, 0.20, baseY+0.08, -0.36)
		// Diagonal gusset brace under canopy.
		s.metal.addCylinderAlong(0.0, 1.94, -0.40, 0.0, 2.24, 0.12, 0.045, 10)
		// Cantilevered canopy deck.
		s.cabinet.addBox(-0.84, 2.26, -0.68, 0.84, 2.54, 0.86)
		s.metal.addBox(-0.88, 2.50, -0.72, 0.88, 2.56, 0.90)
		// Illuminated canopy fascia band & under-canopy light panel.
		s.marquee.addBox(-0.80, 2.32, 0.85, 0.80, 2.44, 0.89)
		s.marquee.addBox(-0.36, 2.24, 0.10, 0.36, 2.265, 0.42)
	}

	// 4. Three heavy steel drive-through security bollards on the island corners.
	bollardOffsets := [][2]float64{
		{-0.64, 0.54},
		{0.64, 0.54},
		{-0.64, -0.54},
	}
	for _, b := range bollardOffsets {
		bx := b[0] + (rng.float64()-0.5)*0.02
		bz := b[1] + (rng.float64()-0.5)*0.02
		s.dark.addCylinder(bx, baseY, baseY+0.04, bz, 0.10, 0.10, 14)
		s.metal.addCylinder(bx, baseY+0.04, baseY+0.84, bz, 0.072, 0.072, 14)
		s.accent.addCylinder(bx, baseY+0.72, baseY+0.78, bz, 0.075, 0.075, 14)
		s.metal.addCylinder(bx, baseY+0.84, baseY+0.88, bz, 0.072, 0.045, 14)
	}
}

// --- Shared ATM Sub-Assembly Helpers ---

func matmAddScreenAndButtons(s *matmSubmeshSet, x0, y0, x1, y1, frontZ float64, buttonsPerSide int) {
	matmAddRecessedFrame(s.dark, x0-0.025, y0-0.025, x1+0.025, y1+0.025, frontZ-0.02, frontZ+0.022, 0.022)
	s.screen.addBox(x0, y0, frontZ-0.005, x1, y1, frontZ+0.012)

	if buttonsPerSide <= 0 {
		return
	}
	spanY := (y1 - y0) * 0.78
	startY := y0 + (y1-y0-spanY)*0.5
	stepY := spanY / float64(buttonsPerSide)
	for i := 0; i < buttonsPerSide; i++ {
		by := startY + (float64(i)+0.5)*stepY
		// Left flanking button.
		s.metal.addBox(x0-0.056, by-0.011, frontZ, x0-0.030, by+0.011, frontZ+0.024)
		// Right flanking button.
		s.metal.addBox(x1+0.030, by-0.011, frontZ, x1+0.056, by+0.011, frontZ+0.024)
	}
}

func matmAddKeypadConsole(s *matmSubmeshSet, x0, x1, y0, y1, zBack, zFront float64, privacyHood bool) {
	// Sloped stainless console deck.
	s.metal.addSlopedBox(x0-0.04, x1+0.04, y0, y1, zBack, zFront, zBack, zBack+(zFront-zBack)*0.45)

	// 4x3 PIN keypad buttons.
	cols, rows := 4, 3
	padW := (x1 - x0) * 0.78
	padX0 := x0 + ((x1-x0)-padW)*0.5
	colStep := padW / float64(cols)
	for r := 0; r < rows; r++ {
		t := (float64(r) + 0.5) / float64(rows)
		ky := y0 + 0.04 + t*(y1-y0-0.06)
		kz := zFront - 0.04 - t*((zFront-zBack)*0.42)
		for c := 0; c < cols; c++ {
			kx := padX0 + float64(c)*colStep + 0.008
			s.dark.addBox(kx, ky, kz, kx+colStep-0.016, ky+0.014, kz+0.024)
		}
	}

	if privacyHood {
		// 3-sided stainless PIN privacy shield around keypad.
		hoodY0 := y0 + 0.02
		hoodY1 := y1 + 0.06
		s.metal.addBox(x0-0.04, hoodY0, zBack+0.04, x0-0.022, hoodY1, zFront)
		s.metal.addBox(x1+0.022, hoodY0, zBack+0.04, x1+0.04, hoodY1, zFront)
		s.metal.addBox(x0-0.04, hoodY1-0.018, zBack+0.04, x1+0.04, hoodY1, zFront-0.04)
	}
}

func matmAddCardAndReceipt(s *matmSubmeshSet, cx, cy, frontZ float64, withLED bool) {
	// Glowing green card-reader bezel + recessed card slot.
	if withLED {
		s.accent.addBox(cx-0.055, cy-0.030, frontZ, cx+0.055, cy+0.030, frontZ+0.028)
	} else {
		s.metal.addBox(cx-0.055, cy-0.030, frontZ, cx+0.055, cy+0.030, frontZ+0.028)
	}
	s.dark.addBox(cx-0.042, cy-0.007, frontZ+0.014, cx+0.042, cy+0.007, frontZ+0.034)

	// Receipt printer slot positioned above card reader.
	ry := cy + 0.13
	s.metal.addBox(cx-0.052, ry-0.024, frontZ, cx+0.052, ry+0.024, frontZ+0.022)
	s.dark.addBox(cx-0.038, ry-0.006, frontZ+0.012, cx+0.038, ry+0.006, frontZ+0.028)
}

func matmAddCashDispenser(s *matmSubmeshSet, x0, y0, x1, y1, zBack, zFront float64) {
	matmAddRecessedFrame(s.metal, x0, y0, x1, y1, zBack, zFront, 0.018)
	s.dark.addBox(x0+0.018, y0+0.018, zBack-0.02, x1-0.018, y1-0.018, zFront-0.012)
	// Horizontal shutter slat lip.
	midY := (y0 + y1) * 0.5
	s.dark.addBox(x0+0.022, midY-0.008, zFront-0.012, x1-0.022, midY+0.008, zFront+0.006)
}

func matmAddRainCanopy(s *matmSubmeshSet, x0, x1, y0, y1, zBack, zFront float64) {
	// Sloped stainless weather hood overhanging the front.
	s.metal.addSlopedBox(x0, x1, y0, y1, zBack, zFront, zBack, zFront+0.04)
	// Side drip skirts.
	s.metal.addBox(x0, y0-0.08, zBack+0.04, x0+0.024, y0+0.01, zFront)
	s.metal.addBox(x1-0.024, y0-0.08, zBack+0.04, x1, y0+0.01, zFront)
}

func matmAddRecessedFrame(m *matmSubmesh, x0, y0, x1, y1, zBack, zFront, border float64) {
	m.addBox(x0, y0, zBack, x1, y0+border, zFront)
	m.addBox(x0, y1-border, zBack, x1, y1, zFront)
	m.addBox(x0, y0+border, zBack, x0+border, y1-border, zFront)
	m.addBox(x1-border, y0+border, zBack, x1, y1-border, zFront)
}

// --- Low-Level Mesh Builder ---

type matmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *matmSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *matmSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *matmSubmesh) addFlatQuad(
	ax, ay, az, au, av float64,
	bx, by, bz, bu, bv float64,
	cx, cy, cz, cu, cv float64,
	dx, dy, dz, du, dv float64,
) {
	nx, ny, nz := matmTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	i0 := m.addVertex(ax, ay, az, nx, ny, nz, au, av)
	i1 := m.addVertex(bx, by, bz, nx, ny, nz, bu, bv)
	i2 := m.addVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	i3 := m.addVertex(dx, dy, dz, nx, ny, nz, du, dv)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *matmSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	// +Z front
	m.addFlatQuad(x0, y0, z1, 0, 0, x1, y0, z1, 1, 0, x1, y1, z1, 1, 1, x0, y1, z1, 0, 1)
	// -Z back
	m.addFlatQuad(x1, y0, z0, 0, 0, x0, y0, z0, 1, 0, x0, y1, z0, 1, 1, x1, y1, z0, 0, 1)
	// +X right
	m.addFlatQuad(x1, y0, z1, 0, 0, x1, y0, z0, 1, 0, x1, y1, z0, 1, 1, x1, y1, z1, 0, 1)
	// -X left
	m.addFlatQuad(x0, y0, z0, 0, 0, x0, y0, z1, 1, 0, x0, y1, z1, 1, 1, x0, y1, z0, 0, 1)
	// +Y top
	m.addFlatQuad(x0, y1, z1, 0, 0, x1, y1, z1, 1, 0, x1, y1, z0, 1, 1, x0, y1, z0, 0, 1)
	// -Y bottom
	m.addFlatQuad(x0, y0, z0, 0, 0, x1, y0, z0, 1, 0, x1, y0, z1, 1, 1, x0, y0, z1, 0, 1)
}

func (m *matmSubmesh) addSlopedBox(x0, x1, y0, y1, zBot0, zBot1, zTop0, zTop1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if zBot0 > zBot1 {
		zBot0, zBot1 = zBot1, zBot0
	}
	if zTop0 > zTop1 {
		zTop0, zTop1 = zTop1, zTop0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 {
		return
	}
	// +Z front (sloped)
	m.addFlatQuad(x0, y0, zBot1, 0, 0, x1, y0, zBot1, 1, 0, x1, y1, zTop1, 1, 1, x0, y1, zTop1, 0, 1)
	// -Z back (sloped)
	m.addFlatQuad(x1, y0, zBot0, 0, 0, x0, y0, zBot0, 1, 0, x0, y1, zTop0, 1, 1, x1, y1, zTop0, 0, 1)
	// +X right
	m.addFlatQuad(x1, y0, zBot1, 0, 0, x1, y0, zBot0, 1, 0, x1, y1, zTop0, 1, 1, x1, y1, zTop1, 0, 1)
	// -X left
	m.addFlatQuad(x0, y0, zBot0, 0, 0, x0, y0, zBot1, 1, 0, x0, y1, zTop1, 1, 1, x0, y1, zTop0, 0, 1)
	// +Y top
	m.addFlatQuad(x0, y1, zTop1, 0, 0, x1, y1, zTop1, 1, 0, x1, y1, zTop0, 1, 1, x0, y1, zTop0, 0, 1)
	// -Y bottom
	m.addFlatQuad(x0, y0, zBot0, 0, 0, x1, y0, zBot0, 1, 0, x1, y0, zBot1, 1, 1, x0, y0, zBot1, 0, 1)
}

func (m *matmSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	local := [8][3]float64{
		{-hx, -hy, -hz},
		{+hx, -hy, -hz},
		{+hx, +hy, -hz},
		{-hx, +hy, -hz},
		{-hx, -hy, +hz},
		{+hx, -hy, +hz},
		{+hx, +hy, +hz},
		{-hx, +hy, +hz},
	}
	var pts [8][3]float64
	for i, p := range local {
		x, y, z := matmRotateXYZ(p[0], p[1], p[2], rx, ry, rz)
		pts[i] = [3]float64{cx + x, cy + y, cz + z}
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
		a, b, c, d := pts[f[0]], pts[f[1]], pts[f[2]], pts[f[3]]
		m.addFlatQuad(
			a[0], a[1], a[2], 0, 0,
			b[0], b[1], b[2], 1, 0,
			c[0], c[1], c[2], 1, 1,
			d[0], d[1], d[2], 0, 1,
		)
	}
}

func (m *matmSubmesh) addCylinder(cx, y0, y1, cz, rBot, rTop float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		bx0, bz0 := cx+rBot*c0, cz+rBot*s0
		bx1, bz1 := cx+rBot*c1, cz+rBot*s1
		tx0, tz0 := cx+rTop*c0, cz+rTop*s0
		tx1, tz1 := cx+rTop*c1, cz+rTop*s1

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Outward winding around +Y axis.
		m.addFlatQuad(
			bx1, y0, bz1, u1, 0,
			bx0, y0, bz0, u0, 0,
			tx0, y1, tz0, u0, 1,
			tx1, y1, tz1, u1, 1,
		)
		// Top cap.
		if rTop > 1e-6 {
			iC := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
			iA := m.addVertex(tx1, y1, tz1, 0, 1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			iB := m.addVertex(tx0, y1, tz0, 0, 1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			m.addTri(iC, iA, iB)
		}
		// Bottom cap.
		if rBot > 1e-6 {
			iC := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
			iA := m.addVertex(bx0, y0, bz0, 0, -1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
			iB := m.addVertex(bx1, y0, bz1, 0, -1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
			m.addTri(iC, iA, iB)
		}
	}
}

func (m *matmSubmesh) addCylinderAlong(ax, ay, az, bx, by, bz, r float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || r < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length

	// Build orthonormal basis (vx, vy, vz) and (wx, wy, wz) perpendicular to u.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	vx := uy*refZ - uz*refY
	vy := uz*refX - ux*refZ
	vz := ux*refY - uy*refX
	vl := math.Sqrt(vx*vx + vy*vy + vz*vz)
	vx, vy, vz = vx/vl, vy/vl, vz/vl
	wx := uy*vz - uz*vy
	wy := uz*vx - ux*vz
	wz := ux*vy - uy*vx

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		r0x := r * (c0*vx + s0*wx)
		r0y := r * (c0*vy + s0*wy)
		r0z := r * (c0*vz + s0*wz)
		r1x := r * (c1*vx + s1*wx)
		r1y := r * (c1*vy + s1*wy)
		r1z := r * (c1*vz + s1*wz)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		m.addFlatQuad(
			ax+r0x, ay+r0y, az+r0z, u0, 0,
			ax+r1x, ay+r1y, az+r1z, u1, 0,
			bx+r1x, by+r1y, bz+r1z, u1, 1,
			bx+r0x, by+r0y, bz+r0z, u0, 1,
		)
	}
}

func (m *matmSubmesh) scaleUniform(s float64) {
	sf := float32(s)
	for i := range m.positions {
		m.positions[i].X *= sf
		m.positions[i].Y *= sf
		m.positions[i].Z *= sf
	}
}

func (m *matmSubmesh) translateY(dy float64) {
	df := float32(dy)
	for i := range m.positions {
		m.positions[i].Y += df
	}
}

// --- Math, PRNG, and IO Helpers ---

func matmRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
	if rx != 0 {
		cx, sx := math.Cos(rx), math.Sin(rx)
		y, z = y*cx-z*sx, y*sx+z*cx
	}
	if ry != 0 {
		cy, sy := math.Cos(ry), math.Sin(ry)
		x, z = x*cy+z*sy, -x*sy+z*cy
	}
	if rz != 0 {
		cz, sz := math.Cos(rz), math.Sin(rz)
		x, y = x*cz-y*sz, x*sz+y*cz
	}
	return x, y, z
}

func matmTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return nx / l, ny / l, nz / l
}

type matmRNG struct {
	state uint64
}

func matmNewRNG(seed int64) *matmRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &matmRNG{state: s}
}

func (r *matmRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *matmRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func matmCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

func matmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{matmCleanFloat(v[0]), matmCleanFloat(v[1]), matmCleanFloat(v[2])}
}

func matmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshatm-*.tmp")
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
