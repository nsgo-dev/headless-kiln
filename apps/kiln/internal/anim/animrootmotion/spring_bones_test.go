package animrootmotion

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// buildSpringTestGLB constructs a valid skinned .glb with:
// Hips -> Spine (non-spring) and Hips -> Tail_0 -> Tail_1 -> Tail_2 (3-bone tail chain),
// plus a Body mesh node, with a cyclic oscillating Hips animation clip.
func buildSpringTestGLB(t *testing.T, clipName string, ampX, ampY, duration float64, nKeys int) []byte {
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
			lo := make([]float32, comps)
			hi := make([]float32, comps)
			copy(lo, vals[:comps])
			copy(hi, vals[:comps])
			for i := comps; i < len(vals); i += comps {
				for c := range comps {
					lo[c] = min(lo[c], vals[i+c])
					hi[c] = max(hi[c], vals[i+c])
				}
			}
			acc["min"] = lo
			acc["max"] = hi
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{
		0, 0, 0,
		0.5, 0, 0,
		0, 0.5, 0,
	}, "VEC3", 3, true)

	// 5 joints: Hips(0), Spine(1), Tail_0(2), Tail_1(3), Tail_2(4)
	ibm := make([]float32, 0, 5*16)
	for range 5 {
		ibm = append(ibm,
			1, 0, 0, 0,
			0, 1, 0, 0,
			0, 0, 1, 0,
			0, 0, 0, 1,
		)
	}
	ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)

	nodes := []map[string]any{
		{"name": "Hips", "translation": []float32{0, 1.0, 0}, "children": []int{1, 2}},
		{"name": "Spine", "translation": []float32{0, 0.35, 0}},
		{"name": "Tail_0", "translation": []float32{0, 0, -0.2}, "children": []int{3}},
		{"name": "Tail_1", "translation": []float32{0, 0, -0.2}, "children": []int{4}},
		{"name": "Tail_2", "translation": []float32{0, 0, -0.2}},
		{"name": "Body", "mesh": 0, "skin": 0},
	}

	times := make([]float32, nKeys)
	hipsPos := make([]float32, 0, nKeys*3)
	hipsRot := make([]float32, 0, nKeys*4)
	for k := range nKeys {
		u := float64(k) / float64(nKeys-1)
		ts := u * duration
		times[k] = float32(ts)
		x := ampX * math.Sin(u*2*math.Pi)
		y := 1.0 + ampY*math.Sin(u*2*math.Pi)
		hipsPos = append(hipsPos, float32(x), float32(y), 0)

		q := animcore.RotY(0.25 * math.Sin(u*2*math.Pi)).Norm()
		hipsRot = append(hipsRot, q.X, q.Y, q.Z, q.W)
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	hpAcc := addFloatAcc(hipsPos, "VEC3", 3, false)
	hrAcc := addFloatAcc(hipsRot, "VEC4", 4, false)

	gltfDoc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": []int{0, 5}}},
		"nodes":       nodes,
		"meshes":      []map[string]any{{"name": "BodyMesh", "primitives": []map[string]any{{"attributes": map[string]any{"POSITION": posAcc}}}}},
		"skins":       []map[string]any{{"joints": []int{0, 1, 2, 3, 4}, "inverseBindMatrices": ibmAcc}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
		"animations": []map[string]any{
			{
				"name": clipName,
				"samplers": []map[string]any{
					{"input": tAcc, "output": hpAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": hrAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
				},
			},
		},
	}
	jb, err := json.Marshal(gltfDoc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func TestSpringBakeDeflectionAndRoundTrip(t *testing.T) {
	glb := buildSpringTestGLB(t, "walk", 0.35, 0.12, 1.0, 21)

	opts := DefaultSpringBakeOptions()
	outGLB, rep, err := BakeSpringBones(glb, opts)
	if err != nil {
		t.Fatalf("BakeSpringBones failed: %v", err)
	}
	if rep.Clip != "walk" {
		t.Errorf("clip = %q, want walk", rep.Clip)
	}
	if rep.FPS != 30 {
		t.Errorf("fps = %d, want 30", rep.FPS)
	}
	if rep.Frames < 30 {
		t.Errorf("frames = %d, want >= 30", rep.Frames)
	}
	if rep.BonesBaked != 3 {
		t.Errorf("bonesBaked = %d, want 3 (Tail_0, Tail_1, Tail_2)", rep.BonesBaked)
	}
	if len(rep.Chains) != 1 || rep.Chains[0] != "Tail_0" {
		t.Errorf("chains = %v, want [Tail_0]", rep.Chains)
	}
	if rep.MaxDeflectionDeg <= 1.0 {
		t.Errorf("expected significant secondary deflection > 1.0 deg, got %g", rep.MaxDeflectionDeg)
	}
	if !rep.Looped {
		t.Errorf("expected looped=true")
	}

	// Verify GLB round-trips cleanly with gltf.Load and has rotation channels for all 3 tail bones.
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load baked GLB failed: %v", err)
	}
	if len(doc.Animations) != 1 {
		t.Fatalf("expected 1 animation, got %d", len(doc.Animations))
	}
	bakedNodes := map[string]bool{}
	for _, ch := range doc.Animations[0].Channels {
		if ch.Path == gltf.PathRotation {
			bakedNodes[doc.Nodes[ch.TargetNode].Name] = true
		}
	}
	for _, want := range []string{"Hips", "Tail_0", "Tail_1", "Tail_2"} {
		if !bakedNodes[want] {
			t.Errorf("missing rotation channel for %q in baked GLB", want)
		}
	}

	// Verify byte-for-byte determinism.
	outGLB2, rep2, err := BakeSpringBones(glb, opts)
	if err != nil {
		t.Fatalf("second BakeSpringBones failed: %v", err)
	}
	if !bytes.Equal(outGLB, outGLB2) {
		t.Fatal("BakeSpringBones output is not byte-deterministic")
	}
	if rep2.MaxDeflectionDeg != rep.MaxDeflectionDeg {
		t.Errorf("report mismatch: %+v vs %+v", rep, rep2)
	}
}

func TestSpringBakeStiffnessOrdering(t *testing.T) {
	glb := buildSpringTestGLB(t, "walk", 0.30, 0.10, 1.0, 21)

	lowOpts := DefaultSpringBakeOptions()
	lowOpts.Stiffness = 0.15
	lowOpts.HasStiffness = true
	lowOpts.MaxAngle = 80
	lowOpts.HasMaxAngle = true
	_, lowRep, err := BakeSpringBones(glb, lowOpts)
	if err != nil {
		t.Fatalf("low stiffness bake failed: %v", err)
	}

	highOpts := DefaultSpringBakeOptions()
	highOpts.Stiffness = 0.85
	highOpts.HasStiffness = true
	highOpts.MaxAngle = 80
	highOpts.HasMaxAngle = true
	_, highRep, err := BakeSpringBones(glb, highOpts)
	if err != nil {
		t.Fatalf("high stiffness bake failed: %v", err)
	}

	if highRep.MaxDeflectionDeg >= lowRep.MaxDeflectionDeg {
		t.Errorf("expected higher stiffness (0.85 -> %.3f deg) to deflect less than lower stiffness (0.15 -> %.3f deg)",
			highRep.MaxDeflectionDeg, lowRep.MaxDeflectionDeg)
	}
}

func TestSpringBakeMaxAngleBound(t *testing.T) {
	glb := buildSpringTestGLB(t, "walk", 0.50, 0.20, 1.0, 21)

	limit := 12.0
	opts := DefaultSpringBakeOptions()
	opts.Stiffness = 0.05
	opts.HasStiffness = true
	opts.MaxAngle = limit
	opts.HasMaxAngle = true
	outGLB, rep, err := BakeSpringBones(glb, opts)
	if err != nil {
		t.Fatalf("BakeSpringBones max-angle failed: %v", err)
	}
	if rep.MaxDeflectionDeg > limit+1e-3 {
		t.Errorf("reported maxDeflectionDeg = %g exceeds limit %g", rep.MaxDeflectionDeg, limit)
	}

	// Verify actual baked keyframes in the reloaded GLB respect the angle bound.
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	for _, ch := range doc.Animations[0].Channels {
		name := doc.Nodes[ch.TargetNode].Name
		if name != "Tail_0" && name != "Tail_1" && name != "Tail_2" {
			continue
		}
		if ch.Path != gltf.PathRotation {
			continue
		}
		for k := range len(ch.Times) {
			q := springQuat{
				float64(ch.Values[k*4]),
				float64(ch.Values[k*4+1]),
				float64(ch.Values[k*4+2]),
				float64(ch.Values[k*4+3]),
			}.Norm()
			ang := springQuatAngleDeg(springQuatIdentity(), q)
			if ang > limit+0.15 {
				t.Errorf("%s frame %d: local angle %.3f deg exceeds max-angle %.3f deg", name, k, ang, limit)
			}
		}
	}
}

func TestSpringBakeLoopSeamless(t *testing.T) {
	glb := buildSpringTestGLB(t, "walk", 0.30, 0.10, 1.0, 21)

	opts := DefaultSpringBakeOptions()
	opts.Loop = true
	outGLB, rep, err := BakeSpringBones(glb, opts)
	if err != nil {
		t.Fatalf("BakeSpringBones loop failed: %v", err)
	}
	if !rep.Looped {
		t.Fatal("expected rep.Looped = true")
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	for _, ch := range doc.Animations[0].Channels {
		name := doc.Nodes[ch.TargetNode].Name
		if name != "Tail_0" && name != "Tail_1" && name != "Tail_2" {
			continue
		}
		if ch.Path != gltf.PathRotation {
			continue
		}
		n := len(ch.Times)
		q0 := springQuat{
			float64(ch.Values[0]),
			float64(ch.Values[1]),
			float64(ch.Values[2]),
			float64(ch.Values[3]),
		}.Norm()
		qLast := springQuat{
			float64(ch.Values[(n-1)*4]),
			float64(ch.Values[(n-1)*4+1]),
			float64(ch.Values[(n-1)*4+2]),
			float64(ch.Values[(n-1)*4+3]),
		}.Norm()
		seam := springQuatAngleDeg(q0, qLast)
		if seam > 0.5 {
			t.Errorf("%s loop seam = %.3f deg, want <= 0.5 deg", name, seam)
		}
	}
}

func TestSpringBakeAllPresets(t *testing.T) {
	glb := buildSpringTestGLB(t, "walk", 0.30, 0.10, 1.0, 21)

	presets := SpringPresetNames()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d: %v", len(presets), presets)
	}
	for _, p := range presets {
		t.Run(p, func(t *testing.T) {
			outGLB, rep, err := BakeSpringBones(glb, SpringBakeOptions{
				Preset: p,
				Loop:   true,
			})
			if err != nil {
				t.Fatalf("preset %q failed: %v", p, err)
			}
			if rep.Preset != p {
				t.Errorf("rep.Preset = %q, want %q", rep.Preset, p)
			}
			if rep.BonesBaked != 3 {
				t.Errorf("preset %q: bonesBaked = %d, want 3", p, rep.BonesBaked)
			}
			if rep.MaxDeflectionDeg <= 0.1 {
				t.Errorf("preset %q: expected deflection > 0.1 deg, got %g", p, rep.MaxDeflectionDeg)
			}
			if _, err := gltf.Load(outGLB, nil); err != nil {
				t.Fatalf("preset %q: gltf.Load failed: %v", p, err)
			}
		})
	}
}

func TestSpringBakeExplicitBonesAndWind(t *testing.T) {
	// Stationary parent (ampX=0, ampY=0) with wind blowing sideways (+X) and zero gravity.
	glb := buildSpringTestGLB(t, "idle", 0, 0, 1.0, 11)

	opts := SpringBakeOptions{
		Bones:        []string{"Tail_*"},
		Gravity:      0,
		HasGravity:   true,
		Wind:         [3]float64{15.0, 0, 0},
		Stiffness:    0.30,
		HasStiffness: true,
		Damping:      0.25,
		HasDamping:   true,
		MaxAngle:     60,
		HasMaxAngle:  true,
		FPS:          30,
		Substeps:     4,
		Loop:         true,
	}
	_, rep, err := BakeSpringBones(glb, opts)
	if err != nil {
		t.Fatalf("BakeSpringBones with wind failed: %v", err)
	}
	if rep.BonesBaked != 3 {
		t.Errorf("bonesBaked = %d, want 3", rep.BonesBaked)
	}
	if rep.MaxDeflectionDeg <= 5.0 {
		t.Errorf("expected strong wind deflection > 5 deg, got %g", rep.MaxDeflectionDeg)
	}
}
