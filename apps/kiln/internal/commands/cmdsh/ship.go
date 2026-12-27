package cmdsh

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// shipCommand generates procedural ships, boats, and naval vessels (galleon, longship,
// fishing-boat, cargo-barge, patrol-gunboat, rowboat) with optional open-sea .scene.yaml.
var ShipCommand = &clikit.Command{
	Name:    "ship",
	Summary: "Generate procedural ships, boats and naval vessels (.glb + optional open-sea .scene.yaml)",
	Define:  defineShip,
}

type shipResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Length      float64        `json:"length"`
	Beam        float64        `json:"beam"`
	Draft       float64        `json:"draft"`
	Sails       string         `json:"sails"`
	Palette     string         `json:"palette"`
	Waterline   bool           `json:"waterline"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file"`
	SceneFile   string         `json:"sceneFile,omitempty"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Nodes       []string       `json:"nodes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

func defineShip(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		shipType  string
		length    float64
		sails     string
		palette   string
		waterline bool
		sceneOut  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&shipType, "type", scenebiome.DefaultShipType, "vessel `type`: "+strings.Join(scenebiome.ShipTypes(), ", ")+"; kiln gen mesh ship makes simple low-poly ships in any colors, among them a caravel, a freighter and a starfighter, and kiln gen mesh galleon, longship, fishingboat, patrolboat and boat are the full version of galleon, longship, fishing-boat, patrol-gunboat and rowboat")
	fs.Float64Var(&length, "length", 0, "overall hull length in `metres` (0 uses the preset default: 24 galleon, 16 longship, 9 fishing-boat, 18 cargo-barge, 15 patrol-gunboat, 4.2 rowboat)")
	fs.StringVar(&sails, "sails", scenebiome.DefaultShipSails, "sail deployment `state` on sailing vessels: "+strings.Join(scenebiome.ShipSailStates(), ", "))
	fs.StringVar(&palette, "palette", scenebiome.DefaultShipPalette, "hull, trim and sail color `palette`: "+strings.Join(scenebiome.ShipPalettes(), ", "))
	fs.BoolVar(&waterline, "waterline", false, "align the hull waterline to Y=0 so the vessel floats on a Y=0 sea plane (false grounds the keel at Y=0)")
	fs.StringVar(&sceneOut, "scene", "", "optional companion `.scene.yaml` file with open-sea lighting and hero framing")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultShipSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("ship takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("ship needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		lengthSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "length" {
				lengthSet = true
			}
		})
		if lengthSet && length <= 0 {
			return clikit.Usagef("-length must be positive, got %v", length)
		}

		spec := scenebiome.ShipSpec{
			Type:      shipType,
			Length:    length,
			Sails:     sails,
			Palette:   palette,
			Waterline: waterline,
			Seed:      seed,
		}
		builtScene, stats, err := scenebiome.BuildShip(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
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
			sceneBytes, err := scenebiome.BuildShipSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		doc := shipResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "ship",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Length:      stats.Length,
			Beam:        stats.Beam,
			Draft:       stats.Draft,
			Sails:       stats.Sails,
			Palette:     stats.Palette,
			Waterline:   stats.Waterline,
			Seed:        stats.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Nodes:       stats.Nodes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      stats.Bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
			HasEmissive: stats.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated ship %s [%s, sails=%s] (L=%.1fm, B=%.1fm, %d tris, materials: %s) -> %s (%d bytes)%s\n",
				stats.Type, stats.Palette, stats.Sails, stats.Length, stats.Beam, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes), extra)
		})
	}
}
