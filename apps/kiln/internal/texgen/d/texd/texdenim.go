package texd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

var TexdenimCommand = &clikit.Command{
	Name:    "texdenim",
	Summary: "Synthesize seamless procedural denim twill, duck canvas, ripstop cloth, herringbone tweed and burlap, or five PBR maps of raw indigo, stone-washed, charcoal workwear, selvedge and faded denim and duck canvas",
	Define:  tdnmDefine,
	Out:     clikit.OutByStyle,
}

type tdnmResult struct {
	clikit.Result
	mediacore.TexDenimReport
}

// tdnmVariants are the generators merged into gen tex denim.
var tdnmVariants = []clikit.Variant{tdnmtVariant, tdnmfVariant}

func tdnmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		width        int
		height       int
		styleStr     string
		modeStr      string
		scale        int
		wear         float64
		warpColor    string
		weftColor    string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary woven textile PNG `file`; with a style other than "+strings.Join(mediacore.ListTexDenimStyles(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale weave heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale warp/weft or yarn/gap mask PNG `file`")
	fs.IntVar(&width, "width", mediacore.DefaultTexDenimWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediacore.MinTexDenimDim, mediacore.MaxTexDenimDim))
	fs.IntVar(&height, "height", mediacore.DefaultTexDenimHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediacore.MinTexDenimDim, mediacore.MaxTexDenimDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediacore.MinTexDenimDim, mediacore.MaxTexDenimDim)
	fs.StringVar(&styleStr, "style", string(mediacore.DefaultTexDenimStyle), "woven textile `style` ("+strings.Join(mediacore.ListTexDenimStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediacore.DefaultTexDenimMode), "primary output `mode` ("+strings.Join(mediacore.ListTexDenimModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediacore.TwillTexDenimScale, fmt.Sprintf("thread repeat `frequency` across the tile (%d..%d); with a style other than denim default %d", mediacore.MinTexDenimScale, mediacore.MaxTexDenimScale, mediacore.DefaultTexDenimScale))
	fs.Float64Var(&wear, "wear", mediacore.DefaultTexDenimWear, fmt.Sprintf("stonewash fading and fuzz distress `intensity` (%g..%g)", mediacore.MinTexDenimWear, mediacore.MaxTexDenimWear))
	fs.StringVar(&warpColor, "warp-color", "", "warp yarn `#RRGGBB` hex color (defaults per style)")
	fs.StringVar(&weftColor, "weft-color", "", "weft yarn `#RRGGBB` hex color (defaults per style)")
	fs.Int64Var(&seed, "seed", mediacore.DefaultTexDenimSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tdnmVariants...)
	fs.Lookup("style").Usage += "; indigo and the styles after it write a normal map too; kiln gen tex canvas, burlap and herringbone are the full versions of canvas, burlap and tweed, and kiln gen tex kevlarweave makes ripstop nylon as five PBR maps"

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := clikit.CheckTextureOut(out, false); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex denim takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex denim requires -o <output.png>")
		}

		style, err := mediacore.ParseTexDenimStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediacore.ListTexDenimStyles(), tdnmVariants...), ", "), styleStr)
		}
		mode, err := mediacore.ParseTexDenimMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tdnmCheckIntRange("width", width, mediacore.MinTexDenimDim, mediacore.MaxTexDenimDim); err != nil {
			return err
		}
		if err := tdnmCheckIntRange("height", height, mediacore.MinTexDenimDim, mediacore.MaxTexDenimDim); err != nil {
			return err
		}
		if err := tdnmCheckIntRange("scale", scale, mediacore.MinTexDenimScale, mediacore.MaxTexDenimScale); err != nil {
			return err
		}
		if err := tdnmCheckFloatRange("wear", wear, mediacore.MinTexDenimWear, mediacore.MaxTexDenimWear); err != nil {
			return err
		}

		given := false
		fs.Visit(func(f *flag.Flag) { given = given || f.Name == "scale" })
		if !given && style != mediacore.TexDenimStyleDenim {
			scale = mediacore.DefaultTexDenimScale
		}

		opts := mediacore.TexDenimOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Scale:        scale,
			Wear:         wear,
			WarpColor:    warpColor,
			WeftColor:    weftColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := mediacore.GenerateTexDenimFile(out, opts)
		if err != nil {
			return err
		}

		doc := tdnmResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texdenim"},
			TexDenimReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, scale=%d, wear=%.2f, rough=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Scale, report.Wear, report.MeanRoughness, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tdnmCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tdnmCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
