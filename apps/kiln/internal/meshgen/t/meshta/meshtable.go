package meshta

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// meshtableCommand generates procedural game tables and crafting workbenches as grounded GLB assets.
var MeshtableCommand = &clikit.Command{
	Name:    "meshtable",
	Summary: "Generate procedural tavern, round pedestal, crafting workbench, banquet, and sci-fi holo-table GLB props",
	Define:  mtblDefine,
}

type mtblResult struct {
	clikit.Result
	authormeshtelevision.MeshTableReport
}

func mtblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshTableOptions()
	var (
		outPath     string
		style       string
		length      float64
		width       float64
		height      float64
		planks      int
		shelf       bool
		backboard   bool
		runner      bool
		topColor    string
		legColor    string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required, must end in .glb)")
	fs.StringVar(&style, "style", defaults.Style, "table `style`: tavern, round, workbench, banquet, or scifi; kiln gen mesh banquet is the full version of banquet, kiln gen mesh workbench of workbench and kiln gen mesh holotable of scifi")
	fs.Float64Var(&length, "length", defaults.Length, "overall table `length` along X in metres")
	fs.Float64Var(&width, "width", defaults.Width, "overall table `width` along Z in metres")
	fs.Float64Var(&height, "height", defaults.Height, "tabletop surface `height` along Y in metres")
	fs.IntVar(&planks, "planks", defaults.Planks, fmt.Sprintf("number of tabletop wood `planks` (%d-%d) for tavern, workbench, and banquet styles", authormeshtelevision.MinMeshTablePlanks, authormeshtelevision.MaxMeshTablePlanks))
	fs.BoolVar(&shelf, "shelf", false, "add a lower storage shelf between the legs (defaults to true for workbench)")
	fs.BoolVar(&backboard, "backboard", false, "add a rear tool-pegboard backboard on workbench tables (defaults to true for workbench)")
	fs.BoolVar(&runner, "runner", false, "add a draped cloth table runner on banquet tables (defaults to true for banquet)")
	fs.StringVar(&topColor, "top-color", "", "optional sRGB `#RRGGBB` override for the tabletop material")
	fs.StringVar(&legColor, "leg-color", "", "optional sRGB `#RRGGBB` override for the legs and structural frame material")
	fs.StringVar(&accentColor, "accent-color", "", "optional sRGB `#RRGGBB` override for hardware, cloth runner, or holo-display accents")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for subtle plank variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh table takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh table needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		// Track whether style-dependent boolean flags were explicitly set.
		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		opts := authormeshtelevision.DefaultMeshTableOptionsForStyle(style)
		opts.Length = length
		opts.Width = width
		opts.Height = height
		opts.Planks = planks
		opts.TopColor = topColor
		opts.LegColor = legColor
		opts.AccentColor = accentColor
		opts.Seed = seed
		if visited["shelf"] {
			opts.Shelf = shelf
		}
		if visited["backboard"] {
			opts.Backboard = backboard
		}
		if visited["runner"] {
			opts.Runner = runner
		}

		rep, err := authormeshtelevision.BuildMeshTableGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh table:") ||
				strings.HasPrefix(err.Error(), "top color:") ||
				strings.HasPrefix(err.Error(), "leg color:") ||
				strings.HasPrefix(err.Error(), "accent color:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mtblResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "meshtable",
				Diagnostics: []diag.Diagnostic{},
			},
			MeshTableReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s table (%.2fx%.2fx%.2fm, %d verts, %d tris, materials: %s) -> %s (%d bytes)\n",
				rep.Style, rep.Length, rep.Width, rep.Height, rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","), rep.Output, rep.Bytes)
		})
	}
}
