package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var animdecimateCommand = &cliassemble2.Command{
	Name:    "animdecimate",
	Args:    "<input.glb>",
	Summary: "Decimate animation keyframes within per-channel or skeleton-space error bounds",
	Define:  adecDefine,
}

type adecResult struct {
	clicore.JSONResult
	*animrootmotion.AnimDecimateReport
}

func adecDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip             string
		posTol           float64
		rotTolDeg        float64
		scaleTol         float64
		weightTol        float64
		collapseConstant bool
		errorSpace       string
		shell            float64
		tol              float64
		boneTol          string
		report           bool
		out              string
		asJSON           bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` (all clips when omitted)")
	fs.Float64Var(&posTol, "pos-tol", 1e-3, "maximum translation Euclidean error in `meters`")
	fs.Float64Var(&rotTolDeg, "rot-tol-deg", 0.25, "maximum rotation geodesic angular error in `degrees`")
	fs.Float64Var(&scaleTol, "scale-tol", 1e-3, "maximum scale Euclidean error `tolerance`")
	fs.Float64Var(&weightTol, "weight-tol", 1e-3, "maximum morph-weight per-target absolute error `tolerance`")
	fs.BoolVar(&collapseConstant, "collapse-constant", false, "collapse constant channels down to 1 keyframe instead of 2 endpoint keyframes")
	fs.StringVar(&errorSpace, "error-space", "local", "error `space`: local bounds each channel by -pos-tol, -rot-tol-deg and -scale-tol; object bounds translation, rotation and scale keys by how far they move virtual vertices around each joint and its descendants, keeping -weight-tol for morph weights (quantize afterwards with export -quantize-anim)")
	fs.Float64Var(&shell, "shell", 0.03, "object-space distance in `meters` of the virtual vertices from each joint")
	fs.Float64Var(&tol, "tol", 5e-4, "object-space vertex error tolerance in `meters` for bones -bone-tol does not match")
	fs.StringVar(&boneTol, "bone-tol", "", "object-space tolerance overrides as comma-separated `pattern=meters` pairs, case-insensitive globs where the first match wins, such as 'Head=0.0003,*Finger*=0.002'")
	fs.BoolVar(&report, "report", false, "print per clip the keys, estimated animation bytes and largest object-space error with its bone")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animdecimate takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("animdecimate input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animdecimate requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		var posSet, rotSet, scaleSet, weightSet, shellSet, tolSet, boneTolSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "shell":
				shellSet = true
			case "tol":
				tolSet = true
			case "bone-tol":
				boneTolSet = true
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
			return clicore.Usagef("-pos-tol must be finite and >= 0, got %v", posTol)
		}
		if math.IsNaN(rotTolDeg) || math.IsInf(rotTolDeg, 0) || rotTolDeg < 0 {
			return clicore.Usagef("-rot-tol-deg must be finite and >= 0, got %v", rotTolDeg)
		}
		if math.IsNaN(scaleTol) || math.IsInf(scaleTol, 0) || scaleTol < 0 {
			return clicore.Usagef("-scale-tol must be finite and >= 0, got %v", scaleTol)
		}
		if math.IsNaN(weightTol) || math.IsInf(weightTol, 0) || weightTol < 0 {
			return clicore.Usagef("-weight-tol must be finite and >= 0, got %v", weightTol)
		}

		if errorSpace != "local" && errorSpace != "object" {
			return clicore.Usagef("-error-space must be local or object, got %q", errorSpace)
		}
		if errorSpace == "local" && (shellSet || tolSet || boneTolSet) {
			return clicore.Usagef("-shell, -tol and -bone-tol require -error-space object")
		}
		if math.IsNaN(shell) || math.IsInf(shell, 0) || shell < 0 {
			return clicore.Usagef("-shell must be finite and >= 0, got %v", shell)
		}
		if math.IsNaN(tol) || math.IsInf(tol, 0) || tol < 0 {
			return clicore.Usagef("-tol must be finite and >= 0, got %v", tol)
		}
		boneTols, err := animrootmotion.ParseAnimDecimateBoneTols(boneTol)
		if err != nil {
			return clicore.Usagef("-bone-tol: %v", err)
		}

		doc := adecResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animdecimate"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animrootmotion.DecimateAnimGLB(in, out, animrootmotion.AnimDecimateOptions{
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
			ErrorSpace:       errorSpace,
			Shell:            shell,
			ShellSet:         true,
			Tol:              tol,
			TolSet:           true,
			BoneTols:         boneTols,
			Report:           report,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimDecimateReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animdecimate: clips=%d/%d keys=%d->%d (-%.2f%%) bytes=%d->%d (-%.2f%%)\n",
				rep.ClipsProcessed, rep.TotalAnimations,
				rep.OriginalKeyframes, rep.OutputKeyframes, rep.ReductionPct,
				rep.OriginalBytes, rep.OutputBytes, rep.BytesReductionPct)
			for _, cr := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %s: keys=%d->%d (-%.2f%%) maxPos=%.6gm maxRot=%.4gdeg channels=%d\n",
					cr.Clip, cr.OriginalKeyframes, cr.OutputKeyframes, cr.ReductionPct,
					cr.MaxPosError, cr.MaxRotErrorDeg, cr.Channels)
			}
			if report {
				for _, cr := range rep.Clips {
					bone := cr.MaxObjectErrorBone
					if bone == "" {
						bone = "-"
					}
					fmt.Fprintf(a.Stdout, "  report %s: keys=%d->%d bytes~%d->%d maxObjectError=%.6gm bone=%s\n",
						cr.Clip, cr.OriginalKeyframes, cr.OutputKeyframes,
						cr.EstimatedBytesBefore, cr.EstimatedBytesAfter, cr.MaxObjectError, bone)
				}
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
