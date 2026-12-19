package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animslice"
	"math"
	"path/filepath"
	"strings"
)

var animstripCommand = &command{
	name:    "animstrip",
	args:    "<input.glb>",
	summary: "Strip animation tracks, filter clips, collapse constant channels, and normalize rotation quaternions in a .glb",
	define:  astrDefineCommand,
}

type astrResult struct {
	result
	*animslice.AnimStripReport
}

func astrDefineCommand(a *app, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&keepClips, "keep-clips", "", "comma-separated allowlist of animation clip `names` to keep; excludes -drop-clips")
	fs.StringVar(&dropClips, "drop-clips", "", "comma-separated blocklist of animation clip `names` to remove; excludes -keep-clips")
	fs.BoolVar(&dropScale, "drop-scale", false, "strip all scale channels from kept clips")
	fs.BoolVar(&dropTranslation, "drop-translation", false, "strip all translation channels from kept clips")
	fs.BoolVar(&collapseConstant, "collapse-constant", true, "collapse channels whose keyframes stay within -constant-tol of key 0 to two endpoint keyframes")
	fs.Float64Var(&constantTol, "constant-tol", 1e-5, "per-component tolerance `epsilon` for -collapse-constant")
	fs.BoolVar(&normalizeQuats, "normalize-quats", true, "normalize all rotation quaternion keyframes to unit length 1.0")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animstrip takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animstrip input %q must be a .glb file", in)
		}
		if out == "" {
			return usagef("animstrip requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		keepList := astrSplitClipList(keepClips)
		dropList := astrSplitClipList(dropClips)
		if len(keepList) > 0 && len(dropList) > 0 {
			return usagef("-keep-clips and -drop-clips are mutually exclusive")
		}
		if math.IsNaN(constantTol) || math.IsInf(constantTol, 0) || constantTol < 0 {
			return usagef("-constant-tol must be finite and >= 0, got %g", constantTol)
		}

		doc := astrResult{
			result: result{Version: jsonVersion, Command: "animstrip"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animslice.StripAnimGLB(in, out, animslice.AnimStripOptions{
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

		doc.AnimStripReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animstrip: clips=%d->%d channels=%d->%d keys=%d->%d scaleDropped=%d constantCollapsed=%d quatsNormalized=%d bytes=%d->%d\n",
				rep.ClipsBefore, rep.ClipsAfter,
				rep.ChannelsBefore, rep.ChannelsAfter,
				rep.KeysBefore, rep.KeysAfter,
				rep.ScaleChannelsDropped, rep.ConstantChannelsCollapsed, rep.QuatsNormalized,
				rep.BytesBefore, rep.BytesAfter)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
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
