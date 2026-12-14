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

// vikingCommand generates procedural Norse Viking longhouse, mead hall, and runestone prop assets.
var vikingCommand = &command{
	name:    "viking",
	summary: "Generate procedural Norse Viking longhouse, mead hall and runestone prop assets",
	define:  vkngDefine,
}

type vkngResult struct {
	result
	author.VikingReport
}

func vkngDefine(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		kind   string
		width  float64
		depth  float64
		height float64
		seed   int64
		out    string
		asJSON bool
	)

	fs.StringVar(&kind, "kind", string(author.DefaultVikingKind),
		fmt.Sprintf("Viking prop `kind`: %s", strings.Join(author.VikingKindNames(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.Int64Var(&seed, "seed", author.DefaultVikingSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("viking takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("viking needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		var (
			widthExplicit  bool
			depthExplicit  bool
			heightExplicit bool
		)
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthExplicit = true
			case "depth":
				depthExplicit = true
			case "height":
				heightExplicit = true
			}
		})
		if widthExplicit && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return usagef("-width must be positive, got %v", width)
		}
		if depthExplicit && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return usagef("-depth must be positive, got %v", depth)
		}
		if heightExplicit && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return usagef("-height must be positive, got %v", height)
		}

		opts := author.VikingOptions{
			Kind:   author.VikingKind(kind),
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		report, err := author.WriteVikingGLB(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "unsupported viking kind") || strings.Contains(err.Error(), "must be positive") {
				return usagef("%v", err)
			}
			return err
		}

		doc := vkngResult{
			result: result{
				Version:     jsonVersion,
				Command:     "viking",
				Diagnostics: []diag.Diagnostic{},
			},
			VikingReport: report,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s viking prop (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Kind, report.Width, report.Depth, report.Height, report.Seed,
				report.Vertices, report.Triangles, report.File, report.Bytes)
		})
	}
}
