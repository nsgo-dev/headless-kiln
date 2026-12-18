package texf

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexfoliageCommand = &clikit.Command{
	Name:    "texfoliage",
	Summary: "Synthesize procedural RGBA alpha-cutout foliage cards for branches, ferns, grass tufts, palms, and ivy",
	Define:  tflgDefine,
}

type tflgResult struct {
	clikit.Result
	media.TexFoliageReport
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

	fs.IntVar(&width, "width", media.DefaultTexFoliageWidth, fmt.Sprintf("output foliage card `width` in pixels (%d..%d)", media.MinTexFoliageDim, media.MaxTexFoliageDim))
	fs.IntVar(&height, "height", media.DefaultTexFoliageHeight, fmt.Sprintf("output foliage card `height` in pixels (%d..%d)", media.MinTexFoliageDim, media.MaxTexFoliageDim))
	fs.StringVar(&typeStr, "type", string(media.DefaultTexFoliageType), "foliage card `type` ("+strings.Join(media.ListTexFoliageTypes(), ", ")+")")
	fs.StringVar(&seasonStr, "season", string(media.DefaultTexFoliageSeason), "seasonal color `palette` ("+strings.Join(media.ListTexFoliageSeasons(), ", ")+")")
	fs.IntVar(&density, "density", media.DefaultTexFoliageDensity, fmt.Sprintf("number of leaves, blades, or leaflet pairs `N` (%d..%d)", media.MinTexFoliageDensity, media.MaxTexFoliageDensity))
	fs.BoolVar(&alphaMask, "alpha-mask", media.DefaultTexFoliageAlphaMask, "output opaque grayscale opacity cutout mask (R=G=B=alpha, A=255)")
	fs.Int64Var(&seed, "seed", media.DefaultTexFoliageSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output foliage card PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texfoliage takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texfoliage requires -o <output.png>")
		}

		if err := tflgCheckIntRange("width", width, media.MinTexFoliageDim, media.MaxTexFoliageDim); err != nil {
			return err
		}
		if err := tflgCheckIntRange("height", height, media.MinTexFoliageDim, media.MaxTexFoliageDim); err != nil {
			return err
		}
		ftype, err := media.ParseTexFoliageType(typeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		season, err := media.ParseTexFoliageSeason(seasonStr)
		if err != nil {
			return clikit.Usagef("-season: %v", err)
		}
		if err := tflgCheckIntRange("density", density, media.MinTexFoliageDensity, media.MaxTexFoliageDensity); err != nil {
			return err
		}

		opts := media.TexFoliageOptions{
			Width:     width,
			Height:    height,
			Type:      ftype,
			Season:    season,
			Density:   density,
			AlphaMask: alphaMask,
			Seed:      seed,
		}

		report, err := media.GenerateTexFoliageFile(out, opts)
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
