package cliassetgraph

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var animrenameCommand = &cliassemble2.Command{
	Name:    "animrename",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Batch-rename glTF animation clips and skeleton bone/node names (Mixamo/Blender prefix stripper and clip mapper)",
	Define:  arnmDefine,
}

type arnmResult struct {
	clicore.JSONResult
	*animcore.AnimRenameReport
}

func arnmDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clipMapRaw      string
		stripClipPrefix string
		addClipPrefix   string
		stripNodePrefix string
		nodeReplaceRaw  string
		nodeMapRaw      string
		lowercaseClips  bool
		dedup           bool
		out             string
		asJSON          bool
	)
	fs.StringVar(&clipMapRaw, "clip-map", "", "comma-separated `old=new` exact clip rename pairs, old being a clip's name or 0-based index (e.g. 'Take 001=idle,Armature|Run=run,2=jump')")
	fs.StringVar(&stripClipPrefix, "strip-clip-prefix", "", "strip `prefix` from matching animation clip names (e.g. 'Armature|' or 'mixamo.com|')")
	fs.StringVar(&addClipPrefix, "add-clip-prefix", "", "prepend `prefix` to all animation clip names")
	fs.StringVar(&stripNodePrefix, "strip-node-prefix", "", "strip `prefix` from matching node/bone names (e.g. 'mixamorig:' or 'ValveBiped.Bip01_')")
	fs.StringVar(&nodeReplaceRaw, "node-replace", "", "comma-separated `old=new` substring replacement pairs for node/bone names (e.g. '.L=_l,.R=_r')")
	fs.StringVar(&nodeMapRaw, "node-map", "", "comma-separated `old=new` exact node/bone rename pairs, matched on the original names before -strip-node-prefix and -node-replace, so A=B,B=A swaps (e.g. 'Bone.001=Hips,Bone.002=Spine'); kiln retargetmap -to renames a humanoid skeleton to an engine's convention")
	fs.BoolVar(&lowercaseClips, "lowercase-clips", false, "normalize clip names to lowercase snake/kebab-safe names")
	fs.BoolVar(&dedup, "dedup", true, "disambiguate duplicate clip names by appending _2, _3, ... (when false, duplicates fail)")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("animrename takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.KitIO().ModelGLB("animrename", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("animrename requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		clipMap, err := animcore.ParseAnimRenamePairs(clipMapRaw, false)
		if err != nil {
			return clicore.Usagef("-clip-map: %v", err)
		}
		nodeReplace, err := animcore.ParseAnimRenamePairs(nodeReplaceRaw, true)
		if err != nil {
			return clicore.Usagef("-node-replace: %v", err)
		}

		nodeMap, err := animcore.ParseAnimRenamePairs(nodeMapRaw, false)
		if err != nil {
			return clicore.Usagef("-node-map: %v", err)
		}

		doc := arnmResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "animrename"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := animcore.RenameAnimGLB(src, out, animcore.AnimRenameOptions{
			ClipMap:         clipMap,
			StripClipPrefix: stripClipPrefix,
			AddClipPrefix:   addClipPrefix,
			StripNodePrefix: stripNodePrefix,
			NodeReplace:     nodeReplace,
			NodeMap:         nodeMap,
			LowercaseClips:  lowercaseClips,
			Dedup:           dedup,
			DedupExplicit:   true,
		})
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimRenameReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animrename: clips=%d/%d nodes=%d/%d\n",
				rep.ClipsRenamed, rep.TotalClips, rep.NodesRenamed, rep.TotalNodes)
			for _, c := range rep.ClipRenames {
				fmt.Fprintf(a.Stdout, "  clip[%d]: %q -> %q\n", c.Index, c.From, c.To)
			}
			for _, n := range rep.NodeRenames {
				fmt.Fprintf(a.Stdout, "  node[%d]: %q -> %q\n", n.Index, n.From, n.To)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
