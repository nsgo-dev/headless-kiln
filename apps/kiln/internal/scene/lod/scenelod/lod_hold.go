package scenelod

import (
	"encoding/json"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// partLODsHold reports whether NSGo Game loads levels, the nodes of g that draw the coarser levels of node finest, into Part.LODs and writes them back as the file has them. children lists a node's children less the face decals UnpackGLBLODs takes from under it. NSGo Game leaves out a level it cannot pose with the finest one's skin (https://github.com/nsgo-dev/nsgo-game/issues/5159), and a PartLOD has room for a level's geometry, material and morph targets alone: not for a place, children, extras, clip channels, material variants or lines and points of its own, nor for names other than the _LOD<n> ones the exporter gives.
func partLODsHold(g *gltf.Document, finest int, levels []int, children func(int) []int) bool {
	f := &g.Nodes[finest]
	if f.Mesh < 0 || f.Mesh >= len(g.Meshes) || f.Instances != nil {
		return false
	}
	fm := &g.Meshes[f.Mesh]
	if !plainPrimitives(fm) {
		return false
	}
	targets := fm.MorphTargetNames()
	for k, ni := range levels {
		n := &g.Nodes[ni]
		if n.Mesh < 0 || n.Mesh >= len(g.Meshes) || n.Instances != nil || n.Camera >= 0 || n.Light >= 0 || n.Hidden != f.Hidden || n.LocalMatrix != f.LocalMatrix || len(children(ni)) > 0 || !onlyKey(n.Extras, "MSFT_screencoverage") {
			return false
		}
		m := &g.Meshes[n.Mesh]
		if !plainPrimitives(m) || !onlyKey(m.Extras, "targetNames") || meshName(m, n) != lodLevelNodeName(meshName(fm, f), k+1) {
			return false
		}
		if names := m.MorphTargetNames(); len(names) > 0 && !slices.Equal(names, targets) {
			return false
		}
		if !levelSkinHolds(g, f, n) {
			return false
		}
		for ai := range g.Animations {
			if slices.ContainsFunc(g.Animations[ai].Channels, func(ch gltf.AnimationChannel) bool { return ch.TargetNode == ni }) {
				return false
			}
		}
	}
	return true
}

// plainPrimitives reports whether m draws only triangles, without KHR_materials_variants mappings.
func plainPrimitives(m *gltf.Mesh) bool {
	return !slices.ContainsFunc(m.Primitives, func(p gltf.Primitive) bool {
		return p.Mode != gltf.ModeTriangles && p.Mode != gltf.ModeTriangleStrip && p.Mode != gltf.ModeTriangleFan || len(p.VariantMappings) > 0
	})
}

// meshName is the name the exporter writes m, drawn by n, with.
func meshName(m *gltf.Mesh, n *gltf.Node) string {
	if m.Name != "" {
		return m.Name
	}
	return n.Name
}

// onlyKey reports whether extras holds nothing but key.
func onlyKey(extras json.RawMessage, key string) bool {
	if len(extras) == 0 {
		return true
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(extras, &obj) != nil {
		return false
	}
	delete(obj, key)
	return len(obj) == 0
}

// levelSkinHolds reports whether n, a coarser level of node f of g, is rigid as f is, or is skinned to joints f's skin binds the same way, under the name the exporter gives a skin of fewer joints.
func levelSkinHolds(g *gltf.Document, f, n *gltf.Node) bool {
	if f.Skin < 0 || n.Skin < 0 {
		return f.Skin < 0 && n.Skin < 0
	}
	if f.Skin >= len(g.Skins) || n.Skin >= len(g.Skins) {
		return false
	}
	rigid := func(p gltf.Primitive) bool { return len(p.Joints0) != len(p.Positions) }
	if slices.ContainsFunc(g.Meshes[f.Mesh].Primitives, rigid) || slices.ContainsFunc(g.Meshes[n.Mesh].Primitives, rigid) {
		return false
	}
	if f.Skin == n.Skin {
		return true
	}
	full, sub := &g.Skins[f.Skin], &g.Skins[n.Skin]
	base := func(name string) string {
		if b, _, ok := gltf.ParseLODNodeName(name); ok {
			return b
		}
		return name
	}
	if base(full.Name) != base(sub.Name) {
		return false
	}
	bind := func(s *gltf.Skin, i int) [16]float32 {
		if i < len(s.InverseBindMatrices) {
			return s.InverseBindMatrices[i]
		}
		return [16]float32{0: 1, 5: 1, 10: 1, 15: 1}
	}
	for i, j := range sub.Joints {
		at := slices.Index(full.Joints, j)
		if at < 0 {
			return false
		}
		a, b := bind(sub, i), bind(full, at)
		for e := range a {
			// NSGo Game's own tolerance for a bind pose to be the same (matchLODSkins).
			if d := math.Abs(float64(a[e] - b[e])); d > 1e-4*max(1, math.Abs(float64(a[e])), math.Abs(float64(b[e]))) {
				return false
			}
		}
	}
	return true
}
