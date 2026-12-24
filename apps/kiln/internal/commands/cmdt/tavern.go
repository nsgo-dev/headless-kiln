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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// tavernCommand generates procedural medieval tavern and inn interior assets
// (bar counters, stone hearths, feast tables, wine racks, wheel chandeliers, booths, keg stands, and tavern hall dioramas).
var TavernCommand = &clikit.Command{
	Name:    "tavern",
	Summary: "Generate procedural medieval tavern and inn interior assets (bar counters, hearths, feast tables, wine racks, chandeliers, booths, keg stands, and tavern hall dioramas)",
	Define:  defineTavern,
}

type tavernResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Style       string          `json:"style"`
	Clutter     float64         `json:"clutter"`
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

func defineTavern(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		style     string
		clutter   float64
		width     float64
		depth     float64
		height    float64
		scenePath string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scenebiome.DefaultTavernType,
		fmt.Sprintf("tavern interior `preset`: %s", strings.Join(scenebiome.TavernTypes(), ", ")))
	fs.StringVar(&style, "finish", scenebiome.DefaultTavernStyle,
		fmt.Sprintf("material and wood `finish`: %s", strings.Join(scenebiome.TavernStyles(), ", ")))
	fs.Float64Var(&clutter, "clutter", scenebiome.DefaultTavernClutter, "prop clutter `density` in [0, 1] (tankards, bottles, candles, plates, casks)")
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path with warm hearth and candlelight framing")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultTavernSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("tavern takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("tavern needs -o <out.glb>")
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

		clutterVal := clutter
		spec := scenebiome.TavernSpec{
			Type:    assetType,
			Style:   style,
			Clutter: &clutterVal,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Seed:    seed,
		}
		builtScene, stats, err := scenebiome.BuildTavern(spec)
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
			_, sceneYAML, err := scenebiome.BuildTavernSceneDoc(stats, relModel)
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
		doc := tavernResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "tavern",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Style:       stats.Style,
			Clutter:     stats.Clutter,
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
				fmt.Fprintf(w, "generated tavern %s (%s, clutter=%.2f, seed=%d, %d tris, materials: %s) -> %s (%d bytes) + %s\n",
					stats.Type, stats.Style, stats.Clutter, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes), sceneOut)
				return
			}
			fmt.Fprintf(w, "generated tavern %s (%s, clutter=%.2f, seed=%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Style, stats.Clutter, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
