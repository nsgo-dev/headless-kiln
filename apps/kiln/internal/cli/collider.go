package cli

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var colliderCommand = &command{
	name:    "collider",
	args:    "<input.glb>",
	summary: "Fit lightweight game-engine physics collider primitives (aabb, obb, sphere, capsule, multi-box) to a mesh",
	define:  cldrDefine,
}

type cldrResult struct {
	result
	author.ColliderReport
}

func cldrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		shapeRaw string
		margin   float64
		maxBoxes int
		segments int
		out      string
		jsonOut  string
		asJSON   bool
	)
	fs.StringVar(&shapeRaw, "shape", string(author.DefaultColliderShape),
		fmt.Sprintf("collider `shape`: %s", strings.Join(author.ListColliderShapes(), ", ")))
	fs.Float64Var(&margin, "margin", author.DefaultColliderMargin,
		"outward inflation margin in `metres` (>= 0)")
	fs.IntVar(&maxBoxes, "max-boxes", author.DefaultColliderMaxBoxes,
		"maximum number of boxes `N` for multi-box decomposition (>= 1)")
	fs.IntVar(&segments, "segments", author.DefaultColliderSegments,
		"radial tessellation `segments` for sphere and capsule preview meshes (>= 4)")
	fs.StringVar(&out, "o", "", "optional visual collider preview `.glb` output file")
	fs.StringVar(&jsonOut, "json-out", "", "optional engine-ready collider descriptor `.json` output file")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("collider takes one input .glb file, got %d arguments", len(args))
		}
		shape, err := author.ParseColliderShape(shapeRaw)
		if err != nil {
			return usagef("-shape: %v", err)
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 {
			return usagef("-margin must be finite and >= 0, got %v", margin)
		}
		if maxBoxes < 1 {
			return usagef("-max-boxes must be >= 1, got %d", maxBoxes)
		}
		if segments < 4 {
			return usagef("-segments must be >= 4, got %d", segments)
		}

		outPath := strings.TrimSpace(out)
		if outPath != "" && !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return usagef("-o %q must end with .glb", outPath)
		}
		jsonOutPath := strings.TrimSpace(jsonOut)
		if jsonOutPath != "" && !strings.EqualFold(filepath.Ext(jsonOutPath), ".json") {
			return usagef("-json-out %q must end with .json", jsonOutPath)
		}

		inPath := args[0]
		opts := author.ColliderOptions{
			Shape:    shape,
			Margin:   margin,
			MaxBoxes: maxBoxes,
			Segments: segments,
		}

		rep, err := author.GenerateColliderGLB(inPath, outPath, jsonOutPath, opts)
		if err != nil {
			return err
		}

		doc := cldrResult{
			result:         result{Version: jsonVersion, Command: "collider"},
			ColliderReport: rep,
		}
		if !asJSON {
			cldrPrintReport(a, rep)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func cldrPrintReport(a *app, rep author.ColliderReport) {
	fmt.Fprintf(a.stdout,
		"collider %s (shape=%s, primitives=%d, volume=%.4g, mesh-volume=%.4g, tightness=%.3f)\n",
		rep.Input, rep.Shape, rep.PrimitiveCount, rep.TotalVolume, rep.MeshVolumeEst, rep.TightnessRatio,
	)
	if rep.Output != "" {
		fmt.Fprintf(a.stdout, "preview: %s\n", rep.Output)
	}
	if rep.JSONOut != "" {
		fmt.Fprintf(a.stdout, "descriptor: %s\n", rep.JSONOut)
	}
}
