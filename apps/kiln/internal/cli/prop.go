package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// propCommand generates procedural game level-dressing props or a full 8-prop kit.
var propCommand = &command{
	name:    "prop",
	summary: "Generate procedural game level-dressing props or a full 8-prop kit",
	define:  defineProp,
}

type propItemOutput struct {
	Type        string    `json:"type"`
	File        string    `json:"file"`
	Bytes       int       `json:"bytes"`
	Meshes      int       `json:"meshes"`
	Materials   []string  `json:"materials"`
	Vertices    int       `json:"vertices"`
	Triangles   int       `json:"triangles"`
	Bounds      scene.Box `json:"bounds"`
	HasTangents bool      `json:"hasTangents"`
}

type propResult struct {
	result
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
	Bounds      *scene.Box       `json:"bounds,omitempty"`
	HasTangents bool             `json:"hasTangents,omitempty"`
	Props       []propItemOutput `json:"props,omitempty"`
}

func defineProp(a *app, fs *flag.FlagSet) func([]string) error {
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
	fs.StringVar(&propType, "type", scene.PropTypeCrate, "prop `type`: crate, barrel, chest, table, bench, lantern, signpost, column-ruin, or kit (all 8 props)")
	fs.Float64Var(&scale, "scale", scene.DefaultPropScale, "uniform scale `factor` applied to the prop")
	fs.Int64Var(&seed, "seed", scene.DefaultPropSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&woodColor, "wood-color", scene.DefaultPropWoodColor, "wood material base sRGB `#rrggbb` color")
	fs.StringVar(&metalColor, "metal-color", scene.DefaultPropMetalColor, "metal material base sRGB `#rrggbb` color")
	fs.StringVar(&stoneColor, "stone-color", scene.DefaultPropStoneColor, "stone material base sRGB `#rrggbb` color")
	fs.StringVar(&emissiveColor, "emissive-color", scene.DefaultPropEmissiveColor, "emissive material base sRGB `#rrggbb` color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required for single-prop export)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -type kit batch export")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("prop takes no positional arguments, got %d", len(args))
		}
		typeNorm := strings.ToLower(strings.TrimSpace(propType))
		if typeNorm == "" {
			typeNorm = scene.PropTypeCrate
		}

		baseSpec := scene.PropSpec{
			Scale:         scale,
			Seed:          seed,
			WoodColor:     woodColor,
			MetalColor:    metalColor,
			StoneColor:    stoneColor,
			EmissiveColor: emissiveColor,
		}

		if typeNorm == "kit" {
			if outDir == "" {
				return usagef("prop -type kit needs -out-dir <dir>")
			}
			if out != "" {
				return usagef("prop -type kit uses -out-dir, not -o")
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}

			kitTypes := scene.PropKitTypes()
			outputs := make([]propItemOutput, 0, len(kitTypes))
			totalBytes := 0
			totalVerts := 0
			totalTris := 0
			var firstScale float64

			for _, pt := range kitTypes {
				spec := baseSpec
				spec.Type = pt
				builtScene, stats, err := scene.BuildProp(spec)
				if err != nil {
					return usagef("%v", err)
				}
				glbBytes, report, err := scene.ExportGLB(builtScene.Built, nil)
				if err != nil {
					return err
				}
				filePath := filepath.Join(outDir, strings.ReplaceAll(pt, "-", "_")+".glb")
				if err := media.WriteFile(filePath, glbBytes); err != nil {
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
				result: result{
					Version:     jsonVersion,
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
			return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
				fmt.Fprintf(w, "generated %d-prop game kit (scale %.2f, seed %d, %d total tris) -> %s (%d bytes)\n",
					len(outputs), firstScale, seed, totalTris, outDir, totalBytes)
			})
		}

		// Single-prop export.
		if outDir != "" {
			return usagef("-out-dir is only valid with -type kit; use -o <out.glb> for a single prop")
		}
		if out == "" {
			return usagef("prop needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		spec := baseSpec
		spec.Type = typeNorm
		builtScene, stats, err := scene.BuildProp(spec)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, report, err := scene.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glbBytes); err != nil {
			return err
		}

		bounds := stats.Bounds
		doc := propResult{
			result: result{
				Version:     jsonVersion,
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
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated prop %s (scale %.2f, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Scale, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
