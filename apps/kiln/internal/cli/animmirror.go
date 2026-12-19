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

var animmirrorCommand = &command{
	name:    "animmirror",
	args:    "<input.glb>",
	summary: "Mirror rigged animation clips across a symmetry plane with automatic L/R bone channel swapping",
	define:  defineAnimMirror,
}

type animmirrorResult struct {
	result
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animslice.AnimMirrorReport
}

func defineAnimMirror(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clipName     string
		newName      string
		axis         string
		keepOriginal bool
		out          string
		asJSON       bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` to mirror (default all clips)")
	fs.StringVar(&newName, "name", "", "explicit output `name` for the mirrored clip (default keeps source name, or <clip>_mirrored with -keep-original)")
	fs.StringVar(&axis, "axis", "x", "mirror plane normal `axis`: x (YZ plane), y (XZ plane), or z (XY plane)")
	fs.BoolVar(&keepOriginal, "keep-original", false, "keep the original clip(s) alongside the mirrored clip(s) in the output .glb")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animmirror takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animmirror input %q must be a .glb file", in)
		}
		if out == "" {
			return usagef("animmirror requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		normAxis := strings.ToLower(strings.TrimSpace(axis))
		if normAxis != "x" && normAxis != "y" && normAxis != "z" {
			return usagef("-axis must be x, y, or z, got %q", axis)
		}

		doc := animmirrorResult{
			result: result{Version: jsonVersion, Command: "animmirror"},
			Input:  in,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		glb, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}

		outGLB, rep, err := animslice.MirrorGLBAnimation(glb, animslice.AnimMirrorOptions{
			Clip:         clipName,
			Name:         newName,
			Axis:         normAxis,
			KeepOriginal: keepOriginal,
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
			fmt.Fprintf(a.stdout, "animmirror: axis=%s clips=%d pairs=%d center=%d channels=%d\n",
				rep.Axis, rep.ClipsMirrored, rep.BonePairsSwapped, rep.CenterBonesMirrored, rep.ChannelsMirrored)
			for _, c := range rep.Clips {
				fmt.Fprintf(a.stdout, "  %q -> %q duration=%.3fs channels=%d\n",
					c.SourceName, c.OutputName, c.Duration, c.Channels)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
