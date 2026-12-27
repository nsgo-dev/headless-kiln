package cmdg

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

// greenhouseCommand generates procedural botanical greenhouse and conservatory prop assets.
var GreenhouseCommand = &clikit.Command{
	Name:    "greenhouse",
	Summary: "Generate procedural botanical greenhouse and conservatory prop assets (glass-house, potting-bench, terrarium-dome, planter-bed, hanging-baskets, watering-station, trellis-arbor, and conservatory)",
	Define:  grnhDefine,
}

type grnhResult struct {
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
	HasTangents bool            `json:"hasTangents"`
}

func grnhDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&assetType, "type", scenebiome.DefaultGreenhouseType,
		fmt.Sprintf("botanical greenhouse `preset`: %s; kiln gen kit botanical makes a show garden with a gazebo, koi fountain and palms, and kiln gen mesh greenhouse makes the building with its size and colors to set", strings.Join(scenebiome.GreenhouseTypes(), ", ")))
	fs.StringVar(&style, "finish", scenebiome.DefaultGreenhouseStyle,
		fmt.Sprintf("botanical material `finish`: %s", strings.Join(scenebiome.GreenhouseStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path with botanical lighting and hero framing")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultGreenhouseSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("greenhouse takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("greenhouse needs -o <out.glb>")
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

		opts := scenebiome.GreenhouseOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, rep, err := scenebiome.BuildGreenhouse(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(built, nil)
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
			sceneYAML, err := scenebiome.BuildGreenhouseSceneYAML(relModel, rep)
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

		bounds := rep.Bounds
		doc := grnhResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "greenhouse",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        rep.Type,
			Style:       rep.Style,
			Width:       rep.Width,
			Depth:       rep.Depth,
			Height:      rep.Height,
			Seed:        rep.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   rep.Materials,
			Vertices:    rep.Vertices,
			Triangles:   rep.Triangles,
			Bounds:      &bounds,
			HasTangents: rep.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if sceneOut != "" {
				fmt.Fprintf(w, "generated greenhouse %s (%s, seed=%d, %d tris, materials: %s) -> %s (%d bytes) + %s\n",
					rep.Type, rep.Style, rep.Seed, rep.Triangles, strings.Join(rep.Materials, ","), out, len(glbBytes), sceneOut)
				return
			}
			fmt.Fprintf(w, "generated greenhouse %s (%s, seed=%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				rep.Type, rep.Style, rep.Seed, rep.Triangles, strings.Join(rep.Materials, ","), out, len(glbBytes))
		})
	}
}
