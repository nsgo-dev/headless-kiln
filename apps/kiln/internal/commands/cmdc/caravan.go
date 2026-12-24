package cmdc

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenecaravangen"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// caravanCommand generates procedural Silk-Road desert caravan camp, silk
// pavilion tent, spice cart, rug loom, oasis well, and brass brazier prop
// assets with optional companion NSGo Game v4 .scene.yaml output.
var CaravanCommand = &clikit.Command{
	Name:    "caravan",
	Summary: "Generate procedural Silk-Road desert caravan camp, silk pavilion tent, spice cart, rug loom and brass brazier prop assets",
	Define:  crvnDefine,
}

type crvnResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file"`
	SceneFile   string         `json:"sceneFile,omitempty"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

func crvnDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&preset, "type", scenecaravangen.DefaultCaravanType,
		fmt.Sprintf("caravan prop `preset`: %s", strings.Join(scenecaravangen.CaravanTypes(), ", ")))
	fs.StringVar(&style, "finish", scenecaravangen.DefaultCaravanStyle,
		fmt.Sprintf("material and lighting `finish`: %s", strings.Join(scenecaravangen.CaravanStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with finish-matched desert caravan lighting")
	fs.Int64Var(&seed, "seed", scenecaravangen.DefaultCaravanSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("caravan takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("caravan needs -o <out.glb>")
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

		opts := scenecaravangen.CaravanOptions{
			Type:   preset,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		built, report, err := scenecaravangen.BuildCaravan(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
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
			sceneYAML, err := scenecaravangen.BuildCaravanSceneYAML(filepath.ToSlash(relGLB), report)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := crvnResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "caravan",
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
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s caravan asset [style %s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				report.Type, report.Style, report.Width, report.Depth, report.Height, report.Seed, report.Vertices, report.Triangles, out, len(glbBytes), extra)
		})
	}
}
