package cliassetgraph

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

var bboneCommand = &cliassemble2.Command{
	Name:    "bbone",
	Args:    "<input.glb>",
	Summary: "Split Blender-style bendy bones (B-Bones) into real segment joints with redistributed weights and retargeted clips",
	Define:  defineBBone,
}

type BboneResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	*scenevertex.BBoneReport
}

func defineBBone(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := scenevertex.DefaultBBoneOptions()
	var (
		bones  string
		out    string
		asJSON bool
	)
	fs.StringVar(&bones, "joints", "", "comma-separated skin joint `names` or glob patterns to split (required)")
	fs.IntVar(&opts.Segments, "segments", opts.Segments, fmt.Sprintf("B-Bone segments `N` (2-%d); each bone gets N+1 joints from head to tail", scenevertex.MaxBBoneSegments))
	fs.StringVar(&opts.Handle, "handle", opts.Handle, "handle `mode`: auto (connected parent and child), absolute (parent and child, connected or not) or tangent (their directions)")
	fs.Float64Var(&opts.EaseIn, "ease-in", opts.EaseIn, "head handle length `factor`; 0 gives a straight start")
	fs.Float64Var(&opts.EaseOut, "ease-out", opts.EaseOut, "tail handle length `factor`; 0 gives a straight end")
	fs.Float64Var(&opts.RollIn, "roll-in", 0, "head twist in `degrees`, added on top of the rest pose")
	fs.Float64Var(&opts.RollOut, "roll-out", 0, "tail twist in `degrees`, added on top of the rest pose")
	fs.Float64Var(&opts.ScaleIn, "scale-in", opts.ScaleIn, "head thickness `scale`, added on top of the rest pose")
	fs.Float64Var(&opts.ScaleOut, "scale-out", opts.ScaleOut, "tail thickness `scale`, added on top of the rest pose")
	fs.Float64Var(&opts.FPS, "fps", opts.FPS, "clip sample `rate` between source keys (0 keeps the source key times)")
	fs.StringVar(&out, "o", "", "output `file` (.glb, default out/<name>-bbone.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("bbone takes one .glb file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
			return clicore.Usagef("bbone input %q must end with .glb", inPath)
		}
		opts.Bones = strings.Split(bones, ",")
		if err := scenevertex.NormalizeBBoneOptions(&opts); err != nil {
			return clicore.Usagef("%v", err)
		}
		if out == "" {
			out = filepath.Join("out", strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))+"-bbone.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := BboneResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "bbone"}, Input: inPath}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		data, err := os.ReadFile(inPath)
		if err != nil {
			return fail(err)
		}
		outBytes, rep, err := scenevertex.SplitBBones(data, opts)
		if errors.Is(err, scenevertex.ErrBBoneInput) {
			return clicore.Usagef("%v", err)
		}
		if err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return fail(err)
		}
		doc.Output = out
		doc.Bytes = len(outBytes)
		doc.BBoneReport = &rep
		if !asJSON {
			for _, b := range rep.Bones {
				fmt.Fprintf(a.Stdout, "%s: %d joints %s..%s, %d vertices, max weight change %.4g, clips %d\n",
					b.Bone, len(b.Joints), b.Joints[0], b.Joints[len(b.Joints)-1], b.Vertices, b.MaxWeightChange, len(b.Clips))
			}
			fmt.Fprintf(a.Stdout, "%s (%d bones, +%d joints, %d vertices reweighted, %d capped, %d clips, %d bytes)\n",
				out, len(rep.Bones), rep.JointsAdded, rep.VerticesReweighted, rep.VerticesCapped, rep.ClipsRetargeted, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
