package clitexpack

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// vehicleCommand generates procedural hard-surface game vehicles or a full 5-vehicle kit.
var VehicleCommand = &cliassemble2.Command{
	Name:    "vehicle",
	Summary: "Generate procedural hard-surface game vehicles or a full 5-vehicle kit",
	Define:  defineVehicle,
}

type vehicleItemOutput struct {
	Type        string         `json:"type"`
	File        string         `json:"file"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type VehicleResult struct {
	clicore.JSONResult
	Type        string              `json:"type"`
	Scale       float64             `json:"scale"`
	Seed        int64               `json:"seed"`
	File        string              `json:"file,omitempty"`
	OutDir      string              `json:"outDir,omitempty"`
	Bytes       int                 `json:"bytes,omitempty"`
	Meshes      int                 `json:"meshes,omitempty"`
	Materials   []string            `json:"materials,omitempty"`
	Vertices    int                 `json:"vertices,omitempty"`
	Triangles   int                 `json:"triangles,omitempty"`
	Bounds      *scenecore4.Box     `json:"bounds,omitempty"`
	HasTangents bool                `json:"hasTangents,omitempty"`
	Vehicles    []vehicleItemOutput `json:"vehicles,omitempty"`
}

func defineVehicle(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		vehicleType   string
		scale         float64
		seed          int64
		primaryColor  string
		accentColor   string
		emissiveColor string
		out           string
		outDir        string
		asJSON        bool
	)
	fs.StringVar(&vehicleType, "type", sceneprop.VehicleTypeSpaceship, "vehicle `type`: spaceship, rover, boat, cart, drone, or kit (all 5 vehicles); the kit is a matching set; kiln gen mesh rover, boat, cart and drone are the full version of each")
	fs.Float64Var(&scale, "scale", sceneprop.DefaultVehicleScale, "uniform scale `factor` applied to the vehicle")
	fs.Int64Var(&seed, "seed", sceneprop.DefaultVehicleSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&primaryColor, "primary-color", sceneprop.DefaultVehiclePrimaryColor, "hull material base sRGB `#rrggbb` color")
	fs.StringVar(&accentColor, "accent-color", sceneprop.DefaultVehicleAccentColor, "accent material base sRGB `#rrggbb` color")
	fs.StringVar(&emissiveColor, "emissive-color", sceneprop.DefaultVehicleEmissiveColor, "emissive material base sRGB `#rrggbb` color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required for single-vehicle export)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -type kit batch export")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clicore.Usagef("vehicle takes no positional arguments, got %d", len(args))
		}
		typeNorm := strings.ToLower(strings.TrimSpace(vehicleType))
		if typeNorm == "" {
			typeNorm = sceneprop.VehicleTypeSpaceship
		}

		baseSpec := sceneprop.VehicleSpec{
			Scale:         scale,
			Seed:          seed,
			PrimaryColor:  primaryColor,
			AccentColor:   accentColor,
			EmissiveColor: emissiveColor,
		}

		if typeNorm == "kit" {
			if outDir == "" {
				return clicore.Usagef("vehicle -type kit needs -out-dir <dir>")
			}
			if out != "" {
				return clicore.Usagef("vehicle -type kit uses -out-dir, not -o")
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}

			kitTypes := sceneprop.VehicleKitTypes()
			outputs := make([]vehicleItemOutput, 0, len(kitTypes))
			totalBytes := 0
			totalVerts := 0
			totalTris := 0
			var firstScale float64

			for _, vt := range kitTypes {
				spec := baseSpec
				spec.Type = vt
				builtScene, stats, err := sceneprop.BuildVehicle(spec)
				if err != nil {
					return clicore.Usagef("%v", err)
				}
				glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
				if err != nil {
					return err
				}
				filePath := filepath.Join(outDir, strings.ReplaceAll(vt, "-", "_")+".glb")
				if err := mediaexr.WriteFile(filePath, glbBytes); err != nil {
					return err
				}
				if firstScale == 0 {
					firstScale = stats.Scale
				}
				totalBytes += len(glbBytes)
				totalVerts += stats.Vertices
				totalTris += stats.Triangles
				outputs = append(outputs, vehicleItemOutput{
					Type:        stats.Type,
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

			doc := VehicleResult{
				JSONResult: clicore.JSONResult{
					Version:     clicore.JsonVersion,
					Command:     "vehicle",
					Diagnostics: []diag.Diagnostic{},
				},
				Type:      "kit",
				Scale:     firstScale,
				Seed:      seed,
				OutDir:    outDir,
				Bytes:     totalBytes,
				Vertices:  totalVerts,
				Triangles: totalTris,
				Vehicles:  outputs,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated %d-vehicle game kit (scale %.2f, seed %d, %d total tris) -> %s (%d bytes)\n",
					len(outputs), firstScale, seed, totalTris, outDir, totalBytes)
			})
		}

		// Single-vehicle export.
		if outDir != "" {
			return clicore.Usagef("-out-dir is only valid with -type kit; use -o <out.glb> for a single vehicle")
		}
		if out == "" {
			return clicore.Usagef("vehicle needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		spec := baseSpec
		spec.Type = typeNorm
		builtScene, stats, err := sceneprop.BuildVehicle(spec)
		if err != nil {
			return clicore.Usagef("%v", err)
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
		doc := VehicleResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "vehicle",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Scale:       stats.Scale,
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
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "generated vehicle %s (scale %.2f, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Scale, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
