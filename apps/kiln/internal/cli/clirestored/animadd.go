package clirestored

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animaddCommand = &cliassemble2.Command{
	Name:    "animadd",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Extract an additive animation delta clip or layer one onto a base clip",
	Define:  aaddDefine,
}

type aaddResult struct {
	clicore.JSONResult
	*animimport.AnimAddReport
}

func aaddDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&baseClip, "base-clip", "", "target clip in extract mode or base locomotion clip `name` or 0-based index in apply mode (defaults to animation 0)")
	fs.StringVar(&refClip, "ref-clip", "", "reference pose clip `name` or 0-based index in extract mode (defaults to -base-clip at -ref-time)")
	fs.Float64Var(&refTime, "ref-time", 0.0, "reference pose sample time in `seconds` within -ref-clip (extract mode)")
	fs.StringVar(&addClip, "add-clip", "", "additive delta clip `name` or 0-based index to layer in apply mode")
	fs.StringVar(&outName, "name", "", "output clip `name` (defaults to <base>_additive or <base>_plus_<add>)")
	fs.Float64Var(&weight, "weight", 1.0, "additive layer `weight` in 0..2 (apply mode)")
	fs.StringVar(&maskPrefix, "joints", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the nodes that receive the additive layer in apply mode")
	fs.Float64Var(&fps, "fps", 30.0, "uniform sample `rate` in frames per second for the baked output clip")
	fs.BoolVar(&replace, "replace", false, "replace an existing animation clip with the same output name if present")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animadd takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animadd", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animadd requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		mode, err := animimport.ParseAnimAddMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		if err := clikit.OnlyWith(fs, mode == animimport.AnimAddApply, "-mode apply", "add-clip"); err != nil {
			return err
		}
		if math.IsNaN(refTime) || math.IsInf(refTime, 0) || refTime < 0 {
			return clicore.Usagef("-ref-time must be finite and >= 0, got %v", refTime)
		}
		if math.IsNaN(weight) || math.IsInf(weight, 0) || weight < 0 || weight > 2 {
			return clicore.Usagef("-weight must be between 0 and 2, got %v", weight)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return clicore.Usagef("-fps must be finite and > 0, got %v", fps)
		}

		doc := aaddResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animadd"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animimport.ProcessAnimAddGLB(src, out, animimport.AnimAddOptions{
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
		rep.Input = in

		doc.AnimAddReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animadd: mode=%s out=%q duration=%.3fs channels=%d keyframes=%d total=%d\n",
				rep.Mode, rep.OutName, rep.Duration, rep.Channels, rep.Keyframes, rep.TotalAnimations)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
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
