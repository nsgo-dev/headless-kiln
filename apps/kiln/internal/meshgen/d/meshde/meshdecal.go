package meshde

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshdecalCommand = &clikit.Command{
	Name:    "meshdecal",
	Args:    "<surface.glb>",
	Summary: "Project a surface-conforming decal mesh onto GLB geometry via 6-plane box clipping and UV projection",
	Define:  mdclDefine,
}

type mdclResult struct {
	clikit.Result
	authormeshfiretruck.MeshDecalReport
}

func mdclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshDecalOptions()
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
			return clikit.Usagef("meshdecal takes one surface GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshdecal needs -o <output.glb>")
		}

		origin, err := authormeshfiretruck.ParseMeshDecalVec3(originStr)
		if err != nil {
			return clikit.Usagef("-origin: %v", err)
		}
		dir, err := authormeshfiretruck.ParseMeshDecalVec3(dirStr)
		if err != nil {
			return clikit.Usagef("-dir: %v", err)
		}
		if dir[0]*dir[0]+dir[1]*dir[1]+dir[2]*dir[2] <= 1e-24 {
			return clikit.Usagef("-dir must be non-zero")
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(rollDeg) || math.IsInf(rollDeg, 0) {
			return clikit.Usagef("-roll must be finite, got %v", rollDeg)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < 0 {
			return clikit.Usagef("-offset must be finite and >= 0, got %v", offset)
		}
		if math.IsNaN(maxAngle) || math.IsInf(maxAngle, 0) || maxAngle <= 0 || maxAngle > 180 {
			return clikit.Usagef("-max-angle must be in (0, 180], got %v", maxAngle)
		}
		if _, err := authormeshfiretruck.ParseMeshDecalColor(colorHex); err != nil {
			return clikit.Usagef("-color: %v", err)
		}

		opts := authormeshfiretruck.MeshDecalOptions{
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

		rep, err := authormeshfiretruck.ProjectMeshDecalGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mdclResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshdecal"},
			MeshDecalReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d surface tris -> %d decal tris, %d verts, %d clipped, %d angle-rejected, box=%.4gx%.4gx%.4g, offset=%.4g)\n",
				rep.Output, rep.SurfaceTriangles, rep.DecalTriangles, rep.DecalVertices,
				rep.ClippedTriangles, rep.RejectedAngle, rep.Width, rep.Height, rep.Depth, rep.Offset)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
