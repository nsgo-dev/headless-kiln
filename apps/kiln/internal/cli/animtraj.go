package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"
)

var animtrajCommand = &command{
	name:    "animtraj",
	args:    "<input.glb>",
	summary: "Extract world-space bone trajectories, velocities, and ground-contact events from an animated .glb",
	define:  atrjDefine,
}

type atrjResult struct {
	result
	*animcore.AnimTrajReport
}

func atrjDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName      string
		fps           float64
		nodesFlag     string
		contactHeight float64
		contactSpeed  float64
		format        string
		out           string
		asJSON        bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` to evaluate (default first animation)")
	fs.Float64Var(&fps, "fps", animcore.DefaultAnimTrajFPS, "sampling `rate` in frames per second (1-240)")
	fs.StringVar(&nodesFlag, "nodes", "", "comma-separated node `names` to track (default all animated or skin joint nodes)")
	fs.Float64Var(&contactHeight, "contact-height", animcore.DefaultAnimTrajContactHeight, "Y `threshold` in meters at or below which a tracked node is considered in ground contact")
	fs.Float64Var(&contactSpeed, "contact-speed", animcore.DefaultAnimTrajContactSpeed, "maximum linear `speed` in m/s for ground-contact detection")
	fs.StringVar(&format, "format", "json", "file export `format` used with -o (json or csv)")
	fs.StringVar(&out, "o", "", "optional output `file` path for trajectory export (.json or .csv)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animtraj takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animtraj input %q must be a .glb file", in)
		}
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < animcore.MinAnimTrajFPS || fps > animcore.MaxAnimTrajFPS {
			return usagef("-fps must be between %g and %g, got %v", animcore.MinAnimTrajFPS, animcore.MaxAnimTrajFPS, fps)
		}
		if math.IsNaN(contactHeight) || math.IsInf(contactHeight, 0) || contactHeight < 0 {
			return usagef("-contact-height must be finite and >= 0, got %v", contactHeight)
		}
		if math.IsNaN(contactSpeed) || math.IsInf(contactSpeed, 0) || contactSpeed < 0 {
			return usagef("-contact-speed must be finite and >= 0, got %v", contactSpeed)
		}
		fmtNorm := strings.ToLower(strings.TrimSpace(format))
		if fmtNorm != "json" && fmtNorm != "csv" {
			return usagef("-format must be json or csv, got %q", format)
		}

		var nodeFilter []string
		if strings.TrimSpace(nodesFlag) != "" {
			for _, part := range strings.Split(nodesFlag, ",") {
				if name := strings.TrimSpace(part); name != "" {
					nodeFilter = append(nodeFilter, name)
				}
			}
		}

		doc := atrjResult{
			result: result{Version: jsonVersion, Command: "animtraj"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animcore.ExtractAnimTrajectoryGLB(in, animcore.AnimTrajOptions{
			Clip:          clipName,
			FPS:           fps,
			Nodes:         nodeFilter,
			ContactHeight: contactHeight,
			ContactSpeed:  contactSpeed,
		})
		if err != nil {
			return fail(err)
		}

		if out != "" {
			rep.Output = out
			var writeErr error
			if fmtNorm == "csv" {
				writeErr = animcore.WriteAnimTrajectoryCSV(out, rep)
			} else {
				writeErr = animcore.WriteAnimTrajectoryJSON(out, rep)
			}
			if writeErr != nil {
				return fail(writeErr)
			}
		}

		doc.AnimTrajReport = &rep
		if !asJSON {
			atrjPrintReport(a, rep)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func atrjPrintReport(a *app, rep animcore.AnimTrajReport) {
	if len(rep.Tracks) > 0 {
		tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "NODE\tDISTANCE\tPEAK_SPEED\tMIN_Y\tMAX_Y\tSAMPLES")
		for _, tr := range rep.Tracks {
			fmt.Fprintf(tw, "%s\t%.4fm\t%.4fm/s\t%.4fm\t%.4fm\t%d\n",
				tr.NodeName, tr.TotalDistance, tr.PeakSpeed, tr.MinY, tr.MaxY, len(tr.Samples))
		}
		_ = tw.Flush()
	}

	if len(rep.ContactEvents) > 0 {
		tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "CONTACT_NODE\tSTART_FRAME\tEND_FRAME\tSTART_TIME\tEND_TIME\tMIN_Y")
		for _, ev := range rep.ContactEvents {
			fmt.Fprintf(tw, "%s\t%d\t%d\t%.3fs\t%.3fs\t%.4fm\n",
				ev.Node, ev.StartFrame, ev.EndFrame, ev.StartTime, ev.EndTime, ev.MinY)
		}
		_ = tw.Flush()
	}

	clipLabel := rep.Clip
	if strings.TrimSpace(clipLabel) == "" {
		clipLabel = "(unnamed)"
	}
	fmt.Fprintf(a.stdout, "animtraj %s: clip=%q duration=%.3fs fps=%.1f frames=%d tracks=%d contacts=%d\n",
		rep.Input, clipLabel, rep.Duration, rep.FPS, rep.FrameCount, rep.TrackCount, len(rep.ContactEvents))
	if rep.Output != "" {
		fmt.Fprintf(a.stdout, "wrote %s\n", rep.Output)
	}
}
