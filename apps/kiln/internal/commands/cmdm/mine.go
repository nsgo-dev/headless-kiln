package cmdm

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// mineCommand generates procedural underground mine portals, timber frames, ore veins,
// hoists, ore chutes, rail switches, explosive crates and miniature mine chambers.
var MineCommand = &clikit.Command{
	Name:    "mine",
	Summary: "Generate procedural underground mine shafts, portals, ore veins and mining machinery props (.glb + optional .scene.yaml)",
	Define:  defineMine,
}

type mineResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Ore         string          `json:"ore"`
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
	HasNormals  bool            `json:"hasNormals"`
	HasTangents bool            `json:"hasTangents"`
}

func defineMine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		mineType string
		ore      string
		width    float64
		depth    float64
		height   float64
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&mineType, "type", scenevertex.DefaultMineType,
		fmt.Sprintf("mine `preset`: %s", strings.Join(scenevertex.MineTypes(), ", ")))
	fs.StringVar(&ore, "ore", scenevertex.DefaultMineOre,
		fmt.Sprintf("ore mineral `variant`: %s", strings.Join(scenevertex.MineOres(), ", ")))
	fs.Float64Var(&width, "width", 0,
		"width override in `metres` (omit for preset default)")
	fs.Float64Var(&depth, "depth", 0,
		"depth override in `metres` (omit for preset default)")
	fs.Float64Var(&height, "height", 0,
		"height override in `metres` (omit for preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` file with underground lantern lighting and camera framing")
	fs.Int64Var(&seed, "seed", scenevertex.DefaultMineSeed,
		"deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("mine takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("mine needs -o <mine.glb>")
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

		spec := scenevertex.MineSpec{
			Type:   mineType,
			Ore:    ore,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		builtScene, stats, err := scenevertex.BuildMine(spec)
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
			sceneBytes, err := scenevertex.BuildMineSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := mineResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "mine",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Ore:         stats.Ore,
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
			HasNormals:  stats.HasNormals,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris, %d mats) -> %s (%d bytes)%s\n",
				stats.Type, stats.Ore, stats.Width, stats.Depth, stats.Height, stats.Seed,
				stats.Vertices, stats.Triangles, len(stats.Materials), out, len(glbBytes), extra)
		})
	}
}
