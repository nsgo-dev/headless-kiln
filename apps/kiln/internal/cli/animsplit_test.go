package cli

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

func asplWriteTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0, 1, 2, 3}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{
		0, 0, 0,
		1, 0, 0,
		2, 0, 0,
		3, 0, 0,
	}, "VEC3", 3, false)
	rotY := func(deg float64) (float32, float32, float32, float32) {
		half := deg * math.Pi / 360.0
		return 0, float32(math.Sin(half)), 0, float32(math.Cos(half))
	}
	var rotVals []float32
	for _, deg := range []float64{0, 60, 120, 180} {
		x, y, z, w := rotY(deg)
		rotVals = append(rotVals, x, y, z, w)
	}
	rotAcc := addFloatAcc(rotVals, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "children": []int{1}},
			{"name": "Arm"},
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
				"name": "Take 001",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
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

func TestAnimSplitCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "monolith.glb")
	outJSON := filepath.Join(dir, "split_json.glb")
	outText := filepath.Join(dir, "split_text.glb")
	asplWriteTestGLB(t, inPath)

	var stdout, stderr strings.Builder
	code := Run([]string{
		"animsplit", inPath,
		"-ranges", "idle:0-1.2,walk:1.2-2.0,attack:2.0-2.8",
		"-o", outJSON,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("animsplit -json exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var parsed struct {
		OK              bool   `json:"ok"`
		Command         string `json:"command"`
		SourceClip      string `json:"sourceClip"`
		ClipsCreated    int    `json:"clipsCreated"`
		TotalAnimations int    `json:"totalAnimations"`
		Clips           []struct {
			Name     string  `json:"name"`
			Duration float64 `json:"duration"`
			Channels int     `json:"channels"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout.String()), &parsed); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, stdout.String())
	}
	if !parsed.OK || parsed.Command != "animsplit" || parsed.SourceClip != "Take 001" {
		t.Fatalf("unexpected envelope: %+v", parsed)
	}
	if parsed.ClipsCreated != 3 || parsed.TotalAnimations != 3 || len(parsed.Clips) != 3 {
		t.Fatalf("unexpected clip counts: %+v", parsed)
	}

	// Verify frame-based split with -keep-source in text mode.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"animsplit", inPath,
		"-fps", "30",
		"-frames", "idle:0-36,walk:36-60",
		"-keep-source",
		"-o", outText,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("animsplit -frames exited %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "created=2 total=3") {
		t.Fatalf("unexpected text stdout: %s", stdout.String())
	}

	raw, err := os.ReadFile(outText)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Animations) != 3 {
		t.Fatalf("len(doc.Animations) = %d, want 3", len(doc.Animations))
	}
}

func TestAnimSplitCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "monolith.glb")
	outPath := filepath.Join(dir, "out.glb")
	asplWriteTestGLB(t, inPath)

	cases := [][]string{
		{"animsplit"},
		{"animsplit", inPath, "-o", outPath},
		{"animsplit", inPath, "-ranges", "idle:0-1", "-frames", "idle:0-30", "-o", outPath},
		{"animsplit", inPath, "-ranges", "idle:0-1"},
		{"animsplit", inPath, "-frames", "idle:0-30", "-fps", "0", "-o", outPath},
		{"animsplit", inPath, "-ranges", "badspec", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr strings.Builder
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
