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

var animoffsetCommand = &cliassemble2.Command{
	Name:    "animoffset",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Phase-shift and time-offset cyclic animation clips with exact periodic wrap-around; to delay bones one after another use kiln animstagger, and to move values in space kiln animshift",
	Define:  aofsDefine,
}

type aofsResult struct {
	clicore.JSONResult
	*animslice.AnimOffsetReport
}

func aofsDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip     string
		name     string
		phase    float64
		shiftSec float64
		fps      float64
		count    int
		appendTo bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.StringVar(&name, "name", "", "output clip `name` (or base name when -count > 1; requires a single target clip)")
	fs.Float64Var(&phase, "phase", 0, "normalized cyclic phase offset in `[0,1)` (wrapped modulo 1; excludes -shift-sec)")
	fs.Float64Var(&shiftSec, "shift-sec", 0, "cyclic time offset in `seconds` (wrapped modulo clip duration; excludes -phase)")
	fs.Float64Var(&fps, "fps", 30, "uniform resampling `fps` (0 preserves keyframe density)")
	fs.IntVar(&count, "count", 1, "number of evenly staggered phase-offset variants `N` (>= 1; names <orig>_p1.._pN when > 1)")
	fs.BoolVar(&appendTo, "append", false, "keep the original clips and append the shifted clip(s) instead of replacing them; commands that rewrite clips default to false, ones that add clips to true")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animoffset takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animoffset", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animoffset requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if err := clikit.NeedEdit(fs, "phase", "shift-sec", "count"); err != nil {
			return err
		}

		var hasPhase, hasShiftSec bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "phase":
				hasPhase = true
			case "shift-sec":
				hasShiftSec = true
			}
		})

		if hasPhase && hasShiftSec {
			return clicore.Usagef("-phase and -shift-sec are mutually exclusive")
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clicore.Usagef("-phase must be finite, got %v", phase)
		}
		if math.IsNaN(shiftSec) || math.IsInf(shiftSec, 0) {
			return clicore.Usagef("-shift-sec must be finite, got %v", shiftSec)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < 0 {
			return clicore.Usagef("-fps must be finite and >= 0, got %v", fps)
		}
		if count < 1 {
			return clicore.Usagef("-count must be >= 1, got %d", count)
		}

		doc := aofsResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animoffset"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animslice.OffsetAnimGLB(src, out, animslice.AnimOffsetOptions{
			Clip:        clip,
			Name:        name,
			Phase:       phase,
			HasPhase:    hasPhase,
			ShiftSec:    shiftSec,
			HasShiftSec: hasShiftSec,
			FPS:         fps,
			Count:       count,
			Append:      appendTo,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimOffsetReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animoffset: clips=%d count=%d append=%t fps=%.6g total=%d\n",
				rep.ClipsProcessed, rep.Count, rep.Append, rep.FPS, rep.TotalAnimations)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %s: dur=%.3fs phase=%.3f shift=%.3fs frames=%d -> [%s]\n",
					c.Clip, c.OriginalDuration, c.Phase, c.ShiftSec, c.Frames, strings.Join(c.OutputClips, ", "))
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
