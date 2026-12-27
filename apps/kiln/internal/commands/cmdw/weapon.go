package cmdw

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// weaponCommand generates procedural RPG/action game weapons or a full 8-weapon kit.
var WeaponCommand = &clikit.Command{
	Name:    "weapon",
	Summary: "Generate procedural RPG/action game weapons or a full 8-weapon kit",
	Define:  defineWeapon,
}

type weaponItemOutput struct {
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

type weaponResult struct {
	clikit.Result
	Type        string             `json:"type"`
	Scale       float64            `json:"scale"`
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
	Weapons     []weaponItemOutput `json:"weapons,omitempty"`
}

func defineWeapon(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		weaponType    string
		scale         float64
		seed          int64
		metalColor    string
		guardColor    string
		gripColor     string
		woodColor     string
		emissiveColor string
		out           string
		outDir        string
		asJSON        bool
	)
	fs.StringVar(&weaponType, "type", sceneprop.WeaponTypeSword, "weapon `type`: sword, axe, spear, shield, staff, bow, hammer, dagger, or kit (all 8 weapons); the kit is a matching set; kiln gen mesh sword, axe, spear, shield, staff, bow, hammer and dagger are the full version of each")
	fs.Float64Var(&scale, "scale", sceneprop.DefaultWeaponScale, "uniform scale `factor` applied to the weapon")
	fs.Int64Var(&seed, "seed", sceneprop.DefaultWeaponSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&metalColor, "metal-color", sceneprop.DefaultWeaponMetalColor, "metal material base sRGB `#rrggbb` color")
	fs.StringVar(&guardColor, "guard-color", sceneprop.DefaultWeaponGuardColor, "guard and trim material base sRGB `#rrggbb` color")
	fs.StringVar(&gripColor, "grip-color", sceneprop.DefaultWeaponGripColor, "grip and leather material base sRGB `#rrggbb` color")
	fs.StringVar(&woodColor, "wood-color", sceneprop.DefaultWeaponWoodColor, "wood shaft and limb material base sRGB `#rrggbb` color")
	fs.StringVar(&emissiveColor, "emissive-color", sceneprop.DefaultWeaponEmissiveColor, "emissive crystal material base sRGB `#rrggbb` color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required for single-weapon export)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -type kit batch export")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("weapon takes no positional arguments, got %d", len(args))
		}
		typeNorm := strings.ToLower(strings.TrimSpace(weaponType))
		if typeNorm == "" {
			typeNorm = sceneprop.WeaponTypeSword
		}

		baseSpec := sceneprop.WeaponSpec{
			Scale:         scale,
			Seed:          seed,
			MetalColor:    metalColor,
			GuardColor:    guardColor,
			GripColor:     gripColor,
			WoodColor:     woodColor,
			EmissiveColor: emissiveColor,
		}

		if typeNorm == "kit" {
			if outDir == "" {
				return clikit.Usagef("weapon -type kit needs -out-dir <dir>")
			}
			if out != "" {
				return clikit.Usagef("weapon -type kit uses -out-dir, not -o")
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}

			kitTypes := sceneprop.WeaponKitTypes()
			outputs := make([]weaponItemOutput, 0, len(kitTypes))
			totalBytes := 0
			totalVerts := 0
			totalTris := 0
			var firstScale float64

			for _, wt := range kitTypes {
				spec := baseSpec
				spec.Type = wt
				builtScene, stats, err := sceneprop.BuildWeapon(spec)
				if err != nil {
					return clikit.Usagef("%v", err)
				}
				glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
				if err != nil {
					return err
				}
				filePath := filepath.Join(outDir, strings.ReplaceAll(wt, "-", "_")+".glb")
				if err := mediaexr.WriteFile(filePath, glbBytes); err != nil {
					return err
				}
				if firstScale == 0 {
					firstScale = stats.Scale
				}
				totalBytes += len(glbBytes)
				totalVerts += stats.Vertices
				totalTris += stats.Triangles
				outputs = append(outputs, weaponItemOutput{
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

			doc := weaponResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "weapon",
					Diagnostics: []diag.Diagnostic{},
				},
				Type:      "kit",
				Scale:     firstScale,
				Seed:      seed,
				OutDir:    outDir,
				Bytes:     totalBytes,
				Vertices:  totalVerts,
				Triangles: totalTris,
				Weapons:   outputs,
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				fmt.Fprintf(w, "generated %d-weapon kit (scale %.2f, seed %d, %d total tris) -> %s (%d bytes)\n",
					len(outputs), firstScale, seed, totalTris, outDir, totalBytes)
			})
		}

		// Single-weapon export.
		if outDir != "" {
			return clikit.Usagef("-out-dir is only valid with -type kit; use -o <out.glb> for a single weapon")
		}
		if out == "" {
			return clikit.Usagef("weapon needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := baseSpec
		spec.Type = typeNorm
		builtScene, stats, err := sceneprop.BuildWeapon(spec)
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
		doc := weaponResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "weapon",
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
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated weapon %s (scale %.2f, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Scale, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
