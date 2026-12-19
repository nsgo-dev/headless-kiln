package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"math"
	"path/filepath"
	"strings"
)

var animtrimCommand = &command{
	name:    "animtrim",
	args:    "<input.glb>",
	summary: "Trim static lead-in/tail dead air or crop animation clips to an exact time range",
	define:  atrmDefine,
}

type atrmResult struct {
	result
	*animimport.AnimTrimReport
}

func atrmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip       string
		auto       bool
		start      float64
		end        float64
		pad        float64
		posEps     float64
		rotEps     float64
		scaleEps   float64
		keepOffset bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` (all clips when omitted)")
	fs.BoolVar(&auto, "auto", false, "automatically trim static lead-in and tail dead air (default true when neither -start nor -end is set)")
	fs.Float64Var(&start, "start", 0, "explicit crop start time in `seconds`")
	fs.Float64Var(&end, "end", -1, "explicit crop end time in `seconds` (negative means clip duration)")
	fs.Float64Var(&pad, "pad", 0, "safety padding in `seconds` kept on each side when auto-trimming")
	fs.Float64Var(&posEps, "pos-eps", 1e-4, "translation deviation threshold in `meters` for auto-trim")
	fs.Float64Var(&rotEps, "rot-eps", 0.1, "rotation deviation threshold in `degrees` for auto-trim")
	fs.Float64Var(&scaleEps, "scale-eps", 1e-4, "scale and morph-weight deviation `threshold` for auto-trim")
	fs.BoolVar(&keepOffset, "keep-offset", false, "preserve original keyframe timestamps instead of rebasing to t=0")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animtrim takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animtrim input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animtrim requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		var autoExplicit, hasStart, hasEnd bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "auto":
				autoExplicit = true
			case "start":
				hasStart = true
			case "end":
				hasEnd = true
			}
		})

		if math.IsNaN(pad) || math.IsInf(pad, 0) || pad < 0 {
			return usagef("-pad must be finite and >= 0, got %v", pad)
		}
		if math.IsNaN(posEps) || math.IsInf(posEps, 0) || posEps < 0 {
			return usagef("-pos-eps must be finite and >= 0, got %v", posEps)
		}
		if math.IsNaN(rotEps) || math.IsInf(rotEps, 0) || rotEps < 0 {
			return usagef("-rot-eps must be finite and >= 0, got %v", rotEps)
		}
		if math.IsNaN(scaleEps) || math.IsInf(scaleEps, 0) || scaleEps < 0 {
			return usagef("-scale-eps must be finite and >= 0, got %v", scaleEps)
		}
		if hasStart && (math.IsNaN(start) || math.IsInf(start, 0) || start < 0) {
			return usagef("-start must be finite and >= 0, got %v", start)
		}
		if hasEnd && (math.IsNaN(end) || math.IsInf(end, 0)) {
			return usagef("-end must be finite, got %v", end)
		}
		if hasStart && hasEnd && end >= 0 && end < start {
			return usagef("-end (%g) must be >= -start (%g)", end, start)
		}

		doc := atrmResult{
			result: result{Version: jsonVersion, Command: "animtrim"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animimport.TrimAnimGLB(in, out, animimport.AnimTrimOptions{
			Clip:         clip,
			Auto:         auto,
			AutoExplicit: autoExplicit,
			Start:        start,
			HasStart:     hasStart,
			End:          end,
			HasEnd:       hasEnd,
			Pad:          pad,
			PosEps:       posEps,
			RotEps:       rotEps,
			ScaleEps:     scaleEps,
			KeepOffset:   keepOffset,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimTrimReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animtrim: clips=%d trimmed=%d auto=%t keepOffset=%t total=%d\n",
				len(rep.Clips), rep.TrimmedCount, rep.Auto, rep.KeepOffset, rep.TotalAnimations)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.stdout, "  %s: %.3fs -> %.3fs [%.3fs..%.3fs] (head=-%.3fs tail=-%.3fs keys=%d->%d)\n",
					c.Clip, c.OriginalDuration, c.NewDuration, c.TrimStart, c.TrimEnd, c.HeadRemoved, c.TailRemoved, c.KeyframesBefore, c.KeyframesAfter)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
