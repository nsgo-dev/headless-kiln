package sceneimport

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// skinNest is a skinned mesh object that keeps its node: name is the object's name, and parents are the names of its node's ancestors, nearest first.
type skinNest struct {
	name    string
	parents []string
}

// nestSkins puts each skinned mesh node of glb that nests names back where Blender's glTF exporter writes it, observed through its output: under its object's name, as a child of its nearest exported ancestor, with an identity transform that glTF 2.0 ignores on a skinned mesh node anyway. NSGo Game's ExportGLB writes every glTF-style skinned mesh as a scene root, and splits one that animation channels, children, a camera or a joint role keep in the hierarchy into an identity root carrying the mesh and a "_transform" node carrying the rest, even when its only channels are morph weights (https://github.com/nsgo-dev/nsgo-game/issues/4971); nestSkins joins the two again on the "_transform" node, renamed after the object, dropping its transform when it has no children and is no joint. A name glb holds more than once is left alone.
func nestSkins(glb []byte, nests []skinNest) ([]byte, error) {
	if len(nests) == 0 {
		return glb, nil
	}
	g, err := splitGLB(glb)
	if err != nil {
		return nil, err
	}
	var nodes []map[string]json.RawMessage
	var scenes, skins, anims []map[string]json.RawMessage
	for key, dst := range map[string]any{"nodes": &nodes, "scenes": &scenes, "skins": &skins, "animations": &anims} {
		if raw, ok := g.doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("GLB %s: %w", key, err)
			}
		}
	}
	byName := map[string][]int{}
	parent := make([]int, len(nodes))
	children := make([][]int, len(nodes))
	for i := range parent {
		parent[i] = -1
	}
	for i, n := range nodes {
		var name string
		if json.Unmarshal(n["name"], &name) == nil {
			byName[name] = append(byName[name], i)
		}
		if raw, ok := n["children"]; ok {
			if err := json.Unmarshal(raw, &children[i]); err != nil {
				return nil, fmt.Errorf("GLB node %d children: %w", i, err)
			}
			for _, c := range children[i] {
				if c >= 0 && c < len(nodes) {
					parent[c] = i
				}
			}
		}
	}
	joint := map[int]bool{}
	for _, s := range skins {
		var js []int
		_ = json.Unmarshal(s["joints"], &js)
		for _, j := range js {
			joint[j] = true
		}
		var sk int
		if json.Unmarshal(s["skeleton"], &sk) == nil {
			joint[sk] = true
		}
	}
	unique := func(name string) int {
		if is := byName[name]; len(is) == 1 {
			return is[0]
		}
		return -1
	}
	// into maps a mesh node ExportGLB split off to the node it joins again; moved records a root mesh node and its new parent.
	into := map[int]int{}
	moved := map[int]int{}
	for _, ns := range nests {
		m := unique(ns.name)
		if m < 0 || parent[m] >= 0 || nodes[m]["skin"] == nil || nodes[m]["mesh"] == nil {
			continue
		}
		if t := unique(ns.name + "_transform"); t >= 0 && nodes[t]["mesh"] == nil {
			for k, v := range nodes[m] {
				switch k {
				case "name", "children", "translation", "rotation", "scale", "matrix":
				default:
					nodes[t][k] = v
				}
			}
			nodes[t]["name"] = nodes[m]["name"]
			if len(children[t]) == 0 && !joint[t] {
				for _, k := range []string{"translation", "rotation", "scale", "matrix"} {
					delete(nodes[t], k)
				}
			}
			into[m] = t
			continue
		}
		for _, p := range ns.parents {
			if pi := unique(p); pi >= 0 && pi != m {
				moved[m] = pi
				break
			}
		}
	}
	if len(into) == 0 && len(moved) == 0 {
		return glb, nil
	}
	for m, p := range moved {
		children[p] = append(children[p], m)
	}
	// Every node but the joined mesh nodes keeps its order; a reference to a joined one goes to the node it joined.
	remap := make([]int, len(nodes))
	var kept []map[string]json.RawMessage
	for i := range nodes {
		if _, gone := into[i]; gone {
			continue
		}
		remap[i] = len(kept)
		kept = append(kept, nodes[i])
	}
	for m, t := range into {
		remap[m] = remap[t]
	}
	ref := func(i int) int {
		if i >= 0 && i < len(remap) {
			return remap[i]
		}
		return i
	}
	for i := range nodes {
		if _, gone := into[i]; gone || len(children[i]) == 0 {
			continue
		}
		cs := make([]int, 0, len(children[i]))
		for _, c := range children[i] {
			cs = append(cs, ref(c))
		}
		raw, err := json.Marshal(cs)
		if err != nil {
			return nil, err
		}
		nodes[i]["children"] = raw
	}
	for si, s := range scenes {
		var roots []int
		if err := json.Unmarshal(s["nodes"], &roots); err != nil {
			continue
		}
		out := roots[:0]
		for _, r := range roots {
			_, gone := into[r]
			_, nested := moved[r]
			if !gone && !nested {
				out = append(out, ref(r))
			}
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return nil, err
		}
		scenes[si]["nodes"] = raw
	}
	for _, s := range skins {
		var js []int
		if json.Unmarshal(s["joints"], &js) == nil {
			for k := range js {
				js[k] = ref(js[k])
			}
			raw, err := json.Marshal(js)
			if err != nil {
				return nil, err
			}
			s["joints"] = raw
		}
		var sk int
		if json.Unmarshal(s["skeleton"], &sk) == nil {
			s["skeleton"] = json.RawMessage(strconv.Itoa(ref(sk)))
		}
	}
	for ai, a := range anims {
		var channels []map[string]json.RawMessage
		if err := json.Unmarshal(a["channels"], &channels); err != nil {
			return nil, fmt.Errorf("GLB animation %d channels: %w", ai, err)
		}
		for _, c := range channels {
			var target map[string]json.RawMessage
			if json.Unmarshal(c["target"], &target) != nil {
				continue
			}
			var n int
			if json.Unmarshal(target["node"], &n) != nil {
				continue
			}
			target["node"] = json.RawMessage(strconv.Itoa(ref(n)))
			raw, err := json.Marshal(target)
			if err != nil {
				return nil, err
			}
			c["target"] = raw
		}
		raw, err := json.Marshal(channels)
		if err != nil {
			return nil, err
		}
		a["channels"] = raw
	}
	for key, v := range map[string]any{"nodes": kept, "scenes": scenes, "skins": skins, "animations": anims} {
		if _, ok := g.doc[key]; !ok {
			continue
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		g.doc[key] = raw
	}
	return g.join()
}
