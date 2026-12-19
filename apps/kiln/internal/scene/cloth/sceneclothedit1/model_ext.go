package sceneclothedit1

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// checkModelExtensions warns about the glTF extensions o's model uses that Kiln drops, since a generated model's look can depend on them (a specular colour factor of 2, say) while nothing else would say they were lost.
func (s *Scene) checkModelExtensions(o *sceneformat.ObjectDoc) (diag.Diagnostic, bool) {
	doc, err := s.Assets.Model(o.Model)
	if err != nil {
		return diag.Diagnostic{}, false
	}
	// KHR_animation_pointer channels get their own note from collectPointerChannels.
	exts := slices.DeleteFunc(scenefbx.UnhandledModelExtensions(doc), func(e string) bool { return e == scenecore2.ExtAnimationPointer })
	if len(exts) == 0 {
		return diag.Diagnostic{}, false
	}
	noun, fix := "extension", "bake what the extension adds into the base colour, metallic-roughness and normal textures, or re-export the model without it"
	if len(exts) > 1 {
		noun, fix = "extensions", "bake what the extensions add into the base colour, metallic-roughness and normal textures, or re-export the model without them"
	}
	if slices.Contains(exts, "EXT_mesh_gpu_instancing") {
		fix += "; expand EXT_mesh_gpu_instancing into one node per instance with kiln realize"
	}
	d := diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeModelDroppedContent,
		Stage:    diag.StageBuild,
		File:     s.Path,
		Object:   o.ID,
		Message:  fmt.Sprintf("model %q uses the glTF %s %s, which Kiln ignores when it renders the model and drops when it writes it", o.Model, noun, scenefbx.JoinEnglish(exts)),
		Fix:      fix,
	}
	d.Field, d.Line, d.Column = s.Locate(o.ID, "model")
	return d, true
}
