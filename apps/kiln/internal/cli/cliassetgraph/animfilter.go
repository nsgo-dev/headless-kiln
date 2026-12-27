package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animfilterCommand = &cliassemble2.Command{
	Name:    "animfilter",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Filter animation tracks by node mask, hierarchy subtree and property path, strip scale or translation tracks and collapse constant tracks to two keys",
	Define:  afltDefine,
}

type afltResult struct {
	clicore.JSONResult
	*animslice.AnimFilterReport
}

func afltDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
		collapseConstant   bool
		constantTol        float64
		dropOthers         bool
		zeroStart          bool
		stripMeshes        bool
		out                string
		asJSON             bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.BoolVar(&dropOthers, "drop-others", false, "drop every other animation clip (needs -clip)")
	fs.BoolVar(&zeroStart, "zero-start", false, "shift each filtered clip so its earliest keyframe is at t=0")
	fs.BoolVar(&stripMeshes, "strip-meshes", false, "strip meshes, materials, textures and images while keeping nodes, skins and animations")
	fs.StringVar(&name, "name", "", "output clip `name` (single-clip mode; default <clip>_filtered with -append)")
	fs.StringVar(&include, "joints", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the target nodes to keep")
	fs.StringVar(&exclude, "joints-exclude", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the target nodes to remove")
	fs.BoolVar(&includeDescendants, "joints-descendants", false, "keep the descendants of nodes matching -joints too")
	fs.BoolVar(&excludeDescendants, "joints-exclude-descendants", false, "remove the descendants of nodes matching -joints-exclude too")
	fs.StringVar(&pathsStr, "channels", "translation,rotation,scale,weights", "comma-separated `paths` to keep: translation, rotation, scale, weights, or all; rotation,scale,weights strips the translation")
	fs.BoolVar(&appendTo, "append", false, "keep the original clip(s) and append the filtered clip(s) instead of replacing them; commands that rewrite clips default to false, ones that add clips to true")
	fs.BoolVar(&allowEmpty, "allow-empty", false, "allow producing a 0-channel filtered clip")
	fs.BoolVar(&collapseConstant, "collapse-constant", false, "keep only the first and last key of a channel whose keys stay within -constant-tol of the first; kiln animcompress drops keys within an error tolerance everywhere")
	fs.Float64Var(&constantTol, "constant-tol", 1e-5, "per-component tolerance `epsilon` for -collapse-constant")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animfilter takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animfilter", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animfilter requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if dropOthers && strings.TrimSpace(clip) == "" {
			return clicore.Usagef("-drop-others needs -clip")
		}
		if math.IsNaN(constantTol) || math.IsInf(constantTol, 0) || constantTol < 0 {
			return clicore.Usagef("-constant-tol must be finite and >= 0, got %g", constantTol)
		}
		if !collapseConstant && clicore.FlagSet(fs, "constant-tol") {
			return clicore.Usagef("-constant-tol goes with -collapse-constant")
		}

		paths, err := animslice.ParseAnimFilterPaths(pathsStr)
		if err != nil {
			return clicore.Usagef("%v", err)
		}

		var includeList, excludeList []string
		if strings.TrimSpace(include) != "" {
			includeList = []string{include}
		}
		if strings.TrimSpace(exclude) != "" {
			excludeList = []string{exclude}
		}

		doc := afltResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animfilter"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		rep, err := animslice.FilterAnimGLB(src, out, animslice.AnimFilterOptions{
			Clip:               clip,
			Name:               name,
			Include:            includeList,
			Exclude:            excludeList,
			IncludeDescendants: includeDescendants,
			ExcludeDescendants: excludeDescendants,
			Paths:              paths,
			Append:             appendTo,
			AllowEmpty:         allowEmpty,
			CollapseConstant:   collapseConstant,
			ConstantTol:        constantTol,
			DropOthers:         dropOthers,
			ZeroStart:          zeroStart,
			StripMeshes:        stripMeshes,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimFilterReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animfilter: clips=%d/%d channels=%d->%d (removed=%d append=%t)\n",
				rep.ClipsProcessed, rep.TotalAnimations,
				rep.OriginalChannels, rep.KeptChannels, rep.RemovedChannels, rep.Append)
			if collapseConstant {
				fmt.Fprintf(a.Stdout, "  collapsed %d constant channels, keys=%d->%d\n", rep.CollapsedChannels, rep.OriginalKeys, rep.KeptKeys)
			}
			for _, cr := range rep.Clips {
				fmt.Fprintf(a.Stdout, "  %s -> %s: channels=%d->%d (removed=%d nodes=%d)\n",
					cr.SourceClip, cr.OutputClip, cr.OriginalChannels, cr.KeptChannels, cr.RemovedChannels, len(cr.KeptNodes))
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
