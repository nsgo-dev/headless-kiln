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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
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
	fs.StringVar(&export, "export", "", "write import files for the `engines` "+strings.Join(authormeshislands.DestructExportEngines, ", ")+" (comma-separated)")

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
		opts.Repair = true
		kit, err := authormeshislands.BuildDestructibleKitFromFile(inPath, opts)
		if err != nil {
			return err
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		intactPath := filepath.Join(outDir, "intact.glb")
		fracturedPath := filepath.Join(outDir, "fractured.glb")
		manifestPath := filepath.Join(outDir, "destruct.json")

		if err := mediaexr.WriteFile(intactPath, kit.IntactGLB); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(fracturedPath, kit.FracturedGLB); err != nil {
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
				Diagnostics: []diag.Diagnostic{},
			},
			Input:                  inPath,
			OutDir:                 outDir,
			IntactFile:             intactPath,
			FracturedFile:          fracturedPath,
			ManifestFile:           manifestPath,
			IntactBytes:            len(kit.IntactGLB),
			FracturedBytes:         len(kit.FracturedGLB),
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
