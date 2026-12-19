package sceneclothedit1

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// checkModels inspects every built object that loads a glTF/OBJ/STL model through s.Assets.Model (already cached by scenemodel.Build) and reports content that the renderer still drops or ignores.
// Each dropped content kind is kept as its own check so entries can be removed individually as upstream supports them.
func (s *Scene) checkModels() []diag.Diagnostic {
	if s == nil || s.Doc == nil || s.Built == nil || s.Assets == nil {
		return nil
	}
	var ds []diag.Diagnostic
	scenefbx.WalkDoc(s.Doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Model == "" {
			return
		}
		if d, ok := s.checkModelObject(o); ok {
			ds = append(ds, d)
		}
		if d, ok := s.checkModelConverted(o); ok {
			ds = append(ds, d)
		}
		if d, ok := s.checkModelExtensions(o); ok {
			ds = append(ds, d)
		}
	})
	return ds
}

// checkModelConverted notes the materials of o's model that the glTF loader converted to metallic-roughness from another material model, such as KHR_materials_pbrSpecularGlossiness, since they render as an approximation of the original.
func (s *Scene) checkModelConverted(o *sceneformat.ObjectDoc) (diag.Diagnostic, bool) {
	doc, err := s.Assets.Model(o.Model)
	if err != nil || doc == nil {
		return diag.Diagnostic{}, false
	}
	counts := map[string]int{}
	var from []string
	for i := range doc.Materials {
		if f := doc.Materials[i].ConvertedFrom; f != "" {
			if counts[f] == 0 {
				from = append(from, f)
			}
			counts[f]++
		}
	}
	if len(from) == 0 {
		return diag.Diagnostic{}, false
	}
	items := make([]string, len(from))
	for i, f := range from {
		items[i] = scenefbx.Plural(counts[f], "material", "materials") + " from " + f
	}
	d := diag.Diagnostic{
		Severity: diag.Info,
		Code:     diag.CodeModelConverted,
		Stage:    diag.StageBuild,
		File:     s.Path,
		Object:   o.ID,
		Message:  fmt.Sprintf("model %q converts %s to metallic-roughness, so its look approximates the original", o.Model, scenefbx.JoinEnglish(items)),
		Fix:      "re-export the model with metallic-roughness materials to control the result",
	}
	d.Field, d.Line, d.Column = s.Locate(o.ID, "model")
	return d, true
}

func (s *Scene) checkModelObject(o *sceneformat.ObjectDoc) (diag.Diagnostic, bool) {
	doc, err := s.Assets.Model(o.Model)
	if err != nil || doc == nil {
		return diag.Diagnostic{}, false
	}

	var sum scenefbx.DroppedModelSummary
	switch {
	case o.ModelMesh != "":
		mi := scenemodel.FindMesh(doc, o.ModelMesh)
		if mi < 0 || mi >= len(doc.Meshes) {
			return diag.Diagnostic{}, false
		}
		scenefbx.InspectMeshPrims(&doc.Meshes[mi], &sum)
	default:
		nodes := scenefbx.ModelBuiltNodes(doc, o.ModelNode)
		nodeSet := make(map[int]bool, len(nodes))
		for _, ni := range nodes {
			nodeSet[ni] = true
		}
		for _, ni := range nodes {
			gn := &doc.Nodes[ni]
			hasSkin := gn.Skin >= 0 && gn.Skin < len(doc.Skins)
			if hasSkin {
				skin := &doc.Skins[gn.Skin]
				allInside := len(skin.Joints) > 0
				for _, j := range skin.Joints {
					if !nodeSet[j] {
						allInside = false
						break
					}
				}
				if !allInside && gn.Mesh >= 0 && gn.Mesh < len(doc.Meshes) {
					sum.DroppedSkins++
				}
			}
			if gn.Mesh >= 0 && gn.Mesh < len(doc.Meshes) {
				scenefbx.InspectMeshPrims(&doc.Meshes[gn.Mesh], &sum)
			}
			if !o.ModelLights && (gn.Light >= 0 || scenefbx.HasPunctualLightExt(gn)) {
				sum.UnimportedLts++
			}
		}
	}

	// Build a single finding per object, separating visual drops (warning) from unimported optional content (info).
	var items []string
	var fixes []string
	severity := diag.Info

	if sum.PointLinePrims > 0 {
		severity = diag.Warning
		items = append(items, scenefbx.Plural(sum.PointLinePrims, "point/line primitive", "point/line primitives"))
		if sum.TrianglePrims == 0 {
			fixes = append(fixes, "convert points or lines to triangle meshes (the model currently draws nothing)")
		} else {
			fixes = append(fixes, "convert points or lines to triangle meshes if they should be visible")
		}
	}
	if sum.DroppedSkins > 0 {
		severity = diag.Warning
		items = append(items, scenefbx.Plural(sum.DroppedSkins, "skin with joints outside the built subtree", "skins with joints outside the built subtree"))
		fixes = append(fixes, "omit modelNode or select an ancestor node that includes the skin's skeleton")
	}
	if sum.UnimportedLts > 0 {
		items = append(items, scenefbx.Plural(sum.UnimportedLts, "KHR_lights_punctual light", "KHR_lights_punctual lights"))
		fixes = append(fixes, "set modelLights: true on the object to import its lights, or add scene light objects")
	}

	if len(items) == 0 {
		return diag.Diagnostic{}, false
	}

	msg := fmt.Sprintf("model %q has %s that the renderer ignores", o.Model, scenefbx.JoinEnglish(items))
	if sum.PointLinePrims > 0 && sum.TrianglePrims == 0 {
		msg += "; it has no triangle primitives, so it draws nothing"
	} else if sum.DroppedSkins > 0 {
		msg += "; dropped skins draw rigidly at their node"
	}

	d := diag.Diagnostic{
		Severity: severity,
		Code:     diag.CodeModelDroppedContent,
		Stage:    diag.StageBuild,
		File:     s.Path,
		Object:   o.ID,
		Message:  msg,
		Fix:      strings.Join(fixes, "; "),
	}
	d.Field, d.Line, d.Column = s.Locate(o.ID, "model")
	return d, true
}
