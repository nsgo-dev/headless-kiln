package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshgroundCommand = &command{
	name:    "meshground",
	args:    "<input.glb>",
	summary: "Snap or conform a GLB prop onto a flat ground plane or target terrain GLB surface",
	define:  mgndDefine,
}

type mgndResult struct {
	result
	author.MeshGroundReport
}

func mgndDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshGroundOptions()
	var (
		outPath      string
		terrainPath  string
		groundY      float64
		modeStr      string
		sink         float64
		alignSlope   float64
		perComponent bool
		centerXZ     bool
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&terrainPath, "terrain", "", "optional target terrain GLB `file` (flat plane at -y when empty)")
	fs.Float64Var(&groundY, "y", defaults.GroundY, "target flat ground `elevation` in metres (fallback height outside terrain)")
	fs.StringVar(&modeStr, "mode", defaults.Mode, "grounding `mode`: drop or conform")
	fs.Float64Var(&sink, "sink", defaults.Sink, "vertical `offset` in metres after grounding (negative sinks base into ground)")
	fs.Float64Var(&alignSlope, "align-slope", defaults.AlignSlope, "slope normal alignment `factor` in [0, 1] (drop mode with -terrain)")
	fs.BoolVar(&perComponent, "per-component", defaults.PerComponent, "ground each loose connected component independently")
	fs.BoolVar(&centerXZ, "center-xz", defaults.CenterXZ, "center XZ bounding box to (0, 0) before grounding (when no -terrain)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshground takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshground needs -o <output.glb>")
		}
		terrainPath = strings.TrimSpace(terrainPath)

		mode, err := author.ParseMeshGroundMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if math.IsNaN(groundY) || math.IsInf(groundY, 0) {
			return usagef("-y must be finite, got %v", groundY)
		}
		if math.IsNaN(sink) || math.IsInf(sink, 0) {
			return usagef("-sink must be finite, got %v", sink)
		}
		if math.IsNaN(alignSlope) || math.IsInf(alignSlope, 0) || alignSlope < 0 || alignSlope > 1 {
			return usagef("-align-slope must be in [0, 1], got %v", alignSlope)
		}

		opts := author.MeshGroundOptions{
			TerrainPath:  terrainPath,
			GroundY:      groundY,
			Mode:         mode,
			Sink:         sink,
			AlignSlope:   alignSlope,
			PerComponent: perComponent,
			CenterXZ:     centerXZ,
		}

		rep, err := author.GroundMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mgndResult{
			result:           result{Version: jsonVersion, Command: "meshground"},
			MeshGroundReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (mode=%s, components=%d, verts=%d, tris=%d, deltaY=[%.4g..%.4g], hits=%d)\n",
				rep.Output, rep.Mode, rep.ComponentsGrounded, rep.Vertices, rep.Triangles,
				rep.MinDeltaY, rep.MaxDeltaY, rep.TerrainHits)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
