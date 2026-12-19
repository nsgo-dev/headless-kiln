package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"math"
	"path/filepath"
	"strings"
)

var animaddCommand = &command{
	name:    "animadd",
	args:    "<input.glb>",
	summary: "Extract an additive animation delta clip or layer one onto a base clip",
	define:  aaddDefine,
}

type aaddResult struct {
	result
	*animimport.AnimAddReport
}

func aaddDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr    string
		baseClip   string
		refClip    string
		refTime    float64
		addClip    string
		outName    string
		weight     float64
		maskPrefix string
		fps        float64
		replace    bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&modeStr, "mode", string(animimport.AnimAddExtract), "additive `mode`: extract or apply")
	fs.StringVar(&baseClip, "base-clip", "", "target clip in extract mode or base locomotion clip `name` in apply mode (defaults to animation 0)")
	fs.StringVar(&refClip, "ref-clip", "", "reference pose clip `name` in extract mode (defaults to -base-clip at -ref-time)")
	fs.Float64Var(&refTime, "ref-time", 0.0, "reference pose sample time in `seconds` within -ref-clip (extract mode)")
	fs.StringVar(&addClip, "add-clip", "", "additive delta clip `name` to layer in apply mode")
	fs.StringVar(&outName, "name", "", "output clip `name` (defaults to <base>_additive or <base>_plus_<add>)")
	fs.Float64Var(&weight, "weight", 1.0, "additive layer `weight` in 0..2 (apply mode)")
	fs.StringVar(&maskPrefix, "mask-prefix", "", "comma-separated bone/node name `prefixes` that receive the additive layer in apply mode")
	fs.Float64Var(&fps, "fps", 30.0, "uniform sample `rate` in frames per second for the baked output clip")
	fs.BoolVar(&replace, "replace", false, "replace an existing animation clip with the same output name if present")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animadd takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animadd input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animadd requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		mode, err := animimport.ParseAnimAddMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if math.IsNaN(refTime) || math.IsInf(refTime, 0) || refTime < 0 {
			return usagef("-ref-time must be finite and >= 0, got %v", refTime)
		}
		if math.IsNaN(weight) || math.IsInf(weight, 0) || weight < 0 || weight > 2 {
			return usagef("-weight must be between 0 and 2, got %v", weight)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return usagef("-fps must be finite and > 0, got %v", fps)
		}

		doc := aaddResult{
			result: result{Version: jsonVersion, Command: "animadd"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animimport.ProcessAnimAddGLB(in, out, animimport.AnimAddOptions{
			Mode:         mode,
			BaseClip:     baseClip,
			RefClip:      refClip,
			RefTime:      refTime,
			AddClip:      addClip,
			OutName:      outName,
			Weight:       weight,
			MaskPrefixes: aaddParseMaskPrefixes(maskPrefix),
			FPS:          fps,
			Replace:      replace,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimAddReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animadd: mode=%s out=%q duration=%.3fs channels=%d keyframes=%d total=%d\n",
				rep.Mode, rep.OutName, rep.Duration, rep.Channels, rep.Keyframes, rep.TotalAnimations)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func aaddParseMaskPrefixes(raw string) []string {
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
