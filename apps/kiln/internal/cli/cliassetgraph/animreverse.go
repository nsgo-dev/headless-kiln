package cliassetgraph

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animreverseCommand = &cliassemble2.Command{
	Name:    "animreverse",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Reverse animation clips in time or build seamless 2x ping-pong loops in a GLB",
	Define:  arevDefine,
}

type arevResult struct {
	clicore.JSONResult
	*animclipedit.AnimReverseReport
}

func arevDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip     string
		name     string
		pingpong bool
		appendCl bool
		replace  bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (empty processes all clips)")
	fs.StringVar(&name, "name", "", "output clip `name` when targeting a single clip (default preserves name or adds _reverse/_pingpong with -append)")
	fs.BoolVar(&pingpong, "pingpong", false, "append the reversed clip onto the forward clip without duplicating the turnaround keyframe for a 2x seamless loop")
	fs.BoolVar(&appendCl, "append", false, "keep the original clips and append the reversed or ping-pong clip(s) instead of replacing them; commands that rewrite clips default to false, ones that add clips to true")
	fs.BoolVar(&replace, "replace", false, "with -append, replace an existing animation clip with the same output name if present")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animreverse takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animreverse", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animreverse requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		if replace && !appendCl {
			return clicore.Usagef("-replace needs -append")
		}

		doc := arevResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animreverse"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animclipedit.ReverseAnimGLB(src, out, animclipedit.AnimReverseOptions{
			Clip:     clip,
			Name:     name,
			PingPong: pingpong,
			Append:   appendCl,
			Replace:  replace,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimReverseReport = &rep
		if !asJSON {
			mode := "reverse"
			if rep.PingPong {
				mode = "pingpong"
			}
			fmt.Fprintf(a.Stdout, "animreverse: mode=%s append=%t clips=%d total=%d\n",
				mode, rep.Append, rep.ClipsProcessed, rep.TotalAnimations)
			for _, cr := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %s -> %s: %.3fs -> %.3fs (keys=%d->%d channels=%d)\n",
					cr.SourceClip, cr.OutputClip, cr.OriginalDuration, cr.OutputDuration,
					cr.KeyframesBefore, cr.KeyframesAfter, cr.Channels)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
