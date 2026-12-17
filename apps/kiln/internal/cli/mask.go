package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var maskCommand = &command{
	name:    "mask",
	args:    "<input.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Run Blender's Mask modifier: keep only the faces weighted to a joint, a set of bones (and their children) or a vertex color channel, or with -invert remove them, for dismemberment pieces, modular body parts and hiding skin under clothes",
	define:  defineMask,
}

type maskResult struct {
	result
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	scene.MaskModifierReport
}

func defineMask(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		spec   scene.MaskModifierSpec
		bones  string
		out    string
		asJSON bool
	)
	fs.StringVar(&spec.Group, "group", "", "Vertex Group mode `channel`: joint:<name> (that joint's skin weight) or color:r|g|b|a (a COLOR_0 channel)")
	fs.StringVar(&bones, "bones", "", "Armature mode: comma-separated joint `names`; a vertex belongs when its weight on any of them passes -threshold")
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
		if err := scene.ValidateMaskModifierSpec(spec); err != nil {
			return usagef("mask: %s", strings.NewReplacer("group", "-group", "bones", "-bones", "children", "-children", "threshold", "-threshold").Replace(err.Error()))
		}

		inPath := args[0]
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
		clips, _ := scene.ModelClips(inScene.Built, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}

		rep, err := scene.ApplyMaskModifier(inScene.Built, spec)
		doc.MaskModifierReport = rep
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		if rep.TrianglesAfter == 0 {
			doc.Error = "the mask removed every face; check -group, -bones, -threshold and -invert"
			return a.finish(asJSON, &doc, &doc.result)
		}

		data, _, err := scene.ExportGLB(inScene.Built, anims)
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		if err := media.WriteFile(out, data); err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		doc.File = out
		doc.Bytes = len(data)
		if !asJSON {
			sel := rep.Group
			if rep.Mode == "armature" {
				sel = strings.Join(rep.Bones, ",")
			}
			fmt.Fprintf(a.stdout, "%s (%s %s > %g%s: %d -> %d triangles, %d -> %d vertices, %d parts changed, %d removed)\n",
				out, rep.Mode, sel, rep.Threshold, map[bool]string{true: " inverted", false: ""}[rep.Invert],
				rep.TrianglesBefore, rep.TrianglesAfter, rep.VerticesBefore, rep.VerticesAfter, rep.PartsChanged, rep.PartsRemoved)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
