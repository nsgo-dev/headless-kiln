package climatops

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenemask"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MaskCommand = &cliassemble2.Command{
	Name:    "mask",
	Args:    "<input.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Run Blender's Mask modifier: keep only the faces weighted to a joint, a set of bones (and their children), a vertex color channel or a bit of a bitmask attribute such as kiln hidemask's _HIDE, or with -invert remove them, for dismemberment pieces, modular body parts and hiding skin under clothes",
	Define:  defineMask,
}

type maskResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	scenemask.MaskModifierReport
}

func defineMask(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		spec   scenemask.MaskModifierSpec
		bones  string
		bits   string
		out    string
		asJSON bool
	)
	fs.StringVar(&spec.Group, "vgroup", "", "Vertex Group mode `channel`: joint:<name> (that joint's skin weight) or color:r|g|b|a (a COLOR_0 channel)")
	fs.StringVar(&bones, "joints", "", "Armature mode: comma-separated joint `names`; a vertex belongs when its weight on any of them passes -threshold")
	fs.StringVar(&spec.Attr, "attr", "", "Attribute mode: underscore-prefixed FLOAT bitmask vertex `attribute`, such as the _HIDE kiln hidemask writes (.glb input only)")
	fs.StringVar(&bits, "bit", "", "-attr: comma-separated `bits`, a vertex belonging when it carries any of them, such as the outfits' bits in the hidemask sidecar (default 0)")
	fs.BoolVar(&spec.Children, "children", false, "-joints: also select every joint under a listed bone")
	fs.Float64Var(&spec.Threshold, "threshold", 0, "`weight` in [0, 1) a vertex must exceed to belong")
	fs.BoolVar(&spec.Invert, "invert", false, "keep the faces that do not belong instead")
	fs.StringVar(&out, "o", "", "output `.glb` file (default out/<name>-mask.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("mask takes one input file, got %d arguments", len(args))
		}
		if strings.TrimSpace(bones) != "" {
			names, err := climesh.ParseListFlag("-joints", bones)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			spec.Bones = names
		}
		if strings.TrimSpace(bits) != "" {
			items, err := climesh.ParseListFlag("-bit", bits)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			for _, it := range items {
				n, err := strconv.Atoi(it)
				if err != nil {
					return clicore.Usagef("-bit %q is not a list of integers", bits)
				}
				spec.Bits = append(spec.Bits, n)
			}
		}
		if err := scenemask.ValidateMaskModifierSpec(spec); err != nil {
			return clicore.Usagef("mask: %s", strings.NewReplacer("attribute", "attribute", "Attribute", "Attribute", "group", "-vgroup", "bones", "-joints", "children", "-children", "threshold", "-threshold", "attr", "-attr", "bit", "-bit").Replace(err.Error()))
		}

		inPath := args[0]
		if spec.Attr != "" {
			if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
				return clicore.Usagef("-attr reads the attribute from a .glb input, got %q", inPath)
			}
			raw, err := os.ReadFile(inPath)
			if err != nil {
				return err
			}
			spec.GLB = raw
		}
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-mask.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := maskResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "mask"},
			Input:      inPath,
		}
		inScene, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || inScene == nil || inScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		// The clips are read before the mask, while every part still has its vertices; they animate nodes and joints, which the mask leaves alone.
		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(inScene.Built, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}

		rep, err := scenemask.ApplyMaskModifier(inScene.Built, spec)
		doc.MaskModifierReport = rep
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if rep.TrianglesAfter == 0 {
			doc.Error = "the mask removed every face; check -vgroup, -joints, -attr, -threshold and -invert"
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		data, _, err := sceneexportglb.ExportGLB(inScene.Built, anims)
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.File = out
		doc.Bytes = len(data)
		if !asJSON {
			sel := rep.Group
			switch rep.Mode {
			case "armature":
				sel = strings.Join(rep.Bones, ",")
			case "attribute":
				sel = fmt.Sprintf("%s bits %s", rep.Attr, strings.Trim(strings.Join(strings.Fields(fmt.Sprint(rep.Bits)), ","), "[]"))
			}
			fmt.Fprintf(a.Stdout, "%s (%s %s > %g%s: %d -> %d triangles, %d -> %d vertices, %d parts changed, %d removed)\n",
				out, rep.Mode, sel, rep.Threshold, map[bool]string{true: " inverted", false: ""}[rep.Invert],
				rep.TrianglesBefore, rep.TrianglesAfter, rep.VerticesBefore, rep.VerticesAfter, rep.PartsChanged, rep.PartsRemoved)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
