package cmdg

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// grassCommand generates procedural game grass, wheat, fern, wildflower and moss clumps
// (or a full 5-clump kit) with blended upward canopy normals, glTF tangents and, on request, wind vertex colors.
var GrassCommand = &clikit.Command{
	Name:    "grass",
	Summary: "Generate procedural game grass, wheat, fern, wildflower or moss clumps with optional wind weights",
	Define:  defineGrass,
}

type grassItemOutput struct {
	Preset        string         `json:"preset"`
	File          string         `json:"file"`
	Bytes         int            `json:"bytes"`
	Meshes        int            `json:"meshes"`
	Materials     []string       `json:"materials"`
	Blades        int            `json:"blades"`
	Flowers       int            `json:"flowers,omitempty"`
	Vertices      int            `json:"vertices"`
	Triangles     int            `json:"triangles"`
	Bounds        scenecore4.Box `json:"bounds"`
	HasTangents   bool           `json:"hasTangents"`
	HasWindColors bool           `json:"hasWindColors"`
}

type grassResult struct {
	clikit.Result
	Preset        string            `json:"preset"`
	Seed          int64             `json:"seed"`
	File          string            `json:"file,omitempty"`
	OutDir        string            `json:"outDir,omitempty"`
	Bytes         int               `json:"bytes,omitempty"`
	Meshes        int               `json:"meshes,omitempty"`
	Materials     []string          `json:"materials,omitempty"`
	Blades        int               `json:"blades,omitempty"`
	Flowers       int               `json:"flowers,omitempty"`
	Vertices      int               `json:"vertices,omitempty"`
	Triangles     int               `json:"triangles,omitempty"`
	Bounds        *scenecore4.Box   `json:"bounds,omitempty"`
	HasTangents   bool              `json:"hasTangents,omitempty"`
	HasWindColors bool              `json:"hasWindColors,omitempty"`
	Clumps        []grassItemOutput `json:"clumps,omitempty"`
}

func defineGrass(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		preset      string
		blades      int
		height      float64
		width       float64
		radius      float64
		droop       float64
		seed        int64
		color       string
		flowerColor string
		windColors  bool
		out         string
		outDir      string
		asJSON      bool
	)
	fs.StringVar(&preset, "style", scenevfx.GrassPresetTuft, "groundcover `style`: tuft, wheat, fern, flower, moss, or kit (all 5 styles)")
	fs.IntVar(&blades, "blades", 0, fmt.Sprintf("blade, stalk, frond or leaf count `N` (%d-%d; 0 uses style default, 18 for tuft)", scenevfx.MinGrassBlades, scenevfx.MaxGrassBlades))
	fs.Float64Var(&height, "height", 0, "clump height in `metres` (0 uses style default, 0.45 for tuft)")
	fs.Float64Var(&width, "width", 0, "blade or frond width in `metres` (0 scales with style and height)")
	fs.Float64Var(&radius, "radius", 0, "clump footprint radius in `metres` (0 uses style default, 0.25 for tuft)")
	fs.Float64Var(&droop, "droop", 0, "blade arch and gravity droop `factor` (>= 0; omit for style default)")
	fs.Int64Var(&seed, "seed", scenevfx.DefaultGrassSeed, "deterministic RNG `seed`")
	fs.StringVar(&color, "color", "", "foliage material base sRGB `#rrggbb` color (empty uses style default)")
	fs.StringVar(&flowerColor, "flower-color", "", "blossom material base sRGB `#rrggbb` color for the flower style (empty uses style default)")
	fs.BoolVar(&windColors, "wind-colors", false, "write wind weights into COLOR_0 (R=root-to-tip bend, G=per-blade phase, B=root occlusion, A=1), which viewers multiply into the base color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required for single-style export)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -style kit batch export")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("grass takes no positional arguments, got %d", len(args))
		}
		presetNorm := strings.ToLower(strings.TrimSpace(preset))
		if presetNorm == "" {
			presetNorm = scenevfx.GrassPresetTuft
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		baseSpec := scenevfx.GrassSpec{
			Seed:        seed,
			Blades:      blades,
			Height:      height,
			Width:       width,
			Radius:      radius,
			Color:       color,
			FlowerColor: flowerColor,
			WindColors:  windColors,
		}
		if set["droop"] {
			v := droop
			baseSpec.Droop = &v
		}

		if presetNorm == "kit" {
			if outDir == "" {
				return clikit.Usagef("grass -style kit needs -out-dir <dir>")
			}
			if out != "" {
				return clikit.Usagef("grass -style kit uses -out-dir, not -o")
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}

			kitPresets := scenevfx.GrassKitPresets()
			outputs := make([]grassItemOutput, 0, len(kitPresets))
			totalBytes := 0
			totalVerts := 0
			totalTris := 0

			for _, p := range kitPresets {
				spec := baseSpec
				spec.Preset = p
				builtScene, stats, err := scenevfx.BuildGrass(spec)
				if err != nil {
					return clikit.Usagef("%v", err)
				}
				glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
				if err != nil {
					return err
				}
				filePath := filepath.Join(outDir, p+".glb")
				if err := mediaexr.WriteFile(filePath, glbBytes); err != nil {
					return err
				}
				totalBytes += len(glbBytes)
				totalVerts += stats.Vertices
				totalTris += stats.Triangles
				outputs = append(outputs, grassItemOutput{
					Preset:        stats.Preset,
					File:          filePath,
					Bytes:         len(glbBytes),
					Meshes:        report.Meshes,
					Materials:     stats.Materials,
					Blades:        stats.Blades,
					Flowers:       stats.Flowers,
					Vertices:      stats.Vertices,
					Triangles:     stats.Triangles,
					Bounds:        stats.Bounds,
					HasTangents:   stats.HasTangents,
					HasWindColors: stats.HasWindColors,
				})
			}

			doc := grassResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "grass",
					Diagnostics: []diag.Diagnostic{},
				},
				Preset:    "kit",
				Seed:      seed,
				OutDir:    outDir,
				Bytes:     totalBytes,
				Vertices:  totalVerts,
				Triangles: totalTris,
				Clumps:    outputs,
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				fmt.Fprintf(w, "generated %d-clump groundcover kit (seed %d, %d total tris) -> %s (%d bytes)\n",
					len(outputs), seed, totalTris, outDir, totalBytes)
			})
		}

		// Single-style export.
		if outDir != "" {
			return clikit.Usagef("-out-dir is only valid with -style kit; use -o <out.glb> for a single clump")
		}
		if out == "" {
			return clikit.Usagef("grass needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := baseSpec
		spec.Preset = presetNorm
		builtScene, stats, err := scenevfx.BuildGrass(spec)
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
		doc := grassResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "grass",
				Diagnostics: []diag.Diagnostic{},
			},
			Preset:        stats.Preset,
			Seed:          stats.Seed,
			File:          out,
			Bytes:         len(glbBytes),
			Meshes:        report.Meshes,
			Materials:     stats.Materials,
			Blades:        stats.Blades,
			Flowers:       stats.Flowers,
			Vertices:      stats.Vertices,
			Triangles:     stats.Triangles,
			Bounds:        &bounds,
			HasTangents:   stats.HasTangents,
			HasWindColors: stats.HasWindColors,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s grass clump (seed %d, %d blades, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Preset, stats.Seed, stats.Blades, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
