package texf

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexfoliageCommand = &clikit.Command{
	Name:    "texfoliage",
	Summary: "Synthesize procedural RGBA alpha-cutout foliage cards for branches, ferns, grass tufts, palms, and ivy",
	Define:  tflgDefine,
}

type tflgResult struct {
	clikit.Result
	mediatrimsheet.TexFoliageReport
}

func tflgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		typeStr   string
		seasonStr string
		density   int
		alphaMask bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediatrimsheet.DefaultTexFoliageWidth, fmt.Sprintf("output foliage card `width` in pixels (%d..%d)", mediatrimsheet.MinTexFoliageDim, mediatrimsheet.MaxTexFoliageDim))
	fs.IntVar(&height, "height", mediatrimsheet.DefaultTexFoliageHeight, fmt.Sprintf("output foliage card `height` in pixels (%d..%d)", mediatrimsheet.MinTexFoliageDim, mediatrimsheet.MaxTexFoliageDim))
	fs.StringVar(&typeStr, "type", string(mediatrimsheet.DefaultTexFoliageType), "foliage card `type` ("+strings.Join(mediatrimsheet.ListTexFoliageTypes(), ", ")+")")
	fs.StringVar(&seasonStr, "season", string(mediatrimsheet.DefaultTexFoliageSeason), "seasonal color `palette` ("+strings.Join(mediatrimsheet.ListTexFoliageSeasons(), ", ")+")")
	fs.IntVar(&density, "density", mediatrimsheet.DefaultTexFoliageDensity, fmt.Sprintf("number of leaves, blades, or leaflet pairs `N` (%d..%d)", mediatrimsheet.MinTexFoliageDensity, mediatrimsheet.MaxTexFoliageDensity))
	fs.BoolVar(&alphaMask, "alpha-mask", mediatrimsheet.DefaultTexFoliageAlphaMask, "output opaque grayscale opacity cutout mask (R=G=B=alpha, A=255)")
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultTexFoliageSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output foliage card PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex foliage takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex foliage requires -o <output.png>")
		}

		if err := tflgCheckIntRange("width", width, mediatrimsheet.MinTexFoliageDim, mediatrimsheet.MaxTexFoliageDim); err != nil {
			return err
		}
		if err := tflgCheckIntRange("height", height, mediatrimsheet.MinTexFoliageDim, mediatrimsheet.MaxTexFoliageDim); err != nil {
			return err
		}
		ftype, err := mediatrimsheet.ParseTexFoliageType(typeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		season, err := mediatrimsheet.ParseTexFoliageSeason(seasonStr)
		if err != nil {
			return clikit.Usagef("-season: %v", err)
		}
		if err := tflgCheckIntRange("density", density, mediatrimsheet.MinTexFoliageDensity, mediatrimsheet.MaxTexFoliageDensity); err != nil {
			return err
		}

		opts := mediatrimsheet.TexFoliageOptions{
			Width:     width,
			Height:    height,
			Type:      ftype,
			Season:    season,
			Density:   density,
			AlphaMask: alphaMask,
			Seed:      seed,
		}

		report, err := mediatrimsheet.GenerateTexFoliageFile(out, opts)
		if err != nil {
			return err
		}

		doc := tflgResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texfoliage"},
			TexFoliageReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, type=%s, season=%s, leaves=%d, opaque=%.4f, alphaMask=%t)\n",
				report.Output, report.Width, report.Height, report.Type, report.Season,
				report.LeavesDrawn, report.OpaqueFraction, report.AlphaMask)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tflgCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}
