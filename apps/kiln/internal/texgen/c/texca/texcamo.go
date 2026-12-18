package texca

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexcamoCommand = &clikit.Command{
	Name:    "texcamo",
	Summary: "Synthesize seamless tileable military and sci-fi camouflage PBR textures (woodland, digital, splinter, tiger, hex)",
	Define:  tcamDefine,
}

type tcamResult struct {
	clikit.Result
	media.TexCamoReport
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

	fs.IntVar(&width, "width", media.DefaultTexCamoWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexCamoDim, media.MaxTexCamoDim))
	fs.IntVar(&height, "height", media.DefaultTexCamoHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexCamoDim, media.MaxTexCamoDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexCamoPattern), "camouflage `pattern` ("+strings.Join(media.ListTexCamoPatterns(), ", ")+")")
	fs.StringVar(&paletteStr, "palette", string(media.DefaultTexCamoPalette), "4-color camouflage `palette` ("+strings.Join(media.ListTexCamoPalettes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexCamoScale, fmt.Sprintf("integer periodic base `frequency` for seamless tiling (%d..%d)", media.MinTexCamoScale, media.MaxTexCamoScale))
	fs.Float64Var(&sharpness, "sharpness", media.DefaultTexCamoSharpness, fmt.Sprintf("edge `crispness` from soft spray (0) to hard paint (1) (%g..%g)", media.MinTexCamoSharpness, media.MaxTexCamoSharpness))
	fs.Float64Var(&grain, "grain", media.DefaultTexCamoGrain, fmt.Sprintf("fabric or matte paint micro-grain `noise` (%g..%g)", media.MinTexCamoGrain, media.MaxTexCamoGrain))
	fs.Int64Var(&seed, "seed", media.DefaultTexCamoSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output camouflage texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcamo takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcamo requires -o <output.png>")
		}

		pattern, err := media.ParseTexCamoPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		palette, err := media.ParseTexCamoPalette(paletteStr)
		if err != nil {
			return clikit.Usagef("-palette: %v", err)
		}
		if err := tcamCheckIntRange("width", width, media.MinTexCamoDim, media.MaxTexCamoDim); err != nil {
			return err
		}
		if err := tcamCheckIntRange("height", height, media.MinTexCamoDim, media.MaxTexCamoDim); err != nil {
			return err
		}
		if err := tcamCheckIntRange("scale", scale, media.MinTexCamoScale, media.MaxTexCamoScale); err != nil {
			return err
		}
		if err := tcamCheckFloatRange("sharpness", sharpness, media.MinTexCamoSharpness, media.MaxTexCamoSharpness); err != nil {
			return err
		}
		if err := tcamCheckFloatRange("grain", grain, media.MinTexCamoGrain, media.MaxTexCamoGrain); err != nil {
			return err
		}

		opts := media.TexCamoOptions{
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

		report, err := media.GenerateTexCamoFile(out, opts)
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
