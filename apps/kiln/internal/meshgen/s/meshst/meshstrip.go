package meshst

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshstripCommand = &clikit.Command{
	Name:    "meshstrip",
	Args:    "<input.glb>",
	Summary: "Strip unused vertex attributes, animations, skins, textures, or extras from a GLB and compact its binary buffer",
	Define:  mstpDefine,
}

type mstpResult struct {
	clikit.Result
	authorsolidify.MeshStripReport
}

func mstpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		dropUV0      bool
		dropUV1      bool
		dropTangents bool
		dropColors   bool
		dropNormals  bool
		dropSkins    bool
		dropAnims    bool
		dropTextures bool
		dropExtras   bool
		compact      bool
		outPath      string
		asJSON       bool
	)

	fs.BoolVar(&dropUV0, "drop-uv0", false, "remove TEXCOORD_0 vertex attributes")
	fs.BoolVar(&dropUV1, "drop-uv1", false, "remove TEXCOORD_1 vertex attributes")
	fs.BoolVar(&dropTangents, "drop-tangents", false, "remove TANGENT vertex attributes")
	fs.BoolVar(&dropColors, "drop-colors", false, "remove COLOR_0 vertex attributes")
	fs.BoolVar(&dropNormals, "drop-normals", false, "remove NORMAL vertex attributes")
	fs.BoolVar(&dropSkins, "drop-skins", false, "remove JOINTS_*/WEIGHTS_* attributes, skins array, and node skin references")
	fs.BoolVar(&dropAnims, "drop-anims", false, "remove the animations array and its keyframe buffers")
	fs.BoolVar(&dropTextures, "drop-textures", false, "remove images, textures, samplers, and material texture references while keeping PBR scalar factors")
	fs.BoolVar(&dropExtras, "drop-extras", false, "remove extras metadata and cameras")
	fs.BoolVar(&compact, "compact", false, "garbage-collect unreferenced accessors/bufferViews and repack the BIN buffer even without a -drop-* flag")
	fs.StringVar(&outPath, "o", "", "output .glb `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshstrip takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshstrip needs -o <output.glb>")
		}
		if err := clikit.NeedGLB(outPath, "it strips the data of a .glb file"); err != nil {
			return err
		}

		opts := authorsolidify.MeshStripOptions{
			DropUV0:      dropUV0,
			DropUV1:      dropUV1,
			DropTangents: dropTangents,
			DropColors:   dropColors,
			DropNormals:  dropNormals,
			DropSkins:    dropSkins,
			DropAnims:    dropAnims,
			DropTextures: dropTextures,
			DropExtras:   dropExtras,
			Compact:      compact,
		}
		if !opts.HasAnyAction() {
			return clikit.Usagef("meshstrip needs at least one -drop-* flag or -compact")
		}

		rep, err := authorsolidify.StripMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mstpResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshstrip"},
			MeshStripReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d -> %d bytes, saved %d bytes / %.1f%%, -%d accessors, -%d bufferViews)\n",
				rep.Output, rep.InputBytes, rep.OutputBytes, rep.BytesSaved, rep.SavingsPct,
				rep.RemovedAccessors, rep.RemovedBufferViews)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
