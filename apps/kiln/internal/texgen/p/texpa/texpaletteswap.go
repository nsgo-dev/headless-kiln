package texpa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexpaletteswapCommand = &clikit.Command{
	Name:    "texpaletteswap",
	Summary: "Swap sprite or texture color palettes using explicit pairs, nearest-palette remapping, or luminance-preserving recoloring",
	Define:  tpswDefine,
}

type tpswResult struct {
	clikit.Result
	mediatexpixelscale.TexPaletteSwapReport
}

func tpswDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexpixelscale.DefaultTexPaletteSwapOptions()
	var (
		inPath      string
		outPath     string
		mapSpec     string
		fromPalette string
		toPalette   string
		mode        string
		tolerance   float64
		softness    float64
		strength    float64
		asJSON      bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&mapSpec, "map", "", "comma-separated `src=dst` hex color pairs (e.g. #ff0000=#0066ff,#880000=#002288)")
	fs.StringVar(&fromPalette, "from-palette", "", "comma-separated source `#RRGGBB` hex colors (paired with -to-palette)")
	fs.StringVar(&toPalette, "to-palette", "", "comma-separated target `#RRGGBB` hex colors (paired with -from-palette)")
	fs.StringVar(&mode, "mode", defaults.Mode, "swap `mode`: exact, nearest, or preserve-luma")
	fs.Float64Var(&tolerance, "tolerance", defaults.Tolerance, "Euclidean RGB match `tolerance` in [0..1.74] for exact and preserve-luma modes")
	fs.Float64Var(&softness, "softness", defaults.Softness, "smooth edge feather `width` in [0..1] around tolerance")
	fs.Float64Var(&strength, "strength", defaults.Strength, "blend `weight` in [0..1] between original and swapped color")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texpaletteswap takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texpaletteswap requires -in <input-image>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texpaletteswap requires -out <output.png>")
		}

		normMode, err := mediatexpixelscale.ParseTexPaletteSwapMode(mode)
		if err != nil {
			return clikit.Usagef("-mode must be %q, %q, or %q, got %q",
				mediatexpixelscale.TexPaletteSwapModeExact, mediatexpixelscale.TexPaletteSwapModeNearest, mediatexpixelscale.TexPaletteSwapModePreserveLuma, mode)
		}
		if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance < 0 || tolerance > mediatexpixelscale.TexPaletteSwapMaxTolerance {
			return clikit.Usagef("-tolerance must be in [0, %.2f], got %v", mediatexpixelscale.TexPaletteSwapMaxTolerance, tolerance)
		}
		if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < 0 || softness > 1.0 {
			return clikit.Usagef("-softness must be in [0, 1], got %v", softness)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1.0 {
			return clikit.Usagef("-strength must be in [0, 1], got %v", strength)
		}

		hasMap := strings.TrimSpace(mapSpec) != ""
		hasFrom := strings.TrimSpace(fromPalette) != ""
		hasTo := strings.TrimSpace(toPalette) != ""
		if hasMap && (hasFrom || hasTo) {
			return clikit.Usagef("specify either -map or -from-palette/-to-palette, not both")
		}
		if !hasMap && !hasFrom && !hasTo {
			return clikit.Usagef("texpaletteswap requires -map or both -from-palette and -to-palette")
		}
		if !hasMap && (!hasFrom || !hasTo) {
			return clikit.Usagef("-from-palette and -to-palette must both be specified")
		}

		opts := mediatexpixelscale.DefaultTexPaletteSwapOptions()
		opts.Mode = normMode
		opts.Tolerance = tolerance
		opts.Softness = softness
		opts.Strength = strength

		if hasMap {
			pairs, err := mediatexpixelscale.ParseTexPaletteSwapMap(mapSpec)
			if err != nil {
				return clikit.Usagef("-map: %v", err)
			}
			opts.Pairs = pairs
		} else {
			fromList, err := mediatexpixelscale.ParseTexPaletteSwapPalette(fromPalette)
			if err != nil {
				return clikit.Usagef("-from-palette: %v", err)
			}
			toList, err := mediatexpixelscale.ParseTexPaletteSwapPalette(toPalette)
			if err != nil {
				return clikit.Usagef("-to-palette: %v", err)
			}
			if len(fromList) != len(toList) {
				return clikit.Usagef("-from-palette length (%d) must match -to-palette length (%d)", len(fromList), len(toList))
			}
			opts.FromPalette = fromList
			opts.ToPalette = toList
		}

		report, err := mediatexpixelscale.TexPaletteSwapFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tpswResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "texpaletteswap"},
			TexPaletteSwapReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, pairs=%d, swapped=%d/%d, fraction=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.PairCount,
				report.SwappedPixels, report.TotalPixels, report.SwappedFraction)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
