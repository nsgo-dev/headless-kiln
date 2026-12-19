package meshi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshinflateCommand = &clikit.Command{
	Name:    "meshinflate",
	Args:    "<input.glb>",
	Summary: "Shrink or fatten GLB meshes along welded vertex normals (Blender Alt+S)",
	Define:  minfDefine,
}

type minfResult struct {
	clikit.Result
	authorcore.MeshInflateReport
}

func minfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshInflateOptions()
	var (
		amount           float64
		evenOffset       bool
		axesStr          string
		lockBase         bool
		clampRadius      float64
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.Float64Var(&amount, "amount", defaults.Amount, "signed offset distance in `metres` along welded vertex normals (positive inflates, negative shrinks)")
	fs.BoolVar(&evenOffset, "even", defaults.EvenOffset, "enable even-offset corner compensation so sharp corners keep uniform thickness")
	fs.StringVar(&axesStr, "axes", defaults.Axes, "spatial `axes` mask: combination of x, y, z (case-insensitive)")
	fs.BoolVar(&lockBase, "lock-base", defaults.LockBase, "lock vertices near minY so grounded meshes stay flush on the base plane")
	fs.Float64Var(&clampRadius, "clamp", defaults.ClampRadius, "optional maximum displacement magnitude in `metres` (> 0; 0 disables clamping)")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after displacement")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshinflate takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshinflate needs -o <output.glb>")
		}
		if math.IsNaN(amount) || math.IsInf(amount, 0) {
			return clikit.Usagef("-amount must be finite, got %v", amount)
		}
		if math.IsNaN(clampRadius) || math.IsInf(clampRadius, 0) || clampRadius < 0 {
			return clikit.Usagef("-clamp must be finite and >= 0, got %v", clampRadius)
		}

		axes, err := authorcore.ParseMeshInflateAxes(axesStr)
		if err != nil {
			return clikit.Usagef("-axes: %v", err)
		}

		opts := authorcore.MeshInflateOptions{
			Amount:           amount,
			EvenOffset:       evenOffset,
			Axes:             axes,
			LockBase:         lockBase,
			ClampRadius:      clampRadius,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authorcore.InflateMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := minfResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshinflate"},
			MeshInflateReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, %d unique, %d locked, amount=%.4g, even=%t, axes=%s, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.UniquePositions,
				rep.VerticesLocked, rep.Amount, rep.EvenOffset, rep.Axes, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
