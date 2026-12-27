package texsk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

// tnblNebVariant is the generator kiln gen tex nebula ran before it was merged into sky: these styles, its finishes, draw what it drew, with the defaults and ranges it had.
var tnblNebVariant = clikit.Variant{Command: &clikit.Command{Define: tnblNebDefine}, Values: tnblNebStyles()}

// tnblNebStyles are the finishes of a nebula as styles of gen tex sky.
func tnblNebStyles() []string {
	var styles []string
	for _, p := range mediatexnormal2height.ListTexNebulaPresets() {
		styles = append(styles, p+tnblNebSuffix)
	}
	return styles
}

const tnblNebSuffix = "-nebula"

type tnblNebResult struct {
	clikit.Result
	mediatexnormal2height.TexNebulaReport
}

func tnblNebDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath        string
		width          int
		height         int
		presetStr      string
		starDensity    float64
		nebulaStrength float64
		equirect       bool
		seed           int64
		asJSON         bool
	)

	fs.StringVar(&outPath, "o", "", "output space skybox PNG `file` (required)")
	fs.IntVar(&width, "width", mediatexnormal2height.DefaultTexNebulaWidth, fmt.Sprintf("output width in `pixels` (%d..%d)", mediatexnormal2height.MinTexNebulaDim, mediatexnormal2height.MaxTexNebulaDim))
	fs.IntVar(&height, "height", mediatexnormal2height.DefaultTexNebulaHeight, fmt.Sprintf("output height in `pixels` (%d..%d)", mediatexnormal2height.MinTexNebulaDim, mediatexnormal2height.MaxTexNebulaDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexnormal2height.MinTexNebulaDim, mediatexnormal2height.MaxTexNebulaDim)
	fs.StringVar(&presetStr, "style", mediatexnormal2height.DefaultTexNebulaPreset+tnblNebSuffix, "cosmic palette `style` ("+strings.Join(tnblNebStyles(), ", ")+")")
	fs.Float64Var(&starDensity, "star-density", mediatexnormal2height.DefaultTexNebulaStarDensity, fmt.Sprintf("starfield density `multiplier` (%g..%g; 0 disables stars)", mediatexnormal2height.MinTexNebulaStarDensity, mediatexnormal2height.MaxTexNebulaStarDensity))
	fs.Float64Var(&nebulaStrength, "nebula-strength", mediatexnormal2height.DefaultTexNebulaStrength, fmt.Sprintf("nebula cloud brightness `multiplier` (%g..%g; 0 disables nebula)", mediatexnormal2height.MinTexNebulaStrength, mediatexnormal2height.MaxTexNebulaStrength))
	fs.BoolVar(&equirect, "equirect", mediatexnormal2height.DefaultTexNebulaEquirect, "evaluate 3D unit-sphere clouds for pinch-free 2:1 equirectangular skyboxes (false for periodic 2D tiling)")
	fs.Int64Var(&seed, "seed", mediatexnormal2height.DefaultTexNebulaSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex sky takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("gen tex sky requires -o <output.png>")
		}
		if width < mediatexnormal2height.MinTexNebulaDim || width > mediatexnormal2height.MaxTexNebulaDim {
			return clikit.Usagef("-width must be between %d and %d, got %d", mediatexnormal2height.MinTexNebulaDim, mediatexnormal2height.MaxTexNebulaDim, width)
		}
		if height < mediatexnormal2height.MinTexNebulaDim || height > mediatexnormal2height.MaxTexNebulaDim {
			return clikit.Usagef("-height must be between %d and %d, got %d", mediatexnormal2height.MinTexNebulaDim, mediatexnormal2height.MaxTexNebulaDim, height)
		}
		preset, err := mediatexnormal2height.ParseTexNebulaPreset(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(presetStr)), tnblNebSuffix))
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if math.IsNaN(starDensity) || math.IsInf(starDensity, 0) ||
			starDensity < mediatexnormal2height.MinTexNebulaStarDensity || starDensity > mediatexnormal2height.MaxTexNebulaStarDensity {
			return clikit.Usagef("-star-density must be between %g and %g, got %v",
				mediatexnormal2height.MinTexNebulaStarDensity, mediatexnormal2height.MaxTexNebulaStarDensity, starDensity)
		}
		if math.IsNaN(nebulaStrength) || math.IsInf(nebulaStrength, 0) ||
			nebulaStrength < mediatexnormal2height.MinTexNebulaStrength || nebulaStrength > mediatexnormal2height.MaxTexNebulaStrength {
			return clikit.Usagef("-nebula-strength must be between %g and %g, got %v",
				mediatexnormal2height.MinTexNebulaStrength, mediatexnormal2height.MaxTexNebulaStrength, nebulaStrength)
		}

		opts := mediatexnormal2height.TexNebulaOptions{
			Width:          width,
			Height:         height,
			Preset:         preset,
			StarDensity:    starDensity,
			NebulaStrength: nebulaStrength,
			Equirect:       equirect,
			Seed:           seed,
		}

		report, err := mediatexnormal2height.TexNebulaFile(outPath, opts)
		if err != nil {
			return err
		}

		report.Preset += tnblNebSuffix
		doc := tnblNebResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texsky"},
			TexNebulaReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, equirect=%t, stars=%d, seed=%d, meanLuma=%.4f, peakLuma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Equirect,
				report.StarCount, report.Seed, report.MeanLuma, report.PeakLuma)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
