package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// carnivalCommand generates procedural carnival and fairground prop assets.
var carnivalCommand = &command{
	name:    "carnival",
	summary: "Generate procedural carnival carousels, ferris wheels, ticket booths, game tents, prize wheels, popcorn carts, string lights and fairground plazas",
	define:  carnDefine,
}

type carnResult struct {
	result
	Type        string    `json:"type"`
	Style       string    `json:"style"`
	Width       float64   `json:"width"`
	Depth       float64   `json:"depth"`
	Height      float64   `json:"height"`
	Seed        int64     `json:"seed"`
	File        string    `json:"file"`
	SceneFile   string    `json:"sceneFile,omitempty"`
	Bytes       int       `json:"bytes"`
	Meshes      int       `json:"meshes"`
	Materials   []string  `json:"materials"`
	Vertices    int       `json:"vertices"`
	Triangles   int       `json:"triangles"`
	Bounds      scene.Box `json:"bounds"`
	HasUVs      bool      `json:"hasUVs"`
	HasTangents bool      `json:"hasTangents"`
	HasEmissive bool      `json:"hasEmissive"`
}

func carnDefine(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		carnType string
		style    string
		width    float64
		depth    float64
		height   float64
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&carnType, "type", scene.DefaultCarnivalType,
		fmt.Sprintf("carnival `preset`: %s", strings.Join(scene.CarnivalTypes(), ", ")))
	fs.StringVar(&style, "style", scene.DefaultCarnivalStyle,
		fmt.Sprintf("material `style`: %s", strings.Join(scene.CarnivalStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with fairground dusk, summer, neon or haunted lighting")
	fs.Int64Var(&seed, "seed", scene.DefaultCarnivalSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("carnival takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("carnival needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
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
			return usagef("-width must be positive, got %v", width)
		}
		if depthExplicit && depth <= 0 {
			return usagef("-depth must be positive, got %v", depth)
		}
		if heightExplicit && height <= 0 {
			return usagef("-height must be positive, got %v", height)
		}

		opts := scene.CarnivalOptions{
			Type:   carnType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		builtScene, carnRep, err := scene.BuildCarnival(opts)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, exportRep, err := scene.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glbBytes); err != nil {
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
			sceneYAML, err := scene.BuildCarnivalSceneYAML(filepath.ToSlash(relGLB), carnRep)
			if err != nil {
				return err
			}
			if err := media.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := carnResult{
			result: result{
				Version:     jsonVersion,
				Command:     "carnival",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        carnRep.Type,
			Style:       carnRep.Style,
			Width:       carnRep.Width,
			Depth:       carnRep.Depth,
			Height:      carnRep.Height,
			Seed:        carnRep.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      exportRep.Meshes,
			Materials:   carnRep.Materials,
			Vertices:    carnRep.Vertices,
			Triangles:   carnRep.Triangles,
			Bounds:      carnRep.Bounds,
			HasUVs:      carnRep.HasUVs,
			HasTangents: carnRep.HasTangents,
			HasEmissive: carnRep.HasEmissive,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s carnival asset [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				carnRep.Type, carnRep.Style, carnRep.Width, carnRep.Depth, carnRep.Height, carnRep.Seed, carnRep.Vertices, carnRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
