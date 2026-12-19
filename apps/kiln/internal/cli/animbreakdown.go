package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animclipedit"
	"math"
	"path/filepath"
	"strings"
)

var animbreakdownCommand = &command{
	name:    "animbreakdown",
	args:    "<input.glb>",
	summary: "Insert a breakdown key between two poses, or push, relax, blend to neighbour or ease keys against the poses around them (Blender's pose sliding tools)",
	define:  abkdDefine,
}

type abkdResult struct {
	result
	*animclipedit.AnimBreakdownReport
}

func abkdDefine(a *app, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&clip, "clip", "", "animation clip `name` to edit (required when the GLB has more than one clip)")
	fs.StringVar(&mode, "mode", animclipedit.AnimBreakdownModeBreakdown, "`mode`: breakdown (insert or replace the key at -time), push, relax, neighbor or ease")
	fs.Float64Var(&factor, "factor", 0.5, "slider `value`: breakdown [0,1] from previous to next key; push [0,1) and relax [0,1], where push undoes relax by the same factor; neighbor and ease [-1,1], negative leans left or eases out")
	fs.Float64Var(&at, "time", 0, "edit the key at this time in `seconds` (excludes -from/-to; required by breakdown)")
	fs.Float64Var(&from, "from", 0, "first `seconds` of the key range to edit, inclusive (with -to)")
	fs.Float64Var(&to, "to", 0, "last `seconds` of the key range to edit, inclusive (with -from)")
	fs.StringVar(&joints, "joints", "", "comma-separated node `names` to edit (all nodes when omitted)")
	fs.StringVar(&channels, "channels", "all", "comma-separated `paths` to edit: translation, rotation, scale, weights, or all")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animbreakdown takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animbreakdown input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animbreakdown requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		m := strings.ToLower(strings.TrimSpace(mode))
		if err := animclipedit.ValidateAnimBreakdownFactor(m, factor); err != nil {
			return usagef("-mode/-factor: %v", err)
		}
		start, end := at, at
		switch {
		case set["time"] && (set["from"] || set["to"]):
			return usagef("-time excludes -from and -to")
		case set["from"] != set["to"]:
			return usagef("-from and -to must be given together")
		case set["from"]:
			if m == animclipedit.AnimBreakdownModeBreakdown {
				return usagef("-mode breakdown inserts one key, so it takes -time, not -from/-to")
			}
			start, end = from, to
		case !set["time"]:
			return usagef("animbreakdown requires -time <seconds> or -from <seconds> -to <seconds>")
		}
		if math.IsNaN(start) || math.IsInf(start, 0) || math.IsNaN(end) || math.IsInf(end, 0) {
			return usagef("key times must be finite, got %v and %v", start, end)
		}
		if end < start {
			return usagef("-from %v must not be after -to %v", start, end)
		}
		if _, err := animclipedit.ParseAnimSmoothChannels(channels); err != nil {
			return usagef("-channels: %v", err)
		}
		var jointList []string
		for _, j := range strings.Split(joints, ",") {
			if j = strings.TrimSpace(j); j != "" {
				jointList = append(jointList, j)
			}
		}

		doc := abkdResult{result: result{Version: jsonVersion, Command: "animbreakdown"}}
		rep, err := animclipedit.BreakdownAnimGLB(in, out, animclipedit.AnimBreakdownOptions{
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
			return a.finish(asJSON, &doc, &doc.result)
		}
		doc.AnimBreakdownReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animbreakdown: clip=%s mode=%s factor=%.3g channels=%d keys=%d inserted=%d skipped=%d maxPos=%.6gm maxRot=%.4gdeg\n",
				rep.Clip, rep.Mode, rep.Factor, rep.ChannelsEdited, rep.KeysEdited, rep.KeysInserted, rep.ChannelsSkipped,
				rep.MaxPositionDelta, rep.MaxRotationDegDelta)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
