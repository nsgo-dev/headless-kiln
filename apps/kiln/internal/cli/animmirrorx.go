package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animslice"
	"path/filepath"
	"strings"
)

var animmirrorxCommand = &command{
	name:    "animmirrorx",
	args:    "<input.glb>",
	summary: "Mirror GLB skeletal animations across the X plane with automatic Left/Right bone pairing",
	define:  amrxDefine,
}

type amrxResult struct {
	result
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animslice.AnimMirrorXReport
}

func amrxDefine(a *app, fs *flag.FlagSet) func(args []string) error {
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
			return usagef("animmirrorx takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animmirrorx input %q must be a .glb file", in)
		}
		if out == "" {
			return usagef("animmirrorx requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		doc := amrxResult{
			result: result{Version: jsonVersion, Command: "animmirrorx"},
			Input:  in,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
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
			fmt.Fprintf(a.stdout, "animmirrorx: clips=%d pairedNodes=%d swapped=%d mirrored=%d append=%t\n",
				rep.ProcessedClips, rep.PairedLRNodes, rep.SwappedChannels, rep.MirroredChannels, rep.Append)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.stdout, "  %q -> %q duration=%.3fs channels=%d swapped=%d mirrored=%d\n",
					c.SourceName, c.OutputName, c.Duration, c.Channels, c.SwappedChannels, c.MirroredChannels)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
