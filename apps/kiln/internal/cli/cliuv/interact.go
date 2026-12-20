package cliuv

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/interact"
)

var InteractCommand = &cliassemble2.Command{
	Name:    "interact",
	Args:    "<prop.glb>",
	Summary: "Find where a character sits, leans, grabs and climbs on a prop and write them as socket anchors with JSON and engine sidecars or NSGo Game smart object slots",
	Define:  defineInteract,
}

type InteractResult struct {
	clicore.JSONResult
	*interact.Report
}

func defineInteract(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		height    float64
		engineStr string
		outDir    string
		out       string
		asJSON    bool
	)
	fs.Float64Var(&height, "height", interact.DefaultHeight, "character height in `metres` the anchors are checked against; seat, hip, reach and clearance heights scale with it")
	fs.StringVar(&engineStr, "engine", "", "`engines`, separated by commas, to write <model>.interact.<engine>.json sidecars for in their axes and units: unity, unreal (with a script that adds the anchors as static mesh sockets), godot, or nsgo for an NSGo Game prefab scene <model>.interact.scene.yaml with a smart_object slot per anchor")
	fs.StringVar(&outDir, "out-dir", "", "`directory` for the engine sidecars (default: the output model's directory)")
	fs.StringVar(&out, "o", "", "output `model.glb` (default out/<name>-interact.glb), with <name>.interact.json beside it")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("interact takes one .glb file, got %d arguments", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("interact reads a .glb file, got %q", in)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.5 || height > 5 {
			return clicore.Usagef("-height must be between 0.5 and 5 metres, got %v", height)
		}
		if out == "" {
			out = filepath.Join("out", strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))+"-interact.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		opts := interact.Options{Height: height, OutDir: outDir}
		for e := range strings.SplitSeq(engineStr, ",") {
			e = strings.ToLower(strings.TrimSpace(e))
			if e == "" || slices.Contains(opts.Engines, e) {
				continue
			}
			if !slices.Contains(interact.Engines, e) {
				return clicore.Usagef("-engine must be among %s, got %q", strings.Join(interact.Engines, ", "), e)
			}
			opts.Engines = append(opts.Engines, e)
		}
		if outDir != "" && len(opts.Engines) == 0 {
			return clicore.Usagef("-out-dir needs -engine")
		}
		rep, err := interact.Write(in, out, opts)
		if err != nil {
			return err
		}
		doc := InteractResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "interact"}, Report: &rep}
		if !asJSON {
			tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tKIND\tCLIP\tPOSITION\tFORWARD\tCONTACT")
			for _, an := range rep.Anchors {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", an.Name, an.Kind, an.Clip, fmtVec3(an.Position), fmtVec3(an.Forward), fmtVec3(an.Contact))
			}
			_ = tw.Flush()
			var counts []string
			for _, k := range interact.Kinds {
				if n := rep.Counts[k]; n > 0 {
					counts = append(counts, fmt.Sprintf("%d %s", n, k))
				}
			}
			if len(counts) == 0 {
				counts = []string{"no anchors"}
			}
			fmt.Fprintf(a.Stdout, "interact: %s for a %.2f m character, wrote %s and %d file(s)\n", strings.Join(counts, ", "), rep.Height, rep.Output, len(rep.Written)-1)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
