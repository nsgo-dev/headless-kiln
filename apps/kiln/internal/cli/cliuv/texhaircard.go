package cliuv

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexhaircardCommand = &cliassemble2.Command{
	Name:    "texhaircard",
	Summary: "Render clumped, kinked hair strands into a tiled hair-card atlas with alpha, depth, root-to-tip, strand ID and flow maps",
	Define:  thcDefine,
}

type ThcResult struct {
	clicore.JSONResult
	mediatrimsheet.TexHairCardReport
}

func thcDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	o := mediatrimsheet.TexHairCardOptions{}
	var out string
	var asJSON bool
	fs.IntVar(&o.Width, "width", mediatrimsheet.DefaultTexHairCardWidth, fmt.Sprintf("atlas `width` in pixels (%d..%d)", mediatrimsheet.MinTexHairCardDim, mediatrimsheet.MaxTexHairCardDim))
	fs.IntVar(&o.Height, "height", mediatrimsheet.DefaultTexHairCardHeight, fmt.Sprintf("atlas `height` in pixels (%d..%d)", mediatrimsheet.MinTexHairCardDim, mediatrimsheet.MaxTexHairCardDim))
	sizeFlag := clikit.AddSizeFlag(fs, &o.Width, &o.Height, mediatrimsheet.MinTexHairCardDim, mediatrimsheet.MaxTexHairCardDim)
	fs.IntVar(&o.Tiles, "tiles", mediatrimsheet.DefaultTexHairCardTiles, fmt.Sprintf("equal-width strand tiles `N` side by side (%d..%d); pass the same N to haircard -atlas-tiles", mediatrimsheet.MinTexHairCardTiles, mediatrimsheet.MaxTexHairCardTiles))
	fs.IntVar(&o.Strands, "strands", mediatrimsheet.DefaultTexHairCardStrands, fmt.Sprintf("strands `N` per tile (%d..%d)", mediatrimsheet.MinTexHairCardStrands, mediatrimsheet.MaxTexHairCardStrands))
	fs.IntVar(&o.Clumps, "clumps", mediatrimsheet.DefaultTexHairCardClumps, fmt.Sprintf("clumps `N` per tile (%d..%d)", mediatrimsheet.MinTexHairCardClumps, mediatrimsheet.MaxTexHairCardClumps))
	fs.Float64Var(&o.Clump, "clump", mediatrimsheet.DefaultTexHairCardClump, "how far strand tips pull onto their clump centre, `0..1`")
	fs.Float64Var(&o.Kink, "kink", mediatrimsheet.DefaultTexHairCardKink, "wave amplitude as a share of the tile width, `0..1`")
	fs.Float64Var(&o.KinkFreq, "kink-freq", mediatrimsheet.DefaultTexHairCardKinkFreq, fmt.Sprintf("waves `N` along a strand (0..%g)", mediatrimsheet.MaxTexHairCardKinkFreq))
	fs.Float64Var(&o.Roughness, "roughness", mediatrimsheet.DefaultTexHairCardRoughness, "per-strand frizz, `0..1`")
	fs.Float64Var(&o.LengthVar, "length-var", mediatrimsheet.DefaultTexHairCardLengthVar, "random strand shortening, `0..1` of the full length")
	fs.Float64Var(&o.Thickness, "thickness", mediatrimsheet.DefaultTexHairCardThickness, fmt.Sprintf("root strand width in `pixels` (%g..%g)", mediatrimsheet.MinTexHairCardThickness, mediatrimsheet.MaxTexHairCardThickness))
	fs.Float64Var(&o.Taper, "taper", mediatrimsheet.DefaultTexHairCardTaper, "tip width as a share of the root width, `0..1`")
	fs.Float64Var(&o.Jitter, "jitter", mediatrimsheet.DefaultTexHairCardJitter, "per-strand brightness variation, `0..1`")
	fs.IntVar(&o.Dilate, "dilate", mediatrimsheet.DefaultTexHairCardDilate, fmt.Sprintf("albedo RGB bleed into transparent `pixels` against mipmap fringes (0..%d)", mediatrimsheet.MaxTexHairCardDilate))
	fs.StringVar(&o.RootColor, "root-color", mediatrimsheet.DefaultTexHairCardRootColor, "strand root sRGB `#rrggbb`")
	fs.StringVar(&o.TipColor, "tip-color", mediatrimsheet.DefaultTexHairCardTipColor, "strand tip sRGB `#rrggbb`")
	fs.Int64Var(&o.Seed, "seed", mediatrimsheet.DefaultTexHairCardSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output RGBA albedo PNG `file` (required)")
	fs.StringVar(&o.OutAlpha, "out-alpha", "", "optional greyscale coverage PNG `file`")
	fs.StringVar(&o.OutDepth, "out-depth", "", "optional depth PNG `file`, white for the nearest strand")
	fs.StringVar(&o.OutRootTip, "out-root-tip", "", "optional PNG `file` black at strand roots and white at tips")
	fs.StringVar(&o.OutID, "out-id", "", "optional per-strand random grey ID PNG `file`")
	fs.StringVar(&o.OutFlow, "out-flow", "", "optional strand-direction flow PNG `file` (RG = 0.5 + 0.5 * image-space direction)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clicore.Usagef("gen tex haircard takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("gen tex haircard requires -o <atlas.png>")
		}
		report, err := mediatrimsheet.GenerateTexHairCardFile(out, o)
		if err != nil {
			if strings.Contains(err.Error(), "must be") || strings.Contains(err.Error(), "invalid hex") || strings.Contains(err.Error(), "too narrow") {
				return clicore.Usagef("%v", err)
			}
			return err
		}
		doc := ThcResult{
			JSONResult:        clicore.JSONResult{Version: clicore.JsonVersion, Command: "texhaircard"},
			TexHairCardReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %d tiles, %d strands, coverage=%.4f)\n",
				report.Output, report.Width, report.Height, len(report.Tiles), report.StrandsDrawn, report.AlphaCoverage)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
