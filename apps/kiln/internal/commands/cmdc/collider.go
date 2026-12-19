package cmdc

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var ColliderCommand = &clikit.Command{
	Name:    "collider",
	Args:    "<input.glb>",
	Summary: "Fit lightweight game-engine physics collider primitives (aabb, obb, sphere, capsule, multi-box) to a mesh",
	Define:  cldrDefine,
}

type cldrResult struct {
	clikit.Result
	authormeshcolorbake.ColliderReport
}

func cldrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		shapeRaw string
		margin   float64
		maxBoxes int
		segments int
		out      string
		jsonOut  string
		asJSON   bool
	)
	fs.StringVar(&shapeRaw, "shape", string(authormeshcolorbake.DefaultColliderShape),
		fmt.Sprintf("collider `shape`: %s", strings.Join(authormeshcolorbake.ListColliderShapes(), ", ")))
	fs.Float64Var(&margin, "margin", authormeshcolorbake.DefaultColliderMargin,
		"outward inflation margin in `metres` (>= 0)")
	fs.IntVar(&maxBoxes, "max-boxes", authormeshcolorbake.DefaultColliderMaxBoxes,
		"maximum number of boxes `N` for multi-box decomposition (>= 1)")
	fs.IntVar(&segments, "segments", authormeshcolorbake.DefaultColliderSegments,
		"radial tessellation `segments` for sphere and capsule preview meshes (>= 4)")
	fs.StringVar(&out, "o", "", "optional visual collider preview `.glb` output file")
	fs.StringVar(&jsonOut, "json-out", "", "optional engine-ready collider descriptor `.json` output file")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("collider takes one input .glb file, got %d arguments", len(args))
		}
		shape, err := authormeshcolorbake.ParseColliderShape(shapeRaw)
		if err != nil {
			return clikit.Usagef("-shape: %v", err)
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 {
			return clikit.Usagef("-margin must be finite and >= 0, got %v", margin)
		}
		if maxBoxes < 1 {
			return clikit.Usagef("-max-boxes must be >= 1, got %d", maxBoxes)
		}
		if segments < 4 {
			return clikit.Usagef("-segments must be >= 4, got %d", segments)
		}

		outPath := strings.TrimSpace(out)
		if outPath != "" && !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", outPath)
		}
		jsonOutPath := strings.TrimSpace(jsonOut)
		if jsonOutPath != "" && !strings.EqualFold(filepath.Ext(jsonOutPath), ".json") {
			return clikit.Usagef("-json-out %q must end with .json", jsonOutPath)
		}

		inPath := args[0]
		opts := authormeshcolorbake.ColliderOptions{
			Shape:    shape,
			Margin:   margin,
			MaxBoxes: maxBoxes,
			Segments: segments,
		}

		rep, err := authormeshcolorbake.GenerateColliderGLB(inPath, outPath, jsonOutPath, opts)
		if err != nil {
			return err
		}

		doc := cldrResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "collider"},
			ColliderReport: rep,
		}
		if !asJSON {
			cldrPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func cldrPrintReport(a *clikit.IO, rep authormeshcolorbake.ColliderReport) {
	fmt.Fprintf(a.Stdout,
		"collider %s (shape=%s, primitives=%d, volume=%.4g, mesh-volume=%.4g, tightness=%.3f)\n",
		rep.Input, rep.Shape, rep.PrimitiveCount, rep.TotalVolume, rep.MeshVolumeEst, rep.TightnessRatio,
	)
	if rep.Output != "" {
		fmt.Fprintf(a.Stdout, "preview: %s\n", rep.Output)
	}
	if rep.JSONOut != "" {
		fmt.Fprintf(a.Stdout, "descriptor: %s\n", rep.JSONOut)
	}
}
