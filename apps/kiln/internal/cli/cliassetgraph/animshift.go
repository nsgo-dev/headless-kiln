package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animshiftCommand = &cliassemble2.Command{
	Name:    "animshift",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Shift spatial animation keyframe values (translation, rotation bias, scale) on matching nodes; to shift a clip in time use kiln animoffset",
	Define:  ashfDefine,
}

type ashfResult struct {
	clicore.JSONResult
	*animclipedit.AnimShiftReport
}

func ashfDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.StringVar(&mask, "joints", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the target nodes (all nodes when omitted)")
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
	fs.BoolVar(&scaleTranslation, "scale-translation", false, "also multiply translation keyframes by scale before adding translation offset; to make a motion larger or smaller use kiln animscale")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animshift takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animshift", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animshift requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if err := clikit.NeedEdit(fs, "tx", "ty", "tz", "rx", "ry", "rz", "sx", "sy", "sz"); err != nil {
			return err
		}
		for _, pair := range []struct {
			name string
			val  float64
		}{
			{"-tx", tx}, {"-ty", ty}, {"-tz", tz},
			{"-rx", rx}, {"-ry", ry}, {"-rz", rz},
		} {
			if math.IsNaN(pair.val) || math.IsInf(pair.val, 0) {
				return clicore.Usagef("%s must be finite, got %v", pair.name, pair.val)
			}
		}
		for _, pair := range []struct {
			name string
			val  float64
		}{
			{"-sx", sx}, {"-sy", sy}, {"-sz", sz},
		} {
			if math.IsNaN(pair.val) || math.IsInf(pair.val, 0) || pair.val <= 0 {
				return clicore.Usagef("%s must be finite and > 0, got %v", pair.name, pair.val)
			}
		}
		switch strings.ToLower(strings.TrimSpace(rotateOrder)) {
		case "pre", "post", "world", "local":
		default:
			return clicore.Usagef("-rotate-order must be pre or post, got %q", rotateOrder)
		}

		doc := ashfResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animshift"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animclipedit.ShiftAnimGLB(src, out, animclipedit.AnimShiftOptions{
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
		rep.Input = in

		doc.AnimShiftReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animshift: clips=%d channels=%d keys=%d translate=[%g %g %g] rotateDeg=[%g %g %g] (%s) scale=[%g %g %g]\n",
				rep.ClipsProcessed, rep.ChannelsModified, rep.KeyframesModified,
				rep.Translate[0], rep.Translate[1], rep.Translate[2],
				rep.RotateDeg[0], rep.RotateDeg[1], rep.RotateDeg[2], rep.RotateOrder,
				rep.Scale[0], rep.Scale[1], rep.Scale[2])
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
