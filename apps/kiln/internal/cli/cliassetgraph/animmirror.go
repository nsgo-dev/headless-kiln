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

var animmirrorCommand = &cliassemble2.Command{
	Name:    "animmirror",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Mirror rigged animation clips across a symmetry plane with automatic L/R bone channel swapping",
	Define:  defineAnimMirror,
}

type animmirrorResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animslice.AnimMirrorReport
}

func defineAnimMirror(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName     string
		newName      string
		axis         string
		keepOriginal bool
		suffix       string
		swapLR       bool
		out          string
		asJSON       bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` or 0-based index to mirror (default all clips)")
	fs.StringVar(&newName, "name", "", "explicit output `name` for the mirrored clip (default keeps source name, or <clip>_mirrored with -append)")
	fs.StringVar(&suffix, "suffix", "", "`suffix` appended to each mirrored clip name, such as _mirrored, when -name is not set")
	fs.BoolVar(&swapLR, "swap-lr", true, "swap channels between matched left/right bone pairs; false reflects each channel on its own bone")
	fs.StringVar(&axis, "axis", "x", "mirror plane normal `axis`: x (YZ plane), y (XZ plane), or z (XY plane)")
	fs.BoolVar(&keepOriginal, "append", false, "keep the original clip(s) beside the mirrored clip(s) instead of replacing them; commands that rewrite clips default to false, ones that add clips to true")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animmirror takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animmirror", in)
		if err != nil {
			return err
		}
		defer done()
		if out == "" {
			return clicore.Usagef("animmirror requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		normAxis := strings.ToLower(strings.TrimSpace(axis))
		if normAxis != "x" && normAxis != "y" && normAxis != "z" {
			return clicore.Usagef("-axis must be x, y, or z, got %q", axis)
		}

		doc := animmirrorResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animmirror"},
			Input:      in,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		glb, err := os.ReadFile(src)
		if err != nil {
			return fail(err)
		}

		outGLB, rep, err := animslice.MirrorGLBAnimation(glb, animslice.AnimMirrorOptions{
			Clip:         clipName,
			Name:         newName,
			Axis:         normAxis,
			KeepOriginal: keepOriginal,
			Suffix:       suffix,
			KeepSides:    !swapLR,
		})
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outGLB); err != nil {
			return fail(err)
		}

		doc.Output = out
		doc.AnimMirrorReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animmirror: axis=%s clips=%d pairs=%d center=%d channels=%d\n",
				rep.Axis, rep.ClipsMirrored, rep.BonePairsSwapped, rep.CenterBonesMirrored, rep.ChannelsMirrored)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %q -> %q duration=%.3fs channels=%d\n",
					c.SourceName, c.OutputName, c.Duration, c.Channels)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
