package clitests1

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func ainfWriteCLITestGLB(t *testing.T, path string, withAnim bool) {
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

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
	}

	if withAnim {
		const n = 11
		times := make([]float32, n)
		loopTrans := make([]float32, 0, n*3)
		openTrans := make([]float32, 0, n*3)
		for i := range n {
			u := float64(i) / float64(n-1)
			times[i] = float32(u)
			loopTrans = append(loopTrans, 0, float32(0.1*math.Sin(2*math.Pi*u)), 0)
			openTrans = append(openTrans, float32(u), 0, 0)
		}
		tAcc := addFloatAcc(times, "SCALAR", 1, true)
		loopAcc := addFloatAcc(loopTrans, "VEC3", 3, false)
		openAcc := addFloatAcc(openTrans, "VEC3", 3, false)

		doc["animations"] = []map[string]any{
			{
				"name": "Idle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": loopAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "Dash",
				"samplers": []map[string]any{
					{"input": tAcc, "output": openAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
		}
	}

	doc["buffers"] = []map[string]any{{"byteLength": len(bin)}}
	doc["bufferViews"] = bufferViews
	doc["accessors"] = accessors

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

func TestAnimInfoCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	ainfWriteCLITestGLB(t, inPath, true)

	code, stdout, stderr := clitest1.RunCapture(t, "animinfo", inPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK             bool   `json:"ok"`
		Command        string `json:"command"`
		Pass           bool   `json:"pass"`
		ClipCount      int    `json:"clipCount"`
		TotalChannels  int    `json:"totalChannels"`
		TotalKeyframes int    `json:"totalKeyframes"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animinfo" || !resp.Pass || resp.ClipCount != 2 || resp.TotalChannels != 2 || resp.TotalKeyframes != 22 {
		t.Fatalf("unexpected json response: %+v", resp)
	}

	// Human-readable output with clip filter + loop gate passing.
	code, stdout, stderr = clitest1.RunCapture(t, "animinfo", inPath, "-clip", "Idle", "-require-loop")
	if code != clicore.ExitOK {
		t.Fatalf("text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "PASS") || !strings.Contains(stdout, "Idle") {
		t.Fatalf("unexpected text output:\n%s", stdout)
	}
}

func TestAnimInfoCLIBudgetFail(t *testing.T) {
	dir := t.TempDir()
	animPath := filepath.Join(dir, "char.glb")
	staticPath := filepath.Join(dir, "static.glb")
	ainfWriteCLITestGLB(t, animPath, true)
	ainfWriteCLITestGLB(t, staticPath, false)

	// Fail on -require-loop (Dash is not loopable) with -json: prints full report and exits ExitFailed.
	code, stdout, _ := clitest1.RunCapture(t, "animinfo", animPath, "-require-loop", "-max-keyframes", "10", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("expected ExitFailed, got %d stdout=%s", code, stdout)
	}
	var resp struct {
		OK         bool     `json:"ok"`
		Pass       bool     `json:"pass"`
		Error      string   `json:"error"`
		ClipCount  int      `json:"clipCount"`
		Violations []string `json:"violations"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse fail json: %v\nstdout=%s", err, stdout)
	}
	if resp.OK || resp.Pass || resp.ClipCount != 2 || len(resp.Violations) != 2 || resp.Error == "" {
		t.Fatalf("unexpected fail json response: %+v", resp)
	}

	// Fail on -require-clips for static GLB in text mode: prints FAIL and Violations.
	code, stdout, _ = clitest1.RunCapture(t, "animinfo", staticPath, "-require-clips")
	if code != clicore.ExitFailed {
		t.Fatalf("expected ExitFailed on static glb, got %d", code)
	}
	if !strings.Contains(stdout, "FAIL") || !strings.Contains(stdout, "Violations:") {
		t.Fatalf("expected FAIL + Violations in text output:\n%s", stdout)
	}
}

func TestAnimInfoCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	ainfWriteCLITestGLB(t, inPath, true)

	// Wrong arg count
	if code, _, _ := clitest1.RunCapture(t, "animinfo"); code != clicore.ExitUsage {
		t.Fatalf("missing arg: got %d want %d", code, clicore.ExitUsage)
	}
	// Non-GLB extension
	if code, _, _ := clitest1.RunCapture(t, "animinfo", filepath.Join(dir, "foo.gltf")); code != clicore.ExitUsage {
		t.Fatalf("bad ext: got %d want %d", code, clicore.ExitUsage)
	}
	// Negative -max-keyframes
	if code, _, _ := clitest1.RunCapture(t, "animinfo", inPath, "-max-keyframes", "-5"); code != clicore.ExitUsage {
		t.Fatalf("neg max-keyframes: got %d want %d", code, clicore.ExitUsage)
	}
	// Negative -max-duration
	if code, _, _ := clitest1.RunCapture(t, "animinfo", inPath, "-max-duration", "-1"); code != clicore.ExitUsage {
		t.Fatalf("neg max-duration: got %d want %d", code, clicore.ExitUsage)
	}
	// Missing file
	if code, _, _ := clitest1.RunCapture(t, "animinfo", filepath.Join(dir, "missing.glb")); code != clicore.ExitFailed {
		t.Fatalf("missing file: got %d want %d", code, clicore.ExitFailed)
	}
}
