package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"math"
	"path/filepath"
	"strings"
)

var animblendCommand = &command{
	name:    "animblend",
	args:    "<input.glb>",
	summary: "Blend two animation clips via smooth crossfade transition or masked pose-layer mix",
	define:  ablnDefine,
}

type ablnResult struct {
	result
	*animimport.AnimBlendReport
}

func ablnDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr    string
		clipA      string
		clipB      string
		outName    string
		blendSec   float64
		weight     float64
		maskPrefix string
		fps        float64
		replace    bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&modeStr, "mode", string(animimport.AnimBlendCrossfade), "blend `mode`: crossfade or mix")
	fs.StringVar(&clipA, "clip-a", "", "first animation clip `name` (defaults to animation 0)")
	fs.StringVar(&clipB, "clip-b", "", "second animation clip `name` (defaults to animation 1)")
	fs.StringVar(&outName, "name", "", "output clip `name` (defaults to <clipA>_to_<clipB> for crossfade or <clipA>_mix_<clipB> for mix)")
	fs.Float64Var(&blendSec, "blend-sec", 0.3, "crossfade overlap duration in `seconds` (crossfade mode)")
	fs.Float64Var(&weight, "weight", 0.5, "clip B blend `weight` in 0..1 (mix mode)")
	fs.StringVar(&maskPrefix, "mask-prefix", "", "comma-separated bone/node name `prefixes` that receive clip B in mix mode (non-matching nodes keep 100% clip A)")
	fs.Float64Var(&fps, "fps", 30.0, "uniform sample `rate` in frames per second for the baked output clip")
	fs.BoolVar(&replace, "replace", false, "replace an existing animation clip with the same output name if present")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animblend takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animblend input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animblend requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		mode, err := animimport.ParseAnimBlendMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if math.IsNaN(blendSec) || math.IsInf(blendSec, 0) || blendSec < 0 {
			return usagef("-blend-sec must be finite and >= 0, got %v", blendSec)
		}
		if math.IsNaN(weight) || math.IsInf(weight, 0) || weight < 0 || weight > 1 {
			return usagef("-weight must be between 0 and 1, got %v", weight)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return usagef("-fps must be finite and > 0, got %v", fps)
		}

		doc := ablnResult{
			result: result{Version: jsonVersion, Command: "animblend"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animimport.BlendAnimGLB(in, out, animimport.AnimBlendOptions{
			Mode:         mode,
			ClipA:        clipA,
			ClipB:        clipB,
			OutName:      outName,
			BlendSec:     blendSec,
			Weight:       weight,
			MaskPrefixes: ablnParseMaskPrefixes(maskPrefix),
			FPS:          fps,
			Replace:      replace,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimBlendReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animblend: mode=%s %q + %q -> %q duration=%.3fs channels=%d keyframes=%d total=%d\n",
				rep.Mode, rep.ClipA, rep.ClipB, rep.OutName, rep.Duration, rep.Channels, rep.Keyframes, rep.TotalAnimations)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func ablnParseMaskPrefixes(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
