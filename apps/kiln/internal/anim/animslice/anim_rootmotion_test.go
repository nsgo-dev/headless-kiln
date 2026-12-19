package animslice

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

type armtTestChannel struct {
	node   int
	path   string
	interp string
	times  []float32
	vals   []float32
}

type armtTestClip struct {
	name     string
	channels []armtTestChannel
}

func armtBuildTestGLB(t *testing.T, nodes []map[string]any, sceneRoots []int, clips []armtTestClip) []byte {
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

	animations := make([]map[string]any, 0, len(clips))
	for _, clip := range clips {
		samplers := make([]map[string]any, 0, len(clip.channels))
		channels := make([]map[string]any, 0, len(clip.channels))
		for _, ch := range clip.channels {
			tAcc := addFloatAcc(ch.times, "SCALAR", 1, true)
			typ, comps := "VEC3", 3
			switch ch.path {
			case "rotation":
				typ, comps = "VEC4", 4
			case "weights":
				typ, comps = "SCALAR", 1
			}
			vAcc := addFloatAcc(ch.vals, typ, comps, false)
			interp := ch.interp
			if interp == "" {
				interp = "LINEAR"
			}
			samplers = append(samplers, map[string]any{
				"input":         tAcc,
				"output":        vAcc,
				"interpolation": interp,
			})
			channels = append(channels, map[string]any{
				"sampler": len(samplers) - 1,
				"target":  map[string]any{"node": ch.node, "path": ch.path},
			})
		}
		animations = append(animations, map[string]any{
			"name":     clip.name,
			"samplers": samplers,
			"channels": channels,
		})
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": sceneRoots},
		},
		"nodes": nodes,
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

func armtWalkFixtureGLB(t *testing.T) []byte {
	t.Helper()
	// Hierarchy: Armature (0) -> Hips (1) -> Spine (2)
	nodes := []map[string]any{
		{"name": "Armature", "children": []int{1}, "mesh": 0},
		{"name": "Hips", "children": []int{2}},
		{"name": "Spine"},
	}
	clips := []armtTestClip{
		{
			name: "Walk",
			channels: []armtTestChannel{
				{
					node:  1,
					path:  "translation",
					times: []float32{0.0, 0.5, 1.0},
					vals: []float32{
						0.0, 1.0, 0.0,
						0.0, 1.15, 1.0,
						0.0, 1.0, 2.0,
					},
				},
				{
					node:  2,
					path:  "translation",
					times: []float32{0.0, 0.5, 1.0},
					vals: []float32{
						0.0, 0.4, 0.0,
						0.0, 0.42, 0.05,
						0.0, 0.4, 0.0,
					},
				},
			},
		},
	}
	return armtBuildTestGLB(t, nodes, []int{0}, clips)
}

func armtAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func TestAnimRootMotionXZInPlace(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "walk_inplace.glb")
	curvePath := filepath.Join(dir, "walk_curve.json")

	if err := os.WriteFile(inPath, armtWalkFixtureGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultAnimRootMotionOptions()
	opts.CurvePath = curvePath

	rep, err := ExtractAnimRootMotionGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ExtractAnimRootMotionGLB failed: %v", err)
	}
	if rep.Axes != "xz" || !rep.InPlace || rep.ProcessedClips != 1 || len(rep.Clips) != 1 {
		t.Fatalf("unexpected report header: %+v", rep)
	}

	c := rep.Clips[0]
	if c.Name != "Walk" {
		t.Fatalf("clip name: got %q, want %q", c.Name, "Walk")
	}
	if c.RootNode != "Hips" {
		t.Fatalf("auto-selected root node: got %q, want %q", c.RootNode, "Hips")
	}
	if c.Keyframes != 3 {
		t.Fatalf("keyframes: got %d, want 3", c.Keyframes)
	}
	armtAssertNear(t, "duration", c.Duration, 1.0, 1e-5)
	armtAssertNear(t, "disp.x", c.TotalDisplacement[0], 0.0, 1e-5)
	armtAssertNear(t, "disp.y", c.TotalDisplacement[1], 0.0, 1e-5)
	armtAssertNear(t, "disp.z", c.TotalDisplacement[2], 2.0, 1e-5)
	armtAssertNear(t, "distance", c.Distance, 2.0, 1e-5)
	armtAssertNear(t, "netDistance", c.NetDistance, 2.0, 1e-5)
	armtAssertNear(t, "avgSpeed", c.AvgSpeed, 2.0, 1e-5)

	if len(c.Samples) != 3 {
		t.Fatalf("samples count: got %d, want 3", len(c.Samples))
	}
	armtAssertNear(t, "sample[1].pos.y", c.Samples[1].Pos[1], 1.15, 1e-5)
	armtAssertNear(t, "sample[1].delta.z", c.Samples[1].Delta[2], 1.0, 1e-5)
	armtAssertNear(t, "sample[1].delta.y", c.Samples[1].Delta[1], 0.0, 1e-5)

	// Verify output GLB: Hips Z locked to 0.0 at every keyframe, vertical Y bounce 1.15 preserved, Spine untouched.
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("load output GLB: %v", err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 2 {
		t.Fatalf("unexpected output animations/channels: %d", len(doc.Animations))
	}

	hipsCh := doc.Animations[0].Channels[0]
	for k := range len(hipsCh.Times) {
		x := float64(hipsCh.Values[k*3])
		z := float64(hipsCh.Values[k*3+2])
		armtAssertNear(t, "baked hips x", x, 0.0, 1e-6)
		armtAssertNear(t, "baked hips z", z, 0.0, 1e-6)
	}
	armtAssertNear(t, "baked hips y[0]", float64(hipsCh.Values[1]), 1.0, 1e-5)
	armtAssertNear(t, "baked hips y[1]", float64(hipsCh.Values[4]), 1.15, 1e-5)
	armtAssertNear(t, "baked hips y[2]", float64(hipsCh.Values[7]), 1.0, 1e-5)

	spineCh := doc.Animations[0].Channels[1]
	armtAssertNear(t, "spine z[1] preserved", float64(spineCh.Values[5]), 0.05, 1e-5)

	// Verify -curve JSON file round-trips cleanly.
	curveBytes, err := os.ReadFile(curvePath)
	if err != nil {
		t.Fatalf("read curve json: %v", err)
	}
	var parsed AnimRootMotionReport
	if err := json.Unmarshal(curveBytes, &parsed); err != nil {
		t.Fatalf("unmarshal curve json: %v", err)
	}
	if parsed.ProcessedClips != 1 || len(parsed.Clips) != 1 || len(parsed.Clips[0].Samples) != 3 {
		t.Fatalf("unexpected curve json content: %+v", parsed)
	}
}

func TestAnimRootMotionXYZInPlace(t *testing.T) {
	glb := armtWalkFixtureGLB(t)
	outGLB, rep, err := ExtractAnimRootMotionGLBBytes(glb, AnimRootMotionOptions{
		RootNode: "Hips",
		Axes:     "xyz",
		InPlace:  true,
	})
	if err != nil {
		t.Fatalf("ExtractAnimRootMotionGLBBytes(xyz) failed: %v", err)
	}
	if rep.Axes != "xyz" || !rep.InPlace {
		t.Fatalf("unexpected report: %+v", rep)
	}
	c := rep.Clips[0]
	// Two 3D segments: (0, +0.15, +1.0) and (0, -0.15, +1.0)
	wantDist := 2.0 * math.Sqrt(0.15*0.15+1.0*1.0)
	armtAssertNear(t, "xyz distance", c.Distance, wantDist, 1e-4)
	armtAssertNear(t, "xyz netDistance", c.NetDistance, 2.0, 1e-4)
	armtAssertNear(t, "xyz avgSpeed", c.AvgSpeed, wantDist, 1e-4)

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatal(err)
	}
	hipsCh := doc.Animations[0].Channels[0]
	for k := range len(hipsCh.Times) {
		armtAssertNear(t, "xyz hips x", float64(hipsCh.Values[k*3]), 0.0, 1e-6)
		armtAssertNear(t, "xyz hips y", float64(hipsCh.Values[k*3+1]), 1.0, 1e-6)
		armtAssertNear(t, "xyz hips z", float64(hipsCh.Values[k*3+2]), 0.0, 1e-6)
	}
}

func TestAnimRootMotionExtractOnly(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "should_not_exist.glb")
	curvePath := filepath.Join(dir, "curve.json")

	orig := armtWalkFixtureGLB(t)
	if err := os.WriteFile(inPath, orig, 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ExtractAnimRootMotionGLB(inPath, outPath, AnimRootMotionOptions{
		Axes:      "xz",
		InPlace:   false,
		CurvePath: curvePath,
	})
	if err != nil {
		t.Fatalf("extract-only failed: %v", err)
	}
	if rep.InPlace || rep.Output != "" {
		t.Fatalf("expected InPlace=false and empty Output, got %+v", rep)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("expected no output GLB written when InPlace=false")
	}
	if _, err := os.Stat(curvePath); err != nil {
		t.Fatalf("expected curve json written: %v", err)
	}

	// Verify input GLB is untouched and metrics are accurate.
	afterIn, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(orig, afterIn) {
		t.Fatalf("input GLB was modified")
	}
	armtAssertNear(t, "extract-only disp.z", rep.Clips[0].TotalDisplacement[2], 2.0, 1e-5)
	armtAssertNear(t, "extract-only avgSpeed", rep.Clips[0].AvgSpeed, 2.0, 1e-5)
}

func TestAnimRootMotionClipSelectionAndDeterminism(t *testing.T) {
	nodes := []map[string]any{
		{"name": "Hips", "mesh": 0},
	}
	clips := []armtTestClip{
		{
			name: "Idle",
			channels: []armtTestChannel{
				{
					node:  0,
					path:  "translation",
					times: []float32{0.0, 1.0},
					vals:  []float32{0, 1, 0, 0, 1, 0},
				},
			},
		},
		{
			name: "Strafe",
			channels: []armtTestChannel{
				{
					node:  0,
					path:  "translation",
					times: []float32{0.0, 0.5, 1.0},
					vals:  []float32{0, 1, 0, 1.5, 1.1, 0.5, 3.0, 1, 1.0},
				},
			},
		},
	}
	glb := armtBuildTestGLB(t, nodes, []int{0}, clips)

	// Select clip by 0-based index "1" with Axes="x".
	out1, rep1, err := ExtractAnimRootMotionGLBBytes(glb, AnimRootMotionOptions{
		Clip:    "1",
		Axes:    "x",
		InPlace: true,
	})
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	out2, rep2, err := ExtractAnimRootMotionGLBBytes(glb, AnimRootMotionOptions{
		Clip:    "Strafe",
		Axes:    "x",
		InPlace: true,
	})
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatalf("output GLB is not deterministic between index and name selection")
	}
	if rep1.ProcessedClips != 1 || rep1.Clips[0].Name != "Strafe" || rep2.Clips[0].Name != "Strafe" {
		t.Fatalf("unexpected clip reports: %+v / %+v", rep1, rep2)
	}
	armtAssertNear(t, "x disp", rep1.Clips[0].TotalDisplacement[0], 3.0, 1e-5)
	armtAssertNear(t, "x avgSpeed", rep1.Clips[0].AvgSpeed, 3.0, 1e-5)

	doc, err := gltf.Load(out1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("expected both clips preserved in output GLB, got %d", len(doc.Animations))
	}
	strafeCh := doc.Animations[1].Channels[0]
	// X locked to 0, Y and Z preserved.
	armtAssertNear(t, "strafe x[2]", float64(strafeCh.Values[6]), 0.0, 1e-6)
	armtAssertNear(t, "strafe y[1]", float64(strafeCh.Values[4]), 1.1, 1e-5)
	armtAssertNear(t, "strafe z[2]", float64(strafeCh.Values[8]), 1.0, 1e-5)
}

func TestAnimRootMotionErrors(t *testing.T) {
	glb := armtWalkFixtureGLB(t)

	if _, _, err := ExtractAnimRootMotionGLBBytes(glb, AnimRootMotionOptions{Axes: "xy"}); err == nil || !strings.Contains(err.Error(), "unsupported axes") {
		t.Fatalf("expected unsupported axes error, got %v", err)
	}
	if _, _, err := ExtractAnimRootMotionGLBBytes(glb, AnimRootMotionOptions{Clip: "DoesNotExist"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected unknown clip error, got %v", err)
	}
	if _, _, err := ExtractAnimRootMotionGLBBytes(glb, AnimRootMotionOptions{Clip: "99"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected out-of-range clip index error, got %v", err)
	}
	if _, _, err := ExtractAnimRootMotionGLBBytes(glb, AnimRootMotionOptions{RootNode: "NoSuchBone"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected unknown root node error, got %v", err)
	}
	if _, _, err := ExtractAnimRootMotionGLBBytes(glb, AnimRootMotionOptions{RootNode: "Armature"}); err == nil || !strings.Contains(err.Error(), "no translation channel") {
		t.Fatalf("expected missing translation channel error, got %v", err)
	}
	if _, err := ExtractAnimRootMotionGLB("", "", DefaultAnimRootMotionOptions()); err == nil {
		t.Fatalf("expected empty input path error")
	}
}
