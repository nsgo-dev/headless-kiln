package authormeshislands

import (
	"encoding/binary"
	"encoding/json"
	"math"
)

// vmOutPrim is a primitive ready to write: skinned to output joints when jnt is set, rigid otherwise.
type vmOutPrim struct {
	mat int
	pos []vmV
	nrm []vmV
	uv  [][2]float64
	col [][4]float64
	jnt [][4]uint16
	wt  [][4]float64
	idx []uint32
}

// vmOutPrimSet is a mesh with its own materials, such as the weapon's.
type vmOutPrimSet struct {
	prims []vmOutPrim
	mats  []vmMat
}

// vmGLB accumulates a glTF document and its binary chunk.
type vmGLB struct {
	bin         []byte
	bufferViews []map[string]any
	accessors   []map[string]any
	images      []map[string]any
	textures    []map[string]any
	materials   []map[string]any
}

func (g *vmGLB) view(data []byte, target int) int {
	for len(g.bin)%4 != 0 {
		g.bin = append(g.bin, 0)
	}
	bv := map[string]any{"buffer": 0, "byteOffset": len(g.bin), "byteLength": len(data)}
	if target != 0 {
		bv["target"] = target
	}
	g.bin = append(g.bin, data...)
	g.bufferViews = append(g.bufferViews, bv)
	return len(g.bufferViews) - 1
}

func (g *vmGLB) floats(vals []float32, typ string, comps, target int, minmax bool) int {
	raw := make([]byte, 0, 4*len(vals))
	for _, v := range vals {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
	}
	acc := map[string]any{"bufferView": g.view(raw, target), "componentType": 5126, "count": len(vals) / comps, "type": typ}
	if minmax {
		lo, hi := make([]float32, comps), make([]float32, comps)
		copy(lo, vals[:comps])
		copy(hi, vals[:comps])
		for i, v := range vals {
			lo[i%comps], hi[i%comps] = min(lo[i%comps], v), max(hi[i%comps], v)
		}
		acc["min"], acc["max"] = lo, hi
	}
	g.accessors = append(g.accessors, acc)
	return len(g.accessors) - 1
}

func (g *vmGLB) material(m vmMat) int {
	pbr := map[string]any{
		"baseColorFactor": []float64{m.color[0], m.color[1], m.color[2], m.color[3]},
		"metallicFactor":  m.metallic,
		"roughnessFactor": m.roughness,
	}
	if m.image != nil {
		g.images = append(g.images, map[string]any{"bufferView": g.view(m.image, 0), "mimeType": m.mime})
		g.textures = append(g.textures, map[string]any{"source": len(g.images) - 1})
		pbr["baseColorTexture"] = map[string]any{"index": len(g.textures) - 1}
	}
	mat := map[string]any{"pbrMetallicRoughness": pbr}
	if m.name != "" {
		mat["name"] = m.name
	}
	if m.double {
		mat["doubleSided"] = true
	}
	if m.alphaMode != "" && m.alphaMode != "OPAQUE" {
		mat["alphaMode"] = m.alphaMode
		if m.alphaMode == "MASK" {
			mat["alphaCutoff"] = m.cutoff
		}
	}
	g.materials = append(g.materials, mat)
	return len(g.materials) - 1
}

// mesh writes prims as one glTF mesh, their materials offset by matBase.
func (g *vmGLB) Mesh(name string, prims []vmOutPrim, matBase int) map[string]any {
	var out []map[string]any
	for _, p := range prims {
		pos := make([]float32, 0, 3*len(p.pos))
		nrm := make([]float32, 0, 3*len(p.nrm))
		for v := range p.pos {
			pos = append(pos, float32(p.pos[v][0]), float32(p.pos[v][1]), float32(p.pos[v][2]))
			nrm = append(nrm, float32(p.nrm[v][0]), float32(p.nrm[v][1]), float32(p.nrm[v][2]))
		}
		attrs := map[string]any{"POSITION": g.floats(pos, "VEC3", 3, 34962, true), "NORMAL": g.floats(nrm, "VEC3", 3, 34962, false)}
		if p.uv != nil {
			uv := make([]float32, 0, 2*len(p.uv))
			for _, t := range p.uv {
				uv = append(uv, float32(t[0]), float32(t[1]))
			}
			attrs["TEXCOORD_0"] = g.floats(uv, "VEC2", 2, 34962, false)
		}
		if p.col != nil {
			col := make([]float32, 0, 4*len(p.col))
			for _, c := range p.col {
				col = append(col, float32(c[0]), float32(c[1]), float32(c[2]), float32(c[3]))
			}
			attrs["COLOR_0"] = g.floats(col, "VEC4", 4, 34962, false)
		}
		if p.jnt != nil {
			raw := make([]byte, 0, 8*len(p.jnt))
			wt := make([]float32, 0, 4*len(p.wt))
			for v := range p.jnt {
				for k := range 4 {
					raw = binary.LittleEndian.AppendUint16(raw, p.jnt[v][k])
					wt = append(wt, float32(p.wt[v][k]))
				}
			}
			g.accessors = append(g.accessors, map[string]any{"bufferView": g.view(raw, 34962), "componentType": 5123, "count": len(p.jnt), "type": "VEC4"})
			attrs["JOINTS_0"] = len(g.accessors) - 1
			attrs["WEIGHTS_0"] = g.floats(wt, "VEC4", 4, 34962, false)
		}
		raw := make([]byte, 0, 4*len(p.idx))
		for _, i := range p.idx {
			raw = binary.LittleEndian.AppendUint32(raw, i)
		}
		g.accessors = append(g.accessors, map[string]any{"bufferView": g.view(raw, 34963), "componentType": 5125, "count": len(p.idx), "type": "SCALAR"})
		out = append(out, map[string]any{"attributes": attrs, "indices": len(g.accessors) - 1, "material": matBase + p.mat})
	}
	return map[string]any{"name": name, "primitives": out}
}

// vmNode is a glTF node with its local transform.
func vmNode(name string, local vmXf) map[string]any {
	n := map[string]any{"name": name}
	if t := RoundVec3(local.t); !Vec3IsZero(t) {
		n["translation"] = t
	}
	if q := QuatNormalize(local.q); !QuatIsIdentity(q) {
		n["rotation"] = q
	}
	return n
}

// vmEncode writes the viewmodel: node i is joint i of rig (so animations can target joints by index), then the socket with the sight and the left hand's IK target under it, the weapon beside it, since NSGo Game draws nothing below a socket, and the skinned arms.
func vmEncode(rig *vmRig, arms []vmOutPrim, mats []vmMat, socket, sight, ik vmXf, weapon *vmOutPrimSet, fov float64) ([]byte, error) {
	g := &vmGLB{}
	nodes := make([]map[string]any, 0, len(rig.names)+5)
	kids := make([][]int, len(rig.names)+4)
	for j, name := range rig.names {
		nodes = append(nodes, vmNode(name, rig.local[j]))
		if p := rig.parent[j]; p >= 0 {
			kids[p] = append(kids[p], j)
		}
	}
	nodes[0]["camera"] = 0
	socketNode := len(nodes)
	nodes = append(nodes, vmNode(ViewmodelSocket, socket))
	kids[rig.handR] = append(kids[rig.handR], socketNode)
	nodes = append(nodes, vmNode(ViewmodelSight, sight))
	nodes = append(nodes, vmNode(ViewmodelLeftIK, ik))
	kids[socketNode] = append(kids[socketNode], socketNode+1, socketNode+2)

	var meshes []map[string]any
	for _, m := range mats {
		g.material(m)
	}
	meshes = append(meshes, g.Mesh(ViewmodelArmsNode, arms, 0))
	if weapon != nil {
		base := len(g.materials)
		for _, m := range weapon.mats {
			g.material(m)
		}
		meshes = append(meshes, g.Mesh(ViewmodelWeaponNode, weapon.prims, base))
		w := vmNode(ViewmodelWeaponNode, socket)
		w["mesh"] = 1
		kids[rig.handR] = append(kids[rig.handR], len(nodes))
		nodes = append(nodes, w)
	}
	armsNode := len(nodes)
	an := vmNode(ViewmodelArmsNode, vmIdentity)
	an["mesh"], an["skin"] = 0, 0
	nodes = append(nodes, an)
	for i, k := range kids {
		if len(k) > 0 {
			nodes[i]["children"] = k
		}
	}

	ibm := make([]float32, 0, 16*len(rig.bind))
	joints := make([]int, len(rig.bind))
	for j, b := range rig.bind {
		inv := b.inv().mat()
		for _, v := range inv {
			ibm = append(ibm, float32(v))
		}
		joints[j] = j
	}
	skin := map[string]any{"name": "viewmodel", "joints": joints, "skeleton": 0, "inverseBindMatrices": g.floats(ibm, "MAT4", 16, 0, false)}

	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0", "generator": "kiln viewmodel"},
		"scene":       0,
		"scenes":      []any{map[string]any{"name": "viewmodel", "nodes": []int{0, armsNode}}},
		"nodes":       nodes,
		"meshes":      meshes,
		"materials":   g.materials,
		"skins":       []any{skin},
		"cameras":     []any{map[string]any{"name": "viewmodel", "type": "perspective", "perspective": map[string]any{"yfov": fov * math.Pi / 180, "znear": viewmodelNear}}},
		"accessors":   g.accessors,
		"bufferViews": g.bufferViews,
		"buffers":     []any{map[string]any{"byteLength": len(g.bin)}},
	}
	if len(g.images) > 0 {
		doc["images"], doc["textures"] = g.images, g.textures
	}
	js, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return PackGLBBytes(js, g.bin), nil
}
