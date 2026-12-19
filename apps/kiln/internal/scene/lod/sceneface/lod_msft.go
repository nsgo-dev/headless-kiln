package sceneface

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WriteGLBMSFTLOD turns the <name>_LOD<n> nodes AddLODSiblings added to the binary glTF glb, for the finest-level nodes named in bases, into MSFT_lod alternates: each finest-level node lists its coarser levels in extensions.MSFT_lod.ids and their switching thresholds in extras.MSFT_screencoverage, and the coarser nodes leave the scene graph, so importers without MSFT_lod draw the finest level alone instead of every level on top of each other. levels is the chain's length and coverage the smallest share of the viewport height each level draws at, the coarsest 0. A node of bases whose level k is missing, such as one DropBlankLODSiblings removed, gets an empty <name>_LOD<k> node there and no further levels, so it draws nothing from that level on. Face decals beside the first drawable node, the body they lie on, become children of its levels instead, each level of the decals under the same level of the body (see GLBLODChain.Under), when the body's nodes place their children where the decals stood: the decals then switch with the body however small they are on screen, while NSGo Game, which draws no child of an alternate, switches the body and draws the finest decals at every distance.
func WriteGLBMSFTLOD(glb []byte, bases []string, levels int, coverage []float32) ([]byte, scenelod.GLBLODReport, error) {
	var rep scenelod.GLBLODReport
	if levels < 2 || len(coverage) != levels {
		return glb, rep, fmt.Errorf("msft_lod: %d thresholds for %d levels", len(coverage), levels)
	}
	doc, bin, err := scenelod.GlbParts(glb)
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
	if body := scenelod.FirstDrawableNode(scenes, nodes, scenelod.SceneIndex(doc), coarse); body >= 0 && len(levelsOf[body]) == levels-1 && scenelod.PlainTransform(nodes[body]) {
		plain := true
		for _, ni := range levelsOf[body] {
			plain = plain && scenelod.PlainTransform(nodes[ni])
		}
		for bi := range levelsOf {
			base := names[bi]
			if b, lv, ok := gltf.ParseLODNodeName(base); ok && lv == 0 {
				base = b
			}
			if plain && bi != body && parent[bi] == parent[body] && isCodeFaceName(base) {
				under[bi] = body
			}
		}
	}
	moved := map[int]bool{}
	adopt := map[int][]int{}
	for _, bi := range slices.Sorted(maps.Keys(levelsOf)) {
		c := scenelod.GLBLODChain{Node: names[bi]}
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
				name := scenelod.LodName(names[bi], lv)
				if b, l0, ok := gltf.ParseLODNodeName(names[bi]); ok && l0 == 0 {
					name = scenelod.LodName(b, lv)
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
		if err := scenelod.SetNodeLOD(nodes[bi], ids, cov); err != nil {
			return nil, rep, fmt.Errorf("msft_lod: node %q: %w", names[bi], err)
		}
		rep.Chains = append(rep.Chains, c)
	}
	// The coarser levels leave every scene and parent, and the decals that switch with the body join its levels.
	for _, s := range scenes {
		if err := scenelod.DropIndices(s, "nodes", moved); err != nil {
			return nil, rep, fmt.Errorf("msft_lod: scene: %w", err)
		}
	}
	for i, n := range nodes {
		if err := scenelod.DropIndices(n, "children", moved); err != nil {
			return nil, rep, fmt.Errorf("msft_lod: node %q: %w", names[i], err)
		}
	}
	for _, p := range slices.Sorted(maps.Keys(adopt)) {
		if err := scenelod.AddChildren(nodes[p], adopt[p]); err != nil {
			return nil, rep, fmt.Errorf("msft_lod: node %q: %w", names[p], err)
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
	if err := scenelod.UseGLBExtension(doc, "MSFT_lod"); err != nil {
		return nil, rep, fmt.Errorf("msft_lod: %w", err)
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, rep, err
	}
	return scenecore1.PackGLB(jb, bin), rep, nil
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

// BlankDrawable reports whether d draws nothing at rest, which DropBlankLODSiblings drops from a coarser level, and its triangles and vertices. A morph target that could open a triangle keeps it unless withoutShapes says the level will lose its targets to DropLODMorphs, which leaves face decals theirs.
func BlankDrawable(d *scenemodel.Drawable, withoutShapes bool) (tris, verts int, blank bool) {
	if d == nil || d.Node == nil || len(d.Parts) == 0 {
		return 0, 0, false
	}
	withoutShapes = withoutShapes && !keepsLODShapes(d)
	if (!withoutShapes && len(d.MorphTargetNames()) > 0) || !scenelod.PartsBlank(d.Parts) {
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
