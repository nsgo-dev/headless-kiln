package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animrootmotion"
	"math"
	"path/filepath"
	"strings"
)

var morphanimCommand = &command{
	name:    "morphanim",
	args:    "<input.glb>",
	summary: "Generate procedural or keyframed glTF morph target weight animations on a .glb",
	define:  manmDefine,
}

type manmResult struct {
	result
	*animrootmotion.MorphAnimReport
}

func manmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip     string
		target   string
		curve    string
		duration float64
		fps      float64
		amp      float64
		cycles   int
		keysSpec string
		replace  bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&clip, "clip", animrootmotion.DefaultMorphAnimClip, "name of the generated animation `clip`")
	fs.StringVar(&target, "target", "", "morph target `name` (from mesh.extras.targetNames) or 0-based index (default target 0)")
	fs.StringVar(&curve, "curve", string(animrootmotion.MorphCurveBreathe), "weight curve `type`: pulse, breathe, blink, talk, ramp, or keys")
	fs.Float64Var(&duration, "duration", animrootmotion.DefaultMorphAnimDuration, "clip duration in `seconds`")
	fs.Float64Var(&fps, "fps", animrootmotion.DefaultMorphAnimFPS, "keyframe sampling rate in `samples/sec`")
	fs.Float64Var(&amp, "amp", animrootmotion.DefaultMorphAnimAmplitude, "peak morph weight `amplitude` (0..1)")
	fs.IntVar(&cycles, "cycles", animrootmotion.DefaultMorphAnimCycles, "number of curve `cycles` over the clip duration")
	fs.StringVar(&keysSpec, "keys", "", "comma-separated `t:w` keyframes for -curve keys (e.g. 0:0,0.5:1,1.0:0)")
	fs.BoolVar(&replace, "replace", false, "replace an existing animation with the same clip name instead of appending")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("morphanim takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("morphanim input %q must be a .glb file", in)
		}
		if out == "" {
			return usagef("morphanim requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		curveType, err := animrootmotion.ParseMorphCurveType(curve)
		if err != nil {
			return usagef("%v", err)
		}
		if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
			return usagef("-duration must be finite and > 0, got %v", duration)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return usagef("-fps must be finite and > 0, got %v", fps)
		}
		if math.IsNaN(amp) || math.IsInf(amp, 0) || amp < 0 || amp > 1 {
			return usagef("-amp must be in [0, 1], got %v", amp)
		}
		if cycles < 1 {
			return usagef("-cycles must be >= 1, got %d", cycles)
		}

		var keys []animrootmotion.MorphKeyframe
		if curveType == animrootmotion.MorphCurveKeys {
			keys, err = animrootmotion.ParseMorphKeyframes(keysSpec)
			if err != nil {
				return usagef("-keys: %v", err)
			}
		} else if strings.TrimSpace(keysSpec) != "" {
			return usagef("-keys can only be used with -curve keys")
		}

		doc := manmResult{
			result: result{Version: jsonVersion, Command: "morphanim"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animrootmotion.GenerateMorphAnimGLB(in, out, animrootmotion.MorphAnimOptions{
			Clip:      clip,
			Target:    target,
			Curve:     curveType,
			Duration:  duration,
			FPS:       fps,
			Amplitude: amp,
			Cycles:    cycles,
			Keys:      keys,
			Replace:   replace,
		})
		if err != nil {
			return fail(err)
		}

		doc.MorphAnimReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "morphanim: clip=%q target=%q(%d/%d) curve=%s duration=%.3fs keyframes=%d animations=%d\n",
				rep.Clip, rep.TargetName, rep.TargetIndex, rep.TargetCount, rep.Curve, rep.Duration, rep.Keyframes, rep.TotalAnimations)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
