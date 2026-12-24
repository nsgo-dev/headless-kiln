package cmdf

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

// farmCommand generates procedural rural farm, barn, windmill, and countryside prop assets.
var FarmCommand = &clikit.Command{
	Name:    "farm",
	Summary: "Generate procedural rural farm, barn, windmill, well, scarecrow, haystack, farm cart, crop plot, and farmstead diorama assets",
	Define:  defineFarm,
}

type farmResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Style       string          `json:"style"`
	Crop        string          `json:"crop"`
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

func defineFarm(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		style     string
		crop      string
		width     float64
		depth     float64
		height    float64
		scenePath string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scenebiome.DefaultFarmType,
		fmt.Sprintf("rural farm `preset`: %s", strings.Join(scenebiome.FarmTypes(), ", ")))
	fs.StringVar(&style, "finish", scenebiome.DefaultFarmStyle,
		fmt.Sprintf("architectural and seasonal material `finish`: %s", strings.Join(scenebiome.FarmStyles(), ", ")))
	fs.StringVar(&crop, "crop", scenebiome.DefaultFarmCrop,
		fmt.Sprintf("crop variety for crop-plot, farm-cart, and farmstead `crop`: %s", strings.Join(scenebiome.FarmCrops(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path with sunny golden countryside lighting and hero framing")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultFarmSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("farm takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("farm needs -o <out.glb>")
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

		spec := scenebiome.FarmSpec{
			Type:   assetType,
			Style:  style,
			Crop:   crop,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		builtScene, stats, err := scenebiome.BuildFarm(spec)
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
			_, sceneYAML, err := scenebiome.BuildFarmSceneDoc(stats, relModel)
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
		doc := farmResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "farm",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Style:       stats.Style,
			Crop:        stats.Crop,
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
				fmt.Fprintf(w, "generated farm %s (%s, crop=%s, seed=%d, %d tris, materials: %s) -> %s (%d bytes) + %s\n",
					stats.Type, stats.Style, stats.Crop, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes), sceneOut)
				return
			}
			fmt.Fprintf(w, "generated farm %s (%s, crop=%s, seed=%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Style, stats.Crop, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
