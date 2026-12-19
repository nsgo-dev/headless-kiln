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

// arcadeCommand generates procedural 80s/90s retro arcade & diner interior props:
// upright arcade cabinets, pinball tables, Wurlitzer-style jukeboxes, claw machines,
// retro vending machines, diner booths, stacked CRT monitor walls, and arcade rooms.
var ArcadeCommand = &clikit.Command{
	Name:    "arcade",
	Summary: "Generate procedural retro arcade cabinets, pinball tables, jukeboxes, claw machines, vending machines, diner booths, CRT stacks and arcade rooms",
	Define:  defineArcade,
}

type arcadeResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Theme       string         `json:"theme"`
	Glow        float64        `json:"glow"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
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
}

func defineArcade(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		arcadeType string
		theme      string
		glow       float64
		width      float64
		depth      float64
		height     float64
		sceneOut   string
		seed       int64
		out        string
		asJSON     bool
	)

	fs.StringVar(&arcadeType, "type", scenebiome.DefaultArcadeType,
		fmt.Sprintf("retro arcade prop `preset`: %s", strings.Join(scenebiome.ArcadeTypes(), ", ")))
	fs.StringVar(&theme, "theme", scenebiome.DefaultArcadeTheme,
		fmt.Sprintf("cabinet and neon color `theme`: %s", strings.Join(scenebiome.ArcadeThemes(), ", ")))
	fs.Float64Var(&glow, "glow", scenebiome.DefaultArcadeGlow,
		"emissive strength `multiplier` for marquees, CRT screens and neon tubes (0..3)")
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with moody neon arcade lighting")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultArcadeSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("arcade takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("arcade needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		var (
			glowExplicit   bool
			widthExplicit  bool
			depthExplicit  bool
			heightExplicit bool
		)
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "glow":
				glowExplicit = true
			case "width":
				widthExplicit = true
			case "depth":
				depthExplicit = true
			case "height":
				heightExplicit = true
			}
		})
		if widthExplicit && width <= 0 {
			return clikit.Usagef("-width must be positive, got %v", width)
		}
		if depthExplicit && depth <= 0 {
			return clikit.Usagef("-depth must be positive, got %v", depth)
		}
		if heightExplicit && height <= 0 {
			return clikit.Usagef("-height must be positive, got %v", height)
		}

		spec := scenebiome.ArcadeSpec{
			Type:         arcadeType,
			Theme:        theme,
			Glow:         glow,
			GlowExplicit: glowExplicit,
			Width:        width,
			Depth:        depth,
			Height:       height,
			Seed:         seed,
		}

		builtScene, stats, err := scenebiome.BuildArcade(spec)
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
			sceneYAML, err := scenebiome.BuildArcadeSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := arcadeResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "arcade",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Theme:       stats.Theme,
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
			Bounds:      stats.Bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s arcade asset [theme %s, glow %.2f] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Theme, stats.Glow, stats.Width, stats.Depth, stats.Height, stats.Seed, stats.Vertices, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
