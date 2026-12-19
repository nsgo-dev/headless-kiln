package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animslice"
	"math"
	"path/filepath"
	"strings"
)

var animdedupCommand = &command{
	name:    "animdedup",
	args:    "<input.glb>",
	summary: "Remove redundant constant holds and collinear intermediate keyframes from glTF animations",
	define:  addpDefine,
}

type addpResult struct {
	result
	*animslice.AnimDedupReport
}

func addpDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip       string
		posTol     float64
		rotTol     float64
		scaleTol   float64
		weightTol  float64
		dropStatic bool
		channels   string
		out        string
		asJSON     bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` (all clips when omitted)")
	fs.Float64Var(&posTol, "pos-tol", 1e-4, "maximum translation Euclidean error in `meters` (>= 0)")
	fs.Float64Var(&rotTol, "rot-tol", 0.05, "maximum rotation SLERP angular error in `degrees` (>= 0)")
	fs.Float64Var(&scaleTol, "scale-tol", 1e-4, "maximum scale component `error` (>= 0)")
	fs.Float64Var(&weightTol, "weight-tol", 1e-4, "maximum morph target weight `error` (>= 0)")
	fs.BoolVar(&dropStatic, "drop-static", false, "drop constant channels whose value matches the node rest pose")
	fs.StringVar(&channels, "channels", "all", "comma-separated target `channels`: all, translation, rotation, scale, weights")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animdedup takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animdedup input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animdedup requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		if math.IsNaN(posTol) || math.IsInf(posTol, 0) || posTol < 0 {
			return usagef("-pos-tol must be >= 0, got %v", posTol)
		}
		if math.IsNaN(rotTol) || math.IsInf(rotTol, 0) || rotTol < 0 {
			return usagef("-rot-tol must be >= 0, got %v", rotTol)
		}
		if math.IsNaN(scaleTol) || math.IsInf(scaleTol, 0) || scaleTol < 0 {
			return usagef("-scale-tol must be >= 0, got %v", scaleTol)
		}
		if math.IsNaN(weightTol) || math.IsInf(weightTol, 0) || weightTol < 0 {
			return usagef("-weight-tol must be >= 0, got %v", weightTol)
		}

		doc := addpResult{
			result: result{Version: jsonVersion, Command: "animdedup"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animslice.DedupAnimGLB(in, out, animslice.AnimDedupOptions{
			Clip:         clip,
			PosTol:       posTol,
			PosTolSet:    true,
			RotTolDeg:    rotTol,
			RotTolSet:    true,
			ScaleTol:     scaleTol,
			ScaleTolSet:  true,
			WeightTol:    weightTol,
			WeightTolSet: true,
			DropStatic:   dropStatic,
			Channels:     channels,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimDedupReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animdedup: clips=%d channels=%d dropped=%d keys=%d->%d (-%.2f%%) bytes=%d->%d\n",
				rep.ClipsProcessed, rep.ChannelsProcessed, rep.ChannelsDropped,
				rep.KeyframesBefore, rep.KeyframesAfter, rep.ReductionPercent,
				rep.InputBytes, rep.OutputBytes)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
