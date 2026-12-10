package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// GLBColliderNode is one collision-only node to add to a binary glTF: its name carries the shape suffix NSGo Game's glTF loader reads (gltf.ParseNodeCollider), and its mesh, in the node's frame, gives the shape's extent.
type GLBColliderNode struct {
	Name string
	// Parent, when set, names the node the collider becomes a child of, such as the joint whose vertices it was fitted to, so it moves with that node; Translation and Rotation still place it in world space at rest. A name no node or several nodes carry leaves the collider at the root.
	Parent      string
	Translation [3]float64
	// Rotation is a unit quaternion x, y, z, w.
	Rotation  [4]float64
	Positions [][3]float32
	Indices   []uint32
}

// AppendGLBColliders adds nodes as root nodes of the binary glTF glb's default scene, or as children of their Parent, each with a mesh of its own and no material, leaving every other part of the file as it was.
func AppendGLBColliders(glb []byte, nodes []GLBColliderNode) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("append glb colliders: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("append glb colliders: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("append glb colliders: malformed BIN chunk")
		}
		bin = append([]byte(nil), rest[8:8+bLen]...)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("append glb colliders: %w", err)
	}
	var (
		buffers     []map[string]json.RawMessage
		bufferViews []json.RawMessage
		accessors   []json.RawMessage
		meshes      []json.RawMessage
		gnodes      []json.RawMessage
		scenes      []map[string]json.RawMessage
		sceneIdx    int
	)
	for key, dst := range map[string]any{"buffers": &buffers, "bufferViews": &bufferViews, "accessors": &accessors, "meshes": &meshes, "nodes": &gnodes, "scenes": &scenes, "scene": &sceneIdx} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("append glb colliders: %s: %w", key, err)
			}
		}
	}
	if len(buffers) == 0 {
		buffers = []map[string]json.RawMessage{{}}
	} else if _, external := buffers[0]["uri"]; external {
		return nil, errors.New("append glb colliders: the first buffer has a uri, so it is not the GLB's BIN chunk")
	}
	if len(scenes) == 0 {
		// A file without scenes shows every root node; give it one holding them so the colliders join them.
		root := map[int]bool{}
		for i := range gnodes {
			root[i] = true
		}
		for _, raw := range gnodes {
			var n struct {
				Children []int `json:"children"`
			}
			if err := json.Unmarshal(raw, &n); err == nil {
				for _, c := range n.Children {
					delete(root, c)
				}
			}
		}
		var roots []int
		for i := range gnodes {
			if root[i] {
				roots = append(roots, i)
			}
		}
		rb, _ := json.Marshal(roots)
		scenes = []map[string]json.RawMessage{{"nodes": rb}}
		sceneIdx = 0
	}
	if sceneIdx < 0 || sceneIdx >= len(scenes) {
		return nil, fmt.Errorf("append glb colliders: default scene %d is out of range", sceneIdx)
	}
	var sceneNodes []int
	if raw, ok := scenes[sceneIdx]["nodes"]; ok {
		if err := json.Unmarshal(raw, &sceneNodes); err != nil {
			return nil, fmt.Errorf("append glb colliders: scene nodes: %w", err)
		}
	}

	worldOf, err := glbNodeFrames(gnodes)
	if err != nil {
		return nil, fmt.Errorf("append glb colliders: %w", err)
	}
	byName := map[string][]int{}
	for i, raw := range gnodes {
		var n struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &n) == nil && n.Name != "" {
			byName[n.Name] = append(byName[n.Name], i)
		}
	}

	view := func(data []byte, target int) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		bin = append(bin, data...)
		bv, _ := json.Marshal(map[string]any{"buffer": 0, "byteOffset": off, "byteLength": len(data), "target": target})
		bufferViews = append(bufferViews, bv)
		return len(bufferViews) - 1
	}
	for _, n := range nodes {
		if len(n.Positions) == 0 || len(n.Indices) == 0 || len(n.Indices)%3 != 0 {
			return nil, fmt.Errorf("append glb colliders: %q has no triangles", n.Name)
		}
		pos := make([]byte, 0, 12*len(n.Positions))
		lo := [3]float32{float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(1))}
		hi := [3]float32{float32(math.Inf(-1)), float32(math.Inf(-1)), float32(math.Inf(-1))}
		for _, p := range n.Positions {
			for a := range 3 {
				pos = binary.LittleEndian.AppendUint32(pos, math.Float32bits(p[a]))
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
		idx := make([]byte, 0, 4*len(n.Indices))
		for _, i := range n.Indices {
			if int(i) >= len(n.Positions) {
				return nil, fmt.Errorf("append glb colliders: %q index %d is out of range", n.Name, i)
			}
			idx = binary.LittleEndian.AppendUint32(idx, i)
		}
		pa, _ := json.Marshal(map[string]any{"bufferView": view(pos, 34962), "componentType": 5126, "count": len(n.Positions), "type": "VEC3", "min": lo[:], "max": hi[:]})
		accessors = append(accessors, pa)
		ia, _ := json.Marshal(map[string]any{"bufferView": view(idx, 34963), "componentType": 5125, "count": len(n.Indices), "type": "SCALAR"})
		accessors = append(accessors, ia)
		mb, _ := json.Marshal(map[string]any{
			"name":       n.Name,
			"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": len(accessors) - 2}, "indices": len(accessors) - 1, "mode": 4}},
		})
		meshes = append(meshes, mb)
		node := map[string]any{"name": n.Name, "mesh": len(meshes) - 1}
		parent := -1
		if at := byName[n.Parent]; n.Parent != "" && len(at) == 1 {
			parent = at[0]
		}
		if parent >= 0 {
			// The node's own transform is its world placement seen from the parent's rest frame.
			rot := n.Rotation
			if rot == ([4]float64{}) {
				rot = [4]float64{0, 0, 0, 1}
			}
			placed := math3d.Transform{
				Pos:   math3d.Vec3{X: float32(n.Translation[0]), Y: float32(n.Translation[1]), Z: float32(n.Translation[2])},
				Rot:   math3d.Quat{X: float32(rot[0]), Y: float32(rot[1]), Z: float32(rot[2]), W: float32(rot[3])},
				Scale: math3d.Vec3{X: 1, Y: 1, Z: 1},
			}.ToMat4()
			inv, ok := worldOf(parent).Inverse()
			if !ok {
				return nil, fmt.Errorf("append glb colliders: %q: node %q has a singular world transform", n.Name, n.Parent)
			}
			local := inv.Mul(placed)
			node["matrix"] = local[:]
		} else {
			if n.Translation != ([3]float64{}) {
				node["translation"] = n.Translation[:]
			}
			if n.Rotation != ([4]float64{0, 0, 0, 1}) && n.Rotation != ([4]float64{}) {
				node["rotation"] = n.Rotation[:]
			}
		}
		nb, err := json.Marshal(node)
		if err != nil {
			return nil, fmt.Errorf("append glb colliders: %q: %w", n.Name, err)
		}
		gnodes = append(gnodes, nb)
		if parent < 0 {
			sceneNodes = append(sceneNodes, len(gnodes)-1)
			continue
		}
		var pn map[string]json.RawMessage
		if err := json.Unmarshal(gnodes[parent], &pn); err != nil {
			return nil, fmt.Errorf("append glb colliders: node %q: %w", n.Parent, err)
		}
		var children []int
		if raw, ok := pn["children"]; ok {
			if err := json.Unmarshal(raw, &children); err != nil {
				return nil, fmt.Errorf("append glb colliders: node %q children: %w", n.Parent, err)
			}
		}
		cb, _ := json.Marshal(append(children, len(gnodes)-1))
		pn["children"] = cb
		if gnodes[parent], err = json.Marshal(pn); err != nil {
			return nil, err
		}
	}
	sn, _ := json.Marshal(sceneNodes)
	scenes[sceneIdx]["nodes"] = sn
	bl, _ := json.Marshal(len(bin))
	buffers[0]["byteLength"] = bl
	for key, v := range map[string]any{"buffers": buffers, "bufferViews": bufferViews, "accessors": accessors, "meshes": meshes, "nodes": gnodes, "scenes": scenes, "scene": sceneIdx} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		doc[key] = raw
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return packGLB(jb, bin), nil
}

// glbNodeFrames reads the hierarchy of the glTF nodes and returns a function giving a node's world matrix.
func glbNodeFrames(nodes []json.RawMessage) (func(int) math3d.Mat4, error) {
	type gltfNode struct {
		Children    []int        `json:"children"`
		Matrix      *[16]float32 `json:"matrix"`
		Translation *[3]float32  `json:"translation"`
		Rotation    *[4]float32  `json:"rotation"`
		Scale       *[3]float32  `json:"scale"`
	}
	parsed := make([]gltfNode, len(nodes))
	parent := make([]int, len(nodes))
	for i := range parent {
		parent[i] = -1
	}
	for i, raw := range nodes {
		if err := json.Unmarshal(raw, &parsed[i]); err != nil {
			return nil, fmt.Errorf("node %d: %w", i, err)
		}
	}
	for i, n := range parsed {
		for _, c := range n.Children {
			if c >= 0 && c < len(nodes) && parent[c] < 0 && c != i {
				parent[c] = i
			}
		}
	}
	local := func(i int) math3d.Mat4 {
		n := parsed[i]
		if n.Matrix != nil {
			return math3d.Mat4(*n.Matrix)
		}
		t := math3d.Transform{Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
		if n.Translation != nil {
			t.Pos = math3d.Vec3{X: n.Translation[0], Y: n.Translation[1], Z: n.Translation[2]}
		}
		if n.Rotation != nil {
			t.Rot = math3d.Quat{X: n.Rotation[0], Y: n.Rotation[1], Z: n.Rotation[2], W: n.Rotation[3]}
		}
		if n.Scale != nil {
			t.Scale = math3d.Vec3{X: n.Scale[0], Y: n.Scale[1], Z: n.Scale[2]}
		}
		return t.ToMat4()
	}
	world := func(i int) math3d.Mat4 {
		m := local(i)
		// A malformed file with a cycle stops after as many steps as it has nodes.
		for p, steps := parent[i], 0; p >= 0 && steps < len(nodes); p, steps = parent[p], steps+1 {
			m = local(p).Mul(m)
		}
		return m
	}
	return world, nil
}
