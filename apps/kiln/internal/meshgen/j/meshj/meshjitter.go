package meshj

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshjitterCommand = &clikit.Command{
	Name:    "meshjitter",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Apply deterministic seam-welded organic vertex jitter to GLB meshes",
	Define:  mjtrDefine,
}

type mjtrResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshlightmap.MeshJitterReport
}

func mjtrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshJitterOptions()
	var (
		amount           float64
		modeStr          string
		axesStr          string
		uniformity       float64
		frequency        float64
		seed             int64
		lockBase         bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.Float64Var(&amount, "amount", defaults.Amount, "maximum displacement magnitude in `metres` (> 0)")
	fs.StringVar(&modeStr, "mode", defaults.Mode, "displacement `mode`: uniform, normal or axes")
	fs.StringVar(&axesStr, "axes", defaults.Axes, "spatial `axes` mask: combination of x, y, z (case-insensitive)")
	fs.Float64Var(&uniformity, "uniformity", defaults.Uniformity, "blend `factor` between per-vertex hash jitter (0) and smooth 3D value noise (1)")
	fs.Float64Var(&frequency, "frequency", defaults.Frequency, "spatial `frequency` in cycles/metre for smooth noise (> 0)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic hash `seed`")
	fs.BoolVar(&lockBase, "lock-base", defaults.LockBase, "lock vertices near minY so grounded meshes stay flush on the base plane")
	fs.BoolVar(&recomputeNormals, "recalc-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after jittering")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshjitter takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshjitter needs -o <output.glb>")
		}
		if math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
			return clikit.Usagef("-amount must be finite and > 0, got %v", amount)
		}
		if math.IsNaN(uniformity) || math.IsInf(uniformity, 0) || uniformity < 0 || uniformity > 1 {
			return clikit.Usagef("-uniformity must be in [0, 1], got %v", uniformity)
		}
		if math.IsNaN(frequency) || math.IsInf(frequency, 0) || frequency <= 0 {
			return clikit.Usagef("-frequency must be finite and > 0, got %v", frequency)
		}

		mode, err := authormeshlightmap.ParseMeshJitterMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		axes, err := authormeshlightmap.ParseMeshJitterAxes(axesStr)
		if err != nil {
			return clikit.Usagef("-axes: %v", err)
		}

		opts := authormeshlightmap.MeshJitterOptions{
			Amount:           amount,
			Mode:             mode,
			Axes:             axes,
			Uniformity:       uniformity,
			Frequency:        frequency,
			Seed:             seed,
			LockBase:         lockBase,
			RecomputeNormals: recomputeNormals,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshlightmap.JitterMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mjtrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshjitter"},
			MeshJitterReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, %d unique, %d locked, mode=%s, amount=%.4g, seed=%d, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.UniquePositions,
				rep.VerticesLocked, rep.Mode, rep.Amount, rep.Seed, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
