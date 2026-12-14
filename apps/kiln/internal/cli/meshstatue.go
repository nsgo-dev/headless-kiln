package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// meshstatueCommand generates procedural RPG monument statue, runic monolith, classical bust,
// temple idol and sword-in-the-stone GLB props.
var meshstatueCommand = &command{
	name:    "meshstatue",
	summary: "Generate procedural RPG monument statue, runic monolith, bust, temple idol or sword-in-stone GLB",
	define:  msttDefine,
}

type msttResult struct {
	result
	author.MeshStatueReport
}

func msttDefine(a *app, fs *flag.FlagSet) func([]string) error {
	defaults := author.DefaultMeshStatueOptions()
	var (
		styleStr    string
		height      float64
		plinth      bool
		glow        bool
		wear        float64
		statueColor string
		plinthColor string
		accentColor string
		seed        int64
		outPath     string
		asJSON      bool
	)

	fs.StringVar(&styleStr, "style", string(defaults.Style),
		fmt.Sprintf("monument `style`: %s", strings.Join(author.StatueStyleNames(), ", ")))
	fs.Float64Var(&height, "height", defaults.Height, "total monument height including plinth in `metres`")
	fs.BoolVar(&plinth, "plinth", defaults.Plinth, "include stepped base pedestal under the sculpture")
	fs.BoolVar(&glow, "glow", defaults.Glow, "add subtle emissive glow on runes, eyes or gems")
	fs.Float64Var(&wear, "wear", defaults.Wear, "deterministic weathered stone chipping in `[0, 1]`")
	fs.StringVar(&statueColor, "statue-color", defaults.StatueColor, "statue body sRGB `#RRGGBB` colour")
	fs.StringVar(&plinthColor, "plinth-color", defaults.PlinthColor, "plinth pedestal sRGB `#RRGGBB` colour")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "accent trim and rune sRGB `#RRGGBB` colour")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic weathering `seed`")
	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("meshstatue takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshstatue needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return usagef("-o must end in .glb, got %q", outPath)
		}

		style, err := author.ParseStatueStyle(styleStr)
		if err != nil {
			return usagef("-style: %v", err)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < author.MinStatueHeight || height > author.MaxStatueHeight {
			return usagef("-height must be in [%.1f, %.1f], got %v", author.MinStatueHeight, author.MaxStatueHeight, height)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return usagef("-wear must be in [0, 1], got %v", wear)
		}

		opts := author.MeshStatueOptions{
			Style:       style,
			Height:      height,
			Plinth:      plinth,
			Glow:        glow,
			Wear:        wear,
			StatueColor: statueColor,
			PlinthColor: plinthColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		report, err := author.WriteMeshStatueGLB(outPath, opts)
		if err != nil {
			if strings.Contains(err.Error(), "must be #RRGGBB") || strings.Contains(err.Error(), "invalid hex") {
				return usagef("%v", err)
			}
			return err
		}

		doc := msttResult{
			result: result{
				Version:     jsonVersion,
				Command:     "meshstatue",
				Diagnostics: []diag.Diagnostic{},
			},
			MeshStatueReport: report,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s monument statue (height %.2fm, plinth=%t, glow=%t, wear=%.2f, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Style, report.Height, report.Plinth, report.Glow, report.Wear,
				report.Vertices, report.Triangles, report.File, report.Bytes)
		})
	}
}
