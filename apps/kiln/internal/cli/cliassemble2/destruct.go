package cliassemble2

import (
	"flag"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
)

var DestructCommand = &Command{
	Name:    "destruct",
	Args:    "<prop.glb|.gltf|.obj|.stl>",
	Summary: "Generate a game-ready destructible prop kit (intact.glb, COM-centered Voronoi fractured.glb and destruct.json)",
	Define:  defineDestruct,
}

func defineDestruct(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		chunks         int
		material       string
		impactStr      string
		radialBias     float64
		explodePreview float64
		innerHex       string
		innerRoughness float64
		seed           int64
		outDir         string
		asJSON         bool
		levels         int
		levelPieces    string
		anchor         string
		connectivity   bool
		bondStrength   string
		damage         string
		export         string
		margin         float64
		density        float64
		repair         bool
		meshFormat     string
	)
	fs.IntVar(&chunks, "chunks", authormeshislands.DefaultDestructChunks, "number of Voronoi fracture chunks `N` (>= 1)")
	fs.StringVar(&material, "material", "wood", "material physics `preset`: "+strings.Join(authormeshislands.DestructMaterialNames, ", "))
	fs.StringVar(&impactStr, "impact", "", "optional impact point `x,y,z` in metres to cluster finer shards and orient explosion directions")
	fs.Float64Var(&radialBias, "radial-bias", authormeshislands.DefaultDestructRadialBias, "clustering strength in [0, 1] concentrating finer shards near -impact")
	fs.Float64Var(&explodePreview, "explode-preview", 0, "optional outward exploded-view spacing in `metres` (>= 0) for inspection")
	fs.StringVar(&innerHex, "inner-color", "", "optional sRGB hex `#rrggbb` color for interior cut faces (defaults to material preset)")
	fs.Float64Var(&innerRoughness, "inner-roughness", 0, "optional PBR roughness in [0, 1] for interior cut faces (defaults to material preset)")
	fs.Int64Var(&seed, "seed", authormeshislands.DefaultDestructSeed, "deterministic RNG `seed` for Voronoi chunk placement")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for intact.glb, fractured.glb and destruct.json (default out/<name>-destruct)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.IntVar(&levels, "levels", 0, fmt.Sprintf("fracture hierarchy depth `N` in [1, %d]: each level fractures every chunk of the level above, recording level and parent per chunk", authormeshislands.MaxDestructLevels))
	fs.StringVar(&levelPieces, "level-pieces", "", fmt.Sprintf("Voronoi `pieces` per level n1,n2,... (default -chunks for level 1, %d below it)", authormeshislands.DefaultDestructLevelPieces))
	fs.StringVar(&anchor, "anchor", "", "static chunks as `spec`: ground (touching the plane under the prop), y<h (reaching below height h) or node=<name> (overlapping a node of the input); children inherit it")
	fs.BoolVar(&connectivity, "connectivity", false, "record each chunk's neighbours at its level by shared cut-face area, with the bond's area, centroid and strength")
	fs.StringVar(&bondStrength, "bond-strength", "auto", "bond break `force`: auto (the preset's breakThreshold x 10 kPa per square metre of shared face) or a fixed force in newtons")
	fs.StringVar(&damage, "damage-thresholds", "", "per-level damage `thresholds` d1,d2,... for Unreal's Geometry Collection")
	fs.Float64Var(&margin, "margin", 0, "gap between neighbouring chunks in `metres` (>= 0), at every level, so rigid bodies do not interpenetrate on spawn")
	fs.Float64Var(&density, "density", 0, "material density in `kg/m^3` (> 0) for every chunk's mass, in place of the -material preset's (0 keeps the preset's)")
	fs.BoolVar(&repair, "repair", true, "weld, orient and close a non-watertight input before fracturing, and take parts that touch or overlap as solids of their own, united where they overlap; with -repair=false such an input fails")
	fs.StringVar(&meshFormat, "format", "glb", "mesh `format` of the intact and fractured files, which the manifest names: "+strings.ReplaceAll(clibakemaps.MeshFormatExts, ".", "")+"; the -engine files stay .glb")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&export, "engine", "", "write import files for the `engines` "+strings.Join(authormeshislands.DestructExportEngines, ", ")+" (comma-separated)")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("destruct takes one input prop mesh file, got %d arguments", len(args))
		}
		inPath := args[0]

		if chunks < 1 {
			return clicore.Usagef("-chunks must be >= 1, got %d", chunks)
		}
		if _, err := authormeshislands.LookupDestructMaterial(material); err != nil {
			return clicore.Usagef("-material: %v", err)
		}
		if math.IsNaN(radialBias) || math.IsInf(radialBias, 0) || radialBias < 0 || radialBias > 1 {
			return clicore.Usagef("-radial-bias must be in [0, 1], got %v", radialBias)
		}
		if math.IsNaN(explodePreview) || math.IsInf(explodePreview, 0) || explodePreview < 0 {
			return clicore.Usagef("-explode-preview must be >= 0, got %v", explodePreview)
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 {
			return clicore.Usagef("-margin must be >= 0, got %v", margin)
		}
		if math.IsNaN(density) || math.IsInf(density, 0) || density < 0 {
			return clicore.Usagef("-density must be > 0, or 0 for the -material preset's, got %v", density)
		}
		meshExt := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(meshFormat), "."))
		format, ok := clibakemaps.MeshFormat("x." + meshExt)
		if !ok {
			return clicore.Usagef("-format must be %s, got %q", strings.ReplaceAll(clibakemaps.MeshFormatExts, ".", ""), meshFormat)
		}

		var innerColor *color.RGBA
		if strings.TrimSpace(innerHex) != "" {
			c, err := climesh.ParseNamedHexColor("-inner-color", innerHex)
			if err != nil {
				return err
			}
			innerColor = &c
		}

		innerRoughSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "inner-roughness" {
				innerRoughSet = true
			}
		})
		var innerRoughPtr *float64
		if innerRoughSet {
			if math.IsNaN(innerRoughness) || math.IsInf(innerRoughness, 0) || innerRoughness < 0 || innerRoughness > 1 {
				return clicore.Usagef("-inner-roughness must be in [0, 1], got %v", innerRoughness)
			}
			r := innerRoughness
			innerRoughPtr = &r
		}

		var impactPt *cadcore.Vec3
		if strings.TrimSpace(impactStr) != "" {
			iv, err := climesh.ParseVec3Flag("-impact", impactStr)
			if err != nil {
				return err
			}
			v := cadcore.Vec3{X: float64(iv.X), Y: float64(iv.Y), Z: float64(iv.Z)}
			impactPt = &v
		}

		opts := authormeshislands.DestructKitOptions{Levels: levels, Connectivity: connectivity}
		if levels < 0 || levels > authormeshislands.MaxDestructLevels {
			return clicore.Usagef("-levels must be in [1, %d], got %d", authormeshislands.MaxDestructLevels, levels)
		}
		if strings.TrimSpace(levelPieces) != "" {
			ns, err := clicore.ParseDestructList("-level-pieces", levelPieces)
			if err != nil {
				return err
			}
			for _, n := range ns {
				if n < 1 || n != math.Trunc(n) {
					return clicore.Usagef("-level-pieces wants whole counts >= 1, got %v", n)
				}
				opts.LevelPieces = append(opts.LevelPieces, int(n))
			}
			if levels > 0 && len(opts.LevelPieces) != levels {
				return clicore.Usagef("-level-pieces has %d counts for -levels %d", len(opts.LevelPieces), levels)
			}
		}
		if strings.TrimSpace(anchor) != "" {
			a, err := authormeshislands.ParseDestructAnchor(anchor)
			if err != nil {
				return clicore.Usagef("-anchor: %v", err)
			}
			opts.Anchor = a
		}
		if b := strings.TrimSpace(bondStrength); b != "auto" {
			v, err := strconv.ParseFloat(b, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
				return clicore.Usagef("-bond-strength wants auto or a force > 0 in newtons, got %q", bondStrength)
			}
			opts.BondStrength = v
		}
		if strings.TrimSpace(damage) != "" {
			ds, err := clicore.ParseDestructList("-damage-thresholds", damage)
			if err != nil {
				return err
			}
			for _, d := range ds {
				if d < 0 {
					return clicore.Usagef("-damage-thresholds must be >= 0, got %v", d)
				}
			}
			opts.DamageThresholds = ds
		}
		exports, err := clicore.ParseExportEngines(export, authormeshislands.DestructExportEngines)
		if err != nil {
			return err
		}
		opts.Exports = exports
		depth := max(levels, len(opts.LevelPieces), 1)
		if len(opts.DamageThresholds) > 0 && len(opts.DamageThresholds) != depth {
			return clicore.Usagef("-damage-thresholds has %d values for %d levels", len(opts.DamageThresholds), depth)
		}

		stem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)))
		if outDir == "" {
			outDir = filepath.Join("out", stem+"-destruct")
		}

		opts.Name = stem
		opts.Chunks = chunks
		opts.Material = material
		opts.Impact = impactPt
		opts.RadialBias = radialBias
		opts.ExplodePreview = explodePreview
		opts.InnerColor = innerColor
		opts.InnerRoughness = innerRoughPtr
		opts.Seed = seed
		opts.Repair = repair
		opts.Margin = margin
		opts.Density = density
		if format != "glb" {
			opts.MeshExt = meshExt
		}
		kit, err := authormeshislands.BuildDestructibleKitFromFile(inPath, opts)
		if err != nil {
			return err
		}

		var diags []diag.Diagnostic
		if kit.OpenSurfacesLost > 0 {
			diags = append(diags, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeBooleanSurfaceDropped, Stage: diag.StageMesh, File: inPath,
				Message: fmt.Sprintf("%d open surfaces of the prop have no volume to fracture and were left out", kit.OpenSurfacesLost),
				Fix:     "give them a thickness with kiln solidify, or make the model one closed mesh with kiln remesh",
			})
		}
		if kit.PartsNotUnited {
			diags = append(diags, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeDestructPartsOverlap, Stage: diag.StageMesh, File: inPath,
				Message: "the prop's overlapping parts could not be fractured as one solid and were fractured one by one, so the volume and mass of the chunks count each overlap twice",
				Fix:     "make the model one closed mesh with kiln remesh first, or accept the heavier chunks",
			})
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		intactPath := filepath.Join(outDir, kit.Manifest.IntactFile)
		fracturedPath := filepath.Join(outDir, kit.Manifest.FracturedFile)
		manifestPath := filepath.Join(outDir, "destruct.json")

		intactBytes, fracturedBytes := kit.IntactGLB, kit.FracturedGLB
		var sidecars []string
		if format != "glb" {
			// Each mesh is encoded from its scene in the chosen format, with any sidecar files (an .obj's .mtl) beside it.
			for _, m := range []struct {
				sc   *sceneclothedit1.Scene
				path string
				data *[]byte
			}{{kit.IntactScene, intactPath, &intactBytes}, {kit.FracturedScene, fracturedPath, &fracturedBytes}} {
				data, _, files, eds, err := clibakemaps.EncodeMeshFile(m.sc.Built, format, inPath, m.path, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: strings.TrimSuffix(filepath.Base(m.path), filepath.Ext(m.path)), MaterialNames: m.sc.MaterialNames})
				if err != nil {
					return err
				}
				diags = append(diags, eds...)
				if diag.HasErrors(eds) {
					diag.Sort(diags)
					doc := clicore.DestructResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "destruct", Diagnostics: diags}, Input: inPath, OutDir: outDir}
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				*m.data = data
				written, err := clibakemaps.WriteMeshFiles(m.path, files)
				if err != nil {
					return err
				}
				sidecars = append(sidecars, written...)
			}
		}
		if err := mediaexr.WriteFile(intactPath, intactBytes); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(fracturedPath, fracturedBytes); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(manifestPath, kit.ManifestJSON); err != nil {
			return err
		}
		var exportFiles []string
		for _, f := range kit.Exports {
			p := filepath.Join(outDir, f.Name)
			if err := mediaexr.WriteFile(p, f.Data); err != nil {
				return err
			}
			exportFiles = append(exportFiles, p)
		}

		doc := clicore.DestructResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "destruct",
				Diagnostics: append([]diag.Diagnostic{}, diags...),
			},
			Input:                  inPath,
			OutDir:                 outDir,
			IntactFile:             intactPath,
			FracturedFile:          fracturedPath,
			ManifestFile:           manifestPath,
			IntactBytes:            len(intactBytes),
			FracturedBytes:         len(fracturedBytes),
			Sidecars:               sidecars,
			ManifestBytes:          len(kit.ManifestJSON),
			MaterialPreset:         kit.Manifest.MaterialPreset,
			ChunkCount:             kit.Manifest.ChunkCount,
			TotalVolume:            kit.Manifest.TotalVolume,
			TotalMassKg:            kit.Manifest.TotalMassKg,
			RecommendedSwapImpulse: kit.Manifest.RecommendedSwapImpulse,
			Watertight:             kit.Manifest.Watertight,
			Manifest:               kit.Manifest,
			ExportFiles:            exportFiles,
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %d chunks, mass=%.4g kg, swapImpulse=%.4g N*s, watertight=%v)\n",
				outDir, doc.MaterialPreset.Name, doc.ChunkCount, doc.TotalMassKg, doc.RecommendedSwapImpulse, doc.Watertight)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
