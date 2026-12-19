package cmdsh

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// shrineCommand generates procedural fantasy RPG wayshrines, magic portals, crystal pylons,
// healing fountains, runestones, summoning circles, and floating islands with glowing
// emissive runes and interact/VFX attachment sockets.
var ShrineCommand = &clikit.Command{
	Name:    "shrine",
	Summary: "Generate procedural fantasy RPG wayshrines, magic portals, healing fountains, runestones and floating islands",
	Define:  defineShrine,
}

type shrineResult struct {
	clikit.Result
	Type        string                   `json:"type"`
	Alignment   string                   `json:"alignment"`
	Emissive    float64                  `json:"emissive"`
	Scale       float64                  `json:"scale"`
	Seed        int64                    `json:"seed"`
	File        string                   `json:"file"`
	Bytes       int                      `json:"bytes"`
	NodeCount   int                      `json:"nodeCount"`
	Meshes      int                      `json:"meshes"`
	Materials   []string                 `json:"materials"`
	Vertices    int                      `json:"vertices"`
	Triangles   int                      `json:"triangles"`
	Bounds      scene.Box                `json:"bounds"`
	HasUVs      bool                     `json:"hasUVs"`
	HasTangents bool                     `json:"hasTangents"`
	Sockets     []scene.ShrineSocketInfo `json:"sockets"`
}

func defineShrine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		shrineType string
		alignment  string
		emissive   float64
		scale      float64
		seed       int64
		out        string
		asJSON     bool
	)

	fs.StringVar(&shrineType, "type", scene.DefaultShrineType,
		fmt.Sprintf("shrine `type`: %s", strings.Join(scene.ShrineTypes(), ", ")))
	fs.StringVar(&alignment, "alignment", scene.DefaultShrineAlignment,
		fmt.Sprintf("magical alignment `palette`: %s", strings.Join(scene.ShrineAlignments(), ", ")))
	fs.Float64Var(&emissive, "emissive", scene.DefaultShrineEmissive,
		"emissive glow intensity `multiplier` (>= 0; 0 disables rune and crystal glow)")
	fs.Float64Var(&scale, "scale", scene.DefaultShrineScale,
		"uniform scale `factor` (> 0)")
	fs.Int64Var(&seed, "seed", scene.DefaultShrineSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("shrine takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("shrine needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		emissiveExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "emissive" {
				emissiveExplicit = true
			}
		})

		spec := scene.ShrineSpec{
			Type:             shrineType,
			Alignment:        alignment,
			Emissive:         emissive,
			EmissiveExplicit: emissiveExplicit,
			Scale:            scale,
			Seed:             seed,
		}

		builtScene, stats, err := scene.BuildShrine(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := scene.ExportShrineGLB(builtScene, stats)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := shrineResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "shrine",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Alignment:   stats.Alignment,
			Emissive:    stats.Emissive,
			Scale:       stats.Scale,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			NodeCount:   report.Nodes,
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      stats.Bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
			Sockets:     stats.Sockets,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s %s shrine (emissive %.2f, scale %.2f, seed %d, %d verts, %d tris, %d sockets) -> %s (%d bytes)\n",
				stats.Alignment, stats.Type, stats.Emissive, stats.Scale, stats.Seed, stats.Vertices, stats.Triangles, len(stats.Sockets), out, len(glbBytes))
		})
	}
}
