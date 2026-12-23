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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

var animloopCommand = &cliassemble2.Command{
	Name:    "animloop",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Close animation loop seams smoothly across a tail blend window and optionally repeat cycles",
	Define:  defineAnimLoop,
}

type animloopResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Check  bool   `json:"check,omitempty"`
	*animimport.AnimLoopReport
	// Clips holds one report per clip with -all, in place of the single embedded report.
	Clips []animimport.AnimLoopReport `json:"clips,omitempty"`
}

func defineAnimLoop(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName string
		all      bool
		mode     string
		keepRoot bool
		rootNode string
		blendPct float64
		cycles   int
		fps      float64
		check    bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` or 0-based index (default every clip, as -all)")
	fs.BoolVar(&all, "all", false, "close every clip instead of one (excludes -clip; the default without it)")
	fs.StringVar(&mode, "mode", "offset", "seam-closing `mode`: offset spreads the start/end delta over the blend window, tail blends the window toward the start pose, symmetric meets at the midpoint, snap copies the first key to the last")
	fs.Float64Var(&blendPct, "blend-pct", 0.2, "blend window `fraction` of clip duration in [0.05, 0.5]")
	fs.BoolVar(&keepRoot, "keep-root-translation", false, "leave root node translation channels open so root motion keeps its travel")
	fs.StringVar(&rootNode, "root-node", "", "root node `name` for -keep-root-translation (nodes without a parent when omitted)")
	fs.IntVar(&cycles, "cycles", 1, "number of seamless loop `cycles` to emit (>= 1)")
	fs.Float64Var(&fps, "fps", 0, "optional uniform resample `rate` in frames per second (0 keeps original keyframes)")
	fs.BoolVar(&check, "check", false, "audit loop seam error without writing an output .glb")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required unless -check is set")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animloop takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animloop", in)
		if err != nil {
			return err
		}
		defer done()
		if math.IsNaN(blendPct) || math.IsInf(blendPct, 0) || blendPct < 0.05 || blendPct > 0.5 {
			return clicore.Usagef("-blend-pct must be between 0.05 and 0.5, got %v", blendPct)
		}
		if cycles < 1 {
			return clicore.Usagef("-cycles must be >= 1, got %d", cycles)
		}
		switch mode {
		case "offset", "tail", "symmetric", "snap":
		default:
			return clicore.Usagef("-mode must be offset, tail, symmetric or snap, got %q", mode)
		}
		if all && clipName != "" {
			return clicore.Usagef("-all and -clip are mutually exclusive")
		}
		if rootNode != "" && !keepRoot {
			return clicore.Usagef("-root-node needs -keep-root-translation")
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < 0 {
			return clicore.Usagef("-fps must be >= 0, got %v", fps)
		}
		if !check {
			if out == "" {
				return clicore.Usagef("animloop requires -o <output.glb> unless -check is set")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
		} else if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := animloopResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animloop"},
			Input:      in,
			Check:      check,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		glb, err := os.ReadFile(src)
		if err != nil {
			return fail(err)
		}

		if !all && clipName == "" {
			model, err := gltf.Load(glb, nil)
			if err != nil {
				return fail(fmt.Errorf("animloop: load glb: %w", err))
			}
			// Without -clip, a model of several clips closes them all, as -all does.
			all = len(model.Animations) > 1
		}

		outGLB, reps, err := animimport.CloseAnimLoops(glb, animimport.AnimLoopOptions{
			Clip:                clipName,
			All:                 all,
			Mode:                mode,
			BlendPct:            blendPct,
			Cycles:              cycles,
			FPS:                 fps,
			Check:               check,
			KeepRootTranslation: keepRoot,
			RootNode:            rootNode,
		})
		if err != nil {
			return fail(err)
		}

		if !check {
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				return fail(err)
			}
			doc.Output = out
		}
		if all {
			doc.Clips = reps
		} else {
			doc.AnimLoopReport = &reps[0]
		}

		if !asJSON {
			for _, rep := range reps {
				if check {
					fmt.Fprintf(a.Stdout, "animloop check: clip=%q duration=%.3fs channels=%d posErr=%.6f rotErr=%.3fdeg seamless=%t\n",
						rep.Clip, rep.DurationBefore, rep.ChannelsProcessed,
						rep.MaxPosSeamErrBefore, rep.MaxRotSeamDegBefore, rep.IsSeamlessBefore)
				} else {
					fmt.Fprintf(a.Stdout, "animloop: clip=%q duration=%.3fs->%.3fs cycles=%d blend=%.2f channels=%d posErr=%.6f->%.6f rotErr=%.3f->%.3fdeg\n",
						rep.Clip, rep.DurationBefore, rep.DurationAfter, rep.Cycles, rep.BlendPct, rep.ChannelsProcessed,
						rep.MaxPosSeamErrBefore, rep.MaxPosSeamErrAfter, rep.MaxRotSeamDegBefore, rep.MaxRotSeamDegAfter)
				}
			}
			if !check {
				fmt.Fprintf(a.Stdout, "wrote %s\n", out)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
