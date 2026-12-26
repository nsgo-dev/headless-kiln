package texme

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

var TexmetallicCommand = &clikit.Command{
	Name:    "texmetallic",
	Args:    "<albedo-image>",
	Summary: "Synthesize a PBR metallic and bare-metal edge-wear mask from an albedo texture",
	Define:  clikit.OneInput(tmetDefine),
}

type tmetResult struct {
	clikit.Result
	mediacore.TexMetallicReport
}

func tmetDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr   string
		threshold float64
		softness  float64
		lumaMin   float64
		satMax    float64
		edgeWear  float64
		rustCut   float64
		scale     float64
		binary    bool
		invert    bool
		tile      bool
		seed      int64
		out       string
		asJSON    bool
	)
	fs.StringVar(&modeStr, "mode", string(mediacore.TexMetallicLumaSat), "synthesis `mode` (luma-sat, edge-wear, painted or threshold)")
	fs.Float64Var(&threshold, "threshold", 0.5, "luminance `threshold` for threshold mode (0..1)")
	fs.Float64Var(&softness, "softness", 0.1, "smoothstep transition `softness` (0..1)")
	fs.Float64Var(&lumaMin, "luma-min", 0.35, "minimum luminance `floor` for metallic classification (0..1)")
	fs.Float64Var(&satMax, "sat-max", 0.35, "maximum saturation `ceiling` for metallic classification (0..1)")
	fs.Float64Var(&edgeWear, "edge-wear", 0.6, "bare-metal edge-wear chip `strength` (0..1)")
	fs.Float64Var(&rustCut, "rust-cut", 0.5, "rust-hue dielectric suppression `strength` in painted mode (0..1)")
	fs.Float64Var(&scale, "scale", 1.0, "procedural wear noise frequency `scale` (>0)")
	fs.BoolVar(&binary, "binary", false, "snap output strictly to 0 or 255 for binary metallic/dielectric masks")
	fs.BoolVar(&invert, "invert", false, "invert the resulting metallic mask")
	fs.BoolVar(&tile, "wrap", true, "enable periodic toroidal wrapping for tileable game textures")
	fs.Int64Var(&seed, "seed", 1, "deterministic wear noise `seed`")
	fs.StringVar(&out, "o", "", "output grayscale RGBA PNG or JPEG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texmetallic takes one input albedo image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texmetallic needs -o for the output file")
		}
		mode, err := mediacore.ParseTexMetallicMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0.0 || threshold > 1.0 {
			return clikit.Usagef("-threshold must be between 0 and 1, got %v", threshold)
		}
		if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < 0.0 || softness > 1.0 {
			return clikit.Usagef("-softness must be between 0 and 1, got %v", softness)
		}
		if math.IsNaN(lumaMin) || math.IsInf(lumaMin, 0) || lumaMin < 0.0 || lumaMin > 1.0 {
			return clikit.Usagef("-luma-min must be between 0 and 1, got %v", lumaMin)
		}
		if math.IsNaN(satMax) || math.IsInf(satMax, 0) || satMax < 0.0 || satMax > 1.0 {
			return clikit.Usagef("-sat-max must be between 0 and 1, got %v", satMax)
		}
		if math.IsNaN(edgeWear) || math.IsInf(edgeWear, 0) || edgeWear < 0.0 || edgeWear > 1.0 {
			return clikit.Usagef("-edge-wear must be between 0 and 1, got %v", edgeWear)
		}
		if math.IsNaN(rustCut) || math.IsInf(rustCut, 0) || rustCut < 0.0 || rustCut > 1.0 {
			return clikit.Usagef("-rust-cut must be between 0 and 1, got %v", rustCut)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0.0 {
			return clikit.Usagef("-scale must be greater than 0, got %v", scale)
		}

		opts := mediacore.DefaultTexMetallicOptions()
		opts.Mode = mode
		opts.Threshold = threshold
		opts.Softness = softness
		opts.LumaMin = lumaMin
		opts.SatMax = satMax
		opts.EdgeWear = edgeWear
		opts.RustCut = rustCut
		opts.Scale = scale
		opts.Binary = binary
		opts.Invert = invert
		opts.Tileable = tile
		opts.Seed = seed

		report, err := mediacore.SynthesizeTexMetallicFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tmetResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texmetallic"},
			TexMetallicReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, metallic=%.3f, mean=%.3f, binary=%t, tile=%t)\n",
				report.Output, report.Width, report.Height, report.Mode,
				report.MetallicFraction, report.MeanMetallic, report.Binary, report.Tileable)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
