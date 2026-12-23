package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var animclipCommand = &cliassemble2.Command{
	Name:    "animclip",
	Args:    "<model.glb>",
	Summary: "Inspect, split, trim, retime, reverse, and rename animation clips in a .glb",
	Define:  defineAnimClip,
}

type AnimclipResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animslice.AnimClipReport
}

func defineAnimClip(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		listMode   bool
		clipName   string
		splitSpec  string
		keepSource bool
		startSec   float64
		endSec     float64
		speed      float64
		reverse    bool
		rename     string
		out        string
		asJSON     bool
	)
	fs.BoolVar(&listMode, "list", false, "list animation clips (index, name, duration, channels, keyframes) without writing output")
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` or 0-based index to edit (the only clip when omitted; required when the GLB has several)")
	fs.StringVar(&splitSpec, "split", "", "comma-separated `name:start-end` clip ranges in seconds (e.g. idle:0-1.5,walk:1.5-2.5,attack:2.5-3.4)")
	fs.BoolVar(&keepSource, "append", false, "keep the original clip beside the sliced sub-clips instead of replacing it; commands that rewrite clips default to false, ones that add clips to true")
	fs.Float64Var(&startSec, "start", 0, "trim start time in `seconds`")
	fs.Float64Var(&endSec, "end", 0, "trim end time in `seconds` (default clip end)")
	fs.Float64Var(&speed, "speed", 1.0, "playback speed `multiplier` (> 0; 2.0 halves duration, 0.5 doubles duration)")
	fs.BoolVar(&reverse, "reverse", false, "mirror keyframe timestamps and reverse keyframe order")
	fs.StringVar(&rename, "rename", "", "new `name` for the target animation clip")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required unless -list is set")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animclip takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animclip", in)
		if err != nil {
			return err
		}
		defer done()

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		doc := AnimclipResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animclip"},
			Input:      in,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if listMode {
			glb, err := os.ReadFile(src)
			if err != nil {
				return fail(err)
			}
			rep, err := animslice.ListGLBAnimClips(glb)
			if err != nil {
				return fail(err)
			}
			doc.AnimClipReport = &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "animclip: %d clip(s)\n", rep.OutputClips)
				for _, c := range rep.Clips {
					fmt.Fprintf(a.Stdout, "  [%d] %q duration=%.3fs channels=%d keyframes=%d\n",
						c.Index, c.Name, c.Duration, c.Channels, c.Keyframes)
				}
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if out == "" {
			return clicore.Usagef("animclip requires -o <output.glb> (or pass -list to inspect clips)")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		if math.IsNaN(speed) || math.IsInf(speed, 0) || speed <= 0 {
			return clicore.Usagef("-speed must be finite and > 0, got %g", speed)
		}
		if visited["start"] && (math.IsNaN(startSec) || math.IsInf(startSec, 0) || startSec < 0) {
			return clicore.Usagef("-start must be finite and >= 0, got %g", startSec)
		}
		if visited["end"] && (math.IsNaN(endSec) || math.IsInf(endSec, 0) || endSec <= 0) {
			return clicore.Usagef("-end must be finite and > 0, got %g", endSec)
		}
		if visited["start"] && visited["end"] && endSec <= startSec {
			return clicore.Usagef("-end (%g) must be greater than -start (%g)", endSec, startSec)
		}

		var splits []animslice.AnimSplitSpec
		if strings.TrimSpace(splitSpec) != "" {
			if visited["start"] || visited["end"] {
				return clicore.Usagef("-split cannot be combined with -start or -end")
			}
			if strings.TrimSpace(rename) != "" {
				return clicore.Usagef("-split cannot be combined with -rename")
			}
			var err error
			splits, err = animslice.ParseAnimSplitSpecs(splitSpec)
			if err != nil {
				return clicore.Usagef("-split: %v", err)
			}
		}

		hasOp := len(splits) > 0 || visited["start"] || visited["end"] || visited["speed"] || reverse || strings.TrimSpace(rename) != ""
		if !hasOp {
			return clicore.Usagef("animclip requires at least one operation (-split, -start/-end, -speed, -reverse, -rename) or -list")
		}

		glb, err := os.ReadFile(src)
		if err != nil {
			return fail(err)
		}

		outGLB, rep, err := animslice.ProcessGLBAnimClips(glb, animslice.AnimClipOptions{
			Clip:       clipName,
			Split:      splits,
			KeepSource: keepSource,
			Start:      startSec,
			HasStart:   visited["start"],
			End:        endSec,
			HasEnd:     visited["end"],
			Speed:      speed,
			Reverse:    reverse,
			Rename:     rename,
		})
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outGLB); err != nil {
			return fail(err)
		}

		doc.Output = out
		doc.AnimClipReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animclip: clips=%d->%d\n", rep.InputClips, rep.OutputClips)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  [%d] %q duration=%.3fs channels=%d keyframes=%d\n",
					c.Index, c.Name, c.Duration, c.Channels, c.Keyframes)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
