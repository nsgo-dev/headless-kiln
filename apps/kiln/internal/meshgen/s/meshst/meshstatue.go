package meshst

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// meshstatueCommand generates procedural RPG monument statue, runic monolith, classical bust,
// temple idol and sword-in-the-stone GLB props.
var MeshstatueCommand = &clikit.Command{
	Name:    "meshstatue",
	Summary: "Generate procedural RPG monument statue, runic monolith, bust, temple idol or sword-in-stone GLB",
	Define:  msttDefine,
}

type msttResult struct {
	clikit.Result
	authorcore.MeshStatueReport
}

func msttDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	defaults := authorcore.DefaultMeshStatueOptions()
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
		fmt.Sprintf("monument `style`: %s; kiln gen mesh monolith is the full version of monolith", strings.Join(authorcore.StatueStyleNames(), ", ")))
	fs.Float64Var(&height, "height", defaults.Height, "total monument height including plinth in `metres`")
	fs.BoolVar(&plinth, "plinth", defaults.Plinth, "include stepped base pedestal under the sculpture")
	fs.BoolVar(&glow, "lit", defaults.Glow, "add subtle emissive glow on runes, eyes or gems")
	fs.Float64Var(&wear, "wear", defaults.Wear, "deterministic weathered stone chipping in `[0, 1]`")
	fs.StringVar(&statueColor, "statue-color", defaults.StatueColor, "statue body sRGB `#RRGGBB` colour")
	fs.StringVar(&plinthColor, "plinth-color", defaults.PlinthColor, "plinth pedestal sRGB `#RRGGBB` colour")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "accent trim and rune sRGB `#RRGGBB` colour")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic weathering `seed`")
	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh statue takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh statue needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style, err := authorcore.ParseStatueStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < authorcore.MinStatueHeight || height > authorcore.MaxStatueHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", authorcore.MinStatueHeight, authorcore.MaxStatueHeight, height)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be in [0, 1], got %v", wear)
		}

		opts := authorcore.MeshStatueOptions{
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

		report, err := authorcore.WriteMeshStatueGLB(outPath, opts)
		if err != nil {
			if strings.Contains(err.Error(), "must be #RRGGBB") || strings.Contains(err.Error(), "invalid hex") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := msttResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "meshstatue",
				Diagnostics: []diag.Diagnostic{},
			},
			MeshStatueReport: report,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s monument statue (height %.2fm, plinth=%t, glow=%t, wear=%.2f, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Style, report.Height, report.Plinth, report.Glow, report.Wear,
				report.Vertices, report.Triangles, report.File, report.Bytes)
		})
	}
}
