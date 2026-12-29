package meshho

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mhvbDefaultPreset = "cyber"
	mhvbDefaultScale  = 1.0
	mhvbDefaultGlow   = true
	mhvbDefaultFins   = false
	mhvbDefaultDock   = false
	mhvbDefaultTheme  = ""
	mhvbDefaultSeed   = int64(1)
)

var MeshhoverboardCommand = &clikit.Command{
	Name:    "meshhoverboard",
	Summary: "Generate procedural sci-fi hoverboard and inductive charging dock GLBs (retro, cyber, racer, industrial, minimal, dock)",
	Define:  mhvbDefine,
}

type mhvbOptions struct {
	Preset string
	Scale  float64
	Glow   bool
	Fins   bool
	Dock   bool
	Theme  string
	Seed   int64
}

type mhvbReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Theme     string     `json:"theme"`
	Scale     float64    `json:"scale"`
	Glow      bool       `json:"glow"`
	Fins      bool       `json:"fins"`
	Dock      bool       `json:"dock"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhvbResult struct {
	clikit.Result
	mhvbReport
}

func mhvbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		glow    bool
		fins    bool
		dock    bool
		theme   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mhvbDefaultPreset, "hoverboard `style`: retro, cyber, racer, industrial, minimal, or dock")
	fs.Float64Var(&scale, "scale", mhvbDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&glow, "lit", mhvbDefaultGlow, "include emissive repulsor rings and neon trim")
	fs.BoolVar(&fins, "fins", mhvbDefaultFins, "include rear aerodynamic stabilizer fins")
	fs.BoolVar(&dock, "dock", mhvbDefaultDock, "include inductive charging pad base")
	fs.StringVar(&theme, "theme", mhvbDefaultTheme, "color `theme`: retro, cyber, racer, stealth, or arctic (empty uses style default)")
	fs.Int64Var(&seed, "seed", mhvbDefaultSeed, "deterministic PRNG `seed` for micro-detail placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hoverboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hoverboard needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "retro", "cyber", "racer", "industrial", "minimal", "dock":
		default:
			return clikit.Usagef("-style must be retro, cyber, racer, industrial, minimal, or dock, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		theme = strings.ToLower(strings.TrimSpace(theme))
		if theme != "" {
			switch theme {
			case "retro", "cyber", "racer", "stealth", "arctic":
			default:
				return clikit.Usagef("-theme must be retro, cyber, racer, stealth, or arctic, got %q", theme)
			}
		}

		opts := mhvbOptions{
			Preset: preset,
			Scale:  scale,
			Glow:   glow,
			Fins:   fins,
			Dock:   dock,
			Theme:  theme,
			Seed:   seed,
		}

		rep, err := mhvbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhvbResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshhoverboard"},
			mhvbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, theme=%s, scale=%.2f, glow=%t, fins=%t, dock=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Theme, rep.Scale, rep.Glow, rep.Fins, rep.Dock, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mhvbPalette struct {
	themeName      string
	deckHex        string
	gripHex        string
	metalHex       string
	chromeHex      string
	glowHex        string
	dockHex        string
	deckRoughness  float32
	deckMetallic   float32
	emissiveFactor float64
}

func mhvbResolvePalette(preset, theme string) mhvbPalette {
	resolved := theme
	if resolved == "" {
		switch preset {
		case "retro":
			resolved = "retro"
		case "cyber", "dock":
			resolved = "cyber"
		case "racer":
			resolved = "racer"
		case "industrial":
			resolved = "racer"
		case "minimal":
			resolved = "arctic"
		default:
			resolved = "cyber"
		}
	}

	var pal mhvbPalette
	switch resolved {
	case "retro":
		pal = mhvbPalette{
			themeName:      "retro",
			deckHex:        "#e82c8a",
			gripHex:        "#1d2028",
			metalHex:       "#8f9aa8",
			chromeHex:      "#dde5f0",
			glowHex:        "#18f0ff",
			dockHex:        "#252a36",
			deckRoughness:  0.22,
			deckMetallic:   0.18,
			emissiveFactor: 2.2,
		}
	case "racer":
		pal = mhvbPalette{
			themeName:      "racer",
			deckHex:        "#d93426",
			gripHex:        "#15171d",
			metalHex:       "#6c7788",
			chromeHex:      "#dce4ee",
			glowHex:        "#ff9a1f",
			dockHex:        "#20242d",
			deckRoughness:  0.20,
			deckMetallic:   0.45,
			emissiveFactor: 2.4,
		}
	case "stealth":
		pal = mhvbPalette{
			themeName:      "stealth",
			deckHex:        "#15181e",
			gripHex:        "#0d0f13",
			metalHex:       "#2d343e",
			chromeHex:      "#687282",
			glowHex:        "#24e09e",
			dockHex:        "#161920",
			deckRoughness:  0.48,
			deckMetallic:   0.52,
			emissiveFactor: 1.9,
		}
	case "arctic":
		pal = mhvbPalette{
			themeName:      "arctic",
			deckHex:        "#eef2f7",
			gripHex:        "#333c48",
			metalHex:       "#a8b4c4",
			chromeHex:      "#e8eff8",
			glowHex:        "#3ed6ff",
			dockHex:        "#cfd8e3",
			deckRoughness:  0.16,
			deckMetallic:   0.25,
			emissiveFactor: 2.0,
		}
	default: // cyber
		pal = mhvbPalette{
			themeName:      "cyber",
			deckHex:        "#1a1f29",
			gripHex:        "#111318",
			metalHex:       "#4a5566",
			chromeHex:      "#cfd8e4",
			glowHex:        "#00ecff",
			dockHex:        "#1b202a",
			deckRoughness:  0.28,
			deckMetallic:   0.58,
			emissiveFactor: 2.5,
		}
	}

	// Industrial preset uses heavy hazard yellow/black enamel when no explicit theme override is set.
	if preset == "industrial" && theme == "" {
		pal.deckHex = "#e5b21a"
		pal.gripHex = "#1a1c20"
		pal.metalHex = "#444b54"
		pal.glowHex = "#ff8c14"
		pal.deckRoughness = 0.52
		pal.deckMetallic = 0.35
	}
	if preset == "minimal" && theme == "" {
		pal.deckRoughness = 0.14
		pal.deckMetallic = 0.22
	}

	return pal
}

type mhvbMeshes struct {
	deck   *mhvbSubmesh
	grip   *mhvbSubmesh
	metal  *mhvbSubmesh
	chrome *mhvbSubmesh
	glow   *mhvbSubmesh
	dock   *mhvbSubmesh
}

func mhvbBuildModel(opts mhvbOptions) (*scenemodel.Built, mhvbReport, error) {
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mhvbReport{}, errors.New("gen mesh hoverboard: scale must be finite and > 0")
	}

	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mhvbDefaultPreset
	}
	switch preset {
	case "retro", "cyber", "racer", "industrial", "minimal", "dock":
	default:
		return nil, mhvbReport{}, fmt.Errorf("gen mesh hoverboard: unknown style %q", preset)
	}

	theme := strings.ToLower(strings.TrimSpace(opts.Theme))
	if theme != "" {
		switch theme {
		case "retro", "cyber", "racer", "stealth", "arctic":
		default:
			return nil, mhvbReport{}, fmt.Errorf("gen mesh hoverboard: unknown theme %q", theme)
		}
	}

	pal := mhvbResolvePalette(preset, theme)
	rng := mhvbNewRNG(opts.Seed)
	hasDock := opts.Dock || preset == "dock"

	ms := &mhvbMeshes{
		deck:   &mhvbSubmesh{},
		grip:   &mhvbSubmesh{},
		metal:  &mhvbSubmesh{},
		chrome: &mhvbSubmesh{},
		glow:   &mhvbSubmesh{},
		dock:   &mhvbSubmesh{},
	}

	// Board hover elevation above the charging dock when a dock is present.
	boardLift := 0.0
	if hasDock {
		boardLift = 0.21
	}

	switch preset {
	case "retro":
		mhvbBuildRetro(ms, rng, boardLift, opts.Glow, opts.Fins)
	case "cyber":
		mhvbBuildCyber(ms, rng, boardLift, opts.Glow, opts.Fins)
	case "racer":
		mhvbBuildRacer(ms, rng, boardLift, opts.Glow, opts.Fins)
	case "industrial":
		mhvbBuildIndustrial(ms, rng, boardLift, opts.Glow, opts.Fins)
	case "minimal":
		mhvbBuildMinimal(ms, rng, boardLift, opts.Glow, opts.Fins)
	case "dock":
		mhvbBuildCyber(ms, rng, boardLift, opts.Glow, opts.Fins)
	}

	if hasDock {
		dockWidth := 0.44
		dockLength := 0.96
		if preset == "industrial" {
			dockWidth = 0.68
			dockLength = 1.12
		} else if preset == "racer" {
			dockLength = 1.18
		}
		mhvbBuildChargingDock(ms, rng, dockWidth, dockLength, opts.Glow)
	}

	allSubmeshes := []*mhvbSubmesh{ms.deck, ms.grip, ms.metal, ms.chrome, ms.glow, ms.dock}

	// Apply uniform scale.
	if opts.Scale != 1.0 {
		s := float32(opts.Scale)
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].X *= s
				sm.positions[i].Y *= s
				sm.positions[i].Z *= s
			}
		}
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-12 {
		shift := float32(-minY)
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	deckRGB := mhvbMustParseHexLinear(pal.deckHex)
	gripRGB := mhvbMustParseHexLinear(pal.gripHex)
	metalRGB := mhvbMustParseHexLinear(pal.metalHex)
	chromeRGB := mhvbMustParseHexLinear(pal.chromeHex)
	glowRGB := mhvbMustParseHexLinear(pal.glowHex)
	dockRGB := mhvbMustParseHexLinear(pal.dockHex)

	deckMat := scenemodel.Material{
		Name:      "hoverboard_deck",
		BaseColor: math3d.Vec4{X: float32(deckRGB[0]), Y: float32(deckRGB[1]), Z: float32(deckRGB[2]), W: 1},
		Roughness: pal.deckRoughness,
		Metallic:  pal.deckMetallic,
	}
	gripMat := scenemodel.Material{
		Name:      "hoverboard_grip",
		BaseColor: math3d.Vec4{X: float32(gripRGB[0]), Y: float32(gripRGB[1]), Z: float32(gripRGB[2]), W: 1},
		Roughness: 0.86,
		Metallic:  0.05,
	}
	metalMat := scenemodel.Material{
		Name:      "hoverboard_metal",
		BaseColor: math3d.Vec4{X: float32(metalRGB[0]), Y: float32(metalRGB[1]), Z: float32(metalRGB[2]), W: 1},
		Roughness: 0.34,
		Metallic:  0.84,
	}
	chromeMat := scenemodel.Material{
		Name:      "hoverboard_chrome",
		BaseColor: math3d.Vec4{X: float32(chromeRGB[0]), Y: float32(chromeRGB[1]), Z: float32(chromeRGB[2]), W: 1},
		Roughness: 0.12,
		Metallic:  0.96,
	}
	glowMat := scenemodel.Material{
		Name:      "hoverboard_glow",
		BaseColor: math3d.Vec4{X: float32(glowRGB[0]), Y: float32(glowRGB[1]), Z: float32(glowRGB[2]), W: 1},
		Roughness: 0.15,
		Metallic:  0.08,
	}
	if opts.Glow {
		glowMat.Emissive = math3d.Vec3{
			X: float32(glowRGB[0] * pal.emissiveFactor),
			Y: float32(glowRGB[1] * pal.emissiveFactor),
			Z: float32(glowRGB[2] * pal.emissiveFactor),
		}
	} else {
		// Unlit tinted polycarbonate lens when glow is disabled.
		glowMat.BaseColor = math3d.Vec4{
			X: float32(glowRGB[0] * 0.28),
			Y: float32(glowRGB[1] * 0.28),
			Z: float32(glowRGB[2] * 0.28),
			W: 1,
		}
		glowMat.Roughness = 0.25
	}
	dockMat := scenemodel.Material{
		Name:      "hoverboard_dock",
		BaseColor: math3d.Vec4{X: float32(dockRGB[0]), Y: float32(dockRGB[1]), Z: float32(dockRGB[2]), W: 1},
		Roughness: 0.44,
		Metallic:  0.62,
	}

	type mhvbGroup struct {
		mesh *mhvbSubmesh
		mat  scenemodel.Material
	}
	groups := []mhvbGroup{
		{ms.deck, deckMat},
		{ms.grip, gripMat},
		{ms.metal, metalMat},
		{ms.chrome, chromeMat},
		{ms.glow, glowMat},
		{ms.dock, dockMat},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hoverboard")
	if err := root.AddChild(node); err != nil {
		return nil, mhvbReport{}, fmt.Errorf("gen mesh hoverboard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hoverboard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hoverboard",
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

	rep := mhvbReport{
		Preset:    preset,
		Theme:     pal.themeName,
		Scale:     opts.Scale,
		Glow:      opts.Glow,
		Fins:      opts.Fins,
		Dock:      hasDock,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mhvbCleanVec3(bMin),
		BoundsMax: mhvbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mhvbWriteGLB(outPath string, opts mhvbOptions) (mhvbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mhvbReport{}, errors.New("gen mesh hoverboard: output path is required")
	}

	built, rep, err := mhvbBuildModel(opts)
	if err != nil {
		return mhvbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mhvbReport{}, fmt.Errorf("gen mesh hoverboard: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mhvbReport{}, fmt.Errorf("gen mesh hoverboard: mkdir: %w", err)
	}
	if err := mhvbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mhvbReport{}, fmt.Errorf("gen mesh hoverboard: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Preset Builders
// ============================================================================

type mhvbDeckStation struct {
	z     float64
	halfW float64
	y     float64
	thick float64
	bevel float64
}

func mhvbBuildRetro(ms *mhvbMeshes, rng *mhvbRNG, yBase float64, glow, fins bool) {
	// Classic 1980s rounded skateboard/hoverboard deck with an angled rear kicktail.
	stations := []mhvbDeckStation{
		{z: -0.43, halfW: 0.065, y: yBase + 0.088, thick: 0.020, bevel: 0.008},
		{z: -0.38, halfW: 0.108, y: yBase + 0.072, thick: 0.024, bevel: 0.009},
		{z: -0.29, halfW: 0.122, y: yBase + 0.044, thick: 0.028, bevel: 0.010},
		{z: -0.18, halfW: 0.126, y: yBase + 0.036, thick: 0.030, bevel: 0.010},
		{z: 0.00, halfW: 0.122, y: yBase + 0.036, thick: 0.030, bevel: 0.010},
		{z: 0.18, halfW: 0.126, y: yBase + 0.036, thick: 0.030, bevel: 0.010},
		{z: 0.30, halfW: 0.114, y: yBase + 0.040, thick: 0.026, bevel: 0.009},
		{z: 0.38, halfW: 0.082, y: yBase + 0.048, thick: 0.022, bevel: 0.008},
		{z: 0.42, halfW: 0.044, y: yBase + 0.054, thick: 0.018, bevel: 0.007},
	}
	ms.deck.addProfileDeck(stations)

	// Protective rubber nose & tail bumper trims.
	ms.grip.addBox(0, yBase+0.054, 0.425, 0.082, 0.018, 0.014)
	ms.grip.addOrientedBox(
		[3]float64{0, yBase + 0.090, -0.434},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.94, 0.34},
		[3]float64{0, -0.34, 0.94},
		0.115, 0.018, 0.016,
	)

	// Dual recessed grip-tape foot pads (front & rear).
	jitter := (rng.float64() - 0.5) * 0.004
	ms.grip.addBox(0, yBase+0.053, 0.16+jitter, 0.185, 0.006, 0.20)
	ms.grip.addBox(0, yBase+0.053, -0.14-jitter, 0.185, 0.006, 0.18)

	// Iconic angled front foot strap (chrome mounting plates + curved arch).
	ms.chrome.addBox(-0.082, yBase+0.057, 0.17, 0.022, 0.008, 0.048)
	ms.chrome.addBox(0.082, yBase+0.057, 0.17, 0.022, 0.008, 0.048)
	ms.chrome.addArchStrap(0, yBase+0.058, 0.17, 0.164, 0.052, 0.044, 0.007, 12)

	// Retro side accent pinstripes.
	if glow {
		for _, sx := range []float64{-1, 1} {
			ms.glow.addBox(sx*0.125, yBase+0.037, 0.0, 0.007, 0.008, 0.46)
		}
	}

	// Dual circular underside anti-grav hover pads (fore and aft).
	for _, zPos := range []float64{-0.20, 0.21} {
		mhvbAddRepulsorPad(ms, 0, yBase+0.012, zPos, 0.092, 0.024, glow)
	}

	// Rear booster bar under kicktail.
	ms.metal.addCylinder(0, yBase+0.046, -0.36, 0.018, 0.016, 0.055, 14, 'z')
	ms.chrome.addBox(0, yBase+0.062, -0.35, 0.09, 0.010, 0.024)
	if glow {
		ms.glow.addTorusRing(0, yBase+0.046, -0.388, 0.014, 0.004, 14, 8, 'z')
	}

	if fins {
		for _, sx := range []float64{-1, 1} {
			ms.deck.addSweptFin(sx, -0.34, yBase+0.068, 0.14, 0.095, 0.05, 0.24, 0.008)
			if glow {
				ms.glow.addSweptFin(sx, -0.34, yBase+0.072, 0.11, 0.014, 0.04, 0.24, 0.010)
			}
		}
	}
}

func mhvbBuildCyber(ms *mhvbMeshes, rng *mhvbRNG, yBase float64, glow, fins bool) {
	// Sleek angular carbon-fiber cyberpunk grav-board with split nose intake.
	stations := []mhvbDeckStation{
		{z: -0.46, halfW: 0.095, y: yBase + 0.048, thick: 0.028, bevel: 0.010},
		{z: -0.34, halfW: 0.132, y: yBase + 0.042, thick: 0.032, bevel: 0.012},
		{z: -0.14, halfW: 0.138, y: yBase + 0.038, thick: 0.032, bevel: 0.012},
		{z: 0.08, halfW: 0.130, y: yBase + 0.038, thick: 0.030, bevel: 0.012},
		{z: 0.24, halfW: 0.136, y: yBase + 0.040, thick: 0.030, bevel: 0.011},
		{z: 0.34, halfW: 0.122, y: yBase + 0.044, thick: 0.026, bevel: 0.010},
	}
	ms.deck.addProfileDeck(stations)

	// Split nose intake: twin forward prongs flanking a central intake channel.
	for _, sx := range []float64{-1, 1} {
		prong := []mhvbDeckStation{
			{z: 0.32, halfW: 0.042, y: yBase + 0.044, thick: 0.025, bevel: 0.008},
			{z: 0.42, halfW: 0.032, y: yBase + 0.050, thick: 0.020, bevel: 0.007},
			{z: 0.48, halfW: 0.014, y: yBase + 0.056, thick: 0.014, bevel: 0.005},
		}
		ms.deck.addProfileDeckOffsetX(prong, sx*0.072)
		ms.chrome.addBox(sx*0.046, yBase+0.048, 0.39, 0.008, 0.016, 0.11)
	}
	// Recessed nose intake grille and central splitter vane.
	ms.metal.addBox(0, yBase+0.043, 0.36, 0.068, 0.018, 0.06)
	ms.chrome.addBox(0, yBase+0.047, 0.39, 0.008, 0.016, 0.08)
	if glow {
		ms.glow.addBox(0, yBase+0.044, 0.395, 0.056, 0.008, 0.012)
	}

	// Hex-accented front & rear grip pads + subtle seed-based micro-tread bars.
	ms.grip.addBox(0, yBase+0.056, 0.16, 0.19, 0.006, 0.20)
	ms.grip.addBox(0, yBase+0.056, -0.18, 0.19, 0.006, 0.21)
	treadShift := (rng.float64() - 0.5) * 0.006
	for i := 0; i < 4; i++ {
		z := -0.04 + float64(i)*0.032 + treadShift
		ms.metal.addBox(0, yBase+0.055, z, 0.14, 0.004, 0.010)
	}

	// Chrome magnetic toe hooks.
	for _, zPos := range []float64{0.21, -0.22} {
		ms.chrome.addArchStrap(0, yBase+0.058, zPos, 0.145, 0.040, 0.026, 0.006, 10)
	}

	// Neon side rail strips running along both bevels.
	if glow {
		for _, sx := range []float64{-1, 1} {
			ms.glow.addBox(sx*0.136, yBase+0.040, -0.06, 0.009, 0.010, 0.62)
			ms.glow.addBox(sx*0.106, yBase+0.049, 0.38, 0.008, 0.008, 0.14)
		}
	}

	// Underside dual anti-grav repulsor discs.
	mhvbAddRepulsorPad(ms, 0, yBase+0.014, 0.19, 0.086, 0.022, glow)
	mhvbAddRepulsorPad(ms, 0, yBase+0.014, -0.18, 0.086, 0.022, glow)

	// Dual vectored ion-thrusters at the rear.
	for _, sx := range []float64{-1, 1} {
		mhvbAddThrusterPod(ms, sx*0.072, yBase+0.032, -0.44, 0.028, 0.11, glow)
	}

	if fins {
		for _, sx := range []float64{-1, 1} {
			ms.deck.addSweptFin(sx, -0.38, yBase+0.058, 0.18, 0.11, 0.065, 0.28, 0.009)
			ms.chrome.addSweptFin(sx, -0.37, yBase+0.058, 0.04, 0.095, 0.02, 0.28, 0.011)
			if glow {
				ms.glow.addSweptFin(sx, -0.39, yBase+0.064, 0.14, 0.012, 0.05, 0.28, 0.011)
			}
		}
	}
}

func mhvbBuildRacer(ms *mhvbMeshes, rng *mhvbRNG, yBase float64, glow, fins bool) {
	// Long aerodynamic competitive hover-racer board with needle nose.
	stations := []mhvbDeckStation{
		{z: -0.58, halfW: 0.088, y: yBase + 0.052, thick: 0.032, bevel: 0.010},
		{z: -0.40, halfW: 0.138, y: yBase + 0.046, thick: 0.036, bevel: 0.012},
		{z: -0.14, halfW: 0.144, y: yBase + 0.042, thick: 0.034, bevel: 0.012},
		{z: 0.14, halfW: 0.132, y: yBase + 0.042, thick: 0.032, bevel: 0.012},
		{z: 0.36, halfW: 0.094, y: yBase + 0.045, thick: 0.026, bevel: 0.010},
		{z: 0.52, halfW: 0.044, y: yBase + 0.050, thick: 0.018, bevel: 0.007},
		{z: 0.60, halfW: 0.012, y: yBase + 0.054, thick: 0.012, bevel: 0.004},
	}
	ms.deck.addProfileDeck(stations)

	// Nose aerodynamic canard winglets.
	for _, sx := range []float64{-1, 1} {
		ms.metal.addOrientedBox(
			[3]float64{sx * 0.086, yBase + 0.048, 0.44},
			[3]float64{0.92, 0, -sx * 0.39},
			[3]float64{0, 1, 0},
			[3]float64{sx * 0.39, 0, 0.92},
			0.068, 0.007, 0.038,
		)
	}

	// Grip pads and articulated magnetic racing foot clamps (front & rear).
	ms.grip.addBox(0, yBase+0.060, 0.16, 0.185, 0.006, 0.22)
	ms.grip.addBox(0, yBase+0.060, -0.22, 0.195, 0.006, 0.24)
	for _, zPos := range []float64{0.18, -0.20} {
		ms.chrome.addArchStrap(0, yBase+0.062, zPos, 0.165, 0.054, 0.036, 0.007, 12)
		ms.metal.addBox(-0.086, yBase+0.066, zPos, 0.018, 0.016, 0.052)
		ms.metal.addBox(0.086, yBase+0.066, zPos, 0.018, 0.016, 0.052)
	}

	// Central underside grav-keel + dual high-output repulsor discs.
	ms.metal.addBox(0, yBase+0.022, 0.04, 0.052, 0.022, 0.68)
	mhvbAddRepulsorPad(ms, 0, yBase+0.014, 0.24, 0.078, 0.022, glow)
	mhvbAddRepulsorPad(ms, 0, yBase+0.014, -0.24, 0.084, 0.022, glow)

	// Twin outboard rear turbine pods on structural pylons.
	podOffset := 0.165 + (rng.float64()-0.5)*0.004
	for _, sx := range []float64{-1, 1} {
		ms.metal.addBox(sx*0.135, yBase+0.046, -0.44, 0.072, 0.014, 0.14)
		mhvbAddThrusterPod(ms, sx*podOffset, yBase+0.048, -0.48, 0.042, 0.24, glow)
		// Turbine front intake cone.
		ms.chrome.addCylinder(sx*podOffset, yBase+0.048, -0.35, 0.022, 0.005, 0.04, 14, 'z')
	}

	// Built-in racing stabilizer tailfins.
	for _, sx := range []float64{-1, 1} {
		ms.deck.addSweptFin(sx, -0.46, yBase+0.064, 0.22, 0.125, 0.08, 0.30, 0.009)
		if glow {
			ms.glow.addBox(sx*0.138, yBase+0.046, -0.08, 0.008, 0.009, 0.56)
		}
	}

	// Extra dorsal winglet stabilizers when -fins is enabled.
	if fins {
		ms.deck.addSweptFin(0, -0.50, yBase+0.068, 0.24, 0.14, 0.09, 0.0, 0.008)
		for _, sx := range []float64{-1, 1} {
			ms.chrome.addSweptFin(sx, -0.52, yBase+0.085, 0.16, 0.07, 0.05, 0.55, 0.007)
		}
	}
}

func mhvbBuildIndustrial(ms *mhvbMeshes, rng *mhvbRNG, yBase float64, glow, fins bool) {
	// Heavy yellow/black utility cargo grav-pallet/skimmer.
	stations := []mhvbDeckStation{
		{z: -0.52, halfW: 0.24, y: yBase + 0.056, thick: 0.052, bevel: 0.014},
		{z: -0.44, halfW: 0.28, y: yBase + 0.056, thick: 0.056, bevel: 0.014},
		{z: 0.00, halfW: 0.28, y: yBase + 0.056, thick: 0.056, bevel: 0.014},
		{z: 0.44, halfW: 0.28, y: yBase + 0.056, thick: 0.056, bevel: 0.014},
		{z: 0.52, halfW: 0.24, y: yBase + 0.056, thick: 0.052, bevel: 0.014},
	}
	ms.deck.addProfileDeck(stations)

	// Heavy protective hazard bumpers front, rear, and sides.
	ms.grip.addBox(0, yBase+0.056, 0.535, 0.46, 0.044, 0.032)
	ms.grip.addBox(0, yBase+0.056, -0.535, 0.46, 0.044, 0.032)
	for _, sx := range []float64{-1, 1} {
		ms.grip.addBox(sx*0.292, yBase+0.056, 0, 0.026, 0.042, 0.86)
		// Metallic bumper guard rails.
		ms.metal.addBox(sx*0.305, yBase+0.056, 0, 0.010, 0.018, 0.80)
	}

	// Ribbed anti-slip cargo deck tread plates.
	ms.grip.addBox(0, yBase+0.086, 0, 0.46, 0.008, 0.86)
	ribShift := (rng.float64() - 0.5) * 0.005
	for i := -3; i <= 3; i++ {
		z := float64(i)*0.11 + ribShift
		ms.metal.addBox(0, yBase+0.091, z, 0.42, 0.005, 0.016)
	}

	// Four corner chrome cargo tie-down brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.chrome.addBox(sx*0.23, yBase+0.092, sz*0.41, 0.036, 0.016, 0.036)
			ms.chrome.addTorusRing(sx*0.23, yBase+0.104, sz*0.41, 0.014, 0.004, 10, 6, 'y')
		}
	}

	// Rear operator tow/control handle bar.
	ms.metal.addBox(-0.18, yBase+0.105, -0.49, 0.018, 0.055, 0.018)
	ms.metal.addBox(0.18, yBase+0.105, -0.49, 0.018, 0.055, 0.018)
	ms.chrome.addBox(0, yBase+0.132, -0.49, 0.38, 0.018, 0.018)

	// Quad corner repulsor discs in armored housings.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhvbAddRepulsorPad(ms, sx*0.165, yBase+0.016, sz*0.32, 0.092, 0.028, glow)
		}
	}

	// Corner beacon strips.
	if glow {
		for _, sx := range []float64{-1, 1} {
			ms.glow.addBox(sx*0.285, yBase+0.072, 0.43, 0.014, 0.012, 0.07)
			ms.glow.addBox(sx*0.285, yBase+0.072, -0.43, 0.014, 0.012, 0.07)
		}
	}

	if fins {
		for _, sx := range []float64{-1, 1} {
			ms.metal.addSweptFin(sx, -0.46, yBase+0.088, 0.16, 0.11, 0.04, 0.12, 0.012)
		}
	}
}

func mhvbBuildMinimal(ms *mhvbMeshes, rng *mhvbRNG, yBase float64, glow, fins bool) {
	// Sleek white ceramic/titanium luxury personal grav-glider.
	stations := []mhvbDeckStation{
		{z: -0.44, halfW: 0.042, y: yBase + 0.044, thick: 0.016, bevel: 0.007},
		{z: -0.35, halfW: 0.105, y: yBase + 0.040, thick: 0.022, bevel: 0.009},
		{z: -0.18, halfW: 0.138, y: yBase + 0.036, thick: 0.024, bevel: 0.010},
		{z: 0.02, halfW: 0.142, y: yBase + 0.036, thick: 0.024, bevel: 0.010},
		{z: 0.22, halfW: 0.128, y: yBase + 0.038, thick: 0.022, bevel: 0.009},
		{z: 0.36, halfW: 0.088, y: yBase + 0.042, thick: 0.018, bevel: 0.008},
		{z: 0.44, halfW: 0.036, y: yBase + 0.046, thick: 0.014, bevel: 0.006},
	}
	ms.deck.addProfileDeck(stations)

	// Flush seamless grip inlays.
	inlayJitter := (rng.float64() - 0.5) * 0.003
	ms.grip.addBox(0, yBase+0.049, 0.15+inlayJitter, 0.16, 0.003, 0.21)
	ms.grip.addBox(0, yBase+0.049, -0.15-inlayJitter, 0.16, 0.003, 0.21)

	// Minimalist flush titanium foot-alignment bars.
	ms.chrome.addBox(0, yBase+0.051, 0.0, 0.18, 0.004, 0.010)
	ms.chrome.addBox(0, yBase+0.051, 0.28, 0.10, 0.004, 0.008)
	ms.chrome.addBox(0, yBase+0.051, -0.28, 0.10, 0.004, 0.008)

	// Concealed low-profile underside titanium repulsor plates.
	mhvbAddRepulsorPad(ms, 0, yBase+0.018, 0.18, 0.084, 0.014, glow)
	mhvbAddRepulsorPad(ms, 0, yBase+0.018, -0.18, 0.084, 0.014, glow)

	// Subtle continuous glowing edge halo tracing the board's perimeter.
	if glow {
		for i := 0; i < len(stations)-1; i++ {
			a, b := stations[i], stations[i+1]
			midZ := 0.5 * (a.z + b.z)
			midY := 0.5 * (a.y + b.y)
			midX := 0.5 * (a.halfW + b.halfW)
			dz := b.z - a.z
			dx := b.halfW - a.halfW
			segLen := math.Hypot(dx, dz)
			for _, sx := range []float64{-1, 1} {
				fwd := [3]float64{sx * dx / segLen, 0, dz / segLen}
				right := [3]float64{fwd[2], 0, -fwd[0]}
				ms.glow.addOrientedBox(
					[3]float64{sx * (midX + 0.003), midY, midZ},
					right,
					[3]float64{0, 1, 0},
					fwd,
					0.006, 0.006, segLen,
				)
			}
		}
	}

	if fins {
		for _, sx := range []float64{-1, 1} {
			ms.deck.addSweptFin(sx, -0.34, yBase+0.052, 0.15, 0.082, 0.055, 0.22, 0.007)
		}
	}
}

func mhvbBuildChargingDock(ms *mhvbMeshes, rng *mhvbRNG, width, length float64, glow bool) {
	// Weighted beveled base plate sitting on y=0.
	stations := []mhvbDeckStation{
		{z: -length * 0.50, halfW: width * 0.36, y: 0.024, thick: 0.048, bevel: 0.016},
		{z: -length * 0.36, halfW: width * 0.50, y: 0.024, thick: 0.048, bevel: 0.016},
		{z: length * 0.36, halfW: width * 0.50, y: 0.024, thick: 0.048, bevel: 0.016},
		{z: length * 0.50, halfW: width * 0.36, y: 0.024, thick: 0.048, bevel: 0.016},
	}
	ms.dock.addProfileDeck(stations)

	// Non-slip rubber base feet at four corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ms.grip.addBox(sx*width*0.34, 0.004, sz*length*0.34, 0.065, 0.008, 0.085)
		}
	}

	// Recessed inductive emitter pads (fore & aft) aligned with the board's repulsors.
	padOffset := length * 0.22
	for _, zPos := range []float64{-padOffset, padOffset} {
		ms.metal.addCylinder(0, 0.054, zPos, 0.105, 0.095, 0.016, 18, 'y')
		ms.chrome.addCylinder(0, 0.064, zPos, 0.042, 0.038, 0.008, 14, 'y')
		if glow {
			ms.glow.addTorusRing(0, 0.066, zPos, 0.078, 0.007, 20, 8, 'y')
		}
	}

	// Twin angled magnetic containment cradle pillars on left and right sides.
	pillarZ := (rng.float64() - 0.5) * 0.01
	for _, sx := range []float64{-1, 1} {
		ms.dock.addOrientedBox(
			[3]float64{sx * (width * 0.42), 0.115, pillarZ},
			[3]float64{0.94, sx * 0.34, 0},
			[3]float64{-sx * 0.34, 0.94, 0},
			[3]float64{0, 0, 1},
			0.026, 0.15, 0.14,
		)
		ms.chrome.addBox(sx*(width*0.39), 0.182, pillarZ, 0.018, 0.014, 0.12)
		if glow {
			ms.glow.addBox(sx*(width*0.38), 0.115, pillarZ, 0.008, 0.11, 0.016)
		}
	}

	// Central dock perimeter energy rail.
	if glow {
		for _, sx := range []float64{-1, 1} {
			ms.glow.addBox(sx*(width*0.49), 0.034, 0, 0.008, 0.008, length*0.66)
		}
	}
}

func mhvbAddRepulsorPad(ms *mhvbMeshes, cx, cy, cz, radius, height float64, glow bool) {
	// Outer metallic housing disc.
	ms.metal.addCylinder(cx, cy, cz, radius, radius*0.92, height, 18, 'y')
	// Inner recessed chrome emitter core.
	ms.chrome.addCylinder(cx, cy-height*0.35, cz, radius*0.42, radius*0.32, height*0.55, 14, 'y')
	// Glowing anti-grav repulsor ring.
	ms.glow.addTorusRing(cx, cy-height*0.48, cz, radius*0.74, radius*0.10, 20, 8, 'y')
	if glow {
		ms.glow.addTorusRing(cx, cy-height*0.52, cz, radius*0.36, radius*0.06, 16, 6, 'y')
	}
}

func mhvbAddThrusterPod(ms *mhvbMeshes, cx, cy, cz, radius, length float64, glow bool) {
	// Main metallic turbine nacelle aligned along Z.
	ms.metal.addCylinder(cx, cy, cz, radius*0.86, radius, length, 16, 'z')
	// Chrome nozzle collar at the rear (-Z).
	nozzleZ := cz - length*0.50
	ms.chrome.addCylinder(cx, cy, nozzleZ-0.014, radius*0.76, radius*0.88, 0.028, 16, 'z')
	// Emissive ion exhaust ring.
	ms.glow.addTorusRing(cx, cy, nozzleZ-0.026, radius*0.66, radius*0.12, 16, 8, 'z')
	if glow {
		ms.glow.addCylinder(cx, cy, nozzleZ-0.018, radius*0.42, radius*0.35, 0.014, 12, 'z')
	}
}

// ============================================================================
// Procedural Mesh Builder Helpers
// ============================================================================

type mhvbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhvbSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mhvbNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhvbSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mhvbSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mhvbSubmesh) addFlatQuad(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
	nx, ny, nz := mhvbCross3(e1[0], e1[1], e1[2], e2[0], e2[1], e2[2])
	if nx*nx+ny*ny+nz*nz < 1e-18 {
		return
	}
	v0 := m.addVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	v1 := m.addVertex(p1[0], p1[1], p1[2], nx, ny, nz, uScale, 0)
	v2 := m.addVertex(p2[0], p2[1], p2[2], nx, ny, nz, uScale, vScale)
	v3 := m.addVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vScale)
	m.addQuad(v0, v1, v2, v3)
}

func (m *mhvbSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx, sy, sz,
	)
}

func (m *mhvbSubmesh) addOrientedBox(center, right, up, fwd [3]float64, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			center[0] + right[0]*lx + up[0]*ly + fwd[0]*lz,
			center[1] + right[1]*lx + up[1]*ly + fwd[1]*lz,
			center[2] + right[2]*lx + up[2]*ly + fwd[2]*lz,
		}
	}
	// +Y top
	m.addFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), sx, sz)
	// -Y bottom
	m.addFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), sx, sz)
	// +Z front
	m.addFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), sx, sy)
	// -Z back
	m.addFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), sx, sy)
	// +X right
	m.addFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), sz, sy)
	// -X left
	m.addFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), sz, sy)
}

func (m *mhvbSubmesh) addProfileDeck(stations []mhvbDeckStation) {
	m.addProfileDeckOffsetX(stations, 0)
}

// addProfileDeckOffsetX builds a closed, beveled 8-point cross-section hull extruded along stations.
func (m *mhvbSubmesh) addProfileDeckOffsetX(stations []mhvbDeckStation, offsetX float64) {
	if len(stations) < 2 {
		return
	}
	ring := func(s mhvbDeckStation) [8][3]float64 {
		ht := s.thick * 0.5
		bev := math.Min(s.bevel, math.Min(s.halfW*0.45, ht*0.65))
		iw := math.Max(0.002, s.halfW-bev)
		ih := math.Max(0.002, ht-bev*0.6)
		// Clockwise around the cross-section when viewed from +Z so outward normals point out.
		return [8][3]float64{
			{offsetX - iw, s.y + ht, s.z},      // 0: top-left inner
			{offsetX + iw, s.y + ht, s.z},      // 1: top-right inner
			{offsetX + s.halfW, s.y + ih, s.z}, // 2: right-upper
			{offsetX + s.halfW, s.y - ih, s.z}, // 3: right-lower
			{offsetX + iw, s.y - ht, s.z},      // 4: bottom-right inner
			{offsetX - iw, s.y - ht, s.z},      // 5: bottom-left inner
			{offsetX - s.halfW, s.y - ih, s.z}, // 6: left-lower
			{offsetX - s.halfW, s.y + ih, s.z}, // 7: left-upper
		}
	}

	rings := make([][8][3]float64, len(stations))
	for i, s := range stations {
		rings[i] = ring(s)
	}

	// Side strips between adjacent stations.
	for i := 0; i < len(rings)-1; i++ {
		r0, r1 := rings[i], rings[i+1]
		dz := math.Abs(stations[i+1].z - stations[i].z)
		for k := 0; k < 8; k++ {
			kn := (k + 1) % 8
			m.addFlatQuad(r0[k], r1[k], r1[kn], r0[kn], dz, 0.25)
		}
	}

	// Rear cap (-Z, station 0).
	m.addConvexCap(rings[0][:], false)
	// Front cap (+Z, last station).
	m.addConvexCap(rings[len(rings)-1][:], true)
}

func (m *mhvbSubmesh) addConvexCap(pts [][3]float64, flip bool) {
	if len(pts) < 3 {
		return
	}
	var cx, cy, cz float64
	for _, p := range pts {
		cx += p[0]
		cy += p[1]
		cz += p[2]
	}
	inv := 1.0 / float64(len(pts))
	cx *= inv
	cy *= inv
	cz *= inv

	e1 := [3]float64{pts[1][0] - pts[0][0], pts[1][1] - pts[0][1], pts[1][2] - pts[0][2]}
	e2 := [3]float64{pts[2][0] - pts[0][0], pts[2][1] - pts[0][1], pts[2][2] - pts[0][2]}
	nx, ny, nz := mhvbCross3(e1[0], e1[1], e1[2], e2[0], e2[1], e2[2])
	if flip {
		nx, ny, nz = -nx, -ny, -nz
	}
	centerIdx := m.addVertex(cx, cy, cz, nx, ny, nz, 0.5, 0.5)
	ringIdx := make([]uint32, len(pts))
	for i, p := range pts {
		ringIdx[i] = m.addVertex(p[0], p[1], p[2], nx, ny, nz, p[0]+0.5, p[1]+0.5)
	}
	for i := 0; i < len(pts); i++ {
		in := (i + 1) % len(pts)
		if flip {
			m.addTri(centerIdx, ringIdx[in], ringIdx[i])
		} else {
			m.addTri(centerIdx, ringIdx[i], ringIdx[in])
		}
	}
}

func (m *mhvbSubmesh) addCylinder(cx, cy, cz, rBottom, rTop, height float64, segs int, axis byte) {
	if segs < 6 {
		segs = 6
	}
	hh := height * 0.5

	toWorld := func(lx, ly, lz float64) [3]float64 {
		if axis == 'z' {
			// Local Y maps to +Z, local Z maps to -Y.
			return [3]float64{cx + lx, cy - lz, cz + ly}
		}
		return [3]float64{cx + lx, cy + ly, cz + lz}
	}
	normToWorld := func(nx, ny, nz float64) (float64, float64, float64) {
		if axis == 'z' {
			return nx, -nz, ny
		}
		return nx, ny, nz
	}

	dr := rBottom - rTop
	slopeLen := math.Hypot(height, dr)
	nySlope := dr / slopeLen
	nrSlope := height / slopeLen

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pB0 := toWorld(c0*rBottom, -hh, s0*rBottom)
		pB1 := toWorld(c1*rBottom, -hh, s1*rBottom)
		pT1 := toWorld(c1*rTop, hh, s1*rTop)
		pT0 := toWorld(c0*rTop, hh, s0*rTop)

		nx0, ny0, nz0 := normToWorld(c0*nrSlope, nySlope, s0*nrSlope)
		nx1, ny1, nz1 := normToWorld(c1*nrSlope, nySlope, s1*nrSlope)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := m.addVertex(pB0[0], pB0[1], pB0[2], nx0, ny0, nz0, u0, 0)
		v1 := m.addVertex(pB1[0], pB1[1], pB1[2], nx1, ny1, nz1, u1, 0)
		v2 := m.addVertex(pT1[0], pT1[1], pT1[2], nx1, ny1, nz1, u1, 1)
		v3 := m.addVertex(pT0[0], pT0[1], pT0[2], nx0, ny0, nz0, u0, 1)
		m.addQuad(v0, v3, v2, v1)
	}

	// Top cap (+local Y).
	if rTop > 1e-6 {
		tnx, tny, tnz := normToWorld(0, 1, 0)
		tc := toWorld(0, hh, 0)
		cIdx := m.addVertex(tc[0], tc[1], tc[2], tnx, tny, tnz, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			p := toWorld(c*rTop, hh, s*rTop)
			ring[i] = m.addVertex(p[0], p[1], p[2], tnx, tny, tnz, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[(i+1)%segs], ring[i])
		}
	}

	// Bottom cap (-local Y).
	if rBottom > 1e-6 {
		bnx, bny, bnz := normToWorld(0, -1, 0)
		bc := toWorld(0, -hh, 0)
		cIdx := m.addVertex(bc[0], bc[1], bc[2], bnx, bny, bnz, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			p := toWorld(c*rBottom, -hh, s*rBottom)
			ring[i] = m.addVertex(p[0], p[1], p[2], bnx, bny, bnz, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i], ring[(i+1)%segs])
		}
	}
}

func (m *mhvbSubmesh) addTorusRing(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int, axis byte) {
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 6 {
		minSegs = 6
	}

	toWorld := func(lx, ly, lz float64) [3]float64 {
		if axis == 'z' {
			return [3]float64{cx + lx, cy - lz, cz + ly}
		}
		return [3]float64{cx + lx, cy + ly, cz + lz}
	}
	normToWorld := func(nx, ny, nz float64) (float64, float64, float64) {
		if axis == 'z' {
			return nx, -nz, ny
		}
		return nx, ny, nz
	}

	baseIdx := uint32(len(m.positions))
	stride := uint32(minSegs + 1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			r := majorR + minorR*cp
			p := toWorld(ct*r, minorR*sp, st*r)
			nx, ny, nz := normToWorld(ct*cp, sp, st*cp)
			m.addVertex(p[0], p[1], p[2], nx, ny, nz, u, v)
		}
	}

	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			r0 := baseIdx + uint32(i)*stride + uint32(j)
			r1 := baseIdx + uint32(i+1)*stride + uint32(j)
			m.addQuad(r0, r0+1, r1+1, r1)
		}
	}
}

func (m *mhvbSubmesh) addArchStrap(cx, cy, cz, width, height, depth, thickness float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rx := width * 0.5
	ry := height
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)

		x0, y0 := -math.Cos(a0)*rx, math.Sin(a0)*ry
		x1, y1 := -math.Cos(a1)*rx, math.Sin(a1)*ry
		segLen := math.Hypot(x1-x0, y1-y0)
		tx, ty := (x1-x0)/segLen, (y1-y0)/segLen
		nx, ny := -ty, tx

		center := [3]float64{cx + 0.5*(x0+x1), cy + 0.5*(y0+y1), cz}
		_ = am
		m.addOrientedBox(
			center,
			[3]float64{tx, ty, 0},
			[3]float64{nx, ny, 0},
			[3]float64{0, 0, 1},
			segLen*1.04, thickness, depth,
		)
	}
}

func (m *mhvbSubmesh) addSweptFin(xSign, zBase, yBase, length, height, sweep, cant, thickness float64) {
	xBase := xSign * 0.11
	if xSign == 0 {
		xBase = 0
	}
	cDir := xSign * cant
	// Fin quadrilateral corners: root-front, root-rear, tip-rear, tip-front.
	rf := [3]float64{xBase, yBase, zBase + length*0.45}
	rr := [3]float64{xBase, yBase, zBase - length*0.55}
	tr := [3]float64{xBase + cDir*height, yBase + height, zBase - length*0.55 - sweep}
	tf := [3]float64{xBase + cDir*height, yBase + height, zBase + length*0.10 - sweep}

	ht := thickness * 0.5
	off := func(p [3]float64, dx float64) [3]float64 {
		return [3]float64{p[0] + dx, p[1], p[2]}
	}
	rfL, rrL, trL, tfL := off(rf, -ht), off(rr, -ht), off(tr, -ht), off(tf, -ht)
	rfR, rrR, trR, tfR := off(rf, ht), off(rr, ht), off(tr, ht), off(tf, ht)

	// Left and right faces.
	m.addFlatQuad(rrL, rfL, tfL, trL, length, height)
	m.addFlatQuad(rfR, rrR, trR, tfR, length, height)
	// Leading edge, trailing edge, tip, root.
	m.addFlatQuad(rfL, rfR, tfR, tfL, thickness, height)
	m.addFlatQuad(rrR, rrL, trL, trR, thickness, height)
	m.addFlatQuad(tfL, tfR, trR, trL, thickness, length)
	m.addFlatQuad(rrL, rrR, rfR, rfL, thickness, length)
}

// ============================================================================
// Math, Color, PRNG & Atomic IO Helpers
// ============================================================================

type mhvbRNG struct {
	state uint64
}

func mhvbNewRNG(seed int64) *mhvbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mhvbRNG{state: s}
}

func (r *mhvbRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mhvbRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mhvbCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mhvbNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mhvbCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mhvbCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhvbCleanZero(v[0]), mhvbCleanZero(v[1]), mhvbCleanZero(v[2])}
}

func mhvbMustParseHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mhvbSRGBToLinear(float64(r) / 255.0),
		mhvbSRGBToLinear(float64(g) / 255.0),
		mhvbSRGBToLinear(float64(b) / 255.0),
	}
}

func mhvbSRGBToLinear(c float64) float64 {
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

func mhvbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhoverboard-*.tmp")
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
