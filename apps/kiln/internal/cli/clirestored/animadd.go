package clirestored

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animaddCommand = &cliassemble2.Command{
	Name:    "animadd",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Extract the additive delta of an animation clip from a reference pose, for an engine's additive layer or kiln clip layer -mode add -add-ref delta, which puts it onto another clip",
	Define:  aaddDefine,
}

type aaddResult struct {
	clicore.JSONResult
	*animimport.AnimAddReport
}

func aaddDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		baseClip string
		refClip  string
		refTime  float64
		outName  string
		fps      float64
		replace  bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&baseClip, "base-clip", "", "`name` or 0-based index of the clip to take the delta of (defaults to animation 0)")
	fs.StringVar(&refClip, "ref-clip", "", "reference pose clip `name` or 0-based index (defaults to -base-clip at -ref-time)")
	fs.Float64Var(&refTime, "ref-time", 0.0, "reference pose sample time in `seconds` within -ref-clip")
	fs.StringVar(&outName, "name", "", "output clip `name` (defaults to <base>_additive)")
	fs.Float64Var(&fps, "fps", 30.0, "uniform sample `rate` in frames per second for the baked output clip")
	fs.BoolVar(&replace, "replace", false, "replace an existing animation clip with the same output name if present")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animadd takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animadd", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animadd requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		if math.IsNaN(refTime) || math.IsInf(refTime, 0) || refTime < 0 {
			return clicore.Usagef("-ref-time must be finite and >= 0, got %v", refTime)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return clicore.Usagef("-fps must be finite and > 0, got %v", fps)
		}

		doc := aaddResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animadd"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animimport.ProcessAnimAddGLB(src, out, animimport.AnimAddOptions{
			BaseClip: baseClip,
			RefClip:  refClip,
			RefTime:  refTime,
			OutName:  outName,
			FPS:      fps,
			Replace:  replace,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimAddReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animadd: out=%q duration=%.3fs channels=%d keyframes=%d total=%d\n",
				rep.OutName, rep.Duration, rep.Channels, rep.Keyframes, rep.TotalAnimations)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
