package texd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var TexdecalCommand = &clikit.Command{
	Name:    "texdecal",
	Summary: "Synthesize one alpha-transparent colour image of a procedural game decal (scorch marks, bullet holes, splatters, puddles, cracks, slashes and cracked glass); kiln gen tex decalgen makes albedo, normal and ORM maps and sheets of decals",
	Define:  tdclDefine,
}

type tdclResult struct {
	clikit.Result
	mediatexdelight.TexDecalReport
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

	fs.IntVar(&width, "width", mediatexdelight.DefaultTexDecalWidth, fmt.Sprintf("output decal `width` in pixels (%d..%d)", mediatexdelight.MinTexDecalDim, mediatexdelight.MaxTexDecalDim))
	fs.IntVar(&height, "height", mediatexdelight.DefaultTexDecalHeight, fmt.Sprintf("output decal `height` in pixels (%d..%d)", mediatexdelight.MinTexDecalDim, mediatexdelight.MaxTexDecalDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexdelight.MinTexDecalDim, mediatexdelight.MaxTexDecalDim)
	fs.StringVar(&typeStr, "type", string(mediatexdelight.DefaultTexDecalType), "game decal `type` ("+strings.Join(mediatexdelight.ListTexDecalTypes(), ", ")+")")
	fs.Float64Var(&radius, "radius", mediatexdelight.DefaultTexDecalRadius, fmt.Sprintf("normalized outer decal `radius` (%g..%g)", mediatexdelight.MinTexDecalRadius, mediatexdelight.MaxTexDecalRadius))
	fs.Float64Var(&intensity, "intensity", mediatexdelight.DefaultTexDecalIntensity, fmt.Sprintf("peak decal opacity `intensity` (%g..%g)", mediatexdelight.MinTexDecalIntensity, mediatexdelight.MaxTexDecalIntensity))
	fs.IntVar(&detail, "detail", mediatexdelight.DefaultTexDecalDetail, fmt.Sprintf("count of radiating rays, crack arms, or satellite droplets (%d..%d)", mediatexdelight.MinTexDecalDetail, mediatexdelight.MaxTexDecalDetail))
	fs.StringVar(&colorHex, "color", "", "optional `#RRGGBB` hex color override (defaults per decal type)")
	fs.Int64Var(&seed, "seed", mediatexdelight.DefaultTexDecalSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output alpha-transparent decal PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "type", tdmgVariant)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex decal takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex decal requires -o <output.png>")
		}

		decalType, err := mediatexdelight.ParseTexDecalType(typeStr)
		if err != nil {
			return clikit.Usagef("-type must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexdelight.ListTexDecalTypes(), tdmgVariant), ", "), typeStr)
		}
		if err := tdclCheckIntRange("width", width, mediatexdelight.MinTexDecalDim, mediatexdelight.MaxTexDecalDim); err != nil {
			return err
		}
		if err := tdclCheckIntRange("height", height, mediatexdelight.MinTexDecalDim, mediatexdelight.MaxTexDecalDim); err != nil {
			return err
		}
		if err := tdclCheckFloatRange("radius", radius, mediatexdelight.MinTexDecalRadius, mediatexdelight.MaxTexDecalRadius); err != nil {
			return err
		}
		if err := tdclCheckFloatRange("intensity", intensity, mediatexdelight.MinTexDecalIntensity, mediatexdelight.MaxTexDecalIntensity); err != nil {
			return err
		}
		if err := tdclCheckIntRange("detail", detail, mediatexdelight.MinTexDecalDetail, mediatexdelight.MaxTexDecalDetail); err != nil {
			return err
		}

		opts := mediatexdelight.TexDecalOptions{
			Width:     width,
			Height:    height,
			Type:      decalType,
			Radius:    radius,
			Intensity: intensity,
			Detail:    detail,
			Color:     colorHex,
			Seed:      seed,
		}

		report, err := mediatexdelight.GenerateTexDecalFile(out, opts)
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
