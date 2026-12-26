package cmdc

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

// crystalCommand generates procedural fantasy crystal clusters, geodes, runestones,
// magic portals, floating obelisks, mana lanterns, and ley pylons as GLB assets
// with an optional companion .scene.yaml.
var CrystalCommand = &clikit.Command{
	Name:    "crystal",
	Summary: "Generate procedural fantasy crystal clusters, geodes, runestones, magic portals and arcane props",
	Define:  defineCrystal,
}

type crystalResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Color       string          `json:"color"`
	Glow        float64         `json:"glow"`
	Shards      int             `json:"shards"`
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

func defineCrystal(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		crystalType string
		color       string
		glow        float64
		shards      int
		height      float64
		sceneOut    string
		seed        int64
		out         string
		asJSON      bool
	)

	fs.StringVar(&crystalType, "type", scenebiome.DefaultCrystalType,
		fmt.Sprintf("crystal or arcane prop `preset`: %s; kiln gen mesh crystal makes clusters, spires, geodes and ore nodes of any color and number of sides, with or without a rock base", strings.Join(scenebiome.CrystalTypes(), ", ")))
	fs.StringVar(&color, "color", scenebiome.DefaultCrystalColor,
		fmt.Sprintf("mineral and arcane `color`: %s", strings.Join(scenebiome.CrystalColors(), ", ")))
	fs.Float64Var(&glow, "glow", scenebiome.DefaultCrystalGlow,
		"emissive glow `intensity` (0..3; 0 disables crystal core, rune, and vortex glow)")
	fs.IntVar(&shards, "shards", scenebiome.DefaultCrystalShards,
		"number of crystal `spires` or orbiting shards (1..64)")
	fs.Float64Var(&height, "height", 0,
		"override asset height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional ready-to-render `.scene.yaml` file with moody arcane cavern lighting")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultCrystalSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("crystal takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("crystal needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		glowVal := glow
		spec := scenebiome.CrystalSpec{
			Type:   crystalType,
			Color:  color,
			Glow:   &glowVal,
			Shards: shards,
			Height: height,
			Seed:   seed,
		}
		builtScene, stats, err := scenebiome.BuildCrystal(spec)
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
			sceneBytes, err := scenebiome.BuildCrystalSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := crystalResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "crystal",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Color:       stats.Color,
			Glow:        stats.Glow,
			Shards:      stats.Shards,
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
			fmt.Fprintf(w, "generated %s %s crystal (glow %.2f, shards %d, height %.2fm, seed %d, %d tris) -> %s (%d bytes)%s\n",
				stats.Color, stats.Type, stats.Glow, stats.Shards, stats.Height, stats.Seed, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
