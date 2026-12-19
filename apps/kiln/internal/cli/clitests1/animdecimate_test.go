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
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func adecWriteTestGLB(t *testing.T, path string) {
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

	const nKeys = 31
	times := make([]float32, nKeys)
	transVals := make([]float32, 0, nKeys*3)
	scaleVals := make([]float32, 0, nKeys*3)
	for i := range nKeys {
		u := float64(i) / float64(nKeys-1)
		times[i] = float32(u)
		transVals = append(transVals, float32(u*3.0), float32(0.1*math.Sin(u*math.Pi)), 0)
		scaleVals = append(scaleVals, 1, 1, 1)
	}
	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(transVals, "VEC3", 3, false)
	scaleAcc := addFloatAcc(scaleVals, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name": "Mesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "run",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": scaleAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "scale"}},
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
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnimDecimateCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "run.glb")
	outJSON := filepath.Join(dir, "dec_json.glb")
	outText := filepath.Join(dir, "dec_text.glb")
	adecWriteTestGLB(t, inPath)

	// 1. JSON mode with -collapse-constant.
	code, stdout, stderr := clitest1.RunCapture(t, "animdecimate", inPath,
		"-clip", "run",
		"-pos-tol", "0.002",
		"-rot-tol-deg", "0.5",
		"-scale-tol", "0.001",
		"-weight-tol", "0.001",
		"-collapse-constant",
		"-o", outJSON,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("animdecimate json exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK                bool    `json:"ok"`
		Command           string  `json:"command"`
		Output            string  `json:"output"`
		OriginalKeyframes int     `json:"originalKeyframes"`
		OutputKeyframes   int     `json:"outputKeyframes"`
		ReductionPct      float64 `json:"reductionPct"`
		OriginalBytes     int     `json:"originalBytes"`
		OutputBytes       int     `json:"outputBytes"`
		Clips             []struct {
			Clip              string  `json:"clip"`
			OriginalKeyframes int     `json:"originalKeyframes"`
			OutputKeyframes   int     `json:"outputKeyframes"`
			ReductionPct      float64 `json:"reductionPct"`
			MaxPosError       float64 `json:"maxPosError"`
			ConstantCollapsed int     `json:"constantCollapsed"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animdecimate" || resp.Output != outJSON {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.OutputKeyframes >= resp.OriginalKeyframes || resp.ReductionPct <= 0 {
		t.Fatalf("expected keyframe reduction, got %+v", resp)
	}
	if resp.OutputBytes >= resp.OriginalBytes {
		t.Fatalf("expected byte reduction, got %d -> %d", resp.OriginalBytes, resp.OutputBytes)
	}
	if len(resp.Clips) != 1 || resp.Clips[0].ConstantCollapsed != 1 {
		t.Fatalf("expected 1 clip with 1 constant collapsed channel, got %+v", resp.Clips)
	}

	outBytes, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatal(err)
	}
	outDoc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(outDoc.Animations[0].Channels[1].Times); got != 1 {
		t.Fatalf("expected constant scale channel collapsed to 1 keyframe, got %d", got)
	}

	// 2. Text mode.
	code, stdout, stderr = clitest1.RunCapture(t, "animdecimate", inPath, "-o", outText)
	if code != clicore.ExitOK {
		t.Fatalf("animdecimate text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animdecimate:") || !strings.Contains(stdout, "wrote "+outText) {
		t.Fatalf("unexpected text output:\n%s", stdout)
	}
}

func TestAnimDecimateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "run.glb")
	outPath := filepath.Join(dir, "out.glb")
	adecWriteTestGLB(t, inPath)

	// Missing -o.
	if code, _, _ := clitest1.RunCapture(t, "animdecimate", inPath); code != clicore.ExitUsage {
		t.Fatalf("missing -o: expected ExitUsage (%d), got %d", clicore.ExitUsage, code)
	}
	// Wrong input extension.
	if code, _, _ := clitest1.RunCapture(t, "animdecimate", filepath.Join(dir, "bad.txt"), "-o", outPath); code != clicore.ExitUsage {
		t.Fatalf("bad input ext: expected ExitUsage (%d), got %d", clicore.ExitUsage, code)
	}
	// Negative tolerance.
	if code, _, _ := clitest1.RunCapture(t, "animdecimate", inPath, "-pos-tol", "-0.1", "-o", outPath); code != clicore.ExitUsage {
		t.Fatalf("negative pos-tol: expected ExitUsage (%d), got %d", clicore.ExitUsage, code)
	}
	// Missing clip returns ExitFailed with JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animdecimate", inPath, "-clip", "missing", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing clip: expected ExitFailed (%d), got %d", clicore.ExitFailed, code)
	}
	if !strings.Contains(stdout, `"ok": false`) || !strings.Contains(stdout, "not found") {
		t.Fatalf("unexpected failure json:\n%s", stdout)
	}
}

func TestAnimDecimateCLIObjectReport(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "run.glb")
	outPath := filepath.Join(dir, "out.glb")
	adecWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animdecimate", inPath, "-error-space", "object", "-tol", "0.001", "-bone-tol", "root=0.002", "-report", "-o", outPath)
	if code != clicore.ExitOK {
		t.Fatalf("object exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "report run: keys=62->") || !strings.Contains(stdout, "bone=Root") {
		t.Fatalf("unexpected report output:\n%s", stdout)
	}

	for _, args := range [][]string{
		{"-tol", "0.001"},
		{"-bone-tol", "Head=0.001"},
		{"-error-space", "world"},
		{"-error-space", "object", "-bone-tol", "Head"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"animdecimate", inPath, "-o", outPath}, args...)...); code != clicore.ExitUsage {
			t.Fatalf("%v: expected ExitUsage (%d), got %d", args, clicore.ExitUsage, code)
		}
	}
}
