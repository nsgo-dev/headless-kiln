package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
)

var animquatfixCommand = &command{
	name:    "animquatfix",
	args:    "<input.glb>",
	summary: "Repair non-unit or invalid rotation quaternions and fix antipodal sign-flip spins in GLB animations",
	define:  aqfxDefine,
}

type aqfxResult struct {
	result
	*anim.AnimQuatFixReport
}

func aqfxDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := anim.DefaultAnimQuatFixOptions()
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
			return usagef("animquatfix takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animquatfix input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animquatfix requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		opts := anim.AnimQuatFixOptions{
			Clip:              clip,
			Normalize:         normalize,
			EnforceContinuity: continuity,
			CanonicalStart:    canonicalStart,
		}

		doc := aqfxResult{
			result: result{Version: jsonVersion, Command: "animquatfix"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := anim.FixAnimQuatsGLB(in, out, opts)
		if err != nil {
			return fail(err)
		}

		doc.AnimQuatFixReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animquatfix: clips=%d/%d rotChannels=%d quats=%d flipped=%d renormalized=%d repaired=%d\n",
				rep.ProcessedClips, rep.TotalAnimations, rep.RotationChannels, rep.TotalQuaternions,
				rep.FlippedSignCount, rep.RenormalizedCount, rep.RepairedInvalidCount)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
