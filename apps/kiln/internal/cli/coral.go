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

// coralCommand generates procedural underwater coral reef, kelp forest, sunken wreck, and abyssal prop assets.
var coralCommand = &command{
	name:    "coral",
	summary: "Generate procedural underwater coral reef, kelp forest, anemone, sea arch, sunken anchor, abyssal vent, and reef diorama assets",
	define:  defineCoral,
}

type coralResult struct {
	result
	Type        string     `json:"type"`
	Zone        string     `json:"zone"`
	Glow        float64    `json:"glow"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Seed        int64      `json:"seed"`
	Output      string     `json:"output"`
	File        string     `json:"file"`
	SceneFile   string     `json:"sceneFile,omitempty"`
	Bytes       int        `json:"bytes"`
	Meshes      int        `json:"meshes"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Bounds      *scene.Box `json:"bounds"`
	HasUVs      bool       `json:"hasUVs"`
	HasTangents bool       `json:"hasTangents"`
}

func defineCoral(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		zone      string
		glow      float64
		width     float64
		depth     float64
		height    float64
		scenePath string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scene.DefaultCoralType,
		fmt.Sprintf("underwater reef prop `preset`: %s", strings.Join(scene.CoralTypes(), ", ")))
	fs.StringVar(&zone, "zone", scene.DefaultCoralZone,
		fmt.Sprintf("underwater biome `zone`: %s", strings.Join(scene.CoralZones(), ", ")))
	fs.Float64Var(&glow, "glow", scene.DefaultCoralGlow,
		"bioluminescent anemone and abyssal vent glow `intensity` (0..3; 0 disables emissive glow)")
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path with underwater blue-teal lighting and hero framing")
	fs.Int64Var(&seed, "seed", scene.DefaultCoralSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("coral takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("coral needs -o <out.glb>")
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

		glowVal := glow
		spec := scene.CoralSpec{
			Type:   assetType,
			Zone:   zone,
			Glow:   &glowVal,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		builtScene, stats, err := scene.BuildCoral(spec)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, report, err := scene.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glbBytes); err != nil {
			return err
		}

		sceneOut := strings.TrimSpace(scenePath)
		if sceneOut != "" {
			relModel, relErr := filepath.Rel(filepath.Dir(sceneOut), out)
			if relErr != nil || relModel == "" {
				relModel = filepath.Base(out)
			}
			relModel = filepath.ToSlash(relModel)
			_, sceneYAML, err := scene.BuildCoralSceneDoc(stats, relModel)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			if err := media.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := coralResult{
			result: result{
				Version:     jsonVersion,
				Command:     "coral",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Zone:        stats.Zone,
			Glow:        stats.Glow,
			Width:       stats.Width,
			Depth:       stats.Depth,
			Height:      stats.Height,
			Seed:        stats.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			if sceneOut != "" {
				fmt.Fprintf(w, "generated coral %s (%s, glow=%.2f, seed=%d, %d tris, materials: %s) -> %s (%d bytes) + %s\n",
					stats.Type, stats.Zone, stats.Glow, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes), sceneOut)
				return
			}
			fmt.Fprintf(w, "generated coral %s (%s, glow=%.2f, seed=%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Zone, stats.Glow, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
