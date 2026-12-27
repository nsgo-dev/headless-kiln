package texa

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var TexasphaltCommand = &clikit.Command{
	Name:    "texasphalt",
	Summary: "Synthesize seamless procedural urban asphalt, cracked tarmac, highway, dashed, crosswalk and wet puddle road surfaces, or five PBR maps of striped roads, tar-sealed cracks, patched street, rain-damp oil-sheen parking lot, puddled city street, wet cracked highway and oil slick",
	Define:  taspDefine,
	Out:     clikit.OutByStyle,
}

type taspResult struct {
	clikit.Result
	mediatexdelight.TexAsphaltReport
}

// taspVariants are the generators merged into gen tex asphalt.
var taspVariants = []clikit.Variant{tcrkaVariant, twaspVariant}

func taspDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		width        int
		height       int
		styleStr     string
		modeStr      string
		cracks       float64
		puddles      float64
		wear         float64
		baseColor    string
		paintColor   string
		seed         int64
		repeat       int
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary asphalt PNG `file`; with "+strings.Join(clikit.VariantValues(taspStripeNames, taspVariants...), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale paint-marking and puddle mask PNG `file`")
	fs.IntVar(&width, "width", mediatexdelight.DefaultTexAsphaltWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexdelight.MinTexAsphaltDim, mediatexdelight.MaxTexAsphaltDim))
	fs.IntVar(&height, "height", mediatexdelight.DefaultTexAsphaltHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexdelight.MinTexAsphaltDim, mediatexdelight.MaxTexAsphaltDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexdelight.MinTexAsphaltDim, mediatexdelight.MaxTexAsphaltDim)
	fs.StringVar(&styleStr, "style", string(mediatexdelight.DefaultTexAsphaltStyle), "road surface `style` ("+strings.Join(mediatexdelight.ListTexAsphaltStyles(), ", ")+"), or striped road asphalt that writes five maps: centerline (highway lanes with a yellow centerline), zebra (zebra crosswalk) or parking (parking stall lines)")
	fs.StringVar(&modeStr, "mode", string(mediatexdelight.DefaultTexAsphaltMode), "primary output `mode` ("+strings.Join(mediatexdelight.ListTexAsphaltModes(), ", ")+")")
	fs.Float64Var(&cracks, "cracks", mediatexdelight.DefaultTexAsphaltCracks, fmt.Sprintf("Voronoi fissure road crack `density` (%g..%g)", mediatexdelight.MinTexAsphaltCracks, mediatexdelight.MaxTexAsphaltCracks))
	fs.Float64Var(&puddles, "puddles", mediatexdelight.DefaultTexAsphaltPuddles, fmt.Sprintf("rain puddle wet `coverage` (%g..%g)", mediatexdelight.MinTexAsphaltPuddles, mediatexdelight.MaxTexAsphaltPuddles))
	fs.Float64Var(&wear, "wear", mediatexdelight.DefaultTexAsphaltWear, fmt.Sprintf("paint chipping and tire-track wear `intensity` (%g..%g; %g by default with centerline, zebra and parking)", mediatexdelight.MinTexAsphaltWear, mediatexdelight.MaxTexAsphaltWear, taspsDefaultWear))
	fs.StringVar(&baseColor, "base-color", mediatexdelight.DefaultTexAsphaltBaseColor, "base asphalt `#RRGGBB` hex color")
	fs.StringVar(&paintColor, "paint-color", mediatexdelight.DefaultTexAsphaltPaintColor, "road marking paint `#RRGGBB` hex color (unset by default with centerline, zebra and parking, which pick their own paint)")
	fs.Int64Var(&seed, "seed", mediatexdelight.DefaultTexAsphaltSeed, fmt.Sprintf("deterministic integer `seed` (%d by default with centerline, zebra and parking)", taspsDefaultSeed))
	fs.IntVar(&repeat, "repeat", taspsDefaultRepeat, fmt.Sprintf("with centerline, zebra and parking, lane or stripe pattern `repeats` per tile (%d..%d)", taspsMinRepeat, taspsMaxRepeat))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", taspVariants...)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex asphalt takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex asphalt requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := clikit.CheckTextureOut(out, taspStripeStyles[strings.ToLower(strings.TrimSpace(styleStr))] != ""); err != nil {
			return err
		}
		if key := strings.ToLower(strings.TrimSpace(styleStr)); taspStripeStyles[key] != "" {
			for _, name := range taspOwnOnly {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -style %s", name, key)
				}
			}
			size := &clikit.Size{W: taspsDefaultSize, H: taspsDefaultSize}
			if set["size"] {
				size.W, size.H = width, height
			}
			return taspsRun(a, set, strings.TrimSpace(out), key, size, repeat, paintColor, wear, seed, asJSON)
		}
		if set["repeat"] {
			return clikit.Usagef("-repeat applies to -style %s only", strings.Join(taspStripeNames, ", "))
		}

		style, err := mediatexdelight.ParseTexAsphaltStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(slices.Concat(mediatexdelight.ListTexAsphaltStyles(), taspStripeNames), taspVariants...), ", "), styleStr)
		}
		mode, err := mediatexdelight.ParseTexAsphaltMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := taspCheckIntRange("width", width, mediatexdelight.MinTexAsphaltDim, mediatexdelight.MaxTexAsphaltDim); err != nil {
			return err
		}
		if err := taspCheckIntRange("height", height, mediatexdelight.MinTexAsphaltDim, mediatexdelight.MaxTexAsphaltDim); err != nil {
			return err
		}
		if err := taspCheckFloatRange("cracks", cracks, mediatexdelight.MinTexAsphaltCracks, mediatexdelight.MaxTexAsphaltCracks); err != nil {
			return err
		}
		if err := taspCheckFloatRange("puddles", puddles, mediatexdelight.MinTexAsphaltPuddles, mediatexdelight.MaxTexAsphaltPuddles); err != nil {
			return err
		}
		if err := taspCheckFloatRange("wear", wear, mediatexdelight.MinTexAsphaltWear, mediatexdelight.MaxTexAsphaltWear); err != nil {
			return err
		}

		opts := mediatexdelight.TexAsphaltOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Cracks:       cracks,
			Puddles:      puddles,
			Wear:         wear,
			BaseColor:    baseColor,
			PaintColor:   paintColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := mediatexdelight.GenerateTexAsphaltFile(out, opts)
		if err != nil {
			return err
		}

		doc := taspResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texasphalt"},
			TexAsphaltReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, cracks=%.2f, puddles=%.2f, rough=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Cracks, report.Puddles, report.MeanRoughness, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func taspCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func taspCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
