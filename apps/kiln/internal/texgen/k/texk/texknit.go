package texk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexknitCommand = &clikit.Command{
	Name:    "texknit",
	Summary: "Synthesize seamless procedural wool sweater knit (stockinette, rib, cable, nordic, and five-map aran-cable, fisherman-rib, fair-isle) and wicker basketweave PBR textures",
	Define:  tkntDefine,
	Out:     clikit.OutByStyle,
}

type tkntResult struct {
	clikit.Result
	mediatexmagic.TexKnitReport
}

func tkntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		styleStr     string
		modeStr      string
		rows         int
		cols         int
		fuzz         float64
		color1       string
		color2       string
		seed         int64
		repeat       int
		wear         float64
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexmagic.DefaultTexKnitWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexmagic.MinTexKnitDim, mediatexmagic.MaxTexKnitDim))
	fs.IntVar(&height, "height", mediatexmagic.DefaultTexKnitHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexmagic.MinTexKnitDim, mediatexmagic.MaxTexKnitDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexmagic.MinTexKnitDim, mediatexmagic.MaxTexKnitDim)
	fs.StringVar(&styleStr, "style", string(mediatexmagic.DefaultTexKnitStyle), "knit or weave `style` ("+strings.Join(mediatexmagic.ListTexKnitStyles(), ", ")+"), or the wool "+strings.Join(tknwlStyleNames, ", ")+", which writes albedo, normal, roughness, ao and height maps; kiln gen tex rattan is the full version of wicker")
	fs.StringVar(&modeStr, "mode", string(mediatexmagic.DefaultTexKnitMode), "primary output channel `mode` ("+strings.Join(mediatexmagic.ListTexKnitModes(), ", ")+")")
	fs.IntVar(&rows, "rows", mediatexmagic.DefaultTexKnitRows, fmt.Sprintf("vertical stitch repeat `rows` across the tile (%d..%d)", mediatexmagic.MinTexKnitGrid, mediatexmagic.MaxTexKnitGrid))
	fs.IntVar(&cols, "cols", mediatexmagic.DefaultTexKnitCols, fmt.Sprintf("horizontal stitch repeat `cols` across the tile (%d..%d)", mediatexmagic.MinTexKnitGrid, mediatexmagic.MaxTexKnitGrid))
	fs.Float64Var(&fuzz, "fuzz", mediatexmagic.DefaultTexKnitFuzz, fmt.Sprintf("yarn micro-fiber fuzz and ply twist `amount` (%g..%g)", mediatexmagic.MinTexKnitFuzz, mediatexmagic.MaxTexKnitFuzz))
	fs.StringVar(&color1, "color1", mediatexmagic.DefaultTexKnitColor1, "primary yarn or reed hex RGB `color` (e.g. #9e382e); with the wool styles, an optional #RRGGBB or #RGB override of the primary yarn")
	fs.StringVar(&color2, "color2", mediatexmagic.DefaultTexKnitColor2, "secondary/accent yarn or weft hex RGB `color` (e.g. #efe6d5)")
	fs.Int64Var(&seed, "seed", mediatexmagic.DefaultTexKnitSeed, fmt.Sprintf("deterministic integer `seed` for yarn fuzz and dye variation (default %d with the wool styles)", tknwlDefaultSeed))
	fs.IntVar(&repeat, "repeat", tknwlDefaultRepeat, fmt.Sprintf("with the wool styles, pattern `repeat` count per tile (%d..%d)", tknwlMinRepeat, tknwlMaxRepeat))
	fs.Float64Var(&wear, "wear", tknwlDefaultWear, fmt.Sprintf("with the wool styles, pilling, fuzz, and fade `wear` intensity (%g..%g)", tknwlMinWear, tknwlMaxWear))
	fs.StringVar(&out, "o", "", "primary output PNG `file`; with the wool styles, "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion yarn-loop-vs-gap mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := clikit.CheckTextureOut(out, tknwlStyleValues[strings.ToLower(strings.TrimSpace(styleStr))] != ""); err != nil {
			return err
		}
		if key := strings.ToLower(strings.TrimSpace(styleStr)); tknwlStyleValues[key] != "" {
			if len(args) != 0 {
				return clikit.Usagef("gen tex knit takes no positional arguments, got %d", len(args))
			}
			if strings.TrimSpace(out) == "" {
				return clikit.Usagef("gen tex knit requires -o <folder or albedo.png> with -style %s", key)
			}
			return tknwlRun(a, set, tknwlStyleValues[key], tknwlArgs{style: key, outDir: strings.TrimSpace(out), size: fs.Lookup("size").Value.String(), tint: color1, repeat: repeat, wear: wear, seed: seed, asJSON: asJSON})
		}
		for _, name := range tknwlOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to the wool styles %s only", name, strings.Join(tknwlStyleNames, ", "))
			}
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex knit takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex knit requires -o <output.png>")
		}

		if err := tkntCheckIntRange("width", width, mediatexmagic.MinTexKnitDim, mediatexmagic.MaxTexKnitDim); err != nil {
			return err
		}
		if err := tkntCheckIntRange("height", height, mediatexmagic.MinTexKnitDim, mediatexmagic.MaxTexKnitDim); err != nil {
			return err
		}
		style, err := mediatexmagic.ParseTexKnitStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v, or one of the wool styles %s", err, strings.Join(tknwlStyleNames, ", "))
		}
		mode, err := mediatexmagic.ParseTexKnitMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tkntCheckIntRange("rows", rows, mediatexmagic.MinTexKnitGrid, mediatexmagic.MaxTexKnitGrid); err != nil {
			return err
		}
		if err := tkntCheckIntRange("cols", cols, mediatexmagic.MinTexKnitGrid, mediatexmagic.MaxTexKnitGrid); err != nil {
			return err
		}
		if err := tkntCheckFloatRange("fuzz", fuzz, mediatexmagic.MinTexKnitFuzz, mediatexmagic.MaxTexKnitFuzz); err != nil {
			return err
		}

		opts := mediatexmagic.TexKnitOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Rows:         rows,
			Cols:         cols,
			Fuzz:         fuzz,
			Color1:       color1,
			Color2:       color2,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := mediatexmagic.GenerateTexKnitFile(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "invalid hex color") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := tkntResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texknit"},
			TexKnitReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, grid=%dx%d, fuzz=%.2f, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Cols, report.Rows, report.Fuzz, report.MeanLuminance, report.MeanRoughness, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tkntCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tkntCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %g", name, lo, hi, v)
	}
	return nil
}
