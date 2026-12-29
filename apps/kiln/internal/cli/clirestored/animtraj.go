package clirestored

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animtrajCommand = &cliassemble2.Command{
	Name:    "animtraj",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Extract world-space bone trajectories, velocities, and ground-contact events from an animated .glb",
	Define:  atrjDefine,
}

type AtrjResult struct {
	clicore.JSONResult
	*animcore.AnimTrajReport
}

func atrjDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` or 0-based index to evaluate (the only clip when omitted; required when the GLB has several)")
	fs.Float64Var(&fps, "fps", animcore.DefaultAnimTrajFPS, "sampling `rate` in frames per second (1-240)")
	fs.StringVar(&nodesFlag, "joints", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the nodes to track (default all animated or skin joint nodes)")
	fs.Float64Var(&contactHeight, "contact-height", animcore.DefaultAnimTrajContactHeight, "`height` in meters at or below which a tracked node is considered in ground contact: above the ground, or for a foot joint, whose ankle stands above it, above its height in the rest pose or its lowest in the clip when that is lower")
	fs.Float64Var(&contactSpeed, "contact-speed", animcore.DefaultAnimTrajContactSpeed, "maximum linear `speed` in m/s for ground-contact detection")
	fs.StringVar(&format, "format", "", "file `format` of -o, json or csv (default the one its extension names, else json)")
	fs.StringVar(&out, "o", "", "also write the trajectories to `file`, as CSV when its name ends with .csv and as JSON when it ends with .json; a -format that says otherwise is refused")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animtraj takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animtraj", in)
		if err != nil {
			return err
		}
		defer done()
		if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < animcore.MinAnimTrajFPS || fps > animcore.MaxAnimTrajFPS {
			return clicore.Usagef("-fps must be between %g and %g, got %v", animcore.MinAnimTrajFPS, animcore.MaxAnimTrajFPS, fps)
		}
		if math.IsNaN(contactHeight) || math.IsInf(contactHeight, 0) || contactHeight < 0 {
			return clicore.Usagef("-contact-height must be finite and >= 0, got %v", contactHeight)
		}
		if math.IsNaN(contactSpeed) || math.IsInf(contactSpeed, 0) || contactSpeed < 0 {
			return clicore.Usagef("-contact-speed must be finite and >= 0, got %v", contactSpeed)
		}
		fmtNorm := strings.ToLower(strings.TrimSpace(format))
		if fmtNorm != "" && fmtNorm != "json" && fmtNorm != "csv" {
			return clicore.Usagef("-format must be json or csv, got %q", format)
		}
		if ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(out)), "."); ext == "json" || ext == "csv" {
			if fmtNorm != "" && fmtNorm != ext {
				return clicore.Usagef("-format %s contradicts -o %s, which names a .%s file; drop -format or rename the file", fmtNorm, out, ext)
			}
			fmtNorm = ext
		}

		var nodeFilter []string
		if strings.TrimSpace(nodesFlag) != "" {
			for _, part := range strings.Split(nodesFlag, ",") {
				if name := strings.TrimSpace(part); name != "" {
					nodeFilter = append(nodeFilter, name)
				}
			}
		}

		doc := AtrjResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animtraj"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animcore.ExtractAnimTrajectoryGLB(src, animcore.AnimTrajOptions{
			Clip:          clipName,
			FPS:           fps,
			Nodes:         nodeFilter,
			ContactHeight: contactHeight,
			ContactSpeed:  contactSpeed,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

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
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func atrjPrintReport(a *cliassemble2.App, rep animcore.AnimTrajReport) {
	if len(rep.Tracks) > 0 {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "NODE\tDISTANCE\tPEAK_SPEED\tMIN_Y\tMAX_Y\tSAMPLES")
		for _, tr := range rep.Tracks {
			fmt.Fprintf(tw, "%s\t%.4fm\t%.4fm/s\t%.4fm\t%.4fm\t%d\n",
				tr.NodeName, tr.TotalDistance, tr.PeakSpeed, tr.MinY, tr.MaxY, len(tr.Samples))
		}
		_ = tw.Flush()
	}

	if len(rep.ContactEvents) > 0 {
		tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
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
	fmt.Fprintf(a.Stdout, "animtraj %s: clip=%q duration=%.3fs fps=%.1f frames=%d tracks=%d contacts=%d\n",
		rep.Input, clipLabel, rep.Duration, rep.FPS, rep.FrameCount, rep.TrackCount, len(rep.ContactEvents))
	if rep.Output != "" {
		fmt.Fprintf(a.Stdout, "wrote %s\n", rep.Output)
	}
}
