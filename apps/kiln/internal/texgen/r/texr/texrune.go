package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexruneCommand = &clikit.Command{
	Name:    "texrune",
	Summary: "Synthesize procedural arcane magic circle, eldritch sigil, sci-fi holo-ring, and alchemy floor rune decals",
	Define:  trunDefine,
}

type trunResult struct {
	clikit.Result
	media.TexRuneReport
}

func trunDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width       int
		height      int
		styleStr    string
		points      int
		lineWidth   float64
		glow        float64
		colorHex    string
		bgHex       string
		transparent bool
		seed        int64
		out         string
		asJSON      bool
	)

	fs.IntVar(&width, "width", media.DefaultTexRuneWidth, fmt.Sprintf("output decal `width` in pixels (%d..%d)", media.MinTexRuneDim, media.MaxTexRuneDim))
	fs.IntVar(&height, "height", media.DefaultTexRuneHeight, fmt.Sprintf("output decal `height` in pixels (%d..%d)", media.MinTexRuneDim, media.MaxTexRuneDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexRuneStyle), "rune decal `style` ("+strings.Join(media.ListTexRuneStyles(), ", ")+")")
	fs.IntVar(&points, "points", media.DefaultTexRunePoints, fmt.Sprintf("inscribed star/polygon symmetry `order` (%d..%d)", media.MinTexRunePoints, media.MaxTexRunePoints))
	fs.Float64Var(&lineWidth, "line-width", media.DefaultTexRuneLineWidth, fmt.Sprintf("primary stroke `thickness` in pixels (%g..%g)", media.MinTexRuneLineWidth, media.MaxTexRuneLineWidth))
	fs.Float64Var(&glow, "glow", media.DefaultTexRuneGlow, fmt.Sprintf("soft outer emissive glow halo `radius` in pixels (%g..%g)", media.MinTexRuneGlow, media.MaxTexRuneGlow))
	fs.StringVar(&colorHex, "color", media.DefaultTexRuneColor, "emissive rune `#RRGGBB` hex color (hot white core with tinted glow)")
	fs.StringVar(&bgHex, "bg", media.DefaultTexRuneBgColor, "background `#RRGGBB` hex color used when -transparent=false")
	fs.BoolVar(&transparent, "transparent", media.DefaultTexRuneTransparent, "transparent alpha background for floor decals (false renders opaque background for additive blending)")
	fs.Int64Var(&seed, "seed", media.DefaultTexRuneSeed, "deterministic RNG `seed` for procedural rune glyphs and arc gaps")
	fs.StringVar(&out, "o", "", "output rune decal PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texrune takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texrune requires -o <output.png>")
		}

		style, err := media.ParseTexRuneStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := trunCheckIntRange("width", width, media.MinTexRuneDim, media.MaxTexRuneDim); err != nil {
			return err
		}
		if err := trunCheckIntRange("height", height, media.MinTexRuneDim, media.MaxTexRuneDim); err != nil {
			return err
		}
		if err := trunCheckIntRange("points", points, media.MinTexRunePoints, media.MaxTexRunePoints); err != nil {
			return err
		}
		if err := trunCheckFloatRange("line-width", lineWidth, media.MinTexRuneLineWidth, media.MaxTexRuneLineWidth); err != nil {
			return err
		}
		if err := trunCheckFloatRange("glow", glow, media.MinTexRuneGlow, media.MaxTexRuneGlow); err != nil {
			return err
		}

		opts := media.TexRuneOptions{
			Width:       width,
			Height:      height,
			Style:       style,
			Points:      points,
			LineWidth:   lineWidth,
			Glow:        glow,
			Color:       colorHex,
			BgColor:     bgHex,
			Transparent: transparent,
			Seed:        seed,
		}

		report, err := media.GenerateTexRuneFile(out, opts)
		if err != nil {
			return err
		}

		doc := trunResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texrune"},
			TexRuneReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, points=%d, glyphs=%d, coverage=%.4f, borderMaxAlpha=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Points,
				report.GlyphsDrawn, report.LineCoverage, report.BorderMaxAlpha)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trunCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func trunCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
