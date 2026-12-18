package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexfeatherCommand = &clikit.Command{
	Name:    "texfeather",
	Summary: "Synthesize seamless procedural overlapping hawk, peacock, swan, raven, and parrot plumage PBR textures",
	Define:  tfthDefine,
}

type tfthResult struct {
	clikit.Result
	media.TexFeatherReport
}

func tfthDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		presetStr    string
		modeStr      string
		rows         int
		cols         int
		barbDensity  float64
		overlap      float64
		iridescence  float64
		seed         int64
		out          string
		outNormal    string
		outRoughness string
		outHeight    string
		outAO        string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexFeatherWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexFeatherDim, media.MaxTexFeatherDim))
	fs.IntVar(&height, "height", media.DefaultTexFeatherHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexFeatherDim, media.MaxTexFeatherDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexFeatherPreset), "plumage species `preset` ("+strings.Join(media.ListTexFeatherPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexFeatherMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexFeatherModes(), ", ")+")")
	fs.IntVar(&rows, "rows", media.DefaultTexFeatherRows, fmt.Sprintf("overlapping feather `rows` across the tile (%d..%d)", media.MinTexFeatherGrid, media.MaxTexFeatherGrid))
	fs.IntVar(&cols, "cols", media.DefaultTexFeatherCols, fmt.Sprintf("overlapping feather `cols` across the tile (%d..%d)", media.MinTexFeatherGrid, media.MaxTexFeatherGrid))
	fs.Float64Var(&barbDensity, "barb-density", media.DefaultTexFeatherBarbDensity, fmt.Sprintf("angled barb striation `density` (%g..%g)", media.MinTexFeatherBarbDensity, media.MaxTexFeatherBarbDensity))
	fs.Float64Var(&overlap, "overlap", media.DefaultTexFeatherOverlap, fmt.Sprintf("imbricated feather `overlap` factor (%g..%g)", media.MinTexFeatherOverlap, media.MaxTexFeatherOverlap))
	fs.Float64Var(&iridescence, "iridescence", media.DefaultTexFeatherIridescence, fmt.Sprintf("structural iridescence and sheen `strength` (%g..%g)", media.MinTexFeatherIridescence, media.MaxTexFeatherIridescence))
	fs.Int64Var(&seed, "seed", media.DefaultTexFeatherSeed, "deterministic integer `seed` for feather jitter, barring, and barb variation")
	fs.StringVar(&out, "o", "", "primary output feather PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion seamless tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion seamless grayscale roughness PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion seamless grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texfeather takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texfeather requires -o <output.png>")
		}

		preset, err := media.ParseTexFeatherPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexFeatherMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tfthCheckIntRange("width", width, media.MinTexFeatherDim, media.MaxTexFeatherDim); err != nil {
			return err
		}
		if err := tfthCheckIntRange("height", height, media.MinTexFeatherDim, media.MaxTexFeatherDim); err != nil {
			return err
		}
		if err := tfthCheckIntRange("rows", rows, media.MinTexFeatherGrid, media.MaxTexFeatherGrid); err != nil {
			return err
		}
		if err := tfthCheckIntRange("cols", cols, media.MinTexFeatherGrid, media.MaxTexFeatherGrid); err != nil {
			return err
		}
		if err := tfthCheckFloatRange("barb-density", barbDensity, media.MinTexFeatherBarbDensity, media.MaxTexFeatherBarbDensity); err != nil {
			return err
		}
		if err := tfthCheckFloatRange("overlap", overlap, media.MinTexFeatherOverlap, media.MaxTexFeatherOverlap); err != nil {
			return err
		}
		if err := tfthCheckFloatRange("iridescence", iridescence, media.MinTexFeatherIridescence, media.MaxTexFeatherIridescence); err != nil {
			return err
		}

		opts := media.TexFeatherOptions{
			Width:        width,
			Height:       height,
			Preset:       preset,
			Mode:         mode,
			Rows:         rows,
			Cols:         cols,
			BarbDensity:  barbDensity,
			Overlap:      overlap,
			Iridescence:  iridescence,
			Seed:         seed,
			OutNormal:    outNormal,
			OutRoughness: outRoughness,
			OutHeight:    outHeight,
			OutAO:        outAO,
		}

		report, err := media.GenerateTexFeatherFile(out, opts)
		if err != nil {
			return err
		}

		doc := tfthResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texfeather"},
			TexFeatherReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, grid=%dx%d, overlap=%.2f, cov=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Cols, report.Rows, report.Overlap, report.FeatherCoverage, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tfthCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tfthCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
