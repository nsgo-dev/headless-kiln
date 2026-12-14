package cli

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
)

var animdecimateCommand = &command{
	name:    "animdecimate",
	args:    "<input.glb>",
	summary: "Decimate animation keyframes with error-bounded Ramer-Douglas-Peucker simplification",
	define:  adecDefine,
}

type adecResult struct {
	result
	*anim.AnimDecimateReport
}

func adecDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip             string
		posTol           float64
		rotTolDeg        float64
		scaleTol         float64
		weightTol        float64
		collapseConstant bool
		out              string
		asJSON           bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` (all clips when omitted)")
	fs.Float64Var(&posTol, "pos-tol", 1e-3, "maximum translation Euclidean error in `meters`")
	fs.Float64Var(&rotTolDeg, "rot-tol-deg", 0.25, "maximum rotation geodesic angular error in `degrees`")
	fs.Float64Var(&scaleTol, "scale-tol", 1e-3, "maximum scale Euclidean error `tolerance`")
	fs.Float64Var(&weightTol, "weight-tol", 1e-3, "maximum morph-weight per-target absolute error `tolerance`")
	fs.BoolVar(&collapseConstant, "collapse-constant", false, "collapse constant channels down to 1 keyframe instead of 2 endpoint keyframes")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animdecimate takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animdecimate input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animdecimate requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		var posSet, rotSet, scaleSet, weightSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "pos-tol":
				posSet = true
			case "rot-tol-deg":
				rotSet = true
			case "scale-tol":
				scaleSet = true
			case "weight-tol":
				weightSet = true
			}
		})

		if math.IsNaN(posTol) || math.IsInf(posTol, 0) || posTol < 0 {
			return usagef("-pos-tol must be finite and >= 0, got %v", posTol)
		}
		if math.IsNaN(rotTolDeg) || math.IsInf(rotTolDeg, 0) || rotTolDeg < 0 {
			return usagef("-rot-tol-deg must be finite and >= 0, got %v", rotTolDeg)
		}
		if math.IsNaN(scaleTol) || math.IsInf(scaleTol, 0) || scaleTol < 0 {
			return usagef("-scale-tol must be finite and >= 0, got %v", scaleTol)
		}
		if math.IsNaN(weightTol) || math.IsInf(weightTol, 0) || weightTol < 0 {
			return usagef("-weight-tol must be finite and >= 0, got %v", weightTol)
		}

		doc := adecResult{
			result: result{Version: jsonVersion, Command: "animdecimate"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := anim.DecimateAnimGLB(in, out, anim.AnimDecimateOptions{
			Clip:             clip,
			PosTol:           posTol,
			PosTolSet:        posSet,
			RotTolDeg:        rotTolDeg,
			RotTolSet:        rotSet,
			ScaleTol:         scaleTol,
			ScaleTolSet:      scaleSet,
			WeightTol:        weightTol,
			WeightTolSet:     weightSet,
			CollapseConstant: collapseConstant,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimDecimateReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animdecimate: clips=%d/%d keys=%d->%d (-%.2f%%) bytes=%d->%d (-%.2f%%)\n",
				rep.ClipsProcessed, rep.TotalAnimations,
				rep.OriginalKeyframes, rep.OutputKeyframes, rep.ReductionPct,
				rep.OriginalBytes, rep.OutputBytes, rep.BytesReductionPct)
			for _, cr := range rep.Clips {
				fmt.Fprintf(a.stdout, "  %s: keys=%d->%d (-%.2f%%) maxPos=%.6gm maxRot=%.4gdeg channels=%d\n",
					cr.Clip, cr.OriginalKeyframes, cr.OutputKeyframes, cr.ReductionPct,
					cr.MaxPosError, cr.MaxRotErrorDeg, cr.Channels)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
