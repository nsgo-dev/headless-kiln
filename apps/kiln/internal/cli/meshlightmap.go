package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshlightmapCommand = &command{
	name:    "meshlightmap",
	args:    "<input.glb>",
	summary: "Unwrap and pack non-overlapping lightmap UVs onto TEXCOORD_1 (or TEXCOORD_0) via planar chart clustering and MaxRects packing",
	define:  mlmpDefine,
}

type mlmpResult struct {
	result
	author.MeshLightmapReport
}

func mlmpDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshLightmapOptions()
	var (
		uvChannel  int
		angleLimit float64
		resolution int
		padPixels  int
		outPath    string
		asJSON     bool
	)

	fs.IntVar(&uvChannel, "uv-channel", defaults.UVChannel, "target UV `channel`: 1 for TEXCOORD_1 (preserves TEXCOORD_0) or 0 for TEXCOORD_0")
	fs.Float64Var(&angleLimit, "angle", defaults.AngleLimit, "maximum face-normal `degrees` deviation within a planar chart (1..179)")
	fs.IntVar(&resolution, "resolution", defaults.Resolution, "target lightmap atlas `pixels` per side (16..16384)")
	fs.IntVar(&padPixels, "pad-pixels", defaults.PadPixels, "gutter padding between charts in `pixels` (>= 0)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshlightmap takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshlightmap needs -o <output.glb>")
		}
		if uvChannel != 0 && uvChannel != 1 {
			return usagef("-uv-channel must be 0 or 1, got %d", uvChannel)
		}
		if math.IsNaN(angleLimit) || math.IsInf(angleLimit, 0) || angleLimit < 1 || angleLimit > 179 {
			return usagef("-angle must be in [1, 179], got %v", angleLimit)
		}
		if resolution < 16 || resolution > 16384 {
			return usagef("-resolution must be in [16, 16384], got %d", resolution)
		}
		if padPixels < 0 || padPixels*2 >= resolution {
			return usagef("-pad-pixels must be >= 0 and < resolution/2, got %d (resolution %d)", padPixels, resolution)
		}

		opts := author.MeshLightmapOptions{
			UVChannel:  uvChannel,
			AngleLimit: angleLimit,
			Resolution: resolution,
			PadPixels:  padPixels,
		}

		rep, err := author.BuildMeshLightmapGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mlmpResult{
			result:             result{Version: jsonVersion, Command: "meshlightmap"},
			MeshLightmapReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (uv=TEXCOORD_%d, charts=%d, verts=%d, tris=%d, coverage=%.3f, density=%.1fpx/m, uv=[%.4g,%.4g]..[%.4g,%.4g])\n",
				rep.Output, rep.UVChannel, rep.ChartCount, rep.Vertices, rep.Triangles,
				rep.Coverage, rep.TexelDensity, rep.UVMin[0], rep.UVMin[1], rep.UVMax[0], rep.UVMax[1])
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
