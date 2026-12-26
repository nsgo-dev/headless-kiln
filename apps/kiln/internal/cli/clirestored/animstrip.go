package clirestored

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

var animstripCommand = &cliassemble2.Command{
	Name:    "animstrip",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Strip animation tracks, filter clips, collapse constant channels, and normalize rotation quaternions in a .glb",
	Define:  astrDefineCommand,
}

type astrResult struct {
	clicore.JSONResult
	*animslice.AnimStripReport
}

func astrDefineCommand(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		keepClips        string
		dropClips        string
		dropScale        bool
		dropTranslation  bool
		collapseConstant bool
		constantTol      float64
		normalizeQuats   bool
		out              string
		asJSON           bool
	)
	fs.StringVar(&keepClips, "keep-clips", "", "comma-separated allowlist of animation clip `names` or 0-based indices to keep; excludes -drop-clips")
	fs.StringVar(&dropClips, "drop-clips", "", "comma-separated blocklist of animation clip `names` or 0-based indices to remove; excludes -keep-clips")
	fs.BoolVar(&dropScale, "drop-scale", false, "strip all scale channels from kept clips")
	fs.BoolVar(&dropTranslation, "drop-translation", false, "strip all translation channels from kept clips")
	fs.BoolVar(&collapseConstant, "collapse-constant", true, "collapse channels whose keyframes stay within -constant-tol of key 0 to two endpoint keyframes")
	fs.Float64Var(&constantTol, "constant-tol", 1e-5, "per-component tolerance `epsilon` for -collapse-constant")
	fs.BoolVar(&normalizeQuats, "normalize-quats", true, "normalize all rotation quaternion keyframes to unit length 1.0")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animstrip takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animstrip", in)
		if err != nil {
			return err
		}
		defer done()
		if out == "" {
			return clicore.Usagef("animstrip requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		keepList := astrSplitClipList(keepClips)
		dropList := astrSplitClipList(dropClips)
		if len(keepList) > 0 && len(dropList) > 0 {
			return clicore.Usagef("-keep-clips and -drop-clips are mutually exclusive")
		}
		if math.IsNaN(constantTol) || math.IsInf(constantTol, 0) || constantTol < 0 {
			return clicore.Usagef("-constant-tol must be finite and >= 0, got %g", constantTol)
		}

		doc := astrResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animstrip"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animslice.StripAnimGLB(src, out, animslice.AnimStripOptions{
			KeepClips:        keepList,
			DropClips:        dropList,
			DropScale:        dropScale,
			DropTranslation:  dropTranslation,
			CollapseConstant: collapseConstant,
			ConstantTol:      constantTol,
			NormalizeQuats:   normalizeQuats,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimStripReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animstrip: clips=%d->%d channels=%d->%d keys=%d->%d scaleDropped=%d constantCollapsed=%d quatsNormalized=%d bytes=%d->%d\n",
				rep.ClipsBefore, rep.ClipsAfter,
				rep.ChannelsBefore, rep.ChannelsAfter,
				rep.KeysBefore, rep.KeysAfter,
				rep.ScaleChannelsDropped, rep.ConstantChannelsCollapsed, rep.QuatsNormalized,
				rep.BytesBefore, rep.BytesAfter)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func astrSplitClipList(spec string) []string {
	var out []string
	for _, part := range strings.Split(spec, ",") {
		if name := strings.TrimSpace(part); name != "" {
			out = append(out, name)
		}
	}
	return out
}
