package meshar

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	marcDefaultPreset = "medieval"
	marcDefaultScale  = 1.0
	marcDefaultArrows = 5
	marcDefaultBows   = 2
	marcDefaultQuiver = true
	marcDefaultSeed   = int64(1)

	marcMinArrows = 0
	marcMaxArrows = 12
	marcMinBows   = 0
	marcMaxBows   = 4
)

var MesharcheryCommand = &clikit.Command{
	Name:    "mesharchery",
	Summary: "Generate procedural archery target, tripod easel, bow rack, quiver, kyudo mato, and training range GLBs (medieval, olympic, range, kyudo, quiver, strawbale)",
	Define:  marcArcheryDefine,
}

type marcOptions struct {
	Preset string
	Scale  float64
	Arrows int
	Bows   int
	Quiver bool
	Theme  string
	Seed   int64
}

type marcReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Theme     string     `json:"theme"`
	Scale     float64    `json:"scale"`
	Arrows    int        `json:"arrows"`
	Bows      int        `json:"bows"`
	Quiver    bool       `json:"quiver"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type marcArcheryResult struct {
	clikit.Result
	marcReport
}

func marcArcheryDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		arrows  int
		bows    int
		quiver  bool
		theme   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", marcDefaultPreset, "archery `style`: medieval, olympic, range, kyudo, quiver, or strawbale")
	fs.Float64Var(&scale, "scale", marcDefaultScale, "uniform world `scale` multiplier (> 0)")
	fs.IntVar(&arrows, "arrows", marcDefaultArrows, "number of embedded `arrows` in target (0..12)")
	fs.IntVar(&bows, "bows", marcDefaultBows, "number of `bows` on rack or stand (0..4)")
	fs.BoolVar(&quiver, "quiver", marcDefaultQuiver, "include standing leather quiver filled with arrows")
	fs.StringVar(&theme, "theme", "", "material `theme`: medieval, olympic, woodland, or kyudo (empty uses style default)")
	fs.Int64Var(&seed, "seed", marcDefaultSeed, "deterministic PRNG `seed` for arrow dispersion and wood variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh archery takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh archery needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !marcValidPreset(preset) {
			return clikit.Usagef("-style must be medieval, olympic, range, kyudo, quiver, or strawbale, got %q", preset)
		}

		if !marcIsFinite(scale) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if arrows < marcMinArrows || arrows > marcMaxArrows {
			return clikit.Usagef("-arrows must be in [%d, %d], got %d", marcMinArrows, marcMaxArrows, arrows)
		}
		if bows < marcMinBows || bows > marcMaxBows {
			return clikit.Usagef("-bows must be in [%d, %d], got %d", marcMinBows, marcMaxBows, bows)
		}

		theme = strings.ToLower(strings.TrimSpace(theme))
		if theme != "" && !marcValidTheme(theme) {
			return clikit.Usagef("-theme must be medieval, olympic, woodland, or kyudo, got %q", theme)
		}

		opts := marcOptions{
			Preset: preset,
			Scale:  scale,
			Arrows: arrows,
			Bows:   bows,
			Quiver: quiver,
			Theme:  theme,
			Seed:   seed,
		}

		rep, err := marcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := marcArcheryResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "mesharchery"},
			marcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, theme=%s, scale=%.2f, arrows=%d, bows=%d, quiver=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Theme, rep.Scale, rep.Arrows, rep.Bows, rep.Quiver, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func marcValidPreset(p string) bool {
	switch p {
	case "medieval", "olympic", "range", "kyudo", "quiver", "strawbale":
		return true
	default:
		return false
	}
}

func marcValidTheme(t string) bool {
	switch t {
	case "medieval", "olympic", "woodland", "kyudo":
		return true
	default:
		return false
	}
}

func marcDefaultThemeForPreset(preset string) string {
	switch preset {
	case "olympic":
		return "olympic"
	case "kyudo":
		return "kyudo"
	case "strawbale":
		return "woodland"
	default:
		return "medieval"
	}
}

// ============================================================================
// Material Slots & Themes
// ============================================================================

type marcMatSlot int

const (
	marcMatBoss marcMatSlot = iota
	marcMatRingGold
	marcMatRingRed
	marcMatRingBlue
	marcMatRingBlack
	marcMatRingWhite
	marcMatFrame
	marcMatLeather
	marcMatShaft
	marcMatFletching
	marcMatSteel
	marcMatBow
	marcMatCount
)

type marcPalette struct {
	boss      [3]float64
	ringGold  [3]float64
	ringRed   [3]float64
	ringBlue  [3]float64
	ringBlack [3]float64
	ringWhite [3]float64
	frame     [3]float64
	leather   [3]float64
	shaft     [3]float64
	fletching [3]float64
	steel     [3]float64
	bow       [3]float64

	frameMetallic float32
	frameRough    float32
	bossRough     float32
	bowMetallic   float32
	bowRough      float32
}

func marcThemePalette(theme string) marcPalette {
	switch theme {
	case "olympic":
		return marcPalette{
			boss:          marcRGB(0x2d, 0x31, 0x38), // high-density dark foam
			ringGold:      marcRGB(0xf2, 0xc2, 0x1a), // FITA gold
			ringRed:       marcRGB(0xd9, 0x26, 0x26), // FITA red
			ringBlue:      marcRGB(0x1e, 0x74, 0xc8), // FITA blue
			ringBlack:     marcRGB(0x1c, 0x1e, 0x22), // FITA black
			ringWhite:     marcRGB(0xf0, 0xf1, 0xf3), // FITA white
			frame:         marcRGB(0x52, 0x59, 0x64), // galvanized steel tripod
			leather:       marcRGB(0x28, 0x3c, 0x58), // synthetic sport quiver
			shaft:         marcRGB(0x22, 0x24, 0x28), // carbon fiber shaft
			fletching:     marcRGB(0x2e, 0xd4, 0x62), // neon sport vanes
			steel:         marcRGB(0xb8, 0xc0, 0xc8), // stainless tips & hardware
			bow:           marcRGB(0x1f, 0x4f, 0x8f), // anodized recurve limbs
			frameMetallic: 0.72,
			frameRough:    0.38,
			bossRough:     0.84,
			bowMetallic:   0.45,
			bowRough:      0.34,
		}
	case "woodland":
		return marcPalette{
			boss:          marcRGB(0xb8, 0x9b, 0x56), // dried golden hay bale
			ringGold:      marcRGB(0xdc, 0xa8, 0x24), // muted gold
			ringRed:       marcRGB(0xa6, 0x2c, 0x24), // rustic crimson
			ringBlue:      marcRGB(0x2c, 0x55, 0x72), // slate blue
			ringBlack:     marcRGB(0x24, 0x22, 0x20), // charcoal ring
			ringWhite:     marcRGB(0xe2, 0xd8, 0xc2), // weathered parchment paper
			frame:         marcRGB(0x5c, 0x45, 0x2f), // rough forest timber
			leather:       marcRGB(0x4a, 0x35, 0x22), // oiled dark hide
			shaft:         marcRGB(0x8e, 0x70, 0x4b), // ash wood shaft
			fletching:     marcRGB(0x4b, 0x7c, 0x3e), // forest green feathers
			steel:         marcRGB(0x6e, 0x72, 0x76), // forged iron
			bow:           marcRGB(0x6e, 0x47, 0x27), // yew longbow
			frameMetallic: 0.03,
			frameRough:    0.88,
			bossRough:     0.94,
			bowMetallic:   0.04,
			bowRough:      0.56,
		}
	case "kyudo":
		return marcPalette{
			boss:          marcRGB(0xa9, 0x94, 0x72), // packed azuchi sand mound
			ringGold:      marcRGB(0xc8, 0x9b, 0x3c), // subtle brass accent
			ringRed:       marcRGB(0xa8, 0x28, 0x22), // vermilion accent
			ringBlue:      marcRGB(0x2e, 0x44, 0x5c), // indigo wrap
			ringBlack:     marcRGB(0x16, 0x16, 0x18), // sumi ink mato rings
			ringWhite:     marcRGB(0xf2, 0xee, 0xe4), // washi paper mato face
			frame:         marcRGB(0xb8, 0x94, 0x62), // hinoki cypress timber
			leather:       marcRGB(0x3a, 0x26, 0x1c), // lacquered quiver
			shaft:         marcRGB(0xb6, 0x9a, 0x64), // bamboo ya shaft
			fletching:     marcRGB(0xdc, 0xd6, 0xc8), // natural eagle-style fletching
			steel:         marcRGB(0x7c, 0x80, 0x86), // forged steel point
			bow:           marcRGB(0x26, 0x18, 0x14), // dark urushi-lacquered yumi
			frameMetallic: 0.02,
			frameRough:    0.78,
			bossRough:     0.92,
			bowMetallic:   0.08,
			bowRough:      0.32,
		}
	default: // medieval
		return marcPalette{
			boss:          marcRGB(0xc8, 0xa8, 0x62), // woven golden straw boss
			ringGold:      marcRGB(0xe6, 0xb4, 0x22), // heraldic gold bullseye
			ringRed:       marcRGB(0xb8, 0x28, 0x24), // painted red ring
			ringBlue:      marcRGB(0x24, 0x54, 0x96), // painted blue ring
			ringBlack:     marcRGB(0x20, 0x20, 0x22), // pitch black ring
			ringWhite:     marcRGB(0xe8, 0xe2, 0xd2), // off-white chalk ring
			frame:         marcRGB(0x6e, 0x4e, 0x32), // weathered oak tripod
			leather:       marcRGB(0x5c, 0x34, 0x1e), // saddle leather quiver
			shaft:         marcRGB(0x9a, 0x7c, 0x54), // birch wood shaft
			fletching:     marcRGB(0xc4, 0x32, 0x28), // crimson feather fletching
			steel:         marcRGB(0x7e, 0x84, 0x8c), // forged steel bodkin
			bow:           marcRGB(0x7c, 0x4c, 0x26), // seasoned yew wood
			frameMetallic: 0.03,
			frameRough:    0.85,
			bossRough:     0.92,
			bowMetallic:   0.04,
			bowRough:      0.52,
		}
	}
}

func marcBuildMaterials(theme string) [marcMatCount]scenemodel.Material {
	p := marcThemePalette(theme)
	mk := func(name string, c [3]float64, metal, rough float32) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1},
			Metallic:  metal,
			Roughness: rough,
		}
	}
	return [marcMatCount]scenemodel.Material{
		marcMatBoss:      mk("archery_boss", p.boss, 0.02, p.bossRough),
		marcMatRingGold:  mk("archery_ring_gold", p.ringGold, 0.05, 0.62),
		marcMatRingRed:   mk("archery_ring_red", p.ringRed, 0.02, 0.68),
		marcMatRingBlue:  mk("archery_ring_blue", p.ringBlue, 0.02, 0.68),
		marcMatRingBlack: mk("archery_ring_black", p.ringBlack, 0.02, 0.72),
		marcMatRingWhite: mk("archery_ring_white", p.ringWhite, 0.02, 0.74),
		marcMatFrame:     mk("archery_frame", p.frame, p.frameMetallic, p.frameRough),
		marcMatLeather:   mk("archery_leather", p.leather, 0.05, 0.64),
		marcMatShaft:     mk("archery_shaft", p.shaft, 0.03, 0.68),
		marcMatFletching: mk("archery_fletching", p.fletching, 0.01, 0.80),
		marcMatSteel:     mk("archery_steel", p.steel, 0.86, 0.28),
		marcMatBow:       mk("archery_bow", p.bow, p.bowMetallic, p.bowRough),
	}
}

// ============================================================================
// Builder Entrypoint & GLB Export
// ============================================================================

func marcBuildArchery(opts marcOptions) (*scenemodel.Built, marcReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = marcDefaultPreset
	}
	if !marcValidPreset(preset) {
		return nil, marcReport{}, fmt.Errorf("gen mesh archery: invalid style %q", preset)
	}
	if !marcIsFinite(opts.Scale) || opts.Scale <= 0 {
		return nil, marcReport{}, fmt.Errorf("gen mesh archery: scale must be finite and > 0, got %v", opts.Scale)
	}
	if opts.Arrows < marcMinArrows || opts.Arrows > marcMaxArrows {
		return nil, marcReport{}, fmt.Errorf("gen mesh archery: arrows must be in [%d, %d], got %d", marcMinArrows, marcMaxArrows, opts.Arrows)
	}
	if opts.Bows < marcMinBows || opts.Bows > marcMaxBows {
		return nil, marcReport{}, fmt.Errorf("gen mesh archery: bows must be in [%d, %d], got %d", marcMinBows, marcMaxBows, opts.Bows)
	}
	theme := strings.ToLower(strings.TrimSpace(opts.Theme))
	if theme == "" {
		theme = marcDefaultThemeForPreset(preset)
	}
	if !marcValidTheme(theme) {
		return nil, marcReport{}, fmt.Errorf("gen mesh archery: invalid theme %q", theme)
	}

	b := marcNewBuilder(opts.Seed)
	switch preset {
	case "medieval":
		marcBuildPresetMedieval(b, opts)
	case "olympic":
		marcBuildPresetOlympic(b, opts)
	case "range":
		marcBuildPresetRange(b, opts)
	case "kyudo":
		marcBuildPresetKyudo(b, opts)
	case "quiver":
		marcBuildPresetQuiver(b, opts)
	case "strawbale":
		marcBuildPresetStrawbale(b, opts)
	}

	// Ground cleanly on y = 0 and apply uniform scale.
	b.groundAndScale(opts.Scale)

	mats := marcBuildMaterials(theme)
	parts := make([]scenemodel.Part, 0, marcMatCount)
	matNames := make([]string, 0, marcMatCount)
	for slot := marcMatSlot(0); slot < marcMatCount; slot++ {
		sm := b.slots[slot]
		if len(sm.pos) == 0 || len(sm.idx) == 0 {
			continue
		}
		idx := len(parts)
		parts = append(parts, scenemodel.Part{
			Mesh:       sm.toMesh(),
			MeshID:     uint32(idx),
			MaterialID: uint32(idx),
			Material:   mats[slot],
		})
		matNames = append(matNames, mats[slot].Name)
	}
	if len(parts) == 0 {
		return nil, marcReport{}, fmt.Errorf("gen mesh archery: style %q produced no geometry", preset)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("archery")
	if err := root.AddChild(node); err != nil {
		return nil, marcReport{}, fmt.Errorf("gen mesh archery: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"archery": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "archery",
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

	rep := marcReport{
		Preset:    preset,
		Theme:     theme,
		Scale:     opts.Scale,
		Arrows:    opts.Arrows,
		Bows:      opts.Bows,
		Quiver:    opts.Quiver,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: marcCleanVec3(bMin),
		BoundsMax: marcCleanVec3(bMax),
	}
	return built, rep, nil
}

func marcWriteGLB(outPath string, opts marcOptions) (marcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return marcReport{}, errors.New("gen mesh archery: output path is required")
	}
	built, rep, err := marcBuildArchery(opts)
	if err != nil {
		return marcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return marcReport{}, fmt.Errorf("gen mesh archery: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return marcReport{}, fmt.Errorf("gen mesh archery: mkdir: %w", err)
	}
	if err := marcWriteFileAtomic(outPath, glbBytes); err != nil {
		return marcReport{}, fmt.Errorf("gen mesh archery: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Presets
// ============================================================================

// marcBuildPresetMedieval constructs a coiled woven straw boss target on a rugged
// timber A-frame tripod easel with painted concentric bullseye rings, stuck feathered
// arrows, optional standing quiver, and leaning bows.
func marcBuildPresetMedieval(b *marcBuilder, opts marcOptions) {
	center := marcVec3{0, 1.18, 0}
	tilt := 0.14 // slight backward lean (~8 deg)
	bossR := 0.56
	bossThick := 0.22

	marcAddTimberTripod(b, center, bossR, bossThick, tilt)
	marcAddStrawBoss(b, center, bossR, bossThick, tilt)
	marcAddBullseyeRings(b, center, bossR*0.86, bossThick*0.5, tilt, false)
	marcAddEmbeddedArrows(b, center, bossR*0.72, bossThick*0.5, tilt, opts.Arrows)

	if opts.Quiver {
		marcAddStandingQuiver(b, marcVec3{0.78, 0, 0.28}, 0.14, 0.62, 6, 0.08)
	}
	if opts.Bows > 0 {
		for i := 0; i < opts.Bows; i++ {
			side := -0.78 - float64(i)*0.18
			marcAddBow(b, marcVec3{side, 0.78, 0.15 - float64(i)*0.08}, 1.48, 0.24, 0.18, 0.28+float64(i)*0.12, false)
		}
	}
}

// marcBuildPresetOlympic constructs a square high-density foam competition target
// butt on a tubular steel tripod with a 10-ring FITA face and recurve bow(s) on a stand.
func marcBuildPresetOlympic(b *marcBuilder, opts marcOptions) {
	center := marcVec3{0, 1.30, 0}
	tilt := 0.12
	buttW := 1.24
	buttH := 1.24
	buttThick := 0.26

	marcAddSteelTripod(b, center, buttW, buttH, buttThick, tilt)
	marcAddFoamButt(b, center, buttW, buttH, buttThick, tilt)
	marcAddBullseyeRings(b, center, buttW*0.44, buttThick*0.5, tilt, true)
	marcAddEmbeddedArrows(b, center, buttW*0.36, buttThick*0.5, tilt, opts.Arrows)

	if opts.Bows > 0 {
		for i := 0; i < opts.Bows; i++ {
			bx := -0.95 - float64(i)*0.34
			bz := 0.30 + float64(i%2)*0.12
			marcAddBowStand(b, marcVec3{bx, 0, bz})
			marcAddBow(b, marcVec3{bx, 0.76, bz + 0.04}, 1.38, 0.26, 0.05, 0.0, true)
		}
	}
	if opts.Quiver {
		marcAddStandingQuiver(b, marcVec3{0.92, 0, 0.34}, 0.12, 0.56, 6, -0.06)
	}
}

// marcBuildPresetRange constructs a pair of targets with a wooden safety backstop
// fence, front shooting line marker, and leaning bow/quiver rack.
func marcBuildPresetRange(b *marcBuilder, opts marcOptions) {
	// Wooden safety backstop fence at z = -0.95.
	marcAddBackstopFence(b, 4.4, 2.15, -0.95)

	// Two medieval straw targets side by side.
	tilt := 0.13
	bossR := 0.52
	bossThick := 0.20
	leftArrows := (opts.Arrows + 1) / 2
	rightArrows := opts.Arrows / 2

	leftCenter := marcVec3{-0.95, 1.15, -0.10}
	marcAddTimberTripod(b, leftCenter, bossR, bossThick, tilt)
	marcAddStrawBoss(b, leftCenter, bossR, bossThick, tilt)
	marcAddBullseyeRings(b, leftCenter, bossR*0.86, bossThick*0.5, tilt, false)
	marcAddEmbeddedArrows(b, leftCenter, bossR*0.72, bossThick*0.5, tilt, leftArrows)

	rightCenter := marcVec3{0.95, 1.15, -0.10}
	marcAddTimberTripod(b, rightCenter, bossR, bossThick, tilt)
	marcAddStrawBoss(b, rightCenter, bossR, bossThick, tilt)
	marcAddBullseyeRings(b, rightCenter, bossR*0.86, bossThick*0.5, tilt, false)
	marcAddEmbeddedArrows(b, rightCenter, bossR*0.72, bossThick*0.5, tilt, rightArrows)

	// Shooting line marker beam in front of the lane.
	marcAddShootingLine(b, 4.0, 1.45)

	// Compact bow & quiver rack on the right flank.
	rackPos := marcVec3{2.05, 0, 0.25}
	marcAddWeaponRack(b, rackPos, 1.05, 1.35, opts.Bows, opts.Quiver)
}

// marcBuildPresetKyudo constructs a traditional Japanese kyudo kasumi mato target
// set into a sloped sand mound (azuchi) beneath an open wooden shelter awning.
func marcBuildPresetKyudo(b *marcBuilder, opts marcOptions) {
	// Sloped trapezoidal sand mound (azuchi).
	marcAddAzuchiMound(b, 2.2, 1.45, 1.25, -0.15)

	// Open wooden shelter awning over the azuchi.
	marcAddKyudoShelter(b, 2.65, 2.35, 1.65, -0.15)

	// Traditional circular kasumi mato target mounted on the front sand slope.
	center := marcVec3{0, 0.72, 0.22}
	tilt := 0.20
	matoR := 0.24
	matoThick := 0.09
	marcAddKyudoMato(b, center, matoR, matoThick, tilt)
	marcAddEmbeddedArrows(b, center, matoR*0.82, matoThick*0.5, tilt, opts.Arrows)

	// Tall asymmetric yumi bow(s) and standing bamboo arrow quiver on the side.
	if opts.Bows > 0 {
		for i := 0; i < opts.Bows; i++ {
			bx := -1.18 - float64(i)*0.16
			marcAddBow(b, marcVec3{bx, 1.05, 0.55 - float64(i)*0.08}, 2.02, 0.22, 0.10, 0.22, false)
		}
	}
	if opts.Quiver {
		marcAddStandingQuiver(b, marcVec3{1.15, 0, 0.55}, 0.12, 0.68, 5, -0.05)
	}
}

// marcBuildPresetQuiver constructs a freestanding wooden archery weapon rack loaded
// with longbows, recurves, and leather quivers full of arrows.
func marcBuildPresetQuiver(b *marcBuilder, opts marcOptions) {
	bows := opts.Bows
	if bows == 0 {
		bows = 2
	}
	marcAddWeaponRack(b, marcVec3{0, 0, 0}, 1.45, 1.55, bows, opts.Quiver)
	// Extra standing quiver with arrows alongside the rack when requested.
	if opts.Quiver {
		arrowCount := opts.Arrows
		if arrowCount < 4 {
			arrowCount = 4
		}
		marcAddStandingQuiver(b, marcVec3{-0.88, 0, 0.18}, 0.13, 0.62, arrowCount, 0.10)
	}
}

// marcBuildPresetStrawbale constructs stacked rectangular hay bales for a rustic
// woodland target with a nailed paper bullseye and embedded arrows.
func marcBuildPresetStrawbale(b *marcBuilder, opts marcOptions) {
	baleW := 0.92
	baleH := 0.46
	baleD := 0.52

	// Bottom row: two side-by-side hay bales.
	marcAddHayBale(b, marcVec3{-baleW * 0.51, baleH * 0.5, 0}, baleW, baleH, baleD, 0.02)
	marcAddHayBale(b, marcVec3{baleW * 0.51, baleH * 0.5, 0.02}, baleW, baleH, baleD, -0.03)
	// Second row: two hay bales stacked above.
	marcAddHayBale(b, marcVec3{-baleW * 0.49, baleH * 1.5, -0.01}, baleW, baleH, baleD, -0.01)
	marcAddHayBale(b, marcVec3{baleW * 0.49, baleH * 1.5, 0.01}, baleW, baleH, baleD, 0.02)
	// Top bale centered.
	marcAddHayBale(b, marcVec3{0, baleH * 2.5, 0}, baleW, baleH, baleD, 0.0)

	// Nailed paper target sheet on the front face.
	center := marcVec3{0, baleH * 1.55, baleD * 0.5}
	paperHalf := 0.36
	paperDepth := 0.012
	b.slot(marcMatRingWhite).addBox(
		marcVec3{center.x, center.y, center.z + paperDepth*0.5},
		marcVec3{paperHalf * 2, paperHalf * 2, paperDepth},
	)
	// Four corner steel nails.
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			nx := center.x + sx*(paperHalf-0.035)
			ny := center.y + sy*(paperHalf-0.035)
			b.slot(marcMatSteel).addCylinder(
				marcVec3{nx, ny, center.z - 0.02},
				marcVec3{nx, ny, center.z + paperDepth + 0.016},
				0.012, 0.016, 8, true, true,
			)
		}
	}

	marcAddBullseyeRings(b, marcVec3{center.x, center.y, center.z + paperDepth}, paperHalf*0.88, 0.0, 0.0, false)
	marcAddEmbeddedArrows(b, marcVec3{center.x, center.y, center.z + paperDepth}, paperHalf*0.76, 0.0, 0.0, opts.Arrows)

	if opts.Quiver {
		marcAddStandingQuiver(b, marcVec3{baleW + 0.25, 0, 0.24}, 0.13, 0.60, 5, -0.08)
	}
	if opts.Bows > 0 {
		for i := 0; i < opts.Bows; i++ {
			bx := -(baleW + 0.22 + float64(i)*0.16)
			marcAddBow(b, marcVec3{bx, 0.75, 0.18 - float64(i)*0.06}, 1.45, 0.24, 0.15, 0.25, false)
		}
	}
}

// ============================================================================
// Sub-Assemblies
// ============================================================================

// marcTargetTransform maps local target coordinates (x right, y up, z forward out of face)
// into world space given target center and backward tilt angle around X.
func marcTargetTransform(center marcVec3, tilt float64, local marcVec3) marcVec3 {
	ct := math.Cos(tilt)
	st := math.Sin(tilt)
	// Rotate around X by -tilt so the top leans toward -Z and face normal tilts upward.
	ry := local.y*ct - local.z*st
	rz := local.y*st + local.z*ct
	return marcVec3{center.x + local.x, center.y + ry, center.z + rz}
}

func marcTargetNormal(tilt float64) marcVec3 {
	return marcUnit3(marcVec3{0, math.Sin(tilt), math.Cos(tilt)})
}

func marcAddStrawBoss(b *marcBuilder, center marcVec3, radius, thick, tilt float64) {
	front := marcTargetTransform(center, tilt, marcVec3{0, 0, thick * 0.5})
	back := marcTargetTransform(center, tilt, marcVec3{0, 0, -thick * 0.5})
	b.slot(marcMatBoss).addCylinder(back, front, radius, radius, 28, true, true)

	// Coiled straw perimeter ribs for tactile woven silhouette.
	ribs := 4
	for i := 0; i < ribs; i++ {
		t := -0.36 + 0.72*float64(i)/float64(ribs-1)
		c := marcTargetTransform(center, tilt, marcVec3{0, 0, thick * t})
		marcAddTorusRing(b.slot(marcMatBoss), c, marcTargetNormal(tilt), radius+0.012, 0.024, 24, 8)
	}
}

func marcAddFoamButt(b *marcBuilder, center marcVec3, width, height, thick, tilt float64) {
	// Oriented foam block built from 4 layered compressed foam slabs.
	layers := 4
	slabH := height / float64(layers)
	for i := 0; i < layers; i++ {
		ly := -height*0.5 + (float64(i)+0.5)*slabH
		marcAddTiltedBox(b.slot(marcMatBoss), center, tilt, marcVec3{0, ly, 0}, marcVec3{width, slabH * 0.96, thick})
	}
	// Compression side straps in steel.
	for _, sx := range []float64{-width * 0.44, width * 0.44} {
		marcAddTiltedBox(b.slot(marcMatSteel), center, tilt, marcVec3{sx, 0, 0}, marcVec3{0.03, height + 0.02, thick + 0.02})
	}
	// Square white FITA paper face backing.
	marcAddTiltedBox(b.slot(marcMatRingWhite), center, tilt, marcVec3{0, 0, thick*0.5 + 0.005}, marcVec3{width * 0.92, height * 0.92, 0.01})
}

func marcAddBullseyeRings(b *marcBuilder, center marcVec3, outerR, frontOffset, tilt float64, fita bool) {
	// Concentric rings from outside in, each slightly stepped forward to avoid coplanar overlap.
	type ringSpec struct {
		rInner float64
		rOuter float64
		slot   marcMatSlot
		zOff   float64
	}
	var rings []ringSpec
	if fita {
		rings = []ringSpec{
			{outerR * 0.80, outerR * 1.00, marcMatRingWhite, 0.014},
			{outerR * 0.60, outerR * 0.80, marcMatRingBlack, 0.016},
			{outerR * 0.40, outerR * 0.60, marcMatRingBlue, 0.018},
			{outerR * 0.20, outerR * 0.40, marcMatRingRed, 0.020},
			{0.0, outerR * 0.20, marcMatRingGold, 0.022},
		}
	} else {
		rings = []ringSpec{
			{outerR * 0.80, outerR * 1.00, marcMatRingWhite, 0.006},
			{outerR * 0.60, outerR * 0.80, marcMatRingBlack, 0.008},
			{outerR * 0.40, outerR * 0.60, marcMatRingBlue, 0.010},
			{outerR * 0.20, outerR * 0.40, marcMatRingRed, 0.012},
			{0.0, outerR * 0.20, marcMatRingGold, 0.014},
		}
	}

	normal := marcTargetNormal(tilt)
	for _, r := range rings {
		c := marcTargetTransform(center, tilt, marcVec3{0, 0, frontOffset + r.zOff})
		marcAddRingDisc(b.slot(r.slot), c, normal, r.rInner, r.rOuter, 32)
	}
}

func marcAddTimberTripod(b *marcBuilder, center marcVec3, bossR, bossThick, tilt float64) {
	frame := b.slot(marcMatFrame)
	steel := b.slot(marcMatSteel)

	topApex := marcTargetTransform(center, tilt, marcVec3{0, bossR + 0.24, -bossThick*0.5 - 0.06})
	footL := marcVec3{center.x - bossR*0.95, 0, center.z + 0.32}
	footR := marcVec3{center.x + bossR*0.95, 0, center.z + 0.32}
	footBack := marcVec3{center.x, 0, center.z - 0.96}

	// Three rugged timber tripod legs.
	frame.addBeam(footL, topApex, 0.065, 0.065)
	frame.addBeam(footR, topApex, 0.065, 0.065)
	frame.addBeam(footBack, topApex, 0.065, 0.065)

	// Horizontal target support ledge across the front two legs.
	ledgeY := center.y - bossR - 0.02
	tLedge := (ledgeY - footL.y) / (topApex.y - footL.y)
	if tLedge < 0.2 {
		tLedge = 0.2
	}
	if tLedge > 0.75 {
		tLedge = 0.75
	}
	pL := marcLerp3(footL, topApex, tLedge)
	pR := marcLerp3(footR, topApex, tLedge)
	ledgeL := marcAdd3(pL, marcVec3{-0.14, 0, 0.06})
	ledgeR := marcAdd3(pR, marcVec3{0.14, 0, 0.06})
	frame.addBeam(ledgeL, ledgeR, 0.075, 0.085)

	// Lower cross brace.
	bL := marcLerp3(footL, topApex, 0.22)
	bR := marcLerp3(footR, topApex, 0.22)
	frame.addBeam(bL, bR, 0.045, 0.045)

	// Iron hinge bolt at apex.
	steel.addCylinder(
		marcAdd3(topApex, marcVec3{-0.12, 0, 0}),
		marcAdd3(topApex, marcVec3{0.12, 0, 0}),
		0.018, 0.018, 10, true, true,
	)
}

func marcAddSteelTripod(b *marcBuilder, center marcVec3, width, height, thick, tilt float64) {
	frame := b.slot(marcMatFrame)
	steel := b.slot(marcMatSteel)

	topApex := marcTargetTransform(center, tilt, marcVec3{0, height*0.5 + 0.16, -thick*0.5 - 0.05})
	footL := marcVec3{center.x - width*0.48, 0, center.z + 0.36}
	footR := marcVec3{center.x + width*0.48, 0, center.z + 0.36}
	footBack := marcVec3{center.x, 0, center.z - 0.98}

	// Tubular steel legs.
	frame.addCylinder(footL, topApex, 0.024, 0.024, 10, true, true)
	frame.addCylinder(footR, topApex, 0.024, 0.024, 10, true, true)
	frame.addCylinder(footBack, topApex, 0.024, 0.024, 10, true, true)

	// Foot pads.
	for _, f := range []marcVec3{footL, footR, footBack} {
		steel.addCylinder(f, marcAdd3(f, marcVec3{0, 0.03, 0}), 0.045, 0.035, 10, true, true)
	}

	// Steel support shelf under the foam butt.
	shelfY := center.y - height*0.5 - 0.02
	tShelf := (shelfY - footL.y) / (topApex.y - footL.y)
	if tShelf < 0.2 {
		tShelf = 0.2
	}
	if tShelf > 0.7 {
		tShelf = 0.7
	}
	pL := marcLerp3(footL, topApex, tShelf)
	pR := marcLerp3(footR, topApex, tShelf)
	frame.addBeam(marcAdd3(pL, marcVec3{-0.08, 0, 0.08}), marcAdd3(pR, marcVec3{0.08, 0, 0.08}), 0.04, 0.09)

	// Rear stabilizer crossbar.
	bL := marcLerp3(footL, topApex, 0.26)
	bR := marcLerp3(footR, topApex, 0.26)
	bB := marcLerp3(footBack, topApex, 0.26)
	frame.addCylinder(bL, bR, 0.016, 0.016, 8, true, true)
	frame.addCylinder(marcLerp3(bL, bR, 0.5), bB, 0.016, 0.016, 8, true, true)
}

func marcAddEmbeddedArrows(b *marcBuilder, center marcVec3, spreadR, frontOffset, tilt float64, count int) {
	for i := 0; i < count; i++ {
		// Deterministic radial clustering biased toward bullseye.
		u := b.rng.float64()
		r := spreadR * math.Sqrt(u) * 0.88
		ang := b.rng.float64() * 2 * math.Pi
		lx := r * math.Cos(ang)
		ly := r * math.Sin(ang)

		// Slight yaw/pitch variation for realistic arrow impact angles.
		yaw := (b.rng.float64() - 0.5) * 0.22
		pitch := (b.rng.float64()-0.5)*0.16 - 0.05

		impact := marcTargetTransform(center, tilt, marcVec3{lx, ly, frontOffset})
		n := marcTargetNormal(tilt)
		dir := marcUnit3(marcVec3{
			n.x + math.Sin(yaw),
			n.y + math.Sin(pitch),
			n.z,
		})
		marcAddArrow(b, impact, dir, 0.72, 0.08)
	}
}

func marcAddArrow(b *marcBuilder, impact, outDir marcVec3, exposedLen, embedDepth float64) {
	dir := marcUnit3(outDir)
	tip := marcSub3(impact, marcScale3(dir, embedDepth))
	nock := marcAdd3(impact, marcScale3(dir, exposedLen))

	// Arrow shaft.
	b.slot(marcMatShaft).addCylinder(tip, nock, 0.006, 0.006, 8, true, true)

	// Steel arrowhead collar/tip just emerging or embedded.
	headBase := marcAdd3(tip, marcScale3(dir, 0.045))
	b.slot(marcMatSteel).addCylinder(tip, headBase, 0.002, 0.010, 8, true, true)

	// Nock cap.
	nockStart := marcSub3(nock, marcScale3(dir, 0.025))
	b.slot(marcMatRingWhite).addCylinder(nockStart, nock, 0.007, 0.005, 8, true, true)

	// Three feathered fletching vanes at 120-degree intervals.
	u, v, _ := marcOrthoBasis(dir)
	fletchBack := marcSub3(nock, marcScale3(dir, 0.035))
	fletchFront := marcSub3(nock, marcScale3(dir, 0.145))
	for k := 0; k < 3; k++ {
		ang := float64(k) * (2.0 * math.Pi / 3.0)
		rad := marcAdd3(marcScale3(u, math.Cos(ang)), marcScale3(v, math.Sin(ang)))
		thickDir := marcUnit3(marcCross3(dir, rad))
		p0 := marcAdd3(fletchFront, marcScale3(rad, 0.005))
		p1 := marcAdd3(fletchBack, marcScale3(rad, 0.005))
		p2 := marcAdd3(marcSub3(nock, marcScale3(dir, 0.048)), marcScale3(rad, 0.028))
		p3 := marcAdd3(marcSub3(nock, marcScale3(dir, 0.125)), marcScale3(rad, 0.022))

		// Double-sided thin feather vane using two opposite quads.
		off := marcScale3(thickDir, 0.0015)
		b.slot(marcMatFletching).addQuad(marcAdd3(p0, off), marcAdd3(p1, off), marcAdd3(p2, off), marcAdd3(p3, off), 0, 0, 1, 1)
		b.slot(marcMatFletching).addQuad(marcSub3(p1, off), marcSub3(p0, off), marcSub3(p3, off), marcSub3(p2, off), 0, 0, 1, 1)
	}
}

func marcAddStandingQuiver(b *marcBuilder, base marcVec3, radius, height float64, arrowCount int, leanX float64) {
	top := marcVec3{base.x + leanX*height, base.y + height, base.z}
	leather := b.slot(marcMatLeather)
	steel := b.slot(marcMatSteel)

	// Tapered leather quiver body.
	leather.addCylinder(base, top, radius*0.78, radius, 14, true, true)
	// Reinforced leather base & top collar rings.
	axis := marcUnit3(marcSub3(top, base))
	marcAddTorusRing(leather, marcAdd3(base, marcScale3(axis, 0.04)), axis, radius*0.80, 0.016, 14, 6)
	marcAddTorusRing(leather, marcSub3(top, marcScale3(axis, 0.03)), axis, radius*1.02, 0.018, 14, 6)
	// Brass/steel buckle stud.
	bucklePos := marcAdd3(marcLerp3(base, top, 0.55), marcVec3{0, 0, radius * 0.92})
	steel.addBox(bucklePos, marcVec3{0.04, 0.05, 0.02})

	// Cluster of arrows protruding from quiver mouth.
	u, v, _ := marcOrthoBasis(axis)
	for i := 0; i < arrowCount; i++ {
		ang := float64(i)*2.399963 + b.rng.float64()*0.3
		rad := radius * 0.52 * math.Sqrt(float64(i+1)/float64(arrowCount+1))
		offset := marcAdd3(marcScale3(u, math.Cos(ang)*rad), marcScale3(v, math.Sin(ang)*rad))
		start := marcAdd3(marcLerp3(base, top, 0.35), offset)
		fanDir := marcUnit3(marcAdd3(axis, marcScale3(offset, 1.4)))
		marcAddArrow(b, start, fanDir, height*0.92, 0.05)
	}
}

func marcAddBow(b *marcBuilder, center marcVec3, height, depth, leanX, yaw float64, recurve bool) {
	segs := 16
	pts := make([]marcVec3, segs+1)
	cy, sy := math.Cos(yaw), math.Sin(yaw)

	for i := 0; i <= segs; i++ {
		t := -1.0 + 2.0*float64(i)/float64(segs) // -1..1
		y := t * height * 0.5
		// Parabolic bow limb curve with optional recurve tip reflex.
		z := -depth * (t * t)
		if recurve && math.Abs(t) > 0.65 {
			r := (math.Abs(t) - 0.65) / 0.35
			z += depth * 0.34 * r * r
		}
		x := leanX * (t + 1.0) * 0.5
		// Rotate around Y by yaw.
		rx := x*cy + z*sy
		rz := -x*sy + z*cy
		pts[i] = marcVec3{center.x + rx, center.y + y, center.z + rz}
	}

	// Draw bow limbs with tapered radius from riser to tips.
	bowSlot := b.slot(marcMatBow)
	for i := 0; i < segs; i++ {
		t0 := math.Abs(-1.0 + 2.0*float64(i)/float64(segs))
		t1 := math.Abs(-1.0 + 2.0*float64(i+1)/float64(segs))
		r0 := 0.022*(1.0-0.58*t0) + 0.008
		r1 := 0.022*(1.0-0.58*t1) + 0.008
		bowSlot.addCylinder(pts[i], pts[i+1], r0, r1, 8, i == 0, i == segs-1)
	}

	// Leather grip wrap at center riser.
	gripLo := pts[segs/2-1]
	gripHi := pts[segs/2+1]
	b.slot(marcMatLeather).addCylinder(gripLo, gripHi, 0.027, 0.027, 10, true, true)

	// Taut bowstring connecting limb tips.
	b.slot(marcMatRingWhite).addCylinder(pts[0], pts[segs], 0.0035, 0.0035, 6, true, true)
}

func marcAddBowStand(b *marcBuilder, base marcVec3) {
	steel := b.slot(marcMatSteel)
	top := marcAdd3(base, marcVec3{0, 0.52, 0})
	// Three splayed tripod feet.
	for k := 0; k < 3; k++ {
		ang := float64(k) * (2.0 * math.Pi / 3.0)
		foot := marcVec3{base.x + 0.22*math.Cos(ang), base.y, base.z + 0.22*math.Sin(ang)}
		steel.addCylinder(foot, marcAdd3(base, marcVec3{0, 0.14, 0}), 0.010, 0.010, 6, true, true)
	}
	// Vertical stem and top cradle fork.
	steel.addCylinder(marcAdd3(base, marcVec3{0, 0.14, 0}), top, 0.012, 0.010, 8, true, true)
	steel.addCylinder(top, marcAdd3(top, marcVec3{-0.06, 0.06, 0.04}), 0.008, 0.008, 6, true, true)
	steel.addCylinder(top, marcAdd3(top, marcVec3{0.06, 0.06, 0.04}), 0.008, 0.008, 6, true, true)
}

func marcAddWeaponRack(b *marcBuilder, base marcVec3, width, height float64, bows int, includeQuiver bool) {
	frame := b.slot(marcMatFrame)
	steel := b.slot(marcMatSteel)
	halfW := width * 0.5

	// Left and right A-frame trestle uprights with base skids.
	for _, sx := range []float64{-halfW, halfW} {
		// Base skid resting on y = 0.
		frame.addBox(marcVec3{base.x + sx, base.y + 0.04, base.z}, marcVec3{0.08, 0.08, 0.68})
		// Vertical upright post.
		frame.addBox(marcVec3{base.x + sx, base.y + height*0.5, base.z}, marcVec3{0.075, height, 0.075})
		// Diagonal side braces.
		frame.addBeam(
			marcVec3{base.x + sx, base.y + 0.08, base.z + 0.28},
			marcVec3{base.x + sx, base.y + 0.48, base.z},
			0.045, 0.045,
		)
		frame.addBeam(
			marcVec3{base.x + sx, base.y + 0.08, base.z - 0.28},
			marcVec3{base.x + sx, base.y + 0.48, base.z},
			0.045, 0.045,
		)
	}

	// Horizontal top notched rail, mid rail, and bottom tray.
	frame.addBox(marcVec3{base.x, base.y + height - 0.08, base.z}, marcVec3{width + 0.14, 0.07, 0.08})
	frame.addBox(marcVec3{base.x, base.y + height*0.48, base.z}, marcVec3{width + 0.06, 0.06, 0.07})
	frame.addBox(marcVec3{base.x, base.y + 0.09, base.z}, marcVec3{width + 0.06, 0.04, 0.40})

	// Iron pegs along the top rail.
	for i := 0; i < bows; i++ {
		t := 0.5
		if bows > 1 {
			t = float64(i) / float64(bows-1)
		}
		px := base.x + (-halfW*0.72 + t*width*0.72)
		steel.addCylinder(
			marcVec3{px, base.y + height - 0.08, base.z},
			marcVec3{px, base.y + height - 0.06, base.z + 0.12},
			0.010, 0.008, 8, true, true,
		)
		// Hang bow on the peg.
		recurve := i%2 == 1
		marcAddBow(b, marcVec3{px, base.y + height*0.52, base.z + 0.14}, height*0.86, 0.22, 0.02, math.Pi*0.5, recurve)
	}

	if includeQuiver {
		marcAddStandingQuiver(b, marcVec3{base.x + halfW*0.62, base.y + 0.11, base.z + 0.06}, 0.11, 0.58, 5, -0.05)
	}
}

func marcAddBackstopFence(b *marcBuilder, width, height, zPos float64) {
	frame := b.slot(marcMatFrame)
	posts := 5
	for i := 0; i < posts; i++ {
		t := -0.5 + float64(i)/float64(posts-1)
		x := t * width
		// Vertical post.
		frame.addBox(marcVec3{x, height * 0.5, zPos}, marcVec3{0.11, height, 0.11})
		// Rear diagonal brace.
		frame.addBeam(
			marcVec3{x, 0.02, zPos - 0.58},
			marcVec3{x, height * 0.65, zPos},
			0.07, 0.07,
		)
	}
	// Horizontal timber planks forming the arrow-stop wall.
	planks := 8
	plankH := (height - 0.18) / float64(planks)
	for i := 0; i < planks; i++ {
		py := 0.14 + (float64(i)+0.5)*plankH
		frame.addBox(marcVec3{0, py, zPos + 0.065}, marcVec3{width + 0.12, plankH * 0.90, 0.04})
	}
}

func marcAddShootingLine(b *marcBuilder, width, zPos float64) {
	frame := b.slot(marcMatFrame)
	white := b.slot(marcMatRingWhite)
	// Grounded timber curb with painted white line strip.
	frame.addBox(marcVec3{0, 0.025, zPos}, marcVec3{width, 0.05, 0.14})
	white.addBox(marcVec3{0, 0.054, zPos}, marcVec3{width * 0.96, 0.01, 0.06})
}

func marcAddAzuchiMound(b *marcBuilder, width, height, depth, zCenter float64) {
	boss := b.slot(marcMatBoss)
	// Sloped trapezoidal sand mound (wider at base, narrower at top).
	hwB := width * 0.5
	hwT := width * 0.36
	hdB := depth * 0.5
	hdT := depth * 0.24

	p000 := marcVec3{-hwB, 0, zCenter + hdB}
	p100 := marcVec3{hwB, 0, zCenter + hdB}
	p101 := marcVec3{hwB, 0, zCenter - hdB}
	p001 := marcVec3{-hwB, 0, zCenter - hdB}

	p010 := marcVec3{-hwT, height, zCenter + hdT}
	p110 := marcVec3{hwT, height, zCenter + hdT}
	p111 := marcVec3{hwT, height, zCenter - hdT}
	p011 := marcVec3{-hwT, height, zCenter - hdT}

	// Front slope, back slope, left, right, top, bottom.
	boss.addQuad(p000, p100, p110, p010, 0, 0, 1, 1)
	boss.addQuad(p101, p001, p011, p111, 0, 0, 1, 1)
	boss.addQuad(p001, p000, p010, p011, 0, 0, 1, 1)
	boss.addQuad(p100, p101, p111, p110, 0, 0, 1, 1)
	boss.addQuad(p010, p110, p111, p011, 0, 0, 1, 1)
	boss.addQuad(p001, p101, p100, p000, 0, 0, 1, 1)

	// Low wooden retaining curb along front base of the sand mound.
	b.slot(marcMatFrame).addBox(marcVec3{0, 0.08, zCenter + hdB + 0.04}, marcVec3{width + 0.08, 0.16, 0.08})
}

func marcAddKyudoShelter(b *marcBuilder, width, height, depth, zCenter float64) {
	frame := b.slot(marcMatFrame)
	hw := width * 0.5
	hd := depth * 0.5

	// Four corner cypress posts.
	for _, sx := range []float64{-hw, hw} {
		frame.addBox(marcVec3{sx, height * 0.5, zCenter + hd}, marcVec3{0.10, height, 0.10})
		frame.addBox(marcVec3{sx, (height - 0.35) * 0.5, zCenter - hd}, marcVec3{0.10, height - 0.35, 0.10})
	}
	// Front and rear top eaves beams.
	frame.addBox(marcVec3{0, height, zCenter + hd}, marcVec3{width + 0.36, 0.10, 0.10})
	frame.addBox(marcVec3{0, height - 0.35, zCenter - hd}, marcVec3{width + 0.36, 0.10, 0.10})

	// Sloped roof awning deck.
	roofTilt := math.Atan2(0.35, depth)
	roofCenter := marcVec3{0, height - 0.14, zCenter}
	marcAddTiltedBox(frame, roofCenter, -roofTilt, marcVec3{0, 0, 0}, marcVec3{width + 0.52, 0.08, depth + 0.56})

	// Rear boarding panel behind the azuchi.
	frame.addBox(marcVec3{0, (height - 0.35) * 0.5, zCenter - hd - 0.04}, marcVec3{width + 0.10, height - 0.35, 0.05})
}

func marcAddKyudoMato(b *marcBuilder, center marcVec3, radius, thick, tilt float64) {
	front := marcTargetTransform(center, tilt, marcVec3{0, 0, thick * 0.5})
	back := marcTargetTransform(center, tilt, marcVec3{0, 0, -thick * 0.5})
	// Wooden rim drum.
	b.slot(marcMatFrame).addCylinder(back, front, radius, radius, 28, true, true)

	// Traditional kasumi mato concentric black & white rings.
	normal := marcTargetNormal(tilt)
	specs := []struct {
		rIn, rOut float64
		slot      marcMatSlot
		zOff      float64
	}{
		{radius * 0.78, radius * 0.96, marcMatRingBlack, 0.004},
		{radius * 0.58, radius * 0.78, marcMatRingWhite, 0.006},
		{radius * 0.40, radius * 0.58, marcMatRingBlack, 0.008},
		{radius * 0.22, radius * 0.40, marcMatRingWhite, 0.010},
		{0.0, radius * 0.22, marcMatRingBlack, 0.012},
	}
	for _, s := range specs {
		c := marcTargetTransform(center, tilt, marcVec3{0, 0, thick*0.5 + s.zOff})
		marcAddRingDisc(b.slot(s.slot), c, normal, s.rIn, s.rOut, 28)
	}

	// Short wooden mounting stake into the sand mound.
	stakeTop := marcTargetTransform(center, tilt, marcVec3{0, -radius * 0.8, -0.02})
	stakeBot := marcVec3{center.x, 0.05, center.z - 0.06}
	b.slot(marcMatFrame).addCylinder(stakeBot, stakeTop, 0.022, 0.022, 8, true, true)
}

func marcAddHayBale(b *marcBuilder, center marcVec3, w, h, d, yaw float64) {
	boss := b.slot(marcMatBoss)
	frame := b.slot(marcMatFrame)

	marcAddYawBox(boss, center, marcVec3{w, h, d}, yaw)
	// Two twine binding straps around the bale.
	for _, sx := range []float64{-w * 0.28, w * 0.28} {
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		c := marcVec3{center.x + sx*cy, center.y, center.z - sx*sy}
		marcAddYawBox(frame, c, marcVec3{0.022, h + 0.016, d + 0.016}, yaw)
	}
}

// ============================================================================
// Geometry Primitives & Builder
// ============================================================================

type marcVec3 struct {
	x, y, z float64
}

func marcAdd3(a, b marcVec3) marcVec3           { return marcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func marcSub3(a, b marcVec3) marcVec3           { return marcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func marcScale3(a marcVec3, s float64) marcVec3 { return marcVec3{a.x * s, a.y * s, a.z * s} }

func marcLerp3(a, b marcVec3, t float64) marcVec3 {
	return marcVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func marcCross3(a, b marcVec3) marcVec3 {
	return marcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func marcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func marcUnit3(a marcVec3) marcVec3 {
	nx, ny, nz := marcNormalize3(a.x, a.y, a.z)
	return marcVec3{nx, ny, nz}
}

func marcOrthoBasis(axis marcVec3) (marcVec3, marcVec3, marcVec3) {
	w := marcUnit3(axis)
	ref := marcVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = marcVec3{1, 0, 0}
	}
	u := marcUnit3(marcCross3(ref, w))
	v := marcUnit3(marcCross3(w, u))
	return u, v, w
}

type marcSubmesh struct {
	pos  []math3d.Vec3
	norm []math3d.Vec3
	uv   []math3d.Vec2
	idx  []uint32
}

func (m *marcSubmesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.norm,
		UVs:       m.uv,
		Indices:   m.idx,
	})
}

func (m *marcSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = marcNormalize3(nx, ny, nz)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.norm = append(m.norm, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *marcSubmesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *marcSubmesh) addQuad(a, b, c, d marcVec3, u0, v0, u1, v1 float64) {
	n := marcUnit3(marcCross3(marcSub3(b, a), marcSub3(c, a)))
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *marcSubmesh) addBox(center, size marcVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	x0, x1 := center.x-hx, center.x+hx
	y0, y1 := center.y-hy, center.y+hy
	z0, z1 := center.z-hz, center.z+hz

	p000 := marcVec3{x0, y0, z0}
	p100 := marcVec3{x1, y0, z0}
	p110 := marcVec3{x1, y1, z0}
	p010 := marcVec3{x0, y1, z0}
	p001 := marcVec3{x0, y0, z1}
	p101 := marcVec3{x1, y0, z1}
	p111 := marcVec3{x1, y1, z1}
	p011 := marcVec3{x0, y1, z1}

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

func (m *marcSubmesh) addBeam(p0, p1 marcVec3, width, depth float64) {
	axis := marcSub3(p1, p0)
	u, v, _ := marcOrthoBasis(axis)
	hu := marcScale3(u, width*0.5)
	hv := marcScale3(v, depth*0.5)

	c0 := marcSub3(marcSub3(p0, hu), hv)
	c1 := marcSub3(marcAdd3(p0, hu), hv)
	c2 := marcAdd3(marcAdd3(p0, hu), hv)
	c3 := marcAdd3(marcSub3(p0, hu), hv)

	d0 := marcSub3(marcSub3(p1, hu), hv)
	d1 := marcSub3(marcAdd3(p1, hu), hv)
	d2 := marcAdd3(marcAdd3(p1, hu), hv)
	d3 := marcAdd3(marcSub3(p1, hu), hv)

	m.addQuad(c0, c1, d1, d0, 0, 0, 1, 1)
	m.addQuad(c1, c2, d2, d1, 0, 0, 1, 1)
	m.addQuad(c2, c3, d3, d2, 0, 0, 1, 1)
	m.addQuad(c3, c0, d0, d3, 0, 0, 1, 1)
	m.addQuad(c3, c2, c1, c0, 0, 0, 1, 1)
	m.addQuad(d0, d1, d2, d3, 0, 0, 1, 1)
}

func (m *marcSubmesh) addCylinder(p0, p1 marcVec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	if segs < 3 {
		segs = 3
	}
	axis := marcSub3(p1, p0)
	u, v, w := marcOrthoBasis(axis)

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := marcAdd3(marcScale3(u, ca), marcScale3(v, sa))
		q0 := marcAdd3(p0, marcScale3(rad, r0))
		q1 := marcAdd3(p1, marcScale3(rad, r1))
		ring0[i] = m.addVertex(q0.x, q0.y, q0.z, rad.x, rad.y, rad.z, t, 0)
		ring1[i] = m.addVertex(q1.x, q1.y, q1.z, rad.x, rad.y, rad.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capStart && r0 > 1e-6 {
		nw := marcScale3(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, nw.x, nw.y, nw.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := marcAdd3(marcScale3(u, ca), marcScale3(v, sa))
			q := marcAdd3(p0, marcScale3(rad, r0))
			capRing[i] = m.addVertex(q.x, q.y, q.z, nw.x, nw.y, nw.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}

	if capEnd && r1 > 1e-6 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := marcAdd3(marcScale3(u, ca), marcScale3(v, sa))
			q := marcAdd3(p1, marcScale3(rad, r1))
			capRing[i] = m.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func marcAddRingDisc(m *marcSubmesh, center, normal marcVec3, rIn, rOut float64, segs int) {
	u, v, w := marcOrthoBasis(normal)
	if rIn <= 1e-6 {
		cIdx := m.addVertex(center.x, center.y, center.z, w.x, w.y, w.z, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := marcAdd3(center, marcAdd3(marcScale3(u, rOut*ca), marcScale3(v, rOut*sa)))
			ring[i] = m.addVertex(p.x, p.y, p.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, ring[i], ring[i+1])
		}
		return
	}

	inRing := make([]uint32, segs+1)
	outRing := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := marcAdd3(marcScale3(u, ca), marcScale3(v, sa))
		pIn := marcAdd3(center, marcScale3(dir, rIn))
		pOut := marcAdd3(center, marcScale3(dir, rOut))
		inRing[i] = m.addVertex(pIn.x, pIn.y, pIn.z, w.x, w.y, w.z, t, 0)
		outRing[i] = m.addVertex(pOut.x, pOut.y, pOut.z, w.x, w.y, w.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(inRing[i], outRing[i], outRing[i+1])
		m.addTri(inRing[i], outRing[i+1], inRing[i+1])
	}
}

func marcAddTorusRing(m *marcSubmesh, center, axis marcVec3, majorR, minorR float64, majSegs, minSegs int) {
	u, v, w := marcOrthoBasis(axis)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		grid[i] = make([]uint32, minSegs+1)
		tu := float64(i) / float64(majSegs)
		phi := tu * 2.0 * math.Pi
		rad := marcAdd3(marcScale3(u, math.Cos(phi)), marcScale3(v, math.Sin(phi)))
		ringC := marcAdd3(center, marcScale3(rad, majorR))
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			theta := tv * 2.0 * math.Pi
			n := marcAdd3(marcScale3(rad, math.Cos(theta)), marcScale3(w, math.Sin(theta)))
			p := marcAdd3(ringC, marcScale3(n, minorR))
			grid[i][j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu, tv)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			m.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func marcAddTiltedBox(m *marcSubmesh, pivot marcVec3, tilt float64, localCenter, size marcVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	pt := func(dx, dy, dz float64) marcVec3 {
		return marcTargetTransform(pivot, tilt, marcVec3{localCenter.x + dx, localCenter.y + dy, localCenter.z + dz})
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

func marcAddYawBox(m *marcSubmesh, center, size marcVec3, yaw float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	pt := func(dx, dy, dz float64) marcVec3 {
		rx := dx*cy + dz*sy
		rz := -dx*sy + dz*cy
		return marcVec3{center.x + rx, center.y + dy, center.z + rz}
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

type marcBuilder struct {
	slots [marcMatCount]*marcSubmesh
	rng   *marcRNG
}

func marcNewBuilder(seed int64) *marcBuilder {
	b := &marcBuilder{rng: marcNewRNG(seed)}
	for i := marcMatSlot(0); i < marcMatCount; i++ {
		b.slots[i] = &marcSubmesh{}
	}
	return b
}

func (b *marcBuilder) slot(s marcMatSlot) *marcSubmesh {
	return b.slots[s]
}

func (b *marcBuilder) groundAndScale(scale float64) {
	minY := math.Inf(1)
	for _, sm := range b.slots {
		for _, p := range sm.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	sf := float32(scale)
	shiftY := float32(-minY)
	for _, sm := range b.slots {
		for i := range sm.pos {
			sm.pos[i].X *= sf
			sm.pos[i].Y = (sm.pos[i].Y + shiftY) * sf
			sm.pos[i].Z *= sf
		}
	}
}

// ============================================================================
// Utilities & Deterministic PRNG
// ============================================================================

type marcRNG struct {
	state uint64
}

func marcNewRNG(seed int64) *marcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &marcRNG{state: s}
}

func (r *marcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *marcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func marcRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		marcSRGBToLinear(float64(r) / 255.0),
		marcSRGBToLinear(float64(g) / 255.0),
		marcSRGBToLinear(float64(b) / 255.0),
	}
}

func marcSRGBToLinear(c float64) float64 {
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

func marcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func marcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func marcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{marcCleanZero(v[0]), marcCleanZero(v[1]), marcCleanZero(v[2])}
}

func marcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mesharchery-*.tmp")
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
