package cmdv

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// volcanoCommand generates procedural volcanic, lava, and basalt biome props
// as GLB assets with an optional companion .scene.yaml.
var VolcanoCommand = &clikit.Command{
	Name:    "volcano",
	Summary: "Generate procedural volcanic, lava, basalt column and obsidian biome props",
	Define:  defineVolcano,
}

type volcanoResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Palette     string          `json:"palette"`
	Glow        float64         `json:"glow"`
	Width       float64         `json:"width"`
	Depth       float64         `json:"depth"`
	Height      float64         `json:"height"`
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

func defineVolcano(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		volcanoType string
		palette     string
		glow        float64
		width       float64
		depth       float64
		height      float64
		sceneOut    string
		seed        int64
		out         string
		asJSON      bool
	)

	fs.StringVar(&volcanoType, "type", scenewaterbody.DefaultVolcanoType,
		fmt.Sprintf("volcanic biome prop `preset`: %s", strings.Join(scenewaterbody.VolcanoTypes(), ", ")))
	fs.StringVar(&palette, "palette", scenewaterbody.DefaultVolcanoPalette,
		fmt.Sprintf("volcanic emissive and rock `palette`: %s", strings.Join(scenewaterbody.VolcanoPalettes(), ", ")))
	fs.Float64Var(&glow, "glow", scenewaterbody.DefaultVolcanoGlow,
		"emissive glow `intensity` for molten lava and ember veins (0..4)")
	fs.Float64Var(&width, "width", 0,
		"override asset width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0,
		"override asset depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0,
		"override asset height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional ready-to-render `.scene.yaml` file with dramatic volcanic lighting")
	fs.Int64Var(&seed, "seed", scenewaterbody.DefaultVolcanoSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("volcano takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("volcano needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		glowVal := glow
		spec := scenewaterbody.VolcanoSpec{
			Type:    volcanoType,
			Palette: palette,
			Glow:    &glowVal,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Seed:    seed,
		}
		builtScene, stats, err := scenewaterbody.BuildVolcano(spec)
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
			sceneBytes, err := scenewaterbody.BuildVolcanoSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := volcanoResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "volcano",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Palette:     stats.Palette,
			Glow:        stats.Glow,
			Width:       stats.Width,
			Depth:       stats.Depth,
			Height:      stats.Height,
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
			fmt.Fprintf(w, "generated %s %s volcano prop (glow %.2f, %.2fx%.2fx%.2fm, seed %d, %d tris) -> %s (%d bytes)%s\n",
				stats.Palette, stats.Type, stats.Glow, stats.Width, stats.Depth, stats.Height, stats.Seed, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
