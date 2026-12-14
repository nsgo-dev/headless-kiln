package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshrotCommand = &command{
	name:    "meshrot",
	args:    "<input.glb>",
	summary: "Rotate a GLB mesh by an axis-up preset and extrinsic XYZ Euler angles around a chosen pivot",
	define:  mrotDefine,
}

type mrotResult struct {
	result
	author.MeshRotReport
}

func mrotDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		presetStr string
		rx        float64
		ry        float64
		rz        float64
		pivotStr  string
		outPath   string
		asJSON    bool
	)

	fs.StringVar(&presetStr, "preset", string(author.MeshRotPresetNone), "axis-up or cardinal `preset` applied before Euler angles: none, z-up-to-y-up, y-up-to-z-up, flip-front, quarter-y or neg-quarter-y")
	fs.Float64Var(&rx, "rx", 0, "extrinsic X-axis Euler rotation in `degrees`")
	fs.Float64Var(&ry, "ry", 0, "extrinsic Y-axis Euler rotation in `degrees`")
	fs.Float64Var(&rz, "rz", 0, "extrinsic Z-axis Euler rotation in `degrees`")
	fs.StringVar(&pivotStr, "pivot", string(author.MeshRotPivotOrigin), "rotation `pivot`: origin, center or bottom-center")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshrot takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshrot needs -o <output.glb>")
		}
		preset, err := author.ParseMeshRotPreset(presetStr)
		if err != nil {
			return usagef("-preset: %v", err)
		}
		pivot, err := author.ParseMeshRotPivot(pivotStr)
		if err != nil {
			return usagef("-pivot: %v", err)
		}
		for _, fc := range []struct {
			name string
			val  float64
		}{
			{"-rx", rx},
			{"-ry", ry},
			{"-rz", rz},
		} {
			if math.IsNaN(fc.val) || math.IsInf(fc.val, 0) {
				return usagef("%s must be finite, got %v", fc.name, fc.val)
			}
		}

		opts := author.DefaultMeshRotOptions()
		opts.Preset = preset
		opts.RX = rx
		opts.RY = ry
		opts.RZ = rz
		opts.Pivot = pivot

		rep, err := author.RotateMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mrotResult{
			result:        result{Version: jsonVersion, Command: "meshrot"},
			MeshRotReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d verts, %d tris, preset=%s, euler=[%.4g %.4g %.4g], pivot=%s)\n",
				rep.Output, rep.Vertices, rep.Triangles, rep.Preset,
				rep.EulerDeg[0], rep.EulerDeg[1], rep.EulerDeg[2], rep.Pivot)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
