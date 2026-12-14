package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texdotsCommand = &command{
	name:    "texdots",
	summary: "Synthesize seamless procedural dot, perforation, raised grip stud, concentric ring, and scatter textures",
	define:  tdotDefine,
}

type tdotResult struct {
	result
	media.TexDotsReport
}

func tdotDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		width       int
		height      int
		patternStr  string
		cols        int
		rows        int
		radius      float64
		softness    float64
		dotColor    string
		bgColor     string
		transparent bool
		heightMap   bool
		seed        int64
		out         string
		asJSON      bool
	)

	fs.IntVar(&width, "width", media.DefaultTexDotsWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexDotsDim, media.MaxTexDotsDim))
	fs.IntVar(&height, "height", media.DefaultTexDotsHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexDotsDim, media.MaxTexDotsDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexDotsPattern), "dot `pattern` ("+strings.Join(media.ListTexDotsPatterns(), ", ")+")")
	fs.IntVar(&cols, "cols", media.DefaultTexDotsCols, fmt.Sprintf("dot grid `columns` across the tile (%d..%d)", media.MinTexDotsGrid, media.MaxTexDotsGrid))
	fs.IntVar(&rows, "rows", media.DefaultTexDotsRows, fmt.Sprintf("dot grid `rows` across the tile (%d..%d; odd counts round up to even for hex-stagger)", media.MinTexDotsGrid, media.MaxTexDotsGrid))
	fs.Float64Var(&radius, "radius", media.DefaultTexDotsRadius, fmt.Sprintf("dot `radius` as a fraction of cell pitch (%g..%g)", media.MinTexDotsRadius, media.MaxTexDotsRadius))
	fs.Float64Var(&softness, "softness", media.DefaultTexDotsSoftness, fmt.Sprintf("anti-alias edge `softness` fraction (%g..%g)", media.MinTexDotsSoftness, media.MaxTexDotsSoftness))
	fs.StringVar(&dotColor, "dot-color", media.DefaultTexDotsDotColor, "dot foreground `#RRGGBB` or `#RRGGBBAA` hex color")
	fs.StringVar(&bgColor, "bg", media.DefaultTexDotsBgColor, "background `#RRGGBB` or `#RRGGBBAA` hex color (ignored with -transparent)")
	fs.BoolVar(&transparent, "transparent", false, "render on a transparent alpha background for UI and decal overlays")
	fs.BoolVar(&heightMap, "heightmap", false, "output a grayscale height/bump map (raised dots bright, background dark)")
	fs.Int64Var(&seed, "seed", media.DefaultTexDotsSeed, "deterministic RNG `seed` for scatter positions and subtle dot-size variation")
	fs.StringVar(&out, "o", "", "output texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texdots takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texdots requires -o <output.png>")
		}

		pattern, err := media.ParseTexDotsPattern(patternStr)
		if err != nil {
			return usagef("-pattern: %v", err)
		}
		if err := tdotCheckIntRange("width", width, media.MinTexDotsDim, media.MaxTexDotsDim); err != nil {
			return err
		}
		if err := tdotCheckIntRange("height", height, media.MinTexDotsDim, media.MaxTexDotsDim); err != nil {
			return err
		}
		if err := tdotCheckIntRange("cols", cols, media.MinTexDotsGrid, media.MaxTexDotsGrid); err != nil {
			return err
		}
		if err := tdotCheckIntRange("rows", rows, media.MinTexDotsGrid, media.MaxTexDotsGrid); err != nil {
			return err
		}
		if err := tdotCheckFloatRange("radius", radius, media.MinTexDotsRadius, media.MaxTexDotsRadius); err != nil {
			return err
		}
		if err := tdotCheckFloatRange("softness", softness, media.MinTexDotsSoftness, media.MaxTexDotsSoftness); err != nil {
			return err
		}

		opts := media.TexDotsOptions{
			Width:       width,
			Height:      height,
			Pattern:     pattern,
			Cols:        cols,
			Rows:        rows,
			Radius:      radius,
			Softness:    softness,
			SoftnessSet: true,
			DotColor:    dotColor,
			BgColor:     bgColor,
			Transparent: transparent,
			HeightMap:   heightMap,
			Seed:        seed,
		}

		report, err := media.GenerateTexDotsFile(out, opts)
		if err != nil {
			return err
		}

		doc := tdotResult{
			result:        result{Version: jsonVersion, Command: "texdots"},
			TexDotsReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, pattern=%s, grid=%dx%d, coverage=%.4f, heightmap=%t, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Cols, report.Rows, report.DotCoverage, report.HeightMap, report.SeamlessEdgeDiff)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tdotCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tdotCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
