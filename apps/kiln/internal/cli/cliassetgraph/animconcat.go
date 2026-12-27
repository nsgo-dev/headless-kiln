package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animconcatCommand = &cliassemble2.Command{
	Name:    "animconcat",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Join two or more animation clips end to end into one, crossfading each into the next, carrying their events over and a rig's root travel or planted foot across each seam",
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
		match    float64
		mapFile  string
		only     bool
		replace  bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&clipsRaw, "clips", "", "comma-separated ordered `names` or 0-based indices of 2 or more clips to concatenate (repeats allowed), required")
	fs.StringVar(&outName, "name", "montage", "output montage clip `name`")
	fs.Float64Var(&blendSec, "blend-sec", 0.15, "crossfade overlap duration in `seconds` between consecutive clips (0 for hard cut); with a -anchor of a joint or velocity a quarter of the shorter clip when not set")
	fs.Float64Var(&fps, "fps", 30.0, "uniform output sample `rate` in frames per second")
	fs.StringVar(&anchor, "anchor", animslice.ConcatAnchorTravel, "how each clip lines up with the one before it: `travel` starts it where a travelling clip has carried a rig's hips, so a walk joined to a run goes on instead of sliding back, and leaves clips in place and models without a skeleton as they are; none plays every clip where it was authored; for a humanoid rig, hips lines up its hips at the middle of the overlap, left or right holds that planted foot through it, auto finds the support foot, else takes the hips, and velocity blends the hips' velocities")
	fs.Float64Var(&match, "match", 0, "with -anchor hips, left, right, auto or velocity: search up to `seconds` into each next clip for the closest pose and motion and start it there, trimming earlier keys and events")
	fs.StringVar(&mapFile, "map", "auto", "with those anchors, the bone map: auto, or a boneMap YAML `file` mapping humanoid roles to the rig's bones")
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
		joint := slices.Contains(animclipedit.JoinAnchors, anchor)
		if !joint && anchor != animslice.ConcatAnchorTravel && anchor != animslice.ConcatAnchorNone {
			return clicore.Usagef("-anchor must be travel, none, %s, got %q", strings.Join(animclipedit.JoinAnchors, ", "), anchor)
		}
		if err := clikit.OnlyWith(fs, joint, "-anchor "+strings.Join(animclipedit.JoinAnchors, ", "), "match", "map"); err != nil {
			return err
		}
		if math.IsNaN(match) || math.IsInf(match, 0) || match < 0 {
			return clicore.Usagef("-match must be finite and nonnegative, got %v", match)
		}
		if joint && !clicore.FlagSet(fs, "blend-sec") {
			blendSec = 0
		} else if joint && blendSec == 0 {
			return clicore.Usagef("-anchor %s lines the clips up over their overlap, so it needs a -blend-sec above 0", anchor)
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

		opts := animslice.AnimConcatOptions{
			Clips:    clips,
			OutName:  outName,
			BlendSec: blendSec,
			FPS:      fps,
			Anchor:   anchor,
			Only:     only,
			Replace:  replace,
		}
		var rep animslice.AnimConcatReport
		if joint {
			var glb []byte
			bm, d, err := clispatial.LoadBoneMap(mapFile)
			if d != nil {
				doc.Diagnostics = append(doc.Diagnostics, *d)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err == nil {
				glb, err = os.ReadFile(src)
			}
			if err != nil {
				return fail(err)
			}
			if glb, rep, err = animclipedit.JoinClipsGLB(glb, opts, bm, match); err != nil {
				return fail(err)
			}
			if err := writeFileMkdir(out, glb); err != nil {
				return fail(err)
			}
			rep.Output = out
		} else if rep, err = animslice.ConcatAnimGLB(src, out, opts); err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimConcatReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animconcat: out=%q segments=%d duration=%.3fs frames=%d fps=%.2f blend=%.3fs channels=%d total=%d\n",
				rep.OutName, len(rep.Segments), rep.Duration, rep.Frames, rep.FPS, rep.BlendSec, rep.Channels, rep.TotalAnimations)
			for _, seg := range rep.Segments {
				note := ""
				if seg.Anchor != "" {
					note = " anchor=" + seg.Anchor
				}
				if seg.From > 0 {
					note += fmt.Sprintf(" from=%.3fs", seg.From)
				}
				if o := seg.Offset; len(o) == 3 {
					note += fmt.Sprintf(" moved=%.3f,%.3f,%.3f", o[0], o[1], o[2])
				}
				fmt.Fprintf(a.Stdout, "  %s: %.3fs..%.3fs (dur=%.3fs blendIn=%.3fs%s)\n",
					seg.Clip, seg.Start, seg.End, seg.Duration, seg.BlendIn, note)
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
