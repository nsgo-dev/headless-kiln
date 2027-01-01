package clirestored

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
)

var animsplitCommand = &cliassemble2.Command{
	Name:    "animsplit",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Split a monolithic glTF animation timeline into multiple named clips with exact boundary interpolation",
	Define:  asplDefineCommand,
}

type asplResult struct {
	clicore.JSONResult
	*animimport.AnimSplitReport
}

func asplDefineCommand(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName   string
		rangesSpec string
		framesSpec string
		markerMode string
		markerList string
		fps        float64
		keepSource bool
		zeroStart  bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&clipName, "clip", "", "source animation clip `name` or 0-based index to split (the only clip when omitted; required when the GLB has several)")
	fs.StringVar(&rangesSpec, "ranges", "", "comma-separated `name:start-end` clip ranges in seconds (e.g. idle:0-1.2,walk:1.2-2.0,attack:2.0-2.8); excludes -frames")
	fs.StringVar(&framesSpec, "frames", "", "comma-separated `name:start-end` frame ranges converted using -fps (e.g. idle:0-36,walk:36-60); excludes -ranges")
	fs.StringVar(&markerMode, "markers", "", "split at the source clip's markers (its clip events) by `convention`: start (each marker starts a clip named after it, running to the next marker or the end) or pairs (<name>_start and <name>_end bound clip <name>, gaps skipped); excludes -ranges and -frames")
	fs.StringVar(&markerList, "marker-names", "", "comma-separated marker `names` (start) or clip names (pairs) -markers cuts at, each required; other events move with their clip (default every marker)")
	fs.Float64Var(&fps, "fps", 30, "frame rate in `Hz` used to convert -frames ranges to seconds")
	fs.BoolVar(&keepSource, "append", false, "keep the original clip beside the split clips instead of replacing it; commands that rewrite clips default to false, ones that add clips to true")
	fs.BoolVar(&zeroStart, "zero-start", true, "shift each split clip's timestamps to start at 0.0 seconds")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animsplit takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animsplit", in)
		if err != nil {
			return err
		}
		defer done()
		if out == "" {
			return clicore.Usagef("animsplit requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		hasRanges := strings.TrimSpace(rangesSpec) != ""
		hasFrames := strings.TrimSpace(framesSpec) != ""
		hasMarkers := strings.TrimSpace(markerMode) != ""
		switch {
		case !hasRanges && !hasFrames && !hasMarkers:
			return clicore.Usagef("animsplit requires -ranges, -frames or -markers")
		case hasRanges && hasFrames, hasMarkers && (hasRanges || hasFrames):
			return clicore.Usagef("-ranges, -frames and -markers are mutually exclusive")
		}
		if !hasMarkers && strings.TrimSpace(markerList) != "" {
			return clicore.Usagef("-marker-names needs -markers")
		}

		var ranges []animimport.AnimSplitRange
		doc := asplResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animsplit"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		switch {
		case hasMarkers:
			var names []string
			for n := range strings.SplitSeq(markerList, ",") {
				if n = strings.TrimSpace(n); n != "" {
					names = append(names, n)
				}
			}
			glb, err := os.ReadFile(src)
			if err != nil {
				return fail(err)
			}
			src, err := modelfile.Load(glb, nil)
			if err != nil {
				return fail(fmt.Errorf("load %s: %w", in, err))
			}
			ranges, err = animimport.AnimSplitMarkerRanges(src, clipName, strings.TrimSpace(markerMode), names)
			if err != nil {
				return clicore.Usagef("-markers: %v", err)
			}
		case hasRanges:
			ranges, err = animimport.ParseAnimSplitRanges(rangesSpec)
			if err != nil {
				return clicore.Usagef("-ranges: %v", err)
			}
		default:
			if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
				return clicore.Usagef("-fps must be finite and > 0, got %g", fps)
			}
			ranges, err = animimport.ParseAnimSplitFrames(framesSpec, fps)
			if err != nil {
				return clicore.Usagef("-frames: %v", err)
			}
		}

		rep, err := animimport.SplitAnimGLB(src, out, animimport.AnimSplitOptions{
			SourceClip: clipName,
			Ranges:     ranges,
			KeepSource: keepSource,
			ZeroStart:  zeroStart,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimSplitReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animsplit: source=%q created=%d total=%d\n",
				rep.SourceClip, rep.ClipsCreated, rep.TotalAnimations)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %q [%.3fs..%.3fs] duration=%.3fs channels=%d keyframes=%d\n",
					c.Name, c.Start, c.End, c.Duration, c.Channels, c.Keyframes)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
