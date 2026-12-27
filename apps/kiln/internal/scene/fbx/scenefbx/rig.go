package scenefbx

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Rig is what deforms and moves a model: how many skins its drawables share and the names of its clips.
type Rig struct {
	Skins int
	Clips []string
}

// ModelRig is the rig of b's visible models.
func ModelRig(b *scenemodel.Built) Rig {
	clips, _ := ModelClips(b, 30)
	r := Rig{Skins: CountSkins(b)}
	for _, c := range clips {
		r.Clips = append(r.Clips, c.Animation.Name)
	}
	return r
}

// CountSkins is the number of skins b's drawables share.
func CountSkins(b *scenemodel.Built) int {
	if b == nil {
		return 0
	}
	skins := map[*scenemodel.Skin]bool{}
	for _, d := range b.Drawables {
		if d != nil && d.Skin != nil {
			skins[d.Skin] = true
		}
	}
	return len(skins)
}

// String names the rig, such as "1 skin and 2 clips (idle, walk)", and is empty when there is none.
func (r Rig) String() string {
	count := func(n int, noun string) string {
		if n == 1 {
			return "1 " + noun
		}
		return fmt.Sprintf("%d %ss", n, noun)
	}
	var parts []string
	if r.Skins > 0 {
		parts = append(parts, count(r.Skins, "skin"))
	}
	if n := len(r.Clips); n > 0 {
		parts = append(parts, fmt.Sprintf("%s (%s)", count(n, "clip"), strings.Join(r.Clips, ", ")))
	}
	return strings.Join(parts, " and ")
}

// Dropped is the model-dropped-content warning that the output writer names, such as "merge" or "the .obj output", leaves r, the part of the rig of file's model that is lost, out. It is empty when nothing is lost.
func (r Rig) Dropped(file, writer, fix string) []diag.Diagnostic {
	what := r.String()
	if what == "" {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning,
		Code:     diag.CodeModelDroppedContent,
		Stage:    diag.StageExport,
		File:     file,
		Message:  fmt.Sprintf("%s drops %s", writer, what),
		Fix:      fix,
	}}
}

// keepsShapes reports whether d is exported with its morph targets: glTF gives all the parts of a mesh the same targets, and those of a part an edit gave other vertices no longer fit it.
func keepsShapes(d *scenemodel.Drawable) bool {
	names := d.MorphTargetNames()
	for pi := range d.Parts {
		targets := d.MorphTargets(pi)
		if len(targets) != len(names) || slices.ContainsFunc(targets, func(t scenemodel.MorphTarget) bool { return len(t.Positions) != len(d.Parts[pi].Mesh.Positions) }) {
			return false
		}
	}
	return len(names) > 0
}

// ShapesDropped is the model-dropped-content warning that writer, an edit that left b with new vertices, lost the morph targets that the clips anims of file's model key. It is empty when b still has them.
func ShapesDropped(b *scenemodel.Built, anims []scenemodel.GLBAnimation, file, writer string) []diag.Diagnostic {
	shaped := map[*scene3d.Node]bool{}
	for _, d := range b.Drawables {
		if d != nil && keepsShapes(d) {
			shaped[d.Node] = true
		}
	}
	var lost Rig
	for _, a := range anims {
		if slices.ContainsFunc(a.Channels, func(c scenemodel.GLBChannel) bool { return c.Path == scenemodel.GLBPathWeights && !shaped[c.Node] }) {
			lost.Clips = append(lost.Clips, a.Name)
		}
	}
	if len(lost.Clips) == 0 {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning,
		Code:     diag.CodeModelDroppedContent,
		Stage:    diag.StageExport,
		File:     file,
		Message:  fmt.Sprintf("%s drops the shape keys, which its new vertices do not have, and with them what %s keys", writer, lost),
		Fix:      "edit the mesh before it gets its shape keys",
	}}
}
