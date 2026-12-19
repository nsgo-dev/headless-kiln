package meshro

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshrotCommand = &clikit.Command{
	Name:    "meshrot",
	Args:    "<input.glb>",
	Summary: "Rotate a GLB mesh by an axis-up preset and extrinsic XYZ Euler angles around a chosen pivot",
	Define:  mrotDefine,
}

type mrotResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshRotReport
}

func mrotDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		presetStr string
		rx        float64
		ry        float64
		rz        float64
		pivotStr  string
		outPath   string
		asJSON    bool
	)

	fs.StringVar(&presetStr, "preset", string(authormeshshrinkwrap.MeshRotPresetNone), "axis-up or cardinal `preset` applied before Euler angles: none, z-up-to-y-up, y-up-to-z-up, flip-front, quarter-y or neg-quarter-y")
	fs.Float64Var(&rx, "rx", 0, "extrinsic X-axis Euler rotation in `degrees`")
	fs.Float64Var(&ry, "ry", 0, "extrinsic Y-axis Euler rotation in `degrees`")
	fs.Float64Var(&rz, "rz", 0, "extrinsic Z-axis Euler rotation in `degrees`")
	fs.StringVar(&pivotStr, "pivot", string(authormeshshrinkwrap.MeshRotPivotOrigin), "rotation `pivot`: origin, center or bottom-center")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshrot takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshrot needs -o <output.glb>")
		}
		preset, err := authormeshshrinkwrap.ParseMeshRotPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		pivot, err := authormeshshrinkwrap.ParseMeshRotPivot(pivotStr)
		if err != nil {
			return clikit.Usagef("-pivot: %v", err)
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
				return clikit.Usagef("%s must be finite, got %v", fc.name, fc.val)
			}
		}

		opts := authormeshshrinkwrap.DefaultMeshRotOptions()
		opts.Preset = preset
		opts.RX = rx
		opts.RY = ry
		opts.RZ = rz
		opts.Pivot = pivot

		rep, err := authormeshshrinkwrap.RotateMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mrotResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshrot"},
			MeshRotReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d verts, %d tris, preset=%s, euler=[%.4g %.4g %.4g], pivot=%s)\n",
				rep.Output, rep.Vertices, rep.Triangles, rep.Preset,
				rep.EulerDeg[0], rep.EulerDeg[1], rep.EulerDeg[2], rep.Pivot)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
