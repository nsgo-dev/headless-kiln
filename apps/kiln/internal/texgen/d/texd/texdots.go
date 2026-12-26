package texd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexdotsCommand = &clikit.Command{
	Name:    "texdots",
	Summary: "Synthesize seamless procedural dot, perforation, raised grip stud, concentric ring, and scatter textures",
	Define:  tdotDefine,
}

type tdotResult struct {
	clikit.Result
	mediatexfoam.TexDotsReport
}

func tdotDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.IntVar(&width, "width", mediatexfoam.DefaultTexDotsWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexfoam.MinTexDotsDim, mediatexfoam.MaxTexDotsDim))
	fs.IntVar(&height, "height", mediatexfoam.DefaultTexDotsHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexfoam.MinTexDotsDim, mediatexfoam.MaxTexDotsDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexfoam.MinTexDotsDim, mediatexfoam.MaxTexDotsDim)
	fs.StringVar(&patternStr, "pattern", string(mediatexfoam.DefaultTexDotsPattern), "dot `pattern` ("+strings.Join(mediatexfoam.ListTexDotsPatterns(), ", ")+")")
	fs.IntVar(&cols, "cols", mediatexfoam.DefaultTexDotsCols, fmt.Sprintf("dot grid `columns` across the tile (%d..%d)", mediatexfoam.MinTexDotsGrid, mediatexfoam.MaxTexDotsGrid))
	fs.IntVar(&rows, "rows", mediatexfoam.DefaultTexDotsRows, fmt.Sprintf("dot grid `rows` across the tile (%d..%d; odd counts round up to even for hex-stagger)", mediatexfoam.MinTexDotsGrid, mediatexfoam.MaxTexDotsGrid))
	fs.Float64Var(&radius, "radius", mediatexfoam.DefaultTexDotsRadius, fmt.Sprintf("dot `radius` as a fraction of cell pitch (%g..%g)", mediatexfoam.MinTexDotsRadius, mediatexfoam.MaxTexDotsRadius))
	fs.Float64Var(&softness, "softness", mediatexfoam.DefaultTexDotsSoftness, fmt.Sprintf("anti-alias edge `softness` fraction (%g..%g)", mediatexfoam.MinTexDotsSoftness, mediatexfoam.MaxTexDotsSoftness))
	fs.StringVar(&dotColor, "dot-color", mediatexfoam.DefaultTexDotsDotColor, "dot foreground `#RRGGBB` or #RRGGBBAA hex color")
	fs.StringVar(&bgColor, "bg-color", mediatexfoam.DefaultTexDotsBgColor, "background `#RRGGBB` or #RRGGBBAA hex color (ignored with -transparent)")
	fs.BoolVar(&transparent, "transparent", false, "render on a transparent alpha background for UI and decal overlays")
	fs.BoolVar(&heightMap, "heightmap", false, "output a grayscale height/bump map (raised dots bright, background dark)")
	fs.Int64Var(&seed, "seed", mediatexfoam.DefaultTexDotsSeed, "deterministic RNG `seed` for scatter positions and subtle dot-size variation")
	fs.StringVar(&out, "o", "", "output texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex dots takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex dots requires -o <output.png>")
		}

		pattern, err := mediatexfoam.ParseTexDotsPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		if err := tdotCheckIntRange("width", width, mediatexfoam.MinTexDotsDim, mediatexfoam.MaxTexDotsDim); err != nil {
			return err
		}
		if err := tdotCheckIntRange("height", height, mediatexfoam.MinTexDotsDim, mediatexfoam.MaxTexDotsDim); err != nil {
			return err
		}
		if err := tdotCheckIntRange("cols", cols, mediatexfoam.MinTexDotsGrid, mediatexfoam.MaxTexDotsGrid); err != nil {
			return err
		}
		if err := tdotCheckIntRange("rows", rows, mediatexfoam.MinTexDotsGrid, mediatexfoam.MaxTexDotsGrid); err != nil {
			return err
		}
		if err := tdotCheckFloatRange("radius", radius, mediatexfoam.MinTexDotsRadius, mediatexfoam.MaxTexDotsRadius); err != nil {
			return err
		}
		if err := tdotCheckFloatRange("softness", softness, mediatexfoam.MinTexDotsSoftness, mediatexfoam.MaxTexDotsSoftness); err != nil {
			return err
		}

		opts := mediatexfoam.TexDotsOptions{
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

		report, err := mediatexfoam.GenerateTexDotsFile(out, opts)
		if err != nil {
			return err
		}

		doc := tdotResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texdots"},
			TexDotsReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, grid=%dx%d, coverage=%.4f, heightmap=%t, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Cols, report.Rows, report.DotCoverage, report.HeightMap, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tdotCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tdotCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
