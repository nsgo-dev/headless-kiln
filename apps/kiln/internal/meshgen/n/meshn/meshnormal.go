package meshn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshnormalCommand = &clikit.Command{
	Name:    "meshnormal",
	Args:    "<input.glb>",
	Summary: "Edit vertex normals (face-weighted, auto-smooth, flat, smooth, radial) and triangle winding",
	Define:  mnrmModDefine,
}

type mnrmModResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshobservatory.MeshNormalReport
}

func mnrmModDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshNormalOptions()
	var (
		mode          string
		smoothAngle   float64
		weightPower   float64
		recalcOutside bool
		flip          bool
		outPath       string
		asJSON        bool
	)

	fs.StringVar(&mode, "mode", defaults.Mode, "normal mode: weighted, smooth, flat, autosmooth, or radial")
	fs.Float64Var(&smoothAngle, "angle", defaults.SmoothAngle, "dihedral angle threshold in `degrees` (0..180) for autosmooth")
	fs.Float64Var(&weightPower, "weight-power", defaults.WeightPower, "face-area weight exponent (0..10) for weighted and autosmooth")
	fs.BoolVar(&recalcOutside, "recalc-outside", defaults.RecalcOutside, "flip closed connected components with negative signed volume so normals point outward")
	fs.BoolVar(&flip, "flip", defaults.Flip, "reverse triangle winding and negate normals")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshnormal takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshnormal needs -o <output.glb>")
		}
		m := strings.ToLower(strings.TrimSpace(mode))
		switch m {
		case "weighted", "smooth", "flat", "autosmooth", "radial":
		default:
			return clikit.Usagef("-mode must be weighted, smooth, flat, autosmooth, or radial, got %q", mode)
		}
		if math.IsNaN(smoothAngle) || math.IsInf(smoothAngle, 0) || smoothAngle < 0 || smoothAngle > 180 {
			return clikit.Usagef("-angle must be finite and in [0, 180], got %v", smoothAngle)
		}
		if math.IsNaN(weightPower) || math.IsInf(weightPower, 0) || weightPower < 0 || weightPower > 10 {
			return clikit.Usagef("-weight-power must be finite and in [0, 10], got %v", weightPower)
		}

		opts := authormeshobservatory.MeshNormalOptions{
			Mode:          m,
			SmoothAngle:   smoothAngle,
			WeightPower:   weightPower,
			RecalcOutside: recalcOutside,
			Flip:          flip,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshobservatory.EditMeshNormalsGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := mnrmModResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshnormal"},
			MeshNormalReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (mode=%s, %d->%d verts, %d tris, flipped=%d/%d, split=%d)\n",
				rep.Output, rep.Mode, rep.InputVertices, rep.OutputVertices, rep.Triangles,
				rep.FlippedComponents, rep.FlippedTriangles, rep.SplitVertices)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
