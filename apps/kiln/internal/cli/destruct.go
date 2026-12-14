package cli

import (
	"flag"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var destructCommand = &command{
	name:    "destruct",
	args:    "<prop.glb|.gltf|.obj|.stl>",
	summary: "Generate a game-ready destructible prop kit (intact.glb, COM-centered Voronoi fractured.glb and destruct.json)",
	define:  defineDestruct,
}

type destructResult struct {
	result
	Input                  string                        `json:"input"`
	OutDir                 string                        `json:"outDir"`
	IntactFile             string                        `json:"intactFile"`
	FracturedFile          string                        `json:"fracturedFile"`
	ManifestFile           string                        `json:"manifestFile"`
	IntactBytes            int                           `json:"intactBytes"`
	FracturedBytes         int                           `json:"fracturedBytes"`
	ManifestBytes          int                           `json:"manifestBytes"`
	MaterialPreset         author.DestructMaterialPreset `json:"materialPreset"`
	ChunkCount             int                           `json:"chunkCount"`
	TotalVolume            float64                       `json:"totalVolume"`
	TotalMassKg            float64                       `json:"totalMassKg"`
	RecommendedSwapImpulse float64                       `json:"recommendedSwapImpulse"`
	Watertight             bool                          `json:"watertight"`
	Manifest               author.DestructManifest       `json:"manifest"`
}

func defineDestruct(a *app, fs *flag.FlagSet) func(args []string) error {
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
	)
	fs.IntVar(&chunks, "chunks", author.DefaultDestructChunks, "number of Voronoi fracture chunks `N` (>= 1)")
	fs.StringVar(&material, "material", "wood", "material physics `preset`: "+strings.Join(author.DestructMaterialNames, ", "))
	fs.StringVar(&impactStr, "impact", "", "optional impact point `x,y,z` in metres to cluster finer shards and orient explosion directions")
	fs.Float64Var(&radialBias, "radial-bias", author.DefaultDestructRadialBias, "clustering strength in [0, 1] concentrating finer shards near -impact")
	fs.Float64Var(&explodePreview, "explode-preview", 0, "optional outward exploded-view spacing in `metres` (>= 0) for inspection")
	fs.StringVar(&innerHex, "inner-color", "", "optional sRGB hex `#rrggbb` color for interior cut faces (defaults to material preset)")
	fs.Float64Var(&innerRoughness, "inner-roughness", 0, "optional PBR roughness in [0, 1] for interior cut faces (defaults to material preset)")
	fs.Int64Var(&seed, "seed", author.DefaultDestructSeed, "deterministic RNG `seed` for Voronoi chunk placement")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for intact.glb, fractured.glb and destruct.json (default out/<name>-destruct)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("destruct takes one input prop mesh file, got %d arguments", len(args))
		}
		inPath := args[0]

		if chunks < 1 {
			return usagef("-chunks must be >= 1, got %d", chunks)
		}
		if _, err := author.LookupDestructMaterial(material); err != nil {
			return usagef("-material: %v", err)
		}
		if math.IsNaN(radialBias) || math.IsInf(radialBias, 0) || radialBias < 0 || radialBias > 1 {
			return usagef("-radial-bias must be in [0, 1], got %v", radialBias)
		}
		if math.IsNaN(explodePreview) || math.IsInf(explodePreview, 0) || explodePreview < 0 {
			return usagef("-explode-preview must be >= 0, got %v", explodePreview)
		}

		var innerColor *color.RGBA
		if strings.TrimSpace(innerHex) != "" {
			c, err := parseNamedHexColor("-inner-color", innerHex)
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
				return usagef("-inner-roughness must be in [0, 1], got %v", innerRoughness)
			}
			r := innerRoughness
			innerRoughPtr = &r
		}

		var impactPt *cad.Vec3
		if strings.TrimSpace(impactStr) != "" {
			iv, err := parseVec3Flag("-impact", impactStr)
			if err != nil {
				return err
			}
			v := cad.Vec3{X: float64(iv.X), Y: float64(iv.Y), Z: float64(iv.Z)}
			impactPt = &v
		}

		stem := sanitizeFilePart(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)))
		if outDir == "" {
			outDir = filepath.Join("out", stem+"-destruct")
		}

		kit, err := author.BuildDestructibleKitFromFile(inPath, author.DestructKitOptions{
			Name:           stem,
			Chunks:         chunks,
			Material:       material,
			Impact:         impactPt,
			RadialBias:     radialBias,
			ExplodePreview: explodePreview,
			InnerColor:     innerColor,
			InnerRoughness: innerRoughPtr,
			Seed:           seed,
			Repair:         true,
		})
		if err != nil {
			return err
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		intactPath := filepath.Join(outDir, "intact.glb")
		fracturedPath := filepath.Join(outDir, "fractured.glb")
		manifestPath := filepath.Join(outDir, "destruct.json")

		if err := media.WriteFile(intactPath, kit.IntactGLB); err != nil {
			return err
		}
		if err := media.WriteFile(fracturedPath, kit.FracturedGLB); err != nil {
			return err
		}
		if err := media.WriteFile(manifestPath, kit.ManifestJSON); err != nil {
			return err
		}

		doc := destructResult{
			result: result{
				Version:     jsonVersion,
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
		}

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s, %d chunks, mass=%.4g kg, swapImpulse=%.4g N*s, watertight=%v)\n",
				outDir, doc.MaterialPreset.Name, doc.ChunkCount, doc.TotalMassKg, doc.RecommendedSwapImpulse, doc.Watertight)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
