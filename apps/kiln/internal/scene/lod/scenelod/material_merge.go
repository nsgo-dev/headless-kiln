package scenelod

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// meshAttrs records which optional attributes a part's mesh carries, since only parts carrying the same ones concatenate into one mesh.
type MeshAttrs struct {
	normals, uvs, uv2s, tangents, colors, linear, vertexColors bool
}

func PartAttrs(p *scenemodel.Part) MeshAttrs {
	m := p.Mesh
	return MeshAttrs{len(m.Normals) > 0, len(m.UVs) > 0, len(m.UV2s) > 0, len(m.Tangents) > 0, len(m.Colors) > 0, len(m.LinearColors) > 0, len(p.VertexColors) > 0}
}

// mergeablePart reports whether p is a rigid part with one detail level and no lightmap, the only parts whose meshes concatenate without losing anything.
func MergeablePart(p *scenemodel.Part) bool {
	// Two coats of fur in one part would no longer be shells of one surface.
	return p.Skin == nil && len(p.LODs) == 0 && p.Lightmap == nil && furcoat.Shells(p) == 0
}

// concatParts appends the meshes of parts, which carry the same attributes, into the first's copy, offsetting each one's indices past the vertices before it, so the result draws the same triangles from the same vertices in the same order.
func ConcatParts(parts []scenemodel.Part) scenemodel.Part {
	out := parts[0]
	var m render3d.Mesh
	var vc []math3d.Vec4
	for i := range parts {
		p := &parts[i]
		base := uint32(len(m.Positions))
		m.Faces = meshfaces.Append(m.Faces, len(m.Indices)/3, p.Mesh.Faces, len(p.Mesh.Indices)/3)
		m.Positions = append(m.Positions, p.Mesh.Positions...)
		m.Normals = append(m.Normals, p.Mesh.Normals...)
		m.UVs = append(m.UVs, p.Mesh.UVs...)
		m.UV2s = append(m.UV2s, p.Mesh.UV2s...)
		m.Tangents = append(m.Tangents, p.Mesh.Tangents...)
		m.Colors = append(m.Colors, p.Mesh.Colors...)
		m.LinearColors = append(m.LinearColors, p.Mesh.LinearColors...)
		vc = append(vc, p.VertexColors...)
		for _, ix := range p.Mesh.Indices {
			m.Indices = append(m.Indices, base+ix)
		}
	}
	out.Mesh = m
	out.VertexColors = vc
	return out
}

// mergeableLeaf reports whether d, drawn at n, is a static rigid leaf whose node may leave the scene: identity transform, visible and enabled, no children, not an attachTo target, and no skin, morph targets, LODs or lightmap.
func MergeableLeaf(n *scene3d.Node, d *scenemodel.Drawable, attached map[string]bool) bool {
	if len(n.Children()) > 0 || n.Local != math3d.TransformIdentity() || !n.Visible || !n.Enabled || attached[n.Name] {
		return false
	}
	if d.Skin != nil || d.MorphTargetNames() != nil {
		return false
	}
	for pi := range d.Parts {
		if !MergeablePart(&d.Parts[pi]) {
			return false
		}
	}
	return true
}

// sameDrawSettings reports whether a and b are drawn alike apart from their parts, so one drawable can stand for both.
func SameDrawSettings(a, b *scenemodel.Drawable) bool {
	return a.Shadow == b.Shadow && a.VisibilityRange == b.VisibilityRange && a.ExtraCullMargin == b.ExtraCullMargin && a.SkipOcclusion == b.SkipOcclusion
}

// NameMaterials sets scenemodel.Material.Name, the name ExportGLB writes, on every part of b whose MaterialID names maps, so the materials Kiln builds in code, a CAD file's and a sculpt's, keep their own names in a .glb instead of "material_<id>"; ExportGLB adds a ".001", ".002", ... suffix to a name an earlier material already has. Parts without an entry keep theirs. It runs just before the export, after materials are merged by value.
func NameMaterials(b *scenemodel.Built, names map[uint32]string) {
	if b == nil || len(names) == 0 {
		return
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if n := names[d.Parts[pi].MaterialID]; n != "" {
				d.Parts[pi].Material.Name = n
			}
		}
	}
}
