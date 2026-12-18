package texd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexdamageCommand = &clikit.Command{
	Name:    "texdamage",
	Summary: "Synthesize transparent-background impact decals (bullet hole, scorch, crack, slash, and splatter) with zero-border alpha falloff",
	Define:  tdmgDefine,
}

type tdmgResult struct {
	clikit.Result
	media.TexDamageReport
}

func tdmgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := media.DefaultTexDamageOptions()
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

	fs.StringVar(&outPath, "out", "", "output transparent RGBA PNG `file` (required)")
	fs.IntVar(&size, "size", defaults.Size, fmt.Sprintf("square decal `size` in pixels (%d..%d)", media.MinTexDamageSize, media.MaxTexDamageSize))
	fs.StringVar(&style, "style", defaults.Style, "damage decal `style` ("+strings.Join(media.ListTexDamageStyles(), ", ")+")")
	fs.Float64Var(&intensity, "intensity", defaults.Intensity, fmt.Sprintf("opacity and density `multiplier` in (0..%g]", media.MaxTexDamageIntensity))
	fs.Float64Var(&radius, "radius", defaults.Radius, fmt.Sprintf("normalized decal spread `radius` in (%g..%g]", media.MinTexDamageRadius, media.MaxTexDamageRadius))
	fs.StringVar(&colorHex, "color", "", "optional `#RRGGBB` primary tint override (e.g. #33cc44)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texdamage takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texdamage requires -out <output.png>")
		}
		if size < media.MinTexDamageSize || size > media.MaxTexDamageSize {
			return clikit.Usagef("-size must be in [%d, %d], got %d", media.MinTexDamageSize, media.MaxTexDamageSize, size)
		}
		normStyle, err := media.ParseTexDamageStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %s", strings.TrimPrefix(err.Error(), "media: "))
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity <= 0 || intensity > media.MaxTexDamageIntensity {
			return clikit.Usagef("-intensity must be in (0, %g], got %v", media.MaxTexDamageIntensity, intensity)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= media.MinTexDamageRadius || radius > media.MaxTexDamageRadius {
			return clikit.Usagef("-radius must be in (%g, %g], got %v", media.MinTexDamageRadius, media.MaxTexDamageRadius, radius)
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

		opts := media.TexDamageOptions{
			Size:      size,
			Style:     normStyle,
			Intensity: intensity,
			Radius:    radius,
			Color:     strings.TrimSpace(colorHex),
			Seed:      seed,
		}

		report, err := media.TexDamageFile(outPath, opts)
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
