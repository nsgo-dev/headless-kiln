package cliassetgraph

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var animmirrorxCommand = &cliassemble2.Command{
	Name:    "animmirrorx",
	Args:    "<input.glb>",
	Summary: "Mirror GLB skeletal animations across the X plane with automatic Left/Right bone pairing",
	Define:  amrxDefine,
}

type amrxResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animslice.AnimMirrorXReport
}

func amrxDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		clip   string
		swapLR bool
		rename string
		suffix string
		append bool
		asJSON bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (default all clips)")
	fs.BoolVar(&swapLR, "swap-lr", true, "swap animation channel targets between matched Left/Right bone pairs")
	fs.StringVar(&rename, "rename", "", "new clip `name` when mirroring a single clip")
	fs.StringVar(&suffix, "suffix", "", "optional `suffix` appended to each mirrored clip name (e.g. _mirrored)")
	fs.BoolVar(&append, "append", false, "append mirrored clip(s) alongside the original clip(s) instead of replacing them")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animmirrorx takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("animmirrorx input %q must be a .glb file", in)
		}
		if out == "" {
			return clicore.Usagef("animmirrorx requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := amrxResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animmirrorx"},
			Input:      in,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animslice.MirrorAnimXGLB(in, out, animslice.AnimMirrorXOptions{
			Clip:   clip,
			SwapLR: swapLR,
			Rename: rename,
			Suffix: suffix,
			Append: append,
		})
		if err != nil {
			return fail(err)
		}

		doc.Output = out
		doc.AnimMirrorXReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animmirrorx: clips=%d pairedNodes=%d swapped=%d mirrored=%d append=%t\n",
				rep.ProcessedClips, rep.PairedLRNodes, rep.SwappedChannels, rep.MirroredChannels, rep.Append)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %q -> %q duration=%.3fs channels=%d swapped=%d mirrored=%d\n",
					c.SourceName, c.OutputName, c.Duration, c.Channels, c.SwappedChannels, c.MirroredChannels)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
