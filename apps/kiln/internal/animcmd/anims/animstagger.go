package anims

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

var AnimstaggerCommand = &clikit.Command{
	Name:    "animstagger",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Stagger glTF/GLB bone-chain or node animation tracks by incremental delay or cyclic phase shift",
	Define:  astgDefine,
}

type astgResult struct {
	clikit.Result
	*animslice.AnimStaggerReport
}

func astgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		clip     string
		step     float64
		order    string
		reverse  bool
		wrap     string
		mask     string
		channels string
		out      string
		asJSON   bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.Float64Var(&step, "step", 0.05, "time delay increment per depth/order step in `seconds` (positive or negative)")
	fs.StringVar(&order, "order", "hierarchy", "node ordering `mode`: hierarchy, name, or index")
	fs.BoolVar(&reverse, "reverse", false, "reverse the selected node ordering (e.g. tip-to-base wave)")
	fs.StringVar(&wrap, "wrap", "loop", "boundary wrap `mode`: loop (cyclic within duration) or shift (extend duration)")
	fs.StringVar(&mask, "joints", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the target nodes (all nodes when omitted)")
	fs.StringVar(&channels, "channels", "all", "comma-separated `paths` to stagger: translation, rotation, scale, weights, or all")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("animstagger takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.ModelGLB("animstagger", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("animstagger requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", out)
		}
		if math.IsNaN(step) || math.IsInf(step, 0) {
			return clikit.Usagef("-step must be finite, got %v", step)
		}

		ord := strings.ToLower(strings.TrimSpace(order))
		switch ord {
		case "hierarchy", "name", "index":
		default:
			return clikit.Usagef("-order must be hierarchy, name, or index, got %q", order)
		}

		wr := strings.ToLower(strings.TrimSpace(wrap))
		switch wr {
		case "loop", "shift":
		default:
			return clikit.Usagef("-wrap must be loop or shift, got %q", wrap)
		}

		if _, err := animslice.ParseAnimStaggerChannels(channels); err != nil {
			return clikit.Usagef("%v", err)
		}

		doc := astgResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "animstagger"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.Result)
		}

		rep, err := animslice.StaggerAnimGLB(src, out, animslice.AnimStaggerOptions{
			Clip:     clip,
			Step:     step,
			Order:    ord,
			Reverse:  reverse,
			Wrap:     wr,
			Mask:     mask,
			Channels: channels,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimStaggerReport = &rep
		for _, w := range rep.Warnings {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeModelDroppedContent, File: in, Message: w})
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animstagger: order=%s reverse=%v wrap=%s step=%.4gs clips=%d/%d nodes=%d channels=%d maxDelay=%.4gs dur=%.3fs->%.3fs\n",
				rep.Order, rep.Reverse, rep.Wrap, rep.Step,
				rep.ClipsProcessed, rep.TotalAnimations,
				rep.NodesStaggered, rep.ChannelsStaggered,
				rep.MaxDelaySec, rep.OriginalDuration, rep.NewDuration)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
