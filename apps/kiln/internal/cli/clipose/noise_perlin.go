package clipose

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

// tprlVariant is the generator kiln gen tex perlin ran before it was merged into noise: these values draw what it drew, with the defaults and ranges it had.
var tprlVariant = clikit.Variant{Command: &clikit.Command{Define: tprlDefine}, Values: mediatexpixelscale.ListTexPerlinModes()}

type tprlResult struct {
	clikit.Result
	mediatexpixelscale.TexPerlinReport
}

func tprlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out         string
		width       int
		height      int
		modeStr     string
		scale       int
		octaves     int
		persistence float64
		lacunarity  int
		warp        float64
		normalize   bool
		invert      bool
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&out, "o", "", "output Perlin noise PNG `file` (required)")
	fs.IntVar(&width, "width", mediatexpixelscale.DefaultTexPerlinWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexpixelscale.MinTexPerlinDim, mediatexpixelscale.MaxTexPerlinDim))
	fs.IntVar(&height, "height", mediatexpixelscale.DefaultTexPerlinHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexpixelscale.MinTexPerlinDim, mediatexpixelscale.MaxTexPerlinDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexpixelscale.MinTexPerlinDim, mediatexpixelscale.MaxTexPerlinDim)
	fs.StringVar(&modeStr, "type", mediatexpixelscale.DefaultTexPerlinMode, "noise `pattern` ("+strings.Join(mediatexpixelscale.ListTexPerlinModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexpixelscale.DefaultTexPerlinScale, fmt.Sprintf("base integer tiling `period` (%d..%d)", mediatexpixelscale.MinTexPerlinScale, mediatexpixelscale.MaxTexPerlinScale))
	fs.IntVar(&octaves, "octaves", mediatexpixelscale.DefaultTexPerlinOctaves, fmt.Sprintf("fractal `octaves` count (%d..%d)", mediatexpixelscale.MinTexPerlinOctaves, mediatexpixelscale.MaxTexPerlinOctaves))
	fs.Float64Var(&persistence, "gain", mediatexpixelscale.DefaultTexPerlinPersistence, fmt.Sprintf("amplitude `gain` per octave (0..%g]", mediatexpixelscale.MaxTexPerlinPersistence))
	fs.IntVar(&lacunarity, "lacunarity", mediatexpixelscale.DefaultTexPerlinLacunarity, fmt.Sprintf("integer frequency `multiplier` per octave (%d..%d)", mediatexpixelscale.MinTexPerlinLacunarity, mediatexpixelscale.MaxTexPerlinLacunarity))
	fs.Float64Var(&warp, "warp", mediatexpixelscale.DefaultTexPerlinWarp, fmt.Sprintf("periodic domain warp `amplitude` (%g..%g)", mediatexpixelscale.MinTexPerlinWarp, mediatexpixelscale.MaxTexPerlinWarp))
	fs.BoolVar(&normalize, "normalize", mediatexpixelscale.DefaultTexPerlinNormalize, "stretch output range cleanly to [0, 1]")
	fs.BoolVar(&invert, "invert", mediatexpixelscale.DefaultTexPerlinInvert, "invert output values (1 - v)")
	fs.Int64Var(&seed, "seed", mediatexpixelscale.DefaultTexPerlinSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex noise takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex noise requires -o <output.png>")
		}
		if err := tprlCheckIntRange("width", width, mediatexpixelscale.MinTexPerlinDim, mediatexpixelscale.MaxTexPerlinDim); err != nil {
			return err
		}
		if err := tprlCheckIntRange("height", height, mediatexpixelscale.MinTexPerlinDim, mediatexpixelscale.MaxTexPerlinDim); err != nil {
			return err
		}
		mode, err := mediatexpixelscale.ParseTexPerlinMode(modeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		if err := tprlCheckIntRange("scale", scale, mediatexpixelscale.MinTexPerlinScale, mediatexpixelscale.MaxTexPerlinScale); err != nil {
			return err
		}
		if err := tprlCheckIntRange("octaves", octaves, mediatexpixelscale.MinTexPerlinOctaves, mediatexpixelscale.MaxTexPerlinOctaves); err != nil {
			return err
		}
		if math.IsNaN(persistence) || math.IsInf(persistence, 0) || persistence <= 0 || persistence > mediatexpixelscale.MaxTexPerlinPersistence {
			return clikit.Usagef("-gain must be in (0, %g], got %v", mediatexpixelscale.MaxTexPerlinPersistence, persistence)
		}
		if err := tprlCheckIntRange("lacunarity", lacunarity, mediatexpixelscale.MinTexPerlinLacunarity, mediatexpixelscale.MaxTexPerlinLacunarity); err != nil {
			return err
		}
		if math.IsNaN(warp) || math.IsInf(warp, 0) || warp < mediatexpixelscale.MinTexPerlinWarp || warp > mediatexpixelscale.MaxTexPerlinWarp {
			return clikit.Usagef("-warp must be between %g and %g, got %v", mediatexpixelscale.MinTexPerlinWarp, mediatexpixelscale.MaxTexPerlinWarp, warp)
		}

		opts := mediatexpixelscale.TexPerlinOptions{
			Width:       width,
			Height:      height,
			Mode:        mode,
			Scale:       scale,
			Octaves:     octaves,
			Persistence: persistence,
			Lacunarity:  lacunarity,
			Warp:        warp,
			Normalize:   normalize,
			Invert:      invert,
			Seed:        seed,
		}

		report, err := mediatexpixelscale.TexPerlinFile(out, opts)
		if err != nil {
			return err
		}

		doc := tprlResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "noise"},
			TexPerlinReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, scale=%d, octaves=%d, seed=%d, luma=%.4f..%.4f mean=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Scale, report.Octaves,
				report.Seed, report.MinLuma, report.MaxLuma, report.MeanLuma, report.SeamError)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tprlCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}
