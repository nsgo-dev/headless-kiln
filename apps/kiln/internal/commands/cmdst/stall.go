package cmdst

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

// stallCommand generates procedural medieval/fantasy marketplace stalls, merchant carts,
// bazaar props, and market square dioramas as GLB assets with an optional .scene.yaml.
var StallCommand = &clikit.Command{
	Name:    "stall",
	Summary: "Generate procedural medieval/fantasy marketplace stalls, merchant carts, and bazaar props",
	Define:  defineStall,
}

type stallResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Palette     string          `json:"palette"`
	Width       float64         `json:"width"`
	Depth       float64         `json:"depth"`
	Height      float64         `json:"height"`
	Goods       float64         `json:"goods"`
	Seed        int64           `json:"seed"`
	File        string          `json:"file"`
	SceneFile   string          `json:"sceneFile,omitempty"`
	Bytes       int             `json:"bytes"`
	Meshes      int             `json:"meshes"`
	Materials   []string        `json:"materials"`
	Vertices    int             `json:"vertices"`
	Triangles   int             `json:"triangles"`
	Bounds      *scenecore4.Box `json:"bounds"`
	HasUVs      bool            `json:"hasUVs"`
	HasTangents bool            `json:"hasTangents"`
}

func defineStall(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		marketType string
		width      float64
		depth      float64
		height     float64
		palette    string
		goods      float64
		sceneOut   string
		seed       int64
		out        string
		asJSON     bool
	)

	fs.StringVar(&marketType, "type", scenebiome.DefaultMarketType,
		fmt.Sprintf("marketplace `preset`: %s; kiln gen kit bazaar makes desert souk and caravan props", strings.Join(scenebiome.MarketTypes(), ", ")))
	fs.Float64Var(&width, "width", 0, "override stall or bazaar width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override stall or bazaar depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override stall or bazaar height in `metres` (0 uses preset default)")
	fs.StringVar(&palette, "palette", scenebiome.DefaultMarketPalette,
		fmt.Sprintf("color `palette`: %s", strings.Join(scenebiome.MarketPalettes(), ", ")))
	fs.Float64Var(&goods, "goods", scenebiome.DefaultMarketGoods, "goods fullness `0..1` for crates, bottles, rugs, and props")
	fs.StringVar(&sceneOut, "scene", "", "optional ready-to-render `.scene.yaml` file with golden-hour market lighting")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultMarketSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("stall takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("stall needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		goodsVal := goods
		spec := scenebiome.MarketSpec{
			Type:    marketType,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Palette: palette,
			Goods:   &goodsVal,
			Seed:    seed,
		}
		builtScene, stats, err := scenebiome.BuildMarket(spec)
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
			sceneBytes, err := scenebiome.BuildMarketSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := stallResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "stall",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Palette:     stats.Palette,
			Width:       stats.Width,
			Depth:       stats.Depth,
			Height:      stats.Height,
			Goods:       stats.Goods,
			Seed:        stats.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated market %s (%s, %.2fx%.2fx%.2fm, goods %.2f, seed %d, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Palette, stats.Width, stats.Depth, stats.Height, stats.Goods, stats.Seed, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
