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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
)

// templeCommand generates procedural ancient temple, pyramid, colonnade, sanctum altar,
// torii gate, pagoda, pylon gate, and courtyard complex architecture kits.
var TempleCommand = &clikit.Command{
	Name:    "temple",
	Summary: "Generate procedural ancient temples, step pyramids, colonnades, sanctum altars, torii gates, pagodas and pylon gates",
	Define:  defineTemple,
}

type templeResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Tiers       int            `json:"tiers"`
	Weathered   float64        `json:"weathered"`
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

func defineTemple(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		templeType string
		style      string
		tiers      int
		weathered  float64
		width      float64
		depth      float64
		height     float64
		sceneOut   string
		seed       int64
		out        string
		asJSON     bool
	)

	fs.StringVar(&templeType, "type", scenetemple.DefaultTempleType,
		fmt.Sprintf("temple architecture `preset`: %s", strings.Join(scenetemple.TempleTypes(), ", ")))
	fs.StringVar(&style, "finish", scenetemple.DefaultTempleStyle,
		fmt.Sprintf("stone/timber/trim material `finish`: %s", strings.Join(scenetemple.TempleStyles(), ", ")))
	fs.IntVar(&tiers, "tiers", scenetemple.DefaultTempleTiers,
		fmt.Sprintf("number of terraces on step-pyramid or stories on pagoda `count` (%d..%d)", scenetemple.MinTempleTiers, scenetemple.MaxTempleTiers))
	fs.Float64Var(&weathered, "weathered", scenetemple.DefaultTempleWeathered,
		"moss tint, age darkening and stone roughness variation `amount` (0..1)")
	fs.Float64Var(&width, "width", 0, "override temple width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override temple depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override temple height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with golden-hour sunlit monumental lighting")
	fs.Int64Var(&seed, "seed", scenetemple.DefaultTempleSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("temple takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("temple needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		var (
			tiersExplicit     bool
			weatheredExplicit bool
			widthExplicit     bool
			depthExplicit     bool
			heightExplicit    bool
		)
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "tiers":
				tiersExplicit = true
			case "weathered":
				weatheredExplicit = true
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

		spec := scenetemple.TempleSpec{
			Type:              templeType,
			Style:             style,
			Tiers:             tiers,
			TiersExplicit:     tiersExplicit,
			Weathered:         weathered,
			WeatheredExplicit: weatheredExplicit,
			Width:             width,
			Depth:             depth,
			Height:            height,
			Seed:              seed,
		}

		builtScene, stats, err := scenetemple.BuildTemple(spec)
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
			sceneYAML, err := scenetemple.BuildTempleSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := templeResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "temple",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Style:       stats.Style,
			Tiers:       stats.Tiers,
			Weathered:   stats.Weathered,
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
			fmt.Fprintf(w, "generated %s %s temple (tiers %d, %.2fx%.2fx%.2fm, weathered %.2f, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				stats.Style, stats.Type, stats.Tiers, stats.Width, stats.Depth, stats.Height, stats.Weathered, stats.Seed, stats.Vertices, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
