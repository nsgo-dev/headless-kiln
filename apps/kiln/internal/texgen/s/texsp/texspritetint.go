package texsp

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexspritetintCommand = &clikit.Command{
	Name:    "texspritetint",
	Summary: "Generate hit-flash, status-effect and silhouette sprite variants while preserving alpha",
	Define:  tsptDefine,
}

type tsptResult struct {
	clikit.Result
	mediatexthatch.TexSpriteTintReport
}

func tsptDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexthatch.DefaultTexSpriteTintOptions()
	var (
		inPath     string
		outPath    string
		preset     string
		blend      string
		colorHex   string
		strength   float64
		alphaScale float64
		asJSON     bool
	)

	fs.StringVar(&inPath, "in", "", "input transparent PNG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output PNG `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "status-effect `preset`: custom, hit-flash, poison, frozen, burn, petrified, ghost, gold, shadow, or silhouette")
	fs.StringVar(&blend, "blend", defaults.Blend, "blend `mode`: tint, flash, multiply, screen, or silhouette")
	fs.StringVar(&colorHex, "color", defaults.Color, "RGB hex `color` (#RRGGBB); overrides preset color when passed")
	fs.Float64Var(&strength, "strength", defaults.Strength, "effect blend `strength` in `[0..1]`")
	fs.Float64Var(&alphaScale, "alpha-scale", defaults.AlphaScale, "output alpha `multiplier` in `[0..1]` for ghost/fading variants")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texspritetint takes flags only, got %d positional arguments", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texspritetint needs -in <input.png>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texspritetint needs -out <output.png>")
		}

		normPreset := strings.ToLower(strings.TrimSpace(preset))
		if normPreset == "" {
			normPreset = "custom"
		}
		switch normPreset {
		case "custom", "hit-flash", "poison", "frozen", "burn", "petrified", "ghost", "gold", "shadow", "silhouette":
		default:
			return clikit.Usagef("-preset must be custom, hit-flash, poison, frozen, burn, petrified, ghost, gold, shadow, or silhouette, got %q", preset)
		}

		normBlend := strings.ToLower(strings.TrimSpace(blend))
		switch normBlend {
		case "tint", "flash", "multiply", "screen", "silhouette":
		default:
			return clikit.Usagef("-blend must be tint, flash, multiply, screen, or silhouette, got %q", blend)
		}

		trimmedColor := strings.TrimSpace(colorHex)
		if !tsptIsHexRGB(trimmedColor) {
			return clikit.Usagef("-color must be #RRGGBB, got %q", colorHex)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
			return clikit.Usagef("-strength must be between 0 and 1, got %v", strength)
		}
		if math.IsNaN(alphaScale) || math.IsInf(alphaScale, 0) || alphaScale < 0 || alphaScale > 1 {
			return clikit.Usagef("-alpha-scale must be between 0 and 1, got %v", alphaScale)
		}

		var blendSet, colorSet, strengthSet, alphaScaleSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "blend":
				blendSet = true
			case "color":
				colorSet = true
			case "strength":
				strengthSet = true
			case "alpha-scale":
				alphaScaleSet = true
			}
		})

		opts := mediatexthatch.TexSpriteTintOptions{
			Preset: normPreset,
		}
		if normPreset == "custom" {
			opts.Blend = normBlend
			opts.Color = trimmedColor
			opts.Strength = strength
			opts.StrengthSet = true
			opts.AlphaScale = alphaScale
			opts.AlphaScaleSet = true
		} else {
			if blendSet {
				opts.Blend = normBlend
			}
			if colorSet {
				opts.Color = trimmedColor
			}
			if strengthSet {
				opts.Strength = strength
				opts.StrengthSet = true
			}
			if alphaScaleSet {
				opts.AlphaScale = alphaScale
				opts.AlphaScaleSet = true
			}
		}

		report, err := mediatexthatch.TexSpriteTintFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tsptResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "texspritetint"},
			TexSpriteTintReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, blend=%s, color=%s, strength=%.2f, alphaScale=%.2f, opaquePixels=%d)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Blend, report.Color,
				report.Strength, report.AlphaScale, report.OpaquePixels)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsptIsHexRGB(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}
