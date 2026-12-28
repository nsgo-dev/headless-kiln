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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarinagen"
)

// marinaCommand generates procedural coastal marina, yacht pier, and fishing village prop assets.
var MarinaCommand = &clikit.Command{
	Name:    "marina",
	Summary: "Generate procedural coastal marina, yacht pier and fishing village prop assets (fishing trawlers, wooden piers, fish stalls, lobster traps, net racks, fuel docks, boathouses and marina cove vignettes)",
	Define:  mrnaDefineCommand,
}

type mrnaResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Output      string         `json:"output"`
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

func mrnaDefineCommand(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		style     string
		width     float64
		depth     float64
		height    float64
		sceneOut  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scenemarina.DefaultMarinaType,
		fmt.Sprintf("coastal marina `preset`: %s; kiln gen kit dock makes a boathouse among piers, cranes and buoys and kiln gen kit boathouse a rowing club house", strings.Join(scenemarina.MarinaTypes(), ", ")))
	fs.StringVar(&style, "finish", scenemarina.DefaultMarinaStyle,
		fmt.Sprintf("regional material `finish`: %s", strings.Join(scenemarina.MarinaStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` path with coastal sky and pier lantern lighting")
	fs.Int64Var(&seed, "seed", scenemarina.DefaultMarinaSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("marina takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("marina needs -o <out.glb>")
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

		opts := scenemarina.MarinaOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, mrnaRep, err := scenemarinagen.BuildMarina(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, expRep, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		sceneFile := strings.TrimSpace(sceneOut)
		if sceneFile != "" {
			if err := os.MkdirAll(filepath.Dir(sceneFile), 0o755); err != nil {
				return err
			}
			relGLB, relErr := filepath.Rel(filepath.Dir(sceneFile), out)
			if relErr != nil || relGLB == "" {
				relGLB = filepath.Base(out)
			}
			sceneYAML, err := scenemarina.BuildMarinaSceneYAML(filepath.ToSlash(relGLB), mrnaRep)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneFile, sceneYAML); err != nil {
				return err
			}
		}

		doc := mrnaResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "marina",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        mrnaRep.Type,
			Style:       mrnaRep.Style,
			Width:       mrnaRep.Width,
			Depth:       mrnaRep.Depth,
			Height:      mrnaRep.Height,
			Seed:        mrnaRep.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneFile,
			Bytes:       len(glbBytes),
			Meshes:      expRep.Meshes,
			Materials:   mrnaRep.Materials,
			Vertices:    mrnaRep.Vertices,
			Triangles:   mrnaRep.Triangles,
			Bounds:      mrnaRep.Bounds,
			HasUVs:      mrnaRep.HasUVs,
			HasTangents: mrnaRep.HasTangents,
			HasEmissive: mrnaRep.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneFile != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneFile)
			}
			fmt.Fprintf(w, "generated marina %s [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				mrnaRep.Type, mrnaRep.Style, mrnaRep.Width, mrnaRep.Depth, mrnaRep.Height, mrnaRep.Seed, mrnaRep.Vertices, mrnaRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
