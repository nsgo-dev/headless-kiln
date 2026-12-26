package animr

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var AnimresampleCommand = &clikit.Command{
	Name:    "animresample",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Resample glTF animation clips to a key on every frame of a uniform rate; for fewer keys, kiln animbake -fps resamples and then drops the ones it can",
	Define:  arsmDefineCommand,
}

type arsmResult struct {
	clikit.Result
	*animrootmotion.AnimResampleFPSReport
}

func arsmDefineCommand(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		fps        float64
		clip       string
		includeEnd bool
		keepStep   bool
		asJSON     bool
	)
	defaults := animrootmotion.DefaultAnimResampleFPSOptions()
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.Float64Var(&fps, "fps", defaults.FPS, "target uniform sampling rate in `fps` (1..240)")
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (default all clips)")
	fs.BoolVar(&includeEnd, "include-end", defaults.IncludeEnd, "append exact clip endTime as final keyframe when duration is not a multiple of 1/fps")
	fs.BoolVar(&keepStep, "keep-step", defaults.KeepStep, "preserve STEP interpolation channels untouched instead of resampling to LINEAR")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("animresample takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.ModelGLB("animresample", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("animresample requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", out)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < 1 || fps > 240 {
			return clikit.Usagef("-fps must be finite and in [1, 240], got %g", fps)
		}

		doc := arsmResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "animresample"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.Result)
		}

		rep, err := animrootmotion.ResampleAnimFPSGLB(src, out, animrootmotion.AnimResampleFPSOptions{
			FPS:        fps,
			Clip:       clip,
			IncludeEnd: includeEnd,
			KeepStep:   keepStep,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimResampleFPSReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animresample: fps=%g clips=%d keys=%d->%d\n",
				rep.FPS, rep.ProcessedClips, rep.InputKeyframes, rep.OutputKeyframes)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %q duration=%.3fs channels=%d keys=%d->%d samples=%d\n",
					c.Name, c.Duration, c.Channels, c.InputKeyframes, c.OutputKeyframes, c.SamplesPerChannel)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
