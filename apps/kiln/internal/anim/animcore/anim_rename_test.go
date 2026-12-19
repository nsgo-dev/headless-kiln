package animcore

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// arnmMakeTestGLB builds a valid skinned GLB with nodes, a mesh, a skin, and animation clips.
func arnmMakeTestGLB(t *testing.T, nodeNames []string, clipNames []string) []byte {
	t.Helper()
	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addFloatAcc := func(vals []float32, typ string, comps int, minmax bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(vals) * 4,
		})
		acc := map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5126,
			"count":         len(vals) / comps,
			"type":          typ,
		}
		if minmax && len(vals) > 0 {
			lo, hi := vals[0], vals[0]
			for _, v := range vals[1:] {
				lo = min(lo, v)
				hi = max(hi, v)
			}
			acc["min"] = []float32{lo}
			acc["max"] = []float32{hi}
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)
	tAcc := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)
	vAcc := addFloatAcc([]float32{
		0, 0, 0,
		1, 2, 3,
		2, 4, 6,
	}, "VEC3", 3, false)

	// Build nodes hierarchy: node 0 is root with mesh and children 1..n-1.
	nodes := make([]map[string]any, len(nodeNames))
	joints := make([]int, 0, len(nodeNames))
	for i, name := range nodeNames {
		n := map[string]any{}
		if name != "" {
			n["name"] = name
		}
		if i == 0 {
			n["mesh"] = 0
			if len(nodeNames) > 1 {
				children := make([]int, 0, len(nodeNames)-1)
				for c := 1; c < len(nodeNames); c++ {
					children = append(children, c)
				}
				n["children"] = children
			}
		}
		nodes[i] = n
		joints = append(joints, i)
	}

	// Build identity inverse bind matrices for skin.
	ibmVals := make([]float32, 0, len(joints)*16)
	for range joints {
		ibmVals = append(ibmVals,
			1, 0, 0, 0,
			0, 1, 0, 0,
			0, 0, 1, 0,
			0, 0, 0, 1,
		)
	}
	ibmAcc := addFloatAcc(ibmVals, "MAT4", 16, false)

	animations := make([]map[string]any, 0, len(clipNames))
	for _, cn := range clipNames {
		a := map[string]any{
			"samplers": []map[string]any{
				{"input": tAcc, "output": vAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
			},
		}
		if cn != "" {
			a["name"] = cn
		}
		animations = append(animations, a)
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  nodes,
		"meshes": []map[string]any{
			{
				"name": "HeroMesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"skins": []map[string]any{
			{
				"name":                "HeroSkin",
				"joints":              joints,
				"inverseBindMatrices": ibmAcc,
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}
	if len(animations) > 0 {
		doc["animations"] = animations
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return PackAnimGLB(jb, bin)
}

func TestAnimRenameMixamoAndBlenderBatch(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "mixamo.glb")
	outPath := filepath.Join(dir, "clean.glb")

	nodes := []string{
		"mixamorig:Hips",
		"mixamorig:Spine",
		"mixamorig:Arm.L",
		"mixamorig:Arm.R",
		"Weapon.001",
	}
	clips := []string{
		"Armature|Take 001",
		"Armature|Run Forward",
		"Armature|Jump-High",
		"Idle (Loop)",
	}
	if err := os.WriteFile(inPath, arnmMakeTestGLB(t, nodes, clips), 0o644); err != nil {
		t.Fatal(err)
	}

	clipMap, err := ParseAnimRenamePairs("Take 001=idle,Armature|Jump-High=jump", false)
	if err != nil {
		t.Fatal(err)
	}
	nodeReplace, err := ParseAnimRenamePairs(".L=_l,.R=_r,.001=", true)
	if err != nil {
		t.Fatal(err)
	}

	rep, err := RenameAnimGLB(inPath, outPath, AnimRenameOptions{
		ClipMap:         clipMap,
		StripClipPrefix: "Armature|",
		AddClipPrefix:   "hero_",
		StripNodePrefix: "mixamorig:",
		NodeReplace:     nodeReplace,
		LowercaseClips:  true,
	})
	if err != nil {
		t.Fatalf("RenameAnimGLB: %v", err)
	}

	if rep.TotalClips != 4 || rep.ClipsRenamed != 4 {
		t.Fatalf("clips counts = %d/%d, want 4/4", rep.ClipsRenamed, rep.TotalClips)
	}
	if rep.TotalNodes != 5 || rep.NodesRenamed != 5 {
		t.Fatalf("nodes counts = %d/%d, want 5/5", rep.NodesRenamed, rep.TotalNodes)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}

	wantClips := []string{"hero_idle", "hero_run_forward", "hero_jump", "hero_idle_loop"}
	if len(doc.Animations) != len(wantClips) {
		t.Fatalf("animations len = %d, want %d", len(doc.Animations), len(wantClips))
	}
	for i, want := range wantClips {
		if doc.Animations[i].Name != want {
			t.Errorf("animation[%d].Name = %q, want %q", i, doc.Animations[i].Name, want)
		}
		if len(doc.Animations[i].Channels) != 1 || len(doc.Animations[i].Channels[0].Times) != 3 {
			t.Errorf("animation[%d] keyframes altered unexpectedly", i)
		}
	}

	wantNodes := []string{"Hips", "Spine", "Arm_l", "Arm_r", "Weapon"}
	if len(doc.Nodes) != len(wantNodes) {
		t.Fatalf("nodes len = %d, want %d", len(doc.Nodes), len(wantNodes))
	}
	for i, want := range wantNodes {
		if doc.Nodes[i].Name != want {
			t.Errorf("node[%d].Name = %q, want %q", i, doc.Nodes[i].Name, want)
		}
	}
	if len(doc.Meshes) != 1 || len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 5 {
		t.Errorf("meshes/skins not preserved: meshes=%d skins=%d", len(doc.Meshes), len(doc.Skins))
	}
}

func TestAnimRenameDedupAndStrictError(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "dups.glb")
	outDedup := filepath.Join(dir, "dedup.glb")
	outStrict := filepath.Join(dir, "strict.glb")

	clips := []string{"Armature|Run", "Mixamo|Run", "Run"}
	if err := os.WriteFile(inPath, arnmMakeTestGLB(t, []string{"Root"}, clips), 0o644); err != nil {
		t.Fatal(err)
	}

	clipMap, err := ParseAnimRenamePairs("Mixamo|Run=Run", false)
	if err != nil {
		t.Fatal(err)
	}

	// Default dedup=true disambiguates duplicates as Run, Run_2, Run_3.
	rep, err := RenameAnimGLB(inPath, outDedup, AnimRenameOptions{
		ClipMap:         clipMap,
		StripClipPrefix: "Armature|",
	})
	if err != nil {
		t.Fatalf("RenameAnimGLB dedup: %v", err)
	}
	if rep.ClipsRenamed != 3 {
		t.Fatalf("ClipsRenamed = %d, want 3", rep.ClipsRenamed)
	}
	outBytes, err := os.ReadFile(outDedup)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Run", "Run_2", "Run_3"}
	for i, w := range want {
		if doc.Animations[i].Name != w {
			t.Errorf("animation[%d].Name = %q, want %q", i, doc.Animations[i].Name, w)
		}
	}

	// Explicit dedup=false returns an error on duplicate clip name.
	_, err = RenameAnimGLB(inPath, outStrict, AnimRenameOptions{
		ClipMap:         clipMap,
		StripClipPrefix: "Armature|",
		Dedup:           false,
		DedupExplicit:   true,
	})
	if err == nil || !strings.Contains(err.Error(), "duplicate clip name") {
		t.Fatalf("expected duplicate clip name error, got %v", err)
	}
}

func TestAnimRenameRigOnlyAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	nodes := []string{"ValveBiped.Bip01_Pelvis", "ValveBiped.Bip01_Spine", ""}
	if err := os.WriteFile(inPath, arnmMakeTestGLB(t, nodes, nil), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := AnimRenameOptions{
		StripNodePrefix: "ValveBiped.Bip01_",
	}
	rep1, err := RenameAnimGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if rep1.TotalClips != 0 || rep1.ClipsRenamed != 0 {
		t.Fatalf("expected 0 clips, got %d/%d", rep1.ClipsRenamed, rep1.TotalClips)
	}
	if rep1.TotalNodes != 3 || rep1.NodesRenamed != 2 {
		t.Fatalf("expected 2/3 nodes renamed, got %d/%d", rep1.NodesRenamed, rep1.TotalNodes)
	}
	if _, err := RenameAnimGLB(inPath, out2, opts); err != nil {
		t.Fatalf("run 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("output GLB is not deterministic across runs")
	}
}

func TestAnimRenameParsePairsValidation(t *testing.T) {
	if _, err := ParseAnimRenamePairs("noequals", false); err == nil {
		t.Fatal("expected error for missing '='")
	}
	if _, err := ParseAnimRenamePairs("=new", false); err == nil {
		t.Fatal("expected error for empty old")
	}
	if _, err := ParseAnimRenamePairs("old=", false); err == nil {
		t.Fatal("expected error for empty new when disallowed")
	}
	pairs, err := ParseAnimRenamePairs(".001=,.L=_l", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pairs) != 2 || pairs[0].Old != ".001" || pairs[0].New != "" || pairs[1].Old != ".L" || pairs[1].New != "_l" {
		t.Fatalf("unexpected pairs: %+v", pairs)
	}
}
