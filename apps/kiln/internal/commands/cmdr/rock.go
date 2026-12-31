package cmdr

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/r/meshro"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

// RockCommand generates a rock with one of two builders: fractured rocks with UVs, tangents and mask colors, or plain ones sized by a radius.
var RockCommand = &clikit.Command{
	Name:    "rock",
	Summary: "Generate rocks: fractured boulders, cliffs, crystals, asteroids, pebbles and slabs with UVs, or plain smooth boulders, layered cliffs, crystal clusters, stalagmites and low-poly rocks",
	Define:  defineRock,
}

// rockFractured builds fractured rocks, cliffs, crystals, asteroids, pebbles and flagstones with Smart UV0 and tangents and optional moss, AO and height in COLOR_0.
var rockFractured = &clikit.Command{Name: "rock", Define: defineRockFractured}

func defineRock(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	fractured, plain := strings.Join(sceneperf.RockPresets(), ", "), strings.Join(meshro.MeshrockTypes, ", ")
	typ := fs.String("type", sceneperf.RockPresetBoulder, "rock `type`: "+fractured+", which are fractured, with UVs and tangents, or "+plain+", which are plain; kiln gen mesh crystal is the full version of crystal and crystal-cluster")
	builders := clikit.JoinBuilders(a, fs, clikit.Builder{Command: rockFractured, For: "the fractured types"}, clikit.Builder{Command: meshro.MeshrockCommand, For: "the plain types"})
	fs.Lookup("subdiv").Usage = fmt.Sprintf("icosphere subdivision level `N` (%d-%d; 1-5 for the plain types)", sceneperf.MinRockSubdiv, sceneperf.MaxRockSubdiv)
	fs.Lookup("roughness-geo").Usage = "surface roughness `amplitude` (0-1.5, omit for the type's default; 0-1 for the plain types)"
	return func(args []string) error {
		t := strings.ToLower(strings.TrimSpace(*typ))
		if t == "fractured" {
			t = sceneperf.RockPresetBoulder
		}
		i := 0
		if slices.Contains(meshro.MeshrockTypes, t) {
			i = 1
		} else if !slices.Contains(sceneperf.RockPresets(), t) {
			return clikit.Usagef("-type must be one of %s, %s, got %q", fractured, plain, *typ)
		}
		return builders.Run(i, "-type "+t, map[string]string{"type": t}, args)
	}
}

type rockBatchEntry struct {
	File      string              `json:"file"`
	Bytes     int                 `json:"bytes"`
	Meshes    int                 `json:"meshes"`
	Materials int                 `json:"materials"`
	Stats     sceneperf.RockStats `json:"stats"`
}

type rockResult struct {
	clikit.Result
	Type      string               `json:"type"`
	File      string               `json:"file,omitempty"`
	OutDir    string               `json:"outDir,omitempty"`
	Count     int                  `json:"count,omitempty"`
	Bytes     int                  `json:"bytes,omitempty"`
	Meshes    int                  `json:"meshes,omitempty"`
	Materials int                  `json:"materials,omitempty"`
	Stats     *sceneperf.RockStats `json:"stats,omitempty"`
	Files     []rockBatchEntry     `json:"files,omitempty"`
}

func defineRockFractured(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		preset       string
		seed         int64
		subdiv       int
		facets       int
		roughnessGeo float64
		strata       float64
		radius       float64
		scaleStr     string
		flatBottom   bool
		mossVColor   bool
		color        string
		out          string
		count        int
		outDir       string
		asJSON       bool
	)

	fs.StringVar(&preset, "type", sceneperf.RockPresetBoulder,
		fmt.Sprintf("rock `type`: %s", strings.Join(sceneperf.RockPresets(), ", ")))
	fs.Int64Var(&seed, "seed", sceneperf.DefaultRockSeed, "deterministic RNG `seed`")
	fs.IntVar(&subdiv, "subdiv", sceneperf.DefaultRockSubdiv,
		fmt.Sprintf("geodesic icosphere subdivision level `N` (%d-%d)", sceneperf.MinRockSubdiv, sceneperf.MaxRockSubdiv))
	fs.IntVar(&facets, "facets", 0,
		fmt.Sprintf("Voronoi planar fracture facet count `N` (0-%d; omit for the type's default)", sceneperf.MaxRockFacets))
	fs.Float64Var(&roughnessGeo, "roughness-geo", 0, "FBM/ridged geometric roughness `amplitude` (0-1.5; omit for the type's default)")
	fs.Float64Var(&strata, "strata", 0, "horizontal geological strata ledge `strength` (0-2.0; omit for the type's default)")
	fs.Float64Var(&radius, "radius", 1, "base scale `radius` in meters (> 0), multiplied by -scale")
	fs.StringVar(&scaleStr, "scale", "", "non-uniform proportions `sx,sy,sz` or uniform s (omit for the type's default)")
	fs.BoolVar(&flatBottom, "flat-bottom", true, "flatten the base so the rock sits solidly on terrain (defaults false for asteroid unless set)")
	fs.BoolVar(&mossVColor, "moss-vcolor", false, "bake a shader mask into COLOR_0 (R=upward moss/snow slope, G=crevice AO, B=height, A=1), which viewers multiply into the base color")
	fs.StringVar(&color, "base-color", "", "material base sRGB `#rrggbb` color (empty uses the type's default)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required unless -out-dir is set)")
	fs.IntVar(&count, "count", 1,
		fmt.Sprintf("number of rock variations `N` to batch-generate into -out-dir (1-%d)", sceneperf.MaxRockBatchCount))
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for batch rock variations (rock_000.glb, ...)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh rock takes no positional arguments, got %d", len(args))
		}
		if out != "" && outDir != "" {
			return clikit.Usagef("-o and -out-dir are mutually exclusive")
		}
		if out == "" && outDir == "" {
			return clikit.Usagef("gen mesh rock needs -o <out.glb> or -out-dir <dir>")
		}
		if out != "" {
			if count != 1 {
				return clikit.Usagef("-count %d requires -out-dir <dir> instead of -o", count)
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clikit.Usagef("-o must end in .glb, got %q", out)
			}
		}
		if outDir != "" && (count < 1 || count > sceneperf.MaxRockBatchCount) {
			return clikit.Usagef("-count must be between 1 and %d, got %d", sceneperf.MaxRockBatchCount, count)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		baseSpec := sceneperf.RockSpec{
			Preset:     preset,
			Seed:       seed,
			Subdiv:     subdiv,
			MossVColor: &mossVColor,
			Color:      color,
			Radius:     radius,
		}
		if radius <= 0 {
			return clikit.Usagef("-radius must be > 0, got %v", radius)
		}
		if set["facets"] {
			v := facets
			baseSpec.Facets = &v
		}
		if set["roughness-geo"] {
			v := roughnessGeo
			baseSpec.RoughnessGeo = &v
		}
		if set["strata"] {
			v := strata
			baseSpec.Strata = &v
		}
		if set["flat-bottom"] {
			v := flatBottom
			baseSpec.FlatBottom = &v
		}
		if strings.TrimSpace(scaleStr) != "" {
			sc, err := parseRockScale(scaleStr)
			if err != nil {
				return clikit.Usagef("-scale: %v", err)
			}
			baseSpec.Scale = &sc
		}

		// Single-file generation mode.
		if out != "" {
			builtScene, stats, err := sceneperf.BuildRock(baseSpec)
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
			doc := rockResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "rock",
					Diagnostics: []diag.Diagnostic{},
				},
				Type:      stats.Preset,
				File:      out,
				Bytes:     len(glbBytes),
				Meshes:    report.Meshes,
				Materials: report.Materials,
				Stats:     &stats,
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				fmt.Fprintf(w, "generated %s rock (seed %d, subdiv %d, %d verts, %d tris, %d UV charts) -> %s (%d bytes)\n",
					stats.Preset, stats.Seed, stats.Subdiv, stats.Vertices, stats.Triangles, stats.UVCharts, out, len(glbBytes))
			})
		}

		// Batch variation generation mode.
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		entries := make([]rockBatchEntry, 0, count)
		totalBytes := 0
		for i := range count {
			spec := baseSpec
			spec.Seed = seed + int64(i)
			builtScene, stats, err := sceneperf.BuildRock(spec)
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
			if err != nil {
				return err
			}
			filePath := filepath.Join(outDir, fmt.Sprintf("rock_%03d.glb", i))
			if err := mediaexr.WriteFile(filePath, glbBytes); err != nil {
				return err
			}
			totalBytes += len(glbBytes)
			entries = append(entries, rockBatchEntry{
				File:      filePath,
				Bytes:     len(glbBytes),
				Meshes:    report.Meshes,
				Materials: report.Materials,
				Stats:     stats,
			})
		}

		doc := rockResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "rock",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:   entries[0].Stats.Preset,
			OutDir: outDir,
			Count:  count,
			Bytes:  totalBytes,
			Files:  entries,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %d %s rock variations (seeds %d..%d) -> %s (%d bytes total)\n",
				count, entries[0].Stats.Preset, seed, seed+int64(count-1), outDir, totalBytes)
		})
	}
}

func parseRockScale(raw string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	switch len(parts) {
	case 1:
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return [3]float64{}, fmt.Errorf("want positive s or sx,sy,sz, got %q", raw)
		}
		return [3]float64{v, v, v}, nil
	case 3:
		var out [3]float64
		for i, p := range parts {
			v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
				return [3]float64{}, fmt.Errorf("want positive sx,sy,sz, got %q", raw)
			}
			out[i] = v
		}
		return out, nil
	default:
		return [3]float64{}, fmt.Errorf("want s or sx,sy,sz, got %q", raw)
	}
}
