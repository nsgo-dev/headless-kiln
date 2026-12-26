package cmda

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// archCommand generates grid-snapped modular game architecture pieces or a full 10-piece level kit.
var ArchCommand = &clikit.Command{
	Name:    "arch",
	Summary: "Generate grid-snapped modular game architecture pieces or a full 10-piece level kit; for a kit with the manifest kiln wfc lays out levels from, use kiln modular",
	Define:  defineArch,
}

type archPieceOutput struct {
	Piece       string         `json:"piece"`
	File        string         `json:"file"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type archResult struct {
	clikit.Result
	Piece       string            `json:"piece"`
	Grid        float64           `json:"grid"`
	Height      float64           `json:"height"`
	Thickness   float64           `json:"thickness"`
	File        string            `json:"file,omitempty"`
	OutDir      string            `json:"outDir,omitempty"`
	Bytes       int               `json:"bytes,omitempty"`
	Meshes      int               `json:"meshes,omitempty"`
	Materials   []string          `json:"materials,omitempty"`
	Vertices    int               `json:"vertices,omitempty"`
	Triangles   int               `json:"triangles,omitempty"`
	Bounds      *scenecore4.Box   `json:"bounds,omitempty"`
	HasTangents bool              `json:"hasTangents,omitempty"`
	Pieces      []archPieceOutput `json:"pieces,omitempty"`
}

func defineArch(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		piece        string
		grid         float64
		height       float64
		thickness    float64
		doorWidth    float64
		doorHeight   float64
		windowWidth  float64
		windowHeight float64
		sillHeight   float64
		steps        int
		segments     int
		roofPitch    float64
		noTrim       bool
		wallColor    string
		trimColor    string
		floorColor   string
		uvScale      float64
		out          string
		outDir       string
		asJSON       bool
	)
	fs.StringVar(&piece, "piece", sceneprop.ArchPieceWall, "architectural `piece`: wall, wall-door, wall-window, corner, floor, stairs, pillar, archway, roof-gable, fence, or kit (all 10 pieces)")
	fs.Float64Var(&grid, "grid", sceneprop.DefaultArchGrid, "modular grid cell width in `metres`")
	fs.Float64Var(&height, "height", sceneprop.DefaultArchHeight, "story wall and stair height in `metres`")
	fs.Float64Var(&thickness, "thickness", sceneprop.DefaultArchThickness, "wall and floor slab thickness in `metres`")
	fs.Float64Var(&doorWidth, "door-width", 0, "doorway or archway opening width in `metres` (0 uses default)")
	fs.Float64Var(&doorHeight, "door-height", 0, "doorway or archway opening height in `metres` (0 uses default)")
	fs.Float64Var(&windowWidth, "window-width", 0, "window opening width in `metres` (0 uses default)")
	fs.Float64Var(&windowHeight, "window-height", 0, "window opening height in `metres` (0 uses default)")
	fs.Float64Var(&sillHeight, "sill-height", 0, "window sill height above floor in `metres` (0 uses default)")
	fs.IntVar(&steps, "steps", sceneprop.DefaultArchSteps, "stair step count `N` (2-64)")
	fs.IntVar(&segments, "segments", sceneprop.DefaultArchSegments, "radial segment count `N` for archway curve and pillar shaft (4-64)")
	fs.Float64Var(&roofPitch, "roof-pitch", sceneprop.DefaultArchRoofPitchDeg, "gable roof pitch angle in `degrees` (5-75)")
	fs.BoolVar(&noTrim, "no-trim", false, "omit baseboard, crown, frame, stringer and fascia trim moldings")
	fs.StringVar(&wallColor, "wall-color", sceneprop.DefaultArchWallColor, "wall material base sRGB `#rrggbb` color")
	fs.StringVar(&trimColor, "trim-color", sceneprop.DefaultArchTrimColor, "trim material base sRGB `#rrggbb` color")
	fs.StringVar(&floorColor, "floor-color", sceneprop.DefaultArchFloorColor, "floor and roof material base sRGB `#rrggbb` color")
	fs.Float64Var(&uvScale, "uv-scale", 1, "`metres` one UV repeat spans on every face (> 0)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required for single-piece export)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -piece kit batch export")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("arch takes no positional arguments, got %d", len(args))
		}
		if math.IsNaN(uvScale) || math.IsInf(uvScale, 0) || uvScale <= 0 {
			return clikit.Usagef("-uv-scale must be > 0, got %v", uvScale)
		}
		pieceNorm := strings.ToLower(strings.TrimSpace(piece))
		if pieceNorm == "" {
			pieceNorm = sceneprop.ArchPieceWall
		}

		baseSpec := sceneprop.ArchSpec{
			Grid:         grid,
			Height:       height,
			Thickness:    thickness,
			DoorWidth:    doorWidth,
			DoorHeight:   doorHeight,
			WindowWidth:  windowWidth,
			WindowHeight: windowHeight,
			SillHeight:   sillHeight,
			Steps:        steps,
			Segments:     segments,
			RoofPitchDeg: roofPitch,
			NoTrim:       noTrim,
			WallColor:    wallColor,
			TrimColor:    trimColor,
			FloorColor:   floorColor,
			UVScale:      uvScale,
		}

		if pieceNorm == "kit" {
			if outDir == "" {
				return clikit.Usagef("arch -piece kit needs -out-dir <dir>")
			}
			if out != "" {
				return clikit.Usagef("arch -piece kit uses -out-dir, not -o")
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}

			kitPieces := sceneprop.ArchKitPieces()
			outputs := make([]archPieceOutput, 0, len(kitPieces))
			totalBytes := 0
			totalVerts := 0
			totalTris := 0
			var firstGrid, firstHeight, firstThick float64

			for _, p := range kitPieces {
				spec := baseSpec
				spec.Piece = p
				builtScene, stats, err := sceneprop.BuildArchPiece(spec)
				if err != nil {
					return clikit.Usagef("%v", err)
				}
				glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
				if err != nil {
					return err
				}
				filePath := filepath.Join(outDir, strings.ReplaceAll(p, "-", "_")+".glb")
				if err := mediaexr.WriteFile(filePath, glbBytes); err != nil {
					return err
				}
				if firstGrid == 0 {
					firstGrid, firstHeight, firstThick = stats.Grid, stats.Height, stats.Thickness
				}
				totalBytes += len(glbBytes)
				totalVerts += stats.Vertices
				totalTris += stats.Triangles
				outputs = append(outputs, archPieceOutput{
					Piece:       stats.Piece,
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

			doc := archResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "arch",
					Diagnostics: []diag.Diagnostic{},
				},
				Piece:     "kit",
				Grid:      firstGrid,
				Height:    firstHeight,
				Thickness: firstThick,
				OutDir:    outDir,
				Bytes:     totalBytes,
				Vertices:  totalVerts,
				Triangles: totalTris,
				Pieces:    outputs,
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				fmt.Fprintf(w, "generated %d-piece modular arch kit (grid %.2fm, height %.2fm, %d total tris) -> %s (%d bytes)\n",
					len(outputs), firstGrid, firstHeight, totalTris, outDir, totalBytes)
			})
		}

		// Single-piece export.
		if outDir != "" {
			return clikit.Usagef("-out-dir is only valid with -piece kit; use -o <out.glb> for a single piece")
		}
		if out == "" {
			return clikit.Usagef("arch needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := baseSpec
		spec.Piece = pieceNorm
		builtScene, stats, err := sceneprop.BuildArchPiece(spec)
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
		doc := archResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "arch",
				Diagnostics: []diag.Diagnostic{},
			},
			Piece:       stats.Piece,
			Grid:        stats.Grid,
			Height:      stats.Height,
			Thickness:   stats.Thickness,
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
			fmt.Fprintf(w, "generated arch %s (grid %.2fm, height %.2fm, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Piece, stats.Grid, stats.Height, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
