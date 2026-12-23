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

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func writeAnimStaggerTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{
		0, 0, 0,
		1, 0, 0,
		0, 0, 0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0, 3}},
		},
		"nodes": []map[string]any{
			{"name": "Tail_01", "children": []int{1}},
			{"name": "Tail_02", "children": []int{2}},
			{"name": "Tail_03"},
			{"name": "Mesh", "mesh": 0},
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
				"name": "wave",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 2, "target": map[string]any{"node": 2, "path": "translation"}},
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

func TestAnimStaggerCLIEndToEndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	writeAnimStaggerTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"animstagger",
		"-step", "0.1",
		"-order", "hierarchy",
		"-wrap", "loop",
		"-joints", "tail*",
		"-o", outPath,
		"-json",
		inPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d want %d; stdout=%s stderr=%s", code, ExitOK, stdout.String(), stderr.String())
	}

	var parsed struct {
		OK                bool    `json:"ok"`
		Command           string  `json:"command"`
		ClipsProcessed    int     `json:"clipsProcessed"`
		NodesStaggered    int     `json:"nodesStaggered"`
		ChannelsStaggered int     `json:"channelsStaggered"`
		MaxDelaySec       float64 `json:"maxDelaySec"`
		Order             string  `json:"order"`
		Wrap              string  `json:"wrap"`
		Step              float64 `json:"step"`
		OriginalDuration  float64 `json:"originalDuration"`
		NewDuration       float64 `json:"newDuration"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !parsed.OK || parsed.Command != "animstagger" {
		t.Fatalf("unexpected header: %+v", parsed)
	}
	if parsed.ClipsProcessed != 1 || parsed.NodesStaggered != 2 || parsed.ChannelsStaggered != 2 {
		t.Fatalf("unexpected counts: %+v", parsed)
	}
	if math.Abs(parsed.MaxDelaySec-0.2) > 1e-5 {
		t.Fatalf("MaxDelaySec = %v, want 0.2", parsed.MaxDelaySec)
	}
	if parsed.Order != "hierarchy" || parsed.Wrap != "loop" {
		t.Fatalf("unexpected order/wrap: %+v", parsed)
	}
	if math.Abs(parsed.OriginalDuration-1.0) > 1e-5 || math.Abs(parsed.NewDuration-1.0) > 1e-5 {
		t.Fatalf("unexpected durations: %v -> %v", parsed.OriginalDuration, parsed.NewDuration)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("output GLB invalid: %v", err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 3 {
		t.Fatalf("unexpected animations in output GLB: %d", len(doc.Animations))
	}
}

func TestAnimStaggerCLIShiftAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	writeAnimStaggerTestGLB(t, inPath)

	// Shift mode human-readable output.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"animstagger",
		"-step", "0.1",
		"-wrap", "shift",
		"-o", outPath,
		inPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("shift exit=%d want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "animstagger:") || !strings.Contains(stdout.String(), "wrote ") {
		t.Fatalf("unexpected stdout: %s", stdout.String())
	}

	// Usage error cases.
	usageCases := [][]string{
		{"animstagger"},
		{"animstagger", inPath},
		{"animstagger", "-o", filepath.Join(dir, "bad.obj"), inPath},
		{"animstagger", "-order", "bogus", "-o", outPath, inPath},
		{"animstagger", "-wrap", "bounce", "-o", outPath, inPath},
		{"animstagger", "-channels", "invalid", "-o", outPath, inPath},
	}
	for _, args := range usageCases {
		stdout.Reset()
		stderr.Reset()
		if got := Run(args, nil, &stdout, &stderr); got != ExitUsage {
			t.Fatalf("args=%v: exit=%d, want %d; stderr=%s", args, got, ExitUsage, stderr.String())
		}
	}

	// Runtime error with -json emits valid JSON with ok:false.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"animstagger",
		"-clip", "does-not-exist",
		"-o", outPath,
		"-json",
		inPath,
	}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing clip exit=%d, want %d", code, ExitFailed)
	}
	var errDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("invalid error JSON: %v\nraw: %s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Error == "" {
		t.Fatalf("expected ok=false and error message, got %+v", errDoc)
	}
}
