package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// meshAttrs records which optional attributes a part's mesh carries, since only parts carrying the same ones concatenate into one mesh.
type meshAttrs struct {
	normals, uvs, uv2s, tangents, colors, linear, vertexColors bool
}

func partAttrs(p *scenemodel.Part) meshAttrs {
	m := p.Mesh
	return meshAttrs{len(m.Normals) > 0, len(m.UVs) > 0, len(m.UV2s) > 0, len(m.Tangents) > 0, len(m.Colors) > 0, len(m.LinearColors) > 0, len(p.VertexColors) > 0}
}

// mergeablePart reports whether p is a rigid part with one detail level and no lightmap, the only parts whose meshes concatenate without losing anything.
func mergeablePart(p *scenemodel.Part) bool {
	return p.Skin == nil && len(p.LODs) == 0 && p.Lightmap == nil
}

// concatParts appends the meshes of parts, which carry the same attributes, into the first's copy, offsetting each one's indices past the vertices before it, so the result draws the same triangles from the same vertices in the same order.
func concatParts(parts []scenemodel.Part) scenemodel.Part {
	out := parts[0]
	var m render3d.Mesh
	var vc []math3d.Vec4
	for i := range parts {
		p := &parts[i]
		base := uint32(len(m.Positions))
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

// MergeSculptMaterials merges the parts of a painted sculpt, PaintSculpt's one drawable, whose materials have become identical, as every part's do once its colours, ORM and normals are baked into one shared atlas, so the sculpt draws one mesh primitive per distinct material instead of one per declared material. A merged part holds its parts' triangles and vertices in order, so it draws what they drew. paint.GLBMaterialNames, when set, becomes one name per remaining part: its material's when it merged one, the object's when it merged every part, and else its first material's. sc.MaterialNames then names each part's material. It runs after the maps are baked and before skinning, morph targets and ownership, which read the final parts.
func MergeSculptMaterials(sc *Scene, paint *SculptPaint) {
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 {
		return
	}
	b := sc.Built
	d := b.Drawables[0]
	type key struct {
		mat   scenemodel.Material
		attrs meshAttrs
	}
	var groups [][]int
	index := map[key]int{}
	for i := range d.Parts {
		p := &d.Parts[i]
		k := key{p.Material, partAttrs(p)}
		g, ok := index[k]
		if !ok || !mergeablePart(p) || !mergeablePart(&d.Parts[groups[g][0]]) {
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
			parts[g] = concatParts(src)
			if sc.sculptShellTags != nil {
				var t []int32
				for _, i := range members {
					t = append(t, sc.sculptShellTags[i]...)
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
		setSculptParts(b, d, parts)
		if sc.sculptShellTags != nil {
			sc.sculptShellTags = tags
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

// MergeAssemblyByMaterial merges, for every cad part of an assembly MergeAssemblyParts built that keeps mergeByMaterial on, the drawables of the part's CAD sub-parts into one drawable on the part's own node with one mesh primitive per material, so the part costs one draw call per material instead of one per sub-part. A sub-part merges only when it is a static rigid leaf directly under the part's node: an identity transform, visible and enabled, no children, no skin, morph targets, LODs or lightmap, and no later part attached to it; the others keep their nodes. The merged sub-parts' nodes leave the scene, so their names no longer resolve in the output. MaterialIDs must already be shared by identical materials, as MergeAssemblyParts shares them.
func MergeAssemblyByMaterial(sc *Scene, parts []AssemblyPart) {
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
			if d := byNode[ch]; d != nil && mergeableLeaf(ch, d, attached) && (len(src) == 0 || sameDrawSettings(src[0], d)) {
				src = append(src, d)
			}
		}
		if len(src) < 2 {
			continue
		}
		md := &scenemodel.Drawable{Node: pn, Object: p.ID, Shadow: src[0].Shadow, VisibilityRange: src[0].VisibilityRange, ExtraCullMargin: src[0].ExtraCullMargin, SkipOcclusion: src[0].SkipOcclusion}
		type key struct {
			id    uint32
			attrs meshAttrs
		}
		index := map[key]int{}
		var groups [][]scenemodel.Part
		bounds := math3d.AABBEmpty()
		for _, d := range src {
			for pi := range d.Parts {
				pp := &d.Parts[pi]
				k := key{pp.MaterialID, partAttrs(pp)}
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
			md.Parts = append(md.Parts, concatParts(g))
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

// mergeableLeaf reports whether d, drawn at n, is a static rigid leaf whose node may leave the scene: identity transform, visible and enabled, no children, not an attachTo target, and no skin, morph targets, LODs or lightmap.
func mergeableLeaf(n *scene3d.Node, d *scenemodel.Drawable, attached map[string]bool) bool {
	if len(n.Children()) > 0 || n.Local != math3d.TransformIdentity() || !n.Visible || !n.Enabled || attached[n.Name] {
		return false
	}
	if d.Skin != nil || d.MorphTargetNames() != nil {
		return false
	}
	for pi := range d.Parts {
		if !mergeablePart(&d.Parts[pi]) {
			return false
		}
	}
	return true
}

// sameDrawSettings reports whether a and b are drawn alike apart from their parts, so one drawable can stand for both.
func sameDrawSettings(a, b *scenemodel.Drawable) bool {
	return a.Shadow == b.Shadow && a.VisibilityRange == b.VisibilityRange && a.ExtraCullMargin == b.ExtraCullMargin && a.SkipOcclusion == b.SkipOcclusion
}

// NameGLBMaterials renames every material of glb that NSGo Game's ExportGLB named "material_<id>" to names[id], adding a ".001", ".002", ... suffix, as the exporter does, when an earlier material already has the name, and repacks the binary glTF. ExportGLB gives that name to every material it did not load from a file (materialExportName in pkg/scenemodel/export_glb.go), and scenemodel.Part carries no material name for Kiln to give it instead; materials without an entry in names keep theirs.
func NameGLBMaterials(glb []byte, names map[uint32]string) ([]byte, error) {
	if len(names) == 0 {
		return glb, nil
	}
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("name glb materials: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("name glb materials: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) {
			return nil, errors.New("name glb materials: truncated BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("name glb materials: %w", err)
	}
	if doc["materials"] == nil {
		return glb, nil
	}
	var materials []map[string]json.RawMessage
	if err := json.Unmarshal(doc["materials"], &materials); err != nil {
		return nil, fmt.Errorf("name glb materials: materials: %w", err)
	}
	current := make([]string, len(materials))
	for i, m := range materials {
		if raw, ok := m["name"]; ok {
			if err := json.Unmarshal(raw, &current[i]); err != nil {
				return nil, fmt.Errorf("name glb materials: material %d name: %w", i, err)
			}
		}
	}
	rename := make([]string, len(materials))
	taken := map[string]bool{}
	for i, n := range current {
		if id, err := strconv.ParseUint(strings.TrimPrefix(n, "material_"), 10, 32); err == nil && strings.HasPrefix(n, "material_") {
			if name, ok := names[uint32(id)]; ok && name != "" {
				rename[i] = name
				continue
			}
		}
		taken[n] = true
	}
	changed := false
	for i, name := range rename {
		if name == "" {
			continue
		}
		unique := name
		for k := 1; taken[unique]; k++ {
			unique = fmt.Sprintf("%s.%03d", name, k)
		}
		taken[unique] = true
		nb, err := json.Marshal(unique)
		if err != nil {
			return nil, err
		}
		materials[i]["name"] = nb
		changed = true
	}
	if !changed {
		return glb, nil
	}
	mb, err := json.Marshal(materials)
	if err != nil {
		return nil, err
	}
	doc["materials"] = mb
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return packGLB(jb, bin), nil
}
