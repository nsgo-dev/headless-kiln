package scenecore6

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// partWorldPositions returns the world positions of the vertices of part pi of d at the current pose: a rigid part through its node's world matrix, a skinned part by linear blend skinning through its joints' current world matrices (sum of w_j * J_j * IBM_j * v), as the renderer draws it. A WorldSpace envelope skin's vertices are rest world positions and a glTF skin ignores its mesh node's transform, so neither goes through the node's matrix. A part with morph targets is taken at the drawable's current weights, as a cloth or fluid bake's clip poses it. jm caches d.Skin's joint matrices across parts; pass nil.
func PartWorldPositions(d *scenemodel.Drawable, pi int, jm *[]math3d.Mat4) []math3d.Vec3 {
	p := &d.Parts[pi]
	out := make([]math3d.Vec3, len(p.Mesh.Positions))
	skinned := scenecore5.SkinnedPart(d, pi)
	// A rigid part is evaluated at weights of zero too: its Mesh holds the shape at the weights the model gives by default.
	if w := d.MorphWeights(); len(w) > 0 && (!skinned || slices.ContainsFunc(w, func(x float32) bool { return x != 0 })) {
		posed, world := d.PosedMesh(pi)
		for v, pos := range posed.Positions {
			out[v] = world.TransformPoint(pos)
		}
		return out
	}
	if !skinned {
		world := d.Node.WorldMatrix()
		for v, pos := range p.Mesh.Positions {
			out[v] = world.TransformPoint(pos)
		}
		return out
	}
	if *jm == nil {
		*jm = d.Skin.JointMatrices(nil, nil)
	}
	for v, pos := range p.Mesh.Positions {
		out[v] = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], *jm).TransformPoint(pos)
	}
	return out
}

// drawableSkinned reports whether any part of d is placed by its skin.
func DrawableSkinned(d *scenemodel.Drawable) bool {
	if d.Skin == nil {
		return false
	}
	for pi := range d.Parts {
		if scenecore5.SkinnedPart(d, pi) {
			return true
		}
	}
	return false
}

// ---- rig inspection ----

// SkinInfo is one skin of the built scene, as kiln inspect -skins reports it.
type SkinInfo struct {
	// Object is the scene object the skin deforms: the object with model: for a glTF skin, the object with skin: for an envelope skin.
	Object string `json:"object"`
	// Name is the glTF skin's name, or the skinned object's id for an envelope skin.
	Name string `json:"name"`
	// WorldSpace is set for an envelope skin, whose rest vertices are world positions.
	WorldSpace bool `json:"worldSpace"`
	// Parts and Vertices count the skinned parts and their vertices.
	Parts    int `json:"parts"`
	Vertices int `json:"vertices"`
	// MaxInfluences is the most joints with a weight above zero on any one vertex.
	MaxInfluences int                      `json:"maxInfluences"`
	Joints        []scenecore5.SkinJoint   `json:"joints"`
	Weights       scenecore3.SkinWeightLog `json:"weights"`
}

// SkinJointCount returns the joints of every distinct skin of b summed, glTF skins included, as kiln check -max-bones counts them.
func SkinJointCount(b *scenemodel.Built) int {
	n := 0
	for _, r := range scenecore5.SceneSkins(b) {
		n += len(r.Skin.Joints)
	}
	return n
}

// gltfSkinWeights checks the weights the glTF file gives the primitives drawn with skin si: every built node with that skin and a mesh. A vertex's weights are summed over every complete JOINTS_n/WEIGHTS_n set, as glTF defines them. dropped counts, per joint, the vertices whose weight on it NSGo Game drops because they have more than four influences; it is nil when no vertex has.
func GltfSkinWeights(doc *gltf.Document, si int, m *scenemodel.Model, joints int) (log scenecore3.SkinWeightLog, dropped []int) {
	c := scenecore5.WeightChecker{Joints: joints}
	seen := map[int]bool{}
	for ni := range doc.Nodes {
		gn := &doc.Nodes[ni]
		if gn.Skin != si || gn.Mesh < 0 || gn.Mesh >= len(doc.Meshes) || seen[gn.Mesh] {
			continue
		}
		if m != nil && (ni >= len(m.Nodes) || m.Nodes[ni] == nil) {
			continue
		}
		seen[gn.Mesh] = true
		for pi := range doc.Meshes[gn.Mesh].Primitives {
			prim := &doc.Meshes[gn.Mesh].Primitives[pi]
			where := fmt.Sprintf("mesh %d primitive %d", gn.Mesh, pi)
			n := len(prim.Positions)
			if len(prim.Joints0) != n || len(prim.Weights0) != n {
				c.Mismatch(where, len(prim.Joints0), len(prim.Weights0), n)
				continue
			}
			// The complete sets, which render3d.GLTFSkinInfluences merges; the loader decodes JOINTS_0/WEIGHTS_0 into both Joints0 and Joints[0].
			var sets []int
			for set := range min(len(prim.Joints), len(prim.Weights)) {
				if len(prim.Joints[set]) == n && len(prim.Weights[set]) == n {
					sets = append(sets, set)
				}
			}
			if len(sets) == 0 {
				sets = []int{-1}
			}
			js := make([]uint16, 4*len(sets))
			ws := make([]float32, len(js))
			for v := range n {
				for i, set := range sets {
					j, w := prim.Joints0[v], prim.Weights0[v]
					if set >= 0 {
						j, w = prim.Joints[set][v], prim.Weights[set][v]
					}
					copy(js[4*i:], j[:])
					ws[4*i], ws[4*i+1], ws[4*i+2], ws[4*i+3] = w.X, w.Y, w.Z, w.W
				}
				c.Vertex(fmt.Sprintf("%s vertex %d", where, v), js, ws)
				if kept, keptW, share := render3d.GLTFSkinInfluences(prim, v); share > 0 {
					c.Drop(js, ws, kept, keptW, share)
				}
			}
		}
	}
	return c.Log, c.Dropped
}

// builtSkinWeights checks the built weights of the parts r deforms.
func BuiltSkinWeights(r *scenecore3.SkinRec, joints int) scenecore3.SkinWeightLog {
	c := scenecore5.WeightChecker{Joints: joints}
	for _, d := range r.Draws {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin == nil {
				continue
			}
			where := fmt.Sprintf("part %d", pi)
			n := len(p.Mesh.Positions)
			if len(p.Skin.Joints) != n || len(p.Skin.Weights) != n {
				c.Mismatch(where, len(p.Skin.Joints), len(p.Skin.Weights), n)
				continue
			}
			for v := range n {
				w := p.Skin.Weights[v]
				c.Vertex(fmt.Sprintf("%s vertex %d", where, v), p.Skin.Joints[v][:], []float32{w.X, w.Y, w.Z, w.W})
			}
		}
	}
	return c.Log
}
