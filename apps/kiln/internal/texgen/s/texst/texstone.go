package texst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexstoneCommand = &clikit.Command{
	Name:    "texstone",
	Summary: "Synthesize one seamless tileable colour texture of cliff rock, a sedimentary canyon wall, columnar basalt or limestone cave rock, or its height map with -heightmap; kiln gen tex basalt, slate and sandstone have more of each rock",
	Define:  tstnDefine,
}

type tstnResult struct {
	clikit.Result
	mediatexthatch.TexStoneReport
}

func tstnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		sharpness float64
		moss      float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediatexthatch.DefaultTexStoneWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexthatch.MinTexStoneDim, mediatexthatch.MaxTexStoneDim))
	fs.IntVar(&height, "height", mediatexthatch.DefaultTexStoneHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexthatch.MinTexStoneDim, mediatexthatch.MaxTexStoneDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexthatch.MinTexStoneDim, mediatexthatch.MaxTexStoneDim)
	fs.StringVar(&modeStr, "mode", string(mediatexthatch.DefaultTexStoneMode), "geological rock `mode` ("+strings.Join(mediatexthatch.ListTexStoneModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexthatch.DefaultTexStonePreset), "natural stone color `finish` ("+strings.Join(mediatexthatch.ListTexStonePresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexthatch.DefaultTexStoneScale, fmt.Sprintf("integer periodic rock/stratum `frequency` (%d..%d)", mediatexthatch.MinTexStoneScale, mediatexthatch.MaxTexStoneScale))
	fs.Float64Var(&sharpness, "sharpness", mediatexthatch.DefaultTexStoneSharpness, fmt.Sprintf("rock facet and fracture ridge `sharpness` (%g..%g)", mediatexthatch.MinTexStoneSharpness, mediatexthatch.MaxTexStoneSharpness))
	fs.Float64Var(&moss, "moss", mediatexthatch.DefaultTexStoneMoss, fmt.Sprintf("upper-ledge moss and lichen `coverage` (%g..%g; mossy-cliff defaults to %g when unset)", mediatexthatch.MinTexStoneMoss, mediatexthatch.MaxTexStoneMoss, mediatexthatch.DefaultTexStoneMossyCliffMoss))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediatexthatch.DefaultTexStoneSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output stone texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex stone takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex stone requires -o <output.png>")
		}

		mode, err := mediatexthatch.ParseTexStoneMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexthatch.ParseTexStonePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tstnCheckIntRange("width", width, mediatexthatch.MinTexStoneDim, mediatexthatch.MaxTexStoneDim); err != nil {
			return err
		}
		if err := tstnCheckIntRange("height", height, mediatexthatch.MinTexStoneDim, mediatexthatch.MaxTexStoneDim); err != nil {
			return err
		}
		if err := tstnCheckIntRange("scale", scale, mediatexthatch.MinTexStoneScale, mediatexthatch.MaxTexStoneScale); err != nil {
			return err
		}
		if err := tstnCheckFloatRange("sharpness", sharpness, mediatexthatch.MinTexStoneSharpness, mediatexthatch.MaxTexStoneSharpness); err != nil {
			return err
		}
		if err := tstnCheckFloatRange("moss", moss, mediatexthatch.MinTexStoneMoss, mediatexthatch.MaxTexStoneMoss); err != nil {
			return err
		}

		mossSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "moss" {
				mossSet = true
			}
		})

		opts := mediatexthatch.TexStoneOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Preset:       preset,
			Scale:        scale,
			Sharpness:    sharpness,
			SharpnessSet: true,
			Moss:         moss,
			MossSet:      mossSet,
			HeightMap:    heightMap,
			Seed:         seed,
		}

		report, err := mediatexthatch.GenerateTexStoneFile(out, opts)
		if err != nil {
			return err
		}

		doc := tstnResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texstone"},
			TexStoneReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tstnCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tstnCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
