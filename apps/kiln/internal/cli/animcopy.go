package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animslice"
	"path/filepath"
	"strings"
)

var animcopyCommand = &command{
	name:    "animcopy",
	args:    "<input.glb>",
	summary: "Select, reorder, exclude, rename, or clone animation clips in a glTF/GLB library",
	define:  acpyDefine,
}

type acpyResult struct {
	result
	*animslice.AnimCopyReport
}

func acpyDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clips   string
		exclude string
		clone   string
		sortOut bool
		dedup   bool
		out     string
		asJSON  bool
	)
	fs.StringVar(&clips, "clips", "", "comma-separated ordered clip `names` to keep, optionally renaming via src=dst (e.g. 'idle,walk=loco_walk,run')")
	fs.StringVar(&exclude, "exclude", "", "comma-separated clip `names` to drop")
	fs.StringVar(&clone, "clone", "", "comma-separated `src=dst` pairs to duplicate clips under new names (appended after kept clips)")
	fs.BoolVar(&sortOut, "sort", false, "sort resulting clips alphabetically by output name")
	fs.BoolVar(&dedup, "dedup", false, "disambiguate duplicate output clip names by appending _2, _3, ... (when false, duplicates fail)")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animcopy takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animcopy input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animcopy requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		var clipsList, excludeList, cloneList []string
		if strings.TrimSpace(clips) != "" {
			clipsList = []string{clips}
		}
		if strings.TrimSpace(exclude) != "" {
			excludeList = []string{exclude}
		}
		if strings.TrimSpace(clone) != "" {
			cloneList = []string{clone}
		}

		doc := acpyResult{
			result: result{Version: jsonVersion, Command: "animcopy"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animslice.CopyAnimGLB(in, out, animslice.AnimCopyOptions{
			Clips:   clipsList,
			Exclude: excludeList,
			Clone:   cloneList,
			Sort:    sortOut,
			Dedup:   dedup,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimCopyReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animcopy: clips=%d->%d (cloned=%d dropped=%d sort=%t dedup=%t)\n",
				rep.InputClips, rep.OutputClips, rep.ClonedClips, rep.DroppedClips, rep.Sorted, rep.Dedup)
			for _, c := range rep.Clips {
				tag := ""
				if c.Cloned {
					tag = " [cloned]"
				}
				fmt.Fprintf(a.stdout, "  %s -> %s: channels=%d duration=%.3fs%s\n",
					c.SourceName, c.OutputName, c.Channels, c.DurationSec, tag)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
