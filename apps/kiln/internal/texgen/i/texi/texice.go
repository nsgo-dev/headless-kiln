package texi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexiceCommand = &clikit.Command{
	Name:    "texice",
	Summary: "Synthesize seamless tileable procedural glacial ice, window frost crystals, frozen lake cracks and sastrugi snow crust, or five PBR maps of glacier walls, blue ice, crevasses, frozen lakes, black ice, permafrost and sastrugi",
	Define:  ticeDefine,
	Out:     clikit.OutByStyle,
}

type ticeResult struct {
	clikit.Result
	mediatexmagic.TexIceReport
}

func ticeDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		scale        int
		cracks       float64
		frost        float64
		depthColor   string
		surfaceColor string
		heightMap    bool
		seed         int64
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexmagic.DefaultTexIceWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexmagic.MinTexIceDim, mediatexmagic.MaxTexIceDim))
	fs.IntVar(&height, "height", mediatexmagic.DefaultTexIceHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexmagic.MinTexIceDim, mediatexmagic.MaxTexIceDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexmagic.MinTexIceDim, mediatexmagic.MaxTexIceDim)
	fs.StringVar(&modeStr, "style", string(mediatexmagic.DefaultTexIceMode), "ice `style` ("+strings.Join(mediatexmagic.ListTexIceModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexmagic.DefaultTexIceScale, fmt.Sprintf("integer periodic cell `frequency` for seamless tiling (%d..%d)", mediatexmagic.MinTexIceScale, mediatexmagic.MaxTexIceScale))
	fs.Float64Var(&cracks, "cracks", mediatexmagic.DefaultTexIceCracks, fmt.Sprintf("fracture and fissure `density` (%g..%g)", mediatexmagic.MinTexIceCracks, mediatexmagic.MaxTexIceCracks))
	fs.Float64Var(&frost, "frost", mediatexmagic.DefaultTexIceFrost, fmt.Sprintf("surface frost and snow dusting `intensity` (%g..%g)", mediatexmagic.MinTexIceFrost, mediatexmagic.MaxTexIceFrost))
	fs.StringVar(&depthColor, "depth-color", "", "deep ice or water `#RRGGBB` hex color override (defaults to mode palette)")
	fs.StringVar(&surfaceColor, "surface-color", "", "bright frost or fracture `#RRGGBB` hex color override (defaults to mode palette)")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/roughness map instead of albedo RGB")
	fs.Int64Var(&seed, "seed", mediatexmagic.DefaultTexIceSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output ice texture PNG `file`; with a style other than "+strings.Join(mediatexmagic.ListTexIceModes(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", ticglVariant, ticrkVariant, tglcrVariant)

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
			return clikit.Usagef("gen tex ice takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex ice requires -o <output.png>")
		}

		mode, err := mediatexmagic.ParseTexIceMode(modeStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexmagic.ListTexIceModes(), ticglVariant, ticrkVariant, tglcrVariant), ", "), modeStr)
		}
		if err := ticeCheckIntRange("width", width, mediatexmagic.MinTexIceDim, mediatexmagic.MaxTexIceDim); err != nil {
			return err
		}
		if err := ticeCheckIntRange("height", height, mediatexmagic.MinTexIceDim, mediatexmagic.MaxTexIceDim); err != nil {
			return err
		}
		if err := ticeCheckIntRange("scale", scale, mediatexmagic.MinTexIceScale, mediatexmagic.MaxTexIceScale); err != nil {
			return err
		}
		if err := ticeCheckFloatRange("cracks", cracks, mediatexmagic.MinTexIceCracks, mediatexmagic.MaxTexIceCracks); err != nil {
			return err
		}
		if err := ticeCheckFloatRange("frost", frost, mediatexmagic.MinTexIceFrost, mediatexmagic.MaxTexIceFrost); err != nil {
			return err
		}

		opts := mediatexmagic.TexIceOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Scale:        scale,
			Cracks:       cracks,
			CracksSet:    true,
			Frost:        frost,
			FrostSet:     true,
			DepthColor:   depthColor,
			SurfaceColor: surfaceColor,
			HeightMap:    heightMap,
			Seed:         seed,
		}

		report, err := mediatexmagic.GenerateTexIceFile(out, opts)
		if err != nil {
			return err
		}

		doc := ticeResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texice"},
			TexIceReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, scale=%d, cracks=%.2f, frost=%.2f, heightmap=%t, meanLum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Scale,
				report.Cracks, report.Frost, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ticeCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ticeCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
