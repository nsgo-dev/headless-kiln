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

// bakeryCommand generates procedural bakery and kitchen interior prop assets
// (brick ovens, prep counters, bread racks, cauldron hearths, spice shelves, butcher blocks, pastry cases, and bakery room vignettes).
var bakeryCommand = &command{
	name:    "bakery",
	summary: "Generate procedural bakery and kitchen interior prop assets (brick ovens, prep counters, bread racks, cauldron hearths, spice shelves, butcher blocks, pastry cases and bakery vignettes)",
	define:  bkyDefineCommand,
}

type bkyResult struct {
	result
	Type        string    `json:"type"`
	Style       string    `json:"style"`
	Width       float64   `json:"width"`
	Depth       float64   `json:"depth"`
	Height      float64   `json:"height"`
	Seed        int64     `json:"seed"`
	Output      string    `json:"output"`
	File        string    `json:"file"`
	SceneFile   string    `json:"sceneFile,omitempty"`
	Bytes       int       `json:"bytes"`
	Meshes      int       `json:"meshes"`
	Materials   []string  `json:"materials"`
	Vertices    int       `json:"vertices"`
	Triangles   int       `json:"triangles"`
	Bounds      scene.Box `json:"bounds"`
	HasUVs      bool      `json:"hasUVs"`
	HasTangents bool      `json:"hasTangents"`
	HasEmissive bool      `json:"hasEmissive"`
}

func bkyDefineCommand(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		style     string
		width     float64
		depth     float64
		height    float64
		sceneOut  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scene.DefaultBakeryType,
		fmt.Sprintf("bakery interior `preset`: %s", strings.Join(scene.BakeryTypes(), ", ")))
	fs.StringVar(&style, "style", scene.DefaultBakeryStyle,
		fmt.Sprintf("material and finish `style`: %s", strings.Join(scene.BakeryStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` path with warm hearth lighting and hero framing")
	fs.Int64Var(&seed, "seed", scene.DefaultBakerySeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("bakery takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("bakery needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["width"] && width <= 0 {
			return usagef("-width must be positive, got %v", width)
		}
		if set["depth"] && depth <= 0 {
			return usagef("-depth must be positive, got %v", depth)
		}
		if set["height"] && height <= 0 {
			return usagef("-height must be positive, got %v", height)
		}

		opts := scene.BakeryOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, bkyRep, err := scene.BuildBakery(opts)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, expRep, err := scene.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glbBytes); err != nil {
			return err
		}

		sceneFile := strings.TrimSpace(sceneOut)
		if sceneFile != "" {
			if err := os.MkdirAll(filepath.Dir(sceneFile), 0o755); err != nil {
				return err
			}
			relGLB, relErr := filepath.Rel(filepath.Dir(sceneFile), out)
			if relErr != nil || relGLB == "" {
				relGLB = filepath.Base(out)
			}
			sceneYAML, err := scene.BuildBakerySceneYAML(filepath.ToSlash(relGLB), bkyRep)
			if err != nil {
				return err
			}
			if err := media.WriteFile(sceneFile, sceneYAML); err != nil {
				return err
			}
		}

		doc := bkyResult{
			result: result{
				Version:     jsonVersion,
				Command:     "bakery",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        bkyRep.Type,
			Style:       bkyRep.Style,
			Width:       bkyRep.Width,
			Depth:       bkyRep.Depth,
			Height:      bkyRep.Height,
			Seed:        bkyRep.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneFile,
			Bytes:       len(glbBytes),
			Meshes:      expRep.Meshes,
			Materials:   bkyRep.Materials,
			Vertices:    bkyRep.Vertices,
			Triangles:   bkyRep.Triangles,
			Bounds:      bkyRep.Bounds,
			HasUVs:      bkyRep.HasUVs,
			HasTangents: bkyRep.HasTangents,
			HasEmissive: bkyRep.HasEmissive,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			extra := ""
			if sceneFile != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneFile)
			}
			fmt.Fprintf(w, "generated bakery %s [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				bkyRep.Type, bkyRep.Style, bkyRep.Width, bkyRep.Depth, bkyRep.Height, bkyRep.Seed, bkyRep.Vertices, bkyRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
