package cmdl

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenelighthousegen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// LighthouseCommand generates procedural coastal lighthouse, Fresnel lens lantern room, foghorn station and maritime navigation prop assets with optional companion NSGo Game v4 .scene.yaml output.
var LighthouseCommand = &clikit.Command{
	Name:    "lighthouse",
	Summary: "Generate procedural coastal lighthouse, Fresnel lens lantern room, foghorn station and maritime navigation assets (bell buoys, sea walls, lifeboat davits, harbor cranes, anchor monuments and coastal headlands)",
	Define:  lghtDefine,
}

type lghtResult struct {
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

func lghtDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&preset, "type", scenemarina.DefaultLighthouseType,
		fmt.Sprintf("lighthouse prop `preset`: %s, or one of the coastal kit types %s; kiln gen mesh lighthouse makes a single parametric lighthouse tower", strings.Join(scenemarina.LighthouseTypes(), ", "), strings.Join(hrbrTypeNames, ", ")))
	fs.StringVar(&style, "finish", scenemarina.DefaultLighthouseStyle,
		fmt.Sprintf("material and lighting `finish`: %s, or with the coastal kit types %s (default %s)", strings.Join(scenemarina.LighthouseStyles(), ", "), strings.Join(sceneprop.HarborStyles(), ", "), sceneprop.DefaultHarborStyle))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with finish-matched coastal lighthouse lighting")
	fs.Int64Var(&seed, "seed", scenemarina.DefaultLighthouseSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("lighthouse takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("lighthouse needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		var (
			widthExplicit  bool
			depthExplicit  bool
			heightExplicit bool
		)
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			set[f.Name] = true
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

		if hrbrTypes[preset] != "" {
			return hrbrRun(a, set, hrbrArgs{assetType: preset, style: style, width: width, depth: depth, height: height, sceneOut: sceneOut, seed: seed, out: out, asJSON: asJSON})
		}
		if slices.Contains(sceneprop.HarborStyles(), style) {
			return clikit.Usagef("-finish %s applies only to -type %s", style, strings.Join(hrbrTypeNames, ", "))
		}

		opts := scenemarina.LighthouseOptions{
			Type:   preset,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		built, report, err := scenelighthousegen.BuildLighthouse(opts)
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
			sceneYAML, err := scenemarina.BuildLighthouseSceneYAML(filepath.ToSlash(relGLB), report)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := lghtResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "lighthouse",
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
			fmt.Fprintf(w, "generated %s lighthouse asset [style %s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				report.Type, report.Style, report.Width, report.Depth, report.Height, report.Seed, report.Vertices, report.Triangles, out, len(glbBytes), extra)
		})
	}
}
