package cmdl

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// labCommand generates procedural sci-fi research lab equipment, cryo-pods, server racks,
// bio-containment tanks, holo-tables, med-bays, lab benches, containment doors, and full research bays.
var LabCommand = &clikit.Command{
	Name:    "lab",
	Summary: "Generate procedural sci-fi research lab equipment, cryo-pods, server racks and bio-containment kits",
	Define:  defineLab,
}

type labResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Theme       string          `json:"theme"`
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

func defineLab(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		labType  string
		theme    string
		glow     float64
		width    float64
		depth    float64
		height   float64
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&labType, "type", scenebiome.DefaultLabType,
		fmt.Sprintf("sci-fi lab asset `preset`: %s", strings.Join(scenebiome.LabTypes(), ", ")))
	fs.StringVar(&theme, "theme", scenebiome.DefaultLabTheme,
		fmt.Sprintf("lab material and lighting `theme`: %s", strings.Join(scenebiome.LabThemes(), ", ")))
	fs.Float64Var(&glow, "glow", scenebiome.DefaultLabGlow,
		"emissive glow `intensity` (0..3) for bio-fluid, holograms and status LEDs")
	fs.Float64Var(&width, "width", 0,
		"override asset width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0,
		"override asset depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0,
		"override asset height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` file with cool clinical sci-fi lab lighting and hero framing")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultLabSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("lab takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("lab needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		glowVal := glow
		spec := scenebiome.LabSpec{
			Type:   labType,
			Theme:  theme,
			Glow:   &glowVal,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		builtScene, stats, err := scenebiome.BuildLab(spec)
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
			sceneBytes, err := scenebiome.BuildLabSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := labResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "lab",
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
			Bounds:      &bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s lab [%s] (glow %.2f, %.2fx%.2fx%.2fm, seed %d, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Theme, stats.Glow, stats.Width, stats.Depth, stats.Height, stats.Seed, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
