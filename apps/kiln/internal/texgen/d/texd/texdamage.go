package texd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var TexdamageCommand = &clikit.Command{
	Name:    "texdamage",
	Summary: "Synthesize transparent-background impact decals (bullet hole, scorch, crack, slash, and splatter) with zero-border alpha falloff",
	Define:  tdmgDefine,
}

type tdmgResult struct {
	clikit.Result
	mediatexdelight.TexDamageReport
}

func tdmgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexdelight.DefaultTexDamageOptions()
	var (
		outPath   string
		size      int
		style     string
		intensity float64
		radius    float64
		colorHex  string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output transparent RGBA PNG `file` (required)")
	fs.IntVar(&size, "size", defaults.Size, fmt.Sprintf("square decal `size` in pixels (%d..%d)", mediatexdelight.MinTexDamageSize, mediatexdelight.MaxTexDamageSize))
	fs.StringVar(&style, "style", defaults.Style, "damage decal `style` ("+strings.Join(mediatexdelight.ListTexDamageStyles(), ", ")+")")
	fs.Float64Var(&intensity, "intensity", defaults.Intensity, fmt.Sprintf("opacity and density `multiplier` in (0..%g]", mediatexdelight.MaxTexDamageIntensity))
	fs.Float64Var(&radius, "radius", defaults.Radius, fmt.Sprintf("normalized decal spread `radius` in (%g..%g]", mediatexdelight.MinTexDamageRadius, mediatexdelight.MaxTexDamageRadius))
	fs.StringVar(&colorHex, "color", "", "optional `#RRGGBB` primary tint override (e.g. #33cc44)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex damage takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("gen tex damage requires -o <output.png>")
		}
		if size < mediatexdelight.MinTexDamageSize || size > mediatexdelight.MaxTexDamageSize {
			return clikit.Usagef("-size must be in [%d, %d], got %d", mediatexdelight.MinTexDamageSize, mediatexdelight.MaxTexDamageSize, size)
		}
		normStyle, err := mediatexdelight.ParseTexDamageStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %s", strings.TrimPrefix(err.Error(), "media: "))
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity <= 0 || intensity > mediatexdelight.MaxTexDamageIntensity {
			return clikit.Usagef("-intensity must be in (0, %g], got %v", mediatexdelight.MaxTexDamageIntensity, intensity)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= mediatexdelight.MinTexDamageRadius || radius > mediatexdelight.MaxTexDamageRadius {
			return clikit.Usagef("-radius must be in (%g, %g], got %v", mediatexdelight.MinTexDamageRadius, mediatexdelight.MaxTexDamageRadius, radius)
		}
		if c := strings.TrimSpace(colorHex); c != "" {
			if len(c) != 7 || c[0] != '#' {
				return clikit.Usagef("-color must be #RRGGBB, got %q", colorHex)
			}
			for _, ch := range c[1:] {
				if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
					return clikit.Usagef("-color must be #RRGGBB, got %q", colorHex)
				}
			}
		}

		opts := mediatexdelight.TexDamageOptions{
			Size:      size,
			Style:     normStyle,
			Intensity: intensity,
			Radius:    radius,
			Color:     strings.TrimSpace(colorHex),
			Seed:      seed,
		}

		report, err := mediatexdelight.TexDamageFile(outPath, opts)
		if err != nil {
			return err
		}

		doc := tdmgResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texdamage"},
			TexDamageReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, coverage=%.3f, peakAlpha=%d)\n",
				report.Output, report.Size, report.Size, report.Style, report.Coverage, report.PeakAlpha)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
