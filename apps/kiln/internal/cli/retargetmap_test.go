package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
)

func writeTestRigGLB(t *testing.T, path, convention string, scale, legScale float32, extraBones []string) {
	t.Helper()
	if scale == 0 {
		scale = 1
	}
	if legScale == 0 {
		legScale = scale
	}

	type jspec struct {
		slot, parent string
		pos          [3]float32
	}
	specs := []jspec{
		{"hips", "", [3]float32{0, 1.00 * scale, 0}},
		{"spine", "hips", [3]float32{0, 1.15 * scale, 0}},
		{"chest", "spine", [3]float32{0, 1.32 * scale, 0}},
		{"upper_chest", "chest", [3]float32{0, 1.48 * scale, 0}},
		{"neck", "upper_chest", [3]float32{0, 1.58 * scale, 0}},
		{"head", "neck", [3]float32{0, 1.72 * scale, 0}},
		{"shoulder_l", "upper_chest", [3]float32{0.08 * scale, 1.48 * scale, 0}},
		{"upper_arm_l", "shoulder_l", [3]float32{0.20 * scale, 1.48 * scale, 0}},
		{"lower_arm_l", "upper_arm_l", [3]float32{0.48 * scale, 1.48 * scale, 0}},
		{"hand_l", "lower_arm_l", [3]float32{0.73 * scale, 1.48 * scale, 0}},
		{"shoulder_r", "upper_chest", [3]float32{-0.08 * scale, 1.48 * scale, 0}},
		{"upper_arm_r", "shoulder_r", [3]float32{-0.20 * scale, 1.48 * scale, 0}},
		{"lower_arm_r", "upper_arm_r", [3]float32{-0.48 * scale, 1.48 * scale, 0}},
		{"hand_r", "lower_arm_r", [3]float32{-0.73 * scale, 1.48 * scale, 0}},
		{"upper_leg_l", "hips", [3]float32{0.10 * scale, (1.00*scale - 0.05*legScale), 0}},
		{"lower_leg_l", "upper_leg_l", [3]float32{0.10 * scale, (1.00*scale - 0.50*legScale), 0}},
		{"foot_l", "lower_leg_l", [3]float32{0.10 * scale, (1.00*scale - 0.95*legScale), 0}},
		{"toe_l", "foot_l", [3]float32{0.10 * scale, (1.00*scale - 0.98*legScale), 0.14 * scale}},
		{"upper_leg_r", "hips", [3]float32{-0.10 * scale, (1.00*scale - 0.05*legScale), 0}},
		{"lower_leg_r", "upper_leg_r", [3]float32{-0.10 * scale, (1.00*scale - 0.50*legScale), 0}},
		{"foot_r", "lower_leg_r", [3]float32{-0.10 * scale, (1.00*scale - 0.95*legScale), 0}},
		{"toe_r", "foot_r", [3]float32{-0.10 * scale, (1.00*scale - 0.98*legScale), 0.14 * scale}},
	}
	for i, ex := range extraBones {
		specs = append(specs, jspec{"extra_" + ex, "head", [3]float32{0, (1.80 + float32(i)*0.04) * scale, -0.05}})
	}

	slotIdx := make(map[string]int, len(specs))
	slotPos := make(map[string][3]float32, len(specs))
	for i, s := range specs {
		slotIdx[s.slot] = i + 1
		slotPos[s.slot] = s.pos
	}

	nodes := make([]map[string]any, 1+len(specs))
	nodes[0] = map[string]any{"name": "CharacterMesh", "mesh": 0, "skin": 0}
	children := map[int][]int{}
	joints := make([]int, len(specs))
	for i, s := range specs {
		idx := i + 1
		joints[i] = idx
		name, ok := animcore.StandardBoneName(convention, s.slot)
		if !ok {
			name = s.slot
			if len(s.slot) > 6 && s.slot[:6] == "extra_" {
				name = s.slot[6:]
			}
		}
		local := s.pos
		if s.parent != "" {
			pIdx := slotIdx[s.parent]
			pw := slotPos[s.parent]
			local = [3]float32{s.pos[0] - pw[0], s.pos[1] - pw[1], s.pos[2] - pw[2]}
			children[pIdx] = append(children[pIdx], idx)
		}
		nodes[idx] = map[string]any{"name": name, "translation": []float32{local[0], local[1], local[2]}}
	}
	for p, kids := range children {
		nodes[p]["children"] = kids
	}

	var bin bytes.Buffer
	pad4 := func() {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
	}
	posOff := bin.Len()
	for _, v := range [][3]float32{{0, 0, 0}, {0.2, 0, 0}, {0, 1.7, 0}} {
		_ = binary.Write(&bin, binary.LittleEndian, v)
	}
	posLen := bin.Len() - posOff
	pad4()
	idxOff := bin.Len()
	for _, ix := range []uint16{0, 1, 2} {
		_ = binary.Write(&bin, binary.LittleEndian, ix)
	}
	idxLen := bin.Len() - idxOff
	pad4()
	j0Off := bin.Len()
	for range 3 {
		_ = binary.Write(&bin, binary.LittleEndian, [4]uint16{0, 0, 0, 0})
	}
	j0Len := bin.Len() - j0Off
	pad4()
	w0Off := bin.Len()
	for range 3 {
		_ = binary.Write(&bin, binary.LittleEndian, [4]float32{1, 0, 0, 0})
	}
	w0Len := bin.Len() - w0Off
	pad4()
	ibmOff := bin.Len()
	for _, s := range specs {
		mat := [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, -s.pos[0], -s.pos[1], -s.pos[2], 1}
		_ = binary.Write(&bin, binary.LittleEndian, mat)
	}
	ibmLen := bin.Len() - ibmOff
	pad4()

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0, 1}}},
		"nodes":  nodes,
		"meshes": []map[string]any{{
			"name": "Body",
			"primitives": []map[string]any{{
				"attributes": map[string]any{"POSITION": 0, "JOINTS_0": 2, "WEIGHTS_0": 3},
				"indices":    1,
			}},
		}},
		"skins": []map[string]any{{
			"name":                "Skeleton",
			"joints":              joints,
			"skeleton":            1,
			"inverseBindMatrices": 4,
		}},
		"buffers": []map[string]any{{"byteLength": bin.Len()}},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": posOff, "byteLength": posLen},
			{"buffer": 0, "byteOffset": idxOff, "byteLength": idxLen},
			{"buffer": 0, "byteOffset": j0Off, "byteLength": j0Len},
			{"buffer": 0, "byteOffset": w0Off, "byteLength": w0Len},
			{"buffer": 0, "byteOffset": ibmOff, "byteLength": ibmLen},
		},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
			{"bufferView": 1, "componentType": 5123, "count": 3, "type": "SCALAR"},
			{"bufferView": 2, "componentType": 5123, "count": 3, "type": "VEC4"},
			{"bufferView": 3, "componentType": 5126, "count": 3, "type": "VEC4"},
			{"bufferView": 4, "componentType": 5126, "count": len(specs), "type": "MAT4"},
		},
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	binBytes := bin.Bytes()
	total := 12 + 8 + len(jb) + 8 + len(binBytes)
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(total))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jb)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(binBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(binBytes)
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRetargetmapInspectCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hero.glb")
	mapPath := filepath.Join(dir, "retargetmap.json")
	writeTestRigGLB(t, inPath, animcore.RigConventionMixamo, 1.0, 1.0, []string{"Cape_01"})

	code, stdout, stderr := runCapture(t, "retargetmap", "-inspect", inPath, "-map", mapPath, "-json")
	if code != ExitOK {
		t.Fatalf("retargetmap -inspect: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var res retargetmapResult
	decodeOne(t, stdout, &res)
	if !res.OK || res.Mode != "inspect" || res.RigBoneMap == nil {
		t.Fatalf("unexpected inspect result: %+v", res)
	}
	if res.DetectedConvention != animcore.RigConventionMixamo {
		t.Errorf("detectedConvention = %q, want mixamo", res.DetectedConvention)
	}
	if res.MappedCount != 22 || res.Confidence != 1.0 {
		t.Errorf("mappedCount=%d confidence=%v, want 22 and 1.0", res.MappedCount, res.Confidence)
	}
	if len(res.UnmappedBones) != 1 || res.UnmappedBones[0] != "Cape_01" {
		t.Errorf("unmappedBones = %v, want [Cape_01]", res.UnmappedBones)
	}

	raw, err := os.ReadFile(mapPath)
	if err != nil {
		t.Fatalf("read map file: %v", err)
	}
	var saved animcore.RigBoneMap
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("decode map file: %v", err)
	}
	if saved.Bones["hips"] != "mixamorig:Hips" {
		t.Errorf("saved hips = %q, want mixamorig:Hips", saved.Bones["hips"])
	}
}

func TestRetargetmapRenameRoundTripCLI(t *testing.T) {
	dir := t.TempDir()
	mixamoPath := filepath.Join(dir, "mixamo.glb")
	unrealPath := filepath.Join(dir, "unreal.glb")
	unityPath := filepath.Join(dir, "unity.glb")
	writeTestRigGLB(t, mixamoPath, animcore.RigConventionMixamo, 1.0, 1.0, []string{"Weapon_R"})

	// Mixamo -> Unreal
	code, stdout, stderr := runCapture(t, "retargetmap", mixamoPath, "-to", "unreal", "-o", unrealPath, "-json")
	if code != ExitOK {
		t.Fatalf("rename to unreal: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var r1 retargetmapResult
	decodeOne(t, stdout, &r1)
	if !r1.OK || r1.Rename == nil || r1.Rename.TargetConvention != animcore.RigConventionUnreal || r1.Rename.RenamedCount != 22 {
		t.Fatalf("unexpected unreal rename result: %+v", r1)
	}

	// Unreal -> Unity
	code, stdout, stderr = runCapture(t, "retargetmap", unrealPath, "-to", "unity", "-o", unityPath, "-json")
	if code != ExitOK {
		t.Fatalf("rename to unity: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var r2 retargetmapResult
	decodeOne(t, stdout, &r2)
	if !r2.OK || r2.Rename == nil || r2.Rename.SourceConvention != animcore.RigConventionUnreal || r2.Rename.TargetConvention != animcore.RigConventionUnity {
		t.Fatalf("unexpected unity rename result: %+v", r2)
	}

	// Verify final Unity GLB still loads cleanly with intact mesh, skin and unmapped bone.
	raw, err := os.ReadFile(unityPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load unity glb: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 23 {
		t.Fatalf("mesh/skin damaged: meshes=%d skins=%d joints=%d", len(doc.Meshes), len(doc.Skins), len(doc.Skins[0].Joints))
	}
	bm, err := animcore.DetectRigBoneMap(doc)
	if err != nil {
		t.Fatal(err)
	}
	if bm.DetectedConvention != animcore.RigConventionUnity || bm.Bones["hips"] != "Hips" {
		t.Errorf("final rig = %+v", bm)
	}
	if len(bm.UnmappedBones) != 1 || bm.UnmappedBones[0] != "Weapon_R" {
		t.Errorf("unmapped extra bone lost: %v", bm.UnmappedBones)
	}
}

func TestRetargetmapPairMapCLI(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "mixamo.glb")
	dstPath := filepath.Join(dir, "unreal.glb")
	pairPath := filepath.Join(dir, "pair_map.json")
	writeTestRigGLB(t, srcPath, animcore.RigConventionMixamo, 1.0, 1.0, nil)
	writeTestRigGLB(t, dstPath, animcore.RigConventionUnreal, 1.2, 1.5, nil)

	code, stdout, stderr := runCapture(t, "retargetmap", srcPath, "-target", dstPath, "-map", pairPath, "-json")
	if code != ExitOK {
		t.Fatalf("retargetmap -target: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var res retargetmapResult
	decodeOne(t, stdout, &res)
	if !res.OK || res.Mode != "pair" || res.PairMap == nil {
		t.Fatalf("unexpected pair result: %+v", res)
	}
	if res.PairMap.MatchedCount != 22 {
		t.Errorf("matchedCount = %d, want 22", res.PairMap.MatchedCount)
	}
	if res.PairMap.BoneMap["mixamorig:Hips"] != "pelvis" {
		t.Errorf("hips pair = %q, want pelvis", res.PairMap.BoneMap["mixamorig:Hips"])
	}
	if math.Abs(res.PairMap.ScaleRatios.LegLengthRatio-1.5) > 0.01 {
		t.Errorf("legLengthRatio = %.4f, want 1.5", res.PairMap.ScaleRatios.LegLengthRatio)
	}
	if math.Abs(res.PairMap.ScaleRatios.HipsHeightRatio-1.2) > 0.01 {
		t.Errorf("hipsHeightRatio = %.4f, want 1.2", res.PairMap.ScaleRatios.HipsHeightRatio)
	}

	raw, err := os.ReadFile(pairPath)
	if err != nil {
		t.Fatalf("read pair map: %v", err)
	}
	var saved animcore.RigPairMap
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("decode pair map: %v", err)
	}
	if saved.MatchedCount != 22 || saved.BoneMap["mixamorig:LeftFoot"] != "foot_l" {
		t.Errorf("saved pair map = %+v", saved)
	}
}

func TestRetargetmapUsageErrors(t *testing.T) {
	if code, _, _ := runCapture(t, "retargetmap"); code != ExitUsage {
		t.Errorf("no args: exit %d, want %d", code, ExitUsage)
	}
	if code, _, _ := runCapture(t, "retargetmap", "a.glb", "-to", "invalid"); code != ExitUsage {
		t.Errorf("bad -to: exit %d, want %d", code, ExitUsage)
	}
	if code, _, _ := runCapture(t, "retargetmap", "a.glb", "-to", "unreal", "-target", "b.glb"); code != ExitUsage {
		t.Errorf("-to + -target: exit %d, want %d", code, ExitUsage)
	}
	if code, _, _ := runCapture(t, "retargetmap", "a.glb", "-o", "out.glb"); code != ExitUsage {
		t.Errorf("-o without -to: exit %d, want %d", code, ExitUsage)
	}
}
