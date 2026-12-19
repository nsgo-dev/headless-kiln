package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animslice"
	"math"
	"path/filepath"
	"strings"
)

var animconcatCommand = &command{
	name:    "animconcat",
	args:    "<input.glb>",
	summary: "Chain multiple animation clips into a single montage with smooth crossfade transitions",
	define:  acncDefine,
}

type acncResult struct {
	result
	*animslice.AnimConcatReport
}

func acncDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clipsRaw string
		outName  string
		blendSec float64
		fps      float64
		replace  bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&clipsRaw, "clips", "", "comma-separated ordered `names` of 2 or more clips to concatenate (repeats allowed), required")
	fs.StringVar(&outName, "name", "montage", "output montage clip `name`")
	fs.Float64Var(&blendSec, "blend-sec", 0.15, "crossfade overlap duration in `seconds` between consecutive clips (0 for hard cut)")
	fs.Float64Var(&fps, "fps", 30.0, "uniform output sample `rate` in frames per second")
	fs.BoolVar(&replace, "replace", false, "replace existing animations with only the generated montage clip")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animconcat takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animconcat input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animconcat requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		clips := acncParseClips(clipsRaw)
		if len(clips) < 2 {
			return usagef("-clips requires at least 2 comma-separated clip names, got %d", len(clips))
		}
		if math.IsNaN(blendSec) || math.IsInf(blendSec, 0) || blendSec < 0 {
			return usagef("-blend-sec must be finite and >= 0, got %v", blendSec)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return usagef("-fps must be finite and > 0, got %v", fps)
		}

		doc := acncResult{
			result: result{Version: jsonVersion, Command: "animconcat"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animslice.ConcatAnimGLB(in, out, animslice.AnimConcatOptions{
			Clips:    clips,
			OutName:  outName,
			BlendSec: blendSec,
			FPS:      fps,
			Replace:  replace,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimConcatReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animconcat: out=%q segments=%d duration=%.3fs frames=%d fps=%.2f blend=%.3fs channels=%d total=%d\n",
				rep.OutName, len(rep.Segments), rep.Duration, rep.Frames, rep.FPS, rep.BlendSec, rep.Channels, rep.TotalAnimations)
			for _, seg := range rep.Segments {
				fmt.Fprintf(a.stdout, "  %s: %.3fs..%.3fs (dur=%.3fs blendIn=%.3fs)\n",
					seg.Clip, seg.Start, seg.End, seg.Duration, seg.BlendIn)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func acncParseClips(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
