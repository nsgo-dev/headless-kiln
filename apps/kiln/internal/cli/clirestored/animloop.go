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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var animloopCommand = &cliassemble2.Command{
	Name:    "animloop",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Make animation clips loop: ease each one's end into its start, keep a travelling walk's root motion and planted foot with -mode stride, and optionally repeat the cycle",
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
		blendSec float64
		anchor   string
		mapFile  string
		cycles   int
		fps      float64
		check    bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` or 0-based index (default every clip, as -all)")
	fs.BoolVar(&all, "all", false, "close every clip instead of one (excludes -clip; the default without it)")
	fs.StringVar(&mode, "mode", "offset", "seam-closing `mode`: offset spreads the start/end delta over the blend window, tail blends the window toward the start pose, symmetric meets at the midpoint, snap copies the first key to the last, stride eases a rig's whole pose with the speeds matched across the seam and keeps the root motion of a clip whose hips travel more than a quarter of their height, sampled at -fps (30 when 0)")
	fs.Float64Var(&blendPct, "blend-pct", 0.2, "blend window `fraction` of clip duration in [0.05, 0.5]; -mode stride takes 0.25 when it is not set")
	fs.Float64Var(&blendSec, "blend-sec", 0, "with -mode stride, the blend window in `seconds` in place of -blend-pct")
	fs.StringVar(&anchor, "anchor", "hips", "with -mode stride: hold a planted foot of a travelling clip in place through the seam, `left`, right or auto, which finds the supporting one, adjusting the leg from its preceding swing; hips holds none")
	fs.StringVar(&mapFile, "map", "auto", "with -mode stride, the bone map: auto, or a boneMap YAML `file` mapping humanoid roles to the rig's bones")
	fs.BoolVar(&keepRoot, "keep-root-translation", false, "leave root node translation channels open so root motion keeps its travel, which goes on from cycle to cycle with -cycles; -mode stride does it by itself")
	fs.StringVar(&rootNode, "root-node", "", "root node `name` for -keep-root-translation (nodes without a parent when omitted)")
	fs.IntVar(&cycles, "cycles", 1, "number of seamless loop `cycles` to emit (>= 1)")
	fs.Float64Var(&fps, "fps", 0, "optional uniform resample `rate` in frames per second (0 keeps original keyframes)")
	fs.BoolVar(&check, "check", false, "audit loop seam error without writing an output .glb; to fail a build on it use kiln animstat -require-loop")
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
		case "offset", "tail", "symmetric", "snap", "stride":
		default:
			return clicore.Usagef("-mode must be offset, tail, symmetric, snap or stride, got %q", mode)
		}
		stride := mode == "stride"
		if err := clikit.OnlyWith(fs, stride, "-mode stride", "blend-sec", "anchor", "map"); err != nil {
			return err
		}
		if stride {
			if keepRoot {
				return clicore.Usagef("-mode stride keeps a travelling clip's root motion by itself, so it takes no -keep-root-translation")
			}
			if anchor != "hips" && anchor != "auto" && anchor != "left" && anchor != "right" {
				return clicore.Usagef("-anchor must be hips, auto, left or right, got %q", anchor)
			}
			if clicore.FlagSet(fs, "blend-sec") {
				if clicore.FlagSet(fs, "blend-pct") {
					return clicore.Usagef("-blend-sec takes the place of -blend-pct, so give one of them")
				}
				if !(blendSec > 0) || math.IsInf(blendSec, 0) {
					return clicore.Usagef("-blend-sec must be above 0, got %v", blendSec)
				}
			}
			if !clicore.FlagSet(fs, "blend-pct") {
				blendPct = 0
			}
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
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		bm, d, err := clispatial.LoadBoneMap(mapFile)
		if d != nil {
			doc.Diagnostics = append(doc.Diagnostics, *d)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err != nil {
			return fail(err)
		}
		glb, err := os.ReadFile(src)
		if err != nil {
			return fail(err)
		}

		if !all && clipName == "" {
			model, err := modelfile.Load(glb, nil)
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
			BlendSec:            blendSec,
			Anchor:              anchor,
			Map:                 bm,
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
					if rep.Travel > 0 {
						fmt.Fprintf(a.Stdout, "  keeps %.4g m of travel a cycle", rep.Travel)
						if rep.Anchor != "" && rep.Anchor != "hips" {
							fmt.Fprintf(a.Stdout, " with the %s foot planted through the seam", rep.Anchor)
						}
						fmt.Fprintln(a.Stdout)
					}
				}
			}
			if !check {
				fmt.Fprintf(a.Stdout, "wrote %s\n", out)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
