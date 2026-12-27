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

func acncWriteTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0, 1.0}, "SCALAR", 1, true)
	half90 := float32(math.Sin(math.Pi / 4))
	cos90 := float32(math.Cos(math.Pi / 4))

	idleT := addFloatAcc([]float32{0, 0, 0, 0, 0, 0}, "VEC3", 3, false)
	idleR := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1}, "VEC4", 4, false)
	atkT := addFloatAcc([]float32{2, 0, 0, 2, 0, 0}, "VEC3", 3, false)
	atkR := addFloatAcc([]float32{0, half90, 0, cos90, 0, half90, 0, cos90}, "VEC4", 4, false)
	recT := addFloatAcc([]float32{4, 0, 0, 4, 0, 0}, "VEC3", 3, false)
	recR := addFloatAcc([]float32{0, 1, 0, 0, 0, 1, 0, 0}, "VEC4", 4, false)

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
				"name": "idle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": idleT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": idleR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
				},
			},
			{
				"name": "attack",
				"samplers": []map[string]any{
					{"input": tAcc, "output": atkT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": atkR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
				},
			},
			{
				"name": "recover",
				"samplers": []map[string]any{
					{"input": tAcc, "output": recT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": recR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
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

func TestAnimConcatCLIJSONAndReplace(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outAppend := filepath.Join(dir, "combo.glb")
	outReplace := filepath.Join(dir, "replaced.glb")
	acncWriteTestGLB(t, inPath)

	// Append mode with JSON output and 3 clips.
	code, stdout, stderr := clitest1.RunCapture(t, "animconcat", inPath, "-clips", "idle,attack,recover", "-name", "combo", "-blend-sec", "0.2", "-fps", "20", "-o", outAppend, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animconcat exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK              bool    `json:"ok"`
		Command         string  `json:"command"`
		OutName         string  `json:"outName"`
		Duration        float64 `json:"duration"`
		Frames          int     `json:"frames"`
		FPS             float64 `json:"fps"`
		BlendSec        float64 `json:"blendSec"`
		Channels        int     `json:"channels"`
		TotalAnimations int     `json:"totalAnimations"`
		Segments        []struct {
			Clip    string  `json:"clip"`
			Start   float64 `json:"start"`
			End     float64 `json:"end"`
			BlendIn float64 `json:"blendIn"`
		} `json:"segments"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animconcat" || resp.OutName != "combo" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if math.Abs(resp.Duration-2.6) > 1e-5 || resp.Channels != 2 || resp.TotalAnimations != 4 || len(resp.Segments) != 3 {
		t.Fatalf("unexpected metrics: %+v", resp)
	}

	// Replace mode with repeated clips, hard cut, and text output.
	code, stdout, stderr = clitest1.RunCapture(t, "animconcat", inPath, "-clips", "idle,idle,attack", "-blend-sec", "0", "-only", "-o", outReplace)
	if code != clicore.ExitOK {
		t.Fatalf("animconcat replace exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "montage") || !strings.Contains(stdout, "wrote") {
		t.Fatalf("unexpected stdout: %s", stdout)
	}

	raw, err := os.ReadFile(outReplace)
	if err != nil {
		t.Fatalf("read replace output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load replace output: %v", err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "montage" {
		t.Fatalf("expected 1 animation named montage, got %d", len(doc.Animations))
	}
}

func TestAnimConcatCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "out.glb")
	acncWriteTestGLB(t, inPath)

	// Missing -o -> usage error.
	code, _, stderr := clitest1.RunCapture(t, "animconcat", inPath, "-clips", "idle,attack")
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// Fewer than 2 clips -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animconcat", inPath, "-clips", "idle", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-clips") {
		t.Fatalf("single clip: code=%d stderr=%s", code, stderr)
	}

	// Negative -blend-sec -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animconcat", inPath, "-clips", "idle,attack", "-blend-sec", "-0.1", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-blend-sec") {
		t.Fatalf("negative blend-sec: code=%d stderr=%s", code, stderr)
	}

	// Missing clip in GLB -> ExitUsage with JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animconcat", inPath, "-clips", "idle,nope", "-o", outPath, "-json")
	if code != clicore.ExitUsage {
		t.Fatalf("missing clip: code=%d want %d", code, clicore.ExitUsage)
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

// TestAnimConcatCrossfade holds a two-clip montage to the keys the crossfade of the removed kiln animblend wrote for the same clips, blend and rate before it moved here, and -replace to one clip of the montage's name.
func TestAnimConcatCrossfade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "char.glb")
	ablnWriteTestGLB(t, path)
	for range 2 {
		if code, _, stderr := clitest1.RunCapture(t, "animconcat", path, "-clips", "0,walk", "-blend-sec", "0.4", "-fps", "10", "-name", "idle_to_walk", "-replace", "-o", path); code != clicore.ExitOK {
			t.Fatal(stderr)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 3 || doc.Animations[2].Name != "idle_to_walk" {
		t.Fatalf("got %d clips, want idle, walk and one idle_to_walk", len(doc.Animations))
	}
	// Both nodes move by x and turn by angle over the window; the arm's rest height is 1.
	x := []float64{0, 0, 0, 0, 0, 0, 0, 0.29289314, 1.0000001, 1.7071066, 2, 2, 2, 2, 2, 2, 2}
	y := []float64{0, 0, 0, 0, 0, 0, 0, 0.114765435, 0.38268346, 0.6212832, 0.70710677, 0.70710677, 0.70710677, 0.70710677, 0.70710677, 0.70710677, 0.70710677}
	for _, ch := range doc.Animations[2].Channels {
		if len(ch.Times) != len(x) {
			t.Fatalf("%s has %d keys, want %d", ch.Path, len(ch.Times), len(x))
		}
		for k, at := range ch.Times {
			got, want := float64(ch.Values[k*ch.Stride+1]), y[k]
			if ch.Path == gltf.PathTranslation {
				got, want = float64(ch.Values[k*ch.Stride]), x[k]
				if ch.TargetNode == 1 {
					got, want = float64(ch.Values[k*ch.Stride+1]), 1+x[k]
				}
			}
			if math.Abs(got-want) > 1e-6 || math.Abs(float64(at)-float64(k)/10) > 1e-6 {
				t.Errorf("node %d %s key %d at %g: %g, want %g", ch.TargetNode, ch.Path, k, at, got, want)
			}
		}
	}
}
