package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animclipedit"
	"math"
	"path/filepath"
	"strings"
)

var animshiftCommand = &command{
	name:    "animshift",
	args:    "<input.glb>",
	summary: "Shift spatial animation keyframe values (translation, rotation bias, scale) on matching nodes",
	define:  ashfDefine,
}

type ashfResult struct {
	result
	*animclipedit.AnimShiftReport
}

func ashfDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip             string
		mask             string
		tx, ty, tz       float64
		rx, ry, rz       float64
		rotateOrder      string
		sx, sy, sz       float64
		scaleTranslation bool
		out              string
		asJSON           bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` (all clips when omitted)")
	fs.StringVar(&mask, "mask", "", "comma-separated case-insensitive node `substrings` (all nodes when omitted)")
	fs.Float64Var(&tx, "tx", 0, "additive X translation `offset` in meters")
	fs.Float64Var(&ty, "ty", 0, "additive Y translation `offset` in meters")
	fs.Float64Var(&tz, "tz", 0, "additive Z translation `offset` in meters")
	fs.Float64Var(&rx, "rx", 0, "XYZ Euler X rotation bias in `degrees`")
	fs.Float64Var(&ry, "ry", 0, "XYZ Euler Y rotation bias in `degrees`")
	fs.Float64Var(&rz, "rz", 0, "XYZ Euler Z rotation bias in `degrees`")
	fs.StringVar(&rotateOrder, "rotate-order", "pre", "rotation composition `order`: pre (parent/world) or post (local)")
	fs.Float64Var(&sx, "sx", 1, "multiplicative X scale `factor` (> 0)")
	fs.Float64Var(&sy, "sy", 1, "multiplicative Y scale `factor` (> 0)")
	fs.Float64Var(&sz, "sz", 1, "multiplicative Z scale `factor` (> 0)")
	fs.BoolVar(&scaleTranslation, "scale-translation", false, "also multiply translation keyframes by scale before adding translation offset")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animshift takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animshift input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animshift requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		for _, pair := range []struct {
			name string
			val  float64
		}{
			{"-tx", tx}, {"-ty", ty}, {"-tz", tz},
			{"-rx", rx}, {"-ry", ry}, {"-rz", rz},
		} {
			if math.IsNaN(pair.val) || math.IsInf(pair.val, 0) {
				return usagef("%s must be finite, got %v", pair.name, pair.val)
			}
		}
		for _, pair := range []struct {
			name string
			val  float64
		}{
			{"-sx", sx}, {"-sy", sy}, {"-sz", sz},
		} {
			if math.IsNaN(pair.val) || math.IsInf(pair.val, 0) || pair.val <= 0 {
				return usagef("%s must be finite and > 0, got %v", pair.name, pair.val)
			}
		}
		switch strings.ToLower(strings.TrimSpace(rotateOrder)) {
		case "pre", "post", "world", "local":
		default:
			return usagef("-rotate-order must be pre or post, got %q", rotateOrder)
		}

		doc := ashfResult{
			result: result{Version: jsonVersion, Command: "animshift"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animclipedit.ShiftAnimGLB(in, out, animclipedit.AnimShiftOptions{
			Clip:             clip,
			Mask:             mask,
			Translate:        [3]float64{tx, ty, tz},
			RotateDeg:        [3]float64{rx, ry, rz},
			RotateOrder:      rotateOrder,
			Scale:            [3]float64{sx, sy, sz},
			ScaleExplicit:    true,
			ScaleTranslation: scaleTranslation,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimShiftReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animshift: clips=%d channels=%d keys=%d translate=[%g %g %g] rotateDeg=[%g %g %g] (%s) scale=[%g %g %g]\n",
				rep.ClipsProcessed, rep.ChannelsModified, rep.KeyframesModified,
				rep.Translate[0], rep.Translate[1], rep.Translate[2],
				rep.RotateDeg[0], rep.RotateDeg[1], rep.RotateDeg[2], rep.RotateOrder,
				rep.Scale[0], rep.Scale[1], rep.Scale[2])
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
