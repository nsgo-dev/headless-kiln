package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texweatherCommand = &command{
	name:    "texweather",
	args:    "<input-image>",
	summary: "Composite procedural weathering (rust, moss, grime, dust or scratches) onto a game texture",
	define:  twthDefine,
}

type twthResult struct {
	result
	media.TexWeatherReport
}

func twthDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr string
		amount  float64
		scale   float64
		seed    int64
		tile    bool
		out     string
		asJSON  bool
	)
	fs.StringVar(&modeStr, "mode", string(media.TexWeatherRust), "weathering `mode` (rust, moss, grime, dust or scratches)")
	fs.Float64Var(&amount, "amount", 0.5, "weathering `amount` (0..1)")
	fs.Float64Var(&scale, "scale", 1.0, "procedural pattern frequency `scale` (>0)")
	fs.Int64Var(&seed, "seed", 1, "deterministic noise `seed`")
	fs.BoolVar(&tile, "tile", true, "enable seamless periodic wrapping for tileable game textures")
	fs.StringVar(&out, "o", "", "output weathered PNG or JPEG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texweather takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texweather needs -o for the output file")
		}
		mode, err := media.ParseTexWeatherMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0.0 || amount > 1.0 {
			return usagef("-amount must be between 0 and 1, got %v", amount)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0.0 {
			return usagef("-scale must be greater than 0, got %v", scale)
		}

		opts := media.DefaultTexWeatherOptions()
		opts.Mode = mode
		opts.Amount = amount
		opts.Scale = scale
		opts.Seed = seed
		opts.Tileable = tile

		report, err := media.ApplyTexWeatherFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := twthResult{
			result:           result{Version: jsonVersion, Command: "texweather"},
			TexWeatherReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, amount=%.2f, scale=%.2f, seed=%d, tile=%t, coverage=%.3f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Amount, report.Scale,
				report.Seed, report.Tileable, report.Coverage)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
