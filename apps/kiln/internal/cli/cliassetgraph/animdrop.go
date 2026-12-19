package cliassetgraph

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var animdropCommand = &cliassemble2.Command{
	Name:    "animdrop",
	Args:    "<input.glb>",
	Summary: "Remove or filter animation clips in a .glb and compact orphaned binary buffers",
	Define:  adrpDefineCommand,
}

type adrpResult struct {
	clicore.JSONResult
	*animcore.AnimDropReport
}

func adrpDefineCommand(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
			return clicore.Usagef("animdrop takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("animdrop input %q must be a .glb file", in)
		}
		if out == "" {
			return clicore.Usagef("animdrop requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		dropList := adrpSplitList(dropSpec)
		keepList := adrpSplitList(keepSpec)
		if len(dropList) > 0 && len(keepList) > 0 {
			return clicore.Usagef("-drop and -keep are mutually exclusive")
		}
		if dropAll && (len(dropList) > 0 || len(keepList) > 0) {
			return clicore.Usagef("-all cannot be combined with -drop or -keep")
		}
		if !dropAll && !dropEmpty && len(dropList) == 0 && len(keepList) == 0 {
			return clicore.Usagef("animdrop requires one of -drop, -keep, -all, or -drop-empty")
		}

		doc := adrpResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animdrop"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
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
			fmt.Fprintf(a.Stdout, "animdrop: clips=%d->%d dropped=%d removedAccessors=%d bytes=%d->%d saved=%d\n",
				rep.InputClips, rep.OutputClips, rep.DroppedCount, rep.RemovedAccessors,
				rep.InputBytes, rep.OutputBytes, rep.BytesSaved)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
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
