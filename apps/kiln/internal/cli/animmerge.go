package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

var animmergeCommand = &command{
	name:    "animmerge",
	args:    "<base.glb> <anim1.glb> [anim2.glb...]",
	summary: "Combine animation clips from multiple .glb files onto a single base rigged .glb",
	define:  defineAnimMerge,
}

type animmergeResult struct {
	result
	Output string `json:"output,omitempty"`
	*animslice.AnimMergeReport
}

func defineAnimMerge(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		animFlags      multiFlag
		keepBaseClips  bool
		renameFromFile bool
		out            string
		asJSON         bool
	)
	fs.Var(&animFlags, "anim", "source animation .glb `file` to merge onto the base skeleton (repeatable; alternative to positional animation arguments)")
	fs.BoolVar(&keepBaseClips, "keep-base-clips", true, "keep animations already present in the base .glb (false replaces them with merged clips)")
	fs.BoolVar(&renameFromFile, "rename-from-file", false, "name single-clip source files after their filename stem")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(animFlags) == 0 && len(args) < 2 {
			return usagef("animmerge requires a base .glb and at least one animation .glb, got %d argument(s)", len(args))
		}
		if len(args) < 1 {
			return usagef("animmerge requires a base .glb file")
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animmerge requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		basePath := args[0]
		if !strings.EqualFold(filepath.Ext(basePath), ".glb") {
			return usagef("animmerge base input %q must be a .glb file", basePath)
		}

		animPaths := make([]string, 0, len(args)-1+len(animFlags))
		animPaths = append(animPaths, args[1:]...)
		animPaths = append(animPaths, animFlags...)
		for _, p := range animPaths {
			if !strings.EqualFold(filepath.Ext(p), ".glb") {
				return usagef("animmerge animation input %q must be a .glb file", p)
			}
		}

		doc := animmergeResult{
			result: result{Version: jsonVersion, Command: "animmerge"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		baseGLB, err := os.ReadFile(basePath)
		if err != nil {
			return fail(err)
		}

		sources := make([]animslice.AnimMergeSource, 0, len(animPaths))
		for _, p := range animPaths {
			data, err := os.ReadFile(p)
			if err != nil {
				return fail(err)
			}
			sources = append(sources, animslice.AnimMergeSource{
				Name: p,
				GLB:  data,
			})
		}

		outGLB, rep, err := animslice.MergeGLBAnimations(baseGLB, sources, animslice.AnimMergeOptions{
			BaseFile:       basePath,
			KeepBaseClips:  keepBaseClips,
			RenameFromFile: renameFromFile,
		})
		if err != nil {
			return fail(err)
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outGLB); err != nil {
			return fail(err)
		}

		doc.Output = out
		doc.AnimMergeReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animmerge: clips=%d (base=%d added=%d) channels=%d mapped, %d skipped\n",
				rep.TotalClips, rep.BaseClipsKept, rep.ClipsAdded, rep.ChannelsMapped, rep.ChannelsSkipped)
			for i, c := range rep.Clips {
				fmt.Fprintf(a.stdout, "  [%d] %q duration=%.3fs channels=%d source=%s\n",
					i, c.Name, c.Duration, c.Channels, c.Source)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
