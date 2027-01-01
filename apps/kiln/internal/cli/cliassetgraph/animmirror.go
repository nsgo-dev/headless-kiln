package cliassetgraph

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var animmirrorCommand = &cliassemble2.Command{
	Name:    "animmirror",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Mirror a rig's animation clips left to right, swapping left and right bones, morph weights and the sides the clip events name: a walk that leads with the other foot, a right-handed attack from a left-handed one",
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
		replace      bool
		fromRest     bool
		mapFile      string
		fps          int
		out          string
		asJSON       bool
	)
	fs.StringVar(&clipName, "clip", "", "target animation clip `name` or 0-based index to mirror (default all clips)")
	fs.StringVar(&newName, "name", "", "explicit output `name` for the mirrored clip (default keeps source name, or <clip>_mirrored with -append)")
	fs.StringVar(&suffix, "suffix", "", "`suffix` appended to each mirrored clip name, such as _mirrored, when -name is not set")
	fs.BoolVar(&swapLR, "swap-lr", true, "swap channels between matched left/right bone pairs, and the left and right morph weights and event names with them; false reflects each channel on its own bone")
	fs.StringVar(&axis, "axis", "x", "mirror plane normal `axis`: x (YZ plane), y (XZ plane), or z (XY plane)")
	fs.BoolVar(&keepOriginal, "append", false, "keep the original clip(s) beside the mirrored clip(s) instead of replacing them; commands that rewrite clips default to false, ones that add clips to true")
	fs.BoolVar(&replace, "replace", false, "with -append, replace an existing animation clip with the same output name if present")
	fs.BoolVar(&fromRest, "from-rest", false, "turn each bone from its rest pose as its counterpart turns from its own, in model space, instead of taking the counterpart's keys: for a rig whose left and right bones' local axes are not mirror images; samples the clip at -fps")
	fs.StringVar(&mapFile, "map", "auto", "bone map pairing the left and right bones whose names do not: auto, or a boneMap YAML `file` mapping humanoid roles to the rig's bones, which then goes before the names")
	fs.IntVar(&fps, "fps", 30, "with -from-rest, keyframes `N` per second")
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
		if replace && !keepOriginal {
			return clicore.Usagef("-replace needs -append")
		}
		if err := clikit.OnlyWith(fs, fromRest, "-from-rest", "fps"); err != nil {
			return err
		}
		if err := clikit.OnlyWith(fs, swapLR, "-swap-lr", "map"); err != nil {
			return err
		}
		if fromRest && (normAxis != "x" || !swapLR) {
			return clicore.Usagef("-from-rest swaps left and right across the x axis, so it takes no other -axis and no -swap-lr=false")
		}
		if fps < 1 || fps > 240 {
			return clicore.Usagef("-fps must be 1 to 240, got %d", fps)
		}

		doc := animmirrorResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animmirror"},
			Input:      in,
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		bm, d, err := clispatial.LoadBoneMap(mapFile)
		if d != nil {
			doc.Diagnostics = append(doc.Diagnostics, *d)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err != nil {
			return fail(err)
		}
		glb, err := os.ReadFile(src)
		if err != nil {
			return fail(err)
		}
		opts := animslice.AnimMirrorOptions{
			Clip:         clipName,
			Name:         newName,
			Axis:         normAxis,
			KeepOriginal: keepOriginal,
			Replace:      replace,
			Suffix:       suffix,
			KeepSides:    !swapLR,
			PairsFirst:   bm != nil,
		}
		var (
			outGLB []byte
			rep    animslice.AnimMirrorReport
		)
		if fromRest {
			outGLB, rep, err = animclipedit.MirrorClipsFromRest(glb, opts, bm, fps)
		} else {
			if swapLR {
				model, err := modelfile.Load(glb, nil)
				if err != nil {
					return fail(fmt.Errorf("animmirror: load glb: %w", err))
				}
				// A model whose nodes make no rig still mirrors by its names; a bone map it does not fit is an error.
				if opts.Pairs, err = animclipedit.MirrorNodePairs(model, bm); err != nil && bm != nil {
					return fail(err)
				}
			}
			outGLB, rep, err = animslice.MirrorGLBAnimation(glb, opts)
		}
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
			if n := len(rep.RestMismatch); n > 0 {
				fmt.Fprintf(a.Stdout, "  note: %d left and right bones do not mirror each other at rest (%s), so check the pose or run it with -from-rest\n", n, strings.Join(rep.RestMismatch[:min(n, 3)], ", "))
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
