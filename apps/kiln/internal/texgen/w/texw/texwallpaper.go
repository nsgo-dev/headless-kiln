package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/p/texpa"
)

var TexwallpaperCommand = &clikit.Command{
	Name:    "texwallpaper",
	Summary: "Synthesize seamless procedural interior wallpaper: embossed damask, art deco, stripes, seigaiha waves and trellis as one PNG and optional companion maps, or a vintage Victorian print and peeling manor wallpaper as five PBR maps",
	Define:  twlpDefine,
	Out:     clikit.OutByStyle,
}

type twlpResult struct {
	clikit.Result
	mediatexwear.TexWallpaperReport
}

func twlpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outHeight    string
		outRoughness string
		outMetallic  string
		width        int
		height       int
		patternStr   string
		modeStr      string
		scale        int
		age          float64
		bgColor      string
		patternColor string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary wallpaper PNG `file`; with -pattern "+strings.Join(clikit.VariantValues(nil, texpa.WallpaperPrints), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional extra grayscale metallic mask PNG `file`")
	fs.IntVar(&width, "width", mediatexwear.DefaultTexWallpaperWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexwear.MinTexWallpaperDim, mediatexwear.MaxTexWallpaperDim))
	fs.IntVar(&height, "height", mediatexwear.DefaultTexWallpaperHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexwear.MinTexWallpaperDim, mediatexwear.MaxTexWallpaperDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexwear.MinTexWallpaperDim, mediatexwear.MaxTexWallpaperDim)
	fs.StringVar(&patternStr, "pattern", string(mediatexwear.DefaultTexWallpaperPattern), "wallpaper motif `pattern` ("+strings.Join(mediatexwear.ListTexWallpaperPatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexwear.DefaultTexWallpaperMode), "primary output `mode` ("+strings.Join(mediatexwear.ListTexWallpaperModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexwear.DefaultTexWallpaperScale, fmt.Sprintf("motif tile repeat `count` (%d..%d)", mediatexwear.MinTexWallpaperScale, mediatexwear.MaxTexWallpaperScale))
	fs.Float64Var(&age, "age", mediatexwear.DefaultTexWallpaperAge, fmt.Sprintf("antique yellowing, damp stain, and wear `intensity` (%g..%g)", mediatexwear.MinTexWallpaperAge, mediatexwear.MaxTexWallpaperAge))
	fs.StringVar(&bgColor, "bg-color", mediatexwear.DefaultTexWallpaperBgColor, "base paper `#RRGGBB` hex color")
	fs.StringVar(&patternColor, "pattern-color", mediatexwear.DefaultTexWallpaperPatternColor, "embossed motif `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediatexwear.DefaultTexWallpaperSeed, "deterministic integer `seed` for fiber grain and aging")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "pattern", texpa.WallpaperPrints)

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
			return clikit.Usagef("gen tex wallpaper takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex wallpaper requires -o <output.png>")
		}

		pattern, err := mediatexwear.ParseTexWallpaperPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexwear.ListTexWallpaperPatterns(), texpa.WallpaperPrints), ", "), patternStr)
		}
		mode, err := mediatexwear.ParseTexWallpaperMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := twlpCheckIntRange("width", width, mediatexwear.MinTexWallpaperDim, mediatexwear.MaxTexWallpaperDim); err != nil {
			return err
		}
		if err := twlpCheckIntRange("height", height, mediatexwear.MinTexWallpaperDim, mediatexwear.MaxTexWallpaperDim); err != nil {
			return err
		}
		if err := twlpCheckIntRange("scale", scale, mediatexwear.MinTexWallpaperScale, mediatexwear.MaxTexWallpaperScale); err != nil {
			return err
		}
		if err := twlpCheckFloatRange("age", age, mediatexwear.MinTexWallpaperAge, mediatexwear.MaxTexWallpaperAge); err != nil {
			return err
		}

		opts := mediatexwear.TexWallpaperOptions{
			Width:        width,
			Height:       height,
			Pattern:      pattern,
			Mode:         mode,
			Scale:        scale,
			Age:          age,
			BgColor:      bgColor,
			PatternColor: patternColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMetallic:  outMetallic,
		}

		report, err := mediatexwear.GenerateTexWallpaperFile(out, opts)
		if err != nil {
			return err
		}

		doc := twlpResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texwallpaper"},
			TexWallpaperReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, mode=%s, scale=%d, age=%.2f, motif=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Mode,
				report.Scale, report.Age, report.MotifFraction, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twlpCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twlpCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
