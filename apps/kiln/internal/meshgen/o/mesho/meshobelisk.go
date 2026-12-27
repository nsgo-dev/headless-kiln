package mesho

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshobeliskCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshobelisk",
	Summary: "Generate procedural obelisk, runic obelisk, sci-fi alien obelisk, ruined monument, arcane pylon, torchlit Egyptian, and cursed rune obelisk GLBs",
	Define:  moblDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"torchlit-egyptian", "egyptian"}, {"arcane", "arcane"}, {"cursed", "cursed"}},
	Command: mobkrCommand,
})

type moblResult struct {
	clikit.Result
	authormeshobservatory.MeshObeliskReport
}

func moblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshObeliskOptions()
	var (
		outPath         string
		preset          string
		height          float64
		baseWidth       float64
		topWidth        float64
		pedestalHeight  float64
		pyramidionRatio float64
		runeBands       int
		damage          float64
		seed            int64
		stoneColor      string
		capColor        string
		glowColor       string
		pedestalColor   string
		asJSON          bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "obelisk `style`: egyptian, runic, scifi, ruined, or pylon; kiln gen mesh monolith makes alien slabs and brutalist spires")
	fs.Float64Var(&height, "height", defaults.Height, "overall monument `height` in meters (> 0)")
	fs.Float64Var(&baseWidth, "base-width", defaults.BaseWidth, "shaft base `width` in meters (> 0)")
	fs.Float64Var(&topWidth, "top-width", defaults.TopWidth, "shaft top `width` in meters (> 0 and <= base-width)")
	fs.Float64Var(&pedestalHeight, "pedestal-height", defaults.PedestalHeight, "stepped pedestal/altar `height` in meters (>= 0)")
	fs.Float64Var(&pyramidionRatio, "pyramidion-ratio", defaults.PyramidionRatio, "capstone pyramidion height `ratio` of total height (0.05..0.40)")
	fs.IntVar(&runeBands, "rune-bands", defaults.RuneBands, "number of carved rune or relief `bands` along the shaft (0..16)")
	fs.Float64Var(&damage, "damage", defaults.Damage, "weathering and fracture `damage` factor (0..1)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for weathering, rubble, and glyph variation")
	fs.StringVar(&stoneColor, "stone-color", "", "main shaft stone/obsidian `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&capColor, "cap-color", "", "pyramidion/metal trim `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&glowColor, "glow-color", "", "emissive rune/energy conduit `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&pedestalColor, "pedestal-color", "", "stepped pedestal/altar base `color` in #RRGGBB hex (default: style palette)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh obelisk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh obelisk needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "egyptian", "runic", "scifi", "ruined", "pylon":
		default:
			return clikit.Usagef("-style must be egyptian, runic, scifi, ruined, or pylon, got %q", preset)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(baseWidth) || math.IsInf(baseWidth, 0) || baseWidth <= 0 {
			return clikit.Usagef("-base-width must be finite and > 0, got %v", baseWidth)
		}
		if math.IsNaN(topWidth) || math.IsInf(topWidth, 0) || topWidth <= 0 {
			return clikit.Usagef("-top-width must be finite and > 0, got %v", topWidth)
		}
		if topWidth > baseWidth {
			return clikit.Usagef("-top-width (%v) must be <= -base-width (%v)", topWidth, baseWidth)
		}
		if math.IsNaN(pedestalHeight) || math.IsInf(pedestalHeight, 0) || pedestalHeight < 0 || pedestalHeight >= height*0.65 {
			return clikit.Usagef("-pedestal-height must be in [0, %.2f), got %v", height*0.65, pedestalHeight)
		}
		if math.IsNaN(pyramidionRatio) || math.IsInf(pyramidionRatio, 0) || pyramidionRatio < 0.05 || pyramidionRatio > 0.40 {
			return clikit.Usagef("-pyramidion-ratio must be in [0.05, 0.40], got %v", pyramidionRatio)
		}
		if runeBands < 0 || runeBands > 16 {
			return clikit.Usagef("-rune-bands must be in [0, 16], got %d", runeBands)
		}
		if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < 0 || damage > 1 {
			return clikit.Usagef("-damage must be in [0, 1], got %v", damage)
		}

		opts := authormeshobservatory.MeshObeliskOptions{
			Preset:          preset,
			Height:          height,
			BaseWidth:       baseWidth,
			TopWidth:        topWidth,
			PedestalHeight:  pedestalHeight,
			PyramidionRatio: pyramidionRatio,
			RuneBands:       runeBands,
			Damage:          damage,
			Seed:            seed,
			StoneColor:      stoneColor,
			CapColor:        capColor,
			GlowColor:       glowColor,
			PedestalColor:   pedestalColor,
		}

		rep, err := authormeshobservatory.WriteMeshObeliskGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := moblResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshobelisk"},
			MeshObeliskReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, height=%.2f, runeBands=%d, damage=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Height, rep.RuneBands, rep.Damage, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
