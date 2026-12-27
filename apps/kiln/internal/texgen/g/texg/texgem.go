package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgemCommand = &clikit.Command{
	Name:    "texgem",
	Summary: "Synthesize one seamless tileable colour texture of faceted crystal gems, a geode quartz cluster, iridescent opal or glowing mana crystal, or its height map with -heightmap",
	Define:  tgemDefine,
}

type tgemResult struct {
	clikit.Result
	mediatexheight2normal.TexGemReport
}

func tgemDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		sparkle   float64
		edgeGlow  float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediatexheight2normal.DefaultTexGemWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexheight2normal.MinTexGemDim, mediatexheight2normal.MaxTexGemDim))
	fs.IntVar(&height, "height", mediatexheight2normal.DefaultTexGemHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexheight2normal.MinTexGemDim, mediatexheight2normal.MaxTexGemDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexheight2normal.MinTexGemDim, mediatexheight2normal.MaxTexGemDim)
	fs.StringVar(&modeStr, "mode", string(mediatexheight2normal.DefaultTexGemMode), "crystal synthesis `mode` ("+strings.Join(mediatexheight2normal.ListTexGemModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexheight2normal.DefaultTexGemPreset), "gemstone palette `finish` ("+strings.Join(mediatexheight2normal.ListTexGemPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexheight2normal.DefaultTexGemScale, fmt.Sprintf("integer periodic crystal facet `frequency` for seamless tiling (%d..%d)", mediatexheight2normal.MinTexGemScale, mediatexheight2normal.MaxTexGemScale))
	fs.Float64Var(&sparkle, "sparkle", mediatexheight2normal.DefaultTexGemSparkle, fmt.Sprintf("specular facet highlight glint `intensity` (%g..%g)", mediatexheight2normal.MinTexGemSparkle, mediatexheight2normal.MaxTexGemSparkle))
	fs.Float64Var(&edgeGlow, "edge-glow", mediatexheight2normal.DefaultTexGemEdgeGlow, fmt.Sprintf("bright crystal ridge and bevel edge `accent` (%g..%g)", mediatexheight2normal.MinTexGemEdgeGlow, mediatexheight2normal.MaxTexGemEdgeGlow))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of albedo RGB")
	fs.Int64Var(&seed, "seed", mediatexheight2normal.DefaultTexGemSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output crystal gem texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex gem takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex gem requires -o <output.png>")
		}

		mode, err := mediatexheight2normal.ParseTexGemMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexheight2normal.ParseTexGemPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tgemCheckIntRange("width", width, mediatexheight2normal.MinTexGemDim, mediatexheight2normal.MaxTexGemDim); err != nil {
			return err
		}
		if err := tgemCheckIntRange("height", height, mediatexheight2normal.MinTexGemDim, mediatexheight2normal.MaxTexGemDim); err != nil {
			return err
		}
		if err := tgemCheckIntRange("scale", scale, mediatexheight2normal.MinTexGemScale, mediatexheight2normal.MaxTexGemScale); err != nil {
			return err
		}
		if err := tgemCheckFloatRange("sparkle", sparkle, mediatexheight2normal.MinTexGemSparkle, mediatexheight2normal.MaxTexGemSparkle); err != nil {
			return err
		}
		if err := tgemCheckFloatRange("edge-glow", edgeGlow, mediatexheight2normal.MinTexGemEdgeGlow, mediatexheight2normal.MaxTexGemEdgeGlow); err != nil {
			return err
		}

		opts := mediatexheight2normal.TexGemOptions{
			Width:       width,
			Height:      height,
			Mode:        mode,
			Preset:      preset,
			Scale:       scale,
			Sparkle:     sparkle,
			SparkleSet:  true,
			EdgeGlow:    edgeGlow,
			EdgeGlowSet: true,
			HeightMap:   heightMap,
			Seed:        seed,
		}

		report, err := mediatexheight2normal.GenerateTexGemFile(out, opts)
		if err != nil {
			return err
		}

		doc := tgemResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texgem"},
			TexGemReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, sparkle=%.2f, edgeGlow=%.2f, heightmap=%t, meanLum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.Sparkle, report.EdgeGlow, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgemCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tgemCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
