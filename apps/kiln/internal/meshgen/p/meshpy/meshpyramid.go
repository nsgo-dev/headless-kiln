package meshpy

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// meshpyramidCommand generates procedural Egyptian pyramids, Mayan stepped temples,
// Mesopotamian ziggurats, ruined desert tombs, and sci-fi alien monolith pyramids.
var MeshpyramidCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshpyramid",
	Summary: "Generate procedural Egyptian pyramids, Mayan temples, ziggurats, ruined tombs and sci-fi monoliths, and stepped ziggurats: Mesopotamian mudbrick, Mayan in the jungle and arcane obsidian",
	Define:  mpyrDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"mesopotamian", "mesopotamian"}, {"mayan-jungle", "mayan"}, {"obsidian", "obsidian"}},
	Command: mzgrtCommand,
})

type mpyrResult struct {
	clikit.Result
	Style       authormeshrocket.MeshPyramidStyle `json:"style"`
	Base        float64                           `json:"base"`
	Height      float64                           `json:"height"`
	Tiers       int                               `json:"tiers"`
	Capstone    bool                              `json:"capstone"`
	Glow        bool                              `json:"glow"`
	StoneColor  string                            `json:"stoneColor"`
	TrimColor   string                            `json:"trimColor"`
	AccentColor string                            `json:"accentColor"`
	Seed        int64                             `json:"seed"`
	File        string                            `json:"file"`
	Bytes       int                               `json:"bytes"`
	Meshes      int                               `json:"meshes"`
	Materials   []string                          `json:"materials"`
	Vertices    int                               `json:"vertices"`
	Triangles   int                               `json:"triangles"`
	Bounds      scenecore4.Box                    `json:"bounds"`
	HasUVs      bool                              `json:"hasUVs"`
	HasTangents bool                              `json:"hasTangents"`
	HasEmissive bool                              `json:"hasEmissive"`
}

func mpyrDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		style       string
		base        float64
		height      float64
		tiers       int
		capstone    bool
		glow        bool
		stoneColor  string
		trimColor   string
		accentColor string
		seed        int64
		out         string
		asJSON      bool
	)

	fs.StringVar(&style, "style", string(authormeshrocket.DefaultMeshPyramidStyle),
		fmt.Sprintf("pyramid preset `style`: %s", strings.Join(authormeshrocket.MeshPyramidStyleNames(), ", ")))
	fs.Float64Var(&base, "base", authormeshrocket.DefaultMeshPyramidBase, "base footprint width in `metres`")
	fs.Float64Var(&height, "height", authormeshrocket.DefaultMeshPyramidHeight, "overall monument height in `metres`")
	fs.IntVar(&tiers, "tiers", authormeshrocket.DefaultMeshPyramidTiers,
		fmt.Sprintf("number of stepped terrace courses (%d..%d)", authormeshrocket.MinMeshPyramidTiers, authormeshrocket.MaxMeshPyramidTiers))
	fs.BoolVar(&capstone, "capstone", true, "include golden pyramidion or levitating apex capstone")
	fs.BoolVar(&glow, "lit", false, "illuminate apex capstone and edge energy channels (defaults true for scifi)")
	fs.StringVar(&stoneColor, "stone-color", "", "primary stone or obsidian hex `color` (#RRGGBB); defaults to style palette")
	fs.StringVar(&trimColor, "trim-color", "", "trim, balustrade and cornice hex `color` (#RRGGBB); defaults to style palette")
	fs.StringVar(&accentColor, "accent-color", "", "capstone and emissive accent hex `color` (#RRGGBB); defaults to style palette")
	fs.Int64Var(&seed, "seed", authormeshrocket.DefaultMeshPyramidSeed, "deterministic RNG `seed` for ruined block wear and rubble")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh pyramid takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("gen mesh pyramid needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if base <= 0 {
			return clikit.Usagef("-base must be positive, got %v", base)
		}
		if height <= 0 {
			return clikit.Usagef("-height must be positive, got %v", height)
		}
		if tiers < authormeshrocket.MinMeshPyramidTiers || tiers > authormeshrocket.MaxMeshPyramidTiers {
			return clikit.Usagef("-tiers must be between %d and %d, got %d", authormeshrocket.MinMeshPyramidTiers, authormeshrocket.MaxMeshPyramidTiers, tiers)
		}

		glowSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "lit" {
				glowSet = true
			}
		})

		opts := authormeshrocket.MeshPyramidOptions{
			Style:       authormeshrocket.MeshPyramidStyle(style),
			Base:        base,
			Height:      height,
			Tiers:       tiers,
			Capstone:    &capstone,
			StoneColor:  stoneColor,
			TrimColor:   trimColor,
			AccentColor: accentColor,
			Seed:        seed,
		}
		if glowSet {
			opts.Glow = &glow
		}

		report, nBytes, err := authormeshrocket.WriteMeshPyramidGLB(out, opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		doc := mpyrResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "meshpyramid",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:       report.Style,
			Base:        report.Base,
			Height:      report.Height,
			Tiers:       report.Tiers,
			Capstone:    report.Capstone,
			Glow:        report.Glow,
			StoneColor:  report.StoneColor,
			TrimColor:   report.TrimColor,
			AccentColor: report.AccentColor,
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
			HasEmissive: report.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s pyramid (base %.2fm, height %.2fm, %d tiers, seed %d, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Style, report.Base, report.Height, report.Tiers, report.Seed, report.Vertices, report.Triangles, out, nBytes)
		})
	}
}
