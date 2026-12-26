package texd

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// tdmgVariant is the generator kiln gen tex damage ran before it was merged into decal: these values draw what it drew, with the defaults and ranges it had.
var tdmgVariant = clikit.Variant{Command: &clikit.Command{Define: tdmgDefine}, Values: tdmgTypes, Usage: map[string]string{"size": "N within 32..2048 only, as it draws a square, default 256"}}

// tdmgTypes are the -type values of gen tex decal that draw the damage styles of kiln damage's decals, in mediatexdelight's order of those styles.
var tdmgTypes = []string{"bullet-impact", "scorch-halo", "crack", "slash", "blood-splatter"}

type tdmgResult struct {
	clikit.Result
	mediatexdelight.TexDamageReport
}

func tdmgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexdelight.DefaultTexDamageOptions()
	var (
		outPath   string
		style     string
		intensity float64
		radius    float64
		colorHex  string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output transparent RGBA PNG `file` (required)")
	size := clikit.SquareSizeVar(fs, defaults.Size, mediatexdelight.MinTexDamageSize, mediatexdelight.MaxTexDamageSize)
	fs.StringVar(&style, "type", tdmgTypes[0], "damage decal `type` ("+strings.Join(tdmgTypes, ", ")+")")
	fs.Float64Var(&intensity, "intensity", defaults.Intensity, fmt.Sprintf("opacity and density `multiplier` in (0..%g]", mediatexdelight.MaxTexDamageIntensity))
	fs.Float64Var(&radius, "radius", defaults.Radius, fmt.Sprintf("normalized decal spread `radius` in (%g..%g]", mediatexdelight.MinTexDamageRadius, mediatexdelight.MaxTexDamageRadius))
	fs.StringVar(&colorHex, "color", "", "optional `#RRGGBB` primary tint override (e.g. #33cc44)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex decal takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("gen tex decal requires -o <output.png>")
		}
		if err := size.Check(); err != nil {
			return err
		}
		style = strings.ToLower(strings.TrimSpace(style))
		i := slices.Index(tdmgTypes, style)
		if i < 0 {
			return clikit.Usagef("-type must be one of %s, got %q", strings.Join(tdmgTypes, ", "), style)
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
			Size:      size.W,
			Style:     mediatexdelight.ListTexDamageStyles()[i],
			Intensity: intensity,
			Radius:    radius,
			Color:     strings.TrimSpace(colorHex),
			Seed:      seed,
		}

		report, err := mediatexdelight.TexDamageFile(outPath, opts)
		if err != nil {
			return err
		}
		report.Style = style

		doc := tdmgResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texdecal"},
			TexDamageReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, coverage=%.3f, peakAlpha=%d)\n",
				report.Output, report.Size, report.Size, report.Style, report.Coverage, report.PeakAlpha)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
