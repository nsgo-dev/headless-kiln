package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorsolidify"
	"path/filepath"
	"strings"
)

// realizeCommand expands GPU instances into real nodes, like Blender's Realize Instances node, so a model from kiln instancer renders, bakes and merges like any other.
var realizeCommand = &command{
	name:    "realize",
	args:    "<input.glb>",
	summary: "Realize EXT_mesh_gpu_instancing GPU instances into one node per instance (Blender Realize Instances) so Kiln and other loaders draw every copy",
	define:  defineRealize,
}

type realizeResult struct {
	result
	authorsolidify.RealizeReport
}

func defineRealize(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		outPath string
		asJSON  bool
	)
	fs.StringVar(&outPath, "o", "", "output .glb `file` (default out/<name>-realized.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("realize takes one input .glb file, got %d arguments", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("realize reads a binary glTF .glb file, got %q", in)
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			outPath = filepath.Join("out", strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))+"-realized.glb")
		} else if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return usagef("-o must end in .glb, got %q", outPath)
		}

		rep, err := authorsolidify.RealizeInstancesFile(in, outPath)
		if err != nil {
			return err
		}
		doc := realizeResult{
			result:        result{Version: jsonVersion, Command: "realize"},
			RealizeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d instance(s) from %d instanced node(s), %d -> %d nodes, %d -> %d bytes)\n",
				rep.Output, rep.Instances, rep.InstancedNodes, rep.NodesBefore, rep.NodesAfter, rep.InputBytes, rep.OutputBytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
