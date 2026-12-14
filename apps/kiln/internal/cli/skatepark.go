package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// skateparkCommand generates procedural urban skatepark, half-pipe, and street-sport prop assets.
var skateparkCommand = &command{
	name:    "skatepark",
	summary: "Generate procedural urban skatepark, half-pipe and street-sport prop assets",
	define:  sktpDefine,
}

type sktpResult struct {
	result
	author.SkateparkReport
}

func sktpDefine(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		kind   string
		width  float64
		depth  float64
		height float64
		seed   int64
		out    string
		asJSON bool
	)

	fs.StringVar(&kind, "kind", string(author.DefaultSkateparkKind),
		fmt.Sprintf("skatepark prop `kind`: %s", strings.Join(author.SkateparkKinds(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses kind default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses kind default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses kind default)")
	fs.Int64Var(&seed, "seed", author.DefaultSkateparkSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("skatepark takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("skatepark needs -o <out.glb>")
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
		if widthExplicit && width <= 0 {
			return usagef("-width must be positive, got %v", width)
		}
		if depthExplicit && depth <= 0 {
			return usagef("-depth must be positive, got %v", depth)
		}
		if heightExplicit && height <= 0 {
			return usagef("-height must be positive, got %v", height)
		}

		opts := author.SkateparkOptions{
			Kind:   author.SkateparkKind(kind),
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		report, err := author.WriteSkateparkGLB(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "unsupported kind") || strings.Contains(err.Error(), "must be positive") {
				return usagef("%v", err)
			}
			return err
		}

		doc := sktpResult{
			result: result{
				Version:     jsonVersion,
				Command:     "skatepark",
				Diagnostics: []diag.Diagnostic{},
			},
			SkateparkReport: report,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s skatepark asset (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Kind, report.Width, report.Depth, report.Height, report.Seed,
				report.Vertices, report.Triangles, report.File, report.Bytes)
		})
	}
}
