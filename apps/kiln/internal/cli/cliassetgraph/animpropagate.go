package cliassetgraph

import (
	"flag"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animpropagateCommand = &cliassemble2.Command{
	Name:    "animpropagate",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Copy the pose of selected joints at one time onto later keys of a clip (Blender's Propagate Pose), or clear keys to the rest pose (Clear Transforms)",
	Define:  apropDefine,
}

type apropResult struct {
	clicore.JSONResult
	*animclipedit.AnimPropagateReport
}

func apropDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&clip, "clip", "", "animation clip `name` or 0-based index to edit (required when the GLB has more than one clip)")
	fs.StringVar(&mode, "mode", animclipedit.AnimPropagateModeHeld, "keys to edit after -time: held (the next key and the keys after it holding its value), next, last, before-end (all but the last), to (up to -to) or keys (the keys at -at)")
	fs.Float64Var(&at, "time", 0, "source pose time in `seconds`; its key is inserted when missing so the pose holds there too (optional only for -rest -mode keys)")
	fs.Float64Var(&to, "to", 0, "mode to: last key time in `seconds`, inclusive")
	fs.StringVar(&keys, "at", "", "mode keys: comma-separated key `times` in seconds, like Blender's selected keyframes or markers")
	fs.BoolVar(&rest, "rest", false, "write the joints' rest transform and default morph weights instead of the pose at -time, on the key at -time and the selected keys")
	fs.StringVar(&joints, "joints", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the nodes to edit (all nodes when omitted)")
	fs.StringVar(&channels, "channels", "all", "comma-separated `paths` to edit: translation, rotation, scale, weights, or all")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animpropagate takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animpropagate", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animpropagate requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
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
			return clicore.Usagef("-mode to and -to <seconds> go together")
		}
		for _, s := range strings.Split(keys, ",") {
			if s = strings.TrimSpace(s); s == "" {
				continue
			}
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return clicore.Usagef("-at: %q is not a time in seconds", s)
			}
			opts.At = append(opts.At, v)
		}
		if err := animclipedit.ValidateAnimPropagateOptions(opts); err != nil {
			return clicore.Usagef("-mode/-time/-to/-at: %v", err)
		}
		if _, err := animclipedit.ParseAnimSmoothChannels(channels); err != nil {
			return clicore.Usagef("-channels: %v", err)
		}
		for _, j := range strings.Split(joints, ",") {
			if j = strings.TrimSpace(j); j != "" {
				opts.Joints = append(opts.Joints, j)
			}
		}

		doc := apropResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animpropagate"}}
		rep, err := animclipedit.PropagatePoseGLB(src, out, opts)
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		rep.Input = in
		doc.AnimPropagateReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animpropagate: clip=%s mode=%s source=%s channels=%d keys=%d inserted=%d skipped=%d maxPos=%.6gm maxRot=%.4gdeg\n",
				rep.Clip, rep.Mode, rep.Source, rep.ChannelsEdited, rep.KeysEdited, rep.KeysInserted, rep.ChannelsSkipped,
				rep.MaxPositionDelta, rep.MaxRotationDegDelta)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
