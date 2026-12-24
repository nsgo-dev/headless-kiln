package cmdp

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
)

// prisonCommand generates procedural prison, cellblock, and detention facility prop assets.
var PrisonCommand = &clikit.Command{
	Name:    "prison",
	Summary: "Generate procedural prison cell bars, bunk cots, guard towers, interrogation tables, security gates, cafeteria benches, searchlight posts and cellblock wings",
	Define:  prsnDefine,
}

type prsnResult struct {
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

func prsnDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		prsnType string
		style    string
		width    float64
		depth    float64
		height   float64
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&prsnType, "type", scenepyramid.DefaultPrisonType,
		fmt.Sprintf("prison `preset`: %s", strings.Join(scenepyramid.PrisonTypes(), ", ")))
	fs.StringVar(&style, "finish", scenepyramid.DefaultPrisonStyle,
		fmt.Sprintf("material `finish`: %s", strings.Join(scenepyramid.PrisonStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with detention lighting and camera framing")
	fs.Int64Var(&seed, "seed", scenepyramid.DefaultPrisonSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("prison takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("prison needs -o <out.glb>")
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

		opts := scenepyramid.PrisonOptions{
			Type:   prsnType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		built, prsnRep, err := scenepyramid.BuildPrison(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, exportRep, err := sceneexportglb.ExportGLB(built, nil)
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
			sceneYAML, err := scenepyramid.BuildPrisonSceneYAML(prsnRep, filepath.ToSlash(relGLB))
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := prsnResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "prison",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        prsnRep.Type,
			Style:       prsnRep.Style,
			Width:       prsnRep.Width,
			Depth:       prsnRep.Depth,
			Height:      prsnRep.Height,
			Seed:        prsnRep.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      exportRep.Meshes,
			Materials:   prsnRep.Materials,
			Vertices:    prsnRep.Vertices,
			Triangles:   prsnRep.Triangles,
			Bounds:      prsnRep.Bounds,
			HasUVs:      prsnRep.HasUVs,
			HasTangents: prsnRep.HasTangents,
			HasEmissive: prsnRep.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s prison asset [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				prsnRep.Type, prsnRep.Style, prsnRep.Width, prsnRep.Depth, prsnRep.Height, prsnRep.Seed, prsnRep.Vertices, prsnRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
