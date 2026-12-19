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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var animloopCommand = &cliassemble2.Command{
	Name:    "animloop",
	Args:    "<input.glb>",
	Summary: "Close animation loop seams smoothly across a tail blend window and optionally repeat cycles",
	Define:  defineAnimLoop,
}

type animloopResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Check  bool   `json:"check,omitempty"`
	*animimport.AnimLoopReport
}

func defineAnimLoop(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName string
		blendPct float64
		cycles   int
		fps      float64
		check    bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` (default first clip)")
	fs.Float64Var(&blendPct, "blend-pct", 0.2, "tail blend window `fraction` of clip duration in [0.05, 0.5]")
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
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("animloop input %q must be a .glb file", in)
		}
		if math.IsNaN(blendPct) || math.IsInf(blendPct, 0) || blendPct < 0.05 || blendPct > 0.5 {
			return clicore.Usagef("-blend-pct must be between 0.05 and 0.5, got %v", blendPct)
		}
		if cycles < 1 {
			return clicore.Usagef("-cycles must be >= 1, got %d", cycles)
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

		glb, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}

		outGLB, rep, err := animimport.CloseAnimLoop(glb, animimport.AnimLoopOptions{
			Clip:     clipName,
			BlendPct: blendPct,
			Cycles:   cycles,
			FPS:      fps,
			Check:    check,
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
		doc.AnimLoopReport = &rep

		if !asJSON {
			if check {
				fmt.Fprintf(a.Stdout, "animloop check: clip=%q duration=%.3fs channels=%d posErr=%.6f rotErr=%.3fdeg seamless=%t\n",
					rep.Clip, rep.DurationBefore, rep.ChannelsProcessed,
					rep.MaxPosSeamErrBefore, rep.MaxRotSeamDegBefore, rep.IsSeamlessBefore)
			} else {
				fmt.Fprintf(a.Stdout, "animloop: clip=%q duration=%.3fs->%.3fs cycles=%d blend=%.2f channels=%d posErr=%.6f->%.6f rotErr=%.3f->%.3fdeg\n",
					rep.Clip, rep.DurationBefore, rep.DurationAfter, rep.Cycles, rep.BlendPct, rep.ChannelsProcessed,
					rep.MaxPosSeamErrBefore, rep.MaxPosSeamErrAfter, rep.MaxRotSeamDegBefore, rep.MaxRotSeamDegAfter)
				fmt.Fprintf(a.Stdout, "wrote %s\n", out)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
