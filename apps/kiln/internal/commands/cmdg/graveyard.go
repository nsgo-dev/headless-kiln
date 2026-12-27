package cmdg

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// graveyardCommand generates procedural gothic graveyard props and dioramas:
// headstones, obelisks, crypts, wrought-iron fences, arched cemetery gates,
// stone coffins, gnarled dead trees, and full cemetery plots.
var GraveyardCommand = &clikit.Command{
	Name:    "graveyard",
	Summary: "Generate procedural gothic graveyard props, tombstones, crypts, iron fences, dead trees and cemetery plots",
	Define:  defineGraveyard,
}

type graveyardResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Weathered   float64        `json:"weathered"`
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

func defineGraveyard(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		graveType string
		width     float64
		depth     float64
		height    float64
		weathered float64
		sceneOut  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&graveType, "type", scenebiome.DefaultGraveyardType,
		fmt.Sprintf("graveyard `preset`: %s; kiln gen mesh graveyard makes a whole graveyard with its size, number of graves and colors to set", strings.Join(scenebiome.GraveyardTypes(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.Float64Var(&weathered, "weathered", scenebiome.DefaultGraveyardWeathered,
		"weathering, moss tint, tilt and stone roughness `amount` (0..1)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with moonlit foggy gothic lighting")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultGraveyardSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("graveyard takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("graveyard needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		var (
			widthExplicit     bool
			depthExplicit     bool
			heightExplicit    bool
			weatheredExplicit bool
		)
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthExplicit = true
			case "depth":
				depthExplicit = true
			case "height":
				heightExplicit = true
			case "weathered":
				weatheredExplicit = true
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

		spec := scenebiome.GraveyardSpec{
			Type:              graveType,
			Width:             width,
			Depth:             depth,
			Height:            height,
			Weathered:         weathered,
			WeatheredExplicit: weatheredExplicit,
			Seed:              seed,
		}

		builtScene, stats, err := scenebiome.BuildGraveyard(spec)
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

		if sceneOut != "" {
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			relGLB, err := filepath.Rel(filepath.Dir(sceneOut), out)
			if err != nil {
				relGLB = out
			}
			sceneYAML, err := scenebiome.BuildGraveyardSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := graveyardResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "graveyard",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Width:       stats.Width,
			Depth:       stats.Depth,
			Height:      stats.Height,
			Weathered:   stats.Weathered,
			Seed:        stats.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      stats.Bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s graveyard prop (%.2fx%.2fx%.2fm, weathered %.2f, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Width, stats.Depth, stats.Height, stats.Weathered, stats.Seed, stats.Vertices, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
