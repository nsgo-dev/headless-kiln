package texd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexdecalCommand = &clikit.Command{
	Name:    "texdecal",
	Summary: "Synthesize alpha-transparent procedural game decals (scorch marks, bullet holes, splatters, puddles, and cracked glass)",
	Define:  tdclDefine,
}

type tdclResult struct {
	clikit.Result
	media.TexDecalReport
}

func tdclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		typeStr   string
		radius    float64
		intensity float64
		detail    int
		colorHex  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexDecalWidth, fmt.Sprintf("output decal `width` in pixels (%d..%d)", media.MinTexDecalDim, media.MaxTexDecalDim))
	fs.IntVar(&height, "height", media.DefaultTexDecalHeight, fmt.Sprintf("output decal `height` in pixels (%d..%d)", media.MinTexDecalDim, media.MaxTexDecalDim))
	fs.StringVar(&typeStr, "type", string(media.DefaultTexDecalType), "game decal `type` ("+strings.Join(media.ListTexDecalTypes(), ", ")+")")
	fs.Float64Var(&radius, "radius", media.DefaultTexDecalRadius, fmt.Sprintf("normalized outer decal `radius` (%g..%g)", media.MinTexDecalRadius, media.MaxTexDecalRadius))
	fs.Float64Var(&intensity, "intensity", media.DefaultTexDecalIntensity, fmt.Sprintf("peak decal opacity `intensity` (%g..%g)", media.MinTexDecalIntensity, media.MaxTexDecalIntensity))
	fs.IntVar(&detail, "detail", media.DefaultTexDecalDetail, fmt.Sprintf("count of radiating rays, crack arms, or satellite droplets (%d..%d)", media.MinTexDecalDetail, media.MaxTexDecalDetail))
	fs.StringVar(&colorHex, "color", "", "optional `#RRGGBB` hex color override (defaults per decal type)")
	fs.Int64Var(&seed, "seed", media.DefaultTexDecalSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output alpha-transparent decal PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texdecal takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texdecal requires -o <output.png>")
		}

		decalType, err := media.ParseTexDecalType(typeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		if err := tdclCheckIntRange("width", width, media.MinTexDecalDim, media.MaxTexDecalDim); err != nil {
			return err
		}
		if err := tdclCheckIntRange("height", height, media.MinTexDecalDim, media.MaxTexDecalDim); err != nil {
			return err
		}
		if err := tdclCheckFloatRange("radius", radius, media.MinTexDecalRadius, media.MaxTexDecalRadius); err != nil {
			return err
		}
		if err := tdclCheckFloatRange("intensity", intensity, media.MinTexDecalIntensity, media.MaxTexDecalIntensity); err != nil {
			return err
		}
		if err := tdclCheckIntRange("detail", detail, media.MinTexDecalDetail, media.MaxTexDecalDetail); err != nil {
			return err
		}

		opts := media.TexDecalOptions{
			Width:     width,
			Height:    height,
			Type:      decalType,
			Radius:    radius,
			Intensity: intensity,
			Detail:    detail,
			Color:     colorHex,
			Seed:      seed,
		}

		report, err := media.GenerateTexDecalFile(out, opts)
		if err != nil {
			return err
		}

		doc := tdclResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texdecal"},
			TexDecalReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, type=%s, radius=%.2f, opaque=%.4f, meanAlpha=%.4f, borderMaxAlpha=%.4f)\n",
				report.Output, report.Width, report.Height, report.Type, report.Radius,
				report.OpaqueFraction, report.MeanAlpha, report.BorderMaxAlpha)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tdclCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tdclCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
