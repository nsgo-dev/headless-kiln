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
	Summary: "Strip the scale or translation tracks of a .glb's animation clips and collapse constant tracks to two keys; kiln animcopy picks clips and kiln animquatfix makes rotation keys unit length",
	Define:  astrDefineCommand,
}

type astrResult struct {
	clicore.JSONResult
	*animslice.AnimStripReport
}

func astrDefineCommand(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		dropScale        bool
		dropTranslation  bool
		collapseConstant bool
		constantTol      float64
		out              string
		asJSON           bool
	)
	fs.BoolVar(&dropScale, "drop-scale", false, "strip all scale channels")
	fs.BoolVar(&dropTranslation, "drop-translation", false, "strip all translation channels")
	fs.BoolVar(&collapseConstant, "collapse-constant", true, "collapse channels whose keyframes stay within -constant-tol of key 0 to two endpoint keyframes")
	fs.Float64Var(&constantTol, "constant-tol", 1e-5, "per-component tolerance `epsilon` for -collapse-constant")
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
			DropScale:        dropScale,
			DropTranslation:  dropTranslation,
			CollapseConstant: collapseConstant,
			ConstantTol:      constantTol,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimStripReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animstrip: clips=%d channels=%d->%d keys=%d->%d scaleDropped=%d constantCollapsed=%d bytes=%d->%d\n",
				rep.ClipsAfter,
				rep.ChannelsBefore, rep.ChannelsAfter,
				rep.KeysBefore, rep.KeysAfter,
				rep.ScaleChannelsDropped, rep.ConstantChannelsCollapsed,
				rep.BytesBefore, rep.BytesAfter)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
