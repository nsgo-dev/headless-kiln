package scenelod

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// GLBLODChain is one node of a binary glTF whose coarser levels WriteGLBMSFTLOD made alternates of it.
type GLBLODChain struct {
	// Node is the finest level's node, which keeps its place in the scene.
	Node string `json:"node"`
	// Levels are the nodes of the coarser levels, coarsest last. The level after the last one, when Levels is shorter than the chain, draws nothing.
	Levels []string `json:"levels,omitempty"`
	// Dropped is the first level the node draws nothing at, or 0 when it draws at every level.
	Dropped int `json:"dropped,omitempty"`
	// Under is the node of the file's first drawable chain whose levels hold this chain's as children, so an MSFT_lod importer switches the two together: face decals lying on the body. Such a chain has no MSFT_lod of its own, and NSGo Game, which draws no child of an alternate, draws its finest level at every distance.
	Under string `json:"under,omitempty"`
}

// GLBLODReport is what WriteGLBMSFTLOD wrote.
type GLBLODReport struct {
	Chains []GLBLODChain
}

// setNodeLOD sets node's MSFT_lod extension to ids and its extras' MSFT_screencoverage to cov, keeping its other extensions and extras.
func SetNodeLOD(node map[string]json.RawMessage, ids []int, cov []float32) error {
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
func AddChildren(node map[string]json.RawMessage, add []int) error {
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
func PlainTransform(node map[string]json.RawMessage) bool {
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
func DropIndices(obj map[string]json.RawMessage, key string, drop map[int]bool) error {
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
func SceneIndex(doc map[string]json.RawMessage) int {
	s := 0
	if raw, ok := doc["scene"]; ok {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

// firstDrawableNode returns the first node with a mesh that draws, in the depth-first order NSGo Game builds the default scene in, passing over the nodes in skip, or -1.
func FirstDrawableNode(scenes []map[string]json.RawMessage, nodes []map[string]json.RawMessage, si int, skip map[int]bool) int {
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

// partsBlank reports whether no triangle of parts has area.
func PartsBlank(parts []scenemodel.Part) bool {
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
