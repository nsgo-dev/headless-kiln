package sceneimport

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// armatureSkin is the skin of an armature no mesh deforms, which Blender's glTF exporter writes with its joints and kiln adds to the GLB after ExportGLB, which writes only the skins meshes use (addArmatureSkins).
type armatureSkin struct {
	// name is the armature object's, which its node and skin take.
	name string
	// paths holds each joint's node names from the armature's node down, the armature's first.
	paths [][]string
	// ibm holds each joint's inverse bind matrix in glTF's frame.
	ibm []math3d.Mat4
}

// armatureSkins keeps the joints of each armature of the scene that no skin uses, as Blender's glTF exporter writes them whether a mesh deforms them or not, and returns the skins addArmatureSkins gives them: the joints in bone order, each inverse bind matrix taking the scene to the bone's rest frame as a deforming armature's skin does.
func (bi *blendImport) armatureSkins(keep map[*scene3d.Node]bool, used map[*scene3d.Node]bool) []armatureSkin {
	var out []armatureSkin
	for _, o := range bi.sc.Objects {
		joints, an := bi.joints[o], bi.nodes[o]
		if o.Armature == nil || an == nil || len(joints) == 0 || joints[0].node == nil || used[joints[0].node] {
			continue
		}
		var ibm []polymesh.Mat4
		for _, b := range o.Armature.Bones {
			inv, ok := o.World.Mul(b.Rest).Mul(boneAxes).Inverse()
			if !ok {
				inv = polymesh.Identity()
			}
			ibm = append(ibm, inv)
		}
		ibm = append(ibm, bi.bboneIBMs(o)...)
		if len(ibm) != len(joints) {
			continue
		}
		at := map[*ixNode]int{}
		for i, j := range joints {
			at[j] = i
		}
		sk := armatureSkin{name: o.Name, paths: make([][]string, len(joints))}
		var walk func(n *ixNode, path []string)
		walk = func(n *ixNode, path []string) {
			path = append(path, n.name)
			if i, ok := at[n]; ok {
				sk.paths[i] = append([]string(nil), path...)
			}
			for _, k := range n.kids {
				walk(k, path)
			}
		}
		walk(an, nil)
		complete := true
		for i, j := range joints {
			if sk.paths[i] == nil || j.node == nil {
				complete = false
				break
			}
			keep[j.node] = true
			sk.ibm = append(sk.ibm, bi.bd.glMatrix(ibm[i]))
		}
		if complete {
			out = append(out, sk)
		}
	}
	return out
}

// addArmatureSkins adds to glb a skin for each of skins on the joints below each node of its armature's name within scope (every node when scope is nil), with an accessor of its inverse bind matrices, as Blender's glTF exporter writes the skin of an armature no mesh deforms: named after the armature, its joints in bone order and no skeleton. It patches the GLB because scenemodel.ExportGLB writes only the skins of skinned drawables (https://github.com/nsgo-dev/nsgo-game/issues/5109); drop it once ExportGLB can export a skin no drawable uses.
func addArmatureSkins(glb []byte, skins []armatureSkin, scope map[int]bool) ([]byte, error) {
	if len(skins) == 0 {
		return glb, nil
	}
	g, err := splitGLB(glb)
	if err != nil {
		return nil, err
	}
	var nodes, buffers []map[string]json.RawMessage
	var gskins, accessors, views []json.RawMessage
	for key, dst := range map[string]any{"nodes": &nodes, "buffers": &buffers, "skins": &gskins, "accessors": &accessors, "bufferViews": &views} {
		if raw, ok := g.doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("GLB %s: %w", key, err)
			}
		}
	}
	names := make([]string, len(nodes))
	kids := make([][]int, len(nodes))
	for i, n := range nodes {
		_ = json.Unmarshal(n["name"], &names[i])
		_ = json.Unmarshal(n["children"], &kids[i])
	}
	// child returns the child of node i named name, -1 for none.
	child := func(i int, name string) int {
		for _, k := range kids[i] {
			if k >= 0 && k < len(nodes) && names[k] == name {
				return k
			}
		}
		return -1
	}
	bin := g.bin
	added := 0
	for _, sk := range skins {
		for root := range nodes {
			if names[root] != sk.name || scope != nil && !scope[root] {
				continue
			}
			joints := make([]int, len(sk.paths))
			for i, path := range sk.paths {
				at := root
				for _, name := range path[1:] {
					if at = child(at, name); at < 0 {
						break
					}
				}
				if joints[i] = at; at < 0 {
					break
				}
			}
			if slices.Contains(joints, -1) {
				continue
			}
			for len(bin)%4 != 0 {
				bin = append(bin, 0)
			}
			data := make([]byte, 0, 64*len(sk.ibm))
			for _, m := range sk.ibm {
				for _, v := range m {
					data = binary.LittleEndian.AppendUint32(data, math.Float32bits(v))
				}
			}
			view, _ := json.Marshal(map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": len(data)})
			bin = append(bin, data...)
			views = append(views, view)
			acc, _ := json.Marshal(map[string]any{"bufferView": len(views) - 1, "componentType": 5126, "count": len(sk.ibm), "type": "MAT4"})
			accessors = append(accessors, acc)
			raw, _ := json.Marshal(map[string]any{"name": sk.name, "joints": joints, "inverseBindMatrices": len(accessors) - 1})
			gskins = append(gskins, raw)
			added++
		}
	}
	if added == 0 {
		return glb, nil
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	if len(buffers) == 0 {
		buffers = []map[string]json.RawMessage{{}}
	}
	buffers[0]["byteLength"], _ = json.Marshal(len(bin))
	for key, v := range map[string]any{"buffers": buffers, "skins": gskins, "accessors": accessors, "bufferViews": views} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		g.doc[key] = raw
	}
	g.bin = bin
	return g.join()
}
