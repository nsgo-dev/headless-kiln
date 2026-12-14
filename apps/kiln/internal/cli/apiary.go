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

// apiaryCommand generates procedural pastoral beekeeping & honey-farm prop assets
// (Langstroth hives, straw skep, honey extractor, honeycomb frame rack, smoker bench,
// pollinator bed, honey stall, and meadow apiary) with optional companion NSGo Game v4
// .scene.yaml output.
var apiaryCommand = &command{
	name:    "apiary",
	summary: "Generate procedural pastoral beekeeping & honey-farm beehive, straw skep, honey extractor and stall prop assets",
	define:  apryDefine,
}

type apryResult struct {
	result
	Type        string    `json:"type"`
	Style       string    `json:"style"`
	Width       float64   `json:"width"`
	Depth       float64   `json:"depth"`
	Height      float64   `json:"height"`
	Seed        int64     `json:"seed"`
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
}

func apryDefine(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		preset   string
		style    string
		width    float64
		depth    float64
		height   float64
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&preset, "type", scene.DefaultApiaryType,
		fmt.Sprintf("apiary prop `preset`: %s", strings.Join(scene.ApiaryTypes(), ", ")))
	fs.StringVar(&style, "style", scene.DefaultApiaryStyle,
		fmt.Sprintf("material and lighting `style`: %s", strings.Join(scene.ApiaryStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with style-matched pastoral apiary lighting")
	fs.Int64Var(&seed, "seed", scene.DefaultApiarySeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("apiary takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("apiary needs -o <out.glb>")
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

		opts := scene.ApiaryOptions{
			Type:   preset,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		built, report, err := scene.BuildApiary(opts)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, glbReport, err := scene.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glbBytes); err != nil {
			return err
		}

		if sceneOut != "" {
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			relGLB, err := filepath.Rel(filepath.Dir(sceneOut), out)
			if err != nil {
				relGLB = out
			}
			sceneYAML, err := scene.BuildApiarySceneYAML(filepath.ToSlash(relGLB), report)
			if err != nil {
				return err
			}
			if err := media.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := apryResult{
			result: result{
				Version:     jsonVersion,
				Command:     "apiary",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        report.Type,
			Style:       report.Style,
			Width:       report.Width,
			Depth:       report.Depth,
			Height:      report.Height,
			Seed:        report.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      glbReport.Meshes,
			Materials:   report.Materials,
			Vertices:    report.Vertices,
			Triangles:   report.Triangles,
			Bounds:      report.Bounds,
			HasUVs:      report.HasUVs,
			HasTangents: report.HasTangents,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s apiary asset [style %s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				report.Type, report.Style, report.Width, report.Depth, report.Height, report.Seed, report.Vertices, report.Triangles, out, len(glbBytes), extra)
		})
	}
}
