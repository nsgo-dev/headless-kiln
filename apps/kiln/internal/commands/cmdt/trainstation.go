package cmdt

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// trainstationCommand generates procedural vintage train station, departure board, ticket booth, and railway platform prop assets.
var TrainstationCommand = &clikit.Command{
	Name:    "trainstation",
	Summary: "Generate procedural vintage train station, departure board, ticket booth and platform prop assets (split-flap departure boards, arched ticket booths, station clocks, oak benches, brass luggage trolleys, canopy bays, signal semaphores and station concourse vignettes)",
	Define:  trnsDefineCommand,
}

type trnsResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Output      string         `json:"output"`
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
	HasEmissive bool           `json:"hasEmissive"`
}

func trnsDefineCommand(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&assetType, "type", scenevfx.DefaultTrainstationType,
		fmt.Sprintf("trainstation `preset`: %s", strings.Join(scenevfx.TrainstationTypes(), ", ")))
	fs.StringVar(&style, "finish", scenevfx.DefaultTrainstationStyle,
		fmt.Sprintf("architectural material `finish`: %s", strings.Join(scenevfx.TrainstationStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` path with concourse skylight and platform globe lantern lighting")
	fs.Int64Var(&seed, "seed", scenevfx.DefaultTrainstationSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("trainstation takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("trainstation needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["width"] && width <= 0 {
			return clikit.Usagef("-width must be positive, got %v", width)
		}
		if set["depth"] && depth <= 0 {
			return clikit.Usagef("-depth must be positive, got %v", depth)
		}
		if set["height"] && height <= 0 {
			return clikit.Usagef("-height must be positive, got %v", height)
		}

		opts := scenevfx.TrainstationOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, trnsRep, err := scenevfx.BuildTrainstation(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, expRep, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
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
			sceneYAML, err := scenevfx.BuildTrainstationSceneYAML(filepath.ToSlash(relGLB), trnsRep)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneFile, sceneYAML); err != nil {
				return err
			}
		}

		doc := trnsResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "trainstation",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        trnsRep.Type,
			Style:       trnsRep.Style,
			Width:       trnsRep.Width,
			Depth:       trnsRep.Depth,
			Height:      trnsRep.Height,
			Seed:        trnsRep.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneFile,
			Bytes:       len(glbBytes),
			Meshes:      expRep.Meshes,
			Materials:   trnsRep.Materials,
			Vertices:    trnsRep.Vertices,
			Triangles:   trnsRep.Triangles,
			Bounds:      trnsRep.Bounds,
			HasUVs:      trnsRep.HasUVs,
			HasTangents: trnsRep.HasTangents,
			HasEmissive: trnsRep.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneFile != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneFile)
			}
			fmt.Fprintf(w, "generated trainstation %s [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				trnsRep.Type, trnsRep.Style, trnsRep.Width, trnsRep.Depth, trnsRep.Height, trnsRep.Seed, trnsRep.Vertices, trnsRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
