package cliassetgraph

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animcopyCommand = &cliassemble2.Command{
	Name:    "animcopy",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Select, reorder, exclude, rename, or clone animation clips in a glTF/GLB library, all within one file; to bring in clips from other files use kiln animmerge, or kiln retarget from another skeleton, and to rename by prefix or rename bones kiln animrename",
	Define:  acpyDefine,
}

type acpyResult struct {
	clicore.JSONResult
	*animslice.AnimCopyReport
}

func acpyDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clips     string
		exclude   string
		clone     string
		sortOut   bool
		dedup     bool
		dropEmpty bool
		out       string
		asJSON    bool
	)
	fs.StringVar(&clips, "clips", "", "comma-separated ordered clips to keep, each a `name`, 0-based index or glob, optionally renaming a name or index via src=dst (e.g. 'idle,walk=loco_walk,run*')")
	fs.StringVar(&exclude, "exclude", "", "comma-separated clips to drop, each a `name`, 0-based index or glob ('*' drops every clip)")
	fs.BoolVar(&dropEmpty, "drop-empty", false, "drop every clip with no channels or no duration")
	fs.StringVar(&clone, "clone", "", "comma-separated `src=dst` pairs to duplicate clips under new names (appended after kept clips)")
	fs.BoolVar(&sortOut, "sort", false, "sort resulting clips alphabetically by output name")
	fs.BoolVar(&dedup, "dedup", true, "disambiguate duplicate output clip names by appending _2, _3, ... (when false, duplicates fail)")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animcopy takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animcopy", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animcopy requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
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
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animcopy"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animslice.CopyAnimGLB(src, out, animslice.AnimCopyOptions{
			Clips:     clipsList,
			Exclude:   excludeList,
			Clone:     cloneList,
			Sort:      sortOut,
			Dedup:     dedup,
			DropEmpty: dropEmpty,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimCopyReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animcopy: clips=%d->%d (cloned=%d dropped=%d sort=%t dedup=%t)\n",
				rep.InputClips, rep.OutputClips, rep.ClonedClips, rep.DroppedClips, rep.Sorted, rep.Dedup)
			for _, c := range rep.Clips {
				tag := ""
				if c.Cloned {
					tag = " [cloned]"
				}
				fmt.Fprintf(a.Stdout, "  %s -> %s: channels=%d duration=%.3fs%s\n",
					c.SourceName, c.OutputName, c.Channels, c.DurationSec, tag)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
