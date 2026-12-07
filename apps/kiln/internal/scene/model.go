package scene

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// checkModels inspects every built object that loads a glTF/OBJ/STL model through s.Assets.Model (already cached by scenemodel.Build) and reports content that the renderer still drops or ignores.
// Each dropped content kind is kept as its own check so entries can be removed individually as upstream supports them.
func (s *Scene) checkModels() []diag.Diagnostic {
	if s == nil || s.Doc == nil || s.Built == nil || s.Assets == nil {
		return nil
	}
	var ds []diag.Diagnostic
	walkDoc(s.Doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Model == "" {
			return
		}
		if d, ok := s.checkModelObject(o); ok {
			ds = append(ds, d)
		}
	})
	return ds
}

type droppedModelSummary struct {
	pointLinePrims int
	trianglePrims  int
	droppedSkins   int
	skinnedColors  int
	unimportedLts  int
}

func (s *Scene) checkModelObject(o *sceneformat.ObjectDoc) (diag.Diagnostic, bool) {
	doc, err := s.Assets.Model(o.Model)
	if err != nil || doc == nil {
		return diag.Diagnostic{}, false
	}

	var sum droppedModelSummary
	switch {
	case o.ModelMesh != "":
		mi := scenemodel.FindMesh(doc, o.ModelMesh)
		if mi < 0 || mi >= len(doc.Meshes) {
			return diag.Diagnostic{}, false
		}
		inspectMeshPrims(&doc.Meshes[mi], false, &sum)
	default:
		nodes := modelBuiltNodes(doc, o.ModelNode)
		nodeSet := make(map[int]bool, len(nodes))
		for _, ni := range nodes {
			nodeSet[ni] = true
		}
		for _, ni := range nodes {
			gn := &doc.Nodes[ni]
			hasSkin := gn.Skin >= 0 && gn.Skin < len(doc.Skins)
			skinBound := false
			if hasSkin {
				skin := &doc.Skins[gn.Skin]
				allInside := len(skin.Joints) > 0
				for _, j := range skin.Joints {
					if !nodeSet[j] {
						allInside = false
						break
					}
				}
				if allInside {
					skinBound = true
				} else if gn.Mesh >= 0 && gn.Mesh < len(doc.Meshes) {
					sum.droppedSkins++
				}
			}
			if gn.Mesh >= 0 && gn.Mesh < len(doc.Meshes) {
				inspectMeshPrims(&doc.Meshes[gn.Mesh], skinBound, &sum)
			}
			if !o.ModelLights && (gn.Light >= 0 || hasPunctualLightExt(gn)) {
				sum.unimportedLts++
			}
		}
	}

	// Build a single finding per object, separating visual drops (warning) from unimported optional content (info).
	var items []string
	var fixes []string
	severity := diag.Info

	if sum.pointLinePrims > 0 {
		severity = diag.Warning
		items = append(items, plural(sum.pointLinePrims, "point/line primitive", "point/line primitives"))
		if sum.trianglePrims == 0 {
			fixes = append(fixes, "convert points or lines to triangle meshes (the model currently draws nothing)")
		} else {
			fixes = append(fixes, "convert points or lines to triangle meshes if they should be visible")
		}
	}
	if sum.droppedSkins > 0 {
		severity = diag.Warning
		items = append(items, plural(sum.droppedSkins, "skin with joints outside the built subtree", "skins with joints outside the built subtree"))
		fixes = append(fixes, "omit modelNode or select an ancestor node that includes the skin's skeleton")
	}
	if sum.skinnedColors > 0 {
		severity = diag.Warning
		items = append(items, plural(sum.skinnedColors, "skinned COLOR_0 primitive", "skinned COLOR_0 primitives"))
		fixes = append(fixes, "bake vertex colors into a base color texture on skinned meshes")
	}
	if sum.unimportedLts > 0 {
		items = append(items, plural(sum.unimportedLts, "KHR_lights_punctual light", "KHR_lights_punctual lights"))
		fixes = append(fixes, "set modelLights: true on the object to import its lights, or add scene light objects")
	}

	if len(items) == 0 {
		return diag.Diagnostic{}, false
	}

	msg := fmt.Sprintf("model %q has %s that the renderer ignores", o.Model, joinEnglish(items))
	if sum.pointLinePrims > 0 && sum.trianglePrims == 0 {
		msg += "; it has no triangle primitives, so it draws nothing"
	} else if sum.droppedSkins > 0 {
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

func inspectMeshPrims(m *gltf.Mesh, skinBound bool, sum *droppedModelSummary) {
	for i := range m.Primitives {
		p := &m.Primitives[i]
		switch p.Mode {
		case gltf.ModePoints, gltf.ModeLines, gltf.ModeLineLoop, gltf.ModeLineStrip:
			sum.pointLinePrims++
		default:
			sum.trianglePrims++
			if skinBound && len(p.Colors0) > 0 && len(p.Joints0) > 0 && len(p.Weights0) > 0 {
				sum.skinnedColors++
			}
		}
	}
}

// modelBuiltNodes returns the glTF node indices built for modelNode (or the default scene when modelNode is empty), in depth-first order without repeats.
func modelBuiltNodes(doc *gltf.Document, modelNode string) []int {
	var roots []int
	if modelNode != "" {
		ni := scenemodel.FindNode(doc, modelNode)
		if ni < 0 || ni >= len(doc.Nodes) {
			return nil
		}
		roots = []int{ni}
	} else if doc.Scene >= 0 && doc.Scene < len(doc.Scenes) {
		roots = doc.Scenes[doc.Scene].Roots
	} else if len(doc.Scenes) > 0 {
		roots = doc.Scenes[0].Roots
	} else {
		for i := range doc.Nodes {
			if doc.Nodes[i].Parent < 0 {
				roots = append(roots, i)
			}
		}
	}
	var out []int
	seen := map[int]bool{}
	var walk func(ni int)
	walk = func(ni int) {
		if ni < 0 || ni >= len(doc.Nodes) || seen[ni] {
			return
		}
		seen[ni] = true
		out = append(out, ni)
		for _, ch := range doc.Nodes[ni].Children {
			walk(ch)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}

func hasPunctualLightExt(n *gltf.Node) bool {
	if n == nil || len(n.Extensions) == 0 {
		return false
	}
	_, ok := n.Extensions["KHR_lights_punctual"]
	return ok
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func joinEnglish(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	default:
		return strings.Join(slices.Clone(items[:len(items)-1]), ", ") + " and " + items[len(items)-1]
	}
}
