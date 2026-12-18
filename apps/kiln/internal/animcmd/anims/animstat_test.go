package anims

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func asttWriteTestGLB(t *testing.T, path string) {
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

	// Clip 0: walk_loop (loop-closed, 0 -> 0.5 -> 1.0)
	walkTimes := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)
	walkTrans := addFloatAcc([]float32{
		0, 0, 0,
		1, 0, 0,
		0, 0, 0,
	}, "VEC3", 3, false)

	// Clip 1: attack (non-loop, 0 -> 1.0 -> 2.0)
	atkTimes := addFloatAcc([]float32{0.0, 1.0, 2.0}, "SCALAR", 1, true)
	atkTrans := addFloatAcc([]float32{
		0, 0, 0,
		2, 0, 0,
		4, 0, 0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{{"name": "Root", "mesh": 0}},
		"meshes": []map[string]any{
			{
				"name":       "Tri",
				"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": posAcc}}},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk_loop",
				"samplers": []map[string]any{
					{"input": walkTimes, "output": walkTrans, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "attack",
				"samplers": []map[string]any{
					{"input": atkTimes, "output": atkTrans, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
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
		out = append(out, ' ')
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnimStatCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	asttWriteTestGLB(t, inPath)

	// 1. JSON output for all clips with passing gates.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"animstat", inPath,
		"-max-clips", "4",
		"-max-duration", "3.0",
		"-max-keyframes", "10",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("animstat json exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc asttResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "animstat" || doc.AnimStatReport == nil {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.ClipCount != 2 || doc.TotalChannels != 2 || doc.TotalKeyframes != 6 {
		t.Fatalf("unexpected summary: %+v", doc.AnimStatReport)
	}

	// 2. Single-clip with -require-loop passes on walk_loop.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"animstat", inPath, "-clip", "walk_loop", "-require-loop", "-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("animstat single loop exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	// 3. Human-readable table output.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"animstat", inPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("animstat plain exit=%d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"PASS", "CLIP", "walk_loop", "attack", "LINEAR"} {
		if !strings.Contains(out, want) {
			t.Fatalf("plain output missing %q:\n%s", want, out)
		}
	}

	// 4. Budget gate violation with -json emits full JSON before ExitFailed.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"animstat", inPath,
		"-max-clips", "1",
		"-max-duration", "1.5",
		"-require-loop",
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("animstat gate fail exit=%d, want %d; stdout=%s stderr=%s", code, ExitFailed, stdout.String(), stderr.String())
	}
	var failDoc asttResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal fail json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Error == "" || failDoc.AnimStatReport == nil || len(failDoc.Violations) != 3 {
		t.Fatalf("unexpected fail doc: %+v", failDoc)
	}

	// 5. Budget gate violation in plain mode prints FAIL and Violations.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"animstat", inPath, "-require-loop"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("animstat plain gate fail exit=%d, want %d", code, ExitFailed)
	}
	if !strings.Contains(stdout.String(), "FAIL") || !strings.Contains(stdout.String(), "Violations:") {
		t.Fatalf("expected FAIL and Violations in plain output:\n%s", stdout.String())
	}
}

func TestAnimStatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	asttWriteTestGLB(t, inPath)

	cases := [][]string{
		{"animstat"},
		{"animstat", inPath, inPath},
		{"animstat", filepath.Join(dir, "char.yaml")},
		{"animstat", inPath, "-max-clips", "-1"},
		{"animstat", inPath, "-max-duration", "-1"},
		{"animstat", inPath, "-max-duration", "NaN"},
		{"animstat", inPath, "-max-keyframes", "-1"},
		{"animstat", inPath, "-loop-pos-tol", "-0.1"},
		{"animstat", inPath, "-loop-rot-tol", "Inf"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
