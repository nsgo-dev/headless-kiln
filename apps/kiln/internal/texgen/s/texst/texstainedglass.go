package texst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexstainedglassCommand = &clikit.Command{
	Name:    "texstainedglass",
	Summary: "Synthesize procedural Gothic rose window, lancet, diamond quarry, Voronoi mosaic, and arcane stained-glass PBR textures",
	Define:  tsglDefine,
}

type tsglResult struct {
	clikit.Result
	media.TexStainedGlassReport
}

func tsglDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		patternStr   string
		modeStr      string
		paletteStr   string
		petals       int
		scale        int
		lead         float64
		leadColor    string
		seed         int64
		out          string
		outEmissive  string
		outRoughness string
		outMask      string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexStainedGlassWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexStainedGlassDim, media.MaxTexStainedGlassDim))
	fs.IntVar(&height, "height", media.DefaultTexStainedGlassHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexStainedGlassDim, media.MaxTexStainedGlassDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexStainedGlassPattern), "stained-glass layout `pattern` ("+strings.Join(media.ListTexStainedGlassPatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexStainedGlassMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexStainedGlassModes(), ", ")+")")
	fs.StringVar(&paletteStr, "palette", string(media.DefaultTexStainedGlassPalette), "jewel-tone glass color `palette` ("+strings.Join(media.ListTexStainedGlassPalettes(), ", ")+")")
	fs.IntVar(&petals, "petals", media.DefaultTexStainedGlassPetals, fmt.Sprintf("radial symmetry `petals` for rose and arcane (%d..%d)", media.MinTexStainedGlassPetals, media.MaxTexStainedGlassPetals))
	fs.IntVar(&scale, "scale", media.DefaultTexStainedGlassScale, fmt.Sprintf("cell grid density `scale` for diamond and mosaic (%d..%d)", media.MinTexStainedGlassScale, media.MaxTexStainedGlassScale))
	fs.Float64Var(&lead, "lead", media.DefaultTexStainedGlassLead, fmt.Sprintf("lead came line `thickness` (%g..%g)", media.MinTexStainedGlassLead, media.MaxTexStainedGlassLead))
	fs.StringVar(&leadColor, "lead-color", media.DefaultTexStainedGlassLeadColor, "hex RGB `color` for lead cames (e.g. #1c1e22)")
	fs.Int64Var(&seed, "seed", media.DefaultTexStainedGlassSeed, "deterministic integer `seed` for pane colors and glass mottle")
	fs.StringVar(&out, "o", "", "output stained-glass PNG `file` (required)")
	fs.StringVar(&outEmissive, "out-emissive", "", "optional companion backlit emissive PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion glass-vs-lead opacity mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texstainedglass takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texstainedglass requires -o <output.png>")
		}

		pattern, err := media.ParseTexStainedGlassPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := media.ParseTexStainedGlassMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		palette, err := media.ParseTexStainedGlassPalette(paletteStr)
		if err != nil {
			return clikit.Usagef("-palette: %v", err)
		}
		if err := tsglCheckIntRange("width", width, media.MinTexStainedGlassDim, media.MaxTexStainedGlassDim); err != nil {
			return err
		}
		if err := tsglCheckIntRange("height", height, media.MinTexStainedGlassDim, media.MaxTexStainedGlassDim); err != nil {
			return err
		}
		if err := tsglCheckIntRange("petals", petals, media.MinTexStainedGlassPetals, media.MaxTexStainedGlassPetals); err != nil {
			return err
		}
		if err := tsglCheckIntRange("scale", scale, media.MinTexStainedGlassScale, media.MaxTexStainedGlassScale); err != nil {
			return err
		}
		if err := tsglCheckFloatRange("lead", lead, media.MinTexStainedGlassLead, media.MaxTexStainedGlassLead); err != nil {
			return err
		}
		if strings.TrimSpace(leadColor) == "" {
			return clikit.Usagef("-lead-color must be a hex RGB color like #1c1e22")
		}

		opts := media.TexStainedGlassOptions{
			Width:        width,
			Height:       height,
			Pattern:      pattern,
			Mode:         mode,
			Palette:      palette,
			Petals:       petals,
			Scale:        scale,
			Lead:         lead,
			LeadColor:    leadColor,
			Seed:         seed,
			OutEmissive:  outEmissive,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := media.GenerateTexStainedGlassFile(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "invalid lead color") {
				return clikit.Usagef("-lead-color: %v", err)
			}
			return err
		}

		doc := tsglResult{
			Result:                clikit.Result{Version: clikit.JSONVersion, Command: "texstainedglass"},
			TexStainedGlassReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, mode=%s, palette=%s, glass=%.4f, luma=%.4f, contrast=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Mode, report.Palette,
				report.GlassFraction, report.MeanLuminance, report.ContrastStdDev)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsglCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsglCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
