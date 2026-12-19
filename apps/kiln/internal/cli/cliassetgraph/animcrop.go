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
)

var animcropCommand = &cliassemble2.Command{
	Name:    "animcrop",
	Args:    "<input.glb>",
	Summary: "Trim and extract a [start, end] time-range sub-clip from GLB animations with exact linear/SLERP boundary sampling",
	Define:  acrpDefine,
}

type acrpResult struct {
	clicore.JSONResult
	*animslice.AnimCropReport
}

func acrpDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		start      float64
		end        float64
		clip       string
		rebaseZero bool
		rename     string
		dropOthers bool
		out        string
		asJSON     bool
	)
	fs.Float64Var(&start, "start", 0, "crop window start time in `seconds` (>= 0)")
	fs.Float64Var(&end, "end", -1, "crop window end time in `seconds` (> -start, or -1 for clip end duration)")
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.BoolVar(&rebaseZero, "rebase-zero", true, "subtract -start from cropped timestamps so the sub-clip starts at t=0")
	fs.StringVar(&rename, "rename", "", "new `name` for the cropped clip (valid when targeting a single clip)")
	fs.BoolVar(&dropOthers, "drop-others", false, "drop all other animation clips when -clip is specified")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animcrop takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("animcrop input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animcrop requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if math.IsNaN(start) || math.IsInf(start, 0) || start < 0 {
			return clicore.Usagef("-start must be finite and >= 0, got %v", start)
		}
		if math.IsNaN(end) || math.IsInf(end, 0) {
			return clicore.Usagef("-end must be finite, got %v", end)
		}
		if end < 0 && end != -1 {
			return clicore.Usagef("-end must be > -start or -1 for clip end duration, got %v", end)
		}
		if end >= 0 && end <= start {
			return clicore.Usagef("-end (%g) must be > -start (%g)", end, start)
		}

		doc := acrpResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animcrop"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animslice.CropAnimGLB(in, out, animslice.AnimCropOptions{
			Start:      start,
			End:        end,
			Clip:       clip,
			RebaseZero: rebaseZero,
			Rename:     rename,
			DropOthers: dropOthers,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimCropReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animcrop: clips=%d->%d cropped=%d range=[%g..%g] rebaseZero=%t\n",
				rep.InputClips, rep.OutputClips, rep.CroppedClips, rep.Start, rep.End, rep.RebaseZero)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %s: %.3fs -> %.3fs (keys=%d->%d channels=%d)\n",
					c.Name, c.OrigDuration, c.NewDuration, c.OrigKeyframes, c.NewKeyframes, c.Channels)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
