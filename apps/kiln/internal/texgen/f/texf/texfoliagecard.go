package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexfoliagecardCommand = &clikit.Command{
	Name:    "texfoliagecard",
	Summary: "Synthesize procedural game foliage cards (branch, fern, grass, pine, vine) with albedo, alpha dilation, mask, normal, and translucency maps, or seasonal RGBA cutout cards (branch, fern, grass tuft, palm, ivy)",
	Define:  tfgcDefine,
}

type tfgcResult struct {
	clikit.Result
	*mediatrimsheet.TexFoliageCardReport
	// Seasonal is the report of a -season card, which takes the place of the card's.
	Seasonal *mediatrimsheet.TexFoliageReport `json:"seasonal,omitempty"`
}

func tfgcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width           int
		height          int
		kindStr         string
		modeStr         string
		density         float64
		dilate          int
		color1          string
		color2          string
		stemColor       string
		seed            int64
		out             string
		outMask         string
		outNormal       string
		outTranslucency string
		asJSON          bool
		season          string
	)

	fs.IntVar(&width, "width", mediatrimsheet.DefaultTexFoliageCardWidth, fmt.Sprintf("output foliage card `width` in pixels (%d..%d)", mediatrimsheet.MinTexFoliageCardDim, mediatrimsheet.MaxTexFoliageCardDim))
	fs.IntVar(&height, "height", mediatrimsheet.DefaultTexFoliageCardHeight, fmt.Sprintf("output foliage card `height` in pixels (%d..%d)", mediatrimsheet.MinTexFoliageCardDim, mediatrimsheet.MaxTexFoliageCardDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatrimsheet.MinTexFoliageCardDim, mediatrimsheet.MaxTexFoliageCardDim)
	fs.StringVar(&kindStr, "kind", string(mediatrimsheet.DefaultTexFoliageCardKind), "foliage card `kind` ("+strings.Join(mediatrimsheet.ListTexFoliageCardKinds(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatrimsheet.DefaultTexFoliageCardMode), "primary output channel `mode` ("+strings.Join(mediatrimsheet.ListTexFoliageCardModes(), ", ")+")")
	fs.Float64Var(&density, "density", mediatrimsheet.DefaultTexFoliageCardDensity, fmt.Sprintf("leaf/blade count `density` multiplier (%g..%g)", mediatrimsheet.MinTexFoliageCardDensity, mediatrimsheet.MaxTexFoliageCardDensity))
	fs.IntVar(&dilate, "dilate", mediatrimsheet.DefaultTexFoliageCardDilate, fmt.Sprintf("RGB edge dilation `pixels` into transparent areas for mipmap fringe prevention (%d..%d)", mediatrimsheet.MinTexFoliageCardDilate, mediatrimsheet.MaxTexFoliageCardDilate))
	fs.StringVar(&color1, "color1", mediatrimsheet.DefaultTexFoliageCardColor1, "base leaf hex RGB `color` (e.g. #2d5a27)")
	fs.StringVar(&color2, "color2", mediatrimsheet.DefaultTexFoliageCardColor2, "tip leaf hex RGB `color` (e.g. #72a83c)")
	fs.StringVar(&stemColor, "stem-color", mediatrimsheet.DefaultTexFoliageCardStemColor, "woody stem hex RGB `color` (e.g. #5a4228)")
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultTexFoliageCardSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "primary output foliage card PNG `file` (required)")
	fs.StringVar(&outMask, "out-mask", "", "optional companion opacity mask PNG `file`")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outTranslucency, "out-translucency", "", "optional companion translucency mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&season, "season", "", "draw a single RGBA alpha-cutout card in this seasonal colour `palette` ("+strings.Join(mediatrimsheet.ListTexFoliageSeasons(), ", ")+") instead, of -kind "+strings.Join(mediatrimsheet.ListTexFoliageTypes(), ", ")+" (branch when unset), with -density as its number of leaves, blades or leaflet pairs (4..128, 18 when unset) and -mode albedo or mask; it takes -width (64..4096), -height and -seed, and none of the card maps' own flags")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex foliagecard takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex foliagecard requires -o <output.png>")
		}

		if strings.TrimSpace(season) != "" {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return tfgcSeasonal(a, set, out, season, kindStr, modeStr, density, width, height, seed, asJSON)
		}
		if err := tfgcCheckIntRange("width", width, mediatrimsheet.MinTexFoliageCardDim, mediatrimsheet.MaxTexFoliageCardDim); err != nil {
			return err
		}
		if err := tfgcCheckIntRange("height", height, mediatrimsheet.MinTexFoliageCardDim, mediatrimsheet.MaxTexFoliageCardDim); err != nil {
			return err
		}
		kind, err := mediatrimsheet.ParseTexFoliageCardKind(kindStr)
		if err != nil {
			return clikit.Usagef("-kind: %v", err)
		}
		mode, err := mediatrimsheet.ParseTexFoliageCardMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tfgcCheckFloatRange("density", density, mediatrimsheet.MinTexFoliageCardDensity, mediatrimsheet.MaxTexFoliageCardDensity); err != nil {
			return err
		}
		if err := tfgcCheckIntRange("dilate", dilate, mediatrimsheet.MinTexFoliageCardDilate, mediatrimsheet.MaxTexFoliageCardDilate); err != nil {
			return err
		}

		opts := mediatrimsheet.TexFoliageCardOptions{
			Width:           width,
			Height:          height,
			Kind:            kind,
			Mode:            mode,
			Density:         density,
			Dilate:          dilate,
			Color1:          color1,
			Color2:          color2,
			StemColor:       stemColor,
			Seed:            seed,
			OutMask:         outMask,
			OutNormal:       outNormal,
			OutTranslucency: outTranslucency,
		}

		report, err := mediatrimsheet.GenerateTexFoliageCardFile(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "invalid hex color") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := tfgcResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "texfoliagecard"},
			TexFoliageCardReport: &report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, kind=%s, mode=%s, elements=%d, coverage=%.4f, dilate=%d)\n",
				report.Output, report.Width, report.Height, report.Kind, report.Mode,
				report.ElementsDrawn, report.AlphaCoverage, report.Dilate)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// tfgcSeasonal writes the -season card, drawn by mediatrimsheet.GenerateTexFoliageFile: -kind names its foliage, -density counts its leaves and -mode mask writes its opacity mask.
func tfgcSeasonal(a *clikit.IO, set map[string]bool, out, season, kindStr, modeStr string, density float64, width, height int, seed int64, asJSON bool) error {
	for _, name := range []string{"dilate", "color1", "color2", "stem-color", "out-mask", "out-normal", "out-translucency"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to a -season card", name)
		}
	}
	kind := mediatrimsheet.DefaultTexFoliageType
	if set["kind"] {
		k, err := mediatrimsheet.ParseTexFoliageType(kindStr)
		if err != nil {
			return clikit.Usagef("-kind: %v", err)
		}
		kind = k
	}
	pal, err := mediatrimsheet.ParseTexFoliageSeason(season)
	if err != nil {
		return clikit.Usagef("-season: %v", err)
	}
	alphaMask := false
	switch strings.ToLower(strings.TrimSpace(modeStr)) {
	case string(mediatrimsheet.TexFoliageCardModeAlbedo):
	case string(mediatrimsheet.TexFoliageCardModeMask):
		alphaMask = true
	default:
		return clikit.Usagef("-mode of a -season card must be albedo or mask, got %q", modeStr)
	}
	leaves := mediatrimsheet.DefaultTexFoliageDensity
	if set["density"] {
		if density != math.Trunc(density) {
			return clikit.Usagef("-density of a -season card is a whole number of leaves, got %g", density)
		}
		leaves = int(density)
	}
	if err := tfgcCheckIntRange("width", width, mediatrimsheet.MinTexFoliageDim, mediatrimsheet.MaxTexFoliageDim); err != nil {
		return err
	}
	if err := tfgcCheckIntRange("height", height, mediatrimsheet.MinTexFoliageDim, mediatrimsheet.MaxTexFoliageDim); err != nil {
		return err
	}
	if err := tfgcCheckIntRange("density", leaves, mediatrimsheet.MinTexFoliageDensity, mediatrimsheet.MaxTexFoliageDensity); err != nil {
		return err
	}
	report, err := mediatrimsheet.GenerateTexFoliageFile(out, mediatrimsheet.TexFoliageOptions{
		Width:     width,
		Height:    height,
		Type:      kind,
		Season:    pal,
		Density:   leaves,
		AlphaMask: alphaMask,
		Seed:      seed,
	})
	if err != nil {
		return err
	}
	doc := tfgcResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "texfoliagecard"}, Seasonal: &report}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, kind=%s, season=%s, leaves=%d, opaque=%.4f, alphaMask=%t)\n",
			report.Output, report.Width, report.Height, report.Type, report.Season,
			report.LeavesDrawn, report.OpaqueFraction, report.AlphaMask)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}

func tfgcCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be in [%d..%d], got %d", name, lo, hi, v)
	}
	return nil
}

func tfgcCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be in [%g..%g], got %g", name, lo, hi, v)
	}
	return nil
}
