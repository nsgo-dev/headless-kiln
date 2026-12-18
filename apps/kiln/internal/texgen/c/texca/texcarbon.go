package texca

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexcarbonCommand = &clikit.Command{
	Name:    "texcarbon",
	Summary: "Synthesize seamless procedural 2x2 twill carbon fiber, plain weave, Kevlar aramid, forged marbled carbon, and hex tech-mesh PBR textures",
	Define:  tcrbDefine,
}

type tcrbResult struct {
	clikit.Result
	media.TexCarbonReport
}

func tcrbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width         int
		height        int
		styleStr      string
		modeStr       string
		scale         int
		clearcoat     float64
		color1        string
		color2        string
		seed          int64
		out           string
		outHeight     string
		outRoughness  string
		outAnisotropy string
		asJSON        bool
	)

	fs.IntVar(&width, "width", media.DefaultTexCarbonWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexCarbonDim, media.MaxTexCarbonDim))
	fs.IntVar(&height, "height", media.DefaultTexCarbonHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexCarbonDim, media.MaxTexCarbonDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexCarbonStyle), "carbon composite `style` ("+strings.Join(media.ListTexCarbonStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexCarbonMode), "primary output PBR `mode` ("+strings.Join(media.ListTexCarbonModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexCarbonScale, fmt.Sprintf("weave or flake repeat `scale` (%d..%d)", media.MinTexCarbonScale, media.MaxTexCarbonScale))
	fs.Float64Var(&clearcoat, "clearcoat", media.DefaultTexCarbonClearcoat, fmt.Sprintf("glossy resin clearcoat `level` (%g..%g)", media.MinTexCarbonClearcoat, media.MaxTexCarbonClearcoat))
	fs.StringVar(&color1, "color1", "", "optional primary carbon tow hex RGB `color` override (default #1A1D22)")
	fs.StringVar(&color2, "color2", "", "optional secondary sheen or Kevlar accent hex RGB `color` override")
	fs.Int64Var(&seed, "seed", media.DefaultTexCarbonSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output carbon texture PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional auxiliary seamless heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional auxiliary roughness map PNG `file`")
	fs.StringVar(&outAnisotropy, "out-anisotropy", "", "optional auxiliary anisotropy direction-angle map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcarbon takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcarbon requires -o <output.png>")
		}

		style, err := media.ParseTexCarbonStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := media.ParseTexCarbonMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcrbCheckIntRange("width", width, media.MinTexCarbonDim, media.MaxTexCarbonDim); err != nil {
			return err
		}
		if err := tcrbCheckIntRange("height", height, media.MinTexCarbonDim, media.MaxTexCarbonDim); err != nil {
			return err
		}
		if err := tcrbCheckIntRange("scale", scale, media.MinTexCarbonScale, media.MaxTexCarbonScale); err != nil {
			return err
		}
		if err := tcrbCheckFloatRange("clearcoat", clearcoat, media.MinTexCarbonClearcoat, media.MaxTexCarbonClearcoat); err != nil {
			return err
		}

		opts := media.TexCarbonOptions{
			Width:     width,
			Height:    height,
			Style:     style,
			Mode:      mode,
			Scale:     scale,
			Clearcoat: clearcoat,
			Color1:    color1,
			Color2:    color2,
			Seed:      seed,
		}
		paths := media.TexCarbonOutputPaths{
			Primary:    out,
			Height:     outHeight,
			Roughness:  outRoughness,
			Anisotropy: outAnisotropy,
		}

		report, err := media.GenerateTexCarbonFiles(paths, opts)
		if err != nil {
			return err
		}

		doc := tcrbResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texcarbon"},
			TexCarbonReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, clearcoat=%.2f, luma=%.4f, rough=%.4f, contrast=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Clearcoat, report.MeanLuminance, report.MeanRoughness, report.ContrastStdDev)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrbCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrbCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
