package cliassetgraph

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var animmergeCommand = &cliassemble2.Command{
	Name:    "animmerge",
	Args:    "<base" + clikit.ModelArgExts + "> <anim1> [anim2...]",
	Summary: "Combine animation clips from multiple .glb files onto a single base rigged .glb",
	Define:  defineAnimMerge,
}

type animmergeResult struct {
	clicore.JSONResult
	Output string `json:"output,omitempty"`
	*animslice.AnimMergeReport
}

func defineAnimMerge(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		animFlags      clicore.MultiFlag
		keepBaseClips  bool
		renameFromFile bool
		out            string
		asJSON         bool
	)
	fs.Var(&animFlags, "anim", "source animation .glb `file` to merge onto the base skeleton (repeatable; alternative to positional animation arguments)")
	fs.BoolVar(&keepBaseClips, "append", true, "keep the clips already in the base .glb (false replaces them with the merged clips); commands that add clips default to true, ones that rewrite clips to false")
	fs.BoolVar(&renameFromFile, "rename-from-file", false, "name single-clip source files after their filename stem; without it only a clip whose name is generic or already taken changes name: to the stem from a single-clip file, to <stem>_<clip> when its file holds more and its name is taken")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(animFlags) == 0 && len(args) < 2 {
			return clicore.Usagef("animmerge requires a base .glb and at least one animation .glb, got %d argument(s)", len(args))
		}
		if len(args) < 1 {
			return clicore.Usagef("animmerge requires a base .glb file")
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animmerge requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		basePath := args[0]
		baseSrc, done, err := a.KitIO().ModelGLB("animmerge", basePath)
		if err != nil {
			return err
		}
		defer done()

		animPaths := make([]string, 0, len(args)-1+len(animFlags))
		animPaths = append(animPaths, args[1:]...)
		animPaths = append(animPaths, animFlags...)
		animSrcs := make([]string, len(animPaths))
		for i, p := range animPaths {
			src, done, err := a.KitIO().ModelGLB("animmerge", p)
			if err != nil {
				return err
			}
			defer done()
			animSrcs[i] = src
		}

		doc := animmergeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animmerge"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		baseGLB, err := os.ReadFile(baseSrc)
		if err != nil {
			return fail(err)
		}

		sources := make([]animslice.AnimMergeSource, 0, len(animPaths))
		for i, p := range animPaths {
			data, err := os.ReadFile(animSrcs[i])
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
			fmt.Fprintf(a.Stdout, "animmerge: clips=%d (base=%d added=%d) channels=%d mapped, %d skipped\n",
				rep.TotalClips, rep.BaseClipsKept, rep.ClipsAdded, rep.ChannelsMapped, rep.ChannelsSkipped)
			for i, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  [%d] %q duration=%.3fs channels=%d source=%s\n",
					i, c.Name, c.Duration, c.Channels, c.Source)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
