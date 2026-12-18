package texn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexnebulaCommand = &clikit.Command{
	Name:    "texnebula",
	Summary: "Synthesize procedural 2:1 equirectangular or seamless tileable space skyboxes with starfields and cosmic nebulae",
	Define:  tnblNebDefine,
}

type tnblNebResult struct {
	clikit.Result
	media.TexNebulaReport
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

	fs.StringVar(&outPath, "out", "", "output space skybox PNG `file` (required)")
	fs.IntVar(&width, "width", media.DefaultTexNebulaWidth, fmt.Sprintf("output width in `pixels` (%d..%d)", media.MinTexNebulaDim, media.MaxTexNebulaDim))
	fs.IntVar(&height, "height", media.DefaultTexNebulaHeight, fmt.Sprintf("output height in `pixels` (%d..%d)", media.MinTexNebulaDim, media.MaxTexNebulaDim))
	fs.StringVar(&presetStr, "preset", media.DefaultTexNebulaPreset, "cosmic palette `preset` ("+strings.Join(media.ListTexNebulaPresets(), ", ")+")")
	fs.Float64Var(&starDensity, "star-density", media.DefaultTexNebulaStarDensity, fmt.Sprintf("starfield density `multiplier` (%g..%g; 0 disables stars)", media.MinTexNebulaStarDensity, media.MaxTexNebulaStarDensity))
	fs.Float64Var(&nebulaStrength, "nebula-strength", media.DefaultTexNebulaStrength, fmt.Sprintf("nebula cloud brightness `multiplier` (%g..%g; 0 disables nebula)", media.MinTexNebulaStrength, media.MaxTexNebulaStrength))
	fs.BoolVar(&equirect, "equirect", media.DefaultTexNebulaEquirect, "evaluate 3D unit-sphere clouds for pinch-free 2:1 equirectangular skyboxes (false for periodic 2D tiling)")
	fs.Int64Var(&seed, "seed", media.DefaultTexNebulaSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texnebula takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texnebula requires -out <output.png>")
		}
		if width < media.MinTexNebulaDim || width > media.MaxTexNebulaDim {
			return clikit.Usagef("-width must be between %d and %d, got %d", media.MinTexNebulaDim, media.MaxTexNebulaDim, width)
		}
		if height < media.MinTexNebulaDim || height > media.MaxTexNebulaDim {
			return clikit.Usagef("-height must be between %d and %d, got %d", media.MinTexNebulaDim, media.MaxTexNebulaDim, height)
		}
		preset, err := media.ParseTexNebulaPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if math.IsNaN(starDensity) || math.IsInf(starDensity, 0) ||
			starDensity < media.MinTexNebulaStarDensity || starDensity > media.MaxTexNebulaStarDensity {
			return clikit.Usagef("-star-density must be between %g and %g, got %v",
				media.MinTexNebulaStarDensity, media.MaxTexNebulaStarDensity, starDensity)
		}
		if math.IsNaN(nebulaStrength) || math.IsInf(nebulaStrength, 0) ||
			nebulaStrength < media.MinTexNebulaStrength || nebulaStrength > media.MaxTexNebulaStrength {
			return clikit.Usagef("-nebula-strength must be between %g and %g, got %v",
				media.MinTexNebulaStrength, media.MaxTexNebulaStrength, nebulaStrength)
		}

		opts := media.TexNebulaOptions{
			Width:          width,
			Height:         height,
			Preset:         preset,
			StarDensity:    starDensity,
			NebulaStrength: nebulaStrength,
			Equirect:       equirect,
			Seed:           seed,
		}

		report, err := media.TexNebulaFile(outPath, opts)
		if err != nil {
			return err
		}

		doc := tnblNebResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texnebula"},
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
