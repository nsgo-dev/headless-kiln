package clipose

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var MorphanimCommand = &cliassemble2.Command{
	Name:    "morphanim",
	Args:    "<input.glb>",
	Summary: "Generate procedural or keyframed glTF morph target weight animations on a .glb",
	Define:  manmDefine,
}

type manmResult struct {
	clicore.JSONResult
	*animrootmotion.MorphAnimReport
}

func manmDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
			return clicore.Usagef("morphanim takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("morphanim input %q must be a .glb file", in)
		}
		if out == "" {
			return clicore.Usagef("morphanim requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		curveType, err := animrootmotion.ParseMorphCurveType(curve)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
			return clicore.Usagef("-duration must be finite and > 0, got %v", duration)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return clicore.Usagef("-fps must be finite and > 0, got %v", fps)
		}
		if math.IsNaN(amp) || math.IsInf(amp, 0) || amp < 0 || amp > 1 {
			return clicore.Usagef("-amp must be in [0, 1], got %v", amp)
		}
		if cycles < 1 {
			return clicore.Usagef("-cycles must be >= 1, got %d", cycles)
		}

		var keys []animrootmotion.MorphKeyframe
		if curveType == animrootmotion.MorphCurveKeys {
			keys, err = animrootmotion.ParseMorphKeyframes(keysSpec)
			if err != nil {
				return clicore.Usagef("-keys: %v", err)
			}
		} else if strings.TrimSpace(keysSpec) != "" {
			return clicore.Usagef("-keys can only be used with -curve keys")
		}

		doc := manmResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "morphanim"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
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
			fmt.Fprintf(a.Stdout, "morphanim: clip=%q target=%q(%d/%d) curve=%s duration=%.3fs keyframes=%d animations=%d\n",
				rep.Clip, rep.TargetName, rep.TargetIndex, rep.TargetCount, rep.Curve, rep.Duration, rep.Keyframes, rep.TotalAnimations)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
