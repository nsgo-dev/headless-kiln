package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexfeatherCommand = &clikit.Command{
	Name:    "texfeather",
	Summary: "Synthesize seamless procedural overlapping hawk, peacock, swan, raven, and parrot plumage PBR textures",
	Define:  tfthDefine,
}

type tfthResult struct {
	clikit.Result
	mediatexfoam.TexFeatherReport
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

	fs.IntVar(&width, "width", mediatexfoam.DefaultTexFeatherWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexfoam.MinTexFeatherDim, mediatexfoam.MaxTexFeatherDim))
	fs.IntVar(&height, "height", mediatexfoam.DefaultTexFeatherHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexfoam.MinTexFeatherDim, mediatexfoam.MaxTexFeatherDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexfoam.MinTexFeatherDim, mediatexfoam.MaxTexFeatherDim)
	fs.StringVar(&presetStr, "preset", string(mediatexfoam.DefaultTexFeatherPreset), "plumage species `preset` ("+strings.Join(mediatexfoam.ListTexFeatherPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexfoam.DefaultTexFeatherMode), "primary output PBR channel `mode` ("+strings.Join(mediatexfoam.ListTexFeatherModes(), ", ")+")")
	fs.IntVar(&rows, "rows", mediatexfoam.DefaultTexFeatherRows, fmt.Sprintf("overlapping feather `rows` across the tile (%d..%d)", mediatexfoam.MinTexFeatherGrid, mediatexfoam.MaxTexFeatherGrid))
	fs.IntVar(&cols, "cols", mediatexfoam.DefaultTexFeatherCols, fmt.Sprintf("overlapping feather `cols` across the tile (%d..%d)", mediatexfoam.MinTexFeatherGrid, mediatexfoam.MaxTexFeatherGrid))
	fs.Float64Var(&barbDensity, "barb-density", mediatexfoam.DefaultTexFeatherBarbDensity, fmt.Sprintf("angled barb striation `density` (%g..%g)", mediatexfoam.MinTexFeatherBarbDensity, mediatexfoam.MaxTexFeatherBarbDensity))
	fs.Float64Var(&overlap, "overlap", mediatexfoam.DefaultTexFeatherOverlap, fmt.Sprintf("imbricated feather `overlap` factor (%g..%g)", mediatexfoam.MinTexFeatherOverlap, mediatexfoam.MaxTexFeatherOverlap))
	fs.Float64Var(&iridescence, "iridescence", mediatexfoam.DefaultTexFeatherIridescence, fmt.Sprintf("structural iridescence and sheen `strength` (%g..%g)", mediatexfoam.MinTexFeatherIridescence, mediatexfoam.MaxTexFeatherIridescence))
	fs.Int64Var(&seed, "seed", mediatexfoam.DefaultTexFeatherSeed, "deterministic integer `seed` for feather jitter, barring, and barb variation")
	fs.StringVar(&out, "o", "", "primary output feather PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion seamless tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion seamless grayscale roughness PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion seamless grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex feather takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex feather requires -o <output.png>")
		}

		preset, err := mediatexfoam.ParseTexFeatherPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := mediatexfoam.ParseTexFeatherMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tfthCheckIntRange("width", width, mediatexfoam.MinTexFeatherDim, mediatexfoam.MaxTexFeatherDim); err != nil {
			return err
		}
		if err := tfthCheckIntRange("height", height, mediatexfoam.MinTexFeatherDim, mediatexfoam.MaxTexFeatherDim); err != nil {
			return err
		}
		if err := tfthCheckIntRange("rows", rows, mediatexfoam.MinTexFeatherGrid, mediatexfoam.MaxTexFeatherGrid); err != nil {
			return err
		}
		if err := tfthCheckIntRange("cols", cols, mediatexfoam.MinTexFeatherGrid, mediatexfoam.MaxTexFeatherGrid); err != nil {
			return err
		}
		if err := tfthCheckFloatRange("barb-density", barbDensity, mediatexfoam.MinTexFeatherBarbDensity, mediatexfoam.MaxTexFeatherBarbDensity); err != nil {
			return err
		}
		if err := tfthCheckFloatRange("overlap", overlap, mediatexfoam.MinTexFeatherOverlap, mediatexfoam.MaxTexFeatherOverlap); err != nil {
			return err
		}
		if err := tfthCheckFloatRange("iridescence", iridescence, mediatexfoam.MinTexFeatherIridescence, mediatexfoam.MaxTexFeatherIridescence); err != nil {
			return err
		}

		opts := mediatexfoam.TexFeatherOptions{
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

		report, err := mediatexfoam.GenerateTexFeatherFile(out, opts)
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
