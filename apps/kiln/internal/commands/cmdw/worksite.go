package cmdw

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// worksiteCommand generates procedural construction site, scaffolding, and heavy-machinery props.
var WorksiteCommand = &clikit.Command{
	Name:    "worksite",
	Summary: "Generate procedural construction site, scaffolding and heavy-machinery prop assets",
	Define:  wrksDefine,
}

type wrksResult struct {
	clikit.Result
	Kind        authormeshdecimate.WorksiteKind `json:"kind"`
	Width       float64                         `json:"width"`
	Depth       float64                         `json:"depth"`
	Height      float64                         `json:"height"`
	Seed        int64                           `json:"seed"`
	File        string                          `json:"file"`
	Bytes       int                             `json:"bytes"`
	Meshes      int                             `json:"meshes"`
	Materials   []string                        `json:"materials"`
	Vertices    int                             `json:"vertices"`
	Triangles   int                             `json:"triangles"`
	Bounds      scenecore4.Box                  `json:"bounds"`
	HasUVs      bool                            `json:"hasUVs"`
	HasTangents bool                            `json:"hasTangents"`
}

func wrksDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		kind   string
		width  float64
		depth  float64
		height float64
		seed   int64
		out    string
		asJSON bool
	)

	fs.StringVar(&kind, "kind", string(authormeshdecimate.DefaultWorksiteKind),
		fmt.Sprintf("construction worksite prop `kind`: %s", strings.Join(authormeshdecimate.WorksiteKindNames(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.Int64Var(&seed, "seed", authormeshdecimate.DefaultWorksiteSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("worksite takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("worksite needs -o <out.glb>")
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

		opts := authormeshdecimate.WorksiteOptions{
			Kind:   authormeshdecimate.WorksiteKind(kind),
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		report, nBytes, err := authormeshdecimate.WriteWorksiteGLB(out, opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		doc := wrksResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "worksite",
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
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s worksite prop (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Kind, report.Width, report.Depth, report.Height, report.Seed, report.Vertices, report.Triangles, out, nBytes)
		})
	}
}
