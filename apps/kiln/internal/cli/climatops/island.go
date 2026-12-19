package climatops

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// islandCommand generates a procedural coastal island or archipelago (terrain,
// ocean plane, optional satellite islets, and optional NSGo Game v4 .scene.yaml).
var IslandCommand = &cliassemble2.Command{
	Name:    "island",
	Summary: "Generate a procedural coastal island or archipelago (.glb + optional .scene.yaml)",
	Define:  defineIsland,
}

type IslandResult struct {
	clicore.JSONResult
	Type       string         `json:"type"`
	Vertices   int            `json:"vertices"`
	Triangles  int            `json:"triangles"`
	Materials  int            `json:"materials"`
	Radius     float64        `json:"radius"`
	PeakHeight float64        `json:"peak_height"`
	Islets     int            `json:"islets"`
	PropCount  int            `json:"prop_count"`
	Bounds     scenecore4.Box `json:"bounds"`
	Seed       int64          `json:"seed"`
	Output     string         `json:"output"`
	Bytes      int            `json:"bytes"`
	Scene      string         `json:"scene,omitempty"`
	PropAssets []string       `json:"prop_assets,omitempty"`
}

func defineIsland(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		islandType string
		radius     float64
		height     float64
		resolution int
		islets     int
		foliage    float64
		sceneOut   string
		seed       int64
		out        string
		asJSON     bool
	)

	fs.StringVar(&islandType, "type", string(scenebiome.DefaultIslandType),
		fmt.Sprintf("island `preset`: %s", strings.Join(scenebiome.IslandPresets(), ", ")))
	fs.Float64Var(&radius, "radius", scenebiome.DefaultIslandRadius,
		fmt.Sprintf("main island radius in `metres` (%.0f-%.0f)", scenebiome.MinIslandRadius, scenebiome.MaxIslandRadius))
	fs.Float64Var(&height, "height", scenebiome.DefaultIslandHeight,
		fmt.Sprintf("peak elevation in `metres` (%.0f-%.0f)", scenebiome.MinIslandHeight, scenebiome.MaxIslandHeight))
	fs.IntVar(&resolution, "resolution", scenebiome.DefaultIslandResolution,
		fmt.Sprintf("grid cells per axis `N` (clamped %d-%d)", scenebiome.MinIslandResolution, scenebiome.MaxIslandResolution))
	fs.IntVar(&islets, "islets", scenebiome.DefaultIslandIslets,
		fmt.Sprintf("satellite islet `count` around the main island (0-%d)", scenebiome.MaxIslandIslets))
	fs.Float64Var(&foliage, "foliage", scenebiome.DefaultIslandFoliage,
		"dry-land foliage and rock scatter `density` in [0, 1]")
	fs.StringVar(&sceneOut, "scene", "", "optional companion NSGo Game v4 `.scene.yaml` path with scattered foliage, rocks and coastal lighting")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultIslandSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clicore.Usagef("island takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clicore.Usagef("island needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		sceneOut = strings.TrimSpace(sceneOut)
		if sceneOut != "" && !strings.EqualFold(filepath.Ext(sceneOut), ".yaml") {
			return clicore.Usagef("-scene must end in .yaml, got %q", sceneOut)
		}

		preset, err := scenebiome.ParseIslandPreset(islandType)
		if err != nil {
			return clicore.Usagef("-type: %v", err)
		}
		if radius < scenebiome.MinIslandRadius || radius > scenebiome.MaxIslandRadius {
			return clicore.Usagef("-radius must be between %.0f and %.0f metres, got %v", scenebiome.MinIslandRadius, scenebiome.MaxIslandRadius, radius)
		}
		if height < scenebiome.MinIslandHeight || height > scenebiome.MaxIslandHeight {
			return clicore.Usagef("-height must be between %.0f and %.0f metres, got %v", scenebiome.MinIslandHeight, scenebiome.MaxIslandHeight, height)
		}
		if resolution < 1 {
			return clicore.Usagef("-resolution must be positive, got %d", resolution)
		}
		if islets < 0 || islets > scenebiome.MaxIslandIslets {
			return clicore.Usagef("-islets must be between 0 and %d, got %d", scenebiome.MaxIslandIslets, islets)
		}
		if foliage < 0 || foliage > 1 {
			return clicore.Usagef("-foliage must be between 0 and 1, got %v", foliage)
		}

		name := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		modelRef := filepath.Base(out)
		if sceneOut != "" {
			if rel, err := filepath.Rel(filepath.Dir(sceneOut), out); err == nil {
				modelRef = filepath.ToSlash(rel)
			}
		}

		isletCount := islets
		foliageVal := foliage
		res, err := scenebiome.BuildIsland(scenebiome.IslandOptions{
			Name:           name,
			Type:           preset,
			Radius:         radius,
			Height:         height,
			Resolution:     resolution,
			Islets:         &isletCount,
			Foliage:        &foliageVal,
			Seed:           seed,
			WantScene:      sceneOut != "",
			IslandModelRef: modelRef,
		})
		if err != nil {
			return clicore.Usagef("%v", err)
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(res.Scene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		var propFiles []string
		if sceneOut != "" {
			sceneDir := filepath.Dir(sceneOut)
			if err := os.MkdirAll(sceneDir, 0o755); err != nil {
				return err
			}
			for _, pa := range res.PropAssets {
				pBytes, _, err := sceneexportglb.ExportGLB(pa.Scene.Built, nil)
				if err != nil {
					return fmt.Errorf("export %s: %w", pa.Name, err)
				}
				pPath := filepath.Join(sceneDir, pa.Name)
				if err := mediaexr.WriteFile(pPath, pBytes); err != nil {
					return err
				}
				propFiles = append(propFiles, pPath)
			}
			if err := mediaexr.WriteFile(sceneOut, res.SceneYAML); err != nil {
				return err
			}
		}

		doc := IslandResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "island",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:       res.Stats.Type,
			Vertices:   res.Stats.Vertices,
			Triangles:  res.Stats.Triangles,
			Materials:  res.Stats.Materials,
			Radius:     res.Stats.Radius,
			PeakHeight: res.Stats.PeakHeight,
			Islets:     res.Stats.Islets,
			PropCount:  res.Stats.PropCount,
			Bounds:     res.Stats.Bounds,
			Seed:       res.Stats.Seed,
			Output:     out,
			Bytes:      len(glbBytes),
			Scene:      sceneOut,
			PropAssets: propFiles,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s island (radius=%.1fm, peak=%.2fm, islets=%d, %d verts, %d tris, %d materials, %d props) -> %s (%d bytes)\n",
				doc.Type, doc.Radius, doc.PeakHeight, doc.Islets, doc.Vertices, doc.Triangles, doc.Materials, doc.PropCount, doc.Output, doc.Bytes)
			if sceneOut != "" {
				fmt.Fprintf(w, "  scene -> %s (%d prop assets)\n", sceneOut, len(propFiles))
			}
		})
	}
}
