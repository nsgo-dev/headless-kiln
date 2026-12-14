package author

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

// makeTestBoxGLB builds a valid binary glTF with a single box mesh spanning [min..max],
// a material, and optional humanoid skeleton + skin + animation.
func makeTestBoxGLB(t *testing.T, minP, maxP [3]float32, rigged bool) []byte {
	t.Helper()
	// 8 corners of the AABB as float32 VEC3 positions.
	verts := [][3]float32{
		{minP[0], minP[1], minP[2]},
		{maxP[0], minP[1], minP[2]},
		{maxP[0], maxP[1], minP[2]},
		{minP[0], maxP[1], minP[2]},
		{minP[0], minP[1], maxP[2]},
		{maxP[0], minP[1], maxP[2]},
		{maxP[0], maxP[1], maxP[2]},
		{minP[0], maxP[1], maxP[2]},
	}
	indices := []uint16{
		0, 1, 2, 0, 2, 3,
		4, 6, 5, 4, 7, 6,
		0, 4, 5, 0, 5, 1,
		2, 6, 7, 2, 7, 3,
		0, 3, 7, 0, 7, 4,
		1, 5, 6, 1, 6, 2,
	}

	var bin []byte
	posOff := 0
	for _, v := range verts {
		for _, c := range v {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(c))
		}
	}
	posLen := len(bin) - posOff
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	idxOff := len(bin)
	for _, idx := range indices {
		bin = binary.LittleEndian.AppendUint16(bin, idx)
	}
	idxLen := len(bin) - idxOff
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	bufferViews := []map[string]any{
		{"buffer": 0, "byteOffset": posOff, "byteLength": posLen, "target": 34962},
		{"buffer": 0, "byteOffset": idxOff, "byteLength": idxLen, "target": 34963},
	}
	accessors := []map[string]any{
		{
			"bufferView":    0,
			"componentType": 5126,
			"count":         len(verts),
			"type":          "VEC3",
			"min":           []float32{minP[0], minP[1], minP[2]},
			"max":           []float32{maxP[0], maxP[1], maxP[2]},
		},
		{
			"bufferView":    1,
			"componentType": 5123,
			"count":         len(indices),
			"type":          "SCALAR",
		},
	}

	nodes := []map[string]any{
		{"name": "BodyMesh", "mesh": 0},
	}
	sceneNodes := []int{0}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0", "generator": "kiln-test"},
		"materials":   []map[string]any{{"name": "DefaultMat", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.8, 0.7, 0.6, 1}}}},
		"meshes":      []map[string]any{{"name": "BodyMesh", "primitives": []map[string]any{{"attributes": map[string]int{"POSITION": 0}, "indices": 1, "material": 0}}}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	if rigged {
		// Node 0: BodyMesh (skinned), Node 1: Hips, 2: Spine, 3: Chest, 4: Head,
		// 5: LeftHand, 6: RightHand, 7: LeftUpperLeg, 8: RightUpperLeg, 9: LeftFoot, 10: RightFoot.
		nodes[0]["skin"] = 0
		nodes = append(nodes,
			map[string]any{"name": "Hips", "translation": []float64{0, 0.9, 0}, "children": []int{2, 7, 8}},
			map[string]any{"name": "Spine", "translation": []float64{0, 0.15, 0}, "children": []int{3}},
			map[string]any{"name": "Chest", "translation": []float64{0, 0.25, 0}, "children": []int{4, 5, 6}},
			map[string]any{"name": "Head", "translation": []float64{0, 0.25, 0}},
			map[string]any{"name": "LeftHand", "translation": []float64{0.6, 0.0, 0}},
			map[string]any{"name": "RightHand", "translation": []float64{-0.6, 0.0, 0}},
			map[string]any{"name": "LeftUpperLeg", "translation": []float64{0.1, -0.05, 0}, "children": []int{9}},
			map[string]any{"name": "RightUpperLeg", "translation": []float64{-0.1, -0.05, 0}, "children": []int{10}},
			map[string]any{"name": "LeftFoot", "translation": []float64{0, -0.85, 0}},
			map[string]any{"name": "RightFoot", "translation": []float64{0, -0.85, 0}},
		)
		sceneNodes = append(sceneNodes, 1)

		// Add minimal animation channel targeting Head (node 4) to verify animation preservation.
		tOff := len(bin)
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(0.0))
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(1.0))
		tLen := len(bin) - tOff

		rOff := len(bin)
		for _, q := range [][4]float32{{0, 0, 0, 1}, {0, 0.3826834, 0, 0.9238795}} {
			for _, c := range q {
				bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(c))
			}
		}
		rLen := len(bin) - rOff

		bufferViews = append(bufferViews,
			map[string]any{"buffer": 0, "byteOffset": tOff, "byteLength": tLen},
			map[string]any{"buffer": 0, "byteOffset": rOff, "byteLength": rLen},
		)
		accessors = append(accessors,
			map[string]any{"bufferView": 2, "componentType": 5126, "count": 2, "type": "SCALAR", "min": []float32{0}, "max": []float32{1}},
			map[string]any{"bufferView": 3, "componentType": 5126, "count": 2, "type": "VEC4"},
		)
		doc["bufferViews"] = bufferViews
		doc["accessors"] = accessors
		doc["skins"] = []map[string]any{
			{"name": "HumanoidSkin", "joints": []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "skeleton": 1},
		}
		doc["animations"] = []map[string]any{
			{
				"name":     "Idle",
				"samplers": []map[string]any{{"input": 2, "output": 3, "interpolation": "LINEAR"}},
				"channels": []map[string]any{{"sampler": 0, "target": map[string]any{"node": 4, "path": "rotation"}}},
			},
		}
	}

	doc["buffers"] = []map[string]any{{"byteLength": len(bin)}}
	doc["nodes"] = nodes
	doc["scenes"] = []map[string]any{{"nodes": sceneNodes}}
	doc["scene"] = 0

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return packGLBBytes(jb, bin)
}

func TestParseSocketSpec(t *testing.T) {
	cases := []struct {
		raw    string
		name   string
		parent string
		pos    [3]float64
		rot    [3]float64
		hasRot bool
	}{
		{"socket_muzzle", "socket_muzzle", "", [3]float64{}, [3]float64{}, false},
		{"socket_hand_r:RightHand", "socket_hand_r", "RightHand", [3]float64{}, [3]float64{}, false},
		{"socket_hand_r:RightHand:0,0.05,0.02", "socket_hand_r", "RightHand", [3]float64{0, 0.05, 0.02}, [3]float64{}, false},
		{"socket_hand_r:RightHand:0,0.05,0.02:0,90,0", "socket_hand_r", "RightHand", [3]float64{0, 0.05, 0.02}, [3]float64{0, 90, 0}, true},
		{"socket_muzzle::0,0.1,0.5", "socket_muzzle", "", [3]float64{0, 0.1, 0.5}, [3]float64{}, false},
		{"socket_muzzle::0,0.1,0.5:0,180,0", "socket_muzzle", "", [3]float64{0, 0.1, 0.5}, [3]float64{0, 180, 0}, true},
		{"socket_hand_r:mixamorig:RightHand:0.1,0.2,0.3", "socket_hand_r", "mixamorig:RightHand", [3]float64{0.1, 0.2, 0.3}, [3]float64{}, false},
		{"socket_hand_r:mixamorig:RightHand:0.1,0.2,0.3:10,20,30", "socket_hand_r", "mixamorig:RightHand", [3]float64{0.1, 0.2, 0.3}, [3]float64{10, 20, 30}, true},
	}
	for _, tc := range cases {
		got, err := ParseSocketSpec(tc.raw)
		if err != nil {
			t.Fatalf("ParseSocketSpec(%q) unexpected error: %v", tc.raw, err)
		}
		if got.Name != tc.name || got.Parent != tc.parent || got.LocalPosition != tc.pos || got.LocalEulerDeg != tc.rot || got.HasRotation != tc.hasRot {
			t.Errorf("ParseSocketSpec(%q) = %+v, want name=%q parent=%q pos=%v rot=%v hasRot=%v",
				tc.raw, got, tc.name, tc.parent, tc.pos, tc.rot, tc.hasRot)
		}
	}

	for _, bad := range []string{"", ":parent", "socket_a:root:1,2", "socket_a:root:a,b,c"} {
		if _, err := ParseSocketSpec(bad); err == nil {
			t.Errorf("ParseSocketSpec(%q) expected error, got nil", bad)
		}
	}
}

func TestEulerQuatRoundTrip(t *testing.T) {
	angles := [][3]float64{
		{0, 0, 0},
		{90, 0, 0},
		{0, 90, 0},
		{0, 0, 90},
		{0, 180, 0},
		{-45, 30, 60},
	}
	for _, a := range angles {
		q := EulerDegToQuat(a[0], a[1], a[2])
		back := QuatToEulerDeg(q)
		q2 := EulerDegToQuat(back[0], back[1], back[2])
		dot := math.Abs(q[0]*q2[0] + q[1]*q2[1] + q[2]*q2[2] + q[3]*q2[3])
		if math.Abs(dot-1) > 1e-6 {
			t.Errorf("EulerDegToQuat(%v) round-trip mismatch: q=%v back=%v q2=%v dot=%v", a, q, back, q2, dot)
		}
	}
}

func TestSocketsAddListUpdateRemove(t *testing.T) {
	base := makeTestBoxGLB(t, [3]float32{-0.3, 0, -0.2}, [3]float32{0.3, 1.7, 0.2}, true)

	// Add two sockets: one parented to RightHand bone, one at scene root with 90deg Y rotation.
	spec1, err := ParseSocketSpec("socket_weapon:RightHand:0,0.05,0.1:0,90,0")
	if err != nil {
		t.Fatal(err)
	}
	spec2, err := ParseSocketSpec("custom_beacon::0,2.0,0:0,180,0")
	if err != nil {
		t.Fatal(err)
	}
	out, rep, err := UpsertSockets(base, []SocketSpec{spec1, spec2})
	if err != nil {
		t.Fatalf("UpsertSockets: %v", err)
	}
	if len(rep.Added) != 2 || len(rep.Updated) != 0 {
		t.Fatalf("unexpected edit report: %+v", rep)
	}

	// Verify GLB loads cleanly via NSGo Game gltf.Load.
	if _, err := gltf.Load(out, nil); err != nil {
		t.Fatalf("gltf.Load on updated GLB failed: %v", err)
	}

	sockets, err := ListSockets(out)
	if err != nil {
		t.Fatalf("ListSockets: %v", err)
	}
	if len(sockets) != 2 {
		t.Fatalf("expected 2 sockets, got %d: %+v", len(sockets), sockets)
	}

	byName := map[string]SocketEntry{}
	for _, s := range sockets {
		byName[s.Name] = s
	}

	ws := byName["socket_weapon"]
	if ws.Parent != "RightHand" || !ws.ParentIsBone {
		t.Errorf("socket_weapon parent = %q (isBone=%v), want RightHand (true)", ws.Parent, ws.ParentIsBone)
	}
	// RightHand world pos is Hips(0,0.9,0) + Spine(0,0.15,0) + Chest(0,0.25,0) + RightHand(-0.6,0,0) = (-0.6, 1.3, 0).
	// Plus local (0, 0.05, 0.1) = (-0.6, 1.35, 0.1).
	assertVec3Close(t, "socket_weapon.WorldPosition", ws.WorldPosition, [3]float64{-0.6, 1.35, 0.1}, 1e-4)
	// Rotated +90 deg around Y maps +Z forward to +X.
	assertVec3Close(t, "socket_weapon.WorldForward", ws.WorldForward, [3]float64{1, 0, 0}, 1e-4)
	assertVec3Close(t, "socket_weapon.WorldUp", ws.WorldUp, [3]float64{0, 1, 0}, 1e-4)

	cb := byName["custom_beacon"]
	if cb.Parent != "" || cb.ParentIndex != -1 || cb.ParentIsBone {
		t.Errorf("custom_beacon should be root-parented, got %+v", cb)
	}
	assertVec3Close(t, "custom_beacon.WorldPosition", cb.WorldPosition, [3]float64{0, 2.0, 0}, 1e-4)
	assertVec3Close(t, "custom_beacon.WorldForward", cb.WorldForward, [3]float64{0, 0, -1}, 1e-4)

	// Update existing socket: reparent socket_weapon to LeftHand.
	updSpec, _ := ParseSocketSpec("socket_weapon:LeftHand:0,0,0")
	out2, rep2, err := UpsertSockets(out, []SocketSpec{updSpec})
	if err != nil {
		t.Fatalf("update UpsertSockets: %v", err)
	}
	if len(rep2.Updated) != 1 || len(rep2.Added) != 0 {
		t.Fatalf("expected 1 updated, got %+v", rep2)
	}
	sockets2, err := ListSockets(out2)
	if err != nil {
		t.Fatal(err)
	}
	if len(sockets2) != 2 {
		t.Fatalf("expected 2 sockets after update, got %d", len(sockets2))
	}
	for _, s := range sockets2 {
		if s.Name == "socket_weapon" {
			if s.Parent != "LeftHand" || !s.ParentIsBone {
				t.Errorf("reparented socket_weapon parent = %q (isBone=%v), want LeftHand", s.Parent, s.ParentIsBone)
			}
			assertVec3Close(t, "reparented WorldPosition", s.WorldPosition, [3]float64{0.6, 1.3, 0}, 1e-4)
		}
	}

	// Refuse to overwrite or remove a bone or mesh.
	if _, _, err := UpsertSockets(out2, []SocketSpec{{Name: "Head"}}); err == nil {
		t.Error("expected error when overwriting skeleton bone Head")
	}
	if _, _, err := RemoveSockets(out2, []string{"BodyMesh"}); err == nil {
		t.Error("expected error when removing mesh node BodyMesh")
	}

	// Remove custom_beacon and verify skins, animations, materials, and BIN are preserved.
	out3, rrep, err := RemoveSockets(out2, []string{"custom_beacon"})
	if err != nil {
		t.Fatalf("RemoveSockets: %v", err)
	}
	if len(rrep.Removed) != 1 || rrep.Removed[0] != "custom_beacon" {
		t.Fatalf("unexpected remove report: %+v", rrep)
	}
	gd, err := gltf.Load(out3, nil)
	if err != nil {
		t.Fatalf("gltf.Load after remove failed: %v", err)
	}
	if len(gd.Meshes) != 1 || len(gd.Skins) != 1 || len(gd.Animations) != 1 || len(gd.Materials) != 1 {
		t.Errorf("expected meshes=1 skins=1 animations=1 materials=1, got %d %d %d %d",
			len(gd.Meshes), len(gd.Skins), len(gd.Animations), len(gd.Materials))
	}
	sockets3, err := ListSockets(out3)
	if err != nil {
		t.Fatal(err)
	}
	if len(sockets3) != 1 || sockets3[0].Name != "socket_weapon" {
		t.Errorf("expected only socket_weapon remaining, got %+v", sockets3)
	}
}

func TestAutoPlaceCharacterRiggedAndUnrigged(t *testing.T) {
	wantNames := []string{
		"socket_hand_r", "socket_hand_l", "socket_head", "socket_back",
		"socket_hip_l", "socket_hip_r", "socket_foot_l", "socket_foot_r", "socket_vfx_chest",
	}

	// 1. Rigged character: all 9 sockets should attach to humanoid bones.
	riggedGLB := makeTestBoxGLB(t, [3]float32{-0.65, 0, -0.15}, [3]float32{0.65, 1.7, 0.15}, true)
	outRigged, rep, err := AutoPlaceSockets(riggedGLB, SocketPresetCharacter)
	if err != nil {
		t.Fatalf("AutoPlaceSockets(character rigged): %v", err)
	}
	if len(rep.Added) != len(wantNames) {
		t.Fatalf("expected %d added sockets, got %d", len(wantNames), len(rep.Added))
	}
	if _, err := gltf.Load(outRigged, nil); err != nil {
		t.Fatalf("gltf.Load(outRigged): %v", err)
	}
	sockets, err := ListSockets(outRigged)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]SocketEntry{}
	for _, s := range sockets {
		byName[s.Name] = s
	}
	wantParents := map[string]string{
		"socket_hand_r":    "RightHand",
		"socket_hand_l":    "LeftHand",
		"socket_head":      "Head",
		"socket_back":      "Chest",
		"socket_hip_l":     "Hips",
		"socket_hip_r":     "Hips",
		"socket_foot_l":    "LeftFoot",
		"socket_foot_r":    "RightFoot",
		"socket_vfx_chest": "Chest",
	}
	for name, wantParent := range wantParents {
		s, ok := byName[name]
		if !ok {
			t.Fatalf("missing socket %q", name)
		}
		if s.Parent != wantParent || !s.ParentIsBone {
			t.Errorf("%s parent = %q (isBone=%v), want %q (true)", name, s.Parent, s.ParentIsBone, wantParent)
		}
	}
	if byName["socket_vfx_chest"].WorldPosition[2] <= byName["socket_back"].WorldPosition[2] {
		t.Errorf("expected socket_vfx_chest Z (%g) > socket_back Z (%g)",
			byName["socket_vfx_chest"].WorldPosition[2], byName["socket_back"].WorldPosition[2])
	}

	// 2. Static unrigged character: all 9 sockets placed on root via anatomical bounds.
	staticGLB := makeTestBoxGLB(t, [3]float32{-0.5, 0, -0.2}, [3]float32{0.5, 1.8, 0.2}, false)
	outStatic, _, err := AutoPlaceSockets(staticGLB, SocketPresetCharacter)
	if err != nil {
		t.Fatalf("AutoPlaceSockets(character static): %v", err)
	}
	staticSockets, err := ListSockets(outStatic)
	if err != nil {
		t.Fatal(err)
	}
	if len(staticSockets) != len(wantNames) {
		t.Fatalf("expected %d static character sockets, got %d", len(wantNames), len(staticSockets))
	}
	staticMap := map[string]SocketEntry{}
	for _, s := range staticSockets {
		staticMap[s.Name] = s
		if s.Parent != "" || s.ParentIsBone {
			t.Errorf("static socket %q should be root-parented, got parent=%q", s.Name, s.Parent)
		}
	}
	if staticMap["socket_head"].WorldPosition[1] <= staticMap["socket_foot_l"].WorldPosition[1] {
		t.Errorf("expected socket_head higher than socket_foot_l")
	}
	if staticMap["socket_hand_l"].WorldPosition[0] <= staticMap["socket_hand_r"].WorldPosition[0] {
		t.Errorf("expected socket_hand_l (+X) > socket_hand_r (-X)")
	}
}

func TestAutoPlaceWeaponVehicleProp(t *testing.T) {
	// Weapon (melee sword elongated along +Y).
	swordGLB := makeTestBoxGLB(t, [3]float32{-0.08, 0, -0.02}, [3]float32{0.08, 1.2, 0.02}, false)
	outSword, _, err := AutoPlaceSockets(swordGLB, SocketPresetWeapon)
	if err != nil {
		t.Fatalf("AutoPlaceSockets(weapon sword): %v", err)
	}
	swordSockets, err := ListSockets(outSword)
	if err != nil {
		t.Fatal(err)
	}
	wantWeapon := []string{"socket_grip", "socket_muzzle", "socket_tip", "socket_sight", "socket_vfx_trail_start", "socket_vfx_trail_end"}
	assertSocketNames(t, "weapon(sword)", swordSockets, wantWeapon)

	// Weapon (rifle elongated along +Z).
	rifleGLB := makeTestBoxGLB(t, [3]float32{-0.05, 0, 0}, [3]float32{0.05, 0.25, 0.9}, false)
	outRifle, _, err := AutoPlaceSockets(rifleGLB, SocketPresetWeapon)
	if err != nil {
		t.Fatalf("AutoPlaceSockets(weapon rifle): %v", err)
	}
	rifleSockets, err := ListSockets(outRifle)
	if err != nil {
		t.Fatal(err)
	}
	assertSocketNames(t, "weapon(rifle)", rifleSockets, wantWeapon)

	// Vehicle.
	carGLB := makeTestBoxGLB(t, [3]float32{-1.0, 0, -2.2}, [3]float32{1.0, 1.5, 2.2}, false)
	outCar, _, err := AutoPlaceSockets(carGLB, SocketPresetVehicle)
	if err != nil {
		t.Fatalf("AutoPlaceSockets(vehicle): %v", err)
	}
	carSockets, err := ListSockets(outCar)
	if err != nil {
		t.Fatal(err)
	}
	wantVehicle := []string{
		"socket_driver", "socket_wheel_fl", "socket_wheel_fr", "socket_wheel_rl", "socket_wheel_rr",
		"socket_headlight_l", "socket_headlight_r", "socket_exhaust", "socket_roof_mount",
	}
	assertSocketNames(t, "vehicle", carSockets, wantVehicle)

	// Prop.
	propGLB := makeTestBoxGLB(t, [3]float32{-0.4, 0, -0.4}, [3]float32{0.4, 0.8, 0.4}, false)
	outProp, _, err := AutoPlaceSockets(propGLB, SocketPresetProp)
	if err != nil {
		t.Fatalf("AutoPlaceSockets(prop): %v", err)
	}
	propSockets, err := ListSockets(outProp)
	if err != nil {
		t.Fatal(err)
	}
	wantProp := []string{"socket_base", "socket_top", "socket_vfx_anchor", "socket_interact"}
	assertSocketNames(t, "prop", propSockets, wantProp)
}

func TestValidateSocketsAndDeterminism(t *testing.T) {
	base := makeTestBoxGLB(t, [3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1.0, 0.5}, false)
	out1, _, err := AutoPlaceSockets(base, SocketPresetProp)
	if err != nil {
		t.Fatal(err)
	}
	out2, _, err := AutoPlaceSockets(base, SocketPresetProp)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatal("AutoPlaceSockets output is not deterministic")
	}

	vrep, err := ValidateSockets(out1)
	if err != nil {
		t.Fatal(err)
	}
	if !vrep.Passed || vrep.Errors != 0 || vrep.Warnings != 0 || vrep.Sockets != 4 {
		t.Fatalf("expected clean validation pass, got %+v", vrep)
	}

	// Build a GLB with a duplicate socket name, non-unit scale, and non-normalized quaternion.
	badDoc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"nodes": []map[string]any{
			{"name": "socket_dup", "scale": []float64{2, 2, 2}},
			{"name": "socket_dup", "rotation": []float64{0, 0, 0, 5}},
		},
		"scenes": []map[string]any{{"nodes": []int{0}}}, // node 1 is also unreachable!
		"scene":  0,
	}
	jb, _ := json.Marshal(badDoc)
	badGLB := packGLBBytes(jb, nil)
	badRep, err := ValidateSockets(badGLB)
	if err != nil {
		t.Fatal(err)
	}
	if badRep.Passed || badRep.Errors < 3 || badRep.Warnings < 1 {
		t.Errorf("expected validation failures for duplicate/unreachable/bad-quat/non-unit-scale, got %+v", badRep)
	}
}

func assertSocketNames(t *testing.T, label string, sockets []SocketEntry, want []string) {
	t.Helper()
	got := map[string]bool{}
	for _, s := range sockets {
		got[s.Name] = true
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("%s: missing expected socket %q", label, w)
		}
	}
	if len(sockets) != len(want) {
		t.Errorf("%s: got %d sockets, want %d", label, len(sockets), len(want))
	}
}

func assertVec3Close(t *testing.T, label string, got, want [3]float64, tol float64) {
	t.Helper()
	for i := range 3 {
		if math.Abs(got[i]-want[i]) > tol {
			t.Errorf("%s[%d] = %g, want %g (tol %g)", label, i, got[i], want[i], tol)
		}
	}
}
