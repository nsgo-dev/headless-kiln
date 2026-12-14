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

// farmCommand generates procedural rural farm, barn, windmill, and countryside prop assets.
var farmCommand = &command{
	name:    "farm",
	summary: "Generate procedural rural farm, barn, windmill, well, scarecrow, haystack, farm cart, crop plot, and farmstead diorama assets",
	define:  defineFarm,
}

type farmResult struct {
	result
	Type        string     `json:"type"`
	Style       string     `json:"style"`
	Crop        string     `json:"crop"`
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
	HasTangents bool       `json:"hasTangents"`
}

func defineFarm(a *app, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&assetType, "type", scene.DefaultFarmType,
		fmt.Sprintf("rural farm `preset`: %s", strings.Join(scene.FarmTypes(), ", ")))
	fs.StringVar(&style, "style", scene.DefaultFarmStyle,
		fmt.Sprintf("architectural and seasonal material `style`: %s", strings.Join(scene.FarmStyles(), ", ")))
	fs.StringVar(&crop, "crop", scene.DefaultFarmCrop,
		fmt.Sprintf("crop variety for crop-plot, farm-cart, and farmstead `crop`: %s", strings.Join(scene.FarmCrops(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path with sunny golden countryside lighting and hero framing")
	fs.Int64Var(&seed, "seed", scene.DefaultFarmSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("farm takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("farm needs -o <out.glb>")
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

		spec := scene.FarmSpec{
			Type:   assetType,
			Style:  style,
			Crop:   crop,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		builtScene, stats, err := scene.BuildFarm(spec)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, report, err := scene.ExportGLB(builtScene.Built, nil)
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
			_, sceneYAML, err := scene.BuildFarmSceneDoc(stats, relModel)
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

		bounds := stats.Bounds
		doc := farmResult{
			result: result{
				Version:     jsonVersion,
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
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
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
