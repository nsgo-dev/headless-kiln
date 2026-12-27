package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexfurCommand = &clikit.Command{
	Name:    "texfur",
	Summary: "Synthesize one seamless tileable colour texture of animal fur strands, wolf or bear pelts, tiger stripes, leopard rosettes or curly sheep wool, or its height map with -heightmap",
	Define:  tfurDefine,
}

type tfurResult struct {
	clikit.Result
	mediatexheight2normal.TexFurReport
}

func tfurDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		density   float64
		wave      float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediatexheight2normal.DefaultTexFurWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexheight2normal.MinTexFurDim, mediatexheight2normal.MaxTexFurDim))
	fs.IntVar(&height, "height", mediatexheight2normal.DefaultTexFurHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexheight2normal.MinTexFurDim, mediatexheight2normal.MaxTexFurDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexheight2normal.MinTexFurDim, mediatexheight2normal.MaxTexFurDim)
	fs.StringVar(&modeStr, "mode", string(mediatexheight2normal.DefaultTexFurMode), "fur or wool synthesis `mode` ("+strings.Join(mediatexheight2normal.ListTexFurModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexheight2normal.DefaultTexFurPreset), "coat color palette `finish` ("+strings.Join(mediatexheight2normal.ListTexFurPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexheight2normal.DefaultTexFurScale, fmt.Sprintf("integer periodic clump/pattern `frequency` for seamless tiling (%d..%d)", mediatexheight2normal.MinTexFurScale, mediatexheight2normal.MaxTexFurScale))
	fs.Float64Var(&density, "density", mediatexheight2normal.DefaultTexFurDensity, fmt.Sprintf("fur strand thickness and layering `density` (%g..%g)", mediatexheight2normal.MinTexFurDensity, mediatexheight2normal.MaxTexFurDensity))
	fs.Float64Var(&wave, "wave", mediatexheight2normal.DefaultTexFurWave, fmt.Sprintf("natural strand curl and `waviness` (%g..%g)", mediatexheight2normal.MinTexFurWave, mediatexheight2normal.MaxTexFurWave))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale fur-strand height/bump map (overlapping hair tips bright, undercoat dark)")
	fs.Int64Var(&seed, "seed", mediatexheight2normal.DefaultTexFurSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output fur texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex fur takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex fur requires -o <output.png>")
		}

		mode, err := mediatexheight2normal.ParseTexFurMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexheight2normal.ParseTexFurPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tfurCheckIntRange("width", width, mediatexheight2normal.MinTexFurDim, mediatexheight2normal.MaxTexFurDim); err != nil {
			return err
		}
		if err := tfurCheckIntRange("height", height, mediatexheight2normal.MinTexFurDim, mediatexheight2normal.MaxTexFurDim); err != nil {
			return err
		}
		if err := tfurCheckIntRange("scale", scale, mediatexheight2normal.MinTexFurScale, mediatexheight2normal.MaxTexFurScale); err != nil {
			return err
		}
		if err := tfurCheckFloatRange("density", density, mediatexheight2normal.MinTexFurDensity, mediatexheight2normal.MaxTexFurDensity); err != nil {
			return err
		}
		if err := tfurCheckFloatRange("wave", wave, mediatexheight2normal.MinTexFurWave, mediatexheight2normal.MaxTexFurWave); err != nil {
			return err
		}

		opts := mediatexheight2normal.TexFurOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Scale:     scale,
			Density:   density,
			Wave:      wave,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := mediatexheight2normal.GenerateTexFurFile(out, opts)
		if err != nil {
			return err
		}

		doc := tfurResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texfur"},
			TexFurReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%t, lum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset,
				report.Scale, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tfurCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tfurCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
