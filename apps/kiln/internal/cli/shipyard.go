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

// shipyardCommand generates procedural drydock shipyard, hull-cradle, and naval repair yard prop assets.
var shipyardCommand = &command{
	name:    "shipyard",
	summary: "Generate procedural drydock shipyard, hull-cradle and naval repair yard prop assets (keel cradles, ship rib frames, drydock gates, gantry winches, rope walks, pitch cauldrons, sail loft tables and shipyard bay vignettes)",
	define:  shydDefineCommand,
}

type shydResult struct {
	result
	Type        string    `json:"type"`
	Style       string    `json:"style"`
	Width       float64   `json:"width"`
	Depth       float64   `json:"depth"`
	Height      float64   `json:"height"`
	Seed        int64     `json:"seed"`
	Output      string    `json:"output"`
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

func shydDefineCommand(a *app, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&assetType, "type", scene.DefaultShipyardType,
		fmt.Sprintf("drydock shipyard `preset`: %s", strings.Join(scene.ShipyardTypes(), ", ")))
	fs.StringVar(&style, "style", scene.DefaultShipyardStyle,
		fmt.Sprintf("maritime material `style`: %s", strings.Join(scene.ShipyardStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` path with maritime sky and pitch furnace lighting")
	fs.Int64Var(&seed, "seed", scene.DefaultShipyardSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("shipyard takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("shipyard needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["width"] && width <= 0 {
			return usagef("-width must be positive, got %v", width)
		}
		if set["depth"] && depth <= 0 {
			return usagef("-depth must be positive, got %v", depth)
		}
		if set["height"] && height <= 0 {
			return usagef("-height must be positive, got %v", height)
		}

		opts := scene.ShipyardOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, shydRep, err := scene.BuildShipyard(opts)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, expRep, err := scene.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glbBytes); err != nil {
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
			sceneYAML, err := scene.BuildShipyardSceneYAML(filepath.ToSlash(relGLB), shydRep)
			if err != nil {
				return err
			}
			if err := media.WriteFile(sceneFile, sceneYAML); err != nil {
				return err
			}
		}

		doc := shydResult{
			result: result{
				Version:     jsonVersion,
				Command:     "shipyard",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        shydRep.Type,
			Style:       shydRep.Style,
			Width:       shydRep.Width,
			Depth:       shydRep.Depth,
			Height:      shydRep.Height,
			Seed:        shydRep.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneFile,
			Bytes:       len(glbBytes),
			Meshes:      expRep.Meshes,
			Materials:   shydRep.Materials,
			Vertices:    shydRep.Vertices,
			Triangles:   shydRep.Triangles,
			Bounds:      shydRep.Bounds,
			HasUVs:      shydRep.HasUVs,
			HasTangents: shydRep.HasTangents,
			HasEmissive: shydRep.HasEmissive,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			extra := ""
			if sceneFile != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneFile)
			}
			fmt.Fprintf(w, "generated shipyard %s [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				shydRep.Type, shydRep.Style, shydRep.Width, shydRep.Depth, shydRep.Height, shydRep.Seed, shydRep.Vertices, shydRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
