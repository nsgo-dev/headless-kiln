package cmdsu

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// subwayCommand generates procedural metro / subway station and underground transit prop assets.
var SubwayCommand = &clikit.Command{
	Name:    "subway",
	Summary: "Generate procedural metro / subway station and underground transit prop assets (turnstiles, ticket kiosks, platform benches, tile pillars, route signs, subway cars, escalator banks, and station platform vignettes)",
	Define:  subwDefine,
}

type subwResult struct {
	clikit.Result
	Type        string     `json:"type"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Seed        int64      `json:"seed"`
	Output      string     `json:"output"`
	File        string     `json:"file"`
	SceneFile   string     `json:"sceneFile,omitempty"`
	Bytes       int        `json:"bytes"`
	Meshes      int        `json:"meshes"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Bounds      *scene.Box `json:"bounds"`
	HasTangents bool       `json:"hasTangents"`
}

func subwDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&assetType, "type", scene.DefaultSubwayType,
		fmt.Sprintf("metro / subway prop `preset`: %s", strings.Join(scene.SubwayTypes(), ", ")))
	fs.StringVar(&style, "style", scene.DefaultSubwayStyle,
		fmt.Sprintf("station architectural `style`: %s", strings.Join(scene.SubwayStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path with underground transit lighting and hero framing")
	fs.Int64Var(&seed, "seed", scene.DefaultSubwaySeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("subway takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("subway needs -o <out.glb>")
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

		opts := scene.SubwayOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, rep, err := scene.BuildSubway(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, expReport, err := scene.ExportGLB(built, nil)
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
			sceneYAML, err := scene.BuildSubwaySceneYAML(rep, relModel)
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
		doc := subwResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "subway",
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
			Meshes:      expReport.Meshes,
			Materials:   rep.Materials,
			Vertices:    rep.Vertices,
			Triangles:   rep.Triangles,
			Bounds:      &bounds,
			HasTangents: rep.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if sceneOut != "" {
				fmt.Fprintf(w, "generated subway %s (%s, seed=%d, %d tris, materials: %s) -> %s (%d bytes) + %s\n",
					rep.Type, rep.Style, rep.Seed, rep.Triangles, strings.Join(rep.Materials, ","), out, len(glbBytes), sceneOut)
				return
			}
			fmt.Fprintf(w, "generated subway %s (%s, seed=%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				rep.Type, rep.Style, rep.Seed, rep.Triangles, strings.Join(rep.Materials, ","), out, len(glbBytes))
		})
	}
}
