package animp

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var AnimphaseCommand = &clikit.Command{
	Name:    "animphase",
	Args:    "<input.glb>",
	Summary: "Cyclically phase-shift a looping animation clip or generate staggered-phase crowd variants in a .glb",
	Define:  aphsDefine,
}

type aphsResult struct {
	clikit.Result
	*animslice.AnimPhaseReport
}

func aphsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName string
		phase    float64
		shiftSec float64
		variants int
		fps      float64
		out      string
		asJSON   bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` (default the first clip)")
	fs.Float64Var(&phase, "phase", 0, "normalized cyclic phase `shift` in [0, 1) wrapped modulo 1 (excludes -shift-sec)")
	fs.Float64Var(&shiftSec, "shift-sec", 0, "cyclic phase shift in `seconds` wrapped modulo clip duration (excludes -phase)")
	fs.IntVar(&variants, "variants", 0, "append `N` (>= 2) evenly staggered-phase variant clips named <clip>_p0..<clip>_p(N-1)")
	fs.Float64Var(&fps, "fps", 30.0, "resampling frame `rate` in frames per second for cyclic evaluation (> 0)")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("animphase takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clikit.Usagef("animphase input %q must be a .glb file", in)
		}
		if out == "" {
			return clikit.Usagef("animphase requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", out)
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %g", phase)
		}
		if math.IsNaN(shiftSec) || math.IsInf(shiftSec, 0) {
			return clikit.Usagef("-shift-sec must be finite, got %g", shiftSec)
		}
		if phase != 0 && shiftSec != 0 {
			return clikit.Usagef("-phase and -shift-sec are mutually exclusive")
		}
		if variants < 0 || variants == 1 {
			return clikit.Usagef("-variants must be 0 or >= 2, got %d", variants)
		}
		if variants >= 2 && (phase != 0 || shiftSec != 0) {
			return clikit.Usagef("-variants cannot be combined with non-zero -phase or -shift-sec")
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return clikit.Usagef("-fps must be finite and > 0, got %g", fps)
		}

		doc := aphsResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "animphase"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.Result)
		}

		rep, err := animslice.ShiftAnimPhaseGLB(in, out, animslice.AnimPhaseOptions{
			Clip:     clipName,
			Phase:    phase,
			ShiftSec: shiftSec,
			Variants: variants,
			FPS:      fps,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimPhaseReport = &rep
		if !asJSON {
			if rep.VariantsCreated > 0 {
				fmt.Fprintf(a.Stdout, "animphase: clip=%q duration=%.3fs variants=%d total=%d (%s)\n",
					rep.Clip, rep.Duration, rep.VariantsCreated, rep.TotalAnimations, strings.Join(rep.CreatedClips, ", "))
			} else {
				fmt.Fprintf(a.Stdout, "animphase: clip=%q duration=%.3fs phase=%.4f shift=%.4fs total=%d\n",
					rep.Clip, rep.Duration, rep.Phase, rep.ShiftSec, rep.TotalAnimations)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
