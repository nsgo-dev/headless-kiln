package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenemask"
)

var maskCommand = &command{
	name:    "mask",
	args:    "<input.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Run Blender's Mask modifier: keep only the faces weighted to a joint, a set of bones (and their children), a vertex color channel or a bit of a bitmask attribute such as kiln hidemask's _HIDE, or with -invert remove them, for dismemberment pieces, modular body parts and hiding skin under clothes",
	define:  defineMask,
}

type maskResult struct {
	result
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	scenemask.MaskModifierReport
}

func defineMask(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		spec   scenemask.MaskModifierSpec
		bones  string
		bits   string
		out    string
		asJSON bool
	)
	fs.StringVar(&spec.Group, "group", "", "Vertex Group mode `channel`: joint:<name> (that joint's skin weight) or color:r|g|b|a (a COLOR_0 channel)")
	fs.StringVar(&bones, "bones", "", "Armature mode: comma-separated joint `names`; a vertex belongs when its weight on any of them passes -threshold")
	fs.StringVar(&spec.Attr, "attr", "", "Attribute mode: underscore-prefixed FLOAT bitmask vertex `attribute`, such as the _HIDE kiln hidemask writes (.glb input only)")
	fs.StringVar(&bits, "bit", "", "-attr: comma-separated `bits`, a vertex belonging when it carries any of them, such as the outfits' bits in the hidemask sidecar (default 0)")
	fs.BoolVar(&spec.Children, "children", false, "-bones: also select every joint under a listed bone")
	fs.Float64Var(&spec.Threshold, "threshold", 0, "`weight` in [0, 1) a vertex must exceed to belong")
	fs.BoolVar(&spec.Invert, "invert", false, "keep the faces that do not belong instead")
	fs.StringVar(&out, "o", "", "output `.glb` file (default out/<name>-mask.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("mask takes one input file, got %d arguments", len(args))
		}
		if strings.TrimSpace(bones) != "" {
			names, err := parseListFlag("-bones", bones)
			if err != nil {
				return usagef("%v", err)
			}
			spec.Bones = names
		}
		if strings.TrimSpace(bits) != "" {
			items, err := parseListFlag("-bit", bits)
			if err != nil {
				return usagef("%v", err)
			}
			for _, it := range items {
				n, err := strconv.Atoi(it)
				if err != nil {
					return usagef("-bit %q is not a list of integers", bits)
				}
				spec.Bits = append(spec.Bits, n)
			}
		}
		if err := scenemask.ValidateMaskModifierSpec(spec); err != nil {
			return usagef("mask: %s", strings.NewReplacer("attribute", "attribute", "Attribute", "Attribute", "group", "-group", "bones", "-bones", "children", "-children", "threshold", "-threshold", "attr", "-attr", "bit", "-bit").Replace(err.Error()))
		}

		inPath := args[0]
		if spec.Attr != "" {
			if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
				return usagef("-attr reads the attribute from a .glb input, got %q", inPath)
			}
			raw, err := os.ReadFile(inPath)
			if err != nil {
				return err
			}
			spec.GLB = raw
		}
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-mask.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		doc := maskResult{
			result: result{Version: jsonVersion, Command: "mask"},
			Input:  inPath,
		}
		inScene, ds, err := loadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || inScene == nil || inScene.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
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
			return a.finish(asJSON, &doc, &doc.result)
		}
		if rep.TrianglesAfter == 0 {
			doc.Error = "the mask removed every face; check -group, -bones, -attr, -threshold and -invert"
			return a.finish(asJSON, &doc, &doc.result)
		}

		data, _, err := sceneexportglb.ExportGLB(inScene.Built, anims)
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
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
			fmt.Fprintf(a.stdout, "%s (%s %s > %g%s: %d -> %d triangles, %d -> %d vertices, %d parts changed, %d removed)\n",
				out, rep.Mode, sel, rep.Threshold, map[bool]string{true: " inverted", false: ""}[rep.Invert],
				rep.TrianglesBefore, rep.TrianglesAfter, rep.VerticesBefore, rep.VerticesAfter, rep.PartsChanged, rep.PartsRemoved)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
