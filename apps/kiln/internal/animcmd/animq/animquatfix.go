package animq

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var AnimquatfixCommand = &clikit.Command{
	Name:    "animquatfix",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Repair non-unit or invalid rotation quaternions and fix antipodal sign-flip spins in GLB animations",
	Define:  aqfxDefine,
}

type aqfxResult struct {
	clikit.Result
	*animslice.AnimQuatFixReport
}

func aqfxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := animslice.DefaultAnimQuatFixOptions()
	var (
		out            string
		clip           string
		normalize      bool
		continuity     bool
		canonicalStart bool
		asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.BoolVar(&normalize, "normalize", defaults.Normalize, "normalize rotation quaternions to unit length and repair zero/NaN quaternions")
	fs.BoolVar(&continuity, "continuity", defaults.EnforceContinuity, "enforce shortest-arc hemisphere continuity across consecutive keyframes")
	fs.BoolVar(&canonicalStart, "canonical-start", defaults.CanonicalStart, "flip the first keyframe when w < 0 before propagating continuity")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("animquatfix takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.ModelGLB("animquatfix", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("animquatfix requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", out)
		}

		opts := animslice.AnimQuatFixOptions{
			Clip:              clip,
			Normalize:         normalize,
			EnforceContinuity: continuity,
			CanonicalStart:    canonicalStart,
		}

		doc := aqfxResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "animquatfix"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.Result)
		}

		rep, err := animslice.FixAnimQuatsGLB(src, out, opts)
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimQuatFixReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animquatfix: clips=%d/%d rotChannels=%d quats=%d flipped=%d renormalized=%d repaired=%d\n",
				rep.ProcessedClips, rep.TotalAnimations, rep.RotationChannels, rep.TotalQuaternions,
				rep.FlippedSignCount, rep.RenormalizedCount, rep.RepairedInvalidCount)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
