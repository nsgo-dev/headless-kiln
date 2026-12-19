package cmda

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

// arcticCommand generates procedural arctic outpost, igloo, iceberg, glacier arch, and snow prop assets.
var ArcticCommand = &clikit.Command{
	Name:    "arctic",
	Summary: "Generate procedural arctic outpost, igloo, iceberg, glacier arch, polar cabin, dog sled, snow pine, and ice crystal assets",
	Define:  defineArctic,
}

type arcticResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Palette     string          `json:"palette"`
	Snow        float64         `json:"snow"`
	Width       float64         `json:"width"`
	Depth       float64         `json:"depth"`
	Height      float64         `json:"height"`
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

func defineArctic(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		palette   string
		snow      float64
		width     float64
		depth     float64
		height    float64
		scenePath string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scenebiome.DefaultArcticType,
		fmt.Sprintf("arctic environment `preset`: %s", strings.Join(scenebiome.ArcticTypes(), ", ")))
	fs.StringVar(&palette, "palette", scenebiome.DefaultArcticPalette,
		fmt.Sprintf("polar lighting and material `palette`: %s", strings.Join(scenebiome.ArcticPalettes(), ", ")))
	fs.Float64Var(&snow, "snow", scenebiome.DefaultArcticSnow,
		"snowdrift coverage and thickness `amount` (0..1)")
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path with crisp polar or aurora lighting and hero framing")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultArcticSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("arctic takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("arctic needs -o <out.glb>")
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

		snowVal := snow
		spec := scenebiome.ArcticSpec{
			Type:    assetType,
			Palette: palette,
			Snow:    &snowVal,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Seed:    seed,
		}
		builtScene, stats, err := scenebiome.BuildArctic(spec)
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
			_, sceneYAML, err := scenebiome.BuildArcticSceneDoc(stats, relModel)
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
		doc := arcticResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "arctic",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Palette:     stats.Palette,
			Snow:        stats.Snow,
			Width:       stats.Width,
			Depth:       stats.Depth,
			Height:      stats.Height,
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
				fmt.Fprintf(w, "generated arctic %s (%s, snow=%.2f, seed=%d, %d tris, materials: %s) -> %s (%d bytes) + %s\n",
					stats.Type, stats.Palette, stats.Snow, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes), sceneOut)
				return
			}
			fmt.Fprintf(w, "generated arctic %s (%s, snow=%.2f, seed=%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Palette, stats.Snow, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
