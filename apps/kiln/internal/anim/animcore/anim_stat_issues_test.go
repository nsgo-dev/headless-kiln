package animcore

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type aaudTestChanSpec struct {
	Node          int
	Path          string
	Interpolation string
	Times         []float32
	Values        []float32
}

type aaudTestClipSpec struct {
	Name     string
	Channels []aaudTestChanSpec
}

func aaudWriteTestGLB(t *testing.T, path string, nodeNames []string, withSkin bool, clips []aaudTestClipSpec) {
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
			hasFinite := false
			var lo, hi float32
			for _, v := range vals {
				vf := float64(v)
				if math.IsNaN(vf) || math.IsInf(vf, 0) {
					continue
				}
				if !hasFinite {
					lo, hi = v, v
					hasFinite = true
				} else {
					lo = min(lo, v)
					hi = max(hi, v)
				}
			}
			if hasFinite {
				acc["min"] = []float32{lo}
				acc["max"] = []float32{hi}
			}
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)

	nodes := make([]map[string]any, 0, len(nodeNames)+1)
	for i, name := range nodeNames {
		nd := map[string]any{"name": name}
		if i+1 < len(nodeNames) {
			nd["children"] = []int{i + 1}
		}
		nodes = append(nodes, nd)
	}
	meshNodeIdx := len(nodes)
	meshNode := map[string]any{"name": "Mesh", "mesh": 0}
	var skins []map[string]any
	if withSkin && len(nodeNames) > 0 {
		ibm := make([]float32, len(nodeNames)*16)
		joints := make([]int, len(nodeNames))
		for j := range nodeNames {
			ibm[j*16+0] = 1
			ibm[j*16+5] = 1
			ibm[j*16+10] = 1
			ibm[j*16+15] = 1
			joints[j] = j
		}
		ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)
		skins = append(skins, map[string]any{
			"joints":              joints,
			"inverseBindMatrices": ibmAcc,
		})
		meshNode["skin"] = 0
	}
	nodes = append(nodes, meshNode)

	animations := make([]map[string]any, 0, len(clips))
	for _, cl := range clips {
		samplers := make([]map[string]any, 0, len(cl.Channels))
		channels := make([]map[string]any, 0, len(cl.Channels))
		for ci, ch := range cl.Channels {
			tAcc := addFloatAcc(ch.Times, "SCALAR", 1, true)
			typ := "VEC3"
			comps := 3
			switch ch.Path {
			case "rotation":
				typ = "VEC4"
				comps = 4
			case "weights":
				typ = "SCALAR"
				comps = 1
			}
			vAcc := addFloatAcc(ch.Values, typ, comps, false)
			interp := ch.Interpolation
			if interp == "" {
				interp = "LINEAR"
			}
			samplers = append(samplers, map[string]any{
				"input":         tAcc,
				"output":        vAcc,
				"interpolation": interp,
			})
			channels = append(channels, map[string]any{
				"sampler": ci,
				"target":  map[string]any{"node": ch.Node, "path": ch.Path},
			})
		}
		animObj := map[string]any{
			"samplers": samplers,
			"channels": channels,
		}
		if cl.Name != "" {
			animObj["name"] = cl.Name
		}
		animations = append(animations, animObj)
	}

	rootNodes := []int{meshNodeIdx}
	if len(nodeNames) > 0 {
		rootNodes = []int{0, meshNodeIdx}
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": rootNodes}},
		"nodes":  nodes,
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}
	if len(skins) > 0 {
		doc["skins"] = skins
	}
	if len(animations) > 0 {
		doc["animations"] = animations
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
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func aaudHasIssue(issues []AnimStatIssue, severity, code string) bool {
	for _, iss := range issues {
		if iss.Severity == severity && iss.Code == code {
			return true
		}
	}
	return false
}

func TestAnimStatIssuesCleanLoopingClip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clean.glb")

	// 31 keyframes over 1.0s => 30 FPS, seamless loop.
	const n = 31
	times := make([]float32, n)
	trans := make([]float32, 0, n*3)
	rots := make([]float32, 0, n*4)
	for i := range n {
		u := float64(i) / float64(n-1)
		times[i] = float32(u)
		y := 0.1 * math.Sin(2*math.Pi*u)
		trans = append(trans, 0, float32(y), 0)
		ang := 0.25 * math.Sin(2*math.Pi*u)
		rots = append(rots, 0, float32(math.Sin(ang/2)), 0, float32(math.Cos(ang/2)))
	}

	aaudWriteTestGLB(t, path, []string{"Hips", "Spine"}, true, []aaudTestClipSpec{
		{
			Name: "idle_loop",
			Channels: []aaudTestChanSpec{
				{Node: 0, Path: "translation", Times: times, Values: trans},
				{Node: 1, Path: "rotation", Times: times, Values: rots},
			},
		},
	})

	rep, err := InspectAnimStatGLB(path, AnimStatOptions{CheckLoop: true})
	if err != nil {
		t.Fatalf("InspectAnimStatGLB: %v", err)
	}
	if !rep.Pass {
		t.Fatalf("expected Pass=true, got false; issues=%+v", rep.Issues)
	}
	for _, iss := range rep.Issues {
		if iss.Severity == "error" || iss.Severity == "warning" {
			t.Fatalf("expected zero errors/warnings, got %+v", iss)
		}
	}
	if rep.ClipCount != 1 || rep.SkinCount != 1 || rep.JointCount != 2 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.TotalChannels != 2 || rep.TotalKeyframes != 62 || rep.ConstantChannels != 0 {
		t.Fatalf("unexpected totals: %+v", rep)
	}
	c := rep.Clips[0]
	if c.Name != "idle_loop" {
		t.Fatalf("clip name = %q, want idle_loop", c.Name)
	}
	if math.Abs(c.DurationSec-1.0) > 1e-4 {
		t.Fatalf("duration = %v, want 1.0", c.DurationSec)
	}
	if math.Abs(c.EstimatedFPS-30.0) > 0.2 {
		t.Fatalf("estimatedFPS = %v, want ~30", c.EstimatedFPS)
	}
	if c.ActiveNodes != 2 {
		t.Fatalf("activeNodes = %d, want 2", c.ActiveNodes)
	}
	if c.LoopPosError > 1e-4 || c.LoopRotErrorDeg > 1e-3 {
		t.Fatalf("expected seamless loop, got pos=%v rot=%v", c.LoopPosError, c.LoopRotErrorDeg)
	}
	if math.Abs(c.RootDelta[0]) > 1e-4 || math.Abs(c.RootDelta[1]) > 1e-4 || math.Abs(c.RootDelta[2]) > 1e-4 {
		t.Fatalf("expected zero rootDelta, got %v", c.RootDelta)
	}
}

func TestAnimStatIssuesDetectsDefectsAndMetrics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "defects.glb")

	// 11 keyframes over 1.0s => 10 FPS.
	const n = 11
	times := make([]float32, n)
	rootTrans := make([]float32, 0, n*3)
	constScale := make([]float32, 0, n*3)
	badRot := make([]float32, 0, n*4)
	for i := range n {
		u := float64(i) / float64(n-1)
		times[i] = float32(u)
		// Open loop translation: (0,0,0) -> (0.5, 0.2, -1.0)
		rootTrans = append(rootTrans, float32(0.5*u), float32(0.2*u), float32(-1.0*u))
		// Constant scale track (>2 identical keys)
		constScale = append(constScale, 1, 1, 1)
		// Non-unit quaternion (norm = 2.0) + 30deg open loop seam
		ang := (30.0 * u) * math.Pi / 180.0
		badRot = append(badRot, 0, float32(2.0*math.Sin(ang/2)), 0, float32(2.0*math.Cos(ang/2)))
	}

	aaudWriteTestGLB(t, path, []string{"Hips", "Spine", "Head"}, true, []aaudTestClipSpec{
		{
			Name: "walk_bad",
			Channels: []aaudTestChanSpec{
				{Node: 0, Path: "translation", Times: times, Values: rootTrans},
				{Node: 1, Path: "scale", Times: times, Values: constScale},
				{Node: 1, Path: "rotation", Times: times, Values: badRot},
			},
		},
	})

	rep, err := InspectAnimStatGLB(path, AnimStatOptions{CheckLoop: true, WarnChannelKeys: 5})
	if err != nil {
		t.Fatalf("InspectAnimStatGLB: %v", err)
	}
	if rep.Pass {
		t.Fatalf("expected Pass=false, got true")
	}
	if !aaudHasIssue(rep.Issues, "warning", "constant_channel") {
		t.Errorf("missing constant_channel warning; issues=%+v", rep.Issues)
	}
	if !aaudHasIssue(rep.Issues, "error", "non_unit_quaternion") {
		t.Errorf("missing non_unit_quaternion error; issues=%+v", rep.Issues)
	}
	if !aaudHasIssue(rep.Issues, "warning", "loop_seam_error") {
		t.Errorf("missing loop_seam_error warning; issues=%+v", rep.Issues)
	}
	if !aaudHasIssue(rep.Issues, "warning", "high_keyframe_count") {
		t.Errorf("missing high_keyframe_count warning; issues=%+v", rep.Issues)
	}
	if !aaudHasIssue(rep.Issues, "info", "bone_coverage") {
		t.Errorf("missing bone_coverage info; issues=%+v", rep.Issues)
	}

	c := rep.Clips[0]
	if math.Abs(c.DurationSec-1.0) > 1e-4 {
		t.Errorf("duration = %v, want 1.0", c.DurationSec)
	}
	if math.Abs(c.EstimatedFPS-10.0) > 0.1 {
		t.Errorf("estimatedFPS = %v, want 10.0", c.EstimatedFPS)
	}
	if c.ConstantChannels != 1 || rep.ConstantChannels != 1 {
		t.Errorf("constantChannels clip=%d total=%d, want 1", c.ConstantChannels, rep.ConstantChannels)
	}
	if math.Abs(c.RootDelta[0]-0.5) > 1e-4 || math.Abs(c.RootDelta[1]-0.2) > 1e-4 || math.Abs(c.RootDelta[2]+1.0) > 1e-4 {
		t.Errorf("rootDelta = %v, want [0.5 0.2 -1]", c.RootDelta)
	}
	if c.LoopPosError < 1.0 {
		t.Errorf("loopPosError = %v, want > 1.0", c.LoopPosError)
	}
	if math.Abs(c.LoopRotErrorDeg-30.0) > 0.2 {
		t.Errorf("loopRotErrorDeg = %v, want ~30", c.LoopRotErrorDeg)
	}
}

func TestAnimStatIssuesTimestampsNaNAndUnnamedClip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad_times.glb")

	nan32 := float32(math.NaN())
	aaudWriteTestGLB(t, path, []string{"Root"}, false, []aaudTestClipSpec{
		{
			Name: "", // missing clip name
			Channels: []aaudTestChanSpec{
				{
					Node:   0,
					Path:   "translation",
					Times:  []float32{-0.2, 0.5, 0.5, 1.0}, // negative + non-monotonic
					Values: []float32{0, 0, 0, 1, nan32, 0, 1, 0, 0, 2, 0, 0},
				},
			},
		},
	})

	// The loader refuses such key times, so the report comes with its error.
	rep, err := InspectAnimStatGLB(path, AnimStatOptions{})
	if err == nil || rep.ClipCount != 1 || rep.Clips[0].Name != "#0" || !aaudHasIssue(rep.Issues, "error", "invalid_gltf") {
		t.Fatalf("InspectAnimStatGLB: err %v, report %+v", err, rep)
	}
	if rep.Pass {
		t.Fatalf("expected Pass=false, got true")
	}
	if !aaudHasIssue(rep.Issues, "error", "negative_timestamp") {
		t.Errorf("missing negative_timestamp error; issues=%+v", rep.Issues)
	}
	if !aaudHasIssue(rep.Issues, "error", "non_monotonic_timestamps") {
		t.Errorf("missing non_monotonic_timestamps error; issues=%+v", rep.Issues)
	}
	if !aaudHasIssue(rep.Issues, "error", "nan_or_inf_value") {
		t.Errorf("missing nan_or_inf_value error; issues=%+v", rep.Issues)
	}
	if !aaudHasIssue(rep.Issues, "warning", "missing_clip_name") {
		t.Errorf("missing missing_clip_name warning; issues=%+v", rep.Issues)
	}
}

func TestAnimStatIssuesClipFilterAndJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "multi.glb")

	aaudWriteTestGLB(t, path, []string{"Root"}, false, []aaudTestClipSpec{
		{
			Name: "idle",
			Channels: []aaudTestChanSpec{
				{Node: 0, Path: "translation", Times: []float32{0, 1}, Values: []float32{0, 0, 0, 0, 0, 0}},
			},
		},
		{
			Name: "run",
			Channels: []aaudTestChanSpec{
				{Node: 0, Path: "translation", Times: []float32{0, 0.25, 0.5}, Values: []float32{0, 0, 0, 0, 0, 1, 0, 0, 2}},
			},
		},
	})

	rep, err := InspectAnimStatGLB(path, AnimStatOptions{Clip: "run"})
	if err != nil {
		t.Fatalf("InspectAnimStatGLB(-clip run): %v", err)
	}
	if rep.ClipCount != 1 || len(rep.Clips) != 1 || rep.Clips[0].Name != "run" {
		t.Fatalf("unexpected filtered clips: %+v", rep.Clips)
	}
	if math.Abs(rep.Clips[0].DurationSec-0.5) > 1e-4 || math.Abs(rep.Clips[0].EstimatedFPS-4.0) > 1e-3 {
		t.Fatalf("unexpected run metrics: %+v", rep.Clips[0])
	}

	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var roundTrip AnimStatReport
	if err := json.Unmarshal(raw, &roundTrip); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if roundTrip.ClipCount != 1 || roundTrip.Clips[0].Name != "run" || !roundTrip.Pass {
		t.Fatalf("json round-trip mismatch: %+v", roundTrip)
	}

	// Unknown clip name returns error.
	if _, err := InspectAnimStatGLB(path, AnimStatOptions{Clip: "jump"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected clip not found error, got %v", err)
	}
}

func TestAnimStatIssuesErrorsOnMissingAndInvalidGLB(t *testing.T) {
	dir := t.TempDir()

	if _, err := InspectAnimStatGLB("", AnimStatOptions{}); err == nil {
		t.Error("expected error for empty input path")
	}
	if _, err := InspectAnimStatGLB(filepath.Join(dir, "nope.glb"), AnimStatOptions{}); err == nil {
		t.Error("expected error for missing file")
	}

	badPath := filepath.Join(dir, "corrupt.glb")
	if err := os.WriteFile(badPath, []byte("not a glb"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectAnimStatGLB(badPath, AnimStatOptions{}); err == nil {
		t.Error("expected error for invalid GLB")
	}
}

// TestAnimStatLoopSeam checks that scale and morph weights hold a loop open as translation and rotation do, that CheckLoop warns where RequireLoop fails, and that a clip RequireLoop fails is not warned about as well.
func TestAnimStatLoopSeam(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scale.glb")
	aaudWriteTestGLB(t, path, []string{"Root"}, false, []aaudTestClipSpec{{
		Name:     "grow",
		Channels: []aaudTestChanSpec{{Node: 0, Path: "scale", Times: []float32{0, 1}, Values: []float32{1, 1, 1, 1.5, 1, 1}}},
	}})
	rep, err := InspectAnimStatGLB(path, AnimStatOptions{})
	if err != nil || len(rep.Issues) != 0 || rep.Clips[0].LoopClosed || rep.Clips[0].LoopScaleError != 0.5 {
		t.Fatalf("without a loop check: err %v, report %+v", err, rep)
	}
	rep, err = InspectAnimStatGLB(path, AnimStatOptions{CheckLoop: true})
	if err != nil || !rep.Pass || !aaudHasIssue(rep.Issues, "warning", "loop_seam_error") {
		t.Fatalf("CheckLoop: err %v, issues %+v", err, rep.Issues)
	}
	rep, err = InspectAnimStatGLB(path, AnimStatOptions{CheckLoop: true, RequireLoop: true})
	if err == nil || rep.Pass || len(rep.Violations) != 1 || len(rep.Issues) != 1 || rep.Issues[0].Code != "require_loop" || !rep.Issues[0].Gate {
		t.Fatalf("RequireLoop: err %v, violations %v, issues %+v", err, rep.Violations, rep.Issues)
	}
	if rep, err = InspectAnimStatGLB(path, AnimStatOptions{RequireLoop: true, LoopPosTol: 0.5}); err != nil || !rep.Pass {
		t.Fatalf("RequireLoop within tolerance: err %v, issues %+v", err, rep.Issues)
	}
}
