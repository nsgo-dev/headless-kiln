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

// bazaarCommand generates procedural desert oasis bazaar, souk, and caravan market props
// (spice stalls, carpet looms, brass lamp stands, caravan tents, oasis fountains, amphora clusters, tea lounges, and grand bazaar plazas).
var bazaarCommand = &command{
	name:    "bazaar",
	summary: "Generate procedural desert oasis bazaar, souk and caravan market props (spice stalls, carpet looms, brass lamp stands, caravan tents, oasis fountains, amphora clusters, tea lounges and grand bazaars)",
	define:  bzrkDefineCommand,
}

type bzrkResult struct {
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

func bzrkDefineCommand(a *app, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&assetType, "type", scene.DefaultBazaarType,
		fmt.Sprintf("bazaar `preset`: %s", strings.Join(scene.BazaarTypes(), ", ")))
	fs.StringVar(&style, "style", scene.DefaultBazaarStyle,
		fmt.Sprintf("material and atmosphere `style`: %s", strings.Join(scene.BazaarStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` path with desert souk lighting and hero framing")
	fs.Int64Var(&seed, "seed", scene.DefaultBazaarSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("bazaar takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("bazaar needs -o <out.glb>")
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

		opts := scene.BazaarOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, bzrkRep, err := scene.BuildBazaar(opts)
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
			sceneYAML, err := scene.BuildBazaarSceneYAML(filepath.ToSlash(relGLB), bzrkRep)
			if err != nil {
				return err
			}
			if err := media.WriteFile(sceneFile, sceneYAML); err != nil {
				return err
			}
		}

		doc := bzrkResult{
			result: result{
				Version:     jsonVersion,
				Command:     "bazaar",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        bzrkRep.Type,
			Style:       bzrkRep.Style,
			Width:       bzrkRep.Width,
			Depth:       bzrkRep.Depth,
			Height:      bzrkRep.Height,
			Seed:        bzrkRep.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneFile,
			Bytes:       len(glbBytes),
			Meshes:      expRep.Meshes,
			Materials:   bzrkRep.Materials,
			Vertices:    bzrkRep.Vertices,
			Triangles:   bzrkRep.Triangles,
			Bounds:      bzrkRep.Bounds,
			HasUVs:      bzrkRep.HasUVs,
			HasTangents: bzrkRep.HasTangents,
			HasEmissive: bzrkRep.HasEmissive,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			extra := ""
			if sceneFile != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneFile)
			}
			fmt.Fprintf(w, "generated bazaar %s [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				bzrkRep.Type, bzrkRep.Style, bzrkRep.Width, bzrkRep.Depth, bzrkRep.Height, bzrkRep.Seed, bzrkRep.Vertices, bzrkRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
