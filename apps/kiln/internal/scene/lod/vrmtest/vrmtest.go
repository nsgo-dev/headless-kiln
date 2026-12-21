// Package vrmtest builds a small VRM avatar for tests, as a VRM 1.0 file and as the VRM 0.x file UniVRM writes for the same avatar: a skinned humanoid with every bone VRM requires and a left thumb, a hair chain with a side lock, one mesh of two primitives with five morph targets, expressions over them, and spring bones with sphere colliders. The VRM 0.x file faces -Z and keeps its spring offsets and gravity in Unity's axes, as UniVRM writes them. It imports only the standard library.
package vrmtest

import (
	"encoding/binary"
	"encoding/json"
	"math"
)

// Joint is one joint of the avatar in the VRM 1.0 file's frame, facing +Z.
type Joint struct {
	Name string
	// Role is the VRM 1.0 human bone the joint is, empty for a hair joint.
	Role string
	// Parent indexes Joints, -1 for the root.
	Parent int
	// Offset is the joint's translation from its parent.
	Offset [3]float32
}

// Joints are the avatar's joints, node 1 onward in both files; node 0 is the skinned mesh.
var Joints = []Joint{
	{"J_Bip_C_Hips", "hips", -1, [3]float32{0, 0.9, 0}},
	{"J_Bip_C_Spine", "spine", 0, [3]float32{0, 0.1, 0}},
	{"J_Bip_C_Head", "head", 1, [3]float32{0, 0.5, 0}},
	{"J_Bip_L_UpperLeg", "leftUpperLeg", 0, [3]float32{0.1, -0.05, 0}},
	{"J_Bip_L_LowerLeg", "leftLowerLeg", 3, [3]float32{0, -0.4, 0}},
	{"J_Bip_L_Foot", "leftFoot", 4, [3]float32{0, -0.4, 0.02}},
	{"J_Bip_R_UpperLeg", "rightUpperLeg", 0, [3]float32{-0.1, -0.05, 0}},
	{"J_Bip_R_LowerLeg", "rightLowerLeg", 6, [3]float32{0, -0.4, 0}},
	{"J_Bip_R_Foot", "rightFoot", 7, [3]float32{0, -0.4, 0.02}},
	{"J_Bip_L_UpperArm", "leftUpperArm", 1, [3]float32{0.2, 0.35, 0}},
	{"J_Bip_L_LowerArm", "leftLowerArm", 9, [3]float32{0.25, 0, 0}},
	{"J_Bip_L_Hand", "leftHand", 10, [3]float32{0.25, 0, 0}},
	{"J_Bip_L_Thumb1", "leftThumbMetacarpal", 11, [3]float32{0.03, 0, 0.03}},
	{"J_Bip_R_UpperArm", "rightUpperArm", 1, [3]float32{-0.2, 0.35, 0}},
	{"J_Bip_R_LowerArm", "rightLowerArm", 13, [3]float32{-0.25, 0, 0}},
	{"J_Bip_R_Hand", "rightHand", 14, [3]float32{-0.25, 0, 0}},
	{"J_Sec_Hair1_01", "", 2, [3]float32{0, 0.15, -0.08}},
	{"J_Sec_Hair2_01", "", 16, [3]float32{0, -0.1, -0.01}},
	{"J_Sec_Hair3_01", "", 17, [3]float32{0, -0.1, 0}},
	{"J_Sec_HairSide_01", "", 16, [3]float32{0.06, -0.05, 0.02}},
	{"J_Sec_HairSide_02", "", 19, [3]float32{0, -0.1, 0}},
}

// Hair1, HairSide1 and the others index Joints.
const (
	Hips      = 0
	Spine     = 1
	Head      = 2
	Hair1     = 16
	Hair2     = 17
	Hair3     = 18
	HairSide1 = 19
	HairSide2 = 20
)

// Targets are the mesh's morph targets in order; Surprised is already named for its expression.
var Targets = []string{"Fcl_ALL_Joy", "Fcl_MTH_A", "Fcl_EYE_Close_L", "Fcl_EYE_Close_R", "surprised"}

// Bind is one morph target an expression sets, at a weight from 0 to 1.
type Bind struct {
	Target string
	Weight float64
}

// Expression is one of the avatar's expressions under its VRM 1.0 name.
type Expression struct {
	Name     string
	Custom   bool
	IsBinary bool
	Binds    []Bind
	// MaterialBind gives it a material colour bind too, which a morph target cannot hold.
	MaterialBind bool
}

// Expressions are the avatar's expressions; the VRM 0.x file names the presets as VRM 0.x does (joy, a, blink_l) and weighs from 0 to 100.
var Expressions = []Expression{
	{Name: "happy", Binds: []Bind{{"Fcl_ALL_Joy", 1}}},
	{Name: "aa", Binds: []Bind{{"Fcl_MTH_A", 0.8}}},
	{Name: "blink", Binds: []Bind{{"Fcl_EYE_Close_L", 1}, {"Fcl_EYE_Close_R", 1}}},
	{Name: "blinkLeft", Binds: []Bind{{"Fcl_EYE_Close_L", 1}}},
	{Name: "surprised", Binds: []Bind{{"surprised", 1}}},
	{Name: "Wink_Smile", Custom: true, IsBinary: true, Binds: []Bind{{"Fcl_EYE_Close_L", 1}, {"Fcl_ALL_Joy", 0.5}}, MaterialBind: true},
}

var vrm0Names = map[string]string{"happy": "joy", "aa": "a", "blink": "blink", "blinkLeft": "blink_l", "surprised": "surprised"}

// Collider is a sphere collider on joint At, in that joint's frame of the VRM 1.0 file.
type Collider struct {
	At     int
	Offset [3]float32
	Radius float32
}

// Colliders are the avatar's colliders: one group on the head and one of two on the spine.
var Colliders = []Collider{
	{Head, [3]float32{0.02, 0.1, 0.03}, 0.12},
	{Spine, [3]float32{0, 0, 0.05}, 0.1},
	{Spine, [3]float32{0.01, 0.15, 0.05}, 0.08},
}

// Spring settings of every hair joint; Gravity is in the VRM 1.0 file's frame.
const (
	Stiffness    = 1.5
	GravityPower = 0.2
	Drag         = 0.4
	HitRadius    = 0.02
)

// Gravity is the hair's gravity direction in the VRM 1.0 file's frame.
var Gravity = [3]float32{0.6, -0.8, 0}

// Chains are the springs the hair makes, by Joints index: the main lock and the side lock that branches off its root.
var Chains = [][]int{{Hair1, Hair2, Hair3}, {HairSide1, HairSide2}}

// Primitive vertex positions in the VRM 1.0 file's frame: three on the face skinned to the head, three on the hips skinned to them.
var Positions = [2][3][3]float32{
	{{-0.05, 1.55, 0.1}, {0.05, 1.55, 0.1}, {0, 1.65, 0.12}},
	{{-0.1, 0.9, 0.1}, {0.1, 0.9, 0.1}, {0, 1.0, 0.12}},
}

// Delta is morph target t's position delta at vertex v of primitive p, in the VRM 1.0 file's frame.
func Delta(p, t, v int) [3]float32 {
	return [3]float32{0.01 * float32(t+1), 0.002 * float32((v+1)*(p+1)), 0.003*float32(t+1) - 0.001*float32(v)}
}

// NormalDelta is morph target t's normal delta at vertex v of primitive p, in the VRM 1.0 file's frame.
func NormalDelta(p, t, v int) [3]float32 {
	return [3]float32{0.001 * float32(t+1), 0, -0.001 * float32(v+p+1)}
}

// VRM1 is the avatar as a VRM 1.0 file.
func VRM1() []byte { return build(false) }

// VRM0 is the avatar as the VRM 0.x file UniVRM writes.
func VRM0() []byte { return build(true) }

// build writes the avatar; vrm0 turns it to face -Z and writes VRM 0.x's extension instead of VRM 1.0's.
func build(vrm0 bool) []byte {
	turn := func(v [3]float32) []float32 {
		if vrm0 {
			return []float32{-v[0], v[1], -v[2]}
		}
		return []float32{v[0], v[1], v[2]}
	}
	b := &builder{}
	// Nodes: the mesh, then the joints.
	world := make([][3]float32, len(Joints))
	nodes := []map[string]any{{"name": "Body", "mesh": 0, "skin": 0}}
	children := make([][]int, len(Joints))
	for i, j := range Joints {
		world[i] = j.Offset
		if j.Parent >= 0 {
			p := world[j.Parent]
			world[i] = [3]float32{p[0] + j.Offset[0], p[1] + j.Offset[1], p[2] + j.Offset[2]}
			children[j.Parent] = append(children[j.Parent], i+1)
		}
	}
	for i, j := range Joints {
		n := map[string]any{"name": j.Name, "translation": turn(j.Offset)}
		if len(children[i]) > 0 {
			n["children"] = children[i]
		}
		nodes = append(nodes, n)
	}
	var ibm []float32
	jointNodes := make([]int, len(Joints))
	for i := range Joints {
		jointNodes[i] = i + 1
		w := turn(world[i])
		ibm = append(ibm, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, -w[0], -w[1], -w[2], 1)
	}
	skin := map[string]any{"joints": jointNodes, "inverseBindMatrices": b.floats(ibm, "MAT4", false), "skeleton": 1}

	// The mesh: two primitives, each with every morph target.
	var prims []any
	for p := range 2 {
		var pos, nrm, wts []float32
		var jts []uint16
		joint := uint16(Head)
		if p == 1 {
			joint = Hips
		}
		for v := range 3 {
			pos = append(pos, turn(Positions[p][v])...)
			nrm = append(nrm, turn([3]float32{0, 0, 1})...)
			jts = append(jts, joint, 0, 0, 0)
			wts = append(wts, 1, 0, 0, 0)
		}
		var targets []any
		for t := range Targets {
			var d, n []float32
			for v := range 3 {
				d = append(d, turn(Delta(p, t, v))...)
				n = append(n, turn(NormalDelta(p, t, v))...)
			}
			targets = append(targets, map[string]any{"POSITION": b.floats(d, "VEC3", true), "NORMAL": b.floats(n, "VEC3", false)})
		}
		prim := map[string]any{
			"attributes": map[string]any{"POSITION": b.floats(pos, "VEC3", true), "NORMAL": b.floats(nrm, "VEC3", false), "JOINTS_0": b.uint16s(jts, "VEC4"), "WEIGHTS_0": b.floats(wts, "VEC4", false)},
			"material":   p,
			"targets":    targets,
		}
		if vrm0 {
			// UniVRM names the targets on each primitive.
			prim["extras"] = map[string]any{"targetNames": Targets}
		}
		prims = append(prims, prim)
	}
	mesh := map[string]any{"name": "Body", "primitives": prims, "weights": make([]float32, len(Targets))}
	if !vrm0 {
		mesh["extras"] = map[string]any{"targetNames": Targets}
	}
	doc := map[string]any{
		"asset":     map[string]any{"version": "2.0", "generator": "vrmtest"},
		"scene":     0,
		"scenes":    []any{map[string]any{"nodes": []int{0, 1}}},
		"nodes":     nodes,
		"meshes":    []any{mesh},
		"skins":     []any{skin},
		"materials": []any{map[string]any{"name": "Face"}, map[string]any{"name": "Body"}},
	}
	if vrm0 {
		doc["extensionsUsed"] = []string{"VRM"}
		doc["extensions"] = map[string]any{"VRM": vrm0Extension()}
	} else {
		doc["extensionsUsed"] = []string{"VRMC_vrm", "VRMC_springBone"}
		doc["extensions"] = map[string]any{"VRMC_vrm": vrm1Extension(), "VRMC_springBone": vrm1Springs()}
	}
	doc["accessors"], doc["bufferViews"] = b.accessors, b.views
	doc["buffers"] = []any{map[string]any{"byteLength": len(b.bin)}}
	jb, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return pack(jb, b.bin)
}

func targetIndex(name string) int {
	for i, t := range Targets {
		if t == name {
			return i
		}
	}
	panic("vrmtest: no target " + name)
}

func vrm1Extension() map[string]any {
	human := map[string]any{}
	for i, j := range Joints {
		if j.Role != "" {
			human[j.Role] = map[string]any{"node": i + 1}
		}
	}
	preset, custom := map[string]any{}, map[string]any{}
	for _, e := range Expressions {
		var binds []any
		for _, b := range e.Binds {
			binds = append(binds, map[string]any{"node": 0, "index": targetIndex(b.Target), "weight": b.Weight})
		}
		ex := map[string]any{"morphTargetBinds": binds, "isBinary": e.IsBinary}
		// Only happy sets overrides; the others leave them out, which VRM 1.0 reads as none.
		if e.Name == "happy" {
			ex["overrideBlink"], ex["overrideMouth"] = "block", "blend"
		}
		if e.MaterialBind {
			ex["materialColorBinds"] = []any{map[string]any{"material": 0, "type": "color", "targetValue": []float64{1, 0.5, 0.5, 1}}}
		}
		if e.Custom {
			custom[e.Name] = ex
		} else {
			preset[e.Name] = ex
		}
	}
	return map[string]any{
		"specVersion": "1.0",
		"meta": map[string]any{
			"name": "Fixture", "version": "1", "authors": []string{"Kiln"}, "licenseUrl": "https://vrm.dev/licenses/1.0/",
			"avatarPermission": "everyone", "commercialUsage": "personalProfit", "allowRedistribution": true, "modification": "allowModificationRedistribution",
		},
		"humanoid":    map[string]any{"humanBones": human},
		"expressions": map[string]any{"preset": preset, "custom": custom},
		"lookAt":      map[string]any{"type": "expression", "offsetFromHeadBone": []float64{0, 0.06, 0}},
	}
}

func vrm1Springs() map[string]any {
	var colliders []any
	for _, c := range Colliders {
		colliders = append(colliders, map[string]any{"node": c.At + 1, "shape": map[string]any{"sphere": map[string]any{"offset": c.Offset, "radius": c.Radius}}})
	}
	var springs []any
	for _, ch := range Chains {
		var joints []any
		for _, j := range ch {
			joints = append(joints, map[string]any{"node": j + 1, "hitRadius": HitRadius, "stiffness": Stiffness, "gravityPower": GravityPower, "gravityDir": Gravity, "dragForce": Drag})
		}
		springs = append(springs, map[string]any{"name": "Hair", "joints": joints, "colliderGroups": []int{0, 1}})
	}
	return map[string]any{
		"specVersion":    "1.0",
		"colliders":      colliders,
		"colliderGroups": []any{map[string]any{"name": "Head", "colliders": []int{0}}, map[string]any{"name": "Spine", "colliders": []int{1, 2}}},
		"springs":        springs,
	}
}

// unity writes v, in the VRM 1.0 file's frame, in Unity's axes as VRM 0.x stores spring settings: X negated.
func unity(v [3]float32) map[string]any {
	return map[string]any{"x": -v[0], "y": v[1], "z": v[2]}
}

func vrm0Extension() map[string]any {
	var human []any
	for i, j := range Joints {
		bone := j.Role
		if bone == "leftThumbMetacarpal" {
			bone = "leftThumbProximal"
		}
		if bone != "" {
			human = append(human, map[string]any{"bone": bone, "node": i + 1, "useDefaultValues": true})
		}
	}
	var groups []any
	for _, e := range Expressions {
		var binds []any
		for _, b := range e.Binds {
			binds = append(binds, map[string]any{"mesh": 0, "index": targetIndex(b.Target), "weight": b.Weight * 100})
		}
		preset := "unknown"
		if !e.Custom {
			preset = vrm0Names[e.Name]
		}
		g := map[string]any{"name": e.Name, "presetName": preset, "binds": binds, "isBinary": e.IsBinary}
		if e.MaterialBind {
			g["materialValues"] = []any{map[string]any{"materialName": "Face", "propertyName": "_Color", "targetValue": []float64{1, 0.5, 0.5, 1}}}
		}
		groups = append(groups, g)
	}
	colliderGroups := []any{
		map[string]any{"node": Head + 1, "colliders": []any{map[string]any{"offset": unity(Colliders[0].Offset), "radius": Colliders[0].Radius}}},
		map[string]any{"node": Spine + 1, "colliders": []any{
			map[string]any{"offset": unity(Colliders[1].Offset), "radius": Colliders[1].Radius},
			map[string]any{"offset": unity(Colliders[2].Offset), "radius": Colliders[2].Radius},
		}},
	}
	return map[string]any{
		"specVersion": "0.0",
		"meta": map[string]any{
			"title": "Fixture", "version": "1", "author": "Kiln", "allowedUserName": "Everyone", "violentUssageName": "Disallow",
			"sexualUssageName": "Disallow", "commercialUssageName": "Allow", "licenseName": "CC_BY",
		},
		"humanoid":         map[string]any{"humanBones": human},
		"blendShapeMaster": map[string]any{"blendShapeGroups": groups},
		"firstPerson": map[string]any{
			"firstPersonBone": Head + 1, "firstPersonBoneOffset": map[string]any{"x": 0, "y": 0.06, "z": 0},
			"meshAnnotations": []any{map[string]any{"mesh": 0, "firstPersonFlag": "Auto"}}, "lookAtTypeName": "BlendShape",
		},
		"secondaryAnimation": map[string]any{
			"boneGroups": []any{map[string]any{
				"comment": "Hair", "stiffiness": Stiffness, "gravityPower": GravityPower, "gravityDir": unity(Gravity),
				"dragForce": Drag, "center": -1, "hitRadius": HitRadius, "bones": []int{Hair1 + 1}, "colliderGroups": []int{0, 1},
			}},
			"colliderGroups": colliderGroups,
		},
		"materialProperties": []any{map[string]any{"name": "Face", "shader": "VRM/MToon"}, map[string]any{"name": "Body", "shader": "VRM/MToon"}},
	}
}

// builder lays accessors out in one BIN chunk, each in a buffer view of its own.
type builder struct {
	bin       []byte
	views     []any
	accessors []any
}

func (b *builder) view(data []byte) int {
	for len(b.bin)%4 != 0 {
		b.bin = append(b.bin, 0)
	}
	b.views = append(b.views, map[string]any{"buffer": 0, "byteOffset": len(b.bin), "byteLength": len(data)})
	b.bin = append(b.bin, data...)
	return len(b.views) - 1
}

var compsOf = map[string]int{"SCALAR": 1, "VEC3": 3, "VEC4": 4, "MAT4": 16}

func (b *builder) floats(vals []float32, typ string, minMax bool) int {
	var data []byte
	for _, v := range vals {
		data = binary.LittleEndian.AppendUint32(data, math.Float32bits(v))
	}
	n := compsOf[typ]
	acc := map[string]any{"bufferView": b.view(data), "componentType": 5126, "count": len(vals) / n, "type": typ}
	if minMax {
		lo, hi := make([]float32, n), make([]float32, n)
		for c := range n {
			lo[c], hi[c] = float32(math.Inf(1)), float32(math.Inf(-1))
		}
		for i, v := range vals {
			lo[i%n], hi[i%n] = min(lo[i%n], v), max(hi[i%n], v)
		}
		acc["min"], acc["max"] = lo, hi
	}
	b.accessors = append(b.accessors, acc)
	return len(b.accessors) - 1
}

func (b *builder) uint16s(vals []uint16, typ string) int {
	var data []byte
	for _, v := range vals {
		data = binary.LittleEndian.AppendUint16(data, v)
	}
	b.accessors = append(b.accessors, map[string]any{"bufferView": b.view(data), "componentType": 5123, "count": len(vals) / compsOf[typ], "type": typ})
	return len(b.accessors) - 1
}

// pack writes a binary glTF of its JSON and BIN chunks.
func pack(jb, bin []byte) []byte {
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	out := binary.LittleEndian.AppendUint32(nil, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(12+8+len(jb)+8+len(bin)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	return append(out, bin...)
}
