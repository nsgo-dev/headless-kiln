package texst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexstainedglassCommand = &clikit.Command{
	Name:    "texstainedglass",
	Summary: "Synthesize procedural leaded stained glass: a Gothic rose window, lancets, diamond quarries, a Voronoi mosaic or an arcane window as one PNG and optional emissive, roughness and mask maps, or cathedral quarries and an Art Nouveau Tiffany mosaic as five PBR maps",
	Define:  tsglDefine,
	Out:     clikit.OutByStyle,
}

type tsglResult struct {
	clikit.Result
	mediatexthatch.TexStainedGlassReport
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

	fs.IntVar(&width, "width", mediatexthatch.DefaultTexStainedGlassWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexthatch.MinTexStainedGlassDim, mediatexthatch.MaxTexStainedGlassDim))
	fs.IntVar(&height, "height", mediatexthatch.DefaultTexStainedGlassHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexthatch.MinTexStainedGlassDim, mediatexthatch.MaxTexStainedGlassDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexthatch.MinTexStainedGlassDim, mediatexthatch.MaxTexStainedGlassDim)
	fs.StringVar(&patternStr, "pattern", string(mediatexthatch.DefaultTexStainedGlassPattern), "stained-glass layout `pattern` ("+strings.Join(mediatexthatch.ListTexStainedGlassPatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexthatch.DefaultTexStainedGlassMode), "primary output PBR channel `mode` ("+strings.Join(mediatexthatch.ListTexStainedGlassModes(), ", ")+")")
	fs.StringVar(&paletteStr, "palette", string(mediatexthatch.DefaultTexStainedGlassPalette), "jewel-tone glass color `palette` ("+strings.Join(mediatexthatch.ListTexStainedGlassPalettes(), ", ")+")")
	fs.IntVar(&petals, "petals", mediatexthatch.DefaultTexStainedGlassPetals, fmt.Sprintf("radial symmetry `petals` for rose and arcane (%d..%d)", mediatexthatch.MinTexStainedGlassPetals, mediatexthatch.MaxTexStainedGlassPetals))
	fs.IntVar(&scale, "scale", mediatexthatch.DefaultTexStainedGlassScale, fmt.Sprintf("cell grid density `scale` for diamond and mosaic (%d..%d)", mediatexthatch.MinTexStainedGlassScale, mediatexthatch.MaxTexStainedGlassScale))
	fs.Float64Var(&lead, "lead", mediatexthatch.DefaultTexStainedGlassLead, fmt.Sprintf("lead came line `thickness` (%g..%g)", mediatexthatch.MinTexStainedGlassLead, mediatexthatch.MaxTexStainedGlassLead))
	fs.StringVar(&leadColor, "lead-color", mediatexthatch.DefaultTexStainedGlassLeadColor, "hex RGB `color` for lead cames (e.g. #1c1e22)")
	fs.Int64Var(&seed, "seed", mediatexthatch.DefaultTexStainedGlassSeed, "deterministic integer `seed` for pane colors and glass mottle")
	fs.StringVar(&out, "o", "", "output stained-glass PNG `file`; with -pattern "+strings.Join(clikit.VariantValues(nil, tmsglLeaded), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outEmissive, "out-emissive", "", "optional companion backlit emissive PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion glass-vs-lead opacity mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "pattern", tmsglLeaded)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := clikit.CheckTextureOut(out, false); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex stainedglass takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex stainedglass requires -o <output.png>")
		}

		pattern, err := mediatexthatch.ParseTexStainedGlassPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexthatch.ListTexStainedGlassPatterns(), tmsglLeaded), ", "), patternStr)
		}
		mode, err := mediatexthatch.ParseTexStainedGlassMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		palette, err := mediatexthatch.ParseTexStainedGlassPalette(paletteStr)
		if err != nil {
			return clikit.Usagef("-palette: %v", err)
		}
		if err := tsglCheckIntRange("width", width, mediatexthatch.MinTexStainedGlassDim, mediatexthatch.MaxTexStainedGlassDim); err != nil {
			return err
		}
		if err := tsglCheckIntRange("height", height, mediatexthatch.MinTexStainedGlassDim, mediatexthatch.MaxTexStainedGlassDim); err != nil {
			return err
		}
		if err := tsglCheckIntRange("petals", petals, mediatexthatch.MinTexStainedGlassPetals, mediatexthatch.MaxTexStainedGlassPetals); err != nil {
			return err
		}
		if err := tsglCheckIntRange("scale", scale, mediatexthatch.MinTexStainedGlassScale, mediatexthatch.MaxTexStainedGlassScale); err != nil {
			return err
		}
		if err := tsglCheckFloatRange("lead", lead, mediatexthatch.MinTexStainedGlassLead, mediatexthatch.MaxTexStainedGlassLead); err != nil {
			return err
		}
		if strings.TrimSpace(leadColor) == "" {
			return clikit.Usagef("-lead-color must be a hex RGB color like #1c1e22")
		}

		opts := mediatexthatch.TexStainedGlassOptions{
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

		report, err := mediatexthatch.GenerateTexStainedGlassFile(out, opts)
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
