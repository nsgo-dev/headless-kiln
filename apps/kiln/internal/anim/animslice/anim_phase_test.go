package animslice

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// aphsBuildPeriodicTestGLB builds a valid GLB with a 1.0s periodic sine-wave "walk" clip:
//   - Hips (node 0) translation: x(t) = sin(2*pi*t), y(t) = 0.5*cos(2*pi*t), z(t) = 0
//     (peak x = +1 at t=0.25, trough x = -1 at t=0.75)
//   - Spine (node 1) rotation: Y-axis rotation of 30deg * sin(2*pi*t)
//   - Spine (node 1) scale: (1 + 0.2*sin(2*pi*t), 1, 1)
//
// When extraClip is true, an untouched "idle" clip is also included.
func aphsBuildPeriodicTestGLB(t *testing.T, extraClip bool) []byte {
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
	ibm := make([]float32, 2*16)
	for j := range 2 {
		ibm[j*16+0] = 1
		ibm[j*16+5] = 1
		ibm[j*16+10] = 1
		ibm[j*16+15] = 1
	}
	ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)

	// 61 keys (60 FPS over 1.0s) so sine curves are accurately represented.
	const numKeys = 61
	times := make([]float32, numKeys)
	hipsTrans := make([]float32, 0, numKeys*3)
	spineRot := make([]float32, 0, numKeys*4)
	spineScale := make([]float32, 0, numKeys*3)

	for k := range numKeys {
		u := float64(k) / float64(numKeys-1)
		times[k] = float32(u)
		ang := 2 * math.Pi * u

		x := math.Sin(ang)
		y := 0.5 * math.Cos(ang)
		hipsTrans = append(hipsTrans, float32(x), float32(y), 0)

		rotRad := (30.0 * math.Sin(ang)) * math.Pi / 180.0
		spineRot = append(spineRot, 0, float32(math.Sin(rotRad/2)), 0, float32(math.Cos(rotRad/2)))

		spineScale = append(spineScale, float32(1.0+0.2*math.Sin(ang)), 1, 1)
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(hipsTrans, "VEC3", 3, false)
	rotAcc := addFloatAcc(spineRot, "VEC4", 4, false)
	scaleAcc := addFloatAcc(spineScale, "VEC3", 3, false)

	animations := []map[string]any{
		{
			"name": "walk",
			"samplers": []map[string]any{
				{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": scaleAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
				{"sampler": 2, "target": map[string]any{"node": 1, "path": "scale"}},
			},
		},
	}

	if extraClip {
		idleTimesAcc := addFloatAcc([]float32{0, 2.0}, "SCALAR", 1, true)
		idleTransAcc := addFloatAcc([]float32{0, 1, 0, 0, 1, 0}, "VEC3", 3, false)
		animations = append(animations, map[string]any{
			"name": "idle",
			"samplers": []map[string]any{
				{"input": idleTimesAcc, "output": idleTransAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
			},
		})
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "mesh": 0, "skin": 0, "children": []int{1}},
			{"name": "Spine"},
		},
		"skins": []map[string]any{
			{
				"name":                "Rig",
				"joints":              []int{0, 1},
				"inverseBindMatrices": ibmAcc,
			},
		},
		"materials": []map[string]any{
			{"name": "Mat0", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{1, 1, 1, 1}}},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}, "material": 0},
				},
			},
		},
		"animations":  animations,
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

func aphsFindChannel(t *testing.T, anim gltf.Animation, node int, path string) gltf.AnimationChannel {
	t.Helper()
	for _, ch := range anim.Channels {
		if ch.TargetNode == node && string(ch.Path) == path {
			return ch
		}
	}
	t.Fatalf("channel node=%d path=%s not found in clip %q", node, path, anim.Name)
	return gltf.AnimationChannel{}
}

func TestAnimPhaseHalfCycleShiftAndSeamless(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aphsBuildPeriodicTestGLB(t, true), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ShiftAnimPhaseGLB(inPath, outPath, AnimPhaseOptions{
		Clip:  "walk",
		Phase: 0.5,
		FPS:   60,
	})
	if err != nil {
		t.Fatalf("ShiftAnimPhaseGLB: %v", err)
	}
	if rep.Clip != "walk" || math.Abs(rep.Duration-1.0) > 1e-4 {
		t.Fatalf("unexpected clip/duration: %+v", rep)
	}
	if math.Abs(rep.Phase-0.5) > 1e-6 || math.Abs(rep.ShiftSec-0.5) > 1e-6 {
		t.Fatalf("unexpected phase/shiftSec: %+v", rep)
	}
	if rep.VariantsCreated != 0 || rep.TotalAnimations != 2 {
		t.Fatalf("unexpected animation counts: %+v", rep)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Animations) != 2 || len(doc.Meshes) != 1 || len(doc.Skins) != 1 || len(doc.Materials) != 1 {
		t.Fatalf("expected meshes/skins/materials/clips preserved, got anims=%d meshes=%d skins=%d mats=%d",
			len(doc.Animations), len(doc.Meshes), len(doc.Skins), len(doc.Materials))
	}

	walk := doc.Animations[0]
	transCh := aphsFindChannel(t, walk, 0, "translation")
	rotCh := aphsFindChannel(t, walk, 1, "rotation")

	// Original peak x=+1 was at t=0.25; shifted by +0.5 -> peak now at t=0.75, trough x=-1 at t=0.25.
	at025 := animcore.SampleOrigChannelFlat(transCh, 0.25)
	at075 := animcore.SampleOrigChannelFlat(transCh, 0.75)
	if math.Abs(float64(at025[0])-(-1.0)) > 1e-2 {
		t.Fatalf("expected x(0.25) ~= -1.0 after 0.5 phase shift, got %v", at025)
	}
	if math.Abs(float64(at075[0])-1.0) > 1e-2 {
		t.Fatalf("expected x(0.75) ~= +1.0 after 0.5 phase shift, got %v", at075)
	}

	// Verify seamless loop: pose(0) == pose(duration) for translation and rotation.
	t0 := animcore.SampleOrigChannelFlat(transCh, 0)
	t1 := animcore.SampleOrigChannelFlat(transCh, 1.0)
	for i := range 3 {
		if math.Abs(float64(t0[i]-t1[i])) > 1e-5 {
			t.Fatalf("translation seam mismatch at comp %d: t=0 %v vs t=1 %v", i, t0, t1)
		}
	}
	r0 := animcore.SampleOrigChannelFlat(rotCh, 0)
	r1 := animcore.SampleOrigChannelFlat(rotCh, 1.0)
	dot := math.Abs(float64(r0[0]*r1[0] + r0[1]*r1[1] + r0[2]*r1[2] + r0[3]*r1[3]))
	if dot < 0.99999 {
		t.Fatalf("rotation seam mismatch: t=0 %v vs t=1 %v (dot=%v)", r0, r1, dot)
	}

	// Verify rotation peak moved from t=0.25 (+30 deg) to t=0.75 (+30 deg).
	rot075 := animcore.SampleOrigChannelFlat(rotCh, 0.75)
	wantSin := math.Sin(15.0 * math.Pi / 180.0)
	if math.Abs(math.Abs(float64(rot075[1]))-wantSin) > 1e-2 {
		t.Fatalf("expected rotation Y sin(15deg)=%.4f at t=0.75, got %v", wantSin, rot075)
	}

	// Verify untouched "idle" clip is preserved.
	if doc.Animations[1].Name != "idle" || len(doc.Animations[1].Channels) != 1 {
		t.Fatalf("untouched idle clip modified: %+v", doc.Animations[1])
	}
}

func TestAnimPhaseShiftSecMatchesPhaseAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPhase := filepath.Join(dir, "phase.glb")
	outSec := filepath.Join(dir, "sec.glb")
	outPhase2 := filepath.Join(dir, "phase2.glb")
	if err := os.WriteFile(inPath, aphsBuildPeriodicTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	repPhase, err := ShiftAnimPhaseGLB(inPath, outPhase, AnimPhaseOptions{Phase: 0.25, FPS: 30})
	if err != nil {
		t.Fatalf("phase 0.25: %v", err)
	}
	repSec, err := ShiftAnimPhaseGLB(inPath, outSec, AnimPhaseOptions{ShiftSec: 0.25, FPS: 30})
	if err != nil {
		t.Fatalf("shift-sec 0.25: %v", err)
	}
	if _, err := ShiftAnimPhaseGLB(inPath, outPhase2, AnimPhaseOptions{Phase: 1.25, FPS: 30}); err != nil {
		t.Fatalf("phase 1.25 (wrap): %v", err)
	}

	if repPhase.Phase != repSec.Phase || repPhase.ShiftSec != repSec.ShiftSec {
		t.Fatalf("phase vs shift-sec report mismatch: %+v vs %+v", repPhase, repSec)
	}

	bPhase, err := os.ReadFile(outPhase)
	if err != nil {
		t.Fatal(err)
	}
	bSec, err := os.ReadFile(outSec)
	if err != nil {
		t.Fatal(err)
	}
	bPhase2, err := os.ReadFile(outPhase2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bPhase, bSec) {
		t.Fatalf("-shift-sec 0.25 and -phase 0.25 produced different GLB bytes")
	}
	if !bytes.Equal(bPhase, bPhase2) {
		t.Fatalf("-phase 0.25 and wrapped -phase 1.25 produced different GLB bytes")
	}
}

func TestAnimPhaseVariantsStaggeredCrowd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "crowd.glb")
	if err := os.WriteFile(inPath, aphsBuildPeriodicTestGLB(t, true), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ShiftAnimPhaseGLB(inPath, outPath, AnimPhaseOptions{
		Clip:     "walk",
		Variants: 4,
		FPS:      30,
	})
	if err != nil {
		t.Fatalf("ShiftAnimPhaseGLB variants: %v", err)
	}
	wantClips := []string{"walk_p0", "walk_p1", "walk_p2", "walk_p3"}
	if rep.VariantsCreated != 4 || !slices.Equal(rep.CreatedClips, wantClips) {
		t.Fatalf("unexpected variants report: %+v", rep)
	}
	if rep.TotalAnimations != 6 {
		t.Fatalf("expected 6 total animations (walk, idle, + 4 variants), got %d", rep.TotalAnimations)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Animations) != 6 {
		t.Fatalf("expected 6 animations in GLB, got %d", len(doc.Animations))
	}

	// Expected x(0) for phases 0, 0.25, 0.5, 0.75 of sin(2*pi*t): 0, +1, 0, -1.
	wantX0 := []float64{0, 1, 0, -1}
	for i, name := range wantClips {
		idx := animcore.FindAnimationIndex(doc, name)
		if idx < 0 {
			t.Fatalf("variant clip %q missing", name)
		}
		ch := aphsFindChannel(t, doc.Animations[idx], 0, "translation")
		v0 := animcore.SampleOrigChannelFlat(ch, 0)
		vEnd := animcore.SampleOrigChannelFlat(ch, 1.0)
		if math.Abs(float64(v0[0])-wantX0[i]) > 1e-2 {
			t.Fatalf("variant %q x(0): got %.4f, want %.4f", name, v0[0], wantX0[i])
		}
		if math.Abs(float64(v0[0]-vEnd[0])) > 1e-5 {
			t.Fatalf("variant %q seam pop: x(0)=%.5f vs x(1)=%.5f", name, v0[0], vEnd[0])
		}
	}
}

func TestAnimPhaseValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aphsBuildPeriodicTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		opts AnimPhaseOptions
	}{
		{"phase and shift-sec", AnimPhaseOptions{Phase: 0.25, ShiftSec: 0.5}},
		{"variants 1", AnimPhaseOptions{Variants: 1}},
		{"variants with phase", AnimPhaseOptions{Variants: 4, Phase: 0.25}},
		{"negative fps", AnimPhaseOptions{Phase: 0.25, FPS: -10}},
		{"missing clip", AnimPhaseOptions{Clip: "nonexistent", Phase: 0.25}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ShiftAnimPhaseGLB(inPath, outPath, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
