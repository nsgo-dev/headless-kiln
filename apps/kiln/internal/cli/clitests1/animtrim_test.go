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

func atrmWriteTestGLB(t *testing.T, path string) {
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
	atkTimes := addFloatAcc([]float32{0.0, 0.5, 1.0, 1.5, 2.0}, "SCALAR", 1, true)
	atkTrans := addFloatAcc([]float32{
		0, 0, 0,
		0, 0, 0,
		1, 0, 0,
		2, 0, 0,
		2, 0, 0,
	}, "VEC3", 3, false)

	walkTimes := addFloatAcc([]float32{0.0, 1.0}, "SCALAR", 1, true)
	walkTrans := addFloatAcc([]float32{0, 0, 0, 4, 0, 0}, "VEC3", 3, false)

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
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "attack",
				"samplers": []map[string]any{
					{"input": atkTimes, "output": atkTrans, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": walkTimes, "output": walkTrans, "interpolation": "LINEAR"},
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

func TestAnimTrimCLIAutoAndCrop(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outAuto := filepath.Join(dir, "auto.glb")
	outCrop := filepath.Join(dir, "crop.glb")
	atrmWriteTestGLB(t, inPath)

	// Default auto mode with JSON output.
	code, stdout, stderr := clitest1.RunCapture(t, "animtrim", inPath, "-o", outAuto, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animtrim auto exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK              bool   `json:"ok"`
		Command         string `json:"command"`
		Auto            bool   `json:"auto"`
		TotalAnimations int    `json:"totalAnimations"`
		TrimmedCount    int    `json:"trimmedCount"`
		Clips           []struct {
			Clip        string  `json:"clip"`
			NewDuration float64 `json:"newDuration"`
			HeadRemoved float64 `json:"headRemoved"`
			TailRemoved float64 `json:"tailRemoved"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animtrim" || !resp.Auto || resp.TotalAnimations != 2 || resp.TrimmedCount != 1 || len(resp.Clips) != 2 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Clips[0].Clip != "attack" || math.Abs(resp.Clips[0].NewDuration-1.0) > 1e-5 || math.Abs(resp.Clips[0].HeadRemoved-0.5) > 1e-5 {
		t.Fatalf("unexpected attack clip report: %+v", resp.Clips[0])
	}

	// Explicit crop mode on single clip with text output and -keep-offset.
	code, stdout, stderr = clitest1.RunCapture(t, "animtrim", inPath, "-clip", "walk", "-start", "0.25", "-end", "0.75", "-keep-offset", "-o", outCrop)
	if code != clicore.ExitOK {
		t.Fatalf("animtrim crop exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "walk") || !strings.Contains(stdout, "wrote") {
		t.Fatalf("unexpected stdout: %s", stdout)
	}

	raw, err := os.ReadFile(outCrop)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	times := doc.Animations[1].Channels[0].Times
	if len(times) != 2 || math.Abs(float64(times[0])-0.25) > 1e-5 || math.Abs(float64(times[1])-0.75) > 1e-5 {
		t.Fatalf("unexpected walk cropped times: %v", times)
	}
}

func TestAnimTrimCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "out.glb")
	atrmWriteTestGLB(t, inPath)

	// Missing -o -> usage error.
	code, _, stderr := clitest1.RunCapture(t, "animtrim", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// Negative -pad -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animtrim", inPath, "-pad", "-0.1", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-pad") {
		t.Fatalf("negative pad: code=%d stderr=%s", code, stderr)
	}

	// end < start -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animtrim", inPath, "-start", "0.8", "-end", "0.2", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-end") {
		t.Fatalf("end < start: code=%d stderr=%s", code, stderr)
	}

	// Missing clip -> ExitFailed with JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animtrim", inPath, "-clip", "missing", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing clip: code=%d want %d", code, clicore.ExitFailed)
	}
	var failDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &failDoc); err != nil {
		t.Fatalf("parse failure json: %v\nstdout=%s", err, stdout)
	}
	if failDoc.OK || failDoc.Error == "" {
		t.Fatalf("expected error json, got %+v", failDoc)
	}
}
