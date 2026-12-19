package scenecore2

import (
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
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

// glbNodeFrames reads the hierarchy of the glTF nodes and returns a function giving a node's world matrix.
func GlbNodeFrames(nodes []json.RawMessage) (func(int) math3d.Mat4, error) {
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
