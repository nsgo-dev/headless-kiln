package climatops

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

var HelperboneCommand = &cliassemble2.Command{
	Name:    "helperbone",
	Args:    "<input.glb>",
	Summary: "Add joint-angle helper bones that take a share of a joint's rotation, weighted near the joint and baked into every clip, so elbows, knees and wrists keep their volume in game engines",
	Define:  defineHelperBone,
}

type HelperboneResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	*scenevertex.HelperBonesReport
}

func defineHelperBone(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := scenevertex.DefaultHelperBoneOptions()
	var (
		bones  string
		out    string
		asJSON bool
	)
	fs.StringVar(&bones, "joints", "", "comma-separated skin joint `names` or glob patterns whose head is the joint to help, such as the forearm for the elbow (required)")
	fs.Float64Var(&opts.Ratio, "ratio", opts.Ratio, "`share` of the bone's rotation the helper follows, from its parent (0) to the bone (1)")
	fs.Float64Var(&opts.Weight, "weight", opts.Weight, "largest `share` of a vertex's weight on the bone and its parent that moves to the helper, at the joint")
	fs.Float64Var(&opts.Radius, "radius", 0, "weight falloff distance from the joint in `metres` (0 is half the bone's length)")
	fs.Float64Var(&opts.Push, "push", 0, "`metres` the helper moves towards the outside of a 90-degree bend, keeping an elbow or knee's volume")
	fs.Float64Var(&opts.FPS, "fps", opts.FPS, "clip sample `rate` between source keys (0 keeps the source key times)")
	fs.StringVar(&out, "o", "", "output `file` (.glb, default out/<name>-helper.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("helperbone takes one .glb file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
			return clicore.Usagef("helperbone input %q must end with .glb", inPath)
		}
		opts.Bones = strings.Split(bones, ",")
		if err := scenevertex.NormalizeHelperBoneOptions(&opts); err != nil {
			return clicore.Usagef("%v", err)
		}
		if out == "" {
			out = filepath.Join("out", strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))+"-helper.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := HelperboneResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "helperbone"}, Input: inPath}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		data, err := os.ReadFile(inPath)
		if err != nil {
			return fail(err)
		}
		outBytes, rep, err := scenevertex.AddHelperBones(data, opts)
		if errors.Is(err, scenevertex.ErrHelperBoneInput) {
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
		doc.HelperBonesReport = &rep
		if !asJSON {
			for _, b := range rep.Bones {
				fmt.Fprintf(a.Stdout, "%s: %s under %s, radius %.4g, %d vertices, clips %d\n", b.Bone, b.Helper, b.Parent, b.Radius, b.Vertices, len(b.Clips))
			}
			fmt.Fprintf(a.Stdout, "%s (+%d joints, %d vertices reweighted, %d capped, %d clips, %d bytes)\n",
				out, rep.JointsAdded, rep.VerticesReweighted, rep.VerticesCapped, rep.ClipsRetargeted, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
