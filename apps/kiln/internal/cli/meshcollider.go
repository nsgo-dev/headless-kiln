package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshcolliderCommand = &command{
	name:    "meshcollider",
	args:    "<input.glb>",
	summary: "Generate watertight low-poly physics collision proxy meshes from a GLB",
	define:  mcolDefine,
}

type mcolResult struct {
	result
	author.MeshColliderReport
}

func mcolDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshColliderOptions()
	var (
		shape    string
		margin   float64
		segments int
		axis     string
		name     string
		outPath  string
		asJSON   bool
	)

	fs.StringVar(&shape, "shape", defaults.Shape, "collision proxy `shape`: hull, box, sphere, capsule, or cylinder")
	fs.Float64Var(&margin, "margin", defaults.Margin, "uniform outward collision padding `margin` in meters (>= 0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "tessellation `segments` for sphere, capsule, and cylinder (6..64)")
	fs.StringVar(&axis, "axis", defaults.Axis, "primary `axis` (x, y, z) for capsule and cylinder")
	fs.StringVar(&name, "name", defaults.Name, "collider node and mesh `name` inside the exported GLB (e.g. UCX_prop)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshcollider takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshcollider needs -o <output.glb>")
		}
		shape = strings.ToLower(strings.TrimSpace(shape))
		switch shape {
		case "hull", "box", "sphere", "capsule", "cylinder":
		default:
			return usagef("-shape must be hull, box, sphere, capsule, or cylinder, got %q", shape)
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 {
			return usagef("-margin must be finite and >= 0, got %v", margin)
		}
		if segments < 6 || segments > 64 {
			return usagef("-segments must be in [6, 64], got %d", segments)
		}
		axis = strings.ToLower(strings.TrimSpace(axis))
		switch axis {
		case "x", "y", "z":
		default:
			return usagef("-axis must be x, y, or z, got %q", axis)
		}

		opts := author.MeshColliderOptions{
			Shape:    shape,
			Margin:   margin,
			Segments: segments,
			Axis:     axis,
			Name:     name,
		}

		rep, err := author.ColliderMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mcolResult{
			result:             result{Version: jsonVersion, Command: "meshcollider"},
			MeshColliderReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (shape=%s, margin=%.4g, verts %d->%d, tris %d->%d, vol=%.4g)\n",
				rep.Output, rep.Shape, rep.Margin,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.Volume)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
