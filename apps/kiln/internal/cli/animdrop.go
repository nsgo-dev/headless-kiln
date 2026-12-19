package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"path/filepath"
	"strings"
)

var animdropCommand = &command{
	name:    "animdrop",
	args:    "<input.glb>",
	summary: "Remove or filter animation clips in a .glb and compact orphaned binary buffers",
	define:  adrpDefineCommand,
}

type adrpResult struct {
	result
	*animcore.AnimDropReport
}

func adrpDefineCommand(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		dropSpec  string
		keepSpec  string
		dropAll   bool
		dropEmpty bool
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.StringVar(&dropSpec, "drop", "", "comma-separated clip `patterns` (names, 0-based indices, or globs) to remove; excludes -keep and -all")
	fs.StringVar(&keepSpec, "keep", "", "comma-separated clip `patterns` (names, 0-based indices, or globs) to keep; excludes -drop and -all")
	fs.BoolVar(&dropAll, "all", false, "remove every animation clip from the .glb; excludes -drop and -keep")
	fs.BoolVar(&dropEmpty, "drop-empty", false, "remove any animation clip with 0 channels or 0 duration")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animdrop takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animdrop input %q must be a .glb file", in)
		}
		if out == "" {
			return usagef("animdrop requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		dropList := adrpSplitList(dropSpec)
		keepList := adrpSplitList(keepSpec)
		if len(dropList) > 0 && len(keepList) > 0 {
			return usagef("-drop and -keep are mutually exclusive")
		}
		if dropAll && (len(dropList) > 0 || len(keepList) > 0) {
			return usagef("-all cannot be combined with -drop or -keep")
		}
		if !dropAll && !dropEmpty && len(dropList) == 0 && len(keepList) == 0 {
			return usagef("animdrop requires one of -drop, -keep, -all, or -drop-empty")
		}

		doc := adrpResult{
			result: result{Version: jsonVersion, Command: "animdrop"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animcore.DropAnimClipsGLB(in, out, animcore.AnimDropOptions{
			Drop:      dropList,
			Keep:      keepList,
			DropAll:   dropAll,
			DropEmpty: dropEmpty,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimDropReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animdrop: clips=%d->%d dropped=%d removedAccessors=%d bytes=%d->%d saved=%d\n",
				rep.InputClips, rep.OutputClips, rep.DroppedCount, rep.RemovedAccessors,
				rep.InputBytes, rep.OutputBytes, rep.BytesSaved)
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func adrpSplitList(spec string) []string {
	var out []string
	for _, part := range strings.Split(spec, ",") {
		if tok := strings.TrimSpace(part); tok != "" {
			out = append(out, tok)
		}
	}
	return out
}
