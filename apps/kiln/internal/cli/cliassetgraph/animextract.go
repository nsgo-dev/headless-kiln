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

var animextractCommand = &cliassemble2.Command{
	Name:    "animextract",
	Args:    "<input.glb>",
	Summary: "Extract a clip or bone/channel subset into a standalone (optionally skeleton-only) GLB",
	Define:  aextDefine,
}

type aextResult struct {
	clicore.JSONResult
	*animslice.AnimExtractReport
}

func aextDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip        string
		mask        string
		invertMask  bool
		channels    string
		stripMeshes bool
		zeroStart   bool
		rename      string
		out         string
		asJSON      bool
	)
	fs.StringVar(&clip, "clip", "", "named animation `clip` to extract (default extracts all clips)")
	fs.StringVar(&mask, "mask", "", "comma-separated case-insensitive `substrings` matching target node names (e.g. 'Spine,Arm,Hand,Head')")
	fs.BoolVar(&invertMask, "invert-mask", false, "exclude nodes matching -mask instead of keeping them")
	fs.StringVar(&channels, "channels", "all", "comma-separated property `paths` to keep: translation, rotation, scale, weights, or all")
	fs.BoolVar(&stripMeshes, "strip-meshes", false, "strip meshes, materials, textures, and images while preserving nodes, skins, and animations")
	fs.BoolVar(&zeroStart, "zero-start", false, "shift extracted clip timestamps so the earliest keyframe starts at t=0.0")
	fs.StringVar(&rename, "rename", "", "new `name` for the extracted clip (valid when extracting a single clip)")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animextract takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("animextract input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animextract requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := aextResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animextract"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animslice.ExtractAnimGLB(in, out, animslice.AnimExtractOptions{
			Clip:        clip,
			Mask:        mask,
			InvertMask:  invertMask,
			Channels:    channels,
			StripMeshes: stripMeshes,
			ZeroStart:   zeroStart,
			Rename:      rename,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimExtractReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animextract: clips=%d->%d channels=%d->%d meshes_stripped=%d bytes=%d->%d duration=%.3fs\n",
				rep.ClipsBefore, rep.ClipsAfter, rep.ChannelsBefore, rep.ChannelsAfter,
				rep.MeshesStripped, rep.InputBytes, rep.OutputBytes, rep.Duration)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
