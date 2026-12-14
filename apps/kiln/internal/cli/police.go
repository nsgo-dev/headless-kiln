package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// policeCommand generates procedural police precinct, detective office, and
// evidence room prop assets.
var policeCommand = &command{
	name:    "police",
	summary: "Generate procedural police precinct, detective office and evidence room prop assets",
	define:  polcDefine,
}

type polcResult struct {
	result
	Kind        author.PoliceKind `json:"kind"`
	Width       float64           `json:"width"`
	Depth       float64           `json:"depth"`
	Height      float64           `json:"height"`
	Seed        int64             `json:"seed"`
	File        string            `json:"file"`
	Bytes       int               `json:"bytes"`
	Meshes      int               `json:"meshes"`
	Materials   []string          `json:"materials"`
	Vertices    int               `json:"vertices"`
	Triangles   int               `json:"triangles"`
	Bounds      scene.Box         `json:"bounds"`
	HasUVs      bool              `json:"hasUVs"`
	HasTangents bool              `json:"hasTangents"`
}

func polcDefine(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		kind   string
		width  float64
		depth  float64
		height float64
		seed   int64
		out    string
		asJSON bool
	)

	fs.StringVar(&kind, "kind", string(author.DefaultPoliceKind),
		fmt.Sprintf("police precinct prop `kind`: %s", strings.Join(author.PoliceKinds(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.Int64Var(&seed, "seed", author.DefaultPoliceSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("police takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("police needs -o <out.glb>")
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

		opts := author.PoliceOptions{
			Kind:   author.PoliceKind(kind),
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		report, nBytes, err := author.WritePoliceGLB(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "unsupported police prop kind") ||
				strings.Contains(err.Error(), "must be positive") {
				return usagef("%v", err)
			}
			return err
		}

		doc := polcResult{
			result: result{
				Version:     jsonVersion,
				Command:     "police",
				Diagnostics: []diag.Diagnostic{},
			},
			Kind:        report.Kind,
			Width:       report.Width,
			Depth:       report.Depth,
			Height:      report.Height,
			Seed:        report.Seed,
			File:        out,
			Bytes:       nBytes,
			Meshes:      report.Meshes,
			Materials:   report.Materials,
			Vertices:    report.Vertices,
			Triangles:   report.Triangles,
			Bounds:      report.Bounds,
			HasUVs:      report.HasUVs,
			HasTangents: report.HasTangents,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s police prop (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Kind, report.Width, report.Depth, report.Height, report.Seed, report.Vertices, report.Triangles, out, nBytes)
		})
	}
}
