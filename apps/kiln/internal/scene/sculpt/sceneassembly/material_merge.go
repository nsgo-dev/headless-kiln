package sceneassembly

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MergeAssemblyByMaterial merges, for every cad part of an assembly MergeAssemblyParts built that keeps mergeByMaterial on, the drawables of the part's CAD sub-parts into one drawable on the part's own node with one mesh primitive per material, so the part costs one draw call per material instead of one per sub-part. A sub-part merges only when it is a static rigid leaf directly under the part's node: an identity transform, visible and enabled, no children, no skin, morph targets, LODs or lightmap, and no later part attached to it; the others keep their nodes. The merged sub-parts' nodes leave the scene, so their names no longer resolve in the output. MaterialIDs must already be shared by identical materials, as MergeAssemblyParts shares them.
func MergeAssemblyByMaterial(sc *sceneclothedit1.Scene, parts []AssemblyPart) {
	if sc == nil || sc.Built == nil {
		return
	}
	b := sc.Built
	attached := map[string]bool{}
	for _, p := range parts {
		if p.AttachTo != "" {
			attached[p.AttachTo] = true
		}
	}
	byNode := make(map[*scene3d.Node]*scenemodel.Drawable, len(b.Drawables))
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			byNode[d.Node] = d
		}
	}
	// replace maps the first drawable a merge consumed to the merged drawable taking its place; the other consumed drawables map to nil.
	replace := map[*scenemodel.Drawable]*scenemodel.Drawable{}
	for _, p := range parts {
		if p.CAD == "" || p.ReferenceOnly || (p.MergeByMaterial != nil && !*p.MergeByMaterial) {
			continue
		}
		pn := b.Objects[p.ID]
		if pn == nil || byNode[pn] != nil {
			continue
		}
		var src []*scenemodel.Drawable
		for _, ch := range pn.Children() {
			if d := byNode[ch]; d != nil && scenelod.MergeableLeaf(ch, d, attached) && (len(src) == 0 || scenelod.SameDrawSettings(src[0], d)) {
				src = append(src, d)
			}
		}
		if len(src) < 2 {
			continue
		}
		md := &scenemodel.Drawable{Node: pn, Object: p.ID, Shadow: src[0].Shadow, VisibilityRange: src[0].VisibilityRange, ExtraCullMargin: src[0].ExtraCullMargin, SkipOcclusion: src[0].SkipOcclusion}
		type key struct {
			id    uint32
			attrs scenelod.MeshAttrs
		}
		index := map[key]int{}
		var groups [][]scenemodel.Part
		bounds := math3d.AABBEmpty()
		for _, d := range src {
			for pi := range d.Parts {
				pp := &d.Parts[pi]
				k := key{pp.MaterialID, scenelod.PartAttrs(pp)}
				g, ok := index[k]
				if !ok {
					g = len(groups)
					index[k] = g
					groups = append(groups, nil)
				}
				groups[g] = append(groups[g], *pp)
			}
			bounds = bounds.Union(d.Node.LocalBounds)
		}
		for _, g := range groups {
			md.Parts = append(md.Parts, scenelod.ConcatParts(g))
		}
		pn.SetLocalBounds(bounds)
		for i, d := range src {
			if i == 0 {
				replace[d] = md
			} else {
				replace[d] = nil
			}
			for name, n := range b.Objects {
				if n == d.Node {
					delete(b.Objects, name)
				}
			}
			d.Node.Detach(false)
		}
	}
	if len(replace) == 0 {
		return
	}
	out := b.Drawables[:0]
	for _, d := range b.Drawables {
		if md, ok := replace[d]; ok {
			if md != nil {
				out = append(out, md)
			}
			continue
		}
		out = append(out, d)
	}
	b.Drawables = out
	var next uint32 = 1
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			d.Parts[pi].MeshID = next
			next++
		}
	}
	b.Meshes = int(next - 1)
}
