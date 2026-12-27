package clirestored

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

var animspeedCommand = &cliassemble2.Command{
	Name:    "animspeed",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Retime, speed-scale, zero-start, and lock root translation on animation clips in a .glb; for a varying speed or a hitstop hold use kiln clip speedcurve",
	Define:  aspdDefine,
}

type aspdResult struct {
	clicore.JSONResult
	*animslice.AnimSpeedReport
}

func aspdDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName   string
		speed      float64
		duration   float64
		name       string
		appendCl   bool
		replace    bool
		zeroStart  bool
		lockRootXZ bool
		lockRootY  bool
		rootNode   string
		out        string
		asJSON     bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` or 0-based index (default all clips)")
	fs.Float64Var(&speed, "speed", 1.0, "playback speed `multiplier` (> 0; 2.0 halves duration, 0.5 doubles duration; excludes -duration)")
	fs.Float64Var(&duration, "duration", 0, "exact target clip duration in `seconds` (> 0; excludes non-1.0 -speed)")
	fs.StringVar(&name, "name", "", "output clip `name` when targeting a single clip (default preserves name or adds _retimed with -append)")
	fs.BoolVar(&appendCl, "append", false, "keep the original clips and append the retimed clip(s) instead of replacing them; commands that rewrite clips default to false, ones that add clips to true")
	fs.BoolVar(&replace, "replace", false, "with -append, replace an existing animation clip with the same output name if present")
	fs.BoolVar(&zeroStart, "zero-start", true, "shift the earliest timestamp of each processed clip to 0.0")
	fs.BoolVar(&lockRootXZ, "lock-root-xz", false, "lock root node X and Z translation across all keyframes to its first keyframe; to make a clip play in place use kiln rootmotion")
	fs.BoolVar(&lockRootY, "lock-root-y", false, "lock root node Y translation across all keyframes to its first keyframe")
	fs.StringVar(&rootNode, "root", "", "explicit root node `name` for root translation locking (default auto-detect skin root joint or top-most animated translation node)")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animspeed takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animspeed", in)
		if err != nil {
			return err
		}
		defer done()
		if out == "" {
			return clicore.Usagef("animspeed requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if math.IsNaN(speed) || math.IsInf(speed, 0) || speed <= 0 {
			return clicore.Usagef("-speed must be finite and > 0, got %g", speed)
		}
		if math.IsNaN(duration) || math.IsInf(duration, 0) || duration < 0 {
			return clicore.Usagef("-duration must be finite and >= 0, got %g", duration)
		}
		if replace && !appendCl {
			return clicore.Usagef("-replace needs -append")
		}
		if duration > 0 && math.Abs(speed-1.0) > 1e-12 {
			return clicore.Usagef("-duration and non-1.0 -speed are mutually exclusive")
		}

		doc := aspdResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animspeed"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animslice.RetimeAnimGLB(src, out, animslice.AnimSpeedOptions{
			Clip:       clipName,
			Speed:      speed,
			Duration:   duration,
			Name:       name,
			Append:     appendCl,
			Replace:    replace,
			ZeroStart:  zeroStart,
			LockRootXZ: lockRootXZ,
			LockRootY:  lockRootY,
			RootNode:   rootNode,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimSpeedReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animspeed: clips=%d speed=%.3gx append=%t lockXZ=%t lockY=%t\n",
				rep.ClipsProcessed, rep.Speed, rep.Append, rep.RootLockedXZ, rep.RootLockedY)
			for _, c := range rep.ClipReports {
				fmt.Fprintf(a.Stdout, "  %q -> %q %.3fs -> %.3fs channels=%d\n",
					c.Name, c.OutputClip, c.DurationBefore, c.DurationAfter, c.Channels)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
