package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animscaleCommand = &cliassemble2.Command{
	Name:    "animscale",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Scale animation translation, rotation amplitude, scale deviation, and morph weights in a GLB; to add a constant offset or rotation use kiln animshift",
	Define:  asclDefine,
}

type asclResult struct {
	clicore.JSONResult
	*animslice.AnimScaleReport
}

func asclDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip         string
		node         string
		posScale     float64
		rotScale     float64
		scaleAmp     float64
		weightScale  float64
		aroundRest   bool
		clampWeights bool
		out          string
		asJSON       bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (empty processes all clips)")
	fs.StringVar(&node, "joints", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the target nodes (all nodes when omitted)")
	fs.Float64Var(&posScale, "pos-scale", 1.0, "translation track scale `factor` (>= 0; 1.0 leaves unchanged)")
	fs.Float64Var(&rotScale, "rot-scale", 1.0, "geodesic rotation amplitude `factor` around rest pose (>= 0; 0 freezes at rest)")
	fs.Float64Var(&scaleAmp, "scale-amp", 1.0, "scale-channel deviation `factor` around rest scale (>= 0)")
	fs.Float64Var(&weightScale, "weight-scale", 1.0, "morph-target weight `factor` (>= 0)")
	fs.BoolVar(&aroundRest, "around-rest", false, "scale translation displacement around each node's rest translation")
	fs.BoolVar(&clampWeights, "clamp-weights", false, "clamp scaled morph-target weights to [0, 1]")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animscale takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animscale", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animscale requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if err := clikit.NeedEdit(fs, "pos-scale", "rot-scale", "scale-amp", "weight-scale", "clamp-weights"); err != nil {
			return err
		}
		for _, chk := range []struct {
			flag string
			val  float64
		}{
			{"-pos-scale", posScale},
			{"-rot-scale", rotScale},
			{"-scale-amp", scaleAmp},
			{"-weight-scale", weightScale},
		} {
			if math.IsNaN(chk.val) || math.IsInf(chk.val, 0) || chk.val < 0 {
				return clicore.Usagef("%s must be finite and >= 0, got %v", chk.flag, chk.val)
			}
		}

		doc := asclResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animscale"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animslice.ScaleAnimGLB(src, out, animslice.AnimScaleOptions{
			Clip:         clip,
			Node:         node,
			PosScale:     posScale,
			RotScale:     rotScale,
			ScaleAmp:     scaleAmp,
			WeightScale:  weightScale,
			AroundRest:   aroundRest,
			ClampWeights: clampWeights,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimScaleReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animscale: clips=%d pos=%.4g rot=%.4g scale=%.4g weight=%.4g aroundRest=%t clampWeights=%t\n",
				rep.ClipsProcessed, rep.PosScale, rep.RotScale, rep.ScaleAmp, rep.WeightScale, rep.AroundRest, rep.ClampWeights)
			for _, cr := range rep.ClipReports {
				fmt.Fprintf(a.Stdout, "  %s: modified=%d/%d (T=%d R=%d S=%d W=%d) maxRot=%.2f->%.2f deg maxTrans=%.4f->%.4f\n",
					cr.Name, cr.ChannelsModified, cr.ChannelsTotal,
					cr.TranslationModified, cr.RotationModified, cr.ScaleModified, cr.WeightsModified,
					cr.MaxRotationDegBefore, cr.MaxRotationDegAfter,
					cr.MaxTranslationBefore, cr.MaxTranslationAfter)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
