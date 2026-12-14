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

func writeAnimSnapTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0.002, 0.031, 0.041, 0.068, 0.104}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{
		0, 0, 0,
		0.1, 0, 0,
		0.15, 0, 0,
		0.3, 0, 0,
		0.5, 0, 0,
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
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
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

func TestAnimSnapCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "walk_step2.glb")
	writeAnimSnapTestGLB(t, inPath)

	code, stdout, stderr := runCapture(t, "animsnap", inPath, "-fps", "30", "-step", "2", "-stepped", "-o", outPath, "-json")
	if code != ExitOK {
		t.Fatalf("animsnap exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK                bool    `json:"ok"`
		Command           string  `json:"command"`
		ClipsProcessed    int     `json:"clipsProcessed"`
		ChannelsSnapped   int     `json:"channelsSnapped"`
		KeyframesBefore   int     `json:"keyframesBefore"`
		KeyframesAfter    int     `json:"keyframesAfter"`
		DuplicatesRemoved int     `json:"duplicatesRemoved"`
		MaxTimeShiftMs    float64 `json:"maxTimeShiftMs"`
		FPS               float64 `json:"fps"`
		Step              int     `json:"step"`
		Stepped           bool    `json:"stepped"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animsnap" || resp.ClipsProcessed != 1 || resp.ChannelsSnapped != 1 {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.FPS != 30 || resp.Step != 2 || !resp.Stepped || resp.DuplicatesRemoved == 0 {
		t.Fatalf("unexpected snap metrics: %+v", resp)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if doc.Animations[0].Channels[0].Interpolation != gltf.InterpolationStep {
		t.Fatalf("expected STEP interpolation, got %v", doc.Animations[0].Channels[0].Interpolation)
	}
}

func TestAnimSnapCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "out.glb")
	writeAnimSnapTestGLB(t, inPath)

	code, _, stderr := runCapture(t, "animsnap", inPath)
	if code != ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = runCapture(t, "animsnap", inPath, "-fps", "500", "-o", outPath)
	if code != ExitUsage || !strings.Contains(stderr, "-fps") {
		t.Fatalf("bad -fps: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = runCapture(t, "animsnap", inPath, "-step", "0", "-o", outPath)
	if code != ExitUsage || !strings.Contains(stderr, "-step") {
		t.Fatalf("bad -step: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = runCapture(t, "animsnap", inPath, "-mode", "invalid", "-o", outPath)
	if code != ExitUsage || !strings.Contains(stderr, "-mode") {
		t.Fatalf("bad -mode: code=%d stderr=%s", code, stderr)
	}

	code, stdout, _ := runCapture(t, "animsnap", inPath, "-clip", "missing", "-o", outPath, "-json")
	if code != ExitFailed {
		t.Fatalf("missing clip: code=%d want %d", code, ExitFailed)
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
