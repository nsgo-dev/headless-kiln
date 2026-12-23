package animimport

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func aaddRotY(deg float64) [4]float32 {
	half := deg * math.Pi / 360.0
	return [4]float32{0, float32(math.Sin(half)), 0, float32(math.Cos(half))}
}

func aaddQuatClose(a, b []float32, tol float64) bool {
	if len(a) < 4 || len(b) < 4 {
		return false
	}
	dot := float64(a[0])*float64(b[0]) + float64(a[1])*float64(b[1]) + float64(a[2])*float64(b[2]) + float64(a[3])*float64(b[3])
	if dot < 0 {
		return math.Abs(float64(a[0]+b[0])) <= tol &&
			math.Abs(float64(a[1]+b[1])) <= tol &&
			math.Abs(float64(a[2]+b[2])) <= tol &&
			math.Abs(float64(a[3]+b[3])) <= tol
	}
	return math.Abs(float64(a[0]-b[0])) <= tol &&
		math.Abs(float64(a[1]-b[1])) <= tol &&
		math.Abs(float64(a[2]-b[2])) <= tol &&
		math.Abs(float64(a[3]-b[3])) <= tol
}

func aaddVec3Close(a, b []float32, tol float64) bool {
	if len(a) < 3 || len(b) < 3 {
		return false
	}
	return math.Abs(float64(a[0]-b[0])) <= tol &&
		math.Abs(float64(a[1]-b[1])) <= tol &&
		math.Abs(float64(a[2]-b[2])) <= tol
}

// aaddMakeTestGLB builds a valid GLB with 2 bone nodes ("Leg_L" at node 0, "Arm_R" at node 1)
// and 2 animation clips:
//   - "ref": constant pose matching t=0 of "action"
//   - "action": animates translation, rotation, and scale from t=0 to t=1 on both bones
func aaddMakeTestGLB(t *testing.T) []byte {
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
	tAcc := addFloatAcc([]float32{0, 1}, "SCALAR", 1, true)

	q30 := aaddRotY(30)
	q90 := aaddRotY(90)
	q20 := aaddRotY(20)
	q80 := aaddRotY(80)

	// "ref": constant pose equal to action(t=0).
	// Leg_L: T=(1, 0, 0), R=rotY(30), S=(1, 1, 1)
	// Arm_R: T=(0, 2, 0), R=rotY(20), S=(1, 2, 1)
	refLegT := addFloatAcc([]float32{1, 0, 0, 1, 0, 0}, "VEC3", 3, false)
	refLegR := addFloatAcc([]float32{q30[0], q30[1], q30[2], q30[3], q30[0], q30[1], q30[2], q30[3]}, "VEC4", 4, false)
	refLegS := addFloatAcc([]float32{1, 1, 1, 1, 1, 1}, "VEC3", 3, false)
	refArmT := addFloatAcc([]float32{0, 2, 0, 0, 2, 0}, "VEC3", 3, false)
	refArmR := addFloatAcc([]float32{q20[0], q20[1], q20[2], q20[3], q20[0], q20[1], q20[2], q20[3]}, "VEC4", 4, false)
	refArmS := addFloatAcc([]float32{1, 2, 1, 1, 2, 1}, "VEC3", 3, false)

	// "action": transitions from ref pose at t=0 to target pose at t=1.
	// Leg_L: T=(1,0,0)->(3,1,0), R=rotY(30)->rotY(90) (+60 deg), S=(1,1,1)->(2,1,1)
	// Arm_R: T=(0,2,0)->(0,4,2), R=rotY(20)->rotY(80) (+60 deg), S=(1,2,1)->(1,4,2)
	actLegT := addFloatAcc([]float32{1, 0, 0, 3, 1, 0}, "VEC3", 3, false)
	actLegR := addFloatAcc([]float32{q30[0], q30[1], q30[2], q30[3], q90[0], q90[1], q90[2], q90[3]}, "VEC4", 4, false)
	actLegS := addFloatAcc([]float32{1, 1, 1, 2, 1, 1}, "VEC3", 3, false)
	actArmT := addFloatAcc([]float32{0, 2, 0, 0, 4, 2}, "VEC3", 3, false)
	actArmR := addFloatAcc([]float32{q20[0], q20[1], q20[2], q20[3], q80[0], q80[1], q80[2], q80[3]}, "VEC4", 4, false)
	actArmS := addFloatAcc([]float32{1, 2, 1, 1, 4, 2}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Leg_L", "mesh": 0, "children": []int{1}},
			{"name": "Arm_R"},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "ref",
				"samplers": []map[string]any{
					{"input": tAcc, "output": refLegT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": refLegR, "interpolation": "LINEAR"},
					{"input": tAcc, "output": refLegS, "interpolation": "LINEAR"},
					{"input": tAcc, "output": refArmT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": refArmR, "interpolation": "LINEAR"},
					{"input": tAcc, "output": refArmS, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 4, "target": map[string]any{"node": 1, "path": "rotation"}},
					{"sampler": 5, "target": map[string]any{"node": 1, "path": "scale"}},
				},
			},
			{
				"name": "action",
				"samplers": []map[string]any{
					{"input": tAcc, "output": actLegT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": actLegR, "interpolation": "LINEAR"},
					{"input": tAcc, "output": actLegS, "interpolation": "LINEAR"},
					{"input": tAcc, "output": actArmT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": actArmR, "interpolation": "LINEAR"},
					{"input": tAcc, "output": actArmS, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 4, "target": map[string]any{"node": 1, "path": "rotation"}},
					{"sampler": 5, "target": map[string]any{"node": 1, "path": "scale"}},
				},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jPad := (4 - len(jb)%4) % 4
	bPad := (4 - len(bin)%4) % 4
	total := 12 + 8 + len(jb) + jPad + 8 + len(bin) + bPad
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)+jPad))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	for range jPad {
		out = append(out, 0x20)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0x00)
	}
	return out
}

func aaddFindChannel(t *testing.T, a gltf.Animation, node int, path gltf.TargetPath) gltf.AnimationChannel {
	t.Helper()
	for _, ch := range a.Channels {
		if ch.TargetNode == node && ch.Path == path {
			return ch
		}
	}
	t.Fatalf("channel node=%d path=%s not found in clip %q", node, path, a.Name)
	return gltf.AnimationChannel{}
}

func TestAnimAddParseAndListModes(t *testing.T) {
	modes := ListAnimAddModes()
	if len(modes) != 2 || modes[0] != AnimAddExtract || modes[1] != AnimAddApply {
		t.Fatalf("unexpected modes: %v", modes)
	}
	for _, tc := range []struct {
		in   string
		want AnimAddMode
	}{
		{"extract", AnimAddExtract},
		{"  EXTRACT ", AnimAddExtract},
		{"apply", AnimAddApply},
		{"Apply", AnimAddApply},
	} {
		got, err := ParseAnimAddMode(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ParseAnimAddMode(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseAnimAddMode("blend"); err == nil {
		t.Fatal("expected error for unknown mode")
	}
}

func TestAnimAddExtractIdentityAndApplyRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	extPath := filepath.Join(dir, "extracted.glb")
	appPath := filepath.Join(dir, "applied.glb")
	if err := os.WriteFile(inPath, aaddMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	// Step 1: Extract additive delta of "action" relative to its own t=0 pose.
	repExt, err := ProcessAnimAddGLB(inPath, extPath, AnimAddOptions{
		Mode:     AnimAddExtract,
		BaseClip: "action",
		RefTime:  0.0,
		FPS:      10.0,
	})
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if repExt.Mode != AnimAddExtract || repExt.OutName != "action_additive" || repExt.Channels != 6 || repExt.Keyframes != 11 || repExt.TotalAnimations != 3 {
		t.Fatalf("unexpected extract report: %+v", repExt)
	}

	rawExt, err := os.ReadFile(extPath)
	if err != nil {
		t.Fatal(err)
	}
	docExt, err := gltf.Load(rawExt, nil)
	if err != nil {
		t.Fatalf("gltf.Load extracted: %v", err)
	}
	if len(docExt.Meshes) != 1 || len(docExt.Nodes) != 2 || len(docExt.Animations) != 3 {
		t.Fatalf("expected meshes=1 nodes=2 anims=3, got meshes=%d nodes=%d anims=%d", len(docExt.Meshes), len(docExt.Nodes), len(docExt.Animations))
	}

	deltaClip := docExt.Animations[2]
	if deltaClip.Name != "action_additive" {
		t.Fatalf("expected action_additive, got %q", deltaClip.Name)
	}

	// Verify t=0 of extracted additive clip is exact identity on all channels.
	for _, node := range []int{0, 1} {
		dT := animcore.SampleOrigChannelFlat(aaddFindChannel(t, deltaClip, node, gltf.PathTranslation), 0)
		if !aaddVec3Close(dT, []float32{0, 0, 0}, 1e-6) {
			t.Fatalf("node %d dT(0) = %v, want (0,0,0)", node, dT)
		}
		dR := animcore.SampleOrigChannelFlat(aaddFindChannel(t, deltaClip, node, gltf.PathRotation), 0)
		if dR[0] != 0 || dR[1] != 0 || dR[2] != 0 || math.Abs(float64(dR[3]-1)) > 1e-6 {
			t.Fatalf("node %d dR(0) = %v, want (0,0,0,1)", node, dR)
		}
		dS := animcore.SampleOrigChannelFlat(aaddFindChannel(t, deltaClip, node, gltf.PathScale), 0)
		if !aaddVec3Close(dS, []float32{1, 1, 1}, 1e-6) {
			t.Fatalf("node %d dS(0) = %v, want (1,1,1)", node, dS)
		}
	}

	// Verify t=1 delta values match analytic target - ref.
	q60 := aaddRotY(60)
	if got := animcore.SampleOrigChannelFlat(aaddFindChannel(t, deltaClip, 0, gltf.PathTranslation), 1); !aaddVec3Close(got, []float32{2, 1, 0}, 1e-4) {
		t.Fatalf("Leg_L dT(1) = %v, want (2,1,0)", got)
	}
	if got := animcore.SampleOrigChannelFlat(aaddFindChannel(t, deltaClip, 0, gltf.PathRotation), 1); !aaddQuatClose(got, q60[:], 1e-4) {
		t.Fatalf("Leg_L dR(1) = %v, want rotY(60)=%v", got, q60)
	}
	if got := animcore.SampleOrigChannelFlat(aaddFindChannel(t, deltaClip, 1, gltf.PathScale), 1); !aaddVec3Close(got, []float32{1, 2, 2}, 1e-4) {
		t.Fatalf("Arm_R dS(1) = %v, want (1,2,2)", got)
	}

	// Step 2: Apply extracted delta back onto constant "ref" clip at Weight=1.0 -> reproduces "action" within 1e-4.
	repApp, err := ProcessAnimAddGLB(extPath, appPath, AnimAddOptions{
		Mode:     AnimAddApply,
		BaseClip: "ref",
		AddClip:  "action_additive",
		Weight:   1.0,
		FPS:      10.0,
	})
	if err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if repApp.Mode != AnimAddApply || repApp.OutName != "ref_plus_action_additive" || repApp.TotalAnimations != 4 {
		t.Fatalf("unexpected apply report: %+v", repApp)
	}

	rawApp, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	docApp, err := gltf.Load(rawApp, nil)
	if err != nil {
		t.Fatalf("gltf.Load applied: %v", err)
	}
	origAction := docApp.Animations[1]
	reconstructed := docApp.Animations[3]

	for _, sampleT := range []float32{0.0, 0.2, 0.5, 0.8, 1.0} {
		for _, node := range []int{0, 1} {
			wantT := animcore.SampleOrigChannelFlat(aaddFindChannel(t, origAction, node, gltf.PathTranslation), sampleT)
			gotT := animcore.SampleOrigChannelFlat(aaddFindChannel(t, reconstructed, node, gltf.PathTranslation), sampleT)
			if !aaddVec3Close(gotT, wantT, 1e-4) {
				t.Fatalf("t=%v node=%d T=%v, want %v", sampleT, node, gotT, wantT)
			}

			wantR := animcore.SampleOrigChannelFlat(aaddFindChannel(t, origAction, node, gltf.PathRotation), sampleT)
			gotR := animcore.SampleOrigChannelFlat(aaddFindChannel(t, reconstructed, node, gltf.PathRotation), sampleT)
			if !aaddQuatClose(gotR, wantR, 1e-4) {
				t.Fatalf("t=%v node=%d R=%v, want %v", sampleT, node, gotR, wantR)
			}

			wantS := animcore.SampleOrigChannelFlat(aaddFindChannel(t, origAction, node, gltf.PathScale), sampleT)
			gotS := animcore.SampleOrigChannelFlat(aaddFindChannel(t, reconstructed, node, gltf.PathScale), sampleT)
			if !aaddVec3Close(gotS, wantS, 1e-4) {
				t.Fatalf("t=%v node=%d S=%v, want %v", sampleT, node, gotS, wantS)
			}
		}
	}
}

func TestAnimAddApplyHalfWeightMaskedAndReplace(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	extPath := filepath.Join(dir, "extracted.glb")
	maskedPath := filepath.Join(dir, "masked.glb")
	replacedPath := filepath.Join(dir, "replaced.glb")
	if err := os.WriteFile(inPath, aaddMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ProcessAnimAddGLB(inPath, extPath, AnimAddOptions{
		Mode:     AnimAddExtract,
		BaseClip: "action",
		RefClip:  "ref",
		RefTime:  0.0,
		OutName:  "flinch_delta",
		FPS:      10.0,
	}); err != nil {
		t.Fatalf("extract: %v", err)
	}

	// Apply with Weight=0.5 and MaskPrefixes=["Arm*"].
	rep, err := ProcessAnimAddGLB(extPath, maskedPath, AnimAddOptions{
		Mode:         AnimAddApply,
		BaseClip:     "ref",
		AddClip:      "flinch_delta",
		OutName:      "ref_arm_half",
		Weight:       0.5,
		MaskPrefixes: []string{"Arm*"},
		FPS:          10.0,
	})
	if err != nil {
		t.Fatalf("masked apply: %v", err)
	}
	if rep.TotalAnimations != 4 {
		t.Fatalf("expected 4 animations, got %d", rep.TotalAnimations)
	}

	raw, err := os.ReadFile(maskedPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load masked: %v", err)
	}
	layered := doc.Animations[3]

	// Leg_L (node 0) does not match "Arm" -> keeps 100% of "ref" at t=1.
	q30 := aaddRotY(30)
	if got := animcore.SampleOrigChannelFlat(aaddFindChannel(t, layered, 0, gltf.PathTranslation), 1); !aaddVec3Close(got, []float32{1, 0, 0}, 1e-4) {
		t.Fatalf("Leg_L T(1) = %v, want (1,0,0)", got)
	}
	if got := animcore.SampleOrigChannelFlat(aaddFindChannel(t, layered, 0, gltf.PathRotation), 1); !aaddQuatClose(got, q30[:], 1e-4) {
		t.Fatalf("Leg_L R(1) = %v, want rotY(30)=%v", got, q30)
	}
	if got := animcore.SampleOrigChannelFlat(aaddFindChannel(t, layered, 0, gltf.PathScale), 1); !aaddVec3Close(got, []float32{1, 1, 1}, 1e-4) {
		t.Fatalf("Leg_L S(1) = %v, want (1,1,1)", got)
	}

	// Arm_R (node 1) matches "Arm" -> half additive delta at t=1:
	// T: (0,2,0) + 0.5*(0,2,2) = (0,3,1)
	// R: slerp(I, rotY(60), 0.5) * rotY(20) = rotY(30) * rotY(20) = rotY(50)
	// S: (1,2,1) * (1 + 0.5*((1,2,2) - (1,1,1))) = (1,2,1) * (1, 1.5, 1.5) = (1, 3, 1.5)
	q50 := aaddRotY(50)
	if got := animcore.SampleOrigChannelFlat(aaddFindChannel(t, layered, 1, gltf.PathTranslation), 1); !aaddVec3Close(got, []float32{0, 3, 1}, 1e-4) {
		t.Fatalf("Arm_R T(1) = %v, want (0,3,1)", got)
	}
	if got := animcore.SampleOrigChannelFlat(aaddFindChannel(t, layered, 1, gltf.PathRotation), 1); !aaddQuatClose(got, q50[:], 1e-4) {
		t.Fatalf("Arm_R R(1) = %v, want rotY(50)=%v", got, q50)
	}
	if got := animcore.SampleOrigChannelFlat(aaddFindChannel(t, layered, 1, gltf.PathScale), 1); !aaddVec3Close(got, []float32{1, 3, 1.5}, 1e-4) {
		t.Fatalf("Arm_R S(1) = %v, want (1,3,1.5)", got)
	}

	// Replace in place keeps TotalAnimations unchanged.
	repRep, err := ProcessAnimAddGLB(maskedPath, replacedPath, AnimAddOptions{
		Mode:     AnimAddApply,
		BaseClip: "ref",
		AddClip:  "flinch_delta",
		OutName:  "ref_arm_half",
		Weight:   1.5,
		Replace:  true,
		FPS:      10.0,
	})
	if err != nil {
		t.Fatalf("replace apply: %v", err)
	}
	if repRep.TotalAnimations != 4 {
		t.Fatalf("replace should keep 4 animations, got %d", repRep.TotalAnimations)
	}
}

func TestAnimAddDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")
	if err := os.WriteFile(inPath, aaddMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := AnimAddOptions{
		Mode:     AnimAddExtract,
		BaseClip: "action",
		FPS:      24.0,
	}
	if _, err := ProcessAnimAddGLB(inPath, out1, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := ProcessAnimAddGLB(inPath, out2, opts); err != nil {
		t.Fatal(err)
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
		t.Fatal("expected byte-identical deterministic GLB outputs")
	}
}

func TestAnimAddValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aaddMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ProcessAnimAddGLB("", outPath, DefaultAnimAddOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := ProcessAnimAddGLB(inPath, "", DefaultAnimAddOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := ProcessAnimAddGLB(inPath, outPath, AnimAddOptions{Mode: "invalid"}); err == nil {
		t.Fatal("expected error for invalid mode")
	}
	if _, err := ProcessAnimAddGLB(inPath, outPath, AnimAddOptions{RefTime: -0.1}); err == nil {
		t.Fatal("expected error for negative ref-time")
	}
	if _, err := ProcessAnimAddGLB(inPath, outPath, AnimAddOptions{Mode: AnimAddApply, Weight: 2.5}); err == nil {
		t.Fatal("expected error for weight > 2")
	}
	if _, err := ProcessAnimAddGLB(inPath, outPath, AnimAddOptions{FPS: -10}); err == nil {
		t.Fatal("expected error for negative fps")
	}
	if _, err := ProcessAnimAddGLB(inPath, outPath, AnimAddOptions{BaseClip: "nonexistent"}); err == nil {
		t.Fatal("expected error for unknown base clip")
	}
	if _, err := ProcessAnimAddGLB(inPath, outPath, AnimAddOptions{Mode: AnimAddExtract, RefClip: "nonexistent"}); err == nil {
		t.Fatal("expected error for unknown ref clip")
	}
	if _, err := ProcessAnimAddGLB(inPath, outPath, AnimAddOptions{Mode: AnimAddApply, AddClip: "nonexistent"}); err == nil {
		t.Fatal("expected error for unknown additive clip")
	}
}
