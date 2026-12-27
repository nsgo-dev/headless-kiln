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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// bridgeCommand generates procedural game bridges and elevated walkways or a full 4-style kit.
var BridgeCommand = clikit.WithStyles(&clikit.Command{
	Name:    "bridge",
	Summary: "Generate procedural game bridges and elevated walkways or a full 4-style kit, footbridges of wood, stone, rope and steel grating, a stone viaduct, a riveted steel truss, Japanese drum bridges, and medieval and Venetian footbridges",
	Define:  defineBridge,
}, clikit.Builder{
	Styles:  [][2]string{{"wood-footbridge", "wood"}, {"stone-footbridge", "stone"}, {"rope", "rope"}, {"grated-catwalk", "catwalk"}, {"japanese", "japanese"}},
	Command: mfbrCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"stone-viaduct", "stone"}, {"steel", "steel"}, {"taiko-timber", "timber"}, {"medieval", "medieval"}, {"taiko-footbridge", "taiko-footbridge"}, {"venetian", "venetian"}},
	Command: mbrgaCommand,
})

type bridgeItemOutput struct {
	Style       string         `json:"style"`
	File        string         `json:"file"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type bridgeResult struct {
	clikit.Result
	Style       string             `json:"style"`
	Length      float64            `json:"length"`
	Width       float64            `json:"width"`
	Height      float64            `json:"height"`
	Arches      int                `json:"arches,omitempty"`
	ArchRise    float64            `json:"archRise,omitempty"`
	Sag         float64            `json:"sag,omitempty"`
	Seed        int64              `json:"seed"`
	File        string             `json:"file,omitempty"`
	OutDir      string             `json:"outDir,omitempty"`
	Bytes       int                `json:"bytes,omitempty"`
	Meshes      int                `json:"meshes,omitempty"`
	Materials   []string           `json:"materials,omitempty"`
	Vertices    int                `json:"vertices,omitempty"`
	Triangles   int                `json:"triangles,omitempty"`
	Bounds      *scenecore4.Box    `json:"bounds,omitempty"`
	HasTangents bool               `json:"hasTangents,omitempty"`
	Bridges     []bridgeItemOutput `json:"bridges,omitempty"`
}

func defineBridge(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		style          string
		length         float64
		width          float64
		height         float64
		arches         int
		archRise       float64
		sag            float64
		seed           int64
		deckColor      string
		structureColor string
		railingColor   string
		metalColor     string
		out            string
		outDir         string
		asJSON         bool
	)
	fs.StringVar(&style, "style", sceneobject.BridgeStyleStoneArch, "bridge `style`: stone-arch, suspension, timber, catwalk, or kit (all 4 styles); kiln gen mesh ropebridge is the full version of suspension and kiln gen mesh catwalk of catwalk")
	fs.Float64Var(&length, "length", sceneobject.DefaultBridgeLength, "bridge span length along Z in `metres`")
	fs.Float64Var(&width, "width", sceneobject.DefaultBridgeWidth, "bridge deck width along X in `metres`")
	fs.Float64Var(&height, "height", sceneobject.DefaultBridgeHeight, "pier depth below deck (or tower height for suspension) in `metres`")
	fs.IntVar(&arches, "arches", sceneobject.DefaultBridgeArches, "arch bay count `N` for stone-arch bridges (1-5)")
	fs.Float64Var(&archRise, "arch-rise", 0, "arch vault rise in `metres` for stone-arch bridges (0 uses automatic rise)")
	fs.Float64Var(&sag, "sag", sceneobject.DefaultBridgeSag, "mid-span catenary sag in `metres` for suspension bridges")
	fs.Int64Var(&seed, "seed", sceneobject.DefaultBridgeSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&deckColor, "deck-color", "", "deck material base sRGB `#rrggbb` color override (empty uses style default)")
	fs.StringVar(&structureColor, "structure-color", "", "structure material base sRGB `#rrggbb` color override (empty uses style default)")
	fs.StringVar(&railingColor, "railing-color", "", "railing material base sRGB `#rrggbb` color override (empty uses style default)")
	fs.StringVar(&metalColor, "metal-color", "", "metal material base sRGB `#rrggbb` color override (empty uses style default)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required for single-style export)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -style kit batch export")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("bridge takes no positional arguments, got %d", len(args))
		}
		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if styleNorm == "" {
			styleNorm = sceneobject.BridgeStyleStoneArch
		}

		baseSpec := sceneobject.BridgeSpec{
			Length:         length,
			Width:          width,
			Height:         height,
			Arches:         arches,
			ArchRise:       archRise,
			Sag:            sag,
			Seed:           seed,
			DeckColor:      deckColor,
			StructureColor: structureColor,
			RailingColor:   railingColor,
			MetalColor:     metalColor,
		}

		if styleNorm == "kit" {
			if outDir == "" {
				return clikit.Usagef("bridge -style kit needs -out-dir <dir>")
			}
			if out != "" {
				return clikit.Usagef("bridge -style kit uses -out-dir, not -o")
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}

			kitStyles := sceneobject.BridgeKitStyles()
			outputs := make([]bridgeItemOutput, 0, len(kitStyles))
			totalBytes := 0
			totalVerts := 0
			totalTris := 0
			var firstLength, firstWidth, firstHeight float64

			for _, st := range kitStyles {
				spec := baseSpec
				spec.Style = st
				builtScene, stats, err := sceneobject.BuildBridge(spec)
				if err != nil {
					return clikit.Usagef("%v", err)
				}
				glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
				if err != nil {
					return err
				}
				filePath := filepath.Join(outDir, strings.ReplaceAll(st, "-", "_")+".glb")
				if err := mediaexr.WriteFile(filePath, glbBytes); err != nil {
					return err
				}
				if firstLength == 0 {
					firstLength, firstWidth, firstHeight = stats.Length, stats.Width, stats.Height
				}
				totalBytes += len(glbBytes)
				totalVerts += stats.Vertices
				totalTris += stats.Triangles
				outputs = append(outputs, bridgeItemOutput{
					Style:       stats.Style,
					File:        filePath,
					Bytes:       len(glbBytes),
					Meshes:      report.Meshes,
					Materials:   stats.Materials,
					Vertices:    stats.Vertices,
					Triangles:   stats.Triangles,
					Bounds:      stats.Bounds,
					HasTangents: stats.HasTangents,
				})
			}

			doc := bridgeResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "bridge",
					Diagnostics: []diag.Diagnostic{},
				},
				Style:     "kit",
				Length:    firstLength,
				Width:     firstWidth,
				Height:    firstHeight,
				Seed:      seed,
				OutDir:    outDir,
				Bytes:     totalBytes,
				Vertices:  totalVerts,
				Triangles: totalTris,
				Bridges:   outputs,
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				fmt.Fprintf(w, "generated %d-style bridge kit (%.2fm x %.2fm, seed %d, %d total tris) -> %s (%d bytes)\n",
					len(outputs), firstLength, firstWidth, seed, totalTris, outDir, totalBytes)
			})
		}

		// Single-style export.
		if outDir != "" {
			return clikit.Usagef("-out-dir is only valid with -style kit; use -o <out.glb> for a single bridge")
		}
		if out == "" {
			return clikit.Usagef("bridge needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := baseSpec
		spec.Style = styleNorm
		builtScene, stats, err := sceneobject.BuildBridge(spec)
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

		bounds := stats.Bounds
		doc := bridgeResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "bridge",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:       stats.Style,
			Length:      stats.Length,
			Width:       stats.Width,
			Height:      stats.Height,
			Arches:      stats.Arches,
			ArchRise:    stats.ArchRise,
			Sag:         stats.Sag,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated bridge %s (%.2fm x %.2fm, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Style, stats.Length, stats.Width, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
