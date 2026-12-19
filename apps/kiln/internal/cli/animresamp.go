package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animrootmotion"
	"math"
	"path/filepath"
	"strings"
)

var animresampCommand = &command{
	name:    "animresamp",
	args:    "<input.glb>",
	summary: "Resample glTF animation clips to a uniform frame rate and simplify keyframes with error-bounded RDP decimation",
	define:  arespDefineCommand,
}

type arespResult struct {
	result
	*animrootmotion.AnimResampleReport
}

func arespDefineCommand(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName  string
		fps       float64
		simplify  bool
		posTol    float64
		rotTolDeg float64
		scaleTol  float64
		weightTol float64
		out       string
		asJSON    bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` to resample (default all clips)")
	fs.Float64Var(&fps, "fps", 0, "uniform resample frame rate in `Hz` (> 0 resamples at 1/fps keeping exact first and last timestamps; 0 keeps original timestamps)")
	fs.BoolVar(&simplify, "simplify", true, "apply error-bounded Ramer-Douglas-Peucker curve simplification after optional resampling")
	fs.Float64Var(&posTol, "pos-tol", animrootmotion.DefaultResamplePosTol, "maximum translation error in `meters` for curve simplification")
	fs.Float64Var(&rotTolDeg, "rot-tol-deg", animrootmotion.DefaultResampleRotTolDeg, "maximum rotation error in `degrees` for curve simplification")
	fs.Float64Var(&scaleTol, "scale-tol", animrootmotion.DefaultResampleScaleTol, "maximum scale error `delta` for curve simplification")
	fs.Float64Var(&weightTol, "weight-tol", animrootmotion.DefaultResampleWeightTol, "maximum morph weight error `delta` for curve simplification")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animresamp takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animresamp input %q must be a .glb file", in)
		}
		if out == "" {
			return usagef("animresamp requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		if err := arespValidateFloatFlag("fps", fps); err != nil {
			return err
		}
		if err := arespValidateFloatFlag("pos-tol", posTol); err != nil {
			return err
		}
		if err := arespValidateFloatFlag("rot-tol-deg", rotTolDeg); err != nil {
			return err
		}
		if err := arespValidateFloatFlag("scale-tol", scaleTol); err != nil {
			return err
		}
		if err := arespValidateFloatFlag("weight-tol", weightTol); err != nil {
			return err
		}

		doc := arespResult{
			result: result{Version: jsonVersion, Command: "animresamp"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animrootmotion.ResampleAnimGLB(in, out, animrootmotion.AnimResampleOptions{
			Clip:      clipName,
			FPS:       fps,
			Simplify:  simplify,
			PosTol:    posTol,
			RotTolDeg: rotTolDeg,
			ScaleTol:  scaleTol,
			WeightTol: weightTol,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimResampleReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animresamp: clips=%d channels=%d keys=%d->%d (%.1f%% reduction)\n",
				rep.ClipsProcessed, rep.ChannelsProcessed, rep.KeysBefore, rep.KeysAfter, rep.ReductionPct)
			for _, c := range rep.ClipReports {
				fmt.Fprintf(a.stdout, "  %q duration=%.3fs channels=%d keys=%d->%d\n",
					c.Name, c.Duration, c.Channels, c.KeysBefore, c.KeysAfter)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func arespValidateFloatFlag(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return usagef("-%s must be finite and >= 0, got %g", name, v)
	}
	return nil
}
