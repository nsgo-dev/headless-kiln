package texme

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmetalgridCommand = &clikit.Command{
	Name:    "texmetalgrid",
	Summary: "Synthesize a seamless tileable metal grid with see-through holes, alpha-cut with -transparent or as a cutout mask with -out-mask, and bars as thick as -thickness says: chain-link fence, perforated steel, expanded diamond mesh, industrial bar grating or hex grille",
	Define:  tmgrDefine,
}

type tmgrResult struct {
	clikit.Result
	mediatexnormal2height.TexMetalGridReport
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
	fs.IntVar(&width, "width", mediatexnormal2height.DefaultTexMetalGridWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexnormal2height.MinTexMetalGridDim, mediatexnormal2height.MaxTexMetalGridDim))
	fs.IntVar(&height, "height", mediatexnormal2height.DefaultTexMetalGridHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexnormal2height.MinTexMetalGridDim, mediatexnormal2height.MaxTexMetalGridDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexnormal2height.MinTexMetalGridDim, mediatexnormal2height.MaxTexMetalGridDim)
	fs.StringVar(&styleStr, "style", string(mediatexnormal2height.DefaultTexMetalGridStyle), "metal grid `style` ("+strings.Join(mediatexnormal2height.ListTexMetalGridStyles(), ", ")+"); for opaque sheets with normal, roughness and ao maps too, use kiln gen tex chainlink or kiln gen tex perforatedmetal")
	fs.StringVar(&modeStr, "mode", string(mediatexnormal2height.DefaultTexMetalGridMode), "primary output `mode` ("+strings.Join(mediatexnormal2height.ListTexMetalGridModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexnormal2height.DefaultTexMetalGridScale, fmt.Sprintf("periodic cell repeat `frequency` (%d..%d)", mediatexnormal2height.MinTexMetalGridScale, mediatexnormal2height.MaxTexMetalGridScale))
	fs.Float64Var(&thickness, "thickness", mediatexnormal2height.DefaultTexMetalGridThickness, fmt.Sprintf("wire or bar thickness `ratio` (%g..%g)", mediatexnormal2height.MinTexMetalGridThickness, mediatexnormal2height.MaxTexMetalGridThickness))
	fs.BoolVar(&transparent, "transparent", mediatexnormal2height.DefaultTexMetalGridTransparent, "emit transparent alpha (A=0) in open holes for alpha-cutout fences and catwalks")
	fs.Float64Var(&rust, "rust", mediatexnormal2height.DefaultTexMetalGridRust, fmt.Sprintf("rust weathering `amount` on steel strands (%g..%g)", mediatexnormal2height.MinTexMetalGridRust, mediatexnormal2height.MaxTexMetalGridRust))
	fs.StringVar(&metalColor, "metal-color", mediatexnormal2height.DefaultTexMetalGridMetalColor, "base steel `#RRGGBB` hex color")
	fs.StringVar(&rustColor, "rust-color", mediatexnormal2height.DefaultTexMetalGridRustColor, "rust weathering `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediatexnormal2height.DefaultTexMetalGridSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex metalgrid takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex metalgrid requires -o <output.png>")
		}

		style, err := mediatexnormal2height.ParseTexMetalGridStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := mediatexnormal2height.ParseTexMetalGridMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tmgrCheckIntRange("width", width, mediatexnormal2height.MinTexMetalGridDim, mediatexnormal2height.MaxTexMetalGridDim); err != nil {
			return err
		}
		if err := tmgrCheckIntRange("height", height, mediatexnormal2height.MinTexMetalGridDim, mediatexnormal2height.MaxTexMetalGridDim); err != nil {
			return err
		}
		if err := tmgrCheckIntRange("scale", scale, mediatexnormal2height.MinTexMetalGridScale, mediatexnormal2height.MaxTexMetalGridScale); err != nil {
			return err
		}
		if err := tmgrCheckFloatRange("thickness", thickness, mediatexnormal2height.MinTexMetalGridThickness, mediatexnormal2height.MaxTexMetalGridThickness); err != nil {
			return err
		}
		if err := tmgrCheckFloatRange("rust", rust, mediatexnormal2height.MinTexMetalGridRust, mediatexnormal2height.MaxTexMetalGridRust); err != nil {
			return err
		}

		opts := mediatexnormal2height.TexMetalGridOptions{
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

		report, err := mediatexnormal2height.GenerateTexMetalGridFile(out, opts)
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
