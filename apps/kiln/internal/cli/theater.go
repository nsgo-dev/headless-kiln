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

// theaterCommand generates procedural theater, concert stage, and vintage cinema prop assets.
var theaterCommand = &command{
	name:    "theater",
	summary: "Generate procedural proscenium stages, velvet seats, spotlight rigs, Art Deco ticket marquees, orchestra stands, 35mm film projectors, stage curtains and grand auditoriums",
	define:  thtrDefine,
}

type thtrResult struct {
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

func thtrDefine(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		thtrType string
		style    string
		width    float64
		depth    float64
		height   float64
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&thtrType, "type", scene.DefaultTheaterType,
		fmt.Sprintf("theater `preset`: %s", strings.Join(scene.TheaterTypes(), ", ")))
	fs.StringVar(&style, "style", scene.DefaultTheaterStyle,
		fmt.Sprintf("material `style`: %s", strings.Join(scene.TheaterStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with opera, Art Deco, noir or concert lighting")
	fs.Int64Var(&seed, "seed", scene.DefaultTheaterSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("theater takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("theater needs -o <out.glb>")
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

		opts := scene.TheaterOptions{
			Type:   thtrType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		built, thtrRep, err := scene.BuildTheater(opts)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, exportRep, err := scene.ExportGLB(built, nil)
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
			sceneYAML, err := scene.BuildTheaterSceneYAML(filepath.ToSlash(relGLB), thtrRep)
			if err != nil {
				return err
			}
			if err := media.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := thtrResult{
			result: result{
				Version:     jsonVersion,
				Command:     "theater",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        thtrRep.Type,
			Style:       thtrRep.Style,
			Width:       thtrRep.Width,
			Depth:       thtrRep.Depth,
			Height:      thtrRep.Height,
			Seed:        thtrRep.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      exportRep.Meshes,
			Materials:   thtrRep.Materials,
			Vertices:    thtrRep.Vertices,
			Triangles:   thtrRep.Triangles,
			Bounds:      thtrRep.Bounds,
			HasUVs:      thtrRep.HasUVs,
			HasTangents: thtrRep.HasTangents,
			HasEmissive: thtrRep.HasEmissive,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s theater asset [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				thtrRep.Type, thtrRep.Style, thtrRep.Width, thtrRep.Depth, thtrRep.Height, thtrRep.Seed, thtrRep.Vertices, thtrRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
