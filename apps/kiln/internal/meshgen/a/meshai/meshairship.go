package meshai

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// meshairshipCommand generates procedural steampunk zeppelin, fantasy sky-galleon,
// hot-air balloon, advertising blimp and sci-fi hover carrier GLB sky-vehicles.
var MeshairshipCommand = &clikit.Command{
	Name:    "meshairship",
	Summary: "Generate procedural steampunk zeppelin, sky-galleon, hot-air balloon, blimp or hover carrier GLB",
	Define:  mashDefine,
}

type mashResult struct {
	clikit.Result
	authormeshbathtub.MeshAirshipReport
}

func mashDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	defaults := authormeshbathtub.DefaultMeshAirshipOptions()
	var (
		styleStr     string
		length       float64
		glow         bool
		hullColor    string
		gondolaColor string
		trimColor    string
		seed         int64
		outPath      string
		asJSON       bool
	)

	fs.StringVar(&styleStr, "style", string(defaults.Style),
		fmt.Sprintf("airship `style`: %s; kiln gen mesh zeppelin is the full version of zeppelin, kiln gen mesh hotairballoon of balloon and kiln gen mesh blimp of blimp", strings.Join(authormeshbathtub.AirshipStyleNames(), ", ")))
	fs.Float64Var(&length, "length", defaults.Length, "overall ship length in `metres` (or total height, default 12.0, for balloon)")
	fs.BoolVar(&glow, "lit", defaults.Glow, "illuminate cabin windows, billboards, burner flame or thrusters (defaults true for blimp/carrier)")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "envelope or primary hull sRGB `#RRGGBB` colour")
	fs.StringVar(&gondolaColor, "gondola-color", defaults.GondolaColor, "gondola, wooden hull or chassis sRGB `#RRGGBB` colour")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "brass trim, stripes and accent sRGB `#RRGGBB` colour")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh airship takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh airship needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style, err := authormeshbathtub.ParseAirshipStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}

		var lengthSet, glowSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "length":
				lengthSet = true
			case "lit":
				glowSet = true
			}
		})

		effLength := length
		if !lengthSet {
			effLength = authormeshbathtub.DefaultAirshipLengthForStyle(style)
		}
		if math.IsNaN(effLength) || math.IsInf(effLength, 0) || effLength < authormeshbathtub.MinAirshipLength || effLength > authormeshbathtub.MaxAirshipLength {
			return clikit.Usagef("-length must be in [%.1f, %.1f], got %v", authormeshbathtub.MinAirshipLength, authormeshbathtub.MaxAirshipLength, effLength)
		}

		effGlow := glow
		if !glowSet {
			effGlow = authormeshbathtub.DefaultAirshipGlowForStyle(style)
		}

		opts := authormeshbathtub.MeshAirshipOptions{
			Style:        style,
			Length:       effLength,
			Glow:         effGlow,
			HullColor:    hullColor,
			GondolaColor: gondolaColor,
			TrimColor:    trimColor,
			Seed:         seed,
		}

		report, err := authormeshbathtub.WriteMeshAirshipGLB(outPath, opts)
		if err != nil {
			if strings.Contains(err.Error(), "must be #RRGGBB") || strings.Contains(err.Error(), "invalid hex") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mashResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "meshairship",
				Diagnostics: []diag.Diagnostic{},
			},
			MeshAirshipReport: report,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s airship (length %.2fm, glow=%t, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Style, report.Length, report.Glow,
				report.Vertices, report.Triangles, report.File, report.Bytes)
		})
	}
}
