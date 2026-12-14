package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshboundsfixCommand = &command{
	name:    "meshboundsfix",
	args:    "<input.glb>",
	summary: "Audit and repair glTF POSITION and animation timestamp accessor min/max bounds with optional frustum-culling padding",
	define:  mbfxDefine,
}

type mbfxResult struct {
	result
	author.MeshBoundsFixReport
}

func mbfxDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		pad       float64
		allAcc    bool
		checkOnly bool
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `path` (required unless -check-only)")
	fs.Float64Var(&pad, "pad", 0, "symmetric world-space padding in `metres` (>= 0) added to POSITION bounds for frustum-culling safety")
	fs.BoolVar(&allAcc, "all", false, "recompute min/max for all numeric accessors, not only POSITION and animation input")
	fs.BoolVar(&checkOnly, "check-only", false, "audit bounds without writing an output file and fail if any bounds are missing or stale")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshboundsfix takes one input GLB file, got %d arguments", len(args))
		}
		if !checkOnly && strings.TrimSpace(outPath) == "" {
			return usagef("-o is required unless -check-only is set")
		}
		if math.IsNaN(pad) || math.IsInf(pad, 0) || pad < 0 {
			return usagef("-pad must be finite and >= 0, got %v", pad)
		}

		opts := author.DefaultMeshBoundsFixOptions()
		opts.Pad = pad
		opts.AllAccessors = allAcc
		opts.CheckOnly = checkOnly

		rep, err := author.FixMeshBoundsGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mbfxResult{
			result:              result{Version: jsonVersion, Command: "meshboundsfix"},
			MeshBoundsFixReport: rep,
		}
		if !rep.Pass {
			doc.Error = fmt.Sprintf("bounds check failed: %d accessor(s) need repair (%d missing, %d stale, max drift %.6g)",
				rep.FixedCount, rep.MissingBefore, rep.StaleBefore, rep.MaxDrift)
		}

		if !asJSON {
			mbfxPrintReport(a, rep, checkOnly)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func mbfxPrintReport(a *app, rep author.MeshBoundsFixReport, checkOnly bool) {
	status := "OK"
	if checkOnly {
		if rep.Pass {
			status = "PASS"
		} else {
			status = "FAIL"
		}
	}
	fmt.Fprintf(a.stdout, "meshboundsfix: %s — %s (inspected=%d/%d, fixed=%d, missing=%d, stale=%d, pad=%.4g, maxDrift=%.6g)\n",
		status, rep.Input, rep.InspectedCount, rep.TotalAccessors, rep.FixedCount, rep.MissingBefore, rep.StaleBefore, rep.Pad, rep.MaxDrift)
	if rep.Output != "" {
		fmt.Fprintf(a.stdout, "  wrote: %s\n", rep.Output)
	}
	if len(rep.Accessors) == 0 {
		return
	}

	tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  ACC\tROLE\tTYPE\tCOUNT\tSTATE\tDRIFT\tAFTER_MIN\tAFTER_MAX")
	for _, acc := range rep.Accessors {
		state := "ok"
		if acc.MissingBefore {
			state = "missing"
		} else if acc.StaleBefore {
			state = "stale"
		}
		if acc.Padded {
			state += "+pad"
		}
		fmt.Fprintf(tw, "  %d\t%s\t%s\t%d\t%s\t%.6g\t%s\t%s\n",
			acc.Index, acc.Role, acc.Type, acc.Count, state, acc.MaxDrift,
			mbfxFmtVec(acc.AfterMin), mbfxFmtVec(acc.AfterMax))
	}
	_ = tw.Flush()
}

func mbfxFmtVec(vals []float64) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = fmt.Sprintf("%.4g", v)
	}
	return "[" + strings.Join(parts, " ") + "]"
}
