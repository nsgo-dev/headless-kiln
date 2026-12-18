package texpa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexpatternCommand = &clikit.Command{
	Name:    "texpattern",
	Summary: "Generate 2D-seamless procedural geometric pattern and tile mask textures with optional heightmap output",
	Define:  tpatDefine,
}

type tpatResult struct {
	clikit.Result
	media.TexPatternReport
}

func tpatDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		typeStr    string
		width      int
		height     int
		scale      int
		grout      float64
		colorA     string
		colorB     string
		groutColor string
		variation  float64
		seed       int64
		out        string
		heightOut  string
		asJSON     bool
	)

	fs.StringVar(&typeStr, "type", string(media.DefaultTexPatternType), "geometric pattern `type` ("+strings.Join(media.ListTexPatternTypes(), ", ")+")")
	fs.IntVar(&width, "width", media.DefaultTexPatternWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexPatternDim, media.MaxTexPatternDim))
	fs.IntVar(&height, "height", media.DefaultTexPatternHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexPatternDim, media.MaxTexPatternDim))
	fs.IntVar(&scale, "scale", media.DefaultTexPatternScale, fmt.Sprintf("integer periodic repeat `count` (%d..%d)", media.MinTexPatternScale, media.MaxTexPatternScale))
	fs.Float64Var(&grout, "grout", media.DefaultTexPatternGrout, fmt.Sprintf("mortar or border thickness `fraction` (%g..%g)", media.MinTexPatternGrout, media.MaxTexPatternGrout))
	fs.StringVar(&colorA, "color-a", media.DefaultTexPatternColorA, "primary tile `#RRGGBB` hex color")
	fs.StringVar(&colorB, "color-b", media.DefaultTexPatternColorB, "secondary alternating tile `#RRGGBB` hex color")
	fs.StringVar(&groutColor, "grout-color", media.DefaultTexPatternGroutColor, "grout or background `#RRGGBB` hex color")
	fs.Float64Var(&variation, "variation", media.DefaultTexPatternVariation, fmt.Sprintf("per-tile tonal variation `amount` (%g..%g)", media.MinTexPatternVariation, media.MaxTexPatternVariation))
	fs.Int64Var(&seed, "seed", media.DefaultTexPatternSeed, "deterministic `seed` for per-tile tonal variation")
	fs.StringVar(&out, "o", "", "output pattern PNG `file` (required)")
	fs.StringVar(&heightOut, "height-out", "", "optional grayscale heightmap PNG `file` for bump or normal baking")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texpattern takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texpattern requires -o <output.png>")
		}
		patType, err := media.ParseTexPatternType(typeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		if err := tpatCheckIntRange("width", width, media.MinTexPatternDim, media.MaxTexPatternDim); err != nil {
			return err
		}
		if err := tpatCheckIntRange("height", height, media.MinTexPatternDim, media.MaxTexPatternDim); err != nil {
			return err
		}
		if err := tpatCheckIntRange("scale", scale, media.MinTexPatternScale, media.MaxTexPatternScale); err != nil {
			return err
		}
		if err := tpatCheckFloatRange("grout", grout, media.MinTexPatternGrout, media.MaxTexPatternGrout); err != nil {
			return err
		}
		if err := tpatCheckFloatRange("variation", variation, media.MinTexPatternVariation, media.MaxTexPatternVariation); err != nil {
			return err
		}

		opts := media.TexPatternOptions{
			Type:       patType,
			Width:      width,
			Height:     height,
			Scale:      scale,
			Grout:      grout,
			ColorA:     colorA,
			ColorB:     colorB,
			GroutColor: groutColor,
			Seed:       seed,
			Variation:  variation,
		}

		report, err := media.GenerateTexPatternFile(out, heightOut, opts)
		if err != nil {
			return err
		}

		doc := tpatResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texpattern"},
			TexPatternReport: report,
		}
		if !asJSON {
			outs := report.Output
			if report.HeightOut != "" {
				outs += ", " + report.HeightOut
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, type=%s, scale=%d, grout=%.2f, seam=%.4f/%.4f)\n",
				outs, report.Width, report.Height, report.Type, report.Scale, report.Grout,
				report.HorizSeamMAE, report.VertSeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tpatCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tpatCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
