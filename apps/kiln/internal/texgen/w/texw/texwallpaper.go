package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexwallpaperCommand = &clikit.Command{
	Name:    "texwallpaper",
	Summary: "Synthesize seamless procedural embossed interior wallpaper PBR maps (damask, artdeco, stripes, seigaiha, trellis)",
	Define:  twlpDefine,
}

type twlpResult struct {
	clikit.Result
	media.TexWallpaperReport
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

	fs.StringVar(&out, "o", "", "output primary wallpaper PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional extra grayscale metallic mask PNG `file`")
	fs.IntVar(&width, "width", media.DefaultTexWallpaperWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexWallpaperDim, media.MaxTexWallpaperDim))
	fs.IntVar(&height, "height", media.DefaultTexWallpaperHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexWallpaperDim, media.MaxTexWallpaperDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexWallpaperPattern), "wallpaper motif `pattern` ("+strings.Join(media.ListTexWallpaperPatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexWallpaperMode), "primary output `mode` ("+strings.Join(media.ListTexWallpaperModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexWallpaperScale, fmt.Sprintf("motif tile repeat `count` (%d..%d)", media.MinTexWallpaperScale, media.MaxTexWallpaperScale))
	fs.Float64Var(&age, "age", media.DefaultTexWallpaperAge, fmt.Sprintf("antique yellowing, damp stain, and wear `intensity` (%g..%g)", media.MinTexWallpaperAge, media.MaxTexWallpaperAge))
	fs.StringVar(&bgColor, "bg-color", media.DefaultTexWallpaperBgColor, "base paper `#RRGGBB` hex color")
	fs.StringVar(&patternColor, "pattern-color", media.DefaultTexWallpaperPatternColor, "embossed motif `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexWallpaperSeed, "deterministic integer `seed` for fiber grain and aging")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texwallpaper takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texwallpaper requires -o <output.png>")
		}

		pattern, err := media.ParseTexWallpaperPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := media.ParseTexWallpaperMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := twlpCheckIntRange("width", width, media.MinTexWallpaperDim, media.MaxTexWallpaperDim); err != nil {
			return err
		}
		if err := twlpCheckIntRange("height", height, media.MinTexWallpaperDim, media.MaxTexWallpaperDim); err != nil {
			return err
		}
		if err := twlpCheckIntRange("scale", scale, media.MinTexWallpaperScale, media.MaxTexWallpaperScale); err != nil {
			return err
		}
		if err := twlpCheckFloatRange("age", age, media.MinTexWallpaperAge, media.MaxTexWallpaperAge); err != nil {
			return err
		}

		opts := media.TexWallpaperOptions{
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

		report, err := media.GenerateTexWallpaperFile(out, opts)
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
