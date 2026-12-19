package cmdsw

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// swampCommand generates procedural bayou, swamp cypress, stilt shack, and glowing bog props.
var SwampCommand = &clikit.Command{
	Name:    "swamp",
	Summary: "Generate procedural bayou props, bald cypress trees, stilt shacks, boardwalks, glowing mushrooms and bog dioramas",
	Define:  defineSwamp,
}

type swampResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Mood        string         `json:"mood"`
	Moss        float64        `json:"moss"`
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
	HasEmissive bool           `json:"hasEmissive"`
}

func defineSwamp(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		swampType string
		mood      string
		moss      float64
		width     float64
		depth     float64
		height    float64
		sceneOut  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&swampType, "type", scenetemple.DefaultSwampType,
		fmt.Sprintf("swamp `preset`: %s", strings.Join(scenetemple.SwampTypes(), ", ")))
	fs.StringVar(&mood, "mood", scenetemple.DefaultSwampMood,
		fmt.Sprintf("atmosphere `mood`: %s", strings.Join(scenetemple.SwampMoods(), ", ")))
	fs.Float64Var(&moss, "moss", scenetemple.DefaultSwampMoss,
		"moss draping and overgrowth `density` (0..1)")
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with foggy bayou lighting")
	fs.Int64Var(&seed, "seed", scenetemple.DefaultSwampSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("swamp takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("swamp needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		var (
			widthExplicit  bool
			depthExplicit  bool
			heightExplicit bool
			mossExplicit   bool
		)
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthExplicit = true
			case "depth":
				depthExplicit = true
			case "height":
				heightExplicit = true
			case "moss":
				mossExplicit = true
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

		spec := scenetemple.SwampSpec{
			Type:         swampType,
			Mood:         mood,
			Moss:         moss,
			MossExplicit: mossExplicit,
			Width:        width,
			Depth:        depth,
			Height:       height,
			Seed:         seed,
		}

		builtScene, stats, err := scenetemple.BuildSwamp(spec)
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
			sceneYAML, err := scenetemple.BuildSwampSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := swampResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "swamp",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Mood:        stats.Mood,
			Moss:        stats.Moss,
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
			HasEmissive: stats.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s swamp prop [%s] (%.2fx%.2fx%.2fm, moss %.2f, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Mood, stats.Width, stats.Depth, stats.Height, stats.Moss, stats.Seed, stats.Vertices, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
