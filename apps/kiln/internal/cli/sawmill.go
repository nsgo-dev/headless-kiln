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

// sawmillCommand generates procedural logging camp, sawmill, and lumberyard prop assets.
var sawmillCommand = &command{
	name:    "sawmill",
	summary: "Generate procedural band sawmill, log pile, lumber cart, timber crane, wood splitter, planks stack, sawdust hopper, and sawmill yard assets",
	define:  swmlDefine,
}

type swmlResult struct {
	result
	Type        string     `json:"type"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Seed        int64      `json:"seed"`
	Output      string     `json:"output"`
	File        string     `json:"file"`
	SceneFile   string     `json:"sceneFile,omitempty"`
	Bytes       int        `json:"bytes"`
	Meshes      int        `json:"meshes"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Bounds      *scene.Box `json:"bounds"`
	HasUVs      bool       `json:"hasUVs"`
	HasNormals  bool       `json:"hasNormals"`
	HasTangents bool       `json:"hasTangents"`
	HasEmissive bool       `json:"hasEmissive"`
}

func swmlDefine(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		style     string
		width     float64
		depth     float64
		height    float64
		scenePath string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scene.DefaultSawmillType,
		fmt.Sprintf("sawmill and lumberyard `preset`: %s", strings.Join(scene.SawmillTypes(), ", ")))
	fs.StringVar(&style, "style", scene.DefaultSawmillStyle,
		fmt.Sprintf("timber and industrial material `style`: %s", strings.Join(scene.SawmillStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path with forest-clearing sunlight and hero framing")
	fs.Int64Var(&seed, "seed", scene.DefaultSawmillSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("sawmill takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("sawmill needs -o <out.glb>")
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

		opts := scene.SawmillOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, report, err := scene.BuildSawmill(opts)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, expReport, err := scene.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glbBytes); err != nil {
			return err
		}

		sceneOut := strings.TrimSpace(scenePath)
		if sceneOut != "" {
			relModel, relErr := filepath.Rel(filepath.Dir(sceneOut), out)
			if relErr != nil || relModel == "" {
				relModel = filepath.Base(out)
			}
			relModel = filepath.ToSlash(relModel)
			sceneYAML, err := scene.BuildSawmillSceneYAML(relModel, report)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			if err := media.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		bounds := report.Bounds
		doc := swmlResult{
			result: result{
				Version:     jsonVersion,
				Command:     "sawmill",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        report.Type,
			Style:       report.Style,
			Width:       report.Width,
			Depth:       report.Depth,
			Height:      report.Height,
			Seed:        report.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      expReport.Meshes,
			Materials:   report.Materials,
			Vertices:    report.Vertices,
			Triangles:   report.Triangles,
			Bounds:      &bounds,
			HasUVs:      report.HasUVs,
			HasNormals:  report.HasNormals,
			HasTangents: report.HasTangents,
			HasEmissive: report.HasEmissive,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			if sceneOut != "" {
				fmt.Fprintf(w, "generated sawmill %s (%s, seed=%d, %d tris, materials: %s) -> %s (%d bytes) + %s\n",
					report.Type, report.Style, report.Seed, report.Triangles, strings.Join(report.Materials, ","), out, len(glbBytes), sceneOut)
				return
			}
			fmt.Fprintf(w, "generated sawmill %s (%s, seed=%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				report.Type, report.Style, report.Seed, report.Triangles, strings.Join(report.Materials, ","), out, len(glbBytes))
		})
	}
}
