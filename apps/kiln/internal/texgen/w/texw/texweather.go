package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexweatherCommand = &clikit.Command{
	Name:    "texweather",
	Args:    "<input-image>",
	Summary: "Composite procedural weathering (rust, moss, grime, dust or scratches) onto a game texture",
	Define:  clikit.OneInput(twthDefine),
}

type twthResult struct {
	clikit.Result
	mediatrimsheet.TexWeatherReport
}

func twthDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr string
		amount  float64
		scale   float64
		seed    int64
		tile    bool
		out     string
		asJSON  bool
	)
	fs.StringVar(&modeStr, "mode", string(mediatrimsheet.TexWeatherRust), "weathering `mode` (rust, moss, grime, dust or scratches); kiln gen tex grime has drip, ground splash, splatter and soot grime, or the mask alone")
	fs.Float64Var(&amount, "amount", 0.5, "weathering `amount` (0..1)")
	fs.Float64Var(&scale, "scale", 1.0, "procedural pattern frequency `scale` (>0)")
	fs.Int64Var(&seed, "seed", 1, "deterministic noise `seed`")
	fs.BoolVar(&tile, "wrap", true, "enable seamless periodic wrapping for tileable game textures")
	fs.StringVar(&out, "o", "", "output weathered PNG or JPEG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texweather takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texweather needs -o for the output file")
		}
		mode, err := mediatrimsheet.ParseTexWeatherMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0.0 || amount > 1.0 {
			return clikit.Usagef("-amount must be between 0 and 1, got %v", amount)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0.0 {
			return clikit.Usagef("-scale must be greater than 0, got %v", scale)
		}

		opts := mediatrimsheet.DefaultTexWeatherOptions()
		opts.Mode = mode
		opts.Amount = amount
		opts.Scale = scale
		opts.Seed = seed
		opts.Tileable = tile

		report, err := mediatrimsheet.ApplyTexWeatherFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := twthResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texweather"},
			TexWeatherReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, amount=%.2f, scale=%.2f, seed=%d, tile=%t, coverage=%.3f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Amount, report.Scale,
				report.Seed, report.Tileable, report.Coverage)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
