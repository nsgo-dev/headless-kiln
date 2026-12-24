package texpa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexpatternCommand = &clikit.Command{
	Name:    "texpattern",
	Summary: "Generate 2D-seamless procedural geometric pattern and tile mask textures with optional heightmap output",
	Define:  tpatDefine,
}

type tpatResult struct {
	clikit.Result
	mediatexpixelscale.TexPatternReport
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

	fs.StringVar(&typeStr, "type", string(mediatexpixelscale.DefaultTexPatternType), "geometric pattern `type` ("+strings.Join(mediatexpixelscale.ListTexPatternTypes(), ", ")+")")
	fs.IntVar(&width, "width", mediatexpixelscale.DefaultTexPatternWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexpixelscale.MinTexPatternDim, mediatexpixelscale.MaxTexPatternDim))
	fs.IntVar(&height, "height", mediatexpixelscale.DefaultTexPatternHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexpixelscale.MinTexPatternDim, mediatexpixelscale.MaxTexPatternDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexpixelscale.MinTexPatternDim, mediatexpixelscale.MaxTexPatternDim)
	fs.IntVar(&scale, "scale", mediatexpixelscale.DefaultTexPatternScale, fmt.Sprintf("integer periodic repeat `count` (%d..%d)", mediatexpixelscale.MinTexPatternScale, mediatexpixelscale.MaxTexPatternScale))
	fs.Float64Var(&grout, "grout", mediatexpixelscale.DefaultTexPatternGrout, fmt.Sprintf("mortar or border thickness `fraction` (%g..%g)", mediatexpixelscale.MinTexPatternGrout, mediatexpixelscale.MaxTexPatternGrout))
	fs.StringVar(&colorA, "color1", mediatexpixelscale.DefaultTexPatternColorA, "primary tile `#RRGGBB` hex color")
	fs.StringVar(&colorB, "color2", mediatexpixelscale.DefaultTexPatternColorB, "secondary alternating tile `#RRGGBB` hex color")
	fs.StringVar(&groutColor, "grout-color", mediatexpixelscale.DefaultTexPatternGroutColor, "grout or background `#RRGGBB` hex color")
	fs.Float64Var(&variation, "variation", mediatexpixelscale.DefaultTexPatternVariation, fmt.Sprintf("per-tile tonal variation `amount` (%g..%g)", mediatexpixelscale.MinTexPatternVariation, mediatexpixelscale.MaxTexPatternVariation))
	fs.Int64Var(&seed, "seed", mediatexpixelscale.DefaultTexPatternSeed, "deterministic `seed` for per-tile tonal variation")
	fs.StringVar(&out, "o", "", "output pattern PNG `file` (required)")
	fs.StringVar(&heightOut, "height-out", "", "optional grayscale heightmap PNG `file` for bump or normal baking")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex pattern takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex pattern requires -o <output.png>")
		}
		patType, err := mediatexpixelscale.ParseTexPatternType(typeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		if err := tpatCheckIntRange("width", width, mediatexpixelscale.MinTexPatternDim, mediatexpixelscale.MaxTexPatternDim); err != nil {
			return err
		}
		if err := tpatCheckIntRange("height", height, mediatexpixelscale.MinTexPatternDim, mediatexpixelscale.MaxTexPatternDim); err != nil {
			return err
		}
		if err := tpatCheckIntRange("scale", scale, mediatexpixelscale.MinTexPatternScale, mediatexpixelscale.MaxTexPatternScale); err != nil {
			return err
		}
		if err := tpatCheckFloatRange("grout", grout, mediatexpixelscale.MinTexPatternGrout, mediatexpixelscale.MaxTexPatternGrout); err != nil {
			return err
		}
		if err := tpatCheckFloatRange("variation", variation, mediatexpixelscale.MinTexPatternVariation, mediatexpixelscale.MaxTexPatternVariation); err != nil {
			return err
		}

		opts := mediatexpixelscale.TexPatternOptions{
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

		report, err := mediatexpixelscale.GenerateTexPatternFile(out, heightOut, opts)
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
