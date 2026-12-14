package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
)

var animrootmotionCommand = &command{
	name:    "animrootmotion",
	args:    "<input.glb>",
	summary: "Extract root-motion translation trajectories and speed metrics from glTF animations and optionally bake clips in-place",
	define:  armtDefine,
}

type armtResult struct {
	result
	*anim.AnimRootMotionReport
}

func armtDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		rootNode  string
		axes      string
		inPlace   bool
		clip      string
		curvePath string
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb), required when -in-place is true")
	fs.StringVar(&rootNode, "root-node", "", "root or hips bone `name` (auto-selects highest-hierarchy animated node with translation when omitted)")
	fs.StringVar(&axes, "axes", "xz", "translation `axes` to extract and lock: xz, xyz, x, or z")
	fs.BoolVar(&inPlace, "in-place", true, "lock extracted root axes to frame 0 in the output .glb while preserving unlocked axes")
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.StringVar(&curvePath, "curve", "", "optional JSON `file` path to write extracted root-motion trajectory samples")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animrootmotion takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animrootmotion input %q must be a .glb file", in)
		}

		axesNorm := strings.ToLower(strings.TrimSpace(axes))
		switch axesNorm {
		case "xz", "xyz", "x", "z":
		default:
			return usagef("-axes must be xz, xyz, x, or z, got %q", axes)
		}

		if inPlace {
			if strings.TrimSpace(out) == "" {
				return usagef("animrootmotion requires -o <output.glb> when -in-place is true")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return usagef("-o %q must end with .glb", out)
			}
		} else if strings.TrimSpace(out) != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		doc := armtResult{
			result: result{Version: jsonVersion, Command: "animrootmotion"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := anim.ExtractAnimRootMotionGLB(in, out, anim.AnimRootMotionOptions{
			RootNode:  rootNode,
			Axes:      axesNorm,
			InPlace:   inPlace,
			Clip:      clip,
			CurvePath: curvePath,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimRootMotionReport = &rep
		if !asJSON {
			armtPrintReport(a, rep)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func armtPrintReport(a *app, rep anim.AnimRootMotionReport) {
	if len(rep.Clips) > 0 {
		tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "CLIP\tROOT_NODE\tDURATION\tKEYS\tDISPLACEMENT\tDISTANCE\tAVG_SPEED")
		for _, c := range rep.Clips {
			name := c.Name
			if strings.TrimSpace(name) == "" {
				name = "(unnamed)"
			}
			fmt.Fprintf(tw, "%s\t%s\t%.3fs\t%d\t(%.3f,%.3f,%.3f)\t%.4fm\t%.4fm/s\n",
				name, c.RootNode, c.Duration, c.Keyframes,
				c.TotalDisplacement[0], c.TotalDisplacement[1], c.TotalDisplacement[2],
				c.Distance, c.AvgSpeed)
		}
		_ = tw.Flush()
	}
	fmt.Fprintf(a.stdout, "animrootmotion: axes=%s inPlace=%t clips=%d\n", rep.Axes, rep.InPlace, rep.ProcessedClips)
	if rep.Output != "" {
		fmt.Fprintf(a.stdout, "wrote %s\n", rep.Output)
	}
	if rep.CurvePath != "" {
		fmt.Fprintf(a.stdout, "wrote %s\n", rep.CurvePath)
	}
}
