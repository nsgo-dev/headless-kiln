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

var animloopfixCommand = &cliassemble2.Command{
	Name:    "animloopfix",
	Args:    "<input.glb>",
	Summary: "Close start/end pose seams in glTF/GLB animation clips via tail cross-fade, symmetric midpoint blending, or snapping",
	Define:  alfxDefine,
}

type alfxResult struct {
	clicore.JSONResult
	*animslice.AnimLoopFixReport
}

func alfxDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out                 string
		mode                string
		blend               float64
		clip                string
		keepRootTranslation bool
		rootNode            string
		asJSON              bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.StringVar(&mode, "mode", "tail", "loop-closing `mode`: tail, symmetric, or snap")
	fs.Float64Var(&blend, "blend", 0.15, "blend window `fraction` of clip duration in (0, 0.5]")
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.BoolVar(&keepRootTranslation, "keep-root-translation", false, "skip loop-closing on root node translation channels")
	fs.StringVar(&rootNode, "root-node", "", "root node `name` for -keep-root-translation (auto-detects root nodes when omitted)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animloopfix takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("animloopfix input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animloopfix requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		m := strings.ToLower(strings.TrimSpace(mode))
		switch m {
		case "tail", "symmetric", "snap":
		default:
			return clicore.Usagef("-mode must be tail, symmetric, or snap, got %q", mode)
		}
		if math.IsNaN(blend) || math.IsInf(blend, 0) || blend <= 0 || blend > 0.5 {
			return clicore.Usagef("-blend must be in (0, 0.5], got %v", blend)
		}

		doc := alfxResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animloopfix"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animslice.FixAnimLoopGLB(in, out, animslice.AnimLoopFixOptions{
			Mode:                m,
			BlendFraction:       blend,
			Clip:                clip,
			KeepRootTranslation: keepRootTranslation,
			RootNode:            rootNode,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimLoopFixReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animloopfix: mode=%s blend=%.3g clips=%d\n", rep.Mode, rep.BlendFraction, rep.FixedClips)
			for _, cr := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  clip %q: channels=%d modified=%d seam=%.6g->%.6g\n",
					cr.Name, cr.Channels, cr.ModifiedKeyframes, cr.MaxSeamDeltaBefore, cr.MaxSeamDeltaAfter)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
