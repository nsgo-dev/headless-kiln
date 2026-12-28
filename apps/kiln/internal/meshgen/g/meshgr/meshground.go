package meshgr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgroundCommand = &clikit.Command{
	Name:    "meshground",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Snap or conform a GLB prop onto a flat ground plane or target terrain GLB surface",
	Define:  mgndDefine,
}

type mgndResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authorcore.MeshGroundReport
}

func mgndDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshGroundOptions()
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

	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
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
			return clikit.Usagef("meshground takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshground needs -o <output.glb>")
		}
		terrainPath = strings.TrimSpace(terrainPath)

		mode, err := authorcore.ParseMeshGroundMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if math.IsNaN(groundY) || math.IsInf(groundY, 0) {
			return clikit.Usagef("-y must be finite, got %v", groundY)
		}
		if math.IsNaN(sink) || math.IsInf(sink, 0) {
			return clikit.Usagef("-sink must be finite, got %v", sink)
		}
		if math.IsNaN(alignSlope) || math.IsInf(alignSlope, 0) || alignSlope < 0 || alignSlope > 1 {
			return clikit.Usagef("-align-slope must be in [0, 1], got %v", alignSlope)
		}

		opts := authorcore.MeshGroundOptions{
			TerrainPath:  terrainPath,
			GroundY:      groundY,
			Mode:         mode,
			Sink:         sink,
			AlignSlope:   alignSlope,
			PerComponent: perComponent,
			CenterXZ:     centerXZ,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authorcore.GroundMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mgndResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshground"},
			MeshGroundReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (mode=%s, components=%d, verts=%d, tris=%d, deltaY=[%.4g..%.4g], hits=%d)\n",
				rep.Output, rep.Mode, rep.ComponentsGrounded, rep.Vertices, rep.Triangles,
				rep.MinDeltaY, rep.MaxDeltaY, rep.TerrainHits)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
