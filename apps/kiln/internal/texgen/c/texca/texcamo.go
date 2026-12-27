package texca

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexcamoCommand = &clikit.Command{
	Name:    "texcamo",
	Summary: "Synthesize one seamless tileable colour texture of military or sci-fi camouflage (woodland, digital, splinter, tiger, hex), with no other maps",
	Define:  tcamDefine,
}

type tcamResult struct {
	clikit.Result
	mediaexr.TexCamoReport
}

func tcamDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		paletteStr string
		scale      int
		sharpness  float64
		grain      float64
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", mediaexr.DefaultTexCamoWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexCamoDim, mediaexr.MaxTexCamoDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexCamoHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexCamoDim, mediaexr.MaxTexCamoDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexCamoDim, mediaexr.MaxTexCamoDim)
	fs.StringVar(&patternStr, "pattern", string(mediaexr.DefaultTexCamoPattern), "camouflage `pattern` ("+strings.Join(mediaexr.ListTexCamoPatterns(), ", ")+")")
	fs.StringVar(&paletteStr, "palette", string(mediaexr.DefaultTexCamoPalette), "4-color camouflage `palette` ("+strings.Join(mediaexr.ListTexCamoPalettes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediaexr.DefaultTexCamoScale, fmt.Sprintf("integer periodic base `frequency` for seamless tiling (%d..%d)", mediaexr.MinTexCamoScale, mediaexr.MaxTexCamoScale))
	fs.Float64Var(&sharpness, "sharpness", mediaexr.DefaultTexCamoSharpness, fmt.Sprintf("edge `crispness` from soft spray (0) to hard paint (1) (%g..%g)", mediaexr.MinTexCamoSharpness, mediaexr.MaxTexCamoSharpness))
	fs.Float64Var(&grain, "grain", mediaexr.DefaultTexCamoGrain, fmt.Sprintf("fabric or matte paint micro-grain `noise` (%g..%g)", mediaexr.MinTexCamoGrain, mediaexr.MaxTexCamoGrain))
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCamoSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output camouflage texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex camo takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex camo requires -o <output.png>")
		}

		pattern, err := mediaexr.ParseTexCamoPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		palette, err := mediaexr.ParseTexCamoPalette(paletteStr)
		if err != nil {
			return clikit.Usagef("-palette: %v", err)
		}
		if err := tcamCheckIntRange("width", width, mediaexr.MinTexCamoDim, mediaexr.MaxTexCamoDim); err != nil {
			return err
		}
		if err := tcamCheckIntRange("height", height, mediaexr.MinTexCamoDim, mediaexr.MaxTexCamoDim); err != nil {
			return err
		}
		if err := tcamCheckIntRange("scale", scale, mediaexr.MinTexCamoScale, mediaexr.MaxTexCamoScale); err != nil {
			return err
		}
		if err := tcamCheckFloatRange("sharpness", sharpness, mediaexr.MinTexCamoSharpness, mediaexr.MaxTexCamoSharpness); err != nil {
			return err
		}
		if err := tcamCheckFloatRange("grain", grain, mediaexr.MinTexCamoGrain, mediaexr.MaxTexCamoGrain); err != nil {
			return err
		}

		opts := mediaexr.TexCamoOptions{
			Width:        width,
			Height:       height,
			Pattern:      pattern,
			Palette:      palette,
			Scale:        scale,
			Sharpness:    sharpness,
			SharpnessSet: true,
			Grain:        grain,
			Seed:         seed,
		}

		report, err := mediaexr.GenerateTexCamoFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcamResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texcamo"},
			TexCamoReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, palette=%s, scale=%d, colors=%d, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Palette,
				report.Scale, report.UniqueColors, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcamCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcamCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
