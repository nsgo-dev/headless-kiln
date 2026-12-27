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

var animconcatCommand = &cliassemble2.Command{
	Name:    "animconcat",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Chain multiple animation clips into a single montage with smooth crossfade transitions",
	Define:  acncDefine,
}

type acncResult struct {
	clicore.JSONResult
	*animslice.AnimConcatReport
}

func acncDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clipsRaw string
		outName  string
		blendSec float64
		fps      float64
		anchor   string
		only     bool
		replace  bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&clipsRaw, "clips", "", "comma-separated ordered `names` or 0-based indices of 2 or more clips to concatenate (repeats allowed), required")
	fs.StringVar(&outName, "name", "montage", "output montage clip `name`")
	fs.Float64Var(&blendSec, "blend-sec", 0.15, "crossfade overlap duration in `seconds` between consecutive clips (0 for hard cut)")
	fs.Float64Var(&fps, "fps", 30.0, "uniform output sample `rate` in frames per second")
	fs.StringVar(&anchor, "anchor", animslice.ConcatAnchorTravel, "how each clip lines up with the one before it: `travel` starts it where a travelling clip has carried a rig's hips, so a walk joined to a run goes on instead of sliding back, and leaves clips in place and models without a skeleton as they are; none plays every clip where it was authored")
	fs.BoolVar(&only, "only", false, "write only the generated montage clip, dropping the model's other clips")
	fs.BoolVar(&replace, "replace", false, "replace an existing animation clip with the same output name if present")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animconcat takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animconcat", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animconcat requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		clips := acncParseClips(clipsRaw)
		if len(clips) < 2 {
			return clicore.Usagef("-clips requires at least 2 comma-separated clip names, got %d", len(clips))
		}
		if math.IsNaN(blendSec) || math.IsInf(blendSec, 0) || blendSec < 0 {
			return clicore.Usagef("-blend-sec must be finite and >= 0, got %v", blendSec)
		}
		if anchor != animslice.ConcatAnchorTravel && anchor != animslice.ConcatAnchorNone {
			return clicore.Usagef("-anchor must be travel or none, got %q", anchor)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return clicore.Usagef("-fps must be finite and > 0, got %v", fps)
		}

		doc := acncResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animconcat"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animslice.ConcatAnimGLB(src, out, animslice.AnimConcatOptions{
			Clips:    clips,
			OutName:  outName,
			BlendSec: blendSec,
			FPS:      fps,
			Anchor:   anchor,
			Only:     only,
			Replace:  replace,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimConcatReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animconcat: out=%q segments=%d duration=%.3fs frames=%d fps=%.2f blend=%.3fs channels=%d total=%d\n",
				rep.OutName, len(rep.Segments), rep.Duration, rep.Frames, rep.FPS, rep.BlendSec, rep.Channels, rep.TotalAnimations)
			for _, seg := range rep.Segments {
				fmt.Fprintf(a.Stdout, "  %s: %.3fs..%.3fs (dur=%.3fs blendIn=%.3fs)\n",
					seg.Clip, seg.Start, seg.End, seg.Duration, seg.BlendIn)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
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
