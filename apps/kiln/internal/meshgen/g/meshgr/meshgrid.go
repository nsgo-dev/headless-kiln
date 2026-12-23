package meshgr

import (
	"flag"
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

var MeshgridCommand = &clikit.Command{
	Name:    "meshgrid",
	Summary: "Generate a subdivided terrain or floor grid GLB with optional heightmap displacement, smoothing, perimeter skirt or solid slab base and albedo texture",
	Define:  mgrdDefine,
}

type mgrdResult struct {
	clikit.Result
	authorcrowd.MeshGridReport
	// HeightmapSource describes a -heightmap read as an elevation grid.
	HeightmapSource *sceneterraingen.TerrainHeightSource `json:"heightmapSource,omitempty"`
}

func mgrdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshGridOptions()
	var (
		outPath       string
		width         float64
		depth         float64
		segsX         int
		segsZ         int
		heightmapPath string
		heightmapRes  string
		heightScale   float64
		baseY         float64
		uvTileU       float64
		uvTileV       float64
		skirtDepth    float64
		solidBase     float64
		smooth        int
		invert        bool
		colorHex      string
		materialName  string
		albedoPath    string
		roughness     float64
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.Float64Var(&width, "width", defaults.Width, "grid world X `width` centered at 0 (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "grid world Z `depth` centered at 0 (> 0)")
	fs.IntVar(&segsX, "segs-x", defaults.SegsX, "quad subdivisions along X in [1, 512]")
	fs.IntVar(&segsZ, "segs-z", defaults.SegsZ, "quad subdivisions along Z in [1, 512]")
	fs.StringVar(&heightmapPath, "heightmap", "", "optional heightmap `file` for vertical displacement: 8/16-bit PNG or JPEG, 16-bit .r16 (Unreal) or .raw (Unity), float .r32, or elevations in metres from SRTM .hgt, Esri ASCII .asc, GeoTIFF .tif or single-channel .exr, whose relief and footprint set -height-scale, -width and -depth unless given")
	fs.StringVar(&heightmapRes, "heightmap-res", "", "samples `C` or CxR of a -heightmap .r16, .raw or .r32 file that is not square")
	fs.Float64Var(&heightScale, "height-scale", defaults.HeightScale, "maximum vertical displacement `metres` when -heightmap is set (>= 0)")
	fs.Float64Var(&baseY, "base-y", defaults.BaseY, "base elevation offset in `metres`")
	fs.Float64Var(&uvTileU, "uv-tile-u", defaults.UVTileU, "UV repeat count along U (> 0)")
	fs.Float64Var(&uvTileV, "uv-tile-v", defaults.UVTileV, "UV repeat count along V (> 0)")
	fs.IntVar(&smooth, "smooth", 0, "Laplacian smoothing `passes` (0-10) over the -heightmap elevations")
	fs.BoolVar(&invert, "invert", false, "invert the -heightmap samples (1 - h), turning peaks into pits")
	fs.Float64Var(&skirtDepth, "skirt", defaults.SkirtDepth, "downward perimeter skirt `depth` below base-y (>= 0)")
	fs.Float64Var(&solidBase, "solid-base", 0, "close the grid into a watertight slab `depth` metres below base-y, with side walls and a flat bottom (>= 0; excludes -skirt)")
	fs.StringVar(&colorHex, "base-color", defaults.Color, "base sRGB `#RRGGBB` material colour (white when -albedo is set)")
	fs.StringVar(&materialName, "material", defaults.MaterialName, "glTF material `name`")
	fs.StringVar(&albedoPath, "albedo", "", "PNG or JPEG `file` embedded as the material's base colour texture")
	fs.Float64Var(&roughness, "roughness", 0.85, "PBR roughness `factor` in [0, 1]")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh grid takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh grid needs -o <output.glb>")
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if segsX < 1 || segsX > 512 {
			return clikit.Usagef("-segs-x must be in [1, 512], got %d", segsX)
		}
		if segsZ < 1 || segsZ > 512 {
			return clikit.Usagef("-segs-z must be in [1, 512], got %d", segsZ)
		}
		if math.IsNaN(heightScale) || math.IsInf(heightScale, 0) || heightScale < 0 {
			return clikit.Usagef("-height-scale must be finite and >= 0, got %v", heightScale)
		}
		if math.IsNaN(baseY) || math.IsInf(baseY, 0) {
			return clikit.Usagef("-base-y must be finite, got %v", baseY)
		}
		if math.IsNaN(uvTileU) || math.IsInf(uvTileU, 0) || uvTileU <= 0 {
			return clikit.Usagef("-uv-tile-u must be finite and > 0, got %v", uvTileU)
		}
		if math.IsNaN(uvTileV) || math.IsInf(uvTileV, 0) || uvTileV <= 0 {
			return clikit.Usagef("-uv-tile-v must be finite and > 0, got %v", uvTileV)
		}
		if math.IsNaN(skirtDepth) || math.IsInf(skirtDepth, 0) || skirtDepth < 0 {
			return clikit.Usagef("-skirt must be finite and >= 0, got %v", skirtDepth)
		}
		if math.IsNaN(solidBase) || math.IsInf(solidBase, 0) || solidBase < 0 {
			return clikit.Usagef("-solid-base must be finite and >= 0, got %v", solidBase)
		}
		if skirtDepth > 0 && solidBase > 0 {
			return clikit.Usagef("-skirt and -solid-base are mutually exclusive")
		}
		if smooth < 0 || smooth > 10 {
			return clikit.Usagef("-smooth must be in [0, 10], got %d", smooth)
		}
		if math.IsNaN(roughness) || roughness < 0 || roughness > 1 {
			return clikit.Usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		heightmapPath = strings.TrimSpace(heightmapPath)
		if heightmapPath == "" && (smooth > 0 || invert) {
			return clikit.Usagef("-smooth and -invert need -heightmap")
		}
		albedoPath = strings.TrimSpace(albedoPath)
		if albedoPath != "" && !set["base-color"] {
			colorHex = ""
		}
		var heightSource *sceneterraingen.TerrainHeightSource
		var heightmap image.Image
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
			if r := heightSource.Relief(); r > 0 && !set["height-scale"] {
				heightScale = r
			}
			if x, z, ok := heightSource.Footprint(); ok && heightSource.Metric {
				if !set["width"] {
					width = x
				}
				if !set["depth"] {
					depth = z
				}
			}
		}

		opts := authorcrowd.MeshGridOptions{
			Width:         width,
			Depth:         depth,
			SegsX:         segsX,
			SegsZ:         segsZ,
			HeightmapPath: heightmapPath,
			Heightmap:     heightmap,
			HeightScale:   heightScale,
			BaseY:         baseY,
			UVTileU:       uvTileU,
			UVTileV:       uvTileV,
			SkirtDepth:    skirtDepth,
			SolidBase:     solidBase,
			Smooth:        smooth,
			Invert:        invert,
			Color:         colorHex,
			MaterialName:  materialName,
			AlbedoPath:    albedoPath,
			Roughness:     roughness,
			RoughnessSet:  set["roughness"],
		}

		rep, err := authorcrowd.WriteMeshGridGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrdResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshgrid"},
			MeshGridReport:  rep,
			HeightmapSource: heightSource,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d grid, %.4gx%.4gm, %d verts, %d tris, skirt=%d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.SegsX, rep.SegsZ, rep.Width, rep.Depth,
				rep.Vertices, rep.Triangles, rep.SkirtTriangles, rep.MinY, rep.MaxY)
			if rep.SolidBase > 0 {
				fmt.Fprintf(a.Stdout, "solid base %.4gm below base-y (%d tris)\n", rep.SolidBase, rep.BaseTriangles)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
