package animslice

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

// astgBuildChainTestGLB builds a minimal deterministic GLB with a 3-bone hierarchy
// (Tail_Base -> Tail_Mid -> Tail_Tip) plus a separate root bone (Leg_L) to test
// hierarchy depth ordering, name ordering, index ordering, mask filtering, and
// both translation and rotation tracks.
//
// Node indices:
//
//	0: Leg_L     (root, depth 0)
//	1: Tail_Tip  (child of Tail_Mid, depth 2)  -- intentionally lower glTF index than parent
//	2: Tail_Base (root, depth 0, children: [3])
//	3: Tail_Mid  (child of Tail_Base, depth 1, children: [1])
//	4: BodyMesh  (mesh 0)
//
// Each animated bone has an identical 1.0s cyclic triangle wave in translation X
// (0 -> 1 -> 0 at t=0, 0.5, 1.0) and a Y-axis rotation wave (0 -> 90deg -> 0).
func astgBuildChainTestGLB(t *testing.T, extraClip bool) []byte {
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

	times := []float32{0.0, 0.5, 1.0}
	trans := []float32{
		0.0, 0.0, 0.0,
		1.0, 0.0, 0.0,
		0.0, 0.0, 0.0,
	}
	half45 := float32(math.Sin(math.Pi / 4))
	cos45 := float32(math.Cos(math.Pi / 4))
	rot := []float32{
		0, 0, 0, 1,
		0, half45, 0, cos45,
		0, 0, 0, 1,
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(trans, "VEC3", 3, false)
	rotAcc := addFloatAcc(rot, "VEC4", 4, false)

	// Animate Leg_L (0), Tail_Base (2), Tail_Mid (3), Tail_Tip (1) with identical waveforms.
	animatedNodes := []int{0, 2, 3, 1}
	var samplers []map[string]any
	var channels []map[string]any
	for _, nodeIdx := range animatedNodes {
		ts := len(samplers)
		samplers = append(samplers, map[string]any{
			"input": tAcc, "output": transAcc, "interpolation": "LINEAR",
		})
		channels = append(channels, map[string]any{
			"sampler": ts,
			"target":  map[string]any{"node": nodeIdx, "path": "translation"},
		})

		rs := len(samplers)
		samplers = append(samplers, map[string]any{
			"input": tAcc, "output": rotAcc, "interpolation": "LINEAR",
		})
		channels = append(channels, map[string]any{
			"sampler": rs,
			"target":  map[string]any{"node": nodeIdx, "path": "rotation"},
		})
	}

	animations := []map[string]any{
		{
			"name":     "swim",
			"samplers": samplers,
			"channels": channels,
		},
	}

	if extraClip {
		tIdle := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)
		vIdle := addFloatAcc([]float32{0, 0, 0, 0, 2, 0, 0, 0, 0}, "VEC3", 3, false)
		animations = append(animations, map[string]any{
			"name": "idle",
			"samplers": []map[string]any{
				{"input": tIdle, "output": vIdle, "interpolation": "LINEAR"},
				{"input": tIdle, "output": vIdle, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 2, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 3, "path": "translation"}},
			},
		})
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0, 2, 4}},
		},
		"nodes": []map[string]any{
			{"name": "Leg_L"},
			{"name": "Tail_Tip"},
			{"name": "Tail_Base", "children": []int{3}},
			{"name": "Tail_Mid", "children": []int{1}},
			{"name": "BodyMesh", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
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

func astgFindChannel(t *testing.T, doc *gltf.Document, clipName string, nodeName string, path gltf.TargetPath) gltf.AnimationChannel {
	t.Helper()
	nodeIdx := -1
	for i, nd := range doc.Nodes {
		if nd.Name == nodeName {
			nodeIdx = i
			break
		}
	}
	if nodeIdx < 0 {
		t.Fatalf("node %q not found", nodeName)
	}
	for _, a := range doc.Animations {
		if a.Name != clipName {
			continue
		}
		for _, ch := range a.Channels {
			if ch.TargetNode == nodeIdx && ch.Path == path {
				return ch
			}
		}
	}
	t.Fatalf("channel (%s, %s, %s) not found", clipName, nodeName, path)
	return gltf.AnimationChannel{}
}

func TestAnimStaggerHierarchyLoop(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, astgBuildChainTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	step := 0.1
	rep, err := StaggerAnimGLB(inPath, outPath, AnimStaggerOptions{
		Step:  step,
		Order: "hierarchy",
		Wrap:  "loop",
	})
	if err != nil {
		t.Fatalf("StaggerAnimGLB: %v", err)
	}

	if rep.ClipsProcessed != 1 {
		t.Fatalf("ClipsProcessed = %d, want 1", rep.ClipsProcessed)
	}
	// Leg_L and Tail_Base are depth 0 (delay 0); Tail_Mid is depth 1 (delay 0.1); Tail_Tip is depth 2 (delay 0.2).
	if rep.NodesStaggered != 2 {
		t.Fatalf("NodesStaggered = %d, want 2", rep.NodesStaggered)
	}
	if rep.ChannelsStaggered != 4 {
		t.Fatalf("ChannelsStaggered = %d, want 4", rep.ChannelsStaggered)
	}
	if math.Abs(rep.MaxDelaySec-0.2) > 1e-5 {
		t.Fatalf("MaxDelaySec = %v, want 0.2", rep.MaxDelaySec)
	}
	if math.Abs(rep.OriginalDuration-1.0) > 1e-5 || math.Abs(rep.NewDuration-1.0) > 1e-5 {
		t.Fatalf("duration %v -> %v, want 1.0 -> 1.0 in loop mode", rep.OriginalDuration, rep.NewDuration)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Depth 0 (Tail_Base): delay 0 -> peak stays at t=0.5.
	chBase := astgFindChannel(t, doc, "swim", "Tail_Base", gltf.PathTranslation)
	vBasePeak := animcore.SampleOrigChannelFlat(chBase, 0.5)
	if math.Abs(float64(vBasePeak[0])-1.0) > 1e-4 {
		t.Fatalf("Tail_Base at t=0.5: x=%v, want 1.0", vBasePeak[0])
	}

	// Depth 1 (Tail_Mid): delay 0.1 -> peak shifts to t=0.6; at t=0 wraps to orig(0.9)=0.2; t=1.0 equals t=0.0.
	chMid := astgFindChannel(t, doc, "swim", "Tail_Mid", gltf.PathTranslation)
	vMidPeak := animcore.SampleOrigChannelFlat(chMid, 0.6)
	if math.Abs(float64(vMidPeak[0])-1.0) > 1e-4 {
		t.Fatalf("Tail_Mid at t=0.6: x=%v, want 1.0", vMidPeak[0])
	}
	vMidStart := animcore.SampleOrigChannelFlat(chMid, 0.0)
	vMidEnd := animcore.SampleOrigChannelFlat(chMid, 1.0)
	if math.Abs(float64(vMidStart[0])-0.2) > 1e-4 {
		t.Fatalf("Tail_Mid at t=0.0: x=%v, want 0.2 (cyclic wrap from t_src=0.9)", vMidStart[0])
	}
	if math.Abs(float64(vMidStart[0]-vMidEnd[0])) > 1e-5 {
		t.Fatalf("Tail_Mid loop seam mismatch: start=%v end=%v", vMidStart[0], vMidEnd[0])
	}

	// Depth 2 (Tail_Tip): delay 0.2 -> peak shifts to t=0.7; at t=0 wraps to orig(0.8)=0.4.
	chTip := astgFindChannel(t, doc, "swim", "Tail_Tip", gltf.PathTranslation)
	vTipPeak := animcore.SampleOrigChannelFlat(chTip, 0.7)
	if math.Abs(float64(vTipPeak[0])-1.0) > 1e-4 {
		t.Fatalf("Tail_Tip at t=0.7: x=%v, want 1.0", vTipPeak[0])
	}
	vTipStart := animcore.SampleOrigChannelFlat(chTip, 0.0)
	if math.Abs(float64(vTipStart[0])-0.4) > 1e-4 {
		t.Fatalf("Tail_Tip at t=0.0: x=%v, want 0.4 (cyclic wrap from t_src=0.8)", vTipStart[0])
	}

	// Verify quaternion unit-length preservation on all rotation channels.
	for _, ch := range doc.Animations[0].Channels {
		if ch.Path != gltf.PathRotation {
			continue
		}
		for k := 0; k < len(ch.Times); k++ {
			q := ch.Values[k*4 : (k+1)*4]
			norm := math.Sqrt(float64(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]))
			if math.Abs(norm-1.0) > 1e-4 {
				t.Fatalf("node %d key %d quaternion norm=%v, want 1.0", ch.TargetNode, k, norm)
			}
		}
	}
}

func TestAnimStaggerNameAndReverse(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, astgBuildChainTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	// Name order on Tail nodes: Tail_Base, Tail_Mid, Tail_Tip.
	// With Reverse=true: Tail_Tip (0), Tail_Mid (0.1), Tail_Base (0.2).
	rep, err := StaggerAnimGLB(inPath, outPath, AnimStaggerOptions{
		Step:    0.1,
		Order:   "name",
		Reverse: true,
		Wrap:    "loop",
		Mask:    "tail*",
	})
	if err != nil {
		t.Fatalf("StaggerAnimGLB: %v", err)
	}
	if rep.NodesStaggered != 2 || math.Abs(rep.MaxDelaySec-0.2) > 1e-5 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Tail_Tip is rank 0 -> delay 0 -> peak at t=0.5.
	chTip := astgFindChannel(t, doc, "swim", "Tail_Tip", gltf.PathTranslation)
	if v := animcore.SampleOrigChannelFlat(chTip, 0.5)[0]; math.Abs(float64(v)-1.0) > 1e-4 {
		t.Fatalf("Tail_Tip at t=0.5: x=%v, want 1.0", v)
	}
	// Tail_Base is rank 2 -> delay 0.2 -> peak at t=0.7.
	chBase := astgFindChannel(t, doc, "swim", "Tail_Base", gltf.PathTranslation)
	if v := animcore.SampleOrigChannelFlat(chBase, 0.7)[0]; math.Abs(float64(v)-1.0) > 1e-4 {
		t.Fatalf("Tail_Base at t=0.7: x=%v, want 1.0", v)
	}
	// Leg_L is excluded by Mask="tail" -> delay 0 -> peak stays at t=0.5.
	chLeg := astgFindChannel(t, doc, "swim", "Leg_L", gltf.PathTranslation)
	if v := animcore.SampleOrigChannelFlat(chLeg, 0.5)[0]; math.Abs(float64(v)-1.0) > 1e-4 {
		t.Fatalf("Leg_L should be untouched by mask; at t=0.5 x=%v, want 1.0", v)
	}
}

func TestAnimStaggerShiftWrapExtendsDuration(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, astgBuildChainTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := StaggerAnimGLB(inPath, outPath, AnimStaggerOptions{
		Step:     0.15,
		Order:    "hierarchy",
		Wrap:     "shift",
		Channels: "translation",
	})
	if err != nil {
		t.Fatalf("StaggerAnimGLB: %v", err)
	}
	if rep.ChannelsStaggered != 2 {
		t.Fatalf("ChannelsStaggered = %d, want 2 (translation only for Tail_Mid & Tail_Tip)", rep.ChannelsStaggered)
	}
	if math.Abs(rep.OriginalDuration-1.0) > 1e-5 {
		t.Fatalf("OriginalDuration = %v, want 1.0", rep.OriginalDuration)
	}
	if math.Abs(rep.NewDuration-1.3) > 1e-5 {
		t.Fatalf("NewDuration = %v, want 1.3 (1.0 + 2*0.15)", rep.NewDuration)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Tail_Tip translation should hold 0 from t=0..0.3, peak at t=0.8, end at t=1.3.
	chTip := astgFindChannel(t, doc, "swim", "Tail_Tip", gltf.PathTranslation)
	if chTip.Times[0] != 0 {
		t.Fatalf("Tail_Tip first keyframe time = %v, want 0 (hold)", chTip.Times[0])
	}
	lastT := chTip.Times[len(chTip.Times)-1]
	if math.Abs(float64(lastT)-1.3) > 1e-4 {
		t.Fatalf("Tail_Tip last keyframe time = %v, want 1.3", lastT)
	}
	if v := animcore.SampleOrigChannelFlat(chTip, 0.8)[0]; math.Abs(float64(v)-1.0) > 1e-4 {
		t.Fatalf("Tail_Tip at t=0.8: x=%v, want 1.0", v)
	}
	// Rotation channel on Tail_Tip must remain untouched because Channels="translation".
	chTipRot := astgFindChannel(t, doc, "swim", "Tail_Tip", gltf.PathRotation)
	if math.Abs(float64(chTipRot.Times[len(chTipRot.Times)-1])-1.0) > 1e-5 {
		t.Fatalf("Tail_Tip rotation should be untouched, lastT=%v", chTipRot.Times[len(chTipRot.Times)-1])
	}
}

func TestAnimStaggerDeterminismAndClipFilter(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")
	if err := os.WriteFile(inPath, astgBuildChainTestGLB(t, true), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := AnimStaggerOptions{
		Clip:  "swim",
		Step:  0.05,
		Order: "hierarchy",
		Wrap:  "loop",
	}
	rep1, err := StaggerAnimGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	rep2, err := StaggerAnimGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if rep1.ClipsProcessed != 1 || rep1.TotalAnimations != 2 {
		t.Fatalf("unexpected clip counts: %+v", rep1)
	}
	if rep1.MaxDelaySec != rep2.MaxDelaySec || rep1.ChannelsStaggered != rep2.ChannelsStaggered {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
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
		t.Fatal("StaggerAnimGLB output is not byte-deterministic")
	}
}

func TestAnimStaggerInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, astgBuildChainTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		in   string
		out  string
		opts AnimStaggerOptions
	}{
		{"empty input", "", outPath, DefaultAnimStaggerOptions()},
		{"empty output", inPath, "", DefaultAnimStaggerOptions()},
		{"bad order", inPath, outPath, AnimStaggerOptions{Order: "bogus"}},
		{"bad wrap", inPath, outPath, AnimStaggerOptions{Wrap: "bounce"}},
		{"bad channels", inPath, outPath, AnimStaggerOptions{Channels: "visibility"}},
		{"nan step", inPath, outPath, AnimStaggerOptions{Step: math.NaN()}},
		{"inf step", inPath, outPath, AnimStaggerOptions{Step: math.Inf(1)}},
		{"missing clip", inPath, outPath, AnimStaggerOptions{Clip: "nonexistent"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := StaggerAnimGLB(tc.in, tc.out, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
