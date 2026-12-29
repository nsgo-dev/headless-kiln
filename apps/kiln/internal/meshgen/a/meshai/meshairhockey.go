package meshai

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

var MeshairhockeyCommand = &clikit.Command{
	Name:    "meshairhockey",
	Summary: "Generate procedural arcade air-hockey table prop GLBs (arcade, neon, home, fourplayer, retro, mini)",
	Define:  mahkDefine,
}

const (
	mahkDefaultPreset   = "arcade"
	mahkDefaultScale    = 1.0
	mahkDefaultStrikers = 2
	mahkDefaultPucks    = 1
	mahkDefaultSeed     = int64(1)
	mahkMinPucks        = 1
	mahkMaxPucks        = 4
)

type mahkOptions struct {
	Preset   string
	Scale    float64
	Arch     bool
	Strikers int
	Pucks    int
	Theme    string
	Seed     int64
}

type mahkReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Theme     string     `json:"theme"`
	Scale     float64    `json:"scale"`
	Arch      bool       `json:"arch"`
	Strikers  int        `json:"strikers"`
	Pucks     int        `json:"pucks"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mahkResult struct {
	clikit.Result
	mahkReport
}

func mahkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		arch     bool
		strikers int
		pucks    int
		theme    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mahkDefaultPreset, "table `style`: arcade, neon, home, fourplayer, retro, or mini")
	fs.Float64Var(&scale, "scale", mahkDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&arch, "arch", true, "include overhead LED scoreboard gantry arch")
	fs.IntVar(&strikers, "strikers", mahkDefaultStrikers, "number of mallets/strikers on the rink (2 or 4)")
	fs.IntVar(&pucks, "pucks", mahkDefaultPucks, "number of pucks on the rink (1..4)")
	fs.StringVar(&theme, "theme", "", "material color `theme`: classic, neon, retro, or ice (default depends on style)")
	fs.Int64Var(&seed, "seed", mahkDefaultSeed, "deterministic PRNG `seed` for striker, puck, and score variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh airhockey takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh airhockey needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "arcade", "neon", "home", "fourplayer", "retro", "mini":
		default:
			return clikit.Usagef("-style must be arcade, neon, home, fourplayer, retro, or mini, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		// Detect explicitly supplied flags so preset-specific defaults apply when omitted.
		explicit := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			explicit[f.Name] = true
		})

		if !explicit["arch"] {
			arch = mahkDefaultArchForPreset(preset)
		}
		if !explicit["strikers"] {
			strikers = mahkDefaultStrikersForPreset(preset)
		}
		if !explicit["pucks"] {
			pucks = mahkDefaultPucksForPreset(preset)
		}

		if strikers != 2 && strikers != 4 {
			return clikit.Usagef("-strikers must be 2 or 4, got %d", strikers)
		}
		if pucks < mahkMinPucks || pucks > mahkMaxPucks {
			return clikit.Usagef("-pucks must be in [%d, %d], got %d", mahkMinPucks, mahkMaxPucks, pucks)
		}

		theme = strings.ToLower(strings.TrimSpace(theme))
		if theme == "" {
			theme = mahkDefaultThemeForPreset(preset)
		}
		switch theme {
		case "classic", "neon", "retro", "ice":
		default:
			return clikit.Usagef("-theme must be classic, neon, retro, or ice, got %q", theme)
		}

		opts := mahkOptions{
			Preset:   preset,
			Scale:    scale,
			Arch:     arch,
			Strikers: strikers,
			Pucks:    pucks,
			Theme:    theme,
			Seed:     seed,
		}

		rep, err := mahkWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mahkResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshairhockey"},
			mahkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, theme=%s, scale=%.2f, arch=%t, strikers=%d, pucks=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Theme, rep.Scale, rep.Arch, rep.Strikers, rep.Pucks, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mahkDefaultArchForPreset(preset string) bool {
	switch preset {
	case "home", "mini":
		return false
	default:
		return true
	}
}

func mahkDefaultStrikersForPreset(preset string) int {
	if preset == "fourplayer" {
		return 4
	}
	return 2
}

func mahkDefaultPucksForPreset(preset string) int {
	if preset == "fourplayer" {
		return 2
	}
	return 1
}

func mahkDefaultThemeForPreset(preset string) string {
	switch preset {
	case "neon":
		return "neon"
	case "retro":
		return "retro"
	case "fourplayer":
		return "ice"
	default:
		return "classic"
	}
}

// ---------------------------------------------------------------------------
// Preset dimensions & theme palettes
// ---------------------------------------------------------------------------

type mahkSpec struct {
	length     float64 // Z extent (meters)
	width      float64 // X extent (meters)
	deckY      float64 // top surface of playing rink
	apronH     float64 // cabinet apron thickness below rail top
	railW      float64 // bounce rail width
	railH      float64 // bounce rail height above deck
	goalW      float64 // recessed goal slot opening width
	archH      float64 // overhead scoreboard top height above y=0
	strikerR   float64 // mallet base radius
	strikerH   float64 // mallet handle height
	puckR      float64 // puck radius
	puckH      float64 // puck thickness
	fourGoal   bool    // quad-goal layout on all 4 sides
	hasGuards  bool    // translucent acrylic side guards
	hasCoinOp  bool    // commercial coin-op doors & blower vents
	hasSliders bool    // manual side-mounted score sliders
}

func mahkSpecForPreset(preset string) mahkSpec {
	switch preset {
	case "arcade":
		return mahkSpec{
			length: 2.44, width: 1.28, deckY: 0.81, apronH: 0.24,
			railW: 0.075, railH: 0.042, goalW: 0.28, archH: 1.88,
			strikerR: 0.048, strikerH: 0.068, puckR: 0.036, puckH: 0.008,
			hasCoinOp: true,
		}
	case "neon":
		return mahkSpec{
			length: 2.44, width: 1.28, deckY: 0.81, apronH: 0.24,
			railW: 0.078, railH: 0.044, goalW: 0.28, archH: 1.92,
			strikerR: 0.048, strikerH: 0.068, puckR: 0.036, puckH: 0.008,
			hasGuards: true, hasCoinOp: true,
		}
	case "home":
		return mahkSpec{
			length: 2.13, width: 1.12, deckY: 0.79, apronH: 0.16,
			railW: 0.062, railH: 0.036, goalW: 0.24, archH: 1.66,
			strikerR: 0.044, strikerH: 0.060, puckR: 0.033, puckH: 0.007,
			hasSliders: true,
		}
	case "fourplayer":
		return mahkSpec{
			length: 2.16, width: 2.16, deckY: 0.81, apronH: 0.25,
			railW: 0.080, railH: 0.044, goalW: 0.28, archH: 1.98,
			strikerR: 0.048, strikerH: 0.068, puckR: 0.036, puckH: 0.008,
			fourGoal: true, hasCoinOp: true,
		}
	case "retro":
		return mahkSpec{
			length: 2.36, width: 1.24, deckY: 0.80, apronH: 0.26,
			railW: 0.076, railH: 0.044, goalW: 0.27, archH: 1.82,
			strikerR: 0.047, strikerH: 0.066, puckR: 0.035, puckH: 0.008,
			hasCoinOp: true,
		}
	case "mini":
		return mahkSpec{
			length: 0.92, width: 0.50, deckY: 0.14, apronH: 0.115,
			railW: 0.032, railH: 0.022, goalW: 0.12, archH: 0.52,
			strikerR: 0.024, strikerH: 0.034, puckR: 0.019, puckH: 0.005,
			hasSliders: true,
		}
	default:
		return mahkSpecForPreset("arcade")
	}
}

type mahkPalette struct {
	deck         [3]float64
	markings     [3]float64
	rails        [3]float64
	cabinet      [3]float64
	chrome       [3]float64
	emissive     [3]float64
	emissiveAlt  [3]float64
	strikerRed   [3]float64
	strikerBlue  [3]float64
	puck         [3]float64
	acrylic      [3]float64
	cabinetRough float32
	cabinetMetal float32
	emissiveGain float64
	markingsGlow float64
	puckGlow     float64
	acrylicAlpha float32
}

func mahkPaletteForTheme(theme string) mahkPalette {
	hex := mahkMustHexLinear
	switch theme {
	case "neon":
		return mahkPalette{
			deck:         hex("#0e1222"),
			markings:     hex("#00f0ff"),
			rails:        hex("#2a3044"),
			cabinet:      hex("#11131c"),
			chrome:       hex("#9eaac0"),
			emissive:     hex("#00f0ff"),
			emissiveAlt:  hex("#ff1ec8"),
			strikerRed:   hex("#ff249c"),
			strikerBlue:  hex("#00d8ff"),
			puck:         hex("#4cff00"),
			acrylic:      hex("#2ef2ff"),
			cabinetRough: 0.42,
			cabinetMetal: 0.24,
			emissiveGain: 3.0,
			markingsGlow: 1.1,
			puckGlow:     0.9,
			acrylicAlpha: 0.40,
		}
	case "retro":
		return mahkPalette{
			deck:         hex("#f0eadc"),
			markings:     hex("#c83c24"),
			rails:        hex("#cac5b8"),
			cabinet:      hex("#5e3820"),
			chrome:       hex("#e8e4da"),
			emissive:     hex("#ff9818"),
			emissiveAlt:  hex("#ff3222"),
			strikerRed:   hex("#cc2820"),
			strikerBlue:  hex("#2456a8"),
			puck:         hex("#ff6818"),
			acrylic:      hex("#d8c8a8"),
			cabinetRough: 0.68,
			cabinetMetal: 0.06,
			emissiveGain: 2.3,
			acrylicAlpha: 0.44,
		}
	case "ice":
		return mahkPalette{
			deck:         hex("#dceeff"),
			markings:     hex("#1c64d8"),
			rails:        hex("#cdd8e4"),
			cabinet:      hex("#1b293d"),
			chrome:       hex("#e8f0f8"),
			emissive:     hex("#38dcff"),
			emissiveAlt:  hex("#e0f6ff"),
			strikerRed:   hex("#e63044"),
			strikerBlue:  hex("#1878f0"),
			puck:         hex("#ff3824"),
			acrylic:      hex("#a8dcff"),
			cabinetRough: 0.50,
			cabinetMetal: 0.16,
			emissiveGain: 2.5,
			acrylicAlpha: 0.38,
		}
	default: // classic
		return mahkPalette{
			deck:         hex("#f2f5f8"),
			markings:     hex("#d62828"),
			rails:        hex("#c4ccd4"),
			cabinet:      hex("#1e222a"),
			chrome:       hex("#e4e8ee"),
			emissive:     hex("#ff3b28"),
			emissiveAlt:  hex("#24b4ff"),
			strikerRed:   hex("#e02424"),
			strikerBlue:  hex("#1d68e0"),
			puck:         hex("#e8ff28"),
			acrylic:      hex("#bfe8ff"),
			cabinetRough: 0.58,
			cabinetMetal: 0.12,
			emissiveGain: 2.4,
			acrylicAlpha: 0.42,
		}
	}
}

// ---------------------------------------------------------------------------
// Builder entry points
// ---------------------------------------------------------------------------

type mahkMeshSet struct {
	deck        *mahkSubmesh
	markings    *mahkSubmesh
	rails       *mahkSubmesh
	cabinet     *mahkSubmesh
	chrome      *mahkSubmesh
	emissive    *mahkSubmesh
	emissiveAlt *mahkSubmesh
	strikerRed  *mahkSubmesh
	strikerBlue *mahkSubmesh
	puck        *mahkSubmesh
	acrylic     *mahkSubmesh
}

func mahkBuildModel(opts mahkOptions) (*scenemodel.Built, mahkReport, error) {
	spec := mahkSpecForPreset(opts.Preset)
	pal := mahkPaletteForTheme(opts.Theme)
	rng := mahkNewRNG(opts.Seed)

	ms := &mahkMeshSet{
		deck:        &mahkSubmesh{},
		markings:    &mahkSubmesh{},
		rails:       &mahkSubmesh{},
		cabinet:     &mahkSubmesh{},
		chrome:      &mahkSubmesh{},
		emissive:    &mahkSubmesh{},
		emissiveAlt: &mahkSubmesh{},
		strikerRed:  &mahkSubmesh{},
		strikerBlue: &mahkSubmesh{},
		puck:        &mahkSubmesh{},
		acrylic:     &mahkSubmesh{},
	}

	mahkBuildCabinetAndBase(opts, spec, ms)
	mahkBuildDeckAndMarkings(opts, spec, ms)
	mahkBuildRailsAndGoals(opts, spec, ms)
	if opts.Arch {
		mahkBuildScoreboardArch(opts, spec, rng, ms)
	}
	if spec.hasSliders || !opts.Arch {
		mahkBuildScoreSliders(opts, spec, rng, ms)
	}
	mahkBuildStrikersAndPucks(opts, spec, rng, ms)

	allSubs := []*mahkSubmesh{
		ms.deck, ms.markings, ms.rails, ms.cabinet, ms.chrome,
		ms.emissive, ms.emissiveAlt, ms.strikerRed, ms.strikerBlue,
		ms.puck, ms.acrylic,
	}

	// Apply uniform scale and snap minimum Y cleanly to y = 0.
	if opts.Scale != 1.0 {
		for _, sub := range allSubs {
			sub.scaleUniform(float32(opts.Scale))
		}
	}
	minY := float32(math.Inf(1))
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if p.Y < minY {
				minY = p.Y
			}
		}
	}
	if !math.IsInf(float64(minY), 0) && math.Abs(float64(minY)) > 1e-6 {
		for _, sub := range allSubs {
			sub.translateY(-minY)
		}
	}

	type mahkMatEntry struct {
		sub *mahkSubmesh
		mat scenemodel.Material
	}
	entries := []mahkMatEntry{
		{
			sub: ms.deck,
			mat: scenemodel.Material{
				Name:               "airhockey_deck",
				BaseColor:          mahkVec4(pal.deck, 1.0),
				Roughness:          0.14,
				Metallic:           0.04,
				Clearcoat:          0.70,
				ClearcoatRoughness: 0.08,
			},
		},
		{
			sub: ms.markings,
			mat: scenemodel.Material{
				Name:      "airhockey_markings",
				BaseColor: mahkVec4(pal.markings, 1.0),
				Emissive:  mahkVec3Scaled(pal.markings, pal.markingsGlow),
				Roughness: 0.22,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.rails,
			mat: scenemodel.Material{
				Name:      "airhockey_rails",
				BaseColor: mahkVec4(pal.rails, 1.0),
				Roughness: 0.26,
				Metallic:  0.86,
			},
		},
		{
			sub: ms.cabinet,
			mat: scenemodel.Material{
				Name:      "airhockey_cabinet",
				BaseColor: mahkVec4(pal.cabinet, 1.0),
				Roughness: pal.cabinetRough,
				Metallic:  pal.cabinetMetal,
			},
		},
		{
			sub: ms.chrome,
			mat: scenemodel.Material{
				Name:      "airhockey_chrome",
				BaseColor: mahkVec4(pal.chrome, 1.0),
				Roughness: 0.14,
				Metallic:  0.94,
			},
		},
		{
			sub: ms.emissive,
			mat: scenemodel.Material{
				Name:      "airhockey_emissive",
				BaseColor: mahkVec4(pal.emissive, 1.0),
				Emissive:  mahkVec3Scaled(pal.emissive, pal.emissiveGain),
				Roughness: 0.18,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.emissiveAlt,
			mat: scenemodel.Material{
				Name:      "airhockey_emissive_alt",
				BaseColor: mahkVec4(pal.emissiveAlt, 1.0),
				Emissive:  mahkVec3Scaled(pal.emissiveAlt, pal.emissiveGain),
				Roughness: 0.18,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.strikerRed,
			mat: scenemodel.Material{
				Name:               "airhockey_striker_red",
				BaseColor:          mahkVec4(pal.strikerRed, 1.0),
				Roughness:          0.24,
				Metallic:           0.05,
				Clearcoat:          0.45,
				ClearcoatRoughness: 0.15,
			},
		},
		{
			sub: ms.strikerBlue,
			mat: scenemodel.Material{
				Name:               "airhockey_striker_blue",
				BaseColor:          mahkVec4(pal.strikerBlue, 1.0),
				Roughness:          0.24,
				Metallic:           0.05,
				Clearcoat:          0.45,
				ClearcoatRoughness: 0.15,
			},
		},
		{
			sub: ms.puck,
			mat: scenemodel.Material{
				Name:      "airhockey_puck",
				BaseColor: mahkVec4(pal.puck, 1.0),
				Emissive:  mahkVec3Scaled(pal.puck, pal.puckGlow),
				Roughness: 0.22,
				Metallic:  0.04,
			},
		},
		{
			sub: ms.acrylic,
			mat: scenemodel.Material{
				Name:        "airhockey_acrylic",
				BaseColor:   mahkVec4(pal.acrylic, pal.acrylicAlpha),
				Roughness:   0.08,
				Metallic:    0.10,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("airhockey_table")
	if err := root.AddChild(node); err != nil {
		return nil, mahkReport{}, fmt.Errorf("gen mesh airhockey: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"airhockey_table": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "airhockey_table",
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

	rep := mahkReport{
		Preset:    opts.Preset,
		Theme:     opts.Theme,
		Scale:     opts.Scale,
		Arch:      opts.Arch,
		Strikers:  opts.Strikers,
		Pucks:     opts.Pucks,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mahkCleanVec3(bMin),
		BoundsMax: mahkCleanVec3(bMax),
	}
	return built, rep, nil
}

func mahkWriteGLB(outPath string, opts mahkOptions) (mahkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mahkReport{}, errors.New("gen mesh airhockey: output path is required")
	}
	built, rep, err := mahkBuildModel(opts)
	if err != nil {
		return mahkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mahkReport{}, fmt.Errorf("gen mesh airhockey: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mahkReport{}, fmt.Errorf("gen mesh airhockey: mkdir: %w", err)
	}
	if err := mahkWriteFileAtomic(outPath, glbBytes); err != nil {
		return mahkReport{}, fmt.Errorf("gen mesh airhockey: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Structural builders
// ---------------------------------------------------------------------------

func mahkBuildCabinetAndBase(opts mahkOptions, spec mahkSpec, ms *mahkMeshSet) {
	apronTopY := spec.deckY + 0.004
	apronBotY := apronTopY - spec.apronH
	if apronBotY < 0.02 {
		apronBotY = 0.02
	}
	apronMidY := 0.5 * (apronTopY + apronBotY)
	actualApronH := apronTopY - apronBotY

	// Main under-deck cabinet apron box.
	ms.cabinet.addBox(0, apronMidY, 0, spec.width-0.016, actualApronH, spec.length-0.016)

	// Lower cabinet trim molding.
	if opts.Preset == "retro" {
		// Thick 1980s chrome T-molding bands top and bottom of apron.
		ms.chrome.addBox(0, apronBotY+0.012, 0, spec.width+0.008, 0.022, spec.length+0.008)
		ms.chrome.addBox(0, apronTopY-0.012, 0, spec.width+0.008, 0.018, spec.length+0.008)
	} else if opts.Preset == "neon" {
		// Glowing cyan/magenta neon wrap bands around cabinet lower bevel.
		ms.emissive.addBox(0, apronBotY+0.016, 0, spec.width+0.008, 0.016, spec.length+0.008)
		ms.emissiveAlt.addBox(0, apronTopY-0.018, 0, spec.width+0.006, 0.012, spec.length+0.006)
	} else {
		// Subtle metallic kick trim around cabinet underside.
		ms.rails.addBox(0, apronBotY+0.008, 0, spec.width-0.004, 0.014, spec.length-0.004)
	}

	switch opts.Preset {
	case "mini":
		// Compact tabletop rubber/chrome bumper feet grounded at y=0.
		footH := apronBotY
		fx := spec.width*0.5 - 0.055
		fz := spec.length*0.5 - 0.065
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				ms.chrome.addCylinder(sx*fx, 0, sz*fz, 0.024, 0.020, footH, 16, true, true)
			}
		}

	case "home":
		// Dual tapered A-frame pedestal legs with cross-brace panel and leveling pads.
		legH := apronBotY
		footH := 0.024
		legZ := spec.length * 0.34
		legSpanX := spec.width * 0.42
		for _, sz := range []float64{-1, 1} {
			cz := sz * legZ
			// Left and right slightly angled legs.
			for _, sx := range []float64{-1, 1} {
				ms.cabinet.addRotatedBox(sx*legSpanX*0.86, footH+0.5*(legH-footH), cz, 0.09, legH-footH, 0.14, 0, 0, sx*0.08)
				ms.chrome.addCylinder(sx*legSpanX*0.92, 0, cz, 0.042, 0.036, footH, 16, true, true)
			}
			// Horizontal cross-brace panel linking the pair of legs.
			ms.cabinet.addBox(0, legH*0.36, cz, legSpanX*1.64, 0.12, 0.032)
		}
		// Central under-deck fan box.
		ms.cabinet.addBox(0, apronBotY-0.06, 0, spec.width*0.32, 0.12, spec.length*0.24)

	case "fourplayer":
		// Central octagonal blower pedestal cabinet with 4 corner buttresses and 4 coin/card bezels.
		pedH := apronBotY
		footH := 0.030
		baseW := spec.width * 0.56
		topW := spec.width * 0.48
		// Central blower core.
		ms.cabinet.addTrapezoid(0, footH, 0, baseW, baseW, topW, topW, pedH-footH)
		// 4 corner buttress piers reaching toward the table corners.
		buttOff := spec.width * 0.34
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				ms.cabinet.addTrapezoid(sx*buttOff, footH, sz*buttOff, 0.24, 0.24, 0.18, 0.18, pedH-footH)
				ms.chrome.addCylinder(sx*buttOff, 0, sz*buttOff, 0.062, 0.050, footH, 16, true, true)
			}
		}
		// 4 side coin-op doors + ventilation louvers on each pedestal face.
		doorY := footH + (pedH-footH)*0.48
		faceDist := (baseW + topW) * 0.25
		for _, dir := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			dx, dz := dir[0], dir[1]
			if dx != 0 {
				ms.chrome.addBox(dx*(faceDist+0.012), doorY, 0, 0.024, 0.26, 0.22)
				ms.emissive.addBox(dx*(faceDist+0.026), doorY+0.04, -0.04, 0.008, 0.032, 0.022)
				ms.emissiveAlt.addBox(dx*(faceDist+0.026), doorY+0.04, 0.04, 0.008, 0.032, 0.022)
				for i := 0; i < 4; i++ {
					ly := footH + 0.06 + float64(i)*0.032
					ms.rails.addBox(dx*(faceDist+0.010), ly, 0.24, 0.016, 0.012, 0.16)
				}
			} else {
				ms.chrome.addBox(0, doorY, dz*(faceDist+0.012), 0.22, 0.26, 0.024)
				ms.emissive.addBox(-0.04, doorY+0.04, dz*(faceDist+0.026), 0.022, 0.032, 0.008)
				ms.emissiveAlt.addBox(0.04, doorY+0.04, dz*(faceDist+0.026), 0.022, 0.032, 0.008)
				for i := 0; i < 4; i++ {
					ly := footH + 0.06 + float64(i)*0.032
					ms.rails.addBox(0.24, ly, dz*(faceDist+0.010), 0.16, 0.012, 0.016)
				}
			}
		}

	case "neon":
		// Sleek angular cyberpunk pedestals with underglow neon edge strips and central blower spine.
		pedH := apronBotY
		footH := 0.028
		pedZ := spec.length * 0.30
		for _, sz := range []float64{-1, 1} {
			cz := sz * pedZ
			ms.cabinet.addTrapezoid(0, footH, cz, spec.width*0.76, 0.38, spec.width*0.64, 0.26, pedH-footH)
			// Glowing neon under-edge strips along left/right pedestal flanks.
			for _, sx := range []float64{-1, 1} {
				ms.emissive.addRotatedBox(sx*spec.width*0.36, footH+0.5*(pedH-footH), cz, 0.018, pedH-footH-0.04, 0.024, 0, 0, -sx*0.10)
				ms.chrome.addCylinder(sx*spec.width*0.32, 0, cz, 0.048, 0.040, footH, 16, true, true)
			}
			// Bottom neon glow bar.
			ms.emissiveAlt.addBox(0, footH+0.012, cz, spec.width*0.78, 0.014, 0.40)
		}
		// Central blower plenum bridge connecting front and rear pedestals.
		ms.cabinet.addBox(0, footH+0.55*(pedH-footH), 0, spec.width*0.42, (pedH-footH)*0.68, spec.length*0.44)
		// Side coin-op / card tap panel with glowing slot.
		mahkAddCoinDoor(spec.width*0.21+0.012, footH+(pedH-footH)*0.52, 0, 1, ms)
		mahkAddCoinDoor(-(spec.width*0.21 + 0.012), footH+(pedH-footH)*0.52, 0, -1, ms)

	case "retro":
		// Flared 1980s trapezoidal woodgrain pedestal legs with chrome foot caps and side blower cabinet.
		pedH := apronBotY
		footH := 0.032
		pedZ := spec.length * 0.31
		for _, sz := range []float64{-1, 1} {
			cz := sz * pedZ
			ms.cabinet.addTrapezoid(0, footH, cz, spec.width*0.80, 0.34, spec.width*0.66, 0.26, pedH-footH)
			// Chrome base collar around flared pedestal foot.
			ms.chrome.addBox(0, footH+0.018, cz, spec.width*0.81, 0.036, 0.35)
			for _, sx := range []float64{-1, 1} {
				ms.chrome.addCylinder(sx*spec.width*0.33, 0, cz, 0.046, 0.040, footH, 16, true, true)
			}
		}
		// Central under-deck blower housing with chrome louvers.
		ms.cabinet.addBox(0, footH+0.58*(pedH-footH), 0, spec.width*0.48, (pedH-footH)*0.72, spec.length*0.42)
		for _, sx := range []float64{-1, 1} {
			for i := 0; i < 5; i++ {
				ly := footH + 0.14 + float64(i)*0.034
				ms.chrome.addBox(sx*(spec.width*0.24+0.008), ly, -0.18, 0.014, 0.012, 0.22)
			}
		}
		mahkAddCoinDoor(spec.width*0.24+0.012, footH+(pedH-footH)*0.54, 0.14, 1, ms)

	default: // arcade
		// Commercial 8-foot dual pedestal + full central coin-op blower cabinet with toe-kick.
		pedH := apronBotY
		footH := 0.030
		pedZ := spec.length * 0.30
		for _, sz := range []float64{-1, 1} {
			cz := sz * pedZ
			ms.cabinet.addTrapezoid(0, footH, cz, spec.width*0.74, 0.42, spec.width*0.68, 0.36, pedH-footH)
			// Brushed aluminum corner trim strips on pedestals.
			for _, sx := range []float64{-1, 1} {
				ms.rails.addBox(sx*spec.width*0.35, footH+0.5*(pedH-footH), cz+sz*0.19, 0.022, pedH-footH-0.02, 0.022)
				ms.chrome.addCylinder(sx*spec.width*0.31, 0, cz, 0.050, 0.042, footH, 16, true, true)
			}
		}
		// Central blower plenum cabinet with ventilation louvers and recessed toe-kick.
		ms.cabinet.addBox(0, footH+0.56*(pedH-footH), 0, spec.width*0.52, (pedH-footH)*0.76, spec.length*0.46)
		for _, sx := range []float64{-1, 1} {
			for i := 0; i < 5; i++ {
				ly := footH + 0.12 + float64(i)*0.036
				ms.rails.addBox(sx*(spec.width*0.26+0.008), ly, -0.22, 0.014, 0.012, 0.24)
			}
		}
		// Commercial coin-op door on right flank.
		mahkAddCoinDoor(spec.width*0.26+0.012, footH+(pedH-footH)*0.54, 0.16, 1, ms)
		mahkAddCoinDoor(-(spec.width*0.26 + 0.012), footH+(pedH-footH)*0.54, 0.16, -1, ms)
	}
}

func mahkAddCoinDoor(x, y, z, sideSign float64, ms *mahkMeshSet) {
	// Outer chrome coin door bezel.
	ms.chrome.addBox(x, y, z, 0.022, 0.28, 0.22)
	// Inner dark recessed plate.
	ms.cabinet.addBox(x+sideSign*0.008, y, z, 0.012, 0.24, 0.18)
	// Dual illuminated coin-insert buttons.
	ms.emissive.addBox(x+sideSign*0.016, y+0.055, z-0.042, 0.010, 0.036, 0.026)
	ms.emissive.addBox(x+sideSign*0.016, y+0.055, z+0.042, 0.010, 0.036, 0.026)
	// Coin return pocket & key lock cylinder.
	ms.chrome.addBox(x+sideSign*0.015, y-0.058, z, 0.014, 0.056, 0.088)
	ms.chrome.addCylinderAxis(
		[3]float64{x + sideSign*0.010, y + 0.098, z},
		[3]float64{x + sideSign*0.022, y + 0.098, z},
		0.011, 0.011, 10, true, true,
	)
}

func mahkBuildDeckAndMarkings(opts mahkOptions, spec mahkSpec, ms *mahkMeshSet) {
	innerW := spec.width - 2*spec.railW
	innerL := spec.length - 2*spec.railW
	deckThick := 0.018

	// Glossy playing surface slab.
	ms.deck.addBox(0, spec.deckY-deckThick*0.5, 0, innerW+0.01, deckThick, innerL+0.01)

	markH := 0.0012
	markY := spec.deckY + markH*0.5
	lineW := math.Max(0.008, spec.width*0.012)

	// Center line across X.
	ms.markings.addBox(0, markY, 0, innerW-0.012, markH, lineW)
	if spec.fourGoal {
		// Cross center line across Z for 4-player arena.
		ms.markings.addBox(0, markY, 0, lineW, markH, innerL-0.012)
	}

	// Center face-off circle + center puck dot.
	centerR := math.Min(innerW, innerL) * 0.145
	ms.markings.addRing(0, spec.deckY, 0, centerR-lineW, centerR, markH, 32)
	ms.markings.addCylinder(0, spec.deckY, 0, lineW*1.3, lineW*1.3, markH, 16, false, true)

	// Goal creases (semi-circular arcs in front of each goal).
	creaseR := spec.goalW * 0.62
	// -Z goal crease (opens toward +Z).
	ms.markings.addArcRing(0, spec.deckY, -innerL*0.5, creaseR-lineW, creaseR, markH, 0, math.Pi, 24)
	// +Z goal crease (opens toward -Z).
	ms.markings.addArcRing(0, spec.deckY, innerL*0.5, creaseR-lineW, creaseR, markH, math.Pi, 2*math.Pi, 24)

	if spec.fourGoal {
		// -X goal crease (opens toward +X).
		ms.markings.addArcRing(-innerW*0.5, spec.deckY, 0, creaseR-lineW, creaseR, markH, -math.Pi*0.5, math.Pi*0.5, 24)
		// +X goal crease (opens toward -X).
		ms.markings.addArcRing(innerW*0.5, spec.deckY, 0, creaseR-lineW, creaseR, markH, math.Pi*0.5, math.Pi*1.5, 24)
	} else {
		// Two attack zone lines and 4 face-off circles for 2-player rinks.
		zoneZ := innerL * 0.24
		for _, sz := range []float64{-1, 1} {
			ms.markings.addBox(0, markY, sz*zoneZ, innerW-0.012, markH, lineW*0.75)
			foR := innerW * 0.085
			for _, sx := range []float64{-1, 1} {
				fx := sx * innerW * 0.27
				fz := sz * innerL * 0.34
				ms.markings.addRing(fx, spec.deckY, fz, foR-lineW*0.7, foR, markH, 20)
				ms.markings.addCylinder(fx, spec.deckY, fz, lineW*0.8, lineW*0.8, markH, 12, false, true)
			}
		}
	}

	_ = opts
}

func mahkBuildRailsAndGoals(opts mahkOptions, spec mahkSpec, ms *mahkMeshSet) {
	railBotY := spec.deckY - 0.004
	railTopY := spec.deckY + spec.railH
	railH := railTopY - railBotY
	railMidY := 0.5 * (railBotY + railTopY)
	halfW := spec.width * 0.5
	halfL := spec.length * 0.5
	innerW := spec.width - 2*spec.railW
	innerL := spec.length - 2*spec.railW

	// Helper for building a segmented end rail with a centered recessed goal opening,
	// top bridge lip, goal pocket box, and angled puck return chute.
	addGoalWallZ := func(zSign float64) {
		zCenter := zSign * (halfL - spec.railW*0.5)
		sideSegW := (spec.width - spec.goalW - 2*spec.railW) * 0.5
		if sideSegW > 0.01 {
			segX := spec.goalW*0.5 + sideSegW*0.5
			for _, sx := range []float64{-1, 1} {
				ms.rails.addBox(sx*segX, railMidY, zCenter, sideSegW, railH, spec.railW)
				// Raised outer lip bevel on rail.
				ms.rails.addBox(sx*segX, railTopY+0.004, zSign*(halfL-spec.railW*0.32), sideSegW, 0.008, spec.railW*0.58)
			}
		}
		// Goal bridge lip spanning over the puck slot.
		slotH := math.Max(0.014, spec.puckH*2.2)
		bridgeH := math.Max(0.014, railH-slotH)
		bridgeY := railTopY - bridgeH*0.5 + 0.004
		ms.rails.addBox(0, bridgeY, zCenter, spec.goalW+0.012, bridgeH+0.008, spec.railW)
		// Dark recessed goal slot interior & goal pocket catch box below end apron.
		ms.cabinet.addBox(0, spec.deckY+slotH*0.5, zSign*(halfL-spec.railW*0.2), spec.goalW, slotH, spec.railW*0.4)
		// End puck return catch pocket protruding slightly on the player end.
		pocketH := math.Min(0.11, spec.apronH*0.55)
		pocketY := spec.deckY - spec.apronH*0.62
		ms.cabinet.addBox(0, pocketY, zSign*(halfL+0.016), spec.goalW*0.82, pocketH, 0.058)
		ms.chrome.addBox(0, pocketY+pocketH*0.48, zSign*(halfL+0.022), spec.goalW*0.86, 0.012, 0.064)
		// Angled internal return chute under the deck.
		ms.rails.addRotatedBox(0, spec.deckY-spec.apronH*0.35, zSign*(halfL-spec.railW*0.8), spec.goalW*0.76, 0.012, 0.14, -zSign*0.48, 0, 0)
		// Neon accent strip along goal mouth if neon preset/theme.
		if opts.Preset == "neon" || opts.Theme == "neon" {
			ms.emissiveAlt.addBox(0, spec.deckY+slotH+0.005, zSign*(halfL-spec.railW+0.004), spec.goalW, 0.008, 0.008)
		}
	}

	addGoalWallX := func(xSign float64) {
		xCenter := xSign * (halfW - spec.railW*0.5)
		sideSegL := (spec.length - spec.goalW - 2*spec.railW) * 0.5
		if sideSegL > 0.01 {
			segZ := spec.goalW*0.5 + sideSegL*0.5
			for _, sz := range []float64{-1, 1} {
				ms.rails.addBox(xCenter, railMidY, sz*segZ, spec.railW, railH, sideSegL)
				ms.rails.addBox(xSign*(halfW-spec.railW*0.32), railTopY+0.004, sz*segZ, spec.railW*0.58, 0.008, sideSegL)
			}
		}
		slotH := math.Max(0.014, spec.puckH*2.2)
		bridgeH := math.Max(0.014, railH-slotH)
		bridgeY := railTopY - bridgeH*0.5 + 0.004
		ms.rails.addBox(xCenter, bridgeY, 0, spec.railW, bridgeH+0.008, spec.goalW+0.012)
		ms.cabinet.addBox(xSign*(halfW-spec.railW*0.2), spec.deckY+slotH*0.5, 0, spec.railW*0.4, slotH, spec.goalW)
		pocketH := math.Min(0.11, spec.apronH*0.55)
		pocketY := spec.deckY - spec.apronH*0.62
		ms.cabinet.addBox(xSign*(halfW+0.016), pocketY, 0, 0.058, pocketH, spec.goalW*0.82)
		ms.chrome.addBox(xSign*(halfW+0.022), pocketY+pocketH*0.48, 0, 0.064, 0.012, spec.goalW*0.86)
		ms.rails.addRotatedBox(xSign*(halfW-spec.railW*0.8), spec.deckY-spec.apronH*0.35, 0, 0.14, 0.012, spec.goalW*0.76, 0, 0, xSign*0.48)
		if opts.Preset == "neon" || opts.Theme == "neon" {
			ms.emissiveAlt.addBox(xSign*(halfW-spec.railW+0.004), spec.deckY+slotH+0.005, 0, 0.008, 0.008, spec.goalW)
		}
	}

	// Build -Z and +Z goal rails.
	addGoalWallZ(-1)
	addGoalWallZ(1)

	if spec.fourGoal {
		// Build -X and +X goal rails for 4-player table.
		addGoalWallX(-1)
		addGoalWallX(1)
	} else {
		// Continuous anodized aluminum side rails along -X and +X.
		for _, sx := range []float64{-1, 1} {
			xCenter := sx * (halfW - spec.railW*0.5)
			ms.rails.addBox(xCenter, railMidY, 0, spec.railW, railH, innerL)
			ms.rails.addBox(sx*(halfW-spec.railW*0.32), railTopY+0.004, 0, spec.railW*0.58, 0.008, innerL)
			// Neon inner bounce rail glow strips.
			if opts.Preset == "neon" || opts.Theme == "neon" {
				ms.emissive.addBox(sx*(halfW-spec.railW-0.002), spec.deckY+spec.railH*0.48, 0, 0.006, 0.012, innerL-0.04)
			}
		}
	}

	// Chrome corner caps at all 4 corners.
	capR := spec.railW * 0.72
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (halfW - spec.railW*0.5)
			cz := sz * (halfL - spec.railW*0.5)
			ms.chrome.addCylinder(cx, railBotY, cz, capR, capR*0.94, railH+0.012, 16, true, true)
			if spec.fourGoal {
				// Angled corner deflector bumper inside the 4-player arena corners.
				bx := sx * (innerW*0.5 - 0.06)
				bz := sz * (innerL*0.5 - 0.06)
				ms.rails.addRotatedBox(bx, railMidY, bz, 0.17, railH, 0.04, 0, sx*sz*math.Pi*0.25, 0)
			}
		}
	}

	// Translucent acrylic side guards (neon preset).
	if spec.hasGuards {
		guardH := 0.14
		guardThick := 0.010
		guardLen := innerL * 0.76
		for _, sx := range []float64{-1, 1} {
			gx := sx * (halfW - spec.railW*0.22)
			ms.acrylic.addBox(gx, railTopY+0.014+guardH*0.5, 0, guardThick, guardH, guardLen)
			// Chrome standoff posts holding the acrylic guard.
			for _, f := range []float64{-0.34, 0, 0.34} {
				gz := f * innerL
				ms.chrome.addCylinder(gx, railTopY+0.004, gz, 0.010, 0.010, 0.028, 10, true, true)
			}
			// Top glowing edge strip along the acrylic guard.
			ms.emissive.addBox(gx, railTopY+0.014+guardH+0.004, 0, guardThick*1.2, 0.007, guardLen)
		}
	}
}

func mahkBuildScoreboardArch(opts mahkOptions, spec mahkSpec, rng *mahkRNG, ms *mahkMeshSet) {
	railTopY := spec.deckY + spec.railH
	halfW := spec.width * 0.5
	topY := spec.archH
	if topY <= railTopY+0.22 {
		topY = railTopY + 0.36
	}
	spanH := topY - railTopY

	// Deterministic scores (0..9) rendered as glowing 7-segment LED bars.
	scoreA := int(rng.nextUint64() % 10)
	scoreB := int(rng.nextUint64() % 10)

	switch {
	case spec.fourGoal:
		// 4-post diagonal overhead canopy for 4-player arena.
		canopyW := spec.width * 0.34
		canopyH := 0.22
		canopyY := topY - canopyH*0.5
		postBase := spec.width*0.5 - spec.railW*0.5
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				pts := [][3]float64{
					{sx * postBase, railTopY, sz * postBase},
					{sx * postBase * 0.96, railTopY + spanH*0.42, sz * postBase * 0.96},
					{sx * postBase * 0.62, railTopY + spanH*0.78, sz * postBase * 0.62},
					{sx * canopyW * 0.42, canopyY, sz * canopyW * 0.42},
				}
				ms.rails.addCurveTube(pts, 0.028, 12)
				ms.chrome.addCylinder(sx*postBase, railTopY, sz*postBase, 0.044, 0.036, 0.045, 14, true, true)
			}
		}
		// Central 4-sided scoreboard housing.
		ms.cabinet.addBox(0, canopyY, 0, canopyW, canopyH, canopyW)
		ms.chrome.addBox(0, canopyY+canopyH*0.5+0.01, 0, canopyW+0.03, 0.02, canopyW+0.03)
		// Overhead rink downlight panel on underside.
		ms.emissiveAlt.addBox(0, canopyY-canopyH*0.5-0.008, 0, canopyW*0.72, 0.016, canopyW*0.72)
		// 4 LED digit faces (one facing each player).
		digitH := canopyH * 0.56
		digitW := digitH * 0.52
		faceOff := canopyW*0.5 + 0.005
		mahkAddLEDDigitZ(ms.emissive, 0, canopyY, faceOff, digitW, digitH, 0.010, scoreA)
		mahkAddLEDDigitZ(ms.emissiveAlt, 0, canopyY, -faceOff, digitW, digitH, 0.010, scoreB)
		mahkAddLEDDigitX(ms.emissive, faceOff, canopyY, 0, digitW, digitH, 0.010, (scoreA+3)%10)
		mahkAddLEDDigitX(ms.emissiveAlt, -faceOff, canopyY, 0, digitW, digitH, 0.010, (scoreB+5)%10)

	case opts.Preset == "retro":
		// Chunky 1980s boxy scoreboard bridge with vertical side pylons and amber marquee.
		pylonX := halfW - spec.railW*0.45
		boxH := math.Min(0.24, spanH*0.26)
		boxY := topY - boxH*0.5
		boxD := 0.22
		for _, sx := range []float64{-1, 1} {
			// Flared retro pylon column.
			ms.cabinet.addBox(sx*pylonX, railTopY+0.5*(boxY-railTopY), 0, 0.09, boxY-railTopY, 0.16)
			ms.chrome.addBox(sx*(pylonX+sx*0.048), railTopY+0.5*(boxY-railTopY), 0, 0.012, boxY-railTopY-0.02, 0.17)
		}
		// Overhead boxy scoreboard header.
		ms.cabinet.addBox(0, boxY, 0, spec.width+0.04, boxH, boxD)
		ms.chrome.addBox(0, boxY+boxH*0.5+0.01, 0, spec.width+0.06, 0.02, boxD+0.02)
		ms.chrome.addBox(0, boxY-boxH*0.5-0.01, 0, spec.width+0.06, 0.02, boxD+0.02)
		// Overhead glowing marquee bar + downlight.
		ms.emissive.addBox(0, boxY-boxH*0.5-0.022, 0, spec.width*0.74, 0.014, boxD*0.55)
		// Dual-sided retro score readouts.
		digitH := boxH * 0.56
		digitW := digitH * 0.52
		for _, sz := range []float64{-1, 1} {
			fz := sz * (boxD*0.5 + 0.005)
			mahkAddLEDDigitZ(ms.emissiveAlt, -0.18, boxY, fz, digitW, digitH, 0.010, scoreA)
			mahkAddLEDDigitZ(ms.emissive, 0.18, boxY, fz, digitW, digitH, 0.010, scoreB)
			// Center colon / divider bar.
			ms.emissive.addBox(0, boxY, fz, 0.018, digitH*0.55, 0.008)
		}

	default:
		// Curved commercial arcade / neon / scaled gantry scoreboard arch.
		postX := halfW - spec.railW*0.45
		canopyW := spec.width * 0.62
		canopyH := math.Min(0.22, spanH*0.24)
		canopyD := math.Min(0.20, spec.width*0.16)
		canopyY := topY - canopyH*0.5
		tubeR := math.Max(0.012, spec.width*0.022)

		// Curved tubular arch stanchions on left and right.
		for _, sx := range []float64{-1, 1} {
			pts := [][3]float64{
				{sx * postX, railTopY, 0},
				{sx * (postX + spec.width*0.03), railTopY + spanH*0.30, 0},
				{sx * (postX - spec.width*0.02), railTopY + spanH*0.64, 0},
				{sx * (canopyW*0.5 + tubeR*0.6), canopyY + canopyH*0.08, 0},
			}
			ms.rails.addCurveTube(pts, tubeR, 14)
			// Chrome base collar & mounting flange.
			ms.chrome.addCylinder(sx*postX, railTopY, 0, tubeR*1.55, tubeR*1.35, tubeR*1.6, 14, true, true)
			// Neon accent chevrons on arch stanchions for neon preset.
			if opts.Preset == "neon" {
				ms.emissive.addRotatedBox(sx*(postX+spec.width*0.03+tubeR*1.1), railTopY+spanH*0.36, 0, 0.012, spanH*0.24, 0.020, 0, 0, sx*0.14)
				ms.emissiveAlt.addRotatedBox(sx*(postX-spec.width*0.01+tubeR*1.0), railTopY+spanH*0.62, 0, 0.012, spanH*0.16, 0.020, 0, 0, sx*0.32)
			}
		}

		// Central curved-top scoreboard housing.
		ms.cabinet.addBox(0, canopyY, 0, canopyW, canopyH, canopyD)
		ms.chrome.addBox(0, canopyY+canopyH*0.5+0.008, 0, canopyW+0.02, 0.016, canopyD+0.016)
		// Overhead LED downlight diffuser bar illuminating the playing rink.
		ms.emissiveAlt.addBox(0, canopyY-canopyH*0.5-0.007, 0, canopyW*0.80, 0.014, canopyD*0.52)

		// Dual-sided digital LED score displays (facing -Z and +Z).
		digitH := canopyH * 0.56
		digitW := digitH * 0.50
		digitOffX := canopyW * 0.24
		for _, sz := range []float64{-1, 1} {
			fz := sz * (canopyD*0.5 + 0.005)
			mahkAddLEDDigitZ(ms.emissive, -digitOffX, canopyY, fz, digitW, digitH, 0.009, scoreA)
			mahkAddLEDDigitZ(ms.emissiveAlt, digitOffX, canopyY, fz, digitW, digitH, 0.009, scoreB)
			// Center glowing dash between P1 and P2 scores.
			ms.emissive.addBox(0, canopyY, fz, digitW*0.45, digitH*0.14, 0.008)
		}
	}
}

func mahkBuildScoreSliders(opts mahkOptions, spec mahkSpec, rng *mahkRNG, ms *mahkMeshSet) {
	if spec.fourGoal {
		return
	}
	railTopY := spec.deckY + spec.railH
	halfW := spec.width * 0.5
	trackLen := math.Min(0.28, spec.length*0.24)
	rodR := math.Max(0.003, spec.railW*0.08)
	beadR := rodR * 2.4
	beadH := math.Max(0.010, trackLen*0.055)

	for i, sx := range []float64{-1, 1} {
		x := sx * (halfW - spec.railW*0.35)
		y := railTopY + 0.016
		// End mounting posts.
		for _, sz := range []float64{-1, 1} {
			ms.chrome.addCylinder(x, railTopY, sz*trackLen*0.5, rodR*1.4, rodR*1.4, 0.020, 10, true, true)
		}
		// Horizontal chrome slider rod.
		ms.chrome.addCylinderAxis(
			[3]float64{x, y, -trackLen * 0.5},
			[3]float64{x, y, trackLen * 0.5},
			rodR, rodR, 10, true, true,
		)
		// Sliding score beads (split into scored vs remaining).
		scored := 2 + int(rng.nextUint64()%4)
		beadSub := ms.strikerRed
		if i == 1 {
			beadSub = ms.strikerBlue
		}
		for b := 0; b < 7; b++ {
			var bz float64
			if b < scored {
				bz = -trackLen*0.42 + float64(b)*beadH*1.25
			} else {
				bz = trackLen*0.42 - float64(6-b)*beadH*1.25
			}
			beadSub.addCylinderAxis(
				[3]float64{x, y, bz - beadH*0.45},
				[3]float64{x, y, bz + beadH*0.45},
				beadR, beadR, 10, true, true,
			)
		}
	}
	_ = opts
}

func mahkBuildStrikersAndPucks(opts mahkOptions, spec mahkSpec, rng *mahkRNG, ms *mahkMeshSet) {
	innerW := spec.width - 2*spec.railW
	innerL := spec.length - 2*spec.railW
	deckY := spec.deckY

	// Compute striker positions cleanly within player zones.
	type strikerPos struct {
		x, z float64
		red  bool
	}
	var strikers []strikerPos

	jitterX := (rng.float64() - 0.5) * innerW * 0.18
	jitterZ := (rng.float64() - 0.5) * innerL * 0.08

	if spec.fourGoal && opts.Strikers == 4 {
		// One striker in front of each of the 4 goals.
		off := innerW * 0.34
		strikers = []strikerPos{
			{x: jitterX * 0.4, z: -off, red: true},
			{x: -jitterX * 0.4, z: off, red: false},
			{x: -off, z: jitterZ * 0.4, red: true},
			{x: off, z: -jitterZ * 0.4, red: false},
		}
	} else if opts.Strikers == 4 {
		// Doubles play on a 2-goal table: 2 strikers per half.
		zOff := innerL * 0.32
		xOff := innerW * 0.24
		strikers = []strikerPos{
			{x: -xOff + jitterX*0.2, z: -zOff, red: true},
			{x: xOff + jitterX*0.2, z: -zOff * 0.72, red: true},
			{x: -xOff - jitterX*0.2, z: zOff * 0.72, red: false},
			{x: xOff - jitterX*0.2, z: zOff, red: false},
		}
	} else {
		// Standard 2-player head-to-head placement.
		zOff := innerL * 0.34
		strikers = []strikerPos{
			{x: jitterX, z: -zOff + jitterZ*0.5, red: true},
			{x: -jitterX * 0.7, z: zOff - jitterZ*0.5, red: false},
		}
	}

	for _, s := range strikers {
		sub := ms.strikerRed
		if !s.red {
			sub = ms.strikerBlue
		}
		mahkAddStriker(s.x, deckY, s.z, spec.strikerR, spec.strikerH, sub, ms.cabinet)
	}

	// Place 1..4 pucks cleanly on the center region of the deck without overlapping strikers.
	maxSpreadX := innerW * 0.22
	maxSpreadZ := innerL * 0.16
	for i := 0; i < opts.Pucks; i++ {
		var px, pz float64
		if opts.Pucks == 1 {
			px = (rng.float64() - 0.5) * maxSpreadX * 0.8
			pz = (rng.float64() - 0.5) * maxSpreadZ * 0.6
		} else {
			angle := float64(i)*2*math.Pi/float64(opts.Pucks) + rng.float64()*0.4
			dist := math.Max(spec.puckR*2.8, math.Min(maxSpreadX, maxSpreadZ)*0.65)
			px = math.Cos(angle) * dist
			pz = math.Sin(angle) * dist
		}
		mahkAddPuck(px, deckY, pz, spec.puckR, spec.puckH, ms.puck)
	}
}

func mahkAddStriker(x, y, z, r, h float64, bodySub, feltSub *mahkSubmesh) {
	// Thin dark felt pad underneath the striker.
	feltH := math.Max(0.0015, h*0.03)
	feltSub.addCylinder(x, y, z, r*0.96, r*0.96, feltH, 20, true, false)

	// Wide beveled base skirt.
	baseH := h * 0.22
	bodySub.addCylinder(x, y+feltH, z, r, r*0.92, baseH, 24, false, true)
	// Raised outer lip ring around base.
	bodySub.addRing(x, y+feltH+baseH, z, r*0.78, r*0.92, h*0.08, 24)
	// Tapered central dome + ergonomic grip post.
	stemH := h * 0.62
	bodySub.addCylinder(x, y+feltH+baseH, z, r*0.42, r*0.34, stemH, 20, false, true)
	// Rounded grip cap at top.
	capH := h * 0.14
	bodySub.addCylinder(x, y+feltH+baseH+stemH, z, r*0.34, r*0.24, capH, 20, false, true)
}

func mahkAddPuck(x, y, z, r, h float64, sub *mahkSubmesh) {
	// Main puck cylinder with slight top bevel.
	sub.addCylinder(x, y, z, r, r*0.98, h*0.80, 24, true, true)
	sub.addCylinder(x, y+h*0.80, z, r*0.98, r*0.90, h*0.20, 24, false, true)
}

// ---------------------------------------------------------------------------
// 7-segment LED digit geometry helpers
// ---------------------------------------------------------------------------

// Seven-segment bitmask order: bit 0=top, 1=top-right, 2=bot-right, 3=bot, 4=bot-left, 5=top-left, 6=mid.
var mahkDigitMasks = [10]uint8{
	0b0111111, // 0
	0b0000110, // 1
	0b1011011, // 2
	0b1001111, // 3
	0b1100110, // 4
	0b1101101, // 5
	0b1111101, // 6
	0b0000111, // 7
	0b1111111, // 8
	0b1101111, // 9
}

func mahkAddLEDDigitZ(sub *mahkSubmesh, cx, cy, cz, w, h, depth float64, digit int) {
	if digit < 0 || digit > 9 {
		digit = 0
	}
	mask := mahkDigitMasks[digit]
	t := math.Max(0.008, w*0.20)
	halfW := w * 0.5
	halfH := h * 0.5
	segH := halfH - t*0.5
	segW := w - t*0.6

	if mask&(1<<0) != 0 { // top
		sub.addBox(cx, cy+halfH-t*0.5, cz, segW, t, depth)
	}
	if mask&(1<<1) != 0 { // top-right
		sub.addBox(cx+halfW-t*0.5, cy+halfH*0.5, cz, t, segH, depth)
	}
	if mask&(1<<2) != 0 { // bot-right
		sub.addBox(cx+halfW-t*0.5, cy-halfH*0.5, cz, t, segH, depth)
	}
	if mask&(1<<3) != 0 { // bot
		sub.addBox(cx, cy-halfH+t*0.5, cz, segW, t, depth)
	}
	if mask&(1<<4) != 0 { // bot-left
		sub.addBox(cx-halfW+t*0.5, cy-halfH*0.5, cz, t, segH, depth)
	}
	if mask&(1<<5) != 0 { // top-left
		sub.addBox(cx-halfW+t*0.5, cy+halfH*0.5, cz, t, segH, depth)
	}
	if mask&(1<<6) != 0 { // mid
		sub.addBox(cx, cy, cz, segW, t, depth)
	}
}

func mahkAddLEDDigitX(sub *mahkSubmesh, cx, cy, cz, w, h, depth float64, digit int) {
	if digit < 0 || digit > 9 {
		digit = 0
	}
	mask := mahkDigitMasks[digit]
	t := math.Max(0.008, w*0.20)
	halfW := w * 0.5
	halfH := h * 0.5
	segH := halfH - t*0.5
	segW := w - t*0.6

	if mask&(1<<0) != 0 {
		sub.addBox(cx, cy+halfH-t*0.5, cz, depth, t, segW)
	}
	if mask&(1<<1) != 0 {
		sub.addBox(cx, cy+halfH*0.5, cz+halfW-t*0.5, depth, segH, t)
	}
	if mask&(1<<2) != 0 {
		sub.addBox(cx, cy-halfH*0.5, cz+halfW-t*0.5, depth, segH, t)
	}
	if mask&(1<<3) != 0 {
		sub.addBox(cx, cy-halfH+t*0.5, cz, depth, t, segW)
	}
	if mask&(1<<4) != 0 {
		sub.addBox(cx, cy-halfH*0.5, cz-halfW+t*0.5, depth, segH, t)
	}
	if mask&(1<<5) != 0 {
		sub.addBox(cx, cy+halfH*0.5, cz-halfW+t*0.5, depth, segH, t)
	}
	if mask&(1<<6) != 0 {
		sub.addBox(cx, cy, cz, depth, t, segW)
	}
}

// ---------------------------------------------------------------------------
// Low-level geometry helpers (prefix: mahk)
// ---------------------------------------------------------------------------

type mahkSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mahkSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mahkSubmesh) addQuad(p0, p1, p2, p3 [3]float64, n [3]float64) {
	uLen := mahkDist(p0, p1)
	vLen := mahkDist(p0, p3)
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], uLen, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], uLen, vLen)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, vLen)
	m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
}

func (m *mahkSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	// -Z back
	m.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	// +X right
	m.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	// -X left
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	// +Y top
	m.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	// -Y bottom
	m.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

func (m *mahkSubmesh) addRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(p [3]float64) [3]float64 {
		q := mahkRotateXYZ(p, rx, ry, rz)
		return [3]float64{q[0] + cx, q[1] + cy, q[2] + cz}
	}
	xfN := func(n [3]float64) [3]float64 {
		return mahkNormalize(mahkRotateXYZ(n, rx, ry, rz))
	}

	faces := []struct {
		v [4][3]float64
		n [3]float64
	}{
		{[4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, [3]float64{0, 0, 1}},
		{[4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, [3]float64{0, 0, -1}},
		{[4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, [3]float64{1, 0, 0}},
		{[4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, [3]float64{-1, 0, 0}},
		{[4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, [3]float64{0, 1, 0}},
		{[4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, [3]float64{0, -1, 0}},
	}
	for _, f := range faces {
		m.addQuad(xf(f.v[0]), xf(f.v[1]), xf(f.v[2]), xf(f.v[3]), xfN(f.n))
	}
}

func (m *mahkSubmesh) addTrapezoid(cx, y0, cz, w0, d0, w1, d1, h float64) {
	if h <= 0 || w0 <= 0 || d0 <= 0 || w1 <= 0 || d1 <= 0 {
		return
	}
	y1 := y0 + h
	b0 := [3]float64{cx - w0*0.5, y0, cz + d0*0.5}
	b1 := [3]float64{cx + w0*0.5, y0, cz + d0*0.5}
	b2 := [3]float64{cx + w0*0.5, y0, cz - d0*0.5}
	b3 := [3]float64{cx - w0*0.5, y0, cz - d0*0.5}

	t0 := [3]float64{cx - w1*0.5, y1, cz + d1*0.5}
	t1 := [3]float64{cx + w1*0.5, y1, cz + d1*0.5}
	t2 := [3]float64{cx + w1*0.5, y1, cz - d1*0.5}
	t3 := [3]float64{cx - w1*0.5, y1, cz - d1*0.5}

	m.addQuad(b0, b1, t1, t0, mahkFaceNormal(b0, b1, t1))
	m.addQuad(b1, b2, t2, t1, mahkFaceNormal(b1, b2, t2))
	m.addQuad(b2, b3, t3, t2, mahkFaceNormal(b2, b3, t3))
	m.addQuad(b3, b0, t0, t3, mahkFaceNormal(b3, b0, t0))
	m.addQuad(t0, t1, t2, t3, [3]float64{0, 1, 0})
	m.addQuad(b3, b2, b1, b0, [3]float64{0, -1, 0})
}

func (m *mahkSubmesh) addCylinder(cx, y0, cz, r0, r1, h float64, segs int, capBot, capTop bool) {
	if h <= 0 || segs < 3 || (r0 <= 0 && r1 <= 0) {
		return
	}
	y1 := y0 + h
	slope := (r0 - r1) / h

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0 := mahkNormalize([3]float64{c0, slope, s0})
		n1 := mahkNormalize([3]float64{c1, slope, s1})

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v0 := m.addVertex(cx+c0*r0, y0, cz+s0*r0, n0[0], n0[1], n0[2], u0, 0)
		v1 := m.addVertex(cx+c1*r0, y0, cz+s1*r0, n1[0], n1[1], n1[2], u1, 0)
		v2 := m.addVertex(cx+c1*r1, y1, cz+s1*r1, n1[0], n1[1], n1[2], u1, h)
		v3 := m.addVertex(cx+c0*r1, y1, cz+s0*r1, n0[0], n0[1], n0[2], u0, h)
		m.indices = append(m.indices, v0, v2, v1, v0, v3, v2)
	}

	if capTop && r1 > 0 {
		center := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+c*r1, y1, cz+s*r1, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ring[next], ring[i])
		}
	}

	if capBot && r0 > 0 {
		center := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.addVertex(cx+c*r0, y0, cz+s*r0, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, center, ring[i], ring[next])
		}
	}
}

func (m *mahkSubmesh) addCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mahkSub(p1, p0)
	length := mahkLen(axis)
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := mahkScale(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(mahkDot(dir, up)) > 0.95 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := mahkNormalize(mahkCross(up, dir))
	vAxis := mahkCross(dir, uAxis)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	norms := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		a := 2 * math.Pi * float64(i) / float64(segs)
		c, s := math.Cos(a), math.Sin(a)
		radial := mahkAdd(mahkScale(uAxis, c), mahkScale(vAxis, s))
		ring0[i] = mahkAdd(p0, mahkScale(radial, r0))
		ring1[i] = mahkAdd(p1, mahkScale(radial, r1))
		norms[i] = radial
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i0 := m.addVertex(ring0[i][0], ring0[i][1], ring0[i][2], norms[i][0], norms[i][1], norms[i][2], u0, 0)
		i1 := m.addVertex(ring0[next][0], ring0[next][1], ring0[next][2], norms[next][0], norms[next][1], norms[next][2], u1, 0)
		i2 := m.addVertex(ring1[next][0], ring1[next][1], ring1[next][2], norms[next][0], norms[next][1], norms[next][2], u1, length)
		i3 := m.addVertex(ring1[i][0], ring1[i][1], ring1[i][2], norms[i][0], norms[i][1], norms[i][2], u0, length)
		m.indices = append(m.indices, i0, i1, i2, i0, i2, i3)
	}
	if cap0 && r0 > 0 {
		n := mahkScale(dir, -1)
		cIdx := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			capRing[i] = m.addVertex(ring0[i][0], ring0[i][1], ring0[i][2], n[0], n[1], n[2], 0, 0)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capRing[next], capRing[i])
		}
	}
	if cap1 && r1 > 0 {
		n := dir
		cIdx := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			capRing[i] = m.addVertex(ring1[i][0], ring1[i][1], ring1[i][2], n[0], n[1], n[2], 0, 0)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.indices = append(m.indices, cIdx, capRing[i], capRing[next])
		}
	}
}

func (m *mahkSubmesh) addCurveTube(points [][3]float64, radius float64, segs int) {
	if len(points) < 2 || radius <= 0 || segs < 3 {
		return
	}
	for i := 0; i+1 < len(points); i++ {
		m.addCylinderAxis(points[i], points[i+1], radius, radius, segs, i == 0, i+1 == len(points)-1)
		if i > 0 {
			// Small joint sphere/cap to hide seam between polyline segments.
			p := points[i]
			m.addBox(p[0], p[1], p[2], radius*1.85, radius*1.85, radius*1.85)
		}
	}
}

func (m *mahkSubmesh) addRing(cx, y0, cz, rIn, rOut, h float64, segs int) {
	m.addArcRing(cx, y0, cz, rIn, rOut, h, 0, 2*math.Pi, segs)
}

func (m *mahkSubmesh) addArcRing(cx, y0, cz, rIn, rOut, h, a0, a1 float64, segs int) {
	if rOut <= rIn || rIn < 0 || h <= 0 || segs < 2 {
		return
	}
	y1 := y0 + h
	for i := 0; i < segs; i++ {
		t0 := a0 + (a1-a0)*float64(i)/float64(segs)
		t1 := a0 + (a1-a0)*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		pi0 := [3]float64{cx + c0*rIn, y1, cz + s0*rIn}
		po0 := [3]float64{cx + c0*rOut, y1, cz + s0*rOut}
		po1 := [3]float64{cx + c1*rOut, y1, cz + s1*rOut}
		pi1 := [3]float64{cx + c1*rIn, y1, cz + s1*rIn}
		// Top annular face.
		m.addQuad(pi0, pi1, po1, po0, [3]float64{0, 1, 0})

		// Outer vertical skirt.
		bo0 := [3]float64{cx + c0*rOut, y0, cz + s0*rOut}
		bo1 := [3]float64{cx + c1*rOut, y0, cz + s1*rOut}
		m.addQuad(bo0, po0, po1, bo1, mahkNormalize([3]float64{c0 + c1, 0, s0 + s1}))
	}
}

func (m *mahkSubmesh) scaleUniform(s float32) {
	for i := range m.positions {
		m.positions[i].X *= s
		m.positions[i].Y *= s
		m.positions[i].Z *= s
	}
}

func (m *mahkSubmesh) translateY(dy float32) {
	for i := range m.positions {
		m.positions[i].Y += dy
	}
}

// ---------------------------------------------------------------------------
// Math, RNG, color, and I/O helpers (prefix: mahk)
// ---------------------------------------------------------------------------

type mahkRNG struct {
	state uint64
}

func mahkNewRNG(seed int64) *mahkRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mahkRNG{state: s}
}

func (r *mahkRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mahkRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mahkAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mahkSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mahkScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mahkDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mahkCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mahkLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mahkDist(a, b [3]float64) float64 {
	return mahkLen(mahkSub(b, a))
}

func mahkNormalize(a [3]float64) [3]float64 {
	l := mahkLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mahkFaceNormal(a, b, c [3]float64) [3]float64 {
	return mahkNormalize(mahkCross(mahkSub(b, a), mahkSub(c, a)))
}

func mahkRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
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
	return [3]float64{x, y, z}
}

func mahkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mahkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mahkCleanZero(v[0]), mahkCleanZero(v[1]), mahkCleanZero(v[2])}
}

func mahkVec4(rgb [3]float64, a float32) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: a}
}

func mahkVec3Scaled(rgb [3]float64, gain float64) math3d.Vec3 {
	if gain <= 0 {
		return math3d.Vec3{}
	}
	return math3d.Vec3{X: float32(rgb[0] * gain), Y: float32(rgb[1] * gain), Z: float32(rgb[2] * gain)}
}

func mahkMustHexLinear(raw string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return [3]float64{
		mahkSRGBToLinear(float64(r) / 255.0),
		mahkSRGBToLinear(float64(g) / 255.0),
		mahkSRGBToLinear(float64(b) / 255.0),
	}
}

func mahkSRGBToLinear(c float64) float64 {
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

func mahkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshairhockey-*.tmp")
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
