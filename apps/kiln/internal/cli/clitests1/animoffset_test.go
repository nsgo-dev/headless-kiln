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

func aofsWriteTestGLB(t *testing.T, path string) {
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
	walkTimes := addFloatAcc([]float32{0.0, 0.25, 0.5, 0.75, 1.0}, "SCALAR", 1, true)
	walkTrans := addFloatAcc([]float32{
		0, 0, 0,
		1, 0, 0,
		0, 0, 0,
		-1, 0, 0,
		0, 0, 0,
	}, "VEC3", 3, false)

	idleTimes := addFloatAcc([]float32{0.0, 1.0, 2.0}, "SCALAR", 1, true)
	idleTrans := addFloatAcc([]float32{
		0, 0, 0,
		0, 0.5, 0,
		0, 0, 0,
	}, "VEC3", 3, false)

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
				"name": "walk",
				"samplers": []map[string]any{
					{"input": walkTimes, "output": walkTrans, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": idleTimes, "output": idleTrans, "interpolation": "LINEAR"},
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

func TestAnimOffsetCLIBasicAndCrowd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPhase := filepath.Join(dir, "phase.glb")
	outCrowd := filepath.Join(dir, "crowd.glb")
	aofsWriteTestGLB(t, inPath)

	// JSON mode with -clip by 0-based index (walk is clip 0) and -phase.
	code, stdout, stderr := clitest1.RunCapture(t, "animoffset", inPath, "-clip", "0", "-phase", "0.5", "-o", outPhase, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animoffset phase exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK              bool   `json:"ok"`
		Command         string `json:"command"`
		TotalAnimations int    `json:"totalAnimations"`
		ClipsProcessed  int    `json:"clipsProcessed"`
		Clips           []struct {
			Clip        string   `json:"clip"`
			Phase       float64  `json:"phase"`
			ShiftSec    float64  `json:"shiftSec"`
			Frames      int      `json:"frames"`
			OutputClips []string `json:"outputClips"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animoffset" || resp.ClipsProcessed != 1 || resp.TotalAnimations != 2 {
		t.Fatalf("unexpected json response: %+v", resp)
	}
	if len(resp.Clips) != 1 || resp.Clips[0].Clip != "walk" || resp.Clips[0].Phase != 0.5 || resp.Clips[0].Frames != 31 {
		t.Fatalf("unexpected clip report: %+v", resp.Clips)
	}

	// Text mode with -count 4, -append, -name, -fps 0.
	code, stdout, stderr = clitest1.RunCapture(t, "animoffset", inPath, "-clip", "walk", "-count", "4", "-append", "-name", "npc_walk", "-fps", "0", "-o", outCrowd)
	if code != clicore.ExitOK {
		t.Fatalf("animoffset crowd exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "npc_walk_p1, npc_walk_p2, npc_walk_p3, npc_walk_p4") {
		t.Fatalf("expected crowd clip names in output, got:\n%s", stdout)
	}
	b, err := os.ReadFile(outCrowd)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 6 {
		t.Fatalf("expected 6 animations (2 original + 4 crowd), got %d", len(doc.Animations))
	}
}

func TestAnimOffsetCLIUsageAndError(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "out.glb")
	aofsWriteTestGLB(t, inPath)

	if code, _, _ := clitest1.RunCapture(t, "animoffset", inPath); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for missing -o, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "animoffset", inPath, "-phase", "0.5", "-shift-sec", "0.2", "-o", outPath); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for mutually exclusive -phase and -shift-sec, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "animoffset", inPath, "-count", "0", "-o", outPath); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for -count 0, got %d", code)
	}

	code, stdout, _ := clitest1.RunCapture(t, "animoffset", inPath, "-clip", "missing", "-phase", "0.5", "-o", outPath, "-json")
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for missing clip, got %d", code)
	}
	var errResp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &errResp); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout)
	}
	if errResp.OK || !strings.Contains(errResp.Error, "missing") {
		t.Fatalf("unexpected error response: %+v", errResp)
	}
}
