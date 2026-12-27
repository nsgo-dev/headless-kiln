package cmdi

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// industrialCommand generates procedural industrial factory, refinery, scaffolding,
// pipeline, catwalk, and machinery props as game-ready glTF binaries.
var IndustrialCommand = &clikit.Command{
	Name:    "industrial",
	Summary: "Generate procedural industrial factory, refinery, scaffolding, pipeline, and machinery props",
	Define:  defineIndustrial,
}

type industrialResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Width       float64         `json:"width"`
	Depth       float64         `json:"depth"`
	Height      float64         `json:"height"`
	Tiers       int             `json:"tiers"`
	Weathered   float64         `json:"weathered"`
	Seed        int64           `json:"seed"`
	Output      string          `json:"output"`
	File        string          `json:"file"`
	SceneFile   string          `json:"sceneFile,omitempty"`
	Bytes       int             `json:"bytes"`
	Meshes      int             `json:"meshes"`
	Materials   []string        `json:"materials"`
	Vertices    int             `json:"vertices"`
	Triangles   int             `json:"triangles"`
	Bounds      *scenecore4.Box `json:"bounds"`
	HasTangents bool            `json:"hasTangents"`
}

func defineIndustrial(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		width     float64
		depth     float64
		height    float64
		tiers     int
		weathered float64
		scenePath string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scenebiome.DefaultIndustrialType,
		fmt.Sprintf("industrial asset `preset`: %s", strings.Join(scenebiome.IndustrialTypes(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.IntVar(&tiers, "tiers", scenebiome.DefaultIndustrialTiers,
		fmt.Sprintf("vertical tier count `N` for multi-tier presets (%d-%d)", scenebiome.MinIndustrialTiers, scenebiome.MaxIndustrialTiers))
	fs.Float64Var(&weathered, "weathered", scenebiome.DefaultIndustrialWeathered, "rust/grime weathering `factor` in [0, 1]")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path showcasing the asset")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultIndustrialSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("industrial takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("industrial needs -o <out.glb>")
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

		wVal := weathered
		spec := scenebiome.IndustrialSpec{
			Type:      assetType,
			Width:     width,
			Depth:     depth,
			Height:    height,
			Tiers:     tiers,
			Weathered: &wVal,
			Seed:      seed,
		}
		builtScene, stats, err := scenebiome.BuildIndustrial(spec)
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

		sceneOut := strings.TrimSpace(scenePath)
		if sceneOut != "" {
			relModel, relErr := filepath.Rel(filepath.Dir(sceneOut), out)
			if relErr != nil || relModel == "" {
				relModel = filepath.Base(out)
			}
			relModel = filepath.ToSlash(relModel)
			_, sceneYAML, err := scenebiome.BuildIndustrialSceneDoc(stats, relModel)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := industrialResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "industrial",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Width:       stats.Width,
			Depth:       stats.Depth,
			Height:      stats.Height,
			Tiers:       stats.Tiers,
			Weathered:   stats.Weathered,
			Seed:        stats.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if sceneOut != "" {
				fmt.Fprintf(w, "generated industrial %s (tiers=%d, weathered=%.2f, seed=%d, %d tris, materials: %s) -> %s (%d bytes) + %s\n",
					stats.Type, stats.Tiers, stats.Weathered, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes), sceneOut)
				return
			}
			fmt.Fprintf(w, "generated industrial %s (tiers=%d, weathered=%.2f, seed=%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Tiers, stats.Weathered, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
