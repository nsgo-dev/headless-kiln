package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animclipedit"
	"path/filepath"
	"strconv"
	"strings"
)

var animpropagateCommand = &command{
	name:    "animpropagate",
	args:    "<input.glb>",
	summary: "Copy the pose of selected joints at one time onto later keys of a clip (Blender's Propagate Pose), or clear keys to the rest pose (Clear Transforms)",
	define:  apropDefine,
}

type apropResult struct {
	result
	*animclipedit.AnimPropagateReport
}

func apropDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip     string
		mode     string
		at       float64
		to       float64
		keys     string
		rest     bool
		joints   string
		channels string
		out      string
		asJSON   bool
	)
	fs.StringVar(&clip, "clip", "", "animation clip `name` to edit (required when the GLB has more than one clip)")
	fs.StringVar(&mode, "mode", animclipedit.AnimPropagateModeHeld, "keys to edit after -time: held (the next key and the keys after it holding its value), next, last, before-end (all but the last), to (up to -to) or keys (the keys at -at)")
	fs.Float64Var(&at, "time", 0, "source pose time in `seconds`; its key is inserted when missing so the pose holds there too (optional only for -rest -mode keys)")
	fs.Float64Var(&to, "to", 0, "mode to: last key time in `seconds`, inclusive")
	fs.StringVar(&keys, "at", "", "mode keys: comma-separated key `times` in seconds, like Blender's selected keyframes or markers")
	fs.BoolVar(&rest, "rest", false, "write the joints' rest transform and default morph weights instead of the pose at -time, on the key at -time and the selected keys")
	fs.StringVar(&joints, "joints", "", "comma-separated node `names` to edit (all nodes when omitted)")
	fs.StringVar(&channels, "channels", "all", "comma-separated `paths` to edit: translation, rotation, scale, weights, or all")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animpropagate takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animpropagate input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animpropagate requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		opts := animclipedit.AnimPropagateOptions{
			Clip:     clip,
			Mode:     strings.ToLower(strings.TrimSpace(mode)),
			Time:     at,
			HasTime:  set["time"],
			To:       to,
			Rest:     rest,
			Channels: channels,
		}
		if set["to"] != (opts.Mode == animclipedit.AnimPropagateModeTo) {
			return usagef("-mode to and -to <seconds> go together")
		}
		for _, s := range strings.Split(keys, ",") {
			if s = strings.TrimSpace(s); s == "" {
				continue
			}
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return usagef("-at: %q is not a time in seconds", s)
			}
			opts.At = append(opts.At, v)
		}
		if err := animclipedit.ValidateAnimPropagateOptions(opts); err != nil {
			return usagef("-mode/-time/-to/-at: %v", err)
		}
		if _, err := animclipedit.ParseAnimSmoothChannels(channels); err != nil {
			return usagef("-channels: %v", err)
		}
		for _, j := range strings.Split(joints, ",") {
			if j = strings.TrimSpace(j); j != "" {
				opts.Joints = append(opts.Joints, j)
			}
		}

		doc := apropResult{result: result{Version: jsonVersion, Command: "animpropagate"}}
		rep, err := animclipedit.PropagatePoseGLB(in, out, opts)
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		doc.AnimPropagateReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animpropagate: clip=%s mode=%s source=%s channels=%d keys=%d inserted=%d skipped=%d maxPos=%.6gm maxRot=%.4gdeg\n",
				rep.Clip, rep.Mode, rep.Source, rep.ChannelsEdited, rep.KeysEdited, rep.KeysInserted, rep.ChannelsSkipped,
				rep.MaxPositionDelta, rep.MaxRotationDegDelta)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
