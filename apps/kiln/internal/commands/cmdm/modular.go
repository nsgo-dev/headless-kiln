package cmdm

import (
	"encoding/json"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// modularCommand generates grid-snapped 8-piece modular level kits with snap manifests or validates existing kits.
var ModularCommand = &clikit.Command{
	Name:    "modular",
	Summary: "Generate grid-snapped 8-piece modular level kits with the kit.json manifest kiln wfc lays out levels from, or validate existing kits; for more pieces, such as stairs, an archway and a gable, without a manifest, use kiln gen kit arch",
	Define:  defineModular,
}

type modularPieceOutput struct {
	Piece       string                             `json:"piece"`
	File        string                             `json:"file"`
	Bytes       int                                `json:"bytes"`
	Meshes      int                                `json:"meshes"`
	Vertices    int                                `json:"vertices"`
	Triangles   int                                `json:"triangles"`
	Materials   []string                           `json:"materials"`
	Bounds      scenecore4.Box                     `json:"bounds"`
	HasTangents bool                               `json:"hasTangents"`
	Connectors  []scenevertex.ModularSnapConnector `json:"connectors"`
}

type modularResult struct {
	clikit.Result
	Mode         string                               `json:"mode"`
	Theme        string                               `json:"theme,omitempty"`
	Grid         float64                              `json:"grid"`
	WallHeight   float64                              `json:"wallHeight,omitempty"`
	OutDir       string                               `json:"outDir,omitempty"`
	ManifestFile string                               `json:"manifestFile,omitempty"`
	Bytes        int                                  `json:"bytes,omitempty"`
	Vertices     int                                  `json:"vertices,omitempty"`
	Triangles    int                                  `json:"triangles,omitempty"`
	Pieces       []modularPieceOutput                 `json:"pieces,omitempty"`
	Passed       *bool                                `json:"passed,omitempty"`
	Validation   *scenevertex.ModularValidationReport `json:"validation,omitempty"`
}

func defineModular(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		theme      string
		grid       float64
		wallHeight float64
		outDir     string
		validate   string
		tolerance  float64
		asJSON     bool
	)
	fs.StringVar(&theme, "theme", scenevertex.DefaultModularTheme, "modular kit `theme`: "+strings.Join(scenevertex.ModularThemes(), ", "))
	fs.Float64Var(&grid, "grid", scenevertex.DefaultModularGrid, "modular grid cell size in `metres`")
	fs.Float64Var(&wallHeight, "wall-height", scenevertex.DefaultModularWallHeight, "wall and pillar height in `metres`")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for the 8-piece .glb kit and kit.json snap manifest")
	fs.StringVar(&validate, "validate", "", "validate an existing modular kit `directory` or .glb file against -grid and -tolerance")
	fs.Float64Var(&tolerance, "tolerance", scenevertex.DefaultModularTolerance, "maximum allowed grid overhang, pivot offset or height deviation in `metres` for -validate")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("modular takes no positional arguments, got %d", len(args))
		}
		if outDir == "" && validate == "" {
			return clikit.Usagef("modular needs -out-dir <dir> to generate a kit or -validate <dir-or-glb> to audit one")
		}
		if outDir != "" && validate != "" {
			return clikit.Usagef("-out-dir and -validate are mutually exclusive")
		}

		gridSet := false
		wallHeightSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "grid":
				gridSet = true
			case "wall-height":
				wallHeightSet = true
			}
		})

		if validate != "" {
			opts := scenevertex.ModularValidateOptions{
				Tolerance: tolerance,
			}
			if gridSet {
				opts.Grid = grid
			}
			if wallHeightSet {
				opts.WallHeight = wallHeight
			}
			rep, err := scenevertex.ValidateModularKit(validate, opts)
			if err != nil {
				return err
			}
			passed := rep.Passed
			doc := modularResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "modular",
					Diagnostics: []diag.Diagnostic{},
				},
				Mode:       "validate",
				Grid:       rep.Grid,
				WallHeight: rep.WallHeight,
				Passed:     &passed,
				Validation: rep,
			}
			if !rep.Passed {
				doc.Error = fmt.Sprintf("modular kit validation failed (%d error(s) across %d piece(s))", rep.Errors, rep.Checked)
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				status := "PASS"
				if !rep.Passed {
					status = "FAIL"
				}
				fmt.Fprintf(w, "modular validate: %s (%d piece(s), grid %.2fm, wall-height %.2fm, tol %.4fm, %d error(s))\n",
					status, rep.Checked, rep.Grid, rep.WallHeight, rep.Tolerance, rep.Errors)
				for _, iss := range rep.Issues {
					fmt.Fprintf(w, "  [%s] %s (%s): %s\n", iss.Severity, iss.File, iss.Code, iss.Message)
				}
			})
		}

		// Generate mode: build all 8 pieces + kit.json snap manifest.
		kit, err := scenevertex.BuildModularKit(scenevertex.ModularKitSpec{
			Theme:      theme,
			Grid:       grid,
			WallHeight: wallHeight,
		})
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		outputs := make([]modularPieceOutput, 0, len(kit.Pieces))
		totalBytes := 0
		totalVerts := 0
		totalTris := 0

		for _, piece := range kit.Pieces {
			glbBytes, report, err := sceneexportglb.ExportGLB(piece.Scene.Built, nil)
			if err != nil {
				return err
			}
			filePath := filepath.Join(outDir, piece.Manifest.File)
			if err := mediaexr.WriteFile(filePath, glbBytes); err != nil {
				return err
			}
			totalBytes += len(glbBytes)
			totalVerts += piece.Manifest.Vertices
			totalTris += piece.Manifest.Triangles
			outputs = append(outputs, modularPieceOutput{
				Piece:       piece.Manifest.Piece,
				File:        filePath,
				Bytes:       len(glbBytes),
				Meshes:      report.Meshes,
				Vertices:    piece.Manifest.Vertices,
				Triangles:   piece.Manifest.Triangles,
				Materials:   piece.Manifest.Materials,
				Bounds:      piece.Manifest.Bounds,
				HasTangents: piece.Manifest.HasTangents,
				Connectors:  piece.Manifest.Connectors,
			})
		}

		manifestBytes, err := json.MarshalIndent(kit.Manifest, "", "  ")
		if err != nil {
			return err
		}
		manifestBytes = append(manifestBytes, '\n')
		manifestPath := filepath.Join(outDir, "kit.json")
		if err := mediaexr.WriteFile(manifestPath, manifestBytes); err != nil {
			return err
		}
		totalBytes += len(manifestBytes)

		doc := modularResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "modular",
				Diagnostics: []diag.Diagnostic{},
			},
			Mode:         "generate",
			Theme:        kit.Manifest.Theme,
			Grid:         kit.Manifest.Grid,
			WallHeight:   kit.Manifest.WallHeight,
			OutDir:       outDir,
			ManifestFile: manifestPath,
			Bytes:        totalBytes,
			Vertices:     totalVerts,
			Triangles:    totalTris,
			Pieces:       outputs,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %d-piece %s modular kit (grid %.2fm, wall-height %.2fm, %d total tris) -> %s (%d bytes, manifest: %s)\n",
				len(outputs), kit.Manifest.Theme, kit.Manifest.Grid, kit.Manifest.WallHeight, totalTris, outDir, totalBytes, manifestPath)
		})
	}
}
