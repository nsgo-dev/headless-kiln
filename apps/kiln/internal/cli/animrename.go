package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"path/filepath"
	"strings"
)

var animrenameCommand = &command{
	name:    "animrename",
	args:    "<input.glb>",
	summary: "Batch-rename glTF animation clips and skeleton bone/node names (Mixamo/Blender prefix stripper and clip mapper)",
	define:  arnmDefine,
}

type arnmResult struct {
	result
	*animcore.AnimRenameReport
}

func arnmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		clipMapRaw      string
		stripClipPrefix string
		addClipPrefix   string
		stripNodePrefix string
		nodeReplaceRaw  string
		lowercaseClips  bool
		dedup           bool
		out             string
		asJSON          bool
	)
	fs.StringVar(&clipMapRaw, "clip-map", "", "comma-separated `old=new` exact clip rename pairs (e.g. 'Take 001=idle,Armature|Run=run')")
	fs.StringVar(&stripClipPrefix, "strip-clip-prefix", "", "strip `prefix` from matching animation clip names (e.g. 'Armature|' or 'mixamo.com|')")
	fs.StringVar(&addClipPrefix, "add-clip-prefix", "", "prepend `prefix` to all animation clip names")
	fs.StringVar(&stripNodePrefix, "strip-node-prefix", "", "strip `prefix` from matching node/bone names (e.g. 'mixamorig:' or 'ValveBiped.Bip01_')")
	fs.StringVar(&nodeReplaceRaw, "node-replace", "", "comma-separated `old=new` substring replacement pairs for node/bone names (e.g. '.L=_l,.R=_r')")
	fs.BoolVar(&lowercaseClips, "lowercase-clips", false, "normalize clip names to lowercase snake/kebab-safe names")
	fs.BoolVar(&dedup, "dedup", true, "disambiguate duplicate clip names by appending _2, _3, ... (when false, duplicates fail)")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("animrename takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("animrename input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return usagef("animrename requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		clipMap, err := animcore.ParseAnimRenamePairs(clipMapRaw, false)
		if err != nil {
			return usagef("-clip-map: %v", err)
		}
		nodeReplace, err := animcore.ParseAnimRenamePairs(nodeReplaceRaw, true)
		if err != nil {
			return usagef("-node-replace: %v", err)
		}

		doc := arnmResult{
			result: result{Version: jsonVersion, Command: "animrename"},
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := animcore.RenameAnimGLB(in, out, animcore.AnimRenameOptions{
			ClipMap:         clipMap,
			StripClipPrefix: stripClipPrefix,
			AddClipPrefix:   addClipPrefix,
			StripNodePrefix: stripNodePrefix,
			NodeReplace:     nodeReplace,
			LowercaseClips:  lowercaseClips,
			Dedup:           dedup,
			DedupExplicit:   true,
		})
		if err != nil {
			return fail(err)
		}

		doc.AnimRenameReport = &rep
		if !asJSON {
			fmt.Fprintf(a.stdout, "animrename: clips=%d/%d nodes=%d/%d\n",
				rep.ClipsRenamed, rep.TotalClips, rep.NodesRenamed, rep.TotalNodes)
			for _, c := range rep.ClipRenames {
				fmt.Fprintf(a.stdout, "  clip[%d]: %q -> %q\n", c.Index, c.From, c.To)
			}
			for _, n := range rep.NodeRenames {
				fmt.Fprintf(a.stdout, "  node[%d]: %q -> %q\n", n.Index, n.From, n.To)
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
