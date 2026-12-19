package cliuv

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var PosebakeCommand = &cliassemble2.Command{
	Name:    "posebake",
	Args:    "<input.glb>",
	Summary: "Bake an animated, skinned, or morphed .glb at a target pose time or frame into a static .glb mesh",
	Define:  pbakDefine,
}

type PbakResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animrootmotion.PoseBakeReport
}

func pbakDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip          string
		timeSec       float64
		frame         int
		fps           float64
		ground        bool
		recalcNormals bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&clip, "clip", "", "animation clip `name` to evaluate (default first animation, or bind/rest pose if none)")
	fs.Float64Var(&timeSec, "time", 0, "sample time in `seconds` (>= 0); mutually exclusive with -frame")
	fs.IntVar(&frame, "frame", -1, "0-based frame `index` evaluated at frame/fps (>= 0); mutually exclusive with -time")
	fs.Float64Var(&fps, "fps", 30, "frames per second `rate` used with -frame (> 0)")
	fs.BoolVar(&ground, "ground", false, "translate the baked static mesh vertically so its minimum Y sits at 0")
	fs.BoolVar(&recalcNormals, "recalc-normals", false, "recompute smooth area-weighted vertex normals from baked triangle positions")
	fs.StringVar(&out, "o", "", "output static `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("posebake takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("posebake input %q must be a .glb file", in)
		}
		if out == "" {
			return clicore.Usagef("posebake requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		var timeSet, frameSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "time":
				timeSet = true
			case "frame":
				frameSet = true
			}
		})
		if timeSet && frameSet {
			return clicore.Usagef("-time and -frame are mutually exclusive")
		}
		if math.IsNaN(timeSec) || math.IsInf(timeSec, 0) || timeSec < 0 {
			return clicore.Usagef("-time must be finite and >= 0, got %v", timeSec)
		}
		if frameSet && frame < 0 {
			return clicore.Usagef("-frame must be >= 0, got %d", frame)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return clicore.Usagef("-fps must be finite and > 0, got %v", fps)
		}

		doc := PbakResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "posebake"},
			Input:      in,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		raw, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}

		opts := animrootmotion.DefaultPoseBakeOptions()
		opts.Clip = clip
		opts.Time = timeSec
		if frameSet {
			opts.Frame = frame
		}
		opts.FPS = fps
		opts.Ground = ground
		opts.RecalcNormals = recalcNormals

		outGLB, rep, err := animrootmotion.BakePoseGLB(raw, opts)
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outGLB); err != nil {
			return fail(err)
		}

		doc.Output = out
		doc.PoseBakeReport = &rep
		if !asJSON {
			clipLabel := rep.Clip
			if clipLabel == "" {
				clipLabel = "rest"
			}
			fmt.Fprintf(a.Stdout, "posebake: clip=%q t=%.3fs verts=%d tris=%d prims=%d (skinned=%d morphed=%d)\n",
				clipLabel, rep.SampleTime, rep.VerticesBaked, rep.TrianglesBaked, rep.Primitives, rep.SkinnedPrimitives, rep.MorphedPrimitives)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
