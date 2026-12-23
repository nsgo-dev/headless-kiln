package cliassetgraph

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

var animtrimCommand = &cliassemble2.Command{
	Name:    "animtrim",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Trim static lead-in/tail dead air or crop animation clips to an exact time range",
	Define:  atrmDefine,
}

type atrmResult struct {
	clicore.JSONResult
	*animimport.AnimTrimReport
}

func atrmDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
		dropOthers bool
		rename     string
		out        string
		asJSON     bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.BoolVar(&dropOthers, "drop-others", false, "drop every other animation clip (needs -clip)")
	fs.StringVar(&rename, "name", "", "new `name` for the trimmed clip (needs -clip when the model has more than one clip)")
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
			return clicore.Usagef("animtrim takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animtrim", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animtrim requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		if dropOthers && strings.TrimSpace(clip) == "" {
			return clicore.Usagef("-drop-others needs -clip")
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
			return clicore.Usagef("-pad must be finite and >= 0, got %v", pad)
		}
		if math.IsNaN(posEps) || math.IsInf(posEps, 0) || posEps < 0 {
			return clicore.Usagef("-pos-eps must be finite and >= 0, got %v", posEps)
		}
		if math.IsNaN(rotEps) || math.IsInf(rotEps, 0) || rotEps < 0 {
			return clicore.Usagef("-rot-eps must be finite and >= 0, got %v", rotEps)
		}
		if math.IsNaN(scaleEps) || math.IsInf(scaleEps, 0) || scaleEps < 0 {
			return clicore.Usagef("-scale-eps must be finite and >= 0, got %v", scaleEps)
		}
		if hasStart && (math.IsNaN(start) || math.IsInf(start, 0) || start < 0) {
			return clicore.Usagef("-start must be finite and >= 0, got %v", start)
		}
		if hasEnd && (math.IsNaN(end) || math.IsInf(end, 0)) {
			return clicore.Usagef("-end must be finite, got %v", end)
		}
		if hasStart && hasEnd && end >= 0 && end < start {
			return clicore.Usagef("-end (%g) must be >= -start (%g)", end, start)
		}

		doc := atrmResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animtrim"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animimport.TrimAnimGLB(src, out, animimport.AnimTrimOptions{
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
			DropOthers:   dropOthers,
			Rename:       rename,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimTrimReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animtrim: clips=%d trimmed=%d auto=%t keepOffset=%t total=%d\n",
				len(rep.Clips), rep.TrimmedCount, rep.Auto, rep.KeepOffset, rep.TotalAnimations)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %s: %.3fs -> %.3fs [%.3fs..%.3fs] (head=-%.3fs tail=-%.3fs keys=%d->%d)\n",
					c.Clip, c.OriginalDuration, c.NewDuration, c.TrimStart, c.TrimEnd, c.HeadRemoved, c.TailRemoved, c.KeyframesBefore, c.KeyframesAfter)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
