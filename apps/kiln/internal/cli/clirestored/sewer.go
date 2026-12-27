package clirestored

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
)

// sewerCommand generates procedural modular underground sewer tunnels, culverts, sluice gates,
// drain grates, pipe clusters, manhole shafts, and cistern chamber dioramas.
var SewerCommand = &cliassemble2.Command{
	Name:    "sewer",
	Summary: "Generate procedural modular underground sewer tunnels, culverts, sluice gates, grates, pipes and cisterns",
	Define:  defineSewer,
}

type SewerResult struct {
	clicore.JSONResult
	File      string                  `json:"file,omitempty"`
	SceneFile string                  `json:"sceneFile,omitempty"`
	Bytes     int                     `json:"bytes,omitempty"`
	Meshes    int                     `json:"meshes,omitempty"`
	Materials int                     `json:"materials,omitempty"`
	Stats     *scenetemple.SewerStats `json:"stats,omitempty"`
}

func defineSewer(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		sewerType string
		style     string
		water     string
		width     float64
		depth     float64
		height    float64
		sceneOut  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&sewerType, "type", scenetemple.DefaultSewerType,
		fmt.Sprintf("modular sewer `preset`: %s; kiln gen mesh sewer makes tunnels and chambers with their length, lamps, grates and colors to set", strings.Join(scenetemple.SewerTypes(), ", ")))
	fs.StringVar(&style, "finish", scenetemple.DefaultSewerStyle,
		fmt.Sprintf("masonry/concrete PBR `finish`: %s", strings.Join(scenetemple.SewerStyles(), ", ")))
	fs.StringVar(&water, "water", scenetemple.DefaultSewerWater,
		fmt.Sprintf("drainage liquid `mode`: %s", strings.Join(scenetemple.SewerWaterModes(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "", "optional ready-to-render `.scene.yaml` file with underground sewer lighting and framing")
	fs.Int64Var(&seed, "seed", scenetemple.DefaultSewerSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clicore.Usagef("sewer takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clicore.Usagef("sewer needs -o <sewer.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		if width < 0 {
			return clicore.Usagef("-width must be non-negative, got %v", width)
		}
		if depth < 0 {
			return clicore.Usagef("-depth must be non-negative, got %v", depth)
		}
		if height < 0 {
			return clicore.Usagef("-height must be non-negative, got %v", height)
		}

		spec := scenetemple.SewerSpec{
			Type:   sewerType,
			Style:  style,
			Water:  water,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		builtScene, stats, err := scenetemple.BuildSewer(spec)
		if err != nil {
			return clicore.Usagef("%v", err)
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
			sceneBytes, err := scenetemple.BuildSewerSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		doc := SewerResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "sewer",
				Diagnostics: []diag.Diagnostic{},
			},
			File:      out,
			SceneFile: sceneOut,
			Bytes:     len(glbBytes),
			Meshes:    report.Meshes,
			Materials: report.Materials,
			Stats:     &stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s %s sewer (water %s, %.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				stats.Style, stats.Type, stats.Water, stats.Width, stats.Depth, stats.Height, stats.Seed, stats.Vertices, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
