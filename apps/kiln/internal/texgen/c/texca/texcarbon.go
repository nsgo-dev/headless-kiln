package texca

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexcarbonCommand = &clikit.Command{
	Name:    "texcarbon",
	Summary: "Synthesize seamless procedural 2x2 twill carbon fiber, plain weave, Kevlar aramid, forged marbled carbon, and hex tech-mesh PBR textures",
	Define:  tcrbDefine,
}

type tcrbResult struct {
	clikit.Result
	mediaexr.TexCarbonReport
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

	fs.IntVar(&width, "width", mediaexr.DefaultTexCarbonWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexCarbonDim, mediaexr.MaxTexCarbonDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexCarbonHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexCarbonDim, mediaexr.MaxTexCarbonDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexCarbonDim, mediaexr.MaxTexCarbonDim)
	fs.StringVar(&styleStr, "style", string(mediaexr.DefaultTexCarbonStyle), "carbon composite `style` ("+strings.Join(mediaexr.ListTexCarbonStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexCarbonMode), "primary output PBR `mode` ("+strings.Join(mediaexr.ListTexCarbonModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediaexr.DefaultTexCarbonScale, fmt.Sprintf("weave or flake repeat `scale` (%d..%d)", mediaexr.MinTexCarbonScale, mediaexr.MaxTexCarbonScale))
	fs.Float64Var(&clearcoat, "clearcoat", mediaexr.DefaultTexCarbonClearcoat, fmt.Sprintf("glossy resin clearcoat `level` (%g..%g)", mediaexr.MinTexCarbonClearcoat, mediaexr.MaxTexCarbonClearcoat))
	fs.StringVar(&color1, "color1", "", "optional primary carbon tow hex RGB `color` override (default #1A1D22)")
	fs.StringVar(&color2, "color2", "", "optional secondary sheen or Kevlar accent hex RGB `color` override")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCarbonSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output carbon texture PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional auxiliary seamless heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional auxiliary roughness map PNG `file`")
	fs.StringVar(&outAnisotropy, "out-anisotropy", "", "optional auxiliary anisotropy direction-angle map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex carbon takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex carbon requires -o <output.png>")
		}

		style, err := mediaexr.ParseTexCarbonStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := mediaexr.ParseTexCarbonMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcrbCheckIntRange("width", width, mediaexr.MinTexCarbonDim, mediaexr.MaxTexCarbonDim); err != nil {
			return err
		}
		if err := tcrbCheckIntRange("height", height, mediaexr.MinTexCarbonDim, mediaexr.MaxTexCarbonDim); err != nil {
			return err
		}
		if err := tcrbCheckIntRange("scale", scale, mediaexr.MinTexCarbonScale, mediaexr.MaxTexCarbonScale); err != nil {
			return err
		}
		if err := tcrbCheckFloatRange("clearcoat", clearcoat, mediaexr.MinTexCarbonClearcoat, mediaexr.MaxTexCarbonClearcoat); err != nil {
			return err
		}

		opts := mediaexr.TexCarbonOptions{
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
		paths := mediaexr.TexCarbonOutputPaths{
			Primary:    out,
			Height:     outHeight,
			Roughness:  outRoughness,
			Anisotropy: outAnisotropy,
		}

		report, err := mediaexr.GenerateTexCarbonFiles(paths, opts)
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
