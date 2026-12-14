package cli

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
)

var animsplitCommand = &command{
	name:    "animsplit",
	args:    "<input.glb>",
	summary: "Split a monolithic glTF animation timeline into multiple named clips with exact boundary interpolation",
	define:  asplDefineCommand,
}

type asplResult struct {
	result
	*anim.AnimSplitReport
}

func asplDefineCommand(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName   string
		rangesSpec string
		framesSpec string
		fps        float64
		keepSource bool
		zeroStart  bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&clipName, "clip", "", "source animation clip `name` to split (default the first clip)")
	fs.StringVar(&rangesSpec, "ranges", "", "comma-separated `name:start-end` clip ranges in seconds (e.g. idle:0-1.2,walk:1.2-2.0,attack:2.0-2.8); excludes -frames")
	fs.StringVar(&framesSpec, "frames", "", "comma-separated `name:start-end` frame ranges converted using -fps (e.g. idle:0-36,walk:36-60); excludes -ranges")
	fs.Float64Var(&fps, "fps", 30, "frame rate in `Hz` used to convert -frames ranges to seconds")
	fs.BoolVar(&keepSource, "keep-source", false, "keep the original monolithic clip alongside the newly split clips")
	fs.BoolVar(&zeroStart, "zero-start", true, "shift each split clip's timestamps to start at 0.0 seconds")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animsplit takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animsplit input %q must be a .glb file", in)
		}
		if out == "" {
			return usagef("animsplit requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		hasRanges := strings.TrimSpace(rangesSpec) != ""
		hasFrames := strings.TrimSpace(framesSpec) != ""
		if !hasRanges && !hasFrames {
			return usagef("animsplit requires -ranges or -frames")
		}
		if hasRanges && hasFrames {
			return usagef("-ranges and -frames are mutually exclusive")
		}

		var (
			ranges []anim.AnimSplitRange
			err    error
		)
		if hasRanges {
			ranges, err = anim.ParseAnimSplitRanges(rangesSpec)
			if err != nil {
				return usagef("-ranges: %v", err)
			}
		} else {
			if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
				return usagef("-fps must be finite and > 0, got %g", fps)
			}
			ranges, err = anim.ParseAnimSplitFrames(framesSpec, fps)
			if err != nil {
				return usagef("-frames: %v", err)
			}
		}

		doc := asplResult{
			result: result{Version: jsonVersion, Command: "animsplit"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := anim.SplitAnimGLB(in, out, anim.AnimSplitOptions{
			SourceClip: clipName,
			Ranges:     ranges,
			KeepSource: keepSource,
			ZeroStart:  zeroStart,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimSplitReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animsplit: source=%q created=%d total=%d\n",
				rep.SourceClip, rep.ClipsCreated, rep.TotalAnimations)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.stdout, "  %q [%.3fs..%.3fs] duration=%.3fs channels=%d keyframes=%d\n",
					c.Name, c.Start, c.End, c.Duration, c.Channels, c.Keyframes)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
