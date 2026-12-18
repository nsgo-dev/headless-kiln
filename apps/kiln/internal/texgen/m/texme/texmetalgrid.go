package texme

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexmetalgridCommand = &clikit.Command{
	Name:    "texmetalgrid",
	Summary: "Synthesize seamless procedural chain-link fence, perforated steel, expanded diamond mesh, industrial bar grating, and hex grille PBR maps",
	Define:  tmgrDefine,
}

type tmgrResult struct {
	clikit.Result
	media.TexMetalGridReport
}

func tmgrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		width        int
		height       int
		styleStr     string
		modeStr      string
		scale        int
		thickness    float64
		transparent  bool
		rust         float64
		metalColor   string
		rustColor    string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary metal grid PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale cutout opacity mask PNG `file`")
	fs.IntVar(&width, "width", media.DefaultTexMetalGridWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexMetalGridDim, media.MaxTexMetalGridDim))
	fs.IntVar(&height, "height", media.DefaultTexMetalGridHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexMetalGridDim, media.MaxTexMetalGridDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexMetalGridStyle), "metal grid `style` ("+strings.Join(media.ListTexMetalGridStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexMetalGridMode), "primary output `mode` ("+strings.Join(media.ListTexMetalGridModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexMetalGridScale, fmt.Sprintf("periodic cell repeat `frequency` (%d..%d)", media.MinTexMetalGridScale, media.MaxTexMetalGridScale))
	fs.Float64Var(&thickness, "thickness", media.DefaultTexMetalGridThickness, fmt.Sprintf("wire or bar thickness `ratio` (%g..%g)", media.MinTexMetalGridThickness, media.MaxTexMetalGridThickness))
	fs.BoolVar(&transparent, "transparent", media.DefaultTexMetalGridTransparent, "emit transparent alpha (A=0) in open holes for alpha-cutout fences and catwalks")
	fs.Float64Var(&rust, "rust", media.DefaultTexMetalGridRust, fmt.Sprintf("rust weathering `amount` on steel strands (%g..%g)", media.MinTexMetalGridRust, media.MaxTexMetalGridRust))
	fs.StringVar(&metalColor, "metal-color", media.DefaultTexMetalGridMetalColor, "base steel `#RRGGBB` hex color")
	fs.StringVar(&rustColor, "rust-color", media.DefaultTexMetalGridRustColor, "rust weathering `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexMetalGridSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texmetalgrid takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texmetalgrid requires -o <output.png>")
		}

		style, err := media.ParseTexMetalGridStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := media.ParseTexMetalGridMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tmgrCheckIntRange("width", width, media.MinTexMetalGridDim, media.MaxTexMetalGridDim); err != nil {
			return err
		}
		if err := tmgrCheckIntRange("height", height, media.MinTexMetalGridDim, media.MaxTexMetalGridDim); err != nil {
			return err
		}
		if err := tmgrCheckIntRange("scale", scale, media.MinTexMetalGridScale, media.MaxTexMetalGridScale); err != nil {
			return err
		}
		if err := tmgrCheckFloatRange("thickness", thickness, media.MinTexMetalGridThickness, media.MaxTexMetalGridThickness); err != nil {
			return err
		}
		if err := tmgrCheckFloatRange("rust", rust, media.MinTexMetalGridRust, media.MaxTexMetalGridRust); err != nil {
			return err
		}

		opts := media.TexMetalGridOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Scale:        scale,
			Thickness:    thickness,
			Transparent:  transparent,
			Rust:         rust,
			MetalColor:   metalColor,
			RustColor:    rustColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := media.GenerateTexMetalGridFile(out, opts)
		if err != nil {
			return err
		}

		doc := tmgrResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texmetalgrid"},
			TexMetalGridReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, scale=%d, open=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Scale, report.OpenFraction, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmgrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmgrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
