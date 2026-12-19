package scenepreflight

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MergeSculptMaterials merges the parts of a painted sculpt, PaintSculpt's one drawable, whose materials have become identical, as every part's do once its colours, ORM and normals are baked into one shared atlas, so the sculpt draws one mesh primitive per distinct material instead of one per declared material. A merged part holds its parts' triangles and vertices in order, so it draws what they drew. paint.GLBMaterialNames, when set, becomes one name per remaining part: its material's when it merged one, the object's when it merged every part, and else its first material's. sc.MaterialNames then names each part's material. It runs after the maps are baked and before skinning, morph targets and ownership, which read the final parts.
func MergeSculptMaterials(sc *sceneclothedit1.Scene, paint *scenesculpt.SculptPaint) {
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 {
		return
	}
	b := sc.Built
	d := b.Drawables[0]
	type key struct {
		mat   scenemodel.Material
		attrs scenelod.MeshAttrs
	}
	var groups [][]int
	index := map[key]int{}
	for i := range d.Parts {
		p := &d.Parts[i]
		k := key{p.Material, scenelod.PartAttrs(p)}
		g, ok := index[k]
		if !ok || !scenelod.MergeablePart(p) || !scenelod.MergeablePart(&d.Parts[groups[g][0]]) {
			g = len(groups)
			index[k] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], i)
	}
	names := paint.GLBMaterialNames
	if len(names) != len(d.Parts) {
		names = nil
	}
	if len(groups) < len(d.Parts) {
		parts := make([]scenemodel.Part, len(groups))
		var tags [][]int32
		var merged []string
		for g, members := range groups {
			src := make([]scenemodel.Part, len(members))
			for k, i := range members {
				src[k] = d.Parts[i]
			}
			parts[g] = scenelod.ConcatParts(src)
			if sc.SculptShellTags != nil {
				var t []int32
				for _, i := range members {
					t = append(t, sc.SculptShellTags[i]...)
				}
				tags = append(tags, t)
			}
			if names != nil {
				name := names[members[0]]
				if len(members) == len(d.Parts) {
					name = d.Object
				}
				merged = append(merged, name)
			}
		}
		scenesculpt.SetSculptParts(b, d, parts)
		if sc.SculptShellTags != nil {
			sc.SculptShellTags = tags
		}
		if names != nil {
			names = merged
			paint.GLBMaterialNames = merged
		}
	}
	if names != nil {
		sc.MaterialNames = make(map[uint32]string, len(names))
		for i, n := range names {
			sc.MaterialNames[d.Parts[i].MaterialID] = n
		}
	}
}
