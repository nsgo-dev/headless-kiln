package animp

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var AnimpropCommand = &clikit.Command{
	Name:    "animprop",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Attach a looping procedural glTF node animation preset onto a static .glb prop",
	Define:  aprpDefine,
}

type aprpResult struct {
	clikit.Result
	*animslice.AnimPropReport
}

func aprpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		propType string
		clip     string
		node     string
		duration float64
		fps      float64
		axis     string
		amp      float64
		turns    int
		replace  bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&propType, "type", string(animslice.DefaultAnimPropType), "prop animation `preset`: spin, bob, spin-bob, pulse, pendulum, or orbit")
	fs.StringVar(&clip, "clip", "", "animation `clip` name (defaults to -type)")
	fs.StringVar(&node, "node", "", "target node `name` or 0-based index (defaults to root scene node(s) or node 0)")
	fs.Float64Var(&duration, "duration", animslice.DefaultAnimPropDuration, "loop duration in `seconds`")
	fs.Float64Var(&fps, "fps", animslice.DefaultAnimPropFPS, "keyframe sampling rate in `samples/sec` (2..120)")
	fs.StringVar(&axis, "axis", animslice.DefaultAnimPropAxis, "rotation `axis` (x, y, or z) for spin, spin-bob, and pendulum")
	fs.Float64Var(&amp, "amp", 0, "preset `amplitude` (meters for bob/spin-bob/orbit, scale delta for pulse, degrees for pendulum; <=0 uses preset default)")
	fs.IntVar(&turns, "turns", animslice.DefaultAnimPropTurns, "full `revolutions` per loop for spin, spin-bob, and orbit")
	fs.BoolVar(&replace, "replace", false, "replace an existing animation with the same clip name instead of appending")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("animprop takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.ModelGLB("animprop", in)
		if err != nil {
			return err
		}
		defer done()
		if out == "" {
			return clikit.Usagef("animprop requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", out)
		}

		parsedType, err := animslice.ParseAnimPropType(propType)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
			return clikit.Usagef("-duration must be finite and > 0, got %v", duration)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < animslice.MinAnimPropFPS || fps > animslice.MaxAnimPropFPS {
			return clikit.Usagef("-fps must be between %.0f and %.0f, got %v", animslice.MinAnimPropFPS, animslice.MaxAnimPropFPS, fps)
		}
		normAxis := strings.ToLower(strings.TrimSpace(axis))
		if normAxis != "x" && normAxis != "y" && normAxis != "z" {
			return clikit.Usagef("-axis must be x, y, or z, got %q", axis)
		}
		if math.IsNaN(amp) || math.IsInf(amp, 0) {
			return clikit.Usagef("-amp must be finite, got %v", amp)
		}
		if turns < 1 {
			return clikit.Usagef("-turns must be >= 1, got %d", turns)
		}

		doc := aprpResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "animprop"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.Result)
		}

		rep, err := animslice.GeneratePropAnimGLB(src, out, animslice.AnimPropOptions{
			Type:      parsedType,
			Clip:      clip,
			Node:      node,
			Duration:  duration,
			FPS:       fps,
			Axis:      normAxis,
			Amplitude: amp,
			Turns:     turns,
			Replace:   replace,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimPropReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animprop: type=%s clip=%q node=%q(#%d) duration=%.3fs fps=%.1f channels=%d keyframes=%d animations=%d\n",
				rep.Type, rep.Clip, rep.NodeName, rep.NodeIndex, rep.Duration, rep.FPS, rep.Channels, rep.Keyframes, rep.TotalAnimations)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
