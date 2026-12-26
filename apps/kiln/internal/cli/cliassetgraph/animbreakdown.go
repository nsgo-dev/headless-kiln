package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animbreakdownCommand = &cliassemble2.Command{
	Name:    "animbreakdown",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Insert a breakdown key between two poses, or push, relax, blend to neighbour or ease keys against the poses around them (Blender's pose sliding tools)",
	Define:  abkdDefine,
}

type abkdResult struct {
	clicore.JSONResult
	*animclipedit.AnimBreakdownReport
}

func abkdDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip     string
		mode     string
		factor   float64
		at       float64
		from     float64
		to       float64
		joints   string
		channels string
		out      string
		asJSON   bool
	)
	fs.StringVar(&clip, "clip", "", "animation clip `name` or 0-based index to edit (required when the GLB has more than one clip)")
	fs.StringVar(&mode, "mode", animclipedit.AnimBreakdownModeBreakdown, "`mode`: breakdown (insert or replace the key at -time), push, relax, neighbor or ease")
	fs.Float64Var(&factor, "factor", 0.5, "slider `value`: breakdown [0,1] from previous to next key; push [0,1) and relax [0,1], where push undoes relax by the same factor; neighbor and ease [-1,1], negative leans left or eases out")
	fs.Float64Var(&at, "time", 0, "edit the key at this time in `seconds` (excludes -from/-to; required by breakdown)")
	fs.Float64Var(&from, "from", 0, "first `seconds` of the key range to edit, inclusive (with -to)")
	fs.Float64Var(&to, "to", 0, "last `seconds` of the key range to edit, inclusive (with -from)")
	fs.StringVar(&joints, "joints", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the nodes to edit (all nodes when omitted)")
	fs.StringVar(&channels, "channels", "all", "comma-separated `paths` to edit: translation, rotation, scale, weights, or all")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animbreakdown takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animbreakdown", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animbreakdown requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		m := strings.ToLower(strings.TrimSpace(mode))
		if err := animclipedit.ValidateAnimBreakdownFactor(m, factor); err != nil {
			return clicore.Usagef("-mode/-factor: %v", err)
		}
		start, end := at, at
		switch {
		case set["time"] && (set["from"] || set["to"]):
			return clicore.Usagef("-time excludes -from and -to")
		case set["from"] != set["to"]:
			return clicore.Usagef("-from and -to must be given together")
		case set["from"]:
			if m == animclipedit.AnimBreakdownModeBreakdown {
				return clicore.Usagef("-mode breakdown inserts one key, so it takes -time, not -from/-to")
			}
			start, end = from, to
		case !set["time"]:
			return clicore.Usagef("animbreakdown requires -time <seconds> or -from <seconds> -to <seconds>")
		}
		if math.IsNaN(start) || math.IsInf(start, 0) || math.IsNaN(end) || math.IsInf(end, 0) {
			return clicore.Usagef("key times must be finite, got %v and %v", start, end)
		}
		if end < start {
			return clicore.Usagef("-from %v must not be after -to %v", start, end)
		}
		if _, err := animclipedit.ParseAnimSmoothChannels(channels); err != nil {
			return clicore.Usagef("-channels: %v", err)
		}
		var jointList []string
		for _, j := range strings.Split(joints, ",") {
			if j = strings.TrimSpace(j); j != "" {
				jointList = append(jointList, j)
			}
		}

		doc := abkdResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animbreakdown"}}
		rep, err := animclipedit.BreakdownAnimGLB(src, out, animclipedit.AnimBreakdownOptions{
			Clip:     clip,
			Mode:     m,
			Factor:   factor,
			Start:    start,
			End:      end,
			Joints:   jointList,
			Channels: channels,
		})
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		rep.Input = in
		doc.AnimBreakdownReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animbreakdown: clip=%s mode=%s factor=%.3g channels=%d keys=%d inserted=%d skipped=%d maxPos=%.6gm maxRot=%.4gdeg\n",
				rep.Clip, rep.Mode, rep.Factor, rep.ChannelsEdited, rep.KeysEdited, rep.KeysInserted, rep.ChannelsSkipped,
				rep.MaxPositionDelta, rep.MaxRotationDegDelta)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
