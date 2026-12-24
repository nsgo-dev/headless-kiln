package texpa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexparquetCommand = &clikit.Command{
	Name:    "texparquet",
	Summary: "Synthesize seamless procedural luxury hardwood parquet (Versailles, herringbone, basketweave, chevron, star-inlay) PBR textures",
	Define:  tpqtDefine,
}

type tpqtResult struct {
	clikit.Result
	mediatexpixelscale.TexParquetReport
}

func tpqtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		width        int
		height       int
		patternStr   string
		modeStr      string
		scale        int
		gap          float64
		gloss        float64
		color1       string
		color2       string
		gapColor     string
		seed         int64
		outHeight    string
		outRoughness string
		outMask      string
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output parquet texture PNG `file` (required)")
	fs.IntVar(&width, "width", mediatexpixelscale.DefaultTexParquetWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexpixelscale.MinTexParquetDim, mediatexpixelscale.MaxTexParquetDim))
	fs.IntVar(&height, "height", mediatexpixelscale.DefaultTexParquetHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexpixelscale.MinTexParquetDim, mediatexpixelscale.MaxTexParquetDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexpixelscale.MinTexParquetDim, mediatexpixelscale.MaxTexParquetDim)
	fs.StringVar(&patternStr, "pattern", mediatexpixelscale.DefaultTexParquetPattern, "parquet layout `pattern` ("+strings.Join(mediatexpixelscale.ListTexParquetPatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", mediatexpixelscale.DefaultTexParquetMode, "primary output channel `mode` ("+strings.Join(mediatexpixelscale.ListTexParquetModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexpixelscale.DefaultTexParquetScale, fmt.Sprintf("tile repeat `count` across texture (%d..%d)", mediatexpixelscale.MinTexParquetScale, mediatexpixelscale.MaxTexParquetScale))
	fs.Float64Var(&gap, "gap", mediatexpixelscale.DefaultTexParquetGap, fmt.Sprintf("joint seam `width` in tile units (%g..%g)", mediatexpixelscale.MinTexParquetGap, mediatexpixelscale.MaxTexParquetGap))
	fs.Float64Var(&gloss, "gloss", mediatexpixelscale.DefaultTexParquetGloss, fmt.Sprintf("varnish polish `factor` affecting roughness (%g..%g)", mediatexpixelscale.MinTexParquetGloss, mediatexpixelscale.MaxTexParquetGloss))
	fs.StringVar(&color1, "color1", mediatexpixelscale.DefaultTexParquetColor1, "primary hardwood hex RGB `color` (#RRGGBB)")
	fs.StringVar(&color2, "color2", mediatexpixelscale.DefaultTexParquetColor2, "secondary contrasting hardwood hex RGB `color` (#RRGGBB)")
	fs.StringVar(&gapColor, "gap-color", mediatexpixelscale.DefaultTexParquetGapColor, "joint seam hex RGB `color` (#RRGGBB)")
	fs.Int64Var(&seed, "seed", mediatexpixelscale.DefaultTexParquetSeed, "deterministic integer `seed`")
	fs.StringVar(&outHeight, "out-height", "", "optional extra output PNG `file` for grayscale heightmap")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra output PNG `file` for grayscale roughness map")
	fs.StringVar(&outMask, "out-mask", "", "optional extra output PNG `file` for wood-vs-seam mask")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex parquet takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex parquet requires -o <output.png>")
		}
		if err := tpqtCheckIntRange("width", width, mediatexpixelscale.MinTexParquetDim, mediatexpixelscale.MaxTexParquetDim); err != nil {
			return err
		}
		if err := tpqtCheckIntRange("height", height, mediatexpixelscale.MinTexParquetDim, mediatexpixelscale.MaxTexParquetDim); err != nil {
			return err
		}
		pattern, err := mediatexpixelscale.ParseTexParquetPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := mediatexpixelscale.ParseTexParquetMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tpqtCheckIntRange("scale", scale, mediatexpixelscale.MinTexParquetScale, mediatexpixelscale.MaxTexParquetScale); err != nil {
			return err
		}
		if err := tpqtCheckFloatRange("gap", gap, mediatexpixelscale.MinTexParquetGap, mediatexpixelscale.MaxTexParquetGap); err != nil {
			return err
		}
		if err := tpqtCheckFloatRange("gloss", gloss, mediatexpixelscale.MinTexParquetGloss, mediatexpixelscale.MaxTexParquetGloss); err != nil {
			return err
		}

		opts := mediatexpixelscale.TexParquetOptions{
			Width:        width,
			Height:       height,
			Pattern:      pattern,
			Mode:         mode,
			Scale:        scale,
			Gap:          gap,
			Gloss:        gloss,
			Color1:       color1,
			Color2:       color2,
			GapColor:     gapColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := mediatexpixelscale.GenerateTexParquetFile(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "invalid hex color") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := tpqtResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texparquet"},
			TexParquetReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, mode=%s, scale=%d, gloss=%.2f, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Mode,
				report.Scale, report.Gloss, report.MeanLuminance, report.MeanRoughness, report.SeamCoverage)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tpqtCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tpqtCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
