package scene

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// GLBLODChain is one node of a binary glTF whose coarser levels WriteGLBMSFTLOD made alternates of it.
type GLBLODChain struct {
	// Node is the finest level's node, which keeps its place in the scene.
	Node string `json:"node"`
	// Levels are the nodes of the coarser levels, coarsest last. The level after the last one, when Levels is shorter than the chain, draws nothing.
	Levels []string `json:"levels,omitempty"`
	// Dropped is the first level the node draws nothing at, or 0 when it draws at every level.
	Dropped int `json:"dropped,omitempty"`
	// Under is the node of the file's first drawable chain whose levels hold this chain's as children, so an MSFT_lod importer switches the two together: face decals lying on the body. Such a chain has no MSFT_lod of its own, and NSGo Game, which switches the first drawable node's levels only, draws its finest level at every distance.
	Under string `json:"under,omitempty"`
}

// GLBLODReport is what WriteGLBMSFTLOD wrote.
type GLBLODReport struct {
	Chains []GLBLODChain
	// First indexes the chain of the first drawable node of the default scene, or is -1 when that node has no coarser levels. NSGo Game's import sidecar can name the levels of that node only.
	First int
}

// FirstChain is the chain of the file's first drawable node when it draws at every level, the one chain NSGo Game's import sidecar can name, or nil.
func (r GLBLODReport) FirstChain() *GLBLODChain {
	if r.First < 0 || r.First >= len(r.Chains) || r.Chains[r.First].Dropped > 0 {
		return nil
	}
	return &r.Chains[r.First]
}

// WriteGLBMSFTLOD turns the <name>_LOD<n> nodes AddLODSiblings added to the binary glTF glb, for the finest-level nodes named in bases, into MSFT_lod alternates: each finest-level node lists its coarser levels in extensions.MSFT_lod.ids and their switching thresholds in extras.MSFT_screencoverage, and the coarser nodes leave the scene graph, so importers without MSFT_lod draw the finest level alone instead of every level on top of each other. levels is the chain's length and coverage the smallest share of the viewport height each level draws at, the coarsest 0. A node of bases whose level k is missing, such as one DropBlankLODSiblings removed, gets an empty <name>_LOD<k> node there and no further levels, so it draws nothing from that level on. Face decals beside the first drawable node, the body they lie on, become children of its levels instead, each level of the decals under the same level of the body (see GLBLODChain.Under), when the body's nodes place their children where the decals stood: the decals then switch with the body however small they are on screen, while NSGo Game, which reads only the first drawable node's levels (https://github.com/nsgo-dev/nsgo-game/issues/3918), switches the body and draws the finest decals at every distance.
func WriteGLBMSFTLOD(glb []byte, bases []string, levels int, coverage []float32) ([]byte, GLBLODReport, error) {
	rep := GLBLODReport{First: -1}
	if levels < 2 || len(coverage) != levels {
		return glb, rep, fmt.Errorf("msft_lod: %d thresholds for %d levels", len(coverage), levels)
	}
	doc, bin, err := glbParts(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("msft_lod: %w", err)
	}
	var nodes []map[string]json.RawMessage
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, rep, fmt.Errorf("msft_lod: nodes: %w", err)
		}
	}
	names := make([]string, len(nodes))
	parent := make([]int, len(nodes))
	for i, n := range nodes {
		parent[i] = -1
		if raw, ok := n["name"]; ok {
			_ = json.Unmarshal(raw, &names[i])
		}
	}
	for i, n := range nodes {
		var children []int
		if raw, ok := n["children"]; ok {
			if err := json.Unmarshal(raw, &children); err != nil {
				return nil, rep, fmt.Errorf("msft_lod: node %q: children: %w", names[i], err)
			}
		}
		for _, c := range children {
			if c >= 0 && c < len(nodes) {
				parent[c] = i
			}
		}
	}
	// A level is a sibling of its finest node, as AddLODSiblings made it, so the pair is looked up under the same parent: a name may repeat under another one.
	type key struct {
		parent int
		name   string
	}
	want := map[string]bool{}
	for _, name := range bases {
		want[name] = true
	}
	// levelsOf maps each finest-level node of bases to its coarser nodes by level, found under the name without a _LOD0 suffix the finest one may carry.
	levelsOf := map[int]map[int]int{}
	byBase := map[key]int{}
	for i, name := range names {
		if !want[name] {
			continue
		}
		if _, ok := byBase[key{parent[i], name}]; ok {
			continue
		}
		levelsOf[i] = map[int]int{}
		if b, lv, ok := gltf.ParseLODNodeName(name); ok && lv == 0 {
			name = b
		}
		byBase[key{parent[i], name}] = i
	}
	for i, name := range names {
		base, lv, ok := gltf.ParseLODNodeName(name)
		if !ok || lv == 0 || lv >= levels {
			continue
		}
		if bi, ok := byBase[key{parent[i], base}]; ok && bi != i {
			levelsOf[bi][lv] = i
		}
	}
	if len(levelsOf) == 0 {
		return glb, rep, nil
	}
	var scenes []map[string]json.RawMessage
	if raw, ok := doc["scenes"]; ok {
		if err := json.Unmarshal(raw, &scenes); err != nil {
			return nil, rep, fmt.Errorf("msft_lod: scenes: %w", err)
		}
	}
	coarse := map[int]bool{}
	for _, lv := range levelsOf {
		for _, ni := range lv {
			coarse[ni] = true
		}
	}
	// under maps the face decals that switch with the body to the body: the first drawable node, whose every level is there, beside them, and that places its children as their parent does.
	under := map[int]int{}
	if body := firstDrawableNode(scenes, nodes, sceneIndex(doc), coarse); body >= 0 && len(levelsOf[body]) == levels-1 && plainTransform(nodes[body]) {
		plain := true
		for _, ni := range levelsOf[body] {
			plain = plain && plainTransform(nodes[ni])
		}
		for bi := range levelsOf {
			base := names[bi]
			if b, lv, ok := gltf.ParseLODNodeName(base); ok && lv == 0 {
				base = b
			}
			if plain && bi != body && parent[bi] == parent[body] && isFaceDecalsName(base) {
				under[bi] = body
			}
		}
	}
	moved := map[int]bool{}
	adopt := map[int][]int{}
	chainOf := map[int]int{}
	for _, bi := range slices.Sorted(maps.Keys(levelsOf)) {
		c := GLBLODChain{Node: names[bi]}
		if body, ok := under[bi]; ok {
			c.Under = names[body]
			moved[bi] = true
			adopt[body] = append(adopt[body], bi)
			for lv := 1; lv < levels; lv++ {
				ni, ok := levelsOf[bi][lv]
				if !ok {
					c.Dropped = lv
					break
				}
				c.Levels = append(c.Levels, names[ni])
				adopt[levelsOf[body][lv]] = append(adopt[levelsOf[body][lv]], ni)
			}
			for _, ni := range levelsOf[bi] {
				moved[ni] = true
			}
			chainOf[bi] = len(rep.Chains)
			rep.Chains = append(rep.Chains, c)
			continue
		}
		var ids []int
		cov := []float32{coverage[0]}
		for lv := 1; lv < levels; lv++ {
			ni, ok := levelsOf[bi][lv]
			if !ok {
				// Nothing draws at lv: an empty node stands for the level, drawn down to any size.
				ni = len(nodes)
				name := lodName(names[bi], lv)
				if b, l0, ok := gltf.ParseLODNodeName(names[bi]); ok && l0 == 0 {
					name = lodName(b, lv)
				}
				raw, _ := json.Marshal(name)
				nodes = append(nodes, map[string]json.RawMessage{"name": raw})
				names = append(names, name)
				ids = append(ids, ni)
				cov = append(cov, 0)
				c.Dropped = lv
				break
			}
			ids = append(ids, ni)
			cov = append(cov, coverage[lv])
			c.Levels = append(c.Levels, names[ni])
			moved[ni] = true
		}
		// Levels past the one a node stops drawing at leave the file's scene too, unreferenced.
		for lv, ni := range levelsOf[bi] {
			if c.Dropped > 0 && lv > c.Dropped {
				moved[ni] = true
			}
		}
		if err := setNodeLOD(nodes[bi], ids, cov); err != nil {
			return nil, rep, fmt.Errorf("msft_lod: node %q: %w", names[bi], err)
		}
		chainOf[bi] = len(rep.Chains)
		rep.Chains = append(rep.Chains, c)
	}
	// The coarser levels leave every scene and parent, and the decals that switch with the body join its levels.
	for _, s := range scenes {
		if err := dropIndices(s, "nodes", moved); err != nil {
			return nil, rep, fmt.Errorf("msft_lod: scene: %w", err)
		}
	}
	for i, n := range nodes {
		if err := dropIndices(n, "children", moved); err != nil {
			return nil, rep, fmt.Errorf("msft_lod: node %q: %w", names[i], err)
		}
	}
	for _, p := range slices.Sorted(maps.Keys(adopt)) {
		if err := addChildren(nodes[p], adopt[p]); err != nil {
			return nil, rep, fmt.Errorf("msft_lod: node %q: %w", names[p], err)
		}
	}
	if first := firstDrawableNode(scenes, nodes, sceneIndex(doc), nil); first >= 0 {
		if ci, ok := chainOf[first]; ok {
			rep.First = ci
		}
	}
	if doc["nodes"], err = json.Marshal(nodes); err != nil {
		return nil, rep, err
	}
	if scenes != nil {
		if doc["scenes"], err = json.Marshal(scenes); err != nil {
			return nil, rep, err
		}
	}
	if err := useGLBExtension(doc, "MSFT_lod"); err != nil {
		return nil, rep, fmt.Errorf("msft_lod: %w", err)
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, rep, err
	}
	return packGLB(jb, bin), rep, nil
}

// setNodeLOD sets node's MSFT_lod extension to ids and its extras' MSFT_screencoverage to cov, keeping its other extensions and extras.
func setNodeLOD(node map[string]json.RawMessage, ids []int, cov []float32) error {
	exts := map[string]json.RawMessage{}
	if raw, ok := node["extensions"]; ok {
		if err := json.Unmarshal(raw, &exts); err != nil {
			return fmt.Errorf("extensions: %w", err)
		}
	}
	var err error
	if exts["MSFT_lod"], err = json.Marshal(map[string][]int{"ids": ids}); err != nil {
		return err
	}
	if node["extensions"], err = json.Marshal(exts); err != nil {
		return err
	}
	extras := map[string]json.RawMessage{}
	if raw, ok := node["extras"]; ok {
		if json.Unmarshal(raw, &extras) != nil {
			return fmt.Errorf("extras are not an object")
		}
	}
	rounded := make([]float64, len(cov))
	for i, c := range cov {
		rounded[i] = math.Round(float64(c)*1e6) / 1e6
	}
	if extras["MSFT_screencoverage"], err = json.Marshal(rounded); err != nil {
		return err
	}
	node["extras"], err = json.Marshal(extras)
	return err
}

// addChildren appends the nodes add to node's children.
func addChildren(node map[string]json.RawMessage, add []int) error {
	var children []int
	if raw, ok := node["children"]; ok {
		if err := json.Unmarshal(raw, &children); err != nil {
			return fmt.Errorf("children: %w", err)
		}
	}
	var err error
	node["children"], err = json.Marshal(append(children, add...))
	return err
}

// plainTransform reports whether node places its children where its parent does: it sets no matrix, translation, rotation or scale other than the identity.
func plainTransform(node map[string]json.RawMessage) bool {
	for key, want := range map[string][]float64{
		"matrix":      {1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1},
		"translation": {0, 0, 0},
		"rotation":    {0, 0, 0, 1},
		"scale":       {1, 1, 1},
	} {
		raw, ok := node[key]
		if !ok {
			continue
		}
		var got []float64
		if json.Unmarshal(raw, &got) != nil || !slices.Equal(got, want) {
			return false
		}
	}
	return true
}

// dropIndices removes the indices in drop from the integer array obj[key], leaving obj without the key when none remain.
func dropIndices(obj map[string]json.RawMessage, key string, drop map[int]bool) error {
	raw, ok := obj[key]
	if !ok {
		return nil
	}
	var idx []int
	if err := json.Unmarshal(raw, &idx); err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	kept := slices.DeleteFunc(idx, func(i int) bool { return drop[i] })
	if len(kept) == 0 && key == "children" {
		delete(obj, key)
		return nil
	}
	var err error
	obj[key], err = json.Marshal(kept)
	return err
}

// sceneIndex is the file's default scene, 0 when it names none.
func sceneIndex(doc map[string]json.RawMessage) int {
	s := 0
	if raw, ok := doc["scene"]; ok {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

// firstDrawableNode returns the first node with a mesh that draws, in the depth-first order NSGo Game builds the default scene in, passing over the nodes in skip, or -1.
func firstDrawableNode(scenes []map[string]json.RawMessage, nodes []map[string]json.RawMessage, si int, skip map[int]bool) int {
	if si < 0 || si >= len(scenes) {
		return -1
	}
	var roots []int
	if raw, ok := scenes[si]["nodes"]; ok {
		_ = json.Unmarshal(raw, &roots)
	}
	seen := map[int]bool{}
	var walk func(i int) int
	walk = func(i int) int {
		if i < 0 || i >= len(nodes) || seen[i] {
			return -1
		}
		seen[i] = true
		n := nodes[i]
		gn := gltf.Node{Mesh: -1}
		if raw, ok := n["mesh"]; ok {
			_ = json.Unmarshal(raw, &gn.Mesh)
		}
		if raw, ok := n["name"]; ok {
			_ = json.Unmarshal(raw, &gn.Name)
		}
		gn.Extras = n["extras"]
		if gn.IsDrawable() && !skip[i] {
			return i
		}
		var children []int
		if raw, ok := n["children"]; ok {
			_ = json.Unmarshal(raw, &children)
		}
		for _, c := range children {
			if f := walk(c); f >= 0 {
				return f
			}
		}
		return -1
	}
	for _, r := range roots {
		if f := walk(r); f >= 0 {
			return f
		}
	}
	return -1
}

// DropBlankLODSiblings removes the LOD siblings among b.Drawables[from:], as AddLODSiblings added them, that draw nothing: no triangle has area at rest and no morph target can open one, such as face decals folded away until an expression opens them once DropLODMorphs took their shapes. It returns the names of the nodes it removed; the function AddLODSiblings returned still removes the rest.
func DropBlankLODSiblings(b *scenemodel.Built, from int) []string {
	if b == nil || from >= len(b.Drawables) {
		return nil
	}
	var dropped []string
	kept := b.Drawables[:from]
	for _, d := range b.Drawables[from:] {
		if _, _, blank := BlankDrawable(d, false); !blank {
			kept = append(kept, d)
			continue
		}
		if p := d.Node.Parent(); p != nil {
			p.RemoveChild(d.Node)
		}
		for k, n := range b.Objects {
			if n == d.Node {
				delete(b.Objects, k)
			}
		}
		dropped = append(dropped, d.Node.Name)
	}
	clear(b.Drawables[len(kept):])
	b.Drawables = kept
	return dropped
}

// BlankDrawable reports whether d draws nothing at rest, which DropBlankLODSiblings drops from a coarser level, and its triangles and vertices. A morph target that could open a triangle keeps it unless withoutShapes says the level will lose its targets to DropLODMorphs, which leaves face decals and the blinks and mouth shapes of every drawable.
func BlankDrawable(d *scenemodel.Drawable, withoutShapes bool) (tris, verts int, blank bool) {
	if d == nil || d.Node == nil || len(d.Parts) == 0 {
		return 0, 0, false
	}
	withoutShapes = withoutShapes && !keepsLODShapes(d)
	if (!withoutShapes && len(d.MorphTargetNames()) > 0) || !partsBlank(d.Parts) {
		return 0, 0, false
	}
	for _, p := range d.Parts {
		verts += len(p.Mesh.Positions)
		if len(p.Mesh.Indices) > 0 {
			tris += len(p.Mesh.Indices) / 3
		} else {
			tris += len(p.Mesh.Positions) / 3
		}
	}
	return tris, verts, true
}

// partsBlank reports whether no triangle of parts has area.
func partsBlank(parts []scenemodel.Part) bool {
	for _, p := range parts {
		m := p.Mesh
		tri := func(t int) [3]int {
			if len(m.Indices) > 0 {
				return [3]int{int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])}
			}
			return [3]int{3 * t, 3*t + 1, 3*t + 2}
		}
		n := len(m.Positions) / 3
		if len(m.Indices) > 0 {
			n = len(m.Indices) / 3
		}
		for t := range n {
			v := tri(t)
			a, b, c := m.Positions[v[0]], m.Positions[v[1]], m.Positions[v[2]]
			if b.Sub(a).Cross(c.Sub(a)).LenSq() > 1e-24 {
				return false
			}
		}
	}
	return true
}
