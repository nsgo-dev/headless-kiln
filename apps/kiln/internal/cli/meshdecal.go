package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshdecalCommand = &command{
	name:    "meshdecal",
	args:    "<surface.glb>",
	summary: "Project a surface-conforming decal mesh onto GLB geometry via 6-plane box clipping and UV projection",
	define:  mdclDefine,
}

type mdclResult struct {
	result
	author.MeshDecalReport
}

func mdclDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshDecalOptions()
	var (
		originStr      string
		dirStr         string
		width          float64
		height         float64
		depth          float64
		rollDeg        float64
		offset         float64
		maxAngle       float64
		materialName   string
		colorHex       string
		includeSurface bool
		outPath        string
		asJSON         bool
	)

	fs.StringVar(&originStr, "origin", "0,0,0", "world-space center `x,y,z` of the decal projection box")
	fs.StringVar(&dirStr, "dir", "0,-1,0", "projection ray `dx,dy,dz` direction (normalized automatically)")
	fs.Float64Var(&width, "width", defaults.Width, "decal box `width` (> 0) along local right axis in metres")
	fs.Float64Var(&height, "height", defaults.Height, "decal box `height` (> 0) along local up axis in metres")
	fs.Float64Var(&depth, "depth", defaults.Depth, "decal box `depth` (> 0) along projection direction in metres")
	fs.Float64Var(&rollDeg, "roll", defaults.RollDeg, "in-plane decal rotation in `degrees` around projection direction")
	fs.Float64Var(&offset, "offset", defaults.Offset, "normal push `offset` (>= 0) along surface normals in metres to prevent Z-fighting")
	fs.Float64Var(&maxAngle, "max-angle", defaults.MaxAngle, "maximum surface normal `angle` in (0, 180] degrees against -dir")
	fs.StringVar(&materialName, "material", defaults.MaterialName, "material `name` assigned to the projected decal mesh")
	fs.StringVar(&colorHex, "color", defaults.Color, "decal material base `color` as sRGB #RRGGBB")
	fs.BoolVar(&includeSurface, "include-surface", defaults.IncludeSurface, "retain the original surface mesh alongside the projected decal submesh")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshdecal takes one surface GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshdecal needs -o <output.glb>")
		}

		origin, err := author.ParseMeshDecalVec3(originStr)
		if err != nil {
			return usagef("-origin: %v", err)
		}
		dir, err := author.ParseMeshDecalVec3(dirStr)
		if err != nil {
			return usagef("-dir: %v", err)
		}
		if dir[0]*dir[0]+dir[1]*dir[1]+dir[2]*dir[2] <= 1e-24 {
			return usagef("-dir must be non-zero")
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(rollDeg) || math.IsInf(rollDeg, 0) {
			return usagef("-roll must be finite, got %v", rollDeg)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < 0 {
			return usagef("-offset must be finite and >= 0, got %v", offset)
		}
		if math.IsNaN(maxAngle) || math.IsInf(maxAngle, 0) || maxAngle <= 0 || maxAngle > 180 {
			return usagef("-max-angle must be in (0, 180], got %v", maxAngle)
		}
		if _, err := author.ParseMeshDecalColor(colorHex); err != nil {
			return usagef("-color: %v", err)
		}

		opts := author.MeshDecalOptions{
			Origin:         origin,
			Direction:      dir,
			Width:          width,
			Height:         height,
			Depth:          depth,
			RollDeg:        rollDeg,
			Offset:         offset,
			MaxAngle:       maxAngle,
			MaterialName:   materialName,
			Color:          colorHex,
			IncludeSurface: includeSurface,
		}

		rep, err := author.ProjectMeshDecalGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mdclResult{
			result:          result{Version: jsonVersion, Command: "meshdecal"},
			MeshDecalReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d surface tris -> %d decal tris, %d verts, %d clipped, %d angle-rejected, box=%.4gx%.4gx%.4g, offset=%.4g)\n",
				rep.Output, rep.SurfaceTriangles, rep.DecalTriangles, rep.DecalVertices,
				rep.ClippedTriangles, rep.RejectedAngle, rep.Width, rep.Height, rep.Depth, rep.Offset)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
