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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
)

// alchemistCommand generates procedural fantasy alchemist workshop, apothecary, and potion-lab props.
var AlchemistCommand = &clikit.Command{
	Name:    "alchemist",
	Summary: "Generate procedural fantasy alchemist workshop, apothecary and potion-lab props",
	Define:  alchDefineCommand,
}

type alchResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Style       string         `json:"style"`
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

func alchDefineCommand(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		alchType string
		style    string
		width    float64
		depth    float64
		height   float64
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&alchType, "type", scenepagoda.DefaultAlchemistType,
		fmt.Sprintf("alchemist `preset`: %s", strings.Join(scenepagoda.AlchemistTypes(), ", ")))
	fs.StringVar(&style, "finish", scenepagoda.DefaultAlchemistStyle,
		fmt.Sprintf("alchemist `finish`: %s", strings.Join(scenepagoda.AlchemistStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with atmospheric arcane workshop lighting")
	fs.Int64Var(&seed, "seed", scenepagoda.DefaultAlchemistSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("alchemist takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("alchemist needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		var (
			widthExplicit  bool
			depthExplicit  bool
			heightExplicit bool
		)
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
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

		opts := scenepagoda.AlchemistOptions{
			Type:   alchType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		built, rep, err := scenepagoda.BuildAlchemist(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, glbRep, err := sceneexportglb.ExportGLB(built, nil)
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
			sceneYAML, err := scenepagoda.BuildAlchemistSceneYAML(filepath.ToSlash(relGLB), rep)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := alchResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "alchemist",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        rep.Type,
			Style:       rep.Style,
			Width:       rep.Width,
			Depth:       rep.Depth,
			Height:      rep.Height,
			Seed:        rep.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      glbRep.Meshes,
			Materials:   rep.Materials,
			Vertices:    rep.Vertices,
			Triangles:   rep.Triangles,
			Bounds:      rep.Bounds,
			HasUVs:      rep.HasUVs,
			HasTangents: rep.HasTangents,
			HasEmissive: rep.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s alchemist asset [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				rep.Type, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Seed, rep.Vertices, rep.Triangles, out, len(glbBytes), extra)
		})
	}
}
