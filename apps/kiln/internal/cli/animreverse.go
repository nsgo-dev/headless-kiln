package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animclipedit"
	"path/filepath"
	"strings"
)

var animreverseCommand = &command{
	name:    "animreverse",
	args:    "<input.glb>",
	summary: "Reverse animation clips in time or build seamless 2x ping-pong loops in a GLB",
	define:  arevDefine,
}

type arevResult struct {
	result
	*animclipedit.AnimReverseReport
}

func arevDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip     string
		name     string
		pingpong bool
		appendCl bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` (empty processes all clips)")
	fs.StringVar(&name, "name", "", "output clip `name` when targeting a single clip (default preserves name or adds _reverse/_pingpong with -append)")
	fs.BoolVar(&pingpong, "pingpong", false, "append the reversed clip onto the forward clip without duplicating the turnaround keyframe for a 2x seamless loop")
	fs.BoolVar(&appendCl, "append", false, "keep original clips intact and append the reversed or ping-pong clip(s)")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animreverse takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animreverse input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animreverse requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		doc := arevResult{
			result: result{Version: jsonVersion, Command: "animreverse"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animclipedit.ReverseAnimGLB(in, out, animclipedit.AnimReverseOptions{
			Clip:     clip,
			Name:     name,
			PingPong: pingpong,
			Append:   appendCl,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimReverseReport = &rep
		if !asJSON {
			mode := "reverse"
			if rep.PingPong {
				mode = "pingpong"
			}
			fmt.Fprintf(a.stdout, "animreverse: mode=%s append=%t clips=%d total=%d\n",
				mode, rep.Append, rep.ClipsProcessed, rep.TotalAnimations)
			for _, cr := range rep.Clips {
				fmt.Fprintf(a.stdout, "  %s -> %s: %.3fs -> %.3fs (keys=%d->%d channels=%d)\n",
					cr.SourceClip, cr.OutputClip, cr.OriginalDuration, cr.OutputDuration,
					cr.KeyframesBefore, cr.KeyframesAfter, cr.Channels)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
