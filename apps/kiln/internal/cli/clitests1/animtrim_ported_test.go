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

func atrpWriteTestGLB(t *testing.T, path string) {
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
	runTimes := addFloatAcc([]float32{0, 1, 2, 3}, "SCALAR", 1, true)
	runTrans := addFloatAcc([]float32{
		0, 0, 0,
		2, 0, 0,
		4, 0, 0,
		6, 0, 0,
	}, "VEC3", 3, false)

	idleTimes := addFloatAcc([]float32{0, 2}, "SCALAR", 1, true)
	idleTrans := addFloatAcc([]float32{0, 0, 0, 0, 2, 0}, "VEC3", 3, false)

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
				"name": "run",
				"samplers": []map[string]any{
					{"input": runTimes, "output": runTrans, "interpolation": "LINEAR"},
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

// TestAnimTrimCLIPortedFromAnimcrop holds what animcrop brought to animtrim: -clip by index, -drop-others and -rename, now -name.
func TestAnimTrimCLIPortedFromAnimcrop(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	atrpWriteTestGLB(t, inPath)
	load := func(path string) *gltf.Document {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}

	// Clip 0 is run: crop it to 0.5..2.5, keep only it and rename it.
	out := filepath.Join(dir, "cropped.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "animtrim", "-start", "0.5", "-end", "2.5", "-clip", "0", "-drop-others", "-name", "walk_cycle", "-o", out, "-json", inPath)
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		TotalAnimations int `json:"totalAnimations"`
		Clips           []struct {
			Clip        string  `json:"clip"`
			NewDuration float64 `json:"newDuration"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if resp.TotalAnimations != 1 || len(resp.Clips) != 1 || resp.Clips[0].Clip != "walk_cycle" || math.Abs(resp.Clips[0].NewDuration-2.0) > 1e-5 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	doc := load(out)
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "walk_cycle" {
		t.Fatalf("expected 1 renamed clip 'walk_cycle', got %+v", doc.Animations)
	}
	ch := doc.Animations[0].Channels[0]
	if math.Abs(float64(ch.Times[0])) > 1e-5 || math.Abs(float64(ch.Times[len(ch.Times)-1]-2.0)) > 1e-5 {
		t.Fatalf("unexpected rebased times: %v", ch.Times)
	}
	if math.Abs(float64(ch.Values[0]-1.0)) > 1e-5 || math.Abs(float64(ch.Values[len(ch.Values)-3]-5.0)) > 1e-5 {
		t.Fatalf("unexpected boundary translations: %v", ch.Values)
	}

	// A -name alone still renames a clip the window keeps whole, and the other clip stays.
	renamed := filepath.Join(dir, "renamed.glb")
	if code, _, stderr := clitest1.RunCapture(t, "animtrim", "-start", "0", "-clip", "idle", "-name", "rest", "-o", renamed, inPath); code != clicore.ExitOK {
		t.Fatalf("rename: exit=%d stderr=%s", code, stderr)
	}
	if doc := load(renamed); len(doc.Animations) != 2 || doc.Animations[0].Name != "run" || doc.Animations[1].Name != "rest" {
		t.Fatalf("rename: got %+v", doc.Animations)
	}

	if code, _, stderr := clitest1.RunCapture(t, "animtrim", "-drop-others", "-o", out, inPath); code != clicore.ExitUsage || !strings.Contains(stderr, "-drop-others") {
		t.Fatalf("-drop-others without -clip: exit=%d stderr=%s", code, stderr)
	}
	if code, _, _ := clitest1.RunCapture(t, "animtrim", "-name", "x", "-o", out, inPath); code != clicore.ExitFailed {
		t.Fatalf("-rename on two clips without -clip: exit=%d, want failure", code)
	}
}
