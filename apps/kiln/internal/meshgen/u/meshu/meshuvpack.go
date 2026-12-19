package meshu

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshuvpackCommand = &clikit.Command{
	Name:    "meshuvpack",
	Args:    "<input.glb>",
	Summary: "Repack GLB UV islands into [0, 1] with gutter margins, optional 90-degree rotation, and uniform texel-density normalization",
	Define:  muvpkDefine,
}

type muvpkResult struct {
	clikit.Result
	authormeshchest.MeshUVPackReport
}

func muvpkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		uvChannel      int
		margin         float64
		normalizeScale bool
		allowRotate    bool
		copyFromUV0    bool
		outPath        string
		asJSON         bool
	)

	fs.IntVar(&uvChannel, "uv-channel", 0, "UV channel to pack: 0 (TEXCOORD_0) or 1 (TEXCOORD_1)")
	fs.Float64Var(&margin, "margin", 0.01, "normalized UV gutter margin in [0, 0.25) between islands and around borders")
	fs.BoolVar(&normalizeScale, "normalize-scale", true, "normalize each island scale by sqrt(worldArea / uvArea) for uniform texel density")
	fs.BoolVar(&allowRotate, "rotate", true, "allow 90-degree island rotation during packing to improve utilization")
	fs.BoolVar(&copyFromUV0, "copy-from-uv0", false, "copy UV0 into UV1 before packing when -uv-channel=1 and UV1 is missing")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshuvpack takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshuvpack needs -o <output.glb>")
		}

		opts := authormeshchest.DefaultMeshUVPackOptions()
		opts.UVChannel = uvChannel
		opts.Margin = margin
		opts.NormalizeScale = normalizeScale
		opts.AllowRotate = allowRotate
		opts.CopyFromUV0 = copyFromUV0

		rep, err := authormeshchest.PackMeshUVGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := muvpkResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshuvpack"},
			MeshUVPackReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (uv%d, %d islands, %d tris, rotated=%d, coverage=%.1f%%, margin=%.4g)\n",
				rep.Output, rep.UVChannel, rep.IslandCount, rep.Triangles,
				rep.RotatedIslands, rep.Coverage*100, rep.Margin)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
