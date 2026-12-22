package scenelod

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestParseSkeletonRemapValidation(t *testing.T) {
	// The format's own documented example must parse cleanly.
	f, err := RemapFormat()
	if err != nil {
		t.Fatalf("RemapFormat: %v", err)
	}
	if _, err := ParseSkeletonRemap([]byte(f.Example)); err != nil {
		t.Fatalf("RemapFormat().Example failed to parse: %v", err)
	}

	cases := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "unknown field",
			yaml: "version: 1\nunknownKey: true\njoints:\n  - name: root\n",
			want: "decode yaml",
		},
		{
			name: "bad version",
			yaml: "version: 2\njoints:\n  - name: root\n",
			want: "version is 2",
		},
		{
			name: "empty joints",
			yaml: "version: 1\njoints: []\n",
			want: "at least one target joint",
		},
		{
			name: "duplicate joint",
			yaml: "version: 1\njoints:\n  - name: coat\n  - name: coat\n",
			want: "listed twice",
		},
		{
			name: "missing parent",
			yaml: "version: 1\njoints:\n  - name: head\n    parent: coat\n",
			want: "unknown parent",
		},
		{
			name: "cycle",
			yaml: "version: 1\njoints:\n  - name: a\n    parent: b\n  - name: b\n    parent: a\n",
			want: "cycle",
		},
		{
			name: "bad unmapped policy",
			yaml: "version: 1\nunmapped: drop\njoints:\n  - name: coat\n",
			want: "unknown unmapped policy",
		},
		{
			name: "unknown fallback",
			yaml: "version: 1\nfallback: nope\njoints:\n  - name: coat\n",
			want: "unknown target joint",
		},
		{
			name: "pivot and pivotFrom together",
			yaml: "version: 1\njoints:\n  - name: coat\n    pivot: [0, 0.5, 0]\n    pivotFrom: Hips\n",
			want: "cannot set both pivot and pivotFrom",
		},
		{
			name: "invalid regex",
			yaml: "version: 1\njoints:\n  - name: coat\n    sources: [\"/[unclosed/\"]\n",
			want: "invalid regex",
		},
		{
			name: "invalid glob",
			yaml: "version: 1\njoints:\n  - name: coat\n    sources: [\"Skirt[a-\"]\n",
			want: "invalid glob",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseSkeletonRemap([]byte(tc.yaml))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

type testJointDef struct {
	name   string
	parent int
	trans  [3]float64
	rot    [4]float64 // zero means identity
}

// buildTestSkinnedGLB creates a multi-primitive skinned GLB with VRM humanoid bones,
// hair/skirt spring chains, PBR textures + KHR_materials_unlit + doubleSided,
// facial morph targets, 8-influence vertices (JOINTS_0/1 + WEIGHTS_0/1),
// a non-joint accessory child node, an animation, and VRM root extensions.
func buildTestSkinnedGLB(t *testing.T) ([]byte, []testJointDef) {
	t.Helper()

	joints := []testJointDef{
		{name: "Hips", parent: -1, trans: [3]float64{0, 0.365, 0}},
		{name: "Spine", parent: 0, trans: [3]float64{0, 0.065, 0}},
		{name: "Chest", parent: 1, trans: [3]float64{0, 0.065, 0}},
		{name: "UpperChest", parent: 2, trans: [3]float64{0, 0.045, 0}},
		{name: "Neck", parent: 3, trans: [3]float64{0, 0.045, 0}},
		{name: "Head", parent: 4, trans: [3]float64{0, 0.040, 0}, rot: [4]float64{0, 0.1, 0, math.Sqrt(1 - 0.01)}},
		{name: "LeftShoulder", parent: 3, trans: [3]float64{0.024, 0.015, 0}},
		{name: "LeftUpperArm", parent: 6, trans: [3]float64{0.081, -0.010, 0}, rot: [4]float64{0, 0, -0.2, math.Sqrt(1 - 0.04)}},
		{name: "LeftLowerArm", parent: 7, trans: [3]float64{0.070, -0.095, 0}},
		{name: "LeftHand", parent: 8, trans: [3]float64{0.060, -0.085, 0}},
		{name: "LeftIndexProximal", parent: 9, trans: [3]float64{0.025, -0.030, 0}},
		{name: "RightShoulder", parent: 3, trans: [3]float64{-0.024, 0.015, 0}},
		{name: "RightUpperArm", parent: 11, trans: [3]float64{-0.081, -0.010, 0}, rot: [4]float64{0, 0, 0.2, math.Sqrt(1 - 0.04)}},
		{name: "RightLowerArm", parent: 12, trans: [3]float64{-0.070, -0.095, 0}},
		{name: "RightHand", parent: 13, trans: [3]float64{-0.060, -0.085, 0}},
		{name: "LeftUpperLeg", parent: 0, trans: [3]float64{0.064, -0.030, 0}},
		{name: "LeftLowerLeg", parent: 15, trans: [3]float64{0.004, -0.140, 0}},
		{name: "LeftFoot", parent: 16, trans: [3]float64{0.004, -0.135, 0}},
		{name: "RightUpperLeg", parent: 0, trans: [3]float64{-0.064, -0.030, 0}},
		{name: "RightLowerLeg", parent: 18, trans: [3]float64{-0.004, -0.140, 0}},
		{name: "RightFoot", parent: 19, trans: [3]float64{-0.004, -0.135, 0}},
		{name: "Hair0_0", parent: 5, trans: [3]float64{0, 0.05, -0.12}},
		{name: "Hair0_1", parent: 21, trans: [3]float64{0, -0.12, -0.03}},
		{name: "Skirt1_0", parent: 0, trans: [3]float64{0.10, -0.04, 0.08}},
		{name: "Skirt1_1", parent: 23, trans: [3]float64{0.03, -0.12, 0.02}},
		{name: "Skirt5_0", parent: 0, trans: [3]float64{-0.10, -0.04, 0.08}},
		{name: "Skirt5_1", parent: 25, trans: [3]float64{-0.03, -0.12, 0.02}},
		{name: "ExtraRibbon", parent: 2, trans: [3]float64{0, 0.01, -0.08}}, // unmapped child of Chest
	}

	// Compute world matrices for source joints so IBMs are exact inverses.
	world := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		rot := math3d.QuatIdentity()
		if j.rot != [4]float64{} {
			rot = math3d.Quat{X: float32(j.rot[0]), Y: float32(j.rot[1]), Z: float32(j.rot[2]), W: float32(j.rot[3])}.Norm()
		}
		local := (math3d.Transform{
			Pos:   math3d.Vec3{X: float32(j.trans[0]), Y: float32(j.trans[1]), Z: float32(j.trans[2])},
			Rot:   rot,
			Scale: math3d.Vec3{X: 1, Y: 1, Z: 1},
		}).ToMat4()
		if j.parent >= 0 {
			world[i] = world[j.parent].Mul(local)
		} else {
			world[i] = local
		}
	}

	var bin bytes.Buffer
	type bvDef struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
	}
	type accDef struct {
		BufferView    int       `json:"bufferView"`
		ComponentType int       `json:"componentType"`
		Count         int       `json:"count"`
		Type          string    `json:"type"`
		Min           []float64 `json:"min,omitempty"`
		Max           []float64 `json:"max,omitempty"`
	}
	var bvs []bvDef
	var accs []accDef

	align4 := func() {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
	}
	addRaw := func(raw []byte) int {
		align4()
		off := bin.Len()
		bin.Write(raw)
		bvs = append(bvs, bvDef{Buffer: 0, ByteOffset: off, ByteLength: len(raw)})
		return len(bvs) - 1
	}
	addVec3 := func(vs [][3]float32, bounds bool) int {
		raw := make([]byte, len(vs)*12)
		minV := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		maxV := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for i, v := range vs {
			for k := range 3 {
				binary.LittleEndian.PutUint32(raw[i*12+k*4:], math.Float32bits(v[k]))
				if float64(v[k]) < minV[k] {
					minV[k] = float64(v[k])
				}
				if float64(v[k]) > maxV[k] {
					maxV[k] = float64(v[k])
				}
			}
		}
		bv := addRaw(raw)
		a := accDef{BufferView: bv, ComponentType: 5126, Count: len(vs), Type: "VEC3"}
		if bounds {
			a.Min = minV[:]
			a.Max = maxV[:]
		}
		accs = append(accs, a)
		return len(accs) - 1
	}
	addVec2 := func(vs [][2]float32) int {
		raw := make([]byte, len(vs)*8)
		for i, v := range vs {
			binary.LittleEndian.PutUint32(raw[i*8:], math.Float32bits(v[0]))
			binary.LittleEndian.PutUint32(raw[i*8+4:], math.Float32bits(v[1]))
		}
		bv := addRaw(raw)
		accs = append(accs, accDef{BufferView: bv, ComponentType: 5126, Count: len(vs), Type: "VEC2"})
		return len(accs) - 1
	}
	addU16x4 := func(vs [][4]uint16) int {
		raw := make([]byte, len(vs)*8)
		for i, v := range vs {
			for k := range 4 {
				binary.LittleEndian.PutUint16(raw[i*8+k*2:], v[k])
			}
		}
		bv := addRaw(raw)
		accs = append(accs, accDef{BufferView: bv, ComponentType: 5123, Count: len(vs), Type: "VEC4"})
		return len(accs) - 1
	}
	addF32x4 := func(vs [][4]float32) int {
		raw := make([]byte, len(vs)*16)
		for i, v := range vs {
			for k := range 4 {
				binary.LittleEndian.PutUint32(raw[i*16+k*4:], math.Float32bits(v[k]))
			}
		}
		bv := addRaw(raw)
		accs = append(accs, accDef{BufferView: bv, ComponentType: 5126, Count: len(vs), Type: "VEC4"})
		return len(accs) - 1
	}
	addU16Idx := func(idx []uint16) int {
		raw := make([]byte, len(idx)*2)
		for i, v := range idx {
			binary.LittleEndian.PutUint16(raw[i*2:], v)
		}
		bv := addRaw(raw)
		accs = append(accs, accDef{BufferView: bv, ComponentType: 5123, Count: len(idx), Type: "SCALAR"})
		return len(accs) - 1
	}
	addMat4 := func(ms []math3d.Mat4) int {
		raw := make([]byte, len(ms)*64)
		for i, m := range ms {
			for k := range 16 {
				binary.LittleEndian.PutUint32(raw[i*64+k*4:], math.Float32bits(m[k]))
			}
		}
		bv := addRaw(raw)
		accs = append(accs, accDef{BufferView: bv, ComponentType: 5126, Count: len(ms), Type: "MAT4"})
		return len(accs) - 1
	}
	addF32Scalar := func(vs []float32) int {
		raw := make([]byte, len(vs)*4)
		for i, v := range vs {
			binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(v))
		}
		bv := addRaw(raw)
		accs = append(accs, accDef{BufferView: bv, ComponentType: 5126, Count: len(vs), Type: "SCALAR", Min: []float64{float64(vs[0])}, Max: []float64{float64(vs[len(vs)-1])}})
		return len(accs) - 1
	}

	// Minimal 1x1 PNG bytes embedded as bufferView for PBR texture preservation check.
	tinyPNG := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
		0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0xf8, 0xcf, 0xc0, 0xf0,
		0x1f, 0x00, 0x05, 0x00, 0x01, 0xff, 0x89, 0x99, 0x3d, 0x1d, 0x00, 0x00,
		0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	imgBV := addRaw(tinyPNG)

	// Primitive 0: PBR face + body with facial morph targets and 8 source influences (JOINTS_0/1).
	p0Pos := addVec3([][3]float32{
		{0, 0.80, 0.14},    // v0: face (Head + Hair0_0)
		{0.05, 0.82, 0.13}, // v1: face (Head + Neck)
		{-0.05, 0.78, 0.13},
		{0.18, 0.44, 0.02}, // v3: 6 distinct target groups via JOINTS_0 + JOINTS_1 -> tests top-4 truncation!
	}, true)
	p0Norm := addVec3([][3]float32{{0, 0, 1}, {0, 0, 1}, {0, 0, 1}, {0, 0, 1}}, false)
	p0UV := addVec2([][2]float32{{0.5, 0.5}, {0.6, 0.5}, {0.4, 0.5}, {0.5, 0.2}})
	p0Idx := addU16Idx([]uint16{0, 1, 2, 1, 2, 3})
	p0J0 := addU16x4([][4]uint16{
		{5, 21, 0, 0},  // Head + Hair0_0 -> both fold to head
		{5, 4, 2, 0},   // Head + Neck + Chest
		{5, 27, 0, 0},  // Head + ExtraRibbon (inherits from Chest -> mantle)
		{7, 8, 12, 15}, // LeftUpperArm(armL), LeftLowerArm(cuffL), RightUpperArm(armR), LeftUpperLeg(legL)
	})
	p0W0 := addF32x4([][4]float32{
		{0.7, 0.3, 0, 0},
		{0.6, 0.3, 0.1, 0},
		{0.5, 0.5, 0, 0},
		{0.30, 0.25, 0.20, 0.12}, // sum 0.87
	})
	p0J1 := addU16x4([][4]uint16{
		{0, 0, 0, 0},
		{0, 0, 0, 0},
		{0, 0, 0, 0},
		{18, 23, 25, 0}, // RightUpperLeg(legR)=0.06, Skirt1_0(sashL)=0.04, Skirt5_0(sashR)=0.03 -> 7 targets total!
	})
	p0W1 := addF32x4([][4]float32{
		{0, 0, 0, 0},
		{0, 0, 0, 0},
		{0, 0, 0, 0},
		{0.06, 0.04, 0.03, 0},
	})
	// Facial morph targets: blink and aa.
	morphBlink := addVec3([][3]float32{{0, -0.01, 0}, {0, -0.01, 0}, {0, 0, 0}, {0, 0, 0}}, true)
	morphAA := addVec3([][3]float32{{0, -0.02, 0.01}, {0, 0, 0}, {0, -0.02, 0.01}, {0, 0, 0}}, true)

	// Primitive 1: Unlit double-sided cloak/sash/hair surface.
	p1Pos := addVec3([][3]float32{
		{0.12, 0.22, 0.10},  // Skirt1_0 + Skirt1_1 -> sashL
		{-0.12, 0.22, 0.10}, // Skirt5_0 + Skirt5_1 -> sashR
		{0.25, 0.33, 0.01},  // LeftHand + LeftIndexProximal -> cuffL
	}, true)
	p1Norm := addVec3([][3]float32{{0, 0, 1}, {0, 0, 1}, {0, 0, 1}}, false)
	p1Idx := addU16Idx([]uint16{0, 1, 2})
	p1J0 := addU16x4([][4]uint16{
		{23, 24, 0, 0},
		{25, 26, 0, 0},
		{9, 10, 8, 0},
	})
	p1W0 := addF32x4([][4]float32{
		{0.4, 0.6, 0, 0},
		{0.5, 0.5, 0, 0},
		{0.5, 0.3, 0.2, 0},
	})
	p1MorphZero := addVec3([][3]float32{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}}, true)

	ibms := make([]math3d.Mat4, len(joints))
	for i := range joints {
		inv, ok := world[i].Inverse()
		if !ok {
			t.Fatalf("singular matrix for joint %d", i)
		}
		ibms[i] = inv
	}
	ibmAcc := addMat4(ibms)

	animTime := addF32Scalar([]float32{0, 1})
	animRot := addF32x4([][4]float32{{0, 0, 0, 1}, {0, 0.2, 0, float32(math.Sqrt(1 - 0.04))}})

	// Build nodes: 0..len(joints)-1 are joints; len(joints) is HatAnchor (child of Head); len(joints)+1 is MeshNode.
	hatIdx := len(joints)
	meshNodeIdx := len(joints) + 1
	nodes := make([]map[string]any, len(joints)+2)
	children := make([][]int, len(joints))
	for i, j := range joints {
		if j.parent >= 0 {
			children[j.parent] = append(children[j.parent], i)
		}
	}
	children[5] = append(children[5], hatIdx) // HatAnchor under Head

	for i, j := range joints {
		n := map[string]any{
			"name":        j.name,
			"translation": []float64{j.trans[0], j.trans[1], j.trans[2]},
		}
		if j.rot != [4]float64{} {
			n["rotation"] = []float64{j.rot[0], j.rot[1], j.rot[2], j.rot[3]}
		}
		if len(children[i]) > 0 {
			n["children"] = children[i]
		}
		nodes[i] = n
	}
	nodes[hatIdx] = map[string]any{
		"name":        "HatAnchor",
		"translation": []float64{0, 0.30, 0.02},
	}
	nodes[meshNodeIdx] = map[string]any{
		"name": "AvatarMesh",
		"mesh": 0,
		"skin": 0,
	}

	jointIndices := make([]int, len(joints))
	for i := range joints {
		jointIndices[i] = i
	}

	doc := map[string]any{
		"asset":          map[string]any{"version": "2.0", "generator": "test"},
		"extensionsUsed": []string{"KHR_materials_unlit", "VRMC_springBone", "VRMC_vrm"},
		"extensions": map[string]any{
			"VRMC_springBone": map[string]any{"specVersion": "1.0"},
			// VRM 1.0 requires meta and a humanoid, and NSGo Game's glTF loader holds files to them.
			"VRMC_vrm": map[string]any{
				"specVersion": "1.0",
				"meta":        map[string]any{"name": "Fixture", "authors": []string{"Kiln"}, "licenseUrl": "https://vrm.dev/licenses/1.0/"},
				"humanoid":    map[string]any{"humanBones": map[string]any{"hips": map[string]any{"node": 0}}},
			},
		},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0, meshNodeIdx}},
		},
		"nodes": nodes,
		"skins": []map[string]any{
			{
				"name":                "VRMBody",
				"skeleton":            0,
				"joints":              jointIndices,
				"inverseBindMatrices": ibmAcc,
			},
		},
		"images": []map[string]any{
			{"bufferView": imgBV, "mimeType": "image/png"},
		},
		"textures": []map[string]any{
			{"source": 0},
		},
		"materials": []map[string]any{
			{
				"name": "FacePBR",
				"pbrMetallicRoughness": map[string]any{
					"baseColorTexture": map[string]any{"index": 0},
					"metallicFactor":   0.0,
					"roughnessFactor":  0.65,
				},
				"normalTexture": map[string]any{"index": 0},
			},
			{
				"name":        "CloakUnlit",
				"doubleSided": true,
				"pbrMetallicRoughness": map[string]any{
					"baseColorFactor": []float64{0.8, 0.2, 0.25, 1.0},
				},
				"extensions": map[string]any{
					"KHR_materials_unlit": map[string]any{},
				},
			},
		},
		"meshes": []map[string]any{
			{
				"name":    "Character",
				"weights": []float64{0, 0},
				"extras":  map[string]any{"targetNames": []string{"blink", "aa"}},
				"primitives": []map[string]any{
					{
						"material": 0,
						"indices":  p0Idx,
						"attributes": map[string]int{
							"POSITION":   p0Pos,
							"NORMAL":     p0Norm,
							"TEXCOORD_0": p0UV,
							"JOINTS_0":   p0J0,
							"WEIGHTS_0":  p0W0,
							"JOINTS_1":   p0J1,
							"WEIGHTS_1":  p0W1,
						},
						"targets": []map[string]int{
							{"POSITION": morphBlink},
							{"POSITION": morphAA},
						},
					},
					{
						"material": 1,
						"indices":  p1Idx,
						"attributes": map[string]int{
							"POSITION":  p1Pos,
							"NORMAL":    p1Norm,
							"JOINTS_0":  p1J0,
							"WEIGHTS_0": p1W0,
						},
						"targets": []map[string]int{
							{"POSITION": p1MorphZero},
							{"POSITION": p1MorphZero},
						},
					},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "Idle",
				"samplers": []map[string]any{
					{"input": animTime, "output": animRot, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 5, "path": "rotation"}},
				},
			},
		},
		"accessors":   accs,
		"bufferViews": bvs,
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
	}

	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}
	binBytes := bin.Bytes()
	for len(binBytes)%4 != 0 {
		binBytes = append(binBytes, 0)
	}
	totalLen := 12 + 8 + len(jsonBytes) + 8 + len(binBytes)
	out := make([]byte, 0, totalLen)
	var hdr [20]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 0x46546C67)
	binary.LittleEndian.PutUint32(hdr[4:8], 2)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(totalLen))
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(len(jsonBytes)))
	binary.LittleEndian.PutUint32(hdr[16:20], 0x4E4F534A)
	out = append(out, hdr[:]...)
	out = append(out, jsonBytes...)
	var binHdr [8]byte
	binary.LittleEndian.PutUint32(binHdr[0:4], uint32(len(binBytes)))
	binary.LittleEndian.PutUint32(binHdr[4:8], 0x004E4942)
	out = append(out, binHdr[:]...)
	out = append(out, binBytes...)
	return out, joints
}

const kaji13RemapYAML = `version: 1
skinName: KajiCompact
unmapped: inherit
identityRotation: true
joints:
  - name: coat
    pivot: [0, 0.365, 0]
    sources: [Hips, Spine]
  - name: head
    parent: coat
    pivotFrom: Head
    sources: [Neck, Head, "Hair*"]
  - name: mantle
    parent: coat
    pivotFrom: Chest
    sources: [Chest, UpperChest, LeftShoulder, RightShoulder]
  - name: armL
    parent: coat
    pivotFrom: LeftUpperArm
    sources: [LeftUpperArm]
  - name: cuffL
    parent: armL
    pivotFrom: LeftLowerArm
    sources: [LeftLowerArm, LeftHand, "Left*Thumb*", "Left*Index*", "Left*Middle*", "Left*Ring*", "Left*Little*"]
  - name: armR
    parent: coat
    pivotFrom: RightUpperArm
    sources: [RightUpperArm]
  - name: cuffR
    parent: armR
    pivotFrom: RightLowerArm
    sources: [RightLowerArm, RightHand, "Right*Thumb*", "Right*Index*", "Right*Middle*", "Right*Ring*", "Right*Little*"]
  - name: legL
    parent: coat
    pivotFrom: LeftUpperLeg
    sources: [LeftUpperLeg]
  - name: bootL
    parent: legL
    pivotFrom: LeftLowerLeg
    sources: [LeftLowerLeg, LeftFoot, LeftToes]
  - name: legR
    parent: coat
    pivotFrom: RightUpperLeg
    sources: [RightUpperLeg]
  - name: bootR
    parent: legR
    pivotFrom: RightLowerLeg
    sources: [RightLowerLeg, RightFoot, RightToes]
  - name: sashL
    parent: coat
    pivotFrom: Skirt1_0
    sources: ["Skirt[0-3]_*"]
  - name: sashR
    parent: coat
    pivotFrom: Skirt5_0
    sources: ["/^Skirt[4-7]_/"]
`

func TestRemapSkeletonGLBKaji13(t *testing.T) {
	srcGLB, _ := buildTestSkinnedGLB(t)
	spec, err := ParseSkeletonRemap([]byte(kaji13RemapYAML))
	if err != nil {
		t.Fatalf("ParseSkeletonRemap: %v", err)
	}

	out1, rep, err := RemapSkeletonGLB(srcGLB, spec)
	if err != nil {
		t.Fatalf("RemapSkeletonGLB: %v", err)
	}
	out2, _, err := RemapSkeletonGLB(srcGLB, spec)
	if err != nil {
		t.Fatalf("RemapSkeletonGLB second run: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatal("RemapSkeletonGLB is not deterministic across runs")
	}

	if rep.TargetJoints != 13 || rep.SourceJoints != 28 || rep.AffectedSkins != 1 || rep.Primitives != 2 || rep.Vertices != 7 {
		t.Fatalf("unexpected report summary: %+v", rep)
	}
	if rep.MaxInfluences > 4 {
		t.Fatalf("maxInfluences = %d, want <= 4", rep.MaxInfluences)
	}
	if rep.Mapping["ExtraRibbon"] != "mantle" {
		t.Errorf("ExtraRibbon mapped to %q, want inherited mantle", rep.Mapping["ExtraRibbon"])
	}
	if rep.Mapping["Hair0_1"] != "head" || rep.Mapping["Skirt1_1"] != "sashL" || rep.Mapping["Skirt5_1"] != "sashR" || rep.Mapping["LeftIndexProximal"] != "cuffL" {
		t.Errorf("unexpected chain mappings: %v", rep.Mapping)
	}
	if rep.RemovedChannels != 1 {
		t.Errorf("removedChannels = %d, want 1", rep.RemovedChannels)
	}

	// Parse output GLB via gltf.Load and verify hierarchy, IBMs, weights, morphs, materials, and accessory node.
	doc, err := gltf.Load(out1, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 13 {
		t.Fatalf("got %d skins / %d joints, want 1 / 13", len(doc.Skins), len(doc.Skins[0].Joints))
	}
	skin := doc.Skins[0]
	if skin.Name != "KajiCompact" {
		t.Errorf("skin name = %q, want KajiCompact", skin.Name)
	}

	wantOrder := []string{"coat", "head", "mantle", "armL", "cuffL", "armR", "cuffR", "legL", "bootL", "legR", "bootR", "sashL", "sashR"}
	jointPos := map[string]math3d.Vec3{}
	nodeWorld := make([]math3d.Mat4, len(doc.Nodes))
	nodeParent := make([]int, len(doc.Nodes))
	for i := range nodeParent {
		nodeParent[i] = -1
	}
	for p, n := range doc.Nodes {
		for _, c := range n.Children {
			nodeParent[c] = p
		}
	}
	var computeWorld func(int) math3d.Mat4
	computeWorld = func(idx int) math3d.Mat4 {
		n := doc.Nodes[idx]
		local := (math3d.Transform{Pos: n.Translation, Rot: n.Rotation, Scale: n.Scale}).ToMat4()
		if nodeParent[idx] >= 0 {
			return computeWorld(nodeParent[idx]).Mul(local)
		}
		return local
	}
	for i := range doc.Nodes {
		nodeWorld[i] = computeWorld(i)
	}

	for ji, ni := range skin.Joints {
		n := doc.Nodes[ni]
		if n.Name != wantOrder[ji] {
			t.Errorf("joint %d = %q, want %q", ji, n.Name, wantOrder[ji])
		}
		// identityRotation: true -> every target joint must have identity rotation [0,0,0,1].
		if math.Abs(float64(n.Rotation.X)) > 1e-6 || math.Abs(float64(n.Rotation.Y)) > 1e-6 || math.Abs(float64(n.Rotation.Z)) > 1e-6 || math.Abs(float64(n.Rotation.W)-1) > 1e-6 {
			t.Errorf("joint %s rotation = %v, want identity", n.Name, n.Rotation)
		}
		jointPos[n.Name] = math3d.Vec3{X: nodeWorld[ni][12], Y: nodeWorld[ni][13], Z: nodeWorld[ni][14]}
	}
	// Explicit pivot override for coat at (0, 0.365, 0).
	if p := jointPos["coat"]; math.Abs(float64(p.X)) > 1e-5 || math.Abs(float64(p.Y-0.365)) > 1e-5 || math.Abs(float64(p.Z)) > 1e-5 {
		t.Errorf("coat world pos = %v, want (0, 0.365, 0)", p)
	}
	// Non-joint child HatAnchor must be reparented under head.
	hatFound := false
	for i, n := range doc.Nodes {
		if n.Name == "HatAnchor" {
			hatFound = true
			if p := nodeParent[i]; p < 0 || doc.Nodes[p].Name != "head" {
				t.Errorf("HatAnchor parent = %d (%q), want head", p, doc.Nodes[max(0, p)].Name)
			}
		}
	}
	if !hatFound {
		t.Error("HatAnchor child node was dropped")
	}

	// Verify rest-pose skinning matrices preserve rest positions (world * IBM == identity) and weights sum to 1.0 ± 0.001 with <= 4 influences.
	ibms := skin.InverseBindMatrices
	if len(ibms) != len(skin.Joints) {
		t.Fatalf("len(InverseBindMatrices) = %d, want %d", len(ibms), len(skin.Joints))
	}
	for ji, ni := range skin.Joints {
		prod := nodeWorld[ni].Mul(ibms[ji])
		for r := range 4 {
			for c := range 4 {
				want := 0.0
				if r == c {
					want = 1.0
				}
				if math.Abs(float64(prod[c*4+r])-want) > 1e-4 {
					t.Fatalf("joint %d (%s) world*IBM[%d,%d] = %g, want %g", ji, doc.Nodes[ni].Name, r, c, prod[c*4+r], want)
				}
			}
		}
	}

	// Inspect raw JSON for preserved primitives, materials, extensions, morph targets, and dropped JOINTS_1/WEIGHTS_1.
	jsonLen := binary.LittleEndian.Uint32(out1[12:16])
	var rawDoc map[string]any
	if err := json.Unmarshal(out1[20:20+jsonLen], &rawDoc); err != nil {
		t.Fatal(err)
	}
	extUsed, _ := rawDoc["extensionsUsed"].([]any)
	hasUnlit := false
	for _, e := range extUsed {
		if e == "KHR_materials_unlit" {
			hasUnlit = true
		}
		if e == "VRMC_springBone" || e == "VRMC_vrm" {
			t.Errorf("stale VRM extension %v remained in extensionsUsed", e)
		}
	}
	if !hasUnlit {
		t.Error("KHR_materials_unlit missing from extensionsUsed")
	}
	if rootExt, ok := rawDoc["extensions"].(map[string]any); ok {
		if rootExt["VRMC_springBone"] != nil || rootExt["VRMC_vrm"] != nil {
			t.Errorf("stale VRM root extensions remained: %v", rootExt)
		}
	}

	mats := rawDoc["materials"].([]any)
	if len(mats) != 2 {
		t.Fatalf("got %d materials, want 2", len(mats))
	}
	m0 := mats[0].(map[string]any)
	if m0["normalTexture"] == nil || m0["pbrMetallicRoughness"].(map[string]any)["baseColorTexture"] == nil {
		t.Errorf("PBR maps lost on material 0: %v", m0)
	}
	m1 := mats[1].(map[string]any)
	if m1["doubleSided"] != true || m1["extensions"].(map[string]any)["KHR_materials_unlit"] == nil {
		t.Errorf("unlit/doubleSided lost on material 1: %v", m1)
	}

	mesh0 := rawDoc["meshes"].([]any)[0].(map[string]any)
	extras := mesh0["extras"].(map[string]any)
	if targets := extras["targetNames"].([]any); len(targets) != 2 || targets[0] != "blink" || targets[1] != "aa" {
		t.Errorf("morph targetNames corrupted: %v", targets)
	}
	prims := mesh0["primitives"].([]any)
	if len(prims) != 2 {
		t.Fatalf("got %d primitives, want 2", len(prims))
	}
	p0Raw := prims[0].(map[string]any)
	if targets := p0Raw["targets"].([]any); len(targets) != 2 {
		t.Errorf("primitive 0 has %d morph targets, want 2", len(targets))
	}
	p0Attrs := p0Raw["attributes"].(map[string]any)
	if p0Attrs["JOINTS_1"] != nil || p0Attrs["WEIGHTS_1"] != nil {
		t.Errorf("JOINTS_1/WEIGHTS_1 should be removed after folding to top-4: %v", p0Attrs)
	}

	// Verify every vertex's weights on both primitives via gltf.Parse.
	for pi, prim := range doc.Meshes[0].Primitives {
		js := prim.Joints0
		ws := prim.Weights0
		if len(js) == 0 || len(js) != len(ws) {
			t.Fatalf("prim %d unexpected JOINTS_0/WEIGHTS_0 lengths: %d vs %d", pi, len(js), len(ws))
		}
		for v := range ws {
			sum := float64(ws[v].X + ws[v].Y + ws[v].Z + ws[v].W)
			if math.Abs(sum-1.0) > 1e-3 {
				t.Errorf("prim %d v%d weight sum = %g, want 1.0 ± 0.001", pi, v, sum)
			}
			seen := map[uint16]bool{}
			wArr := [4]float32{ws[v].X, ws[v].Y, ws[v].Z, ws[v].W}
			for k := range 4 {
				if wArr[k] == 0 {
					continue
				}
				if int(js[v][k]) >= len(skin.Joints) {
					t.Errorf("prim %d v%d joint %d out of range", pi, v, js[v][k])
				}
				if seen[js[v][k]] {
					t.Errorf("prim %d v%d duplicate joint %d", pi, v, js[v][k])
				}
				seen[js[v][k]] = true
			}
		}
		// On prim 0 vertex 3, 7 distinct target joints were folded: top 4 (armL=0.30, cuffL=0.25, armR=0.20, legL=0.12) must survive and renormalize to 1.0.
		if pi == 0 {
			gotTop := []uint16{js[3][0], js[3][1], js[3][2], js[3][3]}
			wantTop := []uint16{3, 4, 5, 7} // armL, cuffL, armR, legL
			if !slices.Equal(gotTop, wantTop) {
				t.Errorf("prim 0 v3 top-4 joints = %v, want %v", gotTop, wantTop)
			}
			// Vertex 0 (Head 0.7 + Hair0_0 0.3) must collapse completely into head (index 1) with weight 1.0.
			if js[0][0] != 1 || math.Abs(float64(ws[0].X-1.0)) > 1e-5 || ws[0].Y != 0 {
				t.Errorf("prim 0 v0 = joints %v weights %v, want head=1.0", js[0], ws[0])
			}
		}
	}
}

func TestRemapSkeletonUnmappedPolicies(t *testing.T) {
	srcGLB, _ := buildTestSkinnedGLB(t)

	// unmapped: error must reject ExtraRibbon.
	errYAML := `version: 1
unmapped: error
joints:
  - name: coat
    sources: [Hips, Spine, Chest, UpperChest, Neck, Head, "Left*", "Right*", "Hair*", "Skirt*"]
`
	specErr, err := ParseSkeletonRemap([]byte(errYAML))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := RemapSkeletonGLB(srcGLB, specErr); err == nil || !strings.Contains(err.Error(), "ExtraRibbon") {
		t.Fatalf("unmapped: error got %v, want error mentioning ExtraRibbon", err)
	}

	// unmapped: fallback routes ExtraRibbon to the explicit fallback joint rather than its parent.
	fbYAML := `version: 1
unmapped: fallback
fallback: coat
joints:
  - name: coat
    sources: [Hips, Spine]
  - name: mantle
    parent: coat
    sources: [Chest, UpperChest, Neck, Head, "Left*", "Right*", "Hair*", "Skirt*"]
`
	specFB, err := ParseSkeletonRemap([]byte(fbYAML))
	if err != nil {
		t.Fatal(err)
	}
	_, rep, err := RemapSkeletonGLB(srcGLB, specFB)
	if err != nil {
		t.Fatalf("unmapped: fallback: %v", err)
	}
	if rep.Mapping["ExtraRibbon"] != "coat" {
		t.Errorf("ExtraRibbon mapped to %q, want fallback coat", rep.Mapping["ExtraRibbon"])
	}
	if !slices.Contains(rep.Unmapped, "ExtraRibbon") {
		t.Errorf("rep.Unmapped = %v, want ExtraRibbon listed", rep.Unmapped)
	}
}
