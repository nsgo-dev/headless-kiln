package cmdp

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// propCommand generates procedural game level-dressing props or a full 8-prop kit.
var PropCommand = &clikit.Command{
	Name:    "prop",
	Summary: "Generate procedural game level-dressing props or a full 8-prop kit",
	Define:  defineProp,
}

type propItemOutput struct {
	Type        string         `json:"type"`
	File        string         `json:"file"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type propResult struct {
	clikit.Result
	Type        string           `json:"type"`
	Scale       float64          `json:"scale"`
	Seed        int64            `json:"seed"`
	File        string           `json:"file,omitempty"`
	OutDir      string           `json:"outDir,omitempty"`
	Bytes       int              `json:"bytes,omitempty"`
	Meshes      int              `json:"meshes,omitempty"`
	Materials   []string         `json:"materials,omitempty"`
	Vertices    int              `json:"vertices,omitempty"`
	Triangles   int              `json:"triangles,omitempty"`
	Bounds      *scenecore4.Box  `json:"bounds,omitempty"`
	HasTangents bool             `json:"hasTangents,omitempty"`
	Props       []propItemOutput `json:"props,omitempty"`
}

func defineProp(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		propType      string
		scale         float64
		seed          int64
		woodColor     string
		metalColor    string
		stoneColor    string
		emissiveColor string
		out           string
		outDir        string
		asJSON        bool
	)
	fs.StringVar(&propType, "type", sceneprop.PropTypeCrate, "prop `type`: crate, barrel, chest, table, bench, lantern, signpost, column-ruin, or kit (all 8 props); the kit is a matching set; kiln gen mesh crate, barrel, chest, table, bench and lantern are the full version of each")
	fs.Float64Var(&scale, "scale", sceneprop.DefaultPropScale, "uniform scale `factor` applied to the prop")
	fs.Int64Var(&seed, "seed", sceneprop.DefaultPropSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&woodColor, "wood-color", sceneprop.DefaultPropWoodColor, "wood material base sRGB `#rrggbb` color")
	fs.StringVar(&metalColor, "metal-color", sceneprop.DefaultPropMetalColor, "metal material base sRGB `#rrggbb` color")
	fs.StringVar(&stoneColor, "stone-color", sceneprop.DefaultPropStoneColor, "stone material base sRGB `#rrggbb` color")
	fs.StringVar(&emissiveColor, "emissive-color", sceneprop.DefaultPropEmissiveColor, "emissive material base sRGB `#rrggbb` color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required for single-prop export)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -type kit batch export")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("prop takes no positional arguments, got %d", len(args))
		}
		typeNorm := strings.ToLower(strings.TrimSpace(propType))
		if typeNorm == "" {
			typeNorm = sceneprop.PropTypeCrate
		}

		baseSpec := sceneprop.PropSpec{
			Scale:         scale,
			Seed:          seed,
			WoodColor:     woodColor,
			MetalColor:    metalColor,
			StoneColor:    stoneColor,
			EmissiveColor: emissiveColor,
		}

		if typeNorm == "kit" {
			if outDir == "" {
				return clikit.Usagef("prop -type kit needs -out-dir <dir>")
			}
			if out != "" {
				return clikit.Usagef("prop -type kit uses -out-dir, not -o")
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}

			kitTypes := sceneprop.PropKitTypes()
			outputs := make([]propItemOutput, 0, len(kitTypes))
			totalBytes := 0
			totalVerts := 0
			totalTris := 0
			var firstScale float64

			for _, pt := range kitTypes {
				spec := baseSpec
				spec.Type = pt
				builtScene, stats, err := sceneprop.BuildProp(spec)
				if err != nil {
					return clikit.Usagef("%v", err)
				}
				glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
				if err != nil {
					return err
				}
				filePath := filepath.Join(outDir, strings.ReplaceAll(pt, "-", "_")+".glb")
				if err := mediaexr.WriteFile(filePath, glbBytes); err != nil {
					return err
				}
				if firstScale == 0 {
					firstScale = stats.Scale
				}
				totalBytes += len(glbBytes)
				totalVerts += stats.Vertices
				totalTris += stats.Triangles
				outputs = append(outputs, propItemOutput{
					Type:        stats.Type,
					File:        filePath,
					Bytes:       len(glbBytes),
					Meshes:      report.Meshes,
					Materials:   stats.Materials,
					Vertices:    stats.Vertices,
					Triangles:   stats.Triangles,
					Bounds:      stats.Bounds,
					HasTangents: stats.HasTangents,
				})
			}

			doc := propResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "prop",
					Diagnostics: []diag.Diagnostic{},
				},
				Type:      "kit",
				Scale:     firstScale,
				Seed:      seed,
				OutDir:    outDir,
				Bytes:     totalBytes,
				Vertices:  totalVerts,
				Triangles: totalTris,
				Props:     outputs,
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				fmt.Fprintf(w, "generated %d-prop game kit (scale %.2f, seed %d, %d total tris) -> %s (%d bytes)\n",
					len(outputs), firstScale, seed, totalTris, outDir, totalBytes)
			})
		}

		// Single-prop export.
		if outDir != "" {
			return clikit.Usagef("-out-dir is only valid with -type kit; use -o <out.glb> for a single prop")
		}
		if out == "" {
			return clikit.Usagef("prop needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := baseSpec
		spec.Type = typeNorm
		builtScene, stats, err := sceneprop.BuildProp(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		bounds := stats.Bounds
		doc := propResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "prop",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Scale:       stats.Scale,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated prop %s (scale %.2f, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Scale, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
