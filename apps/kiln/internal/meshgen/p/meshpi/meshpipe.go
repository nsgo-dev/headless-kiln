package meshpi

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpipeCommand = &clikit.Command{
	Name:    "meshpipe",
	Summary: "Sweep a twist-free 3D pipe, cable, duct, or hose along control points or a preset into a GLB mesh",
	Define:  mpipDefine,
}

type mpipResult struct {
	clikit.Result
	authorcore.MeshPipeReport
}

func mpipDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshPipeOptions()
	var (
		outPath    string
		pointsSpec string
		preset     string
		radius     float64
		endRadius  float64
		sides      int
		smooth     bool
		steps      int
		closed     bool
		capEnds    bool
		uvTileV    float64
		colorHex   string
		material   string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "",
		"output GLB `file` (required)")
	fs.StringVar(&pointsSpec, "points", "",
		"semicolon-separated 3D `x,y,z` control points in meters (e.g. \"0,0,0;0,2,0;2,2,0\")")
	fs.StringVar(&preset, "preset", defaults.Preset,
		fmt.Sprintf("built-in 3D path `preset` (ignored when -points is set): %s", strings.Join(authorcore.MeshPipePresets(), ", ")))
	fs.Float64Var(&radius, "radius", defaults.Radius,
		"tube cross-section `radius` in meters (> 0)")
	fs.Float64Var(&endRadius, "end-radius", defaults.EndRadius,
		"optional end `radius` in meters for tapered pipes (0 uses -radius)")
	fs.IntVar(&sides, "sides", defaults.Sides,
		"radial cross-section `segments` (3..64)")
	fs.BoolVar(&smooth, "smooth", defaults.Smooth,
		"subdivide path with a centripetal Catmull-Rom spline")
	fs.IntVar(&steps, "steps", defaults.StepsPerSegment,
		"spline subdivision `steps` per segment when -smooth is enabled (1..64)")
	fs.BoolVar(&closed, "closed", defaults.Closed,
		"close the path seamlessly into a loop")
	fs.BoolVar(&capEnds, "cap", defaults.CapEnds,
		"cap open start and end circles (ignored when -closed is set)")
	fs.Float64Var(&uvTileV, "uv-tile-v", defaults.UVTileV,
		"UV V-coordinate `scale` per meter of arc length (> 0)")
	fs.StringVar(&colorHex, "color", defaults.Color,
		"base PBR material hex `color` (#RRGGBB)")
	fs.StringVar(&material, "material", defaults.MaterialName,
		"embedded PBR material `name`")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("meshpipe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshpipe needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(endRadius) || math.IsInf(endRadius, 0) || endRadius < 0 {
			return clikit.Usagef("-end-radius must be finite and >= 0, got %v", endRadius)
		}
		if sides < 3 || sides > 64 {
			return clikit.Usagef("-sides must be in [3, 64], got %d", sides)
		}
		if steps < 1 || steps > 64 {
			return clikit.Usagef("-steps must be in [1, 64], got %d", steps)
		}
		if math.IsNaN(uvTileV) || math.IsInf(uvTileV, 0) || uvTileV <= 0 {
			return clikit.Usagef("-uv-tile-v must be finite and > 0, got %v", uvTileV)
		}
		if _, err := authorcore.ParseMeshPipeColor(colorHex); err != nil {
			return clikit.Usagef("-color: %v", err)
		}

		var pts [][3]float64
		if strings.TrimSpace(pointsSpec) != "" {
			var err error
			pts, err = authorcore.ParseMeshPipePoints(pointsSpec)
			if err != nil {
				return clikit.Usagef("-points: %v", err)
			}
		}

		opts := authorcore.MeshPipeOptions{
			Points:          pts,
			Preset:          preset,
			Smooth:          smooth,
			StepsPerSegment: steps,
			Closed:          closed,
			Radius:          radius,
			EndRadius:       endRadius,
			Sides:           sides,
			CapEnds:         capEnds,
			UVTileV:         uvTileV,
			Color:           colorHex,
			MaterialName:    material,
		}

		rep, err := authorcore.WriteMeshPipeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpipResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshpipe"},
			MeshPipeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (pts=%d, samples=%d, sides=%d, r=%.4g..%.4g, len=%.4gm, closed=%t, %d verts, %d tris)\n",
				rep.Output, rep.ControlPoints, rep.PathSamples, rep.Sides,
				rep.Radius, rep.EndRadius, rep.ArcLength, rep.Closed,
				rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
