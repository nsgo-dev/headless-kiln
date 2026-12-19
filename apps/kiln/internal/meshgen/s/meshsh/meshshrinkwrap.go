package meshsh

import (
	"flag"
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

var MeshshrinkwrapCommand = &clikit.Command{
	Name:    "meshshrinkwrap",
	Args:    "<input.glb>",
	Summary: "Conform a GLB mesh onto a target GLB surface or terrain heightmap",
	Define:  mshwDefine,
}

type mshwResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshShrinkwrapReport
	// HeightmapSource describes a -heightmap read as an elevation grid.
	HeightmapSource *sceneterraingen.TerrainHeightSource `json:"heightmapSource,omitempty"`
}

func mshwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshShrinkwrapOptions()
	var (
		targetPath       string
		heightmapPath    string
		heightmapRes     string
		methodStr        string
		axisStr          string
		offset           float64
		preserveHeight   bool
		terrainSize      float64
		terrainHeight    float64
		strength         float64
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&targetPath, "target", "", "target surface GLB `file` (mutually exclusive with -heightmap)")
	fs.StringVar(&heightmapPath, "heightmap", "", "target terrain heightmap `file` (mutually exclusive with -target): 8/16-bit PNG, 16-bit .r16 (Unreal) or .raw (Unity), float .r32, or elevations in metres from SRTM .hgt, Esri ASCII .asc, GeoTIFF .tif or single-channel .exr, whose relief and footprint set -terrain-height and -terrain-size unless given")
	fs.StringVar(&heightmapRes, "heightmap-res", "", "samples `C` or `CxR` of a -heightmap .r16, .raw or .r32 file that is not square")
	fs.StringVar(&methodStr, "method", defaults.Method, "wrap `method`: nearest or project (default nearest for -target, project for -heightmap)")
	fs.StringVar(&axisStr, "axis", defaults.Axis, "projection `axis` for project mode: x, y, or z")
	fs.Float64Var(&offset, "offset", defaults.Offset, "signed surface clearance in `metres` along the surface normal or projection axis")
	fs.BoolVar(&preserveHeight, "preserve-height", defaults.PreserveHeight, "preserve each vertex's original elevation above the mesh base when draping")
	fs.Float64Var(&terrainSize, "terrain-size", defaults.TerrainSize, "world XZ extent of the heightmap in `metres` (0 fits to source mesh XZ bounds)")
	fs.Float64Var(&terrainHeight, "terrain-height", defaults.TerrainHeight, "peak vertical elevation in `metres` for heightmap value 1.0")
	fs.Float64Var(&strength, "strength", defaults.Strength, "blend `factor` in [0, 1] between original and wrapped positions")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after wrapping")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshshrinkwrap takes one input GLB file, got %d arguments", len(args))
		}
		targetPath = strings.TrimSpace(targetPath)
		heightmapPath = strings.TrimSpace(heightmapPath)
		if targetPath == "" && heightmapPath == "" {
			return clikit.Usagef("meshshrinkwrap needs either -target <target.glb> or -heightmap <terrain.png>")
		}
		if targetPath != "" && heightmapPath != "" {
			return clikit.Usagef("meshshrinkwrap accepts either -target or -heightmap, not both")
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshshrinkwrap needs -o <output.glb>")
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return clikit.Usagef("-offset must be finite, got %v", offset)
		}
		if math.IsNaN(terrainSize) || math.IsInf(terrainSize, 0) || terrainSize < 0 {
			return clikit.Usagef("-terrain-size must be finite and >= 0, got %v", terrainSize)
		}
		if math.IsNaN(terrainHeight) || math.IsInf(terrainHeight, 0) {
			return clikit.Usagef("-terrain-height must be finite, got %v", terrainHeight)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
			return clikit.Usagef("-strength must be in [0, 1], got %v", strength)
		}

		var heightSource *sceneterraingen.TerrainHeightSource
		var heightmap image.Image
		terrainSizeZ := 0.0
		if heightmapRes != "" || sceneterraingen.IsTerrainHeightmapGrid(heightmapPath) {
			if heightmapPath == "" {
				return clikit.Usagef("-heightmap-res needs -heightmap")
			}
			cols, rows, err := sceneterraingen.ParseTerrainHeightmapRes(heightmapPath, heightmapRes)
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			if heightmap, heightSource, err = sceneterraingen.LoadTerrainHeightmap(heightmapPath, cols, rows); err != nil {
				return err
			}
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			if r := heightSource.Relief(); r > 0 && !set["terrain-height"] {
				terrainHeight = r
			}
			if x, z, ok := heightSource.Footprint(); ok && heightSource.Metric && !set["terrain-size"] {
				terrainSize, terrainSizeZ = x, z
			}
		}

		method, err := authormeshshrinkwrap.ParseMeshShrinkwrapMethod(methodStr)
		if err != nil {
			return clikit.Usagef("-method: %v", err)
		}
		axis, err := authormeshshrinkwrap.ParseMeshShrinkwrapAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}

		opts := authormeshshrinkwrap.MeshShrinkwrapOptions{
			TargetPath:       targetPath,
			HeightmapPath:    heightmapPath,
			Heightmap:        heightmap,
			Method:           method,
			Axis:             axis,
			Offset:           offset,
			PreserveHeight:   preserveHeight,
			TerrainSize:      terrainSize,
			TerrainSizeZ:     terrainSizeZ,
			TerrainHeight:    terrainHeight,
			Strength:         strength,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authormeshshrinkwrap.ShrinkwrapMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mshwResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshshrinkwrap"},
			MeshShrinkwrapReport: rep,
			HeightmapSource:      heightSource,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, %d wrapped, %d missed, method=%s, offset=%.4g, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.VerticesWrapped, rep.VerticesMissed,
				rep.Method, rep.Offset, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
