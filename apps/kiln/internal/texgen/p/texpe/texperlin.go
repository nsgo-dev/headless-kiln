package texpe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexperlinCommand = &clikit.Command{
	Name:    "texperlin",
	Summary: "Synthesize mathematically seamless periodic Perlin FBM, ridged, billow, domain-warped, and 3-channel RGB noise textures",
	Define:  tprlDefine,
}

type tprlResult struct {
	clikit.Result
	media.TexPerlinReport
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

	fs.StringVar(&out, "out", "", "output Perlin noise PNG `file` (required)")
	fs.IntVar(&width, "width", media.DefaultTexPerlinWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexPerlinDim, media.MaxTexPerlinDim))
	fs.IntVar(&height, "height", media.DefaultTexPerlinHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexPerlinDim, media.MaxTexPerlinDim))
	fs.StringVar(&modeStr, "mode", media.DefaultTexPerlinMode, "noise synthesis `mode` ("+strings.Join(media.ListTexPerlinModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexPerlinScale, fmt.Sprintf("base integer tiling `period` (%d..%d)", media.MinTexPerlinScale, media.MaxTexPerlinScale))
	fs.IntVar(&octaves, "octaves", media.DefaultTexPerlinOctaves, fmt.Sprintf("fractal `octaves` count (%d..%d)", media.MinTexPerlinOctaves, media.MaxTexPerlinOctaves))
	fs.Float64Var(&persistence, "persistence", media.DefaultTexPerlinPersistence, fmt.Sprintf("amplitude `gain` per octave (0..%g]", media.MaxTexPerlinPersistence))
	fs.IntVar(&lacunarity, "lacunarity", media.DefaultTexPerlinLacunarity, fmt.Sprintf("integer frequency `multiplier` per octave (%d..%d)", media.MinTexPerlinLacunarity, media.MaxTexPerlinLacunarity))
	fs.Float64Var(&warp, "warp", media.DefaultTexPerlinWarp, fmt.Sprintf("periodic domain warp `amplitude` (%g..%g)", media.MinTexPerlinWarp, media.MaxTexPerlinWarp))
	fs.BoolVar(&normalize, "normalize", media.DefaultTexPerlinNormalize, "stretch output range cleanly to [0, 1]")
	fs.BoolVar(&invert, "invert", media.DefaultTexPerlinInvert, "invert output values (1 - v)")
	fs.Int64Var(&seed, "seed", media.DefaultTexPerlinSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texperlin takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texperlin requires -out <output.png>")
		}
		if err := tprlCheckIntRange("width", width, media.MinTexPerlinDim, media.MaxTexPerlinDim); err != nil {
			return err
		}
		if err := tprlCheckIntRange("height", height, media.MinTexPerlinDim, media.MaxTexPerlinDim); err != nil {
			return err
		}
		mode, err := media.ParseTexPerlinMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tprlCheckIntRange("scale", scale, media.MinTexPerlinScale, media.MaxTexPerlinScale); err != nil {
			return err
		}
		if err := tprlCheckIntRange("octaves", octaves, media.MinTexPerlinOctaves, media.MaxTexPerlinOctaves); err != nil {
			return err
		}
		if math.IsNaN(persistence) || math.IsInf(persistence, 0) || persistence <= 0 || persistence > media.MaxTexPerlinPersistence {
			return clikit.Usagef("-persistence must be in (0, %g], got %v", media.MaxTexPerlinPersistence, persistence)
		}
		if err := tprlCheckIntRange("lacunarity", lacunarity, media.MinTexPerlinLacunarity, media.MaxTexPerlinLacunarity); err != nil {
			return err
		}
		if math.IsNaN(warp) || math.IsInf(warp, 0) || warp < media.MinTexPerlinWarp || warp > media.MaxTexPerlinWarp {
			return clikit.Usagef("-warp must be between %g and %g, got %v", media.MinTexPerlinWarp, media.MaxTexPerlinWarp, warp)
		}

		opts := media.TexPerlinOptions{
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

		report, err := media.TexPerlinFile(out, opts)
		if err != nil {
			return err
		}

		doc := tprlResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texperlin"},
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
