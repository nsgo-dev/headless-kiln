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

func astrWriteTestGLB(t *testing.T, path string) {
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
	t4 := addFloatAcc([]float32{0, 0.25, 0.5, 1.0}, "SCALAR", 1, true)
	constScale := addFloatAcc([]float32{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, "VEC3", 3, false)
	unnormRot := addFloatAcc([]float32{0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 0, 2}, "VEC4", 4, false)
	activeTrans := addFloatAcc([]float32{0, 0, 0, 0, 0, 1, 0, 0, 2, 0, 0, 3}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "children": []int{1}},
			{"name": "Spine"},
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
				"name": "idle",
				"samplers": []map[string]any{
					{"input": t4, "output": constScale, "interpolation": "LINEAR"},
					{"input": t4, "output": unnormRot, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "scale"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": t4, "output": activeTrans, "interpolation": "LINEAR"},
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

// TestAnimFilterCollapseCLI runs what the message of the removed animstrip names for its -drop-scale.
func TestAnimFilterCollapseCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "stripped.glb")
	astrWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animfilter", inPath, "-collapse-constant", "-allow-empty", "-channels", "translation,rotation,weights", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct{ OriginalChannels, KeptChannels, CollapsedChannels, OriginalKeys, KeptKeys int }
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if resp.OriginalChannels != 3 || resp.KeptChannels != 2 || resp.CollapsedChannels != 1 || resp.OriginalKeys != 12 || resp.KeptKeys != 6 {
		t.Fatalf("report %+v, want channels 3 -> 2, 1 collapsed, keys 12 -> 6", resp)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 2 || doc.Animations[0].Name != "idle" || len(doc.Animations[0].Channels) != 1 || len(doc.Animations[0].Channels[0].Times) != 2 {
		t.Fatalf("unexpected animations: %+v", doc.Animations)
	}

	for _, args := range [][]string{{"-collapse-constant", "-constant-tol", "-0.1"}, {"-constant-tol", "0.1"}} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"animfilter", inPath, "-o", outPath}, args...)...); code != clicore.ExitUsage || !strings.Contains(stderr, "-constant-tol") {
			t.Errorf("%v: code=%d stderr=%s", args, code, stderr)
		}
	}
}
