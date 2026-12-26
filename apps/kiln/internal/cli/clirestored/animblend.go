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

var animblendCommand = &cliassemble2.Command{
	Name:    "animblend",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Mix two animation clips playing together by a weight, over the whole body or a masked pose layer",
	Define:  ablnDefine,
}

type ablnResult struct {
	clicore.JSONResult
	*animimport.AnimBlendReport
}

func ablnDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clipA      string
		clipB      string
		outName    string
		weight     float64
		maskPrefix string
		fps        float64
		replace    bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&clipA, "clip-a", "", "first animation clip `name` or 0-based index (defaults to animation 0)")
	fs.StringVar(&clipB, "clip-b", "", "second animation clip `name` or 0-based index (defaults to animation 1)")
	fs.StringVar(&outName, "name", "", "output clip `name` (defaults to <clipA>_mix_<clipB>)")
	fs.Float64Var(&weight, "weight", 0, "clip B blend `weight` in 0..1, required: 0.5 is halfway between the clips")
	fs.StringVar(&maskPrefix, "joints", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the nodes that receive clip B (non-matching nodes keep 100% clip A)")
	fs.Float64Var(&fps, "fps", 30.0, "uniform sample `rate` in frames per second for the baked output clip")
	fs.BoolVar(&replace, "replace", false, "replace an existing animation clip with the same output name if present")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animblend takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animblend", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animblend requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		if !clicore.FlagSet(fs, "weight") {
			return clicore.Usagef("animblend needs -weight, how much of clip B to mix into clip A, 0..1; for a crossfade from one clip into the next run kiln animconcat %s -clips <a>,<b> -blend-sec 0.3 -o %s", in, out)
		}
		if math.IsNaN(weight) || math.IsInf(weight, 0) || weight < 0 || weight > 1 {
			return clicore.Usagef("-weight must be between 0 and 1, got %v", weight)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
			return clicore.Usagef("-fps must be finite and > 0, got %v", fps)
		}

		doc := ablnResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animblend"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animimport.BlendAnimGLB(src, out, animimport.AnimBlendOptions{
			ClipA:        clipA,
			ClipB:        clipB,
			OutName:      outName,
			Weight:       weight,
			MaskPrefixes: ablnParseMaskPrefixes(maskPrefix),
			FPS:          fps,
			Replace:      replace,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimBlendReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animblend: %q + %q -> %q duration=%.3fs channels=%d keyframes=%d total=%d\n",
				rep.ClipA, rep.ClipB, rep.OutName, rep.Duration, rep.Channels, rep.Keyframes, rep.TotalAnimations)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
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
