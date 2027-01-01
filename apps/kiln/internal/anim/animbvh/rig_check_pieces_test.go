package animbvh

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
)

// boxFigureJoints are a humanoid's joints about the origin, name, parent and place.
var boxFigureJoints = []struct {
	name   string
	parent int
	at     [3]float32
}{
	{"Hips", -1, [3]float32{0, 0.9, 0}}, {"Spine", 0, [3]float32{0, 1.0, 0}}, {"Chest", 1, [3]float32{0, 1.2, 0}}, {"Head", 2, [3]float32{0, 1.5, 0}},
	{"LeftUpperArm", 2, [3]float32{0.2, 1.4, 0}}, {"LeftLowerArm", 4, [3]float32{0.45, 1.4, 0}},
	{"RightUpperArm", 2, [3]float32{-0.2, 1.4, 0}}, {"RightLowerArm", 6, [3]float32{-0.45, 1.4, 0}},
	{"LeftUpperLeg", 0, [3]float32{0.1, 0.85, 0}}, {"LeftLowerLeg", 8, [3]float32{0.1, 0.45, 0}},
	{"RightUpperLeg", 0, [3]float32{-0.1, 0.85, 0}}, {"RightLowerLeg", 10, [3]float32{-0.1, 0.45, 0}},
	{"LeftInnerBrow", 3, [3]float32{0.03, 1.7, 0.1}},
}

// boxFigure is a figure of eleven boxes, each on the bone its name gives, weighted by weigh, which returns the second bone of a vertex and its share.
func boxFigure(t *testing.T, weigh func(bone int, p [3]float32) (int, float32)) []byte {
	t.Helper()
	parts := []struct {
		bone   int
		lo, hi [3]float32
	}{
		{0, [3]float32{-0.17, 0.82, -0.1}, [3]float32{0.17, 0.99, 0.1}}, {2, [3]float32{-0.19, 1.0, -0.1}, [3]float32{0.19, 1.47, 0.1}}, {3, [3]float32{-0.09, 1.48, -0.1}, [3]float32{0.09, 1.75, 0.1}},
		{4, [3]float32{0.2, 1.35, -0.05}, [3]float32{0.44, 1.45, 0.05}}, {5, [3]float32{0.45, 1.35, -0.05}, [3]float32{0.75, 1.45, 0.05}},
		{6, [3]float32{-0.44, 1.35, -0.05}, [3]float32{-0.2, 1.45, 0.05}}, {7, [3]float32{-0.75, 1.35, -0.05}, [3]float32{-0.45, 1.45, 0.05}},
		{8, [3]float32{0.03, 0.46, -0.07}, [3]float32{0.17, 0.81, 0.07}}, {9, [3]float32{0.03, 0, -0.07}, [3]float32{0.17, 0.45, 0.07}},
		{10, [3]float32{-0.17, 0.46, -0.07}, [3]float32{-0.03, 0.81, 0.07}}, {11, [3]float32{-0.17, 0, -0.07}, [3]float32{-0.03, 0.45, 0.07}},
	}
	var pos, joints, weights, index, inverse bytes.Buffer
	put := func(b *bytes.Buffer, v ...any) {
		for _, x := range v {
			_ = binary.Write(b, binary.LittleEndian, x)
		}
	}
	n := 0
	for _, p := range parts {
		for c := range 8 {
			q := p.lo
			for a := range 3 {
				if c>>a&1 == 1 {
					q[a] = p.hi[a]
				}
			}
			second, share := weigh(p.bone, q)
			put(&pos, q)
			put(&joints, [4]uint16{uint16(p.bone), uint16(second)})
			put(&weights, [4]float32{1 - share, share})
		}
		for _, f := range [][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
			for _, k := range []int{0, 1, 2, 0, 2, 3} {
				put(&index, uint16(n+f[k]))
			}
		}
		n += 8
	}
	var nodes []map[string]any
	var skin []int
	for i, j := range boxFigureJoints {
		at := j.at
		if j.parent >= 0 {
			for a := range 3 {
				at[a] -= boxFigureJoints[j.parent].at[a]
			}
		}
		node := map[string]any{"name": j.name, "translation": at}
		var kids []int
		for c, k := range boxFigureJoints {
			if k.parent == i {
				kids = append(kids, c)
			}
		}
		if kids != nil {
			node["children"] = kids
		}
		nodes, skin = append(nodes, node), append(skin, i)
		put(&inverse, [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, -j.at[0], -j.at[1], -j.at[2], 1})
	}
	nodes = append(nodes, map[string]any{"name": "figure", "mesh": 0, "skin": 0})
	var bin bytes.Buffer
	var views, accessors []map[string]any
	add := func(b *bytes.Buffer, component int, kind string, count int) int {
		views = append(views, map[string]any{"buffer": 0, "byteOffset": bin.Len(), "byteLength": b.Len()})
		bin.Write(b.Bytes())
		accessors = append(accessors, map[string]any{"bufferView": len(views) - 1, "componentType": component, "type": kind, "count": count})
		return len(views) - 1
	}
	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"}, "scenes": []any{map[string]any{"nodes": []int{0, len(nodes) - 1}}}, "nodes": nodes,
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{
			"POSITION": add(&pos, rigchkCompFloat, "VEC3", n), "JOINTS_0": add(&joints, rigchkCompUShort, "VEC4", n), "WEIGHTS_0": add(&weights, rigchkCompFloat, "VEC4", n),
		}, "indices": add(&index, rigchkCompUShort, "SCALAR", index.Len()/2)}}}},
		"skins": []any{map[string]any{"joints": skin, "inverseBindMatrices": add(&inverse, rigchkCompFloat, "MAT4", len(skin))}},
	}
	doc["bufferViews"], doc["accessors"], doc["buffers"] = views, accessors, []any{map[string]any{"byteLength": bin.Len()}}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var out bytes.Buffer
	put(&out, uint32(0x46546C67), uint32(2), uint32(28+len(js)+bin.Len()), uint32(len(js)), uint32(0x4E4F534A), js, uint32(bin.Len()), uint32(0x004E4942), bin.Bytes())
	return out.Bytes()
}

// TestRigCheckPieces bends a figure of boxes. Each on its own bone passes without stretching anywhere. Blended toward the bone above it, as smooth weights are, every limb's box fails, naming the bones it follows and the one it belongs to. An inner thigh that follows the other leg is a crossed limb.
func TestRigCheckPieces(t *testing.T) {
	check := func(weigh func(int, [3]float32) (int, float32)) (RigCheckReport, []string) {
		t.Helper()
		rep, err := CheckRig(boxFigure(t, weigh), RigCheckOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var codes []string
		for _, is := range rep.Issues {
			if is.Severity == RigCheckError {
				codes = append(codes, is.Code)
			}
		}
		return rep, codes
	}

	rep, codes := check(func(int, [3]float32) (int, float32) { return 0, 0 })
	if len(codes) > 0 || !rep.Jointed || rep.PieceCount != 11 || rep.MaxStretch != 0 {
		t.Errorf("each box on its bone: errors %v, jointed %v, %d pieces, stretch %.3f", codes, rep.Jointed, rep.PieceCount, rep.MaxStretch)
	}

	rep, codes = check(func(bone int, p [3]float32) (int, float32) {
		if up := boxFigureJoints[bone].parent; bone >= 4 {
			d := 0.0
			for a := range 3 {
				d += math.Pow(float64(p[a]-boxFigureJoints[bone].at[a]), 2)
			}
			return up, float32(math.Max(0, 0.5-2*math.Sqrt(d)))
		}
		return 0, 0
	})
	if !slices.Contains(codes, "solid_piece_bends") || rep.MaxStretch < 0.03 {
		t.Errorf("blended boxes: errors %v, stretch %.3f", codes, rep.MaxStretch)
	}
	for _, p := range rep.Pieces {
		if p.Bends && (len(p.Bones) < 2 || len(p.Expected) != 1 || p.StretchJoint == "") {
			t.Errorf("a piece that bends reports %+v", p)
		}
	}

	_, codes = check(func(bone int, p [3]float32) (int, float32) {
		if bone == 3 && p[1] > 1.7 && p[2] > 0 {
			return 12, 0.9
		}
		return 0, 0
	})
	if len(codes) > 0 {
		t.Errorf("a brow that moves on a solid head: errors %v", codes)
	}

	_, codes = check(func(bone int, p [3]float32) (int, float32) {
		if bone >= 8 && math.Abs(float64(p[0])) < 0.05 {
			// 8 and 9 are the left leg's bones, 10 and 11 the right one's.
			return (bone-8+2)%4 + 8, 0.4
		}
		return 0, 0
	})
	if !slices.Contains(codes, "crossed_limb_weight") {
		t.Errorf("thighs that follow each other: errors %v", codes)
	}
}

// TestRigCheckRange turns each joint as far as it goes on a body, whatever convention names it.
func TestRigCheckRange(t *testing.T) {
	for name, want := range map[string]float64{
		"LeftUpperArm": 70, "RightLowerArm": 100, "LeftUpperLeg": 70, "RightLowerLeg": 100, "LeftHand": 50, "RightFoot": 35, "LeftShoulder": 20, "Spine": 20, "Chest": 20, "UpperChest": 20, "Neck": 35, "Head": 35,
		"mixamorig:LeftForeArm": 100, "mixamorig:RightUpLeg": 70, "thigh_l": 70, "calf_r": 100, "upperarm_l": 70, "lowerarm_r": 100, "clavicle_l": 20,
		"Tail1": 45, "Skirt_L_1": 45, "LeftIndexProximal": 45,
	} {
		if got := rigchkRange(name); got != want {
			t.Errorf("%s turns %.0f degrees, want %.0f", name, got, want)
		}
	}
}

// TestRigCheckTails ends the hips at the spine and the chest at the neck, though a limb comes first among their children.
func TestRigCheckTails(t *testing.T) {
	sm := rigchkSkinMesh{bones: []autorig.Bone{
		{Name: "Hips", Parent: -1, Head: [3]float64{0, 0.9, 0}}, {Name: "thigh_l", Parent: 0, Head: [3]float64{0.1, 0.85, 0}}, {Name: "thigh_r", Parent: 0, Head: [3]float64{-0.1, 0.85, 0}}, {Name: "Spine", Parent: 0, Head: [3]float64{0, 1, 0}},
		{Name: "Chest", Parent: 3, Head: [3]float64{0, 1.2, 0}}, {Name: "LeftShoulder", Parent: 4, Head: [3]float64{0.02, 1.45, 0}}, {Name: "Neck", Parent: 4, Head: [3]float64{0, 1.45, 0.05}},
	}}
	rigchkTails(&sm)
	for _, c := range [][2]int{{0, 3}, {4, 6}} {
		if got, want := sm.bones[c[0]].Tail, sm.bones[c[1]].Head; got != want {
			t.Errorf("%s ends at %v, want at %s, %v", sm.bones[c[0]].Name, got, sm.bones[c[1]].Name, want)
		}
	}
}

// TestRigCheckBrokenIndices reads triangles whose indices lie far outside the mesh, some of them above half the range of 32 bits, without crashing.
func TestRigCheckBrokenIndices(t *testing.T) {
	d := boxFigure(t, func(int, [3]float32) (int, float32) { return 0, 0 })
	n := binary.LittleEndian.Uint32(d[12:])
	var doc map[string]any
	if err := json.Unmarshal(d[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	// The bytes of the inverse bind matrices, read as indices: 0, 1 as a float and negative floats.
	accessors := doc["accessors"].([]any)
	prim := doc["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	matrices := doc["skins"].([]any)[0].(map[string]any)["inverseBindMatrices"].(float64)
	accessors[int(prim["indices"].(float64))] = map[string]any{"bufferView": matrices, "componentType": rigchkCompUInt, "type": "SCALAR", "count": 16 * len(boxFigureJoints)}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	out := binary.LittleEndian.AppendUint32(slices.Clone(d[:8]), uint32(20+len(js))+uint32(len(d))-20-n)
	out = append(binary.LittleEndian.AppendUint32(out, uint32(len(js))), d[16:20]...)
	out = append(append(out, js...), d[20+n:]...)
	if _, err := CheckRig(out, RigCheckOptions{}); err != nil {
		t.Fatal(err)
	}
}
