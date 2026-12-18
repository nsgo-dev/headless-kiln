package texa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexasphaltCommand = &clikit.Command{
	Name:    "texasphalt",
	Summary: "Synthesize seamless procedural urban asphalt, cracked tarmac, highway, dashed, crosswalk, and wet puddle PBR maps",
	Define:  taspDefine,
}

type taspResult struct {
	clikit.Result
	media.TexAsphaltReport
}

func taspDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		width        int
		height       int
		styleStr     string
		modeStr      string
		cracks       float64
		puddles      float64
		wear         float64
		baseColor    string
		paintColor   string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary asphalt PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale paint-marking and puddle mask PNG `file`")
	fs.IntVar(&width, "width", media.DefaultTexAsphaltWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexAsphaltDim, media.MaxTexAsphaltDim))
	fs.IntVar(&height, "height", media.DefaultTexAsphaltHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexAsphaltDim, media.MaxTexAsphaltDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexAsphaltStyle), "road surface `style` ("+strings.Join(media.ListTexAsphaltStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexAsphaltMode), "primary output `mode` ("+strings.Join(media.ListTexAsphaltModes(), ", ")+")")
	fs.Float64Var(&cracks, "cracks", media.DefaultTexAsphaltCracks, fmt.Sprintf("Voronoi fissure road crack `density` (%g..%g)", media.MinTexAsphaltCracks, media.MaxTexAsphaltCracks))
	fs.Float64Var(&puddles, "puddles", media.DefaultTexAsphaltPuddles, fmt.Sprintf("rain puddle wet `coverage` (%g..%g)", media.MinTexAsphaltPuddles, media.MaxTexAsphaltPuddles))
	fs.Float64Var(&wear, "wear", media.DefaultTexAsphaltWear, fmt.Sprintf("paint chipping and tire-track wear `intensity` (%g..%g)", media.MinTexAsphaltWear, media.MaxTexAsphaltWear))
	fs.StringVar(&baseColor, "base-color", media.DefaultTexAsphaltBaseColor, "base asphalt `#RRGGBB` hex color")
	fs.StringVar(&paintColor, "paint-color", media.DefaultTexAsphaltPaintColor, "road marking paint `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexAsphaltSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texasphalt takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texasphalt requires -o <output.png>")
		}

		style, err := media.ParseTexAsphaltStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := media.ParseTexAsphaltMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := taspCheckIntRange("width", width, media.MinTexAsphaltDim, media.MaxTexAsphaltDim); err != nil {
			return err
		}
		if err := taspCheckIntRange("height", height, media.MinTexAsphaltDim, media.MaxTexAsphaltDim); err != nil {
			return err
		}
		if err := taspCheckFloatRange("cracks", cracks, media.MinTexAsphaltCracks, media.MaxTexAsphaltCracks); err != nil {
			return err
		}
		if err := taspCheckFloatRange("puddles", puddles, media.MinTexAsphaltPuddles, media.MaxTexAsphaltPuddles); err != nil {
			return err
		}
		if err := taspCheckFloatRange("wear", wear, media.MinTexAsphaltWear, media.MaxTexAsphaltWear); err != nil {
			return err
		}

		opts := media.TexAsphaltOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Cracks:       cracks,
			Puddles:      puddles,
			Wear:         wear,
			BaseColor:    baseColor,
			PaintColor:   paintColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := media.GenerateTexAsphaltFile(out, opts)
		if err != nil {
			return err
		}

		doc := taspResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texasphalt"},
			TexAsphaltReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, cracks=%.2f, puddles=%.2f, rough=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Cracks, report.Puddles, report.MeanRoughness, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func taspCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func taspCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
