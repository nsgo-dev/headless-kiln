package meshgr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgridCommand = &clikit.Command{
	Name:    "meshgrid",
	Summary: "Generate a subdivided terrain or floor grid GLB with optional heightmap displacement and perimeter skirt",
	Define:  mgrdDefine,
}

type mgrdResult struct {
	clikit.Result
	authorcrowd.MeshGridReport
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
		heightScale   float64
		baseY         float64
		uvTileU       float64
		uvTileV       float64
		skirtDepth    float64
		colorHex      string
		materialName  string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.Float64Var(&width, "width", defaults.Width, "grid world X `width` centered at 0 (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "grid world Z `depth` centered at 0 (> 0)")
	fs.IntVar(&segsX, "segs-x", defaults.SegsX, "quad subdivisions along X in [1, 512]")
	fs.IntVar(&segsZ, "segs-z", defaults.SegsZ, "quad subdivisions along Z in [1, 512]")
	fs.StringVar(&heightmapPath, "heightmap", "", "optional PNG/JPEG heightmap `file` for vertical displacement")
	fs.Float64Var(&heightScale, "height-scale", defaults.HeightScale, "maximum vertical displacement `metres` when -heightmap is set (>= 0)")
	fs.Float64Var(&baseY, "base-y", defaults.BaseY, "base elevation offset in `metres`")
	fs.Float64Var(&uvTileU, "uv-tile-u", defaults.UVTileU, "UV repeat count along U (> 0)")
	fs.Float64Var(&uvTileV, "uv-tile-v", defaults.UVTileV, "UV repeat count along V (> 0)")
	fs.Float64Var(&skirtDepth, "skirt", defaults.SkirtDepth, "downward perimeter skirt `depth` below base-y (>= 0)")
	fs.StringVar(&colorHex, "color", defaults.Color, "base sRGB `#RRGGBB` material colour")
	fs.StringVar(&materialName, "material", defaults.MaterialName, "glTF material `name`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("meshgrid takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshgrid needs -o <output.glb>")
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

		opts := authorcrowd.MeshGridOptions{
			Width:         width,
			Depth:         depth,
			SegsX:         segsX,
			SegsZ:         segsZ,
			HeightmapPath: strings.TrimSpace(heightmapPath),
			HeightScale:   heightScale,
			BaseY:         baseY,
			UVTileU:       uvTileU,
			UVTileV:       uvTileV,
			SkirtDepth:    skirtDepth,
			Color:         colorHex,
			MaterialName:  materialName,
		}

		rep, err := authorcrowd.WriteMeshGridGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrdResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshgrid"},
			MeshGridReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d grid, %.4gx%.4gm, %d verts, %d tris, skirt=%d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.SegsX, rep.SegsZ, rep.Width, rep.Depth,
				rep.Vertices, rep.Triangles, rep.SkirtTriangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
