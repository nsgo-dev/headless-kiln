package meshga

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

var MeshgachaponCommand = &clikit.Command{
	Name:    "meshgachapon",
	Summary: "Generate procedural Japanese gachapon capsule-toy dispenser and gumball machine GLBs (bank, single, gumball, triple, mini, cyber)",
	Define:  mgchDefine,
}

const (
	mgchDefaultPreset   = "bank"
	mgchDefaultScale    = 1.0
	mgchDefaultCols     = 3
	mgchDefaultCapsules = 14
	mgchDefaultSeed     = int64(1)

	mgchMinScale    = 0.05
	mgchMaxScale    = 20.0
	mgchMinCols     = 1
	mgchMaxCols     = 4
	mgchMinCapsules = 6
	mgchMaxCapsules = 24
)

type mgchOptions struct {
	Preset   string
	Scale    float64
	Cols     int
	ColsSet  bool
	Capsules int
	Color    string
	Seed     int64
}

type mgchReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Cols      int        `json:"cols"`
	Capsules  int        `json:"capsules"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgchResult struct {
	clikit.Result
	mgchReport
}

func mgchDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		cols     int
		capsules int
		color    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mgchDefaultPreset, "dispenser `style`: bank, single, gumball, triple, mini, or cyber")
	fs.Float64Var(&scale, "scale", mgchDefaultScale, "uniform scale `multiplier` (0.05..20)")
	fs.IntVar(&cols, "cols", mgchDefaultCols, "side-by-side gacha `columns` (1..4)")
	fs.IntVar(&capsules, "capsules", mgchDefaultCapsules, "visible prize `capsules` or gumballs per hopper (6..24)")
	fs.StringVar(&color, "color", "", "cabinet `color` theme: white, red, yellow, pink, blue, or cyber (empty uses style default)")
	fs.Int64Var(&seed, "seed", mgchDefaultSeed, "deterministic PRNG `seed` for capsule packing and dial variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gachapon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gachapon needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "bank", "single", "gumball", "triple", "mini", "cyber":
		default:
			return clikit.Usagef("-style must be bank, single, gumball, triple, mini, or cyber, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mgchMinScale || scale > mgchMaxScale {
			return clikit.Usagef("-scale must be finite and in [%v, %v], got %v", mgchMinScale, mgchMaxScale, scale)
		}
		if cols < mgchMinCols || cols > mgchMaxCols {
			return clikit.Usagef("-cols must be in [%d, %d], got %d", mgchMinCols, mgchMaxCols, cols)
		}
		if capsules < mgchMinCapsules || capsules > mgchMaxCapsules {
			return clikit.Usagef("-capsules must be in [%d, %d], got %d", mgchMinCapsules, mgchMaxCapsules, capsules)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "white", "red", "yellow", "pink", "blue", "cyber":
			default:
				return clikit.Usagef("-color must be white, red, yellow, pink, blue, or cyber, got %q", color)
			}
		}

		colsSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "cols" {
				colsSet = true
			}
		})

		opts := mgchOptions{
			Preset:   preset,
			Scale:    scale,
			Cols:     cols,
			ColsSet:  colsSet,
			Capsules: capsules,
			Color:    color,
			Seed:     seed,
		}

		rep, err := mgchWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgchResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgachapon"},
			mgchReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, cols=%d, capsules=%d, color=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Cols, rep.Capsules, rep.Color, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// =============================================================================
// Palette, materials, and scene builder
// =============================================================================

type mgchPalette struct {
	cabinetColor   math3d.Vec4
	cabinetRough   float32
	cabinetMetal   float32
	accentColor    math3d.Vec4
	accentRough    float32
	accentMetal    float32
	accentEmissive math3d.Vec3
	posterColor    math3d.Vec4
	posterRough    float32
	posterEmissive math3d.Vec3
	capAColor      math3d.Vec4
	capAEmissive   math3d.Vec3
	capBColor      math3d.Vec4
	capBEmissive   math3d.Vec3
	capCColor      math3d.Vec4
	capCEmissive   math3d.Vec3
	shellColor     math3d.Vec4
	shellRough     float32
	shellMetal     float32
}

func mgchDefaultColorForPreset(preset string) string {
	switch preset {
	case "gumball", "triple":
		return "red"
	case "mini":
		return "pink"
	case "cyber":
		return "cyber"
	default:
		return "white"
	}
}

func mgchEffectiveCols(opts mgchOptions) int {
	switch opts.Preset {
	case "bank":
		return opts.Cols
	case "single", "gumball", "mini":
		return 1
	case "triple":
		return 3
	case "cyber":
		if opts.ColsSet {
			return opts.Cols
		}
		return 1
	default:
		return opts.Cols
	}
}

func mgchPaletteFor(preset, colorTheme string) mgchPalette {
	isGumball := preset == "gumball" || preset == "triple"
	isCyber := preset == "cyber" || colorTheme == "cyber"

	pal := mgchPalette{
		cabinetColor: mgchSRGB(0.94, 0.95, 0.97, 1.0),
		cabinetRough: 0.22,
		cabinetMetal: 0.04,
		accentColor:  mgchSRGB(0.88, 0.22, 0.28, 1.0),
		accentRough:  0.26,
		accentMetal:  0.06,
		posterColor:  mgchSRGB(0.98, 0.94, 0.78, 1.0),
		posterRough:  0.34,
		capAColor:    mgchSRGB(0.92, 0.20, 0.28, 1.0),
		capBColor:    mgchSRGB(0.96, 0.76, 0.16, 1.0),
		capCColor:    mgchSRGB(0.18, 0.68, 0.90, 1.0),
		shellColor:   mgchSRGB(0.93, 0.95, 0.97, 1.0),
		shellRough:   0.22,
		shellMetal:   0.02,
	}

	switch colorTheme {
	case "white":
		pal.cabinetColor = mgchSRGB(0.94, 0.95, 0.97, 1.0)
		pal.accentColor = mgchSRGB(0.90, 0.24, 0.28, 1.0)
	case "red":
		pal.cabinetColor = mgchSRGB(0.82, 0.12, 0.16, 1.0)
		pal.accentColor = mgchSRGB(0.55, 0.07, 0.10, 1.0)
	case "yellow":
		pal.cabinetColor = mgchSRGB(0.95, 0.76, 0.16, 1.0)
		pal.accentColor = mgchSRGB(0.16, 0.48, 0.85, 1.0)
	case "pink":
		pal.cabinetColor = mgchSRGB(0.95, 0.62, 0.74, 1.0)
		pal.accentColor = mgchSRGB(0.98, 0.86, 0.42, 1.0)
	case "blue":
		pal.cabinetColor = mgchSRGB(0.22, 0.54, 0.86, 1.0)
		pal.accentColor = mgchSRGB(0.96, 0.80, 0.20, 1.0)
	case "cyber":
		pal.cabinetColor = mgchSRGB(0.12, 0.15, 0.20, 1.0)
		pal.cabinetRough = 0.34
		pal.cabinetMetal = 0.52
		pal.accentColor = mgchSRGB(0.10, 0.92, 0.98, 1.0)
		pal.accentRough = 0.18
		pal.accentMetal = 0.15
		pal.accentEmissive = math3d.Vec3{X: 0.12, Y: 1.25, Z: 1.45}
	}

	if isGumball {
		pal.cabinetRough = 0.18
		pal.cabinetMetal = 0.28
		// Glossy green gumball fourth color instead of frosted capsule shell.
		pal.shellColor = mgchSRGB(0.22, 0.80, 0.38, 1.0)
		pal.shellRough = 0.14
	}

	if isCyber {
		pal.posterColor = mgchSRGB(0.95, 0.22, 0.78, 1.0)
		pal.posterRough = 0.15
		pal.posterEmissive = math3d.Vec3{X: 1.30, Y: 0.18, Z: 1.05}
		pal.capAColor = mgchSRGB(0.10, 0.95, 1.00, 1.0)
		pal.capAEmissive = math3d.Vec3{X: 0.10, Y: 0.95, Z: 1.15}
		pal.capBColor = mgchSRGB(0.98, 0.22, 0.78, 1.0)
		pal.capBEmissive = math3d.Vec3{X: 1.15, Y: 0.15, Z: 0.85}
		pal.capCColor = mgchSRGB(0.45, 0.98, 0.25, 1.0)
		pal.capCEmissive = math3d.Vec3{X: 0.35, Y: 1.05, Z: 0.18}
		pal.shellColor = mgchSRGB(0.18, 0.22, 0.28, 1.0)
		pal.shellRough = 0.26
		pal.shellMetal = 0.78
	}

	return pal
}

type mgchParts struct {
	cabinet *mgchSubmesh
	accent  *mgchSubmesh
	glass   *mgchSubmesh
	chrome  *mgchSubmesh
	base    *mgchSubmesh
	poster  *mgchSubmesh
	capA    *mgchSubmesh
	capB    *mgchSubmesh
	capC    *mgchSubmesh
	shell   *mgchSubmesh
}

func mgchBuildScene(opts mgchOptions) (*scenemodel.Built, mgchReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mgchDefaultPreset
	}
	colorTheme := strings.ToLower(strings.TrimSpace(opts.Color))
	if colorTheme == "" {
		colorTheme = mgchDefaultColorForPreset(preset)
	}
	effCols := mgchEffectiveCols(opts)

	p := &mgchParts{
		cabinet: &mgchSubmesh{},
		accent:  &mgchSubmesh{},
		glass:   &mgchSubmesh{},
		chrome:  &mgchSubmesh{},
		base:    &mgchSubmesh{},
		poster:  &mgchSubmesh{},
		capA:    &mgchSubmesh{},
		capB:    &mgchSubmesh{},
		capC:    &mgchSubmesh{},
		shell:   &mgchSubmesh{},
	}
	rng := mgchNewRNG(opts.Seed)

	switch preset {
	case "bank":
		mgchBuildJapaneseBank(effCols, opts.Capsules, rng, p)
	case "single":
		mgchBuildJapaneseBank(1, opts.Capsules, rng, p)
	case "gumball":
		mgchBuildGumball(opts.Capsules, rng, p)
	case "triple":
		mgchBuildTriple(opts.Capsules, rng, p)
	case "mini":
		mgchBuildMini(opts.Capsules, rng, p)
	case "cyber":
		mgchBuildCyber(effCols, opts.Capsules, rng, p)
	default:
		return nil, mgchReport{}, fmt.Errorf("gen mesh gachapon: unsupported style %q", opts.Preset)
	}

	allSubs := []*mgchSubmesh{
		p.cabinet, p.accent, p.glass, p.chrome, p.base,
		p.poster, p.capA, p.capB, p.capC, p.shell,
	}

	// Apply uniform scale if requested.
	if math.Abs(opts.Scale-1.0) > 1e-9 {
		sc := float32(opts.Scale)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].X *= sc
				sub.positions[i].Y *= sc
				sub.positions[i].Z *= sc
			}
		}
	}

	// Ground cleanly at Y = 0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mgchPaletteFor(preset, colorTheme)

	type mgchSlot struct {
		name        string
		sub         *mgchSubmesh
		baseColor   math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		alphaMode   render3d.AlphaMode
		doubleSided bool
	}

	slots := []mgchSlot{
		{
			name:      "gacha_cabinet",
			sub:       p.cabinet,
			baseColor: pal.cabinetColor,
			roughness: pal.cabinetRough,
			metallic:  pal.cabinetMetal,
		},
		{
			name:      "gacha_accent",
			sub:       p.accent,
			baseColor: pal.accentColor,
			roughness: pal.accentRough,
			metallic:  pal.accentMetal,
			emissive:  pal.accentEmissive,
		},
		{
			name:        "gacha_glass",
			sub:         p.glass,
			baseColor:   math3d.Vec4{X: 0.86, Y: 0.94, Z: 1.0, W: 0.28},
			roughness:   0.06,
			metallic:    0.05,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
		{
			name:      "gacha_chrome",
			sub:       p.chrome,
			baseColor: mgchSRGB(0.84, 0.87, 0.90, 1.0),
			roughness: 0.16,
			metallic:  0.92,
		},
		{
			name:      "gacha_base",
			sub:       p.base,
			baseColor: mgchSRGB(0.14, 0.15, 0.18, 1.0),
			roughness: 0.56,
			metallic:  0.28,
		},
		{
			name:      "gacha_poster",
			sub:       p.poster,
			baseColor: pal.posterColor,
			roughness: pal.posterRough,
			metallic:  0.04,
			emissive:  pal.posterEmissive,
		},
		{
			name:      "gacha_capsule_a",
			sub:       p.capA,
			baseColor: pal.capAColor,
			roughness: 0.18,
			metallic:  0.05,
			emissive:  pal.capAEmissive,
		},
		{
			name:      "gacha_capsule_b",
			sub:       p.capB,
			baseColor: pal.capBColor,
			roughness: 0.18,
			metallic:  0.05,
			emissive:  pal.capBEmissive,
		},
		{
			name:      "gacha_capsule_c",
			sub:       p.capC,
			baseColor: pal.capCColor,
			roughness: 0.18,
			metallic:  0.05,
			emissive:  pal.capCEmissive,
		},
		{
			name:      "gacha_capsule_shell",
			sub:       p.shell,
			baseColor: pal.shellColor,
			roughness: pal.shellRough,
			metallic:  pal.shellMetal,
		},
	}

	modelParts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.sub.positions,
			Normals:   sl.sub.normals,
			UVs:       sl.sub.uvs,
			Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
		})
		for _, v := range mesh.Positions {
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
		idx := uint32(len(modelParts))
		modelParts = append(modelParts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:        sl.name,
				BaseColor:   sl.baseColor,
				Roughness:   sl.roughness,
				Metallic:    sl.metallic,
				Emissive:    sl.emissive,
				AlphaMode:   sl.alphaMode,
				DoubleSided: sl.doubleSided,
			},
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	nodeName := "gachapon_" + preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mgchReport{}, fmt.Errorf("gen mesh gachapon: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  modelParts,
		}},
		Meshes:    len(modelParts),
		Materials: len(modelParts),
	}

	rep := mgchReport{
		Preset:    preset,
		Scale:     opts.Scale,
		Cols:      effCols,
		Capsules:  opts.Capsules,
		Color:     colorTheme,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(modelParts),
		Materials: matNames,
		BoundsMin: mgchCleanVec3(bMin),
		BoundsMax: mgchCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgchWriteGLB(outPath string, opts mgchOptions) (mgchReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mgchReport{}, errors.New("gen mesh gachapon: output path is required")
	}

	built, rep, err := mgchBuildScene(opts)
	if err != nil {
		return mgchReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgchReport{}, fmt.Errorf("gen mesh gachapon: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgchReport{}, fmt.Errorf("gen mesh gachapon: mkdir: %w", err)
	}
	if err := mgchWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgchReport{}, fmt.Errorf("gen mesh gachapon: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Preset builders
// =============================================================================

// mgchBuildJapaneseBank builds a 2-tier x cols stacked Japanese street Gachapon
// dispenser bank on a wheeled steel base plinth with clear square hoppers,
// two-tone capsules, rotary twist cranks, coin slots, hinged prize flaps, and top poster headers.
func mgchBuildJapaneseBank(cols, capsules int, rng *mgchRNG, p *mgchParts) {
	const (
		colW    = 0.34
		colGap  = 0.014
		depth   = 0.42
		baseTop = 0.13
		tierH   = 0.64
	)

	totalW := float64(cols)*colW + float64(cols-1)*colGap
	halfW := totalW * 0.5
	halfD := depth * 0.5

	// Wheeled steel rolling base plinth.
	mgchAddBeveledBox(p.base, 0, 0.09, 0, totalW+0.04, 0.08, depth+0.04, 0.008)
	// Front bumper strip and rear brace bar.
	mgchAddBox(p.accent, 0, 0.09, halfD+0.022, totalW+0.02, 0.022, 0.008)
	mgchAddBox(p.chrome, 0, 0.132, -halfD+0.015, totalW+0.01, 0.012, 0.014)

	// Caster wheels at corners (and midpoints when cols >= 3).
	wheelXs := []float64{-halfW + 0.055, halfW - 0.055}
	if cols >= 3 {
		wheelXs = append(wheelXs, 0)
	}
	for _, wx := range wheelXs {
		for _, wz := range []float64{-halfD + 0.055, halfD - 0.055} {
			// Rubber caster roller.
			mgchAddCylinderAxisX(p.base, wx-0.014, wx+0.014, 0.026, wz, 0.026, 0.026, 12)
			// Chrome fork and swivel stem.
			mgchAddBox(p.chrome, wx-0.017, 0.040, wz, 0.005, 0.032, 0.022)
			mgchAddBox(p.chrome, wx+0.017, 0.040, wz, 0.005, 0.032, 0.022)
			mgchAddCylinder(p.chrome, wx, 0.048, 0.056, wz, 0.016, 0.018, 10)
		}
	}

	// Build 2 stacked tiers per column.
	for c := 0; c < cols; c++ {
		cx := -halfW + colW*0.5 + float64(c)*(colW+colGap)
		for tier := 0; tier < 2; tier++ {
			y0 := baseTop + float64(tier)*tierH
			mgchAddJapaneseUnit(cx, y0, colW, tierH, depth, capsules, rng, p)
		}
	}

	// Full-width top poster header banner with chrome mounting brackets.
	headerY0 := baseTop + 2*tierH
	headerH := 0.24
	mgchAddBox(p.chrome, -halfW+0.06, headerY0+0.025, 0.02, 0.024, 0.05, 0.024)
	mgchAddBox(p.chrome, halfW-0.06, headerY0+0.025, 0.02, 0.024, 0.05, 0.024)
	if cols >= 3 {
		mgchAddBox(p.chrome, 0, headerY0+0.025, 0.02, 0.024, 0.05, 0.024)
	}
	mgchAddBeveledBox(p.accent, 0, headerY0+0.04+headerH*0.5, 0.03, totalW+0.01, headerH, 0.032, 0.006)
	mgchAddBox(p.poster, 0, headerY0+0.04+headerH*0.5, 0.048, totalW-0.03, headerH-0.035, 0.006)
	// Top glossy accent rail.
	mgchAddBox(p.cabinet, 0, headerY0+0.04+headerH+0.008, 0.03, totalW+0.016, 0.016, 0.036)
}

// mgchAddJapaneseUnit builds one self-contained Japanese Gachapon cabinet module
// (lower coin/crank/chute body + upper clear acrylic display hopper brimming with two-tone capsules).
func mgchAddJapaneseUnit(cx, y0, w, h, d float64, capsules int, rng *mgchRNG, p *mgchParts) {
	halfD := d * 0.5
	lowerH := h * 0.44
	hopperH := h - lowerH - 0.028

	// Lower molded plastic cabinet body.
	mgchAddBeveledBox(p.cabinet, cx, y0+lowerH*0.5, 0, w, lowerH, d, 0.008)

	// Front control bezel plate.
	mgchAddBox(p.accent, cx, y0+lowerH*0.58, halfD+0.004, w-0.036, lowerH*0.64, 0.010)

	// Rotary twist-crank dial (centered slightly left of coin slot).
	dialX := cx - 0.028
	dialY := y0 + lowerH*0.64
	dialZ := halfD + 0.012
	mgchAddTorusZ(p.chrome, dialX, dialY, dialZ+0.006, 0.044, 0.008, 18, 8)
	mgchAddCylinderAxisZ(p.cabinet, dialX, dialY, dialZ, dialZ+0.016, 0.038, 0.034, 16)
	mgchAddCylinderAxisZ(p.chrome, dialX, dialY, dialZ+0.014, dialZ+0.026, 0.018, 0.016, 14)
	// Signature T-bar twist handle with deterministic slight rotation.
	crankAngle := rng.rangeFloat(-0.45, 0.45)
	mgchAddRotBox(p.chrome, dialX, dialY, dialZ+0.028, 0.072, 0.018, 0.020, 0, 0, crankAngle)
	mgchAddRotBox(p.accent, dialX, dialY, dialZ+0.036, 0.056, 0.009, 0.008, 0, 0, crankAngle)

	// Vertical chrome coin slot bezel and coin-return button on right side.
	coinX := cx + 0.074
	coinY := y0 + lowerH*0.66
	mgchAddBox(p.chrome, coinX, coinY, halfD+0.012, 0.044, 0.088, 0.012)
	mgchAddBox(p.base, coinX, coinY+0.016, halfD+0.019, 0.007, 0.034, 0.004)
	// Coin return push button.
	mgchAddBox(p.accent, coinX, coinY-0.024, halfD+0.019, 0.022, 0.018, 0.008)
	// Small price plaque above coin slot.
	mgchAddBox(p.poster, coinX, coinY+0.062, halfD+0.010, 0.056, 0.024, 0.005)

	// Recessed prize retrieval chute pocket + hinged acrylic flap.
	chuteY := y0 + 0.056
	mgchAddBox(p.base, cx, chuteY, halfD-0.016, 0.120, 0.086, 0.052)
	mgchAddHollowFrame(p.chrome, cx, chuteY, halfD+0.006, 0.132, 0.096, 0.012, 0.009)
	// Chrome top hinge rod.
	mgchAddCylinderAxisX(p.chrome, cx-0.058, cx+0.058, chuteY+0.038, halfD+0.008, 0.005, 0.005, 8)
	// Hinged clear acrylic push-flap tilted slightly inward.
	mgchAddRotBox(p.glass, cx, chuteY-0.002, halfD+0.003, 0.106, 0.072, 0.005, 0.18, 0, 0)

	// Upper display hopper enclosure.
	hopY0 := y0 + lowerH
	hopY1 := hopY0 + hopperH
	hopCY := (hopY0 + hopY1) * 0.5
	pillar := 0.022

	// 4 vertical corner pillars + solid rear wall + inner slanted hopper floor.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgchAddBox(p.cabinet, cx+sx*(w*0.5-pillar*0.5), hopCY, sz*(halfD-pillar*0.5), pillar, hopperH, pillar)
		}
	}
	mgchAddBox(p.cabinet, cx, hopCY, -halfD+0.014, w-0.004, hopperH, 0.026)
	mgchAddRotBox(p.base, cx, hopY0+0.020, 0.0, w-0.048, 0.014, d-0.052, 0.14, 0, 0)

	// Crystal-clear acrylic front & side display windows.
	mgchAddBox(p.glass, cx, hopCY, halfD-0.008, w-pillar*1.8, hopperH-0.014, 0.006)
	mgchAddBox(p.glass, cx-w*0.5+0.008, hopCY, 0.006, 0.006, hopperH-0.014, d-pillar*2.0)
	mgchAddBox(p.glass, cx+w*0.5-0.008, hopCY, 0.006, 0.006, hopperH-0.014, d-pillar*2.0)

	// Internal prize poster card tucked behind the upper half of the front acrylic pane.
	mgchAddBox(p.poster, cx, hopY1-0.078, halfD-0.022, w-0.068, 0.125, 0.006)

	// Pack deterministic two-tone prize capsules inside the hopper.
	mgchPackBoxCapsules(
		cx, hopY0+0.034, -0.02,
		w-0.088, hopperH-0.075, d-0.11,
		0.032, capsules, true, rng, p,
	)

	// Top molded cap lid with chrome key-lock cylinder.
	mgchAddBeveledBox(p.cabinet, cx, hopY1+0.014, 0, w+0.004, 0.028, d+0.004, 0.005)
	mgchAddCylinder(p.chrome, cx, hopY1+0.026, hopY1+0.036, 0.04, 0.014, 0.014, 12)
}

// mgchBuildGumball builds a classic American retro crimson-and-chrome spherical
// glass-globe gumball machine mounted on a fluted cast-iron pedestal.
func mgchBuildGumball(capsules int, rng *mgchRNG, p *mgchParts) {
	// Fluted cast-iron pedestal base (Y = 0..0.18).
	mgchAddCylinder(p.base, 0, 0.0, 0.032, 0, 0.22, 0.21, 24)
	mgchAddCylinder(p.base, 0, 0.032, 0.085, 0, 0.195, 0.125, 24)
	mgchAddCylinder(p.base, 0, 0.085, 0.165, 0, 0.118, 0.056, 20)
	// 8 radial decorative flutes around the pedestal dome.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2 * math.Pi / 8)
		fx := math.Cos(ang) * 0.132
		fz := math.Sin(ang) * 0.132
		mgchAddRotBox(p.base, fx, 0.082, fz, 0.026, 0.115, 0.038, 0, -ang, 0.42)
	}
	// Chrome base collar and vertical standpipe column.
	mgchAddCylinder(p.chrome, 0, 0.165, 0.195, 0, 0.062, 0.044, 18)
	mgchAddCylinder(p.chrome, 0, 0.195, 0.76, 0, 0.032, 0.032, 18)
	// Decorative mid-column ring and upper mounting flange.
	mgchAddCylinder(p.chrome, 0, 0.46, 0.49, 0, 0.044, 0.044, 18)
	mgchAddCylinder(p.chrome, 0, 0.74, 0.785, 0, 0.072, 0.115, 20)

	// Tapered enameled cast dispenser body (Y = 0.785..1.05).
	mgchAddCylinder(p.cabinet, 0, 0.785, 0.83, 0, 0.122, 0.128, 24)
	mgchAddCylinder(p.cabinet, 0, 0.83, 1.03, 0, 0.124, 0.104, 24)
	// Chrome lower and upper trim collars.
	mgchAddCylinder(p.chrome, 0, 0.780, 0.800, 0, 0.128, 0.128, 24)
	mgchAddCylinder(p.chrome, 0, 1.022, 1.052, 0, 0.114, 0.118, 24)

	// Front chrome coin mechanism plate, butterfly turn-handle, and prize chute flap.
	mgchAddBeveledBox(p.chrome, 0, 0.915, 0.118, 0.112, 0.155, 0.024, 0.005)
	// Coin slot slit.
	mgchAddBox(p.base, 0, 0.968, 0.131, 0.007, 0.026, 0.005)
	// Winged butterfly chrome handle.
	mgchAddCylinderAxisZ(p.chrome, 0, 0.922, 0.126, 0.148, 0.022, 0.018, 14)
	twist := rng.rangeFloat(-0.35, 0.35)
	mgchAddRotBox(p.chrome, 0, 0.922, 0.152, 0.088, 0.022, 0.016, 0, 0, twist)
	// Recessed chute pocket and hinged chrome flap.
	mgchAddBox(p.base, 0, 0.855, 0.118, 0.068, 0.048, 0.028)
	mgchAddRotBox(p.chrome, 0, 0.858, 0.132, 0.072, 0.044, 0.007, -0.22, 0, 0)
	// Vintage front price plaque.
	mgchAddBox(p.poster, 0, 1.002, 0.122, 0.062, 0.022, 0.006)

	// Spherical crystal-clear glass globe (center Y = 1.205, R = 0.165).
	globeCY := 1.205
	globeR := 0.165
	mgchAddSphere(p.glass, 0, globeCY, 0, globeR, globeR, globeR, 24, 16)

	// Pack colorful glossy gumballs inside the lower 75% of the glass sphere.
	mgchPackSphereCapsules(0, globeCY-0.018, 0, globeR-0.024, 0.023, capsules, false, rng, p)

	// Enameled dome cap lid and chrome finial lock knob at apex.
	mgchAddCylinder(p.cabinet, 0, 1.335, 1.375, 0, 0.115, 0.072, 22)
	mgchAddSphere(p.cabinet, 0, 1.368, 0, 0.074, 0.032, 0.074, 18, 10)
	mgchAddCylinder(p.chrome, 0, 1.392, 1.425, 0, 0.018, 0.012, 12)
	mgchAddSphere(p.chrome, 0, 1.430, 0, 0.018, 0.014, 0.018, 12, 8)
}

// mgchBuildTriple builds a mall 3-head candy/gumball dispenser rack mounted on a chrome steel stand.
func mgchBuildTriple(capsules int, rng *mgchRNG, p *mgchParts) {
	// Heavy dark round weighted base plate with rubber feet.
	mgchAddCylinder(p.base, 0, 0.0, 0.035, 0, 0.24, 0.23, 24)
	mgchAddCylinder(p.base, 0, 0.035, 0.065, 0, 0.20, 0.11, 20)
	mgchAddCylinder(p.chrome, 0, 0.065, 0.095, 0, 0.062, 0.038, 16)

	// Central chrome steel stand post.
	mgchAddCylinder(p.chrome, 0, 0.095, 0.84, 0, 0.028, 0.028, 16)

	// Horizontal chrome mounting crossbar and support gusset.
	mgchAddBeveledBox(p.chrome, 0, 0.855, 0, 0.72, 0.042, 0.10, 0.006)
	mgchAddBox(p.base, 0, 0.822, 0, 0.22, 0.032, 0.065)

	// 3 side-by-side dispenser heads along X.
	headXs := []float64{-0.24, 0.0, 0.24}
	for _, hx := range headXs {
		// Mounting bracket collar.
		mgchAddBox(p.base, hx, 0.884, 0, 0.14, 0.018, 0.14)

		// Molded/enameled lower dispenser body.
		mgchAddBeveledBox(p.cabinet, hx, 0.985, 0, 0.185, 0.185, 0.185, 0.010)
		// Chrome coin plate, twist dial, and prize chute flap.
		mgchAddBox(p.chrome, hx, 0.992, 0.096, 0.105, 0.132, 0.014)
		mgchAddBox(p.base, hx, 1.036, 0.104, 0.006, 0.022, 0.004)
		mgchAddCylinderAxisZ(p.chrome, hx, 0.994, 0.100, 0.118, 0.020, 0.016, 14)
		twist := rng.rangeFloat(-0.4, 0.4)
		mgchAddRotBox(p.chrome, hx, 0.994, 0.122, 0.072, 0.018, 0.014, 0, 0, twist)
		// Recessed chute + flap.
		mgchAddBox(p.base, hx, 0.942, 0.095, 0.062, 0.042, 0.024)
		mgchAddRotBox(p.chrome, hx, 0.945, 0.106, 0.066, 0.038, 0.006, -0.20, 0, 0)

		// Clear acrylic square-beveled candy hopper (Y = 1.078..1.318).
		mgchAddBox(p.glass, hx, 1.198, 0.088, 0.174, 0.232, 0.006)
		mgchAddBox(p.glass, hx, 1.198, -0.088, 0.174, 0.232, 0.006)
		mgchAddBox(p.glass, hx-0.088, 1.198, 0, 0.006, 0.232, 0.174)
		mgchAddBox(p.glass, hx+0.088, 1.198, 0, 0.006, 0.232, 0.174)
		// 4 thin chrome corner rods framing the hopper.
		for _, sx := range []float64{-0.086, 0.086} {
			for _, sz := range []float64{-0.086, 0.086} {
				mgchAddCylinder(p.chrome, hx+sx, 1.078, 1.318, sz, 0.006, 0.006, 8)
			}
		}

		// Flavor/prize card mounted on front upper hopper.
		mgchAddBox(p.poster, hx, 1.258, 0.078, 0.125, 0.072, 0.005)

		// Packed colorful gumballs inside each head.
		mgchPackBoxCapsules(
			hx, 1.095, 0,
			0.145, 0.185, 0.145,
			0.021, capsules, false, rng, p,
		)

		// Colored top lid + chrome lock finial.
		mgchAddBeveledBox(p.cabinet, hx, 1.335, 0, 0.194, 0.034, 0.194, 0.007)
		mgchAddCylinder(p.chrome, hx, 1.352, 1.376, 0, 0.015, 0.012, 12)
	}
}

// mgchBuildMini builds a compact countertop tabletop capsule dispenser.
func mgchBuildMini(capsules int, rng *mgchRNG, p *mgchParts) {
	const (
		w = 0.24
		d = 0.25
	)

	// 4 compact rubber feet grounded at Y = 0.
	for _, fx := range []float64{-0.085, 0.085} {
		for _, fz := range []float64{-0.090, 0.090} {
			mgchAddCylinder(p.base, fx, 0.0, 0.016, fz, 0.018, 0.016, 12)
		}
	}

	// Lower rounded tabletop cabinet (Y = 0.016..0.20).
	mgchAddBeveledBox(p.cabinet, 0, 0.108, 0, w, 0.184, d, 0.012)
	mgchAddBox(p.accent, 0, 0.115, d*0.5+0.003, w-0.034, 0.135, 0.008)

	// Cute oversized chrome & accent rotary twist knob.
	mgchAddTorusZ(p.chrome, -0.020, 0.132, d*0.5+0.010, 0.034, 0.006, 16, 8)
	mgchAddCylinderAxisZ(p.cabinet, -0.020, 0.132, d*0.5+0.006, d*0.5+0.018, 0.030, 0.026, 16)
	twist := rng.rangeFloat(-0.4, 0.4)
	mgchAddRotBox(p.chrome, -0.020, 0.132, d*0.5+0.024, 0.056, 0.015, 0.016, 0, 0, twist)

	// Compact coin slot on right.
	mgchAddBox(p.chrome, 0.058, 0.138, d*0.5+0.010, 0.034, 0.062, 0.010)
	mgchAddBox(p.base, 0.058, 0.146, d*0.5+0.016, 0.005, 0.024, 0.004)

	// Recessed prize chute + clear flap.
	mgchAddBox(p.base, 0, 0.058, d*0.5-0.012, 0.088, 0.058, 0.036)
	mgchAddRotBox(p.glass, 0, 0.058, d*0.5+0.004, 0.080, 0.050, 0.005, 0.16, 0, 0)

	// Upper clear tabletop capsule hopper (Y = 0.20..0.41).
	hopY0 := 0.20
	hopH := 0.21
	hopCY := hopY0 + hopH*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mgchAddBox(p.cabinet, sx*(w*0.5-0.010), hopCY, sz*(d*0.5-0.010), 0.020, hopH, 0.020)
		}
	}
	mgchAddBox(p.cabinet, 0, hopCY, -d*0.5+0.010, w-0.006, hopH, 0.020)
	mgchAddBox(p.glass, 0, hopCY, d*0.5-0.006, w-0.036, hopH-0.010, 0.005)
	mgchAddBox(p.glass, -w*0.5+0.006, hopCY, 0.005, 0.005, hopH-0.010, d-0.036)
	mgchAddBox(p.glass, w*0.5-0.006, hopCY, 0.005, 0.005, hopH-0.010, d-0.036)

	// Pack mini two-tone capsules inside hopper.
	mgchPackBoxCapsules(
		0, hopY0+0.024, 0,
		w-0.064, hopH-0.048, d-0.072,
		0.024, capsules, true, rng, p,
	)

	// Top lid + pop-up mini display header card.
	mgchAddBeveledBox(p.cabinet, 0, hopY0+hopH+0.012, 0, w+0.006, 0.024, d+0.006, 0.006)
	mgchAddCylinder(p.chrome, 0, hopY0+hopH+0.024, hopY0+hopH+0.034, 0.02, 0.012, 0.012, 12)
	mgchAddBox(p.accent, 0, hopY0+hopH+0.068, -0.02, 0.165, 0.088, 0.014)
	mgchAddBox(p.poster, 0, hopY0+hopH+0.068, -0.012, 0.145, 0.070, 0.005)
}

// mgchBuildCyber builds a glowing neon cyberpunk gacha loot-orb dispenser terminal
// with armored containment chamber, glowing loot-orbs, and holographic rarity sign.
func mgchBuildCyber(cols, capsules int, rng *mgchRNG, p *mgchParts) {
	const (
		colW   = 0.50
		colGap = 0.04
		depth  = 0.48
	)

	totalW := float64(cols)*colW + float64(cols-1)*colGap
	halfW := totalW * 0.5

	// Heavy armored base plinth with neon underglow strip.
	mgchAddBeveledBox(p.base, 0, 0.06, 0, totalW+0.08, 0.12, depth+0.08, 0.016)
	mgchAddBox(p.accent, 0, 0.032, depth*0.5+0.042, totalW+0.04, 0.018, 0.010)
	mgchAddBox(p.accent, -halfW-0.042, 0.032, 0, 0.010, 0.018, depth+0.04)
	mgchAddBox(p.accent, halfW+0.042, 0.032, 0, 0.010, 0.018, depth+0.04)

	for c := 0; c < cols; c++ {
		cx := -halfW + colW*0.5 + float64(c)*(colW+colGap)

		// Armored lower cybernetic console (Y = 0.12..0.76).
		mgchAddBeveledBox(p.cabinet, cx, 0.44, 0, colW-0.02, 0.64, depth-0.02, 0.018)
		// Side neon conduit strips.
		mgchAddBox(p.accent, cx-colW*0.5+0.012, 0.44, depth*0.5-0.03, 0.014, 0.56, 0.014)
		mgchAddBox(p.accent, cx+colW*0.5-0.012, 0.44, depth*0.5-0.03, 0.014, 0.56, 0.014)

		// Glowing rotary activation core dial.
		mgchAddTorusZ(p.accent, cx-0.05, 0.52, depth*0.5-0.002, 0.064, 0.011, 20, 8)
		mgchAddCylinderAxisZ(p.chrome, cx-0.05, 0.52, depth*0.5-0.008, depth*0.5+0.022, 0.048, 0.038, 16)
		twist := rng.rangeFloat(-0.5, 0.5)
		mgchAddRotBox(p.chrome, cx-0.05, 0.52, depth*0.5+0.026, 0.092, 0.020, 0.018, 0, 0, twist)

		// Credit-chip reader terminal on right.
		mgchAddBox(p.chrome, cx+0.115, 0.54, depth*0.5-0.002, 0.072, 0.125, 0.018)
		mgchAddBox(p.accent, cx+0.115, 0.57, depth*0.5+0.009, 0.044, 0.012, 0.006)
		mgchAddBox(p.base, cx+0.115, 0.52, depth*0.5+0.009, 0.048, 0.009, 0.006)

		// Armored drop-bay loot hatch at bottom-front.
		mgchAddBox(p.base, cx, 0.255, depth*0.5-0.026, 0.20, 0.14, 0.068)
		mgchAddHollowFrame(p.chrome, cx, 0.255, depth*0.5+0.002, 0.215, 0.155, 0.016, 0.012)
		mgchAddBox(p.accent, cx, 0.320, depth*0.5+0.006, 0.18, 0.008, 0.008)
		mgchAddRotBox(p.glass, cx, 0.252, depth*0.5-0.002, 0.182, 0.118, 0.006, 0.15, 0, 0)

		// Reinforced octagonal clear containment chamber (Y = 0.76..1.42).
		chamY0 := 0.76
		chamY1 := 1.42
		chamR := 0.195
		mgchAddCylinder(p.glass, cx, chamY0, chamY1, 0, chamR, chamR, 8)
		// 4 armored corner struts + neon energy rails.
		for i := 0; i < 4; i++ {
			ang := math.Pi/4 + float64(i)*(math.Pi/2)
			sx := cx + math.Cos(ang)*(chamR+0.014)
			sz := math.Sin(ang) * (chamR + 0.014)
			mgchAddRotBox(p.cabinet, sx, (chamY0+chamY1)*0.5, sz, 0.036, chamY1-chamY0+0.02, 0.036, 0, -ang, 0)
			mgchAddRotBox(p.accent, cx+math.Cos(ang)*(chamR+0.030), (chamY0+chamY1)*0.5, math.Sin(ang)*(chamR+0.030), 0.010, chamY1-chamY0-0.04, 0.010, 0, -ang, 0)
		}

		// Pack glowing sci-fi loot-orbs inside containment chamber.
		mgchPackBoxCapsules(
			cx, chamY0+0.045, 0,
			0.25, 0.50, 0.25,
			0.036, capsules, true, rng, p,
		)

		// Armored upper emitter crown (Y = 1.42..1.52).
		mgchAddBeveledBox(p.cabinet, cx, 1.47, 0, colW-0.01, 0.10, depth-0.01, 0.014)
		mgchAddBox(p.accent, cx, 1.47, depth*0.5-0.002, colW-0.08, 0.018, 0.012)
	}

	// Floating holographic rarity sign above the terminal (Y = 1.52..1.84).
	mgchAddCylinder(p.chrome, -halfW+0.10, 1.52, 1.58, 0.02, 0.024, 0.018, 12)
	mgchAddCylinder(p.chrome, halfW-0.10, 1.52, 1.58, 0.02, 0.024, 0.018, 12)
	// Emissive holographic rarity banner + flanking rarity tier bars.
	mgchAddBox(p.poster, 0, 1.70, 0.02, totalW-0.04, 0.20, 0.010)
	mgchAddHollowFrame(p.accent, 0, 1.70, 0.02, totalW-0.01, 0.23, 0.018, 0.014)
	// Top rarity star/bar indicator accents.
	for i := 0; i < 3; i++ {
		bx := -0.09 + float64(i)*0.09
		mgchAddBox(p.accent, bx, 1.845, 0.02, 0.058, 0.016, 0.012)
	}
}

// =============================================================================
// Capsule and gumball packing helpers
// =============================================================================

// mgchPackBoxCapsules deterministically packs n prize capsules or gumballs
// inside an axis-aligned hopper volume centered at (cx, y0+h/2, cz).
func mgchPackBoxCapsules(cx, y0, cz, w, h, d, r float64, count int, twoTone bool, rng *mgchRNG, p *mgchParts) {
	if count <= 0 {
		return
	}
	step := r * 2.02
	nx := int(math.Floor(w / step))
	if nx < 1 {
		nx = 1
	}
	nz := int(math.Floor(d / step))
	if nz < 1 {
		nz = 1
	}

	placed := 0
	layer := 0
	for placed < count {
		layerY := y0 + r + float64(layer)*(r*1.72)
		if layerY+r > y0+h && layer > 0 {
			// Clamp upper overflow slightly inside hopper bounds while keeping deterministic variety.
			layerY = y0 + h - r - rng.rangeFloat(0, r*0.4)
		}
		for iz := 0; iz < nz && placed < count; iz++ {
			for ix := 0; ix < nx && placed < count; ix++ {
				fx := 0.0
				if nx > 1 {
					fx = -0.5 + float64(ix)/float64(nx-1)
				}
				fz := 0.0
				if nz > 1 {
					fz = -0.5 + float64(iz)/float64(nz-1)
				}
				// Slight hex stagger on odd layers.
				staggerX := 0.0
				if layer%2 == 1 {
					staggerX = r * 0.35
				}
				px := cx + fx*(w-2*r) + staggerX + rng.rangeFloat(-r*0.18, r*0.18)
				pz := cz + fz*(d-2*r) + rng.rangeFloat(-r*0.18, r*0.18)
				py := layerY + rng.rangeFloat(-r*0.10, r*0.10)

				// Keep strictly inside the hopper walls.
				minX, maxX := cx-w*0.5+r, cx+w*0.5-r
				minZ, maxZ := cz-d*0.5+r, cz+d*0.5-r
				px = mgchClamp(px, minX, maxX)
				pz = mgchClamp(pz, minZ, maxZ)

				mgchAddCapsuleOrBall(px, py, pz, r, placed, twoTone, rng, p)
				placed++
			}
		}
		layer++
		if layer > 12 {
			break
		}
	}
}

// mgchPackSphereCapsules deterministically packs n gumballs or capsules inside a
// spherical glass globe of radius maxR centered at (cx, cy, cz).
func mgchPackSphereCapsules(cx, cy, cz, maxR, r float64, count int, twoTone bool, rng *mgchRNG, p *mgchParts) {
	if count <= 0 {
		return
	}
	boundR := maxR - r
	if boundR <= 0.005 {
		boundR = 0.005
	}

	// Layered spherical rings from bottom up using golden-angle distribution.
	const goldenAngle = 2.399963229728653
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		// Bias toward lower 78% of globe so gumballs rest naturally under gravity.
		ny := -0.78 + t*1.32
		if ny > 0.55 {
			ny = 0.55
		}
		sliceR := math.Sqrt(math.Max(0.02, 1.0-ny*ny)) * boundR
		radialFrac := 0.25 + 0.72*math.Sqrt(rng.float64())
		ang := float64(i)*goldenAngle + rng.rangeFloat(-0.22, 0.22)
		px := cx + math.Cos(ang)*sliceR*radialFrac
		pz := cz + math.Sin(ang)*sliceR*radialFrac
		py := cy + ny*boundR

		mgchAddCapsuleOrBall(px, py, pz, r, i, twoTone, rng, p)
	}
}

func mgchAddCapsuleOrBall(cx, cy, cz, r float64, idx int, twoTone bool, rng *mgchRNG, p *mgchParts) {
	colorSlot := (idx + int(rng.nextUint64()%3)) % 3
	var colorSub *mgchSubmesh
	switch colorSlot {
	case 0:
		colorSub = p.capA
	case 1:
		colorSub = p.capB
	default:
		colorSub = p.capC
	}

	if twoTone {
		rx := rng.rangeFloat(-math.Pi, math.Pi)
		ry := rng.rangeFloat(-math.Pi, math.Pi)
		rz := rng.rangeFloat(-math.Pi, math.Pi)
		// Colored top hemisphere + frosted/metallic bottom hemisphere.
		mgchAddHemisphere(colorSub, cx, cy, cz, r, rx, ry, rz, 10, 5, true)
		mgchAddHemisphere(p.shell, cx, cy, cz, r*0.985, rx, ry, rz, 10, 5, false)
	} else {
		// Solid glossy gumball cycling across 4 vibrant candy colors.
		if (idx+int(rng.nextUint64()%4))%4 == 3 {
			colorSub = p.shell
		}
		mgchAddSphere(colorSub, cx, cy, cz, r, r, r, 10, 8)
	}
}

// =============================================================================
// Procedural geometry primitives (all prefixed mgch)
// =============================================================================

type mgchSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mgchSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgchNormalize3(nx, ny, nz)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mgchSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mgchSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func mgchAddBox(sub *mgchSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mgchAddRotBox(sub, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mgchAddBeveledBox(sub *mgchSubmesh, cx, cy, cz, sx, sy, sz, bevel float64) {
	b := math.Min(bevel, math.Min(sx, math.Min(sy, sz))*0.22)
	if b <= 1e-5 {
		mgchAddBox(sub, cx, cy, cz, sx, sy, sz)
		return
	}
	// Core inner prism + 3 overlapping slightly-inset slabs approximate a crisp chamfered box.
	mgchAddBox(sub, cx, cy, cz, sx-2*b, sy, sz-2*b)
	mgchAddBox(sub, cx, cy, cz, sx, sy-2*b, sz-2*b)
	mgchAddBox(sub, cx, cy, cz, sx-2*b, sy-2*b, sz)
}

func mgchAddRotBox(sub *mgchSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		// +Z
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		// +X
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	for _, f := range faces {
		nx, ny, nz := mgchRotateXYZ(f.n[0], f.n[1], f.n[2], rx, ry, rz)
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := mgchRotateXYZ(f.v[i][0], f.v[i][1], f.v[i][2], rx, ry, rz)
			idx[i] = sub.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		sub.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func mgchAddHollowFrame(sub *mgchSubmesh, cx, cy, cz, w, h, d, border float64) {
	// Top and bottom rails.
	mgchAddBox(sub, cx, cy+(h-border)*0.5, cz, w, border, d)
	mgchAddBox(sub, cx, cy-(h-border)*0.5, cz, w, border, d)
	// Left and right stiles.
	innerH := h - 2*border
	if innerH > 0 {
		mgchAddBox(sub, cx-(w-border)*0.5, cy, cz, border, innerH, d)
		mgchAddBox(sub, cx+(w-border)*0.5, cy, cz, border, innerH, d)
	}
}

func mgchAddCylinder(sub *mgchSubmesh, cx, y0, y1, cz, rBottom, rTop float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	h := y1 - y0
	slope := (rBottom - rTop) / math.Max(1e-6, h)

	// Side wall.
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mgchNormalize3(ca, slope, sa)
		sub.addVertex(cx+ca*rBottom, y0, cz+sa*rBottom, nx, ny, nz, u, 0)
		sub.addVertex(cx+ca*rTop, y1, cz+sa*rTop, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sub.addQuad(i0, i2, i3, i1)
	}

	// Bottom cap.
	if rBottom > 1e-6 {
		cIdx := sub.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*rBottom, y0, cz+sa*rBottom, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}

	// Top cap.
	if rTop > 1e-6 {
		cIdx := sub.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

func mgchAddCylinderAxisZ(sub *mgchSubmesh, cx, cy, z0, z1, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dz := z1 - z0
	slope := (r0 - r1) / math.Max(1e-6, dz)

	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mgchNormalize3(ca, sa, slope)
		sub.addVertex(cx+ca*r0, cy+sa*r0, z0, nx, ny, nz, u, 0)
		sub.addVertex(cx+ca*r1, cy+sa*r1, z1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		sub.addQuad(i0, i0+2, i0+3, i0+1)
	}

	// Front (+Z) cap.
	if r1 > 1e-6 {
		cIdx := sub.addVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*r1, cy+sa*r1, z1, 0, 0, 1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}

	// Rear (-Z) cap.
	if r0 > 1e-6 {
		cIdx := sub.addVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*r0, cy+sa*r0, z0, 0, 0, -1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

func mgchAddCylinderAxisX(sub *mgchSubmesh, x0, x1, cy, cz, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx := x1 - x0
	slope := (r0 - r1) / math.Max(1e-6, dx)

	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mgchNormalize3(slope, ca, sa)
		sub.addVertex(x0, cy+ca*r0, cz+sa*r0, nx, ny, nz, u, 0)
		sub.addVertex(x1, cy+ca*r1, cz+sa*r1, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		sub.addQuad(i0, i0+2, i0+3, i0+1)
	}

	// +X cap.
	if r1 > 1e-6 {
		cIdx := sub.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(x1, cy+ca*r1, cz+sa*r1, 1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}

	// -X cap.
	if r0 > 1e-6 {
		cIdx := sub.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(x0, cy+ca*r0, cz+sa*r0, -1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

func mgchAddSphere(sub *mgchSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	base := uint32(len(sub.positions))
	stride := uint32(segs + 1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			sub.addVertex(cx+nx*rx, cy+ny*ry, cz+nz*rz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			sub.addQuad(a, d, c, b)
		}
	}
}

func mgchAddHemisphere(sub *mgchSubmesh, cx, cy, cz, r, rx, ry, rz float64, segs, rings int, upper bool) {
	if segs < 6 {
		segs = 6
	}
	if rings < 3 {
		rings = 3
	}
	phiStart, phiEnd := 0.0, math.Pi*0.5
	if !upper {
		phiStart, phiEnd = math.Pi*0.5, math.Pi
	}

	base := uint32(len(sub.positions))
	stride := uint32(segs + 1)
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := phiStart + v*(phiEnd-phiStart)
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			lnx, lny, lnz := sp*ct, cp, sp*st
			px, py, pz := mgchRotateXYZ(lnx*r, lny*r, lnz*r, rx, ry, rz)
			nx, ny, nz := mgchRotateXYZ(lnx, lny, lnz, rx, ry, rz)
			sub.addVertex(cx+px, cy+py, cz+pz, nx, ny, nz, u, v)
		}
	}
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			sub.addQuad(a, b, c, d)
		}
	}
}

func mgchAddTorusZ(sub *mgchSubmesh, cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 6 {
		minSegs = 6
	}
	base := uint32(len(sub.positions))
	stride := uint32(minSegs + 1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			px := cx + rr*ct
			py := cy + rr*st
			pz := cz + minorR*sp
			nx := cp * ct
			ny := cp * st
			nz := sp
			sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + 1
			c := a + stride + 1
			d := a + stride
			sub.addQuad(a, d, c, b)
		}
	}
}

// =============================================================================
// Math, PRNG, color, and atomic I/O helpers
// =============================================================================

func mgchRotateXYZ(x, y, z, rx, ry, rz float64) (float64, float64, float64) {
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
	return x, y, z
}

func mgchNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgchClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mgchSRGBToLinear(c float64) float64 {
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

func mgchSRGB(r, g, b, a float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mgchSRGBToLinear(r)),
		Y: float32(mgchSRGBToLinear(g)),
		Z: float32(mgchSRGBToLinear(b)),
		W: float32(a),
	}
}

func mgchCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgchCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgchCleanZero(v[0]), mgchCleanZero(v[1]), mgchCleanZero(v[2])}
}

type mgchRNG struct {
	state uint64
}

func mgchNewRNG(seed int64) *mgchRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgchRNG{state: s}
}

func (r *mgchRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgchRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mgchRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mgchWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgachapon-*.tmp")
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
