package cli

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
)

var animpropCommand = &command{
	name:    "animprop",
	args:    "<input.glb>",
	summary: "Attach a looping procedural glTF node animation preset onto a static .glb prop",
	define:  aprpDefine,
}

type aprpResult struct {
	result
	*anim.AnimPropReport
}

func aprpDefine(a *app, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&propType, "type", string(anim.DefaultAnimPropType), "prop animation `preset`: spin, bob, spin-bob, pulse, pendulum, or orbit")
	fs.StringVar(&clip, "clip", "", "animation `clip` name (defaults to -type)")
	fs.StringVar(&node, "node", "", "target node `name` or 0-based index (defaults to root scene node(s) or node 0)")
	fs.Float64Var(&duration, "duration", anim.DefaultAnimPropDuration, "loop duration in `seconds`")
	fs.Float64Var(&fps, "fps", anim.DefaultAnimPropFPS, "keyframe sampling rate in `samples/sec` (2..120)")
	fs.StringVar(&axis, "axis", anim.DefaultAnimPropAxis, "rotation `axis` (x, y, or z) for spin, spin-bob, and pendulum")
	fs.Float64Var(&amp, "amp", 0, "preset `amplitude` (meters for bob/spin-bob/orbit, scale delta for pulse, degrees for pendulum; <=0 uses preset default)")
	fs.IntVar(&turns, "turns", anim.DefaultAnimPropTurns, "full `revolutions` per loop for spin, spin-bob, and orbit")
	fs.BoolVar(&replace, "replace", false, "replace an existing animation with the same clip name instead of appending")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animprop takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animprop input %q must be a .glb file", in)
		}
		if out == "" {
			return usagef("animprop requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		parsedType, err := anim.ParseAnimPropType(propType)
		if err != nil {
			return usagef("%v", err)
		}
		if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
			return usagef("-duration must be finite and > 0, got %v", duration)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < anim.MinAnimPropFPS || fps > anim.MaxAnimPropFPS {
			return usagef("-fps must be between %.0f and %.0f, got %v", anim.MinAnimPropFPS, anim.MaxAnimPropFPS, fps)
		}
		normAxis := strings.ToLower(strings.TrimSpace(axis))
		if normAxis != "x" && normAxis != "y" && normAxis != "z" {
			return usagef("-axis must be x, y, or z, got %q", axis)
		}
		if math.IsNaN(amp) || math.IsInf(amp, 0) {
			return usagef("-amp must be finite, got %v", amp)
		}
		if turns < 1 {
			return usagef("-turns must be >= 1, got %d", turns)
		}

		doc := aprpResult{
			result: result{Version: jsonVersion, Command: "animprop"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := anim.GeneratePropAnimGLB(in, out, anim.AnimPropOptions{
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

		doc.AnimPropReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animprop: type=%s clip=%q node=%q(#%d) duration=%.3fs fps=%.1f channels=%d keyframes=%d animations=%d\n",
				rep.Type, rep.Clip, rep.NodeName, rep.NodeIndex, rep.Duration, rep.FPS, rep.Channels, rep.Keyframes, rep.TotalAnimations)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
