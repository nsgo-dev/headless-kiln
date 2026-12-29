package meshpa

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mpglPresetKasuga = "kasuga"
	mpglPresetYukimi = "yukimi"
	mpglPresetOribe  = "oribe"
	mpglPresetBronze = "bronze"
	mpglPresetPagoda = "pagoda"
	mpglPresetMossy  = "mossy"

	mpglFinishGranite   = "granite"
	mpglFinishMossy     = "mossy"
	mpglFinishSandstone = "sandstone"
	mpglFinishBronze    = "bronze"
	mpglFinishBasalt    = "basalt"

	mpglDefaultPreset = mpglPresetKasuga
	mpglDefaultScale  = 1.0
	mpglDefaultTiers  = 3
	mpglDefaultSeed   = int64(42)
)

var MeshpagodalanternCommand = &clikit.Command{
	Name:    "meshpagodalantern",
	Summary: "Generate procedural Japanese stone and bronze garden lantern (Toro) GLBs (kasuga, yukimi, oribe, bronze, pagoda, mossy)",
	Define:  mpglDefine,
}

type mpglOptions struct {
	Preset string
	Scale  float64
	Lit    bool
	Moss   bool
	Tiers  int
	Finish string
	Seed   int64
}

type mpglReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Lit       bool       `json:"lit"`
	Moss      bool       `json:"moss"`
	Tiers     int        `json:"tiers"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpglResult struct {
	clikit.Result
	mpglReport
}

func mpglDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		lit     bool
		moss    bool
		tiers   int
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mpglDefaultPreset, "lantern `style`: kasuga, yukimi, oribe, bronze, pagoda, or mossy")
	fs.Float64Var(&scale, "scale", mpglDefaultScale, "uniform scale `factor` (> 0)")
	fs.BoolVar(&lit, "lit", true, "include warm glowing fire-chamber lantern core")
	fs.BoolVar(&moss, "moss", false, "include weathered moss caps on eaves and plinth")
	fs.IntVar(&tiers, "tiers", mpglDefaultTiers, "number of roof `tiers` for pagoda style (1..3)")
	fs.StringVar(&finish, "finish", "", "surface `finish`: granite, mossy, sandstone, bronze, or basalt (default: style finish)")
	fs.Int64Var(&seed, "seed", mpglDefaultSeed, "deterministic PRNG `seed` for weathering and moss placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pagodalantern takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pagodalantern needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case mpglPresetKasuga, mpglPresetYukimi, mpglPresetOribe, mpglPresetBronze, mpglPresetPagoda, mpglPresetMossy:
		default:
			return clikit.Usagef("-style must be kasuga, yukimi, oribe, bronze, pagoda, or mossy, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		if tiers < 1 || tiers > 3 {
			return clikit.Usagef("-tiers must be in [1, 3], got %d", tiers)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case mpglFinishGranite, mpglFinishMossy, mpglFinishSandstone, mpglFinishBronze, mpglFinishBasalt:
			default:
				return clikit.Usagef("-finish must be granite, mossy, sandstone, bronze, or basalt, got %q", finish)
			}
		}

		opts := mpglOptions{
			Preset: preset,
			Scale:  scale,
			Lit:    lit,
			Moss:   moss,
			Tiers:  tiers,
			Finish: finish,
			Seed:   seed,
		}

		rep, err := mpglWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpglResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpagodalantern"},
			mpglReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, lit=%t, moss=%t, tiers=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Lit, rep.Moss, rep.Tiers, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mpglDefaultFinishForPreset(preset string) string {
	switch preset {
	case mpglPresetBronze:
		return mpglFinishBronze
	case mpglPresetPagoda:
		return mpglFinishSandstone
	case mpglPresetMossy:
		return mpglFinishMossy
	default:
		return mpglFinishGranite
	}
}

type mpglMaterialPalette struct {
	bodyColor     [3]float64
	bodyMetallic  float32
	bodyRoughness float32
	baseColor     [3]float64
	baseMetallic  float32
	baseRoughness float32
}

func mpglPaletteForFinish(finish string) mpglMaterialPalette {
	switch finish {
	case mpglFinishMossy:
		return mpglMaterialPalette{
			bodyColor:     mpglHexLinear(0x7c, 0x82, 0x76),
			bodyMetallic:  0.02,
			bodyRoughness: 0.90,
			baseColor:     mpglHexLinear(0x55, 0x5c, 0x50),
			baseMetallic:  0.02,
			baseRoughness: 0.94,
		}
	case mpglFinishSandstone:
		return mpglMaterialPalette{
			bodyColor:     mpglHexLinear(0xc2, 0xae, 0x8c),
			bodyMetallic:  0.0,
			bodyRoughness: 0.86,
			baseColor:     mpglHexLinear(0x96, 0x82, 0x64),
			baseMetallic:  0.0,
			baseRoughness: 0.92,
		}
	case mpglFinishBronze:
		return mpglMaterialPalette{
			bodyColor:     mpglHexLinear(0x4b, 0x6e, 0x5e),
			bodyMetallic:  0.78,
			bodyRoughness: 0.42,
			baseColor:     mpglHexLinear(0x36, 0x45, 0x3e),
			baseMetallic:  0.82,
			baseRoughness: 0.48,
		}
	case mpglFinishBasalt:
		return mpglMaterialPalette{
			bodyColor:     mpglHexLinear(0x3d, 0x40, 0x44),
			bodyMetallic:  0.05,
			bodyRoughness: 0.82,
			baseColor:     mpglHexLinear(0x2a, 0x2c, 0x30),
			baseMetallic:  0.05,
			baseRoughness: 0.88,
		}
	default: // granite
		return mpglMaterialPalette{
			bodyColor:     mpglHexLinear(0x9a, 0x99, 0x93),
			bodyMetallic:  0.02,
			bodyRoughness: 0.85,
			baseColor:     mpglHexLinear(0x6e, 0x6e, 0x69),
			baseMetallic:  0.02,
			baseRoughness: 0.92,
		}
	}
}

type mpglSceneBuilders struct {
	body    *mpglBuilder
	base    *mpglBuilder
	firebox *mpglBuilder
	core    *mpglBuilder
	moss    *mpglBuilder
}

func mpglBuild(opts mpglOptions) (*scenemodel.Built, mpglReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mpglDefaultPreset
	}
	switch preset {
	case mpglPresetKasuga, mpglPresetYukimi, mpglPresetOribe, mpglPresetBronze, mpglPresetPagoda, mpglPresetMossy:
	default:
		return nil, mpglReport{}, fmt.Errorf("gen mesh pagodalantern: unsupported style %q", opts.Preset)
	}

	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mpglReport{}, fmt.Errorf("gen mesh pagodalantern: scale must be finite and > 0, got %v", opts.Scale)
	}

	tiers := opts.Tiers
	if tiers < 1 || tiers > 3 {
		return nil, mpglReport{}, fmt.Errorf("gen mesh pagodalantern: tiers must be in [1, 3], got %d", tiers)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mpglDefaultFinishForPreset(preset)
	}
	switch finish {
	case mpglFinishGranite, mpglFinishMossy, mpglFinishSandstone, mpglFinishBronze, mpglFinishBasalt:
	default:
		return nil, mpglReport{}, fmt.Errorf("gen mesh pagodalantern: unsupported finish %q", opts.Finish)
	}

	includeMoss := opts.Moss || preset == mpglPresetMossy || finish == mpglFinishMossy
	rng := rand.New(rand.NewSource(opts.Seed))

	sb := &mpglSceneBuilders{
		body:    &mpglBuilder{},
		base:    &mpglBuilder{},
		firebox: &mpglBuilder{},
		core:    &mpglBuilder{},
		moss:    &mpglBuilder{},
	}

	effectiveTiers := 1
	switch preset {
	case mpglPresetKasuga:
		mpglBuildKasuga(sb, opts.Lit, includeMoss, rng)
	case mpglPresetYukimi:
		mpglBuildYukimi(sb, opts.Lit, includeMoss, rng)
	case mpglPresetOribe:
		mpglBuildOribe(sb, opts.Lit, includeMoss, rng)
	case mpglPresetBronze:
		mpglBuildBronze(sb, opts.Lit, includeMoss, rng)
	case mpglPresetPagoda:
		effectiveTiers = tiers
		mpglBuildPagoda(sb, tiers, opts.Lit, includeMoss, rng)
	case mpglPresetMossy:
		mpglBuildMossy(sb, opts.Lit, includeMoss, rng)
	}

	if len(sb.body.pos) == 0 || len(sb.base.pos) == 0 || len(sb.firebox.pos) == 0 {
		return nil, mpglReport{}, fmt.Errorf("gen mesh pagodalantern: style %q produced incomplete geometry", preset)
	}

	// Ground cleanly at y = 0 and apply uniform scale.
	builders := []*mpglBuilder{sb.body, sb.base, sb.firebox, sb.core, sb.moss}
	bMin, bMax := mpglCombinedBounds(builders...)
	if bMax[1]-bMin[1] <= 1e-9 {
		return nil, mpglReport{}, fmt.Errorf("gen mesh pagodalantern: degenerate bounds for style %q", preset)
	}
	shiftY := -bMin[1]
	for _, b := range builders {
		if len(b.pos) > 0 {
			b.groundAndScale(shiftY, opts.Scale)
		}
	}

	bMin, bMax = mpglCombinedBounds(builders...)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	pal := mpglPaletteForFinish(finish)
	fireboxColor := mpglHexLinear(0x1b, 0x1a, 0x18)
	coreColor := mpglHexLinear(0xff, 0xc8, 0x64)
	mossColor := mpglHexLinear(0x3a, 0x5c, 0x26)

	type mpglSlot struct {
		builder *mpglBuilder
		mat     scenemodel.Material
	}
	slots := []mpglSlot{
		{
			builder: sb.body,
			mat: scenemodel.Material{
				Name:        "lantern_body",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(pal.bodyColor[0]), Y: float32(pal.bodyColor[1]), Z: float32(pal.bodyColor[2]), W: 1},
				Metallic:    pal.bodyMetallic,
				Roughness:   pal.bodyRoughness,
			},
		},
		{
			builder: sb.base,
			mat: scenemodel.Material{
				Name:      "lantern_base",
				BaseColor: math3d.Vec4{X: float32(pal.baseColor[0]), Y: float32(pal.baseColor[1]), Z: float32(pal.baseColor[2]), W: 1},
				Metallic:  pal.baseMetallic,
				Roughness: pal.baseRoughness,
			},
		},
		{
			builder: sb.firebox,
			mat: scenemodel.Material{
				Name:      "firebox_interior",
				BaseColor: math3d.Vec4{X: float32(fireboxColor[0]), Y: float32(fireboxColor[1]), Z: float32(fireboxColor[2]), W: 1},
				Metallic:  0.0,
				Roughness: 0.95,
			},
		},
		{
			builder: sb.core,
			mat: scenemodel.Material{
				Name:      "lantern_core",
				BaseColor: math3d.Vec4{X: float32(coreColor[0]), Y: float32(coreColor[1]), Z: float32(coreColor[2]), W: 1},
				Metallic:  0.0,
				Roughness: 0.22,
				Emissive:  math3d.Vec3{X: float32(coreColor[0] * 2.8), Y: float32(coreColor[1] * 2.4), Z: float32(coreColor[2] * 1.6)},
			},
		},
		{
			builder: sb.moss,
			mat: scenemodel.Material{
				Name:      "lantern_moss",
				BaseColor: math3d.Vec4{X: float32(mossColor[0]), Y: float32(mossColor[1]), Z: float32(mossColor[2]), W: 1},
				Metallic:  0.0,
				Roughness: 0.96,
			},
		},
	}

	var (
		parts     []scenemodel.Part
		matNames  []string
		totalV    int
		totalTris int
	)
	nextID := uint32(1)
	for _, slot := range slots {
		if len(slot.builder.pos) == 0 || len(slot.builder.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       slot.builder.toMesh(),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   slot.mat,
		})
		totalV += len(parts[len(parts)-1].Mesh.Positions)
		matNames = append(matNames, slot.mat.Name)
		totalTris += len(slot.builder.idx) / 3
		nextID++
	}

	nodeName := "pagoda_lantern_" + preset
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mpglReport{}, fmt.Errorf("gen mesh pagodalantern: attach node: %w", err)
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

	rep := mpglReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     opts.Scale,
		Lit:       opts.Lit,
		Moss:      includeMoss,
		Tiers:     effectiveTiers,
		Seed:      opts.Seed,
		Vertices:  totalV,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mpglCleanVec3(bMin),
		BoundsMax: mpglCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpglWriteGLB(outPath string, opts mpglOptions) (mpglReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpglReport{}, errors.New("gen mesh pagodalantern: output path is required")
	}
	built, rep, err := mpglBuild(opts)
	if err != nil {
		return mpglReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpglReport{}, fmt.Errorf("gen mesh pagodalantern: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpglReport{}, fmt.Errorf("gen mesh pagodalantern: mkdir: %w", err)
	}
	if err := mpglWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpglReport{}, fmt.Errorf("gen mesh pagodalantern: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders (canonical meters; grounded at y = 0 and scaled afterwards)
// -----------------------------------------------------------------------------

// mpglBuildKasuga builds a classic tall hexagonal Shinto shrine Toro lantern (~2.1m).
func mpglBuildKasuga(sb *mpglSceneBuilders, lit, moss bool, rng *rand.Rand) {
	const sides = 6
	const rot = math.Pi / 6

	// Stepped hexagonal kiso base resting on a broad stone stepping pad.
	sb.base.addPrism(0, 0, 0.00, 0.08, 0.44, 0.42, sides, rot, true, true)
	sb.base.addPrism(0, 0, 0.08, 0.22, 0.36, 0.33, sides, rot, true, true)
	sb.body.addPrism(0, 0, 0.22, 0.32, 0.28, 0.22, sides, rot, true, true)
	// Carved lotus collar at base of sao pillar.
	sb.body.addLathe(sides, rot, [][2]float64{
		{0.32, 0.22},
		{0.36, 0.19},
		{0.40, 0.15},
		{0.43, 0.125},
	}, false, true)

	// Cylindrical sao pillar with subtle entasis and middle decorative ring.
	sb.body.addLathe(14, 0, [][2]float64{
		{0.42, 0.122},
		{0.62, 0.116},
		{0.78, 0.112},
		{0.82, 0.128},
		{0.86, 0.128},
		{0.90, 0.110},
		{1.12, 0.106},
		{1.22, 0.114},
	}, false, false)

	// Lotus-carved flaring hexagonal chudai middle platform.
	sb.body.addLathe(sides, rot, [][2]float64{
		{1.20, 0.115},
		{1.25, 0.16},
		{1.31, 0.24},
		{1.36, 0.31},
		{1.41, 0.31},
		{1.43, 0.27},
	}, true, true)

	// 6-window hibukuro firebox with recessed interior and optional glowing core.
	mpglAddFirebox(sb, 1.42, 1.72, 0.23, sides, rot, lit, false, false)

	// Wide curved hexagonal kasa umbrella roof with upturned corner eaves.
	mpglAddCurvedRoof(sb.body, 1.71, 0.24, 0.56, 0.26, sides, rot, 0.055, true)

	// Lotus-bud hoju finial crowning the roof.
	mpglAddHojuFinial(sb.body, 1.96, 0.11, 0.18, sides, rot)

	if moss {
		mpglAddMossPatchRing(sb.moss, 1.76, 0.36, 0.50, sides, rot, 0.032, rng)
		mpglAddMossPatchRing(sb.moss, 1.40, 0.24, 0.30, sides, rot, 0.022, rng)
		mpglAddMossPatchRing(sb.moss, 0.09, 0.35, 0.42, sides, rot, 0.024, rng)
	}
}

// mpglBuildYukimi builds a low wide-roofed "snow-viewing" pond lantern on 3 or 4 arched legs (~1.15m).
func mpglBuildYukimi(sb *mpglSceneBuilders, lit, moss bool, rng *rand.Rand) {
	const roofSides = 6
	const rot = math.Pi / 6
	legCount := 3
	if rng.Intn(2) == 0 {
		legCount = 4
	}

	// Curved arched stone legs resting on individual stepping pads at y = 0.
	for i := 0; i < legCount; i++ {
		ang := float64(i)*2.0*math.Pi/float64(legCount) + math.Pi/6
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Foot stepping pad in base material.
		footX, footZ := ca*0.36, sa*0.36
		sb.base.addPrism(footX, footZ, 0.00, 0.055, 0.095, 0.085, 8, ang, true, true)

		// Arched leg curving upward and inward to meet the chudai underside.
		p0 := [3]float64{ca * 0.35, 0.04, sa * 0.35}
		p1 := [3]float64{ca * 0.32, 0.34, sa * 0.32}
		p2 := [3]float64{ca * 0.15, 0.47, sa * 0.15}
		mpglAddArchedLeg(sb.body, p0, p1, p2, 0.056, 0.046, 8, 6)
	}

	// Low broad hexagonal chudai platform.
	sb.body.addLathe(roofSides, rot, [][2]float64{
		{0.44, 0.18},
		{0.48, 0.28},
		{0.53, 0.34},
		{0.57, 0.33},
		{0.59, 0.28},
	}, true, true)

	// Low hexagonal hibukuro firebox.
	mpglAddFirebox(sb, 0.58, 0.80, 0.22, roofSides, rot, lit, false, false)

	// Iconic extra-wide gently sloping hexagonal umbrella roof for catching snow.
	mpglAddCurvedRoof(sb.body, 0.79, 0.23, 0.68, 0.23, roofSides, rot, 0.045, true)

	// Compact hoju jewel finial.
	mpglAddHojuFinial(sb.body, 1.01, 0.10, 0.14, roofSides, rot)

	if moss {
		mpglAddMossPatchRing(sb.moss, 0.83, 0.42, 0.62, roofSides, rot, 0.036, rng)
		mpglAddMossPatchRing(sb.moss, 0.56, 0.26, 0.32, roofSides, rot, 0.020, rng)
	}
}

// mpglBuildOribe builds a slender square-pillar tea-garden stone lantern with crescent cutout (~1.45m).
func mpglBuildOribe(sb *mpglSceneBuilders, lit, moss bool, rng *rand.Rand) {
	const sides = 4
	const rot = math.Pi / 4

	// Buried-post look: natural stone collar resting on ground at y = 0.
	sb.base.addPrism(0, 0, 0.00, 0.06, 0.24, 0.21, 8, 0, true, true)
	sb.base.addPrism(0, 0, 0.06, 0.12, 0.16, 0.14, sides, rot, true, true)

	// Slender square stone shaft (sao) with upper carved shoulder.
	sb.body.addBox(0, 0.49, 0, 0.095, 0.38, 0.095)
	// Decorative horizontal bulge near top of post.
	sb.body.addBox(0, 0.84, 0, 0.125, 0.035, 0.125)

	// Square stepped chudai platform.
	sb.body.addPrism(0, 0, 0.87, 0.93, 0.18, 0.24, sides, rot, true, true)
	sb.body.addPrism(0, 0, 0.93, 0.98, 0.25, 0.24, sides, rot, true, true)

	// Square hibukuro firebox with Oribe-style crescent/circular side frame details.
	mpglAddFirebox(sb, 0.98, 1.22, 0.19, sides, rot, lit, false, true)

	// Four-sided pyramidal curved kasa roof.
	mpglAddCurvedRoof(sb.body, 1.21, 0.20, 0.40, 0.16, sides, rot, 0.032, true)

	// Compact square-base hoju finial.
	mpglAddHojuFinial(sb.body, 1.36, 0.075, 0.11, sides, rot)

	if moss {
		mpglAddMossPatchRing(sb.moss, 1.24, 0.24, 0.35, sides, rot, 0.025, rng)
		mpglAddMossPatchRing(sb.moss, 0.07, 0.17, 0.22, 6, 0, 0.022, rng)
	}
}

// mpglBuildBronze builds an ornate verdigris-patina cast-bronze temple courtyard hexagonal lantern (~2.25m).
func mpglBuildBronze(sb *mpglSceneBuilders, lit, moss bool, rng *rand.Rand) {
	const sides = 6
	const rot = math.Pi / 6

	// Stepped bronze and stone temple plinth.
	sb.base.addPrism(0, 0, 0.00, 0.09, 0.46, 0.44, sides, rot, true, true)
	sb.base.addPrism(0, 0, 0.09, 0.20, 0.38, 0.34, sides, rot, true, true)
	sb.body.addLathe(sides, rot, [][2]float64{
		{0.20, 0.31},
		{0.26, 0.26},
		{0.34, 0.29},
		{0.40, 0.21},
		{0.46, 0.14},
	}, true, true)

	// Ringed ornate cast-bronze shaft with bamboo-node bands.
	sb.body.addLathe(16, 0, [][2]float64{
		{0.45, 0.12},
		{0.58, 0.105},
		{0.62, 0.132},
		{0.65, 0.105},
		{0.88, 0.100},
		{0.92, 0.138},
		{0.96, 0.100},
		{1.18, 0.098},
		{1.23, 0.128},
		{1.28, 0.108},
	}, false, false)

	// Ornate lotus-petal chudai gallery with upturned rail rim.
	sb.body.addLathe(sides, rot, [][2]float64{
		{1.27, 0.12},
		{1.32, 0.20},
		{1.38, 0.32},
		{1.43, 0.35},
		{1.47, 0.34},
		{1.49, 0.28},
	}, true, true)

	// Openwork lattice-panel hexagonal hibukuro firebox.
	mpglAddFirebox(sb, 1.48, 1.82, 0.25, sides, rot, lit, true, false)

	// Sweeping flared bronze hexagonal roof with prominent hip ridges.
	mpglAddCurvedRoof(sb.body, 1.81, 0.26, 0.62, 0.27, sides, rot, 0.075, true)

	// Hanging wind-bells (futaku) beneath each of the 6 roof corners.
	for i := 0; i < sides; i++ {
		ang := rot + float64(i)*2.0*math.Pi/float64(sides)
		bx := math.Cos(ang) * 0.56
		bz := math.Sin(ang) * 0.56
		sb.body.addPrism(bx, bz, 1.72, 1.80, 0.022, 0.012, 6, ang, true, true)
		sb.body.addPrism(bx, bz, 1.80, 1.86, 0.006, 0.006, 4, ang, false, false)
	}

	// Tall flame-tipped lotus hoju finial.
	mpglAddHojuFinial(sb.body, 2.07, 0.12, 0.20, sides, rot)

	if moss {
		mpglAddMossPatchRing(sb.moss, 1.87, 0.38, 0.54, sides, rot, 0.024, rng)
		mpglAddMossPatchRing(sb.moss, 0.10, 0.36, 0.43, sides, rot, 0.020, rng)
	}
}

// mpglBuildPagoda builds a multi-tier 1..3-roof miniature stone garden pagoda lantern.
func mpglBuildPagoda(sb *mpglSceneBuilders, tiers int, lit, moss bool, rng *rand.Rand) {
	const sides = 4
	const rot = math.Pi / 4

	// Stepped square stone foundation plinth.
	sb.base.addPrism(0, 0, 0.00, 0.10, 0.48, 0.46, sides, rot, true, true)
	sb.base.addPrism(0, 0, 0.10, 0.22, 0.38, 0.35, sides, rot, true, true)
	sb.body.addPrism(0, 0, 0.22, 0.34, 0.30, 0.25, sides, rot, true, true)

	// Ground-level pedestal shaft leading to the first firebox.
	sb.body.addPrism(0, 0, 0.34, 0.62, 0.20, 0.18, sides, rot, true, true)
	sb.body.addPrism(0, 0, 0.62, 0.70, 0.27, 0.28, sides, rot, true, true)

	curY := 0.70
	for t := 0; t < tiers; t++ {
		shrink := math.Pow(0.82, float64(t))
		chamberH := 0.26 * shrink
		chamberR := 0.22 * shrink
		roofR := 0.48 * shrink
		roofH := 0.18 * shrink
		eaveLift := 0.045 * shrink

		// Every tier has a carved firebox/windowed story; lowest tier carries the main lamp core,
		// upper tiers also glow gently when lit.
		mpglAddFirebox(sb, curY, curY+chamberH, chamberR, sides, rot, lit, false, false)
		curY += chamberH

		// Sweeping square pagoda roof tier.
		mpglAddCurvedRoof(sb.body, curY-0.01, chamberR*1.04, roofR, roofH, sides, rot, eaveLift, true)
		if moss {
			mpglAddMossPatchRing(sb.moss, curY+0.03*shrink, roofR*0.58, roofR*0.86, sides, rot, 0.025*shrink, rng)
		}
		curY += roofH - 0.01

		// Short neck collar between tiers.
		if t < tiers-1 {
			neckH := 0.06 * shrink
			sb.body.addPrism(0, 0, curY, curY+neckH, chamberR*0.72, chamberR*0.78, sides, rot, true, true)
			curY += neckH
		}
	}

	// Sorin spire and hoju jewel finial at the summit.
	sb.body.addPrism(0, 0, curY, curY+0.06, 0.10, 0.07, sides, rot, true, true)
	mpglAddHojuFinial(sb.body, curY+0.05, 0.085, 0.22, 8, 0)

	if moss {
		mpglAddMossPatchRing(sb.moss, 0.11, 0.36, 0.44, sides, rot, 0.026, rng)
	}
}

// mpglBuildMossy builds an aged weathered mossy granite forest-shrine lantern (~1.95m).
func mpglBuildMossy(sb *mpglSceneBuilders, lit, moss bool, rng *rand.Rand) {
	const sides = 6
	const rot = math.Pi / 6

	// Natural irregular stone slab base with weathered stepping rocks.
	sb.base.addPrism(0, 0, 0.00, 0.09, 0.46, 0.43, 8, 0.2, true, true)
	sb.base.addPrism(0.02, -0.01, 0.09, 0.21, 0.35, 0.31, sides, rot, true, true)
	// Small accent mossy boulders flanking the plinth.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.1 + rng.Float64()*0.5
		dist := 0.36 + rng.Float64()*0.06
		rx := 0.09 + rng.Float64()*0.03
		ry := 0.055 + rng.Float64()*0.025
		sb.base.addEllipsoid(math.Cos(ang)*dist, ry*0.65, math.Sin(ang)*dist, rx, ry, rx*0.85, 7, 4)
	}

	// Weathered tapered stone pillar.
	sb.body.addLathe(12, 0, [][2]float64{
		{0.20, 0.22},
		{0.29, 0.145},
		{0.42, 0.125},
		{0.78, 0.115},
		{1.08, 0.112},
		{1.15, 0.130},
	}, false, false)

	// Thick weathered chudai platform.
	sb.body.addLathe(sides, rot, [][2]float64{
		{1.14, 0.13},
		{1.20, 0.21},
		{1.26, 0.30},
		{1.32, 0.31},
		{1.35, 0.27},
	}, true, true)

	// Weathered hexagonal firebox.
	mpglAddFirebox(sb, 1.34, 1.62, 0.225, sides, rot, lit, false, false)

	// Heavy stone umbrella roof with gently softened eaves.
	mpglAddCurvedRoof(sb.body, 1.61, 0.23, 0.54, 0.24, sides, rot, 0.042, true)

	// Rounded weathered hoju finial.
	mpglAddHojuFinial(sb.body, 1.84, 0.105, 0.15, sides, rot)

	// Subtle organic weathering perturbation on body and base (keeping bottom plane flat).
	mpglApplyWeathering(sb.body, 0.008, 0.25, rng)
	mpglApplyWeathering(sb.base, 0.009, 0.05, rng)

	if moss {
		// Lush thick forest moss caps on roof, chudai ledge, and stepping plinth.
		mpglAddMossPatchRing(sb.moss, 1.66, 0.30, 0.50, sides, rot, 0.044, rng)
		mpglAddMossPatchRing(sb.moss, 1.77, 0.14, 0.28, sides, rot, 0.036, rng)
		mpglAddMossPatchRing(sb.moss, 1.32, 0.23, 0.30, sides, rot, 0.030, rng)
		mpglAddMossPatchRing(sb.moss, 0.10, 0.32, 0.43, 8, 0.2, 0.034, rng)
	}
}

// -----------------------------------------------------------------------------
// Architectural component helpers
// -----------------------------------------------------------------------------

// mpglAddFirebox constructs an open-window hibukuro fire chamber with corner pillars,
// sill/lintel rings, recessed interior chamber, optional lattice/crescent mullions,
// and optional glowing candle/paper core.
func mpglAddFirebox(sb *mpglSceneBuilders, y0, y1, radius float64, sides int, rot float64, lit, lattice, oribeCutout bool) {
	h := y1 - y0
	if h <= 1e-6 {
		return
	}
	sillH := h * 0.11
	lintelH := h * 0.11

	// Lower sill and upper lintel rings.
	sb.body.addPrism(0, 0, y0, y0+sillH, radius*1.02, radius*0.98, sides, rot, true, true)
	sb.body.addPrism(0, 0, y1-lintelH, y1, radius*0.98, radius*1.04, sides, rot, true, true)

	// Corner pillars framing the open windows.
	pillarR := radius * 0.14
	if sides == 4 {
		pillarR = radius * 0.17
	}
	pillarRingR := radius * 0.86
	for i := 0; i < sides; i++ {
		ang := rot + float64(i)*2.0*math.Pi/float64(sides)
		px := math.Cos(ang) * pillarRingR
		pz := math.Sin(ang) * pillarRingR
		sb.body.addPrism(px, pz, y0+sillH*0.8, y1-lintelH*0.8, pillarR, pillarR*0.94, 6, ang, true, true)
	}

	// Optional bronze openwork lattice mullions or Oribe crescent-cutout side bars.
	if lattice || oribeCutout {
		midY := (y0 + y1) * 0.5
		for i := 0; i < sides; i++ {
			a0 := rot + float64(i)*2.0*math.Pi/float64(sides)
			a1 := rot + float64(i+1)*2.0*math.Pi/float64(sides)
			am := (a0 + a1) * 0.5
			edgeR := pillarRingR * math.Cos(math.Pi/float64(sides))
			cx := math.Cos(am) * edgeR
			cz := math.Sin(am) * edgeR
			tang := [3]float64{-math.Sin(am), 0, math.Cos(am)}
			norm := [3]float64{math.Cos(am), 0, math.Sin(am)}
			up := [3]float64{0, 1, 0}
			span := pillarRingR * math.Sin(math.Pi/float64(sides)) * 0.82

			if lattice {
				// Horizontal and vertical filigree bars.
				sb.body.addOrientedBox([3]float64{cx, midY, cz}, tang, up, norm, span, h*0.03, radius*0.03)
				sb.body.addOrientedBox([3]float64{cx, midY, cz}, tang, up, norm, radius*0.03, h*0.38, radius*0.03)
			} else if oribeCutout && i%2 == 1 {
				// Carved side panel with upper and lower bars leaving a crescent/circle window aperture.
				sb.body.addOrientedBox([3]float64{cx, y0 + h*0.26, cz}, tang, up, norm, span, h*0.10, radius*0.06)
				sb.body.addOrientedBox([3]float64{cx, y1 - h*0.26, cz}, tang, up, norm, span, h*0.10, radius*0.06)
			}
		}
	}

	// Dark recessed firebox interior (floor dish, ceiling baffle, and inner rear core liner).
	innerR := radius * 0.62
	sb.firebox.addPrism(0, 0, y0+sillH*0.85, y0+sillH+0.025, innerR, innerR*0.92, sides, rot, true, true)
	sb.firebox.addPrism(0, 0, y1-lintelH-0.025, y1-lintelH*0.85, innerR*0.92, innerR, sides, rot, true, true)
	if !lit {
		// Unlit dark candle stub / stone hearth core inside the shadowed chamber.
		sb.firebox.addPrism(0, 0, y0+sillH+0.02, y0+h*0.48, radius*0.16, radius*0.14, 8, 0, true, true)
	}

	// Warm glowing candle / shoji-paper lantern core.
	if lit {
		coreR := radius * 0.44
		sb.core.addPrism(0, 0, y0+sillH+0.015, y1-lintelH-0.015, coreR, coreR*0.96, sides, rot, true, true)
		// Inner candle flame peak.
		flameY0 := y0 + h*0.38
		flameY1 := y1 - lintelH - 0.02
		sb.core.addLathe(8, 0, [][2]float64{
			{flameY0, coreR * 0.34},
			{(flameY0 + flameY1) * 0.55, coreR * 0.24},
			{flameY1, 0.006},
		}, true, true)
	}
}

// mpglAddCurvedRoof builds a sweeping N-sided Japanese kasa umbrella roof with upturned eaves
// and optional corner hip ridge ribs.
func mpglAddCurvedRoof(b *mpglBuilder, yBase, innerR, outerR, height float64, sides int, rot, eaveLift float64, withRidges bool) {
	// Sweeping roof profile from underside soffit around the upturned eave lip to the summit.
	profile := [][2]float64{
		{yBase, innerR},
		{yBase - 0.015, outerR * 0.90},
		{yBase + eaveLift*0.45, outerR},
		{yBase + eaveLift + 0.028, outerR * 0.99},
		{yBase + height*0.36, outerR * 0.72},
		{yBase + height*0.66, outerR * 0.44},
		{yBase + height*0.88, outerR * 0.23},
		{yBase + height, innerR * 0.48},
	}
	b.addLathe(sides, rot, profile, true, true)

	if withRidges {
		// Decorative hip ridges (kudari-mune) and upturned corner curls (warabite) along each corner.
		for i := 0; i < sides; i++ {
			ang := rot + float64(i)*2.0*math.Pi/float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pTop := [3]float64{ca * innerR * 0.52, yBase + height + 0.008, sa * innerR * 0.52}
			pMid := [3]float64{ca * outerR * 0.62, yBase + height*0.46, sa * outerR * 0.62}
			pTip := [3]float64{ca * (outerR * 1.02), yBase + eaveLift + 0.042, sa * (outerR * 1.02)}
			mpglAddArchedLeg(b, pTop, pMid, pTip, 0.018, 0.022, 6, 4)
			// Upturned warabite scroll nub at the corner tip.
			b.addEllipsoid(ca*(outerR*1.01), yBase+eaveLift+0.055, sa*(outerR*1.01), 0.026, 0.024, 0.026, 6, 4)
		}
	}
}

// mpglAddHojuFinial builds the lotus-petal seat (ukebana) and sacred jewel bud (hoju) finial.
func mpglAddHojuFinial(b *mpglBuilder, yBase, radius, height float64, sides int, rot float64) {
	b.addLathe(sides, rot, [][2]float64{
		{yBase, radius * 1.05},
		{yBase + height*0.16, radius * 1.22},
		{yBase + height*0.26, radius * 0.68},
		{yBase + height*0.42, radius * 0.88},
		{yBase + height*0.64, radius * 0.72},
		{yBase + height*0.84, radius * 0.34},
		{yBase + height, 0.005},
	}, true, true)
}

// mpglAddArchedLeg sweeps a polygonal tube along a quadratic Bezier curve p0->p1->p2.
func mpglAddArchedLeg(b *mpglBuilder, p0, p1, p2 [3]float64, r0, r1 float64, steps, radialSides int) {
	if steps < 2 {
		steps = 2
	}
	if radialSides < 3 {
		radialSides = 3
	}
	pts := make([][3]float64, steps+1)
	rads := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		omt := 1.0 - t
		pts[i] = [3]float64{
			omt*omt*p0[0] + 2*omt*t*p1[0] + t*t*p2[0],
			omt*omt*p0[1] + 2*omt*t*p1[1] + t*t*p2[1],
			omt*omt*p0[2] + 2*omt*t*p1[2] + t*t*p2[2],
		}
		rads[i] = r0 + (r1-r0)*t
	}
	for i := 0; i < steps; i++ {
		capStart := i == 0
		capEnd := i == steps-1
		b.addSegment(pts[i], pts[i+1], rads[i], rads[i+1], radialSides, capStart, capEnd)
	}
}

// mpglAddMossPatchRing scatters deterministic organic moss cushion caps around a ring.
func mpglAddMossPatchRing(b *mpglBuilder, y, rMin, rMax float64, sides int, rot, thickness float64, rng *rand.Rand) {
	patches := sides * 2
	for i := 0; i < patches; i++ {
		ang := rot + float64(i)*2.0*math.Pi/float64(patches) + (rng.Float64()-0.5)*0.22
		r := rMin + rng.Float64()*(rMax-rMin)
		cx := math.Cos(ang) * r
		cz := math.Sin(ang) * r
		rx := (rMax-rMin)*0.55 + rng.Float64()*0.035 + 0.035
		rz := rx * (0.75 + rng.Float64()*0.45)
		ry := thickness * (0.75 + rng.Float64()*0.55)
		b.addEllipsoid(cx, y+ry*0.35, cz, rx, ry, rz, 7, 4)
	}
}

// mpglApplyWeathering adds subtle deterministic organic vertex displacement above minY.
func mpglApplyWeathering(b *mpglBuilder, amp, minY float64, rng *rand.Rand) {
	for i, p := range b.pos {
		if float64(p.Y) < minY {
			continue
		}
		// Quantized spatial hash mixed with deterministic RNG seed offset so shared seam vertices move together.
		qx := math.Round(float64(p.X)*200) * 0.005
		qy := math.Round(float64(p.Y)*200) * 0.005
		qz := math.Round(float64(p.Z)*200) * 0.005
		phase := qx*19.3 + qy*27.1 + qz*31.7 + float64(rng.Intn(1000))*0.0001
		dx := math.Sin(phase*1.7) * amp
		dy := math.Cos(phase*2.3) * amp * 0.45
		dz := math.Sin(phase*2.9+1.1) * amp
		b.pos[i] = math3d.Vec3{
			X: p.X + float32(dx),
			Y: p.Y + float32(dy),
			Z: p.Z + float32(dz),
		}
	}
}

// -----------------------------------------------------------------------------
// Geometry builder & math helpers
// -----------------------------------------------------------------------------

type mpglBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mpglBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

func (b *mpglBuilder) groundAndScale(shiftY, scale float64) {
	for i, p := range b.pos {
		b.pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * scale),
			Y: float32((float64(p.Y) + shiftY) * scale),
			Z: float32(float64(p.Z) * scale),
		}
	}
}

func (b *mpglBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	n = mpglVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mpglBuilder) addTri(i0, i1, i2 uint32) {
	p0 := [3]float64{float64(b.pos[i0].X), float64(b.pos[i0].Y), float64(b.pos[i0].Z)}
	p1 := [3]float64{float64(b.pos[i1].X), float64(b.pos[i1].Y), float64(b.pos[i1].Z)}
	p2 := [3]float64{float64(b.pos[i2].X), float64(b.pos[i2].Y), float64(b.pos[i2].Z)}
	face := mpglVecCross(mpglVecSub(p1, p0), mpglVecSub(p2, p0))
	avgN := [3]float64{
		float64(b.nrm[i0].X + b.nrm[i1].X + b.nrm[i2].X),
		float64(b.nrm[i0].Y + b.nrm[i1].Y + b.nrm[i2].Y),
		float64(b.nrm[i0].Z + b.nrm[i1].Z + b.nrm[i2].Z),
	}
	if mpglVecDot(face, avgN) < 0 {
		i1, i2 = i2, i1
	}
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mpglBuilder) addPrism(cx, cz, y0, y1, r0, r1 float64, sides int, rot float64, capBottom, capTop bool) {
	if sides < 3 || y1 <= y0 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slope := math.Hypot(dy, dr)
	ny := dr / slope
	nr := dy / slope

	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := rot + f0*2.0*math.Pi
		a1 := rot + f1*2.0*math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0 := [3]float64{c0 * nr, ny, s0 * nr}
		n1 := [3]float64{c1 * nr, ny, s1 * nr}

		v00 := b.addVert([3]float64{cx + c0*r0, y0, cz + s0*r0}, n0, f0, 0)
		v10 := b.addVert([3]float64{cx + c1*r0, y0, cz + s1*r0}, n1, f1, 0)
		v11 := b.addVert([3]float64{cx + c1*r1, y1, cz + s1*r1}, n1, f1, 1)
		v01 := b.addVert([3]float64{cx + c0*r1, y1, cz + s0*r1}, n0, f0, 1)
		b.addTri(v00, v10, v11)
		b.addTri(v00, v11, v01)
	}

	if capBottom && r0 > 1e-6 {
		n := [3]float64{0, -1, 0}
		center := b.addVert([3]float64{cx, y0, cz}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := rot + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.addVert([3]float64{cx + c*r0, y0, cz + s*r0}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.addTri(center, ring[(i+1)%sides], ring[i])
		}
	}

	if capTop && r1 > 1e-6 {
		n := [3]float64{0, 1, 0}
		center := b.addVert([3]float64{cx, y1, cz}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := rot + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.addVert([3]float64{cx + c*r1, y1, cz + s*r1}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.addTri(center, ring[i], ring[(i+1)%sides])
		}
	}
}

// addLathe lofts an N-sided polygonal profile of [y, radius] rings.
func (b *mpglBuilder) addLathe(sides int, rot float64, profile [][2]float64, capBottom, capTop bool) {
	if sides < 3 || len(profile) < 2 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		y0, r0 := profile[k][0], profile[k][1]
		y1, r1 := profile[k+1][0], profile[k+1][1]
		dy := y1 - y0
		dr := r0 - r1
		slope := math.Hypot(dy, dr)
		if slope < 1e-9 {
			continue
		}
		ny := dr / slope
		nr := dy / slope
		v0 := float64(k) / float64(len(profile)-1)
		v1 := float64(k+1) / float64(len(profile)-1)

		for i := 0; i < sides; i++ {
			f0 := float64(i) / float64(sides)
			f1 := float64(i+1) / float64(sides)
			a0 := rot + f0*2.0*math.Pi
			a1 := rot + f1*2.0*math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			n0 := [3]float64{c0 * nr, ny, s0 * nr}
			n1 := [3]float64{c1 * nr, ny, s1 * nr}

			q00 := b.addVert([3]float64{c0 * r0, y0, s0 * r0}, n0, f0, v0)
			q10 := b.addVert([3]float64{c1 * r0, y0, s1 * r0}, n1, f1, v0)
			q11 := b.addVert([3]float64{c1 * r1, y1, s1 * r1}, n1, f1, v1)
			q01 := b.addVert([3]float64{c0 * r1, y1, s0 * r1}, n0, f0, v1)
			b.addTri(q00, q10, q11)
			b.addTri(q00, q11, q01)
		}
	}

	if capBottom && profile[0][1] > 1e-6 {
		y0, r0 := profile[0][0], profile[0][1]
		n := [3]float64{0, -1, 0}
		center := b.addVert([3]float64{0, y0, 0}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := rot + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.addVert([3]float64{c * r0, y0, s * r0}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.addTri(center, ring[(i+1)%sides], ring[i])
		}
	}

	last := profile[len(profile)-1]
	if capTop && last[1] > 1e-6 {
		y1, r1 := last[0], last[1]
		n := [3]float64{0, 1, 0}
		center := b.addVert([3]float64{0, y1, 0}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := rot + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.addVert([3]float64{c * r1, y1, s * r1}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.addTri(center, ring[i], ring[(i+1)%sides])
		}
	}
}

func (b *mpglBuilder) addSegment(p0, p1 [3]float64, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 3 {
		sides = 3
	}
	delta := mpglVecSub(p1, p0)
	length := mpglVecLen(delta)
	if length < 1e-9 {
		return
	}
	axis := mpglVecScale(delta, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mpglVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mpglVecNorm(mpglVecCross(ref, axis))
	vAxis := mpglVecNorm(mpglVecCross(axis, uAxis))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := f0 * 2.0 * math.Pi
		a1 := f1 * 2.0 * math.Pi

		dir0 := mpglVecAdd(mpglVecScale(uAxis, math.Cos(a0)), mpglVecScale(vAxis, math.Sin(a0)))
		dir1 := mpglVecAdd(mpglVecScale(uAxis, math.Cos(a1)), mpglVecScale(vAxis, math.Sin(a1)))

		q00 := mpglVecAdd(p0, mpglVecScale(dir0, r0))
		q10 := mpglVecAdd(p0, mpglVecScale(dir1, r0))
		q11 := mpglVecAdd(p1, mpglVecScale(dir1, r1))
		q01 := mpglVecAdd(p1, mpglVecScale(dir0, r1))

		n0 := mpglVecAdd(mpglVecScale(dir0, nRadial), mpglVecScale(axis, nAxial))
		n1 := mpglVecAdd(mpglVecScale(dir1, nRadial), mpglVecScale(axis, nAxial))

		v00 := b.addVert(q00, n0, f0, 0)
		v10 := b.addVert(q10, n1, f1, 0)
		v11 := b.addVert(q11, n1, f1, 1)
		v01 := b.addVert(q01, n0, f0, 1)
		b.addTri(v00, v10, v11)
		b.addTri(v00, v11, v01)
	}

	if capStart && r0 > 1e-6 {
		n := mpglVecScale(axis, -1)
		center := b.addVert(p0, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mpglVecAdd(mpglVecScale(uAxis, c), mpglVecScale(vAxis, s))
			ring[i] = b.addVert(mpglVecAdd(p0, mpglVecScale(dir, r0)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.addTri(center, ring[(i+1)%sides], ring[i])
		}
	}

	if capEnd && r1 > 1e-6 {
		n := axis
		center := b.addVert(p1, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mpglVecAdd(mpglVecScale(uAxis, c), mpglVecScale(vAxis, s))
			ring[i] = b.addVert(mpglVecAdd(p1, mpglVecScale(dir, r1)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.addTri(center, ring[i], ring[(i+1)%sides])
		}
	}
}

func (b *mpglBuilder) addBox(cx, cy, cz, hx, hy, hz float64) {
	b.addOrientedBox([3]float64{cx, cy, cz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, hx, hy, hz)
}

func (b *mpglBuilder) addOrientedBox(center, ax, ay, az [3]float64, hx, hy, hz float64) {
	ax = mpglVecNorm(ax)
	ay = mpglVecNorm(ay)
	az = mpglVecNorm(az)
	corner := func(sx, sy, sz float64) [3]float64 {
		return mpglVecAdd(
			mpglVecAdd(center, mpglVecScale(ax, sx*hx)),
			mpglVecAdd(mpglVecScale(ay, sy*hy), mpglVecScale(az, sz*hz)),
		)
	}
	addQuad := func(p0, p1, p2, p3, n [3]float64) {
		v0 := b.addVert(p0, n, 0, 0)
		v1 := b.addVert(p1, n, 1, 0)
		v2 := b.addVert(p2, n, 1, 1)
		v3 := b.addVert(p3, n, 0, 1)
		b.addTri(v0, v1, v2)
		b.addTri(v0, v2, v3)
	}
	addQuad(corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1), corner(1, -1, 1), ax)
	addQuad(corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1), corner(-1, -1, -1), mpglVecScale(ax, -1))
	addQuad(corner(-1, 1, -1), corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), ay)
	addQuad(corner(-1, -1, 1), corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), mpglVecScale(ay, -1))
	addQuad(corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1), az)
	addQuad(corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1), mpglVecScale(az, -1))
}

func (b *mpglBuilder) addEllipsoid(cx, cy, cz, rx, ry, rz float64, slices, stacks int) {
	if slices < 4 {
		slices = 4
	}
	if stacks < 3 {
		stacks = 3
	}
	for j := 0; j < stacks; j++ {
		v0 := float64(j) / float64(stacks)
		v1 := float64(j+1) / float64(stacks)
		phi0 := (v0 - 0.5) * math.Pi
		phi1 := (v1 - 0.5) * math.Pi
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for i := 0; i < slices; i++ {
			u0 := float64(i) / float64(slices)
			u1 := float64(i+1) / float64(slices)
			th0 := u0 * 2.0 * math.Pi
			th1 := u1 * 2.0 * math.Pi
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			pt := func(cp, sp, ct, st float64) ([3]float64, [3]float64) {
				p := [3]float64{cx + rx*cp*ct, cy + ry*sp, cz + rz*cp*st}
				n := [3]float64{cp * ct / math.Max(rx, 1e-6), sp / math.Max(ry, 1e-6), cp * st / math.Max(rz, 1e-6)}
				return p, n
			}
			p00, n00 := pt(cp0, sp0, ct0, st0)
			p10, n10 := pt(cp0, sp0, ct1, st1)
			p11, n11 := pt(cp1, sp1, ct1, st1)
			p01, n01 := pt(cp1, sp1, ct0, st0)

			q00 := b.addVert(p00, n00, u0, v0)
			q10 := b.addVert(p10, n10, u1, v0)
			q11 := b.addVert(p11, n11, u1, v1)
			q01 := b.addVert(p01, n01, u0, v1)
			if j > 0 {
				b.addTri(q00, q10, q11)
			}
			if j < stacks-1 {
				b.addTri(q00, q11, q01)
			}
		}
	}
}

func mpglCombinedBounds(builders ...*mpglBuilder) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, b := range builders {
		for _, p := range b.pos {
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
	}
	return bMin, bMax
}

func mpglHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mpglSRGBToLinear(float64(r) / 255.0),
		mpglSRGBToLinear(float64(g) / 255.0),
		mpglSRGBToLinear(float64(b) / 255.0),
	}
}

func mpglSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mpglCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mpglVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mpglVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mpglVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mpglVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mpglVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mpglVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mpglVecNorm(a [3]float64) [3]float64 {
	l := mpglVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mpglWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpagodalantern-*.tmp")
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
