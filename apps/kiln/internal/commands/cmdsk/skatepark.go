package cmdsk

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// skateparkCommand generates procedural urban skatepark, half-pipe, and street-sport prop assets.
var SkateparkCommand = &clikit.Command{
	Name:    "skatepark",
	Summary: "Generate procedural urban skatepark, half-pipe and street-sport prop assets",
	Define:  sktpDefine,
}

type sktpResult struct {
	clikit.Result
	authorcore.SkateparkReport
}

func sktpDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		kind   string
		width  float64
		depth  float64
		height float64
		seed   int64
		out    string
		asJSON bool
	)

	fs.StringVar(&kind, "type", string(authorcore.DefaultSkateparkKind),
		fmt.Sprintf("skatepark prop `type`: %s; kiln gen mesh skatepark makes one obstacle with its own controls", strings.Join(authorcore.SkateparkKinds(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses type default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses type default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses type default)")
	fs.Int64Var(&seed, "seed", authorcore.DefaultSkateparkSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("skatepark takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("skatepark needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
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
			return clikit.Usagef("-width must be positive, got %v", width)
		}
		if depthExplicit && depth <= 0 {
			return clikit.Usagef("-depth must be positive, got %v", depth)
		}
		if heightExplicit && height <= 0 {
			return clikit.Usagef("-height must be positive, got %v", height)
		}

		opts := authorcore.SkateparkOptions{
			Kind:   authorcore.SkateparkKind(kind),
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		report, err := authorcore.WriteSkateparkGLB(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "unsupported kind") || strings.Contains(err.Error(), "must be positive") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := sktpResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "skatepark",
				Diagnostics: []diag.Diagnostic{},
			},
			SkateparkReport: report,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s skatepark asset (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Kind, report.Width, report.Depth, report.Height, report.Seed,
				report.Vertices, report.Triangles, report.File, report.Bytes)
		})
	}
}
