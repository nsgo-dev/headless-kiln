package cmdb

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenebazaargen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenecaravangen"
)

// bazaarCommand generates procedural desert oasis bazaar, souk, and caravan market props
// (spice stalls, carpet looms, brass lamp stands, caravan tents, oasis fountains, amphora clusters, tea lounges, and grand bazaar plazas).
var BazaarCommand = clikit.WithStyles(&clikit.Command{
	Name:    "bazaar",
	Summary: "Generate procedural desert oasis bazaar, souk and caravan market props (spice stalls, carpet looms, brass lamp stands, caravan tents, oasis fountains, amphora clusters, tea lounges and grand bazaars), and Silk Road caravan camp props (silk pavilion, spice cart, rug loom, oasis well, brass brazier, camel saddle rack, carpet divan and a whole camp)",
	Define:  bzrkDefineCommand,
}, clikit.Builder{
	Styles:  clikit.SameNames(scenecaravangen.CaravanTypes()),
	Command: crvnCommand,
})

type bzrkResult struct {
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

func bzrkDefineCommand(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&assetType, "type", scenebazaargen.DefaultBazaarType,
		fmt.Sprintf("bazaar `preset`: %s", strings.Join(scenebazaargen.BazaarTypes(), ", ")))
	fs.StringVar(&style, "finish", scenebazaargen.DefaultBazaarStyle,
		fmt.Sprintf("material and atmosphere `finish`: %s", strings.Join(scenebazaargen.BazaarStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` path with desert souk lighting and hero framing")
	fs.Int64Var(&seed, "seed", scenebazaargen.DefaultBazaarSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("bazaar takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("bazaar needs -o <out.glb>")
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

		opts := scenebazaargen.BazaarOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, bzrkRep, err := scenebazaargen.BuildBazaar(opts)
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
			sceneYAML, err := scenebazaargen.BuildBazaarSceneYAML(filepath.ToSlash(relGLB), bzrkRep)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneFile, sceneYAML); err != nil {
				return err
			}
		}

		doc := bzrkResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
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
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneFile != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneFile)
			}
			fmt.Fprintf(w, "generated bazaar %s [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				bzrkRep.Type, bzrkRep.Style, bzrkRep.Width, bzrkRep.Depth, bzrkRep.Height, bzrkRep.Seed, bzrkRep.Vertices, bzrkRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
