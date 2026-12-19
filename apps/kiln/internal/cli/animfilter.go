package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animslice"
	"path/filepath"
	"strings"
)

var animfilterCommand = &command{
	name:    "animfilter",
	args:    "<input.glb>",
	summary: "Filter animation tracks by node mask, hierarchy subtree, and property path",
	define:  afltDefine,
}

type afltResult struct {
	result
	*animslice.AnimFilterReport
}

func afltDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clip               string
		name               string
		include            string
		exclude            string
		includeDescendants bool
		excludeDescendants bool
		pathsStr           string
		appendTo           bool
		allowEmpty         bool
		out                string
		asJSON             bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` (all clips when omitted)")
	fs.StringVar(&name, "name", "", "output clip `name` (single-clip mode; default <clip>_filtered with -append)")
	fs.StringVar(&include, "include", "", "comma-separated case-insensitive glob `patterns` (*, ?) for target node names to keep")
	fs.StringVar(&exclude, "exclude", "", "comma-separated case-insensitive glob `patterns` (*, ?) for target node names to remove")
	fs.BoolVar(&includeDescendants, "include-descendants", false, "include descendants of nodes matching -include")
	fs.BoolVar(&excludeDescendants, "exclude-descendants", false, "exclude descendants of nodes matching -exclude")
	fs.StringVar(&pathsStr, "paths", "translation,rotation,scale,weights", "comma-separated target `paths` to keep: translation,rotation,scale,weights")
	fs.BoolVar(&appendTo, "append", false, "keep original clip(s) and append filtered clip(s)")
	fs.BoolVar(&allowEmpty, "allow-empty", false, "allow producing a 0-channel filtered clip")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animfilter takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animfilter input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animfilter requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		paths, err := animslice.ParseAnimFilterPaths(pathsStr)
		if err != nil {
			return usagef("%v", err)
		}

		var includeList, excludeList []string
		if strings.TrimSpace(include) != "" {
			includeList = []string{include}
		}
		if strings.TrimSpace(exclude) != "" {
			excludeList = []string{exclude}
		}

		doc := afltResult{
			result: result{Version: jsonVersion, Command: "animfilter"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animslice.FilterAnimGLB(in, out, animslice.AnimFilterOptions{
			Clip:               clip,
			Name:               name,
			Include:            includeList,
			Exclude:            excludeList,
			IncludeDescendants: includeDescendants,
			ExcludeDescendants: excludeDescendants,
			Paths:              paths,
			Append:             appendTo,
			AllowEmpty:         allowEmpty,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimFilterReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animfilter: clips=%d/%d channels=%d->%d (removed=%d append=%t)\n",
				rep.ClipsProcessed, rep.TotalAnimations,
				rep.OriginalChannels, rep.KeptChannels, rep.RemovedChannels, rep.Append)
			for _, cr := range rep.Clips {
				fmt.Fprintf(a.stdout, "  %s -> %s: channels=%d->%d (removed=%d nodes=%d)\n",
					cr.SourceClip, cr.OutputClip, cr.OriginalChannels, cr.KeptChannels, cr.RemovedChannels, len(cr.KeptNodes))
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
