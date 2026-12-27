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

var animsmoothCommand = &cliassemble2.Command{
	Name:    "animsmooth",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Smooth glTF/GLB animation curves with Gaussian, moving-average, or Laplacian filtering; to stack it with other curve modifiers or keep it to a frame range use kiln fcurve",
	Define:  asmtDefine,
}

type asmtResult struct {
	clicore.JSONResult
	*animclipedit.AnimSmoothReport
}

func asmtDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip       string
		method     string
		window     int
		sigma      float64
		iterations int
		strength   float64
		lockEnds   bool
		loop       bool
		channels   string
		out        string
		asJSON     bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.StringVar(&method, "method", "gaussian", "smoothing `kernel`: gaussian, box, or laplacian")
	fs.IntVar(&window, "window", 5, "odd smoothing window `size` >= 3 (e.g. 3, 5, 7, 9)")
	fs.Float64Var(&sigma, "sigma", 1.0, "Gaussian standard deviation `value` > 0 (used with -method gaussian)")
	fs.IntVar(&iterations, "iterations", 1, "number of smoothing `passes` (1-20)")
	fs.Float64Var(&strength, "strength", 1.0, "blend `factor` in (0, 1] between original and smoothed keyframes")
	fs.BoolVar(&lockEnds, "lock-ends", true, "keep first and last keyframes unmodified")
	fs.BoolVar(&loop, "loop", false, "wrap neighbor sampling circularly for cyclic animations")
	fs.StringVar(&channels, "channels", "all", "comma-separated `paths` to smooth: translation, rotation, scale, weights, or all")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animsmooth takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animsmooth", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animsmooth requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		m := strings.ToLower(strings.TrimSpace(method))
		switch m {
		case "gaussian", "box", "laplacian":
		default:
			return clicore.Usagef("-method must be gaussian, box, or laplacian, got %q", method)
		}
		if window < 3 || window%2 == 0 {
			return clicore.Usagef("-window must be an odd integer >= 3, got %d", window)
		}
		if math.IsNaN(sigma) || math.IsInf(sigma, 0) || sigma <= 0 {
			return clicore.Usagef("-sigma must be finite and > 0, got %v", sigma)
		}
		if iterations < 1 || iterations > 20 {
			return clicore.Usagef("-iterations must be between 1 and 20, got %d", iterations)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 || strength > 1 {
			return clicore.Usagef("-strength must be in (0, 1], got %v", strength)
		}
		if _, err := animclipedit.ParseAnimSmoothChannels(channels); err != nil {
			return clicore.Usagef("-channels: %v", err)
		}

		doc := asmtResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animsmooth"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animclipedit.SmoothAnimGLB(src, out, animclipedit.AnimSmoothOptions{
			Clip:       clip,
			Method:     m,
			Window:     window,
			Sigma:      sigma,
			Iterations: iterations,
			Strength:   strength,
			LockEnds:   lockEnds,
			Loop:       loop,
			Channels:   channels,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimSmoothReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animsmooth: method=%s window=%d iterations=%d strength=%.3g clips=%d/%d channels=%d keys=%d maxPos=%.6gm maxRot=%.4gdeg\n",
				rep.Method, rep.Window, rep.Iterations, rep.Strength,
				rep.ClipsProcessed, rep.TotalAnimations,
				rep.ChannelsSmoothed, rep.KeyframesSmoothed,
				rep.MaxPositionDelta, rep.MaxRotationDegDelta)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
