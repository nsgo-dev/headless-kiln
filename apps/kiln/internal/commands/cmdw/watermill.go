package cmdw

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// watermillCommand generates procedural medieval timber watermill, paddle wheel, millstone hopper,
// sluice gate, water flume, flour sack pallet, grain hoist, and mill gearbox prop assets.
var WatermillCommand = &clikit.Command{
	Name:    "watermill",
	Summary: "Generate procedural medieval timber watermill, paddle wheel, millstone hopper, sluice gate, water flume, flour sack pallet, grain hoist, and mill gearbox assets",
	Define:  wtmlDefine,
}

type wtmlResult struct {
	clikit.Result
	Type        string          `json:"type"`
	Style       string          `json:"style"`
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
	HasUVs      bool            `json:"hasUVs"`
	HasTangents bool            `json:"hasTangents"`
	HasEmissive bool            `json:"hasEmissive"`
}

func wtmlDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		style     string
		width     float64
		depth     float64
		height    float64
		scenePath string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scenevfx.DefaultWatermillType,
		fmt.Sprintf("medieval watermill `preset`: %s", strings.Join(scenevfx.WatermillTypes(), ", ")))
	fs.StringVar(&style, "finish", scenevfx.DefaultWatermillStyle,
		fmt.Sprintf("regional material `finish`: %s", strings.Join(scenevfx.WatermillStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path with riverside daylight lighting and hero framing")
	fs.Int64Var(&seed, "seed", scenevfx.DefaultWatermillSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("watermill takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("watermill needs -o <out.glb>")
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

		opts := scenevfx.WatermillOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, report, err := scenevfx.BuildWatermill(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, expReport, err := sceneexportglb.ExportGLB(built, nil)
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
			sceneYAML, err := scenevfx.BuildWatermillSceneYAML(relModel, report)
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

		bounds := report.Bounds
		doc := wtmlResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "watermill",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        report.Type,
			Style:       report.Style,
			Width:       report.Width,
			Depth:       report.Depth,
			Height:      report.Height,
			Seed:        report.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      expReport.Meshes,
			Materials:   report.Materials,
			Vertices:    report.Vertices,
			Triangles:   report.Triangles,
			Bounds:      &bounds,
			HasUVs:      report.HasUVs,
			HasTangents: report.HasTangents,
			HasEmissive: report.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if sceneOut != "" {
				fmt.Fprintf(w, "generated watermill %s (%s, seed=%d, %d tris, materials: %s) -> %s (%d bytes) + %s\n",
					report.Type, report.Style, report.Seed, report.Triangles, strings.Join(report.Materials, ","), out, len(glbBytes), sceneOut)
				return
			}
			fmt.Fprintf(w, "generated watermill %s (%s, seed=%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				report.Type, report.Style, report.Seed, report.Triangles, strings.Join(report.Materials, ","), out, len(glbBytes))
		})
	}
}
